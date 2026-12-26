package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) softwareSettingsModalView() {
	c := ui.Current()
	sizeR := c.Size()
	tr := a.tr()

	ui.Dialog(a.swSettingsModalOpen, func(panel ui.Element) {
		panel.Key("modal-sw-settings").Style(style.MaxWidth(980))
		p := palette()

		monoFont := "Cascadia Mono, Consolas, JetBrains Mono, monospace"
		if font := a.fontFamily.Peek(); font != "" {
			monoFont += ", " + settings.BuildFontStack(font)
		}

		calcDims := func() (modalW, bodyH, navW float32) {
			sz := sizeR.Get()
			winW, winH := sz.Width, sz.Height
			if winW <= 0 {
				winW = 1020
			}
			if winH <= 0 {
				winH = 720
			}
			maxModalW := max(float32(320), winW-72)
			modalW = min(max(winW*0.76, 560), 920)
			if modalW > maxModalW {
				modalW = maxModalW
			}
			maxBodyH := max(float32(180), winH-190)
			bodyH = min(max(winH-220, 220), 620)
			if bodyH > maxBodyH {
				bodyH = maxBodyH
			}
			navW = float32(168)
			if modalW < 560 {
				navW = 144
			}
			return modalW, bodyH, navW
		}

		commitPresetDraft := func() bool {
			target := a.swSetTarget
			name := strings.TrimSpace(a.swSetPresetName.Peek())
			args := strings.TrimSpace(a.swSetPresetArgs.Peek())
			if name == "" {
				a.swSetPresetError = tr.SwSetPresetNameRequired
				a.bumpModal()
				return false
			}
			a.swSetPresetError = ""
			targetExe := software.NormalizeRelativeExecutablePath(target.InstallPath, a.swSetPresetExe)
			if targetExe != "" && target.ExecutablePath != "" {
				resolved := software.ResolveSoftwareExecutablePath(target, targetExe)
				if winutil.SamePath(resolved, target.ExecutablePath) {
					targetExe = ""
				}
			}
			if a.swSetPresetEditID != "" {
				for i := range a.swSetPresets {
					if a.swSetPresets[i].ID == a.swSetPresetEditID {
						a.swSetPresets[i].Name = name
						a.swSetPresets[i].Args = args
						a.swSetPresets[i].ExecutablePath = targetExe
						break
					}
				}
				a.swSetPresetEditID = ""
			} else {
				a.swSetPresetSeq++
				a.swSetPresets = append(a.swSetPresets, model.LaunchPreset{
					ID:             fmt.Sprintf("draft-%d", a.swSetPresetSeq),
					Name:           name,
					Args:           args,
					ExecutablePath: targetExe,
				})
			}
			a.swSetPresetName.Set("")
			a.swSetPresetArgs.Set("")
			a.swSetPresetExe = ""
			a.bumpModal()
			return true
		}

		saveLaunchConfig := func() {
			target := a.swSetTarget
			if strings.TrimSpace(a.swSetPresetName.Peek()) != "" || strings.TrimSpace(a.swSetPresetArgs.Peek()) != "" {
				if !commitPresetDraft() {
					a.swSetTab = swSetTabPresets
					a.bumpModal()
					return
				}
			}
			envMap, err := winutil.ParseEnvText(a.swSetEnvText.Peek())
			if err != nil {
				a.swSetEnvError = err.Error()
				a.swSetTab = swSetTabEnv
				a.bumpModal()
				return
			}
			a.swSetEnvError = ""
			args := strings.TrimSpace(a.swSetArgs.Peek())
			altArgs := cloneAltLaunchArgs(a.swSetAltArgs)
			presets := slices.Clone(a.swSetPresets)
			portableEnabled := a.swSetPortableData.Peek()
			portableDir := strings.TrimSpace(a.swSetPortableDataDir.Peek())
			runAsAdmin := a.swSetRunAsAdmin.Peek()
			workDir := strings.TrimSpace(a.swSetWorkDir.Peek())
			iconPath := strings.TrimSpace(a.swSetIconPath.Peek())
			tags := software.ParseTagsInput(a.swSetTags.Peek())
			notes := strings.TrimSpace(a.swSetNotes.Peek())
			portableChanged := portableEnabled != target.PortableData || strings.TrimSpace(target.PortableDataDir) != portableDir
			iconChanged := !winutil.SamePath(iconPath, target.IconPath)
			hasRunningOnSave := len(a.swSetRunningProcs) > 0
			a.swSettingsModalOpen.Set(false)
			a.runAsync(func() {
				if updateErr := a.softwareSvc.UpdateSoftwareLaunchSettings(target.ID, software.LaunchConfigUpdate{
					LaunchArgs:      args,
					LaunchEnv:       envMap,
					AltLaunchArgs:   altArgs,
					LaunchPresets:   presets,
					PortableData:    portableEnabled,
					PortableDataDir: portableDir,
					ApplyProfile:    true,
					RunAsAdmin:      runAsAdmin,
					WorkDir:         workDir,
					IconPath:        iconPath,
					Tags:            tags,
					Notes:           notes,
				}); updateErr != nil {
					a.update(func() {
						a.showInfo(a.tr().Error, updateErr.Error())
					})
					return
				}
				a.update(func() {
					if portableChanged && a.isolatedLaunches != nil {
						delete(a.isolatedLaunches, target.ID)
					}
					if iconChanged {
						a.clearSoftwareCaches()
					}
					tr := a.tr()
					if portableChanged && hasRunningOnSave {
						a.toast(tr.Warning, tr.SwSetPortableSavedRunningWarn)
					} else {
						a.toast(tr.Success, tr.SwSetSavedToast)
					}
					a.reloadHome()
				})
			})
		}

		applyMainExecutable := func(newExe string) {
			target := a.swSetTarget
			if newExe == "" || winutil.SamePath(newExe, target.ExecutablePath) {
				return
			}
			a.runAsync(func() {
				if err := a.softwareSvc.UpdateSoftwareExecutable(target.ID, newExe); err != nil {
					a.update(func() {
						a.showInfo(a.tr().Error, err.Error())
					})
					return
				}
				a.update(func() {
					a.swSetTarget.ExecutablePath = newExe
					a.swSetMainExeChoice = newExe
					a.swSetExecChoices = a.collectSoftwareExecutables(a.swSetTarget)
					a.clearSoftwareCaches()
					a.toast(a.tr().Success, a.tr().SwSetMainExeUpdatedToast)
					a.bumpModal()
					a.reloadHome()
				})
			})
		}

		applyFolderRename := func() {
			target := a.swSetTarget
			newName := strings.TrimSpace(a.swSetRenameInput.Peek())
			if target.IsExternal {
				if newName == "" || newName == a.displayNameFor(target) || a.swSetRenameBusy {
					return
				}
				a.swSetRenameError = ""
				a.swSetRenameBusy = true
				a.bumpModal()
				a.runAsync(func() {
					err := a.softwareSvc.RenameExternalSoftware(target.ID, newName)
					if err != nil {
						a.update(func() {
							a.swSetRenameBusy = false
							a.swSetRenameError = err.Error()
							a.bumpModal()
						})
						return
					}
					a.update(func() {
						a.swSetRenameBusy = false
						a.swSetTarget.Name = newName
						a.swSetTarget.CustomName = newName
						a.swSetRenameInput.Set(newName)
						a.clearSoftwareCaches()
						a.toast(a.tr().Success, a.tr().RenameExternalSuccess)
						a.bumpModal()
						a.reloadHome()
					})
				})
				return
			}
			if newName == "" || !target.InstallExists || newName == filepath.Base(target.InstallPath) || a.swSetRenameBusy {
				return
			}
			a.swSetRenameError = ""
			a.swSetRenameBusy = true
			a.bumpModal()
			a.runAsync(func() {
				err := a.softwareSvc.RenameSoftwareFolder(target, newName)
				if err != nil {
					a.update(func() {
						a.swSetRenameBusy = false
						a.swSetRenameError = err.Error()
						a.bumpModal()
					})
					return
				}
				updatedList, _ := a.softwareSvc.LoadManagedSoftware()
				var updated *model.Software
				for i := range updatedList {
					if updatedList[i].ID == target.ID {
						swCopy := updatedList[i]
						updated = &swCopy
						break
					}
				}
				a.update(func() {
					a.swSetRenameBusy = false
					if updated != nil {
						updated.InstallExists = true
						a.swSetTarget = *updated
						a.swSetExecChoices = a.collectSoftwareExecutables(*updated)
						a.swSetMainExeChoice = updated.ExecutablePath
						a.swSetRenameInput.Set(filepath.Base(updated.InstallPath))
						cands, defs := a.softwareSvc.SuggestPathCandidates(*updated)
						checked := make(map[string]bool, len(cands))
						for _, d := range defs {
							if norm := winutil.NormalizePathEntry(d); norm != "" {
								checked[strings.ToLower(norm)] = true
							}
						}
						a.swSetPathCandidates = cands
						a.swSetPathChecked = checked
						a.refreshSoftwareUserPathPresence()
					}
					a.clearSoftwareCaches()
					a.toast(a.tr().Success, a.tr().TileMigrateSuccess)
					a.bumpModal()
					a.reloadHome()
				})
			})
		}

		ui.Column().Style(
			style.Gap(10),
			style.Dynamic(func() style.Attr {
				modalW, _, _ := calcDims()
				return style.Width(modalW)
			}),
		).Children(func() {
			// 顶部标题栏：软件图标、标题/路径副标题与查看帮助快捷按钮
			ui.Dynamic(func() {
				_ = a.modalRev.Get()
				_ = a.metaRev.Get()
				target := a.swSetTarget
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Box().Style(style.Width(34), style.Height(34), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
						a.renderSoftwareIcon(target, 22)
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(i18n.Fmt(tr.SwSetTitleFmt, a.displayNameFor(target))).
							Style(style.FontSize(16), style.FontWeight(style.Bold), style.SingleLine(true))
						sub := target.InstallPath
						if target.ExecutablePath != "" {
							sub = filepath.Base(target.ExecutablePath) + " · " + target.InstallPath
						}
						if sub != "" {
							ui.Text(sub).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
						}
					})
					modalIconButton("sw-set-view-help", iconHelp, tr.SwSetViewHelpBtn, false).
						Style(style.NoShrink(true)).Disabled(!target.InstallExists || target.ExecutablePath == "").OnClick(func() {
						a.swSettingsModalOpen.Set(false)
						a.openProgramHelpModal(target, "", true)
					})
				})
			})

			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(p.cardBorder))

			// 主体双栏：显式顶对齐确保左侧导航吸顶展示
			ui.Row().Style(
				style.Gap(14), style.Align(style.Start),
				style.Dynamic(func() style.Attr {
					_, bodyH, _ := calcDims()
					return style.Height(bodyH)
				}),
			).Children(func() {
				// 左侧吸顶导航栏
				ui.Column().Style(
					style.NoShrink(true), style.Padding(6), style.Radius(10),
					style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(4),
					style.Dynamic(func() style.Attr {
						_, bodyH, navW := calcDims()
						return style.Of(style.Width(navW), style.Height(bodyH))
					}),
				).Children(func() {
					ui.Dynamic(func() {
						_ = a.modalRev.Get()
						_ = a.swSetArgs.Get()
						_ = a.swSetEnvText.Get()
						_ = a.swSetPortableData.Get()
						target := a.swSetTarget
						tab := a.swSetTab
						if tab == "" {
							tab = swSetTabGeneral
						}
						inSystemCount := 0
						for _, dir := range target.PathEntries {
							key := strings.ToLower(winutil.NormalizePathEntry(dir))
							if a.swSetPathInSystem[key] {
								inSystemCount++
							}
						}

						swSetNavItem(tab == swSetTabGeneral, "sw-nav-general", iconAppDefault, tr.SwSetNavGeneral, "", nil).OnClick(func() {
							a.swSetTab = swSetTabGeneral
							a.bumpModal()
						})

						var pathDot *style.Color
						if len(target.PathEntries) > 0 && !a.swSetPathLoading {
							if inSystemCount == len(target.PathEntries) {
								col := style.Palette.Success
								pathDot = &col
							} else {
								col := style.Palette.Warning
								pathDot = &col
							}
						}
						swSetNavItem(tab == swSetTabPath, "sw-nav-path", iconPathEnv, tr.SwSetNavPath, "", pathDot).OnClick(func() {
							a.swSetTab = swSetTabPath
							a.bumpModal()
						})

						var argsDot *style.Color
						if strings.TrimSpace(a.swSetArgs.Peek()) != "" || len(a.swSetAltArgs) > 0 {
							col := style.Palette.Accent
							argsDot = &col
						}
						swSetNavItem(tab == swSetTabArgs, "sw-nav-args", iconSliders, tr.SwSetNavArgs, "", argsDot).OnClick(func() {
							a.swSetTab = swSetTabArgs
							a.bumpModal()
						})

						presetBadge := ""
						if len(a.swSetPresets) > 0 {
							presetBadge = fmt.Sprintf("%d", len(a.swSetPresets))
						}
						var presetDot *style.Color
						if a.swSetPresetError != "" {
							col := style.Palette.Danger
							presetDot = &col
						}
						swSetNavItem(tab == swSetTabPresets, "sw-nav-presets", iconTerminal, tr.SwSetNavPresets, presetBadge, presetDot).OnClick(func() {
							a.swSetTab = swSetTabPresets
							a.bumpModal()
						})

						var portableDot *style.Color
						if a.swSetPortableData.Peek() {
							col := style.Palette.Success
							if len(a.swSetRunningProcs) > 0 {
								col = style.Palette.Warning
							}
							portableDot = &col
						}
						swSetNavItem(tab == swSetTabPortable, "sw-nav-portable", iconShield, tr.SwSetNavPortable, "", portableDot).OnClick(func() {
							a.swSetTab = swSetTabPortable
							a.bumpModal()
							a.refreshSoftwareRunningProcs(a.swSetTarget)
						})

						var envDot *style.Color
						if a.swSetEnvError != "" {
							col := style.Palette.Danger
							envDot = &col
						} else if strings.TrimSpace(a.swSetEnvText.Peek()) != "" {
							col := style.Palette.Accent
							envDot = &col
						}
						swSetNavItem(tab == swSetTabEnv, "sw-nav-env", iconCode, tr.SwSetNavEnv, "", envDot).OnClick(func() {
							a.swSetTab = swSetTabEnv
							a.bumpModal()
						})

						ui.Spacer()
					})
				})

				// 右侧内容区（按 tab 切换挂载，输入控件独立不失焦）
				ui.ScrollView().Key("sw-set-scroll").Style(
					style.Grow(1), style.MinWidth(0),
					style.Dynamic(func() style.Attr {
						_, bodyH, _ := calcDims()
						return style.Height(bodyH)
					}),
				).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(2, 12, 2, 2), style.Gap(12)).Children(func() {
						ui.DynamicOn(func() swSetTabID {
							_ = a.modalRev.Get()
							if a.swSetTab == "" {
								return swSetTabGeneral
							}
							return a.swSetTab
						}, func(tab swSetTabID) {
							switch tab {
							case swSetTabGeneral:
								a.renderSwSetGeneralTab(p, tr, monoFont, applyMainExecutable, applyFolderRename)
							case swSetTabPath:
								a.renderSwSetPathTab(p, tr)
							case swSetTabArgs:
								a.renderSwSetArgsTab(p, tr, monoFont)
							case swSetTabPresets:
								a.renderSwSetPresetsTab(p, tr, monoFont, commitPresetDraft)
							case swSetTabPortable:
								a.renderSwSetPortableTab(p, tr, monoFont)
							case swSetTabEnv:
								a.renderSwSetEnvTab(tr, calcDims)
							}
						})
					})
				})
			})

			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(p.cardBorder))

			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button(tr.SwSetClearLaunchConfig).Key("sw-set-clear").
					Disabled(func() bool {
						_ = a.modalRev.Get()
						return strings.TrimSpace(a.swSetArgs.Get()) == "" &&
							len(a.swSetAltArgs) == 0 &&
							strings.TrimSpace(a.swSetEnvText.Get()) == "" &&
							!a.swSetPortableData.Get() &&
							strings.TrimSpace(a.swSetPortableDataDir.Get()) == "" &&
							len(a.swSetPresets) == 0 &&
							strings.TrimSpace(a.swSetPresetName.Get()) == "" &&
							strings.TrimSpace(a.swSetPresetArgs.Get()) == ""
					}).OnClick(func() {
					a.swSetArgs.Set("")
					a.swSetAltArgs = nil
					a.swSetEnvText.Set("")
					a.swSetEnvError = ""
					a.swSetPortableData.Set(false)
					a.swSetPortableDataDir.Set("")
					a.swSetPresets = nil
					a.swSetPresetEditID = ""
					a.swSetPresetName.Set("")
					a.swSetPresetArgs.Set("")
					a.swSetPresetExe = ""
					a.swSetPresetError = ""
					a.bumpModal()
				})
				ui.Spacer()
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Button(tr.Cancel).Key("sw-set-cancel").OnClick(func() {
						a.swSettingsModalOpen.Set(false)
					})
					ui.PrimaryButton(tr.Save).Key("sw-set-save").OnClick(saveLaunchConfig)
				})
			})
		})
	})
}

func (a *App) renderSwSetGeneralTab(
	p appPalette,
	tr i18n.Strings,
	monoFont string,
	applyMainExecutable func(string),
	applyFolderRename func(),
) {
	// 1. 状态与快捷操作卡片
	ui.Dynamic(func() {
		_ = a.modalRev.Get()
		_ = a.metaRev.Get()
		target := a.swSetTarget
		ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(10), style.Width(style.Fill)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconAppDefault).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
				ui.Text(tr.SwSetGeneralOverview).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Spacer()
				if ver := formatVersionBadge(a.versionFor(target)); ver != "" {
					versionPillBadge(ver, i18n.Fmt(tr.HomeVersionTooltipFmt, a.versionFor(target)))
				}
				if target.RunAsAdmin {
					pillBadgeWithTip(tr.TileRunAsAdminBadge, p.warningTint, style.Palette.Warning, tr.TileRunAsAdminTip)
				}
				if target.IsExternal {
					pillBadge(tr.SwSetExternalBadge, p.accentTint, style.Palette.Accent)
				} else {
					if target.ArchiveExists {
						pillBadge(tr.TileArchiveExists, p.successTint, style.Palette.Success)
					} else {
						pillBadge(tr.TileArchiveNotExists, p.dangerTint, style.Palette.Danger)
					}
					if target.IsBackupArchive {
						pillBadge(tr.TileBackupDetected, p.accentTint, style.Palette.Accent)
					}
				}
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if !target.IsExternal && !target.InstallExists && (target.ArchiveExists || target.IsBackupArchive) {
					modalIconButton("sw-gen-rehost", iconRefresh, tr.HomeRehost, true).OnClick(func() {
						a.swSettingsModalOpen.Set(false)
						a.startRehostSoftware(target)
					})
				} else {
					modalIconButton("sw-gen-open", iconPlay, tr.Open, true).
						Disabled(!target.InstallExists || target.ExecutablePath == "").OnClick(func() {
						a.launchSoftware(target, "")
					})
				}
				if !target.IsExternal {
					modalIconButton("sw-gen-backup", iconRestore, tr.TileCreateBackup, false).
						Disabled(!target.InstallExists).OnClick(func() {
						a.swSettingsModalOpen.Set(false)
						a.runCreateBackupForSoftware(target)
					})
				}
				modalIconButton("sw-gen-startmenu", iconPin, tr.TileAddToStartMenu, false).
					Disabled(!target.InstallExists || target.ExecutablePath == "").OnClick(func() {
					a.runAddToStartMenu(target)
				})
				if !target.IsExternal && strings.TrimSpace(target.CatalogPackageID) != "" && a.catalogSvc != nil {
					ui.Show(a.setCatalogEnabled, func() {
						modalIconButton("sw-gen-catalog", iconPackage, tr.CatalogViewInCatalog, false).OnClick(func() {
							a.swSettingsModalOpen.Set(false)
							a.openSoftwareInCatalog(target)
						})
					})
				}
			})

			if !target.IsExternal && strings.TrimSpace(target.CatalogPackageID) != "" {
				sourceLabel := strings.TrimSpace(target.CatalogSourceID)
				if sourceLabel == "" {
					sourceLabel = target.CatalogPackageID
				} else {
					for _, src := range a.catalogSources {
						if src.ID == sourceLabel && strings.TrimSpace(src.Name) != "" {
							sourceLabel = src.Name
							break
						}
					}
					sourceLabel = sourceLabel + " / " + target.CatalogPackageID
				}
				verText := strings.TrimSpace(target.CatalogVersion)
				if verText == "" {
					verText = tr.CatalogBadgeInstalledNoVersion
				} else {
					verText = "v" + verText
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(iconPackage).Style(style.FontSize(13), style.TextColor(style.Palette.Accent))
					ui.Text(i18n.Fmt(tr.CatalogSourceMetaFmt, sourceLabel, verText)).
						Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				})
			}

			if target.InstallPath != "" {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(tr.SwSetInstallPathLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						ui.Text(target.InstallPath).Style(style.Font(monoFont), style.FontSize(11), style.SingleLine(true)).TruncateMiddle().Selectable()
					})
					modalIconButton("sw-gen-open-dir", iconFolder, tr.TileOpenFolder, false).Style(style.NoShrink(true)).OnClick(func() {
						a.openSoftwareInstallDir(target)
					})
				})
			}
			if target.IsExternal && target.ExternalRoot != "" && !winutil.SamePath(target.ExternalRoot, target.InstallPath) {
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					ui.Text(tr.SwSetExternalRootLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					ui.Text(target.ExternalRoot).Style(style.Font(monoFont), style.FontSize(11), style.SingleLine(true)).TruncateMiddle().Selectable()
				})
			}
			if !target.IsExternal && target.ArchivePath != "" {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(tr.SwSetArchivePathLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						ui.Text(target.ArchivePath).Style(style.Font(monoFont), style.FontSize(11), style.SingleLine(true)).TruncateMiddle().Selectable()
					})
					modalIconButton("sw-gen-open-arch", iconArchive, tr.TileOpenArchiveFolder, false).Style(style.NoShrink(true)).OnClick(func() {
						a.openSoftwareArchiveDir(target)
					})
				})
			}
		})
	})

	// 2. 主程序设置卡片
	ui.Dynamic(func() {
		_ = a.modalRev.Get()
		target := a.swSetTarget
		ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(8), style.Width(style.Fill)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconMainExe).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
				ui.Text(tr.SwSetMainExeSection).Style(style.FontSize(13), style.FontWeight(style.Bold))
			})
			if len(a.swSetExecChoices) > 1 {
				labels, labelToPath, selectedLabel := buildHelpExecChoices(a.swSetExecChoices, target.InstallPath, a.swSetMainExeChoice)
				selSig := ui.NewSignal(selectedLabel)
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Select(selSig, labels).Key("sw-main-exe-sel").Style(style.Grow(1)).OnChange(func() {
						if next, ok := labelToPath[selSig.Peek()]; ok {
							a.swSetMainExeChoice = next
							a.bumpModal()
						}
					})
					ui.Button(tr.SwSetMainExeApplyBtn).Key("sw-main-exe-apply").
						Disabled(a.swSetMainExeChoice == "" || winutil.SamePath(a.swSetMainExeChoice, target.ExecutablePath)).
						OnClick(func() {
							applyMainExecutable(a.swSetMainExeChoice)
						})
				})
			} else {
				exeText := target.ExecutablePath
				if exeText == "" {
					exeText = tr.TileNoExecutable
				}
				ui.Text(exeText).Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle().Selectable()
			}
		})
	})

	// 3. 修改软件文件夹 / 重命名快捷方式卡片（输入框独立不失焦）
	ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(8), style.Width(style.Fill)).Children(func() {
		renameCardTitle := tr.TileChangeFolderTitle
		renamePlaceholder := tr.TileNewFolderPlaceholder
		if a.swSetTarget.IsExternal {
			renameCardTitle = tr.RenameExternalTitle
			renamePlaceholder = tr.RenameExternalPlaceholder
		}
		renameInputDisabledFn := func() bool {
			_ = a.modalRev.Get()
			if a.swSetTarget.IsExternal {
				return a.swSetRenameBusy
			}
			return !a.swSetTarget.InstallExists || a.swSetRenameBusy
		}
		renameBtnDisabledFn := func() bool {
			_ = a.modalRev.Get()
			trimmed := strings.TrimSpace(a.swSetRenameInput.Get())
			if a.swSetTarget.IsExternal {
				return a.swSetRenameBusy || trimmed == "" || trimmed == a.displayNameFor(a.swSetTarget)
			}
			return !a.swSetTarget.InstallExists || a.swSetRenameBusy || trimmed == "" || trimmed == filepath.Base(a.swSetTarget.InstallPath)
		}
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(iconEdit).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
			ui.Text(renameCardTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.TextInput(a.swSetRenameInput).
				Placeholder(renamePlaceholder).
				OnChange(func() {
					if a.swSetRenameError != "" {
						a.swSetRenameError = ""
						a.bumpModal()
					}
				}).
				OnSubmit(func() {
					applyFolderRename()
				}).
				Key("sw-rename-input").
				Disabled(renameInputDisabledFn).
				Style(style.Grow(1))
			ui.Button(tr.SwSetRenameApplyBtn).Key("sw-rename-apply").
				Disabled(renameBtnDisabledFn).
				OnClick(applyFolderRename)
		})
		ui.Show(func() bool {
			_ = a.modalRev.Get()
			return a.swSetRenameError != ""
		}, func() {
			ui.Text(func() string {
				_ = a.modalRev.Get()
				return a.swSetRenameError
			}).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		})
	})

	// 4. 标签、备注、自定义图标与高级启动配置
	ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(10), style.Width(style.Fill)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(iconSettings).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
			ui.Text(tr.SwSetProfileSection).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Spacer()
			ui.Button(tr.TileAddToDesktop).Key("sw-set-desktop-lnk").OnClick(func() {
				a.runAddToDesktop(a.swSetTarget)
			})
		})

		// 自定义标签
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(tr.SwSetTagsLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.TextInput(a.swSetTags).
				Placeholder(tr.SwSetTagsPlaceholder).
				Key("sw-set-tags").
				Style(style.Width(style.Fill))
		})

		// 备注
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(tr.SwSetNotesLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.TextInput(a.swSetNotes).
				Placeholder(tr.SwSetNotesPlaceholder).
				Key("sw-set-notes").
				Style(style.Width(style.Fill))
		})

		// 自定义图标
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(tr.SwSetIconLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.Text(tr.SwSetIconDesc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.TextInput(a.swSetIconPath).
					Placeholder(tr.SwSetIconPlaceholder).
					Key("sw-set-icon").
					Style(style.Grow(1), style.MinWidth(0))
				ui.Button(tr.SwSetIconPick).Key("sw-set-icon-pick").OnClick(func() {
					if a.win == nil {
						return
					}
					a.runAsync(func() {
						files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Parent: a.win,
							Title:  tr.SwSetIconPick,
							Filters: []mygo.FileFilter{
								{Name: "Icons / Images", Extensions: []string{"png", "ico", "exe", "dll", "jpg", "jpeg", "webp"}},
							},
						})
						if err == nil && len(files) > 0 && strings.TrimSpace(files[0]) != "" {
							a.update(func() {
								a.swSetIconPath.Set(files[0])
							})
						}
					})
				})
				ui.Button(tr.SwSetIconClear).Key("sw-set-icon-clear").OnClick(func() {
					a.swSetIconPath.Set("")
				})
			})
		})

		// 自定义工作目录
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(tr.SwSetWorkDirLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.Text(tr.SwSetWorkDirDesc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.TextInput(a.swSetWorkDir).
					Placeholder(tr.SwSetWorkDirPlaceholder).
					Key("sw-set-workdir").
					Style(style.Grow(1), style.MinWidth(0))
				ui.Button(tr.Browse).Key("sw-set-workdir-browse").OnClick(func() {
					if a.win == nil {
						return
					}
					a.runAsync(func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Parent:    a.win,
							Title:     tr.SwSetWorkDirLabel,
							Directory: true,
						})
						if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
							a.update(func() {
								a.swSetWorkDir.Set(paths[0])
							})
						}
					})
				})
			})
		})

		// 默认以管理员身份运行
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(iconAdminShield).Style(style.FontSize(13), style.TextColor(style.Palette.Warning), style.NoShrink(true))
					ui.Text(tr.SwSetRunAsAdminLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
				})
				ui.Text(tr.SwSetRunAsAdminDesc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.swSetRunAsAdmin, "").Key("sw-set-run-admin").Label(tr.SwSetRunAsAdminLabel)
		})
	})

	// 5. 移除或删除危险操作区
	ui.Row().Style(
		style.Padding(12), style.Radius(10), style.Background(p.dangerTint),
		style.BorderWidth(1), style.BorderColor(style.Palette.Danger.Alpha(0.28)),
		style.Gap(10), style.Align(style.Center), style.Width(style.Fill),
	).Children(func() {
		dangerDesc := tr.SwSetDangerDesc
		dangerBtnLabel := tr.Delete
		if a.swSetTarget.IsExternal {
			dangerDesc = tr.SwSetDangerExternalDesc
			dangerBtnLabel = tr.RemoveShortcut
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(tr.SwSetDangerSection).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Danger))
			ui.Text(dangerDesc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
		})
		ui.Button(dangerBtnLabel).Key("sw-set-delete").Style(style.TextColor(style.Palette.Danger)).OnClick(func() {
			target := a.swSetTarget
			a.swSettingsModalOpen.Set(false)
			a.openDeleteSoftwareModal(target)
		})
	})
}

func (a *App) renderSwSetPathTab(p appPalette, tr i18n.Strings) {
	ui.Dynamic(func() {
		_ = a.modalRev.Get()
		target := a.swSetTarget

		var checkedDirs []string
		for _, dir := range a.swSetPathCandidates {
			key := strings.ToLower(winutil.NormalizePathEntry(dir))
			if a.swSetPathChecked[key] {
				checkedDirs = append(checkedDirs, dir)
			}
		}
		inSystemCount := 0
		for _, dir := range target.PathEntries {
			key := strings.ToLower(winutil.NormalizePathEntry(dir))
			if a.swSetPathInSystem[key] {
				inSystemCount++
			}
		}

		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconPathEnv).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
				ui.Text(tr.SwSetPathSection).Style(style.FontSize(14), style.FontWeight(style.Bold))
				ui.Spacer()
				if a.swSetPathLoading {
					ui.Spinner().Style(style.Width(14), style.Height(14))
				} else if len(target.PathEntries) > 0 {
					if inSystemCount == len(target.PathEntries) {
						pillBadge(tr.SwSetPathRegistered, p.successTint, style.Palette.Success)
					} else {
						pillBadge(tr.SwSetPathOutOfSync, p.warningTint, style.Palette.Warning)
					}
				} else {
					pillBadge(tr.SwSetPathUnregistered, p.subtleBg, style.Palette.TextMuted)
				}
			})

			ui.Text(tr.SwSetPathDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))

			ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(8)).Children(func() {
				for _, dir := range a.swSetPathCandidates {
					norm := winutil.NormalizePathEntry(dir)
					key := strings.ToLower(norm)
					exists := false
					if st, err := os.Stat(norm); err == nil && st.IsDir() {
						exists = true
					}
					label := formatPathCandidateLabel(norm, target.InstallPath, target.ExecutablePath, tr, exists)
					cbSig := ui.NewSignal(a.swSetPathChecked[key])
					ui.Column().Style(style.Gap(2)).Children(func() {
						ui.Checkbox(cbSig, label).Key("sw-path-cb-" + key).OnChange(func() {
							a.swSetPathChecked[key] = cbSig.Peek()
							a.bumpModal()
						})
						txtColor := style.Palette.TextMuted
						if !exists {
							txtColor = style.Palette.Warning
						}
						ui.Text(norm).Style(style.FontSize(11), style.TextColor(txtColor), style.PaddingStart(24)).Selectable()
					})
				}
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button(tr.SwSetPathAddSubdir).Key("sw-path-add-sub").
					Disabled(a.swSetPathBusy || !target.InstallExists).OnClick(func() {
					win := a.win
					title := tr.SwSetPathAddSubdir
					defaultDir := target.InstallPath
					a.runAsync(func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Parent:      win,
							Title:       title,
							DefaultPath: defaultDir,
							Directory:   true,
						})
						if err != nil || len(paths) == 0 {
							return
						}
						picked := winutil.NormalizePathEntry(paths[0])
						if picked == "" {
							return
						}
						a.update(func() {
							if !winutil.PathListContains(a.swSetPathCandidates, picked) {
								a.swSetPathCandidates = append(a.swSetPathCandidates, picked)
							}
							a.swSetPathChecked[strings.ToLower(picked)] = true
							a.refreshSoftwareUserPathPresence()
						})
					})
				})

				regLabel := tr.SwSetPathRegisterBtn
				if len(target.PathEntries) > 0 {
					regLabel = tr.SwSetPathUpdateBtn
				}
				ui.PrimaryButton(regLabel).Key("sw-path-register").
					Disabled(a.swSetPathBusy || len(checkedDirs) == 0).OnClick(func() {
					dirs := slices.Clone(checkedDirs)
					a.swSetPathBusy = true
					a.bumpModal()
					a.runAsync(func() {
						synced, err := a.softwareSvc.RegisterSoftwarePath(target.ID, dirs)
						a.update(func() {
							a.swSetPathBusy = false
							if err != nil {
								a.bumpModal()
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.swSetTarget.PathEntries = slices.Clone(synced)
							a.toast(a.tr().Success, i18n.Fmt(a.tr().SwSetPathRegisteredFmt, len(synced)))
							a.refreshSoftwareUserPathPresence()
							a.reloadHome()
						})
					})
				})

				ui.Button(tr.SwSetPathUnregisterBtn).Key("sw-path-remove").
					Disabled(a.swSetPathBusy || len(target.PathEntries) == 0).OnClick(func() {
					a.swSetPathBusy = true
					a.bumpModal()
					a.runAsync(func() {
						_, err := a.softwareSvc.UnregisterSoftwarePath(target.ID)
						a.update(func() {
							a.swSetPathBusy = false
							if err != nil {
								a.bumpModal()
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.swSetTarget.PathEntries = nil
							a.toast(a.tr().Success, i18n.Fmt(a.tr().SwSetPathRemovedFmt, a.displayNameFor(target)))
							a.refreshSoftwareUserPathPresence()
							a.reloadHome()
						})
					})
				})
			})
		})
	})
}

func (a *App) renderSwSetArgsTab(p appPalette, tr i18n.Strings, monoFont string) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Icon(iconSliders).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
		ui.Text(tr.SwSetArgsSection).Style(style.FontSize(14), style.FontWeight(style.Bold))
	})
	ui.Text(tr.SwSetArgsHint).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))

	// 目标程序选择
	if len(a.swSetExecChoices) > 1 {
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			labels, labelToKey, selectedLabel := buildArgsExecOptions(a.swSetExecChoices, a.swSetTarget, a.swSetArgsExe, tr)
			selSig := ui.NewSignal(selectedLabel)
			ui.Column().Style(style.Gap(4), style.Width(style.Fill)).Children(func() {
				ui.Text(tr.SwSetArgsTargetExe).Style(style.FontSize(12), style.FontWeight(style.Bold))
				ui.Select(selSig, labels).Key("sw-args-exe-sel").Style(style.Width(style.Fill)).OnChange(func() {
					if nextKey, ok := labelToKey[selSig.Peek()]; ok {
						a.swSetArgsExe = nextKey
						a.bumpModal()
					}
				})
			})
		})
	}

	// 参数输入框（按当前目标程序切换，避免打字重建）
	ui.DynamicOn(func() string {
		_ = a.modalRev.Get()
		return a.swSetArgsExe
	}, func(argsExe string) {
		if argsExe == "" {
			ui.TextInput(a.swSetArgs).
				Placeholder(tr.SwSetArgsPlaceholder).
				Key("sw-set-args-main").
				Style(style.Width(style.Fill))
		} else {
			altSig := ui.NewSignal(a.swSetAltArgs[argsExe])
			ui.TextInput(altSig).
				Placeholder(tr.SwSetArgsPlaceholder).
				OnChange(func() {
					val := altSig.Peek()
					if strings.TrimSpace(val) == "" {
						delete(a.swSetAltArgs, argsExe)
					} else {
						if a.swSetAltArgs == nil {
							a.swSetAltArgs = make(map[string]string)
						}
						a.swSetAltArgs[argsExe] = val
					}
					a.bumpModal()
				}).
				Key("sw-set-args-alt-" + argsExe).
				Style(style.Width(style.Fill))
		}
	})

	// 命令行预览
	ui.Dynamic(func() {
		_ = a.modalRev.Get()
		mainArgs := a.swSetArgs.Get()
		target := a.swSetTarget
		var preview string
		if a.swSetArgsExe == "" {
			preview = winutil.FormatHelpCommandLine(target.ExecutablePath, mainArgs)
		} else {
			resolvedExe := software.ResolveSoftwareExecutablePath(target, a.swSetArgsExe)
			preview = winutil.FormatHelpCommandLine(resolvedExe, a.swSetAltArgs[a.swSetArgsExe])
		}
		if preview != "" {
			ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(6), style.Width(style.Fill)).Children(func() {
				ui.Text(tr.SwSetArgsPreviewLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				ui.Text(preview).Style(style.Font(monoFont), style.FontSize(12), style.Width(style.Fill)).Selectable()
			})
		}

		if len(a.swSetAltArgs) > 0 {
			altKeys := make([]string, 0, len(a.swSetAltArgs))
			for k, v := range a.swSetAltArgs {
				if strings.TrimSpace(v) != "" {
					altKeys = append(altKeys, k)
				}
			}
			sort.Strings(altKeys)
			if len(altKeys) > 0 {
				ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
					ui.Text(tr.SwSetArgsAltSummary).Style(style.FontSize(12), style.FontWeight(style.Bold))
					for _, k := range altKeys {
						kCopy := k
						val := a.swSetAltArgs[kCopy]
						ui.Row().Key("sw-alt-arg-row-"+kCopy).Style(style.Padding(8, 10), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(kCopy).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
								ui.Text(val).Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
							})
							iconButton("sw-alt-arg-edit-"+kCopy, iconEdit, tr.SwSetPresetEdit, false, false, nil).OnClick(func() {
								a.swSetArgsExe = kCopy
								a.bumpModal()
							})
							iconButton("sw-alt-arg-del-"+kCopy, iconX, tr.Delete, false, true, nil).OnClick(func() {
								delete(a.swSetAltArgs, kCopy)
								a.bumpModal()
							})
						})
					}
				})
			}
		}
	})
}

func (a *App) renderSwSetPresetsTab(
	p appPalette,
	tr i18n.Strings,
	monoFont string,
	commitPresetDraft func() bool,
) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Icon(iconTerminal).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
		ui.Text(tr.SwSetPresetsSection).Style(style.FontSize(14), style.FontWeight(style.Bold))
		ui.Show(func() bool {
			_ = a.modalRev.Get()
			return len(a.swSetPresets) > 0
		}, func() {
			ui.Row().Style(style.Padding(2, 8), style.Radius(999), style.Background(p.accentTint), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return fmt.Sprintf("%d", len(a.swSetPresets))
				}).Style(style.FontSize(11), style.TextColor(style.Palette.Accent), style.SingleLine(true))
			})
		})
	})
	ui.Text(tr.SwSetPresetsDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))

	// 纵向全宽表单卡片（输入框固定不失焦）
	ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(8), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Gap(4), style.Width(style.Fill)).Children(func() {
			ui.Text(tr.SwSetPresetNameLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.TextInput(a.swSetPresetName).
				Placeholder(tr.SwSetPresetNamePlaceholder).
				OnChange(func() {
					if a.swSetPresetError != "" {
						a.swSetPresetError = ""
						a.bumpModal()
					}
				}).
				Key("sw-preset-name").
				Style(style.Width(style.Fill))
		})
		if len(a.swSetExecChoices) > 1 {
			ui.Dynamic(func() {
				_ = a.modalRev.Get()
				labels, labelToKey, selectedLabel := buildPresetExecOptions(a.swSetExecChoices, a.swSetTarget, a.swSetPresetExe, tr)
				selSig := ui.NewSignal(selectedLabel)
				ui.Column().Style(style.Gap(4), style.Width(style.Fill)).Children(func() {
					ui.Text(tr.SwSetPresetTargetExe).Style(style.FontSize(12), style.FontWeight(style.Bold))
					ui.Select(selSig, labels).Key("sw-preset-exe-sel").Style(style.Width(style.Fill)).OnChange(func() {
						if nextKey, ok := labelToKey[selSig.Peek()]; ok {
							a.swSetPresetExe = nextKey
							a.bumpModal()
						}
					})
				})
			})
		}
		ui.Column().Style(style.Gap(4), style.Width(style.Fill)).Children(func() {
			ui.Text(tr.SwSetPresetArgsLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.TextInput(a.swSetPresetArgs).
				Placeholder(tr.SwSetPresetArgsPlaceholder).
				OnChange(func() {
					if a.swSetPresetError != "" {
						a.swSetPresetError = ""
						a.bumpModal()
					}
				}).
				OnSubmit(func() {
					commitPresetDraft()
				}).
				Key("sw-preset-args").
				Style(style.Width(style.Fill))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.swSetPresetError != ""
			}, func() {
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return a.swSetPresetError
				}).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
			})
			ui.Spacer()
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.swSetPresetEditID != ""
			}, func() {
				ui.Button(tr.Cancel).Key("sw-preset-cancel").OnClick(func() {
					a.swSetPresetEditID = ""
					a.swSetPresetName.Set("")
					a.swSetPresetArgs.Set("")
					a.swSetPresetExe = ""
					a.swSetPresetError = ""
					a.bumpModal()
				})
			})
			ui.PrimaryButton(func() string {
				_ = a.modalRev.Get()
				if a.swSetPresetEditID != "" {
					return tr.SwSetPresetUpdateBtn
				}
				return tr.SwSetPresetAddBtn
			}).Key("sw-preset-add").OnClick(func() {
				commitPresetDraft()
			})
		})
	})

	// 预设列表
	ui.Dynamic(func() {
		_ = a.modalRev.Get()
		_ = a.launcherRev.Get()
		if len(a.swSetPresets) == 0 {
			ui.Text(tr.SwSetPresetEmpty).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
			for i := 0; i < len(a.swSetPresets); i++ {
				idx := i
				preset := a.swSetPresets[idx]
				borderCol := p.cardBorder
				if preset.ID == a.swSetPresetEditID {
					borderCol = style.Palette.Accent.Alpha(0.55)
				}
				ui.Row().Key("sw-preset-row-"+preset.ID).Style(style.Padding(8, 10), style.Radius(8), style.Background(p.card), style.BorderWidth(1), style.BorderColor(borderCol), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Text(preset.Name).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
							if preset.ExecutablePath != "" {
								pillBadge(filepath.Base(preset.ExecutablePath), p.subtleBg, style.Palette.TextMuted)
							}
						})
						if preset.Args != "" {
							ui.Text(preset.Args).Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
						} else {
							ui.Text(tr.SwSetPresetNoArgs).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						}
					})
					ui.Row().Style(style.Gap(2), style.NoShrink(true), style.Align(style.Center)).Children(func() {
						savedPreset := slices.ContainsFunc(a.swSetTarget.LaunchPresets, func(pr model.LaunchPreset) bool {
							return pr.ID == preset.ID
						})
						pinnedPreset := savedPreset && launcher.IsPresetPinned(a.launcherLayout, a.swSetTarget.ID, preset.ID)
						pinTip := tr.LauncherPinPresetAction
						var pinAccent *style.Color
						if !savedPreset {
							pinTip = tr.LauncherPinPresetSaveFirst
						} else if pinnedPreset {
							pinTip = tr.LauncherUnpinPresetAction
							acc := style.Palette.Accent
							pinAccent = &acc
						}
						iconButton("sw-preset-pin-"+preset.ID, iconTiles, pinTip, !savedPreset, false, pinAccent).OnClick(func() {
							if !savedPreset {
								return
							}
							cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
							swID := a.swSetTarget.ID
							prID := preset.ID
							a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
								if pinnedPreset {
									return launcher.UnpinPresetTile(cur, swID, prID, cols)
								}
								return launcher.PinPresetTile(cur, swID, prID, launcher.DefaultGroupID, cols)
							})
						})
						iconButton("sw-preset-up-"+preset.ID, iconUp, tr.SwSetPresetMoveUp, idx == 0, false, nil).OnClick(func() {
							if idx > 0 && idx < len(a.swSetPresets) {
								a.swSetPresets[idx-1], a.swSetPresets[idx] = a.swSetPresets[idx], a.swSetPresets[idx-1]
								a.bumpModal()
							}
						})
						iconButton("sw-preset-down-"+preset.ID, iconDown, tr.SwSetPresetMoveDown, idx == len(a.swSetPresets)-1, false, nil).OnClick(func() {
							if idx >= 0 && idx < len(a.swSetPresets)-1 {
								a.swSetPresets[idx], a.swSetPresets[idx+1] = a.swSetPresets[idx+1], a.swSetPresets[idx]
								a.bumpModal()
							}
						})
						iconButton("sw-preset-edit-"+preset.ID, iconEdit, tr.SwSetPresetEdit, false, false, nil).OnClick(func() {
							a.swSetPresetEditID = preset.ID
							a.swSetPresetName.Set(preset.Name)
							a.swSetPresetArgs.Set(preset.Args)
							a.swSetPresetExe = preset.ExecutablePath
							a.swSetPresetError = ""
							a.bumpModal()
						})
						iconButton("sw-preset-del-"+preset.ID, iconTrash, tr.Delete, false, true, nil).OnClick(func() {
							if idx >= 0 && idx < len(a.swSetPresets) {
								a.swSetPresets = append(a.swSetPresets[:idx], a.swSetPresets[idx+1:]...)
							}
							if a.swSetPresetEditID == preset.ID {
								a.swSetPresetEditID = ""
								a.swSetPresetName.Set("")
								a.swSetPresetArgs.Set("")
								a.swSetPresetExe = ""
								a.swSetPresetError = ""
							}
							a.bumpModal()
						})
					})
				})
			}
		})
	})
}

func (a *App) renderSwSetPortableTab(p appPalette, tr i18n.Strings, monoFont string) {
	// 1. 便携数据隔离主卡片（一键开关 + 隔离目录 + 自动注入预览）
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(12, 14),
		style.Radius(10),
		style.Background(p.subtleBg),
		style.BorderWidth(1),
		style.BorderColor(p.cardBorder),
		style.Gap(10),
	).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Width(style.Fill)).Children(func() {
			ui.Icon(iconShield).Style(style.FontSize(16), style.TextColor(style.Palette.Accent), style.NoShrink(true))
			ui.Text(tr.SwSetPortableTitle).Style(style.FontSize(14), style.FontWeight(style.Bold), style.SingleLine(true))
			ui.Show(func() bool {
				return a.swSetPortableData.Get()
			}, func() {
				pillBadge(tr.SwSetPortableEnabledTag, p.successTint, style.Palette.Success)
			})
			ui.Spacer()
			ui.Switch(a.swSetPortableData, "").Key("sw-set-portable-switch").OnChange(func() {
				a.refreshSoftwareRunningProcs(a.swSetTarget)
			})
		})

		ui.Text(tr.SwSetPortableDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))

		// 后台运行进程状态检测条 / 警告卡片
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			procs := a.swSetRunningProcs
			if len(procs) > 0 {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(10, 12),
					style.Radius(8),
					style.Background(p.warningTint),
					style.BorderWidth(1),
					style.BorderColor(style.Palette.Warning.Alpha(0.4)),
					style.Gap(6),
				).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Width(style.Fill)).Children(func() {
						ui.Icon(iconAlertTriangle).Style(style.FontSize(16), style.TextColor(style.Palette.Warning), style.NoShrink(true))
						ui.Text(i18n.Fmt(tr.SwSetPortableRunningTitleFmt, len(procs))).
							Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.Warning), style.Grow(1), style.MinWidth(0))
					})
					ui.Text(tr.SwSetPortableRunningDesc).
						Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.Width(style.Fill))
					ui.Text(i18n.Fmt(tr.SwSetPortableRunningProcsFmt, winutil.FormatRunningProcessesSummary(procs, 3))).
						Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill)).Selectable()
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Button(tr.SwSetPortableKillBtn).Key("sw-set-kill-procs").
							Disabled(a.swSetProcsBusy || a.swSetProcsLoading).
							Style(style.Height(26), style.Padding(0, 10), style.FontSize(11)).
							OnClick(func() {
								a.killSoftwareSettingsBackgroundProcs()
							})
						ui.Button(tr.SwSetPortableRecheckBtn).Key("sw-set-recheck-procs").
							Disabled(a.swSetProcsBusy || a.swSetProcsLoading).
							Style(style.Height(26), style.Padding(0, 10), style.FontSize(11)).
							OnClick(func() {
								a.refreshSoftwareRunningProcs(a.swSetTarget)
							})
					})
				})
				return
			}

			ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Width(style.Fill)).Children(func() {
				if a.swSetProcsLoading {
					ui.Spinner().Style(style.Width(13), style.Height(13))
					ui.Text(tr.SwSetPortableCheckingMsg).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1))
				} else {
					ui.Icon(iconCheck).Style(style.FontSize(13), style.TextColor(style.Palette.Success), style.NoShrink(true))
					ui.Text(tr.SwSetPortableNoRunningMsg).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
					ui.Button(tr.SwSetPortableRecheckBtn).Key("sw-set-recheck-procs").
						Style(style.Height(24), style.Padding(0, 8), style.FontSize(11), style.NoShrink(true)).
						OnClick(func() {
							a.refreshSoftwareRunningProcs(a.swSetTarget)
						})
				}
			})
		})

		ui.Show(func() bool {
			return a.swSetPortableData.Get()
		}, func() {
			defaultDir := a.softwareSvc.DefaultPortableDataDir(a.swSetTarget)
			ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
				ui.Text(tr.SwSetPortableDirLabel).Style(style.FontSize(12), style.FontWeight(style.Medium))
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Width(style.Fill)).Children(func() {
					ui.TextInput(a.swSetPortableDataDir).
						Placeholder(defaultDir).
						Key("sw-set-portable-dir").
						Style(style.Grow(1), style.MinWidth(0))
					ui.Button(tr.SwSetPortableBrowse).Key("sw-set-portable-browse").Style(style.NoShrink(true)).OnClick(func() {
						win := a.win
						title := tr.SwSetPortablePickTitle
						startPath := a.softwareSvc.ResolvePortableDataDirInput(a.swSetTarget, a.swSetPortableDataDir.Peek())
						if startPath != "" {
							if st, err := os.Stat(startPath); err != nil || !st.IsDir() {
								startPath = filepath.Dir(startPath)
							}
						}
						a.runAsync(func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Parent:      win,
								Title:       title,
								DefaultPath: startPath,
								Directory:   true,
							})
							if err != nil || len(paths) == 0 {
								return
							}
							a.update(func() {
								a.swSetPortableDataDir.Set(filepath.Clean(paths[0]))
								a.bumpModal()
							})
						})
					})
					ui.Button(tr.SwSetPortableReset).Key("sw-set-portable-reset").
						Disabled(func() bool {
							return strings.TrimSpace(a.swSetPortableDataDir.Get()) == ""
						}).Style(style.NoShrink(true)).OnClick(func() {
						a.swSetPortableDataDir.Set("")
						a.bumpModal()
					})
					ui.Button(tr.SwSetPortableOpenDir).Key("sw-set-portable-open").Style(style.NoShrink(true)).OnClick(func() {
						resolved := a.softwareSvc.ResolvePortableDataDirInput(a.swSetTarget, a.swSetPortableDataDir.Peek())
						if strings.TrimSpace(resolved) == "" {
							return
						}
						a.runAsync(func() {
							ensured, err := winutil.EnsurePortableDataDirs(resolved)
							if err != nil {
								a.update(func() {
									a.logAndToastError(a.tr().Error, err)
								})
								return
							}
							if openErr := winutil.OpenDirectory(ensured); openErr != nil {
								a.update(func() {
									a.logAndToastError(a.tr().Error, openErr)
								})
							}
						})
					})
				})

				// 自动注入环境变量实时预览
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(8, 10),
					style.Radius(8),
					style.Background(p.card),
					style.BorderWidth(1),
					style.BorderColor(p.cardBorder),
					style.Gap(3),
				).Children(func() {
					ui.Text(tr.SwSetPortablePreviewTitle).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
					previewLine := func(fn func(profileDir, appDataDir, localAppDataDir string) string) {
						ui.Text(func() string {
							_ = a.modalRev.Get()
							resolved := a.softwareSvc.ResolvePortableDataDirInput(a.swSetTarget, a.swSetPortableDataDir.Get())
							profileDir, appDataDir, localAppDataDir := winutil.PortableDataSubdirs(resolved)
							return fn(profileDir, appDataDir, localAppDataDir)
						}).Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle().Selectable()
					}
					previewLine(func(profileDir, _, _ string) string { return "USERPROFILE  = " + profileDir })
					previewLine(func(_, appDataDir, _ string) string { return "APPDATA      = " + appDataDir })
					previewLine(func(_, _, localAppDataDir string) string { return "LOCALAPPDATA = " + localAppDataDir })
					previewLine(func(profileDir, _, _ string) string { return "HOME         = " + profileDir })
					ui.Text(tr.SwSetPortableOverrideNote).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})
		})
	})

	// 2. 原理说明与非沙箱提示卡片
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(12, 14),
		style.Radius(10),
		style.Background(p.card),
		style.BorderWidth(1),
		style.BorderColor(p.cardBorder),
		style.Gap(6),
	).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Icon(iconInfo).Style(style.FontSize(14), style.TextColor(style.Palette.Accent), style.NoShrink(true))
			ui.Text(tr.SwSetPortableScopeTitle).Style(style.FontSize(12), style.FontWeight(style.Bold))
			pillBadge(tr.SwSetPortableNotSandboxBadge, p.warningTint, style.Palette.Warning)
		})
		ui.Text(tr.SwSetPortableScopeHow).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
		ui.Text(tr.SwSetPortableScopeNotSandbox).Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.Width(style.Fill))
		ui.Text(tr.SwSetPortableScopeTip).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
	})
}

func (a *App) renderSwSetEnvTab(tr i18n.Strings, calcDims func() (float32, float32, float32)) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Icon(iconCode).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
		ui.Text(tr.SwSetEnvSection).Style(style.FontSize(14), style.FontWeight(style.Bold))
	})
	ui.Text(tr.SwSetEnvHint).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
	ui.TextArea(a.swSetEnvText).
		Placeholder(tr.SwSetEnvPlaceholder).
		OnChange(func() {
			if a.swSetEnvError != "" {
				a.swSetEnvError = ""
				a.bumpModal()
			}
		}).
		Key("sw-set-env").
		Style(
			style.Width(style.Fill),
			style.Dynamic(func() style.Attr {
				_, bodyH, _ := calcDims()
				return style.Height(max(float32(180), bodyH-110))
			}),
		)
	ui.Show(func() bool {
		_ = a.modalRev.Get()
		return a.swSetEnvError != ""
	}, func() {
		ui.Text(func() string {
			_ = a.modalRev.Get()
			return a.swSetEnvError
		}).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
	})
}

func (a *App) portableRunningModalView() {
	tr := a.tr()

	ui.Dialog(a.portableRunningModalOpen, func(panel ui.Element) {
		panel.Key("modal-portable-running")
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			p := palette()
			sw := a.portableRunningSw
			procs := a.portableRunningProcs
			target := a.portableRunningTarget
			args := a.portableRunningArgs
			preset := a.portableRunningPreset
			portableDir := a.portableRunningDir

			ui.Column().Style(style.Width(500), style.Gap(12)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Box().Style(style.Width(34), style.Height(34), style.Radius(8), style.Background(p.warningTint), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
						ui.Icon(iconAlertTriangle).Style(style.FontSize(18), style.TextColor(style.Palette.Warning))
					})
					ui.Text(tr.PortableLaunchWarnTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
				})

				ui.Text(i18n.Fmt(tr.PortableLaunchWarnDescFmt, a.displayNameFor(sw), len(procs))).
					Style(style.FontSize(13), style.Width(style.Fill))

				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(10, 12),
					style.Radius(8),
					style.Background(p.subtleBg),
					style.BorderWidth(1),
					style.BorderColor(p.cardBorder),
					style.Gap(4),
				).Children(func() {
					ui.Text(i18n.Fmt(tr.SwSetPortableRunningProcsFmt, winutil.FormatRunningProcessesSummary(procs, 4))).
						Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill)).Selectable()
				})

				ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Wrap(true)).Children(func() {
					ui.Button(tr.Cancel).Key("portable-run-cancel").
						Disabled(a.portableRunningBusy).
						OnClick(func() {
							a.portableRunningModalOpen.Set(false)
						})
					ui.Button(tr.PortableLaunchContinueBtn).Key("portable-run-continue").
						Disabled(a.portableRunningBusy).
						OnClick(func() {
							a.portableRunningModalOpen.Set(false)
							a.executeSoftwareLaunch(sw, target, args, preset, portableDir)
						})
					ui.PrimaryButton(tr.PortableLaunchRestartBtn).Key("portable-run-restart").
						Disabled(a.portableRunningBusy).
						OnClick(func() {
							pids := make([]uint32, 0, len(procs))
							for _, pr := range procs {
								pids = append(pids, pr.PID)
							}
							a.portableRunningBusy = true
							a.bumpModal()
							a.runAsync(func() {
								terminated, failed, _ := a.terminateProcesses(pids)
								a.update(func() {
									a.portableRunningBusy = false
									a.portableRunningModalOpen.Set(false)
									if a.isolatedLaunches != nil {
										delete(a.isolatedLaunches, sw.ID)
									}
									if len(failed) > 0 {
										a.toast(a.tr().Warning, i18n.Fmt(a.tr().SwSetPortableKillPartialFmt, terminated, len(failed)))
									}
									a.executeSoftwareLaunch(sw, target, args, preset, portableDir)
								})
							})
						})
				})
			})
		})
	})
}

func buildArgsExecOptions(choices []string, target model.Software, selectedKey string, tr i18n.Strings) ([]string, map[string]string, string) {
	labels := make([]string, 0, len(choices))
	labelToKey := make(map[string]string, len(choices))
	var selectedLabel string

	for _, p := range choices {
		rel := software.NormalizeRelativeExecutablePath(target.InstallPath, p)
		isMain := target.ExecutablePath != "" && winutil.SamePath(p, target.ExecutablePath)
		key := rel
		lbl := rel
		if isMain {
			key = ""
			lbl = rel + " (" + tr.SwSetArgsMainTag + ")"
		}
		if _, exists := labelToKey[lbl]; exists {
			lbl = p
		}
		labels = append(labels, lbl)
		labelToKey[lbl] = key
		if key == "" && selectedKey == "" {
			selectedLabel = lbl
		} else if key != "" && strings.EqualFold(key, selectedKey) {
			selectedLabel = lbl
		}
	}
	if selectedLabel == "" && len(labels) > 0 {
		selectedLabel = labels[0]
	}
	return labels, labelToKey, selectedLabel
}

func buildPresetExecOptions(choices []string, target model.Software, selectedKey string, tr i18n.Strings) ([]string, map[string]string, string) {
	followLabel := i18n.Fmt(tr.SwSetPresetFollowMainFmt, filepath.Base(target.ExecutablePath))
	labels := []string{followLabel}
	labelToKey := map[string]string{followLabel: ""}
	selectedLabel := followLabel

	for _, p := range choices {
		if target.ExecutablePath != "" && winutil.SamePath(p, target.ExecutablePath) {
			continue
		}
		rel := software.NormalizeRelativeExecutablePath(target.InstallPath, p)
		lbl := rel
		if _, exists := labelToKey[lbl]; exists {
			lbl = p
		}
		labels = append(labels, lbl)
		labelToKey[lbl] = rel
		if selectedKey != "" && strings.EqualFold(rel, selectedKey) {
			selectedLabel = lbl
		}
	}
	return labels, labelToKey, selectedLabel
}

func swSetNavItem(active bool, key string, ico *ui.SVG, label, badgeText string, dotColor *style.Color) ui.Element {
	p := palette()

	stateAttr := style.Hover(style.Background(style.Palette.SurfaceHover))
	if active {
		stateAttr = style.Background(p.accentTint)
	}
	btn := ui.ButtonBase().Key(key).Style(
		style.Height(36), style.Width(style.Fill), style.Radius(8),
		style.Justify(style.Start), style.Align(style.Center),
		style.Padding(0, 10), style.Gap(8), style.Cursor(style.CursorPointer),
		stateAttr,
	).Label(label)
	if active {
		btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			barH := float32(14)
			painter.Fill(ui.Rect{
				X: r.X + 2,
				Y: r.Y + (r.H-barH)/2,
				W: 3,
				H: barH,
			}, style.Palette.Accent, 1.5)
		})
	}

	btn.Children(func() {
		fg := style.Palette.Text
		iconColor := style.Palette.TextMuted
		weightAttr := style.Attr{}
		if active {
			fg = style.Palette.Accent
			iconColor = style.Palette.Accent
			weightAttr = style.FontWeight(style.Bold)
		}
		ui.Icon(ico).Style(style.FontSize(14), style.TextColor(iconColor), style.NoShrink(true))
		ui.Text(label).Style(style.FontSize(12), style.TextColor(fg), weightAttr, style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		if badgeText != "" {
			bg := p.card
			badgeFg := style.Palette.TextMuted
			if active {
				bg = style.Palette.Accent.Alpha(0.18)
				badgeFg = style.Palette.Accent
			}
			ui.Row().Style(style.Padding(1, 6), style.Radius(999), style.Background(bg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Text(badgeText).Style(style.FontSize(10), style.TextColor(badgeFg), style.SingleLine(true))
			})
		} else if dotColor != nil {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(999), style.Background(*dotColor), style.NoShrink(true))
		}
	})
	return btn
}

func formatPathCandidateLabel(dir, installPath, exePath string, tr i18n.Strings, exists bool) string {
	label := dir
	if installPath != "" && winutil.SamePath(dir, installPath) {
		label = ". (" + tr.SwSetPathRootTag + ")"
	} else if installPath != "" && winutil.IsPathUnderOrEqual(dir, installPath) {
		if rel, err := filepath.Rel(installPath, dir); err == nil && rel != "" {
			label = rel
		}
	}
	if exePath != "" && winutil.SamePath(dir, filepath.Dir(exePath)) && !winutil.SamePath(dir, installPath) {
		label += " (" + tr.SwSetPathExeDirTag + ")"
	}
	if !exists {
		label += " [" + tr.SwSetPathMissingTag + "]"
	}
	return label
}
