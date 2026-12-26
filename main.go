package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"strings"

	"carrydock/internal/app"
	"carrydock/internal/i18n"
	"carrydock/internal/logger"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/storage"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/icon.png
var appIconPNG []byte

//go:embed CHANGELOG.md
var embeddedChangelog string

const singleInstanceAppName = "CarryDock"

func acquireSingleInstance(appName string) bool {
	mygo.App.SetName(appName)
	return mygo.App.RequestSingleInstanceLock()
}

func hasSilentLaunchFlag(args []string) bool {
	for _, a := range args {
		if strings.EqualFold(strings.TrimSpace(a), winutil.AutoStartSilentFlag) {
			return true
		}
	}
	return false
}

func main() {
	if !acquireSingleInstance(singleInstanceAppName) {
		return
	}
	startSilent := hasSilentLaunchFlag(os.Args[1:])

	version.SetEmbeddedChangelog(embeddedChangelog)
	settingsSvc := settings.NewService(storage.Default())
	if err := logger.ConfigureWithLevel(
		settingsSvc.GetEnableFileLogging(),
		settingsSvc.GetLogFilePath(),
		settingsSvc.GetLogLevel(),
	); err != nil {
		log.Printf("初始化文件日志失败: %v", err)
	}
	defer logger.Close()

	logger.Info(
		"CarryDock (MyGo 原生 UI) 启动: logLevel=%s, fileLogging=%v, logPath=%s, checkUpdateOnStartup=%v",
		settingsSvc.GetLogLevel(),
		settingsSvc.GetEnableFileLogging(),
		settingsSvc.GetLogFilePath(),
		settingsSvc.GetCheckUpdateOnStartup(),
	)
	go updater.CleanupLegacyFilesForCurrentApp()

	softwareSvc := software.NewService(settingsSvc)
	updaterSvc := updater.NewService()
	state := app.New(settingsSvc, softwareSvc, updaterSvc, appIconPNG)
	winStateStore := app.NewWindowStateStore(filepath.Dir(settingsSvc.ConfigFilePath()))
	state.SetWindowStateStore(winStateStore)
	mygo.App.SetWindowStateStore(winStateStore)

	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		logger.Info("检测到重复启动实例，激活已有主窗口: args=%v, workingDir=%s", args, workingDir)
		state.HandleSecondInstance()
	})

	mygo.App.WhenReady(func() {
		title := i18n.For(i18n.Normalize(settingsSvc.GetLanguage())).AppName
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         title,
			Width:         1020,
			Height:        680,
			MinWidth:      720,
			MinHeight:     520,
			StateKey:      "main",
			Hidden:        startSilent,
			TitleBarStyle: mygo.TitleBarHidden,
			Vibrancy:      mygo.VibrancySidebar,
			Content:       ui.View(state.View),
		})
		state.AttachWindow(win)
		if len(appIconPNG) > 0 {
			if err := win.SetIcon(appIconPNG); err != nil {
				logger.Warn("设置窗口任务栏图标失败: %v", err)
			}
		}
	})

	if err := mygo.App.Run(); err != nil {
		logger.Error("应用运行退出: %v", err)
		log.Fatal(err)
	}
}
