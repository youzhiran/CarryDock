package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (g *galleryApp) registerInputDemos() {
	g.addItem(componentItem{
		ID:        "ui-textinput",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.TextInput",
		Title:     "单行文本输入框",
		Summary:   "绑定 *string 的标准单行输入框，支持 Placeholder、Password 掩码、ReadOnly 与 Submitted 回车事件。",
		Signature: `ui.TextInput(c, &text).Placeholder("请输入...")`,
		Keywords:  []string{"textinput", "input", "password", "输入框", "密码"},
		Render: func(c *ui.Context) {
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.TextInput(c.Key("in-std"), &g.inputStr).Placeholder("标准单行输入").FillWidth()
				ui.Row(c).Gap(8).FillWidth().Children(func() {
					ui.TextInput(c.Key("in-pwd"), &g.inputPwd).Placeholder("密码输入 (.Password)").Password().Grow(1)
					ro := "只读文本"
					ui.TextInput(c.Key("in-ro"), &ro).ReadOnly(true).Width(110)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-textinput-buffer",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.TextInputBuffer",
		Title:     "TextBuffer 单行输入",
		Summary:   "直接绑定 *ui.TextBuffer（基于 Rope 数据结构），适合大文本或无需每帧拷贝字符串的场景。",
		Signature: `ui.TextInputBuffer(c, buf)`,
		Keywords:  []string{"textinputbuffer", "textbuffer", "rope", "缓冲区输入"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.TextInputBuffer(c.Key("in-buf"), g.inputBuf).FillWidth()
				ui.Textf(c, "Buffer 长度: %d 字节", g.inputBuf.Len()).FontSize(11).TextColor(t.TextMuted)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-textarea",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.TextArea / ui.TextAreaBuffer",
		Title:     "多行文本域",
		Summary:   "支持换行、滚动与多行编辑的文本域；TextArea 绑定 *string，TextAreaBuffer 绑定 *ui.TextBuffer。",
		Signature: `ui.TextArea(c, &str).Height(88) / ui.TextAreaBuffer(c, buf).Height(88)`,
		Keywords:  []string{"textarea", "textareabuffer", "multiline", "多行文本"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(8).FillWidth().Children(func() {
				ui.TextArea(c.Key("area-str"), &g.areaStr).Height(84).Grow(1)
				ui.TextAreaBuffer(c.Key("area-buf"), g.areaBuf).Height(84).Grow(1)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-searchfield",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.SearchField",
		Title:     "搜索输入框",
		Summary:   "自带放大镜图标与一键清空按钮的搜索框，支持 Esc 清空及 .Submitted() 回车确认。",
		Signature: `ui.SearchField(c, &query).Placeholder("搜索...")`,
		Keywords:  []string{"searchfield", "search", "搜索框"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.SearchField(c.Key("demo-searchfield"), &g.searchDemo).Placeholder("输入关键词测试清除按钮...").FillWidth()
				ui.Textf(c, "当前搜索词: %q", g.searchDemo).FontSize(11).TextColor(t.TextMuted)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-number-decimal-stepper",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.NumberInput / ui.DecimalInput / ui.Stepper",
		Title:     "数值、高精度小数与步进器",
		Summary:   "NumberInput 绑定 float64；DecimalInput 以字符串精确表达十进制避免浮点误差；Stepper 为纯加减按钮。",
		Signature: `ui.NumberInput(c, &v, 0, 100, 1) / ui.DecimalInput(c, &s, "0", "999", "0.05")`,
		Keywords:  []string{"numberinput", "decimalinput", "stepper", "数字", "小数", "步进器"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.NumberInput(c.Key("demo-num"), &g.numVal, 0, 100, 1).Width(100).Label("数量")
				ui.DecimalInput(c.Key("demo-dec"), &g.decimalStr, "0.00", "999.99", "0.05").Width(110).Label("价格")
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "步进: %.0f", g.stepperVal).FontSize(12)
					ui.Stepper(c.Key("demo-stepper"), &g.stepperVal, 0, 20, 1)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-autocomplete-token",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.Autocomplete / ui.TokenField",
		Title:     "自动补全与标签词条输入",
		Summary:   "Autocomplete 根据输入前缀过滤建议列表；TokenField 将多个标签渲染为可删除胶囊并支持候选补全。",
		Signature: `ui.Autocomplete(c, &val, suggestions) / ui.TokenField(c, &tags, suggestions)`,
		Keywords:  []string{"autocomplete", "tokenfield", "tags", "chips", "自动补全", "标签输入"},
		Render: func(c *ui.Context) {
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Autocomplete(c.Key("demo-auto"), &g.autoCity, []string{
					"Beijing", "Chengdu", "Hangzhou", "Shanghai", "Shenzhen", "Tokyo", "London",
				}).Placeholder("输入城市名（如 Sh / Be）").FillWidth()
				ui.TokenField(c.Key("demo-tokens"), &g.tokenTags, []string{
					"go", "mygo", "native-ui", "windows", "gpu", "desktop",
				}).Label("标签列表").FillWidth()
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-findbar",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.FindBar",
		Title:     "页内查找条",
		Summary:   "开箱即用的“查找词 + 匹配计数 + 上一个/下一个 + 关闭”工具栏，常置于文档或列表顶部。",
		Signature: `ui.FindBar(c, &open, &query, totalMatches, &currentIdx)`,
		Keywords:  []string{"findbar", "find", "search", "查找栏"},
		Render: func(c *ui.Context) {
			t := c.Theme()
			sample := "MyGo 是一个纯粹的 Go 原生 GPU UI 框架。使用 MyGo 可以构建高性能的桌面与移动应用，MyGo 无需 WebView2。"
			matches := 0
			if g.findQuery != "" {
				matches = strings.Count(strings.ToLower(sample), strings.ToLower(g.findQuery))
			}
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				if !g.findOpen {
					if ui.Button(c.Key("btn-reopen-find"), "重新打开 FindBar").Clicked() {
						g.findOpen = true
					}
				}
				ui.FindBar(c.Key("demo-findbar"), &g.findOpen, &g.findQuery, matches, &g.findMatchIdx).Radius(8)
				ui.Text(c, sample).FontSize(12).TextColor(t.TextMuted)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-form-field",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.Form / ui.Field / ui.Fieldset",
		Title:     "结构化表单与字段分组",
		Summary:   "Form 自动对齐各 Field 的标签列宽；Fieldset 使用带标题的分组框组织相关表单项。",
		Signature: `ui.Form(c, func() { ui.Fieldset(c, "基本信息", func() { ui.Field(c, "名称", func() { ... }) }) })`,
		Keywords:  []string{"form", "field", "fieldset", "表单", "分组框"},
		Wide:      true,
		Render: func(c *ui.Context) {
			ui.Form(c.Key("demo-form"), func() {
				ui.Fieldset(c.Key("demo-fieldset"), "应用配置表单示例", func() {
					ui.Field(c, "应用名称", func() {
						ui.TextInput(c.Key("f-name"), &g.formName).Width(240)
					})
					ui.Field(c, "联系邮箱", func() {
						ui.TextInput(c.Key("f-email"), &g.formEmail).Width(240)
					})
					ui.Field(c, "角色", func() {
						ui.Select(c.Key("f-role"), &g.formRole, []string{"维护者", "贡献者", "测试员"})
					})
					ui.Field(c, "协议", func() {
						ui.Checkbox(c.Key("f-agree"), &g.formAgree, "启用本地自动保存")
					})
				})
			})
		},
	})
}

func (g *galleryApp) registerSelectionDemos() {
	g.addItem(componentItem{
		ID:        "ui-checkbox-state",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Checkbox / ui.CheckboxState / ui.CheckboxGroup",
		Title:     "复选框、三态框与分组",
		Summary:   "Checkbox 为二态勾选；CheckboxState 支持 CheckOff / CheckMixed / CheckOn 三态（常用于全选框）。",
		Signature: `ui.Checkbox(c, &ok, "启用") / ui.CheckboxState(c, &state, "全选")`,
		Keywords:  []string{"checkbox", "checkboxstate", "checkboxgroup", "tristate", "复选框", "三态"},
		Render: func(c *ui.Context) {
			ui.Column(c).Gap(8).Children(func() {
				ui.Row(c).Gap(12).Wrap().AlignItems(ui.Center).Children(func() {
					ui.Checkbox(c.Key("chk-1"), &g.chkAgree, "开机自启动")
					ui.CheckboxState(c.Key("chk-tri"), &g.triState, fmt.Sprintf("三态框 (%v)", g.triState))
					if ui.Button(c.Key("btn-tri-mixed"), "设为 Mixed").Padding(3, 8).FontSize(11).Clicked() {
						g.triState = ui.CheckMixed
					}
				})
				ui.CheckboxGroup(c.Key("chk-grp"), "通知渠道 (CheckboxGroup)", func() {
					ui.Row(c).Gap(12).Children(func() {
						ui.Checkbox(c.Key("chk-a"), &g.chkA, "桌面通知")
						ui.Checkbox(c.Key("chk-b"), &g.chkB, "声音提示")
					})
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-switch",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Switch",
		Title:     "滑动开关",
		Summary:   "用于即时生效的布尔开关状态，无需二次保存确认。",
		Signature: `ui.Switch(c, &enabled).Label("启用功能")`,
		Keywords:  []string{"switch", "toggle", "开关"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Switch(c.Key("demo-switch"), &g.switchOn).Label("自动更新")
				ui.Textf(c, "状态: %v", g.switchOn).FontSize(12)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-radio",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Radio / ui.RadioGroup",
		Title:     "单选按钮与单选组",
		Summary:   "泛型单选组件 ui.Radio[T]，同一 RadioGroup 内支持上下方向键切换选择。",
		Signature: `ui.RadioGroup(c, func() { ui.Radio(c, &val, "a", "选项 A") })`,
		Keywords:  []string{"radio", "radiogroup", "单选"},
		Render: func(c *ui.Context) {
			ui.RadioGroup(c.Key("demo-rgroup"), func() {
				ui.Row(c).Gap(14).Wrap().Children(func() {
					ui.Radio(c.Key("rad-s"), &g.radioChoice, "standard", "标准模式")
					ui.Radio(c.Key("rad-c"), &g.radioChoice, "compact", "紧凑模式")
					ui.Radio(c.Key("rad-p"), &g.radioChoice, "pro", "专业模式")
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-select-combo",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Select / ui.Combobox",
		Title:     "下拉选择框与可输入组合框",
		Summary:   "Select 仅从固定候选列表中选择；Combobox 允许直接输入自定义文本并实时过滤下拉列表。",
		Signature: `ui.Select(c, &sel, opts) / ui.Combobox(c, &val, opts)`,
		Keywords:  []string{"select", "combobox", "dropdown", "下拉框", "组合框"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(10).Wrap().Children(func() {
				ui.Select(c.Key("demo-select"), &g.selectVal, []string{"紧凑 (Compact)", "中等 (Medium)", "宽松 (Relaxed)"}).Label("间距")
				ui.Combobox(c.Key("demo-combo"), &g.comboVal, []string{"JetBrains Mono", "Cascadia Code", "Consolas", "Microsoft YaHei"}).
					Width(180).Label("字体")
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-sliders",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Slider / ui.StepSlider / ui.RangeSlider",
		Title:     "连续、刻度与双滑块区间选择",
		Summary:   "Slider 为连续平滑拖动；StepSlider 按步长吸附并显示刻度；RangeSlider 同时选取上下限区间。",
		Signature: `ui.Slider(c, &v, 0, 100) / ui.StepSlider(c, &v, 0, 100, 25) / ui.RangeSlider(c, &lo, &hi, 0, 500, 10)`,
		Keywords:  []string{"slider", "stepslider", "rangeslider", "滑块", "区间"},
		Render: func(c *ui.Context) {
			ui.Column(c).Gap(8).FillWidth().Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Text(c, "连续").FontSize(11).Width(36)
					ui.Slider(c.Key("demo-slider"), &g.sliderVal, 0, 100).Grow(1)
					ui.Textf(c, "%.0f", g.sliderVal).FontSize(11).Width(34).TextAlign(ui.End)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Text(c, "步进").FontSize(11).Width(36)
					ui.StepSlider(c.Key("demo-stepslider"), &g.stepSliderVal, 0, 100, 25).Grow(1)
					ui.Textf(c, "%.0f%%", g.stepSliderVal).FontSize(11).Width(34).TextAlign(ui.End)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Text(c, "区间").FontSize(11).Width(36)
					ui.RangeSlider(c.Key("demo-rangeslider"), &g.rangeLow, &g.rangeHigh, 0, 500, 10).Grow(1)
					ui.Textf(c, "%.0f-%.0f", g.rangeLow, g.rangeHigh).FontSize(11).Width(56).TextAlign(ui.End)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-rating",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Rating",
		Title:     "星级评分",
		Summary:   "支持鼠标悬停预览与方向键调节的星级评分组件。",
		Signature: `ui.Rating(c, &stars, 5)`,
		Keywords:  []string{"rating", "stars", "评分", "星星"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Rating(c.Key("demo-rating"), &g.ratingVal, 5)
				ui.Textf(c, "%d / 5 星", g.ratingVal).FontSize(12)
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-datetime",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.DateInput / ui.TimeInput / ui.Calendar",
		Title:     "日期、时间输入与月历选择器",
		Summary:   "分段式日期/时间键盘输入框（支持上下键增减），以及交互式月历网格组件。",
		Signature: `ui.DateInput(c, &tm) / ui.TimeInput(c, &tm) / ui.Calendar(c, &tm)`,
		Keywords:  []string{"dateinput", "timeinput", "calendar", "日期", "时间", "日历"},
		Wide:      true,
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(16).Wrap().AlignItems(ui.Start).Children(func() {
				ui.Calendar(c.Key("demo-cal"), &g.calDate).Label("日历")
				ui.Column(c).Gap(10).Children(func() {
					ui.Form(c.Key("dt-form"), func() {
						ui.Field(c, "日期输入", func() { ui.DateInput(c.Key("demo-date"), &g.dateVal) })
						ui.Field(c, "时间输入", func() { ui.TimeInput(c.Key("demo-time"), &g.timeVal) })
					})
					ui.Textf(c, "日历选中: %s", g.calDate.Format("2006-01-02")).FontSize(12)
				})
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-color-picker",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.ColorWell / ui.ColorPicker",
		Title:     "颜色色块与完整拾色器",
		Summary:   "ColorWell 点击后弹出拾色浮层；ColorPicker 为内联完整色相/饱和度/透明度拾色面板。",
		Signature: `ui.ColorWell(c, &color) / ui.ColorPicker(c, &color)`,
		Keywords:  []string{"colorwell", "colorpicker", "color", "颜色", "拾色器"},
		Render: func(c *ui.Context) {
			ui.Row(c).Gap(16).Wrap().AlignItems(ui.Start).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, "ColorWell 色块:").FontSize(12)
					ui.ColorWell(c.Key("demo-well"), &g.wellColor)
					ui.Textf(c, "RGB(%d,%d,%d)", g.wellColor.R, g.wellColor.G, g.wellColor.B).FontSize(11)
				})
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, "ColorPicker 内联拾色器:").FontSize(12)
					ui.ColorPicker(c.Key("demo-cpicker"), &g.pickerColor)
				})
			})
		},
	})
}
