package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/updater"
	"carrydock/internal/version"
	"github.com/egoist/mygo/netproxy"
)

// CatalogListItem 是聚合所有已启用源并结合本机已安装状态后的软件库展示项。
type CatalogListItem struct {
	SourceID           string
	SourceName         string
	SourceKind         string
	Entry              CatalogEntry
	Size               int64
	Installed          *model.Software
	InstalledVersion   string
	UpdateAvailable    bool
	MatchedByName      bool
	MissingVersionMeta bool
}

const (
	syncDownloadTimeout = 3 * time.Minute
	syncMaxConcurrency  = 4
)

// Service 协调软件库源配置、索引同步、离线搜索、更新比对与流式安装。
type Service struct {
	settings      *settings.Service
	software      *software.Service
	store         *Store
	client        *http.Client
	githubAPIBase string
}

// NewService 创建软件库核心服务，持久化目录位于配置文件同级的 data/catalogs/ 下。
func NewService(settingsSvc *settings.Service, softwareSvc *software.Service) *Service {
	dataDir := filepath.Dir(settingsSvc.ConfigFilePath())
	return &Service{
		settings: settingsSvc,
		software: softwareSvc,
		store:    NewStore(dataDir),
	}
}

// SetHTTPClient 注入自定义 HTTP 客户端（便于单元测试使用 httptest 隔离网络）。
func (s *Service) SetHTTPClient(client *http.Client) {
	s.client = client
}

// SetGitHubAPIBase 注入自定义 GitHub API 根地址（仅用于单元测试隔离网络）。
func (s *Service) SetGitHubAPIBase(base string) {
	s.githubAPIBase = strings.TrimRight(strings.TrimSpace(base), "/")
}

func (s *Service) metaClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: netproxy.Transport(),
	}
}

func (s *Service) downloadClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	tr := netproxy.Transport().Clone()
	tr.TLSHandshakeTimeout = 15 * time.Second
	tr.ResponseHeaderTimeout = 30 * time.Second
	tr.IdleConnTimeout = 90 * time.Second
	return &http.Client{
		Transport: tr,
	}
}

// ListSources 返回所有软件库源（含内置可选预设）。
func (s *Service) ListSources() ([]SourceConfig, error) {
	return s.store.LoadSources()
}

// SaveSource 新增或更新一个软件库源配置；启用相对路径模式时自动将同盘本地路径转为相对路径。
// 若编辑了已有源的地址或分支，自动清理 HTTP 缓存校验头以避免误命中旧缓存。
func (s *Service) SaveSource(src SourceConfig) (SourceConfig, error) {
	if !src.Preset && isLocalSourceLocation(src.Kind, src.Location) && s.settings.GetUseRelativePaths() {
		formatted, _ := settings.FormatPathForMode(s.settings.BaseDir(), src.Location, true)
		src.Location = formatted
	}
	if strings.TrimSpace(src.ID) != "" {
		if existing, err := s.store.LoadSources(); err == nil {
			for _, cur := range existing {
				if cur.ID == src.ID {
					if strings.TrimSpace(cur.Location) != strings.TrimSpace(src.Location) ||
						strings.TrimSpace(cur.Branch) != strings.TrimSpace(src.Branch) ||
						!strings.EqualFold(strings.TrimSpace(cur.Kind), strings.TrimSpace(src.Kind)) {
						src.ETag = ""
						src.LastModified = ""
						src.LastSyncedAt = ""
						src.LastError = ""
					} else {
						if src.ETag == "" {
							src.ETag = cur.ETag
						}
						if src.LastModified == "" {
							src.LastModified = cur.LastModified
						}
						if src.LastSyncedAt == "" {
							src.LastSyncedAt = cur.LastSyncedAt
						}
						if src.PackageCount == 0 {
							src.PackageCount = cur.PackageCount
						}
					}
					break
				}
			}
		}
	}
	return s.store.UpsertSource(src)
}

// MigrateRelativePaths 按相对/绝对路径模式批量转换所有本地自定义软件库源及对应缓存的 BaseRef。
func (s *Service) MigrateRelativePaths(useRelative bool) (converted int, skipped int, err error) {
	sources, err := s.store.LoadSources()
	if err != nil {
		return 0, 0, err
	}
	baseDir := s.settings.BaseDir()
	changed := false
	for i := range sources {
		src := &sources[i]
		if src.Preset || !isLocalSourceLocation(src.Kind, src.Location) {
			continue
		}
		orig := strings.TrimSpace(src.Location)
		formatted, isRel := settings.FormatPathForMode(baseDir, orig, useRelative)
		if useRelative && !isRel {
			skipped++
		}
		if formatted != orig {
			src.Location = formatted
			changed = true
			converted++
		}
		if cached, cacheErr := s.store.LoadCache(src.ID); cacheErr == nil {
			baseRef := strings.TrimSpace(cached.BaseRef)
			if baseRef != "" && !isHTTPURL(baseRef) {
				newBase, _ := settings.FormatPathForMode(baseDir, baseRef, useRelative)
				if newBase != baseRef {
					cached.BaseRef = newBase
					_ = s.store.SaveCache(cached)
				}
			}
		}
	}
	if changed {
		if err := s.store.SaveSources(sources); err != nil {
			return 0, 0, err
		}
	}
	return converted, skipped, nil
}

func isLocalSourceLocation(kind, location string) bool {
	loc := strings.TrimSpace(location)
	if loc == "" || isHTTPURL(loc) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(kind), SourceKindScoop) && looksLikeGitHubSlug(loc) {
		return false
	}
	return true
}

// DeleteSource 删除自定义源（预设源将禁用并清理本地缓存）。
func (s *Service) DeleteSource(sourceID string) error {
	return s.store.DeleteSource(sourceID)
}

// SetSourceEnabled 切换指定源的启用状态。
func (s *Service) SetSourceEnabled(sourceID string, enabled bool) (SourceConfig, error) {
	sources, err := s.store.LoadSources()
	if err != nil {
		return SourceConfig{}, err
	}
	for _, src := range sources {
		if src.ID == sourceID {
			src.Enabled = enabled
			return s.store.UpsertSource(src)
		}
	}
	return SourceConfig{}, fmt.Errorf("未找到软件库源: %s", sourceID)
}

type syncMeta struct {
	etag         string
	lastModified string
	notModified  bool
}

// SyncSource 刷新指定软件库源并将解析结果编译为本地轻量离线索引缓存。
func (s *Service) SyncSource(ctx context.Context, sourceID string) (CachedCatalog, error) {
	return s.SyncSourceWithProgress(ctx, sourceID, nil)
}

// SyncSourceWithProgress 刷新指定软件库源，支持 HTTP 条件协商（ETag/Last-Modified）、镜像失败回退直连与下载进度回调。
func (s *Service) SyncSourceWithProgress(ctx context.Context, sourceID string, onProgress func(SyncProgress)) (CachedCatalog, error) {
	sources, err := s.store.LoadSources()
	if err != nil {
		return CachedCatalog{}, err
	}
	var target *SourceConfig
	for i := range sources {
		if sources[i].ID == sourceID {
			cp := sources[i]
			target = &cp
			break
		}
	}
	if target == nil {
		return CachedCatalog{}, fmt.Errorf("未找到软件库源: %s", sourceID)
	}

	existingCache, existingCacheErr := s.store.LoadCache(target.ID)
	hasExistingCache := existingCacheErr == nil

	if onProgress != nil {
		onProgress(SyncProgress{
			SourceID:   target.ID,
			SourceName: target.Name,
		})
	}

	var idx CatalogIndex
	var baseRef string
	var meta syncMeta
	var syncErr error

	switch target.Kind {
	case SourceKindNative:
		idx, baseRef, meta, syncErr = s.syncNativeSource(ctx, *target, hasExistingCache)
	case SourceKindScoop:
		idx, baseRef, meta, syncErr = s.syncScoopSource(ctx, *target, hasExistingCache, onProgress)
	case SourceKindSPS:
		idx, baseRef, syncErr = s.syncSPSSource(*target)
	default:
		syncErr = fmt.Errorf("不支持的软件库源类型: %s", target.Kind)
	}

	if syncErr != nil {
		if !errors.Is(syncErr, context.Canceled) {
			_ = s.store.UpdateSourceSyncState(target.ID, func(cur *SourceConfig) {
				cur.LastError = syncErr.Error()
			})
		}
		return CachedCatalog{}, syncErr
	}

	now := time.Now().UTC()
	if meta.notModified && hasExistingCache {
		existingCache.SyncedAt = now
		_ = s.store.SaveCache(existingCache)
		_ = s.store.UpdateSourceSyncState(target.ID, func(cur *SourceConfig) {
			cur.LastSyncedAt = now.Format(time.RFC3339)
			cur.LastError = ""
			cur.PackageCount = len(existingCache.Packages)
			if meta.etag != "" {
				cur.ETag = meta.etag
			}
			if meta.lastModified != "" {
				cur.LastModified = meta.lastModified
			}
		})
		if onProgress != nil {
			onProgress(SyncProgress{
				SourceID:    target.ID,
				SourceName:  target.Name,
				NotModified: true,
			})
		}
		logger.Info("软件库源无变更（HTTP 304 命中缓存）: id=%s, packages=%d", target.ID, len(existingCache.Packages))
		return existingCache, nil
	}

	cached := CachedCatalog{
		SourceID:    target.ID,
		SourceName:  target.Name,
		SourceKind:  target.Kind,
		BaseRef:     baseRef,
		SyncedAt:    now,
		Description: idx.Description,
		Homepage:    idx.Homepage,
		Packages:    idx.Packages,
	}
	if err := s.store.SaveCache(cached); err != nil {
		return CachedCatalog{}, err
	}

	if err := s.store.UpdateSourceSyncState(target.ID, func(cur *SourceConfig) {
		cur.LastSyncedAt = now.Format(time.RFC3339)
		cur.LastError = ""
		cur.PackageCount = len(idx.Packages)
		cur.ETag = meta.etag
		cur.LastModified = meta.lastModified
	}); err != nil {
		logger.Warn("更新软件库源同步状态失败 (%s): %v", target.ID, err)
	}
	logger.Info("同步软件库源完成: id=%s, kind=%s, packages=%d", target.ID, target.Kind, len(idx.Packages))
	return cached, nil
}

// SyncAllEnabled 并发同步全部已启用的软件库源（有界并发并支持取消），返回每个失败源的错误映射。
func (s *Service) SyncAllEnabled(ctx context.Context) map[string]error {
	return s.SyncAllEnabledWithProgress(ctx, nil)
}

// SyncAllEnabledWithProgress 并发同步全部已启用的软件库源并上报同步进度。
func (s *Service) SyncAllEnabledWithProgress(ctx context.Context, onProgress func(SyncProgress)) map[string]error {
	sources, err := s.store.LoadSources()
	if err != nil {
		return map[string]error{"_store": err}
	}
	var enabled []SourceConfig
	for _, src := range sources {
		if src.Enabled {
			enabled = append(enabled, src)
		}
	}
	errs := make(map[string]error)
	if len(enabled) == 0 {
		return errs
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, syncMaxConcurrency)
	for _, src := range enabled {
		id := src.ID
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				errs[id] = ctx.Err()
				mu.Unlock()
				return
			}
			if _, syncErr := s.SyncSourceWithProgress(ctx, id, onProgress); syncErr != nil {
				mu.Lock()
				errs[id] = syncErr
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errs
}

func (s *Service) syncNativeSource(ctx context.Context, src SourceConfig, hasCache bool) (CatalogIndex, string, syncMeta, error) {
	loc := strings.TrimSpace(src.Location)
	if loc == "" {
		return CatalogIndex{}, "", syncMeta{}, errors.New("软件库位置不能为空")
	}
	if isHTTPURL(loc) {
		var etag, lastMod string
		if hasCache {
			etag = src.ETag
			lastMod = src.LastModified
		}
		data, meta, err := s.fetchBytesConditionalWithMirrorFallback(ctx, loc, 32<<20, etag, lastMod)
		if err != nil {
			return CatalogIndex{}, "", syncMeta{}, err
		}
		if meta.notModified {
			return CatalogIndex{}, loc, meta, nil
		}
		idx, err := ParseNativeCatalogIndex(data)
		if err != nil {
			return CatalogIndex{}, "", syncMeta{}, err
		}
		return idx, loc, meta, nil
	}

	resolved := s.settings.ResolvePath(loc)
	info, err := os.Stat(resolved)
	if err != nil {
		return CatalogIndex{}, "", syncMeta{}, fmt.Errorf("无法访问本地软件库路径: %w", err)
	}
	if info.IsDir() {
		idx, err := LoadNativeCatalogFromDir(resolved)
		return idx, resolved, syncMeta{}, err
	}
	if strings.HasSuffix(strings.ToLower(resolved), ".zip") {
		idx, err := LoadNativeCatalogFromZip(resolved)
		return idx, resolved, syncMeta{}, err
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return CatalogIndex{}, "", syncMeta{}, err
	}
	idx, err := ParseNativeCatalogIndex(raw)
	return idx, filepath.Dir(resolved), syncMeta{}, err
}

func (s *Service) syncScoopSource(ctx context.Context, src SourceConfig, hasCache bool, onProgress func(SyncProgress)) (CatalogIndex, string, syncMeta, error) {
	loc := strings.TrimSpace(src.Location)
	if loc == "" {
		return CatalogIndex{}, "", syncMeta{}, errors.New("Scoop Bucket 位置不能为空")
	}

	// 本地路径优先判定
	if !isHTTPURL(loc) && !looksLikeGitHubSlug(loc) {
		resolved := s.settings.ResolvePath(loc)
		info, err := os.Stat(resolved)
		if err != nil {
			return CatalogIndex{}, "", syncMeta{}, fmt.Errorf("无法访问本地 Scoop 路径: %w", err)
		}
		if info.IsDir() {
			idx, err := LoadScoopBucketFromDir(resolved, src.Name)
			return idx, resolved, syncMeta{}, err
		}
		if strings.HasSuffix(strings.ToLower(resolved), ".zip") {
			idx, err := LoadScoopBucketFromZip(resolved, src.Name)
			return idx, resolved, syncMeta{}, err
		}
		return CatalogIndex{}, "", syncMeta{}, fmt.Errorf("本地 Scoop 源需为目录或 .zip 压缩包: %s", resolved)
	}

	zipURL := ResolveScoopZipballURL(loc, src.Branch)
	mirror := s.settings.GetCatalogGitHubMirror()
	tmpFile, err := os.CreateTemp("", "carrydock_scoop_*.zip")
	if err != nil {
		return CatalogIndex{}, "", syncMeta{}, err
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	var etag, lastMod string
	if hasCache {
		etag = src.ETag
		lastMod = src.LastModified
	}

	dlCtx, cancel := context.WithTimeout(ctx, syncDownloadTimeout)
	defer cancel()

	meta, err := s.downloadConditionalWithMirrorFallback(dlCtx, zipURL, mirror, tmpPath, etag, lastMod, func(got, total int64) {
		if onProgress != nil {
			onProgress(SyncProgress{
				SourceID:        src.ID,
				SourceName:      src.Name,
				BytesDownloaded: got,
				BytesTotal:      total,
			})
		}
	})
	if err != nil {
		return CatalogIndex{}, "", syncMeta{}, fmt.Errorf("下载 Scoop Bucket 失败: %w", err)
	}
	if meta.notModified {
		return CatalogIndex{}, zipURL, meta, nil
	}
	idx, err := LoadScoopBucketFromZip(tmpPath, src.Name)
	return idx, zipURL, meta, err
}

func (s *Service) syncSPSSource(src SourceConfig) (CatalogIndex, string, error) {
	loc := strings.TrimSpace(src.Location)
	if loc == "" {
		return CatalogIndex{}, "", errors.New("本地 SPS 源路径不能为空")
	}
	if isHTTPURL(loc) {
		return CatalogIndex{}, "", errors.New("SPS 源仅支持导入本地 .sps 目录或离线 SyMenuSuite .zip，避免轮询远程免费站点")
	}
	resolved := s.settings.ResolvePath(loc)
	info, err := os.Stat(resolved)
	if err != nil {
		return CatalogIndex{}, "", fmt.Errorf("无法访问本地 SPS 路径: %w", err)
	}
	if info.IsDir() {
		idx, err := LoadSPSCatalogFromDir(resolved, src.Name)
		return idx, resolved, err
	}
	if strings.HasSuffix(strings.ToLower(resolved), ".zip") {
		idx, err := LoadSPSCatalogFromZip(resolved, src.Name)
		return idx, resolved, err
	}
	return CatalogIndex{}, "", fmt.Errorf("SPS 源路径须为目录或 .zip 文件: %s", resolved)
}

// ListCatalogItems 聚合全部已启用源的离线缓存索引，并与当前已托管软件列表匹配安装/更新状态。
func (s *Service) ListCatalogItems(managed []model.Software) ([]CatalogListItem, error) {
	sources, err := s.store.LoadSources()
	if err != nil {
		return nil, err
	}

	bySourcePkg := make(map[string]*model.Software, len(managed))
	byPkgID := make(map[string]*model.Software, len(managed))
	byName := make(map[string]*model.Software, len(managed))
	for i := range managed {
		sw := &managed[i]
		// 外部快捷方式不由软件库托管，避免按同名误判为已安装并走覆盖升级链路
		if sw.IsExternal {
			continue
		}
		if sw.CatalogPackageID != "" {
			pkgKey := strings.ToLower(sw.CatalogPackageID)
			if sw.CatalogSourceID != "" {
				bySourcePkg[strings.ToLower(sw.CatalogSourceID)+"/"+pkgKey] = sw
			}
			if _, exists := byPkgID[pkgKey]; !exists {
				byPkgID[pkgKey] = sw
			}
		}
		if nameKey := strings.ToLower(strings.TrimSpace(sw.Name)); nameKey != "" {
			if _, exists := byName[nameKey]; !exists {
				byName[nameKey] = sw
			}
		}
	}

	sizeMap := s.store.LoadSizeMap()

	var items []CatalogListItem
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		cached, err := s.store.LoadCache(src.ID)
		if err != nil {
			continue
		}
		for _, entry := range cached.Packages {
			// 兼容旧版已缓存的 Scoop 索引：无显式分类时自动按规则补齐分类，无需重新联网同步
			if len(entry.Categories) == 0 && src.Kind == SourceKindScoop {
				entry.Categories = InferEntryCategories(entry)
			}

			var installed *model.Software
			var matchedByName bool
			pkgKey := strings.ToLower(entry.ID)
			if sw, ok := bySourcePkg[strings.ToLower(src.ID)+"/"+pkgKey]; ok {
				installed = sw
			} else if sw, ok := byPkgID[pkgKey]; ok {
				installed = sw
			} else if sw, ok := byName[strings.ToLower(strings.TrimSpace(entry.Name))]; ok {
				installed = sw
				matchedByName = true
			}

			var installedVer string
			var updateAvail bool
			var missingVersionMeta bool
			if installed != nil {
				installedVer = strings.TrimSpace(installed.CatalogVersion)
				if installedVer == "" {
					missingVersionMeta = true
				} else if strings.TrimSpace(entry.Version) != "" {
					updateAvail = updater.CompareVersions(entry.Version, installedVer) > 0
				}
			}

			effectiveSize := entry.Size
			if effectiveSize <= 0 && entry.Package != nil {
				effectiveSize = entry.Package.EstimateSize("")
			}
			if effectiveSize <= 0 {
				if cachedSz, ok := sizeMap[SizeCacheKey(src.ID, entry.ID)]; ok && cachedSz.Size > 0 {
					entryVer := strings.TrimSpace(entry.Version)
					if entryVer == "" || cachedSz.Version == "" || strings.EqualFold(entryVer, cachedSz.Version) {
						effectiveSize = cachedSz.Size
					}
				}
			}
			if effectiveSize <= 0 && installed != nil && strings.TrimSpace(installed.ArchivePath) != "" {
				if info, statErr := os.Stat(installed.ArchivePath); statErr == nil && !info.IsDir() && info.Size() > 0 {
					effectiveSize = info.Size()
				}
			}

			items = append(items, CatalogListItem{
				SourceID:           src.ID,
				SourceName:         src.Name,
				SourceKind:         src.Kind,
				Entry:              entry,
				Size:               effectiveSize,
				Installed:          installed,
				InstalledVersion:   installedVer,
				UpdateAvailable:    updateAvail,
				MatchedByName:      matchedByName,
				MissingVersionMeta: missingVersionMeta,
			})
		}
	}

	slices.SortFunc(items, func(a, b CatalogListItem) int {
		if a.UpdateAvailable != b.UpdateAvailable {
			if a.UpdateAvailable {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Entry.Name), strings.ToLower(b.Entry.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.SourceID, b.SourceID)
	})
	return items, nil
}

// ResolvePackage 获取条目的完整 PackageManifest（内联条目零网络直接返回，远程引用条目支持本地二级缓存与离线降级）。
func (s *Service) ResolvePackage(ctx context.Context, sourceID string, entry CatalogEntry) (PackageManifest, error) {
	if entry.Package != nil {
		return *entry.Package, nil
	}
	manifestRef := strings.TrimSpace(entry.Manifest)
	if manifestRef == "" {
		return PackageManifest{}, fmt.Errorf("软件条目 %q 缺少清单定义", entry.Name)
	}

	fetchRemoteManifest := func(targetURL string) (PackageManifest, error) {
		var cachedPkg PackageManifest
		var cachedVer string
		hasCached := false
		if sourceID != "" && entry.ID != "" {
			if cp, cv, cErr := s.store.LoadPackageCache(sourceID, entry.ID); cErr == nil {
				cachedPkg = cp
				cachedVer = cv
				hasCached = true
				wantVer := strings.TrimSpace(entry.Version)
				if wantVer != "" && cv == wantVer {
					return cp, nil
				}
			}
		}

		data, _, err := s.fetchBytesConditionalWithMirrorFallback(ctx, targetURL, 4<<20, "", "")
		if err != nil {
			if hasCached && !errors.Is(err, context.Canceled) {
				logger.Warn("拉取远程清单失败，降级使用本地缓存 (%s/%s, cachedVer=%s): %v", sourceID, entry.ID, cachedVer, err)
				return cachedPkg, nil
			}
			return PackageManifest{}, err
		}
		pkg, err := ParseNativePackage(data, targetURL)
		if err != nil {
			return PackageManifest{}, err
		}
		ver := strings.TrimSpace(entry.Version)
		if ver == "" {
			ver = strings.TrimSpace(pkg.Version)
		}
		if sourceID != "" && entry.ID != "" {
			_ = s.store.SavePackageCache(sourceID, entry.ID, ver, pkg)
		}
		return pkg, nil
	}

	if isHTTPURL(manifestRef) {
		return fetchRemoteManifest(manifestRef)
	}

	cached, err := s.store.LoadCache(sourceID)
	if err != nil {
		return PackageManifest{}, fmt.Errorf("读取源缓存失败: %w", err)
	}
	baseRef := strings.TrimSpace(cached.BaseRef)
	if isHTTPURL(baseRef) {
		baseURL, err := url.Parse(baseRef)
		if err != nil {
			return PackageManifest{}, err
		}
		relURL, err := url.Parse(manifestRef)
		if err != nil {
			return PackageManifest{}, err
		}
		resolvedURL := baseURL.ResolveReference(relURL).String()
		return fetchRemoteManifest(resolvedURL)
	}

	if localPath, ok := archive.SafeJoin(s.settings.ResolvePath(baseRef), manifestRef); ok {
		data, err := os.ReadFile(localPath)
		if err != nil {
			return PackageManifest{}, err
		}
		return ParseNativePackage(data, localPath)
	}
	return PackageManifest{}, fmt.Errorf("无法解析清单引用路径: %s", manifestRef)
}

func (s *Service) fetchBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	data, _, err := s.fetchBytesConditional(ctx, rawURL, maxBytes, "", "")
	return data, err
}

func (s *Service) fetchBytesConditional(ctx context.Context, rawURL string, maxBytes int64, etag, lastModified string) ([]byte, syncMeta, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, syncMeta{}, err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)
	if strings.TrimSpace(etag) != "" {
		req.Header.Set("If-None-Match", strings.TrimSpace(etag))
	}
	if strings.TrimSpace(lastModified) != "" {
		req.Header.Set("If-Modified-Since", strings.TrimSpace(lastModified))
	}
	resp, err := s.metaClient().Do(req)
	if err != nil {
		return nil, syncMeta{}, err
	}
	defer resp.Body.Close()
	meta := syncMeta{
		etag:         strings.TrimSpace(resp.Header.Get("ETag")),
		lastModified: strings.TrimSpace(resp.Header.Get("Last-Modified")),
	}
	if resp.StatusCode == http.StatusNotModified {
		meta.notModified = true
		return nil, meta, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, syncMeta{}, fmt.Errorf("请求失败: HTTP %d (%s)", resp.StatusCode, rawURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	return data, meta, err
}

func (s *Service) fetchBytesConditionalWithMirrorFallback(ctx context.Context, rawURL string, maxBytes int64, etag, lastModified string) ([]byte, syncMeta, error) {
	mirrored := ApplyGitHubMirror(rawURL, s.settings.GetCatalogGitHubMirror())
	data, meta, err := s.fetchBytesConditional(ctx, mirrored, maxBytes, etag, lastModified)
	if err == nil || mirrored == rawURL || errors.Is(err, context.Canceled) {
		return data, meta, err
	}
	logger.Warn("镜像拉取失败，自动回退直连 (%s -> %s): %v", mirrored, rawURL, err)
	return s.fetchBytesConditional(ctx, rawURL, maxBytes, etag, lastModified)
}

func (s *Service) downloadConditionalWithMirrorFallback(
	ctx context.Context,
	rawURL, mirrorPrefix, dstPath, etag, lastModified string,
	onProgress func(downloaded, total int64),
) (syncMeta, error) {
	tryDownload := func(targetURL string) (syncMeta, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return syncMeta{}, err
		}
		req.Header.Set("User-Agent", "CarryDock/"+version.Version)
		if strings.TrimSpace(etag) != "" {
			req.Header.Set("If-None-Match", strings.TrimSpace(etag))
		}
		if strings.TrimSpace(lastModified) != "" {
			req.Header.Set("If-Modified-Since", strings.TrimSpace(lastModified))
		}
		resp, err := s.downloadClient().Do(req)
		if err != nil {
			return syncMeta{}, err
		}
		defer resp.Body.Close()

		meta := syncMeta{
			etag:         strings.TrimSpace(resp.Header.Get("ETag")),
			lastModified: strings.TrimSpace(resp.Header.Get("Last-Modified")),
		}
		if resp.StatusCode == http.StatusNotModified {
			meta.notModified = true
			return meta, nil
		}
		if resp.StatusCode != http.StatusOK {
			return syncMeta{}, httpStatusError{statusCode: resp.StatusCode, url: targetURL}
		}

		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return syncMeta{}, err
		}
		const progressEmitInterval = 80 * time.Millisecond
		buf := make([]byte, 32*1024)
		var received, lastEmitted int64
		var lastEmit time.Time
		total := resp.ContentLength
		for {
			if err := ctx.Err(); err != nil {
				_ = out.Close()
				_ = os.Remove(dstPath)
				return syncMeta{}, err
			}
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				if _, wErr := out.Write(buf[:n]); wErr != nil {
					_ = out.Close()
					_ = os.Remove(dstPath)
					return syncMeta{}, wErr
				}
				received += int64(n)
				if onProgress != nil {
					now := time.Now()
					if lastEmit.IsZero() || now.Sub(lastEmit) >= progressEmitInterval || (total > 0 && received >= total) {
						onProgress(received, total)
						lastEmit = now
						lastEmitted = received
					}
				}
			}
			if readErr == io.EOF {
				if onProgress != nil && received > lastEmitted {
					onProgress(received, total)
				}
				break
			}
			if readErr != nil {
				_ = out.Close()
				_ = os.Remove(dstPath)
				return syncMeta{}, fmt.Errorf("读取同步数据流失败: %w", readErr)
			}
		}
		if err := out.Close(); err != nil {
			_ = os.Remove(dstPath)
			return syncMeta{}, err
		}
		return meta, nil
	}

	mirrored := ApplyGitHubMirror(rawURL, mirrorPrefix)
	meta, err := tryDownload(mirrored)
	if err == nil || mirrored == rawURL || errors.Is(err, context.Canceled) {
		return meta, err
	}
	logger.Warn("镜像同步失败，自动回退直连 (%s -> %s): %v", mirrored, rawURL, err)
	return tryDownload(rawURL)
}

func isHTTPURL(raw string) bool {
	l := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://")
}

func looksLikeGitHubSlug(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, `\`) || strings.Contains(s, ":") || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "/") {
		return false
	}
	return strings.Count(s, "/") == 1
}
