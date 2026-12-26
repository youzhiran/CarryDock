package software

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

// AddSoftwareFromFile 根据文件类型自动识别（归档或可执行文件）并执行软件添加流程。
func (s *Service) AddSoftwareFromFile(filePath string) AddResult {
	logger.Info("开始从文件添加软件: %s", filePath)
	installPath := s.settings.GetInstallPath()
	if installPath == "" {
		return AddResult{Type: AddError, Err: ErrInstallPathNotConfigured}
	}
	if !fileExists(filePath) {
		return AddResult{Type: AddError, Err: fmt.Errorf("提供的文件不存在: %s", filePath)}
	}

	if format := archive.DetectFormat(filePath); format != archive.FormatUnknown {
		return s.addFromArchiveFile(filePath, installPath, format, false, "", nil)
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filePath)), ".")
	allowed := s.settings.GetExecutableExtensions()
	if slices.Contains(allowed, ext) {
		return s.addFromExecutableFile(filePath, installPath, false, "", nil)
	}
	return AddResult{Type: AddError, Err: fmt.Errorf("不支持的文件类型: %s", filepath.Ext(filePath))}
}

// ResolveDuplicateAddition 根据用户的冲突解决决定（覆盖/替换旧版本或重命名）继续添加软件。
func (s *Service) ResolveDuplicateAddition(info DuplicateInfo, overwrite bool, renameTo string) AddResult {
	renameTo = strings.TrimSpace(renameTo)
	if !overwrite && renameTo == "" {
		return AddResult{Type: AddError, Err: errors.New("未提供有效的重复处理指令")}
	}
	var replaceTarget *model.Software
	if overwrite {
		replaceTarget = info.ExistingManagedSoftware
	}
	switch info.SourceType {
	case SourceArchive:
		if !fileExists(info.SourcePath) {
			return AddResult{Type: AddError, Err: errors.New("原始压缩包已不存在，请重新选择文件")}
		}
		format := archive.DetectFormat(info.SourcePath)
		if format == archive.FormatUnknown {
			return AddResult{Type: AddError, Err: fmt.Errorf("不支持的压缩格式: %s", filepath.Ext(info.SourcePath))}
		}
		return s.addFromArchiveFile(info.SourcePath, info.InstallRootPath, format, overwrite, renameTo, replaceTarget)
	case SourceExecutable:
		if !fileExists(info.SourcePath) {
			return AddResult{Type: AddError, Err: errors.New("原始可执行文件已不存在，请重新选择文件")}
		}
		return s.addFromExecutableFile(info.SourcePath, info.InstallRootPath, overwrite, renameTo, replaceTarget)
	case SourceDirectory:
		if !dirExists(info.SourcePath) {
			return AddResult{Type: AddError, Err: errors.New("原始文件夹已不存在，请重新选择文件夹")}
		}
		nameForAdd := renameTo
		if overwrite {
			// 若是替换无版本号的旧软件，交由 addFromDirectory 沿用旧目录名实现原地升级；
			// 否则保留冲突前的预期名称，避免自定义软件名回退为源文件夹名。
			keepOldName := replaceTarget != nil && strings.TrimSpace(replaceTarget.Name) != ""
			if keepOldName {
				if _, oldHasVer := normalizeSoftwareIdentityName(replaceTarget.Name); oldHasVer {
					keepOldName = false
				}
			}
			if keepOldName {
				nameForAdd = ""
			} else {
				nameForAdd = info.IntendedName
			}
		}
		opts := AddDirectoryOptions{
			CustomName:             nameForAdd,
			PreferredExecutableRel: info.PreferredExecutableRel,
			CreateArchive:          info.CreateArchive,
		}
		return s.addFromDirectory(info.SourcePath, info.InstallRootPath, opts, overwrite, replaceTarget, !overwrite)
	case SourcePackage:
		if info.PackageRequest == nil {
			info.CleanupTempDir()
			return AddResult{Type: AddError, Err: errors.New("缺少软件包安装请求，请重新下载")}
		}
		req := *info.PackageRequest
		req.Artifacts = append([]PackageInstallArtifact(nil), info.PackageRequest.Artifacts...)
		for _, art := range req.Artifacts {
			if !fileExists(art.LocalPath) {
				info.CleanupTempDir()
				return AddResult{Type: AddError, Err: errors.New("临时下载的软件包文件已不存在，请重新下载")}
			}
		}
		req.AllowOverride = overwrite
		req.ReplaceTarget = replaceTarget
		if overwrite {
			if replaceTarget == nil || strings.TrimSpace(replaceTarget.Name) == "" {
				req.CustomName = info.IntendedName
			} else {
				req.CustomName = ""
			}
		} else {
			req.CustomName = renameTo
		}
		res := s.InstallFromPackageArtifacts(req)
		if res.Type == AddDuplicate && res.DuplicateInfo != nil {
			// 重命名后仍发生冲突时继续保留临时下载目录，供用户再次选择
			res.DuplicateInfo.TempCleanupDir = info.TempCleanupDir
		} else {
			info.CleanupTempDir()
		}
		return res
	default:
		return AddResult{Type: AddError, Err: errors.New("未知来源类型")}
	}
}

// PreviewManagedDirectory 只读预扫描目标文件夹，返回建议软件名、模拟展开后的有效目录根及候选主程序列表。
func (s *Service) PreviewManagedDirectory(sourceDir string) (*ManagedDirectoryPreview, error) {
	installPath := s.settings.GetInstallPath()
	if installPath == "" {
		return nil, ErrInstallPathNotConfigured
	}
	archDir, _ := s.resolveArchiveDirectoryPathReadOnly()
	cleanSource, err := validateManagedSourceDir(sourceDir, installPath, archDir)
	if err != nil {
		return nil, err
	}

	effectiveRoot := cleanSource
	flattenedRel := ""
	if s.settings.GetRemoveNestedFoldersEnabled() {
		effectiveRoot, flattenedRel = simulateFlattenTopDirectory(cleanSource)
	}

	exes := s.FindExecutablesInDirectory(effectiveRoot)
	exes = sortExternalExecutables(effectiveRoot, exes)
	selectedExe := ""
	if len(exes) > 0 {
		selectedExe = exes[0]
	}

	return &ManagedDirectoryPreview{
		SourceDir:        cleanSource,
		EffectiveRoot:    effectiveRoot,
		FlattenedRelPath: flattenedRel,
		SuggestedName:    SanitizeSoftwareName(filepath.Base(cleanSource)),
		InstallRoot:      installPath,
		ArchiveRoot:      archDir,
		Executables:      exes,
		SelectedExe:      selectedExe,
	}, nil
}

// AddSoftwareFromDirectory 将已解压的本地文件夹复制纳管到安装目录，并可选同步打包 ZIP 归档。
func (s *Service) AddSoftwareFromDirectory(sourceDir string, opts AddDirectoryOptions) AddResult {
	logger.Info("开始从文件夹添加托管软件: %s (打包归档=%v)", sourceDir, opts.CreateArchive)
	installPath := s.settings.GetInstallPath()
	if installPath == "" {
		return AddResult{Type: AddError, Err: ErrInstallPathNotConfigured}
	}
	return s.addFromDirectory(sourceDir, installPath, opts, false, nil, false)
}

func (s *Service) addFromDirectory(
	sourceDir, installPath string,
	opts AddDirectoryOptions,
	allowOverride bool,
	replaceTarget *model.Software,
	skipVersionMatch bool,
) AddResult {
	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return AddResult{Type: AddError, Err: err}
	}
	cleanSource, err := validateManagedSourceDir(sourceDir, installPath, archDir)
	if err != nil {
		return AddResult{Type: AddError, Err: err}
	}

	nameInput := strings.TrimSpace(opts.CustomName)
	if nameInput == "" {
		nameInput = filepath.Base(cleanSource)
	}
	softwareName := SanitizeSoftwareName(nameInput)
	// 若是替换旧版本且旧软件名称本身不含版本号（如 7-Zip、Everything），沿用旧目录名以原地升级。
	if allowOverride && replaceTarget != nil && strings.TrimSpace(opts.CustomName) == "" {
		if _, oldHasVer := normalizeSoftwareIdentityName(replaceTarget.Name); !oldHasVer && strings.TrimSpace(replaceTarget.Name) != "" {
			softwareName = SanitizeSoftwareName(replaceTarget.Name)
		}
	}

	effectiveRoot := cleanSource
	if s.settings.GetRemoveNestedFoldersEnabled() {
		effectiveRoot, _ = simulateFlattenTopDirectory(cleanSource)
	}
	prefRel := normalizePreferredExeRel(opts.PreferredExecutableRel, cleanSource, effectiveRoot)

	destDir := filepath.Join(installPath, softwareName)
	targetArchivePath := ""
	if opts.CreateArchive {
		targetArchivePath = filepath.Join(archDir, softwareName+".zip")
	}

	installExists := dirExists(destDir)
	archiveExists := targetArchivePath != "" && fileExists(targetArchivePath)
	existingManaged, _ := s.findManagedByPaths(destDir, targetArchivePath)

	if !allowOverride && (installExists || archiveExists || existingManaged != nil) {
		var curVer, inVer string
		if existingManaged != nil && existingManaged.ExecutablePath != "" {
			curVer = winutil.GetFileVersion(existingManaged.ExecutablePath)
		}
		if prefRel != "" {
			if candExe := filepath.Join(effectiveRoot, prefRel); fileExists(candExe) {
				inVer = winutil.GetFileVersion(candExe)
			}
		}
		if inVer == "" {
			if previewExes := sortExternalExecutables(effectiveRoot, s.FindExecutablesInDirectory(effectiveRoot)); len(previewExes) > 0 {
				inVer = winutil.GetFileVersion(previewExes[0])
			}
		}
		isUpdate := existingManaged != nil && curVer != "" && inVer != "" && CompareVersions(inVer, curVer) > 0
		return AddResult{
			Type: AddDuplicate,
			DuplicateInfo: &DuplicateInfo{
				SourceType:              SourceDirectory,
				SourcePath:              cleanSource,
				InstallRootPath:         installPath,
				IntendedName:            softwareName,
				TargetInstallPath:       destDir,
				TargetArchivePath:       targetArchivePath,
				InstallDirExists:        installExists,
				ArchiveExists:           archiveExists,
				ExistingManagedSoftware: existingManaged,
				IsVersionUpdate:         isUpdate,
				TargetPathCollides:      installExists || archiveExists,
				CurrentVersion:          curVer,
				IncomingVersion:         inVer,
				PreferredExecutableRel:  prefRel,
				CreateArchive:           opts.CreateArchive,
			},
		}
	}

	// 先复制到临时 staging 目录，验证可执行文件并展开嵌套目录后再替换目标目录，
	// 防止覆盖/替换模式在复制失败时破坏原有软件。
	stagingDir, err := os.MkdirTemp(installPath, ".carrydock_staging_")
	if err != nil {
		return AddResult{Type: AddError, Err: fmt.Errorf("创建临时目录失败: %w", err)}
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	logger.Info("开始复制文件夹到暂存目录: %s -> %s", cleanSource, stagingDir)
	if err := copyDirectory(cleanSource, stagingDir); err != nil {
		return AddResult{Type: AddError, Err: fmt.Errorf("复制文件夹失败: %w", err)}
	}

	if s.settings.GetRemoveNestedFoldersEnabled() {
		if flattened := FlattenRedundantTopDirectories(stagingDir); flattened {
			logger.Info("已自动展开嵌套目录: %s", stagingDir)
		}
	}

	executables := s.FindExecutablesInDirectory(stagingDir)
	if len(executables) == 0 {
		return AddResult{Type: AddError, Err: errors.New("在文件夹中未找到可执行文件")}
	}

	// 非覆盖且未跳过版本匹配时，检查是否属于已托管旧版本软件的新目录/新版本。
	if !allowOverride && !skipVersionMatch {
		if matched, curVer, inVer := s.findMatchingManagedForIncoming(softwareName, executables); matched != nil {
			return AddResult{
				Type: AddDuplicate,
				DuplicateInfo: &DuplicateInfo{
					SourceType:              SourceDirectory,
					SourcePath:              cleanSource,
					InstallRootPath:         installPath,
					IntendedName:            softwareName,
					TargetInstallPath:       destDir,
					TargetArchivePath:       targetArchivePath,
					InstallDirExists:        dirExists(matched.InstallPath),
					ArchiveExists:           false,
					ExistingManagedSoftware: matched,
					IsVersionUpdate:         true,
					TargetPathCollides:      false,
					CurrentVersion:          curVer,
					IncomingVersion:         inVer,
					PreferredExecutableRel:  prefRel,
					CreateArchive:           opts.CreateArchive,
				},
			}
		}
	}

	// 验证通过后执行覆盖/替换准备。
	var carryover overrideCarryover
	if allowOverride {
		carryover, err = s.prepareForOverride(destDir, targetArchivePath, "", replaceTarget)
		if err != nil {
			return AddResult{Type: AddError, Err: err}
		}
	}

	// 可选将整理后的目录打包为 ZIP 存入归档根目录，使其具备与压缩包导入完全一致的归档与重托管能力。
	createdArchive := false
	if opts.CreateArchive && targetArchivePath != "" {
		logger.Info("开始打包目录归档: %s -> %s", stagingDir, targetArchivePath)
		if err := archive.CreateZipFromDirectory(stagingDir, targetArchivePath); err != nil {
			_ = os.Remove(targetArchivePath)
			return AddResult{Type: AddError, Err: fmt.Errorf("打包归档文件失败: %w", err)}
		}
		createdArchive = true
	}

	// 将 staging 目录原子移动到目标安装目录。
	if err := os.Rename(stagingDir, destDir); err != nil {
		if createdArchive {
			_ = os.Remove(targetArchivePath)
		}
		carryover.rollbackPersist()
		return AddResult{Type: AddError, Err: fmt.Errorf("移动安装目录失败: %w", err)}
	}
	cleanupStaging = false
	if err := carryover.restorePersist(destDir); err != nil {
		logger.Warn("恢复软件升级保留数据出现错误 (%s): %v", softwareName, err)
	}

	// 将找到的可执行路径重映射到最终 destDir。
	mappedExecs := make([]string, 0, len(executables))
	for _, ex := range executables {
		if rel, relErr := filepath.Rel(stagingDir, ex); relErr == nil {
			mappedExecs = append(mappedExecs, filepath.Join(destDir, rel))
		}
	}
	if len(mappedExecs) == 0 {
		mappedExecs = s.FindExecutablesInDirectory(destDir)
	}

	backupPath := ""
	if replaceTarget != nil && replaceTarget.BackupPath != "" && fileExists(replaceTarget.BackupPath) {
		backupPath = replaceTarget.BackupPath
	} else if existingManaged != nil && existingManaged.BackupPath != "" && fileExists(existingManaged.BackupPath) {
		backupPath = existingManaged.BackupPath
	}

	selectedExe := matchPreferredExecutable(mappedExecs, destDir, prefRel)
	if selectedExe == "" && len(mappedExecs) == 1 {
		selectedExe = mappedExecs[0]
	}
	if selectedExe == "" && allowOverride && replaceTarget != nil && replaceTarget.ExecutablePath != "" {
		selectedExe = matchPreviousExecutable(mappedExecs, destDir, replaceTarget.InstallPath, replaceTarget.ExecutablePath)
	}

	if selectedExe != "" {
		if err := s.CompleteSoftwareAddition(PendingAddition{
			SoftwareName:             softwareName,
			InstallPath:              destDir,
			ArchivePath:              targetArchivePath,
			BackupPath:               backupPath,
			PreferredSortOrder:       carryover.preferredOrder,
			CreatedArchive:           createdArchive,
			PreservedLaunchArgs:      carryover.launchArgs,
			PreservedLaunchEnv:       carryover.launchEnv,
			PreservedPortableData:    carryover.portableData,
			PreservedPortableDataDir: carryover.portableDataDir,
			PreservedAltLaunchArgs:   carryover.altLaunchArgs,
			PreservedLaunchPresets:   carryover.launchPresets,
			PreservedPathEntries:     carryover.pathEntries,
			PreservedInstallPath:     carryover.oldInstallPath,
			CatalogSourceID:          carryover.catalogSourceID,
			CatalogPackageID:         carryover.catalogPackageID,
			CatalogVersion:           carryover.catalogVersion,
			PersistPaths:             carryover.persistPaths,
		}, selectedExe); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		return AddResult{Type: AddSuccess}
	}

	return AddResult{
		Type: AddNeedsSelection,
		PendingAddition: &PendingAddition{
			SoftwareName:             softwareName,
			InstallPath:              destDir,
			ArchivePath:              targetArchivePath,
			BackupPath:               backupPath,
			ExecutablePaths:          mappedExecs,
			PreferredSortOrder:       carryover.preferredOrder,
			CreatedArchive:           createdArchive,
			PreservedLaunchArgs:      carryover.launchArgs,
			PreservedLaunchEnv:       carryover.launchEnv,
			PreservedPortableData:    carryover.portableData,
			PreservedPortableDataDir: carryover.portableDataDir,
			PreservedAltLaunchArgs:   carryover.altLaunchArgs,
			PreservedLaunchPresets:   carryover.launchPresets,
			PreservedPathEntries:     carryover.pathEntries,
			PreservedInstallPath:     carryover.oldInstallPath,
			CatalogSourceID:          carryover.catalogSourceID,
			CatalogPackageID:         carryover.catalogPackageID,
			CatalogVersion:           carryover.catalogVersion,
			PersistPaths:             carryover.persistPaths,
		},
	}
}

func validateManagedSourceDir(sourceDir, installPath, archDir string) (string, error) {
	trimmed := strings.TrimSpace(sourceDir)
	if trimmed == "" {
		return "", errors.New("文件夹路径不能为空")
	}
	cleanSource := filepath.Clean(trimmed)
	if abs, err := filepath.Abs(cleanSource); err == nil {
		cleanSource = abs
	}
	if !dirExists(cleanSource) {
		return "", fmt.Errorf("文件夹不存在或无法访问: %s", cleanSource)
	}
	if installPath != "" {
		if winutil.IsPathUnderOrEqual(cleanSource, installPath) {
			return "", ErrExternalDirInsideManaged
		}
		if winutil.IsPathUnderOrEqual(installPath, cleanSource) {
			return "", errors.New("所选文件夹包含 CarryDock 安装目录，无法作为托管软件导入")
		}
	}
	if archDir != "" {
		if winutil.IsPathUnderOrEqual(cleanSource, archDir) {
			return "", ErrExternalDirInsideManaged
		}
		if winutil.IsPathUnderOrEqual(archDir, cleanSource) {
			return "", errors.New("所选文件夹包含 CarryDock 归档目录，无法作为托管软件导入")
		}
	}
	return cleanSource, nil
}

// simulateFlattenTopDirectory 只读模拟 FlattenRedundantTopDirectories 的顶层单目录展开行为。
func simulateFlattenTopDirectory(root string) (effectiveRoot, flattenedRel string) {
	cur := root
	for range 8 {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) == 0 {
			break
		}
		var retained []os.DirEntry
		for _, ent := range entries {
			if isIgnorableArchiveArtifact(ent.Name(), ent.IsDir()) {
				continue
			}
			retained = append(retained, ent)
		}
		if len(retained) != 1 || !retained[0].IsDir() {
			break
		}
		nestedName := retained[0].Name()
		if nestedName == "" || nestedName == "." || nestedName == ".." || strings.HasPrefix(nestedName, ".") {
			break
		}
		nestedPath := filepath.Join(cur, nestedName)
		nestedEntries, err := os.ReadDir(nestedPath)
		if err != nil || len(nestedEntries) == 0 {
			break
		}
		cur = nestedPath
	}
	if cur != root {
		if rel, err := filepath.Rel(root, cur); err == nil && rel != "" && rel != "." && !strings.HasPrefix(rel, "..") {
			flattenedRel = rel
		}
	}
	return cur, flattenedRel
}

func normalizePreferredExeRel(raw, sourceRoot, effectiveRoot string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) {
		if effectiveRoot != "" {
			if rel, err := filepath.Rel(effectiveRoot, trimmed); err == nil && rel != "" && rel != "." && !strings.HasPrefix(rel, "..") {
				return filepath.Clean(rel)
			}
		}
		if sourceRoot != "" {
			if rel, err := filepath.Rel(sourceRoot, trimmed); err == nil && rel != "" && rel != "." && !strings.HasPrefix(rel, "..") {
				return filepath.Clean(rel)
			}
		}
		return ""
	}
	clean := filepath.Clean(trimmed)
	if clean == "." || strings.HasPrefix(clean, "..") {
		return ""
	}
	return clean
}

func matchPreferredExecutable(mappedExecs []string, destDir, prefRel string) string {
	if prefRel == "" || len(mappedExecs) == 0 {
		return ""
	}
	cleanPref := filepath.Clean(prefRel)
	for _, ex := range mappedExecs {
		if rel, err := filepath.Rel(destDir, ex); err == nil && strings.EqualFold(filepath.Clean(rel), cleanPref) {
			return ex
		}
	}
	return ""
}

func (s *Service) addFromArchiveFile(
	archivePath, installPath string,
	format archive.Format,
	allowOverride bool,
	customName string,
	replaceTarget *model.Software,
) AddResult {
	isFromBackup := s.isBackupFilePath(archivePath)
	fallbackName := archive.StripArchiveExtension(archivePath)
	if customName == "" && isFromBackup {
		fallbackName = stripBackupTimestamp(fallbackName)
	}
	nameInput := customName
	if nameInput == "" {
		nameInput = fallbackName
	}
	softwareName := SanitizeSoftwareName(nameInput)
	// 若是替换旧版本且旧软件名称本身不含版本号（如 7-Zip、Everything），沿用旧目录名以原地升级
	if allowOverride && replaceTarget != nil && customName == "" {
		if _, oldHasVer := normalizeSoftwareIdentityName(replaceTarget.Name); !oldHasVer && strings.TrimSpace(replaceTarget.Name) != "" {
			softwareName = SanitizeSoftwareName(replaceTarget.Name)
		}
	}

	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return AddResult{Type: AddError, Err: err}
	}

	destDir := filepath.Join(installPath, softwareName)
	var targetArchivePath string
	var backupPath string
	var sameSourceAsDest bool

	if isFromBackup {
		// 从 backup 恢复时保留原备份文件位置，不额外复制一份损坏的副本到归档根目录。
		targetArchivePath = ""
		backupPath = archivePath
		sameSourceAsDest = true
	} else {
		archiveFileName := buildArchiveFileName(softwareName, filepath.Base(archivePath))
		targetArchivePath = filepath.Join(archDir, archiveFileName)
		sameSourceAsDest = winutil.SamePath(archivePath, targetArchivePath)
	}

	installExists := dirExists(destDir)
	archiveExists := !isFromBackup && !sameSourceAsDest && fileExists(targetArchivePath)
	existingManaged, _ := s.findManagedByPaths(destDir, targetArchivePath)

	if !allowOverride && (installExists || archiveExists || existingManaged != nil) {
		conflictArchive := targetArchivePath
		if conflictArchive == "" {
			conflictArchive = backupPath
		}
		var curVer string
		if existingManaged != nil && existingManaged.ExecutablePath != "" {
			curVer = winutil.GetFileVersion(existingManaged.ExecutablePath)
		}
		return AddResult{
			Type: AddDuplicate,
			DuplicateInfo: &DuplicateInfo{
				SourceType:              SourceArchive,
				SourcePath:              archivePath,
				InstallRootPath:         installPath,
				IntendedName:            softwareName,
				TargetInstallPath:       destDir,
				TargetArchivePath:       conflictArchive,
				InstallDirExists:        installExists,
				ArchiveExists:           archiveExists,
				ExistingManagedSoftware: existingManaged,
				TargetPathCollides:      installExists || archiveExists,
				CurrentVersion:          curVer,
			},
		}
	}

	// 先解压到临时 staging 目录，验证确实包含可执行文件后再替换目标目录，
	// 防止覆盖/替换模式在解压失败时毁掉旧软件。
	stagingDir, err := os.MkdirTemp(installPath, ".carrydock_staging_")
	if err != nil {
		return AddResult{Type: AddError, Err: fmt.Errorf("创建临时解压目录失败: %w", err)}
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	logger.Info("开始解压归档 (%s): %s -> %s", format.String(), archivePath, stagingDir)
	if err := archive.Extract(archivePath, stagingDir, format); err != nil {
		return AddResult{Type: AddError, Err: err}
	}

	if s.settings.GetRemoveNestedFoldersEnabled() {
		if flattened := FlattenRedundantTopDirectories(stagingDir); flattened {
			logger.Info("已自动展开嵌套目录: %s", stagingDir)
		}
	}

	executables := s.FindExecutablesInDirectory(stagingDir)
	if len(executables) == 0 {
		return AddResult{Type: AddError, Err: errors.New("在压缩包中未找到可执行文件")}
	}

	// 非覆盖且未指定自定义名时，检查是否属于已托管旧版本软件的新包/新版本
	if !allowOverride && customName == "" && !isFromBackup {
		if matched, curVer, inVer := s.findMatchingManagedForIncoming(softwareName, executables); matched != nil {
			return AddResult{
				Type: AddDuplicate,
				DuplicateInfo: &DuplicateInfo{
					SourceType:              SourceArchive,
					SourcePath:              archivePath,
					InstallRootPath:         installPath,
					IntendedName:            softwareName,
					TargetInstallPath:       destDir,
					TargetArchivePath:       targetArchivePath,
					InstallDirExists:        dirExists(matched.InstallPath),
					ArchiveExists:           false,
					ExistingManagedSoftware: matched,
					IsVersionUpdate:         true,
					TargetPathCollides:      false,
					CurrentVersion:          curVer,
					IncomingVersion:         inVer,
				},
			}
		}
	}

	// 验证通过后执行覆盖/替换准备与归档复制。
	var carryover overrideCarryover
	if allowOverride {
		overrideArchive := targetArchivePath
		if sameSourceAsDest {
			overrideArchive = ""
		}
		carryover, err = s.prepareForOverride(destDir, overrideArchive, archivePath, replaceTarget)
		if err != nil {
			return AddResult{Type: AddError, Err: err}
		}
	}

	createdArchive := false
	if !isFromBackup && !sameSourceAsDest && targetArchivePath != "" {
		if err := copyFile(archivePath, targetArchivePath); err != nil {
			return AddResult{Type: AddError, Err: fmt.Errorf("归档源压缩包失败: %w", err)}
		}
		createdArchive = true
	}

	// 将 staging 目录原子移动到目标安装目录。
	if err := os.Rename(stagingDir, destDir); err != nil {
		if createdArchive {
			_ = os.Remove(targetArchivePath)
		}
		carryover.rollbackPersist()
		return AddResult{Type: AddError, Err: fmt.Errorf("移动解压目录失败: %w", err)}
	}
	cleanupStaging = false
	if err := carryover.restorePersist(destDir); err != nil {
		logger.Warn("恢复软件升级保留数据出现错误 (%s): %v", softwareName, err)
	}

	// 将找到的可执行路径重映射到最终 destDir。
	mappedExecs := make([]string, 0, len(executables))
	for _, ex := range executables {
		if rel, relErr := filepath.Rel(stagingDir, ex); relErr == nil {
			mappedExecs = append(mappedExecs, filepath.Join(destDir, rel))
		}
	}
	if len(mappedExecs) == 0 {
		mappedExecs = s.FindExecutablesInDirectory(destDir)
	}

	finalArchivePath := targetArchivePath
	if isFromBackup && existingManaged != nil && existingManaged.ArchivePath != "" && fileExists(existingManaged.ArchivePath) {
		finalArchivePath = existingManaged.ArchivePath
	}
	if !isFromBackup && backupPath == "" {
		if replaceTarget != nil && replaceTarget.BackupPath != "" && fileExists(replaceTarget.BackupPath) {
			backupPath = replaceTarget.BackupPath
		} else if existingManaged != nil && existingManaged.BackupPath != "" && fileExists(existingManaged.BackupPath) {
			backupPath = existingManaged.BackupPath
		}
	}

	selectedExe := ""
	if len(mappedExecs) == 1 {
		selectedExe = mappedExecs[0]
	} else if allowOverride && replaceTarget != nil && replaceTarget.ExecutablePath != "" {
		selectedExe = matchPreviousExecutable(mappedExecs, destDir, replaceTarget.InstallPath, replaceTarget.ExecutablePath)
	}

	if selectedExe != "" {
		if err := s.CompleteSoftwareAddition(PendingAddition{
			SoftwareName:             softwareName,
			InstallPath:              destDir,
			ArchivePath:              finalArchivePath,
			BackupPath:               backupPath,
			PreferredSortOrder:       carryover.preferredOrder,
			CreatedArchive:           createdArchive,
			PreservedLaunchArgs:      carryover.launchArgs,
			PreservedLaunchEnv:       carryover.launchEnv,
			PreservedPortableData:    carryover.portableData,
			PreservedPortableDataDir: carryover.portableDataDir,
			PreservedAltLaunchArgs:   carryover.altLaunchArgs,
			PreservedLaunchPresets:   carryover.launchPresets,
			PreservedPathEntries:     carryover.pathEntries,
			PreservedInstallPath:     carryover.oldInstallPath,
			CatalogSourceID:          carryover.catalogSourceID,
			CatalogPackageID:         carryover.catalogPackageID,
			CatalogVersion:           carryover.catalogVersion,
			PersistPaths:             carryover.persistPaths,
		}, selectedExe); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		return AddResult{Type: AddSuccess}
	}

	return AddResult{
		Type: AddNeedsSelection,
		PendingAddition: &PendingAddition{
			SoftwareName:             softwareName,
			InstallPath:              destDir,
			ArchivePath:              finalArchivePath,
			BackupPath:               backupPath,
			ExecutablePaths:          mappedExecs,
			PreferredSortOrder:       carryover.preferredOrder,
			CreatedArchive:           createdArchive,
			PreservedLaunchArgs:      carryover.launchArgs,
			PreservedLaunchEnv:       carryover.launchEnv,
			PreservedPortableData:    carryover.portableData,
			PreservedPortableDataDir: carryover.portableDataDir,
			PreservedAltLaunchArgs:   carryover.altLaunchArgs,
			PreservedLaunchPresets:   carryover.launchPresets,
			PreservedPathEntries:     carryover.pathEntries,
			PreservedInstallPath:     carryover.oldInstallPath,
			CatalogSourceID:          carryover.catalogSourceID,
			CatalogPackageID:         carryover.catalogPackageID,
			CatalogVersion:           carryover.catalogVersion,
			PersistPaths:             carryover.persistPaths,
		},
	}
}

func (s *Service) addFromExecutableFile(
	exePath, installPath string,
	allowOverride bool,
	customName string,
	replaceTarget *model.Software,
) AddResult {
	base := filepath.Base(exePath)
	fallback := strings.TrimSuffix(base, filepath.Ext(base))
	if fallback == "" {
		fallback = base
	}
	nameInput := customName
	if nameInput == "" {
		nameInput = fallback
	}
	softwareName := SanitizeSoftwareName(nameInput)
	if allowOverride && replaceTarget != nil && customName == "" {
		if _, oldHasVer := normalizeSoftwareIdentityName(replaceTarget.Name); !oldHasVer && strings.TrimSpace(replaceTarget.Name) != "" {
			softwareName = SanitizeSoftwareName(replaceTarget.Name)
		}
	}

	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return AddResult{Type: AddError, Err: err}
	}

	archiveFileName := buildArchiveFileName(softwareName, base)
	targetArchivePath := filepath.Join(archDir, archiveFileName)
	destDir := filepath.Join(installPath, softwareName)
	sameSourceAsDest := winutil.SamePath(exePath, targetArchivePath)

	installExists := dirExists(destDir)
	archiveExists := !sameSourceAsDest && fileExists(targetArchivePath)
	existingManaged, _ := s.findManagedByPaths(destDir, targetArchivePath)

	var inMeta winutil.FileMetadata
	if !allowOverride {
		inMeta = winutil.GetFileMetadata(exePath)
	}

	if !allowOverride && (installExists || archiveExists || existingManaged != nil) {
		var curVer string
		if existingManaged != nil && existingManaged.ExecutablePath != "" {
			curVer = winutil.GetFileVersion(existingManaged.ExecutablePath)
		}
		isUpdate := existingManaged != nil && curVer != "" && inMeta.Version != "" && CompareVersions(inMeta.Version, curVer) > 0
		return AddResult{
			Type: AddDuplicate,
			DuplicateInfo: &DuplicateInfo{
				SourceType:              SourceExecutable,
				SourcePath:              exePath,
				InstallRootPath:         installPath,
				IntendedName:            softwareName,
				TargetInstallPath:       destDir,
				TargetArchivePath:       targetArchivePath,
				InstallDirExists:        installExists,
				ArchiveExists:           archiveExists,
				ExistingManagedSoftware: existingManaged,
				IsVersionUpdate:         isUpdate,
				TargetPathCollides:      installExists || archiveExists,
				CurrentVersion:          curVer,
				IncomingVersion:         inMeta.Version,
			},
		}
	}

	if !allowOverride && customName == "" {
		if matched, curVer, inVer := s.findMatchingManagedForIncoming(softwareName, []string{exePath}); matched != nil {
			if inVer == "" {
				inVer = inMeta.Version
			}
			return AddResult{
				Type: AddDuplicate,
				DuplicateInfo: &DuplicateInfo{
					SourceType:              SourceExecutable,
					SourcePath:              exePath,
					InstallRootPath:         installPath,
					IntendedName:            softwareName,
					TargetInstallPath:       destDir,
					TargetArchivePath:       targetArchivePath,
					InstallDirExists:        dirExists(matched.InstallPath),
					ArchiveExists:           false,
					ExistingManagedSoftware: matched,
					IsVersionUpdate:         true,
					TargetPathCollides:      false,
					CurrentVersion:          curVer,
					IncomingVersion:         inVer,
				},
			}
		}
	}

	var carryover overrideCarryover
	if allowOverride {
		overrideArchive := targetArchivePath
		if sameSourceAsDest {
			overrideArchive = ""
		}
		carryover, err = s.prepareForOverride(destDir, overrideArchive, exePath, replaceTarget)
		if err != nil {
			return AddResult{Type: AddError, Err: err}
		}
	}

	createdArchive := false
	if !sameSourceAsDest {
		if err := copyFile(exePath, targetArchivePath); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		createdArchive = true
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		if createdArchive {
			_ = os.Remove(targetArchivePath)
		}
		carryover.rollbackPersist()
		return AddResult{Type: AddError, Err: err}
	}
	destExe := filepath.Join(destDir, base)
	if err := copyFile(exePath, destExe); err != nil {
		_ = os.RemoveAll(destDir)
		if createdArchive {
			_ = os.Remove(targetArchivePath)
		}
		carryover.rollbackPersist()
		return AddResult{Type: AddError, Err: err}
	}
	if err := carryover.restorePersist(destDir); err != nil {
		logger.Warn("恢复软件升级保留数据出现错误 (%s): %v", softwareName, err)
	}

	backupPath := ""
	if replaceTarget != nil && replaceTarget.BackupPath != "" && fileExists(replaceTarget.BackupPath) {
		backupPath = replaceTarget.BackupPath
	} else if existingManaged != nil && existingManaged.BackupPath != "" && fileExists(existingManaged.BackupPath) {
		backupPath = existingManaged.BackupPath
	}

	if err := s.CompleteSoftwareAddition(PendingAddition{
		SoftwareName:             softwareName,
		InstallPath:              destDir,
		ArchivePath:              targetArchivePath,
		BackupPath:               backupPath,
		PreferredSortOrder:       carryover.preferredOrder,
		CreatedArchive:           createdArchive,
		PreservedLaunchArgs:      carryover.launchArgs,
		PreservedLaunchEnv:       carryover.launchEnv,
		PreservedPortableData:    carryover.portableData,
		PreservedPortableDataDir: carryover.portableDataDir,
		PreservedAltLaunchArgs:   carryover.altLaunchArgs,
		PreservedLaunchPresets:   carryover.launchPresets,
		PreservedPathEntries:     carryover.pathEntries,
		PreservedInstallPath:     carryover.oldInstallPath,
		CatalogSourceID:          carryover.catalogSourceID,
		CatalogPackageID:         carryover.catalogPackageID,
		CatalogVersion:           carryover.catalogVersion,
		PersistPaths:             carryover.persistPaths,
	}, destExe); err != nil {
		return AddResult{Type: AddError, Err: err}
	}
	return AddResult{Type: AddSuccess}
}

// CompleteSoftwareAddition 将用户选定主程序后的待添加软件写入 software_list.json。
func (s *Service) CompleteSoftwareAddition(pending PendingAddition, selectedExe string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}

	// 去重：若同安装路径已存在记录，先移除避免重复条目，并继承未显式覆盖的关联路径与启动配置。
	var prevBackupPath, prevArchivePath, prevLaunchArgs string
	var prevLaunchEnv, prevAltLaunchArgs map[string]string
	var prevPortableData bool
	var prevPortableDataDir string
	var prevLaunchPresets []model.LaunchPreset
	var prevPathEntries []string
	var prevInstallPath string
	var prevCatalogSourceID, prevCatalogPackageID, prevCatalogVersion string
	var prevPersistPaths []string
	filtered := make([]model.Software, 0, len(list))
	for _, item := range list {
		if winutil.SamePath(item.InstallPath, pending.InstallPath) {
			prevBackupPath = item.BackupPath
			prevArchivePath = item.ArchivePath
			prevLaunchArgs = item.LaunchArgs
			prevLaunchEnv = cloneStringMap(item.LaunchEnv)
			prevPortableData = item.PortableData
			prevPortableDataDir = item.PortableDataDir
			prevAltLaunchArgs = cloneStringMap(item.AltLaunchArgs)
			prevLaunchPresets = cloneLaunchPresets(item.LaunchPresets)
			prevPathEntries = slices.Clone(item.PathEntries)
			prevInstallPath = item.InstallPath
			prevCatalogSourceID = item.CatalogSourceID
			prevCatalogPackageID = item.CatalogPackageID
			prevCatalogVersion = item.CatalogVersion
			prevPersistPaths = slices.Clone(item.PersistPaths)
			continue
		}
		filtered = append(filtered, item)
	}
	list = filtered

	order := nextSortOrder(list)
	if pending.PreferredSortOrder != nil {
		order = *pending.PreferredSortOrder
		for i := range list {
			if list[i].SortOrder >= order {
				list[i].SortOrder++
			}
		}
	}

	name := pending.SoftwareName
	if name == "" {
		name = filepath.Base(pending.InstallPath)
	}
	archivePath := pending.ArchivePath
	if archivePath == "" && prevArchivePath != "" && fileExists(prevArchivePath) {
		archivePath = prevArchivePath
	}
	backupPath := pending.BackupPath
	if backupPath == "" && s.isBackupFilePath(pending.ArchivePath) {
		backupPath = pending.ArchivePath
	}
	if backupPath == "" && prevBackupPath != "" && fileExists(prevBackupPath) {
		backupPath = prevBackupPath
	}

	launchArgs := strings.TrimSpace(pending.PreservedLaunchArgs)
	if launchArgs == "" {
		launchArgs = strings.TrimSpace(prevLaunchArgs)
	}
	launchEnv := cloneStringMap(pending.PreservedLaunchEnv)
	if len(launchEnv) == 0 {
		launchEnv = prevLaunchEnv
	}
	portableData := pending.PreservedPortableData || prevPortableData
	portableDataDir := strings.TrimSpace(pending.PreservedPortableDataDir)
	if portableDataDir == "" {
		portableDataDir = strings.TrimSpace(prevPortableDataDir)
	}
	if portableDataDir != "" {
		defaultForNew := s.DefaultPortableDataDir(model.Software{Name: name, InstallPath: pending.InstallPath})
		if defaultForNew != "" && winutil.SamePath(portableDataDir, defaultForNew) {
			portableDataDir = ""
		}
	}
	altLaunchArgs := normalizeAltLaunchArgs(pending.InstallPath, selectedExe, pending.PreservedAltLaunchArgs)
	if len(altLaunchArgs) == 0 {
		altLaunchArgs = normalizeAltLaunchArgs(pending.InstallPath, selectedExe, prevAltLaunchArgs)
	}
	launchPresets := normalizeLaunchPresets(pending.InstallPath, selectedExe, pending.PreservedLaunchPresets)
	if len(launchPresets) == 0 {
		launchPresets = normalizeLaunchPresets(pending.InstallPath, selectedExe, prevLaunchPresets)
	}
	rawPathEntries := pending.PreservedPathEntries
	oldRoot := pending.PreservedInstallPath
	if len(rawPathEntries) == 0 {
		rawPathEntries = prevPathEntries
		oldRoot = prevInstallPath
	}
	var finalPathEntries []string
	if len(rawPathEntries) > 0 {
		remapped := remapPathEntries(rawPathEntries, oldRoot, pending.InstallPath)
		for _, dir := range remapped {
			if dirExists(dir) {
				finalPathEntries = append(finalPathEntries, dir)
			}
		}
		if len(finalPathEntries) > 0 {
			if _, addErr := s.userPath.AddUserPathDirs(finalPathEntries); addErr != nil && !errors.Is(addErr, errors.ErrUnsupported) {
				logger.Warn("覆盖安装后同步用户 Path 失败 (%s): %v", name, addErr)
			}
		}
	}

	catalogSourceID := strings.TrimSpace(pending.CatalogSourceID)
	if catalogSourceID == "" {
		catalogSourceID = strings.TrimSpace(prevCatalogSourceID)
	}
	catalogPackageID := strings.TrimSpace(pending.CatalogPackageID)
	if catalogPackageID == "" {
		catalogPackageID = strings.TrimSpace(prevCatalogPackageID)
	}
	catalogVersion := strings.TrimSpace(pending.CatalogVersion)
	if catalogVersion == "" {
		catalogVersion = strings.TrimSpace(prevCatalogVersion)
	}
	persistPaths := MergePersistPaths(prevPersistPaths, pending.PersistPaths)

	list = append(list, model.Software{
		ID:               newUUID(),
		Name:             name,
		InstallPath:      pending.InstallPath,
		ExecutablePath:   selectedExe,
		ArchivePath:      archivePath,
		BackupPath:       backupPath,
		LaunchArgs:       launchArgs,
		LaunchEnv:        launchEnv,
		PortableData:     portableData,
		PortableDataDir:  portableDataDir,
		AltLaunchArgs:    altLaunchArgs,
		LaunchPresets:    launchPresets,
		PathEntries:      finalPathEntries,
		CatalogSourceID:  catalogSourceID,
		CatalogPackageID: catalogPackageID,
		CatalogVersion:   catalogVersion,
		PersistPaths:     persistPaths,
		Status:           model.StatusManaged,
		SortOrder:        order,
	})
	s.syncManagedBackups(list, true)
	logger.Info("完成软件添加纳管: 名称=%s, 安装目录=%s, 主程序=%s, 归档=%s, 备份=%s", name, pending.InstallPath, selectedExe, archivePath, list[len(list)-1].BackupPath)
	return s.saveManagedSoftware(list)
}

// CancelPendingAddition 安全清理待添加软件产生的临时文件；不会删除原本已存在的归档文件。
func (s *Service) CancelPendingAddition(pending PendingAddition) {
	logger.Info("用户取消软件添加，清理临时文件: 安装目录=%s (清理新建归档=%v)", pending.InstallPath, pending.CreatedArchive)
	if pending.InstallPath != "" {
		_ = os.RemoveAll(pending.InstallPath)
	}
	if pending.CreatedArchive && pending.ArchivePath != "" {
		_ = os.Remove(pending.ArchivePath)
	}
}

// RehostSoftware 当安装目录丢失而归档或备份仍存在时，从归档/备份重新解压恢复。
func (s *Service) RehostSoftware(sw model.Software) AddResult {
	if sw.InstallPath == "" {
		return AddResult{Type: AddError, Err: errors.New("安装路径未知，无法重新托管")}
	}
	sourceArchive := s.resolveRehostSource(sw)
	if sourceArchive == "" {
		return AddResult{Type: AddError, Err: errors.New("归档与备份文件均不存在，无法重新托管")}
	}
	logger.Info("开始重新托管软件: 名称=%s, 源归档=%s -> %s", sw.Name, sourceArchive, sw.InstallPath)

	format := archive.DetectFormat(sourceArchive)
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(sourceArchive)), ".")
	allowed := s.settings.GetExecutableExtensions()

	parentDir := filepath.Dir(sw.InstallPath)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return AddResult{Type: AddError, Err: err}
	}

	stagingDir, err := os.MkdirTemp(parentDir, ".carrydock_staging_")
	if err != nil {
		return AddResult{Type: AddError, Err: err}
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	if format != archive.FormatUnknown {
		if err := archive.Extract(sourceArchive, stagingDir, format); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		if s.settings.GetRemoveNestedFoldersEnabled() {
			FlattenRedundantTopDirectories(stagingDir)
		}
		execs := s.FindExecutablesInDirectory(stagingDir)
		if len(execs) == 0 {
			return AddResult{Type: AddError, Err: errors.New("未能在归档内容中发现可执行程序")}
		}
		if dirExists(sw.InstallPath) {
			_ = os.RemoveAll(sw.InstallPath)
		}
		if err := os.Rename(stagingDir, sw.InstallPath); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		cleanupStaging = false

		mapped := make([]string, 0, len(execs))
		for _, ex := range execs {
			if rel, relErr := filepath.Rel(stagingDir, ex); relErr == nil {
				mapped = append(mapped, filepath.Join(sw.InstallPath, rel))
			}
		}
		if len(mapped) == 1 {
			if err := s.CompleteSoftwareRehost(sw.ID, sw.InstallPath, sourceArchive, mapped[0]); err != nil {
				return AddResult{Type: AddError, Err: err}
			}
			return AddResult{Type: AddSuccess}
		}
		return AddResult{
			Type: AddNeedsSelection,
			PendingAddition: &PendingAddition{
				SoftwareName:       sw.Name,
				InstallPath:        sw.InstallPath,
				ArchivePath:        sourceArchive,
				ExecutablePaths:    mapped,
				ExistingSoftwareID: sw.ID,
				CreatedArchive:     false,
			},
		}
	} else if slices.Contains(allowed, ext) {
		destExe := filepath.Join(stagingDir, filepath.Base(sourceArchive))
		if err := copyFile(sourceArchive, destExe); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		if dirExists(sw.InstallPath) {
			_ = os.RemoveAll(sw.InstallPath)
		}
		if err := os.Rename(stagingDir, sw.InstallPath); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		cleanupStaging = false
		finalExe := filepath.Join(sw.InstallPath, filepath.Base(sourceArchive))
		if err := s.CompleteSoftwareRehost(sw.ID, sw.InstallPath, sourceArchive, finalExe); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		return AddResult{Type: AddSuccess}
	}
	return AddResult{Type: AddError, Err: fmt.Errorf("不支持的归档格式: %s", filepath.Ext(sourceArchive))}
}

func (s *Service) resolveRehostSource(sw model.Software) string {
	if sw.ArchivePath != "" && fileExists(sw.ArchivePath) {
		return sw.ArchivePath
	}
	if sw.BackupPath != "" && fileExists(sw.BackupPath) {
		return sw.BackupPath
	}
	// 在归档目录按文件名或名称前缀回退查找
	if archDir, err := s.ResolveArchiveDirectoryPath(); err == nil {
		expected := ""
		if sw.ArchivePath != "" {
			expected = filepath.Base(sw.ArchivePath)
		}
		var candidates []string
		if entries, err := os.ReadDir(archDir); err == nil {
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				if expected != "" && strings.EqualFold(ent.Name(), expected) {
					return filepath.Join(archDir, ent.Name())
				}
				if expected == "" && strings.HasPrefix(strings.ToLower(ent.Name()), strings.ToLower(sw.Name)) {
					candidates = append(candidates, filepath.Join(archDir, ent.Name()))
				}
			}
		}
		if len(candidates) == 1 {
			return candidates[0]
		}
	}
	// 最后回退查找最新的匹配备份文件
	if backupDir, err := s.ResolveBackupDirectoryPath(); err == nil {
		prefix := strings.ToLower(SanitizeSoftwareName(sw.Name) + "-")
		var matches []string
		if entries, err := os.ReadDir(backupDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasPrefix(strings.ToLower(ent.Name()), prefix) {
					matches = append(matches, filepath.Join(backupDir, ent.Name()))
				}
			}
		}
		if len(matches) > 0 {
			sort.Strings(matches)
			return matches[len(matches)-1]
		}
	}
	return ""
}

// CompleteSoftwareRehost 在用户选定主程序后完成重新托管记录更新。
func (s *Service) CompleteSoftwareRehost(existingID, installPath, sourceArchive, selectedExe string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	idx := -1
	for i := range list {
		if list[i].ID == existingID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("找不到需要更新的软件记录 (ID: %s)", existingID)
	}
	list[idx].InstallPath = installPath
	list[idx].ExecutablePath = selectedExe
	if s.isBackupFilePath(sourceArchive) {
		list[idx].BackupPath = sourceArchive
	} else if sourceArchive != "" {
		list[idx].ArchivePath = sourceArchive
	}
	s.syncManagedBackups(list, true)
	return s.saveManagedSoftware(list)
}

// RenameSoftwareFolder 安全重命名/迁移软件安装文件夹，优先使用原子 os.Rename，并同步更新主程序路径。
func (s *Service) RenameSoftwareFolder(sw model.Software, newFolderName string) error {
	if sw.IsExternal {
		return errors.New("外部快捷方式不支持修改磁盘文件夹，请使用重命名快捷方式功能")
	}
	newFolderName = strings.TrimSpace(newFolderName)
	if newFolderName == "" {
		return errors.New("文件夹名称不能为空")
	}
	if strings.ContainsAny(newFolderName, `\/:*?"<>|`) || newFolderName == "." || newFolderName == ".." {
		return errors.New("文件夹名称包含非法字符或路径分隔符")
	}
	if isWindowsReservedName(newFolderName) {
		return fmt.Errorf("文件夹名称不能为系统保留名: %s", newFolderName)
	}

	oldInstallPath := sw.InstallPath
	if oldInstallPath == "" || !dirExists(oldInstallPath) {
		return errors.New("当前软件文件夹不存在，无法迁移")
	}
	parentDir := filepath.Dir(oldInstallPath)
	newInstallPath := filepath.Join(parentDir, newFolderName)

	if winutil.SamePath(oldInstallPath, newInstallPath) {
		return errors.New("新路径与当前路径相同")
	}
	if _, err := os.Stat(newInstallPath); err == nil {
		return errors.New("目标文件夹已存在，请选择其他名称")
	}

	// 同卷优先原子重命名；失败时回退到复制+删除。
	if err := os.Rename(oldInstallPath, newInstallPath); err != nil {
		if copyErr := copyDirectory(oldInstallPath, newInstallPath); copyErr != nil {
			_ = os.RemoveAll(newInstallPath)
			return fmt.Errorf("迁移文件夹失败: %w", copyErr)
		}
		if rmErr := os.RemoveAll(oldInstallPath); rmErr != nil {
			logger.Warn("删除旧目录失败 (%s): %v", oldInstallPath, rmErr)
		}
	}

	newExecPath := sw.ExecutablePath
	if sw.ExecutablePath != "" {
		if rel, err := filepath.Rel(oldInstallPath, sw.ExecutablePath); err == nil && !strings.HasPrefix(rel, "..") {
			newExecPath = filepath.Join(newInstallPath, rel)
		}
	}

	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == sw.ID {
			oldDefaultPortable := ""
			if strings.TrimSpace(list[i].PortableDataDir) == "" {
				oldDefaultPortable = s.DefaultPortableDataDir(list[i])
			}
			if strings.EqualFold(list[i].Name, filepath.Base(oldInstallPath)) {
				list[i].Name = newFolderName
			}
			list[i].InstallPath = newInstallPath
			list[i].ExecutablePath = newExecPath
			if oldDefaultPortable != "" && dirExists(oldDefaultPortable) {
				newDefaultPortable := s.DefaultPortableDataDir(list[i])
				if newDefaultPortable != "" && !winutil.SamePath(oldDefaultPortable, newDefaultPortable) {
					if !dirExists(newDefaultPortable) {
						if err := os.Rename(oldDefaultPortable, newDefaultPortable); err != nil {
							list[i].PortableDataDir = oldDefaultPortable
						}
					} else {
						list[i].PortableDataDir = oldDefaultPortable
					}
				}
			}
			if len(list[i].PathEntries) > 0 {
				oldEntries := slices.Clone(list[i].PathEntries)
				remapped := remapPathEntries(oldEntries, oldInstallPath, newInstallPath)
				var toRemove []string
				for _, oldDir := range oldEntries {
					if !winutil.PathListContains(remapped, oldDir) {
						toRemove = append(toRemove, oldDir)
					}
				}
				toRemove = excludeReferencedPathDirs(toRemove, list, sw.ID)
				s.removeUserPathDirsQuiet(toRemove, list[i].Name)

				var toAdd []string
				for _, newDir := range remapped {
					if dirExists(newDir) {
						toAdd = append(toAdd, newDir)
					}
				}
				if len(toAdd) > 0 {
					if _, addErr := s.userPath.AddUserPathDirs(toAdd); addErr != nil && !errors.Is(addErr, errors.ErrUnsupported) {
						logger.Warn("迁移软件用户 Path 失败 (%s): %v", list[i].Name, addErr)
					}
				}
				list[i].PathEntries = remapped
			}
			logger.Info("完成软件目录重命名/迁移: %s -> %s", oldInstallPath, newInstallPath)
			return s.saveManagedSoftware(list)
		}
	}
	return fmt.Errorf("未找到指定软件记录 (ID: %s)", sw.ID)
}

// FlattenRedundantTopDirectories 循环展开多余的单一顶层嵌套文件夹。
// 修复了原版仅展开一层以及子目录与自身同名（如 foo/foo/app.exe）时命名冲突的 bug。
func FlattenRedundantTopDirectories(root string) bool {
	flattenedAny := false
	for range 8 {
		if !flattenOnce(root) {
			break
		}
		flattenedAny = true
	}
	return flattenedAny
}

func flattenOnce(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) == 0 {
		return false
	}

	var retained []os.DirEntry
	for _, ent := range entries {
		if isIgnorableArchiveArtifact(ent.Name(), ent.IsDir()) {
			_ = os.RemoveAll(filepath.Join(root, ent.Name()))
			continue
		}
		retained = append(retained, ent)
	}
	if len(retained) != 1 || !retained[0].IsDir() {
		return false
	}

	nestedName := retained[0].Name()
	if nestedName == "" || nestedName == "." || nestedName == ".." || strings.HasPrefix(nestedName, ".") {
		return false
	}
	nestedPath := filepath.Join(root, nestedName)
	nestedEntries, err := os.ReadDir(nestedPath)
	if err != nil {
		return false
	}
	if len(nestedEntries) == 0 {
		_ = os.RemoveAll(nestedPath)
		return true
	}

	// 先将 nestedPath 重命名为唯一的临时名，彻底消除 foo/foo 同名冲突！
	tmpNested := filepath.Join(root, fmt.Sprintf(".carrydock_flatten_%d", time.Now().UnixNano()))
	if err := os.Rename(nestedPath, tmpNested); err != nil {
		return false
	}

	for _, child := range nestedEntries {
		src := filepath.Join(tmpNested, child.Name())
		dst := filepath.Join(root, child.Name())
		if err := os.Rename(src, dst); err != nil {
			logger.Warn("展开嵌套目录移动失败 (%s -> %s): %v", src, dst, err)
			return false
		}
	}
	_ = os.RemoveAll(tmpNested)
	return true
}

func isIgnorableArchiveArtifact(name string, isDir bool) bool {
	lower := strings.ToLower(name)
	if isDir && lower == "__macosx" {
		return true
	}
	if lower == ".ds_store" || lower == "thumbs.db" || lower == "desktop.ini" {
		return true
	}
	return strings.HasPrefix(lower, "._")
}

type overrideCarryover struct {
	preferredOrder   *int
	launchArgs       string
	launchEnv        map[string]string
	portableData     bool
	portableDataDir  string
	altLaunchArgs    map[string]string
	launchPresets    []model.LaunchPreset
	pathEntries      []string
	oldInstallPath   string
	catalogSourceID  string
	catalogPackageID string
	catalogVersion   string
	persistPaths     []string
	persistStash     *PersistStash
}

func (c *overrideCarryover) restorePersist(destDir string) error {
	if c == nil || c.persistStash == nil {
		return nil
	}
	err := c.persistStash.RestoreTo(destDir)
	if err == nil {
		c.persistStash = nil
	}
	return err
}

func (c *overrideCarryover) rollbackPersist() {
	if c == nil || c.persistStash == nil {
		return
	}
	c.persistStash.Rollback()
	c.persistStash = nil
}

func (s *Service) prepareForOverride(installPath, archivePath, sourcePath string, replaceTarget *model.Software) (overrideCarryover, error) {
	return s.prepareForOverrideWithPersist(installPath, archivePath, sourcePath, replaceTarget, nil)
}

func (s *Service) prepareForOverrideWithPersist(installPath, archivePath, sourcePath string, replaceTarget *model.Software, extraPersistPaths []string) (overrideCarryover, error) {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return overrideCarryover{}, err
	}
	var removedOrder *int
	var targetOrder *int
	var carryover overrideCarryover
	var removedItems []model.Software
	retained := make([]model.Software, 0, len(list))
	removed := false
	for _, item := range list {
		matchInstall := installPath != "" && winutil.SamePath(item.InstallPath, installPath)
		matchArchive := archivePath != "" && winutil.SamePath(item.ArchivePath, archivePath)
		matchTarget := replaceTarget != nil && ((replaceTarget.ID != "" && item.ID == replaceTarget.ID) ||
			(replaceTarget.InstallPath != "" && winutil.SamePath(item.InstallPath, replaceTarget.InstallPath)))
		if matchInstall || matchArchive || matchTarget {
			order := item.SortOrder
			if matchTarget {
				targetOrder = &order
				carryover.launchArgs = item.LaunchArgs
				carryover.launchEnv = cloneStringMap(item.LaunchEnv)
				carryover.portableData = item.PortableData
				carryover.portableDataDir = strings.TrimSpace(item.PortableDataDir)
				if item.PortableData && carryover.portableDataDir == "" {
					if oldDef := s.DefaultPortableDataDir(item); oldDef != "" && dirExists(oldDef) {
						carryover.portableDataDir = oldDef
					}
				}
				carryover.altLaunchArgs = cloneStringMap(item.AltLaunchArgs)
				carryover.launchPresets = cloneLaunchPresets(item.LaunchPresets)
				carryover.pathEntries = slices.Clone(item.PathEntries)
				carryover.oldInstallPath = item.InstallPath
				carryover.catalogSourceID = item.CatalogSourceID
				carryover.catalogPackageID = item.CatalogPackageID
				carryover.catalogVersion = item.CatalogVersion
				carryover.persistPaths = MergePersistPaths(carryover.persistPaths, item.PersistPaths)
			} else {
				if removedOrder == nil {
					removedOrder = &order
				}
				carryover.persistPaths = MergePersistPaths(carryover.persistPaths, item.PersistPaths)
			}
			removedItems = append(removedItems, item)
			removed = true
			continue
		}
		retained = append(retained, item)
	}
	if targetOrder != nil {
		removedOrder = targetOrder
	}
	if len(removedItems) > 0 && carryover.oldInstallPath == "" && carryover.launchArgs == "" && len(carryover.launchEnv) == 0 && !carryover.portableData && len(carryover.altLaunchArgs) == 0 && len(carryover.launchPresets) == 0 && len(carryover.pathEntries) == 0 {
		first := removedItems[0]
		carryover.launchArgs = first.LaunchArgs
		carryover.launchEnv = cloneStringMap(first.LaunchEnv)
		carryover.portableData = first.PortableData
		carryover.portableDataDir = strings.TrimSpace(first.PortableDataDir)
		if first.PortableData && carryover.portableDataDir == "" {
			if oldDef := s.DefaultPortableDataDir(first); oldDef != "" && dirExists(oldDef) {
				carryover.portableDataDir = oldDef
			}
		}
		carryover.altLaunchArgs = cloneStringMap(first.AltLaunchArgs)
		carryover.launchPresets = cloneLaunchPresets(first.LaunchPresets)
		carryover.pathEntries = slices.Clone(first.PathEntries)
		carryover.oldInstallPath = first.InstallPath
		carryover.catalogSourceID = first.CatalogSourceID
		carryover.catalogPackageID = first.CatalogPackageID
		carryover.catalogVersion = first.CatalogVersion
	}
	if replaceTarget != nil {
		carryover.persistPaths = MergePersistPaths(carryover.persistPaths, replaceTarget.PersistPaths)
	}
	carryover.preferredOrder = removedOrder

	// 在删除旧安装目录和更新托管列表前，先将白名单内的用户配置/数据目录同盘原子迁出。
	allPersistToStash := MergePersistPaths(carryover.persistPaths, extraPersistPaths)
	if len(allPersistToStash) > 0 {
		stashSrc := ""
		if replaceTarget != nil && replaceTarget.InstallPath != "" && dirExists(replaceTarget.InstallPath) {
			stashSrc = replaceTarget.InstallPath
		} else if installPath != "" && dirExists(installPath) {
			stashSrc = installPath
		}
		if stashSrc != "" {
			stashRootParent := filepath.Dir(filepath.Clean(stashSrc))
			if installPath != "" {
				stashRootParent = filepath.Dir(filepath.Clean(installPath))
			}
			stash, stashErr := StashPersistItems(stashRootParent, stashSrc, allPersistToStash)
			if stashErr != nil {
				return overrideCarryover{}, stashErr
			}
			carryover.persistStash = stash
		}
	}

	if removed {
		var oldPathDirs []string
		for _, item := range removedItems {
			for _, d := range item.PathEntries {
				if !winutil.PathListContains(oldPathDirs, d) {
					oldPathDirs = append(oldPathDirs, d)
				}
			}
		}
		oldPathDirs = excludeReferencedPathDirs(oldPathDirs, retained, "")
		s.removeUserPathDirsQuiet(oldPathDirs, "")

		if err := s.saveManagedSoftware(retained); err != nil {
			carryover.rollbackPersist()
			return overrideCarryover{}, err
		}
	}

	if installPath != "" && dirExists(installPath) {
		if err := os.RemoveAll(installPath); err != nil {
			carryover.rollbackPersist()
			return overrideCarryover{}, fmt.Errorf("清理旧安装目录失败: %w", err)
		}
	}
	if replaceTarget != nil && replaceTarget.InstallPath != "" &&
		!winutil.SamePath(replaceTarget.InstallPath, installPath) && dirExists(replaceTarget.InstallPath) {
		if err := os.RemoveAll(replaceTarget.InstallPath); err != nil {
			carryover.rollbackPersist()
			return overrideCarryover{}, fmt.Errorf("清理旧版本安装目录失败: %w", err)
		}
	}

	removeOldArchive := func(p string) error {
		if p == "" || s.isBackupFilePath(p) {
			return nil
		}
		if sourcePath != "" && winutil.SamePath(p, sourcePath) {
			return nil
		}
		if fileExists(p) {
			if err := os.Remove(p); err != nil {
				return fmt.Errorf("清理旧归档文件失败: %w", err)
			}
		}
		return nil
	}
	if err := removeOldArchive(archivePath); err != nil {
		carryover.rollbackPersist()
		return overrideCarryover{}, err
	}
	if replaceTarget != nil && replaceTarget.ArchivePath != "" && !winutil.SamePath(replaceTarget.ArchivePath, archivePath) {
		if err := removeOldArchive(replaceTarget.ArchivePath); err != nil {
			carryover.rollbackPersist()
			return overrideCarryover{}, err
		}
	}
	return carryover, nil
}
