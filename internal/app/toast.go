package app

import (
	"strings"
	"time"

	"carrydock/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	toastTypeInfo    = "info"
	toastTypeSuccess = "success"
	toastTypeWarning = "warning"
	toastTypeError   = "error"
)

var (
	// 进场轻微上浮渐显，退场纯原地渐隐（固定时长缓动，避免弹簧回弹与容器高度塌陷导致的抖动卡顿）
	toastMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:      true,
		Pose:         true,
		Position:     true,
		ExitDuration: 180 * time.Millisecond,
		ExitEase:     ui.EaseOut,
	}

	toastElevation = s.Shadow(
		s.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -4, Color: s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(0, 0, 0, 0.46))},
		s.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: s.LightDark(s.RGBA(15, 23, 42, 0.05), s.RGBA(0, 0, 0, 0.24))},
	)

	toastActionBg      = s.LightDark(s.RGBA(255, 255, 255, 0.86), s.RGBA(255, 255, 255, 0.08))
	toastActionHover   = s.LightDark(s.Hex("#ffffff"), s.RGBA(255, 255, 255, 0.14))
	toastActionPressed = s.LightDark(s.RGBA(255, 255, 255, 0.65), s.RGBA(255, 255, 255, 0.18))
)

type toastVisualSpec struct {
	icon            *ui.SVG
	accent          s.Color
	cardBg          s.Color
	cardBorder      s.Color
	cardHoverBorder s.Color
	iconBg          s.Color
	iconBorder      s.Color
}

func resolveToastSpec(kind string) toastVisualSpec {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case toastTypeSuccess:
		return toastVisualSpec{
			icon:            iconCheck,
			accent:          s.Palette.Success,
			cardBg:          s.LightDark(s.Hex("#edf9f2"), s.Hex("#192c23")),
			cardBorder:      s.LightDark(s.Hex("#b8e6cc"), s.Hex("#28523d")),
			cardHoverBorder: s.LightDark(s.Hex("#8fd8b0"), s.Hex("#356b50")),
			iconBg:          s.LightDark(s.Hex("#d5f2e1"), s.Hex("#214232")),
			iconBorder:      s.LightDark(s.Hex("#a2dec0"), s.Hex("#2e6147")),
		}
	case toastTypeWarning:
		return toastVisualSpec{
			icon:            iconAlertTriangle,
			accent:          s.Palette.Warning,
			cardBg:          s.LightDark(s.Hex("#fff8eb"), s.Hex("#302618")),
			cardBorder:      s.LightDark(s.Hex("#f5d496"), s.Hex("#5c4622")),
			cardHoverBorder: s.LightDark(s.Hex("#ebc070"), s.Hex("#785c2d")),
			iconBg:          s.LightDark(s.Hex("#fdecc8"), s.Hex("#45351b")),
			iconBorder:      s.LightDark(s.Hex("#f0c473"), s.Hex("#6e5326")),
		}
	case toastTypeError:
		return toastVisualSpec{
			icon:            iconAlertCircle,
			accent:          s.Palette.Danger,
			cardBg:          s.LightDark(s.Hex("#fef1f2"), s.Hex("#331c20")),
			cardBorder:      s.LightDark(s.Hex("#f8c2c7"), s.Hex("#632d35")),
			cardHoverBorder: s.LightDark(s.Hex("#f19da6"), s.Hex("#823b45")),
			iconBg:          s.LightDark(s.Hex("#fde0e3"), s.Hex("#4a2329")),
			iconBorder:      s.LightDark(s.Hex("#f4a6ae"), s.Hex("#783640")),
		}
	default:
		return toastVisualSpec{
			icon:            iconInfo,
			accent:          s.LightDark(s.Hex("#2563eb"), s.Hex("#60a5fa")),
			cardBg:          s.LightDark(s.Hex("#eef6ff"), s.Hex("#1a2636")),
			cardBorder:      s.LightDark(s.Hex("#bdd9fc"), s.Hex("#2a4669")),
			cardHoverBorder: s.LightDark(s.Hex("#93c0fa"), s.Hex("#385d8c")),
			iconBg:          s.LightDark(s.Hex("#d9eafe"), s.Hex("#223752")),
			iconBorder:      s.LightDark(s.Hex("#a6cdfb"), s.Hex("#325782")),
		}
	}
}

// inferToastType 根据标题自动推断语义类型，让既有 toast 调用无需逐处改造即可呈现对应图标与配色。
func inferToastType(title string, tr i18n.Strings) string {
	t := strings.TrimSpace(title)
	switch {
	case t == "":
		return toastTypeInfo
	case t == tr.Error || strings.EqualFold(t, "error") || t == "错误":
		return toastTypeError
	case t == tr.Warning || strings.EqualFold(t, "warning") || t == "警告":
		return toastTypeWarning
	case t == tr.Success || strings.EqualFold(t, "success") || t == "成功":
		return toastTypeSuccess
	default:
		return toastTypeInfo
	}
}

func (a *App) toast(title, desc string) {
	a.toastTyped(inferToastType(title, a.tr()), title, desc)
}

func (a *App) toastTyped(kind, title, desc string) {
	timeout := 3500 * time.Millisecond
	if kind == toastTypeError {
		timeout = 4500 * time.Millisecond
	}
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		Title:       title,
		Description: desc,
		Type:        kind,
		Timeout:     timeout,
	})
	bumpSig(a.toastSeq)
}

func (a *App) toastWithAction(kind, title, desc, action string, onAction func()) {
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		Title:       title,
		Description: desc,
		Type:        kind,
		Action:      action,
		OnAction:    onAction,
		Timeout:     6000 * time.Millisecond,
	})
	bumpSig(a.toastSeq)
}

// setupToastViewport 注册自定义 Toast 队列视口与卡片样式（底部居中堆叠、分级浅色卡片、语义图标徽章、关闭按钮与平滑渐隐退场）。
func (a *App) setupToastViewport() {
	ui.ToastViewportBase(func(v ui.Element) {
		// 视口铺满并开启 PassThrough：空白区完全穿透不影响底层交互，同时父容器原点恒定在 (0,0)，
		// 避免 Toast 退场脱离文档流时父容器高度收缩导致卡片位置下跳卡顿。
		v.PassThrough(true).Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Justify(s.End),
			s.Align(s.Center),
			s.Padding(0, 0, 20, 0),
			s.Gap(10),
		)
	}, func(t ui.ToastParts) {
		spec := resolveToastSpec(t.Type)
		hasDesc := strings.TrimSpace(t.Description) != ""
		hasAction := t.Action != ""

		iconAlign := s.Attr{}
		closeAlign := s.Attr{}
		if hasDesc {
			iconAlign = s.Of(s.AlignSelf(s.Start), s.Margin(1, 0, 0, 0))
			if !hasAction {
				closeAlign = s.Of(s.AlignSelf(s.Start), s.Margin(0, -2, 0, 0))
			}
		}

		maxW := float32(420)
		if hasAction {
			maxW = 460
		}

		t.Root.Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.Gap(11),
			s.NoShrink(true),
			s.MinWidth(260),
			s.MaxWidth(maxW),
			s.Padding(12, 12, 12, 13),
			s.Radius(12),
			s.Background(spec.cardBg),
			s.BorderWidth(1),
			s.BorderColor(spec.cardBorder),
			toastElevation,
			s.Hover(s.BorderColor(spec.cardHoverBorder)),
			ui.Animate(toastMotion),
			s.Enter(s.Opacity(0), s.Y(8)),
			s.Exit(s.Opacity(0)),
		)

		// 左侧语义圆角图标徽章
		ui.Box().Style(
			s.Width(28),
			s.Height(28),
			s.Radius(8),
			s.Background(spec.iconBg),
			s.BorderWidth(1),
			s.BorderColor(spec.iconBorder),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			iconAlign,
		).Children(func() {
			ui.Icon(spec.icon).Style(s.FontSize(15), s.TextColor(spec.accent))
		})

		// 中间标题与说明正文
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			if t.Title != "" {
				ui.Text(t.Title).Style(
					s.FontSize(13),
					s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text),
				)
			}
			if hasDesc {
				ui.Text(t.Description).Style(
					s.FontSize(12),
					s.TextColor(s.Palette.TextMuted),
				)
			}
		})

		// 右侧垂直居中的动作按钮
		if hasAction {
			t.ActionButton().Style(
				s.AlignSelf(s.Center),
				s.Height(28),
				s.Padding(0, 12),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(toastActionBg),
				s.BorderWidth(1),
				s.BorderColor(spec.cardBorder),
				s.Hover(s.Background(toastActionHover), s.BorderColor(spec.cardHoverBorder)),
				s.Pressed(s.Background(toastActionPressed)),
				s.Cursor(s.CursorPointer),
				s.NoShrink(true),
			).Children(func() {
				ui.Text(t.Action).Style(
					s.FontSize(12),
					s.FontWeight(s.Semibold),
					s.TextColor(spec.accent),
					s.SingleLine(true),
				)
			})
		}

		// 右侧关闭按钮
		dismissLabel := a.tr().ToastDismiss
		t.CloseButton().Group().Label(dismissLabel).Tooltip(dismissLabel).Style(
			s.Width(24),
			s.Height(24),
			s.Radius(6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.08))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(0.14))),
			closeAlign,
		).Children(func() {
			ui.Icon(iconX).Style(
				s.FontSize(13),
				s.TextColor(s.Palette.TextMuted),
				s.GroupHover(s.TextColor(s.Palette.Text)),
			)
		})
	})
}
