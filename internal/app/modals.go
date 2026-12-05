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
	"github.com/egoist/mygo/ui"
)

func (a *App) modalsView(c *ui.Context) {
	a.busyModalView(c)
	a.infoModalView(c)
	a.selectExecutableModalView(c)
	a.duplicateModalView(c)
	a.deleteModalView(c)
	a.renameFolderModalView(c)
	a.softwareSettingsModalView(c)
	a.programHelpModalView(c)
	a.scanConfirmModalView(c)
	a.scanProgressModalView(c)
	a.associationModalView(c)
	a.manualLinkModalView(c)
	a.createBackupModalView(c)
	a.extensionsModalView(c)
	a.unsavedSettingsModalView(c)
	a.updateModalView(c)
	a.reinstallConfirmModalView(c)
	a.changelogModalView(c)
	a.devIconTestModalView(c)
	a.externalFolderModalView(c)
	a.batchDeleteModalView(c)
	a.batchNewGroupModalView(c)
	a.launcherModalsView(c, false)
}

func (a *App) busyModalView(c *ui.Context) {
	if !a.busyOpen {
		return
	}
	if ui.Modal(c.Key("modal-busy"), &a.busyOpen, func() {
		ui.Row(c).Gap(12).Padding(6, 4).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Size(22, 22)
			ui.Text(c, a.busyMsg).FontSize(14)
		})
	}).Dismissed() {
		// 忙碌进度弹窗禁止外部点击或 Escape 意外关闭
		a.busyOpen = true
	}
}

func (a *App) infoModalView(c *ui.Context) {
	if !a.infoModalOpen {
		return
	}
	tr := a.tr()
	ui.Modal(c.Key("modal-info"), &a.infoModalOpen, func() {
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, a.infoModalTitle).FontSize(16).Bold()
			ui.Scroll(c.Key("modal-info-scroll")).MaxHeight(320).Children(func() {
				ui.Text(c, a.infoModalBody).FontSize(13).Selectable()
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.PrimaryButton(c.Key("modal-info-ok"), tr.OK).Clicked() {
					a.infoModalOpen = false
				}
			})
		})
	})
}

func (a *App) selectExecutableModalView(c *ui.Context) {
	if !a.selectExeOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()

	cancelAction := func() {
		a.selectExeOpen = false
		if a.selectExeMode == "add" && a.selectExePending != nil {
			pending := *a.selectExePending
			a.selectExePending = nil
			a.runAsync(func() {
				a.softwareSvc.CancelPendingAddition(pending)
			})
		} else if a.selectExeMode == "rehost" && a.selectExePending != nil {
			pending := *a.selectExePending
			a.selectExePending = nil
			// 仅清理临时解压的安装目录，不删除源归档
			pending.CreatedArchive = false
			a.runAsync(func() {
				a.softwareSvc.CancelPendingAddition(pending)
			})
		}
	}

	if ui.Modal(c.Key("modal-select-exe"), &a.selectExeOpen, func() {
		p := paletteOf(t)
		ui.Column(c).Width(500).Gap(12).Children(func() {
			ui.Text(c, tr.DialogSelectExecutable).FontSize(16).Bold()
			ui.Scroll(c.Key("modal-exe-scroll")).MaxHeight(320).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					ui.RadioGroup(c, func() {
						for _, path := range a.selectExePaths {
							pCopy := path
							meta := a.ensureExeMeta(pCopy)
							label := filepath.Base(pCopy)
							if meta != nil && meta.desc != "" {
								label = fmt.Sprintf("%s  (%s)", meta.desc, filepath.Base(pCopy))
							}
							selected := a.selectExeChoice == pCopy
							optRow := ui.Row(c.Key("exe-opt-"+pCopy)).Padding(10, 12).Radius(9).Gap(10).
								AlignItems(ui.Center).Cursor(ui.CursorPointer)
							switch {
							case selected:
								optRow.Background(p.accentTint).Border(1, t.Accent.Alpha(0.45))
							case optRow.Hovered():
								optRow.Background(t.SurfaceHover).Border(1, p.cardBorder)
							default:
								optRow.Background(p.subtleBg).Border(1, p.cardBorder)
							}
							optRow.Children(func() {
								ui.Radio(c, &a.selectExeChoice, pCopy, "")
								ui.Box(c).Size(28, 28).Radius(7).Background(p.card).Center().Shrink(0).Children(func() {
									if meta != nil && meta.icon != nil {
										ui.Image(c, meta.icon).Size(20, 20).Fit(ui.Contain)
									} else {
										ui.Icon(c, iconAppDefault).FontSize(16).TextColor(t.TextMuted)
									}
								})
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Row(c).Gap(6).MinWidth(0).AlignItems(ui.Center).Children(func() {
										ui.Text(c, label).FontSize(13).Bold().SingleLine().MinWidth(0)
										if meta != nil && meta.version != "" {
											versionPillBadge(c, formatVersionBadge(meta.version), i18n.Fmt(tr.HomeVersionTooltipFmt, meta.version))
										}
									})
									ui.Text(c, pCopy).FontSize(11).TextColor(t.TextMuted).TruncateMiddle().SingleLine()
								})
							})
							if optRow.Clicked() {
								a.selectExeChoice = pCopy
							}
						}
					})
				})
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("exe-cancel"), tr.Cancel).Clicked() {
					cancelAction()
				}
				if ui.PrimaryButton(c.Key("exe-confirm"), tr.Confirm).Disabled(a.selectExeChoice == "").Clicked() {
					chosen := a.selectExeChoice
					mode := a.selectExeMode
					pending := a.selectExePending
					targetID := a.selectExeTargetID
					a.selectExeOpen = false
					a.selectExePending = nil
					a.busyOpen = true
					a.busyMsg = tr.HomeInstallingSoftware

					a.runAsync(func() {
						var err error
						switch mode {
						case "add":
							if pending != nil {
								err = a.softwareSvc.CompleteSoftwareAddition(*pending, chosen)
							}
						case "rehost":
							if pending != nil {
								err = a.softwareSvc.CompleteSoftwareRehost(pending.ExistingSoftwareID, pending.InstallPath, pending.ArchivePath, chosen)
							}
						case "change":
							err = a.softwareSvc.UpdateSoftwareExecutable(targetID, chosen)
						}
						a.update(func() {
							a.busyOpen = false
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.toast(a.tr().Success, filepath.Base(chosen))
							if a.page == pageArchive || a.page == pageBackup {
								a.reloadArchives()
							} else {
								a.reloadHome()
							}
						})
					})
				}
			})
		})
	}).Dismissed() {
		cancelAction()
	}
}

func (a *App) duplicateModalView(c *ui.Context) {
	if !a.dupModalOpen || a.dupInfo == nil {
		return
	}
	t := c.Theme()
	tr := a.tr()
	info := *a.dupInfo

	isReplaceFlow := info.IsVersionUpdate && info.ExistingManagedSoftware != nil
	var curVer, newVer string
	if info.CurrentVersion != "" {
		curVer = info.CurrentVersion
	} else if info.ExistingManagedSoftware != nil {
		curVer = a.versionForPath(info.ExistingManagedSoftware.ExecutablePath)
	}
	if info.IncomingVersion != "" {
		newVer = info.IncomingVersion
	} else if info.SourceType == software.SourceExecutable && info.SourcePath != "" {
		newVer = a.versionForPath(info.SourcePath)
	}
	verCmp := software.CompareVersions(newVer, curVer)

	modalTitle := tr.DupDetected
	modalHelp := i18n.Fmt(tr.DupHelpFmt, info.IntendedName)
	renameHint := tr.DupRenameHint
	renameBtnText := tr.DupRenameAdd
	backupOverwriteBtnText := tr.DupBackupOverwrite
	overwriteBtnText := tr.DupOverwrite
	if isReplaceFlow {
		oldDisplayName := a.displayNameFor(*info.ExistingManagedSoftware)
		if verCmp > 0 {
			modalTitle = tr.DupUpdateTitle
			modalHelp = i18n.Fmt(tr.DupUpdateHelpFmt, oldDisplayName)
		} else {
			modalTitle = tr.DupReplaceTitle
			modalHelp = i18n.Fmt(tr.DupReplaceHelpFmt, oldDisplayName)
		}
		renameHint = tr.DupKeepBothHint
		renameBtnText = tr.DupKeepBothAdd
		backupOverwriteBtnText = tr.DupBackupReplace
		overwriteBtnText = tr.DupReplace
	}

	ui.Modal(c.Key("modal-dup"), &a.dupModalOpen, func() {
		ui.Column(c).Width(520).Gap(12).Children(func() {
			ui.Text(c, modalTitle).FontSize(16).Bold()
			ui.Text(c, modalHelp).FontSize(13)

			ui.Column(c).Padding(12, 14).Radius(10).Background(paletteOf(t).subtleBg).Border(1, paletteOf(t).cardBorder).Gap(4).Children(func() {
				if info.ExistingManagedSoftware != nil {
					ui.Text(c, "• "+i18n.Fmt(tr.DupExistingFmt, info.ExistingManagedSoftware.Name, filepath.Base(info.ExistingManagedSoftware.InstallPath))).FontSize(12)
				}
				switch {
				case curVer != "" && newVer != "":
					line := "• " + i18n.Fmt(tr.DupVersionCompareFmt, formatVersionBadge(curVer), formatVersionBadge(newVer))
					verColor := t.Accent
					if verCmp < 0 {
						line += tr.DupVersionOlderSuffix
						verColor = t.Warning
					} else if strings.EqualFold(curVer, newVer) || verCmp == 0 && strings.EqualFold(formatVersionBadge(curVer), formatVersionBadge(newVer)) {
						line += tr.DupVersionSameSuffix
					}
					ui.Text(c, line).FontSize(12).TextColor(verColor)
				case curVer != "":
					ui.Text(c, "• "+i18n.Fmt(tr.DupCurrentVersionFmt, formatVersionBadge(curVer))).FontSize(12)
				case newVer != "":
					ui.Text(c, "• "+i18n.Fmt(tr.DupIncomingVersionFmt, formatVersionBadge(newVer))).FontSize(12)
				}
				if isReplaceFlow && info.SourcePath != "" {
					ui.Text(c, "• "+i18n.Fmt(tr.DupIncomingFileFmt, filepath.Base(info.SourcePath))).FontSize(12)
				}
				if isReplaceFlow && info.ExistingManagedSoftware != nil && info.ExistingManagedSoftware.InstallPath != "" {
					ui.Text(c, "• "+i18n.Fmt(tr.DupOldInstallDirFmt, info.ExistingManagedSoftware.InstallPath)).FontSize(12)
				} else {
					if info.InstallDirExists {
						ui.Text(c, "• "+i18n.Fmt(tr.DupInstallDirFmt, info.TargetInstallPath)).FontSize(12)
					}
					if info.ArchiveExists {
						ui.Text(c, "• "+i18n.Fmt(tr.DupArchiveFmt, filepath.Base(info.TargetArchivePath))).FontSize(12)
					}
				}
			})

			ui.Text(c, renameHint).FontSize(13)
			ui.TextInput(c.Key("dup-rename-input"), &a.dupRename).AutoFocus()

			ui.Row(c).Gap(8).Justify(ui.End).Wrap().Children(func() {
				if ui.Button(c.Key("dup-cancel"), tr.Cancel).Clicked() {
					a.dupModalOpen = false
					a.dupInfo = nil
				}
				if ui.Button(c.Key("dup-rename-btn"), renameBtnText).
					Disabled(strings.TrimSpace(a.dupRename) == "").Clicked() {
					newName := strings.TrimSpace(a.dupRename)
					fromMgr := a.dupFromArchiveManager
					a.dupModalOpen = false
					a.dupInfo = nil
					a.busyOpen = true
					a.busyMsg = tr.HomeProcessingFiles
					a.runAsync(func() {
						res := a.softwareSvc.ResolveDuplicateAddition(info, false, newName)
						a.update(func() {
							a.busyOpen = false
							a.handleAddResult(res, fromMgr)
						})
					})
				}
				if info.InstallDirExists {
					if ui.Button(c.Key("dup-bak-over"), backupOverwriteBtnText).Clicked() {
						fromMgr := a.dupFromArchiveManager
						a.dupModalOpen = false
						a.dupInfo = nil
						a.busyOpen = true
						a.busyMsg = tr.HomeRestoring
						a.runAsync(func() {
							var err error
							var createdBackup string
							if info.ExistingManagedSoftware != nil && info.ExistingManagedSoftware.InstallPath != "" {
								createdBackup, err = a.softwareSvc.CreateBackupForSoftware(*info.ExistingManagedSoftware)
							} else {
								createdBackup, err = a.softwareSvc.CreateBackupFromDirectory(info.TargetInstallPath, filepath.Base(info.TargetInstallPath))
							}
							if err != nil {
								a.update(func() {
									a.busyOpen = false
									a.showInfo(a.tr().Error, err.Error())
								})
								return
							}
							if info.ExistingManagedSoftware != nil && createdBackup != "" {
								cp := *info.ExistingManagedSoftware
								cp.BackupPath = createdBackup
								info.ExistingManagedSoftware = &cp
							}
							res := a.softwareSvc.ResolveDuplicateAddition(info, true, "")
							a.update(func() {
								a.busyOpen = false
								a.handleAddResult(res, fromMgr)
							})
						})
					}
				}
				if ui.PrimaryButton(c.Key("dup-overwrite"), overwriteBtnText).Clicked() {
					fromMgr := a.dupFromArchiveManager
					a.dupModalOpen = false
					a.dupInfo = nil
					a.busyOpen = true
					a.busyMsg = tr.HomeProcessingFiles
					a.runAsync(func() {
						res := a.softwareSvc.ResolveDuplicateAddition(info, true, "")
						a.update(func() {
							a.busyOpen = false
							a.handleAddResult(res, fromMgr)
						})
					})
				}
			})
		})
	})
}

func (a *App) deleteModalView(c *ui.Context) {
	if !a.deleteModalOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()
	target := a.deleteTarget

	ui.Modal(c.Key("modal-delete"), &a.deleteModalOpen, func() {
		ui.Column(c).Width(420).Gap(12).Children(func() {
			if a.deleteIsArchiveMgr {
				title := tr.ArchiveDeleteArchive
				hint := tr.ArchiveDeleteArchiveHint
				if a.deleteIsBackup {
					title = tr.ArchiveDeleteBackup
					hint = tr.ArchiveDeleteBackupHint
				}
				ui.Text(c, title).FontSize(16).Bold()
				ui.Text(c, hint).FontSize(13)
				ui.Text(c, target.Name).FontSize(12).TextColor(t.TextMuted).Selectable()
			} else if target.IsExternal {
				ui.Text(c, i18n.Fmt(tr.DeleteExternalTitleFmt, a.displayNameFor(target))).FontSize(16).Bold()
				ui.Text(c, tr.DeleteExternalHint).FontSize(13)
				if len(target.PathEntries) > 0 {
					p := paletteOf(t)
					ui.Row(c).Padding(8, 10).Radius(8).Background(p.accentTint).
						Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconPathEnv).FontSize(14).TextColor(t.Accent).Shrink(0)
						ui.Text(c, i18n.Fmt(tr.DeletePathCleanupHintFmt, len(target.PathEntries))).
							FontSize(12).TextColor(t.Text).Grow(1)
					})
				}
			} else {
				ui.Text(c, i18n.Fmt(tr.DeleteSoftwareFmt, target.Name)).FontSize(16).Bold()
				if target.Status != model.StatusManaged {
					kind := tr.HomeUnknownFolder
					if target.Status == model.StatusUnknownArchive {
						kind = tr.HomeUnknownArchiveFile
					}
					ui.Text(c, i18n.Fmt(tr.DeleteUnmanagedFmt, kind)).FontSize(13)
				} else {
					ui.Text(c, tr.DeleteManagedHint).FontSize(13)
					ui.Checkbox(c.Key("del-cb-dir"), &a.deleteInstallDir, tr.DeleteInstallDir).
						Disabled(!target.InstallExists)
					ui.Checkbox(c.Key("del-cb-arch"), &a.deleteArchive, tr.DeleteArchive).
						Disabled(!target.ArchiveExists)
					if len(target.PathEntries) > 0 {
						p := paletteOf(t)
						ui.Row(c).Padding(8, 10).Radius(8).Background(p.accentTint).
							Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconPathEnv).FontSize(14).TextColor(t.Accent).Shrink(0)
							ui.Text(c, i18n.Fmt(tr.DeletePathCleanupHintFmt, len(target.PathEntries))).
								FontSize(12).TextColor(t.Text).Grow(1)
						})
					}
				}
			}

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("del-cancel"), tr.Cancel).Clicked() {
					a.deleteModalOpen = false
				}
				confirmLabel := tr.Delete
				if !a.deleteIsArchiveMgr && target.IsExternal {
					confirmLabel = tr.RemoveShortcut
				}
				delBtn := ui.PrimaryButton(c.Key("del-confirm"), confirmLabel).Background(t.Danger)
				if delBtn.Clicked() {
					isMgr := a.deleteIsArchiveMgr
					delDir := a.deleteInstallDir && !target.IsExternal
					delArch := a.deleteArchive && !target.IsExternal
					a.deleteModalOpen = false
					a.busyOpen = true
					a.busyMsg = tr.HomeDeleting

					a.runAsync(func() {
						var err error
						if isMgr {
							err = a.softwareSvc.DeleteArchiveFile(target.ArchivePath)
						} else {
							err = a.softwareSvc.DeleteSoftware(target, delDir, delArch)
						}
						a.update(func() {
							a.busyOpen = false
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.toast(a.tr().Success, target.Name)
							if isMgr {
								a.reloadArchives()
							} else {
								a.reloadHome()
							}
						})
					})
				}
			})
		})
	})
}

func (a *App) renameFolderModalView(c *ui.Context) {
	if !a.renameModalOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()
	target := a.renameTarget

	submit := func() {
		newName := strings.TrimSpace(a.renameInput)
		if newName == "" {
			return
		}
		a.renameModalOpen = false
		a.busyOpen = true
		if target.IsExternal {
			a.busyMsg = tr.HomeProcessingFiles
		} else {
			a.busyMsg = tr.TileMigrating
		}

		a.runAsync(func() {
			var err error
			if target.IsExternal {
				err = a.softwareSvc.RenameExternalSoftware(target.ID, newName)
			} else {
				err = a.softwareSvc.RenameSoftwareFolder(target, newName)
			}
			a.update(func() {
				a.busyOpen = false
				if err != nil {
					if target.IsExternal {
						a.showInfo(a.tr().Error, i18n.Fmt(a.tr().RenameExternalFailedFmt, err.Error()))
					} else {
						a.showInfo(a.tr().Error, i18n.Fmt(a.tr().TileMigrateFailedFmt, err.Error()))
					}
					return
				}
				if target.IsExternal {
					a.toast(a.tr().Success, a.tr().RenameExternalSuccess)
				} else {
					a.toast(a.tr().Success, a.tr().TileMigrateSuccess)
				}
				a.reloadHome()
			})
		})
	}

	title := tr.TileChangeFolderTitle
	label := tr.TileNewFolderName
	placeholder := tr.TileNewFolderPlaceholder
	if target.IsExternal {
		title = tr.RenameExternalTitle
		label = tr.RenameExternalLabel
		placeholder = tr.RenameExternalPlaceholder
	}

	ui.Modal(c.Key("modal-rename"), &a.renameModalOpen, func() {
		ui.Column(c).Width(440).Gap(10).Children(func() {
			ui.Text(c, title).FontSize(16).Bold()
			if target.IsExternal {
				ui.Text(c, tr.RenameExternalHint).FontSize(12).TextColor(t.TextMuted)
			}
			ui.Text(c, tr.TileCurrentPath).FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, target.InstallPath).FontSize(12).Selectable()
			ui.Text(c, label).FontSize(13).Bold()
			if ui.TextInput(c.Key("rename-input"), &a.renameInput).
				Placeholder(placeholder).AutoFocus().Submitted() {
				submit()
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("rename-cancel"), tr.Cancel).Clicked() {
					a.renameModalOpen = false
				}
				if ui.PrimaryButton(c.Key("rename-ok"), tr.Confirm).
					Disabled(strings.TrimSpace(a.renameInput) == "").Clicked() {
					submit()
				}
			})
		})
	})
}

func (a *App) scanConfirmModalView(c *ui.Context) {
	if !a.scanConfirmOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()
	installPath := a.settingsSvc.GetInstallPath()

	ui.Modal(c.Key("modal-scan-confirm"), &a.scanConfirmOpen, func() {
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, tr.ScanArchiveTitle).FontSize(16).Bold()
			ui.Text(c, i18n.Fmt(tr.ScanArchiveHintFmt, installPath)).FontSize(13)
			if a.scanCreateBackup {
				ui.Text(c, i18n.Fmt(tr.ScanArchiveBackupOnFmt, a.scanBackupDirText)).FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, tr.ScanArchiveBackupOff).FontSize(12).TextColor(t.TextMuted)
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Switch(c.Key("scan-toggle"), &a.scanCreateBackup).Label(tr.ScanArchiveToggle)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.ScanArchiveToggle).FontSize(13).Bold()
					ui.Text(c, tr.ScanArchiveToggleHint).FontSize(11).TextColor(t.TextMuted)
				})
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("scan-cancel"), tr.Cancel).Clicked() {
					a.scanConfirmOpen = false
				}
				if ui.PrimaryButton(c.Key("scan-start"), tr.ScanArchiveStart).Clicked() {
					a.startBatchScan()
				}
			})
		})
	})
}

func (a *App) scanProgressModalView(c *ui.Context) {
	if !a.scanProgressOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()
	progress := -1.0
	percent := 0
	if a.scanTotal > 0 {
		progress = float64(a.scanDone) / float64(a.scanTotal)
		percent = int(progress * 100)
	}
	if ui.Modal(c.Key("modal-scan-progress"), &a.scanProgressOpen, func() {
		ui.Column(c).Width(400).Gap(10).Children(func() {
			ui.Text(c, tr.ScanScanning).FontSize(15).Bold()
			ui.Progress(c, progress)
			ui.Text(c, i18n.Fmt(tr.ScanProgressFmt, a.scanDone, a.scanTotal, percent)).FontSize(12).TextColor(t.TextMuted)
			if a.scanCurrent != "" {
				ui.Text(c, i18n.Fmt(tr.ScanCurrentFmt, a.scanCurrent)).FontSize(12).SingleLine()
			}
		})
	}).Dismissed() {
		a.scanProgressOpen = true
	}
}

func (a *App) associationModalView(c *ui.Context) {
	if !a.assocModalOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()

	ui.Modal(c.Key("modal-assoc"), &a.assocModalOpen, func() {
		ui.Column(c).Width(540).Gap(12).Children(func() {
			ui.Text(c, i18n.Fmt(tr.AssocFoundFmt, len(a.assocSuggestions))).FontSize(16).Bold()
			ui.Text(c, tr.AssocHint).FontSize(13).TextColor(t.TextMuted)

			ui.Scroll(c.Key("assoc-scroll")).MaxHeight(340).Children(func() {
				ui.Column(c).Gap(10).Children(func() {
					for _, s := range a.assocSuggestions {
						enabled := a.assocEnabled[s.InstallPath]
						selectedPath := a.assocSelected[s.InstallPath]

						labels := make([]string, len(s.Candidates))
						labelToPath := make(map[string]string, len(s.Candidates))
						selectedLabel := ""
						for i, cand := range s.Candidates {
							lbl := filepath.Base(cand)
							labels[i] = lbl
							labelToPath[lbl] = cand
							if cand == selectedPath {
								selectedLabel = lbl
							}
						}
						if selectedLabel == "" && len(labels) > 0 {
							selectedLabel = labels[0]
						}

						ui.Column(c.Key("assoc-"+s.InstallPath)).Padding(10, 12).Radius(8).
							Background(t.Surface).Border(1, t.Border).Gap(8).Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								if ui.Switch(c.Key("assoc-sw-"+s.InstallPath), &enabled).Label(s.DisplayName).Changed() {
									a.assocEnabled[s.InstallPath] = enabled
								}
								ui.Text(c, s.DisplayName).FontSize(13).Bold().Grow(1).MinWidth(0).SingleLine()
							})
							if ui.Select(c.Key("assoc-sel-"+s.InstallPath), &selectedLabel, labels).
								Disabled(!enabled || len(labels) <= 1).Changed() {
								a.assocSelected[s.InstallPath] = labelToPath[selectedLabel]
							}
						})
					}
				})
			})

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("assoc-skip"), tr.AssocSkipAll).Clicked() {
					summary := a.assocSummaryText
					a.assocModalOpen = false
					a.showInfo(tr.ScanSummaryTitle, summary)
					a.reloadHome()
				}
				if ui.PrimaryButton(c.Key("assoc-apply"), tr.AssocApply).Clicked() {
					resolutions := make([]software.ArchiveAssociationResolution, 0, len(a.assocSuggestions))
					for _, s := range a.assocSuggestions {
						sel := ""
						if a.assocEnabled[s.InstallPath] {
							sel = a.assocSelected[s.InstallPath]
						}
						resolutions = append(resolutions, software.ArchiveAssociationResolution{
							InstallPath:         s.InstallPath,
							SelectedArchivePath: sel,
						})
					}
					createBak := a.assocCreateBackup
					summary := a.assocSummaryText
					a.assocModalOpen = false
					a.busyOpen = true
					a.busyMsg = tr.HomeProcessingFiles

					a.runAsync(func() {
						err := a.softwareSvc.ApplyArchiveAssociations(resolutions, createBak)
						a.update(func() {
							a.busyOpen = false
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.showInfo(a.tr().ScanSummaryTitle, summary)
							a.reloadHome()
						})
					})
				}
			})
		})
	})
}

func (a *App) manualLinkModalView(c *ui.Context) {
	if !a.linkModalOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()
	title := tr.ArchiveLinkArchive
	if a.linkIsBackup {
		title = tr.ArchiveLinkBackup
	}

	labels := make([]string, 0, len(a.linkNameToID))
	for k := range a.linkNameToID {
		labels = append(labels, k)
	}
	slices.Sort(labels)

	ui.Modal(c.Key("modal-link"), &a.linkModalOpen, func() {
		ui.Column(c).Width(420).Gap(12).Children(func() {
			ui.Text(c, title).FontSize(16).Bold()
			ui.Text(c, a.linkTarget.Name).FontSize(12).TextColor(t.TextMuted).SingleLine()
			ui.Select(c.Key("link-sw-sel"), &a.linkSelectedName, labels)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if a.linkCurrentlyLinked {
					if ui.Button(c.Key("link-unlink"), tr.ArchiveUnlinkAction).TextColor(t.Danger).Clicked() {
						archPath := a.linkTarget.ArchivePath
						a.linkModalOpen = false
						a.runAsync(func() {
							err := a.softwareSvc.UnlinkArchiveFromSoftware(archPath)
							a.update(func() {
								if err != nil {
									a.showInfo(a.tr().Error, err.Error())
									return
								}
								a.toast(a.tr().Success, a.tr().ArchiveUnlinkSuccess)
								a.reloadArchives()
								a.reloadHome()
							})
						})
					}
				}
				ui.Spacer(c)
				if ui.Button(c.Key("link-cancel"), tr.Cancel).Clicked() {
					a.linkModalOpen = false
				}
				if ui.PrimaryButton(c.Key("link-ok"), tr.ArchiveLinkAction).Clicked() {
					swID := a.linkNameToID[a.linkSelectedName]
					archPath := a.linkTarget.ArchivePath
					a.linkModalOpen = false
					a.runAsync(func() {
						err := a.softwareSvc.LinkArchiveToSoftware(swID, archPath)
						a.update(func() {
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.toast(a.tr().Success, a.tr().ArchiveLinkSuccess)
							a.reloadArchives()
							a.reloadHome()
						})
					})
				}
			})
		})
	})
}

func (a *App) createBackupModalView(c *ui.Context) {
	if !a.backupModalOpen {
		return
	}
	tr := a.tr()

	labels := make([]string, 0, len(a.backupNameToID))
	for k := range a.backupNameToID {
		labels = append(labels, k)
	}
	slices.Sort(labels)

	ui.Modal(c.Key("modal-create-backup"), &a.backupModalOpen, func() {
		ui.Column(c).Width(420).Gap(12).Children(func() {
			ui.Text(c, tr.ArchiveCreateBackup).FontSize(16).Bold()
			ui.Select(c.Key("bak-sw-sel"), &a.backupSelectedName, labels)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("bak-cancel"), tr.Cancel).Clicked() {
					a.backupModalOpen = false
				}
				if ui.PrimaryButton(c.Key("bak-ok"), tr.Add).Clicked() {
					swID := a.backupNameToID[a.backupSelectedName]
					var chosen model.Software
					for _, m := range a.backupManaged {
						if m.ID == swID {
							chosen = m
							break
						}
					}
					a.backupModalOpen = false
					a.busyOpen = true
					a.busyMsg = tr.ArchiveCreatingBackup

					a.runAsync(func() {
						path, err := a.softwareSvc.CreateBackupForSoftware(chosen)
						a.update(func() {
							a.busyOpen = false
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.toast(a.tr().Success, i18n.Fmt(a.tr().ArchiveBackupCreatedFmt, filepath.Base(path)))
							a.reloadArchives()
						})
					})
				}
			})
		})
	})
}

func (a *App) extensionsModalView(c *ui.Context) {
	if !a.extModalOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()

	addCustom := func() {
		norm := settings.NormalizeExtensions([]string{a.extCustom})
		if len(norm) == 0 {
			a.extError = tr.SettingsExtInvalid
			return
		}
		v := norm[0]
		if a.extDraft[v] {
			a.extError = tr.SettingsExtExists
			return
		}
		a.extDraft[v] = true
		a.extCustom = ""
		a.extError = ""
	}

	ui.Modal(c.Key("modal-exts"), &a.extModalOpen, func() {
		ui.Column(c).Width(420).Gap(12).Children(func() {
			ui.Text(c, tr.SettingsSelectExtensions).FontSize(16).Bold()

			ui.Text(c, tr.SettingsCommonExtensions).FontSize(13).Bold()
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, ext := range settings.CommonExecutableExtensions {
					extCopy := ext
					checked := a.extDraft[extCopy]
					if ui.Toggle(c.Key("ext-tog-"+extCopy), &checked, "."+extCopy).Changed() {
						if checked {
							a.extDraft[extCopy] = true
						} else {
							delete(a.extDraft, extCopy)
						}
						a.extError = ""
					}
				}
			})

			ui.Text(c, tr.SettingsCustomExtensions).FontSize(13).Bold()
			ui.Row(c).Gap(8).Children(func() {
				if ui.TextInput(c.Key("ext-custom-in"), &a.extCustom).
					Placeholder(tr.SettingsExtPlaceholder).Grow(1).Submitted() {
					addCustom()
				}
				if ui.Button(c.Key("ext-custom-add"), tr.Add).Clicked() {
					addCustom()
				}
			})
			if a.extError != "" {
				ui.Text(c, a.extError).FontSize(12).TextColor(t.Danger)
			}

			// 已选列表
			selected := make([]string, 0, len(a.extDraft))
			for k, on := range a.extDraft {
				if on {
					selected = append(selected, k)
				}
			}
			slices.Sort(selected)
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, ext := range selected {
					extCopy := ext
					ui.Row(c.Key("ext-sel-"+extCopy)).Padding(4, 10).Radius(999).
						Background(t.Surface).Border(1, t.Border).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "."+extCopy).FontSize(12)
						rmBtn := ui.ButtonBase(c.Key("ext-del-"+extCopy)).Size(16, 16).Radius(8).Center().
							Label(tr.Remove)
						rmColor := applyHoverIconStyle(rmBtn, t, false, false, nil)
						rmBtn.Children(func() {
							ui.Icon(c, iconX).FontSize(11).TextColor(rmColor)
						})
						if rmBtn.Clicked() {
							delete(a.extDraft, extCopy)
						}
					})
				}
			})

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("ext-cancel"), tr.Cancel).Clicked() {
					a.extModalOpen = false
				}
				if ui.PrimaryButton(c.Key("ext-ok"), tr.Confirm).Clicked() {
					if len(selected) == 0 {
						a.extError = tr.SettingsExtSelectAtLeastOne
						return
					}
					a.setExts = settings.NormalizeExtensions(selected)
					a.extModalOpen = false
					a.saveExecutableSettings()
				}
			})
		})
	})
}

func (a *App) unsavedSettingsModalView(c *ui.Context) {
	if !a.unsavedModalOpen {
		return
	}
	tr := a.tr()
	ui.Modal(c.Key("modal-unsaved"), &a.unsavedModalOpen, func() {
		ui.Column(c).Width(420).Gap(12).Children(func() {
			ui.Text(c, tr.SettingsUnsavedTitle).FontSize(16).Bold()
			ui.Text(c, tr.SettingsUnsavedMessage).FontSize(13)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("unsaved-cancel"), tr.Cancel).Clicked() {
					a.unsavedModalOpen = false
				}
				if ui.Button(c.Key("unsaved-discard"), tr.SettingsDiscardChanges).Clicked() {
					a.unsavedModalOpen = false
					a.loadSettingsSnapshot()
					a.navigateNow(a.pendingNavPage)
				}
				if ui.PrimaryButton(c.Key("unsaved-save"), tr.SettingsSaveAndContinue).Clicked() {
					if a.saveAllSettings() {
						a.unsavedModalOpen = false
						a.navigateNow(a.pendingNavPage)
					}
				}
			})
		})
	})
}

func (a *App) updateModalView(c *ui.Context) {
	if !a.updateModalOpen || a.updateInfo == nil {
		return
	}
	t := c.Theme()
	tr := a.tr()
	info := a.updateInfo

	ui.Modal(c.Key("modal-update"), &a.updateModalOpen, func() {
		winW, winH := c.Size()
		if winW <= 0 {
			winW = 1020
		}
		if winH <= 0 {
			winH = 720
		}
		maxModalW := max(float32(320), winW-72)
		modalW := min(max(winW*0.54, 480), 680)
		if modalW > maxModalW {
			modalW = maxModalW
		}
		notesH := min(max(winH-360, 170), 340)

		ui.Column(c).Width(modalW).Gap(12).Children(func() {
			ui.Text(c, i18n.Fmt(tr.UpdateNewVersionFmt, info.Version)).FontSize(16).Bold()
			ui.Text(c, tr.UpdateContent).FontSize(13).Bold()
			ui.Scroll(c.Key("update-notes-scroll")).Height(notesH).FillWidth().Padding(12).Radius(10).
				Background(paletteOf(t).subtleBg).Border(1, paletteOf(t).cardBorder).Children(func() {
				a.renderChangelogBody(c, "update-notes-body", info.Changelog)
			})

			if a.updateDownloading || a.updateInstalling || a.updateStatus != "" {
				ui.Column(c).Gap(6).Children(func() {
					statusColor := t.TextMuted
					if a.updateFailed {
						statusColor = t.Danger
					}
					ui.Text(c, a.updateStatus).FontSize(12).TextColor(statusColor)
					if a.updateDownloading || a.updateInstalling {
						ui.Progress(c, a.updateProgress)
						ui.Row(c).Justify(ui.End).Children(func() {
							ui.Text(c, fmtPercent(a.updateProgress)).FontSize(11).TextColor(t.TextMuted)
						})
					}
				})
			}

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("upd-cancel"), tr.Cancel).Clicked() {
					if a.updateCancel != nil {
						a.updateCancel()
						a.updateCancel = nil
					}
					a.updateModalOpen = false
				}
				if !a.updateDownloading && !a.updateInstalling {
					btnText := tr.UpdateDownloadBtn
					if a.updateFailed {
						btnText = tr.Retry
					}
					if ui.PrimaryButton(c.Key("upd-start"), btnText).Clicked() {
						a.startDownloadAndInstallUpdate()
					}
				}
			})
		})
	})
}

func (a *App) reinstallConfirmModalView(c *ui.Context) {
	if !a.reinstallConfirmOpen {
		return
	}
	tr := a.tr()
	switch ui.AlertDialog(c.Key("modal-reinstall"), &a.reinstallConfirmOpen,
		tr.SettingsReinstallConfirm, tr.SettingsReinstallMessage,
		tr.Cancel, tr.SettingsReinstallButton) {
	case 1:
		a.startCheckForUpdate(true, false)
	}
}

func (a *App) devIconTestModalView(c *ui.Context) {
	if !a.devIconModalOpen || a.devIconBmp == nil {
		return
	}
	t := c.Theme()
	tr := a.tr()

	ui.Modal(c.Key("modal-dev-icon"), &a.devIconModalOpen, func() {
		p := paletteOf(t)
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, tr.DevIconTest).FontSize(16).Bold()
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, tr.DevFileName+filepath.Base(a.devIconPath)).FontSize(13).Bold()
				if a.devIconDesc != "" {
					ui.Text(c, tr.DevFileDesc+a.devIconDesc).FontSize(12)
				}
				if a.devIconVersion != "" {
					ui.Text(c, tr.DevFileVersion+a.devIconVersion).FontSize(12)
				}
				ui.Text(c, a.devIconPath).FontSize(11).TextColor(t.TextMuted).Selectable()
			})

			ui.Row(c).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Padding(12).Radius(10).Background(p.subtleBg).Border(1, p.cardBorder).Center().Gap(6).Children(func() {
					ui.Image(c, a.devIconBmp).Size(32, 32).Fit(ui.Contain)
					ui.Text(c, tr.DevMethod1).FontSize(12).Bold()
					ui.Text(c, tr.DevMethod1Desc).FontSize(11).TextColor(t.TextMuted)
				})
				ui.Column(c).Grow(1).Padding(12).Radius(10).Background(p.subtleBg).Border(1, p.cardBorder).Center().Gap(6).Children(func() {
					ui.Image(c, a.devIconBmp).Size(64, 64).Fit(ui.Contain)
					ui.Text(c, tr.DevMethod2).FontSize(12).Bold()
					ui.Text(c, tr.DevMethod2Desc).FontSize(11).TextColor(t.TextMuted)
				})
			})

			ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).Border(1, p.cardBorder).Gap(8).Children(func() {
				ui.Text(c, tr.DevMethod3).FontSize(12).Bold()
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.PrimaryButton(c.Key("dev-preview-btn"), "").Children(func() {
						ui.Image(c, a.devIconBmp).Size(18, 18).Fit(ui.Contain)
						ui.Text(c, tr.DevButtonWithIcon).SingleLine()
					})
					ui.Button(c.Key("dev-preview-btn2"), "").Children(func() {
						ui.Image(c, a.devIconBmp).Size(18, 18).Fit(ui.Contain)
						ui.Text(c, tr.DevButtonWithIcon).SingleLine()
					})
				})
			})

			ui.Text(c, tr.DevIconHint).FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.PrimaryButton(c.Key("dev-icon-close"), tr.Close).Clicked() {
					a.devIconModalOpen = false
				}
			})
		})
	})
}

func modalIconButton(c *ui.Context, key string, ico *ui.SVG, label string, primary bool) ui.Element {
	var btn ui.Element
	if primary {
		btn = ui.PrimaryButton(c.Key(key), "")
	} else {
		btn = ui.Button(c.Key(key), "")
	}
	return btn.Label(label).Children(func() {
		ui.Icon(c, ico).FontSize(14).Shrink(0)
		ui.Text(c, label).SingleLine()
	})
}

func (a *App) softwareSettingsModalView(c *ui.Context) {
	if !a.swSettingsModalOpen {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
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

	tab := a.swSetTab
	if tab == "" {
		tab = swSetTabGeneral
	}

	monoFont := "Cascadia Mono, Consolas, JetBrains Mono, monospace"
	if t.Font != "" {
		monoFont += ", " + t.Font
	}

	commitPresetDraft := func() bool {
		name := strings.TrimSpace(a.swSetPresetName)
		args := strings.TrimSpace(a.swSetPresetArgs)
		if name == "" {
			a.swSetPresetError = tr.SwSetPresetNameRequired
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
		a.swSetPresetName = ""
		a.swSetPresetArgs = ""
		a.swSetPresetExe = ""
		return true
	}

	saveLaunchConfig := func() {
		if strings.TrimSpace(a.swSetPresetName) != "" || strings.TrimSpace(a.swSetPresetArgs) != "" {
			if !commitPresetDraft() {
				a.swSetTab = swSetTabPresets
				return
			}
		}
		envMap, err := winutil.ParseEnvText(a.swSetEnvText)
		if err != nil {
			a.swSetEnvError = err.Error()
			a.swSetTab = swSetTabEnv
			return
		}
		a.swSetEnvError = ""
		args := strings.TrimSpace(a.swSetArgs)
		altArgs := cloneAltLaunchArgs(a.swSetAltArgs)
		presets := slices.Clone(a.swSetPresets)
		a.swSettingsModalOpen = false
		a.runAsync(func() {
			if updateErr := a.softwareSvc.UpdateSoftwareLaunchConfig(target.ID, args, envMap, altArgs, presets); updateErr != nil {
				a.update(func() {
					a.showInfo(a.tr().Error, updateErr.Error())
				})
				return
			}
			a.update(func() {
				a.toast(a.tr().Success, a.tr().SwSetSavedToast)
				a.reloadHome()
			})
		})
	}

	applyMainExecutable := func(newExe string) {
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
				a.reloadHome()
			})
		})
	}

	applyFolderRename := func() {
		newName := strings.TrimSpace(a.swSetRenameInput)
		if target.IsExternal {
			if newName == "" || newName == a.displayNameFor(target) || a.swSetRenameBusy {
				return
			}
			a.swSetRenameError = ""
			a.swSetRenameBusy = true
			a.runAsync(func() {
				err := a.softwareSvc.RenameExternalSoftware(target.ID, newName)
				if err != nil {
					a.update(func() {
						a.swSetRenameBusy = false
						a.swSetRenameError = err.Error()
					})
					return
				}
				a.update(func() {
					a.swSetRenameBusy = false
					a.swSetTarget.Name = newName
					a.swSetTarget.CustomName = newName
					a.swSetRenameInput = newName
					a.clearSoftwareCaches()
					a.toast(a.tr().Success, a.tr().RenameExternalSuccess)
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
		a.runAsync(func() {
			err := a.softwareSvc.RenameSoftwareFolder(target, newName)
			if err != nil {
				a.update(func() {
					a.swSetRenameBusy = false
					a.swSetRenameError = err.Error()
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
					a.swSetRenameInput = filepath.Base(updated.InstallPath)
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
				a.reloadHome()
			})
		})
	}

	ui.Modal(c.Key("modal-sw-settings"), &a.swSettingsModalOpen, func() {
		winW, winH := c.Size()
		if winW <= 0 {
			winW = 1020
		}
		if winH <= 0 {
			winH = 720
		}
		maxModalW := max(float32(320), winW-72)
		modalW := min(max(winW*0.76, 560), 920)
		if modalW > maxModalW {
			modalW = maxModalW
		}
		maxBodyH := max(float32(180), winH-190)
		bodyH := min(max(winH-220, 220), 620)
		if bodyH > maxBodyH {
			bodyH = maxBodyH
		}
		navW := float32(168)
		if modalW < 560 {
			navW = 144
		}

		ui.Column(c).Width(modalW).Gap(10).Children(func() {
			// 顶部标题栏：软件图标、标题/路径副标题与查看帮助快捷按钮
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(34, 34).Radius(8).Background(p.subtleBg).
					Border(1, p.cardBorder).Center().Shrink(0).Children(func() {
					a.renderSoftwareIcon(c, target, 22)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, i18n.Fmt(tr.SwSetTitleFmt, a.displayNameFor(target))).
						FontSize(16).Bold().SingleLine()
					sub := target.InstallPath
					if target.ExecutablePath != "" {
						sub = filepath.Base(target.ExecutablePath) + " · " + target.InstallPath
					}
					if sub != "" {
						ui.Text(c, sub).FontSize(11).TextColor(t.TextMuted).
							SingleLine().TruncateMiddle()
					}
				})
				if modalIconButton(c, "sw-set-view-help", iconHelp, tr.SwSetViewHelpBtn, false).
					Shrink(0).Disabled(!target.InstallExists || target.ExecutablePath == "").Clicked() {
					a.swSettingsModalOpen = false
					a.openProgramHelpModal(target, "", true)
				}
			})

			ui.Box(c).Height(1).FillWidth().Background(p.cardBorder)

			// 主体双栏：显式顶对齐（AlignItems(ui.Start)）确保左侧导航吸顶展示
			ui.Row(c).Height(bodyH).Gap(14).AlignItems(ui.Start).Children(func() {
				// 左侧吸顶导航栏
				ui.Column(c).Width(navW).Height(bodyH).Shrink(0).Padding(6).Radius(10).
					Background(p.subtleBg).Border(1, p.cardBorder).Gap(4).Children(func() {
					if swSetNavItem(c, tab == swSetTabGeneral, "sw-nav-general", iconAppDefault, tr.SwSetNavGeneral, "", nil).Clicked() {
						a.swSetTab = swSetTabGeneral
					}

					var pathDot *ui.Color
					if len(target.PathEntries) > 0 && !a.swSetPathLoading {
						if inSystemCount == len(target.PathEntries) {
							col := t.Success
							pathDot = &col
						} else {
							col := t.Warning
							pathDot = &col
						}
					}
					if swSetNavItem(c, tab == swSetTabPath, "sw-nav-path", iconPathEnv, tr.SwSetNavPath, "", pathDot).Clicked() {
						a.swSetTab = swSetTabPath
					}

					var argsDot *ui.Color
					if strings.TrimSpace(a.swSetArgs) != "" || len(a.swSetAltArgs) > 0 {
						col := t.Accent
						argsDot = &col
					}
					if swSetNavItem(c, tab == swSetTabArgs, "sw-nav-args", iconSliders, tr.SwSetNavArgs, "", argsDot).Clicked() {
						a.swSetTab = swSetTabArgs
					}

					presetBadge := ""
					if len(a.swSetPresets) > 0 {
						presetBadge = fmt.Sprintf("%d", len(a.swSetPresets))
					}
					var presetDot *ui.Color
					if a.swSetPresetError != "" {
						col := t.Danger
						presetDot = &col
					}
					if swSetNavItem(c, tab == swSetTabPresets, "sw-nav-presets", iconTerminal, tr.SwSetNavPresets, presetBadge, presetDot).Clicked() {
						a.swSetTab = swSetTabPresets
					}

					var envDot *ui.Color
					if a.swSetEnvError != "" {
						col := t.Danger
						envDot = &col
					} else if strings.TrimSpace(a.swSetEnvText) != "" {
						col := t.Accent
						envDot = &col
					}
					if swSetNavItem(c, tab == swSetTabEnv, "sw-nav-env", iconCode, tr.SwSetNavEnv, "", envDot).Clicked() {
						a.swSetTab = swSetTabEnv
					}

					ui.Spacer(c)
				})

				// 右侧内容区（右侧预留滚动条间距，避免遮挡卡片或按钮）
				ui.Scroll(c.Key("sw-set-scroll")).Grow(1).MinWidth(0).Height(bodyH).Children(func() {
					ui.Column(c).FillWidth().Padding(2, 12, 2, 2).Gap(12).Children(func() {
						switch tab {
						case swSetTabGeneral:
							// 1. 状态与快捷操作卡片
							ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).
								Border(1, p.cardBorder).Gap(10).FillWidth().Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Icon(c, iconAppDefault).FontSize(15).TextColor(t.Accent)
									ui.Text(c, tr.SwSetGeneralOverview).FontSize(13).Bold()
									ui.Spacer(c)
									if ver := formatVersionBadge(a.versionFor(target)); ver != "" {
										versionPillBadge(c, ver, i18n.Fmt(tr.HomeVersionTooltipFmt, a.versionFor(target)))
									}
									if target.IsExternal {
										pillBadge(c, tr.SwSetExternalBadge, p.accentTint, t.Accent)
									} else {
										if target.ArchiveExists {
											pillBadge(c, tr.TileArchiveExists, p.successTint, t.Success)
										} else {
											pillBadge(c, tr.TileArchiveNotExists, p.dangerTint, t.Danger)
										}
										if target.IsBackupArchive {
											pillBadge(c, tr.TileBackupDetected, p.accentTint, t.Accent)
										}
									}
								})

								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									if !target.IsExternal && !target.InstallExists && (target.ArchiveExists || target.IsBackupArchive) {
										if modalIconButton(c, "sw-gen-rehost", iconRefresh, tr.HomeRehost, true).Clicked() {
											a.swSettingsModalOpen = false
											a.startRehostSoftware(target)
										}
									} else {
										if modalIconButton(c, "sw-gen-open", iconPlay, tr.Open, true).
											Disabled(!target.InstallExists || target.ExecutablePath == "").Clicked() {
											a.launchSoftware(target, "")
										}
									}
									if !target.IsExternal {
										if modalIconButton(c, "sw-gen-backup", iconRestore, tr.TileCreateBackup, false).
											Disabled(!target.InstallExists).Clicked() {
											a.swSettingsModalOpen = false
											a.runCreateBackupForSoftware(target)
										}
									}
									if modalIconButton(c, "sw-gen-startmenu", iconPin, tr.TileAddToStartMenu, false).
										Disabled(!target.InstallExists || target.ExecutablePath == "").Clicked() {
										a.runAddToStartMenu(target)
									}
								})

								if target.InstallPath != "" {
									ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
										ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
											ui.Text(c, tr.SwSetInstallPathLabel).FontSize(11).TextColor(t.TextMuted)
											ui.Text(c, target.InstallPath).Font(monoFont).FontSize(11).
												SingleLine().TruncateMiddle().Selectable()
										})
										if modalIconButton(c, "sw-gen-open-dir", iconFolder, tr.TileOpenFolder, false).Shrink(0).Clicked() {
											a.openSoftwareInstallDir(target)
										}
									})
								}
								if target.IsExternal && target.ExternalRoot != "" && !winutil.SamePath(target.ExternalRoot, target.InstallPath) {
									ui.Column(c).FillWidth().Gap(2).Children(func() {
										ui.Text(c, tr.SwSetExternalRootLabel).FontSize(11).TextColor(t.TextMuted)
										ui.Text(c, target.ExternalRoot).Font(monoFont).FontSize(11).
											SingleLine().TruncateMiddle().Selectable()
									})
								}
								if !target.IsExternal && target.ArchivePath != "" {
									ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
										ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
											ui.Text(c, tr.SwSetArchivePathLabel).FontSize(11).TextColor(t.TextMuted)
											ui.Text(c, target.ArchivePath).Font(monoFont).FontSize(11).
												SingleLine().TruncateMiddle().Selectable()
										})
										if modalIconButton(c, "sw-gen-open-arch", iconArchive, tr.TileOpenArchiveFolder, false).Shrink(0).Clicked() {
											a.openSoftwareArchiveDir(target)
										}
									})
								}
							})

							// 2. 主程序设置卡片
							ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).
								Border(1, p.cardBorder).Gap(8).FillWidth().Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Icon(c, iconMainExe).FontSize(15).TextColor(t.Accent)
									ui.Text(c, tr.SwSetMainExeSection).FontSize(13).Bold()
								})
								if len(a.swSetExecChoices) > 1 {
									labels, labelToPath, selectedLabel := buildHelpExecChoices(a.swSetExecChoices, target.InstallPath, a.swSetMainExeChoice)
									ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
										if ui.Select(c.Key("sw-main-exe-sel"), &selectedLabel, labels).Grow(1).Changed() {
											if next, ok := labelToPath[selectedLabel]; ok {
												a.swSetMainExeChoice = next
											}
										}
										if ui.Button(c.Key("sw-main-exe-apply"), tr.SwSetMainExeApplyBtn).
											Disabled(a.swSetMainExeChoice == "" || winutil.SamePath(a.swSetMainExeChoice, target.ExecutablePath)).Clicked() {
											applyMainExecutable(a.swSetMainExeChoice)
										}
									})
								} else {
									exeText := target.ExecutablePath
									if exeText == "" {
										exeText = tr.TileNoExecutable
									}
									ui.Text(c, exeText).Font(monoFont).FontSize(11).
										TextColor(t.TextMuted).SingleLine().TruncateMiddle().Selectable()
								}
							})

							// 3. 修改软件文件夹 / 重命名快捷方式卡片
							ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).
								Border(1, p.cardBorder).Gap(8).FillWidth().Children(func() {
								renameCardTitle := tr.TileChangeFolderTitle
								renamePlaceholder := tr.TileNewFolderPlaceholder
								renameTrimmed := strings.TrimSpace(a.swSetRenameInput)
								renameInputDisabled := !target.InstallExists || a.swSetRenameBusy
								renameBtnDisabled := renameInputDisabled || renameTrimmed == "" || renameTrimmed == filepath.Base(target.InstallPath)
								if target.IsExternal {
									renameCardTitle = tr.RenameExternalTitle
									renamePlaceholder = tr.RenameExternalPlaceholder
									renameInputDisabled = a.swSetRenameBusy
									renameBtnDisabled = a.swSetRenameBusy || renameTrimmed == "" || renameTrimmed == a.displayNameFor(target)
								}
								ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Icon(c, iconEdit).FontSize(15).TextColor(t.Accent)
									ui.Text(c, renameCardTitle).FontSize(13).Bold()
								})
								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									in := ui.TextInput(c.Key("sw-rename-input"), &a.swSetRenameInput).
										Placeholder(renamePlaceholder).
										Disabled(renameInputDisabled).Grow(1)
									if in.Changed() {
										a.swSetRenameError = ""
									}
									if in.Submitted() && !renameBtnDisabled {
										applyFolderRename()
									}
									if ui.Button(c.Key("sw-rename-apply"), tr.SwSetRenameApplyBtn).
										Disabled(renameBtnDisabled).Clicked() {
										applyFolderRename()
									}
								})
								if a.swSetRenameError != "" {
									ui.Text(c, a.swSetRenameError).FontSize(12).TextColor(t.Danger)
								}
							})

							// 4. 移除或删除危险操作区
							ui.Row(c).Padding(12).Radius(10).Background(p.dangerTint).
								Border(1, t.Danger.Alpha(0.28)).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
								dangerDesc := tr.SwSetDangerDesc
								dangerBtnLabel := tr.Delete
								if target.IsExternal {
									dangerDesc = tr.SwSetDangerExternalDesc
									dangerBtnLabel = tr.RemoveShortcut
								}
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, tr.SwSetDangerSection).FontSize(13).Bold().TextColor(t.Danger)
									ui.Text(c, dangerDesc).FontSize(11).TextColor(t.TextMuted).FillWidth()
								})
								if ui.Button(c.Key("sw-set-delete"), dangerBtnLabel).TextColor(t.Danger).Clicked() {
									a.swSettingsModalOpen = false
									a.openDeleteSoftwareModal(target)
								}
							})

						case swSetTabPath:
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Icon(c, iconPathEnv).FontSize(15).TextColor(t.Accent)
								ui.Text(c, tr.SwSetPathSection).FontSize(14).Bold()
								ui.Spacer(c)
								if a.swSetPathLoading {
									ui.Spinner(c).Size(14, 14)
								} else if len(target.PathEntries) > 0 {
									if inSystemCount == len(target.PathEntries) {
										pillBadge(c, tr.SwSetPathRegistered, p.successTint, t.Success)
									} else {
										pillBadge(c, tr.SwSetPathOutOfSync, p.warningTint, t.Warning)
									}
								} else {
									pillBadge(c, tr.SwSetPathUnregistered, p.subtleBg, t.TextMuted)
								}
							})

							ui.Text(c, tr.SwSetPathDesc).FontSize(12).TextColor(t.TextMuted).FillWidth()

							ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).
								Border(1, p.cardBorder).Gap(8).Children(func() {
								for _, dir := range a.swSetPathCandidates {
									norm := winutil.NormalizePathEntry(dir)
									key := strings.ToLower(norm)
									checked := a.swSetPathChecked[key]
									exists := false
									if st, err := os.Stat(norm); err == nil && st.IsDir() {
										exists = true
									}
									label := formatPathCandidateLabel(norm, target.InstallPath, target.ExecutablePath, tr, exists)
									ui.Column(c).Gap(2).Children(func() {
										if ui.Checkbox(c.Key("sw-path-cb-"+key), &checked, label).Changed() {
											a.swSetPathChecked[key] = checked
										}
										txtColor := t.TextMuted
										if !exists {
											txtColor = t.Warning
										}
										ui.Text(c, norm).FontSize(11).TextColor(txtColor).PaddingStart(24).Selectable()
									})
								}
							})

							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								if ui.Button(c.Key("sw-path-add-sub"), tr.SwSetPathAddSubdir).
									Disabled(a.swSetPathBusy || !target.InstallExists).Clicked() {
									win := a.win
									title := tr.SwSetPathAddSubdir
									defaultDir := target.InstallPath
									go func() {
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
									}()
								}

								regLabel := tr.SwSetPathRegisterBtn
								if len(target.PathEntries) > 0 {
									regLabel = tr.SwSetPathUpdateBtn
								}
								if ui.PrimaryButton(c.Key("sw-path-register"), regLabel).
									Disabled(a.swSetPathBusy || len(checkedDirs) == 0).Clicked() {
									dirs := slices.Clone(checkedDirs)
									a.swSetPathBusy = true
									a.runAsync(func() {
										synced, err := a.softwareSvc.RegisterSoftwarePath(target.ID, dirs)
										a.update(func() {
											a.swSetPathBusy = false
											if err != nil {
												a.showInfo(a.tr().Error, err.Error())
												return
											}
											a.swSetTarget.PathEntries = slices.Clone(synced)
											a.toast(a.tr().Success, i18n.Fmt(a.tr().SwSetPathRegisteredFmt, len(synced)))
											a.refreshSoftwareUserPathPresence()
											a.reloadHome()
										})
									})
								}

								if ui.Button(c.Key("sw-path-remove"), tr.SwSetPathUnregisterBtn).
									Disabled(a.swSetPathBusy || len(target.PathEntries) == 0).Clicked() {
									a.swSetPathBusy = true
									a.runAsync(func() {
										_, err := a.softwareSvc.UnregisterSoftwarePath(target.ID)
										a.update(func() {
											a.swSetPathBusy = false
											if err != nil {
												a.showInfo(a.tr().Error, err.Error())
												return
											}
											a.swSetTarget.PathEntries = nil
											a.toast(a.tr().Success, i18n.Fmt(a.tr().SwSetPathRemovedFmt, a.displayNameFor(target)))
											a.refreshSoftwareUserPathPresence()
											a.reloadHome()
										})
									})
								}
							})

						case swSetTabArgs:
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Icon(c, iconSliders).FontSize(15).TextColor(t.Accent)
								ui.Text(c, tr.SwSetArgsSection).FontSize(14).Bold()
							})
							ui.Text(c, tr.SwSetArgsHint).FontSize(12).TextColor(t.TextMuted).FillWidth()

							if len(a.swSetExecChoices) > 1 {
								labels, labelToKey, selectedLabel := buildArgsExecOptions(a.swSetExecChoices, target, a.swSetArgsExe, tr)
								ui.Column(c).Gap(4).FillWidth().Children(func() {
									ui.Text(c, tr.SwSetArgsTargetExe).FontSize(12).Bold()
									if ui.Select(c.Key("sw-args-exe-sel"), &selectedLabel, labels).FillWidth().Changed() {
										if nextKey, ok := labelToKey[selectedLabel]; ok {
											a.swSetArgsExe = nextKey
										}
									}
								})
							}

							var preview string
							if a.swSetArgsExe == "" {
								ui.TextInput(c.Key("sw-set-args-main"), &a.swSetArgs).
									Placeholder(tr.SwSetArgsPlaceholder).FillWidth()
								preview = winutil.FormatHelpCommandLine(target.ExecutablePath, a.swSetArgs)
							} else {
								altVal := a.swSetAltArgs[a.swSetArgsExe]
								if ui.TextInput(c.Key("sw-set-args-alt-"+a.swSetArgsExe), &altVal).
									Placeholder(tr.SwSetArgsPlaceholder).FillWidth().Changed() {
									if strings.TrimSpace(altVal) == "" {
										delete(a.swSetAltArgs, a.swSetArgsExe)
									} else {
										if a.swSetAltArgs == nil {
											a.swSetAltArgs = make(map[string]string)
										}
										a.swSetAltArgs[a.swSetArgsExe] = altVal
									}
								}
								resolvedExe := software.ResolveSoftwareExecutablePath(target, a.swSetArgsExe)
								preview = winutil.FormatHelpCommandLine(resolvedExe, altVal)
							}

							if preview != "" {
								ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).
									Border(1, p.cardBorder).Gap(6).FillWidth().Children(func() {
									ui.Text(c, tr.SwSetArgsPreviewLabel).FontSize(11).TextColor(t.TextMuted)
									ui.Text(c, preview).Font(monoFont).FontSize(12).Selectable().FillWidth()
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
									ui.Column(c).Gap(6).FillWidth().Children(func() {
										ui.Text(c, tr.SwSetArgsAltSummary).FontSize(12).Bold()
										for _, k := range altKeys {
											val := a.swSetAltArgs[k]
											ui.Row(c.Key("sw-alt-arg-row-"+k)).Padding(8, 10).Radius(8).
												Background(p.subtleBg).Border(1, p.cardBorder).Gap(8).AlignItems(ui.Center).Children(func() {
												ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
													ui.Text(c, k).FontSize(12).Bold().SingleLine()
													ui.Text(c, val).Font(monoFont).FontSize(11).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
												})
												if iconButton(c, "sw-alt-arg-edit-"+k, iconEdit, tr.SwSetPresetEdit, false, false, nil).Clicked() {
													a.swSetArgsExe = k
												}
												if iconButton(c, "sw-alt-arg-del-"+k, iconX, tr.Delete, false, true, nil).Clicked() {
													delete(a.swSetAltArgs, k)
												}
											})
										}
									})
								}
							}

						case swSetTabPresets:
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Icon(c, iconTerminal).FontSize(15).TextColor(t.Accent)
								ui.Text(c, tr.SwSetPresetsSection).FontSize(14).Bold()
								if len(a.swSetPresets) > 0 {
									pillBadge(c, fmt.Sprintf("%d", len(a.swSetPresets)), p.accentTint, t.Accent)
								}
							})
							ui.Text(c, tr.SwSetPresetsDesc).FontSize(12).TextColor(t.TextMuted).FillWidth()

							// 纵向全宽表单卡片：支持指定目标可执行文件
							ui.Column(c).Padding(12).Radius(10).Background(p.subtleBg).
								Border(1, p.cardBorder).Gap(8).FillWidth().Children(func() {
								ui.Column(c).Gap(4).FillWidth().Children(func() {
									ui.Text(c, tr.SwSetPresetNameLabel).FontSize(12).Bold()
									if ui.TextInput(c.Key("sw-preset-name"), &a.swSetPresetName).
										Placeholder(tr.SwSetPresetNamePlaceholder).FillWidth().Changed() {
										a.swSetPresetError = ""
									}
								})
								if len(a.swSetExecChoices) > 1 {
									labels, labelToKey, selectedLabel := buildPresetExecOptions(a.swSetExecChoices, target, a.swSetPresetExe, tr)
									ui.Column(c).Gap(4).FillWidth().Children(func() {
										ui.Text(c, tr.SwSetPresetTargetExe).FontSize(12).Bold()
										if ui.Select(c.Key("sw-preset-exe-sel"), &selectedLabel, labels).FillWidth().Changed() {
											if nextKey, ok := labelToKey[selectedLabel]; ok {
												a.swSetPresetExe = nextKey
											}
										}
									})
								}
								ui.Column(c).Gap(4).FillWidth().Children(func() {
									ui.Text(c, tr.SwSetPresetArgsLabel).FontSize(12).Bold()
									argsIn := ui.TextInput(c.Key("sw-preset-args"), &a.swSetPresetArgs).
										Placeholder(tr.SwSetPresetArgsPlaceholder).FillWidth()
									if argsIn.Changed() {
										a.swSetPresetError = ""
									}
									if argsIn.Submitted() {
										commitPresetDraft()
									}
								})
								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									if a.swSetPresetError != "" {
										ui.Text(c, a.swSetPresetError).FontSize(12).TextColor(t.Danger)
									}
									ui.Spacer(c)
									if a.swSetPresetEditID != "" {
										if ui.Button(c.Key("sw-preset-cancel"), tr.Cancel).Clicked() {
											a.swSetPresetEditID = ""
											a.swSetPresetName = ""
											a.swSetPresetArgs = ""
											a.swSetPresetExe = ""
											a.swSetPresetError = ""
										}
									}
									submitLabel := tr.SwSetPresetAddBtn
									if a.swSetPresetEditID != "" {
										submitLabel = tr.SwSetPresetUpdateBtn
									}
									if ui.PrimaryButton(c.Key("sw-preset-add"), submitLabel).Clicked() {
										commitPresetDraft()
									}
								})
							})

							if len(a.swSetPresets) == 0 {
								ui.Text(c, tr.SwSetPresetEmpty).FontSize(12).TextColor(t.TextMuted)
							} else {
								ui.Column(c).Gap(6).FillWidth().Children(func() {
									for i := 0; i < len(a.swSetPresets); i++ {
										preset := a.swSetPresets[i]
										borderCol := p.cardBorder
										if preset.ID == a.swSetPresetEditID {
											borderCol = t.Accent.Alpha(0.55)
										}
										ui.Row(c.Key("sw-preset-row-"+preset.ID)).Padding(8, 10).Radius(8).
											Background(p.card).Border(1, borderCol).Gap(8).AlignItems(ui.Center).Children(func() {
											ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
												ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
													ui.Text(c, preset.Name).FontSize(12).Bold().SingleLine()
													if preset.ExecutablePath != "" {
														pillBadge(c, filepath.Base(preset.ExecutablePath), p.subtleBg, t.TextMuted)
													}
												})
												if preset.Args != "" {
													ui.Text(c, preset.Args).Font(monoFont).FontSize(11).
														TextColor(t.TextMuted).SingleLine().TruncateMiddle()
												} else {
													ui.Text(c, tr.SwSetPresetNoArgs).FontSize(11).
														TextColor(t.TextMuted).SingleLine()
												}
											})
											ui.Row(c).Gap(2).Shrink(0).AlignItems(ui.Center).Children(func() {
												savedPreset := slices.ContainsFunc(a.swSetTarget.LaunchPresets, func(p model.LaunchPreset) bool {
													return p.ID == preset.ID
												})
												pinnedPreset := savedPreset && launcher.IsPresetPinned(a.launcherLayout, a.swSetTarget.ID, preset.ID)
												pinTip := tr.LauncherPinPresetAction
												var pinAccent *ui.Color
												if !savedPreset {
													pinTip = tr.LauncherPinPresetSaveFirst
												} else if pinnedPreset {
													pinTip = tr.LauncherUnpinPresetAction
													acc := t.Accent
													pinAccent = &acc
												}
												if iconButton(c, "sw-preset-pin-"+preset.ID, iconTiles, pinTip, !savedPreset, false, pinAccent).Clicked() && savedPreset {
													cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
													swID := a.swSetTarget.ID
													prID := preset.ID
													a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
														if pinnedPreset {
															return launcher.UnpinPresetTile(cur, swID, prID, cols)
														}
														return launcher.PinPresetTile(cur, swID, prID, launcher.DefaultGroupID, cols)
													})
												}
												if iconButton(c, "sw-preset-up-"+preset.ID, iconUp, tr.SwSetPresetMoveUp, i == 0, false, nil).Clicked() {
													a.swSetPresets[i-1], a.swSetPresets[i] = a.swSetPresets[i], a.swSetPresets[i-1]
												}
												if iconButton(c, "sw-preset-down-"+preset.ID, iconDown, tr.SwSetPresetMoveDown, i == len(a.swSetPresets)-1, false, nil).Clicked() {
													a.swSetPresets[i], a.swSetPresets[i+1] = a.swSetPresets[i+1], a.swSetPresets[i]
												}
												if iconButton(c, "sw-preset-edit-"+preset.ID, iconEdit, tr.SwSetPresetEdit, false, false, nil).Clicked() {
													a.swSetPresetEditID = preset.ID
													a.swSetPresetName = preset.Name
													a.swSetPresetArgs = preset.Args
													a.swSetPresetExe = preset.ExecutablePath
													a.swSetPresetError = ""
												}
												if iconButton(c, "sw-preset-del-"+preset.ID, iconTrash, tr.Delete, false, true, nil).Clicked() {
													a.swSetPresets = append(a.swSetPresets[:i], a.swSetPresets[i+1:]...)
													if a.swSetPresetEditID == preset.ID {
														a.swSetPresetEditID = ""
														a.swSetPresetName = ""
														a.swSetPresetArgs = ""
														a.swSetPresetExe = ""
														a.swSetPresetError = ""
													}
												}
											})
										})
									}
								})
							}

						case swSetTabEnv:
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Icon(c, iconCode).FontSize(15).TextColor(t.Accent)
								ui.Text(c, tr.SwSetEnvSection).FontSize(14).Bold()
							})
							ui.Text(c, tr.SwSetEnvHint).FontSize(12).TextColor(t.TextMuted).FillWidth()
							if ui.TextArea(c.Key("sw-set-env"), &a.swSetEnvText).
								Placeholder(tr.SwSetEnvPlaceholder).Height(max(float32(180), bodyH-110)).FillWidth().Changed() {
								a.swSetEnvError = ""
							}
							if a.swSetEnvError != "" {
								ui.Text(c, a.swSetEnvError).FontSize(12).TextColor(t.Danger)
							}
						}
					})
				})
			})

			ui.Box(c).Height(1).FillWidth().Background(p.cardBorder)

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				clearDisabled := strings.TrimSpace(a.swSetArgs) == "" &&
					len(a.swSetAltArgs) == 0 &&
					strings.TrimSpace(a.swSetEnvText) == "" &&
					len(a.swSetPresets) == 0 &&
					strings.TrimSpace(a.swSetPresetName) == "" &&
					strings.TrimSpace(a.swSetPresetArgs) == ""
				if ui.Button(c.Key("sw-set-clear"), tr.SwSetClearLaunchConfig).
					Disabled(clearDisabled).Clicked() {
					a.swSetArgs = ""
					a.swSetAltArgs = nil
					a.swSetEnvText = ""
					a.swSetEnvError = ""
					a.swSetPresets = nil
					a.swSetPresetEditID = ""
					a.swSetPresetName = ""
					a.swSetPresetArgs = ""
					a.swSetPresetExe = ""
					a.swSetPresetError = ""
				}
				ui.Spacer(c)
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c.Key("sw-set-cancel"), tr.Cancel).Clicked() {
						a.swSettingsModalOpen = false
					}
					if ui.PrimaryButton(c.Key("sw-set-save"), tr.Save).Clicked() {
						saveLaunchConfig()
					}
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

func swSetNavItem(c *ui.Context, active bool, key string, ico *ui.SVG, label, badgeText string, dotColor *ui.Color) ui.Element {
	t := c.Theme()
	p := paletteOf(t)

	btn := ui.ButtonBase(c.Key(key)).Height(36).FillWidth().Radius(8).
		Justify(ui.Start).AlignItems(ui.Center).Padding(0, 10).Gap(8).
		Cursor(ui.CursorPointer).Label(label)
	switch {
	case active:
		btn.Background(p.accentTint)
		accent := t.Accent
		btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			barH := float32(14)
			painter.Fill(ui.Rect{
				X: r.X + 2,
				Y: r.Y + (r.H-barH)/2,
				W: 3,
				H: barH,
			}, accent, 1.5)
		})
	case btn.Hovered():
		btn.Background(t.SurfaceHover)
	}

	btn.Children(func() {
		fg := t.Text
		iconColor := t.TextMuted
		if active {
			fg = t.Accent
			iconColor = t.Accent
		}
		ui.Icon(c, ico).FontSize(14).TextColor(iconColor).Shrink(0)
		txt := ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
		if active {
			txt.Bold()
		}
		if badgeText != "" {
			bg := p.card
			badgeFg := t.TextMuted
			if active {
				bg = t.Accent.Alpha(0.18)
				badgeFg = t.Accent
			}
			ui.Row(c).Padding(1, 6).Radius(999).Background(bg).Center().Shrink(0).Children(func() {
				ui.Text(c, badgeText).FontSize(10).TextColor(badgeFg).SingleLine()
			})
		} else if dotColor != nil {
			ui.Box(c).Size(6, 6).Radius(999).Background(*dotColor).Shrink(0)
		}
	})
	return btn
}

func (a *App) programHelpModalView(c *ui.Context) {
	if !a.helpModalOpen {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
	monoFont := "Cascadia Mono, Consolas, JetBrains Mono, monospace"
	if t.Font != "" {
		monoFont += ", " + t.Font
	}

	if ui.Modal(c.Key("modal-program-help"), &a.helpModalOpen, func() {
		ui.Column(c).Width(660).Gap(10).Children(func() {
			// 标题与执行状态徽章
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconHelp).FontSize(18).TextColor(t.Accent)
				ui.Text(c, i18n.Fmt(tr.HelpTitleFmt, a.displayNameFor(a.helpTarget))).
					FontSize(16).Bold().SingleLine().Grow(1).MinWidth(0)
				if a.helpLoading {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Spinner(c).Size(14, 14)
						ui.Text(c, tr.HelpRunning).FontSize(12).TextColor(t.TextMuted)
					})
				} else if a.helpTimedOut {
					pillBadge(c, tr.HelpTimedOutBadge, p.warningTint, t.Warning)
				} else if a.helpCanceled {
					pillBadge(c, tr.HelpCanceledBadge, p.subtleBg, t.TextMuted)
				} else if a.helpErr != "" {
					pillBadge(c, tr.HelpErrorBadge, p.dangerTint, t.Danger)
				} else if a.helpExitCode >= 0 {
					bg := p.successTint
					fg := t.Success
					if a.helpExitCode != 0 {
						bg = p.warningTint
						fg = t.Warning
					}
					pillBadge(c, i18n.Fmt(tr.HelpExitCodeFmt, a.helpExitCode, formatHelpDuration(a.helpDuration)), bg, fg)
				}
			})

			// 目标程序选择或当前命令预览
			if len(a.helpExecChoices) > 1 {
				labels, labelToPath, selectedLabel := buildHelpExecChoices(a.helpExecChoices, a.helpTarget.InstallPath, a.helpSelectedExe)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr.HelpTargetExe).FontSize(12).TextColor(t.TextMuted).Shrink(0)
					if ui.Select(c.Key("help-exe-select"), &selectedLabel, labels).Grow(1).Changed() {
						if next, ok := labelToPath[selectedLabel]; ok && !winutil.SamePath(next, a.helpSelectedExe) {
							a.helpSelectedExe = next
							a.runProgramHelp()
						}
					}
				})
			} else if a.helpCmdDisplay != "" {
				ui.Text(c, a.helpCmdDisplay).Font(monoFont).FontSize(11).TextColor(t.TextMuted).
					SingleLine().TruncateMiddle().Selectable().FillWidth()
			}

			// 帮助参数输入与运行 / 停止按钮
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				in := ui.TextInput(c.Key("help-args-input"), &a.helpArgs).
					Placeholder(tr.HelpArgsPlaceholder).Grow(1)
				if in.Submitted() && !a.helpLoading {
					a.runProgramHelp()
				}
				if a.helpLoading {
					if ui.Button(c.Key("help-stop-btn"), tr.HelpStopBtn).Clicked() {
						a.stopProgramHelp()
					}
				} else {
					if ui.PrimaryButton(c.Key("help-run-btn"), tr.HelpRunBtn).Clicked() {
						a.runProgramHelp()
					}
				}
			})

			// 常见帮助参数快捷切换芯片
			presets := []string{"--help", "-h", "/?", "help", "--version"}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				for _, preset := range presets {
					active := strings.TrimSpace(a.helpArgs) == preset
					if filterChip(c, "help-preset-"+preset, preset, -1, active).Clicked() {
						a.helpArgs = preset
						a.runProgramHelp()
					}
				}
			})

			// 帮助输出滚动区域
			ui.Scroll(c.Key("help-output-scroll")).TrackScroll(&a.helpScrollState).
				Height(290).FillWidth().Padding(12).Radius(10).
				Background(p.subtleBg).Border(1, p.cardBorder).Children(func() {
				if a.helpLoading {
					ui.Column(c).FillWidth().Height(260).Center().Gap(8).Children(func() {
						ui.Spinner(c).Size(20, 20)
						ui.Text(c, i18n.Fmt(tr.HelpRunningCmdFmt, a.helpCmdDisplay)).
							FontSize(12).TextColor(t.TextMuted)
					})
					return
				}
				if a.helpErr != "" {
					ui.Text(c, a.helpErr).FontSize(12).TextColor(t.Danger).Selectable().FillWidth()
					return
				}
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					if a.helpTimedOut {
						helpNoticeBanner(c, tr.HelpTimedOutHint, p.warningTint, t.Warning)
					}
					if a.helpCanceled {
						helpNoticeBanner(c, tr.HelpCanceledHint, p.card, t.TextMuted)
					}
					if a.helpTruncated {
						helpNoticeBanner(c, tr.HelpTruncatedHint, p.warningTint, t.Warning)
					}
					if strings.TrimSpace(a.helpOutput) == "" {
						ui.Text(c, tr.HelpEmptyOutput).FontSize(12).TextColor(t.TextMuted).FillWidth()
					} else {
						ui.Text(c, a.helpOutput).Font(monoFont).FontSize(12).LineHeight(1.45).
							Selectable().FillWidth()
					}
				})
			})

			// 底部操作栏：复制输出与关闭
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				canCopy := !a.helpLoading && strings.TrimSpace(a.helpOutput) != ""
				copyBtn := ui.Button(c.Key("help-copy-btn"), "").Label(tr.HelpCopyOutput).
					Disabled(!canCopy)
				copyBtn.Children(func() {
					ui.Icon(c, iconCopy).FontSize(14)
					ui.Text(c, tr.HelpCopyOutput).SingleLine()
				})
				if copyBtn.Clicked() {
					a.writeClipboard(a.helpOutput)
					a.toast(tr.Success, tr.HelpCopiedToast)
				}
				ui.Spacer(c)
				if ui.PrimaryButton(c.Key("help-close-btn"), tr.Close).Clicked() {
					a.closeProgramHelpModal()
				}
			})
		})
	}).Dismissed() {
		a.closeProgramHelpModal()
	}
}

func helpNoticeBanner(c *ui.Context, text string, bg, fg ui.Color) {
	ui.Row(c).Padding(6, 10).Radius(6).Background(bg).FillWidth().Children(func() {
		ui.Text(c, text).FontSize(12).TextColor(fg).FillWidth()
	})
}

func buildHelpExecChoices(choices []string, installPath, selectedExe string) ([]string, map[string]string, string) {
	labels := make([]string, len(choices))
	labelToPath := make(map[string]string, len(choices))
	var selectedLabel string
	for i, p := range choices {
		lbl := filepath.Base(p)
		if installPath != "" {
			if rel, err := filepath.Rel(installPath, p); err == nil && !strings.HasPrefix(rel, "..") {
				lbl = rel
			}
		}
		if _, exists := labelToPath[lbl]; exists {
			lbl = p
		}
		labels[i] = lbl
		labelToPath[lbl] = p
		if winutil.SamePath(p, selectedExe) {
			selectedLabel = lbl
		}
	}
	if selectedLabel == "" && len(labels) > 0 {
		selectedLabel = labels[0]
	}
	return labels, labelToPath, selectedLabel
}

func formatPathCandidateLabel(dir, installPath, exePath string, tr i18n.Strings, exists bool) string {
	label := dir
	if installPath != "" && winutil.SamePath(dir, installPath) {
		label = ". (" + tr.SwSetPathRootTag + ")"
	} else if installPath != "" && winutil.IsPathUnderOrEqual(dir, installPath) {
		if rel, err := filepath.Rel(installPath, dir); err == nil && rel != "." {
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
