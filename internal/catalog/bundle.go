package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"carrydock/internal/model"
)

// BundleKind 标识 CarryDock 便携装机清单文件类型。
const BundleKind = "carrydock-bundle"

// BundleSource 描述装机清单中需要还原的远程/预设软件库源。
type BundleSource struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Location string `json:"location"`
	Branch   string `json:"branch,omitempty"`
	Preset   bool   `json:"preset,omitempty"`
}

// BundlePackage 描述装机清单中的单个软件条目（独立清单可内联 Manifest 以便跨机还原）。
type BundlePackage struct {
	SourceID  string           `json:"sourceId,omitempty"`
	PackageID string           `json:"packageId"`
	Name      string           `json:"name"`
	Version   string           `json:"version,omitempty"`
	Manifest  *PackageManifest `json:"manifest,omitempty"`
}

// InstallBundle 是 CarryDock 软件库装机清单（*.cdbundle.json），支持换机一键批量还原软件环境。
type InstallBundle struct {
	SchemaVersion int             `json:"schemaVersion"`
	Kind          string          `json:"kind"`
	ExportedAt    string          `json:"exportedAt,omitempty"`
	Sources       []BundleSource  `json:"sources,omitempty"`
	Packages      []BundlePackage `json:"packages"`
}

// BundleInstallTarget 表示装机清单中可立即加入后台安装队列的待恢复目标。
type BundleInstallTarget struct {
	SourceID   string
	SourceName string
	Entry      CatalogEntry
	Pkg        *PackageManifest
}

// BundleRestorePlan 汇总解析装机清单后的恢复计划。
type BundleRestorePlan struct {
	ToInstall        []BundleInstallTarget
	AlreadyInstalled []BundlePackage
	Missing          []BundlePackage
}

// MarshalBundleJSON 将装机清单格式化为标准 JSON。
func MarshalBundleJSON(bundle InstallBundle) ([]byte, error) {
	clean := bundle
	clean.SchemaVersion = CurrentSchemaVersion
	clean.Kind = BundleKind
	if clean.ExportedAt == "" {
		clean.ExportedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return json.MarshalIndent(clean, "", "  ")
}

// ParseInstallBundle 解析并校验装机清单（*.cdbundle.json）。
func ParseInstallBundle(data []byte) (InstallBundle, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return InstallBundle{}, errors.New("装机清单内容为空")
	}
	var bundle InstallBundle
	if err := json.Unmarshal(trimmed, &bundle); err != nil {
		return InstallBundle{}, fmt.Errorf("解析装机清单失败: %w", err)
	}
	if bundle.SchemaVersion == 0 {
		return InstallBundle{}, errors.New("装机清单缺少 schemaVersion 字段")
	}
	if bundle.SchemaVersion > CurrentSchemaVersion {
		return InstallBundle{}, fmt.Errorf("不支持的装机清单版本 v%d（当前仅支持 v%d）", bundle.SchemaVersion, CurrentSchemaVersion)
	}
	if bundle.Kind != "" && bundle.Kind != BundleKind {
		return InstallBundle{}, fmt.Errorf("不支持的清单类型: %q", bundle.Kind)
	}
	if len(bundle.Packages) == 0 {
		return InstallBundle{}, errors.New("装机清单中不包含任何软件包")
	}
	for i := range bundle.Packages {
		p := &bundle.Packages[i]
		p.PackageID = strings.TrimSpace(p.PackageID)
		p.SourceID = strings.TrimSpace(p.SourceID)
		p.Name = strings.TrimSpace(p.Name)
		if p.Manifest != nil {
			if err := ValidateNativePackage(p.Manifest); err != nil {
				return InstallBundle{}, fmt.Errorf("装机清单内联包 %q 无效: %w", p.PackageID, err)
			}
			if p.PackageID == "" {
				p.PackageID = p.Manifest.ID
			}
			if p.Name == "" {
				p.Name = p.Manifest.Name
			}
		}
		if p.PackageID == "" {
			return InstallBundle{}, fmt.Errorf("装机清单第 %d 个条目缺少 packageId", i+1)
		}
		if p.Name == "" {
			p.Name = p.PackageID
		}
	}
	return bundle, nil
}

// ExportBundle 将当前已托管且带有软件库元数据的软件导出为便携装机清单。
func (s *Service) ExportBundle(managed []model.Software) (InstallBundle, error) {
	sources, err := s.store.LoadSources()
	if err != nil {
		return InstallBundle{}, err
	}
	srcByID := make(map[string]SourceConfig, len(sources))
	for _, src := range sources {
		srcByID[src.ID] = src
	}

	usedSources := make(map[string]BundleSource)
	var packages []BundlePackage
	seenPkg := make(map[string]struct{})

	for _, sw := range managed {
		if sw.IsExternal || strings.TrimSpace(sw.CatalogPackageID) == "" {
			continue
		}
		pkgID := strings.TrimSpace(sw.CatalogPackageID)
		srcID := strings.TrimSpace(sw.CatalogSourceID)
		dedupeKey := strings.ToLower(srcID + "/" + pkgID)
		if _, dup := seenPkg[dedupeKey]; dup {
			continue
		}
		seenPkg[dedupeKey] = struct{}{}

		bp := BundlePackage{
			SourceID:  srcID,
			PackageID: pkgID,
			Name:      strings.TrimSpace(sw.Name),
			Version:   strings.TrimSpace(sw.CatalogVersion),
		}

		needInlineManifest := srcID == ""
		if srcID != "" {
			if src, ok := srcByID[srcID]; ok {
				if src.Preset || !isLocalSourceLocation(src.Kind, src.Location) {
					usedSources[src.ID] = BundleSource{
						ID:       src.ID,
						Name:     src.Name,
						Kind:     src.Kind,
						Location: src.Location,
						Branch:   src.Branch,
						Preset:   src.Preset,
					}
				} else {
					// 本地源在换机后通常不可达，尽量内联清单以便独立还原
					needInlineManifest = true
				}
			} else {
				needInlineManifest = true
			}
		}

		if needInlineManifest {
			if sp, err := s.store.LoadStandalonePackage(pkgID); err == nil {
				cp := sp
				cp.Compat = nil
				bp.Manifest = &cp
			} else if srcID != "" {
				if cached, cErr := s.store.LoadCache(srcID); cErr == nil {
					for _, e := range cached.Packages {
						if strings.EqualFold(e.ID, pkgID) && e.Package != nil {
							cp := *e.Package
							cp.Compat = nil
							bp.Manifest = &cp
							break
						}
					}
				}
			}
		}

		packages = append(packages, bp)
	}

	if len(packages) == 0 {
		return InstallBundle{}, errors.New("当前没有来自软件库的已安装软件可导出（可先在软件库详情中绑定版本或通过软件库安装）")
	}

	bundleSources := make([]BundleSource, 0, len(usedSources))
	for _, bs := range usedSources {
		bundleSources = append(bundleSources, bs)
	}
	slices.SortFunc(bundleSources, func(a, b BundleSource) int {
		return strings.Compare(a.ID, b.ID)
	})
	slices.SortFunc(packages, func(a, b BundlePackage) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return InstallBundle{
		SchemaVersion: CurrentSchemaVersion,
		Kind:          BundleKind,
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		Sources:       bundleSources,
		Packages:      packages,
	}, nil
}

// ApplyBundleSources 根据装机清单自动启用所需预设源或添加缺失的远程自定义源，返回需要同步的源 ID 列表。
func (s *Service) ApplyBundleSources(bundle InstallBundle) ([]string, error) {
	if len(bundle.Sources) == 0 {
		return nil, nil
	}
	existing, err := s.store.LoadSources()
	if err != nil {
		return nil, err
	}
	byID := make(map[string]SourceConfig, len(existing))
	for _, src := range existing {
		byID[src.ID] = src
	}

	var toSync []string
	for _, bs := range bundle.Sources {
		if strings.TrimSpace(bs.ID) == "" || strings.TrimSpace(bs.Location) == "" {
			continue
		}
		if cur, exists := byID[bs.ID]; exists {
			if !cur.Enabled {
				if _, err := s.SetSourceEnabled(cur.ID, true); err != nil {
					return toSync, err
				}
				toSync = append(toSync, cur.ID)
			} else if cur.LastSyncedAt == "" {
				toSync = append(toSync, cur.ID)
			}
			continue
		}
		// 仅自动添加远程源，跳过指向其他机器的本地路径
		if isLocalSourceLocation(bs.Kind, bs.Location) {
			continue
		}
		saved, err := s.SaveSource(SourceConfig{
			ID:       bs.ID,
			Name:     bs.Name,
			Kind:     bs.Kind,
			Location: bs.Location,
			Branch:   bs.Branch,
			Enabled:  true,
		})
		if err != nil {
			return toSync, err
		}
		toSync = append(toSync, saved.ID)
	}
	return toSync, nil
}

// PlanBundleRestore 结合当前已同步的软件库索引与本机已安装软件，生成装机清单恢复计划。
func (s *Service) PlanBundleRestore(bundle InstallBundle, managed []model.Software) (BundleRestorePlan, error) {
	items, err := s.ListCatalogItems(managed)
	if err != nil {
		return BundleRestorePlan{}, err
	}

	installedByPkg := make(map[string]bool)
	installedByName := make(map[string]bool)
	for _, sw := range managed {
		if sw.IsExternal {
			continue
		}
		if sw.CatalogPackageID != "" {
			installedByPkg[strings.ToLower(strings.TrimSpace(sw.CatalogPackageID))] = true
		}
		if sw.Name != "" {
			installedByName[strings.ToLower(strings.TrimSpace(sw.Name))] = true
		}
	}

	bySourcePkg := make(map[string]CatalogListItem, len(items))
	byPkg := make(map[string]CatalogListItem, len(items))
	for _, it := range items {
		pkgKey := strings.ToLower(it.Entry.ID)
		bySourcePkg[strings.ToLower(it.SourceID)+"/"+pkgKey] = it
		if _, exists := byPkg[pkgKey]; !exists {
			byPkg[pkgKey] = it
		}
	}

	var plan BundleRestorePlan
	for _, bp := range bundle.Packages {
		pkgKey := strings.ToLower(strings.TrimSpace(bp.PackageID))
		if installedByPkg[pkgKey] || (bp.Name != "" && installedByName[strings.ToLower(bp.Name)]) {
			plan.AlreadyInstalled = append(plan.AlreadyInstalled, bp)
			continue
		}

		// 优先从匹配源解析
		if bp.SourceID != "" {
			if it, ok := bySourcePkg[strings.ToLower(bp.SourceID)+"/"+pkgKey]; ok {
				plan.ToInstall = append(plan.ToInstall, BundleInstallTarget{
					SourceID:   it.SourceID,
					SourceName: it.SourceName,
					Entry:      it.Entry,
				})
				continue
			}
		}
		// 其次跨已启用源按包 ID 匹配
		if it, ok := byPkg[pkgKey]; ok {
			plan.ToInstall = append(plan.ToInstall, BundleInstallTarget{
				SourceID:   it.SourceID,
				SourceName: it.SourceName,
				Entry:      it.Entry,
			})
			continue
		}
		// 最后使用装机清单内联的独立 Manifest
		if bp.Manifest != nil {
			cp := *bp.Manifest
			plan.ToInstall = append(plan.ToInstall, BundleInstallTarget{
				SourceID:   "",
				SourceName: "Bundle",
				Entry:      cp.ToCatalogEntry(true),
				Pkg:        &cp,
			})
			continue
		}

		plan.Missing = append(plan.Missing, bp)
	}
	return plan, nil
}
