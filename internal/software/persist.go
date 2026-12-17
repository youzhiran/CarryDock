package software

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

// FirstInstallRule 描述软件首次安装（或目标文件/目录尚不存在）时需要自动初始化的占位目录或文件。
type FirstInstallRule struct {
	Path    string
	Kind    string // "dir" 或 "file"
	Content string
}

// PackageInstallArtifact 描述软件库下载到本地的单个构建物及其解包规则。
type PackageInstallArtifact struct {
	LocalPath        string
	OriginalFilename string
	Packer           string // "", "auto", "zip", "7z", "rar", "tar", "tar.gz", "tar.bz2", "tar.xz", "gz", "bz2", "xz", "sfx", "exe", "copy"
	ExtractDir       string
	ExtractTo        string
	Flatten          *bool
}

// PackageInstallRequest 描述通过软件库清单执行本地安装或原地升级的完整参数。
type PackageInstallRequest struct {
	SoftwareName           string
	CustomName             string
	PreferredExecutableRel string
	Artifacts              []PackageInstallArtifact
	AllowOverride          bool
	ReplaceTarget          *model.Software
	RetainArchive          bool
	LaunchArgs             string
	LaunchEnv              map[string]string
	LaunchPresets          []model.LaunchPreset
	PathEntries            []string
	PortableData           bool
	PortableDataDir        string
	PersistPaths           []string
	FirstInstall           []FirstInstallRule
	CatalogSourceID        string
	CatalogPackageID       string
	CatalogVersion         string
}

type stashedPersistEntry struct {
	relPath      string
	originalPath string
	stashedPath  string
	isDir        bool
	moved        bool
}

// PersistStash 记录覆盖升级期间从旧安装目录原子迁出的用户数据，支持无损迁回或失败回滚。
type PersistStash struct {
	stashRoot string
	sourceDir string
	entries   []stashedPersistEntry
}

// NormalizePersistPaths 清洗并校验升级保留白名单路径（仅允许安装目录内的安全相对路径）。
func NormalizePersistPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		clean, ok := normalizeSafeRelativePath(raw)
		if !ok {
			continue
		}
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortFunc(out, func(a, b string) int {
		if la, lb := strings.ToLower(a), strings.ToLower(b); la != lb {
			return strings.Compare(la, lb)
		}
		return strings.Compare(a, b)
	})
	return out
}

// MergePersistPaths 合并两组升级保留白名单路径并去重规范化。
func MergePersistPaths(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	combined := make([]string, 0, len(a)+len(b))
	combined = append(combined, a...)
	combined = append(combined, b...)
	return NormalizePersistPaths(combined)
}

func normalizeSafeRelativePath(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	s = strings.ReplaceAll(s, `\`, "/")
	// 拒绝绝对路径、Windows 盘符路径、UNC 路径与通配符/非法字符
	if strings.HasPrefix(s, "/") || strings.ContainsAny(s, `:*?"<>|`) {
		return "", false
	}
	s = strings.TrimLeft(s, "/")
	s = strings.TrimRight(s, "/")
	parts := strings.Split(s, "/")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", false
		}
		cleaned = append(cleaned, part)
	}
	if len(cleaned) == 0 {
		return "", false
	}
	return strings.Join(cleaned, "/"), true
}

func pruneNestedPersistPaths(paths []string) []string {
	if len(paths) <= 1 {
		return paths
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		pl := strings.ToLower(p)
		nested := false
		for _, kept := range out {
			kl := strings.ToLower(kept)
			if pl == kl || strings.HasPrefix(pl, kl+"/") {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, p)
		}
	}
	return out
}

// StashPersistItems 在删除旧安装目录前，将 persistPaths 指向的用户文件/目录同盘原子迁出到临时目录。
// 零符号链接、零提权、完全兼容 FAT32/exFAT U 盘；中途出错会自动回滚已迁出项。
func StashPersistItems(installRoot, oldInstallDir string, persistPaths []string) (*PersistStash, error) {
	norm := pruneNestedPersistPaths(NormalizePersistPaths(persistPaths))
	if len(norm) == 0 || strings.TrimSpace(oldInstallDir) == "" || !dirExists(oldInstallDir) {
		return nil, nil
	}

	parentDir := strings.TrimSpace(installRoot)
	if parentDir == "" || !dirExists(parentDir) {
		parentDir = filepath.Dir(filepath.Clean(oldInstallDir))
	}
	stashRoot, err := os.MkdirTemp(parentDir, ".carrydock_persist_")
	if err != nil {
		return nil, fmt.Errorf("创建升级数据暂存目录失败: %w", err)
	}

	stash := &PersistStash{
		stashRoot: stashRoot,
		sourceDir: oldInstallDir,
	}

	rollbackAndFail := func(cause error) (*PersistStash, error) {
		stash.Rollback()
		return nil, cause
	}

	for _, rel := range norm {
		origPath, ok := archive.SafeJoin(oldInstallDir, rel)
		if !ok {
			continue
		}
		info, statErr := os.Lstat(origPath)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				continue
			}
			return rollbackAndFail(fmt.Errorf("读取保留路径失败 (%s): %w", rel, statErr))
		}
		// 跳过符号链接，避免将目录外目标误迁入或造成越界覆盖
		if info.Mode()&os.ModeSymlink != 0 {
			logger.Warn("升级保留路径为符号链接，已跳过: %s", origPath)
			continue
		}

		dstPath, ok := archive.SafeJoin(stashRoot, rel)
		if !ok {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return rollbackAndFail(fmt.Errorf("准备暂存子目录失败 (%s): %w", rel, err))
		}

		moved := false
		if err := os.Rename(origPath, dstPath); err == nil {
			moved = true
		} else {
			// 跨卷或目标被临时扫描器占用时回退为复制
			if copyErr := copyPathRecursive(origPath, dstPath, info.IsDir()); copyErr != nil {
				return rollbackAndFail(fmt.Errorf("暂存保留路径失败 (%s): %w", rel, copyErr))
			}
		}

		stash.entries = append(stash.entries, stashedPersistEntry{
			relPath:      rel,
			originalPath: origPath,
			stashedPath:  dstPath,
			isDir:        info.IsDir(),
			moved:        moved,
		})
	}

	if len(stash.entries) == 0 {
		_ = os.RemoveAll(stashRoot)
		return nil, nil
	}
	return stash, nil
}

// Rollback 在升级失败时把已原子迁出的用户数据尽可能完整地移回旧安装目录，并清理暂存目录。
func (ps *PersistStash) Rollback() {
	if ps == nil {
		return
	}
	for i := len(ps.entries) - 1; i >= 0; i-- {
		entry := ps.entries[i]
		if !entry.moved {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(entry.originalPath), 0o755); err != nil {
			logger.Warn("回滚保留路径创建父目录失败 (%s): %v", entry.relPath, err)
			continue
		}
		if err := moveOrMergePath(entry.stashedPath, entry.originalPath, entry.isDir); err != nil {
			logger.Warn("回滚保留路径失败 (%s): %v", entry.relPath, err)
		}
	}
	if ps.stashRoot != "" {
		_ = os.RemoveAll(ps.stashRoot)
	}
	ps.entries = nil
}

// RestoreTo 将暂存的用户文件/目录迁回新安装目录（用户已有文件优先，保留新包自带的其余新增文件）。
func (ps *PersistStash) RestoreTo(newInstallDir string) error {
	if ps == nil || len(ps.entries) == 0 {
		return nil
	}
	var firstErr error
	for _, entry := range ps.entries {
		targetPath, ok := archive.SafeJoin(newInstallDir, entry.relPath)
		if !ok {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("恢复保留路径父目录失败 (%s): %w", entry.relPath, err)
			}
			continue
		}
		if err := moveOrMergePath(entry.stashedPath, targetPath, entry.isDir); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("恢复保留路径失败 (%s): %w", entry.relPath, err)
			}
		}
	}
	if firstErr == nil && ps.stashRoot != "" {
		_ = os.RemoveAll(ps.stashRoot)
		ps.entries = nil
	}
	return firstErr
}

// moveOrMergePath 将 src 原子移动或递归合并到 dst；文件冲突时以 src（用户原有数据）优先。
func moveOrMergePath(src, dst string, isDir bool) error {
	dstInfo, statErr := os.Lstat(dst)
	dstExists := statErr == nil

	if !isDir {
		if dstExists {
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
		}
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
		if err := copyFile(src, dst); err != nil {
			return err
		}
		_ = os.Remove(src)
		return nil
	}

	// src 是目录
	if !dstExists {
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
		if err := copyDirectory(src, dst); err != nil {
			return err
		}
		_ = os.RemoveAll(src)
		return nil
	}

	// 若目标已存在但为文件而非目录，以用户目录优先替换
	if !dstInfo.IsDir() {
		if err := os.Remove(dst); err != nil {
			return err
		}
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
		if err := copyDirectory(src, dst); err != nil {
			return err
		}
		_ = os.RemoveAll(src)
		return nil
	}

	// src 与 dst 均为目录：递归合并，用户子项覆盖新版默认同名文件，保留新版新增文件
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, de := range entries {
		childSrc := filepath.Join(src, de.Name())
		childDst := filepath.Join(dst, de.Name())
		childInfo, err := os.Lstat(childSrc)
		if err != nil {
			return err
		}
		if err := moveOrMergePath(childSrc, childDst, childInfo.IsDir()); err != nil {
			return err
		}
	}
	_ = os.Remove(src)
	return nil
}

func copyPathRecursive(src, dst string, isDir bool) error {
	if !isDir {
		return copyFile(src, dst)
	}
	return copyDirectory(src, dst)
}

// ApplyFirstInstallRules 在安装目录中按声明创建首次安装占位目录或文件（已存在时跳过，绝不覆盖用户数据）。
func ApplyFirstInstallRules(installDir string, rules []FirstInstallRule) error {
	if strings.TrimSpace(installDir) == "" || len(rules) == 0 {
		return nil
	}
	for _, rule := range rules {
		rel, ok := normalizeSafeRelativePath(rule.Path)
		if !ok {
			continue
		}
		target, ok := archive.SafeJoin(installDir, rel)
		if !ok {
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			// 已存在时不覆盖
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(rule.Kind))
		switch kind {
		case "dir", "directory", "folder":
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("创建首次安装目录失败 (%s): %w", rel, err)
			}
		default:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("创建首次安装父目录失败 (%s): %w", rel, err)
			}
			if err := os.WriteFile(target, []byte(rule.Content), 0o644); err != nil {
				return fmt.Errorf("创建首次安装文件失败 (%s): %w", rel, err)
			}
		}
	}
	return nil
}

func resolveArtifactFormat(packer, filename string) (format archive.Format, isCopy bool, err error) {
	switch strings.ToLower(strings.TrimSpace(packer)) {
	case "", "auto":
		if f := archive.DetectFormat(filename); f != archive.FormatUnknown {
			return f, false, nil
		}
		return archive.FormatUnknown, true, nil
	case "zip":
		return archive.FormatZip, false, nil
	case "tar":
		return archive.FormatTar, false, nil
	case "tar.gz", "tgz":
		return archive.FormatTarGz, false, nil
	case "tar.bz2", "tbz", "tbz2":
		return archive.FormatTarBz2, false, nil
	case "tar.xz", "txz":
		return archive.FormatTarXz, false, nil
	case "gz":
		return archive.FormatGz, false, nil
	case "bz2":
		return archive.FormatBz2, false, nil
	case "xz":
		return archive.FormatXz, false, nil
	case "rar":
		return archive.FormatRar, false, nil
	case "7z":
		return archive.FormatSevenZip, false, nil
	case "sfx", "7z-sfx":
		return archive.FormatSFX, false, nil
	case "exe", "copy", "raw", "none":
		return archive.FormatUnknown, true, nil
	default:
		return archive.FormatUnknown, false, fmt.Errorf("不支持的解包器类型: %s", packer)
	}
}

// InstallFromPackageArtifacts 将软件库下载到本地的构建物解压/组装并纳管，完整支持升级期原子数据保护、首次安装初始化、归档留存与启动预设。
func (s *Service) InstallFromPackageArtifacts(req PackageInstallRequest) AddResult {
	installPath := s.settings.GetInstallPath()
	if installPath == "" {
		return AddResult{Type: AddError, Err: errors.New("请先在设置中配置软件安装目录")}
	}
	if len(req.Artifacts) == 0 {
		return AddResult{Type: AddError, Err: errors.New("软件包未提供任何可安装文件")}
	}
	// 若清单提供了自定义便携数据隔离目录，必须在进入解压/覆盖前校验为安装目录内的安全相对路径
	var validatedManifestPortableDir string
	if rawPD := strings.TrimSpace(req.PortableDataDir); rawPD != "" {
		relPD, ok := normalizeSafeRelativePath(rawPD)
		if !ok || strings.ContainsRune(rawPD, '%') {
			return AddResult{Type: AddError, Err: fmt.Errorf("非法的便携数据隔离目录路径: %s", req.PortableDataDir)}
		}
		validatedManifestPortableDir = relPD
	}

	if err := os.MkdirAll(installPath, 0o755); err != nil {
		return AddResult{Type: AddError, Err: err}
	}

	nameInput := strings.TrimSpace(req.CustomName)
	if nameInput == "" {
		nameInput = strings.TrimSpace(req.SoftwareName)
	}
	if nameInput == "" {
		nameInput = strings.TrimSpace(req.CatalogPackageID)
	}
	if nameInput == "" {
		nameInput = archive.StripArchiveExtension(req.Artifacts[0].LocalPath)
	}
	softwareName := SanitizeSoftwareName(nameInput)
	if req.AllowOverride && req.ReplaceTarget != nil && strings.TrimSpace(req.CustomName) == "" {
		if strings.TrimSpace(req.ReplaceTarget.Name) != "" {
			softwareName = SanitizeSoftwareName(req.ReplaceTarget.Name)
		}
	}

	var archDir string
	if req.RetainArchive {
		var err error
		archDir, err = s.ResolveArchiveDirectoryPath()
		if err != nil {
			return AddResult{Type: AddError, Err: err}
		}
	}

	destDir := filepath.Join(installPath, softwareName)
	var targetArchivePath string
	if req.RetainArchive && archDir != "" {
		if len(req.Artifacts) == 1 {
			origName := strings.TrimSpace(req.Artifacts[0].OriginalFilename)
			if origName == "" {
				origName = filepath.Base(req.Artifacts[0].LocalPath)
			}
			targetArchivePath = filepath.Join(archDir, buildArchiveFileName(softwareName, origName))
		} else {
			targetArchivePath = filepath.Join(archDir, softwareName+".zip")
		}
	}

	installExists := dirExists(destDir)
	archiveExists := targetArchivePath != "" && fileExists(targetArchivePath)
	existingManaged, _ := s.findManagedByPaths(destDir, targetArchivePath)
	if !req.AllowOverride && (installExists || archiveExists || existingManaged != nil) {
		var curVer string
		if existingManaged != nil && existingManaged.ExecutablePath != "" {
			curVer = winutil.GetFileVersion(existingManaged.ExecutablePath)
		}
		if curVer == "" && existingManaged != nil {
			curVer = existingManaged.CatalogVersion
		}
		reqCopy := req
		reqCopy.Artifacts = append([]PackageInstallArtifact(nil), req.Artifacts...)
		return AddResult{
			Type: AddDuplicate,
			DuplicateInfo: &DuplicateInfo{
				SourceType:              SourcePackage,
				SourcePath:              req.Artifacts[0].LocalPath,
				InstallRootPath:         installPath,
				IntendedName:            softwareName,
				TargetInstallPath:       destDir,
				TargetArchivePath:       targetArchivePath,
				InstallDirExists:        installExists,
				ArchiveExists:           archiveExists,
				ExistingManagedSoftware: existingManaged,
				TargetPathCollides:      installExists || archiveExists,
				CurrentVersion:          curVer,
				IncomingVersion:         req.CatalogVersion,
				PackageRequest:          &reqCopy,
			},
		}
	}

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

	// 依次组装每个下载构建物到 stagingDir
	for idx, art := range req.Artifacts {
		origName := strings.TrimSpace(art.OriginalFilename)
		if origName == "" {
			origName = filepath.Base(art.LocalPath)
		}
		format, isCopy, fmtErr := resolveArtifactFormat(art.Packer, origName)
		if fmtErr != nil {
			return AddResult{Type: AddError, Err: fmtErr}
		}

		targetBase := stagingDir
		if relTo, ok := normalizeSafeRelativePath(art.ExtractTo); ok {
			joined, safe := archive.SafeJoin(stagingDir, relTo)
			if !safe {
				return AddResult{Type: AddError, Err: fmt.Errorf("非法的目标子目录 extractTo: %s", art.ExtractTo)}
			}
			targetBase = joined
		}
		if err := os.MkdirAll(targetBase, 0o755); err != nil {
			return AddResult{Type: AddError, Err: err}
		}

		if isCopy {
			safeBase := filepath.Base(origName)
			if safeBase == "" || safeBase == "." || safeBase == ".." {
				safeBase = fmt.Sprintf("artifact_%d.bin", idx)
			}
			dstFile := filepath.Join(targetBase, safeBase)
			if err := copyFile(art.LocalPath, dstFile); err != nil {
				return AddResult{Type: AddError, Err: fmt.Errorf("复制软件包文件失败: %w", err)}
			}
			continue
		}

		workDir, err := os.MkdirTemp(installPath, ".carrydock_art_")
		if err != nil {
			return AddResult{Type: AddError, Err: fmt.Errorf("创建临时构建物目录失败: %w", err)}
		}
		if err := archive.Extract(art.LocalPath, workDir, format); err != nil {
			_ = os.RemoveAll(workDir)
			return AddResult{Type: AddError, Err: err}
		}

		srcRoot := workDir
		if strings.TrimSpace(art.ExtractDir) != "" {
			relDir, ok := normalizeSafeRelativePath(art.ExtractDir)
			if !ok {
				_ = os.RemoveAll(workDir)
				return AddResult{Type: AddError, Err: fmt.Errorf("非法的 extractDir 路径: %s", art.ExtractDir)}
			}
			sub, safe := archive.SafeJoin(workDir, relDir)
			if !safe || !dirExists(sub) {
				_ = os.RemoveAll(workDir)
				return AddResult{Type: AddError, Err: fmt.Errorf("归档中未找到指定子目录 extractDir: %s", art.ExtractDir)}
			}
			srcRoot = sub
		} else {
			shouldFlatten := s.settings.GetRemoveNestedFoldersEnabled()
			if art.Flatten != nil {
				shouldFlatten = *art.Flatten
			}
			if shouldFlatten {
				FlattenRedundantTopDirectories(workDir)
			}
		}

		if err := moveOrMergePath(srcRoot, targetBase, true); err != nil {
			_ = os.RemoveAll(workDir)
			return AddResult{Type: AddError, Err: fmt.Errorf("合并解压文件失败: %w", err)}
		}
		_ = os.RemoveAll(workDir)
	}

	executables := s.FindExecutablesInDirectory(stagingDir)
	if len(executables) == 0 {
		return AddResult{Type: AddError, Err: errors.New("在软件包中未找到可执行文件")}
	}

	// 覆盖/升级前原子迁出旧目录中的 persist 白名单数据
	var carryover overrideCarryover
	if req.AllowOverride {
		carryover, err = s.prepareForOverrideWithPersist(destDir, targetArchivePath, "", req.ReplaceTarget, req.PersistPaths)
		if err != nil {
			return AddResult{Type: AddError, Err: err}
		}
	}

	// 可选归档留存到 archivePath
	createdArchive := false
	if req.RetainArchive && targetArchivePath != "" {
		if len(req.Artifacts) == 1 {
			if err := copyFile(req.Artifacts[0].LocalPath, targetArchivePath); err != nil {
				carryover.rollbackPersist()
				return AddResult{Type: AddError, Err: fmt.Errorf("归档源压缩包失败: %w", err)}
			}
		} else {
			if err := archive.CreateZipFromDirectory(stagingDir, targetArchivePath); err != nil {
				_ = os.Remove(targetArchivePath)
				carryover.rollbackPersist()
				return AddResult{Type: AddError, Err: fmt.Errorf("打包归档文件失败: %w", err)}
			}
		}
		createdArchive = true
	}

	// 将 stagingDir 原子移动到最终 destDir
	if err := os.Rename(stagingDir, destDir); err != nil {
		if createdArchive {
			_ = os.Remove(targetArchivePath)
		}
		carryover.rollbackPersist()
		return AddResult{Type: AddError, Err: fmt.Errorf("移动安装目录失败: %w", err)}
	}
	cleanupStaging = false

	// 升级期原子迁回用户保留数据（用户文件优先）
	if err := carryover.restorePersist(destDir); err != nil {
		logger.Warn("恢复软件升级保留数据出现错误 (%s): %v", softwareName, err)
	}

	// 应用首次安装初始化项（不覆盖已存在文件）
	if err := ApplyFirstInstallRules(destDir, req.FirstInstall); err != nil {
		logger.Warn("应用首次安装初始化规则失败 (%s): %v", softwareName, err)
	}

	mappedExecs := make([]string, 0, len(executables))
	for _, ex := range executables {
		if rel, relErr := filepath.Rel(stagingDir, ex); relErr == nil {
			mappedExecs = append(mappedExecs, filepath.Join(destDir, rel))
		}
	}
	if len(mappedExecs) == 0 {
		mappedExecs = s.FindExecutablesInDirectory(destDir)
	}

	prefRel := normalizePreferredExeRel(req.PreferredExecutableRel, "", "")
	selectedExe := matchPreferredExecutable(mappedExecs, destDir, prefRel)
	if selectedExe == "" && prefRel != "" {
		// 若清单显式指定了相对路径且文件存在，直接采用（例如扩展名不在默认白名单但为有效启动程序）
		if candidate, ok := archive.SafeJoin(destDir, prefRel); ok && fileExists(candidate) {
			selectedExe = candidate
		}
	}
	if selectedExe == "" && req.AllowOverride && req.ReplaceTarget != nil && req.ReplaceTarget.ExecutablePath != "" {
		selectedExe = matchPreviousExecutable(mappedExecs, destDir, req.ReplaceTarget.InstallPath, req.ReplaceTarget.ExecutablePath)
	}
	if selectedExe == "" && len(mappedExecs) == 1 {
		selectedExe = mappedExecs[0]
	}

	// 合并启动预设、环境变量、PATH 与数据隔离（升级时保留用户既有自定义，首次安装采用清单声明）
	launchArgs := carryover.launchArgs
	if strings.TrimSpace(launchArgs) == "" {
		launchArgs = strings.TrimSpace(req.LaunchArgs)
	}
	launchEnv := cloneStringMap(carryover.launchEnv)
	if len(launchEnv) == 0 && len(req.LaunchEnv) > 0 {
		launchEnv = cloneStringMap(req.LaunchEnv)
	}
	portableData := carryover.portableData || req.PortableData
	portableDataDir := carryover.portableDataDir
	if portableDataDir == "" && validatedManifestPortableDir != "" {
		if joined, safe := archive.SafeJoin(destDir, validatedManifestPortableDir); safe {
			portableDataDir = joined
		}
	}
	launchPresets := carryover.launchPresets
	if len(launchPresets) == 0 && len(req.LaunchPresets) > 0 {
		launchPresets = make([]model.LaunchPreset, 0, len(req.LaunchPresets))
		for _, p := range req.LaunchPresets {
			preset := p
			if strings.TrimSpace(preset.ID) == "" {
				preset.ID = newUUID()
			}
			if relExe, ok := normalizeSafeRelativePath(preset.ExecutablePath); ok {
				if joined, safe := archive.SafeJoin(destDir, relExe); safe {
					preset.ExecutablePath = joined
				}
			}
			launchPresets = append(launchPresets, preset)
		}
	}
	pathEntries := carryover.pathEntries
	oldInstallPath := carryover.oldInstallPath
	if len(pathEntries) == 0 && len(req.PathEntries) > 0 {
		for _, entry := range req.PathEntries {
			trimmed := strings.TrimSpace(entry)
			if trimmed == "" || trimmed == "." {
				pathEntries = append(pathEntries, destDir)
				continue
			}
			if rel, ok := normalizeSafeRelativePath(trimmed); ok {
				if joined, safe := archive.SafeJoin(destDir, rel); safe && dirExists(joined) {
					pathEntries = append(pathEntries, joined)
				}
			}
		}
		oldInstallPath = destDir
	}

	backupPath := ""
	if req.ReplaceTarget != nil && req.ReplaceTarget.BackupPath != "" && fileExists(req.ReplaceTarget.BackupPath) {
		backupPath = req.ReplaceTarget.BackupPath
	} else if existingManaged != nil && existingManaged.BackupPath != "" && fileExists(existingManaged.BackupPath) {
		backupPath = existingManaged.BackupPath
	}

	mergedPersist := MergePersistPaths(carryover.persistPaths, req.PersistPaths)
	pending := PendingAddition{
		SoftwareName:             softwareName,
		InstallPath:              destDir,
		ArchivePath:              targetArchivePath,
		BackupPath:               backupPath,
		ExecutablePaths:          mappedExecs,
		PreferredSortOrder:       carryover.preferredOrder,
		CreatedArchive:           createdArchive,
		PreservedLaunchArgs:      launchArgs,
		PreservedLaunchEnv:       launchEnv,
		PreservedPortableData:    portableData,
		PreservedPortableDataDir: portableDataDir,
		PreservedAltLaunchArgs:   carryover.altLaunchArgs,
		PreservedLaunchPresets:   launchPresets,
		PreservedPathEntries:     pathEntries,
		PreservedInstallPath:     oldInstallPath,
		CatalogSourceID:          strings.TrimSpace(req.CatalogSourceID),
		CatalogPackageID:         strings.TrimSpace(req.CatalogPackageID),
		CatalogVersion:           strings.TrimSpace(req.CatalogVersion),
		PersistPaths:             mergedPersist,
	}

	if selectedExe != "" {
		if err := s.CompleteSoftwareAddition(pending, selectedExe); err != nil {
			return AddResult{Type: AddError, Err: err}
		}
		return AddResult{Type: AddSuccess}
	}

	return AddResult{
		Type:            AddNeedsSelection,
		PendingAddition: &pending,
	}
}
