package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"carrydock/internal/catalog"
	"carrydock/internal/i18n"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/storage"
	"carrydock/internal/updater"
	"github.com/egoist/mygo/ui"
)

func buildCatalogTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pkg.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCatalogViewNavigationAndDropImport(t *testing.T) {
	zipBytes := buildCatalogTestZip(t, map[string]string{
		"demo/demo.exe":   "bin-v1",
		"demo/config.ini": "k=v",
	})
	sum := sha256.Sum256(zipBytes)
	zipHash := "sha256:" + hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	installDir := filepath.Join(tmp, "apps")
	archiveDir := filepath.Join(tmp, "archives")
	_ = setSvc.SaveInstallPath(installDir)
	_ = setSvc.SaveArchivePath(archiveDir)
	_ = setSvc.SaveCatalogEnabled(true)

	swSvc := software.NewService(setSvc)
	updSvc := updater.NewService()
	a := New(setSvc, swSvc, updSvc, nil)
	a.catalogSvc.SetHTTPClient(srv.Client())
	t.Cleanup(a.WaitBackground)

	tt := ui.NewTester(a.View, 1080, 700)
	tt.Frame()

	// 1. 点击侧边栏「软件库」进入空态引导页
	if err := tt.Click("软件库"); err != nil {
		t.Fatalf("click Catalog nav failed: %v", err)
	}
	a.WaitBackground()
	tt.Frame()
	if a.page.Peek() != pageCatalog {
		t.Fatalf("expected pageCatalog, got %v", a.page.Peek())
	}
	if !tt.HasText("尚未启用任何软件库源") {
		t.Fatalf("expected catalog empty state prompt, got texts: %q", tt.Texts())
	}

	// 2. 拖入 CarryDock 原生 .cdpkg.json，自动拉起详情弹窗并点击下载安装
	cdpkgPath := filepath.Join(tmp, "demo.cdpkg.json")
	cdpkgRaw := `{
		"schemaVersion": 1,
		"id": "demo-app",
		"name": "DemoApp",
		"version": "1.0.0",
		"summary": "Portable demo utility",
		"artifacts": {
			"any": {"files": [{"url": "` + srv.URL + `/demo.zip", "hash": "` + zipHash + `"}]}
		},
		"executables": {"main": "demo.exe"},
		"persist": [{"path": "config.ini", "type": "file"}]
	}`
	if err := os.WriteFile(cdpkgPath, []byte(cdpkgRaw), 0o644); err != nil {
		t.Fatal(err)
	}

	a.handleDroppedPaths([]string{cdpkgPath})
	a.WaitBackground()
	tt.Frame()
	if !a.catalogDetailModalOpen.Peek() {
		t.Fatalf("expected catalog detail modal opened for .cdpkg.json")
	}
	if !tt.HasText("DemoApp") || !tt.HasText("已配置完整性哈希校验") {
		t.Fatalf("expected DemoApp detail and hash badge, got texts: %q", tt.Texts())
	}

	// 点击下载并安装
	a.startCatalogInstall(false)
	a.WaitBackground()
	tt.Frame()

	managed, err := swSvc.LoadManagedSoftware()
	if err != nil || len(managed) != 1 || managed[0].CatalogPackageID != "demo-app" {
		t.Fatalf("expected DemoApp installed and managed, got %+v err=%v", managed, err)
	}

	// 3. 拖入含脚本的 Scoop .json，确认安全拦截提示展示
	scoopPath := filepath.Join(tmp, "scripted.json")
	scoopRaw := `{
		"version": "2.0.0",
		"description": "Scoop app with post_install",
		"url": "` + srv.URL + `/demo.zip",
		"bin": "demo.exe",
		"post_install": ["Write-Host 'blocked'"]
	}`
	if err := os.WriteFile(scoopPath, []byte(scoopRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	a.handleDroppedPaths([]string{scoopPath})
	a.WaitBackground()
	tt.Frame()
	if !a.catalogDetailModalOpen.Peek() || !tt.HasText("检测到 Scoop 脚本") {
		t.Fatalf("expected Scoop script warning in detail modal, got texts: %q", tt.Texts())
	}
	a.catalogDetailModalOpen.Set(false)
	tt.Frame()

	// 4. 拖入 .sps 文件，确认解析 UpdateNoCopyFiles 并在弹窗展示
	spsPath := filepath.Join(tmp, "sample.sps")
	spsRaw := `<SPS>
		<Name>SPS Utility</Name>
		<Version>3.1</Version>
		<DownloadUrl>` + srv.URL + `/demo.zip</DownloadUrl>
		<PackerFormat>ZIP</PackerFormat>
		<MainExeNames>demo.exe</MainExeNames>
		<UpdateNoCopyFiles>settings.ini</UpdateNoCopyFiles>
	</SPS>`
	if err := os.WriteFile(spsPath, []byte(spsRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	a.handleDroppedPaths([]string{spsPath})
	a.WaitBackground()
	tt.Frame()
	if !a.catalogDetailModalOpen.Peek() || !tt.HasText("SPS Utility") || !tt.HasText("settings.ini") {
		t.Fatalf("expected SPS detail with persist settings.ini, got texts: %q", tt.Texts())
	}
	a.catalogDetailModalOpen.Set(false)
	tt.Frame()

	// 5. 添加本地原生源并同步，验证列表中出现已安装标记
	localRepoDir := filepath.Join(tmp, "local-repo")
	if err := os.MkdirAll(localRepoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localRepoDir, "demo.cdpkg.json"), []byte(cdpkgRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
		Name:     "Local Repo",
		Kind:     catalog.SourceKindNative,
		Location: localRepoDir,
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.catalogSvc.SyncSource(context.Background(), src.ID); err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	a.WaitBackground()
	tt.Frame()
	if !tt.HasText("DemoApp") || !tt.HasText("已安装") {
		t.Fatalf("expected synced catalog item DemoApp with Installed badge, got texts: %q", tt.Texts())
	}
}

func TestCatalogModalsStayWithinPanelBounds(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewService()
	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)

	tt := ui.NewTester(a.View, 1020, 680)
	tt.Frame()

	findDialogRect := func() ui.Rect {
		t.Helper()
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleDialog && info.Bounds.W > 0 {
				return info.Bounds
			}
		}
		t.Fatalf("no active dialog found in access tree")
		return ui.Rect{}
	}

	assertContained := func(childLabels ...string) {
		t.Helper()
		pRect := findDialogRect()
		if pRect.W > 710 || pRect.W < 360 {
			t.Fatalf("unexpected dialog panel width: %.1f (rect=%+v)", pRect.W, pRect)
		}
		pRight := pRect.X + pRect.W
		for _, label := range childLabels {
			cRect, ok := tt.Find(label)
			if !ok {
				t.Fatalf("child %q not found inside dialog", label)
			}
			cRight := cRect.X + cRect.W
			if cRect.X < pRect.X-1 || cRight > pRight+1 {
				t.Fatalf("child %q overflows dialog horizontally: child=[%.1f, %.1f], dialog=[%.1f, %.1f]",
					label, cRect.X, cRight, pRect.X, pRight)
			}
		}
	}

	// 1. 验证「管理软件库源」弹窗内全部控件严格位于面板白框内部
	a.reloadCatalog()
	a.WaitBackground()
	a.catalogSourcesModalOpen.Set(true)
	a.bumpModal()
	tt.Frame()
	assertContained(
		"管理软件库源",
		"浏览",
		"添加并同步",
		"关闭",
	)
	a.catalogSourcesModalOpen.Set(false)
	tt.Frame()

	// 2. 验证「软件包详情」弹窗（含超长 PowerShell 脚本和长 URL）所有子项不向右溢出
	a.openCatalogPackageDetail("scoop-main", "Scoop Main", catalog.PackageManifest{
		SchemaVersion: 1,
		ID:            "everything-cli",
		Name:          "everything-cli",
		Version:       "1.1.1.40",
		Description:   "Command line interface to Everything (also known as ES).",
		Homepage:      "https://www.voidtools.com/support/everything/command_line_interface/",
		Artifacts: map[string]catalog.ArtifactGroup{
			"amd64": {Files: []catalog.ArtifactFile{{
				URL:  "https://github.com/voidtools/ES/releases/download/1.1.1.40/ES-1.1.1.40.x64.zip",
				Hash: "sha256:0123456789abcdef",
			}}},
		},
		Persist: []catalog.PersistRule{{Path: "es.ini", Type: "file"}},
		Compat: &catalog.CompatReport{
			OriginFormat: catalog.SourceKindScoop,
			Status:       catalog.CompatStatusPartial,
			Warnings:     []string{"该 Scoop 清单包含 PowerShell 安装脚本；出于安全考虑 CarryDock 不会自动执行，请参考下方脚本摘要与说明。"},
			SkippedScripts: []catalog.SkippedScript{{
				Phase:  "pre_install",
				Script: "$manifest.persist | ForEach-Object { if (-not (Test-Path \"$persist_dir\\$_\")) { New-Item \"$dir\\$_\" -ItemType file | Out-Null } }",
			}},
		},
	}, nil)
	tt.Frame()
	assertContained(
		"everything-cli",
		"导出 .cdpkg.json",
		"关闭",
		"下载并安装",
		"https://github.com/voidtools/ES/releases/download/1.1.1.40/ES-1.1.1.40.x64.zip",
		"检测到 Scoop 脚本（已安全拦截，不会自动执行）",
	)
	a.catalogDetailModalOpen.Set(false)
	tt.Frame()

	// 3. 验证手工拖入纳管按名称匹配（无 CatalogVersion）时，列表行与详情弹窗均明确提示写入版本元数据且不溢出
	manualRepoDir := filepath.Join(tmp, "manual-repo")
	if err := os.MkdirAll(manualRepoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manualManifest := `{
		"schemaVersion": 1,
		"id": "manual-app",
		"name": "ManualApp",
		"version": "1.4.1.1028",
		"summary": "Manually added app",
		"artifacts": {"any": {"files": [{"url": "https://example.com/manual.zip", "hash": "sha256:0123456789abcdef"}]}}
	}`
	if err := os.WriteFile(filepath.Join(manualRepoDir, "manual.cdpkg.json"), []byte(manualManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	// 通过真正的手工压缩包纳管一个名为 ManualApp 的软件（不带软件库版本元数据）
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	manualZipPath := filepath.Join(tmp, "ManualApp.zip")
	if err := os.WriteFile(manualZipPath, buildCatalogTestZip(t, map[string]string{
		"ManualApp/manual.exe": "bin",
	}), 0o644); err != nil {
		t.Fatal(err)
	}
	if addRes := swSvc.AddSoftwareFromFile(manualZipPath); addRes.Type != software.AddSuccess {
		t.Fatalf("AddSoftwareFromFile(ManualApp.zip) failed: type=%v err=%v", addRes.Type, addRes.Err)
	}
	src, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
		Name:     "Manual Repo",
		Kind:     catalog.SourceKindNative,
		Location: manualRepoDir,
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.catalogSvc.SyncSource(context.Background(), src.ID); err != nil {
		t.Fatal(err)
	}
	a.page.Set(pageCatalog)
	a.reloadCatalog()
	a.WaitBackground()
	tt.Frame()

	if !tt.HasText("已安装（未记录版本）") {
		t.Fatalf("expected untracked version badge in catalog list, got texts: %q", tt.Texts())
	}

	// 打开详情弹窗确认完整提示框与边界约束
	a.openCatalogItemDetail(a.catalogItems[0])
	a.WaitBackground()
	tt.Frame()
	assertContained(
		"ManualApp",
		"已安装（未记录版本）",
		"已安装但未记录软件库版本元数据",
		"原地升级（保护数据）",
	)
}

func TestCatalogDetailRaceExternalAndSyncAdd(t *testing.T) {
	releaseSlow := make(chan struct{})
	slowStarted := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.json":
			_, _ = w.Write([]byte(`{
				"schemaVersion": 1,
				"id": "remote",
				"name": "Remote",
				"packages": [
					{"id": "slow", "name": "SlowApp", "manifest": "slow.cdpkg.json"},
					{"id": "fast", "name": "FastApp", "manifest": "fast.cdpkg.json"}
				]
			}`))
		case "/slow.cdpkg.json":
			close(slowStarted)
			select {
			case <-releaseSlow:
			case <-r.Context().Done():
				return
			}
			_, _ = w.Write([]byte(`{"schemaVersion":1,"id":"slow","name":"SlowApp","artifacts":{"any":{"files":[{"url":"https://example.com/slow.zip"}]}}}`))
		case "/fast.cdpkg.json":
			_, _ = w.Write([]byte(`{"schemaVersion":1,"id":"fast","name":"FastApp","artifacts":{"any":{"files":[{"url":"https://example.com/fast.zip"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	_ = setSvc.SaveCatalogEnabled(true)
	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	a.catalogSvc.SetHTTPClient(srv.Client())
	t.Cleanup(a.WaitBackground)

	tt := ui.NewTester(a.View, 1020, 680)
	tt.Frame()

	// 1. 外部快捷方式不应被 openCatalogPackageDetail 误判为已安装
	a.managed = []model.Software{{Name: "ExtApp", IsExternal: true}}
	a.openCatalogPackageDetail("s1", "Src", catalog.PackageManifest{
		SchemaVersion: 1,
		ID:            "ext-app",
		Name:          "ExtApp",
		Artifacts:     map[string]catalog.ArtifactGroup{"any": {Files: []catalog.ArtifactFile{{URL: "https://example.com/ext.zip"}}}},
	}, nil)
	if a.catalogDetailInstalled != nil {
		t.Fatalf("expected external shortcut ignored in detail modal, got %+v", a.catalogDetailInstalled)
	}
	a.catalogDetailModalOpen.Set(false)
	tt.Frame()

	// 2. 快速切换远程条目时，后返回的旧请求不能覆盖当前弹窗
	src, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
		Name:     "Remote",
		Kind:     catalog.SourceKindNative,
		Location: srv.URL + "/catalog.json",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.catalogSvc.SyncSource(context.Background(), src.ID); err != nil {
		t.Fatal(err)
	}
	a.openCatalogItemDetail(catalog.CatalogListItem{
		SourceID: src.ID,
		Entry:    catalog.CatalogEntry{ID: "slow", Name: "SlowApp", Manifest: "slow.cdpkg.json"},
	})
	<-slowStarted
	a.openCatalogItemDetail(catalog.CatalogListItem{
		SourceID: src.ID,
		Entry:    catalog.CatalogEntry{ID: "fast", Name: "FastApp", Manifest: "fast.cdpkg.json"},
	})
	close(releaseSlow)
	a.WaitBackground()
	tt.Frame()
	if a.catalogDetailPkg == nil || a.catalogDetailPkg.ID != "fast" {
		t.Fatalf("expected fast package in detail modal after race, got %+v", a.catalogDetailPkg)
	}

	// 3. 正在同步其他源时新增自定义源，应立即刷新 catalogSources 列表
	a.catalogSyncing = true
	a.catalogNewSourceKind.Set(catalog.SourceKindNative)
	a.catalogNewSourceName.Set("AddedWhileSyncing")
	a.catalogNewSourceLoc.Set(srv.URL + "/catalog.json")
	a.addCustomCatalogSource()
	a.WaitBackground()
	tt.Frame()
	found := false
	for _, s := range a.catalogSources {
		if s.Name == "AddedWhileSyncing" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected newly added source visible while catalogSyncing=true, got %+v", a.catalogSources)
	}
}

func TestCatalogQueueUpdateAllAndSearchIndexAndFormatBytes(t *testing.T) {
	if got := formatBytes(1536 * 1024); got != "1.5 MB" {
		t.Fatalf("formatBytes got %q", got)
	}
	tr := i18n.Strings{
		CatalogInstallingFmt:   "正在下载 (%d/%d) %s",
		CatalogInstallingStage: "正在解压并安装...",
	}
	st := formatCatalogProgressStatus(tr, catalog.InstallProgress{
		Stage:           catalog.StageDownloading,
		FileIndex:       1,
		FileCount:       2,
		FileName:        "app.zip",
		BytesDownloaded: 512 * 1024,
		BytesTotal:      1024 * 1024,
	}, 256*1024)
	if !strings.Contains(st, "50%") || !strings.Contains(st, "KB/s") {
		t.Fatalf("expected percent and speed in status, got %q", st)
	}
	if inst := formatCatalogProgressStatus(tr, catalog.InstallProgress{Stage: catalog.StageInstalling}, 0); inst != tr.CatalogInstallingStage {
		t.Fatalf("expected installing stage label, got %q", inst)
	}

	zipBytes := buildCatalogTestZip(t, map[string]string{"app.exe": "bin-v2"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	_ = setSvc.SaveCatalogEnabled(true)
	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	a.catalogSvc.SetHTTPClient(srv.Client())
	t.Cleanup(a.WaitBackground)

	tt := ui.NewTester(a.View, 1020, 680)
	tt.Frame()

	pkgA := catalog.PackageManifest{
		SchemaVersion: 1, ID: "app-a", Name: "AppA", Version: "1.0.0",
		Artifacts: map[string]catalog.ArtifactGroup{"any": {Files: []catalog.ArtifactFile{{URL: srv.URL + "/a.zip"}}}},
	}
	pkgB := catalog.PackageManifest{
		SchemaVersion: 1, ID: "app-b", Name: "AppB", Version: "1.0.0",
		Artifacts: map[string]catalog.ArtifactGroup{"any": {Files: []catalog.ArtifactFile{{URL: srv.URL + "/b.zip"}}}},
	}
	a.catalogSvc.InstallPackage(context.Background(), pkgA, catalog.InstallOptions{SourceID: "s1"}, nil)
	a.catalogSvc.InstallPackage(context.Background(), pkgB, catalog.InstallOptions{SourceID: "s1"}, nil)
	managed, _ := swSvc.LoadManagedSoftware()

	pkgAV2 := pkgA
	pkgAV2.Version = "2.0.0"
	pkgBV2 := pkgB
	pkgBV2.Version = "2.0.0"
	a.setCatalogItems([]catalog.CatalogListItem{
		{SourceID: "s1", Entry: pkgAV2.ToCatalogEntry(true), Installed: &managed[0], InstalledVersion: "1.0.0", UpdateAvailable: true},
		{SourceID: "s1", Entry: pkgBV2.ToCatalogEntry(true), Installed: &managed[1], InstalledVersion: "1.0.0", UpdateAvailable: true},
	})

	// 预构建小写索引过滤
	if got := a.filteredCatalogItems("APPA"); len(got) != 1 || got[0].Entry.ID != "app-a" {
		t.Fatalf("expected filteredCatalogItems match AppA, got %+v", got)
	}

	// 一键全部更新（串行队列每次完成会经 a.update -> tt.Frame 启动下一项，需循环等待队列清空）
	a.enqueueCatalogUpdates()
	for i := 0; i < 20 && (a.catalogInstalling || len(a.catalogQueue) > 0); i++ {
		a.WaitBackground()
		tt.Frame()
	}
	a.WaitBackground()
	tt.Frame()

	after, _ := swSvc.LoadManagedSoftware()
	for _, sw := range after {
		if sw.CatalogVersion != "2.0.0" {
			t.Fatalf("expected %s upgraded to 2.0.0, got %+v", sw.Name, sw)
		}
	}
}

func TestCatalogMultiSourceDedupeRelevanceSortQueuePauseAndBind(t *testing.T) {
	zipMultiExe := buildCatalogTestZip(t, map[string]string{
		"tool-a.exe": "bin-a",
		"tool-b.exe": "bin-b",
	})
	zipSingle := buildCatalogTestZip(t, map[string]string{
		"solo.exe": "bin-solo",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/multi.zip":
			_, _ = w.Write(zipMultiExe)
		case "/solo.zip":
			_, _ = w.Write(zipSingle)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	_ = setSvc.SaveCatalogEnabled(true)
	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	a.catalogSvc.SetHTTPClient(srv.Client())
	t.Cleanup(a.WaitBackground)

	tt := ui.NewTester(a.View, 1020, 680)
	tt.Frame()

	// 1. 多源同一软件更新去重：优先选择已绑定源 s-bound
	swInst := model.Software{ID: "sw-1", Name: "Git", InstallPath: filepath.Join(tmp, "apps", "Git"), CatalogSourceID: "s-bound", CatalogPackageID: "git", CatalogVersion: "2.40.0"}
	a.setCatalogItems([]catalog.CatalogListItem{
		{SourceID: "s-other", SourceName: "Other", Entry: catalog.CatalogEntry{ID: "git", Name: "Git", Version: "2.45.0", Summary: "Version control", Categories: []string{"Dev"}}, Installed: &swInst, InstalledVersion: "2.40.0", UpdateAvailable: true},
		{SourceID: "s-bound", SourceName: "Bound", Entry: catalog.CatalogEntry{ID: "git", Name: "Git", Version: "2.44.0", Summary: "Distributed VCS", Categories: []string{"Dev"}}, Installed: &swInst, InstalledVersion: "2.40.0", UpdateAvailable: true},
		{SourceID: "s-bound", SourceName: "Bound", Entry: catalog.CatalogEntry{ID: "a-git-gui", Name: "A Git GUI", Version: "1.0.0", Summary: "Lightweight PDF and Git viewer", Categories: []string{"Utility"}}},
	})
	if cnt := a.catalogUpdateCount(); cnt != 1 {
		t.Fatalf("expected deduplicated catalogUpdateCount=1, got %d", cnt)
	}
	deduped := dedupeUpdatableCatalogItems(a.catalogItems, "")
	if len(deduped) != 1 || deduped[0].SourceID != "s-bound" {
		t.Fatalf("expected bound source preferred in dedupe, got %+v", deduped)
	}

	// 2. 多词分词搜索 + 相关性排序（精确匹配 "git" 应排在字母靠前的 "A Git GUI" 前面）
	gotGit := a.filteredCatalogItems("git")
	if len(gotGit) != 3 || gotGit[0].Entry.ID != "git" {
		t.Fatalf("expected exact ID/name match 'git' ranked first, got %+v", gotGit)
	}
	gotMulti := a.filteredCatalogItems("pdf viewer")
	if len(gotMulti) != 1 || gotMulti[0].Entry.ID != "a-git-gui" {
		t.Fatalf("expected multi-token AND match for 'pdf viewer', got %+v", gotMulti)
	}

	// 分类筛选
	a.catalogCategoryFilter = "Utility"
	gotCat := a.filteredCatalogItems("")
	if len(gotCat) != 1 || gotCat[0].Entry.ID != "a-git-gui" {
		t.Fatalf("expected category filter Utility to return 1 item, got %+v", gotCat)
	}
	a.catalogCategoryFilter = ""

	// 3. 队列遇到 AddNeedsSelection 暂停，不覆盖弹窗；完成主程序选择后自动续跑下一项
	pkgMulti := catalog.PackageManifest{
		SchemaVersion: 1, ID: "multi-tool", Name: "MultiTool", Version: "1.0.0",
		Artifacts: map[string]catalog.ArtifactGroup{"any": {Files: []catalog.ArtifactFile{{URL: srv.URL + "/multi.zip"}}}},
	}
	pkgSolo := catalog.PackageManifest{
		SchemaVersion: 1, ID: "solo-tool", Name: "SoloTool", Version: "1.0.0",
		Artifacts: map[string]catalog.ArtifactGroup{"any": {Files: []catalog.ArtifactFile{{URL: srv.URL + "/solo.zip"}}}},
	}
	a.enqueueCatalogItem(catalogQueueItem{SourceID: "s1", Entry: pkgMulti.ToCatalogEntry(true), Pkg: &pkgMulti})
	a.enqueueCatalogItem(catalogQueueItem{SourceID: "s1", Entry: pkgSolo.ToCatalogEntry(true), Pkg: &pkgSolo})
	a.WaitBackground()
	tt.Frame()

	if !a.selectExeOpen.Peek() || !a.catalogQueuePaused {
		t.Fatalf("expected queue paused on AddNeedsSelection, selectExeOpen=%v paused=%v", a.selectExeOpen.Peek(), a.catalogQueuePaused)
	}
	if len(a.catalogQueue) != 1 {
		t.Fatalf("expected second queue item still waiting while paused, got len=%d", len(a.catalogQueue))
	}

	// 完成主程序选择并恢复队列，验证第二项 SoloTool 自动安装完成
	pending := a.selectExePending
	a.selectExePending = nil
	if err := swSvc.CompleteSoftwareAddition(*pending, pending.ExecutablePaths[0]); err != nil {
		t.Fatalf("CompleteSoftwareAddition failed: %v", err)
	}
	a.selectExeOpen.Set(false)
	a.resumeCatalogQueueIfPaused()
	for i := 0; i < 15 && (a.catalogInstalling || len(a.catalogQueue) > 0); i++ {
		a.WaitBackground()
		tt.Frame()
	}
	a.WaitBackground()
	tt.Frame()

	managed, _ := swSvc.LoadManagedSoftware()
	if len(managed) != 2 {
		t.Fatalf("expected both MultiTool and SoloTool installed after queue resume, got %d: %+v", len(managed), managed)
	}

	// 4. 验证手工纳管软件一键绑定软件库版本元数据 + 编辑自定义源
	if err := swSvc.BindCatalogMetadata(managed[0].ID, "s-custom", "multi-tool", "1.0.0"); err != nil {
		t.Fatalf("BindCatalogMetadata failed: %v", err)
	}
	reloaded, _ := swSvc.LoadManagedSoftware()
	if reloaded[0].CatalogSourceID != "s-custom" || reloaded[0].CatalogVersion != "1.0.0" {
		t.Fatalf("expected bound catalog metadata persisted, got %+v", reloaded[0])
	}

	srcSaved, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
		ID:       "my-src",
		Name:     "Old Name",
		Kind:     catalog.SourceKindNative,
		Location: "https://example.com/old.json",
		ETag:     `"old-etag"`,
		Enabled:  false,
	})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
		ID:       srcSaved.ID,
		Name:     "New Name",
		Kind:     catalog.SourceKindNative,
		Location: "https://example.com/new.json",
		Enabled:  false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited.ID != srcSaved.ID || edited.Name != "New Name" || edited.ETag != "" {
		t.Fatalf("expected edited source keep ID and clear ETag on location change, got %+v", edited)
	}
}

func TestCatalogBundleDropAndStandaloneUpdateFlow(t *testing.T) {
	zipV1 := buildCatalogTestZip(t, map[string]string{"app.exe": "v1"})
	zipV2 := buildCatalogTestZip(t, map[string]string{"app.exe": "v2"})

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/urlapp/releases/latest":
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v2.0.0",
				"assets": [{"name": "urlapp-win64.zip", "browser_download_url": "%s/v2.zip"}]
			}`, srv.URL)
		case "/v1.zip":
			_, _ = w.Write(zipV1)
		case "/v2.zip":
			_, _ = w.Write(zipV2)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	_ = setSvc.SaveCatalogEnabled(true)
	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	a.catalogSvc.SetHTTPClient(srv.Client())
	a.catalogSvc.SetGitHubAPIBase(srv.URL)
	t.Cleanup(a.WaitBackground)

	tt := ui.NewTester(a.View, 1020, 680)
	tt.Frame()

	// 1. 通过拖入本地 .cdpkg.json 导入并安装 v1（独立导入写入 standalone 缓存）
	pkgPath := filepath.Join(tmp, "url-app.cdpkg.json")
	pkgRaw := fmt.Sprintf(`{
		"schemaVersion": 1,
		"id": "url-app",
		"name": "URLApp",
		"version": "1.0.0",
		"artifacts": {"any": {"files": [{"url": "%s/v1.zip"}]}},
		"update": {"githubRelease": "acme/urlapp", "assetPattern": "*win*.zip"}
	}`, srv.URL)
	if err := os.WriteFile(pkgPath, []byte(pkgRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	a.handleDroppedPaths([]string{pkgPath})
	a.WaitBackground()
	tt.Frame()
	if !a.catalogDetailModalOpen.Peek() || a.catalogDetailPkg == nil || a.catalogDetailPkg.ID != "url-app" {
		t.Fatalf("expected dropped package open in detail modal, open=%v pkg=%+v", a.catalogDetailModalOpen.Peek(), a.catalogDetailPkg)
	}

	// 安装 v1（独立导入，写入 standalone 缓存）
	a.startCatalogInstall(false)
	for i := 0; i < 15 && (a.catalogInstalling || len(a.catalogQueue) > 0); i++ {
		a.WaitBackground()
		tt.Frame()
	}
	a.WaitBackground()
	tt.Frame()

	// 2. 触发「探测单包更新」应检测到 v2.0.0 并自动排队升级
	a.checkStandaloneCatalogUpdates()
	for i := 0; i < 20 && (a.catalogStandaloneChecking || a.catalogInstalling || len(a.catalogQueue) > 0); i++ {
		a.WaitBackground()
		tt.Frame()
	}
	a.WaitBackground()
	tt.Frame()
	managed, _ := swSvc.LoadManagedSoftware()
	if len(managed) != 1 || managed[0].CatalogVersion != "2.0.0" {
		t.Fatalf("expected standalone update to upgrade URLApp to 2.0.0, got %+v", managed)
	}

	// 3. 拖入 .cdbundle.json 应弹出装机清单恢复确认弹窗
	bundlePath := filepath.Join(tmp, "restore.cdbundle.json")
	bundleRaw := fmt.Sprintf(`{
		"schemaVersion": 1,
		"kind": "carrydock-bundle",
		"packages": [
			{"packageId": "url-app", "name": "URLApp", "version": "2.0.0"},
			{"packageId": "extra-app", "name": "ExtraApp", "version": "1.0.0", "manifest": {
				"schemaVersion": 1, "id": "extra-app", "name": "ExtraApp", "version": "1.0.0",
				"artifacts": {"any": {"files": [{"url": "%s/v1.zip"}]}}
			}}
		]
	}`, srv.URL)
	if err := os.WriteFile(bundlePath, []byte(bundleRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	a.handleDroppedPaths([]string{bundlePath})
	a.WaitBackground()
	tt.Frame()
	if !a.catalogBundleModalOpen.Peek() || a.catalogBundlePending == nil {
		t.Fatalf("expected bundle restore modal opened on drop")
	}

	// 执行恢复：跳过已安装的 URLApp，安装缺失的 ExtraApp
	a.executeCatalogBundleRestore()
	for i := 0; i < 20 && (a.catalogBundleBusy || a.catalogInstalling || len(a.catalogQueue) > 0); i++ {
		a.WaitBackground()
		tt.Frame()
	}
	a.WaitBackground()
	tt.Frame()
	after, _ := swSvc.LoadManagedSoftware()
	if len(after) != 2 {
		t.Fatalf("expected ExtraApp restored alongside URLApp (total 2), got %d: %+v", len(after), after)
	}
}

func TestCatalogCategoryChipsSizeSortAndDetailProbe(t *testing.T) {
	probePayload := buildCatalogTestZip(t, map[string]string{"probe/probe.exe": strings.Repeat("x", 4096)})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/probe.zip":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(probePayload)))
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write(probePayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	_ = setSvc.SaveCatalogEnabled(true)
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewService()
	a := New(setSvc, swSvc, updSvc, nil)
	a.catalogSvc.SetHTTPClient(srv.Client())
	t.Cleanup(a.WaitBackground)

	probePkg := catalog.PackageManifest{
		SchemaVersion: 1,
		ID:            "probe-tool",
		Name:          "ProbeTool",
		Version:       "1.0.0",
		Categories:    []string{catalog.CategoryNetwork},
		Artifacts: map[string]catalog.ArtifactGroup{
			"any": {Files: []catalog.ArtifactFile{{URL: srv.URL + "/probe.zip"}}},
		},
	}

	a.catalogSources = []catalog.SourceConfig{{ID: "s1", Name: "Main", Kind: catalog.SourceKindNative, Enabled: true}}
	a.setCatalogItems([]catalog.CatalogListItem{
		{
			SourceID:   "s1",
			SourceName: "Main",
			Entry:      catalog.CatalogEntry{ID: "git", Name: "Git", Version: "2.47", Categories: []string{catalog.CategoryDevelopment}, Size: 50 * 1024 * 1024},
			Size:       50 * 1024 * 1024,
		},
		{
			SourceID:   "s1",
			SourceName: "Main",
			Entry:      catalog.CatalogEntry{ID: "7zip", Name: "7-Zip", Version: "24.08", Categories: []string{catalog.CategoryArchive}, Size: 2 * 1024 * 1024},
			Size:       2 * 1024 * 1024,
		},
		{
			SourceID:   "s1",
			SourceName: "Main",
			Entry:      probePkg.ToCatalogEntry(true),
			Size:       0,
		},
		{
			SourceID:   "s1",
			SourceName: "Main",
			Entry:      catalog.CatalogEntry{ID: "plain", Name: "PlainApp", Version: "1.0"},
			Size:       0,
		},
	})
	a.page.Set(pageCatalog)
	a.bumpCatalog()

	tt := ui.NewTester(a.View, 1100, 720)
	tt.Frame()

	// 1. 验证分类快捷胶囊栏渲染出本地化分类名与未分类选项
	if !tt.HasText("全部分类") || !tt.HasText("开发工具") || !tt.HasText("压缩备份") || !tt.HasText("未分类") {
		t.Fatalf("expected localized category chips, got texts: %q", tt.Texts())
	}
	// 验证列表行中已知体积显示
	if !tt.HasText("50.0 MB") || !tt.HasText("2.0 MB") {
		t.Fatalf("expected size badges in catalog list, got texts: %q", tt.Texts())
	}

	// 2. 验证分类筛选（普通分类 & 未分类）以及中文分类名搜索
	a.catalogCategoryFilter = catalog.CategoryDevelopment
	if got := a.filteredCatalogItems(""); len(got) != 1 || got[0].Entry.ID != "git" {
		t.Fatalf("expected only git under Development, got %+v", got)
	}
	a.catalogCategoryFilter = catalogCategoryUncategorized
	if got := a.filteredCatalogItems(""); len(got) != 1 || got[0].Entry.ID != "plain" {
		t.Fatalf("expected only plain under uncategorized, got %+v", got)
	}
	a.catalogCategoryFilter = ""
	if got := a.filteredCatalogItems("开发工具"); len(got) != 1 || got[0].Entry.ID != "git" {
		t.Fatalf("expected searching localized Chinese category to match git, got %+v", got)
	}

	// 3. 验证按大小降序与升序排序（未知体积始终排在末尾）
	a.catalogSort = catalogSortSizeDesc
	desc := a.filteredCatalogItems("")
	if len(desc) != 4 || desc[0].Entry.ID != "git" || desc[1].Entry.ID != "7zip" || desc[2].Size != 0 || desc[3].Size != 0 {
		t.Fatalf("unexpected size desc order: %+v", desc)
	}
	a.catalogSort = catalogSortSizeAsc
	asc := a.filteredCatalogItems("")
	if len(asc) != 4 || asc[0].Entry.ID != "7zip" || asc[1].Entry.ID != "git" || asc[2].Size != 0 || asc[3].Size != 0 {
		t.Fatalf("unexpected size asc order: %+v", asc)
	}

	// 4. 打开体积未知的 ProbeTool 详情弹窗，自动后台 HEAD 探测并回填详情与列表
	a.openCatalogItemDetail(a.catalogItems[2])
	a.WaitBackground()
	tt.Frame()
	if gotSz := a.catalogDetailSize.Peek(); gotSz != int64(len(probePayload)) {
		t.Fatalf("expected probed detail size=%d, got %d", len(probePayload), gotSz)
	}
	if !tt.HasText(i18n.Fmt(a.tr().CatalogDetailSizeFmt, formatBytes(int64(len(probePayload))))) {
		t.Fatalf("expected probed size badge in detail modal, got texts: %q", tt.Texts())
	}
	if a.catalogItems[2].Size != int64(len(probePayload)) {
		t.Fatalf("expected probed size written back to catalogItems, got %d", a.catalogItems[2].Size)
	}
	a.catalogDetailModalOpen.Set(false)
	tt.Frame()

	// 探测回填后，ProbeTool（约 4 KB）在升序排序中应跃升至最小已知体积首位
	ascAfter := a.filteredCatalogItems("")
	if ascAfter[0].Entry.ID != "probe-tool" || ascAfter[1].Entry.ID != "7zip" || ascAfter[2].Entry.ID != "git" || ascAfter[3].Entry.ID != "plain" {
		t.Fatalf("unexpected size asc order after probe writeback: %+v", ascAfter)
	}
}

func TestCatalogResponsiveLayoutAndCategoryRail(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)

	installed := model.Software{ID: "sw-1", Name: "Git", InstallExists: true, ExecutablePath: "git.exe"}
	a.managed = []model.Software{installed}
	a.catalogSources = []catalog.SourceConfig{
		{ID: "s1", Name: "Scoop Main", Kind: catalog.SourceKindScoop, Enabled: true},
		{ID: "s2", Name: "Scoop Extras", Kind: catalog.SourceKindScoop, Enabled: true},
	}
	a.setCatalogItems([]catalog.CatalogListItem{
		{
			SourceID:   "s1",
			SourceName: "Scoop Main",
			Entry:      catalog.CatalogEntry{ID: "git", Name: "Git", Version: "2.47.0", Summary: "Distributed version control", Categories: []string{catalog.CategoryDevelopment}},
			Installed:  &installed,
		},
		{
			SourceID:   "s2",
			SourceName: "Scoop Extras",
			Entry:      catalog.CatalogEntry{ID: "curl", Name: "cURL", Version: "8.11.0", Summary: "Command line tool for transferring data", Categories: []string{catalog.CategoryNetwork}},
		},
		{
			SourceID:   "s2",
			SourceName: "Scoop Extras",
			Entry:      catalog.CatalogEntry{ID: "plain", Name: "PlainApp", Version: "1.0.0", Summary: "Uncategorized portable app"},
		},
	})
	a.page.Set(pageCatalog)
	a.bumpCatalog()

	// 1. 常规桌面宽度（1080x700）：头部单行、搜索/源/排序同行、状态胶囊与探测按钮等高同行、左侧分类栏与右侧列表并排
	tt := ui.NewTester(a.View, 1080, 700)
	tt.Frame()

	absDiff := func(a, b float32) float32 {
		if a > b {
			return a - b
		}
		return b - a
	}

	centerY := func(r ui.Rect) float32 {
		return r.Y + r.H/2
	}

	importR, ok1 := tt.Find("导入清单")
	bundleR, okBundle := tt.Find("装机清单")
	chkBtnR, okChk := tt.Find("探测单包更新")
	sourcesR, ok2 := tt.Find("管理源")
	syncR, ok3 := tt.Find("刷新索引")
	if !ok1 || !okBundle || !okChk || !ok2 || !ok3 {
		t.Fatalf("expected inline header icon actions at 1080px, found import=%v bundle=%v chk=%v sources=%v sync=%v", ok1, okBundle, okChk, ok2, ok3)
	}
	if absDiff(centerY(importR), centerY(syncR)) > 4 || absDiff(centerY(sourcesR), centerY(syncR)) > 4 || absDiff(centerY(chkBtnR), centerY(syncR)) > 4 {
		t.Fatalf("expected header icon buttons on one row, got import=%+v chk=%+v sources=%+v sync=%+v", importR, chkBtnR, sourcesR, syncR)
	}
	if importR.W > 32 || importR.H > 32 || bundleR.W > 32 || sourcesR.W > 32 || chkBtnR.W > 32 {
		t.Fatalf("expected 30x30 icon buttons in catalog header, got import=%+v bundle=%+v sources=%+v chk=%+v", importR, bundleR, sourcesR, chkBtnR)
	}

	searchR, okS := tt.Find(a.tr().CatalogSearchPlaceholder)
	srcSelR, okSrc := tt.Find("全部已启用源")
	sortSelR, okSort := tt.Find("默认排序")
	if !okS || !okSrc || !okSort {
		t.Fatalf("expected search + source + sort controls, found search=%v src=%v sort=%v", okS, okSrc, okSort)
	}
	if absDiff(centerY(searchR), centerY(srcSelR)) > 4 || absDiff(centerY(searchR), centerY(sortSelR)) > 4 {
		t.Fatalf("expected search, source select and sort select on the same row, got search=%+v src=%+v sort=%+v", searchR, srcSelR, sortSelR)
	}

	launchActR, okLaunch := tt.Find(a.tr().CatalogRowActionLaunch)
	installActR, okInstall := tt.Find(a.tr().CatalogRowActionInstall)
	if !okLaunch || !okInstall || launchActR.W > 32 || installActR.W > 32 {
		t.Fatalf("expected 30x30 icon action buttons in catalog rows, got launch=%+v(%v) install=%+v(%v)", launchActR, okLaunch, installActR, okInstall)
	}

	catDevR, okCat := tt.Find("开发工具")
	rowGitR, okRow := tt.Find("Git")
	if !okCat || !okRow {
		t.Fatalf("expected category rail item and list row, found cat=%v row=%v", okCat, okRow)
	}
	if catDevR.X+catDevR.W > rowGitR.X+1 {
		t.Fatalf("expected category rail strictly left of package list, got cat=%+v row=%+v", catDevR, rowGitR)
	}
	if rowGitR.Y > 215 {
		t.Fatalf("expected compact top chrome so package list starts near top, got first row Y=%.1f", rowGitR.Y)
	}

	// 点击左侧分类栏中的「网络传输」应仅保留 cURL
	if err := tt.Click("网络传输"); err != nil {
		t.Fatalf("click Network category failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("cURL") || tt.HasText("PlainApp") {
		t.Fatalf("expected only cURL after clicking Network category, texts=%q", tt.Texts())
	}

	// 搜索无匹配时展示空态引导与「清除筛选」按钮，点击后恢复全部
	a.catalogAppliedQuery.Set("non-existent-xyz")
	tt.Frame()
	if !tt.HasText(a.tr().CatalogNoMatch) || !tt.HasText(a.tr().ClearFilter) {
		t.Fatalf("expected empty search state with reset button, texts=%q", tt.Texts())
	}
	if err := tt.Click(a.tr().ClearFilter); err != nil {
		t.Fatalf("click ClearFilter failed: %v", err)
	}
	tt.Frame()
	if a.catalogCategoryFilter != "" || a.catalogAppliedQuery.Peek() != "" || !tt.HasText("Git") || !tt.HasText("PlainApp") {
		t.Fatalf("expected ClearFilter to restore all items, cat=%q query=%q", a.catalogCategoryFilter, a.catalogAppliedQuery.Peek())
	}

	// 2. 窄窗宽度（800x640，侧边栏展开）：左侧分类栏切换为紧凑下拉框，紧凑图标按钮仍可完整内联展示
	ttNarrow := ui.NewTester(a.View, 800, 640)
	ttNarrow.Frame()
	if _, ok := ttNarrow.Find("全部分类"); !ok {
		t.Fatalf("expected compact category dropdown in narrow catalog view")
	}
	if _, ok := ttNarrow.Find("管理源"); !ok {
		t.Fatalf("expected Manage Sources icon button still visible at 800px")
	}

	// 3. 超窄宽度（620x640，侧边栏展开）：头部图标按钮自动溢出收纳进「更多操作」菜单
	ttTight := ui.NewTester(a.View, 620, 640)
	ttTight.Frame()
	if _, ok := ttTight.Find(a.tr().HomeMoreActions); !ok {
		t.Fatalf("expected overflow more button in tight catalog header")
	}
}
