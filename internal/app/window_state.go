package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"carrydock/internal/logger"
	"github.com/egoist/mygo"
)

const (
	windowStateFileName = "window_state.json"
	windowSaveDebounce  = 500 * time.Millisecond
)

// PortableWindowStateStore 将 MyGo 窗口位置状态持久化到 CarryDock 便携数据目录（data/window_state.json），
// 并在读取与保存时校验显示器工作区边界，避免因旧坐标、分辨率/DPI 变化或任务栏高度导致窗口出现在屏幕最底部或屏外。
type PortableWindowStateStore struct {
	mu         sync.Mutex
	filePath   string
	displaysFn func() []mygo.Display
	lastSaved  map[string]mygo.WindowState
}

// NewWindowStateStore 在指定数据目录（与 app_data.json 同级）创建便携窗口状态存储。
func NewWindowStateStore(dataDir string) *PortableWindowStateStore {
	return &PortableWindowStateStore{
		filePath:   filepath.Join(filepath.Clean(dataDir), windowStateFileName),
		displaysFn: safeScreenDisplays,
	}
}

func safeScreenDisplays() []mygo.Display {
	if !mygo.App.IsReady() {
		return nil
	}
	return mygo.Screen.Displays()
}

// LoadWindowStates 读取已保存的窗口状态并自动修正越界或贴底坐标。
func (s *PortableWindowStateStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if errors.Is(err, fs.ErrNotExist) {
		s.lastSaved = map[string]mygo.WindowState{}
		return map[string]mygo.WindowState{}, nil
	}
	if err != nil {
		return nil, err
	}

	var loaded map[string]mygo.WindowState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		logger.Warn("解析窗口状态文件失败，将使用默认居中位置: %v", err)
		s.lastSaved = map[string]mygo.WindowState{}
		return map[string]mygo.WindowState{}, nil
	}
	if loaded == nil {
		loaded = map[string]mygo.WindowState{}
	}

	var displays []mygo.Display
	if s.displaysFn != nil {
		displays = s.displaysFn()
	}
	sanitizedAny := false
	for key, st := range loaded {
		fixed, changed := sanitizeWindowState(st, displays)
		if changed {
			logger.Info(
				"检测到窗口 %q 历史坐标越出工作区，已自动修正: (%d,%d %dx%d) -> (%d,%d %dx%d)",
				key, st.X, st.Y, st.Width, st.Height, fixed.X, fixed.Y, fixed.Width, fixed.Height,
			)
			loaded[key] = fixed
			sanitizedAny = true
		}
	}
	s.lastSaved = maps.Clone(loaded)
	if sanitizedAny {
		_ = writeWindowStateFileAtomic(s.filePath, loaded)
	}
	return maps.Clone(loaded), nil
}

// SaveWindowStates 将窗口状态原子写入便携数据目录；保存前同步修正异常越界坐标。
func (s *PortableWindowStateStore) SaveWindowStates(states map[string]mygo.WindowState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if states == nil {
		states = map[string]mygo.WindowState{}
	}
	var displays []mygo.Display
	if s.displaysFn != nil {
		displays = s.displaysFn()
	}
	out := make(map[string]mygo.WindowState, len(states))
	for key, st := range states {
		if fixed, changed := sanitizeWindowState(st, displays); changed {
			out[key] = fixed
		} else {
			out[key] = st
		}
	}
	s.lastSaved = maps.Clone(out)
	return writeWindowStateFileAtomic(s.filePath, out)
}

// UpsertNormalBounds 在窗口移动/缩放稳定后增量更新单个窗口的正常态坐标并落盘，
// 避免异常结束进程或开发态重启时丢失最新拖拽位置。
func (s *PortableWindowStateStore) UpsertNormalBounds(key string, bounds mygo.Rectangle, displays []mygo.Display) {
	if s == nil || key == "" || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	// 多屏混 DPI 下 DIP 坐标不足以区分副屏物理像素，交给 MyGo 原生退出流程保存精确像素坐标
	if len(displays) > 1 && !displaysSameScale(displays) {
		return
	}
	clamped, _ := clampRectToDisplays(bounds, displays)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastSaved == nil {
		s.lastSaved = map[string]mygo.WindowState{}
		if raw, err := os.ReadFile(s.filePath); err == nil {
			var loaded map[string]mygo.WindowState
			if json.Unmarshal(raw, &loaded) == nil && loaded != nil {
				s.lastSaved = loaded
			}
		}
	}
	st := s.lastSaved[key]
	st.X = clamped.X
	st.Y = clamped.Y
	st.Width = clamped.Width
	st.Height = clamped.Height
	st.Maximized = false
	st.FullScreen = false
	// 清空旧像素坐标，避免同缩放下残留旧 PixelY 覆盖最新 DIP 坐标
	st.PixelX, st.PixelY, st.PixelWidth, st.PixelHeight = 0, 0, 0, 0
	if prev, ok := s.lastSaved[key]; ok && prev == st {
		return
	}
	s.lastSaved[key] = st
	_ = writeWindowStateFileAtomic(s.filePath, s.lastSaved)
}

func writeWindowStateFileAtomic(dstPath string, states map[string]mygo.WindowState) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s.tmp.%d", dstPath, os.Getpid())
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return os.WriteFile(dstPath, data, 0o644)
	}
	return nil
}

func displaysSameScale(displays []mygo.Display) bool {
	if len(displays) <= 1 {
		return true
	}
	base := displays[0].ScaleFactor
	for _, d := range displays[1:] {
		if d.ScaleFactor != base {
			return false
		}
	}
	return true
}

// sanitizeWindowState 校验单个窗口状态是否位于有效显示器工作区内。
// 若原状态已完整位于工作区内则原样保留（含多屏混 DPI 的精确像素坐标）；
// 若超出底边/顶边/左右边界，则修正为安全可见坐标并清除过期的像素坐标。
func sanitizeWindowState(st mygo.WindowState, displays []mygo.Display) (mygo.WindowState, bool) {
	if st.Width <= 0 || st.Height <= 0 || len(displays) == 0 {
		return st, false
	}
	rect := mygo.Rectangle{X: st.X, Y: st.Y, Width: st.Width, Height: st.Height}
	clamped, changed := clampRectToDisplays(rect, displays)
	if !changed {
		return st, false
	}
	st.X = clamped.X
	st.Y = clamped.Y
	st.Width = clamped.Width
	st.Height = clamped.Height
	st.PixelX = 0
	st.PixelY = 0
	st.PixelWidth = 0
	st.PixelHeight = 0
	return st, true
}

// clampRectToDisplays 确保窗口矩形完整落在所属显示器（或主显示器）的可见工作区内。
// 当窗口超过一半面积在工作区外（如掉在屏幕最底部或旧副屏已断开）时，直接居中到目标工作区。
func clampRectToDisplays(r mygo.Rectangle, displays []mygo.Display) (mygo.Rectangle, bool) {
	if r.Width <= 0 || r.Height <= 0 || len(displays) == 0 {
		return r, false
	}

	targetIdx := -1
	bestOverlap := int64(0)
	primaryIdx := 0
	for i, d := range displays {
		if d.Primary {
			primaryIdx = i
		}
		work := effectiveDisplayWorkArea(d)
		ow, oh := rectOverlap(r, work)
		if area := int64(ow) * int64(oh); area > bestOverlap {
			bestOverlap = area
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		targetIdx = primaryIdx
	}

	work := effectiveDisplayWorkArea(displays[targetIdx])
	if work.Width <= 0 || work.Height <= 0 {
		return r, false
	}

	// 允许 2 DIP 边框/舍入容差，完全位于工作区内时不改动位置
	const tol = 2
	if r.Width <= work.Width+tol &&
		r.Height <= work.Height+tol &&
		r.X >= work.X-tol &&
		r.Y >= work.Y-tol &&
		r.X+r.Width <= work.X+work.Width+tol &&
		r.Y+r.Height <= work.Y+work.Height+tol {
		return r, false
	}

	w := min(r.Width, work.Width)
	h := min(r.Height, work.Height)
	totalArea := int64(r.Width) * int64(r.Height)

	// 若超过一半面积落在可见工作区之外（例如严重贴底掉出屏幕或原显示器已断开），直接居中显示
	if bestOverlap*2 < totalArea {
		return mygo.Rectangle{
			X:      work.X + (work.Width-w)/2,
			Y:      work.Y + (work.Height-h)/2,
			Width:  w,
			Height: h,
		}, true
	}

	x := min(max(r.X, work.X), work.X+work.Width-w)
	y := min(max(r.Y, work.Y), work.Y+work.Height-h)
	out := mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
	return out, out != r
}

func effectiveDisplayWorkArea(d mygo.Display) mygo.Rectangle {
	if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
		return d.WorkArea
	}
	return d.Bounds
}

func rectOverlap(a, b mygo.Rectangle) (int, int) {
	w := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
	h := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
	return max(0, w), max(0, h)
}

// ensureWindowInWorkArea 对已创建的原生窗口做兜底边界修正，确保不会出现在屏幕最底部或屏外。
func ensureWindowInWorkArea(win *mygo.Window) {
	if win == nil || win.IsDestroyed() || win.IsMaximized() || win.IsFullScreen() || win.IsMinimized() {
		return
	}
	displays := safeScreenDisplays()
	if len(displays) == 0 {
		return
	}
	bounds := win.Bounds()
	if clamped, changed := clampRectToDisplays(bounds, displays); changed {
		logger.Info(
			"主/悬浮窗口当前坐标越出工作区，已自动拉回可见区域: (%d,%d %dx%d) -> (%d,%d %dx%d)",
			bounds.X, bounds.Y, bounds.Width, bounds.Height, clamped.X, clamped.Y, clamped.Width, clamped.Height,
		)
		win.SetBounds(clamped)
	}
}
