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
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	tileGridUnit = launcher.TileUnit // 48px
	tileGridGap  = launcher.TileGap  // 4px
	tileRadius   = float32(2)
)

// 预声明深浅自适应磁贴与画板配色，零绑定随主题自动切换。
var (
	launcherBoardSurfaceBg = style.LightDark(style.Hex("#e8eaee"), style.Hex("#181a21"))
	launcherFolderDrawerBg = style.LightDark(style.RGBA(244, 246, 249, 0.96), style.RGBA(32, 35, 44, 0.94))

	tileDefaultBg      = style.LightDark(style.RGBA(255, 255, 255, 0.78), style.RGBA(255, 255, 255, 0.09))
	tileDefaultFg      = style.LightDark(style.Hex("#111827"), style.Hex("#f8fafc"))
	tileDefaultMutedFg = style.LightDark(style.RGBA(17, 24, 39, 0.62), style.RGBA(248, 250, 252, 0.65))
	tileDefaultBorder  = style.LightDark(style.RGBA(15, 23, 42, 0.06), style.RGBA(255, 255, 255, 0.08))

	tileAccentBg      = style.LightDark(style.Palette.Accent.Alpha(0.16), style.Palette.Accent.Alpha(0.28))
	tileAccentFg      = style.LightDark(style.Hex("#111827"), style.Hex("#f8fafc"))
	tileAccentMutedFg = style.LightDark(style.RGBA(17, 24, 39, 0.64), style.RGBA(248, 250, 252, 0.68))
	tileAccentBorder  = style.LightDark(style.Palette.Accent.Alpha(0.20), style.Palette.Accent.Alpha(0.32))
)

type groupDragPayload struct {
	GroupID string
}

func (a *App) ensureReconcileCache() {
	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	hRev := a.homeRev.Peek()
	lRev := a.launcherRev.Peek()
	mLen := len(a.managed)
	var mPtr *model.Software
	if mLen > 0 {
		mPtr = &a.managed[0]
	}
	if a.reconcileCacheValid &&
		a.reconcileCacheHomeRev == hRev &&
		a.reconcileCacheLauncherRev == lRev &&
		a.reconcileCacheCols == cols &&
		a.reconcileCacheManagedLen == mLen &&
		a.reconcileCacheManagedPtr == mPtr {
		return
	}
	l := a.launcherLayout
	l.GridCols = cols
	reconciled := launcher.Reconcile(l, a.managed)
	managedByID := make(map[string]model.Software, mLen)
	var presetApps []model.Software
	for _, sw := range a.managed {
		managedByID[sw.ID] = sw
		if len(sw.LaunchPresets) > 0 {
			presetApps = append(presetApps, sw)
		}
	}
	a.reconcileCacheLayout = reconciled
	a.reconcileCacheManagedByID = managedByID
	a.reconcileCacheVisibleCount = launcher.CountVisibleTiles(reconciled)
	a.reconcileCachePresetApps = presetApps
	a.reconcileCacheHomeRev = hRev
	a.reconcileCacheLauncherRev = lRev
	a.reconcileCacheCols = cols
	a.reconcileCacheManagedLen = mLen
	a.reconcileCacheManagedPtr = mPtr
	a.reconcileCacheValid = true
}

func (a *App) reconciledLauncherLayout() launcher.Layout {
	a.ensureReconcileCache()
	return a.reconcileCacheLayout
}

func (a *App) launcherVisibleTileCount() int {
	a.ensureReconcileCache()
	return a.reconcileCacheVisibleCount
}

func (a *App) launcherManagedByID() map[string]model.Software {
	a.ensureReconcileCache()
	return a.reconcileCacheManagedByID
}

func (a *App) launcherPresetApps() []model.Software {
	a.ensureReconcileCache()
	return a.reconcileCachePresetApps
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
	a.bumpLauncher()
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
	return softwareIconSource(sw)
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
	if fromOverlay && a.setLauncherHideOnLaunch.Peek() && !a.launcherOverlayPinned {
		a.HideFloatingLauncher()
	}
}

func (a *App) launchTile(tile launcher.TileConfig, sw model.Software, fromOverlay bool) {
	if tile.IsPreset() {
		if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok {
			a.launchSoftwareWithPreset(sw, pr)
			if fromOverlay && a.setLauncherHideOnLaunch.Peek() && !a.launcherOverlayPinned {
				a.HideFloatingLauncher()
			}
			return
		}
	}
	a.launchFromLauncher(sw, fromOverlay)
}

func (a *App) launcherPageView() {
	c := ui.Current()
	p := palette()
	tr := a.tr()
	sizeR := c.Size()

	availWFn := func() float32 {
		winW := sizeR.Get().Width
		sideW := float32(204)
		if !a.sidebarOpen.Get() {
			sideW = 56
		}
		availW := winW - sideW - 88
		if availW <= 0 {
			return 720
		}
		return availW
	}

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24), style.Gap(12)).Children(func() {
		// 顶部标题与操作栏
		ui.Dynamic(func() {
			_ = a.homeRev.Get()
			_ = a.launcherRev.Get()
			a.ensureReconcileCache()
			layout := a.reconcileCacheLayout
			visibleCount := a.reconcileCacheVisibleCount
			hiddenCount := len(layout.HiddenIDs)
			presetApps := a.reconcileCachePresetApps

			cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
			a.launcherHeaderBar(layout, visibleCount, hiddenCount, presetApps, cols)
		})

		// 搜索与交互提示条（搜索框保持常驻不销毁，避免输入或导航时丢失焦点）
		ui.Show(func() bool {
			_ = a.homeRev.Get()
			return !a.homeLoading && !a.homeNotConfigured && len(a.managed) > 0
		}, func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
				a.launcherSearchField("launcher-page-search", &a.launcherPage, tr.LauncherSearchPlaceholder, 250, func() {
					a.submitLauncherSearch(&a.launcherPage, false)
				})
				ui.Spacer()
				ui.Text(tr.LauncherKeyboardHint).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
			ui.Show(func() bool {
				_ = a.launcherRev.Get()
				return a.launcherBatchMode
			}, func() {
				ui.Dynamic(func() {
					_ = a.homeRev.Get()
					_ = a.launcherRev.Get()
					_ = a.launcherBatchSelRev.Get()
					_ = a.launcherPage.searchQuery.Get()
					layout := a.reconciledLauncherLayout()
					cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
					a.launcherBatchBar(layout, cols)
				})
			})
		})

		// 主体内容（按加载/未配置/正常三态切换，避免普通数据刷新重建滚动容器与快捷键）
		ui.DynamicOn(func() int {
			_ = a.homeRev.Get()
			switch {
			case a.homeLoading:
				return 1
			case a.homeNotConfigured:
				return 2
			default:
				return 0
			}
		}, func(state int) {
			switch state {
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

			default:
				ui.Column().Style(
					style.Grow(1), style.MinHeight(0), style.Padding(14, 16), style.Radius(10),
					style.Background(launcherBoardSurfaceBg), style.BorderWidth(1), style.BorderColor(p.cardBorder),
				).Children(func() {
					a.renderLauncherBoard(&a.launcherPage, false, availWFn)
				})
			}
		})
	})
}

func (a *App) launcherHeaderBar(
	layout launcher.Layout,
	visibleCount, hiddenCount int,
	presetApps []model.Software,
	cols int,
) {
	c := ui.Current()
	p := palette()
	tr := a.tr()

	row := ui.Row().Key("launcher-header-bar").Style(style.Gap(10), style.Align(style.Center))

	winW := c.Size().Get().Width
	sideW := float32(204)
	if !a.sidebarOpen.Get() {
		sideW = 56
	}
	headerAvailW := winW - sideW - 49
	if headerAvailW <= 0 {
		headerAvailW = 760
	}

	row.Children(func() {
		ui.Text(tr.LauncherTitle).Style(style.FontSize(22), style.FontWeight(style.Bold), style.SingleLine(true))
		if visibleCount > 0 {
			ui.Badge(strconv.Itoa(visibleCount)).Style(style.Background(p.subtleBg), style.TextColor(style.Palette.Text))
		}
		ui.Spacer()

		if a.launcherBatchMode {
			ui.PrimaryButton("").Key("btn-launcher-batch-finish").Children(func() {
				ui.Icon(iconCheck).Style(style.FontSize(14))
				ui.Text(tr.Finish).Style(style.SingleLine(true))
			}).OnClick(func() {
				a.exitLauncherBatchMode()
			})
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
		titleW := ui.ShapeText(tr.LauncherTitle, style.Of(style.FontSize(22), style.FontWeight(style.Bold)), 0).Width
		if titleW <= 0 {
			titleW = float32(len([]rune(tr.LauncherTitle))) * 22
		}
		leftW := titleW
		if visibleCount > 0 {
			leftW += 10 + 36
		}
		popTextW := ui.ShapeText(tr.LauncherOpenFloating, style.Of(style.FontSize(13)), 0).Width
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
				ui.Row().Key("launcher-cols-seg").Style(
					style.Padding(3), style.Radius(8), style.Background(p.subtleBg),
					style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(2), style.Align(style.Center),
				).Children(func() {
					segBtn := func(key, text, tip string, active bool, onClick func()) {
						var stateAttr style.Attr
						if active {
							stateAttr = style.Of(
								style.Background(p.card),
								style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: p.shadow}),
							)
						} else {
							stateAttr = style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
						}
						b := ui.ButtonBase().Key(key).Group().
							Style(style.Width(28), style.Height(24), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), stateAttr).
							Label(tip).Tooltip(tip)
						b.Children(func() {
							if active {
								ui.Text(text).Style(style.FontSize(12), style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold), style.SingleLine(true))
							} else {
								ui.Text(text).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)), style.SingleLine(true))
							}
						})
						b.OnClick(onClick)
					}
					segBtn("btn-launcher-cols-6", "6", col6Label, cols == 6, func() { setCols(6) })
					segBtn("btn-launcher-cols-8", "8", col8Label, cols == 8, func() { setCols(8) })
				})
				if hasNextInline {
					verticalSep()
				}
			},
			renderMenu: func(m *ui.Menu) {
				if cols == 8 {
					m.Item(col6Label).Icon(menuIconGrid).OnClick(func() { setCols(6) })
				} else {
					m.Item(col8Label).Icon(menuIconGrid).OnClick(func() { setCols(8) })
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
				btnAttr, iconAttr := hoverIconAttrs(!hasPresets, false, nil)
				if !hasPresets {
					iconAttr = style.TextColor(style.Palette.TextMuted.Alpha(0.45))
				}
				presetBtn := ui.ButtonBase().Key("btn-launcher-presets").Group().
					Style(style.Width(30), style.Height(30), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), btnAttr).
					Disabled(!hasPresets).Label(tr.LauncherPinPresetToolbar)
				if hasPresets {
					presetBtn.Tooltip(tr.LauncherPinPresetMenu)
				} else {
					presetBtn.Tooltip(tr.LauncherPinPresetEmptyTip)
				}
				presetBtn.Children(func() {
					ui.Icon(iconTerminal).Style(style.FontSize(15), iconAttr)
				})
				if hasPresets {
					presetBtn.PopoverMenuButton(func(m *ui.Menu) {
						a.populatePinPresetsMenu(m, presetAppsCopy, layoutCopy, cols)
					}, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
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
				btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
				hiddenBtn := ui.ButtonBase().Key("btn-launcher-hidden").Group().
					Style(style.Width(30), style.Height(30), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), btnAttr).
					Label(hiddenLabel).Tooltip(hiddenLabel)
				hiddenBtn.Children(func() {
					ui.Icon(iconEyeOff).Style(style.FontSize(15), iconAttr)
					if hiddenCount > 0 {
						ui.Box().Key("btn-launcher-hidden-dot").Style(
							style.Width(6), style.Height(6), style.Radius(3),
							style.Position(style.Absolute), style.Top(4), style.Right(4),
							style.Background(style.Palette.Accent),
						).PassThrough(true)
					}
				})
				hiddenBtn.OnClick(func() {
					a.openHiddenTilesModal(false)
				})
			},
			renderMenu: func(m *ui.Menu) {
				m.Item(hiddenLabel).Icon(menuIconEyeOff).OnClick(func() {
					a.openHiddenTilesModal(false)
				})
			},
		})

		// 4. 批量管理
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				iconButton("btn-launcher-batch", iconCheckSquare, tr.BatchManage, visibleCount == 0, false, nil).OnClick(func() {
					a.enterLauncherBatchMode()
				})
			},
			renderMenu: func(m *ui.Menu) {
				m.Item(tr.BatchManage).Icon(menuIconCheckSquare).Disabled(visibleCount == 0).OnClick(func() {
					a.enterLauncherBatchMode()
				})
			},
		})

		// 5. 新建分组
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				iconButton("btn-launcher-new-group", iconPlus, tr.LauncherNewGroup, false, false, nil).OnClick(func() {
					a.openCreateGroupModal(false)
				})
			},
			renderMenu: func(m *ui.Menu) {
				m.Item(tr.LauncherNewGroup).Icon(menuIconPlus).OnClick(func() {
					a.openCreateGroupModal(false)
				})
			},
		})

		// 6. 添加外部文件夹
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				iconButton("btn-launcher-ext-folder", iconExternalLink, tr.LauncherAddExternalFolder, false, false, nil).OnClick(func() {
					a.startAddExternalFolderPicker()
				})
			},
			renderMenu: func(m *ui.Menu) {
				m.Item(tr.LauncherAddExternalFolder).Icon(menuIconExternalLink).OnClick(func() {
					a.startAddExternalFolderPicker()
				})
			},
		})

		// 7. 刷新
		items = append(items, toolbarItem{
			width: 40,
			render: func(_ bool) {
				iconButton("btn-launcher-refresh", iconRefresh, tr.Refresh, false, false, nil).OnClick(func() {
					a.refreshHomeForce()
				})
			},
			renderMenu: func(m *ui.Menu) {
				m.Item(tr.Refresh).Icon(menuIconRefresh).OnClick(func() {
					a.refreshHomeForce()
				})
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
			btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
			moreBtn := ui.ButtonBase().Key("btn-launcher-more").Group().
				Style(style.Width(30), style.Height(30), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), btnAttr).
				Label(tr.HomeMoreActions).Tooltip(tr.HomeMoreActions)
			moreBtn.Children(func() {
				ui.Icon(iconMore).Style(style.FontSize(15), iconAttr)
			})
			moreBtn.PopoverMenuButton(func(m *ui.Menu) {
				for _, ov := range overflowItems {
					ov.renderMenu(m)
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		}

		// 右侧唯一主按钮：呼出悬浮面板
		ui.PrimaryButton("").Key("btn-launcher-popout").Children(func() {
			ui.Icon(iconTiles).Style(style.FontSize(14))
			ui.Text(tr.LauncherOpenFloating).Style(style.SingleLine(true))
		}).OnClick(func() {
			a.ShowFloatingLauncher()
		})
	})
}

func (a *App) launcherBatchBar(layout launcher.Layout, cols int) {
	p := palette()
	tr := a.tr()

	managedByID := a.launcherManagedByID()

	var selectableIDs []string
	trimmedQuery := strings.TrimSpace(a.launcherPage.searchQuery.Peek())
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

	ui.Row().Key("launcher-batch-bar").Style(
		style.Padding(10, 14), style.Radius(10), style.Background(p.accentTint),
		style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.32)),
		style.Gap(8), style.Align(style.Center), style.Wrap(true),
	).Children(func() {
		ui.Icon(iconCheckSquare).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
		ui.Text(i18n.Fmt(tr.BatchSelectedCountFmt, selectedCount)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))

		ui.Button(tr.BatchSelectAll).Key("lbatch-sel-all").
			Disabled(len(selectableIDs) == 0).OnClick(func() {
			if a.launcherBatchSelected == nil {
				a.launcherBatchSelected = make(map[string]bool)
			}
			for _, id := range selectableIDs {
				a.launcherBatchSelected[id] = true
			}
			bumpSig(a.launcherBatchSelRev)
		})
		ui.Button(tr.BatchInvertSelection).Key("lbatch-invert").
			Disabled(len(selectableIDs) == 0).OnClick(func() {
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
			bumpSig(a.launcherBatchSelRev)
		})
		ui.Button(tr.BatchClearSelection).Key("lbatch-clear").
			Disabled(selectedCount == 0).OnClick(func() {
			a.launcherBatchSelected = make(map[string]bool)
			bumpSig(a.launcherBatchSelRev)
		})

		ui.Spacer()

		// 1. 移动到分组
		moveBtn := ui.Button("").Key("lbatch-move").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(iconFolder).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
			ui.Text(tr.BatchMoveToGroup).Style(style.SingleLine(true))
			ui.Icon(iconDown).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		if selectedCount > 0 {
			idsCopy := slices.Clone(selectedIDs)
			groupsCopy := slices.Clone(layout.Groups)
			moveBtn.PopoverMenuButton(func(m *ui.Menu) {
				for _, g := range groupsCopy {
					gid := g.ID
					gName := a.groupDisplayName(g, tr)
					m.Item(gName).Icon(menuIconFolder).OnClick(func() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.MoveTilesToGroup(cur, idsCopy, gid, cols)
						})
						a.launcherBatchSelected = make(map[string]bool)
						a.bumpLauncher()
						a.toast(tr.Success, i18n.Fmt(tr.BatchMovedToGroupFmt, len(idsCopy), gName))
					})
				}
				m.Separator()
				m.Item(tr.BatchNewGroupAndMove).Icon(menuIconPlus).OnClick(func() {
					a.openBatchNewGroupModal("launcher", idsCopy)
				})
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		}

		// 2. 调整尺寸
		sizeBtn := ui.Button("").Key("lbatch-size").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(iconTiles).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
			ui.Text(tr.BatchTileSize).Style(style.SingleLine(true))
			ui.Icon(iconDown).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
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
					m.Item(item.label).OnClick(func() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.SetTilesSize(cur, idsCopy, sz, cols)
						})
					})
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		}

		// 3. 调整配色
		colorBtn := ui.Button("").Key("lbatch-color").Disabled(selectedCount == 0).Children(func() {
			ui.Icon(iconPalette).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
			ui.Text(tr.BatchTileColor).Style(style.SingleLine(true))
			ui.Icon(iconDown).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		if selectedCount > 0 {
			idsCopy := slices.Clone(selectedIDs)
			colorBtn.PopoverMenuButton(func(m *ui.Menu) {
				m.Item(tr.LauncherTileColorDefault).OnClick(func() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.SetTilesColor(cur, idsCopy, "")
					})
				})
				m.Item(tr.LauncherTileColorAccent).OnClick(func() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.SetTilesColor(cur, idsCopy, launcher.ColorAccent)
					})
				})
				m.Separator()
				for i, hexCol := range launcher.PresetTileColors {
					colSpec := hexCol
					lbl := hexCol
					if i < len(tr.BatchColorPresets) && tr.BatchColorPresets[i] != "" {
						lbl = tr.BatchColorPresets[i]
					}
					m.Item(lbl).OnClick(func() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.SetTilesColor(cur, idsCopy, colSpec)
						})
					})
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideBottom, Align: style.End},
			})
		}

		// 4. 合并为磁贴文件夹
		ui.Button("").Key("lbatch-merge").Disabled(len(nonFolderSelectedIDs) < 2).Children(func() {
			ui.Icon(iconFolder).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
			ui.Text(tr.BatchMergeFolder).Style(style.SingleLine(true))
		}).OnClick(func() {
			nfCopy := slices.Clone(nonFolderSelectedIDs)
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.MergeTilesIntoFolder(cur, nfCopy, "", cols)
			})
			a.launcherBatchSelected = make(map[string]bool)
			a.bumpLauncher()
			a.toast(tr.Success, i18n.Fmt(tr.BatchMergeFolderDoneFmt, len(nfCopy)))
		})

		// 5. 批量隐藏
		ui.Button("").Key("lbatch-hide").Disabled(selectedCount == 0).
			Style(style.TextColor(style.Palette.Danger)).Children(func() {
			ui.Icon(iconEyeOff).Style(style.FontSize(14), style.TextColor(style.Palette.Danger))
			ui.Text(tr.LauncherTileHide).Style(style.TextColor(style.Palette.Danger), style.SingleLine(true))
		}).OnClick(func() {
			idsCopy := slices.Clone(selectedIDs)
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.HideTiles(cur, idsCopy, cols)
			})
			a.launcherBatchSelected = make(map[string]bool)
			a.bumpLauncher()
			a.toast(tr.Success, i18n.Fmt(tr.BatchHiddenInLauncherFmt, len(idsCopy)))
		})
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
				item.OnClick(func() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						if pinned {
							return launcher.UnpinPresetTile(cur, swCopy.ID, prCopy.ID, cols)
						}
						return launcher.PinPresetTile(cur, swCopy.ID, prCopy.ID, launcher.DefaultGroupID, cols)
					})
				})
			}
		}).Icon(menuIconTerminal)
	}
}

func (a *App) launcherSearchField(key string, st *launcherViewState, placeholder string, width float32, onSubmit func()) {
	focused := ui.NewSignal(false)
	isOverlay := st == &a.launcherOverlay

	sizeAttr := style.Of(style.Grow(1), style.MinWidth(0))
	if width > 0 {
		sizeAttr = style.Width(width)
	}

	row := ui.Row().Key(key).Style(
		style.Height(32), style.Padding(0, 8), style.Radius(6),
		style.Background(style.Palette.Surface),
		style.Align(style.Center), style.Gap(6), style.Cursor(style.CursorText),
		sizeAttr,
		style.Dynamic(func() style.Attr {
			if focused.Get() {
				return style.Of(style.BorderWidth(1.5), style.BorderColor(style.Palette.Accent))
			}
			return style.Of(style.BorderWidth(1), style.BorderColor(style.Palette.Border))
		}),
	)

	var in *ui.TextInputElement
	row.Children(func() {
		ui.Icon(iconSearch).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		in = ui.TextInputBase(st.searchQuery).
			Placeholder(placeholder).Search()
		in.Key(key+"-input").Label(placeholder).Style(style.Grow(1), style.MinWidth(0))
		in.OnFocus(func(f bool) {
			focused.Set(f)
		})
		in.OnSubmit(func() {
			if onSubmit != nil {
				onSubmit()
			}
		})
		// 搜索框为空时拦截左右方向键并转发为磁贴空间导航，避免空输入框吞掉光标移动键
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == 0 && (k.Key == ui.KeyLeft || k.Key == ui.KeyRight) && strings.TrimSpace(k.Text()) == "" {
				dir := launcher.DirRight
				if k.Key == ui.KeyLeft {
					dir = launcher.DirLeft
				}
				a.navigateLauncherSpatial(st, isOverlay, dir)
				return true
			}
			return false
		})
		ui.Watch(st.focusSearchSeq.Get, func(seq, _ uint64) {
			if seq > 0 && in != nil {
				in.Focus()
			}
		})
		ui.Show(func() bool { return st.searchQuery.Get() != "" }, func() {
			btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
			clearBtn := ui.ButtonBase().Key(key+"-clear").Group().
				Style(style.Width(16), style.Height(16), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), btnAttr).
				Label(a.tr().ClearFilter)
			clearBtn.Children(func() {
				ui.Icon(iconX).Style(style.FontSize(10), iconAttr)
			})
			clearBtn.OnClick(func() {
				st.searchQuery.Set("")
				st.selectedID = ""
				a.bumpLauncher()
				if in != nil {
					in.Focus()
				}
			})
		})
	})

	row.OnClick(func() {
		if in != nil {
			in.Focus()
		}
	})
}

func (a *App) groupGridRectFor(st *launcherViewState, gid string) (ui.Rect, bool) {
	if st.groupGridBoxes != nil {
		if el, ok := st.groupGridBoxes[gid]; ok {
			if r := el.LayoutBounds(); r.W > 0 || r.H > 0 {
				return r, true
			}
		}
	}
	if st.groupGridRects != nil {
		if r, ok := st.groupGridRects[gid]; ok && (r.W > 0 || r.H > 0) {
			return r, true
		}
	}
	return ui.Rect{}, false
}

func (a *App) buildLauncherNavItems(st *launcherViewState) (navItems []launcher.NavItem, tileByID map[string]launcher.TileConfig, managedByID map[string]model.Software) {
	cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
	gridW, _ := launcher.GridPixelSize(cols, 1, tileGridUnit, tileGridGap)
	baseLayout := a.reconciledLauncherLayout()
	managedByID = a.launcherManagedByID()
	tileByID = make(map[string]launcher.TileConfig)

	trimmedQuery := strings.TrimSpace(st.searchQuery.Peek())
	if trimmedQuery != "" {
		matched := launcher.FilterTiles(baseLayout, managedByID, trimmedQuery, a.displayNameFor)
		searchPlaced, _ := launcher.PackTiles(matched, cols)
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
		return navItems, tileByID, managedByID
	}

	for gi, g := range baseLayout.Groups {
		if g.Collapsed {
			continue
		}
		gr, hasGR := a.groupGridRectFor(st, g.ID)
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
	return navItems, tileByID, managedByID
}

func (a *App) canUseLauncherKeys(st *launcherViewState, isOverlay bool) bool {
	if isOverlay {
		if !a.launcherVisible || a.hasOverlayModalOpen() {
			return false
		}
	} else if a.page.Peek() != pageLauncher || a.anyModalOpen() {
		return false
	}
	return st.editingGroupID == "" && !st.editingFolderTitle
}

func (a *App) submitLauncherSearch(st *launcherViewState, isOverlay bool) {
	if !a.canUseLauncherKeys(st, isOverlay) {
		return
	}
	if !isOverlay && a.launcherBatchMode {
		return
	}
	navItems, tileByID, managedByID := a.buildLauncherNavItems(st)
	if len(navItems) == 0 {
		return
	}
	targetID := st.selectedID
	if _, ok := tileByID[targetID]; !ok {
		targetID = navItems[0].TileID
	}
	if tl, ok := tileByID[targetID]; ok {
		if sw, hasSw := managedByID[tl.SoftwareID]; hasSw {
			a.launchTile(tl, sw, isOverlay)
		}
	}
}

func (a *App) navigateLauncherSpatial(st *launcherViewState, isOverlay bool, dir launcher.Direction) {
	if !a.canUseLauncherKeys(st, isOverlay) {
		return
	}
	navItems, _, _ := a.buildLauncherNavItems(st)
	if len(navItems) == 0 {
		return
	}
	nextID := launcher.NavigateSpatial(navItems, st.selectedID, dir)
	if nextID != st.selectedID {
		st.setSelectedID(nextID)
	}
}

func (a *App) updateTileDragPreview(c *ui.Context, st *launcherViewState, baseLayout launcher.Layout, cols int) {
	if !st.drag.active {
		return
	}
	draggedTilePtr, _ := launcher.FindTileByID(baseLayout, st.drag.tileID)
	if draggedTilePtr == nil {
		st.resetDrag()
		return
	}

	dragFloatX := st.drag.startWinX + st.drag.accumDX
	dragFloatY := st.drag.startWinY + st.drag.accumDY
	st.drag.floatX = dragFloatX
	st.drag.floatY = dragFloatY
	floatCX := dragFloatX + st.drag.tileW/2
	floatCY := dragFloatY + st.drag.tileH/2

	targetGID := a.resolveDropGroup(baseLayout, st, floatCX, floatCY)
	gr, _ := a.groupGridRectFor(st, targetGID)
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
			if st.drag.mergeTimerCancel != nil {
				st.drag.mergeTimerCancel()
				st.drag.mergeTimerCancel = nil
			}
			st.drag.mergeCandidateID = candID
			st.drag.mergeHoverSince = c.Now()
			st.drag.mergeReady = false
			watchCand := candID
			watchTile := st.drag.tileID
			st.drag.mergeTimerCancel = c.After(500*time.Millisecond, func() {
				if st.drag.active && st.drag.tileID == watchTile && st.drag.mergeCandidateID == watchCand {
					st.drag.mergeReady = true
					st.drag.hasPlaceholder = false
					st.drag.hasTarget = false
					st.drag.previewPos = nil
					st.drag.groupRows = nil
					bumpSig(st.dragRev)
				}
			})
		}
	} else {
		if st.drag.mergeTimerCancel != nil {
			st.drag.mergeTimerCancel()
			st.drag.mergeTimerCancel = nil
		}
		st.drag.mergeCandidateID = ""
		st.drag.mergeReady = false
	}

	previewLayout, px, py := launcher.PreviewMoveTile(baseLayout, st.drag.tileID, targetGID, snapCol, snapRow, cols)
	switch {
	case candID == "":
		st.drag.targetGroupID = targetGID
		st.drag.targetCol = px
		st.drag.targetRow = py
		st.drag.hasTarget = true
		st.drag.hasPlaceholder = true
		st.drag.placeholderGroupID = targetGID
		st.drag.placeholderCol = px
		st.drag.placeholderRow = py

		pos := make(map[string]ui.Point)
		gRows := make(map[string]int, len(previewLayout.Groups))
		_, ph := launcher.TileSpan(draggedTilePtr.Size)
		for _, g := range previewLayout.Groups {
			rows := launcher.GroupGridRows(g.Tiles)
			if g.ID == targetGID && py+ph > rows {
				rows = py + ph
			}
			if rows < 2 {
				rows = 2
			}
			gRows[g.ID] = rows
			for _, tl := range g.Tiles {
				tid := tl.EffectiveID()
				if tid == st.drag.tileID {
					continue
				}
				cw, rh := launcher.TileSpan(tl.Size)
				tx, ty, _, _ := launcher.TilePixelRect(tl.X, tl.Y, cw, rh, tileGridUnit, tileGridGap)
				pos[tid] = ui.Point{X: tx, Y: ty}
			}
		}
		st.drag.previewPos = pos
		st.drag.groupRows = gRows

	case !st.drag.mergeReady:
		st.drag.targetGroupID = targetGID
		st.drag.targetCol = px
		st.drag.targetRow = py
		st.drag.hasTarget = true
		st.drag.hasPlaceholder = false
		st.drag.previewPos = nil
		st.drag.groupRows = nil

	default:
		st.drag.hasTarget = false
		st.drag.hasPlaceholder = false
		st.drag.previewPos = nil
		st.drag.groupRows = nil
	}

	bumpSig(st.dragRev)
}

type launcherScrollBand struct {
	minY float32
	maxY float32
}

type visibleTileSpec struct {
	id         string
	tile       launcher.TileConfig
	sw         model.Software
	x, y, w, h float32
}

func (a *App) renderLauncherBoard(st *launcherViewState, isOverlay bool, availWFn func() float32) {
	c := ui.Current()
	p := palette()
	tr := a.tr()
	sizeR := c.Size()

	if st.groupGridBoxes == nil {
		st.groupGridBoxes = make(map[string]ui.Element)
	}
	if st.groupGridRects == nil {
		st.groupGridRects = make(map[string]ui.Rect)
	}
	if st.tileRects == nil {
		st.tileRects = make(map[string]ui.Rect)
	}
	if st.mountedTiles == nil {
		st.mountedTiles = make(map[string]*mountedTileRef)
	}

	// 面板级共享 3D 按压倾斜动画（同一时刻最多按压一个磁贴，从 3N 个动画降至 3 个）
	rotX := ui.AnimateTo(st.tiltTargetX.Get, ui.Animation{Duration: 95 * time.Millisecond})
	rotY := ui.AnimateTo(st.tiltTargetY.Get, ui.Animation{Duration: 95 * time.Millisecond})
	tiltScale := ui.AnimateTo(st.tiltTargetS.Get, ui.Animation{Duration: 95 * time.Millisecond})

	// 仅在拖拽进行中按需通知已挂载磁贴重绘（空闲时零开销）
	ui.Effect(func() {
		if !st.dragActiveSig.Get() {
			return
		}
		_ = st.dragRev.Get()
		for _, ref := range st.mountedTiles {
			ref.el.Repaint()
		}
	})

	// 键盘导航、回车启动与 Escape 快捷键（随当前磁贴面板生命周期注册一次，页面隐藏时自动忽略）
	ui.Shortcut(0, ui.KeyEnter, func() {
		a.submitLauncherSearch(st, isOverlay)
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		a.navigateLauncherSpatial(st, isOverlay, launcher.DirDown)
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		a.navigateLauncherSpatial(st, isOverlay, launcher.DirUp)
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if !c.FocusTakesText() || strings.TrimSpace(st.searchQuery.Peek()) == "" {
			a.navigateLauncherSpatial(st, isOverlay, launcher.DirRight)
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if !c.FocusTakesText() || strings.TrimSpace(st.searchQuery.Peek()) == "" {
			a.navigateLauncherSpatial(st, isOverlay, launcher.DirLeft)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if isOverlay {
			if !a.launcherVisible {
				return
			}
		} else if a.page.Peek() != pageLauncher {
			return
		}
		if st.editingGroupID != "" {
			st.editingGroupID = ""
			st.editingGroupText.Set("")
			a.bumpLauncher()
			return
		}
		if st.editingFolderTitle {
			st.editingFolderTitle = false
			a.bumpLauncher()
			return
		}
		if !a.canUseLauncherKeys(st, isOverlay) {
			return
		}
		if st.expandedFolderID != "" {
			st.expandedFolderID = ""
			a.bumpLauncher()
		} else if strings.TrimSpace(st.searchQuery.Peek()) != "" {
			st.searchQuery.Set("")
			st.setSelectedID("")
			a.bumpLauncher()
		} else if isOverlay {
			a.HideFloatingLauncher()
		}
	})

	// 面板级光标位置跟踪，仅重绘距光标 115px 内的已挂载磁贴（消除全量 Effect 重绘风暴）
	const revealRadius = float32(115)
	boardHost := ui.Column().Style(style.Grow(1), style.MinHeight(0))
	boardHost.OnPointerMove(func(x, y float32) {
		b := boardHost.Bounds()
		st.pointerOver = true
		st.winMX = b.X + x
		st.winMY = b.Y + y
		if st.drag.active {
			return
		}
		mx, my := st.winMX, st.winMY
		for _, ref := range st.mountedTiles {
			r := ref.el.Bounds()
			near := r.W > 0 && r.H > 0 &&
				mx >= r.X-revealRadius && mx <= r.X+r.W+revealRadius &&
				my >= r.Y-revealRadius && my <= r.Y+r.H+revealRadius
			if near || ref.revealed {
				ref.revealed = near
				ref.el.Repaint()
			}
		}
	})
	boardHost.OnHover(func(in bool) {
		if !in {
			st.pointerOver = false
			for _, ref := range st.mountedTiles {
				if ref.revealed {
					ref.revealed = false
					ref.el.Repaint()
				}
			}
		}
	})

	// 通过 Memo 缓存多列分组列数，避免窗口微调像素时频繁重建整棵磁贴树
	const groupColGap = float32(24)
	groupColsMemo := ui.NewMemo(func() int {
		_ = a.launcherRev.Get()
		cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
		gridW, _ := launcher.GridPixelSize(cols, 1, tileGridUnit, tileGridGap)
		boardW := availWFn()
		if boardW <= 0 {
			boardW = 720
		}
		return launcher.ComputeGroupColumns(boardW-8, gridW, groupColGap)
	})

	// 量化滚动视口区间（每 208px 步进 + 220px 上下缓冲），驱动磁贴虚拟化挂载
	const bandStep = float32(208)
	const overscanPx = float32(220)
	bandMemo := ui.NewMemo(func() launcherScrollBand {
		sy := st.scrollState.Y()
		vh := sizeR.Get().Height
		if vh <= 0 {
			vh = 720
		}
		boardH := vh - 140
		if boardH < 360 {
			boardH = 360
		}
		bucket := float32(int(sy/bandStep)) * bandStep
		top := bucket - overscanPx
		if top < 0 {
			top = 0
		}
		bot := bucket + bandStep + boardH + overscanPx
		return launcherScrollBand{minY: top, maxY: bot}
	})

	scrollKey := "launcher-page-scroll"
	if isOverlay {
		scrollKey = "launcher-overlay-scroll"
	}

	// 通过 Watch 的 apply 阶段维护当前有效选中项，避免在 ui.Dynamic 渲染体内写入信号
	type launcherSelectionSyncKey struct {
		homeRev     uint64
		launcherRev uint64
		query       string
	}
	ui.Watch(func() launcherSelectionSyncKey {
		return launcherSelectionSyncKey{
			homeRev:     a.homeRev.Get(),
			launcherRev: a.launcherRev.Get(),
			query:       strings.TrimSpace(st.searchQuery.Get()),
		}
	}, func(k, _ launcherSelectionSyncKey) {
		a.ensureReconcileCache()
		baseLayout := a.reconcileCacheLayout
		if k.query != "" {
			matched := launcher.FilterTiles(baseLayout, a.reconcileCacheManagedByID, k.query, a.displayNameFor)
			if len(matched) == 0 {
				if st.selectedID != "" {
					st.setSelectedID("")
				}
				return
			}
			cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
			searchPlaced, _ := launcher.PackTiles(matched, cols)
			selValid := false
			for _, pt := range searchPlaced {
				if pt.Tile.EffectiveID() == st.selectedID {
					selValid = true
					break
				}
			}
			if !selValid && len(searchPlaced) > 0 {
				st.setSelectedID(searchPlaced[0].Tile.EffectiveID())
			}
			return
		}
		if st.selectedID != "" {
			if tl, _ := launcher.FindTileByID(baseLayout, st.selectedID); tl == nil || tl.IsFolder() {
				st.setSelectedID("")
			}
		}
	})

	boardHost.Children(func() {
		ui.ScrollView().Key(scrollKey).TrackScroll(st.scrollState).Style(style.Grow(1)).Children(func() {
			ui.Dynamic(func() {
				_ = a.homeRev.Get()
				_ = a.launcherRev.Get()
				query := st.searchQuery.Get()
				groupCols := groupColsMemo.Get()

				cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
				gridW, _ := launcher.GridPixelSize(cols, 1, tileGridUnit, tileGridGap)

				a.ensureReconcileCache()
				managedByID := a.reconcileCacheManagedByID
				baseLayout := a.reconcileCacheLayout
				trimmedQuery := strings.TrimSpace(query)

				if trimmedQuery == "" && a.reconcileCacheVisibleCount == 0 {
					ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
						ui.Column().Style(
							style.MaxWidth(420), style.Padding(28, 32), style.Gap(12), style.Radius(14),
							style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
							style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: p.shadow}),
							style.Align(style.Center), style.Justify(style.Center),
						).Children(func() {
							ui.Box().Style(style.Width(54), style.Height(54), style.Radius(14), style.Background(p.subtleBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Icon(iconTiles).Style(style.FontSize(26), style.TextColor(style.Palette.Accent))
							})
							ui.Text(tr.LauncherEmptyTitle).Style(style.FontSize(16), style.FontWeight(style.Bold), style.TextAlign(style.Center))
							ui.Text(tr.LauncherEmptyHint).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
							if len(baseLayout.HiddenIDs) > 0 {
								ui.Button(i18n.Fmt(tr.LauncherHiddenAppsFmt, len(baseLayout.HiddenIDs))).Key("launcher-empty-hidden").OnClick(func() {
									a.openHiddenTilesModal(isOverlay)
								})
							}
						})
					})
					return
				}

				if trimmedQuery != "" {
					matched := launcher.FilterTiles(baseLayout, managedByID, trimmedQuery, a.displayNameFor)
					if len(matched) == 0 {
						emptySearchView(tr.LauncherNoSearchResults, tr.NoMatchingResultsHint, tr.ClearFilter, func() {
							st.searchQuery.Set("")
							st.setSelectedID("")
							a.bumpLauncher()
						})
						return
					}
					searchPlaced, searchRows := launcher.PackTiles(matched, cols)
					_, gh := launcher.GridPixelSize(cols, searchRows, tileGridUnit, tileGridGap)
					sGridW, _ := launcher.GridPixelSize(cols, 1, tileGridUnit, tileGridGap)
					board := ui.Box().Key("launcher-search-grid").Style(style.Width(sGridW), style.Height(gh))
					board.Children(func() {
						ui.For(func() []visibleTileSpec {
							band := bandMemo.Get()
							selID := st.selectedSig.Get()
							out := make([]visibleTileSpec, 0, min(len(searchPlaced), 40))
							for _, pt := range searchPlaced {
								sw, ok := managedByID[pt.Tile.SoftwareID]
								if !ok {
									continue
								}
								x, y, w, h := launcher.TileRect(pt, tileGridUnit, tileGridGap)
								tid := pt.Tile.EffectiveID()
								if tid == selID || (y+h >= band.minY && y <= band.maxY) {
									out = append(out, visibleTileSpec{
										id: tid, tile: pt.Tile, sw: sw, x: x, y: y, w: w, h: h,
									})
								}
							}
							return out
						}, func(sp visibleTileSpec) string {
							return sp.id
						}, func(sp visibleTileSpec) {
							a.renderTileCard(st, isOverlay, "", sp.tile, sp.sw, sp.x, sp.y, sp.w, sp.h, baseLayout, managedByID, cols, false, rotX, rotY, tiltScale)
						})
					})
					return
				}

				// 重置当前可见分组盒映射表
				st.groupGridBoxes = make(map[string]ui.Element, len(baseLayout.Groups))

				// 多列瀑布流（最短列优先）排布分组容器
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
				totalGroups := len(baseLayout.Groups)
				ui.Row().Style(style.Gap(groupColGap), style.Padding(2, 4, 20, 0), style.Align(style.Start)).Children(func() {
					for colIdx, groupIndices := range colAssignments {
						ui.Column().Key(colKeyPrefix+strconv.Itoa(colIdx)).Style(style.Width(gridW), style.Gap(20)).Children(func() {
							var colTopY float32 = 2
							for _, gIdx := range groupIndices {
								if gIdx < 0 || gIdx >= len(baseLayout.Groups) {
									continue
								}
								g := baseLayout.Groups[gIdx]
								groupGridTopY := colTopY + 36
								a.renderLauncherGroup(st, isOverlay, g, totalGroups, baseLayout, cols, gridW, managedByID, groupGridTopY, bandMemo, rotX, rotY, tiltScale)
								colTopY += estimateGroupH(g) + 20
							}
						})
					}
				})
			})
		})
	})

	// 悬浮绘制正在拖拽的磁贴（置于窗口顶层 Overlay，跟随光标平滑移动且不卸载拖拽源节点）
	ui.Show(func() bool {
		if !st.dragActiveSig.Get() {
			return false
		}
		_ = st.dragRev.Get()
		return st.drag.active && st.drag.tileID != "" && strings.TrimSpace(st.searchQuery.Peek()) == ""
	}, func() {
		ui.Overlay(func() {
			a.renderFloatingDraggedTile(st)
		})
	})
}

func (a *App) resolveDropGroup(layout launcher.Layout, st *launcherViewState, cx, cy float32) string {
	bestID := ""
	bestDist := float32(math.MaxFloat32)
	for _, g := range layout.Groups {
		if g.Collapsed {
			continue
		}
		gr, ok := a.groupGridRectFor(st, g.ID)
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
	st *launcherViewState,
	isOverlay bool,
	g launcher.TileGroup,
	totalGroups int,
	baseLayout launcher.Layout,
	cols int,
	gridW float32,
	managedByID map[string]model.Software,
	groupGridTopY float32,
	bandMemo *ui.Memo[launcherScrollBand],
	rotX, rotY, tiltScale *ui.Animated,
) {
	p := palette()
	tr := a.tr()

	keyPrefix := "lgrp-"
	if isOverlay {
		keyPrefix = "ov-lgrp-"
	}

	inBatchMode := !isOverlay && a.launcherBatchMode
	col := ui.Column().Key(keyPrefix+g.ID).Style(style.Width(gridW), style.Gap(6))
	if !inBatchMode {
		dragOver := false
		col.OnDragOver(func(gp groupDragPayload, over bool) {
			next := over && gp.GroupID != g.ID
			if dragOver != next {
				dragOver = next
				col.Repaint()
			}
		})
		col.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			if dragOver {
				painter.Fill(ui.Rect{X: r.X - 4, Y: r.Y, W: 3, H: 28}, style.Palette.Accent, 1.5)
			}
		})
		col.OnDrop(func(dropped groupDragPayload, _ ui.Point) {
			dragOver = false
			col.Repaint()
			if dropped.GroupID != "" && dropped.GroupID != g.ID {
				srcGID := dropped.GroupID
				dstGID := g.ID
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.ReorderGroupBefore(cur, srcGID, dstGID)
				})
			}
		})
	}

	col.Children(func() {
		groupTitle := a.groupDisplayName(g, tr)
		headerKey := keyPrefix + "hdr-" + g.ID

		hdr := ui.Row().Key(headerKey).Group().Style(
			style.Height(30), style.Padding(0, 4), style.Radius(6),
			style.Gap(6), style.Align(style.Center), style.Width(style.Fill),
		)

		hdr.Children(func() {
			if !inBatchMode && totalGroups > 1 {
				grip := ui.Box().Key(headerKey+"-grip").Style(
					style.Width(20), style.Height(22), style.Radius(4),
					style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
					style.Opacity(0.45), style.GroupHover(style.Opacity(1)), style.Hover(style.Opacity(1)),
				).Tooltip(tr.LauncherGroupMoveUp)
				grip.Drag(groupDragPayload{GroupID: g.ID})
				grip.Children(func() {
					ui.Icon(iconGrip).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				})
			}

			if !inBatchMode && st.editingGroupID == g.ID {
				committed := false
				commitRename := func() {
					if committed || st.editingGroupID != g.ID {
						return
					}
					committed = true
					newName := strings.TrimSpace(st.editingGroupText.Peek())
					gid := g.ID
					st.editingGroupID = ""
					st.editingGroupText.Set("")
					if newName != "" || gid == launcher.DefaultGroupID {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.RenameGroup(cur, gid, newName)
						})
					} else {
						a.bumpLauncher()
					}
				}
				in := ui.TextInput(st.editingGroupText).
					Placeholder(tr.LauncherGroupNamePlaceholder)
				in.Key(headerKey+"-edit").AutoFocus().Style(style.Grow(1), style.MinWidth(0))
				in.OnSubmit(commitRename)
				in.OnFocusLeave(commitRename)
				in.OnKey(func(k ui.KeyEvent) bool {
					if k.Mods == 0 && k.Key == ui.KeyEscape {
						committed = true
						st.editingGroupID = ""
						st.editingGroupText.Set("")
						a.bumpLauncher()
						return true
					}
					return false
				})
			} else if inBatchMode {
				ui.Row().Key(headerKey+"-title-static").Style(style.Height(26), style.Padding(0, 6), style.Align(style.Center), style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(groupTitle).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text), style.SingleLine(true), style.MinWidth(0))
				})
			} else {
				titleBtn := ui.ButtonBase().Key(headerKey+"-title").Style(
					style.Height(26), style.Padding(0, 6), style.Radius(5),
					style.Justify(style.Start), style.Align(style.Center),
					style.Grow(1), style.MinWidth(0), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.Text.Alpha(0.06))),
				).Label(groupTitle).Tooltip(tr.LauncherGroupRename)
				titleBtn.Children(func() {
					ui.Text(groupTitle).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text), style.SingleLine(true), style.MinWidth(0))
				})
				titleBtn.OnClick(func() {
					st.editingGroupID = g.ID
					st.editingGroupText.Set(groupTitle)
					a.bumpLauncher()
				})
			}

			if inBatchMode && len(g.Tiles) > 0 {
				ui.Dynamic(func() {
					_ = a.launcherBatchSelRev.Get()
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
					var stateAttr style.Attr
					fg := style.Palette.TextMuted
					if allGroupChecked {
						stateAttr = style.Of(style.Background(p.accentTint), style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.4)))
						fg = style.Palette.Accent
					} else {
						stateAttr = style.Hover(style.Background(style.Palette.Text.Alpha(0.08)))
					}
					grpSelBtn := ui.ButtonBase().Key(headerKey+"-batch-sel").Style(
						style.Height(22), style.Padding(0, 8), style.Radius(999),
						style.Align(style.Center), style.Justify(style.Center),
						style.Cursor(style.CursorPointer), stateAttr,
					).Label(grpBtnLabel)
					grpSelBtn.Children(func() {
						ui.Text(grpBtnLabel).Style(style.FontSize(11), style.TextColor(fg), style.SingleLine(true))
					})
					grpSelBtn.OnClick(func() {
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
						bumpSig(a.launcherBatchSelRev)
					})
				})
			}

			chevIco := iconDown
			chevTip := tr.LauncherGroupCollapse
			if g.Collapsed {
				chevIco = iconChevronRight
				chevTip = tr.LauncherGroupExpand
			}
			chevBtnAttr, chevIconAttr := hoverIconAttrs(false, false, nil)
			var chevFade style.Attr
			if !g.Collapsed {
				chevFade = style.Of(style.Opacity(0.4), style.GroupHover(style.Opacity(1)), style.Hover(style.Opacity(1)))
			}
			chevBtn := ui.ButtonBase().Key(headerKey+"-chev").Group().Style(
				style.Width(24), style.Height(24), style.Radius(5),
				style.Align(style.Center), style.Justify(style.Center),
				chevBtnAttr, chevFade,
			).Label(chevTip).Tooltip(chevTip)
			chevBtn.Children(func() {
				ui.Icon(chevIco).Style(style.FontSize(13), chevIconAttr)
			})
			chevBtn.OnClick(func() {
				gid := g.ID
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.ToggleGroupCollapse(cur, gid)
				})
			})

			if !inBatchMode && totalGroups > 1 {
				delBtnAttr, delIconAttr := hoverIconAttrs(false, true, nil)
				delBtn := ui.ButtonBase().Key(headerKey+"-del").Group().Style(
					style.Width(24), style.Height(24), style.Radius(5),
					style.Align(style.Center), style.Justify(style.Center),
					delBtnAttr,
					style.Opacity(0), style.GroupHover(style.Opacity(1)), style.Hover(style.Opacity(1)),
				).Label(tr.LauncherGroupDelete).Tooltip(tr.LauncherGroupDelete)
				delBtn.Children(func() {
					ui.Icon(iconTrash).Style(style.FontSize(12), delIconAttr)
				})
				delBtn.OnClick(func() {
					gid := g.ID
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.DeleteGroup(cur, gid, cols)
					})
				})
			}
		})

		if g.Collapsed {
			delete(st.groupGridBoxes, g.ID)
			delete(st.groupGridRects, g.ID)
			return
		}

		baseRows := launcher.GroupGridRows(g.Tiles)
		if baseRows < 2 {
			baseRows = 2
		}
		_, baseGH := launcher.GridPixelSize(cols, baseRows, tileGridUnit, tileGridGap)
		gid := g.ID
		gridBox := ui.Box().Key(keyPrefix+"grid-"+g.ID).Style(
			style.Width(gridW),
			style.Height(func() float32 {
				if !st.dragActiveSig.Get() {
					return baseGH
				}
				_ = st.dragRev.Get()
				if st.drag.active && st.drag.groupRows != nil {
					if r, ok := st.drag.groupRows[gid]; ok && r > 0 {
						_, gh := launcher.GridPixelSize(cols, r, tileGridUnit, tileGridGap)
						return gh
					}
				}
				return baseGH
			}),
		)
		st.groupGridBoxes[g.ID] = gridBox

		var expandedFolder *launcher.TileConfig
		for i := range g.Tiles {
			if st.expandedFolderID == g.Tiles[i].EffectiveID() && g.Tiles[i].IsFolder() {
				cp := g.Tiles[i]
				expandedFolder = &cp
				break
			}
		}

		// 预计算组内每个磁贴的静态坐标，供视口虚拟化快速过滤
		allTileSpecs := make([]visibleTileSpec, 0, len(g.Tiles))
		for _, tl := range g.Tiles {
			tid := tl.EffectiveID()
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
			allTileSpecs = append(allTileSpecs, visibleTileSpec{
				id: tid, tile: tl, sw: sw, x: tx, y: ty, w: tw, h: th,
			})
		}

		gridBox.Children(func() {
			// 空分组提示框（拖拽占位框落入该组时自动隐藏）
			if len(g.Tiles) == 0 {
				ui.Show(func() bool {
					if !st.dragActiveSig.Get() {
						return true
					}
					_ = st.dragRev.Get()
					return !(st.drag.active && st.drag.hasPlaceholder && st.drag.placeholderGroupID == gid)
				}, func() {
					ui.Row().Key(keyPrefix+"empty-"+g.ID).Style(
						style.Width(style.Fill), style.Height(style.Fill), style.Radius(6),
						style.Background(style.Palette.Text.Alpha(0.03)),
						style.BorderWidth(1), style.BorderColor(p.borderStrong), style.BorderStyle(style.Dashed),
						style.Align(style.Center), style.Justify(style.Center),
					).Children(func() {
						ui.Text(tr.LauncherGroupDropEmptyHint).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				})
			}

			// 1. 渲染半透明避让占位预览框 (Placeholder)
			ui.Show(func() bool {
				if !st.dragActiveSig.Get() {
					return false
				}
				_ = st.dragRev.Get()
				return st.drag.active && st.drag.hasPlaceholder && st.drag.placeholderGroupID == gid
			}, func() {
				ui.Box().Key(keyPrefix+"placeholder").Style(
					style.Position(style.Absolute),
					style.Left(func() float32 {
						_ = st.dragRev.Get()
						cw, rh := launcher.TileSpan(st.drag.tile.Size)
						px, _, _, _ := launcher.TilePixelRect(st.drag.placeholderCol, st.drag.placeholderRow, cw, rh, tileGridUnit, tileGridGap)
						return px
					}),
					style.Top(func() float32 {
						_ = st.dragRev.Get()
						cw, rh := launcher.TileSpan(st.drag.tile.Size)
						_, py, _, _ := launcher.TilePixelRect(st.drag.placeholderCol, st.drag.placeholderRow, cw, rh, tileGridUnit, tileGridGap)
						return py
					}),
					style.Width(func() float32 {
						_ = st.dragRev.Get()
						cw, rh := launcher.TileSpan(st.drag.tile.Size)
						_, _, pw, _ := launcher.TilePixelRect(0, 0, cw, rh, tileGridUnit, tileGridGap)
						return pw
					}),
					style.Height(func() float32 {
						_ = st.dragRev.Get()
						cw, rh := launcher.TileSpan(st.drag.tile.Size)
						_, _, _, ph := launcher.TilePixelRect(0, 0, cw, rh, tileGridUnit, tileGridGap)
						return ph
					}),
					style.Radius(tileRadius),
					style.Background(style.Palette.Accent.Alpha(0.18)),
					style.BorderWidth(1.5),
					style.BorderColor(style.Palette.Accent),
				).PassThrough(true)
			})

			// 2. 按滚动视口区间虚拟化渲染分组内磁贴（始终保留当前拖拽/展开文件夹磁贴）
			ui.For(func() []visibleTileSpec {
				band := bandMemo.Get()
				dragActive := st.dragActiveSig.Get()
				var dragID string
				if dragActive {
					dragID = st.drag.tileID
				}
				out := make([]visibleTileSpec, 0, min(len(allTileSpecs), 36))
				for _, sp := range allTileSpecs {
					absTop := groupGridTopY + sp.y
					absBot := absTop + sp.h
					if (dragActive && sp.id == dragID) ||
						(st.expandedFolderID != "" && sp.id == st.expandedFolderID) ||
						(absBot >= band.minY && absTop <= band.maxY) {
						out = append(out, sp)
					}
				}
				return out
			}, func(sp visibleTileSpec) string {
				return sp.id
			}, func(sp visibleTileSpec) {
				a.renderTileCard(st, isOverlay, g.ID, sp.tile, sp.sw, sp.x, sp.y, sp.w, sp.h, baseLayout, managedByID, cols, !inBatchMode, rotX, rotY, tiltScale)
			})
		})

		// 3. 若当前组内有展开的磁贴文件夹，在分组网格下方内联展开抽屉
		if expandedFolder != nil {
			a.renderExpandedFolderDrawer(st, isOverlay, *expandedFolder, gridW, cols, managedByID)
		}
	})
}

func (a *App) renderTileCard(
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
	rotX, rotY, tiltScale *ui.Animated,
) {
	c := ui.Current()
	p := palette()
	tr := a.tr()

	tid := tile.EffectiveID()
	size := launcher.NormalizeTileSize(tile.Size)
	label := a.tileDisplayName(tile, sw, tr)
	inBatchMode := !isOverlay && a.launcherBatchMode
	isExpandedFolder := tile.IsFolder() && st.expandedFolderID == tid

	bg, fg, mutedFg, restBorder, fixedDark := resolveTileColors(tile.BgColor)

	keyPrefix := "tile-"
	if isOverlay {
		keyPrefix = "ov-tile-"
	}

	// 拖拽实时避让平滑位移动画（仅在拖拽激活时读取 dragRev，空闲零订阅开销）
	var dodgeX, dodgeY *ui.Animated
	if allowDrag && groupID != "" {
		dodgeX = ui.AnimateTo(func() float32 {
			if !st.dragActiveSig.Get() {
				return 0
			}
			_ = st.dragRev.Get()
			if st.drag.active && st.drag.tileID != tid && st.drag.previewPos != nil {
				if pt, ok := st.drag.previewPos[tid]; ok {
					return pt.X - x
				}
			}
			return 0
		}, ui.Animation{Duration: 150 * time.Millisecond})
		dodgeY = ui.AnimateTo(func() float32 {
			if !st.dragActiveSig.Get() {
				return 0
			}
			_ = st.dragRev.Get()
			if st.drag.active && st.drag.tileID != tid && st.drag.previewPos != nil {
				if pt, ok := st.drag.previewPos[tid]; ok {
					return pt.Y - y
				}
			}
			return 0
		}, ui.Animation{Duration: 150 * time.Millisecond})
	}

	// 注意：保持布局边框恒定为 0（全部边框改由 DrawOver 叠加绘制），确保悬停/选中时内部图标与文字位置零抖动
	btn := ui.ButtonBase().Key(keyPrefix+tid).
		Style(
			style.Position(style.Absolute), style.Left(x), style.Top(y),
			style.Width(w), style.Height(h), style.Radius(tileRadius),
			style.Background(bg), style.Overflow(style.Clip), style.Cursor(style.CursorPointer),
			ui.LiveOpacity(func() float32 {
				if !st.dragActiveSig.Get() {
					return 1
				}
				_ = st.dragRev.Get()
				if st.drag.active && st.drag.tileID == tid {
					return 0
				}
				return 1
			}),
			ui.LivePose(func() style.Transform {
				var dx, dy float32
				if dodgeX != nil && st.dragActiveSig.Get() {
					dx = dodgeX.Get()
					dy = dodgeY.Get()
				}
				var rx, ry float32
				sc := float32(1)
				if st.tiltTileSel != nil && st.tiltTileSel.Is(tid) {
					rx = rotX.Get()
					ry = rotY.Get()
					sc = tiltScale.Get()
				}
				if dx == 0 && dy == 0 && rx == 0 && ry == 0 && sc == 1 {
					return style.Transform{}
				}
				trf := style.Transform{
					X: dx,
					Y: dy,
				}
				if rx != 0 || ry != 0 || sc != 1 {
					trf.Perspective = 520
					trf.RotateX = rx
					trf.RotateY = ry
					trf.Scale = sc
				}
				return trf
			}),
		).Label(label)

	// 注册到已挂载磁贴表，供面板级空间高光过滤与拖拽重绘精确触发，卸载时自动清理
	mountKey := keyPrefix + tid
	if st.mountedTiles != nil {
		ref := &mountedTileRef{el: btn}
		st.mountedTiles[mountKey] = ref
		ui.OnCleanup(func() {
			if st.mountedTiles[mountKey] == ref {
				delete(st.mountedTiles, mountKey)
			}
		})
	}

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

	hovered := false
	btn.OnHover(func(in bool) {
		hovered = in
		btn.Repaint()
	})

	// O(1) 选择器订阅：选中项变更时仅重绘旧项与新项 2 个磁贴，零节点重建
	if !tile.IsFolder() && st.selectedSel != nil {
		ui.Effect(func() {
			_ = st.selectedSel.Is(tid)
			btn.Repaint()
		})
	}
	if inBatchMode {
		ui.Effect(func() {
			_ = a.launcherBatchSelRev.Get()
			btn.Repaint()
		})
	}

	resetTilt := func() {
		if st.tiltTileSig.Peek() == tid {
			st.tiltTargetX.Set(0)
			st.tiltTargetY.Set(0)
			st.tiltTargetS.Set(1)
		}
	}
	applyTilt := func(lx, ly float32) {
		if w <= 0 || h <= 0 {
			return
		}
		nx := clampFloat((lx/w)*2-1, -1, 1)
		ny := clampFloat((ly/h)*2-1, -1, 1)
		maxDeg := float32(6.5)
		if size == launcher.TileSizeLarge || size == launcher.TileSizeWide {
			maxDeg = 4.0
		}
		st.tiltTileSig.Set(tid)
		st.tiltTargetX.Set(-ny * maxDeg)
		st.tiltTargetY.Set(nx * maxDeg)
		st.tiltTargetS.Set(0.965)
	}

	// 处理 3D 按压倾斜与自由拖拽事件（源节点不卸载，指针捕获全程保持）
	pressing := false
	dragStarted := false
	suppressClick := false
	var pressWin ui.Point

	btn.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			pressing = true
			dragStarted = false
			suppressClick = false
			pressWin = ev.Window
			if !st.drag.active {
				applyTilt(ev.X, ev.Y)
			}

		case ui.PointerMove:
			if !pressing {
				return
			}
			if allowDrag && groupID != "" {
				dx := ev.Window.X - pressWin.X
				dy := ev.Window.Y - pressWin.Y
				if !dragStarted && dx*dx+dy*dy >= 16 {
					dragStarted = true
					suppressClick = true
					resetTilt()
					b := btn.LayoutBounds()
					st.resetDrag()
					st.drag = tileDragState{
						active:        true,
						tileID:        tid,
						sourceGroupID: groupID,
						tile:          tile,
						startWinX:     b.X,
						startWinY:     b.Y,
						floatX:        b.X,
						floatY:        b.Y,
						tileW:         w,
						tileH:         h,
						targetGroupID: groupID,
						targetCol:     tile.X,
						targetRow:     tile.Y,
						hasTarget:     true,
					}
					st.dragActiveSig.Set(true)
				}
				if dragStarted && st.drag.active && st.drag.tileID == tid {
					st.drag.accumDX = dx
					st.drag.accumDY = dy
					a.updateTileDragPreview(c, st, baseLayout, cols)
					return
				}
			}
			if !st.drag.active {
				applyTilt(ev.X, ev.Y)
			}

		case ui.PointerRelease:
			wasDragging := dragStarted && st.drag.active && st.drag.tileID == tid
			pressing = false
			dragStarted = false
			resetTilt()
			if wasDragging {
				mergeReady := st.drag.mergeReady
				mergeTarget := st.drag.mergeCandidateID
				hasTarget := st.drag.hasTarget
				targetGID := st.drag.targetGroupID
				targetCol := st.drag.targetCol
				targetRow := st.drag.targetRow
				st.resetDrag()

				if mergeReady && mergeTarget != "" {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.MergeIntoFolder(cur, tid, mergeTarget, cols)
					})
				} else if hasTarget && targetGID != "" {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.MoveTileToCoords(cur, tid, targetGID, targetCol, targetRow, cols)
					})
				}
			}

		case ui.PointerCancel:
			wasDragging := dragStarted && st.drag.active && st.drag.tileID == tid
			pressing = false
			dragStarted = false
			suppressClick = false
			resetTilt()
			if wasDragging {
				st.resetDrag()
			}
		}
	})

	// 全部边框与 Fluent Reveal Highlight 均由 DrawOver 叠加绘制（零布局占位变化）
	btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		if st.drag.active && st.drag.tileID == tid {
			return
		}
		isBatchChecked := inBatchMode && a.launcherBatchSelected[tid]
		isSelected := !tile.IsFolder() && st.selectedID == tid
		isMergeCandidate := st.drag.active && st.drag.mergeCandidateID == tid
		switch {
		case isBatchChecked:
			painter.Fill(r, style.Palette.Accent.Alpha(0.14), tileRadius)
			painter.Border(r, style.Palette.Accent, 2, tileRadius)
		case isMergeCandidate && st.drag.mergeReady:
			painter.Fill(r, style.Palette.Accent.Alpha(0.24), tileRadius)
			painter.Border(r, style.Palette.Accent, 2, tileRadius)
		case isMergeCandidate:
			painter.Border(r, style.Palette.Accent.Alpha(0.85), 1.5, tileRadius)
		case isSelected || isExpandedFolder:
			painter.Border(r, style.Palette.Accent, 2, tileRadius)
		case hovered:
			painter.Border(r, restBorder.Alpha(0.25), 1, tileRadius)
		default:
			painter.Border(r, restBorder, 1, tileRadius)
		}

		if st.pointerOver && !st.drag.active {
			isDarkTile := tileIsDark(fixedDark, c.Theme().Dark)
			paintRevealHighlight(painter, r, st.winMX, st.winMY, hovered, isDarkTile, style.Palette.Accent)
		}
	})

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
		if tile.IsFolder() {
			a.renderFolderTileContent(tile, label, fg, managedByID)
		} else {
			a.renderTileContent(tile, sw, size, label, fg, mutedFg)
		}
		if inBatchMode {
			ui.Dynamic(func() {
				_ = a.launcherBatchSelRev.Get()
				isBatchChecked := a.launcherBatchSelected[tid]
				var markStyle style.Attr
				if isBatchChecked {
					markStyle = style.Background(style.Palette.Accent)
				} else {
					markStyle = style.Of(style.Background(p.card.Alpha(0.85)), style.BorderWidth(1.5), style.BorderColor(p.borderStrong))
				}
				badge := ui.Box().Key(keyPrefix+"batch-mark-"+tid).Style(
					style.Width(18), style.Height(18), style.Radius(9),
					style.Position(style.Absolute), style.Top(5), style.Right(5),
					style.Align(style.Center), style.Justify(style.Center),
					markStyle,
				).PassThrough(true)
				if isBatchChecked {
					badge.Children(func() {
						ui.Icon(iconCheck).Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff")))
					})
				}
			})
		}
	})

	btn.OnClick(func() {
		if suppressClick {
			suppressClick = false
			return
		}
		if inBatchMode {
			if a.launcherBatchSelected == nil {
				a.launcherBatchSelected = make(map[string]bool)
			}
			if a.launcherBatchSelected[tid] {
				delete(a.launcherBatchSelected, tid)
			} else {
				a.launcherBatchSelected[tid] = true
			}
			bumpSig(a.launcherBatchSelRev)
			return
		}
		if tile.IsFolder() {
			if st.expandedFolderID == tid {
				st.expandedFolderID = ""
			} else {
				st.expandedFolderID = tid
				st.editingFolderTitle = false
			}
			a.bumpLauncher()
			return
		}
		st.setSelectedID(tid)
		a.launchTile(tile, sw, isOverlay)
	})
}

func (a *App) renderFloatingDraggedTile(st *launcherViewState) {
	tr := a.tr()
	tile := st.drag.tile
	w, h := st.drag.tileW, st.drag.tileH

	managedByID := a.launcherManagedByID()
	var sw model.Software
	if !tile.IsFolder() {
		sw = managedByID[tile.SoftwareID]
	}

	label := a.tileDisplayName(tile, sw, tr)
	size := launcher.NormalizeTileSize(tile.Size)
	bg, fg, mutedFg, _, _ := resolveTileColors(tile.BgColor)

	card := ui.Box().Key("drag-ghost-"+tile.EffectiveID()).
		Style(
			style.Position(style.Absolute),
			style.Left(func() float32 {
				_ = st.dragRev.Get()
				return st.drag.floatX
			}),
			style.Top(func() float32 {
				_ = st.dragRev.Get()
				return st.drag.floatY
			}),
			style.Width(w), style.Height(h), style.Radius(tileRadius),
			style.Background(bg.Alpha(0.95)),
			style.BorderWidth(1.5), style.BorderColor(style.Palette.Accent.Alpha(0.75)),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)}),
			style.Overflow(style.Clip),
			style.Scale(1.04),
		).PassThrough(true)

	card.Children(func() {
		if tile.IsFolder() {
			a.renderFolderTileContent(tile, label, fg, managedByID)
		} else {
			a.renderTileContent(tile, sw, size, label, fg, mutedFg)
		}
		ui.Show(func() bool {
			_ = st.dragRev.Get()
			return st.drag.mergeReady
		}, func() {
			ui.Row().Style(
				style.Position(style.Absolute), style.Left(4), style.Right(4), style.Bottom(4),
				style.Padding(3, 6), style.Radius(4), style.Background(style.Palette.Accent),
				style.Align(style.Center), style.Justify(style.Center),
			).Children(func() {
				ui.Text(tr.LauncherFolderMergeHint).Style(
					style.FontSize(10), style.FontWeight(style.Bold),
					style.TextColor(style.Palette.AccentText), style.SingleLine(true),
				)
			})
		})
	})
}

func (a *App) renderTileContent(
	tile launcher.TileConfig,
	sw model.Software,
	size launcher.TileSize,
	label string,
	fg, mutedFg style.Color,
) {
	tr := a.tr()
	exePath := a.tileExecPath(tile, sw)
	isPreset := tile.IsPreset()
	showAdminBadge := sw.RunAsAdmin && !isPreset

	switch size {
	case launcher.TileSizeSmall:
		// 小 (1x1)：仅居中显示图标，不显示文字；启用默认管理员提权时在右上角展示 UAC 盾牌提示
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				a.renderTileSoftwareIcon(exePath, 26, fg)
			})
			if showAdminBadge {
				ui.Box().Style(style.Position(style.Absolute), style.Top(4), style.Right(4)).Tooltip(tr.TileRunAsAdminTip).Children(func() {
					ui.Icon(iconAdminShield).Style(style.FontSize(10), style.TextColor(style.Palette.Warning))
				})
			}
		})

	case launcher.TileSizeLarge:
		// 大 (4x4)：居中大图标 + 辅助信息 + 左下角应用名称
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			if isPreset || showAdminBadge {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Gap(4), style.Align(style.Center)).Children(func() {
					if showAdminBadge {
						ui.Box().Tooltip(tr.TileRunAsAdminTip).Children(func() {
							ui.Icon(iconAdminShield).Style(style.FontSize(13), style.TextColor(style.Palette.Warning))
						})
					}
					if isPreset {
						ui.Icon(iconTerminal).Style(style.FontSize(12), style.TextColor(mutedFg))
					}
				})
			}
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(14, 14, 34, 14), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
				a.renderTileSoftwareIcon(exePath, 64, fg)
				ui.Dynamic(func() {
					sub := filepath.Base(exePath)
					if isPreset {
						if pr, ok := a.findLaunchPreset(sw, tile.PresetID); ok && strings.TrimSpace(pr.Args) != "" {
							sub = pr.Args
						}
					} else if ver := formatVersionBadge(a.trackedVersionFor(sw)); ver != "" {
						sub = ver + " · " + sub
					}
					if sub != "" {
						ui.Text(sub).Style(style.FontSize(11), style.TextColor(mutedFg), style.SingleLine(true), style.TextAlign(style.Center), style.Width(style.Fill))
					}
				})
			})
			ui.Row().Style(style.Position(style.Absolute), style.Left(12), style.Right(12), style.Bottom(10), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				if !sw.InstallExists {
					ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Warning), style.NoShrink(true))
				}
			})
		})

	case launcher.TileSizeWide:
		// 宽 (4x2)：居中图标，左下角显示名称
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			if isPreset || showAdminBadge {
				ui.Row().Style(style.Position(style.Absolute), style.Top(7), style.Right(7), style.Gap(4), style.Align(style.Center)).Children(func() {
					if showAdminBadge {
						ui.Box().Tooltip(tr.TileRunAsAdminTip).Children(func() {
							ui.Icon(iconAdminShield).Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
						})
					}
					if isPreset {
						ui.Icon(iconTerminal).Style(style.FontSize(11), style.TextColor(mutedFg))
					}
				})
			}
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8, 12, 22, 12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				a.renderTileSoftwareIcon(exePath, 40, fg)
			})
			ui.Row().Style(style.Position(style.Absolute), style.Left(10), style.Right(10), style.Bottom(7), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Text(label).Style(style.FontSize(12), style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				if !sw.InstallExists {
					ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(style.Palette.Warning), style.NoShrink(true))
				}
			})
		})

	default:
		// 中 (2x2)：居中显示图标，左下角显示应用名称（完全对齐 Win10 20H2 磁贴视觉比例）
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			if isPreset || showAdminBadge {
				ui.Row().Style(style.Position(style.Absolute), style.Top(6), style.Right(6), style.Gap(4), style.Align(style.Center)).Children(func() {
					if showAdminBadge {
						ui.Box().Tooltip(tr.TileRunAsAdminTip).Children(func() {
							ui.Icon(iconAdminShield).Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
						})
					}
					if isPreset {
						ui.Icon(iconTerminal).Style(style.FontSize(11), style.TextColor(mutedFg))
					}
				})
			}
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8, 8, 22, 8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				a.renderTileSoftwareIcon(exePath, 38, fg)
			})
			ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Right(6), style.Bottom(6), style.Align(style.Center), style.Gap(4)).Children(func() {
				ui.Text(label).Style(style.FontSize(11), style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				if !sw.InstallExists {
					ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(style.Palette.Warning), style.NoShrink(true))
				}
			})
		})
	}
}

func (a *App) renderFolderTileContent(
	folder launcher.TileConfig,
	label string,
	fg style.Color,
	managedByID map[string]model.Software,
) {
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// 2x2 迷你预览图标矩阵
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10, 10, 24, 10), style.Align(style.Center), style.Justify(style.Center), style.Gap(4)).Children(func() {
			for row := 0; row < 2; row++ {
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					for col := 0; col < 2; col++ {
						idx := row*2 + col
						slot := ui.Box().Style(style.Width(24), style.Height(24), style.Radius(2), style.Background(fg.Alpha(0.10)), style.Align(style.Center), style.Justify(style.Center))
						if idx < len(folder.Children) {
							ch := folder.Children[idx]
							if chSw, ok := managedByID[ch.SoftwareID]; ok {
								slot.Children(func() {
									a.renderTileSoftwareIcon(a.tileExecPath(ch, chSw), 18, fg)
								})
							}
						}
					}
				})
			}
		})
		ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Bottom(6), style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Text(label).Style(style.FontSize(11), style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			ui.Text(strconv.Itoa(len(folder.Children))).Style(style.FontSize(10), style.TextColor(fg.Alpha(0.62)), style.SingleLine(true), style.NoShrink(true))
		})
	})
}

func (a *App) renderExpandedFolderDrawer(
	st *launcherViewState,
	isOverlay bool,
	folder launcher.TileConfig,
	gridW float32,
	cols int,
	managedByID map[string]model.Software,
) {
	c := ui.Current()
	p := palette()
	tr := a.tr()

	drawer := ui.Column().Key("folder-drawer-"+folder.ID).Style(
		style.Width(gridW), style.Padding(10), style.Gap(8), style.Radius(4),
		style.Background(launcherFolderDrawerBg),
		style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.40)),
		style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: 0, Color: p.shadowHover}),
	)

	drawer.Children(func() {
		folderTitle := strings.TrimSpace(folder.Name)
		if folderTitle == "" {
			folderTitle = tr.LauncherFolderDefaultName
		}
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			if st.editingFolderTitle {
				saved := false
				saveName := func() {
					if saved || !st.editingFolderTitle {
						return
					}
					saved = true
					name := strings.TrimSpace(st.folderTitleDraft.Peek())
					st.editingFolderTitle = false
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.SetTileCustomLabel(cur, folder.ID, name)
					})
				}
				in := ui.TextInput(st.folderTitleDraft).
					Placeholder(tr.LauncherFolderDefaultName)
				in.Key("folder-title-edit").AutoFocus().Style(style.Grow(1), style.MinWidth(0))
				in.OnSubmit(saveName)
				in.OnFocusLeave(saveName)
				in.OnKey(func(k ui.KeyEvent) bool {
					if k.Mods == 0 && k.Key == ui.KeyEscape {
						saved = true
						st.editingFolderTitle = false
						a.bumpLauncher()
						return true
					}
					return false
				})
			} else {
				tBtn := ui.ButtonBase().Key("folder-title-btn").Style(
					style.Height(24), style.Padding(0, 4), style.Radius(4),
					style.Justify(style.Start), style.Align(style.Center),
					style.Grow(1), style.MinWidth(0), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.Text.Alpha(0.06))),
				).Label(folderTitle)
				tBtn.Children(func() {
					ui.Text(folderTitle).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text), style.SingleLine(true))
				})
				tBtn.OnClick(func() {
					st.folderTitleDraft.Set(folderTitle)
					st.editingFolderTitle = true
					a.bumpLauncher()
				})
			}
			iconButton("folder-drawer-close", iconX, tr.LauncherFolderClose, false, false, nil).OnClick(func() {
				st.expandedFolderID = ""
				st.editingFolderTitle = false
				a.bumpLauncher()
			})
		})

		ui.Row().Style(style.Wrap(true), style.Gap(tileGridGap)).Children(func() {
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
				bg, fg, mutedFg, restBorder, fixedDark := resolveTileColors(chCopy.BgColor)

				btn := ui.ButtonBase().Key("fchild-"+folder.ID+"-"+chID).
					Style(
						style.Width(tileW), style.Height(tileW), style.Radius(tileRadius),
						style.Background(bg), style.Overflow(style.Clip), style.Cursor(style.CursorPointer),
					).Label(chLabel)
				hovered := false
				btn.OnHover(func(in bool) {
					hovered = in
					btn.Repaint()
				})
				ui.Effect(func() {
					_ = st.pointerRev.Get()
					btn.Repaint()
				})
				btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
					painter.Border(r, restBorder, 1, tileRadius)
					if st.pointerOver {
						isDarkTile := tileIsDark(fixedDark, c.Theme().Dark)
						paintRevealHighlight(painter, r, st.winMX, st.winMY, hovered, isDarkTile, style.Palette.Accent)
					}
				})
				btn.PopoverMenu(func(m *ui.Menu) {
					m.Item(tr.Open).Icon(menuIconPlay).OnClick(func() {
						st.expandedFolderID = ""
						a.bumpLauncher()
						a.launchTile(chCopy, swCopy, isOverlay)
					})
					m.Item(tr.LauncherFolderUnpack).Icon(menuIconFolder).OnClick(func() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.UnpackTileFromFolder(cur, folder.ID, chID, cols)
						})
					})
					m.Separator()
					m.Item(tr.LauncherTileUnpin).Icon(menuIconEyeOff).OnClick(func() {
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.HideTile(cur, chID, cols)
						})
					})
				})
				btn.Children(func() {
					a.renderTileContent(chCopy, swCopy, launcher.TileSizeMedium, chLabel, fg, mutedFg)
				})
				btn.OnClick(func() {
					st.expandedFolderID = ""
					a.bumpLauncher()
					a.launchTile(chCopy, swCopy, isOverlay)
				})
			}
		})
	})
}

func (a *App) renderTileSoftwareIcon(exePath string, px float32, fg style.Color) {
	if exePath == "" {
		ui.Icon(iconAppDefault).Style(style.FontSize(px*0.72), style.TextColor(fg))
		return
	}
	ui.Dynamic(func() {
		if meta := a.trackExeMeta(exePath); meta != nil && meta.icon != nil {
			ui.Image(meta.icon).Fit(ui.Contain).Style(style.Width(px), style.Height(px))
			return
		}
		ui.Icon(iconAppDefault).Style(style.FontSize(px*0.72), style.TextColor(fg))
	})
}

func tileIsDark(fixedDark int, themeDark bool) bool {
	if fixedDark < 0 {
		return themeDark
	}
	return fixedDark > 0
}

// resolveTileColors 返回温和淡雅的 Windows 10 20H2 磁贴背景与文字对比色（零绑定自适应深浅主题）。
// fixedDark: -1 表示跟随当前窗口深浅模式，0 表示固定浅色磁贴，1 表示固定深色磁贴。
func resolveTileColors(colorSpec string) (bg, fg, mutedFg, restBorder style.Color, fixedDark int) {
	norm := launcher.NormalizeTileColor(colorSpec)
	switch norm {
	case "":
		return tileDefaultBg, tileDefaultFg, tileDefaultMutedFg, tileDefaultBorder, -1

	case launcher.ColorAccent:
		return tileAccentBg, tileAccentFg, tileAccentMutedFg, tileAccentBorder, -1

	default:
		base := style.Hex(norm)
		bg = base.Alpha(0.92)
		fg = contrastIconColor(base)
		mutedFg = fg.Alpha(0.75)
		lum := 0.299*float64(base.R) + 0.587*float64(base.G) + 0.114*float64(base.B)
		if lum <= 165 {
			restBorder = style.RGBA(255, 255, 255, 0.14)
			return bg, fg, mutedFg, restBorder, 1
		}
		restBorder = style.RGBA(15, 23, 42, 0.08)
		return bg, fg, mutedFg, restBorder, 0
	}
}

// paintRevealHighlight 绘制 Fluent Design 光标跟随边框高光与悬停磁贴内柔和提亮。
func paintRevealHighlight(painter *ui.Painter, r ui.Rect, winMX, winMY float32, isHovered, isDarkTile bool, accent style.Color) {
	const revealRadius = float32(115)
	if winMX < r.X-revealRadius || winMX > r.X+r.W+revealRadius ||
		winMY < r.Y-revealRadius || winMY > r.Y+r.H+revealRadius {
		return
	}

	if isHovered {
		spotCol := style.RGBA(255, 255, 255, 0.50)
		if isDarkTile {
			spotCol = style.RGBA(255, 255, 255, 0.13)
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
	edgeGlow := style.RGBA(15, 23, 42, 0.22)
	if isDarkTile {
		edgeGlow = style.RGBA(255, 255, 255, 0.52)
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
		m.Item(tr.Open).Icon(menuIconPlay).OnClick(func() {
			a.launchTile(tile, sw, isOverlay)
		})
		if !tile.IsPreset() {
			m.Item(tr.TileRunAsAdmin).Icon(menuIconAdminShield).OnClick(func() {
				if isOverlay && a.settingsSvc.GetLauncherHideOnLaunch() {
					a.HideFloatingLauncher()
				}
				a.launchSoftwareAsAdmin(sw)
			})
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
			sub.Item(tr.LauncherTileSizeSmall).Radio(curSize == launcher.TileSizeSmall).OnClick(func() {
				a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
					return launcher.SetTileSize(cur, tid, launcher.TileSizeSmall, cols)
				})
			})
		}
		sub.Item(tr.LauncherTileSizeMedium).Radio(curSize == launcher.TileSizeMedium).OnClick(func() {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetTileSize(cur, tid, launcher.TileSizeMedium, cols)
			})
		})
		sub.Item(tr.LauncherTileSizeWide).Radio(curSize == launcher.TileSizeWide).OnClick(func() {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetTileSize(cur, tid, launcher.TileSizeWide, cols)
			})
		})
		sub.Item(tr.LauncherTileSizeLarge).Radio(curSize == launcher.TileSizeLarge).OnClick(func() {
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				return launcher.SetTileSize(cur, tid, launcher.TileSizeLarge, cols)
			})
		})
	}).Icon(menuIconTiles)

	m.Item(tr.LauncherTileCustomize).Icon(menuIconPalette).OnClick(func() {
		a.openCustomizeTileModal(tile, isOverlay)
	})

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
				item.OnClick(func() {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						if pinned {
							return launcher.UnpinPresetTile(cur, sw.ID, prCopy.ID, cols)
						}
						return launcher.PinPresetTile(cur, sw.ID, prCopy.ID, launcher.DefaultGroupID, cols)
					})
				})
			}
		}).Icon(menuIconPin)
	}

	// 移动到分组
	curGroupID := launcher.FindTileGroupID(layout, tid)
	m.Submenu(tr.LauncherTileMoveToGroup, func(sub *ui.Menu) {
		for _, g := range layout.Groups {
			gid := g.ID
			gName := a.groupDisplayName(g, tr)
			sub.Item(gName).Radio(gid == curGroupID).OnClick(func() {
				if gid != curGroupID {
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						return launcher.MoveTileToGroup(cur, tid, gid, cols)
					})
				}
			})
		}
	}).Icon(menuIconFolder)

	m.Separator()
	m.Item(tr.LauncherTileUnpin).Icon(menuIconEyeOff).OnClick(func() {
		a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
			return launcher.HideTile(cur, tid, cols)
		})
	})

	if !isOverlay && !tile.IsFolder() {
		m.Item(tr.TileOpenFolder).Icon(menuIconFolder).Disabled(sw.InstallPath == "").OnClick(func() {
			a.openSoftwareInstallDir(sw)
		})
		m.Item(tr.TileSoftwareSettings).Icon(menuIconSliders).OnClick(func() {
			a.openSoftwareSettingsModal(sw)
		})
	}
}

// --- 弹窗入口与渲染 ---

func (a *App) openCreateGroupModal(forOverlay bool) {
	a.launcherGroupEditID = ""
	a.launcherGroupNameInput.Set("")
	a.launcherGroupNameErr = ""
	a.launcherGroupModalOverlay = forOverlay
	a.launcherGroupModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) openCustomizeTileModal(tile launcher.TileConfig, forOverlay bool) {
	tColor := launcher.NormalizeTileColor(tile.BgColor)
	draftColor := style.Hex(launcher.PresetTileColors[0])
	if strings.HasPrefix(tColor, "#") {
		draftColor = style.Hex(tColor)
	}
	a.launcherTileEditSwID = tile.EffectiveID()
	a.launcherTileDraftSize = launcher.NormalizeTileSize(tile.Size)
	a.launcherTileDraftColor = tColor
	a.launcherTileDraftLabel.Set(tile.Name)
	a.launcherTileColorDraft.Set(draftColor)
	a.launcherTileColorPopoverOpen.Set(false)
	a.launcherTileModalOverlay = forOverlay
	a.launcherTileModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) openHiddenTilesModal(forOverlay bool) {
	a.launcherHiddenModalOverlay = forOverlay
	a.launcherHiddenModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) launcherModalsView(forOverlay bool) {
	a.launcherGroupModalView(forOverlay)
	a.launcherTileModalView(forOverlay)
	a.launcherHiddenModalView(forOverlay)
}

// bindWindowScopedDialog 将共享弹窗开关信号绑定到指定窗口（主窗口或悬浮启动器），避免双窗口同时弹出。
func (a *App) bindWindowScopedDialog(shared *ui.Signal[bool], isTargetWindow func() bool, onClose func()) *ui.Signal[bool] {
	local := ui.NewSignal(shared.Peek() && isTargetWindow())
	ui.Watch(func() bool {
		_ = a.modalRev.Get()
		return shared.Get() && isTargetWindow()
	}, func(want, _ bool) {
		if local.Peek() != want {
			local.Set(want)
		}
	})
	ui.Watch(local.Get, func(isOpen, wasOpen bool) {
		if wasOpen && !isOpen && isTargetWindow() {
			if shared.Peek() {
				shared.Set(false)
			}
			if onClose != nil {
				onClose()
			}
		}
	})
	return local
}

func (a *App) launcherGroupModalView(forOverlay bool) {
	open := a.bindWindowScopedDialog(
		a.launcherGroupModalOpen,
		func() bool { return a.launcherGroupModalOverlay == forOverlay },
		nil,
	)

	ui.Dialog(open, func(panel ui.Element) {
		panel.Key("modal-launcher-group")
		tr := a.tr()

		submit := func() {
			name := strings.TrimSpace(a.launcherGroupNameInput.Peek())
			if name == "" {
				a.launcherGroupNameErr = tr.LauncherGroupNameEmptyErr
				a.bumpModal()
				return
			}
			editID := a.launcherGroupEditID
			a.launcherGroupModalOpen.Set(false)
			a.bumpModal()
			a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
				if editID == "" {
					next, _ := launcher.CreateGroup(cur, name)
					return next
				}
				return launcher.RenameGroup(cur, editID, name)
			})
		}

		ui.Column().Style(style.Width(400), style.Gap(12)).Children(func() {
			ui.Text(func() string {
				_ = a.modalRev.Get()
				if a.launcherGroupEditID != "" {
					return tr.LauncherGroupRenameTitle
				}
				return tr.LauncherGroupCreateTitle
			}).Style(style.FontSize(16), style.FontWeight(style.Bold))

			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Text(tr.LauncherGroupNameLabel).Style(style.FontSize(12), style.FontWeight(style.Bold))
				in := ui.TextInput(a.launcherGroupNameInput).
					Placeholder(tr.LauncherGroupNamePlaceholder)
				in.Key("launcher-group-name-input").AutoFocus().Style(style.Width(style.Fill))
				in.OnChange(func() {
					if a.launcherGroupNameErr != "" {
						a.launcherGroupNameErr = ""
						a.bumpModal()
					}
				})
				in.OnSubmit(submit)
				ui.Show(func() bool {
					_ = a.modalRev.Get()
					return a.launcherGroupNameErr != ""
				}, func() {
					ui.Text(func() string {
						_ = a.modalRev.Get()
						return a.launcherGroupNameErr
					}).Style(style.FontSize(11), style.TextColor(style.Palette.Danger))
				})
			})

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("launcher-group-cancel").OnClick(func() {
					a.launcherGroupModalOpen.Set(false)
					a.bumpModal()
				})
				ui.PrimaryButton(tr.Save).Key("launcher-group-save").OnClick(submit)
			})
		})
	})
}

func (a *App) launcherTileModalView(forOverlay bool) {
	open := a.bindWindowScopedDialog(
		a.launcherTileModalOpen,
		func() bool { return a.launcherTileModalOverlay == forOverlay },
		func() { a.launcherTileColorPopoverOpen.Set(false) },
	)

	ui.Dialog(open, func(panel ui.Element) {
		panel.Key("modal-launcher-tile")
		p := palette()
		tr := a.tr()

		curLayout := a.reconciledLauncherLayout()
		targetTile, _ := launcher.FindTileByID(curLayout, a.launcherTileEditSwID)
		if targetTile == nil {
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
				return
			}
		}

		tileSnapshot := *targetTile
		cols := launcher.NormalizeGridCols(a.setLauncherGridCols)

		ui.Column().Style(style.Width(500), style.Gap(14)).Children(func() {
			ui.Text(tr.LauncherTileCustomTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))

			// 实时预览区
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Text(tr.LauncherTilePreview).Style(style.FontSize(12), style.FontWeight(style.Bold))
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					draftLabel := a.launcherTileDraftLabel.Get()

					previewTile := tileSnapshot
					previewTile.Size = a.launcherTileDraftSize
					previewTile.BgColor = a.launcherTileDraftColor
					previewTile.Name = draftLabel
					previewLabel := a.tileDisplayName(previewTile, targetSw, tr)
					bg, fg, mutedFg, restBorder, _ := resolveTileColors(a.launcherTileDraftColor)

					ui.Row().Style(
						style.Padding(12), style.Radius(8), style.Background(launcherBoardSurfaceBg),
						style.BorderWidth(1), style.BorderColor(p.cardBorder),
						style.Align(style.Center), style.Justify(style.Center),
					).Children(func() {
						cw, rh := launcher.TileSpan(a.launcherTileDraftSize)
						_, _, pw, ph := launcher.TilePixelRect(0, 0, cw, rh, tileGridUnit, tileGridGap)
						if a.launcherTileDraftSize == launcher.TileSizeLarge {
							pw, ph = 156, 156
						}
						box := ui.Box().Style(
							style.Width(pw), style.Height(ph), style.Radius(tileRadius),
							style.Background(bg), style.BorderWidth(1), style.BorderColor(restBorder),
							style.Overflow(style.Clip),
						)
						box.Children(func() {
							if tileSnapshot.IsFolder() {
								a.renderFolderTileContent(previewTile, previewLabel, fg, managedByID)
							} else {
								a.renderTileContent(previewTile, targetSw, a.launcherTileDraftSize, previewLabel, fg, mutedFg)
							}
						})
					})
				})
			})

			// 自定义名称（保持输入框常驻，输入时实时刷新预览不丢失焦点）
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Text(tr.LauncherTileLabelField).Style(style.FontSize(12), style.FontWeight(style.Bold))
				ui.TextInput(a.launcherTileDraftLabel).
					Placeholder(tr.LauncherTileLabelPlaceholder).Key("tile-custom-label").
					Style(style.Width(style.Fill))
			})

			// 磁贴尺寸选择 (小 / 中 / 宽 / 大)
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Text(tr.LauncherTileSize).Style(style.FontSize(12), style.FontWeight(style.Bold))
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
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
							if tileSnapshot.IsFolder() && sz.val == launcher.TileSizeSmall {
								continue
							}
							szVal := sz.val
							active := a.launcherTileDraftSize == szVal
							filterChip("tile-size-"+string(szVal), sz.label, -1, active).OnClick(func() {
								a.launcherTileDraftSize = szVal
								a.bumpModal()
							})
						}
					})
				})
			})

			// 磁贴背景色选择（自定义色按钮与 Popover 保持常驻，避免拖动调色盘时关闭 Popover）
			ui.Column().Style(style.Gap(8)).Children(func() {
				ui.Text(tr.LauncherTileColorField).Style(style.FontSize(12), style.FontWeight(style.Bold))
				ui.Row().Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Dynamic(func() {
						_ = a.modalRev.Get()
						filterChip("tile-color-default", tr.LauncherTileColorDefault, -1, a.launcherTileDraftColor == "").OnClick(func() {
							a.launcherTileDraftColor = ""
							a.bumpModal()
						})
						filterChip("tile-color-accent", tr.LauncherTileColorAccent, -1, a.launcherTileDraftColor == launcher.ColorAccent).OnClick(func() {
							a.launcherTileDraftColor = launcher.ColorAccent
							a.bumpModal()
						})
						for _, hexStr := range launcher.PresetTileColors {
							hexVal := hexStr
							col := style.Hex(hexVal)
							selected := strings.EqualFold(a.launcherTileDraftColor, hexVal)
							var borderAttr style.Attr
							if selected {
								borderAttr = style.Of(style.BorderWidth(2), style.BorderColor(style.Palette.Text))
							} else {
								borderAttr = style.Of(style.BorderWidth(1), style.BorderColor(style.RGBA(0, 0, 0, 0.14)))
							}
							swBtn := ui.ButtonBase().Key("tile-swatch-"+hexVal).Style(
								style.Width(26), style.Height(26), style.Radius(13),
								style.Background(col), borderAttr,
								style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
							).Label(strings.ToUpper(hexVal))
							if selected {
								swBtn.Children(func() {
									ui.Icon(iconCheck).Style(style.FontSize(13), style.TextColor(contrastIconColor(col)))
								})
							}
							swBtn.OnClick(func() {
								a.launcherTileDraftColor = hexVal
								a.launcherTileColorDraft.Set(col)
								a.bumpModal()
							})
						}
					})

					isCustomActive := func() bool {
						_ = a.modalRev.Get()
						isCustom := strings.HasPrefix(a.launcherTileDraftColor, "#") &&
							!slices.Contains(launcher.PresetTileColors, strings.ToLower(a.launcherTileDraftColor))
						return isCustom || a.launcherTileColorPopoverOpen.Get()
					}
					customBtnLabel := func() string {
						_ = a.modalRev.Get()
						if strings.HasPrefix(a.launcherTileDraftColor, "#") &&
							!slices.Contains(launcher.PresetTileColors, strings.ToLower(a.launcherTileDraftColor)) {
							return strings.ToUpper(a.launcherTileDraftColor)
						}
						return tr.LauncherTileColorCustom
					}

					cBtn := ui.ButtonBase().Key("tile-color-custom").Group().
						Style(
							style.Height(28), style.Padding(0, 10), style.Radius(999),
							style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.Cursor(style.CursorPointer),
							style.BorderWidth(1),
							style.Dynamic(func() style.Attr {
								if isCustomActive() {
									return style.Of(style.Background(p.accentTint), style.BorderColor(style.Palette.Accent.Alpha(0.42)))
								}
								return style.Of(style.Background(p.card), style.BorderColor(p.cardBorder), style.Hover(style.Background(style.Palette.SurfaceHover)))
							}),
						).Label(tr.LauncherTileColorCustom)
					cBtn.Children(func() {
						ui.Text(customBtnLabel).Style(
							style.FontSize(12), style.SingleLine(true),
							style.Dynamic(func() style.Attr {
								if isCustomActive() {
									return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
								}
								return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
							}),
						)
					})
					cBtn.OnClick(func() {
						a.launcherTileColorPopoverOpen.Set(!a.launcherTileColorPopoverOpen.Peek())
					})

					ui.Popover(cBtn, a.launcherTileColorPopoverOpen, func(popPanel ui.Element) {
						popPanel.Key("tile-color-popover")
						ui.Column().Style(style.Padding(12), style.Gap(8), style.Width(248)).Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
								ui.Text(tr.LauncherTileColorCustom).Style(style.FontSize(12), style.FontWeight(style.Bold))
								ui.Text(func() string {
									return strings.ToUpper(formatHexColor(a.launcherTileColorDraft.Get()))
								}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							})
							ui.ColorPicker(a.launcherTileColorDraft).Key("tile-color-picker").OnChange(func() {
								if hex := settings.NormalizeThemeColor(formatHexColor(a.launcherTileColorDraft.Peek())); hex != "" {
									a.launcherTileDraftColor = hex
									a.bumpModal()
								}
							})
						})
					})
				})
			})

			// 底部动作栏
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(tr.Cancel).Key("tile-custom-cancel").OnClick(func() {
					a.launcherTileModalOpen.Set(false)
					a.launcherTileColorPopoverOpen.Set(false)
					a.bumpModal()
				})
				ui.PrimaryButton(tr.Save).Key("tile-custom-save").OnClick(func() {
					editID := a.launcherTileEditSwID
					sz := a.launcherTileDraftSize
					col := a.launcherTileDraftColor
					lbl := a.launcherTileDraftLabel.Peek()
					a.launcherTileModalOpen.Set(false)
					a.launcherTileColorPopoverOpen.Set(false)
					a.bumpModal()
					a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
						cur = launcher.SetTileSize(cur, editID, sz, cols)
						cur = launcher.SetTileColor(cur, editID, col)
						cur = launcher.SetTileCustomLabel(cur, editID, lbl)
						return cur
					})
				})
			})
		})
	})
}

func (a *App) launcherHiddenModalView(forOverlay bool) {
	open := a.bindWindowScopedDialog(
		a.launcherHiddenModalOpen,
		func() bool { return a.launcherHiddenModalOverlay == forOverlay },
		nil,
	)

	ui.Dialog(open, func(panel ui.Element) {
		panel.Key("modal-launcher-hidden")
		p := palette()
		tr := a.tr()

		ui.Column().Style(style.Width(460), style.Gap(12)).Children(func() {
			ui.Text(tr.LauncherHiddenModalTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))

			ui.Dynamic(func() {
				_ = a.homeRev.Get()
				_ = a.launcherRev.Get()
				layout := a.reconciledLauncherLayout()
				cols := launcher.NormalizeGridCols(a.setLauncherGridCols)
				managedByID := make(map[string]model.Software, len(a.managed))
				for _, sw := range a.managed {
					managedByID[sw.ID] = sw
				}

				if len(layout.HiddenIDs) == 0 {
					ui.Row().Style(style.Padding(16), style.Radius(10), style.Background(p.subtleBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text(tr.LauncherHiddenModalEmpty).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					})
				} else {
					ui.ScrollView().Key("launcher-hidden-scroll").Style(style.MaxHeight(300)).Children(func() {
						ui.Column().Style(style.Gap(8)).Children(func() {
							for _, id := range layout.HiddenIDs {
								sw, ok := managedByID[id]
								if !ok {
									continue
								}
								swID := id
								ui.Row().Key("hidden-item-"+swID).Style(
									style.Padding(10, 12), style.Radius(10), style.Background(p.card),
									style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(10), style.Align(style.Center),
								).Children(func() {
									ui.Box().Style(style.Width(32), style.Height(32), style.Radius(8), style.Background(p.subtleBg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
										a.renderTileSoftwareIcon(sw.ExecutablePath, 22, style.Palette.Text)
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
										ui.Text(a.displayNameFor(sw)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true))
										if sw.ExecutablePath != "" {
											ui.Text(filepath.Base(sw.ExecutablePath)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
										}
									})
									ui.Button(tr.LauncherHiddenRestore).Key("unhide-" + swID).OnClick(func() {
										a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
											return launcher.UnhideTile(cur, swID, launcher.DefaultGroupID, cols)
										})
									})
								})
							}
						})
					})
				}

				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					if len(layout.HiddenIDs) > 0 {
						ui.Button(tr.LauncherHiddenRestoreAll).Key("launcher-unhide-all").OnClick(func() {
							a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
								return launcher.UnhideAll(cur, cols)
							})
						})
					}
					ui.PrimaryButton(tr.Close).Key("launcher-hidden-close").OnClick(func() {
						a.launcherHiddenModalOpen.Set(false)
						a.bumpModal()
					})
				})
			})
		})
	})
}
