package i18n

import (
	"fmt"
	"strings"
)

// Lang 表示受支持的界面语言代码。
type Lang string

const (
	LangZhCN Lang = "zh_CN"
	LangEnUS Lang = "en_US"
)

// Normalize 将语言代码规整为 zh_CN 或 en_US。
func Normalize(code string) Lang {
	c := strings.ToLower(strings.TrimSpace(code))
	if strings.HasPrefix(c, "en") {
		return LangEnUS
	}
	return LangZhCN
}

// Strings 保存应用所有界面文案，确保中英文完整覆盖。
type Strings struct {
	AppName      string
	AppNameShort string
	Loading      string
	Unknown      string
	Success      string
	Error        string
	Warning      string
	Cancel       string
	Save         string
	Delete       string
	Edit         string
	Confirm      string
	Close        string
	ToastDismiss string
	OK           string
	Yes          string
	No           string
	Retry        string
	Skip         string
	Finish       string
	Apply        string
	Search       string
	Refresh      string
	Open         string
	Browse       string
	Select       string
	Add          string
	Remove       string

	// Navigation
	NavHome             string
	NavCatalog          string
	NavArchive          string
	NavBackup           string
	NavSettings         string
	NavDeveloperOptions string
	NavToggleTooltip    string
	NavExpandTooltip    string

	// Languages
	LanguageChinese string
	LanguageEnglish string
	TranslationByAI string

	// Home
	HomeManagedSoftware        string
	HomeUnmanagedFolders       string
	HomeSearchPlaceholder      string
	HomeListView               string
	HomeGridView               string
	HomeReorder                string
	HomeOpenInstallDir         string
	HomeScanCurrentDir         string
	HomeNoSoftware             string
	HomeNoSoftwareHint         string
	HomeConfigureInstallFirst  string
	HomeGoToSettings           string
	HomeDropToAdd              string
	HomeDropHint               string
	HomeUnknownFolder          string
	HomeUnknownArchiveFile     string
	HomeSoftwareDirDeleted     string
	HomeRehost                 string
	HomeBackupArchive          string
	HomeArchiveFile            string
	HomeChangeExecutable       string
	HomeScanning               string
	HomeNoExecutableFound      string
	HomeOnlyOneExecutableFound string
	HomeCopySuffix             string
	HomeNewSoftware            string
	HomeProcessingFiles        string
	HomeInstallingSoftware     string
	HomeCancellingOperation    string
	HomeDeleting               string
	HomeRestoring              string
	HomeMoveUp                 string
	HomeMoveDown               string
	HomeReorderHint            string
	HomeReorderSave            string
	HomeMoreActions            string
	HomeLaunchFailedTitle      string
	HomeCannotLaunchTitle      string
	HomeCannotLaunchMissingDir string
	HomeCannotLaunchNoArchive  string
	HomeCannotLaunchNoExe      string
	HomeUnrecognizedDropTitle  string
	HomeUnrecognizedDropMsg    string
	HomeInstallDirNotConfig    string
	HomeInstallDirNotConfigMsg string
	HomeDirNotExistTitle       string
	HomeCountUnmanagedFmt      string
	FilterAll                  string
	FilterManaged              string
	FilterUnmanaged            string
	FilterLinked               string
	FilterUnlinked             string
	ClearFilter                string
	NoMatchingResults          string
	NoMatchingResultsHint      string
	HomeVersionTooltipFmt      string

	// Tile & Context Menu
	TileOpenFolder           string
	TileChangeFolder         string
	TileCreateBackup         string
	TileAddToStartMenu       string
	TileOpenArchiveFolder    string
	TileLaunchOther          string
	TileArchiveExists        string
	TileArchiveNotExists     string
	TileBackupDetected       string
	TileBackupNotDetected    string
	TileNoInstallDir         string
	TileNoArchive            string
	TileArchiveNotFound      string
	TileParentOpened         string
	TileNoExecutable         string
	TileInstallDirNotExists  string
	TileCreatingBackup       string
	TileBackupCreatedFmt     string
	TileCreateBackupFailed   string
	TileAddedToStartMenuFmt  string
	TileAddToStartMenuErrFmt string
	TileChangeFolderTitle    string
	TileCurrentPath          string
	TileNewFolderName        string
	TileNewFolderPlaceholder string
	TileSamePath             string
	TileFolderNotExist       string
	TileFolderExists         string
	TileMigrating            string
	TileMigrateSuccess       string
	TileMigrateFailedFmt     string
	TileSoftwareSettings     string
	TileMoreSoftwareSettings string
	TileViewHelp             string
	TileAddToPath            string
	TileRemoveFromPath       string
	TilePathBadge            string
	TileArgsBadge            string
	TileEnvBadge             string
	TilePortableBadge        string
	TilePortableTooltipFmt   string
	TilePathTooltipFmt       string
	TileLaunchConfigTipFmt   string

	// Software Settings Modal
	SwSetTitleFmt                 string
	SwSetPathSection              string
	SwSetPathDesc                 string
	SwSetPathRegistered           string
	SwSetPathOutOfSync            string
	SwSetPathUnregistered         string
	SwSetPathRootTag              string
	SwSetPathExeDirTag            string
	SwSetPathMissingTag           string
	SwSetPathRecommendedTag       string
	SwSetPathAddSubdir            string
	SwSetPathClearChecked         string
	SwSetPathRegisterBtn          string
	SwSetPathUpdateBtn            string
	SwSetPathUnregisterBtn        string
	SwSetPathSelectAtLeast1       string
	SwSetPathRegisteredFmt        string
	SwSetPathRemovedFmt           string
	SwSetArgsSection              string
	SwSetArgsPlaceholder          string
	SwSetArgsHint                 string
	SwSetEnvSection               string
	SwSetEnvPlaceholder           string
	SwSetEnvHint                  string
	SwSetPortableTitle            string
	SwSetPortableEnabledTag       string
	SwSetPortableDesc             string
	SwSetPortableDirLabel         string
	SwSetPortableBrowse           string
	SwSetPortableReset            string
	SwSetPortableOpenDir          string
	SwSetPortablePickTitle        string
	SwSetPortablePreviewTitle     string
	SwSetPortableOverrideNote     string
	SwSetPortableScopeTitle       string
	SwSetPortableNotSandboxBadge  string
	SwSetPortableScopeHow         string
	SwSetPortableScopeNotSandbox  string
	SwSetPortableScopeTip         string
	SwSetPortableRunningTitleFmt  string
	SwSetPortableRunningDesc      string
	SwSetPortableRunningProcsFmt  string
	SwSetPortableKillBtn          string
	SwSetPortableRecheckBtn       string
	SwSetPortableNoRunningMsg     string
	SwSetPortableCheckingMsg      string
	SwSetPortableKillDoneFmt      string
	SwSetPortableKillPartialFmt   string
	SwSetPortableSavedRunningWarn string
	PortableLaunchWarnTitle       string
	PortableLaunchWarnDescFmt     string
	PortableLaunchContinueBtn     string
	PortableLaunchRestartBtn      string
	SwSetClearLaunchConfig        string
	SwSetViewHelpBtn              string
	SwSetSavedToast               string
	SwSetUnsavedTitle             string
	SwSetUnsavedMessage           string
	SwSetUnsavedSaveAndClose      string
	SwSetNavGeneral               string
	SwSetNavPath                  string
	SwSetNavArgs                  string
	SwSetNavPresets               string
	SwSetNavPortable              string
	SwSetNavEnv                   string
	SwSetGeneralOverview          string
	SwSetInstallPathLabel         string
	SwSetArchivePathLabel         string
	SwSetMainExeSection           string
	SwSetMainExeApplyBtn          string
	SwSetMainExeUpdatedToast      string
	SwSetRenameApplyBtn           string
	SwSetDangerSection            string
	SwSetDangerDesc               string
	SwSetArgsTargetExe            string
	SwSetArgsMainTag              string
	SwSetArgsAltSummary           string
	SwSetArgsPreviewLabel         string
	SwSetPresetsSection           string
	SwSetPresetsDesc              string
	SwSetPresetTargetExe          string
	SwSetPresetFollowMainFmt      string
	SwSetPresetNameLabel          string
	SwSetPresetArgsLabel          string
	SwSetPresetNamePlaceholder    string
	SwSetPresetArgsPlaceholder    string
	SwSetPresetAddBtn             string
	SwSetPresetUpdateBtn          string
	SwSetPresetEdit               string
	SwSetPresetMoveUp             string
	SwSetPresetMoveDown           string
	SwSetPresetNameRequired       string
	SwSetPresetNoArgs             string
	SwSetPresetEmpty              string

	// Program Help Modal
	HelpTitleFmt        string
	HelpTargetExe       string
	HelpArgsPlaceholder string
	HelpRunBtn          string
	HelpStopBtn         string
	HelpRunning         string
	HelpRunningCmdFmt   string
	HelpExitCodeFmt     string
	HelpTimedOutBadge   string
	HelpCanceledBadge   string
	HelpErrorBadge      string
	HelpTimedOutHint    string
	HelpCanceledHint    string
	HelpTruncatedHint   string
	HelpEmptyOutput     string
	HelpCopyOutput      string
	HelpCopiedToast     string
	HelpNoExecutable    string

	// Duplicate dialog
	DupDetected           string
	DupHelpFmt            string
	DupExistingFmt        string
	DupInstallDirFmt      string
	DupArchiveFmt         string
	DupRenameHint         string
	DupRenameAdd          string
	DupOverwrite          string
	DupBackupOverwrite    string
	DupCurrentVersionFmt  string
	DupIncomingVersionFmt string
	DupVersionCompareFmt  string
	DupVersionSameSuffix  string
	DupUpdateTitle        string
	DupUpdateHelpFmt      string
	DupReplaceTitle       string
	DupReplaceHelpFmt     string
	DupIncomingFileFmt    string
	DupIncomingFolderFmt  string
	DupOldInstallDirFmt   string
	DupVersionOlderSuffix string
	DupKeepBothHint       string
	DupKeepBothAdd        string
	DupReplace            string
	DupBackupReplace      string

	// Delete dialog
	DeleteSoftwareFmt        string
	DeleteUnmanagedFmt       string
	DeleteManagedHint        string
	DeleteInstallDir         string
	DeleteArchive            string
	DeletePortableData       string
	DeleteBackupHintMsg      string
	DeletePathCleanupHintFmt string

	// Scan & Assoc
	ScanArchiveTitle       string
	ScanArchiveHintFmt     string
	ScanArchiveBackupOnFmt string
	ScanArchiveBackupOff   string
	ScanArchiveToggle      string
	ScanArchiveToggleHint  string
	ScanArchiveStart       string
	ScanScanning           string
	ScanProgressFmt        string
	ScanCurrentFmt         string
	ScanSummaryTitle       string
	ScanSummaryInstallFmt  string
	ScanSummaryArchiveFmt  string
	ScanSummaryTotalFmt    string
	ScanSummaryArchivedFmt string
	ScanSummarySkippedFmt  string
	ScanSummaryFailedFmt   string
	ScanSummaryMoreFmt     string
	AssocFoundFmt          string
	AssocHint              string
	AssocSkipAll           string
	AssocApply             string
	AssocNoMatchKeepBackup string

	// Archive Manager
	ArchiveTitle             string
	BackupTitle              string
	ArchiveFiles             string
	ArchiveNoArchiveFiles    string
	ArchiveNoArchiveHint     string
	ArchiveBackupFiles       string
	ArchiveNoBackupFiles     string
	BackupNoBackupHint       string
	ArchiveOpenArchiveDir    string
	ArchiveOpenBackupDir     string
	ArchiveLinked            string
	ArchiveUnlinked          string
	ArchiveManualLink        string
	ArchiveRestore           string
	ArchiveCreateBackup      string
	ArchiveCreatingBackup    string
	ArchiveBackupCreatedFmt  string
	ArchiveDeleteArchive     string
	ArchiveDeleteBackup      string
	ArchiveDeleteArchiveHint string
	ArchiveDeleteBackupHint  string
	ArchiveNoAvailableSw     string
	ArchiveNoAvailableSwHint string
	ArchiveLinkArchive       string
	ArchiveLinkBackup        string
	ArchiveLinkAction        string
	ArchiveLinkSuccess       string
	ArchiveUnlinkAction      string
	ArchiveUnlinkSuccess     string
	ArchiveDuplicateMsg      string
	ArchiveBackupAndRestore  string
	ArchiveRevealInExplorer  string
	ArchiveSearchPlaceholder string
	BackupSearchPlaceholder  string

	// Select Executable Dialog
	DialogSelectExecutable string
	DialogNoExecutable     string

	// Settings
	SettingsTitle                    string
	SettingsBack                     string
	SettingsNavGeneral               string
	SettingsNavGeneralDesc           string
	SettingsNavStorage               string
	SettingsNavStorageDesc           string
	SettingsNavArchive               string
	SettingsNavArchiveDesc           string
	SettingsNavAppearance            string
	SettingsNavAppearanceDesc        string
	SettingsNavLauncher              string
	SettingsNavLauncherDesc          string
	SettingsNavLabs                  string
	SettingsNavLabsDesc              string
	SettingsNavAbout                 string
	SettingsNavAboutDesc             string
	SettingsGeneralCard              string
	SettingsNetworkCard              string
	SettingsLabsHintTitle            string
	SettingsLabsHintDesc             string
	SettingsLabsBadge                string
	SettingsLabsCatalogCard          string
	SettingsLabsCatalogToggle        string
	SettingsLabsCatalogToggleDesc    string
	SettingsLabsCatalogEnabledToast  string
	SettingsLabsCatalogDisabledToast string
	SettingsDevHint                  string
	SettingsDevHintContent           string
	SettingsStorage                  string
	SettingsUseRelativePaths         string
	SettingsUseRelativePathsDesc     string
	SettingsRelativeBaseDirFmt       string
	SettingsRelativeResolvedPathFmt  string
	SettingsRelativeCrossDriveHint   string
	SettingsRelativeCrossDriveToast  string
	SettingsRelativeConvertNow       string
	SettingsRelativeEnabledToastFmt  string
	SettingsRelativeEnabledSimple    string
	SettingsRelativeDisabledToastFmt string
	SettingsRelativeDisabledSimple   string
	SettingsRelativePartialTitle     string
	SettingsRelativePartialBodyFmt   string
	SettingsRelativeInstallHolder    string
	SettingsRelativeArchiveHolder    string
	SettingsInstallPath              string
	SettingsInstallPathHolder        string
	SettingsSaveInstallPath          string
	SettingsInstallPathSaved         string
	SettingsArchivePath              string
	SettingsArchivePathHolder        string
	SettingsSaveArchivePath          string
	SettingsArchivePathSaved         string
	SettingsConfigFilePath           string
	SettingsOpenFileLocation         string
	SettingsArchiveHandling          string
	SettingsRemoveNested             string
	SettingsRemoveNestedDesc         string
	SettingsSaveArchiveHandling      string
	SettingsArchiveHandlingSaved     string
	SettingsTest7Zip                 string
	SettingsTest7ZipDesc             string
	SettingsTest7ZipTitle            string

	// Catalog (软件库)
	CatalogTitle                     string
	CatalogSubtitle                  string
	CatalogSearchPlaceholder         string
	CatalogFilterAll                 string
	CatalogFilterInstalled           string
	CatalogFilterUpdates             string
	CatalogFilterPortable            string
	CatalogSourceAll                 string
	CatalogSyncBtn                   string
	CatalogSyncing                   string
	CatalogManageSources             string
	CatalogImportFile                string
	CatalogEmptyTitle                string
	CatalogEmptyDesc                 string
	CatalogEnableScoopMain           string
	CatalogNoMatch                   string
	CatalogBadgeInstalled            string
	CatalogBadgeInstalledNoVersion   string
	CatalogVersionUntrackedHint      string
	CatalogVersionUntrackedTitle     string
	CatalogVersionUntrackedDesc      string
	CatalogBadgeUpdateFmt            string
	CatalogBadgePartial              string
	CatalogBadgeUnsupported          string
	CatalogBadgePortable             string
	CatalogDetailTitle               string
	CatalogInstallBtn                string
	CatalogUpgradeBtn                string
	CatalogExportBtn                 string
	CatalogExportSaved               string
	CatalogHashVerified              string
	CatalogHashMissing               string
	CatalogPlainHTTPWarn             string
	CatalogScriptsWarnTitle          string
	CatalogScriptsWarnDesc           string
	CatalogPersistTitle              string
	CatalogFirstInstallTitle         string
	CatalogPortablePresetOn          string
	CatalogArtifactsTitle            string
	CatalogNotesTitle                string
	CatalogInstallingFmt             string
	CatalogInstallDone               string
	CatalogUpgradeDone               string
	CatalogSourcesTitle              string
	CatalogPresetsTitle              string
	CatalogCustomSourcesTitle        string
	CatalogAddSourceTitle            string
	CatalogSourceKindNative          string
	CatalogSourceKindScoop           string
	CatalogSourceKindSPS             string
	CatalogSourceNamePlaceholder     string
	CatalogSourceLocationPlaceholder string
	CatalogSourceBranchPlaceholder   string
	CatalogSourceAddBtn              string
	CatalogSourceSyncDoneFmt         string
	CatalogSourceSyncedCountFmt      string
	CatalogSourceNotSynced           string
	CatalogMirrorLabel               string
	CatalogMirrorDesc                string
	CatalogMirrorPlaceholder         string
	CatalogMirrorSaved               string
	CatalogDropSourceTitle           string
	CatalogDropSourceMsgFmt          string
	CatalogDropSourceAddBtn          string
	CatalogCancelSyncBtn             string
	CatalogSyncMultiFailTitle        string
	CatalogUpdateAllFmt              string
	CatalogQueueBannerFmt            string
	CatalogQueueCancelAll            string
	CatalogQueueDoneFmt              string
	CatalogQueuePartialFailTitle     string
	CatalogQueuePartialFailFmt       string
	CatalogQueueEnqueuedFmt          string
	CatalogInstallingStage           string
	CatalogCheckUpdateBtn            string
	CatalogCheckingUpdate            string
	CatalogUpToDate                  string
	CatalogUpdateFoundFmt            string
	CatalogBrowseFolder              string
	CatalogHideToBackground          string
	CatalogCategoryAll               string
	CatalogCategoryUncategorized     string
	CatalogCategoryDevelopment       string
	CatalogCategoryCLI               string
	CatalogCategoryNetwork           string
	CatalogCategoryMedia             string
	CatalogCategorySystem            string
	CatalogCategoryUtility           string
	CatalogCategoryArchive           string
	CatalogCategoryEditor            string
	CatalogCategorySecurity          string
	CatalogCategoryGame              string
	CatalogSortDefault               string
	CatalogSortName                  string
	CatalogSortInstalled             string
	CatalogSortCompat                string
	CatalogSortSizeDesc              string
	CatalogSortSizeAsc               string
	CatalogDetailSizeFmt             string
	CatalogDetailSizeProbing         string
	CatalogSyncProgressFmt           string
	CatalogSyncProgressBytesFmt      string
	CatalogRowActionInstall          string
	CatalogRowActionUpgrade          string
	CatalogRowActionLaunch           string
	CatalogBadgeInstalling           string
	CatalogBadgeQueued               string
	CatalogInstallOptionsTitle       string
	CatalogArchLabel                 string
	CatalogCustomNameLabel           string
	CatalogCustomNamePlaceholder     string
	CatalogRetainArchiveOpt          string
	CatalogBackupBeforeUpgradeOpt    string
	CatalogBindVersionBtnFmt         string
	CatalogBindVersionBtn            string
	CatalogBindVersionDoneFmt        string
	CatalogOpenFolderBtn             string
	CatalogViewInCatalog             string
	CatalogSourceMetaFmt             string
	CatalogSourceEditTitle           string
	CatalogSourceSaveBtn             string
	CatalogSourceCancelEdit          string
	CatalogSourceSyncedAtFmt         string
	CatalogSourceViewError           string
	CatalogSourceErrorDetailTitle    string
	CatalogSourceLocNativeHint       string
	CatalogSourceLocScoopHint        string
	CatalogSourceLocSPSHint          string
	CatalogSourceSPSNoHTTPErr        string
	CatalogSourceSavedToast          string
	CatalogQueueWaitingUser          string
	CatalogGitHubTokenLabel          string
	CatalogGitHubTokenDesc           string
	CatalogGitHubTokenPlaceholder    string
	CatalogGitHubTokenSaved          string
	CatalogGitHubTokenShow           string
	CatalogGitHubTokenHide           string
	CatalogReleaseNotesTitle         string

	// 开机自启动与便携数据快照
	SettingsAutoStart              string
	SettingsAutoStartDesc          string
	SettingsAutoStartSilent        string
	SettingsAutoStartSilentDesc    string
	SettingsAutoStartEnabledToast  string
	SettingsAutoStartDisabledToast string
	SettingsSnapshotTitle          string
	SettingsSnapshotDesc           string
	SettingsSnapshotExport         string
	SettingsSnapshotImport         string
	SettingsSnapshotExporting      string
	SettingsSnapshotImporting      string
	SettingsSnapshotExportDoneFmt  string
	SettingsSnapshotImportDoneFmt  string
	SettingsSnapshotPickSaveTitle  string
	SettingsSnapshotPickOpenTitle  string

	// 管理员运行、桌面快捷方式、自定义工作目录、自定义图标、标签备注与主页排序
	TileRunAsAdmin                    string
	TileRunAsAdminBadge               string
	TileRunAsAdminTip                 string
	TileAddToDesktop                  string
	TileAddedToDesktopFmt             string
	TileAddToDesktopErrFmt            string
	SwSetProfileSection               string
	SwSetRunAsAdminLabel              string
	SwSetRunAsAdminDesc               string
	SwSetWorkDirLabel                 string
	SwSetWorkDirDesc                  string
	SwSetWorkDirPlaceholder           string
	SwSetIconLabel                    string
	SwSetIconDesc                     string
	SwSetIconPlaceholder              string
	SwSetIconPick                     string
	SwSetIconClear                    string
	SwSetTagsLabel                    string
	SwSetTagsPlaceholder              string
	SwSetNotesLabel                   string
	SwSetNotesPlaceholder             string
	HomeSortDefault                   string
	HomeSortRecent                    string
	HomeSortFrequent                  string
	HomeSortName                      string
	HomeAllTags                       string
	HomeTagFilterFmt                  string
	CatalogIncludePrereleaseOpt       string
	CatalogUpdateFoundWithHashFmt     string
	CatalogCheckStandaloneBtn         string
	CatalogCheckingStandalone         string
	CatalogStandaloneUpdatesQueuedFmt string
	CatalogStandaloneUpdatesNone      string
	CatalogBundleBtn                  string
	CatalogBundleModalTitle           string
	CatalogBundleExportBtn            string
	CatalogBundleExportDesc           string
	CatalogBundleImportBtn            string
	CatalogBundleImportDesc           string
	CatalogBundleExportSaved          string
	CatalogBundleRestoreTitle         string
	CatalogBundleRestoreDescFmt       string
	CatalogBundleRestoreConfirm       string
	CatalogBundleRestoreWorking       string
	CatalogBundleRestoreQueuedFmt     string
	CatalogBundleRestoreAllInstalled  string
	CatalogBundleRestoreMissingFmt    string
	SettingsRetainCatalogArchives     string
	SettingsRetainCatalogArchivesDesc string
	SettingsExecRecognition           string
	SettingsMaxSearchDepth            string
	SettingsExecExtensions            string
	SettingsNoExtensions              string
	SettingsSelectExtensions          string
	SettingsSaveExecSettings          string
	SettingsExecSettingsSaved         string
	SettingsCommonExtensions          string
	SettingsCustomExtensions          string
	SettingsExtPlaceholder            string
	SettingsExtInvalid                string
	SettingsExtExists                 string
	SettingsExtSelectAtLeastOne       string
	SettingsAppearance                string
	SettingsAppFont                   string
	SettingsSystemDefaultFont         string
	SettingsPresetFonts               string
	SettingsSystemFonts               string
	SettingsFontUnavailable           string
	SettingsFontDefaultDescFmt        string
	SettingsFontDefaultDescPlain      string
	SettingsFontMissingWarnFmt        string
	SettingsFontLoading               string
	SettingsThemeMode                 string
	SettingsThemeModeDesc             string
	SettingsThemeModeSystem           string
	SettingsThemeModeLight            string
	SettingsThemeModeDark             string
	SettingsThemeColor                string
	SettingsThemeColorDesc            string
	SettingsThemeColorSystem          string
	SettingsThemeColorCustom          string
	SettingsColorBlue                 string
	SettingsColorSky                  string
	SettingsColorTeal                 string
	SettingsColorGreen                string
	SettingsColorPurple               string
	SettingsColorPink                 string
	SettingsColorOrange               string
	SettingsColorRed                  string
	SettingsLanguage                  string
	SettingsSaveLanguage              string
	SettingsLanguageSaved             string
	SettingsLogSettings               string
	SettingsEnableFileLogging         string
	SettingsEnableFileLoggingMsg      string
	SettingsLogLevel                  string
	SettingsLogLevelDesc              string
	SettingsLogLevelDebug             string
	SettingsLogLevelInfo              string
	SettingsLogLevelWarn              string
	SettingsLogLevelError             string
	SettingsLogLevelDebugHint         string
	SettingsLogLevelInfoHint          string
	SettingsLogLevelWarnHint          string
	SettingsLogLevelErrorHint         string
	SettingsLogFilePath               string
	SettingsLogSettingsSaved          string
	SettingsAbout                     string
	SettingsVersion                   string
	SettingsBuildTime                 string
	SettingsWebsite                   string
	SettingsGitHub                    string
	SettingsChangelog                 string
	SettingsCurrentChangelog          string
	SettingsLatestChangelog           string
	SettingsAllChangelog              string
	SettingsCheckUpdate               string
	SettingsCheckUpdateOnStartup      string
	SettingsCheckUpdateOnStartupMsg   string
	SettingsCheckPrereleaseUpdates    string
	SettingsCheckPrereleaseUpdatesMsg string
	SettingsUpdateSettingsSaved       string
	SettingsReinstallLatest           string
	SettingsReinstallConfirm          string
	SettingsReinstallMessage          string
	SettingsReinstallButton           string
	SettingsUnsavedTitle              string
	SettingsUnsavedMessage            string
	SettingsDiscardChanges            string
	SettingsSaveAndContinue           string
	SettingsSaveAll                   string
	SettingsDevUnlocked               string
	SettingsUnsavedBadge              string

	// Update Dialog
	UpdateChecking                 string
	UpdateUpToDate                 string
	UpdateAvailableTitle           string
	UpdateAvailableBadge           string
	UpdatePrereleaseBadge          string
	UpdatePrereleaseAvailableBadge string
	UpdateAvailableBtnFmt          string
	UpdateNewVersionFmt            string
	UpdateNewPrereleaseVersionFmt  string
	UpdateVersionSpanFmt           string
	UpdateMultiVersionBadgeFmt     string
	UpdateContent                  string
	UpdateDownloadBtn              string
	UpdateDownloading              string
	UpdateInstalling               string
	UpdateCancelled                string
	UpdateFailedFmt                string

	// Changelog Dialog
	ChangelogModalTitle            string
	ChangelogTabCurrent            string
	ChangelogTabLatest             string
	ChangelogTabAll                string
	ChangelogLoading               string
	ChangelogEmpty                 string
	ChangelogLoadFailedFmt         string
	ChangelogCurrentFallbackFmt    string
	ChangelogAllOfflineFallbackFmt string
	ChangelogViewOnGitHub          string
	ChangelogUpdateNow             string
	ChangelogUpToDateBadge         string
	ChangelogCountBadgeFmt         string
	ChangelogLatestBadge           string
	ChangelogCurrentBadge          string
	ChangelogNewBadge              string
	ChangelogPendingHintFmt        string
	ChangelogViewAllUpdates        string
	ChangelogExpandAll             string
	ChangelogCollapseAll           string

	// Developer Options
	DevTitle                 string
	DevHint                  string
	DevIconTest              string
	DevIconTestHint          string
	DevToastTest             string
	DevToastTestHint         string
	DevToastBtnSuccess       string
	DevToastBtnInfo          string
	DevToastBtnWarning       string
	DevToastBtnError         string
	DevToastBtnSingle        string
	DevToastBtnAction        string
	DevToastBtnLong          string
	DevToastBtnStack         string
	DevToastBtnClear         string
	DevToastInfoTitle        string
	DevToastSuccessMsg       string
	DevToastInfoMsg          string
	DevToastWarningMsg       string
	DevToastErrorMsg         string
	DevToastSingleTitle      string
	DevToastActionTitle      string
	DevToastActionMsg        string
	DevToastActionBtn        string
	DevToastActionClickedMsg string
	DevToastLongTitle        string
	DevToastLongMsg          string
	DevExtractFailed         string
	DevExtractFailedMsg      string
	DevFileName              string
	DevFileDesc              string
	DevFileVersion           string
	DevMethod1               string
	DevMethod1Desc           string
	DevMethod2               string
	DevMethod2Desc           string
	DevMethod3               string
	DevMethod3Desc           string
	DevButtonWithIcon        string
	DevIconHint              string
	DevHide                  string
	DevHiddenFeature         string
	DevHiddenFeatureMsg      string
	DevHiddenButton          string

	// Tile Launcher
	NavLauncher                        string
	LauncherPopoutTooltip              string
	LauncherWindowTitle                string
	TrayOpenLauncherFmt                string
	TrayShowMainWindow                 string
	TrayQuit                           string
	LauncherTitle                      string
	LauncherOpenFloating               string
	LauncherNewGroup                   string
	LauncherHiddenApps                 string
	LauncherHiddenAppsFmt              string
	LauncherSearchPlaceholder          string
	LauncherKeyboardHint               string
	LauncherOverlayHint                string
	LauncherDefaultGroup               string
	LauncherEmptyTitle                 string
	LauncherEmptyHint                  string
	LauncherNoSearchResults            string
	LauncherPinOverlay                 string
	LauncherUnpinOverlay               string
	LauncherOpenMainWindow             string
	LauncherGroupRename                string
	LauncherGroupDelete                string
	LauncherGroupMoveUp                string
	LauncherGroupMoveDown              string
	LauncherGroupCollapse              string
	LauncherGroupExpand                string
	LauncherGroupNameLabel             string
	LauncherGroupNamePlaceholder       string
	LauncherGroupNameEmptyErr          string
	LauncherGroupCreateTitle           string
	LauncherGroupRenameTitle           string
	LauncherGroupDropEmptyHint         string
	LauncherTileSize                   string
	LauncherTileSizeSmall              string
	LauncherTileSizeMedium             string
	LauncherTileSizeWide               string
	LauncherTileSizeLarge              string
	LauncherTileCustomize              string
	LauncherTileMoveToGroup            string
	LauncherTileMoveEarlier            string
	LauncherTileMoveLater              string
	LauncherTileHide                   string
	LauncherTileUnhide                 string
	LauncherTileUnpin                  string
	LauncherTileShowInLauncher         string
	LauncherTileHideInLauncher         string
	LauncherTileCustomTitle            string
	LauncherTileLabelField             string
	LauncherTileLabelPlaceholder       string
	LauncherTileColorField             string
	LauncherTileColorDefault           string
	LauncherTileColorAccent            string
	LauncherTileColorCustom            string
	LauncherTilePreview                string
	LauncherGridColsFmt                string
	LauncherFolderDefaultName          string
	LauncherFolderMergeHint            string
	LauncherFolderUnpack               string
	LauncherFolderClose                string
	LauncherPinPresetMenu              string
	LauncherPinPresetToolbar           string
	LauncherPinPresetEmptyTip          string
	LauncherPinPresetAction            string
	LauncherUnpinPresetAction          string
	LauncherPinPresetSaveFirst         string
	LauncherPresetBadgeTipFmt          string
	LauncherHiddenModalTitle           string
	LauncherHiddenModalEmpty           string
	LauncherHiddenRestoreAll           string
	LauncherHiddenRestore              string
	SettingsLauncher                   string
	SettingsLauncherEnabled            string
	SettingsLauncherEnabledDesc        string
	SettingsLauncherHotkey             string
	SettingsLauncherHotkeyDesc         string
	SettingsLauncherHotkeyCustom       string
	SettingsLauncherHotkeyListening    string
	SettingsLauncherHotkeyRecordHint   string
	SettingsLauncherHotkeyNeedMod      string
	SettingsLauncherHotkeyCustomHolder string
	SettingsLauncherHotkeyInvalid      string
	SettingsLauncherHotkeyConflictFmt  string
	SettingsLauncherHotkeySaved        string
	SettingsLauncherHideOnLaunch       string
	SettingsLauncherHideOnLaunchDesc   string
	SettingsLauncherHideOnBlur         string
	SettingsLauncherHideOnBlurDesc     string
	SettingsCloseToTray                string
	SettingsCloseToTrayDesc            string
	SettingsCloseToTrayMinimize        string
	SettingsCloseToTrayQuit            string
	SettingsLauncherGridCols           string
	SettingsLauncherGridColsDesc       string
	SettingsLauncherTestOpen           string

	// External Folder Shortcuts
	HomeAddSoftwareItem             string
	HomeAddExternalFolderItem       string
	HomeAddExternalFolderBtn        string
	FilterExternal                  string
	FilterAllExternalFolders        string
	FilterExternalFolderTipFmt      string
	FilterExternalFolderAllTip      string
	HomeExternalBadge               string
	HomeExternalTooltipFmt          string
	HomeExternalPathMissing         string
	HomeCannotLaunchMissingExt      string
	TileRenameExternal              string
	RemoveShortcut                  string
	DeleteExternalTitleFmt          string
	DeleteExternalHint              string
	RenameExternalTitle             string
	RenameExternalHint              string
	RenameExternalLabel             string
	RenameExternalPlaceholder       string
	RenameExternalSuccess           string
	RenameExternalFailedFmt         string
	SwSetExternalBadge              string
	SwSetExternalRootLabel          string
	SwSetDangerExternalDesc         string
	ExtFolderModalTitle             string
	ExtFolderPickTitle              string
	ExtFolderChangeDir              string
	ExtFolderModeByDir              string
	ExtFolderModeByExe              string
	ExtFolderDepthFmt               string
	ExtFolderSearchPlaceholder      string
	ExtFolderSelectAll              string
	ExtFolderDeselectAll            string
	ExtFolderStatsFmt               string
	ExtFolderScanning               string
	ExtFolderEmptyTitle             string
	ExtFolderEmptyHint              string
	ExtFolderAlreadyAdded           string
	ExtFolderRootDirLabel           string
	ExtFolderPlacementLabel         string
	ExtFolderPlacementNewGroup      string
	ExtFolderPlacementDefault       string
	ExtFolderPlacementHidden        string
	ExtFolderGroupNamePlaceholder   string
	ExtFolderImportBtnFmt           string
	ExtFolderImportSuccessFmt       string
	ExtFolderImportSkippedFmt       string
	ExtFolderImportModeShortcut     string
	ExtFolderImportModeManaged      string
	ExtFolderModeShortcutDesc       string
	ExtFolderModeManagedDesc        string
	ExtFolderManagedModalTitle      string
	ExtFolderManagedScanning        string
	ExtFolderManagedNameLabel       string
	ExtFolderManagedNamePlaceholder string
	ExtFolderManagedExeLabel        string
	ExtFolderManagedExeCountFmt     string
	ExtFolderManagedNoExeTitle      string
	ExtFolderManagedNoExeHint       string
	ExtFolderManagedFlattenHintFmt  string
	ExtFolderManagedArchiveCb       string
	ExtFolderManagedTargetDirFmt    string
	ExtFolderManagedTargetArchFmt   string
	ExtFolderManagedCopyNote        string
	ExtFolderManagedAddBtn          string
	ExtFolderManagedProcessing      string
	ExtFolderManagedPacking         string
	LauncherAddExternalFolder       string

	// Batch Management (Home & Launcher)
	BatchManage                    string
	BatchSelectedCountFmt          string
	BatchSelectAll                 string
	BatchSelectVisible             string
	BatchInvertSelection           string
	BatchClearSelection            string
	BatchSelectGroup               string
	BatchDeselectGroup             string
	BatchLauncherActions           string
	BatchMoveToGroup               string
	BatchNewGroupAndMove           string
	BatchShowInLauncher            string
	BatchHideInLauncher            string
	BatchAddToStartMenu            string
	BatchDeleteBtn                 string
	BatchDeleteTitleFmt            string
	BatchDeleteSummaryFmt          string
	BatchDeleteNormalDirCb         string
	BatchDeleteNormalArchCb        string
	BatchDeletePortableDataCb      string
	BatchDeleteExternalSafeNoteFmt string
	BatchDeleteDoneFmt             string
	BatchDeletePartialFmt          string
	BatchStartMenuDoneFmt          string
	BatchStartMenuNoneValid        string
	BatchMovedToGroupFmt           string
	BatchShownInLauncherFmt        string
	BatchHiddenInLauncherFmt       string
	BatchTileSize                  string
	BatchTileColor                 string
	BatchMergeFolder               string
	BatchMergeFolderDoneFmt        string
	BatchMergeFolderNeedTwo        string
	BatchNewGroupTitle             string
	BatchColorPresets              [10]string

	// 刷新后的软件维护与外部文件夹变更检查
	HomeExecutableMissing                string
	MaintenanceModalTitle                string
	MaintenanceSummaryInvalidAndAddedFmt string
	MaintenanceSummaryInvalidOnlyFmt     string
	MaintenanceSummaryAddedOnlyFmt       string
	MaintenanceBadgeInvalidFmt           string
	MaintenanceBadgeAddedFmt             string
	MaintenanceSectionInvalidFmt         string
	MaintenanceSectionAddedFmt           string
	MaintenanceRootMissingBanner         string
	MaintenanceIssueExtRootMissing       string
	MaintenanceIssueExtDirMissing        string
	MaintenanceIssueExtExeMissing        string
	MaintenanceIssueManagedDirMissing    string
	MaintenanceIssueManagedExeMissing    string
	MaintenanceActionRepairExe           string
	MaintenanceActionRemoveLink          string
	MaintenanceActionRemoveRecord        string
	MaintenanceActionRehost              string
	MaintenanceActionIgnore              string
	MaintenanceActionIgnoreTip           string
	MaintenanceIgnoreUncheckedCb         string
	MaintenanceFolderStatsFmt            string
	MaintenanceFolderRescanBtn           string
	MaintenanceFolderClearIgnoredFmt     string
	MaintenanceSafeRemoveNote            string
	MaintenancePathCleanupTag            string
	MaintenanceLaterBtn                  string
	MaintenanceApplyBtnFmt               string
	MaintenanceApplying                  string
	MaintenanceDoneRemovedFmt            string
	MaintenanceDoneRepairedFmt           string
	MaintenanceDoneAddedFmt              string
	MaintenanceDoneIgnoredFmt            string
	MaintenanceDonePartialFmt            string
	MaintenanceDonePrefix                string
	MaintenanceAllHealthyToast           string
	MaintenanceIgnoreOnlyBtn             string
	MaintenanceFolderNoAdded             string
	MaintenanceFolderRescanning          string
}

var zhStrings = Strings{
	AppName:      "绿驿管家",
	AppNameShort: "绿驿",
	Loading:      "加载中...",
	Unknown:      "未知",
	Success:      "成功",
	Error:        "错误",
	Warning:      "警告",
	Cancel:       "取消",
	Save:         "保存",
	Delete:       "删除",
	Edit:         "编辑",
	Confirm:      "确认",
	Close:        "关闭",
	ToastDismiss: "关闭提示",
	OK:           "确定",
	Yes:          "是",
	No:           "否",
	Retry:        "重试",
	Skip:         "跳过",
	Finish:       "完成",
	Apply:        "应用",
	Search:       "搜索",
	Refresh:      "刷新",
	Open:         "打开",
	Browse:       "浏览",
	Select:       "选择",
	Add:          "添加",
	Remove:       "移除",

	NavHome:             "主页",
	NavCatalog:          "软件库",
	NavArchive:          "归档管理",
	NavBackup:           "备份文件",
	NavSettings:         "设置",
	NavDeveloperOptions: "开发者选项",
	NavToggleTooltip:    "折叠导航栏",
	NavExpandTooltip:    "展开导航栏",

	LanguageChinese: "简体中文",
	LanguageEnglish: "English",
	TranslationByAI: "（AI翻译）",

	HomeManagedSoftware:        "已托管软件",
	HomeUnmanagedFolders:       "未托管文件夹",
	HomeSearchPlaceholder:      "搜索名称、路径或拼音首字母...",
	HomeListView:               "列表视图",
	HomeGridView:               "网格视图",
	HomeReorder:                "调整排序",
	HomeOpenInstallDir:         "打开安装目录",
	HomeScanCurrentDir:         "扫描当前目录软件",
	HomeNoSoftware:             "尚未添加任何软件",
	HomeNoSoftwareHint:         "点击右上角「添加」按钮，或将压缩包 / 可执行文件 / 文件夹直接拖入窗口。",
	HomeConfigureInstallFirst:  "尚未配置绿色软件安装目录",
	HomeGoToSettings:           "前往设置",
	HomeDropToAdd:              "松开以添加软件",
	HomeDropHint:               "支持 ZIP / TAR / GZ / BZ2 / XZ / RAR / 7Z 压缩包、可执行文件或外部软件文件夹",
	HomeUnknownFolder:          "未知文件夹",
	HomeUnknownArchiveFile:     "未知归档文件",
	HomeSoftwareDirDeleted:     "软件目录已删除",
	HomeRehost:                 "重新托管",
	HomeBackupArchive:          "备份归档",
	HomeArchiveFile:            "归档文件",
	HomeChangeExecutable:       "更改主程序",
	HomeScanning:               "正在扫描可执行程序...",
	HomeNoExecutableFound:      "未在安装目录中找到可执行程序",
	HomeOnlyOneExecutableFound: "当前仅发现一个可执行程序",
	HomeCopySuffix:             " - 副本",
	HomeNewSoftware:            "新软件",
	HomeProcessingFiles:        "正在处理文件，请稍候...",
	HomeInstallingSoftware:     "正在安装软件...",
	HomeCancellingOperation:    "正在取消操作...",
	HomeDeleting:               "正在删除，请稍候...",
	HomeRestoring:              "正在从归档/备份恢复，请稍候...",
	HomeMoveUp:                 "上移",
	HomeMoveDown:               "下移",
	HomeReorderHint:            "拖动条目或使用上下按钮调整顺序，点击「完成」保存。",
	HomeReorderSave:            "保存顺序",
	HomeMoreActions:            "更多操作",
	HomeLaunchFailedTitle:      "启动失败",
	HomeCannotLaunchTitle:      "无法启动软件",
	HomeCannotLaunchMissingDir: "安装目录不存在。您可以尝试使用「重新托管」从归档恢复。",
	HomeCannotLaunchNoArchive:  "安装目录不存在，且未找到归档文件。",
	HomeCannotLaunchNoExe:      "请确认该软件已托管并且已配置主程序路径。",
	HomeUnrecognizedDropTitle:  "无法识别的文件",
	HomeUnrecognizedDropMsg:    "请拖放支持的压缩包（ZIP/TAR/GZ/BZ2/XZ/RAR/7Z）或已在设置中允许的可执行文件类型。",
	HomeInstallDirNotConfig:    "安装目录未配置",
	HomeInstallDirNotConfigMsg: "请先在设置页面配置绿色软件安装目录。",
	HomeDirNotExistTitle:       "目录不存在",
	HomeCountUnmanagedFmt:      "%d 个未托管",
	FilterAll:                  "全部",
	FilterManaged:              "已托管",
	FilterUnmanaged:            "未托管",
	FilterLinked:               "已关联",
	FilterUnlinked:             "未关联",
	ClearFilter:                "清除筛选",
	NoMatchingResults:          "没有匹配的项目",
	NoMatchingResultsHint:      "尝试更改搜索关键词或重置当前筛选条件。",
	HomeVersionTooltipFmt:      "软件原生版本：%s",

	TileOpenFolder:           "打开软件文件夹",
	TileChangeFolder:         "修改软件文件夹",
	TileCreateBackup:         "创建备份",
	TileAddToStartMenu:       "添加到开始菜单",
	TileOpenArchiveFolder:    "打开归档文件夹",
	TileLaunchOther:          "启动其他程序",
	TileArchiveExists:        "归档文件存在",
	TileArchiveNotExists:     "归档文件不存在",
	TileBackupDetected:       "检测到备份",
	TileBackupNotDetected:    "未检测到备份",
	TileNoInstallDir:         "该软件未配置安装目录。",
	TileNoArchive:            "该软件未配置归档文件。",
	TileArchiveNotFound:      "找不到归档文件所在位置。",
	TileParentOpened:         "归档文件不存在，已打开归档所在目录。",
	TileNoExecutable:         "该软件未配置可执行文件路径。",
	TileInstallDirNotExists:  "安装目录不存在，无法创建备份。",
	TileCreatingBackup:       "正在创建备份...",
	TileBackupCreatedFmt:     "已创建备份：%s",
	TileCreateBackupFailed:   "创建备份失败。",
	TileAddedToStartMenuFmt:  "已将 \"%s\" 添加到开始菜单。",
	TileAddToStartMenuErrFmt: "添加到开始菜单失败：%s",
	TileChangeFolderTitle:    "修改软件文件夹",
	TileCurrentPath:          "当前路径：",
	TileNewFolderName:        "新文件夹名称：",
	TileNewFolderPlaceholder: "输入新的文件夹名称",
	TileSamePath:             "新路径与当前路径相同，无需更新。",
	TileFolderNotExist:       "当前软件文件夹不存在，无法迁移。",
	TileFolderExists:         "新文件夹已存在，请选择其他名称。",
	TileMigrating:            "正在迁移文件...",
	TileMigrateSuccess:       "软件文件夹已成功迁移。",
	TileMigrateFailedFmt:     "修改软件文件夹失败：%s",
	TileSoftwareSettings:     "软件设置",
	TileMoreSoftwareSettings: "更多·软件设置",
	TileViewHelp:             "查看程序帮助",
	TileAddToPath:            "注册到用户 Path",
	TileRemoveFromPath:       "从用户 Path 移除",
	TilePathBadge:            "PATH",
	TileArgsBadge:            "ARGS",
	TileEnvBadge:             "ENV",
	TilePortableBadge:        "隔离",
	TilePortableTooltipFmt:   "已开启便携数据隔离\n隔离目录：%s",
	TilePathTooltipFmt:       "已注册到系统用户 Path：\n%s",
	TileLaunchConfigTipFmt:   "启动配置：%s",

	SwSetTitleFmt:                 "软件设置 — %s",
	SwSetPathSection:              "系统用户 Path",
	SwSetPathDesc:                 "将 CLI 工具目录写入当前 Windows 用户 Path（新开终端生效）；移除托管时将自动清理失效条目。",
	SwSetPathRegistered:           "已注册",
	SwSetPathOutOfSync:            "需同步",
	SwSetPathUnregistered:         "未注册",
	SwSetPathRootTag:              "根目录",
	SwSetPathExeDirTag:            "主程序目录",
	SwSetPathMissingTag:           "目录不存在",
	SwSetPathRecommendedTag:       "推荐",
	SwSetPathAddSubdir:            "添加子目录...",
	SwSetPathClearChecked:         "清空勾选",
	SwSetPathRegisterBtn:          "一键注册到用户 Path",
	SwSetPathUpdateBtn:            "更新用户 Path",
	SwSetPathUnregisterBtn:        "从用户 Path 移除",
	SwSetPathSelectAtLeast1:       "请至少勾选一个要注册的目录。",
	SwSetPathRegisteredFmt:        "已将 %d 个目录同步至系统用户 Path（新终端生效）。",
	SwSetPathRemovedFmt:           "已从系统用户 Path 移除 %s。",
	SwSetArgsSection:              "自定义命令行启动参数",
	SwSetArgsPlaceholder:          "例如：--port 8080 --profile dev",
	SwSetArgsHint:                 "启动主程序（及添加到开始菜单的快捷方式）时将自动附加以上参数。",
	SwSetEnvSection:               "临时注入环境变量",
	SwSetEnvPlaceholder:           "每行一条 KEY=VALUE（支持 # 注释及 %INSTALL_DIR% / %EXE_DIR% / %PORTABLE_DATA_DIR% / %PATH%）\n例如：JAVA_HOME=%INSTALL_DIR%",
	SwSetEnvHint:                  "仅对通过 CarryDock 启动的子进程临时生效，不会污染系统或 CarryDock 自身环境。",
	SwSetPortableTitle:            "便携数据隔离",
	SwSetPortableEnabledTag:       "已开启",
	SwSetPortableDesc:             "启动时自动将 APPDATA、LOCALAPPDATA、USERPROFILE 与 HOME 重定向至独立目录，防止配置写入宿主机，换机或使用 U 盘时配置随身携带。",
	SwSetPortableDirLabel:         "隔离目录（留空则自动使用归档目录下的 _data）",
	SwSetPortableBrowse:           "浏览",
	SwSetPortableReset:            "恢复默认",
	SwSetPortableOpenDir:          "打开目录",
	SwSetPortablePickTitle:        "选择便携数据隔离目录",
	SwSetPortablePreviewTitle:     "启动时自动注入的环境变量",
	SwSetPortableOverrideNote:     "在「临时环境变量」中填写同名变量将覆盖上述默认值，并支持引用 %PORTABLE_DATA_DIR% 占位符。",
	SwSetPortableScopeTitle:       "原理说明与注意事项",
	SwSetPortableNotSandboxBadge:  "非沙箱",
	SwSetPortableScopeHow:         "• 工作原理：在启动子进程时重定向 USERPROFILE、APPDATA、LOCALAPPDATA、HOME 等环境变量，零侵入且无需管理员权限，适用于通过环境变量读取配置路径的软件及命令行/开发工具。",
	SwSetPortableScopeNotSandbox:  "• 重要提示：此功能不是沙箱，不会拦截底层文件或注册表读写。若程序通过 Windows Known Folder API、注册表（HKCU\\Software）、文档目录、ProgramData 或硬编码路径保存配置，仍可能向宿主机其他位置写入数据。",
	SwSetPortableScopeTip:         "• 补充建议：支持命令行指定配置目录的软件（如 Chromium/Electron 的 --user-data-dir）可配合「启动参数」进一步加强便携性；如需彻底隔离，建议使用专业沙箱工具。",
	SwSetPortableRunningTitleFmt:  "检测到该软件正在后台运行（%d 个进程）",
	SwSetPortableRunningDesc:      "部分软件关闭窗口后仍会常驻系统托盘或后台。单实例软件若未彻底退出，开启、关闭或修改数据隔离后再次启动仍会复用旧进程，导致隔离不生效。",
	SwSetPortableRunningProcsFmt:  "运行中的进程：%s",
	SwSetPortableKillBtn:          "结束后台进程",
	SwSetPortableRecheckBtn:       "重新检测",
	SwSetPortableNoRunningMsg:     "当前未检测到后台运行进程，启动时将直接应用隔离环境。",
	SwSetPortableCheckingMsg:      "正在检测后台进程...",
	SwSetPortableKillDoneFmt:      "已结束 %d 个后台进程",
	SwSetPortableKillPartialFmt:   "已结束 %d 个进程，%d 个结束失败（可能需要管理员权限或请手动从系统托盘退出）",
	SwSetPortableSavedRunningWarn: "设置已保存，但检测到软件仍在后台运行，请完全退出后重新启动以使数据隔离生效。",
	PortableLaunchWarnTitle:       "检测到软件正在后台运行",
	PortableLaunchWarnDescFmt:     "「%s」当前有 %d 个进程正在后台运行，可能仍在使用宿主机配置目录。单实例软件若直接启动通常会激活旧进程，导致便携数据隔离不生效。",
	PortableLaunchContinueBtn:     "仍然启动",
	PortableLaunchRestartBtn:      "结束后台进程并重新启动",
	SwSetClearLaunchConfig:        "清空启动配置",
	SwSetViewHelpBtn:              "查看帮助 (--help)",
	SwSetSavedToast:               "软件设置已保存。",
	SwSetUnsavedTitle:             "存在未保存的更改",
	SwSetUnsavedMessage:           "当前软件设置存在尚未保存的更改，关闭前要保存吗？",
	SwSetUnsavedSaveAndClose:      "保存并关闭",
	SwSetNavGeneral:               "常规管理",
	SwSetNavPath:                  "系统用户 Path",
	SwSetNavArgs:                  "启动参数",
	SwSetNavPresets:               "快捷启动方式",
	SwSetNavPortable:              "数据隔离",
	SwSetNavEnv:                   "临时环境变量",
	SwSetGeneralOverview:          "状态与快捷操作",
	SwSetInstallPathLabel:         "安装目录",
	SwSetArchivePathLabel:         "归档文件",
	SwSetMainExeSection:           "主程序设置",
	SwSetMainExeApplyBtn:          "设为默认主程序",
	SwSetMainExeUpdatedToast:      "主程序已更新。",
	SwSetRenameApplyBtn:           "重命名并迁移",
	SwSetDangerSection:            "移除或删除软件",
	SwSetDangerDesc:               "从托管列表中移除此软件，可在确认弹窗中选择是否同步删除安装目录或归档文件。",
	SwSetArgsTargetExe:            "目标程序",
	SwSetArgsMainTag:              "主程序",
	SwSetArgsAltSummary:           "已配置参数的其他程序",
	SwSetArgsPreviewLabel:         "启动命令预览",
	SwSetPresetsSection:           "快捷启动方式（启动其他程序菜单）",
	SwSetPresetsDesc:              "为不同的命令行参数配置快捷启动项，保存后将展示在主页「启动其他程序」菜单中；启动时自动继承临时环境变量。",
	SwSetPresetTargetExe:          "目标程序",
	SwSetPresetFollowMainFmt:      "跟随主程序（%s）",
	SwSetPresetNameLabel:          "快捷启动名称",
	SwSetPresetArgsLabel:          "命令行启动参数",
	SwSetPresetNamePlaceholder:    "例如：开发模式、无痕模式",
	SwSetPresetArgsPlaceholder:    "例如：--port 8080 --dev（留空则无参数）",
	SwSetPresetAddBtn:             "添加到菜单",
	SwSetPresetUpdateBtn:          "更新",
	SwSetPresetEdit:               "编辑快捷启动",
	SwSetPresetMoveUp:             "上移",
	SwSetPresetMoveDown:           "下移",
	SwSetPresetNameRequired:       "请输入快捷启动名称。",
	SwSetPresetNoArgs:             "（无参数）",
	SwSetPresetEmpty:              "尚未添加快捷启动方式。",

	HelpTitleFmt:        "程序帮助 — %s",
	HelpTargetExe:       "目标程序",
	HelpArgsPlaceholder: "输入帮助参数，例如 --help、-h、/? 或留空",
	HelpRunBtn:          "运行",
	HelpStopBtn:         "停止",
	HelpRunning:         "执行中...",
	HelpRunningCmdFmt:   "正在执行：%s",
	HelpExitCodeFmt:     "退出码 %d · %s",
	HelpTimedOutBadge:   "执行超时",
	HelpCanceledBadge:   "已停止",
	HelpErrorBadge:      "执行失败",
	HelpTimedOutHint:    "执行超过 10 秒已自动终止。该程序可能不支持命令行帮助，或为图形界面程序。",
	HelpCanceledHint:    "命令已被手动停止。",
	HelpTruncatedHint:   "输出内容超过 256 KB，已截断尾部内容。",
	HelpEmptyOutput:     "程序未输出任何帮助信息。可尝试切换 -h、/? 等参数，或确认该程序支持命令行帮助。",
	HelpCopyOutput:      "复制输出",
	HelpCopiedToast:     "已复制帮助内容到剪贴板。",
	HelpNoExecutable:    "该软件未配置可执行程序或安装目录不存在。",

	DupDetected:           "检测到重复",
	DupHelpFmt:            "软件名称「%s」与现有项目冲突。请选择如何继续：",
	DupExistingFmt:        "已托管软件：%s（%s）",
	DupInstallDirFmt:      "安装目录已存在：%s",
	DupArchiveFmt:         "归档文件已存在：%s",
	DupRenameHint:         "输入新名称以重命名并添加：",
	DupRenameAdd:          "重命名并添加",
	DupOverwrite:          "覆盖",
	DupBackupOverwrite:    "备份并覆盖",
	DupCurrentVersionFmt:  "当前软件版本：%s",
	DupIncomingVersionFmt: "待导入文件版本：%s",
	DupVersionCompareFmt:  "版本对比：%s → %s",
	DupVersionSameSuffix:  "（版本相同）",
	DupUpdateTitle:        "发现新版本",
	DupUpdateHelpFmt:      "检测到「%s」的新版本，是否替换当前已安装的旧版本？",
	DupReplaceTitle:       "检测到已安装软件",
	DupReplaceHelpFmt:     "待导入文件与已托管软件「%s」属于同一软件，是否替换现有版本？",
	DupIncomingFileFmt:    "待导入文件：%s",
	DupIncomingFolderFmt:  "待导入文件夹：%s",
	DupOldInstallDirFmt:   "原安装目录：%s",
	DupVersionOlderSuffix: "（低于当前版本）",
	DupKeepBothHint:       "如需保留旧版本并作为独立软件添加，可修改名称：",
	DupKeepBothAdd:        "保留旧版并添加",
	DupReplace:            "替换旧版本",
	DupBackupReplace:      "备份并替换",

	DeleteSoftwareFmt:        "删除 %s",
	DeleteUnmanagedFmt:       "您确定要删除这个%s吗？此操作不可恢复。",
	DeleteManagedHint:        "您确定要删除此软件吗？此操作将从托管列表中移除该软件。",
	DeleteInstallDir:         "同时删除安装目录",
	DeleteArchive:            "同时删除归档文件",
	DeletePortableData:       "同时删除数据隔离文件夹",
	DeleteBackupHintMsg:      "确定要删除此备份吗？它可能已关联到已托管软件。",
	DeletePathCleanupHintFmt: "移除托管时将自动从系统用户 Path 清理该软件已注册的 %d 个目录。",

	ScanArchiveTitle:       "扫描并归档",
	ScanArchiveHintFmt:     "扫描「%s」中的所有子目录并将其纳入托管？",
	ScanArchiveBackupOnFmt: "新备份将保存到：%s",
	ScanArchiveBackupOff:   "将不会创建备份 ZIP。",
	ScanArchiveToggle:      "为未匹配旧归档的软件创建备份",
	ScanArchiveToggleHint:  "如果启用，将为每个没有对应归档的子目录创建带时间戳的 ZIP 备份。",
	ScanArchiveStart:       "开始扫描",
	ScanScanning:           "正在扫描...",
	ScanProgressFmt:        "%d / %d（%d%%）",
	ScanCurrentFmt:         "当前：%s",
	ScanSummaryTitle:       "扫描完成",
	ScanSummaryInstallFmt:  "安装目录：%s",
	ScanSummaryArchiveFmt:  "备份目录：%s",
	ScanSummaryTotalFmt:    "共处理：%d",
	ScanSummaryArchivedFmt: "成功处理：%d",
	ScanSummarySkippedFmt:  "已跳过：%d",
	ScanSummaryFailedFmt:   "失败：%d",
	ScanSummaryMoreFmt:     "还有 %d 个失败项...",
	AssocFoundFmt:          "发现 %d 个可关联归档",
	AssocHint:              "以下安装目录在归档目录中存在疑似对应的压缩包，请选择是否关联：",
	AssocSkipAll:           "全部跳过",
	AssocApply:             "应用关联",
	AssocNoMatchKeepBackup: "（不关联）",

	ArchiveTitle:             "归档管理",
	BackupTitle:              "备份文件",
	ArchiveFiles:             "归档文件",
	ArchiveNoArchiveFiles:    "暂无归档文件",
	ArchiveNoArchiveHint:     "添加或归档软件后，归档文件将显示在这里。",
	ArchiveBackupFiles:       "备份文件",
	ArchiveNoBackupFiles:     "暂无备份文件",
	BackupNoBackupHint:       "点击右上角「创建备份」为已托管软件创建备份。",
	ArchiveOpenArchiveDir:    "打开归档目录",
	ArchiveOpenBackupDir:     "打开备份目录",
	ArchiveLinked:            "已关联",
	ArchiveUnlinked:          "未关联",
	ArchiveManualLink:        "手动关联",
	ArchiveRestore:           "还原",
	ArchiveCreateBackup:      "创建备份",
	ArchiveCreatingBackup:    "正在创建备份...",
	ArchiveBackupCreatedFmt:  "已创建备份：%s",
	ArchiveDeleteArchive:     "删除归档",
	ArchiveDeleteBackup:      "删除备份",
	ArchiveDeleteArchiveHint: "确定要删除此归档文件吗？",
	ArchiveDeleteBackupHint:  "确定要删除此备份文件吗？相关软件的备份关联也会同步清除。",
	ArchiveNoAvailableSw:     "无可用软件",
	ArchiveNoAvailableSwHint: "当前没有已托管的软件，请先添加软件。",
	ArchiveLinkArchive:       "关联归档到软件",
	ArchiveLinkBackup:        "关联备份到软件",
	ArchiveLinkAction:        "关联",
	ArchiveLinkSuccess:       "归档已成功关联到软件。",
	ArchiveUnlinkAction:      "取消关联",
	ArchiveUnlinkSuccess:     "已取消关联。",
	ArchiveDuplicateMsg:      "目标安装目录或归档已存在，是否先备份现有目录后再覆盖还原？",
	ArchiveBackupAndRestore:  "备份并还原",
	ArchiveRevealInExplorer:  "在资源管理器中显示",
	ArchiveSearchPlaceholder: "搜索归档名或拼音首字母...",
	BackupSearchPlaceholder:  "搜索备份名或拼音首字母...",

	DialogSelectExecutable: "选择主程序可执行文件",
	DialogNoExecutable:     "未找到可执行文件",

	SettingsTitle:                    "设置",
	SettingsBack:                     "返回",
	SettingsNavGeneral:               "常规",
	SettingsNavGeneralDesc:           "配置界面语言、窗口关闭行为、开机自启与 GitHub 下载镜像",
	SettingsNavStorage:               "存储与路径",
	SettingsNavStorageDesc:           "管理软件安装目录、归档目录、便携相对路径与数据快照",
	SettingsNavArchive:               "归档与识别",
	SettingsNavArchiveDesc:           "配置压缩包解压策略、7-Zip 环境与可执行文件扫描规则",
	SettingsNavAppearance:            "外观",
	SettingsNavAppearanceDesc:        "自定义界面字体、浅色/深色主题与主题强调色",
	SettingsNavLauncher:              "磁贴启动器",
	SettingsNavLauncherDesc:          "配置全局呼出快捷键、悬浮面板自动隐藏与网格列数",
	SettingsNavLabs:                  "实验室",
	SettingsNavLabsDesc:              "体验尚在持续完善的实验性功能，按需开启或关闭",
	SettingsNavAbout:                 "关于与日志",
	SettingsNavAboutDesc:             "查看版本信息、检查应用更新及管理运行日志",
	SettingsGeneralCard:              "常规与系统",
	SettingsNetworkCard:              "网络与下载",
	SettingsLabsHintTitle:            "实验性功能说明",
	SettingsLabsHintDesc:             "实验室中的功能仍在持续打磨，默认关闭。你可以随时按需启用或停用，关闭不会影响已托管的软件与本地数据。",
	SettingsLabsBadge:                "实验性",
	SettingsLabsCatalogCard:          "软件库",
	SettingsLabsCatalogToggle:        "启用软件库",
	SettingsLabsCatalogToggleDesc:    "在侧边栏显示「软件库」入口，支持浏览与安装在线软件包、管理远程源及拖入 .cdpkg.json / .cdbundle.json 清单",
	SettingsLabsCatalogEnabledToast:  "已启用软件库，可在左侧导航栏进入",
	SettingsLabsCatalogDisabledToast: "已关闭软件库",
	SettingsDevHint:                  "提示",
	SettingsDevHintContent:           "目前为开发版本，如遇异常请反馈。",
	SettingsStorage:                  "存储",
	SettingsUseRelativePaths:         "相对路径模式（U 盘 / 移动硬盘）",
	SettingsUseRelativePathsDesc:     "将安装目录、归档目录及所有软件启动项基于 CarryDock.exe 所在位置保存为相对路径，拷入 U 盘即可在任意电脑直接运行",
	SettingsRelativeBaseDirFmt:       "基准目录：%s",
	SettingsRelativeResolvedPathFmt:  "实际路径：%s",
	SettingsRelativeCrossDriveHint:   "当前路径与程序不在同一盘符，将保留为绝对路径；移至同一盘符下可自动转为相对路径。",
	SettingsRelativeCrossDriveToast:  "路径已保存，但与程序不在同一盘符，暂保留为绝对路径。",
	SettingsRelativeConvertNow:       "立即同步转换",
	SettingsRelativeEnabledToastFmt:  "已开启相对路径模式，共转换 %d 项配置与 %d 项软件路径。",
	SettingsRelativeEnabledSimple:    "已开启相对路径模式，后续路径将基于程序所在目录保存。",
	SettingsRelativeDisabledToastFmt: "已关闭相对路径模式，共恢复 %d 项配置与 %d 项软件路径为绝对路径。",
	SettingsRelativeDisabledSimple:   "已关闭相对路径模式，后续路径将保存为绝对路径。",
	SettingsRelativePartialTitle:     "部分路径保留为绝对路径",
	SettingsRelativePartialBodyFmt:   "已开启相对路径模式，但有 %d 项设置路径与 %d 项软件路径因与 CarryDock.exe 不在同一盘符，仍保留为绝对路径。",
	SettingsRelativeInstallHolder:    "输入或选择安装目录（如 .\\Apps 或 .）",
	SettingsRelativeArchiveHolder:    "留空默认使用安装目录下的 ~archives（可填如 .\\~archives）",
	SettingsInstallPath:              "绿色软件安装目录",
	SettingsInstallPathHolder:        "输入或选择绿色软件安装目录",
	SettingsSaveInstallPath:          "保存安装路径",
	SettingsInstallPathSaved:         "安装路径已保存。",
	SettingsArchivePath:              "软件归档目录（可选，默认使用安装目录下的 ~archives）",
	SettingsArchivePathHolder:        "留空则默认使用安装目录下的 ~archives",
	SettingsSaveArchivePath:          "保存归档路径",
	SettingsArchivePathSaved:         "归档路径已保存。",
	SettingsConfigFilePath:           "配置文件位置",
	SettingsOpenFileLocation:         "打开位置",
	SettingsArchiveHandling:          "归档处理",
	SettingsRemoveNested:             "解压后移除多余嵌套目录",
	SettingsRemoveNestedDesc:         "如果压缩包内仅有一个顶层文件夹，自动将其内容上移",
	SettingsSaveArchiveHandling:      "保存归档处理设置",
	SettingsArchiveHandlingSaved:     "归档处理设置已保存。",
	SettingsTest7Zip:                 "检测 7-Zip 路径",
	SettingsTest7ZipDesc:             "检查系统中是否已安装 7-Zip（用于解压 RAR 与 7Z 文件）",
	SettingsTest7ZipTitle:            "7-Zip 路径检测结果",

	CatalogTitle:                     "软件库",
	CatalogSubtitle:                  "支持 CarryDock 原生源、Scoop Bucket 与本地 SPS 离线包",
	CatalogSearchPlaceholder:         "搜索名称、ID、简介、标签或拼音首字母...",
	CatalogFilterAll:                 "全部",
	CatalogFilterInstalled:           "已安装",
	CatalogFilterUpdates:             "有更新",
	CatalogFilterPortable:            "纯便携",
	CatalogSourceAll:                 "全部已启用源",
	CatalogSyncBtn:                   "刷新索引",
	CatalogSyncing:                   "正在同步...",
	CatalogManageSources:             "管理源",
	CatalogImportFile:                "导入清单",
	CatalogEmptyTitle:                "尚未启用任何软件库源",
	CatalogEmptyDesc:                 "你可以一键启用 Scoop 预设源、添加 CarryDock 原生源，或直接将 .cdpkg.json / .sps / Scoop .json / 离线 .zip 拖入窗口。",
	CatalogEnableScoopMain:           "一键启用 Scoop Main",
	CatalogNoMatch:                   "未找到匹配的软件包",
	CatalogBadgeInstalled:            "已安装",
	CatalogBadgeInstalledNoVersion:   "已安装（未记录版本）",
	CatalogVersionUntrackedHint:      "已通过名称匹配到本机已托管软件，但缺少版本元数据，需先从软件库执行一次安装/原地升级写入版本元数据后方可检测更新",
	CatalogVersionUntrackedTitle:     "已安装但未记录软件库版本元数据",
	CatalogVersionUntrackedDesc:      "该软件可能是手工拖入纳管的（按名称匹配到已安装），尚未保存软件库版本号，无法自动检测更新。请点击下方「原地升级（保护数据）」先从软件库执行一次安装/原地升级以写入版本元数据。",
	CatalogBadgeUpdateFmt:            "可更新 %s → %s",
	CatalogBadgePartial:              "含脚本提示",
	CatalogBadgeUnsupported:          "暂不支持",
	CatalogBadgePortable:             "纯便携",
	CatalogDetailTitle:               "软件包详情",
	CatalogInstallBtn:                "下载并安装",
	CatalogUpgradeBtn:                "原地升级（保护数据）",
	CatalogExportBtn:                 "导出 .cdpkg.json",
	CatalogExportSaved:               "已导出 CarryDock 原生清单",
	CatalogHashVerified:              "已配置完整性哈希校验",
	CatalogHashMissing:               "未提供哈希校验（请确认下载来源可信）",
	CatalogPlainHTTPWarn:             "包含明文 HTTP 下载链接，传输过程未加密",
	CatalogScriptsWarnTitle:          "检测到 Scoop 脚本（已安全拦截，不会自动执行）",
	CatalogScriptsWarnDesc:           "出于安全考虑 CarryDock 仅解压文件并保留数据，不会运行以下脚本，请按需参考：",
	CatalogPersistTitle:              "升级保留数据（原子迁出/迁回）",
	CatalogFirstInstallTitle:         "首次安装自动初始化",
	CatalogPortablePresetOn:          "清单建议开启 CarryDock 环境变量数据隔离",
	CatalogArtifactsTitle:            "下载构建物",
	CatalogNotesTitle:                "注意事项",
	CatalogInstallingFmt:             "正在处理 (%d/%d): %s",
	CatalogInstallDone:               "软件包安装完成并已纳管",
	CatalogUpgradeDone:               "软件已原地升级完成，保留数据已恢复",
	CatalogSourcesTitle:              "管理软件库源",
	CatalogPresetsTitle:              "推荐预设源（按需启用）",
	CatalogCustomSourcesTitle:        "自定义源",
	CatalogAddSourceTitle:            "添加软件库源",
	CatalogSourceKindNative:          "CarryDock 原生源",
	CatalogSourceKindScoop:           "Scoop Bucket",
	CatalogSourceKindSPS:             "本地 SPS 包",
	CatalogSourceNamePlaceholder:     "源显示名称（如 My Tools）",
	CatalogSourceLocationPlaceholder: "HTTPS catalog.json / GitHub owner/repo / 本地目录或 .zip",
	CatalogSourceBranchPlaceholder:   "分支（默认 master）",
	CatalogSourceAddBtn:              "添加并同步",
	CatalogSourceSyncDoneFmt:         "已同步 %s（共 %d 个软件包）",
	CatalogSourceSyncedCountFmt:      "%d 个软件",
	CatalogSourceNotSynced:           "尚未同步",
	CatalogMirrorLabel:               "GitHub 下载镜像前缀",
	CatalogMirrorDesc:                "可选，下载应用更新、同步仓库或拉取 GitHub 资源时自动拼接前缀（留空直连）",
	CatalogMirrorPlaceholder:         "例如 https://gh-proxy.com/",
	CatalogMirrorSaved:               "已保存 GitHub 镜像配置",
	CatalogDropSourceTitle:           "检测到软件库源",
	CatalogDropSourceMsgFmt:          "文件「%s」识别为 %s 软件库包，是否添加为本地软件库源并立即同步浏览？",
	CatalogDropSourceAddBtn:          "添加为软件库源",
	CatalogCancelSyncBtn:             "取消同步",
	CatalogSyncMultiFailTitle:        "部分软件库源同步失败",
	CatalogUpdateAllFmt:              "全部更新 (%d)",
	CatalogQueueBannerFmt:            "后台任务 (%d/%d)：%s",
	CatalogQueueCancelAll:            "取消全部",
	CatalogQueueDoneFmt:              "已完成 %d 个软件包的安装/更新",
	CatalogQueuePartialFailTitle:     "部分软件包安装/更新失败",
	CatalogQueuePartialFailFmt:       "成功 %d 个，失败 %d 个：\n%s",
	CatalogQueueEnqueuedFmt:          "已将 %d 个可更新软件加入安装队列",
	CatalogInstallingStage:           "正在解压并安装...",
	CatalogCheckUpdateBtn:            "检查更新",
	CatalogCheckingUpdate:            "正在检查...",
	CatalogUpToDate:                  "已是最新版本",
	CatalogUpdateFoundFmt:            "发现新版本 v%s，已更新下载信息",
	CatalogBrowseFolder:              "选择目录",
	CatalogHideToBackground:          "后台运行",
	CatalogCategoryAll:               "全部分类",
	CatalogCategoryUncategorized:     "未分类",
	CatalogCategoryDevelopment:       "开发工具",
	CatalogCategoryCLI:               "命令行终端",
	CatalogCategoryNetwork:           "网络传输",
	CatalogCategoryMedia:             "影音图像",
	CatalogCategorySystem:            "系统工具",
	CatalogCategoryUtility:           "实用工具",
	CatalogCategoryArchive:           "压缩备份",
	CatalogCategoryEditor:            "文本办公",
	CatalogCategorySecurity:          "安全隐私",
	CatalogCategoryGame:              "游戏娱乐",
	CatalogSortDefault:               "默认排序",
	CatalogSortName:                  "名称 A-Z",
	CatalogSortInstalled:             "已安装优先",
	CatalogSortCompat:                "纯便携优先",
	CatalogSortSizeDesc:              "体积从大到小",
	CatalogSortSizeAsc:               "体积从小到大",
	CatalogDetailSizeFmt:             "安装包 %s",
	CatalogDetailSizeProbing:         "获取体积中...",
	CatalogSyncProgressFmt:           "正在同步：%s...",
	CatalogSyncProgressBytesFmt:      "正在同步：%s（%s）",
	CatalogRowActionInstall:          "安装",
	CatalogRowActionUpgrade:          "更新",
	CatalogRowActionLaunch:           "启动",
	CatalogBadgeInstalling:           "安装中",
	CatalogBadgeQueued:               "排队中",
	CatalogInstallOptionsTitle:       "安装选项",
	CatalogArchLabel:                 "目标架构",
	CatalogCustomNameLabel:           "自定义名称",
	CatalogCustomNamePlaceholder:     "留空默认使用软件名称",
	CatalogRetainArchiveOpt:          "本次保留下载归档",
	CatalogBackupBeforeUpgradeOpt:    "升级前先创建一份本地备份",
	CatalogBindVersionBtnFmt:         "直接绑定为当前版本 v%s",
	CatalogBindVersionBtn:            "绑定到此软件库条目",
	CatalogBindVersionDoneFmt:        "已将「%s」绑定至软件库版本 %s",
	CatalogOpenFolderBtn:             "打开目录",
	CatalogViewInCatalog:             "在软件库中查看",
	CatalogSourceMetaFmt:             "软件库：%s · %s",
	CatalogSourceEditTitle:           "编辑自定义源",
	CatalogSourceSaveBtn:             "保存修改",
	CatalogSourceCancelEdit:          "取消编辑",
	CatalogSourceSyncedAtFmt:         "上次同步：%s",
	CatalogSourceViewError:           "查看错误",
	CatalogSourceErrorDetailTitle:    "软件库源同步错误详情",
	CatalogSourceLocNativeHint:       "HTTPS catalog.json URL / 本地目录 / 离线 .zip",
	CatalogSourceLocScoopHint:        "GitHub owner/repo、仓库 URL 或本地 Bucket 目录/.zip",
	CatalogSourceLocSPSHint:          "仅支持本地 .sps 目录或离线 SyMenuSuite .zip",
	CatalogSourceSPSNoHTTPErr:        "SPS 源仅支持导入本地 .sps 目录或离线 .zip，不支持 HTTP/HTTPS 链接",
	CatalogSourceSavedToast:          "已更新软件库源配置",
	CatalogQueueWaitingUser:          "等待用户确认主程序或重名处理...",
	CatalogGitHubTokenLabel:          "GitHub API Token（可选）",
	CatalogGitHubTokenDesc:           "可选，填写只读 Personal Access Token 可将单包 Release 更新探测限额从 60 次/小时提升至 5000 次/小时（本机使用 Windows DPAPI 加密存储）",
	CatalogGitHubTokenPlaceholder:    "例如 ghp_xxxx 或 github_pat_xxxx（留空匿名访问）",
	CatalogGitHubTokenSaved:          "已保存 GitHub API Token",
	CatalogGitHubTokenShow:           "显示",
	CatalogGitHubTokenHide:           "隐藏",
	CatalogReleaseNotesTitle:         "版本更新日志",

	SettingsAutoStart:              "开机自动启动",
	SettingsAutoStartDesc:          "登录 Windows 时自动运行绿驿管家（默认关闭）",
	SettingsAutoStartSilent:        "开机时静默启动到托盘",
	SettingsAutoStartSilentDesc:    "开机自启时不弹出主窗口，仅在系统托盘后台待命以便快捷键随时呼出",
	SettingsAutoStartEnabledToast:  "已开启开机自动启动",
	SettingsAutoStartDisabledToast: "已关闭开机自动启动",
	SettingsSnapshotTitle:          "便携数据与配置快照",
	SettingsSnapshotDesc:           "一键打包或还原所有托管软件的便携隔离数据（_data）与持久化配置，方便跨设备换机迁移",
	SettingsSnapshotExport:         "导出快照",
	SettingsSnapshotImport:         "还原快照",
	SettingsSnapshotExporting:      "正在导出便携数据快照...",
	SettingsSnapshotImporting:      "正在还原便携数据快照...",
	SettingsSnapshotExportDoneFmt:  "已导出 %d 款软件的数据快照（隔离目录 %d 个，持久化项 %d 个）",
	SettingsSnapshotImportDoneFmt:  "已还原 %d 款软件的数据快照（隔离目录 %d 个，持久化项 %d 个，跳过 %d 项）",
	SettingsSnapshotPickSaveTitle:  "导出便携数据快照",
	SettingsSnapshotPickOpenTitle:  "选择便携数据快照文件",

	TileRunAsAdmin:                    "以管理员身份运行",
	TileRunAsAdminBadge:               "管理员",
	TileRunAsAdminTip:                 "默认以管理员身份运行（UAC）",
	TileAddToDesktop:                  "发送到桌面快捷方式",
	TileAddedToDesktopFmt:             "已为「%s」创建桌面快捷方式",
	TileAddToDesktopErrFmt:            "创建桌面快捷方式失败：%s",
	SwSetProfileSection:               "标签、备注与高级启动",
	SwSetRunAsAdminLabel:              "默认以管理员身份运行（UAC）",
	SwSetRunAsAdminDesc:               "启动主程序时自动请求管理员权限（启用后将通过系统提权启动，跳过子进程环境变量/便携目录注入）",
	SwSetWorkDirLabel:                 "自定义工作目录",
	SwSetWorkDirDesc:                  "留空则默认使用可执行文件所在目录；支持 %INSTALL_DIR% / %EXE_DIR% 与相对路径",
	SwSetWorkDirPlaceholder:           "留空使用默认目录，或输入目录路径",
	SwSetIconLabel:                    "自定义图标",
	SwSetIconDesc:                     "支持 .png / .ico / .exe 文件，适合为无图标的 CLI 或脚本工具指定图标",
	SwSetIconPlaceholder:              "留空自动提取主程序图标",
	SwSetIconPick:                     "选择图标",
	SwSetIconClear:                    "恢复默认",
	SwSetTagsLabel:                    "自定义标签",
	SwSetTagsPlaceholder:              "多个标签用逗号分隔，例如：开发, 常用, 终端",
	SwSetNotesLabel:                   "备注",
	SwSetNotesPlaceholder:             "记录用途、账号提示或使用说明（支持主页搜索）",
	HomeSortDefault:                   "默认排序",
	HomeSortRecent:                    "最近使用",
	HomeSortFrequent:                  "最常使用",
	HomeSortName:                      "按名称",
	HomeAllTags:                       "全部标签",
	HomeTagFilterFmt:                  "标签：%s",
	CatalogIncludePrereleaseOpt:       "检查更新时包含预发布版本（Prerelease）",
	CatalogUpdateFoundWithHashFmt:     "发现新版本 v%s（已自动匹配校验哈希）",
	CatalogCheckStandaloneBtn:         "探测单包更新",
	CatalogCheckingStandalone:         "探测中...",
	CatalogStandaloneUpdatesQueuedFmt: "发现 %d 个独立单包新版本并已加入更新队列",
	CatalogStandaloneUpdatesNone:      "未发现可更新的独立单包（需清单配置 update.githubRelease）",
	CatalogBundleBtn:                  "装机清单",
	CatalogBundleModalTitle:           "软件库装机清单（导出 / 恢复）",
	CatalogBundleExportBtn:            "导出装机清单",
	CatalogBundleExportDesc:           "导出本机所有来自软件库的软件与远程源为 .cdbundle.json，换机时可一键恢复",
	CatalogBundleImportBtn:            "导入装机清单",
	CatalogBundleImportDesc:           "选择或直接拖入 .cdbundle.json，自动补齐所需源并批量安装缺失软件",
	CatalogBundleExportSaved:          "已导出软件库装机清单",
	CatalogBundleRestoreTitle:         "确认恢复装机清单",
	CatalogBundleRestoreDescFmt:       "清单「%s」包含 %d 个软件库源与 %d 个软件包。确认后将自动启用/添加缺失远程源、同步索引，并将未安装软件加入后台安装队列。",
	CatalogBundleRestoreConfirm:       "同步并批量恢复",
	CatalogBundleRestoreWorking:       "正在同步装机清单所需源...",
	CatalogBundleRestoreQueuedFmt:     "已将 %d 个软件加入恢复队列（跳过已安装 %d 个）",
	CatalogBundleRestoreAllInstalled:  "装机清单中的软件均已在本机安装",
	CatalogBundleRestoreMissingFmt:    "已加入 %d 个软件（跳过已安装 %d 个），以下 %d 个软件在已启用源中未找到：\n%s",
	SettingsRetainCatalogArchives:     "软件库在线安装后保留源压缩包",
	SettingsRetainCatalogArchivesDesc: "开启后将在线下载的软件包归档到归档目录以支持离线重装；关闭可节省 U 盘空间",
	SettingsExecRecognition:           "可执行文件识别",
	SettingsMaxSearchDepth:            "最大搜索深度",
	SettingsExecExtensions:            "可执行文件扩展名",
	SettingsNoExtensions:              "未选择扩展名",
	SettingsSelectExtensions:          "编辑扩展名",
	SettingsSaveExecSettings:          "保存识别设置",
	SettingsExecSettingsSaved:         "可执行文件识别设置已保存。",
	SettingsCommonExtensions:          "常用扩展名",
	SettingsCustomExtensions:          "自定义扩展名",
	SettingsExtPlaceholder:            "例如 exe 或 .cmd",
	SettingsExtInvalid:                "请输入有效的扩展名。",
	SettingsExtExists:                 "该扩展名已存在。",
	SettingsExtSelectAtLeastOne:       "请至少保留一个扩展名。",
	SettingsAppearance:                "外观",
	SettingsAppFont:                   "应用字体",
	SettingsSystemDefaultFont:         "自动默认",
	SettingsPresetFonts:               "预设字体",
	SettingsSystemFonts:               "系统已安装字体",
	SettingsFontUnavailable:           "未安装",
	SettingsFontDefaultDescFmt:        "优先顺序：PingFang → 鸿蒙 → 微软雅黑（当前：%s）",
	SettingsFontDefaultDescPlain:      "优先顺序：PingFang → 鸿蒙 → 微软雅黑",
	SettingsFontMissingWarnFmt:        "该字体在当前系统未安装，已自动回退至 %s",
	SettingsFontLoading:               "正在扫描系统字体...",
	SettingsThemeMode:                 "主题模式",
	SettingsThemeModeDesc:             "切换浅色或深色外观，或跟随系统设置",
	SettingsThemeModeSystem:           "跟随系统",
	SettingsThemeModeLight:            "浅色",
	SettingsThemeModeDark:             "深色",
	SettingsThemeColor:                "主题颜色",
	SettingsThemeColorDesc:            "自定义界面强调色、按钮与高亮配色",
	SettingsThemeColorSystem:          "跟随系统",
	SettingsThemeColorCustom:          "自定义",
	SettingsColorBlue:                 "经典蓝",
	SettingsColorSky:                  "天空蓝",
	SettingsColorTeal:                 "青碧色",
	SettingsColorGreen:                "翡翠绿",
	SettingsColorPurple:               "紫罗兰",
	SettingsColorPink:                 "玫红色",
	SettingsColorOrange:               "琥珀橙",
	SettingsColorRed:                  "绯红色",
	SettingsLanguage:                  "界面语言",
	SettingsSaveLanguage:              "保存语言设置",
	SettingsLanguageSaved:             "语言设置已保存。",
	SettingsLogSettings:               "日志设置",
	SettingsEnableFileLogging:         "启用文件日志",
	SettingsEnableFileLoggingMsg:      "将运行日志保存到文件以便排查问题",
	SettingsLogLevel:                  "日志输出级别",
	SettingsLogLevelDesc:              "控制控制台与日志文件的最低输出策略",
	SettingsLogLevelDebug:             "调试 (DEBUG)",
	SettingsLogLevelInfo:              "常规 (INFO)",
	SettingsLogLevelWarn:              "警告 (WARN)",
	SettingsLogLevelError:             "仅错误 (ERROR)",
	SettingsLogLevelDebugHint:         "当前策略：输出全部日志（DEBUG / INFO / WARN / ERROR），包含列表刷新、元数据提取与残留备份匹配细节",
	SettingsLogLevelInfoHint:          "当前策略：输出常规业务及异常日志（INFO / WARN / ERROR），记录软件托管、解压、备份、关联与更新操作",
	SettingsLogLevelWarnHint:          "当前策略：仅输出警告与错误日志（WARN / ERROR），忽略常规操作记录",
	SettingsLogLevelErrorHint:         "当前策略：仅输出错误日志（ERROR），仅在操作失败或发生异常时记录",
	SettingsLogFilePath:               "日志文件位置",
	SettingsLogSettingsSaved:          "日志设置已保存。",
	SettingsAbout:                     "关于",
	SettingsVersion:                   "版本",
	SettingsBuildTime:                 "构建时间",
	SettingsWebsite:                   "官方网站",
	SettingsGitHub:                    "GitHub 仓库",
	SettingsChangelog:                 "更新日志",
	SettingsCurrentChangelog:          "当前版本更新日志",
	SettingsLatestChangelog:           "最新版本更新日志",
	SettingsAllChangelog:              "全部版本",
	SettingsCheckUpdate:               "检查更新",
	SettingsCheckUpdateOnStartup:      "启动时检查更新",
	SettingsCheckUpdateOnStartupMsg:   "应用启动时自动在后台静默检查新版本",
	SettingsCheckPrereleaseUpdates:    "检测测试版更新",
	SettingsCheckPrereleaseUpdatesMsg: "包含预发布（测试版）版本更新提示，可能包含尚未完全稳定的新特性",
	SettingsUpdateSettingsSaved:       "更新设置已保存。",
	SettingsReinstallLatest:           "重新安装最新版本",
	SettingsReinstallConfirm:          "重新安装应用",
	SettingsReinstallMessage:          "这将从 GitHub Releases 下载并重新安装最新版本（保留配置文件）。确定继续吗？",
	SettingsReinstallButton:           "重新安装",
	SettingsUnsavedTitle:              "存在未保存的更改",
	SettingsUnsavedMessage:            "设置页有尚未保存的更改，切换页面前要保存吗？",
	SettingsDiscardChanges:            "放弃更改",
	SettingsSaveAndContinue:           "保存并继续",
	SettingsSaveAll:                   "全部保存",
	SettingsDevUnlocked:               "已开启开发者选项",
	SettingsUnsavedBadge:              "未保存",

	UpdateChecking:                 "正在检查更新...",
	UpdateUpToDate:                 "当前已是最新版本。",
	UpdateAvailableTitle:           "发现新版本",
	UpdateAvailableBadge:           "有新版本",
	UpdatePrereleaseBadge:          "测试版",
	UpdatePrereleaseAvailableBadge: "有测试版",
	UpdateAvailableBtnFmt:          "更新到 %s",
	UpdateNewVersionFmt:            "发现新版本：%s",
	UpdateNewPrereleaseVersionFmt:  "发现新测试版：%s",
	UpdateVersionSpanFmt:           "当前 %s → 最新 %s",
	UpdateMultiVersionBadgeFmt:     "包含 %d 个版本的更新",
	UpdateContent:                  "更新内容",
	UpdateDownloadBtn:              "下载并更新",
	UpdateDownloading:              "正在下载更新包...",
	UpdateInstalling:               "正在准备安装更新...",
	UpdateCancelled:                "下载已取消。",
	UpdateFailedFmt:                "更新失败：%s",

	ChangelogModalTitle:            "更新日志",
	ChangelogTabCurrent:            "当前版本",
	ChangelogTabLatest:             "最新版本",
	ChangelogTabAll:                "全部版本",
	ChangelogLoading:               "正在获取更新日志...",
	ChangelogEmpty:                 "暂无更新日志内容。",
	ChangelogLoadFailedFmt:         "获取更新日志失败：%s",
	ChangelogCurrentFallbackFmt:    "当前版本 %s 暂无独立发版记录，以下展示内置历史更新日志（最近记录：%s）。",
	ChangelogAllOfflineFallbackFmt: "无法连接 GitHub（%s），以下展示内置历史更新日志。",
	ChangelogViewOnGitHub:          "在 GitHub 查看",
	ChangelogUpdateNow:             "立即更新",
	ChangelogUpToDateBadge:         "已是最新",
	ChangelogCountBadgeFmt:         "共 %d 个版本",
	ChangelogLatestBadge:           "最新",
	ChangelogCurrentBadge:          "当前",
	ChangelogNewBadge:              "待更新",
	ChangelogPendingHintFmt:        "距当前版本共有 %d 个待更新版本（%s → %s）",
	ChangelogViewAllUpdates:        "查看待更新详情",
	ChangelogExpandAll:             "全部展开",
	ChangelogCollapseAll:           "全部折叠",

	DevTitle:                 "开发者选项",
	DevHint:                  "隐藏调试页面，用于测试可执行文件图标和元信息提取。",
	DevIconTest:              "图标提取测试",
	DevIconTestHint:          "选择一个 .exe / .lnk / .ico 文件，验证图标、文件说明和原生版本号提取效果。",
	DevToastTest:             "Toast 提示样式测试",
	DevToastTestHint:         "预览各类 Toast 通知的语义图标徽章、边框层次、单/多行排版、动作按钮、多条堆叠与进出场动效。",
	DevToastBtnSuccess:       "成功提示",
	DevToastBtnInfo:          "普通提示",
	DevToastBtnWarning:       "警告提示",
	DevToastBtnError:         "错误提示",
	DevToastBtnSingle:        "单行简洁",
	DevToastBtnAction:        "带动作按钮",
	DevToastBtnLong:          "长文本换行",
	DevToastBtnStack:         "堆叠 3 条",
	DevToastBtnClear:         "关闭全部",
	DevToastInfoTitle:        "提示",
	DevToastSuccessMsg:       "配置已成功保存并应用到当前工作区。",
	DevToastInfoMsg:          "这是一条普通信息通知，用于呈现一般状态变更与常规反馈。",
	DevToastWarningMsg:       "检测到目标程序仍在后台运行，部分设置将在重新启动后生效。",
	DevToastErrorMsg:         "连接远程软件源失败：请求超时，请检查网络连接或代理配置。",
	DevToastSingleTitle:      "已复制到剪贴板",
	DevToastActionTitle:      "已归档软件",
	DevToastActionMsg:        "CarryDock Demo 已移入归档列表，可随时撤销。",
	DevToastActionBtn:        "撤销",
	DevToastActionClickedMsg: "已触发 Toast 动作按钮回调。",
	DevToastLongTitle:        "长文本换行测试",
	DevToastLongMsg:          "这是一段较长的说明文本，用于检验 Toast 卡片达到最大宽度后的自动换行效果、图标徽章与关闭按钮的顶部对齐以及整体视觉留白。",
	DevExtractFailed:         "提取失败",
	DevExtractFailedMsg:      "无法从所选文件中提取图标。",
	DevFileName:              "文件：",
	DevFileDesc:              "文件说明：",
	DevFileVersion:           "文件版本：",
	DevMethod1:               "32 × 32 图标预览",
	DevMethod1Desc:           "列表视图标准图标尺寸",
	DevMethod2:               "64 × 64 图标预览",
	DevMethod2Desc:           "网格视图大图标尺寸",
	DevMethod3:               "按钮组合预览",
	DevMethod3Desc:           "图标与原生按钮组件结合渲染效果",
	DevButtonWithIcon:        "带图标按钮",
	DevIconHint:              "以上图标由 Windows 原生 API / Shell 提取后经 MyGo GPU 渲染管线绘制。",
	DevHide:                  "隐藏开发者选项",
	DevHiddenFeature:         "隐藏功能",
	DevHiddenFeatureMsg:      "这是一个保留的调试彩蛋入口。",
	DevHiddenButton:          "彩蛋",

	// Tile Launcher
	NavLauncher:                        "启动器",
	LauncherPopoutTooltip:              "呼出悬浮磁贴启动器",
	LauncherWindowTitle:                "绿驿磁贴启动器",
	TrayOpenLauncherFmt:                "打开磁贴启动器 (%s)",
	TrayShowMainWindow:                 "显示主窗口",
	TrayQuit:                           "退出绿驿管家",
	LauncherTitle:                      "磁贴启动器",
	LauncherOpenFloating:               "悬浮面板",
	LauncherNewGroup:                   "新建分组",
	LauncherHiddenApps:                 "已隐藏",
	LauncherHiddenAppsFmt:              "已隐藏 (%d)",
	LauncherSearchPlaceholder:          "搜索磁贴、程序名或拼音首字母...",
	LauncherKeyboardHint:               "方向键选择 · 回车启动 · 拖拽可调整顺序与分组 · 右键自定义磁贴",
	LauncherOverlayHint:                "方向键选择 · 回车启动 · Esc 隐藏",
	LauncherDefaultGroup:               "默认分组",
	LauncherEmptyTitle:                 "启动器暂无可展示的软件",
	LauncherEmptyHint:                  "已托管软件会自动出现在这里；也可在「已隐藏」中恢复隐藏项。",
	LauncherNoSearchResults:            "没有找到匹配的软件磁贴",
	LauncherPinOverlay:                 "固定悬浮面板（失焦与启动后不自动隐藏）",
	LauncherUnpinOverlay:               "取消固定悬浮面板",
	LauncherOpenMainWindow:             "打开主窗口",
	LauncherGroupRename:                "重命名分组",
	LauncherGroupDelete:                "删除分组",
	LauncherGroupMoveUp:                "上移分组",
	LauncherGroupMoveDown:              "下移分组",
	LauncherGroupCollapse:              "折叠分组",
	LauncherGroupExpand:                "展开分组",
	LauncherGroupNameLabel:             "分组名称",
	LauncherGroupNamePlaceholder:       "例如：开发工具、日常办公",
	LauncherGroupNameEmptyErr:          "请输入分组名称",
	LauncherGroupCreateTitle:           "新建磁贴分组",
	LauncherGroupRenameTitle:           "重命名分组",
	LauncherGroupDropEmptyHint:         "将磁贴拖拽到此分组",
	LauncherTileSize:                   "磁贴尺寸",
	LauncherTileSizeSmall:              "小 (1×1)",
	LauncherTileSizeMedium:             "中 (2×2)",
	LauncherTileSizeWide:               "宽 (4×2)",
	LauncherTileSizeLarge:              "大 (4×4)",
	LauncherTileCustomize:              "自定义外观...",
	LauncherTileMoveToGroup:            "移动到分组",
	LauncherTileMoveEarlier:            "向前移动",
	LauncherTileMoveLater:              "向后移动",
	LauncherTileHide:                   "从启动器隐藏",
	LauncherTileUnhide:                 "恢复到启动器",
	LauncherTileUnpin:                  "从启动器取消固定",
	LauncherTileShowInLauncher:         "在启动器中显示",
	LauncherTileHideInLauncher:         "在启动器中隐藏",
	LauncherTileCustomTitle:            "自定义磁贴外观",
	LauncherTileLabelField:             "自定义显示名称",
	LauncherTileLabelPlaceholder:       "留空则使用软件默认名称",
	LauncherTileColorField:             "磁贴底色",
	LauncherTileColorDefault:           "默认浅灰",
	LauncherTileColorAccent:            "淡主题色",
	LauncherTileColorCustom:            "自定义",
	LauncherTilePreview:                "实时预览",
	LauncherGridColsFmt:                "%d 列网格",
	LauncherFolderDefaultName:          "磁贴文件夹",
	LauncherFolderMergeHint:            "松开合并为文件夹",
	LauncherFolderUnpack:               "移出文件夹",
	LauncherFolderClose:                "收起",
	LauncherPinPresetMenu:              "固定快捷启动为磁贴",
	LauncherPinPresetToolbar:           "快捷启动",
	LauncherPinPresetEmptyTip:          "暂无可固定的快捷启动方式，可在软件设置中添加",
	LauncherPinPresetAction:            "固定到磁贴启动器",
	LauncherUnpinPresetAction:          "从磁贴启动器取消固定",
	LauncherPinPresetSaveFirst:         "请先保存软件设置后再固定到磁贴",
	LauncherPresetBadgeTipFmt:          "快捷启动：%s\n参数：%s",
	LauncherHiddenModalTitle:           "管理已隐藏磁贴",
	LauncherHiddenModalEmpty:           "当前没有被隐藏的软件磁贴。",
	LauncherHiddenRestoreAll:           "全部恢复",
	LauncherHiddenRestore:              "恢复显示",
	SettingsLauncher:                   "磁贴启动器",
	SettingsLauncherEnabled:            "启用全局呼出快捷键",
	SettingsLauncherEnabledDesc:        "随时通过全局快捷键快速唤醒悬浮磁贴启动器",
	SettingsLauncherHotkey:             "全局呼出快捷键",
	SettingsLauncherHotkeyDesc:         "选择预设或点击「自定义」直接按下组合键（如 Alt+Space、Ctrl+Alt+Q）",
	SettingsLauncherHotkeyCustom:       "自定义",
	SettingsLauncherHotkeyListening:    "请按下快捷键...",
	SettingsLauncherHotkeyRecordHint:   "请直接按下包含修饰键（Ctrl / Alt / Shift / Win）的组合键，按 Esc 取消",
	SettingsLauncherHotkeyNeedMod:      "请至少同时按住一个修饰键（Ctrl / Alt / Shift / Win）",
	SettingsLauncherHotkeyCustomHolder: "自定义快捷键，如 Ctrl+Alt+Space",
	SettingsLauncherHotkeyInvalid:      "快捷键格式无效：请至少包含修饰键（Ctrl/Alt/Shift/Super）和主键",
	SettingsLauncherHotkeyConflictFmt:  "当前快捷键 %s 注册失败（可能已被其他程序占用）：%s",
	SettingsLauncherHotkeySaved:        "启动器快捷键已更新",
	SettingsLauncherHideOnLaunch:       "启动软件后自动隐藏悬浮面板",
	SettingsLauncherHideOnLaunchDesc:   "在悬浮启动器中启动应用后自动收起窗口",
	SettingsLauncherHideOnBlur:         "失去焦点时自动隐藏悬浮面板",
	SettingsLauncherHideOnBlurDesc:     "点击桌面或其他应用窗口时自动隐藏悬浮启动器",
	SettingsCloseToTray:                "关闭主窗口时",
	SettingsCloseToTrayDesc:            "点击主窗口关闭按钮时，选择隐藏到系统托盘后台运行，或直接退出程序",
	SettingsCloseToTrayMinimize:        "最小化到系统托盘",
	SettingsCloseToTrayQuit:            "直接退出程序",
	SettingsLauncherGridCols:           "默认分组网格列数",
	SettingsLauncherGridColsDesc:       "每个磁贴分组的水平网格列数（6 列或 8 列）",
	SettingsLauncherTestOpen:           "立即呼出悬浮启动器",

	HomeAddSoftwareItem:             "添加软件（压缩包 / 可执行文件）",
	HomeAddExternalFolderItem:       "添加外部文件夹快捷方式...",
	HomeAddExternalFolderBtn:        "添加外部文件夹",
	FilterExternal:                  "外部快捷方式",
	FilterAllExternalFolders:        "全部外部文件夹",
	FilterExternalFolderTipFmt:      "当前外部文件夹：%s",
	FilterExternalFolderAllTip:      "按来源外部文件夹过滤快捷方式",
	HomeExternalBadge:               "外部",
	HomeExternalTooltipFmt:          "外部文件夹快捷方式（不复制原文件）\n来源：%s",
	HomeExternalPathMissing:         "外部路径失效",
	HomeCannotLaunchMissingExt:      "外部目录或主程序文件已不存在，请检查磁盘原路径或更改主程序。",
	TileRenameExternal:              "重命名快捷方式",
	RemoveShortcut:                  "移除快捷方式",
	DeleteExternalTitleFmt:          "移除外部快捷方式 \"%s\"",
	DeleteExternalHint:              "此操作仅从 CarryDock 列表和启动器中移除该快捷方式记录，绝不会删除或修改磁盘上的原文件夹与任何文件。",
	RenameExternalTitle:             "重命名快捷方式",
	RenameExternalHint:              "仅修改在 CarryDock 中的显示名称，不会改动磁盘上的原文件夹。",
	RenameExternalLabel:             "显示名称：",
	RenameExternalPlaceholder:       "输入快捷方式显示名称",
	RenameExternalSuccess:           "快捷方式名称已更新",
	RenameExternalFailedFmt:         "重命名快捷方式失败：%s",
	SwSetExternalBadge:              "外部快捷方式",
	SwSetExternalRootLabel:          "外部源目录",
	SwSetDangerExternalDesc:         "仅从 CarryDock 移除快捷方式记录（不删除原文件）",
	ExtFolderModalTitle:             "添加外部文件夹快捷方式",
	ExtFolderPickTitle:              "选择要扫描添加快捷方式的外部文件夹",
	ExtFolderChangeDir:              "更换文件夹",
	ExtFolderModeByDir:              "按目录聚合",
	ExtFolderModeByExe:              "按文件平铺",
	ExtFolderDepthFmt:               "深度：%d 层",
	ExtFolderSearchPlaceholder:      "筛选名称、子路径或拼音首字母...",
	ExtFolderSelectAll:              "全选",
	ExtFolderDeselectAll:            "取消全选",
	ExtFolderStatsFmt:               "已选 %d / 可导入 %d（已添加 %d）",
	ExtFolderScanning:               "正在只读扫描文件夹中的软件...",
	ExtFolderEmptyTitle:             "未识别到可用软件",
	ExtFolderEmptyHint:              "尝试增大扫描深度，或切换为「按文件平铺」模式。",
	ExtFolderAlreadyAdded:           "已添加",
	ExtFolderRootDirLabel:           "根目录",
	ExtFolderPlacementLabel:         "启动器放置",
	ExtFolderPlacementNewGroup:      "新建分组（推荐）",
	ExtFolderPlacementDefault:       "放入默认分组",
	ExtFolderPlacementHidden:        "暂不显示在启动器",
	ExtFolderGroupNamePlaceholder:   "输入启动器分组名称",
	ExtFolderImportBtnFmt:           "导入所选 (%d)",
	ExtFolderImportSuccessFmt:       "已添加 %d 个外部快捷方式",
	ExtFolderImportSkippedFmt:       "已添加 %d 个外部快捷方式（跳过 %d 个已存在项）",
	ExtFolderImportModeShortcut:     "外部快捷方式",
	ExtFolderImportModeManaged:      "添加为托管",
	ExtFolderModeShortcutDesc:       "只读引用原目录，不复制或修改磁盘文件",
	ExtFolderModeManagedDesc:        "复制整个文件夹到安装目录统一托管（保留原文件夹）",
	ExtFolderManagedModalTitle:      "添加文件夹为托管软件",
	ExtFolderManagedScanning:        "正在分析文件夹结构与可执行程序...",
	ExtFolderManagedNameLabel:       "软件名称",
	ExtFolderManagedNamePlaceholder: "输入托管软件名称",
	ExtFolderManagedExeLabel:        "主程序",
	ExtFolderManagedExeCountFmt:     "主程序（共 %d 个候选）",
	ExtFolderManagedNoExeTitle:      "未找到可执行文件",
	ExtFolderManagedNoExeHint:       "当前文件夹内未检测到受支持的可执行程序，请更换文件夹或在设置中调整扫描深度与扩展名。",
	ExtFolderManagedFlattenHintFmt:  "检测到单层嵌套目录「%s」，导入时将自动展开",
	ExtFolderManagedArchiveCb:       "同时打包为 ZIP 归档（存入归档目录，支持随时还原与重托管）",
	ExtFolderManagedTargetDirFmt:    "目标安装目录：%s",
	ExtFolderManagedTargetArchFmt:   "归档文件路径：%s",
	ExtFolderManagedCopyNote:        "仅复制文件，不会修改或删除原文件夹；若与已有软件同名或为新版本，将弹出冲突/更新确认。",
	ExtFolderManagedAddBtn:          "添加到托管",
	ExtFolderManagedProcessing:      "正在复制文件夹并添加到托管...",
	ExtFolderManagedPacking:         "正在复制文件夹并打包 ZIP 归档...",
	LauncherAddExternalFolder:       "外部文件夹",

	BatchManage:                    "批量管理",
	BatchSelectedCountFmt:          "已选 %d 项",
	BatchSelectAll:                 "全选",
	BatchSelectVisible:             "全选当前",
	BatchInvertSelection:           "反选",
	BatchClearSelection:            "清空",
	BatchSelectGroup:               "全选本组",
	BatchDeselectGroup:             "取消本组",
	BatchLauncherActions:           "启动器",
	BatchMoveToGroup:               "移至分组",
	BatchNewGroupAndMove:           "新建分组并移入...",
	BatchShowInLauncher:            "在启动器中显示",
	BatchHideInLauncher:            "从启动器隐藏",
	BatchAddToStartMenu:            "添加到开始菜单",
	BatchDeleteBtn:                 "删除 / 移除",
	BatchDeleteTitleFmt:            "批量删除 / 移除 %d 个项目",
	BatchDeleteSummaryFmt:          "共选中 %d 项（已托管软件 %d 项，外部快捷方式 %d 项）。",
	BatchDeleteNormalDirCb:         "同时删除已托管软件的安装目录（%d 项有效）",
	BatchDeleteNormalArchCb:        "同时删除已托管软件的归档文件（%d 项有效）",
	BatchDeletePortableDataCb:      "同时删除数据隔离文件夹（%d 项有效）",
	BatchDeleteExternalSafeNoteFmt: "其中 %d 个外部快捷方式仅移除 CarryDock 记录，绝不删除磁盘原文件。",
	BatchDeleteDoneFmt:             "已删除 / 移除 %d 项",
	BatchDeletePartialFmt:          "成功 %d 项，失败 %d 项",
	BatchStartMenuDoneFmt:          "已将 %d 个项目添加到开始菜单",
	BatchStartMenuNoneValid:        "所选项目中没有可创建快捷方式的有效可执行文件。",
	BatchMovedToGroupFmt:           "已将 %d 项移至分组「%s」",
	BatchShownInLauncherFmt:        "已在启动器中显示 %d 项",
	BatchHiddenInLauncherFmt:       "已从启动器隐藏 %d 项",
	BatchTileSize:                  "尺寸",
	BatchTileColor:                 "配色",
	BatchMergeFolder:               "合并为文件夹",
	BatchMergeFolderDoneFmt:        "已将 %d 个磁贴合并为文件夹",
	BatchMergeFolderNeedTwo:        "请至少选择 2 个非文件夹磁贴",
	BatchNewGroupTitle:             "新建分组并移入所选项目",
	BatchColorPresets:              [10]string{"雾蓝", "天青", "薄荷", "嫩绿", "暖黄", "杏橙", "浅红", "樱粉", "丁香", "冷灰"},

	HomeExecutableMissing:                "主程序文件缺失",
	MaintenanceModalTitle:                "检测到软件状态变更，是否进行维护？",
	MaintenanceSummaryInvalidAndAddedFmt: "发现 %d 项失效软件/链接，以及 %d 项外部文件夹新增软件。请勾选需要执行的维护操作。",
	MaintenanceSummaryInvalidOnlyFmt:     "发现 %d 项失效软件或外部链接。请勾选需要清理或修复的项目后执行维护。",
	MaintenanceSummaryAddedOnlyFmt:       "在已关联的外部文件夹中发现 %d 项新增软件。可勾选导入，或忽略不需要的项目。",
	MaintenanceBadgeInvalidFmt:           "失效项 %d",
	MaintenanceBadgeAddedFmt:             "外部新增 %d",
	MaintenanceSectionInvalidFmt:         "失效软件与快捷方式 (%d)",
	MaintenanceSectionAddedFmt:           "外部文件夹新增软件 (%d)",
	MaintenanceRootMissingBanner:         "部分外部根文件夹当前不可访问（如移动硬盘未接入或目录被移动），相关条目默认不勾选移除，请确认后再勾选。",
	MaintenanceIssueExtRootMissing:       "外部根目录不可访问",
	MaintenanceIssueExtDirMissing:        "外部目录已删除",
	MaintenanceIssueExtExeMissing:        "外部主程序已删除",
	MaintenanceIssueManagedDirMissing:    "安装目录已删除",
	MaintenanceIssueManagedExeMissing:    "主程序文件缺失",
	MaintenanceActionRepairExe:           "修复主程序",
	MaintenanceActionRemoveLink:          "移除失效链接",
	MaintenanceActionRemoveRecord:        "移除失效记录",
	MaintenanceActionRehost:              "重新托管恢复",
	MaintenanceActionIgnore:              "忽略",
	MaintenanceActionIgnoreTip:           "忽略此项，后续刷新不再提示",
	MaintenanceIgnoreUncheckedCb:         "同时忽略本次未勾选的新增项（后续刷新不再提示）",
	MaintenanceFolderStatsFmt:            "失效 %d · 新增 %d",
	MaintenanceFolderRescanBtn:           "高级扫描...",
	MaintenanceFolderClearIgnoredFmt:     "恢复 %d 个已忽略项",
	MaintenanceSafeRemoveNote:            "维护清理仅移除 CarryDock 列表记录并清理关联的用户 PATH，绝不删除磁盘上的原文件或归档。",
	MaintenancePathCleanupTag:            "自动清理 PATH",
	MaintenanceLaterBtn:                  "暂不处理",
	MaintenanceApplyBtnFmt:               "执行维护 (%d)",
	MaintenanceApplying:                  "正在执行软件维护...",
	MaintenanceDoneRemovedFmt:            "移除 %d 项失效记录",
	MaintenanceDoneRepairedFmt:           "修复 %d 项主程序",
	MaintenanceDoneAddedFmt:              "导入 %d 项新增软件",
	MaintenanceDoneIgnoredFmt:            "忽略 %d 项",
	MaintenanceDonePartialFmt:            "维护完成（%s），另有 %d 项失败",
	MaintenanceDonePrefix:                "维护完成：",
	MaintenanceAllHealthyToast:           "列表已刷新，所有软件与外部目录状态正常",
	MaintenanceIgnoreOnlyBtn:             "忽略全部新增项",
	MaintenanceFolderNoAdded:             "当前扫描模式下无新增软件",
	MaintenanceFolderRescanning:          "正在重新扫描...",
}

var enStrings = Strings{
	AppName:      "CarryDock",
	AppNameShort: "CarryDock",
	Loading:      "Loading...",
	Unknown:      "Unknown",
	Success:      "Success",
	Error:        "Error",
	Warning:      "Warning",
	Cancel:       "Cancel",
	Save:         "Save",
	Delete:       "Delete",
	Edit:         "Edit",
	Confirm:      "Confirm",
	Close:        "Close",
	ToastDismiss: "Dismiss notification",
	OK:           "OK",
	Yes:          "Yes",
	No:           "No",
	Retry:        "Retry",
	Skip:         "Skip",
	Finish:       "Finish",
	Apply:        "Apply",
	Search:       "Search",
	Refresh:      "Refresh",
	Open:         "Open",
	Browse:       "Browse",
	Select:       "Select",
	Add:          "Add",
	Remove:       "Remove",

	NavHome:             "Home",
	NavCatalog:          "Catalog",
	NavArchive:          "Archive Manager",
	NavBackup:           "Backups",
	NavSettings:         "Settings",
	NavDeveloperOptions: "Developer Options",
	NavToggleTooltip:    "Collapse sidebar",
	NavExpandTooltip:    "Expand sidebar",

	LanguageChinese: "简体中文",
	LanguageEnglish: "English",
	TranslationByAI: "(AI Translated)",

	HomeManagedSoftware:        "Managed Software",
	HomeUnmanagedFolders:       "Unmanaged Folders",
	HomeSearchPlaceholder:      "Search name, path, or pinyin...",
	HomeListView:               "List View",
	HomeGridView:               "Grid View",
	HomeReorder:                "Reorder",
	HomeOpenInstallDir:         "Open Install Dir",
	HomeScanCurrentDir:         "Scan Directory for Software",
	HomeNoSoftware:             "No software added yet",
	HomeNoSoftwareHint:         "Click Add above, or drag & drop an archive, executable, or folder into this window.",
	HomeConfigureInstallFirst:  "Installation directory is not configured",
	HomeGoToSettings:           "Open Settings",
	HomeDropToAdd:              "Drop to add software",
	HomeDropHint:               "Supports ZIP / TAR / GZ / BZ2 / XZ / RAR / 7Z archives, executables, or external folders",
	HomeUnknownFolder:          "Unknown Folder",
	HomeUnknownArchiveFile:     "Unknown Archive",
	HomeSoftwareDirDeleted:     "Install directory missing",
	HomeRehost:                 "Rehost",
	HomeBackupArchive:          "Backup Archive",
	HomeArchiveFile:            "Archive File",
	HomeChangeExecutable:       "Change Main Program",
	HomeScanning:               "Scanning executables...",
	HomeNoExecutableFound:      "No executable found in installation directory",
	HomeOnlyOneExecutableFound: "Only one executable found",
	HomeCopySuffix:             " - Copy",
	HomeNewSoftware:            "New Software ",
	HomeProcessingFiles:        "Processing files, please wait...",
	HomeInstallingSoftware:     "Installing software...",
	HomeCancellingOperation:    "Cancelling operation...",
	HomeDeleting:               "Deleting, please wait...",
	HomeRestoring:              "Restoring from archive/backup...",
	HomeMoveUp:                 "Move Up",
	HomeMoveDown:               "Move Down",
	HomeReorderHint:            "Drag rows or use the up/down arrows to reorder, then click Finish to save.",
	HomeReorderSave:            "Save Order",
	HomeMoreActions:            "More Actions",
	HomeLaunchFailedTitle:      "Launch Failed",
	HomeCannotLaunchTitle:      "Cannot Launch Software",
	HomeCannotLaunchMissingDir: "Installation directory does not exist. Try Rehost to restore from archive.",
	HomeCannotLaunchNoArchive:  "Installation directory does not exist and no archive was found.",
	HomeCannotLaunchNoExe:      "Please ensure the software is managed and has a main executable configured.",
	HomeUnrecognizedDropTitle:  "Unrecognized File",
	HomeUnrecognizedDropMsg:    "Please drop a supported archive (ZIP/TAR/GZ/BZ2/XZ/RAR/7Z) or a configured executable file.",
	HomeInstallDirNotConfig:    "Install Directory Not Configured",
	HomeInstallDirNotConfigMsg: "Please configure the portable software installation directory in Settings first.",
	HomeDirNotExistTitle:       "Directory Does Not Exist",
	HomeCountUnmanagedFmt:      "%d Unmanaged",
	FilterAll:                  "All",
	FilterManaged:              "Managed",
	FilterUnmanaged:            "Unmanaged",
	FilterLinked:               "Linked",
	FilterUnlinked:             "Unlinked",
	ClearFilter:                "Clear Filter",
	NoMatchingResults:          "No Matching Items",
	NoMatchingResultsHint:      "Try adjusting your search query or clearing active filters.",
	HomeVersionTooltipFmt:      "Native version: %s",

	TileOpenFolder:           "Open Software Folder",
	TileChangeFolder:         "Rename Software Folder",
	TileCreateBackup:         "Create Backup",
	TileAddToStartMenu:       "Add to Start Menu",
	TileOpenArchiveFolder:    "Open Archive Folder",
	TileLaunchOther:          "Launch Other Program",
	TileArchiveExists:        "Archive exists",
	TileArchiveNotExists:     "Archive missing",
	TileBackupDetected:       "Backup detected",
	TileBackupNotDetected:    "No backup detected",
	TileNoInstallDir:         "This software has no installation directory configured.",
	TileNoArchive:            "This software has no archive file configured.",
	TileArchiveNotFound:      "Cannot find archive file location.",
	TileParentOpened:         "Archive file does not exist; opened its parent folder.",
	TileNoExecutable:         "This software has no executable file configured.",
	TileInstallDirNotExists:  "Installation directory does not exist; cannot create backup.",
	TileCreatingBackup:       "Creating backup...",
	TileBackupCreatedFmt:     "Backup created: %s",
	TileCreateBackupFailed:   "Failed to create backup.",
	TileAddedToStartMenuFmt:  "Added \"%s\" to Start Menu.",
	TileAddToStartMenuErrFmt: "Failed to add to Start Menu: %s",
	TileChangeFolderTitle:    "Rename Software Folder",
	TileCurrentPath:          "Current path:",
	TileNewFolderName:        "New folder name:",
	TileNewFolderPlaceholder: "Enter new folder name",
	TileSamePath:             "New path is the same as the current path.",
	TileFolderNotExist:       "Current software folder does not exist.",
	TileFolderExists:         "Target folder already exists; choose another name.",
	TileMigrating:            "Migrating folder...",
	TileMigrateSuccess:       "Software folder renamed successfully.",
	TileMigrateFailedFmt:     "Failed to rename software folder: %s",
	TileSoftwareSettings:     "Software Settings",
	TileMoreSoftwareSettings: "More · Software Settings",
	TileViewHelp:             "View Program Help",
	TileAddToPath:            "Add to User Path",
	TileRemoveFromPath:       "Remove from User Path",
	TilePathBadge:            "PATH",
	TileArgsBadge:            "ARGS",
	TileEnvBadge:             "ENV",
	TilePortableBadge:        "Isolated",
	TilePortableTooltipFmt:   "Portable Data Isolation enabled\nIsolated dir: %s",
	TilePathTooltipFmt:       "Registered in Windows User Path:\n%s",
	TileLaunchConfigTipFmt:   "Launch config: %s",

	SwSetTitleFmt:                 "Software Settings — %s",
	SwSetPathSection:              "Windows User Path",
	SwSetPathDesc:                 "Register CLI directories to HKCU User Path (effective in new terminals). Automatically cleaned up when removing management.",
	SwSetPathRegistered:           "Registered",
	SwSetPathOutOfSync:            "Out of Sync",
	SwSetPathUnregistered:         "Not Registered",
	SwSetPathRootTag:              "Root",
	SwSetPathExeDirTag:            "Exe Dir",
	SwSetPathMissingTag:           "Missing",
	SwSetPathRecommendedTag:       "Recommended",
	SwSetPathAddSubdir:            "Add Subdir...",
	SwSetPathClearChecked:         "Clear Checked",
	SwSetPathRegisterBtn:          "Add to User Path",
	SwSetPathUpdateBtn:            "Update User Path",
	SwSetPathUnregisterBtn:        "Remove from User Path",
	SwSetPathSelectAtLeast1:       "Select at least one directory to register.",
	SwSetPathRegisteredFmt:        "Synced %d directory(s) to User Path (open a new terminal to use).",
	SwSetPathRemovedFmt:           "Removed %s from User Path.",
	SwSetArgsSection:              "Custom Launch Arguments",
	SwSetArgsPlaceholder:          "e.g. --port 8080 --profile dev",
	SwSetArgsHint:                 "Appended automatically when launching the main executable or creating Start Menu shortcuts.",
	SwSetEnvSection:               "Temporary Environment Variables",
	SwSetEnvPlaceholder:           "One KEY=VALUE per line (# comments and %INSTALL_DIR% / %EXE_DIR% / %PORTABLE_DATA_DIR% / %PATH% supported)\ne.g. JAVA_HOME=%INSTALL_DIR%",
	SwSetEnvHint:                  "Injected only into the launched child process without polluting system or CarryDock environment.",
	SwSetPortableTitle:            "Portable Data Isolation",
	SwSetPortableEnabledTag:       "Active",
	SwSetPortableDesc:             "Automatically redirects APPDATA, LOCALAPPDATA, USERPROFILE, and HOME to an isolated folder at launch so host systems stay clean and configs travel with you.",
	SwSetPortableDirLabel:         "Isolated Folder (leave empty to use archive _data)",
	SwSetPortableBrowse:           "Browse",
	SwSetPortableReset:            "Default",
	SwSetPortableOpenDir:          "Open Folder",
	SwSetPortablePickTitle:        "Select Portable Data Isolation Folder",
	SwSetPortablePreviewTitle:     "Auto-Injected Environment Variables",
	SwSetPortableOverrideNote:     "Variables with the same name in the Environment tab override these defaults and can reference %PORTABLE_DATA_DIR%.",
	SwSetPortableScopeTitle:       "How It Works & Important Notes",
	SwSetPortableNotSandboxBadge:  "Not a Sandbox",
	SwSetPortableScopeHow:         "• How it works: Redirects USERPROFILE, APPDATA, LOCALAPPDATA, and HOME for the launched child process without injection or admin rights. Effective for env-aware apps, CLI, and dev tools.",
	SwSetPortableScopeNotSandbox:  "• Important: This feature is NOT a sandbox and does not intercept file or registry calls. Apps using Windows Known Folder APIs, the Registry (HKCU\\Software), Documents, ProgramData, or hardcoded paths may still write data elsewhere on the host.",
	SwSetPortableScopeTip:         "• Tip: For apps supporting data-directory CLI flags (e.g. --user-data-dir), combine with Launch Args for stronger portability. For strict isolation, use a dedicated sandbox tool.",
	SwSetPortableRunningTitleFmt:  "Background process detected (%d running)",
	SwSetPortableRunningDesc:      "Some apps stay in the system tray or background after closing their window. Single-instance apps will reuse the existing process unless fully exited, preventing isolation changes from taking effect.",
	SwSetPortableRunningProcsFmt:  "Running process(es): %s",
	SwSetPortableKillBtn:          "End Background Process",
	SwSetPortableRecheckBtn:       "Recheck",
	SwSetPortableNoRunningMsg:     "No background process detected. Isolation will apply on next launch.",
	SwSetPortableCheckingMsg:      "Checking background processes...",
	SwSetPortableKillDoneFmt:      "Ended %d background process(es)",
	SwSetPortableKillPartialFmt:   "Ended %d process(es), %d failed (admin rights may be required or exit from tray manually)",
	SwSetPortableSavedRunningWarn: "Settings saved, but the app is still running in the background. Exit it completely before relaunching for isolation to take effect.",
	PortableLaunchWarnTitle:       "Background Process Detected",
	PortableLaunchWarnDescFmt:     "\"%s\" currently has %d background process(es) running that may still use the host profile. Launching directly often activates the old instance without applying Portable Data Isolation.",
	PortableLaunchContinueBtn:     "Launch Anyway",
	PortableLaunchRestartBtn:      "End Background & Relaunch",
	SwSetClearLaunchConfig:        "Clear Launch Config",
	SwSetViewHelpBtn:              "View Help (--help)",
	SwSetSavedToast:               "Software settings saved.",
	SwSetUnsavedTitle:             "Unsaved Changes",
	SwSetUnsavedMessage:           "You have unsaved changes in Software Settings. Save before closing?",
	SwSetUnsavedSaveAndClose:      "Save & Close",
	SwSetNavGeneral:               "General",
	SwSetNavPath:                  "User Path",
	SwSetNavArgs:                  "Launch Args",
	SwSetNavPresets:               "Quick Launch",
	SwSetNavPortable:              "Data Isolation",
	SwSetNavEnv:                   "Environment",
	SwSetGeneralOverview:          "Overview & Actions",
	SwSetInstallPathLabel:         "Install Directory",
	SwSetArchivePathLabel:         "Archive File",
	SwSetMainExeSection:           "Main Executable",
	SwSetMainExeApplyBtn:          "Set as Main",
	SwSetMainExeUpdatedToast:      "Main executable updated.",
	SwSetRenameApplyBtn:           "Rename & Migrate",
	SwSetDangerSection:            "Remove or Delete",
	SwSetDangerDesc:               "Remove from managed list; you can choose whether to delete files in the confirmation dialog.",
	SwSetArgsTargetExe:            "Target Executable",
	SwSetArgsMainTag:              "Main",
	SwSetArgsAltSummary:           "Configured Arguments for Other Executables",
	SwSetArgsPreviewLabel:         "Command Preview",
	SwSetPresetsSection:           "Quick Launch Presets (Launch Other Menu)",
	SwSetPresetsDesc:              "Add named argument presets to appear in the 'Launch Other Program' menu. Temporary environment variables are inherited.",
	SwSetPresetTargetExe:          "Target Executable",
	SwSetPresetFollowMainFmt:      "Follow Main (%s)",
	SwSetPresetNameLabel:          "Preset Name",
	SwSetPresetArgsLabel:          "Command Arguments",
	SwSetPresetNamePlaceholder:    "e.g. Dev Mode, Incognito",
	SwSetPresetArgsPlaceholder:    "e.g. --port 8080 --dev (leave empty for none)",
	SwSetPresetAddBtn:             "Add Preset",
	SwSetPresetUpdateBtn:          "Update",
	SwSetPresetEdit:               "Edit Preset",
	SwSetPresetMoveUp:             "Move Up",
	SwSetPresetMoveDown:           "Move Down",
	SwSetPresetNameRequired:       "Please enter a preset name.",
	SwSetPresetNoArgs:             "(no arguments)",
	SwSetPresetEmpty:              "No quick launch presets yet.",

	HelpTitleFmt:        "Program Help — %s",
	HelpTargetExe:       "Executable",
	HelpArgsPlaceholder: "Enter help flags, e.g. --help, -h, /?, or leave empty",
	HelpRunBtn:          "Run",
	HelpStopBtn:         "Stop",
	HelpRunning:         "Running...",
	HelpRunningCmdFmt:   "Running: %s",
	HelpExitCodeFmt:     "Exit %d · %s",
	HelpTimedOutBadge:   "Timed Out",
	HelpCanceledBadge:   "Stopped",
	HelpErrorBadge:      "Failed",
	HelpTimedOutHint:    "Timed out after 10s and was terminated. This program may not support CLI help or may be a GUI app.",
	HelpCanceledHint:    "Command was stopped.",
	HelpTruncatedHint:   "Output exceeded 256 KB and was truncated.",
	HelpEmptyOutput:     "No help output was produced. Try -h, /?, or verify that this program supports CLI help.",
	HelpCopyOutput:      "Copy Output",
	HelpCopiedToast:     "Help output copied to clipboard.",
	HelpNoExecutable:    "No executable configured or installation directory is missing.",

	DupDetected:           "Duplicate Detected",
	DupHelpFmt:            "Software name '%s' conflicts with existing items. Choose how to proceed:",
	DupExistingFmt:        "Managed software: %s (%s)",
	DupInstallDirFmt:      "Installation directory exists: %s",
	DupArchiveFmt:         "Archive file exists: %s",
	DupRenameHint:         "Enter a new name to rename and add:",
	DupRenameAdd:          "Rename & Add",
	DupOverwrite:          "Overwrite",
	DupBackupOverwrite:    "Backup & Overwrite",
	DupCurrentVersionFmt:  "Current version: %s",
	DupIncomingVersionFmt: "Incoming version: %s",
	DupVersionCompareFmt:  "Version change: %s → %s",
	DupVersionSameSuffix:  " (same version)",
	DupUpdateTitle:        "New Version Detected",
	DupUpdateHelpFmt:      "A newer version of '%s' was detected. Replace the currently installed version?",
	DupReplaceTitle:       "Existing Software Detected",
	DupReplaceHelpFmt:     "The incoming file matches managed software '%s'. Replace the existing version?",
	DupIncomingFileFmt:    "Incoming file: %s",
	DupIncomingFolderFmt:  "Incoming folder: %s",
	DupOldInstallDirFmt:   "Current install directory: %s",
	DupVersionOlderSuffix: " (older than current)",
	DupKeepBothHint:       "To keep the existing version and add separately, edit the name below:",
	DupKeepBothAdd:        "Keep Both & Add",
	DupReplace:            "Replace",
	DupBackupReplace:      "Backup & Replace",

	DeleteSoftwareFmt:        "Delete %s",
	DeleteUnmanagedFmt:       "Are you sure you want to delete this %s? This cannot be undone.",
	DeleteManagedHint:        "Are you sure you want to remove this software from the managed list?",
	DeleteInstallDir:         "Also delete installation directory",
	DeleteArchive:            "Also delete archive file",
	DeletePortableData:       "Also delete portable data isolation folder",
	DeleteBackupHintMsg:      "Are you sure you want to delete this backup? Its associations will be cleared.",
	DeletePathCleanupHintFmt: "Removing management will automatically clean up %d registered User Path entry(s).",

	ScanArchiveTitle:       "Scan & Archive",
	ScanArchiveHintFmt:     "Scan subdirectories in '%s' and register them as managed software?",
	ScanArchiveBackupOnFmt: "New backups will be saved to: %s",
	ScanArchiveBackupOff:   "No backup ZIP will be created.",
	ScanArchiveToggle:      "Create backups for unmatched software",
	ScanArchiveToggleHint:  "When enabled, creates a timestamped ZIP backup for directories with no matching archive.",
	ScanArchiveStart:       "Start Scan",
	ScanScanning:           "Scanning...",
	ScanProgressFmt:        "%d / %d (%d%%)",
	ScanCurrentFmt:         "Current: %s",
	ScanSummaryTitle:       "Scan Complete",
	ScanSummaryInstallFmt:  "Install directory: %s",
	ScanSummaryArchiveFmt:  "Backup directory: %s",
	ScanSummaryTotalFmt:    "Total processed: %d",
	ScanSummaryArchivedFmt: "Succeeded: %d",
	ScanSummarySkippedFmt:  "Skipped: %d",
	ScanSummaryFailedFmt:   "Failed: %d",
	ScanSummaryMoreFmt:     "And %d more failures...",
	AssocFoundFmt:          "Found %d Archive Associations",
	AssocHint:              "The following folders have matching archive candidates. Choose which ones to associate:",
	AssocSkipAll:           "Skip All",
	AssocApply:             "Apply Associations",
	AssocNoMatchKeepBackup: "(Do not associate)",

	ArchiveTitle:             "Archive Manager",
	BackupTitle:              "Backups",
	ArchiveFiles:             "Archives",
	ArchiveNoArchiveFiles:    "No archive files",
	ArchiveNoArchiveHint:     "Archived software packages will appear here.",
	ArchiveBackupFiles:       "Backups",
	ArchiveNoBackupFiles:     "No backup files",
	BackupNoBackupHint:       "Click Create Backup above to back up managed software.",
	ArchiveOpenArchiveDir:    "Open Archive Dir",
	ArchiveOpenBackupDir:     "Open Backup Dir",
	ArchiveLinked:            "Linked",
	ArchiveUnlinked:          "Unlinked",
	ArchiveManualLink:        "Manual Link",
	ArchiveRestore:           "Restore",
	ArchiveCreateBackup:      "Create Backup",
	ArchiveCreatingBackup:    "Creating backup...",
	ArchiveBackupCreatedFmt:  "Backup created: %s",
	ArchiveDeleteArchive:     "Delete Archive",
	ArchiveDeleteBackup:      "Delete Backup",
	ArchiveDeleteArchiveHint: "Are you sure you want to delete this archive file?",
	ArchiveDeleteBackupHint:  "Are you sure you want to delete this backup file? Linked references will be cleared.",
	ArchiveNoAvailableSw:     "No Available Software",
	ArchiveNoAvailableSwHint: "No managed software available. Please add software first.",
	ArchiveLinkArchive:       "Link Archive to Software",
	ArchiveLinkBackup:        "Link Backup to Software",
	ArchiveLinkAction:        "Link",
	ArchiveLinkSuccess:       "Archive has been linked to software.",
	ArchiveUnlinkAction:      "Unlink",
	ArchiveUnlinkSuccess:     "Unlinked successfully.",
	ArchiveDuplicateMsg:      "Target install folder or archive already exists. Back up existing folder and restore?",
	ArchiveBackupAndRestore:  "Backup & Restore",
	ArchiveRevealInExplorer:  "Show in Explorer",
	ArchiveSearchPlaceholder: "Search archives or pinyin...",
	BackupSearchPlaceholder:  "Search backups or pinyin...",

	DialogSelectExecutable: "Select Main Executable",
	DialogNoExecutable:     "No executables found",

	SettingsTitle:                    "Settings",
	SettingsBack:                     "Back",
	SettingsNavGeneral:               "General",
	SettingsNavGeneralDesc:           "Configure display language, window close behavior, auto-start, and GitHub download mirror",
	SettingsNavStorage:               "Storage & Paths",
	SettingsNavStorageDesc:           "Configure install directory, archive folder, portable relative paths, and data snapshots",
	SettingsNavArchive:               "Archives & Detection",
	SettingsNavArchiveDesc:           "Configure archive extraction, 7-Zip diagnostics, and executable scanning",
	SettingsNavAppearance:            "Appearance",
	SettingsNavAppearanceDesc:        "Customize app font, light/dark theme, and accent color",
	SettingsNavLauncher:              "Tile Launcher",
	SettingsNavLauncherDesc:          "Configure global hotkey, floating panel auto-hide, and grid columns",
	SettingsNavLabs:                  "Labs",
	SettingsNavLabsDesc:              "Try experimental features under active development and toggle them on demand",
	SettingsNavAbout:                 "About & Logs",
	SettingsNavAboutDesc:             "View version info, check for updates, and manage file logging",
	SettingsGeneralCard:              "General & System",
	SettingsNetworkCard:              "Network & Downloads",
	SettingsLabsHintTitle:            "Experimental Features",
	SettingsLabsHintDesc:             "Features in Labs are still evolving and disabled by default. You can toggle them anytime without affecting your managed apps or local data.",
	SettingsLabsBadge:                "Experimental",
	SettingsLabsCatalogCard:          "Software Catalog",
	SettingsLabsCatalogToggle:        "Enable Software Catalog",
	SettingsLabsCatalogToggleDesc:    "Show the Catalog entry in the sidebar to browse/install packages, manage remote sources, and drop .cdpkg.json / .cdbundle.json manifests",
	SettingsLabsCatalogEnabledToast:  "Software Catalog enabled — now available in the sidebar",
	SettingsLabsCatalogDisabledToast: "Software Catalog disabled",
	SettingsDevHint:                  "Notice",
	SettingsDevHintContent:           "This is currently a development version. Please report any issues you encounter.",
	SettingsStorage:                  "Storage",
	SettingsUseRelativePaths:         "Relative Path Mode (USB / Portable)",
	SettingsUseRelativePathsDesc:     "Store install, archive, and launch paths relative to CarryDock.exe so the entire folder works from any USB drive or PC with zero setup",
	SettingsRelativeBaseDirFmt:       "Base directory: %s",
	SettingsRelativeResolvedPathFmt:  "Resolved path: %s",
	SettingsRelativeCrossDriveHint:   "Path is on a different drive from CarryDock.exe and will stay absolute until moved to the same drive.",
	SettingsRelativeCrossDriveToast:  "Path saved as absolute because it is on a different drive from CarryDock.exe.",
	SettingsRelativeConvertNow:       "Sync & Convert Now",
	SettingsRelativeEnabledToastFmt:  "Relative path mode enabled (%d setting and %d software paths converted).",
	SettingsRelativeEnabledSimple:    "Relative path mode enabled. Paths will be stored relative to CarryDock.exe.",
	SettingsRelativeDisabledToastFmt: "Relative path mode disabled (%d setting and %d software paths restored to absolute).",
	SettingsRelativeDisabledSimple:   "Relative path mode disabled. Paths will be stored as absolute.",
	SettingsRelativePartialTitle:     "Some Paths Kept Absolute",
	SettingsRelativePartialBodyFmt:   "Relative path mode is enabled, but %d setting path(s) and %d software path(s) are on a different drive from CarryDock.exe and remain absolute.",
	SettingsRelativeInstallHolder:    "Enter or browse install dir (e.g. .\\Apps or .)",
	SettingsRelativeArchiveHolder:    "Leave blank for ~archives inside install dir (e.g. .\\~archives)",
	SettingsInstallPath:              "Installation Directory",
	SettingsInstallPathHolder:        "Enter or browse portable software root directory",
	SettingsSaveInstallPath:          "Save Install Path",
	SettingsInstallPathSaved:         "Installation path saved.",
	SettingsArchivePath:              "Archive Directory (optional; defaults to ~archives inside install dir)",
	SettingsArchivePathHolder:        "Leave blank to use ~archives inside install directory",
	SettingsSaveArchivePath:          "Save Archive Path",
	SettingsArchivePathSaved:         "Archive path saved.",
	SettingsConfigFilePath:           "Configuration File",
	SettingsOpenFileLocation:         "Open Location",
	SettingsArchiveHandling:          "Archive Handling",
	SettingsRemoveNested:             "Remove redundant nested directories",
	SettingsRemoveNestedDesc:         "Flatten single top-level folder automatically after extraction",
	SettingsSaveArchiveHandling:      "Save Archive Settings",
	SettingsArchiveHandlingSaved:     "Archive handling settings saved.",
	SettingsTest7Zip:                 "Test 7-Zip Detection",
	SettingsTest7ZipDesc:             "Check if 7-Zip is installed for RAR and 7Z extraction",
	SettingsTest7ZipTitle:            "7-Zip Path Detection",

	CatalogTitle:                     "Catalog",
	CatalogSubtitle:                  "Supports CarryDock native catalogs, Scoop buckets, and local SPS packs",
	CatalogSearchPlaceholder:         "Search name, ID, summary, tags, or pinyin...",
	CatalogFilterAll:                 "All",
	CatalogFilterInstalled:           "Installed",
	CatalogFilterUpdates:             "Updates",
	CatalogFilterPortable:            "Pure Portable",
	CatalogSourceAll:                 "All Enabled Sources",
	CatalogSyncBtn:                   "Sync Index",
	CatalogSyncing:                   "Syncing...",
	CatalogManageSources:             "Sources",
	CatalogImportFile:                "Import Manifest",
	CatalogEmptyTitle:                "No catalog sources enabled yet",
	CatalogEmptyDesc:                 "Enable a built-in Scoop preset, add a CarryDock native source, or drag a .cdpkg.json / .sps / Scoop .json / offline .zip onto the window.",
	CatalogEnableScoopMain:           "Enable Scoop Main",
	CatalogNoMatch:                   "No matching packages found",
	CatalogBadgeInstalled:            "Installed",
	CatalogBadgeInstalledNoVersion:   "Installed (Unversioned)",
	CatalogVersionUntrackedHint:      "Matched a local managed app by name without version metadata; install or upgrade in-place from the catalog once to record its version for update checks",
	CatalogVersionUntrackedTitle:     "Installed Without Catalog Version Metadata",
	CatalogVersionUntrackedDesc:      "This app was matched by name (likely added manually) and has no catalog version recorded yet, so updates cannot be detected automatically. Click \"Upgrade In-Place (Preserve Data)\" below once to write version metadata.",
	CatalogBadgeUpdateFmt:            "Update %s → %s",
	CatalogBadgePartial:              "Script Notice",
	CatalogBadgeUnsupported:          "Unsupported",
	CatalogBadgePortable:             "Portable",
	CatalogDetailTitle:               "Package Details",
	CatalogInstallBtn:                "Download & Install",
	CatalogUpgradeBtn:                "Upgrade In-Place (Preserve Data)",
	CatalogExportBtn:                 "Export .cdpkg.json",
	CatalogExportSaved:               "Exported CarryDock native manifest",
	CatalogHashVerified:              "Integrity hash verification enabled",
	CatalogHashMissing:               "No hash checksum provided (verify source trust)",
	CatalogPlainHTTPWarn:             "Uses plaintext HTTP download URL",
	CatalogScriptsWarnTitle:          "Scoop scripts detected (blocked for safety)",
	CatalogScriptsWarnDesc:           "CarryDock never executes arbitrary PowerShell scripts automatically. Review the skipped script snippets below:",
	CatalogPersistTitle:              "Upgrade Persistence (Atomic Move-Out/Back)",
	CatalogFirstInstallTitle:         "First-Install Initialization",
	CatalogPortablePresetOn:          "Manifest recommends CarryDock portable data isolation",
	CatalogArtifactsTitle:            "Download Artifacts",
	CatalogNotesTitle:                "Notes",
	CatalogInstallingFmt:             "Processing (%d/%d): %s",
	CatalogInstallDone:               "Package installed and managed",
	CatalogUpgradeDone:               "Package upgraded in-place with user data preserved",
	CatalogSourcesTitle:              "Manage Catalog Sources",
	CatalogPresetsTitle:              "Built-in Presets (Opt-in)",
	CatalogCustomSourcesTitle:        "Custom Sources",
	CatalogAddSourceTitle:            "Add Catalog Source",
	CatalogSourceKindNative:          "CarryDock Native",
	CatalogSourceKindScoop:           "Scoop Bucket",
	CatalogSourceKindSPS:             "Local SPS Pack",
	CatalogSourceNamePlaceholder:     "Display name (e.g. My Tools)",
	CatalogSourceLocationPlaceholder: "HTTPS catalog.json / GitHub owner/repo / local dir or .zip",
	CatalogSourceBranchPlaceholder:   "Branch (default master)",
	CatalogSourceAddBtn:              "Add & Sync",
	CatalogSourceSyncDoneFmt:         "Synced %s (%d packages)",
	CatalogSourceSyncedCountFmt:      "%d packages",
	CatalogSourceNotSynced:           "Not synced",
	CatalogMirrorLabel:               "GitHub Mirror Prefix",
	CatalogMirrorDesc:                "Optional prefix applied when downloading app updates, syncing repos, or fetching GitHub assets (leave empty for direct access)",
	CatalogMirrorPlaceholder:         "e.g. https://gh-proxy.com/",
	CatalogMirrorSaved:               "Saved GitHub mirror setting",
	CatalogDropSourceTitle:           "Catalog Source Detected",
	CatalogDropSourceMsgFmt:          "Detected \"%s\" as a %s catalog pack. Add it as a local source and sync now?",
	CatalogDropSourceAddBtn:          "Add as Source",
	CatalogCancelSyncBtn:             "Cancel Sync",
	CatalogSyncMultiFailTitle:        "Some Catalog Sources Failed to Sync",
	CatalogUpdateAllFmt:              "Update All (%d)",
	CatalogQueueBannerFmt:            "Background (%d/%d): %s",
	CatalogQueueCancelAll:            "Cancel All",
	CatalogQueueDoneFmt:              "Completed %d package install/upgrade(s)",
	CatalogQueuePartialFailTitle:     "Some Packages Failed",
	CatalogQueuePartialFailFmt:       "Succeeded: %d, Failed: %d:\n%s",
	CatalogQueueEnqueuedFmt:          "Queued %d updatable package(s)",
	CatalogInstallingStage:           "Extracting and installing...",
	CatalogCheckUpdateBtn:            "Check Update",
	CatalogCheckingUpdate:            "Checking...",
	CatalogUpToDate:                  "Already up to date",
	CatalogUpdateFoundFmt:            "Found new version v%s; download info updated",
	CatalogBrowseFolder:              "Folder",
	CatalogHideToBackground:          "Run in Background",
	CatalogCategoryAll:               "All Categories",
	CatalogCategoryUncategorized:     "Uncategorized",
	CatalogCategoryDevelopment:       "Development",
	CatalogCategoryCLI:               "CLI & Terminal",
	CatalogCategoryNetwork:           "Network",
	CatalogCategoryMedia:             "Media",
	CatalogCategorySystem:            "System",
	CatalogCategoryUtility:           "Utilities",
	CatalogCategoryArchive:           "Archive",
	CatalogCategoryEditor:            "Editor & Office",
	CatalogCategorySecurity:          "Security",
	CatalogCategoryGame:              "Games",
	CatalogSortDefault:               "Default Sort",
	CatalogSortName:                  "Name A-Z",
	CatalogSortInstalled:             "Installed First",
	CatalogSortCompat:                "Pure Portable First",
	CatalogSortSizeDesc:              "Size: Large First",
	CatalogSortSizeAsc:               "Size: Small First",
	CatalogDetailSizeFmt:             "Package %s",
	CatalogDetailSizeProbing:         "Fetching size...",
	CatalogSyncProgressFmt:           "Syncing: %s...",
	CatalogSyncProgressBytesFmt:      "Syncing: %s (%s)",
	CatalogRowActionInstall:          "Install",
	CatalogRowActionUpgrade:          "Upgrade",
	CatalogRowActionLaunch:           "Launch",
	CatalogBadgeInstalling:           "Installing",
	CatalogBadgeQueued:               "Queued",
	CatalogInstallOptionsTitle:       "Install Options",
	CatalogArchLabel:                 "Architecture",
	CatalogCustomNameLabel:           "Custom Name",
	CatalogCustomNamePlaceholder:     "Leave empty to use package name",
	CatalogRetainArchiveOpt:          "Retain downloaded archive for this install",
	CatalogBackupBeforeUpgradeOpt:    "Create a local backup before upgrading",
	CatalogBindVersionBtnFmt:         "Bind current version as v%s",
	CatalogBindVersionBtn:            "Bind to this catalog entry",
	CatalogBindVersionDoneFmt:        "Bound \"%s\" to catalog version %s",
	CatalogOpenFolderBtn:             "Open Folder",
	CatalogViewInCatalog:             "View in Catalog",
	CatalogSourceMetaFmt:             "Catalog: %s · %s",
	CatalogSourceEditTitle:           "Edit Custom Source",
	CatalogSourceSaveBtn:             "Save Changes",
	CatalogSourceCancelEdit:          "Cancel Edit",
	CatalogSourceSyncedAtFmt:         "Last synced: %s",
	CatalogSourceViewError:           "Details",
	CatalogSourceErrorDetailTitle:    "Catalog Source Sync Error",
	CatalogSourceLocNativeHint:       "HTTPS catalog.json URL / local directory / offline .zip",
	CatalogSourceLocScoopHint:        "GitHub owner/repo, repo URL, or local bucket dir/.zip",
	CatalogSourceLocSPSHint:          "Local .sps directory or offline SyMenuSuite .zip only",
	CatalogSourceSPSNoHTTPErr:        "SPS sources only support local .sps directories or offline .zip packs, not HTTP URLs",
	CatalogSourceSavedToast:          "Updated catalog source",
	CatalogQueueWaitingUser:          "Waiting for executable or conflict confirmation...",
	CatalogGitHubTokenLabel:          "GitHub API Token (Optional)",
	CatalogGitHubTokenDesc:           "Optional read-only Personal Access Token to raise GitHub Release update check rate limit from 60/hr to 5000/hr (encrypted with Windows DPAPI on disk)",
	CatalogGitHubTokenPlaceholder:    "e.g. ghp_xxxx or github_pat_xxxx (leave blank for anonymous)",
	CatalogGitHubTokenSaved:          "Saved GitHub API Token",
	CatalogGitHubTokenShow:           "Show",
	CatalogGitHubTokenHide:           "Hide",
	CatalogReleaseNotesTitle:         "Release Notes",

	SettingsAutoStart:              "Launch at Windows startup",
	SettingsAutoStartDesc:          "Automatically start CarryDock when signing in to Windows (off by default)",
	SettingsAutoStartSilent:        "Start minimized to tray on startup",
	SettingsAutoStartSilentDesc:    "Keep the main window hidden on startup so the floating launcher stays ready in the tray",
	SettingsAutoStartEnabledToast:  "Enabled launch at startup",
	SettingsAutoStartDisabledToast: "Disabled launch at startup",
	SettingsSnapshotTitle:          "Portable Data & Config Snapshot",
	SettingsSnapshotDesc:           "Export or restore all managed apps' isolated portable data (_data) and persisted config files in one archive",
	SettingsSnapshotExport:         "Export Snapshot",
	SettingsSnapshotImport:         "Restore Snapshot",
	SettingsSnapshotExporting:      "Exporting portable data snapshot...",
	SettingsSnapshotImporting:      "Restoring portable data snapshot...",
	SettingsSnapshotExportDoneFmt:  "Exported snapshot for %d app(s) (%d isolated dir(s), %d persisted item(s))",
	SettingsSnapshotImportDoneFmt:  "Restored snapshot for %d app(s) (%d isolated dir(s), %d persisted item(s), %d skipped)",
	SettingsSnapshotPickSaveTitle:  "Export Portable Data Snapshot",
	SettingsSnapshotPickOpenTitle:  "Select Portable Data Snapshot",

	TileRunAsAdmin:                    "Run as Administrator",
	TileRunAsAdminBadge:               "Admin",
	TileRunAsAdminTip:                 "Runs as Administrator by default (UAC)",
	TileAddToDesktop:                  "Send to Desktop Shortcut",
	TileAddedToDesktopFmt:             "Created desktop shortcut for \"%s\"",
	TileAddToDesktopErrFmt:            "Failed to create desktop shortcut: %s",
	SwSetProfileSection:               "Tags, Notes & Advanced Launch",
	SwSetRunAsAdminLabel:              "Always run as Administrator (UAC)",
	SwSetRunAsAdminDesc:               "Elevate when launching the main executable (uses Windows UAC directly without child env/portable-dir injection)",
	SwSetWorkDirLabel:                 "Custom Working Directory",
	SwSetWorkDirDesc:                  "Leave blank to use the executable's folder; supports %INSTALL_DIR% / %EXE_DIR% and relative paths",
	SwSetWorkDirPlaceholder:           "Leave blank for default, or choose a folder",
	SwSetIconLabel:                    "Custom Icon",
	SwSetIconDesc:                     "Supports .png / .ico / .exe files — ideal for CLI tools and scripts without embedded icons",
	SwSetIconPlaceholder:              "Leave blank to extract from executable",
	SwSetIconPick:                     "Choose Icon",
	SwSetIconClear:                    "Reset",
	SwSetTagsLabel:                    "Tags",
	SwSetTagsPlaceholder:              "Comma-separated tags, e.g. dev, utility, cli",
	SwSetNotesLabel:                   "Notes",
	SwSetNotesPlaceholder:             "Optional notes or usage tips (searchable on Home)",
	HomeSortDefault:                   "Default Order",
	HomeSortRecent:                    "Recently Used",
	HomeSortFrequent:                  "Most Used",
	HomeSortName:                      "Name (A-Z)",
	HomeAllTags:                       "All Tags",
	HomeTagFilterFmt:                  "Tag: %s",
	CatalogIncludePrereleaseOpt:       "Include prerelease versions when checking updates",
	CatalogUpdateFoundWithHashFmt:     "Found v%s (checksum hash matched automatically)",
	CatalogCheckStandaloneBtn:         "Check Standalone Updates",
	CatalogCheckingStandalone:         "Checking...",
	CatalogStandaloneUpdatesQueuedFmt: "Found %d standalone package update(s) and queued for upgrade",
	CatalogStandaloneUpdatesNone:      "No standalone package updates found (requires update.githubRelease)",
	CatalogBundleBtn:                  "Bundle",
	CatalogBundleModalTitle:           "Catalog Install Bundle (Export / Restore)",
	CatalogBundleExportBtn:            "Export Bundle",
	CatalogBundleExportDesc:           "Export installed catalog packages and remote sources to .cdbundle.json for quick migration",
	CatalogBundleImportBtn:            "Import Bundle",
	CatalogBundleImportDesc:           "Choose or drop a .cdbundle.json file to restore sources and batch-install missing packages",
	CatalogBundleExportSaved:          "Exported catalog install bundle",
	CatalogBundleRestoreTitle:         "Confirm Bundle Restore",
	CatalogBundleRestoreDescFmt:       "Bundle \"%s\" includes %d source(s) and %d package(s). Missing remote sources will be added/enabled and synced, then uninstalled packages will be queued.",
	CatalogBundleRestoreConfirm:       "Sync & Batch Restore",
	CatalogBundleRestoreWorking:       "Syncing sources required by bundle...",
	CatalogBundleRestoreQueuedFmt:     "Queued %d package(s) to restore (%d already installed)",
	CatalogBundleRestoreAllInstalled:  "All packages in this bundle are already installed",
	CatalogBundleRestoreMissingFmt:    "Queued %d package(s) (%d already installed). %d package(s) could not be found in enabled sources:\n%s",
	SettingsRetainCatalogArchives:     "Retain downloaded catalog archives",
	SettingsRetainCatalogArchivesDesc: "Save online catalog downloads to the archive directory for offline rehosting; disable to save USB drive space",
	SettingsExecRecognition:           "Executable Recognition",
	SettingsMaxSearchDepth:            "Max Search Depth",
	SettingsExecExtensions:            "Executable Extensions",
	SettingsNoExtensions:              "No extensions selected",
	SettingsSelectExtensions:          "Edit Extensions",
	SettingsSaveExecSettings:          "Save Recognition Settings",
	SettingsExecSettingsSaved:         "Executable recognition settings saved.",
	SettingsCommonExtensions:          "Common Extensions",
	SettingsCustomExtensions:          "Custom Extension",
	SettingsExtPlaceholder:            "e.g. exe or .cmd",
	SettingsExtInvalid:                "Please enter a valid extension.",
	SettingsExtExists:                 "This extension already exists.",
	SettingsExtSelectAtLeastOne:       "Please keep at least one extension.",
	SettingsAppearance:                "Appearance",
	SettingsAppFont:                   "Application Font",
	SettingsSystemDefaultFont:         "Auto Default",
	SettingsPresetFonts:               "Preset Fonts",
	SettingsSystemFonts:               "System Fonts",
	SettingsFontUnavailable:           "Unavailable",
	SettingsFontDefaultDescFmt:        "Priority: PingFang → HarmonyOS → YaHei (Active: %s)",
	SettingsFontDefaultDescPlain:      "Priority: PingFang → HarmonyOS → YaHei",
	SettingsFontMissingWarnFmt:        "Font not installed on this system; falling back to %s",
	SettingsFontLoading:               "Loading system fonts...",
	SettingsThemeMode:                 "Theme Mode",
	SettingsThemeModeDesc:             "Switch between light and dark appearance, or follow system",
	SettingsThemeModeSystem:           "System",
	SettingsThemeModeLight:            "Light",
	SettingsThemeModeDark:             "Dark",
	SettingsThemeColor:                "Theme Color",
	SettingsThemeColorDesc:            "Customize accent color for buttons and highlights",
	SettingsThemeColorSystem:          "System",
	SettingsThemeColorCustom:          "Custom",
	SettingsColorBlue:                 "Blue",
	SettingsColorSky:                  "Sky",
	SettingsColorTeal:                 "Teal",
	SettingsColorGreen:                "Green",
	SettingsColorPurple:               "Purple",
	SettingsColorPink:                 "Pink",
	SettingsColorOrange:               "Orange",
	SettingsColorRed:                  "Red",
	SettingsLanguage:                  "Language",
	SettingsSaveLanguage:              "Save Language",
	SettingsLanguageSaved:             "Language saved.",
	SettingsLogSettings:               "Logging",
	SettingsEnableFileLogging:         "Enable File Logging",
	SettingsEnableFileLoggingMsg:      "Write logs to disk for troubleshooting",
	SettingsLogLevel:                  "Log Output Level",
	SettingsLogLevelDesc:              "Control the minimum severity strategy for console and file logs",
	SettingsLogLevelDebug:             "Debug (DEBUG)",
	SettingsLogLevelInfo:              "Standard (INFO)",
	SettingsLogLevelWarn:              "Warning (WARN)",
	SettingsLogLevelError:             "Error Only (ERROR)",
	SettingsLogLevelDebugHint:         "Current strategy: Output all logs (DEBUG / INFO / WARN / ERROR), including list refresh, metadata extraction, and backup matching details",
	SettingsLogLevelInfoHint:          "Current strategy: Output standard and error logs (INFO / WARN / ERROR) for software hosting, extraction, backup, linking, and updates",
	SettingsLogLevelWarnHint:          "Current strategy: Output only warnings and errors (WARN / ERROR), omitting routine operations",
	SettingsLogLevelErrorHint:         "Current strategy: Output only errors (ERROR) when operations fail",
	SettingsLogFilePath:               "Log File",
	SettingsLogSettingsSaved:          "Log settings saved.",
	SettingsAbout:                     "About",
	SettingsVersion:                   "Version",
	SettingsBuildTime:                 "Build Time",
	SettingsWebsite:                   "Official Website",
	SettingsGitHub:                    "GitHub Repository",
	SettingsChangelog:                 "Changelog",
	SettingsCurrentChangelog:          "Current Version Changelog",
	SettingsLatestChangelog:           "Latest Version Changelog",
	SettingsAllChangelog:              "All Releases",
	SettingsCheckUpdate:               "Check for Updates",
	SettingsCheckUpdateOnStartup:      "Check for Updates on Startup",
	SettingsCheckUpdateOnStartupMsg:   "Automatically check for new versions in the background on startup",
	SettingsCheckPrereleaseUpdates:    "Check for Beta Updates",
	SettingsCheckPrereleaseUpdatesMsg: "Include pre-release (beta) versions when checking for updates; may contain unstable features",
	SettingsUpdateSettingsSaved:       "Update settings saved.",
	SettingsReinstallLatest:           "Reinstall Latest Version",
	SettingsReinstallConfirm:          "Reinstall Application",
	SettingsReinstallMessage:          "This will download and reinstall the latest GitHub release while preserving your configuration. Continue?",
	SettingsReinstallButton:           "Reinstall",
	SettingsUnsavedTitle:              "Unsaved Changes",
	SettingsUnsavedMessage:            "You have unsaved changes in Settings. Save before leaving?",
	SettingsDiscardChanges:            "Discard",
	SettingsSaveAndContinue:           "Save & Continue",
	SettingsSaveAll:                   "Save All",
	SettingsDevUnlocked:               "Developer Options enabled",
	SettingsUnsavedBadge:              "Unsaved",

	UpdateChecking:                 "Checking for updates...",
	UpdateUpToDate:                 "You are already on the latest version.",
	UpdateAvailableTitle:           "Update Available",
	UpdateAvailableBadge:           "Update",
	UpdatePrereleaseBadge:          "Pre-release",
	UpdatePrereleaseAvailableBadge: "Beta",
	UpdateAvailableBtnFmt:          "Update to %s",
	UpdateNewVersionFmt:            "New Version Available: %s",
	UpdateNewPrereleaseVersionFmt:  "New Beta Available: %s",
	UpdateVersionSpanFmt:           "Current %s → Latest %s",
	UpdateMultiVersionBadgeFmt:     "Includes %d versions",
	UpdateContent:                  "Release Notes",
	UpdateDownloadBtn:              "Download & Update",
	UpdateDownloading:              "Downloading update...",
	UpdateInstalling:               "Preparing to install update...",
	UpdateCancelled:                "Download cancelled.",
	UpdateFailedFmt:                "Update failed: %s",

	ChangelogModalTitle:            "Changelog",
	ChangelogTabCurrent:            "Current",
	ChangelogTabLatest:             "Latest",
	ChangelogTabAll:                "All Releases",
	ChangelogLoading:               "Loading release notes...",
	ChangelogEmpty:                 "No release notes available.",
	ChangelogLoadFailedFmt:         "Failed to load release notes: %s",
	ChangelogCurrentFallbackFmt:    "No dedicated release notes for %s yet; showing bundled changelog (latest recorded: %s).",
	ChangelogAllOfflineFallbackFmt: "Could not reach GitHub (%s); showing bundled release history.",
	ChangelogViewOnGitHub:          "View on GitHub",
	ChangelogUpdateNow:             "Update Now",
	ChangelogUpToDateBadge:         "Up to Date",
	ChangelogCountBadgeFmt:         "%d releases",
	ChangelogLatestBadge:           "Latest",
	ChangelogCurrentBadge:          "Current",
	ChangelogNewBadge:              "New",
	ChangelogPendingHintFmt:        "%d newer versions available since your current version (%s → %s)",
	ChangelogViewAllUpdates:        "View Pending Updates",
	ChangelogExpandAll:             "Expand All",
	ChangelogCollapseAll:           "Collapse All",

	DevTitle:                 "Developer Options",
	DevHint:                  "Hidden debug screen for testing executable icon and metadata extraction.",
	DevIconTest:              "Icon Extraction Test",
	DevIconTestHint:          "Pick an .exe, .lnk, or .ico file to inspect icon, file description, and native version extraction.",
	DevToastTest:             "Toast Notification UI Test",
	DevToastTestHint:         "Preview semantic icon badges, border accents, single/multi-line layout, action buttons, stacking, and enter/exit transitions.",
	DevToastBtnSuccess:       "Success",
	DevToastBtnInfo:          "Info",
	DevToastBtnWarning:       "Warning",
	DevToastBtnError:         "Error",
	DevToastBtnSingle:        "Single-line",
	DevToastBtnAction:        "With Action",
	DevToastBtnLong:          "Long Wrap",
	DevToastBtnStack:         "Stack x3",
	DevToastBtnClear:         "Clear All",
	DevToastInfoTitle:        "Notice",
	DevToastSuccessMsg:       "Settings have been saved and applied to the workspace.",
	DevToastInfoMsg:          "This is an informational toast for general status updates and routine feedback.",
	DevToastWarningMsg:       "Target process is still running in the background; some changes apply after restart.",
	DevToastErrorMsg:         "Failed to reach remote catalog source: request timed out. Please check your network or proxy.",
	DevToastSingleTitle:      "Copied to clipboard",
	DevToastActionTitle:      "Software Archived",
	DevToastActionMsg:        "CarryDock Demo was moved to archives. You can undo this action.",
	DevToastActionBtn:        "Undo",
	DevToastActionClickedMsg: "Toast action button callback triggered.",
	DevToastLongTitle:        "Long Text Wrapping Test",
	DevToastLongMsg:          "This is an intentionally long description to verify automatic wrapping at max card width, top alignment of the semantic icon badge and dismiss button, and overall breathing room.",
	DevExtractFailed:         "Extraction Failed",
	DevExtractFailedMsg:      "Could not extract an icon from the selected file.",
	DevFileName:              "File: ",
	DevFileDesc:              "Description: ",
	DevFileVersion:           "Version: ",
	DevMethod1:               "32 × 32 Preview",
	DevMethod1Desc:           "Standard list view icon size",
	DevMethod2:               "64 × 64 Preview",
	DevMethod2Desc:           "Grid view large icon size",
	DevMethod3:               "Button Preview",
	DevMethod3Desc:           "Icon rendered inside native buttons",
	DevButtonWithIcon:        "Button",
	DevIconHint:              "Icons above are extracted via Windows native API / Shell and drawn on GPU.",
	DevHide:                  "Hide Developer Options",
	DevHiddenFeature:         "Hidden Feature",
	DevHiddenFeatureMsg:      "A placeholder easter egg entry.",
	DevHiddenButton:          "Hidden",

	// Tile Launcher
	NavLauncher:                        "Launcher",
	LauncherPopoutTooltip:              "Open Floating Tile Launcher",
	LauncherWindowTitle:                "CarryDock Tile Launcher",
	TrayOpenLauncherFmt:                "Open Tile Launcher (%s)",
	TrayShowMainWindow:                 "Show Main Window",
	TrayQuit:                           "Quit CarryDock",
	LauncherTitle:                      "Tile Launcher",
	LauncherOpenFloating:               "Floating Panel",
	LauncherNewGroup:                   "New Group",
	LauncherHiddenApps:                 "Hidden",
	LauncherHiddenAppsFmt:              "Hidden (%d)",
	LauncherSearchPlaceholder:          "Search tiles, apps, or pinyin...",
	LauncherKeyboardHint:               "Arrows navigate · Enter launches · Drag to reorder/group · Right-click to customize",
	LauncherOverlayHint:                "Arrows select · Enter launches · Esc hides",
	LauncherDefaultGroup:               "Default Group",
	LauncherEmptyTitle:                 "No Tiles to Display",
	LauncherEmptyHint:                  "Managed apps appear here automatically; check Hidden to restore hidden tiles.",
	LauncherNoSearchResults:            "No matching tiles found",
	LauncherPinOverlay:                 "Pin floating panel (keep open on blur/launch)",
	LauncherUnpinOverlay:               "Unpin floating panel",
	LauncherOpenMainWindow:             "Open Main Window",
	LauncherGroupRename:                "Rename Group",
	LauncherGroupDelete:                "Delete Group",
	LauncherGroupMoveUp:                "Move Group Up",
	LauncherGroupMoveDown:              "Move Group Down",
	LauncherGroupCollapse:              "Collapse Group",
	LauncherGroupExpand:                "Expand Group",
	LauncherGroupNameLabel:             "Group Name",
	LauncherGroupNamePlaceholder:       "e.g. Dev Tools, Daily Utilities",
	LauncherGroupNameEmptyErr:          "Please enter a group name",
	LauncherGroupCreateTitle:           "New Tile Group",
	LauncherGroupRenameTitle:           "Rename Group",
	LauncherGroupDropEmptyHint:         "Drag tiles into this group",
	LauncherTileSize:                   "Tile Size",
	LauncherTileSizeSmall:              "Small (1×1)",
	LauncherTileSizeMedium:             "Medium (2×2)",
	LauncherTileSizeWide:               "Wide (4×2)",
	LauncherTileSizeLarge:              "Large (4×4)",
	LauncherTileCustomize:              "Customize Appearance...",
	LauncherTileMoveToGroup:            "Move to Group",
	LauncherTileMoveEarlier:            "Move Earlier",
	LauncherTileMoveLater:              "Move Later",
	LauncherTileHide:                   "Hide from Launcher",
	LauncherTileUnhide:                 "Show in Launcher",
	LauncherTileUnpin:                  "Unpin from Launcher",
	LauncherTileShowInLauncher:         "Show in Tile Launcher",
	LauncherTileHideInLauncher:         "Hide from Tile Launcher",
	LauncherTileCustomTitle:            "Customize Tile",
	LauncherTileLabelField:             "Custom Display Name",
	LauncherTileLabelPlaceholder:       "Leave empty to use default app name",
	LauncherTileColorField:             "Tile Background",
	LauncherTileColorDefault:           "Default Soft",
	LauncherTileColorAccent:            "Soft Accent",
	LauncherTileColorCustom:            "Custom",
	LauncherTilePreview:                "Live Preview",
	LauncherGridColsFmt:                "%d-Col Grid",
	LauncherFolderDefaultName:          "Folder",
	LauncherFolderMergeHint:            "Drop to merge folder",
	LauncherFolderUnpack:               "Remove from Folder",
	LauncherFolderClose:                "Close",
	LauncherPinPresetMenu:              "Pin Launch Presets as Tiles",
	LauncherPinPresetToolbar:           "Presets",
	LauncherPinPresetEmptyTip:          "No launch presets available yet. Add them in Software Settings.",
	LauncherPinPresetAction:            "Pin to Tile Launcher",
	LauncherUnpinPresetAction:          "Unpin from Tile Launcher",
	LauncherPinPresetSaveFirst:         "Save software settings before pinning",
	LauncherPresetBadgeTipFmt:          "Launch Preset: %s\nArgs: %s",
	LauncherHiddenModalTitle:           "Hidden Tiles",
	LauncherHiddenModalEmpty:           "No tiles are currently hidden.",
	LauncherHiddenRestoreAll:           "Restore All",
	LauncherHiddenRestore:              "Restore",
	SettingsLauncher:                   "Tile Launcher",
	SettingsLauncherEnabled:            "Enable global hotkey",
	SettingsLauncherEnabledDesc:        "Summon the floating tile launcher from anywhere with a hotkey",
	SettingsLauncherHotkey:             "Global Hotkey",
	SettingsLauncherHotkeyDesc:         "Pick a preset or click Custom and press a key combo (e.g. Alt+Space, Ctrl+Alt+Q)",
	SettingsLauncherHotkeyCustom:       "Custom",
	SettingsLauncherHotkeyListening:    "Press shortcut...",
	SettingsLauncherHotkeyRecordHint:   "Press a key combination with a modifier (Ctrl / Alt / Shift / Win), or Esc to cancel",
	SettingsLauncherHotkeyNeedMod:      "Hold at least one modifier key (Ctrl / Alt / Shift / Win)",
	SettingsLauncherHotkeyCustomHolder: "Custom hotkey, e.g. Ctrl+Alt+Space",
	SettingsLauncherHotkeyInvalid:      "Invalid hotkey: include at least one modifier (Ctrl/Alt/Shift/Super) and a key",
	SettingsLauncherHotkeyConflictFmt:  "Failed to register %s (it may be occupied by another app): %s",
	SettingsLauncherHotkeySaved:        "Launcher hotkey updated",
	SettingsLauncherHideOnLaunch:       "Auto-hide after launching an app",
	SettingsLauncherHideOnLaunchDesc:   "Hide the floating launcher immediately after starting an app",
	SettingsLauncherHideOnBlur:         "Auto-hide when losing focus",
	SettingsLauncherHideOnBlurDesc:     "Hide the floating launcher when clicking outside it",
	SettingsCloseToTray:                "When closing the main window",
	SettingsCloseToTrayDesc:            "Choose whether closing the main window hides CarryDock to the system tray or quits completely",
	SettingsCloseToTrayMinimize:        "Minimize to tray",
	SettingsCloseToTrayQuit:            "Quit app",
	SettingsLauncherGridCols:           "Default Group Grid Columns",
	SettingsLauncherGridColsDesc:       "Horizontal grid columns per group (6 or 8 columns)",
	SettingsLauncherTestOpen:           "Open Floating Launcher",

	HomeAddSoftwareItem:             "Add Software (Archive / Executable)",
	HomeAddExternalFolderItem:       "Add External Folder Shortcuts...",
	HomeAddExternalFolderBtn:        "Add External Folder",
	FilterExternal:                  "External",
	FilterAllExternalFolders:        "All External Folders",
	FilterExternalFolderTipFmt:      "External folder: %s",
	FilterExternalFolderAllTip:      "Filter shortcuts by source external folder",
	HomeExternalBadge:               "External",
	HomeExternalTooltipFmt:          "External folder shortcut (read-only reference)\nSource: %s",
	HomeExternalPathMissing:         "Path Missing",
	HomeCannotLaunchMissingExt:      "The external folder or executable no longer exists on disk.",
	TileRenameExternal:              "Rename Shortcut",
	RemoveShortcut:                  "Remove Shortcut",
	DeleteExternalTitleFmt:          "Remove External Shortcut \"%s\"",
	DeleteExternalHint:              "This only removes the shortcut record from CarryDock and the launcher. Original folders and files on disk will never be deleted or modified.",
	RenameExternalTitle:             "Rename Shortcut",
	RenameExternalHint:              "Only updates the display name in CarryDock without touching the folder on disk.",
	RenameExternalLabel:             "Display Name:",
	RenameExternalPlaceholder:       "Enter display name",
	RenameExternalSuccess:           "Shortcut name updated.",
	RenameExternalFailedFmt:         "Failed to rename shortcut: %s",
	SwSetExternalBadge:              "External Shortcut",
	SwSetExternalRootLabel:          "External Source Root",
	SwSetDangerExternalDesc:         "Remove shortcut record from CarryDock only (keeps original files)",
	ExtFolderModalTitle:             "Add External Folder Shortcuts",
	ExtFolderPickTitle:              "Select an external folder to scan for software",
	ExtFolderChangeDir:              "Change Folder",
	ExtFolderModeByDir:              "By Folder",
	ExtFolderModeByExe:              "Flat Files",
	ExtFolderDepthFmt:               "Depth: %d",
	ExtFolderSearchPlaceholder:      "Filter name, path, or pinyin...",
	ExtFolderSelectAll:              "Select All",
	ExtFolderDeselectAll:            "Deselect All",
	ExtFolderStatsFmt:               "Selected %d / Available %d (Added %d)",
	ExtFolderScanning:               "Scanning external folder for software...",
	ExtFolderEmptyTitle:             "No Software Detected",
	ExtFolderEmptyHint:              "Try increasing scan depth or switching to Flat Files mode.",
	ExtFolderAlreadyAdded:           "Added",
	ExtFolderRootDirLabel:           "Root Folder",
	ExtFolderPlacementLabel:         "Launcher Placement",
	ExtFolderPlacementNewGroup:      "New Group (Recommended)",
	ExtFolderPlacementDefault:       "Default Group",
	ExtFolderPlacementHidden:        "Hide from Launcher",
	ExtFolderGroupNamePlaceholder:   "Enter launcher group name",
	ExtFolderImportBtnFmt:           "Import Selected (%d)",
	ExtFolderImportSuccessFmt:       "Added %d external shortcut(s)",
	ExtFolderImportSkippedFmt:       "Added %d external shortcut(s) (%d already existed)",
	ExtFolderImportModeShortcut:     "External Shortcuts",
	ExtFolderImportModeManaged:      "Add as Managed",
	ExtFolderModeShortcutDesc:       "Read-only reference; original files stay untouched",
	ExtFolderModeManagedDesc:        "Copy the entire folder into your install directory (keeps original)",
	ExtFolderManagedModalTitle:      "Add Folder as Managed Software",
	ExtFolderManagedScanning:        "Analyzing folder structure and executables...",
	ExtFolderManagedNameLabel:       "Software Name",
	ExtFolderManagedNamePlaceholder: "Enter managed software name",
	ExtFolderManagedExeLabel:        "Main Executable",
	ExtFolderManagedExeCountFmt:     "Main Executable (%d found)",
	ExtFolderManagedNoExeTitle:      "No Executables Found",
	ExtFolderManagedNoExeHint:       "No supported executables were found in this folder. Try another folder or adjust scan depth/extensions in Settings.",
	ExtFolderManagedFlattenHintFmt:  "Single nested folder \"%s\" detected and will be flattened on import",
	ExtFolderManagedArchiveCb:       "Also pack as a ZIP archive (enables restore & rehost)",
	ExtFolderManagedTargetDirFmt:    "Target install folder: %s",
	ExtFolderManagedTargetArchFmt:   "Target archive file: %s",
	ExtFolderManagedCopyNote:        "Files are copied without modifying the source folder. Conflicts or updates will prompt for confirmation.",
	ExtFolderManagedAddBtn:          "Add to Managed",
	ExtFolderManagedProcessing:      "Copying folder into managed library...",
	ExtFolderManagedPacking:         "Copying folder and packing ZIP archive...",
	LauncherAddExternalFolder:       "External Folder",

	BatchManage:                    "Batch Manage",
	BatchSelectedCountFmt:          "%d selected",
	BatchSelectAll:                 "Select All",
	BatchSelectVisible:             "Select Visible",
	BatchInvertSelection:           "Invert",
	BatchClearSelection:            "Clear",
	BatchSelectGroup:               "Select Group",
	BatchDeselectGroup:             "Deselect Group",
	BatchLauncherActions:           "Launcher",
	BatchMoveToGroup:               "Move to Group",
	BatchNewGroupAndMove:           "New Group & Move...",
	BatchShowInLauncher:            "Show in Launcher",
	BatchHideInLauncher:            "Hide from Launcher",
	BatchAddToStartMenu:            "Add to Start Menu",
	BatchDeleteBtn:                 "Delete / Remove",
	BatchDeleteTitleFmt:            "Delete / Remove %d Selected Items",
	BatchDeleteSummaryFmt:          "Selected %d item(s) (%d managed, %d external shortcuts).",
	BatchDeleteNormalDirCb:         "Also delete install folders for managed apps (%d valid)",
	BatchDeleteNormalArchCb:        "Also delete archives for managed apps (%d valid)",
	BatchDeletePortableDataCb:      "Also delete portable data isolation folders (%d valid)",
	BatchDeleteExternalSafeNoteFmt: "%d external shortcut(s) will only be removed from CarryDock; original files on disk remain untouched.",
	BatchDeleteDoneFmt:             "Deleted / removed %d item(s)",
	BatchDeletePartialFmt:          "Succeeded %d, failed %d",
	BatchStartMenuDoneFmt:          "Added %d item(s) to Start Menu",
	BatchStartMenuNoneValid:        "None of the selected items have a valid executable.",
	BatchMovedToGroupFmt:           "Moved %d item(s) to \"%s\"",
	BatchShownInLauncherFmt:        "Shown %d item(s) in Launcher",
	BatchHiddenInLauncherFmt:       "Hidden %d item(s) from Launcher",
	BatchTileSize:                  "Size",
	BatchTileColor:                 "Color",
	BatchMergeFolder:               "Merge into Folder",
	BatchMergeFolderDoneFmt:        "Merged %d tiles into a folder",
	BatchMergeFolderNeedTwo:        "Select at least 2 non-folder tiles to merge",
	BatchNewGroupTitle:             "New Group & Move Selected",
	BatchColorPresets:              [10]string{"Sky Blue", "Cyan", "Mint", "Green", "Amber", "Peach", "Coral", "Rose", "Lavender", "Slate"},

	HomeExecutableMissing:                "Executable missing",
	MaintenanceModalTitle:                "Software Maintenance Available",
	MaintenanceSummaryInvalidAndAddedFmt: "Found %d invalid item(s) and %d new app(s) in external folders. Select the actions to apply.",
	MaintenanceSummaryInvalidOnlyFmt:     "Found %d invalid app(s) or broken external link(s). Select items to clean up or repair.",
	MaintenanceSummaryAddedOnlyFmt:       "Found %d new app(s) in linked external folders. Select items to import or ignore unwanted ones.",
	MaintenanceBadgeInvalidFmt:           "%d Invalid",
	MaintenanceBadgeAddedFmt:             "%d New",
	MaintenanceSectionInvalidFmt:         "Invalid Software & Shortcuts (%d)",
	MaintenanceSectionAddedFmt:           "New Software in External Folders (%d)",
	MaintenanceRootMissingBanner:         "Some external root folders are currently unreachable (e.g., disconnected drive or moved folder). Their items are unchecked by default — confirm before removing.",
	MaintenanceIssueExtRootMissing:       "External root unreachable",
	MaintenanceIssueExtDirMissing:        "External folder missing",
	MaintenanceIssueExtExeMissing:        "External executable missing",
	MaintenanceIssueManagedDirMissing:    "Install folder deleted",
	MaintenanceIssueManagedExeMissing:    "Executable file missing",
	MaintenanceActionRepairExe:           "Repair executable",
	MaintenanceActionRemoveLink:          "Remove broken link",
	MaintenanceActionRemoveRecord:        "Remove record",
	MaintenanceActionRehost:              "Rehost & restore",
	MaintenanceActionIgnore:              "Ignore",
	MaintenanceActionIgnoreTip:           "Ignore this item in future refresh checks",
	MaintenanceIgnoreUncheckedCb:         "Also ignore unchecked new items in future refresh checks",
	MaintenanceFolderStatsFmt:            "%d invalid · %d new",
	MaintenanceFolderRescanBtn:           "Rescan...",
	MaintenanceFolderClearIgnoredFmt:     "Restore %d ignored",
	MaintenanceSafeRemoveNote:            "Maintenance only removes CarryDock entries and cleans up user PATH; disk files and archives are never deleted.",
	MaintenancePathCleanupTag:            "Cleans user PATH",
	MaintenanceLaterBtn:                  "Later",
	MaintenanceApplyBtnFmt:               "Apply Maintenance (%d)",
	MaintenanceApplying:                  "Applying maintenance...",
	MaintenanceDoneRemovedFmt:            "removed %d invalid",
	MaintenanceDoneRepairedFmt:           "repaired %d executable(s)",
	MaintenanceDoneAddedFmt:              "imported %d new app(s)",
	MaintenanceDoneIgnoredFmt:            "ignored %d item(s)",
	MaintenanceDonePartialFmt:            "Maintenance completed (%s), %d failed",
	MaintenanceDonePrefix:                "Maintenance completed: ",
	MaintenanceAllHealthyToast:           "Refreshed — all software and external folders look healthy",
	MaintenanceIgnoreOnlyBtn:             "Ignore All New",
	MaintenanceFolderNoAdded:             "No new software under this scan mode",
	MaintenanceFolderRescanning:          "Rescanning...",
}

// For 返回指定语言对应的文案集合。
func For(lang Lang) Strings {
	if lang == LangEnUS {
		return enStrings
	}
	return zhStrings
}

// Fmt 是一个便捷格式化函数。
func Fmt(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}
