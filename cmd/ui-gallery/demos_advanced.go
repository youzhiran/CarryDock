package main

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/egoist/mygo/ui/richtext"
)

const sampleMarkdownDoc = `### MyGo Markdown 渲染器
支持 **CommonMark** 与 *GitHub Flavored Markdown*（表格、任务列表、代码块与流式渐现）：

- [x] 增量解析：仅重解析当前流式追加块
- [ ] 支持多代码块高亮与跨块文本选中复制

| 组件包 | 核心入口 | 用途 |
|---|---|---|
| ui/markdown | markdown.View / Stream | 静态与 AI 流式回复 |
| ui/editor | editor.View / DiffView | 代码编辑与差异对比 |
`

const sampleEditorOrig = `package main

import "fmt"

func greet(name string) string {
	return fmt.Sprintf("Hello, %s!", name)
}
`

const sampleEditorNew = `package main

import "fmt"

// greet 返回带版本号的问候语。
func greet(name string) string {
	if name == "" {
		name = "MyGo"
	}
	return fmt.Sprintf("Hello, %s (v0.10.0)!", name)
}
`

func (g *galleryApp) initRichDemos() {
	g.mdText = sampleMarkdownDoc
	g.mdOpts = markdown.Options{
		Reveal: &markdown.Reveal{Unit: markdown.ByWord},
	}

	g.richDoc = richtext.NewDocument(richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 2}, Runs: []richtext.Run{{Text: "富文本笔记示例"}}},
		richtext.Paragraph{Runs: []richtext.Run{
			{Text: "支持 "},
			{Text: "粗体", Attributes: richtext.Attributes{Weight: 700}},
			{Text: "、"},
			{Text: "斜体", Attributes: richtext.Attributes{Italic: true}},
			{Text: " 与 "},
			{Text: "行内代码", Attributes: richtext.Attributes{Code: true}},
			{Text: "，以及任务列表与撤销重做。"},
		}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks, Checked: true}, Runs: []richtext.Run{{Text: "尝试选中文字并点击上方工具栏格式化"}}},
	))

	lang := editor.LanguageForText("demo.go", sampleEditorNew)
	g.codeOrig = editor.NewBuffer(sampleEditorOrig)
	g.codeOrig.SetLanguage(lang)
	buf := editor.NewBuffer(sampleEditorNew)
	buf.SetLanguage(lang)
	g.codeEdit = &editor.State{
		Buffer:     buf,
		DiffBase:   g.codeOrig,
		WrapGuides: []int{80},
	}
	g.codeDiff = &editor.DiffState{
		Old:           g.codeOrig,
		New:           buf,
		Editable:      true,
		HunkActions:   true,
		LineSelection: true,
	}
}

func (g *galleryApp) startMarkdownStream() {
	g.mdStreamSeq++
	seq := g.mdStreamSeq
	g.mdText = ""
	g.mdStreaming = true
	if g.win == nil {
		g.mdText = sampleMarkdownDoc
		g.mdStreaming = false
		return
	}
	go func() {
		src := sampleMarkdownDoc
		for i := 0; i < len(src); {
			n := min(len(src)-i, 6)
			for n < len(src)-i && src[i+n]&0xC0 == 0x80 {
				n++
			}
			i += n
			part := src[:i]
			time.Sleep(24 * time.Millisecond)
			g.win.Update(func() {
				if g.mdStreamSeq == seq {
					g.mdText = part
				}
			})
		}
		g.win.Update(func() {
			if g.mdStreamSeq == seq {
				g.mdStreaming = false
			}
		})
	}()
}

func (g *galleryApp) registerRichDemos() {
	g.addItem(componentItem{
		ID:        "ui-chart",
		Category:  "rich",
		Package:   "ui/chart",
		Name:      "chart.Plot / chart.Rect / chart.Sector",
		Title:     "数据图表原语套件",
		Summary:   "提供比例尺 (NewLinear/Band/Log/SymLog)、坐标轴 (Axes) 与图元标记 (Rect/Point/Line/Area/Sector)，与主题无缝融合。",
		Signature: `chart.Plot(c, chart.Axes{Left: yt, Bottom: xt}, func(area ui.Element) { chart.Rect(...) })`,
		Keywords:  []string{"chart", "plot", "bar", "pie", "donut", "line", "图表", "柱状图", "饼图"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			months := []string{"1月", "2月", "3月", "4月", "5月", "6月"}
			colors := []ui.Color{ui.Hex("#3b82f6"), ui.Hex("#10b981"), ui.Hex("#f59e0b"), ui.Hex("#ec4899")}

			ui.Row(c).Gap(16).Wrap().AlignItems(ui.Start).FillWidth().Children(func() {
				// 柱状图
				ui.Column(c).Basis(380).Grow(1).Gap(8).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						msg := "点击柱形可选中月份"
						if g.chartMonth >= 0 && g.chartMonth < len(g.chartSales) {
							msg = fmt.Sprintf("%s 数值: %.1f", months[g.chartMonth], g.chartSales[g.chartMonth])
						}
						ui.Text(c, msg).FontSize(12).TextColor(t.TextMuted).Grow(1)
						if ui.Button(c.Key("chart-shuffle"), "随机刷新").Padding(3, 8).FontSize(11).Clicked() {
							for i := range g.chartSales {
								g.chartSales[i] = 20 + 80*rand.Float64()
							}
						}
					})
					x := chart.NewBand(months...).Padding(0.3, 0.1)
					_, hi := chart.Extent(g.chartSales...)
					y := chart.NewLinear(0, max(hi, 10)).Nice(4)
					yt := y.Ticks(4)
					chart.Plot(c, chart.Axes{
						Left:   yt,
						Bottom: x.Ticks(),
						Label: func(_ chart.Side, tick chart.Tick) {
							ui.Text(c, tick.Label).NoWrap().FontSize(10).TextColor(t.TextMuted)
						},
					}, func(area ui.Element) {
						area.Draw(func(p *ui.Painter, r ui.Rect) {
							for _, tick := range yt {
								p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, t.Border)
							}
						})
						for i, v := range g.chartSales {
							bar := chart.Rect(c.Key(i), x.Band(i), y.Span(0, v)).Radius(3).Background(t.Accent).
								Tooltip(fmt.Sprintf("%s: %.1f", months[i], v)).Cursor(ui.CursorPointer)
							if g.chartMonth >= 0 && g.chartMonth != i {
								bar.Background(t.Accent.Alpha(0.35))
							}
							if bar.Clicked() {
								if g.chartMonth == i {
									g.chartMonth = -1
								} else {
									g.chartMonth = i
								}
							}
						}
					}).Height(160).GapX(6).GapY(4).FillWidth()
				})

				// 环形图
				ui.Column(c).Width(240).Gap(8).Center().Children(func() {
					shares := []float64{45, 28, 17, 10}
					names := []string{"Windows", "macOS", "Linux", "Web"}
					slices := chart.Pie(shares, 0.03)
					const sz, inner, outer = 136, 40, 64
					ring := ui.Box(c.Key("donut-ring")).Size(sz, sz)
					hover := -1
					if px, py, over := ring.PointerPosition(); over {
						if idx, ok := chart.SliceAt(slices, px-sz/2, py-sz/2, inner, outer); ok {
							hover = idx
						}
					}
					ring.Draw(func(p *ui.Painter, r ui.Rect) {
						for i, s := range slices {
							out := float32(outer - 3)
							if i == hover {
								out = outer
							}
							p.FillPath(chart.Sector(r.X+sz/2, r.Y+sz/2, inner, out, s), colors[i])
						}
					})
					ring.Children(func() {
						ui.Column(c).Fill().Center().Children(func() {
							if hover >= 0 {
								ui.Textf(c, "%.0f%%", shares[hover]).FontSize(18).Bold()
								ui.Text(c, names[hover]).FontSize(10).TextColor(t.TextMuted)
							} else {
								ui.Text(c, "100%").FontSize(16).Bold()
								ui.Text(c, "平台占比").FontSize(10).TextColor(t.TextMuted)
							}
						})
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-markdown",
		Category:  "rich",
		Package:   "ui/markdown",
		Name:      "markdown.View / markdown.Stream",
		Title:     "GFM Markdown 与流式输出渲染",
		Summary:   "支持增量块级解析与 AI 打字机流式淡入 (ByWord/ByCharacter)，支持跨块选择与右键复制源码。",
		Signature: `markdown.View(c, text, &opts) / markdown.Stream(c, text, &opts)`,
		Keywords:  []string{"markdown", "stream", "gfm", "流式渲染", "文档"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.PrimaryButton(c.Key("md-stream-btn"), "模拟流式输出").Padding(4, 10).Clicked() {
						g.startMarkdownStream()
					}
					if g.mdStreaming {
						ui.Badge(c, "流式输出中...")
					}
				})
				ui.Box(c).Padding(12).Radius(6).Background(t.Surface).Border(1, t.Border).FillWidth().Children(func() {
					if g.mdStreaming {
						markdown.Stream(c.Key("demo-md-stream"), g.mdText, &g.mdOpts)
					} else {
						markdown.View(c.Key("demo-md-view"), g.mdText, &g.mdOpts)
					}
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-richtext-editor",
		Category:  "rich",
		Package:   "ui/richtext",
		Name:      "richtext.Editor",
		Title:     "富文本编辑器",
		Summary:   "内置块级/行内格式、Markdown 快捷输入 (# / **)、任务复选框、列表缩进与完整撤销重做栈。",
		Signature: `richtext.Editor(c, doc, richtext.EditorOptions{Label: "正文"}).Height(240)`,
		Keywords:  []string{"richtext", "editor", "document", "富文本编辑器"},
		Wide:      true,
		Render: func(c *ui.Context) {
			doc := g.richDoc
			f := doc.Formatting()
			t := c.Theme()
			fmtBtn := func(key, label string, active bool, fn func()) {
				b := ui.Button(c.Key(key), label).KeepFocus().Padding(3, 8).FontSize(12)
				if active {
					b.Background(t.Accent.Alpha(0.2))
				}
				if b.Clicked() {
					fn()
				}
			}
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
					fmtBtn("rt-b", "B", f.Bold == richtext.FormatOn, doc.ToggleBold)
					fmtBtn("rt-i", "I", f.Italic == richtext.FormatOn, doc.ToggleItalic)
					fmtBtn("rt-u", "U", f.Underline == richtext.FormatOn, doc.ToggleUnderline)
					fmtBtn("rt-c", "</>", f.Code == richtext.FormatOn, doc.ToggleCode)
					fmtBtn("rt-t", "☑ 任务", f.Paragraph.List == richtext.Tasks, func() { doc.ToggleList(richtext.Tasks) })
					if ui.Button(c.Key("rt-undo"), "撤销").KeepFocus().Padding(3, 8).FontSize(12).Disabled(!doc.CanUndo()).Clicked() {
						doc.Undo()
					}
					if ui.Button(c.Key("rt-redo"), "重做").KeepFocus().Padding(3, 8).FontSize(12).Disabled(!doc.CanRedo()).Clicked() {
						doc.Redo()
					}
				})
				richtext.Editor(c.Key("demo-richtext"), doc, richtext.EditorOptions{Label: "富文本编辑区"}).Height(210).FillWidth()
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-code-editor",
		Category:  "rich",
		Package:   "ui/editor",
		Name:      "editor.View / editor.DiffView",
		Title:     "代码编辑器与 Diff 差异对比视图",
		Summary:   "editor.View 支持语法高亮、行号、软换行与多光标；editor.DiffView 支持并排 (Split) 或统一 (Unified) 对比且可直接编辑。",
		Signature: `editor.View(c, state).Height(220) / editor.DiffView(c, diffState).Height(220)`,
		Keywords:  []string{"editor", "code", "diff", "diffview", "代码编辑器", "对比"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			g.codeEdit.SoftWrap = g.codeSoftWrap
			g.codeDiff.Wrap = g.codeSoftWrap
			g.codeDiff.Layout = editor.DiffLayout(g.codeDiffSplit)

			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Switch(c.Key("ed-wrap"), &g.codeSoftWrap).Label("软换行")
					ui.Segmented(c.Key("ed-diff-mode"), &g.codeDiffSplit, "并排对比 (Split)", "统一对比 (Unified)")
					pos := g.codeEdit.CursorPos()
					ui.Textf(c, "光标: Ln %d, Col %d", pos.Line+1, pos.Col+1).FontSize(11).TextColor(t.TextMuted)
				})
				editor.View(c.Key("demo-code-view"), g.codeEdit).Height(190).FillWidth().Radius(6).Border(1, t.Border)
				editor.DiffView(c.Key("demo-diff-view"), g.codeDiff).Height(190).FillWidth().Radius(6).Border(1, t.Border)
			})
		},
	})
}

func (g *galleryApp) registerMobileDemos() {
	g.addItem(componentItem{
		ID:        "mobile-bars",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.TopBar / mobile.BottomBar",
		Title:     "移动端顶栏与底栏",
		Summary:   "自动随 mobile.SetLook 切换 iOS (Cupertino) 与 Android (Material) 风格，BottomBar 支持数字徽标。",
		Signature: `mobile.TopBar(c, mobile.TopBarOptions{Title: "标题"}) / mobile.BottomBar(c, &tab, btns...)`,
		Keywords:  []string{"mobile", "topbar", "bottombar", "导航栏", "底栏"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			paintDot := func(p *ui.Painter, r ui.Rect, col ui.Color) {
				p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, col, (r.W-8)/2)
			}
			ui.Column(c).Gap(8).FillWidth().Radius(8).Border(1, t.Border).Background(t.Surface).Children(func() {
				mobile.TopBar(c.Key("mob-topbar"), mobile.TopBarOptions{
					Title: "发现页",
					Trailing: func() {
						if ui.Button(c.Key("mob-top-act"), "操作").Padding(3, 8).FontSize(11).Clicked() {
							c.Toast("点击了 TopBar Trailing")
						}
					},
				})
				ui.Box(c).Padding(12).Center().Children(func() {
					ui.Textf(c, "当前底部 Tab 索引: %d", g.mobileTab).FontSize(12).TextColor(t.TextMuted)
				})
				mobile.BottomBar(c.Key("mob-botbar"), &g.mobileTab,
					mobile.BarButton{Label: "首页", Icon: paintDot},
					mobile.BarButton{Label: "消息", Icon: paintDot, Badge: "3"},
					mobile.BarButton{Label: "我的", Icon: paintDot},
				)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-section-row-switch",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.Section / mobile.ListRow / mobile.Switch",
		Title:     "移动端分组列表行与开关",
		Summary:   "圆角分组列表区块，ListRow 内置主副标题、前置/后置插槽与右向指示箭头；mobile.Switch 适配双平台造型。",
		Signature: `mobile.Section(c, "设置", func() { mobile.ListRow(c, mobile.RowOptions{Title: "Wi-Fi", Trailing: ...}) })`,
		Keywords:  []string{"mobile", "section", "listrow", "switch", "列表行"},
		Render: func(c *ui.Context) {
			mobile.Section(c.Key("mob-sec"), "通用设置", func() {
				mobile.ListRow(c.Key("mob-r1"), mobile.RowOptions{
					Title:    "飞行模式",
					Subtitle: "点击右侧开关体验 Cupertino / Material 差异",
					Trailing: func() { mobile.Switch(c.Key("mob-sw"), &g.mobileSwitch) },
				})
				if mobile.ListRow(c.Key("mob-r2"), mobile.RowOptions{
					Title:      "关于本机",
					Subtitle:   "MyGo v0.10.0",
					Disclosure: true,
				}).Clicked() {
					c.Toast("点击了 ListRow")
				}
			})
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-wheel-pickers",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.Wheel / mobile.DatePicker / mobile.TimePicker",
		Title:     "移动端滚轮与日期时间选择器",
		Summary:   "带 3D 透视滚轮与惯性吸附的选项滚轮、日期滚轮及时间滚轮组件。",
		Signature: `mobile.Wheel(c, &idx, items) / mobile.DatePicker(c, &tm) / mobile.TimePicker(c, &tm)`,
		Keywords:  []string{"mobile", "wheel", "datepicker", "timepicker", "滚轮"},
		Wide:      true,
		Render: func(c *ui.Context) {
			sizes := []string{"XS", "Small", "Medium", "Large", "XL"}
			ui.Row(c).Gap(14).Wrap().AlignItems(ui.Start).FillWidth().Children(func() {
				ui.Column(c).Width(140).Gap(4).Children(func() {
					ui.Textf(c, "Wheel (%s)", sizes[g.mobileWheelIdx]).FontSize(11)
					mobile.Wheel(c.Key("mob-wheel"), &g.mobileWheelIdx, sizes)
				})
				ui.Column(c).Grow(1).Basis(220).Gap(4).Children(func() {
					ui.Textf(c, "DatePicker (%s)", g.mobileDate.Format("2006-01-02")).FontSize(11)
					mobile.DatePicker(c.Key("mob-dp"), &g.mobileDate)
				})
				ui.Column(c).Grow(1).Basis(180).Gap(4).Children(func() {
					ui.Textf(c, "TimePicker (%s)", g.mobileTime.Format("15:04")).FontSize(11)
					mobile.TimePicker(c.Key("mob-tp"), &g.mobileTime)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-pageview-dots",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.PageView / mobile.PageDots",
		Title:     "横向分页视图与指示圆点",
		Summary:   "支持拖拽翻页与弹簧归位的轮播分页器，搭配 PageDots 指示当前页码。",
		Signature: `mobile.PageView(c, &state, n, pageFn).Height(110); mobile.PageDots(c, state.Page, n)`,
		Keywords:  []string{"mobile", "pageview", "pagedots", "carousel", "分页", "轮播"},
		Render: func(c *ui.Context) {
			colors := []ui.Color{ui.Hex("#2563eb"), ui.Hex("#16a34a"), ui.Hex("#d97706"), ui.Hex("#db2777")}
			ui.Column(c).Gap(6).FillWidth().AlignItems(ui.Center).Children(func() {
				mobile.PageView(c.Key("mob-pages"), &g.mobilePages, len(colors), func(i int) {
					ui.Box(c).Fill().Radius(8).Background(colors[i]).Center().Children(func() {
						ui.Textf(c, "第 %d / %d 页（左右拖动切换）", i+1, len(colors)).FontSize(14).Bold().TextColor(ui.RGB(255, 255, 255))
					})
				}).Height(96).FillWidth()
				mobile.PageDots(c.Key("mob-dots"), g.mobilePages.Page, len(colors))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-swiperow",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.SwipeRow",
		Title:     "左右滑动操作行",
		Summary:   "向左右拖拽行内容即可露出置顶、删除等快捷按钮。",
		Signature: `mobile.SwipeRow(c, nil, mobile.SwipeOptions{Leading: ..., Trailing: ...}, contentFn)`,
		Keywords:  []string{"mobile", "swiperow", "swipe", "左滑删除"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				mobile.SwipeRow(c.Key("mob-swipe"), nil, mobile.SwipeOptions{
					Leading: []mobile.SwipeAction{
						{Label: "置顶", OnTap: func() { g.mobileSwipeLog = "触发左侧：置顶" }},
					},
					Trailing: []mobile.SwipeAction{
						{Label: "删除", Destructive: true, OnTap: func() { g.mobileSwipeLog = "触发右侧：删除" }},
					},
				}, func() {
					mobile.ListRow(c.Key("mob-swipe-inner"), mobile.RowOptions{
						Title:    "左右滑动此行试试",
						Subtitle: "左侧“置顶”，右侧“删除”",
					})
				}).Radius(6).Border(1, t.Border)
				if g.mobileSwipeLog != "" {
					ui.Text(c, g.mobileSwipeLog).FontSize(11).TextColor(t.TextMuted)
				}
			})
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-zoomable-fab-ink",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.Zoomable / mobile.FloatingButton / mobile.Ink",
		Title:     "缩放视图、悬浮球与水波纹",
		Summary:   "Zoomable 支持双击/双指缩放与拖拽平移；FloatingButton 为悬浮操作按钮；Ink 为任意元素添加按压水波纹。",
		Signature: `mobile.Zoomable(c, &zoom, opts, fn) / mobile.FloatingButton(c, "新建", iconFn) / mobile.Ink(el)`,
		Keywords:  []string{"mobile", "zoomable", "floatingbutton", "fab", "ink", "ripple", "缩放", "水波纹"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
				ui.Column(c).Gap(4).Grow(1).Basis(200).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Textf(c, "Zoomable (%.1fx)", g.mobileZoom.Scale).FontSize(11).Grow(1)
						if ui.Button(c.Key("mob-zoom-reset"), "重置").Padding(2, 6).FontSize(10).Clicked() {
							g.mobileZoom.Reset()
						}
					})
					mobile.Zoomable(c.Key("mob-zoom"), &g.mobileZoom, mobile.ZoomOptions{}, func() {
						ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
							const n = 6
							cw, ch := r.W/n, r.H/n
							for y := range n {
								for x := range n {
									col := ui.Hex("#dbeafe")
									if (x+y)%2 == 0 {
										col = ui.Hex("#2563eb")
									}
									p.Fill(ui.Rect{X: r.X + float32(x)*cw, Y: r.Y + float32(y)*ch, W: cw, H: ch}, col, 0)
								}
							}
						})
					}).Height(86).FillWidth().Radius(6).Border(1, t.Border)
				})

				plusIcon := func(p *ui.Painter, r ui.Rect, col ui.Color) {
					p.Line(r.X+r.W/2, r.Y+6, r.X+r.W/2, r.Y+r.H-6, 2.5, col)
					p.Line(r.X+6, r.Y+r.H/2, r.X+r.W-6, r.Y+r.H/2, 2.5, col)
				}
				if mobile.FloatingButton(c.Key("mob-fab"), "添加", plusIcon).Clicked() {
					g.mobileFabClicks++
				}

				inkBox := mobile.Ink(ui.Box(c.Key("mob-ink")).Padding(12, 16).Radius(8).
					Background(t.Surface).Border(1, t.Border).Cursor(ui.CursorPointer))
				inkBox.Children(func() {
					ui.Textf(c, "Ink 水波纹 (%d)", g.mobileInkClicks).FontSize(12)
				})
				if inkBox.Clicked() {
					g.mobileInkClicks++
				}
			})
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-sheets-drawer",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.Sheet / mobile.ActionSheet / mobile.Drawer",
		Title:     "移动端半屏抽屉、操作单与侧滑抽屉",
		Summary:   "Sheet 支持多档吸附高度 (Detents)；ActionSheet 提供底部操作列表；Drawer 从屏幕边缘滑入。",
		Signature: `mobile.Sheet(c, &open, opts, fn) / mobile.ActionSheet(...) / mobile.Drawer(...)`,
		Keywords:  []string{"mobile", "sheet", "actionsheet", "drawer", "抽屉", "底部弹窗"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if ui.PrimaryButton(c.Key("open-msheet"), "打开 Sheet").Clicked() {
						g.mobileSheetOpen = true
					}
					if ui.Button(c.Key("open-maction"), "打开 ActionSheet").Clicked() {
						g.mobileActionSheetOpen = true
					}
					if ui.Button(c.Key("open-mdrawer"), "打开 Drawer").Clicked() {
						g.mobileDrawerOpen = true
					}
				})
				if g.mobileActionResult != "" {
					ui.Textf(c, "ActionSheet 上次选择: %s", g.mobileActionResult).FontSize(11).TextColor(t.TextMuted)
				}
			})
		},
	})
}

func (g *galleryApp) registerPrimitiveDemos() {
	g.addItem(componentItem{
		ID:        "base-button-switch",
		Category:  "primitives",
		Package:   "ui",
		Name:      "ui.ButtonBase / ui.SwitchBase",
		Title:     "无样式按钮与开关原语",
		Summary:   "仅接管点击、键盘 Space/Enter 激活、焦点与无障碍角色，视觉外观 100% 由开发者绘制。",
		Signature: `btn := ui.ButtonBase(c).Padding(8, 16).Radius(99); sw := ui.SwitchBase(c, &on)`,
		Keywords:  []string{"buttonbase", "switchbase", "headless", "原语"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				b := ui.ButtonBase(c.Key("base-btn")).Padding(8, 16).Radius(99).
					LinearGradient(ui.LinearGradient{
						Angle: 90,
						From:  ui.Hex("#ec4899"),
						To:    ui.Hex("#8b5cf6"),
					})
				b.Children(func() {
					ui.Textf(c, "渐变胶囊 ButtonBase (%d)", g.baseBtnClicks).FontSize(12).Bold().TextColor(ui.RGB(255, 255, 255))
				})
				if b.Clicked() {
					g.baseBtnClicks++
				}

				sw := ui.SwitchBase(c.Key("base-sw"), &g.baseSwitchOn).Size(48, 24).Radius(4).Padding(3).
					Background(ui.Hex("#cbd5e1"))
				if g.baseSwitchOn {
					sw.Background(ui.Hex("#10b981"))
				}
				sw.Children(func() {
					ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
						if g.baseSwitchOn {
							ui.Spacer(c)
						}
						ui.Box(c).Size(18, 18).Radius(3).Background(ui.RGB(255, 255, 255))
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "base-check-radio-toggle",
		Category:  "primitives",
		Package:   "ui",
		Name:      "ui.CheckboxBase / CheckboxStateBase / RadioBase / ToggleBase",
		Title:     "无样式勾选、三态、单选与切换原语",
		Summary:   "快速定制品牌化勾选图标、卡片式单选框与自定义态切换按钮，无需重写无障碍与键盘逻辑。",
		Signature: `ui.CheckboxBase(c, &ok) / ui.CheckboxStateBase(c, &tri) / ui.RadioBase(c, &sel, val) / ui.ToggleBase(c, &on)`,
		Keywords:  []string{"checkboxbase", "checkboxstatebase", "radiobase", "togglebase", "原语"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				cb := ui.CheckboxBase(c.Key("base-cb"), &g.baseChk).Size(24, 24).Radius(6).Border(2, t.Accent).Center()
				if g.baseChk {
					cb.Background(t.Accent)
				}
				cb.Children(func() {
					if g.baseChk {
						ui.Text(c, "✓").FontSize(13).Bold().TextColor(t.AccentText)
					}
				})

				tri := ui.CheckboxStateBase(c.Key("base-tri"), &g.baseTri).Padding(4, 10).Radius(6).Border(1, t.Border)
				tri.Children(func() {
					mark := "□"
					if g.baseTri == ui.CheckMixed {
						mark = "▣"
					} else if g.baseTri == ui.CheckOn {
						mark = "☑"
					}
					ui.Textf(c, "%s 三态原语", mark).FontSize(12)
				})

				for _, opt := range []string{"card-a", "card-b"} {
					opt := opt
					rb := ui.RadioBase(c.Key("base-rb-"+opt), &g.baseRadio, opt).Padding(5, 10).Radius(6).Border(1, t.Border)
					if g.baseRadio == opt {
						rb.Border(2, t.Accent).Background(t.Accent.Alpha(0.12))
					}
					rb.Children(func() { ui.Text(c, opt).FontSize(12) })
				}

				tg := ui.ToggleBase(c.Key("base-tg"), &g.baseToggle).Padding(5, 10).Radius(99).Border(1, t.Border)
				if g.baseToggle {
					tg.Background(ui.Hex("#f59e0b")).Border(1, ui.Hex("#f59e0b"))
				}
				tg.Children(func() {
					label := "☆ 收藏"
					if g.baseToggle {
						label = "★ 已收藏"
					}
					ui.Text(c, label).FontSize(12)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "base-slider",
		Category:  "primitives",
		Package:   "ui",
		Name:      "ui.SliderBase",
		Title:     "无样式滑块原语",
		Summary:   "负责拖拽坐标映射、边界约束、方向键步进与无障碍朗读，配合 Painter 绘制任意轨道与滑块。",
		Signature: `ui.SliderBase(c, &val, 0, 100).Height(24).Draw(func(p *ui.Painter, r ui.Rect) { ... })`,
		Keywords:  []string{"sliderbase", "headless", "滑块原语"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
				s := ui.SliderBase(c.Key("base-slider"), &g.baseSliderVal, 0, 100).Height(24).PaddingX(10).Grow(1)
				s.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32(g.baseSliderVal / 100)
					trackW := max(r.W-20, 1)
					x := r.X + 10 + trackW*frac
					p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 9, W: trackW, H: 6}, t.Border, 3)
					p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 9, W: trackW * frac, H: 6}, ui.Hex("#8b5cf6"), 3)
					p.Fill(ui.Rect{X: x - 9, Y: r.Y + 3, W: 18, H: 18}, ui.Hex("#8b5cf6"), 9)
				})
				ui.Textf(c, "%.0f", g.baseSliderVal).FontSize(12).Width(28).TextAlign(ui.End)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "base-tabs-seg",
		Category:  "primitives",
		Package:   "ui",
		Name:      "ui.TabsBase / ui.SegmentedBase",
		Title:     "无样式标签页与分段器原语",
		Summary:   "自动处理 Tab 列表语义与键盘切换，开发者自由控制底线指示条或胶囊外观。",
		Signature: `tabs := ui.TabsBase(c, &idx, 3); tabs.List.Children(func() { tabs.Tab(0).Children(...) })`,
		Keywords:  []string{"tabsbase", "segmentedbase", "原语"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(10).FillWidth().Children(func() {
				tabs := ui.TabsBase(c.Key("base-tabs"), &g.baseTabIdx, 3)
				tabs.List.Gap(12).Children(func() {
					for i, name := range []string{"代码", "预览", "控制台"} {
						tab := tabs.Tab(i).Padding(4, 6).Cursor(ui.CursorPointer)
						if i == g.baseTabIdx {
							tab.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
						}
						tab.Children(func() {
							ui.Text(c, name).FontSize(12).Bold()
						})
					}
				})

				seg := ui.SegmentedBase(c.Key("base-seg"), &g.baseSegIdx, 3)
				seg.Track.Padding(3).Radius(8).Background(t.Surface).Border(1, t.Border).Gap(4).Children(func() {
					for i, name := range []string{"1x", "1.5x", "2x"} {
						item := seg.Segment(i).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer)
						if i == g.baseSegIdx {
							item.Background(t.Accent)
						}
						item.Children(func() {
							col := t.Text
							if i == g.baseSegIdx {
								col = t.AccentText
							}
							ui.Text(c, name).FontSize(11).TextColor(col)
						})
					}
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "base-select-coll-acc",
		Category:  "primitives",
		Package:   "ui",
		Name:      "ui.SelectBase / CollapsibleBase / AccordionBase",
		Title:     "无样式选择框与折叠动画原语",
		Summary:   "SelectBase 托管弹窗开关与选项键盘浏览；CollapsibleBase / AccordionBase 提供 0..1 动画进度 Progress()。",
		Signature: `sel := ui.SelectBase(c, &v); col := ui.CollapsibleBase(c, &open); col.Progress()`,
		Keywords:  []string{"selectbase", "selectbaseopen", "collapsiblebase", "accordionbase", "原语"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				sel := ui.SelectBaseOpen(c.Key("base-select"), &g.baseSelectVal, &g.baseSelectOpen)
				sel.Trigger.Padding(5, 10).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
					ui.Textf(c, "自定义 SelectBase: %s ▾", g.baseSelectVal).FontSize(12)
				})
				sel.Popup(func(panel ui.Element) {
					panel.Padding(4).Radius(8).Background(t.Surface).Border(1, t.Border).Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.15)).Children(func() {
						for _, opt := range []string{"选项 A", "选项 B", "选项 C"} {
							it := sel.Item(opt).Padding(6, 10).Radius(6)
							if it.Hovered() || opt == g.baseSelectVal {
								it.Background(t.Accent.Alpha(0.14))
							}
							it.Children(func() { ui.Text(c, opt).FontSize(12) })
						}
					})
				})

				col := ui.CollapsibleBase(c.Key("base-coll"), &g.baseCollOpen)
				col.Trigger.Padding(6, 10).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
					ui.Textf(c, "CollapsibleBase (展开进度: %.2f)", col.Progress()).FontSize(12)
				})
				col.Panel(func() {
					ui.Box(c).Padding(8).Children(func() {
						ui.Text(c, "通过 col.Progress() 可驱动任意自定义旋转箭头或透明度渐变动画。").FontSize(11).TextColor(t.TextMuted)
					})
				})

				acc := ui.AccordionBase(c.Key("base-acc"))
				acc.Root.Gap(4).Children(func() {
					for i := range 2 {
						item := acc.Item(&g.baseAccOpen[i])
						item.Trigger.Padding(5, 8).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
							ui.Textf(c, "AccordionBase 项 #%d (%.0f%%)", i+1, item.Progress()*100).FontSize(11)
						})
						item.Panel(func() {
							ui.Textf(c, "第 %d 项内容", i+1).FontSize(11).Padding(4, 8)
						})
					}
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "base-pop-tip",
		Category:  "primitives",
		Package:   "ui",
		Name:      "ui.PopoverBase / ui.TooltipBase",
		Title:     "无样式浮层与提示原语",
		Summary:   "分别提供弹出浮层定位、外部点击关闭及悬停延时判定，彻底定制气泡样式。",
		Signature: `ui.PopoverBase(c, anchor, &open, func(panel ui.Element) { ... }) / ui.TooltipBase(c, anchor, func(tip ui.Element) { ... })`,
		Keywords:  []string{"popoverbase", "tooltipbase", "原语"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Gap(10).Wrap().Children(func() {
				popBtn := ui.Button(c.Key("base-pop-btn"), "PopoverBase 触发")
				if popBtn.Clicked() {
					g.basePopOpen = !g.basePopOpen
				}
				ui.PopoverBase(c.Key("base-pop"), popBtn, &g.basePopOpen, func(panel ui.Element) {
					panel.AttachTo(popBtn, ui.AnchorBottomStart, ui.AnchorTopStart).Margin(6, 0, 0, 0).
						Padding(10).Radius(10).Background(ui.Hex("#1e293b")).Children(func() {
						ui.Text(c, "深色定制 PopoverBase 浮层").FontSize(12).TextColor(ui.RGB(255, 255, 255))
					})
				})

				tipBtn := ui.Button(c.Key("base-tip-btn"), "悬停看 TooltipBase").Label("提示按钮")
				ui.TooltipBase(c.Key("base-tip"), tipBtn, func(tip ui.Element) {
					tip.AttachTo(tipBtn, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 6, 0).
						Padding(4, 10).Radius(99).Background(t.Accent).Children(func() {
						ui.Text(c, "胶囊形自定义 TooltipBase").FontSize(11).TextColor(t.AccentText)
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "base-all-reference",
		Category:  "primitives",
		Package:   "ui",
		Name:      "完整 *Base 无样式原语清单",
		Title:     "其余 Headless 原语速查",
		Summary:   "当内置外观无法满足设计稿时，下列 *Base 原语同样提供完整的焦点、键盘、选区与无障碍行为，点击即可复制名称。",
		Signature: `ui.DialogBase / ui.MenuBase / ui.ContextMenuBase / ui.ToastBase / ui.ToastViewportBase / ui.TreeBase / ui.ComboboxBase / ui.TextInputBase / ui.TextAreaBase / richtext.EditorBase`,
		Keywords:  []string{"dialogbase", "menubase", "contextmenubase", "toastbase", "toastviewportbase", "treebase", "comboboxbase", "textinputbase", "textareabase", "editorbase"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			refs := []struct{ name, desc string }{
				{"ui.TextInputBase", "单行输入原语（保留光标/IME/剪贴板/选区，自定义边框与前后缀插槽）"},
				{"ui.TextInputBufferBase", "基于 *ui.TextBuffer 的无样式单行输入原语"},
				{"ui.TextAreaBase", "多行文本域原语（无外框，适合嵌入聊天输入框或透明卡片）"},
				{"ui.TextAreaBufferBase", "基于 *ui.TextBuffer 的无样式多行文本域原语"},
				{"ui.ComboboxBase", "可筛选组合框原语（自定义输入触发器与下拉列表渲染）"},
				{"ui.TreeBase", "无样式树原语（配合 Item/Group 与 Depth() 自行绘制缩进线和图标）"},
				{"ui.DialogBase", "模态对话框原语（接收 backdrop 与 panel 两个元素分别定制遮罩和动效）"},
				{"ui.MenuBase", "无样式弹出菜单原语（完全自定义菜单容器与菜单项样式）"},
				{"ui.ContextMenuBase", "无样式右键上下文菜单原语"},
				{"ui.ToastBase", "单条 Toast 卡片原语"},
				{"ui.ToastViewportBase", "窗口 Toast 队列容器原语（可自定义堆叠位置、动画与卡片样式）"},
				{"richtext.EditorBase", "无默认外框的富文本编辑器原语"},
			}
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				for _, r := range refs {
					r := r
					ui.Row(c.Key("ref-"+r.name)).Padding(6, 10).Gap(10).Radius(6).
						Background(t.Surface).Border(1, t.Border).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(c, r.name).FontSize(12).Bold().TextColor(t.Accent).Width(185)
						ui.Text(c, r.desc).FontSize(12).TextColor(t.TextMuted).Grow(1)
						if ui.Button(c.Key("copy-ref-"+r.name), "复制").Padding(2, 8).FontSize(11).Clicked() {
							g.copyText(c, r.name)
						}
					})
				}
			})
		},
	})
}
