package software

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

// LaunchConfigUpdate 聚合软件的启动参数、环境变量、快捷启动、便携数据隔离与常规配置更新。
type LaunchConfigUpdate struct {
	LaunchArgs      string
	LaunchEnv       map[string]string
	AltLaunchArgs   map[string]string
	LaunchPresets   []model.LaunchPreset
	PortableData    bool
	PortableDataDir string

	// ApplyProfile 为 true 时同步更新常规元数据（管理员启动、自定义工作目录、自定义图标、标签与备注）。
	ApplyProfile bool
	RunAsAdmin   bool
	WorkDir      string
	IconPath     string
	Tags         []string
	Notes        string
}

// NormalizeTags 清洗并去重软件标签（不区分大小写去重，保留首次出现的大小写）。
func NormalizeTags(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ParseTagsInput 将逗号/分号分隔的标签文本解析为去重标签切片。
func ParseTagsInput(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n'
	})
	return NormalizeTags(fields)
}

// FormatTagsInput 将标签切片格式化为便于编辑的逗号分隔文本。
func FormatTagsInput(tags []string) string {
	return strings.Join(NormalizeTags(tags), ", ")
}

// ResolveWorkDir 解析软件实际生效的自定义工作目录（支持 %INSTALL_DIR% / %EXE_DIR% 与相对路径）。
func (s *Service) ResolveWorkDir(sw model.Software) string {
	raw := strings.TrimSpace(sw.WorkDir)
	if raw == "" {
		return ""
	}
	if strings.ContainsRune(raw, '%') {
		if strings.TrimSpace(sw.InstallPath) != "" {
			raw = replaceEnvTokenFold(raw, "%INSTALL_DIR%", filepath.Clean(sw.InstallPath))
		}
		if strings.TrimSpace(sw.ExecutablePath) != "" {
			raw = replaceEnvTokenFold(raw, "%EXE_DIR%", filepath.Dir(filepath.Clean(sw.ExecutablePath)))
		}
	}
	if !filepath.IsAbs(raw) && strings.TrimSpace(sw.InstallPath) != "" {
		return filepath.Clean(filepath.Join(sw.InstallPath, raw))
	}
	return filepath.Clean(raw)
}

// RecordSoftwareLaunch 记录一次软件启动（递增 LaunchCount 并更新 LastLaunchedAt Unix 时间戳）。
func (s *Service) RecordSoftwareLaunch(softwareID string) error {
	id := strings.TrimSpace(softwareID)
	if id == "" {
		return nil
	}
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == id {
			list[i].LaunchCount++
			list[i].LastLaunchedAt = time.Now().Unix()
			return s.saveManagedSoftware(list)
		}
	}
	return nil
}

// DefaultPortableDataDir 返回软件默认的便携数据隔离目录（位于归档目录的 _data/<软件名> 下）。
func (s *Service) DefaultPortableDataDir(sw model.Software) string {
	dirName := SanitizeSoftwareName(strings.TrimSpace(sw.Name))
	if dirName == "" && strings.TrimSpace(sw.InstallPath) != "" {
		dirName = SanitizeSoftwareName(filepath.Base(sw.InstallPath))
	}
	if dirName == "" {
		dirName = SanitizeSoftwareName(sw.ID)
	}
	if dirName == "" {
		dirName = "app"
	}
	if archDir, err := s.resolveArchiveDirectoryPathReadOnly(); err == nil && strings.TrimSpace(archDir) != "" {
		return filepath.Join(archDir, portableDataSubfolderName, dirName)
	}
	if strings.TrimSpace(sw.InstallPath) != "" {
		return filepath.Join(sw.InstallPath, portableDataSubfolderName)
	}
	return ""
}

// ResolvePortableDataDir 解析软件实际生效的便携数据隔离根目录；未开启隔离时返回空字符串。
func (s *Service) ResolvePortableDataDir(sw model.Software) string {
	if !sw.PortableData {
		return ""
	}
	custom := strings.TrimSpace(sw.PortableDataDir)
	if custom != "" {
		return s.ResolvePortableDataDirInput(sw, custom)
	}
	return s.DefaultPortableDataDir(sw)
}

// ResolvePortableDataDirInput 将用户输入的便携数据隔离路径（支持留空走默认、相对路径及 %INSTALL_DIR% 占位符）解析为完整目录路径。
func (s *Service) ResolvePortableDataDirInput(sw model.Software, rawPath string) string {
	custom := strings.TrimSpace(rawPath)
	if custom == "" {
		return s.DefaultPortableDataDir(sw)
	}
	if strings.ContainsRune(custom, '%') {
		expanded := custom
		if strings.TrimSpace(sw.InstallPath) != "" {
			expanded = replaceEnvTokenFold(expanded, "%INSTALL_DIR%", filepath.Clean(sw.InstallPath))
		}
		if strings.TrimSpace(sw.ExecutablePath) != "" {
			expanded = replaceEnvTokenFold(expanded, "%EXE_DIR%", filepath.Dir(filepath.Clean(sw.ExecutablePath)))
		}
		custom = expanded
	}
	return s.settings.ResolvePath(custom)
}

func replaceEnvTokenFold(input, token, replacement string) string {
	if token == "" || !strings.Contains(strings.ToLower(input), strings.ToLower(token)) {
		return input
	}
	var sb strings.Builder
	lowerIn := strings.ToLower(input)
	lowerTok := strings.ToLower(token)
	for i := 0; i < len(input); {
		idx := strings.Index(lowerIn[i:], lowerTok)
		if idx < 0 {
			sb.WriteString(input[i:])
			break
		}
		sb.WriteString(input[i : i+idx])
		sb.WriteString(replacement)
		i += idx + len(token)
	}
	return sb.String()
}

// UpdateSoftwareLaunchConfig 更新已托管软件的自定义命令行启动参数、临时注入环境变量、备选程序参数及快捷启动参数预设。
func (s *Service) UpdateSoftwareLaunchConfig(softwareID, launchArgs string, launchEnv, altLaunchArgs map[string]string, launchPresets []model.LaunchPreset) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == softwareID {
			return s.UpdateSoftwareLaunchSettings(softwareID, LaunchConfigUpdate{
				LaunchArgs:      launchArgs,
				LaunchEnv:       launchEnv,
				AltLaunchArgs:   altLaunchArgs,
				LaunchPresets:   launchPresets,
				PortableData:    list[i].PortableData,
				PortableDataDir: list[i].PortableDataDir,
			})
		}
	}
	return fmt.Errorf("未找到 ID 为 %s 的软件", softwareID)
}

// UpdateSoftwareLaunchSettings 原子更新软件的启动参数、环境变量、快捷启动预设及便携数据隔离配置。
func (s *Service) UpdateSoftwareLaunchSettings(softwareID string, cfg LaunchConfigUpdate) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == softwareID {
			list[i].LaunchArgs = strings.TrimSpace(cfg.LaunchArgs)
			list[i].LaunchEnv = cloneStringMap(cfg.LaunchEnv)
			list[i].AltLaunchArgs = normalizeAltLaunchArgs(list[i].InstallPath, list[i].ExecutablePath, cfg.AltLaunchArgs)
			list[i].LaunchPresets = normalizeLaunchPresets(list[i].InstallPath, list[i].ExecutablePath, cfg.LaunchPresets)
			list[i].PortableData = cfg.PortableData
			customPD := strings.TrimSpace(cfg.PortableDataDir)
			if customPD != "" {
				defaultPD := s.DefaultPortableDataDir(list[i])
				if defaultPD != "" && !strings.ContainsRune(customPD, '%') && winutil.SamePath(s.settings.ResolvePath(customPD), defaultPD) {
					customPD = ""
				}
			}
			list[i].PortableDataDir = customPD
			if cfg.ApplyProfile {
				list[i].RunAsAdmin = cfg.RunAsAdmin
				list[i].WorkDir = strings.TrimSpace(cfg.WorkDir)
				list[i].IconPath = strings.TrimSpace(cfg.IconPath)
				list[i].Tags = NormalizeTags(cfg.Tags)
				list[i].Notes = strings.TrimSpace(cfg.Notes)
			}
			logger.Info("已更新软件启动配置: 软件=%s (ID=%s, 参数=%q, 备选参数=%d项, 环境变量=%d项, 快捷启动=%d项, 便携隔离=%v, 管理员=%v)",
				list[i].Name, softwareID, list[i].LaunchArgs, len(list[i].AltLaunchArgs), len(list[i].LaunchEnv), len(list[i].LaunchPresets), list[i].PortableData, list[i].RunAsAdmin)
			return s.saveManagedSoftware(list)
		}
	}
	return fmt.Errorf("未找到 ID 为 %s 的软件", softwareID)
}

// SuggestPathCandidates 识别软件根目录与常见开发子目录，返回去重后的候选列表与默认勾选推荐列表。
func (s *Service) SuggestPathCandidates(sw model.Software) (candidates []string, defaultPick []string) {
	addCandidate := func(dir string) {
		norm := winutil.NormalizePathEntry(dir)
		if norm == "" || winutil.PathListContains(candidates, norm) {
			return
		}
		candidates = append(candidates, norm)
	}

	root := winutil.NormalizePathEntry(sw.InstallPath)
	if root != "" {
		addCandidate(root)
	}

	exeDir := ""
	if sw.ExecutablePath != "" {
		d := winutil.NormalizePathEntry(filepath.Dir(sw.ExecutablePath))
		if d != "" && root != "" && winutil.IsPathUnderOrEqual(d, root) && !winutil.PathListContains([]string{root}, d) {
			exeDir = d
			addCandidate(d)
		}
	}

	commonSubdirs := []string{
		"bin",
		"cmd",
		"Scripts",
		filepath.Join("usr", "bin"),
		"tools",
		filepath.Join("mingw64", "bin"),
		"platform-tools",
	}
	var existingSubdirs []string
	if root != "" {
		for _, sub := range commonSubdirs {
			subPath := winutil.NormalizePathEntry(filepath.Join(root, sub))
			if dirExists(subPath) {
				addCandidate(subPath)
				existingSubdirs = append(existingSubdirs, subPath)
			}
		}
	}

	for _, saved := range sw.PathEntries {
		addCandidate(saved)
	}

	if len(sw.PathEntries) > 0 {
		for _, saved := range sw.PathEntries {
			norm := winutil.NormalizePathEntry(saved)
			if norm != "" && !winutil.PathListContains(defaultPick, norm) {
				defaultPick = append(defaultPick, norm)
			}
		}
		return candidates, defaultPick
	}

	if exeDir != "" && dirExists(exeDir) {
		return candidates, []string{exeDir}
	}
	if root != "" {
		cmdDir := winutil.NormalizePathEntry(filepath.Join(root, "cmd"))
		binDir := winutil.NormalizePathEntry(filepath.Join(root, "bin"))
		if !hasDirectExecutableInDir(root, s.settings.GetExecutableExtensions()) {
			if dirExists(cmdDir) {
				return candidates, []string{cmdDir}
			}
			if dirExists(binDir) {
				return candidates, []string{binDir}
			}
			if len(existingSubdirs) > 0 {
				return candidates, []string{existingSubdirs[0]}
			}
		}
		return candidates, []string{root}
	}
	return candidates, nil
}

// RegisterSoftwarePath 将选定目录写入系统用户 Path 并持久化到软件记录，同时清理该软件不再保留的旧 Path 项。
func (s *Service) RegisterSoftwarePath(softwareID string, dirs []string) ([]string, error) {
	if len(dirs) == 0 {
		return nil, errors.New("请至少选择一个要注册到用户 Path 的目录")
	}
	cleaned := make([]string, 0, len(dirs))
	for _, raw := range dirs {
		c, err := winutil.ValidatePathEntry(raw)
		if err != nil {
			return nil, err
		}
		if !winutil.PathListContains(cleaned, c) {
			cleaned = append(cleaned, c)
		}
	}
	if len(cleaned) == 0 {
		return nil, errors.New("请至少选择一个有效目录")
	}

	list, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == softwareID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("未找到 ID 为 %s 的软件", softwareID)
	}

	var stale []string
	for _, oldDir := range list[idx].PathEntries {
		if !winutil.PathListContains(cleaned, oldDir) {
			stale = append(stale, oldDir)
		}
	}
	stale = excludeReferencedPathDirs(stale, list, softwareID)
	if len(stale) > 0 {
		if _, rmErr := s.userPath.RemoveUserPathDirs(stale); rmErr != nil {
			return nil, rmErr
		}
	}

	if _, addErr := s.userPath.AddUserPathDirs(cleaned); addErr != nil {
		return nil, addErr
	}

	list[idx].PathEntries = cleaned
	if err := s.saveManagedSoftware(list); err != nil {
		return nil, err
	}
	logger.Info("已注册软件目录到系统用户 Path: 软件=%s, 目录=%v", list[idx].Name, cleaned)
	return slices.Clone(cleaned), nil
}

// UnregisterSoftwarePath 从系统用户 Path 中移除该软件已注册的目录并清空记录。
func (s *Service) UnregisterSoftwarePath(softwareID string) ([]string, error) {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == softwareID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("未找到 ID 为 %s 的软件", softwareID)
	}

	toRemove := excludeReferencedPathDirs(list[idx].PathEntries, list, softwareID)
	var removed []string
	if len(toRemove) > 0 {
		removed, err = s.userPath.RemoveUserPathDirs(toRemove)
		if err != nil {
			return nil, err
		}
	}

	list[idx].PathEntries = nil
	if err := s.saveManagedSoftware(list); err != nil {
		return nil, err
	}
	logger.Info("已从系统用户 Path 移除软件目录: 软件=%s, 移除=%v", list[idx].Name, removed)
	return removed, nil
}

// QuerySoftwareUserPathPresence 查询一组目录当前是否真实存在于系统用户 Path 中（键为小写标准化路径）。
func (s *Service) QuerySoftwareUserPathPresence(dirs []string) (map[string]bool, error) {
	entries, err := s.userPath.ListUserPath()
	if err != nil {
		return nil, err
	}
	result := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		norm := winutil.NormalizePathEntry(d)
		if norm == "" {
			continue
		}
		result[strings.ToLower(norm)] = winutil.PathListContains(entries, norm)
	}
	return result, nil
}

// DeleteSoftwareOptions 控制删除软件时同步清理的磁盘内容。
type DeleteSoftwareOptions struct {
	DeleteInstallDir   bool
	DeleteArchive      bool
	DeletePortableData bool
}

// DeletablePortableDataDir 返回软件可安全删除的数据隔离文件夹路径。
// 即使软件当前已关闭数据隔离开关，只要其隔离目录（自定义或默认 _data/<软件名>）仍在磁盘上存在且满足安全边界，仍会检出供删除清理。
func (s *Service) DeletablePortableDataDir(sw model.Software) string {
	if sw.Status != model.StatusManaged {
		return ""
	}
	pdDir := strings.TrimSpace(s.ResolvePortableDataDirInput(sw, sw.PortableDataDir))
	if pdDir == "" {
		return ""
	}
	cleanPD := filepath.Clean(pdDir)
	if abs, err := filepath.Abs(cleanPD); err == nil {
		cleanPD = abs
	}
	if !dirExists(cleanPD) {
		return ""
	}
	// 禁止删除磁盘根目录
	if filepath.Dir(cleanPD) == cleanPD {
		return ""
	}
	// 禁止删除 CarryDock 安装根目录、归档根目录或其父级及共享 _data 根目录本身
	if installRoot := strings.TrimSpace(s.settings.GetInstallPath()); installRoot != "" {
		if winutil.IsPathUnderOrEqual(installRoot, cleanPD) {
			return ""
		}
	}
	if archDir, err := s.resolveArchiveDirectoryPathReadOnly(); err == nil && strings.TrimSpace(archDir) != "" {
		if winutil.IsPathUnderOrEqual(archDir, cleanPD) {
			return ""
		}
		sharedDataRoot := filepath.Join(archDir, portableDataSubfolderName)
		if winutil.SamePath(cleanPD, sharedDataRoot) || winutil.IsPathUnderOrEqual(sharedDataRoot, cleanPD) {
			return ""
		}
	}
	// 外部快捷方式严格保护原外部文件夹：若隔离目录落在外部源目录内或包含外部源目录，拒绝删除
	if sw.IsExternal {
		if sw.InstallPath != "" && (winutil.IsPathUnderOrEqual(cleanPD, sw.InstallPath) || winutil.IsPathUnderOrEqual(sw.InstallPath, cleanPD)) {
			return ""
		}
		if sw.ExternalRoot != "" && (winutil.IsPathUnderOrEqual(cleanPD, sw.ExternalRoot) || winutil.IsPathUnderOrEqual(sw.ExternalRoot, cleanPD)) {
			return ""
		}
	}
	return cleanPD
}

func (s *Service) isPortableDataDirReferencedByOthers(pdDir string, remaining []model.Software) bool {
	if pdDir == "" {
		return false
	}
	for _, item := range remaining {
		other := strings.TrimSpace(s.ResolvePortableDataDirInput(item, item.PortableDataDir))
		if other != "" && (winutil.SamePath(other, pdDir) || winutil.IsPathUnderOrEqual(other, pdDir) || winutil.IsPathUnderOrEqual(pdDir, other)) {
			return true
		}
	}
	return false
}

// DeleteSoftware 删除软件记录，并按选项删除安装目录或归档文件，同时自动清理该软件注册的系统用户 Path。
func (s *Service) DeleteSoftware(sw model.Software, deleteInstallDir, deleteArchive bool) error {
	return s.DeleteSoftwareWithOptions(sw, DeleteSoftwareOptions{
		DeleteInstallDir: deleteInstallDir,
		DeleteArchive:    deleteArchive,
	})
}

// DeleteSoftwareWithOptions 删除软件记录，并按选项删除安装目录、归档文件及数据隔离文件夹。
func (s *Service) DeleteSoftwareWithOptions(sw model.Software, opts DeleteSoftwareOptions) error {
	deleteInstallDir := opts.DeleteInstallDir
	deleteArchive := opts.DeleteArchive
	deletePortableData := opts.DeletePortableData
	logger.Info("删除软件: 名称=%s (删除安装目录=%v, 删除归档=%v, 删除数据隔离=%v, 外部快捷方式=%v)", sw.Name, deleteInstallDir, deleteArchive, deletePortableData, sw.IsExternal)
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}

	effective := sw
	isExternal := sw.IsExternal
	for _, item := range list {
		if item.ID == sw.ID {
			if item.IsExternal {
				isExternal = true
			}
			if !effective.PortableData && item.PortableData {
				effective.PortableData = item.PortableData
			}
			if effective.PortableDataDir == "" && item.PortableDataDir != "" {
				effective.PortableDataDir = item.PortableDataDir
			}
			if effective.ExternalRoot == "" {
				effective.ExternalRoot = item.ExternalRoot
			}
			if effective.InstallPath == "" {
				effective.InstallPath = item.InstallPath
			}
			break
		}
	}
	effective.IsExternal = isExternal
	// 外部快捷方式严格只读保护原文件，强制忽略删除原安装目录或归档文件的选项
	if isExternal {
		deleteInstallDir = false
		deleteArchive = false
	}

	var dirsToClean []string
	appendUniqueClean := func(d string) {
		norm := winutil.NormalizePathEntry(d)
		if norm != "" && !winutil.PathListContains(dirsToClean, norm) {
			dirsToClean = append(dirsToClean, norm)
		}
	}
	for _, d := range sw.PathEntries {
		appendUniqueClean(d)
	}

	// 预先计算剩余软件列表，用于避免误删被其他软件共享的数据隔离目录或用户 Path
	filtered := make([]model.Software, 0, len(list))
	removed := false
	for _, item := range list {
		if item.ID == sw.ID {
			for _, d := range item.PathEntries {
				appendUniqueClean(d)
			}
			removed = true
			continue
		}
		filtered = append(filtered, item)
	}

	if !isExternal && deleteInstallDir && sw.InstallPath != "" && dirExists(sw.InstallPath) {
		if err := os.RemoveAll(sw.InstallPath); err != nil {
			return fmt.Errorf("删除安装目录失败: %w", err)
		}
	}
	if !isExternal && deleteArchive && sw.ArchivePath != "" && fileExists(sw.ArchivePath) {
		if err := os.Remove(sw.ArchivePath); err != nil {
			return fmt.Errorf("删除归档文件失败: %w", err)
		}
	}
	if deletePortableData {
		if pdDir := s.DeletablePortableDataDir(effective); pdDir != "" && !s.isPortableDataDirReferencedByOthers(pdDir, filtered) {
			if err := os.RemoveAll(pdDir); err != nil {
				return fmt.Errorf("删除数据隔离文件夹失败: %w", err)
			}
		}
	}

	// 若非外部快捷方式且安装目录已删除或已不存在，一并扫描用户 Path 中落在该目录下的失效条目进行兜底清理。
	if !isExternal && sw.InstallPath != "" && (deleteInstallDir || !dirExists(sw.InstallPath)) {
		if userEntries, listErr := s.userPath.ListUserPath(); listErr == nil {
			for _, entry := range userEntries {
				if winutil.IsPathUnderOrEqual(entry, sw.InstallPath) {
					appendUniqueClean(entry)
				}
			}
		}
	}

	dirsToClean = excludeReferencedPathDirs(dirsToClean, filtered, "")
	s.removeUserPathDirsQuiet(dirsToClean, sw.Name)

	if removed {
		return s.saveManagedSoftware(filtered)
	}
	return nil
}

// BatchDeleteSummary 描述批量删除/移除软件的汇总结果。
type BatchDeleteSummary struct {
	Deleted int
	Failed  []BatchArchiveFailure
}

// BatchDeleteSoftware 批量删除托管软件或安全移除外部快捷方式，单次读写列表并统一清理用户 Path。
func (s *Service) BatchDeleteSoftware(items []model.Software, deleteInstallDir, deleteArchive bool) (*BatchDeleteSummary, error) {
	return s.BatchDeleteSoftwareWithOptions(items, DeleteSoftwareOptions{
		DeleteInstallDir: deleteInstallDir,
		DeleteArchive:    deleteArchive,
	})
}

// BatchDeleteSoftwareWithOptions 批量删除托管软件或安全移除外部快捷方式，支持按选项清理安装目录、归档文件及数据隔离文件夹。
func (s *Service) BatchDeleteSoftwareWithOptions(items []model.Software, opts DeleteSoftwareOptions) (*BatchDeleteSummary, error) {
	deleteInstallDir := opts.DeleteInstallDir
	deleteArchive := opts.DeleteArchive
	deletePortableData := opts.DeletePortableData
	summary := &BatchDeleteSummary{}
	if len(items) == 0 {
		return summary, nil
	}
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}

	persistedByID := make(map[string]model.Software, len(list))
	for _, m := range list {
		persistedByID[m.ID] = m
	}

	targetIDSet := make(map[string]bool, len(items))
	for _, sw := range items {
		if sw.ID != "" {
			targetIDSet[sw.ID] = true
		}
	}
	remainingOther := make([]model.Software, 0, len(list))
	for _, m := range list {
		if !targetIDSet[m.ID] {
			remainingOther = append(remainingOther, m)
		}
	}

	var dirsToClean []string
	appendUniqueClean := func(d string) {
		norm := winutil.NormalizePathEntry(d)
		if norm != "" && !winutil.PathListContains(dirsToClean, norm) {
			dirsToClean = append(dirsToClean, norm)
		}
	}

	removedIDs := make(map[string]bool, len(items))
	for _, sw := range items {
		if sw.ID == "" || removedIDs[sw.ID] {
			continue
		}
		persisted, hasPersisted := persistedByID[sw.ID]
		isExternal := sw.IsExternal || (hasPersisted && persisted.IsExternal)

		itemDelDir := deleteInstallDir
		itemDelArch := deleteArchive
		if isExternal {
			// 外部快捷方式严格只读保护原文件
			itemDelDir = false
			itemDelArch = false
		}

		installPath := sw.InstallPath
		if installPath == "" && hasPersisted {
			installPath = persisted.InstallPath
		}
		archivePath := sw.ArchivePath
		if archivePath == "" && hasPersisted {
			archivePath = persisted.ArchivePath
		}

		effective := sw
		effective.IsExternal = isExternal
		effective.InstallPath = installPath
		if effective.ExternalRoot == "" && hasPersisted {
			effective.ExternalRoot = persisted.ExternalRoot
		}
		if !effective.PortableData && hasPersisted && persisted.PortableData {
			effective.PortableData = persisted.PortableData
		}
		if effective.PortableDataDir == "" && hasPersisted && persisted.PortableDataDir != "" {
			effective.PortableDataDir = persisted.PortableDataDir
		}

		if !isExternal && itemDelDir && installPath != "" && dirExists(installPath) {
			if rmErr := os.RemoveAll(installPath); rmErr != nil {
				summary.Failed = append(summary.Failed, BatchArchiveFailure{
					Name:  sw.Name,
					Error: fmt.Sprintf("删除安装目录失败: %v", rmErr),
				})
				continue
			}
		}
		if !isExternal && itemDelArch && archivePath != "" && fileExists(archivePath) {
			if rmErr := os.Remove(archivePath); rmErr != nil {
				summary.Failed = append(summary.Failed, BatchArchiveFailure{
					Name:  sw.Name,
					Error: fmt.Sprintf("删除归档文件失败: %v", rmErr),
				})
				continue
			}
		}
		if deletePortableData {
			if pdDir := s.DeletablePortableDataDir(effective); pdDir != "" && !s.isPortableDataDirReferencedByOthers(pdDir, remainingOther) {
				if rmErr := os.RemoveAll(pdDir); rmErr != nil {
					summary.Failed = append(summary.Failed, BatchArchiveFailure{
						Name:  sw.Name,
						Error: fmt.Sprintf("删除数据隔离文件夹失败: %v", rmErr),
					})
					continue
				}
			}
		}

		for _, d := range sw.PathEntries {
			appendUniqueClean(d)
		}
		if hasPersisted {
			for _, d := range persisted.PathEntries {
				appendUniqueClean(d)
			}
		}
		if !isExternal && installPath != "" && (itemDelDir || !dirExists(installPath)) {
			if userEntries, listErr := s.userPath.ListUserPath(); listErr == nil {
				for _, entry := range userEntries {
					if winutil.IsPathUnderOrEqual(entry, installPath) {
						appendUniqueClean(entry)
					}
				}
			}
		}

		removedIDs[sw.ID] = true
		summary.Deleted++
	}

	filtered := make([]model.Software, 0, len(list))
	removedFromList := false
	for _, m := range list {
		if removedIDs[m.ID] {
			removedFromList = true
			continue
		}
		filtered = append(filtered, m)
	}

	dirsToClean = excludeReferencedPathDirs(dirsToClean, filtered, "")
	s.removeUserPathDirsQuiet(dirsToClean, "BatchDelete")

	if removedFromList {
		if err := s.saveManagedSoftware(filtered); err != nil {
			return nil, err
		}
	}
	logger.Info("批量删除软件完成: 成功=%d, 失败=%d", summary.Deleted, len(summary.Failed))
	return summary, nil
}

func remapPathEntries(entries []string, oldRoot, newRoot string) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		norm := winutil.NormalizePathEntry(entry)
		if norm == "" {
			continue
		}
		mapped := norm
		if oldRoot != "" && newRoot != "" && winutil.IsPathUnderOrEqual(norm, oldRoot) {
			if rel, err := filepath.Rel(winutil.NormalizePathEntry(oldRoot), norm); err == nil && !strings.HasPrefix(rel, "..") {
				if rel == "." {
					mapped = winutil.NormalizePathEntry(newRoot)
				} else {
					mapped = winutil.NormalizePathEntry(filepath.Join(newRoot, rel))
				}
			}
		}
		if mapped != "" && !winutil.PathListContains(out, mapped) {
			out = append(out, mapped)
		}
	}
	return out
}

func excludeReferencedPathDirs(dirs []string, list []model.Software, ignoreID string) []string {
	if len(dirs) == 0 {
		return nil
	}
	var retained []string
	for _, item := range list {
		if ignoreID != "" && item.ID == ignoreID {
			continue
		}
		retained = append(retained, item.PathEntries...)
	}
	var out []string
	for _, d := range dirs {
		if !winutil.PathListContains(retained, d) && !winutil.PathListContains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func (s *Service) removeUserPathDirsQuiet(dirs []string, softwareName string) {
	if len(dirs) == 0 {
		return
	}
	removed, err := s.userPath.RemoveUserPathDirs(dirs)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			logger.Warn("清理系统用户 Path 失败 (%s): %v", softwareName, err)
		}
		return
	}
	if len(removed) > 0 {
		logger.Info("已自动从系统用户 Path 清理失效目录 (%s): %v", softwareName, removed)
	}
}

// NormalizeRelativeExecutablePath 将可执行文件路径规范化为相对安装目录的便携路径（若不在安装目录下则保留清理后的原路径）。
func NormalizeRelativeExecutablePath(installPath, exePath string) string {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return ""
	}
	if !filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	cleanExe := filepath.Clean(trimmed)
	cleanInstall := filepath.Clean(strings.TrimSpace(installPath))
	if cleanInstall != "" && winutil.IsPathUnderOrEqual(cleanExe, cleanInstall) {
		if rel, err := filepath.Rel(cleanInstall, cleanExe); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return filepath.Clean(rel)
		}
	}
	return cleanExe
}

// ResolveSoftwareExecutablePath 根据相对路径或绝对路径解析软件的可执行文件完整路径；为空时返回主程序路径。
func ResolveSoftwareExecutablePath(sw model.Software, relOrAbs string) string {
	trimmed := strings.TrimSpace(relOrAbs)
	if trimmed == "" {
		return sw.ExecutablePath
	}
	if filepath.IsAbs(trimmed) || strings.TrimSpace(sw.InstallPath) == "" {
		return filepath.Clean(trimmed)
	}
	return filepath.Clean(filepath.Join(sw.InstallPath, filepath.Clean(trimmed)))
}

// LookupAltLaunchArgs 查找非主程序对应的自定义启动参数（忽略路径分隔符与大小写差异）。
func LookupAltLaunchArgs(sw model.Software, exePath string) string {
	if len(sw.AltLaunchArgs) == 0 || strings.TrimSpace(exePath) == "" {
		return ""
	}
	normTarget := NormalizeRelativeExecutablePath(sw.InstallPath, exePath)
	for k, v := range sw.AltLaunchArgs {
		if strings.EqualFold(NormalizeRelativeExecutablePath(sw.InstallPath, k), normTarget) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func cloneLaunchPresets(src []model.LaunchPreset) []model.LaunchPreset {
	if len(src) == 0 {
		return nil
	}
	return slices.Clone(src)
}

func normalizeLaunchPresets(installPath, mainExePath string, src []model.LaunchPreset) []model.LaunchPreset {
	if len(src) == 0 {
		return nil
	}
	out := make([]model.LaunchPreset, 0, len(src))
	seenIDs := make(map[string]bool, len(src))
	for _, p := range src {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		id := strings.TrimSpace(p.ID)
		if id == "" || strings.HasPrefix(id, "draft-") || seenIDs[id] {
			id = newUUID()
		}
		seenIDs[id] = true
		exe := NormalizeRelativeExecutablePath(installPath, p.ExecutablePath)
		if exe != "" && mainExePath != "" {
			resolved := ResolveSoftwareExecutablePath(model.Software{
				InstallPath:    installPath,
				ExecutablePath: mainExePath,
			}, exe)
			if winutil.SamePath(resolved, mainExePath) {
				exe = ""
			}
		}
		out = append(out, model.LaunchPreset{
			ID:             id,
			Name:           name,
			Args:           strings.TrimSpace(p.Args),
			ExecutablePath: exe,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeAltLaunchArgs(installPath, mainExePath string, src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	seen := make(map[string]string, len(src))
	for rawKey, rawVal := range src {
		val := strings.TrimSpace(rawVal)
		if val == "" {
			continue
		}
		normKey := NormalizeRelativeExecutablePath(installPath, rawKey)
		if normKey == "" {
			continue
		}
		if mainExePath != "" {
			resolved := ResolveSoftwareExecutablePath(model.Software{
				InstallPath:    installPath,
				ExecutablePath: mainExePath,
			}, normKey)
			if winutil.SamePath(resolved, mainExePath) {
				continue
			}
		}
		lower := strings.ToLower(normKey)
		if prevKey, exists := seen[lower]; exists {
			delete(out, prevKey)
		}
		seen[lower] = normKey
		out[normKey] = val
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
