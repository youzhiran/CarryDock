package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"carrydock/internal/catalog"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/storage"
	"carrydock/internal/updater"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo/ui"
)

func createUXTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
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
}

func newUXTestApp(t *testing.T) (*App, *software.Service) {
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
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewService()
	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)
	return a, swSvc
}

func TestHomeSortTagFilterSearchAndLaunchOptions(t *testing.T) {
	a, swSvc := newUXTestApp(t)

	// 准备两款托管软件
	zipA := filepath.Join(t.TempDir(), "AlphaTool.zip")
	createUXTestZip(t, zipA, map[string]string{"AlphaTool/alpha.exe": "stub"})
	if res := swSvc.AddSoftwareFromFile(zipA); res.Type != software.AddSuccess {
		t.Fatalf("add AlphaTool failed: %+v", res)
	}
	zipB := filepath.Join(t.TempDir(), "BetaUtil.zip")
	createUXTestZip(t, zipB, map[string]string{"BetaUtil/beta.exe": "stub"})
	if res := swSvc.AddSoftwareFromFile(zipB); res.Type != software.AddSuccess {
		t.Fatalf("add BetaUtil failed: %+v", res)
	}

	managed, err := swSvc.LoadManagedSoftware()
	if err != nil || len(managed) != 2 {
		t.Fatalf("expected 2 managed apps, got len=%d err=%v", len(managed), err)
	}

	// 为 BetaUtil 配置标签、备注、自定义工作目录与管理员提权
	if err := swSvc.UpdateSoftwareLaunchSettings(managed[1].ID, software.LaunchConfigUpdate{
		ApplyProfile: true,
		RunAsAdmin:   true,
		WorkDir:      `%INSTALL_DIR%`,
		Tags:         []string{"网络", "Dev"},
		Notes:        "抓包调试专用",
	}); err != nil {
		t.Fatalf("UpdateSoftwareLaunchSettings failed: %v", err)
	}

	reloaded, err := swSvc.LoadManagedSoftware()
	if err != nil || len(reloaded) != 2 {
		t.Fatalf("reload managed failed: len=%d err=%v", len(reloaded), err)
	}
	a.managed = reloaded

	// 模拟启动 BetaUtil 并捕获 LaunchOptions
	var capturedOpts winutil.LaunchOptions
	a.launchFunc = func(exePath, fallbackWorkDir string, opts winutil.LaunchOptions) error {
		capturedOpts = opts
		return nil
	}

	var beta model.Software
	for _, sw := range a.managed {
		if sw.Name == "BetaUtil" {
			beta = sw
			break
		}
	}
	a.launchSoftware(beta, "")
	if !capturedOpts.RunAsAdmin {
		t.Fatal("expected RunAsAdmin=true passed to launchFunc")
	}
	if !winutil.SamePath(capturedOpts.WorkDir, beta.InstallPath) {
		t.Fatalf("expected WorkDir=%q, got %q", beta.InstallPath, capturedOpts.WorkDir)
	}

	// 最近使用 / 最常使用排序应将刚启动的 BetaUtil 排在首位
	a.homeSort = homeSortRecent
	visRecent, _ := a.visibleHomeItems()
	if len(visRecent) != 2 || visRecent[0].Name != "BetaUtil" {
		t.Fatalf("expected BetaUtil first in Recent sort, got %+v", visRecent)
	}
	a.homeSort = homeSortFrequent
	visFreq, _ := a.visibleHomeItems()
	if len(visFreq) != 2 || visFreq[0].Name != "BetaUtil" {
		t.Fatalf("expected BetaUtil first in Frequent sort, got %+v", visFreq)
	}

	// 标签筛选
	a.homeTagFilter = "dev"
	visTagged, _ := a.visibleHomeItems()
	if len(visTagged) != 1 || visTagged[0].Name != "BetaUtil" {
		t.Fatalf("expected only BetaUtil under tag filter 'dev', got %d", len(visTagged))
	}

	// 备注拼音首字母搜索（抓包 -> zb）
	a.homeTagFilter = ""
	a.searchQuery.Set("zb")
	visSearch, _ := a.visibleHomeItems()
	if len(visSearch) != 1 || visSearch[0].Name != "BetaUtil" {
		t.Fatalf("expected BetaUtil matched by notes pinyin 'zb', got %d", len(visSearch))
	}

	// 开机自启默认关闭
	if a.setAutoStart.Peek() {
		t.Fatal("expected setAutoStart signal to default to false")
	}
	a.WaitBackground()
}

func TestCatalogDetailRendersReleaseNotesPreview(t *testing.T) {
	a, _ := newUXTestApp(t)
	tt := ui.NewTester(a.View, 1080, 720)

	pkg := catalog.PackageManifest{
		SchemaVersion:      1,
		ID:                 "demo-cli",
		Name:               "Demo CLI",
		Version:            "2.0.0",
		Summary:            "Demo tool",
		LatestReleaseNotes: "### Highlights\n- Faster startup\n- New dark icons",
		LatestReleaseURL:   "https://github.com/example/demo/releases/tag/v2.0.0",
		Artifacts: map[string]catalog.ArtifactGroup{
			catalog.HostArch(): {
				Files: []catalog.ArtifactFile{{URL: "https://example.com/demo.zip"}},
			},
		},
	}

	a.openCatalogPackageDetail("demo-src", "Demo Source", pkg, nil)
	tt.Frame()

	if !tt.HasText("版本更新日志") {
		t.Fatalf("expected release notes section title in catalog detail modal, got texts: %q", tt.Texts())
	}
	if !tt.HasText("Faster startup") {
		t.Fatalf("expected markdown release notes bullet content to be rendered, got texts: %q", tt.Texts())
	}
}
