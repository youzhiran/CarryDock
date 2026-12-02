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
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) loadSettingsSnapshot() {
	a.setUseRelativePaths = a.settingsSvc.GetUseRelativePaths()

	a.setSavedInstallPath = a.settingsSvc.GetRawInstallPath()
	a.setInstallPath = a.setSavedInstallPath

	a.setSavedArchivePath = a.settingsSvc.GetRawArchivePath()
	a.setArchivePath = a.setSavedArchivePath

	a.setConfigFilePath = a.settingsSvc.ConfigFilePath()

	a.setSavedRemoveNested = a.settingsSvc.GetRemoveNestedFoldersEnabled()
	a.setRemoveNested = a.setSavedRemoveNested

	a.setSavedMaxDepth = a.settingsSvc.GetExecutableSearchMaxDepth()
	a.setMaxDepth = a.setSavedMaxDepth

	a.setSavedExts = settings.NormalizeExtensions(a.settingsSvc.GetExecutableExtensions())
	a.setExts = slices.Clone(a.setSavedExts)

	a.fontFamily = a.settingsSvc.GetFontFamily()
	if a.systemFontsLoaded && a.fontFamily != "" {
		if canonical, ok := a.installedFontMap[strings.ToLower(a.fontFamily)]; ok {
			a.fontFamily = canonical
		}
	}
	a.setFontFamily = a.fontFamily

	a.setSavedLanguage = a.settingsSvc.GetLanguage()
	a.setLanguage = a.setSavedLanguage
	a.lang = i18n.Normalize(a.setSavedLanguage)

	a.themeMode = a.settingsSvc.GetThemeMode()
	a.themeColor = a.settingsSvc.GetThemeColor()
	if a.themeColor != "" {
		a.customColorDraft = ui.Hex(a.themeColor)
	} else {
		a.customColorDraft = ui.Hex(settings.PresetThemeColors[0])
	}
	a.applyNativeThemeMode()

	a.setFileLogging = a.settingsSvc.GetEnableFileLogging()
	a.setLogFilePath = a.settingsSvc.GetLogFilePath()
	a.setLogLevel = a.settingsSvc.GetLogLevel()
	logger.SetLevel(a.setLogLevel)
	a.setCheckUpdateOnStartup = a.settingsSvc.GetCheckUpdateOnStartup()

	a.devEnabled = a.settingsSvc.GetDeveloperOptionsEnabled()
	a.useGrid = a.settingsSvc.GetUseGridLayout()

	a.setLauncherEnabled = a.settingsSvc.GetLauncherEnabled()
	a.setLauncherHotkey = a.settingsSvc.GetLauncherHotkey()
	a.setLauncherHideOnLaunch = a.settingsSvc.GetLauncherHideOnLaunch()
	a.setLauncherHideOnBlur = a.settingsSvc.GetLauncherHideOnBlur()
	a.setCloseToTray = a.settingsSvc.GetCloseToTray()
	a.setLauncherGridCols = a.settingsSvc.GetLauncherGridCols()
}

func (a *App) installPathDirty() bool {
	cur := strings.TrimSpace(a.setInstallPath)
	if a.setUseRelativePaths && cur != "" {
		cur, _ = a.settingsSvc.FormatPathForStorage(cur)
	}
	return cur != a.setSavedInstallPath
}

func (a *App) archivePathDirty() bool {
	cur := strings.TrimSpace(a.setArchivePath)
	if a.setUseRelativePaths && cur != "" {
		cur, _ = a.settingsSvc.FormatPathForStorage(cur)
	}
	return cur != a.setSavedArchivePath
}

func (a *App) archiveHandlingDirty() bool {
	return a.setRemoveNested != a.setSavedRemoveNested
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
	val := strings.TrimSpace(a.setInstallPath)
	if err := a.settingsSvc.SaveInstallPath(val); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	stored := a.settingsSvc.GetRawInstallPath()
	a.setSavedInstallPath = stored
	a.setInstallPath = stored
	logger.Info("已保存安装目录配置: %s", stored)
	if a.setUseRelativePaths && stored != "" && settings.IsAbsOrHasVolume(stored) {
		a.toast(a.tr().Warning, a.tr().SettingsRelativeCrossDriveToast)
		return
	}
	a.toast(a.tr().Success, a.tr().SettingsInstallPathSaved)
}

func (a *App) saveArchivePath() {
	val := strings.TrimSpace(a.setArchivePath)
	if err := a.settingsSvc.SaveArchivePath(val); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	stored := a.settingsSvc.GetRawArchivePath()
	a.setSavedArchivePath = stored
	a.setArchivePath = stored
	logger.Info("已保存归档目录配置: %s", stored)
	if a.setUseRelativePaths && stored != "" && settings.IsAbsOrHasVolume(stored) {
		a.toast(a.tr().Warning, a.tr().SettingsRelativeCrossDriveToast)
		return
	}
	a.toast(a.tr().Success, a.tr().SettingsArchivePathSaved)
}

func (a *App) saveArchiveHandling() {
	if err := a.settingsSvc.SaveRemoveNestedFoldersEnabled(a.setRemoveNested); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	a.setSavedRemoveNested = a.setRemoveNested
	logger.Info("已保存归档处理设置: 解压移除嵌套目录=%v", a.setRemoveNested)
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
	logger.Info("已保存可执行文件识别设置: 最大深度=%d, 扩展名=%v", a.setMaxDepth, a.setExts)
	a.toast(a.tr().Success, a.tr().SettingsExecSettingsSaved)
}

func (a *App) saveLanguageSetting() {
	if err := a.settingsSvc.SaveLanguage(a.setLanguage); err != nil {
		a.logAndToastError(a.tr().Error, err)
		return
	}
	a.setSavedLanguage = a.setLanguage
	a.lang = i18n.Normalize(a.setLanguage)
	a.syncWindowTitle()
	logger.Info("已切换界面语言: %s", a.lang)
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

func (a *App) pickDirectoryInto(target *string, onPicked func()) {
	win := a.win
	title := a.tr().Browse
	defaultPath := a.settingsSvc.ResolvePath(strings.TrimSpace(*target))
	if defaultPath == "" && a.setUseRelativePaths {
		defaultPath = a.settingsSvc.BaseDir()
	}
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
			*target = paths[0]
			if onPicked != nil {
				onPicked()
			}
		})
	}()
}

func (a *App) applyRelativePathsMode(enabled bool) {
	a.runAsync(func() {
		summary, err := a.softwareSvc.SetRelativePathsMode(enabled)
		a.update(func() {
			tr := a.tr()
			if err != nil {
				a.setUseRelativePaths = a.settingsSvc.GetUseRelativePaths()
				a.logAndToastError(tr.Error, err)
				return
			}
			a.loadSettingsSnapshot()
			a.reloadHome()
			a.reloadArchives()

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

func (a *App) settingsView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
	if !a.systemFontsLoaded && !a.systemFontsLoading && a.win != nil {
		a.loadSystemFontsAsync()
	}

	ui.Column(c).Fill().Padding(20, 24).Gap(14).Children(func() {
		// 顶部标题
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.SettingsTitle).FontSize(22).Bold().SingleLine()
		})

		ui.Scroll(c.Key("settings-scroll")).TrackScroll(&a.setScrollState).Grow(1).Children(func() {
			ui.Column(c).Gap(16).Padding(2, 4, 24, 0).MaxWidth(760).Children(func() {
				// 提示条
				ui.Row(c).Padding(12, 16).Radius(11).Background(p.accentTint).
					Border(1, t.Accent.Alpha(0.28)).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(28, 28).Radius(8).Background(t.Accent.Alpha(0.14)).Center().Shrink(0).Children(func() {
						ui.Icon(c, iconInfo).FontSize(15).TextColor(t.Accent)
					})
					ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, tr.SettingsDevHint).FontSize(13).Bold()
						ui.Text(c, tr.SettingsDevHintContent).FontSize(12).TextColor(t.TextMuted)
					})
				})

				// 1. 存储设置
				settingsCard(c, iconHardDrive, tr.SettingsStorage, func() {
					// 相对路径（U 盘 / 移动硬盘模式）
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsUseRelativePaths).FontSize(13).Bold()
							ui.Text(c, tr.SettingsUseRelativePathsDesc).FontSize(12).TextColor(t.TextMuted)
						})
						if ui.Switch(c.Key("set-relative-paths"), &a.setUseRelativePaths).Label(tr.SettingsUseRelativePaths).Changed() {
							a.applyRelativePathsMode(a.setUseRelativePaths)
						}
					})
					if a.setUseRelativePaths {
						ui.Row(c).Padding(8, 12).Radius(8).Background(p.subtleBg).Border(1, p.cardBorder).
							Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, i18n.Fmt(tr.SettingsRelativeBaseDirFmt, a.settingsSvc.BaseDir())).
								FontSize(11).TextColor(t.TextMuted).Selectable().Grow(1).MinWidth(0)
							if ui.Button(c.Key("set-relative-sync"), tr.SettingsRelativeConvertNow).Clicked() {
								a.applyRelativePathsMode(true)
							}
						})
					}

					ui.Divider(c).Background(p.cardBorder)

					// 安装路径
					installHolder := tr.SettingsInstallPathHolder
					if a.setUseRelativePaths {
						installHolder = tr.SettingsRelativeInstallHolder
					}
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, tr.SettingsInstallPath).FontSize(13).Bold()
						ui.Row(c).Gap(8).Children(func() {
							in := ui.TextInput(c.Key("set-install"), &a.setInstallPath).
								Placeholder(installHolder).Grow(1).MinWidth(0)
							if in.Changed() {
								val := strings.TrimSpace(a.setInstallPath)
								if err := a.settingsSvc.SaveInstallPath(val); err == nil {
									a.setSavedInstallPath = a.settingsSvc.GetRawInstallPath()
								}
							}
							if in.Submitted() {
								a.saveInstallPath()
							}
							if ui.Button(c.Key("set-install-browse"), tr.Browse).Clicked() {
								a.pickDirectoryInto(&a.setInstallPath, a.saveInstallPath)
							}
						})
						if trimmedInstall := strings.TrimSpace(a.setInstallPath); trimmedInstall != "" {
							if !settings.IsAbsOrHasVolume(trimmedInstall) {
								ui.Text(c, i18n.Fmt(tr.SettingsRelativeResolvedPathFmt, a.settingsSvc.ResolvePath(trimmedInstall))).
									FontSize(11).TextColor(t.TextMuted).Selectable()
							} else if a.setUseRelativePaths && !a.settingsSvc.CanRelativize(trimmedInstall) {
								ui.Text(c, tr.SettingsRelativeCrossDriveHint).FontSize(11).TextColor(t.Warning)
							}
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					// 归档路径
					archiveHolder := tr.SettingsArchivePathHolder
					if a.setUseRelativePaths {
						archiveHolder = tr.SettingsRelativeArchiveHolder
					}
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, tr.SettingsArchivePath).FontSize(13).Bold()
						ui.Row(c).Gap(8).Children(func() {
							in := ui.TextInput(c.Key("set-archive"), &a.setArchivePath).
								Placeholder(archiveHolder).Grow(1).MinWidth(0)
							if in.Changed() {
								val := strings.TrimSpace(a.setArchivePath)
								if err := a.settingsSvc.SaveArchivePath(val); err == nil {
									a.setSavedArchivePath = a.settingsSvc.GetRawArchivePath()
								}
							}
							if in.Submitted() {
								a.saveArchivePath()
							}
							if ui.Button(c.Key("set-archive-browse"), tr.Browse).Clicked() {
								a.pickDirectoryInto(&a.setArchivePath, a.saveArchivePath)
							}
						})
						if trimmedArchive := strings.TrimSpace(a.setArchivePath); trimmedArchive != "" {
							if !settings.IsAbsOrHasVolume(trimmedArchive) {
								ui.Text(c, i18n.Fmt(tr.SettingsRelativeResolvedPathFmt, a.settingsSvc.ResolvePath(trimmedArchive))).
									FontSize(11).TextColor(t.TextMuted).Selectable()
							} else if a.setUseRelativePaths && !a.settingsSvc.CanRelativize(trimmedArchive) {
								ui.Text(c, tr.SettingsRelativeCrossDriveHint).FontSize(11).TextColor(t.Warning)
							}
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					// 配置文件路径
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsConfigFilePath).FontSize(13).Bold()
							ui.Text(c, a.setConfigFilePath).FontSize(12).TextColor(t.TextMuted).Selectable()
						})
						if ui.Button(c.Key("set-open-cfg"), tr.SettingsOpenFileLocation).Clicked() {
							a.revealInExplorerAsync(a.setConfigFilePath, true)
						}
					})
				})

				// 2. 归档处理
				settingsCard(c, iconArchive, tr.SettingsArchiveHandling, func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsRemoveNested).FontSize(13).Bold()
							ui.Text(c, tr.SettingsRemoveNestedDesc).FontSize(12).TextColor(t.TextMuted)
						})
						if ui.Switch(c.Key("set-nested"), &a.setRemoveNested).Label(tr.SettingsRemoveNested).Changed() {
							a.saveArchiveHandling()
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsTest7Zip).FontSize(13).Bold()
							ui.Text(c, tr.SettingsTest7ZipDesc).FontSize(12).TextColor(t.TextMuted)
						})
						if ui.Button(c.Key("set-test-7z"), tr.SettingsTest7Zip).Clicked() {
							a.runAsync(func() {
								_, report := archive.Diagnose7Zip()
								a.update(func() {
									a.showInfo(tr.SettingsTest7ZipTitle, report)
								})
							})
						}
					})
				})

				// 3. 可执行文件识别
				settingsCard(c, iconTerminal, tr.SettingsExecRecognition, func() {
					// 最大搜索深度
					depthOpts := make([]string, settings.MaxSearchDepth)
					for i := range depthOpts {
						depthOpts[i] = strconv.Itoa(i + 1)
					}
					depthStr := strconv.Itoa(a.setMaxDepth)
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr.SettingsMaxSearchDepth).FontSize(13).Bold().Grow(1).MinWidth(0)
						if ui.Select(c.Key("set-depth"), &depthStr, depthOpts).Width(100).Changed() {
							if d, err := strconv.Atoi(depthStr); err == nil {
								a.setMaxDepth = settings.NormalizeDepth(d)
								a.saveExecutableSettings()
							}
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					// 扩展名标签列表
					ui.Column(c).Gap(8).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Children(func() {
							ui.Text(c, tr.SettingsExecExtensions).FontSize(13).Bold().Grow(1).MinWidth(0)
							if ui.Button(c.Key("set-edit-exts"), tr.SettingsSelectExtensions).Clicked() {
								a.extDraft = make(map[string]bool, len(a.setExts))
								for _, e := range a.setExts {
									a.extDraft[e] = true
								}
								a.extCustom = ""
								a.extError = ""
								a.extModalOpen = true
							}
						})
						if len(a.setExts) == 0 {
							ui.Text(c, tr.SettingsNoExtensions).FontSize(12).TextColor(t.TextMuted)
						} else {
							var removeTarget string
							ui.Row(c).Wrap().Gap(6).Children(func() {
								for _, ext := range a.setExts {
									extCopy := ext
									ui.Row(c.Key("ext-chip-"+ext)).Padding(4, 10).Radius(999).
										Background(p.subtleBg).Border(1, p.cardBorder).Gap(6).AlignItems(ui.Center).Children(func() {
										ui.Text(c, "."+ext).FontSize(12)
										rmBtn := ui.ButtonBase(c.Key("ext-rm-"+ext)).Size(16, 16).Radius(8).Center().
											Label(tr.Remove)
										rmColor := applyHoverIconStyle(rmBtn, t, false, false, nil)
										rmBtn.Children(func() {
											ui.Icon(c, iconX).FontSize(11).TextColor(rmColor)
										})
										if rmBtn.Clicked() {
											removeTarget = extCopy
										}
									})
								}
							})
							if removeTarget != "" {
								if len(a.setExts) <= 1 {
									a.toast(tr.Warning, tr.SettingsExtSelectAtLeastOne)
								} else {
									var updated []string
									for _, e := range a.setExts {
										if e != removeTarget {
											updated = append(updated, e)
										}
									}
									a.setExts = updated
									a.saveExecutableSettings()
								}
							}
						}
					})
				})

				// 4. 外观与语言
				settingsCard(c, iconPalette, tr.SettingsAppearance, func() {
					// 字体选择
					a.fontPickerView(c)

					ui.Divider(c).Background(p.cardBorder)

					// 主题模式
					a.themeModePickerView(c)

					ui.Divider(c).Background(p.cardBorder)

					// 主题颜色
					a.themeColorPickerView(c)

					ui.Divider(c).Background(p.cardBorder)

					// 界面语言
					zhLabel := tr.LanguageChinese
					enLabel := tr.LanguageEnglish
					if tr.TranslationByAI != "" {
						enLabel = enLabel + " " + tr.TranslationByAI
					}
					langChoice := zhLabel
					if i18n.Normalize(a.setLanguage) == i18n.LangEnUS {
						langChoice = enLabel
					}
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr.SettingsLanguage).FontSize(13).Bold().Grow(1).MinWidth(0)
						if ui.Select(c.Key("set-lang"), &langChoice, []string{zhLabel, enLabel}).Width(240).Changed() {
							if langChoice == enLabel {
								a.setLanguage = string(i18n.LangEnUS)
							} else {
								a.setLanguage = string(i18n.LangZhCN)
							}
							a.saveLanguageSetting()
						}
					})
				})

				// 5. 磁贴启动器
				a.launcherSettingsCardView(c)

				// 6. 日志设置
				settingsCard(c, iconFileText, tr.SettingsLogSettings, func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsEnableFileLogging).FontSize(13).Bold()
							ui.Text(c, tr.SettingsEnableFileLoggingMsg).FontSize(12).TextColor(t.TextMuted)
						})
						if ui.Switch(c.Key("set-logging"), &a.setFileLogging).Label(tr.SettingsEnableFileLogging).Changed() {
							enabled := a.setFileLogging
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
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					a.logLevelPickerView(c)

					ui.Divider(c).Background(p.cardBorder)

					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsLogFilePath).FontSize(13).Bold()
							ui.Text(c, a.setLogFilePath).FontSize(12).TextColor(t.TextMuted).Selectable()
						})
						if ui.Button(c.Key("set-open-log"), tr.SettingsOpenFileLocation).Clicked() {
							ensureDir := winutil.SamePath(filepath.Dir(a.setLogFilePath), filepath.Dir(a.setConfigFilePath))
							a.revealInExplorerAsync(a.setLogFilePath, ensureDir)
						}
					})
				})

				// 6. 关于与更新
				settingsCard(c, iconInfo, tr.SettingsAbout, func() {
					// 版本（3 秒内连续点击 5 次解锁开发者选项）
					verRow := ui.ButtonBase(c.Key("set-version-tap")).Padding(6, 8).Radius(8).
						AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer).Label(tr.SettingsVersion)
					if verRow.Hovered() {
						verRow.Background(t.SurfaceHover)
					}
					verRow.Children(func() {
						if a.appIcon != nil {
							ui.Image(c, a.appIcon).Size(24, 24).Radius(6).Shrink(0).Fit(ui.Contain)
						}
						ui.Text(c, tr.SettingsVersion).FontSize(13).Bold().Grow(1).MinWidth(0)
						pillBadge(c, version.FullVersion(), p.subtleBg, t.Text)
					})
					if verRow.Clicked() {
						a.handleVersionTap()
					}

					ui.Divider(c).Background(p.cardBorder)

					ui.Row(c).Padding(4, 8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr.SettingsBuildTime).FontSize(13).Bold().Grow(1).MinWidth(0)
						ui.Text(c, version.DisplayBuildTime()).FontSize(13).TextColor(t.TextMuted)
					})

					aboutLinkRow := func(key string, ico *ui.SVG, title, displayURL, targetURL string) {
						ui.Divider(c).Background(p.cardBorder)

						row := ui.ButtonBase(c.Key(key)).Padding(6, 8).Radius(8).
							Justify(ui.Start).AlignItems(ui.Center).Gap(10).
							Cursor(ui.CursorPointer).Label(title).Tooltip(targetURL)
						if row.Hovered() {
							row.Background(t.SurfaceHover)
						}
						row.Children(func() {
							ui.Icon(c, ico).FontSize(15).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, title).FontSize(13).Bold().Grow(1).MinWidth(0).SingleLine()
							ui.Text(c, displayURL).FontSize(12).TextColor(t.Accent).SingleLine().Shrink(0)
							ui.Icon(c, iconExternalLink).FontSize(13).TextColor(t.Accent).Shrink(0)
						})
						if row.Clicked() {
							c.OpenURLThen(targetURL, func(err error) {
								if err != nil {
									a.logAndToastError(a.tr().Error, err)
								}
							})
						}
					}

					aboutLinkRow("set-about-website", iconGlobe, tr.SettingsWebsite, "carrydock.devyi.com", version.WebsiteURL)
					aboutLinkRow("set-about-github", iconGitHub, tr.SettingsGitHub, "github.com/youzhiran/CarryDock", version.GitHubURL)

					ui.Divider(c).Background(p.cardBorder)

					ui.Row(c).Padding(4, 8).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Icon(c, iconFileText).FontSize(15).TextColor(t.TextMuted).Shrink(0)
						ui.Text(c, tr.SettingsChangelog).FontSize(13).Bold().Grow(1).MinWidth(0)
						if ui.Button(c.Key("set-changelog-current"), "").Label(tr.SettingsCurrentChangelog).Children(func() {
							ui.Icon(c, iconFileText).FontSize(14).Shrink(0)
							ui.Text(c, tr.SettingsCurrentChangelog).SingleLine()
						}).Clicked() {
							a.openChangelogModal(changelogModeCurrent)
						}
						if ui.Button(c.Key("set-changelog-latest"), "").Label(tr.SettingsLatestChangelog).Children(func() {
							ui.Icon(c, iconGlobe).FontSize(14).Shrink(0)
							ui.Text(c, tr.SettingsLatestChangelog).SingleLine()
						}).Clicked() {
							a.openChangelogModal(changelogModeLatest)
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, tr.SettingsCheckUpdateOnStartup).FontSize(13).Bold()
							ui.Text(c, tr.SettingsCheckUpdateOnStartupMsg).FontSize(12).TextColor(t.TextMuted)
						})
						if ui.Switch(c.Key("set-check-update-startup"), &a.setCheckUpdateOnStartup).Label(tr.SettingsCheckUpdateOnStartup).Changed() {
							enabled := a.setCheckUpdateOnStartup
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
						}
					})

					ui.Divider(c).Background(p.cardBorder)

					ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						if ui.Button(c.Key("set-check-update"), "").Disabled(a.updateChecking).Children(func() {
							if a.updateChecking {
								ui.Spinner(c).Size(14, 14)
							} else {
								ui.Icon(c, iconRefresh).FontSize(14)
							}
							ui.Text(c, tr.SettingsCheckUpdate).SingleLine()
						}).Clicked() {
							a.startCheckForUpdate(false, false)
						}

						if ui.Button(c.Key("set-reinstall"), "").Disabled(a.updateChecking).Children(func() {
							ui.Icon(c, iconDownload).FontSize(14)
							ui.Text(c, tr.SettingsReinstallLatest).SingleLine()
						}).Clicked() {
							a.reinstallConfirmOpen = true
						}

						if a.availableUpdate != nil {
							if ui.PrimaryButton(c.Key("set-open-update"), i18n.Fmt(tr.UpdateAvailableBtnFmt, a.availableUpdate.Version)).Clicked() {
								a.openAvailableUpdateModal()
							}
						}
					})
				})
			})
		})
	})
}

func (a *App) fontPickerView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
	resolved := a.resolvedDefaultFont()

	fallbackName := resolved
	if fallbackName == "" {
		fallbackName = tr.SettingsSystemDefaultFont
	}

	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.SettingsAppFont).FontSize(13).Bold()
			switch {
			case a.setFontFamily == "":
				desc := tr.SettingsFontDefaultDescPlain
				if resolved != "" {
					desc = i18n.Fmt(tr.SettingsFontDefaultDescFmt, resolved)
				}
				ui.Text(c, desc).FontSize(12).TextColor(t.TextMuted)
			case a.systemFontsLoaded && !a.isFontInstalled(a.setFontFamily):
				ui.Text(c, i18n.Fmt(tr.SettingsFontMissingWarnFmt, fallbackName)).
					FontSize(12).TextColor(t.Warning)
			}
		})

		chosen := a.setFontFamily
		sel := ui.SelectBase(c.Key("set-font"), &chosen)
		trigger := sel.Trigger
		trigger.Width(240).Padding(6, 12).Gap(8).Radius(t.Radius).
			Border(1, p.cardBorder).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label(tr.SettingsAppFont)
		switch {
		case trigger.Pressed():
			trigger.Background(t.SurfacePressed)
		case trigger.Hovered():
			trigger.Background(t.SurfaceHover).Border(1, p.borderStrong)
		default:
			trigger.Background(p.subtleBg)
		}

		triggerLabel := tr.SettingsSystemDefaultFont
		if a.setFontFamily == "" {
			if resolved != "" {
				triggerLabel = fmt.Sprintf("%s (%s)", tr.SettingsSystemDefaultFont, resolved)
			}
		} else {
			triggerLabel = a.setFontFamily
			if a.systemFontsLoaded && !a.isFontInstalled(a.setFontFamily) {
				triggerLabel = fmt.Sprintf("%s (%s)", a.setFontFamily, tr.SettingsFontUnavailable)
			}
		}
		trigger.Children(func() {
			ui.Text(c, triggerLabel).FontSize(13).SingleLine().Grow(1).MinWidth(0)
			ui.Icon(c, iconDown).FontSize(14).TextColor(t.TextMuted).Shrink(0)
		})

		sel.Popup(func(panel ui.Element) {
			panel.Margin(4, 0, 0, 0).Padding(4).Radius(t.Radius+2).
				Background(p.card).Border(1, p.cardBorder).
				Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.18)).
				Width(300).MaxHeight(340)

			renderFontOption := func(value, label, badge string, disabled, selected bool) {
				item := sel.Item(value).Padding(6, 10).Radius(t.Radius).
					AlignItems(ui.Center).Gap(8).Label(label)
				if badge != "" {
					item.Description(badge)
				}
				if disabled {
					item.Disabled(true)
				} else {
					item.Cursor(ui.CursorPointer)
				}
				highlighted := !disabled && item.Highlighted()
				switch {
				case highlighted:
					item.Background(t.Accent)
				case selected && !disabled:
					item.Background(p.accentTint)
				}

				fg := t.Text
				subFg := t.TextMuted
				switch {
				case disabled:
					fg = t.TextMuted
				case highlighted:
					fg = t.AccentText
					subFg = t.AccentText.Alpha(0.85)
				case selected:
					fg = t.Accent
				}

				item.Children(func() {
					txt := ui.Text(c, label).FontSize(13).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
					if selected && !disabled {
						txt.Bold()
					}
					if badge != "" {
						ui.Text(c, badge).FontSize(11).TextColor(subFg).Shrink(0)
					}
					if selected {
						ui.Icon(c, iconCheck).FontSize(13).TextColor(fg).Shrink(0)
					}
				})
			}

			ui.Scroll(c.Key("set-font-scroll")).Shrink(1).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					// 1. 自动默认（PingFang → 鸿蒙 → 微软雅黑）
					renderFontOption("", tr.SettingsSystemDefaultFont, resolved, false, a.setFontFamily == "")

					// 2. 预设字体（检测系统中是否可用，不可用时置灰禁用）
					ui.Text(c, tr.SettingsPresetFonts).FontSize(11).Bold().
						TextColor(t.TextMuted).Padding(6, 10, 2, 10)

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
						selected := strings.EqualFold(a.setFontFamily, val)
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
					if a.setFontFamily != "" && !shownKeys[strings.ToLower(a.setFontFamily)] {
						shownKeys[strings.ToLower(a.setFontFamily)] = true
						available := a.isFontInstalled(a.setFontFamily)
						badge := ""
						if !available {
							badge = tr.SettingsFontUnavailable
						}
						renderFontOption(a.setFontFamily, a.setFontFamily, badge, !available, true)
					}

					// 4. 系统已安装的其他字体
					ui.Divider(c).Margin(4, 6)
					if !a.systemFontsLoaded && a.systemFontsLoading {
						ui.Text(c, tr.SettingsFontLoading).FontSize(12).TextColor(t.TextMuted).Padding(6, 10)
					} else if len(extraFonts) > 0 {
						ui.Text(c, fmt.Sprintf("%s (%d)", tr.SettingsSystemFonts, len(extraFonts))).
							FontSize(11).Bold().TextColor(t.TextMuted).Padding(4, 10, 2, 10)
						for _, name := range extraFonts {
							renderFontOption(name, name, "", false, strings.EqualFold(a.setFontFamily, name))
						}
					}
				})
			})
		})

		if sel.Trigger.Changed() {
			a.setFontFamily = chosen
			a.fontFamily = chosen
			fn := chosen
			a.runAsync(func() {
				_ = a.settingsSvc.SaveFontFamily(fn)
			})
		}
	})
}

func (a *App) themeModePickerView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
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

	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.SettingsThemeMode).FontSize(13).Bold()
			ui.Text(c, tr.SettingsThemeModeDesc).FontSize(12).TextColor(t.TextMuted)
		})

		ui.Row(c).Padding(3).Gap(2).Radius(9).Background(p.subtleBg).
			Border(1, p.cardBorder).Shrink(0).Children(func() {
			for _, opt := range modes {
				active := a.themeMode == opt.mode
				btn := ui.ButtonBase(c.Key("set-theme-mode-"+opt.mode)).Height(28).Padding(0, 10).
					Radius(6).Center().Gap(5).Cursor(ui.CursorPointer).Label(opt.label)
				fg := t.TextMuted
				switch {
				case active:
					btn.Background(p.card).Shadow(0, 1, 2, 0, p.shadow)
					fg = t.Accent
				case btn.Hovered():
					btn.Background(t.Text.Alpha(0.06))
					fg = t.Text
				}
				btn.Children(func() {
					ui.Icon(c, opt.ico).FontSize(13).TextColor(fg).Shrink(0)
					txt := ui.Text(c, opt.label).FontSize(12).TextColor(fg).SingleLine()
					if active {
						txt.Bold()
					}
				})
				if btn.Clicked() && a.themeMode != opt.mode {
					a.themeMode = opt.mode
					a.applyNativeThemeMode()
					_ = a.settingsSvc.SaveThemeMode(opt.mode)
					logger.Info("已切换主题模式: %s", opt.mode)
				}
			}
		})
	})
}

func (a *App) logLevelPickerView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	currLevel := settings.NormalizeLogLevel(a.setLogLevel)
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

	activeHint := tr.SettingsLogLevelInfoHint
	for _, opt := range levels {
		if opt.level == currLevel {
			activeHint = opt.hint
			break
		}
	}

	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).MinWidth(200).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsLogLevel).FontSize(13).Bold()
				ui.Text(c, tr.SettingsLogLevelDesc).FontSize(12).TextColor(t.TextMuted)
			})

			ui.Row(c).Padding(3).Gap(2).Radius(9).Background(p.subtleBg).
				Border(1, p.cardBorder).Shrink(0).Children(func() {
				for _, opt := range levels {
					active := currLevel == opt.level
					btn := ui.ButtonBase(c.Key("set-log-level-"+opt.level)).Height(28).Padding(0, 10).
						Radius(6).Center().Cursor(ui.CursorPointer).Label(opt.label)
					fg := t.TextMuted
					switch {
					case active:
						btn.Background(p.card).Shadow(0, 1, 2, 0, p.shadow)
						fg = t.Accent
					case btn.Hovered():
						btn.Background(t.Text.Alpha(0.06))
						fg = t.Text
					}
					btn.Children(func() {
						txt := ui.Text(c, opt.label).FontSize(12).TextColor(fg).SingleLine()
						if active {
							txt.Bold()
						}
					})
					if btn.Clicked() && currLevel != opt.level {
						newLevel := opt.level
						a.setLogLevel = newLevel
						logger.SetLevel(newLevel)
						logger.Info("已切换日志输出级别策略: %s", strings.ToUpper(newLevel))
						lvl := newLevel
						a.runAsync(func() {
							_ = a.settingsSvc.SaveLogLevel(lvl)
							a.update(func() {
								a.toast(a.tr().Success, a.tr().SettingsLogSettingsSaved)
							})
						})
					}
				}
			})
		})

		ui.Text(c, activeHint).FontSize(11).TextColor(t.TextMuted)
	})
}

func (a *App) themeColorPickerView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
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

	activeLabel := themeColorLabel(tr, a.themeColor)
	isCustom := a.themeColor != "" && !settings.IsPresetThemeColor(a.themeColor)

	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsThemeColor).FontSize(13).Bold()
				ui.Text(c, tr.SettingsThemeColorDesc).FontSize(12).TextColor(t.TextMuted)
			})
			ui.Row(c).Padding(4, 10).Radius(999).Background(p.subtleBg).
				Border(1, p.cardBorder).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
				ui.Box(c).Size(10, 10).Radius(5).Background(t.Accent).Shrink(0)
				ui.Text(c, activeLabel).FontSize(12).TextColor(t.Text).SingleLine()
			})
		})

		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			// 跟随系统
			sysActive := a.themeColor == ""
			sysBtn := ui.ButtonBase(c.Key("set-theme-color-system")).Height(28).Padding(0, 10).
				Radius(999).Center().Gap(5).Cursor(ui.CursorPointer).Label(tr.SettingsThemeColorSystem)
			switch {
			case sysActive:
				sysBtn.Background(p.accentTint).Border(1, t.Accent.Alpha(0.5))
			case sysBtn.Hovered():
				sysBtn.Background(t.SurfaceHover).Border(1, p.borderStrong)
			default:
				sysBtn.Background(p.subtleBg).Border(1, p.cardBorder)
			}
			sysFg := t.TextMuted
			if sysActive {
				sysFg = t.Accent
			} else if sysBtn.Hovered() {
				sysFg = t.Text
			}
			sysBtn.Children(func() {
				ui.Icon(c, iconMonitor).FontSize(12).TextColor(sysFg).Shrink(0)
				txt := ui.Text(c, tr.SettingsThemeColorSystem).FontSize(12).TextColor(sysFg).SingleLine()
				if sysActive {
					txt.Bold()
				}
			})
			if sysBtn.Clicked() && a.themeColor != "" {
				a.themeColor = ""
				_ = a.settingsSvc.SaveThemeColor("")
			}

			// 预设主题色卡
			for i, hex := range settings.PresetThemeColors {
				name := hex
				if i < len(presetNames) {
					name = presetNames[i]
				}
				swatchCol := ui.Hex(hex)
				selected := strings.EqualFold(a.themeColor, hex)
				btn := ui.ButtonBase(c.Key("set-theme-color-"+hex)).Size(26, 26).Radius(13).
					Background(swatchCol).Center().Cursor(ui.CursorPointer).
					Label(name).Tooltip(fmt.Sprintf("%s (%s)", name, strings.ToUpper(hex)))
				switch {
				case selected:
					btn.Border(2, t.Text)
				case btn.Hovered():
					btn.Border(2, p.borderStrong)
				default:
					btn.Border(1, ui.RGBA(0, 0, 0, 0.12))
				}
				if selected {
					btn.Children(func() {
						ui.Icon(c, iconCheck).FontSize(13).TextColor(contrastIconColor(swatchCol))
					})
				}
				if btn.Clicked() {
					a.themeColor = hex
					a.customColorDraft = swatchCol
					_ = a.settingsSvc.SaveThemeColor(hex)
				}
			}

			// 自定义颜色选择器按钮
			customBtn := ui.ButtonBase(c.Key("set-theme-color-custom")).Height(28).Padding(0, 10).
				Radius(999).Center().Gap(6).Cursor(ui.CursorPointer).Label(tr.SettingsThemeColorCustom)
			switch {
			case isCustom || a.customColorOpen:
				customBtn.Background(p.accentTint).Border(1, t.Accent.Alpha(0.5))
			case customBtn.Hovered():
				customBtn.Background(t.SurfaceHover).Border(1, p.borderStrong)
			default:
				customBtn.Background(p.subtleBg).Border(1, p.cardBorder)
			}
			customFg := t.TextMuted
			if isCustom || a.customColorOpen {
				customFg = t.Accent
			} else if customBtn.Hovered() {
				customFg = t.Text
			}
			customBtn.Children(func() {
				dotCol := t.Accent
				if isCustom {
					dotCol = ui.Hex(a.themeColor)
				}
				ui.Box(c).Size(12, 12).Radius(6).Background(dotCol).Border(1, p.borderStrong).Shrink(0)
				label := tr.SettingsThemeColorCustom
				if isCustom {
					label = strings.ToUpper(a.themeColor)
				}
				txt := ui.Text(c, label).FontSize(12).TextColor(customFg).SingleLine()
				if isCustom {
					txt.Bold()
				}
			})
			if customBtn.Clicked() {
				if a.themeColor != "" {
					a.customColorDraft = ui.Hex(a.themeColor)
				} else {
					a.customColorDraft = t.Accent.SRGB()
				}
				a.customColorOpen = !a.customColorOpen
			}

			ui.Popover(c.Key("set-theme-color-popover"), customBtn, &a.customColorOpen, func() {
				ui.Column(c).Padding(12).Gap(8).Width(256).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
						ui.Text(c, tr.SettingsThemeColorCustom).FontSize(12).Bold()
						ui.Text(c, strings.ToUpper(formatHexColor(a.customColorDraft))).
							FontSize(12).TextColor(t.TextMuted)
					})
					if ui.ColorPicker(c.Key("set-color-picker"), &a.customColorDraft).Changed() {
						if hex := settings.NormalizeThemeColor(formatHexColor(a.customColorDraft)); hex != "" {
							a.themeColor = hex
							_ = a.settingsSvc.SaveThemeColor(hex)
						}
					}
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

func formatHexColor(col ui.Color) string {
	s := col.SRGB()
	return fmt.Sprintf("#%02x%02x%02x", s.R, s.G, s.B)
}

func contrastIconColor(col ui.Color) ui.Color {
	s := col.SRGB()
	lum := 0.299*float64(s.R) + 0.587*float64(s.G) + 0.114*float64(s.B)
	if lum > 165 {
		return ui.Hex("#111827")
	}
	return ui.Hex("#ffffff")
}

func settingsCard(c *ui.Context, ico *ui.SVG, title string, body func()) {
	t := c.Theme()
	p := paletteOf(t)
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ico != nil {
				ui.Box(c).Size(24, 24).Radius(6).Background(p.accentTint).Center().Shrink(0).Children(func() {
					ui.Icon(c, ico).FontSize(13).TextColor(t.Accent)
				})
			}
			ui.Text(c, title).FontSize(14).Bold().TextColor(t.Text)
		})
		ui.Column(c).Padding(14, 16).Gap(12).Radius(12).
			Background(p.card).Border(1, p.cardBorder).Shadow(0, 1, 4, 0, p.shadow).Children(body)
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
	if !a.devEnabled && a.versionTapCount >= 5 {
		a.devEnabled = true
		a.versionTapCount = 0
		a.firstVersionTap = time.Time{}
		a.runAsync(func() {
			_ = a.settingsSvc.SaveDeveloperOptionsEnabled(true)
		})
		a.toast(a.tr().Success, a.tr().SettingsDevUnlocked)
	}
}

func (a *App) startCheckForUpdate(forceReinstall, silent bool) {
	if a.updateChecking || a.updateDownloading || a.updateInstalling || a.updaterSvc == nil {
		return
	}
	a.updateChecking = true
	if !silent {
		a.updateFailed = false
	}

	timeout := 20 * time.Second
	if silent {
		timeout = 15 * time.Second
	}

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		hasUpdate, info, err := a.updaterSvc.CheckForUpdate(ctx, forceReinstall)
		a.update(func() {
			defer func() {
				if cb := a.onUpdateCheckDone; cb != nil {
					cb()
				}
			}()
			a.updateChecking = false
			tr := a.tr()
			if err != nil {
				if silent {
					logger.Warn("启动自动检查更新失败: %v", err)
					return
				}
				a.toast(tr.Error, err.Error())
				return
			}
			if info != nil {
				cachedCopy := *info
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

			infoCopy := *info
			if !forceReinstall {
				a.availableUpdate = &infoCopy
			}
			if silent && a.anyModalOpen() {
				a.toast(tr.UpdateAvailableTitle, i18n.Fmt(tr.UpdateNewVersionFmt, info.Version))
				return
			}

			a.updateInfo = &infoCopy
			a.updateStatus = ""
			a.updateProgress = 0
			a.updateDownloading = false
			a.updateInstalling = false
			a.updateFailed = false
			a.updateModalOpen = true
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

	a.runAsync(func() {
		assetName := filepath.Base(strings.TrimSpace(info.AssetName))
		if assetName == "" || assetName == "." || assetName == string(filepath.Separator) {
			assetName = "carrydock-update.zip"
		}
		savePath := filepath.Join(os.TempDir(), assetName)
		err := a.updaterSvc.DownloadUpdate(ctx, info.DownloadURL, savePath, func(p float64) {
			a.update(func() {
				a.updateProgress = p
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
			})
			return
		}

		a.update(func() {
			a.updateDownloading = false
			a.updateInstalling = true
			a.updateProgress = 1
			a.updateStatus = a.tr().UpdateInstalling
		})

		if err := a.updaterSvc.InstallUpdate(savePath); err != nil {
			a.update(func() {
				a.updateInstalling = false
				a.updateFailed = true
				a.updateStatus = i18n.Fmt(a.tr().UpdateFailedFmt, err.Error())
			})
		}
	})
}

func fmtPercent(p float64) string {
	return fmt.Sprintf("%.1f%%", p*100)
}

func (a *App) startHotkeyRecording() {
	a.recordingHotkey = true
	a.recordingHotkeyFocus = true
	a.recordingHotkeyHint = ""
	if a.win != nil && a.registeredHotkey != "" {
		mygo.GlobalShortcut.Unregister(a.registeredHotkey)
		a.registeredHotkey = ""
	}
}

func (a *App) stopHotkeyRecording(resync bool) {
	if !a.recordingHotkey {
		return
	}
	a.recordingHotkey = false
	a.recordingHotkeyFocus = false
	a.recordingHotkeyHint = ""
	if resync {
		a.syncGlobalHotkey()
	}
}

func (a *App) applyLauncherHotkey(raw string) {
	tr := a.tr()
	norm := settings.NormalizeLauncherHotkey(raw)
	if norm == "" {
		a.toast(tr.Error, tr.SettingsLauncherHotkeyInvalid)
		return
	}
	a.recordingHotkey = false
	a.recordingHotkeyFocus = false
	a.recordingHotkeyHint = ""
	a.setLauncherHotkey = norm
	if err := a.settingsSvc.SaveLauncherHotkey(norm); err != nil {
		a.logAndToastError(tr.Error, err)
		return
	}
	a.syncGlobalHotkey()
	if a.launcherHotkeyErr == "" {
		a.toast(tr.Success, tr.SettingsLauncherHotkeySaved)
	}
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

func (a *App) launcherSettingsCardView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	settingsCard(c, iconTiles, tr.SettingsLauncher, func() {
		// 启用全局快捷键
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsLauncherEnabled).FontSize(13).Bold()
				ui.Text(c, tr.SettingsLauncherEnabledDesc).FontSize(12).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("set-launcher-enabled"), &a.setLauncherEnabled).Label(tr.SettingsLauncherEnabled).Changed() {
				_ = a.settingsSvc.SaveLauncherEnabled(a.setLauncherEnabled)
				a.syncGlobalHotkey()
			}
		})

		ui.Divider(c).Background(p.cardBorder)

		// 全局快捷键选择与自定义按键监听
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.SettingsLauncherHotkey).FontSize(13).Bold()
					ui.Text(c, tr.SettingsLauncherHotkeyDesc).FontSize(12).TextColor(t.TextMuted)
				})
				pillBadge(c, a.setLauncherHotkey, p.accentTint, t.Accent)
			})

			isPreset := false
			for _, preset := range settings.PresetLauncherHotkeys {
				if strings.EqualFold(a.setLauncherHotkey, preset) {
					isPreset = true
					break
				}
			}

			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, preset := range settings.PresetLauncherHotkeys {
					active := !a.recordingHotkey && strings.EqualFold(a.setLauncherHotkey, preset)
					if filterChip(c, "set-hotkey-"+preset, preset, -1, active).Clicked() {
						a.applyLauncherHotkey(preset)
					}
				}

				customActive := a.recordingHotkey || (!isPreset && a.setLauncherHotkey != "")
				customLabel := tr.SettingsLauncherHotkeyCustom
				if a.recordingHotkey {
					_ = c.KeysDown()
					if mods := formatHotkeyModifiers(c.Modifiers()); len(mods) > 0 {
						customLabel = strings.Join(mods, "+") + "+..."
					} else {
						customLabel = tr.SettingsLauncherHotkeyListening
					}
				} else if !isPreset && a.setLauncherHotkey != "" {
					customLabel = tr.SettingsLauncherHotkeyCustom + " · " + a.setLauncherHotkey
				}

				customChip := ui.ButtonBase(c.Key("set-hotkey-custom")).Height(28).Padding(0, 12).Radius(999).
					Center().Gap(6).Cursor(ui.CursorPointer).Focusable().Label(customLabel)
				switch {
				case a.recordingHotkey:
					customChip.Background(p.accentTint).Border(1.5, t.Accent)
				case customActive:
					customChip.Background(p.accentTint).Border(1, t.Accent.Alpha(0.42))
				case customChip.Hovered():
					customChip.Background(t.SurfaceHover).Border(1, p.cardBorder)
				default:
					customChip.Background(p.card).Border(1, p.cardBorder)
				}
				customChip.Children(func() {
					fg := t.TextMuted
					if customActive {
						fg = t.Accent
					} else if customChip.Hovered() {
						fg = t.Text
					}
					ui.Icon(c, iconKeyboard).FontSize(13).TextColor(fg).Shrink(0)
					txt := ui.Text(c, customLabel).FontSize(12).TextColor(fg).SingleLine()
					if customActive {
						txt.Bold()
					}
				})

				justStarted := false
				if customChip.Clicked() {
					if a.recordingHotkey {
						a.stopHotkeyRecording(true)
					} else {
						a.startHotkeyRecording()
						justStarted = true
					}
				}
				if a.recordingHotkey {
					if a.recordingHotkeyFocus {
						a.recordingHotkeyFocus = false
						customChip.Focus()
					}
					customChip.HandleInput(func(ev ui.InputEvent) bool {
						if ev.Kind != ui.InputKeyDown {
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
							key = ev.PhysicalKey
						}
						tok := uiKeyToHotkeyToken(key)
						if tok == "" {
							return true
						}
						mods := formatHotkeyModifiers(ev.Mods)
						if len(mods) == 0 {
							a.recordingHotkeyHint = a.tr().SettingsLauncherHotkeyNeedMod
							return true
						}
						a.applyLauncherHotkey(strings.Join(append(mods, tok), "+"))
						return true
					})
					if !justStarted && customChip.FocusLeft() {
						a.stopHotkeyRecording(true)
					}
				}
				if justStarted {
					c.Invalidate()
				}
			})

			if a.recordingHotkey {
				hintText := tr.SettingsLauncherHotkeyRecordHint
				hintColor := t.TextMuted
				if a.recordingHotkeyHint != "" {
					hintText = a.recordingHotkeyHint
					hintColor = t.Warning
				}
				ui.Text(c, hintText).FontSize(11).TextColor(hintColor)
			}

			if a.launcherHotkeyErr != "" {
				ui.Row(c).Padding(8, 12).Radius(8).Background(p.warningTint).
					Border(1, t.Warning.Alpha(0.4)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconAlertTriangle).FontSize(14).TextColor(t.Warning).Shrink(0)
					ui.Text(c, i18n.Fmt(tr.SettingsLauncherHotkeyConflictFmt, a.setLauncherHotkey, a.launcherHotkeyErr)).
						FontSize(12).TextColor(t.Warning).Grow(1).MinWidth(0)
				})
			}
		})

		ui.Divider(c).Background(p.cardBorder)

		// 启动软件后自动隐藏
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsLauncherHideOnLaunch).FontSize(13).Bold()
				ui.Text(c, tr.SettingsLauncherHideOnLaunchDesc).FontSize(12).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("set-launcher-hide-launch"), &a.setLauncherHideOnLaunch).Label(tr.SettingsLauncherHideOnLaunch).Changed() {
				_ = a.settingsSvc.SaveLauncherHideOnLaunch(a.setLauncherHideOnLaunch)
			}
		})

		ui.Divider(c).Background(p.cardBorder)

		// 失焦后自动隐藏
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsLauncherHideOnBlur).FontSize(13).Bold()
				ui.Text(c, tr.SettingsLauncherHideOnBlurDesc).FontSize(12).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("set-launcher-hide-blur"), &a.setLauncherHideOnBlur).Label(tr.SettingsLauncherHideOnBlur).Changed() {
				_ = a.settingsSvc.SaveLauncherHideOnBlur(a.setLauncherHideOnBlur)
			}
		})

		ui.Divider(c).Background(p.cardBorder)

		// 关闭主窗口时最小化到系统托盘
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsCloseToTray).FontSize(13).Bold()
				ui.Text(c, tr.SettingsCloseToTrayDesc).FontSize(12).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("set-close-to-tray"), &a.setCloseToTray).Label(tr.SettingsCloseToTray).Changed() {
				_ = a.settingsSvc.SaveCloseToTray(a.setCloseToTray)
			}
		})

		ui.Divider(c).Background(p.cardBorder)

		// 默认分组网格列数 (6 / 8)
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.SettingsLauncherGridCols).FontSize(13).Bold()
				ui.Text(c, tr.SettingsLauncherGridColsDesc).FontSize(12).TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(6).Children(func() {
				for _, colOpt := range []int{6, 8} {
					active := launcher.NormalizeGridCols(a.setLauncherGridCols) == colOpt
					if filterChip(c, fmt.Sprintf("set-grid-cols-%d", colOpt), i18n.Fmt(tr.LauncherGridColsFmt, colOpt), -1, active).Clicked() {
						a.setLauncherGridCols = colOpt
						_ = a.settingsSvc.SaveLauncherGridCols(colOpt)
						a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
							return launcher.SetGridCols(cur, colOpt)
						})
					}
				}
			})
		})

		ui.Divider(c).Background(p.cardBorder)

		ui.Row(c).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("set-launcher-test-open"), "").Children(func() {
				ui.Icon(c, iconTiles).FontSize(14)
				ui.Text(c, tr.SettingsLauncherTestOpen).SingleLine()
			}).Clicked() {
				a.ShowFloatingLauncher()
			}
		})
	})
}
