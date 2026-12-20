package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestClampRectToDisplaysAndSanitizeWindowState(t *testing.T) {
	primary := mygo.Display{
		ID:          1,
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
		ScaleFactor: 1.0,
		Primary:     true,
	}
	displays := []mygo.Display{primary}

	// 1. 正常处于工作区内的窗口：原样保留（含 Pixel* 像素坐标）
	okState := mygo.WindowState{
		X: 200, Y: 120, Width: 1020, Height: 680,
		PixelX: 200, PixelY: 120, PixelWidth: 1020, PixelHeight: 680,
	}
	if got, changed := sanitizeWindowState(okState, displays); changed || got != okState {
		t.Fatalf("expected valid state untouched, got=%+v changed=%v", got, changed)
	}

	// 2. 严重贴底（大半个窗口掉在屏幕底部外，模拟 Windows restoreStateBounds 未钳制场景）：自动居中并清空旧像素坐标
	bottomStuck := mygo.WindowState{
		X: 450, Y: 960, Width: 1020, Height: 680,
		PixelX: 450, PixelY: 960, PixelWidth: 1020, PixelHeight: 680,
	}
	gotBottom, changed := sanitizeWindowState(bottomStuck, displays)
	if !changed {
		t.Fatalf("expected bottom-stuck window state to be sanitized")
	}
	wantCenterY := (1040 - 680) / 2
	if gotBottom.Y != wantCenterY || gotBottom.PixelY != 0 || gotBottom.PixelWidth != 0 {
		t.Fatalf("expected bottom-stuck window centered (Y=%d) with cleared pixel coords, got %+v", wantCenterY, gotBottom)
	}

	// 3. 底边轻微被任务栏遮挡（大部分仍在屏内）：平滑向上拉回工作区底边以内
	slightlyLow := mygo.WindowState{X: 300, Y: 450, Width: 1020, Height: 680}
	gotLow, changed := sanitizeWindowState(slightlyLow, displays)
	if !changed || gotLow.Y != 1040-680 || gotLow.X != 300 {
		t.Fatalf("expected slightly low window clamped to Y=%d, got %+v (changed=%v)", 1040-680, gotLow, changed)
	}

	// 4. 断开副屏导致完全离屏：回到主屏居中
	offscreen := mygo.WindowState{X: 2400, Y: 200, Width: 1020, Height: 680, PixelX: 2400, PixelY: 200, PixelWidth: 1020, PixelHeight: 680}
	gotOff, changed := sanitizeWindowState(offscreen, displays)
	if !changed || gotOff.X != (1920-1020)/2 || gotOff.Y != (1040-680)/2 {
		t.Fatalf("expected offscreen window centered on primary display, got %+v", gotOff)
	}

	// 5. 窗口尺寸超过较小屏幕工作区：同步缩放尺寸并贴合工作区
	smallScreen := []mygo.Display{{
		ID:          2,
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 720},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 680},
		ScaleFactor: 1.5,
		Primary:     true,
	}}
	oversized := mygo.WindowState{X: 100, Y: 100, Width: 1400, Height: 900}
	gotOver, changed := sanitizeWindowState(oversized, smallScreen)
	if !changed || gotOver.Width != 1280 || gotOver.Height != 680 || gotOver.X != 0 || gotOver.Y != 0 {
		t.Fatalf("expected oversized window fitted to small work area, got %+v", gotOver)
	}
}

func TestPortableWindowStateStoreLoadSanitizeAndUpsert(t *testing.T) {
	dir := t.TempDir()
	displays := []mygo.Display{{
		ID:          1,
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
		ScaleFactor: 1.0,
		Primary:     true,
	}}
	store := NewWindowStateStore(dir)
	store.displaysFn = func() []mygo.Display { return displays }

	// 写入一个贴底的坏状态文件，确认 LoadWindowStates 自动修正并写回磁盘
	badJSON := `{"main":{"x":400,"y":980,"width":1020,"height":680,"pixelX":400,"pixelY":980,"pixelWidth":1020,"pixelHeight":680}}`
	if err := os.WriteFile(filepath.Join(dir, windowStateFileName), []byte(badJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadWindowStates()
	if err != nil {
		t.Fatalf("LoadWindowStates failed: %v", err)
	}
	st := loaded["main"]
	if st.Y != (1040-680)/2 || st.PixelY != 0 {
		t.Fatalf("expected LoadWindowStates to sanitize bottom-stuck state, got %+v", st)
	}

	// UpsertNormalBounds 持久化正常拖动后的新坐标
	store.UpsertNormalBounds("main", mygo.Rectangle{X: 150, Y: 90, Width: 1020, Height: 680}, displays)
	store2 := NewWindowStateStore(dir)
	store2.displaysFn = func() []mygo.Display { return displays }
	reloaded, err := store2.LoadWindowStates()
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if got := reloaded["main"]; got.X != 150 || got.Y != 90 || got.Width != 1020 || got.Height != 680 {
		t.Fatalf("expected persisted normal bounds (150,90 1020x680), got %+v", got)
	}
}
