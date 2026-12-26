package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"carrydock/internal/catalog"
	"carrydock/internal/launcher"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/storage"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAppNativeUIViewsAndNavigation(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewService()

	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)
	a.homeNotConfigured = true

	tt := ui.NewTester(a.View, 1020, 680)

	// 1. 初始主页未配置安装路径时展示引导提示
	if !tt.HasText("尚未配置绿色软件安装目录") {
		t.Fatalf("expected unconfigured prompt on home view, got texts: %q", tt.Texts())
	}

	// 2. 点击「前往设置」切换到设置页
	if err := tt.Click("前往设置"); err != nil {
		t.Fatalf("click settings CTA failed: %v", err)
	}
	if a.page.Peek() != pageSettings {
		t.Fatalf("expected pageSettings, got %v", a.page.Peek())
	}
	if !tt.HasText("绿色软件安装目录") {
		t.Fatalf("expected settings view content, got texts: %q", tt.Texts())
	}

	// 3. 配置安装路径，返回主导航后切换到归档管理页
	installDir := filepath.Join(tmp, "Portable")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.setInstallPath.Set(installDir)
	a.saveInstallPath()
	tt.Frame()

	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click Back from settings sidebar failed: %v", err)
	}
	if a.page.Peek() != pageHome {
		t.Fatalf("expected Back to return to pageHome, got %v", a.page.Peek())
	}

	if err := tt.Click("归档管理"); err != nil {
		t.Fatalf("click Archive Manager nav failed: %v", err)
	}
	if a.page.Peek() != pageArchive {
		t.Fatalf("expected pageArchive, got %v", a.page.Peek())
	}

	if err := tt.Click("备份文件"); err != nil {
		t.Fatalf("click Backups nav failed: %v", err)
	}
	if a.page.Peek() != pageBackup {
		t.Fatalf("expected pageBackup, got %v", a.page.Peek())
	}

	// 4. 切回设置页，验证 5 连击版本解锁开发者选项
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click Settings nav failed: %v", err)
	}
	for range 5 {
		a.handleVersionTap()
	}
	tt.Frame()
	if !a.devEnabled.Peek() || !tt.HasText("开发者选项") {
		t.Fatalf("expected developer options to be unlocked after 5 taps")
	}

	// 5. 切换进入开发者选项页
	if err := tt.Click("开发者选项"); err != nil {
		t.Fatalf("click Developer Options nav failed: %v", err)
	}
	if a.page.Peek() != pageDev || !tt.HasText("图标提取测试") {
		t.Fatalf("expected developer options view, page=%v", a.page.Peek())
	}
}

type mockAppUserPath struct {
	mu      sync.Mutex
	entries []string
}

func (m *mockAppUserPath) ListUserPath() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.entries))
	copy(out, m.entries)
	return out, nil
}

func (m *mockAppUserPath) AddUserPathDirs(dirs []string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	updated, added, _ := winutil.AddDirsToPathList(m.entries, dirs)
	m.entries = updated
	return added, nil
}

func (m *mockAppUserPath) RemoveUserPathDirs(dirs []string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	updated, removed, _ := winutil.RemoveDirsFromPathList(m.entries, dirs)
	m.entries = updated
	return removed, nil
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	setSvc := settings.NewService(store)
	swSvc := software.NewService(setSvc)
	swSvc.SetUserPathManager(&mockAppUserPath{})
	updSvc := updater.NewService()
	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)
	return a
}

func TestSidebarNavIconsLeftAligned(t *testing.T) {
	a := newTestApp(t)
	a.homeNotConfigured = true

	tt := ui.NewTester(a.View, 1020, 680)
	rHome, ok1 := tt.Find("主页")
	rArch, ok2 := tt.Find("归档管理")
	rBak, ok3 := tt.Find("备份文件")
	rSet, ok4 := tt.Find("设置")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("expected all nav labels, found home=%v arch=%v bak=%v set=%v", ok1, ok2, ok3, ok4)
	}

	if math.Abs(float64(rHome.X-rArch.X)) > 1.0 || math.Abs(float64(rHome.X-rBak.X)) > 1.0 || math.Abs(float64(rHome.X-rSet.X)) > 1.0 {
		t.Fatalf("nav items should be left-aligned at same X, got home=%.1f arch=%.1f bak=%.1f set=%.1f", rHome.X, rArch.X, rBak.X, rSet.X)
	}
	if rHome.X > 60 {
		t.Fatalf("expected nav items near left edge of sidebar, got X=%.1f", rHome.X)
	}
}

func TestGridCardLongTitleDoesNotOverflow(t *testing.T) {
	a := newTestApp(t)
	a.useGrid = true
	a.homeNotConfigured = false
	a.homeLoading = false
	a.managed = []model.Software{
		{
			ID:     "long-1",
			Name:   "Office_Tool_with_runtime_v10.26.36.0_x64",
			Status: model.StatusUnknownInstall,
		},
	}

	tt := ui.NewTester(a.View, 1020, 680)
	rTitle, ok := tt.Find("Office_Tool_with_runtime_v10.26.36.0_x64")
	if !ok {
		t.Fatalf("expected grid card title in texts: %q", tt.Texts())
	}
	if rTitle.W > 150 {
		t.Fatalf("grid card title overflowed 172px card inner width (148px): got rect=%+v", rTitle)
	}
}

func TestArchiveActionIconButtonHoverContrast(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageArchive)
	a.archiveNotConfigured = false
	a.archiveLoading = false
	a.archives = []model.Software{
		{
			Name:        "demo-app.zip",
			ArchivePath: `C:\Portable\~archives\demo-app.zip`,
		},
	}

	tt := ui.NewTester(a.View, 1020, 680)
	rRestore, ok := tt.Find("还原")
	if !ok {
		t.Fatalf("expected restore icon button in archive view")
	}

	cx, cy := rRestore.X+rRestore.W/2, rRestore.Y+rRestore.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()

	if got := tt.Cursor(); got != style.CursorPointer {
		t.Fatalf("expected CursorPointer when hovering archive action button, got %v", got)
	}

	img := tt.Image()
	// 取按钮内边角像素（避开居中图标）与按钮左侧的已悬停行背景像素对比
	btnBg := img.RGBAAt(int(rRestore.X+2), int(rRestore.Y+2))
	rowBg := img.RGBAAt(int(rRestore.X-10), int(rRestore.Y+2))
	if btnBg == rowBg {
		t.Fatalf("expected visible hover highlight on archive icon button over hovered row, both got %+v", btnBg)
	}
}

func TestFontPickerDefaultPriorityUnavailableGrayedAndSystemFonts(t *testing.T) {
	a := newTestApp(t)
	a.applyInstalledFonts([]string{
		"HarmonyOS Sans SC",
		"Microsoft YaHei UI",
		"Segoe UI",
		"JetBrains Mono",
		"Wingdings",
		"@Microsoft YaHei",
	})

	// 未安装 PingFang 时默认应优先回退到鸿蒙字体
	if got := a.resolvedDefaultFont(); got != "HarmonyOS Sans SC" {
		t.Fatalf("expected resolvedDefaultFont = HarmonyOS Sans SC, got %q", got)
	}

	a.page.Set(pageSettings)
	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "外观")

	if !tt.HasText("优先顺序：PingFang → 鸿蒙 → 微软雅黑（当前：HarmonyOS Sans SC）") {
		t.Fatalf("expected default font priority description, got texts: %q", tt.Texts())
	}

	trigInfo, ok := tt.AccessByRole(ui.RolePopUpButton, "应用字体")
	if !ok {
		t.Fatalf("expected font picker popup button in accessibility tree")
	}
	tt.ClickAt(ui.Point{X: trigInfo.Bounds.X + trigInfo.Bounds.W/2, Y: trigInfo.Bounds.Y + trigInfo.Bounds.H/2})
	tt.Frame()

	// 未安装的预设字体应置灰禁用，且点击后不生效
	pfInfo, ok := tt.AccessByRole(ui.RoleListItem, "PingFang SC")
	if !ok {
		t.Fatalf("expected PingFang SC option in font popup")
	}
	if !pfInfo.Disabled {
		t.Fatalf("expected uninstalled PingFang SC option to be disabled")
	}
	tt.ClickAt(ui.Point{X: pfInfo.Bounds.X + pfInfo.Bounds.W/2, Y: pfInfo.Bounds.Y + pfInfo.Bounds.H/2})
	tt.Frame()
	if a.fontFamily.Peek() != "" {
		t.Fatalf("clicking disabled font option should not change fontFamily, got %q", a.fontFamily.Peek())
	}

	// 过滤纯符号与 @ 竖排字体，保留并展示更多系统已安装字体
	if tt.HasText("Wingdings") || tt.HasText("@Microsoft YaHei") {
		t.Fatalf("expected Wingdings and @-prefixed fonts to be filtered out, got texts: %q", tt.Texts())
	}
	if !tt.HasText("JetBrains Mono") {
		t.Fatalf("expected system font JetBrains Mono in popup, got texts: %q", tt.Texts())
	}

	// 向下滚动弹窗以保证位于底部的系统字体项在视口内可见并可点击
	tt.Scroll(ui.Point{X: pfInfo.Bounds.X + 40, Y: pfInfo.Bounds.Y + 40}, 0, 240)
	tt.Frame()

	jbInfo, ok := tt.AccessByRole(ui.RoleListItem, "JetBrains Mono")
	if !ok {
		t.Fatalf("expected JetBrains Mono option in font popup")
	}
	tt.ClickAt(ui.Point{X: jbInfo.Bounds.X + jbInfo.Bounds.W/2, Y: jbInfo.Bounds.Y + jbInfo.Bounds.H/2})
	tt.Frame()
	if a.fontFamily.Peek() != "JetBrains Mono" || a.setFontFamily != "JetBrains Mono" {
		t.Fatalf("expected fontFamily to update to JetBrains Mono, got fontFamily=%q setFontFamily=%q", a.fontFamily.Peek(), a.setFontFamily)
	}
}

func clickLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("expected element %q in view, texts: %q", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
}

func TestHomeFilterChipsAndEmptySearchState(t *testing.T) {
	a := newTestApp(t)
	exe1 := filepath.Clean(`c:\apps\7z\7zfm.exe`)
	dir1 := filepath.Clean(`c:\apps\7z`)
	exe2 := filepath.Clean(`c:\apps\everything\everything.exe`)
	dir2 := filepath.Clean(`c:\apps\everything`)
	a.exeCache[exe1] = &exeMeta{desc: "7-Zip"}
	a.altCache[dir1] = &altExecEntry{}
	a.exeCache[exe2] = &exeMeta{desc: "Everything"}
	a.altCache[dir2] = &altExecEntry{}

	a.managed = []model.Software{
		{ID: "m1", Name: "7-Zip", Status: model.StatusManaged, InstallExists: true, ExecutablePath: exe1, InstallPath: dir1},
		{ID: "m2", Name: "Everything", Status: model.StatusManaged, InstallExists: true, ExecutablePath: exe2, InstallPath: dir2},
	}
	a.unmanaged = []model.Software{
		{ID: "u1", Name: "PortableUnknown", Status: model.StatusUnknownInstall, InstallPath: filepath.Clean(`c:\apps\unknown`)},
	}

	tt := ui.NewTester(a.View, 1020, 720)

	// 1. 分段切换器：列表 -> 网格 -> 列表
	clickLabel(t, tt, "网格视图")
	if !a.useGrid || !tt.HasText("7-Zip") || !tt.HasText("PortableUnknown") {
		t.Fatalf("expected grid mode to stay visible with managed & unmanaged cards, useGrid=%v", a.useGrid)
	}
	clickLabel(t, tt, "列表视图")
	if a.useGrid {
		t.Fatalf("expected list mode after clicking list segment")
	}

	// 2. 状态筛选胶囊：仅未托管 / 仅已托管
	clickLabel(t, tt, "未托管")
	if !tt.HasText("PortableUnknown") || tt.HasText("7-Zip") {
		t.Fatalf("expected only unmanaged items under unmanaged filter, texts: %q", tt.Texts())
	}

	clickLabel(t, tt, "已托管")
	if !tt.HasText("7-Zip") || !tt.HasText("Everything") || tt.HasText("PortableUnknown") {
		t.Fatalf("expected only managed items under managed filter, texts: %q", tt.Texts())
	}

	// 3. 无匹配结果空状态 + 点击「清除筛选」还原
	a.searchQuery.Set("nonexistent-tool-xyz")
	tt.Frame()
	if !tt.HasText("没有匹配的项目") {
		t.Fatalf("expected empty search state message, got texts: %q", tt.Texts())
	}
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatalf("click clear filter failed: %v", err)
	}
	tt.Frame()
	if a.searchQuery.Peek() != "" || a.homeFilter != homeFilterAll {
		t.Fatalf("expected filter & search reset, got search=%q filter=%q", a.searchQuery.Peek(), a.homeFilter)
	}
	if !tt.HasText("7-Zip") || !tt.HasText("PortableUnknown") {
		t.Fatalf("expected all items restored after clearing filter, texts: %q", tt.Texts())
	}
}

func TestArchiveSearchAndLinkedFilter(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageArchive)
	a.archives = []model.Software{
		{Name: "Alpha.zip", ArchivePath: `C:\Arch\Alpha.zip`},
		{Name: "Beta.7z", ArchivePath: `C:\Arch\Beta.7z`},
	}
	a.backups = []model.Software{
		{Name: "Alpha_bak.zip", ArchivePath: `C:\Bak\Alpha_bak.zip`, IsBackupArchive: true},
		{Name: "Linked_bak.zip", ArchivePath: `C:\Bak\Linked_bak.zip`, IsBackupArchive: true},
	}
	a.linkedPaths = map[string]bool{
		normalizePathKey(`C:\Arch\Alpha.zip`):     true,
		normalizePathKey(`C:\Bak\Linked_bak.zip`): true,
	}

	tt := ui.NewTester(a.View, 1020, 720)

	// 0. 归档管理页仅显示归档文件，不混入备份文件
	if !tt.HasText("Alpha.zip") || !tt.HasText("Beta.7z") || tt.HasText("Alpha_bak.zip") {
		t.Fatalf("expected only archives on pageArchive, texts: %q", tt.Texts())
	}

	// 1. 归档页「已关联」筛选
	clickLabel(t, tt, "已关联")
	if !tt.HasText("Alpha.zip") || tt.HasText("Beta.7z") {
		t.Fatalf("expected only linked archives, texts: %q", tt.Texts())
	}

	// 2. 归档页「未关联」筛选
	clickLabel(t, tt, "未关联")
	if !tt.HasText("Beta.7z") || tt.HasText("Alpha.zip") || tt.HasText("Alpha_bak.zip") {
		t.Fatalf("expected only unlinked archives, texts: %q", tt.Texts())
	}

	// 3. 归档页搜索无结果 -> 清除筛选还原
	a.archiveSearch.Set("no-such-archive")
	tt.Frame()
	if !tt.HasText("没有匹配的项目") {
		t.Fatalf("expected archive empty search prompt, got texts: %q", tt.Texts())
	}
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatalf("click clear archive filter failed: %v", err)
	}
	tt.Frame()
	if a.archiveSearch.Peek() != "" || a.archiveFilter != archiveFilterAll {
		t.Fatalf("expected archive search & filter reset, got search=%q filter=%q", a.archiveSearch.Peek(), a.archiveFilter)
	}
	if !tt.HasText("Alpha.zip") || !tt.HasText("Beta.7z") {
		t.Fatalf("expected all archives visible after clear, texts: %q", tt.Texts())
	}

	// 4. 切换到备份文件页，验证仅显示备份文件及独立搜索/筛选状态
	a.page.Set(pageBackup)
	tt.Frame()
	if !tt.HasText("Alpha_bak.zip") || !tt.HasText("Linked_bak.zip") || tt.HasText("Alpha.zip") {
		t.Fatalf("expected only backups on pageBackup, texts: %q", tt.Texts())
	}

	clickLabel(t, tt, "已关联")
	if !tt.HasText("Linked_bak.zip") || tt.HasText("Alpha_bak.zip") {
		t.Fatalf("expected only linked backups, texts: %q", tt.Texts())
	}

	clickLabel(t, tt, "未关联")
	if !tt.HasText("Alpha_bak.zip") || tt.HasText("Linked_bak.zip") {
		t.Fatalf("expected only unlinked backups, texts: %q", tt.Texts())
	}

	a.backupSearch.Set("no-such-backup")
	tt.Frame()
	if !tt.HasText("没有匹配的项目") {
		t.Fatalf("expected backup empty search prompt, got texts: %q", tt.Texts())
	}
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatalf("click clear backup filter failed: %v", err)
	}
	tt.Frame()
	if a.backupSearch.Peek() != "" || a.backupFilter != archiveFilterAll {
		t.Fatalf("expected backup search & filter reset, got search=%q filter=%q", a.backupSearch.Peek(), a.backupFilter)
	}
	if !tt.HasText("Alpha_bak.zip") || !tt.HasText("Linked_bak.zip") {
		t.Fatalf("expected all backups visible after clear, texts: %q", tt.Texts())
	}
}

func TestGlobalKeyboardShortcuts(t *testing.T) {
	a := newTestApp(t)
	a.managed = []model.Software{
		{ID: "m1", Name: "ToolOne", Status: model.StatusManaged, InstallExists: false, InstallPath: `c:\apps\toolone`},
	}
	a.backups = []model.Software{
		{Name: "ToolOne-20261123_131205.zip", ArchivePath: `C:\Bak\ToolOne-20261123_131205.zip`, IsBackupArchive: true},
	}

	tt := ui.NewTester(a.View, 1020, 720)

	// Ctrl+B 收起/展开侧边栏
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if a.sidebarOpen.Peek() {
		t.Fatalf("expected Ctrl+B to collapse sidebar")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if !a.sidebarOpen.Peek() {
		t.Fatalf("expected second Ctrl+B to expand sidebar")
	}

	// Ctrl+F 聚焦主页搜索框
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !tt.Focused(a.tr().HomeSearchPlaceholder) {
		t.Fatalf("expected Ctrl+F to focus home search box")
	}

	// 备份文件页 Ctrl+F 聚焦备份搜索框
	a.page.Set(pageBackup)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !tt.Focused(a.tr().BackupSearchPlaceholder) {
		t.Fatalf("expected Ctrl+F to focus backup search box")
	}

	// Ctrl+1 / Ctrl+2 / Ctrl+3 / Ctrl+4 切换页面
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if a.page.Peek() != pageHome {
		t.Fatalf("expected Ctrl+1 to navigate to pageHome, got %v", a.page.Peek())
	}

	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if a.page.Peek() != pageArchive {
		t.Fatalf("expected Ctrl+2 to navigate to pageArchive, got %v", a.page.Peek())
	}

	tt.Key(ui.Cmd, ui.Key3)
	tt.Frame()
	if a.page.Peek() != pageBackup {
		t.Fatalf("expected Ctrl+3 to navigate to pageBackup, got %v", a.page.Peek())
	}

	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	if a.page.Peek() != pageSettings {
		t.Fatalf("expected Ctrl+4 to navigate to pageSettings, got %v", a.page.Peek())
	}
}

func TestSettingsAboutLinks(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "关于与日志")
	tt.Frame()

	if !tt.HasText("carrydock.devyi.com") || !tt.HasText("github.com/youzhiran/CarryDock") {
		t.Fatalf("expected website & GitHub display URLs in Settings About card, got texts: %q", tt.Texts())
	}

	clickLabel(t, tt, "官方网站")
	clickLabel(t, tt, "GitHub 仓库")

	want := []string{version.WebsiteURL, version.GitHubURL}
	if got := tt.OpenedURLs(); !slices.Equal(got, want) {
		t.Fatalf("expected opened URLs %v, got %v", want, got)
	}
}

func TestSoftwareContextMenuIcons(t *testing.T) {
	menuIcons := []struct {
		name string
		icon *mygo.MenuIcon
	}{
		{"menuIconPlay", menuIconPlay},
		{"menuIconFolder", menuIconFolder},
		{"menuIconEdit", menuIconEdit},
		{"menuIconRestore", menuIconRestore},
		{"menuIconPin", menuIconPin},
		{"menuIconArchive", menuIconArchive},
		{"menuIconRefresh", menuIconRefresh},
		{"menuIconTerminal", menuIconTerminal},
		{"menuIconTrash", menuIconTrash},
		{"menuIconSearch", menuIconSearch},
		{"menuIconSliders", menuIconSliders},
		{"menuIconPathEnv", menuIconPathEnv},
		{"menuIconMainExe", menuIconMainExe},
		{"menuIconAdminShield", menuIconAdminShield},
	}
	for _, tc := range menuIcons {
		if tc.icon == nil {
			t.Fatalf("%s should not be nil", tc.name)
		}
		pm := tc.icon.PlatformMenuIcon()
		if pm == nil || !pm.Template || len(pm.PNG) == 0 {
			t.Fatalf("%s expected non-empty template PlatformMenuIcon, got %+v", tc.name, pm)
		}
	}

	a := newTestApp(t)
	exe1 := filepath.Clean(`c:\apps\7z\7zfm.exe`)
	dir1 := filepath.Clean(`c:\apps\7z`)
	a.exeCache[exe1] = &exeMeta{desc: "7-Zip"}
	a.altCache[dir1] = &altExecEntry{}
	a.managed = []model.Software{
		{
			ID:             "m1",
			Name:           "7-Zip",
			Status:         model.StatusManaged,
			InstallExists:  true,
			ExecutablePath: exe1,
			InstallPath:    dir1,
			ArchivePath:    filepath.Clean(`c:\apps\~archives\7z.zip`),
		},
	}

	tt := ui.NewTester(a.View, 1020, 720)
	for _, removedBtn := range []string{"更改主程序", "当前仅发现一个可执行程序", "删除"} {
		if _, ok := tt.AccessNamed(removedBtn); ok {
			t.Fatalf("expected list row not to have button %q", removedBtn)
		}
	}
	for _, keptBtn := range []string{"软件设置", "更多操作"} {
		if _, ok := tt.AccessNamed(keptBtn); !ok {
			t.Fatalf("expected list row to keep button %q", keptBtn)
		}
	}

	if err := tt.RightClick("7-Zip"); err != nil {
		t.Fatalf("right click software row failed: %v", err)
	}
	tt.Frame()

	wantItems := []string{
		"打开",
		"打开软件文件夹",
		"修改软件文件夹",
		"添加到开始菜单",
		"更改主程序",
		"更多·软件设置",
		"删除",
	}
	for _, label := range wantItems {
		if !tt.HasText(label) {
			t.Fatalf("expected context menu item %q, texts: %q", label, tt.Texts())
		}
	}
	for _, removedItem := range []string{"查看程序帮助", "注册到用户 Path", "创建备份", "打开归档文件夹", "在启动器中隐藏"} {
		if tt.HasText(removedItem) {
			t.Fatalf("expected context menu item %q to be removed, texts: %q", removedItem, tt.Texts())
		}
	}

	folderItem, ok := tt.AccessByRole(ui.RoleMenuItem, "打开软件文件夹")
	if !ok {
		t.Fatalf("expected 打开软件文件夹 menu item in accessibility tree")
	}
	changeExeItem, ok := tt.AccessByRole(ui.RoleMenuItem, "更改主程序")
	if !ok {
		t.Fatalf("expected 更改主程序 menu item in accessibility tree")
	}
	moreSetItem, ok := tt.AccessByRole(ui.RoleMenuItem, "更多·软件设置")
	if !ok {
		t.Fatalf("expected 更多·软件设置 menu item in accessibility tree")
	}
	delItem, ok := tt.AccessByRole(ui.RoleMenuItem, "删除")
	if !ok {
		t.Fatalf("expected 删除 menu item in accessibility tree")
	}
	if !(changeExeItem.Bounds.Y < moreSetItem.Bounds.Y && moreSetItem.Bounds.Y < delItem.Bounds.Y) {
		t.Fatalf("expected 更多·软件设置 (%v) between 更改主程序 (%v) and 删除 (%v)", moreSetItem.Bounds, changeExeItem.Bounds, delItem.Bounds)
	}

	img := tt.Image()
	scanHasInk := func(b ui.Rect, pred func(r, g, b uint8) bool) bool {
		minX := max(0, int(b.X))
		maxX := max(minX+1, int(b.X+min(b.W, 44)))
		minY := max(0, int(b.Y))
		maxY := max(minY+1, int(b.Y+b.H))
		for y := minY; y < maxY; y++ {
			for x := minX; x < maxX; x++ {
				px := img.RGBAAt(x, y)
				if pred(px.R, px.G, px.B) {
					return true
				}
			}
		}
		return false
	}

	// 验证普通菜单项左侧图标区域绘制了非背景前景像素
	folderBg := img.RGBAAt(max(0, int(folderItem.Bounds.X+4)), max(0, int(folderItem.Bounds.Y+4)))
	if !scanHasInk(folderItem.Bounds, func(r, g, b uint8) bool {
		return r != folderBg.R || g != folderBg.G || b != folderBg.B
	}) {
		t.Fatalf("expected rendered icon pixels inside 打开软件文件夹 item %+v", folderItem.Bounds)
	}

	// 验证危险操作「删除」左侧图标区域绘制了红色危险着色像素
	if !scanHasInk(delItem.Bounds, func(r, g, b uint8) bool {
		return int(r) > int(g)+20 && int(r) > int(b)+20
	}) {
		t.Fatalf("expected red danger trash icon pixels inside 删除 item %+v", delItem.Bounds)
	}
}

func TestArchiveAndBackupSoftwareIconAndCornerBadge(t *testing.T) {
	a := newTestApp(t)
	exeTool := filepath.Clean(`C:\Portable\ToolOne\ToolOne.exe`)
	archTool := filepath.Clean(`C:\Portable\~archives\ToolOne.zip`)
	bakLinked := filepath.Clean(`C:\Portable\~archives\backup\ToolOne-20261123_131205.zip`)
	bakOld := filepath.Clean(`C:\Portable\~archives\backup\ToolOne-20260101_000000.zip`)
	standaloneExe := filepath.Clean(`C:\Portable\~archives\Standalone.exe`)
	unlinkedNamedArch := filepath.Clean(`C:\Portable\~archives\ToolOne.7z`)
	unrelatedArch := filepath.Clean(`C:\Portable\~archives\RandomOther.zip`)

	managed := []model.Software{
		{
			ID:             "sw-1",
			Name:           "ToolOne",
			InstallPath:    filepath.Clean(`C:\Portable\ToolOne`),
			ExecutablePath: exeTool,
			ArchivePath:    archTool,
			BackupPath:     bakLinked,
			Status:         model.StatusManaged,
		},
	}
	linkedSw := map[string]model.Software{
		normalizePathKey(archTool):  managed[0],
		normalizePathKey(bakLinked): managed[0],
	}
	allowedExts := []string{"exe", "bat"}

	// 1. 单元测试 resolveArchiveExePath 覆盖全部匹配场景
	if got := resolveArchiveExePath(model.Software{Name: "ToolOne.zip", ArchivePath: archTool}, linkedSw, managed, allowedExts, false); got != exeTool {
		t.Fatalf("linked archive exe = %q, want %q", got, exeTool)
	}
	if got := resolveArchiveExePath(model.Software{Name: "ToolOne-20261123_131205.zip", ArchivePath: bakLinked, IsBackupArchive: true}, linkedSw, managed, allowedExts, false); got != exeTool {
		t.Fatalf("linked backup exe = %q, want %q", got, exeTool)
	}
	if got := resolveArchiveExePath(model.Software{Name: "ToolOne-20260101_000000.zip", ArchivePath: bakOld, IsBackupArchive: true}, linkedSw, managed, allowedExts, false); got != exeTool {
		t.Fatalf("unlinked older backup exe = %q, want %q", got, exeTool)
	}
	if got := resolveArchiveExePath(model.Software{Name: "Standalone.exe", ArchivePath: standaloneExe}, linkedSw, managed, allowedExts, false); got != standaloneExe {
		t.Fatalf("standalone exe archive = %q, want %q", got, standaloneExe)
	}
	if got := resolveArchiveExePath(model.Software{Name: "ToolOne.7z", ArchivePath: unlinkedNamedArch}, linkedSw, managed, allowedExts, false); got != exeTool {
		t.Fatalf("unlinked named archive exe = %q, want %q", got, exeTool)
	}
	if got := resolveArchiveExePath(model.Software{Name: "RandomOther.zip", ArchivePath: unrelatedArch}, linkedSw, managed, allowedExts, false); got != "" {
		t.Fatalf("unrelated archive exe = %q, want empty", got)
	}

	// 2. 构造纯绿色 32x32 软件图标位图并注入 exeCache，验证归档与备份列表均渲染软件图标及右下角角标
	imgSrc := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			imgSrc.SetNRGBA(x, y, color.NRGBA{R: 0, G: 204, B: 68, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, imgSrc); err != nil {
		t.Fatal(err)
	}
	bmp, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	a.exeCache[strings.ToLower(exeTool)] = &exeMeta{icon: bmp}
	a.managed = managed
	a.linkedSoftware = linkedSw
	a.linkedPaths = map[string]bool{
		normalizePathKey(archTool):  true,
		normalizePathKey(bakLinked): true,
	}
	a.archives = []model.Software{
		{Name: "ToolOne.zip", ArchivePath: archTool, ExecutablePath: exeTool},
	}
	a.backups = []model.Software{
		{Name: "ToolOne-20261123_131205.zip", ArchivePath: bakLinked, ExecutablePath: exeTool, IsBackupArchive: true},
	}

	hasPixelInRect := func(img *image.RGBA, x0, y0, x1, y1 int, pred func(r, g, b uint8) bool) bool {
		x0 = max(0, x0)
		y0 = max(0, y0)
		x1 = min(img.Bounds().Dx(), x1)
		y1 = min(img.Bounds().Dy(), y1)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px := img.RGBAAt(x, y)
				if pred(px.R, px.G, px.B) {
					return true
				}
			}
		}
		return false
	}

	// 归档管理页：验证绿色软件图标 + 灰蓝归档角标
	a.page.Set(pageArchive)
	tt := ui.NewTester(a.View, 1020, 720)
	rArchTitle, ok := tt.Find("ToolOne.zip")
	if !ok {
		t.Fatalf("expected ToolOne.zip in archive view, texts: %q", tt.Texts())
	}
	archImg := tt.Image()
	iconX0, iconY0 := int(rArchTitle.X)-62, int(rArchTitle.Y)-10
	iconX1, iconY1 := int(rArchTitle.X)-6, int(rArchTitle.Y)+42
	if !hasPixelInRect(archImg, iconX0, iconY0, iconX1, iconY1, func(r, g, b uint8) bool {
		return int(g) > int(r)+80 && int(g) > int(b)+40
	}) {
		t.Fatalf("expected green software icon pixels left of archive title %+v", rArchTitle)
	}
	// 右下角归档角标 (#64748b: b > r+20, g > r+8)
	if !hasPixelInRect(archImg, iconX0+20, iconY0+20, iconX1, iconY1, func(r, g, b uint8) bool {
		return int(b) > int(r)+20 && int(g) > int(r)+8
	}) {
		t.Fatalf("expected slate archive corner badge pixels at bottom-right of archive icon")
	}

	// 备份文件页：验证绿色软件图标 + 强调色备份角标
	a.page.Set(pageBackup)
	tt.Frame()
	rBakTitle, ok := tt.Find("ToolOne-20261123_131205.zip")
	if !ok {
		t.Fatalf("expected backup title in backup view, texts: %q", tt.Texts())
	}
	bakImg := tt.Image()
	bX0, bY0 := int(rBakTitle.X)-62, int(rBakTitle.Y)-10
	bX1, bY1 := int(rBakTitle.X)-6, int(rBakTitle.Y)+42
	if !hasPixelInRect(bakImg, bX0, bY0, bX1, bY1, func(r, g, b uint8) bool {
		return int(g) > int(r)+80 && int(g) > int(b)+40
	}) {
		t.Fatalf("expected green software icon pixels left of backup title %+v", rBakTitle)
	}
	// 右下角备份角标 (Accent 蓝色: b > r+40)
	if !hasPixelInRect(bakImg, bX0+20, bY0+20, bX1, bY1, func(r, g, b uint8) bool {
		return int(b) > int(r)+40
	}) {
		t.Fatalf("expected accent blue backup corner badge pixels at bottom-right of backup icon")
	}
}

func TestThemeModeAndThemeColorSettings(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageSettings)

	var lastTheme *ui.Theme
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.View()
		ui.Effect(func() {
			lastTheme = c.Theme()
		})
	}, 1020, 760)

	// 切换到「外观」二级页面
	clickLabel(t, tt, "外观")

	if !tt.HasText("主题模式") || !tt.HasText("主题颜色") {
		t.Fatalf("expected theme mode and theme color settings, got texts: %q", tt.Texts())
	}

	// 切换为深色模式并验证即时生效与持久化
	clickLabel(t, tt, "深色")
	if a.themeMode.Peek() != settings.ThemeModeDark || a.settingsSvc.GetThemeMode() != settings.ThemeModeDark {
		t.Fatalf("expected dark theme mode saved, got state=%q stored=%q", a.themeMode.Peek(), a.settingsSvc.GetThemeMode())
	}
	if lastTheme == nil || !lastTheme.Dark {
		t.Fatalf("expected rendered theme to be dark, got %+v", lastTheme)
	}

	// 切换为浅色模式并验证即时生效与持久化
	clickLabel(t, tt, "浅色")
	if a.themeMode.Peek() != settings.ThemeModeLight || a.settingsSvc.GetThemeMode() != settings.ThemeModeLight {
		t.Fatalf("expected light theme mode saved, got state=%q stored=%q", a.themeMode.Peek(), a.settingsSvc.GetThemeMode())
	}
	if lastTheme == nil || lastTheme.Dark {
		t.Fatalf("expected rendered theme to be light, got %+v", lastTheme)
	}

	// 选择预设主题色「紫罗兰」(#7c3aed) 并验证即时生效与持久化
	clickLabel(t, tt, "紫罗兰")
	if a.themeColor.Peek() != "#7c3aed" || a.settingsSvc.GetThemeColor() != "#7c3aed" {
		t.Fatalf("expected theme color #7c3aed saved, got state=%q stored=%q", a.themeColor.Peek(), a.settingsSvc.GetThemeColor())
	}
	wantAccent := style.Hex("#7c3aed")
	gotAccent := lastTheme.Accent
	if gotAccent.R != wantAccent.R || gotAccent.G != wantAccent.G || gotAccent.B != wantAccent.B {
		t.Fatalf("expected rendered theme Accent %+v, got %+v", wantAccent, gotAccent)
	}

	// 点击自定义按钮弹出 ColorPicker 并确认不会报错，再次点击关闭弹窗
	clickLabel(t, tt, "自定义")
	if !a.customColorOpen.Peek() {
		t.Fatalf("expected custom color popover to open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.customColorOpen.Peek() {
		t.Fatalf("expected custom color popover to close on Escape")
	}

	// 点击主题颜色区域的「跟随系统」按钮恢复默认
	var sysBtns []ui.AccessInfo
	for _, item := range tt.AccessAll() {
		if item.Name == "跟随系统" {
			sysBtns = append(sysBtns, item)
		}
	}
	if len(sysBtns) < 2 {
		t.Fatalf("expected at least 2 '跟随系统' buttons (mode + color), got %d", len(sysBtns))
	}
	colorSys := sysBtns[len(sysBtns)-1]
	tt.ClickAt(ui.Point{X: colorSys.Bounds.X + colorSys.Bounds.W/2, Y: colorSys.Bounds.Y + colorSys.Bounds.H/2})
	tt.Frame()
	if a.themeColor.Peek() != "" || a.settingsSvc.GetThemeColor() != "" {
		t.Fatalf("expected theme color reset to empty, got state=%q stored=%q", a.themeColor.Peek(), a.settingsSvc.GetThemeColor())
	}
}

func TestHomeToolbarResponsiveOverflow(t *testing.T) {
	a := newTestApp(t)
	a.managed = []model.Software{
		{ID: "1", Name: "Alpha", Status: model.StatusManaged, InstallExists: true},
		{ID: "2", Name: "Beta", Status: model.StatusManaged, InstallExists: true},
	}

	// 1. 常规宽窗口（1020px）：全部工具栏按钮直接完整展示，不出现「...」更多按钮，且「打开安装目录」不重复
	wideTester := ui.NewTester(a.View, 1020, 720)
	for _, label := range []string{"列表视图", "网格视图", "调整排序", "刷新", "打开安装目录", "扫描当前目录软件"} {
		if _, ok := wideTester.AccessNamed(label); !ok {
			t.Fatalf("expected toolbar button %q visible in wide window", label)
		}
	}

	// 2. 窄窗口（560px）：部分工具栏按钮显示不下，自动收纳到「更多操作」菜单中
	narrowTester := ui.NewTester(a.View, 560, 720)
	if _, ok := narrowTester.AccessNamed("扫描当前目录软件"); ok {
		t.Fatalf("expected '扫描当前目录软件' collapsed into overflow menu in narrow window")
	}
	// 点击工具栏的「更多操作」按钮，验证被折叠的按钮出现在弹出菜单中
	var toolbarMore ui.AccessInfo
	foundMore := false
	for _, item := range narrowTester.AccessAll() {
		if item.Name == "更多操作" && item.Bounds.Y < 80 {
			toolbarMore = item
			foundMore = true
			break
		}
	}
	if !foundMore {
		t.Fatalf("expected toolbar overflow button '更多操作' in narrow window")
	}
	narrowTester.ClickAt(ui.Point{X: toolbarMore.Bounds.X + toolbarMore.Bounds.W/2, Y: toolbarMore.Bounds.Y + toolbarMore.Bounds.H/2})
	narrowTester.Frame()
	if !narrowTester.HasText("扫描当前目录软件") {
		t.Fatalf("expected overflow menu to contain '扫描当前目录软件', got texts: %q", narrowTester.Texts())
	}
}

func TestSettingsLogLevelStrategySwitch(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	// 切换到「关于与日志」二级页面并向下滚动使日志设置卡片进入可视区域
	clickLabel(t, tt, "关于与日志")
	tt.Scroll(ui.Point{X: 640, Y: 320}, 0, 620)
	tt.Frame()

	if !tt.HasText("日志输出级别") || !tt.HasText("常规 (INFO)") {
		t.Fatalf("expected log level setting in Settings view, got texts: %q", tt.Texts())
	}

	// 切换到「调试 (DEBUG)」策略
	clickLabel(t, tt, "调试 (DEBUG)")
	a.WaitBackground()
	tt.Frame()
	if a.setLogLevel != settings.LogLevelDebug || a.settingsSvc.GetLogLevel() != settings.LogLevelDebug {
		t.Fatalf("expected log level debug, got state=%q stored=%q", a.setLogLevel, a.settingsSvc.GetLogLevel())
	}

	// 切换到「仅错误 (ERROR)」策略
	clickLabel(t, tt, "仅错误 (ERROR)")
	a.WaitBackground()
	tt.Frame()
	if a.setLogLevel != settings.LogLevelError || a.settingsSvc.GetLogLevel() != settings.LogLevelError {
		t.Fatalf("expected log level error, got state=%q stored=%q", a.setLogLevel, a.settingsSvc.GetLogLevel())
	}

	// 连续快速切换策略时，最终落盘结果必须与最后一次选择一致（防止异步保存乱序覆盖）
	clickLabel(t, tt, "警告 (WARN)")
	clickLabel(t, tt, "常规 (INFO)")
	a.WaitBackground()
	tt.Frame()
	if a.setLogLevel != settings.LogLevelInfo || a.settingsSvc.GetLogLevel() != settings.LogLevelInfo {
		t.Fatalf("expected log level info after rapid switch, got state=%q stored=%q", a.setLogLevel, a.settingsSvc.GetLogLevel())
	}
}

func TestSoftwareNativeVersionDisplaySearchAndModals(t *testing.T) {
	// 1. 验证 formatVersionBadge 格式化与超长截断
	if got := formatVersionBadge(""); got != "" {
		t.Fatalf("formatVersionBadge(\"\") = %q, want empty", got)
	}
	if got := formatVersionBadge("24.08"); got != "v24.08" {
		t.Fatalf("formatVersionBadge(\"24.08\") = %q, want v24.08", got)
	}
	if got := formatVersionBadge("v1.2.3"); got != "v1.2.3" {
		t.Fatalf("formatVersionBadge(\"v1.2.3\") = %q, want v1.2.3", got)
	}
	longVer := "1.2.3.45678901234567890123456"
	gotLong := formatVersionBadge(longVer)
	if len([]rune(gotLong)) != 24 || !strings.HasSuffix(gotLong, "…") {
		t.Fatalf("formatVersionBadge(long) = %q (runes=%d), want 24 runes ending with …", gotLong, len([]rune(gotLong)))
	}

	a := newTestApp(t)
	exe7z := filepath.Clean(`c:\apps\7z\7zfm.exe`)
	dir7z := filepath.Clean(`c:\apps\7z`)
	exeMissing := filepath.Clean(`c:\apps\missing\app.exe`)
	dirMissing := filepath.Clean(`c:\apps\missing`)
	exeNoVer := filepath.Clean(`c:\apps\nover\tool.exe`)
	dirNoVer := filepath.Clean(`c:\apps\nover`)
	exeIncoming := filepath.Clean(`c:\downloads\7zfm_new.exe`)

	a.exeCache[strings.ToLower(exe7z)] = &exeMeta{desc: "7-Zip File Manager", version: "24.08"}
	a.altCache[strings.ToLower(dir7z)] = &altExecEntry{paths: []string{exe7z}}
	a.exeCache[strings.ToLower(exeMissing)] = &exeMeta{desc: "MissingApp", version: "9.9.9"}
	a.exeCache[strings.ToLower(exeNoVer)] = &exeMeta{desc: "NoVerTool", version: ""}
	a.altCache[strings.ToLower(dirNoVer)] = &altExecEntry{paths: []string{exeNoVer}}
	a.exeCache[strings.ToLower(exeIncoming)] = &exeMeta{desc: "7-Zip File Manager", version: "24.09"}

	a.managed = []model.Software{
		{ID: "m1", Name: "7-Zip", Status: model.StatusManaged, InstallExists: true, ExecutablePath: exe7z, InstallPath: dir7z},
		{ID: "m2", Name: "MissingApp", Status: model.StatusManaged, InstallExists: false, ExecutablePath: exeMissing, InstallPath: dirMissing},
		{ID: "m3", Name: "NoVerTool", Status: model.StatusManaged, InstallExists: true, ExecutablePath: exeNoVer, InstallPath: dirNoVer},
	}

	tt := ui.NewTester(a.View, 1020, 720)

	// 2. 列表视图展示 v24.08，且目录缺失项不展示版本号
	if !tt.HasText("v24.08") {
		t.Fatalf("expected version badge v24.08 in list view, texts: %q", tt.Texts())
	}
	if tt.HasText("v9.9.9") {
		t.Fatalf("expected missing install directory not to show version v9.9.9, texts: %q", tt.Texts())
	}

	// 3. 网格视图正确渲染版本号且不超出卡片边界
	clickLabel(t, tt, "网格视图")
	rVer, ok := tt.Find("v24.08")
	if !ok {
		t.Fatalf("expected version v24.08 in grid view, texts: %q", tt.Texts())
	}
	if rVer.W > 152 {
		t.Fatalf("grid card version overflowed card inner width: %+v", rVer)
	}

	// 4. 支持按版本号搜索（不带 v 与带 v）
	a.searchQuery.Set("24.08")
	tt.Frame()
	if !tt.HasText("7-Zip File Manager") || tt.HasText("NoVerTool") {
		t.Fatalf("expected search by '24.08' to match only 7-Zip File Manager, texts: %q", tt.Texts())
	}
	a.searchQuery.Set("v24.08")
	tt.Frame()
	if !tt.HasText("7-Zip File Manager") || tt.HasText("NoVerTool") {
		t.Fatalf("expected search by 'v24.08' to match only 7-Zip File Manager, texts: %q", tt.Texts())
	}
	a.searchQuery.Set("")
	tt.Frame()

	// 5. 重复覆盖弹窗：归档更新显示当前软件版本；可执行文件更新显示版本对比与相同版本提示
	a.dupInfo = &software.DuplicateInfo{
		SourceType:              software.SourceArchive,
		SourcePath:              `c:\downloads\7z2409-x64.zip`,
		IntendedName:            "7-Zip",
		ExistingManagedSoftware: &a.managed[0],
	}
	a.dupModalOpen.Set(true)
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("当前软件版本：v24.08") {
		t.Fatalf("expected current version in archive duplicate modal, texts: %q", tt.Texts())
	}

	a.dupInfo = &software.DuplicateInfo{
		SourceType:              software.SourceExecutable,
		SourcePath:              exeIncoming,
		IntendedName:            "7-Zip",
		ExistingManagedSoftware: &a.managed[0],
	}
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("版本对比：v24.08 → v24.09") {
		t.Fatalf("expected version comparison in executable duplicate modal, texts: %q", tt.Texts())
	}

	a.exeCache[strings.ToLower(exeIncoming)].version = "24.08"
	a.bumpMeta()
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("版本对比：v24.08 → v24.08（版本相同）") {
		t.Fatalf("expected same version suffix in duplicate modal, texts: %q", tt.Texts())
	}
	a.dupModalOpen.Set(false)

	// 6. 选择主程序弹窗渲染候选程序版本号
	a.selectExeMode = "change"
	a.selectExePaths = []string{exe7z, exeNoVer}
	a.selectExeChoice = exe7z
	a.selectExeOpen.Set(true)
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("v24.08") {
		t.Fatalf("expected candidate version badge in select executable modal, texts: %q", tt.Texts())
	}
	a.selectExeOpen.Set(false)

	// 7. 开发者选项图标提取测试弹窗渲染文件版本
	imgSrc := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, imgSrc); err != nil {
		t.Fatal(err)
	}
	bmp, err := ui.DecodeBitmap(pngBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	a.devIconPath = exe7z
	a.devIconDesc = "7-Zip File Manager"
	a.devIconVersion = "24.08"
	a.devIconBmp = bmp
	a.devIconModalOpen.Set(true)
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("文件版本：24.08") {
		t.Fatalf("expected file version in dev icon test modal, texts: %q", tt.Texts())
	}
	a.devIconModalOpen.Set(false)

	// 8. 发现新版本替换旧版本弹窗与降级提示渲染
	a.dupRename.Set("Everything-1.4.1.1026")
	a.dupInfo = &software.DuplicateInfo{
		SourceType:              software.SourceArchive,
		SourcePath:              `c:\downloads\Everything-1.4.1.1026.x64.zip`,
		IntendedName:            "Everything-1.4.1.1026",
		TargetInstallPath:       filepath.Clean(`c:\apps\Everything-1.4.1.1026`),
		InstallDirExists:        true,
		ExistingManagedSoftware: &a.managed[0],
		IsVersionUpdate:         true,
		TargetPathCollides:      false,
		CurrentVersion:          "1.4.1.1024",
		IncomingVersion:         "1.4.1.1026",
	}
	a.dupModalOpen.Set(true)
	a.bumpModal()
	tt.Frame()
	for _, want := range []string{
		"发现新版本",
		"版本对比：v1.4.1.1024 → v1.4.1.1026",
		"替换旧版本",
		"备份并替换",
		"保留旧版并添加",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in version update modal, texts: %q", want, tt.Texts())
		}
	}

	a.dupInfo.IncomingVersion = "1.4.1.1020"
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("检测到已安装软件") || !tt.HasText("版本对比：v1.4.1.1024 → v1.4.1.1020（低于当前版本）") {
		t.Fatalf("expected downgrade prompt in replace modal, texts: %q", tt.Texts())
	}
}

func TestStartupUpdateCheckBehavior(t *testing.T) {
	newAppWithMockServer := func(t *testing.T, handler http.HandlerFunc) (*App, *settings.Service) {
		t.Helper()
		srv := httptest.NewServer(handler)
		t.Cleanup(srv.Close)

		store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
		setSvc := settings.NewService(store)
		swSvc := software.NewService(setSvc)
		updSvc := updater.NewServiceWithEndpoint(srv.URL, srv.Client())
		a := New(setSvc, swSvc, updSvc, nil)
		t.Cleanup(a.WaitBackground)
		return a, setSvc
	}

	waitCheckDone := func(t *testing.T, ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for startup update check")
		}
	}

	// Case A: 启用且存在新版本，无弹窗阻塞时自动打开更新弹窗并展示侧边栏角标
	a, _ := newAppWithMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v99.0.0+9999",
			"body": "启动自动检查更新内容",
			"assets": [{"name": "CarryDock-windows.zip", "browser_download_url": "https://example.com/CarryDock.zip"}]
		}`))
	})
	doneA := make(chan struct{}, 2)
	a.onUpdateCheckDone = func() { doneA <- struct{}{} }
	a.checkUpdateOnStartupIfEnabled()
	waitCheckDone(t, doneA)

	if a.availableUpdate == nil || a.availableUpdate.Version != "v99.0.0+9999" {
		t.Fatalf("expected availableUpdate v99.0.0+9999, got %+v", a.availableUpdate)
	}
	if !a.updateModalOpen.Peek() || a.updateInfo == nil {
		t.Fatalf("expected updateModalOpen to be true, open=%v info=%+v", a.updateModalOpen.Peek(), a.updateInfo)
	}
	tt := ui.NewTester(a.View, 1020, 680)
	if !tt.HasText("发现新版本：v99.0.0+9999") || !tt.HasText("启动自动检查更新内容") {
		t.Fatalf("expected update modal text, got %q", tt.Texts())
	}

	// 关闭弹窗后侧边栏仍保留更新徽标，点击可重新打开更新弹窗
	clickLabel(t, tt, "取消")
	if a.updateModalOpen.Peek() {
		t.Fatalf("expected update modal closed after clicking cancel")
	}
	if !tt.HasText("有新版本") {
		t.Fatalf("expected sidebar update badge '有新版本', texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "有新版本")
	if !a.updateModalOpen.Peek() {
		t.Fatalf("expected clicking sidebar badge to reopen update modal")
	}

	// Case B: 已有弹窗打开时仅发 Toast 提示，不打断当前弹窗
	b, _ := newAppWithMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v99.1.0+10000",
			"body": "后台更新",
			"assets": [{"name": "CarryDock-windows.zip", "browser_download_url": "https://example.com/CarryDock.zip"}]
		}`))
	})
	b.infoModalOpen.Set(true)
	doneB := make(chan struct{}, 1)
	b.onUpdateCheckDone = func() { doneB <- struct{}{} }
	b.checkUpdateOnStartupIfEnabled()
	waitCheckDone(t, doneB)
	if b.updateModalOpen.Peek() {
		t.Fatalf("expected update modal NOT to steal focus when another modal is open")
	}
	if b.availableUpdate == nil || len(b.pendingToasts) == 0 {
		t.Fatalf("expected availableUpdate and pending toast, available=%+v toasts=%d", b.availableUpdate, len(b.pendingToasts))
	}

	// Case C: 已是最新版本时静默，不弹窗也不提示 Toast
	cApp, _ := newAppWithMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.0.1+0",
			"body": "旧版本",
			"assets": [{"name": "CarryDock-windows.zip", "browser_download_url": "https://example.com/CarryDock.zip"}]
		}`))
	})
	doneC := make(chan struct{}, 1)
	cApp.onUpdateCheckDone = func() { doneC <- struct{}{} }
	cApp.checkUpdateOnStartupIfEnabled()
	waitCheckDone(t, doneC)
	if cApp.updateModalOpen.Peek() || cApp.availableUpdate != nil || len(cApp.pendingToasts) != 0 {
		t.Fatalf("expected silent no-op when up to date, modal=%v avail=%+v toasts=%d", cApp.updateModalOpen.Peek(), cApp.availableUpdate, len(cApp.pendingToasts))
	}

	// Case D: 网络/HTTP 错误时静默，不弹窗也不弹出错误 Toast
	dApp, _ := newAppWithMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	doneD := make(chan struct{}, 1)
	dApp.onUpdateCheckDone = func() { doneD <- struct{}{} }
	dApp.checkUpdateOnStartupIfEnabled()
	waitCheckDone(t, doneD)
	if dApp.updateModalOpen.Peek() || len(dApp.pendingToasts) != 0 {
		t.Fatalf("expected silent failure on startup check, modal=%v toasts=%d", dApp.updateModalOpen.Peek(), len(dApp.pendingToasts))
	}

	// Case E: 关闭启动检查更新时不发起请求
	var disabledHits atomic.Int32
	srvE := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		disabledHits.Add(1)
	}))
	t.Cleanup(srvE.Close)
	storeE := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	setSvcE := settings.NewService(storeE)
	if err := setSvcE.SaveCheckUpdateOnStartup(false); err != nil {
		t.Fatal(err)
	}
	eApp := New(setSvcE, software.NewService(setSvcE), updater.NewServiceWithEndpoint(srvE.URL, srvE.Client()), nil)
	t.Cleanup(eApp.WaitBackground)
	eApp.checkUpdateOnStartupIfEnabled()
	time.Sleep(50 * time.Millisecond)
	if disabledHits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests when startup update check disabled, got %d", disabledHits.Load())
	}

	// Case F: 重复调用 checkUpdateOnStartupIfEnabled 仅执行一次
	var idemHits atomic.Int32
	fApp, _ := newAppWithMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		idemHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.0.1+0",
			"body": "",
			"assets": [{"name": "CarryDock-windows.zip", "browser_download_url": "https://example.com/CarryDock.zip"}]
		}`))
	})
	doneF := make(chan struct{}, 2)
	fApp.onUpdateCheckDone = func() { doneF <- struct{}{} }
	fApp.checkUpdateOnStartupIfEnabled()
	fApp.checkUpdateOnStartupIfEnabled()
	waitCheckDone(t, doneF)
	time.Sleep(50 * time.Millisecond)
	if idemHits.Load() != 1 {
		t.Fatalf("expected exactly 1 HTTP request across repeated startup calls, got %d", idemHits.Load())
	}
}

func TestSettingsCheckUpdateOnStartupToggle(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageSettings)

	if !a.setCheckUpdateOnStartup.Peek() {
		t.Fatalf("expected startup update check enabled by default")
	}

	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "关于与日志")
	tt.Scroll(ui.Point{X: 640, Y: 320}, 0, 120)
	tt.Frame()

	if !tt.HasText("启动时检查更新") {
		t.Fatalf("expected '启动时检查更新' setting in Settings view, texts: %q", tt.Texts())
	}

	sw, ok := tt.AccessByRole(ui.RoleSwitch, "启动时检查更新")
	if !ok {
		t.Fatalf("expected RoleSwitch '启动时检查更新' in accessibility tree")
	}

	waitPersisted := func(want bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if a.settingsSvc.GetCheckUpdateOnStartup() == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for persisted CheckUpdateOnStartup=%v, got %v", want, a.settingsSvc.GetCheckUpdateOnStartup())
	}

	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	if a.setCheckUpdateOnStartup.Peek() {
		t.Fatalf("expected setCheckUpdateOnStartup to toggle off")
	}
	waitPersisted(false)

	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	if !a.setCheckUpdateOnStartup.Peek() {
		t.Fatalf("expected setCheckUpdateOnStartup to toggle back on")
	}
	waitPersisted(true)
}

func TestSettingsRelativePathsModeToggleAndPreview(t *testing.T) {
	base := filepath.Join(t.TempDir(), "CarryDockUSB")
	installDir := filepath.Join(base, "Apps")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}

	store := storage.NewAtBaseDir(base)
	setSvc := settings.NewService(store)
	if err := setSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "存储与路径")
	if !tt.HasText("相对路径模式（U 盘 / 移动硬盘）") {
		t.Fatalf("expected relative path mode toggle in Settings view, texts: %q", tt.Texts())
	}

	sw, ok := tt.AccessByRole(ui.RoleSwitch, "相对路径模式（U 盘 / 移动硬盘）")
	if !ok {
		t.Fatalf("expected RoleSwitch for relative path mode")
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.settingsSvc.GetUseRelativePaths() && a.setInstallPath.Peek() == "."+string(filepath.Separator)+"Apps" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.settingsSvc.GetUseRelativePaths() {
		t.Fatalf("expected GetUseRelativePaths() = true")
	}
	if a.setInstallPath.Peek() != "."+string(filepath.Separator)+"Apps" {
		t.Fatalf("expected setInstallPath converted to .\\Apps, got %q", a.setInstallPath.Peek())
	}

	tt.Frame()
	if !tt.HasText("基准目录：" + base) {
		t.Fatalf("expected base directory hint, texts: %q", tt.Texts())
	}
	if !tt.HasText("实际路径：" + installDir) {
		t.Fatalf("expected resolved install path preview, texts: %q", tt.Texts())
	}
}

func TestSettingsTwoPaneNavigation(t *testing.T) {
	a := newTestApp(t)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	// 默认进入「常规」二级页
	if a.settingsSection.Peek() != settingsSecGeneral {
		t.Fatalf("expected default settings section general, got %q", a.settingsSection.Peek())
	}
	allNavs := []string{"常规", "存储与路径", "归档与识别", "磁贴启动器", "外观", "实验室", "关于与日志"}
	for _, nav := range allNavs {
		if _, ok := tt.AccessNamed(nav); !ok {
			t.Fatalf("expected secondary settings nav item %q, texts=%q", nav, tt.Texts())
		}
	}
	if !tt.HasText("界面语言") || !tt.HasText("关闭主窗口时") || !tt.HasText("开机自动启动") || !tt.HasText("GitHub 下载镜像前缀") || tt.HasText("绿色软件安装目录") || tt.HasText("主题模式") {
		t.Fatalf("expected only general & network cards initially, texts=%q", tt.Texts())
	}

	// 切换到「存储与路径」
	clickLabel(t, tt, "存储与路径")
	if a.settingsSection.Peek() != settingsSecStorage || !tt.HasText("绿色软件安装目录") || !tt.HasText("便携数据与配置快照") {
		t.Fatalf("expected storage card, sec=%q texts=%q", a.settingsSection.Peek(), tt.Texts())
	}

	// 切换到「归档与识别」，确认软件库/GitHub 配置已移出归档处理卡片
	clickLabel(t, tt, "归档与识别")
	if a.settingsSection.Peek() != settingsSecArchive || !tt.HasText("归档处理") || !tt.HasText("可执行文件识别") {
		t.Fatalf("expected archive & detection cards, sec=%q texts=%q", a.settingsSection.Peek(), tt.Texts())
	}
	if tt.HasText("GitHub 下载镜像前缀") || tt.HasText("GitHub API Token（可选）") || tt.HasText("软件库在线安装后保留源压缩包") {
		t.Fatalf("expected catalog/network items moved out of archive section, texts=%q", tt.Texts())
	}

	// 切换到「磁贴启动器」，确认关闭行为和开机自启已移至「常规」，且切走会自动取消快捷键录制
	clickLabel(t, tt, "磁贴启动器")
	if a.settingsSection.Peek() != settingsSecLauncher || !tt.HasText("全局呼出快捷键") {
		t.Fatalf("expected launcher settings card, sec=%q texts=%q", a.settingsSection.Peek(), tt.Texts())
	}
	if tt.HasText("关闭主窗口时") || tt.HasText("开机自动启动") {
		t.Fatalf("expected close-behavior and auto-start moved out of launcher section, texts=%q", tt.Texts())
	}
	a.startHotkeyRecording()
	if !a.recordingHotkey {
		t.Fatalf("expected recordingHotkey active")
	}

	// 切换到「外观」应自动停止录制并展示外观卡片（不含界面语言）
	clickLabel(t, tt, "外观")
	if a.recordingHotkey {
		t.Fatalf("expected switching settings section to cancel hotkey recording")
	}
	if a.settingsSection.Peek() != settingsSecAppearance || !tt.HasText("主题模式") || !tt.HasText("主题颜色") || tt.HasText("界面语言") {
		t.Fatalf("expected appearance card without language, sec=%q texts=%q", a.settingsSection.Peek(), tt.Texts())
	}

	// 切换到「实验室」，默认软件库开关为关闭，未展开软件库子选项
	clickLabel(t, tt, "实验室")
	if a.settingsSection.Peek() != settingsSecLabs || !tt.HasText("启用软件库") || tt.HasText("软件库在线安装后保留源压缩包") {
		t.Fatalf("expected labs section with catalog off by default, sec=%q texts=%q", a.settingsSection.Peek(), tt.Texts())
	}

	// 切换到「关于与日志」展示提示条、关于卡片与日志卡片
	clickLabel(t, tt, "关于与日志")
	if a.settingsSection.Peek() != settingsSecAbout || !tt.HasText("目前为开发版本，如遇异常请反馈。") || !tt.HasText("关于") || !tt.HasText("日志输出级别") {
		t.Fatalf("expected dev hint, about & logs cards, sec=%q texts=%q", a.settingsSection.Peek(), tt.Texts())
	}

	// openSettingsSection 应能从任意页面定位到指定设置二级分类，点击「返回」回到来源页
	a.navigateNow(pageLauncher)
	tt.Frame()
	a.openSettingsSection(settingsSecStorage)
	tt.Frame()
	if a.page.Peek() != pageSettings || a.settingsSection.Peek() != settingsSecStorage || !tt.HasText("绿色软件安装目录") {
		t.Fatalf("expected openSettingsSection to navigate to storage sub-page, page=%q sec=%q", a.page.Peek(), a.settingsSection.Peek())
	}
	// 设置页接管主侧边栏，不再显示主页导航项，而是显示「返回」按钮
	if tt.HasText("归档管理") {
		t.Fatalf("expected main sidebar items replaced by settings nav while in settings")
	}
	clickLabel(t, tt, "返回")
	if a.page.Peek() != pageLauncher {
		t.Fatalf("expected Back button to return to previous pageLauncher, got %q", a.page.Peek())
	}

	// 验证折叠侧边栏模式下设置导航按钮依然保留完整无障碍标签并可切换
	a.openSettingsSection(settingsSecStorage)
	a.sidebarOpen.Set(false)
	tt.Frame()
	for _, nav := range append([]string{"返回"}, allNavs...) {
		if _, ok := tt.AccessNamed(nav); !ok {
			t.Fatalf("expected collapsed settings sidebar item %q accessible", nav)
		}
	}
	clickLabel(t, tt, "外观")
	if a.settingsSection.Peek() != settingsSecAppearance {
		t.Fatalf("expected collapsed settings sidebar click to switch to appearance, got %q", a.settingsSection.Peek())
	}
}

func TestSettingsLabsCatalogToggleAndGating(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1020, 760)

	// 1. 默认情况下软件库未启用：主侧边栏不显示「软件库」，快捷键 Ctrl+6 与直接导航均被拦截
	if a.setCatalogEnabled.Peek() || a.settingsSvc.GetCatalogEnabled() {
		t.Fatalf("expected catalog disabled by default")
	}
	if _, ok := tt.AccessNamed("软件库"); ok {
		t.Fatalf("expected Catalog nav hidden in sidebar by default")
	}
	tt.Key(ui.Cmd, ui.Key6)
	tt.Frame()
	if a.page.Peek() != pageHome {
		t.Fatalf("expected Ctrl+6 ignored when catalog disabled, got page=%q", a.page.Peek())
	}
	a.requestNavigate(pageCatalog)
	tt.Frame()
	if a.page.Peek() != pageHome {
		t.Fatalf("expected requestNavigate(pageCatalog) blocked when disabled, got page=%q", a.page.Peek())
	}

	// 2. 进入设置 → 实验室，开启「启用软件库」，验证持久化并展开软件库专属选项
	clickLabel(t, tt, "设置")
	clickLabel(t, tt, "实验室")
	if tt.HasText("软件库在线安装后保留源压缩包") || tt.HasText("GitHub API Token（可选）") {
		t.Fatalf("expected catalog sub-options hidden while switch is off")
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "启用软件库")
	if !ok {
		t.Fatalf("expected RoleSwitch '启用软件库' in Labs section, texts=%q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	a.WaitBackground()
	tt.Frame()

	if !a.setCatalogEnabled.Peek() || !a.settingsSvc.GetCatalogEnabled() {
		t.Fatalf("expected catalog enabled and persisted")
	}
	if !tt.HasText("软件库在线安装后保留源压缩包") || !tt.HasText("GitHub API Token（可选）") {
		t.Fatalf("expected catalog sub-options revealed after enabling switch, texts=%q", tt.Texts())
	}

	// 3. 返回主界面后侧边栏显示「软件库」，点击进入后再进入设置关闭软件库，返回时应安全回到主页
	clickLabel(t, tt, "返回")
	if _, ok := tt.AccessNamed("软件库"); !ok {
		t.Fatalf("expected Catalog nav visible in sidebar after enabling, texts=%q", tt.Texts())
	}
	clickLabel(t, tt, "软件库")
	a.WaitBackground()
	tt.Frame()
	if a.page.Peek() != pageCatalog {
		t.Fatalf("expected navigation to pageCatalog after enabling, got %q", a.page.Peek())
	}

	clickLabel(t, tt, "设置")
	clickLabel(t, tt, "实验室")
	sw, ok = tt.AccessByRole(ui.RoleSwitch, "启用软件库")
	if !ok {
		t.Fatalf("expected RoleSwitch '启用软件库' when disabling")
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	if a.setCatalogEnabled.Peek() || a.settingsSvc.GetCatalogEnabled() {
		t.Fatalf("expected catalog disabled and persisted")
	}
	clickLabel(t, tt, "返回")
	if a.page.Peek() != pageHome {
		t.Fatalf("expected Back from settings after disabling catalog to fall back to pageHome, got %q", a.page.Peek())
	}
	if _, ok := tt.AccessNamed("软件库"); ok {
		t.Fatalf("expected Catalog nav hidden again after disabling")
	}
}

func TestSoftwareSettingsModalAndPathActions(t *testing.T) {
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
	mockPath := &mockAppUserPath{}
	swSvc.SetUserPathManager(mockPath)

	nodeDir := filepath.Join(installDir, "NodeJS")
	nodeExe := filepath.Join(nodeDir, "node.exe")
	if err := os.MkdirAll(nodeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nodeExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := swSvc.CompleteSoftwareAddition(software.PendingAddition{
		SoftwareName: "NodeJS",
		InstallPath:  nodeDir,
	}, nodeExe); err != nil {
		t.Fatal(err)
	}
	list, err := swSvc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("LoadManagedSoftware failed: %v, len=%d", err, len(list))
	}

	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)
	a.exeCache[strings.ToLower(nodeExe)] = &exeMeta{desc: "Node.js"}
	a.altCache[strings.ToLower(nodeDir)] = &altExecEntry{}
	a.managed = list

	tt := ui.NewTester(a.View, 1020, 720)
	if !tt.HasText("Node.js") {
		t.Fatalf("expected Node.js on home view, texts: %q", tt.Texts())
	}

	// 1. 打开软件设置弹窗，校验非法环境变量格式会提示错误
	a.openSoftwareSettingsModal(a.managed[0])
	a.swSetEnvText.Set("INVALID_LINE_WITHOUT_EQ")
	tt.Frame()
	if !tt.HasText("软件设置 — Node.js") {
		t.Fatalf("expected software settings modal title, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "保存")
	if !a.swSettingsModalOpen.Peek() || a.swSetEnvError == "" || !tt.HasText("第 1 行格式无效") {
		t.Fatalf("expected env validation error and modal to stay open, err=%q texts=%q", a.swSetEnvError, tt.Texts())
	}

	// 2. 输入合法参数与环境变量并保存
	a.swSetArgs.Set("--experimental-strip-types")
	a.swSetEnvText.Set("NODE_ENV=development\nAPP_HOME=%INSTALL_DIR%")
	tt.Frame()
	clickLabel(t, tt, "保存")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.homeLoading && len(a.managed) == 1 && a.managed[0].LaunchArgs == "--experimental-strip-types" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText("ARGS") || !tt.HasText("ENV") {
		t.Fatalf("expected ARGS and ENV badges on software row, texts: %q", tt.Texts())
	}

	// 3. 再次打开设置弹窗，切换到「系统用户 Path」标签页，勾选目录并通过底部统一「保存」按钮注册到用户 Path
	a.openSoftwareSettingsModal(a.managed[0])
	tt.Frame()
	clickLabel(t, tt, "系统用户 Path")
	if _, ok := tt.AccessByRole(ui.RoleButton, "一键注册到用户 Path"); ok {
		t.Fatalf("did not expect secondary Path register button after unifying save")
	}
	cbInfo, ok := tt.AccessByRole(ui.RoleCheckBox, ". (根目录)")
	if !ok {
		t.Fatalf("expected root directory checkbox in Path tab, access: %+v", tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: cbInfo.Bounds.X + cbInfo.Bounds.W/2, Y: cbInfo.Bounds.Y + cbInfo.Bounds.H/2})
	tt.Frame()
	clickLabel(t, tt, "保存")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		entries, _ := mockPath.ListUserPath()
		if !a.swSettingsModalOpen.Peek() && winutil.PathListContains(entries, nodeDir) && !a.homeLoading && len(a.managed) == 1 && len(a.managed[0].PathEntries) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	entries, _ := mockPath.ListUserPath()
	if !winutil.PathListContains(entries, nodeDir) {
		t.Fatalf("expected %q in mock user path, got %v", nodeDir, entries)
	}
	tt.Frame()
	if !tt.HasText("PATH") {
		t.Fatalf("expected PATH badge on software row, texts: %q", tt.Texts())
	}

	// 4. 打开删除弹窗，应提示自动清理用户 Path；确认删除后 mockPath 应被清空
	a.openDeleteSoftwareModal(a.managed[0])
	tt.Frame()
	if !tt.HasText("移除托管时将自动从系统用户 Path 清理该软件已注册的 1 个目录。") {
		t.Fatalf("expected path cleanup hint in delete modal, texts: %q", tt.Texts())
	}
	var delConfirm *ui.AccessInfo
	for i := len(tt.AccessAll()) - 1; i >= 0; i-- {
		info := tt.AccessAll()[i]
		if info.Role == ui.RoleButton && info.Name == "删除" {
			delConfirm = &info
			break
		}
	}
	if delConfirm == nil {
		t.Fatalf("expected delete confirm button in modal")
	}
	tt.ClickAt(ui.Point{X: delConfirm.Bounds.X + delConfirm.Bounds.W/2, Y: delConfirm.Bounds.Y + delConfirm.Bounds.H/2})
	tt.Frame()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		left, _ := mockPath.ListUserPath()
		if len(left) == 0 && !a.busyOpen.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if left, _ := mockPath.ListUserPath(); len(left) != 0 {
		t.Fatalf("expected user Path cleaned after DeleteSoftware, got %v", left)
	}
}

func TestProgramHelpModalFlow(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	installDir := filepath.Join(tmp, "Portable")
	toolDir := filepath.Join(installDir, "MyTool")
	subDir := filepath.Join(toolDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mainExe := filepath.Join(toolDir, "tool.exe")
	subExe := filepath.Join(subDir, "cli.exe")
	if err := os.WriteFile(mainExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}

	swSvc := software.NewService(setSvc)
	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)
	a.homeNotConfigured = false
	a.homeLoading = false
	a.managed = []model.Software{
		{
			ID:             "tool-1",
			Name:           "MyTool",
			Status:         model.StatusManaged,
			InstallPath:    toolDir,
			InstallExists:  true,
			ExecutablePath: mainExe,
			LaunchArgs:     "--serve",
			LaunchEnv:      map[string]string{"MY_ENV": "1"},
		},
	}
	a.exeCache[strings.ToLower(mainExe)] = &exeMeta{desc: "MyTool"}
	a.altCache[strings.ToLower(toolDir)] = &altExecEntry{paths: []string{mainExe, subExe}}

	type runnerCall struct {
		exePath string
		opts    winutil.HelpCommandOptions
	}
	var (
		mu       sync.Mutex
		calls    []runnerCall
		nextMode string
		copied   string
	)
	a.helpRunner = func(_ context.Context, exePath, _ string, opts winutil.HelpCommandOptions) winutil.HelpCommandResult {
		mu.Lock()
		calls = append(calls, runnerCall{exePath: exePath, opts: opts})
		mode := nextMode
		mu.Unlock()
		if mode == "timeout-empty" {
			return winutil.HelpCommandResult{
				CommandLine: winutil.FormatHelpCommandLine(exePath, opts.Args),
				ExitCode:    -1,
				TimedOut:    true,
				Duration:    10 * time.Second,
			}
		}
		return winutil.HelpCommandResult{
			CommandLine: winutil.FormatHelpCommandLine(exePath, opts.Args),
			Output:      "Usage: " + filepath.Base(exePath) + " " + opts.Args,
			ExitCode:    0,
			Duration:    15 * time.Millisecond,
		}
	}
	a.clipboardWriter = func(s string) {
		mu.Lock()
		copied = s
		mu.Unlock()
	}

	tt := ui.NewTester(a.View, 1020, 760)

	waitCalls := func(want int) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			mu.Lock()
			n := len(calls)
			mu.Unlock()
			if n >= want && !a.helpLoading {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %d helpRunner calls (loading=%v)", want, a.helpLoading)
	}

	// 1. 打开「查看程序帮助」，应默认执行 --help 且不带入 LaunchArgs
	a.openProgramHelpModal(a.managed[0], "", false)
	tt.Frame()
	waitCalls(1)
	tt.Frame()

	mu.Lock()
	first := calls[0]
	mu.Unlock()
	if !winutil.SamePath(first.exePath, mainExe) || first.opts.Args != "--help" || first.opts.Env["MY_ENV"] != "1" {
		t.Fatalf("unexpected first help call: %+v", first)
	}
	if !a.helpModalOpen.Peek() || !tt.HasText("程序帮助 — MyTool") || !tt.HasText("Usage: tool.exe --help") {
		t.Fatalf("expected program help modal output, texts: %q", tt.Texts())
	}
	if !tt.HasText("退出码 0 · 15ms") {
		t.Fatalf("expected exit code badge, texts: %q", tt.Texts())
	}

	// 2. 点击 -h 预设芯片应重新执行
	clickLabel(t, tt, "-h")
	waitCalls(2)
	tt.Frame()
	if !tt.HasText("Usage: tool.exe -h") {
		t.Fatalf("expected -h output after preset click, texts: %q", tt.Texts())
	}

	// 3. 在多可执行文件目录下切换目标程序
	relSub := filepath.Join("sub", "cli.exe")
	exeSel, ok := tt.AccessByRole(ui.RolePopUpButton, "tool.exe")
	if !ok {
		t.Fatalf("expected RolePopUpButton tool.exe in help modal")
	}
	tt.ClickAt(ui.Point{X: exeSel.Bounds.X + exeSel.Bounds.W/2, Y: exeSel.Bounds.Y + exeSel.Bounds.H/2})
	tt.Frame()
	subOpt, ok := tt.AccessByRole(ui.RoleListItem, relSub)
	if !ok {
		t.Fatalf("expected RoleOption %q in exe select popup, texts: %q", relSub, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: subOpt.Bounds.X + subOpt.Bounds.W/2, Y: subOpt.Bounds.Y + subOpt.Bounds.H/2})
	tt.Frame()
	waitCalls(3)
	tt.Frame()
	mu.Lock()
	third := calls[2]
	mu.Unlock()
	if !winutil.SamePath(third.exePath, subExe) {
		t.Fatalf("expected third call exe=%q, got %q", subExe, third.exePath)
	}
	if !tt.HasText("Usage: cli.exe -h") {
		t.Fatalf("expected sub exe output, texts: %q", tt.Texts())
	}

	// 4. 点击「复制输出」应写入剪贴板
	clickLabel(t, tt, "复制输出")
	mu.Lock()
	gotCopied := copied
	mu.Unlock()
	if gotCopied != "Usage: cli.exe -h" {
		t.Fatalf("clipboard copied = %q, want %q", gotCopied, "Usage: cli.exe -h")
	}

	// 5. 超时与空输出提示渲染
	mu.Lock()
	nextMode = "timeout-empty"
	mu.Unlock()
	clickLabel(t, tt, "--version")
	waitCalls(4)
	tt.Frame()
	if !tt.HasText("执行超时") || !tt.HasText("执行超过 10 秒已自动终止。该程序可能不支持命令行帮助，或为图形界面程序。") || !tt.HasText("程序未输出任何帮助信息。可尝试切换 -h、/? 等参数，或确认该程序支持命令行帮助。") {
		t.Fatalf("expected timeout and empty output hints, texts: %q", tt.Texts())
	}

	// 6. 关闭弹窗 -> 打开软件设置 -> 填写未保存参数 -> 从软件设置打开帮助 -> 关闭后应回到软件设置并保留草稿
	mu.Lock()
	nextMode = ""
	mu.Unlock()
	clickLabel(t, tt, "关闭")
	if a.helpModalOpen.Peek() {
		t.Fatalf("expected helpModalOpen=false after clicking close")
	}

	a.openSoftwareSettingsModal(a.managed[0])
	a.swSetTab = swSetTabArgs
	a.swSetArgs.Set("--custom-draft")
	a.bumpModal()
	tt.Frame()
	clickLabel(t, tt, "查看帮助 (--help)")
	waitCalls(5)
	tt.Frame()
	if a.swSettingsModalOpen.Peek() || !a.helpModalOpen.Peek() {
		t.Fatalf("expected swSettingsModalOpen=false and helpModalOpen=true, got sw=%v help=%v", a.swSettingsModalOpen.Peek(), a.helpModalOpen.Peek())
	}

	clickLabel(t, tt, "关闭")
	if a.helpModalOpen.Peek() || !a.swSettingsModalOpen.Peek() || a.swSetTab != swSetTabArgs || a.swSetArgs.Peek() != "--custom-draft" {
		t.Fatalf("expected return to software settings with tab & draft intact, help=%v sw=%v tab=%v args=%q", a.helpModalOpen.Peek(), a.swSettingsModalOpen.Peek(), a.swSetTab, a.swSetArgs.Peek())
	}
}

func TestLaunchPresetsInLaunchOtherMenu(t *testing.T) {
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

	toolDir := filepath.Join(installDir, "MyCLI")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mainExe := filepath.Join(toolDir, "cli.exe")
	altExe := filepath.Join(toolDir, "alt.exe")
	if err := os.WriteFile(mainExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(altExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	swSvc := software.NewService(setSvc)
	if err := swSvc.CompleteSoftwareAddition(software.PendingAddition{
		SoftwareName: "MyCLI",
		InstallPath:  toolDir,
	}, mainExe); err != nil {
		t.Fatal(err)
	}
	list, err := swSvc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("LoadManagedSoftware failed: %v len=%d", err, len(list))
	}

	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)
	a.homeNotConfigured = false
	a.homeLoading = false
	a.managed = list
	a.exeCache[strings.ToLower(mainExe)] = &exeMeta{desc: "MyCLI"}
	// 初始模拟单可执行文件且无预设：不应出现「启动其他程序」按钮
	a.altCache[strings.ToLower(toolDir)] = &altExecEntry{paths: []string{mainExe}}

	type launchCall struct {
		exePath string
		opts    winutil.LaunchOptions
	}
	var (
		mu       sync.Mutex
		launches []launchCall
	)
	a.launchFunc = func(exePath, _ string, opts winutil.LaunchOptions) error {
		mu.Lock()
		launches = append(launches, launchCall{exePath: exePath, opts: opts})
		mu.Unlock()
		return nil
	}

	tt := ui.NewTester(a.View, 1020, 760)
	if _, ok := tt.AccessNamed("启动其他程序"); ok {
		t.Fatalf("did not expect Launch Other Program button when single exe has no presets")
	}

	// 1. 打开软件设置：验证左侧 5 项导航吸顶排列、常规管理整合功能、多程序启动参数、快捷启动预设与保存
	a.openSoftwareSettingsModal(a.managed[0])
	a.swSetArgs.Set("--default-arg")
	a.swSetEnvText.Set("CLI_MODE=test")
	tt.Frame()

	for _, navLabel := range []string{"常规管理", "系统用户 Path", "启动参数", "快捷启动方式", "临时环境变量"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, navLabel); !ok {
			t.Fatalf("expected left nav tab %q in software settings modal", navLabel)
		}
	}
	genNav, _ := tt.AccessByRole(ui.RoleButton, "常规管理")
	envNav, _ := tt.AccessByRole(ui.RoleButton, "临时环境变量")
	if genNav.Bounds.Y > 250 || envNav.Bounds.Y <= genNav.Bounds.Y {
		t.Fatalf("expected top-aligned left nav items, gen=%+v env=%+v", genNav.Bounds, envNav.Bounds)
	}
	for _, wantGen := range []string{"状态与快捷操作", "打开", "创建备份", "添加到开始菜单", "打开软件文件夹", "主程序设置", "修改软件文件夹", "移除或删除软件"} {
		if !tt.HasText(wantGen) {
			t.Fatalf("expected General tab item %q, texts: %q", wantGen, tt.Texts())
		}
	}

	// 切换到「启动参数」标签页，为备选程序 alt.exe 配置命令行启动参数 --alt-flag
	clickLabel(t, tt, "启动参数")
	if a.swSetTab != swSetTabArgs || !tt.HasText("启动命令预览") {
		t.Fatalf("expected switch to args tab with preview, tab=%v texts=%q", a.swSetTab, tt.Texts())
	}
	argsExeSel, ok := tt.AccessByRole(ui.RolePopUpButton, "cli.exe (主程序)")
	if !ok {
		t.Fatalf("expected Target Executable select in Launch Args tab, access=%+v", tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: argsExeSel.Bounds.X + argsExeSel.Bounds.W/2, Y: argsExeSel.Bounds.Y + argsExeSel.Bounds.H/2})
	tt.Frame()
	altOpt, ok := tt.AccessByRole(ui.RoleListItem, "alt.exe")
	if !ok {
		t.Fatalf("expected alt.exe option in Launch Args target select")
	}
	tt.ClickAt(ui.Point{X: altOpt.Bounds.X + altOpt.Bounds.W/2, Y: altOpt.Bounds.Y + altOpt.Bounds.H/2})
	tt.Frame()
	if a.swSetArgsExe != "alt.exe" {
		t.Fatalf("expected swSetArgsExe=alt.exe, got %q", a.swSetArgsExe)
	}
	a.swSetAltArgs = map[string]string{"alt.exe": "--alt-flag"}
	a.bumpModal()
	tt.Frame()
	if !tt.HasText("alt.exe --alt-flag") {
		t.Fatalf("expected preview for alt.exe --alt-flag, texts: %q", tt.Texts())
	}

	// 切换到「快捷启动方式」标签页
	clickLabel(t, tt, "快捷启动方式")
	if a.swSetTab != swSetTabPresets {
		t.Fatalf("expected switch to presets tab, got %v", a.swSetTab)
	}

	var presetFields []ui.AccessInfo
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Bounds.Y > 150 {
			presetFields = append(presetFields, info)
		}
	}
	if len(presetFields) != 2 {
		t.Fatalf("expected 2 preset text fields in modal, got %+v", presetFields)
	}
	nameRect := presetFields[0].Bounds
	argsRect := presetFields[1].Bounds
	if nameRect.W < 360 || argsRect.W < 360 || argsRect.Y <= nameRect.Y {
		t.Fatalf("expected stacked full-width preset inputs without truncation, name=%+v args=%+v", nameRect, argsRect)
	}

	// 先测试空名称校验
	a.swSetPresetArgs.Set("--oops")
	tt.Frame()
	clickLabel(t, tt, "添加到菜单")
	if a.swSetPresetError == "" || !tt.HasText("请输入快捷启动名称。") {
		t.Fatalf("expected preset name validation error, err=%q texts=%q", a.swSetPresetError, tt.Texts())
	}

	// 添加第一个预设「开发模式」（跟随主程序）
	a.swSetPresetName.Set("开发模式")
	a.swSetPresetArgs.Set("--port 8080 --dev")
	tt.Frame()
	clickLabel(t, tt, "添加到菜单")
	if len(a.swSetPresets) != 1 {
		t.Fatalf("expected 1 preset after add, got %d", len(a.swSetPresets))
	}

	// 添加第二个预设「纯净启动」（无参数）
	a.swSetPresetName.Set("纯净启动")
	a.swSetPresetArgs.Set("")
	tt.Frame()
	clickLabel(t, tt, "添加到菜单")
	if len(a.swSetPresets) != 2 {
		t.Fatalf("expected 2 presets after add, got %d", len(a.swSetPresets))
	}

	// 向下滚动后点击第二个预设的上移按钮，将其移至首位
	tt.Scroll(ui.Point{X: 510, Y: 380}, 0, 200)
	tt.Frame()
	secondID := a.swSetPresets[1].ID
	allBtns := tt.AccessAll()
	var upBtns []ui.AccessInfo
	for _, info := range allBtns {
		if info.Role == ui.RoleButton && info.Name == "上移" {
			upBtns = append(upBtns, info)
		}
	}
	if len(upBtns) != 2 || !upBtns[0].Disabled || upBtns[1].Disabled {
		t.Fatalf("expected 2 move-up buttons with first disabled and second enabled, got %+v", upBtns)
	}
	tt.ClickAt(ui.Point{X: upBtns[1].Bounds.X + upBtns[1].Bounds.W/2, Y: upBtns[1].Bounds.Y + upBtns[1].Bounds.H/2})
	tt.Frame()
	if a.swSetPresets[0].ID != secondID {
		t.Fatalf("expected second preset moved to index 0, got %+v", a.swSetPresets)
	}

	// 编辑首位预设为「安全模式」
	editBtn, ok := tt.AccessByRole(ui.RoleButton, "编辑快捷启动")
	if !ok {
		t.Fatalf("expected edit preset button")
	}
	tt.ClickAt(ui.Point{X: editBtn.Bounds.X + editBtn.Bounds.W/2, Y: editBtn.Bounds.Y + editBtn.Bounds.H/2})
	tt.Frame()
	a.swSetPresetName.Set("安全模式")
	tt.Frame()
	clickLabel(t, tt, "更新")
	if a.swSetPresets[0].Name != "安全模式" {
		t.Fatalf("expected updated preset name 安全模式, got %+v", a.swSetPresets)
	}

	// 滚回顶部表单，添加第三个预设「调试工具」，指定目标程序为 alt.exe
	tt.Scroll(ui.Point{X: 510, Y: 380}, 0, -200)
	tt.Frame()
	presetExeSel, ok := tt.AccessByRole(ui.RolePopUpButton, "跟随主程序（cli.exe）")
	if !ok {
		t.Fatalf("expected Target Executable select in Presets tab")
	}
	tt.ClickAt(ui.Point{X: presetExeSel.Bounds.X + presetExeSel.Bounds.W/2, Y: presetExeSel.Bounds.Y + presetExeSel.Bounds.H/2})
	tt.Frame()
	presetAltOpt, ok := tt.AccessByRole(ui.RoleListItem, "alt.exe")
	if !ok {
		t.Fatalf("expected alt.exe option in Preset target select")
	}
	tt.ClickAt(ui.Point{X: presetAltOpt.Bounds.X + presetAltOpt.Bounds.W/2, Y: presetAltOpt.Bounds.Y + presetAltOpt.Bounds.H/2})
	tt.Frame()
	a.swSetPresetName.Set("调试工具")
	a.swSetPresetArgs.Set("--preset-alt")
	tt.Frame()
	clickLabel(t, tt, "添加到菜单")
	if len(a.swSetPresets) != 3 || a.swSetPresets[2].ExecutablePath != "alt.exe" {
		t.Fatalf("expected 3rd preset targeting alt.exe, got %+v", a.swSetPresets)
	}

	// 保存配置并同步内存列表
	clickLabel(t, tt, "保存")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.homeLoading && len(a.managed) == 1 && len(a.managed[0].LaunchPresets) == 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(a.managed[0].LaunchPresets) != 3 || a.managed[0].AltLaunchArgs["alt.exe"] != "--alt-flag" {
		t.Fatalf("expected 3 persisted LaunchPresets and altLaunchArgs, got %+v", a.managed[0])
	}
	tt.Frame()

	// 2. 单可执行文件下因存在预设，应展示「启动其他程序」按钮；点击应列出预设并触发带预设参数与目标程序的启动
	launchOtherBtn, ok := tt.AccessNamed("启动其他程序")
	if !ok {
		t.Fatalf("expected Launch Other Program button when presets exist")
	}
	tt.ClickAt(ui.Point{X: launchOtherBtn.Bounds.X + launchOtherBtn.Bounds.W/2, Y: launchOtherBtn.Bounds.Y + launchOtherBtn.Bounds.H/2})
	tt.Frame()
	if !tt.HasText("安全模式") || !tt.HasText("开发模式") || !tt.HasText("调试工具") || !tt.HasText("--port 8080 --dev") {
		t.Fatalf("expected presets inside Launch Other Program menu, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "开发模式")
	mu.Lock()
	gotCount := len(launches)
	firstLaunch := launches[0]
	mu.Unlock()
	if gotCount != 1 || !winutil.SamePath(firstLaunch.exePath, mainExe) ||
		firstLaunch.opts.Args != "--port 8080 --dev" || firstLaunch.opts.Env["CLI_MODE"] != "test" {
		t.Fatalf("unexpected preset launch call: count=%d call=%+v", gotCount, firstLaunch)
	}

	// 点击指定目标程序 alt.exe 的预设「调试工具」
	tt.ClickAt(ui.Point{X: launchOtherBtn.Bounds.X + launchOtherBtn.Bounds.W/2, Y: launchOtherBtn.Bounds.Y + launchOtherBtn.Bounds.H/2})
	tt.Frame()
	clickLabel(t, tt, "调试工具")
	mu.Lock()
	altPresetLaunch := launches[1]
	mu.Unlock()
	if !winutil.SamePath(altPresetLaunch.exePath, altExe) || altPresetLaunch.opts.Args != "--preset-alt" {
		t.Fatalf("unexpected alt preset launch call: %+v", altPresetLaunch)
	}

	// 3. 同时存在备选可执行文件 alt.exe 时，菜单中应同时展示预设与备选程序，且点击 alt.exe 应自动附带已配置的 --alt-flag
	a.altCache[strings.ToLower(toolDir)] = &altExecEntry{paths: []string{mainExe, altExe}}
	a.bumpMeta()
	tt.Frame()
	launchOtherBtn, ok = tt.AccessNamed("启动其他程序")
	if !ok {
		t.Fatalf("expected Launch Other Program button")
	}
	tt.ClickAt(ui.Point{X: launchOtherBtn.Bounds.X + launchOtherBtn.Bounds.W/2, Y: launchOtherBtn.Bounds.Y + launchOtherBtn.Bounds.H/2})
	tt.Frame()
	if !tt.HasText("开发模式") || !tt.HasText("alt.exe") {
		t.Fatalf("expected both preset and alt.exe in menu, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "alt.exe")
	mu.Lock()
	altExeLaunch := launches[2]
	mu.Unlock()
	if !winutil.SamePath(altExeLaunch.exePath, altExe) || altExeLaunch.opts.Args != "--alt-flag" {
		t.Fatalf("unexpected alt.exe launch call: %+v", altExeLaunch)
	}

	// 4. 右键菜单中也应出现「启动其他程序」子菜单
	if err := tt.RightClick("MyCLI"); err != nil {
		t.Fatalf("right click MyCLI failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("启动其他程序") {
		t.Fatalf("expected Launch Other Program submenu in context menu, texts: %q", tt.Texts())
	}
}

func TestSoftwareSettingsModalResponsiveSizeAndButtons(t *testing.T) {
	a := newTestApp(t)
	exe := filepath.Clean(`C:\Portable\Tool\tool.exe`)
	dir := filepath.Clean(`C:\Portable\Tool`)
	arch := filepath.Clean(`C:\Portable\~archives\Tool.zip`)
	a.exeCache[strings.ToLower(exe)] = &exeMeta{desc: "MyTool"}
	a.altCache[strings.ToLower(dir)] = &altExecEntry{paths: []string{exe}}
	a.managed = []model.Software{
		{
			ID:             "sw-resp",
			Name:           "MyTool",
			Status:         model.StatusManaged,
			InstallExists:  true,
			ArchiveExists:  true,
			InstallPath:    dir,
			ExecutablePath: exe,
			ArchivePath:    arch,
		},
	}

	a.openSoftwareSettingsModal(a.managed[0])

	smallTT := ui.NewTester(a.View, 720, 520)
	for _, label := range []string{"查看帮助 (--help)", "打开", "创建备份", "添加到开始菜单", "打开软件文件夹", "打开归档文件夹"} {
		if _, ok := smallTT.AccessByRole(ui.RoleButton, label); !ok {
			t.Fatalf("expected icon button %q in software settings modal", label)
		}
	}
	smallClear, _ := smallTT.AccessByRole(ui.RoleButton, "清空启动配置")
	smallSave, _ := smallTT.AccessByRole(ui.RoleButton, "保存")

	largeTT := ui.NewTester(a.View, 1280, 880)
	largeClear, _ := largeTT.AccessByRole(ui.RoleButton, "清空启动配置")
	largeSave, _ := largeTT.AccessByRole(ui.RoleButton, "保存")

	smallSpan := (smallSave.Bounds.X + smallSave.Bounds.W) - smallClear.Bounds.X
	largeSpan := (largeSave.Bounds.X + largeSave.Bounds.W) - largeClear.Bounds.X
	if largeSpan <= smallSpan+100 || largeSave.Bounds.Y <= smallSave.Bounds.Y+100 {
		t.Fatalf("expected software settings modal to expand with window size: smallSpan=%.1f smallSaveY=%.1f largeSpan=%.1f largeSaveY=%.1f",
			smallSpan, smallSave.Bounds.Y, largeSpan, largeSave.Bounds.Y)
	}
}

func TestContextMenuShowsLaunchOtherForAltExecutablesWithoutPresets(t *testing.T) {
	a := newTestApp(t)
	dirWithAlts := filepath.Clean(`C:\Portable\OfficeTool`)
	mainExe := filepath.Join(dirWithAlts, "Office Tool Plus.exe")
	altExe := filepath.Join(dirWithAlts, "OfficeToolCLI.exe")

	dirSingle := filepath.Clean(`C:\Portable\SingleApp`)
	singleExe := filepath.Join(dirSingle, "SingleApp.exe")

	a.exeCache[strings.ToLower(mainExe)] = &exeMeta{desc: "Office Tool Plus"}
	a.exeCache[strings.ToLower(singleExe)] = &exeMeta{desc: "SingleApp"}
	a.altCache[strings.ToLower(dirWithAlts)] = &altExecEntry{paths: []string{mainExe, altExe}}
	a.altCache[strings.ToLower(dirSingle)] = &altExecEntry{paths: []string{singleExe}}

	a.managed = []model.Software{
		{
			ID:             "sw-alts",
			Name:           "Office Tool Plus",
			Status:         model.StatusManaged,
			InstallExists:  true,
			InstallPath:    dirWithAlts,
			ExecutablePath: mainExe,
		},
		{
			ID:             "sw-single",
			Name:           "SingleApp",
			Status:         model.StatusManaged,
			InstallExists:  true,
			InstallPath:    dirSingle,
			ExecutablePath: singleExe,
		},
	}

	tt := ui.NewTester(a.View, 1020, 720)

	// 无快捷启动预设但存在其他可执行程序时，右键菜单应显示「启动其他程序」
	if err := tt.RightClick("Office Tool Plus"); err != nil {
		t.Fatalf("right click Office Tool Plus failed: %v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, "启动其他程序"); !ok {
		t.Fatalf("expected Launch Other Program submenu when alt executables exist without presets, access: %+v", tt.AccessAll())
	}

	// 关闭菜单后检查单主程序且无预设的软件，不应显示「启动其他程序」菜单项
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.RightClick("SingleApp"); err != nil {
		t.Fatalf("right click SingleApp failed: %v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, "启动其他程序"); ok {
		t.Fatalf("did not expect Launch Other Program submenu when only main exe exists without presets, access: %+v", tt.AccessAll())
	}
}

func TestIsMarkdownContent(t *testing.T) {
	mdCases := []string{
		"### 新增\n- 修复问题",
		"- 支持 **加粗** 文本",
		"1. 第一项\n2. 第二项",
		"修复了 `config.json` 读取问题",
		"详情查看 [发布页](https://github.com/youzhiran/CarryDock)",
		"> 注意：请先备份数据",
		"```go\nfmt.Println(1)\n```",
	}
	for _, src := range mdCases {
		if !isMarkdownContent(src) {
			t.Fatalf("expected isMarkdownContent(%q) = true", src)
		}
	}

	plainCases := []string{
		"",
		"   \n  ",
		"v0.9.4+109\n修复了部分已知问题，提升稳定性。",
		"Release 1.0.0: performance improvements and bug fixes.",
	}
	for _, src := range plainCases {
		if isMarkdownContent(src) {
			t.Fatalf("expected isMarkdownContent(%q) = false", src)
		}
	}
}

func TestChangelogModalCurrentAndLatestWithMarkdown(t *testing.T) {
	prevEmbedded := version.EmbeddedChangelog()
	t.Cleanup(func() {
		version.SetEmbeddedChangelog(prevEmbedded)
	})
	version.SetEmbeddedChangelog("## [" + version.FullVersion() + "] - 2026-12-01\n\n### 当前版本新增\n- 内置 **当前更新说明** 与 `local_cfg` 支持\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/releases/latest":
			_, _ = w.Write([]byte(`{
				"tag_name": "v99.0.0+9999",
				"body": "### 最新版特性\n- 支持 **Markdown 渲染** 与 ` + "`auto_detect`" + `",
				"published_at": "2026-12-02T09:00:00Z",
				"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.0.0%2B9999",
				"assets": [
					{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/CarryDock.zip"}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewServiceWithEndpoint(srv.URL+"/releases/latest", srv.Client())
	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "关于与日志")
	tt.Frame()

	if _, ok := tt.AccessByRole(ui.RoleButton, "当前版本更新日志"); !ok {
		t.Fatalf("expected 当前版本更新日志 button in Settings About card, texts: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "最新版本更新日志"); !ok {
		t.Fatalf("expected 最新版本更新日志 button in Settings About card, texts: %q", tt.Texts())
	}

	// 1. 点击「当前版本更新日志」，验证内置当前版本 Markdown 渲染
	clickLabel(t, tt, "当前版本更新日志")
	if !a.changelogModalOpen.Peek() || a.changelogMode != changelogModeCurrent {
		t.Fatalf("expected changelog modal opened in current mode, open=%v mode=%v", a.changelogModalOpen.Peek(), a.changelogMode)
	}
	if !tt.HasText("当前版本新增") || !tt.HasText("当前更新说明") || tt.HasText("### 当前版本新增") || tt.HasText("**当前更新说明**") {
		t.Fatalf("expected rendered Markdown for current changelog without raw syntax, texts: %q", tt.Texts())
	}

	// 2. 切换到「最新版本」，等待远程获取并验证 Markdown 渲染及「立即更新」跳转
	clickLabel(t, tt, "最新版本")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.changelogLatestLoading && a.latestReleaseCache != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()

	if a.latestReleaseCache == nil || a.latestReleaseCache.Version != "v99.0.0+9999" {
		t.Fatalf("expected latest release cached, got %+v err=%q", a.latestReleaseCache, a.changelogLatestErr)
	}
	if !tt.HasText("v99.0.0+9999") || !tt.HasText("最新版特性") || !tt.HasText("Markdown 渲染") || tt.HasText("### 最新版特性") || tt.HasText("**Markdown 渲染**") {
		t.Fatalf("expected rendered Markdown for latest changelog without raw syntax, texts: %q", tt.Texts())
	}

	// 3. 点击「立即更新」跳转到更新弹窗，同样以 Markdown 渲染更新日志
	clickLabel(t, tt, "立即更新")
	if a.changelogModalOpen.Peek() || !a.updateModalOpen.Peek() {
		t.Fatalf("expected transition from changelog modal to update modal, cl=%v upd=%v", a.changelogModalOpen.Peek(), a.updateModalOpen.Peek())
	}
	if !tt.HasText("最新版特性") || !tt.HasText("Markdown 渲染") || tt.HasText("### 最新版特性") {
		t.Fatalf("expected rendered Markdown in update modal, texts: %q", tt.Texts())
	}
}

func TestChangelogAllReleasesAndMultiVersionUpdateModal(t *testing.T) {
	prevEmbedded := version.EmbeddedChangelog()
	t.Cleanup(func() {
		version.SetEmbeddedChangelog(prevEmbedded)
	})
	version.SetEmbeddedChangelog("## [0.9.7+112] - 2026-12-12\n\n- 内置 112 变更\n\n## [0.9.6+111] - 2026-12-07\n\n- 内置 111 变更\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/releases" {
			_, _ = w.Write([]byte(`[
				{
					"tag_name": "v99.3.0+9903",
					"body": "### 版本 103 亮点\n- 新增 **多版本日志聚合**",
					"published_at": "2026-12-13T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.3.0%2B9903",
					"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/103.zip"}]
				},
				{
					"tag_name": "v99.2.0+9902",
					"body": "### 版本 102 优化\n- 优化渲染性能",
					"published_at": "2026-12-12T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.2.0%2B9902",
					"assets": []
				},
				{
					"tag_name": "v99.1.0+9901",
					"body": "### 版本 101 修复\n- 修复启动问题",
					"published_at": "2026-12-11T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.1.0%2B9901",
					"assets": []
				},
				{
					"tag_name": "v0.0.1+1",
					"body": "远古版本日志条目",
					"published_at": "2026-01-01T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v0.0.1%2B1",
					"assets": []
				},
				{
					"tag_name": "v99.9.0+9999-rc1",
					"body": "预发布隐藏内容",
					"prerelease": true,
					"assets": []
				}
			]`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewServiceWithEndpoint(srv.URL+"/releases/latest", srv.Client())
	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)
	a.page.Set(pageSettings)

	tt := ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "关于与日志")
	tt.Frame()

	// 1. 点击设置页「全部版本」按钮打开更新日志弹窗并一次性拉取多版本列表
	clickLabel(t, tt, "全部版本")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.changelogLatestLoading && len(a.remoteReleasesCache) == 4 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()

	if a.changelogMode != changelogModeAll || len(a.remoteReleasesCache) != 4 {
		t.Fatalf("expected changelogModeAll with 4 cached releases, mode=%v len=%d err=%q", a.changelogMode, len(a.remoteReleasesCache), a.changelogLatestErr)
	}
	for _, want := range []string{"共 4 个版本", "v99.3.0+9903", "v99.2.0+9902", "v99.1.0+9901", "多版本日志聚合", "优化渲染性能", "修复启动问题"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in all-releases changelog modal, texts: %q", want, tt.Texts())
		}
	}
	if tt.HasText("预发布隐藏内容") {
		t.Fatalf("prerelease notes should not appear in changelog modal")
	}

	// 2. 验证「全部折叠」与「全部展开」交互
	clickLabel(t, tt, "全部折叠")
	if tt.HasText("多版本日志聚合") {
		t.Fatalf("expected release body hidden after collapsing all, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "全部展开")
	if !tt.HasText("多版本日志聚合") {
		t.Fatalf("expected release body visible after expanding all, texts: %q", tt.Texts())
	}

	// 3. 切换到「最新版本」Tab，应显示跨 3 个版本的待更新提示条
	clickLabel(t, tt, "最新版本")
	if !tt.HasText("距当前版本共有 3 个待更新版本") {
		t.Fatalf("expected pending multi-version hint in latest tab, texts: %q", tt.Texts())
	}

	// 4. 点击「立即更新」进入更新提示弹窗，应一次性显示 9903、9902、9901 三个版本的更新详情，且不含历史旧版本
	clickLabel(t, tt, "立即更新")
	if a.changelogModalOpen.Peek() || !a.updateModalOpen.Peek() {
		t.Fatalf("expected update modal opened from changelog modal, cl=%v upd=%v", a.changelogModalOpen.Peek(), a.updateModalOpen.Peek())
	}
	for _, want := range []string{"发现新版本：v99.3.0+9903", "包含 3 个版本的更新", "v99.3.0+9903", "v99.2.0+9902", "v99.1.0+9901", "多版本日志聚合", "优化渲染性能", "修复启动问题"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in multi-version update modal, texts: %q", want, tt.Texts())
		}
	}
	if tt.HasText("远古版本日志条目") {
		t.Fatalf("older release notes should not appear in update modal")
	}

	// 5. 离线/网络失败场景下，「全部版本」应回退展示内置 CHANGELOG.md 的全部历史版本
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message": "upstream unavailable"}`))
	}))
	t.Cleanup(errSrv.Close)

	store2 := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	setSvc2 := settings.NewService(store2)
	swSvc2 := software.NewService(setSvc2)
	updSvc2 := updater.NewServiceWithEndpoint(errSrv.URL+"/releases/latest", errSrv.Client())
	offlineApp := New(setSvc2, swSvc2, updSvc2, nil)
	t.Cleanup(offlineApp.WaitBackground)

	tt2 := ui.NewTester(offlineApp.View, 1020, 760)
	offlineApp.openChangelogModal(changelogModeAll)
	deadline2 := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline2) {
		tt2.Frame()
		if !offlineApp.changelogLatestLoading && offlineApp.changelogLatestErr != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt2.Frame()

	for _, want := range []string{"以下展示内置历史更新日志", "v0.9.7+112", "内置 112 变更", "v0.9.6+111", "内置 111 变更"} {
		if !tt2.HasText(want) {
			t.Fatalf("expected offline fallback %q in all-releases modal, texts: %q", want, tt2.Texts())
		}
	}
}

func TestExternalFolderShortcutsFilterDisplayAndModal(t *testing.T) {
	a := newTestApp(t)
	installDir := filepath.Join(t.TempDir(), "Portable")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatalf("mkdir installDir: %v", err)
	}
	if err := a.settingsSvc.SaveInstallPath(installDir); err != nil {
		t.Fatalf("SaveInstallPath: %v", err)
	}
	extDir := filepath.Join(t.TempDir(), "ExtSuite")
	toolDir := filepath.Join(extDir, "CPUZ")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatalf("mkdir toolDir: %v", err)
	}
	toolExe := filepath.Join(toolDir, "cpuz_x64.exe")
	if err := os.WriteFile(toolExe, []byte("stub"), 0o644); err != nil {
		t.Fatalf("write toolExe: %v", err)
	}

	a.managed = []model.Software{
		{
			ID:             "m1",
			Name:           "LocalApp",
			InstallPath:    `C:\Portable\LocalApp`,
			ExecutablePath: `C:\Portable\LocalApp\app.exe`,
			Status:         model.StatusManaged,
			InstallExists:  true,
		},
		{
			ID:               "ext1",
			Name:             "OldExt",
			CustomName:       "CPU-Z 自定义",
			InstallPath:      filepath.Join(t.TempDir(), "OldTool"),
			ExecutablePath:   filepath.Join(t.TempDir(), "old.exe"),
			ExternalRoot:     extDir,
			IsExternal:       true,
			Status:           model.StatusManaged,
			InstallExists:    true,
			ExecutableExists: true,
		},
	}

	if got := a.displayNameFor(a.managed[1]); got != "CPU-Z 自定义" {
		t.Fatalf("expected CustomName priority, got %q", got)
	}

	// 验证外部筛选标签、外部徽章与切换筛选
	tt := ui.NewTester(a.View, 1020, 720)
	if !tt.HasText("外部快捷方式") || !tt.HasText("外部") || !tt.HasText("CPU-Z 自定义") {
		t.Fatalf("expected external filter chip and badge, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "外部快捷方式")
	clickLabel(t, tt, "全部外部文件夹 (1)")
	if a.homeFilter != homeFilterExternal {
		t.Fatalf("expected homeFilterExternal, got %v", a.homeFilter)
	}
	managed, _ := a.visibleHomeItems()
	if len(managed) != 1 || managed[0].ID != "ext1" {
		t.Fatalf("expected only ext1 under external filter, got %+v", managed)
	}

	// 验证只读删除弹窗不提供磁盘删除勾选框
	a.openDeleteSoftwareModal(a.managed[1])
	tt.Frame()
	if !tt.HasText("移除外部快捷方式 \"CPU-Z 自定义\"") || tt.HasText("同时删除软件安装目录") {
		t.Fatalf("expected read-only remove dialog without delete dir checkbox, texts: %q", tt.Texts())
	}
	a.deleteModalOpen.Set(false)
	tt.Frame()

	// 验证拖放文件夹触发外部文件夹扫描预览弹窗并导入到新建启动器分组
	a.handleDroppedPaths([]string{extDir})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.extFolderModalOpen.Peek() && !a.extFolderLoading && a.extFolderResult != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !a.extFolderModalOpen.Peek() || a.extFolderResult == nil || len(a.extFolderResult.Candidates) != 1 {
		t.Fatalf("expected external folder modal with 1 candidate, open=%v res=%+v err=%q",
			a.extFolderModalOpen.Peek(), a.extFolderResult, a.extFolderError)
	}
	if !tt.HasText("添加外部文件夹快捷方式") || !tt.HasText("CPUZ") || !tt.HasText("导入所选 (1)") {
		t.Fatalf("expected external folder modal texts, got: %q", tt.Texts())
	}

	clickLabel(t, tt, "导入所选 (1)")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.busyOpen.Peek() && len(a.managed) == 1 && a.managed[0].Name == "CPUZ" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if len(a.managed) != 1 || !a.managed[0].IsExternal || a.managed[0].Name != "CPUZ" {
		t.Fatalf("expected imported CPUZ in managed list, got %+v", a.managed)
	}
	hasExtGroup := false
	for _, g := range a.launcherLayout.Groups {
		if g.Title == "ExtSuite" && len(g.Tiles) == 1 && g.Tiles[0].SoftwareID == a.managed[0].ID {
			hasExtGroup = true
			break
		}
	}
	if !hasExtGroup {
		t.Fatalf("expected ExtSuite launcher group with imported tile, groups=%+v", a.launcherLayout.Groups)
	}
}

func TestHomeFilterByExternalFolder(t *testing.T) {
	a := newTestApp(t)
	a.managed = []model.Software{
		{
			ID:             "m1",
			Name:           "LocalApp",
			InstallPath:    `C:\Portable\LocalApp`,
			ExecutablePath: `C:\Portable\LocalApp\app.exe`,
			Status:         model.StatusManaged,
			InstallExists:  true,
		},
		{
			ID:             "e1",
			Name:           "CPUZ",
			InstallPath:    `C:\图吧工具箱\图吧工具箱202608\tools\CPUZ`,
			ExecutablePath: `C:\图吧工具箱\图吧工具箱202608\tools\CPUZ\cpuz_x64.exe`,
			ExternalRoot:   `C:\图吧工具箱\图吧工具箱202608`,
			IsExternal:     true,
			Status:         model.StatusManaged,
			InstallExists:  true,
		},
		{
			ID:             "e2",
			Name:           "Dism++",
			InstallPath:    `C:\图吧工具箱\图吧工具箱202608\tools\Dism++`,
			ExecutablePath: `C:\图吧工具箱\图吧工具箱202608\tools\Dism++\Dism++x64.exe`,
			ExternalRoot:   `C:\图吧工具箱\图吧工具箱202608`,
			IsExternal:     true,
			Status:         model.StatusManaged,
			InstallExists:  true,
		},
		{
			ID:             "e3",
			Name:           "AlphaTool",
			InstallPath:    `D:\DriveA\Tools\Alpha`,
			ExecutablePath: `D:\DriveA\Tools\Alpha\alpha.exe`,
			ExternalRoot:   `D:\DriveA\Tools`,
			IsExternal:     true,
			Status:         model.StatusManaged,
			InstallExists:  true,
		},
		{
			ID:             "e4",
			Name:           "BetaTool",
			InstallPath:    `E:\DriveB\Tools\Beta`,
			ExecutablePath: `E:\DriveB\Tools\Beta\beta.exe`,
			ExternalRoot:   `E:\DriveB\Tools`,
			IsExternal:     true,
			Status:         model.StatusManaged,
			InstallExists:  true,
		},
	}

	tt := ui.NewTester(a.View, 1020, 720)

	// 1. 验证合并后的单一「外部快捷方式」下拉筛选芯片与同名外部文件夹消歧标签
	if tt.HasText("按外部文件夹") || !tt.HasText("外部快捷方式") {
		t.Fatalf("expected merged '外部快捷方式' chip without separate '按外部文件夹' button, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "外部快捷方式")
	if !tt.HasText("全部外部文件夹 (4)") || !tt.HasText("图吧工具箱202608 (2)") ||
		!tt.HasText("Tools (DriveA) (1)") || !tt.HasText("Tools (DriveB) (1)") {
		t.Fatalf("expected external folder options in dropdown menu, texts: %q", tt.Texts())
	}

	// 2. 选择特定外部文件夹（图吧工具箱202608）
	clickLabel(t, tt, "图吧工具箱202608 (2)")
	if a.homeFilter != homeFilterExternal || a.homeExternalRoot != normalizePathKey(`C:\图吧工具箱\图吧工具箱202608`) {
		t.Fatalf("unexpected filter state: filter=%v root=%q", a.homeFilter, a.homeExternalRoot)
	}
	managed, _ := a.visibleHomeItems()
	if len(managed) != 2 || managed[0].ID != "e1" || managed[1].ID != "e2" {
		t.Fatalf("expected [e1 e2], got %+v", managed)
	}
	if !tt.HasText("CPUZ") || !tt.HasText("Dism++") || tt.HasText("AlphaTool") || tt.HasText("LocalApp") {
		t.Fatalf("expected only 图吧工具箱202608 items rendered, texts: %q", tt.Texts())
	}

	// 3. 叠加搜索关键词过滤
	a.searchQuery.Set("cpuz")
	tt.Frame()
	managed, _ = a.visibleHomeItems()
	if len(managed) != 1 || managed[0].ID != "e1" {
		t.Fatalf("expected only e1 when combining folder filter and search, got %+v", managed)
	}
	a.searchQuery.Set("")
	tt.Frame()

	// 4. 在下拉菜单切换回「全部外部文件夹 (4)」
	clickLabel(t, tt, "图吧工具箱202608")
	clickLabel(t, tt, "全部外部文件夹 (4)")
	if a.homeFilter != homeFilterExternal || a.homeExternalRoot != "" {
		t.Fatalf("expected cleared homeExternalRoot, got filter=%v root=%q", a.homeFilter, a.homeExternalRoot)
	}
	managed, _ = a.visibleHomeItems()
	if len(managed) != 4 {
		t.Fatalf("expected all 4 external items, got %d", len(managed))
	}

	// 5. 选中某外部文件夹后切到「已托管」应清空 homeExternalRoot
	clickLabel(t, tt, "外部快捷方式")
	clickLabel(t, tt, "Tools (DriveA) (1)")
	if a.homeExternalRoot == "" {
		t.Fatalf("expected homeExternalRoot set for Tools (DriveA)")
	}
	clickLabel(t, tt, "已托管")
	if a.homeFilter != homeFilterManaged || a.homeExternalRoot != "" {
		t.Fatalf("expected homeFilterManaged and empty homeExternalRoot, got filter=%v root=%q", a.homeFilter, a.homeExternalRoot)
	}

	// 6. 选中文件夹的外部软件全部被移除时自动清空失效的 homeExternalRoot
	a.homeFilter = homeFilterExternal
	a.homeExternalRoot = normalizePathKey(`D:\DriveA\Tools`)
	a.managed = a.managed[:3] // 移除 e3 和 e4
	a.bumpHome()
	tt.Frame()
	if a.homeExternalRoot != "" {
		t.Fatalf("expected stale homeExternalRoot cleared automatically, got %q", a.homeExternalRoot)
	}
}

func TestHomeBatchManagementFlow(t *testing.T) {
	a := newTestApp(t)
	installDir := filepath.Join(t.TempDir(), "Portable")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.settingsSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}

	extRoot := filepath.Join(t.TempDir(), "ToolboxRoot")
	extDir := filepath.Join(extRoot, "CPUZ")
	extExe := filepath.Join(extDir, "cpuz_x64.exe")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extExe, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 通过服务导入 1 个外部快捷方式与 1 个普通托管软件，以便测试完整持久化批量移除
	sum, err := a.softwareSvc.ImportExternalShortcuts([]software.ExternalImportItem{{
		Name:           "CPUZ",
		InstallPath:    extDir,
		ExecutablePath: extExe,
		ExternalRoot:   extRoot,
	}})
	if err != nil || len(sum.Added) != 1 {
		t.Fatalf("ImportExternalShortcuts failed: %v", err)
	}
	normalDir := filepath.Join(installDir, "NormalApp")
	normalExe := filepath.Join(normalDir, "normal.exe")
	if err := os.MkdirAll(normalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(normalExe, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.softwareSvc.CompleteSoftwareAddition(software.PendingAddition{
		SoftwareName: "NormalApp",
		InstallPath:  normalDir,
	}, normalExe); err != nil {
		t.Fatalf("CompleteSoftwareAddition failed: %v", err)
	}

	managed, err := a.softwareSvc.LoadManagedSoftware()
	if err != nil || len(managed) != 2 {
		t.Fatalf("expected 2 managed items, got %d err=%v", len(managed), err)
	}
	a.managed = managed
	a.homeNotConfigured = false
	a.homeLoading = false

	tt := ui.NewTester(a.View, 1020, 720)
	// 1. 进入主页批量管理模式
	clickLabel(t, tt, "批量管理")
	if !a.homeBatchMode || !tt.HasText("已选 0 项") {
		t.Fatalf("expected homeBatchMode active, mode=%v texts=%q", a.homeBatchMode, tt.Texts())
	}

	// 2. 先筛选「外部快捷方式 -> ToolboxRoot (1)」再点击「全选当前」，仅勾选 CPUZ
	clickLabel(t, tt, "外部快捷方式")
	clickLabel(t, tt, "ToolboxRoot (1)")
	clickLabel(t, tt, "全选当前")
	if len(a.selectedHomeSoftware()) != 1 || a.selectedHomeSoftware()[0].Name != "CPUZ" {
		t.Fatalf("expected only CPUZ selected under external filter, got %+v", a.selectedHomeSoftware())
	}

	// 3. 切回全部，点击「反选」变为选中 NormalApp，再全选当前选中 2 项
	clickLabel(t, tt, "全部")
	clickLabel(t, tt, "反选")
	if len(a.selectedHomeSoftware()) != 1 || a.selectedHomeSoftware()[0].Name != "NormalApp" {
		t.Fatalf("expected NormalApp selected after invert, got %+v", a.selectedHomeSoftware())
	}
	clickLabel(t, tt, "全选当前")
	if !tt.HasText("已选 2 项") {
		t.Fatalf("expected '已选 2 项', texts=%q", tt.Texts())
	}

	// 4. 批量从启动器隐藏（精确点击批量操作栏的「启动器」按钮，避免匹配左侧导航栏）
	var batchLauncherBtn *ui.AccessInfo
	for _, item := range tt.AccessAll() {
		if item.Name == "启动器" && item.Bounds.X > 210 {
			cp := item
			batchLauncherBtn = &cp
		}
	}
	if batchLauncherBtn == nil {
		t.Fatalf("expected batch bar '启动器' button, texts=%q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: batchLauncherBtn.Bounds.X + batchLauncherBtn.Bounds.W/2, Y: batchLauncherBtn.Bounds.Y + batchLauncherBtn.Bounds.H/2})
	tt.Frame()
	clickLabel(t, tt, "从启动器隐藏")
	for _, sw := range a.managed {
		if !launcher.IsHidden(a.launcherLayout, sw.ID) {
			t.Fatalf("expected %s hidden in launcher", sw.ID)
		}
	}

	// 5. 打开批量删除弹窗，校验外部只读保护提示与普通软件勾选框，执行删除
	clickLabel(t, tt, "删除 / 移除")
	if !a.batchDeleteModalOpen.Peek() || !tt.HasText("批量删除 / 移除 2 个项目") ||
		!tt.HasText("其中 1 个外部快捷方式仅移除 CarryDock 记录，绝不删除磁盘原文件。") {
		t.Fatalf("expected batch delete modal with external read-only note, open=%v texts=%q",
			a.batchDeleteModalOpen.Peek(), tt.Texts())
	}
	a.batchDeleteInstallDir.Set(true) // 模拟勾选删除托管目录，验证外部文件夹绝不会被删
	tt.Frame()
	var confirmBtn *ui.AccessInfo
	for i := range tt.AccessAll() {
		item := tt.AccessAll()[i]
		if item.Role == ui.RoleButton && item.Name == "删除 / 移除" {
			cp := item
			confirmBtn = &cp
		}
	}
	if confirmBtn == nil {
		t.Fatalf("expected confirm button '删除 / 移除' in batch delete modal")
	}
	tt.ClickAt(ui.Point{X: confirmBtn.Bounds.X + confirmBtn.Bounds.W/2, Y: confirmBtn.Bounds.Y + confirmBtn.Bounds.H/2})
	tt.Frame()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !a.busyOpen.Peek() && !a.homeBatchMode && len(a.managed) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if len(a.managed) != 0 {
		t.Fatalf("expected all 2 items removed from managed list, got %+v", a.managed)
	}
	if _, err := os.Stat(normalDir); !os.IsNotExist(err) {
		t.Fatalf("expected normalDir deleted when batchDeleteInstallDir=true")
	}
	if _, err := os.Stat(extExe); err != nil {
		t.Fatalf("external executable must remain intact: %v", err)
	}
}

func TestExternalFolderModalAddAsManaged(t *testing.T) {
	a := newTestApp(t)
	tmp := t.TempDir()
	installDir := filepath.Join(tmp, "Install")
	srcDir := filepath.Join(tmp, "Downloads", "1111")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.settingsSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	srcExe := filepath.Join(srcDir, "SyMenu.exe")
	if err := os.WriteFile(srcExe, []byte("symenu"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "helper.exe"), []byte("helper"), 0o644); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(a.View, 1080, 740)

	// 1. 拖放已解压文件夹打开弹窗（默认外部快捷方式模式）
	a.handleDroppedPaths([]string{srcDir})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.extFolderModalOpen.Peek() && !a.extFolderLoading && a.extFolderResult != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText("添加外部文件夹快捷方式") || !tt.HasText("添加为托管") {
		t.Fatalf("expected external folder modal with managed toggle, texts=%q", tt.Texts())
	}

	// 2. 切换顶部「添加为托管」标签，等待目录预扫描完成
	clickLabel(t, tt, "添加为托管")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.extFolderImportMode == extFolderImportManaged && !a.extManagedLoading && a.extManagedPreview != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText("添加文件夹为托管软件") || !tt.HasText("添加到托管") || !a.extManagedCreateArchive.Peek() {
		t.Fatalf("expected managed mode UI with archive checked by default, texts=%q", tt.Texts())
	}

	// 3. 修改名称并点击「添加到托管」
	a.extManagedName.Set("SyMenuApp")
	tt.Frame()
	clickLabel(t, tt, "添加到托管")
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.busyOpen.Peek() && len(a.managed) == 1 && a.managed[0].Name == "SyMenuApp" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if len(a.managed) != 1 || a.managed[0].IsExternal || !a.managed[0].ArchiveExists || !a.managed[0].InstallExists {
		t.Fatalf("expected managed software SyMenuApp with zip archive, got %+v", a.managed)
	}
	if _, err := os.Stat(srcExe); err != nil {
		t.Fatalf("original source directory must not be deleted: %v", err)
	}

	// 4. 再次拖入同一文件夹并以相同名称托管，验证弹出重复冲突弹窗
	a.handleDroppedPaths([]string{srcDir})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.extFolderModalOpen.Peek() && !a.extFolderLoading && a.extFolderResult != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	clickLabel(t, tt, "添加为托管")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.extFolderImportMode == extFolderImportManaged && !a.extManagedLoading && a.extManagedPreview != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.extManagedName.Set("SyMenuApp")
	tt.Frame()
	clickLabel(t, tt, "添加到托管")
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.busyOpen.Peek() && a.dupModalOpen.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.dupModalOpen.Peek() || a.dupInfo == nil || a.dupInfo.SourceType != software.SourceDirectory {
		t.Fatalf("expected duplicate modal for SourceDirectory, open=%v info=%+v", a.dupModalOpen.Peek(), a.dupInfo)
	}
}

func TestSoftwareSettingsPortableDataIsolation(t *testing.T) {
	a := newTestApp(t)
	tmp := t.TempDir()
	installDir := filepath.Join(tmp, "Install")
	srcDir := filepath.Join(tmp, "SrcApp")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "DemoApp.exe"), []byte("demo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.settingsSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	if res := a.softwareSvc.AddSoftwareFromDirectory(srcDir, software.AddDirectoryOptions{CustomName: "DemoApp"}); res.Type != software.AddSuccess {
		t.Fatalf("AddSoftwareFromDirectory failed: %+v", res)
	}
	list, err := a.softwareSvc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 software, got %d err=%v", len(list), err)
	}
	a.managed = list

	tt := ui.NewTester(a.View, 1080, 740)

	// 1. 模拟该软件正在后台运行，验证独立「数据隔离」菜单展示警告条与结束后台进程功能
	bgProcs := []winutil.RunningProcess{
		{PID: 4242, Name: "DemoApp.exe", ExePath: a.managed[0].ExecutablePath, StartTime: time.Now().Add(-5 * time.Minute)},
	}
	var killedPIDs []uint32
	a.findProcsFunc = func(installDir, exePath string, matchInstallDir bool) ([]winutil.RunningProcess, error) {
		return slices.Clone(bgProcs), nil
	}
	a.killProcsFunc = func(pids []uint32, waitTimeout time.Duration) (int, []uint32, error) {
		killedPIDs = append(killedPIDs, pids...)
		bgProcs = nil
		return len(pids), nil, nil
	}

	a.openSoftwareSettingsModal(a.managed[0])
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.swSetProcsLoading && len(a.swSetRunningProcs) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()

	// 切换到独立「数据隔离」菜单
	clickLabel(t, tt, "数据隔离")
	if !tt.HasText("便携数据隔离") || !tt.HasText("检测到该软件正在后台运行（1 个进程）") || !tt.HasText("结束后台进程") || !tt.HasText("原理说明与注意事项") || !tt.HasText("非沙箱") {
		t.Fatalf("expected dedicated Data Isolation tab with background warning and not-a-sandbox notice, texts=%q", tt.Texts())
	}

	// 点击「结束后台进程」，验证清除告警并刷新为空状态
	clickLabel(t, tt, "结束后台进程")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.swSetProcsBusy && len(a.swSetRunningProcs) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if len(killedPIDs) != 1 || killedPIDs[0] != 4242 {
		t.Fatalf("expected PID 4242 terminated, got %v", killedPIDs)
	}
	if !tt.HasText("当前未检测到后台运行进程，启动时将直接应用隔离环境。") {
		t.Fatalf("expected clean no-running-process message after kill, texts=%q", tt.Texts())
	}

	// 开启便携数据隔离并保存
	a.swSetPortableData.Set(true)
	tt.Frame()
	if !tt.HasText("已开启") || !tt.HasText("启动时自动注入的环境变量") {
		t.Fatalf("expected active badge and env preview after toggling portable data, texts=%q", tt.Texts())
	}

	clickLabel(t, tt, "保存")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.swSettingsModalOpen.Peek() && len(a.managed) == 1 && a.managed[0].PortableData {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if len(a.managed) != 1 || !a.managed[0].PortableData {
		t.Fatalf("expected saved software with PortableData=true, got %+v", a.managed)
	}
	if !tt.HasText("隔离") {
		t.Fatalf("expected home list portable isolation badge '隔离', texts=%q", tt.Texts())
	}

	// 2. 启动时若检测到旧的后台进程，应弹出拦截提示并支持一键「结束后台进程并重新启动」
	bgProcs = []winutil.RunningProcess{
		{PID: 5151, Name: "DemoApp.exe", ExePath: a.managed[0].ExecutablePath, StartTime: time.Now().Add(-2 * time.Minute)},
	}
	killedPIDs = nil
	var capturedOpts winutil.LaunchOptions
	launchCalls := 0
	a.launchFunc = func(exePath, workDir string, opts winutil.LaunchOptions) error {
		launchCalls++
		capturedOpts = opts
		return nil
	}
	a.launchSoftware(a.managed[0], "")
	tt.Frame()
	if !a.portableRunningModalOpen.Peek() || !tt.HasText("检测到软件正在后台运行") || !tt.HasText("结束后台进程并重新启动") {
		t.Fatalf("expected stale background process launch warning modal, open=%v texts=%q", a.portableRunningModalOpen.Peek(), tt.Texts())
	}
	if launchCalls != 0 {
		t.Fatalf("expected launch deferred while warning modal is open, got %d", launchCalls)
	}

	clickLabel(t, tt, "结束后台进程并重新启动")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.portableRunningModalOpen.Peek() && launchCalls == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(killedPIDs) != 1 || killedPIDs[0] != 5151 {
		t.Fatalf("expected stale PID 5151 killed before relaunch, got %v", killedPIDs)
	}
	wantDir := a.softwareSvc.DefaultPortableDataDir(a.managed[0])
	if !winutil.SamePath(capturedOpts.PortableDataDir, wantDir) {
		t.Fatalf("expected launch PortableDataDir=%q, got %q", wantDir, capturedOpts.PortableDataDir)
	}

	// 3. 当新进程已由 CarryDock 隔离启动（StartTime 晚于本次启动时间）时，再次启动不应误弹窗
	bgProcs = []winutil.RunningProcess{
		{PID: 6262, Name: "DemoApp.exe", ExePath: a.managed[0].ExecutablePath, StartTime: time.Now()},
	}
	a.launchSoftware(a.managed[0], "")
	tt.Frame()
	if a.portableRunningModalOpen.Peek() || launchCalls != 2 {
		t.Fatalf("expected no false warning for already-isolated process, open=%v launchCalls=%d", a.portableRunningModalOpen.Peek(), launchCalls)
	}

	// 4. 创建数据隔离目录后再关闭数据隔离开关，打开删除确认弹窗仍应检出并默认选中（不可取消）「同时删除数据隔离文件夹」
	if _, err := winutil.EnsurePortableDataDirs(wantDir); err != nil {
		t.Fatal(err)
	}
	if err := a.softwareSvc.UpdateSoftwareLaunchSettings(a.managed[0].ID, software.LaunchConfigUpdate{
		PortableData: false,
	}); err != nil {
		t.Fatal(err)
	}
	a.managed[0].PortableData = false
	a.openBatchDeleteModal(a.managed)
	tt.Frame()
	if !a.batchDeletePortableData.Peek() || !tt.HasText("同时删除数据隔离文件夹（1 项有效）") {
		t.Fatalf("expected batch delete modal default-checking portable data folder even after disabling isolation, checked=%v texts=%q",
			a.batchDeletePortableData.Peek(), tt.Texts())
	}
	a.batchDeleteModalOpen.Set(false)
	tt.Frame()

	a.openDeleteSoftwareModal(a.managed[0])
	tt.Frame()
	if !a.deletePortableData.Peek() || !tt.HasText("同时删除数据隔离文件夹") {
		t.Fatalf("expected single delete modal default-checking portable data folder even after disabling isolation, checked=%v texts=%q",
			a.deletePortableData.Peek(), tt.Texts())
	}
	clickLabel(t, tt, "删除")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.busyOpen.Peek() && len(a.managed) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(wantDir); !os.IsNotExist(err) {
		t.Fatalf("expected isolated data dir %q deleted along with software, stat err=%v", wantDir, err)
	}
}

func TestPrereleaseUpdateSettingAndFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/releases" {
			_, _ = w.Write([]byte(`[
				{
					"tag_name": "v99.5.0-beta.1+9905",
					"body": "### 测试版亮点\n- 新增实验功能",
					"published_at": "2026-12-16T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v99.5.0-beta.1%2B9905",
					"prerelease": true,
					"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/beta9905.zip"}]
				},
				{
					"tag_name": "v0.0.1+1",
					"body": "旧正式版",
					"published_at": "2026-01-01T10:00:00Z",
					"html_url": "https://github.com/youzhiran/CarryDock/releases/tag/v0.0.1%2B1",
					"assets": [{"name": "CarryDock-windows-amd64.zip", "browser_download_url": "https://example.com/1.zip"}]
				}
			]`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	setSvc := settings.NewService(store)
	swSvc := software.NewService(setSvc)
	updSvc := updater.NewServiceWithEndpoint(srv.URL+"/releases/latest", srv.Client())
	a := New(setSvc, swSvc, updSvc, nil)
	t.Cleanup(a.WaitBackground)

	// 1. 默认关闭检测测试版更新，启动检查不应提示测试版
	if a.setCheckPrerelease.Peek() || setSvc.GetCheckPrereleaseUpdates() {
		t.Fatalf("expected prerelease update check disabled by default")
	}

	var tt *ui.Tester
	doneCh := make(chan struct{}, 4)
	a.onUpdateCheckDone = func() { doneCh <- struct{}{} }
	waitCheck := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if tt != nil {
				tt.Frame()
			}
			select {
			case <-doneCh:
				return
			default:
				time.Sleep(10 * time.Millisecond)
			}
		}
		t.Fatal("timed out waiting for update check")
	}

	a.checkUpdateOnStartupIfEnabled()
	waitCheck()
	if a.availableUpdate != nil || a.updateModalOpen.Peek() {
		t.Fatalf("expected prerelease ignored by default, avail=%+v modal=%v", a.availableUpdate, a.updateModalOpen.Peek())
	}

	// 2. 在设置页「关于与日志」中开启「检测测试版更新」开关并持久化
	a.page.Set(pageSettings)
	tt = ui.NewTester(a.View, 1020, 760)
	clickLabel(t, tt, "关于与日志")
	tt.Scroll(ui.Point{X: 640, Y: 320}, 0, 220)
	tt.Frame()

	sw, ok := tt.AccessByRole(ui.RoleSwitch, "检测测试版更新")
	if !ok {
		t.Fatalf("expected RoleSwitch '检测测试版更新' in Settings view, texts: %q", tt.Texts())
	}
	waitPersisted := func(want bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if setSvc.GetCheckPrereleaseUpdates() == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for persisted CheckPrereleaseUpdates=%v, got %v", want, setSvc.GetCheckPrereleaseUpdates())
	}

	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	if !a.setCheckPrerelease.Peek() {
		t.Fatalf("expected setCheckPrerelease toggled on")
	}
	waitPersisted(true)

	// 3. 开启后手动检查更新应检测到测试版，更新弹窗与侧边栏均显示测试版标识
	a.startCheckForUpdate(false, false)
	waitCheck()
	tt.Frame()

	if a.availableUpdate == nil || a.availableUpdate.Version != "v99.5.0-beta.1+9905" || !a.availableUpdate.Prerelease {
		t.Fatalf("expected prerelease availableUpdate detected, got %+v", a.availableUpdate)
	}
	if !a.updateModalOpen.Peek() {
		t.Fatalf("expected update modal opened for prerelease")
	}
	for _, want := range []string{"发现新测试版：v99.5.0-beta.1+9905", "测试版", "新增实验功能"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in prerelease update modal, texts: %q", want, tt.Texts())
		}
	}

	clickLabel(t, tt, "取消")
	if !tt.HasText("有测试版") {
		t.Fatalf("expected sidebar prerelease badge '有测试版', texts: %q", tt.Texts())
	}

	// 4. 在更新日志「全部版本」中也应展示测试版徽标
	a.openChangelogModal(changelogModeAll)
	tt.Frame()
	if !tt.HasText("v99.5.0-beta.1+9905") || !tt.HasText("测试版") {
		t.Fatalf("expected prerelease entry and badge in changelog modal, texts: %q", tt.Texts())
	}
	clickLabel(t, tt, "关闭")

	// 5. 关闭「检测测试版更新」后，测试版待更新缓存与侧边栏徽标应立即清除
	sw, ok = tt.AccessByRole(ui.RoleSwitch, "检测测试版更新")
	if !ok {
		t.Fatalf("expected RoleSwitch '检测测试版更新' to still exist")
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	waitPersisted(false)

	if a.availableUpdate != nil || a.latestReleaseCache != nil || len(a.remoteReleasesCache) != 0 {
		t.Fatalf("expected prerelease caches cleared after toggling off, avail=%+v latest=%+v remote=%d",
			a.availableUpdate, a.latestReleaseCache, len(a.remoteReleasesCache))
	}
	if tt.HasText("有测试版") {
		t.Fatalf("expected sidebar prerelease badge removed after toggling off, texts: %q", tt.Texts())
	}
}

func TestGlobalViewsPinyinInitialSearch(t *testing.T) {
	a := newTestApp(t)

	// 1. 主页搜索：支持软件名、路径及多音字拼音首字母
	items := []model.Software{
		{ID: "sw-1", Name: "网易云音乐", InstallPath: `C:\Apps\CloudMusic`, ExecutablePath: `C:\Apps\CloudMusic\cloudmusic.exe`},
		{ID: "sw-2", Name: "图吧工具箱", InstallPath: `C:\Apps\TB`, ExecutablePath: `C:\Apps\TB\tb.exe`},
		{ID: "sw-3", Name: "7-Zip", InstallPath: `C:\工具集\7-Zip`, ExecutablePath: `C:\工具集\7-Zip\7zFM.exe`},
	}
	a.searchQuery.Set("wyyyy")
	gotHome := a.filteredSoftware(items)
	if len(gotHome) != 1 || gotHome[0].ID != "sw-1" {
		t.Fatalf("home pinyin search 'wyyyy' expected sw-1, got %+v", gotHome)
	}
	a.searchQuery.Set("tbgjx")
	gotHome = a.filteredSoftware(items)
	if len(gotHome) != 1 || gotHome[0].ID != "sw-2" {
		t.Fatalf("home pinyin search 'tbgjx' expected sw-2, got %+v", gotHome)
	}
	a.searchQuery.Set("gjj")
	gotHome = a.filteredSoftware(items)
	if len(gotHome) != 1 || gotHome[0].ID != "sw-3" {
		t.Fatalf("home pinyin search on InstallPath 'gjj' expected sw-3, got %+v", gotHome)
	}
	a.searchQuery.Set("")

	// 2. 归档/备份搜索：支持文件名与归档路径拼音首字母
	archives := []model.Software{
		{Name: "火绒安全.zip", ArchivePath: `C:\Archives\火绒安全.zip`},
		{Name: "哔哩哔哩_备份.zip", ArchivePath: `C:\Backups\哔哩哔哩_备份.zip`},
	}
	gotArc := a.filteredArchives(archives, "hraq", archiveFilterAll)
	if len(gotArc) != 1 || gotArc[0].Name != "火绒安全.zip" {
		t.Fatalf("archive pinyin search 'hraq' expected 火绒安全.zip, got %+v", gotArc)
	}
	gotBak := a.filteredArchives(archives, "blbl", archiveFilterAll)
	if len(gotBak) != 1 || gotBak[0].Name != "哔哩哔哩_备份.zip" {
		t.Fatalf("backup pinyin search 'blbl' expected 哔哩哔哩_备份.zip, got %+v", gotBak)
	}

	// 3. 外部文件夹扫描弹窗搜索：支持候选名称与子目录拼音首字母
	a.extFolderResult = &software.ExternalScanResult{
		Candidates: []software.ExternalCandidate{
			{Key: "c1", Name: "处理器检测", RelativeDir: `硬件工具\处理器`, SelectedExe: `C:\TB\cpu.exe`},
			{Key: "c2", Name: "硬盘基准", RelativeDir: `存储工具\硬盘`, SelectedExe: `C:\TB\disk.exe`},
		},
	}
	a.extFolderSearch.Set("clqjc")
	gotExt := a.filteredExternalCandidates()
	if len(gotExt) != 1 || gotExt[0].Key != "c1" {
		t.Fatalf("external folder pinyin search 'clqjc' expected c1, got %+v", gotExt)
	}
	a.extFolderSearch.Set("ccgj")
	gotExt = a.filteredExternalCandidates()
	if len(gotExt) != 1 || gotExt[0].Key != "c2" {
		t.Fatalf("external folder pinyin search on RelativeDir 'ccgj' expected c2, got %+v", gotExt)
	}
	a.extFolderSearch.Set("")

	// 4. 软件库搜索：支持名称、标签、分类与简介拼音首字母及多词组合
	a.setCatalogItems([]catalog.CatalogListItem{
		{
			SourceID: "src-1",
			Entry: catalog.CatalogEntry{
				ID:         "cloudmusic",
				Name:       "网易云音乐",
				Summary:    "高品质在线音乐播放器",
				Tags:       []string{"听歌", "无损"},
				Categories: []string{"影音娱乐"},
			},
		},
		{
			SourceID: "src-1",
			Entry: catalog.CatalogEntry{
				ID:         "huorong",
				Name:       "火绒安全",
				Summary:    "轻量级终端安全防护软件",
				Tags:       []string{"杀毒", "防火墙"},
				Categories: []string{"系统安全"},
			},
		},
	})
	gotCat := a.filteredCatalogItems("wyyyy")
	if len(gotCat) != 1 || gotCat[0].Entry.ID != "cloudmusic" {
		t.Fatalf("catalog pinyin search 'wyyyy' expected cloudmusic, got %+v", gotCat)
	}
	gotCat = a.filteredCatalogItems("fhq")
	if len(gotCat) != 1 || gotCat[0].Entry.ID != "huorong" {
		t.Fatalf("catalog tag pinyin search 'fhq' expected huorong, got %+v", gotCat)
	}
	gotCat = a.filteredCatalogItems("yyyl ws")
	if len(gotCat) != 1 || gotCat[0].Entry.ID != "cloudmusic" {
		t.Fatalf("catalog multi-token category+tag pinyin search 'yyyl ws' expected cloudmusic, got %+v", gotCat)
	}
}

func TestSelectExecutableModalFirstOpenDisplaysAsyncIconsAndMeta(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	installDir := filepath.Join(tmp, "Portable")
	toolDir := filepath.Join(installDir, "MultiExeApp")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	mainExe := filepath.Join(toolDir, "main.exe")
	otherExe := filepath.Join(toolDir, "helper.exe")
	if err := os.WriteFile(mainExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	swSvc := software.NewService(setSvc)
	if err := swSvc.CompleteSoftwareAddition(software.PendingAddition{
		SoftwareName: "MultiExeApp",
		InstallPath:  toolDir,
	}, mainExe); err != nil {
		t.Fatal(err)
	}
	list, err := swSvc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("LoadManagedSoftware failed: %v len=%d", err, len(list))
	}

	// 构造纯红色 16x16 PNG 图标，用于验证首次打开更改主程序弹窗时异步图标能实时渲染
	makeSolidBmp := func(c color.RGBA) *ui.Bitmap {
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		bmp, err := ui.DecodeBitmap(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return bmp
	}
	otherBmp := makeSolidBmp(color.RGBA{R: 235, G: 25, B: 25, A: 255})

	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)
	a.homeNotConfigured = false
	a.homeLoading = false
	a.managed = list
	// 仅预缓存主程序，备选程序故意处于 loading 状态，模拟首次打开「更改主程序」弹窗
	a.exeCache[strings.ToLower(filepath.Clean(mainExe))] = &exeMeta{desc: "Main Program", version: "1.0.0"}
	a.exeCache[strings.ToLower(filepath.Clean(otherExe))] = &exeMeta{loading: true, rev: ui.NewSignal(uint64(0))}
	a.altCache[strings.ToLower(filepath.Clean(toolDir))] = &altExecEntry{paths: []string{mainExe, otherExe}}

	tt := ui.NewTester(a.View, 1020, 720)
	a.openChangeExecutableModal(a.managed[0])
	tt.Frame()

	if !a.selectExeOpen.Peek() {
		t.Fatalf("expected select executable modal to be open")
	}
	if tt.HasText("Helper Utility  (helper.exe)") {
		t.Fatalf("did not expect helper metadata before async flush")
	}

	// 异步元数据完成回调（仅递增单条目 entry.signal()，不触发全局 metaRev）
	a.enqueueMetaResult(exeMetaResult{
		cacheKey: strings.ToLower(filepath.Clean(otherExe)),
		desc:     "Helper Utility",
		version:  "2.4.0",
		icon:     otherBmp,
	}, nil)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("Helper Utility  (helper.exe)") && tt.HasText("v2.4.0") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !tt.HasText("Helper Utility  (helper.exe)") || !tt.HasText("v2.4.0") {
		t.Fatalf("expected helper exe desc and version to render on first open after async load, texts: %q", tt.Texts())
	}

	// 截图校验弹窗中已实际绘制备选程序的红色图标像素
	shot := tt.Image()
	b := shot.Bounds()
	foundRed := false
	for y := b.Min.Y; y < b.Max.Y && !foundRed; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			px := shot.RGBAAt(x, y)
			if px.R > 200 && px.G < 60 && px.B < 60 {
				foundRed = true
				break
			}
		}
	}
	if !foundRed {
		t.Fatalf("expected async-loaded red icon bitmap for other executable to render on first open")
	}
}

func TestSoftwareSettingsUnifiedSaveAndUnsavedPrompt(t *testing.T) {
	tmp := t.TempDir()
	store := storage.NewAtDir(filepath.Join(tmp, "data"))
	setSvc := settings.NewService(store)
	installDir := filepath.Join(tmp, "Portable")
	toolDir := filepath.Join(installDir, "DemoTool")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := setSvc.SaveInstallPath(installDir); err != nil {
		t.Fatal(err)
	}
	mainExe := filepath.Join(toolDir, "app.exe")
	altExe := filepath.Join(toolDir, "helper.exe")
	if err := os.WriteFile(mainExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(altExe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	mockPath := &mockAppUserPath{}
	swSvc := software.NewService(setSvc)
	swSvc.SetUserPathManager(mockPath)
	if err := swSvc.CompleteSoftwareAddition(software.PendingAddition{
		SoftwareName: "DemoTool",
		InstallPath:  toolDir,
	}, mainExe); err != nil {
		t.Fatal(err)
	}
	list, err := swSvc.LoadManagedSoftware()
	if err != nil || len(list) != 1 {
		t.Fatalf("LoadManagedSoftware failed: %v len=%d", err, len(list))
	}

	a := New(setSvc, swSvc, updater.NewService(), nil)
	t.Cleanup(a.WaitBackground)
	a.homeNotConfigured = false
	a.homeLoading = false
	a.managed = list
	a.exeCache[strings.ToLower(mainExe)] = &exeMeta{desc: "DemoTool"}
	a.exeCache[strings.ToLower(altExe)] = &exeMeta{desc: "DemoHelper"}
	a.altCache[strings.ToLower(toolDir)] = &altExecEntry{paths: []string{mainExe, altExe}}

	tt := ui.NewTester(a.View, 1080, 760)

	// 1. 打开软件设置：不应再存在独立的二次保存按钮；未修改时点击取消应直接关闭，不弹未保存提示
	a.openSoftwareSettingsModal(a.managed[0])
	tt.Frame()
	for _, removedBtn := range []string{"设为默认主程序", "重命名并迁移"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, removedBtn); ok {
			t.Fatalf("did not expect secondary save button %q in General tab", removedBtn)
		}
	}
	if a.hasUnsavedSoftwareSettings() {
		t.Fatalf("expected clean state right after opening software settings")
	}
	clickLabel(t, tt, "取消")
	if a.swSettingsModalOpen.Peek() || a.swSetUnsavedOpen.Peek() {
		t.Fatalf("expected clean modal to close directly on Cancel, sw=%v unsaved=%v", a.swSettingsModalOpen.Peek(), a.swSetUnsavedOpen.Peek())
	}

	// 2. 更改主程序后按 Escape / 点取消：应拦截关闭并弹出未保存确认弹窗
	a.openSoftwareSettingsModal(a.managed[0])
	tt.Frame()
	exeSel, ok := tt.AccessByRole(ui.RolePopUpButton, "app.exe")
	if !ok {
		t.Fatalf("expected main executable select in General tab, access=%+v", tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: exeSel.Bounds.X + exeSel.Bounds.W/2, Y: exeSel.Bounds.Y + exeSel.Bounds.H/2})
	tt.Frame()
	altOpt, ok := tt.AccessByRole(ui.RoleListItem, "helper.exe")
	if !ok {
		t.Fatalf("expected helper.exe option in main executable select")
	}
	tt.ClickAt(ui.Point{X: altOpt.Bounds.X + altOpt.Bounds.W/2, Y: altOpt.Bounds.Y + altOpt.Bounds.H/2})
	tt.Frame()
	if !a.hasUnsavedSoftwareSettings() || !tt.HasText("未保存") {
		t.Fatalf("expected dirty state and unsaved badge after changing main executable, dirty=%v texts=%q", a.hasUnsavedSoftwareSettings(), tt.Texts())
	}

	// 按 Escape 应弹出「存在未保存的更改」确认框且保留软件设置弹窗
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.swSettingsModalOpen.Peek() || !a.swSetUnsavedOpen.Peek() || !tt.HasText("存在未保存的更改") {
		t.Fatalf("expected unsaved prompt on Escape, sw=%v unsaved=%v texts=%q", a.swSettingsModalOpen.Peek(), a.swSetUnsavedOpen.Peek(), tt.Texts())
	}

	// 在确认框点击「取消」：仅关闭确认框，继续停留在软件设置中
	clickLabel(t, tt, "取消")
	if a.swSetUnsavedOpen.Peek() || !a.swSettingsModalOpen.Peek() || !winutil.SamePath(a.swSetMainExeChoice, altExe) {
		t.Fatalf("expected Cancel in unsaved prompt to return to software settings with draft intact")
	}

	// 点击软件设置底部「取消」-> 在确认框点击「放弃更改」：放弃更改并关闭弹窗
	clickLabel(t, tt, "取消")
	if !a.swSetUnsavedOpen.Peek() {
		t.Fatalf("expected unsaved prompt on Cancel button when dirty")
	}
	clickLabel(t, tt, "放弃更改")
	if a.swSettingsModalOpen.Peek() || a.swSetUnsavedOpen.Peek() {
		t.Fatalf("expected Discard to close both dialogs, sw=%v unsaved=%v", a.swSettingsModalOpen.Peek(), a.swSetUnsavedOpen.Peek())
	}
	reloaded, _ := swSvc.LoadManagedSoftware()
	if len(reloaded) != 1 || !winutil.SamePath(reloaded[0].ExecutablePath, mainExe) {
		t.Fatalf("expected main executable unchanged after Discard, got %+v", reloaded)
	}

	// 3. 同时修改主程序、文件夹名称、系统用户 Path 与启动参数，点右上角关闭 -> 在确认框点击「保存并关闭」统一生效
	a.openSoftwareSettingsModal(a.managed[0])
	tt.Frame()
	a.swSetMainExeChoice = altExe
	a.swSetRenameInput.Set("DemoToolRenamed")
	a.swSetArgs.Set("--unified")
	a.bumpModal()
	tt.Frame()

	clickLabel(t, tt, "系统用户 Path")
	for _, removedBtn := range []string{"一键注册到用户 Path", "更新用户 Path", "从用户 Path 移除"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, removedBtn); ok {
			t.Fatalf("did not expect secondary Path button %q", removedBtn)
		}
	}
	cbInfo, ok := tt.AccessByRole(ui.RoleCheckBox, ". (根目录)")
	if !ok {
		t.Fatalf("expected root Path checkbox, access=%+v", tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: cbInfo.Bounds.X + cbInfo.Bounds.W/2, Y: cbInfo.Bounds.Y + cbInfo.Bounds.H/2})
	tt.Frame()

	clickLabel(t, tt, "关闭")
	if !a.swSetUnsavedOpen.Peek() {
		t.Fatalf("expected unsaved prompt on header Close button when dirty")
	}
	clickLabel(t, tt, "保存并关闭")

	expectedNewDir := filepath.Join(installDir, "DemoToolRenamed")
	expectedNewExe := filepath.Join(expectedNewDir, "helper.exe")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.swSettingsModalOpen.Peek() && !a.swSetSaving && !a.homeLoading && len(a.managed) == 1 && winutil.SamePath(a.managed[0].InstallPath, expectedNewDir) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if a.swSettingsModalOpen.Peek() || a.swSetUnsavedOpen.Peek() {
		t.Fatalf("expected modals closed after Save & Close, sw=%v unsaved=%v", a.swSettingsModalOpen.Peek(), a.swSetUnsavedOpen.Peek())
	}
	persisted, err := swSvc.LoadManagedSoftware()
	if err != nil || len(persisted) != 1 {
		t.Fatalf("LoadManagedSoftware after unified save failed: %v len=%d", err, len(persisted))
	}
	got := persisted[0]
	if !winutil.SamePath(got.InstallPath, expectedNewDir) {
		t.Fatalf("expected renamed InstallPath %q, got %q", expectedNewDir, got.InstallPath)
	}
	if !winutil.SamePath(got.ExecutablePath, expectedNewExe) {
		t.Fatalf("expected updated & remapped ExecutablePath %q, got %q", expectedNewExe, got.ExecutablePath)
	}
	if got.LaunchArgs != "--unified" {
		t.Fatalf("expected LaunchArgs '--unified', got %q", got.LaunchArgs)
	}
	pathEntries, _ := mockPath.ListUserPath()
	if !winutil.PathListContains(pathEntries, expectedNewDir) {
		t.Fatalf("expected remapped dir %q registered in mock user path, got %v", expectedNewDir, pathEntries)
	}
}
