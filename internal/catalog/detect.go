package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DetectedKind 表示本地拖入文件的软件库类型识别结果。
type DetectedKind int

const (
	DetectedNone DetectedKind = iota
	DetectedNativePackage
	DetectedNativeCatalog
	DetectedNativeCatalogZip
	DetectedScoopManifest
	DetectedScoopBucketZip
	DetectedSPSManifest
	DetectedSPSZip
	DetectedBundle
)

// DetectedResult 封装本地拖入文件的识别结论与可选预解析结果。
type DetectedResult struct {
	Kind       DetectedKind
	SourceKind string
	Path       string
	Label      string
	Package    *PackageManifest
	Bundle     *InstallBundle
	Err        error
}

// IsPackage 判断是否为可直接拉起安装弹窗的单软件包清单。
func (r DetectedResult) IsPackage() bool {
	return r.Kind == DetectedNativePackage || r.Kind == DetectedScoopManifest || r.Kind == DetectedSPSManifest
}

// IsBundle 判断是否为可一键批量恢复的软件库装机清单。
func (r DetectedResult) IsBundle() bool {
	return r.Kind == DetectedBundle
}

// IsCatalogSource 判断是否为可添加为本地软件库源的文件或压缩包。
func (r DetectedResult) IsCatalogSource() bool {
	return r.Kind == DetectedNativeCatalog ||
		r.Kind == DetectedNativeCatalogZip ||
		r.Kind == DetectedScoopBucketZip ||
		r.Kind == DetectedSPSZip
}

// DetectLocalFile 轻量识别本地文件是否属于 CarryDock 清单、Scoop 清单、SPS 清单或离线软件库包。
// 对于普通便携软件压缩包返回 DetectedNone，确保不干扰原有拖拽安装流程。
func DetectLocalFile(filePath string) DetectedResult {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	if clean == "" {
		return DetectedResult{Kind: DetectedNone}
	}
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() {
		return DetectedResult{Kind: DetectedNone}
	}

	lowerName := strings.ToLower(filepath.Base(clean))
	ext := strings.ToLower(filepath.Ext(clean))

	switch {
	case ext == ".sps":
		raw, err := os.ReadFile(clean)
		if err != nil {
			return DetectedResult{Kind: DetectedSPSManifest, SourceKind: SourceKindSPS, Path: clean, Err: err}
		}
		pkg, err := ParseSPSManifest(raw, filepath.Base(clean), clean)
		if err != nil {
			return DetectedResult{Kind: DetectedSPSManifest, SourceKind: SourceKindSPS, Path: clean, Err: err}
		}
		return DetectedResult{
			Kind:       DetectedSPSManifest,
			SourceKind: SourceKindSPS,
			Path:       clean,
			Label:      pkg.Name,
			Package:    &pkg,
		}

	case strings.HasSuffix(lowerName, ".cdpkg.json"):
		raw, err := os.ReadFile(clean)
		if err != nil {
			return DetectedResult{Kind: DetectedNativePackage, SourceKind: SourceKindNative, Path: clean, Err: err}
		}
		pkg, err := ParseNativePackage(raw, clean)
		if err != nil {
			return DetectedResult{Kind: DetectedNativePackage, SourceKind: SourceKindNative, Path: clean, Err: err}
		}
		return DetectedResult{
			Kind:       DetectedNativePackage,
			SourceKind: SourceKindNative,
			Path:       clean,
			Label:      pkg.Name,
			Package:    &pkg,
		}

	case ext == ".json":
		return detectJSONFile(clean, lowerName)

	case ext == ".zip":
		return detectZipCatalog(clean)
	}

	return DetectedResult{Kind: DetectedNone}
}

func detectJSONFile(filePath, lowerName string) DetectedResult {
	// 限制读取大小，避免误读超大无关 JSON
	info, err := os.Stat(filePath)
	if err != nil || info.Size() > 16<<20 {
		return DetectedResult{Kind: DetectedNone}
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return DetectedResult{Kind: DetectedNone}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return DetectedResult{Kind: DetectedNone}
	}

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return DetectedResult{Kind: DetectedNone}
	}

	if _, hasSchemaVer := probe["schemaVersion"]; hasSchemaVer {
		if rawKind, hasKind := probe["kind"]; hasKind {
			var k string
			if json.Unmarshal(rawKind, &k) == nil && k == BundleKind {
				bundle, parseErr := ParseInstallBundle(trimmed)
				res := DetectedResult{
					Kind:       DetectedBundle,
					SourceKind: SourceKindNative,
					Path:       filePath,
					Label:      filepath.Base(filePath),
					Err:        parseErr,
				}
				if parseErr == nil {
					res.Bundle = &bundle
				}
				return res
			}
		}
		if strings.HasSuffix(lowerName, ".cdbundle.json") {
			bundle, parseErr := ParseInstallBundle(trimmed)
			res := DetectedResult{
				Kind:       DetectedBundle,
				SourceKind: SourceKindNative,
				Path:       filePath,
				Label:      filepath.Base(filePath),
				Err:        parseErr,
			}
			if parseErr == nil {
				res.Bundle = &bundle
			}
			return res
		}
		if _, hasPackages := probe["packages"]; hasPackages || lowerName == "catalog.json" {
			idx, parseErr := ParseNativeCatalogIndex(trimmed)
			return DetectedResult{
				Kind:       DetectedNativeCatalog,
				SourceKind: SourceKindNative,
				Path:       filePath,
				Label:      idx.Name,
				Err:        parseErr,
			}
		}
		if _, hasArtifacts := probe["artifacts"]; hasArtifacts {
			pkg, parseErr := ParseNativePackage(trimmed, filePath)
			res := DetectedResult{
				Kind:       DetectedNativePackage,
				SourceKind: SourceKindNative,
				Path:       filePath,
				Err:        parseErr,
			}
			if parseErr == nil {
				res.Label = pkg.Name
				res.Package = &pkg
			}
			return res
		}
	}

	// 探测是否为 Scoop 清单（必须同时具备 version 以及 url/architecture 之一）
	_, hasVersion := probe["version"]
	_, hasURL := probe["url"]
	_, hasArch := probe["architecture"]
	if hasVersion && (hasURL || hasArch) {
		pkg, parseErr := ParseScoopManifest(trimmed, filepath.Base(filePath), filePath)
		if parseErr == nil {
			return DetectedResult{
				Kind:       DetectedScoopManifest,
				SourceKind: SourceKindScoop,
				Path:       filePath,
				Label:      pkg.Name,
				Package:    &pkg,
			}
		}
	}

	return DetectedResult{Kind: DetectedNone}
}

func detectZipCatalog(zipPath string) DetectedResult {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return DetectedResult{Kind: DetectedNone}
	}
	defer zr.Close()

	var hasCatalogJSON bool
	var cdpkgCount int
	var spsCount int
	var bucketJSONCount int
	var exeCount int

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.ToLower(strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, `\`, "/")), "/"))
		base := path.Base(norm)
		switch {
		case base == "catalog.json" && strings.Count(norm, "/") <= 1:
			hasCatalogJSON = true
		case strings.HasSuffix(base, ".cdpkg.json"):
			cdpkgCount++
		case strings.HasSuffix(base, ".sps"):
			spsCount++
		case strings.HasSuffix(base, ".json") && (strings.HasPrefix(norm, "bucket/") || strings.Contains(norm, "/bucket/")):
			bucketJSONCount++
		case strings.HasSuffix(base, ".exe"):
			exeCount++
		}
	}

	// 若 ZIP 包含真实可执行文件且不是明确的 catalog.json / .sps 索引包，优先保留给普通绿色软件安装流程
	baseLabel := strings.TrimSuffix(filepath.Base(zipPath), filepath.Ext(zipPath))
	if hasCatalogJSON || (cdpkgCount > 0 && exeCount == 0) {
		return DetectedResult{
			Kind:       DetectedNativeCatalogZip,
			SourceKind: SourceKindNative,
			Path:       zipPath,
			Label:      baseLabel,
		}
	}
	if spsCount > 0 && exeCount == 0 {
		return DetectedResult{
			Kind:       DetectedSPSZip,
			SourceKind: SourceKindSPS,
			Path:       zipPath,
			Label:      baseLabel,
		}
	}
	if bucketJSONCount > 0 && exeCount == 0 {
		return DetectedResult{
			Kind:       DetectedScoopBucketZip,
			SourceKind: SourceKindScoop,
			Path:       zipPath,
			Label:      baseLabel,
		}
	}
	return DetectedResult{Kind: DetectedNone}
}
