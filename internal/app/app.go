package app

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"carrydock/internal/catalog"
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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pageID string

const (
	pageHome     pageID = "home"
	pageLauncher pageID = "launcher"
	pageCatalog  pageID = "catalog"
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

type homeSortMode string

const (
	homeSortDefault  homeSortMode = "default"
	homeSortRecent   homeSortMode = "recent"
	homeSortFrequent homeSortMode = "frequent"
	homeSortName     homeSortMode = "name"
)

type archiveFilterMode string

const (
	archiveFilterAll      archiveFilterMode = "all"
	archiveFilterLinked   archiveFilterMode = "linked"
	archiveFilterUnlinked archiveFilterMode = "unlinked"
)

type catalogFilterMode string

const (
	catalogFilterAll       catalogFilterMode = "all"
	catalogFilterInstalled catalogFilterMode = "installed"
	catalogFilterUpdates   catalogFilterMode = "updates"
	catalogFilterPortable  catalogFilterMode = "portable"
)

type catalogSortMode string

const (
	catalogSortDefault   catalogSortMode = "default"
	catalogSortName      catalogSortMode = "name"
	catalogSortInstalled catalogSortMode = "installed"
	catalogSortCompat    catalogSortMode = "compat"
	catalogSortSizeDesc  catalogSortMode = "size_desc"
	catalogSortSizeAsc   catalogSortMode = "size_asc"
)

type swSetTabID string

const (
	swSetTabGeneral  swSetTabID = "general"
	swSetTabPath     swSetTabID = "path"
	swSetTabArgs     swSetTabID = "args"
	swSetTabPresets  swSetTabID = "presets"
	swSetTabPortable swSetTabID = "portable"
	swSetTabEnv      swSetTabID = "env"
)

type isolatedLaunchRecord struct {
	portableDir string
	launchedAt  time.Time
}

type settingsSectionID string

const (
	settingsSecGeneral    settingsSectionID = "general"
	settingsSecStorage    settingsSectionID = "storage"
	settingsSecArchive    settingsSectionID = "archive"
	settingsSecLauncher   settingsSectionID = "launcher"
	settingsSecAppearance settingsSectionID = "appearance"
	settingsSecLabs       settingsSectionID = "labs"
	settingsSecAbout      settingsSectionID = "about"
)

type exeMeta struct {
	loading bool
	desc    string
	version string
	icon    *ui.Bitmap
	rev     *ui.Signal[uint64]
}

func (m *exeMeta) signal() *ui.Signal[uint64] {
	if m.rev == nil {
		m.rev = ui.NewSignal(uint64(0))
	}
	return m.rev
}

type altExecEntry struct {
	loading bool
	paths   []string
	rev     *ui.Signal[uint64]
}

func (e *altExecEntry) signal() *ui.Signal[uint64] {
	if e.rev == nil {
		e.rev = ui.NewSignal(uint64(0))
	}
	return e.rev
}

type exeMetaResult struct {
	cacheKey string
	desc     string
	version  string
	icon     *ui.Bitmap
}

type altExecResult struct {
	cacheKey string
	paths    []string
}

type mountedTileRef struct {
	el       ui.Element
	revealed bool
}

type tileDragState struct {
	active             bool
	tileID             string
	sourceGroupID      string
	tile               launcher.TileConfig
	accumDX            float32
	accumDY            float32
	startWinX          float32
	startWinY          float32
	floatX             float32
	floatY             float32
	tileW              float32
	tileH              float32
	targetGroupID      string
	targetCol          int
	targetRow          int
	hasTarget          bool
	hasPlaceholder     bool
	placeholderGroupID string
	placeholderCol     int
	placeholderRow     int
	previewPos         map[string]ui.Point
	groupRows          map[string]int
	mergeCandidateID   string
	mergeHoverSince    time.Time
	mergeReady         bool
	mergeTimerCancel   func()
}

type launcherViewState struct {
	searchQuery        *ui.Signal[string]
	focusSearchSeq     *ui.Signal[uint64]
	selectedID         string
	selectedSig        *ui.Signal[string]
	selectedSel        *ui.Selector[string]
	hasPendingNavDir   bool
	pendingNavDir      launcher.Direction
	scrollState        *ui.ScrollState
	drag               tileDragState
	dragRev            *ui.Signal[uint64]
	dragActiveSig      *ui.Signal[bool]
	pointerRev         *ui.Signal[uint64]
	pointerOver        bool
	winMX              float32
	winMY              float32
	tiltTileSig        *ui.Signal[string]
	tiltTileSel        *ui.Selector[string]
	tiltTargetX        *ui.Signal[float32]
	tiltTargetY        *ui.Signal[float32]
	tiltTargetS        *ui.Signal[float32]
	mountedTiles       map[string]*mountedTileRef
	groupGridBoxes     map[string]ui.Element
	groupGridRects     map[string]ui.Rect
	tileRects          map[string]ui.Rect
	editingGroupID     string
	editingGroupText   *ui.Signal[string]
	editingFolderTitle bool
	expandedFolderID   string
	folderTitleDraft   *ui.Signal[string]
}

// App 持有 CarryDock 原生 UI 的全部应用状态与核心服务引用。
type App struct {
	win                  *mygo.Window
	windowStateStore     *PortableWindowStateStore
	windowStateSaveTimer *time.Timer
	uiCtxMu              sync.Mutex
	uiCtx                *ui.Context
	appIcon              *ui.Bitmap
	appIconPNG           []byte
	settingsSvc          *settings.Service
	softwareSvc          *software.Service
	launcherSvc          *launcher.Service
	updaterSvc           *updater.Service
	catalogSvc           *catalog.Service

	// 全局外观与导航状态（信号驱动）
	lang               *ui.Signal[i18n.Lang]
	themeMode          *ui.Signal[string]
	themeColor         *ui.Signal[string]
	customColorOpen    *ui.Signal[bool]
	customColorDraft   *ui.Signal[s.Color]
	fontFamily         *ui.Signal[string]
	systemFontsLoading bool
	systemFontsLoaded  bool
	systemFonts        []string          // 过滤并排序后的系统可用字体名列表
	installedFontMap   map[string]string // 小写字体名 -> 系统原始规范名（未过滤，用于准确检测可用性）
	devEnabled         *ui.Signal[bool]
	page               *ui.Signal[pageID]
	sidebarOpen        *ui.Signal[bool]

	// 分域响应式刷新信号
	toastSeq    *ui.Signal[uint64]
	homeRev     *ui.Signal[uint64]
	archiveRev  *ui.Signal[uint64]
	catalogRev  *ui.Signal[uint64]
	settingsRev *ui.Signal[uint64]
	launcherRev *ui.Signal[uint64]
	metaRev     *ui.Signal[uint64]
	updateRev   *ui.Signal[uint64]
	modalRev    *ui.Signal[uint64]

	// 待发出的 Toast 队列（由后台任务安全入队，由 View 中的 Effect 派发）
	pendingToasts []ui.Toast

	// 主页状态
	managed            []model.Software
	unmanaged          []model.Software
	homeLoaded         bool
	homeLoading        bool
	homeNotConfigured  bool
	useGrid            bool
	reorderMode        bool
	searchQuery        *ui.Signal[string]
	homeFilter         homeFilterMode
	homeSort           homeSortMode
	homeTagFilter      string
	homeExternalRoot   string
	homeFocusSearchSeq *ui.Signal[uint64]
	homeBatchMode      bool
	homeBatchSelected  map[string]bool
	homeBatchSelRev    *ui.Signal[uint64]
	homeScrollState    *ui.ScrollState

	// 可执行文件元数据与备选程序异步缓存（按小写路径索引）
	exeCache           map[string]*exeMeta
	altCache           map[string]*altExecEntry
	metaSem            chan struct{}
	altSem             chan struct{}
	metaFlushMu        sync.Mutex
	metaFlushScheduled bool
	pendingExeResults  []exeMetaResult
	pendingAltResults  []altExecResult

	// 归档管理与备份文件状态
	archives             []model.Software
	backups              []model.Software
	linkedPaths          map[string]bool
	linkedSoftware       map[string]model.Software
	archiveLoading       bool
	archiveNotConfigured bool
	archiveSearch        *ui.Signal[string]
	archiveFilter        archiveFilterMode
	archiveFocusFindSeq  *ui.Signal[uint64]
	archiveScrollState   *ui.ScrollState
	backupSearch         *ui.Signal[string]
	backupFilter         archiveFilterMode
	backupFocusFindSeq   *ui.Signal[uint64]
	backupScrollState    *ui.ScrollState

	// 设置页表单状态
	setUseRelativePaths         *ui.Signal[bool]
	setInstallPath              *ui.Signal[string]
	setSavedInstallPath         string
	setArchivePath              *ui.Signal[string]
	setSavedArchivePath         string
	setConfigFilePath           string
	setRemoveNested             *ui.Signal[bool]
	setSavedRemoveNested        bool
	setCatalogEnabled           *ui.Signal[bool]
	setRetainCatalogArchives    *ui.Signal[bool]
	setCatalogGitHubMirror      *ui.Signal[string]
	setCatalogGitHubToken       *ui.Signal[string]
	setCatalogGitHubTokenMasked *ui.Signal[bool]
	setMaxDepth                 int
	setSavedMaxDepth            int
	setExts                     []string
	setSavedExts                []string
	setFontFamily               string
	setLanguage                 string
	setSavedLanguage            string
	setFileLogging              *ui.Signal[bool]
	setLogFilePath              string
	setLogLevel                 string
	logLevelSaveMu              sync.Mutex
	logLevelSaveSeq             atomic.Uint64
	setCheckUpdateOnStartup     *ui.Signal[bool]
	setCheckPrerelease          *ui.Signal[bool]
	settingsSection             *ui.Signal[settingsSectionID]
	settingsPrevPage            pageID
	setScrollState              *ui.ScrollState

	// 5 连击版本解锁开发者选项
	versionTapCount int
	firstVersionTap time.Time

	// 切换页面时未保存设置提醒
	unsavedModalOpen *ui.Signal[bool]
	pendingNavPage   pageID

	// 开发者选项图标测试状态
	devIconModalOpen *ui.Signal[bool]
	devIconPath      string
	devIconDesc      string
	devIconVersion   string
	devIconBmp       *ui.Bitmap

	// 全局进度与消息弹窗
	busyOpen       *ui.Signal[bool]
	busyMsg        string
	infoModalOpen  *ui.Signal[bool]
	infoModalTitle string
	infoModalBody  string

	// 选择可执行文件弹窗（添加 / 重新托管 / 更改主程序）
	selectExeOpen     *ui.Signal[bool]
	selectExeMode     string // "add" | "rehost" | "change"
	selectExePending  *software.PendingAddition
	selectExeTargetID string
	selectExePaths    []string
	selectExeChoice   string

	// 重复冲突弹窗
	dupModalOpen          *ui.Signal[bool]
	dupInfo               *software.DuplicateInfo
	dupRename             *ui.Signal[string]
	dupFromArchiveManager bool

	// 删除确认弹窗
	deleteModalOpen    *ui.Signal[bool]
	deleteTarget       model.Software
	deleteInstallDir   *ui.Signal[bool]
	deleteArchive      *ui.Signal[bool]
	deletePortableData *ui.Signal[bool]
	deleteIsArchiveMgr bool
	deleteIsBackup     bool

	// 修改软件文件夹弹窗
	renameModalOpen *ui.Signal[bool]
	renameTarget    model.Software
	renameInput     *ui.Signal[string]

	// 软件设置弹窗（常规管理 / 系统用户 Path / 启动参数 / 快捷启动预设 / 环境变量）
	swSettingsModalOpen  *ui.Signal[bool]
	swSetUnsavedOpen     *ui.Signal[bool]
	swSetAllowClose      bool
	swSetSaving          bool
	swSetTab             swSetTabID
	swSetTarget          model.Software
	swSetExecChoices     []string
	swSetMainExeChoice   string
	swSetInitRename      string
	swSetInitEnvText     string
	swSetRenameInput     *ui.Signal[string]
	swSetRenameError     string
	swSetRenameBusy      bool
	swSetArgs            *ui.Signal[string]
	swSetArgsExe         string
	swSetAltArgs         map[string]string
	swSetEnvText         *ui.Signal[string]
	swSetEnvError        string
	swSetPortableData    *ui.Signal[bool]
	swSetPortableDataDir *ui.Signal[string]
	swSetRunAsAdmin      *ui.Signal[bool]
	swSetWorkDir         *ui.Signal[string]
	swSetIconPath        *ui.Signal[string]
	swSetTags            *ui.Signal[string]
	swSetNotes           *ui.Signal[string]
	swSetRunningProcs    []winutil.RunningProcess
	swSetProcsLoading    bool
	swSetProcsBusy       bool
	swSetProcsSeq        uint64
	swSetPresets         []model.LaunchPreset
	swSetPresetEditID    string
	swSetPresetName      *ui.Signal[string]
	swSetPresetArgs      *ui.Signal[string]
	swSetPresetExe       string
	swSetPresetError     string
	swSetPresetSeq       uint64
	swSetPathCandidates  []string
	swSetPathRecommended map[string]bool
	swSetPathChecked     map[string]bool
	swSetPathInSystem    map[string]bool
	swSetPathLoading     bool
	swSetPathBusy        bool

	// 查看程序帮助弹窗（--help）
	helpModalOpen          *ui.Signal[bool]
	helpReturnToSwSettings bool
	helpTarget             model.Software
	helpExecChoices        []string
	helpSelectedExe        string
	helpArgs               *ui.Signal[string]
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
	helpScrollState        *ui.ScrollState
	helpRunner             func(context.Context, string, string, winutil.HelpCommandOptions) winutil.HelpCommandResult
	launchFunc             func(exePath, fallbackWorkDir string, opts winutil.LaunchOptions) error
	findProcsFunc          func(installDir, exePath string, matchInstallDir bool) ([]winutil.RunningProcess, error)
	killProcsFunc          func(pids []uint32, waitTimeout time.Duration) (int, []uint32, error)
	isolatedLaunches       map[string]isolatedLaunchRecord

	// 便携数据隔离启动前后台进程提醒弹窗
	portableRunningModalOpen *ui.Signal[bool]
	portableRunningSw        model.Software
	portableRunningTarget    string
	portableRunningArgs      string
	portableRunningPreset    string
	portableRunningDir       string
	portableRunningProcs     []winutil.RunningProcess
	portableRunningBusy      bool
	clipboardWriter          func(string)

	// 批量扫描与统一关联弹窗
	scanConfirmOpen   *ui.Signal[bool]
	scanCreateBackup  *ui.Signal[bool]
	scanBackupDirText string
	scanProgressOpen  *ui.Signal[bool]
	scanDone          int
	scanTotal         int
	scanCurrent       string
	assocModalOpen    *ui.Signal[bool]
	assocSuggestions  []software.ArchiveAssociationSuggestion
	assocEnabled      map[string]bool
	assocSelected     map[string]string
	assocCreateBackup *ui.Signal[bool]
	assocSummaryText  string

	// 归档管理：手动关联与创建备份弹窗
	linkModalOpen       *ui.Signal[bool]
	linkTarget          model.Software
	linkIsBackup        bool
	linkCurrentlyLinked bool
	linkManaged         []model.Software
	linkSelectedName    *ui.Signal[string]
	linkNameToID        map[string]string

	backupModalOpen    *ui.Signal[bool]
	backupManaged      []model.Software
	backupSelectedName *ui.Signal[string]
	backupNameToID     map[string]string

	// 设置页：扩展名编辑弹窗
	extModalOpen *ui.Signal[bool]
	extDraft     map[string]bool
	extCustom    *ui.Signal[string]
	extError     string

	// 更新与重装弹窗
	startupUpdateChecked bool
	availableUpdate      *updater.ReleaseInfo
	updateChecking       bool
	updateModalOpen      *ui.Signal[bool]
	updateInfo           *updater.ReleaseInfo
	updateStatus         string
	updateProgress       float64
	updateDownloading    bool
	updateInstalling     bool
	updateFailed         bool
	updateCancel         context.CancelFunc
	reinstallConfirmOpen *ui.Signal[bool]
	onUpdateCheckDone    func()

	// 更新日志弹窗与 Markdown 渲染状态
	latestReleaseCache          *updater.ReleaseInfo
	remoteReleasesCache         []updater.ReleaseInfo
	mdCache                     map[string][]mdBlock
	changelogModalOpen          *ui.Signal[bool]
	changelogMode               changelogMode
	changelogExpanded           map[string]bool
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
	launcherVisibleSig    *ui.Signal[bool]
	launcherLastBlurAt    time.Time
	launcherOverlayPinned bool
	registeredHotkey      string
	launcherHotkeyErr     string
	quitting              bool
	pendingShowMain       bool

	// 启动器 Reconcile 结果缓存（避免同帧多次深拷贝与二维网格重排）
	reconcileCacheValid        bool
	reconcileCacheHomeRev      uint64
	reconcileCacheLauncherRev  uint64
	reconcileCacheCols         int
	reconcileCacheManagedLen   int
	reconcileCacheManagedPtr   *model.Software
	reconcileCacheLayout       launcher.Layout
	reconcileCacheManagedByID  map[string]model.Software
	reconcileCacheVisibleCount int
	reconcileCachePresetApps   []model.Software

	// 设置页：启动器选项草稿状态
	setLauncherEnabled      *ui.Signal[bool]
	setLauncherHotkey       string
	recordingHotkey         bool
	recordingHotkeyFocus    bool
	recordingHotkeyHint     string
	setLauncherHideOnLaunch *ui.Signal[bool]
	setLauncherHideOnBlur   *ui.Signal[bool]
	setCloseToTray          *ui.Signal[bool]
	setAutoStart            *ui.Signal[bool]
	setAutoStartSilent      *ui.Signal[bool]
	setLauncherGridCols     int

	// 外部文件夹扫描预览弹窗状态
	extFolderModalOpen *ui.Signal[bool]
	extFolderRoot      string
	extFolderLoading   bool
	extFolderError     string
	extFolderMode      software.ExternalScanMode
	extFolderDepth     int
	extFolderResult    *software.ExternalScanResult
	extFolderChecked   map[string]bool
	extFolderExeChoice map[string]string
	extFolderSearch    *ui.Signal[string]
	extFolderPlacement launcher.BatchPlacementMode
	extFolderGroupName *ui.Signal[string]
	extFolderScroll    *ui.ScrollState
	extFolderScanSeq   uint64

	// 外部文件夹弹窗内「添加为托管」模式状态
	extFolderImportMode     extFolderImportKind
	extManagedLoading       bool
	extManagedError         string
	extManagedPreview       *software.ManagedDirectoryPreview
	extManagedName          *ui.Signal[string]
	extManagedExeChoice     string
	extManagedCreateArchive *ui.Signal[bool]
	extManagedScanSeq       uint64

	// 启动器分组、磁贴自定义与隐藏管理弹窗
	launcherGroupModalOpen       *ui.Signal[bool]
	launcherGroupModalOverlay    bool
	launcherGroupEditID          string
	launcherGroupNameInput       *ui.Signal[string]
	launcherGroupNameErr         string
	launcherTileModalOpen        *ui.Signal[bool]
	launcherTileModalOverlay     bool
	launcherTileEditSwID         string
	launcherTileDraftSize        launcher.TileSize
	launcherTileDraftColor       string
	launcherTileDraftLabel       *ui.Signal[string]
	launcherTileColorPopoverOpen *ui.Signal[bool]
	launcherTileColorDraft       *ui.Signal[s.Color]
	launcherHiddenModalOpen      *ui.Signal[bool]
	launcherHiddenModalOverlay   bool
	launcherBatchMode            bool
	launcherBatchSelected        map[string]bool
	launcherBatchSelRev          *ui.Signal[uint64]

	// 批量删除与批量新建分组弹窗
	batchDeleteModalOpen    *ui.Signal[bool]
	batchDeleteItems        []model.Software
	batchDeleteInstallDir   *ui.Signal[bool]
	batchDeleteArchive      *ui.Signal[bool]
	batchDeletePortableData *ui.Signal[bool]
	batchNewGroupModalOpen  *ui.Signal[bool]
	batchNewGroupTarget     string
	batchNewGroupIDs        []string
	batchNewGroupName       *ui.Signal[string]
	batchNewGroupErr        string

	// 刷新后软件维护与外部文件夹变更检查弹窗
	maintModalOpen       *ui.Signal[bool]
	maintReport          *software.MaintenanceReport
	maintInvalidChecked  map[string]bool
	maintInvalidAction   map[string]string
	maintRepairExeChoice map[string]string
	maintAddedChecked    map[string]bool
	maintAddedExeChoice  map[string]string
	maintTouchedRoots    map[string]bool
	maintRescanningRoots map[string]bool
	maintRescanSeq       map[string]uint64
	maintIgnoreUnchecked *ui.Signal[bool]
	maintScroll          *ui.ScrollState
	homeRefreshSeq       uint64

	// 软件库（Catalog）页面与弹窗状态
	catalogSources                   []catalog.SourceConfig
	catalogItems                     []catalog.CatalogListItem
	catalogLoading                   bool
	catalogSyncing                   bool
	catalogSyncStatus                *ui.Signal[string]
	catalogSyncCancel                context.CancelFunc
	catalogSearchIndex               []catalogSearchEntry
	catalogSearch                    *ui.Signal[string]
	catalogAppliedQuery              *ui.Signal[string]
	catalogSearchTimer               *time.Timer
	catalogFocusSearchSeq            *ui.Signal[uint64]
	catalogSourceFilter              string // "" 表示全部已启用源
	catalogCategoryFilter            string // "" 表示全部分类
	catalogSort                      catalogSortMode
	catalogFilter                    catalogFilterMode
	catalogScrollState               *ui.ScrollState
	catalogDetailModalOpen           *ui.Signal[bool]
	catalogDetailSourceID            string
	catalogDetailSourceName          string
	catalogDetailInstalled           *model.Software
	catalogDetailPkg                 *catalog.PackageManifest
	catalogDetailArch                *ui.Signal[string]
	catalogDetailCustomName          *ui.Signal[string]
	catalogDetailRetainArchive       *ui.Signal[bool]
	catalogDetailBackupBeforeUpgrade *ui.Signal[bool]
	catalogDetailIncludePre          *ui.Signal[bool]
	catalogDetailLoading             bool
	catalogDetailChecking            bool
	catalogDetailErr                 string
	catalogDetailReqSeq              uint64
	catalogDetailCancel              context.CancelFunc
	catalogDetailSize                *ui.Signal[int64]
	catalogDetailSizeProbing         *ui.Signal[bool]
	catalogDetailSizeReqSeq          uint64
	catalogDetailSizeCancel          context.CancelFunc
	catalogStandaloneChecking        bool
	catalogBundleModalOpen           *ui.Signal[bool]
	catalogBundlePending             *catalog.InstallBundle
	catalogBundlePendingLabel        string
	catalogBundleBusy                bool
	catalogInstalling                bool
	catalogInstallStatus             *ui.Signal[string]
	catalogInstallProgress           *ui.Signal[float64]
	catalogInstallCancel             context.CancelFunc
	catalogQueue                     []catalogQueueItem
	catalogQueueActive               *catalogQueueItem
	catalogQueuePaused               bool
	catalogQueueTotal                int
	catalogQueueDone                 int
	catalogQueueFailed               int
	catalogQueueErrors               []string
	catalogQueueRev                  *ui.Signal[uint64]
	catalogPrefetchMu                sync.Mutex
	catalogPrefetch                  map[string]*catalogPrefetchJob
	catalogSourcesModalOpen          *ui.Signal[bool]
	catalogEditingSourceID           string
	catalogNewSourceKind             *ui.Signal[string]
	catalogNewSourceName             *ui.Signal[string]
	catalogNewSourceLoc              *ui.Signal[string]
	catalogNewSourceBranch           *ui.Signal[string]
	catalogDropSourceModalOpen       *ui.Signal[bool]
	catalogDropDetected              *catalog.DetectedResult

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
	catalogSvc := catalog.NewService(settingsSvc, softwareSvc)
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
		catalogSvc:       catalogSvc,
		launcherLayout:   loadedLayout,
		installedFontMap: make(map[string]string),
		exeCache:         make(map[string]*exeMeta),
		altCache:         make(map[string]*altExecEntry),
		metaSem:          make(chan struct{}, 6),
		altSem:           make(chan struct{}, 3),
		linkedPaths:      make(map[string]bool),
		linkedSoftware:   make(map[string]model.Software),
		extDraft:         make(map[string]bool),
	}
	if updaterSvc != nil && settingsSvc != nil {
		updaterSvc.SetGitHubMirrorFunc(settingsSvc.GetCatalogGitHubMirror)
	}
	a.initSignals()
	a.loadSettingsSnapshot()
	return a
}

// SetWindowStateStore 注入便携窗口状态存储，用于在移动/缩放及隐藏托盘前及时持久化窗口位置。
func (a *App) SetWindowStateStore(store *PortableWindowStateStore) {
	a.windowStateStore = store
}

func (a *App) scheduleMainWindowStateSave() {
	if a.windowStateStore == nil || a.win == nil {
		return
	}
	if a.windowStateSaveTimer != nil {
		a.windowStateSaveTimer.Stop()
	}
	a.windowStateSaveTimer = time.AfterFunc(windowSaveDebounce, func() {
		a.update(func() {
			a.flushMainWindowStateNow()
		})
	})
}

func (a *App) flushMainWindowStateNow() {
	if a.windowStateStore == nil || a.win == nil || a.win.IsDestroyed() {
		return
	}
	if !a.win.IsVisible() || a.win.IsMaximized() || a.win.IsFullScreen() || a.win.IsMinimized() {
		return
	}
	a.windowStateStore.UpsertNormalBounds("main", a.win.Bounds(), safeScreenDisplays())
}

// AttachWindow 绑定主窗口并在启动时加载主页数据与系统字体。
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	ensureWindowInWorkArea(win)
	win.OnMove(a.scheduleMainWindowStateSave)
	win.OnResize(a.scheduleMainWindowStateSave)
	a.applyNativeThemeMode()
	a.syncWindowTitle()
	a.loadSystemFontsAsync()
	a.reloadHome()
	a.reloadArchives()
	if a.setCatalogEnabled.Peek() {
		a.reloadCatalog()
	}
	a.checkUpdateOnStartupIfEnabled()
	a.setupSystemIntegration()
	if a.pendingShowMain {
		a.ShowMainWindow()
	}
}

func (a *App) checkUpdateOnStartupIfEnabled() {
	if a.startupUpdateChecked || !a.setCheckUpdateOnStartup.Peek() || a.updaterSvc == nil {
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
		infoCopy := cloneReleaseInfo(*a.availableUpdate)
		a.updateInfo = &infoCopy
		a.updateStatus = ""
		a.updateProgress = 0
		a.updateFailed = false
	}
	a.updateModalOpen.Set(true)
	a.bumpUpdate()
}

func (a *App) loadSystemFontsAsync() {
	if a.systemFontsLoaded || a.systemFontsLoading || a.win == nil {
		return
	}
	a.systemFontsLoading = true
	a.bumpSettings()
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
			a.fontFamily.Set(canonical)
		}
	}
	a.bumpSettings()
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
	return i18n.For(a.lang.Peek())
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
	switch a.themeMode.Peek() {
	case settings.ThemeModeLight:
		src = mygo.ThemeLight
	case settings.ThemeModeDark:
		src = mygo.ThemeDark
	}
	mygo.Theme.SetSource(src)
	a.win.SetWindowButtonsTheme(src)
	if a.launcherWin != nil {
		a.launcherWin.SetWindowButtonsTheme(src)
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

// update 安全地在主线程更新状态并驱动信号重绘；在单元测试 Tester 环境下通过 Context.Post 投递到下一帧主线程执行。
func (a *App) update(fn func()) {
	if a.win != nil {
		a.win.Update(func() {
			fn()
		})
		return
	}
	a.uiCtxMu.Lock()
	ctx := a.uiCtx
	a.uiCtxMu.Unlock()
	if ctx != nil {
		ctx.Post(fn)
		return
	}
	fn()
}

func (a *App) invalidateBothWindows() {
	// 1.0 由共享信号自动通知主窗口与悬浮启动器窗口，无需手动 Invalidate。
}

func (a *App) showInfo(title, body string) {
	a.infoModalTitle = title
	a.infoModalBody = body
	a.infoModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) writeClipboard(text string) {
	if a.clipboardWriter != nil {
		a.clipboardWriter(text)
		return
	}
	mygo.Clipboard.WriteText(text)
}

func (a *App) requestNavigate(target pageID) {
	if target == pageCatalog && !a.setCatalogEnabled.Peek() {
		return
	}
	if target == a.page.Peek() {
		return
	}
	if a.page.Peek() == pageSettings && a.hasUnsavedSettings() {
		a.pendingNavPage = target
		a.unsavedModalOpen.Set(true)
		a.bumpModal()
		return
	}
	a.navigateNow(target)
}

// selectSettingsSection 切换设置页的二级分类，并清理当前分组的临时交互状态。
func (a *App) selectSettingsSection(sec settingsSectionID) {
	if sec == "" {
		sec = settingsSecGeneral
	}
	a.stopHotkeyRecording(true)
	a.customColorOpen.Set(false)
	if a.settingsSection.Peek() != sec {
		a.setScrollState = ui.NewScrollState()
		a.settingsSection.Set(sec)
	}
	if a.page.Peek() == pageDev {
		a.navigateNow(pageSettings)
	}
}

// openSettingsSection 导航到设置页并定位到指定的二级分类。
func (a *App) openSettingsSection(sec settingsSectionID) {
	a.selectSettingsSection(sec)
	a.requestNavigate(pageSettings)
}

// exitSettings 退出设置模式并返回进入设置前的页面（默认主页）。
func (a *App) exitSettings() {
	target := a.settingsPrevPage
	if target == "" || target == pageSettings || target == pageDev || (target == pageCatalog && !a.setCatalogEnabled.Peek()) {
		target = pageHome
	}
	a.requestNavigate(target)
}

func (a *App) navigateNow(target pageID) {
	if target == pageCatalog && !a.setCatalogEnabled.Peek() {
		target = pageHome
	}
	prev := a.page.Peek()
	if (target == pageSettings || target == pageDev) && prev != pageSettings && prev != pageDev && prev != "" {
		a.settingsPrevPage = prev
	}
	a.stopHotkeyRecording(true)
	a.page.Set(target)
	if a.reorderMode {
		a.reorderMode = false
		a.bumpHome()
	}
	a.exitHomeBatchMode()
	a.exitLauncherBatchMode()
	switch target {
	case pageHome:
		if !a.homeLoaded && !a.homeLoading && !a.homeNotConfigured && len(a.managed) == 0 && len(a.unmanaged) == 0 {
			a.reloadHome()
		}
	case pageLauncher:
		if !a.homeLoaded && !a.homeLoading && !a.homeNotConfigured && len(a.managed) == 0 && len(a.unmanaged) == 0 {
			a.reloadHome()
		}
	case pageArchive, pageBackup:
		a.reloadArchives()
	case pageCatalog:
		a.reloadCatalog()
	case pageSettings:
		a.loadSettingsSnapshot()
	}
}

func (a *App) anyModalOpen() bool {
	return a.unsavedModalOpen.Peek() ||
		a.devIconModalOpen.Peek() ||
		a.busyOpen.Peek() ||
		a.infoModalOpen.Peek() ||
		a.selectExeOpen.Peek() ||
		a.dupModalOpen.Peek() ||
		a.deleteModalOpen.Peek() ||
		a.renameModalOpen.Peek() ||
		a.swSettingsModalOpen.Peek() ||
		a.swSetUnsavedOpen.Peek() ||
		a.helpModalOpen.Peek() ||
		a.scanConfirmOpen.Peek() ||
		a.scanProgressOpen.Peek() ||
		a.assocModalOpen.Peek() ||
		a.linkModalOpen.Peek() ||
		a.backupModalOpen.Peek() ||
		a.extModalOpen.Peek() ||
		a.updateModalOpen.Peek() ||
		a.reinstallConfirmOpen.Peek() ||
		a.changelogModalOpen.Peek() ||
		a.launcherGroupModalOpen.Peek() ||
		a.launcherTileModalOpen.Peek() ||
		a.launcherHiddenModalOpen.Peek() ||
		a.extFolderModalOpen.Peek() ||
		a.batchDeleteModalOpen.Peek() ||
		a.batchNewGroupModalOpen.Peek() ||
		a.maintModalOpen.Peek() ||
		a.portableRunningModalOpen.Peek() ||
		a.catalogDetailModalOpen.Peek() ||
		a.catalogSourcesModalOpen.Peek() ||
		a.catalogDropSourceModalOpen.Peek()
}

// buildCustomTheme 基于亮/暗基准主题叠加偏好、自定义强调色与字体栈。
func (a *App) buildCustomTheme(base *ui.Theme, prefs ui.Preferences, accentHex, fontFamily string) *ui.Theme {
	t := *base.WithPreferences(prefs)
	if accentHex != "" {
		t = *t.WithAccent(s.Hex(accentHex))
	}
	t.Radius = 8
	t.Font = settings.BuildFontStack(fontFamily)
	return &t
}

// applyThemeEffect 在响应式 Effect 中将全局主题模式、强调色与字体栈应用到当前窗口上下文。
func (a *App) applyThemeEffect(c *ui.Context) {
	mode := a.themeMode.Get()
	accent := a.themeColor.Get()
	font := a.fontFamily.Get()
	prefs := c.Preferences()

	switch mode {
	case settings.ThemeModeLight:
		c.SetTheme(a.buildCustomTheme(ui.LightTheme(), prefs, accent, font))
	case settings.ThemeModeDark:
		c.SetTheme(a.buildCustomTheme(ui.DarkTheme(), prefs, accent, font))
	default:
		light := a.buildCustomTheme(ui.LightTheme(), prefs, accent, font)
		dark := a.buildCustomTheme(ui.DarkTheme(), prefs, accent, font)
		c.SetThemes(light, dark)
	}
}

// registerGlobalShortcuts 注册窗口级全局快捷键（仅在无活跃模态弹窗且未录制快捷键时响应）。
func (a *App) registerGlobalShortcuts() {
	guard := func(fn func()) func() {
		return func() {
			if a.anyModalOpen() || a.recordingHotkey {
				return
			}
			fn()
		}
	}
	refresh := guard(func() {
		switch a.page.Peek() {
		case pageHome, pageLauncher:
			a.refreshHomeForce()
		case pageArchive, pageBackup:
			a.reloadArchives()
		case pageCatalog:
			a.reloadCatalog()
		}
	})
	ui.Shortcut(0, ui.KeyF5, refresh)
	ui.Shortcut(ui.Cmd, ui.KeyR, refresh)
	ui.Shortcut(ui.Cmd, ui.KeyB, guard(func() {
		a.sidebarOpen.Set(!a.sidebarOpen.Peek())
	}))
	ui.Shortcut(ui.Cmd, ui.KeyF, guard(func() {
		switch a.page.Peek() {
		case pageHome:
			bumpSig(a.homeFocusSearchSeq)
		case pageLauncher:
			bumpSig(a.launcherPage.focusSearchSeq)
		case pageArchive:
			bumpSig(a.archiveFocusFindSeq)
		case pageBackup:
			bumpSig(a.backupFocusFindSeq)
		case pageCatalog:
			bumpSig(a.catalogFocusSearchSeq)
		}
	}))
	ui.Shortcut(ui.Cmd, ui.Key1, guard(func() { a.requestNavigate(pageHome) }))
	ui.Shortcut(ui.Cmd, ui.Key2, guard(func() { a.requestNavigate(pageArchive) }))
	ui.Shortcut(ui.Cmd, ui.Key3, guard(func() { a.requestNavigate(pageBackup) }))
	ui.Shortcut(ui.Cmd, ui.Key4, guard(func() { a.requestNavigate(pageSettings) }))
	ui.Shortcut(ui.Cmd, ui.Key5, guard(func() { a.requestNavigate(pageLauncher) }))
	ui.Shortcut(ui.Cmd, ui.Key6, guard(func() {
		if a.setCatalogEnabled.Peek() {
			a.requestNavigate(pageCatalog)
		}
	}))
	ui.Shortcut(ui.Cmd, ui.KeyL, guard(func() { a.requestNavigate(pageLauncher) }))
	ui.Shortcut(ui.Cmd, ui.KeyN, guard(func() {
		if a.page.Peek() == pageHome && !a.reorderMode && !a.homeBatchMode {
			a.startAddSoftwarePicker()
		}
	}))
	ui.Shortcut(0, ui.KeyEscape, guard(func() {
		if a.page.Peek() == pageHome && a.homeBatchMode {
			a.exitHomeBatchMode()
		} else if a.page.Peek() == pageLauncher && a.launcherBatchMode && a.launcherPage.editingGroupID == "" {
			a.exitLauncherBatchMode()
		}
	}))
}

// attachUIContext 记录当前活跃视图的 Context，使测试环境下的后台异步回调可通过 Context.Post 安全回到主线程。
func (a *App) attachUIContext(c *ui.Context) {
	a.uiCtxMu.Lock()
	a.uiCtx = c
	a.uiCtxMu.Unlock()
	ui.OnCleanup(func() {
		a.uiCtxMu.Lock()
		if a.uiCtx == c {
			a.uiCtx = nil
		}
		a.uiCtxMu.Unlock()
	})
}

// View 是 MyGo 1.0 保留式原生 UI 主视图入口（窗口打开时只运行一次）。
func (a *App) View() {
	c := ui.Current()
	c.SetMenuPresentation(ui.PopoverMenus)
	a.attachUIContext(c)

	// 1. 响应式主题（支持自定义深浅色模式、强调色与字体回退链）
	ui.Effect(func() {
		a.applyThemeEffect(c)
	})

	// 2. 自定义 Toast 样式视口并派发后台入队的 Toast（通过 Watch 的 apply 阶段调用 AddToast，避免在 Effect 追踪期写入内部信号）
	a.setupToastViewport()
	ui.Watch(a.toastSeq.Get, func(_, _ uint64) {
		if len(a.pendingToasts) == 0 {
			return
		}
		batch := append([]ui.Toast(nil), a.pendingToasts...)
		a.pendingToasts = a.pendingToasts[:0]
		for _, t := range batch {
			c.AddToast(t)
		}
	})

	// 3. 全局快捷键
	a.registerGlobalShortcuts()

	// 4. Mica / Vibrancy 根背景适配
	vib := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vib.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	// 5. 窗口主框架与模态弹窗层（随语言切换重建文案，日常交互零重建）
	ui.DynamicOn(a.lang.Get, func(_ i18n.Lang) {
		a.mainShellView(c)
		a.modalsView()
	})
}

func (a *App) mainShellView(c *ui.Context) {
	p := palette()
	vib := c.Vibrancy()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.titleBarView(c)

		ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
			a.sidebarView(c)

			// 主内容卡片容器：在 Mica 材质上呈现 Windows 11 风格圆角分层工作区
			// 主页与启动器采用懒挂载 + Hidden 保活策略，切换时零节点销毁与重建
			homeMounted := ui.NewSignal(a.page.Peek() == pageHome)
			launcherMounted := ui.NewSignal(a.page.Peek() == pageLauncher)
			ui.Watch(a.page.Get, func(pg, _ pageID) {
				switch pg {
				case pageHome:
					homeMounted.Set(true)
				case pageLauncher:
					launcherMounted.Set(true)
				}
			})

			ui.Column().Style(
				s.Grow(1),
				s.Background(p.canvas),
				s.BorderWidth(1, 0, 0, 1),
				s.BorderColor(p.cardBorder),
				s.Dynamic(func() s.Attr {
					if vib.Get() {
						return s.Radius(10)
					}
					return s.Attr{}
				}),
			).Children(func() {
				ui.Show(homeMounted, func() {
					ui.Box().Key("page-host-home").
						Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).
						Hidden(func() bool { return a.page.Get() != pageHome }).
						Children(func() {
							a.homeView()
						})
				})
				ui.Show(launcherMounted, func() {
					ui.Box().Key("page-host-launcher").
						Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).
						Hidden(func() bool { return a.page.Get() != pageLauncher }).
						Children(func() {
							a.launcherPageView()
						})
				})
				ui.DynamicOn(func() pageID {
					pg := a.page.Get()
					if pg == pageHome || pg == pageLauncher {
						return ""
					}
					return pg
				}, func(pg pageID) {
					switch pg {
					case pageCatalog:
						a.catalogView()
					case pageArchive:
						a.archiveView()
					case pageBackup:
						a.backupView()
					case pageSettings:
						a.settingsView()
					case pageDev:
						a.devView()
					}
				})
			})
		})
	})
}

func (a *App) titleBarView(c *ui.Context) {
	p := palette()
	tr := a.tr()
	barR := c.TitleBar()
	vib := c.Vibrancy()

	row := ui.Row().Style(
		s.Align(s.Center),
		s.Gap(8),
		s.Dynamic(func() s.Attr {
			bar := barR.Get()
			h := max(bar.Height, 40)
			bgAttr := s.Attr{}
			if !vib.Get() {
				bgAttr = s.Background(p.sidebarBg)
			}
			return s.Of(s.Height(h), s.Padding(0, bar.Right+12, 0, bar.Left+12), bgAttr)
		}),
	).DragWindow()

	row.Children(func() {
		toggleTip := func() string {
			if !a.sidebarOpen.Get() {
				return tr.NavExpandTooltip
			}
			return tr.NavToggleTooltip
		}
		btnAttr, iconAttr := hoverIconAttrs(false, false, nil)
		toggleBtn := ui.ButtonBase().Key("nav-toggle").Group().
			Style(s.Width(30), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), btnAttr).
			Label(toggleTip).Tooltip(toggleTip).
			OnClick(func() {
				a.sidebarOpen.Set(!a.sidebarOpen.Peek())
			})
		toggleBtn.Children(func() {
			ui.Icon(iconPanelLeft).Style(s.FontSize(15), iconAttr)
		})

		if a.appIcon != nil {
			ui.Image(a.appIcon).Fit(ui.Contain).Style(s.Width(20), s.Height(20), s.NoShrink(true))
		}
		ui.Text(tr.AppName).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Spacer()

		launcherTip := func() string {
			_ = a.settingsRev.Get()
			if a.setLauncherEnabled.Get() && a.setLauncherHotkey != "" {
				return tr.LauncherPopoutTooltip + " (" + a.setLauncherHotkey + ")"
			}
			return tr.LauncherPopoutTooltip
		}
		popBtn := ui.ButtonBase().Key("btn-titlebar-launcher").Group().
			Style(s.Width(30), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), btnAttr).
			Label(launcherTip).Tooltip(launcherTip).
			OnClick(func() {
				a.ShowFloatingLauncher()
			})
		popBtn.Children(func() {
			ui.Icon(iconTiles).Style(s.FontSize(15), iconAttr)
		})
	})
}

func (a *App) sidebarView(c *ui.Context) {
	p := palette()
	tr := a.tr()
	vib := c.Vibrancy()

	side := ui.Column().Style(
		s.Padding(8, 8),
		s.Gap(4),
		s.Dynamic(func() s.Attr {
			w := float32(220)
			if !a.sidebarOpen.Get() {
				w = 56
			}
			bgAttr := s.Attr{}
			if !vib.Get() {
				bgAttr = s.Background(p.sidebarBg)
			}
			return s.Of(s.Width(w), bgAttr)
		}),
	)
	side.Children(func() {
		ui.DynamicOn(func() bool {
			pg := a.page.Get()
			return pg == pageSettings || pg == pageDev
		}, func(inSettings bool) {
			if inSettings {
				a.settingsSidebarItemsView()
				return
			}
			a.navButton(pageHome, iconHome, tr.NavHome, func() int {
				_ = a.homeRev.Get()
				return len(a.managed) + len(a.unmanaged)
			}, nil)
			a.navButton(pageLauncher, iconTiles, tr.NavLauncher, func() int {
				_ = a.homeRev.Get()
				_ = a.launcherRev.Get()
				return a.launcherVisibleTileCount()
			}, nil)
			ui.Show(a.setCatalogEnabled, func() {
				a.navButton(pageCatalog, iconPackage, tr.NavCatalog, func() int {
					_ = a.catalogRev.Get()
					return a.catalogUpdateCount()
				}, nil)
			})
			a.navButton(pageArchive, iconArchive, tr.NavArchive, func() int {
				_ = a.archiveRev.Get()
				return len(a.archives)
			}, nil)
			a.navButton(pageBackup, iconRestore, tr.NavBackup, func() int {
				_ = a.archiveRev.Get()
				return len(a.backups)
			}, nil)
		})

		ui.Spacer()

		ui.Show(a.devEnabled, func() {
			a.navButton(pageDev, iconCode, tr.NavDeveloperOptions, nil, nil)
		})
		ui.Show(func() bool {
			pg := a.page.Get()
			return pg != pageSettings && pg != pageDev
		}, func() {
			a.navButton(pageSettings, iconSettings, tr.NavSettings, nil, func() bool {
				_ = a.settingsRev.Get()
				_ = a.setInstallPath.Get()
				_ = a.setArchivePath.Get()
				_ = a.setRemoveNested.Get()
				return a.hasUnsavedSettings()
			})
		})

		ui.Dynamic(func() {
			_ = a.updateRev.Get()
			open := a.sidebarOpen.Get()
			if open {
				ui.Row().Style(s.Padding(6, 12, 2, 12), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(version.Version).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted.Alpha(0.75)), s.SingleLine(true))
					if a.availableUpdate != nil {
						badgeLabel := tr.UpdateAvailableBadge
						badgeBg := p.accentTint
						badgeHover := s.Palette.Accent.Alpha(0.22)
						badgeFg := s.Palette.Accent
						tipFmt := tr.UpdateNewVersionFmt
						if a.availableUpdate.Prerelease {
							badgeLabel = tr.UpdatePrereleaseAvailableBadge
							badgeBg = p.warningTint
							badgeHover = s.Palette.Warning.Alpha(0.22)
							badgeFg = s.Palette.Warning
							tipFmt = tr.UpdateNewPrereleaseVersionFmt
						}
						ui.Spacer()
						ui.ButtonBase().Key("sidebar-update-badge").
							Style(
								s.Padding(2, 7), s.Radius(999),
								s.Background(badgeBg),
								s.Hover(s.Background(badgeHover)),
								s.Cursor(s.CursorPointer),
							).
							Label(badgeLabel).
							Tooltip(i18n.Fmt(tipFmt, a.availableUpdate.Version)).
							OnClick(func() {
								a.openAvailableUpdateModal()
							}).
							Children(func() {
								ui.Text(badgeLabel).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(badgeFg), s.SingleLine(true))
							})
					}
				})
			} else if a.availableUpdate != nil {
				iconColor := s.Palette.Accent
				tipFmt := tr.UpdateNewVersionFmt
				if a.availableUpdate.Prerelease {
					iconColor = s.Palette.Warning
					tipFmt = tr.UpdateNewPrereleaseVersionFmt
				}
				ui.Row().Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					iconButton("sidebar-update-icon", iconDownload,
						i18n.Fmt(tipFmt, a.availableUpdate.Version), false, false, &iconColor).
						OnClick(func() {
							a.openAvailableUpdateModal()
						})
				})
			}
		})
	})
}

func (a *App) navButton(id pageID, ico *ui.SVG, label string, badgeCountFn func() int, showDotFn func() bool) {
	p := palette()

	btn := ui.ButtonBase().Key("nav-"+string(id)).
		Style(
			s.Height(38), s.Radius(8), s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				open := a.sidebarOpen.Get()
				active := a.page.Get() == id
				layoutAttr := s.Of(s.Align(s.Center), s.Justify(s.Center))
				if open {
					// ButtonBase 默认设置 Justify(Center)，展开侧边栏时显式重置为左对齐
					layoutAttr = s.Of(s.Justify(s.Start), s.Padding(0, 12))
				}
				if active {
					return s.Of(layoutAttr, s.Background(p.accentTint))
				}
				return s.Of(layoutAttr, s.Hover(s.Background(s.Palette.SurfaceHover)))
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
			a.requestNavigate(id)
		})

	btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		if a.page.Peek() != id {
			return
		}
		// 左侧 3px 圆角指示条，通过叠加绘制保证图标与文字 X 坐标不发生偏移
		barH := float32(16)
		painter.Fill(ui.Rect{
			X: r.X + 2,
			Y: r.Y + (r.H-barH)/2,
			W: 3,
			H: barH,
		}, s.Palette.Accent, 1.5)
	})
	ui.Effect(func() {
		_ = a.page.Get()
		btn.Repaint()
	})

	btn.Children(func() {
		ui.Icon(ico).Style(
			s.FontSize(17), s.NoShrink(true),
			s.TextColor(func() s.Color {
				if a.page.Get() == id {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}),
		)
		ui.Show(a.sidebarOpen, func() {
			ui.Text(label).Style(
				s.FontSize(13), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
				s.Dynamic(func() s.Attr {
					if a.page.Get() == id {
						return s.Of(s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold))
					}
					return s.TextColor(s.Palette.Text)
				}),
			)
			if showDotFn != nil {
				ui.Show(showDotFn, func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(99), s.Background(s.Palette.Warning), s.NoShrink(true))
				})
			} else if badgeCountFn != nil {
				ui.Show(func() bool { return badgeCountFn() > 0 }, func() {
					ui.Row().Style(
						s.Padding(1, 7), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(func() s.Color {
							if a.page.Get() == id {
								return s.Palette.Accent.Alpha(0.18)
							}
							return p.subtleBg
						}),
					).Children(func() {
						ui.Text(func() string {
							return strconv.Itoa(badgeCountFn())
						}).Style(
							s.FontSize(11), s.SingleLine(true),
							s.TextColor(func() s.Color {
								if a.page.Get() == id {
									return s.Palette.Accent
								}
								return s.Palette.TextMuted
							}),
						)
					})
				})
			}
		})
	})
}

// ensureExeMeta 异步提取并缓存指定可执行文件的图标、FileDescription 和原生版本号。
// 通过有界并发工作池 + 批量合帧刷新 + 单条目信号，消除大列表加载时的 O(N²) 信号风暴与磁盘抖动。
func (a *App) ensureExeMeta(exePath string) *exeMeta {
	if exePath == "" {
		return nil
	}
	key := strings.ToLower(filepath.Clean(exePath))
	if m, ok := a.exeCache[key]; ok {
		return m
	}
	m := &exeMeta{loading: true, rev: ui.NewSignal(uint64(0))}
	a.exeCache[key] = m

	p, cacheKey := exePath, key
	hasWindow := a.win != nil
	a.runAsync(func() {
		if a.metaSem != nil {
			a.metaSem <- struct{}{}
			defer func() { <-a.metaSem }()
		}
		metaInfo := winutil.GetFileMetadata(p)
		var pngBytes []byte
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" || ext == ".bmp" {
			if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
				pngBytes = raw
			}
		} else if b, err := winutil.ExtractIconPNG(p, 64); err == nil && len(b) > 0 {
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
		a.enqueueMetaResult(exeMetaResult{
			cacheKey: cacheKey,
			desc:     metaInfo.Description,
			version:  metaInfo.Version,
			icon:     bmp,
		}, nil)
	})

	return m
}

// trackExeMeta 读取并订阅指定可执行文件的元数据信号（仅在该条目完成或全局清空缓存时触发局部更新）。
func (a *App) trackExeMeta(exePath string) *exeMeta {
	_ = a.metaRev.Get()
	m := a.ensureExeMeta(exePath)
	if m != nil {
		_ = m.signal().Get()
	}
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
	e := &altExecEntry{loading: true, rev: ui.NewSignal(uint64(0))}
	a.altCache[key] = e

	dir, cacheKey := installPath, key
	a.runAsync(func() {
		if a.altSem != nil {
			a.altSem <- struct{}{}
			defer func() { <-a.altSem }()
		}
		paths := a.softwareSvc.FindExecutablesInDirectory(dir)
		logger.Debug("扫描软件目录备选可执行程序完成: %s (共 %d 项)", dir, len(paths))
		a.enqueueMetaResult(exeMetaResult{}, &altExecResult{
			cacheKey: cacheKey,
			paths:    paths,
		})
	})

	return e
}

// trackAltExecutables 读取并订阅指定目录备选可执行程序的局部信号。
func (a *App) trackAltExecutables(installPath string) *altExecEntry {
	_ = a.metaRev.Get()
	e := a.ensureAltExecutables(installPath)
	if e != nil {
		_ = e.signal().Get()
	}
	return e
}

func (a *App) enqueueMetaResult(exeRes exeMetaResult, altRes *altExecResult) {
	a.metaFlushMu.Lock()
	if exeRes.cacheKey != "" {
		a.pendingExeResults = append(a.pendingExeResults, exeRes)
	}
	if altRes != nil && altRes.cacheKey != "" {
		a.pendingAltResults = append(a.pendingAltResults, *altRes)
	}
	needSchedule := !a.metaFlushScheduled
	if needSchedule {
		a.metaFlushScheduled = true
	}
	a.metaFlushMu.Unlock()

	if needSchedule {
		a.update(a.flushMetaResults)
	}
}

func (a *App) flushMetaResults() {
	a.metaFlushMu.Lock()
	exeBatch := a.pendingExeResults
	a.pendingExeResults = nil
	altBatch := a.pendingAltResults
	a.pendingAltResults = nil
	a.metaFlushScheduled = false
	a.metaFlushMu.Unlock()

	for _, res := range exeBatch {
		entry, ok := a.exeCache[res.cacheKey]
		if !ok {
			entry = &exeMeta{rev: ui.NewSignal(uint64(0))}
			a.exeCache[res.cacheKey] = entry
		}
		entry.loading = false
		entry.desc = res.desc
		entry.version = res.version
		entry.icon = res.icon
		bumpSig(entry.signal())
	}

	for _, res := range altBatch {
		entry, ok := a.altCache[res.cacheKey]
		if !ok {
			entry = &altExecEntry{rev: ui.NewSignal(uint64(0))}
			a.altCache[res.cacheKey] = entry
		}
		entry.loading = false
		entry.paths = res.paths
		bumpSig(entry.signal())
	}
}

func (a *App) clearSoftwareCaches() {
	a.exeCache = make(map[string]*exeMeta)
	a.altCache = make(map[string]*altExecEntry)
	a.bumpMeta()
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

func (a *App) trackedDisplayNameFor(sw model.Software) string {
	if strings.TrimSpace(sw.CustomName) != "" {
		return sw.CustomName
	}
	if sw.Status == model.StatusManaged && sw.ExecutablePath != "" {
		if meta := a.trackExeMeta(sw.ExecutablePath); meta != nil && meta.desc != "" {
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

func (a *App) trackedVersionFor(sw model.Software) string {
	if sw.Status == model.StatusManaged && sw.InstallExists && sw.ExecutablePath != "" {
		if meta := a.trackExeMeta(sw.ExecutablePath); meta != nil {
			return meta.version
		}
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

func (a *App) trackedVersionForPath(exePath string) string {
	if exePath == "" {
		return ""
	}
	if meta := a.trackExeMeta(exePath); meta != nil {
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

func softwareIconSource(sw model.Software) string {
	if p := strings.TrimSpace(sw.IconPath); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return sw.ExecutablePath
}

func (a *App) renderSoftwareIcon(sw model.Software, size float32) {
	iconSrc := softwareIconSource(sw)
	if sw.Status == model.StatusManaged && iconSrc != "" {
		ui.Dynamic(func() {
			meta := a.trackExeMeta(iconSrc)
			if meta != nil && meta.loading {
				ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner().Style(s.Width(min(size*0.6, 20)), s.Height(min(size*0.6, 20)))
				})
				return
			}
			if meta != nil && meta.icon != nil {
				ui.Image(meta.icon).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.NoShrink(true))
				return
			}
			ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconAppDefault).Style(s.FontSize(size*0.72), s.TextColor(s.Palette.TextMuted))
			})
		})
		return
	}
	if sw.Status == model.StatusUnknownArchive && sw.IsBackupArchive {
		ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconArchive).Style(s.FontSize(size*0.72), s.TextColor(s.Palette.Accent))
		})
		return
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(iconAppDefault).Style(s.FontSize(size*0.72), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *App) logAndToastError(title string, err error) {
	if err == nil {
		return
	}
	logger.Error("%s: %v", title, err)
	a.toastTyped(toastTypeError, title, err.Error())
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
