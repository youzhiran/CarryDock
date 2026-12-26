package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"carrydock/internal/catalog"
	"carrydock/internal/i18n"
	"carrydock/internal/model"
	"carrydock/internal/software"
	"carrydock/internal/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxCatalogPrefetch = 3

type catalogPrefetchJob struct {
	cancel context.CancelFunc
	done   chan struct{}
	pre    *catalog.PrefetchedPackage
	err    error
}

type catalogQueueItem struct {
	SourceID            string
	SourceName          string
	Entry               catalog.CatalogEntry
	Pkg                 *catalog.PackageManifest
	Installed           *model.Software
	AllowOverride       bool
	FromDetail          bool
	TargetArch          string
	CustomName          string
	RetainArchive       *bool
	BackupBeforeUpgrade bool
}

func (q catalogQueueItem) key() string {
	id := q.Entry.ID
	if id == "" && q.Pkg != nil {
		id = q.Pkg.ID
	}
	return strings.ToLower(q.SourceID + "/" + id)
}

func (q catalogQueueItem) displayName() string {
	if q.Pkg != nil && strings.TrimSpace(q.Pkg.Name) != "" {
		return q.Pkg.Name
	}
	if strings.TrimSpace(q.Entry.Name) != "" {
		return q.Entry.Name
	}
	return q.Entry.ID
}

func isSafeHTTPURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatCatalogProgressStatus(tr i18n.Strings, pr catalog.InstallProgress, bytesPerSec float64) string {
	if pr.Stage == catalog.StageInstalling {
		return tr.CatalogInstallingStage
	}
	if pr.FileName == "" {
		return ""
	}
	base := i18n.Fmt(tr.CatalogInstallingFmt, pr.FileIndex, pr.FileCount, pr.FileName)
	var parts []string
	if pr.BytesTotal > 0 {
		pct := int(float64(pr.BytesDownloaded) * 100 / float64(pr.BytesTotal))
		if pct > 100 {
			pct = 100
		}
		parts = append(parts, fmt.Sprintf("%s / %s (%d%%)", formatBytes(pr.BytesDownloaded), formatBytes(pr.BytesTotal), pct))
	} else if pr.BytesDownloaded > 0 {
		parts = append(parts, formatBytes(pr.BytesDownloaded))
	}
	if bytesPerSec > 0 && pr.Stage == catalog.StageDownloading {
		parts = append(parts, formatBytes(int64(bytesPerSec))+"/s")
	}
	if len(parts) == 0 {
		return base
	}
	return base + " · " + strings.Join(parts, " · ")
}

func (a *App) catalogItemQueueState(key string) string {
	if a.catalogQueueActive != nil && a.catalogQueueActive.key() == key {
		return "active"
	}
	for _, q := range a.catalogQueue {
		if q.key() == key {
			return "queued"
		}
	}
	return ""
}

func (a *App) isCatalogItemQueuedOrActive(key string) bool {
	return a.catalogItemQueueState(key) != ""
}

func (a *App) isInstalledTargetQueuedOrActive(installed *model.Software) bool {
	if installed == nil {
		return false
	}
	targetKey := installedDedupeKey(installed)
	if targetKey == "" {
		return false
	}
	if a.catalogQueueActive != nil && installedDedupeKey(a.catalogQueueActive.Installed) == targetKey {
		return true
	}
	for _, q := range a.catalogQueue {
		if installedDedupeKey(q.Installed) == targetKey {
			return true
		}
	}
	return false
}

func installedDedupeKey(sw *model.Software) string {
	if sw == nil {
		return ""
	}
	if id := strings.TrimSpace(sw.ID); id != "" {
		return "id:" + strings.ToLower(id)
	}
	if p := strings.TrimSpace(sw.InstallPath); p != "" {
		return "path:" + strings.ToLower(p)
	}
	return ""
}

func catalogUpdateCandidateBetter(a, b catalog.CatalogListItem) bool {
	if a.Installed != nil && b.Installed != nil {
		aBound := a.Installed.CatalogSourceID != "" && strings.EqualFold(a.SourceID, a.Installed.CatalogSourceID)
		bBound := b.Installed.CatalogSourceID != "" && strings.EqualFold(b.SourceID, b.Installed.CatalogSourceID)
		if aBound != bBound {
			return aBound
		}
	}
	if a.MatchedByName != b.MatchedByName {
		return !a.MatchedByName
	}
	if cmp := updater.CompareVersions(a.Entry.Version, b.Entry.Version); cmp != 0 {
		return cmp > 0
	}
	return a.SourceID < b.SourceID
}

// dedupeUpdatableCatalogItems 对可更新条目按本机目标软件去重，避免多源并存时同一软件被重复覆盖更新。
func dedupeUpdatableCatalogItems(items []catalog.CatalogListItem, sourceFilter string) []catalog.CatalogListItem {
	bestByTarget := make(map[string]catalog.CatalogListItem)
	order := make([]string, 0)
	for _, it := range items {
		if !it.UpdateAvailable {
			continue
		}
		if sourceFilter != "" && it.SourceID != sourceFilter {
			continue
		}
		key := installedDedupeKey(it.Installed)
		if key == "" {
			key = strings.ToLower(it.SourceID + "/" + it.Entry.ID)
		}
		if prev, exists := bestByTarget[key]; !exists {
			bestByTarget[key] = it
			order = append(order, key)
		} else if catalogUpdateCandidateBetter(it, prev) {
			bestByTarget[key] = it
		}
	}
	out := make([]catalog.CatalogListItem, 0, len(order))
	for _, k := range order {
		out = append(out, bestByTarget[k])
	}
	return out
}

func (a *App) enqueueCatalogItem(item catalogQueueItem) bool {
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
		return false
	}
	if a.isCatalogItemQueuedOrActive(item.key()) {
		return false
	}
	if item.AllowOverride && a.isInstalledTargetQueuedOrActive(item.Installed) {
		return false
	}
	a.catalogQueue = append(a.catalogQueue, item)
	a.catalogQueueTotal++
	a.bumpCatalogQueue()
	if !a.catalogInstalling && !a.catalogQueuePaused {
		a.processNextCatalogQueueItem()
	} else {
		a.scheduleCatalogPrefetch()
	}
	return true
}

func (a *App) scheduleCatalogPrefetch() {
	if len(a.catalogQueue) == 0 {
		return
	}
	a.catalogPrefetchMu.Lock()
	if a.catalogPrefetch == nil {
		a.catalogPrefetch = make(map[string]*catalogPrefetchJob)
	}
	limit := min(maxCatalogPrefetch, len(a.catalogQueue))
	var toStart []struct {
		key  string
		item catalogQueueItem
		job  *catalogPrefetchJob
		ctx  context.Context
	}
	for i := 0; i < limit; i++ {
		it := a.catalogQueue[i]
		k := it.key()
		if _, exists := a.catalogPrefetch[k]; exists {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		job := &catalogPrefetchJob{
			cancel: cancel,
			done:   make(chan struct{}),
		}
		a.catalogPrefetch[k] = job
		toStart = append(toStart, struct {
			key  string
			item catalogQueueItem
			job  *catalogPrefetchJob
			ctx  context.Context
		}{key: k, item: it, job: job, ctx: ctx})
	}
	a.catalogPrefetchMu.Unlock()

	for _, task := range toStart {
		t := task
		a.runAsync(func() {
			defer close(t.job.done)
			var pkg catalog.PackageManifest
			var err error
			if t.item.Pkg != nil {
				pkg = *t.item.Pkg
			} else {
				pkg, err = a.catalogSvc.ResolvePackage(t.ctx, t.item.SourceID, t.item.Entry)
			}
			if err != nil {
				t.job.err = err
				return
			}
			pre, preErr := a.catalogSvc.PrefetchPackage(t.ctx, pkg, catalog.InstallOptions{
				SourceID:            t.item.SourceID,
				CustomName:          t.item.CustomName,
				TargetArch:          t.item.TargetArch,
				AllowOverride:       t.item.AllowOverride || t.item.Installed != nil,
				ReplaceTarget:       t.item.Installed,
				RetainArchive:       t.item.RetainArchive,
				BackupBeforeUpgrade: t.item.BackupBeforeUpgrade,
			}, nil)
			if preErr != nil {
				t.job.err = preErr
				return
			}
			t.job.pre = pre
		})
	}
}

func (a *App) takeCatalogPrefetch(key string) *catalogPrefetchJob {
	a.catalogPrefetchMu.Lock()
	defer a.catalogPrefetchMu.Unlock()
	if a.catalogPrefetch == nil {
		return nil
	}
	job := a.catalogPrefetch[key]
	delete(a.catalogPrefetch, key)
	return job
}

func (a *App) cancelAllCatalogPrefetches() {
	a.catalogPrefetchMu.Lock()
	jobs := a.catalogPrefetch
	a.catalogPrefetch = nil
	a.catalogPrefetchMu.Unlock()

	for _, job := range jobs {
		if job == nil {
			continue
		}
		job.cancel()
		j := job
		a.runAsync(func() {
			<-j.done
			if j.pre != nil {
				j.pre.Cleanup()
			}
		})
	}
}

func (a *App) enqueueCatalogUpdates() {
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
		return
	}
	deduped := dedupeUpdatableCatalogItems(a.catalogItems, a.catalogSourceFilter)
	added := 0
	for _, it := range deduped {
		item := catalogQueueItem{
			SourceID:      it.SourceID,
			SourceName:    it.SourceName,
			Entry:         it.Entry,
			Installed:     it.Installed,
			AllowOverride: true,
		}
		if a.isCatalogItemQueuedOrActive(item.key()) || a.isInstalledTargetQueuedOrActive(item.Installed) {
			continue
		}
		a.catalogQueue = append(a.catalogQueue, item)
		a.catalogQueueTotal++
		added++
	}
	if added == 0 {
		return
	}
	a.toast(a.tr().Success, i18n.Fmt(a.tr().CatalogQueueEnqueuedFmt, added))
	a.bumpCatalogQueue()
	if !a.catalogInstalling && !a.catalogQueuePaused {
		a.processNextCatalogQueueItem()
	} else {
		a.scheduleCatalogPrefetch()
	}
}

func (a *App) cancelCatalogQueue(cancelAll bool) {
	if cancelAll {
		a.catalogQueue = nil
		a.cancelAllCatalogPrefetches()
	}
	if a.catalogInstallCancel != nil {
		a.catalogInstallCancel()
	}
	if a.catalogQueuePaused && cancelAll {
		a.catalogQueuePaused = false
		a.processNextCatalogQueueItem()
		return
	}
	a.bumpCatalogQueue()
}

// resumeCatalogQueueIfPaused 在主程序选择或重名冲突弹窗完成/关闭后恢复被暂停的软件库安装队列。
func (a *App) resumeCatalogQueueIfPaused() {
	if !a.catalogQueuePaused {
		return
	}
	if a.selectExeOpen.Peek() || a.dupModalOpen.Peek() || a.busyOpen.Peek() {
		return
	}
	a.catalogQueuePaused = false
	a.processNextCatalogQueueItem()
}

func (a *App) processNextCatalogQueueItem() {
	if len(a.catalogQueue) == 0 {
		done := a.catalogQueueDone
		failed := a.catalogQueueFailed
		errs := append([]string(nil), a.catalogQueueErrors...)
		hadBatch := a.catalogQueueTotal > 1

		a.catalogQueueActive = nil
		a.catalogQueuePaused = false
		a.catalogQueueTotal = 0
		a.catalogQueueDone = 0
		a.catalogQueueFailed = 0
		a.catalogQueueErrors = nil
		a.catalogInstalling = false
		a.catalogInstallCancel = nil
		a.catalogInstallProgress.Set(0)
		a.catalogInstallStatus.Set("")
		a.bumpCatalogQueue()
		a.bumpModal()

		if done > 0 {
			a.reloadHome()
			a.reloadArchives()
			a.reloadCatalog()
		}
		if hadBatch {
			tr := a.tr()
			if failed > 0 {
				a.showInfo(tr.CatalogQueuePartialFailTitle, i18n.Fmt(tr.CatalogQueuePartialFailFmt, done, failed, strings.Join(errs, "\n")))
			} else if done > 0 {
				a.toast(tr.Success, i18n.Fmt(tr.CatalogQueueDoneFmt, done))
			}
		}
		return
	}

	item := a.catalogQueue[0]
	a.catalogQueue = a.catalogQueue[1:]
	a.catalogQueueActive = &item
	a.catalogInstalling = true
	a.catalogInstallProgress.Set(0)
	a.catalogInstallStatus.Set("")

	// 队列内剩余待安装项并发预下载（最多 3 路并发），缩短批量装机/升级等待时间
	a.scheduleCatalogPrefetch()
	prefetchedJob := a.takeCatalogPrefetch(item.key())

	ctx, cancel := context.WithCancel(context.Background())
	a.catalogInstallCancel = cancel
	tr := a.tr()
	isBatch := a.catalogQueueTotal > 1 || len(a.catalogQueue) > 0
	isUpgrade := item.AllowOverride && item.Installed != nil

	a.bumpCatalogQueue()
	a.bumpModal()

	a.runAsync(func() {
		const uiProgressInterval = 60 * time.Millisecond
		var lastUITime time.Time
		var lastStatus string
		var lastStage catalog.InstallStage
		var speedStart time.Time
		var speedStartBytes int64
		var lastFileIdx int

		emitProgress := func(pr catalog.InstallProgress) {
			now := time.Now()
			if pr.FileIndex != lastFileIdx || pr.BytesDownloaded < speedStartBytes {
				lastFileIdx = pr.FileIndex
				speedStart = now
				speedStartBytes = pr.BytesDownloaded
			}
			var bps float64
			if elapsed := now.Sub(speedStart).Seconds(); elapsed >= 0.2 && pr.BytesDownloaded > speedStartBytes {
				bps = float64(pr.BytesDownloaded-speedStartBytes) / elapsed
			}
			status := formatCatalogProgressStatus(tr, pr, bps)
			statusChanged := status != lastStatus
			stageChanged := pr.Stage != lastStage
			if !statusChanged && !stageChanged && pr.Fraction < 1.0 && !lastUITime.IsZero() && now.Sub(lastUITime) < uiProgressInterval {
				return
			}
			lastUITime = now
			lastStatus = status
			lastStage = pr.Stage

			frac := pr.Fraction
			a.update(func() {
				a.catalogInstallProgress.Set(frac)
				if statusChanged {
					a.catalogInstallStatus.Set(status)
				}
			})
		}

		var pkg catalog.PackageManifest
		var res software.AddResult
		if prefetchedJob != nil {
			select {
			case <-prefetchedJob.done:
			case <-ctx.Done():
				prefetchedJob.cancel()
				<-prefetchedJob.done
				if prefetchedJob.pre != nil {
					prefetchedJob.pre.Cleanup()
				}
				res = software.AddResult{Type: software.AddCancelled}
			}
			if res.Type == 0 {
				if prefetchedJob.err != nil {
					if errors.Is(prefetchedJob.err, context.Canceled) {
						res = software.AddResult{Type: software.AddCancelled}
					} else {
						res = software.AddResult{Type: software.AddError, Err: prefetchedJob.err}
					}
				} else if prefetchedJob.pre != nil {
					pkg = prefetchedJob.pre.Pkg
					res = a.catalogSvc.InstallPrefetchedPackage(prefetchedJob.pre, emitProgress)
				}
			}
		} else {
			var resolveErr error
			if item.Pkg != nil {
				pkg = *item.Pkg
			} else {
				pkg, resolveErr = a.catalogSvc.ResolvePackage(ctx, item.SourceID, item.Entry)
			}

			if resolveErr != nil {
				if errors.Is(resolveErr, context.Canceled) {
					res = software.AddResult{Type: software.AddCancelled}
				} else {
					res = software.AddResult{Type: software.AddError, Err: resolveErr}
				}
			} else {
				res = a.catalogSvc.InstallPackage(ctx, pkg, catalog.InstallOptions{
					SourceID:            item.SourceID,
					CustomName:          item.CustomName,
					TargetArch:          item.TargetArch,
					AllowOverride:       item.AllowOverride || item.Installed != nil,
					ReplaceTarget:       item.Installed,
					RetainArchive:       item.RetainArchive,
					BackupBeforeUpgrade: item.BackupBeforeUpgrade,
				}, emitProgress)
			}
		}

		a.update(func() {
			a.catalogInstallCancel = nil
			switch res.Type {
			case software.AddSuccess:
				a.catalogQueueDone++
				if item.FromDetail && !isBatch {
					if a.catalogDetailModalOpen.Peek() && a.catalogDetailPkg != nil && strings.EqualFold(a.catalogDetailPkg.ID, pkg.ID) {
						a.catalogDetailModalOpen.Set(false)
					}
					if isUpgrade {
						a.toast(tr.Success, tr.CatalogUpgradeDone)
					} else {
						a.toast(tr.Success, tr.CatalogInstallDone)
					}
				}
			case software.AddNeedsSelection:
				a.catalogQueueDone++
				if res.PendingAddition != nil {
					a.catalogQueueActive = nil
					a.catalogInstalling = false
					a.catalogQueuePaused = true
					a.catalogInstallStatus.Set(tr.CatalogQueueWaitingUser)
					a.catalogDetailModalOpen.Set(false)
					a.selectExeMode = "add"
					a.selectExePending = res.PendingAddition
					a.selectExePaths = res.PendingAddition.ExecutablePaths
					if len(a.selectExePaths) > 0 {
						a.selectExeChoice = a.selectExePaths[0]
					}
					a.selectExeOpen.Set(true)
					a.bumpCatalogQueue()
					a.bumpModal()
					return
				}
			case software.AddDuplicate:
				if res.DuplicateInfo != nil {
					if isBatch {
						res.DuplicateInfo.CleanupTempDir()
						a.catalogQueueFailed++
						a.catalogQueueErrors = append(a.catalogQueueErrors, fmt.Sprintf("• %s: 存在同名冲突，请单独打开详情处理", item.displayName()))
					} else {
						a.catalogQueueActive = nil
						a.catalogInstalling = false
						a.catalogQueuePaused = true
						a.catalogInstallStatus.Set(tr.CatalogQueueWaitingUser)
						a.dupInfo.CleanupTempDir()
						a.catalogDetailModalOpen.Set(false)
						a.dupInfo = res.DuplicateInfo
						a.dupFromArchiveManager = false
						if res.DuplicateInfo.TargetPathCollides {
							a.dupRename.Set(a.suggestAlternativeName(res.DuplicateInfo.IntendedName))
						} else {
							a.dupRename.Set(res.DuplicateInfo.IntendedName)
						}
						a.dupModalOpen.Set(true)
						a.bumpCatalogQueue()
						a.bumpModal()
						return
					}
				}
			case software.AddCancelled:
				// 用户主动取消，不计入失败列表
			case software.AddError:
				a.catalogQueueFailed++
				msg := "未知错误"
				if res.Err != nil {
					msg = res.Err.Error()
				}
				if isBatch {
					a.catalogQueueErrors = append(a.catalogQueueErrors, fmt.Sprintf("• %s: %s", item.displayName(), msg))
				} else if res.Err != nil {
					a.logAndToastError(tr.Error, res.Err)
				}
			}
			a.processNextCatalogQueueItem()
		})
	})
}

func (a *App) catalogQueueBannerView() {
	p := palette()
	tr := a.tr()

	ui.Dynamic(func() {
		_ = a.catalogQueueRev.Get()
		if !a.catalogInstalling && !a.catalogQueuePaused && len(a.catalogQueue) == 0 {
			return
		}
		activeName := ""
		if a.catalogQueueActive != nil {
			activeName = a.catalogQueueActive.displayName()
		} else if a.catalogQueuePaused {
			activeName = tr.CatalogQueueWaitingUser
		}
		total := a.catalogQueueTotal
		if total < 1 {
			total = 1
		}
		currentIdx := a.catalogQueueDone + a.catalogQueueFailed + 1
		if currentIdx > total {
			currentIdx = total
		}
		ui.Column().Key("cat-queue-banner").Style(
			s.Width(s.Fill), s.Padding(10, 14), s.Radius(10),
			s.Background(p.accentTint),
			s.BorderWidth(1), s.BorderColor(p.cardBorder),
			s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.Fmt(tr.CatalogQueueBannerFmt, currentIdx, total, activeName)).
					Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Button(tr.Cancel).Key("cat-queue-cancel").OnClick(func() {
					a.cancelCatalogQueue(false)
				})
				if len(a.catalogQueue) > 0 {
					ui.Button(tr.CatalogQueueCancelAll).Key("cat-queue-cancel-all").OnClick(func() {
						a.cancelCatalogQueue(true)
					})
				}
			})
			ui.ProgressBar(a.catalogInstallProgress)
			ui.Dynamic(func() {
				if st := a.catalogInstallStatus.Get(); st != "" {
					ui.Text(st).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
		})
	})
}
