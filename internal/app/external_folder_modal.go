package app

import (
	"errors"
	"path/filepath"
	"strings"

	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/model"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) startAddExternalFolderPicker() {
	tr := a.tr()
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
		return
	}
	win := a.win
	title := tr.ExtFolderPickTitle
	defaultPath := a.extFolderRoot

	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: defaultPath,
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() {
			a.openExternalFolderScanModal(paths[0])
		})
	}()
}

func (a *App) openExternalFolderScanModal(rootDir string) {
	tr := a.tr()
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
		return
	}
	clean := filepath.Clean(strings.TrimSpace(rootDir))
	if clean == "" || clean == "." {
		return
	}

	a.extFolderRoot = clean
	a.extFolderMode = software.ExternalScanModeByDir
	a.extFolderDepth = software.DefaultExternalScanMaxDepth
	a.extFolderSearch = ""
	a.extFolderError = ""
	a.extFolderResult = nil
	a.extFolderChecked = make(map[string]bool)
	a.extFolderExeChoice = make(map[string]string)
	a.extFolderPlacement = launcher.PlacementNewGroup
	a.extFolderGroupName = filepath.Base(clean)
	a.extFolderScroll = ui.ScrollState{}
	a.extFolderModalOpen = true
	a.rescanExternalFolder()
}

func (a *App) rescanExternalFolder() {
	a.extFolderScanSeq++
	seq := a.extFolderScanSeq
	root := a.extFolderRoot
	mode := software.NormalizeExternalScanMode(a.extFolderMode)
	depth := software.NormalizeExternalScanDepth(a.extFolderDepth)
	a.extFolderMode = mode
	a.extFolderDepth = depth
	a.extFolderLoading = true
	a.extFolderError = ""

	a.runAsync(func() {
		res, err := a.softwareSvc.ScanExternalFolder(root, mode, depth)
		a.update(func() {
			if a.extFolderScanSeq != seq || !a.extFolderModalOpen {
				return
			}
			a.extFolderLoading = false
			if err != nil {
				a.extFolderError = err.Error()
				a.extFolderResult = nil
				return
			}
			a.extFolderResult = res
			checked := make(map[string]bool, len(res.Candidates))
			choices := make(map[string]string, len(res.Candidates))
			for _, cand := range res.Candidates {
				checked[cand.Key] = !cand.AlreadyAdded
				choices[cand.Key] = cand.SelectedExe
			}
			a.extFolderChecked = checked
			a.extFolderExeChoice = choices
			if strings.TrimSpace(a.extFolderGroupName) == "" {
				a.extFolderGroupName = res.RootName
			}
		})
	})
}

func (a *App) filteredExternalCandidates() []software.ExternalCandidate {
	if a.extFolderResult == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(a.extFolderSearch))
	if q == "" {
		return a.extFolderResult.Candidates
	}
	out := make([]software.ExternalCandidate, 0, len(a.extFolderResult.Candidates))
	for _, cand := range a.extFolderResult.Candidates {
		exe := a.extFolderExeChoice[cand.Key]
		if exe == "" {
			exe = cand.SelectedExe
		}
		if strings.Contains(strings.ToLower(cand.Name), q) ||
			strings.Contains(strings.ToLower(cand.RelativeDir), q) ||
			strings.Contains(strings.ToLower(filepath.Base(exe)), q) {
			out = append(out, cand)
		}
	}
	return out
}

func (a *App) confirmImportExternalFolder() {
	if a.extFolderResult == nil || a.extFolderLoading {
		return
	}
	var items []software.ExternalImportItem
	for _, cand := range a.extFolderResult.Candidates {
		if cand.AlreadyAdded || !a.extFolderChecked[cand.Key] {
			continue
		}
		exe := strings.TrimSpace(a.extFolderExeChoice[cand.Key])
		if exe == "" {
			exe = cand.SelectedExe
		}
		items = append(items, software.ExternalImportItem{
			Name:           cand.Name,
			InstallPath:    cand.InstallPath,
			ExecutablePath: exe,
			ExternalRoot:   a.extFolderResult.RootDir,
		})
	}
	if len(items) == 0 {
		return
	}

	placement := a.extFolderPlacement
	groupName := strings.TrimSpace(a.extFolderGroupName)
	if groupName == "" {
		groupName = a.extFolderResult.RootName
	}

	a.extFolderModalOpen = false
	a.busyOpen = true
	a.busyMsg = a.tr().HomeProcessingFiles

	a.runAsync(func() {
		summary, err := a.softwareSvc.ImportExternalShortcuts(items)
		if err != nil {
			a.update(func() {
				a.busyOpen = false
				a.showInfo(a.tr().Error, err.Error())
			})
			return
		}
		list, listErr := a.softwareSvc.GetSoftwareList()
		a.update(func() {
			a.busyOpen = false
			if listErr == nil {
				var managed, unmanaged []model.Software
				for _, s := range list {
					switch s.Status {
					case model.StatusManaged:
						managed = append(managed, s)
					case model.StatusUnknownInstall:
						unmanaged = append(unmanaged, s)
					}
				}
				a.managed = managed
				a.unmanaged = unmanaged
				a.homeNotConfigured = false
				a.homeLoading = false
			} else if !errors.Is(listErr, software.ErrInstallPathNotConfigured) {
				a.logAndToastError(a.tr().Error, listErr)
			}

			if len(summary.Added) > 0 {
				addedIDs := make([]string, len(summary.Added))
				for i, sw := range summary.Added {
					addedIDs[i] = sw.ID
				}
				cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.PlaceSoftwareBatch(cur, addedIDs, placement, groupName, cols)
				})
			}

			a.clearSoftwareCaches()
			a.invalidateBothWindows()

			tr := a.tr()
			if summary.Skipped > 0 {
				a.toast(tr.Success, i18n.Fmt(tr.ExtFolderImportSkippedFmt, len(summary.Added), summary.Skipped))
			} else {
				a.toast(tr.Success, i18n.Fmt(tr.ExtFolderImportSuccessFmt, len(summary.Added)))
			}
		})
	})
}

func (a *App) externalFolderModalView(c *ui.Context) {
	if !a.extFolderModalOpen {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	winW, winH := c.Size()
	if winW <= 0 {
		winW = 1020
	}
	if winH <= 0 {
		winH = 720
	}
	maxModalW := max(float32(360), winW-64)
	modalW := min(max(winW*0.78, 600), 860)
	if modalW > maxModalW {
		modalW = maxModalW
	}
	listMaxH := min(max(winH-360, 180), 400)

	// 统计当前已选、可导入与已添加数量
	totalAvail, selectedCount, alreadyCount := 0, 0, 0
	if a.extFolderResult != nil {
		for _, cand := range a.extFolderResult.Candidates {
			if cand.AlreadyAdded {
				alreadyCount++
				continue
			}
			totalAvail++
			if a.extFolderChecked[cand.Key] {
				selectedCount++
			}
		}
	}
	filtered := a.filteredExternalCandidates()

	ui.Modal(c.Key("modal-ext-folder"), &a.extFolderModalOpen, func() {
		ui.Column(c).Width(modalW).Gap(12).Children(func() {
			// 顶部标题与源目录路径
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(34, 34).Radius(8).Background(p.accentTint).Center().Shrink(0).Children(func() {
					ui.Icon(c, iconExternalLink).FontSize(18).TextColor(t.Accent)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.ExtFolderModalTitle).FontSize(16).Bold().SingleLine()
					ui.Text(c, a.extFolderRoot).FontSize(11).TextColor(t.TextMuted).
						SingleLine().TruncateMiddle().Selectable()
				})
				if ui.Button(c.Key("ext-change-dir"), tr.ExtFolderChangeDir).
					Disabled(a.extFolderLoading).Shrink(0).Clicked() {
					a.startAddExternalFolderPicker()
				}
			})

			// 扫描模式、扫描深度、搜索与批量勾选工具栏
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				// 模式切换分段控件
				ui.Row(c.Key("ext-mode-seg")).Padding(3).Radius(8).
					Background(p.subtleBg).Border(1, p.cardBorder).Gap(2).AlignItems(ui.Center).Children(func() {
					segBtn := func(key, label string, active bool) bool {
						b := ui.ButtonBase(c.Key(key)).Height(24).Padding(0, 10).Radius(6).Center().
							Cursor(ui.CursorPointer).Label(label)
						fg := t.TextMuted
						if active {
							b.Background(p.card).Shadow(0, 1, 2, 0, p.shadow)
							fg = t.Accent
						} else if b.Hovered() {
							b.Background(t.Text.Alpha(0.06))
							fg = t.Text
						}
						b.Children(func() {
							txt := ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
							if active {
								txt.Bold()
							}
						})
						return b.Clicked()
					}
					if segBtn("ext-mode-dir", tr.ExtFolderModeByDir, a.extFolderMode == software.ExternalScanModeByDir) &&
						a.extFolderMode != software.ExternalScanModeByDir {
						a.extFolderMode = software.ExternalScanModeByDir
						a.rescanExternalFolder()
					}
					if segBtn("ext-mode-exe", tr.ExtFolderModeByExe, a.extFolderMode == software.ExternalScanModeByExe) &&
						a.extFolderMode != software.ExternalScanModeByExe {
						a.extFolderMode = software.ExternalScanModeByExe
						a.rescanExternalFolder()
					}
				})

				// 深度选择器
				depthValues := []int{2, 3, 5, 8}
				depthLabels := make([]string, len(depthValues))
				depthByLabel := make(map[string]int, len(depthValues))
				selectedDepthLabel := i18n.Fmt(tr.ExtFolderDepthFmt, a.extFolderDepth)
				hasCurDepth := false
				for i, d := range depthValues {
					lbl := i18n.Fmt(tr.ExtFolderDepthFmt, d)
					depthLabels[i] = lbl
					depthByLabel[lbl] = d
					if d == a.extFolderDepth {
						hasCurDepth = true
					}
				}
				if !hasCurDepth {
					depthLabels = append(depthLabels, selectedDepthLabel)
					depthByLabel[selectedDepthLabel] = a.extFolderDepth
				}
				if ui.Select(c.Key("ext-depth-sel"), &selectedDepthLabel, depthLabels).Width(116).Changed() {
					if nextDepth, ok := depthByLabel[selectedDepthLabel]; ok && nextDepth != a.extFolderDepth {
						a.extFolderDepth = nextDepth
						a.rescanExternalFolder()
					}
				}

				ui.SearchField(c.Key("ext-search"), &a.extFolderSearch).
					Placeholder(tr.ExtFolderSearchPlaceholder).Width(200).Grow(1)

				if ui.Button(c.Key("ext-sel-all"), tr.ExtFolderSelectAll).
					Disabled(a.extFolderLoading || len(filtered) == 0).Clicked() {
					for _, cand := range filtered {
						if !cand.AlreadyAdded {
							a.extFolderChecked[cand.Key] = true
						}
					}
				}
				if ui.Button(c.Key("ext-sel-none"), tr.ExtFolderDeselectAll).
					Disabled(a.extFolderLoading || len(filtered) == 0).Clicked() {
					for _, cand := range filtered {
						if !cand.AlreadyAdded {
							a.extFolderChecked[cand.Key] = false
						}
					}
				}
			})

			// 候选项列表区
			ui.Column(c).FillWidth().Padding(8).Radius(10).Background(p.subtleBg).
				Border(1, p.cardBorder).Children(func() {
				switch {
				case a.extFolderLoading:
					ui.Column(c).Height(listMaxH).FillWidth().Center().Gap(10).Children(func() {
						ui.Spinner(c).Size(24, 24)
						ui.Text(c, tr.ExtFolderScanning).FontSize(13).TextColor(t.TextMuted)
					})
				case a.extFolderError != "":
					ui.Column(c).Height(listMaxH).FillWidth().Center().Padding(16).Gap(8).Children(func() {
						ui.Icon(c, iconAlertTriangle).FontSize(26).TextColor(t.Danger)
						ui.Text(c, a.extFolderError).FontSize(13).TextColor(t.Danger).TextAlign(ui.Center)
					})
				case len(filtered) == 0:
					ui.Column(c).Height(listMaxH).FillWidth().Center().Padding(16).Gap(6).Children(func() {
						ui.Icon(c, iconFolder).FontSize(26).TextColor(t.TextMuted)
						ui.Text(c, tr.ExtFolderEmptyTitle).FontSize(14).Bold().TextAlign(ui.Center)
						ui.Text(c, tr.ExtFolderEmptyHint).FontSize(12).TextColor(t.TextMuted).TextAlign(ui.Center)
					})
				default:
					ui.Scroll(c.Key("ext-list-scroll")).TrackScroll(&a.extFolderScroll).
						MaxHeight(listMaxH).FillWidth().Children(func() {
						ui.Column(c).Gap(6).Padding(0, 6, 0, 0).Children(func() {
							for _, cand := range filtered {
								a.renderExternalCandidateRow(c, cand, t, p, tr)
							}
						})
					})
				}
			})

			// 启动器放置方式与统计栏
			ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, tr.ExtFolderPlacementLabel).FontSize(12).Bold().Shrink(0)

				placeModes := []launcher.BatchPlacementMode{
					launcher.PlacementNewGroup,
					launcher.PlacementDefaultGroup,
					launcher.PlacementHidden,
				}
				placeLabels := []string{
					tr.ExtFolderPlacementNewGroup,
					tr.ExtFolderPlacementDefault,
					tr.ExtFolderPlacementHidden,
				}
				placeByLabel := map[string]launcher.BatchPlacementMode{
					tr.ExtFolderPlacementNewGroup: launcher.PlacementNewGroup,
					tr.ExtFolderPlacementDefault:  launcher.PlacementDefaultGroup,
					tr.ExtFolderPlacementHidden:   launcher.PlacementHidden,
				}
				curPlaceLabel := tr.ExtFolderPlacementNewGroup
				for i, pm := range placeModes {
					if pm == a.extFolderPlacement {
						curPlaceLabel = placeLabels[i]
						break
					}
				}
				if ui.Select(c.Key("ext-place-sel"), &curPlaceLabel, placeLabels).Width(190).Changed() {
					if pm, ok := placeByLabel[curPlaceLabel]; ok {
						a.extFolderPlacement = pm
					}
				}

				if a.extFolderPlacement == launcher.PlacementNewGroup {
					ui.TextInput(c.Key("ext-group-name"), &a.extFolderGroupName).
						Placeholder(tr.ExtFolderGroupNamePlaceholder).Width(180)
				}

				ui.Spacer(c)
				if a.extFolderResult != nil {
					ui.Text(c, i18n.Fmt(tr.ExtFolderStatsFmt, selectedCount, totalAvail, alreadyCount)).
						FontSize(12).TextColor(t.TextMuted).SingleLine()
				}
			})

			// 底部操作按钮
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("ext-cancel"), tr.Cancel).Clicked() {
					a.extFolderModalOpen = false
				}
				if ui.PrimaryButton(c.Key("ext-import"), i18n.Fmt(tr.ExtFolderImportBtnFmt, selectedCount)).
					Disabled(a.extFolderLoading || selectedCount == 0).Clicked() {
					a.confirmImportExternalFolder()
				}
			})
		})
	})
}

func (a *App) renderExternalCandidateRow(
	c *ui.Context,
	cand software.ExternalCandidate,
	t *ui.Theme,
	p appPalette,
	tr i18n.Strings,
) {
	checked := !cand.AlreadyAdded && a.extFolderChecked[cand.Key]
	subPath := cand.RelativeDir
	if subPath == "." || subPath == "" {
		subPath = tr.ExtFolderRootDirLabel
	}

	row := ui.Row(c.Key("ext-cand-"+cand.Key)).Padding(8, 10).Radius(8).
		Background(p.card).Border(1, p.cardBorder).Gap(10).AlignItems(ui.Center).FillWidth()

	row.Children(func() {
		cb := ui.Checkbox(c.Key("ext-cb-"+cand.Key), &checked, "").Disabled(cand.AlreadyAdded)
		if cb.Changed() && !cand.AlreadyAdded {
			a.extFolderChecked[cand.Key] = checked
		}

		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				titleColor := t.Text
				if cand.AlreadyAdded {
					titleColor = t.TextMuted
				}
				ui.Text(c, cand.Name).FontSize(13).Bold().TextColor(titleColor).SingleLine().MinWidth(0)
				if cand.AlreadyAdded {
					pillBadge(c, tr.ExtFolderAlreadyAdded, p.subtleBg, t.TextMuted)
				}
			})
			ui.Text(c, subPath).FontSize(11).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
		})

		curExe := a.extFolderExeChoice[cand.Key]
		if curExe == "" {
			curExe = cand.SelectedExe
		}
		if a.extFolderMode == software.ExternalScanModeByDir && len(cand.Executables) > 1 {
			labels, labelToPath, selectedLabel := buildHelpExecChoices(cand.Executables, cand.InstallPath, curExe)
			sel := ui.Select(c.Key("ext-exe-"+cand.Key), &selectedLabel, labels).
				Width(220).Disabled(cand.AlreadyAdded)
			if sel.Changed() && !cand.AlreadyAdded {
				if nextExe, ok := labelToPath[selectedLabel]; ok {
					a.extFolderExeChoice[cand.Key] = nextExe
				}
			}
		} else if curExe != "" {
			relExe := curExe
			if rel, err := filepath.Rel(cand.InstallPath, curExe); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
				relExe = rel
			} else {
				relExe = filepath.Base(curExe)
			}
			// 避免同一路径在多选列表里占用过多宽度
			if len([]rune(relExe)) > 34 {
				relExe = filepath.Base(curExe)
			}
			ui.Text(c, relExe).FontSize(11).TextColor(t.TextMuted).SingleLine().Shrink(0).
				Tooltip(winutil.NormalizePathEntry(curExe))
		}
	})
}
