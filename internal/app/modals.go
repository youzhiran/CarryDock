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
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) modalsView() {
	a.busyModalView()
	a.infoModalView()
	a.selectExecutableModalView()
	a.duplicateModalView()
	a.deleteModalView()
	a.renameFolderModalView()
	a.softwareSettingsModalView()
	a.programHelpModalView()
	a.scanConfirmModalView()
	a.scanProgressModalView()
	a.associationModalView()
	a.manualLinkModalView()
	a.createBackupModalView()
	a.extensionsModalView()
	a.unsavedSettingsModalView()
	a.updateModalView()
	a.reinstallConfirmModalView()
	a.changelogModalView()
	a.devIconTestModalView()
	a.externalFolderModalView()
	a.batchDeleteModalView()
	a.batchNewGroupModalView()
	a.maintenanceModalView()
	a.portableRunningModalView()
	a.catalogModalsView()
	a.launcherModalsView(false)
}

func blockingOverlayDialog(open *ui.Signal[bool], key string, body func()) {
	ui.Show(open, func() {
		ui.Overlay(func() {
			ui.Column().Key(key).Style(
				style.Width(style.Fill), style.Height(style.Fill),
				style.Align(style.Center), style.Justify(style.Center),
				style.Padding(24),
				style.Background(style.RGBA(0, 0, 0, 0.4)),
			).Children(func() {
				ui.Column().Style(
					style.MinWidth(280), style.MaxWidth(560), style.Padding(20), style.Gap(12), style.Radius(12),
					style.Background(style.Palette.Background),
					style.BorderWidth(1), style.BorderColor(style.Palette.Border),
					style.Shadow(style.BoxShadow{Y: 12, Blur: 40, Color: style.RGBA(0, 0, 0, 0.25)}),
				).Children(body)
			})
		})
	})
}

func (a *App) busyModalView() {
	// 忙碌进度弹窗禁止外部点击或 Escape 意外关闭
	blockingOverlayDialog(a.busyOpen, "modal-busy", func() {
		ui.Row().Style(style.Gap(12), style.Padding(6, 4), style.Align(style.Center)).Children(func() {
			ui.Spinner().Style(style.Width(22), style.Height(22))
			ui.Text(func() string {
				_ = a.modalRev.Get()
				return a.busyMsg
			}).Style(style.FontSize(14))
		})
	})
}

func (a *App) infoModalView() {
	tr := a.tr()
	ui.Dialog(a.infoModalOpen, func(panel ui.Element) {
		panel.Key("modal-info")
		ui.Column().Style(style.Width(460), style.Gap(12)).Children(func() {
			ui.Text(func() string {
				_ = a.modalRev.Get()
				return a.infoModalTitle
			}).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.ScrollView().Key("modal-info-scroll").Style(style.MaxHeight(320)).Children(func() {
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return a.infoModalBody
				}).Style(style.FontSize(13)).Selectable()
			})
			ui.Row().Style(style.Justify(style.End)).Children(func() {
				ui.PrimaryButton(tr.OK).Key("modal-info-ok").OnClick(func() {
					a.infoModalOpen.Set(false)
				})
			})
		})
	})
}

func (a *App) selectExecutableModalView() {
	tr := a.tr()

	cleanupPending := func() {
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

	ui.Dialog(a.selectExeOpen, func(panel ui.Element) {
		panel.Key("modal-select-exe")
		p := palette()
		choiceSig := ui.NewSignal(a.selectExeChoice)
		ui.Watch(choiceSig.Get, func(v, _ string) {
			a.selectExeChoice = v
		})
		ui.OnCleanup(func() {
			cleanupPending()
			a.resumeCatalogQueueIfPaused()
		})

		ui.Column().Style(style.Width(500), style.Gap(12)).Children(func() {
			ui.Text(tr.DialogSelectExecutable).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.ScrollView().Key("modal-exe-scroll").Style(style.MaxHeight(320)).Children(func() {
				ui.Column().Style(style.Gap(6)).Children(func() {
					ui.RadioGroup(func() {
						for _, path := range a.selectExePaths {
							pCopy := path
							ui.Row().Key("exe-opt-"+pCopy).Style(
								style.Padding(10, 12), style.Radius(9), style.Gap(10),
								style.Align(style.Center), style.Cursor(style.CursorPointer),
								style.BorderWidth(1),
								style.Dynamic(func() style.Attr {
									if choiceSig.Get() == pCopy {
										return style.Of(style.Background(p.accentTint), style.BorderColor(style.Palette.Accent.Alpha(0.45)))
									}
									return style.Of(
										style.Background(p.subtleBg), style.BorderColor(p.cardBorder),
										style.Hover(style.Background(style.Palette.SurfaceHover)),
									)
								}),
							).OnClick(func() {
								choiceSig.Set(pCopy)
							}).Children(func() {
								ui.Radio(choiceSig, pCopy, "")
								ui.Box().Style(style.Width(28), style.Height(28), style.Radius(7), style.Background(p.card), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
									ui.Dynamic(func() {
										_ = a.metaRev.Get()
										meta := a.ensureExeMeta(pCopy)
										if meta != nil && meta.icon != nil {
											ui.Image(meta.icon).Fit(ui.Contain).Style(style.Width(20), style.Height(20))
										} else {
											ui.Icon(iconAppDefault).Style(style.FontSize(16), style.TextColor(style.Palette.TextMuted))
										}
									})
								})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Row().Style(style.Gap(6), style.MinWidth(0), style.Align(style.Center)).Children(func() {
										ui.Text(func() string {
											_ = a.metaRev.Get()
											meta := a.ensureExeMeta(pCopy)
											if meta != nil && meta.desc != "" {
												return fmt.Sprintf("%s  (%s)", meta.desc, filepath.Base(pCopy))
											}
											return filepath.Base(pCopy)
										}).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0))
										ui.Dynamic(func() {
											_ = a.metaRev.Get()
											if meta := a.ensureExeMeta(pCopy); meta != nil && meta.version != "" {
												versionPillBadge(formatVersionBadge(meta.version), i18n.Fmt(tr.HomeVersionTooltipFmt, meta.version))
											}
										})
									})
									ui.Text(pCopy).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
								})
							})
						}
					})
				})
			})
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("exe-cancel").OnClick(func() {
					a.selectExeOpen.Set(false)
					cleanupPending()
					a.resumeCatalogQueueIfPaused()
				})
				ui.PrimaryButton(tr.Confirm).Key("exe-confirm").
					Disabled(func() bool { return choiceSig.Get() == "" }).
					OnClick(func() {
						chosen := choiceSig.Peek()
						mode := a.selectExeMode
						pending := a.selectExePending
						targetID := a.selectExeTargetID
						a.selectExePending = nil
						a.busyMsg = tr.HomeInstallingSoftware
						a.busyOpen.Set(true)
						a.selectExeOpen.Set(false)
						a.bumpModal()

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
								a.busyOpen.Set(false)
								if err != nil {
									a.showInfo(a.tr().Error, err.Error())
									a.resumeCatalogQueueIfPaused()
									return
								}
								a.toast(a.tr().Success, filepath.Base(chosen))
								if a.page.Peek() == pageArchive || a.page.Peek() == pageBackup {
									a.reloadArchives()
								} else {
									a.reloadHome()
								}
								if a.catalogSvc != nil {
									a.reloadCatalog()
								}
								a.resumeCatalogQueueIfPaused()
							})
						})
					})
			})
		})
	})
}

func (a *App) duplicateModalView() {
	tr := a.tr()

	ui.Watch(a.dupModalOpen.Get, func(open, prev bool) {
		if prev && !open {
			if a.dupInfo != nil {
				a.dupInfo.CleanupTempDir()
				a.dupInfo = nil
			}
			a.resumeCatalogQueueIfPaused()
		}
	})

	ui.Dialog(a.dupModalOpen, func(panel ui.Element) {
		panel.Key("modal-dup")
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			_ = a.metaRev.Get()
			if a.dupInfo == nil {
				return
			}
			p := palette()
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

			ui.Column().Style(style.Width(520), style.Gap(12)).Children(func() {
				ui.Text(modalTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
				ui.Text(modalHelp).Style(style.FontSize(13))

				ui.Column().Style(style.Padding(12, 14), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(4)).Children(func() {
					if info.ExistingManagedSoftware != nil {
						ui.Text("• " + i18n.Fmt(tr.DupExistingFmt, info.ExistingManagedSoftware.Name, filepath.Base(info.ExistingManagedSoftware.InstallPath))).Style(style.FontSize(12))
					}
					switch {
					case curVer != "" && newVer != "":
						line := "• " + i18n.Fmt(tr.DupVersionCompareFmt, formatVersionBadge(curVer), formatVersionBadge(newVer))
						verColor := style.Palette.Accent
						if verCmp < 0 {
							line += tr.DupVersionOlderSuffix
							verColor = style.Palette.Warning
						} else if strings.EqualFold(curVer, newVer) || verCmp == 0 && strings.EqualFold(formatVersionBadge(curVer), formatVersionBadge(newVer)) {
							line += tr.DupVersionSameSuffix
						}
						ui.Text(line).Style(style.FontSize(12), style.TextColor(verColor))
					case curVer != "":
						ui.Text("• " + i18n.Fmt(tr.DupCurrentVersionFmt, formatVersionBadge(curVer))).Style(style.FontSize(12))
					case newVer != "":
						ui.Text("• " + i18n.Fmt(tr.DupIncomingVersionFmt, formatVersionBadge(newVer))).Style(style.FontSize(12))
					}
					if isReplaceFlow && info.SourcePath != "" {
						incomingFmt := tr.DupIncomingFileFmt
						if info.SourceType == software.SourceDirectory {
							incomingFmt = tr.DupIncomingFolderFmt
						}
						ui.Text("• " + i18n.Fmt(incomingFmt, filepath.Base(info.SourcePath))).Style(style.FontSize(12))
					}
					if isReplaceFlow && info.ExistingManagedSoftware != nil && info.ExistingManagedSoftware.InstallPath != "" {
						ui.Text("• " + i18n.Fmt(tr.DupOldInstallDirFmt, info.ExistingManagedSoftware.InstallPath)).Style(style.FontSize(12))
					} else {
						if info.InstallDirExists {
							ui.Text("• " + i18n.Fmt(tr.DupInstallDirFmt, info.TargetInstallPath)).Style(style.FontSize(12))
						}
						if info.ArchiveExists {
							ui.Text("• " + i18n.Fmt(tr.DupArchiveFmt, filepath.Base(info.TargetArchivePath))).Style(style.FontSize(12))
						}
					}
				})

				ui.Text(renameHint).Style(style.FontSize(13))
				ui.TextInput(a.dupRename).Key("dup-rename-input").AutoFocus()

				ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Wrap(true)).Children(func() {
					ui.Button(tr.Cancel).Key("dup-cancel").OnClick(func() {
						a.dupInfo.CleanupTempDir()
						a.dupModalOpen.Set(false)
						a.dupInfo = nil
					})
					ui.Button(renameBtnText).Key("dup-rename-btn").
						Disabled(func() bool { return strings.TrimSpace(a.dupRename.Get()) == "" }).
						OnClick(func() {
							newName := strings.TrimSpace(a.dupRename.Peek())
							fromMgr := a.dupFromArchiveManager
							a.dupInfo = nil
							a.busyMsg = tr.HomeProcessingFiles
							a.busyOpen.Set(true)
							a.dupModalOpen.Set(false)
							a.bumpModal()
							a.runAsync(func() {
								res := a.softwareSvc.ResolveDuplicateAddition(info, false, newName)
								a.update(func() {
									a.busyOpen.Set(false)
									a.handleAddResult(res, fromMgr)
									a.resumeCatalogQueueIfPaused()
								})
							})
						})
					if info.InstallDirExists {
						ui.Button(backupOverwriteBtnText).Key("dup-bak-over").OnClick(func() {
							fromMgr := a.dupFromArchiveManager
							infoCopy := info
							a.dupInfo = nil
							a.busyMsg = tr.HomeRestoring
							a.busyOpen.Set(true)
							a.dupModalOpen.Set(false)
							a.bumpModal()
							a.runAsync(func() {
								var err error
								var createdBackup string
								if infoCopy.ExistingManagedSoftware != nil && infoCopy.ExistingManagedSoftware.InstallPath != "" {
									createdBackup, err = a.softwareSvc.CreateBackupForSoftware(*infoCopy.ExistingManagedSoftware)
								} else {
									createdBackup, err = a.softwareSvc.CreateBackupFromDirectory(infoCopy.TargetInstallPath, filepath.Base(infoCopy.TargetInstallPath))
								}
								if err != nil {
									infoCopy.CleanupTempDir()
									a.update(func() {
										a.busyOpen.Set(false)
										a.showInfo(a.tr().Error, err.Error())
									})
									return
								}
								if infoCopy.ExistingManagedSoftware != nil && createdBackup != "" {
									cp := *infoCopy.ExistingManagedSoftware
									cp.BackupPath = createdBackup
									infoCopy.ExistingManagedSoftware = &cp
								}
								res := a.softwareSvc.ResolveDuplicateAddition(infoCopy, true, "")
								a.update(func() {
									a.busyOpen.Set(false)
									a.handleAddResult(res, fromMgr)
									a.resumeCatalogQueueIfPaused()
								})
							})
						})
					}
					ui.PrimaryButton(overwriteBtnText).Key("dup-overwrite").OnClick(func() {
						fromMgr := a.dupFromArchiveManager
						a.dupInfo = nil
						a.busyMsg = tr.HomeProcessingFiles
						a.busyOpen.Set(true)
						a.dupModalOpen.Set(false)
						a.bumpModal()
						a.runAsync(func() {
							res := a.softwareSvc.ResolveDuplicateAddition(info, true, "")
							a.update(func() {
								a.busyOpen.Set(false)
								a.handleAddResult(res, fromMgr)
								a.resumeCatalogQueueIfPaused()
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) deleteModalView() {
	tr := a.tr()

	ui.Dialog(a.deleteModalOpen, func(panel ui.Element) {
		panel.Key("modal-delete")
		p := palette()
		target := a.deleteTarget
		isMgr := a.deleteIsArchiveMgr
		isBackup := a.deleteIsBackup

		ui.Column().Style(style.Width(420), style.Gap(12)).Children(func() {
			if isMgr {
				title := tr.ArchiveDeleteArchive
				hint := tr.ArchiveDeleteArchiveHint
				if isBackup {
					title = tr.ArchiveDeleteBackup
					hint = tr.ArchiveDeleteBackupHint
				}
				ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Bold))
				ui.Text(hint).Style(style.FontSize(13))
				ui.Text(target.Name).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Selectable()
			} else if target.IsExternal {
				ui.Text(i18n.Fmt(tr.DeleteExternalTitleFmt, a.displayNameFor(target))).Style(style.FontSize(16), style.FontWeight(style.Bold))
				ui.Text(tr.DeleteExternalHint).Style(style.FontSize(13))
				if pdDir := a.softwareSvc.DeletablePortableDataDir(target); pdDir != "" {
					ui.Checkbox(a.deletePortableData, tr.DeletePortableData).Key("del-cb-portable").Disabled(true).Tooltip(pdDir)
				}
				if len(target.PathEntries) > 0 {
					ui.Row().Style(style.Padding(8, 10), style.Radius(8), style.Background(p.accentTint), style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.32)), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Icon(iconPathEnv).Style(style.FontSize(14), style.TextColor(style.Palette.Accent), style.NoShrink(true))
						ui.Text(i18n.Fmt(tr.DeletePathCleanupHintFmt, len(target.PathEntries))).
							Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1))
					})
				}
			} else {
				ui.Text(i18n.Fmt(tr.DeleteSoftwareFmt, target.Name)).Style(style.FontSize(16), style.FontWeight(style.Bold))
				if target.Status != model.StatusManaged {
					kind := tr.HomeUnknownFolder
					if target.Status == model.StatusUnknownArchive {
						kind = tr.HomeUnknownArchiveFile
					}
					ui.Text(i18n.Fmt(tr.DeleteUnmanagedFmt, kind)).Style(style.FontSize(13))
				} else {
					ui.Text(tr.DeleteManagedHint).Style(style.FontSize(13))
					ui.Checkbox(a.deleteInstallDir, tr.DeleteInstallDir).Key("del-cb-dir").
						Disabled(!target.InstallExists)
					ui.Checkbox(a.deleteArchive, tr.DeleteArchive).Key("del-cb-arch").
						Disabled(!target.ArchiveExists)
					if pdDir := a.softwareSvc.DeletablePortableDataDir(target); pdDir != "" {
						ui.Checkbox(a.deletePortableData, tr.DeletePortableData).Key("del-cb-portable").Disabled(true).Tooltip(pdDir)
					}
					if len(target.PathEntries) > 0 {
						ui.Row().Style(style.Padding(8, 10), style.Radius(8), style.Background(p.accentTint), style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.32)), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Icon(iconPathEnv).Style(style.FontSize(14), style.TextColor(style.Palette.Accent), style.NoShrink(true))
							ui.Text(i18n.Fmt(tr.DeletePathCleanupHintFmt, len(target.PathEntries))).
								Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1))
						})
					}
				}
			}

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("del-cancel").OnClick(func() {
					a.deleteModalOpen.Set(false)
				})
				confirmLabel := tr.Delete
				if !isMgr && target.IsExternal {
					confirmLabel = tr.RemoveShortcut
				}
				ui.PrimaryButton(confirmLabel).Key("del-confirm").
					Style(style.Background(style.Palette.Danger)).
					OnClick(func() {
						delDir := a.deleteInstallDir.Peek() && !target.IsExternal
						delArch := a.deleteArchive.Peek() && !target.IsExternal
						delPortable := a.softwareSvc.DeletablePortableDataDir(target) != ""
						a.deleteModalOpen.Set(false)
						a.busyMsg = tr.HomeDeleting
						a.busyOpen.Set(true)
						a.bumpModal()

						a.runAsync(func() {
							var err error
							if isMgr {
								err = a.softwareSvc.DeleteArchiveFile(target.ArchivePath)
							} else {
								err = a.softwareSvc.DeleteSoftwareWithOptions(target, software.DeleteSoftwareOptions{
									DeleteInstallDir:   delDir,
									DeleteArchive:      delArch,
									DeletePortableData: delPortable,
								})
							}
							a.update(func() {
								a.busyOpen.Set(false)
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
					})
			})
		})
	})
}

func (a *App) renameFolderModalView() {
	tr := a.tr()

	ui.Dialog(a.renameModalOpen, func(panel ui.Element) {
		panel.Key("modal-rename")
		target := a.renameTarget

		submit := func() {
			newName := strings.TrimSpace(a.renameInput.Peek())
			if newName == "" {
				return
			}
			a.renameModalOpen.Set(false)
			if target.IsExternal {
				a.busyMsg = tr.HomeProcessingFiles
			} else {
				a.busyMsg = tr.TileMigrating
			}
			a.busyOpen.Set(true)
			a.bumpModal()

			a.runAsync(func() {
				var err error
				if target.IsExternal {
					err = a.softwareSvc.RenameExternalSoftware(target.ID, newName)
				} else {
					err = a.softwareSvc.RenameSoftwareFolder(target, newName)
				}
				a.update(func() {
					a.busyOpen.Set(false)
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

		ui.Column().Style(style.Width(440), style.Gap(10)).Children(func() {
			ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Bold))
			if target.IsExternal {
				ui.Text(tr.RenameExternalHint).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			ui.Text(tr.TileCurrentPath).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Text(target.InstallPath).Style(style.FontSize(12)).Selectable()
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.TextInput(a.renameInput).
				Placeholder(placeholder).
				OnSubmit(submit).
				Key("rename-input").
				AutoFocus()

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("rename-cancel").OnClick(func() {
					a.renameModalOpen.Set(false)
				})
				ui.PrimaryButton(tr.Confirm).Key("rename-ok").
					Disabled(func() bool { return strings.TrimSpace(a.renameInput.Get()) == "" }).
					OnClick(submit)
			})
		})
	})
}

func (a *App) scanConfirmModalView() {
	tr := a.tr()

	ui.Dialog(a.scanConfirmOpen, func(panel ui.Element) {
		panel.Key("modal-scan-confirm")
		installPath := a.settingsSvc.GetInstallPath()

		ui.Column().Style(style.Width(460), style.Gap(12)).Children(func() {
			ui.Text(tr.ScanArchiveTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Text(i18n.Fmt(tr.ScanArchiveHintFmt, installPath)).Style(style.FontSize(13))
			ui.Text(func() string {
				if a.scanCreateBackup.Get() {
					return i18n.Fmt(tr.ScanArchiveBackupOnFmt, a.scanBackupDirText)
				}
				return tr.ScanArchiveBackupOff
			}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Switch(a.scanCreateBackup, "").Key("scan-toggle").Label(tr.ScanArchiveToggle)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(tr.ScanArchiveToggle).Style(style.FontSize(13), style.FontWeight(style.Bold))
					ui.Text(tr.ScanArchiveToggleHint).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("scan-cancel").OnClick(func() {
					a.scanConfirmOpen.Set(false)
				})
				ui.PrimaryButton(tr.ScanArchiveStart).Key("scan-start").OnClick(func() {
					a.startBatchScan()
				})
			})
		})
	})
}

func (a *App) scanProgressModalView() {
	tr := a.tr()
	blockingOverlayDialog(a.scanProgressOpen, "modal-scan-progress", func() {
		ui.Column().Style(style.Width(400), style.Gap(10)).Children(func() {
			ui.Text(tr.ScanScanning).Style(style.FontSize(15), style.FontWeight(style.Bold))
			ui.ProgressBar(func() float64 {
				_ = a.modalRev.Get()
				if a.scanTotal > 0 {
					return float64(a.scanDone) / float64(a.scanTotal)
				}
				return -1.0
			})
			ui.Text(func() string {
				_ = a.modalRev.Get()
				percent := 0
				if a.scanTotal > 0 {
					percent = int(float64(a.scanDone) / float64(a.scanTotal) * 100)
				}
				return i18n.Fmt(tr.ScanProgressFmt, a.scanDone, a.scanTotal, percent)
			}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.scanCurrent != ""
			}, func() {
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return i18n.Fmt(tr.ScanCurrentFmt, a.scanCurrent)
				}).Style(style.FontSize(12), style.SingleLine(true))
			})
		})
	})
}

func (a *App) associationModalView() {
	tr := a.tr()

	ui.Dialog(a.assocModalOpen, func(panel ui.Element) {
		panel.Key("modal-assoc")
		ui.Column().Style(style.Width(540), style.Gap(12)).Children(func() {
			ui.Text(i18n.Fmt(tr.AssocFoundFmt, len(a.assocSuggestions))).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Text(tr.AssocHint).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))

			ui.ScrollView().Key("assoc-scroll").Style(style.MaxHeight(340)).Children(func() {
				ui.Column().Style(style.Gap(10)).Children(func() {
					for _, sg := range a.assocSuggestions {
						sgCopy := sg
						enabledSig := ui.NewSignal(a.assocEnabled[sgCopy.InstallPath])
						selectedPath := a.assocSelected[sgCopy.InstallPath]

						labels := make([]string, len(sgCopy.Candidates))
						labelToPath := make(map[string]string, len(sgCopy.Candidates))
						selectedLabel := ""
						for i, cand := range sgCopy.Candidates {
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
						selSig := ui.NewSignal(selectedLabel)

						ui.Column().Key("assoc-"+sgCopy.InstallPath).Style(
							style.Padding(10, 12), style.Radius(8), style.Background(style.Palette.Surface),
							style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Gap(8),
						).Children(func() {
							ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
								ui.Switch(enabledSig, "").Key("assoc-sw-" + sgCopy.InstallPath).Label(sgCopy.DisplayName).OnChange(func() {
									a.assocEnabled[sgCopy.InstallPath] = enabledSig.Peek()
								})
								ui.Text(sgCopy.DisplayName).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
							})
							ui.Select(selSig, labels).Key("assoc-sel-" + sgCopy.InstallPath).
								Disabled(func() bool { return !enabledSig.Get() || len(labels) <= 1 }).
								OnChange(func() {
									a.assocSelected[sgCopy.InstallPath] = labelToPath[selSig.Peek()]
								})
						})
					}
				})
			})

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.AssocSkipAll).Key("assoc-skip").OnClick(func() {
					summary := a.assocSummaryText
					a.assocModalOpen.Set(false)
					a.showInfo(tr.ScanSummaryTitle, summary)
					a.reloadHome()
				})
				ui.PrimaryButton(tr.AssocApply).Key("assoc-apply").OnClick(func() {
					resolutions := make([]software.ArchiveAssociationResolution, 0, len(a.assocSuggestions))
					for _, sg := range a.assocSuggestions {
						sel := ""
						if a.assocEnabled[sg.InstallPath] {
							sel = a.assocSelected[sg.InstallPath]
						}
						resolutions = append(resolutions, software.ArchiveAssociationResolution{
							InstallPath:         sg.InstallPath,
							SelectedArchivePath: sel,
						})
					}
					createBak := a.assocCreateBackup.Peek()
					summary := a.assocSummaryText
					a.assocModalOpen.Set(false)
					a.busyMsg = tr.HomeProcessingFiles
					a.busyOpen.Set(true)
					a.bumpModal()

					a.runAsync(func() {
						err := a.softwareSvc.ApplyArchiveAssociations(resolutions, createBak)
						a.update(func() {
							a.busyOpen.Set(false)
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.showInfo(a.tr().ScanSummaryTitle, summary)
							a.reloadHome()
						})
					})
				})
			})
		})
	})
}

func (a *App) manualLinkModalView() {
	tr := a.tr()

	ui.Dialog(a.linkModalOpen, func(panel ui.Element) {
		panel.Key("modal-link")
		title := tr.ArchiveLinkArchive
		if a.linkIsBackup {
			title = tr.ArchiveLinkBackup
		}

		labels := make([]string, 0, len(a.linkNameToID))
		for k := range a.linkNameToID {
			labels = append(labels, k)
		}
		slices.Sort(labels)

		ui.Column().Style(style.Width(420), style.Gap(12)).Children(func() {
			ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Text(a.linkTarget.Name).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			ui.Select(a.linkSelectedName, labels).Key("link-sw-sel")
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if a.linkCurrentlyLinked {
					ui.Button(tr.ArchiveUnlinkAction).Key("link-unlink").Style(style.TextColor(style.Palette.Danger)).OnClick(func() {
						archPath := a.linkTarget.ArchivePath
						a.linkModalOpen.Set(false)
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
					})
				}
				ui.Spacer()
				ui.Button(tr.Cancel).Key("link-cancel").OnClick(func() {
					a.linkModalOpen.Set(false)
				})
				ui.PrimaryButton(tr.ArchiveLinkAction).Key("link-ok").OnClick(func() {
					swID := a.linkNameToID[a.linkSelectedName.Peek()]
					archPath := a.linkTarget.ArchivePath
					a.linkModalOpen.Set(false)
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
				})
			})
		})
	})
}

func (a *App) createBackupModalView() {
	tr := a.tr()

	ui.Dialog(a.backupModalOpen, func(panel ui.Element) {
		panel.Key("modal-create-backup")
		labels := make([]string, 0, len(a.backupNameToID))
		for k := range a.backupNameToID {
			labels = append(labels, k)
		}
		slices.Sort(labels)

		ui.Column().Style(style.Width(420), style.Gap(12)).Children(func() {
			ui.Text(tr.ArchiveCreateBackup).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Select(a.backupSelectedName, labels).Key("bak-sw-sel")
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("bak-cancel").OnClick(func() {
					a.backupModalOpen.Set(false)
				})
				ui.PrimaryButton(tr.Add).Key("bak-ok").OnClick(func() {
					swID := a.backupNameToID[a.backupSelectedName.Peek()]
					var chosen model.Software
					for _, m := range a.backupManaged {
						if m.ID == swID {
							chosen = m
							break
						}
					}
					a.backupModalOpen.Set(false)
					a.busyMsg = tr.ArchiveCreatingBackup
					a.busyOpen.Set(true)
					a.bumpModal()

					a.runAsync(func() {
						path, err := a.softwareSvc.CreateBackupForSoftware(chosen)
						a.update(func() {
							a.busyOpen.Set(false)
							if err != nil {
								a.showInfo(a.tr().Error, err.Error())
								return
							}
							a.toast(a.tr().Success, i18n.Fmt(a.tr().ArchiveBackupCreatedFmt, filepath.Base(path)))
							a.reloadArchives()
						})
					})
				})
			})
		})
	})
}

func (a *App) extensionsModalView() {
	tr := a.tr()

	ui.Dialog(a.extModalOpen, func(panel ui.Element) {
		panel.Key("modal-exts")

		addCustom := func() {
			norm := settings.NormalizeExtensions([]string{a.extCustom.Peek()})
			if len(norm) == 0 {
				a.extError = tr.SettingsExtInvalid
				a.bumpModal()
				return
			}
			v := norm[0]
			if a.extDraft[v] {
				a.extError = tr.SettingsExtExists
				a.bumpModal()
				return
			}
			a.extDraft[v] = true
			a.extCustom.Set("")
			a.extError = ""
			a.bumpModal()
		}

		ui.Column().Style(style.Width(420), style.Gap(12)).Children(func() {
			ui.Text(tr.SettingsSelectExtensions).Style(style.FontSize(16), style.FontWeight(style.Bold))

			ui.Text(tr.SettingsCommonExtensions).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Dynamic(func() {
				_ = a.modalRev.Get()
				ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
					for _, ext := range settings.CommonExecutableExtensions {
						extCopy := ext
						togSig := ui.NewSignal(a.extDraft[extCopy])
						ui.Toggle(togSig, "."+extCopy).Key("ext-tog-" + extCopy).OnChange(func() {
							if togSig.Peek() {
								a.extDraft[extCopy] = true
							} else {
								delete(a.extDraft, extCopy)
							}
							a.extError = ""
							a.bumpModal()
						})
					}
				})
			})

			ui.Text(tr.SettingsCustomExtensions).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.TextInput(a.extCustom).
					Placeholder(tr.SettingsExtPlaceholder).
					OnSubmit(addCustom).
					Key("ext-custom-in").
					Style(style.Grow(1))

				ui.Button(tr.Add).Key("ext-custom-add").OnClick(addCustom)
			})
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.extError != ""
			}, func() {
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return a.extError
				}).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
			})

			// 已选列表
			ui.Dynamic(func() {
				_ = a.modalRev.Get()
				selected := make([]string, 0, len(a.extDraft))
				for k, on := range a.extDraft {
					if on {
						selected = append(selected, k)
					}
				}
				slices.Sort(selected)
				btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
				ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
					for _, ext := range selected {
						extCopy := ext
						ui.Row().Key("ext-sel-"+extCopy).Style(style.Padding(4, 10), style.Radius(999), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Text("." + extCopy).Style(style.FontSize(12))
							ui.ButtonBase().Key("ext-del-"+extCopy).Group().
								Style(style.Width(16), style.Height(16), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), btnAttr).
								Label(tr.Remove).
								OnClick(func() {
									delete(a.extDraft, extCopy)
									a.bumpModal()
								}).Children(func() {
								ui.Icon(iconX).Style(style.FontSize(11), iconAttr)
							})
						})
					}
				})
			})

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("ext-cancel").OnClick(func() {
					a.extModalOpen.Set(false)
				})
				ui.PrimaryButton(tr.Confirm).Key("ext-ok").OnClick(func() {
					selected := make([]string, 0, len(a.extDraft))
					for k, on := range a.extDraft {
						if on {
							selected = append(selected, k)
						}
					}
					slices.Sort(selected)
					if len(selected) == 0 {
						a.extError = tr.SettingsExtSelectAtLeastOne
						a.bumpModal()
						return
					}
					a.setExts = settings.NormalizeExtensions(selected)
					a.extModalOpen.Set(false)
					a.saveExecutableSettings()
				})
			})
		})
	})
}

func (a *App) unsavedSettingsModalView() {
	tr := a.tr()
	ui.Dialog(a.unsavedModalOpen, func(panel ui.Element) {
		panel.Key("modal-unsaved")
		ui.Column().Style(style.Width(420), style.Gap(12)).Children(func() {
			ui.Text(tr.SettingsUnsavedTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Text(tr.SettingsUnsavedMessage).Style(style.FontSize(13))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("unsaved-cancel").OnClick(func() {
					a.unsavedModalOpen.Set(false)
				})
				ui.Button(tr.SettingsDiscardChanges).Key("unsaved-discard").OnClick(func() {
					a.unsavedModalOpen.Set(false)
					a.loadSettingsSnapshot()
					a.navigateNow(a.pendingNavPage)
				})
				ui.PrimaryButton(tr.SettingsSaveAndContinue).Key("unsaved-save").OnClick(func() {
					if a.saveAllSettings() {
						a.unsavedModalOpen.Set(false)
						a.navigateNow(a.pendingNavPage)
					}
				})
			})
		})
	})
}

func (a *App) updateModalView() {
	c := ui.Current()
	sizeR := c.Size()

	ui.Watch(a.updateModalOpen.Get, func(open, prev bool) {
		if prev && !open && a.updateCancel != nil {
			a.updateCancel()
			a.updateCancel = nil
		}
	})

	ui.Dialog(a.updateModalOpen, func(panel ui.Element) {
		panel.Key("modal-update").Style(style.MaxWidth(780))
		if a.updateInfo == nil {
			return
		}
		p := palette()
		tr := a.tr()
		info := cloneReleaseInfo(*a.updateInfo)
		notesReleases := info.IncludedUpdates
		if len(notesReleases) == 0 {
			notesReleases = []updater.ReleaseInfo{info}
		}
		isMultiVersion := len(notesReleases) > 1

		ui.Column().Style(
			style.Gap(12),
			style.Dynamic(func() style.Attr {
				winW := sizeR.Get().Width
				if winW <= 0 {
					winW = 1020
				}
				maxModalW := max(float32(320), winW-72)
				modalW := min(max(winW*0.58, 500), 720)
				if modalW > maxModalW {
					modalW = maxModalW
				}
				return style.Width(modalW)
			}),
		).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
				titleFmt := tr.UpdateNewVersionFmt
				if info.Prerelease {
					titleFmt = tr.UpdateNewPrereleaseVersionFmt
				}
				ui.Text(i18n.Fmt(titleFmt, info.Version)).Style(style.FontSize(16), style.FontWeight(style.Bold))
				if info.Prerelease {
					pillBadge(tr.UpdatePrereleaseBadge, p.warningTint, style.Palette.Warning)
				}
				if isMultiVersion {
					pillBadge(i18n.Fmt(tr.UpdateMultiVersionBadgeFmt, len(notesReleases)), p.accentTint, style.Palette.Accent)
				} else if info.PublishedAt != "" {
					pillBadge(info.PublishedAt, p.subtleBg, style.Palette.TextMuted)
				}
			})

			ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
				ui.Text(tr.UpdateContent).Style(style.FontSize(13), style.FontWeight(style.Bold))
				if isMultiVersion {
					pillBadge(i18n.Fmt(tr.UpdateVersionSpanFmt, version.FullVersion(), info.Version), p.subtleBg, style.Palette.TextMuted)
				}
			})

			ui.ScrollView().Key("update-notes-scroll").Style(
				style.Width(style.Fill), style.Padding(12), style.Radius(10),
				style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder),
				style.Dynamic(func() style.Attr {
					winH := sizeR.Get().Height
					if winH <= 0 {
						winH = 720
					}
					if isMultiVersion {
						return style.Height(min(max(winH-320, 210), 400))
					}
					return style.Height(min(max(winH-360, 170), 340))
				}),
			).Children(func() {
				if !isMultiVersion {
					a.renderChangelogBody("update-notes-body", info.Changelog)
					return
				}
				ui.Column().Key("update-notes-multi").Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
					for idx, rel := range notesReleases {
						isLatest := idx == 0
						cardKey := fmt.Sprintf("update-notes-v%d", idx)
						ui.Column().Key(cardKey).Style(
							style.Width(style.Fill), style.Padding(12), style.Radius(8),
							style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
							style.Gap(8),
						).Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Wrap(true), style.Width(style.Fill)).Children(func() {
								verBg := p.subtleBg
								verFg := style.Palette.Text
								if isLatest {
									verBg = p.accentTint
									verFg = style.Palette.Accent
								}
								pillBadge(rel.Version, verBg, verFg)
								if rel.Prerelease {
									pillBadge(tr.UpdatePrereleaseBadge, p.warningTint, style.Palette.Warning)
								}
								if isLatest {
									pillBadge(tr.ChangelogLatestBadge, p.accentTint, style.Palette.Accent)
								}
								if rel.PublishedAt != "" {
									pillBadge(rel.PublishedAt, p.subtleBg, style.Palette.TextMuted)
								}
							})
							ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(p.cardBorder))
							a.renderChangelogBody(cardKey+"-body", rel.Changelog)
						})
					}
				})
			})

			ui.Dynamic(func() {
				_ = a.updateRev.Get()
				if a.updateDownloading || a.updateInstalling || a.updateStatus != "" {
					ui.Column().Style(style.Gap(6)).Children(func() {
						statusColor := style.Palette.TextMuted
						if a.updateFailed {
							statusColor = style.Palette.Danger
						}
						ui.Text(a.updateStatus).Style(style.FontSize(12), style.TextColor(statusColor))
						if a.updateDownloading || a.updateInstalling {
							ui.ProgressBar(a.updateProgress)
							ui.Row().Style(style.Justify(style.End)).Children(func() {
								ui.Text(fmtPercent(a.updateProgress)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							})
						}
					})
				}
			})

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("upd-cancel").OnClick(func() {
					if a.updateCancel != nil {
						a.updateCancel()
						a.updateCancel = nil
					}
					a.updateModalOpen.Set(false)
				})
				ui.Show(func() bool {
					_ = a.updateRev.Get()
					return !a.updateDownloading && !a.updateInstalling
				}, func() {
					ui.PrimaryButton(func() string {
						_ = a.updateRev.Get()
						if a.updateFailed {
							return tr.Retry
						}
						return tr.UpdateDownloadBtn
					}).Key("upd-start").OnClick(func() {
						a.startDownloadAndInstallUpdate()
					})
				})
			})
		})
	})
}

func (a *App) reinstallConfirmModalView() {
	tr := a.tr()
	ui.AlertDialog(a.reinstallConfirmOpen,
		tr.SettingsReinstallConfirm, tr.SettingsReinstallMessage,
		ui.AlertButton{Label: tr.Cancel},
		ui.AlertButton{Label: tr.SettingsReinstallButton, OnClick: func() {
			a.startCheckForUpdate(true, false)
		}},
	)
}

func (a *App) devIconTestModalView() {
	tr := a.tr()

	ui.Dialog(a.devIconModalOpen, func(panel ui.Element) {
		panel.Key("modal-dev-icon")
		if a.devIconBmp == nil {
			return
		}
		p := palette()
		ui.Column().Style(style.Width(460), style.Gap(12)).Children(func() {
			ui.Text(tr.DevIconTest).Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Column().Style(style.Gap(2)).Children(func() {
				ui.Text(tr.DevFileName+filepath.Base(a.devIconPath)).Style(style.FontSize(13), style.FontWeight(style.Bold))
				if a.devIconDesc != "" {
					ui.Text(tr.DevFileDesc + a.devIconDesc).Style(style.FontSize(12))
				}
				if a.devIconVersion != "" {
					ui.Text(tr.DevFileVersion + a.devIconVersion).Style(style.FontSize(12))
				}
				ui.Text(a.devIconPath).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
			})

			ui.Row().Style(style.Gap(12)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
					ui.Image(a.devIconBmp).Fit(ui.Contain).Style(style.Width(32), style.Height(32))
					ui.Text(tr.DevMethod1).Style(style.FontSize(12), style.FontWeight(style.Bold))
					ui.Text(tr.DevMethod1Desc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
				ui.Column().Style(style.Grow(1), style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
					ui.Image(a.devIconBmp).Fit(ui.Contain).Style(style.Width(64), style.Height(64))
					ui.Text(tr.DevMethod2).Style(style.FontSize(12), style.FontWeight(style.Bold))
					ui.Text(tr.DevMethod2Desc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})

			ui.Column().Style(style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(8)).Children(func() {
				ui.Text(tr.DevMethod3).Style(style.FontSize(12), style.FontWeight(style.Bold))
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.PrimaryButton("").Key("dev-preview-btn").Children(func() {
						ui.Image(a.devIconBmp).Fit(ui.Contain).Style(style.Width(18), style.Height(18))
						ui.Text(tr.DevButtonWithIcon).Style(style.SingleLine(true))
					})
					ui.Button("").Key("dev-preview-btn2").Children(func() {
						ui.Image(a.devIconBmp).Fit(ui.Contain).Style(style.Width(18), style.Height(18))
						ui.Text(tr.DevButtonWithIcon).Style(style.SingleLine(true))
					})
				})
			})

			ui.Text(tr.DevIconHint).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Justify(style.End)).Children(func() {
				ui.PrimaryButton(tr.Close).Key("dev-icon-close").OnClick(func() {
					a.devIconModalOpen.Set(false)
				})
			})
		})
	})
}

func modalIconButton(key string, ico *ui.SVG, label string, primary bool) ui.Element {
	var btn ui.Element
	if primary {
		btn = ui.PrimaryButton("").Key(key)
	} else {
		btn = ui.Button("").Key(key)
	}
	return btn.Label(label).Children(func() {
		ui.Icon(ico).Style(style.FontSize(14), style.NoShrink(true))
		ui.Text(label).Style(style.SingleLine(true))
	})
}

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
			portableChanged := portableEnabled != target.PortableData || strings.TrimSpace(target.PortableDataDir) != portableDir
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
					modalIconButton("sw-gen-catalog", iconPackage, tr.CatalogViewInCatalog, false).OnClick(func() {
						a.swSettingsModalOpen.Set(false)
						a.openSoftwareInCatalog(target)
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

	// 4. 移除或删除危险操作区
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

func (a *App) programHelpModalView() {
	tr := a.tr()

	ui.Watch(a.helpModalOpen.Get, func(open, prev bool) {
		if prev && !open {
			if a.helpCancel != nil {
				a.helpCancel()
				a.helpCancel = nil
			}
			a.helpRunSeq++
			a.helpLoading = false
			if a.helpReturnToSwSettings {
				a.helpReturnToSwSettings = false
				a.swSettingsModalOpen.Set(true)
			}
			a.bumpModal()
		}
	})

	ui.Dialog(a.helpModalOpen, func(panel ui.Element) {
		panel.Key("modal-program-help").Style(style.MaxWidth(720))
		p := palette()
		monoFont := "Cascadia Mono, Consolas, JetBrains Mono, monospace"
		if font := a.fontFamily.Peek(); font != "" {
			monoFont += ", " + settings.BuildFontStack(font)
		}

		ui.Column().Style(style.Width(660), style.Gap(10)).Children(func() {
			// 标题与执行状态徽章
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconHelp).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return i18n.Fmt(tr.HelpTitleFmt, a.displayNameFor(a.helpTarget))
				}).Style(style.FontSize(16), style.FontWeight(style.Bold), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					if a.helpLoading {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
							ui.Spinner().Style(style.Width(14), style.Height(14))
							ui.Text(tr.HelpRunning).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
					} else if a.helpTimedOut {
						pillBadge(tr.HelpTimedOutBadge, p.warningTint, style.Palette.Warning)
					} else if a.helpCanceled {
						pillBadge(tr.HelpCanceledBadge, p.subtleBg, style.Palette.TextMuted)
					} else if a.helpErr != "" {
						pillBadge(tr.HelpErrorBadge, p.dangerTint, style.Palette.Danger)
					} else if a.helpExitCode >= 0 {
						bg := p.successTint
						fg := style.Palette.Success
						if a.helpExitCode != 0 {
							bg = p.warningTint
							fg = style.Palette.Warning
						}
						pillBadge(i18n.Fmt(tr.HelpExitCodeFmt, a.helpExitCode, formatHelpDuration(a.helpDuration)), bg, fg)
					}
				})
			})

			// 目标程序选择或当前命令预览
			if len(a.helpExecChoices) > 1 {
				labels, labelToPath, selectedLabel := buildHelpExecChoices(a.helpExecChoices, a.helpTarget.InstallPath, a.helpSelectedExe)
				selSig := ui.NewSignal(selectedLabel)
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(tr.HelpTargetExe).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					ui.Select(selSig, labels).Key("help-exe-select").Style(style.Grow(1)).OnChange(func() {
						if next, ok := labelToPath[selSig.Peek()]; ok && !winutil.SamePath(next, a.helpSelectedExe) {
							a.helpSelectedExe = next
							a.runProgramHelp()
						}
					})
				})
			} else {
				ui.Show(func() bool {
					_ = a.modalRev.Get()
					return a.helpCmdDisplay != ""
				}, func() {
					ui.Text(func() string {
						_ = a.modalRev.Get()
						return a.helpCmdDisplay
					}).Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Width(style.Fill)).TruncateMiddle().Selectable()
				})
			}

			// 帮助参数输入与运行 / 停止按钮
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.TextInput(a.helpArgs).
					Placeholder(tr.HelpArgsPlaceholder).
					OnSubmit(func() {
						if !a.helpLoading {
							a.runProgramHelp()
						}
					}).
					Key("help-args-input").
					Style(style.Grow(1))
				ui.Show(func() bool {
					_ = a.modalRev.Get()
					return a.helpLoading
				}, func() {
					ui.Button(tr.HelpStopBtn).Key("help-stop-btn").OnClick(func() {
						a.stopProgramHelp()
					})
				}, func() {
					ui.PrimaryButton(tr.HelpRunBtn).Key("help-run-btn").OnClick(func() {
						a.runProgramHelp()
					})
				})
			})

			// 常见帮助参数快捷切换芯片
			presets := []string{"--help", "-h", "/?", "help", "--version"}
			ui.Dynamic(func() {
				curArgs := strings.TrimSpace(a.helpArgs.Get())
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					for _, preset := range presets {
						presetCopy := preset
						filterChip("help-preset-"+presetCopy, presetCopy, -1, curArgs == presetCopy).OnClick(func() {
							a.helpArgs.Set(presetCopy)
							a.runProgramHelp()
						})
					}
				})
			})

			// 帮助输出滚动区域
			ui.ScrollView().Key("help-output-scroll").TrackScroll(a.helpScrollState).
				Style(style.Height(290), style.Width(style.Fill), style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder)).Children(func() {
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					if a.helpLoading {
						ui.Column().Style(style.Width(style.Fill), style.Height(260), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
							ui.Spinner().Style(style.Width(20), style.Height(20))
							ui.Text(i18n.Fmt(tr.HelpRunningCmdFmt, a.helpCmdDisplay)).
								Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
						return
					}
					if a.helpErr != "" {
						ui.Text(a.helpErr).Style(style.FontSize(12), style.TextColor(style.Palette.Danger), style.Width(style.Fill)).Selectable()
						return
					}
					ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						if a.helpTimedOut {
							helpNoticeBanner(tr.HelpTimedOutHint, p.warningTint, style.Palette.Warning)
						}
						if a.helpCanceled {
							helpNoticeBanner(tr.HelpCanceledHint, p.card, style.Palette.TextMuted)
						}
						if a.helpTruncated {
							helpNoticeBanner(tr.HelpTruncatedHint, p.warningTint, style.Palette.Warning)
						}
						if strings.TrimSpace(a.helpOutput) == "" {
							ui.Text(tr.HelpEmptyOutput).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
						} else {
							ui.Text(a.helpOutput).Style(style.Font(monoFont), style.FontSize(12), style.LineHeight(1.45), style.Width(style.Fill)).Selectable()
						}
					})
				})
			})

			// 底部操作栏：复制输出与关闭
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button("").Key("help-copy-btn").Label(tr.HelpCopyOutput).
					Disabled(func() bool {
						_ = a.modalRev.Get()
						return a.helpLoading || strings.TrimSpace(a.helpOutput) == ""
					}).
					OnClick(func() {
						a.writeClipboard(a.helpOutput)
						a.toast(tr.Success, tr.HelpCopiedToast)
					}).
					Children(func() {
						ui.Icon(iconCopy).Style(style.FontSize(14))
						ui.Text(tr.HelpCopyOutput).Style(style.SingleLine(true))
					})
				ui.Spacer()
				ui.PrimaryButton(tr.Close).Key("help-close-btn").OnClick(func() {
					a.closeProgramHelpModal()
				})
			})
		})
	})
}

func helpNoticeBanner(text string, bg, fg style.Color) {
	ui.Row().Style(style.Padding(6, 10), style.Radius(6), style.Background(bg), style.Width(style.Fill)).Children(func() {
		ui.Text(text).Style(style.FontSize(12), style.TextColor(fg), style.Width(style.Fill))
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
