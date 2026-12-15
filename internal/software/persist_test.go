package software

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"carrydock/internal/settings"
	"carrydock/internal/storage"
)

func TestNormalizePersistPathsRejectsTraversal(t *testing.T) {
	got := NormalizePersistPaths([]string{
		"",
		"   ",
		".",
		"../secret.ini",
		`sub\..\..\escape`,
		`C:\Windows\win.ini`,
		"/etc/passwd",
		"*.ini",
		`Data\User\`,
		"./config.ini",
		"CONFIG.INI",
	})
	want := []string{"config.ini", "Data/User"}
	if len(got) != len(want) {
		t.Fatalf("unexpected normalized persist paths: got=%v want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mismatch at %d: got=%q want=%q", i, got[i], want[i])
		}
	}
}

func TestPersistStashRestoreAndRollback(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "OldApp")
	newDir := filepath.Join(root, "NewApp")
	if err := os.MkdirAll(filepath.Join(oldDir, "Data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "config.ini"), []byte("user=custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "Data", "profile.db"), []byte("user-db"), 0o644); err != nil {
		t.Fatal(err)
	}

	stash, err := StashPersistItems(root, oldDir, []string{"config.ini", "Data", "missing.cfg"})
	if err != nil {
		t.Fatalf("StashPersistItems failed: %v", err)
	}
	if stash == nil {
		t.Fatalf("expected non-nil stash")
	}

	// 新包自带默认 config.ini 与 Data/default.txt
	if err := os.MkdirAll(filepath.Join(newDir, "Data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "config.ini"), []byte("user=default"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "Data", "default.txt"), []byte("new-default"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := stash.RestoreTo(newDir); err != nil {
		t.Fatalf("RestoreTo failed: %v", err)
	}

	// 用户配置覆盖新版默认配置
	cfgBytes, err := os.ReadFile(filepath.Join(newDir, "config.ini"))
	if err != nil || string(cfgBytes) != "user=custom" {
		t.Fatalf("expected user config.ini preserved, got %q err=%v", string(cfgBytes), err)
	}
	// 用户目录与新版新增文件合并共存
	dbBytes, err := os.ReadFile(filepath.Join(newDir, "Data", "profile.db"))
	if err != nil || string(dbBytes) != "user-db" {
		t.Fatalf("expected user Data/profile.db preserved, got %q err=%v", string(dbBytes), err)
	}
	defBytes, err := os.ReadFile(filepath.Join(newDir, "Data", "default.txt"))
	if err != nil || string(defBytes) != "new-default" {
		t.Fatalf("expected new Data/default.txt kept, got %q err=%v", string(defBytes), err)
	}

	// 验证 Rollback 能够将已迁出的数据还原回旧目录
	stash2, err := StashPersistItems(root, newDir, []string{"config.ini"})
	if err != nil || stash2 == nil {
		t.Fatalf("second stash failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "config.ini")); !os.IsNotExist(err) {
		t.Fatalf("expected config.ini moved out of newDir before rollback")
	}
	stash2.Rollback()
	rolledBytes, err := os.ReadFile(filepath.Join(newDir, "config.ini"))
	if err != nil || string(rolledBytes) != "user=custom" {
		t.Fatalf("expected rollback to restore config.ini, got %q err=%v", string(rolledBytes), err)
	}
}

func TestApplyFirstInstallRulesNeverOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "portable.ini")
	if err := os.WriteFile(existing, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ApplyFirstInstallRules(dir, []FirstInstallRule{
		{Path: "portable.ini", Kind: "file", Content: "default"},
		{Path: "Data", Kind: "dir"},
		{Path: "conf/app.cfg", Kind: "file", Content: "mode=portable"},
		{Path: "../outside.txt", Kind: "file", Content: "bad"},
	})
	if err != nil {
		t.Fatalf("ApplyFirstInstallRules failed: %v", err)
	}
	if raw, _ := os.ReadFile(existing); string(raw) != "keep-me" {
		t.Fatalf("existing file overwritten: %q", string(raw))
	}
	if !dirExists(filepath.Join(dir, "Data")) {
		t.Fatalf("expected Data dir created")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "conf", "app.cfg")); string(raw) != "mode=portable" {
		t.Fatalf("expected conf/app.cfg created, got %q", string(raw))
	}
}

func makeTestZip(t *testing.T, dst string, files map[string]string) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInstallFromPackageArtifactsAndPersistOnUpgrade(t *testing.T) {
	base := t.TempDir()
	store := storage.NewAtBaseDir(base)
	setSvc := settings.NewService(store)
	installRoot := filepath.Join(base, "apps")
	archiveRoot := filepath.Join(base, "archives")
	if err := setSvc.SaveInstallPath(installRoot); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.SaveArchivePath(archiveRoot); err != nil {
		t.Fatal(err)
	}
	swSvc := NewService(setSvc)

	v1Zip := filepath.Join(base, "tool-1.0.zip")
	makeTestZip(t, v1Zip, map[string]string{
		"tool-1.0/tool.exe":   "v1-binary",
		"tool-1.0/config.ini": "theme=default",
	})

	res1 := swSvc.InstallFromPackageArtifacts(PackageInstallRequest{
		SoftwareName:           "MyTool",
		PreferredExecutableRel: "tool.exe",
		Artifacts: []PackageInstallArtifact{{
			LocalPath:        v1Zip,
			OriginalFilename: "tool-1.0.zip",
			Packer:           "zip",
		}},
		RetainArchive:    true,
		PortableData:     true,
		PersistPaths:     []string{"config.ini", "Data"},
		FirstInstall:     []FirstInstallRule{{Path: "Data", Kind: "dir"}, {Path: "portable.txt", Kind: "file"}},
		CatalogSourceID:  "demo-src",
		CatalogPackageID: "mytool",
		CatalogVersion:   "1.0.0",
	})
	if res1.Type != AddSuccess {
		t.Fatalf("v1 install failed: type=%v err=%v", res1.Type, res1.Err)
	}

	managed, err := swSvc.LoadManagedSoftware()
	if err != nil || len(managed) != 1 {
		t.Fatalf("expected 1 managed software, got %d err=%v", len(managed), err)
	}
	sw := managed[0]
	if sw.CatalogSourceID != "demo-src" || sw.CatalogPackageID != "mytool" || sw.CatalogVersion != "1.0.0" {
		t.Fatalf("unexpected catalog metadata: %+v", sw)
	}
	if sw.ArchivePath == "" || !fileExists(sw.ArchivePath) {
		t.Fatalf("expected retained archive at %q", sw.ArchivePath)
	}
	if !fileExists(filepath.Join(sw.InstallPath, "portable.txt")) {
		t.Fatalf("expected firstInstall portable.txt created")
	}

	// 模拟用户修改配置并在 Data/ 写入个人数据
	if err := os.WriteFile(filepath.Join(sw.InstallPath, "config.ini"), []byte("theme=dark-user"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sw.InstallPath, "Data", "notes.txt"), []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 升级到 v2（含新版默认 config.ini），且测试关闭归档留存
	v2Zip := filepath.Join(base, "tool-2.0.zip")
	makeTestZip(t, v2Zip, map[string]string{
		"tool-2.0/tool.exe":   "v2-binary",
		"tool-2.0/config.ini": "theme=v2-default",
		"tool-2.0/readme.txt": "new in v2",
	})

	res2 := swSvc.InstallFromPackageArtifacts(PackageInstallRequest{
		SoftwareName:           "MyTool",
		PreferredExecutableRel: "tool.exe",
		Artifacts: []PackageInstallArtifact{{
			LocalPath:        v2Zip,
			OriginalFilename: "tool-2.0.zip",
			Packer:           "zip",
		}},
		AllowOverride:    true,
		ReplaceTarget:    &sw,
		RetainArchive:    false,
		PersistPaths:     []string{"config.ini", "Data"},
		CatalogSourceID:  "demo-src",
		CatalogPackageID: "mytool",
		CatalogVersion:   "2.0.0",
	})
	if res2.Type != AddSuccess {
		t.Fatalf("v2 upgrade failed: type=%v err=%v", res2.Type, res2.Err)
	}

	managed2, err := swSvc.LoadManagedSoftware()
	if err != nil || len(managed2) != 1 {
		t.Fatalf("expected 1 managed software after upgrade, got %d err=%v", len(managed2), err)
	}
	sw2 := managed2[0]
	if sw2.CatalogVersion != "2.0.0" || !sw2.PortableData {
		t.Fatalf("expected upgraded catalog version and preserved portableData, got %+v", sw2)
	}
	if bin, _ := os.ReadFile(filepath.Join(sw2.InstallPath, "tool.exe")); string(bin) != "v2-binary" {
		t.Fatalf("expected upgraded binary, got %q", string(bin))
	}
	if cfg, _ := os.ReadFile(filepath.Join(sw2.InstallPath, "config.ini")); string(cfg) != "theme=dark-user" {
		t.Fatalf("expected user config.ini preserved across upgrade, got %q", string(cfg))
	}
	if notes, _ := os.ReadFile(filepath.Join(sw2.InstallPath, "Data", "notes.txt")); string(notes) != "precious" {
		t.Fatalf("expected user Data/notes.txt preserved across upgrade, got %q", string(notes))
	}
}
