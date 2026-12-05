package app

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"github.com/egoist/mygo/ui"
)

const (
	tileGridUnit = launcher.TileUnit // 48px
	tileGridGap  = launcher.TileGap  // 4px
	tileRadius   = float32(2)
)

type groupDragPayload struct {
	GroupID string
}

func (a *App) reconciledLauncherLayout() launcher.Layout {
	l := a.launcherLayout
	l.GridCols = launcher.NormalizeGridCols(a.setLauncherGridCols)
	return launcher.Reconcile(l, a.managed)
}

func (a *App) scheduleLauncherSave(snapshot launcher.Layout) {
	a.launcherSaveMu.Lock()
	a.launcherSavePending = &snapshot
	if a.launcherSaveRunning {
		a.launcherSaveMu.Unlock()
		return
	}
	a.launcherSaveRunning = true
	a.launcherSaveMu.Unlock()

	a.runAsync(func() {
		for {
			a.launcherSaveMu.Lock()
			next := a.launcherSavePending
			a.launcherSavePending = nil
			if next == nil {
				a.launcherSaveRunning = false
				a.launcherSaveMu.Unlock()
				return
			}
			a.launcherSaveMu.Unlock()

			if err := a.launcherSvc.Save(*next); err != nil {
				logger.Warn("保存启动器布局失败: %v", err)
			}
		}
	})
}

func (a *App) mutateLauncherLayout(fn func(launcher.Layout) launcher.Layout) {
	base := a.reconciledLauncherLayout()
	updated := fn(base)
	updated.GridCols = launcher.NormalizeGridCols(a.setLauncherGridCols)
	a.launcherLayout = launcher.Reconcile(updated, a.managed)
	if a.launcherSvc != nil {
		a.scheduleLauncherSave(a.launcherLayout)
	}
	a.invalidateBothWindows()
}

func (a *App) groupDisplayName(g launcher.TileGroup, tr i18n.Strings) string {
	if g.ID == launcher.DefaultGroupID && strings.TrimSpace(g.Title) == "" {
		return tr.LauncherDefaultGroup
	}
	if strings.TrimSpace(g.Title) == "" {
		return tr.LauncherDefaultGroup
	}
	return g.Title
}

func (a *App) findLaunchPreset(sw model.Software, presetID string) (model.LaunchPreset, bool) {
	if presetID == "" {
		return model.LaunchPreset{}, false
	}
	for _, pr := range sw.LaunchPresets {
		if pr.ID == presetID {
			return pr, true
		}
	}
	return model.LaunchPreset{}, false
}

func (a *App) tileExecPath(tile launcher.TileConfig, sw model.Software) string {
	if tile.IsPreset() {
		if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok {
			return software.ResolveSoftwareExecutablePath(sw, pr.ExecutablePath)
		}
	}
	return sw.ExecutablePath
}

func (a *App) tileDisplayName(tile launcher.TileConfig, sw model.Software, tr i18n.Strings) string {
	if tile.IsFolder() {
		if name := strings.TrimSpace(tile.Name); name != "" {
			return name
		}
		return tr.LauncherFolderDefaultName
	}
	if lbl := strings.TrimSpace(tile.Name); lbl != "" {
		return lbl
	}
	if tile.IsPreset() {
		if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok && strings.TrimSpace(pr.Name) != "" {
			return pr.Name
		}
	}
	return a.displayNameFor(sw)
}

func (a *App) launchFromLauncher(sw model.Software, fromOverlay bool) {
	a.launchSoftware(sw, "")
	if fromOverlay && a.setLauncherHideOnLaunch && !a.launcherOverlayPinned {
		a.HideFloatingLauncher()
	}
}

func (a *App) launchTile(tile launcher.TileConfig, sw model.Software, fromOverlay bool) {
	if tile.IsPreset() {
		if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok {
			a.launchSoftwareWithPreset(sw, pr)
			if fromOverlay && a.setLauncherHideOnLaunch && !a.launcherOverlayPinned {
				a.HideFloatingLauncher()
			}
			return
		}
	}
	a.launchFromLauncher(sw, fromOverlay)
}

func (a *App) launcherPageView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	winW, _ := c.Size()
	sideW := float32(204)
	if !a.sidebarOpen {
		sideW = 56
	}
	availW := winW - sideW - 88
	if availW <= 0 {
		availW = 720
	}

	layout := a.reconciledLauncherLayout()
	visibleCount := launcher.CountVisibleTiles(layout)
	hiddenCount := len(layout.HiddenIDs)

	// 收集包含快捷启动方式的已托管软件，用于工具栏「快捷启动」快速固定菜单
	var presetApps []model.Software
	for _, sw := range a.managed {
		if len(sw.LaunchPresets) > 0 {
			presetApps = append(presetApps, sw)
		}
	}

	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	ui.Column(c).Fill().Padding(20, 24).Gap(12).Children(func() {
		// 顶部标题与操作栏
		a.launcherHeaderBar(c, layout, visibleCount, hiddenCount, presetApps, cols)

		// 搜索与交互提示条
		var searchSubmitted bool
		if !a.homeLoading && !a.homeNotConfigured && len(a.managed) > 0 {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				searchSubmitted = a.launcherSearchField(c, "launcher-page-search", &a.launcherPage, tr.LauncherSearchPlaceholder, 250)

				ui.Spacer(c)
				ui.Text(c, tr.LauncherKeyboardHint).FontSize(11).TextColor(t.TextMuted).SingleLine()
			})
			if a.launcherBatchMode {
				a.launcherBatchBar(c, layout, cols)
			}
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

		default:
			boardSurfaceBg := ui.Hex("#e8eaee")
			if t.Dark {
				boardSurfaceBg = ui.Hex("#181a21")
			}
			ui.Column(c).Grow(1).MinHeight(0).Padding(14, 16).Radius(10).
				Background(boardSurfaceBg).Border(1, p.cardBorder).Children(func() {
				a.renderLauncherBoard(c, &a.launcherPage, false, availW, searchSubmitted)
			})
		}
	})
}

func (a *App) launcherHeaderBar(
	c *ui.Context,
	layout launcher.Layout,
	visibleCount, hiddenCount int,
	presetApps []model.Software,
	cols int,
) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	row := ui.Row(c.Key("launcher-header-bar")).Gap(10).AlignItems(ui.Center)

	winW, _ := c.Size()
	sideW := float32(204)
	if !a.sidebarOpen {
		sideW = 56
	}
	headerAvailW := winW - sideW - 49
	if headerAvailW <= 0 {
		headerAvailW = row.Bounds().W
	}
	if headerAvailW <= 0 {
		headerAvailW = 760
	}

	row.Children(func() {
		ui.Text(c, tr.LauncherTitle).FontSize(22).Bold().SingleLine()
		if visibleCount > 0 {
			ui.Badge(c, strconv.Itoa(visibleCount)).Background(p.subtleBg).TextColor(t.Text)
		}
		ui.Spacer(c)

		if a.launcherBatchMode {
			if ui.PrimaryButton(c.Key("btn-launcher-batch-finish"), "").Children(func() {
				ui.Icon(c, iconCheck).FontSize(14)
				ui.Text(c, tr.Finish).SingleLine()
			}).Clicked() {
				a.exitLauncherBatchMode()
			}
			return
		}

		setCols := func(nextCols int) {
			if cols == nextCols {
				return
			}
			a.setLauncherGridCols = nextCols
			_ = a.settingsSvc.SaveLauncherGridCols(nextCols)
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetGridCols(cur, nextCols)
			})
		}

		// 估算左侧标题区与右侧主按钮「悬浮面板」所占宽度，动态计算可展开的工具栏按钮预算
		titleW, _ := c.MeasureText(0, ui.Span{Text: tr.LauncherTitle, Size: 22, Weight: 700})
		if titleW <= 0 {
			titleW = float32(len([]rune(tr.LauncherTitle))) * 22
		}
		leftW := titleW
		if visibleCount > 0 {
			leftW += 10 + 36
		}
		popTextW, _ := c.MeasureText(0, ui.Span{Text: tr.LauncherOpenFloating, Size: 13})
		if popTextW <= 0 {
			popTextW = float32(len([]rune(tr.LauncherOpenFloating))) * 13
		}
		popBtnW := 10 + 14 + 6 + popTextW + 28
		minSpacerW := float32(20)
		toolbarBudget := headerAvailW - leftW - minSpacerW - popBtnW

		type toolbarItem struct {
			width      float32
			render     func(hasNextInline bool)
			renderMenu func(m *ui.Menu)
		}

		var items []toolbarItem

		// 1. 网格列数分段切换器（6 列 / 8 列）
		col6Label := i18n.Fmt(tr.LauncherGridColsFmt, 6)
		col8Label := i18n.Fmt(tr.LauncherGridColsFmt, 8)
		items = append(items, toolbarItem{
			width: 87, // 66px 分段控件 + 10px 间距 + 1px 分隔线 + 10px 间距
			render: func(hasNextInline bool) {
				ui.Row(c.Key("launcher-cols-seg")).Padding(3).Radius(8).
					Background(p.subtleBg).Border(1, p.cardBorder).Gap(2).AlignItems(ui.Center).Children(func() {
					segBtn := func(key, text, tip string, active bool) bool {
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
							txt := ui.Text(c, text).FontSize(12).TextColor(fg).SingleLine()
							if active {
								txt.Bold()
							}
						})
						return b.Clicked()
					}
					if segBtn("btn-launcher-cols-6", "6", col6Label, cols == 6) {
						setCols(6)
					}
					if segBtn("btn-launcher-cols-8", "8", col8Label, cols == 8) {
						setCols(8)
					}
				})
				if hasNextInline {
					verticalSep(c)
				}
			},
			renderMenu: func(m *ui.Menu) {
				if cols == 8 {
					if m.Item(col6Label).Icon(menuIconGrid).Chosen() {
						setCols(6)
					}
				} else {
					if m.Item(col8Label).Icon(menuIconGrid).Chosen() {
						setCols(8)
					}
				}
			},
		})

		// 2. 快捷启动预设固定菜单
		hasPresets := len(presetApps) > 0
		presetAppsCopy := slices.Clone(presetApps)
		layoutCopy := layout
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				presetBtn := ui.ButtonBase(c.Key("btn-launcher-presets")).Size(30, 30).Radius(6).Center().
					Disabled(!hasPresets).Label(tr.LauncherPinPresetToolbar)
				if hasPresets {
					presetBtn.Tooltip(tr.LauncherPinPresetMenu)
				} else {
					presetBtn.Tooltip(tr.LauncherPinPresetEmptyTip)
				}
				fg := applyHoverIconStyle(presetBtn, t, !hasPresets, false, nil)
				if !hasPresets {
					fg = t.TextMuted.Alpha(0.45)
				}
				presetBtn.Children(func() {
					ui.Icon(c, iconTerminal).FontSize(15).TextColor(fg)
				})
				if hasPresets {
					presetBtn.PopoverMenuButton(func(m *ui.Menu) {
						a.populatePinPresetsMenu(m, presetAppsCopy, layoutCopy, cols)
					}, ui.PopoverMenuButtonOptions{
						At:   ui.AnchorBottomEnd,
						Self: ui.AnchorTopEnd,
					})
				}
			},
			renderMenu: func(m *ui.Menu) {
				sub := m.Submenu(tr.LauncherPinPresetToolbar, func(subMenu *ui.Menu) {
					a.populatePinPresetsMenu(subMenu, presetAppsCopy, layoutCopy, cols)
				}).Icon(menuIconTerminal)
				if !hasPresets {
					sub.Disabled(true)
				}
			},
		})

		// 3. 已隐藏磁贴管理
		hiddenLabel := tr.LauncherHiddenApps
		if hiddenCount > 0 {
			hiddenLabel = i18n.Fmt(tr.LauncherHiddenAppsFmt, hiddenCount)
		}
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				hiddenBtn := ui.ButtonBase(c.Key("btn-launcher-hidden")).Size(30, 30).Radius(6).Center().
					Label(hiddenLabel).Tooltip(hiddenLabel)
				fg := applyHoverIconStyle(hiddenBtn, t, false, false, nil)
				hiddenBtn.Children(func() {
					ui.Icon(c, iconEyeOff).FontSize(15).TextColor(fg)
					if hiddenCount > 0 {
						ui.Box(c.Key("btn-launcher-hidden-dot")).Size(6, 6).Radius(3).
							Absolute().Top(4).Right(4).Background(t.Accent).PassThrough()
					}
				})
				if hiddenBtn.Clicked() {
					a.openHiddenTilesModal(false)
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(hiddenLabel).Icon(menuIconEyeOff).Chosen() {
					a.openHiddenTilesModal(false)
				}
			},
		})

		// 4. 批量管理
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-launcher-batch", iconCheckSquare, tr.BatchManage, visibleCount == 0, false, nil).Clicked() {
					a.enterLauncherBatchMode()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.BatchManage).Icon(menuIconCheckSquare).Disabled(visibleCount == 0).Chosen() {
					a.enterLauncherBatchMode()
				}
			},
		})

		// 5. 新建分组
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-launcher-new-group", iconPlus, tr.LauncherNewGroup, false, false, nil).Clicked() {
					a.openCreateGroupModal(false)
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.LauncherNewGroup).Icon(menuIconPlus).Chosen() {
					a.openCreateGroupModal(false)
				}
			},
		})

		// 6. 添加外部文件夹
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-launcher-ext-folder", iconExternalLink, tr.LauncherAddExternalFolder, false, false, nil).Clicked() {
					a.startAddExternalFolderPicker()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.LauncherAddExternalFolder).Icon(menuIconExternalLink).Chosen() {
					a.startAddExternalFolderPicker()
				}
			},
		})

		// 7. 刷新
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				if iconButton(c, "btn-launcher-refresh", iconRefresh, tr.Refresh, false, false, nil).Clicked() {
					a.reloadHome()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if m.Item(tr.Refresh).Icon(menuIconRefresh).Chosen() {
					a.reloadHome()
				}
			},
		})

		var totalW float32
		for _, it := range items {
			totalW += it.width
		}

		inlineCount := len(items)
		if totalW > toolbarBudget {
			const moreBtnW = float32(40)
			budget := toolbarBudget - moreBtnW
			var used float32
			inlineCount = 0
			for _, it := range items {
				if used+it.width <= budget {
					used += it.width
					inlineCount++
				} else {
					break
				}
			}
		}

		overflowItems := items[inlineCount:]
		hasMoreBtn := len(overflowItems) > 0
		for i := 0; i < inlineCount; i++ {
			hasNext := i+1 < inlineCount || hasMoreBtn
			items[i].render(hasNext)
		}

		// 当空间不足导致部分工具栏按钮未完全显示时，自动收纳进「...」更多菜单
		if hasMoreBtn {
			moreBtn := ui.ButtonBase(c.Key("btn-launcher-more")).Size(30, 30).Radius(6).Center().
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

		// 右侧唯一主按钮：呼出悬浮面板
		if ui.PrimaryButton(c.Key("btn-launcher-popout"), "").Children(func() {
			ui.Icon(c, iconTiles).FontSize(14)
			ui.Text(c, tr.LauncherOpenFloating).SingleLine()
		}).Clicked() {
			a.ShowFloatingLauncher()
		}
	})
}

func (a *App) launcherBatchBar(c *ui.Context, layout launcher.Layout, cols int) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	managedByID := make(map[string]model.Software, len(a.managed))
	for _, sw := range a.managed {
		managedByID[sw.ID] = sw
	}

	var selectableIDs []string
	trimmedQuery := strings.TrimSpace(a.launcherPage.searchQuery)
	if trimmedQuery != "" {
		matched := launcher.FilterTiles(layout, managedByID, trimmedQuery, a.displayNameFor)
		for _, tl := range matched {
			if tid := tl.EffectiveID(); tid != "" {
				selectableIDs = append(selectableIDs, tid)
			}
		}
	} else {
		for _, g := range layout.Groups {
			if g.Collapsed {
				continue
			}
			for _, tl := range g.Tiles {
				if tid := tl.EffectiveID(); tid != "" {
					selectableIDs = append(selectableIDs, tid)
				}
			}
		}
	}

	selectedIDs, nonFolderSelectedIDs := a.launcherBatchSelectedIDs(layout)
	selectedCount := len(selectedIDs)

	ui.Row(c.Key("launcher-batch-bar")).Padding(10, 14).Radius(10).Background(p.accentTint).
		Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Icon(c, iconCheckSquare).FontSize(15).TextColor(t.Accent)
		ui.Text(c, i18n.Fmt(tr.BatchSelectedCountFmt, selectedCount)).FontSize(13).Bold().TextColor(t.Text)

		if ui.Button(c.Key("lbatch-sel-all"), tr.BatchSelectAll).
			Disabled(len(selectableIDs) == 0).Clicked() {
			if a.launcherBatchSelected == nil {
				a.launcherBatchSelected = make(map[string]bool)
			}
			for _, id := range selectableIDs {
				a.launcherBatchSelected[id] = true
			}
		}
		if ui.Button(c.Key("lbatch-invert"), tr.BatchInvertSelection).
			Disabled(len(selectableIDs) == 0).Clicked() {
			if a.launcherBatchSelected == nil {
				a.launcherBatchSelected = make(map[string]bool)
			}
			for _, id := range selectableIDs {
				if a.launcherBatchSelected[id] {
					delete(a.launcherBatchSelected, id)
				} else {
					a.launcherBatchSelected[id] = true
				}
			}
		}
		if ui.Button(c.Key("lbatch-clear"), tr.BatchClearSelection).
			Disabled(selectedCount == 0).Clicked() {
			a.launcherBatchSelected = make(map[string]bool)
		}

		ui.Spacer(c)

		// 1. 移动到分组
		moveBtn := ui.Button(c.Key("lbatch-move"), "").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(c, iconFolder).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, tr.BatchMoveToGroup).SingleLine()
			ui.Icon(c, iconDown).FontSize(12).TextColor(t.TextMuted)
		})
		if selectedCount > 0 {
			idsCopy := slices.Clone(selectedIDs)
			groupsCopy := slices.Clone(layout.Groups)
			moveBtn.PopoverMenuButton(func(m *ui.Menu) {
				for _, g := range groupsCopy {
					gid := g.ID
					gName := a.groupDisplayName(g, tr)
					if m.Item(gName).Icon(menuIconFolder).Chosen() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.MoveTilesToGroup(cur, idsCopy, gid, cols)
						})
						a.launcherBatchSelected = make(map[string]bool)
						a.toast(tr.Success, i18n.Fmt(tr.BatchMovedToGroupFmt, len(idsCopy), gName))
					}
				}
				m.Separator()
				if m.Item(tr.BatchNewGroupAndMove).Icon(menuIconPlus).Chosen() {
					a.openBatchNewGroupModal("launcher", idsCopy)
				}
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		}

		// 2. 调整尺寸
		sizeBtn := ui.Button(c.Key("lbatch-size"), "").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(c, iconTiles).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, tr.BatchTileSize).SingleLine()
			ui.Icon(c, iconDown).FontSize(12).TextColor(t.TextMuted)
		})
		if selectedCount > 0 {
			idsCopy := slices.Clone(selectedIDs)
			sizeBtn.PopoverMenuButton(func(m *ui.Menu) {
				sizeItems := []struct {
					label string
					size  launcher.TileSize
				}{
					{tr.LauncherTileSizeSmall, launcher.TileSizeSmall},
					{tr.LauncherTileSizeMedium, launcher.TileSizeMedium},
					{tr.LauncherTileSizeWide, launcher.TileSizeWide},
					{tr.LauncherTileSizeLarge, launcher.TileSizeLarge},
				}
				for _, item := range sizeItems {
					sz := item.size
					if m.Item(item.label).Chosen() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.SetTilesSize(cur, idsCopy, sz, cols)
						})
					}
				}
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		}

		// 3. 调整配色
		colorBtn := ui.Button(c.Key("lbatch-color"), "").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(c, iconPalette).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, tr.BatchTileColor).SingleLine()
			ui.Icon(c, iconDown).FontSize(12).TextColor(t.TextMuted)
		})
		if selectedCount > 0 {
			idsCopy := slices.Clone(selectedIDs)
			colorBtn.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item(tr.LauncherTileColorDefault).Chosen() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.SetTilesColor(cur, idsCopy, "")
					})
				}
				if m.Item(tr.LauncherTileColorAccent).Chosen() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.SetTilesColor(cur, idsCopy, launcher.ColorAccent)
					})
				}
				m.Separator()
				for i, hexCol := range launcher.PresetTileColors {
					colSpec := hexCol
					lbl := hexCol
					if i < len(tr.BatchColorPresets) && tr.BatchColorPresets[i] != "" {
						lbl = tr.BatchColorPresets[i]
					}
					if m.Item(lbl).Chosen() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.SetTilesColor(cur, idsCopy, colSpec)
						})
					}
				}
			}, ui.PopoverMenuButtonOptions{
				At:   ui.AnchorBottomEnd,
				Self: ui.AnchorTopEnd,
			})
		}

		// 4. 合并为磁贴文件夹
		if ui.Button(c.Key("lbatch-merge"), "").Disabled(len(nonFolderSelectedIDs) < 2).Children(func() {
			ui.Icon(c, iconFolder).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, tr.BatchMergeFolder).SingleLine()
		}).Clicked() {
			nfCopy := slices.Clone(nonFolderSelectedIDs)
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.MergeTilesIntoFolder(cur, nfCopy, "", cols)
			})
			a.launcherBatchSelected = make(map[string]bool)
			a.toast(tr.Success, i18n.Fmt(tr.BatchMergeFolderDoneFmt, len(nfCopy)))
		}

		// 5. 批量隐藏
		if ui.Button(c.Key("lbatch-hide"), "").Disabled(selectedCount == 0).
			TextColor(t.Danger).Children(func() {
			ui.Icon(c, iconEyeOff).FontSize(14).TextColor(t.Danger)
			ui.Text(c, tr.LauncherTileHide).TextColor(t.Danger).SingleLine()
		}).Clicked() {
			idsCopy := slices.Clone(selectedIDs)
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.HideTiles(cur, idsCopy, cols)
			})
			a.launcherBatchSelected = make(map[string]bool)
			a.toast(tr.Success, i18n.Fmt(tr.BatchHiddenInLauncherFmt, len(idsCopy)))
		}
	})
}

func (a *App) populatePinPresetsMenu(m *ui.Menu, apps []model.Software, layout launcher.Layout, cols int) {
	for _, sw := range apps {
		swCopy := sw
		m.Submenu(a.displayNameFor(swCopy), func(sub *ui.Menu) {
			for _, pr := range swCopy.LaunchPresets {
				prCopy := pr
				pinned := launcher.IsPresetPinned(layout, swCopy.ID, prCopy.ID)
				item := sub.Item(prCopy.Name).Checked(pinned)
				if prCopy.Args != "" {
					item.Subtitle(prCopy.Args).Tooltip(prCopy.Args)
				}
				if item.Chosen() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						if pinned {
							return launcher.UnpinPresetTile(cur, swCopy.ID, prCopy.ID, cols)
						}
						return launcher.PinPresetTile(cur, swCopy.ID, prCopy.ID, launcher.DefaultGroupID, cols)
					})
				}
			}
		}).Icon(menuIconTerminal)
	}
}

func (a *App) launcherSearchField(c *ui.Context, key string, st *launcherViewState, placeholder string, width float32) bool {
	t := c.Theme()
	row := ui.Row(c.Key(key)).Height(32).Padding(0, 8).Radius(t.Radius).
		Background(t.Surface).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorText)
	if width > 0 {
		row.Width(width)
	} else {
		row.Grow(1).MinWidth(0)
	}
	var in ui.Element
	row.Children(func() {
		ui.Icon(c, iconSearch).FontSize(14).TextColor(t.TextMuted).Shrink(0)
		in = ui.TextInputBase(c.Key(key+"-input"), &st.searchQuery).
			Placeholder(placeholder).Label(placeholder).Search().Grow(1).MinWidth(0)
		if st.focusSearch {
			st.focusSearch = false
			in.Focus()
		}
		// 搜索框为空时拦截左右方向键并转发为磁贴空间导航，避免空输入框吞掉光标移动键
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == 0 && (k.Key == ui.KeyLeft || k.Key == ui.KeyRight) && strings.TrimSpace(k.Text()) == "" {
				if k.Key == ui.KeyLeft {
					st.pendingNavDir = launcher.DirLeft
				} else {
					st.pendingNavDir = launcher.DirRight
				}
				st.hasPendingNavDir = true
				return true
			}
			return false
		})
		if st.searchQuery != "" {
			clearBtn := ui.ButtonBase(c.Key(key+"-clear")).Size(16, 16).Radius(8).
				Center().Cursor(ui.CursorPointer).Label(a.tr().ClearFilter)
			clearColor := applyHoverIconStyle(clearBtn, t, false, false, nil)
			clearBtn.Children(func() {
				ui.Icon(c, iconX).FontSize(10).TextColor(clearColor)
			})
			if clearBtn.Clicked() {
				st.searchQuery = ""
				st.selectedID = ""
				in.Focus()
			}
		}
	})
	if in.Focused() {
		row.Border(1.5, t.Accent)
	} else {
		row.Border(1, t.Border)
	}
	if row.Clicked() {
		in.Focus()
	}
	return in.Submitted()
}

func (a *App) renderLauncherBoard(c *ui.Context, st *launcherViewState, isOverlay bool, availW float32, searchSubmitted bool) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	if st.groupGridRects == nil {
		st.groupGridRects = make(map[string]ui.Rect)
	}
	if st.tileRects == nil {
		st.tileRects = make(map[string]ui.Rect)
	}

	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	gridW, _ := launcher.GridPixelSize(cols, 1, tileGridUnit, tileGridGap)

	managedByID := make(map[string]model.Software, len(a.managed))
	for _, sw := range a.managed {
		managedByID[sw.ID] = sw
	}
	baseLayout := a.reconciledLauncherLayout()

	trimmedQuery := strings.TrimSpace(st.searchQuery)
	if trimmedQuery == "" && launcher.CountVisibleTiles(baseLayout) == 0 {
		ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
			ui.Column(c).MaxWidth(420).Padding(28, 32).Gap(12).Radius(14).
				Background(p.card).Border(1, p.cardBorder).Shadow(0, 2, 10, 0, p.shadow).
				Center().Children(func() {
				ui.Box(c).Size(54, 54).Radius(14).Background(p.subtleBg).Center().Children(func() {
					ui.Icon(c, iconTiles).FontSize(26).TextColor(t.Accent)
				})
				ui.Text(c, tr.LauncherEmptyTitle).FontSize(16).Bold().TextAlign(ui.Center)
				ui.Text(c, tr.LauncherEmptyHint).FontSize(12).TextColor(t.TextMuted).TextAlign(ui.Center)
				if len(baseLayout.HiddenIDs) > 0 {
					if ui.Button(c.Key("launcher-empty-hidden"), i18n.Fmt(tr.LauncherHiddenAppsFmt, len(baseLayout.HiddenIDs))).Clicked() {
						a.openHiddenTilesModal(isOverlay)
					}
				}
			})
		})
		return
	}

	// 计算拖拽实时避让预览与 500ms 磁贴文件夹合并判定
	displayLayout := baseLayout
	var dragFloatX, dragFloatY float32
	var draggedTilePtr *launcher.TileConfig
	var placeholderGroupID string
	var placeholderCol, placeholderRow int
	hasPlaceholder := false

	if st.drag.active && trimmedQuery == "" {
		draggedTilePtr, _ = launcher.FindTileByID(baseLayout, st.drag.tileID)
		if draggedTilePtr == nil {
			st.drag = tileDragState{}
		} else {
			dragFloatX = st.drag.startWinX + st.drag.accumDX
			dragFloatY = st.drag.startWinY + st.drag.accumDY
			floatCX := dragFloatX + st.drag.tileW/2
			floatCY := dragFloatY + st.drag.tileH/2

			targetGID := a.resolveDropGroup(baseLayout, st, floatCX, floatCY)
			gr := st.groupGridRects[targetGID]
			snapCol := int(math.Round(float64((dragFloatX - gr.X) / (tileGridUnit + tileGridGap))))
			snapRow := int(math.Round(float64((dragFloatY - gr.Y) / (tileGridUnit + tileGridGap))))

			// 500ms 磁贴合并文件夹探测（基于基准静态坐标计算中心热区，避免目标磁贴因避让而移走）
			candID := ""
			if !draggedTilePtr.IsFolder() {
				for _, g := range baseLayout.Groups {
					if g.ID != targetGID || g.Collapsed {
						continue
					}
					for _, other := range g.Tiles {
						oid := other.EffectiveID()
						if oid == st.drag.tileID {
							continue
						}
						ocw, orh := launcher.TileSpan(other.Size)
						opx, opy, opw, oph := launcher.TilePixelRect(other.X, other.Y, ocw, orh, tileGridUnit, tileGridGap)
						ox, oy := gr.X+opx, gr.Y+opy
						mx0, mx1 := ox+opw*0.26, ox+opw*0.74
						my0, my1 := oy+oph*0.26, oy+oph*0.74
						if floatCX >= mx0 && floatCX <= mx1 && floatCY >= my0 && floatCY <= my1 {
							candID = oid
							break
						}
					}
					break
				}
			}

			if candID != "" {
				if st.drag.mergeCandidateID != candID {
					st.drag.mergeCandidateID = candID
					st.drag.mergeHoverSince = c.Now()
					st.drag.mergeReady = false
				}
				elapsed := c.Now().Sub(st.drag.mergeHoverSince)
				if elapsed >= 500*time.Millisecond {
					st.drag.mergeReady = true
				} else {
					c.After(500*time.Millisecond - elapsed + 15*time.Millisecond)
				}
			} else {
				st.drag.mergeCandidateID = ""
				st.drag.mergeReady = false
			}

			previewLayout, px, py := launcher.PreviewMoveTile(baseLayout, st.drag.tileID, targetGID, snapCol, snapRow, cols)
			switch {
			case candID == "":
				displayLayout = previewLayout
				st.drag.targetGroupID = targetGID
				st.drag.targetCol = px
				st.drag.targetRow = py
				st.drag.hasTarget = true
				placeholderGroupID = targetGID
				placeholderCol = px
				placeholderRow = py
				hasPlaceholder = true
			case !st.drag.mergeReady:
				st.drag.targetGroupID = targetGID
				st.drag.targetCol = px
				st.drag.targetRow = py
				st.drag.hasTarget = true
			default:
				st.drag.hasTarget = false
			}
		}
	}

	// 构建统一的键盘空间导航坐标表与磁贴索引
	var navItems []launcher.NavItem
	tileByID := make(map[string]launcher.TileConfig)
	var searchPlaced []launcher.PlacedTile
	var searchRows int

	if trimmedQuery != "" {
		matched := launcher.FilterTiles(baseLayout, managedByID, trimmedQuery, a.displayNameFor)
		if len(matched) == 0 {
			if emptySearchView(c, tr.LauncherNoSearchResults, tr.NoMatchingResultsHint, tr.ClearFilter) {
				st.searchQuery = ""
				st.selectedID = ""
			}
			return
		}
		searchPlaced, searchRows = launcher.PackTiles(matched, cols)
		for _, pt := range searchPlaced {
			x, y, w, h := launcher.TileRect(pt, tileGridUnit, tileGridGap)
			tid := pt.Tile.EffectiveID()
			tileByID[tid] = pt.Tile
			navItems = append(navItems, launcher.NavItem{
				TileID: tid,
				X:      x,
				Y:      y,
				W:      w,
				H:      h,
			})
		}
	} else {
		for gi, g := range displayLayout.Groups {
			if g.Collapsed {
				continue
			}
			gr, hasGR := st.groupGridRects[g.ID]
			baseX := float32(gi) * (gridW + 24)
			baseY := float32(0)
			if hasGR {
				baseX = gr.X
				baseY = gr.Y
			}
			for _, tl := range g.Tiles {
				if tl.IsFolder() {
					continue
				}
				cw, rh := launcher.TileSpan(tl.Size)
				px, py, pw, ph := launcher.TilePixelRect(tl.X, tl.Y, cw, rh, tileGridUnit, tileGridGap)
				tid := tl.EffectiveID()
				tileByID[tid] = tl
				navItems = append(navItems, launcher.NavItem{
					TileID: tid,
					X:      baseX + px,
					Y:      baseY + py,
					W:      pw,
					H:      ph,
				})
			}
		}
	}

	// 保持选中项有效
	selectedValid := false
	for _, it := range navItems {
		if it.TileID == st.selectedID {
			selectedValid = true
			break
		}
	}
	if !selectedValid {
		if trimmedQuery != "" && len(navItems) > 0 {
			st.selectedID = navItems[0].TileID
		} else {
			st.selectedID = ""
		}
	}

	// 键盘导航、回车启动与 Escape 处理（仅无活跃弹窗且非编辑组名时）
	modalActive := a.anyModalOpen()
	if isOverlay {
		modalActive = a.hasOverlayModalOpen()
	}
	inBatchMode := !isOverlay && a.launcherBatchMode
	if !modalActive && st.editingGroupID == "" && !st.editingFolderTitle {
		if st.hasPendingNavDir {
			dir := st.pendingNavDir
			st.hasPendingNavDir = false
			if len(navItems) > 0 {
				st.selectedID = launcher.NavigateSpatial(navItems, st.selectedID, dir)
			}
		}
		if !inBatchMode && (searchSubmitted || c.Shortcut(0, ui.KeyEnter)) && len(navItems) > 0 {
			targetID := st.selectedID
			if targetID == "" {
				targetID = navItems[0].TileID
			}
			if tl, ok := tileByID[targetID]; ok {
				if sw, hasSw := managedByID[tl.SoftwareID]; hasSw {
					a.launchTile(tl, sw, isOverlay)
					return
				}
			}
		}
		if c.Shortcut(0, ui.KeyDown) && len(navItems) > 0 {
			st.selectedID = launcher.NavigateSpatial(navItems, st.selectedID, launcher.DirDown)
		} else if c.Shortcut(0, ui.KeyUp) && len(navItems) > 0 {
			st.selectedID = launcher.NavigateSpatial(navItems, st.selectedID, launcher.DirUp)
		}
		if !c.FocusTakesText() || trimmedQuery == "" {
			if c.Shortcut(0, ui.KeyRight) && len(navItems) > 0 {
				st.selectedID = launcher.NavigateSpatial(navItems, st.selectedID, launcher.DirRight)
			} else if c.Shortcut(0, ui.KeyLeft) && len(navItems) > 0 {
				st.selectedID = launcher.NavigateSpatial(navItems, st.selectedID, launcher.DirLeft)
			}
		}
		if c.Shortcut(0, ui.KeyEscape) {
			if st.expandedFolderID != "" {
				st.expandedFolderID = ""
			} else if trimmedQuery != "" {
				st.searchQuery = ""
				st.selectedID = ""
			} else if isOverlay {
				a.HideFloatingLauncher()
				return
			}
		}
	}

	// 面板级光标位置跟踪，用于驱动 Fluent Reveal Highlight
	boardHost := ui.Column(c).Grow(1).MinHeight(0)
	localMX, localMY, pointerOver := boardHost.PointerPosition()
	boardBounds := boardHost.LayoutBounds()
	winMX := boardBounds.X + localMX
	winMY := boardBounds.Y + localMY

	scrollKey := "launcher-page-scroll"
	if isOverlay {
		scrollKey = "launcher-overlay-scroll"
	}

	boardHost.Children(func() {
		ui.Scroll(c.Key(scrollKey)).TrackScroll(&st.scrollState).Grow(1).Children(func() {
			if trimmedQuery != "" {
				_, gh := launcher.GridPixelSize(cols, searchRows, tileGridUnit, tileGridGap)
				sGridW, _ := launcher.GridPixelSize(cols, 1, tileGridUnit, tileGridGap)
				board := ui.Box(c.Key("launcher-search-grid")).Size(sGridW, gh)
				board.Children(func() {
					for _, pt := range searchPlaced {
						if sw, ok := managedByID[pt.Tile.SoftwareID]; ok {
							x, y, w, h := launcher.TileRect(pt, tileGridUnit, tileGridGap)
							a.renderTileCard(c, st, isOverlay, "", pt.Tile, sw, x, y, w, h, baseLayout, managedByID, cols, false, pointerOver, winMX, winMY)
						}
					}
				})
				return
			}

			// 多列瀑布流（最短列优先）排布分组容器：同列较短分组下方自动由后续分组补齐，避免邻列高度差产生大块空白
			const groupColGap = float32(24)
			boardW := boardBounds.W
			if boardW <= 0 {
				boardW = availW
			}
			groupCols := launcher.ComputeGroupColumns(boardW-8, gridW, groupColGap)
			estimateGroupH := func(g launcher.TileGroup) float32 {
				if g.Collapsed {
					return 30
				}
				rows := launcher.GroupGridRows(g.Tiles)
				if rows < 2 {
					rows = 2
				}
				_, gh := launcher.GridPixelSize(cols, rows, tileGridUnit, tileGridGap)
				h := 30 + 6 + gh
				if st.expandedFolderID != "" {
					for _, tl := range g.Tiles {
						if tl.IsFolder() && tl.EffectiveID() == st.expandedFolderID {
							h += 140
							break
						}
					}
				}
				return h
			}
			colAssignments := launcher.DistributeGroupsToColumns(baseLayout.Groups, groupCols, estimateGroupH)
			colKeyPrefix := "lcol-"
			if isOverlay {
				colKeyPrefix = "ov-lcol-"
			}
			totalGroups := len(displayLayout.Groups)
			ui.Row(c).Gap(groupColGap).Padding(2, 4, 20, 0).AlignItems(ui.Start).Children(func() {
				for colIdx, groupIndices := range colAssignments {
					ui.Column(c.Key(colKeyPrefix + strconv.Itoa(colIdx))).Width(gridW).Gap(20).Children(func() {
						for _, gIdx := range groupIndices {
							if gIdx < 0 || gIdx >= len(displayLayout.Groups) {
								continue
							}
							g := displayLayout.Groups[gIdx]
							a.renderLauncherGroup(
								c, st, isOverlay, g, totalGroups,
								baseLayout, cols, gridW, managedByID,
								hasPlaceholder && placeholderGroupID == g.ID, placeholderCol, placeholderRow,
								pointerOver, winMX, winMY,
							)
						}
					})
				}
			})
		})
	})

	// 悬浮绘制正在拖拽的磁贴（置于窗口顶层 Overlay，跟随光标平滑移动）
	if st.drag.active && draggedTilePtr != nil && trimmedQuery == "" {
		dt := *draggedTilePtr
		var dsw model.Software
		if !dt.IsFolder() {
			dsw = managedByID[dt.SoftwareID]
		}
		ui.Overlay(c, func() {
			a.renderFloatingDraggedTile(c, st, dt, dsw, dragFloatX, dragFloatY, st.drag.tileW, st.drag.tileH, managedByID)
		})
	}
}

func (a *App) resolveDropGroup(layout launcher.Layout, st *launcherViewState, cx, cy float32) string {
	bestID := ""
	bestDist := float32(math.MaxFloat32)
	for _, g := range layout.Groups {
		if g.Collapsed {
			continue
		}
		gr, ok := st.groupGridRects[g.ID]
		if !ok {
			continue
		}
		if cx >= gr.X-16 && cx <= gr.X+gr.W+16 && cy >= gr.Y-36 && cy <= gr.Y+gr.H+48 {
			return g.ID
		}
		gcx := gr.X + gr.W/2
		gcy := gr.Y + gr.H/2
		dx := cx - gcx
		dy := cy - gcy
		d := dx*dx + dy*dy
		if d < bestDist {
			bestDist = d
			bestID = g.ID
		}
	}
	if bestID != "" {
		return bestID
	}
	if len(layout.Groups) > 0 {
		return layout.Groups[0].ID
	}
	return launcher.DefaultGroupID
}

func (a *App) renderLauncherGroup(
	c *ui.Context,
	st *launcherViewState,
	isOverlay bool,
	g launcher.TileGroup,
	totalGroups int,
	baseLayout launcher.Layout,
	cols int,
	gridW float32,
	managedByID map[string]model.Software,
	showPlaceholder bool,
	placeholderCol int,
	placeholderRow int,
	pointerOver bool,
	winMX, winMY float32,
) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	keyPrefix := "lgrp-"
	if isOverlay {
		keyPrefix = "ov-lgrp-"
	}

	inBatchMode := !isOverlay && a.launcherBatchMode
	col := ui.Column(c.Key(keyPrefix + g.ID)).Width(gridW).Gap(6)
	if !inBatchMode {
		if gp, over := ui.DragOver[groupDragPayload](col); over && gp.GroupID != g.ID {
			col.DrawOver(func(painter *ui.Painter, r ui.Rect) {
				painter.Fill(ui.Rect{X: r.X - 4, Y: r.Y, W: 3, H: 28}, t.Accent, 1.5)
			})
		}
		if dropped, ok := ui.Drop[groupDragPayload](col); ok && dropped.GroupID != "" && dropped.GroupID != g.ID {
			srcGID := dropped.GroupID
			dstGID := g.ID
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.ReorderGroupBefore(cur, srcGID, dstGID)
			})
		}
	}

	col.Children(func() {
		groupTitle := a.groupDisplayName(g, tr)
		headerKey := keyPrefix + "hdr-" + g.ID

		hdr := ui.Row(c.Key(headerKey)).Height(30).Padding(0, 4).Radius(6).
			Gap(6).AlignItems(ui.Center).FillWidth()
		hdrHovered := hdr.Hovered()

		hdr.Children(func() {
			if !inBatchMode && totalGroups > 1 {
				grip := ui.Box(c.Key(headerKey+"-grip")).Size(20, 22).Radius(4).Center().
					Cursor(ui.CursorPointer).Tooltip(tr.LauncherGroupMoveUp)
				if !hdrHovered && !grip.Hovered() {
					grip.Opacity(0.45)
				}
				grip.Drag(groupDragPayload{GroupID: g.ID})
				grip.Children(func() {
					ui.Icon(c, iconGrip).FontSize(13).TextColor(t.TextMuted)
				})
			}

			if !inBatchMode && st.editingGroupID == g.ID {
				commitRename := func() {
					newName := strings.TrimSpace(st.editingGroupText)
					gid := g.ID
					st.editingGroupID = ""
					st.editingGroupText = ""
					if newName != "" || gid == launcher.DefaultGroupID {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.RenameGroup(cur, gid, newName)
						})
					}
				}
				in := ui.TextInput(c.Key(headerKey+"-edit"), &st.editingGroupText).
					Placeholder(tr.LauncherGroupNamePlaceholder).Grow(1).MinWidth(0)
				if st.focusGroupEdit {
					st.focusGroupEdit = false
					in.Focus()
				}
				if in.Submitted() {
					commitRename()
				} else if c.Shortcut(0, ui.KeyEscape) {
					st.editingGroupID = ""
					st.editingGroupText = ""
				} else if in.FocusLeft() {
					commitRename()
				}
			} else if inBatchMode {
				ui.Row(c.Key(headerKey+"-title-static")).Height(26).Padding(0, 6).
					AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, groupTitle).FontSize(13).Bold().TextColor(t.Text).SingleLine().MinWidth(0)
				})
			} else {
				titleBtn := ui.ButtonBase(c.Key(headerKey+"-title")).Height(26).Padding(0, 6).Radius(5).
					Justify(ui.Start).AlignItems(ui.Center).Grow(1).MinWidth(0).
					Cursor(ui.CursorPointer).Label(groupTitle).Tooltip(tr.LauncherGroupRename)
				if titleBtn.Hovered() {
					titleBtn.Background(t.Text.Alpha(0.06))
				}
				titleBtn.Children(func() {
					ui.Text(c, groupTitle).FontSize(13).Bold().TextColor(t.Text).SingleLine().MinWidth(0)
				})
				if titleBtn.Clicked() {
					st.editingGroupID = g.ID
					st.editingGroupText = groupTitle
					st.focusGroupEdit = true
				}
			}

			if inBatchMode && len(g.Tiles) > 0 {
				allGroupChecked := true
				for _, tl := range g.Tiles {
					if !a.launcherBatchSelected[tl.EffectiveID()] {
						allGroupChecked = false
						break
					}
				}
				grpBtnLabel := tr.BatchSelectGroup
				if allGroupChecked {
					grpBtnLabel = tr.BatchDeselectGroup
				}
				grpSelBtn := ui.ButtonBase(c.Key(headerKey+"-batch-sel")).Height(22).Padding(0, 8).Radius(999).
					Center().Cursor(ui.CursorPointer).Label(grpBtnLabel)
				if allGroupChecked {
					grpSelBtn.Background(p.accentTint).Border(1, t.Accent.Alpha(0.4))
				} else if grpSelBtn.Hovered() {
					grpSelBtn.Background(t.Text.Alpha(0.08))
				}
				grpSelBtn.Children(func() {
					fg := t.TextMuted
					if allGroupChecked {
						fg = t.Accent
					}
					ui.Text(c, grpBtnLabel).FontSize(11).TextColor(fg).SingleLine()
				})
				if grpSelBtn.Clicked() {
					if a.launcherBatchSelected == nil {
						a.launcherBatchSelected = make(map[string]bool)
					}
					for _, tl := range g.Tiles {
						tid := tl.EffectiveID()
						if allGroupChecked {
							delete(a.launcherBatchSelected, tid)
						} else {
							a.launcherBatchSelected[tid] = true
						}
					}
				}
			}

			chevIco := iconDown
			chevTip := tr.LauncherGroupCollapse
			if g.Collapsed {
				chevIco = iconChevronRight
				chevTip = tr.LauncherGroupExpand
			}
			chevBtn := ui.ButtonBase(c.Key(headerKey+"-chev")).Size(24, 24).Radius(5).Center().
				Label(chevTip).Tooltip(chevTip)
			if !hdrHovered && !g.Collapsed && !chevBtn.Hovered() {
				chevBtn.Opacity(0.4)
			}
			chevColor := applyHoverIconStyle(chevBtn, t, false, false, nil)
			chevBtn.Children(func() {
				ui.Icon(c, chevIco).FontSize(13).TextColor(chevColor)
			})
			if chevBtn.Clicked() {
				gid := g.ID
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.ToggleGroupCollapse(cur, gid)
				})
			}

			if !inBatchMode && totalGroups > 1 {
				delBtn := ui.ButtonBase(c.Key(headerKey+"-del")).Size(24, 24).Radius(5).Center().
					Label(tr.LauncherGroupDelete).Tooltip(tr.LauncherGroupDelete)
				if !hdrHovered && !delBtn.Hovered() {
					delBtn.Opacity(0)
				}
				delColor := applyHoverIconStyle(delBtn, t, false, true, nil)
				delBtn.Children(func() {
					ui.Icon(c, iconTrash).FontSize(12).TextColor(delColor)
				})
				if delBtn.Clicked() {
					gid := g.ID
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.DeleteGroup(cur, gid, cols)
					})
				}
			}
		})

		if g.Collapsed {
			delete(st.groupGridRects, g.ID)
			return
		}

		rows := launcher.GroupGridRows(g.Tiles)
		if showPlaceholder && st.drag.active {
			if dt, _ := launcher.FindTileByID(baseLayout, st.drag.tileID); dt != nil {
				_, ph := launcher.TileSpan(dt.Size)
				if placeholderRow+ph > rows {
					rows = placeholderRow + ph
				}
			}
		}
		if rows < 2 {
			rows = 2
		}

		_, gh := launcher.GridPixelSize(cols, rows, tileGridUnit, tileGridGap)
		gridBox := ui.Box(c.Key(keyPrefix+"grid-"+g.ID)).Size(gridW, gh)
		st.groupGridRects[g.ID] = gridBox.LayoutBounds()

		var expandedFolder *launcher.TileConfig
		gridBox.Children(func() {
			if len(g.Tiles) == 0 && !showPlaceholder {
				ui.Row(c.Key(keyPrefix+"empty-"+g.ID)).Fill().Radius(6).
					Background(t.Text.Alpha(0.03)).Border(1, p.borderStrong).BorderStyle(ui.BorderDashed).
					Center().Children(func() {
					ui.Text(c, tr.LauncherGroupDropEmptyHint).FontSize(12).TextColor(t.TextMuted)
				})
			}

			// 1. 渲染半透明避让占位预览框 (Placeholder)
			if showPlaceholder && st.drag.active {
				if dt, _ := launcher.FindTileByID(baseLayout, st.drag.tileID); dt != nil {
					cw, rh := launcher.TileSpan(dt.Size)
					px, py, pw, ph := launcher.TilePixelRect(placeholderCol, placeholderRow, cw, rh, tileGridUnit, tileGridGap)
					ui.Box(c.Key(keyPrefix+"placeholder")).
						Absolute().Left(px).Top(py).Size(pw, ph).
						Radius(tileRadius).
						Background(t.Accent.Alpha(0.18)).
						Border(1.5, t.Accent)
				}
			}

			// 2. 在原所属分组内保持被拖拽源磁贴的隐形事件驱动节点（防止跨组拖拽时卸载丢失指针捕获）
			activeDragID := ""
			if st.drag.active {
				activeDragID = st.drag.tileID
			}
			if activeDragID != "" && st.drag.sourceGroupID == g.ID {
				if origTile, _ := launcher.FindTileByID(baseLayout, activeDragID); origTile != nil {
					cw, rh := launcher.TileSpan(origTile.Size)
					ox, oy, ow, oh := launcher.TilePixelRect(origTile.X, origTile.Y, cw, rh, tileGridUnit, tileGridGap)
					var osw model.Software
					if !origTile.IsFolder() {
						osw = managedByID[origTile.SoftwareID]
					}
					a.renderTileCard(c, st, isOverlay, g.ID, *origTile, osw, ox, oy, ow, oh, baseLayout, managedByID, cols, true, false, winMX, winMY)
				}
			}

			// 3. 渲染分组内除当前正在拖拽磁贴以外的所有避让后磁贴
			for _, tl := range g.Tiles {
				tid := tl.EffectiveID()
				if st.expandedFolderID == tid && tl.IsFolder() {
					cp := tl
					expandedFolder = &cp
				}
				if activeDragID != "" && tid == activeDragID {
					continue
				}
				var sw model.Software
				if !tl.IsFolder() {
					var ok bool
					sw, ok = managedByID[tl.SoftwareID]
					if !ok {
						continue
					}
				}
				cw, rh := launcher.TileSpan(tl.Size)
				tx, ty, tw, th := launcher.TilePixelRect(tl.X, tl.Y, cw, rh, tileGridUnit, tileGridGap)
				a.renderTileCard(c, st, isOverlay, g.ID, tl, sw, tx, ty, tw, th, baseLayout, managedByID, cols, !inBatchMode, pointerOver, winMX, winMY)
			}
		})

		// 4. 若当前组内有展开的磁贴文件夹，在分组网格下方内联展开抽屉
		if expandedFolder != nil {
			a.renderExpandedFolderDrawer(c, st, isOverlay, *expandedFolder, gridW, cols, managedByID, pointerOver, winMX, winMY)
		}
	})
}

func (a *App) renderTileCard(
	c *ui.Context,
	st *launcherViewState,
	isOverlay bool,
	groupID string,
	tile launcher.TileConfig,
	sw model.Software,
	x, y, w, h float32,
	baseLayout launcher.Layout,
	managedByID map[string]model.Software,
	cols int,
	allowDrag bool,
	pointerOver bool,
	winMX, winMY float32,
) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	tid := tile.EffectiveID()
	size := launcher.NormalizeTileSize(tile.Size)
	label := a.tileDisplayName(tile, sw, tr)
	inBatchMode := !isOverlay && a.launcherBatchMode
	isBatchChecked := inBatchMode && a.launcherBatchSelected[tid]
	isDraggingThis := st.drag.active && st.drag.tileID == tid
	isMergeCandidate := st.drag.active && st.drag.mergeCandidateID == tid
	isSelected := !tile.IsFolder() && st.selectedID == tid
	isExpandedFolder := tile.IsFolder() && st.expandedFolderID == tid

	bg, fg, mutedFg, restBorder, isDarkTile := resolveTileColors(t, p, tile.BgColor)

	keyPrefix := "tile-"
	if isOverlay {
		keyPrefix = "ov-tile-"
	}

	// 注意：保持布局边框恒定为 0（全部边框改由 DrawOver 叠加绘制），确保悬停/选中时内部图标与文字位置零抖动
	btn := ui.ButtonBase(c.Key(keyPrefix+tid)).
		Absolute().Left(x).Top(y).Size(w, h).
		Radius(tileRadius).Background(bg).Clip().Cursor(ui.CursorPointer).
		Label(label)
	if tile.IsPreset() {
		if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok {
			argsText := strings.TrimSpace(pr.Args)
			if argsText == "" {
				argsText = tr.SwSetPresetNoArgs
			}
			btn.Tooltip(i18n.Fmt(tr.LauncherPresetBadgeTipFmt, pr.Name, argsText))
		}
	} else if size == launcher.TileSizeSmall {
		btn.Tooltip(label)
	}

	if isDraggingThis {
		btn.Opacity(0)
	} else if allowDrag && groupID != "" {
		animX := btn.Animate("tx", x, 150*time.Millisecond)
		animY := btn.Animate("ty", y, 150*time.Millisecond)
		btn.Left(animX).Top(animY)
	}

	if !isDraggingThis {
		st.tileRects[tid] = btn.LayoutBounds()
	}

	// 处理自由拖拽事件
	if allowDrag && groupID != "" {
		dx, dy, dragged := btn.Dragged()
		if dragged {
			if !st.drag.active || st.drag.tileID != tid {
				b := btn.LayoutBounds()
				st.drag = tileDragState{
					active:        true,
					tileID:        tid,
					sourceGroupID: groupID,
					startWinX:     b.X,
					startWinY:     b.Y,
					tileW:         w,
					tileH:         h,
					targetGroupID: groupID,
					targetCol:     tile.X,
					targetRow:     tile.Y,
					hasTarget:     true,
				}
			}
			st.drag.accumDX += dx
			st.drag.accumDY += dy
		}
		if st.drag.active && st.drag.tileID == tid {
			if btn.PressCanceled() {
				st.drag = tileDragState{}
			} else if _, _, ended := btn.DragEnded(); ended {
				mergeReady := st.drag.mergeReady
				mergeTarget := st.drag.mergeCandidateID
				hasTarget := st.drag.hasTarget
				targetGID := st.drag.targetGroupID
				targetCol := st.drag.targetCol
				targetRow := st.drag.targetRow
				st.drag = tileDragState{}

				if mergeReady && mergeTarget != "" {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.MergeIntoFolder(cur, tid, mergeTarget, cols)
					})
				} else if hasTarget && targetGID != "" {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.MoveTileToCoords(cur, tid, targetGID, targetCol, targetRow, cols)
					})
				}
				return
			}
		}
	}

	hovered := !isDraggingThis && btn.Hovered()
	pressed := !isDraggingThis && btn.Pressed()

	// 3D 按压倾斜效果 (Fluent Tilt Effect)
	var targetRotX, targetRotY float32
	targetScale := float32(1)
	if pressed && !st.drag.active {
		lx, ly, _ := btn.PointerPosition()
		if w > 0 && h > 0 {
			nx := clampFloat((lx/w)*2-1, -1, 1)
			ny := clampFloat((ly/h)*2-1, -1, 1)
			maxDeg := float32(6.5)
			if size == launcher.TileSizeLarge || size == launcher.TileSizeWide {
				maxDeg = 4.0
			}
			targetRotX = -ny * maxDeg
			targetRotY = nx * maxDeg
			targetScale = 0.965
		}
	}
	rotX := btn.Animate("tiltX", targetRotX, 95*time.Millisecond)
	rotY := btn.Animate("tiltY", targetRotY, 95*time.Millisecond)
	tiltScale := btn.Animate("tiltS", targetScale, 95*time.Millisecond)
	if rotX != 0 || rotY != 0 || tiltScale != 1 {
		btn.Transform(ui.Perspective(520).
			Then(ui.RotationX(rotX)).
			Then(ui.RotationY(rotY)).
			Then(ui.Scaling(tiltScale, tiltScale)))
	}

	// 全部边框与 Fluent Reveal Highlight 均由 DrawOver 叠加绘制（零布局占位变化）
	if !isDraggingThis {
		btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			switch {
			case isBatchChecked:
				painter.Fill(r, t.Accent.Alpha(0.14), tileRadius)
				painter.Stroke(r, t.Accent, tileRadius, 2)
			case isMergeCandidate && st.drag.mergeReady:
				painter.Fill(r, t.Accent.Alpha(0.24), tileRadius)
				painter.Stroke(r, t.Accent, tileRadius, 2)
			case isMergeCandidate:
				painter.Stroke(r, t.Accent.Alpha(0.85), tileRadius, 1.5)
			case isSelected || isExpandedFolder:
				painter.Stroke(r, t.Accent, tileRadius, 2)
			case hovered:
				painter.Stroke(r, restBorder.Alpha(0.25), tileRadius, 1)
			default:
				painter.Stroke(r, restBorder, tileRadius, 1)
			}

			if pointerOver && !st.drag.active {
				paintRevealHighlight(painter, r, winMX, winMY, hovered, isDarkTile, t.Accent)
			}
		})
	}

	// 右键上下文菜单（非批量管理模式）
	tileCopy := tile
	swCopy := sw
	if !inBatchMode {
		btn.PopoverMenu(func(m *ui.Menu) {
			a.buildLauncherTileContextMenu(m, swCopy, tileCopy, baseLayout, cols, isOverlay)
		})
	}

	// 磁贴内部视图（固定内边距，确保悬停时文字位置绝不偏移）
	btn.Children(func() {
		if isDraggingThis {
			return
		}
		if tile.IsFolder() {
			a.renderFolderTileContent(c, tile, label, fg, p, w, h, managedByID)
		} else {
			a.renderTileContent(c, tile, sw, size, label, fg, mutedFg)
		}
		if inBatchMode {
			badge := ui.Box(c.Key(keyPrefix+"batch-mark-"+tid)).Size(18, 18).Radius(9).
				Absolute().Top(5).Right(5).Center().PassThrough()
			if isBatchChecked {
				badge.Background(t.Accent).Children(func() {
					ui.Icon(c, iconCheck).FontSize(11).TextColor(ui.Hex("#ffffff"))
				})
			} else {
				badge.Background(p.card.Alpha(0.85)).Border(1.5, p.borderStrong)
			}
		}
	})

	if btn.Clicked() {
		if inBatchMode {
			if a.launcherBatchSelected == nil {
				a.launcherBatchSelected = make(map[string]bool)
			}
			a.launcherBatchSelected[tid] = !isBatchChecked
			return
		}
		if tile.IsFolder() {
			if st.expandedFolderID == tid {
				st.expandedFolderID = ""
			} else {
				st.expandedFolderID = tid
				st.editingFolderTitle = false
			}
			return
		}
		st.selectedID = tid
		a.launchTile(tile, sw, isOverlay)
	}
}

func (a *App) renderFloatingDraggedTile(
	c *ui.Context,
	st *launcherViewState,
	tile launcher.TileConfig,
	sw model.Software,
	x, y, w, h float32,
	managedByID map[string]model.Software,
) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	label := a.tileDisplayName(tile, sw, tr)
	size := launcher.NormalizeTileSize(tile.Size)
	bg, fg, mutedFg, _, _ := resolveTileColors(t, p, tile.BgColor)

	card := ui.Box(c.Key("drag-ghost-"+tile.EffectiveID())).
		Absolute().Left(x).Top(y).Size(w, h).
		Radius(tileRadius).Background(bg.Alpha(0.95)).
		Border(1.5, t.Accent.Alpha(0.75)).
		Shadow(0, 10, 26, 0, ui.RGBA(0, 0, 0, 0.28)).
		Clip().PassThrough().
		Transform(ui.Scaling(1.04, 1.04))

	card.Children(func() {
		if tile.IsFolder() {
			a.renderFolderTileContent(c, tile, label, fg, p, w, h, managedByID)
		} else {
			a.renderTileContent(c, tile, sw, size, label, fg, mutedFg)
		}
		if st.drag.mergeReady {
			ui.Row(c).Absolute().Left(4).Right(4).Bottom(4).Padding(3, 6).Radius(4).
				Background(t.Accent).Center().Children(func() {
				ui.Text(c, tr.LauncherFolderMergeHint).FontSize(10).Bold().TextColor(contrastIconColor(t.Accent)).SingleLine()
			})
		}
	})
}

func (a *App) renderTileContent(
	c *ui.Context,
	tile launcher.TileConfig,
	sw model.Software,
	size launcher.TileSize,
	label string,
	fg, mutedFg ui.Color,
) {
	exePath := a.tileExecPath(tile, sw)
	isPreset := tile.IsPreset()

	switch size {
	case launcher.TileSizeSmall:
		// 小 (1x1)：仅居中显示图标，不显示文字
		ui.Box(c).Fill().Center().Children(func() {
			a.renderTileSoftwareIcon(c, exePath, 26, fg)
		})

	case launcher.TileSizeLarge:
		// 大 (4x4)：居中大图标 + 辅助信息 + 左下角应用名称
		ui.Box(c).Fill().Children(func() {
			if isPreset {
				ui.Box(c).Absolute().Top(8).Right(8).Children(func() {
					ui.Icon(c, iconTerminal).FontSize(12).TextColor(mutedFg)
				})
			}
			ui.Column(c).Fill().Padding(14, 14, 34, 14).Center().Gap(8).Children(func() {
				a.renderTileSoftwareIcon(c, exePath, 64, fg)
				sub := filepath.Base(exePath)
				if isPreset {
					if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok && strings.TrimSpace(pr.Args) != "" {
						sub = pr.Args
					}
				} else if ver := formatVersionBadge(a.versionFor(sw)); ver != "" {
					sub = ver + " · " + sub
				}
				if sub != "" {
					ui.Text(c, sub).FontSize(11).TextColor(mutedFg).SingleLine().TextAlign(ui.Center).FillWidth()
				}
			})
			ui.Row(c).Absolute().Left(12).Right(12).Bottom(10).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, label).FontSize(13).Bold().TextColor(fg).SingleLine().Grow(1).MinWidth(0)
				if !sw.InstallExists {
					ui.Box(c).Size(7, 7).Radius(4).Background(c.Theme().Warning).Shrink(0)
				}
			})
		})

	case launcher.TileSizeWide:
		// 宽 (4x2)：居中图标，左下角显示名称
		ui.Box(c).Fill().Children(func() {
			if isPreset {
				ui.Box(c).Absolute().Top(7).Right(7).Children(func() {
					ui.Icon(c, iconTerminal).FontSize(11).TextColor(mutedFg)
				})
			}
			ui.Box(c).Fill().Padding(8, 12, 22, 12).Center().Children(func() {
				a.renderTileSoftwareIcon(c, exePath, 40, fg)
			})
			ui.Row(c).Absolute().Left(10).Right(10).Bottom(7).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
				if !sw.InstallExists {
					ui.Box(c).Size(6, 6).Radius(3).Background(c.Theme().Warning).Shrink(0)
				}
			})
		})

	default:
		// 中 (2x2)：居中显示图标，左下角显示应用名称（完全对齐 Win10 20H2 磁贴视觉比例）
		ui.Box(c).Fill().Children(func() {
			if isPreset {
				ui.Box(c).Absolute().Top(6).Right(6).Children(func() {
					ui.Icon(c, iconTerminal).FontSize(11).TextColor(mutedFg)
				})
			}
			ui.Box(c).Fill().Padding(8, 8, 22, 8).Center().Children(func() {
				a.renderTileSoftwareIcon(c, exePath, 38, fg)
			})
			ui.Row(c).Absolute().Left(8).Right(6).Bottom(6).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Text(c, label).FontSize(11).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
				if !sw.InstallExists {
					ui.Box(c).Size(6, 6).Radius(3).Background(c.Theme().Warning).Shrink(0)
				}
			})
		})
	}
}

func (a *App) renderFolderTileContent(
	c *ui.Context,
	folder launcher.TileConfig,
	label string,
	fg ui.Color,
	_ appPalette,
	_, _ float32,
	managedByID map[string]model.Software,
) {
	ui.Box(c).Fill().Children(func() {
		// 2x2 迷你预览图标矩阵
		ui.Column(c).Fill().Padding(10, 10, 24, 10).Center().Gap(4).Children(func() {
			for row := 0; row < 2; row++ {
				ui.Row(c).Gap(4).Center().Children(func() {
					for col := 0; col < 2; col++ {
						idx := row*2 + col
						slot := ui.Box(c).Size(24, 24).Radius(2).Background(fg.Alpha(0.10)).Center()
						if idx < len(folder.Children) {
							ch := folder.Children[idx]
							if chSw, ok := managedByID[ch.SoftwareID]; ok {
								slot.Children(func() {
									a.renderTileSoftwareIcon(c, a.tileExecPath(ch, chSw), 18, fg)
								})
							}
						}
					}
				})
			}
		})
		ui.Row(c).Absolute().Left(8).Right(8).Bottom(6).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
			ui.Text(c, strconv.Itoa(len(folder.Children))).FontSize(10).TextColor(fg.Alpha(0.62)).SingleLine().Shrink(0)
		})
	})
}

func (a *App) renderExpandedFolderDrawer(
	c *ui.Context,
	st *launcherViewState,
	isOverlay bool,
	folder launcher.TileConfig,
	gridW float32,
	cols int,
	managedByID map[string]model.Software,
	pointerOver bool,
	winMX, winMY float32,
) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	drawerBg := ui.RGBA(244, 246, 249, 0.96)
	if t.Dark {
		drawerBg = ui.RGBA(32, 35, 44, 0.94)
	}

	drawer := ui.Column(c.Key("folder-drawer-"+folder.ID)).Width(gridW).Padding(10).Gap(8).
		Radius(4).Background(drawerBg).Border(1, t.Accent.Alpha(0.40)).
		Shadow(0, 8, 20, 0, p.shadowHover)

	drawer.Children(func() {
		folderTitle := strings.TrimSpace(folder.Name)
		if folderTitle == "" {
			folderTitle = tr.LauncherFolderDefaultName
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if st.editingFolderTitle {
				saveName := func() {
					name := strings.TrimSpace(st.folderTitleDraft)
					st.editingFolderTitle = false
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.SetTileCustomLabel(cur, folder.ID, name)
					})
				}
				in := ui.TextInput(c.Key("folder-title-edit"), &st.folderTitleDraft).
					Placeholder(tr.LauncherFolderDefaultName).AutoFocus().Grow(1).MinWidth(0)
				if in.Submitted() || in.FocusLeft() {
					saveName()
				}
			} else {
				tBtn := ui.ButtonBase(c.Key("folder-title-btn")).Height(24).Padding(0, 4).Radius(4).
					Justify(ui.Start).AlignItems(ui.Center).Grow(1).MinWidth(0).
					Cursor(ui.CursorPointer).Label(folderTitle)
				if tBtn.Hovered() {
					tBtn.Background(t.Text.Alpha(0.06))
				}
				tBtn.Children(func() {
					ui.Text(c, folderTitle).FontSize(12).Bold().TextColor(t.Text).SingleLine()
				})
				if tBtn.Clicked() {
					st.folderTitleDraft = folderTitle
					st.editingFolderTitle = true
				}
			}
			if iconButton(c, "folder-drawer-close", iconX, tr.LauncherFolderClose, false, false, nil).Clicked() {
				st.expandedFolderID = ""
				st.editingFolderTitle = false
			}
		})

		ui.Row(c).Wrap().Gap(tileGridGap).Children(func() {
			tileW := tileGridUnit*2 + tileGridGap // 100px
			for _, ch := range folder.Children {
				sw, ok := managedByID[ch.SoftwareID]
				if !ok {
					continue
				}
				chCopy := ch
				swCopy := sw
				chID := chCopy.EffectiveID()
				chLabel := a.tileDisplayName(chCopy, swCopy, tr)
				bg, fg, mutedFg, restBorder, isDarkTile := resolveTileColors(t, p, chCopy.BgColor)

				btn := ui.ButtonBase(c.Key("fchild-"+folder.ID+"-"+chID)).
					Size(tileW, tileW).Radius(tileRadius).Background(bg).
					Clip().Cursor(ui.CursorPointer).Label(chLabel)
				hovered := btn.Hovered()
				btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
					painter.Stroke(r, restBorder, tileRadius, 1)
					if pointerOver {
						paintRevealHighlight(painter, r, winMX, winMY, hovered, isDarkTile, t.Accent)
					}
				})
				btn.PopoverMenu(func(m *ui.Menu) {
					if m.Item(tr.Open).Icon(menuIconPlay).Chosen() {
						st.expandedFolderID = ""
						a.launchTile(chCopy, swCopy, isOverlay)
					}
					if m.Item(tr.LauncherFolderUnpack).Icon(menuIconFolder).Chosen() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.UnpackTileFromFolder(cur, folder.ID, chID, cols)
						})
					}
					m.Separator()
					if m.Item(tr.LauncherTileUnpin).Icon(menuIconEyeOff).Chosen() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.HideTile(cur, chID, cols)
						})
					}
				})
				btn.Children(func() {
					a.renderTileContent(c, chCopy, swCopy, launcher.TileSizeMedium, chLabel, fg, mutedFg)
				})
				if btn.Clicked() {
					st.expandedFolderID = ""
					a.launchTile(chCopy, swCopy, isOverlay)
				}
			}
		})
	})
}

func (a *App) renderTileSoftwareIcon(c *ui.Context, exePath string, px float32, fg ui.Color) {
	if exePath != "" {
		if meta := a.ensureExeMeta(exePath); meta != nil && meta.icon != nil {
			ui.Image(c, meta.icon).Size(px, px).Fit(ui.Contain)
			return
		}
	}
	ui.Icon(c, iconAppDefault).FontSize(px * 0.72).TextColor(fg)
}

// resolveTileColors 返回温和淡雅的 Windows 10 20H2 磁贴背景与文字对比色。
func resolveTileColors(t *ui.Theme, _ appPalette, colorSpec string) (bg, fg, mutedFg, restBorder ui.Color, isDarkTile bool) {
	norm := launcher.NormalizeTileColor(colorSpec)
	switch norm {
	case "":
		if t.Dark {
			bg = ui.RGBA(255, 255, 255, 0.09)
			fg = ui.Hex("#f8fafc")
			mutedFg = ui.RGBA(248, 250, 252, 0.65)
			restBorder = ui.RGBA(255, 255, 255, 0.08)
			return bg, fg, mutedFg, restBorder, true
		}
		// 浅色默认磁贴：接近参考图的柔和微透浅灰白卡片，融入浅灰底板
		bg = ui.RGBA(255, 255, 255, 0.78)
		fg = ui.Hex("#111827")
		mutedFg = ui.RGBA(17, 24, 39, 0.62)
		restBorder = ui.RGBA(15, 23, 42, 0.06)
		return bg, fg, mutedFg, restBorder, false

	case launcher.ColorAccent:
		if t.Dark {
			bg = t.Accent.Alpha(0.28)
			fg = ui.Hex("#f8fafc")
			mutedFg = ui.RGBA(248, 250, 252, 0.68)
			restBorder = t.Accent.Alpha(0.32)
			return bg, fg, mutedFg, restBorder, true
		}
		bg = t.Accent.Alpha(0.16)
		fg = ui.Hex("#111827")
		mutedFg = ui.RGBA(17, 24, 39, 0.64)
		restBorder = t.Accent.Alpha(0.20)
		return bg, fg, mutedFg, restBorder, false

	default:
		base := ui.Hex(norm)
		bg = base.Alpha(0.92)
		fg = contrastIconColor(base)
		mutedFg = fg.Alpha(0.75)
		s := base.SRGB()
		lum := 0.299*float64(s.R) + 0.587*float64(s.G) + 0.114*float64(s.B)
		dark := lum <= 165
		if dark {
			restBorder = ui.RGBA(255, 255, 255, 0.14)
		} else {
			restBorder = ui.RGBA(15, 23, 42, 0.08)
		}
		return bg, fg, mutedFg, restBorder, dark
	}
}

// paintRevealHighlight 绘制 Fluent Design 光标跟随边框高光与悬停磁贴内柔和提亮。
func paintRevealHighlight(painter *ui.Painter, r ui.Rect, winMX, winMY float32, isHovered, isDarkTile bool, accent ui.Color) {
	const revealRadius = float32(115)
	if winMX < r.X-revealRadius || winMX > r.X+r.W+revealRadius ||
		winMY < r.Y-revealRadius || winMY > r.Y+r.H+revealRadius {
		return
	}

	if isHovered {
		spotCol := ui.RGBA(255, 255, 255, 0.50)
		if isDarkTile {
			spotCol = ui.RGBA(255, 255, 255, 0.13)
		}
		painter.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{
				X: (winMX - r.X) / max(r.W, 1),
				Y: (winMY - r.Y) / max(r.H, 1),
			},
			Radius: max(r.W, r.H) * 0.85,
			Stops: []ui.GradientStop{
				{Color: spotCol, At: 0},
				{Color: spotCol.Alpha(0), At: 1},
			},
		}, tileRadius)
	}

	borderW := float32(1.5)
	edgeGlow := ui.RGBA(15, 23, 42, 0.22)
	if isDarkTile {
		edgeGlow = ui.RGBA(255, 255, 255, 0.52)
	} else if isHovered {
		edgeGlow = accent.Alpha(0.40)
	}
	edgeFade := edgeGlow.Alpha(0)
	edges := [4]ui.Rect{
		{X: r.X, Y: r.Y, W: r.W, H: borderW},
		{X: r.X, Y: r.Y + r.H - borderW, W: r.W, H: borderW},
		{X: r.X, Y: r.Y, W: borderW, H: r.H},
		{X: r.X + r.W - borderW, Y: r.Y, W: borderW, H: r.H},
	}
	for _, er := range edges {
		painter.FillRadialGradient(er, ui.RadialGradient{
			Center: ui.Point{
				X: (winMX - er.X) / max(er.W, 1),
				Y: (winMY - er.Y) / max(er.H, 1),
			},
			Radius: revealRadius,
			Stops: []ui.GradientStop{
				{Color: edgeGlow, At: 0},
				{Color: edgeFade, At: 1},
			},
		}, 0)
	}
}

func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) buildLauncherTileContextMenu(m *ui.Menu, sw model.Software, tile launcher.TileConfig, layout launcher.Layout, cols int, isOverlay bool) {
	tr := a.tr()
	tid := tile.EffectiveID()
	curSize := launcher.NormalizeTileSize(tile.Size)

	if !tile.IsFolder() && sw.Status == model.StatusManaged && sw.InstallExists && sw.ExecutablePath != "" {
		if m.Item(tr.Open).Icon(menuIconPlay).Chosen() {
			a.launchTile(tile, sw, isOverlay)
		}
		if !tile.IsPreset() {
			cachedAlts := a.cachedAltExecutables(sw)
			if len(sw.LaunchPresets) > 0 || len(cachedAlts) > 0 {
				presetsCopy := slices.Clone(sw.LaunchPresets)
				m.Submenu(tr.TileLaunchOther, func(sub *ui.Menu) {
					a.populateLaunchOtherMenu(sub, sw, presetsCopy, cachedAlts)
				}).Icon(menuIconTerminal)
			}
		}
		m.Separator()
	}

	// 调整大小 (小 / 中 / 宽 / 大)
	m.Submenu(tr.LauncherTileSize, func(sub *ui.Menu) {
		if !tile.IsFolder() {
			if sub.Item(tr.LauncherTileSizeSmall).Radio(curSize == launcher.TileSizeSmall).Chosen() {
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.SetTileSize(cur, tid, launcher.TileSizeSmall, cols)
				})
			}
		}
		if sub.Item(tr.LauncherTileSizeMedium).Radio(curSize == launcher.TileSizeMedium).Chosen() {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetTileSize(cur, tid, launcher.TileSizeMedium, cols)
			})
		}
		if sub.Item(tr.LauncherTileSizeWide).Radio(curSize == launcher.TileSizeWide).Chosen() {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetTileSize(cur, tid, launcher.TileSizeWide, cols)
			})
		}
		if sub.Item(tr.LauncherTileSizeLarge).Radio(curSize == launcher.TileSizeLarge).Chosen() {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetTileSize(cur, tid, launcher.TileSizeLarge, cols)
			})
		}
	}).Icon(menuIconTiles)

	if m.Item(tr.LauncherTileCustomize).Icon(menuIconPalette).Chosen() {
		a.openCustomizeTileModal(tile, isOverlay)
	}

	// 若主软件磁贴包含快捷启动方式，允许从右键直接固定/取消固定到启动器
	if !tile.IsFolder() && !tile.IsPreset() && len(sw.LaunchPresets) > 0 {
		m.Submenu(tr.LauncherPinPresetMenu, func(sub *ui.Menu) {
			for _, pr := range sw.LaunchPresets {
				prCopy := pr
				pinned := launcher.IsPresetPinned(layout, sw.ID, prCopy.ID)
				item := sub.Item(prCopy.Name).Checked(pinned)
				if prCopy.Args != "" {
					item.Subtitle(prCopy.Args)
				}
				if item.Chosen() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						if pinned {
							return launcher.UnpinPresetTile(cur, sw.ID, prCopy.ID, cols)
						}
						return launcher.PinPresetTile(cur, sw.ID, prCopy.ID, launcher.DefaultGroupID, cols)
					})
				}
			}
		}).Icon(menuIconPin)
	}

	// 移动到分组
	curGroupID := launcher.FindTileGroupID(layout, tid)
	m.Submenu(tr.LauncherTileMoveToGroup, func(sub *ui.Menu) {
		for _, g := range layout.Groups {
			gid := g.ID
			gName := a.groupDisplayName(g, tr)
			if sub.Item(gName).Radio(gid == curGroupID).Chosen() && gid != curGroupID {
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.MoveTileToGroup(cur, tid, gid, cols)
				})
			}
		}
	}).Icon(menuIconFolder)

	m.Separator()
	if m.Item(tr.LauncherTileUnpin).Icon(menuIconEyeOff).Chosen() {
		a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
			return launcher.HideTile(cur, tid, cols)
		})
	}

	if !isOverlay && !tile.IsFolder() {
		if m.Item(tr.TileOpenFolder).Icon(menuIconFolder).Disabled(sw.InstallPath == "").Chosen() {
			a.openSoftwareInstallDir(sw)
		}
		if m.Item(tr.TileSoftwareSettings).Icon(menuIconSliders).Chosen() {
			a.openSoftwareSettingsModal(sw)
		}
	}
}

// --- 弹窗入口与渲染 ---

func (a *App) openCreateGroupModal(forOverlay bool) {
	a.launcherGroupEditID = ""
	a.launcherGroupNameInput = ""
	a.launcherGroupNameErr = ""
	a.launcherGroupModalOverlay = forOverlay
	a.launcherGroupModalOpen = true
}

func (a *App) openCustomizeTileModal(tile launcher.TileConfig, forOverlay bool) {
	tColor := launcher.NormalizeTileColor(tile.BgColor)
	draftColor := ui.Hex(launcher.PresetTileColors[0])
	if strings.HasPrefix(tColor, "#") {
		draftColor = ui.Hex(tColor)
	}
	a.launcherTileEditSwID = tile.EffectiveID()
	a.launcherTileDraftSize = launcher.NormalizeTileSize(tile.Size)
	a.launcherTileDraftColor = tColor
	a.launcherTileDraftLabel = tile.Name
	a.launcherTileColorDraft = draftColor
	a.launcherTileColorPopoverOpen = false
	a.launcherTileModalOverlay = forOverlay
	a.launcherTileModalOpen = true
}

func (a *App) openHiddenTilesModal(forOverlay bool) {
	a.launcherHiddenModalOverlay = forOverlay
	a.launcherHiddenModalOpen = true
}

func (a *App) launcherModalsView(c *ui.Context, forOverlay bool) {
	a.launcherGroupModalView(c, forOverlay)
	a.launcherTileModalView(c, forOverlay)
	a.launcherHiddenModalView(c, forOverlay)
}

func (a *App) launcherGroupModalView(c *ui.Context, forOverlay bool) {
	if !a.launcherGroupModalOpen || a.launcherGroupModalOverlay != forOverlay {
		return
	}
	t := c.Theme()
	tr := a.tr()

	title := tr.LauncherGroupCreateTitle
	if a.launcherGroupEditID != "" {
		title = tr.LauncherGroupRenameTitle
	}

	submit := func() {
		name := strings.TrimSpace(a.launcherGroupNameInput)
		if name == "" {
			a.launcherGroupNameErr = tr.LauncherGroupNameEmptyErr
			return
		}
		editID := a.launcherGroupEditID
		a.launcherGroupModalOpen = false
		a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
			if editID == "" {
				next, _ := launcher.CreateGroup(cur, name)
				return next
			}
			return launcher.RenameGroup(cur, editID, name)
		})
	}

	ui.Modal(c.Key("modal-launcher-group"), &a.launcherGroupModalOpen, func() {
		ui.Column(c).Width(400).Gap(12).Children(func() {
			ui.Text(c, title).FontSize(16).Bold()
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, tr.LauncherGroupNameLabel).FontSize(12).Bold()
				in := ui.TextInput(c.Key("launcher-group-name-input"), &a.launcherGroupNameInput).
					Placeholder(tr.LauncherGroupNamePlaceholder).FillWidth()
				if in.Changed() {
					a.launcherGroupNameErr = ""
				}
				if in.Submitted() {
					submit()
				}
				if a.launcherGroupNameErr != "" {
					ui.Text(c, a.launcherGroupNameErr).FontSize(11).TextColor(t.Danger)
				}
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("launcher-group-cancel"), tr.Cancel).Clicked() {
					a.launcherGroupModalOpen = false
				}
				if ui.PrimaryButton(c.Key("launcher-group-save"), tr.Save).Clicked() {
					submit()
				}
			})
		})
	})
}

func (a *App) launcherTileModalView(c *ui.Context, forOverlay bool) {
	if !a.launcherTileModalOpen || a.launcherTileModalOverlay != forOverlay {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	curLayout := a.reconciledLauncherLayout()
	targetTile, _ := launcher.FindTileByID(curLayout, a.launcherTileEditSwID)
	if targetTile == nil {
		a.launcherTileModalOpen = false
		return
	}

	managedByID := make(map[string]model.Software, len(a.managed))
	for _, sw := range a.managed {
		managedByID[sw.ID] = sw
	}

	var targetSw model.Software
	if !targetTile.IsFolder() {
		var ok bool
		targetSw, ok = managedByID[targetTile.SoftwareID]
		if !ok {
			a.launcherTileModalOpen = false
			return
		}
	}

	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)

	ui.Modal(c.Key("modal-launcher-tile"), &a.launcherTileModalOpen, func() {
		ui.Column(c).Width(500).Gap(14).Children(func() {
			ui.Text(c, tr.LauncherTileCustomTitle).FontSize(16).Bold()

			// 实时预览区
			previewTile := *targetTile
			previewTile.Size = a.launcherTileDraftSize
			previewTile.BgColor = a.launcherTileDraftColor
			previewTile.Name = a.launcherTileDraftLabel
			previewLabel := a.tileDisplayName(previewTile, targetSw, tr)
			bg, fg, mutedFg, restBorder, _ := resolveTileColors(t, p, a.launcherTileDraftColor)
			prevSurface := ui.Hex("#e8eaee")
			if t.Dark {
				prevSurface = ui.Hex("#181a21")
			}

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, tr.LauncherTilePreview).FontSize(12).Bold()
				ui.Row(c).Padding(12).Radius(8).Background(prevSurface).Border(1, p.cardBorder).Center().Children(func() {
					cw, rh := launcher.TileSpan(a.launcherTileDraftSize)
					_, _, pw, ph := launcher.TilePixelRect(0, 0, cw, rh, tileGridUnit, tileGridGap)
					if a.launcherTileDraftSize == launcher.TileSizeLarge {
						pw, ph = 156, 156
					}
					box := ui.Box(c).Size(pw, ph).Radius(tileRadius).Background(bg).
						Border(1, restBorder).Clip()
					box.Children(func() {
						if targetTile.IsFolder() {
							a.renderFolderTileContent(c, previewTile, previewLabel, fg, p, pw, ph, managedByID)
						} else {
							a.renderTileContent(c, previewTile, targetSw, a.launcherTileDraftSize, previewLabel, fg, mutedFg)
						}
					})
				})
			})

			// 自定义名称
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, tr.LauncherTileLabelField).FontSize(12).Bold()
				ui.TextInput(c.Key("tile-custom-label"), &a.launcherTileDraftLabel).
					Placeholder(tr.LauncherTileLabelPlaceholder).FillWidth()
			})

			// 磁贴尺寸选择 (小 / 中 / 宽 / 大)
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, tr.LauncherTileSize).FontSize(12).Bold()
				ui.Row(c).Wrap().Gap(8).Children(func() {
					sizes := []struct {
						val   launcher.TileSize
						label string
					}{
						{launcher.TileSizeSmall, tr.LauncherTileSizeSmall},
						{launcher.TileSizeMedium, tr.LauncherTileSizeMedium},
						{launcher.TileSizeWide, tr.LauncherTileSizeWide},
						{launcher.TileSizeLarge, tr.LauncherTileSizeLarge},
					}
					for _, sz := range sizes {
						if targetTile.IsFolder() && sz.val == launcher.TileSizeSmall {
							continue
						}
						active := a.launcherTileDraftSize == sz.val
						if filterChip(c, "tile-size-"+string(sz.val), sz.label, -1, active).Clicked() {
							a.launcherTileDraftSize = sz.val
						}
					}
				})
			})

			// 磁贴背景色选择
			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, tr.LauncherTileColorField).FontSize(12).Bold()
				ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
					if filterChip(c, "tile-color-default", tr.LauncherTileColorDefault, -1, a.launcherTileDraftColor == "").Clicked() {
						a.launcherTileDraftColor = ""
					}
					if filterChip(c, "tile-color-accent", tr.LauncherTileColorAccent, -1, a.launcherTileDraftColor == launcher.ColorAccent).Clicked() {
						a.launcherTileDraftColor = launcher.ColorAccent
					}
					for _, hex := range launcher.PresetTileColors {
						col := ui.Hex(hex)
						selected := strings.EqualFold(a.launcherTileDraftColor, hex)
						swBtn := ui.ButtonBase(c.Key("tile-swatch-"+hex)).Size(26, 26).Radius(13).
							Background(col).Center().Cursor(ui.CursorPointer).Label(strings.ToUpper(hex))
						if selected {
							swBtn.Border(2, t.Text)
							swBtn.Children(func() {
								ui.Icon(c, iconCheck).FontSize(13).TextColor(contrastIconColor(col))
							})
						} else {
							swBtn.Border(1, ui.RGBA(0, 0, 0, 0.14))
						}
						if swBtn.Clicked() {
							a.launcherTileDraftColor = hex
							a.launcherTileColorDraft = col
						}
					}

					isCustom := strings.HasPrefix(a.launcherTileDraftColor, "#") &&
						!slices.Contains(launcher.PresetTileColors, strings.ToLower(a.launcherTileDraftColor))
					customLabel := tr.LauncherTileColorCustom
					if isCustom {
						customLabel = strings.ToUpper(a.launcherTileDraftColor)
					}
					cBtn := filterChip(c, "tile-color-custom", customLabel, -1, isCustom || a.launcherTileColorPopoverOpen)
					if cBtn.Clicked() {
						a.launcherTileColorPopoverOpen = !a.launcherTileColorPopoverOpen
					}
					ui.Popover(c.Key("tile-color-popover"), cBtn, &a.launcherTileColorPopoverOpen, func() {
						ui.Column(c).Padding(12).Gap(8).Width(248).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
								ui.Text(c, tr.LauncherTileColorCustom).FontSize(12).Bold()
								ui.Text(c, strings.ToUpper(formatHexColor(a.launcherTileColorDraft))).FontSize(12).TextColor(t.TextMuted)
							})
							if ui.ColorPicker(c.Key("tile-color-picker"), &a.launcherTileColorDraft).Changed() {
								if hex := settings.NormalizeThemeColor(formatHexColor(a.launcherTileColorDraft)); hex != "" {
									a.launcherTileDraftColor = hex
								}
							}
						})
					})
				})
			})

			// 底部动作栏
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("tile-custom-cancel"), tr.Cancel).Clicked() {
					a.launcherTileModalOpen = false
					a.launcherTileColorPopoverOpen = false
				}
				if ui.PrimaryButton(c.Key("tile-custom-save"), tr.Save).Clicked() {
					editID := a.launcherTileEditSwID
					sz := a.launcherTileDraftSize
					col := a.launcherTileDraftColor
					lbl := a.launcherTileDraftLabel
					a.launcherTileModalOpen = false
					a.launcherTileColorPopoverOpen = false
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						cur = launcher.SetTileSize(cur, editID, sz, cols)
						cur = launcher.SetTileColor(cur, editID, col)
						cur = launcher.SetTileCustomLabel(cur, editID, lbl)
						return cur
					})
				}
			})
		})
	})
}

func (a *App) launcherHiddenModalView(c *ui.Context, forOverlay bool) {
	if !a.launcherHiddenModalOpen || a.launcherHiddenModalOverlay != forOverlay {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	layout := a.reconciledLauncherLayout()
	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	managedByID := make(map[string]model.Software, len(a.managed))
	for _, sw := range a.managed {
		managedByID[sw.ID] = sw
	}

	ui.Modal(c.Key("modal-launcher-hidden"), &a.launcherHiddenModalOpen, func() {
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, tr.LauncherHiddenModalTitle).FontSize(16).Bold()
			if len(layout.HiddenIDs) == 0 {
				ui.Row(c).Padding(16).Radius(10).Background(p.subtleBg).Center().Children(func() {
					ui.Text(c, tr.LauncherHiddenModalEmpty).FontSize(13).TextColor(t.TextMuted)
				})
			} else {
				ui.Scroll(c.Key("launcher-hidden-scroll")).MaxHeight(300).Children(func() {
					ui.Column(c).Gap(8).Children(func() {
						for _, id := range layout.HiddenIDs {
							sw, ok := managedByID[id]
							if !ok {
								continue
							}
							swID := id
							ui.Row(c.Key("hidden-item-"+swID)).Padding(10, 12).Radius(10).
								Background(p.card).Border(1, p.cardBorder).Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(32, 32).Radius(8).Background(p.subtleBg).Center().Shrink(0).Children(func() {
									a.renderTileSoftwareIcon(c, sw.ExecutablePath, 22, t.Text)
								})
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, a.displayNameFor(sw)).FontSize(13).Bold().SingleLine()
									if sw.ExecutablePath != "" {
										ui.Text(c, filepath.Base(sw.ExecutablePath)).FontSize(11).TextColor(t.TextMuted).SingleLine()
									}
								})
								if ui.Button(c.Key("unhide-"+swID), tr.LauncherHiddenRestore).Clicked() {
									a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
										return launcher.UnhideTile(cur, swID, launcher.DefaultGroupID, cols)
									})
								}
							})
						}
					})
				})
			}

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if len(layout.HiddenIDs) > 0 {
					if ui.Button(c.Key("launcher-unhide-all"), tr.LauncherHiddenRestoreAll).Clicked() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.UnhideAll(cur, cols)
						})
					}
				}
				if ui.PrimaryButton(c.Key("launcher-hidden-close"), tr.Close).Clicked() {
					a.launcherHiddenModalOpen = false
				}
			})
		})
	})
}
