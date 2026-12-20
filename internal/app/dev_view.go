package app

import (
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) devView() {
	c := ui.Current()
	p := palette()
	tr := a.tr()

	cardStyle := s.Of(
		s.Padding(16), s.Gap(10), s.Radius(12),
		s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder),
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: p.shadow}),
	)

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20, 24), s.Gap(16), s.MaxWidth(680)).Children(func() {
			ui.Text(tr.DevTitle).Style(s.FontSize(22), s.FontWeight(s.Bold))
			ui.Text(tr.DevHint).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))

			// 图标提取测试卡片
			ui.Column().Style(cardStyle).Children(func() {
				ui.Text(tr.DevIconTest).Style(s.FontSize(14), s.FontWeight(s.Bold))
				ui.Text(tr.DevIconTestHint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton(tr.DevIconTest).Key("dev-icon-test").OnClick(func() {
						a.startDevIconTest()
					})
				})
			})

			// Toast 样式与交互测试卡片
			ui.Column().Style(cardStyle).Children(func() {
				ui.Text(tr.DevToastTest).Style(s.FontSize(14), s.FontWeight(s.Bold))
				ui.Text(tr.DevToastTestHint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

				// 四种语义类型预览
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Button(tr.DevToastBtnSuccess).Key("dev-toast-success").OnClick(func() {
						a.toast(tr.Success, tr.DevToastSuccessMsg)
					})
					ui.Button(tr.DevToastBtnInfo).Key("dev-toast-info").OnClick(func() {
						a.toastTyped(toastTypeInfo, tr.DevToastInfoTitle, tr.DevToastInfoMsg)
					})
					ui.Button(tr.DevToastBtnWarning).Key("dev-toast-warning").OnClick(func() {
						a.toast(tr.Warning, tr.DevToastWarningMsg)
					})
					ui.Button(tr.DevToastBtnError).Key("dev-toast-error").OnClick(func() {
						a.toastTyped(toastTypeError, tr.Error, tr.DevToastErrorMsg)
					})
				})

				// 布局与交互边界测试
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Button(tr.DevToastBtnSingle).Key("dev-toast-single").OnClick(func() {
						a.toastTyped(toastTypeSuccess, tr.DevToastSingleTitle, "")
					})
					ui.Button(tr.DevToastBtnAction).Key("dev-toast-action").OnClick(func() {
						a.toastWithAction(toastTypeInfo, tr.DevToastActionTitle, tr.DevToastActionMsg, tr.DevToastActionBtn, func() {
							a.toast(tr.Success, tr.DevToastActionClickedMsg)
						})
					})
					ui.Button(tr.DevToastBtnLong).Key("dev-toast-long").OnClick(func() {
						a.toastTyped(toastTypeWarning, tr.DevToastLongTitle, tr.DevToastLongMsg)
					})
					ui.Button(tr.DevToastBtnStack).Key("dev-toast-stack").OnClick(func() {
						a.toastTyped(toastTypeInfo, tr.DevToastInfoTitle, tr.DevToastInfoMsg)
						a.toast(tr.Warning, tr.DevToastWarningMsg)
						a.toast(tr.Success, tr.DevToastSuccessMsg)
					})
					ui.Button(tr.DevToastBtnClear).Key("dev-toast-clear").OnClick(func() {
						c.CloseToast("")
					})
				})
			})

			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Button(tr.DevHide).Key("dev-hide").OnClick(func() {
					a.devEnabled.Set(false)
					a.runAsync(func() {
						_ = a.settingsSvc.SaveDeveloperOptionsEnabled(false)
					})
					a.navigateNow(pageSettings)
				})
				ui.Button(tr.DevHiddenButton).Key("dev-easter").Style(s.Opacity(0.25)).OnClick(func() {
					a.showInfo(tr.DevHiddenFeature, tr.DevHiddenFeatureMsg)
				})
			})
		})
	})
}

func (a *App) startDevIconTest() {
	win := a.win
	title := a.tr().DevIconTest

	a.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  title,
			Filters: []mygo.FileFilter{
				{Name: "Executables & Icons", Extensions: []string{"exe", "lnk", "ico"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		target := paths[0]
		meta := winutil.GetFileMetadata(target)
		var pngBytes []byte
		if b, err := winutil.ExtractIconPNG(target, 128); err == nil && len(b) > 0 {
			pngBytes = b
		} else if b, err := mygo.Shell.FileIcon(target, 128); err == nil && len(b) > 0 {
			pngBytes = b
		}
		var bmp *ui.Bitmap
		if len(pngBytes) > 0 {
			bmp, _ = ui.DecodeBitmap(pngBytes)
		}
		a.update(func() {
			if bmp == nil {
				a.showInfo(a.tr().DevExtractFailed, a.tr().DevExtractFailedMsg)
				return
			}
			a.devIconPath = target
			a.devIconDesc = meta.Description
			a.devIconVersion = meta.Version
			a.devIconBmp = bmp
			a.devIconModalOpen.Set(true)
			a.bumpModal()
		})
	})
}
