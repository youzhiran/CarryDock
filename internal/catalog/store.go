package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"carrydock/internal/winutil"
)

const (
	catalogDirName     = "catalogs"
	sourcesFileName    = "sources.json"
	sourcesLockName    = "sources.lock"
	cacheDirName       = "cache"
	PresetScoopMainID  = "scoop-main"
	PresetScoopExtraID = "scoop-extras"
)

// PresetSources 返回内置的可选推荐源预设（默认关闭，不主动联网轮询）。
func PresetSources() []SourceConfig {
	return []SourceConfig{
		{
			ID:       PresetScoopMainID,
			Name:     "Scoop Main",
			Kind:     SourceKindScoop,
			Location: "ScoopInstaller/Main",
			Branch:   "master",
			Enabled:  false,
			Preset:   true,
		},
		{
			ID:       PresetScoopExtraID,
			Name:     "Scoop Extras",
			Kind:     SourceKindScoop,
			Location: "ScoopInstaller/Extras",
			Branch:   "master",
			Enabled:  false,
			Preset:   true,
		},
	}
}

// CachedSizeEntry 记录单个软件包在本地探测或下载后缓存的安装包体积（字节）。
type CachedSizeEntry struct {
	Size      int64     `json:"size"`
	Version   string    `json:"version,omitempty"`
	Arch      string    `json:"arch,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Store 负责持久化管理 data/catalogs/sources.json 与各源编译后的离线索引缓存。
type Store struct {
	mu          sync.Mutex
	rootDir     string
	sourcesPath string
	lockPath    string
	cacheDir    string
	sizesLoaded bool
	sizes       map[string]CachedSizeEntry
}

// NewStore 在指定 CarryDock 程序数据目录（如 <baseDir>/data）下初始化软件库存储。
func NewStore(dataDir string) *Store {
	root := filepath.Join(filepath.Clean(dataDir), catalogDirName)
	return &Store{
		rootDir:     root,
		sourcesPath: filepath.Join(root, sourcesFileName),
		lockPath:    filepath.Join(root, sourcesLockName),
		cacheDir:    filepath.Join(root, cacheDirName),
	}
}

// LoadSources 加载全部软件库源（自动合并内置预设与用户自定义源）。
func (st *Store) LoadSources() ([]SourceConfig, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.loadSourcesLocked()
}

func (st *Store) loadSourcesLocked() ([]SourceConfig, error) {
	saved, err := st.readRawSourcesLocked()
	if err != nil {
		return nil, err
	}
	savedByID := make(map[string]SourceConfig, len(saved))
	for _, s := range saved {
		savedByID[s.ID] = s
	}

	presets := PresetSources()
	merged := make([]SourceConfig, 0, len(presets)+len(saved))
	seen := make(map[string]struct{}, len(presets)+len(saved))

	for _, preset := range presets {
		seen[preset.ID] = struct{}{}
		if cur, ok := savedByID[preset.ID]; ok {
			cur.Preset = true
			if cur.Name == "" {
				cur.Name = preset.Name
			}
			if cur.Kind == "" {
				cur.Kind = preset.Kind
			}
			if cur.Location == "" {
				cur.Location = preset.Location
			}
			if cur.Branch == "" {
				cur.Branch = preset.Branch
			}
			merged = append(merged, cur)
		} else {
			merged = append(merged, preset)
		}
	}
	for _, s := range saved {
		if _, exists := seen[s.ID]; exists {
			continue
		}
		seen[s.ID] = struct{}{}
		merged = append(merged, s)
	}
	return merged, nil
}

func (st *Store) readRawSourcesLocked() ([]SourceConfig, error) {
	raw, err := os.ReadFile(st.sourcesPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, nil
	}
	var list []SourceConfig
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("解析软件库源配置失败: %w", err)
	}
	return list, nil
}

// SaveSources 原子持久化全部软件库源列表。
func (st *Store) SaveSources(sources []SourceConfig) error {
	st.mu.Lock()
	defer st.mu.Unlock()

	return winutil.WithFileLock(st.lockPath, func() error {
		return atomicWriteJSON(st.sourcesPath, sources)
	})
}

// UpsertSource 新增或更新单个软件库源配置。
func (st *Store) UpsertSource(src SourceConfig) (SourceConfig, error) {
	st.mu.Lock()
	defer st.mu.Unlock()

	src.Name = strings.TrimSpace(src.Name)
	src.Kind = strings.ToLower(strings.TrimSpace(src.Kind))
	src.Location = strings.TrimSpace(src.Location)
	src.Branch = strings.TrimSpace(src.Branch)
	if src.ID == "" {
		src.ID = SanitizePackageID(src.Name)
		if src.ID == "package" {
			src.ID = SanitizePackageID(filepath.Base(src.Location))
		}
	}
	if src.Name == "" {
		src.Name = src.ID
	}

	var result SourceConfig
	err := winutil.WithFileLock(st.lockPath, func() error {
		list, err := st.loadSourcesLocked()
		if err != nil {
			return err
		}
		updated := false
		for i := range list {
			if list[i].ID == src.ID {
				src.Preset = list[i].Preset
				list[i] = src
				result = src
				updated = true
				break
			}
		}
		if !updated {
			// 避免与现有 ID 冲突
			baseID := src.ID
			for suffix := 2; hasSourceID(list, src.ID); suffix++ {
				src.ID = fmt.Sprintf("%s-%d", baseID, suffix)
			}
			list = append(list, src)
			result = src
		}
		return atomicWriteJSON(st.sourcesPath, list)
	})
	return result, err
}

// UpdateSourceSyncState 仅在文件锁内局部更新指定源的同步元数据，避免并发同步覆盖用户对名称/启用状态/路径的修改。
func (st *Store) UpdateSourceSyncState(sourceID string, update func(*SourceConfig)) error {
	st.mu.Lock()
	defer st.mu.Unlock()

	return winutil.WithFileLock(st.lockPath, func() error {
		list, err := st.loadSourcesLocked()
		if err != nil {
			return err
		}
		for i := range list {
			if list[i].ID == sourceID {
				update(&list[i])
				return atomicWriteJSON(st.sourcesPath, list)
			}
		}
		return nil
	})
}

// DeleteSource 删除自定义软件库源并清理其本地索引缓存（内置预设仅禁用并清缓存）。
func (st *Store) DeleteSource(sourceID string) error {
	st.mu.Lock()
	defer st.mu.Unlock()

	err := winutil.WithFileLock(st.lockPath, func() error {
		list, err := st.loadSourcesLocked()
		if err != nil {
			return err
		}
		kept := make([]SourceConfig, 0, len(list))
		for _, item := range list {
			if item.ID == sourceID {
				if item.Preset {
					item.Enabled = false
					item.LastSyncedAt = ""
					item.LastError = ""
					item.PackageCount = 0
					item.ETag = ""
					item.LastModified = ""
					kept = append(kept, item)
				}
				continue
			}
			kept = append(kept, item)
		}
		return atomicWriteJSON(st.sourcesPath, kept)
	})
	if err != nil {
		return err
	}
	_ = os.Remove(st.cacheFilePath(sourceID))
	_ = os.RemoveAll(st.manifestCacheDir(sourceID))
	st.deleteSourceSizesLocked(sourceID)
	return nil
}

func (st *Store) sizesFilePath() string {
	return filepath.Join(st.cacheDir, "sizes.json")
}

func SizeCacheKey(sourceID, pkgID string) string {
	src := strings.ToLower(strings.TrimSpace(sourceID))
	if src == "" {
		src = "_standalone"
	}
	return src + "/" + strings.ToLower(strings.TrimSpace(pkgID))
}

func (st *Store) ensureSizesLoadedLocked() {
	if st.sizesLoaded {
		return
	}
	st.sizesLoaded = true
	st.sizes = make(map[string]CachedSizeEntry)
	raw, err := os.ReadFile(st.sizesFilePath())
	if err != nil {
		return
	}
	var loaded map[string]CachedSizeEntry
	if json.Unmarshal(raw, &loaded) == nil && loaded != nil {
		st.sizes = loaded
	}
}

func (st *Store) deleteSourceSizesLocked(sourceID string) {
	if strings.TrimSpace(sourceID) == "" {
		return
	}
	st.ensureSizesLoadedLocked()
	prefix := strings.ToLower(strings.TrimSpace(sourceID)) + "/"
	changed := false
	for k := range st.sizes {
		if strings.HasPrefix(k, prefix) {
			delete(st.sizes, k)
			changed = true
		}
	}
	if changed {
		_ = atomicWriteJSON(st.sizesFilePath(), st.sizes)
	}
}

// LoadSizeMap 返回所有本地缓存的软件包体积快照（浅拷贝，并发安全）。
func (st *Store) LoadSizeMap() map[string]CachedSizeEntry {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.ensureSizesLoadedLocked()
	out := make(map[string]CachedSizeEntry, len(st.sizes))
	for k, v := range st.sizes {
		out[k] = v
	}
	return out
}

// GetPackageSize 查询本地缓存的软件包体积；若版本或架构均非空且不匹配则视为缓存失效。
func (st *Store) GetPackageSize(sourceID, pkgID, version, arch string) (int64, bool) {
	if strings.TrimSpace(pkgID) == "" {
		return 0, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.ensureSizesLoadedLocked()
	entry, ok := st.sizes[SizeCacheKey(sourceID, pkgID)]
	if !ok || entry.Size <= 0 {
		return 0, false
	}
	ver := strings.TrimSpace(version)
	if ver != "" && entry.Version != "" && !strings.EqualFold(ver, entry.Version) {
		return 0, false
	}
	wantArch := strings.ToLower(strings.TrimSpace(arch))
	if wantArch != "" && entry.Arch != "" && wantArch != strings.ToLower(entry.Arch) {
		return 0, false
	}
	return entry.Size, true
}

// SavePackageSize 记录并原子持久化单个软件包的探测或下载体积。
func (st *Store) SavePackageSize(sourceID, pkgID, version, arch string, size int64) error {
	if strings.TrimSpace(pkgID) == "" || size <= 0 {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.ensureSizesLoadedLocked()
	key := SizeCacheKey(sourceID, pkgID)
	ver := strings.TrimSpace(version)
	normArch := strings.ToLower(strings.TrimSpace(arch))
	if prev, ok := st.sizes[key]; ok && prev.Size == size && prev.Version == ver && prev.Arch == normArch {
		return nil
	}
	st.sizes[key] = CachedSizeEntry{
		Size:      size,
		Version:   ver,
		Arch:      normArch,
		UpdatedAt: time.Now().UTC(),
	}
	return atomicWriteJSON(st.sizesFilePath(), st.sizes)
}

func (st *Store) cacheFilePath(sourceID string) string {
	return filepath.Join(st.cacheDir, SanitizePackageID(sourceID)+".json")
}

func (st *Store) manifestCacheDir(sourceID string) string {
	return filepath.Join(st.cacheDir, "manifests", SanitizePackageID(sourceID))
}

func (st *Store) manifestCacheFilePath(sourceID, pkgID string) string {
	return filepath.Join(st.manifestCacheDir(sourceID), SanitizePackageID(pkgID)+".json")
}

type cachedManifestEntry struct {
	Version  string          `json:"version,omitempty"`
	CachedAt time.Time       `json:"cachedAt"`
	Manifest PackageManifest `json:"manifest"`
}

// SavePackageCache 将远程按需解析的单个软件包清单写入本地二级缓存。
func (st *Store) SavePackageCache(sourceID, pkgID, version string, pkg PackageManifest) error {
	if strings.TrimSpace(sourceID) == "" || strings.TrimSpace(pkgID) == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	entry := cachedManifestEntry{
		Version:  strings.TrimSpace(version),
		CachedAt: time.Now().UTC(),
		Manifest: pkg,
	}
	return atomicWriteJSON(st.manifestCacheFilePath(sourceID, pkgID), entry)
}

// LoadPackageCache 读取远程单包的本地二级缓存；返回解析后的清单与其缓存版本号。
func (st *Store) LoadPackageCache(sourceID, pkgID string) (PackageManifest, string, error) {
	if strings.TrimSpace(sourceID) == "" || strings.TrimSpace(pkgID) == "" {
		return PackageManifest{}, "", os.ErrNotExist
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	raw, err := os.ReadFile(st.manifestCacheFilePath(sourceID, pkgID))
	if err != nil {
		return PackageManifest{}, "", err
	}
	var entry cachedManifestEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return PackageManifest{}, "", err
	}
	return entry.Manifest, strings.TrimSpace(entry.Version), nil
}

// SaveCache 原子写入单个源编译后的本地索引缓存。
func (st *Store) SaveCache(cache CachedCatalog) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	return atomicWriteJSON(st.cacheFilePath(cache.SourceID), cache)
}

// LoadCache 读取单个源的本地索引缓存；不存在时返回 os.ErrNotExist。
func (st *Store) LoadCache(sourceID string) (CachedCatalog, error) {
	st.mu.Lock()
	defer st.mu.Unlock()

	raw, err := os.ReadFile(st.cacheFilePath(sourceID))
	if err != nil {
		return CachedCatalog{}, err
	}
	var cache CachedCatalog
	if err := json.Unmarshal(raw, &cache); err != nil {
		return CachedCatalog{}, err
	}
	return cache, nil
}

func (st *Store) standaloneDir() string {
	return filepath.Join(st.cacheDir, "standalone")
}

func (st *Store) standaloneFilePath(pkgID string) string {
	return filepath.Join(st.standaloneDir(), SanitizePackageID(pkgID)+".json")
}

// SaveStandalonePackage 持久化独立导入安装的单软件包清单（便于后续批量检查更新与装机清单导出）。
func (st *Store) SaveStandalonePackage(pkg PackageManifest) error {
	if strings.TrimSpace(pkg.ID) == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return atomicWriteJSON(st.standaloneFilePath(pkg.ID), pkg)
}

// LoadStandalonePackage 读取已保存的独立单软件包清单。
func (st *Store) LoadStandalonePackage(pkgID string) (PackageManifest, error) {
	if strings.TrimSpace(pkgID) == "" {
		return PackageManifest{}, os.ErrNotExist
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	raw, err := os.ReadFile(st.standaloneFilePath(pkgID))
	if err != nil {
		return PackageManifest{}, err
	}
	var pkg PackageManifest
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return PackageManifest{}, err
	}
	return pkg, nil
}

// ListStandalonePackages 返回所有已缓存的独立单软件包清单。
func (st *Store) ListStandalonePackages() ([]PackageManifest, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	entries, err := os.ReadDir(st.standaloneDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]PackageManifest, 0, len(entries))
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(st.standaloneDir(), de.Name()))
		if rErr != nil {
			continue
		}
		var pkg PackageManifest
		if json.Unmarshal(raw, &pkg) == nil && strings.TrimSpace(pkg.ID) != "" {
			out = append(out, pkg)
		}
	}
	return out, nil
}

func hasSourceID(list []SourceConfig, id string) bool {
	for _, s := range list {
		if s.ID == id {
			return true
		}
	}
	return false
}

func atomicWriteJSON(dstPath string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s.tmp.%d", dstPath, os.Getpid())
	if err := os.WriteFile(tmpPath, encoded, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return os.WriteFile(dstPath, encoded, 0o644)
	}
	return nil
}
