package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadUpdateAppliesGitHubMirror(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.RequestURI
		_, _ = w.Write([]byte("zipdata"))
	}))
	defer srv.Close()

	svc := NewService()
	svc.SetGitHubMirrorFunc(func() string { return srv.URL + "/" })
	dst := filepath.Join(t.TempDir(), "upd.zip")
	origURL := "https://github.com/youzhiran/CarryDock/releases/download/v1.0.0/CarryDock.zip"
	if err := svc.DownloadUpdate(context.Background(), origURL, dst, nil); err != nil {
		t.Fatalf("DownloadUpdate with mirror failed: %v", err)
	}
	if !strings.Contains(gotPath, origURL) {
		t.Fatalf("expected mirror to receive original GitHub URL %q, got %q", origURL, gotPath)
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		local, remote string
		want          bool
	}{
		{"0.8.4+104", "v0.8.5+105", true},
		{"0.9.0+105", "v0.8.4+104", false},
		{"0.9.0+105", "v0.9.0+105", false},
		{"0.8.4", "v0.9.0", true},
		{"0.9.0", "v0.8.9", false},
		{"1.0.0", "v1.0.1", true},
		{"0.9.7+112", "v0.9.8-beta.1+113", true},
		{"0.9.7+112", "v0.9.7+113-beta", true},
		{"0.9.8+113-beta.1", "v0.9.8+113-beta.2", true},
		{"0.9.8+113-beta.2", "v0.9.8+113", true},
		{"0.9.8+113", "v0.9.8+113-beta.2", false},
		{"0.9.8-beta.2", "v0.9.8-beta.10", true},
		{"0.9.8-rc2", "v0.9.8-rc10", true},
		{"0.9.8-alpha.1", "v0.9.8-beta.1", true},
		{"0.9.8-beta.1", "v0.9.8-rc.1", true},
		{"0.9.8-rc.1", "v0.9.8", true},
		{"0.9.8", "v0.9.8-rc.1", false},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.local, tc.remote); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.local, tc.remote, got, tc.want)
		}
	}
}

func TestCleanupLegacyFiles(t *testing.T) {
	appDir := t.TempDir()

	// 模拟旧版 Flutter v0.8.4 完整目录结构与新版本文件、用户数据共存
	mustWrite := func(rel string, content []byte) {
		t.Helper()
		full := filepath.Join(appDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustExist := func(rel string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s to remain, got err: %v", rel, err)
		}
	}
	mustNotExist := func(rel string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be deleted, stat err=%v", rel, err)
		}
	}

	for _, name := range legacyRootFiles {
		mustWrite(name, []byte("legacy"))
	}
	for _, name := range legacyDataFiles {
		mustWrite("data/"+name, []byte("legacy-data"))
	}
	mustWrite("data/flutter_assets/AssetManifest.bin", []byte("manifest"))
	mustWrite("data/flutter_assets/fonts/MaterialIcons-Regular.otf", []byte("font"))
	mustWrite("update_script.bat", []byte("@echo off\r\necho CarryDock Auto Update Script\r\n"))
	mustWrite("config_backup.bin", []byte(`{"install_path":"D:\\Portable"}`))
	mustWrite("CarryDock.exe.update.bak", []byte("old-exe-bak"))

	// 应保留的文件与目录
	mustWrite("CarryDock.exe", []byte("mz"))
	mustWrite("data/app_data.json", []byte(`{"install_path":"D:\\Portable"}`))
	mustWrite("data/app_data.lock", []byte(""))
	mustWrite("data/carrydock.log", []byte("log line"))
	mustWrite("~archives/demo.zip", []byte("zip"))
	mustWrite("~archives/software_list.json", []byte("[]"))
	mustWrite("custom_user_file.txt", []byte("keep"))
	mustWrite("custom_dir/keep.txt", []byte("keep"))

	removed := CleanupLegacyFiles(appDir)
	if len(removed) == 0 {
		t.Fatal("expected legacy files to be removed")
	}

	for _, name := range legacyRootFiles {
		mustNotExist(name)
	}
	for _, name := range legacyDataFiles {
		mustNotExist("data/" + name)
	}
	for _, name := range legacyDataDirs {
		mustNotExist("data/" + name)
	}
	mustNotExist("update_script.bat")
	mustNotExist("config_backup.bin")
	mustNotExist("CarryDock.exe.update.bak")

	mustExist("CarryDock.exe")
	mustExist("data/app_data.json")
	mustExist("data/app_data.lock")
	mustExist("data/carrydock.log")
	mustExist("~archives/demo.zip")
	mustExist("~archives/software_list.json")
	mustExist("custom_user_file.txt")
	mustExist("custom_dir/keep.txt")

	// 无特征的非 CarryDock 脚本和二进制文件不得被误删
	cleanDir := t.TempDir()
	writeClean := func(rel string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(cleanDir, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeClean("update_script.bat", []byte("@echo off\necho custom user script\n"))
	writeClean("config_backup.bin", []byte{0x01, 0x02, 0x03, 0x04})

	if got := CleanupLegacyFiles(cleanDir); len(got) != 0 {
		t.Fatalf("expected non-CarryDock files to be preserved, removed=%v", got)
	}
	if _, err := os.Stat(filepath.Join(cleanDir, "update_script.bat")); err != nil {
		t.Fatalf("user update_script.bat should remain: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cleanDir, "config_backup.bin")); err != nil {
		t.Fatalf("user config_backup.bin should remain: %v", err)
	}

	// 单独存在含 CarryDock 配置键的 config_backup.bin 应被清理
	writeClean("config_backup.bin", []byte(`{"install_path":"D:\\Apps"}`))
	got := CleanupLegacyFiles(cleanDir)
	if len(got) != 1 || got[0] != "config_backup.bin" {
		t.Fatalf("expected CarryDock config_backup.bin to be cleaned, got %v", got)
	}
}

func TestBuildUpdateScript(t *testing.T) {
	script := buildUpdateScript(updateScriptParams{
		AppDir:     `D:\测试 100% 目录\CarryDock\`,
		SourceDir:  `C:\Users\中文 用户\AppData\Local\Temp\carrydock_update_1\pkg\CarryDock\`,
		OldExeName: "carrydock.exe",
		NewExeName: "CarryDock.exe",
		TempDir:    `C:\Users\中文 用户\AppData\Local\Temp\carrydock_update_1\`,
		ZipPath:    `C:\Users\中文 用户\AppData\Local\Temp\carrydock-v0.9.1+106.zip`,
		OldPID:     4242,
	})

	// 必须全部使用 CRLF
	withoutCRLF := strings.ReplaceAll(script, "\r\n", "")
	if strings.Contains(withoutCRLF, "\n") {
		t.Fatal("expected all line endings in update script to be CRLF")
	}

	required := []string{
		"@echo off",
		"chcp 65001 >nul",
		`set "appDir=D:\测试 100%% 目录\CarryDock"`,
		`set "srcDir=C:\Users\中文 用户\AppData\Local\Temp\carrydock_update_1\pkg\CarryDock"`,
		`set "oldExeName=carrydock.exe"`,
		`set "exeName=CarryDock.exe"`,
		`set "oldPid=4242"`,
		`tasklist /FI "PID eq %oldPid%" 2>nul | find "%oldPid%" >nul`,
		`taskkill /PID %oldPid% /F >nul 2>nul`,
		`Get-Process -ErrorAction SilentlyContinue`,
		`move /y "%appDir%\%oldExeName%" "%appDir%\%oldExeName%.update.bak" >nul`,
		`robocopy "%srcDir%" "%appDir%" /E /XD data ~archives /R:5 /W:1 >nul`,
		`if %errorlevel% GEQ 8 (`,
		`move /y "%appDir%\%oldExeName%.update.bak" "%appDir%\%oldExeName%" >nul`,
		`if exist "%appDir%\flutter_windows.dll" del /f /q "%appDir%\flutter_windows.dll" 2>nul`,
		`if exist "%appDir%\data\app.so" del /f /q "%appDir%\data\app.so" 2>nul`,
		`if exist "%appDir%\data\flutter_assets" rmdir /s /q "%appDir%\data\flutter_assets" 2>nul`,
		`findstr /C:"CarryDock Auto Update Script" "%appDir%\update_script.bat" >nul 2>nul`,
		`start "" /D "%appDir%" "%appDir%\%exeName%"`,
		`if exist "%zipPath%" del /f /q "%zipPath%" 2>nul`,
		`start /b "" cmd.exe /c "timeout /t 2 /nobreak >nul & rmdir /s /q "%tempDir%" 2>nul"`,
	}
	for _, want := range required {
		if !strings.Contains(script, want) {
			t.Errorf("update script missing %q", want)
		}
	}

	// 不得包含删除用户数据的语句
	for _, forbidden := range []string{"app_data.json", "app_data.lock", "~archives\\"} {
		if strings.Contains(script, forbidden) {
			t.Errorf("update script should not reference %q", forbidden)
		}
	}

	// ZipPath 为空时不生成 zipPath 删除命令
	noZipScript := buildUpdateScript(updateScriptParams{
		AppDir:     `D:\CarryDock`,
		SourceDir:  `C:\Temp\pkg`,
		OldExeName: "CarryDock.exe",
		NewExeName: "CarryDock.exe",
		TempDir:    `C:\Temp\upd`,
	})
	if strings.Contains(noZipScript, "zipPath") {
		t.Error("expected no zipPath cleanup when ZipPath is empty")
	}
}

func TestFindDirWithExe(t *testing.T) {
	// 1. 平铺结构：extractDir/CarryDock.exe
	flatRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(flatRoot, "CarryDock.exe"), []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findDirWithExe(flatRoot); got != flatRoot {
		t.Fatalf("flat findDirWithExe = %q, want %q", got, flatRoot)
	}

	// 2. 单层子目录结构：extractDir/CarryDock/CarryDock.exe
	nestedRoot := t.TempDir()
	nestedSub := filepath.Join(nestedRoot, "CarryDock")
	if err := os.MkdirAll(nestedSub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedSub, "CarryDock.exe"), []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findDirWithExe(nestedRoot); got != nestedSub {
		t.Fatalf("nested findDirWithExe = %q, want %q", got, nestedSub)
	}

	// 3. 无 exe 目录
	emptyRoot := t.TempDir()
	if got := findDirWithExe(emptyRoot); got != "" {
		t.Fatalf("empty findDirWithExe = %q, want empty", got)
	}
}

func TestCheckForUpdateWithMockEndpoint(t *testing.T) {
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch mode {
		case "newer":
			_, _ = w.Write([]byte(`{
				"tag_name": "v99.0.0+9999",
				"body": "新版本更新日志",
				"assets": [
					{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/CarryDock.zip"}
				]
			}`))
		case "uptodate":
			_, _ = w.Write([]byte(`{
				"tag_name": "v0.0.1+0",
				"body": "旧版本",
				"assets": [
					{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/CarryDock.zip"}
				]
			}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message": "internal server error"}`))
		}
	}))
	defer srv.Close()

	svc := NewServiceWithEndpoint(srv.URL, srv.Client())

	mode = "newer"
	hasUpdate, info, err := svc.CheckForUpdate(context.Background(), false)
	if err != nil {
		t.Fatalf("CheckForUpdate(newer) unexpected error: %v", err)
	}
	if !hasUpdate || info == nil || info.Version != "v99.0.0+9999" || info.Changelog != "新版本更新日志" {
		t.Fatalf("unexpected newer result: hasUpdate=%v info=%+v", hasUpdate, info)
	}

	mode = "uptodate"
	hasUpdate, info, err = svc.CheckForUpdate(context.Background(), false)
	if err != nil {
		t.Fatalf("CheckForUpdate(uptodate) unexpected error: %v", err)
	}
	if hasUpdate || info == nil {
		t.Fatalf("expected up-to-date result, got hasUpdate=%v info=%+v", hasUpdate, info)
	}

	mode = "error"
	hasUpdate, info, err = svc.CheckForUpdate(context.Background(), false)
	if err == nil || hasUpdate || info != nil {
		t.Fatalf("expected error result, got hasUpdate=%v info=%+v err=%v", hasUpdate, info, err)
	}
}

func TestFetchLatestAndTagReleaseNotes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/releases/latest":
			_, _ = w.Write([]byte(`{
				"tag_name": "v0.9.5+110",
				"body": "### 新增\n- **Markdown** 支持",
				"published_at": "2026-12-01T10:00:00Z",
				"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v0.9.5%2B110",
				"assets": []
			}`))
		case "/releases/tags/v0.9.4+109":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message": "Not Found"}`))
		case "/releases/tags/0.9.4+109":
			_, _ = w.Write([]byte(`{
				"tag_name": "0.9.4+109",
				"body": "- 历史版本修复",
				"published_at": "2026-11-28T08:00:00Z",
				"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/0.9.4%2B109",
				"assets": []
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	svc := NewServiceWithEndpoint(srv.URL+"/releases/latest", srv.Client())

	latest, err := svc.FetchLatestRelease(context.Background())
	if err != nil {
		t.Fatalf("FetchLatestRelease failed: %v", err)
	}
	if latest.Version != "v0.9.5+110" || latest.PublishedAt != "2026-12-01" || !strings.Contains(latest.Changelog, "**Markdown**") || latest.HTMLURL == "" {
		t.Fatalf("unexpected FetchLatestRelease result: %+v", latest)
	}

	tagged, err := svc.FetchReleaseByTag(context.Background(), "0.9.4+109")
	if err != nil {
		t.Fatalf("FetchReleaseByTag fallback failed: %v", err)
	}
	if tagged.Version != "0.9.4+109" || tagged.Changelog != "- 历史版本修复" || tagged.PublishedAt != "2026-11-28" {
		t.Fatalf("unexpected FetchReleaseByTag result: %+v", tagged)
	}
}

func TestFilterNewerReleasesAndCompareVersions(t *testing.T) {
	if !IsSameVersion("0.9.7+112", "v0.9.7+112") {
		t.Fatalf("expected IsSameVersion to ignore v prefix")
	}
	if IsSameVersion("0.9.7+112", "v0.9.6+111") {
		t.Fatalf("expected different versions not to match")
	}

	releases := []ReleaseInfo{
		{Version: "v0.9.1+101", Changelog: "日志 101"},
		{Version: "v0.9.3+103", Changelog: "日志 103"},
		{Version: "v0.9.0+100", Changelog: "当前 100"},
		{Version: "v0.9.2+102", Changelog: "日志 102"},
		{Version: "v0.8.9+99", Changelog: "更早 99"},
		{Version: "0.9.2+102", Changelog: "重复 102"},
	}

	pending := FilterNewerReleases("0.9.0+100", releases)
	if len(pending) != 3 {
		t.Fatalf("expected 3 newer releases (103,102,101), got %d: %+v", len(pending), pending)
	}
	wantOrder := []string{"v0.9.3+103", "v0.9.2+102", "v0.9.1+101"}
	for i, want := range wantOrder {
		if pending[i].Version != want {
			t.Fatalf("pending[%d] = %q, want %q", i, pending[i].Version, want)
		}
	}
}

func TestFetchReleasesAndMultiVersionCheckForUpdate(t *testing.T) {
	var hitPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitPaths = append(hitPaths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/releases" {
			_, _ = w.Write([]byte(`[
				{
					"tag_name": "v99.4.0+9904-beta",
					"body": "预发布版本不应包含",
					"published_at": "2026-12-15T10:00:00Z",
					"prerelease": true,
					"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/beta.zip"}]
				},
				{
					"tag_name": "v99.3.0+9903",
					"body": "### 9903 更新\n- 特性 103",
					"published_at": "2026-12-13T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.3.0%2B9903",
					"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/103.zip"}]
				},
				{
					"tag_name": "v99.2.0+9902",
					"body": "### 9902 更新\n- 特性 102",
					"published_at": "2026-12-12T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.2.0%2B9902",
					"assets": []
				},
				{
					"tag_name": "v99.1.0+9901",
					"body": "### 9901 更新\n- 特性 101",
					"published_at": "2026-12-11T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.1.0%2B9901",
					"assets": []
				},
				{
					"tag_name": "v0.0.1+1",
					"body": "历史旧版本",
					"published_at": "2026-01-01T10:00:00Z",
					"assets": []
				},
				{
					"tag_name": "v99.9.0+9999",
					"body": "草稿版本不应包含",
					"draft": true,
					"assets": []
				}
			]`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	svc := NewServiceWithEndpoint(srv.URL+"/releases/latest", srv.Client())
	res, err := svc.CheckForUpdateDetail(context.Background(), false)
	if err != nil {
		t.Fatalf("CheckForUpdateDetail failed: %v", err)
	}
	if len(hitPaths) != 1 || hitPaths[0] != "/releases?per_page=20" {
		t.Fatalf("expected single request to /releases?per_page=20, got %v", hitPaths)
	}
	if !res.HasUpdate || res.Latest == nil || res.Latest.Version != "v99.3.0+9903" {
		t.Fatalf("unexpected latest update: %+v", res)
	}
	if len(res.Releases) != 4 {
		t.Fatalf("expected 4 published releases (excluding draft/prerelease), got %d", len(res.Releases))
	}
	if len(res.Pending) != 3 || len(res.Latest.IncludedUpdates) != 3 {
		t.Fatalf("expected 3 pending updates (9903,9902,9901), got pending=%d included=%d", len(res.Pending), len(res.Latest.IncludedUpdates))
	}
	wantPending := []string{"v99.3.0+9903", "v99.2.0+9902", "v99.1.0+9901"}
	for i, want := range wantPending {
		if res.Latest.IncludedUpdates[i].Version != want {
			t.Fatalf("IncludedUpdates[%d] = %q, want %q", i, res.Latest.IncludedUpdates[i].Version, want)
		}
	}
}

func TestCheckForUpdateWithPrereleaseOptions(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/releases" {
			_, _ = w.Write([]byte(body))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	svc := NewServiceWithEndpoint(srv.URL+"/releases/latest", srv.Client())

	// 场景 1：同时存在更新的测试版与更新的正式版，以及草稿
	body = `[
		{
			"tag_name": "v99.4.0+9904-beta",
			"body": "### 9904 测试版\n- 实验特性",
			"published_at": "2026-12-15T10:00:00Z",
			"prerelease": true,
			"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/beta.zip"}]
		},
		{
			"tag_name": "v99.3.0+9903",
			"body": "### 9903 正式版",
			"published_at": "2026-12-13T10:00:00Z",
			"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/103.zip"}]
		},
		{
			"tag_name": "v0.0.1+1",
			"body": "旧版本",
			"published_at": "2026-01-01T10:00:00Z",
			"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/old.zip"}]
		},
		{
			"tag_name": "v99.9.0+9999",
			"body": "草稿不应出现",
			"draft": true,
			"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/draft.zip"}]
		}
	]`

	stableRes, err := svc.CheckForUpdateWithOptions(context.Background(), CheckOptions{IncludePrerelease: false})
	if err != nil {
		t.Fatalf("CheckForUpdateWithOptions(stable) failed: %v", err)
	}
	if !stableRes.HasUpdate || stableRes.Latest == nil || stableRes.Latest.Version != "v99.3.0+9903" || stableRes.Latest.Prerelease {
		t.Fatalf("expected stable v99.3.0+9903 when prerelease disabled, got %+v", stableRes)
	}
	if len(stableRes.Releases) != 2 {
		t.Fatalf("expected 2 stable releases, got %d", len(stableRes.Releases))
	}

	betaRes, err := svc.CheckForUpdateWithOptions(context.Background(), CheckOptions{IncludePrerelease: true})
	if err != nil {
		t.Fatalf("CheckForUpdateWithOptions(prerelease) failed: %v", err)
	}
	if !betaRes.HasUpdate || betaRes.Latest == nil || betaRes.Latest.Version != "v99.4.0+9904-beta" || !betaRes.Latest.Prerelease {
		t.Fatalf("expected prerelease v99.4.0+9904-beta when prerelease enabled, got %+v", betaRes)
	}
	if len(betaRes.Releases) != 3 {
		t.Fatalf("expected 3 non-draft releases (including prerelease), got %d", len(betaRes.Releases))
	}
	if len(betaRes.Pending) != 2 || betaRes.Pending[0].Version != "v99.4.0+9904-beta" || betaRes.Pending[1].Version != "v99.3.0+9903" {
		t.Fatalf("unexpected pending list with prerelease enabled: %+v", betaRes.Pending)
	}

	// 场景 2：仅测试版高于当前版本时，默认不提示更新，开启后提示更新
	body = `[
		{
			"tag_name": "v99.5.0-beta.1+9905",
			"body": "### 9905 测试版",
			"published_at": "2026-12-16T10:00:00Z",
			"prerelease": true,
			"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/9905.zip"}]
		},
		{
			"tag_name": "v0.0.1+1",
			"body": "旧正式版",
			"published_at": "2026-01-01T10:00:00Z",
			"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/1.zip"}]
		}
	]`

	stableOnly, err := svc.CheckForUpdateWithOptions(context.Background(), CheckOptions{IncludePrerelease: false})
	if err != nil {
		t.Fatalf("CheckForUpdateWithOptions(stable-only) failed: %v", err)
	}
	if stableOnly.HasUpdate {
		t.Fatalf("expected HasUpdate=false when only prerelease is newer and prerelease check is disabled, got %+v", stableOnly)
	}

	withBeta, err := svc.CheckForUpdateWithOptions(context.Background(), CheckOptions{IncludePrerelease: true})
	if err != nil {
		t.Fatalf("CheckForUpdateWithOptions(with-beta) failed: %v", err)
	}
	if !withBeta.HasUpdate || withBeta.Latest == nil || withBeta.Latest.Version != "v99.5.0-beta.1+9905" || !withBeta.Latest.Prerelease {
		t.Fatalf("expected prerelease update detected when enabled, got %+v", withBeta)
	}
}

func TestCompareVersionsMultiSegment(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.4.1.1028", "1.4.1.1026", 1},
		{"1.4.1.1026", "1.4.1.1028", -1},
		{"1.4.1.1026", "1.4.1.1026", 0},
		{"v1.4.1.1028", "1.4.1.1026", 1},
		{"1.4.1.1026", "1.4.1", 1},
		{"1.4.1.0", "1.4.1", 0},
		{"1.4.1.1026", "1.4.1.1026-rc.1", 1},
		{"1.4.1.1026-beta.10", "1.4.1.1026-beta.2", 1},
		{"10.0.19045.3803", "10.0.19045.3693", 1},
		{"1.2.3.4.5", "1.2.3.4.4", 1},
		{"1.2.3.4.0", "1.2.3.4", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if !IsNewerVersion("1.4.1.1026", "1.4.1.1028") {
		t.Fatalf("expected 1.4.1.1028 to be newer than 1.4.1.1026")
	}
	if !IsSameVersion("1.4.1.0", "v1.4.1") {
		t.Fatalf("expected 1.4.1.0 and v1.4.1 to be equal")
	}
}

func TestParseSHA256Checksum(t *testing.T) {
	hashA := strings.Repeat("a", 64)
	hashB := strings.Repeat("b", 64)

	multi := "# comment\n" +
		hashA + "  carrydock-v1.0.0+120.zip\r\n" +
		hashB + " *other.zip\n"
	got, err := ParseSHA256Checksum(multi, "carrydock-v1.0.0+120.zip")
	if err != nil || got != hashA {
		t.Fatalf("GNU format got (%q, %v), want %q", got, err, hashA)
	}

	bsd := "SHA256 (carrydock-v1.0.0+120.zip) = " + strings.ToUpper(hashA) + "\n"
	got, err = ParseSHA256Checksum(bsd, "carrydock-v1.0.0+120.zip")
	if err != nil || got != hashA {
		t.Fatalf("BSD format got (%q, %v), want %q", got, err, hashA)
	}

	bare := "\uFEFF" + hashB + "\r\n"
	got, err = ParseSHA256Checksum(bare, "carrydock-v1.0.0+120.zip")
	if err != nil || got != hashB {
		t.Fatalf("bare format got (%q, %v), want %q", got, err, hashB)
	}

	if _, err := ParseSHA256Checksum(multi, "nonexistent.zip"); err == nil {
		t.Fatal("expected error when asset is absent from checksum file")
	}
}

func TestReleaseInfoPicksChecksumAssetAndDownloadAndVerifyUpdate(t *testing.T) {
	zipPayload := []byte("fake-carrydock-zip-payload")
	sum := sha256.Sum256(zipPayload)
	validHex := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{
				"tag_name": "v99.9.0+999",
				"name": "v99.9.0+999",
				"assets": [
					{"name": "SHA256SUMS.txt", "browser_download_url": "` + srv.URL + `/dl/SHA256SUMS.txt"},
					{"name": "carrydock-v99.9.0+999.zip", "browser_download_url": "` + srv.URL + `/dl/carrydock-v99.9.0+999.zip"}
				]
			}]`))
		case "/dl/carrydock-v99.9.0+999.zip":
			_, _ = w.Write(zipPayload)
		case "/dl/SHA256SUMS.txt":
			_, _ = w.Write([]byte(validHex + "  carrydock-v99.9.0+999.zip\n"))
		case "/dl/BAD_SHA256SUMS.txt":
			_, _ = w.Write([]byte(strings.Repeat("0", 64) + "  carrydock-v99.9.0+999.zip\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	svc := NewServiceWithEndpoint(srv.URL+"/releases", srv.Client())
	res, err := svc.CheckForUpdateDetail(context.Background(), false)
	if err != nil {
		t.Fatalf("CheckForUpdateDetail failed: %v", err)
	}
	if res.Latest == nil {
		t.Fatal("expected Latest release info")
	}
	if res.Latest.AssetName != "carrydock-v99.9.0+999.zip" {
		t.Fatalf("AssetName = %q, want carrydock-v99.9.0+999.zip", res.Latest.AssetName)
	}
	if res.Latest.ChecksumName != "SHA256SUMS.txt" || res.Latest.ChecksumURL == "" {
		t.Fatalf("expected SHA256SUMS.txt checksum asset, got (%q, %q)", res.Latest.ChecksumName, res.Latest.ChecksumURL)
	}

	// 1. 合法校验值应通过并保留下载文件
	goodPath := filepath.Join(t.TempDir(), "good.zip")
	if err := svc.DownloadAndVerifyUpdate(context.Background(), *res.Latest, goodPath, nil); err != nil {
		t.Fatalf("DownloadAndVerifyUpdate(valid) failed: %v", err)
	}
	if _, err := os.Stat(goodPath); err != nil {
		t.Fatalf("expected verified zip to exist: %v", err)
	}

	// 2. 校验值不匹配应报错并删除污染文件
	badInfo := *res.Latest
	badInfo.ChecksumURL = srv.URL + "/dl/BAD_SHA256SUMS.txt"
	badPath := filepath.Join(t.TempDir(), "bad.zip")
	if err := svc.DownloadAndVerifyUpdate(context.Background(), badInfo, badPath, nil); err == nil {
		t.Fatal("expected mismatch error for tampered checksum")
	}
	if _, err := os.Stat(badPath); !os.IsNotExist(err) {
		t.Fatalf("expected tampered download to be deleted, stat err=%v", err)
	}

	// 3. 旧版发行版未附带校验文件时兼容放行
	legacyInfo := *res.Latest
	legacyInfo.ChecksumURL = ""
	legacyPath := filepath.Join(t.TempDir(), "legacy.zip")
	if err := svc.DownloadAndVerifyUpdate(context.Background(), legacyInfo, legacyPath, nil); err != nil {
		t.Fatalf("DownloadAndVerifyUpdate(no checksum) failed: %v", err)
	}
}
