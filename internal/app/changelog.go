package app

import (
	"context"
	"fmt"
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
	changelogModeAll
)

const (
	defaultChangelogReleasesLimit = 20
	defaultExpandedReleaseCount   = 5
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

func cloneReleaseInfo(in updater.ReleaseInfo) updater.ReleaseInfo {
	out := in
	if len(in.IncludedUpdates) > 0 {
		out.IncludedUpdates = make([]updater.ReleaseInfo, len(in.IncludedUpdates))
		copy(out.IncludedUpdates, in.IncludedUpdates)
	}
	return out
}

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

// applyRemoteReleases 统一写入批量拉取的远程 Releases 缓存，并同步更新最新版与跨版本待更新信息。
func (a *App) applyRemoteReleases(releases []updater.ReleaseInfo) {
	if len(releases) == 0 {
		return
	}
	copied := make([]updater.ReleaseInfo, len(releases))
	for i, r := range releases {
		r.IncludedUpdates = nil
		copied[i] = r
	}
	a.remoteReleasesCache = copied

	// 挑选版本号最高的正式发布版本作为最新版
	latest := copied[0]
	for _, r := range copied[1:] {
		if updater.CompareVersions(r.Version, latest.Version) > 0 {
			latest = r
		}
	}
	curVer := version.FullVersion()
	pending := updater.FilterNewerReleases(curVer, copied)
	latestCopy := cloneReleaseInfo(latest)
	if len(pending) > 0 {
		latestCopy.IncludedUpdates = pending
	}
	a.latestReleaseCache = &latestCopy

	if updater.IsNewerVersion(curVer, latestCopy.Version) && latestCopy.DownloadURL != "" {
		availCopy := cloneReleaseInfo(latestCopy)
		a.availableUpdate = &availCopy
	}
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
		// 若已缓存远程多版本列表，优先复用匹配当前版本的记录以减少额外 API 请求
		for _, r := range a.remoteReleasesCache {
			if updater.IsSameVersion(curVer, r.Version) && strings.TrimSpace(r.Changelog) != "" {
				a.changelogCurrentVer = r.Version
				a.changelogCurrentDate = r.PublishedAt
				a.changelogCurrentBody = r.Changelog
				a.changelogCurrentURL = r.HTMLURL
				a.changelogCurrentFallback = false
				a.changelogCurrentFallbackVer = ""
				a.changelogCurrentErr = ""
				a.changelogCurrentFetched = true
				a.bumpUpdate()
				return
			}
		}
		if a.changelogCurrentBody == "" && !a.changelogCurrentFetched && !a.changelogCurrentLoading {
			a.fetchCurrentVersionChangelog()
		}
		return
	}

	if len(a.remoteReleasesCache) == 0 && a.latestReleaseCache == nil && !a.changelogLatestLoading {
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
	if !force && (len(a.remoteReleasesCache) > 0 || a.latestReleaseCache != nil) {
		return
	}
	includePrerelease := a.setCheckPrerelease.Peek()
	a.changelogLatestLoading = true
	a.changelogLatestErr = ""
	a.bumpUpdate()

	a.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		releases, err := a.updaterSvc.FetchReleasesWithPrerelease(ctx, defaultChangelogReleasesLimit, includePrerelease)
		a.update(func() {
			defer a.bumpUpdate()
			a.changelogLatestLoading = false
			if a.setCheckPrerelease.Peek() != includePrerelease {
				return
			}
			if err != nil {
				a.changelogLatestErr = err.Error()
				return
			}
			a.applyRemoteReleases(releases)
		})
	})
}

func (a *App) isChangelogCardExpanded(ver string, idx int, isPending bool) bool {
	if a.changelogExpanded != nil {
		if expanded, ok := a.changelogExpanded[ver]; ok {
			return expanded
		}
	}
	return idx < defaultExpandedReleaseCount || isPending
}

func (a *App) toggleChangelogCardExpanded(ver string, currentlyExpanded bool) {
	if a.changelogExpanded == nil {
		a.changelogExpanded = make(map[string]bool)
	}
	a.changelogExpanded[ver] = !currentlyExpanded
	a.bumpUpdate()
}

func (a *App) setAllChangelogCardsExpanded(releases []updater.ReleaseInfo, expanded bool) {
	if a.changelogExpanded == nil {
		a.changelogExpanded = make(map[string]bool, len(releases))
	}
	for _, rel := range releases {
		a.changelogExpanded[rel.Version] = expanded
	}
	a.bumpUpdate()
}

func embeddedChangelogToReleases() []updater.ReleaseInfo {
	entries := version.ParseEmbeddedChangelogs(version.EmbeddedChangelog())
	if len(entries) == 0 {
		return nil
	}
	out := make([]updater.ReleaseInfo, 0, len(entries))
	for _, ent := range entries {
		ver := strings.TrimSpace(ent.Version)
		if ver == "" {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(ver), "v") {
			ver = "v" + ver
		}
		out = append(out, updater.ReleaseInfo{
			Version:     ver,
			Changelog:   ent.Body,
			PublishedAt: ent.Date,
		})
	}
	return out
}

func (a *App) changelogModalView() {
	c := ui.Current()
	sizeR := c.Size()

	ui.Dialog(a.changelogModalOpen, func(panel ui.Element) {
		panel.Key("modal-changelog").Style(s.MaxWidth(860))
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
				modalW := min(max(winW*0.68, 540), 820)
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
				curVer := version.FullVersion()

				mode := a.changelogMode
				isCurrent := mode == changelogModeCurrent
				isLatest := mode == changelogModeLatest
				isAll := mode == changelogModeAll

				var verLabel, dateLabel, bodyContent, releaseURL, errMsg string
				var loading, hasNewerUpdate bool
				var allReleases []updater.ReleaseInfo
				var allOfflineFallback bool
				var pendingReleases []updater.ReleaseInfo

				if a.latestReleaseCache != nil {
					hasNewerUpdate = updater.IsNewerVersion(curVer, a.latestReleaseCache.Version) &&
						a.latestReleaseCache.DownloadURL != ""
					if len(a.latestReleaseCache.IncludedUpdates) > 0 {
						pendingReleases = a.latestReleaseCache.IncludedUpdates
					} else if len(a.remoteReleasesCache) > 0 {
						pendingReleases = updater.FilterNewerReleases(curVer, a.remoteReleasesCache)
					}
				}

				switch mode {
				case changelogModeCurrent:
					loading = a.changelogCurrentLoading
					verLabel = a.changelogCurrentVer
					if verLabel == "" {
						verLabel = curVer
					}
					dateLabel = a.changelogCurrentDate
					bodyContent = a.changelogCurrentBody
					releaseURL = a.changelogCurrentURL
					errMsg = a.changelogCurrentErr
				case changelogModeLatest:
					loading = a.changelogLatestLoading
					errMsg = a.changelogLatestErr
					if a.latestReleaseCache != nil {
						verLabel = a.latestReleaseCache.Version
						dateLabel = a.latestReleaseCache.PublishedAt
						bodyContent = a.latestReleaseCache.Changelog
						releaseURL = a.latestReleaseCache.HTMLURL
					}
				case changelogModeAll:
					loading = a.changelogLatestLoading
					errMsg = a.changelogLatestErr
					releaseURL = version.GitHubURL + "/releases"
					if len(a.remoteReleasesCache) > 0 {
						allReleases = a.remoteReleasesCache
					} else if a.latestReleaseCache != nil {
						allReleases = []updater.ReleaseInfo{*a.latestReleaseCache}
					} else if !loading {
						if fallback := embeddedChangelogToReleases(); len(fallback) > 0 {
							allReleases = fallback
							allOfflineFallback = errMsg != ""
						}
					}
				}

				// 顶部标题、版本徽章与模式切换
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Icon(iconFileText).Style(s.FontSize(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Text(tr.ChangelogModalTitle).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true))
					if isAll {
						if len(allReleases) > 0 {
							pillBadge(i18n.Fmt(tr.ChangelogCountBadgeFmt, len(allReleases)), p.accentTint, s.Palette.Accent)
						}
						if a.latestReleaseCache != nil {
							if hasNewerUpdate {
								pillBadge(tr.UpdateAvailableBadge, p.accentTint, s.Palette.Accent)
							} else {
								pillBadge(tr.ChangelogUpToDateBadge, p.successTint, s.Palette.Success)
							}
						}
					} else {
						if verLabel != "" {
							pillBadge(verLabel, p.accentTint, s.Palette.Accent)
						}
						if dateLabel != "" {
							pillBadge(dateLabel, p.subtleBg, s.Palette.TextMuted)
						}
						if isLatest && a.latestReleaseCache != nil {
							if a.latestReleaseCache.Prerelease {
								pillBadge(tr.UpdatePrereleaseBadge, p.warningTint, s.Palette.Warning)
							}
							if hasNewerUpdate {
								pillBadge(tr.UpdateAvailableBadge, p.accentTint, s.Palette.Accent)
							} else {
								pillBadge(tr.ChangelogUpToDateBadge, p.successTint, s.Palette.Success)
							}
						}
					}
					ui.Spacer()

					filterChip("cl-tab-current", tr.ChangelogTabCurrent, -1, isCurrent).OnClick(func() {
						a.openChangelogModal(changelogModeCurrent)
					})
					filterChip("cl-tab-latest", tr.ChangelogTabLatest, -1, isLatest).OnClick(func() {
						a.openChangelogModal(changelogModeLatest)
					})
					filterChip("cl-tab-all", tr.ChangelogTabAll, -1, isAll).OnClick(func() {
						a.openChangelogModal(changelogModeAll)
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
					case errMsg != "" && (!isAll || len(allReleases) == 0):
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
					case isAll:
						a.renderAllReleasesTimeline(c, curVer, allReleases, allOfflineFallback, errMsg)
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
									ui.Text(i18n.Fmt(tr.ChangelogCurrentFallbackFmt, curVer, fbLabel)).
										Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
								})
							}
							if isLatest && len(pendingReleases) > 1 && a.latestReleaseCache != nil {
								ui.Row().Style(
									s.Padding(8, 12), s.Radius(8), s.Background(p.accentTint),
									s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.32)),
									s.Gap(8), s.Align(s.Center), s.Width(s.Fill), s.Wrap(true),
								).Children(func() {
									ui.Icon(iconInfo).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
									ui.Text(i18n.Fmt(tr.ChangelogPendingHintFmt, len(pendingReleases), curVer, a.latestReleaseCache.Version)).
										Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
									ui.Button(tr.ChangelogViewAllUpdates).Key("cl-view-pending").OnClick(func() {
										if hasNewerUpdate && a.availableUpdate != nil {
											a.changelogModalOpen.Set(false)
											a.openAvailableUpdateModal()
										} else {
											a.openChangelogModal(changelogModeAll)
										}
									})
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

func (a *App) renderAllReleasesTimeline(c *ui.Context, curVer string, releases []updater.ReleaseInfo, offlineFallback bool, errMsg string) {
	p := palette()
	tr := a.tr()

	if len(releases) == 0 {
		ui.Text(tr.ChangelogEmpty).Key("cl-all-empty").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		return
	}

	allExpanded := true
	for idx, rel := range releases {
		isPending := updater.IsNewerVersion(curVer, rel.Version)
		if !a.isChangelogCardExpanded(rel.Version, idx, isPending) {
			allExpanded = false
			break
		}
	}

	ui.Column().Key("cl-all-list").Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		if offlineFallback && errMsg != "" {
			ui.Row().Style(
				s.Padding(8, 12), s.Radius(8), s.Background(p.warningTint),
				s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.35)),
				s.Gap(8), s.Align(s.Center), s.Width(s.Fill), s.Wrap(true),
			).Children(func() {
				ui.Icon(iconAlertTriangle).Style(s.FontSize(14), s.TextColor(s.Palette.Warning), s.NoShrink(true))
				ui.Text(i18n.Fmt(tr.ChangelogAllOfflineFallbackFmt, errMsg)).
					Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
				ui.Button(tr.Retry).Key("cl-all-retry").OnClick(func() {
					a.fetchLatestVersionChangelog(true)
				})
			})
		}

		if len(releases) > 1 {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spacer()
				toggleLabel := tr.ChangelogExpandAll
				targetExpand := true
				if allExpanded {
					toggleLabel = tr.ChangelogCollapseAll
					targetExpand = false
				}
				ui.Button(toggleLabel).Key("cl-toggle-all").OnClick(func() {
					a.setAllChangelogCardsExpanded(releases, targetExpand)
				})
			})
		}

		for idx, rel := range releases {
			relCopy := rel
			isLatest := idx == 0 && !offlineFallback
			isCurrent := updater.IsSameVersion(curVer, relCopy.Version)
			isPending := updater.IsNewerVersion(curVer, relCopy.Version)
			expanded := a.isChangelogCardExpanded(relCopy.Version, idx, isPending)
			cardKey := fmt.Sprintf("cl-rel-%d", idx)

			borderColor := p.cardBorder
			if isPending {
				borderColor = s.Palette.Accent.Alpha(0.35)
			}

			ui.Column().Key(cardKey).Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(8),
				s.Background(p.card), s.BorderWidth(1), s.BorderColor(borderColor),
				s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					toggleIcon := iconChevronRight
					if expanded {
						toggleIcon = iconChevronDown
					}
					ui.Row().Key(cardKey+"-hdr").Style(
						s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Wrap(true),
						s.Padding(2, 4), s.Radius(6), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(p.subtleBg)),
					).OnClick(func() {
						a.toggleChangelogCardExpanded(relCopy.Version, expanded)
					}).Children(func() {
						ui.Icon(toggleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))

						verBg := p.subtleBg
						verFg := s.Palette.Text
						if isLatest || isPending {
							verBg = p.accentTint
							verFg = s.Palette.Accent
						} else if isCurrent {
							verBg = p.successTint
							verFg = s.Palette.Success
						}
						pillBadge(relCopy.Version, verBg, verFg)

						if relCopy.Prerelease {
							pillBadge(tr.UpdatePrereleaseBadge, p.warningTint, s.Palette.Warning)
						}
						if relCopy.PublishedAt != "" {
							pillBadge(relCopy.PublishedAt, p.subtleBg, s.Palette.TextMuted)
						}
						if isLatest {
							pillBadge(tr.ChangelogLatestBadge, p.accentTint, s.Palette.Accent)
						}
						if isCurrent {
							pillBadge(tr.ChangelogCurrentBadge, p.successTint, s.Palette.Success)
						} else if isPending && !isLatest {
							pillBadge(tr.ChangelogNewBadge, p.accentTint, s.Palette.Accent)
						}
					})

					if relCopy.HTMLURL != "" {
						relURL := relCopy.HTMLURL
						iconButton(cardKey+"-open", iconExternalLink, tr.ChangelogViewOnGitHub, false, false, nil).OnClick(func() {
							c.OpenURLThen(relURL, func(err error) {
								if err != nil {
									a.logAndToastError(a.tr().Error, err)
								}
							})
						})
					}
				})

				if expanded {
					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(p.cardBorder))
					a.renderChangelogBody(cardKey+"-body", relCopy.Changelog)
				}
			})
		}
	})
}
