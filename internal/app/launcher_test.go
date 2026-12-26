package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"carrydock/internal/launcher"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func approxSize(b ui.Rect, w, h float32) bool {
	const eps = 0.01
	return math.Abs(float64(b.W-w)) <= eps && math.Abs(float64(b.H-h)) <= eps
}

func setupLauncherTestManaged(t *testing.T, a *App) {
	t.Helper()
	installDir := a.settingsSvc.GetInstallPath()
	if installDir == "" {
		installDir = filepath.Join(t.TempDir(), "Portable")
		t.Cleanup(a.WaitBackground)
		_ = a.settingsSvc.SaveInstallPath(installDir)
	}
	apps := []struct {
		id   string
		name string
		exe  string
	}{
		{"sw-vscode", "VSCode", "Code.exe"},
		{"sw-7zip", "7-Zip", "7zFM.exe"},
		{"sw-git", "PortableGit", "git-bash.exe"},
	}
	var managed []model.Software
	for i, item := range apps {
		dir := filepath.Join(installDir, item.name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		exePath := filepath.Join(dir, item.exe)
		if err := os.WriteFile(exePath, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
		managed = append(managed, model.Software{
			ID:             item.id,
			Name:           item.name,
			InstallPath:    dir,
			ExecutablePath: exePath,
			InstallExists:  true,
			Status:         model.StatusManaged,
			SortOrder:      i,
		})
	}
	a.managed = managed
	a.homeNotConfigured = false
	a.homeLoading = false
}

func TestLauncherPageNavigationAndShortcuts(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)

	tt := ui.NewTester(a.View, 1020, 680)
	clickLabel(t, tt, "启动器")
	if a.page.Peek() != pageLauncher {
		t.Fatalf("expected pageLauncher after clicking nav item, got %v", a.page.Peek())
	}
	if !tt.HasText("VSCode") || !tt.HasText("7-Zip") {
		t.Fatalf("expected managed apps rendered as tiles on pageLauncher, texts: %q", tt.Texts())
	}

	// 验证 Ctrl+1..4 仍保留原页面映射，Ctrl+5 与 Ctrl+L 切换到启动器
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	if a.page.Peek() != pageSettings {
		t.Fatalf("expected Ctrl+4 to navigate to pageSettings, got %v", a.page.Peek())
	}
	tt.Key(ui.Cmd, ui.KeyL)
	tt.Frame()
	if a.page.Peek() != pageLauncher {
		t.Fatalf("expected Ctrl+L to navigate to pageLauncher, got %v", a.page.Peek())
	}
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if a.page.Peek() != pageHome {
		t.Fatalf("expected Ctrl+1 to navigate to pageHome, got %v", a.page.Peek())
	}
	tt.Key(ui.Cmd, ui.Key5)
	tt.Frame()
	if a.page.Peek() != pageLauncher {
		t.Fatalf("expected Ctrl+5 to navigate to pageLauncher, got %v", a.page.Peek())
	}
}

func TestLauncherPageGroupTileCustomizeHideAndPersistence(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)
	a.page.Set(pageLauncher)

	tt := ui.NewTester(a.View, 1020, 680)

	// 1. 新建分组
	clickLabel(t, tt, "新建分组")
	if !a.launcherGroupModalOpen.Peek() {
		t.Fatalf("expected group modal to open")
	}
	a.launcherGroupNameInput.Set("开发工具")
	tt.Frame()
	clickLabel(t, tt, "保存")
	if len(a.launcherLayout.Groups) != 2 || a.launcherLayout.Groups[1].Title != "开发工具" {
		t.Fatalf("expected new group '开发工具', got %+v", a.launcherLayout.Groups)
	}

	// 2. 点击标题内联重命名分组
	clickLabel(t, tt, "开发工具")
	a.launcherPage.editingGroupText.Set("常用工具")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.launcherLayout.Groups[1].Title != "常用工具" {
		t.Fatalf("expected renamed group '常用工具', got %q", a.launcherLayout.Groups[1].Title)
	}

	// 3. 将磁贴移入新分组，然后删除该分组，确认磁贴安全保留
	newGrpID := a.launcherLayout.Groups[1].ID
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		return launcher.MoveTileToGroup(cur, "sw-git", newGrpID, 6)
	})
	tt.Frame()
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		return launcher.DeleteGroup(cur, newGrpID, 6)
	})
	tt.Frame()
	if len(a.launcherLayout.Groups) != 1 || launcher.CountVisibleTiles(a.launcherLayout) != 3 {
		t.Fatalf("expected 1 group and 3 preserved tiles after group delete, got %+v", a.launcherLayout)
	}

	// 4. 隐藏与恢复磁贴
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		return launcher.HideTile(cur, "sw-7zip", 6)
	})
	tt.Frame()
	if !launcher.IsHidden(a.launcherLayout, "sw-7zip") || tt.HasText("7-Zip") {
		t.Fatalf("expected 7-Zip hidden from launcher board")
	}
	clickLabel(t, tt, "已隐藏 (1)")
	if !a.launcherHiddenModalOpen.Peek() {
		t.Fatalf("expected hidden tiles modal to open")
	}
	clickLabel(t, tt, "恢复显示")
	clickLabel(t, tt, "关闭")
	if launcher.IsHidden(a.launcherLayout, "sw-7zip") || !tt.HasText("7-Zip") {
		t.Fatalf("expected 7-Zip restored to launcher board")
	}

	// 5. 自定义磁贴尺寸、颜色和显示名称，并等待持久化到 launcher.json
	tile := launcher.FindTile(a.launcherLayout, "sw-vscode")
	if tile == nil {
		t.Fatalf("expected sw-vscode tile")
	}
	a.openCustomizeTileModal(*tile, false)
	tt.Frame()
	a.launcherTileDraftLabel.Set("Code Editor")
	a.launcherTileDraftSize = launcher.TileSizeLarge
	a.launcherTileDraftColor = "#107c10"
	a.bumpModal()
	tt.Frame()
	clickLabel(t, tt, "保存")

	if !tt.HasText("Code Editor") {
		t.Fatalf("expected customized label 'Code Editor' on tile board")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		saved, err := a.launcherSvc.Load()
		if err == nil {
			if st := launcher.FindTile(saved, "sw-vscode"); st != nil &&
				st.Name == "Code Editor" && st.Size == launcher.TileSizeLarge && st.BgColor == "#107c10" {
				return
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for launcher.json persistence")
}

func TestLauncherOverlaySearchEnterPinAndEscape(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)

	var launched []string
	a.launchFunc = func(exePath, _ string, _ winutil.LaunchOptions) error {
		launched = append(launched, filepath.Base(exePath))
		return nil
	}

	a.ShowFloatingLauncher()
	tt := ui.NewTester(a.LauncherOverlayView, 680, 540)

	// 搜索并回车直接启动，且默认启动后自动隐藏
	a.launcherOverlay.searchQuery.Set("7-Zip")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if len(launched) != 1 || launched[0] != "7zFM.exe" {
		t.Fatalf("expected Enter to launch 7zFM.exe, got %v", launched)
	}
	if a.launcherVisible {
		t.Fatalf("expected floating launcher to auto-hide after launch when not pinned")
	}

	// 固定面板后，启动软件不应自动隐藏
	a.ShowFloatingLauncher()
	a.launcherOverlayPinned = true
	a.bumpLauncher()
	tt.Frame()
	a.launcherOverlay.searchQuery.Set("VSCode")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if len(launched) != 2 || launched[1] != "Code.exe" {
		t.Fatalf("expected Code.exe launched, got %v", launched)
	}
	if !a.launcherVisible {
		t.Fatalf("expected pinned floating launcher to stay visible after launch")
	}

	// Escape：有搜索词时先清空搜索，空搜索再按 Escape 隐藏面板
	a.launcherOverlay.searchQuery.Set("git")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.launcherOverlay.searchQuery.Peek() != "" || !a.launcherVisible {
		t.Fatalf("expected first Escape to clear search query and keep panel visible, query=%q visible=%v",
			a.launcherOverlay.searchQuery.Peek(), a.launcherVisible)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.launcherVisible {
		t.Fatalf("expected second Escape to hide floating launcher")
	}
}

func TestLauncherSettingsCard(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "磁贴启动器")

	if !tt.HasText("磁贴启动器") || !tt.HasText("Alt+Space") {
		t.Fatalf("expected launcher settings card and default hotkey, texts: %q", tt.Texts())
	}

	clickLabel(t, tt, "Ctrl+Shift+Space")
	if a.setLauncherHotkey != "Ctrl+Shift+Space" || a.settingsSvc.GetLauncherHotkey() != "Ctrl+Shift+Space" {
		t.Fatalf("expected hotkey updated to Ctrl+Shift+Space, got %q / %q",
			a.setLauncherHotkey, a.settingsSvc.GetLauncherHotkey())
	}

	clickCustomHotkey := func() {
		t.Helper()
		var target *ui.AccessInfo
		for _, info := range tt.AccessAll() {
			if info.Name == "自定义" {
				cp := info
				target = &cp
			}
		}
		if target == nil {
			t.Fatalf("expected custom hotkey chip")
		}
		tt.ClickAt(ui.Point{X: target.Bounds.X + target.Bounds.W/2, Y: target.Bounds.Y + target.Bounds.H/2})
		tt.Frame()
	}

	// 点击「自定义」进入快捷键录制状态
	clickCustomHotkey()
	if !a.recordingHotkey || !tt.HasText("请按下快捷键...") {
		t.Fatalf("expected custom hotkey chip to enter listening state, recording=%v texts=%q", a.recordingHotkey, tt.Texts())
	}

	// 仅按下无修饰键的主键应保持录制并提示至少按住一个修饰键
	tt.Key(0, ui.KeyK)
	tt.Frame()
	if !a.recordingHotkey || a.recordingHotkeyHint == "" {
		t.Fatalf("expected non-modifier key to keep recording with hint, recording=%v hint=%q", a.recordingHotkey, a.recordingHotkeyHint)
	}

	// Esc 取消录制
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.recordingHotkey || a.setLauncherHotkey != "Ctrl+Shift+Space" {
		t.Fatalf("expected Escape to cancel recording and keep previous hotkey, recording=%v hotkey=%q", a.recordingHotkey, a.setLauncherHotkey)
	}

	// 再次点击「自定义」并按下 Ctrl+Alt+K 立即保存
	clickCustomHotkey()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	tt.Frame()
	if a.recordingHotkey || a.setLauncherHotkey != "Ctrl+Alt+K" || a.settingsSvc.GetLauncherHotkey() != "Ctrl+Alt+K" {
		t.Fatalf("expected Ctrl+Alt+K saved, recording=%v hotkey=%q saved=%q",
			a.recordingHotkey, a.setLauncherHotkey, a.settingsSvc.GetLauncherHotkey())
	}
	if !tt.HasText("自定义 · Ctrl+Alt+K") {
		t.Fatalf("expected custom chip to display active custom hotkey, texts=%q", tt.Texts())
	}

	// 切换至「常规」分组验证「关闭主窗口时」行为：直接退出程序 <-> 最小化到系统托盘
	clickLabel(t, tt, "常规")
	if !tt.HasText("关闭主窗口时") {
		t.Fatalf("expected close-behavior setting heading, texts=%q", tt.Texts())
	}
	quitBtn, ok := tt.AccessNamed("直接退出程序")
	if !ok {
		t.Fatalf("expected chip '直接退出程序' for close-behavior setting")
	}
	tt.ClickAt(ui.Point{X: quitBtn.Bounds.X + quitBtn.Bounds.W/2, Y: quitBtn.Bounds.Y + quitBtn.Bounds.H/2})
	tt.Frame()
	if a.setCloseToTray.Peek() || a.settingsSvc.GetCloseToTray() {
		t.Fatalf("expected close-to-tray switched to direct quit (false)")
	}

	minBtn, ok := tt.AccessNamed("最小化到系统托盘")
	if !ok {
		t.Fatalf("expected chip '最小化到系统托盘' for close-behavior setting")
	}
	tt.ClickAt(ui.Point{X: minBtn.Bounds.X + minBtn.Bounds.W/2, Y: minBtn.Bounds.Y + minBtn.Bounds.H/2})
	tt.Frame()
	if !a.setCloseToTray.Peek() || !a.settingsSvc.GetCloseToTray() {
		t.Fatalf("expected close-to-tray switched back to minimize to tray (true)")
	}
}

func TestMainWindowCloseBehaviorAndQuitting(t *testing.T) {
	// 1. 选择「直接退出程序」(close_to_tray=false) 时，关闭主窗口应标记 quitting、调用退出且不再阻止悬浮启动器关闭
	a := newTestApp(t)
	a.setCloseToTray.Set(false)
	a.launcherVisible = true

	var prevented, hidden, quitCalls int
	a.handleMainWindowClose(
		func() { prevented++ },
		func() { hidden++ },
		func() { quitCalls++ },
	)
	if prevented != 0 || hidden != 0 {
		t.Fatalf("expected direct quit not to prevent close or hide main window, prevented=%d hidden=%d", prevented, hidden)
	}
	if !a.quitting || quitCalls != 1 {
		t.Fatalf("expected quitting=true and quit called once, quitting=%v quitCalls=%d", a.quitting, quitCalls)
	}

	var launcherPrevented int
	a.handleLauncherWindowClose(func() { launcherPrevented++ })
	if launcherPrevented != 0 {
		t.Fatalf("expected launcher window close allowed while quitting, prevented=%d", launcherPrevented)
	}

	// 2. 非退出状态下关闭悬浮启动器窗口，应拦截关闭并改为隐藏
	a2 := newTestApp(t)
	a2.launcherVisible = true
	launcherPrevented = 0
	a2.handleLauncherWindowClose(func() { launcherPrevented++ })
	if launcherPrevented != 1 || a2.launcherVisible {
		t.Fatalf("expected launcher window close prevented and hidden when not quitting, prevented=%d visible=%v",
			launcherPrevented, a2.launcherVisible)
	}

	// 3. 选择「最小化到系统托盘」且托盘已就绪时，关闭主窗口应拦截并隐藏而不是退出
	a3 := newTestApp(t)
	a3.setCloseToTray.Set(true)
	a3.tray = &mygo.Tray{}
	prevented, hidden, quitCalls = 0, 0, 0
	a3.handleMainWindowClose(
		func() { prevented++ },
		func() { hidden++ },
		func() { quitCalls++ },
	)
	if prevented != 1 || hidden != 1 || quitCalls != 0 || a3.quitting {
		t.Fatalf("expected minimize-to-tray to prevent close and hide without quitting, prevented=%d hidden=%d quitCalls=%d quitting=%v",
			prevented, hidden, quitCalls, a3.quitting)
	}

	// 4. 退出阶段（如 OnBeforeQuit / QuitApp 触发）即使勾选了最小化到托盘，也应直接放行关闭且不重复调用 quit
	a3.quitting = true
	a3.tray = nil
	prevented, hidden, quitCalls = 0, 0, 0
	a3.handleMainWindowClose(
		func() { prevented++ },
		func() { hidden++ },
		func() { quitCalls++ },
	)
	if prevented != 0 || hidden != 0 || quitCalls != 0 {
		t.Fatalf("expected already-quitting close to pass through without re-calling quit, prevented=%d hidden=%d quitCalls=%d",
			prevented, hidden, quitCalls)
	}
}

func TestLauncherWin10TileSizesInlineEditDragReflowAndFolderMerge(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)
	a.page.Set(pageLauncher)

	var launched []string
	a.launchFunc = func(exePath, _ string, _ winutil.LaunchOptions) error {
		launched = append(launched, filepath.Base(exePath))
		return nil
	}

	// 1. 验证 4 种 Win10 标准尺寸在 UI 中的像素尺寸 (48x48, 100x100, 204x100, 204x204)
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		cur = launcher.SetTileSize(cur, "sw-vscode", launcher.TileSizeSmall, 6)
		cur = launcher.SetTileSize(cur, "sw-7zip", launcher.TileSizeWide, 6)
		cur = launcher.SetTileSize(cur, "sw-git", launcher.TileSizeLarge, 6)
		return cur
	})
	tt := ui.NewTester(a.View, 1020, 760)

	// 小磁贴 1x1 仅显示图标不显示文字，可通过无障碍名称定位（Texts 中仅出现 1 次即 Label/Tooltip，无正文 Text）
	smallAcc, ok := tt.AccessNamed("VSCode")
	if !ok {
		t.Fatalf("expected small tile accessible item 'VSCode'")
	}
	if !approxSize(smallAcc.Bounds, 48, 48) {
		t.Fatalf("expected small tile 48x48, got %.0fx%.0f", smallAcc.Bounds.W, smallAcc.Bounds.H)
	}
	vsCount := 0
	for _, s := range tt.Texts() {
		if s == "VSCode" {
			vsCount++
		}
	}
	if vsCount != 1 {
		t.Fatalf("small (1x1) tile should not render a visible text node (expected count=1 from Label, got %d): %q", vsCount, tt.Texts())
	}

	wideAcc, ok := tt.AccessNamed("7-Zip")
	if !ok || !approxSize(wideAcc.Bounds, 204, 100) {
		t.Fatalf("expected wide tile 204x100, got ok=%v bounds=%+v", ok, wideAcc.Bounds)
	}
	largeAcc, ok := tt.AccessNamed("PortableGit")
	if !ok || !approxSize(largeAcc.Bounds, 204, 204) {
		t.Fatalf("expected large tile 204x204, got ok=%v bounds=%+v", ok, largeAcc.Bounds)
	}

	// 恢复三个标准 medium (2x2 = 100x100) 用于拖拽与合并测试
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		cur = launcher.SetTileSize(cur, "sw-vscode", launcher.TileSizeMedium, 6)
		cur = launcher.SetTileSize(cur, "sw-7zip", launcher.TileSizeMedium, 6)
		cur = launcher.SetTileSize(cur, "sw-git", launcher.TileSizeMedium, 6)
		return cur
	})
	tt.Frame()

	medAcc, ok := tt.AccessNamed("VSCode")
	if !ok || !approxSize(medAcc.Bounds, 100, 100) {
		t.Fatalf("expected medium tile 100x100, got ok=%v bounds=%+v", ok, medAcc.Bounds)
	}

	// 2. 内联编辑默认分组标题（默认显示为「默认分组」-> 点击 -> 修改 -> 回车保存）
	clickLabel(t, tt, "默认分组")
	if a.launcherPage.editingGroupID != launcher.DefaultGroupID {
		t.Fatalf("expected inline group edit mode, got %q", a.launcherPage.editingGroupID)
	}
	a.launcherPage.editingGroupText.Set("工作台")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.launcherLayout.Groups[0].Title != "工作台" {
		t.Fatalf("expected inline-renamed group '工作台', got %q", a.launcherLayout.Groups[0].Title)
	}

	// 3. Fluent 悬停 Reveal Highlight（验证悬停前后磁贴内部文字坐标零抖动）+ 按压 3D Tilt
	accVS, _ := tt.AccessNamed("VSCode")
	acc7z, _ := tt.AccessNamed("7-Zip")
	accGit, _ := tt.AccessNamed("PortableGit")
	vsTextBefore, ok := tt.Find("VSCode")
	if !ok {
		t.Fatalf("expected VSCode text rect before hover")
	}
	tt.MoveTo(ui.Point{X: accVS.Bounds.X + 12, Y: accVS.Bounds.Y + 12})
	tt.Frame()
	vsTextAfter, ok := tt.Find("VSCode")
	if !ok {
		t.Fatalf("expected VSCode text rect while hovering")
	}
	if vsTextAfter.X != vsTextBefore.X || vsTextAfter.Y != vsTextBefore.Y {
		t.Fatalf("tile text shifted on hover! before=%+v after=%+v", vsTextBefore, vsTextAfter)
	}
	tt.Press(ui.Point{X: accVS.Bounds.X + 12, Y: accVS.Bounds.Y + 12}, 0)
	tt.Advance(110 * time.Millisecond)
	tt.Frame()
	tt.Release(ui.Point{X: accVS.Bounds.X + 12, Y: accVS.Bounds.Y + 12})
	tt.Frame()
	if len(launched) != 1 || launched[0] != "Code.exe" {
		t.Fatalf("expected clicking VSCode tile after short press to launch Code.exe, got %v", launched)
	}

	// 4. 自由拖拽到另一格触发避让重排（将 Git 从第3格拖到第1格 VSCode 左侧/原位）
	accGit, _ = tt.AccessNamed("PortableGit")
	accVS, _ = tt.AccessNamed("VSCode")
	startX := accGit.Bounds.X + accGit.Bounds.W/2
	startY := accGit.Bounds.Y + accGit.Bounds.H/2
	endX := accVS.Bounds.X + 8 // 靠近边缘不触发 500ms 合并
	endY := accVS.Bounds.Y + 8
	tt.Press(ui.Point{X: startX, Y: startY}, 0)
	tt.MoveTo(ui.Point{X: (startX + endX) / 2, Y: (startY + endY) / 2})
	tt.Frame()
	tt.MoveTo(ui.Point{X: endX, Y: endY})
	tt.Frame()
	if !a.launcherPage.drag.active {
		t.Fatalf("expected drag state active during pointer move")
	}
	tt.Release(ui.Point{X: endX, Y: endY})
	tt.Frame()

	gitTile := launcher.FindTile(a.launcherLayout, "sw-git")
	vsTile := launcher.FindTile(a.launcherLayout, "sw-vscode")
	if gitTile == nil || vsTile == nil || (gitTile.X == vsTile.X && gitTile.Y == vsTile.Y) {
		t.Fatalf("expected dragged git tile placed without overlapping vscode: git=%+v vs=%+v", gitTile, vsTile)
	}
	if gitTile.X != 0 || gitTile.Y != 0 {
		t.Fatalf("expected git tile snapped to (0,0), got (%d,%d)", gitTile.X, gitTile.Y)
	}

	// 5. 拖到目标磁贴中心悬停超过 500ms 合并为磁贴文件夹，并点击展开抽屉
	acc7z, _ = tt.AccessNamed("7-Zip")
	accVS, _ = tt.AccessNamed("VSCode")
	sx := acc7z.Bounds.X + acc7z.Bounds.W/2
	sy := acc7z.Bounds.Y + acc7z.Bounds.H/2
	tx := accVS.Bounds.X + accVS.Bounds.W/2
	ty := accVS.Bounds.Y + accVS.Bounds.H/2

	tt.Press(ui.Point{X: sx, Y: sy}, 0)
	tt.MoveTo(ui.Point{X: (sx + tx) / 2, Y: (sy + ty) / 2})
	tt.Frame()
	tt.MoveTo(ui.Point{X: tx, Y: ty})
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !a.launcherPage.drag.mergeReady {
		t.Fatalf("expected mergeReady=true after hovering center for >500ms")
	}
	tt.Release(ui.Point{X: tx, Y: ty})
	tt.Frame()

	var folderID string
	for _, tl := range a.launcherLayout.Groups[0].Tiles {
		if tl.IsFolder() {
			folderID = tl.ID
			break
		}
	}
	if folderID == "" {
		t.Fatalf("expected folder tile created after 500ms merge drop, tiles=%+v", a.launcherLayout.Groups[0].Tiles)
	}

	// 点击文件夹展开抽屉并启动子磁贴
	clickLabel(t, tt, "磁贴文件夹")
	if a.launcherPage.expandedFolderID != folderID {
		t.Fatalf("expected folder drawer expanded for %q, got %q", folderID, a.launcherPage.expandedFolderID)
	}
	if !tt.HasText("7-Zip") {
		t.Fatalf("expected child tile '7-Zip' inside expanded folder drawer")
	}
	clickLabel(t, tt, "7-Zip")
	if len(launched) != 2 || launched[1] != "7zFM.exe" {
		t.Fatalf("expected launching child tile from folder drawer, got %v", launched)
	}
}

func TestLauncherPresetTilesAndOverlayCornerFill(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)
	a.managed[0].LaunchPresets = []model.LaunchPreset{
		{ID: "p-insiders", Name: "纯净启动", Args: "--disable-extensions"},
	}

	var launchedArgs []string
	a.launchFunc = func(exePath, _ string, opts winutil.LaunchOptions) error {
		launchedArgs = append(launchedArgs, filepath.Base(exePath)+"|"+opts.Args)
		return nil
	}

	// 固定快捷启动方式到磁贴
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		return launcher.PinPresetTile(cur, "sw-vscode", "p-insiders", launcher.DefaultGroupID, 6)
	})

	a.ShowFloatingLauncher()
	tt := ui.NewTester(a.LauncherOverlayView, 720, 580)

	// 验证悬浮面板四角像素完全填充（非透明 0）
	img := tt.Image()
	for _, pt := range [][2]int{{1, 1}, {718, 1}, {1, 578}, {718, 578}} {
		c := img.RGBAAt(pt[0], pt[1])
		if c.A == 0 {
			t.Fatalf("expected floating launcher corner (%d,%d) to be filled, got alpha=0", pt[0], pt[1])
		}
	}

	if !tt.HasText("纯净启动") {
		t.Fatalf("expected pinned preset tile '纯净启动' on launcher overlay, texts=%q", tt.Texts())
	}
	clickLabel(t, tt, "纯净启动")
	if len(launchedArgs) != 1 || launchedArgs[0] != "Code.exe|--disable-extensions" {
		t.Fatalf("expected preset tile launch with --disable-extensions, got %v", launchedArgs)
	}
}

func TestLauncherDisabledPresetButtonAndMasonryGroups(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)
	// 追加第 4 个应用以便右侧分组形成 2 行磁贴
	a.managed = append(a.managed, model.Software{
		ID:            "sw-extra",
		Name:          "ExtraApp",
		InstallPath:   a.managed[0].InstallPath,
		InstallExists: true,
		Status:        model.StatusManaged,
		SortOrder:     3,
	})
	a.page.Set(pageLauncher)

	tt := ui.NewTester(a.View, 1020, 760)

	// 1. 无任何快捷启动预设时，「快捷启动」按钮必须展示且为禁用置灰态
	presetBtn, ok := tt.AccessByRole(ui.RoleButton, "快捷启动")
	if !ok {
		t.Fatalf("expected '快捷启动' button always visible in launcher toolbar")
	}
	if !presetBtn.Disabled {
		t.Fatalf("expected '快捷启动' button disabled when no presets exist")
	}

	// 为软件添加快捷启动后按钮恢复可用（PopoverMenuButton 使角色切换为菜单按钮）
	a.managed[0].LaunchPresets = []model.LaunchPreset{{ID: "p-1", Name: "调试模式"}}
	a.bumpHome()
	tt.Frame()
	presetBtn, ok = tt.AccessNamed("快捷启动")
	if !ok || presetBtn.Disabled || presetBtn.HasPopup == ui.PopupNone {
		t.Fatalf("expected '快捷启动' menu button enabled once presets exist, ok=%v disabled=%v popup=%v",
			ok, presetBtn.Disabled, presetBtn.HasPopup)
	}

	// 2. 构建 3 个分组：组 0 (1行), 组 1 (2行, 4个磁贴在6列网格中占2行), 组 2 (1行)
	// 在 2 列瀑布流中，组 2 应自动补齐到较短的组 0 正下方（同 X 列，且 Y 远高于组 1 底部）
	a.mutateLauncherLayout(func(cur launcher.Layout) launcher.Layout {
		var g2, g3 launcher.TileGroup
		cur, g2 = launcher.CreateGroup(cur, "右侧高组")
		cur, g3 = launcher.CreateGroup(cur, "自动补齐组")
		cur = launcher.MoveTileToGroup(cur, "sw-7zip", g2.ID, 6)
		cur = launcher.MoveTileToGroup(cur, "sw-git", g2.ID, 6)
		cur = launcher.MoveTileToGroup(cur, "sw-extra", g2.ID, 6)
		cur = launcher.PinPresetTile(cur, "sw-vscode", "p-1", g2.ID, 6) // g2 共 4 项 = 2 行
		// 组 2 放一个小磁贴保持 1 行高度（最小 2u）
		cur = launcher.HideTile(cur, "sw-extra", 6)
		cur = launcher.UnhideTile(cur, "sw-extra", g3.ID, 6)
		return cur
	})
	tt.Frame()

	rDefault, ok0 := tt.Find("默认分组")
	rTall, ok1 := tt.Find("右侧高组")
	rFill, ok2 := tt.Find("自动补齐组")
	if !ok0 || !ok1 || !ok2 {
		t.Fatalf("expected all 3 group titles rendered, ok=(%v,%v,%v) texts=%q", ok0, ok1, ok2, tt.Texts())
	}
	if rFill.X != rDefault.X {
		t.Fatalf("expected '自动补齐组' stacked in column 0 (X=%.1f), got X=%.1f (tall X=%.1f)", rDefault.X, rFill.X, rTall.X)
	}
	// 组 1 有 2 行中磁贴（高 204px）+ 标题 36px = ~240px；组 0 只有 1 行中磁贴（占最小 2u = 100px），
	// 因此组 2 应紧贴组 0 下方（Y 明显小于 rTall.Y + 220）
	if rFill.Y >= rTall.Y+200 {
		t.Fatalf("expected '自动补齐组' packed cleanly under shorter group 0 instead of below group 1: default=%+v tall=%+v fill=%+v",
			rDefault, rTall, rFill)
	}
}

func TestLauncherOverlayArrowNavigationWithoutClicking(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)

	a.ShowFloatingLauncher()
	tt := ui.NewTester(a.LauncherOverlayView, 680, 540)

	// 刚打开悬浮窗时搜索框自动聚焦且为空，未点击界面也应直接响应左右方向键导航
	if !tt.Focused(a.tr().LauncherSearchPlaceholder) {
		t.Fatalf("expected launcher overlay search input to be auto-focused")
	}

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.launcherOverlay.selectedID != "tile_sw-vscode" {
		t.Fatalf("expected first Right arrow to select tile_sw-vscode, got %q", a.launcherOverlay.selectedID)
	}

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.launcherOverlay.selectedID != "tile_sw-7zip" {
		t.Fatalf("expected second Right arrow to move to tile_sw-7zip, got %q", a.launcherOverlay.selectedID)
	}

	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if a.launcherOverlay.selectedID != "tile_sw-vscode" {
		t.Fatalf("expected Left arrow to move back to tile_sw-vscode, got %q", a.launcherOverlay.selectedID)
	}
}

func TestHandleSecondInstanceBehavior(t *testing.T) {
	a := newTestApp(t)
	a.launcherVisible = true
	a.launcherOverlayPinned = false
	a.HandleSecondInstance()
	if a.launcherVisible {
		t.Fatalf("expected unpinned floating launcher to hide on second instance")
	}
	if !a.pendingShowMain {
		t.Fatalf("expected pendingShowMain=true when main window is not yet attached")
	}

	a2 := newTestApp(t)
	a2.launcherVisible = true
	a2.launcherOverlayPinned = true
	a2.HandleSecondInstance()
	if !a2.launcherVisible {
		t.Fatalf("expected pinned floating launcher to stay visible on second instance")
	}
	if !a2.pendingShowMain {
		t.Fatalf("expected pendingShowMain=true when main window is not yet attached")
	}
}

func TestLauncherBatchManagementFlow(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)
	a.page.Set(pageLauncher)

	tt := ui.NewTester(a.View, 1120, 760)
	if !tt.HasText("批量管理") {
		t.Fatalf("expected '批量管理' button in launcher toolbar, texts=%q", tt.Texts())
	}

	// 1. 进入启动器批量管理模式，验证出现组头「全选本组」与操作栏
	clickLabel(t, tt, "批量管理")
	if !a.launcherBatchMode || !tt.HasText("已选 0 项") || !tt.HasText("全选本组") {
		t.Fatalf("expected launcherBatchMode active with group select button, texts=%q", tt.Texts())
	}

	// 2. 点击「全选本组」选中全部 3 个磁贴
	clickLabel(t, tt, "全选本组")
	if !tt.HasText("已选 3 项") || !tt.HasText("取消本组") {
		t.Fatalf("expected 3 tiles selected, texts=%q", tt.Texts())
	}

	// 3. 批量修改尺寸为 小 (1×1)
	clickLabel(t, tt, "尺寸")
	clickLabel(t, tt, "小 (1×1)")
	for _, id := range []string{"sw-vscode", "sw-7zip", "sw-git"} {
		if tl := launcher.FindTile(a.launcherLayout, id); tl == nil || tl.Size != launcher.TileSizeSmall {
			t.Fatalf("expected %s resized to small, got %+v", id, tl)
		}
	}

	// 4. 批量修改背景配色为 雾蓝 (#dbeafe)
	clickLabel(t, tt, "配色")
	clickLabel(t, tt, "雾蓝")
	for _, id := range []string{"sw-vscode", "sw-7zip", "sw-git"} {
		if tl := launcher.FindTile(a.launcherLayout, id); tl == nil || tl.BgColor != "#dbeafe" {
			t.Fatalf("expected %s colored #dbeafe, got %+v", id, tl)
		}
	}

	// 5. 批量合并为磁贴文件夹（需 >=2 个非文件夹磁贴）
	clickLabel(t, tt, "合并为文件夹")
	if len(a.launcherLayout.Groups[0].Tiles) != 1 || !a.launcherLayout.Groups[0].Tiles[0].IsFolder() ||
		len(a.launcherLayout.Groups[0].Tiles[0].Children) != 3 {
		t.Fatalf("expected 1 merged folder tile with 3 children, got %+v", a.launcherLayout.Groups[0].Tiles)
	}
	folderID := a.launcherLayout.Groups[0].Tiles[0].EffectiveID()

	// 6. 点击磁贴文件夹勾选，再批量移动到新建分组
	clickLabel(t, tt, "全选本组")
	if len(a.launcherBatchSelected) != 1 || !a.launcherBatchSelected[folderID] {
		t.Fatalf("expected merged folder selected, map=%v", a.launcherBatchSelected)
	}
	clickLabel(t, tt, "移至分组")
	clickLabel(t, tt, "新建分组并移入...")
	if !a.batchNewGroupModalOpen.Peek() {
		t.Fatalf("expected batchNewGroupModalOpen=true")
	}
	a.batchNewGroupName.Set("办公套件")
	tt.Frame()
	clickLabel(t, tt, "确认")
	if len(a.launcherLayout.Groups) != 2 || a.launcherLayout.Groups[1].Title != "办公套件" ||
		len(a.launcherLayout.Groups[1].Tiles) != 1 {
		t.Fatalf("expected folder moved to new group '办公套件', groups=%+v", a.launcherLayout.Groups)
	}

	// 7. 退出批量管理模式
	clickLabel(t, tt, "完成")
	if a.launcherBatchMode {
		t.Fatalf("expected launcherBatchMode exited")
	}
}

func TestLauncherToolbarStyleAndOverflow(t *testing.T) {
	a := newTestApp(t)
	setupLauncherTestManaged(t, a)
	a.page.Set(pageLauncher)

	// 1. 宽窗口（1120px）：工具栏精简图标按钮完整内联展示，右侧主操作为「悬浮面板」
	wide := ui.NewTester(a.View, 1120, 760)
	for _, label := range []string{"6 列网格", "8 列网格", "快捷启动", "已隐藏", "批量管理", "新建分组", "外部文件夹", "刷新", "悬浮面板"} {
		if _, ok := wide.AccessNamed(label); !ok {
			t.Fatalf("expected launcher toolbar item %q visible in wide window", label)
		}
	}

	// 2. 窄窗口（560px）：尾部按钮自动收纳到「更多操作」菜单中，保持单行整洁不溢出
	narrow := ui.NewTester(a.View, 560, 760)
	if _, ok := narrow.AccessNamed("刷新"); ok {
		t.Fatalf("expected '刷新' collapsed into overflow menu in narrow window")
	}
	var toolbarMore ui.AccessInfo
	foundMore := false
	for _, item := range narrow.AccessAll() {
		if item.Name == "更多操作" && item.Bounds.Y < 80 {
			toolbarMore = item
			foundMore = true
			break
		}
	}
	if !foundMore {
		t.Fatalf("expected launcher toolbar overflow button '更多操作' in narrow window")
	}
	narrow.ClickAt(ui.Point{X: toolbarMore.Bounds.X + toolbarMore.Bounds.W/2, Y: toolbarMore.Bounds.Y + toolbarMore.Bounds.H/2})
	narrow.Frame()
	if !narrow.HasText("刷新") || !narrow.HasText("外部文件夹") {
		t.Fatalf("expected overflow menu to contain collapsed launcher items, texts: %q", narrow.Texts())
	}
}

func TestLauncherOverlayPinyinInitialSearchAndLaunch(t *testing.T) {
	a := newTestApp(t)
	installDir := filepath.Join(t.TempDir(), "Portable")
	t.Cleanup(a.WaitBackground)
	_ = a.settingsSvc.SaveInstallPath(installDir)

	apps := []struct {
		id, name, exe string
	}{
		{"sw-wx", "微信", "WeChat.exe"},
		{"sw-music", "网易云音乐", "cloudmusic.exe"},
		{"sw-tb", "图吧工具箱", "tb.exe"},
	}
	var list []model.Software
	for _, it := range apps {
		dir := filepath.Join(installDir, it.id)
		_ = os.MkdirAll(dir, 0o755)
		exePath := filepath.Join(dir, it.exe)
		_ = os.WriteFile(exePath, []byte("exe"), 0o644)
		list = append(list, model.Software{
			ID:             it.id,
			Name:           it.name,
			InstallPath:    dir,
			ExecutablePath: exePath,
			InstallExists:  true,
			Status:         model.StatusManaged,
		})
	}
	a.managed = list
	a.homeNotConfigured = false
	a.homeLoading = false
	a.launcherLayout = launcher.Reconcile(launcher.Layout{GridCols: 6}, list)
	a.bumpHome()
	a.bumpLauncher()

	var launched []string
	a.launchFunc = func(exePath, _ string, _ winutil.LaunchOptions) error {
		launched = append(launched, filepath.Base(exePath))
		return nil
	}

	a.ShowFloatingLauncher()
	a.launcherOverlayPinned = true
	tt := ui.NewTester(a.LauncherOverlayView, 680, 540)

	// 多音字拼音首字母搜索「网易云音乐」并回车启动
	a.launcherOverlay.searchQuery.Set("wyyyy")
	tt.Frame()
	if !tt.HasText("网易云音乐") {
		t.Fatalf("expected '网易云音乐' matched by pinyin 'wyyyy', texts: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(launched) != 1 || launched[0] != "cloudmusic.exe" {
		t.Fatalf("expected cloudmusic.exe launched, got %v", launched)
	}

	// 大写拼音首字母搜索「图吧工具箱」并回车启动
	a.launcherOverlay.searchQuery.Set("TBGJX")
	tt.Frame()
	if !tt.HasText("图吧工具箱") {
		t.Fatalf("expected '图吧工具箱' matched by pinyin 'TBGJX', texts: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(launched) != 2 || launched[1] != "tb.exe" {
		t.Fatalf("expected tb.exe launched, got %v", launched)
	}
}

func TestToastWatchDispatchDrainsPendingQueue(t *testing.T) {
	a := newTestApp(t)
	// 挂载前入队的 Toast 应在 View 首次挂载时通过 Watch 的 apply 派发并清空队列
	a.toast("启动提示", "预入队通知")
	tt := ui.NewTester(a.View, 1020, 760)
	if len(a.pendingToasts) != 0 {
		t.Fatalf("expected pre-mount pendingToasts drained on mount, remaining=%d", len(a.pendingToasts))
	}

	// 挂载后入队的 Toast 也应通过 Watch 的 apply 派发并清空队列
	a.toast("操作成功", "运行中通知")
	tt.Frame()
	if len(a.pendingToasts) != 0 {
		t.Fatalf("expected post-mount pendingToasts drained on frame, remaining=%d", len(a.pendingToasts))
	}
}
