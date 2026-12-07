package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	iconGrid    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg>`))
	iconLayers  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2L2 7l10 5 10-5-10-5z"/><path d="M2 17l10 5 10-5"/><path d="M2 12l10 5 10-5"/></svg>`))
	iconEye     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>`))
	iconSpark   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>`))
	iconInput   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M7 10h2m-1 0v4m5-4h4"/></svg>`))
	iconSliders = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/></svg>`))
	iconCompass = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"/></svg>`))
	iconTable   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><line x1="3" y1="9" x2="21" y2="9"/><line x1="3" y1="15" x2="21" y2="15"/><line x1="9" y1="9" x2="9" y2="21"/></svg>`))
	iconBell    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/></svg>`))
	iconCode    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>`))
	iconPhone   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="2" width="12" height="20" rx="2"/><line x1="12" y1="18" x2="12.01" y2="18"/></svg>`))
	iconPuzzle  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19.439 7.85c-.049.322.059.648.289.878l1.568 1.568c.47.47.706 1.087.706 1.704s-.235 1.233-.706 1.704l-1.611 1.611a.98.98 0 0 1-.837.276c-.47-.07-.802-.48-.968-.925a2.501 2.501 0 1 0-3.214 3.214c.446.166.855.497.925.968a.979.979 0 0 1-.276.837l-1.61 1.61a2.404 2.404 0 0 1-1.705.707 2.402 2.402 0 0 1-1.704-.706l-1.568-1.568a1.026 1.026 0 0 0-.877-.29c-.493.074-.84.504-1.02.968a2.5 2.5 0 1 1-3.237-3.237c.464-.18.894-.527.967-1.02a1.026 1.026 0 0 0-.289-.877l-1.568-1.568A2.402 2.402 0 0 1 1.998 12c0-.617.236-1.234.706-1.704L4.23 8.77c.24-.24.581-.353.917-.303.515.077.877.528 1.073 1.01a2.5 2.5 0 1 0 3.259-3.259c-.482-.196-.933-.558-1.01-1.073-.05-.336.062-.676.303-.917l1.525-1.525A2.402 2.402 0 0 1 12 1.998c.617 0 1.234.236 1.704.706l1.568 1.568c.23.23.556.338.877.29.493-.074.84-.504 1.02-.968a2.5 2.5 0 1 1 3.237 3.237c-.464.18-.894.527-.967 1.02Z"/></svg>`))
	iconStar    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`))
	iconFolder  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`))
	iconBold    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 4h8a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z"/><path d="M6 12h9a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z"/></svg>`))
)

func makeDemoBitmap() *ui.Bitmap {
	const w, h = 128, 128
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := float64(x - w/2)
			dy := float64(y - h/2)
			r := uint8(40 + x*180/w)
			g := uint8(90 + y*140/h)
			b := uint8(230 - (x+y)*70/(w+h))
			if dx*dx+dy*dy < 36*36 {
				r, g, b = 250, 204, 21
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

func makeDemoCanvas() *ui.Canvas {
	return ui.NewCanvas(180, 76)
}

func makeDemoGIFPlayer() *ui.VideoPlayer {
	const w, h = 96, 64
	anim := &gif.GIF{}
	pal := color.Palette(palette.Plan9)
	for f := range 6 {
		img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		cx := 16 + f*12
		for y := range h {
			for x := range w {
				if (x-cx)*(x-cx)+(y-h/2)*(y-h/2) <= 14*14 {
					img.SetColorIndex(x, y, uint8(pal.Index(color.RGBA{R: 59, G: 130, B: 246, A: 255})))
				} else {
					img.SetColorIndex(x, y, uint8(pal.Index(color.RGBA{R: 226, G: 232, B: 240, A: 255})))
				}
			}
		}
		anim.Image = append(anim.Image, img)
		anim.Delay = append(anim.Delay, 12)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, anim); err != nil {
		return nil
	}
	dec, err := ui.NewGIFDecoder(buf.Bytes())
	if err != nil {
		return nil
	}
	p, err := ui.NewVideoPlayer(dec)
	if err != nil {
		return nil
	}
	p.SetLoop(true)
	return p
}

func (g *galleryApp) registerLayoutDemos() {
	g.addItem(componentItem{
		ID:        "ui-box",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Box",
		Title:     "通用盒模型容器",
		Summary:   "最基础的矩形容器，通过 Style 属性配置 Padding、Radius、Background、Border、Shadow 与对齐方式。",
		Signature: `ui.Box().Style(s.Width(120), s.Height(48), s.Radius(8), s.Background(s.Palette.Accent)).Children(...)`,
		Keywords:  []string{"container", "div", "card", "容器", "盒子", "阴影", "圆角"},
		Render: func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(96), s.Height(44), s.Radius(8), s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("纯色圆角").Style(s.FontSize(12), s.TextColor(s.Palette.AccentText))
				})
				ui.Box().Style(s.Width(110), s.Height(44), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{X: 0, Y: 3, Blur: 8, Spread: 0, Color: s.RGBA(0, 0, 0, 0.14)}), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("边框 + 阴影").Style(s.FontSize(12))
				})
				ui.Box().Style(s.Width(120), s.Height(44), s.Radius(8), ui.GradientFill(ui.LinearGradient{
					Angle: 45,
					From:  s.Hex("#3b82f6"),
					To:    s.Hex("#8b5cf6"),
				}), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("线性渐变").Style(s.FontSize(12), s.TextColor(s.RGB(255, 255, 255)))
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-row-col",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Row / ui.Column",
		Title:     "水平与垂直弹性布局",
		Summary:   "基于 Flexbox 的水平行与垂直列布局，支持 Gap、Wrap、Justify、Align 与 Grow 弹性分配。",
		Signature: `ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() { ... })`,
		Keywords:  []string{"flex", "row", "column", "布局", "行", "列", "换行"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
					ui.Box().Style(s.Height(28), s.Width(64), s.Radius(6), s.Background(s.Palette.Accent.Alpha(0.2)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("固定 64").Style(s.FontSize(11))
					})
					ui.Box().Style(s.Height(28), s.Grow(1), s.Radius(6), s.Background(s.Palette.Accent.Alpha(0.35)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("Grow(1)").Style(s.FontSize(11))
					})
					ui.Box().Style(s.Height(28), s.Grow(2), s.Radius(6), s.Background(s.Palette.Accent.Alpha(0.5)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("Grow(2)").Style(s.FontSize(11))
					})
				})
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for i := range 5 {
						ui.Box().Key(i).Style(s.Padding(4, 10), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
							ui.Textf("Wrap 标签 %d", i+1).Style(s.FontSize(11))
						})
					}
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-grid",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Box + style.Columns",
		Title:     "二维网格布局",
		Summary:   "支持 s.Columns(s.Tracks(s.Fixed, s.Fr, ...)) 与 s.ColumnSpan 跨格排版。",
		Signature: `ui.Box().Style(s.Columns(s.Tracks(s.Fixed(72), s.Fr(1), s.Fr(2))), s.Gap(6)).Children(...)`,
		Keywords:  []string{"grid", "track", "fr", "fixed", "网格", "二维布局"},
		Render: func() {
			ui.Box().Style(s.Columns(s.Tracks(s.Fixed(74), s.Fr(1), s.Fr(1.5))), s.Gap(6), s.Width(s.Fill)).Children(func() {
				cell := func(label string, extra ...s.Attr) {
					attrs := append([]s.Attr{s.Padding(6, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.Center)}, extra...)
					ui.Box().Style(attrs...).Children(func() {
						ui.Text(label).Style(s.FontSize(11))
					})
				}
				cell("74px 固定", s.Background(s.Palette.Accent.Alpha(0.18)))
				cell("1fr", s.Background(s.Palette.Accent.Alpha(0.28)))
				cell("1.5fr", s.Background(s.Palette.Accent.Alpha(0.38)))
				cell("跨 2 列", s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.ColumnSpan(2))
				cell("末格", s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-spacer-divider",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Spacer / ui.Divider",
		Title:     "弹性占位与分隔线",
		Summary:   "Spacer 自动填充剩余空间把左右元素推向两端；Divider 自动适配所在容器方向的分割线。",
		Signature: `ui.Spacer() / ui.Divider()`,
		Keywords:  []string{"spacer", "divider", "分隔线", "占位", "弹簧"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text("左侧文本").Style(s.FontSize(12))
					ui.Spacer()
					ui.Badge("被 Spacer 推到右侧")
				})
				ui.Divider()
				ui.Row().Style(s.Height(26), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("模块 A").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Divider()
					ui.Text("模块 B").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-scroll",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.ScrollView",
		Title:     "垂直滚动容器",
		Summary:   "带原生惯性滚动与滚动条的滚动区，可配合 *ui.ScrollState 记录与控制滚动位置。",
		Signature: `ui.ScrollView().Style(s.Height(110), s.Width(s.Fill)).Children(func() { ... })`,
		Keywords:  []string{"scroll", "scrollview", "vertical", "滚动", "竖向"},
		Render: func() {
			ui.ScrollView().Key("demo-vscroll").Style(s.Height(110), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Column().Style(s.Padding(8), s.Gap(4)).Children(func() {
					for i := range 12 {
						ui.Textf("垂直滚动列表第 %d 行（滚轮或拖动滚动条）", i+1).Key(i).Style(s.FontSize(12))
					}
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-scroll-hb",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.ScrollView (ScrollX / ScrollBoth)",
		Title:     "水平与双向滚动容器",
		Summary:   "通过 style.Overflow(style.ScrollX) 实现横向滚动，通过 style.Overflow(style.ScrollBoth) 支持双向平移。",
		Signature: `ui.ScrollView().Style(s.Overflow(s.ScrollX)) / ui.ScrollView().Style(s.Overflow(s.ScrollBoth))`,
		Keywords:  []string{"scrollhorizontal", "scrollboth", "scrollx", "横向滚动", "双向滚动"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(52), s.Width(s.Fill), s.Gap(6)).Key("demo-hscroll").Children(func() {
					for i := range 10 {
						ui.Box().Key(i).Style(s.Width(78), s.Height(42), s.NoShrink(true), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Textf("横向 #%d", i+1).Style(s.FontSize(11))
						})
					}
				})
				ui.ScrollView().Style(s.Overflow(s.ScrollBoth), s.Height(88), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Key("demo-bscroll").Children(func() {
					ui.Column().Style(s.Padding(8), s.Gap(4), s.Width(560)).Children(func() {
						for r := range 6 {
							ui.Textf("双向滚动第 %d 行 —————————————————————— 向右查看更多宽表格/画布内容 #%d", r+1, r+1).Key(r).
								Style(s.FontSize(11), s.NoWrap(true))
						}
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-split",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Split / ui.SplitPercent",
		Title:     "水平可拖拽分栏",
		Summary:   "提供可拖动分割条的左右分栏布局；Split 按像素信号绑定，SplitPercent 按比例信号 (0..1) 绑定。",
		Signature: `ui.Split(pxSig, firstFn, secondFn) / ui.SplitPercent(pctSig, firstFn, secondFn)`,
		Keywords:  []string{"split", "pane", "divider", "分栏", "拖拽分割"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Split(g.splitPx, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(func() string { return fmt.Sprintf("像素分栏 %.0fpx", g.splitPx.Get()) }).Style(s.FontSize(11))
					})
				}, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("拖动中间分割线").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				}).Key("demo-split-px").
					Style(s.Height(54), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))

				ui.SplitPercent(g.splitPct, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(func() string { return fmt.Sprintf("比例 %.0f%%", g.splitPct.Get()*100) }).Style(s.FontSize(11))
					})
				}, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(func() string { return fmt.Sprintf("右侧 %.0f%%", (1-g.splitPct.Get())*100) }).Style(s.FontSize(11))
					})
				}).Key("demo-split-pct").
					Style(s.Height(54), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-split-vert",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.SplitVertical / ui.SplitVerticalPercent",
		Title:     "垂直可拖拽分栏",
		Summary:   "上下方向的可拖动分割面板，常用于代码编辑器与底部终端日志区域划分。",
		Signature: `ui.SplitVertical(pxSig, topFn, bottomFn)`,
		Keywords:  []string{"splitvertical", "垂直分栏", "上下分栏"},
		Render: func() {
			ui.SplitVertical(g.splitVertPx, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("上栏高度: %.0fpx（拖动中线调整）", g.splitVertPx.Get()) }).Style(s.FontSize(11))
				})
			}, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Accent.Alpha(0.08)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("下栏内容区").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			}).Key("demo-split-v").
				Style(s.Height(130), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		},
	})

	g.addItem(componentItem{
		ID:        "ui-themed",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Themed",
		Title:     "局部主题隔离容器",
		Summary:   "为子树单独切换明暗主题或强调色，不影响外部窗口主题。",
		Signature: `ui.Themed(func() *ui.Theme { ... }).Children(...)`,
		Keywords:  []string{"themed", "theme", "dark", "accent", "局部主题"},
		Render: func() {
			c := ui.Current()
			darkAlt := ui.DarkTheme().WithAccent(s.Hex("#10b981"))
			lightAlt := ui.LightTheme().WithAccent(s.Hex("#e11d48"))
			ui.Themed(func() *ui.Theme {
				if c.Theme().Dark {
					return lightAlt
				}
				return darkAlt
			}).Style(s.Padding(12), s.Radius(8), s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("反转明暗 + 独立强调色子树").Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
					ui.PrimaryButton("局部主按钮").Key("themed-btn")
				})
			})
		},
	})
}

func (g *galleryApp) registerDisplayDemos() {
	g.addItem(componentItem{
		ID:        "ui-text",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.Text / ui.Textf",
		Title:     "文本与格式化文本",
		Summary:   "支持静态文本或响应式函数 func() string，通过 style 控制字号、字重、颜色与单行截断。",
		Signature: `ui.Text("内容").Style(s.FontSize(14), s.FontWeight(s.Bold))`,
		Keywords:  []string{"text", "label", "typography", "文本", "字号", "字体"},
		Render: func() {
			c := ui.Current()
			ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
				ui.Text("标题文本 18px Bold").Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text(func() string {
					return fmt.Sprintf("响应式文本：当前主题模式 dark=%v", c.Theme().Dark)
				}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text("这是一段非常长的单行截断文本示例，用于演示 SingleLine(true) 配合固定宽度时末尾显示省略号的效果。").
					Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(320))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-richtext-span",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.RichText",
		Title:     "多样式富文本段落",
		Summary:   "在一个段落内混排不同颜色、字重、斜体、下划线、波浪线与高亮底色的子文本节点。",
		Signature: `ui.RichText(func() { ui.Text("粗体").Style(s.FontWeight(s.Bold)); ... })`,
		Keywords:  []string{"richtext", "span", "underline", "富文本", "混排", "高亮"},
		Render: func() {
			ui.RichText(func() {
				ui.Text("普通文本 + ")
				ui.Text("加粗强调").Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
				ui.Text(" + ")
				ui.Text("斜体").Style(s.Italic(true))
				ui.Text(" + ")
				ui.Text("高亮底色").Style(s.Background(s.RGBA(250, 204, 21, 0.35)))
				ui.Text(" + ")
				ui.Text("波浪错误线").Style(s.WavyUnderline(true), s.TextColor(s.Hex("#ef4444")))
				ui.Text(" + ")
				ui.Text("删除线").Style(s.Strikethrough(true), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-editable-text",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.EditableText",
		Title:     "就地可编辑文本",
		Summary:   "平时显示为普通文本，点击/双击或按 F2 进入行内编辑状态，常用于表格单元格或标题重命名。",
		Signature: `ui.EditableText(textSig)`,
		Keywords:  []string{"editable", "rename", "inline", "行内编辑", "重命名"},
		Render: func() {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.EditableText(g.editableStr).Key("demo-editable").Style(s.FontSize(14), s.FontWeight(s.Bold))
				ui.Text(func() string { return fmt.Sprintf("当前值: %q", g.editableStr.Get()) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-link-badge-avatar",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.Link / ui.Badge / ui.Avatar",
		Title:     "超链接、徽标与头像",
		Summary:   "Link 自动调用系统浏览器打开 URL；Badge 展示状态或数量；Avatar 支持位图或自动提取姓名首字母。",
		Signature: `ui.Link("MyGo", url) / ui.Badge("v1.0") / ui.Avatar("Ada", bmp)`,
		Keywords:  []string{"link", "badge", "avatar", "链接", "徽章", "头像"},
		Render: func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Link("github.com/egoist/mygo", "https://github.com/egoist/mygo")
				ui.Badge("v1.0-beta")
				ui.Badge("NEW")
				ui.Avatar("Ada Lovelace", nil)
				ui.Avatar("Carry Dock", g.demoBmp)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-icon-image",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.Icon / ui.Image",
		Title:     "矢量 SVG 图标与位图",
		Summary:   "Icon 直接光栅化 ui.ParseSVG 的矢量图形（FontSize 控制尺寸、TextColor 着色）；Image 渲染位图并支持 Fit。",
		Signature: `ui.Icon(svg).Style(s.FontSize(22), s.TextColor(s.Palette.Accent)) / ui.Image(bmp).Fit(ui.Contain).Style(s.Width(48), s.Height(48))`,
		Keywords:  []string{"icon", "svg", "image", "bitmap", "图标", "图片", "位图"},
		Render: func() {
			ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Icon(iconPuzzle).Style(s.FontSize(24), s.TextColor(s.Palette.Accent))
				ui.Icon(iconStar).Style(s.FontSize(24), s.TextColor(s.Hex("#f59e0b")))
				ui.Icon(iconFolder).Style(s.FontSize(24), s.TextColor(s.Hex("#10b981")))
				ui.Image(g.demoBmp).Fit(ui.Cover).Style(s.Width(44), s.Height(44), s.Radius(8))
				ui.Image(g.demoBmp).Fit(ui.Contain).Style(s.Width(64), s.Height(44), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-canvas-painter",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.Canvas / Element.Draw",
		Title:     "自定义 2D GPU 绘图与离屏画布",
		Summary:   "Element.Draw 提供即时 *ui.Painter 绘制几何路径；ui.Canvas 可离屏缓存静态图形并作为 Bitmap 复用。",
		Signature: `box.Draw(func(p *ui.Painter, r ui.Rect) { p.FillPath(path, color) })`,
		Keywords:  []string{"canvas", "painter", "draw", "path", "画布", "矢量绘制"},
		Render: func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				box := ui.Box().Key("demo-draw-box").Style(s.Width(180), s.Height(76), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				box.Draw(func(p *ui.Painter, r ui.Rect) {
					if g.demoCanvas != nil {
						g.demoCanvas.Draw(p, func(cp *ui.Painter) {
							cp.Fill(ui.Rect{X: 0, Y: 0, W: 180, H: 76}, s.Palette.Accent.Alpha(0.08), 8)
							wave := (&ui.Path{}).MoveTo(10, 52).
								QuadTo(50, 10, 90, 42).
								QuadTo(130, 72, 170, 22)
							cp.StrokePath(wave, 3, s.Palette.Accent)
							cp.Fill((&ui.Path{}).Circle(90, 42, 6).Bounds(), s.Hex("#f59e0b"), 6)
						})
						p.Image(g.demoCanvas.Bitmap(), r, ui.Contain)
					}
				})
				ui.Text("离屏 Canvas + Path 贝塞尔曲线").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-video",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.Video",
		Title:     "动图与帧视频播放器",
		Summary:   "搭配 ui.NewGIFDecoder / ui.NewAPNGDecoder 与 ui.NewVideoPlayer 播放帧动画，支持播放/暂停控制。",
		Signature: `ui.Video(player).Style(s.Width(96), s.Height(64), s.Radius(6))`,
		Keywords:  []string{"video", "gif", "apng", "animation", "视频", "动图"},
		Render: func() {
			if g.demoVideo == nil {
				ui.Text("GIF 解码初始化失败").Style(s.FontSize(12))
				return
			}
			playing := ui.NewSignal(g.demoVideo.Playing())
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Video(g.demoVideo).Key("demo-gif").Style(s.Width(96), s.Height(64), s.Radius(6))
				ui.Button(func() string {
					if playing.Get() {
						return "暂停动画"
					}
					return "继续播放"
				}).Key("btn-gif-toggle").OnClick(func() {
					if g.demoVideo.Playing() {
						g.demoVideo.Pause()
					} else {
						g.demoVideo.Play()
					}
					playing.Set(g.demoVideo.Playing())
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-native-webview",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.NativeView / ui.WebView",
		Title:     "系统原生视图与 WebView 宿主",
		Summary:   "用于在 MyGo 布局中嵌入平台原生控件 (PlatformView) 或 WebView2 网页视图；构建 tag 为 mygo_nowebview 时可零 WebView 依赖运行。",
		Signature: `ui.NativeView(platformView) / ui.WebView(webView)`,
		Keywords:  []string{"nativeview", "webview", "platformview", "嵌入", "网页"},
		Render: func() {
			ui.Column().Style(s.Gap(4), s.Padding(8), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Width(s.Fill)).Children(func() {
				ui.Text("容器宿主占位说明").Style(s.FontSize(12), s.FontWeight(s.Bold))
				ui.Text("ui.NativeView(v) 嵌入原生视图句柄；ui.WebView(win.NewWebView(...)) 嵌入网页内容（当前调试器以 -tags mygo_nowebview 构建以保持纯 Go 零 WebView 依赖）。").
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})
}

func (g *galleryApp) registerButtonDemos() {
	g.addItem(componentItem{
		ID:        "ui-button",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.Button",
		Title:     "标准按钮",
		Summary:   "最常用的普通操作按钮，通过 .OnClick(...) 响应点击，支持 .Disabled(true) 禁用。",
		Signature: `ui.Button("点击我").OnClick(func() { ... })`,
		Keywords:  []string{"button", "click", "按钮", "点击"},
		Render: func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Button(func() string { return fmt.Sprintf("点击计数: %d", g.btnClicks.Get()) }).Key("btn-std").OnClick(func() {
					g.btnClicks.Set(g.btnClicks.Peek() + 1)
				})
				ui.Button("禁用状态").Key("btn-dis").Disabled(true)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-primary-button",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.PrimaryButton",
		Title:     "主操作强调按钮",
		Summary:   "使用当前主题强调色填充的高亮按钮，每个对话区或工具栏建议只保留一个主操作。",
		Signature: `ui.PrimaryButton("保存设置").OnClick(func() { ... })`,
		Keywords:  []string{"primary", "button", "cta", "主按钮", "强调按钮"},
		Render: func() {
			c := ui.Current()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.PrimaryButton("立即执行").Key("btn-pri").OnClick(func() {
					c.Toast("触发 PrimaryButton 点击")
				})
				ui.PrimaryButton("不可用").Key("btn-pri-dis").Disabled(true)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-split-button",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.SplitButton / ui.PrimarySplitButton",
		Title:     "分裂按钮（主操作 + 下拉箭头）",
		Summary:   "由 Button（主按钮）和 Arrow（下拉箭头）两部分组成，适合“一键默认操作 + 更多选项”。",
		Signature: `sb := ui.SplitButton("导出"); sb.Button.OnClick(...); sb.Arrow.PopoverMenuButton(func(m *ui.Menu) { ... })`,
		Keywords:  []string{"splitbutton", "dropdown", "arrow", "分裂按钮", "下拉菜单"},
		Render: func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
					sb := ui.SplitButton("分享")
					sb.Button.Key("sb-std").OnClick(func() {
						g.splitCount++
						g.splitLastAct.Set(fmt.Sprintf("主按钮分享 #%d", g.splitCount))
					})
					sb.Arrow.PopoverMenuButton(func(m *ui.Menu) {
						m.Item("复制链接").OnClick(func() { g.splitLastAct.Set("复制链接") })
						m.Item("生成二维码").OnClick(func() { g.splitLastAct.Set("生成二维码") })
					})

					psb := ui.PrimarySplitButton("发布")
					psb.Button.Key("sb-pri").OnClick(func() {
						g.splitLastAct.Set("直接发布")
					})
					psb.Arrow.PopoverMenuButton(func(m *ui.Menu) {
						m.Item("保存为草稿").OnClick(func() { g.splitLastAct.Set("保存为草稿") })
						m.Item("定时发布...").OnClick(func() { g.splitLastAct.Set("定时发布") })
					})
				})
				ui.Text(func() string { return "最近操作: " + g.splitLastAct.Get() }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-menu-button",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.MenuButton / ui.PopoverMenuButton",
		Title:     "下拉菜单按钮",
		Summary:   "MenuButton 跟随全局 MenuPresentation（系统或自绘）；PopoverMenuButton 始终以窗口内浮层绘制，支持子菜单与勾选。",
		Signature: `ui.MenuButton("操作", func(m *ui.Menu) { m.Item("导出").OnClick(...) })`,
		Keywords:  []string{"menubutton", "popovermenubutton", "menu", "submenu", "菜单按钮", "子菜单"},
		Render: func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					ui.MenuButton("MenuButton ▾", func(m *ui.Menu) {
						m.Item("新建项目").Shortcut(ui.Cmd, ui.KeyN).OnClick(func() {
							g.menuLastAct.Set("新建项目")
						})
						m.Submenu("导出格式", func(sub *ui.Menu) {
							sub.Item("JSON").OnClick(func() { g.menuLastAct.Set("导出 JSON") })
							sub.Item("Markdown").OnClick(func() { g.menuLastAct.Set("导出 Markdown") })
						})
						m.Separator()
						m.Item("删除").Danger().OnClick(func() {
							g.menuLastAct.Set("危险删除")
						})
					}).Key("demo-menubtn")

					ui.PopoverMenuButton("PopoverMenuButton ▾", func(m *ui.Menu) {
						m.Item("按名称排序").Checked(g.popoverAct.Peek() == "按名称排序").OnClick(func() {
							g.popoverAct.Set("按名称排序")
						})
						m.Item("按时间排序").Checked(g.popoverAct.Peek() == "按时间排序").OnClick(func() {
							g.popoverAct.Set("按时间排序")
						})
					}).Key("demo-popmenubtn")
				})
				ui.Text(func() string {
					return fmt.Sprintf("菜单选择: %s / 浮层菜单: %s", g.menuLastAct.Get(), g.popoverAct.Get())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-toggle-group",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.Toggle / ui.ToggleGroup",
		Title:     "双态切换按钮与分组",
		Summary:   "Toggle 绑定 *ui.Signal[bool] 表示按下/未按下状态；ToggleGroup 将多个切换按钮紧贴组合成排。",
		Signature: `ui.Toggle(onSig, "置顶") / ui.ToggleGroup(func() { ui.Toggle(...) })`,
		Keywords:  []string{"toggle", "togglegroup", "切换按钮", "工具组"},
		Render: func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Toggle(g.toggleOn, "固定窗口").Key("demo-toggle")
				ui.ToggleGroup(func() {
					ui.Toggle(g.fmtBold, "B").Key("tg-b")
					ui.Toggle(g.fmtItalic, "I").Key("tg-i")
					ui.Toggle(g.fmtUnderline, "U").Key("tg-u")
				}).Key("demo-tgroup")
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-toolbar",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.Toolbar",
		Title:     "工具栏容器",
		Summary:   "内置统一圆角/边框/间距的顶部工具条容器，支持自动分隔线、切换组与搜索框组合。",
		Signature: `ui.Toolbar(func() { ui.Button(...); ui.Spacer(); ui.SearchField(...) })`,
		Keywords:  []string{"toolbar", "工具栏"},
		Wide:      true,
		Render: func() {
			c := ui.Current()
			ui.Toolbar(func() {
				ui.Button("新建").Key("tb-new").OnClick(func() {
					c.Toast("工具栏：新建")
				})
				ui.Toggle(g.fmtBold, "加粗").Key("tb-bold")
				ui.Dynamic(func() {
					cur := g.toolbarFilter.Get()
					ui.PopoverMenuButton("筛选: "+cur, func(m *ui.Menu) {
						for _, opt := range []string{"全部", "进行中", "已完成"} {
							opt := opt
							m.Item(opt).Checked(cur == opt).OnClick(func() {
								g.toolbarFilter.Set(opt)
							})
						}
					}).Key("tb-filter")
				})

				ui.Spacer()
				ui.SearchField(g.searchDemo).Placeholder("工具栏搜索...").Key("tb-search").Style(s.Width(160))
			}).Key("demo-toolbar").
				Style(s.Width(s.Fill))
		},
	})
}
