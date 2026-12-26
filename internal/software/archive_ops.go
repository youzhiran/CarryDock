package software

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

// ListArchivesForManager 列出归档根目录和 backup 子目录下的全部归档/备份文件。
func (s *Service) ListArchivesForManager(includeBackups bool) ([]model.Software, error) {
	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return nil, err
	}

	var result []model.Software
	if entries, err := os.ReadDir(archDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			lower := strings.ToLower(ent.Name())
			if lower == softwareListFileName || lower == softwareListLockFileName {
				continue
			}
			fullPath := filepath.Join(archDir, ent.Name())
			result = append(result, model.Software{
				ID:            fullPath,
				Name:          ent.Name(),
				ArchivePath:   fullPath,
				ArchiveExists: true,
				Status:        model.StatusUnknownArchive,
			})
		}
	}

	if includeBackups {
		if backupDir, err := s.ResolveBackupDirectoryPath(); err == nil {
			if entries, err := os.ReadDir(backupDir); err == nil {
				for _, ent := range entries {
					if ent.IsDir() {
						continue
					}
					fullPath := filepath.Join(backupDir, ent.Name())
					result = append(result, model.Software{
						ID:              fullPath,
						Name:            ent.Name(),
						ArchivePath:     fullPath,
						ArchiveExists:   true,
						Status:          model.StatusUnknownArchive,
						IsBackupArchive: true,
					})
				}
			}
		}
	}
	return result, nil
}

// LinkArchiveToSoftware 将指定归档或备份路径手动关联到指定已托管软件。
func (s *Service) LinkArchiveToSoftware(softwareID, archivePath string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	idx := -1
	for i := range list {
		if list[i].ID == softwareID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到指定软件 (ID: %s)", softwareID)
	}
	if list[idx].IsExternal {
		return errors.New("外部快捷方式不支持关联归档或备份文件")
	}
	if s.isBackupFilePath(archivePath) {
		for i := range list {
			if i != idx && list[i].BackupPath != "" && winutil.SamePath(list[i].BackupPath, archivePath) {
				list[i].BackupPath = ""
			}
		}
		list[idx].BackupPath = archivePath
		logger.Info("手动关联备份文件: 软件=%s (ID=%s) -> %s", list[idx].Name, softwareID, archivePath)
	} else {
		for i := range list {
			if i != idx && list[i].ArchivePath != "" && winutil.SamePath(list[i].ArchivePath, archivePath) {
				list[i].ArchivePath = ""
			}
		}
		list[idx].ArchivePath = archivePath
		logger.Info("手动关联归档文件: 软件=%s (ID=%s) -> %s", list[idx].Name, softwareID, archivePath)
	}
	s.syncManagedBackups(list, false)
	return s.saveManagedSoftware(list)
}

// UnlinkArchiveFromSoftware 取消指定归档或备份文件与已托管软件的关联。
func (s *Service) UnlinkArchiveFromSoftware(archivePath string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	changed := false
	for i := range list {
		if list[i].BackupPath != "" && winutil.SamePath(list[i].BackupPath, archivePath) {
			logger.Info("手动取消备份关联: 软件=%s (ID=%s) -x- %s", list[i].Name, list[i].ID, archivePath)
			list[i].BackupPath = ""
			changed = true
		}
		if list[i].ArchivePath != "" && winutil.SamePath(list[i].ArchivePath, archivePath) {
			logger.Info("手动取消归档关联: 软件=%s (ID=%s) -x- %s", list[i].Name, list[i].ID, archivePath)
			list[i].ArchivePath = ""
			changed = true
		}
	}
	if changed {
		return s.saveManagedSoftware(list)
	}
	return nil
}

// DeleteArchiveFile 删除归档或备份文件，并同步清除所有已托管软件中指向该文件的失效关联（若有其他残留备份则自动回退关联）。
func (s *Service) DeleteArchiveFile(filePath string) error {
	if fileExists(filePath) {
		if err := os.Remove(filePath); err != nil {
			logger.Error("删除归档/备份文件失败 (%s): %v", filePath, err)
			return err
		}
		logger.Info("已删除归档/备份文件: %s", filePath)
	}
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return nil
	}
	changed := false
	for i := range list {
		if list[i].ArchivePath != "" && winutil.SamePath(list[i].ArchivePath, filePath) {
			list[i].ArchivePath = ""
			changed = true
			logger.Info("已解除软件 %s 对已删除归档文件的关联: %s", list[i].Name, filePath)
		}
	}
	if s.syncManagedBackups(list, false) {
		changed = true
	}
	for i := range list {
		if list[i].BackupPath != "" && winutil.SamePath(list[i].BackupPath, filePath) {
			list[i].BackupPath = ""
			changed = true
			logger.Info("已解除软件 %s 对已删除备份文件的关联: %s", list[i].Name, filePath)
		}
	}
	if changed {
		return s.saveManagedSoftware(list)
	}
	return nil
}

// CreateBackupForSoftware 为指定已托管软件创建带时间戳的 ZIP 备份，并更新其 BackupPath。
func (s *Service) CreateBackupForSoftware(sw model.Software) (string, error) {
	if sw.InstallPath == "" {
		return "", errors.New("该软件未配置安装目录，无法创建备份")
	}
	if !dirExists(sw.InstallPath) {
		return "", fmt.Errorf("安装目录不存在：%s", sw.InstallPath)
	}
	created, err := s.CreateBackupFromDirectory(sw.InstallPath, sw.Name)
	if err != nil {
		return "", err
	}
	// 同步记录最新备份路径
	if list, loadErr := s.LoadManagedSoftware(); loadErr == nil {
		for i := range list {
			if list[i].ID == sw.ID {
				list[i].BackupPath = created
				_ = s.saveManagedSoftware(list)
				break
			}
		}
	}
	return created, nil
}

// CreateBackupFromDirectory 将指定目录打包为带时间戳的 ZIP 文件并存入 backup 子目录。
func (s *Service) CreateBackupFromDirectory(sourceDir, displayName string) (string, error) {
	backupDir, err := s.ResolveBackupDirectoryPath()
	if err != nil {
		return "", err
	}
	if displayName == "" {
		displayName = filepath.Base(sourceDir)
	}
	sanitized := SanitizeSoftwareName(displayName)
	ts := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("%s-%s.zip", sanitized, ts)
	targetPath := filepath.Join(backupDir, filename)

	// 若同一秒内重复创建，追加序号避免覆盖。
	for n := 1; fileExists(targetPath); n++ {
		targetPath = filepath.Join(backupDir, fmt.Sprintf("%s-%s_%d.zip", sanitized, ts, n))
	}

	logger.Info("开始创建目录备份: %s -> %s", sourceDir, targetPath)
	if err := archive.CreateZipFromDirectory(sourceDir, targetPath); err != nil {
		logger.Error("创建目录备份失败 (%s -> %s): %v", sourceDir, targetPath, err)
		return "", err
	}
	logger.Info("目录备份创建成功: %s", targetPath)
	return targetPath, nil
}

// ArchiveInstallSubdirectories 批量扫描安装目录一级子目录，纳管并可选创建备份，同时收集旧归档关联建议。
func (s *Service) ArchiveInstallSubdirectories(
	createBackup bool,
	onProgress func(done, total int, currentName string),
) (*BatchArchiveSummary, error) {
	installPath := s.settings.GetInstallPath()
	if installPath == "" {
		return nil, ErrInstallPathNotConfigured
	}
	if !dirExists(installPath) {
		return nil, fmt.Errorf("安装目录不存在：%s", installPath)
	}
	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return nil, err
	}
	backupDir, err := s.ResolveBackupDirectoryPath()
	if err != nil {
		return nil, err
	}

	dataDir := filepath.Dir(s.settings.ConfigFilePath())
	entries, err := os.ReadDir(installPath)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		fullPath := filepath.Join(installPath, ent.Name())
		if strings.EqualFold(ent.Name(), defaultArchiveFolderName) ||
			strings.HasPrefix(ent.Name(), ".carrydock_staging_") ||
			winutil.SamePath(fullPath, archDir) ||
			winutil.SamePath(fullPath, backupDir) ||
			(dataDir != "" && winutil.SamePath(fullPath, dataDir)) {
			continue
		}
		dirs = append(dirs, fullPath)
	}

	managed, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}
	nextOrder := nextSortOrder(managed)

	// 预先列出归档根目录下的全部有效归档文件，避免循环内重复扫盘。
	var rootArchiveFiles []string
	if archEntries, err := os.ReadDir(archDir); err == nil {
		for _, ent := range archEntries {
			if ent.IsDir() {
				continue
			}
			full := filepath.Join(archDir, ent.Name())
			if archive.DetectFormat(full) != archive.FormatUnknown {
				rootArchiveFiles = append(rootArchiveFiles, full)
			}
		}
	}

	summary := &BatchArchiveSummary{
		ArchiveDirPath: backupDir,
		InstallDirPath: installPath,
	}
	total := len(dirs)
	if onProgress != nil {
		onProgress(0, total, "")
	}

	for i, dirPath := range dirs {
		baseName := filepath.Base(dirPath)
		if onProgress != nil {
			onProgress(i, total, baseName)
		}

		sanitized := SanitizeSoftwareName(baseName)
		sanitizedLower := strings.ToLower(sanitized)

		// 查找当前目录在归档根目录下的疑似匹配归档（未被其他已托管软件占用）
		var candidates []string
		for _, af := range rootArchiveFiles {
			bn := strings.ToLower(archive.StripArchiveExtension(af))
			if bn == sanitizedLower || strings.HasPrefix(bn, sanitizedLower+"-") || strings.HasPrefix(bn, sanitizedLower+"_") {
				occupied := false
				for _, m := range managed {
					if m.ArchivePath != "" && winutil.SamePath(m.ArchivePath, af) && !winutil.SamePath(m.InstallPath, dirPath) {
						occupied = true
						break
					}
				}
				if !occupied {
					candidates = append(candidates, af)
				}
			}
		}

		existingIdx := -1
		for idx := range managed {
			if winutil.SamePath(managed[idx].InstallPath, dirPath) {
				existingIdx = idx
				break
			}
		}

		// 若已关联有效归档，无需再次提示关联
		hasValidArchive := existingIdx >= 0 && managed[existingIdx].ArchivePath != "" && fileExists(managed[existingIdx].ArchivePath)

		var createdBackup string
		if len(candidates) > 0 && !hasValidArchive {
			summary.Suggestions = append(summary.Suggestions, ArchiveAssociationSuggestion{
				DisplayName: baseName,
				InstallPath: dirPath,
				Candidates:  candidates,
			})
		} else if createBackup {
			bp, bErr := s.CreateBackupFromDirectory(dirPath, baseName)
			if bErr != nil {
				logger.Error("批量创建备份失败 (%s): %v", dirPath, bErr)
				summary.Failures = append(summary.Failures, BatchArchiveFailure{Name: baseName, Error: bErr.Error()})
				if onProgress != nil {
					onProgress(i+1, total, baseName)
				}
				continue
			}
			createdBackup = bp
		}

		if existingIdx >= 0 {
			if managed[existingIdx].ExecutablePath == "" {
				execs := s.FindExecutablesInDirectory(dirPath)
				if len(execs) > 0 {
					managed[existingIdx].ExecutablePath = pickShallowestExecutable(execs, dirPath)
				}
			}
			if createdBackup != "" {
				managed[existingIdx].BackupPath = createdBackup
			}
		} else {
			execs := s.FindExecutablesInDirectory(dirPath)
			exe := ""
			if len(execs) > 0 {
				exe = pickShallowestExecutable(execs, dirPath)
			}
			managed = append(managed, model.Software{
				ID:             newUUID(),
				Name:           sanitized,
				InstallPath:    dirPath,
				ExecutablePath: exe,
				BackupPath:     createdBackup,
				Status:         model.StatusManaged,
				SortOrder:      nextOrder,
			})
			nextOrder++
		}

		summary.Archived = append(summary.Archived, baseName)
		if onProgress != nil {
			onProgress(i+1, total, baseName)
		}
	}

	s.syncManagedBackups(managed, true)
	if err := s.saveManagedSoftware(managed); err != nil {
		return nil, err
	}
	summary.Total = len(summary.Archived) + len(summary.SkippedExisting) + len(summary.Failures)
	return summary, nil
}

// ApplyArchiveAssociations 应用用户在扫描后的统一关联决策。
func (s *Service) ApplyArchiveAssociations(resolutions []ArchiveAssociationResolution, createBackupForUnselected bool) error {
	if len(resolutions) == 0 {
		return nil
	}
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	changed := false
	for _, r := range resolutions {
		idx := -1
		for i := range list {
			if winutil.SamePath(list[i].InstallPath, r.InstallPath) {
				idx = i
				break
			}
		}
		if idx < 0 {
			if !dirExists(r.InstallPath) {
				continue
			}
			execs := s.FindExecutablesInDirectory(r.InstallPath)
			exe := ""
			if len(execs) > 0 {
				exe = pickShallowestExecutable(execs, r.InstallPath)
			}
			sw := model.Software{
				ID:             newUUID(),
				Name:           SanitizeSoftwareName(filepath.Base(r.InstallPath)),
				InstallPath:    r.InstallPath,
				ExecutablePath: exe,
				Status:         model.StatusManaged,
				SortOrder:      nextSortOrder(list),
			}
			if r.SelectedArchivePath != "" {
				sw.ArchivePath = r.SelectedArchivePath
			} else if createBackupForUnselected {
				if bp, err := s.CreateBackupFromDirectory(r.InstallPath, sw.Name); err == nil {
					sw.BackupPath = bp
				}
			}
			list = append(list, sw)
			changed = true
			continue
		}

		if r.SelectedArchivePath != "" {
			list[idx].ArchivePath = r.SelectedArchivePath
			changed = true
		} else if createBackupForUnselected && (list[idx].BackupPath == "" || !fileExists(list[idx].BackupPath)) {
			if dirExists(list[idx].InstallPath) {
				if bp, err := s.CreateBackupFromDirectory(list[idx].InstallPath, list[idx].Name); err == nil {
					list[idx].BackupPath = bp
					changed = true
				}
			}
		}

		if list[idx].ExecutablePath == "" && dirExists(list[idx].InstallPath) {
			execs := s.FindExecutablesInDirectory(list[idx].InstallPath)
			if len(execs) > 0 {
				list[idx].ExecutablePath = pickShallowestExecutable(execs, list[idx].InstallPath)
				changed = true
			}
		}
	}
	if s.syncManagedBackups(list, true) {
		changed = true
	}
	if changed {
		return s.saveManagedSoftware(list)
	}
	return nil
}

func (s *Service) isBackupFilePath(p string) bool {
	if p == "" {
		return false
	}
	return strings.EqualFold(filepath.Base(filepath.Dir(filepath.Clean(p))), backupSubfolderName)
}

// syncManagedBackups 检查并同步已托管软件的 BackupPath：
// - 当 claimEmpty 为 true（如添加/重添软件、重新托管、批量扫描）时，对 BackupPath 为空的软件自动认领 backup 目录下最新的同名残留备份；
// - 当软件原有的非空 BackupPath 文件已被删除时，自动回退关联到剩余的最新同名备份，若无可用备份则清空 BackupPath；
// - 当 claimEmpty 为 false 且软件的 BackupPath 为空（例如用户主动点击了「取消关联」）时，保持为空不强行重连。
func (s *Service) syncManagedBackups(list []model.Software, claimEmpty bool) bool {
	if len(list) == 0 {
		return false
	}
	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return false
	}
	backupDir := filepath.Join(archDir, backupSubfolderName)
	backupFiles := collectZipNames(backupDir)

	occupied := make(map[string]bool, len(list))
	for i := range list {
		if list[i].BackupPath != "" && fileExists(list[i].BackupPath) {
			occupied[normalizeBackupPathKey(list[i].BackupPath)] = true
		}
	}

	changed := false
	for i := range list {
		if list[i].IsExternal {
			continue
		}
		if list[i].BackupPath != "" && fileExists(list[i].BackupPath) {
			continue
		}
		if list[i].BackupPath == "" && !claimEmpty {
			continue
		}
		latest := findLatestMatchingBackup(list[i], backupDir, backupFiles, occupied)
		if latest != "" {
			list[i].BackupPath = latest
			occupied[normalizeBackupPathKey(latest)] = true
			changed = true
			logger.Info("自动关联残留备份: 软件=%s -> %s", list[i].Name, latest)
		} else if list[i].BackupPath != "" {
			logger.Warn("清除失效的备份关联 (%s): 原备份文件已不存在 %s", list[i].Name, list[i].BackupPath)
			list[i].BackupPath = ""
			changed = true
		}
	}
	return changed
}

func normalizeBackupPathKey(p string) string {
	clean := filepath.Clean(strings.TrimSpace(p))
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	return strings.ToLower(clean)
}

func findLatestMatchingBackup(
	sw model.Software,
	backupDir string,
	backupFiles []string,
	occupied map[string]bool,
) string {
	if len(backupFiles) == 0 || backupDir == "" {
		return ""
	}
	var candidates []string
	if strings.TrimSpace(sw.Name) != "" {
		if san := SanitizeSoftwareName(sw.Name); san != "" {
			candidates = append(candidates, san)
		}
	}
	if sw.InstallPath != "" {
		base := filepath.Base(filepath.Clean(sw.InstallPath))
		if base != "" && base != "." && base != string(filepath.Separator) {
			if san := SanitizeSoftwareName(base); san != "" && !slices.ContainsFunc(candidates, func(c string) bool {
				return strings.EqualFold(c, san)
			}) {
				candidates = append(candidates, san)
			}
		}
	}
	if len(candidates) == 0 {
		return ""
	}

	bestFile := ""
	bestStem := ""
	for _, bf := range backupFiles {
		fullPath := filepath.Join(backupDir, bf)
		if occupied[normalizeBackupPathKey(fullPath)] {
			continue
		}
		stem := archive.StripArchiveExtension(bf)
		if stem == "" {
			continue
		}
		baseName := stem
		if backupTimestampRe.MatchString(stem) {
			baseName = stripBackupTimestamp(stem)
		}
		matched := false
		for _, cand := range candidates {
			if strings.EqualFold(baseName, cand) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		lowerStem := strings.ToLower(stem)
		if bestFile == "" || lowerStem > bestStem {
			bestFile = fullPath
			bestStem = lowerStem
		}
	}
	return bestFile
}

func stripBackupTimestamp(name string) string {
	return backupTimestampRe.ReplaceAllString(name, "")
}

func buildArchiveFileName(sanitizedName, sourceFileName string) string {
	ext := archive.CompoundExtension(sourceFileName)
	if ext == "" {
		return sanitizedName
	}
	if strings.HasSuffix(strings.ToLower(sanitizedName), strings.ToLower(ext)) {
		return sanitizedName
	}
	return sanitizedName + ext
}

func collectZipNames(dir string) []string {
	if dir == "" || !dirExists(dir) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range entries {
		if !ent.IsDir() && strings.EqualFold(filepath.Ext(ent.Name()), ".zip") {
			out = append(out, ent.Name())
		}
	}
	return out
}
