package app

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"carrydock/internal/i18n"
	"carrydock/internal/launcher"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type pageID string

const (
	pageHome     pageID = "home"
	pageLauncher pageID = "launcher"
	pageArchive  pageID = "archive"
	pageBackup   pageID = "backup"
	pageSettings pageID = "settings"
	pageDev      pageID = "dev"
)

type homeFilterMode string

const (
	homeFilterAll       homeFilterMode = "all"
	homeFilterManaged   homeFilterMode = "managed"
	homeFilterExternal  homeFilterMode = "external"
	homeFilterUnmanaged homeFilterMode = "unmanaged"
)

type archiveFilterMode string

const (
	archiveFilterAll      archiveFilterMode = "all"
	archiveFilterLinked   archiveFilterMode = "linked"
	archiveFilterUnlinked archiveFilterMode = "unlinked"
)

type swSetTabID string

const (
	swSetTabGeneral swSetTabID = "general"
	swSetTabPath    swSetTabID = "path"
	swSetTabArgs    swSetTabID = "args"
	swSetTabPresets swSetTabID = "presets"
	swSetTabEnv     swSetTabID = "env"
)

type exeMeta struct {
	loading bool
	desc    string
	version string
	icon    *ui.Bitmap
}

type altExecEntry struct {
	loading bool
	paths   []string
}

type tileDragState struct {
	active           bool
	tileID           string
	sourceGroupID    string
	accumDX          float32
	accumDY          float32
	startWinX        float32
	startWinY        float32
	tileW            float32
	tileH            float32
	targetGroupID    string
	targetCol        int
	targetRow        int
	hasTarget        bool
	mergeCandidateID string
	mergeHoverSince  time.Time
	mergeReady       bool
}

type launcherViewState struct {
	searchQuery        string
	focusSearch        bool
	selectedID         string
	hasPendingNavDir   bool
	pendingNavDir      launcher.Direction
	scrollState        ui.ScrollState
	drag               tileDragState
	groupGridRects     map[string]ui.Rect
	tileRects          map[string]ui.Rect
	editingGroupID     string
	editingGroupText   string
	focusGroupEdit     bool
	expandedFolderID   string
	editingFolderTitle bool
	folderTitleDraft   string
}

// App 持有 CarryDock 原生 UI 的全部应用状态与核心服务引用。
type App struct {
	win         *mygo.Window
	appIcon     *ui.Bitmap
	appIconPNG  []byte
	settingsSvc *settings.Service
	softwareSvc *software.Service
	launcherSvc *launcher.Service
	updaterSvc  *updater.Service

	// 全局外观与导航状态
	lang               i18n.Lang
	themeMode          string
	themeColor         string
	customColorOpen    bool
	customColorDraft   ui.Color
	fontFamily         string
	systemFontsLoading bool
	systemFontsLoaded  bool
	systemFonts        []string          // 过滤并排序后的系统可用字体名列表
	installedFontMap   map[string]string // 小写字体名 -> 系统原始规范名（未过滤，用于准确检测可用性）
	devEnabled         bool
	page               pageID
	sidebarOpen        bool

	// 待发出的 Toast 队列（由后台任务安全入队，在 View 帧中派发）
	pendingToasts []ui.Toast

	// 主页状态
	managed           []model.Software
	unmanaged         []model.Software
	homeLoading       bool
	homeNotConfigured bool
	useGrid           bool
	reorderMode       bool
	searchQuery       string
	homeFilter        homeFilterMode
	homeExternalRoot  string
	homeFocusSearch   bool
	homeBatchMode     bool
	homeBatchSelected map[string]bool
	homeListState     ui.ListState
	homeScrollState   ui.ScrollState

	// 可执行文件元数据与备选程序异步缓存（按小写路径索引）
	exeCache map[string]*exeMeta
	altCache map[string]*altExecEntry

	// 归档管理与备份文件状态
	archives             []model.Software
	backups              []model.Software
	linkedPaths          map[string]bool
	linkedSoftware       map[string]model.Software
	archiveLoading       bool
	archiveNotConfigured bool
	archiveSearch        string
	archiveFilter        archiveFilterMode
	archiveFocusFind     bool
	archiveScrollState   ui.ScrollState
	backupSearch         string
	backupFilter         archiveFilterMode
	backupFocusFind      bool
	backupScrollState    ui.ScrollState

	// 设置页表单状态
	setUseRelativePaths     bool
	setInstallPath          string
	setSavedInstallPath     string
	setArchivePath          string
	setSavedArchivePath     string
	setConfigFilePath       string
	setRemoveNested         bool
	setSavedRemoveNested    bool
	setMaxDepth             int
	setSavedMaxDepth        int
	setExts                 []string
	setSavedExts            []string
	setFontFamily           string
	setLanguage             string
	setSavedLanguage        string
	setFileLogging          bool
	setLogFilePath          string
	setLogLevel             string
	setCheckUpdateOnStartup bool
	setScrollState          ui.ScrollState

	// 5 连击版本解锁开发者选项
	versionTapCount int
	firstVersionTap time.Time

	// 切换页面时未保存设置提醒
	unsavedModalOpen bool
	pendingNavPage   pageID

	// 开发者选项图标测试状态
	devIconModalOpen bool
	devIconPath      string
	devIconDesc      string
	devIconVersion   string
	devIconBmp       *ui.Bitmap

	// 全局进度与消息弹窗
	busyOpen       bool
	busyMsg        string
	infoModalOpen  bool
	infoModalTitle string
	infoModalBody  string

	// 选择可执行文件弹窗（添加 / 重新托管 / 更改主程序）
	selectExeOpen     bool
	selectExeMode     string // "add" | "rehost" | "change"
	selectExePending  *software.PendingAddition
	selectExeTargetID string
	selectExePaths    []string
	selectExeChoice   string

	// 重复冲突弹窗
	dupModalOpen          bool
	dupInfo               *software.DuplicateInfo
	dupRename             string
	dupFromArchiveManager bool

	// 删除确认弹窗
	deleteModalOpen    bool
	deleteTarget       model.Software
	deleteInstallDir   bool
	deleteArchive      bool
	deleteIsArchiveMgr bool
	deleteIsBackup     bool

	// 修改软件文件夹弹窗
	renameModalOpen bool
	renameTarget    model.Software
	renameInput     string

	// 软件设置弹窗（常规管理 / 系统用户 Path / 启动参数 / 快捷启动预设 / 环境变量）
	swSettingsModalOpen bool
	swSetTab            swSetTabID
	swSetTarget         model.Software
	swSetExecChoices    []string
	swSetMainExeChoice  string
	swSetRenameInput    string
	swSetRenameError    string
	swSetRenameBusy     bool
	swSetArgs           string
	swSetArgsExe        string
	swSetAltArgs        map[string]string
	swSetEnvText        string
	swSetEnvError       string
	swSetPresets        []model.LaunchPreset
	swSetPresetEditID   string
	swSetPresetName     string
	swSetPresetArgs     string
	swSetPresetExe      string
	swSetPresetError    string
	swSetPresetSeq      uint64
	swSetPathCandidates []string
	swSetPathChecked    map[string]bool
	swSetPathInSystem   map[string]bool
	swSetPathLoading    bool
	swSetPathBusy       bool

	// 查看程序帮助弹窗（--help）
	helpModalOpen          bool
	helpReturnToSwSettings bool
	helpTarget             model.Software
	helpExecChoices        []string
	helpSelectedExe        string
	helpArgs               string
	helpLoading            bool
	helpCmdDisplay         string
	helpOutput             string
	helpErr                string
	helpExitCode           int
	helpTimedOut           bool
	helpCanceled           bool
	helpTruncated          bool
	helpDuration           time.Duration
	helpRunSeq             uint64
	helpCancel             context.CancelFunc
	helpScrollState        ui.ScrollState
	helpRunner             func(context.Context, string, string, winutil.HelpCommandOptions) winutil.HelpCommandResult
	launchFunc             func(exePath, fallbackWorkDir string, opts winutil.LaunchOptions) error
	clipboardWriter        func(string)

	// 批量扫描与统一关联弹窗
	scanConfirmOpen   bool
	scanCreateBackup  bool
	scanBackupDirText string
	scanProgressOpen  bool
	scanDone          int
	scanTotal         int
	scanCurrent       string
	assocModalOpen    bool
	assocSuggestions  []software.ArchiveAssociationSuggestion
	assocEnabled      map[string]bool
	assocSelected     map[string]string
	assocCreateBackup bool
	assocSummaryText  string

	// 归档管理：手动关联与创建备份弹窗
	linkModalOpen       bool
	linkTarget          model.Software
	linkIsBackup        bool
	linkCurrentlyLinked bool
	linkManaged         []model.Software
	linkSelectedName    string
	linkNameToID        map[string]string

	backupModalOpen    bool
	backupManaged      []model.Software
	backupSelectedName string
	backupNameToID     map[string]string

	// 设置页：扩展名编辑弹窗
	extModalOpen bool
	extDraft     map[string]bool
	extCustom    string
	extError     string

	// 更新与重装弹窗
	startupUpdateChecked bool
	availableUpdate      *updater.ReleaseInfo
	updateChecking       bool
	updateModalOpen      bool
	updateInfo           *updater.ReleaseInfo
	updateStatus         string
	updateProgress       float64
	updateDownloading    bool
	updateInstalling     bool
	updateFailed         bool
	updateCancel         context.CancelFunc
	reinstallConfirmOpen bool
	onUpdateCheckDone    func()

	// 更新日志弹窗与 Markdown 渲染状态
	latestReleaseCache          *updater.ReleaseInfo
	mdCacheSrc                  string
	mdCacheBlocks               []mdBlock
	changelogModalOpen          bool
	changelogMode               changelogMode
	changelogCurrentLoading     bool
	changelogCurrentFetched     bool
	changelogCurrentVer         string
	changelogCurrentDate        string
	changelogCurrentBody        string
	changelogCurrentURL         string
	changelogCurrentFallback    bool
	changelogCurrentFallbackVer string
	changelogCurrentErr         string
	changelogLatestLoading      bool
	changelogLatestErr          string

	// 类磁贴启动器与系统托盘/悬浮窗口状态
	launcherLayout        launcher.Layout
	launcherPage          launcherViewState
	launcherOverlay       launcherViewState
	tray                  *mygo.Tray
	launcherWin           *mygo.Window
	launcherVisible       bool
	launcherLastBlurAt    time.Time
	launcherOverlayPinned bool
	registeredHotkey      string
	launcherHotkeyErr     string
	quitting              bool
	pendingShowMain       bool

	// 设置页：启动器选项草稿状态
	setLauncherEnabled      bool
	setLauncherHotkey       string
	recordingHotkey         bool
	recordingHotkeyFocus    bool
	recordingHotkeyHint     string
	setLauncherHideOnLaunch bool
	setLauncherHideOnBlur   bool
	setCloseToTray          bool
	setLauncherGridCols     int

	// 外部文件夹扫描预览弹窗状态
	extFolderModalOpen bool
	extFolderRoot      string
	extFolderLoading   bool
	extFolderError     string
	extFolderMode      software.ExternalScanMode
	extFolderDepth     int
	extFolderResult    *software.ExternalScanResult
	extFolderChecked   map[string]bool
	extFolderExeChoice map[string]string
	extFolderSearch    string
	extFolderPlacement launcher.BatchPlacementMode
	extFolderGroupName string
	extFolderScroll    ui.ScrollState
	extFolderScanSeq   uint64

	// 启动器分组、磁贴自定义与隐藏管理弹窗
	launcherGroupModalOpen       bool
	launcherGroupModalOverlay    bool
	launcherGroupEditID          string
	launcherGroupNameInput       string
	launcherGroupNameErr         string
	launcherTileModalOpen        bool
	launcherTileModalOverlay     bool
	launcherTileEditSwID         string
	launcherTileDraftSize        launcher.TileSize
	launcherTileDraftColor       string
	launcherTileDraftLabel       string
	launcherTileColorPopoverOpen bool
	launcherTileColorDraft       ui.Color
	launcherHiddenModalOpen      bool
	launcherHiddenModalOverlay   bool
	launcherBatchMode            bool
	launcherBatchSelected        map[string]bool

	// 批量删除与批量新建分组弹窗
	batchDeleteModalOpen   bool
	batchDeleteItems       []model.Software
	batchDeleteInstallDir  bool
	batchDeleteArchive     bool
	batchNewGroupModalOpen bool
	batchNewGroupTarget    string
	batchNewGroupIDs       []string
	batchNewGroupName      string
	batchNewGroupErr       string

	// 后台异步任务与启动器布局串行持久化状态
	bgWG                sync.WaitGroup
	launcherSaveMu      sync.Mutex
	launcherSavePending *launcher.Layout
	launcherSaveRunning bool
}

// New 创建并初始化 CarryDock 应用状态。
func New(settingsSvc *settings.Service, softwareSvc *software.Service, updaterSvc *updater.Service, iconPNG []byte) *App {
	var appBmp *ui.Bitmap
	if len(iconPNG) > 0 {
		appBmp, _ = ui.DecodeBitmap(iconPNG)
	}
	launcherSvc := launcher.NewService(filepath.Dir(settingsSvc.ConfigFilePath()))
	loadedLayout, err := launcherSvc.Load()
	if err != nil {
		logger.Warn("加载启动器布局失败: %v", err)
	}
	a := &App{
		appIcon:          appBmp,
		appIconPNG:       iconPNG,
		settingsSvc:      settingsSvc,
		softwareSvc:      softwareSvc,
		launcherSvc:      launcherSvc,
		updaterSvc:       updaterSvc,
		launcherLayout:   loadedLayout,
		page:             pageHome,
		sidebarOpen:      true,
		installedFontMap: make(map[string]string),
		exeCache:         make(map[string]*exeMeta),
		altCache:         make(map[string]*altExecEntry),
		linkedPaths:      make(map[string]bool),
		linkedSoftware:   make(map[string]model.Software),
		extDraft:         make(map[string]bool),
	}
	a.loadSettingsSnapshot()
	return a
}

// AttachWindow 绑定主窗口并在启动时加载主页数据与系统字体。
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	a.applyNativeThemeMode()
	a.syncWindowTitle()
	a.loadSystemFontsAsync()
	a.reloadHome()
	a.reloadArchives()
	a.checkUpdateOnStartupIfEnabled()
	a.setupSystemIntegration()
	if a.pendingShowMain {
		a.ShowMainWindow()
	}
}

func (a *App) checkUpdateOnStartupIfEnabled() {
	if a.startupUpdateChecked || !a.setCheckUpdateOnStartup || a.updaterSvc == nil {
		return
	}
	a.startupUpdateChecked = true
	logger.Info("已启用启动检查更新，开始后台静默检查")
	a.startCheckForUpdate(false, true)
}

func (a *App) openAvailableUpdateModal() {
	if a.availableUpdate == nil {
		return
	}
	if !a.updateDownloading && !a.updateInstalling {
		infoCopy := *a.availableUpdate
		a.updateInfo = &infoCopy
		a.updateStatus = ""
		a.updateProgress = 0
		a.updateFailed = false
	}
	a.updateModalOpen = true
}

func (a *App) loadSystemFontsAsync() {
	if a.systemFontsLoaded || a.systemFontsLoading || a.win == nil {
		return
	}
	a.systemFontsLoading = true
	a.runAsync(func() {
		families := ui.FontFamilies()
		names := make([]string, 0, len(families))
		for _, f := range families {
			names = append(names, f.Name)
		}
		a.update(func() {
			a.applyInstalledFonts(names)
		})
	})
}

// applyInstalledFonts 写入已安装系统字体索引并生成过滤后的候选列表。
func (a *App) applyInstalledFonts(rawNames []string) {
	installed := make(map[string]string, len(rawNames))
	for _, raw := range rawNames {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := installed[key]; !exists {
			installed[key] = name
		}
	}
	a.installedFontMap = installed
	a.systemFonts = settings.FilterSystemFonts(rawNames)
	a.systemFontsLoaded = true
	a.systemFontsLoading = false

	// 若已保存字体与系统规范名存在大小写差异，在内存中规整为规范名以便选择器精确匹配
	if a.setFontFamily != "" {
		if canonical, ok := a.installedFontMap[strings.ToLower(strings.TrimSpace(a.setFontFamily))]; ok {
			a.setFontFamily = canonical
			a.fontFamily = canonical
		}
	}
}

func (a *App) isFontInstalled(name string) bool {
	if !a.systemFontsLoaded {
		return true
	}
	_, ok := a.installedFontMap[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func (a *App) resolvedDefaultFont() string {
	if !a.systemFontsLoaded {
		return ""
	}
	for _, cand := range settings.DefaultFontPriority {
		if canonical, ok := a.installedFontMap[strings.ToLower(cand)]; ok {
			return canonical
		}
	}
	return ""
}

func (a *App) tr() i18n.Strings {
	return i18n.For(a.lang)
}

func (a *App) syncWindowTitle() {
	tr := a.tr()
	if a.win != nil {
		a.win.SetTitle(tr.AppName)
	}
	if a.launcherWin != nil {
		a.launcherWin.SetTitle(tr.LauncherWindowTitle)
	}
	a.rebuildTrayMenu()
}

func (a *App) applyNativeThemeMode() {
	if a.win == nil {
		return
	}
	src := mygo.ThemeSystem
	switch a.themeMode {
	case settings.ThemeModeLight:
		src = mygo.ThemeLight
	case settings.ThemeModeDark:
		src = mygo.ThemeDark
	}
	mygo.Theme.SetSource(src)
	a.win.SetWindowButtonsTheme(src)
	if a.launcherWin != nil {
		a.launcherWin.SetWindowButtonsTheme(src)
		a.launcherWin.Invalidate()
	}
}

// runAsync 派生受控后台协程，便于测试与退出阶段等待所有异步任务完成。
func (a *App) runAsync(fn func()) {
	a.bgWG.Add(1)
	go func() {
		defer a.bgWG.Done()
		fn()
	}()
}

// WaitBackground 阻塞等待所有由 App 派生的后台协程结束。
func (a *App) WaitBackground() {
	a.bgWG.Wait()
}

// update 安全地在主线程更新状态并请求重绘；在无窗口单元测试环境下直接执行。
func (a *App) update(fn func()) {
	if a.win != nil {
		a.win.Update(func() {
			fn()
			if a.launcherWin != nil {
				a.launcherWin.Invalidate()
			}
		})
		return
	}
	fn()
}

func (a *App) invalidateBothWindows() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.launcherWin != nil {
		a.launcherWin.Invalidate()
	}
}

func (a *App) toast(title, desc string) {
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		Title:       title,
		Description: desc,
		Timeout:     3500 * time.Millisecond,
	})
}

func (a *App) showInfo(title, body string) {
	a.infoModalTitle = title
	a.infoModalBody = body
	a.infoModalOpen = true
}

func (a *App) writeClipboard(text string) {
	if a.clipboardWriter != nil {
		a.clipboardWriter(text)
		return
	}
	mygo.Clipboard.WriteText(text)
}

func (a *App) requestNavigate(target pageID) {
	if target == a.page {
		return
	}
	if a.page == pageSettings && a.hasUnsavedSettings() {
		a.pendingNavPage = target
		a.unsavedModalOpen = true
		return
	}
	a.navigateNow(target)
}

func (a *App) navigateNow(target pageID) {
	a.stopHotkeyRecording(true)
	a.page = target
	a.reorderMode = false
	a.exitHomeBatchMode()
	a.exitLauncherBatchMode()
	switch target {
	case pageHome:
		a.reloadHome()
	case pageLauncher:
		if len(a.managed) == 0 && len(a.unmanaged) == 0 && !a.homeLoading {
			a.reloadHome()
		}
	case pageArchive, pageBackup:
		a.reloadArchives()
	case pageSettings:
		a.loadSettingsSnapshot()
	}
}

func (a *App) anyModalOpen() bool {
	return a.unsavedModalOpen ||
		a.devIconModalOpen ||
		a.busyOpen ||
		a.infoModalOpen ||
		a.selectExeOpen ||
		a.dupModalOpen ||
		a.deleteModalOpen ||
		a.renameModalOpen ||
		a.swSettingsModalOpen ||
		a.helpModalOpen ||
		a.scanConfirmOpen ||
		a.scanProgressOpen ||
		a.assocModalOpen ||
		a.linkModalOpen ||
		a.backupModalOpen ||
		a.extModalOpen ||
		a.updateModalOpen ||
		a.reinstallConfirmOpen ||
		a.changelogModalOpen ||
		a.launcherGroupModalOpen ||
		a.launcherTileModalOpen ||
		a.launcherHiddenModalOpen ||
		a.extFolderModalOpen ||
		a.batchDeleteModalOpen ||
		a.batchNewGroupModalOpen
}

// applyTheme 将全局主题模式、强调色与字体栈应用到当前窗口上下文。
func (a *App) applyTheme(c *ui.Context) {
	base := *c.Theme()
	switch a.themeMode {
	case settings.ThemeModeLight:
		if base.Dark {
			base = *ui.LightTheme().WithPreferences(c.Preferences())
		}
	case settings.ThemeModeDark:
		if !base.Dark {
			base = *ui.DarkTheme().WithPreferences(c.Preferences())
		}
	}
	if a.themeColor != "" {
		base = *base.WithAccent(ui.Hex(a.themeColor))
	}
	base.Radius = 8
	base.Font = settings.BuildFontStack(a.fontFamily)
	c.SetTheme(&base)
	c.SetMenuPresentation(ui.PopoverMenus)
}

// View 是 MyGo 原生 UI 主视图构建函数。
func (a *App) View(c *ui.Context) {
	// 1. 应用主题（支持用户自定义深浅色模式与强调色，并应用优先字体回退链）
	a.applyTheme(c)

	// 2. 派发后台入队的 Toast
	if len(a.pendingToasts) > 0 {
		for _, t := range a.pendingToasts {
			c.AddToast(t)
		}
		a.pendingToasts = a.pendingToasts[:0]
	}

	// 3. 全局快捷键（仅在无活跃模态弹窗且未处于快捷键录制状态时响应）
	if !a.anyModalOpen() && !a.recordingHotkey {
		if c.Shortcut(0, ui.KeyF5) || c.Shortcut(ui.Cmd, ui.KeyR) {
			switch a.page {
			case pageHome, pageLauncher:
				a.reloadHome()
			case pageArchive, pageBackup:
				a.reloadArchives()
			}
		}
		if c.Shortcut(ui.Cmd, ui.KeyB) {
			a.sidebarOpen = !a.sidebarOpen
		}
		if c.Shortcut(ui.Cmd, ui.KeyF) {
			switch a.page {
			case pageHome:
				a.homeFocusSearch = true
			case pageLauncher:
				a.launcherPage.focusSearch = true
			case pageArchive:
				a.archiveFocusFind = true
			case pageBackup:
				a.backupFocusFind = true
			}
		}
		if c.Shortcut(ui.Cmd, ui.Key1) {
			a.requestNavigate(pageHome)
		} else if c.Shortcut(ui.Cmd, ui.Key2) {
			a.requestNavigate(pageArchive)
		} else if c.Shortcut(ui.Cmd, ui.Key3) {
			a.requestNavigate(pageBackup)
		} else if c.Shortcut(ui.Cmd, ui.Key4) {
			a.requestNavigate(pageSettings)
		} else if c.Shortcut(ui.Cmd, ui.Key5) || c.Shortcut(ui.Cmd, ui.KeyL) {
			a.requestNavigate(pageLauncher)
		}
		if c.Shortcut(ui.Cmd, ui.KeyN) && a.page == pageHome && !a.reorderMode && !a.homeBatchMode {
			a.startAddSoftwarePicker()
		}
		if c.Shortcut(0, ui.KeyEscape) {
			if a.page == pageHome && a.homeBatchMode {
				a.exitHomeBatchMode()
			} else if a.page == pageLauncher && a.launcherBatchMode && a.launcherPage.editingGroupID == "" {
				a.exitLauncherBatchMode()
			}
		}
	}

	t := c.Theme()
	p := paletteOf(t)
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}

	ui.Column(c).Fill().Children(func() {
		a.titleBarView(c)

		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			a.sidebarView(c)

			// 主内容卡片容器：在 Mica 材质上呈现 Windows 11 风格圆角分层工作区
			content := ui.Column(c).Grow(1).Background(p.canvas).
				BorderWidth(1, 0, 0, 1).BorderColor(p.cardBorder)
			if c.Vibrancy() {
				content.Radius(10)
			}
			content.Children(func() {
				switch a.page {
				case pageHome:
					a.homeView(c)
				case pageLauncher:
					a.launcherPageView(c)
				case pageArchive:
					a.archiveView(c)
				case pageBackup:
					a.backupView(c)
				case pageSettings:
					a.settingsView(c)
				case pageDev:
					a.devView(c)
				}
			})
		})
	})

	// 4. 渲染所有活跃的模态弹窗
	a.modalsView(c)
}

func (a *App) titleBarView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()
	bar := c.TitleBar()
	h := max(bar.Height, 40)

	row := ui.Row(c).Height(h).Padding(0, bar.Right+12, 0, bar.Left+12).
		AlignItems(ui.Center).Gap(8).DragWindow()
	if !c.Vibrancy() {
		row.Background(p.sidebarBg)
	}
	row.Children(func() {
		toggleTooltip := tr.NavToggleTooltip
		if !a.sidebarOpen {
			toggleTooltip = tr.NavExpandTooltip
		}
		toggleBtn := ui.ButtonBase(c.Key("nav-toggle")).Size(30, 28).Radius(6).Center().
			Label(toggleTooltip).Tooltip(toggleTooltip)
		toggleColor := applyHoverIconStyle(toggleBtn, t, false, false, nil)
		toggleBtn.Children(func() {
			ui.Icon(c, iconPanelLeft).FontSize(15).TextColor(toggleColor)
		})
		if toggleBtn.Clicked() {
			a.sidebarOpen = !a.sidebarOpen
		}

		if a.appIcon != nil {
			ui.Image(c, a.appIcon).Size(20, 20).Shrink(0).Fit(ui.Contain)
		}
		ui.Text(c, tr.AppName).FontSize(13).Bold().SingleLine()
		ui.Spacer(c)

		launcherTip := tr.LauncherPopoutTooltip
		if a.setLauncherEnabled && a.setLauncherHotkey != "" {
			launcherTip = launcherTip + " (" + a.setLauncherHotkey + ")"
		}
		popBtn := ui.ButtonBase(c.Key("btn-titlebar-launcher")).Size(30, 28).Radius(6).Center().
			Label(launcherTip).Tooltip(launcherTip)
		popColor := applyHoverIconStyle(popBtn, t, false, false, nil)
		popBtn.Children(func() {
			ui.Icon(c, iconTiles).FontSize(15).TextColor(popColor)
		})
		if popBtn.Clicked() {
			a.ShowFloatingLauncher()
		}
	})
}

func (a *App) sidebarView(c *ui.Context) {
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	w := float32(204)
	if !a.sidebarOpen {
		w = 56
	}
	side := ui.Column(c).Width(w).Padding(8, 8).Gap(4)
	if !c.Vibrancy() {
		side.Background(p.sidebarBg)
	}
	side.Children(func() {
		a.navButton(c, pageHome, iconHome, tr.NavHome, len(a.managed)+len(a.unmanaged), false)
		a.navButton(c, pageLauncher, iconTiles, tr.NavLauncher, launcher.CountVisibleTiles(a.reconciledLauncherLayout()), false)
		a.navButton(c, pageArchive, iconArchive, tr.NavArchive, len(a.archives), false)
		a.navButton(c, pageBackup, iconRestore, tr.NavBackup, len(a.backups), false)

		ui.Spacer(c)

		if a.devEnabled {
			a.navButton(c, pageDev, iconCode, tr.NavDeveloperOptions, -1, false)
		}
		a.navButton(c, pageSettings, iconSettings, tr.NavSettings, -1, a.hasUnsavedSettings())

		if a.sidebarOpen {
			ui.Row(c).Padding(6, 12, 2, 12).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, version.Version).FontSize(11).TextColor(t.TextMuted.Alpha(0.75)).SingleLine()
				if a.availableUpdate != nil {
					ui.Spacer(c)
					badge := ui.ButtonBase(c.Key("sidebar-update-badge")).Padding(2, 7).Radius(999).
						Background(p.accentTint).Cursor(ui.CursorPointer).
						Label(tr.UpdateAvailableBadge).
						Tooltip(i18n.Fmt(tr.UpdateNewVersionFmt, a.availableUpdate.Version))
					if badge.Hovered() {
						badge.Background(t.Accent.Alpha(0.22))
					}
					badge.Children(func() {
						ui.Text(c, tr.UpdateAvailableBadge).FontSize(10).Bold().TextColor(t.Accent).SingleLine()
					})
					if badge.Clicked() {
						a.openAvailableUpdateModal()
					}
				}
			})
		} else if a.availableUpdate != nil {
			accent := t.Accent
			ui.Row(c).Center().Children(func() {
				if iconButton(c, "sidebar-update-icon", iconDownload,
					i18n.Fmt(tr.UpdateNewVersionFmt, a.availableUpdate.Version), false, false, &accent).Clicked() {
					a.openAvailableUpdateModal()
				}
			})
		}
	})
}

func (a *App) navButton(c *ui.Context, id pageID, ico *ui.SVG, label string, badgeCount int, showDot bool) {
	t := c.Theme()
	p := paletteOf(t)
	active := a.page == id

	btn := ui.ButtonBase(c.Key("nav-" + string(id))).Height(38).Radius(8).
		AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer).Label(label)
	if a.sidebarOpen {
		// ButtonBase 默认设置 Justify(Center)，展开侧边栏时显式重置为左对齐
		btn.Justify(ui.Start).Padding(0, 12)
	} else {
		btn.Center().Tooltip(label)
	}

	switch {
	case active:
		btn.Background(p.accentTint)
		accent := t.Accent
		btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			// 左侧 3px 圆角指示条，通过叠加绘制保证图标与文字 X 坐标不发生偏移
			barH := float32(16)
			painter.Fill(ui.Rect{
				X: r.X + 2,
				Y: r.Y + (r.H-barH)/2,
				W: 3,
				H: barH,
			}, accent, 1.5)
		})
	case btn.Hovered():
		btn.Background(t.SurfaceHover)
	}

	btn.Children(func() {
		iconColor := t.TextMuted
		textColor := t.Text
		if active {
			iconColor = t.Accent
			textColor = t.Accent
		}
		ui.Icon(c, ico).FontSize(17).TextColor(iconColor).Shrink(0)
		if a.sidebarOpen {
			txt := ui.Text(c, label).FontSize(13).TextColor(textColor).SingleLine().Grow(1).MinWidth(0)
			if active {
				txt.Bold()
			}
			switch {
			case showDot:
				ui.Box(c).Size(7, 7).Radius(99).Background(t.Warning).Shrink(0)
			case badgeCount > 0:
				bg := p.subtleBg
				fg := t.TextMuted
				if active {
					bg = t.Accent.Alpha(0.18)
					fg = t.Accent
				}
				ui.Row(c).Padding(1, 7).Radius(999).Background(bg).Center().Shrink(0).Children(func() {
					ui.Text(c, strconv.Itoa(badgeCount)).FontSize(11).TextColor(fg).SingleLine()
				})
			}
		}
	})
	if btn.Clicked() {
		a.requestNavigate(id)
	}
}

// ensureExeMeta 异步提取并缓存指定可执行文件的图标、FileDescription 和原生版本号。
func (a *App) ensureExeMeta(exePath string) *exeMeta {
	if exePath == "" {
		return nil
	}
	key := strings.ToLower(filepath.Clean(exePath))
	if m, ok := a.exeCache[key]; ok {
		return m
	}
	m := &exeMeta{loading: true}
	a.exeCache[key] = m

	p, cacheKey := exePath, key
	hasWindow := a.win != nil
	a.runAsync(func() {
		metaInfo := winutil.GetFileMetadata(p)
		var pngBytes []byte
		if b, err := winutil.ExtractIconPNG(p, 64); err == nil && len(b) > 0 {
			pngBytes = b
		} else if hasWindow {
			if b, err := mygo.Shell.FileIcon(p, 64); err == nil && len(b) > 0 {
				pngBytes = b
			}
		}
		var bmp *ui.Bitmap
		if len(pngBytes) > 0 {
			bmp, _ = ui.DecodeBitmap(pngBytes)
		}
		logger.Debug("提取可执行文件元数据完成: %s (说明=%q, 版本=%q, 图标=%v)", p, metaInfo.Description, metaInfo.Version, bmp != nil)
		a.update(func() {
			entry, ok := a.exeCache[cacheKey]
			if !ok {
				entry = &exeMeta{}
				a.exeCache[cacheKey] = entry
			}
			entry.loading = false
			entry.desc = metaInfo.Description
			entry.version = metaInfo.Version
			entry.icon = bmp
		})
	})

	return m
}

// ensureAltExecutables 异步扫描并缓存软件安装目录下的所有可执行文件列表。
func (a *App) ensureAltExecutables(installPath string) *altExecEntry {
	if installPath == "" {
		return nil
	}
	key := strings.ToLower(filepath.Clean(installPath))
	if e, ok := a.altCache[key]; ok {
		return e
	}
	e := &altExecEntry{loading: true}
	a.altCache[key] = e

	dir, cacheKey := installPath, key
	a.runAsync(func() {
		paths := a.softwareSvc.FindExecutablesInDirectory(dir)
		logger.Debug("扫描软件目录备选可执行程序完成: %s (共 %d 项)", dir, len(paths))
		a.update(func() {
			entry, ok := a.altCache[cacheKey]
			if !ok {
				entry = &altExecEntry{}
				a.altCache[cacheKey] = entry
			}
			entry.loading = false
			entry.paths = paths
		})
	})

	return e
}

func (a *App) clearSoftwareCaches() {
	a.exeCache = make(map[string]*exeMeta)
	a.altCache = make(map[string]*altExecEntry)
}

func (a *App) displayNameFor(sw model.Software) string {
	if strings.TrimSpace(sw.CustomName) != "" {
		return sw.CustomName
	}
	if sw.Status == model.StatusManaged && sw.ExecutablePath != "" {
		if meta := a.ensureExeMeta(sw.ExecutablePath); meta != nil && meta.desc != "" {
			return meta.desc
		}
	}
	return sw.Name
}

func (a *App) versionFor(sw model.Software) string {
	if sw.Status == model.StatusManaged && sw.InstallExists && sw.ExecutablePath != "" {
		return a.versionForPath(sw.ExecutablePath)
	}
	return ""
}

func (a *App) versionForPath(exePath string) string {
	if exePath == "" {
		return ""
	}
	if meta := a.ensureExeMeta(exePath); meta != nil {
		return meta.version
	}
	return ""
}

func formatVersionBadge(ver string) string {
	v := strings.TrimSpace(ver)
	if v == "" {
		return ""
	}
	if v[0] >= '0' && v[0] <= '9' {
		v = "v" + v
	}
	runes := []rune(v)
	if len(runes) > 24 {
		return string(runes[:23]) + "…"
	}
	return v
}

func (a *App) renderSoftwareIcon(c *ui.Context, sw model.Software, size float32) {
	t := c.Theme()
	if sw.Status == model.StatusManaged && sw.ExecutablePath != "" {
		meta := a.ensureExeMeta(sw.ExecutablePath)
		if meta != nil && meta.loading {
			ui.Box(c).Size(size, size).Shrink(0).Center().Children(func() {
				ui.Spinner(c).Size(min(size*0.6, 20), min(size*0.6, 20))
			})
			return
		}
		if meta != nil && meta.icon != nil {
			ui.Image(c, meta.icon).Size(size, size).Shrink(0).Fit(ui.Contain)
			return
		}
	}
	if sw.Status == model.StatusUnknownArchive && sw.IsBackupArchive {
		ui.Box(c).Size(size, size).Shrink(0).Center().Children(func() {
			ui.Icon(c, iconArchive).FontSize(size * 0.72).TextColor(t.Accent)
		})
		return
	}
	ui.Box(c).Size(size, size).Shrink(0).Center().Children(func() {
		ui.Icon(c, iconAppDefault).FontSize(size * 0.72).TextColor(t.TextMuted)
	})
}

func (a *App) logAndToastError(title string, err error) {
	if err == nil {
		return
	}
	logger.Error("%s: %v", title, err)
	a.toast(title, err.Error())
}

func (a *App) openDirectoryAsync(dirPath string) {
	p := dirPath
	a.runAsync(func() {
		if err := winutil.OpenDirectory(p); err != nil {
			a.update(func() {
				a.logAndToastError(a.tr().Error, err)
			})
		}
	})
}

func (a *App) revealInExplorerAsync(filePath string, ensureParentDir bool) {
	p, ensureParent := filePath, ensureParentDir
	a.runAsync(func() {
		if ensureParent && strings.TrimSpace(p) != "" {
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
		}
		if err := winutil.RevealInExplorer(p); err != nil {
			a.update(func() {
				a.logAndToastError(a.tr().Error, err)
			})
		}
	})
}
