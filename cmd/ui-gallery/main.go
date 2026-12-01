// MyGo 原生 UI 组件调试器：集中展示 github.com/egoist/mygo 的所有原生 UI 组件及其 Go API 名称，
// 支持实时搜索、深浅色与强调色切换、自绘/系统菜单切换、交互预览及一键复制组件名与示例代码。
//
// 运行方式：
//
//	go run -tags mygo_nowebview ./cmd/ui-gallery
package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"carrydock/internal/settings"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/egoist/mygo/ui/richtext"
)

type componentCategory struct {
	ID      string
	Title   string
	Section int // 0: 核心组件 (ui), 1: 扩展与底层原语
	Desc    string
	Icon    *ui.SVG
}

type componentItem struct {
	ID        string
	Category  string
	Package   string // "ui", "ui/chart", "ui/editor", "ui/markdown", "ui/richtext", "ui/mobile"
	Name      string // 精确 Go API 名称
	Title     string // 中文展示名
	Summary   string // 简要说明与选型建议
	Signature string // 可复制的最小调用示例
	Keywords  []string
	Wide      bool
	Render    func(c *ui.Context)
}

type galleryApp struct {
	win *mygo.Window

	// 顶部全局调试栏与导航状态
	searchQuery     string
	focusSearch     bool
	selectedCat     string
	themeMode       int // 0=跟随系统, 1=浅色, 2=深色
	accent          ui.Color
	useCustomAccent bool
	drawnMenus      bool
	mobileLook      int // 0=Cupertino, 1=Material
	contentScroll   ui.ScrollState
	sidebarSections [2]bool
	copyFn          func(string)

	// 注册的分类与组件清单
	categories []componentCategory
	items      []componentItem
	catMap     map[string]componentCategory
	catCounts  map[string]int

	// 演示资源
	demoBmp    *ui.Bitmap
	demoCanvas *ui.Canvas
	demoVideo  *ui.VideoPlayer

	// 1. layout 状态
	splitPx     float32
	splitPct    float32
	splitVertPx float32

	// 2. display 状态
	editableStr string

	// 3. buttons 状态
	btnClicks     int
	splitCount    int
	splitLastAct  string
	menuLastAct   string
	popoverAct    string
	toggleOn      bool
	fmtBold       bool
	fmtItalic     bool
	fmtUnderline  bool
	toolbarFilter string

	// 4. inputs 状态
	inputStr     string
	inputPwd     string
	inputBuf     *ui.TextBuffer
	areaStr      string
	areaBuf      *ui.TextBuffer
	searchDemo   string
	numVal       float64
	decimalStr   string
	stepperVal   float64
	autoCity     string
	tokenTags    []string
	findOpen     bool
	findQuery    string
	findMatchIdx int
	formName     string
	formEmail    string
	formRole     string
	formAgree    bool

	// 5. selection 状态
	chkAgree      bool
	triState      ui.CheckState
	chkA, chkB    bool
	switchOn      bool
	radioChoice   string
	selectVal     string
	comboVal      string
	sliderVal     float64
	stepSliderVal float64
	rangeLow      float64
	rangeHigh     float64
	ratingVal     int
	dateVal       time.Time
	timeVal       time.Time
	calDate       time.Time
	wellColor     ui.Color
	pickerColor   ui.Color

	// 6. navigation 状态
	tabIdx          int
	segIdx          int
	crumbChosen     int
	crumbDepth      int
	miniSidebarSel  string
	miniSideOpen    bool
	miniRouter      *ui.Router
	collapsibleOpen bool
	accOpen         [3]bool

	// 7. data 状态
	listState      ui.ListState
	listSel        int
	gridState      ui.GridState
	gridSel        int
	gridChosen     ui.Selection[int]
	gridOrder      []int
	tableState     ui.ListState
	tableSel       int
	tableChosen    ui.Selection[int]
	tableSort      ui.SortOrder
	tableRows      []demoTableRow
	treeOpen       [3]bool
	outlineState   ui.OutlineState[string]
	outlineSel     int
	outlineTbl     ui.OutlineState[string]
	outlineTblSel  int
	outlineTblSort ui.SortOrder

	// 8. overlays & feedback 状态
	progressVal     float64
	meterVal        float64
	modalOpen       bool
	modalResult     string
	alertOpen       bool
	lastAlertResult int
	popoverOpen     bool
	overlayOpen     bool
	ctxLastAct      string

	// 9. rich (chart/markdown/richtext/editor) 状态
	chartSales    []float64
	chartMonth    int
	mdOpts        markdown.Options
	mdText        string
	mdStreaming   bool
	mdStreamSeq   int
	richDoc       *richtext.Document
	codeOrig      *editor.Buffer
	codeEdit      *editor.State
	codeDiff      *editor.DiffState
	codeDiffSplit int
	codeSoftWrap  bool

	// 10. mobile 状态
	mobileTab             int
	mobileSwitch          bool
	mobileWheelIdx        int
	mobileDate            time.Time
	mobileTime            time.Time
	mobilePages           mobile.PageState
	mobileSwipeLog        string
	mobileZoom            mobile.ZoomState
	mobileFabClicks       int
	mobileInkClicks       int
	mobileSheetOpen       bool
	mobileActionSheetOpen bool
	mobileDrawerOpen      bool
	mobileActionResult    string

	// 11. primitives (*Base) 状态
	baseBtnClicks  int
	baseSwitchOn   bool
	baseChk        bool
	baseTri        ui.CheckState
	baseRadio      string
	baseToggle     bool
	baseSliderVal  float64
	baseTabIdx     int
	baseSegIdx     int
	baseSelectVal  string
	baseSelectOpen bool
	baseCollOpen   bool
	baseAccOpen    [2]bool
	basePopOpen    bool
}

type demoTableRow struct {
	ID   int
	Name string
	Kind string
	Size int
}

func main() {
	app := newGalleryApp()
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "MyGo 原生 UI 组件调试器 (v0.10.0)",
			Width:     1240,
			Height:    820,
			MinWidth:  860,
			MinHeight: 560,
			StateKey:  "mygo-ui-gallery",
			Content:   ui.View(app.View),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func newGalleryApp() *galleryApp {
	now := time.Date(2026, 12, 1, 14, 30, 0, 0, time.Local)
	gridOrder := make([]int, 48)
	for i := range gridOrder {
		gridOrder[i] = i
	}

	g := &galleryApp{
		selectedCat:     "overview",
		accent:          ui.Hex("#2563eb"),
		drawnMenus:      true,
		sidebarSections: [2]bool{true, true},
		copyFn:          func(s string) { mygo.Clipboard.WriteText(s) },

		splitPx:     140,
		splitPct:    0.45,
		splitVertPx: 72,
		editableStr: "点击或双击此处即可就地编辑这段文字",

		splitLastAct:  "尚未操作",
		menuLastAct:   "尚未选择",
		popoverAct:    "尚未选择",
		toolbarFilter: "全部",

		inputStr:   "MyGo Native UI",
		inputBuf:   ui.NewTextBuffer("基于 TextBuffer 的单行输入"),
		areaStr:    "支持多行输入、选区与快捷键。\n第二行内容示例。",
		areaBuf:    ui.NewTextBuffer("TextAreaBuffer 适合较大文本编辑场景。\n支持多行光标与撤销重做。"),
		numVal:     12,
		decimalStr: "19.95",
		stepperVal: 5,
		autoCity:   "Shanghai",
		tokenTags:  []string{"go", "mygo", "native-ui"},
		findOpen:   true,
		findQuery:  "MyGo",
		formName:   "CarryDock",
		formEmail:  "dev@carrydock.local",
		formRole:   "维护者",
		formAgree:  true,

		chkAgree:      true,
		triState:      ui.CheckMixed,
		chkA:          true,
		switchOn:      true,
		radioChoice:   "standard",
		selectVal:     "中等 (Medium)",
		comboVal:      "JetBrains Mono",
		sliderVal:     62,
		stepSliderVal: 50,
		rangeLow:      120,
		rangeHigh:     360,
		ratingVal:     4,
		dateVal:       now,
		timeVal:       now,
		calDate:       now,
		wellColor:     ui.Hex("#10b981"),
		pickerColor:   ui.Hex("#6366f1"),

		crumbDepth:     3,
		miniSidebarSel: "inbox",
		miniSideOpen:   true,
		miniRouter:     ui.NewRouter("/home"),
		accOpen:        [3]bool{true, false, false},

		gridOrder: gridOrder,
		tableRows: []demoTableRow{
			{ID: 1, Name: "app.go", Kind: "Go Source", Size: 42},
			{ID: 2, Name: "home_view.go", Kind: "Go Source", Size: 28},
			{ID: 3, Name: "settings.json", Kind: "Config", Size: 4},
			{ID: 4, Name: "icon.png", Kind: "PNG Image", Size: 128},
			{ID: 5, Name: "README.md", Kind: "Markdown", Size: 11},
			{ID: 6, Name: "CHANGELOG.md", Kind: "Markdown", Size: 19},
		},
		treeOpen: [3]bool{true, false, true},

		progressVal:     0.65,
		meterVal:        78,
		lastAlertResult: -1,

		chartSales: []float64{42, 68, 55, 91, 74, 83},
		chartMonth: -1,

		mobileDate:    now,
		mobileTime:    now,
		mobileSwitch:  true,
		mobileZoom:    mobile.ZoomState{Scale: 1},
		baseSwitchOn:  true,
		baseRadio:     "card-a",
		baseSliderVal: 45,
		baseSelectVal: "选项 A",
		baseAccOpen:   [2]bool{true, false},
	}

	g.miniRouter.Transition = ui.TransitionNone
	g.demoBmp = makeDemoBitmap()
	g.demoCanvas = makeDemoCanvas()
	g.demoVideo = makeDemoGIFPlayer()
	g.initRichDemos()
	g.initCategoriesAndItems()
	return g
}

func (g *galleryApp) initCategoriesAndItems() {
	g.categories = []componentCategory{
		{ID: "overview", Title: "组件总览索引", Section: 0, Desc: "按包与分类汇总全部 MyGo 原生组件，点击任意组件标签即可快速定位或搜索。", Icon: iconGrid},
		{ID: "layout", Title: "布局与容器", Section: 0, Desc: "弹性行列、CSS Grid、分隔线、滚动区域、可拖拽分栏及局部主题隔离。", Icon: iconLayers},
		{ID: "display", Title: "文本与媒体", Section: 0, Desc: "文本、富文本 Span、就地编辑、链接、徽标、头像、SVG 图标、位图与动图。", Icon: iconEye},
		{ID: "buttons", Title: "按钮与工具栏", Section: 0, Desc: "标准/主按钮、分裂按钮、下拉菜单按钮、双态切换按钮与工具栏。", Icon: iconSpark},
		{ID: "inputs", Title: "文本输入与表单", Section: 0, Desc: "单行/多行输入、TextBuffer、搜索框、数值/高精度输入、补全、标签与表单。", Icon: iconInput},
		{ID: "selection", Title: "选择、滑块与日期色彩", Section: 0, Desc: "复选/三态框、开关、单选、下拉、滑块、评分、日期时间、日历与拾色器。", Icon: iconSliders},
		{ID: "navigation", Title: "导航与折叠面板", Section: 0, Desc: "标签页、分段器、面包屑、侧边栏、Router 路由历史与折叠/手风琴。", Icon: iconCompass},
		{ID: "data", Title: "虚拟列表、表格与树", Section: 0, Desc: "高性能虚拟化 List、GridView、可排序可调宽 Table、Tree 与 OutlineTable。", Icon: iconTable},
		{ID: "overlays", Title: "反馈与浮层弹窗", Section: 0, Desc: "进度条、加载圈、仪表条、Modal、AlertDialog、Popover、Overlay 与 Toast。", Icon: iconBell},
		{ID: "rich", Title: "图表、Markdown 与编辑器", Section: 1, Desc: "ui/chart 图表、ui/markdown 流式渲染、ui/richtext 富文本与 ui/editor 代码/Diff。", Icon: iconCode},
		{ID: "mobile", Title: "移动端组件 (ui/mobile)", Section: 1, Desc: "支持 Cupertino / Material 外观切换的移动端栏、滚轮、分页、滑动行与抽屉。", Icon: iconPhone},
		{ID: "primitives", Title: "无样式基础原语 (*Base)", Section: 1, Desc: "保留完整无障碍与交互逻辑、由开发者完全自定义样式的 Headless 原语组件。", Icon: iconPuzzle},
	}
	g.catMap = make(map[string]componentCategory, len(g.categories))
	for _, cat := range g.categories {
		g.catMap[cat.ID] = cat
	}

	g.registerLayoutDemos()
	g.registerDisplayDemos()
	g.registerButtonDemos()
	g.registerInputDemos()
	g.registerSelectionDemos()
	g.registerNavigationDemos()
	g.registerDataDemos()
	g.registerOverlayDemos()
	g.registerRichDemos()
	g.registerMobileDemos()
	g.registerPrimitiveDemos()

	g.catCounts = make(map[string]int, len(g.categories))
	for _, it := range g.items {
		g.catCounts[it.Category]++
	}
}

func (g *galleryApp) addItem(item componentItem) {
	g.items = append(g.items, item)
}

func (g *galleryApp) copyText(c *ui.Context, text string) {
	if g.copyFn != nil {
		g.copyFn(text)
	}
	c.Toast("已复制: " + text)
}

func (g *galleryApp) applyTheme(c *ui.Context) {
	base := *c.Theme()
	switch g.themeMode {
	case 1:
		if base.Dark {
			base = *ui.LightTheme().WithPreferences(c.Preferences())
		}
	case 2:
		if !base.Dark {
			base = *ui.DarkTheme().WithPreferences(c.Preferences())
		}
	}
	if g.useCustomAccent {
		base = *base.WithAccent(g.accent)
	}
	base.Radius = 8
	base.Font = settings.BuildFontStack("")
	c.SetTheme(&base)

	if g.drawnMenus {
		c.SetMenuPresentation(ui.PopoverMenus)
	} else {
		c.SetMenuPresentation(ui.SystemMenus)
	}
}

func (g *galleryApp) View(c *ui.Context) {
	g.applyTheme(c)
	if g.mobileLook == 1 {
		mobile.SetLook(mobile.Material)
	} else {
		mobile.SetLook(mobile.Cupertino)
	}

	if c.Shortcut(ui.Cmd, ui.KeyF) {
		g.focusSearch = true
	}

	t := c.Theme()

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		g.topDebugBar(c)
		ui.Divider(c)
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			g.sidebarNav(c)
			ui.Divider(c)
			g.mainContent(c)
		})
	})

	g.renderWindowOverlays(c)
}

func (g *galleryApp) topDebugBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(10, 16).Gap(10).AlignItems(ui.Center).Background(t.Surface).Wrap().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPuzzle).FontSize(18).TextColor(t.Accent)
			ui.Text(c, "MyGo UI 组件调试器").FontSize(15).Bold().NoWrap()
			ui.Badge(c, fmt.Sprintf("%d 组组件", len(g.items)))
		})

		sf := ui.SearchField(c.Key("global-search"), &g.searchQuery).
			Placeholder("搜索组件名 / 中文名 / 用途（如 SplitButton、表格、chart、Base...）").
			Label("全局搜索组件").
			Width(340).
			Grow(1)
		if g.focusSearch {
			sf.Focus()
			g.focusSearch = false
		}
		if strings.TrimSpace(g.searchQuery) != "" {
			if ui.Button(c.Key("clear-search-top"), "清除").Padding(4, 10).Clicked() {
				g.searchQuery = ""
			}
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Segmented(c.Key("theme-mode-seg"), &g.themeMode, "跟随系统", "浅色", "深色")

			well := ui.ColorWell(c.Key("accent-well"), &g.accent).Label("全局强调色")
			if well.Changed() {
				g.useCustomAccent = true
			}
			if g.useCustomAccent {
				if ui.Button(c.Key("reset-accent"), "重置色").Padding(4, 8).Clicked() {
					g.useCustomAccent = false
				}
			}

			ui.Toggle(c.Key("drawn-menus-toggle"), &g.drawnMenus, "自绘菜单").
				Tooltip("切换 ui.PopoverMenus（窗口自绘菜单）与 ui.SystemMenus（系统原生菜单）")
		})
	})
}

func (g *galleryApp) sidebarNav(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(236).Shrink(0).FillHeight().Background(t.Surface).PaddingY(8).Children(func() {
		prevCat := g.selectedCat
		sb := ui.Sidebar(c.Key("main-sidebar"), &g.selectedCat, func() {
			for _, cat := range g.categories {
				if cat.ID == "overview" {
					item := ui.SidebarItem(c.Key("nav-"+cat.ID), cat.ID, cat.Icon, cat.Title)
					item.Children(func() {
						ui.Badge(c, fmt.Sprintf("%d", len(g.items)))
					})
					break
				}
			}

			ui.SidebarSection(c.Key("sec-core"), "核心组件 (ui)", &g.sidebarSections[0], func() {
				for _, cat := range g.categories {
					if cat.Section != 0 || cat.ID == "overview" {
						continue
					}
					item := ui.SidebarItem(c.Key("nav-"+cat.ID), cat.ID, cat.Icon, cat.Title)
					item.Children(func() {
						ui.Badge(c, fmt.Sprintf("%d", g.catCounts[cat.ID]))
					})
				}
			})

			ui.SidebarSection(c.Key("sec-ext"), "扩展与底层原语", &g.sidebarSections[1], func() {
				for _, cat := range g.categories {
					if cat.Section != 1 {
						continue
					}
					item := ui.SidebarItem(c.Key("nav-"+cat.ID), cat.ID, cat.Icon, cat.Title)
					item.Children(func() {
						ui.Badge(c, fmt.Sprintf("%d", g.catCounts[cat.ID]))
					})
				}
			})
		}).Grow(1).FillWidth().Label("组件分类导航")

		if sb.Changed() || g.selectedCat != prevCat {
			g.searchQuery = ""
			g.contentScroll.Y = 0
		}
	})
}

func (g *galleryApp) mainContent(c *ui.Context) {
	ui.Scroll(c.Key("main-scroll")).TrackScroll(&g.contentScroll).Grow(1).Basis(0).FillHeight().Children(func() {
		ui.Column(c).Padding(20, 24).Gap(16).FillWidth().Children(func() {
			q := strings.TrimSpace(g.searchQuery)
			if q != "" {
				g.renderSearchResults(c, q)
				return
			}
			if g.selectedCat == "overview" {
				g.renderOverviewPage(c)
				return
			}
			g.renderCategoryPage(c, g.selectedCat)
		})
	})
}

func (g *galleryApp) matchItems(query string) []componentItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return g.items
	}
	var out []componentItem
	for _, it := range g.items {
		if strings.Contains(strings.ToLower(it.Name), q) ||
			strings.Contains(strings.ToLower(it.Title), q) ||
			strings.Contains(strings.ToLower(it.Package), q) ||
			strings.Contains(strings.ToLower(it.Summary), q) ||
			strings.Contains(strings.ToLower(it.Signature), q) {
			out = append(out, it)
			continue
		}
		matchedKw := false
		for _, kw := range it.Keywords {
			if strings.Contains(strings.ToLower(kw), q) {
				matchedKw = true
				break
			}
		}
		if matchedKw {
			out = append(out, it)
		}
	}
	return out
}

func (g *galleryApp) renderSearchResults(c *ui.Context, query string) {
	t := c.Theme()
	matches := g.matchItems(query)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Textf(c, "搜索结果: %q", query).FontSize(20).Bold()
		ui.Badge(c, fmt.Sprintf("匹配 %d 项", len(matches)))
		ui.Spacer(c)
		if ui.Button(c.Key("btn-clear-search-page"), "返回当前分类").Clicked() {
			g.searchQuery = ""
		}
	})

	if len(matches) == 0 {
		ui.Column(c).Padding(32).Gap(10).Radius(10).Background(t.Surface).Border(1, t.Border).Center().Children(func() {
			ui.Text(c, "没有找到匹配的 MyGo UI 组件").FontSize(15).Bold()
			ui.Text(c, "可以尝试搜索英文 API 名称（如 Button、Table、Slider、Base）或中文关键词（如 表格、日期、弹窗）。").
				FontSize(13).TextColor(t.TextMuted)
			if ui.PrimaryButton(c.Key("empty-reset-search"), "清空搜索").Clicked() {
				g.searchQuery = ""
			}
		})
		return
	}

	g.renderItemGrid(c, matches, true)
}

func (g *galleryApp) renderOverviewPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "MyGo 原生 UI 组件总览索引").FontSize(22).Bold()
		ui.Textf(c, "共收录 %d 组组件示例，涵盖 ui、ui/chart、ui/editor、ui/markdown、ui/richtext 与 ui/mobile。点击分类卡片或任意组件名称即可直达预览与复制代码。", len(g.items)).
			FontSize(13).TextColor(t.TextMuted)
	})

	// 1. 分类卡片导览
	ui.Row(c).Gap(12).Wrap().AlignItems(ui.Stretch).Children(func() {
		for _, cat := range g.categories {
			if cat.ID == "overview" {
				continue
			}
			cat := cat
			card := ui.Column(c.Key("ov-cat-"+cat.ID)).
				Basis(260).Grow(1).Padding(14).Gap(6).Radius(10).
				Background(t.Surface).Border(1, t.Border).Cursor(ui.CursorPointer)
			if card.Hovered() {
				card.Border(1, t.Accent)
			}
			card.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, cat.Icon).FontSize(15).TextColor(t.Accent)
					ui.Text(c, cat.Title).FontSize(14).Bold().Grow(1)
					ui.Badge(c, fmt.Sprintf("%d", g.catCounts[cat.ID]))
				})
				ui.Text(c, cat.Desc).FontSize(12).TextColor(t.TextMuted)
			})
			if card.Clicked() {
				g.selectedCat = cat.ID
				g.contentScroll.Y = 0
			}
		}
	})

	// 2. 按 Go 包分组的全部组件名称速查表
	pkgOrder := []string{"ui", "ui/chart", "ui/editor", "ui/markdown", "ui/richtext", "ui/mobile"}
	pkgLabels := map[string]string{
		"ui":          "核心 UI 包 (github.com/egoist/mygo/ui)",
		"ui/chart":    "图表包 (github.com/egoist/mygo/ui/chart)",
		"ui/editor":   "代码编辑器与 Diff (github.com/egoist/mygo/ui/editor)",
		"ui/markdown": "Markdown 渲染 (github.com/egoist/mygo/ui/markdown)",
		"ui/richtext": "富文本编辑器 (github.com/egoist/mygo/ui/richtext)",
		"ui/mobile":   "移动端组件库 (github.com/egoist/mygo/ui/mobile)",
	}

	for _, pkg := range pkgOrder {
		var pkgItems []componentItem
		for _, it := range g.items {
			if it.Package == pkg {
				pkgItems = append(pkgItems, it)
			}
		}
		if len(pkgItems) == 0 {
			continue
		}
		ui.Column(c.Key("ov-pkg-"+pkg)).Padding(14).Gap(10).Radius(10).
			Background(t.Surface).Border(1, t.Border).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, pkgLabels[pkg]).FontSize(13).Bold()
				ui.Badge(c, fmt.Sprintf("%d 组", len(pkgItems)))
			})
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, it := range pkgItems {
					it := it
					chip := ui.Row(c.Key("chip-"+it.ID)).Padding(5, 10).Gap(6).Radius(6).
						AlignItems(ui.Center).Background(t.Background).Border(1, t.Border).
						Cursor(ui.CursorPointer).Tooltip(it.Title + "：" + it.Summary)
					if chip.Hovered() {
						chip.Border(1, t.Accent).Background(t.Accent.Alpha(0.08))
					}
					chip.Children(func() {
						ui.Text(c, it.Name).FontSize(12).Bold().TextColor(t.Accent)
						ui.Text(c, it.Title).FontSize(11).TextColor(t.TextMuted)
					})
					if chip.Clicked() {
						g.selectedCat = it.Category
						g.searchQuery = it.Name
						g.contentScroll.Y = 0
					}
				}
			})
		})
	}
}

func (g *galleryApp) renderCategoryPage(c *ui.Context, catID string) {
	t := c.Theme()
	cat, ok := g.catMap[catID]
	if !ok {
		return
	}

	var catItems []componentItem
	for _, it := range g.items {
		if it.Category == catID {
			catItems = append(catItems, it)
		}
	}

	ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Column(c).Gap(4).Grow(1).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, cat.Icon).FontSize(18).TextColor(t.Accent)
				ui.Text(c, cat.Title).FontSize(22).Bold()
				ui.Badge(c, fmt.Sprintf("%d 组", len(catItems)))
			})
			ui.Text(c, cat.Desc).FontSize(13).TextColor(t.TextMuted)
		})
		if catID == "mobile" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "外观风格:").FontSize(12).TextColor(t.TextMuted)
				ui.Segmented(c.Key("mobile-look-seg"), &g.mobileLook, "Cupertino (iOS)", "Material")
			})
		}
	})

	g.renderItemGrid(c, catItems, false)
}

func (g *galleryApp) renderItemGrid(c *ui.Context, list []componentItem, showCategoryBadge bool) {
	// 按普通卡片与全宽卡片顺序排列，保持 Wrap 弹性自适应
	ui.Row(c).Gap(14).Wrap().AlignItems(ui.Start).Children(func() {
		for _, it := range list {
			g.renderComponentCard(c, it, showCategoryBadge)
		}
	})
}

func (g *galleryApp) renderComponentCard(c *ui.Context, it componentItem, showCategoryBadge bool) {
	t := c.Theme()
	card := ui.Column(c.Key("card-"+it.ID)).
		Padding(14).Gap(10).Radius(10).
		Background(t.Surface).Border(1, t.Border).MinWidth(0)
	if it.Wide {
		card.FillWidth()
	} else {
		card.Basis(430).Grow(1)
	}

	card.Children(func() {
		// 卡片顶部：API 名称高亮标签 + 包名 + 中文标题 + 一键复制按钮
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Box(c).Padding(3, 8).Radius(6).Background(t.Accent.Alpha(0.14)).Children(func() {
				ui.Text(c, it.Name).FontSize(13).Bold().TextColor(t.Accent).NoWrap()
			})
			ui.Box(c).Padding(2, 7).Radius(5).Background(t.Background).Border(1, t.Border).Children(func() {
				ui.Text(c, it.Package).FontSize(11).TextColor(t.TextMuted).NoWrap()
			})
			if showCategoryBadge {
				if cat, ok := g.catMap[it.Category]; ok {
					ui.Badge(c, cat.Title)
				}
			}
			ui.Text(c, it.Title).FontSize(14).Bold()
			ui.Spacer(c)
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c.Key("copy-name-"+it.ID), "复制名称").Padding(3, 8).FontSize(11).Clicked() {
					g.copyText(c, it.Name)
				}
				if ui.Button(c.Key("copy-code-"+it.ID), "复制代码").Padding(3, 8).FontSize(11).Clicked() {
					g.copyText(c, it.Signature)
				}
			})
		})

		// 用途说明
		ui.Text(c, it.Summary).FontSize(12).TextColor(t.TextMuted)

		// 实时交互预览区
		ui.Column(c.Key("preview-"+it.ID)).
			Padding(12).Gap(8).Radius(8).
			Background(t.Background).Border(1, t.Border).FillWidth().Children(func() {
			it.Render(c)
		})

		// 底部调用签名
		ui.Box(c).Padding(6, 10).Radius(6).Background(t.Background).FillWidth().Children(func() {
			ui.Text(c, it.Signature).FontSize(11).TextColor(t.TextMuted).
				Font("Cascadia Code, Consolas, monospace")
		})
	})
}

func (g *galleryApp) renderWindowOverlays(c *ui.Context) {
	t := c.Theme()

	// 1. ui.Modal
	ui.Modal(c.Key("demo-modal"), &g.modalOpen, func() {
		ui.Column(c).Width(420).Padding(20).Gap(12).Children(func() {
			ui.Text(c, "ui.Modal 模态对话框").FontSize(17).Bold()
			ui.Text(c, "这是一个基于 ui.Modal 构建的居中模态框，点击遮罩、按 Esc 或点击下方按钮可关闭。").
				FontSize(13).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("modal-cancel"), "取消").Clicked() {
					g.modalResult = "点击了取消"
					g.modalOpen = false
				}
				if ui.PrimaryButton(c.Key("modal-ok"), "确认").Clicked() {
					g.modalResult = "点击了确认"
					g.modalOpen = false
					c.Toast("Modal 已确认关闭")
				}
			})
		})
	})

	// 2. ui.AlertDialog
	if choice := ui.AlertDialog(c.Key("demo-alert"), &g.alertOpen, "确认执行此操作？",
		"这是 ui.AlertDialog 原生警告弹窗，支持多按钮并直接返回被点击按钮的索引值。", "立即执行", "稍后再说", "取消"); choice >= 0 {
		g.lastAlertResult = choice
		c.Toast(fmt.Sprintf("AlertDialog 返回索引: %d", choice))
	}

	// 3. ui.Overlay
	if g.overlayOpen {
		ui.Overlay(c, func() {
			backdrop := ui.Box(c.Key("overlay-backdrop")).Fill().Background(ui.RGBA(0, 0, 0, 0.35)).Center()
			backdrop.Children(func() {
				panel := ui.Column(c.Key("overlay-panel")).Width(360).Padding(18).Gap(10).Radius(12).
					Background(t.Surface).Border(1, t.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.25))
				panel.Children(func() {
					ui.Text(c, "ui.Overlay 自定义顶层浮层").FontSize(15).Bold()
					ui.Text(c, "Overlay 会将子元素直接渲染到窗口最顶层，常用于引导蒙版、自定义悬浮面板或全局快捷命令面板。").
						FontSize(12).TextColor(t.TextMuted)
					ui.Row(c).Justify(ui.End).Children(func() {
						if ui.PrimaryButton(c.Key("overlay-close"), "关闭浮层").Clicked() {
							g.overlayOpen = false
						}
					})
				})
			})
			if backdrop.Clicked() {
				g.overlayOpen = false
			}
		})
	}

	// 4. mobile.Sheet
	mobile.Sheet(c, &g.mobileSheetOpen, mobile.SheetOptions{
		Detents: []float32{0.42, 0.8},
		Label:   "移动端底部半屏抽屉",
	}, func() {
		ui.Scroll(c.Key("mobile-sheet-scroll")).Grow(1).Basis(0).Children(func() {
			ui.Column(c).Padding(10, 18).Gap(10).Children(func() {
				ui.Text(c, "mobile.Sheet 底部抽屉").FontSize(18).Bold()
				ui.Text(c, "支持拖动顶部把手在 {0.42, 0.8} 两个高度档位间吸附切换，或下拉关闭。").
					FontSize(13).TextColor(t.TextMuted)
				for i := range 12 {
					mobile.ListRow(c.Key(i), mobile.RowOptions{
						Title:    fmt.Sprintf("抽屉列表项 #%d", i+1),
						Subtitle: "mobile.ListRow 示例",
					})
				}
			})
		})
	})

	// 5. mobile.ActionSheet
	chooseAction := func(label string) func() {
		return func() {
			g.mobileActionResult = label
			c.Toast("ActionSheet 选择了: " + label)
		}
	}
	mobile.ActionSheet(c, &g.mobileActionSheetOpen, mobile.ActionSheetOptions{
		Title:   "mobile.ActionSheet 操作单",
		Message: "请选择要对当前项目执行的操作",
		Cancel:  "取消",
	},
		mobile.Action{Label: "分享链接", OnTap: chooseAction("分享链接")},
		mobile.Action{Label: "创建副本", OnTap: chooseAction("创建副本")},
		mobile.Action{Label: "永久删除", Destructive: true, OnTap: chooseAction("永久删除")},
	)

	// 6. mobile.Drawer
	mobile.Drawer(c, &g.mobileDrawerOpen, mobile.DrawerOptions{Width: 280}, func() {
		ui.Column(c).Padding(16).Gap(10).Fill().Background(t.Surface).Children(func() {
			ui.Text(c, "mobile.Drawer 侧滑抽屉").FontSize(17).Bold()
			ui.Divider(c)
			for _, name := range []string{"收件箱", "已发送", "草稿箱", "回收站"} {
				name := name
				if mobile.ListRow(c.Key("drawer-"+name), mobile.RowOptions{Title: name, Disclosure: true}).Clicked() {
					g.mobileDrawerOpen = false
					c.Toast("抽屉导航点击: " + name)
				}
			}
		})
	})
}
