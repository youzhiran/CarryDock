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

const (
	catalogSearchDebounce        = 120 * time.Millisecond
	catalogCategoryUncategorized = "__uncategorized__"
	catalogCategoryRailMinWidth  = 680 // 内容区宽度达到此阈值时在左侧展示独立分类导航栏
)

type catalogCategoryOption struct {
	key   string
	label string
	count int
}

// catalogCategoryDisplayName 将内置标准分类标识映射为当前界面语言名称；其他自定义分类原样返回。
func catalogCategoryDisplayName(raw string, tr i18n.Strings) string {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case strings.ToLower(catalog.CategoryDevelopment):
		return tr.CatalogCategoryDevelopment
	case strings.ToLower(catalog.CategoryCLI):
		return tr.CatalogCategoryCLI
	case strings.ToLower(catalog.CategoryNetwork):
		return tr.CatalogCategoryNetwork
	case strings.ToLower(catalog.CategoryMedia):
		return tr.CatalogCategoryMedia
	case strings.ToLower(catalog.CategorySystem):
		return tr.CatalogCategorySystem
	case strings.ToLower(catalog.CategoryUtility):
		return tr.CatalogCategoryUtility
	case strings.ToLower(catalog.CategoryArchive):
		return tr.CatalogCategoryArchive
	case strings.ToLower(catalog.CategoryEditor):
		return tr.CatalogCategoryEditor
	case strings.ToLower(catalog.CategorySecurity):
		return tr.CatalogCategorySecurity
	case strings.ToLower(catalog.CategoryGame):
		return tr.CatalogCategoryGame
	default:
		return trimmed
	}
}

type catalogSearchEntry struct {
	name       string
	id         string
	summary    string
	tags       []string
	categories []string
}

func (a *App) setCatalogItems(items []catalog.CatalogListItem) {
	a.catalogItems = items
	zhTR := i18n.For(i18n.LangZhCN)
	enTR := i18n.For(i18n.LangEnUS)
	idx := make([]catalogSearchEntry, len(items))
	for i, it := range items {
		tags := make([]string, len(it.Entry.Tags))
		for j, t := range it.Entry.Tags {
			tags[j] = strings.ToLower(t)
		}
		cats := make([]string, 0, len(it.Entry.Categories)*3)
		for _, c := range it.Entry.Categories {
			for _, v := range []string{
				strings.TrimSpace(c),
				catalogCategoryDisplayName(c, zhTR),
				catalogCategoryDisplayName(c, enTR),
			} {
				low := strings.ToLower(strings.TrimSpace(v))
				if low != "" && !slices.Contains(cats, low) {
					cats = append(cats, low)
				}
			}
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

func (a *App) availableCatalogCategories() []catalogCategoryOption {
	tr := a.tr()
	type catBucket struct {
		key   string
		label string
		count int
	}
	buckets := make(map[string]*catBucket)
	uncategorizedCount := 0
	for _, it := range a.catalogItems {
		if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
			continue
		}
		itemCats := make(map[string]struct{}, len(it.Entry.Categories))
		for _, rawCat := range it.Entry.Categories {
			cat := strings.TrimSpace(rawCat)
			if cat == "" {
				continue
			}
			low := strings.ToLower(cat)
			if _, dup := itemCats[low]; dup {
				continue
			}
			itemCats[low] = struct{}{}
			if b, exists := buckets[low]; exists {
				b.count++
			} else {
				buckets[low] = &catBucket{
					key:   cat,
					label: catalogCategoryDisplayName(cat, tr),
					count: 1,
				}
			}
		}
		if len(itemCats) == 0 {
			uncategorizedCount++
		}
	}
	if len(buckets) == 0 {
		return nil
	}
	out := make([]catalogCategoryOption, 0, len(buckets)+1)
	for _, b := range buckets {
		out = append(out, catalogCategoryOption{
			key:   b.key,
			label: b.label,
			count: b.count,
		})
	}
	slices.SortFunc(out, func(x, y catalogCategoryOption) int {
		if x.count != y.count {
			return y.count - x.count
		}
		return strings.Compare(strings.ToLower(x.label), strings.ToLower(y.label))
	})
	if uncategorizedCount > 0 {
		out = append(out, catalogCategoryOption{
			key:   catalogCategoryUncategorized,
			label: tr.CatalogCategoryUncategorized,
			count: uncategorizedCount,
		})
	}
	return out
}

func (a *App) filteredCatalogItems(query string) []catalog.CatalogListItem {
	q := strings.ToLower(strings.TrimSpace(query))
	tokens := strings.Fields(q)
	catFilter := strings.ToLower(strings.TrimSpace(a.catalogCategoryFilter))
	hasIdx := len(a.catalogSearchIndex) == len(a.catalogItems)
	tr := a.tr()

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
			if catFilter == catalogCategoryUncategorized {
				hasCat := false
				for _, c := range it.Entry.Categories {
					if strings.TrimSpace(c) != "" {
						hasCat = true
						break
					}
				}
				if hasCat {
					continue
				}
			} else {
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
				cats := make([]string, 0, len(it.Entry.Categories)*2)
				for _, c := range it.Entry.Categories {
					if low := strings.ToLower(strings.TrimSpace(c)); low != "" {
						cats = append(cats, low)
					}
					if disp := strings.ToLower(catalogCategoryDisplayName(c, tr)); disp != "" {
						cats = append(cats, disp)
					}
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
			case catalogSortSizeDesc:
				aHas, bHas := aIt.Size > 0, bIt.Size > 0
				if aHas != bHas {
					if aHas {
						return -1
					}
					return 1
				}
				if aHas && aIt.Size != bIt.Size {
					if aIt.Size > bIt.Size {
						return -1
					}
					return 1
				}
			case catalogSortSizeAsc:
				aHas, bHas := aIt.Size > 0, bIt.Size > 0
				if aHas != bHas {
					if aHas {
						return -1
					}
					return 1
				}
				if aHas && aIt.Size != bIt.Size {
					if aIt.Size < bIt.Size {
						return -1
					}
					return 1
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

func (a *App) catalogAvailWidth(sizeR ui.Reader[ui.Size]) float32 {
	sidebarOpen := a.sidebarOpen.Get()
	winW := sizeR.Get().Width
	sideW := float32(204)
	if !sidebarOpen {
		sideW = 56
	}
	availW := winW - sideW - 49
	if availW <= 0 {
		availW = 760
	}
	return availW
}

func (a *App) resetCatalogFilters() {
	a.catalogSearch.Set("")
	a.catalogAppliedQuery.Set("")
	a.catalogFilter = catalogFilterAll
	a.catalogCategoryFilter = ""
	a.catalogSourceFilter = ""
	if a.catalogScrollState != nil {
		a.catalogScrollState.ScrollTo(0, 0)
	}
	a.bumpCatalog()
}

func (a *App) resetCatalogScroll() {
	if a.catalogScrollState != nil {
		a.catalogScrollState.ScrollTo(0, 0)
	}
}

// catalogCompactActionButton 渲染与状态筛选胶囊等高（28px）的轻量操作胶囊按钮。
func catalogCompactActionButton(key string, ico *ui.SVG, label string, accent, loading, disabled bool, onClick func()) ui.Element {
	p := palette()
	var stateAttr s.Attr
	fgColor := s.Palette.TextMuted
	hoverFg := s.Palette.Text
	if disabled {
		stateAttr = s.Of(
			s.Background(p.subtleBg),
			s.BorderWidth(1),
			s.BorderColor(p.cardBorder),
		)
	} else if accent {
		fgColor = s.Palette.Accent
		hoverFg = s.Palette.Accent
		stateAttr = s.Of(
			s.Background(p.accentTint),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Accent.Alpha(0.38)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.22))),
		)
	} else {
		stateAttr = s.Of(
			s.Background(p.card),
			s.BorderWidth(1),
			s.BorderColor(p.cardBorder),
			s.Hover(s.Of(s.Background(s.Palette.SurfaceHover), s.BorderColor(p.borderStrong))),
		)
	}
	btn := ui.ButtonBase().Key(key).Group().
		Style(
			s.Height(28), s.Padding(0, 10), s.Radius(999),
			s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer), stateAttr,
		).
		Disabled(disabled).
		Label(label)
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		if loading {
			ui.Spinner().Style(s.Width(12), s.Height(12))
		} else if ico != nil {
			ui.Icon(ico).Style(s.FontSize(13), s.TextColor(fgColor), s.GroupHover(s.TextColor(hoverFg)))
		}
		if accent {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fgColor), s.SingleLine(true))
		} else {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(fgColor), s.GroupHover(s.TextColor(hoverFg)), s.SingleLine(true))
		}
	})
	return btn
}

// catalogCategoryRailItem 渲染左侧分类导航栏中的单个分类条目。
func catalogCategoryRailItem(key, label string, count int, active bool) ui.Element {
	p := palette()
	var stateAttr s.Attr
	if active {
		stateAttr = s.Background(p.accentTint)
	} else {
		stateAttr = s.Hover(s.Background(s.Palette.SurfaceHover))
	}
	btn := ui.ButtonBase().Key(key).Group().
		Style(
			s.Width(s.Fill), s.Height(30), s.Padding(0, 10), s.Radius(7),
			s.Align(s.Center), s.Justify(s.Start), s.Gap(6),
			s.Cursor(s.CursorPointer), stateAttr,
		).
		Label(label)
	btn.Children(func() {
		if active {
			ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			ui.Text(fmt.Sprintf("%d", count)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.NoShrink(true), s.SingleLine(true))
		} else {
			ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.GroupHover(s.TextColor(s.Palette.Text)), s.SingleLine(true))
			ui.Text(fmt.Sprintf("%d", count)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted.Alpha(0.75)), s.NoShrink(true), s.SingleLine(true))
		}
	})
	if active {
		btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			barH := float32(14)
			painter.Fill(ui.Rect{
				X: r.X + 2,
				Y: r.Y + (r.H-barH)/2,
				W: 3,
				H: barH,
			}, s.Palette.Accent, 1.5)
		})
	}
	return btn
}

func (a *App) catalogHeaderBar(sizeR ui.Reader[ui.Size]) {
	p := palette()
	tr := a.tr()

	ui.Dynamic(func() {
		_ = a.catalogRev.Get()
		availW := a.catalogAvailWidth(sizeR)

		var installedCnt int
		for _, it := range a.catalogItems {
			if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
				continue
			}
			if it.Installed != nil {
				installedCnt++
			}
		}

		openBundle := func() {
			a.catalogBundlePending = nil
			a.catalogBundlePendingLabel = ""
			a.catalogBundleBusy = false
			a.catalogBundleModalOpen.Set(true)
			a.bumpModal()
		}
		openSources := func() {
			a.catalogSourcesModalOpen.Set(true)
			a.bumpModal()
		}

		ui.Row().Key("cat-header-bar").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(tr.CatalogTitle).Style(s.FontSize(22), s.FontWeight(s.Bold), s.SingleLine(true))
			if len(a.catalogItems) > 0 {
				ui.Badge(fmt.Sprintf("%d", len(a.catalogItems))).Style(s.Background(p.subtleBg), s.TextColor(s.Palette.Text))
			}
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center)).
				Tooltip(tr.CatalogSubtitle).
				Children(func() {
					ui.Icon(iconInfo).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted.Alpha(0.75)))
				})

			ui.Spacer()

			// 估算标题区与主操作按钮宽度，动态计算可内联展示的图标按钮预算（与主页 homeHeaderBar 一致）
			titleW := ui.ShapeText(tr.CatalogTitle, s.Of(s.FontSize(22), s.FontWeight(700)), 0).Width
			if titleW <= 0 {
				titleW = float32(len([]rune(tr.CatalogTitle))) * 22
			}
			leftW := titleW + 8 + 22
			if len(a.catalogItems) > 0 {
				leftW += 8 + 46
			}
			primaryLabel := tr.CatalogSyncBtn
			if a.catalogSyncing {
				primaryLabel = tr.CatalogCancelSyncBtn
			}
			primaryTextW := ui.ShapeText(primaryLabel, s.FontSize(13), 0).Width
			if primaryTextW <= 0 {
				primaryTextW = float32(len([]rune(primaryLabel))) * 13
			}
			primaryBtnW := 10 + 14 + 6 + primaryTextW + 28
			const minSpacerW = float32(16)
			toolbarBudget := availW - leftW - minSpacerW - primaryBtnW

			type toolbarItem struct {
				width      float32
				render     func()
				renderMenu func(m *ui.Menu)
			}

			var items []toolbarItem

			// 1. 导入清单
			items = append(items, toolbarItem{
				width: 38,
				render: func() {
					iconButton("cat-import-btn", iconUpload, tr.CatalogImportFile, false, false, nil).OnClick(func() {
						a.openCatalogImportPicker()
					})
				},
				renderMenu: func(m *ui.Menu) {
					m.Item(tr.CatalogImportFile).Icon(menuIconUpload).OnClick(func() {
						a.openCatalogImportPicker()
					})
				},
			})

			// 2. 装机清单
			items = append(items, toolbarItem{
				width: 38,
				render: func() {
					iconButton("cat-bundle-btn", iconPackage, tr.CatalogBundleBtn, false, false, nil).OnClick(openBundle)
				},
				renderMenu: func(m *ui.Menu) {
					m.Item(tr.CatalogBundleBtn).Icon(menuIconPackage).OnClick(openBundle)
				},
			})

			// 3. 探测单包更新（有已安装或已托管软件时可用）
			if installedCnt > 0 || len(a.managed) > 0 {
				checking := a.catalogStandaloneChecking
				chkTip := tr.CatalogCheckStandaloneBtn
				if checking {
					chkTip = tr.CatalogCheckingStandalone
				}
				items = append(items, toolbarItem{
					width: 38,
					render: func() {
						if checking {
							ui.ButtonBase().Key("cat-check-standalone-btn").
								Style(s.Width(30), s.Height(30), s.Radius(6), s.Align(s.Center), s.Justify(s.Center)).
								Disabled(true).Label(chkTip).Tooltip(chkTip).
								Children(func() {
									ui.Spinner().Style(s.Width(14), s.Height(14))
								})
							return
						}
						iconButton("cat-check-standalone-btn", iconSearch, chkTip, false, false, nil).OnClick(func() {
							a.checkStandaloneCatalogUpdates()
						})
					},
					renderMenu: func(m *ui.Menu) {
						m.Item(chkTip).Icon(menuIconSearch).Disabled(checking).OnClick(func() {
							a.checkStandaloneCatalogUpdates()
						})
					},
				})
			}

			// 4. 管理软件库源
			items = append(items, toolbarItem{
				width: 38,
				render: func() {
					iconButton("cat-sources-btn", iconSliders, tr.CatalogManageSources, false, false, nil).OnClick(openSources)
				},
				renderMenu: func(m *ui.Menu) {
					m.Item(tr.CatalogManageSources).Icon(menuIconSliders).OnClick(openSources)
				},
			})

			var totalW float32
			for _, it := range items {
				totalW += it.width
			}

			visibleCount := len(items)
			if totalW > toolbarBudget {
				const moreBtnW = float32(38)
				budget := toolbarBudget - moreBtnW
				var used float32
				visibleCount = 0
				for _, it := range items {
					if used+it.width <= budget {
						used += it.width
						visibleCount++
					} else {
						break
					}
				}
			}

			overflowItems := items[visibleCount:]
			hasMoreBtn := len(overflowItems) > 0
			for i := 0; i < visibleCount; i++ {
				items[i].render()
			}

			if hasMoreBtn {
				moreBtn := iconButton("cat-more-btn", iconMore, tr.HomeMoreActions, false, false, nil)
				moreBtn.PopoverMenuButton(func(m *ui.Menu) {
					for _, ov := range overflowItems {
						ov.renderMenu(m)
					}
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Side: ui.SideBottom, Align: s.End},
				})
			}

			if a.catalogSyncing {
				ui.Button("").Key("cat-sync-cancel-btn").Label(tr.CatalogCancelSyncBtn).Children(func() {
					ui.Icon(iconX).Style(s.FontSize(14))
					ui.Text(tr.CatalogCancelSyncBtn).Style(s.SingleLine(true))
				}).OnClick(func() {
					a.cancelCatalogSync()
				})
			} else {
				ui.PrimaryButton("").Key("cat-sync-btn").Label(tr.CatalogSyncBtn).
					Disabled(!a.hasEnabledCatalogSources()).
					Children(func() {
						ui.Icon(iconRefresh).Style(s.FontSize(14))
						ui.Text(tr.CatalogSyncBtn).Style(s.SingleLine(true))
					}).
					OnClick(func() {
						a.syncAllCatalogSources()
					})
			}
		})
	})
}

func (a *App) catalogView() {
	c := ui.Current()
	sizeR := c.Size()
	p := palette()
	tr := a.tr()

	ui.Column().Key("page-catalog").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24), s.Gap(12)).
		OnFileDrop(func(files []string) {
			a.handleDroppedPaths(files)
		}).
		Children(func() {
			// 1. 顶部标题与操作栏（与主页/归档页统一 22px 标题规范，窄窗自动收纳次要操作）
			a.catalogHeaderBar(sizeR)

			// 2. 同步进度条（刷新索引期间显示实时源名与下载字节）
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

			// 3. 后台下载/安装队列状态条
			a.catalogQueueBannerView()

			// 4. 搜索 + 源/排序/窄窗分类工具栏（与搜索框同高同行，避免下拉框孤立换行）
			ui.Show(func() bool {
				_ = a.catalogRev.Get()
				return a.hasEnabledCatalogSources() || len(a.catalogItems) > 0
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Key("cat-search-bar").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						// 搜索框独立挂载，避免筛选/刷新时失焦
						var sfEl ui.Element
						ui.SearchField(a.catalogSearch).
							Placeholder(tr.CatalogSearchPlaceholder).
							Key("cat-search").
							Label(tr.CatalogSearchPlaceholder).
							Style(s.Grow(1), s.MinWidth(200)).Ref(&sfEl)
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

						// 源切换 + 排序 + 窄窗分类下拉框
						ui.Dynamic(func() {
							_ = a.catalogRev.Get()
							availW := a.catalogAvailWidth(sizeR)
							showCategoryRail := availW >= catalogCategoryRailMinWidth

							categories := a.availableCatalogCategories()
							if a.catalogCategoryFilter != "" && !slices.ContainsFunc(categories, func(c catalogCategoryOption) bool {
								return strings.EqualFold(c.key, a.catalogCategoryFilter)
							}) {
								a.catalogCategoryFilter = ""
							}

							// 源切换（仅多启用源时显示；同名源追加 ID 消歧）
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

							ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
								// 窄窗隐藏左侧分类栏时，在工具栏提供紧凑分类下拉框
								if !showCategoryRail && len(categories) > 0 {
									catLabels := make([]string, 0, len(categories)+1)
									catValues := make([]string, 0, len(categories)+1)
									catLabels = append(catLabels, tr.CatalogCategoryAll)
									catValues = append(catValues, "")
									curCatLabel := tr.CatalogCategoryAll
									for _, cat := range categories {
										lbl := fmt.Sprintf("%s (%d)", cat.label, cat.count)
										catLabels = append(catLabels, lbl)
										catValues = append(catValues, cat.key)
										if strings.EqualFold(cat.key, a.catalogCategoryFilter) {
											curCatLabel = lbl
										}
									}
									catSelSig := ui.NewSignal(curCatLabel)
									ui.Select(catSelSig, catLabels).Key("cat-category-sel").Style(s.Width(148)).OnChange(func() {
										chosen := catSelSig.Peek()
										if idx := slices.Index(catLabels, chosen); idx >= 0 {
											a.catalogCategoryFilter = catValues[idx]
											a.resetCatalogScroll()
											a.bumpCatalog()
										}
									})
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
									ui.Select(selSig, labels).Key("cat-source-sel").Style(s.Width(160)).OnChange(func() {
										chosen := selSig.Peek()
										if idx := slices.Index(labels, chosen); idx >= 0 {
											a.catalogSourceFilter = ids[idx]
											a.resetCatalogScroll()
											a.bumpCatalog()
										}
									})
								}

								sortLabels := []string{
									tr.CatalogSortDefault,
									tr.CatalogSortName,
									tr.CatalogSortInstalled,
									tr.CatalogSortCompat,
									tr.CatalogSortSizeDesc,
									tr.CatalogSortSizeAsc,
								}
								sortValues := []catalogSortMode{
									catalogSortDefault,
									catalogSortName,
									catalogSortInstalled,
									catalogSortCompat,
									catalogSortSizeDesc,
									catalogSortSizeAsc,
								}
								curSortLabel := sortLabels[0]
								for i, v := range sortValues {
									if v == a.catalogSort {
										curSortLabel = sortLabels[i]
										break
									}
								}
								sortSelSig := ui.NewSignal(curSortLabel)
								ui.Select(sortSelSig, sortLabels).Key("cat-sort-sel").Style(s.Width(144)).OnChange(func() {
									chosen := sortSelSig.Peek()
									if idx := slices.Index(sortLabels, chosen); idx >= 0 {
										a.catalogSort = sortValues[idx]
										a.resetCatalogScroll()
										a.bumpCatalog()
									}
								})
							})
						})
					})

					// 5. 状态筛选胶囊 + 右侧等高快捷操作条（28px 统一高度）
					ui.Dynamic(func() {
						_ = a.catalogRev.Get()
						var allCnt, installedCnt, portableCnt int
						for _, it := range a.catalogItems {
							if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
								continue
							}
							allCnt++
							if it.Installed != nil {
								installedCnt++
							}
							if it.Entry.CompatStatus == "" || it.Entry.CompatStatus == catalog.CompatStatusFull {
								portableCnt++
							}
						}
						updatesCnt := len(dedupeUpdatableCatalogItems(a.catalogItems, a.catalogSourceFilter))

						ui.Row().Key("cat-status-bar").Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							filterChip("cat-filter-all", tr.CatalogFilterAll, allCnt, a.catalogFilter == catalogFilterAll).OnClick(func() {
								a.catalogFilter = catalogFilterAll
								a.resetCatalogScroll()
								a.bumpCatalog()
							})
							filterChip("cat-filter-installed", tr.CatalogFilterInstalled, installedCnt, a.catalogFilter == catalogFilterInstalled).OnClick(func() {
								a.catalogFilter = catalogFilterInstalled
								a.resetCatalogScroll()
								a.bumpCatalog()
							})
							filterChip("cat-filter-updates", tr.CatalogFilterUpdates, updatesCnt, a.catalogFilter == catalogFilterUpdates).OnClick(func() {
								a.catalogFilter = catalogFilterUpdates
								a.resetCatalogScroll()
								a.bumpCatalog()
							})
							filterChip("cat-filter-portable", tr.CatalogFilterPortable, portableCnt, a.catalogFilter == catalogFilterPortable).OnClick(func() {
								a.catalogFilter = catalogFilterPortable
								a.resetCatalogScroll()
								a.bumpCatalog()
							})

							if updatesCnt > 0 {
								ui.Spacer()
								catalogCompactActionButton(
									"cat-update-all-btn",
									iconDownload,
									i18n.Fmt(tr.CatalogUpdateAllFmt, updatesCnt),
									true, false, false,
									func() {
										a.enqueueCatalogUpdates()
									},
								)
							}
						})
					})
				})
			})

			// 6. 主内容区：宽屏为「左侧独立分类栏 + 右侧虚拟滚动列表」，空源时居中展示引导卡片
			ui.DynamicOn(func() int {
				_ = a.catalogRev.Get()
				if !a.hasEnabledCatalogSources() && len(a.catalogItems) == 0 {
					return 0
				}
				return 1
			}, func(mode int) {
				if mode == 0 {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
						ui.Column().Style(
							s.MaxWidth(480), s.Padding(32, 36), s.Gap(12), s.Radius(14),
							s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder),
							s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: p.shadow}),
							s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Box().Style(s.Width(60), s.Height(60), s.Radius(16), s.Background(p.accentTint), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Icon(iconPackage).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
							})
							ui.Text(tr.CatalogEmptyTitle).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextAlign(s.Center))
							ui.Text(tr.CatalogEmptyDesc).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
							ui.Row().Style(s.Gap(10), s.Padding(6, 0, 0, 0), s.Wrap(true), s.Justify(s.Center)).Children(func() {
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
					})
					return
				}

				ui.Row().Key("cat-body").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
					// 左侧独立分类导航栏（仅宽屏且存在分类时显示，独立滚动不挤占列表高度）
					ui.DynamicOn(func() bool {
						_ = a.catalogRev.Get()
						availW := a.catalogAvailWidth(sizeR)
						return availW >= catalogCategoryRailMinWidth && len(a.availableCatalogCategories()) > 0
					}, func(showRail bool) {
						if !showRail {
							return
						}
						ui.Column().Key("cat-category-bar").Style(
							s.Width(164), s.NoShrink(true), s.Height(s.Fill),
							s.Background(p.card), s.Radius(10),
							s.BorderWidth(1), s.BorderColor(p.cardBorder),
							s.Padding(6),
						).Children(func() {
							ui.ScrollView().Key("cat-category-scroll").Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
								ui.Dynamic(func() {
									_ = a.catalogRev.Get()
									categories := a.availableCatalogCategories()
									if a.catalogCategoryFilter != "" && !slices.ContainsFunc(categories, func(c catalogCategoryOption) bool {
										return strings.EqualFold(c.key, a.catalogCategoryFilter)
									}) {
										a.catalogCategoryFilter = ""
									}
									allCnt := 0
									for _, it := range a.catalogItems {
										if a.catalogSourceFilter == "" || it.SourceID == a.catalogSourceFilter {
											allCnt++
										}
									}

									ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
										catalogCategoryRailItem("cat-cat-all", tr.CatalogCategoryAll, allCnt, a.catalogCategoryFilter == "").OnClick(func() {
											a.catalogCategoryFilter = ""
											a.resetCatalogScroll()
											a.bumpCatalog()
										})
										if len(categories) > 0 {
											ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.cardBorder), s.Margin(4, 6))
										}
										for _, cat := range categories {
											catKey := cat.key
											if catKey == catalogCategoryUncategorized && len(categories) > 1 {
												ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.cardBorder), s.Margin(4, 6))
											}
											catalogCategoryRailItem("cat-cat-"+strings.ToLower(catKey), cat.label, cat.count, strings.EqualFold(a.catalogCategoryFilter, catKey)).OnClick(func() {
												a.catalogCategoryFilter = catKey
												a.resetCatalogScroll()
												a.bumpCatalog()
											})
										}
									})
								})
							})
						})
					})

					// 右侧软件包主列表（按有/无结果切换模式，避免筛选时销毁重建虚拟滚动列表）
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
						ui.DynamicOn(func() bool {
							_ = a.catalogRev.Get()
							return len(a.filteredCatalogItems(a.catalogAppliedQuery.Get())) > 0
						}, func(hasItems bool) {
							if !hasItems {
								emptySearchView(tr.CatalogNoMatch, tr.NoMatchingResultsHint, tr.ClearFilter, func() {
									a.resetCatalogFilters()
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
							list.EstimatedRowHeight(60).
								Overscan(5).
								RowStyle(s.Of(s.Padding(0, 4, 6, 0), s.Background(s.Transparent))).
								Style(s.Grow(1), s.MinHeight(0)).
								Key("cat-scroll").
								TrackScroll(a.catalogScrollState)
						})
					})
				})
			})
		})
}

func (a *App) catalogItemRowView(it catalog.CatalogListItem) {
	p := palette()
	tr := a.tr()
	itemKey := strings.ToLower(it.SourceID + "/" + it.Entry.ID)

	ui.Row().Key("cat-row-"+it.SourceID+"-"+it.Entry.ID).
		Style(
			s.Width(s.Fill), s.Padding(9, 14), s.Radius(10), s.Gap(12), s.Align(s.Center),
			s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.cardBorder),
			s.Hover(s.Of(s.Background(p.cardHover), s.BorderColor(p.borderStrong))),
		).
		Children(func() {
			// 左侧点击区：打开软件包详情弹窗
			ui.Column().Key("cat-row-open-"+it.SourceID+"-"+it.Entry.ID).
				Style(s.Grow(1), s.MinWidth(0), s.Gap(3), s.Cursor(s.CursorPointer)).
				OnClick(func() {
					a.openCatalogItemDetail(it)
				}).
				Children(func() {
					ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text(it.Entry.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true))
						if it.Entry.Version != "" {
							versionPillBadge("v"+it.Entry.Version, it.Entry.Version)
						}
						pillBadge(it.SourceName, p.subtleBg, s.Palette.TextMuted)
						if len(it.Entry.Categories) > 0 && strings.TrimSpace(it.Entry.Categories[0]) != "" {
							pillBadge(catalogCategoryDisplayName(it.Entry.Categories[0], tr), p.subtleBg, s.Palette.TextMuted)
						}
						if it.Size > 0 {
							pillBadge(formatBytes(it.Size), p.subtleBg, s.Palette.TextMuted)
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

			// 右侧行内快捷操作区（与主页列表行统一的 30x30 图标按钮）
			ui.Dynamic(func() {
				_ = a.catalogQueueRev.Get()
				qState := a.catalogItemQueueState(itemKey)
				if qState != "" {
					ui.Box().Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
						ui.Spinner().Style(s.Width(15), s.Height(15))
					})
					return
				}
				if it.Entry.CompatStatus == catalog.CompatStatusUnsupported {
					return
				}
				switch {
				case it.UpdateAvailable:
					accent := s.Palette.Accent
					iconButton("cat-row-act-"+it.SourceID+"-"+it.Entry.ID, iconDownload, tr.CatalogRowActionUpgrade, false, false, &accent).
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
					green := s.Palette.Success
					iconButton("cat-row-act-"+it.SourceID+"-"+it.Entry.ID, iconPlay, tr.CatalogRowActionLaunch, false, false, &green).
						OnClick(func() {
							a.launchSoftware(swCopy, "")
						})
				default:
					iconButton("cat-row-act-"+it.SourceID+"-"+it.Entry.ID, iconDownload, tr.CatalogRowActionInstall, false, false, nil).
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
