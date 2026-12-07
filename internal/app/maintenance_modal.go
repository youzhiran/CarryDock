package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/model"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	maintActionRemove = "remove"
	maintActionRepair = "repair"
)

func maintAddedKey(rootDir, candKey string) string {
	return normalizePathKey(rootDir) + "|" + candKey
}

func (a *App) openMaintenanceModal(report *software.MaintenanceReport) {
	if report == nil || !report.HasFindings() {
		return
	}
	a.maintReport = report
	a.maintInvalidChecked = make(map[string]bool)
	a.maintInvalidAction = make(map[string]string)
	a.maintRepairExeChoice = make(map[string]string)

	for _, issue := range report.AllInvalidIssues() {
		swID := issue.Software.ID
		switch {
		case issue.Kind == software.IssueExternalRootMissing:
			// 外部根目录整体不可访问（如移动硬盘未连接）时默认不勾选，防止误删全部快捷方式。
			a.maintInvalidChecked[swID] = false
			a.maintInvalidAction[swID] = maintActionRemove
		case (issue.Kind == software.IssueManagedExeMissing || issue.Kind == software.IssueExternalExeMissing) && issue.BestExe != "":
			a.maintInvalidChecked[swID] = true
			a.maintInvalidAction[swID] = maintActionRepair
			a.maintRepairExeChoice[swID] = issue.BestExe
		default:
			a.maintInvalidChecked[swID] = true
			a.maintInvalidAction[swID] = maintActionRemove
		}
	}

	a.maintAddedChecked = make(map[string]bool)
	a.maintAddedExeChoice = make(map[string]string)
	a.maintTouchedRoots = make(map[string]bool)
	a.maintRescanningRoots = make(map[string]bool)
	a.maintRescanSeq = make(map[string]uint64)
	for _, ef := range report.ExternalFolders {
		for _, cand := range ef.AddedItems {
			k := maintAddedKey(ef.RootDir, cand.Key)
			a.maintAddedChecked[k] = false
			a.maintAddedExeChoice[k] = cand.SelectedExe
		}
	}

	a.maintIgnoreUnchecked.Set(false)
	a.maintScroll.ScrollTo(0, 0)
	a.maintModalOpen.Set(true)
	a.bumpModal()
}

// changeMaintenanceFolderScan 在维护弹窗中切换指定外部文件夹的扫描模式或深度，立即持久化并重新扫描新增项。
func (a *App) changeMaintenanceFolderScan(rootDir string, nextMode software.ExternalScanMode, nextDepth int) {
	if a.maintReport == nil {
		return
	}
	normMode := software.NormalizeExternalScanMode(nextMode)
	normDepth := software.NormalizeExternalScanDepth(nextDepth)
	rootKey := normalizePathKey(rootDir)
	if a.maintTouchedRoots == nil {
		a.maintTouchedRoots = make(map[string]bool)
	}
	if a.maintRescanningRoots == nil {
		a.maintRescanningRoots = make(map[string]bool)
	}
	if a.maintRescanSeq == nil {
		a.maintRescanSeq = make(map[string]uint64)
	}
	a.maintTouchedRoots[rootKey] = true
	a.maintRescanningRoots[rootKey] = true
	a.maintRescanSeq[rootKey]++
	seq := a.maintRescanSeq[rootKey]

	for fi := range a.maintReport.ExternalFolders {
		ef := &a.maintReport.ExternalFolders[fi]
		if normalizePathKey(ef.RootDir) == rootKey {
			ef.Mode = normMode
			ef.MaxDepth = normDepth
			ef.ScanError = ""
			break
		}
	}
	a.bumpModal()

	a.runAsync(func() {
		added, ignoredCount, actualMode, actualDepth, err := a.softwareSvc.RescanExternalFolderAdded(rootDir, normMode, normDepth)
		a.update(func() {
			if !a.maintModalOpen.Peek() || a.maintReport == nil || a.maintRescanSeq[rootKey] != seq {
				return
			}
			delete(a.maintRescanningRoots, rootKey)
			for fi := range a.maintReport.ExternalFolders {
				ef := &a.maintReport.ExternalFolders[fi]
				if normalizePathKey(ef.RootDir) != rootKey {
					continue
				}
				// 清理旧候选项勾选状态
				for _, oldCand := range ef.AddedItems {
					oldKey := maintAddedKey(ef.RootDir, oldCand.Key)
					delete(a.maintAddedChecked, oldKey)
					delete(a.maintAddedExeChoice, oldKey)
				}
				ef.Mode = actualMode
				ef.MaxDepth = actualDepth
				if err != nil {
					ef.ScanError = err.Error()
					ef.AddedItems = nil
				} else {
					ef.ScanError = ""
					ef.AddedItems = added
					ef.IgnoredCount = ignoredCount
					for _, cand := range added {
						k := maintAddedKey(ef.RootDir, cand.Key)
						a.maintAddedChecked[k] = false
						a.maintAddedExeChoice[k] = cand.SelectedExe
					}
				}
				break
			}
			totalAdded := 0
			for _, ef := range a.maintReport.ExternalFolders {
				totalAdded += len(ef.AddedItems)
			}
			a.maintReport.TotalAdded = totalAdded
			a.bumpModal()
		})
	})
}

func (a *App) maintenanceSelectionStats() (invalidSel, addedSel, uncheckedAdded int) {
	if a.maintReport == nil {
		return 0, 0, 0
	}
	for _, issue := range a.maintReport.AllInvalidIssues() {
		if a.maintInvalidChecked[issue.Software.ID] {
			invalidSel++
		}
	}
	for _, ef := range a.maintReport.ExternalFolders {
		for _, cand := range ef.AddedItems {
			k := maintAddedKey(ef.RootDir, cand.Key)
			if a.maintAddedChecked[k] {
				addedSel++
			} else {
				uncheckedAdded++
			}
		}
	}
	return invalidSel, addedSel, uncheckedAdded
}

func (a *App) ignoreMaintenanceAddedCandidate(rootDir string, mode software.ExternalScanMode, cand software.ExternalCandidate) {
	if a.maintReport == nil {
		return
	}
	ignorePath := software.ExternalCandidateIgnorePath(cand, mode)
	k := maintAddedKey(rootDir, cand.Key)
	delete(a.maintAddedChecked, k)
	delete(a.maintAddedExeChoice, k)

	rootKey := normalizePathKey(rootDir)
	for fi := range a.maintReport.ExternalFolders {
		ef := &a.maintReport.ExternalFolders[fi]
		if normalizePathKey(ef.RootDir) != rootKey {
			continue
		}
		kept := make([]software.ExternalCandidate, 0, len(ef.AddedItems))
		removed := false
		for _, item := range ef.AddedItems {
			if item.Key == cand.Key {
				removed = true
				continue
			}
			kept = append(kept, item)
		}
		if removed {
			ef.AddedItems = kept
			ef.IgnoredCount++
			if a.maintReport.TotalAdded > 0 {
				a.maintReport.TotalAdded--
			}
		}
		break
	}

	a.runAsync(func() {
		_ = a.settingsSvc.AddExternalFolderIgnoredPaths(rootDir, []string{ignorePath})
	})

	if !a.maintReport.HasFindings() {
		a.maintModalOpen.Set(false)
		a.maintReport = nil
		tr := a.tr()
		a.toast(tr.Success, i18n.Fmt(tr.MaintenanceDoneIgnoredFmt, 1))
	}
	a.bumpModal()
}

func (a *App) clearIgnoredForExternalFolder(rootDir string) {
	a.runAsync(func() {
		_ = a.settingsSvc.ClearExternalFolderIgnoredPaths(rootDir)
		list, err := a.softwareSvc.GetSoftwareList()
		if err != nil {
			return
		}
		var managed []model.Software
		for _, sw := range list {
			if sw.Status == model.StatusManaged {
				managed = append(managed, sw)
			}
		}
		report := a.softwareSvc.InspectSoftwareMaintenance(managed)
		a.update(func() {
			if report != nil && report.HasFindings() {
				a.openMaintenanceModal(report)
			} else {
				a.maintModalOpen.Set(false)
				a.maintReport = nil
				a.bumpModal()
			}
		})
	})
}

func (a *App) confirmApplyMaintenance() {
	report := a.maintReport
	if report == nil {
		return
	}

	plan := software.MaintenancePlan{
		IgnoreByRoot: make(map[string][]string),
	}
	rootNamesByKey := make(map[string]string, len(report.ExternalFolders))

	for _, issue := range report.AllInvalidIssues() {
		swID := issue.Software.ID
		if !a.maintInvalidChecked[swID] {
			continue
		}
		if a.maintInvalidAction[swID] == maintActionRepair && len(issue.SuggestedExes) > 0 {
			exe := strings.TrimSpace(a.maintRepairExeChoice[swID])
			if exe == "" {
				exe = issue.BestExe
			}
			if exe != "" {
				plan.RepairExes = append(plan.RepairExes, software.ExecutableRepairItem{
					SoftwareID: swID,
					NewExePath: exe,
				})
				continue
			}
		}
		plan.RemoveItems = append(plan.RemoveItems, issue.Software)
	}

	ignoreUnchecked := a.maintIgnoreUnchecked.Peek()
	for _, ef := range report.ExternalFolders {
		rootNamesByKey[normalizePathKey(ef.RootDir)] = ef.RootName
		for _, cand := range ef.AddedItems {
			k := maintAddedKey(ef.RootDir, cand.Key)
			if a.maintAddedChecked[k] {
				exe := strings.TrimSpace(a.maintAddedExeChoice[k])
				if exe == "" {
					exe = cand.SelectedExe
				}
				plan.ImportItems = append(plan.ImportItems, software.ExternalImportItem{
					Name:           cand.Name,
					InstallPath:    cand.InstallPath,
					ExecutablePath: exe,
					ExternalRoot:   ef.RootDir,
				})
			} else if ignoreUnchecked {
				igPath := software.ExternalCandidateIgnorePath(cand, ef.Mode)
				plan.IgnoreByRoot[ef.RootDir] = append(plan.IgnoreByRoot[ef.RootDir], igPath)
			}
		}
	}

	if len(plan.RemoveItems) == 0 && len(plan.RepairExes) == 0 && len(plan.ImportItems) == 0 && len(plan.IgnoreByRoot) == 0 {
		return
	}

	a.maintModalOpen.Set(false)
	a.maintReport = nil
	a.busyMsg = a.tr().MaintenanceApplying
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		res, err := a.softwareSvc.ApplyMaintenance(plan)
		a.update(func() {
			a.busyOpen.Set(false)
			tr := a.tr()
			if err != nil {
				a.showInfo(tr.Error, err.Error())
				return
			}

			if len(res.Added) > 0 {
				idsByRoot := make(map[string][]string)
				rawRootByKey := make(map[string]string)
				var rootOrder []string
				for _, sw := range res.Added {
					rKey := normalizePathKey(sw.ExternalRoot)
					if _, exists := idsByRoot[rKey]; !exists {
						rootOrder = append(rootOrder, rKey)
						rawRootByKey[rKey] = sw.ExternalRoot
					}
					idsByRoot[rKey] = append(idsByRoot[rKey], sw.ID)
				}
				cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					next := cur
					for _, rKey := range rootOrder {
						groupName := rootNamesByKey[rKey]
						if groupName == "" {
							groupName = filepath.Base(filepath.Clean(rawRootByKey[rKey]))
						}
						next = launcher.PlaceSoftwareBatch(next, idsByRoot[rKey], launcher.PlacementNewGroup, groupName, cols)
					}
					return next
				})
			}

			a.clearSoftwareCaches()
			a.reloadHome()

			var parts []string
			if res.Removed > 0 {
				parts = append(parts, i18n.Fmt(tr.MaintenanceDoneRemovedFmt, res.Removed))
			}
			if res.Repaired > 0 {
				parts = append(parts, i18n.Fmt(tr.MaintenanceDoneRepairedFmt, res.Repaired))
			}
			if len(res.Added) > 0 {
				parts = append(parts, i18n.Fmt(tr.MaintenanceDoneAddedFmt, len(res.Added)))
			}
			if res.Ignored > 0 {
				parts = append(parts, i18n.Fmt(tr.MaintenanceDoneIgnoredFmt, res.Ignored))
			}
			summaryText := strings.Join(parts, "，")
			if a.lang.Peek() == i18n.LangEnUS {
				summaryText = strings.Join(parts, ", ")
			}
			if len(res.Errors) > 0 {
				a.toast(tr.Warning, i18n.Fmt(tr.MaintenanceDonePartialFmt, summaryText, len(res.Errors)))
			} else if summaryText != "" {
				a.toast(tr.Success, tr.MaintenanceDonePrefix+summaryText)
			}
		})
	})
}

func maintenanceIssueLabel(kind software.MaintenanceIssueKind, tr i18n.Strings) string {
	switch kind {
	case software.IssueExternalRootMissing:
		return tr.MaintenanceIssueExtRootMissing
	case software.IssueExternalDirMissing:
		return tr.MaintenanceIssueExtDirMissing
	case software.IssueExternalExeMissing:
		return tr.MaintenanceIssueExtExeMissing
	case software.IssueManagedDirMissing:
		return tr.MaintenanceIssueManagedDirMissing
	case software.IssueManagedExeMissing:
		return tr.MaintenanceIssueManagedExeMissing
	default:
		return tr.HomeExternalPathMissing
	}
}

func (a *App) maintenanceModalView() {
	c := ui.Current()
	sizeR := c.Size()

	ui.Dialog(a.maintModalOpen, func(panel ui.Element) {
		panel.Key("modal-maintenance").Style(style.MaxWidth(900))
		p := palette()
		tr := a.tr()

		listMaxHeightAttr := style.Dynamic(func() style.Attr {
			winH := sizeR.Get().Height
			if winH <= 0 {
				winH = 720
			}
			return style.MaxHeight(min(max(winH-290, 200), 460))
		})

		ui.Column().Style(
			style.Gap(12),
			style.Dynamic(func() style.Attr {
				winW := sizeR.Get().Width
				if winW <= 0 {
					winW = 1020
				}
				maxModalW := max(float32(360), winW-64)
				modalW := min(max(winW*0.76, 620), 840)
				if modalW > maxModalW {
					modalW = maxModalW
				}
				return style.Width(modalW)
			}),
		).Children(func() {
			ui.Dynamic(func() {
				_ = a.modalRev.Get()
				report := a.maintReport
				if report == nil {
					return
				}

				// 1. 顶部标题与概览
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					iconBg := p.warningTint
					iconFg := style.Palette.Warning
					headerIcon := iconAlertTriangle
					if report.TotalInvalid == 0 {
						iconBg = p.accentTint
						iconFg = style.Palette.Accent
						headerIcon = iconFolder
					}
					ui.Box().Style(
						style.Width(36), style.Height(36), style.Radius(9),
						style.Background(iconBg),
						style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
					).Children(func() {
						ui.Icon(headerIcon).Style(style.FontSize(18), style.TextColor(iconFg))
					})

					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							ui.Text(tr.MaintenanceModalTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
							if report.TotalInvalid > 0 {
								pillBadge(i18n.Fmt(tr.MaintenanceBadgeInvalidFmt, report.TotalInvalid), p.warningTint, style.Palette.Warning)
							}
							if report.TotalAdded > 0 {
								pillBadge(i18n.Fmt(tr.MaintenanceBadgeAddedFmt, report.TotalAdded), p.accentTint, style.Palette.Accent)
							}
						})
						var summary string
						switch {
						case report.TotalInvalid > 0 && report.TotalAdded > 0:
							summary = i18n.Fmt(tr.MaintenanceSummaryInvalidAndAddedFmt, report.TotalInvalid, report.TotalAdded)
						case report.TotalInvalid > 0:
							summary = i18n.Fmt(tr.MaintenanceSummaryInvalidOnlyFmt, report.TotalInvalid)
						default:
							summary = i18n.Fmt(tr.MaintenanceSummaryAddedOnlyFmt, report.TotalAdded)
						}
						ui.Text(summary).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				})

				// 2. 可滚动主体内容
				ui.ScrollView().Key("maint-scroll").TrackScroll(a.maintScroll).
					Style(listMaxHeightAttr, style.Width(style.Fill)).Children(func() {
					ui.Column().Style(style.Gap(14), style.Padding(0, 6, 0, 0), style.Width(style.Fill)).Children(func() {
						// Section A: 失效软件与快捷方式
						if report.TotalInvalid > 0 {
							a.renderMaintenanceInvalidSection(report, p, tr)
						}
						// Section B: 外部文件夹新增软件
						if report.TotalAdded > 0 || len(a.maintTouchedRoots) > 0 {
							a.renderMaintenanceAddedSection(report, p, tr)
						}
					})
				})

				// 3. 底部提示与操作按钮
				invalidSel, addedSel, uncheckedAdded := a.maintenanceSelectionStats()
				actionCount := invalidSel + addedSel
				ignoreChecked := a.maintIgnoreUnchecked.Get()

				if report.TotalAdded > 0 {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Checkbox(a.maintIgnoreUnchecked, tr.MaintenanceIgnoreUncheckedCb).
							Key("maint-ignore-unchecked").
							Disabled(uncheckedAdded == 0).
							OnChange(func() {
								a.bumpModal()
							})
					})
				}

				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.End)).Children(func() {
					ui.Button(tr.MaintenanceLaterBtn).Key("maint-later").OnClick(func() {
						a.maintModalOpen.Set(false)
						a.maintReport = nil
					})

					btnLabel := i18n.Fmt(tr.MaintenanceApplyBtnFmt, actionCount)
					canApply := actionCount > 0
					if actionCount == 0 && ignoreChecked && uncheckedAdded > 0 {
						btnLabel = tr.MaintenanceIgnoreOnlyBtn
						canApply = true
					}
					ui.PrimaryButton(btnLabel).Key("maint-apply").
						Disabled(!canApply).
						OnClick(func() {
							a.confirmApplyMaintenance()
						})
				})
			})
		})
	})
}

func (a *App) renderMaintenanceInvalidSection(report *software.MaintenanceReport, p appPalette, tr i18n.Strings) {
	issues := report.AllInvalidIssues()
	hasRootMissing := false
	for _, iss := range issues {
		if iss.Kind == software.IssueExternalRootMissing {
			hasRootMissing = true
			break
		}
	}

	ui.Column().Style(
		style.Width(style.Fill), style.Padding(10), style.Radius(10),
		style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder),
		style.Gap(8),
	).Children(func() {
		// 分区标题与全选操作
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(iconAlertTriangle).Style(style.FontSize(14), style.TextColor(style.Palette.Warning))
			ui.Text(i18n.Fmt(tr.MaintenanceSectionInvalidFmt, len(issues))).
				Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Spacer()
			ui.Button(tr.ExtFolderSelectAll).Key("maint-inv-sel-all").Style(style.Height(24), style.Padding(0, 8), style.FontSize(11)).OnClick(func() {
				for _, iss := range issues {
					a.maintInvalidChecked[iss.Software.ID] = true
				}
				a.bumpModal()
			})
			ui.Button(tr.ExtFolderDeselectAll).Key("maint-inv-sel-none").Style(style.Height(24), style.Padding(0, 8), style.FontSize(11)).OnClick(func() {
				for _, iss := range issues {
					a.maintInvalidChecked[iss.Software.ID] = false
				}
				a.bumpModal()
			})
		})

		if hasRootMissing {
			ui.Row().Style(
				style.Padding(8, 10), style.Radius(8),
				style.Background(p.warningTint),
				style.BorderWidth(1), style.BorderColor(style.Palette.Warning.Alpha(0.35)),
				style.Gap(8), style.Align(style.Center),
			).Children(func() {
				ui.Icon(iconAlertTriangle).Style(style.FontSize(14), style.TextColor(style.Palette.Warning), style.NoShrink(true))
				ui.Text(tr.MaintenanceRootMissingBanner).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1))
			})
		}

		for _, issue := range issues {
			a.renderMaintenanceInvalidRow(issue, p, tr)
		}

		// 安全清理说明
		ui.Row().Style(
			style.Padding(7, 10), style.Radius(8),
			style.Background(p.accentTint),
			style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.28)),
			style.Gap(8), style.Align(style.Center),
		).Children(func() {
			ui.Icon(iconInfo).Style(style.FontSize(13), style.TextColor(style.Palette.Accent), style.NoShrink(true))
			ui.Text(tr.MaintenanceSafeRemoveNote).Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.Grow(1))
		})
	})
}

func (a *App) renderMaintenanceInvalidRow(issue software.InvalidSoftwareIssue, p appPalette, tr i18n.Strings) {
	sw := issue.Software
	swID := sw.ID
	checked := a.maintInvalidChecked[swID]
	action := a.maintInvalidAction[swID]
	if action == "" {
		action = maintActionRemove
	}
	canRepair := (issue.Kind == software.IssueManagedExeMissing || issue.Kind == software.IssueExternalExeMissing) && len(issue.SuggestedExes) > 0

	pathDesc := sw.ExecutablePath
	if pathDesc == "" || issue.Kind == software.IssueManagedDirMissing || issue.Kind == software.IssueExternalDirMissing || issue.Kind == software.IssueExternalRootMissing {
		if sw.InstallPath != "" {
			pathDesc = sw.InstallPath
		}
	}

	ui.Row().Key("maint-inv-"+swID).Style(
		style.Padding(8, 10), style.Radius(8),
		style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
		style.Gap(10), style.Align(style.Center), style.Width(style.Fill),
	).Children(func() {
		cbSig := ui.NewSignal(checked)
		ui.Checkbox(cbSig, "").Key("maint-inv-cb-" + swID).OnChange(func() {
			a.maintInvalidChecked[swID] = cbSig.Peek()
			a.bumpModal()
		})

		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				ui.Text(a.displayNameFor(sw)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true))
				pillBadge(maintenanceIssueLabel(issue.Kind, tr), p.warningTint, style.Palette.Warning)
				if sw.IsExternal {
					extLabel := tr.HomeExternalBadge
					if root := strings.TrimSpace(sw.ExternalRoot); root != "" {
						if base := filepath.Base(filepath.Clean(root)); base != "" && base != "." {
							extLabel = fmt.Sprintf("%s · %s", tr.HomeExternalBadge, base)
						}
					}
					pillBadge(extLabel, p.accentTint, style.Palette.Accent)
				}
				if len(sw.PathEntries) > 0 && action == maintActionRemove {
					pillBadge(tr.MaintenancePathCleanupTag, p.subtleBg, style.Palette.TextMuted)
				}
			})
			if pathDesc != "" {
				ui.Text(pathDesc).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
					TruncateMiddle().Tooltip(winutil.NormalizePathEntry(pathDesc))
			}
		})

		// 右侧动作区
		if canRepair {
			removeLabel := tr.MaintenanceActionRemoveRecord
			if sw.IsExternal {
				removeLabel = tr.MaintenanceActionRemoveLink
			}
			repairLabel := tr.MaintenanceActionRepairExe
			actLabels := []string{repairLabel, removeLabel}
			curActLabel := removeLabel
			if action == maintActionRepair {
				curActLabel = repairLabel
			}
			actSig := ui.NewSignal(curActLabel)
			ui.Select(actSig, actLabels).Key("maint-inv-act-" + swID).Style(style.Width(120)).OnChange(func() {
				if actSig.Peek() == repairLabel {
					a.maintInvalidAction[swID] = maintActionRepair
				} else {
					a.maintInvalidAction[swID] = maintActionRemove
				}
				a.bumpModal()
			})

			if action == maintActionRepair {
				curExe := a.maintRepairExeChoice[swID]
				if curExe == "" {
					curExe = issue.BestExe
				}
				if len(issue.SuggestedExes) > 1 {
					labels, labelToPath, selectedLabel := buildHelpExecChoices(issue.SuggestedExes, sw.InstallPath, curExe)
					exeSig := ui.NewSignal(selectedLabel)
					ui.Select(exeSig, labels).Key("maint-inv-exe-" + swID).Style(style.Width(170)).OnChange(func() {
						if nextExe, ok := labelToPath[exeSig.Peek()]; ok {
							a.maintRepairExeChoice[swID] = nextExe
							a.bumpModal()
						}
					})
				} else if curExe != "" {
					ui.Text("→ "+filepath.Base(curExe)).
						Style(style.FontSize(11), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.NoShrink(true)).
						Tooltip(winutil.NormalizePathEntry(curExe))
				}
			}
		} else {
			if issue.CanRehost {
				swCopy := sw
				ui.Button(tr.MaintenanceActionRehost).Key("maint-rehost-"+swID).
					Style(style.Height(26), style.Padding(0, 8), style.FontSize(11), style.NoShrink(true)).
					OnClick(func() {
						a.maintModalOpen.Set(false)
						a.maintReport = nil
						a.startRehostSoftware(swCopy)
					})
			}
			tag := tr.MaintenanceActionRemoveRecord
			if sw.IsExternal {
				tag = tr.MaintenanceActionRemoveLink
			}
			ui.Text(tag).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
		}
	})
}

func (a *App) renderMaintenanceAddedSection(report *software.MaintenanceReport, p appPalette, tr i18n.Strings) {
	ui.Column().Style(
		style.Width(style.Fill), style.Padding(10), style.Radius(10),
		style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder),
		style.Gap(10),
	).Children(func() {
		// 分区标题与全选操作
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(iconFolder).Style(style.FontSize(14), style.TextColor(style.Palette.Accent))
			ui.Text(i18n.Fmt(tr.MaintenanceSectionAddedFmt, report.TotalAdded)).
				Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Spacer()
			ui.Button(tr.ExtFolderSelectAll).Key("maint-add-sel-all").Disabled(report.TotalAdded == 0).Style(style.Height(24), style.Padding(0, 8), style.FontSize(11)).OnClick(func() {
				for _, ef := range report.ExternalFolders {
					for _, cand := range ef.AddedItems {
						a.maintAddedChecked[maintAddedKey(ef.RootDir, cand.Key)] = true
					}
				}
				a.bumpModal()
			})
			ui.Button(tr.ExtFolderDeselectAll).Key("maint-add-sel-none").Disabled(report.TotalAdded == 0).Style(style.Height(24), style.Padding(0, 8), style.FontSize(11)).OnClick(func() {
				for _, ef := range report.ExternalFolders {
					for _, cand := range ef.AddedItems {
						a.maintAddedChecked[maintAddedKey(ef.RootDir, cand.Key)] = false
					}
				}
				a.bumpModal()
			})
		})

		for _, ef := range report.ExternalFolders {
			rootKey := normalizePathKey(ef.RootDir)
			isTouched := a.maintTouchedRoots[rootKey]
			isRescanning := a.maintRescanningRoots[rootKey]
			if len(ef.AddedItems) == 0 && !isTouched && !isRescanning {
				continue
			}
			efCopy := ef

			ui.Column().Key("maint-ef-"+rootKey).Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
				// 外部文件夹子标题栏（第 1 行：目录名、路径与高级操作）
				ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
					ui.Text(efCopy.RootName).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true), style.NoShrink(true))
					ui.Text(efCopy.RootDir).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).
						TruncateMiddle().Tooltip(efCopy.RootDir)

					if efCopy.IgnoredCount > 0 {
						ui.Button(i18n.Fmt(tr.MaintenanceFolderClearIgnoredFmt, efCopy.IgnoredCount)).
							Key("maint-ef-unignore-"+rootKey).
							Style(style.Height(24), style.Padding(0, 8), style.FontSize(11), style.NoShrink(true)).
							OnClick(func() {
								a.clearIgnoredForExternalFolder(efCopy.RootDir)
							})
					}
					ui.Button(tr.MaintenanceFolderRescanBtn).
						Key("maint-ef-rescan-"+rootKey).
						Style(style.Height(24), style.Padding(0, 8), style.FontSize(11), style.NoShrink(true)).
						OnClick(func() {
							a.maintModalOpen.Set(false)
							a.maintReport = nil
							a.openExternalFolderScanModalWithOptions(efCopy.RootDir, efCopy.Mode, efCopy.MaxDepth)
						})
				})

				// 第 2 行：按目录聚合 / 按文件平铺分段滑块 + 扫描深度选择器（切换即保存并重扫）
				ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
					ui.Row().Key("maint-ef-seg-"+rootKey).Style(
						style.Padding(2), style.Radius(7),
						style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
						style.Gap(2), style.Align(style.Center),
					).Children(func() {
						segBtn := func(key, label string, active bool, onClick func()) {
							stateAttr := style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
							if active {
								stateAttr = style.Of(
									style.Background(p.accentTint),
									style.BorderWidth(1),
									style.BorderColor(style.Palette.Accent.Alpha(0.36)),
								)
							}
							b := ui.ButtonBase().Key(key).Group().
								Disabled(isRescanning).
								Style(style.Height(22), style.Padding(0, 9), style.Radius(5), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), stateAttr).
								Label(label).
								OnClick(onClick)
							b.Children(func() {
								if active {
									ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold), style.SingleLine(true))
								} else {
									ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)), style.SingleLine(true))
								}
							})
						}
						segBtn("maint-ef-mode-dir-"+rootKey, tr.ExtFolderModeByDir, efCopy.Mode == software.ExternalScanModeByDir, func() {
							if efCopy.Mode != software.ExternalScanModeByDir {
								a.changeMaintenanceFolderScan(efCopy.RootDir, software.ExternalScanModeByDir, efCopy.MaxDepth)
							}
						})
						segBtn("maint-ef-mode-exe-"+rootKey, tr.ExtFolderModeByExe, efCopy.Mode == software.ExternalScanModeByExe, func() {
							if efCopy.Mode != software.ExternalScanModeByExe {
								a.changeMaintenanceFolderScan(efCopy.RootDir, software.ExternalScanModeByExe, efCopy.MaxDepth)
							}
						})
					})

					depthValues := []int{1, 2, 3, 5, 8}
					depthLabels := make([]string, len(depthValues))
					depthByLabel := make(map[string]int, len(depthValues))
					curDepthLabel := i18n.Fmt(tr.ExtFolderDepthFmt, efCopy.MaxDepth)
					hasCurDepth := false
					for i, d := range depthValues {
						lbl := i18n.Fmt(tr.ExtFolderDepthFmt, d)
						depthLabels[i] = lbl
						depthByLabel[lbl] = d
						if d == efCopy.MaxDepth {
							hasCurDepth = true
						}
					}
					if !hasCurDepth {
						depthLabels = append(depthLabels, curDepthLabel)
						depthByLabel[curDepthLabel] = efCopy.MaxDepth
					}
					depthSig := ui.NewSignal(curDepthLabel)
					ui.Select(depthSig, depthLabels).Key("maint-ef-depth-" + rootKey).
						Style(style.Width(108)).Disabled(isRescanning).OnChange(func() {
						if nextDepth, ok := depthByLabel[depthSig.Peek()]; ok && nextDepth != efCopy.MaxDepth {
							a.changeMaintenanceFolderScan(efCopy.RootDir, efCopy.Mode, nextDepth)
						}
					})

					if isRescanning {
						ui.Spinner().Style(style.Width(14), style.Height(14))
						ui.Text(tr.MaintenanceFolderRescanning).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					}
				})

				switch {
				case isRescanning:
					// 正在重新扫描时保持紧凑占位
				case efCopy.ScanError != "":
					ui.Text(efCopy.ScanError).Style(style.FontSize(11), style.TextColor(style.Palette.Danger))
				case len(efCopy.AddedItems) == 0:
					ui.Row().Style(
						style.Padding(8, 10), style.Radius(8),
						style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
						style.Align(style.Center), style.Gap(6), style.Width(style.Fill),
					).Children(func() {
						ui.Icon(iconCheck).Style(style.FontSize(13), style.TextColor(style.Palette.Accent))
						ui.Text(tr.MaintenanceFolderNoAdded).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				default:
					for _, cand := range efCopy.AddedItems {
						a.renderMaintenanceAddedRow(efCopy, cand, p, tr)
					}
				}
			})
		}
	})
}

func (a *App) renderMaintenanceAddedRow(ef software.ExternalFolderChange, cand software.ExternalCandidate, p appPalette, tr i18n.Strings) {
	k := maintAddedKey(ef.RootDir, cand.Key)
	checked := a.maintAddedChecked[k]
	subPath := cand.RelativeDir
	if subPath == "." || subPath == "" {
		subPath = tr.ExtFolderRootDirLabel
	}

	ui.Row().Key("maint-add-"+k).Style(
		style.Padding(8, 10), style.Radius(8),
		style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
		style.Gap(10), style.Align(style.Center), style.Width(style.Fill),
	).Children(func() {
		cbSig := ui.NewSignal(checked)
		ui.Checkbox(cbSig, "").Key("maint-add-cb-" + k).OnChange(func() {
			a.maintAddedChecked[k] = cbSig.Peek()
			a.bumpModal()
		})

		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(cand.Name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0))
			ui.Text(subPath).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
		})

		curExe := a.maintAddedExeChoice[k]
		if curExe == "" {
			curExe = cand.SelectedExe
		}
		if ef.Mode == software.ExternalScanModeByDir && len(cand.Executables) > 1 {
			labels, labelToPath, selectedLabel := buildHelpExecChoices(cand.Executables, cand.InstallPath, curExe)
			selSig := ui.NewSignal(selectedLabel)
			ui.Select(selSig, labels).Key("maint-add-exe-" + k).Style(style.Width(190)).OnChange(func() {
				if nextExe, ok := labelToPath[selSig.Peek()]; ok {
					a.maintAddedExeChoice[k] = nextExe
					a.bumpModal()
				}
			})
		} else if curExe != "" {
			relExe := curExe
			if rel, err := filepath.Rel(cand.InstallPath, curExe); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
				relExe = rel
			} else {
				relExe = filepath.Base(curExe)
			}
			if len([]rune(relExe)) > 30 {
				relExe = filepath.Base(curExe)
			}
			ui.Text(relExe).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true)).
				Tooltip(winutil.NormalizePathEntry(curExe))
		}

		candCopy := cand
		ui.Button(tr.MaintenanceActionIgnore).Key("maint-add-ig-"+k).
			Style(style.Height(24), style.Padding(0, 8), style.FontSize(11), style.NoShrink(true)).
			Tooltip(tr.MaintenanceActionIgnoreTip).
			OnClick(func() {
				a.ignoreMaintenanceAddedCandidate(ef.RootDir, ef.Mode, candCopy)
			})
	})
}
