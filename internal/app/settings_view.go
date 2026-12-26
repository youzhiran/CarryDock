package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/logger"
	"carrydock/internal/settings"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) loadSettingsSnapshot() {
	a.setUseRelativePaths.Set(a.settingsSvc.GetUseRelativePaths())

	a.setSavedInstallPath = a.settingsSvc.GetRawInstallPath()
	a.setInstallPath.Set(a.setSavedInstallPath)

	a.setSavedArchivePath = a.settingsSvc.GetRawArchivePath()
	a.setArchivePath.Set(a.setSavedArchivePath)

	a.setConfigFilePath = a.settingsSvc.ConfigFilePath()

	a.setSavedRemoveNested = a.settingsSvc.GetRemoveNestedFoldersEnabled()
	a.setRemoveNested.Set(a.setSavedRemoveNested)
	a.setCatalogEnabled.Set(a.settingsSvc.GetCatalogEnabled())
	a.setRetainCatalogArchives.Set(a.settingsSvc.GetRetainCatalogArchives())
	a.setCatalogGitHubMirror.Set(a.settingsSvc.GetCatalogGitHubMirror())
	a.setCatalogGitHubToken.Set(a.settingsSvc.GetCatalogGitHubToken())
	a.setCatalogGitHubTokenMasked.Set(true)

	a.setSavedMaxDepth = a.settingsSvc.GetExecutableSearchMaxDepth()
	a.setMaxDepth = a.setSavedMaxDepth

	a.setSavedExts = settings.NormalizeExtensions(a.settingsSvc.GetExecutableExtensions())
	a.setExts = slices.Clone(a.setSavedExts)

	font := a.settingsSvc.GetFontFamily()
	if a.systemFontsLoaded && font != "" {
		if canonical, ok := a.installedFontMap[strings.ToLower(font)]; ok {
			font = canonical
		}
	}
	a.fontFamily.Set(font)
	a.setFontFamily = font

	a.setSavedLanguage = a.settingsSvc.GetLanguage()
	a.setLanguage = a.setSavedLanguage
	a.lang.Set(i18n.Normalize(a.setSavedLanguage))

	a.themeMode.Set(a.settingsSvc.GetThemeMode())
	tc := a.settingsSvc.GetThemeColor()
	a.themeColor.Set(tc)
	if tc != "" {
		a.customColorDraft.Set(style.Hex(tc))
	} else {
		a.customColorDraft.Set(style.Hex(settings.PresetThemeColors[0]))
	}
	a.applyNativeThemeMode()

	a.setFileLogging.Set(a.settingsSvc.GetEnableFileLogging())
	a.setLogFilePath = a.settingsSvc.GetLogFilePath()
	a.setLogLevel = a.settingsSvc.GetLogLevel()
	logger.SetLevel(a.setLogLevel)
	a.setCheckUpdateOnStartup.Set(a.settingsSvc.GetCheckUpdateOnStartup())
	a.setCheckPrerelease.Set(a.settingsSvc.GetCheckPrereleaseUpdates())

	a.devEnabled.Set(a.settingsSvc.GetDeveloperOptionsEnabled())
	a.useGrid = a.settingsSvc.GetUseGridLayout()

	a.setLauncherEnabled.Set(a.settingsSvc.GetLauncherEnabled())
	a.setLauncherHotkey = a.settingsSvc.GetLauncherHotkey()
	a.setLauncherHideOnLaunch.Set(a.settingsSvc.GetLauncherHideOnLaunch())
	a.setLauncherHideOnBlur.Set(a.settingsSvc.GetLauncherHideOnBlur())
	a.setCloseToTray.Set(a.settingsSvc.GetCloseToTray())
	a.setAutoStart.Set(a.settingsSvc.GetAutoStart())
	a.setAutoStartSilent.Set(a.settingsSvc.GetAutoStartSilent())
	a.setLauncherGridCols = a.settingsSvc.GetLauncherGridCols()

	a.bumpSettings()
}

func (a *App) installPathDirty() bool {
	cur := strings.TrimSpace(a.setInstallPath.Peek())
	if a.setUseRelativePaths.Peek() && cur != "" {
		cur, _ = a.settingsSvc.FormatPathForStorage(cur)
	}
	return cur != a.setSavedInstallPath
}

func (a *App) archivePathDirty() bool {
	cur := strings.TrimSpace(a.setArchivePath.Peek())
	if a.setUseRelativePaths.Peek() && cur != "" {
		cur, _ = a.settingsSvc.FormatPathForStorage(cur)
	}
	return cur != a.setSavedArchivePath
}

func (a *App) archiveHandlingDirty() bool {
	return a.setRemoveNested.Peek() != a.setSavedRemoveNested
}

func (a *App) executableSettingsDirty() bool {
	return a.setMaxDepth != a.setSavedMaxDepth || !slices.Equal(a.setExts, a.setSavedExts)
}

func (a *App) languageDirty() bool {
	return a.setLanguage != a.setSavedLanguage
}

func (a *App) hasUnsavedSettings() bool {
	return a.installPathDirty() ||
		a.archivePathDirty() ||
		a.archiveHandlingDirty() ||
		a.executableSettingsDirty() ||
		a.languageDirty()
}

func (a *App) saveInstallPath() {
	val := strings.TrimSpace(a.setInstallPath.Peek())
	if err := a.settingsSvc.SaveInstallPath(val); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	stored := a.settingsSvc.GetRawInstallPath()
	a.setSavedInstallPath = stored
	a.setInstallPath.Set(stored)
	a.bumpSettings()
	logger.Info("已保存安装目录配置: %s", stored)
	if a.setUseRelativePaths.Peek() && stored != "" && settings.IsAbsOrHasVolume(stored) {
		a.toast(a.tr().Warning, a.tr().SettingsRelativeCrossDriveToast)
		return
	}
	a.toast(a.tr().Success, a.tr().SettingsInstallPathSaved)
}

func (a *App) saveArchivePath() {
	val := strings.TrimSpace(a.setArchivePath.Peek())
	if err := a.settingsSvc.SaveArchivePath(val); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	stored := a.settingsSvc.GetRawArchivePath()
	a.setSavedArchivePath = stored
	a.setArchivePath.Set(stored)
	a.bumpSettings()
	logger.Info("已保存归档目录配置: %s", stored)
	if a.setUseRelativePaths.Peek() && stored != "" && settings.IsAbsOrHasVolume(stored) {
		a.toast(a.tr().Warning, a.tr().SettingsRelativeCrossDriveToast)
		return
	}
	a.toast(a.tr().Success, a.tr().SettingsArchivePathSaved)
}

func (a *App) saveArchiveHandling() {
	val := a.setRemoveNested.Peek()
	if err := a.settingsSvc.SaveRemoveNestedFoldersEnabled(val); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	a.setSavedRemoveNested = val
	a.bumpSettings()
	logger.Info("已保存归档处理设置: 解压移除嵌套目录=%v", val)
	a.toast(a.tr().Success, a.tr().SettingsArchiveHandlingSaved)
}

func (a *App) saveExecutableSettings() {
	if len(a.setExts) == 0 {
		a.showInfo(a.tr().Error, a.tr().SettingsExtSelectAtLeastOne)
		return
	}
	if err := a.settingsSvc.SaveExecutableSearchMaxDepth(a.setMaxDepth); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	if err := a.settingsSvc.SaveExecutableExtensions(a.setExts); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	a.setSavedMaxDepth = a.setMaxDepth
	a.setSavedExts = slices.Clone(a.setExts)
	a.altCache = make(map[string]*altExecEntry)
	a.bumpSettings()
	a.bumpMeta()
	logger.Info("已保存可执行文件识别设置: 最大深度=%d, 扩展名=%v", a.setMaxDepth, a.setExts)
	a.toast(a.tr().Success, a.tr().SettingsExecSettingsSaved)
}

func (a *App) saveLanguageSetting() {
	if err := a.settingsSvc.SaveLanguage(a.setLanguage); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	a.setSavedLanguage = a.setLanguage
	a.lang.Set(i18n.Normalize(a.setLanguage))
	a.syncWindowTitle()
	a.bumpSettings()
	logger.Info("已切换界面语言: %s", a.lang.Peek())
	a.toast(a.tr().Success, a.tr().SettingsLanguageSaved)
}

func (a *App) saveAllSettings() bool {
	if a.installPathDirty() {
		a.saveInstallPath()
	}
	if a.archivePathDirty() {
		a.saveArchivePath()
	}
	if a.archiveHandlingDirty() {
		a.saveArchiveHandling()
	}
	if a.executableSettingsDirty() {
		if len(a.setExts) == 0 {
			a.showInfo(a.tr().Error, a.tr().SettingsExtSelectAtLeastOne)
			return false
		}
		a.saveExecutableSettings()
	}
	if a.languageDirty() {
		a.saveLanguageSetting()
	}
	return !a.hasUnsavedSettings()
}

func (a *App) pickDirectoryInto(target *ui.Signal[string], onPicked func()) {
	win := a.win
	title := a.tr().Browse
	defaultPath := a.settingsSvc.ResolvePath(strings.TrimSpace(target.Peek()))
	if defaultPath == "" && a.setUseRelativePaths.Peek() {
		defaultPath = a.settingsSvc.BaseDir()
	}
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
			target.Set(paths[0])
			if onPicked != nil {
				onPicked()
			}
		})
	})
}

func (a *App) applyRelativePathsMode(enabled bool) {
	a.runAsync(func() {
		summary, err := a.softwareSvc.SetRelativePathsMode(enabled)
		if err == nil && a.catalogSvc != nil {
			catConv, catSkip, catErr := a.catalogSvc.MigrateRelativePaths(enabled)
			if catErr != nil {
				logger.Warn("迁移软件库本地源路径失败: %v", catErr)
			} else {
				summary.SettingsConverted += catConv
				summary.SettingsSkipped += catSkip
			}
		}
		a.update(func() {
			tr := a.tr()
			if err != nil {
				a.setUseRelativePaths.Set(a.settingsSvc.GetUseRelativePaths())
				a.logAndToastError(tr.Error, err)
				return
			}
			a.loadSettingsSnapshot()
			a.reloadHome()
			a.reloadArchives()
			if a.setCatalogEnabled.Peek() {
				a.reloadCatalog()
			}

			totalSkipped := summary.SettingsSkipped + summary.SoftwareSkipped
			if enabled && totalSkipped > 0 {
				a.showInfo(
					tr.SettingsRelativePartialTitle,
					i18n.Fmt(tr.SettingsRelativePartialBodyFmt, summary.SettingsSkipped, summary.SoftwareSkipped),
				)
				return
			}
			totalConverted := summary.SettingsConverted + summary.SoftwareConverted
			if enabled {
				if totalConverted > 0 {
					a.toast(tr.Success, i18n.Fmt(tr.SettingsRelativeEnabledToastFmt, summary.SettingsConverted, summary.SoftwareConverted))
				} else {
					a.toast(tr.Success, tr.SettingsRelativeEnabledSimple)
				}
			} else {
				if totalConverted > 0 {
					a.toast(tr.Success, i18n.Fmt(tr.SettingsRelativeDisabledToastFmt, summary.SettingsConverted, summary.SoftwareConverted))
				} else {
					a.toast(tr.Success, tr.SettingsRelativeDisabledSimple)
				}
			}
		})
	})
}

type settingsNavMeta struct {
	id       settingsSectionID
	icon     *ui.SVG
	label    string
	subtitle string
}

func (a *App) settingsNavList() []settingsNavMeta {
	tr := a.tr()
	return []settingsNavMeta{
		{
			id:       settingsSecGeneral,
			icon:     iconSliders,
			label:    tr.SettingsNavGeneral,
			subtitle: tr.SettingsNavGeneralDesc,
		},
		{
			id:       settingsSecStorage,
			icon:     iconHardDrive,
			label:    tr.SettingsNavStorage,
			subtitle: tr.SettingsNavStorageDesc,
		},
		{
			id:       settingsSecArchive,
			icon:     iconArchive,
			label:    tr.SettingsNavArchive,
			subtitle: tr.SettingsNavArchiveDesc,
		},
		{
			id:       settingsSecLauncher,
			icon:     iconTiles,
			label:    tr.SettingsNavLauncher,
			subtitle: tr.SettingsNavLauncherDesc,
		},
		{
			id:       settingsSecAppearance,
			icon:     iconPalette,
			label:    tr.SettingsNavAppearance,
			subtitle: tr.SettingsNavAppearanceDesc,
		},
		{
			id:       settingsSecLabs,
			icon:     iconFlask,
			label:    tr.SettingsNavLabs,
			subtitle: tr.SettingsNavLabsDesc,
		},
		{
			id:       settingsSecAbout,
			icon:     iconInfo,
			label:    tr.SettingsNavAbout,
			subtitle: tr.SettingsNavAboutDesc,
		},
	}
}

func (a *App) settingsNavMetaFor(sec settingsSectionID) settingsNavMeta {
	items := a.settingsNavList()
	for _, it := range items {
		if it.id == sec {
			return it
		}
	}
	return items[0]
}

func (a *App) settingsView() {
	c := ui.Current()
	if !a.systemFontsLoaded && !a.systemFontsLoading && a.win != nil {
		a.loadSystemFontsAsync()
	}

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.DynamicOn(a.settingsSection.Get, func(sec settingsSectionID) {
			meta := a.settingsNavMetaFor(sec)

			// 当前分类页头
			ui.Column().Style(style.Padding(20, 28, 12, 28), style.Gap(3)).Children(func() {
				ui.Text(meta.label).Style(style.FontSize(22), style.FontWeight(style.Bold), style.SingleLine(true))
				if meta.subtitle != "" {
					ui.Text(meta.subtitle).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				}
			})

			ui.ScrollView().Key("settings-scroll-" + string(meta.id)).TrackScroll(a.setScrollState).Style(style.Grow(1)).Children(func() {
				ui.Column().Style(style.Gap(16), style.Padding(4, 28, 28, 28), style.MaxWidth(760)).Children(func() {
					switch meta.id {
					case settingsSecGeneral:
						a.settingsGeneralCardView()
						a.settingsNetworkCardView()
					case settingsSecStorage:
						a.settingsStorageCardView()
					case settingsSecArchive:
						a.settingsArchiveCardView()
						a.settingsExecRecognitionCardView()
					case settingsSecLauncher:
						a.launcherSettingsCardView()
					case settingsSecAppearance:
						a.settingsAppearanceCardView()
					case settingsSecLabs:
						a.settingsLabsView()
					case settingsSecAbout:
						a.settingsDevHintBannerView()
						a.settingsAboutCardView(c)
						a.settingsLogCardView()
					}
				})
			})
		})
	})
}

// settingsSidebarItemsView 在进入设置/开发者选项时接管主侧边栏，展示返回入口与设置分类导航。
func (a *App) settingsSidebarItemsView() {
	p := palette()
	tr := a.tr()

	// 顶部返回按钮
	backBtn := ui.ButtonBase().Key("nav-settings-back").
		Style(
			style.Height(36), style.Radius(8), style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
			style.Dynamic(func() style.Attr {
				if a.sidebarOpen.Get() {
					return style.Of(style.Justify(style.Start), style.Padding(0, 12))
				}
				return style.Of(style.Align(style.Center), style.Justify(style.Center))
			}),
		).
		Label(tr.SettingsBack).
		Tooltip(func() string {
			if a.sidebarOpen.Get() {
				return ""
			}
			return tr.SettingsBack
		}).
		OnClick(func() {
			a.exitSettings()
		})
	backBtn.Children(func() {
		ui.Icon(iconArrowLeft).Style(style.FontSize(16), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Show(a.sidebarOpen, func() {
			ui.Text(tr.SettingsBack).Style(style.FontSize(13), style.FontWeight(style.Medium), style.TextColor(style.Palette.Text), style.SingleLine(true))
		})
	})

	ui.Divider().Style(style.Background(p.cardBorder), style.Margin(4, 8))

	ui.Show(a.sidebarOpen, func() {
		ui.Row().Style(style.Padding(2, 12, 4, 12), style.Align(style.Center)).Children(func() {
			ui.Text(tr.SettingsTitle).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		})
	})

	for _, item := range a.settingsNavList() {
		itemCopy := item
		var dotFn func() bool
		if itemCopy.id == settingsSecAbout {
			dotFn = func() bool {
				_ = a.updateRev.Get()
				return a.availableUpdate != nil
			}
		}
		a.settingsNavButton(itemCopy.id, itemCopy.icon, itemCopy.label, dotFn)
	}
}

func (a *App) settingsNavButton(id settingsSectionID, ico *ui.SVG, label string, showDotFn func() bool) {
	p := palette()
	isActive := func() bool {
		return a.page.Get() == pageSettings && a.settingsSection.Get() == id
	}
	isActivePeek := func() bool {
		return a.page.Peek() == pageSettings && a.settingsSection.Peek() == id
	}

	btn := ui.ButtonBase().Key("set-nav-"+string(id)).
		Style(
			style.Height(38), style.Radius(8), style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer),
			style.Dynamic(func() style.Attr {
				open := a.sidebarOpen.Get()
				active := isActive()
				layoutAttr := style.Of(style.Align(style.Center), style.Justify(style.Center))
				if open {
					layoutAttr = style.Of(style.Justify(style.Start), style.Padding(0, 12))
				}
				if active {
					return style.Of(layoutAttr, style.Background(p.accentTint))
				}
				return style.Of(layoutAttr, style.Hover(style.Background(style.Palette.SurfaceHover)))
			}),
		).
		Label(label).
		Tooltip(func() string {
			if a.sidebarOpen.Get() {
				return ""
			}
			return label
		}).
		OnClick(func() {
			a.selectSettingsSection(id)
		})

	btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		if !isActivePeek() {
			return
		}
		barH := float32(16)
		painter.Fill(ui.Rect{
			X: r.X + 2,
			Y: r.Y + (r.H-barH)/2,
			W: 3,
			H: barH,
		}, style.Palette.Accent, 1.5)
	})
	ui.Effect(func() {
		_ = a.page.Get()
		_ = a.settingsSection.Get()
		btn.Repaint()
	})

	btn.Children(func() {
		ui.Icon(ico).Style(
			style.FontSize(17), style.NoShrink(true),
			style.TextColor(func() style.Color {
				if isActive() {
					return style.Palette.Accent
				}
				return style.Palette.TextMuted
			}),
		)
		ui.Show(a.sidebarOpen, func() {
			ui.Text(label).Style(
				style.FontSize(13), style.SingleLine(true), style.Grow(1), style.MinWidth(0),
				style.Dynamic(func() style.Attr {
					if isActive() {
						return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
					}
					return style.TextColor(style.Palette.Text)
				}),
			)
			if showDotFn != nil {
				ui.Show(showDotFn, func() {
					ui.Box().Style(style.Width(7), style.Height(7), style.Radius(99), style.Background(style.Palette.Warning), style.NoShrink(true))
				})
			}
		})
	})
}

func (a *App) settingsDevHintBannerView() {
	p := palette()
	tr := a.tr()
	// 提示条
	ui.Row().Style(
		style.Padding(12, 16), style.Radius(11), style.Background(p.accentTint),
		style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.28)),
		style.Gap(12), style.Align(style.Center),
	).Children(func() {
		ui.Box().Style(style.Width(28), style.Height(28), style.Radius(8), style.Background(style.Palette.Accent.Alpha(0.14)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			ui.Icon(iconInfo).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
		})
		ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(tr.SettingsDevHint).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Text(tr.SettingsDevHintContent).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func (a *App) settingsGeneralCardView() {
	p := palette()
	tr := a.tr()

	settingsCard(iconSliders, tr.SettingsGeneralCard, func() {
		// 界面语言
		zhLabel := tr.LanguageChinese
		enLabel := tr.LanguageEnglish
		if tr.TranslationByAI != "" {
			if strings.HasPrefix(tr.TranslationByAI, "（") {
				enLabel = enLabel + tr.TranslationByAI
			} else {
				enLabel = enLabel + " " + tr.TranslationByAI
			}
		}
		initLang := zhLabel
		if i18n.Normalize(a.setLanguage) == i18n.LangEnUS {
			initLang = enLabel
		}
		langChoiceSig := ui.NewSignal(initLang)
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(tr.SettingsLanguage).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0))
			ui.Select(langChoiceSig, []string{zhLabel, enLabel}).Key("set-lang").Style(style.Width(240)).OnChange(func() {
				if langChoiceSig.Peek() == enLabel {
					a.setLanguage = string(i18n.LangEnUS)
				} else {
					a.setLanguage = string(i18n.LangZhCN)
				}
				a.saveLanguageSetting()
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 关闭主窗口时的行为（最小化到系统托盘 / 直接退出程序）
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsCloseToTray).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsCloseToTrayDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Dynamic(func() {
				closeToTray := a.setCloseToTray.Get()
				ui.Row().Style(style.Gap(6), style.NoShrink(true)).Children(func() {
					filterChip("set-close-to-tray-minimize", tr.SettingsCloseToTrayMinimize, -1, closeToTray).OnClick(func() {
						if !a.setCloseToTray.Peek() {
							a.setCloseToTray.Set(true)
							_ = a.settingsSvc.SaveCloseToTray(true)
						}
					})
					filterChip("set-close-to-tray-quit", tr.SettingsCloseToTrayQuit, -1, !closeToTray).OnClick(func() {
						if a.setCloseToTray.Peek() {
							a.setCloseToTray.Set(false)
							_ = a.settingsSvc.SaveCloseToTray(false)
						}
					})
				})
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 开机自动启动（默认关闭）与静默启动到托盘
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsAutoStart).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsAutoStartDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setAutoStart, "").Key("set-auto-start").
				Label(tr.SettingsAutoStart).
				OnChange(func() {
					enabled := a.setAutoStart.Peek()
					silent := a.setAutoStartSilent.Peek()
					if err := winutil.SetAutoStart(enabled, "", silent); err != nil {
						a.setAutoStart.Set(!enabled)
						a.logAndToastError(tr.Error, err)
						return
					}
					_ = a.settingsSvc.SaveAutoStart(enabled)
					if enabled {
						a.toast(tr.Success, tr.SettingsAutoStartEnabledToast)
					} else {
						a.toast(tr.Success, tr.SettingsAutoStartDisabledToast)
					}
				})
		})

		ui.Show(a.setAutoStart, func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Padding(0, 0, 0, 12)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(tr.SettingsAutoStartSilent).Style(style.FontSize(13), style.FontWeight(style.Bold))
					ui.Text(tr.SettingsAutoStartSilentDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				ui.Switch(a.setAutoStartSilent, "").Key("set-auto-start-silent").
					Label(tr.SettingsAutoStartSilent).
					OnChange(func() {
						silent := a.setAutoStartSilent.Peek()
						if err := winutil.SetAutoStart(true, "", silent); err != nil {
							a.setAutoStartSilent.Set(!silent)
							a.logAndToastError(tr.Error, err)
							return
						}
						_ = a.settingsSvc.SaveAutoStartSilent(silent)
					})
			})
		})
	})
}

func (a *App) settingsNetworkCardView() {
	tr := a.tr()

	settingsCard(iconGlobe, tr.SettingsNetworkCard, func() {
		ui.Column().Style(style.Gap(6)).Children(func() {
			ui.Text(tr.CatalogMirrorLabel).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Text(tr.CatalogMirrorDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.TextInput(a.setCatalogGitHubMirror).
					Placeholder(tr.CatalogMirrorPlaceholder).
					Key("set-catalog-mirror").
					Style(style.Grow(1))
				ui.Button(tr.Save).Key("set-catalog-mirror-save").OnClick(func() {
					raw := a.setCatalogGitHubMirror.Peek()
					if err := a.settingsSvc.SaveCatalogGitHubMirror(raw); err != nil {
						a.logAndToastError(tr.Error, err)
						return
					}
					norm := a.settingsSvc.GetCatalogGitHubMirror()
					a.setCatalogGitHubMirror.Set(norm)
					a.toast(tr.Success, tr.CatalogMirrorSaved)
				})
			})
		})
	})
}

func (a *App) applyCatalogEnabled(enabled bool) {
	tr := a.tr()
	if err := a.settingsSvc.SaveCatalogEnabled(enabled); err != nil {
		a.setCatalogEnabled.Set(!enabled)
		a.logAndToastError(tr.Error, err)
		return
	}
	a.setCatalogEnabled.Set(enabled)
	logger.Info("实验室软件库开关变更: enabled=%v", enabled)
	if enabled {
		a.reloadCatalog()
		a.toast(tr.Success, tr.SettingsLabsCatalogEnabledToast)
		return
	}
	if a.settingsPrevPage == pageCatalog {
		a.settingsPrevPage = pageHome
	}
	a.catalogDetailModalOpen.Set(false)
	a.catalogSourcesModalOpen.Set(false)
	a.catalogDropSourceModalOpen.Set(false)
	a.catalogBundleModalOpen.Set(false)
	if a.page.Peek() == pageCatalog {
		a.page.Set(pageHome)
	}
	a.toast(tr.Success, tr.SettingsLabsCatalogDisabledToast)
}

func (a *App) settingsLabsView() {
	p := palette()
	tr := a.tr()

	// 实验性功能提示横幅
	ui.Row().Style(
		style.Padding(12, 16), style.Radius(11), style.Background(p.warningTint),
		style.BorderWidth(1), style.BorderColor(style.Palette.Warning.Alpha(0.32)),
		style.Gap(12), style.Align(style.Center),
	).Children(func() {
		ui.Box().Style(style.Width(28), style.Height(28), style.Radius(8), style.Background(style.Palette.Warning.Alpha(0.16)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			ui.Icon(iconFlask).Style(style.FontSize(15), style.TextColor(style.Palette.Warning))
		})
		ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(tr.SettingsLabsHintTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Text(tr.SettingsLabsHintDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
	})

	// 软件库（实验性功能）卡片
	settingsCard(iconPackage, tr.SettingsLabsCatalogCard, func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(tr.SettingsLabsCatalogToggle).Style(style.FontSize(13), style.FontWeight(style.Bold))
					pillBadge(tr.SettingsLabsBadge, p.warningTint, style.Palette.Warning)
				})
				ui.Text(tr.SettingsLabsCatalogToggleDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setCatalogEnabled, "").Key("set-catalog-enabled").
				Label(tr.SettingsLabsCatalogToggle).
				OnChange(func() {
					a.applyCatalogEnabled(a.setCatalogEnabled.Peek())
				})
		})

		ui.Show(a.setCatalogEnabled, func() {
			ui.Column().Style(style.Gap(14)).Children(func() {
				ui.Divider().Style(style.Background(p.cardBorder))

				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(tr.SettingsRetainCatalogArchives).Style(style.FontSize(13), style.FontWeight(style.Bold))
						ui.Text(tr.SettingsRetainCatalogArchivesDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					ui.Switch(a.setRetainCatalogArchives, "").Key("set-retain-catalog-archives").
						Label(tr.SettingsRetainCatalogArchives).
						OnChange(func() {
							val := a.setRetainCatalogArchives.Peek()
							if err := a.settingsSvc.SaveRetainCatalogArchives(val); err != nil {
								a.logAndToastError(tr.Error, err)
								return
							}
							a.toast(tr.Success, tr.SettingsArchiveHandlingSaved)
						})
				})

				ui.Divider().Style(style.Background(p.cardBorder))

				ui.Column().Style(style.Gap(6)).Children(func() {
					ui.Text(tr.CatalogGitHubTokenLabel).Style(style.FontSize(13), style.FontWeight(style.Bold))
					ui.Text(tr.CatalogGitHubTokenDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.TextInput(a.setCatalogGitHubToken).
							Password(a.setCatalogGitHubTokenMasked).
							Placeholder(tr.CatalogGitHubTokenPlaceholder).
							Key("set-catalog-token").
							Style(style.Grow(1))
						ui.Dynamic(func() {
							masked := a.setCatalogGitHubTokenMasked.Get()
							label := tr.CatalogGitHubTokenHide
							if masked {
								label = tr.CatalogGitHubTokenShow
							}
							ui.Button(label).Key("set-catalog-token-toggle").OnClick(func() {
								a.setCatalogGitHubTokenMasked.Set(!masked)
							})
						})
						ui.Button(tr.Save).Key("set-catalog-token-save").OnClick(func() {
							raw := a.setCatalogGitHubToken.Peek()
							if err := a.settingsSvc.SaveCatalogGitHubToken(raw); err != nil {
								a.logAndToastError(tr.Error, err)
								return
							}
							a.setCatalogGitHubToken.Set(a.settingsSvc.GetCatalogGitHubToken())
							a.setCatalogGitHubTokenMasked.Set(true)
							a.toast(tr.Success, tr.CatalogGitHubTokenSaved)
						})
					})
				})
			})
		})
	})
}

func (a *App) settingsStorageCardView() {
	p := palette()
	tr := a.tr()
	// 1. 存储设置
	settingsCard(iconHardDrive, tr.SettingsStorage, func() {
		// 相对路径（U 盘 / 移动硬盘模式）
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsUseRelativePaths).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsUseRelativePathsDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setUseRelativePaths, "").Key("set-relative-paths").
				Label(tr.SettingsUseRelativePaths).
				OnChange(func() {
					a.applyRelativePathsMode(a.setUseRelativePaths.Peek())
				})
		})
		ui.Show(a.setUseRelativePaths, func() {
			ui.Row().Style(style.Padding(8, 12), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(i18n.Fmt(tr.SettingsRelativeBaseDirFmt, a.settingsSvc.BaseDir())).
					Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0)).Selectable()
				ui.Button(tr.SettingsRelativeConvertNow).Key("set-relative-sync").OnClick(func() {
					a.applyRelativePathsMode(true)
				})
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 安装路径
		ui.Column().Style(style.Gap(6)).Children(func() {
			ui.Text(tr.SettingsInstallPath).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.TextInput(a.setInstallPath).
					Placeholder(func() string {
						if a.setUseRelativePaths.Get() {
							return tr.SettingsRelativeInstallHolder
						}
						return tr.SettingsInstallPathHolder
					}).
					OnChange(func() {
						val := strings.TrimSpace(a.setInstallPath.Peek())
						if err := a.settingsSvc.SaveInstallPath(val); err == nil {
							a.setSavedInstallPath = a.settingsSvc.GetRawInstallPath()
							a.bumpSettings()
						}
					}).
					OnSubmit(func() {
						a.saveInstallPath()
					}).
					Key("set-install").
					Style(style.Grow(1), style.MinWidth(0))
				ui.Button(tr.Browse).Key("set-install-browse").OnClick(func() {
					a.pickDirectoryInto(a.setInstallPath, a.saveInstallPath)
				})
			})
			ui.Dynamic(func() {
				trimmedInstall := strings.TrimSpace(a.setInstallPath.Get())
				useRel := a.setUseRelativePaths.Get()
				if trimmedInstall == "" {
					return
				}
				if !settings.IsAbsOrHasVolume(trimmedInstall) {
					ui.Text(i18n.Fmt(tr.SettingsRelativeResolvedPathFmt, a.settingsSvc.ResolvePath(trimmedInstall))).
						Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
				} else if useRel && !a.settingsSvc.CanRelativize(trimmedInstall) {
					ui.Text(tr.SettingsRelativeCrossDriveHint).Style(style.FontSize(11), style.TextColor(style.Palette.Warning))
				}
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 归档路径
		ui.Column().Style(style.Gap(6)).Children(func() {
			ui.Text(tr.SettingsArchivePath).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.TextInput(a.setArchivePath).
					Placeholder(func() string {
						if a.setUseRelativePaths.Get() {
							return tr.SettingsRelativeArchiveHolder
						}
						return tr.SettingsArchivePathHolder
					}).
					OnChange(func() {
						val := strings.TrimSpace(a.setArchivePath.Peek())
						if err := a.settingsSvc.SaveArchivePath(val); err == nil {
							a.setSavedArchivePath = a.settingsSvc.GetRawArchivePath()
							a.bumpSettings()
						}
					}).
					OnSubmit(func() {
						a.saveArchivePath()
					}).
					Key("set-archive").
					Style(style.Grow(1), style.MinWidth(0))
				ui.Button(tr.Browse).Key("set-archive-browse").OnClick(func() {
					a.pickDirectoryInto(a.setArchivePath, a.saveArchivePath)
				})
			})
			ui.Dynamic(func() {
				trimmedArchive := strings.TrimSpace(a.setArchivePath.Get())
				useRel := a.setUseRelativePaths.Get()
				if trimmedArchive == "" {
					return
				}
				if !settings.IsAbsOrHasVolume(trimmedArchive) {
					ui.Text(i18n.Fmt(tr.SettingsRelativeResolvedPathFmt, a.settingsSvc.ResolvePath(trimmedArchive))).
						Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
				} else if useRel && !a.settingsSvc.CanRelativize(trimmedArchive) {
					ui.Text(tr.SettingsRelativeCrossDriveHint).Style(style.FontSize(11), style.TextColor(style.Palette.Warning))
				}
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 配置文件路径
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsConfigFilePath).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(func() string {
					_ = a.settingsRev.Get()
					return a.setConfigFilePath
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Selectable()
			})
			ui.Button(tr.SettingsOpenFileLocation).Key("set-open-cfg").OnClick(func() {
				a.revealInExplorerAsync(a.setConfigFilePath, true)
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 便携数据与配置快照（一键导出 / 还原）
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsSnapshotTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsSnapshotDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Row().Style(style.Gap(8), style.NoShrink(true)).Children(func() {
				ui.Button(tr.SettingsSnapshotExport).Key("set-snapshot-export").OnClick(func() {
					a.startExportPortableSnapshot()
				})
				ui.Button(tr.SettingsSnapshotImport).Key("set-snapshot-import").OnClick(func() {
					a.startImportPortableSnapshot()
				})
			})
		})
	})
}

func (a *App) startExportPortableSnapshot() {
	if a.win == nil {
		return
	}
	tr := a.tr()
	defaultName := fmt.Sprintf("CarryDock-Snapshot-%s.zip", time.Now().Format("20060102-150405"))
	a.runAsync(func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       tr.SettingsSnapshotPickSaveTitle,
			DefaultPath: defaultName,
			Filters: []mygo.FileFilter{
				{Name: "ZIP", Extensions: []string{"zip"}},
			},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		a.update(func() {
			a.busyMsg = tr.SettingsSnapshotExporting
			a.busyOpen.Set(true)
			a.bumpModal()
		})
		sum, expErr := a.softwareSvc.ExportPortableDataSnapshot(savePath)
		a.update(func() {
			a.busyOpen.Set(false)
			a.bumpModal()
			if expErr != nil {
				a.showInfo(tr.Error, expErr.Error())
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.SettingsSnapshotExportDoneFmt, sum.TotalApps, sum.PortableDirCount, sum.PersistItemCount))
		})
	})
}

func (a *App) startImportPortableSnapshot() {
	if a.win == nil {
		return
	}
	tr := a.tr()
	a.runAsync(func() {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  tr.SettingsSnapshotPickOpenTitle,
			Filters: []mygo.FileFilter{
				{Name: "ZIP", Extensions: []string{"zip"}},
			},
		})
		if err != nil || len(files) == 0 || strings.TrimSpace(files[0]) == "" {
			return
		}
		a.update(func() {
			a.busyMsg = tr.SettingsSnapshotImporting
			a.busyOpen.Set(true)
			a.bumpModal()
		})
		sum, impErr := a.softwareSvc.ImportPortableDataSnapshot(files[0])
		a.update(func() {
			a.busyOpen.Set(false)
			a.bumpModal()
			if impErr != nil {
				a.showInfo(tr.Error, impErr.Error())
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.SettingsSnapshotImportDoneFmt, sum.TotalApps, sum.PortableDirCount, sum.PersistItemCount, sum.SkippedApps))
			a.reloadHome()
		})
	})
}

func (a *App) settingsArchiveCardView() {
	p := palette()
	tr := a.tr()
	// 归档处理
	settingsCard(iconArchive, tr.SettingsArchiveHandling, func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsRemoveNested).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsRemoveNestedDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setRemoveNested, "").Key("set-nested").
				Label(tr.SettingsRemoveNested).
				OnChange(func() {
					a.saveArchiveHandling()
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsTest7Zip).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsTest7ZipDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Button(tr.SettingsTest7Zip).Key("set-test-7z").OnClick(func() {
				a.runAsync(func() {
					_, report := archive.Diagnose7Zip()
					a.update(func() {
						a.showInfo(tr.SettingsTest7ZipTitle, report)
					})
				})
			})
		})
	})
}

func (a *App) settingsExecRecognitionCardView() {
	p := palette()
	tr := a.tr()
	// 3. 可执行文件识别
	settingsCard(iconTerminal, tr.SettingsExecRecognition, func() {
		// 最大搜索深度
		depthOpts := make([]string, settings.MaxSearchDepth)
		for i := range depthOpts {
			depthOpts[i] = strconv.Itoa(i + 1)
		}
		depthSig := ui.NewSignal(strconv.Itoa(a.setMaxDepth))
		ui.Watch(a.settingsRev.Get, func(_, _ uint64) {
			depthSig.Set(strconv.Itoa(a.setMaxDepth))
		})
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(tr.SettingsMaxSearchDepth).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0))
			ui.Select(depthSig, depthOpts).Key("set-depth").Style(style.Width(100)).OnChange(func() {
				if d, err := strconv.Atoi(depthSig.Peek()); err == nil {
					a.setMaxDepth = settings.NormalizeDepth(d)
					a.saveExecutableSettings()
				}
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 扩展名标签列表
		ui.Column().Style(style.Gap(8)).Children(func() {
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Text(tr.SettingsExecExtensions).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0))
				ui.Button(tr.SettingsSelectExtensions).Key("set-edit-exts").OnClick(func() {
					a.extDraft = make(map[string]bool, len(a.setExts))
					for _, e := range a.setExts {
						a.extDraft[e] = true
					}
					a.extCustom.Set("")
					a.extError = ""
					a.extModalOpen.Set(true)
					a.bumpModal()
				})
			})
			ui.Dynamic(func() {
				_ = a.settingsRev.Get()
				if len(a.setExts) == 0 {
					ui.Text(tr.SettingsNoExtensions).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					return
				}
				btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
				ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
					for _, ext := range a.setExts {
						extCopy := ext
						ui.Row().Key("ext-chip-"+extCopy).Style(style.Padding(4, 10), style.Radius(999), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Text("." + extCopy).Style(style.FontSize(12))
							ui.ButtonBase().Key("ext-rm-"+extCopy).Group().
								Style(style.Width(16), style.Height(16), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), btnAttr).
								Label(tr.Remove).
								OnClick(func() {
									if len(a.setExts) <= 1 {
										a.toast(tr.Warning, tr.SettingsExtSelectAtLeastOne)
										return
									}
									var updated []string
									for _, e := range a.setExts {
										if e != extCopy {
											updated = append(updated, e)
										}
									}
									a.setExts = updated
									a.saveExecutableSettings()
								}).Children(func() {
								ui.Icon(iconX).Style(style.FontSize(11), iconAttr)
							})
						})
					}
				})
			})
		})
	})
}

func (a *App) settingsAppearanceCardView() {
	p := palette()
	tr := a.tr()
	// 外观
	settingsCard(iconPalette, tr.SettingsAppearance, func() {
		// 字体选择
		a.fontPickerView()

		ui.Divider().Style(style.Background(p.cardBorder))

		// 主题模式
		a.themeModePickerView()

		ui.Divider().Style(style.Background(p.cardBorder))

		// 主题颜色
		a.themeColorPickerView()
	})
}

func (a *App) settingsLogCardView() {
	p := palette()
	tr := a.tr()
	// 6. 日志设置
	settingsCard(iconFileText, tr.SettingsLogSettings, func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsEnableFileLogging).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsEnableFileLoggingMsg).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setFileLogging, "").Key("set-logging").
				Label(tr.SettingsEnableFileLogging).
				OnChange(func() {
					enabled := a.setFileLogging.Peek()
					logPath := a.setLogFilePath
					lvl := a.setLogLevel
					a.runAsync(func() {
						_ = a.settingsSvc.SaveEnableFileLogging(enabled)
						_ = logger.ConfigureWithLevel(enabled, logPath, lvl)
						logger.Info("文件日志开关变更: enabled=%v, path=%s", enabled, logPath)
						a.update(func() {
							a.toast(a.tr().Success, a.tr().SettingsLogSettingsSaved)
						})
					})
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		a.logLevelPickerView()

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsLogFilePath).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(func() string {
					_ = a.settingsRev.Get()
					return a.setLogFilePath
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Selectable()
			})
			ui.Button(tr.SettingsOpenFileLocation).Key("set-open-log").OnClick(func() {
				ensureDir := winutil.SamePath(filepath.Dir(a.setLogFilePath), filepath.Dir(a.setConfigFilePath))
				a.revealInExplorerAsync(a.setLogFilePath, ensureDir)
			})
		})
	})
}

func (a *App) settingsAboutCardView(c *ui.Context) {
	p := palette()
	tr := a.tr()
	// 7. 关于与更新
	settingsCard(iconInfo, tr.SettingsAbout, func() {
		// 版本（3 秒内连续点击 5 次解锁开发者选项）
		ui.ButtonBase().Key("set-version-tap").
			Style(style.Padding(6, 8), style.Radius(8), style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.SurfaceHover))).
			Label(tr.SettingsVersion).
			OnClick(func() {
				a.handleVersionTap()
			}).
			Children(func() {
				if a.appIcon != nil {
					ui.Image(a.appIcon).Fit(ui.Contain).Style(style.Width(24), style.Height(24), style.Radius(6), style.NoShrink(true))
				}
				ui.Text(tr.SettingsVersion).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0))
				pillBadge(version.FullVersion(), p.subtleBg, style.Palette.Text)
			})

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Padding(4, 8), style.Align(style.Center)).Children(func() {
			ui.Text(tr.SettingsBuildTime).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0))
			ui.Text(version.DisplayBuildTime()).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})

		aboutLinkRow := func(key string, ico *ui.SVG, title, displayURL, targetURL string) {
			ui.Divider().Style(style.Background(p.cardBorder))

			ui.ButtonBase().Key(key).
				Style(style.Padding(6, 8), style.Radius(8), style.Justify(style.Start), style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.SurfaceHover))).
				Label(title).Tooltip(targetURL).
				OnClick(func() {
					c.OpenURLThen(targetURL, func(err error) {
						if err != nil {
							a.logAndToastError(a.tr().Error, err)
						}
					})
				}).
				Children(func() {
					ui.Icon(ico).Style(style.FontSize(15), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					ui.Text(title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					ui.Text(displayURL).Style(style.FontSize(12), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.NoShrink(true))
					ui.Icon(iconExternalLink).Style(style.FontSize(13), style.TextColor(style.Palette.Accent), style.NoShrink(true))
				})
		}

		aboutLinkRow("set-about-website", iconGlobe, tr.SettingsWebsite, "carrydock.devyi.com", version.WebsiteURL)
		aboutLinkRow("set-about-github", iconGitHub, tr.SettingsGitHub, "github.com/youzhiran/CarryDock", version.GitHubURL)

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Padding(4, 8), style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Icon(iconFileText).Style(style.FontSize(15), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			ui.Text(tr.SettingsChangelog).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.MinWidth(0))
			ui.Button("").Key("set-changelog-current").Label(tr.SettingsCurrentChangelog).Children(func() {
				ui.Icon(iconFileText).Style(style.FontSize(14), style.NoShrink(true))
				ui.Text(tr.SettingsCurrentChangelog).Style(style.SingleLine(true))
			}).OnClick(func() {
				a.openChangelogModal(changelogModeCurrent)
			})
			ui.Button("").Key("set-changelog-latest").Label(tr.SettingsLatestChangelog).Children(func() {
				ui.Icon(iconGlobe).Style(style.FontSize(14), style.NoShrink(true))
				ui.Text(tr.SettingsLatestChangelog).Style(style.SingleLine(true))
			}).OnClick(func() {
				a.openChangelogModal(changelogModeLatest)
			})
			ui.Button("").Key("set-changelog-all").Label(tr.SettingsAllChangelog).Children(func() {
				ui.Icon(iconList).Style(style.FontSize(14), style.NoShrink(true))
				ui.Text(tr.SettingsAllChangelog).Style(style.SingleLine(true))
			}).OnClick(func() {
				a.openChangelogModal(changelogModeAll)
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsCheckUpdateOnStartup).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsCheckUpdateOnStartupMsg).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setCheckUpdateOnStartup, "").Key("set-check-update-startup").
				Label(tr.SettingsCheckUpdateOnStartup).
				OnChange(func() {
					enabled := a.setCheckUpdateOnStartup.Peek()
					a.runAsync(func() {
						if err := a.settingsSvc.SaveCheckUpdateOnStartup(enabled); err != nil {
							a.update(func() {
								a.logAndToastError(a.tr().Error, err)
							})
							return
						}
						logger.Info("启动检查更新开关变更: enabled=%v", enabled)
						a.update(func() {
							a.toast(a.tr().Success, a.tr().SettingsUpdateSettingsSaved)
						})
					})
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsCheckPrereleaseUpdates).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsCheckPrereleaseUpdatesMsg).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setCheckPrerelease, "").Key("set-check-prerelease").
				Label(tr.SettingsCheckPrereleaseUpdates).
				OnChange(func() {
					enabled := a.setCheckPrerelease.Peek()
					a.invalidateRemoteReleaseCaches(enabled)
					a.runAsync(func() {
						if err := a.settingsSvc.SaveCheckPrereleaseUpdates(enabled); err != nil {
							a.update(func() {
								a.logAndToastError(a.tr().Error, err)
							})
							return
						}
						logger.Info("检测测试版更新开关变更: enabled=%v", enabled)
						a.update(func() {
							a.toast(a.tr().Success, a.tr().SettingsUpdateSettingsSaved)
						})
					})
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Dynamic(func() {
			_ = a.updateRev.Get()
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
				ui.Button("").Key("set-check-update").Disabled(a.updateChecking).Children(func() {
					if a.updateChecking {
						ui.Spinner().Style(style.Width(14), style.Height(14))
					} else {
						ui.Icon(iconRefresh).Style(style.FontSize(14))
					}
					ui.Text(tr.SettingsCheckUpdate).Style(style.SingleLine(true))
				}).OnClick(func() {
					a.startCheckForUpdate(false, false)
				})

				ui.Button("").Key("set-reinstall").Disabled(a.updateChecking).Children(func() {
					ui.Icon(iconDownload).Style(style.FontSize(14))
					ui.Text(tr.SettingsReinstallLatest).Style(style.SingleLine(true))
				}).OnClick(func() {
					a.reinstallConfirmOpen.Set(true)
					a.bumpModal()
				})

				if a.availableUpdate != nil {
					ui.PrimaryButton(i18n.Fmt(tr.UpdateAvailableBtnFmt, a.availableUpdate.Version)).Key("set-open-update").OnClick(func() {
						a.openAvailableUpdateModal()
					})
				}
			})
		})
	})
}

func (a *App) fontPickerView() {
	p := palette()
	tr := a.tr()

	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(tr.SettingsAppFont).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Dynamic(func() {
				_ = a.settingsRev.Get()
				curFont := a.fontFamily.Get()
				resolved := a.resolvedDefaultFont()
				fallbackName := resolved
				if fallbackName == "" {
					fallbackName = tr.SettingsSystemDefaultFont
				}
				switch {
				case curFont == "":
					desc := tr.SettingsFontDefaultDescPlain
					if resolved != "" {
						desc = i18n.Fmt(tr.SettingsFontDefaultDescFmt, resolved)
					}
					ui.Text(desc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				case a.systemFontsLoaded && !a.isFontInstalled(curFont):
					ui.Text(i18n.Fmt(tr.SettingsFontMissingWarnFmt, fallbackName)).
						Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
				}
			})
		})

		sel := ui.SelectBase(a.fontFamily)
		sel.Trigger.Key("set-font").Style(
			style.Width(240), style.Padding(6, 12), style.Gap(8), style.Radius(8),
			style.Background(p.subtleBg),
			style.BorderWidth(1), style.BorderColor(p.cardBorder),
			style.Justify(style.SpaceBetween), style.Align(style.Center),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Background(style.Palette.SurfaceHover), style.BorderColor(p.borderStrong)),
			style.Pressed(style.Background(style.Palette.SurfacePressed)),
		).Label(tr.SettingsAppFont).OnChange(func() {
			chosen := a.fontFamily.Peek()
			a.setFontFamily = chosen
			a.bumpSettings()
			a.runAsync(func() {
				_ = a.settingsSvc.SaveFontFamily(chosen)
			})
		})

		sel.Trigger.Children(func() {
			ui.Text(func() string {
				_ = a.settingsRev.Get()
				curFont := a.fontFamily.Get()
				resolved := a.resolvedDefaultFont()
				if curFont == "" {
					if resolved != "" {
						return fmt.Sprintf("%s (%s)", tr.SettingsSystemDefaultFont, resolved)
					}
					return tr.SettingsSystemDefaultFont
				}
				if a.systemFontsLoaded && !a.isFontInstalled(curFont) {
					return fmt.Sprintf("%s (%s)", curFont, tr.SettingsFontUnavailable)
				}
				return curFont
			}).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			ui.Icon(iconDown).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		})

		sel.Popup(func(panel ui.Element) {
			panel.Style(
				style.Margin(4, 0, 0, 0), style.Padding(4), style.Radius(10),
				style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
				style.Shadow(style.BoxShadow{Y: 6, Blur: 20, Color: style.RGBA(0, 0, 0, 0.18)}),
				style.Width(300), style.MaxHeight(340),
			)

			renderFontOption := func(value, label, badge string, disabled, selected bool) {
				stateAttr := style.Attr{}
				if !disabled {
					bgAttr := style.Attr{}
					if selected {
						bgAttr = style.Background(p.accentTint)
					}
					stateAttr = style.Of(
						style.Cursor(style.CursorPointer),
						bgAttr,
						style.Focused(style.Background(style.Palette.Accent)),
						style.Hover(style.Background(style.Palette.SurfaceHover)),
					)
				}
				item := sel.Item(value).Group().
					Style(style.Padding(6, 10), style.Radius(8), style.Align(style.Center), style.Gap(8), stateAttr).
					Label(label).Disabled(disabled)
				if badge != "" {
					item.Description(badge)
				}

				baseFg := style.Palette.Text
				baseSubFg := style.Palette.TextMuted
				weightAttr := style.Attr{}
				switch {
				case disabled:
					baseFg = style.Palette.TextMuted
				case selected:
					baseFg = style.Palette.Accent
					weightAttr = style.FontWeight(style.Bold)
				}
				focusFgAttr := style.Attr{}
				focusSubAttr := style.Attr{}
				if !disabled {
					focusFgAttr = style.GroupFocusWithin(style.TextColor(style.Palette.AccentText))
					focusSubAttr = style.GroupFocusWithin(style.TextColor(style.Palette.AccentText.Alpha(0.85)))
				}

				item.Children(func() {
					ui.Text(label).Style(style.FontSize(13), style.TextColor(baseFg), weightAttr, focusFgAttr, style.SingleLine(true), style.Grow(1), style.MinWidth(0))
					if badge != "" {
						ui.Text(badge).Style(style.FontSize(11), style.TextColor(baseSubFg), focusSubAttr, style.NoShrink(true))
					}
					if selected {
						ui.Icon(iconCheck).Style(style.FontSize(13), style.TextColor(baseFg), focusFgAttr, style.NoShrink(true))
					}
				})
			}

			ui.ScrollView().Key("set-font-scroll").Style(style.Shrink(1)).Children(func() {
				ui.Dynamic(func() {
					_ = a.settingsRev.Get()
					curFont := a.fontFamily.Get()
					resolved := a.resolvedDefaultFont()

					ui.Column().Style(style.Gap(2)).Children(func() {
						// 1. 自动默认（PingFang → 鸿蒙 → 微软雅黑）
						renderFontOption("", tr.SettingsSystemDefaultFont, resolved, false, curFont == "")

						// 2. 预设字体（检测系统中是否可用，不可用时置灰禁用）
						ui.Text(tr.SettingsPresetFonts).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.Padding(6, 10, 2, 10))

						shownKeys := make(map[string]bool, len(settings.PresetFonts)+len(a.systemFonts))
						shownKeys[""] = true
						for _, preset := range settings.PresetFonts[1:] {
							key := strings.ToLower(preset)
							shownKeys[key] = true

							available := a.isFontInstalled(preset)
							val := preset
							if canonical, ok := a.installedFontMap[key]; ok {
								val = canonical
							}
							badge := ""
							if !available {
								badge = tr.SettingsFontUnavailable
							}
							selected := strings.EqualFold(curFont, val)
							renderFontOption(val, preset, badge, !available, selected)
						}

						// 3. 收集系统已安装的其余字体（排除已列出的预设字体）
						extraFonts := make([]string, 0, len(a.systemFonts))
						for _, name := range a.systemFonts {
							key := strings.ToLower(name)
							if shownKeys[key] {
								continue
							}
							shownKeys[key] = true
							extraFonts = append(extraFonts, name)
						}

						// 若配置中保存的自定义字体未出现在预设或过滤后的系统列表（如已卸载或符号字体），仍保留可见项
						if curFont != "" && !shownKeys[strings.ToLower(curFont)] {
							shownKeys[strings.ToLower(curFont)] = true
							available := a.isFontInstalled(curFont)
							badge := ""
							if !available {
								badge = tr.SettingsFontUnavailable
							}
							renderFontOption(curFont, curFont, badge, !available, true)
						}

						// 4. 系统已安装的其他字体
						ui.Divider().Style(style.Margin(4, 6))
						if !a.systemFontsLoaded && a.systemFontsLoading {
							ui.Text(tr.SettingsFontLoading).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Padding(6, 10))
						} else if len(extraFonts) > 0 {
							ui.Textf("%s (%d)", tr.SettingsSystemFonts, len(extraFonts)).
								Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted), style.Padding(4, 10, 2, 10))
							for _, name := range extraFonts {
								renderFontOption(name, name, "", false, strings.EqualFold(curFont, name))
							}
						}
					})
				})
			})
		})
	})
}

func (a *App) themeModePickerView() {
	p := palette()
	tr := a.tr()

	modes := []struct {
		mode  string
		label string
		ico   *ui.SVG
	}{
		{settings.ThemeModeSystem, tr.SettingsThemeModeSystem, iconMonitor},
		{settings.ThemeModeLight, tr.SettingsThemeModeLight, iconSun},
		{settings.ThemeModeDark, tr.SettingsThemeModeDark, iconMoon},
	}

	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(tr.SettingsThemeMode).Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.Text(tr.SettingsThemeModeDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})

		ui.Row().Style(style.Padding(3), style.Gap(2), style.Radius(9), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.NoShrink(true)).Children(func() {
			for _, opt := range modes {
				optCopy := opt
				ui.ButtonBase().Key("set-theme-mode-"+optCopy.mode).Group().
					Style(
						style.Height(28), style.Padding(0, 10), style.Radius(6),
						style.Align(style.Center), style.Justify(style.Center), style.Gap(5),
						style.Cursor(style.CursorPointer),
						style.Dynamic(func() style.Attr {
							if a.themeMode.Get() == optCopy.mode {
								return style.Of(
									style.Background(p.card),
									style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: p.shadow}),
								)
							}
							return style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
						}),
					).
					Label(optCopy.label).
					OnClick(func() {
						if a.themeMode.Peek() != optCopy.mode {
							a.themeMode.Set(optCopy.mode)
							a.applyNativeThemeMode()
							_ = a.settingsSvc.SaveThemeMode(optCopy.mode)
							logger.Info("已切换主题模式: %s", optCopy.mode)
						}
					}).
					Children(func() {
						ui.Icon(optCopy.ico).Style(
							style.FontSize(13), style.NoShrink(true),
							style.Dynamic(func() style.Attr {
								if a.themeMode.Get() == optCopy.mode {
									return style.TextColor(style.Palette.Accent)
								}
								return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
							}),
						)
						ui.Text(optCopy.label).Style(
							style.FontSize(12), style.SingleLine(true),
							style.Dynamic(func() style.Attr {
								if a.themeMode.Get() == optCopy.mode {
									return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
								}
								return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
							}),
						)
					})
			}
		})
	})
}

func (a *App) logLevelPickerView() {
	p := palette()
	tr := a.tr()

	levels := []struct {
		level string
		label string
		hint  string
	}{
		{settings.LogLevelDebug, tr.SettingsLogLevelDebug, tr.SettingsLogLevelDebugHint},
		{settings.LogLevelInfo, tr.SettingsLogLevelInfo, tr.SettingsLogLevelInfoHint},
		{settings.LogLevelWarn, tr.SettingsLogLevelWarn, tr.SettingsLogLevelWarnHint},
		{settings.LogLevelError, tr.SettingsLogLevelError, tr.SettingsLogLevelErrorHint},
	}

	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(200), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsLogLevel).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsLogLevelDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})

			ui.Row().Style(style.Padding(3), style.Gap(2), style.Radius(9), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.NoShrink(true)).Children(func() {
				for _, opt := range levels {
					optCopy := opt
					ui.ButtonBase().Key("set-log-level-"+optCopy.level).Group().
						Style(
							style.Height(28), style.Padding(0, 10), style.Radius(6),
							style.Align(style.Center), style.Justify(style.Center),
							style.Cursor(style.CursorPointer),
							style.Dynamic(func() style.Attr {
								_ = a.settingsRev.Get()
								if settings.NormalizeLogLevel(a.setLogLevel) == optCopy.level {
									return style.Of(
										style.Background(p.card),
										style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: p.shadow}),
									)
								}
								return style.Hover(style.Background(style.Palette.Text.Alpha(0.06)))
							}),
						).
						Label(optCopy.label).
						OnClick(func() {
							if settings.NormalizeLogLevel(a.setLogLevel) == optCopy.level {
								return
							}
							newLevel := optCopy.level
							a.setLogLevel = newLevel
							a.bumpSettings()
							logger.SetLevel(newLevel)
							logger.Info("已切换日志输出级别策略: %s", strings.ToUpper(newLevel))
							seq := a.logLevelSaveSeq.Add(1)
							a.runAsync(func() {
								a.logLevelSaveMu.Lock()
								if a.logLevelSaveSeq.Load() != seq {
									a.logLevelSaveMu.Unlock()
									return
								}
								err := a.settingsSvc.SaveLogLevel(newLevel)
								a.logLevelSaveMu.Unlock()
								if err != nil {
									a.update(func() {
										a.logAndToastError(a.tr().Error, err)
									})
									return
								}
								a.update(func() {
									if a.logLevelSaveSeq.Load() == seq {
										a.toast(a.tr().Success, a.tr().SettingsLogSettingsSaved)
									}
								})
							})
						}).
						Children(func() {
							ui.Text(optCopy.label).Style(
								style.FontSize(12), style.SingleLine(true),
								style.Dynamic(func() style.Attr {
									_ = a.settingsRev.Get()
									if settings.NormalizeLogLevel(a.setLogLevel) == optCopy.level {
										return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
									}
									return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
								}),
							)
						})
				}
			})
		})

		ui.Text(func() string {
			_ = a.settingsRev.Get()
			curr := settings.NormalizeLogLevel(a.setLogLevel)
			for _, opt := range levels {
				if opt.level == curr {
					return opt.hint
				}
			}
			return tr.SettingsLogLevelInfoHint
		}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	})
}

func (a *App) themeColorPickerView() {
	c := ui.Current()
	p := palette()
	tr := a.tr()

	presetNames := []string{
		tr.SettingsColorBlue,
		tr.SettingsColorSky,
		tr.SettingsColorTeal,
		tr.SettingsColorGreen,
		tr.SettingsColorPurple,
		tr.SettingsColorPink,
		tr.SettingsColorOrange,
		tr.SettingsColorRed,
	}

	ui.Column().Style(style.Gap(10)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsThemeColor).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsThemeColorDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Row().Style(style.Padding(4, 10), style.Radius(999), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Align(style.Center), style.Gap(6), style.NoShrink(true)).Children(func() {
				ui.Box().Style(style.Width(10), style.Height(10), style.Radius(5), style.Background(style.Palette.Accent), style.NoShrink(true))
				ui.Text(func() string {
					return themeColorLabel(tr, a.themeColor.Get())
				}).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
		})

		ui.Row().Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			// 跟随系统
			ui.ButtonBase().Key("set-theme-color-system").Group().
				Style(
					style.Height(28), style.Padding(0, 10), style.Radius(999),
					style.Align(style.Center), style.Justify(style.Center), style.Gap(5),
					style.Cursor(style.CursorPointer), style.BorderWidth(1),
					style.Dynamic(func() style.Attr {
						if a.themeColor.Get() == "" {
							return style.Of(style.Background(p.accentTint), style.BorderColor(style.Palette.Accent.Alpha(0.5)))
						}
						return style.Of(
							style.Background(p.subtleBg), style.BorderColor(p.cardBorder),
							style.Hover(style.Background(style.Palette.SurfaceHover), style.BorderColor(p.borderStrong)),
						)
					}),
				).
				Label(tr.SettingsThemeColorSystem).
				OnClick(func() {
					if a.themeColor.Peek() != "" {
						a.themeColor.Set("")
						_ = a.settingsSvc.SaveThemeColor("")
					}
				}).
				Children(func() {
					ui.Icon(iconMonitor).Style(
						style.FontSize(12), style.NoShrink(true),
						style.Dynamic(func() style.Attr {
							if a.themeColor.Get() == "" {
								return style.TextColor(style.Palette.Accent)
							}
							return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
						}),
					)
					ui.Text(tr.SettingsThemeColorSystem).Style(
						style.FontSize(12), style.SingleLine(true),
						style.Dynamic(func() style.Attr {
							if a.themeColor.Get() == "" {
								return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
							}
							return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
						}),
					)
				})

			// 预设主题色卡
			for i, hex := range settings.PresetThemeColors {
				hexCopy := hex
				name := hexCopy
				if i < len(presetNames) {
					name = presetNames[i]
				}
				swatchCol := style.Hex(hexCopy)
				ui.ButtonBase().Key("set-theme-color-"+hexCopy).
					Style(
						style.Width(26), style.Height(26), style.Radius(13),
						style.Background(swatchCol),
						style.Align(style.Center), style.Justify(style.Center),
						style.Cursor(style.CursorPointer),
						style.Dynamic(func() style.Attr {
							if strings.EqualFold(a.themeColor.Get(), hexCopy) {
								return style.Of(style.BorderWidth(2), style.BorderColor(style.Palette.Text))
							}
							return style.Of(
								style.BorderWidth(1), style.BorderColor(style.RGBA(0, 0, 0, 0.12)),
								style.Hover(style.BorderWidth(2), style.BorderColor(p.borderStrong)),
							)
						}),
					).
					Label(name).Tooltip(fmt.Sprintf("%s (%s)", name, strings.ToUpper(hexCopy))).
					OnClick(func() {
						a.themeColor.Set(hexCopy)
						a.customColorDraft.Set(swatchCol)
						_ = a.settingsSvc.SaveThemeColor(hexCopy)
					}).
					Children(func() {
						ui.Show(func() bool {
							return strings.EqualFold(a.themeColor.Get(), hexCopy)
						}, func() {
							ui.Icon(iconCheck).Style(style.FontSize(13), style.TextColor(contrastIconColor(swatchCol)))
						})
					})
			}

			// 自定义颜色选择器按钮
			isCustomFn := func() bool {
				tc := a.themeColor.Get()
				return tc != "" && !settings.IsPresetThemeColor(tc)
			}
			customBtn := ui.ButtonBase().Key("set-theme-color-custom").Group().
				Style(
					style.Height(28), style.Padding(0, 10), style.Radius(999),
					style.Align(style.Center), style.Justify(style.Center), style.Gap(6),
					style.Cursor(style.CursorPointer), style.BorderWidth(1),
					style.Dynamic(func() style.Attr {
						if isCustomFn() || a.customColorOpen.Get() {
							return style.Of(style.Background(p.accentTint), style.BorderColor(style.Palette.Accent.Alpha(0.5)))
						}
						return style.Of(
							style.Background(p.subtleBg), style.BorderColor(p.cardBorder),
							style.Hover(style.Background(style.Palette.SurfaceHover), style.BorderColor(p.borderStrong)),
						)
					}),
				).
				Label(tr.SettingsThemeColorCustom).
				OnClick(func() {
					if tc := a.themeColor.Peek(); tc != "" {
						a.customColorDraft.Set(style.Hex(tc))
					} else {
						a.customColorDraft.Set(c.Theme().Accent.SRGB())
					}
					a.customColorOpen.Set(!a.customColorOpen.Peek())
				})

			customBtn.Children(func() {
				ui.Box().Style(
					style.Width(12), style.Height(12), style.Radius(6),
					style.BorderWidth(1), style.BorderColor(p.borderStrong), style.NoShrink(true),
					style.Background(func() style.Color {
						if isCustomFn() {
							return style.Hex(a.themeColor.Get())
						}
						return style.Palette.Accent
					}),
				)
				ui.Text(func() string {
					if isCustomFn() {
						return strings.ToUpper(a.themeColor.Get())
					}
					return tr.SettingsThemeColorCustom
				}).Style(
					style.FontSize(12), style.SingleLine(true),
					style.Dynamic(func() style.Attr {
						isCust := isCustomFn()
						if isCust || a.customColorOpen.Get() {
							if isCust {
								return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
							}
							return style.TextColor(style.Palette.Accent)
						}
						return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
					}),
				)
			})

			ui.Popover(customBtn, a.customColorOpen, func(panel ui.Element) {
				panel.Key("set-theme-color-popover")
				ui.Column().Style(style.Padding(12), style.Gap(8), style.Width(256)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text(tr.SettingsThemeColorCustom).Style(style.FontSize(12), style.FontWeight(style.Bold))
						ui.Text(func() string {
							return strings.ToUpper(formatHexColor(a.customColorDraft.Get()))
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					ui.ColorPicker(a.customColorDraft).Key("set-color-picker").OnChange(func() {
						if hex := settings.NormalizeThemeColor(formatHexColor(a.customColorDraft.Peek())); hex != "" {
							a.themeColor.Set(hex)
							_ = a.settingsSvc.SaveThemeColor(hex)
						}
					})
				})
			})
		})
	})
}

func themeColorLabel(tr i18n.Strings, hex string) string {
	norm := settings.NormalizeThemeColor(hex)
	if norm == "" {
		return tr.SettingsThemeColorSystem
	}
	names := []string{
		tr.SettingsColorBlue,
		tr.SettingsColorSky,
		tr.SettingsColorTeal,
		tr.SettingsColorGreen,
		tr.SettingsColorPurple,
		tr.SettingsColorPink,
		tr.SettingsColorOrange,
		tr.SettingsColorRed,
	}
	for i, preset := range settings.PresetThemeColors {
		if norm == preset && i < len(names) {
			return names[i]
		}
	}
	return strings.ToUpper(norm)
}

func formatHexColor(col style.Color) string {
	s := col.SRGB()
	return fmt.Sprintf("#%02x%02x%02x", s.R, s.G, s.B)
}

func contrastIconColor(col style.Color) style.Color {
	s := col.SRGB()
	lum := 0.299*float64(s.R) + 0.587*float64(s.G) + 0.114*float64(s.B)
	if lum > 165 {
		return style.Hex("#111827")
	}
	return style.Hex("#ffffff")
}

func settingsCard(ico *ui.SVG, title string, body func()) {
	p := palette()
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			if ico != nil {
				ui.Box().Style(style.Width(24), style.Height(24), style.Radius(6), style.Background(p.accentTint), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					ui.Icon(ico).Style(style.FontSize(13), style.TextColor(style.Palette.Accent))
				})
			}
			ui.Text(title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
		})
		ui.Column().Style(
			style.Padding(14, 16), style.Gap(12), style.Radius(12),
			style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: p.shadow}),
		).Children(body)
	})
}

func (a *App) handleVersionTap() {
	now := time.Now()
	if a.firstVersionTap.IsZero() || now.Sub(a.firstVersionTap) > 3*time.Second {
		a.firstVersionTap = now
		a.versionTapCount = 1
	} else {
		a.versionTapCount++
	}
	if !a.devEnabled.Peek() && a.versionTapCount >= 5 {
		a.devEnabled.Set(true)
		a.versionTapCount = 0
		a.firstVersionTap = time.Time{}
		a.runAsync(func() {
			_ = a.settingsSvc.SaveDeveloperOptionsEnabled(true)
		})
		a.toast(a.tr().Success, a.tr().SettingsDevUnlocked)
	}
}

func releaseHasPrerelease(r updater.ReleaseInfo) bool {
	if r.Prerelease {
		return true
	}
	for _, item := range r.IncludedUpdates {
		if item.Prerelease {
			return true
		}
	}
	return false
}

func (a *App) invalidateRemoteReleaseCaches(includePrerelease bool) {
	a.remoteReleasesCache = nil
	a.latestReleaseCache = nil
	a.changelogLatestErr = ""
	if !includePrerelease && a.availableUpdate != nil && releaseHasPrerelease(*a.availableUpdate) {
		a.availableUpdate = nil
		if a.updateInfo != nil && releaseHasPrerelease(*a.updateInfo) && !a.updateDownloading && !a.updateInstalling && !a.updateModalOpen.Peek() {
			a.updateInfo = nil
		}
	}
	a.bumpUpdate()
}

func (a *App) startCheckForUpdate(forceReinstall, silent bool) {
	if a.updateChecking || a.updateDownloading || a.updateInstalling || a.updaterSvc == nil {
		return
	}
	includePrerelease := a.setCheckPrerelease.Peek()
	a.updateChecking = true
	if !silent {
		a.updateFailed = false
	}
	a.bumpUpdate()

	timeout := 20 * time.Second
	if silent {
		timeout = 15 * time.Second
	}

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		res, err := a.updaterSvc.CheckForUpdateWithOptions(ctx, updater.CheckOptions{
			ForceReinstall:    forceReinstall,
			IncludePrerelease: includePrerelease,
		})
		a.update(func() {
			defer func() {
				a.bumpUpdate()
				if cb := a.onUpdateCheckDone; cb != nil {
					cb()
				}
			}()
			a.updateChecking = false
			if a.setCheckPrerelease.Peek() != includePrerelease {
				return
			}
			tr := a.tr()
			if err != nil {
				if silent {
					logger.Warn("启动自动检查更新失败: %v", err)
					return
				}
				a.toast(tr.Error, err.Error())
				return
			}
			if res != nil && len(res.Releases) > 0 {
				a.applyRemoteReleases(res.Releases)
			}
			var info *updater.ReleaseInfo
			hasUpdate := false
			if res != nil {
				hasUpdate = res.HasUpdate
				info = res.Latest
			}
			if info != nil {
				cachedCopy := cloneReleaseInfo(*info)
				a.latestReleaseCache = &cachedCopy
			}
			if !hasUpdate || info == nil {
				if !forceReinstall {
					a.availableUpdate = nil
				}
				if !silent {
					a.toast(tr.Success, tr.UpdateUpToDate)
				}
				return
			}

			infoCopy := cloneReleaseInfo(*info)
			if !forceReinstall {
				availCopy := cloneReleaseInfo(infoCopy)
				a.availableUpdate = &availCopy
			}
			if silent && a.anyModalOpen() {
				msgFmt := tr.UpdateNewVersionFmt
				if info.Prerelease {
					msgFmt = tr.UpdateNewPrereleaseVersionFmt
				}
				a.toast(tr.UpdateAvailableTitle, i18n.Fmt(msgFmt, info.Version))
				return
			}

			a.updateInfo = &infoCopy
			a.updateStatus = ""
			a.updateProgress = 0
			a.updateDownloading = false
			a.updateInstalling = false
			a.updateFailed = false
			a.updateModalOpen.Set(true)
			if forceReinstall {
				a.startDownloadAndInstallUpdate()
			}
		})
	})
}

func (a *App) startDownloadAndInstallUpdate() {
	if a.updateInfo == nil || a.updateDownloading || a.updateInstalling {
		return
	}
	info := *a.updateInfo
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	a.updateDownloading = true
	a.updateInstalling = false
	a.updateFailed = false
	a.updateProgress = 0
	a.updateStatus = a.tr().UpdateDownloading
	a.bumpUpdate()

	a.runAsync(func() {
		assetName := filepath.Base(strings.TrimSpace(info.AssetName))
		if assetName == "" || assetName == "." || assetName == string(filepath.Separator) {
			assetName = "carrydock-update.zip"
		}
		savePath := filepath.Join(os.TempDir(), assetName)
		err := a.updaterSvc.DownloadAndVerifyUpdate(ctx, info, savePath, func(p float64) {
			a.update(func() {
				a.updateProgress = p
				a.bumpUpdate()
			})
		})
		if err != nil {
			a.update(func() {
				a.updateDownloading = false
				a.updateCancel = nil
				if ctx.Err() != nil {
					a.updateStatus = a.tr().UpdateCancelled
				} else {
					a.updateFailed = true
					a.updateStatus = i18n.Fmt(a.tr().UpdateFailedFmt, err.Error())
				}
				a.bumpUpdate()
			})
			return
		}

		a.update(func() {
			a.updateDownloading = false
			a.updateInstalling = true
			a.updateProgress = 1
			a.updateStatus = a.tr().UpdateInstalling
			a.bumpUpdate()
		})

		if err := a.updaterSvc.LaunchUpdate(savePath); err != nil {
			a.update(func() {
				a.updateInstalling = false
				a.updateFailed = true
				a.updateStatus = i18n.Fmt(a.tr().UpdateFailedFmt, err.Error())
				a.bumpUpdate()
			})
			return
		}
		// 优雅退出以销毁托盘、注销快捷键并关闭单实例监听，同时设置硬超时兜底确保进程必然退出。
		time.AfterFunc(3*time.Second, func() {
			os.Exit(0)
		})
		a.update(func() {
			a.QuitForUpdate()
		})
	})
}

func fmtPercent(p float64) string {
	return fmt.Sprintf("%.1f%%", p*100)
}

func (a *App) startHotkeyRecording() {
	a.recordingHotkey = true
	a.recordingHotkeyHint = ""
	if a.win != nil && a.registeredHotkey != "" {
		mygo.GlobalShortcut.Unregister(a.registeredHotkey)
		a.registeredHotkey = ""
	}
	a.bumpSettings()
}

func (a *App) stopHotkeyRecording(resync bool) {
	if !a.recordingHotkey {
		return
	}
	a.recordingHotkey = false
	a.recordingHotkeyHint = ""
	if resync {
		a.syncGlobalHotkey()
	}
	a.bumpSettings()
}

func (a *App) applyLauncherHotkey(raw string) {
	tr := a.tr()
	norm := settings.NormalizeLauncherHotkey(raw)
	if norm == "" {
		a.toast(tr.Error, tr.SettingsLauncherHotkeyInvalid)
		return
	}
	a.recordingHotkey = false
	a.recordingHotkeyHint = ""
	a.setLauncherHotkey = norm
	if err := a.settingsSvc.SaveLauncherHotkey(norm); err != nil {
		a.logAndToastError(tr.Error, err)
		a.bumpSettings()
		return
	}
	a.syncGlobalHotkey()
	if a.launcherHotkeyErr == "" {
		a.toast(tr.Success, tr.SettingsLauncherHotkeySaved)
	}
	a.bumpSettings()
}

func formatHotkeyModifiers(mods ui.Modifiers) []string {
	var parts []string
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	return parts
}

func uiKeyToHotkeyToken(key ui.Key) string {
	if key >= ui.KeyA && key <= ui.KeyZ {
		return string(rune('A' + (key - ui.KeyA)))
	}
	if key >= ui.Key0 && key <= ui.Key9 {
		return string(rune('0' + (key - ui.Key0)))
	}
	if key >= ui.KeyF1 && key <= ui.KeyF12 {
		return "F" + strconv.Itoa(int(key-ui.KeyF1)+1)
	}
	switch key {
	case ui.KeySpace:
		return "Space"
	case ui.KeyEnter:
		return "Return"
	case ui.KeyTab:
		return "Tab"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	}
	return ""
}

func (a *App) launcherSettingsCardView() {
	c := ui.Current()
	p := palette()
	tr := a.tr()

	settingsCard(iconTiles, tr.SettingsLauncher, func() {
		// 启用全局快捷键
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsLauncherEnabled).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsLauncherEnabledDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setLauncherEnabled, "").Key("set-launcher-enabled").
				Label(tr.SettingsLauncherEnabled).
				OnChange(func() {
					_ = a.settingsSvc.SaveLauncherEnabled(a.setLauncherEnabled.Peek())
					a.syncGlobalHotkey()
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 全局快捷键选择与自定义按键监听
		ui.Column().Style(style.Gap(8)).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(tr.SettingsLauncherHotkey).Style(style.FontSize(13), style.FontWeight(style.Bold))
					ui.Text(tr.SettingsLauncherHotkeyDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				ui.Row().Style(style.Padding(2, 8), style.Radius(999), style.Background(p.accentTint), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					ui.Text(func() string {
						_ = a.settingsRev.Get()
						return a.setLauncherHotkey
					}).Style(style.FontSize(11), style.TextColor(style.Palette.Accent), style.SingleLine(true))
				})
			})

			ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
				for _, preset := range settings.PresetLauncherHotkeys {
					presetCopy := preset
					ui.Dynamic(func() {
						_ = a.settingsRev.Get()
						active := !a.recordingHotkey && strings.EqualFold(a.setLauncherHotkey, presetCopy)
						filterChip("set-hotkey-"+presetCopy, presetCopy, -1, active).OnClick(func() {
							a.applyLauncherHotkey(presetCopy)
						})
					})
				}

				isPresetFn := func() bool {
					for _, preset := range settings.PresetLauncherHotkeys {
						if strings.EqualFold(a.setLauncherHotkey, preset) {
							return true
						}
					}
					return false
				}
				customLabelFn := func() string {
					_ = a.settingsRev.Get()
					if a.recordingHotkey {
						if mods := formatHotkeyModifiers(c.Modifiers()); len(mods) > 0 {
							return strings.Join(mods, "+") + "+..."
						}
						return tr.SettingsLauncherHotkeyListening
					}
					if !isPresetFn() && a.setLauncherHotkey != "" {
						return tr.SettingsLauncherHotkeyCustom + " · " + a.setLauncherHotkey
					}
					return tr.SettingsLauncherHotkeyCustom
				}
				customActiveFn := func() bool {
					_ = a.settingsRev.Get()
					return a.recordingHotkey || (!isPresetFn() && a.setLauncherHotkey != "")
				}

				var customChip ui.Element
				customChip = ui.ButtonBase().Key("set-hotkey-custom").Group().Focusable().
					Style(
						style.Height(28), style.Padding(0, 12), style.Radius(999),
						style.Align(style.Center), style.Justify(style.Center), style.Gap(6),
						style.Cursor(style.CursorPointer),
						style.Dynamic(func() style.Attr {
							_ = a.settingsRev.Get()
							switch {
							case a.recordingHotkey:
								return style.Of(style.Background(p.accentTint), style.BorderWidth(1.5), style.BorderColor(style.Palette.Accent))
							case customActiveFn():
								return style.Of(style.Background(p.accentTint), style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(0.42)))
							default:
								return style.Of(
									style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.cardBorder),
									style.Hover(style.Background(style.Palette.SurfaceHover)),
								)
							}
						}),
					).
					Label(customLabelFn).
					OnClick(func() {
						if a.recordingHotkey {
							a.stopHotkeyRecording(true)
						} else {
							a.startHotkeyRecording()
							customChip.Focus()
						}
					}).
					OnKey(func(ev ui.KeyEvent) bool {
						if !a.recordingHotkey {
							return false
						}
						if ev.Repeat {
							return true
						}
						if ev.Key == ui.KeyEscape && ev.Mods == 0 {
							a.stopHotkeyRecording(true)
							return true
						}
						key := ev.Key
						if key == ui.KeyUnknown {
							key = ev.Physical
						}
						tok := uiKeyToHotkeyToken(key)
						if tok == "" {
							return true
						}
						mods := formatHotkeyModifiers(ev.Mods)
						if len(mods) == 0 {
							a.recordingHotkeyHint = a.tr().SettingsLauncherHotkeyNeedMod
							a.bumpSettings()
							return true
						}
						a.applyLauncherHotkey(strings.Join(append(mods, tok), "+"))
						return true
					}).
					OnFocusLeave(func() {
						if a.recordingHotkey {
							a.stopHotkeyRecording(true)
						}
					})
				customChip.Children(func() {
					ui.Icon(iconKeyboard).Style(
						style.FontSize(13), style.NoShrink(true),
						style.Dynamic(func() style.Attr {
							if customActiveFn() {
								return style.TextColor(style.Palette.Accent)
							}
							return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
						}),
					)
					ui.Text(customLabelFn).Style(
						style.FontSize(12), style.SingleLine(true),
						style.Dynamic(func() style.Attr {
							if customActiveFn() {
								return style.Of(style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
							}
							return style.Of(style.TextColor(style.Palette.TextMuted), style.GroupHover(style.TextColor(style.Palette.Text)))
						}),
					)
				})
			})

			ui.Show(func() bool {
				_ = a.settingsRev.Get()
				return a.recordingHotkey
			}, func() {
				ui.Text(func() string {
					_ = a.settingsRev.Get()
					if a.recordingHotkeyHint != "" {
						return a.recordingHotkeyHint
					}
					return tr.SettingsLauncherHotkeyRecordHint
				}).Style(
					style.FontSize(11),
					style.TextColor(func() style.Color {
						_ = a.settingsRev.Get()
						if a.recordingHotkeyHint != "" {
							return style.Palette.Warning
						}
						return style.Palette.TextMuted
					}),
				)
			})

			ui.Show(func() bool {
				_ = a.settingsRev.Get()
				return a.launcherHotkeyErr != ""
			}, func() {
				ui.Row().Style(
					style.Padding(8, 12), style.Radius(8), style.Background(p.warningTint),
					style.BorderWidth(1), style.BorderColor(style.Palette.Warning.Alpha(0.4)),
					style.Gap(8), style.Align(style.Center),
				).Children(func() {
					ui.Icon(iconAlertTriangle).Style(style.FontSize(14), style.TextColor(style.Palette.Warning), style.NoShrink(true))
					ui.Text(func() string {
						_ = a.settingsRev.Get()
						return i18n.Fmt(tr.SettingsLauncherHotkeyConflictFmt, a.setLauncherHotkey, a.launcherHotkeyErr)
					}).Style(style.FontSize(12), style.TextColor(style.Palette.Warning), style.Grow(1), style.MinWidth(0))
				})
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 启动软件后自动隐藏
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsLauncherHideOnLaunch).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsLauncherHideOnLaunchDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setLauncherHideOnLaunch, "").Key("set-launcher-hide-launch").
				Label(tr.SettingsLauncherHideOnLaunch).
				OnChange(func() {
					_ = a.settingsSvc.SaveLauncherHideOnLaunch(a.setLauncherHideOnLaunch.Peek())
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 失焦后自动隐藏
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsLauncherHideOnBlur).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsLauncherHideOnBlurDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Switch(a.setLauncherHideOnBlur, "").Key("set-launcher-hide-blur").
				Label(tr.SettingsLauncherHideOnBlur).
				OnChange(func() {
					_ = a.settingsSvc.SaveLauncherHideOnBlur(a.setLauncherHideOnBlur.Peek())
				})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		// 默认分组网格列数 (6 / 8)
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(tr.SettingsLauncherGridCols).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Text(tr.SettingsLauncherGridColsDesc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Dynamic(func() {
				_ = a.settingsRev.Get()
				ui.Row().Style(style.Gap(6)).Children(func() {
					for _, colOpt := range []int{6, 8} {
						optCopy := colOpt
						active := launcher.NormalizeGridCols(a.setLauncherGridCols) == optCopy
						filterChip(fmt.Sprintf("set-grid-cols-%d", optCopy), i18n.Fmt(tr.LauncherGridColsFmt, optCopy), -1, active).OnClick(func() {
							a.setLauncherGridCols = optCopy
							a.bumpSettings()
							_ = a.settingsSvc.SaveLauncherGridCols(optCopy)
							a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
								return launcher.SetGridCols(cur, optCopy)
							})
						})
					}
				})
			})
		})

		ui.Divider().Style(style.Background(p.cardBorder))

		ui.Row().Style(style.Justify(style.End)).Children(func() {
			ui.Button("").Key("set-launcher-test-open").Children(func() {
				ui.Icon(iconTiles).Style(style.FontSize(14))
				ui.Text(tr.SettingsLauncherTestOpen).Style(style.SingleLine(true))
			}).OnClick(func() {
				a.ShowFloatingLauncher()
			})
		})
	})
}
