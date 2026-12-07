package main

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/style"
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
	return fmt.Sprintf("Hello, %s (v1.0)!", name)
}
`

func (g *galleryApp) initRichDemos() {
	g.mdText.Set(sampleMarkdownDoc)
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
	g.mdText.Set("")
	g.mdStreaming.Set(true)
	if g.win == nil {
		g.mdText.Set(sampleMarkdownDoc)
		g.mdStreaming.Set(false)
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
					g.mdText.Set(part)
				}
			})
		}
		g.win.Update(func() {
			if g.mdStreamSeq == seq {
				g.mdStreaming.Set(false)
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
		Signature: `chart.Plot(chart.Axes{Left: yt, Bottom: xt}, func(area ui.Element) { chart.Rect(...) })`,
		Keywords:  []string{"chart", "plot", "bar", "pie", "donut", "line", "图表", "柱状图", "饼图"},
		Wide:      true,
		Render: func() {
			months := []string{"1月", "2月", "3月", "4月", "5月", "6月"}
			colors := []style.Color{style.Hex("#3b82f6"), style.Hex("#10b981"), style.Hex("#f59e0b"), style.Hex("#ec4899")}

			ui.Row().Style(style.Gap(16), style.Wrap(true), style.Align(style.Start), style.Width(style.Fill)).Children(func() {
				// 柱状图
				ui.Column().Style(style.Basis(380), style.Grow(1), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Text(func() string {
							sales := g.chartSales.Get()
							m := g.chartMonth.Get()
							if m >= 0 && m < len(sales) {
								return fmt.Sprintf("%s 数值: %.1f", months[m], sales[m])
							}
							return "点击柱形可选中月份"
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1))
						ui.Button("随机刷新").Key("chart-shuffle").Style(style.Padding(3, 8), style.FontSize(11)).OnClick(func() {
							next := make([]float64, len(months))
							for i := range next {
								next[i] = 20 + 80*rand.Float64()
							}
							g.chartSales.Set(next)
						})
					})
					ui.Dynamic(func() {
						sales := g.chartSales.Get()
						x := chart.NewBand(months...).Padding(0.3, 0.1)
						_, hi := chart.Extent(sales...)
						y := chart.NewLinear(0, max(hi, 10)).Nice(4)
						yt := y.Ticks(4)
						chart.Plot(chart.Axes{
							Left:   yt,
							Bottom: x.Ticks(),
							Label: func(_ chart.Side, tick chart.Tick) {
								ui.Text(tick.Label).Style(style.NoWrap(true), style.FontSize(10), style.TextColor(style.Palette.TextMuted))
							},
						}, func(area ui.Element) {
							area.Draw(func(p *ui.Painter, r ui.Rect) {
								for _, tick := range yt {
									p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, style.Palette.Border)
								}
							})
							for i, v := range sales {
								idx := i
								bar := chart.Rect(x.Band(idx), y.Span(0, v)).Key(idx).
									Style(
										style.Radius(3), style.Cursor(style.CursorPointer),
										style.Background(func() style.Color {
											m := g.chartMonth.Get()
											if m >= 0 && m != idx {
												return style.Palette.Accent.Alpha(0.35)
											}
											return style.Palette.Accent
										}),
									).Tooltip(fmt.Sprintf("%s: %.1f", months[idx], v))
								bar.OnClick(func() {
									if g.chartMonth.Peek() == idx {
										g.chartMonth.Set(-1)
									} else {
										g.chartMonth.Set(idx)
									}
								})
							}
						}).Style(style.Height(160), style.Gap(6), style.Width(style.Fill))
					})
				})

				// 环形图
				ui.Column().Style(style.Width(240), style.Gap(8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					shares := []float64{45, 28, 17, 10}
					names := []string{"Windows", "macOS", "Linux", "Web"}
					slices := chart.Pie(shares, 0.03)
					const sz, inner, outer = 136, 40, 64
					hover := ui.NewSignal(-1)
					ring := ui.Box().Key("donut-ring").Style(style.Width(sz), style.Height(sz))
					ring.OnPointerMove(func(px, py float32) {
						next := -1
						if idx, ok := chart.SliceAt(slices, px-sz/2, py-sz/2, inner, outer); ok {
							next = idx
						}
						if hover.Peek() != next {
							hover.Set(next)
							ring.Repaint()
						}
					})
					ring.OnHover(func(in bool) {
						if !in && hover.Peek() != -1 {
							hover.Set(-1)
							ring.Repaint()
						}
					})
					ring.Draw(func(p *ui.Painter, r ui.Rect) {
						h := hover.Peek()
						for i, s := range slices {
							out := float32(outer - 3)
							if i == h {
								out = outer
							}
							p.FillPath(chart.Sector(r.X+sz/2, r.Y+sz/2, inner, out, s), colors[i])
						}
					})
					ring.Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Text(func() string {
								if h := hover.Get(); h >= 0 {
									return fmt.Sprintf("%.0f%%", shares[h])
								}
								return "100%"
							}).Style(style.FontSize(17), style.FontWeight(style.Bold))
							ui.Text(func() string {
								if h := hover.Get(); h >= 0 {
									return names[h]
								}
								return "平台占比"
							}).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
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
		Signature: `markdown.View(textSig, &opts) / markdown.Stream(textSig, doneFn, &opts)`,
		Keywords:  []string{"markdown", "stream", "gfm", "流式渲染", "文档"},
		Wide:      true,
		Render: func() {
			ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.PrimaryButton("模拟流式输出").Key("md-stream-btn").Style(style.Padding(4, 10)).OnClick(func() {
						g.startMarkdownStream()
					})
					ui.Show(g.mdStreaming, func() {
						ui.Badge("流式输出中...")
					})
				})
				ui.Box().Style(style.Padding(12), style.Radius(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Width(style.Fill)).Children(func() {
					ui.DynamicOn(g.mdStreaming.Get, func(streaming bool) {
						if streaming {
							markdown.Stream(g.mdText, func() bool { return !g.mdStreaming.Get() }, &g.mdOpts).Key("demo-md-stream")
						} else {
							markdown.View(g.mdText, &g.mdOpts).Key("demo-md-view")
						}
					})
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
		Signature: `richtext.Editor(doc, richtext.EditorOptions{Label: "正文"}).Style(style.Height(240))`,
		Keywords:  []string{"richtext", "editor", "document", "富文本编辑器"},
		Wide:      true,
		Render: func() {
			doc := g.richDoc
			fmtBtn := func(key, label string, activeFn func() bool, fn func()) {
				ui.Button(label).Key(key).KeepFocus().Style(
					style.Padding(3, 8), style.FontSize(12),
					style.Dynamic(func() style.Attr {
						if activeFn() {
							return style.Background(style.Palette.Accent.Alpha(0.2))
						}
						return style.Attr{}
					}),
				).OnClick(fn)
			}
			ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
				ui.Row().Style(style.Gap(4), style.Wrap(true), style.Align(style.Center)).Children(func() {
					fmtBtn("rt-b", "B", func() bool { return doc.Formatting().Bold == richtext.FormatOn }, doc.ToggleBold)
					fmtBtn("rt-i", "I", func() bool { return doc.Formatting().Italic == richtext.FormatOn }, doc.ToggleItalic)
					fmtBtn("rt-u", "U", func() bool { return doc.Formatting().Underline == richtext.FormatOn }, doc.ToggleUnderline)
					fmtBtn("rt-c", "</>", func() bool { return doc.Formatting().Code == richtext.FormatOn }, doc.ToggleCode)
					fmtBtn("rt-t", "☑ 任务", func() bool { return doc.Formatting().Paragraph.List == richtext.Tasks }, func() { doc.ToggleList(richtext.Tasks) })
					ui.Button("撤销").Key("rt-undo").KeepFocus().Style(style.Padding(3, 8), style.FontSize(12)).Disabled(func() bool { return !doc.CanUndo() }).OnClick(func() {
						doc.Undo()
					})
					ui.Button("重做").Key("rt-redo").KeepFocus().Style(style.Padding(3, 8), style.FontSize(12)).Disabled(func() bool { return !doc.CanRedo() }).OnClick(func() {
						doc.Redo()
					})
				})
				richtext.Editor(doc, richtext.EditorOptions{Label: "富文本编辑区"}).Key("demo-richtext").Style(style.Height(210), style.Width(style.Fill))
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
		Signature: `editor.View(state).Style(style.Height(220)) / editor.DiffView(diffState).Style(style.Height(220))`,
		Keywords:  []string{"editor", "code", "diff", "diffview", "代码编辑器", "对比"},
		Wide:      true,
		Render: func() {
			ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Switch(g.codeSoftWrap, "软换行").Key("ed-wrap")
					ui.Segmented(g.codeDiffSplit, "并排对比 (Split)", "统一对比 (Unified)").Key("ed-diff-mode")
					ui.Text(func() string {
						pos := g.codeEdit.CursorPos()
						return fmt.Sprintf("光标: Ln %d, Col %d", pos.Line+1, pos.Col+1)
					}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
				ui.Dynamic(func() {
					wrap := g.codeSoftWrap.Get()
					split := g.codeDiffSplit.Get()
					g.codeEdit.SoftWrap = wrap
					g.codeDiff.Wrap = wrap
					g.codeDiff.Layout = editor.DiffLayout(split)
					editor.View(g.codeEdit).Key("demo-code-view").Style(style.Height(190), style.Width(style.Fill), style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
					editor.DiffView(g.codeDiff).Key("demo-diff-view").Style(style.Height(190), style.Width(style.Fill), style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
				})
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
		Signature: `mobile.TopBar(mobile.TopBarOptions{Title: "标题"}) / mobile.BottomBar(tabSig, btns...)`,
		Keywords:  []string{"mobile", "topbar", "bottombar", "导航栏", "底栏"},
		Wide:      true,
		Render: func() {
			c := ui.Current()
			paintDot := func(p *ui.Painter, r ui.Rect, col style.Color) {
				p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, col, (r.W-8)/2)
			}
			ui.Column().Style(style.Gap(8), style.Width(style.Fill), style.Radius(8), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface)).Children(func() {
				mobile.TopBar(mobile.TopBarOptions{
					Title: "发现页",
					Trailing: func() {
						ui.Button("操作").Key("mob-top-act").Style(style.Padding(3, 8), style.FontSize(11)).OnClick(func() {
							c.Toast("点击了 TopBar Trailing")
						})
					},
				}).Key("mob-topbar")
				ui.Box().Style(style.Padding(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("当前底部 Tab 索引: %d", g.mobileTab.Get()) }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				mobile.BottomBar(g.mobileTab,
					mobile.BarButton{Label: "首页", Icon: paintDot},
					mobile.BarButton{Label: "消息", Icon: paintDot, Badge: "3"},
					mobile.BarButton{Label: "我的", Icon: paintDot},
				).Key("mob-botbar")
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
		Signature: `mobile.Section("设置", func() { mobile.ListRow(mobile.RowOptions{Title: "Wi-Fi", Trailing: ...}) })`,
		Keywords:  []string{"mobile", "section", "listrow", "switch", "列表行"},
		Render: func() {
			c := ui.Current()
			mobile.Section("通用设置", func() {
				mobile.ListRow(mobile.RowOptions{
					Title:    "飞行模式",
					Subtitle: "点击右侧开关体验 Cupertino / Material 差异",
					Trailing: func() { mobile.Switch(g.mobileSwitch, "飞行模式").Key("mob-sw") },
				}).Key("mob-r1")
				mobile.ListRow(mobile.RowOptions{
					Title:      "关于本机",
					Subtitle:   "MyGo v1.0-beta",
					Disclosure: true,
				}).Key("mob-r2").OnClick(func() {
					c.Toast("点击了 ListRow")
				})
			}).Key("mob-sec")
		},
	})

	g.addItem(componentItem{
		ID:        "mobile-wheel-pickers",
		Category:  "mobile",
		Package:   "ui/mobile",
		Name:      "mobile.Wheel / mobile.DatePicker / mobile.TimePicker",
		Title:     "移动端滚轮与日期时间选择器",
		Summary:   "带 3D 透视滚轮与惯性吸附的选项滚轮、日期滚轮及时间滚轮组件。",
		Signature: `mobile.Wheel(idxSig, items) / mobile.DatePicker(tmSig) / mobile.TimePicker(tmSig)`,
		Keywords:  []string{"mobile", "wheel", "datepicker", "timepicker", "滚轮"},
		Wide:      true,
		Render: func() {
			sizes := []string{"XS", "Small", "Medium", "Large", "XL"}
			ui.Row().Style(style.Gap(14), style.Wrap(true), style.Align(style.Start), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(140), style.Gap(4)).Children(func() {
					ui.Text(func() string {
						idx := min(max(g.mobileWheelIdx.Get(), 0), len(sizes)-1)
						return fmt.Sprintf("Wheel (%s)", sizes[idx])
					}).Style(style.FontSize(11))
					mobile.Wheel(g.mobileWheelIdx, sizes).Key("mob-wheel")
				})
				ui.Column().Style(style.Grow(1), style.Basis(220), style.Gap(4)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("DatePicker (%s)", g.mobileDate.Get().Format("2006-01-02")) }).Style(style.FontSize(11))
					mobile.DatePicker(g.mobileDate).Key("mob-dp")
				})
				ui.Column().Style(style.Grow(1), style.Basis(180), style.Gap(4)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("TimePicker (%s)", g.mobileTime.Get().Format("15:04")) }).Style(style.FontSize(11))
					mobile.TimePicker(g.mobileTime).Key("mob-tp")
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
		Signature: `mobile.PageView(pageSig, n, pageFn).Style(style.Height(110)); mobile.PageDots(pageSig, n)`,
		Keywords:  []string{"mobile", "pageview", "pagedots", "carousel", "分页", "轮播"},
		Render: func() {
			colors := []style.Color{style.Hex("#2563eb"), style.Hex("#16a34a"), style.Hex("#d97706"), style.Hex("#db2777")}
			ui.Column().Style(style.Gap(6), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				mobile.PageView(g.mobilePage, len(colors), func(i int) {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(8), style.Background(colors[i]), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Textf("第 %d / %d 页（左右拖动切换）", i+1, len(colors)).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(style.RGB(255, 255, 255)))
					})
				}).Key("mob-pages").Style(style.Height(96), style.Width(style.Fill))
				mobile.PageDots(g.mobilePage, len(colors)).Key("mob-dots")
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
		Signature: `mobile.SwipeRow(nil, mobile.SwipeOptions{Leading: ..., Trailing: ...}, contentFn)`,
		Keywords:  []string{"mobile", "swiperow", "swipe", "左滑删除"},
		Render: func() {
			ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
				mobile.SwipeRow(nil, mobile.SwipeOptions{
					Leading: []mobile.SwipeAction{
						{Label: "置顶", OnTap: func() { g.mobileSwipeLog.Set("触发左侧：置顶") }},
					},
					Trailing: []mobile.SwipeAction{
						{Label: "删除", Destructive: true, OnTap: func() { g.mobileSwipeLog.Set("触发右侧：删除") }},
					},
				}, func() {
					mobile.ListRow(mobile.RowOptions{
						Title:    "左右滑动此行试试",
						Subtitle: "左侧“置顶”，右侧“删除”",
					}).Key("mob-swipe-inner")
				}).Key("mob-swipe").Style(style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
				ui.Show(func() bool { return g.mobileSwipeLog.Get() != "" }, func() {
					ui.Text(g.mobileSwipeLog).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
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
		Signature: `mobile.Zoomable(zoomSig, opts, fn) / mobile.FloatingButton("新建", iconFn) / mobile.Ink(el)`,
		Keywords:  []string{"mobile", "zoomable", "floatingbutton", "fab", "ink", "ripple", "缩放", "水波纹"},
		Render: func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Gap(4), style.Grow(1), style.Basis(200)).Children(func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Text(func() string {
							sc := g.mobileZoom.Get().Scale
							if sc <= 0 {
								sc = 1
							}
							return fmt.Sprintf("Zoomable (%.1fx)", sc)
						}).Style(style.FontSize(11), style.Grow(1))
						ui.Button("重置").Key("mob-zoom-reset").Style(style.Padding(2, 6), style.FontSize(10)).OnClick(func() {
							g.mobileZoom.Set(mobile.Zoom{Scale: 1})
						})
					})
					mobile.Zoomable(g.mobileZoom, mobile.ZoomOptions{}, func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
							const n = 6
							cw, ch := r.W/n, r.H/n
							for y := range n {
								for x := range n {
									col := style.Hex("#dbeafe")
									if (x+y)%2 == 0 {
										col = style.Hex("#2563eb")
									}
									p.Fill(ui.Rect{X: r.X + float32(x)*cw, Y: r.Y + float32(y)*ch, W: cw, H: ch}, col, 0)
								}
							}
						})
					}).Key("mob-zoom").Style(style.Height(86), style.Width(style.Fill), style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
				})

				plusIcon := func(p *ui.Painter, r ui.Rect, col style.Color) {
					p.Line(r.X+r.W/2, r.Y+6, r.X+r.W/2, r.Y+r.H-6, 2.5, col)
					p.Line(r.X+6, r.Y+r.H/2, r.X+r.W-6, r.Y+r.H/2, 2.5, col)
				}
				mobile.FloatingButton("添加", plusIcon).Key("mob-fab").OnClick(func() {
					g.mobileFabClicks.Set(g.mobileFabClicks.Peek() + 1)
				})

				inkBox := mobile.Ink(ui.Box().Key("mob-ink").Style(
					style.Padding(12, 16), style.Radius(8), style.Background(style.Palette.Surface),
					style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer),
				))
				inkBox.Children(func() {
					ui.Text(func() string { return fmt.Sprintf("Ink 水波纹 (%d)", g.mobileInkClicks.Get()) }).Style(style.FontSize(12))
				})
				inkBox.OnClick(func() {
					g.mobileInkClicks.Set(g.mobileInkClicks.Peek() + 1)
				})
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
		Signature: `mobile.Sheet(openSig, opts, fn) / mobile.ActionSheet(...) / mobile.Drawer(...)`,
		Keywords:  []string{"mobile", "sheet", "actionsheet", "drawer", "抽屉", "底部弹窗"},
		Render: func() {
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					ui.PrimaryButton("打开 Sheet").Key("open-msheet").OnClick(func() {
						g.mobileSheetOpen.Set(true)
					})
					ui.Button("打开 ActionSheet").Key("open-maction").OnClick(func() {
						g.mobileActionSheetOpen.Set(true)
					})
					ui.Button("打开 Drawer").Key("open-mdrawer").OnClick(func() {
						g.mobileDrawerOpen.Set(true)
					})
				})
				ui.Show(func() bool { return g.mobileActionResult.Get() != "" }, func() {
					ui.Text(func() string { return "ActionSheet 上次选择: " + g.mobileActionResult.Get() }).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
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
		Signature: `btn := ui.ButtonBase().Style(...); sw := ui.SwitchBase(onSig)`,
		Keywords:  []string{"buttonbase", "switchbase", "headless", "原语"},
		Render: func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
				b := ui.ButtonBase().Key("base-btn").Style(style.Padding(8, 16), style.Radius(99), style.Cursor(style.CursorPointer), ui.GradientFill(ui.LinearGradient{
					Angle: 90,
					From:  style.Hex("#ec4899"),
					To:    style.Hex("#8b5cf6"),
				}))
				b.Children(func() {
					ui.Text(func() string { return fmt.Sprintf("渐变胶囊 ButtonBase (%d)", g.baseBtnClicks.Get()) }).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.RGB(255, 255, 255)))
				})
				b.OnClick(func() {
					g.baseBtnClicks.Set(g.baseBtnClicks.Peek() + 1)
				})

				sw := ui.SwitchBase(g.baseSwitchOn).Key("base-sw").Style(
					style.Width(48), style.Height(24), style.Radius(4), style.Padding(3), style.Cursor(style.CursorPointer),
					style.Background(func() style.Color {
						if g.baseSwitchOn.Get() {
							return style.Hex("#10b981")
						}
						return style.Hex("#cbd5e1")
					}),
				)
				sw.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Show(g.baseSwitchOn, func() {
							ui.Spacer()
						})
						ui.Box().Style(style.Width(18), style.Height(18), style.Radius(3), style.Background(style.RGB(255, 255, 255)))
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
		Signature: `ui.CheckboxBase(okSig) / ui.CheckboxStateBase(triSig) / ui.RadioBase(selSig, val) / ui.ToggleBase(onSig)`,
		Keywords:  []string{"checkboxbase", "checkboxstatebase", "radiobase", "togglebase", "原语"},
		Render: func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
				cb := ui.CheckboxBase(g.baseChk).Key("base-cb").Style(
					style.Width(24), style.Height(24), style.Radius(6),
					style.BorderWidth(2), style.BorderColor(style.Palette.Accent),
					style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
					style.Background(func() style.Color {
						if g.baseChk.Get() {
							return style.Palette.Accent
						}
						return style.Transparent
					}),
				)
				cb.Children(func() {
					ui.Show(g.baseChk, func() {
						ui.Text("✓").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.AccentText))
					})
				})

				tri := ui.CheckboxStateBase(g.baseTri).Key("base-tri").Style(style.Padding(4, 10), style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer))
				tri.Children(func() {
					ui.Text(func() string {
						switch g.baseTri.Get() {
						case ui.CheckMixed:
							return "▣ 三态原语"
						case ui.CheckOn:
							return "☑ 三态原语"
						default:
							return "□ 三态原语"
						}
					}).Style(style.FontSize(12))
				})

				for _, opt := range []string{"card-a", "card-b"} {
					opt := opt
					rb := ui.RadioBase(g.baseRadio, opt).Key("base-rb-"+opt).Style(
						style.Padding(5, 10), style.Radius(6), style.Cursor(style.CursorPointer),
						style.Dynamic(func() style.Attr {
							if g.baseRadio.Get() == opt {
								return style.Of(style.BorderWidth(2), style.BorderColor(style.Palette.Accent), style.Background(style.Palette.Accent.Alpha(0.12)))
							}
							return style.Of(style.BorderWidth(1), style.BorderColor(style.Palette.Border))
						}),
					)
					rb.Children(func() { ui.Text(opt).Style(style.FontSize(12)) })
				}

				tg := ui.ToggleBase(g.baseToggle).Key("base-tg").Style(
					style.Padding(5, 10), style.Radius(99), style.Cursor(style.CursorPointer),
					style.Dynamic(func() style.Attr {
						if g.baseToggle.Get() {
							return style.Of(style.Background(style.Hex("#f59e0b")), style.BorderWidth(1), style.BorderColor(style.Hex("#f59e0b")))
						}
						return style.Of(style.BorderWidth(1), style.BorderColor(style.Palette.Border))
					}),
				)
				tg.Children(func() {
					ui.Text(func() string {
						if g.baseToggle.Get() {
							return "★ 已收藏"
						}
						return "☆ 收藏"
					}).Style(style.FontSize(12))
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
		Signature: `ui.SliderBase(valSig, 0, 100).Style(style.Height(24)).Draw(func(p *ui.Painter, r ui.Rect) { ... })`,
		Keywords:  []string{"sliderbase", "headless", "滑块原语"},
		Render: func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Width(style.Fill)).Children(func() {
				sl := ui.SliderBase(g.baseSliderVal, 0, 100).Key("base-slider").Style(style.Height(24), style.Padding(0, 10, 0, 10), style.Grow(1))
				sl.Draw(func(p *ui.Painter, r ui.Rect) {
					frac := float32(g.baseSliderVal.Peek() / 100)
					trackW := max(r.W-20, 1)
					x := r.X + 10 + trackW*frac
					p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 9, W: trackW, H: 6}, style.Palette.Border, 3)
					p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 9, W: trackW * frac, H: 6}, style.Hex("#8b5cf6"), 3)
					p.Fill(ui.Rect{X: x - 9, Y: r.Y + 3, W: 18, H: 18}, style.Hex("#8b5cf6"), 9)
				})
				ui.Effect(func() {
					_ = g.baseSliderVal.Get()
					sl.Repaint()
				})
				ui.Text(func() string { return fmt.Sprintf("%.0f", g.baseSliderVal.Get()) }).Style(style.FontSize(12), style.Width(28), style.TextAlign(style.End))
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
		Signature: `tabs := ui.TabsBase(idxSig); tabs.List.Children(func() { tabs.Tab().Children(...) })`,
		Keywords:  []string{"tabsbase", "segmentedbase", "原语"},
		Render: func() {
			ui.Column().Style(style.Gap(10), style.Width(style.Fill)).Children(func() {
				tabs := ui.TabsBase(g.baseTabIdx)
				tabs.List.Key("base-tabs").Style(style.Gap(12)).Children(func() {
					for i, name := range []string{"代码", "预览", "控制台"} {
						idx := i
						tab := tabs.Tab().Style(
							style.Padding(4, 6), style.Cursor(style.CursorPointer),
							style.Dynamic(func() style.Attr {
								if g.baseTabIdx.Get() == idx {
									return style.Of(style.BorderWidth(0, 0, 2, 0), style.BorderColor(style.Palette.Accent))
								}
								return style.Attr{}
							}),
						)
						tab.Children(func() {
							ui.Text(name).Style(style.FontSize(12), style.FontWeight(style.Bold))
						})
					}
				})

				seg := ui.SegmentedBase(g.baseSegIdx)
				seg.Group.Key("base-seg").Style(style.Padding(3), style.Radius(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Gap(4)).Children(func() {
					for i, name := range []string{"1x", "1.5x", "2x"} {
						idx := i
						item := seg.Segment().Style(
							style.Padding(4, 10), style.Radius(6), style.Cursor(style.CursorPointer),
							style.Background(func() style.Color {
								if g.baseSegIdx.Get() == idx {
									return style.Palette.Accent
								}
								return style.Transparent
							}),
						)
						item.Children(func() {
							ui.Text(name).Style(
								style.FontSize(11),
								style.TextColor(func() style.Color {
									if g.baseSegIdx.Get() == idx {
										return style.Palette.AccentText
									}
									return style.Palette.Text
								}),
							)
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
		Title:     "无样式选择框与折叠面板原语",
		Summary:   "SelectBase 托管弹窗开关与选项键盘浏览；CollapsibleBase / AccordionBase 托管展开状态与键盘无障碍语义。",
		Signature: `sel := ui.SelectBase(valSig); col := ui.CollapsibleBase(openSig)`,
		Keywords:  []string{"selectbase", "collapsiblebase", "accordionbase", "原语"},
		Render: func() {
			ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
				sel := ui.SelectBase(g.baseSelectVal)
				sel.Trigger.Key("base-select").Style(style.Padding(5, 10), style.Radius(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("自定义 SelectBase: %s ▾", g.baseSelectVal.Get()) }).Style(style.FontSize(12))
				})
				sel.Popup(func(panel ui.Element) {
					panel.Style(
						style.Padding(4), style.Radius(8), style.Background(style.Palette.Surface),
						style.BorderWidth(1), style.BorderColor(style.Palette.Border),
						style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.15)}),
					).Children(func() {
						for _, opt := range []string{"选项 A", "选项 B", "选项 C"} {
							opt := opt
							it := sel.Item(opt).Label(opt).Style(
								style.Padding(6, 10), style.Radius(6), style.Cursor(style.CursorPointer),
								style.Hover(style.Background(style.Palette.Accent.Alpha(0.14))),
								style.Dynamic(func() style.Attr {
									if g.baseSelectVal.Get() == opt {
										return style.Background(style.Palette.Accent.Alpha(0.14))
									}
									return style.Attr{}
								}),
							)
							it.Children(func() { ui.Text(opt).Style(style.FontSize(12)) })
						}
					})
				})

				col := ui.CollapsibleBase(g.baseCollOpen)
				col.Trigger.Key("base-coll").Style(style.Padding(6, 10), style.Radius(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer)).Children(func() {
					ui.Text(func() string {
						if g.baseCollOpen.Get() {
							return "CollapsibleBase（已展开）"
						}
						return "CollapsibleBase（已收起）"
					}).Style(style.FontSize(12))
				})
				col.Panel(func(panel ui.Element) {
					panel.Style(style.Padding(8))
					ui.Text("通过 CollapsibleBase 的 Trigger 与 Panel 自由定制折叠面板外观。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})

				acc := ui.AccordionBase()
				acc.Root.Key("base-acc").Style(style.Gap(4)).Children(func() {
					for i := range 2 {
						idx := i
						item := acc.Item(g.baseAccOpen[idx])
						item.Trigger.Style(style.Padding(5, 8), style.Radius(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer)).Children(func() {
							ui.Text(func() string {
								state := "收起"
								if g.baseAccOpen[idx].Get() {
									state = "展开"
								}
								return fmt.Sprintf("AccordionBase 项 #%d (%s)", idx+1, state)
							}).Style(style.FontSize(11))
						})
						item.Panel(func(panel ui.Element) {
							panel.Style(style.Padding(4, 8))
							ui.Textf("第 %d 项内容", idx+1).Style(style.FontSize(11))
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
		Signature: `ui.PopoverBase(anchor, openSig, func(panel ui.Element) { ... }) / ui.TooltipBase(anchor, text, func(tip ui.Element) { ... })`,
		Keywords:  []string{"popoverbase", "tooltipbase", "原语"},
		Render: func() {
			ui.Row().Style(style.Gap(10), style.Wrap(true)).Children(func() {
				popBtn := ui.Button("PopoverBase 触发").Key("base-pop-btn")
				popBtn.OnClick(func() {
					g.basePopOpen.Set(!g.basePopOpen.Peek())
				})
				ui.PopoverBase(popBtn, g.basePopOpen, func(panel ui.Element) {
					panel.Key("base-pop").Style(
						style.Padding(10), style.Radius(10), style.Background(style.Hex("#1e293b")),
					).Children(func() {
						ui.Text("深色定制 PopoverBase 浮层").Style(style.FontSize(12), style.TextColor(style.RGB(255, 255, 255)))
					})
				}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 6})

				tipBtn := ui.Button("悬停看 TooltipBase").Key("base-tip-btn").Label("提示按钮")
				ui.TooltipBase(tipBtn, "胶囊形自定义 TooltipBase", func(tip ui.Element) {
					tip.Key("base-tip").Style(
						style.Padding(4, 10), style.Radius(99), style.Background(style.Palette.Accent),
					).Children(func() {
						ui.Text("胶囊形自定义 TooltipBase").Style(style.FontSize(11), style.TextColor(style.Palette.AccentText))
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
		Render: func() {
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
			ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
				for _, r := range refs {
					r := r
					ui.Row().Key("ref-"+r.name).Style(
						style.Padding(6, 10), style.Gap(10), style.Radius(6),
						style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
						style.Align(style.Center), style.Width(style.Fill),
					).Children(func() {
						ui.Text(r.name).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.Width(185))
						ui.Text(r.desc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1))
						ui.Button("复制").Key("copy-ref-"+r.name).Style(style.Padding(2, 8), style.FontSize(11)).OnClick(func() {
							g.copyText(r.name)
						})
					})
				}
			})
		},
	})
}
