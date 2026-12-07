package app

import (
	"os"
	"path/filepath"
	"testing"

	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/storage"
	"github.com/egoist/mygo/ui"
)

func TestHomeRefreshOpensMaintenanceModalAndAppliesActions(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	installDir := filepath.Join(tmp, "Portable")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	swSvc := software.NewService(setSvc)

	// 创建模拟的 Downloads 外部平铺文件夹：
	// - Clash.exe（正常）
	// - dfcft8.exe（先导入后从磁盘删除 -> 外部路径失效）
	// - FreshTool.exe（新增未导入）
	// - IgnoreMe.exe（新增但用户点忽略）
	downloadsDir := filepath.Join(tmp, "Downloads")
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	clashExe := filepath.Join(downloadsDir, "Clash.exe")
	dfcftExe := filepath.Join(downloadsDir, "dfcft8.exe")
	freshExe := filepath.Join(downloadsDir, "FreshTool.exe")
	ignoreExe := filepath.Join(downloadsDir, "IgnoreMe.exe")
	for _, p := range []string{clashExe, dfcftExe} {
		if err := os.WriteFile(p, []byte("MZ"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := swSvc.ImportExternalShortcuts([]software.ExternalImportItem{
		{Name: "Clash", InstallPath: downloadsDir, ExecutablePath: clashExe, ExternalRoot: downloadsDir},
		{Name: "dfcft8", InstallPath: downloadsDir, ExecutablePath: dfcftExe, ExternalRoot: downloadsDir},
	}); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.UpsertExternalFolderPref(downloadsDir, string(software.ExternalScanModeByExe), 1, nil); err != nil {
		t.Fatal(err)
	}

	// 模拟外部磁盘变化：删除 dfcft8.exe，新增 FreshTool.exe 与 IgnoreMe.exe
	if err := os.Remove(dfcftExe); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{freshExe, ignoreExe} {
		if err := os.WriteFile(p, []byte("MZ"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 挂载 UI 并初始静默加载（不应自动弹窗）
	a := New(setSvc, swSvc, nil, nil)
	t.Cleanup(a.WaitBackground)
	tt := ui.NewTester(a.View, 1100, 740)

	a.reloadHome()
	a.WaitBackground()
	tt.Frame()
	if a.maintModalOpen.Peek() {
		t.Fatalf("silent reloadHome should not open maintenance modal")
	}

	// 1. 点击手动刷新（等同点击主页刷新按钮 / F5）-> 自动弹出维护弹窗
	a.refreshHomeForce()
	a.WaitBackground()
	tt.Frame()

	if !a.maintModalOpen.Peek() || a.maintReport == nil {
		t.Fatalf("expected maintenance modal to open after manual refresh")
	}
	if !tt.HasText("检测到软件状态变更，是否进行维护？") {
		t.Fatalf("expected maintenance modal title, texts: %q", tt.Texts())
	}
	if !tt.HasText("dfcft8") || !tt.HasText("FreshTool") || !tt.HasText("IgnoreMe") {
		t.Fatalf("expected dfcft8, FreshTool, IgnoreMe in maintenance modal, texts: %q", tt.Texts())
	}

	// dfcft8 默认已勾选移除；新增项默认未勾选
	invalidSel, addedSel, uncheckedAdded := a.maintenanceSelectionStats()
	if invalidSel != 1 || addedSel != 0 || uncheckedAdded != 2 {
		t.Fatalf("unexpected initial selection stats: invalid=%d added=%d unchecked=%d", invalidSel, addedSel, uncheckedAdded)
	}

	// 2. 忽略 IgnoreMe，并勾选导入 FreshTool
	var ignoreCand, freshCand software.ExternalCandidate
	for _, cand := range a.maintReport.ExternalFolders[0].AddedItems {
		switch cand.Name {
		case "IgnoreMe":
			ignoreCand = cand
		case "FreshTool":
			freshCand = cand
		}
	}
	a.ignoreMaintenanceAddedCandidate(downloadsDir, software.ExternalScanModeByExe, ignoreCand)
	a.WaitBackground()
	tt.Frame()

	if tt.HasText("IgnoreMe") {
		t.Fatalf("expected IgnoreMe to disappear after clicking ignore")
	}
	a.maintAddedChecked[maintAddedKey(downloadsDir, freshCand.Key)] = true
	a.bumpModal()
	tt.Frame()

	// 3. 点击「执行维护 (2)」
	if err := tt.Click("执行维护 (2)"); err != nil {
		t.Fatalf("click apply maintenance failed: %v (texts: %q)", err, tt.Texts())
	}
	a.WaitBackground()
	tt.Frame()

	if a.maintModalOpen.Peek() {
		t.Fatalf("expected maintenance modal to close after applying")
	}

	// 验证最终列表：dfcft8 已移除，Clash 保留，FreshTool 已导入
	var names []string
	for _, sw := range a.managed {
		if sw.Status == model.StatusManaged {
			names = append(names, sw.Name)
		}
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 managed items after maintenance, got %v", names)
	}

	// 4. 再次点击刷新：无任何失效项且 IgnoreMe 已被忽略 -> 不再弹窗并提示健康
	a.refreshHomeForce()
	a.WaitBackground()
	foundHealthyToast := false
	for _, tst := range a.pendingToasts {
		if tst.Description == a.tr().MaintenanceAllHealthyToast {
			foundHealthyToast = true
			break
		}
	}
	tt.Frame()
	if a.maintModalOpen.Peek() {
		t.Fatalf("expected no maintenance modal when all items are healthy and unwanted items ignored")
	}
	if !foundHealthyToast && !tt.HasText(a.tr().MaintenanceAllHealthyToast) {
		t.Fatalf("expected healthy toast %q, pending=%+v", a.tr().MaintenanceAllHealthyToast, a.pendingToasts)
	}
}

func TestMaintenanceModalInlineModeSwitchPersistsAndRescans(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	installDir := filepath.Join(tmp, "Portable")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	swSvc := software.NewService(setSvc)

	// 构造类似「图吧工具箱」目录：子目录内有 x64 与 x86 两个程序，已添加 x64，但偏好先被设为 exe 模式
	tbDir := filepath.Join(tmp, "Toolbox")
	bsvDir := filepath.Join(tbDir, "bluescreenview")
	if err := os.MkdirAll(bsvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	x64 := filepath.Join(bsvDir, "BlueScreenViewx64.exe")
	x86 := filepath.Join(bsvDir, "BlueScreenViewx86.exe")
	for _, p := range []string{x64, x86} {
		if err := os.WriteFile(p, []byte("MZ"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := swSvc.ImportExternalShortcuts([]software.ExternalImportItem{
		{Name: "bluescreenview", InstallPath: bsvDir, ExecutablePath: x64, ExternalRoot: tbDir},
	}); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.UpsertExternalFolderPref(tbDir, string(software.ExternalScanModeByExe), 5, nil); err != nil {
		t.Fatal(err)
	}

	a := New(setSvc, swSvc, nil, nil)
	t.Cleanup(a.WaitBackground)
	tt := ui.NewTester(a.View, 1100, 740)

	// 1. 刷新：在按文件平铺模式下检测到 BlueScreenViewx86 新增
	a.refreshHomeForce()
	a.WaitBackground()
	tt.Frame()
	if !a.maintModalOpen.Peek() || !tt.HasText("BlueScreenViewx86") {
		t.Fatalf("expected BlueScreenViewx86 in exe mode, texts: %q", tt.Texts())
	}

	// 2. 点击弹窗内的「按目录聚合」分段滑块
	if err := tt.Click("按目录聚合"); err != nil {
		t.Fatalf("click mode dir segment failed: %v (texts: %q)", err, tt.Texts())
	}
	a.WaitBackground()
	tt.Frame()

	// 验证界面立即刷新为无新增软件，且偏好已持久化为 dir
	if tt.HasText("BlueScreenViewx86") {
		t.Fatalf("expected BlueScreenViewx86 cleared after switching to dir mode")
	}
	if !tt.HasText("当前扫描模式下无新增软件") {
		t.Fatalf("expected empty added message after switching to dir mode, texts: %q", tt.Texts())
	}
	pref, ok := setSvc.GetExternalFolderPref(tbDir)
	if !ok || pref.Mode != string(software.ExternalScanModeByDir) {
		t.Fatalf("expected persisted mode=dir, got %+v", pref)
	}

	// 3. 关闭弹窗后再次刷新，不再误报新增软件
	if err := tt.Click("暂不处理"); err != nil {
		t.Fatalf("click later failed: %v", err)
	}
	tt.Frame()
	a.refreshHomeForce()
	a.WaitBackground()
	tt.Frame()
	if a.maintModalOpen.Peek() {
		t.Fatalf("expected no maintenance modal after switching and persisting dir mode")
	}
}
