package software

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

func createEmptyTestFile(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(p), err)
	}
	if err := os.WriteFile(p, []byte("stub"), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func TestScanExternalFolderModesAndSafetyGuards(t *testing.T) {
	svc, setSvc, installDir := newTestService(t)
	extRoot := filepath.Join(t.TempDir(), "MockToolbox2026")

	// 构造模拟图吧工具箱多层目录结构
	createEmptyTestFile(t, filepath.Join(extRoot, "Toolbox2026.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "unins000.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "Dism++", "Dism++x64.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "Dism++", "Dism++x86.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "Dism++", "Dism++ARM64.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "Dism++", "Config", "amd64", "bcdboot.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "Dism++", "Config", "x86", "bcdboot.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "处理器工具", "CPUZ", "cpuz_x32.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "处理器工具", "CPUZ", "cpuz_x64.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "ventoy", "Ventoy2Disk.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "ventoy", "VentoyPlugson.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "ventoy", "altexe", "Ventoy2Disk_X64.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "内存工具", "ZenTimings", "ZenTimings.exe"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "内存工具", "ZenTimings", "uninstall_inpoutx64_driver.bat"))
	createEmptyTestFile(t, filepath.Join(extRoot, "tools", "其他工具", "MSIAfterburnerSetup", "start.bat"))

	// 1. 拒绝扫描托管安装目录或归档目录本身及其子目录
	if _, err := svc.ScanExternalFolder(installDir, ExternalScanModeByDir, 5); err == nil {
		t.Fatalf("expected error scanning installDir as external folder")
	}
	archDir := setSvc.GetArchivePath()
	if archDir == "" {
		archDir = filepath.Join(installDir, defaultArchiveFolderName)
	}
	if _, err := svc.ScanExternalFolder(archDir, ExternalScanModeByDir, 5); err == nil {
		t.Fatalf("expected error scanning archiveDir as external folder")
	}

	// 2. 目录聚合模式
	resDir, err := svc.ScanExternalFolder(extRoot, ExternalScanModeByDir, 5)
	if err != nil {
		t.Fatalf("ScanExternalFolder by dir failed: %v", err)
	}
	if len(resDir.Candidates) != 6 {
		t.Fatalf("expected 6 aggregated candidates (root + 5 tools), got %d: %+v", len(resDir.Candidates), resDir.Candidates)
	}
	byName := make(map[string]ExternalCandidate, len(resDir.Candidates))
	for _, c := range resDir.Candidates {
		byName[c.Name] = c
	}
	if rootCand, ok := byName["MockToolbox2026"]; !ok || filepath.Base(rootCand.SelectedExe) != "Toolbox2026.exe" {
		t.Fatalf("expected root candidate Toolbox2026.exe (skipping unins000.exe), got %+v", rootCand)
	}
	if dism, ok := byName["Dism++"]; !ok {
		t.Fatalf("expected Dism++ candidate")
	} else {
		if runtime.GOARCH == "amd64" && filepath.Base(dism.SelectedExe) != "Dism++x64.exe" {
			t.Fatalf("expected Dism++x64.exe selected on amd64, got %s", dism.SelectedExe)
		}
		if len(dism.Executables) != 5 {
			t.Fatalf("expected 5 executables absorbed into Dism++, got %d: %v", len(dism.Executables), dism.Executables)
		}
	}
	if cpuz, ok := byName["CPUZ"]; !ok {
		t.Fatalf("expected CPUZ candidate")
	} else if runtime.GOARCH == "amd64" && filepath.Base(cpuz.SelectedExe) != "cpuz_x64.exe" {
		t.Fatalf("expected cpuz_x64.exe selected on amd64, got %s", cpuz.SelectedExe)
	}
	if zt, ok := byName["ZenTimings"]; !ok || filepath.Base(zt.SelectedExe) != "ZenTimings.exe" || len(zt.Executables) != 1 {
		t.Fatalf("expected ZenTimings to skip uninstall_inpoutx64_driver.bat, got %+v", zt)
	}

	// 3. 可执行文件平铺模式（Ventoy 多 exe 独立出现，start.bat 取目录名）
	resExe, err := svc.ScanExternalFolder(extRoot, ExternalScanModeByExe, 5)
	if err != nil {
		t.Fatalf("ScanExternalFolder by exe failed: %v", err)
	}
	var exeNames []string
	for _, c := range resExe.Candidates {
		exeNames = append(exeNames, c.Name)
		if isUninstallerExecutable(c.SelectedExe) {
			t.Fatalf("uninstaller should not appear in flat scan: %s", c.SelectedExe)
		}
	}
	for _, want := range []string{"Toolbox2026", "Ventoy2Disk", "VentoyPlugson", "MSIAfterburnerSetup"} {
		if !slices.Contains(exeNames, want) {
			t.Fatalf("expected %q in flat candidates, got %v", want, exeNames)
		}
	}

	// 4. 导入外部快捷方式并验证 AlreadyAdded 标记、持久化、重命名、安全删除及隔离逻辑
	var importItems []ExternalImportItem
	for _, c := range resDir.Candidates {
		importItems = append(importItems, ExternalImportItem{
			Name:           c.Name,
			InstallPath:    c.InstallPath,
			ExecutablePath: c.SelectedExe,
			ExternalRoot:   resDir.RootDir,
		})
	}
	summary, err := svc.ImportExternalShortcuts(importItems)
	if err != nil {
		t.Fatalf("ImportExternalShortcuts failed: %v", err)
	}
	if len(summary.Added) != 6 || summary.Skipped != 0 {
		t.Fatalf("expected 6 added / 0 skipped, got added=%d skipped=%d", len(summary.Added), summary.Skipped)
	}

	// 重复扫描应全部标为 AlreadyAdded
	resDir2, err := svc.ScanExternalFolder(extRoot, ExternalScanModeByDir, 5)
	if err != nil {
		t.Fatalf("rescan failed: %v", err)
	}
	for _, c := range resDir2.Candidates {
		if !c.AlreadyAdded {
			t.Fatalf("expected candidate %s marked AlreadyAdded", c.Name)
		}
	}

	// 重复导入应全部跳过
	dupSum, err := svc.ImportExternalShortcuts(importItems)
	if err != nil {
		t.Fatalf("dup import failed: %v", err)
	}
	if len(dupSum.Added) != 0 || dupSum.Skipped != 6 {
		t.Fatalf("expected 0 added / 6 skipped on re-import, got added=%d skipped=%d", len(dupSum.Added), dupSum.Skipped)
	}

	// 仅改显示名重命名（不得修改磁盘文件夹）
	var cpuzSW model.Software
	for _, sw := range summary.Added {
		if sw.Name == "CPUZ" {
			cpuzSW = sw
			break
		}
	}
	if cpuzSW.ID == "" {
		t.Fatalf("missing CPUZ imported software")
	}
	if err := svc.RenameSoftwareFolder(cpuzSW, "CPUZ-DiskRename"); err == nil {
		t.Fatalf("expected RenameSoftwareFolder to reject external shortcut")
	}
	if err := svc.RenameExternalSoftware(cpuzSW.ID, "CPU-Z 外部版"); err != nil {
		t.Fatalf("RenameExternalSoftware failed: %v", err)
	}
	if err := svc.LinkArchiveToSoftware(cpuzSW.ID, filepath.Join(t.TempDir(), "fake.zip")); err == nil {
		t.Fatalf("expected LinkArchiveToSoftware to reject external shortcut")
	}

	// 相对路径切换应同时处理 ExternalRoot
	if _, err := svc.SetRelativePathsMode(true); err != nil {
		t.Fatalf("SetRelativePathsMode(true) failed: %v", err)
	}
	loaded, err := svc.LoadManagedSoftware()
	if err != nil {
		t.Fatalf("LoadManagedSoftware failed: %v", err)
	}
	var reloadedCPUZ model.Software
	for _, m := range loaded {
		if m.ID == cpuzSW.ID {
			reloadedCPUZ = m
			break
		}
	}
	if reloadedCPUZ.CustomName != "CPU-Z 外部版" || !winutil.SamePath(reloadedCPUZ.ExternalRoot, extRoot) {
		t.Fatalf("unexpected reloaded external software: %+v", reloadedCPUZ)
	}

	// 模拟传入 deleteInstallDir=true, deleteArchive=true，必须只删除记录而绝不删除磁盘外部目录！
	mockPath := &mockUserPathManager{
		entries: []string{reloadedCPUZ.InstallPath, filepath.Join(reloadedCPUZ.InstallPath, "extra")},
	}
	svc.SetUserPathManager(mockPath)
	if _, err := svc.RegisterSoftwarePath(reloadedCPUZ.ID, []string{reloadedCPUZ.InstallPath}); err != nil {
		t.Fatalf("RegisterSoftwarePath failed: %v", err)
	}
	reloadedCPUZ.PathEntries = []string{reloadedCPUZ.InstallPath}
	if err := svc.DeleteSoftware(reloadedCPUZ, true, true); err != nil {
		t.Fatalf("DeleteSoftware failed: %v", err)
	}
	if !dirExists(reloadedCPUZ.InstallPath) || !fileExists(reloadedCPUZ.ExecutablePath) {
		t.Fatalf("external disk directory or executable was deleted! dir=%s exe=%s", reloadedCPUZ.InstallPath, reloadedCPUZ.ExecutablePath)
	}
	// 仅清理登记的 PathEntries，不得误清未登记的子目录 extra
	if !winutil.PathListContains(mockPath.entries, filepath.Join(reloadedCPUZ.InstallPath, "extra")) {
		t.Fatalf("expected unregistered extra path preserved, entries=%v", mockPath.entries)
	}

	// 确保 findMatchingManagedForIncoming 忽略外部快捷方式，不会把同名压缩包误判为替换外部目录
	zipPath := filepath.Join(t.TempDir(), "Dism++.zip")
	makeZip(t, zipPath, map[string]string{
		"Dism++x64.exe": "new-version",
	})
	addRes := svc.AddSoftwareFromFile(zipPath)
	if addRes.Type == AddDuplicate && addRes.DuplicateInfo != nil &&
		addRes.DuplicateInfo.ExistingManagedSoftware != nil &&
		addRes.DuplicateInfo.ExistingManagedSoftware.IsExternal {
		t.Fatalf("AddSoftwareFromFile matched external shortcut as duplicate target!")
	}
}

func TestExternalRealToolboxReadOnly(t *testing.T) {
	if os.Getenv("CARRYDOCK_REAL_TOOLBOX_TEST") != "1" {
		t.Skip("set CARRYDOCK_REAL_TOOLBOX_TEST=1 to run local real toolbox smoke test")
	}
	const realToolboxDir = `C:\图吧工具箱\图吧工具箱202608`
	if !dirExists(realToolboxDir) {
		t.Skipf("real test folder %s not present on this machine", realToolboxDir)
	}

	svc, _, _ := newTestService(t)

	resDir, err := svc.ScanExternalFolder(realToolboxDir, ExternalScanModeByDir, DefaultExternalScanMaxDepth)
	if err != nil {
		t.Fatalf("ScanExternalFolder(%s, dir) failed: %v", realToolboxDir, err)
	}
	if len(resDir.Candidates) < 20 {
		t.Fatalf("expected >= 20 tool candidates in %s, got %d", realToolboxDir, len(resDir.Candidates))
	}
	t.Logf("Real folder dir scan: candidates=%d, totalExes=%d", len(resDir.Candidates), resDir.TotalExecutables)

	byName := make(map[string]ExternalCandidate, len(resDir.Candidates))
	for _, c := range resDir.Candidates {
		byName[c.Name] = c
	}

	if rootCand, ok := byName["图吧工具箱202608"]; !ok || filepath.Base(rootCand.SelectedExe) != "图吧工具箱2026.exe" {
		t.Fatalf("expected root candidate 图吧工具箱2026.exe, got %+v", rootCand)
	}
	if cpuz, ok := byName["CPUZ"]; !ok || filepath.Base(cpuz.SelectedExe) != "cpuz_x64.exe" {
		t.Fatalf("expected CPUZ -> cpuz_x64.exe, got %+v", cpuz)
	}
	if dism, ok := byName["Dism++"]; !ok || filepath.Base(dism.SelectedExe) != "Dism++x64.exe" {
		t.Fatalf("expected Dism++ -> Dism++x64.exe, got %+v", dism)
	}
	if _, bad := byName["amd64"]; bad {
		t.Fatalf("helper subdir amd64 should not be split as standalone candidate")
	}

	resExe, err := svc.ScanExternalFolder(realToolboxDir, ExternalScanModeByExe, DefaultExternalScanMaxDepth)
	if err != nil {
		t.Fatalf("ScanExternalFolder(%s, exe) failed: %v", realToolboxDir, err)
	}
	if len(resExe.Candidates) < len(resDir.Candidates) {
		t.Fatalf("expected flat exe count (%d) >= dir count (%d)", len(resExe.Candidates), len(resDir.Candidates))
	}
	t.Logf("Real folder exe scan: candidates=%d", len(resExe.Candidates))

	// 导入前 3 项到临时环境，重命名并安全移除，确认真实文件夹毫发无损
	var sample []ExternalImportItem
	for _, c := range resDir.Candidates[:3] {
		sample = append(sample, ExternalImportItem{
			Name:           c.Name,
			InstallPath:    c.InstallPath,
			ExecutablePath: c.SelectedExe,
			ExternalRoot:   resDir.RootDir,
		})
	}
	imported, err := svc.ImportExternalShortcuts(sample)
	if err != nil {
		t.Fatalf("ImportExternalShortcuts(real sample) failed: %v", err)
	}
	if len(imported.Added) != 3 {
		t.Fatalf("expected 3 added, got added=%d skipped=%d", len(imported.Added), imported.Skipped)
	}
	if err := svc.RenameExternalSoftware(imported.Added[0].ID, "测试图吧快捷方式"); err != nil {
		t.Fatalf("RenameExternalSoftware failed: %v", err)
	}
	for _, sw := range imported.Added {
		if err := svc.DeleteSoftware(sw, true, true); err != nil {
			t.Fatalf("DeleteSoftware(%s) failed: %v", sw.Name, err)
		}
		if !dirExists(sw.InstallPath) || !fileExists(sw.ExecutablePath) {
			t.Fatalf("real external file/dir was touched: %s / %s", sw.InstallPath, sw.ExecutablePath)
		}
	}
}

func TestBatchDeleteSoftwareRespectsExternalReadOnly(t *testing.T) {
	svc, _, installDir := newTestService(t)

	// 创建 1 个普通托管软件 + 1 个外部快捷方式
	normalZip := filepath.Join(t.TempDir(), "NormalApp.zip")
	makeZip(t, normalZip, map[string]string{"normal.exe": "stub"})
	if res := svc.AddSoftwareFromFile(normalZip); res.Type != AddSuccess {
		t.Fatalf("AddSoftwareFromFile failed: %+v", res)
	}

	extRoot := filepath.Join(t.TempDir(), "ExtSuite")
	extDir := filepath.Join(extRoot, "ExtTool")
	extExe := filepath.Join(extDir, "ext.exe")
	createEmptyTestFile(t, extExe)
	extSum, err := svc.ImportExternalShortcuts([]ExternalImportItem{{
		Name:           "ExtTool",
		InstallPath:    extDir,
		ExecutablePath: extExe,
		ExternalRoot:   extRoot,
	}})
	if err != nil || len(extSum.Added) != 1 {
		t.Fatalf("ImportExternalShortcuts failed: sum=%+v err=%v", extSum, err)
	}

	managed, err := svc.LoadManagedSoftware()
	if err != nil || len(managed) != 2 {
		t.Fatalf("expected 2 managed items, got %d err=%v", len(managed), err)
	}

	mockPath := &mockUserPathManager{
		entries: []string{
			managed[0].InstallPath,
			extDir,
			filepath.Join(extDir, "shared-keep"),
		},
	}
	svc.SetUserPathManager(mockPath)
	if _, err := svc.RegisterSoftwarePath(managed[0].ID, []string{managed[0].InstallPath}); err != nil {
		t.Fatalf("RegisterSoftwarePath normal failed: %v", err)
	}
	if _, err := svc.RegisterSoftwarePath(managed[1].ID, []string{extDir}); err != nil {
		t.Fatalf("RegisterSoftwarePath ext failed: %v", err)
	}
	managed, _ = svc.LoadManagedSoftware()

	// 批量删除时传入 deleteInstallDir=true, deleteArchive=true：
	// 普通托管软件必须连带删除目录与归档，而外部快捷方式必须严格保留原目录和原文件
	sum, err := svc.BatchDeleteSoftware(managed, true, true)
	if err != nil {
		t.Fatalf("BatchDeleteSoftware failed: %v", err)
	}
	if sum.Deleted != 2 || len(sum.Failed) != 0 {
		t.Fatalf("expected deleted=2 failed=0, got %+v", sum)
	}
	if dirExists(filepath.Join(installDir, "NormalApp")) {
		t.Fatalf("expected NormalApp install dir deleted")
	}
	if !dirExists(extDir) || !fileExists(extExe) {
		t.Fatalf("external dir/exe must NOT be deleted: dir=%s exe=%s", extDir, extExe)
	}
	if !winutil.PathListContains(mockPath.entries, filepath.Join(extDir, "shared-keep")) {
		t.Fatalf("expected unregistered external subdir path preserved, entries=%v", mockPath.entries)
	}
	if winutil.PathListContains(mockPath.entries, extDir) {
		t.Fatalf("expected registered extDir path cleaned, entries=%v", mockPath.entries)
	}
	remaining, _ := svc.LoadManagedSoftware()
	if len(remaining) != 0 {
		t.Fatalf("expected 0 managed items remaining, got %d", len(remaining))
	}
}
