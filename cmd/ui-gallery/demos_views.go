package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type demoTreeNode struct {
	ID       string
	Label    string
	Children []demoTreeNode
}

func (g *galleryApp) registerNavigationDemos() {
	g.addItem(componentItem{
		ID:        "ui-tabs",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Tabs",
		Title:     "标签页导航",
		Summary:   "顶部分页栏，支持方向键切换焦点和自适应滑块指示条。",
		Signature: `ui.Tabs(tabIdxSig, "概览", "配置", "日志")`,
		Keywords:  []string{"tabs", "tab", "标签页", "选项卡"},
		Render: func() {
			tabBodies := []string{
				"当前显示：概览面板 (Tab 0)",
				"当前显示：参数设置面板 (Tab 1)",
				"当前显示：调试日志面板 (Tab 2)",
			}
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Tabs(g.tabIdx, "概览", "参数设置", "调试日志").Key("demo-tabs")
				ui.Box().Style(s.Padding(10), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Width(s.Fill)).Children(func() {
					ui.Text(func() string {
						idx := g.tabIdx.Get()
						if idx < 0 || idx >= len(tabBodies) {
							idx = 0
						}
						return tabBodies[idx]
					}).Style(s.FontSize(12))
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-segmented",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Segmented",
		Title:     "分段控制器",
		Summary:   "紧凑的胶囊式多选一分段切换器，常用于视图模式（列表/网格）或时间范围切换。",
		Signature: `ui.Segmented(segIdxSig, "日", "周", "月")`,
		Keywords:  []string{"segmented", "switch", "分段控件"},
		Render: func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Segmented(g.segIdx, "列表视图", "卡片网格", "紧凑详情").Key("demo-seg")
				ui.Text(func() string { return fmt.Sprintf("选中索引: %d", g.segIdx.Get()) }).Style(s.FontSize(12))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-breadcrumbs",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Breadcrumbs",
		Title:     "面包屑路径导航",
		Summary:   "展示当前层级路径，点击前序节点会触发回调函数并传入所选索引。",
		Signature: `ui.Breadcrumbs(partsFn, func(i int) { depth.Set(i) })`,
		Keywords:  []string{"breadcrumbs", "path", "面包屑", "路径"},
		Render: func() {
			parts := []string{"工作区", "CarryDock", "cmd", "ui-gallery", "main.go"}
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Breadcrumbs(func() []string {
					d := min(max(g.crumbDepth.Get(), 0), len(parts)-1)
					return parts[:d+1]
				}, func(i int) {
					g.crumbDepth.Set(i)
				}).Key("demo-crumbs").Label("文件路径")

				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Dynamic(func() {
						d := min(max(g.crumbDepth.Get(), 0), len(parts)-1)
						if d < len(parts)-1 {
							ui.Button("进入 "+parts[d+1]).Key("crumb-next").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
								g.crumbDepth.Set(d + 1)
							})
						} else {
							ui.Button("重置深度").Key("crumb-reset").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
								g.crumbDepth.Set(2)
							})
						}
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-sidebar",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Sidebar / ui.SidebarSection / ui.SidebarItem",
		Title:     "侧边导航栏与可折叠分组",
		Summary:   "原生应用级左侧导航栏，支持图标、徽标子项、可折叠分组以及上下方向键导航。",
		Signature: `ui.Sidebar(selectedSig, func() { ui.SidebarSection("分组", openSig, func() { ui.SidebarItem(...) }) })`,
		Keywords:  []string{"sidebar", "sidebaritem", "sidebarsection", "侧边栏", "导航"},
		Render: func() {
			ui.Row().Style(s.Height(168), s.Width(s.Fill), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
				ui.Sidebar(g.miniSidebarSel, func() {
					ui.SidebarSection("邮箱目录", g.miniSideOpen, func() {
						ui.SidebarItem("inbox", iconFolder, "收件箱").Key("ms-inbox").Children(func() {
							ui.Badge("12")
						})
						ui.SidebarItem("star", iconStar, "星标邮件").Key("ms-star")
						ui.SidebarItem("settings", iconGrid, "规则配置").Key("ms-cfg")
					}).Key("mini-sec")
				}).Key("mini-sidebar").
					Style(s.Width(175), s.Height(s.Fill)).Label("迷你侧边栏")
				ui.Divider()
				ui.Column().Style(s.Grow(1), s.Padding(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(func() string { return "当前路由 ID: " + g.miniSidebarSel.Get() }).Style(s.FontSize(13), s.FontWeight(s.Bold))
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-router",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Router / ui.BackButton / ui.ForwardButton",
		Title:     "多页面路由与历史前进后退按钮",
		Summary:   "自带导航历史栈与路径匹配 (r.Match) 的声明式路由器，搭配 BackButton / ForwardButton 实现浏览器式跳转。",
		Signature: `router.View(func(r *ui.Route) { if r.Match("/detail/{id}") { ... } })`,
		Keywords:  []string{"router", "route", "backbutton", "forwardbutton", "路由", "历史"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.BackButton(g.miniRouter).Key("rt-back")
					ui.ForwardButton(g.miniRouter).Key("rt-fwd")
					ui.Badge(func() string { return g.miniRouter.Path() })
					ui.Spacer()
					ui.Button("首页").Key("rt-home").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
						g.miniRouter.Push("/home")
					})
					ui.Button("详情 #1").Key("rt-d1").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
						g.miniRouter.Push("/detail/1")
					})
					ui.Button("详情 #2").Key("rt-d2").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
						g.miniRouter.Push("/detail/2")
					})
				})
				ui.Box().Style(s.Height(68), s.Width(s.Fill), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(10)).Children(func() {
					g.miniRouter.View(func(r *ui.Route) {
						switch {
						case r.Match("/home"):
							r.Title("首页")
							ui.Text("Router 首页 (/home) — 点击上方按钮体验栈跳转与 BackButton").Style(s.FontSize(12))
						case r.Match("/detail/{id}"):
							id := r.Param("id")
							r.Title("详情 " + id)
							ui.Text(func() string {
								return fmt.Sprintf("匹配动态参数页面: /detail/%s (CanGoBack=%v)", id, g.miniRouter.CanGoBack())
							}).Style(s.FontSize(12))
						}
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-collapsible-accordion",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Collapsible / ui.Accordion / ui.AccordionItem",
		Title:     "折叠面板与手风琴",
		Summary:   "Collapsible 控制单个区域展开收起；Accordion + AccordionItem 自动组织多项折叠且支持键盘导航。",
		Signature: `ui.Collapsible("高级选项", openSig, fn) / ui.Accordion(func() { ui.AccordionItem(...) })`,
		Keywords:  []string{"collapsible", "accordion", "accordionitem", "折叠", "手风琴"},
		Render: func() {
			ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
				ui.Collapsible("展开查看 Collapsible 内部详情", g.collapsibleOpen, func() {
					ui.Text("这是折叠面板内的补充配置内容，仅在展开时显示。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}).Key("demo-coll")

				ui.Accordion(func() {
					titles := []string{"1. 存储与路径配置", "2. 压缩包解压策略", "3. 更新与诊断"}
					bodies := []string{
						"支持相对路径模式与自定义托管目录。",
						"自动扁平化单层嵌套目录，保留快捷启动预设。",
						"内置 GitHub Releases 流式下载与自更新能力。",
					}
					for i := range titles {
						ui.AccordionItem(titles[i], g.accOpen[i], func() {
							ui.Text(bodies[i]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						}).Key(i)
					}
				}).Key("demo-acc")
			})
		},
	})
}

func (g *galleryApp) registerDataDemos() {
	g.addItem(componentItem{
		ID:        "ui-list",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.List",
		Title:     "高性能虚拟化列表",
		Summary:   "仅构建可视区域内的行元素，轻松承载数千上万行；支持单选、键盘上下键、滚动锚定与动态行高。",
		Signature: `ui.List(items, keyFn, func(it T, r ui.ListRow) { ... }).Select(selSig)`,
		Keywords:  []string{"list", "virtual", "虚拟列表", "长列表"},
		Wide:      true,
		Render: func() {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.List(g.listItems, func(i int) int { return i }, func(i int, _ ui.ListRow) {
					ui.Row().Style(s.Padding(6, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Badge(fmt.Sprintf("#%04d", i+1))
						ui.Textf("虚拟列表项目 %d", i+1).Style(s.FontSize(13), s.Grow(1))
						ui.Text("仅渲染可见行").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				}).Select(g.listSel).
					RowLabel(func(i int) string { return fmt.Sprintf("虚拟列表项 #%d", i+1) }).
					Style(s.Height(190), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
					Key("demo-list")
				ui.Text(func() string {
					return fmt.Sprintf("总行数: %d · 当前选中行索引: %d", len(g.listItems), g.listSel.Get())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-gridview",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.GridView",
		Title:     "虚拟化网格视图（支持多选）",
		Summary:   "按最小列宽自动计算列数的虚拟网格，支持方向键二维移动与 Shift/Ctrl 多选。",
		Signature: `ui.GridView(items, keyFn, cellFn).CellSize(88, 72).SelectMany(set)`,
		Keywords:  []string{"gridview", "虚拟网格", "多选"},
		Wide:      true,
		Render: func() {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.GridView(g.gridOrder, func(n int) int { return n }, func(n int, _ ui.ListRow) {
					col := demoGridColor(n)
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
						ui.Box().Style(s.Width(36), s.Height(26), s.Radius(6), s.Background(col))
						ui.Textf("#%02d", n).Style(s.FontSize(11))
					})
				}).CellSize(88, 72).
					SelectMany(g.gridChosen).
					ItemLabel(func(n int) string { return fmt.Sprintf("色块 %d", n) }).
					Style(s.Height(190), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
					Key("demo-gridview")
				ui.Text(func() string {
					return fmt.Sprintf("支持 Shift/Ctrl 多选色块 · 已多选 %d 项", g.gridChosen.Len())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-table",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.Table",
		Title:     "虚拟化数据表格",
		Summary:   "支持表头点击排序 (SortOrder)、拖动调整列宽与列序、单元格内嵌 EditableText 就地重命名。",
		Signature: `ui.Table(rowsFn, keyFn, cols, cellFn).Sort(sortSig).SelectMany(set)`,
		Keywords:  []string{"table", "tablecolumn", "sortorder", "表格", "排序", "列宽"},
		Wide:      true,
		Render: func() {
			cols := []ui.TableColumn{
				{Title: "文件名 (可就地编辑)", ID: "name", Sortable: true},
				{Title: "类型", ID: "kind", Width: 120, Sortable: true},
				{Title: "大小", ID: "size", Width: 90, Align: s.End, Sortable: true},
			}

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Table(g.sortedDemoTableRows, func(r *demoTableRow) int { return r.ID }, cols, func(r *demoTableRow, col int) {
					switch col {
					case 0:
						ui.EditableText(r.Name)
					case 1:
						ui.Text(r.Kind).Style(s.SingleLine(true))
					case 2:
						ui.Textf("%d KB", r.Size)
					}
				}).Sort(g.tableSort).
					SelectMany(g.tableChosen).
					RowLabel(func(r *demoTableRow) string { return r.Name.Peek() }).
					Style(s.Height(190), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
					Key("demo-table")
				ui.Text(func() string {
					return fmt.Sprintf("点击列头可排序，拖动列头边框可调宽，拖动列头可换序（当前排序列: %s）", g.tableSort.Get().Column)
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-tree",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.Tree",
		Title:     "数据驱动树形控件",
		Summary:   "使用 roots、keyFn、childrenFn 描述层级树，通过 .Expanded(set) 管理展开状态，支持键盘方向键与首字母定位。",
		Signature: `ui.Tree(roots, keyFn, childrenFn, rowFn).Expanded(expSet)`,
		Keywords:  []string{"tree", "树形控件", "目录树"},
		Render: func() {
			roots := []demoTreeNode{
				{
					ID:    "CarryDock",
					Label: "CarryDock",
					Children: []demoTreeNode{
						{
							ID:    "cmd",
							Label: "cmd",
							Children: []demoTreeNode{
								{ID: "cmd/ui-gallery/main.go", Label: "ui-gallery/main.go"},
							},
						},
						{
							ID:    "internal",
							Label: "internal",
							Children: []demoTreeNode{
								{ID: "internal/app/app.go", Label: "app/app.go"},
								{ID: "internal/settings/settings.go", Label: "settings/settings.go"},
							},
						},
						{ID: "go.mod", Label: "go.mod"},
					},
				},
			}
			ui.Box().Style(s.Padding(8), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Width(s.Fill)).Children(func() {
				ui.Tree(roots, func(n demoTreeNode) string { return n.ID }, func(n demoTreeNode) []demoTreeNode { return n.Children }, func(n demoTreeNode, _ ui.TreeRow) {
					ui.Text(n.Label).Style(s.SingleLine(true))
				}).Expanded(g.treeExpanded).Style(s.Height(150), s.Width(s.Fill)).Key("demo-tree")
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-outline",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.Tree / ui.OutlineTable",
		Title:     "虚拟化大纲树与树形表格",
		Summary:   "面向成千上万节点的虚拟化树形控件；Tree 为单列虚拟树，OutlineTable 支持多列排序。",
		Signature: `ui.Tree(roots, keyFn, childrenFn, rowFn) / ui.OutlineTable(roots, keyFn, childrenFn, cols, cellFn)`,
		Keywords:  []string{"outline", "outlinetable", "tree", "大纲树", "树形表格"},
		Wide:      true,
		Render: func() {
			roots := []string{"分组 01", "分组 02", "分组 03", "分组 04"}
			children := func(item string) []string {
				if strings.Contains(item, "/") {
					return nil
				}
				return []string{item + "/子项 A", item + "/子项 B", item + "/子项 C"}
			}
			keyFn := func(item string) string { return item }

			ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.Wrap(true)).Children(func() {
				ui.Column().Style(s.Gap(4), s.Basis(260), s.Grow(1)).Children(func() {
					ui.Text("ui.Tree (单列虚拟树)").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Tree(roots, keyFn, children, func(item string, _ ui.TreeRow) {
						label := item
						if idx := strings.LastIndexByte(item, '/'); idx >= 0 {
							label = item[idx+1:]
						}
						ui.Text(label).Style(s.SingleLine(true))
					}).Expanded(g.outlineExp).Select(g.outlineSel).
						Style(s.Height(160), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
						Key("demo-outline")
				})
				ui.Column().Style(s.Gap(4), s.Basis(360), s.Grow(1)).Children(func() {
					ui.Text("ui.OutlineTable (多列虚拟树表)").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					cols := []ui.TableColumn{
						{Title: "节点名称", Sortable: true},
						{Title: "类别", Width: 84},
					}
					sortedRoots := func() []string {
						r2 := append([]string(nil), roots...)
						if g.outlineTblSort.Get().Descending {
							slices.Reverse(r2)
						}
						return r2
					}
					ui.OutlineTable(sortedRoots, keyFn, children, cols, func(item string, col int) {
						if col == 0 {
							label := item
							if idx := strings.LastIndexByte(item, '/'); idx >= 0 {
								label = item[idx+1:]
							}
							ui.Text(label).Style(s.SingleLine(true))
							return
						}
						if children(item) != nil {
							ui.Text("目录")
						} else {
							ui.Text("节点")
						}
					}).Expanded(g.outlineTblExp).Select(g.outlineTblSel).Sort(g.outlineTblSort).
						Style(s.Height(160), s.Width(s.Fill), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
						Key("demo-outlinetable")
				})
			})
		},
	})
}

func (g *galleryApp) sortedDemoTableRows() []*demoTableRow {
	sortOrder := g.tableSort.Get()
	rows := slices.Clone(g.tableRows)
	slices.SortStableFunc(rows, func(a, b *demoTableRow) int {
		var d int
		switch sortOrder.Column {
		case "kind":
			d = strings.Compare(a.Kind, b.Kind)
		case "size":
			d = a.Size - b.Size
		default:
			d = strings.Compare(strings.ToLower(a.Name.Peek()), strings.ToLower(b.Name.Peek()))
		}
		if sortOrder.Descending {
			d = -d
		}
		return d
	})
	return rows
}

func demoGridColor(n int) s.Color {
	palette := []string{
		"#3b82f6", "#6366f1", "#8b5cf6", "#ec4899",
		"#f43f5e", "#f97316", "#f59e0b", "#10b981",
		"#14b8a6", "#06b6d4", "#0ea5e9", "#64748b",
	}
	return s.Hex(palette[n%len(palette)])
}

func (g *galleryApp) registerOverlayDemos() {
	g.addItem(componentItem{
		ID:        "ui-progress-spinner",
		Category:  "overlays",
		Package:   "ui",
		Name:      "ui.ProgressBar / ui.Spinner",
		Title:     "进度条与加载指示器",
		Summary:   "ProgressBar 传入 0..1 显示确定进度，传入负数（如 -1）自动进入不确定动画；Spinner 为旋转等待指示器。",
		Signature: `ui.ProgressBar(progressSig) / ui.ProgressBar(-1) / ui.Spinner()`,
		Keywords:  []string{"progress", "progressbar", "spinner", "loading", "进度条", "加载中"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Spinner().Key("demo-spinner").Label("加载中")
					ui.ProgressBar(g.progressVal).Key("demo-prog-det").Style(s.Grow(1)).Label("确定进度")
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", g.progressVal.Get()*100) }).Style(s.FontSize(12), s.Width(40), s.TextAlign(s.End))
				})
				ui.Slider(g.progressVal, 0, 1).Key("prog-slider").Style(s.Width(s.Fill))
				ui.ProgressBar(-1).Key("demo-prog-ind").Style(s.Width(s.Fill)).Label("不确定进度")
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-meter",
		Category:  "overlays",
		Package:   "ui",
		Name:      "ui.Meter",
		Title:     "带阈值分级的仪表条",
		Summary:   "通过 ui.MeterLevels 设置 Warning / Critical 阈值，数值越过阈值时自动变色（常用于磁盘、电量、内存监控）。",
		Signature: `ui.Meter(valSig, 0, 100, &ui.MeterLevels{Warning: 70, Critical: 90})`,
		Keywords:  []string{"meter", "meterlevels", "gauge", "仪表条", "容量"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Meter(g.meterVal, 0, 100, &ui.MeterLevels{Warning: 70, Critical: 90}).Key("demo-meter").Style(s.Grow(1))
					ui.Text(func() string { return fmt.Sprintf("%.0f / 100", g.meterVal.Get()) }).Style(s.FontSize(12), s.Width(62), s.TextAlign(s.End))
				})
				ui.Slider(g.meterVal, 0, 100).Key("meter-slider").Style(s.Width(s.Fill))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-modal-alert-overlay",
		Category:  "overlays",
		Package:   "ui",
		Name:      "ui.Dialog / ui.AlertDialog / ui.Overlay",
		Title:     "模态框、警告弹窗与顶层浮层",
		Summary:   "Dialog 提供标准对话框容器；AlertDialog 自动生成带回调的按钮；Overlay 直接渲染至窗口最顶层。",
		Signature: `ui.Dialog(openSig, fn) / ui.AlertDialog(openSig, title, msg, ui.AlertButton{...})`,
		Keywords:  []string{"modal", "alertdialog", "overlay", "dialog", "弹窗", "对话框"},
		Render: func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					ui.PrimaryButton("打开 Dialog").Key("open-modal").OnClick(func() {
						g.modalOpen.Set(true)
					})
					ui.Button("打开 AlertDialog").Key("open-alert").OnClick(func() {
						g.alertOpen.Set(true)
					})
					ui.Button("打开 Overlay").Key("open-overlay").OnClick(func() {
						g.overlayOpen.Set(true)
					})
				})
				ui.Text(func() string {
					return fmt.Sprintf("Dialog: %s · AlertDialog 上次按钮索引: %d", g.modalResult.Get(), g.lastAlertResult.Get())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-popover",
		Category:  "overlays",
		Package:   "ui",
		Name:      "ui.Popover",
		Title:     "锚定弹出面板",
		Summary:   "锚定在任意 Element 旁弹出的浮层容器，自动处理边界翻转、点击外部关闭及 Esc 关闭。",
		Signature: `ui.Popover(anchorBtn, openSig, func(panel ui.Element) { ... })`,
		Keywords:  []string{"popover", "popup", "弹出面板"},
		Render: func() {
			anchor := ui.Button("点击开关 Popover").Key("pop-anchor")
			anchor.OnClick(func() {
				g.popoverOpen.Set(!g.popoverOpen.Peek())
			})
			ui.Popover(anchor, g.popoverOpen, func(panel ui.Element) {
				panel.Key("demo-popover")
				ui.Column().Style(s.Width(220), s.Padding(12), s.Gap(8)).Children(func() {
					ui.Text("Popover 面板").Style(s.FontSize(13), s.FontWeight(s.Bold))
					ui.Text("自动定位在锚点按钮旁，点击空白处关闭。").Style(s.FontSize(12))
					ui.Switch(g.switchOn, "内置开关").Key("pop-sw")
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-tooltip-contextmenu",
		Category:  "overlays",
		Package:   "ui",
		Name:      "Element.Tooltip / Element.ContextMenu",
		Title:     "悬停提示与右键上下文菜单",
		Summary:   "链式挂载到任意元素上的原生 Tooltip 气泡与 ContextMenu 右键菜单（支持子菜单与快捷键标注）。",
		Signature: `btn.Tooltip("提示") / box.ContextMenu(func(m *ui.Menu) { m.Item("复制").OnClick(...) })`,
		Keywords:  []string{"tooltip", "contextmenu", "menu", "右键菜单", "气泡提示"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Button("悬停看 Tooltip").Key("tip-btn").
						Tooltip("这是通过 Element.Tooltip 挂载的悬停提示气泡")

					zone := ui.Box().Key("ctx-zone").Style(
						s.Padding(8, 14), s.Radius(6), s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer),
					).ContextMenu(func(m *ui.Menu) {
						m.Item("刷新数据").Shortcut(ui.Cmd, ui.KeyR).OnClick(func() {
							g.ctxLastAct.Set("刷新数据")
						})
						m.Submenu("更多操作", func(sub *ui.Menu) {
							sub.Item("导出配置").OnClick(func() {
								g.ctxLastAct.Set("导出配置")
							})
						})
						m.Separator()
						m.Item("禁用项").Disabled(true)
					})
					zone.Children(func() {
						ui.Text("在此区域点击鼠标右键").Style(s.FontSize(12))
					})
				})
				ui.Show(func() bool { return g.ctxLastAct.Get() != "" }, func() {
					ui.Text(func() string { return "右键菜单选择: " + g.ctxLastAct.Get() }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-toast",
		Category:  "overlays",
		Package:   "ui",
		Name:      "Context.Toast / Context.AddToast",
		Title:     "轻提示通知 (Toast)",
		Summary:   "c.Toast 发送简短提示；c.AddToast(ui.Toast{...}) 支持标题、描述、类型与带回调的动作按钮。",
		Signature: `c.Toast("操作成功") / c.AddToast(ui.Toast{Title: "已删除", Action: "撤销", OnAction: fn})`,
		Keywords:  []string{"toast", "addtoast", "notification", "轻提示", "通知"},
		Render: func() {
			c := ui.Current()
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Button("触发普通 Toast").Key("toast-simple").OnClick(func() {
					c.Toast("这是一条快捷 Toast 提示")
				})
				ui.PrimaryButton("触发带动作按钮 Toast").Key("toast-action").OnClick(func() {
					c.AddToast(ui.Toast{
						Title:       "已归档 3 个项目",
						Description: "可在 8 秒内点击右侧按钮撤销",
						Type:        "success",
						Action:      "撤销",
						OnAction: func() {
							c.Toast("已撤销归档操作")
						},
					})
				})
			})
		},
	})
}
