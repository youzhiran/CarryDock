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
	"carrydock/internal/i18n"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) reloadHome() {
	a.homeLoading = true
	a.homeNotConfigured = false
	a.clearSoftwareCaches()

	a.runAsync(func() {
		list, err := a.softwareSvc.GetSoftwareList()
		a.update(func() {
			a.homeLoading = false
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
		})
	})
}

func (a *App) filteredSoftware(items []model.Software) []model.Software {
	q := strings.ToLower(strings.TrimSpace(a.searchQuery))
	if q == "" {
		return items
	}
	out := make([]model.Software, 0, len(items))
	for _, s := range items {
		name := strings.ToLower(a.displayNameFor(s))
		ver := strings.ToLower(a.versionFor(s))
		verBadge := strings.ToLower(formatVersionBadge(ver))
		if strings.Contains(name, q) ||
			strings.Contains(strings.ToLower(s.Name), q) ||
			strings.Contains(strings.ToLower(s.InstallPath), q) ||
			strings.Contains(strings.ToLower(s.ExternalRoot), q) ||
			strings.Contains(strings.ToLower(filepath.Base(s.ExecutablePath)), q) ||
			(ver != "" && (strings.Contains(ver, q) || strings.Contains(verBadge, q))) {
			out = append(out, s)
		}
	}
	return out
}

func (a *App) homeView(c *ui.Context) {
	tr := a.tr()

	// 整个主页作为外部文件拖放接收区域
	root := ui.Box(c).Fill()
	if dropped := root.DroppedFiles(); len(dropped) > 0 {
		a.handleDroppedPaths(dropped)
	}
	isDragOver := root.FileDragOver()

	root.Children(func() {
		t := c.Theme()
		p := paletteOf(t)

		ui.Column(c).Fill().Padding(20, 24).Gap(14).Children(func() {
			// 顶部标题栏 + 主工具条
			a.homeHeaderBar(c)

			// 搜索与筛选子栏（非排序、有数据时展示）
			if !a.reorderMode && !a.homeLoading && !a.homeNotConfigured && (len(a.managed) > 0 || len(a.unmanaged) > 0) {
				a.homeFilterBar(c)
			}

			// 批量管理操作栏
			if a.homeBatchMode && !a.reorderMode && !a.homeLoading && !a.homeNotConfigured {
				a.homeBatchBar(c)
			}

			// 排序模式提示条
			if a.reorderMode {
				ui.Row(c).Padding(10, 14).Radius(10).Background(p.accentTint).
					Border(1, t.Accent.Alpha(0.35)).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSort).FontSize(15).TextColor(t.Accent)
					ui.Text(c, tr.HomeReorderHint).FontSize(13).TextColor(t.Text).Grow(1).MinWidth(0)
				})
			}

			// 主体内容
			switch {
			case a.homeLoading:
				ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
					ui.Spinner(c).Size(28, 28)
					ui.Text(c, tr.Loading).FontSize(13).TextColor(t.TextMuted)
				})

			case a.homeNotConfigured:
				ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
					ui.Column(c).MaxWidth(440).Padding(32, 36).Gap(12).Radius(14).
						Background(p.card).Border(1, p.cardBorder).Shadow(0, 2, 12, 0, p.shadow).
						Center().Children(func() {
						ui.Box(c).Size(60, 60).Radius(16).Background(p.accentTint).Center().Children(func() {
							ui.Icon(c, iconFolder).FontSize(28).TextColor(t.Accent)
						})
						ui.Text(c, tr.HomeConfigureInstallFirst).FontSize(17).Bold().TextAlign(ui.Center)
						ui.Text(c, tr.HomeInstallDirNotConfigMsg).FontSize(13).TextColor(t.TextMuted).TextAlign(ui.Center)
						ui.Row(c).Padding(4, 0, 0, 0).Children(func() {
							if ui.PrimaryButton(c, tr.HomeGoToSettings).Clicked() {
								a.requestNavigate(pageSettings)
							}
						})
					})
				})

			case len(a.managed) == 0 && len(a.unmanaged) == 0:
				ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
					ui.Column(c).MaxWidth(460).Padding(32, 36).Gap(12).Radius(14).
						Background(p.card).Border(1, p.borderStrong).BorderStyle(ui.BorderDashed).
						Shadow(0, 2, 12, 0, p.shadow).Center().Children(func() {
						ui.Box(c).Size(60, 60).Radius(16).Background(p.subtleBg).Center().Children(func() {
							ui.Icon(c, iconUpload).FontSize(28).TextColor(t.Accent)
						})
						ui.Text(c, tr.HomeNoSoftware).FontSize(17).Bold().TextAlign(ui.Center)
						ui.Text(c, tr.HomeNoSoftwareHint).FontSize(13).TextColor(t.TextMuted).TextAlign(ui.Center)
						ui.Row(c).Gap(8).Padding(6, 0, 0, 0).Children(func() {
							if ui.PrimaryButton(c, tr.Add).Clicked() {
								a.startAddSoftwarePicker()
							}
							if ui.Button(c, tr.HomeAddExternalFolderBtn).Clicked() {
								a.startAddExternalFolderPicker()
							}
							if ui.Button(c, tr.HomeScanCurrentDir).Clicked() {
								a.openScanConfirmModal()
							}
						})
					})
				})

			case a.reorderMode:
				a.homeReorderListView(c)

			case a.useGrid:
				a.homeGridContentView(c)

			default:
				a.homeListContentView(c)
			}
		})

		// 拖放文件悬浮提示遮罩
		if isDragOver {
			ui.Column(c).Absolute().Top(12).Right(12).Bottom(12).Left(12).
				Radius(14).Background(p.card.Alpha(0.95)).Border(2, t.Accent).BorderStyle(ui.BorderDashed).
				Center().Gap(12).PassThrough().Children(func() {
				ui.Box(c).Size(64, 64).Radius(18).Background(p.accentTint).Center().Children(func() {
					ui.Icon(c, iconUpload).FontSize(32).TextColor(t.Accent)
				})
				ui.Text(c, tr.HomeDropToAdd).FontSize(18).Bold()
				ui.Text(c, tr.HomeDropHint).FontSize(13).TextColor(t.TextMuted)
			})
		}
	})
}

func (a *App) homeHeaderBar(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	row := ui.Row(c.Key("home-header-bar")).Gap(10).AlignItems(ui.Center)

	// 计算工具栏当前可用总宽度（优先取窗口实时尺寸减去侧边栏与内边距，确保首帧与缩放即时响应）
	winW, _ := c.Size()
	sideW := float32(204)
	if !a.sidebarOpen {
		sideW = 56
	}
	availW := winW - sideW - 49
	if availW <= 0 {
		availW = row.Bounds().W
	}
	if availW <= 0 {
		availW = 760
	}

	row.Children(func() {
		ui.Text(c, tr.HomeManagedSoftware).FontSize(22).Bold().SingleLine()
		if len(a.managed) > 0 {
			ui.Badge(c, fmt.Sprintf("%d", len(a.managed))).Background(p.subtleBg).TextColor(t.Text)
		}
		if len(a.unmanaged) > 0 {
			pillBadge(c, i18n.Fmt(tr.HomeCountUnmanagedFmt, len(a.unmanaged)), p.warningTint, t.Warning)
		}
		ui.Spacer(c)

		if a.reorderMode {
			if ui.Button(c.Key("reorder-cancel"), tr.Cancel).Clicked() {
				a.reorderMode = false
				a.reloadHome()
			}
			if ui.PrimaryButton(c.Key("reorder-finish"), "").Children(func() {
				ui.Icon(c, iconCheck).FontSize(14)
				ui.Text(c, tr.Finish).SingleLine()
			}).Clicked() {
				a.saveCurrentOrder()
			}
			return
		}

		if a.homeBatchMode {
			if ui.PrimaryButton(c.Key("btn-home-batch-finish"), "").Children(func() {
				ui.Icon(c, iconCheck).FontSize(14)
				ui.Text(c, tr.Finish).SingleLine()
			}).Clicked() {
				a.exitHomeBatchMode()
			}
			return
		}

		setGrid := func(grid bool) {
			if a.useGrid == grid {
				return
			}
			a.useGrid = grid
			v := grid
			a.runAsync(func() {
				if err := a.settingsSvc.SaveUseGridLayout(v); err != nil {
					logger.Warn("保存布局偏好失败: %v", err)
				}
			})
		}

		// 估算左侧标题区与右侧主按钮「添加」所占宽度，动态计算可展开的工具栏按钮预算
		titleW, _ := c.MeasureText(0, ui.Span{Text: tr.HomeManagedSoftware, Size: 22, Weight: 700})
		if titleW <= 0 {
			titleW = float32(len([]rune(tr.HomeManagedSoftware))) * 22
		}
		leftW := titleW
		if len(a.managed) > 0 {
			leftW += 10 + 32
		}
		if len(a.unmanaged) > 0 {
			unmanagedText := i18n.Fmt(tr.HomeCountUnmanagedFmt, len(a.unmanaged))
			uw, _ := c.MeasureText(0, ui.Span{Text: unmanagedText, Size: 11, Weight: 700})
			if uw <= 0 {
				uw = float32(len([]rune(unmanagedText))) * 11
			}
			leftW += 10 + uw + 18
		}
		addTextW, _ := c.MeasureText(0, ui.Span{Text: tr.Add, Size: 13})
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
				ui.Row(c.Key("view-mode-seg")).Padding(3).Radius(8).
					Background(p.subtleBg).Border(1, p.cardBorder).Gap(2).AlignItems(ui.Center).Children(func() {
					segBtn := func(key string, ico *ui.SVG, tip string, active bool) bool {
						b := ui.ButtonBase(c.Key(key)).Size(28, 24).Radius(6).Center().
							Cursor(ui.CursorPointer).Label(tip).Tooltip(tip)
						fg := t.TextMuted
						switch {
						case active:
							b.Background(p.card).Shadow(0, 1, 2, 0, p.shadow)
							fg = t.Accent
						case b.Hovered():
							b.Background(t.Text.Alpha(0.06))
							fg = t.Text
						}
						b.Children(func() {
							ui.Icon(c, ico).FontSize(14).TextColor(fg)
						})
						return b.Clicked()
					}
					if segBtn("btn-view-list", iconList, tr.HomeListView, !a.useGrid) {
						setGrid(false)
					}
					if segBtn("btn-view-grid", iconGrid, tr.HomeGridView, a.useGrid) {
						setGrid(true)
					}
				})
				if hasNextInline {
					verticalSep(c)
				}
			},
			renderMenu: func(m *ui.Menu) {
				if a.useGrid {
					if m.Item(tr.HomeListView).Icon(menuIconList).Chosen() {
						setGrid(false)
					}
				} else {
					if m.Item(tr.HomeGridView).Icon(menuIconGrid).Chosen() {
						setGrid(true)
					}
				}
			},
		})

		// 2. 自定义排序（仅列表模式且有 >=2 项时可用）
		if !a.useGrid && len(a.managed) > 1 {
			items = append(items, toolbarItem{
				width: 40,
				render: func(_ bool) {
					if iconButton(c, "btn-reorder", iconSort, tr.HomeReorder, false, false, nil).Clicked() {
						a.searchQuery = ""
						a.homeFilter = homeFilterAll
						a.homeExternalRoot = ""
						a.reorderMode = true
					}
				},
				renderMenu: func(m *ui.Menu) {
					if m.Item(tr.HomeReorder).Icon(menuIconSort).Chosen() {
						a.searchQuery = ""
						a.homeFilter = homeFilterAll
						a.homeExternalRoot = ""
						a.reorderMode = true
					}
				},
			})
		}

		// 2.5 批量管理（有已托管项目时可用）
		if len(a.managed) > 0 {
			items = append(items, toolbarItem{
				width: 40,
				render: func(_ bool) {
					if iconButton(c, "btn-home-batch", iconCheckSquare, tr.BatchManage, false, false, nil).Clicked() {
						a.enterHomeBatchMode()
					}
				},
				renderMenu: func(m *ui.Menu) {
					if m.Item(tr.BatchManage).Icon(menuIconCheckSquare).Chosen() {
						a.enterHomeBatchMode()
					}
				},
			})
		}

		// 3. 刷新
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-refresh", iconRefresh, tr.Refresh, false, false, nil).Clicked() {
					a.reloadHome()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.Refresh).Icon(menuIconRefresh).Chosen() {
					a.reloadHome()
				}
			},
		})

		// 4. 打开安装目录
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-open-install", iconFolder, tr.HomeOpenInstallDir, false, false, nil).Clicked() {
					a.openInstallDirectory()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.HomeOpenInstallDir).Icon(menuIconFolder).Chosen() {
					a.openInstallDirectory()
				}
			},
		})

		// 5. 扫描当前目录软件
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-scan-dir", iconSearch, tr.HomeScanCurrentDir, false, false, nil).Clicked() {
					a.openScanConfirmModal()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.HomeScanCurrentDir).Icon(menuIconSearch).Chosen() {
					a.openScanConfirmModal()
				}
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
			moreBtn := ui.ButtonBase(c.Key("btn-home-more")).Size(30, 30).Radius(6).Center().
				Label(tr.HomeMoreActions).Tooltip(tr.HomeMoreActions)
			moreColor := applyHoverIconStyle(moreBtn, t, false, false, nil)
			moreBtn.Children(func() {
				ui.Icon(c, iconMore).FontSize(15).TextColor(moreColor)
			})
			moreBtn.PopoverMenuButton(func(m *ui.Menu) {
				for _, ov := range overflowItems {
					ov.renderMenu(m)
				}
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		}

		// 添加软件主按钮（含添加外部文件夹快捷方式入口）
		addBtn := ui.PrimaryButton(c.Key("btn-add-sw"), "").Children(func() {
			ui.Icon(c, iconPlus).FontSize(14)
			ui.Text(c, tr.Add).SingleLine()
		})
		addBtn.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(tr.HomeAddSoftwareItem).Icon(menuIconPlus).Chosen() {
				a.startAddSoftwarePicker()
			}
			if m.Item(tr.HomeAddExternalFolderItem).Icon(menuIconExternalLink).Chosen() {
				a.startAddExternalFolderPicker()
			}
		}, ui.PopoverMenuButtonOptions{
			At:   ui.AnchorBottomEnd,
			Self: ui.AnchorTopEnd,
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

func (a *App) homeFilterBar(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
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
	if a.homeExternalRoot != "" {
		for i := range extFolders {
			if extFolders[i].key == a.homeExternalRoot {
				activeFolder = &extFolders[i]
				break
			}
		}
		if activeFolder == nil {
			a.homeExternalRoot = ""
		}
	}
	if a.homeFilter == "" || (a.homeFilter == homeFilterExternal && externalCount == 0) {
		a.homeFilter = homeFilterAll
		a.homeExternalRoot = ""
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		sf := ui.SearchField(c.Key("home-search"), &a.searchQuery).
			Placeholder(tr.HomeSearchPlaceholder).Label(tr.HomeSearchPlaceholder).Width(240)
		if a.homeFocusSearch {
			a.homeFocusSearch = false
			sf.Focus()
		}

		ui.Spacer(c)

		ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			if filterChip(c, "home-filter-all", tr.FilterAll, len(a.managed)+len(a.unmanaged), a.homeFilter == homeFilterAll).Clicked() {
				a.homeFilter = homeFilterAll
				a.homeExternalRoot = ""
			}
			if filterChip(c, "home-filter-managed", tr.FilterManaged, normalCount, a.homeFilter == homeFilterManaged).Clicked() {
				a.homeFilter = homeFilterManaged
				a.homeExternalRoot = ""
			}
			if externalCount > 0 {
				isExternalActive := a.homeFilter == homeFilterExternal
				chipLabel := tr.FilterExternal
				chipCount := externalCount
				chipTip := tr.FilterExternalFolderAllTip
				if isExternalActive && activeFolder != nil {
					chipLabel = activeFolder.label
					chipCount = activeFolder.count
					chipTip = i18n.Fmt(tr.FilterExternalFolderTipFmt, activeFolder.path)
				}
				btn := ui.ButtonBase(c.Key("home-filter-external")).Height(28).Padding(0, 10).Radius(999).
					Center().Gap(5).Cursor(ui.CursorPointer).Label(chipLabel).Tooltip(chipTip)
				switch {
				case isExternalActive:
					btn.Background(p.accentTint).Border(1, t.Accent.Alpha(0.42))
				case btn.Hovered():
					btn.Background(t.SurfaceHover).Border(1, p.cardBorder)
				default:
					btn.Background(p.card).Border(1, p.cardBorder)
				}
				btn.Children(func() {
					fg := t.TextMuted
					if isExternalActive {
						fg = t.Accent
					} else if btn.Hovered() {
						fg = t.Text
					}
					if isExternalActive && activeFolder != nil {
						ui.Icon(c, iconFolder).FontSize(13).TextColor(fg)
					}
					txt := ui.Text(c, chipLabel).FontSize(12).TextColor(fg).SingleLine()
					if isExternalActive {
						txt.Bold()
					}
					badgeBg := p.subtleBg
					badgeFg := t.TextMuted
					if isExternalActive {
						badgeBg = t.Accent.Alpha(0.18)
						badgeFg = t.Accent
					}
					ui.Row(c).Padding(0, 6).Radius(999).Background(badgeBg).Center().Children(func() {
						ui.Text(c, fmt.Sprintf("%d", chipCount)).FontSize(11).TextColor(badgeFg).SingleLine()
					})
					ui.Icon(c, iconDown).FontSize(12).TextColor(fg)
				})
				foldersCopy := slices.Clone(extFolders)
				extCountCopy := externalCount
				btn.PopoverMenuButton(func(m *ui.Menu) {
					allLabel := fmt.Sprintf("%s (%d)", tr.FilterAllExternalFolders, extCountCopy)
					if m.Item(allLabel).Icon(menuIconFolder).
						Radio(a.homeFilter == homeFilterExternal && a.homeExternalRoot == "").Chosen() {
						a.homeFilter = homeFilterExternal
						a.homeExternalRoot = ""
					}
					if len(foldersCopy) > 0 {
						m.Separator()
						for _, opt := range foldersCopy {
							optCopy := opt
							itemLabel := fmt.Sprintf("%s (%d)", optCopy.label, optCopy.count)
							if m.Item(itemLabel).Subtitle(optCopy.path).
								Radio(a.homeFilter == homeFilterExternal && a.homeExternalRoot == optCopy.key).Chosen() {
								a.homeFilter = homeFilterExternal
								a.homeExternalRoot = optCopy.key
							}
						}
					}
				}, ui.PopoverMenuButtonOptions{
					At:   ui.AnchorBottomEnd,
					Self: ui.AnchorTopEnd,
				})
			}
			if len(a.unmanaged) > 0 {
				if filterChip(c, "home-filter-unmanaged", tr.FilterUnmanaged, len(a.unmanaged), a.homeFilter == homeFilterUnmanaged).Clicked() {
					a.homeFilter = homeFilterUnmanaged
					a.homeExternalRoot = ""
				}
			}
		})
	})
}

func (a *App) visibleHomeItems() (managed, unmanaged []model.Software) {
	switch a.homeFilter {
	case homeFilterManaged:
		var normal []model.Software
		for _, s := range a.managed {
			if !s.IsExternal {
				normal = append(normal, s)
			}
		}
		managed = a.filteredSoftware(normal)
	case homeFilterExternal:
		var ext []model.Software
		for _, s := range a.managed {
			if !s.IsExternal {
				continue
			}
			if a.homeExternalRoot != "" && normalizePathKey(softwareExternalRoot(s)) != a.homeExternalRoot {
				continue
			}
			ext = append(ext, s)
		}
		managed = a.filteredSoftware(ext)
	case homeFilterUnmanaged:
		unmanaged = a.filteredSoftware(a.unmanaged)
	default:
		managed = a.filteredSoftware(a.managed)
		unmanaged = a.filteredSoftware(a.unmanaged)
	}
	return managed, unmanaged
}

func (a *App) homeBatchBar(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	visibleManaged, _ := a.visibleHomeItems()
	selectedItems := a.selectedHomeSoftware()
	selectedCount := len(selectedItems)

	ui.Row(c.Key("home-batch-bar")).Padding(10, 14).Radius(10).Background(p.accentTint).
		Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Icon(c, iconCheckSquare).FontSize(15).TextColor(t.Accent)
		ui.Text(c, i18n.Fmt(tr.BatchSelectedCountFmt, selectedCount)).FontSize(13).Bold().TextColor(t.Text)

		if ui.Button(c.Key("home-batch-sel-visible"), tr.BatchSelectVisible).
			Disabled(len(visibleManaged) == 0).Clicked() {
			if a.homeBatchSelected == nil {
				a.homeBatchSelected = make(map[string]bool)
			}
			for _, sw := range visibleManaged {
				a.homeBatchSelected[sw.ID] = true
			}
		}
		if ui.Button(c.Key("home-batch-invert"), tr.BatchInvertSelection).
			Disabled(len(visibleManaged) == 0).Clicked() {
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
		}
		if ui.Button(c.Key("home-batch-clear"), tr.BatchClearSelection).
			Disabled(selectedCount == 0).Clicked() {
			a.homeBatchSelected = make(map[string]bool)
		}

		ui.Spacer(c)

		selectedIDs := make([]string, len(selectedItems))
		for i, sw := range selectedItems {
			selectedIDs[i] = sw.ID
		}

		// 启动器批量操作菜单（移至分组 / 新建分组 / 显示 / 隐藏）
		launcherBtn := ui.Button(c.Key("home-batch-launcher"), "").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(c, iconTiles).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, tr.BatchLauncherActions).SingleLine()
			ui.Icon(c, iconDown).FontSize(12).TextColor(t.TextMuted)
		})
		if selectedCount > 0 {
			idsCopy := slices.Clone(selectedIDs)
			layoutCopy := a.reconciledLauncherLayout()
			launcherBtn.PopoverMenuButton(func(m *ui.Menu) {
				m.Submenu(tr.BatchMoveToGroup, func(sub *ui.Menu) {
					for _, g := range layoutCopy.Groups {
						gid := g.ID
						gName := a.groupDisplayName(g, tr)
						if sub.Item(gName).Icon(menuIconFolder).Chosen() {
							a.runHomeBatchPlaceInGroup(idsCopy, gid, gName)
						}
					}
					sub.Separator()
					if sub.Item(tr.BatchNewGroupAndMove).Icon(menuIconPlus).Chosen() {
						a.openBatchNewGroupModal("home", idsCopy)
					}
				}).Icon(menuIconFolder)
				m.Separator()
				if m.Item(tr.BatchShowInLauncher).Icon(menuIconEye).Chosen() {
					a.runHomeBatchSetLauncherVisible(idsCopy, true)
				}
				if m.Item(tr.BatchHideInLauncher).Icon(menuIconEyeOff).Chosen() {
					a.runHomeBatchSetLauncherVisible(idsCopy, false)
				}
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		}

		if ui.Button(c.Key("home-batch-startmenu"), "").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(c, iconPin).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, tr.BatchAddToStartMenu).SingleLine()
		}).Clicked() {
			a.runBatchAddToStartMenu(selectedItems)
		}

		if ui.Button(c.Key("home-batch-delete"), "").Disabled(selectedCount == 0).
			TextColor(t.Danger).Children(func() {
			ui.Icon(c, iconTrash).FontSize(14).TextColor(t.Danger)
			ui.Text(c, tr.BatchDeleteBtn).TextColor(t.Danger).SingleLine()
		}).Clicked() {
			a.openBatchDeleteModal(selectedItems)
		}
	})
}

func (a *App) homeListContentView(c *ui.Context) {
	tr := a.tr()
	managed, unmanaged := a.visibleHomeItems()

	if len(managed) == 0 && len(unmanaged) == 0 {
		if emptySearchView(c, tr.NoMatchingResults, tr.NoMatchingResultsHint, tr.ClearFilter) {
			a.searchQuery = ""
			a.homeFilter = homeFilterAll
			a.homeExternalRoot = ""
		}
		return
	}

	ui.Scroll(c.Key("home-list-scroll")).TrackScroll(&a.homeScrollState).Grow(1).Children(func() {
		ui.Column(c).Gap(8).Padding(2, 4, 16, 0).Children(func() {
			for i := range managed {
				a.softwareListRow(c, managed[i])
			}

			if len(unmanaged) > 0 {
				ui.Row(c).Padding(12, 4, 2, 4).Children(func() {
					sectionTitleRow(c, iconFolder, tr.HomeUnmanagedFolders, len(unmanaged))
				})
				for i := range unmanaged {
					a.softwareListRow(c, unmanaged[i])
				}
			}
		})
	})
}

func (a *App) homeReorderListView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	a.homeListState.Key = func(i int) any { return a.managed[i].ID }
	a.homeListState.Label = func(i int) string { return a.displayNameFor(a.managed[i]) }
	a.homeListState.Reorder = func(rows []int, to int) {
		a.managed = reorderSlice(a.managed, rows, to)
	}

	ui.List(c.Key("home-reorder-list"), &a.homeListState, len(a.managed), func(i int) {
		sw := a.managed[i]
		canUp := i > 0
		canDown := i < len(a.managed)-1

		ui.Row(c.Key(sw.ID)).Padding(10, 14).Margin(0, 4, 6, 0).Radius(10).
			Background(p.card).Border(1, p.cardBorder).Shadow(0, 1, 3, 0, p.shadow).
			Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconGrip).FontSize(16).TextColor(t.TextMuted)
			ui.Box(c).Size(36, 36).Radius(9).Background(p.subtleBg).Center().Shrink(0).Children(func() {
				a.renderSoftwareIcon(c, sw, 26)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.displayNameFor(sw)).FontSize(14).Bold().SingleLine()
				ui.Text(c, sw.InstallPath).FontSize(11).TextColor(t.TextMuted).TruncateMiddle().SingleLine()
			})
			idx := i
			if iconButton(c, "up-"+sw.ID, iconUp, tr.HomeMoveUp, !canUp, false, nil).Clicked() && idx > 0 {
				a.managed[idx-1], a.managed[idx] = a.managed[idx], a.managed[idx-1]
			}
			if iconButton(c, "down-"+sw.ID, iconDown, tr.HomeMoveDown, !canDown, false, nil).Clicked() && idx < len(a.managed)-1 {
				a.managed[idx+1], a.managed[idx] = a.managed[idx], a.managed[idx+1]
			}
		})
	}).Grow(1)
}

func (a *App) homeGridContentView(c *ui.Context) {
	tr := a.tr()
	managed, unmanaged := a.visibleHomeItems()

	if len(managed) == 0 && len(unmanaged) == 0 {
		if emptySearchView(c, tr.NoMatchingResults, tr.NoMatchingResultsHint, tr.ClearFilter) {
			a.searchQuery = ""
			a.homeFilter = homeFilterAll
			a.homeExternalRoot = ""
		}
		return
	}

	ui.Scroll(c.Key("home-grid-scroll")).TrackScroll(&a.homeScrollState).Grow(1).Children(func() {
		ui.Column(c).Gap(16).Padding(2, 4, 16, 0).Children(func() {
			if len(managed) > 0 {
				ui.Row(c).Wrap().Gap(14).Children(func() {
					for i := range managed {
						a.softwareGridCard(c, managed[i])
					}
				})
			}

			if len(unmanaged) > 0 {
				ui.Row(c).Padding(4, 2, 0, 2).Children(func() {
					sectionTitleRow(c, iconFolder, tr.HomeUnmanagedFolders, len(unmanaged))
				})
				ui.Row(c).Wrap().Gap(14).Children(func() {
					for i := range unmanaged {
						a.softwareGridCard(c, unmanaged[i])
					}
				})
			}
		})
	})
}

func (a *App) softwareListRow(c *ui.Context, sw model.Software) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	title := a.displayNameFor(sw)
	ver := a.versionFor(sw)
	verLabel := formatVersionBadge(ver)
	var subtitle string
	var statusBadge string
	titleColor := t.Text
	iconBoxBg := p.subtleBg

	switch sw.Status {
	case model.StatusManaged:
		if isExternalPathMissing(sw) {
			subtitle = tr.HomeExternalPathMissing
			statusBadge = tr.HomeExternalPathMissing
			titleColor = t.Warning
			iconBoxBg = p.warningTint
		} else if !sw.InstallExists {
			subtitle = tr.HomeSoftwareDirDeleted
			statusBadge = tr.HomeSoftwareDirDeleted
			titleColor = t.Warning
			iconBoxBg = p.warningTint
		} else {
			subtitle = filepath.Base(sw.ExecutablePath)
		}
	case model.StatusUnknownInstall:
		subtitle = tr.HomeUnknownFolder
		statusBadge = tr.HomeUnknownFolder
		titleColor = t.Warning
		iconBoxBg = p.warningTint
	case model.StatusUnknownArchive:
		subtitle = tr.HomeUnknownArchiveFile
		statusBadge = tr.HomeUnknownArchiveFile
		titleColor = t.Warning
		iconBoxBg = p.warningTint
	}

	inBatch := a.homeBatchMode && sw.Status == model.StatusManaged
	checked := inBatch && a.homeBatchSelected[sw.ID]

	row := ui.Row(c.Key("row-"+sw.ID)).Padding(12, 16).Radius(11).
		Background(p.card).Border(1, p.cardBorder).Shadow(0, 1, 4, 0, p.shadow).
		Gap(14).AlignItems(ui.Center)
	switch {
	case checked:
		row.Background(p.accentTint).Border(1.5, t.Accent)
	case row.Hovered():
		row.Background(p.cardHover).Border(1, p.borderStrong)
	}

	// 非批量模式提供右键菜单
	if !inBatch {
		row.PopoverMenu(func(m *ui.Menu) {
			a.buildSoftwareContextMenu(m, sw)
		})
	}

	row.Children(func() {
		if inBatch {
			cbVal := checked
			cb := ui.Checkbox(c.Key("home-batch-cb-"+sw.ID), &cbVal, "")
			if cb.Changed() {
				if a.homeBatchSelected == nil {
					a.homeBatchSelected = make(map[string]bool)
				}
				a.homeBatchSelected[sw.ID] = cbVal
			}
		}

		// 左侧可点击启动/勾选区
		launchArea := ui.Row(c.Key("launch-" + sw.ID)).Grow(1).MinWidth(0).Gap(14).AlignItems(ui.Center).
			Cursor(ui.CursorPointer)
		launchArea.Children(func() {
			ui.Box(c).Size(42, 42).Radius(10).Background(iconBoxBg).Center().Shrink(0).Children(func() {
				a.renderSoftwareIcon(c, sw, 30)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).MinWidth(0).AlignItems(ui.Center).Children(func() {
					ui.Text(c, title).FontSize(14).Bold().TextColor(titleColor).SingleLine().MinWidth(0)
					if verLabel != "" {
						versionPillBadge(c, verLabel, i18n.Fmt(tr.HomeVersionTooltipFmt, ver))
					}
					if statusBadge != "" {
						pillBadge(c, statusBadge, p.warningTint, t.Warning)
					}
					if sw.Status == model.StatusManaged {
						if sw.IsExternal {
							pillBadgeWithTip(c, tr.HomeExternalBadge, p.accentTint, t.Accent, externalTooltip(sw, tr))
						} else {
							ui.Row(c).Gap(4).Shrink(0).AlignItems(ui.Center).Children(func() {
								// 归档状态徽章（绿/红）
								archColor := t.Danger
								archTip := tr.TileArchiveNotExists
								if sw.ArchiveExists {
									archColor = t.Success
									archTip = tr.TileArchiveExists
								}
								statusPill(c, iconArchive, archColor, archTip)

								// 备份状态徽章（蓝/灰）
								bakColor := t.TextMuted
								bakTip := tr.TileBackupNotDetected
								if sw.IsBackupArchive {
									bakColor = t.Accent
									bakTip = tr.TileBackupDetected
								}
								statusPill(c, iconRestore, bakColor, bakTip)
							})
						}
					}
					if len(sw.PathEntries) > 0 {
						pillBadgeWithTip(c, tr.TilePathBadge, p.successTint, t.Success,
							i18n.Fmt(tr.TilePathTooltipFmt, strings.Join(sw.PathEntries, "\n")))
					}
					if strings.TrimSpace(sw.LaunchArgs) != "" || len(sw.AltLaunchArgs) > 0 {
						tip := formatLaunchArgsBadgeTip(sw, tr)
						pillBadgeWithTip(c, tr.TileArgsBadge, p.accentTint, t.Accent, tip)
					}
					if len(sw.LaunchEnv) > 0 {
						pillBadgeWithTip(c, tr.TileEnvBadge, p.accentTint, t.Accent,
							winutil.FormatEnvText(sw.LaunchEnv))
					}
				})
				ui.Row(c).Gap(6).MinWidth(0).AlignItems(ui.Center).Children(func() {
					ui.Text(c, subtitle).FontSize(12).TextColor(t.TextMuted).SingleLine().Shrink(0)
					if sw.InstallPath != "" {
						ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted).Shrink(0)
						ui.Text(c, sw.InstallPath).FontSize(11).TextColor(t.TextMuted).TruncateMiddle().SingleLine().Grow(1).MinWidth(0)
					}
				})
			})
		})
		if launchArea.Clicked() && sw.Status == model.StatusManaged {
			if inBatch {
				if a.homeBatchSelected == nil {
					a.homeBatchSelected = make(map[string]bool)
				}
				a.homeBatchSelected[sw.ID] = !checked
			} else {
				a.launchSoftware(sw, "")
			}
		}

		if inBatch {
			return
		}

		// 右侧快捷操作
		ui.Row(c).Gap(6).Shrink(0).AlignItems(ui.Center).Children(func() {
			canRehost := (sw.Status == model.StatusUnknownInstall ||
				(sw.Status == model.StatusManaged && !sw.InstallExists)) &&
				(sw.ArchiveExists || sw.IsBackupArchive)

			if sw.Status == model.StatusManaged {
				// 备选程序启动按钮
				var alternatives []string
				altLoading := false
				if sw.InstallExists {
					if alt := a.ensureAltExecutables(sw.InstallPath); alt != nil {
						altLoading = alt.loading
						for _, p := range alt.paths {
							if sw.ExecutablePath == "" || !winutil.SamePath(p, sw.ExecutablePath) {
								alternatives = append(alternatives, p)
							}
						}
					}
				}
				hasPresets := sw.InstallExists && sw.ExecutablePath != "" && len(sw.LaunchPresets) > 0
				if altLoading {
					ui.Box(c).Size(30, 30).Center().Children(func() {
						ui.Spinner(c).Size(14, 14)
					})
				} else if len(alternatives) > 0 || hasPresets {
					altBtn := ui.ButtonBase(c.Key("alt-"+sw.ID)).Size(30, 30).Radius(6).Center().
						Label(tr.TileLaunchOther).Tooltip(tr.TileLaunchOther)
					altColor := applyHoverIconStyle(altBtn, t, false, false, nil)
					altBtn.Children(func() {
						ui.Icon(c, iconTerminal).FontSize(15).TextColor(altColor)
					})
					altsCopy := slices.Clone(alternatives)
					presetsCopy := slices.Clone(sw.LaunchPresets)
					swCopy := sw
					altBtn.PopoverMenuButton(func(m *ui.Menu) {
						a.populateLaunchOtherMenu(m, swCopy, presetsCopy, altsCopy)
					}, ui.PopoverMenuButtonOptions{
						At:   ui.AnchorBottomEnd,
						Self: ui.AnchorTopEnd,
					})
				} else {
					ui.Box(c).Size(30, 30)
				}
			}

			if canRehost {
				green := t.Success
				if iconButton(c, "rehost-"+sw.ID, iconRefresh, tr.HomeRehost, false, false, &green).Clicked() {
					a.startRehostSoftware(sw)
				}
			}

			if sw.Status == model.StatusManaged {
				if iconButton(c, "sw-set-"+sw.ID, iconSliders, tr.TileSoftwareSettings, false, false, nil).Clicked() {
					a.openSoftwareSettingsModal(sw)
				}
			}

			// 快捷更多菜单按钮（重命名文件夹 / 开始菜单快捷方式 / 更改主程序等）
			rowMoreBtn := ui.ButtonBase(c.Key("row-more-"+sw.ID)).Size(30, 30).Radius(6).Center().
				Label(tr.HomeMoreActions).Tooltip(tr.HomeMoreActions)
			rowMoreColor := applyHoverIconStyle(rowMoreBtn, t, false, false, nil)
			rowMoreBtn.Children(func() {
				ui.Icon(c, iconMore).FontSize(15).TextColor(rowMoreColor)
			})
			swCopy := sw
			rowMoreBtn.PopoverMenuButton(func(m *ui.Menu) {
				a.buildSoftwareContextMenu(m, swCopy)
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		})
	})
}

func (a *App) softwareGridCard(c *ui.Context, sw model.Software) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	title := a.displayNameFor(sw)
	ver := a.versionFor(sw)
	verLabel := formatVersionBadge(ver)
	titleColor := t.Text
	iconMedBg := p.subtleBg
	var badgeText string
	if sw.Status == model.StatusManaged && isExternalPathMissing(sw) {
		titleColor = t.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeExternalPathMissing
	} else if sw.Status == model.StatusManaged && !sw.InstallExists {
		titleColor = t.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeSoftwareDirDeleted
	} else if sw.Status == model.StatusUnknownInstall {
		titleColor = t.Warning
		iconMedBg = p.warningTint
		badgeText = tr.HomeUnknownFolder
	}

	inBatch := a.homeBatchMode && sw.Status == model.StatusManaged
	checked := inBatch && a.homeBatchSelected[sw.ID]

	card := ui.Column(c.Key("grid-"+sw.ID)).Size(176, 174).Padding(14, 14).Radius(12).
		Background(p.card).Border(1, p.cardBorder).Shadow(0, 2, 8, 0, p.shadow).
		Center().Gap(8).Clip().Cursor(ui.CursorPointer)
	cardHovered := card.Hovered()
	switch {
	case checked:
		card.Background(p.accentTint).Border(1.5, t.Accent).Shadow(0, 4, 12, 0, p.shadowHover)
	case cardHovered:
		card.Background(p.cardHover).Border(1, t.Accent.Alpha(0.55)).
			Shadow(0, 6, 16, 0, p.shadowHover)
	}
	if !inBatch {
		card.PopoverMenu(func(m *ui.Menu) {
			a.buildSoftwareContextMenu(m, sw)
		})
	}
	card.Children(func() {
		if inBatch {
			badge := ui.Box(c.Key("home-grid-batch-mark-"+sw.ID)).Size(20, 20).Radius(10).
				Absolute().Top(8).Left(8).Center().PassThrough()
			if checked {
				badge.Background(t.Accent).Children(func() {
					ui.Icon(c, iconCheck).FontSize(12).TextColor(ui.Hex("#ffffff"))
				})
			} else {
				badge.Background(p.card.Alpha(0.85)).Border(1.5, p.borderStrong)
			}
		}
		ui.Box(c).Size(56, 56).Radius(14).Background(iconMedBg).Center().Shrink(0).Children(func() {
			a.renderSoftwareIcon(c, sw, 40)
		})
		ui.Column(c).FillWidth().Center().Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13).Bold().TextColor(titleColor).TextAlign(ui.Center).MaxLines(2).FillWidth()
			if badgeText == "" && verLabel != "" {
				ui.Text(c, verLabel).FontSize(11).TextColor(t.TextMuted).SingleLine().TextAlign(ui.Center).FillWidth().
					Tooltip(i18n.Fmt(tr.HomeVersionTooltipFmt, ver))
			}
		})
		if badgeText != "" {
			pillBadge(c, badgeText, p.warningTint, t.Warning)
		} else if sw.Status == model.StatusManaged {
			ui.Row(c).Gap(6).Center().Children(func() {
				if sw.IsExternal {
					statusMiniPill(c, iconExternalLink, t.Accent, externalTooltip(sw, tr))
				} else {
					archColor := t.Danger
					archTip := tr.TileArchiveNotExists
					if sw.ArchiveExists {
						archColor = t.Success
						archTip = tr.TileArchiveExists
					}
					statusMiniPill(c, iconArchive, archColor, archTip)

					bakColor := t.TextMuted
					bakTip := tr.TileBackupNotDetected
					if sw.IsBackupArchive {
						bakColor = t.Accent
						bakTip = tr.TileBackupDetected
					}
					statusMiniPill(c, iconRestore, bakColor, bakTip)
				}

				if len(sw.PathEntries) > 0 {
					statusMiniPill(c, iconPathEnv, t.Success, i18n.Fmt(tr.TilePathTooltipFmt, strings.Join(sw.PathEntries, "\n")))
				}
			})
		}

		if !inBatch {
			// 右上角快捷更多按钮：常驻于树中以免弹出菜单时卸载锚点，非悬停时隐藏
			moreBtn := ui.ButtonBase(c.Key("grid-more-"+sw.ID)).Size(24, 24).Radius(6).
				Absolute().Top(6).Right(6).Center().Label(tr.HomeMoreActions).Tooltip(tr.HomeMoreActions)
			if !cardHovered && !moreBtn.Hovered() && !moreBtn.Pressed() {
				moreBtn.Opacity(0)
			}
			moreColor := applyHoverIconStyle(moreBtn, t, false, false, nil)
			moreBtn.Children(func() {
				ui.Icon(c, iconMore).FontSize(14).TextColor(moreColor)
			})
			swCopy := sw
			moreBtn.PopoverMenuButton(func(m *ui.Menu) {
				a.buildSoftwareContextMenu(m, swCopy)
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		}
	})
	if card.Clicked() && sw.Status == model.StatusManaged {
		if inBatch {
			if a.homeBatchSelected == nil {
				a.homeBatchSelected = make(map[string]bool)
			}
			a.homeBatchSelected[sw.ID] = !checked
		} else {
			a.launchSoftware(sw, "")
		}
	}
}

func statusMiniPill(c *ui.Context, ico *ui.SVG, color ui.Color, tooltip string) {
	ui.Box(c).Size(24, 18).Radius(5).
		Background(color.Alpha(0.12)).Border(1, color.Alpha(0.32)).
		Center().Tooltip(tooltip).Children(func() {
		ui.Icon(c, ico).FontSize(11).TextColor(color)
	})
}

func statusPill(c *ui.Context, ico *ui.SVG, color ui.Color, tooltip string) {
	ui.Box(c).Height(20).Padding(0, 6).Radius(5).Shrink(0).
		Background(color.Alpha(0.12)).Border(1, color.Alpha(0.36)).
		Center().Tooltip(tooltip).Children(func() {
		ui.Icon(c, ico).FontSize(11).TextColor(color)
	})
}

func (a *App) buildSoftwareContextMenu(m *ui.Menu, sw model.Software) {
	tr := a.tr()
	swCopy := sw

	if swCopy.Status == model.StatusManaged && swCopy.InstallExists && swCopy.ExecutablePath != "" {
		if m.Item(tr.Open).Icon(menuIconPlay).Chosen() {
			a.launchSoftware(swCopy, "")
		}
		cachedAlts := a.cachedAltExecutables(swCopy)
		if len(swCopy.LaunchPresets) > 0 || len(cachedAlts) > 0 {
			presetsCopy := slices.Clone(swCopy.LaunchPresets)
			m.Submenu(tr.TileLaunchOther, func(sub *ui.Menu) {
				a.populateLaunchOtherMenu(sub, swCopy, presetsCopy, cachedAlts)
			}).Icon(menuIconTerminal)
		}
		m.Separator()
	}

	if m.Item(tr.TileOpenFolder).Icon(menuIconFolder).Disabled(swCopy.InstallPath == "").Chosen() {
		a.openSoftwareInstallDir(swCopy)
	}
	if swCopy.Status == model.StatusManaged {
		renameLabel := tr.TileChangeFolder
		renameDisabled := !swCopy.InstallExists
		if swCopy.IsExternal {
			renameLabel = tr.TileRenameExternal
			renameDisabled = false
		}
		if m.Item(renameLabel).Icon(menuIconEdit).Disabled(renameDisabled).Chosen() {
			a.openRenameFolderModal(swCopy)
		}
		if m.Item(tr.TileAddToStartMenu).Icon(menuIconPin).Disabled(swCopy.ExecutablePath == "" || !swCopy.InstallExists).Chosen() {
			a.runAddToStartMenu(swCopy)
		}
		if !swCopy.IsExternal && !swCopy.InstallExists && (swCopy.ArchiveExists || swCopy.IsBackupArchive) {
			if m.Item(tr.HomeRehost).Icon(menuIconRefresh).Chosen() {
				a.startRehostSoftware(swCopy)
			}
		} else if swCopy.InstallExists {
			if m.Item(tr.HomeChangeExecutable).Icon(menuIconMainExe).Chosen() {
				a.openChangeExecutableModal(swCopy)
			}
		}

		m.Separator()
		if m.Item(tr.TileMoreSoftwareSettings).Icon(menuIconSliders).Chosen() {
			a.openSoftwareSettingsModal(swCopy)
		}
	}
	m.Separator()
	delLabel := tr.Delete
	if swCopy.IsExternal {
		delLabel = tr.RemoveShortcut
	}
	if m.Item(delLabel).Icon(menuIconTrash).Danger().Chosen() {
		a.openDeleteSoftwareModal(swCopy)
	}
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

	go func() {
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
	}()
}

func (a *App) handleDroppedPaths(paths []string) {
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
		return
	}
	allowedExecs := a.settingsSvc.GetExecutableExtensions()
	var valid []string
	var dirs []string
	seen := make(map[string]bool)

	for _, p := range paths {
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
	if len(valid) > 0 {
		a.addFilesSequentially(valid)
		return
	}
	if len(dirs) > 0 {
		a.openExternalFolderScanModal(dirs[0])
		return
	}
	a.showInfo(a.tr().HomeUnrecognizedDropTitle, a.tr().HomeUnrecognizedDropMsg)
}

func (a *App) addFilesSequentially(paths []string) {
	if len(paths) == 0 {
		return
	}
	// 先处理首个文件（如遇多可执行文件/重复冲突将弹出交互弹窗）
	a.runAddFile(paths[0], false)
}

func (a *App) runAddFile(filePath string, fromArchiveManager bool) {
	a.busyOpen = true
	a.busyMsg = a.tr().HomeProcessingFiles

	a.runAsync(func() {
		res := a.softwareSvc.AddSoftwareFromFile(filePath)
		a.update(func() {
			a.busyOpen = false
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
		a.selectExeOpen = true
	case software.AddDuplicate:
		if res.DuplicateInfo == nil {
			return
		}
		if res.DuplicateInfo.SourceType == software.SourceExecutable && res.DuplicateInfo.SourcePath != "" {
			delete(a.exeCache, strings.ToLower(filepath.Clean(res.DuplicateInfo.SourcePath)))
		}
		a.dupInfo = res.DuplicateInfo
		if res.DuplicateInfo.IsVersionUpdate && !res.DuplicateInfo.TargetPathCollides {
			a.dupRename = res.DuplicateInfo.IntendedName
		} else {
			a.dupRename = a.suggestAlternativeName(res.DuplicateInfo.IntendedName)
		}
		a.dupFromArchiveManager = fromArchiveManager
		a.dupModalOpen = true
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
	a.busyOpen = true
	a.busyMsg = a.tr().HomeRestoring

	a.runAsync(func() {
		res := a.softwareSvc.RehostSoftware(sw)
		a.update(func() {
			a.busyOpen = false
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
					a.selectExeOpen = true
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
	a.selectExeOpen = true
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
		item := m.Item(preset.Name).Icon(menuIconPlay).ID("preset:" + preset.ID)
		var sub string
		if preset.ExecutablePath != "" {
			sub = filepath.Base(preset.ExecutablePath)
			if preset.Args != "" {
				sub += " " + preset.Args
			}
		} else if preset.Args != "" {
			sub = preset.Args
		} else {
			sub = tr.SwSetPresetNoArgs
		}
		item.Subtitle(sub)
		if preset.Args != "" || preset.ExecutablePath != "" {
			item.Tooltip(sub)
		}
		if item.Chosen() {
			a.launchSoftwareWithPreset(sw, preset)
		}
	}
	if len(presets) > 0 && len(alternatives) > 0 {
		m.Separator()
	}
	for _, altPath := range alternatives {
		item := m.Item(filepath.Base(altPath)).Icon(menuIconTerminal).ID(altPath)
		if altArgs := software.LookupAltLaunchArgs(sw, altPath); altArgs != "" {
			item.Subtitle(altArgs).Tooltip(altArgs)
		}
		if item.Chosen() {
			a.launchSoftware(sw, altPath)
		}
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
	if presetName != "" {
		logger.Info("快捷启动软件: %s [%s] -> %s (参数=%q, 环境变量=%d项)", sw.Name, presetName, target, args, len(sw.LaunchEnv))
	} else {
		logger.Info("启动软件: %s -> %s (参数=%q, 环境变量=%d项)", sw.Name, target, args, len(sw.LaunchEnv))
	}
	opts := winutil.LaunchOptions{
		InstallDir: sw.InstallPath,
		Env:        sw.LaunchEnv,
		Args:       args,
	}
	launchFn := a.launchFunc
	if launchFn == nil {
		launchFn = winutil.LaunchExecutableWithOptions
	}
	if err := launchFn(target, sw.InstallPath, opts); err != nil {
		logger.Error("启动软件失败 (%s): %v", sw.Name, err)
		a.showInfo(tr.HomeLaunchFailedTitle, err.Error())
	}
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
		a.renameInput = a.displayNameFor(sw)
	} else {
		a.renameInput = filepath.Base(sw.InstallPath)
	}
	a.renameModalOpen = true
}

func (a *App) openSoftwareSettingsModal(sw model.Software) {
	candidates, defaults := a.softwareSvc.SuggestPathCandidates(sw)
	checked := make(map[string]bool, len(candidates))
	for _, d := range defaults {
		norm := winutil.NormalizePathEntry(d)
		if norm != "" {
			checked[strings.ToLower(norm)] = true
		}
	}
	a.swSetTarget = sw
	a.swSetTab = swSetTabGeneral
	a.swSetExecChoices = a.collectSoftwareExecutables(sw)
	a.swSetMainExeChoice = sw.ExecutablePath
	if sw.IsExternal {
		a.swSetRenameInput = a.displayNameFor(sw)
	} else if sw.InstallPath != "" {
		a.swSetRenameInput = filepath.Base(sw.InstallPath)
	} else {
		a.swSetRenameInput = ""
	}
	a.swSetRenameError = ""
	a.swSetRenameBusy = false
	a.swSetArgs = sw.LaunchArgs
	a.swSetArgsExe = ""
	a.swSetAltArgs = cloneAltLaunchArgs(sw.AltLaunchArgs)
	a.swSetEnvText = winutil.FormatEnvText(sw.LaunchEnv)
	a.swSetEnvError = ""
	a.swSetPresets = slices.Clone(sw.LaunchPresets)
	a.swSetPresetEditID = ""
	a.swSetPresetName = ""
	a.swSetPresetArgs = ""
	a.swSetPresetExe = ""
	a.swSetPresetError = ""
	a.swSetPathCandidates = candidates
	a.swSetPathChecked = checked
	a.swSetPathInSystem = make(map[string]bool)
	a.swSetPathBusy = false
	a.swSettingsModalOpen = true
	a.refreshSoftwareUserPathPresence()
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
	a.helpArgs = winutil.DefaultHelpArgs
	a.helpReturnToSwSettings = returnToSwSettings
	a.helpModalOpen = true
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
	args := strings.TrimSpace(a.helpArgs)
	target := a.helpTarget

	a.helpOutput = ""
	a.helpErr = ""
	a.helpExitCode = -1
	a.helpTimedOut = false
	a.helpCanceled = false
	a.helpTruncated = false
	a.helpDuration = 0
	a.helpScrollState = ui.ScrollState{}
	a.helpLoading = true
	a.helpCmdDisplay = winutil.FormatHelpCommandLine(exePath, args)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	a.helpCancel = cancel

	runner := a.helpRunner
	if runner == nil {
		runner = winutil.RunProgramHelp
	}

	a.runAsync(func() {
		res := runner(ctx, exePath, target.InstallPath, winutil.HelpCommandOptions{
			Args:       args,
			Env:        target.LaunchEnv,
			InstallDir: target.InstallPath,
		})
		cancel()

		a.update(func() {
			if a.helpRunSeq != seq || !a.helpModalOpen {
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
	a.helpModalOpen = false
	if a.helpReturnToSwSettings {
		a.helpReturnToSwSettings = false
		a.swSettingsModalOpen = true
	}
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
		return
	}
	a.swSetPathLoading = true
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
	a.deleteInstallDir = !sw.IsExternal && sw.Status == model.StatusUnknownInstall
	a.deleteArchive = !sw.IsExternal && sw.Status == model.StatusUnknownArchive
	a.deleteModalOpen = true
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

func externalTooltip(sw model.Software, tr i18n.Strings) string {
	src := strings.TrimSpace(sw.ExternalRoot)
	if src == "" {
		src = sw.InstallPath
	}
	return i18n.Fmt(tr.HomeExternalTooltipFmt, src)
}

func (a *App) runCreateBackupForSoftware(sw model.Software) {
	tr := a.tr()
	a.busyOpen = true
	a.busyMsg = tr.TileCreatingBackup

	a.runAsync(func() {
		created, err := a.softwareSvc.CreateBackupForSoftware(sw)
		a.update(func() {
			a.busyOpen = false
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
		err = winutil.CreateShortcutWithArgs(sw.ExecutablePath, lnkPath, displayName, sw.LaunchArgs)
		a.update(func() {
			if err != nil {
				a.showInfo(tr.Error, i18n.Fmt(tr.TileAddToStartMenuErrFmt, err.Error()))
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.TileAddedToStartMenuFmt, displayName))
		})
	})
}

func (a *App) saveCurrentOrder() {
	ids := make([]string, len(a.managed))
	for i, s := range a.managed {
		ids[i] = s.ID
	}
	a.runAsync(func() {
		err := a.softwareSvc.UpdateManagedSoftwareOrder(ids)
		a.update(func() {
			a.reorderMode = false
			if err != nil {
				a.logAndToastError(a.tr().Error, err)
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
	a.scanCreateBackup = true
	a.scanConfirmOpen = true
}

func (a *App) startBatchScan() {
	createBackup := a.scanCreateBackup
	a.scanConfirmOpen = false
	a.scanProgressOpen = true
	a.scanDone = 0
	a.scanTotal = 0
	a.scanCurrent = ""

	a.runAsync(func() {
		summary, err := a.softwareSvc.ArchiveInstallSubdirectories(createBackup, func(done, total int, current string) {
			a.update(func() {
				a.scanDone = done
				a.scanTotal = total
				a.scanCurrent = current
			})
		})
		a.update(func() {
			a.scanProgressOpen = false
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
				for _, s := range summary.Suggestions {
					a.assocEnabled[s.InstallPath] = true
					if len(s.Candidates) > 0 {
						a.assocSelected[s.InstallPath] = s.Candidates[0]
					}
				}
				a.assocCreateBackup = createBackup
				a.assocSummaryText = sb.String()
				a.assocModalOpen = true
			} else {
				a.showInfo(tr.ScanSummaryTitle, sb.String())
				a.reloadHome()
			}
		})
	})
}

// reorderSlice 将 rows 中的元素按原相对顺序移动到位置 to 之前（兼容 MyGo ListState.Reorder 语义）。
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
