// MyGo 原生 UI 组件调试器：集中展示 github.com/egoist/mygo 1.0 的所有原生 UI 组件及其 Go API 名称，
// 支持实时搜索、深浅色与强调色切换、自绘/系统菜单切换、交互预览及一键复制组件名与示例代码。
//
// 运行方式：
//
//	go run -tags mygo_nowebview ./cmd/ui-gallery
package main

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"carrydock/internal/settings"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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
	Render    func()
}

type demoTableRow struct {
	ID   int
	Name *ui.Signal[string]
	Kind string
	Size int
}

type galleryApp struct {
	win *mygo.Window

	// 顶部全局调试栏与导航状态
	searchQuery     *ui.Signal[string]
	focusSearchSeq  *ui.Signal[uint64]
	selectedCat     *ui.Signal[string]
	themeMode       *ui.Signal[int] // 0=跟随系统, 1=浅色, 2=深色
	accent          *ui.Signal[style.Color]
	useCustomAccent *ui.Signal[bool]
	drawnMenus      *ui.Signal[bool]
	mobileLook      *ui.Signal[int] // 0=Cupertino, 1=Material
	contentScroll   *ui.ScrollState
	sidebarSections [2]*ui.Signal[bool]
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
	splitPx     *ui.Signal[float32]
	splitPct    *ui.Signal[float32]
	splitVertPx *ui.Signal[float32]

	// 2. display 状态
	editableStr *ui.Signal[string]

	// 3. buttons 状态
	btnClicks     *ui.Signal[int]
	splitCount    int
	splitLastAct  *ui.Signal[string]
	menuLastAct   *ui.Signal[string]
	popoverAct    *ui.Signal[string]
	toggleOn      *ui.Signal[bool]
	fmtBold       *ui.Signal[bool]
	fmtItalic     *ui.Signal[bool]
	fmtUnderline  *ui.Signal[bool]
	toolbarFilter *ui.Signal[string]

	// 4. inputs 状态
	inputStr     *ui.Signal[string]
	inputPwd     *ui.Signal[string]
	inputRO      *ui.Signal[string]
	inputBuf     *ui.TextBuffer
	inputBufLen  *ui.Signal[int]
	areaStr      *ui.Signal[string]
	areaBuf      *ui.TextBuffer
	searchDemo   *ui.Signal[string]
	numVal       *ui.Signal[float64]
	decimalStr   *ui.Signal[string]
	stepperVal   *ui.Signal[float64]
	autoCity     *ui.Signal[string]
	tokenTags    *ui.Signal[[]string]
	findOpen     *ui.Signal[bool]
	findQuery    *ui.Signal[string]
	findMatchIdx *ui.Signal[int]
	formName     *ui.Signal[string]
	formEmail    *ui.Signal[string]
	formRole     *ui.Signal[string]
	formAgree    *ui.Signal[bool]

	// 5. selection 状态
	chkAgree      *ui.Signal[bool]
	triState      *ui.Signal[ui.CheckState]
	chkA, chkB    *ui.Signal[bool]
	switchOn      *ui.Signal[bool]
	radioChoice   *ui.Signal[string]
	selectVal     *ui.Signal[string]
	comboVal      *ui.Signal[string]
	sliderVal     *ui.Signal[float64]
	stepSliderVal *ui.Signal[float64]
	rangeLow      *ui.Signal[float64]
	rangeHigh     *ui.Signal[float64]
	ratingVal     *ui.Signal[int]
	dateVal       *ui.Signal[time.Time]
	timeVal       *ui.Signal[time.Time]
	calDate       *ui.Signal[time.Time]
	wellColor     *ui.Signal[style.Color]
	pickerColor   *ui.Signal[style.Color]

	// 6. navigation 状态
	tabIdx          *ui.Signal[int]
	segIdx          *ui.Signal[int]
	crumbDepth      *ui.Signal[int]
	miniSidebarSel  *ui.Signal[string]
	miniSideOpen    *ui.Signal[bool]
	miniRouter      *ui.Router
	collapsibleOpen *ui.Signal[bool]
	accOpen         [3]*ui.Signal[bool]

	// 7. data 状态
	listItems      []int
	listSel        *ui.Signal[int]
	gridOrder      *ui.Signal[[]int]
	gridChosen     *ui.Set[int]
	tableRows      []*demoTableRow
	tableChosen    *ui.Set[int]
	tableSort      *ui.Signal[ui.SortOrder]
	treeExpanded   *ui.Set[string]
	outlineExp     *ui.Set[string]
	outlineSel     *ui.Signal[string]
	outlineTblExp  *ui.Set[string]
	outlineTblSel  *ui.Signal[string]
	outlineTblSort *ui.Signal[ui.SortOrder]

	// 8. overlays & feedback 状态
	progressVal     *ui.Signal[float64]
	meterVal        *ui.Signal[float64]
	modalOpen       *ui.Signal[bool]
	modalResult     *ui.Signal[string]
	alertOpen       *ui.Signal[bool]
	lastAlertResult *ui.Signal[int]
	popoverOpen     *ui.Signal[bool]
	overlayOpen     *ui.Signal[bool]
	ctxLastAct      *ui.Signal[string]

	// 9. rich (chart/markdown/richtext/editor) 状态
	chartSales    *ui.Signal[[]float64]
	chartMonth    *ui.Signal[int]
	mdOpts        markdown.Options
	mdText        *ui.Signal[string]
	mdStreaming   *ui.Signal[bool]
	mdStreamSeq   int
	richDoc       *richtext.Document
	codeOrig      *editor.Buffer
	codeEdit      *editor.State
	codeDiff      *editor.DiffState
	codeDiffSplit *ui.Signal[int]
	codeSoftWrap  *ui.Signal[bool]

	// 10. mobile 状态
	mobileTab             *ui.Signal[int]
	mobileSwitch          *ui.Signal[bool]
	mobileWheelIdx        *ui.Signal[int]
	mobileDate            *ui.Signal[time.Time]
	mobileTime            *ui.Signal[time.Time]
	mobilePage            *ui.Signal[int]
	mobileSwipeLog        *ui.Signal[string]
	mobileZoom            *ui.Signal[mobile.Zoom]
	mobileFabClicks       *ui.Signal[int]
	mobileInkClicks       *ui.Signal[int]
	mobileSheetOpen       *ui.Signal[bool]
	mobileActionSheetOpen *ui.Signal[bool]
	mobileDrawerOpen      *ui.Signal[bool]
	mobileActionResult    *ui.Signal[string]

	// 11. primitives (*Base) 状态
	baseBtnClicks *ui.Signal[int]
	baseSwitchOn  *ui.Signal[bool]
	baseChk       *ui.Signal[bool]
	baseTri       *ui.Signal[ui.CheckState]
	baseRadio     *ui.Signal[string]
	baseToggle    *ui.Signal[bool]
	baseSliderVal *ui.Signal[float64]
	baseTabIdx    *ui.Signal[int]
	baseSegIdx    *ui.Signal[int]
	baseSelectVal *ui.Signal[string]
	baseCollOpen  *ui.Signal[bool]
	baseAccOpen   [2]*ui.Signal[bool]
	basePopOpen   *ui.Signal[bool]
}

func main() {
	app := newGalleryApp()
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "MyGo 原生 UI 组件调试器 (v1.0-beta)",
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
	listItems := make([]int, 1000)
	for i := range listItems {
		listItems[i] = i
	}
	gridOrder := make([]int, 48)
	for i := range gridOrder {
		gridOrder[i] = i
	}

	inputBuf := ui.NewTextBuffer("基于 TextBuffer 的单行输入")
	treeExp := ui.NewSet("CarryDock", "internal")
	outlineExp := ui.NewSet("分组 01")
	outlineTblExp := ui.NewSet("分组 01")

	g := &galleryApp{
		searchQuery:     ui.NewSignal(""),
		focusSearchSeq:  ui.NewSignal(uint64(0)),
		selectedCat:     ui.NewSignal("overview"),
		themeMode:       ui.NewSignal(0),
		accent:          ui.NewSignal(style.Hex("#2563eb")),
		useCustomAccent: ui.NewSignal(false),
		drawnMenus:      ui.NewSignal(true),
		mobileLook:      ui.NewSignal(0),
		contentScroll:   ui.NewScrollState(),
		sidebarSections: [2]*ui.Signal[bool]{ui.NewSignal(true), ui.NewSignal(true)},
		copyFn:          func(s string) { mygo.Clipboard.WriteText(s) },

		splitPx:     ui.NewSignal(float32(140)),
		splitPct:    ui.NewSignal(float32(0.45)),
		splitVertPx: ui.NewSignal(float32(72)),
		editableStr: ui.NewSignal("点击或双击此处即可就地编辑这段文字"),

		btnClicks:     ui.NewSignal(0),
		splitLastAct:  ui.NewSignal("尚未操作"),
		menuLastAct:   ui.NewSignal("尚未选择"),
		popoverAct:    ui.NewSignal("尚未选择"),
		toggleOn:      ui.NewSignal(false),
		fmtBold:       ui.NewSignal(false),
		fmtItalic:     ui.NewSignal(false),
		fmtUnderline:  ui.NewSignal(false),
		toolbarFilter: ui.NewSignal("全部"),

		inputStr:     ui.NewSignal("MyGo Native UI"),
		inputPwd:     ui.NewSignal(""),
		inputRO:      ui.NewSignal("只读文本"),
		inputBuf:     inputBuf,
		inputBufLen:  ui.NewSignal(inputBuf.Len()),
		areaStr:      ui.NewSignal("支持多行输入、选区与快捷键。\n第二行内容示例。"),
		areaBuf:      ui.NewTextBuffer("TextAreaBuffer 适合较大文本编辑场景。\n支持多行光标与撤销重做。"),
		searchDemo:   ui.NewSignal(""),
		numVal:       ui.NewSignal(12.0),
		decimalStr:   ui.NewSignal("19.95"),
		stepperVal:   ui.NewSignal(5.0),
		autoCity:     ui.NewSignal("Shanghai"),
		tokenTags:    ui.NewSignalFunc([]string{"go", "mygo", "native-ui"}, slices.Equal),
		findOpen:     ui.NewSignal(true),
		findQuery:    ui.NewSignal("MyGo"),
		findMatchIdx: ui.NewSignal(0),
		formName:     ui.NewSignal("CarryDock"),
		formEmail:    ui.NewSignal("dev@carrydock.local"),
		formRole:     ui.NewSignal("维护者"),
		formAgree:    ui.NewSignal(true),

		chkAgree:      ui.NewSignal(true),
		triState:      ui.NewSignal(ui.CheckMixed),
		chkA:          ui.NewSignal(true),
		chkB:          ui.NewSignal(false),
		switchOn:      ui.NewSignal(true),
		radioChoice:   ui.NewSignal("standard"),
		selectVal:     ui.NewSignal("中等 (Medium)"),
		comboVal:      ui.NewSignal("JetBrains Mono"),
		sliderVal:     ui.NewSignal(62.0),
		stepSliderVal: ui.NewSignal(50.0),
		rangeLow:      ui.NewSignal(120.0),
		rangeHigh:     ui.NewSignal(360.0),
		ratingVal:     ui.NewSignal(4),
		dateVal:       ui.NewSignal(now),
		timeVal:       ui.NewSignal(now),
		calDate:       ui.NewSignal(now),
		wellColor:     ui.NewSignal(style.Hex("#10b981")),
		pickerColor:   ui.NewSignal(style.Hex("#6366f1")),

		tabIdx:          ui.NewSignal(0),
		segIdx:          ui.NewSignal(0),
		crumbDepth:      ui.NewSignal(3),
		miniSidebarSel:  ui.NewSignal("inbox"),
		miniSideOpen:    ui.NewSignal(true),
		miniRouter:      ui.NewRouter("/home"),
		collapsibleOpen: ui.NewSignal(false),
		accOpen:         [3]*ui.Signal[bool]{ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(false)},

		listItems:  listItems,
		listSel:    ui.NewSignal(0),
		gridOrder:  ui.NewSignalFunc(gridOrder, slices.Equal),
		gridChosen: ui.NewSet[int](),
		tableRows: []*demoTableRow{
			{ID: 1, Name: ui.NewSignal("app.go"), Kind: "Go Source", Size: 42},
			{ID: 2, Name: ui.NewSignal("home_view.go"), Kind: "Go Source", Size: 28},
			{ID: 3, Name: ui.NewSignal("settings.json"), Kind: "Config", Size: 4},
			{ID: 4, Name: ui.NewSignal("icon.png"), Kind: "PNG Image", Size: 128},
			{ID: 5, Name: ui.NewSignal("README.md"), Kind: "Markdown", Size: 11},
			{ID: 6, Name: ui.NewSignal("CHANGELOG.md"), Kind: "Markdown", Size: 19},
		},
		tableChosen:    ui.NewSet[int](),
		tableSort:      ui.NewSignal(ui.SortOrder{Column: "name"}),
		treeExpanded:   treeExp,
		outlineExp:     outlineExp,
		outlineSel:     ui.NewSignal("分组 01"),
		outlineTblExp:  outlineTblExp,
		outlineTblSel:  ui.NewSignal("分组 01"),
		outlineTblSort: ui.NewSignal(ui.SortOrder{}),

		progressVal:     ui.NewSignal(0.65),
		meterVal:        ui.NewSignal(78.0),
		modalOpen:       ui.NewSignal(false),
		modalResult:     ui.NewSignal("尚未操作"),
		alertOpen:       ui.NewSignal(false),
		lastAlertResult: ui.NewSignal(-1),
		popoverOpen:     ui.NewSignal(false),
		overlayOpen:     ui.NewSignal(false),
		ctxLastAct:      ui.NewSignal(""),

		chartSales:    ui.NewSignalFunc([]float64{42, 68, 55, 91, 74, 83}, slices.Equal),
		chartMonth:    ui.NewSignal(-1),
		mdText:        ui.NewSignal(sampleMarkdownDoc),
		mdStreaming:   ui.NewSignal(false),
		codeDiffSplit: ui.NewSignal(0),
		codeSoftWrap:  ui.NewSignal(false),

		mobileTab:             ui.NewSignal(0),
		mobileSwitch:          ui.NewSignal(true),
		mobileWheelIdx:        ui.NewSignal(0),
		mobileDate:            ui.NewSignal(now),
		mobileTime:            ui.NewSignal(now),
		mobilePage:            ui.NewSignal(0),
		mobileSwipeLog:        ui.NewSignal(""),
		mobileZoom:            ui.NewSignal(mobile.Zoom{Scale: 1}),
		mobileFabClicks:       ui.NewSignal(0),
		mobileInkClicks:       ui.NewSignal(0),
		mobileSheetOpen:       ui.NewSignal(false),
		mobileActionSheetOpen: ui.NewSignal(false),
		mobileDrawerOpen:      ui.NewSignal(false),
		mobileActionResult:    ui.NewSignal(""),

		baseBtnClicks: ui.NewSignal(0),
		baseSwitchOn:  ui.NewSignal(true),
		baseChk:       ui.NewSignal(false),
		baseTri:       ui.NewSignal(ui.CheckOff),
		baseRadio:     ui.NewSignal("card-a"),
		baseToggle:    ui.NewSignal(false),
		baseSliderVal: ui.NewSignal(45.0),
		baseTabIdx:    ui.NewSignal(0),
		baseSegIdx:    ui.NewSignal(0),
		baseSelectVal: ui.NewSignal("选项 A"),
		baseCollOpen:  ui.NewSignal(false),
		baseAccOpen:   [2]*ui.Signal[bool]{ui.NewSignal(true), ui.NewSignal(false)},
		basePopOpen:   ui.NewSignal(false),
	}

	g.miniRouter.Transition = ui.PageNone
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
		{ID: "overlays", Title: "反馈与浮层弹窗", Section: 0, Desc: "进度条、加载圈、仪表条、Dialog、AlertDialog、Popover、Overlay 与 Toast。", Icon: iconBell},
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

func (g *galleryApp) copyText(text string) {
	c := ui.Current()
	if g.copyFn != nil {
		g.copyFn(text)
	}
	c.Toast("已复制: " + text)
}

func (g *galleryApp) applyThemeEffect(c *ui.Context) {
	prefs := c.Preferences()
	fontStack := settings.BuildFontStack("")
	mode := g.themeMode.Get()
	useCustom := g.useCustomAccent.Get()
	acc := g.accent.Get()

	build := func(base *ui.Theme) *ui.Theme {
		t := *base.WithPreferences(prefs)
		if useCustom {
			t = *t.WithAccent(acc)
		}
		t.Radius = 8
		t.Font = fontStack
		return &t
	}

	switch mode {
	case 1:
		c.SetTheme(build(ui.LightTheme()))
	case 2:
		c.SetTheme(build(ui.DarkTheme()))
	default:
		c.SetThemes(build(ui.LightTheme()), build(ui.DarkTheme()))
	}

	if g.drawnMenus.Get() {
		c.SetMenuPresentation(ui.PopoverMenus)
	} else {
		c.SetMenuPresentation(ui.SystemMenus)
	}
}

func (g *galleryApp) View() {
	c := ui.Current()

	ui.Effect(func() {
		g.applyThemeEffect(c)
	})
	ui.Effect(func() {
		if g.mobileLook.Get() == 1 {
			mobile.SetLook(mobile.Material)
		} else {
			mobile.SetLook(mobile.Cupertino)
		}
	})

	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		g.focusSearchSeq.Set(g.focusSearchSeq.Peek() + 1)
	})

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
		g.topDebugBar()
		ui.Divider()
		ui.Row().Style(style.Grow(1), style.Basis(0), style.Align(style.Stretch)).Children(func() {
			g.sidebarNav()
			ui.Divider()
			g.mainContent()
		})
	})

	g.renderWindowOverlays()
}

func (g *galleryApp) topDebugBar() {
	ui.Row().Style(style.Padding(10, 16), style.Gap(10), style.Align(style.Center), style.Background(style.Palette.Surface), style.Wrap(true)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(iconPuzzle).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
			ui.Text("MyGo UI 组件调试器").Style(style.FontSize(15), style.FontWeight(style.Bold), style.NoWrap(true))
			ui.Badge(fmt.Sprintf("%d 组组件", len(g.items)))
		})

		sf := ui.SearchField(g.searchQuery).
			Placeholder("搜索组件名 / 中文名 / 用途（如 SplitButton、表格、chart、Base...）").
			Label("全局搜索组件")
		sf.Key("global-search").Style(style.Width(340), style.Grow(1))
		ui.Watch(g.focusSearchSeq.Get, func(seq, _ uint64) {
			if seq > 0 {
				sf.Focus()
			}
		})
		ui.Show(func() bool { return strings.TrimSpace(g.searchQuery.Get()) != "" }, func() {
			ui.Button("清除").Key("clear-search-top").Style(style.Padding(4, 10)).OnClick(func() {
				g.searchQuery.Set("")
			})
		})

		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Segmented(g.themeMode, "跟随系统", "浅色", "深色").Key("theme-mode-seg")

			ui.ColorWell(g.accent).Key("accent-well").Label("全局强调色").OnChange(func() {
				g.useCustomAccent.Set(true)
			})
			ui.Show(g.useCustomAccent, func() {
				ui.Button("重置色").Key("reset-accent").Style(style.Padding(4, 8)).OnClick(func() {
					g.useCustomAccent.Set(false)
				})
			})

			ui.Toggle(g.drawnMenus, "自绘菜单").Key("drawn-menus-toggle").
				Tooltip("切换 ui.PopoverMenus（窗口自绘菜单）与 ui.SystemMenus（系统原生菜单）")
		})
	})
}

func (g *galleryApp) sidebarNav() {
	ui.Column().Style(style.Width(236), style.NoShrink(true), style.Height(style.Fill), style.Background(style.Palette.Surface), style.Padding(8, 0, 8, 0)).Children(func() {
		sb := ui.Sidebar(g.selectedCat, func() {
			for _, cat := range g.categories {
				if cat.ID == "overview" {
					item := ui.SidebarItem(cat.ID, cat.Icon, cat.Title).Key("nav-" + cat.ID)
					item.Children(func() {
						ui.Badge(fmt.Sprintf("%d", len(g.items)))
					})
					break
				}
			}

			ui.SidebarSection("核心组件 (ui)", g.sidebarSections[0], func() {
				for _, cat := range g.categories {
					if cat.Section != 0 || cat.ID == "overview" {
						continue
					}
					item := ui.SidebarItem(cat.ID, cat.Icon, cat.Title).Key("nav-" + cat.ID)
					item.Children(func() {
						ui.Badge(fmt.Sprintf("%d", g.catCounts[cat.ID]))
					})
				}
			}).Key("sec-core")

			ui.SidebarSection("扩展与底层原语", g.sidebarSections[1], func() {
				for _, cat := range g.categories {
					if cat.Section != 1 {
						continue
					}
					item := ui.SidebarItem(cat.ID, cat.Icon, cat.Title).Key("nav-" + cat.ID)
					item.Children(func() {
						ui.Badge(fmt.Sprintf("%d", g.catCounts[cat.ID]))
					})
				}
			}).Key("sec-ext")
		})
		sb.Key("main-sidebar").Style(style.Grow(1), style.Width(style.Fill)).Label("组件分类导航").OnChange(func() {
			g.searchQuery.Set("")
			g.contentScroll.ScrollTo(0, 0)
		})
	})
}

func (g *galleryApp) mainContent() {
	ui.ScrollView().Key("main-scroll").TrackScroll(g.contentScroll).Style(style.Grow(1), style.Basis(0), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Padding(20, 24), style.Gap(16), style.Width(style.Fill)).Children(func() {
			ui.Dynamic(func() {
				q := strings.TrimSpace(g.searchQuery.Get())
				if q != "" {
					g.renderSearchResults(q)
					return
				}
				catID := g.selectedCat.Get()
				if catID == "overview" {
					g.renderOverviewPage()
					return
				}
				if catID == "mobile" {
					_ = g.mobileLook.Get()
				}
				g.renderCategoryPage(catID)
			})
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

func (g *galleryApp) renderSearchResults(query string) {
	matches := g.matchItems(query)
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
		ui.Textf("搜索结果: %q", query).Style(style.FontSize(20), style.FontWeight(style.Bold))
		ui.Badge(fmt.Sprintf("匹配 %d 项", len(matches)))
		ui.Spacer()
		ui.Button("返回当前分类").Key("btn-clear-search-page").OnClick(func() {
			g.searchQuery.Set("")
		})
	})

	if len(matches) == 0 {
		ui.Column().Style(style.Padding(32), style.Gap(10), style.Radius(10), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text("没有找到匹配的 MyGo UI 组件").Style(style.FontSize(15), style.FontWeight(style.Bold))
			ui.Text("可以尝试搜索英文 API 名称（如 Button、Table、Slider、Base）或中文关键词（如 表格、日期、弹窗）。").
				Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			ui.PrimaryButton("清空搜索").Key("empty-reset-search").OnClick(func() {
				g.searchQuery.Set("")
			})
		})
		return
	}

	g.renderItemGrid(matches, true)
}

func (g *galleryApp) renderOverviewPage() {
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Text("MyGo 原生 UI 组件总览索引").Style(style.FontSize(22), style.FontWeight(style.Bold))
		ui.Textf("共收录 %d 组组件示例，涵盖 ui、ui/chart、ui/editor、ui/markdown、ui/richtext 与 ui/mobile。点击分类卡片或任意组件名称即可直达预览与复制代码。", len(g.items)).
			Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
	})

	// 1. 分类卡片导览
	ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Stretch)).Children(func() {
		for _, cat := range g.categories {
			if cat.ID == "overview" {
				continue
			}
			cat := cat
			card := ui.Column().Key("ov-cat-"+cat.ID).
				Style(
					style.Basis(260), style.Grow(1), style.Padding(14), style.Gap(6), style.Radius(10),
					style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
					style.Cursor(style.CursorPointer),
					style.Hover(style.BorderColor(style.Palette.Accent)),
				)
			card.Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Icon(cat.Icon).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
					ui.Text(cat.Title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.Grow(1))
					ui.Badge(fmt.Sprintf("%d", g.catCounts[cat.ID]))
				})
				ui.Text(cat.Desc).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			card.OnClick(func() {
				g.selectedCat.Set(cat.ID)
				g.contentScroll.ScrollTo(0, 0)
			})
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
		ui.Column().Key("ov-pkg-"+pkg).Style(style.Padding(14), style.Gap(10), style.Radius(10), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(pkgLabels[pkg]).Style(style.FontSize(13), style.FontWeight(style.Bold))
				ui.Badge(fmt.Sprintf("%d 组", len(pkgItems)))
			})
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
				for _, it := range pkgItems {
					it := it
					chip := ui.Row().Key("chip-"+it.ID).Style(
						style.Padding(5, 10), style.Gap(6), style.Radius(6), style.Align(style.Center),
						style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Of(style.BorderColor(style.Palette.Accent), style.Background(style.Palette.Accent.Alpha(0.08)))),
					).Tooltip(it.Title + "：" + it.Summary)
					chip.Children(func() {
						ui.Text(it.Name).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent))
						ui.Text(it.Title).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
					chip.OnClick(func() {
						g.selectedCat.Set(it.Category)
						g.searchQuery.Set(it.Name)
						g.contentScroll.ScrollTo(0, 0)
					})
				}
			})
		})
	}
}

func (g *galleryApp) renderCategoryPage(catID string) {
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

	ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
		ui.Column().Style(style.Gap(4), style.Grow(1)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(cat.Icon).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
				ui.Text(cat.Title).Style(style.FontSize(22), style.FontWeight(style.Bold))
				ui.Badge(fmt.Sprintf("%d 组", len(catItems)))
			})
			ui.Text(cat.Desc).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
		if catID == "mobile" {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text("外观风格:").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Segmented(g.mobileLook, "Cupertino (iOS)", "Material").Key("mobile-look-seg")
			})
		}
	})

	g.renderItemGrid(catItems, false)
}

func (g *galleryApp) renderItemGrid(list []componentItem, showCategoryBadge bool) {
	ui.Row().Style(style.Gap(14), style.Wrap(true), style.Align(style.Start)).Children(func() {
		for _, it := range list {
			g.renderComponentCard(it, showCategoryBadge)
		}
	})
}

func (g *galleryApp) renderComponentCard(it componentItem, showCategoryBadge bool) {
	sizeAttr := style.Of(style.Basis(430), style.Grow(1))
	if it.Wide {
		sizeAttr = style.Width(style.Fill)
	}
	card := ui.Column().Key("card-"+it.ID).
		Style(
			style.Padding(14), style.Gap(10), style.Radius(10),
			style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.MinWidth(0), sizeAttr,
		)

	card.Children(func() {
		// 卡片顶部：API 名称高亮标签 + 包名 + 中文标题 + 一键复制按钮
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Box().Style(style.Padding(3, 8), style.Radius(6), style.Background(style.Palette.Accent.Alpha(0.14))).Children(func() {
				ui.Text(it.Name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.NoWrap(true))
			})
			ui.Box().Style(style.Padding(2, 7), style.Radius(5), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
				ui.Text(it.Package).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
			})
			if showCategoryBadge {
				if cat, ok := g.catMap[it.Category]; ok {
					ui.Badge(cat.Title)
				}
			}
			ui.Text(it.Title).Style(style.FontSize(14), style.FontWeight(style.Bold))
			ui.Spacer()
			ui.Row().Style(style.Gap(6)).Children(func() {
				ui.Button("复制名称").Key("copy-name-"+it.ID).Style(style.Padding(3, 8), style.FontSize(11)).OnClick(func() {
					g.copyText(it.Name)
				})
				ui.Button("复制代码").Key("copy-code-"+it.ID).Style(style.Padding(3, 8), style.FontSize(11)).OnClick(func() {
					g.copyText(it.Signature)
				})
			})
		})

		// 用途说明
		ui.Text(it.Summary).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))

		// 实时交互预览区
		ui.Column().Key("preview-"+it.ID).
			Style(style.Padding(12), style.Gap(8), style.Radius(8), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Width(style.Fill)).Children(func() {
			it.Render()
		})

		// 底部调用签名
		ui.Box().Style(style.Padding(6, 10), style.Radius(6), style.Background(style.Palette.Background), style.Width(style.Fill)).Children(func() {
			ui.Text(it.Signature).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Font("Cascadia Code, Consolas, monospace"))
		})
	})
}

func (g *galleryApp) renderWindowOverlays() {
	c := ui.Current()

	// 1. ui.Dialog
	ui.Dialog(g.modalOpen, func(panel ui.Element) {
		panel.Key("demo-modal")
		ui.Column().Style(style.Width(420), style.Padding(20), style.Gap(12)).Children(func() {
			ui.Text("ui.Dialog 模态对话框").Style(style.FontSize(17), style.FontWeight(style.Bold))
			ui.Text("这是一个基于 ui.Dialog 构建的居中模态框，点击遮罩、按 Esc 或点击下方按钮可关闭。").
				Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button("取消").Key("modal-cancel").OnClick(func() {
					g.modalResult.Set("点击了取消")
					g.modalOpen.Set(false)
				})
				ui.PrimaryButton("确认").Key("modal-ok").OnClick(func() {
					g.modalResult.Set("点击了确认")
					g.modalOpen.Set(false)
					c.Toast("Dialog 已确认关闭")
				})
			})
		})
	})

	// 2. ui.AlertDialog
	ui.AlertDialog(g.alertOpen, "确认执行此操作？",
		"这是 ui.AlertDialog 原生警告弹窗，支持多按钮并为每个按钮绑定独立回调。",
		ui.AlertButton{Label: "立即执行", OnClick: func() {
			g.lastAlertResult.Set(0)
			c.Toast("AlertDialog 选择索引: 0")
		}},
		ui.AlertButton{Label: "稍后再说", OnClick: func() {
			g.lastAlertResult.Set(1)
			c.Toast("AlertDialog 选择索引: 1")
		}},
		ui.AlertButton{Label: "取消", OnClick: func() {
			g.lastAlertResult.Set(2)
			c.Toast("AlertDialog 选择索引: 2")
		}},
	)

	// 3. ui.Overlay
	ui.Show(g.overlayOpen, func() {
		ui.Overlay(func() {
			backdrop := ui.Box().Key("overlay-backdrop").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, 0.35)), style.Align(style.Center), style.Justify(style.Center))
			backdrop.Children(func() {
				panel := ui.Column().Key("overlay-panel").Style(
					style.Width(360), style.Padding(18), style.Gap(10), style.Radius(12),
					style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
					style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, 0.25)}),
				)
				panel.Children(func() {
					ui.Text("ui.Overlay 自定义顶层浮层").Style(style.FontSize(15), style.FontWeight(style.Bold))
					ui.Text("Overlay 会将子元素直接渲染到窗口最顶层，常用于引导蒙版、自定义悬浮面板或全局快捷命令面板。").
						Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					ui.Row().Style(style.Justify(style.End)).Children(func() {
						ui.PrimaryButton("关闭浮层").Key("overlay-close").OnClick(func() {
							g.overlayOpen.Set(false)
						})
					})
				})
			})
			backdrop.OnClick(func() {
				g.overlayOpen.Set(false)
			})
		})
	})

	// 4. mobile.Sheet
	mobile.Sheet(g.mobileSheetOpen, mobile.SheetOptions{
		Detents: []float32{0.42, 0.8},
		Label:   "移动端底部半屏抽屉",
	}, func() {
		ui.ScrollView().Key("mobile-sheet-scroll").Style(style.Grow(1), style.Basis(0)).Children(func() {
			ui.Column().Style(style.Padding(10, 18), style.Gap(10)).Children(func() {
				ui.Text("mobile.Sheet 底部抽屉").Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.Text("支持拖动顶部把手在 {0.42, 0.8} 两个高度档位间吸附切换，或下拉关闭。").
					Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				for i := range 12 {
					mobile.ListRow(mobile.RowOptions{
						Title:    fmt.Sprintf("抽屉列表项 #%d", i+1),
						Subtitle: "mobile.ListRow 示例",
					}).Key(i)
				}
			})
		})
	})

	// 5. mobile.ActionSheet
	chooseAction := func(label string) func() {
		return func() {
			g.mobileActionResult.Set(label)
			c.Toast("ActionSheet 选择了: " + label)
		}
	}
	mobile.ActionSheet(g.mobileActionSheetOpen, mobile.ActionSheetOptions{
		Title:   "mobile.ActionSheet 操作单",
		Message: "请选择要对当前项目执行的操作",
		Cancel:  "取消",
	},
		mobile.Action{Label: "分享链接", OnTap: chooseAction("分享链接")},
		mobile.Action{Label: "创建副本", OnTap: chooseAction("创建副本")},
		mobile.Action{Label: "永久删除", Destructive: true, OnTap: chooseAction("永久删除")},
	)

	// 6. mobile.Drawer
	mobile.Drawer(g.mobileDrawerOpen, mobile.DrawerOptions{Width: 280}, func() {
		ui.Column().Style(style.Padding(16), style.Gap(10), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface)).Children(func() {
			ui.Text("mobile.Drawer 侧滑抽屉").Style(style.FontSize(17), style.FontWeight(style.Bold))
			ui.Divider()
			for _, name := range []string{"收件箱", "已发送", "草稿箱", "回收站"} {
				name := name
				mobile.ListRow(mobile.RowOptions{Title: name, Disclosure: true}).Key("drawer-" + name).OnClick(func() {
					g.mobileDrawerOpen.Set(false)
					c.Toast("抽屉导航点击: " + name)
				})
			}
		})
	})
}
