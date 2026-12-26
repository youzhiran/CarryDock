package software

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableDataSnapshotExportAndRestore(t *testing.T) {
	svc, _, _ := newTestService(t)

	zipPath := filepath.Join(t.TempDir(), "DemoApp.zip")
	makeZip(t, zipPath, map[string]string{
		"DemoApp/demo.exe":     "stub",
		"DemoApp/settings.ini": "theme=dark",
	})
	res := svc.AddSoftwareFromFile(zipPath)
	if res.Type != AddSuccess {
		t.Fatalf("AddSoftwareFromFile failed: %+v", res)
	}

	// 配置持久化路径 + 开启便携数据隔离 + 写入测试数据
	list, err := svc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("LoadManagedSoftware failed: len=%d err=%v", len(list), err)
	}
	list[0].PersistPaths = []string{"settings.ini"}
	list[0].PortableData = true
	if err := svc.saveManagedSoftware(list); err != nil {
		t.Fatal(err)
	}
	sw := list[0]

	pdDir := svc.ResolvePortableDataDir(sw)
	if err := os.MkdirAll(filepath.Join(pdDir, "AppData", "Roaming", "DemoApp"), 0o755); err != nil {
		t.Fatal(err)
	}
	profileFile := filepath.Join(pdDir, "AppData", "Roaming", "DemoApp", "prefs.json")
	if err := os.WriteFile(profileFile, []byte(`{"lang":"zh"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// 导出快照
	snapPath := filepath.Join(t.TempDir(), "carrydock-snapshot.zip")
	expSum, err := svc.ExportPortableDataSnapshot(snapPath)
	if err != nil {
		t.Fatalf("ExportPortableDataSnapshot failed: %v", err)
	}
	if expSum.TotalApps != 1 || expSum.PortableDirCount != 1 || expSum.PersistItemCount != 1 {
		t.Fatalf("unexpected export summary: %+v", expSum)
	}

	// 模拟换机后隔离数据与本地 settings.ini 丢失/被重置
	_ = os.RemoveAll(pdDir)
	if err := os.WriteFile(filepath.Join(sw.InstallPath, "settings.ini"), []byte("theme=light"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 还原快照
	impSum, err := svc.ImportPortableDataSnapshot(snapPath)
	if err != nil {
		t.Fatalf("ImportPortableDataSnapshot failed: %v", err)
	}
	if impSum.TotalApps != 1 || impSum.PortableDirCount != 1 || impSum.PersistItemCount != 1 {
		t.Fatalf("unexpected import summary: %+v", impSum)
	}

	gotProfile, err := os.ReadFile(profileFile)
	if err != nil || string(gotProfile) != `{"lang":"zh"}` {
		t.Fatalf("expected portable profile restored, got (%q, %v)", string(gotProfile), err)
	}
	gotIni, err := os.ReadFile(filepath.Join(sw.InstallPath, "settings.ini"))
	if err != nil || string(gotIni) != "theme=dark" {
		t.Fatalf("expected persist settings.ini restored, got (%q, %v)", string(gotIni), err)
	}
}

func TestSoftwareProfileTagsWorkDirAdminAndLaunchStats(t *testing.T) {
	svc, _, _ := newTestService(t)

	zipPath := filepath.Join(t.TempDir(), "CliTool.zip")
	makeZip(t, zipPath, map[string]string{
		"CliTool/cli.exe": "stub",
	})
	if res := svc.AddSoftwareFromFile(zipPath); res.Type != AddSuccess {
		t.Fatalf("AddSoftwareFromFile failed: %+v", res)
	}
	list, err := svc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("LoadManagedSoftware failed: len=%d err=%v", len(list), err)
	}
	sw := list[0]

	tags := ParseTagsInput("Dev, 常用，dev; CLI\n")
	if len(tags) != 3 || tags[0] != "Dev" || tags[1] != "常用" || tags[2] != "CLI" {
		t.Fatalf("unexpected ParseTagsInput: %#v", tags)
	}

	if err := svc.UpdateSoftwareLaunchSettings(sw.ID, LaunchConfigUpdate{
		ApplyProfile: true,
		RunAsAdmin:   true,
		WorkDir:      `%INSTALL_DIR%\workspace`,
		IconPath:     filepath.Join(sw.InstallPath, "custom.png"),
		Tags:         tags,
		Notes:        "Command line helper",
	}); err != nil {
		t.Fatalf("UpdateSoftwareLaunchSettings(ApplyProfile) failed: %v", err)
	}

	if err := svc.RecordSoftwareLaunch(sw.ID); err != nil {
		t.Fatalf("RecordSoftwareLaunch failed: %v", err)
	}
	if err := svc.RecordSoftwareLaunch(sw.ID); err != nil {
		t.Fatalf("RecordSoftwareLaunch #2 failed: %v", err)
	}

	reloaded, err := svc.LoadManagedSoftware()
	if err != nil || len(reloaded) != 1 {
		t.Fatalf("reload failed: %v", err)
	}
	got := reloaded[0]
	if !got.RunAsAdmin || got.Notes != "Command line helper" || len(got.Tags) != 3 {
		t.Fatalf("unexpected profile fields: %+v", got)
	}
	if got.LaunchCount != 2 || got.LastLaunchedAt <= 0 {
		t.Fatalf("expected LaunchCount=2 & LastLaunchedAt>0, got count=%d ts=%d", got.LaunchCount, got.LastLaunchedAt)
	}
	wantWorkDir := filepath.Join(got.InstallPath, "workspace")
	if resolvedWD := svc.ResolveWorkDir(got); resolvedWD != wantWorkDir {
		t.Fatalf("ResolveWorkDir = %q, want %q", resolvedWD, wantWorkDir)
	}
}
