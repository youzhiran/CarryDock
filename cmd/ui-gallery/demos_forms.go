package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (g *galleryApp) registerInputDemos() {
	g.addItem(componentItem{
		ID:        "ui-textinput",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.TextInput",
		Title:     "单行文本输入框",
		Summary:   "绑定 *ui.Signal[string] 的标准单行输入框，支持 Placeholder、Password 掩码、ReadOnly 与 OnSubmit 回车事件。",
		Signature: `ui.TextInput(textSig).Placeholder("请输入...")`,
		Keywords:  []string{"textinput", "input", "password", "输入框", "密码"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.TextInput(g.inputStr).Placeholder("标准单行输入").Key("in-std").Style(s.Width(s.Fill))
				ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					ui.TextInput(g.inputPwd).Placeholder("密码输入 (.Password)").Password(true).Key("in-pwd").Style(s.Grow(1))
					ui.TextInput(g.inputRO).ReadOnly(true).Key("in-ro").Style(s.Width(110))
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
		Summary:   "直接绑定 *ui.TextBuffer（基于 Rope 数据结构），适合大文本或无需频繁拷贝字符串的场景。",
		Signature: `ui.TextInputBuffer(buf)`,
		Keywords:  []string{"textinputbuffer", "textbuffer", "rope", "缓冲区输入"},
		Render: func() {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				in := ui.TextInputBuffer(g.inputBuf)
				in.Key("in-buf").Style(s.Width(s.Fill)).OnChange(func() {
					g.inputBufLen.Set(g.inputBuf.Len())
				})
				ui.Text(func() string {
					return fmt.Sprintf("Buffer 长度: %d 字节", g.inputBufLen.Get())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-textarea",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.TextArea / ui.TextAreaBuffer",
		Title:     "多行文本域",
		Summary:   "支持换行、滚动与多行编辑的文本域；TextArea 绑定 *ui.Signal[string]，TextAreaBuffer 绑定 *ui.TextBuffer。",
		Signature: `ui.TextArea(strSig).Style(s.Height(88)) / ui.TextAreaBuffer(buf).Style(s.Height(88))`,
		Keywords:  []string{"textarea", "textareabuffer", "multiline", "多行文本"},
		Render: func() {
			ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.TextArea(g.areaStr).Key("area-str").Style(s.Height(84), s.Grow(1))
				ui.TextAreaBuffer(g.areaBuf).Key("area-buf").Style(s.Height(84), s.Grow(1))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-searchfield",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.SearchField",
		Title:     "搜索输入框",
		Summary:   "自带放大镜图标与一键清空按钮的搜索框，支持 Esc 清空及 .OnSubmit 回车确认。",
		Signature: `ui.SearchField(querySig).Placeholder("搜索...")`,
		Keywords:  []string{"searchfield", "search", "搜索框"},
		Render: func() {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.SearchField(g.searchDemo).Placeholder("输入关键词测试清除按钮...").Key("demo-searchfield").Style(s.Width(s.Fill))
				ui.Text(func() string {
					return fmt.Sprintf("当前搜索词: %q", g.searchDemo.Get())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		},
	})

	g.addItem(componentItem{
		ID:        "ui-number-decimal-stepper",
		Category:  "inputs",
		Package:   "ui",
		Name:      "ui.NumberInput / ui.DecimalInput / ui.Stepper",
		Title:     "数值、高精度小数与步进器",
		Summary:   "NumberInput 绑定 float64 信号；DecimalInput 以字符串精确表达十进制避免浮点误差；Stepper 为纯加减按钮。",
		Signature: `ui.NumberInput(vSig, 0, 100, 1) / ui.DecimalInput(sSig, "0", "999", "0.05")`,
		Keywords:  []string{"numberinput", "decimalinput", "stepper", "数字", "小数", "步进器"},
		Render: func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.NumberInput(g.numVal, 0, 100, 1).Key("demo-num").Style(s.Width(100)).Label("数量")
				ui.DecimalInput(g.decimalStr, "0.00", "999.99", "0.05").Key("demo-dec").Style(s.Width(110)).Label("价格")
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("步进: %.0f", g.stepperVal.Get()) }).Style(s.FontSize(12))
					ui.Stepper(g.stepperVal, 0, 20, 1).Key("demo-stepper")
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
		Signature: `ui.Autocomplete(valSig, suggestions) / ui.TokenField(tagsSig, suggestions)`,
		Keywords:  []string{"autocomplete", "tokenfield", "tags", "chips", "自动补全", "标签输入"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Autocomplete(g.autoCity, []string{
					"Beijing", "Chengdu", "Hangzhou", "Shanghai", "Shenzhen", "Tokyo", "London",
				}).Placeholder("输入城市名（如 Sh / Be）").Key("demo-auto").
					Style(s.Width(s.Fill))
				ui.TokenField(g.tokenTags, []string{
					"go", "mygo", "native-ui", "windows", "gpu", "desktop",
				}).Key("demo-tokens").
					Label("标签列表").Style(s.Width(s.Fill))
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
		Signature: `ui.FindBar(openSig, querySig, matchCountFn, currentIdxSig)`,
		Keywords:  []string{"findbar", "find", "search", "查找栏"},
		Render: func() {
			sample := "MyGo 是一个纯粹的 Go 原生 GPU UI 框架。使用 MyGo 可以构建高性能的桌面与移动应用，MyGo 无需 WebView2。"
			matchCount := func() int {
				q := g.findQuery.Get()
				if q == "" {
					return 0
				}
				return strings.Count(strings.ToLower(sample), strings.ToLower(q))
			}
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Show(func() bool { return !g.findOpen.Get() }, func() {
					ui.Button("重新打开 FindBar").Key("btn-reopen-find").OnClick(func() {
						g.findOpen.Set(true)
					})
				})
				ui.FindBar(g.findOpen, g.findQuery, matchCount, g.findMatchIdx)
				ui.Text(sample).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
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
		Signature: `ui.Form(func() { ui.Fieldset("基本信息", func() { ui.Field("名称", func() { ... }) }) })`,
		Keywords:  []string{"form", "field", "fieldset", "表单", "分组框"},
		Wide:      true,
		Render: func() {
			ui.Form(func() {
				ui.Fieldset("应用配置表单示例", func() {
					ui.Field("应用名称", func() {
						ui.TextInput(g.formName).Key("f-name").Style(s.Width(240))
					})
					ui.Field("联系邮箱", func() {
						ui.TextInput(g.formEmail).Key("f-email").Style(s.Width(240))
					})
					ui.Field("角色", func() {
						ui.Select(g.formRole, []string{"维护者", "贡献者", "测试员"}).Key("f-role")
					})
					ui.Field("协议", func() {
						ui.Checkbox(g.formAgree, "启用本地自动保存").Key("f-agree")
					})
				}).Key("demo-fieldset")
			}).Key("demo-form")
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
		Signature: `ui.Checkbox(okSig, "启用") / ui.CheckboxState(stateSig, "全选")`,
		Keywords:  []string{"checkbox", "checkboxstate", "checkboxgroup", "tristate", "复选框", "三态"},
		Render: func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(12), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Checkbox(g.chkAgree, "开机自启动").Key("chk-1")
					ui.CheckboxState(g.triState, "三态框").Key("chk-tri")
					ui.Text(func() string { return fmt.Sprintf("(%v)", g.triState.Get()) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Button("设为 Mixed").Key("btn-tri-mixed").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
						g.triState.Set(ui.CheckMixed)
					})
				})
				ui.CheckboxGroup("通知渠道 (CheckboxGroup)", func() {
					ui.Row().Style(s.Gap(12)).Children(func() {
						ui.Checkbox(g.chkA, "桌面通知").Key("chk-a")
						ui.Checkbox(g.chkB, "声音提示").Key("chk-b")
					})
				}).Key("chk-grp")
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
		Signature: `ui.Switch(enabledSig, "启用功能")`,
		Keywords:  []string{"switch", "toggle", "开关"},
		Render: func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Switch(g.switchOn, "自动更新").Key("demo-switch")
				ui.Text(func() string { return fmt.Sprintf("状态: %v", g.switchOn.Get()) }).Style(s.FontSize(12))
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
		Signature: `ui.RadioGroup(func() { ui.Radio(valSig, "a", "选项 A") })`,
		Keywords:  []string{"radio", "radiogroup", "单选"},
		Render: func() {
			ui.RadioGroup(func() {
				ui.Row().Style(s.Gap(14), s.Wrap(true)).Children(func() {
					ui.Radio(g.radioChoice, "standard", "标准模式").Key("rad-s")
					ui.Radio(g.radioChoice, "compact", "紧凑模式").Key("rad-c")
					ui.Radio(g.radioChoice, "pro", "专业模式").Key("rad-p")
				})
			}).Key("demo-rgroup")
		},
	})

	g.addItem(componentItem{
		ID:        "ui-select-combo",
		Category:  "selection",
		Package:   "ui",
		Name:      "ui.Select / ui.Combobox",
		Title:     "下拉选择框与可输入组合框",
		Summary:   "Select 仅从固定候选列表中选择；Combobox 允许直接输入自定义文本并实时过滤下拉列表。",
		Signature: `ui.Select(selSig, opts) / ui.Combobox(valSig, opts)`,
		Keywords:  []string{"select", "combobox", "dropdown", "下拉框", "组合框"},
		Render: func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Select(g.selectVal, []string{"紧凑 (Compact)", "中等 (Medium)", "宽松 (Relaxed)"}).Key("demo-select").Label("间距")
				ui.Combobox(g.comboVal, []string{"JetBrains Mono", "Cascadia Code", "Consolas", "Microsoft YaHei"}).Key("demo-combo").
					Style(s.Width(180)).Label("字体")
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
		Signature: `ui.Slider(vSig, 0, 100) / ui.StepSlider(vSig, 0, 100, 25) / ui.RangeSlider(loSig, hiSig, 0, 500, 10)`,
		Keywords:  []string{"slider", "stepslider", "rangeslider", "滑块", "区间"},
		Render: func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text("连续").Style(s.FontSize(11), s.Width(36))
					ui.Slider(g.sliderVal, 0, 100).Key("demo-slider").Style(s.Grow(1))
					ui.Text(func() string { return fmt.Sprintf("%.0f", g.sliderVal.Get()) }).Style(s.FontSize(11), s.Width(34), s.TextAlign(s.End))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text("步进").Style(s.FontSize(11), s.Width(36))
					ui.StepSlider(g.stepSliderVal, 0, 100, 25).Key("demo-stepslider").Style(s.Grow(1))
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", g.stepSliderVal.Get()) }).Style(s.FontSize(11), s.Width(34), s.TextAlign(s.End))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text("区间").Style(s.FontSize(11), s.Width(36))
					ui.RangeSlider(g.rangeLow, g.rangeHigh, 0, 500, 10).Key("demo-rangeslider").Style(s.Grow(1))
					ui.Text(func() string { return fmt.Sprintf("%.0f-%.0f", g.rangeLow.Get(), g.rangeHigh.Get()) }).Style(s.FontSize(11), s.Width(56), s.TextAlign(s.End))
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
		Signature: `ui.Rating(starsSig, 5)`,
		Keywords:  []string{"rating", "stars", "评分", "星星"},
		Render: func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Rating(g.ratingVal, 5).Key("demo-rating")
				ui.Text(func() string { return fmt.Sprintf("%d / 5 星", g.ratingVal.Get()) }).Style(s.FontSize(12))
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
		Signature: `ui.DateInput(tmSig) / ui.TimeInput(tmSig) / ui.Calendar(tmSig)`,
		Keywords:  []string{"dateinput", "timeinput", "calendar", "日期", "时间", "日历"},
		Wide:      true,
		Render: func() {
			ui.Row().Style(s.Gap(16), s.Wrap(true), s.Align(s.Start)).Children(func() {
				ui.Calendar(g.calDate).Key("demo-cal").Label("日历")
				ui.Column().Style(s.Gap(10)).Children(func() {
					ui.Form(func() {
						ui.Field("日期输入", func() {
							ui.DateInput(g.dateVal).Key("demo-date")
						})
						ui.Field("时间输入", func() {
							ui.TimeInput(g.timeVal).Key("demo-time")
						})
					}).Key("dt-form")
					ui.Text(func() string { return "日历选中: " + g.calDate.Get().Format("2006-01-02") }).Style(s.FontSize(12))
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
		Signature: `ui.ColorWell(colorSig) / ui.ColorPicker(colorSig)`,
		Keywords:  []string{"colorwell", "colorpicker", "color", "颜色", "拾色器"},
		Render: func() {
			ui.Row().Style(s.Gap(16), s.Wrap(true), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("ColorWell 色块:").Style(s.FontSize(12))
					ui.ColorWell(g.wellColor).Key("demo-well")
					ui.Text(func() string {
						c := g.wellColor.Get()
						return fmt.Sprintf("RGB(%d,%d,%d)", c.R, c.G, c.B)
					}).Style(s.FontSize(11))
				})
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("ColorPicker 内联拾色器:").Style(s.FontSize(12))
					ui.ColorPicker(g.pickerColor).Key("demo-cpicker")
				})
			})
		},
	})
}
