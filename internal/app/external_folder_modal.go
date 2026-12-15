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
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type extFolderImportKind int

const (
	extFolderImportShortcut extFolderImportKind = iota
	extFolderImportManaged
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

	a.runAsync(func() {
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
	})
}

func (a *App) openExternalFolderScanModal(rootDir string) {
	mode := software.ExternalScanModeByDir
	depth := software.DefaultExternalScanMaxDepth
	if pref, ok := a.settingsSvc.GetExternalFolderPref(rootDir); ok {
		if pref.Mode != "" {
			mode = software.NormalizeExternalScanMode(software.ExternalScanMode(pref.Mode))
		}
		if pref.MaxDepth > 0 {
			depth = software.NormalizeExternalScanDepth(pref.MaxDepth)
		}
	}
	a.openExternalFolderScanModalWithOptions(rootDir, mode, depth)
}

func (a *App) openExternalFolderScanModalWithOptions(rootDir string, mode software.ExternalScanMode, depth int) {
	tr := a.tr()
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
		return
	}
	clean := filepath.Clean(strings.TrimSpace(rootDir))
	if clean == "" || clean == "." {
		return
	}

	wasOpen := a.extFolderModalOpen.Peek()
	if !wasOpen {
		a.extFolderImportMode = extFolderImportShortcut
		a.extManagedCreateArchive.Set(true)
	}

	a.extFolderRoot = clean
	a.extFolderMode = software.NormalizeExternalScanMode(mode)
	a.extFolderDepth = software.NormalizeExternalScanDepth(depth)
	a.extFolderSearch.Set("")
	a.extFolderError = ""
	a.extFolderResult = nil
	a.extFolderChecked = make(map[string]bool)
	a.extFolderExeChoice = make(map[string]string)
	a.extFolderPlacement = launcher.PlacementNewGroup
	a.extFolderGroupName.Set(filepath.Base(clean))
	a.extFolderScroll.ScrollTo(0, 0)

	a.extManagedLoading = false
	a.extManagedError = ""
	a.extManagedPreview = nil
	a.extManagedExeChoice = ""
	a.extManagedName.Set(software.SanitizeSoftwareName(filepath.Base(clean)))

	a.extFolderModalOpen.Set(true)
	a.bumpModal()
	if a.extFolderImportMode == extFolderImportManaged {
		a.scanManagedFolderPreview()
	} else {
		a.rescanExternalFolder()
	}
}

func (a *App) scanManagedFolderPreview() {
	a.extManagedScanSeq++
	seq := a.extManagedScanSeq
	root := a.extFolderRoot
	a.extManagedLoading = true
	a.extManagedError = ""
	a.bumpModal()

	a.runAsync(func() {
		preview, err := a.softwareSvc.PreviewManagedDirectory(root)
		a.update(func() {
			if a.extManagedScanSeq != seq || !a.extFolderModalOpen.Peek() {
				return
			}
			a.extManagedLoading = false
			if err != nil {
				a.extManagedError = err.Error()
				a.extManagedPreview = nil
				a.bumpModal()
				return
			}
			a.extManagedPreview = preview
			a.extManagedExeChoice = preview.SelectedExe
			if strings.TrimSpace(a.extManagedName.Peek()) == "" {
				a.extManagedName.Set(preview.SuggestedName)
			}
			a.bumpModal()
		})
	})
}

func (a *App) confirmAddManagedDirectory() {
	if a.extManagedLoading || a.extManagedPreview == nil || len(a.extManagedPreview.Executables) == 0 {
		return
	}
	customName := strings.TrimSpace(a.extManagedName.Peek())
	if customName == "" {
		return
	}
	sourceDir := a.extFolderRoot
	createArchive := a.extManagedCreateArchive.Peek()
	selectedExe := strings.TrimSpace(a.extManagedExeChoice)
	if selectedExe == "" {
		selectedExe = a.extManagedPreview.SelectedExe
	}
	prefRel := selectedExe
	if a.extManagedPreview.EffectiveRoot != "" && selectedExe != "" {
		if rel, err := filepath.Rel(a.extManagedPreview.EffectiveRoot, selectedExe); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
			prefRel = rel
		}
	}

	tr := a.tr()
	a.extFolderModalOpen.Set(false)
	if createArchive {
		a.busyMsg = tr.ExtFolderManagedPacking
	} else {
		a.busyMsg = tr.ExtFolderManagedProcessing
	}
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		res := a.softwareSvc.AddSoftwareFromDirectory(sourceDir, software.AddDirectoryOptions{
			CustomName:             customName,
			PreferredExecutableRel: prefRel,
			CreateArchive:          createArchive,
		})
		a.update(func() {
			a.busyOpen.Set(false)
			a.handleAddResult(res, false)
		})
	})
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
	a.bumpModal()

	persistPref := false
	if _, hasPref := a.settingsSvc.GetExternalFolderPref(root); hasPref {
		persistPref = true
	} else {
		for _, sw := range a.managed {
			if sw.IsExternal && sw.ExternalRoot != "" && winutil.SamePath(sw.ExternalRoot, root) {
				persistPref = true
				break
			}
		}
	}

	a.runAsync(func() {
		if persistPref {
			_ = a.settingsSvc.UpsertExternalFolderPref(root, string(mode), depth, nil)
		}
		res, err := a.softwareSvc.ScanExternalFolder(root, mode, depth)
		a.update(func() {
			if a.extFolderScanSeq != seq || !a.extFolderModalOpen.Peek() {
				return
			}
			a.extFolderLoading = false
			if err != nil {
				a.extFolderError = err.Error()
				a.extFolderResult = nil
				a.bumpModal()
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
			if strings.TrimSpace(a.extFolderGroupName.Peek()) == "" {
				a.extFolderGroupName.Set(res.RootName)
			}
			a.bumpModal()
		})
	})
}

func (a *App) filteredExternalCandidates() []software.ExternalCandidate {
	if a.extFolderResult == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(a.extFolderSearch.Peek()))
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

func (a *App) externalFolderStats() (totalAvail, selectedCount, alreadyCount int) {
	if a.extFolderResult == nil {
		return 0, 0, 0
	}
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
	return totalAvail, selectedCount, alreadyCount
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
	groupName := strings.TrimSpace(a.extFolderGroupName.Peek())
	if groupName == "" {
		groupName = a.extFolderResult.RootName
	}
	scanRoot := a.extFolderResult.RootDir
	scanMode := a.extFolderMode
	scanDepth := a.extFolderDepth

	a.extFolderModalOpen.Set(false)
	a.busyMsg = a.tr().HomeProcessingFiles
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		summary, err := a.softwareSvc.ImportExternalShortcuts(items)
		if err != nil {
			a.update(func() {
				a.busyOpen.Set(false)
				a.showInfo(a.tr().Error, err.Error())
			})
			return
		}
		var unignorePaths []string
		for _, sw := range summary.Added {
			if sw.InstallPath != "" {
				unignorePaths = append(unignorePaths, sw.InstallPath)
			}
			if sw.ExecutablePath != "" {
				unignorePaths = append(unignorePaths, sw.ExecutablePath)
			}
		}
		_ = a.settingsSvc.UpsertExternalFolderPref(scanRoot, string(scanMode), scanDepth, unignorePaths)
		list, listErr := a.softwareSvc.GetSoftwareList()
		a.update(func() {
			a.busyOpen.Set(false)
			if listErr == nil {
				var managed, unmanaged []model.Software
				for _, sw := range list {
					switch sw.Status {
					case model.StatusManaged:
						managed = append(managed, sw)
					case model.StatusUnknownInstall:
						unmanaged = append(unmanaged, sw)
					}
				}
				a.managed = managed
				a.unmanaged = unmanaged
				a.homeNotConfigured = false
				a.homeLoading = false
				a.bumpHome()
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

			tr := a.tr()
			if summary.Skipped > 0 {
				a.toast(tr.Success, i18n.Fmt(tr.ExtFolderImportSkippedFmt, len(summary.Added), summary.Skipped))
			} else {
				a.toast(tr.Success, i18n.Fmt(tr.ExtFolderImportSuccessFmt, len(summary.Added)))
			}
		})
	})
}

func (a *App) externalFolderModalView() {
	c := ui.Current()
	sizeR := c.Size()

	ui.Dialog(a.extFolderModalOpen, func(panel ui.Element) {
		panel.Key("modal-ext-folder").Style(style.MaxWidth(920))
		p := palette()
		tr := a.tr()

		listHeightAttr := style.Dynamic(func() style.Attr {
			winH := sizeR.Get().Height
			if winH <= 0 {
				winH = 720
			}
			return style.Height(min(max(winH-360, 180), 400))
		})
		listMaxHeightAttr := style.Dynamic(func() style.Attr {
			winH := sizeR.Get().Height
			if winH <= 0 {
				winH = 720
			}
			return style.MaxHeight(min(max(winH-360, 180), 400))
		})

		ui.Column().Style(
			style.Gap(12),
			style.Dynamic(func() style.Attr {
				winW := sizeR.Get().Width
				if winW <= 0 {
					winW = 1020
				}
				maxModalW := max(float32(360), winW-64)
				modalW := min(max(winW*0.78, 600), 860)
				if modalW > maxModalW {
					modalW = maxModalW
				}
				return style.Width(modalW)
			}),
		).Children(func() {
			// 顶部标题与源目录路径
			ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Box().Style(style.Width(34), style.Height(34), style.Radius(8), style.Background(p.accentTint), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					ui.Dynamic(func() {
						_ = a.modalRev.Get()
						ic := iconExternalLink
						if a.extFolderImportMode == extFolderImportManaged {
							ic = iconArchive
						}
						ui.Icon(ic).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
					})
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(func() string {
						_ = a.modalRev.Get()
						if a.extFolderImportMode == extFolderImportManaged {
							return tr.ExtFolderManagedModalTitle
						}
						return tr.ExtFolderModalTitle
					}).Style(style.FontSize(16), style.FontWeight(style.Bold), style.SingleLine(true))
					ui.Text(func() string {
						_ = a.modalRev.Get()
						return a.extFolderRoot
					}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle().Selectable()
				})
				ui.Button(tr.ExtFolderChangeDir).Key("ext-change-dir").
					Disabled(func() bool {
						_ = a.modalRev.Get()
						return a.extFolderLoading || a.extManagedLoading
					}).Style(style.NoShrink(true)).OnClick(func() {
					a.startAddExternalFolderPicker()
				})
			})

			// 顶部导入方式切换：外部快捷方式 / 添加为托管
			ui.Dynamic(func() {
				_ = a.modalRev.Get()
				isManaged := a.extFolderImportMode == extFolderImportManaged
				ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Row().Key("ext-import-kind-seg").Style(style.Padding(3), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
						kindBtn := func(key, label string, active bool, onClick func()) {
							stateAttr := style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
							if active {
								stateAttr = style.Of(
									style.Background(p.card),
									style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: p.shadow}),
								)
							}
							b := ui.ButtonBase().Key(key).Group().
								Style(style.Height(26), style.Padding(0, 12), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), stateAttr).
								Label(label).
								OnClick(onClick)
							b.Children(func() {
								if active {
									ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold), style.SingleLine(true))
								} else {
									ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)), style.SingleLine(true))
								}
							})
						}
						kindBtn("ext-kind-shortcut", tr.ExtFolderImportModeShortcut, !isManaged, func() {
							if a.extFolderImportMode != extFolderImportShortcut {
								a.extFolderImportMode = extFolderImportShortcut
								a.bumpModal()
								if a.extFolderResult == nil && !a.extFolderLoading {
									a.rescanExternalFolder()
								}
							}
						})
						kindBtn("ext-kind-managed", tr.ExtFolderImportModeManaged, isManaged, func() {
							if a.extFolderImportMode != extFolderImportManaged {
								a.extFolderImportMode = extFolderImportManaged
								a.bumpModal()
								if a.extManagedPreview == nil && !a.extManagedLoading {
									a.scanManagedFolderPreview()
								}
							}
						})
					})
					desc := tr.ExtFolderModeShortcutDesc
					if isManaged {
						desc = tr.ExtFolderModeManagedDesc
					}
					ui.Text(desc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
				})
			})

			// 外部快捷方式模式内容
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.extFolderImportMode == extFolderImportShortcut
			}, func() {
				ui.Column().Style(style.Gap(12), style.Width(style.Fill)).Children(func() {
					// 扫描模式、扫描深度、搜索与批量勾选工具栏
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
						// 模式切换分段控件
						ui.Dynamic(func() {
							_ = a.modalRev.Get()
							ui.Row().Key("ext-mode-seg").Style(style.Padding(3), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(2), style.Align(style.Center)).Children(func() {
								segBtn := func(key, label string, active bool, onClick func()) {
									stateAttr := style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
									if active {
										stateAttr = style.Of(
											style.Background(p.card),
											style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: p.shadow}),
										)
									}
									b := ui.ButtonBase().Key(key).Group().
										Style(style.Height(24), style.Padding(0, 10), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), stateAttr).
										Label(label).
										OnClick(onClick)
									b.Children(func() {
										if active {
											ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold), style.SingleLine(true))
										} else {
											ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)), style.SingleLine(true))
										}
									})
								}
								segBtn("ext-mode-dir", tr.ExtFolderModeByDir, a.extFolderMode == software.ExternalScanModeByDir, func() {
									if a.extFolderMode != software.ExternalScanModeByDir {
										a.extFolderMode = software.ExternalScanModeByDir
										a.rescanExternalFolder()
									}
								})
								segBtn("ext-mode-exe", tr.ExtFolderModeByExe, a.extFolderMode == software.ExternalScanModeByExe, func() {
									if a.extFolderMode != software.ExternalScanModeByExe {
										a.extFolderMode = software.ExternalScanModeByExe
										a.rescanExternalFolder()
									}
								})
							})
						})

						// 深度选择器
						depthValues := []int{1, 2, 3, 5, 8}
						depthLabels := make([]string, len(depthValues))
						depthByLabel := make(map[string]int, len(depthValues))
						curDepthLabel := i18n.Fmt(tr.ExtFolderDepthFmt, a.extFolderDepth)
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
							depthLabels = append(depthLabels, curDepthLabel)
							depthByLabel[curDepthLabel] = a.extFolderDepth
						}
						depthSig := ui.NewSignal(curDepthLabel)
						ui.Select(depthSig, depthLabels).Key("ext-depth-sel").Style(style.Width(116)).OnChange(func() {
							if nextDepth, ok := depthByLabel[depthSig.Peek()]; ok && nextDepth != a.extFolderDepth {
								a.extFolderDepth = nextDepth
								a.rescanExternalFolder()
							}
						})

						// 搜索框（保持挂载不失焦）
						ui.SearchField(a.extFolderSearch).
							Placeholder(tr.ExtFolderSearchPlaceholder).Key("ext-search").
							Style(style.Width(200), style.Grow(1))

						ui.Button(tr.ExtFolderSelectAll).Key("ext-sel-all").
							Disabled(func() bool {
								_ = a.modalRev.Get()
								_ = a.extFolderSearch.Get()
								return a.extFolderLoading || len(a.filteredExternalCandidates()) == 0
							}).OnClick(func() {
							for _, cand := range a.filteredExternalCandidates() {
								if !cand.AlreadyAdded {
									a.extFolderChecked[cand.Key] = true
								}
							}
							a.bumpModal()
						})
						ui.Button(tr.ExtFolderDeselectAll).Key("ext-sel-none").
							Disabled(func() bool {
								_ = a.modalRev.Get()
								_ = a.extFolderSearch.Get()
								return a.extFolderLoading || len(a.filteredExternalCandidates()) == 0
							}).OnClick(func() {
							for _, cand := range a.filteredExternalCandidates() {
								if !cand.AlreadyAdded {
									a.extFolderChecked[cand.Key] = false
								}
							}
							a.bumpModal()
						})
					})

					// 候选项列表区
					ui.Column().Style(style.Width(style.Fill), style.Padding(8), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder)).Children(func() {
						ui.Dynamic(func() {
							_ = a.modalRev.Get()
							_ = a.extFolderSearch.Get()
							filtered := a.filteredExternalCandidates()
							switch {
							case a.extFolderLoading:
								ui.Column().Style(listHeightAttr, style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
									ui.Spinner().Style(style.Width(24), style.Height(24))
									ui.Text(tr.ExtFolderScanning).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
								})
							case a.extFolderError != "":
								ui.Column().Style(listHeightAttr, style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(16), style.Gap(8)).Children(func() {
									ui.Icon(iconAlertTriangle).Style(style.FontSize(26), style.TextColor(style.Palette.Danger))
									ui.Text(a.extFolderError).Style(style.FontSize(13), style.TextColor(style.Palette.Danger), style.TextAlign(style.Center))
								})
							case len(filtered) == 0:
								ui.Column().Style(listHeightAttr, style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(16), style.Gap(6)).Children(func() {
									ui.Icon(iconFolder).Style(style.FontSize(26), style.TextColor(style.Palette.TextMuted))
									ui.Text(tr.ExtFolderEmptyTitle).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextAlign(style.Center))
									ui.Text(tr.ExtFolderEmptyHint).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
								})
							default:
								ui.ScrollView().Key("ext-list-scroll").TrackScroll(a.extFolderScroll).
									Style(listMaxHeightAttr, style.Width(style.Fill)).Children(func() {
									ui.Column().Style(style.Gap(6), style.Padding(0, 6, 0, 0)).Children(func() {
										for _, cand := range filtered {
											a.renderExternalCandidateRow(cand, p, tr)
										}
									})
								})
							}
						})
					})

					// 启动器放置方式与统计栏
					ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
						ui.Text(tr.ExtFolderPlacementLabel).Style(style.FontSize(12), style.FontWeight(style.Bold), style.NoShrink(true))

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
						placeSig := ui.NewSignal(curPlaceLabel)
						ui.Select(placeSig, placeLabels).Key("ext-place-sel").Style(style.Width(190)).OnChange(func() {
							if pm, ok := placeByLabel[placeSig.Peek()]; ok {
								a.extFolderPlacement = pm
								a.bumpModal()
							}
						})

						ui.Show(func() bool {
							_ = a.modalRev.Get()
							return a.extFolderPlacement == launcher.PlacementNewGroup
						}, func() {
							ui.TextInput(a.extFolderGroupName).
								Placeholder(tr.ExtFolderGroupNamePlaceholder).Key("ext-group-name").
								Style(style.Width(180))
						})

						ui.Spacer()
						ui.Show(func() bool {
							_ = a.modalRev.Get()
							return a.extFolderResult != nil
						}, func() {
							ui.Text(func() string {
								_ = a.modalRev.Get()
								totalAvail, selectedCount, alreadyCount := a.externalFolderStats()
								return i18n.Fmt(tr.ExtFolderStatsFmt, selectedCount, totalAvail, alreadyCount)
							}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						})
					})

					// 底部操作按钮（外部快捷方式）
					ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
						ui.Button(tr.Cancel).Key("ext-cancel").OnClick(func() {
							a.extFolderModalOpen.Set(false)
						})
						ui.PrimaryButton(func() string {
							_ = a.modalRev.Get()
							_, selectedCount, _ := a.externalFolderStats()
							return i18n.Fmt(tr.ExtFolderImportBtnFmt, selectedCount)
						}).Key("ext-import").
							Disabled(func() bool {
								_ = a.modalRev.Get()
								_, selectedCount, _ := a.externalFolderStats()
								return a.extFolderLoading || selectedCount == 0
							}).OnClick(func() {
							a.confirmImportExternalFolder()
						})
					})
				})
			})

			// 添加为托管软件模式内容
			ui.Show(func() bool {
				_ = a.modalRev.Get()
				return a.extFolderImportMode == extFolderImportManaged
			}, func() {
				a.renderManagedDirectorySection(p, tr)
			})
		})
	})
}

func (a *App) renderManagedDirectorySection(p appPalette, tr i18n.Strings) {
	ui.Column().Style(style.Gap(12), style.Width(style.Fill)).Children(func() {
		// 加载与错误状态区
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			switch {
			case a.extManagedLoading:
				ui.Column().Style(style.Width(style.Fill), style.Height(180), style.Padding(16), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
					ui.Spinner().Style(style.Width(24), style.Height(24))
					ui.Text(tr.ExtFolderManagedScanning).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				})
			case a.extManagedError != "":
				ui.Column().Style(style.Width(style.Fill), style.Height(180), style.Padding(16), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
					ui.Icon(iconAlertTriangle).Style(style.FontSize(26), style.TextColor(style.Palette.Danger))
					ui.Text(a.extManagedError).Style(style.FontSize(13), style.TextColor(style.Palette.Danger), style.TextAlign(style.Center))
				})
			}
		})

		// 托管配置表单（保持挂载，避免输入软件名时失焦）
		ui.Show(func() bool {
			_ = a.modalRev.Get()
			return !a.extManagedLoading && a.extManagedError == "" && a.extManagedPreview != nil
		}, func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(14), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(12)).Children(func() {
				// 软件名称
				ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
					ui.Text(tr.ExtFolderManagedNameLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
					ui.TextInput(a.extManagedName).
						Placeholder(tr.ExtFolderManagedNamePlaceholder).
						Key("ext-managed-name").
						Style(style.Width(style.Fill))
					ui.Dynamic(func() {
						_ = a.modalRev.Get()
						if a.extManagedPreview != nil && a.extManagedPreview.FlattenedRelPath != "" {
							ui.Text(i18n.Fmt(tr.ExtFolderManagedFlattenHintFmt, a.extManagedPreview.FlattenedRelPath)).
								Style(style.FontSize(11), style.TextColor(style.Palette.Accent))
						}
					})
				})

				// 主程序选择区
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					preview := a.extManagedPreview
					if preview == nil {
						return
					}
					if len(preview.Executables) == 0 {
						ui.Row().Style(style.Width(style.Fill), style.Padding(10, 12), style.Radius(8), style.Background(p.warningTint), style.BorderWidth(1), style.BorderColor(style.Palette.Warning.Alpha(0.35)), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Icon(iconAlertTriangle).Style(style.FontSize(18), style.TextColor(style.Palette.Warning), style.NoShrink(true))
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(tr.ExtFolderManagedNoExeTitle).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Warning))
								ui.Text(tr.ExtFolderManagedNoExeHint).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							})
						})
						return
					}

					curExe := a.extManagedExeChoice
					if curExe == "" {
						curExe = preview.SelectedExe
					}
					ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
						lbl := tr.ExtFolderManagedExeLabel
						if len(preview.Executables) > 1 {
							lbl = i18n.Fmt(tr.ExtFolderManagedExeCountFmt, len(preview.Executables))
						}
						ui.Text(lbl).Style(style.FontSize(12), style.FontWeight(style.Bold))

						if len(preview.Executables) > 1 {
							labels, labelToPath, selectedLabel := buildHelpExecChoices(preview.Executables, preview.EffectiveRoot, curExe)
							selSig := ui.NewSignal(selectedLabel)
							ui.Select(selSig, labels).Key("ext-managed-exe-sel").
								Style(style.Width(style.Fill)).OnChange(func() {
								if nextExe, ok := labelToPath[selSig.Peek()]; ok {
									a.extManagedExeChoice = nextExe
									a.bumpModal()
								}
							})
						} else {
							relExe := filepath.Base(curExe)
							if rel, err := filepath.Rel(preview.EffectiveRoot, curExe); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
								relExe = rel
							}
							ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(8), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Gap(8)).Children(func() {
								ui.Text(relExe).Style(style.FontSize(13), style.FontWeight(style.Medium), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).
									TruncateMiddle().Tooltip(winutil.NormalizePathEntry(curExe))
							})
						}
					})
				})

				// 同步打包 ZIP 归档勾选框
				ui.Checkbox(a.extManagedCreateArchive, tr.ExtFolderManagedArchiveCb).Key("ext-managed-archive-cb")

				// 目标路径预览与安全提示
				ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Radius(8), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(4)).Children(func() {
					ui.Text(func() string {
						_ = a.modalRev.Get()
						rawName := strings.TrimSpace(a.extManagedName.Get())
						if rawName == "" && a.extManagedPreview != nil {
							rawName = a.extManagedPreview.SuggestedName
						}
						sanitized := software.SanitizeSoftwareName(rawName)
						installRoot := a.settingsSvc.GetInstallPath()
						if a.extManagedPreview != nil && a.extManagedPreview.InstallRoot != "" {
							installRoot = a.extManagedPreview.InstallRoot
						}
						return i18n.Fmt(tr.ExtFolderManagedTargetDirFmt, filepath.Join(installRoot, sanitized))
					}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()

					ui.Show(func() bool {
						return a.extManagedCreateArchive.Get()
					}, func() {
						ui.Text(func() string {
							_ = a.modalRev.Get()
							rawName := strings.TrimSpace(a.extManagedName.Get())
							if rawName == "" && a.extManagedPreview != nil {
								rawName = a.extManagedPreview.SuggestedName
							}
							sanitized := software.SanitizeSoftwareName(rawName)
							archRoot := ""
							if a.extManagedPreview != nil {
								archRoot = a.extManagedPreview.ArchiveRoot
							}
							if archRoot == "" {
								archRoot = a.settingsSvc.GetArchivePath()
								if archRoot == "" {
									archRoot = filepath.Join(a.settingsSvc.GetInstallPath(), "~archives")
								}
							}
							return i18n.Fmt(tr.ExtFolderManagedTargetArchFmt, filepath.Join(archRoot, sanitized+".zip"))
						}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
					})

					ui.Text(tr.ExtFolderManagedCopyNote).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})
		})

		// 底部操作按钮（添加为托管）
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			ui.Button(tr.Cancel).Key("ext-managed-cancel").OnClick(func() {
				a.extFolderModalOpen.Set(false)
			})
			ui.PrimaryButton(tr.ExtFolderManagedAddBtn).Key("ext-managed-add").
				Disabled(func() bool {
					_ = a.modalRev.Get()
					if a.extManagedLoading || a.extManagedError != "" || a.extManagedPreview == nil || len(a.extManagedPreview.Executables) == 0 {
						return true
					}
					return strings.TrimSpace(a.extManagedName.Get()) == ""
				}).OnClick(func() {
				a.confirmAddManagedDirectory()
			})
		})
	})
}

func (a *App) renderExternalCandidateRow(
	cand software.ExternalCandidate,
	p appPalette,
	tr i18n.Strings,
) {
	checked := !cand.AlreadyAdded && a.extFolderChecked[cand.Key]
	subPath := cand.RelativeDir
	if subPath == "." || subPath == "" {
		subPath = tr.ExtFolderRootDirLabel
	}

	row := ui.Row().Key("ext-cand-"+cand.Key).Style(style.Padding(8, 10), style.Radius(8), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(10), style.Align(style.Center), style.Width(style.Fill))

	row.Children(func() {
		cbSig := ui.NewSignal(checked)
		ui.Checkbox(cbSig, "").Key("ext-cb-" + cand.Key).Disabled(cand.AlreadyAdded).OnChange(func() {
			if !cand.AlreadyAdded {
				a.extFolderChecked[cand.Key] = cbSig.Peek()
				a.bumpModal()
			}
		})

		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				titleColor := style.Palette.Text
				if cand.AlreadyAdded {
					titleColor = style.Palette.TextMuted
				}
				ui.Text(cand.Name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(titleColor), style.SingleLine(true), style.MinWidth(0))
				if cand.AlreadyAdded {
					pillBadge(tr.ExtFolderAlreadyAdded, p.subtleBg, style.Palette.TextMuted)
				}
			})
			ui.Text(subPath).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
		})

		curExe := a.extFolderExeChoice[cand.Key]
		if curExe == "" {
			curExe = cand.SelectedExe
		}
		if a.extFolderMode == software.ExternalScanModeByDir && len(cand.Executables) > 1 {
			labels, labelToPath, selectedLabel := buildHelpExecChoices(cand.Executables, cand.InstallPath, curExe)
			selSig := ui.NewSignal(selectedLabel)
			ui.Select(selSig, labels).Key("ext-exe-" + cand.Key).
				Style(style.Width(220)).Disabled(cand.AlreadyAdded).OnChange(func() {
				if !cand.AlreadyAdded {
					if nextExe, ok := labelToPath[selSig.Peek()]; ok {
						a.extFolderExeChoice[cand.Key] = nextExe
						a.bumpModal()
					}
				}
			})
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
			ui.Text(relExe).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true)).
				Tooltip(winutil.NormalizePathEntry(curExe))
		}
	})
}
