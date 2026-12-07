package app

import (
	"carrydock/internal/winutil"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) devView() {
	p := palette()
	tr := a.tr()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24), s.Gap(16), s.MaxWidth(680)).Children(func() {
		ui.Text(tr.DevTitle).Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.Text(tr.DevHint).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))

		// 图标提取测试卡片
		ui.Column().Style(s.Padding(16), s.Gap(10), s.Radius(12), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder), s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: p.shadow})).Children(func() {
			ui.Text(tr.DevIconTest).Style(s.FontSize(14), s.FontWeight(s.Bold))
			ui.Text(tr.DevIconTestHint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton(tr.DevIconTest).Key("dev-icon-test").OnClick(func() {
					a.startDevIconTest()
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
