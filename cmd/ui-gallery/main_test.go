package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

func TestRenderAllCategories(t *testing.T) {
	g := newGalleryApp()
	g.copyFn = func(string) {}
	tt := ui.NewTester(g.View, 1240, 820)

	expectedByCat := map[string]string{
		"overview":   "MyGo 原生 UI 组件总览索引",
		"layout":     "ui.Box",
		"display":    "ui.RichText",
		"buttons":    "ui.SplitButton / ui.PrimarySplitButton",
		"inputs":     "ui.DecimalInput",
		"selection":  "ui.RangeSlider",
		"navigation": "ui.Breadcrumbs",
		"data":       "ui.Tree / ui.OutlineTable",
		"overlays":   "ui.Meter",
		"rich":       "editor.DiffView",
		"mobile":     "mobile.Wheel",
		"primitives": "ui.SliderBase",
	}

	for _, cat := range g.categories {
		g.selectedCat.Set(cat.ID)
		g.searchQuery.Set("")
		tt.Frame()

		want := expectedByCat[cat.ID]
		if want == "" {
			t.Fatalf("missing expected sample for category %q", cat.ID)
		}
		if !tt.HasText(want) {
			t.Fatalf("category %q did not render expected text %q; texts=%v", cat.ID, want, tt.Texts())
		}
	}
}

func TestSearchFilter(t *testing.T) {
	g := newGalleryApp()
	g.copyFn = func(string) {}
	tt := ui.NewTester(g.View, 1240, 820)

	cases := []struct {
		query   string
		want    string
		notWant string
	}{
		{query: "SplitButton", want: "ui.SplitButton / ui.PrimarySplitButton", notWant: "ui.Calendar"},
		{query: "chart", want: "chart.Plot / chart.Rect / chart.Sector", notWant: "ui.Checkbox"},
		{query: "日期", want: "ui.DateInput / ui.TimeInput / ui.Calendar", notWant: "ui.List"},
		{query: "Base", want: "ui.SliderBase", notWant: "ui.Video"},
		{query: "mobile.Wheel", want: "mobile.Wheel / mobile.DatePicker / mobile.TimePicker", notWant: "ui.Table"},
	}

	for _, tc := range cases {
		g.searchQuery.Set(tc.query)
		tt.Frame()
		if !tt.HasText(tc.want) {
			t.Fatalf("search %q: expected %q to appear", tc.query, tc.want)
		}
		if tt.HasText(tc.notWant) {
			t.Fatalf("search %q: did not expect %q to appear", tc.query, tc.notWant)
		}
	}

	// 空结果提示分支
	g.searchQuery.Set("__nonexistent_component_xyz__")
	tt.Frame()
	if !tt.HasText("没有找到匹配的 MyGo UI 组件") {
		t.Fatalf("expected empty search state message")
	}
}

func TestThemeAndOverlays(t *testing.T) {
	g := newGalleryApp()
	g.copyFn = func(string) {}
	tt := ui.NewTester(g.View, 1240, 820)

	// 切换深浅色与菜单模式
	for _, mode := range []int{0, 1, 2} {
		g.themeMode.Set(mode)
		g.drawnMenus.Set(mode%2 == 0)
		g.useCustomAccent.Set(mode == 2)
		tt.Frame()
	}

	// 切换移动端外观
	g.selectedCat.Set("mobile")
	for _, look := range []int{0, 1} {
		g.mobileLook.Set(look)
		tt.Frame()
	}
	mobile.SetLook(mobile.Cupertino)

	// 依次打开各窗口级浮层并验证可渲染无 panic
	g.selectedCat.Set("overlays")
	g.modalOpen.Set(true)
	tt.Frame()
	if !tt.HasText("ui.Dialog 模态对话框") {
		t.Fatalf("expected dialog text")
	}
	g.modalOpen.Set(false)

	g.alertOpen.Set(true)
	tt.Frame()
	if !tt.HasText("确认执行此操作？") {
		t.Fatalf("expected alert dialog text")
	}
	g.alertOpen.Set(false)

	g.overlayOpen.Set(true)
	tt.Frame()
	if !tt.HasText("ui.Overlay 自定义顶层浮层") {
		t.Fatalf("expected overlay panel text")
	}
	g.overlayOpen.Set(false)

	g.mobileSheetOpen.Set(true)
	tt.Frame()
	if !tt.HasText("mobile.Sheet 底部抽屉") {
		t.Fatalf("expected mobile sheet text")
	}
	g.mobileSheetOpen.Set(false)

	g.mobileActionSheetOpen.Set(true)
	tt.Frame()
	if !tt.HasText("mobile.ActionSheet 操作单") {
		t.Fatalf("expected mobile action sheet text")
	}
	g.mobileActionSheetOpen.Set(false)

	g.mobileDrawerOpen.Set(true)
	tt.Frame()
	if !tt.HasText("mobile.Drawer 侧滑抽屉") {
		t.Fatalf("expected mobile drawer text")
	}
	g.mobileDrawerOpen.Set(false)
}

func TestCopyAction(t *testing.T) {
	g := newGalleryApp()
	var copied []string
	g.copyFn = func(s string) { copied = append(copied, s) }
	g.selectedCat.Set("buttons")
	tt := ui.NewTester(g.View, 1240, 820)

	if err := tt.Click("复制名称"); err != nil {
		t.Fatalf("click copy name: %v", err)
	}
	if !slices.Contains(copied, "ui.Button") {
		t.Fatalf("expected ui.Button to be copied, got %v", copied)
	}
}
