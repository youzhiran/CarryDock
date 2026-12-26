package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"carrydock/internal/i18n"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/updater"
	"carrydock/internal/version"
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
	a.swSetUnsavedModalView()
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
										meta := a.trackExeMeta(pCopy)
										if meta != nil && meta.loading {
											ui.Spinner().Style(style.Width(14), style.Height(14))
											return
										}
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
											meta := a.trackExeMeta(pCopy)
											if meta != nil && meta.desc != "" {
												return fmt.Sprintf("%s  (%s)", meta.desc, filepath.Base(pCopy))
											}
											return filepath.Base(pCopy)
										}).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0))
										ui.Dynamic(func() {
											if meta := a.trackExeMeta(pCopy); meta != nil && meta.version != "" {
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
								if a.catalogSvc != nil && a.setCatalogEnabled.Peek() {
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
				curVer = a.trackedVersionForPath(info.ExistingManagedSoftware.ExecutablePath)
			}
			if info.IncomingVersion != "" {
				newVer = info.IncomingVersion
			} else if info.SourceType == software.SourceExecutable && info.SourcePath != "" {
				newVer = a.trackedVersionForPath(info.SourcePath)
			}
			verCmp := software.CompareVersions(newVer, curVer)

			modalTitle := tr.DupDetected
			modalHelp := i18n.Fmt(tr.DupHelpFmt, info.IntendedName)
			renameHint := tr.DupRenameHint
			renameBtnText := tr.DupRenameAdd
			backupOverwriteBtnText := tr.DupBackupOverwrite
			overwriteBtnText := tr.DupOverwrite
			if isReplaceFlow {
				oldDisplayName := a.trackedDisplayNameFor(*info.ExistingManagedSoftware)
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
