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
	"github.com/egoist/mygo/ui"
)

func (a *App) enterHomeBatchMode() {
	a.reorderMode = false
	a.homeBatchMode = true
	a.homeBatchSelected = make(map[string]bool)
}

func (a *App) exitHomeBatchMode() {
	a.homeBatchMode = false
	a.homeBatchSelected = nil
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
	a.batchDeleteInstallDir = false
	a.batchDeleteArchive = false
	a.batchDeleteModalOpen = true
}

func (a *App) openBatchNewGroupModal(target string, ids []string) {
	if len(ids) == 0 {
		return
	}
	a.batchNewGroupTarget = target
	a.batchNewGroupIDs = slices.Clone(ids)
	a.batchNewGroupName = ""
	a.batchNewGroupErr = ""
	a.batchNewGroupModalOpen = true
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

	a.busyOpen = true
	a.busyMsg = tr.HomeProcessingFiles

	a.runAsync(func() {
		startMenuDir, err := winutil.StartMenuDir()
		if err != nil {
			a.update(func() {
				a.busyOpen = false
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
			a.busyOpen = false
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
}

func (a *App) exitLauncherBatchMode() {
	a.launcherBatchMode = false
	a.launcherBatchSelected = nil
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

func (a *App) batchDeleteModalView(c *ui.Context) {
	if !a.batchDeleteModalOpen {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
	items := a.batchDeleteItems

	normalCount, externalCount := 0, 0
	validDirCount, validArchCount, pathEntryCount := 0, 0, 0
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
		pathEntryCount += len(sw.PathEntries)
	}

	ui.Modal(c.Key("modal-batch-delete"), &a.batchDeleteModalOpen, func() {
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, i18n.Fmt(tr.BatchDeleteTitleFmt, len(items))).FontSize(16).Bold()
			ui.Text(c, i18n.Fmt(tr.BatchDeleteSummaryFmt, len(items), normalCount, externalCount)).FontSize(13)

			if normalCount > 0 {
				ui.Checkbox(c.Key("batch-del-cb-dir"), &a.batchDeleteInstallDir,
					i18n.Fmt(tr.BatchDeleteNormalDirCb, validDirCount)).Disabled(validDirCount == 0)
				ui.Checkbox(c.Key("batch-del-cb-arch"), &a.batchDeleteArchive,
					i18n.Fmt(tr.BatchDeleteNormalArchCb, validArchCount)).Disabled(validArchCount == 0)
			}

			if externalCount > 0 {
				ui.Row(c).Padding(8, 10).Radius(8).Background(p.accentTint).
					Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconExternalLink).FontSize(14).TextColor(t.Accent).Shrink(0)
					ui.Text(c, i18n.Fmt(tr.BatchDeleteExternalSafeNoteFmt, externalCount)).
						FontSize(12).TextColor(t.Text).Grow(1)
				})
			}

			if pathEntryCount > 0 {
				ui.Row(c).Padding(8, 10).Radius(8).Background(p.accentTint).
					Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconPathEnv).FontSize(14).TextColor(t.Accent).Shrink(0)
					ui.Text(c, i18n.Fmt(tr.DeletePathCleanupHintFmt, pathEntryCount)).
						FontSize(12).TextColor(t.Text).Grow(1)
				})
			}

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("batch-del-cancel"), tr.Cancel).Clicked() {
					a.batchDeleteModalOpen = false
				}
				delBtn := ui.PrimaryButton(c.Key("batch-del-confirm"), tr.BatchDeleteBtn).Background(t.Danger)
				if delBtn.Clicked() {
					snapshot := slices.Clone(items)
					delDir := a.batchDeleteInstallDir
					delArch := a.batchDeleteArchive
					a.batchDeleteModalOpen = false
					a.busyOpen = true
					a.busyMsg = tr.HomeDeleting

					a.runAsync(func() {
						summary, err := a.softwareSvc.BatchDeleteSoftware(snapshot, delDir, delArch)
						a.update(func() {
							a.busyOpen = false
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
				}
			})
		})
	})
}

func (a *App) batchNewGroupModalView(c *ui.Context) {
	if !a.batchNewGroupModalOpen {
		return
	}
	t := c.Theme()
	tr := a.tr()

	submit := func() {
		name := strings.TrimSpace(a.batchNewGroupName)
		if name == "" {
			a.batchNewGroupErr = tr.LauncherGroupNameEmptyErr
			return
		}
		target := a.batchNewGroupTarget
		ids := slices.Clone(a.batchNewGroupIDs)
		cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
		a.batchNewGroupModalOpen = false
		a.batchNewGroupErr = ""

		if target == "launcher" {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				next, _ := launcher.MoveTilesToNewGroup(cur, ids, name, cols)
				return next
			})
			a.launcherBatchSelected = make(map[string]bool)
		} else {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.PlaceSoftwareBatch(cur, ids, launcher.PlacementNewGroup, name, cols)
			})
		}
		a.toast(tr.Success, i18n.Fmt(tr.BatchMovedToGroupFmt, len(ids), name))
	}

	ui.Modal(c.Key("modal-batch-new-group"), &a.batchNewGroupModalOpen, func() {
		ui.Column(c).Width(400).Gap(12).Children(func() {
			ui.Text(c, tr.BatchNewGroupTitle).FontSize(16).Bold()
			ui.Text(c, tr.LauncherGroupNameLabel).FontSize(12).TextColor(t.TextMuted)
			in := ui.TextInput(c.Key("batch-new-grp-input"), &a.batchNewGroupName).
				Placeholder(tr.LauncherGroupNamePlaceholder).AutoFocus()
			if in.Changed() {
				a.batchNewGroupErr = ""
			}
			if in.Submitted() {
				submit()
			}
			if a.batchNewGroupErr != "" {
				ui.Text(c, a.batchNewGroupErr).FontSize(12).TextColor(t.Danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("batch-new-grp-cancel"), tr.Cancel).Clicked() {
					a.batchNewGroupModalOpen = false
				}
				if ui.PrimaryButton(c.Key("batch-new-grp-ok"), tr.Confirm).Clicked() {
					submit()
				}
			})
		})
	})
}
