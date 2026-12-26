package software

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/storage"
	"carrydock/internal/winutil"
)

const (
	defaultArchiveFolderName  = "~archives"
	softwareListFileName      = "software_list.json"
	softwareListLockFileName  = "software_list.lock"
	backupSubfolderName       = "backup"
	portableDataSubfolderName = "_data"
)

// ErrInstallPathNotConfigured 表示尚未在设置中配置绿色软件安装目录。
var ErrInstallPathNotConfigured = errors.New("尚未设置安装路径，请先前往设置界面进行配置")

// SourceType 表示添加软件时的源文件类型。
type SourceType int

const (
	SourceArchive SourceType = iota
	SourceExecutable
	SourceDirectory
	SourcePackage
)

// AddResultType 表示添加或重新托管操作的结果类型。
type AddResultType int

const (
	AddSuccess AddResultType = iota
	AddCancelled
	AddNeedsSelection
	AddDuplicate
	AddError
)

// PendingAddition 在解压后发现多个可执行文件时携带待用户选择的上下文。
type PendingAddition struct {
	SoftwareName       string
	InstallPath        string
	ArchivePath        string
	BackupPath         string
	ExecutablePaths    []string
	PreferredSortOrder *int
	ExistingSoftwareID string
	// CreatedArchive 标记本次操作是否新复制生成了 ArchivePath，
	// 取消选择主程序时仅在为 true 时清理，避免误删归档目录中原本已有的归档文件。
	CreatedArchive           bool
	PreservedLaunchArgs      string
	PreservedLaunchEnv       map[string]string
	PreservedPortableData    bool
	PreservedPortableDataDir string
	PreservedAltLaunchArgs   map[string]string
	PreservedLaunchPresets   []model.LaunchPreset
	PreservedPathEntries     []string
	PreservedInstallPath     string
	CatalogSourceID          string
	CatalogPackageID         string
	CatalogVersion           string
	PersistPaths             []string
}

// DuplicateInfo 描述添加或还原时检测到的重复冲突或版本更新信息。
type DuplicateInfo struct {
	SourceType              SourceType
	SourcePath              string
	InstallRootPath         string
	IntendedName            string
	TargetInstallPath       string
	TargetArchivePath       string
	InstallDirExists        bool
	ArchiveExists           bool
	ExistingManagedSoftware *model.Software
	IsVersionUpdate         bool
	TargetPathCollides      bool
	CurrentVersion          string
	IncomingVersion         string
	PreferredExecutableRel  string
	CreateArchive           bool
	PackageRequest          *PackageInstallRequest
	TempCleanupDir          string
}

// CleanupTempDir 清理与该冲突记录绑定的临时下载目录（如软件库下载冲突放弃或处理完成后）。
func (d *DuplicateInfo) CleanupTempDir() {
	if d == nil || strings.TrimSpace(d.TempCleanupDir) == "" {
		return
	}
	_ = os.RemoveAll(d.TempCleanupDir)
	d.TempCleanupDir = ""
}

// ManagedDirectoryPreview 描述将整个文件夹作为单个托管软件导入前的预扫描结果。
type ManagedDirectoryPreview struct {
	SourceDir        string
	EffectiveRoot    string
	FlattenedRelPath string
	SuggestedName    string
	InstallRoot      string
	ArchiveRoot      string
	Executables      []string
	SelectedExe      string
}

// AddDirectoryOptions 控制将已解压文件夹作为托管软件导入时的行为。
type AddDirectoryOptions struct {
	CustomName             string
	PreferredExecutableRel string
	CreateArchive          bool
}

// AddResult 为添加/重新托管操作的统一返回结构。
type AddResult struct {
	Type            AddResultType
	PendingAddition *PendingAddition
	DuplicateInfo   *DuplicateInfo
	Err             error
}

// BatchArchiveFailure 记录批量扫描归档中的单个失败项。
type BatchArchiveFailure struct {
	Name  string
	Error string
}

// ArchiveAssociationSuggestion 表示扫描阶段发现的可关联旧归档候选项。
type ArchiveAssociationSuggestion struct {
	DisplayName string
	InstallPath string
	Candidates  []string
}

// ArchiveAssociationResolution 表示用户在统一关联弹窗中做出的决策。
type ArchiveAssociationResolution struct {
	InstallPath         string
	SelectedArchivePath string
}

// BatchArchiveSummary 为批量扫描与归档操作的结果摘要。
type BatchArchiveSummary struct {
	Total           int
	Archived        []string
	SkippedExisting []string
	Failures        []BatchArchiveFailure
	ArchiveDirPath  string
	InstallDirPath  string
	Suggestions     []ArchiveAssociationSuggestion
}

// PathMigrationSummary 描述切换或同步相对路径模式时对配置及软件列表路径的转换统计。
type PathMigrationSummary struct {
	UseRelative       bool
	SettingsConverted int
	SettingsSkipped   int
	SoftwareCount     int
	SoftwareConverted int
	SoftwareSkipped   int
}

// UserPathManager 抽象系统用户 Path 环境变量的读写能力，便于测试隔离 Windows 注册表。
type UserPathManager interface {
	ListUserPath() ([]string, error)
	AddUserPathDirs(dirs []string) ([]string, error)
	RemoveUserPathDirs(dirs []string) ([]string, error)
}

type defaultUserPathManager struct{}

func (defaultUserPathManager) ListUserPath() ([]string, error) {
	return winutil.ListUserPath()
}

func (defaultUserPathManager) AddUserPathDirs(dirs []string) ([]string, error) {
	return winutil.AddUserPathDirs(dirs)
}

func (defaultUserPathManager) RemoveUserPathDirs(dirs []string) ([]string, error) {
	return winutil.RemoveUserPathDirs(dirs)
}

// Service 封装绿驿管家的核心软件托管、解压、备份、还原、排序与归档管理逻辑。
type Service struct {
	settings *settings.Service
	userPath UserPathManager
}

// NewService 创建一个新的 Software Service。
func NewService(settingsSvc *settings.Service) *Service {
	return &Service{
		settings: settingsSvc,
		userPath: defaultUserPathManager{},
	}
}

// SetUserPathManager 替换用户 Path 管理器（传入 nil 时恢复默认 Windows 注册表实现）。
func (s *Service) SetUserPathManager(m UserPathManager) {
	if m == nil {
		s.userPath = defaultUserPathManager{}
		return
	}
	s.userPath = m
}

func (s *Service) resolveArchiveDirectoryPathReadOnly() (string, error) {
	archivePath := s.settings.GetArchivePath()
	if archivePath == "" {
		installPath := s.settings.GetInstallPath()
		if installPath == "" {
			return "", ErrInstallPathNotConfigured
		}
		archivePath = filepath.Join(installPath, defaultArchiveFolderName)
	}
	return archivePath, nil
}

// ResolveArchiveDirectoryPath 返回实际生效的归档根目录（若不存在会自动创建）。
func (s *Service) ResolveArchiveDirectoryPath() (string, error) {
	archivePath, err := s.resolveArchiveDirectoryPathReadOnly()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(archivePath, 0o755); err != nil {
		return "", err
	}
	return archivePath, nil
}

// ResolveBackupDirectoryPath 返回归档目录下的 backup 子目录（若不存在会自动创建）。
func (s *Service) ResolveBackupDirectoryPath() (string, error) {
	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return "", err
	}
	backupDir := filepath.Join(archDir, backupSubfolderName)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	return backupDir, nil
}

func (s *Service) softwareListPaths() (listPath, lockPath string, err error) {
	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(archDir, softwareListFileName),
		filepath.Join(archDir, softwareListLockFileName),
		nil
}

func (s *Service) resolveSoftwarePaths(sw *model.Software) {
	if sw == nil {
		return
	}
	sw.InstallPath = s.settings.ResolvePath(sw.InstallPath)
	sw.ExecutablePath = s.settings.ResolvePath(sw.ExecutablePath)
	sw.ArchivePath = s.settings.ResolvePath(sw.ArchivePath)
	sw.BackupPath = s.settings.ResolvePath(sw.BackupPath)
	sw.IconPath = s.settings.ResolvePath(sw.IconPath)
	sw.ExternalRoot = s.settings.ResolvePath(sw.ExternalRoot)
	if trimmedWD := strings.TrimSpace(sw.WorkDir); trimmedWD != "" && !strings.ContainsRune(trimmedWD, '%') {
		sw.WorkDir = s.settings.ResolvePath(trimmedWD)
	}
	if trimmedPD := strings.TrimSpace(sw.PortableDataDir); trimmedPD != "" && !strings.ContainsRune(trimmedPD, '%') {
		sw.PortableDataDir = s.settings.ResolvePath(trimmedPD)
	}
	if len(sw.PathEntries) > 0 {
		resolved := make([]string, 0, len(sw.PathEntries))
		for _, p := range sw.PathEntries {
			rp := s.settings.ResolvePath(p)
			if rp != "" && !winutil.PathListContains(resolved, rp) {
				resolved = append(resolved, winutil.NormalizePathEntry(rp))
			}
		}
		if len(resolved) == 0 {
			sw.PathEntries = nil
		} else {
			sw.PathEntries = resolved
		}
	}
}

func (s *Service) formatSoftwarePathsForStorage(sw model.Software) (formatted model.Software, converted, skipped int) {
	useRel := s.settings.GetUseRelativePaths()
	baseDir := s.settings.BaseDir()
	formatField := func(val string) string {
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return ""
		}
		out, isRel := settings.FormatPathForMode(baseDir, trimmed, useRel)
		if useRel {
			if isRel {
				converted++
			} else {
				skipped++
			}
		} else {
			converted++
		}
		return out
	}
	sw.InstallPath = formatField(sw.InstallPath)
	sw.ExecutablePath = formatField(sw.ExecutablePath)
	sw.ArchivePath = formatField(sw.ArchivePath)
	sw.BackupPath = formatField(sw.BackupPath)
	sw.IconPath = formatField(sw.IconPath)
	sw.ExternalRoot = formatField(sw.ExternalRoot)
	if trimmedWD := strings.TrimSpace(sw.WorkDir); trimmedWD != "" && !strings.ContainsRune(trimmedWD, '%') {
		sw.WorkDir = formatField(trimmedWD)
	}
	if trimmedPD := strings.TrimSpace(sw.PortableDataDir); trimmedPD != "" && !strings.ContainsRune(trimmedPD, '%') {
		sw.PortableDataDir = formatField(trimmedPD)
	}
	if len(sw.PathEntries) > 0 {
		formattedEntries := make([]string, 0, len(sw.PathEntries))
		for _, entry := range sw.PathEntries {
			if out := formatField(entry); out != "" {
				formattedEntries = append(formattedEntries, out)
			}
		}
		if len(formattedEntries) == 0 {
			sw.PathEntries = nil
		} else {
			sw.PathEntries = formattedEntries
		}
	}
	return sw, converted, skipped
}

// SetRelativePathsMode 切换相对路径（U 盘/便携）模式，并原子转换配置与 software_list.json 中的所有路径。
func (s *Service) SetRelativePathsMode(enabled bool) (PathMigrationSummary, error) {
	summary := PathMigrationSummary{UseRelative: enabled}

	var loadedList []model.Software
	rawByID := make(map[string]model.Software)
	hasListFile := false
	if archDir, err := s.resolveArchiveDirectoryPathReadOnly(); err == nil {
		listPath := filepath.Join(archDir, softwareListFileName)
		if fileExists(listPath) {
			hasListFile = true
			if raw, readErr := os.ReadFile(listPath); readErr == nil && len(strings.TrimSpace(string(raw))) > 0 {
				var rawList []model.Software
				if json.Unmarshal(raw, &rawList) == nil {
					for _, item := range rawList {
						rawByID[item.ID] = item
					}
				}
			}
			var loadErr error
			loadedList, loadErr = s.LoadManagedSoftware()
			if loadErr != nil {
				return summary, loadErr
			}
		}
	}

	setMig, err := s.settings.ApplyRelativePathsMode(enabled)
	if err != nil {
		return summary, err
	}
	summary.SettingsConverted = setMig.Converted
	summary.SettingsSkipped = len(setMig.Unconvertible)

	if hasListFile {
		summary.SoftwareCount = len(loadedList)
		for _, item := range loadedList {
			formatted, _, skipped := s.formatSoftwarePathsForStorage(item)
			summary.SoftwareSkipped += skipped
			if orig, ok := rawByID[item.ID]; ok {
				if strings.TrimSpace(orig.InstallPath) != formatted.InstallPath {
					summary.SoftwareConverted++
				}
				if strings.TrimSpace(orig.ExecutablePath) != formatted.ExecutablePath {
					summary.SoftwareConverted++
				}
				if strings.TrimSpace(orig.ArchivePath) != formatted.ArchivePath {
					summary.SoftwareConverted++
				}
				if strings.TrimSpace(orig.BackupPath) != formatted.BackupPath {
					summary.SoftwareConverted++
				}
				if strings.TrimSpace(orig.IconPath) != formatted.IconPath {
					summary.SoftwareConverted++
				}
				if strings.TrimSpace(orig.ExternalRoot) != formatted.ExternalRoot {
					summary.SoftwareConverted++
				}
				if strings.TrimSpace(orig.PortableDataDir) != formatted.PortableDataDir {
					summary.SoftwareConverted++
				}
				for idx, fEntry := range formatted.PathEntries {
					if idx >= len(orig.PathEntries) || strings.TrimSpace(orig.PathEntries[idx]) != fEntry {
						summary.SoftwareConverted++
					}
				}
			}
		}
		if err := s.saveManagedSoftware(loadedList); err != nil {
			return summary, err
		}
	}
	logger.Info(
		"路径模式切换完成: relative=%v, 配置转换=%d(跳过=%d), 软件=%d(字段转换=%d, 跳过=%d)",
		enabled,
		summary.SettingsConverted,
		summary.SettingsSkipped,
		summary.SoftwareCount,
		summary.SoftwareConverted,
		summary.SoftwareSkipped,
	)
	return summary, nil
}

// SyncRelativePaths 按当前已开启/关闭的相对路径模式立即重新格式化全部配置与软件路径。
func (s *Service) SyncRelativePaths() (PathMigrationSummary, error) {
	return s.SetRelativePathsMode(s.settings.GetUseRelativePaths())
}

// LoadManagedSoftware 读取并按持久化 sortOrder 排序的已托管软件列表。
// 修复了原版忽略 sortOrder 直接按数组索引覆盖的问题。
func (s *Service) LoadManagedSoftware() ([]model.Software, error) {
	listPath, lockPath, err := s.softwareListPaths()
	if err != nil {
		return nil, err
	}
	var list []model.Software
	err = winutil.WithFileLock(lockPath, func() error {
		raw, readErr := os.ReadFile(listPath)
		if errors.Is(readErr, os.ErrNotExist) || len(strings.TrimSpace(string(raw))) == 0 {
			list = []model.Software{}
			return nil
		}
		if readErr != nil {
			return readErr
		}
		if unmarshalErr := json.Unmarshal(raw, &list); unmarshalErr != nil {
			_, recovered, recErr := storage.RecoverCorruptFileFromBackups(listPath, storage.DefaultBackupCount, func(b []byte) error {
				var probe []model.Software
				return json.Unmarshal(b, &probe)
			})
			if recErr != nil {
				return fmt.Errorf("解析 software_list.json 失败: %w", unmarshalErr)
			}
			if uErr := json.Unmarshal(recovered, &list); uErr != nil {
				return fmt.Errorf("解析 software_list.json 失败: %w", unmarshalErr)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for i := range list {
		s.resolveSoftwarePaths(&list[i])
	}

	sort.SliceStable(list, func(i, j int) bool {
		if list[i].SortOrder != list[j].SortOrder {
			return list[i].SortOrder < list[j].SortOrder
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	for i := range list {
		list[i].SortOrder = i
		list[i].Status = model.StatusManaged
	}
	if s.syncManagedBackups(list, false) {
		_ = s.saveManagedSoftware(list)
	}
	for i := range list {
		sw := &list[i]
		sw.ArchiveExists = sw.ArchivePath != "" && fileExists(sw.ArchivePath)
		sw.InstallExists = sw.InstallPath != "" && dirExists(sw.InstallPath)
		sw.ExecutableExists = sw.ExecutablePath != "" && fileExists(sw.ExecutablePath)
		sw.IsBackupArchive = !sw.IsExternal && ((sw.BackupPath != "" && fileExists(sw.BackupPath)) ||
			(sw.ArchivePath != "" && s.isBackupFilePath(sw.ArchivePath) && sw.ArchiveExists))
	}
	logger.Debug("已加载托管软件列表: 共 %d 项 (%s)", len(list), listPath)
	return list, nil
}

func (s *Service) saveManagedSoftware(list []model.Software) error {
	managed := make([]model.Software, 0, len(list))
	for _, item := range list {
		if item.Status == model.StatusManaged {
			managed = append(managed, item)
		}
	}
	sort.SliceStable(managed, func(i, j int) bool {
		return managed[i].SortOrder < managed[j].SortOrder
	})
	for i := range managed {
		managed[i].SortOrder = i
		managed[i], _, _ = s.formatSoftwarePathsForStorage(managed[i])
	}

	listPath, lockPath, err := s.softwareListPaths()
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(managed, "", "  ")
	if err != nil {
		return err
	}

	return winutil.WithFileLock(lockPath, func() error {
		storage.RotateBackup(listPath, storage.DefaultBackupCount, storage.IsValidJSONArray)
		return storage.AtomicWriteFile(listPath, encoded)
	})
}

// GetSoftwareList 加载全部已托管软件、未托管安装目录以及未关联归档，并同步运行时状态。
func (s *Service) GetSoftwareList() ([]model.Software, error) {
	managed, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}

	archDir, err := s.ResolveArchiveDirectoryPath()
	if err != nil {
		return nil, err
	}
	backupDir := filepath.Join(archDir, backupSubfolderName)

	// 预建归一化路径索引表，将目录与归档匹配从 O(N*M) 降至 O(N+M)
	managedInstallSet := make(map[string]struct{}, len(managed))
	managedArchiveSet := make(map[string]struct{}, len(managed))
	for _, m := range managed {
		if m.InstallPath != "" {
			managedInstallSet[strings.ToLower(filepath.Clean(m.InstallPath))] = struct{}{}
		}
		if m.ArchivePath != "" {
			managedArchiveSet[strings.ToLower(filepath.Clean(m.ArchivePath))] = struct{}{}
		}
	}

	// 扫描安装目录下未托管的一级子目录（使用完整路径比对归档目录及 CarryDock 自身 data 目录，避免误判）。
	installPath := s.settings.GetInstallPath()
	dataDir := filepath.Dir(s.settings.ConfigFilePath())
	var unknownInstalls []model.Software
	if installPath != "" && dirExists(installPath) {
		entries, readErr := os.ReadDir(installPath)
		if readErr == nil {
			for _, ent := range entries {
				if !ent.IsDir() {
					continue
				}
				name := ent.Name()
				fullPath := filepath.Join(installPath, name)
				if strings.EqualFold(name, defaultArchiveFolderName) ||
					strings.HasPrefix(name, ".carrydock_staging_") ||
					winutil.SamePath(fullPath, archDir) ||
					(backupDir != "" && winutil.SamePath(fullPath, backupDir)) ||
					(dataDir != "" && winutil.SamePath(fullPath, dataDir)) {
					continue
				}
				if _, isManaged := managedInstallSet[strings.ToLower(filepath.Clean(fullPath))]; !isManaged {
					unknownInstalls = append(unknownInstalls, model.Software{
						ID:            fullPath,
						Name:          name,
						InstallPath:   fullPath,
						InstallExists: true,
						Status:        model.StatusUnknownInstall,
					})
				}
			}
		}
	}

	// 扫描归档根目录下的未关联归档文件。
	var unknownArchives []model.Software
	if dirExists(archDir) {
		entries, readErr := os.ReadDir(archDir)
		if readErr == nil {
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				lower := strings.ToLower(ent.Name())
				if lower == softwareListFileName || lower == softwareListLockFileName {
					continue
				}
				fullPath := filepath.Join(archDir, ent.Name())
				if _, isManaged := managedArchiveSet[strings.ToLower(filepath.Clean(fullPath))]; !isManaged {
					unknownArchives = append(unknownArchives, model.Software{
						ID:            fullPath,
						Name:          ent.Name(),
						ArchivePath:   fullPath,
						ArchiveExists: true,
						Status:        model.StatusUnknownArchive,
					})
				}
			}
		}
	}

	out := make([]model.Software, 0, len(managed)+len(unknownInstalls)+len(unknownArchives))
	out = append(out, managed...)
	out = append(out, unknownInstalls...)
	out = append(out, unknownArchives...)
	logger.Debug("刷新软件列表状态完成: 已托管=%d, 未托管目录=%d, 未关联归档=%d", len(managed), len(unknownInstalls), len(unknownArchives))
	return out, nil
}

// UpdateSoftwareExecutable 更新已托管软件的主程序可执行文件路径。
func (s *Service) UpdateSoftwareExecutable(softwareID, newExePath string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == softwareID {
			list[i].ExecutablePath = newExePath
			logger.Info("已更新软件主程序: 软件=%s (ID=%s) -> %s", list[i].Name, softwareID, newExePath)
			return s.saveManagedSoftware(list)
		}
	}
	return fmt.Errorf("未找到 ID 为 %s 的软件", softwareID)
}

// BindCatalogMetadata 将本机已托管软件绑定到指定软件库条目与版本（用于手工纳管软件纳入更新检测）。
func (s *Service) BindCatalogMetadata(softwareID, sourceID, packageID, version string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == softwareID {
			list[i].CatalogSourceID = strings.TrimSpace(sourceID)
			list[i].CatalogPackageID = strings.TrimSpace(packageID)
			list[i].CatalogVersion = strings.TrimSpace(version)
			logger.Info("已绑定软件库元数据: 软件=%s (ID=%s) -> source=%s pkg=%s ver=%s",
				list[i].Name, softwareID, list[i].CatalogSourceID, list[i].CatalogPackageID, list[i].CatalogVersion)
			return s.saveManagedSoftware(list)
		}
	}
	return fmt.Errorf("未找到 ID 为 %s 的软件", softwareID)
}

// UpdateManagedSoftwareOrder 按给定 ID 顺序更新已托管软件排序。
func (s *Service) UpdateManagedSoftwareOrder(orderedIDs []string) error {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	orderMap := make(map[string]int, len(orderedIDs))
	for i, id := range orderedIDs {
		orderMap[id] = i
	}
	next := len(orderedIDs)
	for i := range list {
		if pos, ok := orderMap[list[i].ID]; ok {
			list[i].SortOrder = pos
		} else {
			list[i].SortOrder = next
			next++
		}
	}
	logger.Debug("已更新托管软件排序: 共 %d 项", len(orderedIDs))
	return s.saveManagedSoftware(list)
}

var (
	invalidNameCharsRe = regexp.MustCompile(`[\\/:*?"<>|]`)
	backupTimestampRe  = regexp.MustCompile(`-\d{8}_\d{6}(?:_\d+)?$`)
)

// SanitizeSoftwareName 清洗软件名，去除 Windows 非法字符、首尾点/空格，并规避系统保留设备名。
func SanitizeSoftwareName(name string) string {
	s := strings.TrimSpace(name)
	s = invalidNameCharsRe.ReplaceAllString(s, "_")
	s = strings.TrimRight(s, ". ")
	if s == "" || s == "." || s == ".." {
		return fmt.Sprintf("软件_%d", time.Now().UnixMilli())
	}
	if isWindowsReservedName(s) {
		s = "_" + s
	}
	return s
}

func isWindowsReservedName(name string) bool {
	upper := strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(name), filepath.Ext(name)))
	switch upper {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

func nextSortOrder(list []model.Software) int {
	maxOrder := -1
	for _, s := range list {
		if s.Status == model.StatusManaged && s.SortOrder > maxOrder {
			maxOrder = s.SortOrder
		}
	}
	return maxOrder + 1
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func copyDirectory(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.Type()&os.ModeSymlink != 0 {
			st, statErr := os.Stat(path)
			if statErr != nil || st.IsDir() {
				return nil
			}
			return copyFile(path, target)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
