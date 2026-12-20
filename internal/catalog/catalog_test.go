package catalog

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/storage"
	"golang.org/x/text/encoding/unicode"
)

func createZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), "bundle.zip")
	createZipFile(t, tmp, files)
	raw, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func createZipFile(t *testing.T, dst string, files map[string]string) {
	t.Helper()
	f, err := os.Create(dst)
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
}

func TestParseNativePackageAndExportRoundTrip(t *testing.T) {
	raw := `{
		"schemaVersion": 1,
		"id": "demo-tool",
		"name": "Demo Tool",
		"version": "1.2.3",
		"summary": "A portable demo",
		"artifacts": {
			"amd64": {
				"files": [{"url": "https://example.com/demo-1.2.3.zip", "hash": "sha256:abcd"}]
			}
		},
		"executables": {"main": "bin/demo.exe"},
		"persist": [{"path": "config.ini", "type": "file"}],
		"firstInstall": [{"path": "Data", "kind": "dir"}]
	}`

	pkg, err := ParseNativePackage([]byte(raw), "test.cdpkg.json")
	if err != nil {
		t.Fatalf("ParseNativePackage failed: %v", err)
	}
	if pkg.ID != "demo-tool" || pkg.Executables.Main != "bin/demo.exe" {
		t.Fatalf("unexpected parsed pkg: %+v", pkg)
	}
	exported, err := MarshalPackageJSON(pkg)
	if err != nil {
		t.Fatalf("MarshalPackageJSON failed: %v", err)
	}
	if strings.Contains(string(exported), `"compat"`) {
		t.Fatalf("exported .cdpkg.json should omit runtime compat metadata: %s", string(exported))
	}
	if _, err := ParseNativePackage(exported, "roundtrip.cdpkg.json"); err != nil {
		t.Fatalf("round-trip parse failed: %v", err)
	}

	// 拒绝高版本 schema 与路径穿越
	badVer := `{"schemaVersion": 99, "id": "a", "name": "A", "artifacts": {"any": {"files": [{"url": "https://example.com/a.zip"}]}}}`
	if _, err := ParseNativePackage([]byte(badVer), ""); err == nil {
		t.Fatalf("expected error for unsupported schemaVersion")
	}
	badPersist := `{"schemaVersion": 1, "id": "a", "name": "A", "artifacts": {"any": {"files": [{"url": "https://example.com/a.zip"}]}}, "persist": [{"path": "../evil.ini"}]}`
	if _, err := ParseNativePackage([]byte(badPersist), ""); err == nil {
		t.Fatalf("expected error for traversal in persist path")
	}
}

func TestParseScoopManifestSecurityAndMapping(t *testing.T) {
	scoopJSON := `{
		"version": "24.08",
		"description": "Multi-format archiver",
		"homepage": "https://7-zip.org/",
		"license": {"identifier": "LGPL-2.1-or-later"},
		"architecture": {
			"64bit": {
				"url": "https://7-zip.org/a/7z2408-x64.exe#/dl.7z",
				"hash": "0123456789abcdef"
			},
			"32bit": {
				"url": "https://7-zip.org/a/7z2408.exe#/dl.7z",
				"hash": "sha256:fedcba9876543210"
			}
		},
		"bin": ["7z.exe", ["7zG.exe", "7zg"]],
		"shortcuts": [["7zFM.exe", "7-Zip File Manager"]],
		"persist": ["config.ini", ["Data", "data-alias"]],
		"env_add_path": ".",
		"post_install": ["Write-Host 'hello'"]
	}`

	pkg, err := ParseScoopManifest([]byte(scoopJSON), "7zip.json", "bucket/7zip.json")
	if err != nil {
		t.Fatalf("ParseScoopManifest failed: %v", err)
	}
	if pkg.ID != "7zip" || pkg.Name != "7-Zip File Manager" || pkg.License != "LGPL-2.1-or-later" {
		t.Fatalf("unexpected scoop metadata: %+v", pkg)
	}
	if pkg.Executables.Main != "7zFM.exe" {
		t.Fatalf("expected main exe 7zFM.exe, got %q", pkg.Executables.Main)
	}
	if pkg.EffectiveCompatStatus() != CompatStatusPartial || len(pkg.Compat.SkippedScripts) != 1 {
		t.Fatalf("expected partial compat with 1 skipped script, got %+v", pkg.Compat)
	}
	arch, grp, ok := pkg.ResolveArtifact("amd64")
	if !ok || arch != "amd64" || len(grp.Files) != 1 {
		t.Fatalf("unexpected amd64 artifact: arch=%s grp=%+v ok=%v", arch, grp, ok)
	}
	if grp.Files[0].Filename != "dl.7z" || grp.Files[0].Packer != "7z" || grp.Files[0].Hash != "sha256:0123456789abcdef" {
		t.Fatalf("unexpected artifact file: %+v", grp.Files[0])
	}
	if len(pkg.Persist) != 2 || pkg.Persist[0].Path != "config.ini" || pkg.Persist[1].Path != "Data" {
		t.Fatalf("unexpected persist rules: %+v", pkg.Persist)
	}

	// InnoSetup 标记为 unsupported
	innoJSON := `{"version": "1.0", "url": "https://example.com/setup.exe", "innosetup": true}`
	innoPkg, err := ParseScoopManifest([]byte(innoJSON), "inno-app.json", "")
	if err != nil {
		t.Fatalf("ParseScoopManifest inno failed: %v", err)
	}
	if innoPkg.EffectiveCompatStatus() != CompatStatusUnsupported {
		t.Fatalf("expected unsupported status for innosetup, got %q", innoPkg.EffectiveCompatStatus())
	}
}

func TestParseSPSManifestUTF16AndZip(t *testing.T) {
	xmlText := `<?xml version="1.0" encoding="utf-16"?>
<SPS>
  <Name>Everything Portable</Name>
  <Version>1.4.1.1026</Version>
  <Description>Instant file search</Description>
  <Web>https://www.voidtools.com/</Web>
  <DownloadUrl>https://www.voidtools.com/Everything.zip</DownloadUrl>
  <PackerFormat>ZIP</PackerFormat>
  <MainExeNames>Everything|bin\Everything.exe</MainExeNames>
  <UpdateNoCopyFiles>Everything.ini;Data\</UpdateNoCopyFiles>
  <FirstInstallCreateFiles>Data\;portable.txt</FirstInstallCreateFiles>
  <Icon>AAAAABBBBBCCCCCDDDDD</Icon>
</SPS>`

	utf16Bytes, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(xmlText))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParseSPSManifest(utf16Bytes, "everything.sps", "everything.sps")
	if err != nil {
		t.Fatalf("ParseSPSManifest UTF-16 failed: %v", err)
	}
	if pkg.Name != "Everything Portable" || pkg.Executables.Main != "bin/Everything.exe" {
		t.Fatalf("unexpected SPS parsed pkg: %+v", pkg)
	}
	if len(pkg.Persist) != 2 || pkg.Persist[0].Path != "Everything.ini" || pkg.Persist[1].Path != "Data" {
		t.Fatalf("unexpected SPS persist: %+v", pkg.Persist)
	}
	if len(pkg.FirstInstall) != 2 || pkg.FirstInstall[0].Kind != "dir" || pkg.FirstInstall[1].Kind != "file" {
		t.Fatalf("unexpected SPS firstInstall: %+v", pkg.FirstInstall)
	}

	// 测试 SyMenuSuite .zip 流式加载与自动识别
	zipPath := filepath.Join(t.TempDir(), "SyMenuSuite_Cache.zip")
	createZipFile(t, zipPath, map[string]string{
		"apps/everything.sps": xmlText,
	})
	det := DetectLocalFile(zipPath)
	if det.Kind != DetectedSPSZip {
		t.Fatalf("expected DetectedSPSZip, got %v", det.Kind)
	}
	idx, err := LoadSPSCatalogFromZip(zipPath, "Local SPS")
	if err != nil || len(idx.Packages) != 1 {
		t.Fatalf("LoadSPSCatalogFromZip failed: len=%d err=%v", len(idx.Packages), err)
	}

	// 普通软件 ZIP（包含 exe）不应误判为软件库
	normalZip := filepath.Join(t.TempDir(), "normal_app.zip")
	createZipFile(t, normalZip, map[string]string{
		"MyApp/app.exe":  "binary",
		"MyApp/cfg.json": `{"hello":"world"}`,
	})
	if got := DetectLocalFile(normalZip); got.Kind != DetectedNone {
		t.Fatalf("expected normal software zip to return DetectedNone, got %v", got.Kind)
	}
}

func TestCatalogServiceEndToEndSyncInstallAndUpgrade(t *testing.T) {
	v1Bytes := createZipBytes(t, map[string]string{
		"app-1.0/app.exe":    "v1-bin",
		"app-1.0/config.ini": "v1-default",
	})
	v1Sum := sha256.Sum256(v1Bytes)
	v1Hash := "sha256:" + hex.EncodeToString(v1Sum[:])

	v2Bytes := createZipBytes(t, map[string]string{
		"app-2.0/app.exe":    "v2-bin",
		"app-2.0/config.ini": "v2-default",
	})
	v2Sum := sha256.Sum256(v2Bytes)
	v2Hash := "sha256:" + hex.EncodeToString(v2Sum[:])

	currentVer := "1.0.0"
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/catalog.json", func(w http.ResponseWriter, r *http.Request) {
		idx := CatalogIndex{
			SchemaVersion: 1,
			ID:            "test-repo",
			Name:          "Test Repo",
			Packages: []CatalogEntry{{
				ID:       "demoapp",
				Name:     "DemoApp",
				Version:  currentVer,
				Summary:  "Demo",
				Manifest: "packages/demoapp.cdpkg.json",
			}},
		}
		_ = json.NewEncoder(w).Encode(idx)
	})
	mux.HandleFunc("/packages/demoapp.cdpkg.json", func(w http.ResponseWriter, r *http.Request) {
		dl := srvURL + "/files/app-1.0.zip"
		h := v1Hash
		if currentVer == "2.0.0" {
			dl = srvURL + "/files/app-2.0.zip"
			h = v2Hash
		}
		pkg := PackageManifest{
			SchemaVersion: 1,
			ID:            "demoapp",
			Name:          "DemoApp",
			Version:       currentVer,
			Artifacts: map[string]ArtifactGroup{
				"any": {Files: []ArtifactFile{{URL: dl, Hash: h}}},
			},
			Executables: ExecutablesSpec{Main: "app.exe"},
			Persist:     []PersistRule{{Path: "config.ini", Type: "file"}},
		}
		_ = json.NewEncoder(w).Encode(pkg)
	})
	mux.HandleFunc("/files/app-1.0.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(v1Bytes)
	})
	mux.HandleFunc("/files/app-2.0.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(v2Bytes)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	base := t.TempDir()
	setSvc := settings.NewService(storage.NewAtBaseDir(base))
	_ = setSvc.SaveInstallPath(filepath.Join(base, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(base, "archives"))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	catSvc.SetHTTPClient(srv.Client())

	// 验证内置预设默认禁用
	sources, err := catSvc.ListSources()
	if err != nil || len(sources) < 2 {
		t.Fatalf("expected built-in presets, got %+v err=%v", sources, err)
	}
	for _, s := range sources {
		if s.Preset && s.Enabled {
			t.Fatalf("preset %s should be disabled by default", s.ID)
		}
	}

	// 添加原生远程源并同步
	src, err := catSvc.SaveSource(SourceConfig{
		Name:     "Test Remote",
		Kind:     SourceKindNative,
		Location: srv.URL + "/catalog.json",
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("SaveSource failed: %v", err)
	}
	cached, err := catSvc.SyncSource(context.Background(), src.ID)
	if err != nil || len(cached.Packages) != 1 {
		t.Fatalf("SyncSource failed: count=%d err=%v", len(cached.Packages), err)
	}

	// 按需解析引用型清单并安装 v1
	pkgV1, err := catSvc.ResolvePackage(context.Background(), src.ID, cached.Packages[0])
	if err != nil {
		t.Fatalf("ResolvePackage v1 failed: %v", err)
	}
	res := catSvc.InstallPackage(context.Background(), pkgV1, InstallOptions{SourceID: src.ID}, nil)
	if res.Type != software.AddSuccess {
		t.Fatalf("install v1 failed: type=%v err=%v", res.Type, res.Err)
	}

	// 校验哈希不匹配时拦截安装
	tampered := pkgV1
	tampered.Artifacts = map[string]ArtifactGroup{
		"any": {Files: []ArtifactFile{{URL: srv.URL + "/files/app-1.0.zip", Hash: "sha256:0000000000000000000000000000000000000000000000000000000000000000"}}},
	}
	badRes := catSvc.InstallPackage(context.Background(), tampered, InstallOptions{SourceID: src.ID, CustomName: "Tampered"}, nil)
	if badRes.Type != software.AddError || badRes.Err == nil || !strings.Contains(badRes.Err.Error(), "哈希校验失败") {
		t.Fatalf("expected hash verification failure, got %+v", badRes)
	}

	// 用户修改配置文件
	managed, _ := swSvc.LoadManagedSoftware()
	if len(managed) != 1 {
		t.Fatalf("expected 1 managed software, got %d", len(managed))
	}
	if err := os.WriteFile(filepath.Join(managed[0].InstallPath, "config.ini"), []byte("user-custom-v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 远程升级到 2.0.0，重新同步后检测出 UpdateAvailable
	currentVer = "2.0.0"
	if _, err := catSvc.SyncSource(context.Background(), src.ID); err != nil {
		t.Fatalf("SyncSource v2 failed: %v", err)
	}
	items, err := catSvc.ListCatalogItems(managed)
	if err != nil || len(items) != 1 || !items[0].UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=true, got %+v err=%v", items, err)
	}

	// 一键原地升级并验证用户 config.ini 完好保留
	pkgV2, err := catSvc.ResolvePackage(context.Background(), src.ID, items[0].Entry)
	if err != nil {
		t.Fatalf("ResolvePackage v2 failed: %v", err)
	}
	upRes := catSvc.InstallPackage(context.Background(), pkgV2, InstallOptions{
		SourceID:      src.ID,
		AllowOverride: true,
		ReplaceTarget: items[0].Installed,
	}, nil)
	if upRes.Type != software.AddSuccess {
		t.Fatalf("upgrade v2 failed: type=%v err=%v", upRes.Type, upRes.Err)
	}
	managedAfter, _ := swSvc.LoadManagedSoftware()
	if len(managedAfter) != 1 || managedAfter[0].CatalogVersion != "2.0.0" {
		t.Fatalf("expected upgraded version 2.0.0, got %+v", managedAfter)
	}
	if cfg, _ := os.ReadFile(filepath.Join(managedAfter[0].InstallPath, "config.ini")); string(cfg) != "user-custom-v1" {
		t.Fatalf("expected user config.ini preserved after catalog upgrade, got %q", string(cfg))
	}
}

func TestApplyGitHubMirror(t *testing.T) {
	got := ApplyGitHubMirror("https://github.com/org/repo/releases/download/v1/app.zip", "https://gh-proxy.com")
	want := "https://gh-proxy.com/https://github.com/org/repo/releases/download/v1/app.zip"
	if got != want {
		t.Fatalf("got=%q want=%q", got, want)
	}
	nonGH := ApplyGitHubMirror("https://www.voidtools.com/Everything.zip", "https://gh-proxy.com")
	if nonGH != "https://www.voidtools.com/Everything.zip" {
		t.Fatalf("non-github url should remain unchanged, got %q", nonGH)
	}
}

func TestListCatalogItemsFourPartVersionAndManualNameMatch(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)

	repoDir := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePkg := func(file, id, name, ver string) {
		t.Helper()
		raw := `{
			"schemaVersion": 1,
			"id": "` + id + `",
			"name": "` + name + `",
			"version": "` + ver + `",
			"artifacts": {"any": {"files": [{"url": "https://example.com/` + id + `.zip"}]}}
		}`
		if err := os.WriteFile(filepath.Join(repoDir, file), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePkg("everything.cdpkg.json", "everything", "Everything", "1.4.1.1028")
	writePkg("manual.cdpkg.json", "manual-tool", "ManualTool", "2.3.4")

	src, err := catSvc.SaveSource(SourceConfig{
		Name:     "Local Test",
		Kind:     SourceKindNative,
		Location: repoDir,
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catSvc.SyncSource(context.Background(), src.ID); err != nil {
		t.Fatal(err)
	}

	managed := []model.Software{
		{
			Name:             "Everything",
			CatalogSourceID:  src.ID,
			CatalogPackageID: "everything",
			CatalogVersion:   "1.4.1.1026",
		},
		{
			Name: "ManualTool", // 手工拖入纳管，没有 CatalogPackageID 与 CatalogVersion
		},
	}

	items, err := catSvc.ListCatalogItems(managed)
	if err != nil {
		t.Fatalf("ListCatalogItems failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}

	byID := make(map[string]CatalogListItem, len(items))
	for _, it := range items {
		byID[it.Entry.ID] = it
	}

	ev := byID["everything"]
	if !ev.UpdateAvailable || ev.MissingVersionMeta || ev.MatchedByName {
		t.Fatalf("expected Everything 1.4.1.1026 -> 1.4.1.1028 UpdateAvailable=true, got %+v", ev)
	}

	mt := byID["manual-tool"]
	if mt.Installed == nil || !mt.MatchedByName || !mt.MissingVersionMeta || mt.UpdateAvailable {
		t.Fatalf("expected ManualTool matched by name with MissingVersionMeta=true, got %+v", mt)
	}
}

func TestValidateNativePackagePortableDataDir(t *testing.T) {
	badDirs := []string{
		`C:\Windows\System32`,
		`/abs/path`,
		`\\server\share`,
		`../escape`,
		`sub/../../escape`,
		`%USERPROFILE%/data`,
		`bad:name`,
	}
	for _, dir := range badDirs {
		pkg := &PackageManifest{
			SchemaVersion: 1,
			ID:            "demo",
			Name:          "Demo",
			Artifacts:     map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: "https://example.com/a.zip"}}}},
			Launch:        LaunchSpec{PortableData: &PortableDataSpec{Enabled: true, Dir: dir}},
		}
		if err := ValidateNativePackage(pkg); err == nil {
			t.Fatalf("expected ValidateNativePackage to reject portableData.dir=%q", dir)
		}
	}

	good := &PackageManifest{
		SchemaVersion: 1,
		ID:            "demo",
		Name:          "Demo",
		Artifacts:     map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: "https://example.com/a.zip"}}}},
		Launch:        LaunchSpec{PortableData: &PortableDataSpec{Enabled: true, Dir: `.\data\profile\`}},
	}
	if err := ValidateNativePackage(good); err != nil {
		t.Fatalf("expected valid relative portableData.dir, got err=%v", err)
	}
	if good.Launch.PortableData.Dir != "data/profile" {
		t.Fatalf("expected normalized dir data/profile, got %q", good.Launch.PortableData.Dir)
	}

	// 验证 InstallFromPackageArtifacts 将相对 portableData.dir 锚定到软件安装目录内，而非 CarryDock 根目录
	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	installDir := filepath.Join(tmp, "apps")
	_ = setSvc.SaveInstallPath(installDir)
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	swSvc := software.NewService(setSvc)

	zipPath := filepath.Join(tmp, "demo.zip")
	createZipFile(t, zipPath, map[string]string{"demo.exe": "bin"})
	if bad := swSvc.InstallFromPackageArtifacts(software.PackageInstallRequest{
		SoftwareName:    "BadDemo",
		Artifacts:       []software.PackageInstallArtifact{{LocalPath: zipPath, OriginalFilename: "demo.zip"}},
		PortableData:    true,
		PortableDataDir: "../outside",
	}); bad.Type != software.AddError {
		t.Fatalf("expected AddError for unsafe PortableDataDir, got %+v", bad)
	}

	okRes := swSvc.InstallFromPackageArtifacts(software.PackageInstallRequest{
		SoftwareName:    "GoodDemo",
		Artifacts:       []software.PackageInstallArtifact{{LocalPath: zipPath, OriginalFilename: "demo.zip"}},
		PortableData:    true,
		PortableDataDir: "profile",
	})
	if okRes.Type != software.AddSuccess {
		t.Fatalf("expected AddSuccess, got %+v", okRes)
	}
	managed, _ := swSvc.LoadManagedSoftware()
	wantPD := filepath.Join(installDir, "GoodDemo", "profile")
	if len(managed) != 1 || filepath.Clean(managed[0].PortableDataDir) != wantPD {
		t.Fatalf("expected PortableDataDir anchored to %q, got %+v", wantPD, managed)
	}
}

func TestListCatalogItemsIgnoresExternalShortcut(t *testing.T) {
	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)

	repoDir := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"schemaVersion":1,"id":"ext-demo","name":"ExtDemo","version":"1.0.0","artifacts":{"any":{"files":[{"url":"https://example.com/e.zip"}]}}}`
	if err := os.WriteFile(filepath.Join(repoDir, "ext-demo.cdpkg.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := catSvc.SaveSource(SourceConfig{Name: "Local", Kind: SourceKindNative, Location: repoDir, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catSvc.SyncSource(context.Background(), src.ID); err != nil {
		t.Fatal(err)
	}

	items, err := catSvc.ListCatalogItems([]model.Software{
		{Name: "ExtDemo", IsExternal: true},
		{Name: "Other", CatalogPackageID: "ext-demo", IsExternal: true},
	})
	if err != nil || len(items) != 1 {
		t.Fatalf("unexpected items: %+v err=%v", items, err)
	}
	if items[0].Installed != nil {
		t.Fatalf("expected external shortcut to be ignored, got %+v", items[0].Installed)
	}
}

func TestInstallPackageDuplicatePreservesTempAndCleansUp(t *testing.T) {
	mainZip := createZipBytes(t, map[string]string{"app.exe": "bin"})
	pluginZip := createZipBytes(t, map[string]string{"plugin.txt": "ok"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/main.zip":
			_, _ = w.Write(mainZip)
		case "/plugin.zip":
			_, _ = w.Write(pluginZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	installDir := filepath.Join(tmp, "apps")
	_ = setSvc.SaveInstallPath(installDir)
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	catSvc.SetHTTPClient(srv.Client())

	pkg := PackageManifest{
		SchemaVersion: 1,
		ID:            "dup-app",
		Name:          "DupApp",
		Version:       "1.2.3",
		Artifacts: map[string]ArtifactGroup{
			"any": {Files: []ArtifactFile{
				{URL: srv.URL + "/main.zip"},
				{URL: srv.URL + "/plugin.zip", ExtractTo: "plugins"},
			}},
		},
		Executables: ExecutablesSpec{Main: "app.exe"},
	}

	if res := catSvc.InstallPackage(context.Background(), pkg, InstallOptions{SourceID: "s1"}, nil); res.Type != software.AddSuccess {
		t.Fatalf("first install failed: %+v", res)
	}

	dupRes := catSvc.InstallPackage(context.Background(), pkg, InstallOptions{SourceID: "s1", AllowOverride: false}, nil)
	if dupRes.Type != software.AddDuplicate || dupRes.DuplicateInfo == nil {
		t.Fatalf("expected AddDuplicate, got %+v", dupRes)
	}
	info := dupRes.DuplicateInfo
	if info.SourceType != software.SourcePackage || info.PackageRequest == nil || len(info.PackageRequest.Artifacts) != 2 {
		t.Fatalf("expected SourcePackage with 2 artifacts, got %+v", info)
	}
	if info.TempCleanupDir == "" {
		t.Fatalf("expected TempCleanupDir preserved on AddDuplicate")
	}
	for _, art := range info.PackageRequest.Artifacts {
		if _, err := os.Stat(art.LocalPath); err != nil {
			t.Fatalf("expected downloaded artifact kept at %q: %v", art.LocalPath, err)
		}
	}

	// 重命名安装应完整保留多构建物与清单元数据，并在完成后清理临时目录
	tempDir := info.TempCleanupDir
	resolved := swSvc.ResolveDuplicateAddition(*info, false, "DupApp2")
	if resolved.Type != software.AddSuccess {
		t.Fatalf("ResolveDuplicateAddition rename failed: %+v", resolved)
	}
	if _, err := os.Stat(filepath.Join(installDir, "DupApp2", "plugins", "plugin.txt")); err != nil {
		t.Fatalf("expected second artifact extracted for DupApp2: %v", err)
	}
	if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir %q cleaned up after resolve, err=%v", tempDir, err)
	}
	managed, _ := swSvc.LoadManagedSoftware()
	if len(managed) != 2 || managed[1].CatalogPackageID != "dup-app" {
		t.Fatalf("expected CatalogPackageID preserved on renamed install, got %+v", managed)
	}

	// 取消时 CleanupTempDir 也能正确清理
	dupRes2 := catSvc.InstallPackage(context.Background(), pkg, InstallOptions{SourceID: "s1", AllowOverride: false}, nil)
	if dupRes2.Type != software.AddDuplicate || dupRes2.DuplicateInfo == nil {
		t.Fatalf("expected second AddDuplicate, got %+v", dupRes2)
	}
	tempDir2 := dupRes2.DuplicateInfo.TempCleanupDir
	dupRes2.DuplicateInfo.CleanupTempDir()
	if _, err := os.Stat(tempDir2); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir %q cleaned up on cancel, err=%v", tempDir2, err)
	}
}

func TestDownloadFileWithHashThrottlesProgress(t *testing.T) {
	payload := make([]byte, 4*1024*1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	sum := sha256.Sum256(payload)
	wantHash := "sha256:" + hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	var calls int
	var lastGot, lastTotal int64
	dst := filepath.Join(t.TempDir(), "big.bin")
	err := DownloadFileWithHash(context.Background(), srv.Client(), srv.URL, dst, wantHash, func(got, total int64) {
		calls++
		lastGot = got
		lastTotal = total
	})
	if err != nil {
		t.Fatalf("DownloadFileWithHash failed: %v", err)
	}
	if calls == 0 || calls >= 64 {
		t.Fatalf("expected throttled progress callbacks (1..63), got %d", calls)
	}
	if lastGot != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("expected final progress %d/%d, got %d/%d", len(payload), len(payload), lastGot, lastTotal)
	}
}

func TestScoopFirstShortcutArgsAndArchSelection(t *testing.T) {
	raw := `{
		"version": "1.0.0",
		"description": "Demo",
		"shortcuts": [["main.exe", "Demo App", "--portable --tray"]],
		"architecture": {
			"64bit": {"url": "https://example.com/a-x64.zip", "bin": ["bin64/tool64.exe"]},
			"32bit": {"url": "https://example.com/a-x86.zip", "bin": ["bin32/tool32.exe"]},
			"arm64": {"url": "https://example.com/a-arm64.zip", "bin": ["binarm/toolarm.exe"]}
		}
	}`
	pkg, err := ParseScoopManifest([]byte(raw), "demo.json", "demo.json")
	if err != nil {
		t.Fatalf("ParseScoopManifest failed: %v", err)
	}
	if pkg.Launch.Args != "--portable --tray" {
		t.Fatalf("expected first shortcut args preserved, got %q", pkg.Launch.Args)
	}
	if len(pkg.Executables.Bin) != 2 {
		t.Fatalf("expected only main.exe + preferred arch bin (no cross-arch mix), got %v", pkg.Executables.Bin)
	}
}

func TestMigrateRelativePathsAndAutoRelativeSave(t *testing.T) {
	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)

	repoDir := filepath.Join(tmp, "my-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(repoDir, "a.cdpkg.json"), []byte(`{"schemaVersion":1,"id":"a","name":"A","artifacts":{"any":{"files":[{"url":"https://example.com/a.zip"}]}}}`), 0o644)

	localSrc, err := catSvc.SaveSource(SourceConfig{Name: "Local", Kind: SourceKindNative, Location: repoDir, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catSvc.SyncSource(context.Background(), localSrc.ID); err != nil {
		t.Fatal(err)
	}
	_, _ = catSvc.SaveSource(SourceConfig{Name: "Remote", Kind: SourceKindNative, Location: "https://example.com/catalog.json", Enabled: false})
	_, _ = catSvc.SaveSource(SourceConfig{Name: "ScoopCustom", Kind: SourceKindScoop, Location: "org/bucket", Enabled: false})

	conv, skipped, err := catSvc.MigrateRelativePaths(true)
	if err != nil || conv != 1 || skipped != 0 {
		t.Fatalf("MigrateRelativePaths(true) got conv=%d skipped=%d err=%v", conv, skipped, err)
	}
	sources, _ := catSvc.ListSources()
	for _, s := range sources {
		if s.ID == localSrc.ID && filepath.IsAbs(s.Location) {
			t.Fatalf("expected relative location after migration, got %q", s.Location)
		}
		if s.Name == "Remote" && s.Location != "https://example.com/catalog.json" {
			t.Fatalf("remote URL should remain unchanged, got %q", s.Location)
		}
		if s.Name == "ScoopCustom" && s.Location != "org/bucket" {
			t.Fatalf("scoop slug should remain unchanged, got %q", s.Location)
		}
	}

	convBack, _, err := catSvc.MigrateRelativePaths(false)
	if err != nil || convBack != 1 {
		t.Fatalf("MigrateRelativePaths(false) got conv=%d err=%v", convBack, err)
	}
}

func TestCheckPackageUpdateGitHubRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/tool/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{
			"tag_name": "v2.5.0",
			"assets": [
				{"name": "tool-linux-amd64.tar.gz", "browser_download_url": "https://github.com/acme/tool/releases/download/v2.5.0/tool-linux-amd64.tar.gz"},
				{"name": "tool-win-x64.zip", "browser_download_url": "https://github.com/acme/tool/releases/download/v2.5.0/tool-win-x64.zip"}
			]
		}`))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	catSvc := NewService(setSvc, software.NewService(setSvc))
	catSvc.SetHTTPClient(srv.Client())
	catSvc.SetGitHubAPIBase(srv.URL)

	pkg := PackageManifest{
		SchemaVersion: 1,
		ID:            "tool",
		Name:          "Tool",
		Version:       "2.0.0",
		Artifacts:     map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: "https://example.com/old.zip"}}}},
		Update:        &UpdateSpec{GitHubRelease: "acme/tool", AssetPattern: "*win-x64.zip"},
	}
	updated, hasUpd, err := catSvc.CheckPackageUpdate(context.Background(), pkg)
	if err != nil || !hasUpd || updated == nil || updated.Version != "2.5.0" {
		t.Fatalf("expected update to 2.5.0, got updated=%+v hasUpd=%v err=%v", updated, hasUpd, err)
	}
	if _, grp, ok := updated.ResolveArtifact(HostArch()); !ok || !strings.HasSuffix(grp.Files[0].URL, "tool-win-x64.zip") {
		t.Fatalf("expected matched win-x64 asset, got %+v", grp)
	}

	// 已是最新版本
	pkg.Version = "2.5.0"
	_, hasUpd, err = catSvc.CheckPackageUpdate(context.Background(), pkg)
	if err != nil || hasUpd {
		t.Fatalf("expected up-to-date, got hasUpd=%v err=%v", hasUpd, err)
	}
}

func TestSyncAllEnabledConcurrentReportsAllErrors(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	catSvc := NewService(setSvc, software.NewService(setSvc))
	catSvc.SetHTTPClient(srv.Client())

	_, _ = catSvc.SaveSource(SourceConfig{ID: "bad-1", Name: "Bad1", Kind: SourceKindNative, Location: srv.URL + "/1.json", Enabled: true})
	_, _ = catSvc.SaveSource(SourceConfig{ID: "bad-2", Name: "Bad2", Kind: SourceKindNative, Location: srv.URL + "/2.json", Enabled: true})

	errs := catSvc.SyncAllEnabled(context.Background())
	if len(errs) != 2 {
		t.Fatalf("expected 2 errors reported, got %v", errs)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 HTTP hits, got %d", hits.Load())
	}
}

func TestDownloadFileWithHashRangeResumeAndMirrorFallback(t *testing.T) {
	payload := make([]byte, 128*1024)
	for i := range payload {
		payload[i] = byte((i * 13) % 251)
	}
	sum := sha256.Sum256(payload)
	wantHash := "sha256:" + hex.EncodeToString(sum[:])

	// 1. 模拟首次下载中途断流，二次带 Range 返回 206 Partial Content 续传成功
	var rangeAttempts atomic.Int32
	resumeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := rangeAttempts.Add(1)
		if n == 1 {
			hj, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "no hijack", http.StatusInternalServerError)
				return
			}
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			half := len(payload) / 2
			_, _ = fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(payload))
			_, _ = rw.Write(payload[:half])
			_ = rw.Flush()
			_ = conn.Close()
			return
		}
		rng := r.Header.Get("Range")
		half := len(payload) / 2
		wantRange := fmt.Sprintf("bytes=%d-", half)
		if rng != wantRange {
			http.Error(w, "unexpected range: "+rng, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", half, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-half))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[half:])
	}))
	defer resumeSrv.Close()

	dst := filepath.Join(t.TempDir(), "resumed.bin")
	if err := DownloadFileWithHash(context.Background(), resumeSrv.Client(), resumeSrv.URL, dst, wantHash, nil); err != nil {
		t.Fatalf("DownloadFileWithHash resume failed: %v", err)
	}
	if rangeAttempts.Load() != 2 {
		t.Fatalf("expected 2 attempts (initial + range resume), got %d", rangeAttempts.Load())
	}

	// 2. 模拟镜像失败（502）后自动回退直连成功
	var directHits, mirrorHits atomic.Int32
	fallbackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/mirror/") {
			mirrorHits.Add(1)
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		directHits.Add(1)
		_, _ = w.Write(payload)
	}))
	defer fallbackSrv.Close()

	// 用自定义 RoundTripper 将 github.com 重定向到 fallbackSrv 以验证镜像回退链路
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			cp := req.Clone(req.Context())
			if req.URL.Host == "github.com" {
				cp.URL.Scheme = "http"
				cp.URL.Host = strings.TrimPrefix(fallbackSrv.URL, "http://")
			}
			return http.DefaultTransport.RoundTrip(cp)
		}),
	}
	dst2 := filepath.Join(t.TempDir(), "fallback.bin")
	err := DownloadFileWithMirrorFallback(
		context.Background(),
		client,
		"https://github.com/acme/demo/releases/download/v1/demo.zip",
		fallbackSrv.URL+"/mirror/",
		dst2,
		wantHash,
		nil,
	)
	if err != nil {
		t.Fatalf("DownloadFileWithMirrorFallback failed: %v", err)
	}
	if mirrorHits.Load() == 0 || directHits.Load() != 1 {
		t.Fatalf("expected mirror tried then direct fallback, mirrorHits=%d directHits=%d", mirrorHits.Load(), directHits.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSyncETagNotModifiedSecondaryCacheAndBackupBeforeUpgrade(t *testing.T) {
	var catalogHits, manifestHits atomic.Int32
	manifestOffline := atomic.Bool{}
	zipV1 := createZipBytes(t, map[string]string{"app.exe": "v1"})
	zipV2 := createZipBytes(t, map[string]string{"app.exe": "v2"})

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.json":
			catalogHits.Add(1)
			if r.Header.Get("If-None-Match") == `"v1-etag"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1-etag"`)
			_, _ = w.Write([]byte(`{
				"schemaVersion": 1,
				"id": "remote-repo",
				"name": "Remote Repo",
				"packages": [
					{"id": "demo", "name": "Demo", "version": "1.0.0", "manifest": "demo.cdpkg.json"}
				]
			}`))
		case "/demo.cdpkg.json":
			manifestHits.Add(1)
			if manifestOffline.Load() {
				http.Error(w, "offline", http.StatusServiceUnavailable)
				return
			}
			_, _ = fmt.Fprintf(w, `{"schemaVersion":1,"id":"demo","name":"Demo","version":"1.0.0","artifacts":{"any":{"files":[{"url":"%s/v1.zip"}]}}}`, srv.URL)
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
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	catSvc.SetHTTPClient(srv.Client())

	src, err := catSvc.SaveSource(SourceConfig{
		ID:       "remote-repo",
		Name:     "Remote Repo",
		Kind:     SourceKindNative,
		Location: srv.URL + "/catalog.json",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 首次同步写入 ETag
	cached1, err := catSvc.SyncSource(context.Background(), src.ID)
	if err != nil || len(cached1.Packages) != 1 {
		t.Fatalf("first sync failed: cached=%+v err=%v", cached1, err)
	}

	// 二次同步应携带 If-None-Match 命中 304 Not Modified
	var gotNotMod bool
	cached2, err := catSvc.SyncSourceWithProgress(context.Background(), src.ID, func(pr SyncProgress) {
		if pr.NotModified {
			gotNotMod = true
		}
	})
	if err != nil || !gotNotMod || len(cached2.Packages) != 1 {
		t.Fatalf("expected 304 cache hit, gotNotMod=%v len=%d err=%v", gotNotMod, len(cached2.Packages), err)
	}

	// 远程引用 manifest：首次拉取写入二级缓存，二次同版本零网络命中
	entry := cached2.Packages[0]
	pkg1, err := catSvc.ResolvePackage(context.Background(), src.ID, entry)
	if err != nil || pkg1.Version != "1.0.0" {
		t.Fatalf("first ResolvePackage failed: pkg=%+v err=%v", pkg1, err)
	}
	if manifestHits.Load() != 1 {
		t.Fatalf("expected 1 manifest HTTP hit, got %d", manifestHits.Load())
	}
	pkg2, err := catSvc.ResolvePackage(context.Background(), src.ID, entry)
	if err != nil || pkg2.Version != "1.0.0" || manifestHits.Load() != 1 {
		t.Fatalf("expected secondary cache hit without HTTP, hits=%d err=%v", manifestHits.Load(), err)
	}

	// 版本变化但离线时，应降级返回本地缓存
	manifestOffline.Store(true)
	entryV2 := entry
	entryV2.Version = "2.0.0"
	pkgFallback, err := catSvc.ResolvePackage(context.Background(), src.ID, entryV2)
	if err != nil || pkgFallback.Version != "1.0.0" {
		t.Fatalf("expected offline fallback to cached manifest, got pkg=%+v err=%v", pkgFallback, err)
	}

	// 安装 v1 后，使用 BackupBeforeUpgrade=true 升级到 v2，应生成备份文件
	res1 := catSvc.InstallPackage(context.Background(), pkg1, InstallOptions{SourceID: src.ID}, nil)
	if res1.Type != software.AddSuccess {
		t.Fatalf("install v1 failed: %+v", res1)
	}
	managed, _ := swSvc.LoadManagedSoftware()
	if len(managed) != 1 {
		t.Fatalf("expected 1 managed software, got %d", len(managed))
	}
	pkgV2 := pkg1
	pkgV2.Version = "2.0.0"
	pkgV2.Artifacts = map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: srv.URL + "/v2.zip"}}}}
	res2 := catSvc.InstallPackage(context.Background(), pkgV2, InstallOptions{
		SourceID:            src.ID,
		AllowOverride:       true,
		ReplaceTarget:       &managed[0],
		BackupBeforeUpgrade: true,
	}, nil)
	if res2.Type != software.AddSuccess {
		t.Fatalf("upgrade v2 with backup failed: %+v", res2)
	}
	after, _ := swSvc.LoadManagedSoftware()
	if len(after) != 1 || after[0].CatalogVersion != "2.0.0" || after[0].BackupPath == "" {
		t.Fatalf("expected v2 with backup path recorded, got %+v", after)
	}
	if _, err := os.Stat(after[0].BackupPath); err != nil {
		t.Fatalf("expected backup file exists at %q: %v", after[0].BackupPath, err)
	}
}

func TestScoopArchOverridesPortableDispatchAndInstallerExeWarning(t *testing.T) {
	armZip := createZipBytes(t, map[string]string{
		"arm/tool-arm64.exe": "arm-bin",
		"bin-arm/keep.txt":   "ok",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(armZip)
	}))
	defer srv.Close()

	// 1. 架构级 persist / env_add_path / env_set / bin 独立解析并按 TargetArch 安装生效
	raw := fmt.Sprintf(`{
		"version": "1.2.0",
		"description": "Multi-arch Scoop Tool",
		"architecture": {
			"64bit": {
				"url": "%s/x64.zip",
				"bin": ["x64/tool-x64.exe"],
				"persist": ["data-x64"],
				"env_add_path": ["bin-x64"],
				"env_set": {"TOOL_ARCH": "x64"}
			},
			"arm64": {
				"url": "%s/arm64.zip",
				"bin": ["arm/tool-arm64.exe"],
				"persist": ["data-arm64"],
				"env_add_path": ["bin-arm"],
				"env_set": {"TOOL_ARCH": "arm64"}
			}
		}
	}`, srv.URL, srv.URL)

	pkg, err := ParseScoopManifest([]byte(raw), "multiarch.json", "multiarch.json")
	if err != nil {
		t.Fatalf("ParseScoopManifest failed: %v", err)
	}
	if len(pkg.Persist) != 2 {
		t.Fatalf("expected both arch persist rules merged, got %+v", pkg.Persist)
	}
	armGrp := pkg.Artifacts["arm64"]
	if armGrp.Main != "arm/tool-arm64.exe" || armGrp.LaunchEnv["TOOL_ARCH"] != "arm64" || len(armGrp.PathEntries) != 1 || armGrp.PathEntries[0] != "bin-arm" {
		t.Fatalf("expected arm64 group overrides preserved, got %+v", armGrp)
	}
	// 清空 PathEntries 避免单元测试触碰宿主 Windows 注册表用户 Path
	armGrp.PathEntries = nil
	pkg.Artifacts["arm64"] = armGrp
	pkg.Launch.PathEntries = nil

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	catSvc.SetHTTPClient(srv.Client())

	res := catSvc.InstallPackage(context.Background(), pkg, InstallOptions{TargetArch: "arm64"}, nil)
	if res.Type != software.AddSuccess {
		t.Fatalf("InstallPackage(arm64) failed: %+v", res)
	}
	managed, _ := swSvc.LoadManagedSoftware()
	if len(managed) != 1 || !strings.HasSuffix(strings.ToLower(managed[0].ExecutablePath), "tool-arm64.exe") {
		t.Fatalf("expected arm64 main exe selected, got %+v", managed)
	}
	if managed[0].LaunchEnv["TOOL_ARCH"] != "arm64" {
		t.Fatalf("expected arm64 LaunchEnv applied, got %+v", managed[0].LaunchEnv)
	}

	// 2. 传统 .exe 安装器（非 #/dl.7z）触发 CompatStatusPartial 预警
	setupRaw := `{
		"version": "1.0.0",
		"url": "https://example.com/AppSetup-1.0.exe"
	}`
	setupPkg, err := ParseScoopManifest([]byte(setupRaw), "appsetup.json", "appsetup.json")
	if err != nil {
		t.Fatal(err)
	}
	if setupPkg.EffectiveCompatStatus() != CompatStatusPartial || len(setupPkg.Compat.Warnings) == 0 {
		t.Fatalf("expected CompatStatusPartial warning for installer exe, got %+v", setupPkg.Compat)
	}
}

func TestCheckPackageUpdateHashAutoMatchTokenRateLimitAndPrerelease(t *testing.T) {
	wantHex := strings.Repeat("a", 64)
	var gotAuth atomic.Value
	rateLimited := atomic.Bool{}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			gotAuth.Store(r.Header.Get("Authorization"))
		}
		if rateLimited.Load() {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(15*time.Minute).Unix()))
			http.Error(w, "rate limit exceeded", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/repos/acme/tool/releases/latest":
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v2.0.0",
				"assets": [
					{"name": "tool-win-x64.zip", "browser_download_url": "%s/dl/tool-win-x64.zip"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
				]
			}`, srv.URL, srv.URL)
		case "/repos/acme/tool/releases":
			_, _ = fmt.Fprintf(w, `[
				{"tag_name": "v2.1.0-beta.1", "prerelease": true, "assets": [{"name": "tool-win-x64.zip", "browser_download_url": "%s/dl/tool-win-x64.zip"}]}
			]`, srv.URL)
		case "/dl/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  tool-win-x64.zip\n", wantHex)
		case "/dl/tool-win-x64.zip":
			_, _ = w.Write(createZipBytes(t, map[string]string{"tool.exe": "bin"}))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	_ = setSvc.SaveCatalogGitHubToken("ghp_test_token")
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	catSvc.SetHTTPClient(srv.Client())
	catSvc.SetGitHubAPIBase(srv.URL)

	pkg := PackageManifest{
		SchemaVersion: 1,
		ID:            "tool",
		Name:          "Tool",
		Version:       "1.0.0",
		Artifacts:     map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: srv.URL + "/dl/tool-win-x64.zip"}}}},
		Update:        &UpdateSpec{GitHubRelease: "acme/tool", AssetPattern: "*win-x64.zip"},
	}

	// 1. Token 认证 + 自动解析 SHA256SUMS 填充 Hash
	upd, hasUpd, err := catSvc.CheckPackageUpdateWithOptions(context.Background(), pkg, false)
	if err != nil || !hasUpd || upd == nil || upd.Version != "2.0.0" {
		t.Fatalf("CheckPackageUpdateWithOptions failed: upd=%+v hasUpd=%v err=%v", upd, hasUpd, err)
	}
	if auth, _ := gotAuth.Load().(string); auth != "Bearer ghp_test_token" {
		t.Fatalf("expected Bearer token header, got %q", auth)
	}
	if _, grp, ok := upd.ResolveArtifact(HostArch()); !ok || grp.Files[0].Hash != "sha256:"+wantHex {
		t.Fatalf("expected auto-matched sha256 hash, got %+v", grp)
	}

	// 2. Prerelease 开关
	updPre, hasPre, err := catSvc.CheckPackageUpdateWithOptions(context.Background(), *upd, true)
	if err != nil || !hasPre || updPre == nil || updPre.Version != "2.1.0-beta.1" {
		t.Fatalf("expected prerelease v2.1.0-beta.1, got upd=%+v hasPre=%v err=%v", updPre, hasPre, err)
	}

	// 3. 独立导入安装缓存 + 批量单包更新探测
	if res := catSvc.InstallPackage(context.Background(), pkg, InstallOptions{}, nil); res.Type != software.AddSuccess {
		t.Fatalf("standalone install failed: %+v", res)
	}
	managed, _ := swSvc.LoadManagedSoftware()
	hits, errs := catSvc.CheckStandalonePackageUpdates(context.Background(), managed, false)
	if len(errs) != 0 || len(hits) != 1 || hits[0].UpdatedManifest.Version != "2.0.0" {
		t.Fatalf("expected 1 standalone update hit to 2.0.0, hits=%+v errs=%v", hits, errs)
	}

	// 4. 速率限制友好提示
	rateLimited.Store(true)
	_, _, rlErr := catSvc.CheckPackageUpdateWithOptions(context.Background(), pkg, false)
	if rlErr == nil || !strings.Contains(rlErr.Error(), "速率限制") {
		t.Fatalf("expected friendly rate limit error, got %v", rlErr)
	}
}

func TestBundleExportAndRestore(t *testing.T) {
	appZip := createZipBytes(t, map[string]string{"demo.exe": "bin"})
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.json":
			_, _ = fmt.Fprintf(w, `{
				"schemaVersion": 1, "id": "team-repo", "name": "Team Repo",
				"packages": [
					{"id": "pkg-a", "name": "PkgA", "version": "1.0.0", "package": {"schemaVersion":1,"id":"pkg-a","name":"PkgA","version":"1.0.0","artifacts":{"any":{"files":[{"url":"%s/app.zip"}]}}}},
					{"id": "pkg-b", "name": "PkgB", "version": "1.0.0", "package": {"schemaVersion":1,"id":"pkg-b","name":"PkgB","version":"1.0.0","artifacts":{"any":{"files":[{"url":"%s/app.zip"}]}}}}
				]
			}`, srv.URL, srv.URL)
		case "/app.zip":
			_, _ = w.Write(appZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 源机器：添加远程源、同步、安装 PkgA 与一个独立单包，导出装机清单
	tmp1 := t.TempDir()
	setSvc1 := settings.NewService(storage.NewAtDir(filepath.Join(tmp1, "data")))
	_ = setSvc1.SaveInstallPath(filepath.Join(tmp1, "apps"))
	_ = setSvc1.SaveArchivePath(filepath.Join(tmp1, "archives"))
	swSvc1 := software.NewService(setSvc1)
	catSvc1 := NewService(setSvc1, swSvc1)
	catSvc1.SetHTTPClient(srv.Client())

	standalonePkg := PackageManifest{
		SchemaVersion: 1,
		ID:            "single",
		Name:          "Single",
		Version:       "1.5.0",
		Artifacts:     map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: srv.URL + "/app.zip"}}}},
	}
	if res := catSvc1.InstallPackage(context.Background(), standalonePkg, InstallOptions{}, nil); res.Type != software.AddSuccess {
		t.Fatalf("install standalone failed: %+v", res)
	}

	src1, _ := catSvc1.SaveSource(SourceConfig{ID: "team-repo", Name: "Team Repo", Kind: SourceKindNative, Location: srv.URL + "/catalog.json", Enabled: true})
	cached1, err := catSvc1.SyncSource(context.Background(), src1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res := catSvc1.InstallPackage(context.Background(), *cached1.Packages[0].Package, InstallOptions{SourceID: src1.ID}, nil); res.Type != software.AddSuccess {
		t.Fatalf("install PkgA failed: %+v", res)
	}

	managed1, _ := swSvc1.LoadManagedSoftware()
	bundle, err := catSvc1.ExportBundle(managed1)
	if err != nil || len(bundle.Packages) != 2 || len(bundle.Sources) != 1 {
		t.Fatalf("ExportBundle got bundle=%+v err=%v", bundle, err)
	}
	bundleBytes, err := MarshalBundleJSON(bundle)
	if err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(tmp1, "apps.cdbundle.json")
	_ = os.WriteFile(bundlePath, bundleBytes, 0o644)
	det := DetectLocalFile(bundlePath)
	if !det.IsBundle() || det.Bundle == nil || len(det.Bundle.Packages) != 2 {
		t.Fatalf("DetectLocalFile failed for bundle: %+v", det)
	}

	// 新机器：导入装机清单，自动补齐远程源并生成恢复计划（含源包 + 内联独立包）
	tmp2 := t.TempDir()
	setSvc2 := settings.NewService(storage.NewAtDir(filepath.Join(tmp2, "data")))
	_ = setSvc2.SaveInstallPath(filepath.Join(tmp2, "apps"))
	_ = setSvc2.SaveArchivePath(filepath.Join(tmp2, "archives"))
	swSvc2 := software.NewService(setSvc2)
	catSvc2 := NewService(setSvc2, swSvc2)
	catSvc2.SetHTTPClient(srv.Client())

	toSync, err := catSvc2.ApplyBundleSources(*det.Bundle)
	if err != nil || len(toSync) != 1 {
		t.Fatalf("ApplyBundleSources got toSync=%v err=%v", toSync, err)
	}
	if _, err := catSvc2.SyncSource(context.Background(), toSync[0]); err != nil {
		t.Fatal(err)
	}
	plan, err := catSvc2.PlanBundleRestore(*det.Bundle, nil)
	if err != nil || len(plan.ToInstall) != 2 || len(plan.Missing) != 0 {
		t.Fatalf("PlanBundleRestore got plan=%+v err=%v", plan, err)
	}
}

func TestInferCategoriesScoopAndLegacyCacheFallback(t *testing.T) {
	// 1. 知名软件精确映射（含常见后缀去噪）
	cases := []struct {
		id      string
		name    string
		summary string
		want    string
	}{
		{"git", "Git", "Distributed version control", CategoryDevelopment},
		{"7zip-np", "7-Zip", "File archiver", CategoryArchive},
		{"vlc-portable", "VLC", "Multimedia player", CategoryMedia},
		{"keepassxc", "KeePassXC", "Password manager", CategorySecurity},
		{"custom-pwd", "VaultBox", "Offline password manager with encryption", CategorySecurity},
		{"custom-vid", "ClipCut", "Fast video editor and screen recorder", CategoryMedia},
		{"mystery-app", "Mystery", "A quiet minimal thing", ""},
	}
	for _, tc := range cases {
		got := InferCategories(tc.id, tc.name, tc.summary, "", "", nil, nil)
		if tc.want == "" {
			if len(got) != 0 {
				t.Fatalf("InferCategories(%q) = %v, want empty", tc.id, got)
			}
			continue
		}
		if len(got) == 0 || got[0] != tc.want {
			t.Fatalf("InferCategories(%q) = %v, want [%s]", tc.id, got, tc.want)
		}
	}

	// 2. ParseScoopManifest 自动推断分类
	rawScoop := `{"version":"2.47.0","description":"Fast version control","url":"https://example.com/git.zip","bin":"git.exe"}`
	pkg, err := ParseScoopManifest([]byte(rawScoop), "git.json", "git.json")
	if err != nil {
		t.Fatalf("ParseScoopManifest failed: %v", err)
	}
	if len(pkg.Categories) != 1 || pkg.Categories[0] != CategoryDevelopment {
		t.Fatalf("expected Development category on Scoop git manifest, got %v", pkg.Categories)
	}

	// 3. 旧 Scoop 缓存无 categories 字段时，ListCatalogItems 自动补全分类
	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	src, err := catSvc.SaveSource(SourceConfig{
		ID:       "legacy-scoop",
		Name:     "Legacy Scoop",
		Kind:     SourceKindScoop,
		Location: "ScoopInstaller/Main",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := catSvc.store.SaveCache(CachedCatalog{
		SourceID:   src.ID,
		SourceName: src.Name,
		SourceKind: SourceKindScoop,
		Packages: []CatalogEntry{
			{ID: "ffmpeg", Name: "FFmpeg", Version: "7.0", Summary: "Audio and video converter"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	items, err := catSvc.ListCatalogItems(nil)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListCatalogItems got %+v err=%v", items, err)
	}
	if len(items[0].Entry.Categories) != 1 || items[0].Entry.Categories[0] != CategoryMedia {
		t.Fatalf("expected legacy Scoop cache inferred Media category, got %v", items[0].Entry.Categories)
	}
}

func TestPackageSizeProbeCacheAndInstallRecord(t *testing.T) {
	// 1. ValidateNativePackage 拒绝负数 size
	badPkg := PackageManifest{
		SchemaVersion: 1,
		ID:            "bad-size",
		Name:          "BadSize",
		Artifacts: map[string]ArtifactGroup{
			"any": {Files: []ArtifactFile{{URL: "https://example.com/a.zip", Size: -10}}},
		},
	}
	if err := ValidateNativePackage(&badPkg); err == nil {
		t.Fatalf("expected validation error for negative file size")
	}

	// 2. HTTP HEAD + HEAD 405 Range 回退探测 + 本地缓存命中与版本失效
	zipPayload := createZipBytes(t, map[string]string{"app/app.exe": "hello-portable-binary"})
	var headCalls, rangeCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/head.zip":
			if r.Method == http.MethodHead {
				headCalls++
				w.Header().Set("Content-Length", "4096")
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write(zipPayload)
		case "/range-only.zip":
			if r.Method == http.MethodHead {
				headCalls++
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if r.Header.Get("Range") == "bytes=0-0" {
				rangeCalls++
				w.Header().Set("Content-Range", "bytes 0-0/8192")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte{0})
				return
			}
			_, _ = w.Write(zipPayload)
		case "/install.zip":
			_, _ = w.Write(zipPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	setSvc := settings.NewService(storage.NewAtDir(filepath.Join(tmp, "data")))
	_ = setSvc.SaveInstallPath(filepath.Join(tmp, "apps"))
	_ = setSvc.SaveArchivePath(filepath.Join(tmp, "archives"))
	swSvc := software.NewService(setSvc)
	catSvc := NewService(setSvc, swSvc)
	catSvc.SetHTTPClient(srv.Client())

	pkgMulti := PackageManifest{
		SchemaVersion: 1,
		ID:            "multi-probe",
		Name:          "MultiProbe",
		Version:       "1.0.0",
		Artifacts: map[string]ArtifactGroup{
			"any": {Files: []ArtifactFile{
				{URL: srv.URL + "/head.zip"},
				{URL: srv.URL + "/range-only.zip"},
			}},
		},
	}
	sz, err := catSvc.ProbePackageSize(context.Background(), "src-a", pkgMulti, "")
	if err != nil || sz != 4096+8192 {
		t.Fatalf("ProbePackageSize = %d err=%v, want %d", sz, err, 4096+8192)
	}
	if headCalls != 2 || rangeCalls != 1 {
		t.Fatalf("expected 2 HEAD and 1 Range call, got head=%d range=%d", headCalls, rangeCalls)
	}

	// 二次探测同版本应直接命中本地缓存，不再发网络请求
	sz2, err := catSvc.ProbePackageSize(context.Background(), "src-a", pkgMulti, "")
	if err != nil || sz2 != 4096+8192 || headCalls != 2 || rangeCalls != 1 {
		t.Fatalf("expected cached size hit without network, got sz=%d err=%v head=%d range=%d", sz2, err, headCalls, rangeCalls)
	}

	// 版本变化后缓存失效
	if _, ok := catSvc.store.GetPackageSize("src-a", pkgMulti.ID, "2.0.0", "any"); ok {
		t.Fatalf("expected size cache invalidated on version change")
	}

	// 3. InstallPackage 下载完成后自动记录实际体积，并在 ListCatalogItems 中透出
	src, err := catSvc.SaveSource(SourceConfig{
		ID:       "src-inst",
		Name:     "Inst Src",
		Kind:     SourceKindNative,
		Location: filepath.Join(tmp, "unused"),
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pkgInst := PackageManifest{
		SchemaVersion: 1,
		ID:            "inst-app",
		Name:          "InstApp",
		Version:       "1.0.0",
		Artifacts:     map[string]ArtifactGroup{"any": {Files: []ArtifactFile{{URL: srv.URL + "/install.zip"}}}},
	}
	if err := catSvc.store.SaveCache(CachedCatalog{
		SourceID:   src.ID,
		SourceName: src.Name,
		SourceKind: SourceKindNative,
		Packages:   []CatalogEntry{pkgInst.ToCatalogEntry(true)},
	}); err != nil {
		t.Fatal(err)
	}
	if res := catSvc.InstallPackage(context.Background(), pkgInst, InstallOptions{SourceID: src.ID}, nil); res.Type != software.AddSuccess {
		t.Fatalf("InstallPackage failed: %+v", res)
	}
	items, err := catSvc.ListCatalogItems(nil)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListCatalogItems got %+v err=%v", items, err)
	}
	if items[0].Size != int64(len(zipPayload)) {
		t.Fatalf("expected ListCatalogItems Size=%d after install, got %d", len(zipPayload), items[0].Size)
	}

	// 删除源时同步清理大小缓存
	if err := catSvc.DeleteSource(src.ID); err != nil {
		t.Fatal(err)
	}
	if got := catSvc.GetCachedPackageSize(src.ID, pkgInst.ID, pkgInst.Version, "any"); got != 0 {
		t.Fatalf("expected cached size cleared on DeleteSource, got %d", got)
	}
}
