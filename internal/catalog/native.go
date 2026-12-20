package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"carrydock/internal/archive"
)

// ParseNativePackage 解析并校验单个 CarryDock 原生清单（*.cdpkg.json）。
func ParseNativePackage(data []byte, originRef string) (PackageManifest, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return PackageManifest{}, fmt.Errorf("软件清单内容为空")
	}
	var pkg PackageManifest
	if err := json.Unmarshal(trimmed, &pkg); err != nil {
		return PackageManifest{}, fmt.Errorf("解析 CarryDock 清单失败: %w", err)
	}
	if err := ValidateNativePackage(&pkg); err != nil {
		return PackageManifest{}, err
	}
	if pkg.Compat == nil {
		pkg.Compat = &CompatReport{
			OriginFormat: SourceKindNative,
			OriginRef:    originRef,
			Status:       CompatStatusFull,
		}
	} else {
		if pkg.Compat.OriginFormat == "" {
			pkg.Compat.OriginFormat = SourceKindNative
		}
		if pkg.Compat.OriginRef == "" {
			pkg.Compat.OriginRef = originRef
		}
		if pkg.Compat.Status == "" {
			pkg.Compat.Status = CompatStatusFull
		}
	}
	return pkg, nil
}

// ValidateNativePackage 校验并规范化 CarryDock 原生清单的必填字段、版本号与路径安全边界。
func ValidateNativePackage(pkg *PackageManifest) error {
	if pkg == nil {
		return fmt.Errorf("软件清单为空")
	}
	if pkg.SchemaVersion == 0 {
		return fmt.Errorf("缺少 schemaVersion 字段（当前支持 v%d）", CurrentSchemaVersion)
	}
	if pkg.SchemaVersion > CurrentSchemaVersion {
		return fmt.Errorf("不支持的清单规范版本 v%d（当前 CarryDock 仅支持 v%d，请升级软件）", pkg.SchemaVersion, CurrentSchemaVersion)
	}
	pkg.ID = strings.TrimSpace(pkg.ID)
	if err := ValidatePackageID(pkg.ID); err != nil {
		return err
	}
	pkg.Name = strings.TrimSpace(pkg.Name)
	if pkg.Name == "" {
		return fmt.Errorf("软件包缺少 name 字段")
	}

	validFiles := 0
	for arch, grp := range pkg.Artifacts {
		switch arch {
		case "amd64", "386", "arm64", "any":
		default:
			return fmt.Errorf("不支持的目标架构键: %q", arch)
		}
		for i := range grp.Files {
			f := &grp.Files[i]
			f.URL = strings.TrimSpace(f.URL)
			if f.URL == "" {
				return fmt.Errorf("架构 %s 的第 %d 个构建物缺少 url", arch, i+1)
			}
			u, err := url.Parse(StripURLFragment(f.URL))
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				return fmt.Errorf("架构 %s 的构建物 URL 无效（仅支持 http/https）: %q", arch, f.URL)
			}
			if strings.TrimSpace(f.Filename) == "" {
				f.Filename = InferFilenameFromURL(f.URL)
			}
			if f.ExtractDir != "" {
				if _, ok := cleanRelativeManifestPath(f.ExtractDir); !ok {
					return fmt.Errorf("非法的 extractDir 相对路径: %q", f.ExtractDir)
				}
			}
			if f.ExtractTo != "" {
				if _, ok := cleanRelativeManifestPath(f.ExtractTo); !ok {
					return fmt.Errorf("非法的 extractTo 相对路径: %q", f.ExtractTo)
				}
			}
			if f.Size < 0 {
				return fmt.Errorf("构建物 %q 的 size 不能为负数", f.URL)
			}
			validFiles++
		}
		pkg.Artifacts[arch] = grp
	}
	if validFiles == 0 && pkg.EffectiveCompatStatus() != CompatStatusUnsupported {
		return fmt.Errorf("软件包 %q 未声明任何可下载的 artifacts", pkg.ID)
	}

	if pkg.Executables.Main != "" {
		if clean, ok := cleanRelativeManifestPath(pkg.Executables.Main); ok {
			pkg.Executables.Main = clean
		} else {
			return fmt.Errorf("非法的 executables.main 相对路径: %q", pkg.Executables.Main)
		}
	}
	for i := range pkg.Persist {
		clean, ok := cleanRelativeManifestPath(pkg.Persist[i].Path)
		if !ok {
			return fmt.Errorf("非法的 persist 相对路径: %q", pkg.Persist[i].Path)
		}
		pkg.Persist[i].Path = clean
	}
	for i := range pkg.FirstInstall {
		clean, ok := cleanRelativeManifestPath(pkg.FirstInstall[i].Path)
		if !ok {
			return fmt.Errorf("非法的 firstInstall 相对路径: %q", pkg.FirstInstall[i].Path)
		}
		pkg.FirstInstall[i].Path = clean
		kind := strings.ToLower(strings.TrimSpace(pkg.FirstInstall[i].Kind))
		if kind != "dir" && kind != "file" {
			return fmt.Errorf("firstInstall.kind 必须为 dir 或 file: %q", pkg.FirstInstall[i].Kind)
		}
		pkg.FirstInstall[i].Kind = kind
	}
	if pkg.Launch.PortableData != nil && strings.TrimSpace(pkg.Launch.PortableData.Dir) != "" {
		rawDir := strings.TrimSpace(pkg.Launch.PortableData.Dir)
		clean, ok := cleanRelativeManifestPath(rawDir)
		if !ok || strings.ContainsRune(rawDir, '%') {
			return fmt.Errorf("非法的 launch.portableData.dir 相对路径: %q", pkg.Launch.PortableData.Dir)
		}
		pkg.Launch.PortableData.Dir = clean
	}
	return nil
}

// ParseNativeCatalogIndex 解析软件库汇总索引（catalog.json）。
func ParseNativeCatalogIndex(data []byte) (CatalogIndex, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return CatalogIndex{}, fmt.Errorf("软件库索引内容为空")
	}
	var idx CatalogIndex
	if err := json.Unmarshal(trimmed, &idx); err != nil {
		return CatalogIndex{}, fmt.Errorf("解析 catalog.json 失败: %w", err)
	}
	if idx.SchemaVersion == 0 {
		return CatalogIndex{}, fmt.Errorf("catalog.json 缺少 schemaVersion 字段")
	}
	if idx.SchemaVersion > CurrentSchemaVersion {
		return CatalogIndex{}, fmt.Errorf("不支持的软件库索引版本 v%d（当前仅支持 v%d）", idx.SchemaVersion, CurrentSchemaVersion)
	}
	idx.ID = strings.TrimSpace(idx.ID)
	if idx.ID == "" {
		idx.ID = "custom-catalog"
	}
	idx.Name = strings.TrimSpace(idx.Name)
	if idx.Name == "" {
		idx.Name = idx.ID
	}
	for i := range idx.Packages {
		entry := &idx.Packages[i]
		entry.ID = strings.TrimSpace(entry.ID)
		entry.Name = strings.TrimSpace(entry.Name)
		if entry.Package != nil {
			if err := ValidateNativePackage(entry.Package); err != nil {
				return CatalogIndex{}, fmt.Errorf("索引内联包 %q 校验失败: %w", entry.ID, err)
			}
			if entry.ID == "" {
				entry.ID = entry.Package.ID
			}
			if entry.Name == "" {
				entry.Name = entry.Package.Name
			}
			if entry.Version == "" {
				entry.Version = entry.Package.Version
			}
			if len(entry.Architectures) == 0 {
				entry.Architectures = entry.Package.AvailableArchitectures()
			}
			if entry.Size <= 0 {
				entry.Size = entry.Package.EstimateSize("")
			}
			if entry.CompatStatus == "" {
				entry.CompatStatus = entry.Package.EffectiveCompatStatus()
			}
		}
		if entry.Size < 0 {
			entry.Size = 0
		}
		if entry.CompatStatus == "" {
			entry.CompatStatus = CompatStatusFull
		}
	}
	return idx, nil
}

// LoadNativeCatalogFromDir 从本地目录加载原生软件库（支持 catalog.json 或直接扫描 *.cdpkg.json）。
func LoadNativeCatalogFromDir(dir string) (CatalogIndex, error) {
	catalogPath := filepath.Join(dir, "catalog.json")
	if raw, err := os.ReadFile(catalogPath); err == nil {
		idx, parseErr := ParseNativeCatalogIndex(raw)
		if parseErr != nil {
			return CatalogIndex{}, parseErr
		}
		// 顺便尝试内联解析本地相对 manifest 路径，便于离线缓存秒开
		for i := range idx.Packages {
			if idx.Packages[i].Package != nil || strings.TrimSpace(idx.Packages[i].Manifest) == "" {
				continue
			}
			ref := strings.TrimSpace(idx.Packages[i].Manifest)
			if strings.HasPrefix(strings.ToLower(ref), "http://") || strings.HasPrefix(strings.ToLower(ref), "https://") {
				continue
			}
			if localPath, ok := archive.SafeJoin(dir, ref); ok {
				if pkgRaw, readErr := os.ReadFile(localPath); readErr == nil {
					if pkg, pkgErr := ParseNativePackage(pkgRaw, localPath); pkgErr == nil {
						idx.Packages[i] = pkg.ToCatalogEntry(true)
					}
				}
			}
		}
		return idx, nil
	}

	// 无 catalog.json 时扫描目录及 packages/ 子目录中的 *.cdpkg.json
	var packages []CatalogEntry
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".cdpkg.json") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		pkg, err := ParseNativePackage(raw, p)
		if err != nil {
			return nil
		}
		packages = append(packages, pkg.ToCatalogEntry(true))
		return nil
	})
	if err != nil {
		return CatalogIndex{}, err
	}
	if len(packages) == 0 {
		return CatalogIndex{}, fmt.Errorf("目录中未找到 catalog.json 或任何有效 *.cdpkg.json 文件")
	}
	base := filepath.Base(filepath.Clean(dir))
	return CatalogIndex{
		SchemaVersion: CurrentSchemaVersion,
		ID:            SanitizePackageID(base),
		Name:          base,
		Packages:      packages,
	}, nil
}

// LoadNativeCatalogFromZip 从本地离线 .zip 包加载原生软件库（支持根目录或单层前缀目录下的 catalog.json 与 *.cdpkg.json）。
func LoadNativeCatalogFromZip(zipPath string) (CatalogIndex, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return CatalogIndex{}, fmt.Errorf("打开原生离线软件库 ZIP 失败: %w", err)
	}
	defer zr.Close()

	entriesByPath := make(map[string]*zip.File, len(zr.File))
	var catalogFile *zip.File
	var catalogPrefix string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, `\`, "/")), "/")
		entriesByPath[strings.ToLower(norm)] = f
		if strings.EqualFold(path.Base(norm), "catalog.json") {
			if catalogFile == nil || strings.Count(norm, "/") < strings.Count(catalogFile.Name, "/") {
				catalogFile = f
				dir := path.Dir(norm)
				if dir == "." {
					catalogPrefix = ""
				} else {
					catalogPrefix = dir + "/"
				}
			}
		}
	}

	readZipEntry := func(f *zip.File) ([]byte, error) {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 16<<20))
	}

	if catalogFile != nil {
		raw, err := readZipEntry(catalogFile)
		if err != nil {
			return CatalogIndex{}, err
		}
		idx, err := ParseNativeCatalogIndex(raw)
		if err != nil {
			return CatalogIndex{}, err
		}
		for i := range idx.Packages {
			if idx.Packages[i].Package != nil || strings.TrimSpace(idx.Packages[i].Manifest) == "" {
				continue
			}
			ref := strings.TrimSpace(idx.Packages[i].Manifest)
			if strings.HasPrefix(strings.ToLower(ref), "http://") || strings.HasPrefix(strings.ToLower(ref), "https://") {
				continue
			}
			cleanRef, ok := cleanRelativeManifestPath(ref)
			if !ok {
				continue
			}
			key := strings.ToLower(catalogPrefix + cleanRef)
			if zf, exists := entriesByPath[key]; exists {
				if pkgRaw, rErr := readZipEntry(zf); rErr == nil {
					if pkg, pErr := ParseNativePackage(pkgRaw, zipPath+"#"+cleanRef); pErr == nil {
						idx.Packages[i] = pkg.ToCatalogEntry(true)
					}
				}
			}
		}
		return idx, nil
	}

	var packages []CatalogEntry
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(f.Name), ".cdpkg.json") {
			continue
		}
		raw, err := readZipEntry(f)
		if err != nil {
			continue
		}
		pkg, err := ParseNativePackage(raw, zipPath+"#"+f.Name)
		if err != nil {
			continue
		}
		packages = append(packages, pkg.ToCatalogEntry(true))
	}
	if len(packages) == 0 {
		return CatalogIndex{}, fmt.Errorf("ZIP 中未找到 catalog.json 或任何有效 *.cdpkg.json")
	}
	base := archive.StripArchiveExtension(zipPath)
	return CatalogIndex{
		SchemaVersion: CurrentSchemaVersion,
		ID:            SanitizePackageID(base),
		Name:          base,
		Packages:      packages,
	}, nil
}

// MarshalPackageJSON 将任意 PackageManifest（含 Scoop/SPS 转换结果）格式化输出为标准 CarryDock .cdpkg.json。
// 导出时会剥离运行时 Compat 诊断字段，保证输出符合 cdpkg.v1.schema.json。
func MarshalPackageJSON(pkg PackageManifest) ([]byte, error) {
	clean := pkg
	clean.SchemaVersion = CurrentSchemaVersion
	clean.Compat = nil
	if clean.ID == "" {
		clean.ID = SanitizePackageID(clean.Name)
	}
	return json.MarshalIndent(clean, "", "  ")
}

func cleanRelativeManifestPath(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	s = strings.ReplaceAll(s, `\`, "/")
	if strings.HasPrefix(s, "/") || strings.ContainsAny(s, `:*?"<>|`) {
		return "", false
	}
	parts := strings.Split(strings.Trim(s, "/"), "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", false
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, "/"), true
}
