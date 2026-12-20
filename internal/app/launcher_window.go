package app

import (
	"os"
	"time"

	"carrydock/internal/i18n"
	"carrydock/internal/logger"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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

	// 同步应用退出状态，避免外部退出或系统关机时被 OnClose 拦截取消
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
	})
	mygo.App.OnQuitCanceled(func() {
		a.quitting = false
	})
	mygo.App.OnQuit(func() {
		a.cleanupBeforeQuit()
	})

	// 拦截主窗口关闭事件：选择「最小化到系统托盘」时隐藏主窗口，否则标记退出并完整结束程序
	a.win.OnClose(func(e *mygo.CloseEvent) {
		a.flushMainWindowStateNow()
		a.handleMainWindowClose(e.PreventDefault, a.win.Hide, mygo.App.Quit)
	})

	// 注册 OnWindowAllClosed 防止最小化到托盘时提前退出，非托盘模式或退出流程则结束事件循环
	mygo.App.OnWindowAllClosed(func() {
		if a.quitting || a.tray == nil || !a.setCloseToTray.Peek() {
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

	if !a.setLauncherEnabled.Peek() || a.setLauncherHotkey == "" {
		a.rebuildTrayMenu()
		a.bumpSettings()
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
	a.bumpSettings()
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
		a.handleLauncherWindowClose(e.PreventDefault)
	})
	win.OnBlur(func() {
		if a.launcherVisible && a.setLauncherHideOnBlur.Peek() && !a.launcherOverlayPinned && !a.hasOverlayModalOpen() {
			a.launcherLastBlurAt = time.Now()
			a.HideFloatingLauncher()
		}
	})
	a.launcherWin = win
}

func (a *App) hasOverlayModalOpen() bool {
	return (a.launcherGroupModalOpen.Peek() && a.launcherGroupModalOverlay) ||
		(a.launcherTileModalOpen.Peek() && a.launcherTileModalOverlay) ||
		(a.launcherHiddenModalOpen.Peek() && a.launcherHiddenModalOverlay)
}

// ShowFloatingLauncher 显示并聚焦独立悬浮磁贴启动器面板。
func (a *App) ShowFloatingLauncher() {
	a.launcherVisible = true
	a.launcherOverlay.searchQuery.Set("")
	bumpSig(a.launcherOverlay.focusSearchSeq)
	a.launcherOverlay.setSelectedID("")
	a.launcherOverlay.hasPendingNavDir = false
	a.launcherOverlay.resetDrag()
	a.launcherOverlay.expandedFolderID = ""
	a.launcherVisibleSig.Set(true)
	if a.win == nil {
		return
	}
	a.ensureLauncherWindow()
	if a.launcherWin != nil {
		ensureWindowInWorkArea(a.launcherWin)
		a.launcherWin.Show()
		a.launcherWin.Focus()
	}
}

// HideFloatingLauncher 隐藏悬浮磁贴启动器面板并清理其附属弹窗状态。
func (a *App) HideFloatingLauncher() {
	a.launcherVisible = false
	a.launcherVisibleSig.Set(false)
	a.launcherOverlay.hasPendingNavDir = false
	a.launcherOverlay.resetDrag()
	a.launcherOverlay.expandedFolderID = ""
	a.launcherOverlay.editingGroupID = ""
	if a.launcherGroupModalOverlay {
		a.launcherGroupModalOpen.Set(false)
	}
	if a.launcherTileModalOverlay {
		a.launcherTileModalOpen.Set(false)
		a.launcherTileColorPopoverOpen.Set(false)
	}
	if a.launcherHiddenModalOverlay {
		a.launcherHiddenModalOpen.Set(false)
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
	if a.win == nil || a.win.IsDestroyed() {
		a.pendingShowMain = true
		return
	}
	a.pendingShowMain = false
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	ensureWindowInWorkArea(a.win)
	a.win.Show()
	a.win.Focus()
}

// HandleSecondInstance 响应重复启动信号：必要时收起未固定的悬浮启动器并唤醒聚焦主窗口。
func (a *App) HandleSecondInstance() {
	if a.launcherVisible && !a.launcherOverlayPinned {
		a.HideFloatingLauncher()
	}
	a.ShowMainWindow()
}

// shouldMinimizeMainWindowOnClose 判断关闭主窗口时是否应隐藏到系统托盘而非退出应用。
func (a *App) shouldMinimizeMainWindowOnClose() bool {
	return !a.quitting && a.tray != nil && a.setCloseToTray.Peek()
}

// handleMainWindowClose 处理主窗口关闭事件：选择最小化到托盘时仅隐藏主窗口，否则标记退出、清理资源并结束应用。
func (a *App) handleMainWindowClose(preventDefault func(), hideMain func(), quitApp func()) {
	if a.shouldMinimizeMainWindowOnClose() {
		if preventDefault != nil {
			preventDefault()
		}
		if hideMain != nil {
			hideMain()
		}
		return
	}
	alreadyQuitting := a.quitting
	a.quitting = true
	a.cleanupBeforeQuit()
	if !alreadyQuitting && quitApp != nil {
		quitApp()
	}
}

// handleLauncherWindowClose 处理悬浮启动器窗口关闭事件：非退出阶段仅隐藏面板，退出阶段放行关闭。
func (a *App) handleLauncherWindowClose(preventDefault func()) {
	if !a.quitting {
		if preventDefault != nil {
			preventDefault()
		}
		a.HideFloatingLauncher()
	}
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
		a.launcherVisible = false
		if a.launcherVisibleSig != nil {
			a.launcherVisibleSig.Set(false)
		}
		// 直接销毁隐藏的悬浮面板窗口，避免被 OnClose 拦截导致残留进程锁死单实例。
		w.Destroy()
	}
}

// QuitApp 清理系统资源并完整退出 CarryDock 应用。
func (a *App) QuitApp() {
	a.quitting = true
	a.cleanupBeforeQuit()
	mygo.App.Quit()
}

// QuitForUpdate 在自动更新脚本启动后优雅清理托盘、快捷键、窗口与单实例监听并退出进程；
// 同时设置短超时兜底，防止主事件循环异常驻留阻塞更新替换。
func (a *App) QuitForUpdate() {
	a.QuitApp()
	time.AfterFunc(2*time.Second, func() {
		os.Exit(0)
	})
}

// LauncherOverlayView 是独立悬浮磁贴启动器窗口的 MyGo 1.0 原生 UI 视图函数。
func (a *App) LauncherOverlayView() {
	c := ui.Current()
	c.SetMenuPresentation(ui.PopoverMenus)
	a.attachUIContext(c)

	ui.Effect(func() {
		a.applyThemeEffect(c)
	})
	a.setupToastViewport()

	vib := c.Vibrancy()
	sizeR := c.Size()
	p := palette()

	solidBg := s.LightDark(s.Hex("#e8eaee"), s.Hex("#1b1d24"))
	vibBg := s.LightDark(s.RGBA(236, 238, 242, 0.88), s.RGBA(24, 26, 32, 0.84))

	c.Root().Style(s.Dynamic(func() s.Attr {
		if vib.Get() {
			return s.Background(s.Transparent)
		}
		return s.Background(solidBg)
	}))

	ui.DynamicOn(a.lang.Get, func(_ i18n.Lang) {
		tr := a.tr()

		// 铺满整个悬浮窗口边缘，避免内层圆角裁剪导致四角出现未填充三角空隙
		container := ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				if vib.Get() {
					return s.Background(vibBg)
				}
				return s.Background(solidBg)
			}),
		)
		container.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			if !vib.Peek() {
				painter.Border(r, p.borderStrong, 1, 0)
			}
		})
		ui.Effect(func() {
			_ = vib.Get()
			container.Repaint()
		})

		container.Children(func() {
			// 顶部可拖拽搜索栏 + 快捷控制按钮
			header := ui.Row().Key("launcher-overlay-header").
				Style(s.Padding(12, 16, 10, 16), s.Gap(10), s.Align(s.Center), s.BorderColor(p.cardBorder), s.BorderWidth(0, 0, 1, 0)).
				DragWindow()

			header.Children(func() {
				if a.appIcon != nil {
					ui.Image(a.appIcon).Fit(ui.Contain).Style(s.Width(22), s.Height(22), s.Radius(5), s.NoShrink(true))
				} else {
					ui.Icon(iconTiles).Style(s.FontSize(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				}

				a.launcherSearchField("launcher-overlay-search", &a.launcherOverlay, tr.LauncherSearchPlaceholder, 0, func() {
					a.submitLauncherSearch(&a.launcherOverlay, true)
				})

				ui.Dynamic(func() {
					_ = a.launcherRev.Get()
					pinTip := tr.LauncherPinOverlay
					var pinAccent *s.Color
					if a.launcherOverlayPinned {
						pinTip = tr.LauncherUnpinOverlay
						acc := s.Palette.Accent
						pinAccent = &acc
					}
					iconButton("overlay-pin", iconPin, pinTip, false, false, pinAccent).OnClick(func() {
						a.launcherOverlayPinned = !a.launcherOverlayPinned
						a.bumpLauncher()
					})
				})
				iconButton("overlay-main", iconExternalLink, tr.LauncherOpenMainWindow, false, false, nil).OnClick(func() {
					a.HideFloatingLauncher()
					a.ShowMainWindow()
				})
				iconButton("overlay-close", iconX, tr.Close, false, false, nil).OnClick(func() {
					a.HideFloatingLauncher()
				})
			})

			// 磁贴主体区（仅在悬浮窗可见时挂载，隐藏时零订阅零重建）
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(12, 16, 6, 16)).Children(func() {
				ui.Show(a.launcherVisibleSig, func() {
					a.renderLauncherBoard(&a.launcherOverlay, true, func() float32 {
						w := sizeR.Get().Width
						if w <= 0 {
							w = 720
						}
						return w - 36
					})
				})
			})

			// 底部快捷键提示栏
			ui.Row().Style(s.Padding(10, 16), s.Align(s.Center), s.Gap(8), s.BorderColor(p.cardBorder), s.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Text(tr.LauncherOverlayHint).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				ui.Show(func() bool {
					_ = a.settingsRev.Get()
					return a.setLauncherEnabled.Get() && a.setLauncherHotkey != ""
				}, func() {
					ui.Dynamic(func() {
						_ = a.settingsRev.Get()
						pillBadge(a.setLauncherHotkey, p.subtleBg, s.Palette.TextMuted)
					})
				})
			})
		})
	})

	a.launcherModalsView(true)
}
