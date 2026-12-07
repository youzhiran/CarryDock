package software

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/storage"
)

func setupMaintenanceTestEnv(t *testing.T) (*Service, *settings.Service, string) {
	t.Helper()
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
	svc := NewService(setSvc)
	return svc, setSvc, tmp
}

func writeDummyFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInspectSoftwareMaintenanceDetectsAllIssueKindsAndExternalChanges(t *testing.T) {
	svc, setSvc, tmp := setupMaintenanceTestEnv(t)
	installDir := setSvc.GetInstallPath()

	// 1. 已托管软件：
	//    - m-ok: 正常
	//    - m-dir-miss: 安装目录已删除，但有关联归档（可重新托管）
	//    - m-exe-miss: 安装目录存在，旧主程序被删，同目录存在新版主程序
	okDir := filepath.Join(installDir, "AppOK")
	okExe := filepath.Join(okDir, "AppOK.exe")
	writeDummyFile(t, okExe)

	missDir := filepath.Join(installDir, "AppDeleted")
	missDirArchive := filepath.Join(installDir, defaultArchiveFolderName, "AppDeleted.zip")
	writeDummyFile(t, missDirArchive)

	exeMissDir := filepath.Join(installDir, "AppRenamed")
	newManagedExe := filepath.Join(exeMissDir, "AppRenamed_v2.exe")
	writeDummyFile(t, newManagedExe)
	oldManagedExe := filepath.Join(exeMissDir, "AppRenamed_v1.exe")

	// 2. 外部平铺目录（模拟 Downloads，按文件平铺模式）
	downloadsDir := filepath.Join(tmp, "Downloads")
	dlKeep1 := filepath.Join(downloadsDir, "Clash.exe")
	dlKeep2 := filepath.Join(downloadsDir, "SetupA.exe")
	dlDeleted := filepath.Join(downloadsDir, "dfcft8.exe")
	dlAdded := filepath.Join(downloadsDir, "NewTool.exe")
	dlIgnored := filepath.Join(downloadsDir, "IgnoredInstaller.exe")
	writeDummyFile(t, dlKeep1)
	writeDummyFile(t, dlKeep2)
	writeDummyFile(t, dlAdded)
	writeDummyFile(t, dlIgnored)

	if err := setSvc.UpsertExternalFolderPref(downloadsDir, string(ExternalScanModeByExe), 1, nil); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.AddExternalFolderIgnoredPaths(downloadsDir, []string{dlIgnored}); err != nil {
		t.Fatal(err)
	}

	// 3. 外部目录聚合文件夹（模拟图吧工具箱：根目录本身也有主程序，且子目录内含多架构 exe，未保存偏好时应默认按目录聚合）
	toolsDir := filepath.Join(tmp, "PortableTools")
	toolsRootExe := filepath.Join(toolsDir, "Toolbox.exe")
	writeDummyFile(t, toolsRootExe)
	bsvDir := filepath.Join(toolsDir, "bluescreenview")
	bsvX64 := filepath.Join(bsvDir, "BlueScreenViewx64.exe")
	bsvX86 := filepath.Join(bsvDir, "BlueScreenViewx86.exe")
	writeDummyFile(t, bsvX64)
	writeDummyFile(t, bsvX86)

	toolRenamedDir := filepath.Join(toolsDir, "Editor")
	toolRenamedNewExe := filepath.Join(toolRenamedDir, "Editor.exe")
	toolRenamedOldExe := filepath.Join(toolRenamedDir, "EditorOld.exe")
	writeDummyFile(t, toolRenamedNewExe)

	toolDeletedDir := filepath.Join(toolsDir, "RemovedTool")
	toolNewDir := filepath.Join(toolsDir, "FreshApp")
	toolNewExe := filepath.Join(toolNewDir, "FreshApp.exe")
	writeDummyFile(t, toolNewExe)

	// 4. 整体不可访问的外部根目录（模拟移动硬盘拔出）
	unpluggedRoot := filepath.Join(tmp, "USB_Unplugged")

	initial := []model.Software{
		{ID: "m-ok", Name: "AppOK", InstallPath: okDir, ExecutablePath: okExe, Status: model.StatusManaged},
		{ID: "m-dir-miss", Name: "AppDeleted", InstallPath: missDir, ExecutablePath: filepath.Join(missDir, "a.exe"), ArchivePath: missDirArchive, Status: model.StatusManaged},
		{ID: "m-exe-miss", Name: "AppRenamed", InstallPath: exeMissDir, ExecutablePath: oldManagedExe, Status: model.StatusManaged},
		{ID: "dl-1", Name: "Clash", InstallPath: downloadsDir, ExecutablePath: dlKeep1, IsExternal: true, ExternalRoot: downloadsDir, Status: model.StatusManaged},
		{ID: "dl-2", Name: "SetupA", InstallPath: downloadsDir, ExecutablePath: dlKeep2, IsExternal: true, ExternalRoot: downloadsDir, Status: model.StatusManaged},
		{ID: "dl-miss", Name: "dfcft8", InstallPath: downloadsDir, ExecutablePath: dlDeleted, IsExternal: true, ExternalRoot: downloadsDir, Status: model.StatusManaged},
		{ID: "t-root", Name: "PortableTools", InstallPath: toolsDir, ExecutablePath: toolsRootExe, IsExternal: true, ExternalRoot: toolsDir, Status: model.StatusManaged},
		{ID: "t-bsv", Name: "bluescreenview", InstallPath: bsvDir, ExecutablePath: bsvX64, IsExternal: true, ExternalRoot: toolsDir, Status: model.StatusManaged},
		{ID: "t-rename", Name: "Editor", InstallPath: toolRenamedDir, ExecutablePath: toolRenamedOldExe, IsExternal: true, ExternalRoot: toolsDir, Status: model.StatusManaged},
		{ID: "t-del", Name: "RemovedTool", InstallPath: toolDeletedDir, ExecutablePath: filepath.Join(toolDeletedDir, "r.exe"), IsExternal: true, ExternalRoot: toolsDir, Status: model.StatusManaged},
		{ID: "usb-1", Name: "UsbApp", InstallPath: filepath.Join(unpluggedRoot, "UsbApp"), ExecutablePath: filepath.Join(unpluggedRoot, "UsbApp", "u.exe"), IsExternal: true, ExternalRoot: unpluggedRoot, Status: model.StatusManaged},
	}
	if err := svc.saveManagedSoftware(initial); err != nil {
		t.Fatal(err)
	}

	managed, err := svc.LoadManagedSoftware()
	if err != nil {
		t.Fatal(err)
	}

	report := svc.InspectSoftwareMaintenance(managed)
	if !report.HasFindings() {
		t.Fatalf("expected maintenance findings")
	}

	// 验证失效托管软件（2 项）
	if len(report.InvalidManaged) != 2 {
		t.Fatalf("expected 2 invalid managed items, got %d: %+v", len(report.InvalidManaged), report.InvalidManaged)
	}
	byID := make(map[string]InvalidSoftwareIssue)
	for _, iss := range report.AllInvalidIssues() {
		byID[iss.Software.ID] = iss
	}

	if iss := byID["m-dir-miss"]; iss.Kind != IssueManagedDirMissing || !iss.CanRehost {
		t.Fatalf("expected m-dir-miss to be IssueManagedDirMissing with CanRehost=true, got %+v", iss)
	}
	if iss := byID["m-exe-miss"]; iss.Kind != IssueManagedExeMissing || !strings.EqualFold(iss.BestExe, newManagedExe) {
		t.Fatalf("expected m-exe-miss to suggest %s, got %+v", newManagedExe, iss)
	}

	// 验证 Downloads（平铺目录）：dfcft8 失效且不误推荐同目录其他无关 exe；NewTool 为新增；IgnoredInstaller 被跳过
	if iss := byID["dl-miss"]; iss.Kind != IssueExternalExeMissing || iss.BestExe != "" {
		t.Fatalf("expected dl-miss to be IssueExternalExeMissing with empty BestExe, got %+v", iss)
	}
	// 验证 PortableTools（独立子目录）：Editor 推荐新版 Editor.exe；RemovedTool 为目录缺失；FreshApp 为新增
	if iss := byID["t-rename"]; iss.Kind != IssueExternalExeMissing || !strings.EqualFold(iss.BestExe, toolRenamedNewExe) {
		t.Fatalf("expected t-rename to suggest %s, got %+v", toolRenamedNewExe, iss)
	}
	if iss := byID["t-del"]; iss.Kind != IssueExternalDirMissing {
		t.Fatalf("expected t-del to be IssueExternalDirMissing, got %+v", iss)
	}
	// 验证拔出的外部根目录：标记为 IssueExternalRootMissing
	if iss := byID["usb-1"]; iss.Kind != IssueExternalRootMissing {
		t.Fatalf("expected usb-1 to be IssueExternalRootMissing, got %+v", iss)
	}

	// 验证外部文件夹扫描结果
	folderByName := make(map[string]ExternalFolderChange)
	for _, ef := range report.ExternalFolders {
		folderByName[ef.RootName] = ef
	}

	dlChange, ok := folderByName["Downloads"]
	if !ok {
		t.Fatalf("expected Downloads folder change")
	}
	if dlChange.Mode != ExternalScanModeByExe {
		t.Fatalf("expected Downloads inferred mode=exe, got %s", dlChange.Mode)
	}
	if dlChange.IgnoredCount != 1 {
		t.Fatalf("expected Downloads ignoredCount=1, got %d", dlChange.IgnoredCount)
	}
	if len(dlChange.AddedItems) != 1 || !strings.EqualFold(dlChange.AddedItems[0].SelectedExe, dlAdded) {
		t.Fatalf("expected 1 added item (%s) in Downloads, got %+v", dlAdded, dlChange.AddedItems)
	}

	toolsChange, ok := folderByName["PortableTools"]
	if !ok {
		t.Fatalf("expected PortableTools folder change")
	}
	if toolsChange.Mode != ExternalScanModeByDir {
		t.Fatalf("expected PortableTools default mode=dir, got %s", toolsChange.Mode)
	}
	// 按目录聚合时，bluescreenview 目录已添加，不应将同目录的 BlueScreenViewx86.exe 误报为新增项
	if len(toolsChange.AddedItems) != 1 || !strings.EqualFold(toolsChange.AddedItems[0].InstallPath, toolNewDir) {
		t.Fatalf("expected only FreshApp (%s) in PortableTools, got %+v", toolNewDir, toolsChange.AddedItems)
	}

	// 验证 RescanExternalFolderAdded 切换为按文件平铺并持久化，随后切回按目录聚合
	addedExe, _, m1, d1, err := svc.RescanExternalFolderAdded(toolsDir, ExternalScanModeByExe, 3)
	if err != nil {
		t.Fatal(err)
	}
	if m1 != ExternalScanModeByExe || d1 != 3 || len(addedExe) < 2 {
		t.Fatalf("expected exe mode with multiple extra exes, got mode=%s depth=%d added=%d", m1, d1, len(addedExe))
	}
	pref, ok := setSvc.GetExternalFolderPref(toolsDir)
	if !ok || pref.Mode != string(ExternalScanModeByExe) || pref.MaxDepth != 3 {
		t.Fatalf("expected persisted pref exe/3, got %+v", pref)
	}
	addedDir, _, m2, d2, err := svc.RescanExternalFolderAdded(toolsDir, ExternalScanModeByDir, 5)
	if err != nil {
		t.Fatal(err)
	}
	if m2 != ExternalScanModeByDir || d2 != 5 || len(addedDir) != 1 {
		t.Fatalf("expected dir mode back to 1 added item, got mode=%s depth=%d added=%d", m2, d2, len(addedDir))
	}
}

func TestApplyMaintenanceRemovesRepairsImportsAndIgnoresSafely(t *testing.T) {
	svc, setSvc, tmp := setupMaintenanceTestEnv(t)
	installDir := setSvc.GetInstallPath()

	// 准备数据：1 个待修复托管软件 + 1 个待移除外部失效项 + 1 个待导入新增项 + 1 个待忽略新增项
	fixDir := filepath.Join(installDir, "FixMe")
	fixNewExe := filepath.Join(fixDir, "FixMe2.exe")
	writeDummyFile(t, fixNewExe)

	extRoot := filepath.Join(tmp, "ExtApps")
	keepDir := filepath.Join(extRoot, "KeepApp")
	keepExe := filepath.Join(keepDir, "KeepApp.exe")
	writeDummyFile(t, keepExe)

	newAppDir := filepath.Join(extRoot, "NewApp")
	newAppExe := filepath.Join(newAppDir, "NewApp.exe")
	writeDummyFile(t, newAppExe)

	ignoreAppDir := filepath.Join(extRoot, "UnwantedApp")
	ignoreAppExe := filepath.Join(ignoreAppDir, "UnwantedApp.exe")
	writeDummyFile(t, ignoreAppExe)

	initial := []model.Software{
		{ID: "m-fix", Name: "FixMe", InstallPath: fixDir, ExecutablePath: filepath.Join(fixDir, "FixMe1.exe"), Status: model.StatusManaged},
		{ID: "e-keep", Name: "KeepApp", InstallPath: keepDir, ExecutablePath: keepExe, IsExternal: true, ExternalRoot: extRoot, Status: model.StatusManaged},
		{ID: "e-dead", Name: "DeadApp", InstallPath: filepath.Join(extRoot, "DeadApp"), ExecutablePath: filepath.Join(extRoot, "DeadApp", "dead.exe"), IsExternal: true, ExternalRoot: extRoot, Status: model.StatusManaged},
	}
	if err := svc.saveManagedSoftware(initial); err != nil {
		t.Fatal(err)
	}

	managed, err := svc.LoadManagedSoftware()
	if err != nil {
		t.Fatal(err)
	}
	report := svc.InspectSoftwareMaintenance(managed)
	if report.TotalInvalid != 2 || report.TotalAdded != 2 {
		t.Fatalf("unexpected report counts: invalid=%d added=%d", report.TotalInvalid, report.TotalAdded)
	}

	plan := MaintenancePlan{
		RemoveItems: []model.Software{initial[2]},
		RepairExes:  []ExecutableRepairItem{{SoftwareID: "m-fix", NewExePath: fixNewExe}},
		ImportItems: []ExternalImportItem{{
			Name:           "NewApp",
			InstallPath:    newAppDir,
			ExecutablePath: newAppExe,
			ExternalRoot:   extRoot,
		}},
		IgnoreByRoot: map[string][]string{
			extRoot: {ignoreAppDir},
		},
	}

	res, err := svc.ApplyMaintenance(plan)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 || res.Repaired != 1 || len(res.Added) != 1 || res.Ignored != 1 || len(res.Errors) != 0 {
		t.Fatalf("unexpected apply result: %+v", res)
	}

	// 再次刷新检查：应该完全健康无新发现
	after, err := svc.LoadManagedSoftware()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 3 {
		t.Fatalf("expected 3 managed items after maintenance, got %d", len(after))
	}
	afterReport := svc.InspectSoftwareMaintenance(after)
	if afterReport.HasFindings() {
		t.Fatalf("expected zero findings after applying maintenance, got invalid=%d added=%d", afterReport.TotalInvalid, afterReport.TotalAdded)
	}

	// 确认原磁盘文件均未被误删
	if !fileExists(keepExe) || !fileExists(newAppExe) || !fileExists(ignoreAppExe) || !fileExists(fixNewExe) {
		t.Fatalf("maintenance must never delete files on disk")
	}
}
