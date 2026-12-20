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

// Store 负责持久化管理 data/catalogs/sources.json 与各源编译后的离线索引缓存。
type Store struct {
	mu          sync.Mutex
	rootDir     string
	sourcesPath string
	lockPath    string
	cacheDir    string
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
	return nil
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
