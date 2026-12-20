package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"carrydock/internal/catalog"
	"carrydock/internal/i18n"
	"carrydock/internal/logger"
	"carrydock/internal/pinyin"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const catalogSearchDebounce = 120 * time.Millisecond

type catalogSearchEntry struct {
	name       string
	id         string
	summary    string
	tags       []string
	categories []string
}

func (a *App) setCatalogItems(items []catalog.CatalogListItem) {
	a.catalogItems = items
	idx := make([]catalogSearchEntry, len(items))
	for i, it := range items {
		tags := make([]string, len(it.Entry.Tags))
		for j, t := range it.Entry.Tags {
			tags[j] = strings.ToLower(t)
		}
		cats := make([]string, len(it.Entry.Categories))
		for j, c := range it.Entry.Categories {
			cats[j] = strings.ToLower(c)
		}
		idx[i] = catalogSearchEntry{
			name:       strings.ToLower(it.Entry.Name),
			id:         strings.ToLower(it.Entry.ID),
			summary:    strings.ToLower(it.Entry.Summary),
			tags:       tags,
			categories: cats,
		}
	}
	a.catalogSearchIndex = idx
}

func (a *App) cancelCatalogSync() {
	if a.catalogSyncCancel != nil {
		a.catalogSyncCancel()
	}
}

func (a *App) catalogUpdateCount() int {
	return len(dedupeUpdatableCatalogItems(a.catalogItems, ""))
}

func (a *App) hasEnabledCatalogSources() bool {
	for _, src := range a.catalogSources {
		if src.Enabled {
			return true
		}
	}
	return false
}

func (a *App) reloadCatalog() {
	if a.catalogSvc == nil {
		return
	}
	a.catalogLoading = true
	a.bumpCatalog()

	a.runAsync(func() {
		sources, srcErr := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, itemErr := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			a.catalogLoading = false
			if srcErr == nil {
				a.catalogSources = sources
			}
			if itemErr == nil {
				a.setCatalogItems(items)
			}
			a.bumpCatalog()
		})
	})
}

func (a *App) formatSyncProgressText(tr i18n.Strings, pr catalog.SyncProgress) string {
	name := strings.TrimSpace(pr.SourceName)
	if name == "" {
		name = pr.SourceID
	}
	if pr.BytesDownloaded > 0 {
		if pr.BytesTotal > 0 {
			return i18n.Fmt(tr.CatalogSyncProgressBytesFmt, name,
				fmt.Sprintf("%s / %s", formatBytes(pr.BytesDownloaded), formatBytes(pr.BytesTotal)))
		}
		return i18n.Fmt(tr.CatalogSyncProgressBytesFmt, name, formatBytes(pr.BytesDownloaded))
	}
	return i18n.Fmt(tr.CatalogSyncProgressFmt, name)
}

func (a *App) syncCatalogSource(sourceID string) {
	if a.catalogSvc == nil || a.catalogSyncing {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.catalogSyncCancel = cancel
	a.catalogSyncing = true
	tr := a.tr()
	a.catalogSyncStatus.Set(tr.CatalogSyncing)
	a.bumpCatalog()

	a.runAsync(func() {
		cached, err := a.catalogSvc.SyncSourceWithProgress(ctx, sourceID, func(pr catalog.SyncProgress) {
			txt := a.formatSyncProgressText(tr, pr)
			a.update(func() {
				if a.catalogSyncing {
					a.catalogSyncStatus.Set(txt)
				}
			})
		})
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			a.catalogSyncing = false
			a.catalogSyncCancel = nil
			a.catalogSyncStatus.Set("")
			a.catalogSources = sources
			a.setCatalogItems(items)
			a.bumpCatalog()
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					a.logAndToastError(tr.Error, err)
				}
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.CatalogSourceSyncDoneFmt, cached.SourceName, len(cached.Packages)))
		})
	})
}

func (a *App) syncAllCatalogSources() {
	if a.catalogSvc == nil || a.catalogSyncing {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.catalogSyncCancel = cancel
	a.catalogSyncing = true
	tr := a.tr()
	a.catalogSyncStatus.Set(tr.CatalogSyncing)
	a.bumpCatalog()

	a.runAsync(func() {
		errs := a.catalogSvc.SyncAllEnabledWithProgress(ctx, func(pr catalog.SyncProgress) {
			txt := a.formatSyncProgressText(tr, pr)
			a.update(func() {
				if a.catalogSyncing {
					a.catalogSyncStatus.Set(txt)
				}
			})
		})
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			a.catalogSyncing = false
			a.catalogSyncCancel = nil
			a.catalogSyncStatus.Set("")
			a.catalogSources = sources
			a.setCatalogItems(items)
			a.bumpCatalog()
			if len(errs) > 0 {
				nameByID := make(map[string]string, len(sources))
				for _, src := range sources {
					nameByID[src.ID] = src.Name
				}
				ids := make([]string, 0, len(errs))
				for id, e := range errs {
					if errors.Is(e, context.Canceled) {
						continue
					}
					ids = append(ids, id)
				}
				if len(ids) == 0 {
					return
				}
				sort.Strings(ids)
				if len(ids) == 1 {
					a.logAndToastError(tr.Error, errs[ids[0]])
					return
				}
				lines := make([]string, 0, len(ids))
				for _, id := range ids {
					label := nameByID[id]
					if label == "" {
						label = id
					}
					logger.Warn("同步软件库源失败 (%s): %v", label, errs[id])
					lines = append(lines, fmt.Sprintf("• %s: %v", label, errs[id]))
				}
				a.showInfo(tr.CatalogSyncMultiFailTitle, strings.Join(lines, "\n"))
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.CatalogSourceSyncDoneFmt, tr.CatalogTitle, len(items)))
		})
	})
}

func (a *App) toggleCatalogSource(sourceID string, enabled bool, autoSync bool) {
	if a.catalogSvc == nil {
		return
	}
	a.runAsync(func() {
		_, err := a.catalogSvc.SetSourceEnabled(sourceID, enabled)
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			if err != nil {
				a.logAndToastError(a.tr().Error, err)
				return
			}
			a.catalogSources = sources
			a.setCatalogItems(items)
			a.bumpCatalog()
			if enabled && autoSync {
				a.syncCatalogSource(sourceID)
			}
		})
	})
}

func (a *App) openCatalogImportPicker() {
	tr := a.tr()
	a.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  tr.CatalogImportFile,
			Filters: []mygo.FileFilter{
				{
					Name:       "Software Catalog / Manifest / Bundle (*.cdpkg.json, *.cdbundle.json, *.json, *.sps, *.zip)",
					Extensions: []string{"json", "sps", "zip"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		det := catalog.DetectLocalFile(paths[0])
		a.update(func() {
			a.applyDetectedCatalogFile(det)
		})
	})
}

// applyDetectedCatalogFile 在主线程处理已完成的本地清单/软件库包识别结果；若非软件库文件返回 false。
func (a *App) applyDetectedCatalogFile(det catalog.DetectedResult) bool {
	if det.Kind == catalog.DetectedNone {
		return false
	}
	if det.Err != nil {
		a.showInfo(a.tr().Error, det.Err.Error())
		return true
	}
	if det.IsPackage() && det.Package != nil {
		a.openCatalogPackageDetail("", det.SourceKind, *det.Package, nil)
		return true
	}
	if det.IsBundle() && det.Bundle != nil {
		cp := *det.Bundle
		a.catalogBundlePending = &cp
		a.catalogBundlePendingLabel = det.Label
		a.catalogBundleBusy = false
		a.catalogBundleModalOpen.Set(true)
		a.bumpModal()
		return true
	}
	if det.IsCatalogSource() {
		cp := det
		a.catalogDropDetected = &cp
		a.catalogDropSourceModalOpen.Set(true)
		a.bumpModal()
		return true
	}
	return false
}

func scoreCatalogSearchEntry(se catalogSearchEntry, fullQuery string, tokens []string) (bool, int) {
	if len(tokens) == 0 {
		return true, 0
	}
	totalScore := 0
	if se.id == fullQuery || se.name == fullQuery {
		totalScore += 200
	} else if strings.HasPrefix(se.id, fullQuery) || strings.HasPrefix(se.name, fullQuery) {
		totalScore += 120
	}

	for _, tok := range tokens {
		tokScore := 0
		switch {
		case se.id == tok || se.name == tok:
			tokScore = 100
		case strings.HasPrefix(se.id, tok) || strings.HasPrefix(se.name, tok):
			tokScore = 70
		case strings.Contains(se.id, tok) || strings.Contains(se.name, tok):
			tokScore = 50
		case pinyin.MatchInitials(se.name, tok):
			tokScore = 45
		default:
			for _, tag := range se.tags {
				if tag == tok {
					tokScore = 40
					break
				}
				if strings.Contains(tag, tok) && tokScore < 30 {
					tokScore = 30
				} else if pinyin.MatchInitials(tag, tok) && tokScore < 28 {
					tokScore = 28
				}
			}
			if tokScore == 0 {
				for _, cat := range se.categories {
					if cat == tok {
						tokScore = 35
						break
					}
					if strings.Contains(cat, tok) && tokScore < 25 {
						tokScore = 25
					} else if pinyin.MatchInitials(cat, tok) && tokScore < 22 {
						tokScore = 22
					}
				}
			}
			if tokScore == 0 {
				if strings.Contains(se.summary, tok) {
					tokScore = 15
				} else if pinyin.MatchInitials(se.summary, tok) {
					tokScore = 12
				}
			}
		}
		if tokScore == 0 {
			return false, 0
		}
		totalScore += tokScore
	}
	return true, totalScore
}

func compatStatusRank(status string) int {
	switch status {
	case "", catalog.CompatStatusFull:
		return 0
	case catalog.CompatStatusPartial:
		return 1
	default:
		return 2
	}
}

func (a *App) availableCatalogCategories() []string {
	seen := make(map[string]string)
	for _, it := range a.catalogItems {
		if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
			continue
		}
		for _, rawCat := range it.Entry.Categories {
			cat := strings.TrimSpace(rawCat)
			if cat == "" {
				continue
			}
			low := strings.ToLower(cat)
			if _, exists := seen[low]; !exists {
				seen[low] = cat
			}
		}
	}
	out := make([]string, 0, len(seen))
	for _, cat := range seen {
		out = append(out, cat)
	}
	slices.SortFunc(out, func(x, y string) int {
		return strings.Compare(strings.ToLower(x), strings.ToLower(y))
	})
	return out
}

func (a *App) filteredCatalogItems(query string) []catalog.CatalogListItem {
	q := strings.ToLower(strings.TrimSpace(query))
	tokens := strings.Fields(q)
	catFilter := strings.ToLower(strings.TrimSpace(a.catalogCategoryFilter))
	hasIdx := len(a.catalogSearchIndex) == len(a.catalogItems)

	type scoredItem struct {
		item  catalog.CatalogListItem
		score int
	}
	scored := make([]scoredItem, 0, len(a.catalogItems))

	for i, it := range a.catalogItems {
		if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
			continue
		}
		if catFilter != "" {
			catHit := false
			for _, c := range it.Entry.Categories {
				if strings.ToLower(strings.TrimSpace(c)) == catFilter {
					catHit = true
					break
				}
			}
			if !catHit {
				continue
			}
		}
		switch a.catalogFilter {
		case catalogFilterInstalled:
			if it.Installed == nil {
				continue
			}
		case catalogFilterUpdates:
			if !it.UpdateAvailable {
				continue
			}
		case catalogFilterPortable:
			if it.Entry.CompatStatus != "" && it.Entry.CompatStatus != catalog.CompatStatusFull {
				continue
			}
		}
		score := 0
		if len(tokens) > 0 {
			var se catalogSearchEntry
			if hasIdx {
				se = a.catalogSearchIndex[i]
			} else {
				tags := make([]string, len(it.Entry.Tags))
				for j, t := range it.Entry.Tags {
					tags[j] = strings.ToLower(t)
				}
				cats := make([]string, len(it.Entry.Categories))
				for j, c := range it.Entry.Categories {
					cats[j] = strings.ToLower(c)
				}
				se = catalogSearchEntry{
					name:       strings.ToLower(it.Entry.Name),
					id:         strings.ToLower(it.Entry.ID),
					summary:    strings.ToLower(it.Entry.Summary),
					tags:       tags,
					categories: cats,
				}
			}
			ok, sc := scoreCatalogSearchEntry(se, q, tokens)
			if !ok {
				continue
			}
			score = sc
		}
		scored = append(scored, scoredItem{item: it, score: score})
	}

	sortMode := a.catalogSort
	if sortMode == "" {
		sortMode = catalogSortDefault
	}
	if len(tokens) > 0 || sortMode != catalogSortDefault {
		slices.SortFunc(scored, func(x, y scoredItem) int {
			if len(tokens) > 0 && x.score != y.score {
				return y.score - x.score
			}
			aIt, bIt := x.item, y.item
			switch sortMode {
			case catalogSortName:
				if c := strings.Compare(strings.ToLower(aIt.Entry.Name), strings.ToLower(bIt.Entry.Name)); c != 0 {
					return c
				}
			case catalogSortInstalled:
				if aIt.UpdateAvailable != bIt.UpdateAvailable {
					if aIt.UpdateAvailable {
						return -1
					}
					return 1
				}
				aInst := aIt.Installed != nil
				bInst := bIt.Installed != nil
				if aInst != bInst {
					if aInst {
						return -1
					}
					return 1
				}
			case catalogSortCompat:
				ra, rb := compatStatusRank(aIt.Entry.CompatStatus), compatStatusRank(bIt.Entry.CompatStatus)
				if ra != rb {
					return ra - rb
				}
			default:
				if aIt.UpdateAvailable != bIt.UpdateAvailable {
					if aIt.UpdateAvailable {
						return -1
					}
					return 1
				}
			}
			if c := strings.Compare(strings.ToLower(aIt.Entry.Name), strings.ToLower(bIt.Entry.Name)); c != 0 {
				return c
			}
			return strings.Compare(aIt.SourceID, bIt.SourceID)
		})
	}

	out := make([]catalog.CatalogListItem, len(scored))
	for i, si := range scored {
		out[i] = si.item
	}
	return out
}

func (a *App) catalogView() {
	p := palette()
	tr := a.tr()

	ui.Column().Key("page-catalog").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 20), s.Gap(12)).
		OnFileDrop(func(files []string) {
			a.handleDroppedPaths(files)
		}).
		Children(func() {
			// 顶部标题与操作栏
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(2)).Children(func() {
					ui.Text(tr.CatalogTitle).Style(s.FontSize(20), s.FontWeight(s.Bold))
					ui.Text(tr.CatalogSubtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				ui.Button(tr.CatalogImportFile).Key("cat-import-btn").OnClick(func() {
					a.openCatalogImportPicker()
				})
				ui.Button(tr.CatalogBundleBtn).Key("cat-bundle-btn").OnClick(func() {
					a.catalogBundlePending = nil
					a.catalogBundlePendingLabel = ""
					a.catalogBundleBusy = false
					a.catalogBundleModalOpen.Set(true)
					a.bumpModal()
				})
				ui.Button(tr.CatalogManageSources).Key("cat-sources-btn").OnClick(func() {
					a.catalogSourcesModalOpen.Set(true)
					a.bumpModal()
				})
				ui.Dynamic(func() {
					_ = a.catalogRev.Get()
					if a.catalogSyncing {
						ui.Button(tr.CatalogCancelSyncBtn).Key("cat-sync-cancel-btn").
							OnClick(func() {
								a.cancelCatalogSync()
							})
						return
					}
					ui.PrimaryButton(tr.CatalogSyncBtn).Key("cat-sync-btn").
						Disabled(!a.hasEnabledCatalogSources()).
						OnClick(func() {
							a.syncAllCatalogSources()
						})
				})
			})

			// 搜索与筛选栏
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				var sfEl ui.Element
				ui.SearchField(a.catalogSearch).
					Placeholder(tr.CatalogSearchPlaceholder).
					Key("cat-search").
					Label(tr.CatalogSearchPlaceholder).
					Style(s.Grow(1)).Ref(&sfEl)
				ui.Watch(a.catalogFocusSearchSeq.Get, func(v, _ uint64) {
					if v > 0 {
						sfEl.Focus()
					}
				})
				ui.Watch(a.catalogSearch.Get, func(raw, _ string) {
					if a.catalogSearchTimer != nil {
						a.catalogSearchTimer.Stop()
						a.catalogSearchTimer = nil
					}
					if strings.TrimSpace(raw) == "" {
						a.catalogAppliedQuery.Set("")
						return
					}
					val := raw
					a.catalogSearchTimer = time.AfterFunc(catalogSearchDebounce, func() {
						a.update(func() {
							if a.catalogSearch.Peek() == val {
								a.catalogAppliedQuery.Set(val)
							}
						})
					})
				})
			})

			// 同步进度条（刷新索引期间显示实时源名与下载字节）
			ui.Dynamic(func() {
				_ = a.catalogRev.Get()
				if !a.catalogSyncing {
					return
				}
				ui.Row().Key("cat-sync-banner").Style(
					s.Width(s.Fill), s.Padding(8, 12), s.Radius(8),
					s.Background(p.subtleBg), s.BorderWidth(1), s.BorderColor(p.cardBorder),
					s.Gap(8), s.Align(s.Center),
				).Children(func() {
					ui.Spinner().Style(s.Width(14), s.Height(14))
					ui.Text(func() string {
						if txt := a.catalogSyncStatus.Get(); txt != "" {
							return txt
						}
						return tr.CatalogSyncing
					}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})

			// 源筛选 + 分类筛选 + 排序 + 状态筛选胶囊
			ui.Dynamic(func() {
				_ = a.catalogRev.Get()
				var installedCnt, portableCnt int
				for _, it := range a.catalogItems {
					if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
						continue
					}
					if it.Installed != nil {
						installedCnt++
					}
					if it.Entry.CompatStatus == "" || it.Entry.CompatStatus == catalog.CompatStatusFull {
						portableCnt++
					}
				}
				updatesCnt := len(dedupeUpdatableCatalogItems(a.catalogItems, a.catalogSourceFilter))
				allCnt := 0
				for _, it := range a.catalogItems {
					if a.catalogSourceFilter == "" || it.SourceID == a.catalogSourceFilter {
						allCnt++
					}
				}

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					filterChip("cat-filter-all", tr.CatalogFilterAll, allCnt, a.catalogFilter == catalogFilterAll).OnClick(func() {
						a.catalogFilter = catalogFilterAll
						a.bumpCatalog()
					})
					filterChip("cat-filter-installed", tr.CatalogFilterInstalled, installedCnt, a.catalogFilter == catalogFilterInstalled).OnClick(func() {
						a.catalogFilter = catalogFilterInstalled
						a.bumpCatalog()
					})
					filterChip("cat-filter-updates", tr.CatalogFilterUpdates, updatesCnt, a.catalogFilter == catalogFilterUpdates).OnClick(func() {
						a.catalogFilter = catalogFilterUpdates
						a.bumpCatalog()
					})
					filterChip("cat-filter-portable", tr.CatalogFilterPortable, portableCnt, a.catalogFilter == catalogFilterPortable).OnClick(func() {
						a.catalogFilter = catalogFilterPortable
						a.bumpCatalog()
					})

					if updatesCnt > 0 {
						ui.Button(i18n.Fmt(tr.CatalogUpdateAllFmt, updatesCnt)).Key("cat-update-all-btn").OnClick(func() {
							a.enqueueCatalogUpdates()
						})
					}
					if installedCnt > 0 || len(a.managed) > 0 {
						chkLabel := tr.CatalogCheckStandaloneBtn
						if a.catalogStandaloneChecking {
							chkLabel = tr.CatalogCheckingStandalone
						}
						ui.Button(chkLabel).Key("cat-check-standalone-btn").
							Disabled(a.catalogStandaloneChecking).
							OnClick(func() {
								a.checkStandaloneCatalogUpdates()
							})
					}

					ui.Spacer()

					// 分类筛选下拉（当前启用源存在分类时显示）
					categories := a.availableCatalogCategories()
					if a.catalogCategoryFilter != "" && !slices.ContainsFunc(categories, func(c string) bool {
						return strings.EqualFold(c, a.catalogCategoryFilter)
					}) {
						a.catalogCategoryFilter = ""
					}
					if len(categories) > 0 {
						catLabels := make([]string, 0, len(categories)+1)
						catValues := make([]string, 0, len(categories)+1)
						catLabels = append(catLabels, tr.CatalogCategoryAll)
						catValues = append(catValues, "")
						curCatLabel := tr.CatalogCategoryAll
						for _, cat := range categories {
							catLabels = append(catLabels, cat)
							catValues = append(catValues, cat)
							if strings.EqualFold(cat, a.catalogCategoryFilter) {
								curCatLabel = cat
							}
						}
						catSelSig := ui.NewSignal(curCatLabel)
						ui.Select(catSelSig, catLabels).Key("cat-category-sel").Style(s.Width(145)).OnChange(func() {
							chosen := catSelSig.Peek()
							if idx := slices.Index(catLabels, chosen); idx >= 0 {
								a.catalogCategoryFilter = catValues[idx]
								a.bumpCatalog()
							}
						})
					}

					// 排序方式下拉
					sortLabels := []string{tr.CatalogSortDefault, tr.CatalogSortName, tr.CatalogSortInstalled, tr.CatalogSortCompat}
					sortValues := []catalogSortMode{catalogSortDefault, catalogSortName, catalogSortInstalled, catalogSortCompat}
					curSortLabel := sortLabels[0]
					for i, v := range sortValues {
						if v == a.catalogSort {
							curSortLabel = sortLabels[i]
							break
						}
					}
					sortSelSig := ui.NewSignal(curSortLabel)
					ui.Select(sortSelSig, sortLabels).Key("cat-sort-sel").Style(s.Width(135)).OnChange(func() {
						chosen := sortSelSig.Peek()
						if idx := slices.Index(sortLabels, chosen); idx >= 0 {
							a.catalogSort = sortValues[idx]
							a.bumpCatalog()
						}
					})

					// 源切换下拉（有多个启用源时显示；同名源追加 ID 消歧）
					var enabledSources []catalog.SourceConfig
					nameCounts := make(map[string]int, len(a.catalogSources))
					filterStillEnabled := a.catalogSourceFilter == ""
					for _, src := range a.catalogSources {
						if src.Enabled {
							enabledSources = append(enabledSources, src)
							nameCounts[src.Name]++
							if src.ID == a.catalogSourceFilter {
								filterStillEnabled = true
							}
						}
					}
					if !filterStillEnabled {
						a.catalogSourceFilter = ""
					}
					if len(enabledSources) > 1 {
						labels := make([]string, 0, len(enabledSources)+1)
						ids := make([]string, 0, len(enabledSources)+1)
						labels = append(labels, tr.CatalogSourceAll)
						ids = append(ids, "")
						curLabel := tr.CatalogSourceAll
						for _, src := range enabledSources {
							label := src.Name
							if nameCounts[src.Name] > 1 {
								label = fmt.Sprintf("%s (%s)", src.Name, src.ID)
							}
							labels = append(labels, label)
							ids = append(ids, src.ID)
							if src.ID == a.catalogSourceFilter {
								curLabel = label
							}
						}
						selSig := ui.NewSignal(curLabel)
						ui.Select(selSig, labels).Key("cat-source-sel").Style(s.Width(180)).OnChange(func() {
							chosen := selSig.Peek()
							if idx := slices.Index(labels, chosen); idx >= 0 {
								a.catalogSourceFilter = ids[idx]
								a.bumpCatalog()
							}
						})
					}
				})
			})

			// 后台下载/安装队列状态条
			a.catalogQueueBannerView()

			// 主列表区（复用 MyGo 虚拟滚动 ui.List，支持数千条目流畅渲染）
			ui.Dynamic(func() {
				_ = a.catalogRev.Get()
				query := a.catalogAppliedQuery.Get()

				if !a.hasEnabledCatalogSources() && len(a.catalogItems) == 0 {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(36, 24), s.Gap(12),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(p.card), s.Radius(12),
						s.BorderWidth(1), s.BorderColor(p.cardBorder),
					).Children(func() {
						ui.Icon(iconPackage).Style(s.FontSize(36), s.TextColor(s.Palette.Accent))
						ui.Text(tr.CatalogEmptyTitle).Style(s.FontSize(16), s.FontWeight(s.Bold))
						ui.Text(tr.CatalogEmptyDesc).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
						ui.Row().Style(s.Gap(10), s.Padding(6, 0, 0, 0)).Children(func() {
							ui.PrimaryButton(tr.CatalogEnableScoopMain).Key("cat-empty-enable-scoop").OnClick(func() {
								a.toggleCatalogSource(catalog.PresetScoopMainID, true, true)
							})
							ui.Button(tr.CatalogManageSources).Key("cat-empty-sources").OnClick(func() {
								a.catalogSourcesModalOpen.Set(true)
								a.bumpModal()
							})
							ui.Button(tr.CatalogImportFile).Key("cat-empty-import").OnClick(func() {
								a.openCatalogImportPicker()
							})
						})
					})
					return
				}

				if len(a.filteredCatalogItems(query)) == 0 {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(32, 20), s.Gap(8),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text(tr.CatalogNoMatch).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
					})
					return
				}

				list := ui.List(func() []catalog.CatalogListItem {
					_ = a.catalogRev.Get()
					return a.filteredCatalogItems(a.catalogAppliedQuery.Get())
				}, func(it catalog.CatalogListItem) string {
					return it.SourceID + "/" + it.Entry.ID
				}, func(it catalog.CatalogListItem, _ ui.ListRow) {
					a.catalogItemRowView(it)
				})
				list.EstimatedRowHeight(66).
					Overscan(5).
					RowStyle(s.Of(s.Padding(0, 4, 8, 0), s.Background(s.Transparent))).
					Style(s.Grow(1), s.MinHeight(0)).
					Key("cat-scroll").
					TrackScroll(a.catalogScrollState)
			})
		})
}

func (a *App) catalogItemRowView(it catalog.CatalogListItem) {
	p := palette()
	tr := a.tr()
	itemKey := strings.ToLower(it.SourceID + "/" + it.Entry.ID)

	ui.Row().Key("cat-row-"+it.SourceID+"-"+it.Entry.ID).
		Style(
			s.Width(s.Fill), s.Padding(10, 14), s.Radius(10), s.Gap(12), s.Align(s.Center),
			s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.cardBorder),
			s.Hover(s.Background(p.cardHover)),
		).
		Children(func() {
			// 左侧点击区：打开软件包详情弹窗
			ui.Column().Key("cat-row-open-"+it.SourceID+"-"+it.Entry.ID).
				Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Cursor(s.CursorPointer)).
				OnClick(func() {
					a.openCatalogItemDetail(it)
				}).
				Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text(it.Entry.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true))
						if it.Entry.Version != "" {
							versionPillBadge("v"+it.Entry.Version, it.Entry.Version)
						}
						pillBadge(it.SourceName, p.subtleBg, s.Palette.TextMuted)
						if len(it.Entry.Categories) > 0 && strings.TrimSpace(it.Entry.Categories[0]) != "" {
							pillBadge(strings.TrimSpace(it.Entry.Categories[0]), p.subtleBg, s.Palette.TextMuted)
						}
						switch it.Entry.CompatStatus {
						case catalog.CompatStatusPartial:
							pillBadge(tr.CatalogBadgePartial, p.warningTint, s.Palette.Warning)
						case catalog.CompatStatusUnsupported:
							pillBadge(tr.CatalogBadgeUnsupported, p.dangerTint, s.Palette.Danger)
						}
						if it.UpdateAvailable {
							pillBadge(i18n.Fmt(tr.CatalogBadgeUpdateFmt, it.InstalledVersion, it.Entry.Version), p.accentTint, s.Palette.Accent)
						} else if it.Installed != nil && it.MissingVersionMeta {
							pillBadgeWithTip(tr.CatalogBadgeInstalledNoVersion, p.warningTint, s.Palette.Warning, tr.CatalogVersionUntrackedHint)
						} else if it.Installed != nil {
							pillBadge(tr.CatalogBadgeInstalled, p.successTint, s.Palette.Success)
						}
						ui.Dynamic(func() {
							_ = a.catalogQueueRev.Get()
							switch a.catalogItemQueueState(itemKey) {
							case "active":
								pillBadge(tr.CatalogBadgeInstalling, p.accentTint, s.Palette.Accent)
							case "queued":
								pillBadge(tr.CatalogBadgeQueued, p.warningTint, s.Palette.Warning)
							}
						})
					})
					summary := strings.TrimSpace(it.Entry.Summary)
					if summary == "" {
						summary = it.Entry.ID
					}
					ui.Text(summary).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})

			// 右侧行内快捷操作区
			ui.Dynamic(func() {
				_ = a.catalogQueueRev.Get()
				qState := a.catalogItemQueueState(itemKey)
				if qState != "" {
					ui.Spinner().Style(s.Width(16), s.Height(16), s.NoShrink(true))
					return
				}
				if it.Entry.CompatStatus == catalog.CompatStatusUnsupported {
					return
				}
				switch {
				case it.UpdateAvailable:
					ui.PrimaryButton(tr.CatalogRowActionUpgrade).Key("cat-row-act-" + it.SourceID + "-" + it.Entry.ID).
						Style(s.NoShrink(true)).
						OnClick(func() {
							enqueued := a.enqueueCatalogItem(catalogQueueItem{
								SourceID:      it.SourceID,
								SourceName:    it.SourceName,
								Entry:         it.Entry,
								Installed:     it.Installed,
								AllowOverride: true,
							})
							if enqueued && a.catalogQueueActive != nil && a.catalogQueueActive.key() != itemKey {
								a.toast(tr.Success, i18n.Fmt(tr.CatalogQueueEnqueuedFmt, 1))
							}
						})
				case it.Installed != nil && it.Installed.InstallExists && it.Installed.ExecutablePath != "":
					swCopy := *it.Installed
					ui.Button(tr.CatalogRowActionLaunch).Key("cat-row-act-" + it.SourceID + "-" + it.Entry.ID).
						Style(s.NoShrink(true)).
						OnClick(func() {
							a.launchSoftware(swCopy, "")
						})
				default:
					ui.Button(tr.CatalogRowActionInstall).Key("cat-row-act-" + it.SourceID + "-" + it.Entry.ID).
						Style(s.NoShrink(true)).
						OnClick(func() {
							enqueued := a.enqueueCatalogItem(catalogQueueItem{
								SourceID:      it.SourceID,
								SourceName:    it.SourceName,
								Entry:         it.Entry,
								Installed:     it.Installed,
								AllowOverride: it.Installed != nil,
							})
							if enqueued && a.catalogQueueActive != nil && a.catalogQueueActive.key() != itemKey {
								a.toast(tr.Success, i18n.Fmt(tr.CatalogQueueEnqueuedFmt, 1))
							}
						})
				}
			})
		})
}
