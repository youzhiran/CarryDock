package app

import (
	"time"

	"carrydock/internal/i18n"
	"carrydock/internal/logger"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) setupSystemIntegration() {
	if a.win == nil {
		return
	}

	// 初始化系统托盘图标与菜单
	if a.tray == nil && len(a.appIconPNG) > 0 {
		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "carrydock",
			Icon:    a.appIconPNG,
			ToolTip: a.tr().AppName,
		})
		if err != nil {
			logger.Warn("创建系统托盘图标失败: %v", err)
		} else {
			a.tray = tray
			a.rebuildTrayMenu()
			tray.OnClick(func() {
				a.ToggleFloatingLauncher(true)
			})
		}
	}

	// 拦截主窗口关闭事件：开启「最小化到托盘」时隐藏主窗口而不是退出应用
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting && a.tray != nil && a.setCloseToTray {
			e.PreventDefault()
			a.win.Hide()
			return
		}
		a.cleanupBeforeQuit()
	})

	// 注册 OnWindowAllClosed 防止窗口隐藏时退出应用
	mygo.App.OnWindowAllClosed(func() {
		if a.quitting || a.tray == nil || !a.setCloseToTray {
			mygo.App.Quit()
		}
	})

	a.syncGlobalHotkey()
}

func (a *App) rebuildTrayMenu() {
	if a.tray == nil {
		return
	}
	tr := a.tr()
	hotkeyLabel := a.setLauncherHotkey
	if hotkeyLabel == "" {
		hotkeyLabel = "-"
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: i18n.Fmt(tr.TrayOpenLauncherFmt, hotkeyLabel),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.ShowFloatingLauncher()
			},
		},
		{
			Label: tr.TrayShowMainWindow,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.ShowMainWindow()
			},
		},
		mygo.Separator(),
		{
			Label: tr.TrayQuit,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.QuitApp()
			},
		},
	})
	a.tray.SetToolTip(tr.AppName)
	a.tray.SetMenu(menu)
}

func (a *App) syncGlobalHotkey() {
	if a.win == nil {
		return
	}
	if a.registeredHotkey != "" {
		mygo.GlobalShortcut.Unregister(a.registeredHotkey)
		a.registeredHotkey = ""
	}
	a.launcherHotkeyErr = ""

	if !a.setLauncherEnabled || a.setLauncherHotkey == "" {
		a.rebuildTrayMenu()
		return
	}

	hotkey := a.setLauncherHotkey
	err := mygo.GlobalShortcut.Register(hotkey, func() {
		a.ToggleFloatingLauncher(false)
	})
	if err != nil {
		logger.Warn("注册启动器全局快捷键 %s 失败: %v", hotkey, err)
		a.launcherHotkeyErr = err.Error()
	} else {
		logger.Info("已注册启动器全局快捷键: %s", hotkey)
		a.registeredHotkey = hotkey
	}
	a.rebuildTrayMenu()
}

func (a *App) ensureLauncherWindow() {
	if a.launcherWin != nil || a.win == nil {
		return
	}
	tr := a.tr()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:        tr.LauncherWindowTitle,
		Width:        720,
		Height:       580,
		MinWidth:     380,
		MinHeight:    380,
		Hidden:       true,
		Frameless:    true,
		Panel:        true,
		AlwaysOnTop:  true,
		SkipTaskbar:  true,
		Vibrancy:     mygo.VibrancyMenu,
		CornerRadius: 8,
		StateKey:     "launcher",
		Content:      ui.View(a.LauncherOverlayView),
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.HideFloatingLauncher()
		}
	})
	win.OnBlur(func() {
		if a.launcherVisible && a.setLauncherHideOnBlur && !a.launcherOverlayPinned && !a.hasOverlayModalOpen() {
			a.launcherLastBlurAt = time.Now()
			a.HideFloatingLauncher()
		}
	})
	a.launcherWin = win
}

func (a *App) hasOverlayModalOpen() bool {
	return (a.launcherGroupModalOpen && a.launcherGroupModalOverlay) ||
		(a.launcherTileModalOpen && a.launcherTileModalOverlay) ||
		(a.launcherHiddenModalOpen && a.launcherHiddenModalOverlay)
}

// ShowFloatingLauncher 显示并聚焦独立悬浮磁贴启动器面板。
func (a *App) ShowFloatingLauncher() {
	a.launcherVisible = true
	a.launcherOverlay.searchQuery = ""
	a.launcherOverlay.focusSearch = true
	a.launcherOverlay.selectedID = ""
	a.launcherOverlay.hasPendingNavDir = false
	a.launcherOverlay.drag = tileDragState{}
	a.launcherOverlay.expandedFolderID = ""
	if a.win == nil {
		return
	}
	a.ensureLauncherWindow()
	if a.launcherWin != nil {
		a.launcherWin.Show()
		a.launcherWin.Focus()
		a.launcherWin.Invalidate()
	}
}

// HideFloatingLauncher 隐藏悬浮磁贴启动器面板并清理其附属弹窗状态。
func (a *App) HideFloatingLauncher() {
	a.launcherVisible = false
	a.launcherOverlay.hasPendingNavDir = false
	a.launcherOverlay.drag = tileDragState{}
	a.launcherOverlay.expandedFolderID = ""
	a.launcherOverlay.editingGroupID = ""
	if a.launcherGroupModalOverlay {
		a.launcherGroupModalOpen = false
	}
	if a.launcherTileModalOverlay {
		a.launcherTileModalOpen = false
		a.launcherTileColorPopoverOpen = false
	}
	if a.launcherHiddenModalOverlay {
		a.launcherHiddenModalOpen = false
	}
	if a.launcherWin != nil {
		a.launcherWin.Hide()
	}
}

// ToggleFloatingLauncher 在显示与隐藏悬浮磁贴启动器之间切换；fromTray 时防抖避免托盘点击先触发 OnBlur 后又重开。
func (a *App) ToggleFloatingLauncher(fromTray bool) {
	if a.launcherVisible {
		a.HideFloatingLauncher()
		return
	}
	if fromTray && time.Since(a.launcherLastBlurAt) < 250*time.Millisecond {
		return
	}
	a.ShowFloatingLauncher()
}

// ShowMainWindow 显示并聚焦 CarryDock 主窗口；若窗口已最小化则先恢复。
func (a *App) ShowMainWindow() {
	if a.win == nil {
		a.pendingShowMain = true
		return
	}
	a.pendingShowMain = false
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
	a.win.Invalidate()
}

// HandleSecondInstance 响应重复启动信号：必要时收起未固定的悬浮启动器并唤醒聚焦主窗口。
func (a *App) HandleSecondInstance() {
	if a.launcherVisible && !a.launcherOverlayPinned {
		a.HideFloatingLauncher()
	}
	a.ShowMainWindow()
}

func (a *App) cleanupBeforeQuit() {
	if a.registeredHotkey != "" {
		mygo.GlobalShortcut.Unregister(a.registeredHotkey)
		a.registeredHotkey = ""
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.launcherWin != nil {
		w := a.launcherWin
		a.launcherWin = nil
		w.Close()
	}
}

// QuitApp 清理系统资源并完整退出 CarryDock 应用。
func (a *App) QuitApp() {
	a.quitting = true
	a.cleanupBeforeQuit()
	mygo.App.Quit()
}

// LauncherOverlayView 是独立悬浮磁贴启动器窗口的 MyGo 原生 UI 视图函数。
func (a *App) LauncherOverlayView(c *ui.Context) {
	a.applyTheme(c)
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else if t.Dark {
		c.Root().Background(ui.Hex("#1b1d24"))
	} else {
		c.Root().Background(ui.Hex("#e8eaee"))
	}

	winW, _ := c.Size()
	if winW <= 0 {
		winW = 720
	}
	availW := winW - 36

	// 铺满整个悬浮窗口边缘，避免内层圆角裁剪导致四角出现未填充三角空隙
	container := ui.Column(c).Fill()
	switch {
	case c.Vibrancy() && t.Dark:
		container.Background(ui.RGBA(24, 26, 32, 0.84))
	case c.Vibrancy():
		container.Background(ui.RGBA(236, 238, 242, 0.88))
	case t.Dark:
		container.Background(ui.Hex("#1b1d24"))
	default:
		container.Background(ui.Hex("#e8eaee"))
	}
	if !c.Vibrancy() {
		borderCol := p.borderStrong
		container.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			painter.Stroke(r, borderCol, 0, 1)
		})
	}

	container.Children(func() {
		var searchSubmitted bool

		// 顶部可拖拽搜索栏 + 快捷控制按钮
		header := ui.Row(c.Key("launcher-overlay-header")).Padding(12, 16, 10, 16).
			Gap(10).AlignItems(ui.Center).DragWindow().
			BorderWidth(0, 0, 1, 0).BorderColor(p.cardBorder)
		header.Children(func() {
			if a.appIcon != nil {
				ui.Image(c, a.appIcon).Size(22, 22).Radius(5).Shrink(0).Fit(ui.Contain)
			} else {
				ui.Icon(c, iconTiles).FontSize(18).TextColor(t.Accent).Shrink(0)
			}

			searchSubmitted = a.launcherSearchField(c, "launcher-overlay-search", &a.launcherOverlay, tr.LauncherSearchPlaceholder, 0)

			pinTip := tr.LauncherPinOverlay
			var pinAccent *ui.Color
			if a.launcherOverlayPinned {
				pinTip = tr.LauncherUnpinOverlay
				acc := t.Accent
				pinAccent = &acc
			}
			if iconButton(c, "overlay-pin", iconPin, pinTip, false, false, pinAccent).Clicked() {
				a.launcherOverlayPinned = !a.launcherOverlayPinned
			}
			if iconButton(c, "overlay-main", iconExternalLink, tr.LauncherOpenMainWindow, false, false, nil).Clicked() {
				a.HideFloatingLauncher()
				a.ShowMainWindow()
			}
			if iconButton(c, "overlay-close", iconX, tr.Close, false, false, nil).Clicked() {
				a.HideFloatingLauncher()
			}
		})

		// 磁贴主体区
		ui.Column(c).Grow(1).MinHeight(0).Padding(12, 16, 6, 16).Children(func() {
			a.renderLauncherBoard(c, &a.launcherOverlay, true, availW, searchSubmitted)
		})

		// 底部快捷键提示栏
		ui.Row(c).Padding(10, 16).AlignItems(ui.Center).Gap(8).
			BorderWidth(1, 0, 0, 0).BorderColor(p.cardBorder).Children(func() {
			ui.Text(c, tr.LauncherOverlayHint).FontSize(11).TextColor(t.TextMuted).SingleLine().Grow(1).MinWidth(0)
			if a.setLauncherEnabled && a.setLauncherHotkey != "" {
				pillBadge(c, a.setLauncherHotkey, p.subtleBg, t.TextMuted)
			}
		})
	})

	a.launcherModalsView(c, true)
}
