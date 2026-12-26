package app

import (
	"path/filepath"
	"strings"

	"carrydock/internal/i18n"
	"carrydock/internal/settings"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) programHelpModalView() {
	tr := a.tr()

	ui.Watch(a.helpModalOpen.Get, func(open, prev bool) {
		if prev && !open {
			if a.helpCancel != nil {
				a.helpCancel()
				a.helpCancel = nil
			}
			a.helpRunSeq++
			a.helpLoading = false
			if a.helpReturnToSwSettings {
				a.helpReturnToSwSettings = false
				a.swSettingsModalOpen.Set(true)
			}
			a.bumpModal()
		}
	})

	ui.Dialog(a.helpModalOpen, func(panel ui.Element) {
		panel.Key("modal-program-help").Style(style.MaxWidth(720))
		p := palette()
		monoFont := "Cascadia Mono, Consolas, JetBrains Mono, monospace"
		if font := a.fontFamily.Peek(); font != "" {
			monoFont += ", " + settings.BuildFontStack(font)
		}

		ui.Column().Style(style.Width(660), style.Gap(10)).Children(func() {
			// 标题与执行状态徽章
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconHelp).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
				ui.Text(func() string {
					_ = a.modalRev.Get()
					return i18n.Fmt(tr.HelpTitleFmt, a.displayNameFor(a.helpTarget))
				}).Style(style.FontSize(16), style.FontWeight(style.Bold), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					if a.helpLoading {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
							ui.Spinner().Style(style.Width(14), style.Height(14))
							ui.Text(tr.HelpRunning).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
					} else if a.helpTimedOut {
						pillBadge(tr.HelpTimedOutBadge, p.warningTint, style.Palette.Warning)
					} else if a.helpCanceled {
						pillBadge(tr.HelpCanceledBadge, p.subtleBg, style.Palette.TextMuted)
					} else if a.helpErr != "" {
						pillBadge(tr.HelpErrorBadge, p.dangerTint, style.Palette.Danger)
					} else if a.helpExitCode >= 0 {
						bg := p.successTint
						fg := style.Palette.Success
						if a.helpExitCode != 0 {
							bg = p.warningTint
							fg = style.Palette.Warning
						}
						pillBadge(i18n.Fmt(tr.HelpExitCodeFmt, a.helpExitCode, formatHelpDuration(a.helpDuration)), bg, fg)
					}
				})
			})

			// 目标程序选择或当前命令预览
			if len(a.helpExecChoices) > 1 {
				labels, labelToPath, selectedLabel := buildHelpExecChoices(a.helpExecChoices, a.helpTarget.InstallPath, a.helpSelectedExe)
				selSig := ui.NewSignal(selectedLabel)
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(tr.HelpTargetExe).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					ui.Select(selSig, labels).Key("help-exe-select").Style(style.Grow(1)).OnChange(func() {
						if next, ok := labelToPath[selSig.Peek()]; ok && !winutil.SamePath(next, a.helpSelectedExe) {
							a.helpSelectedExe = next
							a.runProgramHelp()
						}
					})
				})
			} else {
				ui.Show(func() bool {
					_ = a.modalRev.Get()
					return a.helpCmdDisplay != ""
				}, func() {
					ui.Text(func() string {
						_ = a.modalRev.Get()
						return a.helpCmdDisplay
					}).Style(style.Font(monoFont), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Width(style.Fill)).TruncateMiddle().Selectable()
				})
			}

			// 帮助参数输入与运行 / 停止按钮
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.TextInput(a.helpArgs).
					Placeholder(tr.HelpArgsPlaceholder).
					OnSubmit(func() {
						if !a.helpLoading {
							a.runProgramHelp()
						}
					}).
					Key("help-args-input").
					Style(style.Grow(1))
				ui.Show(func() bool {
					_ = a.modalRev.Get()
					return a.helpLoading
				}, func() {
					ui.Button(tr.HelpStopBtn).Key("help-stop-btn").OnClick(func() {
						a.stopProgramHelp()
					})
				}, func() {
					ui.PrimaryButton(tr.HelpRunBtn).Key("help-run-btn").OnClick(func() {
						a.runProgramHelp()
					})
				})
			})

			// 常见帮助参数快捷切换芯片
			presets := []string{"--help", "-h", "/?", "help", "--version"}
			ui.Dynamic(func() {
				curArgs := strings.TrimSpace(a.helpArgs.Get())
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					for _, preset := range presets {
						presetCopy := preset
						filterChip("help-preset-"+presetCopy, presetCopy, -1, curArgs == presetCopy).OnClick(func() {
							a.helpArgs.Set(presetCopy)
							a.runProgramHelp()
						})
					}
				})
			})

			// 帮助输出滚动区域
			ui.ScrollView().Key("help-output-scroll").TrackScroll(a.helpScrollState).
				Style(style.Height(290), style.Width(style.Fill), style.Padding(12), style.Radius(10), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder)).Children(func() {
				ui.Dynamic(func() {
					_ = a.modalRev.Get()
					if a.helpLoading {
						ui.Column().Style(style.Width(style.Fill), style.Height(260), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
							ui.Spinner().Style(style.Width(20), style.Height(20))
							ui.Text(i18n.Fmt(tr.HelpRunningCmdFmt, a.helpCmdDisplay)).
								Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
						return
					}
					if a.helpErr != "" {
						ui.Text(a.helpErr).Style(style.FontSize(12), style.TextColor(style.Palette.Danger), style.Width(style.Fill)).Selectable()
						return
					}
					ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						if a.helpTimedOut {
							helpNoticeBanner(tr.HelpTimedOutHint, p.warningTint, style.Palette.Warning)
						}
						if a.helpCanceled {
							helpNoticeBanner(tr.HelpCanceledHint, p.card, style.Palette.TextMuted)
						}
						if a.helpTruncated {
							helpNoticeBanner(tr.HelpTruncatedHint, p.warningTint, style.Palette.Warning)
						}
						if strings.TrimSpace(a.helpOutput) == "" {
							ui.Text(tr.HelpEmptyOutput).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
						} else {
							ui.Text(a.helpOutput).Style(style.Font(monoFont), style.FontSize(12), style.LineHeight(1.45), style.Width(style.Fill)).Selectable()
						}
					})
				})
			})

			// 底部操作栏：复制输出与关闭
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button("").Key("help-copy-btn").Label(tr.HelpCopyOutput).
					Disabled(func() bool {
						_ = a.modalRev.Get()
						return a.helpLoading || strings.TrimSpace(a.helpOutput) == ""
					}).
					OnClick(func() {
						a.writeClipboard(a.helpOutput)
						a.toast(tr.Success, tr.HelpCopiedToast)
					}).
					Children(func() {
						ui.Icon(iconCopy).Style(style.FontSize(14))
						ui.Text(tr.HelpCopyOutput).Style(style.SingleLine(true))
					})
				ui.Spacer()
				ui.PrimaryButton(tr.Close).Key("help-close-btn").OnClick(func() {
					a.closeProgramHelpModal()
				})
			})
		})
	})
}

func helpNoticeBanner(text string, bg, fg style.Color) {
	ui.Row().Style(style.Padding(6, 10), style.Radius(6), style.Background(bg), style.Width(style.Fill)).Children(func() {
		ui.Text(text).Style(style.FontSize(12), style.TextColor(fg), style.Width(style.Fill))
	})
}

func buildHelpExecChoices(choices []string, installPath, selectedExe string) ([]string, map[string]string, string) {
	labels := make([]string, len(choices))
	labelToPath := make(map[string]string, len(choices))
	var selectedLabel string
	for i, p := range choices {
		lbl := filepath.Base(p)
		if installPath != "" {
			if rel, err := filepath.Rel(installPath, p); err == nil && !strings.HasPrefix(rel, "..") {
				lbl = rel
			}
		}
		if _, exists := labelToPath[lbl]; exists {
			lbl = p
		}
		labels[i] = lbl
		labelToPath[lbl] = p
		if winutil.SamePath(p, selectedExe) {
			selectedLabel = lbl
		}
	}
	if selectedLabel == "" && len(labels) > 0 {
		selectedLabel = labels[0]
	}
	return labels, labelToPath, selectedLabel
}
