package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (g *galleryApp) registerNavigationDemos() {
	g.addItem(componentItem{
		ID:        "ui-tabs",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Tabs",
		Title:     "标签页导航",
		Summary:   "顶部分页栏，支持方向键切换焦点和自适应滑块指示条。",
		Signature: `ui.Tabs(c, &tabIdx, "概览", "配置", "日志")`,
		Keywords:  []string{"tabs", "tab", "标签页", "选项卡"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Tabs(c.Key("demo-tabs"), &g.tabIdx, "概览", "参数设置", "调试日志")
				tabBodies := []string{
					"当前显示：概览面板 (Tab 0)",
					"当前显示：参数设置面板 (Tab 1)",
					"当前显示：调试日志面板 (Tab 2)",
				}
				ui.Box(c).Padding(10).Radius(6).Background(t.Surface).Border(1, t.Border).FillWidth().Children(func() {
					ui.Text(c, tabBodies[g.tabIdx]).FontSize(12)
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
		Signature: `ui.Segmented(c, &segIdx, "日", "周", "月")`,
		Keywords:  []string{"segmented", "switch", "分段控件"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Segmented(c.Key("demo-seg"), &g.segIdx, "列表视图", "卡片网格", "紧凑详情")
				ui.Textf(c, "选中索引: %d", g.segIdx).FontSize(12)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-breadcrumbs",
		Category:  "navigation",
		Package:   "ui",
		Name:      "ui.Breadcrumbs",
		Title:     "面包屑路径导航",
		Summary:   "展示当前层级路径，点击前序节点会更新 chosen 并返回 .Changed() == true。",
		Signature: `if ui.Breadcrumbs(c, parts, &chosen).Changed() { depth = chosen }`,
		Keywords:  []string{"breadcrumbs", "path", "面包屑", "路径"},
		Render: func(c *ui.Context) {
			parts := []string{"工作区", "CarryDock", "cmd", "ui-gallery", "main.go"}
			if g.crumbDepth >= len(parts) {
				g.crumbDepth = len(parts) - 1
			}
			ui.Column(c).Gap(8).Children(func() {
				if ui.Breadcrumbs(c.Key("demo-crumbs"), parts[:g.crumbDepth+1], &g.crumbChosen).Label("文件路径").Changed() {
					g.crumbDepth = g.crumbChosen
				}
				ui.Row(c).Gap(8).Children(func() {
					if g.crumbDepth < len(parts)-1 {
						if ui.Button(c.Key("crumb-next"), "进入 "+parts[g.crumbDepth+1]).Padding(3, 8).FontSize(11).Clicked() {
							g.crumbDepth++
						}
					} else {
						if ui.Button(c.Key("crumb-reset"), "重置深度").Padding(3, 8).FontSize(11).Clicked() {
							g.crumbDepth = 2
						}
					}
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
		Signature: `ui.Sidebar(c, &selected, func() { ui.SidebarSection(c, "分组", &open, func() { ui.SidebarItem(...) }) })`,
		Keywords:  []string{"sidebar", "sidebaritem", "sidebarsection", "侧边栏", "导航"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).Height(168).FillWidth().Radius(8).Border(1, t.Border).Background(t.Surface).Children(func() {
				ui.Sidebar(c.Key("mini-sidebar"), &g.miniSidebarSel, func() {
					ui.SidebarSection(c.Key("mini-sec"), "邮箱目录", &g.miniSideOpen, func() {
						ui.SidebarItem(c.Key("ms-inbox"), "inbox", iconFolder, "收件箱").Children(func() {
							ui.Badge(c, "12")
						})
						ui.SidebarItem(c.Key("ms-star"), "star", iconStar, "星标邮件")
						ui.SidebarItem(c.Key("ms-cfg"), "settings", iconGrid, "规则配置")
					})
				}).Width(175).FillHeight().Label("迷你侧边栏")
				ui.Divider(c)
				ui.Column(c).Grow(1).Padding(12).Center().Children(func() {
					ui.Textf(c, "当前路由 ID: %s", g.miniSidebarSel).FontSize(13).Bold()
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
		Signature: `router.View(c, func(r *ui.Route) { if r.Match("/detail/{id}") { ... } })`,
		Keywords:  []string{"router", "route", "backbutton", "forwardbutton", "路由", "历史"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					ui.BackButton(c.Key("rt-back"), g.miniRouter)
					ui.ForwardButton(c.Key("rt-fwd"), g.miniRouter)
					ui.Badge(c, g.miniRouter.Path())
					ui.Spacer(c)
					if ui.Button(c.Key("rt-home"), "首页").Padding(3, 8).FontSize(11).Clicked() {
						g.miniRouter.Push("/home")
					}
					if ui.Button(c.Key("rt-d1"), "详情 #1").Padding(3, 8).FontSize(11).Clicked() {
						g.miniRouter.Push("/detail/1")
					}
					if ui.Button(c.Key("rt-d2"), "详情 #2").Padding(3, 8).FontSize(11).Clicked() {
						g.miniRouter.Push("/detail/2")
					}
				})
				ui.Box(c).Height(68).FillWidth().Radius(6).Background(t.Surface).Border(1, t.Border).Padding(10).Children(func() {
					g.miniRouter.View(c, func(r *ui.Route) {
						switch {
						case r.Match("/home"):
							r.Title("首页")
							ui.Text(c, "Router 首页 (/home) — 点击上方按钮体验栈跳转与 BackButton").FontSize(12)
						case r.Match("/detail/{id}"):
							id := r.Param("id")
							r.Title("详情 " + id)
							ui.Textf(c, "匹配动态参数页面: /detail/%s (CanGoBack=%v)", id, g.miniRouter.CanGoBack()).FontSize(12)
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
		Signature: `ui.Collapsible(c, "高级选项", &open, fn) / ui.Accordion(c, func() { ui.AccordionItem(...) })`,
		Keywords:  []string{"collapsible", "accordion", "accordionitem", "折叠", "手风琴"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(10).FillWidth().Children(func() {
				ui.Collapsible(c.Key("demo-coll"), "展开查看 Collapsible 内部详情", &g.collapsibleOpen, func() {
					ui.Text(c, "这是折叠面板内的补充配置内容，仅在展开时显示。").FontSize(12).TextColor(t.TextMuted)
				})
				ui.Accordion(c.Key("demo-acc"), func() {
					titles := []string{"1. 存储与路径配置", "2. 压缩包解压策略", "3. 更新与诊断"}
					bodies := []string{
						"支持相对路径模式与自定义托管目录。",
						"自动扁平化单层嵌套目录，保留快捷启动预设。",
						"内置 GitHub Releases 流式下载与自更新能力。",
					}
					for i := range titles {
						ui.AccordionItem(c.Key(i), titles[i], &g.accOpen[i], func() {
							ui.Text(c, bodies[i]).FontSize(12).TextColor(t.TextMuted)
						})
					}
				})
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
		Signature: `ui.List(c, &listState, count, func(i int) { ... }).Height(200)`,
		Keywords:  []string{"list", "virtual", "liststate", "虚拟列表", "长列表"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			g.listState.Selected = &g.listSel
			g.listState.Label = func(i int) string { return fmt.Sprintf("虚拟列表项 #%d", i+1) }
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.List(c.Key("demo-list"), &g.listState, 1000, func(i int) {
					ui.Row(c).Padding(6, 10).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Badge(c, fmt.Sprintf("#%04d", i+1))
						ui.Textf(c, "虚拟列表项目 %d", i+1).FontSize(13).Grow(1)
						ui.Text(c, "仅渲染可见行").FontSize(11).TextColor(t.TextMuted)
					})
				}).Height(190).FillWidth().Radius(6).Border(1, t.Border)
				ui.Textf(c, "总行数: 1000 · 当前选中行索引: %d", g.listSel).FontSize(11).TextColor(t.TextMuted)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-gridview",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.GridView",
		Title:     "虚拟化网格视图（支持多选与拖拽排序）",
		Summary:   "按最小列宽自动计算列数的虚拟网格，支持方向键二维移动、Shift/Ctrl 多选与拖拽 Reorder 重排。",
		Signature: `ui.GridView(c, &gridState, count, minW, rowH, func(i int) { ... }).Height(200)`,
		Keywords:  []string{"gridview", "gridstate", "reorder", "虚拟网格", "拖拽排序"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			g.gridState.Key = func(i int) any { return g.gridOrder[i] }
			g.gridState.Selected = &g.gridSel
			g.gridState.Selection = &g.gridChosen
			g.gridState.Label = func(i int) string { return fmt.Sprintf("色块 %d", g.gridOrder[i]) }
			g.gridState.Reorder = func(items []int, to int) {
				moved := make([]int, 0, len(items))
				rest := make([]int, 0, len(g.gridOrder))
				at := -1
				for i, v := range g.gridOrder {
					if i == to {
						at = len(rest)
					}
					if slices.Contains(items, i) {
						moved = append(moved, v)
					} else {
						rest = append(rest, v)
					}
				}
				if at < 0 {
					at = len(rest)
				}
				g.gridOrder = slices.Insert(rest, at, moved...)
			}

			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.GridView(c.Key("demo-gridview"), &g.gridState, len(g.gridOrder), 88, 72, func(i int) {
					n := g.gridOrder[i]
					col := demoGridColor(n)
					ui.Column(c).Fill().Padding(6).Center().Gap(4).Children(func() {
						ui.Box(c).Size(36, 26).Radius(6).Background(col)
						ui.Textf(c, "#%02d", n).FontSize(11)
					})
				}).Height(190).FillWidth().Radius(6).Border(1, t.Border)
				ui.Textf(c, "支持拖动色块调整顺序 · 已多选 %d 项", g.gridChosen.Len()).FontSize(11).TextColor(t.TextMuted)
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
		Signature: `ui.Table(c, &listState, cols, n, func(row, col int) { ... }).Height(200)`,
		Keywords:  []string{"table", "tablecolumn", "sortorder", "表格", "排序", "列宽"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			rows := g.sortedDemoTableRows()
			cols := []ui.TableColumn{
				{Title: "文件名 (可就地编辑)", ID: "name", Sortable: true},
				{Title: "类型", ID: "kind", Width: 120, Sortable: true},
				{Title: "大小", ID: "size", Width: 90, Align: ui.End, Sortable: true},
			}
			g.tableState.Key = func(i int) any { return rows[i].ID }
			g.tableState.Label = func(i int) string { return rows[i].Name }
			g.tableState.Selected = &g.tableSel
			g.tableState.Selection = &g.tableChosen
			g.tableState.Sort = &g.tableSort

			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.Table(c.Key("demo-table"), &g.tableState, cols, len(rows), func(row, col int) {
					r := rows[row]
					switch col {
					case 0:
						ui.EditableText(c, &r.Name)
					case 1:
						ui.Text(c, r.Kind).SingleLine()
					case 2:
						ui.Textf(c, "%d KB", r.Size)
					}
				}).Height(190).FillWidth().Radius(6).Border(1, t.Border)
				ui.Textf(c, "点击列头可排序，拖动列头边框可调宽，拖动列头可换序（当前排序列: %s）", g.tableSort.Column).
					FontSize(11).TextColor(t.TextMuted)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-tree",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.Tree / ui.TreeItem",
		Title:     "声明式树形结构",
		Summary:   "直接用嵌套回调描述中小规模层级树，支持左右键展开收起与首字母快速定位。",
		Signature: `ui.Tree(c, func() { ui.TreeItem(c, "目录", &open, func() { ui.TreeItem(c, "叶子", nil, nil) }) })`,
		Keywords:  []string{"tree", "treeitem", "树形控件", "目录树"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Box(c).Padding(8).Radius(6).Background(t.Surface).Border(1, t.Border).FillWidth().Children(func() {
				ui.Tree(c.Key("demo-tree"), func() {
					ui.TreeItem(c.Key("t-root"), "CarryDock", &g.treeOpen[0], func() {
						ui.TreeItem(c.Key("t-cmd"), "cmd", &g.treeOpen[1], func() {
							ui.TreeItem(c.Key("t-gal"), "ui-gallery/main.go", nil, nil)
						})
						ui.TreeItem(c.Key("t-int"), "internal", &g.treeOpen[2], func() {
							ui.TreeItem(c.Key("t-app"), "app/app.go", nil, nil)
							ui.TreeItem(c.Key("t-set"), "settings/settings.go", nil, nil)
						})
						ui.TreeItem(c.Key("t-mod"), "go.mod", nil, nil)
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-outline",
		Category:  "data",
		Package:   "ui",
		Name:      "ui.Outline / ui.OutlineTable",
		Title:     "虚拟化大纲树与树形表格",
		Summary:   "面向成千上万节点的虚拟化树形控件；Outline 为单列树，OutlineTable 支持多列排序。",
		Signature: `ui.Outline(c, &state, roots, childrenFn, rowFn) / ui.OutlineTable(c, &state, cols, roots, childrenFn, cellFn)`,
		Keywords:  []string{"outline", "outlinetable", "outlinestate", "大纲树", "树形表格"},
		Wide:      true,
		Render: func(c *ui.Context) {
			t := c.Theme()
			roots := []string{"分组 01", "分组 02", "分组 03", "分组 04"}
			children := func(item string) []string {
				if strings.Contains(item, "/") {
					return nil
				}
				return []string{item + "/子项 A", item + "/子项 B", item + "/子项 C"}
			}
			g.outlineState.List.Selected = &g.outlineSel
			g.outlineTbl.List.Selected = &g.outlineTblSel
			g.outlineTbl.List.Sort = &g.outlineTblSort

			ui.Row(c).Gap(12).FillWidth().Wrap().Children(func() {
				ui.Column(c).Gap(4).Basis(260).Grow(1).Children(func() {
					ui.Text(c, "ui.Outline (单列虚拟树)").FontSize(11).TextColor(t.TextMuted)
					ui.Outline(c.Key("demo-outline"), &g.outlineState, roots, children, func(item string) {
						label := item
						if idx := strings.LastIndexByte(item, '/'); idx >= 0 {
							label = item[idx+1:]
						}
						ui.Text(c, label).SingleLine()
					}).Height(160).FillWidth().Radius(6).Border(1, t.Border)
				})
				ui.Column(c).Gap(4).Basis(360).Grow(1).Children(func() {
					ui.Text(c, "ui.OutlineTable (多列虚拟树表)").FontSize(11).TextColor(t.TextMuted)
					cols := []ui.TableColumn{
						{Title: "节点名称", Sortable: true},
						{Title: "类别", Width: 84},
					}
					r2 := append([]string(nil), roots...)
					if g.outlineTblSort.Descending {
						slices.Reverse(r2)
					}
					ui.OutlineTable(c.Key("demo-outlinetable"), &g.outlineTbl, cols, r2, children, func(item string, col int) {
						if col == 0 {
							label := item
							if idx := strings.LastIndexByte(item, '/'); idx >= 0 {
								label = item[idx+1:]
							}
							ui.Text(c, label).SingleLine()
							return
						}
						if children(item) != nil {
							ui.Text(c, "目录")
						} else {
							ui.Text(c, "节点")
						}
					}).Height(160).FillWidth().Radius(6).Border(1, t.Border)
				})
			})
		},
	})
}

func (g *galleryApp) sortedDemoTableRows() []*demoTableRow {
	rows := make([]*demoTableRow, len(g.tableRows))
	for i := range g.tableRows {
		rows[i] = &g.tableRows[i]
	}
	slices.SortStableFunc(rows, func(a, b *demoTableRow) int {
		var d int
		switch g.tableSort.Column {
		case "kind":
			d = strings.Compare(a.Kind, b.Kind)
		case "size":
			d = a.Size - b.Size
		default:
			d = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if g.tableSort.Descending {
			d = -d
		}
		return d
	})
	return rows
}

func demoGridColor(n int) ui.Color {
	palette := []string{
		"#3b82f6", "#6366f1", "#8b5cf6", "#ec4899",
		"#f43f5e", "#f97316", "#f59e0b", "#10b981",
		"#14b8a6", "#06b6d4", "#0ea5e9", "#64748b",
	}
	return ui.Hex(palette[n%len(palette)])
}

func (g *galleryApp) registerOverlayDemos() {
	g.addItem(componentItem{
		ID:        "ui-progress-spinner",
		Category:  "overlays",
		Package:   "ui",
		Name:      "ui.Progress / ui.Spinner",
		Title:     "进度条与加载指示器",
		Summary:   "Progress 传入 0..1 显示确定进度，传入负数（如 -1）自动进入不确定动画；Spinner 为旋转等待指示器。",
		Signature: `ui.Progress(c, 0.65) / ui.Progress(c, -1) / ui.Spinner(c)`,
		Keywords:  []string{"progress", "spinner", "loading", "进度条", "加载中"},
		Render: func(c *ui.Context) {
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Spinner(c.Key("demo-spinner")).Label("加载中")
					ui.Progress(c.Key("demo-prog-det"), g.progressVal).Grow(1).Label("确定进度")
					ui.Textf(c, "%.0f%%", g.progressVal*100).FontSize(12).Width(40).TextAlign(ui.End)
				})
				ui.Slider(c.Key("prog-slider"), &g.progressVal, 0, 1).FillWidth()
				ui.Progress(c.Key("demo-prog-ind"), -1).FillWidth().Label("不确定进度")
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
		Signature: `ui.Meter(c, val, 0, 100, &ui.MeterLevels{Warning: 70, Critical: 90})`,
		Keywords:  []string{"meter", "meterlevels", "gauge", "仪表条", "容量"},
		Render: func(c *ui.Context) {
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Meter(c.Key("demo-meter"), g.meterVal, 0, 100, &ui.MeterLevels{Warning: 70, Critical: 90}).Grow(1)
					ui.Textf(c, "%.0f / 100", g.meterVal).FontSize(12).Width(62).TextAlign(ui.End)
				})
				ui.Slider(c.Key("meter-slider"), &g.meterVal, 0, 100).FillWidth()
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-modal-alert-overlay",
		Category:  "overlays",
		Package:   "ui",
		Name:      "ui.Modal / ui.AlertDialog / ui.Overlay",
		Title:     "模态框、警告弹窗与顶层浮层",
		Summary:   "Modal 提供标准对话框容器；AlertDialog 自动生成按钮并返回索引；Overlay 直接渲染至窗口最顶层。",
		Signature: `ui.Modal(c, &open, fn) / ui.AlertDialog(c, &open, title, msg, "确定", "取消")`,
		Keywords:  []string{"modal", "alertdialog", "overlay", "dialog", "弹窗", "对话框"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).Children(func() {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if ui.PrimaryButton(c.Key("open-modal"), "打开 Modal").Clicked() {
						g.modalOpen = true
					}
					if ui.Button(c.Key("open-alert"), "打开 AlertDialog").Clicked() {
						g.alertOpen = true
					}
					if ui.Button(c.Key("open-overlay"), "打开 Overlay").Clicked() {
						g.overlayOpen = true
					}
				})
				ui.Textf(c, "Modal: %s · AlertDialog 上次按钮索引: %d", g.modalResult, g.lastAlertResult).
					FontSize(11).TextColor(t.TextMuted)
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
		Signature: `ui.Popover(c, anchorBtn, &open, func() { ... })`,
		Keywords:  []string{"popover", "popup", "弹出面板"},
		Render: func(c *ui.Context) {
			anchor := ui.Button(c.Key("pop-anchor"), "点击开关 Popover")
			if anchor.Clicked() {
				g.popoverOpen = !g.popoverOpen
			}
			ui.Popover(c.Key("demo-popover"), anchor, &g.popoverOpen, func() {
				ui.Column(c).Width(220).Padding(12).Gap(8).Children(func() {
					ui.Text(c, "Popover 面板").FontSize(13).Bold()
					ui.Text(c, "自动定位在锚点按钮旁，点击空白处关闭。").FontSize(12)
					ui.Switch(c.Key("pop-sw"), &g.switchOn).Label("内置开关")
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
		Signature: `btn.Tooltip("提示") / box.ContextMenu(func(m *ui.Menu) { m.Item("复制") })`,
		Keywords:  []string{"tooltip", "contextmenu", "menu", "右键菜单", "气泡提示"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
					ui.Button(c.Key("tip-btn"), "悬停看 Tooltip").
						Tooltip("这是通过 Element.Tooltip 挂载的悬停提示气泡")

					zone := ui.Box(c.Key("ctx-zone")).Padding(8, 14).Radius(6).
						Background(t.Surface).Border(1, t.Border).Cursor(ui.CursorPointer).
						ContextMenu(func(m *ui.Menu) {
							if m.Item("刷新数据").Shortcut(ui.Cmd, ui.KeyR).Chosen() {
								g.ctxLastAct = "刷新数据"
							}
							m.Submenu("更多操作", func(sub *ui.Menu) {
								if sub.Item("导出配置").Chosen() {
									g.ctxLastAct = "导出配置"
								}
							})
							m.Separator()
							m.Item("禁用项").Disabled(true)
						})
					zone.Children(func() {
						ui.Text(c, "在此区域点击鼠标右键").FontSize(12)
					})
				})
				if g.ctxLastAct != "" {
					ui.Textf(c, "右键菜单选择: %s", g.ctxLastAct).FontSize(11).TextColor(t.TextMuted)
				}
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
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(8).Wrap().Children(func() {
				if ui.Button(c.Key("toast-simple"), "触发普通 Toast").Clicked() {
					c.Toast("这是一条快捷 Toast 提示")
				}
				if ui.PrimaryButton(c.Key("toast-action"), "触发带动作按钮 Toast").Clicked() {
					c.AddToast(ui.Toast{
						Title:       "已归档 3 个项目",
						Description: "可在 8 秒内点击右侧按钮撤销",
						Type:        "success",
						Action:      "撤销",
						OnAction: func() {
							c.Toast("已撤销归档操作")
						},
					})
				}
			})
		},
	})
}
