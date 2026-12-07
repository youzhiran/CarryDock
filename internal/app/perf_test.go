package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"carrydock/internal/model"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo/ui"
)

func setupPerfApp(t *testing.T, count int) *App {
	t.Helper()
	a := newTestApp(t)
	installDir := filepath.Join(t.TempDir(), "Portable")
	archDir := filepath.Join(installDir, "~archives")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = a.settingsSvc.SaveInstallPath(installDir)

	managed := make([]model.Software, 0, count)
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("sw-%04d", i)
		name := fmt.Sprintf("PortableApp %03d", i)
		dir := filepath.Join(installDir, name)
		exe := filepath.Join(dir, fmt.Sprintf("app%03d.exe", i))
		a.exeCache[normalizePathKey(exe)] = &exeMeta{
			desc:    name,
			version: fmt.Sprintf("1.%d.0", i%20),
		}
		a.altCache[normalizePathKey(dir)] = &altExecEntry{
			paths: []string{exe},
		}
		managed = append(managed, model.Software{
			ID:             id,
			Name:           name,
			InstallPath:    dir,
			ExecutablePath: exe,
			ArchivePath:    filepath.Join(archDir, name+".zip"),
			InstallExists:  true,
			ArchiveExists:  i%2 == 0,
			IsExternal:     i%5 == 0,
			Status:         model.StatusManaged,
			SortOrder:      i,
		})
	}
	// 持久化到 software_list.json，确保 reloadHome 行为与真实应用一致
	raw, err := json.Marshal(managed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archDir, "software_list.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	a.managed = managed
	a.homeLoaded = true
	a.homeNotConfigured = false
	a.homeLoading = false
	return a
}

func statsDelta(after, before ui.Stats) ui.Stats {
	return ui.Stats{
		Frames:   after.Frames - before.Frames,
		Made:     after.Made - before.Made,
		Measured: after.Measured - before.Measured,
		Arranged: after.Arranged - before.Arranged,
		Shaped:   after.Shaped - before.Shaped,
		Painted:  after.Painted - before.Painted,
		Reused:   after.Reused - before.Reused,
		Moved:    after.Moved - before.Moved,
		Bindings: after.Bindings - before.Bindings,
		Restyled: after.Restyled - before.Restyled,
		Layers:   after.Layers - before.Layers,
	}
}

func TestPerfHomeAndLauncher200Items(t *testing.T) {
	const itemCount = 200
	a := setupPerfApp(t, itemCount)

	var launched []string
	a.launchFunc = func(exePath, _ string, _ winutil.LaunchOptions) error {
		launched = append(launched, filepath.Base(exePath))
		return nil
	}

	t0 := time.Now()
	tt := ui.NewTester(a.View, 1180, 760)
	initHomeDur := time.Since(t0)
	initStats := tt.Stats()
	t.Logf("[Initial Home List (%d items)] dur=%v stats=%+v", itemCount, initHomeDur, initStats)

	// 虚拟化列表首次挂载不应构建全量 200 行（原实现约 5665 节点）
	if initStats.Made > 700 {
		t.Fatalf("expected virtualized Home List initial Made <= 700, got %d", initStats.Made)
	}
	if !tt.HasText("PortableApp 000") {
		t.Fatalf("expected first app visible on Home List")
	}

	// Home -> Launcher (首次访问挂载视口内磁贴)
	sBefore := tt.Stats()
	t0 = time.Now()
	a.requestNavigate(pageLauncher)
	tt.Frame()
	firstToLauncherDur := time.Since(t0)
	firstToLauncherStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[Home -> Launcher (first)] dur=%v stats=%+v", firstToLauncherDur, firstToLauncherStats)
	if firstToLauncherStats.Made > 700 {
		t.Fatalf("expected virtualized Launcher first mount Made <= 700, got %d", firstToLauncherStats.Made)
	}
	if !tt.HasText("PortableApp 000") {
		t.Fatalf("expected first tile visible on Launcher")
	}

	// Launcher -> Home (保活零重建)
	sBefore = tt.Stats()
	t0 = time.Now()
	a.requestNavigate(pageHome)
	tt.Frame()
	backToHomeDur := time.Since(t0)
	backToHomeStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[Launcher -> Home] dur=%v stats=%+v", backToHomeDur, backToHomeStats)
	if backToHomeStats.Made != 0 {
		t.Fatalf("expected keep-alive switch Launcher -> Home to make 0 nodes, got %d", backToHomeStats.Made)
	}

	// 验证启动器保活隐藏时不会误触发启动器快捷键
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(launched) != 0 {
		t.Fatalf("expected hidden kept-alive launcher not to handle Enter on Home page, launched=%v", launched)
	}

	// 10x 往返切换 Home <-> Launcher（20 次切换必须零节点重建）
	sBefore = tt.Stats()
	t0 = time.Now()
	for i := 0; i < 10; i++ {
		a.requestNavigate(pageLauncher)
		tt.Frame()
		a.requestNavigate(pageHome)
		tt.Frame()
	}
	roundTripDur := time.Since(t0)
	roundTripStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[10x Home <-> Launcher round-trip (20 switches)] total=%v avg/switch=%v stats=%+v",
		roundTripDur, roundTripDur/20, roundTripStats)
	if roundTripStats.Made != 0 {
		t.Fatalf("expected 20 keep-alive Home<->Launcher switches to make 0 nodes, got %d", roundTripStats.Made)
	}

	// 切换至主页网格模式并验证虚拟化节点预算
	sBefore = tt.Stats()
	t0 = time.Now()
	a.useGrid = true
	a.bumpHome()
	tt.Frame()
	gridDur := time.Since(t0)
	gridStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[Home Grid (%d items)] dur=%v stats=%+v", itemCount, gridDur, gridStats)
	if gridStats.Made > 900 {
		t.Fatalf("expected virtualized Home Grid Made <= 900, got %d", gridStats.Made)
	}

	// 滚动主页到底部，验证虚拟化列表能正常加载尾部软件
	a.useGrid = false
	a.bumpHome()
	tt.Frame()
	if a.homeScrollState.MaxY() > 0 {
		a.homeScrollState.ScrollTo(0, a.homeScrollState.MaxY())
		tt.Frame()
		if !tt.HasText("PortableApp 199") {
			t.Fatalf("expected bottom item PortableApp 199 rendered after scrolling Home List to end")
		}
	}

	// 切到启动器测试指针移动、方向键导航与滚动虚拟化
	a.requestNavigate(pageLauncher)
	tt.Frame()

	sBefore = tt.Stats()
	t0 = time.Now()
	for i := 0; i < 20; i++ {
		tt.MoveTo(ui.Point{X: 300 + float32(i*15), Y: 220 + float32(i*8)})
		tt.Frame()
	}
	pointerDur := time.Since(t0)
	pointerStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[Launcher 20x pointer move] total=%v avg=%v stats=%+v", pointerDur, pointerDur/20, pointerStats)
	if pointerStats.Bindings != 0 {
		t.Fatalf("expected spatial reveal highlight to trigger 0 reactive bindings on pointer move, got %d", pointerStats.Bindings)
	}

	sBefore = tt.Stats()
	t0 = time.Now()
	for i := 0; i < 10; i++ {
		tt.Key(0, ui.KeyRight)
		tt.Frame()
	}
	keyNavDur := time.Since(t0)
	keyNavStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[Launcher 10x arrow nav] total=%v avg=%v stats=%+v", keyNavDur, keyNavDur/10, keyNavStats)
	if keyNavStats.Made != 0 {
		t.Fatalf("expected Launcher arrow nav to make 0 nodes, got %d", keyNavStats.Made)
	}

	// 滚动启动器到底部，验证视口虚拟化加载末尾磁贴
	if a.launcherPage.scrollState.MaxY() > 0 {
		a.launcherPage.scrollState.ScrollTo(0, a.launcherPage.scrollState.MaxY())
		tt.Frame()
		if !tt.HasText("PortableApp 199") {
			t.Fatalf("expected bottom tile PortableApp 199 rendered after scrolling Launcher to end")
		}
	}

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", untracked)
	}
}

func TestPerfScale1000Items(t *testing.T) {
	const itemCount = 1000
	a := setupPerfApp(t, itemCount)

	t0 := time.Now()
	tt := ui.NewTester(a.View, 1180, 760)
	initHomeDur := time.Since(t0)
	initStats := tt.Stats()
	t.Logf("[1000 items Initial Home List] dur=%v stats=%+v", initHomeDur, initStats)
	if initStats.Made > 700 {
		t.Fatalf("expected O(1) virtualized Home List at 1000 items (Made <= 700), got %d", initStats.Made)
	}

	sBefore := tt.Stats()
	t0 = time.Now()
	a.requestNavigate(pageLauncher)
	tt.Frame()
	firstLauncherDur := time.Since(t0)
	firstLauncherStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[1000 items Home -> Launcher (first)] dur=%v stats=%+v", firstLauncherDur, firstLauncherStats)
	if firstLauncherStats.Made > 700 {
		t.Fatalf("expected O(1) virtualized Launcher at 1000 items (Made <= 700), got %d", firstLauncherStats.Made)
	}

	sBefore = tt.Stats()
	t0 = time.Now()
	for i := 0; i < 10; i++ {
		a.requestNavigate(pageHome)
		tt.Frame()
		a.requestNavigate(pageLauncher)
		tt.Frame()
	}
	rtDur := time.Since(t0)
	rtStats := statsDelta(tt.Stats(), sBefore)
	t.Logf("[1000 items 10x round-trip (20 switches)] total=%v avg/switch=%v stats=%+v", rtDur, rtDur/20, rtStats)
	if rtStats.Made != 0 {
		t.Fatalf("expected 0 nodes made across 20 switches at 1000 items, got %d", rtStats.Made)
	}
}
