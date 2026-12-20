package app

import (
	"errors"
	"testing"
	"time"

	"carrydock/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestInferToastType(t *testing.T) {
	zh := i18n.For(i18n.LangZhCN)
	en := i18n.For(i18n.LangEnUS)

	cases := []struct {
		name  string
		title string
		tr    i18n.Strings
		want  string
	}{
		{"zh success", zh.Success, zh, toastTypeSuccess},
		{"zh warning", zh.Warning, zh, toastTypeWarning},
		{"zh error", zh.Error, zh, toastTypeError},
		{"en success", en.Success, en, toastTypeSuccess},
		{"en warning", en.Warning, en, toastTypeWarning},
		{"en error", en.Error, en, toastTypeError},
		{"custom info", zh.UpdateAvailableTitle, zh, toastTypeInfo},
		{"empty info", "", zh, toastTypeInfo},
	}

	for _, tc := range cases {
		if got := inferToastType(tc.title, tc.tr); got != tc.want {
			t.Errorf("%s: inferToastType(%q) = %q, want %q", tc.name, tc.title, got, tc.want)
		}
	}
}

func TestLogAndToastErrorUsesErrorType(t *testing.T) {
	a := newTestApp(t)
	a.logAndToastError("自定义错误标题", errors.New("boom"))
	if len(a.pendingToasts) != 1 {
		t.Fatalf("expected 1 pending toast, got %d", len(a.pendingToasts))
	}
	got := a.pendingToasts[0]
	if got.Type != toastTypeError {
		t.Fatalf("expected toast Type=%q, got %q", toastTypeError, got.Type)
	}
	if got.Timeout != 4500*time.Millisecond {
		t.Fatalf("expected error toast Timeout=4.5s, got %v", got.Timeout)
	}
}

func TestCustomToastViewportLayoutAndClose(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1020, 760)

	a.toast(a.tr().Success, "设置已保存")
	tt.Frame()
	if !tt.HasText("设置已保存") {
		t.Fatalf("expected toast description rendered, texts: %q", tt.Texts())
	}

	// 验证 Toast 卡片位于窗口底部居中区域（不遮挡模态框右下角操作按钮）
	rect, ok := tt.Find("设置已保存")
	if !ok {
		t.Fatalf("expected bounds for toast text")
	}
	midX := rect.X + rect.W/2
	if midX < 360 || midX > 660 || rect.Y < 600 {
		t.Fatalf("expected toast placed near bottom-center of 1020x760 window, got %+v", rect)
	}

	// 验证鼠标位于空白区时不会阻塞自动消失，但悬停在 Toast 卡片上时应暂停倒计时
	tt.MoveTo(rect.Center())
	tt.Advance(5 * time.Second)
	if !tt.HasText("设置已保存") {
		t.Fatalf("expected toast timer paused while hovering toast card")
	}

	// 点击关闭按钮后应触发原地渐隐并移除 Toast
	if err := tt.Click(a.tr().ToastDismiss); err != nil {
		t.Fatalf("Click ToastDismiss failed: %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	if tt.HasText("设置已保存") {
		t.Fatalf("expected toast dismissed after clicking close button, texts: %q", tt.Texts())
	}

	// 再次弹出并把鼠标移到空白区，验证自动倒计时正常生效并在渐隐后消失
	tt.MoveTo(ui.Point{X: 10, Y: 10})
	a.toast(a.tr().Success, "自动消失测试")
	tt.Frame()
	if !tt.HasText("自动消失测试") {
		t.Fatalf("expected auto-dismiss toast rendered")
	}
	tt.Advance(4 * time.Second)
	if tt.HasText("自动消失测试") {
		t.Fatalf("expected toast auto-dismissed when pointer is outside toast")
	}
}

func TestDevViewToastPreviewButtons(t *testing.T) {
	a := newTestApp(t)
	a.devEnabled.Set(true)
	a.page.Set(pageDev)
	tt := ui.NewTester(a.View, 1020, 760)
	tr := a.tr()

	if !tt.HasText(tr.DevToastTest) {
		t.Fatalf("expected dev toast test card rendered, texts: %q", tt.Texts())
	}

	// 1. 点击「错误提示」应弹出对应文案
	tt.Click(tr.DevToastBtnError)
	tt.Frame()
	if !tt.HasText(tr.DevToastErrorMsg) {
		t.Fatalf("expected error toast message rendered, texts: %q", tt.Texts())
	}

	// 2. 点击「带动作按钮」，验证动作按钮位于正文右侧且垂直居中，再点击应触发后续回调 Toast
	tt.Click(tr.DevToastBtnAction)
	tt.Frame()
	if !tt.HasText(tr.DevToastActionTitle) || !tt.HasText(tr.DevToastActionBtn) {
		t.Fatalf("expected action toast rendered, texts: %q", tt.Texts())
	}
	titleRect, okTitle := tt.Find(tr.DevToastActionTitle)
	descRect, okDesc := tt.Find(tr.DevToastActionMsg)
	btnRect, okBtn := tt.Find(tr.DevToastActionBtn)
	if !okTitle || !okDesc || !okBtn {
		t.Fatalf("expected bounds for action toast title, desc and button")
	}
	if btnRect.X <= descRect.X+descRect.W-1 {
		t.Fatalf("expected action button to the right of description, desc=%+v btn=%+v", descRect, btnRect)
	}
	contentMidY := (titleRect.Y + descRect.Y + descRect.H) / 2
	btnMidY := btnRect.Y + btnRect.H/2
	if diff := btnMidY - contentMidY; diff < -8 || diff > 8 {
		t.Fatalf("expected action button vertically centered with content, contentMidY=%.1f btnMidY=%.1f title=%+v desc=%+v btn=%+v", contentMidY, btnMidY, titleRect, descRect, btnRect)
	}
	tt.Click(tr.DevToastActionBtn)
	tt.Frame()
	if !tt.HasText(tr.DevToastActionClickedMsg) {
		t.Fatalf("expected action callback toast rendered, texts: %q", tt.Texts())
	}

	// 3. 点击「堆叠 3 条」后应同时展示三条通知，点击「关闭全部」应全部清空
	tt.Click(tr.DevToastBtnStack)
	tt.Frame()
	if !tt.HasText(tr.DevToastInfoMsg) || !tt.HasText(tr.DevToastWarningMsg) || !tt.HasText(tr.DevToastSuccessMsg) {
		t.Fatalf("expected all 3 stacked toasts visible, texts: %q", tt.Texts())
	}
	tt.Click(tr.DevToastBtnClear)
	tt.Advance(500 * time.Millisecond)
	if tt.HasText(tr.DevToastInfoMsg) || tt.HasText(tr.DevToastWarningMsg) || tt.HasText(tr.DevToastSuccessMsg) {
		t.Fatalf("expected all toasts cleared after clicking Clear All, texts: %q", tt.Texts())
	}
}
