package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appPalette 封装浅色/深色模式下更具层次感的语义配色，并自适应系统强调色。
// 所有字段均为 s.LightDark 或 s.Palette 令牌，零绑定自动随主题和强调色更新。
type appPalette struct {
	canvas       s.Color // 主工作区画布底色
	sidebarBg    s.Color // 无 Mica 时的侧栏与标题栏底色
	card         s.Color // 提升的卡片与列表行底色
	cardHover    s.Color // 卡片或行悬停底色
	subtleBg     s.Color // 次级控件、分段底槽与图标底衬
	cardBorder   s.Color // 柔和卡片边框
	borderStrong s.Color // 强调边框
	shadow       s.Color // 卡片常驻柔和阴影
	shadowHover  s.Color // 卡片悬停阴影
	accentTint   s.Color // 强调色浅底
	successTint  s.Color // 成功态浅底
	warningTint  s.Color // 警告态浅底
	dangerTint   s.Color // 危险态浅底
}

var appColors = appPalette{
	canvas:       s.LightDark(s.Hex("#f5f7fa"), s.Hex("#141519")),
	sidebarBg:    s.LightDark(s.Hex("#eef1f5"), s.Hex("#1b1d22")),
	card:         s.LightDark(s.Hex("#ffffff"), s.Hex("#1e2026")),
	cardHover:    s.LightDark(s.Hex("#fafbfd"), s.Hex("#262932")),
	subtleBg:     s.LightDark(s.Hex("#eef1f5"), s.Hex("#252830")),
	cardBorder:   s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.08)),
	borderStrong: s.LightDark(s.RGBA(15, 23, 42, 0.16), s.RGBA(255, 255, 255, 0.16)),
	shadow:       s.LightDark(s.RGBA(15, 23, 42, 0.04), s.RGBA(0, 0, 0, 0.22)),
	shadowHover:  s.LightDark(s.RGBA(15, 23, 42, 0.10), s.RGBA(0, 0, 0, 0.36)),
	accentTint:   s.Palette.Accent.Alpha(0.14),
	successTint:  s.Palette.Success.Alpha(0.15),
	warningTint:  s.Palette.Warning.Alpha(0.15),
	dangerTint:   s.Palette.Danger.Alpha(0.15),
}

// palette 返回零绑定自适应深浅主题的分层配色方案。
func palette() appPalette {
	return appColors
}

// hoverIconAttrs 返回无背景图标按钮的悬停/按下高亮与图标前景色样式属性。
func hoverIconAttrs(disabled, danger bool, accent *s.Color) (btnAttr s.Attr, iconAttr s.Attr) {
	var hoverBg, pressBg s.Color
	switch {
	case danger:
		hoverBg = s.Palette.Danger.Alpha(0.16)
		pressBg = s.Palette.Danger.Alpha(0.24)
		iconAttr = s.TextColor(s.Palette.Danger)
	case accent != nil:
		hoverBg = accent.Alpha(0.16)
		pressBg = accent.Alpha(0.24)
		iconAttr = s.TextColor(*accent)
	default:
		hoverBg = s.Palette.Text.Alpha(0.10)
		pressBg = s.Palette.Text.Alpha(0.16)
		iconAttr = s.Of(
			s.TextColor(s.Palette.TextMuted),
			s.GroupHover(s.TextColor(s.Palette.Text)),
			s.GroupPressed(s.TextColor(s.Palette.Text)),
		)
	}
	if disabled {
		return s.Attr{}, iconAttr
	}
	return s.Of(
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Background(pressBg)),
	), iconAttr
}

// iconButton 渲染紧凑的无背景图标按钮（悬停/按下高亮，支持禁用与危险色）。
func iconButton(key string, ico *ui.SVG, tooltip string, disabled, danger bool, accent *s.Color) ui.Element {
	btnAttr, iconAttr := hoverIconAttrs(disabled, danger, accent)
	btn := ui.ButtonBase().Key(key).Group().
		Style(s.Width(30), s.Height(30), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), btnAttr).
		Disabled(disabled).Label(tooltip).Tooltip(tooltip)
	btn.Children(func() {
		ui.Icon(ico).Style(s.FontSize(15), iconAttr)
	})
	return btn
}

// pillBadge 渲染语义胶囊标签（如状态标记、关联状态、未保存提示）。
func pillBadge(label string, bg, fg s.Color) {
	pillBadgeWithTip(label, bg, fg, "")
}

// pillBadgeWithTip 渲染带悬停提示的语义胶囊标签。
func pillBadgeWithTip(label string, bg, fg s.Color, tooltip string) {
	badge := ui.Row().Style(s.Padding(2, 8), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	if tooltip != "" {
		badge.Tooltip(tooltip)
	}
	badge.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(fg), s.SingleLine(true))
	})
}

// versionPillBadge 渲染紧凑的软件原生版本胶囊标签，支持悬停显示完整版本号。
func versionPillBadge(label, tooltip string) {
	p := palette()
	badge := ui.Row().Style(s.Padding(1, 7), s.Radius(999), s.Background(p.subtleBg), s.BorderWidth(1), s.BorderColor(p.cardBorder), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	if tooltip != "" {
		badge.Tooltip(tooltip)
	}
	badge.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// filterChip 渲染筛选栏胶囊按钮（支持激活态高亮与可选计数徽章）。
func filterChip(key, label string, count int, active bool) ui.Element {
	p := palette()
	var btnStateAttr s.Attr
	if active {
		btnStateAttr = s.Of(s.Background(p.accentTint), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.42)))
	} else {
		btnStateAttr = s.Of(
			s.Background(p.card),
			s.BorderWidth(1),
			s.BorderColor(p.cardBorder),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	}
	btn := ui.ButtonBase().Key(key).Group().
		Style(s.Height(28), s.Padding(0, 10), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Cursor(s.CursorPointer), btnStateAttr).
		Label(label)
	btn.Children(func() {
		if active {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold), s.SingleLine(true))
		} else {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.GroupHover(s.TextColor(s.Palette.Text)), s.SingleLine(true))
		}
		if count >= 0 {
			badgeBg := p.subtleBg
			badgeFg := s.Palette.TextMuted
			if active {
				badgeBg = s.Palette.Accent.Alpha(0.18)
				badgeFg = s.Palette.Accent
			}
			ui.Row().Style(s.Padding(0, 6), s.Radius(999), s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(strconv.Itoa(count)).Style(s.FontSize(11), s.TextColor(badgeFg), s.SingleLine(true))
			})
		}
	})
	return btn
}

// sectionTitleRow 渲染带图标和数量徽章的分组标题行。
func sectionTitleRow(ico *ui.SVG, title string, badgeCount int) {
	p := palette()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		if ico != nil {
			ui.Icon(ico).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		if badgeCount >= 0 {
			ui.Badge(strconv.Itoa(badgeCount)).Style(s.Background(p.subtleBg), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// emptySearchView 渲染搜索或筛选无匹配时的引导卡片与重置按钮。
func emptySearchView(title, hint, resetLabel string, onReset func()) {
	p := palette()
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(
			s.MaxWidth(420), s.Padding(28, 32), s.Gap(12), s.Radius(12),
			s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder),
			s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: p.shadow}),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Box().Style(s.Width(52), s.Height(52), s.Radius(14), s.Background(p.subtleBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconSearch).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
			})
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.TextAlign(s.Center))
			if hint != "" {
				ui.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			}
			ui.Button(resetLabel).OnClick(func() {
				if onReset != nil {
					onReset()
				}
			})
		})
	})
}

// verticalSep 渲染工具栏轻量垂直分割线。
func verticalSep() {
	p := palette()
	ui.Box().Style(s.Width(1), s.Height(18), s.Background(p.borderStrong), s.NoShrink(true))
}
