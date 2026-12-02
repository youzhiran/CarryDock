package app

import (
	"context"
	"regexp"
	"strings"
	"time"

	"carrydock/internal/i18n"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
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

func (a *App) renderChangelogBody(c *ui.Context, key, content string) {
	t := c.Theme()
	tr := a.tr()
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		ui.Text(c.Key(key+"-empty"), tr.ChangelogEmpty).FontSize(12).TextColor(t.TextMuted)
		return
	}
	if isMarkdownContent(trimmed) {
		if a.changelogMDOpts.Theme == nil {
			a.changelogMDOpts.Theme = &markdown.Theme{
				FontSize: 13,
			}
			a.changelogMDOpts.WrapCode = true
		}
		markdown.View(c.Key(key+"-md"), trimmed, &a.changelogMDOpts).FillWidth()
		return
	}
	ui.Text(c.Key(key+"-txt"), trimmed).FontSize(13).Selectable().FillWidth()
}

func (a *App) openChangelogModal(mode changelogMode) {
	a.changelogMode = mode
	a.changelogModalOpen = true

	if mode == changelogModeCurrent {
		curVer := version.FullVersion()
		if matchedVer, date, body, ok := version.ExtractVersionChangelog(version.EmbeddedChangelog(), curVer); ok {
			a.changelogCurrentVer = matchedVer
			a.changelogCurrentDate = date
			a.changelogCurrentBody = body
			a.changelogCurrentFallback = false
			a.changelogCurrentFallbackVer = ""
			a.changelogCurrentErr = ""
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
		return
	}

	a.changelogCurrentLoading = true
	a.changelogCurrentErr = ""

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, err := a.updaterSvc.FetchReleaseByTag(ctx, curVer)
		a.update(func() {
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

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, err := a.updaterSvc.FetchLatestRelease(ctx)
		a.update(func() {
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

func (a *App) changelogModalView(c *ui.Context) {
	if !a.changelogModalOpen {
		return
	}
	t := c.Theme()
	p := paletteOf(t)
	tr := a.tr()

	ui.Modal(c.Key("modal-changelog"), &a.changelogModalOpen, func() {
		winW, winH := c.Size()
		if winW <= 0 {
			winW = 1020
		}
		if winH <= 0 {
			winH = 720
		}
		maxModalW := max(float32(320), winW-72)
		modalW := min(max(winW*0.64, 520), 780)
		if modalW > maxModalW {
			modalW = maxModalW
		}
		maxBodyH := max(float32(180), winH-210)
		bodyH := min(max(winH-260, 240), 540)
		if bodyH > maxBodyH {
			bodyH = maxBodyH
		}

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

		ui.Column(c).Width(modalW).Gap(10).Children(func() {
			// 顶部标题、版本徽章与模式切换
			ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
				ui.Icon(c, iconFileText).FontSize(18).TextColor(t.Accent).Shrink(0)
				ui.Text(c, tr.ChangelogModalTitle).FontSize(16).Bold().SingleLine()
				if verLabel != "" {
					pillBadge(c, verLabel, p.accentTint, t.Accent)
				}
				if dateLabel != "" {
					pillBadge(c, dateLabel, p.subtleBg, t.TextMuted)
				}
				if !isCurrent && a.latestReleaseCache != nil {
					if hasNewerUpdate {
						pillBadge(c, tr.UpdateAvailableBadge, p.accentTint, t.Accent)
					} else {
						pillBadge(c, tr.ChangelogUpToDateBadge, p.successTint, t.Success)
					}
				}
				ui.Spacer(c)

				if filterChip(c, "cl-tab-current", tr.ChangelogTabCurrent, -1, isCurrent).Clicked() {
					a.openChangelogModal(changelogModeCurrent)
				}
				if filterChip(c, "cl-tab-latest", tr.ChangelogTabLatest, -1, !isCurrent).Clicked() {
					a.openChangelogModal(changelogModeLatest)
				}
				if !isCurrent {
					if iconButton(c, "cl-refresh", iconRefresh, tr.Refresh, a.changelogLatestLoading, false, nil).Clicked() {
						a.fetchLatestVersionChangelog(true)
					}
				}
			})

			ui.Box(c).Height(1).FillWidth().Background(p.cardBorder)

			// 内容滚动区
			ui.Scroll(c.Key("changelog-scroll")).Height(bodyH).FillWidth().Padding(14).Radius(10).
				Background(p.subtleBg).Border(1, p.cardBorder).Children(func() {
				switch {
				case loading:
					ui.Row(c).Gap(10).Padding(20, 4).AlignItems(ui.Center).Justify(ui.Center).FillWidth().Children(func() {
						ui.Spinner(c).Size(18, 18)
						ui.Text(c, tr.ChangelogLoading).FontSize(13).TextColor(t.TextMuted)
					})
				case errMsg != "":
					ui.Column(c).Gap(10).Padding(8, 4).FillWidth().Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconAlertTriangle).FontSize(15).TextColor(t.Warning).Shrink(0)
							ui.Text(c, i18n.Fmt(tr.ChangelogLoadFailedFmt, errMsg)).
								FontSize(13).TextColor(t.Warning).Grow(1).MinWidth(0)
						})
						ui.Row(c).Children(func() {
							if ui.Button(c.Key("cl-retry"), tr.Retry).Clicked() {
								if isCurrent {
									a.fetchCurrentVersionChangelog()
								} else {
									a.fetchLatestVersionChangelog(true)
								}
							}
						})
					})
				default:
					ui.Column(c).FillWidth().Gap(10).Children(func() {
						if isCurrent && a.changelogCurrentFallback {
							fbLabel := a.changelogCurrentFallbackVer
							if fbLabel == "" {
								fbLabel = "-"
							}
							ui.Row(c).Padding(8, 12).Radius(8).Background(p.accentTint).
								Border(1, t.Accent.Alpha(0.32)).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
								ui.Icon(c, iconInfo).FontSize(14).TextColor(t.Accent).Shrink(0)
								ui.Text(c, i18n.Fmt(tr.ChangelogCurrentFallbackFmt, version.FullVersion(), fbLabel)).
									FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0)
							})
						}
						a.renderChangelogBody(c, "changelog-modal-body", bodyContent)
					})
				}
			})

			ui.Box(c).Height(1).FillWidth().Background(p.cardBorder)

			// 底部操作栏
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				targetURL := releaseURL
				if targetURL == "" {
					targetURL = version.GitHubURL + "/releases"
				}
				if modalIconButton(c, "cl-github", iconExternalLink, tr.ChangelogViewOnGitHub, false).Clicked() {
					c.OpenURLThen(targetURL, func(err error) {
						if err != nil {
							a.logAndToastError(a.tr().Error, err)
						}
					})
				}
				ui.Spacer(c)
				if !isCurrent && hasNewerUpdate {
					if modalIconButton(c, "cl-update-now", iconDownload, tr.ChangelogUpdateNow, true).Clicked() {
						a.changelogModalOpen = false
						a.openAvailableUpdateModal()
					}
				}
				if ui.Button(c.Key("cl-close"), tr.Close).Clicked() {
					a.changelogModalOpen = false
				}
			})
		})
	})
}
