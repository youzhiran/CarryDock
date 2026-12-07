package app

import (
	"context"
	"regexp"
	"strings"
	"time"

	"carrydock/internal/i18n"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type changelogMode uint8

const (
	changelogModeCurrent changelogMode = iota
	changelogModeLatest
)

var (
	mdHeadingRe    = regexp.MustCompile(`^\s{0,3}#{1,6}\s+\S`)
	mdFenceRe      = regexp.MustCompile("^\\s{0,3}(```|~~~)")
	mdQuoteRe      = regexp.MustCompile(`^\s{0,3}>\s+\S`)
	mdBulletListRe = regexp.MustCompile(`^\s*[-*+]\s+\S`)
	mdOrderListRe  = regexp.MustCompile(`^\s*\d+\.\s+\S`)
	mdRuleRe       = regexp.MustCompile(`^\s{0,3}(-{3,}|\*{3,}|_{3,})\s*$`)
	mdTableSepRe   = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)+\|?\s*$`)
	mdBoldRe       = regexp.MustCompile(`\*\*[^*\n]+\*\*|__[^_\n]+__`)
	mdInlineCodeRe = regexp.MustCompile("`[^`\n]+`")
	mdLinkRe       = regexp.MustCompile(`\[[^\]\n]+\]\([^\)\s]+\)`)
	mdStrikeRe     = regexp.MustCompile(`~~[^~\n]+~~`)
)

// isMarkdownContent 自动识别文本是否包含常见 Markdown 块级或行内语法。
func isMarkdownContent(src string) bool {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return false
	}
	normalized := strings.ReplaceAll(trimmed, "\r\n", "\n")
	for _, line := range strings.Split(normalized, "\n") {
		if mdHeadingRe.MatchString(line) ||
			mdFenceRe.MatchString(line) ||
			mdQuoteRe.MatchString(line) ||
			mdBulletListRe.MatchString(line) ||
			mdOrderListRe.MatchString(line) ||
			mdRuleRe.MatchString(line) ||
			mdTableSepRe.MatchString(line) {
			return true
		}
	}
	return mdBoldRe.MatchString(normalized) ||
		mdInlineCodeRe.MatchString(normalized) ||
		mdLinkRe.MatchString(normalized) ||
		mdStrikeRe.MatchString(normalized)
}

func (a *App) renderChangelogBody(key, content string) {
	tr := a.tr()
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		ui.Text(tr.ChangelogEmpty).Key(key+"-empty").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		return
	}
	if isMarkdownContent(trimmed) {
		a.renderMarkdownLite(key+"-md", trimmed)
		return
	}
	ui.Text(trimmed).Key(key+"-txt").Style(s.FontSize(13), s.Width(s.Fill)).Selectable()
}

func (a *App) openChangelogModal(mode changelogMode) {
	a.changelogMode = mode
	a.changelogModalOpen.Set(true)
	a.bumpUpdate()

	if mode == changelogModeCurrent {
		curVer := version.FullVersion()
		if matchedVer, date, body, ok := version.ExtractVersionChangelog(version.EmbeddedChangelog(), curVer); ok {
			a.changelogCurrentVer = matchedVer
			a.changelogCurrentDate = date
			a.changelogCurrentBody = body
			a.changelogCurrentFallback = false
			a.changelogCurrentFallbackVer = ""
			a.changelogCurrentErr = ""
			a.bumpUpdate()
			return
		}
		if a.changelogCurrentBody == "" && !a.changelogCurrentFetched && !a.changelogCurrentLoading {
			a.fetchCurrentVersionChangelog()
		}
		return
	}

	if a.latestReleaseCache == nil && !a.changelogLatestLoading {
		a.fetchLatestVersionChangelog(false)
	}
}

func (a *App) fetchCurrentVersionChangelog() {
	if a.changelogCurrentLoading {
		return
	}
	curVer := version.FullVersion()
	if a.updaterSvc == nil {
		if fbVer, fbDate, fbBody, ok := version.ExtractLatestRecordedChangelog(version.EmbeddedChangelog()); ok {
			a.changelogCurrentVer = curVer
			a.changelogCurrentDate = fbDate
			a.changelogCurrentBody = fbBody
			a.changelogCurrentFallback = true
			a.changelogCurrentFallbackVer = fbVer
			a.changelogCurrentErr = ""
		}
		a.changelogCurrentFetched = true
		a.bumpUpdate()
		return
	}

	a.changelogCurrentLoading = true
	a.changelogCurrentErr = ""
	a.bumpUpdate()

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, err := a.updaterSvc.FetchReleaseByTag(ctx, curVer)
		a.update(func() {
			defer a.bumpUpdate()
			a.changelogCurrentLoading = false
			a.changelogCurrentFetched = true
			if err == nil && info != nil && strings.TrimSpace(info.Changelog) != "" {
				a.changelogCurrentVer = info.Version
				a.changelogCurrentDate = info.PublishedAt
				a.changelogCurrentBody = info.Changelog
				a.changelogCurrentURL = info.HTMLURL
				a.changelogCurrentFallback = false
				a.changelogCurrentFallbackVer = ""
				a.changelogCurrentErr = ""
				return
			}
			if fbVer, fbDate, fbBody, ok := version.ExtractLatestRecordedChangelog(version.EmbeddedChangelog()); ok {
				a.changelogCurrentVer = curVer
				a.changelogCurrentDate = fbDate
				a.changelogCurrentBody = fbBody
				a.changelogCurrentFallback = true
				a.changelogCurrentFallbackVer = fbVer
				a.changelogCurrentErr = ""
				return
			}
			if err != nil {
				a.changelogCurrentErr = err.Error()
			}
		})
	})
}

func (a *App) fetchLatestVersionChangelog(force bool) {
	if a.changelogLatestLoading || a.updaterSvc == nil {
		return
	}
	if !force && a.latestReleaseCache != nil {
		return
	}
	a.changelogLatestLoading = true
	a.changelogLatestErr = ""
	a.bumpUpdate()

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, err := a.updaterSvc.FetchLatestRelease(ctx)
		a.update(func() {
			defer a.bumpUpdate()
			a.changelogLatestLoading = false
			if err != nil {
				a.changelogLatestErr = err.Error()
				return
			}
			if info != nil {
				infoCopy := *info
				a.latestReleaseCache = &infoCopy
				if updater.IsNewerVersion(version.FullVersion(), infoCopy.Version) && infoCopy.DownloadURL != "" {
					availCopy := infoCopy
					a.availableUpdate = &availCopy
				}
			}
		})
	})
}

func (a *App) changelogModalView() {
	c := ui.Current()
	sizeR := c.Size()

	ui.Dialog(a.changelogModalOpen, func(panel ui.Element) {
		panel.Key("modal-changelog").Style(s.MaxWidth(840))
		p := palette()

		ui.Column().Style(
			s.Gap(10),
			s.Dynamic(func() s.Attr {
				sz := sizeR.Get()
				winW := sz.Width
				if winW <= 0 {
					winW = 1020
				}
				maxModalW := max(float32(320), winW-72)
				modalW := min(max(winW*0.64, 520), 780)
				if modalW > maxModalW {
					modalW = maxModalW
				}
				return s.Width(modalW)
			}),
		).Children(func() {
			ui.Dynamic(func() {
				_ = a.lang.Get()
				_ = a.updateRev.Get()
				tr := a.tr()

				isCurrent := a.changelogMode == changelogModeCurrent
				var verLabel, dateLabel, bodyContent, releaseURL, errMsg string
				var loading, hasNewerUpdate bool

				if isCurrent {
					loading = a.changelogCurrentLoading
					verLabel = a.changelogCurrentVer
					if verLabel == "" {
						verLabel = version.FullVersion()
					}
					dateLabel = a.changelogCurrentDate
					bodyContent = a.changelogCurrentBody
					releaseURL = a.changelogCurrentURL
					errMsg = a.changelogCurrentErr
				} else {
					loading = a.changelogLatestLoading
					errMsg = a.changelogLatestErr
					if a.latestReleaseCache != nil {
						verLabel = a.latestReleaseCache.Version
						dateLabel = a.latestReleaseCache.PublishedAt
						bodyContent = a.latestReleaseCache.Changelog
						releaseURL = a.latestReleaseCache.HTMLURL
						hasNewerUpdate = updater.IsNewerVersion(version.FullVersion(), a.latestReleaseCache.Version) &&
							a.latestReleaseCache.DownloadURL != ""
					}
				}

				// 顶部标题、版本徽章与模式切换
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Icon(iconFileText).Style(s.FontSize(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Text(tr.ChangelogModalTitle).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true))
					if verLabel != "" {
						pillBadge(verLabel, p.accentTint, s.Palette.Accent)
					}
					if dateLabel != "" {
						pillBadge(dateLabel, p.subtleBg, s.Palette.TextMuted)
					}
					if !isCurrent && a.latestReleaseCache != nil {
						if hasNewerUpdate {
							pillBadge(tr.UpdateAvailableBadge, p.accentTint, s.Palette.Accent)
						} else {
							pillBadge(tr.ChangelogUpToDateBadge, p.successTint, s.Palette.Success)
						}
					}
					ui.Spacer()

					filterChip("cl-tab-current", tr.ChangelogTabCurrent, -1, isCurrent).OnClick(func() {
						a.openChangelogModal(changelogModeCurrent)
					})
					filterChip("cl-tab-latest", tr.ChangelogTabLatest, -1, !isCurrent).OnClick(func() {
						a.openChangelogModal(changelogModeLatest)
					})
					if !isCurrent {
						iconButton("cl-refresh", iconRefresh, tr.Refresh, a.changelogLatestLoading, false, nil).OnClick(func() {
							a.fetchLatestVersionChangelog(true)
						})
					}
				})

				ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(p.cardBorder))

				// 内容滚动区
				ui.ScrollView().Key("changelog-scroll").Style(
					s.Width(s.Fill), s.Padding(14), s.Radius(10),
					s.Background(p.subtleBg), s.BorderWidth(1), s.BorderColor(p.cardBorder),
					s.Dynamic(func() s.Attr {
						winH := sizeR.Get().Height
						if winH <= 0 {
							winH = 720
						}
						maxBodyH := max(float32(180), winH-210)
						bodyH := min(max(winH-260, 240), 540)
						if bodyH > maxBodyH {
							bodyH = maxBodyH
						}
						return s.Height(bodyH)
					}),
				).Children(func() {
					switch {
					case loading:
						ui.Row().Style(s.Gap(10), s.Padding(20, 4), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill)).Children(func() {
							ui.Spinner().Style(s.Width(18), s.Height(18))
							ui.Text(tr.ChangelogLoading).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
						})
					case errMsg != "":
						ui.Column().Style(s.Gap(10), s.Padding(8, 4), s.Width(s.Fill)).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Icon(iconAlertTriangle).Style(s.FontSize(15), s.TextColor(s.Palette.Warning), s.NoShrink(true))
								ui.Text(i18n.Fmt(tr.ChangelogLoadFailedFmt, errMsg)).
									Style(s.FontSize(13), s.TextColor(s.Palette.Warning), s.Grow(1), s.MinWidth(0))
							})
							ui.Row().Children(func() {
								ui.Button(tr.Retry).Key("cl-retry").OnClick(func() {
									if isCurrent {
										a.fetchCurrentVersionChangelog()
									} else {
										a.fetchLatestVersionChangelog(true)
									}
								})
							})
						})
					default:
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							if isCurrent && a.changelogCurrentFallback {
								fbLabel := a.changelogCurrentFallbackVer
								if fbLabel == "" {
									fbLabel = "-"
								}
								ui.Row().Style(
									s.Padding(8, 12), s.Radius(8), s.Background(p.accentTint),
									s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.32)),
									s.Gap(8), s.Align(s.Center), s.Width(s.Fill),
								).Children(func() {
									ui.Icon(iconInfo).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
									ui.Text(i18n.Fmt(tr.ChangelogCurrentFallbackFmt, version.FullVersion(), fbLabel)).
										Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
								})
							}
							a.renderChangelogBody("changelog-modal-body", bodyContent)
						})
					}
				})

				ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(p.cardBorder))

				// 底部操作栏
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					targetURL := releaseURL
					if targetURL == "" {
						targetURL = version.GitHubURL + "/releases"
					}
					modalIconButton("cl-github", iconExternalLink, tr.ChangelogViewOnGitHub, false).OnClick(func() {
						c.OpenURLThen(targetURL, func(err error) {
							if err != nil {
								a.logAndToastError(a.tr().Error, err)
							}
						})
					})
					ui.Spacer()
					if !isCurrent && hasNewerUpdate {
						modalIconButton("cl-update-now", iconDownload, tr.ChangelogUpdateNow, true).OnClick(func() {
							a.changelogModalOpen.Set(false)
							a.openAvailableUpdateModal()
						})
					}
					ui.Button(tr.Close).Key("cl-close").OnClick(func() {
						a.changelogModalOpen.Set(false)
					})
				})
			})
		})
	})
}
