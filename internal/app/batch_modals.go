package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/model"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) enterHomeBatchMode() {
	a.reorderMode = false
	a.homeBatchMode = true
	a.homeBatchSelected = make(map[string]bool)
	a.bumpHome()
}

func (a *App) exitHomeBatchMode() {
	if !a.homeBatchMode && len(a.homeBatchSelected) == 0 {
		return
	}
	a.homeBatchMode = false
	a.homeBatchSelected = nil
	a.bumpHome()
}

func (a *App) selectedHomeSoftware() []model.Software {
	if len(a.homeBatchSelected) == 0 {
		return nil
	}
	var out []model.Software
	for _, sw := range a.managed {
		if a.homeBatchSelected[sw.ID] {
			out = append(out, sw)
		}
	}
	return out
}

func (a *App) openBatchDeleteModal(items []model.Software) {
	if len(items) == 0 {
		return
	}
	a.batchDeleteItems = slices.Clone(items)
	a.batchDeleteInstallDir.Set(false)
	a.batchDeleteArchive.Set(false)
	hasPortable := false
	for _, sw := range items {
		if a.softwareSvc.DeletablePortableDataDir(sw) != "" {
			hasPortable = true
			break
		}
	}
	a.batchDeletePortableData.Set(hasPortable)
	a.batchDeleteModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) openBatchNewGroupModal(target string, ids []string) {
	if len(ids) == 0 {
		return
	}
	a.batchNewGroupTarget = target
	a.batchNewGroupIDs = slices.Clone(ids)
	a.batchNewGroupName.Set("")
	a.batchNewGroupErr = ""
	a.batchNewGroupModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) runHomeBatchPlaceInGroup(ids []string, groupID, groupTitle string) {
	if len(ids) == 0 {
		return
	}
	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		return launcher.PlaceSoftwareInGroup(cur, ids, groupID, cols)
	})
	a.toast(a.tr().Success, i18n.Fmt(a.tr().BatchMovedToGroupFmt, len(ids), groupTitle))
}

func (a *App) runHomeBatchSetLauncherVisible(ids []string, visible bool) {
	if len(ids) == 0 {
		return
	}
	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		if visible {
			return launcher.PlaceSoftwareBatch(cur, ids, launcher.PlacementDefaultGroup, "", cols)
		}
		return launcher.PlaceSoftwareBatch(cur, ids, launcher.PlacementHidden, "", cols)
	})
	tr := a.tr()
	if visible {
		a.toast(tr.Success, i18n.Fmt(tr.BatchShownInLauncherFmt, len(ids)))
	} else {
		a.toast(tr.Success, i18n.Fmt(tr.BatchHiddenInLauncherFmt, len(ids)))
	}
}

func (a *App) runBatchAddToStartMenu(items []model.Software) {
	tr := a.tr()
	type lnkTask struct {
		exe  string
		name string
		args string
	}
	var tasks []lnkTask
	for _, sw := range items {
		if !sw.InstallExists || strings.TrimSpace(sw.ExecutablePath) == "" {
			continue
		}
		tasks = append(tasks, lnkTask{
			exe:  sw.ExecutablePath,
			name: a.displayNameFor(sw),
			args: sw.LaunchArgs,
		})
	}
	if len(tasks) == 0 {
		a.toast(tr.Warning, tr.BatchStartMenuNoneValid)
		return
	}

	a.busyMsg = tr.HomeProcessingFiles
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		startMenuDir, err := winutil.StartMenuDir()
		if err != nil {
			a.update(func() {
				a.busyOpen.Set(false)
				a.showInfo(a.tr().Error, i18n.Fmt(a.tr().TileAddToStartMenuErrFmt, err.Error()))
			})
			return
		}
		if selfExe, exeErr := os.Executable(); exeErr == nil {
			selfLnk := filepath.Join(startMenuDir, tr.AppName+".lnk")
			if _, statErr := os.Stat(selfLnk); errors.Is(statErr, os.ErrNotExist) {
				_ = winutil.CreateShortcut(selfExe, selfLnk, tr.AppName)
			}
		}

		okCount := 0
		var firstErr error
		for _, t := range tasks {
			safeName := software.SanitizeSoftwareName(t.name)
			lnkPath := filepath.Join(startMenuDir, safeName+".lnk")
			if err := winutil.CreateShortcutWithArgs(t.exe, lnkPath, t.name, t.args); err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				okCount++
			}
		}
		a.update(func() {
			a.busyOpen.Set(false)
			curTr := a.tr()
			if okCount == 0 && firstErr != nil {
				a.showInfo(curTr.Error, i18n.Fmt(curTr.TileAddToStartMenuErrFmt, firstErr.Error()))
				return
			}
			a.toast(curTr.Success, i18n.Fmt(curTr.BatchStartMenuDoneFmt, okCount))
			a.exitHomeBatchMode()
		})
	})
}

func (a *App) enterLauncherBatchMode() {
	a.launcherBatchMode = true
	a.launcherBatchSelected = make(map[string]bool)
	a.launcherPage.drag = tileDragState{}
	a.launcherPage.editingGroupID = ""
	a.launcherPage.expandedFolderID = ""
	a.launcherPage.editingFolderTitle = false
	a.bumpLauncher()
}

func (a *App) exitLauncherBatchMode() {
	if !a.launcherBatchMode && len(a.launcherBatchSelected) == 0 {
		return
	}
	a.launcherBatchMode = false
	a.launcherBatchSelected = nil
	a.bumpLauncher()
}

func (a *App) launcherBatchSelectedIDs(layout launcher.Layout) (allIDs, nonFolderIDs []string) {
	if len(a.launcherBatchSelected) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool)
	for _, g := range layout.Groups {
		for _, tl := range g.Tiles {
			tid := tl.EffectiveID()
			if tid == "" || seen[tid] || !a.launcherBatchSelected[tid] {
				continue
			}
			seen[tid] = true
			allIDs = append(allIDs, tid)
			if !tl.IsFolder() {
				nonFolderIDs = append(nonFolderIDs, tid)
			}
		}
	}
	return allIDs, nonFolderIDs
}

func (a *App) batchDeleteModalView() {
	ui.Dialog(a.batchDeleteModalOpen, func(panel ui.Element) {
		panel.Key("modal-batch-delete")
		p := palette()
		tr := a.tr()
		items := slices.Clone(a.batchDeleteItems)

		normalCount, externalCount := 0, 0
		validDirCount, validArchCount, validPortableCount, pathEntryCount := 0, 0, 0, 0
		for _, sw := range items {
			if sw.IsExternal {
				externalCount++
			} else {
				normalCount++
				if sw.InstallExists {
					validDirCount++
				}
				if sw.ArchiveExists {
					validArchCount++
				}
			}
			if a.softwareSvc.DeletablePortableDataDir(sw) != "" {
				validPortableCount++
			}
			pathEntryCount += len(sw.PathEntries)
		}

		ui.Column().Style(s.Width(460), s.Gap(12)).Children(func() {
			ui.Text(i18n.Fmt(tr.BatchDeleteTitleFmt, len(items))).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(i18n.Fmt(tr.BatchDeleteSummaryFmt, len(items), normalCount, externalCount)).Style(s.FontSize(13))

			if normalCount > 0 {
				ui.Checkbox(a.batchDeleteInstallDir,
					i18n.Fmt(tr.BatchDeleteNormalDirCb, validDirCount)).Key("batch-del-cb-dir").
					Disabled(validDirCount == 0)
				ui.Checkbox(a.batchDeleteArchive,
					i18n.Fmt(tr.BatchDeleteNormalArchCb, validArchCount)).Key("batch-del-cb-arch").
					Disabled(validArchCount == 0)
			}
			if validPortableCount > 0 {
				ui.Checkbox(a.batchDeletePortableData,
					i18n.Fmt(tr.BatchDeletePortableDataCb, validPortableCount)).Key("batch-del-cb-portable").
					Disabled(true)
			}

			if externalCount > 0 {
				ui.Row().Style(
					s.Padding(8, 10), s.Radius(8), s.Background(p.accentTint),
					s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.32)),
					s.Gap(8), s.Align(s.Center),
				).Children(func() {
					ui.Icon(iconExternalLink).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Text(i18n.Fmt(tr.BatchDeleteExternalSafeNoteFmt, externalCount)).
						Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
				})
			}

			if pathEntryCount > 0 {
				ui.Row().Style(
					s.Padding(8, 10), s.Radius(8), s.Background(p.accentTint),
					s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.32)),
					s.Gap(8), s.Align(s.Center),
				).Children(func() {
					ui.Icon(iconPathEnv).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Text(i18n.Fmt(tr.DeletePathCleanupHintFmt, pathEntryCount)).
						Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
				})
			}

			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(tr.Cancel).Key("batch-del-cancel").OnClick(func() {
					a.batchDeleteModalOpen.Set(false)
				})
				ui.PrimaryButton(tr.BatchDeleteBtn).Key("batch-del-confirm").
					Style(s.Background(s.Palette.Danger)).
					OnClick(func() {
						snapshot := slices.Clone(items)
						delDir := a.batchDeleteInstallDir.Peek()
						delArch := a.batchDeleteArchive.Peek()
						delPortable := validPortableCount > 0
						a.batchDeleteModalOpen.Set(false)
						a.busyMsg = tr.HomeDeleting
						a.busyOpen.Set(true)
						a.bumpModal()

						a.runAsync(func() {
							summary, err := a.softwareSvc.BatchDeleteSoftwareWithOptions(snapshot, software.DeleteSoftwareOptions{
								DeleteInstallDir:   delDir,
								DeleteArchive:      delArch,
								DeletePortableData: delPortable,
							})
							a.update(func() {
								a.busyOpen.Set(false)
								curTr := a.tr()
								if err != nil {
									a.showInfo(curTr.Error, err.Error())
									return
								}
								if len(summary.Failed) > 0 {
									a.toast(curTr.Warning, i18n.Fmt(curTr.BatchDeletePartialFmt, summary.Deleted, len(summary.Failed)))
								} else {
									a.toast(curTr.Success, i18n.Fmt(curTr.BatchDeleteDoneFmt, summary.Deleted))
								}
								a.exitHomeBatchMode()
								a.reloadHome()
							})
						})
					})
			})
		})
	})
}

func (a *App) batchNewGroupModalView() {
	ui.Dialog(a.batchNewGroupModalOpen, func(panel ui.Element) {
		panel.Key("modal-batch-new-group")
		tr := a.tr()

		submit := func() {
			name := strings.TrimSpace(a.batchNewGroupName.Peek())
			if name == "" {
				a.batchNewGroupErr = tr.LauncherGroupNameEmptyErr
				a.bumpModal()
				return
			}
			target := a.batchNewGroupTarget
			ids := slices.Clone(a.batchNewGroupIDs)
			cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
			a.batchNewGroupModalOpen.Set(false)
			a.batchNewGroupErr = ""
			a.bumpModal()

			if target == "launcher" {
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					next, _ := launcher.MoveTilesToNewGroup(cur, ids, name, cols)
					return next
				})
				a.launcherBatchSelected = make(map[string]bool)
				a.bumpLauncher()
			} else {
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.PlaceSoftwareBatch(cur, ids, launcher.PlacementNewGroup, name, cols)
				})
			}
			a.toast(tr.Success, i18n.Fmt(tr.BatchMovedToGroupFmt, len(ids), name))
		}

		ui.Column().Style(s.Width(400), s.Gap(12)).Children(func() {
			ui.Text(tr.BatchNewGroupTitle).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(tr.LauncherGroupNameLabel).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(a.batchNewGroupName).
				Placeholder(tr.LauncherGroupNamePlaceholder).
				OnChange(func() {
					if a.batchNewGroupErr != "" {
						a.batchNewGroupErr = ""
						a.bumpModal()
					}
				}).
				OnSubmit(submit).
				Key("batch-new-grp-input").
				AutoFocus()
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.batchNewGroupErr != ""
			}, func() {
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return a.batchNewGroupErr
				}).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(tr.Cancel).Key("batch-new-grp-cancel").OnClick(func() {
					a.batchNewGroupModalOpen.Set(false)
				})
				ui.PrimaryButton(tr.Confirm).Key("batch-new-grp-ok").OnClick(submit)
			})
		})
	})
}
