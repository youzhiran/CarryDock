package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/catalog"
	"carrydock/internal/i18n"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/pinyin"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) reloadHome() {
	a.reloadHomeInternal(false, false)
}

// refreshHomeForce 清空可执行文件与备选程序缓存并强制从磁盘重新加载（用于手动刷新/F5），
// 并在加载完成后执行软件健康检查与外部文件夹变更检测。
func (a *App) refreshHomeForce() {
	a.reloadHomeInternal(true, true)
}

func (a *App) reloadHomeInternal(forceClearCaches, inspectMaintenance bool) {
	a.homeRefreshSeq++
	seq := a.homeRefreshSeq
	firstLoad := !a.homeLoaded && len(a.managed) == 0 && len(a.unmanaged) == 0
	if firstLoad {
		a.homeLoading = true
		a.homeNotConfigured = false
		a.bumpHome()
	} else {
		a.homeNotConfigured = false
	}
	if forceClearCaches {
		a.clearSoftwareCaches()
	}

	a.runAsync(func() {
		list, err := a.softwareSvc.GetSoftwareList()
		var managed, unmanaged []model.Software
		if err == nil {
			for _, sw := range list {
				switch sw.Status {
				case model.StatusManaged:
					managed = append(managed, sw)
				case model.StatusUnknownInstall:
					unmanaged = append(unmanaged, sw)
				}
			}
		}
		a.update(func() {
			defer a.bumpHome()
			a.homeLoading = false
			a.homeLoaded = true
			if errors.Is(err, software.ErrInstallPathNotConfigured) {
				a.homeNotConfigured = true
				a.managed = nil
				a.unmanaged = nil
				return
			}
			if err != nil {
				a.logAndToastError(a.tr().Error, err)
				return
			}
			a.managed = managed
			a.unmanaged = unmanaged
		})

		if !inspectMaintenance || err != nil {
			return
		}
		report := a.softwareSvc.InspectSoftwareMaintenance(managed)
		a.update(func() {
			if a.homeRefreshSeq != seq || a.anyModalOpen() {
				return
			}
			if report != nil && report.HasFindings() {
				a.openMaintenanceModal(report)
			} else {
				tr := a.tr()
				a.toast(tr.Success, tr.MaintenanceAllHealthyToast)
			}
		})
	})
}

func (a *App) filteredSoftware(items []model.Software) []model.Software {
	q := strings.ToLower(strings.TrimSpace(a.searchQuery.Peek()))
	tagFilter := strings.TrimSpace(a.homeTagFilter)
	if q == "" && tagFilter == "" {
		return items
	}
	out := make([]model.Software, 0, len(items))
	for _, sw := range items {
		if tagFilter != "" {
			hasTag := false
			for _, t := range sw.Tags {
				if strings.EqualFold(t, tagFilter) {
					hasTag = true
					break
				}
			}
			if !hasTag {
				continue
			}
		}
		if q == "" {
			out = append(out, sw)
			continue
		}
		dispName := a.displayNameFor(sw)
		ver := strings.ToLower(a.versionFor(sw))
		verBadge := strings.ToLower(formatVersionBadge(ver))
		tagMatched := false
		for _, t := range sw.Tags {
			if pinyin.Matches(t, q) {
				tagMatched = true
				break
			}
		}
		if tagMatched ||
			pinyin.Matches(dispName, q) ||
			pinyin.Matches(sw.Name, q) ||
			pinyin.Matches(sw.Notes, q) ||
			pinyin.Matches(sw.InstallPath, q) ||
			pinyin.Matches(sw.ExternalRoot, q) ||
			pinyin.Matches(filepath.Base(sw.ExecutablePath), q) ||
			(ver != "" && (strings.Contains(ver, q) || strings.Contains(verBadge, q))) {
			out = append(out, sw)
		}
	}
	return out
}

func (a *App) collectAllHomeTags() []string {
	seen := make(map[string]struct{})
	var out []string
	for _, sw := range a.managed {
		for _, t := range sw.Tags {
			trimmed := strings.TrimSpace(t)
			if trimmed == "" {
				continue
			}
			key := strings.ToLower(trimmed)
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				out = append(out, trimmed)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

func (a *App) sortHomeSoftware(items []model.Software) []model.Software {
	if a.homeSort == "" || a.homeSort == homeSortDefault || len(items) <= 1 {
		return items
	}
	sorted := slices.Clone(items)
	switch a.homeSort {
	case homeSortRecent:
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].LastLaunchedAt != sorted[j].LastLaunchedAt {
				return sorted[i].LastLaunchedAt > sorted[j].LastLaunchedAt
			}
			return sorted[i].SortOrder < sorted[j].SortOrder
		})
	case homeSortFrequent:
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].LaunchCount != sorted[j].LaunchCount {
				return sorted[i].LaunchCount > sorted[j].LaunchCount
			}
			if sorted[i].LastLaunchedAt != sorted[j].LastLaunchedAt {
				return sorted[i].LastLaunchedAt > sorted[j].LastLaunchedAt
			}
			return sorted[i].SortOrder < sorted[j].SortOrder
		})
	case homeSortName:
		sort.SliceStable(sorted, func(i, j int) bool {
			ni := strings.ToLower(a.displayNameFor(sorted[i]))
			nj := strings.ToLower(a.displayNameFor(sorted[j]))
			if ni != nj {
				return ni < nj
			}
			return sorted[i].SortOrder < sorted[j].SortOrder
		})
	}
	return sorted
}

func (a *App) homeView() {
	tr := a.tr()
	p := palette()
	isDragOver := ui.NewSignal(false)

	// 整个主页作为外部文件拖放接收区域
	root := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).
		OnFileDrop(func(files []string) {
			if len(files) > 0 {
				a.handleDroppedPaths(files)
			}
		}).
		OnFileDragOver(func(over bool) {
			isDragOver.Set(over)
		})

	root.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24), style.Gap(14)).Children(func() {
			// 顶部标题栏 + 主工具条
			a.homeHeaderBar()

			// 搜索与筛选子栏（搜索框独立挂载不失焦）
			ui.Show(func() bool {
				_ = a.homeRev.Get()
				return !a.reorderMode && !a.homeLoading && !a.homeNotConfigured && (len(a.managed) > 0 || len(a.unmanaged) > 0)
			}, func() {
				a.homeFilterBar()
			})

			// 批量管理操作栏
			ui.Show(func() bool {
				_ = a.homeRev.Get()
				return a.homeBatchMode && !a.reorderMode && !a.homeLoading && !a.homeNotConfigured
			}, func() {
				a.homeBatchBar()
			})

			// 排序模式提示条
			ui.Show(func() bool {
				_ = a.homeRev.Get()
				return a.reorderMode
			}, func() {
				ui.Row().Style(
					style.Padding(10, 14), style.Radius(10), style.Background(p.accentTint),
					style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.35)),
					style.Gap(10), style.Align(style.Center),
				).Children(func() {
					ui.Icon(iconSort).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
					ui.Text(tr.HomeReorderHint).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0))
				})
			})

			// 主体内容（按高阶视图模式切换，避免搜索/筛选/勾选时销毁重建虚拟滚动列表）
			ui.DynamicOn(func() int {
				_ = a.homeRev.Get()
				_ = a.searchQuery.Get()

				switch {
				case a.homeLoading:
					return 1
				case a.homeNotConfigured:
					return 2
				case len(a.managed) == 0 && len(a.unmanaged) == 0:
					return 3
				case a.reorderMode:
					return 4
				default:
					managed, unmanaged := a.visibleHomeItems()
					if len(managed) == 0 && len(unmanaged) == 0 {
						return 5
					}
					if a.useGrid {
						return 6
					}
					return 7
				}
			}, func(mode int) {
				switch mode {
				case 1:
					ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
						ui.Spinner().Style(style.Width(28), style.Height(28))
						ui.Text(tr.Loading).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					})

				case 2:
					ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
						ui.Column().Style(
							style.MaxWidth(440), style.Padding(32, 36), style.Gap(12), style.Radius(14),
							style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
							style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: p.shadow}),
							style.Align(style.Center), style.Justify(style.Center),
						).Children(func() {
							ui.Box().Style(style.Width(60), style.Height(60), style.Radius(16), style.Background(p.accentTint), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Icon(iconFolder).Style(style.FontSize(28), style.TextColor(style.Palette.Accent))
							})
							ui.Text(tr.HomeConfigureInstallFirst).Style(style.FontSize(17), style.FontWeight(style.Bold), style.TextAlign(style.Center))
							ui.Text(tr.HomeInstallDirNotConfigMsg).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
							ui.Row().Style(style.Padding(4, 0, 0, 0)).Children(func() {
								ui.PrimaryButton(tr.HomeGoToSettings).OnClick(func() {
									a.openSettingsSection(settingsSecStorage)
								})
							})
						})
					})

				case 3:
					ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
						ui.Column().Style(
							style.MaxWidth(460), style.Padding(32, 36), style.Gap(12), style.Radius(14),
							style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.borderStrong), style.BorderStyle(style.Dashed),
							style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: p.shadow}),
							style.Align(style.Center), style.Justify(style.Center),
						).Children(func() {
							ui.Box().Style(style.Width(60), style.Height(60), style.Radius(16), style.Background(p.subtleBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Icon(iconUpload).Style(style.FontSize(28), style.TextColor(style.Palette.Accent))
							})
							ui.Text(tr.HomeNoSoftware).Style(style.FontSize(17), style.FontWeight(style.Bold), style.TextAlign(style.Center))
							ui.Text(tr.HomeNoSoftwareHint).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
							ui.Row().Style(style.Gap(8), style.Padding(6, 0, 0, 0)).Children(func() {
								ui.PrimaryButton(tr.Add).OnClick(func() {
									a.startAddSoftwarePicker()
								})
								ui.Button(tr.HomeAddExternalFolderBtn).OnClick(func() {
									a.startAddExternalFolderPicker()
								})
								ui.Button(tr.HomeScanCurrentDir).OnClick(func() {
									a.openScanConfirmModal()
								})
							})
						})
					})

				case 4:
					a.homeReorderListView()

				case 5:
					emptySearchView(tr.NoMatchingResults, tr.NoMatchingResultsHint, tr.ClearFilter, func() {
						a.searchQuery.Set("")
						a.homeFilter = homeFilterAll
						a.homeExternalRoot = ""
						a.bumpHome()
					})

				case 6:
					a.homeGridContentView()

				default:
					a.homeListContentView()
				}
			})
		})

		// 拖放文件悬浮提示遮罩
		ui.Show(isDragOver, func() {
			ui.Column().Style(
				style.Position(style.Absolute), style.Top(12), style.Right(12), style.Bottom(12), style.Left(12),
				style.Radius(14), style.Background(p.card.Alpha(0.95)),
				style.BorderWidth(2), style.BorderColor(style.Palette.Accent), style.BorderStyle(style.Dashed),
				style.Align(style.Center), style.Justify(style.Center), style.Gap(12),
			).PassThrough(true).Children(func() {
				ui.Box().Style(style.Width(64), style.Height(64), style.Radius(18), style.Background(p.accentTint), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconUpload).Style(style.FontSize(32), style.TextColor(style.Palette.Accent))
				})
				ui.Text(tr.HomeDropToAdd).Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.Text(tr.HomeDropHint).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
}

func (a *App) homeHeaderBar() {
	c := ui.Current()
	sizeR := c.Size()
	p := palette()
	tr := a.tr()

	ui.Dynamic(func() {
		_ = a.homeRev.Get()
		sidebarOpen := a.sidebarOpen.Get()
		winW := sizeR.Get().Width

		sideW := float32(204)
		if !sidebarOpen {
			sideW = 56
		}
		availW := winW - sideW - 49
		if availW <= 0 {
			availW = 760
		}

		row := ui.Row().Key("home-header-bar").Style(style.Gap(10), style.Align(style.Center))
		row.Children(func() {
			ui.Text(tr.HomeManagedSoftware).Style(style.FontSize(22), style.FontWeight(style.Bold), style.SingleLine(true))
			if len(a.managed) > 0 {
				ui.Badge(fmt.Sprintf("%d", len(a.managed))).Style(style.Background(p.subtleBg), style.TextColor(style.Palette.Text))
			}
			if len(a.unmanaged) > 0 {
				pillBadge(i18n.Fmt(tr.HomeCountUnmanagedFmt, len(a.unmanaged)), p.warningTint, style.Palette.Warning)
			}
			ui.Spacer()

			if a.reorderMode {
				ui.Button(tr.Cancel).Key("reorder-cancel").OnClick(func() {
					a.reorderMode = false
					a.reloadHome()
				})
				ui.PrimaryButton("").Key("reorder-finish").Children(func() {
					ui.Icon(iconCheck).Style(style.FontSize(14))
					ui.Text(tr.Finish).Style(style.SingleLine(true))
				}).OnClick(func() {
					a.saveCurrentOrder()
				})
				return
			}

			if a.homeBatchMode {
				ui.PrimaryButton("").Key("btn-home-batch-finish").Children(func() {
					ui.Icon(iconCheck).Style(style.FontSize(14))
					ui.Text(tr.Finish).Style(style.SingleLine(true))
				}).OnClick(func() {
					a.exitHomeBatchMode()
				})
				return
			}

			setGrid := func(grid bool) {
				if a.useGrid == grid {
					return
				}
				a.useGrid = grid
				a.bumpHome()
				v := grid
				a.runAsync(func() {
					if err := a.settingsSvc.SaveUseGridLayout(v); err != nil {
						logger.Warn("保存布局偏好失败: %v", err)
					}
				})
			}

			// 估算左侧标题区与右侧主按钮「添加」所占宽度，动态计算可展开的工具栏按钮预算
			titleW := ui.ShapeText(tr.HomeManagedSoftware, style.Of(style.FontSize(22), style.FontWeight(700)), 0).Width
			if titleW <= 0 {
				titleW = float32(len([]rune(tr.HomeManagedSoftware))) * 22
			}
			leftW := titleW
			if len(a.managed) > 0 {
				leftW += 10 + 32
			}
			if len(a.unmanaged) > 0 {
				unmanagedText := i18n.Fmt(tr.HomeCountUnmanagedFmt, len(a.unmanaged))
				uw := ui.ShapeText(unmanagedText, style.Of(style.FontSize(11), style.FontWeight(700)), 0).Width
				if uw <= 0 {
					uw = float32(len([]rune(unmanagedText))) * 11
				}
				leftW += 10 + uw + 18
			}
			addTextW := ui.ShapeText(tr.Add, style.FontSize(13), 0).Width
			if addTextW <= 0 {
				addTextW = float32(len([]rune(tr.Add))) * 13
			}
			addBtnW := 10 + 14 + 6 + addTextW + 28
			minSpacerW := float32(20)
			toolbarBudget := availW - leftW - minSpacerW - addBtnW

			type toolbarItem struct {
				width      float32
				render     func(hasNextInline bool)
				renderMenu func(m *ui.Menu)
			}

			var items []toolbarItem

			// 1. 列表 / 网格 视图切换器
			items = append(items, toolbarItem{
				width: 87, // 66px 分段控件 + 10px 间距 + 1px 分隔线 + 10px 间距
				render: func(hasNextInline bool) {
					ui.Row().Key("view-mode-seg").Style(style.Padding(3), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(2), style.Align(style.Center)).Children(func() {
						segBtn := func(key string, ico *ui.SVG, tip string, active bool, onClick func()) {
							stateAttr := style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
							if active {
								stateAttr = style.Of(
									style.Background(p.card),
									style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: p.shadow}),
								)
							}
							b := ui.ButtonBase().Key(key).Group().
								Style(style.Width(28), style.Height(24), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), stateAttr).
								Label(tip).Tooltip(tip).
								OnClick(onClick)
							b.Children(func() {
								if active {
									ui.Icon(ico).Style(style.FontSize(14), style.TextColor(style.Palette.Accent))
								} else {
									ui.Icon(ico).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
								}
							})
						}
						segBtn("btn-view-list", iconList, tr.HomeListView, !a.useGrid, func() { setGrid(false) })
						segBtn("btn-view-grid", iconGrid, tr.HomeGridView, a.useGrid, func() { setGrid(true) })
					})
					if hasNextInline {
						verticalSep()
					}
				},
				renderMenu: func(m *ui.Menu) {
					if a.useGrid {
						m.Item(tr.HomeListView).Icon(menuIconList).OnClick(func() { setGrid(false) })
					} else {
						m.Item(tr.HomeGridView).Icon(menuIconGrid).OnClick(func() { setGrid(true) })
					}
				},
			})

			// 2. 自定义排序（仅列表模式且有 >=2 项时可用）
			if !a.useGrid && len(a.managed) > 1 {
				enterReorder := func() {
					a.searchQuery.Set("")
					a.homeFilter = homeFilterAll
					a.homeExternalRoot = ""
					a.reorderMode = true
					a.bumpHome()
				}
				items = append(items, toolbarItem{
					width: 40,
					render: func(_ bool) {
						iconButton("btn-reorder", iconSort, tr.HomeReorder, false, false, nil).OnClick(enterReorder)
					},
					renderMenu: func(m *ui.Menu) {
						m.Item(tr.HomeReorder).Icon(menuIconSort).OnClick(enterReorder)
					},
				})
			}

			// 2.5 批量管理（有已托管项目时可用）
			if len(a.managed) > 0 {
				items = append(items, toolbarItem{
					width: 40,
					render: func(_ bool) {
						iconButton("btn-home-batch", iconCheckSquare, tr.BatchManage, false, false, nil).OnClick(func() {
							a.enterHomeBatchMode()
						})
					},
					renderMenu: func(m *ui.Menu) {
						m.Item(tr.BatchManage).Icon(menuIconCheckSquare).OnClick(func() {
							a.enterHomeBatchMode()
						})
					},
				})
			}

			// 3. 刷新
			items = append(items, toolbarItem{
				width: 40,
				render: func(_ bool) {
					iconButton("btn-refresh", iconRefresh, tr.Refresh, false, false, nil).OnClick(func() {
						a.refreshHomeForce()
					})
				},
				renderMenu: func(m *ui.Menu) {
					m.Item(tr.Refresh).Icon(menuIconRefresh).OnClick(func() {
						a.refreshHomeForce()
					})
				},
			})

			// 4. 打开安装目录
			items = append(items, toolbarItem{
				width: 40,
				render: func(_ bool) {
					iconButton("btn-open-install", iconFolder, tr.HomeOpenInstallDir, false, false, nil).OnClick(func() {
						a.openInstallDirectory()
					})
				},
				renderMenu: func(m *ui.Menu) {
					m.Item(tr.HomeOpenInstallDir).Icon(menuIconFolder).OnClick(func() {
						a.openInstallDirectory()
					})
				},
			})

			// 5. 扫描当前目录软件
			items = append(items, toolbarItem{
				width: 40,
				render: func(_ bool) {
					iconButton("btn-scan-dir", iconSearch, tr.HomeScanCurrentDir, false, false, nil).OnClick(func() {
						a.openScanConfirmModal()
					})
				},
				renderMenu: func(m *ui.Menu) {
					m.Item(tr.HomeScanCurrentDir).Icon(menuIconSearch).OnClick(func() {
						a.openScanConfirmModal()
					})
				},
			})

			var totalW float32
			for _, it := range items {
				totalW += it.width
			}

			visibleCount := len(items)
			if totalW > toolbarBudget {
				const moreBtnW = float32(40)
				budget := toolbarBudget - moreBtnW
				var used float32
				visibleCount = 0
				for _, it := range items {
					if used+it.width <= budget {
						used += it.width
						visibleCount++
					} else {
						break
					}
				}
			}

			overflowItems := items[visibleCount:]
			hasMoreBtn := len(overflowItems) > 0
			for i := 0; i < visibleCount; i++ {
				hasNext := i+1 < visibleCount || hasMoreBtn
				items[i].render(hasNext)
			}

			// 当空间不足导致部分工具栏按钮未完全显示时，自动收纳进「...」更多菜单
			if hasMoreBtn {
				moreBtn := iconButton("btn-home-more", iconMore, tr.HomeMoreActions, false, false, nil)
				moreBtn.PopoverMenuButton(func(m *ui.Menu) {
					for _, ov := range overflowItems {
						ov.renderMenu(m)
					}
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
				})
			}

			// 添加软件主按钮（含添加外部文件夹快捷方式入口）
			addBtn := ui.PrimaryButton("").Key("btn-add-sw").Children(func() {
				ui.Icon(iconPlus).Style(style.FontSize(14))
				ui.Text(tr.Add).Style(style.SingleLine(true))
			})
			addBtn.PopoverMenuButton(func(m *ui.Menu) {
				m.Item(tr.HomeAddSoftwareItem).Icon(menuIconPlus).OnClick(func() {
					a.startAddSoftwarePicker()
				})
				m.Item(tr.HomeAddExternalFolderItem).Icon(menuIconExternalLink).OnClick(func() {
					a.startAddExternalFolderPicker()
				})
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		})
	})
}

type externalFolderOption struct {
	key   string
	path  string
	label string
	count int
}

func softwareExternalRoot(sw model.Software) string {
	if root := strings.TrimSpace(sw.ExternalRoot); root != "" {
		return root
	}
	return strings.TrimSpace(sw.InstallPath)
}

func collectExternalFolderOptions(managed []model.Software) []externalFolderOption {
	idxByKey := make(map[string]int)
	var opts []externalFolderOption
	for _, sw := range managed {
		if !sw.IsExternal {
			continue
		}
		rawRoot := softwareExternalRoot(sw)
		if rawRoot == "" {
			continue
		}
		clean := filepath.Clean(rawRoot)
		key := normalizePathKey(clean)
		if idx, exists := idxByKey[key]; exists {
			opts[idx].count++
			continue
		}
		base := filepath.Base(clean)
		if base == "" || base == "." || base == string(filepath.Separator) {
			base = clean
		}
		idxByKey[key] = len(opts)
		opts = append(opts, externalFolderOption{
			key:   key,
			path:  clean,
			label: base,
			count: 1,
		})
	}
	if len(opts) == 0 {
		return nil
	}

	// 若多个不同路径的外部文件夹同名，追加父目录名进行消歧
	baseCount := make(map[string]int, len(opts))
	for _, opt := range opts {
		baseCount[strings.ToLower(opt.label)]++
	}
	for i := range opts {
		if baseCount[strings.ToLower(opts[i].label)] > 1 {
			parent := filepath.Base(filepath.Dir(opts[i].path))
			if parent != "" && parent != "." && parent != string(filepath.Separator) {
				opts[i].label = fmt.Sprintf("%s (%s)", opts[i].label, parent)
			} else {
				opts[i].label = opts[i].path
			}
		}
	}

	sort.Slice(opts, func(i, j int) bool {
		li := strings.ToLower(opts[i].label)
		lj := strings.ToLower(opts[j].label)
		if li != lj {
			return li < lj
		}
		return opts[i].key < opts[j].key
	})
	return opts
}

func (a *App) homeFilterBar() {
	p := palette()
	tr := a.tr()

	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
		// 搜索框独立挂载，输入时不重建不失焦
		var sfEl ui.Element
		ui.SearchField(a.searchQuery).
			Placeholder(tr.HomeSearchPlaceholder).Key("home-search").
			Label(tr.HomeSearchPlaceholder).Style(style.Width(240)).Ref(&sfEl)
		ui.Watch(a.homeFocusSearchSeq.Get, func(v, _ uint64) {
			if v > 0 {
				sfEl.Focus()
			}
		})

		ui.Spacer()

		// 筛选胶囊栏（随 homeRev 动态刷新计数和选中态）
		ui.Dynamic(func() {
			_ = a.homeRev.Get()
			normalCount, externalCount := 0, 0
			for _, sw := range a.managed {
				if sw.IsExternal {
					externalCount++
				} else {
					normalCount++
				}
			}
			extFolders := collectExternalFolderOptions(a.managed)
			var activeFolder *externalFolderOption
			curExtRoot := a.homeExternalRoot
			if curExtRoot != "" {
				for i := range extFolders {
					if extFolders[i].key == curExtRoot {
						activeFolder = &extFolders[i]
						break
					}
				}
				if activeFolder == nil {
					curExtRoot = ""
					a.homeExternalRoot = ""
				}
			}
			curFilter := a.homeFilter
			if curFilter == "" || (curFilter == homeFilterExternal && externalCount == 0) {
				curFilter = homeFilterAll
				curExtRoot = ""
				a.homeFilter = homeFilterAll
				a.homeExternalRoot = ""
			}

			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				filterChip("home-filter-all", tr.FilterAll, len(a.managed)+len(a.unmanaged), curFilter == homeFilterAll).OnClick(func() {
					a.homeFilter = homeFilterAll
					a.homeExternalRoot = ""
					a.bumpHome()
				})
				filterChip("home-filter-managed", tr.FilterManaged, normalCount, curFilter == homeFilterManaged).OnClick(func() {
					a.homeFilter = homeFilterManaged
					a.homeExternalRoot = ""
					a.bumpHome()
				})
				if externalCount > 0 {
					isExternalActive := curFilter == homeFilterExternal
					chipLabel := tr.FilterExternal
					chipCount := externalCount
					chipTip := tr.FilterExternalFolderAllTip
					if isExternalActive && activeFolder != nil {
						chipLabel = activeFolder.label
						chipCount = activeFolder.count
						chipTip = i18n.Fmt(tr.FilterExternalFolderTipFmt, activeFolder.path)
					}
					var btnStateAttr style.Attr
					if isExternalActive {
						btnStateAttr = style.Of(style.Background(p.accentTint), style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.42)))
					} else {
						btnStateAttr = style.Of(
							style.Background(p.card),
							style.BorderWidth(1),
							style.BorderColor(p.cardBorder),
							style.Hover(style.Background(style.Palette.SurfaceHover)),
						)
					}
					btn := ui.ButtonBase().Key("home-filter-external").Group().
						Style(style.Height(28), style.Padding(0, 10), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Gap(5), style.Cursor(style.CursorPointer), btnStateAttr).
						Label(chipLabel).Tooltip(chipTip)
					btn.Children(func() {
						fgAttr := style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
						if isExternalActive {
							fgAttr = style.TextColor(style.Palette.Accent)
						}
						if isExternalActive && activeFolder != nil {
							ui.Icon(iconFolder).Style(style.FontSize(13), fgAttr)
						}
						if isExternalActive {
							ui.Text(chipLabel).Style(style.FontSize(12), style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold), style.SingleLine(true))
						} else {
							ui.Text(chipLabel).Style(style.FontSize(12), fgAttr, style.SingleLine(true))
						}
						badgeBg := p.subtleBg
						badgeFg := style.Palette.TextMuted
						if isExternalActive {
							badgeBg = style.Palette.Accent.Alpha(0.18)
							badgeFg = style.Palette.Accent
						}
						ui.Row().Style(style.Padding(0, 6), style.Radius(999), style.Background(badgeBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Textf("%d", chipCount).Style(style.FontSize(11), style.TextColor(badgeFg), style.SingleLine(true))
						})
						ui.Icon(iconDown).Style(style.FontSize(12), fgAttr)
					})
					foldersCopy := slices.Clone(extFolders)
					extCountCopy := externalCount
					btn.PopoverMenuButton(func(m *ui.Menu) {
						allLabel := fmt.Sprintf("%s (%d)", tr.FilterAllExternalFolders, extCountCopy)
						m.Item(allLabel).Icon(menuIconFolder).
							Radio(a.homeFilter == homeFilterExternal && a.homeExternalRoot == "").
							OnClick(func() {
								a.homeFilter = homeFilterExternal
								a.homeExternalRoot = ""
								a.bumpHome()
							})
						if len(foldersCopy) > 0 {
							m.Separator()
							for _, opt := range foldersCopy {
								optCopy := opt
								itemLabel := fmt.Sprintf("%s (%d)", optCopy.label, optCopy.count)
								m.Item(itemLabel).Subtitle(optCopy.path).
									Radio(a.homeFilter == homeFilterExternal && a.homeExternalRoot == optCopy.key).
									OnClick(func() {
										a.homeFilter = homeFilterExternal
										a.homeExternalRoot = optCopy.key
										a.bumpHome()
									})
							}
						}
					}, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
					})
				}
				if len(a.unmanaged) > 0 {
					filterChip("home-filter-unmanaged", tr.FilterUnmanaged, len(a.unmanaged), curFilter == homeFilterUnmanaged).OnClick(func() {
						a.homeFilter = homeFilterUnmanaged
						a.homeExternalRoot = ""
						a.bumpHome()
					})
				}
				if allTags := a.collectAllHomeTags(); len(allTags) > 0 {
					tagBtnLabel := tr.HomeAllTags
					if a.homeTagFilter != "" {
						tagBtnLabel = i18n.Fmt(tr.HomeTagFilterFmt, a.homeTagFilter)
					}
					tagsCopy := allTags
					ui.PopoverMenuButton(tagBtnLabel, func(m *ui.Menu) {
						m.Item(tr.HomeAllTags).Radio(a.homeTagFilter == "").OnClick(func() {
							a.homeTagFilter = ""
							a.bumpHome()
						})
						m.Separator()
						for _, tg := range tagsCopy {
							tgCopy := tg
							m.Item(tgCopy).Radio(strings.EqualFold(a.homeTagFilter, tgCopy)).OnClick(func() {
								a.homeTagFilter = tgCopy
								a.bumpHome()
							})
						}
					}, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
					})
				}
				sortLabel := tr.HomeSortDefault
				switch a.homeSort {
				case homeSortRecent:
					sortLabel = tr.HomeSortRecent
				case homeSortFrequent:
					sortLabel = tr.HomeSortFrequent
				case homeSortName:
					sortLabel = tr.HomeSortName
				}
				ui.PopoverMenuButton(sortLabel, func(m *ui.Menu) {
					m.Item(tr.HomeSortDefault).Radio(a.homeSort == "" || a.homeSort == homeSortDefault).OnClick(func() {
						a.homeSort = homeSortDefault
						a.bumpHome()
					})
					m.Item(tr.HomeSortRecent).Radio(a.homeSort == homeSortRecent).OnClick(func() {
						a.homeSort = homeSortRecent
						a.bumpHome()
					})
					m.Item(tr.HomeSortFrequent).Radio(a.homeSort == homeSortFrequent).OnClick(func() {
						a.homeSort = homeSortFrequent
						a.bumpHome()
					})
					m.Item(tr.HomeSortName).Radio(a.homeSort == homeSortName).OnClick(func() {
						a.homeSort = homeSortName
						a.bumpHome()
					})
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
				})
			})
		})
	})
}

func (a *App) visibleHomeItems() (managed, unmanaged []model.Software) {
	switch a.homeFilter {
	case homeFilterManaged:
		var normal []model.Software
		for _, sw := range a.managed {
			if !sw.IsExternal {
				normal = append(normal, sw)
			}
		}
		managed = a.sortHomeSoftware(a.filteredSoftware(normal))
	case homeFilterExternal:
		var ext []model.Software
		for _, sw := range a.managed {
			if !sw.IsExternal {
				continue
			}
			if a.homeExternalRoot != "" && normalizePathKey(softwareExternalRoot(sw)) != a.homeExternalRoot {
				continue
			}
			ext = append(ext, sw)
		}
		managed = a.sortHomeSoftware(a.filteredSoftware(ext))
	case homeFilterUnmanaged:
		unmanaged = a.filteredSoftware(a.unmanaged)
	default:
		managed = a.sortHomeSoftware(a.filteredSoftware(a.managed))
		unmanaged = a.filteredSoftware(a.unmanaged)
	}
	return managed, unmanaged
}

func (a *App) homeBatchBar() {
	p := palette()
	tr := a.tr()

	ui.Dynamic(func() {
		_ = a.homeRev.Get()
		_ = a.homeBatchSelRev.Get()
		_ = a.searchQuery.Get()
		_ = a.launcherRev.Get()

		visibleManaged, _ := a.visibleHomeItems()
		selectedItems := a.selectedHomeSoftware()
		selectedCount := len(selectedItems)

		ui.Row().Key("home-batch-bar").Style(
			style.Padding(10, 14), style.Radius(10), style.Background(p.accentTint),
			style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.32)),
			style.Gap(8), style.Align(style.Center), style.Wrap(true),
		).Children(func() {
			ui.Icon(iconCheckSquare).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
			ui.Text(i18n.Fmt(tr.BatchSelectedCountFmt, selectedCount)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))

			ui.Button(tr.BatchSelectVisible).Key("home-batch-sel-visible").
				Disabled(len(visibleManaged) == 0).OnClick(func() {
				if a.homeBatchSelected == nil {
					a.homeBatchSelected = make(map[string]bool)
				}
				for _, sw := range visibleManaged {
					a.homeBatchSelected[sw.ID] = true
				}
				bumpSig(a.homeBatchSelRev)
			})
			ui.Button(tr.BatchInvertSelection).Key("home-batch-invert").
				Disabled(len(visibleManaged) == 0).OnClick(func() {
				if a.homeBatchSelected == nil {
					a.homeBatchSelected = make(map[string]bool)
				}
				for _, sw := range visibleManaged {
					if a.homeBatchSelected[sw.ID] {
						delete(a.homeBatchSelected, sw.ID)
					} else {
						a.homeBatchSelected[sw.ID] = true
					}
				}
				bumpSig(a.homeBatchSelRev)
			})
			ui.Button(tr.BatchClearSelection).Key("home-batch-clear").
				Disabled(selectedCount == 0).OnClick(func() {
				a.homeBatchSelected = make(map[string]bool)
				bumpSig(a.homeBatchSelRev)
			})

			ui.Spacer()

			selectedIDs := make([]string, len(selectedItems))
			for i, sw := range selectedItems {
				selectedIDs[i] = sw.ID
			}

			// 启动器批量操作菜单（移至分组 / 新建分组 / 显示 / 隐藏）
			launcherBtn := ui.Button("").Key("home-batch-launcher").Disabled(selectedCount == 0).Children(func() {
				ui.Icon(iconTiles).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
				ui.Text(tr.BatchLauncherActions).Style(style.SingleLine(true))
				ui.Icon(iconDown).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			if selectedCount > 0 {
				idsCopy := slices.Clone(selectedIDs)
				layoutCopy := a.reconciledLauncherLayout()
				launcherBtn.PopoverMenuButton(func(m *ui.Menu) {
					m.Submenu(tr.BatchMoveToGroup, func(sub *ui.Menu) {
						for _, g := range layoutCopy.Groups {
							gid := g.ID
							gName := a.groupDisplayName(g, tr)
							sub.Item(gName).Icon(menuIconFolder).OnClick(func() {
								a.runHomeBatchPlaceInGroup(idsCopy, gid, gName)
							})
						}
						sub.Separator()
						sub.Item(tr.BatchNewGroupAndMove).Icon(menuIconPlus).OnClick(func() {
							a.openBatchNewGroupModal("home", idsCopy)
						})
					}).Icon(menuIconFolder)
					m.Separator()
					m.Item(tr.BatchShowInLauncher).Icon(menuIconEye).OnClick(func() {
						a.runHomeBatchSetLauncherVisible(idsCopy, true)
					})
					m.Item(tr.BatchHideInLauncher).Icon(menuIconEyeOff).OnClick(func() {
						a.runHomeBatchSetLauncherVisible(idsCopy, false)
					})
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
				})
			}

			ui.Button("").Key("home-batch-startmenu").Disabled(selectedCount == 0).Children(func() {
				ui.Icon(iconPin).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
				ui.Text(tr.BatchAddToStartMenu).Style(style.SingleLine(true))
			}).OnClick(func() {
				a.runBatchAddToStartMenu(selectedItems)
			})

			ui.Button("").Key("home-batch-delete").Disabled(selectedCount == 0).
				Style(style.TextColor(style.Palette.Danger)).Children(func() {
				ui.Icon(iconTrash).Style(style.FontSize(14), style.TextColor(style.Palette.Danger))
				ui.Text(tr.BatchDeleteBtn).Style(style.TextColor(style.Palette.Danger), style.SingleLine(true))
			}).OnClick(func() {
				a.openBatchDeleteModal(selectedItems)
			})
		})
	})
}

type homeListEntry struct {
	key         string
	isHeader    bool
	headerCount int
	sw          model.Software
	batchMode   bool
}

func (a *App) homeListContentView() {
	tr := a.tr()

	list := ui.List(func() []homeListEntry {
		_ = a.homeRev.Get()
		_ = a.searchQuery.Get()
		managed, unmanaged := a.visibleHomeItems()
		total := len(managed) + len(unmanaged)
		if len(unmanaged) > 0 {
			total++
		}
		entries := make([]homeListEntry, 0, total)
		batch := a.homeBatchMode
		for i := range managed {
			entries = append(entries, homeListEntry{
				key:       "m-" + managed[i].ID,
				sw:        managed[i],
				batchMode: batch,
			})
		}
		if len(unmanaged) > 0 {
			entries = append(entries, homeListEntry{
				key:         "hdr-unmanaged",
				isHeader:    true,
				headerCount: len(unmanaged),
			})
			for i := range unmanaged {
				entries = append(entries, homeListEntry{
					key:       "u-" + unmanaged[i].ID,
					sw:        unmanaged[i],
					batchMode: batch,
				})
			}
		}
		return entries
	}, func(it homeListEntry) string {
		return it.key
	}, func(it homeListEntry, _ ui.ListRow) {
		if it.isHeader {
			ui.Row().Style(style.Padding(12, 4, 2, 4)).Children(func() {
				sectionTitleRow(iconFolder, tr.HomeUnmanagedFolders, it.headerCount)
			})
			return
		}
		a.softwareListRow(it.sw, it.batchMode)
	})
	list.EstimatedRowHeight(74).
		Overscan(3).
		RowStyle(style.Of(style.Padding(0, 4, 8, 0), style.Background(style.Transparent))).
		Style(style.Grow(1), style.MinHeight(0)).
		Key("home-list-scroll").
		TrackScroll(a.homeScrollState)
}

func (a *App) homeReorderListView() {
	p := palette()
	tr := a.tr()

	ui.List(func() []model.Software {
		_ = a.homeRev.Get()
		return a.managed
	}, func(sw model.Software) string {
		return sw.ID
	}, func(sw model.Software, r ui.ListRow) {
		ui.Row().Key(sw.ID).Style(
			style.Padding(10, 14), style.Margin(0, 4, 6, 0), style.Radius(10),
			style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: p.shadow}),
			style.Gap(12), style.Align(style.Center),
		).Children(func() {
			ui.Icon(iconGrip).Style(style.FontSize(16), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Width(36), style.Height(36), style.Radius(9), style.Background(p.subtleBg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				a.renderSoftwareIcon(sw, 26)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(func() string {
					return a.trackedDisplayNameFor(sw)
				}).Style(style.FontSize(14), style.FontWeight(style.Bold), style.SingleLine(true))
				ui.Text(sw.InstallPath).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).TruncateMiddle()
			})
			btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
			ui.ButtonBase().Key("up-"+sw.ID).Group().
				Style(style.Width(30), style.Height(30), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), btnAttr).
				Disabled(func() bool { return r.Index() <= 0 }).
				Label(tr.HomeMoveUp).Tooltip(tr.HomeMoveUp).
				OnClick(func() {
					idx := r.Index()
					if idx > 0 && idx < len(a.managed) {
						a.managed[idx-1], a.managed[idx] = a.managed[idx], a.managed[idx-1]
						a.bumpHome()
					}
				}).Children(func() {
				ui.Icon(iconUp).Style(style.FontSize(15), iconAttr)
			})
			ui.ButtonBase().Key("down-"+sw.ID).Group().
				Style(style.Width(30), style.Height(30), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), btnAttr).
				Disabled(func() bool {
					_ = a.homeRev.Get()
					return r.Index() >= len(a.managed)-1
				}).
				Label(tr.HomeMoveDown).Tooltip(tr.HomeMoveDown).
				OnClick(func() {
					idx := r.Index()
					if idx >= 0 && idx < len(a.managed)-1 {
						a.managed[idx+1], a.managed[idx] = a.managed[idx], a.managed[idx+1]
						a.bumpHome()
					}
				}).Children(func() {
				ui.Icon(iconDown).Style(style.FontSize(15), iconAttr)
			})
		})
	}).RowLabel(func(sw model.Software) string {
		return a.displayNameFor(sw)
	}).EstimatedRowHeight(64).Reorder(func(rows []int, to int) {
		a.managed = reorderSlice(a.managed, rows, to)
		a.bumpHome()
	}).Style(style.Grow(1), style.MinHeight(0)).Key("home-reorder-list")
}

type homeGridRow struct {
	key         string
	isHeader    bool
	headerCount int
	items       []model.Software
	batchMode   bool
}

func (a *App) homeGridContentView() {
	c := ui.Current()
	sizeR := c.Size()
	tr := a.tr()

	const cardW = float32(176)
	const cardGap = float32(14)

	colsMemo := ui.NewMemo(func() int {
		winW := sizeR.Get().Width
		sideW := float32(204)
		if !a.sidebarOpen.Get() {
			sideW = 56
		}
		availW := winW - sideW - 56
		if availW <= cardW {
			return 1
		}
		cols := int((availW + cardGap) / (cardW + cardGap))
		if cols < 1 {
			cols = 1
		}
		return cols
	})

	gridList := ui.List(func() []homeGridRow {
		_ = a.homeRev.Get()
		_ = a.searchQuery.Get()
		cols := colsMemo.Get()
		managed, unmanaged := a.visibleHomeItems()
		batch := a.homeBatchMode

		mRows := (len(managed) + cols - 1) / cols
		uRows := (len(unmanaged) + cols - 1) / cols
		total := mRows + uRows
		if len(unmanaged) > 0 {
			total++
		}
		rows := make([]homeGridRow, 0, total)
		for i := 0; i < len(managed); i += cols {
			end := min(i+cols, len(managed))
			rows = append(rows, homeGridRow{
				key:       fmt.Sprintf("gm-%d-%d", cols, i),
				items:     managed[i:end],
				batchMode: batch,
			})
		}
		if len(unmanaged) > 0 {
			rows = append(rows, homeGridRow{
				key:         "hdr-grid-unmanaged",
				isHeader:    true,
				headerCount: len(unmanaged),
			})
			for i := 0; i < len(unmanaged); i += cols {
				end := min(i+cols, len(unmanaged))
				rows = append(rows, homeGridRow{
					key:       fmt.Sprintf("gu-%d-%d", cols, i),
					items:     unmanaged[i:end],
					batchMode: batch,
				})
			}
		}
		return rows
	}, func(r homeGridRow) string {
		return r.key
	}, func(r homeGridRow, _ ui.ListRow) {
		if r.isHeader {
			ui.Row().Style(style.Padding(4, 2, 0, 2)).Children(func() {
				sectionTitleRow(iconFolder, tr.HomeUnmanagedFolders, r.headerCount)
			})
			return
		}
		ui.Row().Style(style.Gap(cardGap)).Children(func() {
			for i := range r.items {
				a.softwareGridCard(r.items[i], r.batchMode)
			}
		})
	})
	gridList.EstimatedRowHeight(188).
		Overscan(2).
		RowStyle(style.Of(style.Padding(0, 4, 14, 0), style.Background(style.Transparent))).
		Style(style.Grow(1), style.MinHeight(0)).
		Key("home-grid-scroll").
		TrackScroll(a.homeScrollState)
}

func (a *App) softwareListRow(sw model.Software, batchMode bool) {
	p := palette()
	tr := a.tr()

	var subtitle string
	var statusBadge string
	titleColor := style.Palette.Text
	iconBoxBg := p.subtleBg

	switch sw.Status {
	case model.StatusManaged:
		if isExternalPathMissing(sw) {
			subtitle = tr.HomeExternalPathMissing
			statusBadge = tr.HomeExternalPathMissing
			titleColor = style.Palette.Warning
			iconBoxBg = p.warningTint
		} else if !sw.InstallExists {
			subtitle = tr.HomeSoftwareDirDeleted
			statusBadge = tr.HomeSoftwareDirDeleted
			titleColor = style.Palette.Warning
			iconBoxBg = p.warningTint
		} else if a.homeLoaded && isManagedExecutableMissing(sw) {
			subtitle = tr.HomeExecutableMissing
			statusBadge = tr.HomeExecutableMissing
			titleColor = style.Palette.Warning
			iconBoxBg = p.warningTint
		} else {
			subtitle = filepath.Base(sw.ExecutablePath)
		}
	case model.StatusUnknownInstall:
		subtitle = tr.HomeUnknownFolder
		statusBadge = tr.HomeUnknownFolder
		titleColor = style.Palette.Warning
		iconBoxBg = p.warningTint
	case model.StatusUnknownArchive:
		subtitle = tr.HomeUnknownArchiveFile
		statusBadge = tr.HomeUnknownArchiveFile
		titleColor = style.Palette.Warning
		iconBoxBg = p.warningTint
	}

	inBatch := batchMode && sw.Status == model.StatusManaged
	swID := sw.ID

	defaultStateAttr := style.Of(
		style.Background(p.card),
		style.BorderWidth(1),
		style.BorderColor(p.cardBorder),
		style.Hover(style.Background(p.cardHover), style.BorderColor(p.borderStrong)),
	)
	checkedStateAttr := style.Of(
		style.Background(p.accentTint),
		style.BorderWidth(1.5),
		style.BorderColor(style.Palette.Accent),
	)

	var rowStateAttr style.Attr
	if inBatch {
		rowStateAttr = style.Dynamic(func() style.Attr {
			_ = a.homeBatchSelRev.Get()
			if a.homeBatchSelected[swID] {
				return checkedStateAttr
			}
			return defaultStateAttr
		})
	} else {
		rowStateAttr = defaultStateAttr
	}

	row := ui.Row().Key("row-"+sw.ID).Style(
		style.Padding(12, 16), style.Radius(11),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: p.shadow}),
		style.Gap(14), style.Align(style.Center),
		rowStateAttr,
	)

	// 非批量模式提供右键菜单
	if !inBatch {
		swCopy := sw
		row.PopoverMenu(func(m *ui.Menu) {
			a.buildSoftwareContextMenu(m, swCopy)
		})
	}

	row.Children(func() {
		if inBatch {
			cbSig := ui.NewSignal(a.homeBatchSelected[swID])
			ui.Watch(a.homeBatchSelRev.Get, func(_, _ uint64) {
				cbSig.Set(a.homeBatchSelected[swID])
			})
			ui.Checkbox(cbSig, "").Key("home-batch-cb-" + sw.ID).OnChange(func() {
				if a.homeBatchSelected == nil {
					a.homeBatchSelected = make(map[string]bool)
				}
				if cbSig.Peek() {
					a.homeBatchSelected[swID] = true
				} else {
					delete(a.homeBatchSelected, swID)
				}
				bumpSig(a.homeBatchSelRev)
			})
		}

		// 左侧可点击启动/勾选区
		launchArea := ui.Row().Key("launch-"+sw.ID).
			Style(style.Grow(1), style.MinWidth(0), style.Gap(14), style.Align(style.Center), style.Cursor(style.CursorPointer)).
			OnClick(func() {
				if sw.Status != model.StatusManaged {
					return
				}
				if inBatch {
					if a.homeBatchSelected == nil {
						a.homeBatchSelected = make(map[string]bool)
					}
					if a.homeBatchSelected[swID] {
						delete(a.homeBatchSelected, swID)
					} else {
						a.homeBatchSelected[swID] = true
					}
					bumpSig(a.homeBatchSelRev)
				} else {
					a.launchSoftware(sw, "")
				}
			})
		launchArea.Children(func() {
			ui.Box().Style(style.Width(42), style.Height(42), style.Radius(10), style.Background(iconBoxBg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				a.renderSoftwareIcon(sw, 30)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Row().Style(style.Gap(8), style.MinWidth(0), style.Align(style.Center)).Children(func() {
					ui.Text(func() string {
						return a.trackedDisplayNameFor(sw)
					}).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(titleColor), style.SingleLine(true), style.MinWidth(0))

					ui.Dynamic(func() {
						ver := a.trackedVersionFor(sw)
						verLabel := formatVersionBadge(ver)
						if verLabel != "" {
							versionPillBadge(verLabel, i18n.Fmt(tr.HomeVersionTooltipFmt, ver))
						}
					})
					if statusBadge != "" {
						pillBadge(statusBadge, p.warningTint, style.Palette.Warning)
					}
					for i, tg := range sw.Tags {
						if i >= 3 {
							break
						}
						pillBadge("#"+tg, p.subtleBg, style.Palette.TextMuted)
					}
					if sw.Status == model.StatusManaged {
						if sw.IsExternal {
							pillBadgeWithTip(tr.HomeExternalBadge, p.accentTint, style.Palette.Accent, externalTooltip(sw, tr))
						} else {
							ui.Row().Style(style.Gap(4), style.NoShrink(true), style.Align(style.Center)).Children(func() {
								archColor := style.Palette.Danger
								archTip := tr.TileArchiveNotExists
								if sw.ArchiveExists {
									archColor = style.Palette.Success
									archTip = tr.TileArchiveExists
								}
								statusPill(iconArchive, archColor, archTip)

								bakColor := style.Palette.TextMuted
								bakTip := tr.TileBackupNotDetected
								if sw.IsBackupArchive {
									bakColor = style.Palette.Accent
									bakTip = tr.TileBackupDetected
								}
								statusPill(iconRestore, bakColor, bakTip)
							})
						}
					}
					if sw.RunAsAdmin {
						statusPill(iconAdminShield, style.Palette.Warning, tr.TileRunAsAdminTip)
					}
					if len(sw.PathEntries) > 0 {
						pillBadgeWithTip(tr.TilePathBadge, p.successTint, style.Palette.Success,
							i18n.Fmt(tr.TilePathTooltipFmt, strings.Join(sw.PathEntries, "\n")))
					}
					if strings.TrimSpace(sw.LaunchArgs) != "" || len(sw.AltLaunchArgs) > 0 {
						tip := formatLaunchArgsBadgeTip(sw, tr)
						pillBadgeWithTip(tr.TileArgsBadge, p.accentTint, style.Palette.Accent, tip)
					}
					if sw.PortableData {
						pdDir := a.softwareSvc.ResolvePortableDataDir(sw)
						pillBadgeWithTip(tr.TilePortableBadge, p.successTint, style.Palette.Success,
							i18n.Fmt(tr.TilePortableTooltipFmt, pdDir))
					}
					if len(sw.LaunchEnv) > 0 {
						pillBadgeWithTip(tr.TileEnvBadge, p.accentTint, style.Palette.Accent,
							winutil.FormatEnvText(sw.LaunchEnv))
					}
				})
				ui.Row().Style(style.Gap(6), style.MinWidth(0), style.Align(style.Center)).Children(func() {
					ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
					if sw.InstallPath != "" {
						ui.Text("·").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
						ui.Text(sw.InstallPath).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).TruncateMiddle()
					}
				})
			})
		})

		if inBatch {
			return
		}

		// 右侧快捷操作
		ui.Row().Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center)).Children(func() {
			canRehost := (sw.Status == model.StatusUnknownInstall ||
				(sw.Status == model.StatusManaged && !sw.InstallExists)) &&
				(sw.ArchiveExists || sw.IsBackupArchive)

			if sw.Status == model.StatusManaged {
				// 备选程序启动按钮（仅订阅当前软件目录的局部扫描信号）
				ui.Dynamic(func() {
					var alternatives []string
					altLoading := false
					if sw.InstallExists {
						if alt := a.trackAltExecutables(sw.InstallPath); alt != nil {
							altLoading = alt.loading
							for _, ap := range alt.paths {
								if sw.ExecutablePath == "" || !winutil.SamePath(ap, sw.ExecutablePath) {
									alternatives = append(alternatives, ap)
								}
							}
						}
					}
					hasPresets := sw.InstallExists && sw.ExecutablePath != "" && len(sw.LaunchPresets) > 0
					if altLoading {
						ui.Box().Style(style.Width(30), style.Height(30), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Spinner().Style(style.Width(14), style.Height(14))
						})
					} else if len(alternatives) > 0 || hasPresets {
						altBtn := iconButton("alt-"+sw.ID, iconTerminal, tr.TileLaunchOther, false, false, nil)
						altsCopy := slices.Clone(alternatives)
						presetsCopy := slices.Clone(sw.LaunchPresets)
						swCopy := sw
						altBtn.PopoverMenuButton(func(m *ui.Menu) {
							a.populateLaunchOtherMenu(m, swCopy, presetsCopy, altsCopy)
						}, ui.PopoverMenuButtonOptions{
							Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
						})
					} else {
						ui.Box().Style(style.Width(30), style.Height(30))
					}
				})
			}

			if canRehost {
				green := style.Palette.Success
				iconButton("rehost-"+sw.ID, iconRefresh, tr.HomeRehost, false, false, &green).OnClick(func() {
					a.startRehostSoftware(sw)
				})
			}

			if sw.Status == model.StatusManaged {
				iconButton("sw-set-"+sw.ID, iconSliders, tr.TileSoftwareSettings, false, false, nil).OnClick(func() {
					a.openSoftwareSettingsModal(sw)
				})
			}

			// 快捷更多菜单按钮
			rowMoreBtn := iconButton("row-more-"+sw.ID, iconMore, tr.HomeMoreActions, false, false, nil)
			swCopy := sw
			rowMoreBtn.PopoverMenuButton(func(m *ui.Menu) {
				a.buildSoftwareContextMenu(m, swCopy)
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		})
	})
}

func (a *App) softwareGridCard(sw model.Software, batchMode bool) {
	p := palette()
	tr := a.tr()

	titleColor := style.Palette.Text
	iconMedBg := p.subtleBg
	var badgeText string
	if sw.Status == model.StatusManaged && isExternalPathMissing(sw) {
		titleColor = style.Palette.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeExternalPathMissing
	} else if sw.Status == model.StatusManaged && !sw.InstallExists {
		titleColor = style.Palette.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeSoftwareDirDeleted
	} else if sw.Status == model.StatusManaged && a.homeLoaded && isManagedExecutableMissing(sw) {
		titleColor = style.Palette.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeExecutableMissing
	} else if sw.Status == model.StatusUnknownInstall {
		titleColor = style.Palette.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeUnknownFolder
	}

	inBatch := batchMode && sw.Status == model.StatusManaged
	swID := sw.ID

	defaultCardAttr := style.Of(
		style.Background(p.card),
		style.BorderWidth(1),
		style.BorderColor(p.cardBorder),
		style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.shadow}),
		style.Hover(
			style.Background(p.cardHover),
			style.BorderColor(style.Palette.Accent.Alpha(0.55)),
			style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: p.shadowHover}),
		),
	)
	checkedCardAttr := style.Of(
		style.Background(p.accentTint),
		style.BorderWidth(1.5),
		style.BorderColor(style.Palette.Accent),
		style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: p.shadowHover}),
	)

	var cardStateAttr style.Attr
	if inBatch {
		cardStateAttr = style.Dynamic(func() style.Attr {
			_ = a.homeBatchSelRev.Get()
			if a.homeBatchSelected[swID] {
				return checkedCardAttr
			}
			return defaultCardAttr
		})
	} else {
		cardStateAttr = defaultCardAttr
	}

	card := ui.Column().Key("grid-"+sw.ID).Group().
		Style(
			style.Width(176), style.Height(174),
			style.Padding(14, 14), style.Radius(12),
			style.Align(style.Center), style.Justify(style.Center), style.Gap(8),
			style.Overflow(style.Clip), style.Cursor(style.CursorPointer),
			cardStateAttr,
		).
		OnClick(func() {
			if sw.Status != model.StatusManaged {
				return
			}
			if inBatch {
				if a.homeBatchSelected == nil {
					a.homeBatchSelected = make(map[string]bool)
				}
				if a.homeBatchSelected[swID] {
					delete(a.homeBatchSelected, swID)
				} else {
					a.homeBatchSelected[swID] = true
				}
				bumpSig(a.homeBatchSelRev)
			} else {
				a.launchSoftware(sw, "")
			}
		})

	if !inBatch {
		swCopy := sw
		card.PopoverMenu(func(m *ui.Menu) {
			a.buildSoftwareContextMenu(m, swCopy)
		})
	}
	card.Children(func() {
		if inBatch {
			ui.Dynamic(func() {
				_ = a.homeBatchSelRev.Get()
				if a.homeBatchSelected[swID] {
					ui.Box().Key("home-grid-batch-mark-"+swID).Style(
						style.Width(20), style.Height(20), style.Radius(10),
						style.Position(style.Absolute), style.Top(8), style.Left(8),
						style.Align(style.Center), style.Justify(style.Center),
						style.Background(style.Palette.Accent),
					).PassThrough(true).Children(func() {
						ui.Icon(iconCheck).Style(style.FontSize(12), style.TextColor(style.Hex("#ffffff")))
					})
				} else {
					ui.Box().Key("home-grid-batch-mark-"+swID).Style(
						style.Width(20), style.Height(20), style.Radius(10),
						style.Position(style.Absolute), style.Top(8), style.Left(8),
						style.Align(style.Center), style.Justify(style.Center),
						style.Background(p.card.Alpha(0.85)),
						style.BorderWidth(1.5), style.BorderColor(p.borderStrong),
					).PassThrough(true)
				}
			})
		}

		ui.Box().Style(style.Width(56), style.Height(56), style.Radius(14), style.Background(iconMedBg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			a.renderSoftwareIcon(sw, 40)
		})
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(2)).Children(func() {
			ui.Text(func() string {
				return a.trackedDisplayNameFor(sw)
			}).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(titleColor), style.TextAlign(style.Center), style.MaxLines(2), style.Width(style.Fill))

			if badgeText == "" {
				ui.Dynamic(func() {
					ver := a.trackedVersionFor(sw)
					verLabel := formatVersionBadge(ver)
					if verLabel != "" {
						ui.Text(verLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.TextAlign(style.Center), style.Width(style.Fill)).
							Tooltip(i18n.Fmt(tr.HomeVersionTooltipFmt, ver))
					}
				})
			}
		})
		if badgeText != "" {
			pillBadge(badgeText, p.warningTint, style.Palette.Warning)
		} else if sw.Status == model.StatusManaged {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				if sw.IsExternal {
					statusMiniPill(iconExternalLink, style.Palette.Accent, externalTooltip(sw, tr))
				} else {
					archColor := style.Palette.Danger
					archTip := tr.TileArchiveNotExists
					if sw.ArchiveExists {
						archColor = style.Palette.Success
						archTip = tr.TileArchiveExists
					}
					statusMiniPill(iconArchive, archColor, archTip)

					bakColor := style.Palette.TextMuted
					bakTip := tr.TileBackupNotDetected
					if sw.IsBackupArchive {
						bakColor = style.Palette.Accent
						bakTip = tr.TileBackupDetected
					}
					statusMiniPill(iconRestore, bakColor, bakTip)
				}

				if sw.RunAsAdmin {
					statusMiniPill(iconAdminShield, style.Palette.Warning, tr.TileRunAsAdminTip)
				}
				if sw.PortableData {
					pdDir := a.softwareSvc.ResolvePortableDataDir(sw)
					statusMiniPill(iconShield, style.Palette.Success, i18n.Fmt(tr.TilePortableTooltipFmt, pdDir))
				}
				if len(sw.PathEntries) > 0 {
					statusMiniPill(iconPathEnv, style.Palette.Success, i18n.Fmt(tr.TilePathTooltipFmt, strings.Join(sw.PathEntries, "\n")))
				}
			})
		}

		if !inBatch {
			// 右上角快捷更多按钮：常驻于树中以免弹出菜单时卸载锚点，悬停卡片时显现
			btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
			moreBtn := ui.ButtonBase().Key("grid-more-"+sw.ID).Style(
				style.Width(24), style.Height(24), style.Radius(6),
				style.Position(style.Absolute), style.Top(6), style.Right(6),
				style.Align(style.Center), style.Justify(style.Center),
				style.Opacity(0),
				style.GroupHover(style.Opacity(1)),
				style.Hover(style.Opacity(1)),
				style.Pressed(style.Opacity(1)),
				btnAttr,
			).Label(tr.HomeMoreActions).Tooltip(tr.HomeMoreActions)
			moreBtn.Children(func() {
				ui.Icon(iconMore).Style(style.FontSize(14), iconAttr)
			})
			swCopy := sw
			moreBtn.PopoverMenuButton(func(m *ui.Menu) {
				a.buildSoftwareContextMenu(m, swCopy)
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		}
	})
}

func statusMiniPill(ico *ui.SVG, color style.Color, tooltip string) {
	ui.Box().Style(
		style.Width(24), style.Height(18), style.Radius(5),
		style.Background(color.Alpha(0.12)), style.BorderWidth(1), style.BorderColor(color.Alpha(0.32)),
		style.Align(style.Center), style.Justify(style.Center),
	).Tooltip(tooltip).Children(func() {
		ui.Icon(ico).Style(style.FontSize(11), style.TextColor(color))
	})
}

func statusPill(ico *ui.SVG, color style.Color, tooltip string) {
	ui.Box().Style(
		style.Height(20), style.Padding(0, 6), style.Radius(5), style.NoShrink(true),
		style.Background(color.Alpha(0.12)), style.BorderWidth(1), style.BorderColor(color.Alpha(0.36)),
		style.Align(style.Center), style.Justify(style.Center),
	).Tooltip(tooltip).Children(func() {
		ui.Icon(ico).Style(style.FontSize(11), style.TextColor(color))
	})
}

func (a *App) buildSoftwareContextMenu(m *ui.Menu, sw model.Software) {
	tr := a.tr()
	swCopy := sw

	if swCopy.Status == model.StatusManaged && swCopy.InstallExists && swCopy.ExecutablePath != "" {
		m.Item(tr.Open).Icon(menuIconPlay).OnClick(func() {
			a.launchSoftware(swCopy, "")
		})
		m.Item(tr.TileRunAsAdmin).Icon(menuIconAdminShield).OnClick(func() {
			a.launchSoftwareAsAdmin(swCopy)
		})
		cachedAlts := a.cachedAltExecutables(swCopy)
		if len(swCopy.LaunchPresets) > 0 || len(cachedAlts) > 0 {
			presetsCopy := slices.Clone(swCopy.LaunchPresets)
			m.Submenu(tr.TileLaunchOther, func(sub *ui.Menu) {
				a.populateLaunchOtherMenu(sub, swCopy, presetsCopy, cachedAlts)
			}).Icon(menuIconTerminal)
		}
		m.Separator()
	}

	m.Item(tr.TileOpenFolder).Icon(menuIconFolder).Disabled(swCopy.InstallPath == "").OnClick(func() {
		a.openSoftwareInstallDir(swCopy)
	})
	if swCopy.Status == model.StatusManaged {
		renameLabel := tr.TileChangeFolder
		renameDisabled := !swCopy.InstallExists
		if swCopy.IsExternal {
			renameLabel = tr.TileRenameExternal
			renameDisabled = false
		}
		m.Item(renameLabel).Icon(menuIconEdit).Disabled(renameDisabled).OnClick(func() {
			a.openRenameFolderModal(swCopy)
		})
		m.Item(tr.TileAddToStartMenu).Icon(menuIconPin).Disabled(swCopy.ExecutablePath == "" || !swCopy.InstallExists).OnClick(func() {
			a.runAddToStartMenu(swCopy)
		})
		m.Item(tr.TileAddToDesktop).Icon(menuIconPin).Disabled(swCopy.ExecutablePath == "" || !swCopy.InstallExists).OnClick(func() {
			a.runAddToDesktop(swCopy)
		})
		if !swCopy.IsExternal && !swCopy.InstallExists && (swCopy.ArchiveExists || swCopy.IsBackupArchive) {
			m.Item(tr.HomeRehost).Icon(menuIconRefresh).OnClick(func() {
				a.startRehostSoftware(swCopy)
			})
		} else if swCopy.InstallExists {
			m.Item(tr.HomeChangeExecutable).Icon(menuIconMainExe).OnClick(func() {
				a.openChangeExecutableModal(swCopy)
			})
		}

		if !swCopy.IsExternal && strings.TrimSpace(swCopy.CatalogPackageID) != "" && a.catalogSvc != nil && a.setCatalogEnabled.Peek() {
			m.Item(tr.CatalogViewInCatalog).Icon(menuIconPackage).OnClick(func() {
				a.openSoftwareInCatalog(swCopy)
			})
		}

		m.Separator()
		m.Item(tr.TileMoreSoftwareSettings).Icon(menuIconSliders).OnClick(func() {
			a.openSoftwareSettingsModal(swCopy)
		})
	}
	m.Separator()
	delLabel := tr.Delete
	if swCopy.IsExternal {
		delLabel = tr.RemoveShortcut
	}
	m.Item(delLabel).Icon(menuIconTrash).Danger().OnClick(func() {
		a.openDeleteSoftwareModal(swCopy)
	})
}

// --- 主页动作方法 ---

func (a *App) startAddSoftwarePicker() {
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
		return
	}
	exts := append(slices.Clone(archive.PickerExtensions), a.settingsSvc.GetExecutableExtensions()...)
	win := a.win
	title := a.tr().Add

	a.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    title,
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Archives & Executables", Extensions: exts},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() {
			a.addFilesSequentially(paths)
		})
	})
}

func (a *App) handleDroppedPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	dropped := append([]string(nil), paths...)
	allowedExecs := a.settingsSvc.GetExecutableExtensions()

	a.runAsync(func() {
		// 仅在实验室开启软件库功能时，优先识别拖入的 CarryDock 清单（.cdpkg.json）、Scoop .json、SyMenu .sps 或离线软件库包
		if a.setCatalogEnabled.Peek() {
			for _, p := range dropped {
				det := catalog.DetectLocalFile(p)
				if det.Kind != catalog.DetectedNone {
					a.update(func() {
						a.applyDetectedCatalogFile(det)
					})
					return
				}
			}
		}

		var valid []string
		var dirs []string
		seen := make(map[string]bool)
		for _, p := range dropped {
			info, err := os.Stat(p)
			if err != nil {
				continue
			}
			key := strings.ToLower(filepath.Clean(p))
			if seen[key] {
				continue
			}
			if info.IsDir() {
				seen[key] = true
				dirs = append(dirs, p)
				continue
			}
			ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".")
			if archive.DetectFormat(p) != archive.FormatUnknown || slices.Contains(allowedExecs, ext) {
				seen[key] = true
				valid = append(valid, p)
			}
		}

		a.update(func() {
			if a.settingsSvc.GetInstallPath() == "" {
				a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
				return
			}
			if len(valid) > 0 {
				a.addFilesSequentially(valid)
				return
			}
			if len(dirs) > 0 {
				a.openExternalFolderScanModal(dirs[0])
				return
			}
			a.showInfo(a.tr().HomeUnrecognizedDropTitle, a.tr().HomeUnrecognizedDropMsg)
		})
	})
}

func (a *App) addFilesSequentially(paths []string) {
	if len(paths) == 0 {
		return
	}
	// 先处理首个文件（如遇多可执行文件/重复冲突将弹出交互弹窗）
	a.runAddFile(paths[0], false)
}

func (a *App) runAddFile(filePath string, fromArchiveManager bool) {
	a.busyMsg = a.tr().HomeProcessingFiles
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		res := a.softwareSvc.AddSoftwareFromFile(filePath)
		a.update(func() {
			a.busyOpen.Set(false)
			a.handleAddResult(res, fromArchiveManager)
		})
	})
}

func (a *App) handleAddResult(res software.AddResult, fromArchiveManager bool) {
	tr := a.tr()
	switch res.Type {
	case software.AddSuccess:
		a.toast(tr.Success, "")
		if fromArchiveManager {
			a.reloadArchives()
		} else {
			a.reloadHome()
		}
		if a.catalogSvc != nil && a.setCatalogEnabled.Peek() {
			a.reloadCatalog()
		}
	case software.AddNeedsSelection:
		if res.PendingAddition == nil {
			return
		}
		a.selectExeMode = "add"
		a.selectExePending = res.PendingAddition
		a.selectExePaths = res.PendingAddition.ExecutablePaths
		if len(a.selectExePaths) > 0 {
			a.selectExeChoice = a.selectExePaths[0]
		}
		a.selectExeOpen.Set(true)
		a.bumpModal()
	case software.AddDuplicate:
		if res.DuplicateInfo == nil {
			return
		}
		if res.DuplicateInfo.SourceType == software.SourceExecutable && res.DuplicateInfo.SourcePath != "" {
			delete(a.exeCache, strings.ToLower(filepath.Clean(res.DuplicateInfo.SourcePath)))
		}
		a.dupInfo.CleanupTempDir()
		a.dupInfo = res.DuplicateInfo
		if res.DuplicateInfo.IsVersionUpdate && !res.DuplicateInfo.TargetPathCollides {
			a.dupRename.Set(res.DuplicateInfo.IntendedName)
		} else {
			a.dupRename.Set(a.suggestAlternativeName(res.DuplicateInfo.IntendedName))
		}
		a.dupFromArchiveManager = fromArchiveManager
		a.dupModalOpen.Set(true)
		a.bumpModal()
	case software.AddError:
		if errors.Is(res.Err, software.ErrInstallPathNotConfigured) {
			a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
		} else if res.Err != nil {
			a.showInfo(tr.Error, res.Err.Error())
		}
	}
}

func (a *App) suggestAlternativeName(baseName string) string {
	tr := a.tr()
	if strings.TrimSpace(baseName) == "" {
		return fmt.Sprintf("%s%d", tr.HomeNewSoftware, time.Now().UnixMilli())
	}
	if !strings.HasSuffix(baseName, tr.HomeCopySuffix) {
		return baseName + tr.HomeCopySuffix
	}
	return fmt.Sprintf("%s_%d", baseName, time.Now().Unix()%10000)
}

func (a *App) startRehostSoftware(sw model.Software) {
	a.busyMsg = a.tr().HomeRestoring
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		res := a.softwareSvc.RehostSoftware(sw)
		a.update(func() {
			a.busyOpen.Set(false)
			switch res.Type {
			case software.AddSuccess:
				a.toast(a.tr().Success, sw.Name)
				a.reloadHome()
			case software.AddNeedsSelection:
				if res.PendingAddition != nil {
					a.selectExeMode = "rehost"
					a.selectExePending = res.PendingAddition
					a.selectExePaths = res.PendingAddition.ExecutablePaths
					if len(a.selectExePaths) > 0 {
						a.selectExeChoice = a.selectExePaths[0]
					}
					a.selectExeOpen.Set(true)
					a.bumpModal()
				}
			case software.AddError:
				if res.Err != nil {
					a.showInfo(a.tr().Error, res.Err.Error())
				}
			}
		})
	})
}

func (a *App) openChangeExecutableModal(sw model.Software) {
	execs := a.softwareSvc.FindExecutablesInDirectory(sw.InstallPath)
	if len(execs) <= 1 {
		a.showInfo(a.tr().HomeChangeExecutable, a.tr().HomeOnlyOneExecutableFound)
		return
	}
	a.selectExeMode = "change"
	a.selectExeTargetID = sw.ID
	a.selectExePaths = execs
	a.selectExeChoice = sw.ExecutablePath
	if a.selectExeChoice == "" {
		a.selectExeChoice = execs[0]
	}
	a.selectExeOpen.Set(true)
	a.bumpModal()
}

func (a *App) cachedAltExecutables(sw model.Software) []string {
	if !sw.InstallExists || sw.InstallPath == "" {
		return nil
	}
	alt := a.ensureAltExecutables(sw.InstallPath)
	if alt == nil || alt.loading {
		return nil
	}
	var out []string
	for _, p := range alt.paths {
		if sw.ExecutablePath == "" || !winutil.SamePath(p, sw.ExecutablePath) {
			out = append(out, p)
		}
	}
	return out
}

func (a *App) populateLaunchOtherMenu(m *ui.Menu, sw model.Software, presets []model.LaunchPreset, alternatives []string) {
	tr := a.tr()
	for _, preset := range presets {
		presetCopy := preset
		item := m.Item(presetCopy.Name).Icon(menuIconPlay).ID("preset:" + presetCopy.ID)
		var sub string
		if presetCopy.ExecutablePath != "" {
			sub = filepath.Base(presetCopy.ExecutablePath)
			if presetCopy.Args != "" {
				sub += " " + presetCopy.Args
			}
		} else if presetCopy.Args != "" {
			sub = presetCopy.Args
		} else {
			sub = tr.SwSetPresetNoArgs
		}
		item.Subtitle(sub)
		if presetCopy.Args != "" || presetCopy.ExecutablePath != "" {
			item.Tooltip(sub)
		}
		item.OnClick(func() {
			a.launchSoftwareWithPreset(sw, presetCopy)
		})
	}
	if len(presets) > 0 && len(alternatives) > 0 {
		m.Separator()
	}
	for _, altPath := range alternatives {
		altCopy := altPath
		item := m.Item(filepath.Base(altCopy)).Icon(menuIconTerminal).ID(altCopy)
		if altArgs := software.LookupAltLaunchArgs(sw, altCopy); altArgs != "" {
			item.Subtitle(altArgs).Tooltip(altArgs)
		}
		item.OnClick(func() {
			a.launchSoftware(sw, altCopy)
		})
	}
}

func (a *App) launchSoftware(sw model.Software, altExePath string) {
	target := sw.ExecutablePath
	args := sw.LaunchArgs
	if altExePath != "" {
		target = altExePath
		args = software.LookupAltLaunchArgs(sw, altExePath)
	}
	a.launchSoftwareWithArgs(sw, target, args, "")
}

func (a *App) launchSoftwareAsAdmin(sw model.Software) {
	swCopy := sw
	swCopy.RunAsAdmin = true
	a.launchSoftwareWithArgs(swCopy, swCopy.ExecutablePath, swCopy.LaunchArgs, "")
}

func (a *App) launchSoftwareWithPreset(sw model.Software, preset model.LaunchPreset) {
	targetExe := software.ResolveSoftwareExecutablePath(sw, preset.ExecutablePath)
	a.launchSoftwareWithArgs(sw, targetExe, preset.Args, preset.Name)
}

func (a *App) launchSoftwareWithArgs(sw model.Software, target, args, presetName string) {
	tr := a.tr()
	if st, err := os.Stat(sw.InstallPath); err != nil || !st.IsDir() {
		if sw.IsExternal {
			a.showInfo(tr.HomeCannotLaunchTitle, tr.HomeCannotLaunchMissingExt)
		} else if sw.ArchiveExists || sw.IsBackupArchive {
			a.showInfo(tr.HomeCannotLaunchTitle, tr.HomeCannotLaunchMissingDir)
		} else {
			a.showInfo(tr.HomeCannotLaunchTitle, tr.HomeCannotLaunchNoArchive)
		}
		return
	}
	if sw.Status != model.StatusManaged || target == "" {
		a.showInfo(tr.HomeCannotLaunchTitle, tr.HomeCannotLaunchNoExe)
		return
	}
	if sw.IsExternal {
		if st, err := os.Stat(target); err != nil || st.IsDir() {
			a.showInfo(tr.HomeCannotLaunchTitle, tr.HomeCannotLaunchMissingExt)
			return
		}
	}
	portableDir := ""
	if !sw.RunAsAdmin {
		portableDir = a.softwareSvc.ResolvePortableDataDir(sw)
	}
	if portableDir != "" {
		if staleProcs := a.detectStaleBackgroundProcsForIsolatedLaunch(sw, target, portableDir); len(staleProcs) > 0 {
			a.portableRunningSw = sw
			a.portableRunningTarget = target
			a.portableRunningArgs = args
			a.portableRunningPreset = presetName
			a.portableRunningDir = portableDir
			a.portableRunningProcs = staleProcs
			a.portableRunningBusy = false
			a.portableRunningModalOpen.Set(true)
			a.bumpModal()
			return
		}
	}
	a.executeSoftwareLaunch(sw, target, args, presetName, portableDir)
}

func (a *App) executeSoftwareLaunch(sw model.Software, target, args, presetName, portableDir string) {
	tr := a.tr()
	if presetName != "" {
		logger.Info("快捷启动软件: %s [%s] -> %s (参数=%q, 环境变量=%d项, 便携隔离=%v)", sw.Name, presetName, target, args, len(sw.LaunchEnv), portableDir != "")
	} else {
		logger.Info("启动软件: %s -> %s (参数=%q, 环境变量=%d项, 便携隔离=%v)", sw.Name, target, args, len(sw.LaunchEnv), portableDir != "")
	}
	opts := winutil.LaunchOptions{
		InstallDir:      sw.InstallPath,
		Env:             sw.LaunchEnv,
		Args:            args,
		PortableDataDir: portableDir,
		WorkDir:         a.softwareSvc.ResolveWorkDir(sw),
		RunAsAdmin:      sw.RunAsAdmin,
	}
	launchFn := a.launchFunc
	if launchFn == nil {
		launchFn = winutil.LaunchExecutableWithOptions
	}
	if err := launchFn(target, sw.InstallPath, opts); err != nil {
		logger.Error("启动软件失败 (%s): %v", sw.Name, err)
		a.showInfo(tr.HomeLaunchFailedTitle, err.Error())
		return
	}
	// 异步记录启动次数与最近使用时间（同步刷新内存排序状态）
	if sw.ID != "" {
		nowUnix := time.Now().Unix()
		for i := range a.managed {
			if a.managed[i].ID == sw.ID {
				a.managed[i].LaunchCount++
				a.managed[i].LastLaunchedAt = nowUnix
				break
			}
		}
		if a.homeSort == homeSortRecent || a.homeSort == homeSortFrequent {
			a.bumpHome()
		}
		swID := sw.ID
		a.runAsync(func() {
			_ = a.softwareSvc.RecordSoftwareLaunch(swID)
		})
	}
	if portableDir != "" {
		if a.isolatedLaunches == nil {
			a.isolatedLaunches = make(map[string]isolatedLaunchRecord)
		}
		a.isolatedLaunches[sw.ID] = isolatedLaunchRecord{
			portableDir: portableDir,
			launchedAt:  time.Now(),
		}
	}
}

func (a *App) matchInstallDirForSoftware(sw model.Software) bool {
	if !sw.IsExternal {
		return true
	}
	if sw.ExternalRoot != "" && sw.InstallPath != "" && !winutil.SamePath(sw.InstallPath, sw.ExternalRoot) {
		return true
	}
	return false
}

func (a *App) findRunningProcesses(sw model.Software, extraExe string) ([]winutil.RunningProcess, error) {
	findFn := a.findProcsFunc
	if findFn == nil {
		findFn = winutil.FindRunningProcessesForSoftware
	}
	matchDir := a.matchInstallDirForSoftware(sw)
	procs, err := findFn(sw.InstallPath, sw.ExecutablePath, matchDir)
	if err != nil {
		return nil, err
	}
	if extraExe != "" && !matchDir && !winutil.SamePath(extraExe, sw.ExecutablePath) {
		if extraProcs, extraErr := findFn("", extraExe, false); extraErr == nil && len(extraProcs) > 0 {
			seen := make(map[uint32]struct{}, len(procs))
			for _, p := range procs {
				seen[p.PID] = struct{}{}
			}
			for _, p := range extraProcs {
				if _, ok := seen[p.PID]; !ok {
					seen[p.PID] = struct{}{}
					procs = append(procs, p)
				}
			}
			winutil.SortRunningProcesses(procs)
		}
	}
	return procs, nil
}

func (a *App) terminateProcesses(pids []uint32) (int, []uint32, error) {
	killFn := a.killProcsFunc
	if killFn == nil {
		killFn = winutil.TerminateProcesses
	}
	return killFn(pids, 2*time.Second)
}

func (a *App) detectStaleBackgroundProcsForIsolatedLaunch(sw model.Software, targetExe, portableDir string) []winutil.RunningProcess {
	procs, err := a.findRunningProcesses(sw, targetExe)
	if err != nil || len(procs) == 0 {
		return nil
	}
	rec, hasRec := a.isolatedLaunches[sw.ID]
	if !hasRec || !winutil.SamePath(rec.portableDir, portableDir) {
		return procs
	}
	var stale []winutil.RunningProcess
	cutoff := rec.launchedAt.Add(-3 * time.Second)
	for _, proc := range procs {
		if !proc.StartTime.IsZero() && proc.StartTime.Before(cutoff) {
			stale = append(stale, proc)
		}
	}
	return stale
}

func (a *App) refreshSoftwareRunningProcs(sw model.Software) {
	a.swSetProcsSeq++
	seq := a.swSetProcsSeq
	a.swSetProcsLoading = true
	a.bumpModal()

	a.runAsync(func() {
		procs, _ := a.findRunningProcesses(sw, "")
		a.update(func() {
			if a.swSetProcsSeq != seq || !a.swSettingsModalOpen.Peek() {
				return
			}
			a.swSetProcsLoading = false
			a.swSetRunningProcs = procs
			a.bumpModal()
		})
	})
}

func (a *App) killSoftwareSettingsBackgroundProcs() {
	if a.swSetProcsBusy || len(a.swSetRunningProcs) == 0 {
		return
	}
	sw := a.swSetTarget
	pids := make([]uint32, 0, len(a.swSetRunningProcs))
	for _, p := range a.swSetRunningProcs {
		pids = append(pids, p.PID)
	}
	a.swSetProcsBusy = true
	a.bumpModal()

	a.runAsync(func() {
		terminated, failed, _ := a.terminateProcesses(pids)
		remaining, _ := a.findRunningProcesses(sw, "")
		a.update(func() {
			a.swSetProcsBusy = false
			a.swSetRunningProcs = remaining
			if a.isolatedLaunches != nil {
				delete(a.isolatedLaunches, sw.ID)
			}
			a.bumpModal()
			tr := a.tr()
			if len(failed) > 0 {
				a.toast(tr.Warning, i18n.Fmt(tr.SwSetPortableKillPartialFmt, terminated, len(failed)))
			} else if terminated > 0 {
				a.toast(tr.Success, i18n.Fmt(tr.SwSetPortableKillDoneFmt, terminated))
			}
		})
	})
}

func (a *App) openInstallDirectory() {
	tr := a.tr()
	installPath := a.settingsSvc.GetInstallPath()
	if installPath == "" {
		a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
		return
	}
	if st, err := os.Stat(installPath); err != nil || !st.IsDir() {
		a.showInfo(tr.HomeDirNotExistTitle, installPath)
		return
	}
	a.openDirectoryAsync(installPath)
}

func (a *App) openSoftwareInstallDir(sw model.Software) {
	tr := a.tr()
	if sw.InstallPath == "" {
		a.toast(tr.Warning, tr.TileNoInstallDir)
		return
	}
	if st, err := os.Stat(sw.InstallPath); err != nil || !st.IsDir() {
		a.toast(tr.Warning, sw.InstallPath)
		return
	}
	a.openDirectoryAsync(sw.InstallPath)
}

func (a *App) openSoftwareArchiveDir(sw model.Software) {
	tr := a.tr()
	if sw.ArchivePath == "" {
		a.toast(tr.Warning, tr.TileNoArchive)
		return
	}
	target := sw.ArchivePath
	a.runAsync(func() {
		if err := winutil.RevealInExplorer(target); err != nil {
			logger.Warn("在资源管理器中显示归档失败 (%s): %v", target, err)
			a.update(func() {
				if errors.Is(err, os.ErrNotExist) {
					a.toast(a.tr().Warning, a.tr().TileArchiveNotFound)
					return
				}
				a.logAndToastError(a.tr().Error, err)
			})
		}
	})
}

func (a *App) openRenameFolderModal(sw model.Software) {
	a.renameTarget = sw
	if sw.IsExternal {
		a.renameInput.Set(a.displayNameFor(sw))
	} else {
		a.renameInput.Set(filepath.Base(sw.InstallPath))
	}
	a.renameModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) openSoftwareSettingsModal(sw model.Software) {
	candidates, recommended := a.softwareSvc.SuggestPathCandidates(sw)
	recMap := make(map[string]bool, len(recommended))
	for _, d := range recommended {
		if norm := winutil.NormalizePathEntry(d); norm != "" {
			recMap[strings.ToLower(norm)] = true
		}
	}
	checked := make(map[string]bool, len(sw.PathEntries))
	for _, saved := range sw.PathEntries {
		if norm := winutil.NormalizePathEntry(saved); norm != "" {
			checked[strings.ToLower(norm)] = true
		}
	}
	a.swSetAllowClose = false
	a.swSetSaving = false
	a.swSetUnsavedOpen.Set(false)
	a.swSetTarget = sw
	a.swSetTab = swSetTabGeneral
	a.swSetExecChoices = a.collectSoftwareExecutables(sw)
	a.swSetMainExeChoice = sw.ExecutablePath
	initRename := ""
	if sw.IsExternal {
		initRename = strings.TrimSpace(a.displayNameFor(sw))
	} else if sw.InstallPath != "" {
		initRename = filepath.Base(sw.InstallPath)
	}
	a.swSetInitRename = initRename
	a.swSetRenameInput.Set(initRename)
	a.swSetRenameError = ""
	a.swSetRenameBusy = false
	a.swSetArgs.Set(sw.LaunchArgs)
	a.swSetArgsExe = ""
	a.swSetAltArgs = cloneAltLaunchArgs(sw.AltLaunchArgs)
	initEnv := winutil.FormatEnvText(sw.LaunchEnv)
	a.swSetInitEnvText = initEnv
	a.swSetEnvText.Set(initEnv)
	a.swSetEnvError = ""
	a.swSetPortableData.Set(sw.PortableData)
	a.swSetPortableDataDir.Set(sw.PortableDataDir)
	a.swSetRunAsAdmin.Set(sw.RunAsAdmin)
	a.swSetWorkDir.Set(sw.WorkDir)
	a.swSetIconPath.Set(sw.IconPath)
	a.swSetTags.Set(software.FormatTagsInput(sw.Tags))
	a.swSetNotes.Set(sw.Notes)
	a.swSetRunningProcs = nil
	a.swSetProcsLoading = false
	a.swSetProcsBusy = false
	a.swSetPresets = slices.Clone(sw.LaunchPresets)
	a.swSetPresetEditID = ""
	a.swSetPresetName.Set("")
	a.swSetPresetArgs.Set("")
	a.swSetPresetExe = ""
	a.swSetPresetError = ""
	a.swSetPathCandidates = candidates
	a.swSetPathRecommended = recMap
	a.swSetPathChecked = checked
	a.swSetPathInSystem = make(map[string]bool)
	a.swSetPathBusy = false
	a.swSettingsModalOpen.Set(true)
	a.bumpModal()
	a.refreshSoftwareUserPathPresence()
	a.refreshSoftwareRunningProcs(sw)
}

func (a *App) collectSoftwareExecutables(sw model.Software) []string {
	var choices []string
	if sw.InstallExists && sw.InstallPath != "" {
		choices = a.softwareSvc.FindExecutablesInDirectory(sw.InstallPath)
	}
	if sw.ExecutablePath != "" {
		hasMain := false
		for i, p := range choices {
			if winutil.SamePath(p, sw.ExecutablePath) {
				if i > 0 {
					choices = append([]string{p}, append(choices[:i], choices[i+1:]...)...)
				}
				hasMain = true
				break
			}
		}
		if !hasMain {
			choices = append([]string{sw.ExecutablePath}, choices...)
		}
	}
	return choices
}

func cloneAltLaunchArgs(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func formatLaunchArgsBadgeTip(sw model.Software, tr i18n.Strings) string {
	var lines []string
	if strings.TrimSpace(sw.LaunchArgs) != "" {
		lines = append(lines, i18n.Fmt(tr.TileLaunchConfigTipFmt, sw.LaunchArgs))
	}
	if len(sw.AltLaunchArgs) > 0 {
		keys := make([]string, 0, len(sw.AltLaunchArgs))
		for k := range sw.AltLaunchArgs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines = append(lines, fmt.Sprintf("%s: %s", k, sw.AltLaunchArgs[k]))
		}
	}
	return strings.Join(lines, "\n")
}

func (a *App) openProgramHelpModal(sw model.Software, exePath string, returnToSwSettings bool) {
	tr := a.tr()
	targetExe := strings.TrimSpace(exePath)
	if targetExe == "" {
		targetExe = strings.TrimSpace(sw.ExecutablePath)
	}
	if !sw.InstallExists || targetExe == "" {
		a.toast(tr.Warning, tr.HelpNoExecutable)
		return
	}

	var choices []string
	if sw.InstallPath != "" {
		choices = a.softwareSvc.FindExecutablesInDirectory(sw.InstallPath)
	}
	hasTarget := false
	for _, c := range choices {
		if winutil.SamePath(c, targetExe) {
			targetExe = c
			hasTarget = true
			break
		}
	}
	if !hasTarget {
		choices = append([]string{targetExe}, choices...)
	}

	a.helpTarget = sw
	a.helpExecChoices = choices
	a.helpSelectedExe = targetExe
	a.helpArgs.Set(winutil.DefaultHelpArgs)
	a.helpReturnToSwSettings = returnToSwSettings
	a.helpModalOpen.Set(true)
	a.runProgramHelp()
}

func (a *App) runProgramHelp() {
	if a.helpCancel != nil {
		a.helpCancel()
		a.helpCancel = nil
	}
	a.helpRunSeq++
	seq := a.helpRunSeq

	exePath := strings.TrimSpace(a.helpSelectedExe)
	if exePath == "" {
		exePath = strings.TrimSpace(a.helpTarget.ExecutablePath)
	}
	args := strings.TrimSpace(a.helpArgs.Peek())
	target := a.helpTarget

	a.helpOutput = ""
	a.helpErr = ""
	a.helpExitCode = -1
	a.helpTimedOut = false
	a.helpCanceled = false
	a.helpTruncated = false
	a.helpDuration = 0
	a.helpScrollState.ScrollTo(0, 0)
	a.helpLoading = true
	a.helpCmdDisplay = winutil.FormatHelpCommandLine(exePath, args)
	a.bumpModal()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	a.helpCancel = cancel

	runner := a.helpRunner
	if runner == nil {
		runner = winutil.RunProgramHelp
	}

	a.runAsync(func() {
		res := runner(ctx, exePath, target.InstallPath, winutil.HelpCommandOptions{
			Args:            args,
			Env:             target.LaunchEnv,
			InstallDir:      target.InstallPath,
			PortableDataDir: a.softwareSvc.ResolvePortableDataDir(target),
		})
		cancel()

		a.update(func() {
			if a.helpRunSeq != seq || !a.helpModalOpen.Peek() {
				return
			}
			a.helpCancel = nil
			a.helpLoading = false
			if res.CommandLine != "" {
				a.helpCmdDisplay = res.CommandLine
			}
			a.helpOutput = res.Output
			a.helpExitCode = res.ExitCode
			a.helpTimedOut = res.TimedOut
			a.helpCanceled = res.Canceled
			a.helpTruncated = res.Truncated
			a.helpDuration = res.Duration
			if res.Err != nil {
				a.helpErr = res.Err.Error()
			}
			a.bumpModal()
		})
	})
}

func (a *App) stopProgramHelp() {
	if a.helpCancel != nil {
		a.helpCancel()
	}
}

func (a *App) closeProgramHelpModal() {
	if a.helpCancel != nil {
		a.helpCancel()
		a.helpCancel = nil
	}
	a.helpRunSeq++
	a.helpLoading = false
	a.helpModalOpen.Set(false)
	if a.helpReturnToSwSettings {
		a.helpReturnToSwSettings = false
		a.swSettingsModalOpen.Set(true)
	}
	a.bumpModal()
}

func formatHelpDuration(d time.Duration) string {
	if d < time.Millisecond {
		return "<1ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func (a *App) refreshSoftwareUserPathPresence() {
	dirs := slices.Clone(a.swSetPathCandidates)
	if len(dirs) == 0 {
		a.swSetPathLoading = false
		a.bumpModal()
		return
	}
	a.swSetPathLoading = true
	a.bumpModal()
	targetID := a.swSetTarget.ID
	a.runAsync(func() {
		presence, err := a.softwareSvc.QuerySoftwareUserPathPresence(dirs)
		a.update(func() {
			if a.swSetTarget.ID != targetID {
				return
			}
			a.swSetPathLoading = false
			if err == nil && presence != nil {
				a.swSetPathInSystem = presence
			}
			a.bumpModal()
		})
	})
}

func (a *App) quickAddToUserPath(sw model.Software) {
	_, defaultDirs := a.softwareSvc.SuggestPathCandidates(sw)
	if len(defaultDirs) == 0 {
		a.openSoftwareSettingsModal(sw)
		return
	}
	a.runAsync(func() {
		synced, err := a.softwareSvc.RegisterSoftwarePath(sw.ID, defaultDirs)
		a.update(func() {
			tr := a.tr()
			if err != nil {
				a.showInfo(tr.Error, err.Error())
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.SwSetPathRegisteredFmt, len(synced)))
			a.reloadHome()
		})
	})
}

func (a *App) quickRemoveFromUserPath(sw model.Software) {
	a.runAsync(func() {
		_, err := a.softwareSvc.UnregisterSoftwarePath(sw.ID)
		a.update(func() {
			tr := a.tr()
			if err != nil {
				a.showInfo(tr.Error, err.Error())
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.SwSetPathRemovedFmt, a.displayNameFor(sw)))
			a.reloadHome()
		})
	})
}

func (a *App) openDeleteSoftwareModal(sw model.Software) {
	a.deleteTarget = sw
	a.deleteIsArchiveMgr = false
	a.deleteIsBackup = false
	a.deleteInstallDir.Set(!sw.IsExternal && sw.Status == model.StatusUnknownInstall)
	a.deleteArchive.Set(!sw.IsExternal && sw.Status == model.StatusUnknownArchive)
	a.deletePortableData.Set(a.softwareSvc.DeletablePortableDataDir(sw) != "")
	a.deleteModalOpen.Set(true)
	a.bumpModal()
}

func isExternalPathMissing(sw model.Software) bool {
	if !sw.IsExternal {
		return false
	}
	if !sw.InstallExists {
		return true
	}
	return sw.ExecutablePath != "" && !sw.ExecutableExists
}

func isManagedExecutableMissing(sw model.Software) bool {
	if sw.IsExternal || !sw.InstallExists {
		return false
	}
	return sw.ExecutablePath != "" && !sw.ExecutableExists
}

func externalTooltip(sw model.Software, tr i18n.Strings) string {
	src := strings.TrimSpace(sw.ExternalRoot)
	if src == "" {
		src = sw.InstallPath
	}
	return i18n.Fmt(tr.HomeExternalTooltipFmt, src)
}

func (a *App) runCreateBackupForSoftware(sw model.Software) {
	tr := a.tr()
	a.busyMsg = tr.TileCreatingBackup
	a.busyOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		created, err := a.softwareSvc.CreateBackupForSoftware(sw)
		a.update(func() {
			a.busyOpen.Set(false)
			if err != nil {
				a.showInfo(tr.Error, err.Error())
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.TileBackupCreatedFmt, filepath.Base(created)))
			a.reloadHome()
			a.reloadArchives()
		})
	})
}

func (a *App) runAddToStartMenu(sw model.Software) {
	tr := a.tr()
	displayName := a.displayNameFor(sw)
	if sw.ExecutablePath == "" {
		a.toast(tr.Warning, tr.TileNoExecutable)
		return
	}

	a.runAsync(func() {
		startMenuDir, err := winutil.StartMenuDir()
		if err != nil {
			a.update(func() { a.showInfo(tr.Error, i18n.Fmt(tr.TileAddToStartMenuErrFmt, err.Error())) })
			return
		}
		// 若开始菜单内尚无绿驿管家自身快捷方式，一并补建
		if selfExe, exeErr := os.Executable(); exeErr == nil {
			selfLnk := filepath.Join(startMenuDir, tr.AppName+".lnk")
			if _, statErr := os.Stat(selfLnk); errors.Is(statErr, os.ErrNotExist) {
				_ = winutil.CreateShortcut(selfExe, selfLnk, tr.AppName)
			}
		}

		safeName := software.SanitizeSoftwareName(displayName)
		lnkPath := filepath.Join(startMenuDir, safeName+".lnk")
		err = winutil.CreateShortcutWithOptions(sw.ExecutablePath, lnkPath, displayName, sw.LaunchArgs, a.softwareSvc.ResolveWorkDir(sw))
		a.update(func() {
			if err != nil {
				a.showInfo(tr.Error, i18n.Fmt(tr.TileAddToStartMenuErrFmt, err.Error()))
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.TileAddedToStartMenuFmt, displayName))
		})
	})
}

func (a *App) runAddToDesktop(sw model.Software) {
	tr := a.tr()
	displayName := a.displayNameFor(sw)
	if sw.ExecutablePath == "" {
		a.toast(tr.Warning, tr.TileNoExecutable)
		return
	}

	a.runAsync(func() {
		desktopDir, err := winutil.DesktopDir()
		if err != nil {
			a.update(func() { a.showInfo(tr.Error, i18n.Fmt(tr.TileAddToDesktopErrFmt, err.Error())) })
			return
		}
		safeName := software.SanitizeSoftwareName(displayName)
		lnkPath := filepath.Join(desktopDir, safeName+".lnk")
		err = winutil.CreateShortcutWithOptions(sw.ExecutablePath, lnkPath, displayName, sw.LaunchArgs, a.softwareSvc.ResolveWorkDir(sw))
		a.update(func() {
			if err != nil {
				a.showInfo(tr.Error, i18n.Fmt(tr.TileAddToDesktopErrFmt, err.Error()))
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.TileAddedToDesktopFmt, displayName))
		})
	})
}

func (a *App) saveCurrentOrder() {
	ids := make([]string, len(a.managed))
	for i, sw := range a.managed {
		ids[i] = sw.ID
	}
	a.runAsync(func() {
		err := a.softwareSvc.UpdateManagedSoftwareOrder(ids)
		a.update(func() {
			a.reorderMode = false
			if err != nil {
				a.logAndToastError(a.tr().Error, err)
				a.bumpHome()
				return
			}
			a.toast(a.tr().Success, a.tr().HomeReorderSave)
			a.reloadHome()
		})
	})
}

func (a *App) openScanConfirmModal() {
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
		return
	}
	backupDir, _ := a.softwareSvc.ResolveBackupDirectoryPath()
	a.scanBackupDirText = backupDir
	a.scanCreateBackup.Set(true)
	a.scanConfirmOpen.Set(true)
	a.bumpModal()
}

func (a *App) startBatchScan() {
	createBackup := a.scanCreateBackup.Peek()
	a.scanConfirmOpen.Set(false)
	a.scanDone = 0
	a.scanTotal = 0
	a.scanCurrent = ""
	a.scanProgressOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		summary, err := a.softwareSvc.ArchiveInstallSubdirectories(createBackup, func(done, total int, current string) {
			a.update(func() {
				a.scanDone = done
				a.scanTotal = total
				a.scanCurrent = current
				a.bumpModal()
			})
		})
		a.update(func() {
			a.scanProgressOpen.Set(false)
			if err != nil {
				a.showInfo(a.tr().Error, err.Error())
				return
			}
			tr := a.tr()
			var sb strings.Builder
			sb.WriteString(i18n.Fmt(tr.ScanSummaryInstallFmt, summary.InstallDirPath) + "\n")
			sb.WriteString(i18n.Fmt(tr.ScanSummaryArchiveFmt, summary.ArchiveDirPath) + "\n")
			sb.WriteString(i18n.Fmt(tr.ScanSummaryTotalFmt, summary.Total) + "\n")
			sb.WriteString(i18n.Fmt(tr.ScanSummaryArchivedFmt, len(summary.Archived)) + "\n")
			sb.WriteString(i18n.Fmt(tr.ScanSummarySkippedFmt, len(summary.SkippedExisting)) + "\n")
			sb.WriteString(i18n.Fmt(tr.ScanSummaryFailedFmt, len(summary.Failures)))
			if len(summary.Failures) > 0 {
				sb.WriteString("\n")
				limit := min(5, len(summary.Failures))
				for i := range limit {
					f := summary.Failures[i]
					sb.WriteString(fmt.Sprintf("- %s: %s\n", f.Name, f.Error))
				}
				if len(summary.Failures) > 5 {
					sb.WriteString(i18n.Fmt(tr.ScanSummaryMoreFmt, len(summary.Failures)-5))
				}
			}

			if len(summary.Suggestions) > 0 {
				a.assocSuggestions = summary.Suggestions
				a.assocEnabled = make(map[string]bool, len(summary.Suggestions))
				a.assocSelected = make(map[string]string, len(summary.Suggestions))
				for _, sg := range summary.Suggestions {
					a.assocEnabled[sg.InstallPath] = true
					if len(sg.Candidates) > 0 {
						a.assocSelected[sg.InstallPath] = sg.Candidates[0]
					}
				}
				a.assocCreateBackup.Set(createBackup)
				a.assocSummaryText = sb.String()
				a.assocModalOpen.Set(true)
				a.bumpModal()
			} else {
				a.showInfo(tr.ScanSummaryTitle, sb.String())
				a.reloadHome()
			}
		})
	})
}

// reorderSlice 将 rows 中的元素按原相对顺序移动到位置 to 之前（兼容 MyGo List.Reorder 语义）。
func reorderSlice[T any](items []T, rows []int, to int) []T {
	if len(rows) == 0 || len(items) == 0 {
		return items
	}
	inRows := make(map[int]bool, len(rows))
	for _, r := range rows {
		inRows[r] = true
	}
	var moved, rest []T
	insertAt := to
	for i, item := range items {
		if inRows[i] {
			moved = append(moved, item)
			if i < to {
				insertAt--
			}
		} else {
			rest = append(rest, item)
		}
	}
	if insertAt < 0 {
		insertAt = 0
	}
	if insertAt > len(rest) {
		insertAt = len(rest)
	}
	out := make([]T, 0, len(items))
	out = append(out, rest[:insertAt]...)
	out = append(out, moved...)
	out = append(out, rest[insertAt:]...)
	return out
}
