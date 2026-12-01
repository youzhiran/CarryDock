package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"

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
		Summary:   "最基础的矩形容器，支持链式配置 Padding、Radius、Background、Border、Shadow 与对齐方式。",
		Signature: `ui.Box(c).Size(120, 48).Radius(8).Background(t.Accent).Center().Children(...)`,
		Keywords:  []string{"container", "div", "card", "容器", "盒子", "阴影", "圆角"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(96, 44).Radius(8).Background(t.Accent).Center().Children(func() {
					ui.Text(c, "纯色圆角").FontSize(12).TextColor(t.AccentText)
				})
				ui.Box(c).Size(110, 44).Radius(10).Background(t.Surface).Border(1, t.Border).
					Shadow(0, 3, 8, 0, ui.RGBA(0, 0, 0, 0.14)).Center().Children(func() {
					ui.Text(c, "边框 + 阴影").FontSize(12)
				})
				ui.Box(c).Size(120, 44).Radius(8).LinearGradient(ui.LinearGradient{
					Angle: 45,
					From:  ui.Hex("#3b82f6"),
					To:    ui.Hex("#8b5cf6"),
				}).Center().Children(func() {
					ui.Text(c, "线性渐变").FontSize(12).TextColor(ui.RGB(255, 255, 255))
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
		Summary:   "基于 Flexbox 的水平行与垂直列布局，支持 Gap、Wrap、Justify、AlignItems 与 Grow 弹性分配。",
		Signature: `ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() { ... })`,
		Keywords:  []string{"flex", "row", "column", "布局", "行", "列", "换行"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(6).FillWidth().Children(func() {
					ui.Box(c).Height(28).Width(64).Radius(6).Background(t.Accent.Alpha(0.2)).Center().Children(func() {
						ui.Text(c, "固定 64").FontSize(11)
					})
					ui.Box(c).Height(28).Grow(1).Radius(6).Background(t.Accent.Alpha(0.35)).Center().Children(func() {
						ui.Text(c, "Grow(1)").FontSize(11)
					})
					ui.Box(c).Height(28).Grow(2).Radius(6).Background(t.Accent.Alpha(0.5)).Center().Children(func() {
						ui.Text(c, "Grow(2)").FontSize(11)
					})
				})
				ui.Row(c).Gap(6).Wrap().Children(func() {
					for i := range 5 {
						ui.Box(c.Key(i)).Padding(4, 10).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
							ui.Textf(c, "Wrap 标签 %d", i+1).FontSize(11)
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
		Name:      "ui.Grid",
		Title:     "二维网格布局",
		Summary:   "支持 ColumnTracks(ui.Fixed, ui.Fr, ui.FitContent) 与 RowSpan/ColumnSpan 跨格排版。",
		Signature: `ui.Grid(c).ColumnTracks(ui.Fixed(72), ui.Fr(1), ui.Fr(2)).Gap(6).Children(...)`,
		Keywords:  []string{"grid", "track", "fr", "fixed", "网格", "二维布局"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Grid(c).ColumnTracks(ui.Fixed(74), ui.Fr(1), ui.Fr(1.5)).Gap(6).FillWidth().Children(func() {
				cell := func(label string, col ui.Color) ui.Element {
					e := ui.Box(c).Padding(6, 8).Radius(6).Background(col).Center()
					e.Children(func() { ui.Text(c, label).FontSize(11) })
					return e
				}
				cell("74px 固定", t.Accent.Alpha(0.18))
				cell("1fr", t.Accent.Alpha(0.28))
				cell("1.5fr", t.Accent.Alpha(0.38))
				cell("跨 2 列", t.Surface).Border(1, t.Border).ColumnSpan(2)
				cell("末格", t.Surface).Border(1, t.Border)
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
		Signature: `ui.Spacer(c) / ui.Divider(c)`,
		Keywords:  []string{"spacer", "divider", "分隔线", "占位", "弹簧"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Text(c, "左侧文本").FontSize(12)
					ui.Spacer(c)
					ui.Badge(c, "被 Spacer 推到右侧")
				})
				ui.Divider(c)
				ui.Row(c).Height(26).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "模块 A").FontSize(12).TextColor(t.TextMuted)
					ui.Divider(c)
					ui.Text(c, "模块 B").FontSize(12).TextColor(t.TextMuted)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-scroll",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Scroll",
		Title:     "垂直滚动容器",
		Summary:   "带原生惯性滚动与滚动条的垂直滚动区，可配合 ScrollState 记录/控制滚动位置。",
		Signature: `ui.Scroll(c).Height(110).FillWidth().Children(func() { ... })`,
		Keywords:  []string{"scroll", "vertical", "滚动", "竖向"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Scroll(c.Key("demo-vscroll")).Height(110).FillWidth().Radius(6).Border(1, t.Border).Children(func() {
				ui.Column(c).Padding(8).Gap(4).Children(func() {
					for i := range 12 {
						ui.Textf(c.Key(i), "垂直滚动列表第 %d 行（滚轮或拖动滚动条）", i+1).FontSize(12)
					}
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-scroll-hb",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.ScrollHorizontal / ui.ScrollBoth",
		Title:     "水平与双向滚动容器",
		Summary:   "ScrollHorizontal 仅允许横向滚动（常用于标签条/画廊）；ScrollBoth 支持横纵双向平移。",
		Signature: `ui.ScrollHorizontal(c).Height(64) / ui.ScrollBoth(c).Height(96)`,
		Keywords:  []string{"scrollhorizontal", "scrollboth", "横向滚动", "双向滚动"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.ScrollHorizontal(c.Key("demo-hscroll")).Height(52).FillWidth().Gap(6).Children(func() {
					for i := range 10 {
						ui.Box(c.Key(i)).Size(78, 42).Shrink(0).Radius(6).Background(t.Surface).Border(1, t.Border).Center().Children(func() {
							ui.Textf(c, "横向 #%d", i+1).FontSize(11)
						})
					}
				})
				ui.ScrollBoth(c.Key("demo-bscroll")).Height(88).FillWidth().Radius(6).Border(1, t.Border).Children(func() {
					ui.Column(c).Padding(8).Gap(4).Width(560).Children(func() {
						for r := range 6 {
							ui.Textf(c.Key(r), "双向滚动第 %d 行 —————————————————————— 向右查看更多宽表格/画布内容 #%d", r+1, r+1).
								FontSize(11).NoWrap()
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
		Summary:   "提供可拖动分割条的左右分栏布局；Split 按像素绑定，SplitPercent 按比例 (0..1) 绑定。",
		Signature: `ui.Split(c, &px, firstFn, secondFn) / ui.SplitPercent(c, &pct, firstFn, secondFn)`,
		Keywords:  []string{"split", "pane", "divider", "分栏", "拖拽分割"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Split(c.Key("demo-split-px"), &g.splitPx, func() {
					ui.Box(c).Fill().Padding(6).Background(t.Accent.Alpha(0.1)).Center().Children(func() {
						ui.Textf(c, "像素分栏 %.0fpx", g.splitPx).FontSize(11)
					})
				}, func() {
					ui.Box(c).Fill().Padding(6).Background(t.Surface).Center().Children(func() {
						ui.Text(c, "拖动中间分割线").FontSize(11).TextColor(t.TextMuted)
					})
				}).Height(54).FillWidth().Radius(6).Border(1, t.Border)

				ui.SplitPercent(c.Key("demo-split-pct"), &g.splitPct, func() {
					ui.Box(c).Fill().Padding(6).Background(t.Surface).Center().Children(func() {
						ui.Textf(c, "比例 %.0f%%", g.splitPct*100).FontSize(11)
					})
				}, func() {
					ui.Box(c).Fill().Padding(6).Background(t.Accent.Alpha(0.1)).Center().Children(func() {
						ui.Textf(c, "右侧 %.0f%%", (1-g.splitPct)*100).FontSize(11)
					})
				}).Height(54).FillWidth().Radius(6).Border(1, t.Border)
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
		Signature: `ui.SplitVertical(c, &px, topFn, bottomFn)`,
		Keywords:  []string{"splitvertical", "垂直分栏", "上下分栏"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.SplitVertical(c.Key("demo-split-v"), &g.splitVertPx, func() {
				ui.Box(c).Fill().Background(t.Surface).Center().Children(func() {
					ui.Textf(c, "上栏高度: %.0fpx（拖动中线调整）", g.splitVertPx).FontSize(11)
				})
			}, func() {
				ui.Box(c).Fill().Background(t.Accent.Alpha(0.08)).Center().Children(func() {
					ui.Text(c, "下栏内容区").FontSize(11).TextColor(t.TextMuted)
				})
			}).Height(130).FillWidth().Radius(6).Border(1, t.Border)
		},
	})

	g.addItem(componentItem{
		ID:        "ui-themed",
		Category:  "layout",
		Package:   "ui",
		Name:      "ui.Themed",
		Title:     "局部主题隔离容器",
		Summary:   "为子树单独切换明暗主题或强调色，不影响外部窗口主题。",
		Signature: `ui.Themed(c, ui.DarkTheme().WithAccent(ui.Hex("#10b981"))).Children(...)`,
		Keywords:  []string{"themed", "theme", "dark", "accent", "局部主题"},
		Render: func(c *ui.Context) {
			altTheme := ui.DarkTheme().WithAccent(ui.Hex("#10b981"))
			if c.Theme().Dark {
				altTheme = ui.LightTheme().WithAccent(ui.Hex("#e11d48"))
			}
			ui.Themed(c, altTheme).Padding(12).Radius(8).FillWidth().Children(func() {
				t := altTheme
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "反转明暗 + 独立强调色子树").FontSize(12).TextColor(t.Text).Grow(1)
					ui.PrimaryButton(c.Key("themed-btn"), "局部主按钮")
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
		Summary:   "默认自动换行文本，支持 FontSize、Bold、Weight、TextColor、NoWrap 与 SingleLine 省略号截断。",
		Signature: `ui.Text(c, "内容").FontSize(14).Bold() / ui.Textf(c, "计数: %d", n)`,
		Keywords:  []string{"text", "label", "typography", "文本", "字号", "字体"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(4).FillWidth().Children(func() {
				ui.Text(c, "标题文本 18px Bold").FontSize(18).Bold()
				ui.Textf(c, "格式化文本 Textf：当前主题模式 dark=%v", t.Dark).FontSize(13).TextColor(t.TextMuted)
				ui.Text(c, "这是一段非常长的单行截断文本示例，用于演示 SingleLine() 配合固定宽度时末尾显示省略号的效果。").
					FontSize(12).SingleLine().MaxWidth(320)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-richtext-span",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.RichText",
		Title:     "多样式 Span 富文本",
		Summary:   "在一个段落内混排不同颜色、字重、斜体、下划线、波浪线与高亮底色的 ui.Span。",
		Signature: `ui.RichText(c, ui.Span{Text: "粗体", Weight: 700}, ui.Span{Text: "波浪线", WavyUnderline: true})`,
		Keywords:  []string{"richtext", "span", "underline", "富文本", "混排", "高亮"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.RichText(c,
				ui.Span{Text: "普通文本 + "},
				ui.Span{Text: "加粗强调", Weight: 700, Color: t.Accent},
				ui.Span{Text: " + "},
				ui.Span{Text: "斜体", Italic: true},
				ui.Span{Text: " + "},
				ui.Span{Text: "高亮底色", Background: ui.RGBA(250, 204, 21, 0.35)},
				ui.Span{Text: " + "},
				ui.Span{Text: "波浪错误线", WavyUnderline: true, Color: ui.Hex("#ef4444")},
				ui.Span{Text: " + "},
				ui.Span{Text: "删除线", Strikethrough: true, Color: t.TextMuted},
			)
		},
	})

	g.addItem(componentItem{
		ID:        "ui-editable-text",
		Category:  "display",
		Package:   "ui",
		Name:      "ui.EditableText",
		Title:     "就地可编辑文本",
		Summary:   "平时显示为普通文本，点击/双击或按 F2 进入行内编辑状态，常用于表格单元格或标题重命名。",
		Signature: `ui.EditableText(c, &textValue)`,
		Keywords:  []string{"editable", "rename", "inline", "行内编辑", "重命名"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.EditableText(c.Key("demo-editable"), &g.editableStr).FontSize(14).Bold()
				ui.Textf(c, "当前值: %q", g.editableStr).FontSize(11).TextColor(t.TextMuted)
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
		Signature: `ui.Link(c, "MyGo", url) / ui.Badge(c, "v0.10") / ui.Avatar(c, "Ada", bmp)`,
		Keywords:  []string{"link", "badge", "avatar", "链接", "徽章", "头像"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Link(c, "github.com/egoist/mygo", "https://github.com/egoist/mygo")
				ui.Badge(c, "v0.10.0")
				ui.Badge(c, "NEW")
				ui.Avatar(c, "Ada Lovelace", nil)
				ui.Avatar(c, "Carry Dock", g.demoBmp)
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
		Signature: `ui.Icon(c, svg).FontSize(22).TextColor(t.Accent) / ui.Image(c, bmp).Size(48, 48).Fit(ui.Contain)`,
		Keywords:  []string{"icon", "svg", "image", "bitmap", "图标", "图片", "位图"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconPuzzle).FontSize(24).TextColor(t.Accent)
				ui.Icon(c, iconStar).FontSize(24).TextColor(ui.Hex("#f59e0b"))
				ui.Icon(c, iconFolder).FontSize(24).TextColor(ui.Hex("#10b981"))
				ui.Image(c, g.demoBmp).Size(44, 44).Radius(8).Fit(ui.Cover)
				ui.Image(c, g.demoBmp).Size(64, 44).Radius(6).Border(1, t.Border).Fit(ui.Contain)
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
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				box := ui.Box(c.Key("demo-draw-box")).Size(180, 76).Radius(8).Border(1, t.Border)
				box.Draw(func(p *ui.Painter, r ui.Rect) {
					if g.demoCanvas != nil {
						g.demoCanvas.Draw(p, func(cp *ui.Painter) {
							cp.Fill(ui.Rect{X: 0, Y: 0, W: 180, H: 76}, t.Accent.Alpha(0.08), 8)
							wave := (&ui.Path{}).MoveTo(10, 52).
								QuadTo(50, 10, 90, 42).
								QuadTo(130, 72, 170, 22)
							cp.StrokePath(wave, 3, t.Accent)
							cp.Fill((&ui.Path{}).Circle(90, 42, 6).Bounds(), ui.Hex("#f59e0b"), 6)
						})
						p.Image(g.demoCanvas.Bitmap(), r, ui.Contain)
					}
				})
				ui.Text(c, "离屏 Canvas + Path 贝塞尔曲线").FontSize(12).TextColor(t.TextMuted)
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
		Signature: `ui.Video(c, player).Size(96, 64).Radius(6)`,
		Keywords:  []string{"video", "gif", "apng", "animation", "视频", "动图"},
		Render: func(c *ui.Context) {
			if g.demoVideo == nil {
				ui.Text(c, "GIF 解码初始化失败").FontSize(12)
				return
			}
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Video(c.Key("demo-gif"), g.demoVideo).Size(96, 64).Radius(6)
				label := "暂停动画"
				if !g.demoVideo.Playing() {
					label = "继续播放"
				}
				if ui.Button(c.Key("btn-gif-toggle"), label).Clicked() {
					if g.demoVideo.Playing() {
						g.demoVideo.Pause()
					} else {
						g.demoVideo.Play()
					}
				}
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
		Signature: `ui.NativeView(c, platformView).Fill() / ui.WebView(c, webView).Height(240)`,
		Keywords:  []string{"nativeview", "webview", "platformview", "嵌入", "网页"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(4).Padding(8).Radius(6).Background(t.Surface).Border(1, t.Border).FillWidth().Children(func() {
				ui.Text(c, "容器宿主占位说明").FontSize(12).Bold()
				ui.Text(c, "ui.NativeView(c, v) 嵌入原生视图句柄；ui.WebView(c, win.NewWebView(...)) 嵌入网页内容（当前调试器以 -tags mygo_nowebview 构建以保持纯 Go 零 WebView 依赖）。").
					FontSize(11).TextColor(t.TextMuted)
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
		Summary:   "最常用的普通操作按钮，通过 .Clicked() 检测点击，支持 .Disabled(true) 禁用。",
		Signature: `if ui.Button(c, "点击我").Clicked() { ... }`,
		Keywords:  []string{"button", "click", "按钮", "点击"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if ui.Button(c.Key("btn-std"), fmt.Sprintf("点击计数: %d", g.btnClicks)).Clicked() {
					g.btnClicks++
				}
				ui.Button(c.Key("btn-dis"), "禁用状态").Disabled(true)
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
		Signature: `if ui.PrimaryButton(c, "保存设置").Clicked() { ... }`,
		Keywords:  []string{"primary", "button", "cta", "主按钮", "强调按钮"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.PrimaryButton(c.Key("btn-pri"), "立即执行").Clicked() {
					c.Toast("触发 PrimaryButton 点击")
				}
				ui.PrimaryButton(c.Key("btn-pri-dis"), "不可用").Disabled(true)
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
		Signature: `sb := ui.SplitButton(c, "导出"); sb.Arrow.PopoverMenuButton(func(m *ui.Menu) { ... })`,
		Keywords:  []string{"splitbutton", "dropdown", "arrow", "分裂按钮", "下拉菜单"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
					sb := ui.SplitButton(c.Key("sb-std"), "分享")
					if sb.Button.Clicked() {
						g.splitCount++
						g.splitLastAct = fmt.Sprintf("主按钮分享 #%d", g.splitCount)
					}
					sb.Arrow.PopoverMenuButton(func(m *ui.Menu) {
						if m.Item("复制链接").Chosen() {
							g.splitLastAct = "复制链接"
						}
						if m.Item("生成二维码").Chosen() {
							g.splitLastAct = "生成二维码"
						}
					})

					psb := ui.PrimarySplitButton(c.Key("sb-pri"), "发布")
					if psb.Button.Clicked() {
						g.splitLastAct = "直接发布"
					}
					psb.Arrow.PopoverMenuButton(func(m *ui.Menu) {
						if m.Item("保存为草稿").Chosen() {
							g.splitLastAct = "保存为草稿"
						}
						if m.Item("定时发布...").Chosen() {
							g.splitLastAct = "定时发布"
						}
					})
				})
				ui.Textf(c, "最近操作: %s", g.splitLastAct).FontSize(11).TextColor(t.TextMuted)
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
		Signature: `ui.MenuButton(c, "操作", func(m *ui.Menu) { m.Item("导出").Chosen() })`,
		Keywords:  []string{"menubutton", "popovermenubutton", "menu", "submenu", "菜单按钮", "子菜单"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					ui.MenuButton(c.Key("demo-menubtn"), "MenuButton ▾", func(m *ui.Menu) {
						if m.Item("新建项目").Shortcut(ui.Cmd, ui.KeyN).Chosen() {
							g.menuLastAct = "新建项目"
						}
						m.Submenu("导出格式", func(sub *ui.Menu) {
							if sub.Item("JSON").Chosen() {
								g.menuLastAct = "导出 JSON"
							}
							if sub.Item("Markdown").Chosen() {
								g.menuLastAct = "导出 Markdown"
							}
						})
						m.Separator()
						if m.Item("删除").Danger().Chosen() {
							g.menuLastAct = "危险删除"
						}
					})

					ui.PopoverMenuButton(c.Key("demo-popmenubtn"), "PopoverMenuButton ▾", func(m *ui.Menu) {
						if m.Item("按名称排序").Checked(g.popoverAct == "按名称排序").Chosen() {
							g.popoverAct = "按名称排序"
						}
						if m.Item("按时间排序").Checked(g.popoverAct == "按时间排序").Chosen() {
							g.popoverAct = "按时间排序"
						}
					})
				})
				ui.Textf(c, "菜单选择: %s / 浮层菜单: %s", g.menuLastAct, g.popoverAct).FontSize(11).TextColor(t.TextMuted)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-toggle-group",
		Category:  "buttons",
		Package:   "ui",
		Name:      "ui.Toggle / ui.ToggleGroup",
		Title:     "双态切换按钮与分组",
		Summary:   "Toggle 绑定 *bool 表示按下/未按下状态；ToggleGroup 将多个切换按钮紧贴组合成排。",
		Signature: `ui.Toggle(c, &on, "置顶") / ui.ToggleGroup(c, func() { ui.Toggle(...) })`,
		Keywords:  []string{"toggle", "togglegroup", "切换按钮", "工具组"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Toggle(c.Key("demo-toggle"), &g.toggleOn, "固定窗口")
				ui.ToggleGroup(c.Key("demo-tgroup"), func() {
					ui.Toggle(c.Key("tg-b"), &g.fmtBold, "B")
					ui.Toggle(c.Key("tg-i"), &g.fmtItalic, "I")
					ui.Toggle(c.Key("tg-u"), &g.fmtUnderline, "U")
				})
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
		Signature: `ui.Toolbar(c, func() { ui.Button(...); ui.Spacer(c); ui.SearchField(...) })`,
		Keywords:  []string{"toolbar", "工具栏"},
		Wide:      true,
		Render: func(c *ui.Context) {
			ui.Toolbar(c.Key("demo-toolbar"), func() {
				if ui.Button(c.Key("tb-new"), "新建").Clicked() {
					c.Toast("工具栏：新建")
				}
				ui.Toggle(c.Key("tb-bold"), &g.fmtBold, "加粗")
				ui.PopoverMenuButton(c.Key("tb-filter"), "筛选: "+g.toolbarFilter, func(m *ui.Menu) {
					for _, opt := range []string{"全部", "进行中", "已完成"} {
						opt := opt
						if m.Item(opt).Checked(g.toolbarFilter == opt).Chosen() {
							g.toolbarFilter = opt
						}
					}
				})
				ui.Spacer(c)
				ui.SearchField(c.Key("tb-search"), &g.searchDemo).Placeholder("工具栏搜索...").Width(160)
			}).FillWidth()
		},
	})
}
