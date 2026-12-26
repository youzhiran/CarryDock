package app

import (
	"carrydock/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func bumpSig(sig *ui.Signal[uint64]) {
	if sig == nil {
		return
	}
	sig.Set(sig.Peek() + 1)
}

func newLauncherViewState() launcherViewState {
	selectedSig := ui.NewSignal("")
	tiltTileSig := ui.NewSignal("")
	return launcherViewState{
		searchQuery:      ui.NewSignal(""),
		focusSearchSeq:   ui.NewSignal(uint64(0)),
		selectedSig:      selectedSig,
		selectedSel:      ui.NewSelector(selectedSig),
		scrollState:      ui.NewScrollState(),
		dragRev:          ui.NewSignal(uint64(0)),
		dragActiveSig:    ui.NewSignal(false),
		pointerRev:       ui.NewSignal(uint64(0)),
		tiltTileSig:      tiltTileSig,
		tiltTileSel:      ui.NewSelector(tiltTileSig),
		tiltTargetX:      ui.NewSignal(float32(0)),
		tiltTargetY:      ui.NewSignal(float32(0)),
		tiltTargetS:      ui.NewSignal(float32(1)),
		mountedTiles:     make(map[string]*mountedTileRef),
		editingGroupText: ui.NewSignal(""),
		folderTitleDraft: ui.NewSignal(""),
	}
}

func (st *launcherViewState) setSelectedID(id string) {
	if st == nil {
		return
	}
	st.selectedID = id
	if st.selectedSig != nil {
		st.selectedSig.Set(id)
	}
}

func (st *launcherViewState) resetDrag() {
	if st == nil {
		return
	}
	wasActive := st.drag.active
	if st.drag.mergeTimerCancel != nil {
		st.drag.mergeTimerCancel()
	}
	st.drag = tileDragState{}
	if st.dragActiveSig != nil {
		st.dragActiveSig.Set(false)
	}
	if wasActive {
		bumpSig(st.dragRev)
	}
}

func (a *App) initSignals() {
	a.lang = ui.NewSignal(i18n.LangZhCN)
	a.themeMode = ui.NewSignal("")
	a.themeColor = ui.NewSignal("")
	a.customColorOpen = ui.NewSignal(false)
	a.customColorDraft = ui.NewSignal(s.Hex("#0078d4"))
	a.fontFamily = ui.NewSignal("")
	a.devEnabled = ui.NewSignal(false)
	a.page = ui.NewSignal(pageHome)
	a.sidebarOpen = ui.NewSignal(true)

	a.toastSeq = ui.NewSignal(uint64(0))
	a.homeRev = ui.NewSignal(uint64(0))
	a.archiveRev = ui.NewSignal(uint64(0))
	a.catalogRev = ui.NewSignal(uint64(0))
	a.settingsRev = ui.NewSignal(uint64(0))
	a.launcherRev = ui.NewSignal(uint64(0))
	a.metaRev = ui.NewSignal(uint64(0))
	a.updateRev = ui.NewSignal(uint64(0))
	a.modalRev = ui.NewSignal(uint64(0))

	a.searchQuery = ui.NewSignal("")
	a.homeFocusSearchSeq = ui.NewSignal(uint64(0))
	a.homeBatchSelRev = ui.NewSignal(uint64(0))
	a.homeScrollState = ui.NewScrollState()

	a.archiveSearch = ui.NewSignal("")
	a.archiveFocusFindSeq = ui.NewSignal(uint64(0))
	a.archiveScrollState = ui.NewScrollState()
	a.backupSearch = ui.NewSignal("")
	a.backupFocusFindSeq = ui.NewSignal(uint64(0))
	a.backupScrollState = ui.NewScrollState()

	a.setUseRelativePaths = ui.NewSignal(false)
	a.setInstallPath = ui.NewSignal("")
	a.setArchivePath = ui.NewSignal("")
	a.setRemoveNested = ui.NewSignal(false)
	a.setCatalogEnabled = ui.NewSignal(false)
	a.setRetainCatalogArchives = ui.NewSignal(true)
	a.setCatalogGitHubMirror = ui.NewSignal("")
	a.setCatalogGitHubToken = ui.NewSignal("")
	a.setCatalogGitHubTokenMasked = ui.NewSignal(true)
	a.setFileLogging = ui.NewSignal(false)
	a.setCheckUpdateOnStartup = ui.NewSignal(false)
	a.setCheckPrerelease = ui.NewSignal(false)
	a.settingsSection = ui.NewSignal(settingsSecGeneral)
	a.setScrollState = ui.NewScrollState()

	a.setLauncherEnabled = ui.NewSignal(false)
	a.setLauncherHideOnLaunch = ui.NewSignal(false)
	a.setLauncherHideOnBlur = ui.NewSignal(false)
	a.setCloseToTray = ui.NewSignal(false)
	a.setAutoStart = ui.NewSignal(false)
	a.setAutoStartSilent = ui.NewSignal(true)

	a.unsavedModalOpen = ui.NewSignal(false)
	a.devIconModalOpen = ui.NewSignal(false)
	a.busyOpen = ui.NewSignal(false)
	a.infoModalOpen = ui.NewSignal(false)
	a.selectExeOpen = ui.NewSignal(false)
	a.dupModalOpen = ui.NewSignal(false)
	a.dupRename = ui.NewSignal("")
	a.deleteModalOpen = ui.NewSignal(false)
	a.deleteInstallDir = ui.NewSignal(false)
	a.deleteArchive = ui.NewSignal(false)
	a.deletePortableData = ui.NewSignal(false)
	a.renameModalOpen = ui.NewSignal(false)
	a.renameInput = ui.NewSignal("")

	a.swSettingsModalOpen = ui.NewSignal(false)
	a.swSetUnsavedOpen = ui.NewSignal(false)
	a.swSetRenameInput = ui.NewSignal("")
	a.swSetArgs = ui.NewSignal("")
	a.swSetEnvText = ui.NewSignal("")
	a.swSetPortableData = ui.NewSignal(false)
	a.swSetPortableDataDir = ui.NewSignal("")
	a.swSetRunAsAdmin = ui.NewSignal(false)
	a.swSetWorkDir = ui.NewSignal("")
	a.swSetIconPath = ui.NewSignal("")
	a.swSetTags = ui.NewSignal("")
	a.swSetNotes = ui.NewSignal("")
	a.portableRunningModalOpen = ui.NewSignal(false)
	a.isolatedLaunches = make(map[string]isolatedLaunchRecord)
	a.swSetPresetName = ui.NewSignal("")
	a.swSetPresetArgs = ui.NewSignal("")

	a.helpModalOpen = ui.NewSignal(false)
	a.helpArgs = ui.NewSignal("")
	a.helpScrollState = ui.NewScrollState()

	a.scanConfirmOpen = ui.NewSignal(false)
	a.scanCreateBackup = ui.NewSignal(false)
	a.scanProgressOpen = ui.NewSignal(false)
	a.assocModalOpen = ui.NewSignal(false)
	a.assocCreateBackup = ui.NewSignal(false)

	a.linkModalOpen = ui.NewSignal(false)
	a.linkSelectedName = ui.NewSignal("")
	a.backupModalOpen = ui.NewSignal(false)
	a.backupSelectedName = ui.NewSignal("")

	a.extModalOpen = ui.NewSignal(false)
	a.extCustom = ui.NewSignal("")

	a.updateModalOpen = ui.NewSignal(false)
	a.reinstallConfirmOpen = ui.NewSignal(false)
	a.changelogModalOpen = ui.NewSignal(false)

	a.launcherPage = newLauncherViewState()
	a.launcherOverlay = newLauncherViewState()
	a.launcherVisibleSig = ui.NewSignal(false)
	a.launcherBatchSelRev = ui.NewSignal(uint64(0))

	a.extFolderModalOpen = ui.NewSignal(false)
	a.extFolderSearch = ui.NewSignal("")
	a.extFolderGroupName = ui.NewSignal("")
	a.extFolderScroll = ui.NewScrollState()
	a.extManagedName = ui.NewSignal("")
	a.extManagedCreateArchive = ui.NewSignal(true)

	a.launcherGroupModalOpen = ui.NewSignal(false)
	a.launcherGroupNameInput = ui.NewSignal("")
	a.launcherTileModalOpen = ui.NewSignal(false)
	a.launcherTileDraftLabel = ui.NewSignal("")
	a.launcherTileColorPopoverOpen = ui.NewSignal(false)
	a.launcherTileColorDraft = ui.NewSignal(s.Hex("#0078d4"))
	a.launcherHiddenModalOpen = ui.NewSignal(false)

	a.batchDeleteModalOpen = ui.NewSignal(false)
	a.batchDeleteInstallDir = ui.NewSignal(false)
	a.batchDeleteArchive = ui.NewSignal(false)
	a.batchDeletePortableData = ui.NewSignal(false)
	a.batchNewGroupModalOpen = ui.NewSignal(false)
	a.batchNewGroupName = ui.NewSignal("")

	a.maintModalOpen = ui.NewSignal(false)
	a.maintIgnoreUnchecked = ui.NewSignal(false)
	a.maintScroll = ui.NewScrollState()

	a.catalogSyncStatus = ui.NewSignal("")
	a.catalogSearch = ui.NewSignal("")
	a.catalogAppliedQuery = ui.NewSignal("")
	a.catalogFocusSearchSeq = ui.NewSignal(uint64(0))
	a.catalogScrollState = ui.NewScrollState()
	a.catalogFilter = catalogFilterAll
	a.catalogSort = catalogSortDefault
	a.catalogDetailModalOpen = ui.NewSignal(false)
	a.catalogDetailArch = ui.NewSignal("")
	a.catalogDetailCustomName = ui.NewSignal("")
	a.catalogDetailRetainArchive = ui.NewSignal(true)
	a.catalogDetailBackupBeforeUpgrade = ui.NewSignal(false)
	a.catalogDetailIncludePre = ui.NewSignal(false)
	a.catalogDetailSize = ui.NewSignal[int64](0)
	a.catalogDetailSizeProbing = ui.NewSignal(false)
	a.catalogBundleModalOpen = ui.NewSignal(false)
	a.catalogInstallStatus = ui.NewSignal("")
	a.catalogInstallProgress = ui.NewSignal(0.0)
	a.catalogQueueRev = ui.NewSignal(uint64(0))
	a.catalogSourcesModalOpen = ui.NewSignal(false)
	a.catalogNewSourceKind = ui.NewSignal("native")
	a.catalogNewSourceName = ui.NewSignal("")
	a.catalogNewSourceLoc = ui.NewSignal("")
	a.catalogNewSourceBranch = ui.NewSignal("")
	a.catalogDropSourceModalOpen = ui.NewSignal(false)
}

func (a *App) bumpHome() {
	a.reconcileCacheValid = false
	bumpSig(a.homeRev)
}
func (a *App) bumpArchive()      { bumpSig(a.archiveRev) }
func (a *App) bumpCatalog()      { bumpSig(a.catalogRev) }
func (a *App) bumpCatalogQueue() { bumpSig(a.catalogQueueRev) }
func (a *App) bumpSettings()     { bumpSig(a.settingsRev) }
func (a *App) bumpLauncher() {
	a.reconcileCacheValid = false
	bumpSig(a.launcherRev)
}
func (a *App) bumpMeta()   { bumpSig(a.metaRev) }
func (a *App) bumpUpdate() { bumpSig(a.updateRev) }
func (a *App) bumpModal()  { bumpSig(a.modalRev) }

func (a *App) bumpAll() {
	a.bumpHome()
	a.bumpArchive()
	a.bumpCatalog()
	a.bumpSettings()
	a.bumpLauncher()
	a.bumpMeta()
	a.bumpUpdate()
	a.bumpModal()
}
