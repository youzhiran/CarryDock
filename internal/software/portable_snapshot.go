package software

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
)

const portableSnapshotSchemaVersion = 1

// PortableSnapshotEntry 描述便携数据快照中单个软件的数据归档条目。
type PortableSnapshotEntry struct {
	SoftwareID       string   `json:"softwareId"`
	SoftwareName     string   `json:"softwareName"`
	CatalogPackageID string   `json:"catalogPackageId,omitempty"`
	HasPortableData  bool     `json:"hasPortableData,omitempty"`
	PersistPaths     []string `json:"persistPaths,omitempty"`
	ArchivePrefix    string   `json:"archivePrefix"`
}

// PortableSnapshotManifest 描述便携数据快照 ZIP 根目录下的 manifest.json 结构。
type PortableSnapshotManifest struct {
	SchemaVersion int                     `json:"schemaVersion"`
	CreatedAt     string                  `json:"createdAt"`
	Entries       []PortableSnapshotEntry `json:"entries"`
}

// PortableSnapshotSummary 汇总一次便携数据快照导出或还原的结果。
type PortableSnapshotSummary struct {
	SnapshotPath     string
	TotalApps        int
	PortableDirCount int
	PersistItemCount int
	SkippedApps      int
	Warnings         []string
}

// ExportPortableDataSnapshot 将所有托管软件的便携隔离目录（_data/自定义目录）与 persist 持久化配置打包为单个 ZIP 快照。
func (s *Service) ExportPortableDataSnapshot(targetZipPath string) (PortableSnapshotSummary, error) {
	summary := PortableSnapshotSummary{SnapshotPath: targetZipPath}
	managed, err := s.LoadManagedSoftware()
	if err != nil {
		return summary, err
	}

	if err := os.MkdirAll(filepath.Dir(targetZipPath), 0o755); err != nil {
		return summary, err
	}

	tmpZip := fmt.Sprintf("%s.tmp.%d", targetZipPath, os.Getpid())
	outFile, err := os.OpenFile(tmpZip, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return summary, err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = outFile.Close()
			_ = os.Remove(tmpZip)
		}
	}()

	zw := zip.NewWriter(outFile)
	manifest := PortableSnapshotManifest{
		SchemaVersion: portableSnapshotSchemaVersion,
		CreatedAt:     time.Now().Format(time.RFC3339),
	}

	appIdx := 0
	for _, sw := range managed {
		if sw.IsExternal {
			continue
		}
		portableDir := ""
		if sw.PortableData {
			if pd := s.ResolvePortableDataDir(sw); pd != "" && dirExists(pd) {
				portableDir = pd
			}
		} else if pd := s.DefaultPortableDataDir(sw); pd != "" && dirExists(pd) {
			// 即使临时关闭了隔离开关，只要默认隔离目录仍存在数据也一并纳入快照
			portableDir = pd
		}

		var existingPersist []string
		if sw.InstallPath != "" && dirExists(sw.InstallPath) && len(sw.PersistPaths) > 0 {
			for _, rel := range NormalizePersistPaths(sw.PersistPaths) {
				full, ok := archive.SafeJoin(sw.InstallPath, rel)
				if !ok {
					continue
				}
				if _, statErr := os.Stat(full); statErr == nil {
					existingPersist = append(existingPersist, rel)
				}
			}
		}

		if portableDir == "" && len(existingPersist) == 0 {
			continue
		}

		appIdx++
		prefix := fmt.Sprintf("apps/%03d_%s", appIdx, SanitizeSoftwareName(sw.Name))
		entry := PortableSnapshotEntry{
			SoftwareID:       sw.ID,
			SoftwareName:     sw.Name,
			CatalogPackageID: sw.CatalogPackageID,
			ArchivePrefix:    prefix,
		}

		if portableDir != "" {
			if err := writeDirToZipPrefix(zw, portableDir, prefix+"/portable"); err != nil {
				return summary, fmt.Errorf("打包 %s 便携隔离数据失败: %w", sw.Name, err)
			}
			entry.HasPortableData = true
			summary.PortableDirCount++
		}

		for _, rel := range existingPersist {
			full, ok := archive.SafeJoin(sw.InstallPath, rel)
			if !ok {
				continue
			}
			info, statErr := os.Stat(full)
			if statErr != nil {
				continue
			}
			zipTarget := prefix + "/persist/" + filepath.ToSlash(rel)
			if info.IsDir() {
				if err := writeDirToZipPrefix(zw, full, zipTarget); err != nil {
					return summary, fmt.Errorf("打包 %s 持久化目录 %s 失败: %w", sw.Name, rel, err)
				}
			} else {
				if err := writeFileToZip(zw, full, zipTarget, info); err != nil {
					return summary, fmt.Errorf("打包 %s 持久化文件 %s 失败: %w", sw.Name, rel, err)
				}
			}
			entry.PersistPaths = append(entry.PersistPaths, rel)
			summary.PersistItemCount++
		}

		manifest.Entries = append(manifest.Entries, entry)
		summary.TotalApps++
	}

	if summary.TotalApps == 0 {
		_ = zw.Close()
		return summary, errors.New("当前没有可导出的便携隔离数据或持久化配置")
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return summary, err
	}
	mw, err := zw.Create("manifest.json")
	if err != nil {
		return summary, err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		return summary, err
	}
	if err := zw.Close(); err != nil {
		return summary, err
	}
	if err := outFile.Close(); err != nil {
		return summary, err
	}
	if err := os.Rename(tmpZip, targetZipPath); err != nil {
		return summary, err
	}
	cleanupTmp = false
	logger.Info("已导出便携数据快照: %s (软件=%d, 隔离目录=%d, 持久化项=%d)",
		targetZipPath, summary.TotalApps, summary.PortableDirCount, summary.PersistItemCount)
	return summary, nil
}

// ImportPortableDataSnapshot 从快照 ZIP 还原各托管软件的便携隔离目录与 persist 持久化配置。
func (s *Service) ImportPortableDataSnapshot(snapshotZipPath string) (PortableSnapshotSummary, error) {
	summary := PortableSnapshotSummary{SnapshotPath: snapshotZipPath}
	zr, err := zip.OpenReader(snapshotZipPath)
	if err != nil {
		return summary, fmt.Errorf("打开快照文件失败: %w", err)
	}
	defer zr.Close()

	var manifest PortableSnapshotManifest
	manifestFound := false
	for _, f := range zr.File {
		if strings.EqualFold(filepath.ToSlash(strings.TrimSpace(f.Name)), "manifest.json") {
			rc, openErr := f.Open()
			if openErr != nil {
				return summary, openErr
			}
			raw, readErr := io.ReadAll(io.LimitReader(rc, 4<<20))
			_ = rc.Close()
			if readErr != nil {
				return summary, readErr
			}
			if err := json.Unmarshal(raw, &manifest); err != nil {
				return summary, fmt.Errorf("解析快照清单失败: %w", err)
			}
			manifestFound = true
			break
		}
	}
	if !manifestFound {
		return summary, errors.New("该压缩包不是有效的 CarryDock 便携数据快照（缺少 manifest.json）")
	}
	if manifest.SchemaVersion != portableSnapshotSchemaVersion {
		return summary, fmt.Errorf("不支持的快照版本 v%d", manifest.SchemaVersion)
	}

	managed, err := s.LoadManagedSoftware()
	if err != nil {
		return summary, err
	}
	byID := make(map[string]int, len(managed))
	byPkgID := make(map[string]int, len(managed))
	byName := make(map[string]int, len(managed))
	for i, sw := range managed {
		if sw.IsExternal {
			continue
		}
		if sw.ID != "" {
			byID[sw.ID] = i
		}
		if sw.CatalogPackageID != "" {
			byPkgID[strings.ToLower(strings.TrimSpace(sw.CatalogPackageID))] = i
		}
		if sw.Name != "" {
			byName[strings.ToLower(strings.TrimSpace(sw.Name))] = i
		}
	}

	// 将 ZIP 条目按 prefix 索引，避免 O(Entries * Files) 扫描
	filesByEntry := make(map[int][]*zip.File, len(manifest.Entries))
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		normName := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		for idx, ent := range manifest.Entries {
			p := strings.TrimSuffix(filepath.ToSlash(ent.ArchivePrefix), "/") + "/"
			if strings.HasPrefix(normName, p) {
				filesByEntry[idx] = append(filesByEntry[idx], f)
				break
			}
		}
	}

	const maxSingleBytes int64 = 4 << 30
	const maxTotalBytes int64 = 8 << 30
	var restoredBytes int64
	managedModified := false

	for idx, ent := range manifest.Entries {
		matchIdx := -1
		if i, ok := byID[ent.SoftwareID]; ok {
			matchIdx = i
		} else if ent.CatalogPackageID != "" {
			if i, ok := byPkgID[strings.ToLower(strings.TrimSpace(ent.CatalogPackageID))]; ok {
				matchIdx = i
			}
		}
		if matchIdx < 0 && ent.SoftwareName != "" {
			if i, ok := byName[strings.ToLower(strings.TrimSpace(ent.SoftwareName))]; ok {
				matchIdx = i
			}
		}
		if matchIdx < 0 {
			summary.SkippedApps++
			summary.Warnings = append(summary.Warnings, fmt.Sprintf("未找到匹配的本机软件：%s", ent.SoftwareName))
			continue
		}

		sw := &managed[matchIdx]
		prefix := strings.TrimSuffix(filepath.ToSlash(ent.ArchivePrefix), "/") + "/"
		portablePrefix := prefix + "portable/"
		persistPrefix := prefix + "persist/"

		targetPortableDir := s.ResolvePortableDataDir(*sw)
		if targetPortableDir == "" {
			targetPortableDir = s.DefaultPortableDataDir(*sw)
		}

		restoredPortable := false
		restoredPersist := false

		for _, f := range filesByEntry[idx] {
			normName := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
			var destRoot, rel string
			isPortable := false
			switch {
			case strings.HasPrefix(normName, portablePrefix):
				if targetPortableDir == "" {
					continue
				}
				destRoot = targetPortableDir
				rel = strings.TrimPrefix(normName, portablePrefix)
				isPortable = true
			case strings.HasPrefix(normName, persistPrefix):
				if sw.InstallPath == "" || !dirExists(sw.InstallPath) {
					continue
				}
				destRoot = sw.InstallPath
				rel = strings.TrimPrefix(normName, persistPrefix)
			default:
				continue
			}
			if rel == "" {
				continue
			}
			targetPath, ok := archive.SafeJoin(destRoot, rel)
			if !ok {
				continue
			}
			if f.FileInfo().IsDir() || strings.HasSuffix(normName, "/") {
				if err := os.MkdirAll(targetPath, 0o755); err != nil {
					return summary, err
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return summary, err
			}
			rc, openErr := f.Open()
			if openErr != nil {
				return summary, openErr
			}
			remaining := maxTotalBytes - restoredBytes
			limit := maxSingleBytes
			if remaining < limit {
				limit = remaining
			}
			out, createErr := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if createErr != nil {
				_ = rc.Close()
				return summary, createErr
			}
			n, copyErr := io.Copy(out, io.LimitReader(rc, limit+1))
			closeErr := out.Close()
			_ = rc.Close()
			if copyErr != nil || closeErr != nil {
				_ = os.Remove(targetPath)
				if copyErr != nil {
					return summary, copyErr
				}
				return summary, closeErr
			}
			if n > limit {
				_ = os.Remove(targetPath)
				return summary, errors.New("快照解压体积超过安全限制，已中止还原")
			}
			restoredBytes += n
			if isPortable {
				restoredPortable = true
			} else {
				restoredPersist = true
			}
		}

		if restoredPortable {
			summary.PortableDirCount++
			if !sw.PortableData {
				sw.PortableData = true
				managedModified = true
			}
		}
		if restoredPersist {
			summary.PersistItemCount += len(ent.PersistPaths)
		}
		if restoredPortable || restoredPersist {
			summary.TotalApps++
		}
	}

	if managedModified {
		if err := s.saveManagedSoftware(managed); err != nil {
			return summary, err
		}
	}

	logger.Info("便携数据快照还原完成: %s (恢复软件=%d, 隔离目录=%d, 持久化项=%d, 跳过=%d)",
		snapshotZipPath, summary.TotalApps, summary.PortableDirCount, summary.PersistItemCount, summary.SkippedApps)
	return summary, nil
}

func writeDirToZipPrefix(zw *zip.Writer, srcDir, zipPrefix string) error {
	cleanSrc := filepath.Clean(srcDir)
	return filepath.WalkDir(cleanSrc, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(cleanSrc, p)
		if err != nil || rel == "." {
			return nil
		}
		zipName := strings.TrimSuffix(filepath.ToSlash(zipPrefix), "/") + "/" + filepath.ToSlash(rel)
		if d.IsDir() {
			_, err := zw.Create(zipName + "/")
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return writeFileToZip(zw, p, zipName, info)
	})
}

func writeFileToZip(zw *zip.Writer, filePath, zipName string, info os.FileInfo) error {
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(zipName)
	hdr.Method = zip.Deflate
	hdr.Flags |= 0x800 // UTF-8
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}
