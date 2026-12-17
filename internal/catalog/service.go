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
	return &http.Client{
		Transport: netproxy.Transport(),
	}
}

// ListSources 返回所有软件库源（含内置可选预设）。
func (s *Service) ListSources() ([]SourceConfig, error) {
	return s.store.LoadSources()
}

// SaveSource 新增或更新一个软件库源配置；启用相对路径模式时自动将同盘本地路径转为相对路径。
func (s *Service) SaveSource(src SourceConfig) (SourceConfig, error) {
	if !src.Preset && isLocalSourceLocation(src.Kind, src.Location) && s.settings.GetUseRelativePaths() {
		formatted, _ := settings.FormatPathForMode(s.settings.BaseDir(), src.Location, true)
		src.Location = formatted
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

// SyncSource 刷新指定软件库源并将解析结果编译为本地轻量离线索引缓存。
func (s *Service) SyncSource(ctx context.Context, sourceID string) (CachedCatalog, error) {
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

	var idx CatalogIndex
	var baseRef string
	var syncErr error

	switch target.Kind {
	case SourceKindNative:
		idx, baseRef, syncErr = s.syncNativeSource(ctx, *target)
	case SourceKindScoop:
		idx, baseRef, syncErr = s.syncScoopSource(ctx, *target)
	case SourceKindSPS:
		idx, baseRef, syncErr = s.syncSPSSource(*target)
	default:
		syncErr = fmt.Errorf("不支持的软件库源类型: %s", target.Kind)
	}

	if syncErr != nil {
		target.LastError = syncErr.Error()
		_, _ = s.store.UpsertSource(*target)
		return CachedCatalog{}, syncErr
	}

	now := time.Now().UTC()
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

	target.LastSyncedAt = now.Format(time.RFC3339)
	target.LastError = ""
	target.PackageCount = len(idx.Packages)
	if _, err := s.store.UpsertSource(*target); err != nil {
		logger.Warn("更新软件库源同步状态失败 (%s): %v", target.ID, err)
	}
	logger.Info("同步软件库源完成: id=%s, kind=%s, packages=%d", target.ID, target.Kind, len(idx.Packages))
	return cached, nil
}

// SyncAllEnabled 并发同步全部已启用的软件库源（有界并发并支持取消），返回每个失败源的错误映射。
func (s *Service) SyncAllEnabled(ctx context.Context) map[string]error {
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
			if _, syncErr := s.SyncSource(ctx, id); syncErr != nil {
				mu.Lock()
				errs[id] = syncErr
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errs
}

func (s *Service) syncNativeSource(ctx context.Context, src SourceConfig) (CatalogIndex, string, error) {
	loc := strings.TrimSpace(src.Location)
	if loc == "" {
		return CatalogIndex{}, "", errors.New("软件库位置不能为空")
	}
	if isHTTPURL(loc) {
		rawURL := ApplyGitHubMirror(loc, s.settings.GetCatalogGitHubMirror())
		data, err := s.fetchBytes(ctx, rawURL, 32<<20)
		if err != nil {
			return CatalogIndex{}, "", err
		}
		idx, err := ParseNativeCatalogIndex(data)
		if err != nil {
			return CatalogIndex{}, "", err
		}
		return idx, loc, nil
	}

	resolved := s.settings.ResolvePath(loc)
	info, err := os.Stat(resolved)
	if err != nil {
		return CatalogIndex{}, "", fmt.Errorf("无法访问本地软件库路径: %w", err)
	}
	if info.IsDir() {
		idx, err := LoadNativeCatalogFromDir(resolved)
		return idx, resolved, err
	}
	if strings.HasSuffix(strings.ToLower(resolved), ".zip") {
		idx, err := LoadNativeCatalogFromZip(resolved)
		return idx, resolved, err
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return CatalogIndex{}, "", err
	}
	idx, err := ParseNativeCatalogIndex(raw)
	return idx, filepath.Dir(resolved), err
}

func (s *Service) syncScoopSource(ctx context.Context, src SourceConfig) (CatalogIndex, string, error) {
	loc := strings.TrimSpace(src.Location)
	if loc == "" {
		return CatalogIndex{}, "", errors.New("Scoop Bucket 位置不能为空")
	}

	// 本地路径优先判定
	if !isHTTPURL(loc) && !looksLikeGitHubSlug(loc) {
		resolved := s.settings.ResolvePath(loc)
		info, err := os.Stat(resolved)
		if err != nil {
			return CatalogIndex{}, "", fmt.Errorf("无法访问本地 Scoop 路径: %w", err)
		}
		if info.IsDir() {
			idx, err := LoadScoopBucketFromDir(resolved, src.Name)
			return idx, resolved, err
		}
		if strings.HasSuffix(strings.ToLower(resolved), ".zip") {
			idx, err := LoadScoopBucketFromZip(resolved, src.Name)
			return idx, resolved, err
		}
		return CatalogIndex{}, "", fmt.Errorf("本地 Scoop 源需为目录或 .zip 压缩包: %s", resolved)
	}

	zipURL := ResolveScoopZipballURL(loc, src.Branch)
	downloadURL := ApplyGitHubMirror(zipURL, s.settings.GetCatalogGitHubMirror())
	tmpFile, err := os.CreateTemp("", "carrydock_scoop_*.zip")
	if err != nil {
		return CatalogIndex{}, "", err
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	dlCtx, cancel := context.WithTimeout(ctx, syncDownloadTimeout)
	defer cancel()
	if err := DownloadFileWithHash(dlCtx, s.downloadClient(), downloadURL, tmpPath, "", nil); err != nil {
		return CatalogIndex{}, "", fmt.Errorf("下载 Scoop Bucket 失败: %w", err)
	}
	idx, err := LoadScoopBucketFromZip(tmpPath, src.Name)
	return idx, zipURL, err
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

			items = append(items, CatalogListItem{
				SourceID:           src.ID,
				SourceName:         src.Name,
				SourceKind:         src.Kind,
				Entry:              entry,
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

// ResolvePackage 获取条目的完整 PackageManifest（内联条目零网络直接返回，引用条目按需拉取解析）。
func (s *Service) ResolvePackage(ctx context.Context, sourceID string, entry CatalogEntry) (PackageManifest, error) {
	if entry.Package != nil {
		return *entry.Package, nil
	}
	manifestRef := strings.TrimSpace(entry.Manifest)
	if manifestRef == "" {
		return PackageManifest{}, fmt.Errorf("软件条目 %q 缺少清单定义", entry.Name)
	}
	if isHTTPURL(manifestRef) {
		rawURL := ApplyGitHubMirror(manifestRef, s.settings.GetCatalogGitHubMirror())
		data, err := s.fetchBytes(ctx, rawURL, 4<<20)
		if err != nil {
			return PackageManifest{}, err
		}
		return ParseNativePackage(data, manifestRef)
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
		rawURL := ApplyGitHubMirror(resolvedURL, s.settings.GetCatalogGitHubMirror())
		data, err := s.fetchBytes(ctx, rawURL, 4<<20)
		if err != nil {
			return PackageManifest{}, err
		}
		return ParseNativePackage(data, resolvedURL)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)
	resp, err := s.metaClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("请求失败: HTTP %d (%s)", resp.StatusCode, rawURL)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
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
