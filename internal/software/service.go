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
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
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
			return fmt.Errorf("解析 software_list.json 失败: %w", unmarshalErr)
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
		tmpPath := fmt.Sprintf("%s.tmp.%d", listPath, os.Getpid())
		if err := os.WriteFile(tmpPath, encoded, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, listPath); err != nil {
			_ = os.Remove(tmpPath)
			return os.WriteFile(listPath, encoded, 0o644)
		}
		return nil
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

// LaunchConfigUpdate 聚合软件的启动参数、环境变量、快捷启动与便携数据隔离配置更新。
type LaunchConfigUpdate struct {
	LaunchArgs      string
	LaunchEnv       map[string]string
	AltLaunchArgs   map[string]string
	LaunchPresets   []model.LaunchPreset
	PortableData    bool
	PortableDataDir string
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
			logger.Info("已更新软件启动配置: 软件=%s (ID=%s, 参数=%q, 备选参数=%d项, 环境变量=%d项, 快捷启动=%d项, 便携隔离=%v)",
				list[i].Name, softwareID, list[i].LaunchArgs, len(list[i].AltLaunchArgs), len(list[i].LaunchEnv), len(list[i].LaunchPresets), list[i].PortableData)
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

// FindExecutablesInDirectory 在给定目录内按配置深度和扩展名扫描全部可执行文件。
func (s *Service) FindExecutablesInDirectory(root string) []string {
	maxDepth := s.settings.GetExecutableSearchMaxDepth()
	exts := s.settings.GetExecutableExtensions()
	allowed := make(map[string]struct{}, len(exts))
	for _, e := range exts {
		allowed[strings.ToLower(e)] = struct{}{}
	}
	seen := make(map[string]struct{})
	var results []string

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, ent := range entries {
			full := filepath.Join(dir, ent.Name())
			if ent.IsDir() {
				if depth < maxDepth {
					walk(full, depth+1)
				}
				continue
			}
			ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(ent.Name())), ".")
			if _, ok := allowed[ext]; ok {
				if _, dup := seen[full]; !dup {
					seen[full] = struct{}{}
					results = append(results, full)
				}
			}
		}
	}
	walk(root, 0)
	sort.Slice(results, func(i, j int) bool {
		return strings.ToLower(results[i]) < strings.ToLower(results[j])
	})
	return results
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

func (s *Service) findManagedByPaths(installPath, archivePath string) (*model.Software, error) {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}
	for i := range list {
		matchInstall := installPath != "" && winutil.SamePath(list[i].InstallPath, installPath)
		matchArchive := archivePath != "" && winutil.SamePath(list[i].ArchivePath, archivePath)
		if matchInstall || matchArchive {
			cp := list[i]
			return &cp, nil
		}
	}
	return nil, nil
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

func matchPreviousExecutable(mappedExecs []string, newInstallDir, oldInstallDir, oldExePath string) string {
	if len(mappedExecs) == 0 || oldExePath == "" {
		return ""
	}
	if oldInstallDir != "" {
		if oldRel, err := filepath.Rel(oldInstallDir, oldExePath); err == nil && !strings.HasPrefix(oldRel, "..") {
			var relMatches []string
			for _, ex := range mappedExecs {
				if newRel, relErr := filepath.Rel(newInstallDir, ex); relErr == nil && strings.EqualFold(newRel, oldRel) {
					relMatches = append(relMatches, ex)
				}
			}
			if len(relMatches) == 1 {
				return relMatches[0]
			}
		}
	}
	oldBase := filepath.Base(oldExePath)
	var baseMatches []string
	for _, ex := range mappedExecs {
		if strings.EqualFold(filepath.Base(ex), oldBase) {
			baseMatches = append(baseMatches, ex)
		}
	}
	if len(baseMatches) == 1 {
		return baseMatches[0]
	}
	return ""
}

func (s *Service) findMatchingManagedForIncoming(incomingName string, incomingExes []string) (*model.Software, string, string) {
	managed, err := s.LoadManagedSoftware()
	if err != nil || len(managed) == 0 {
		return nil, "", ""
	}

	// 只使用最浅相对深度的主候选可执行文件，防止子目录附带工具误匹配其他软件
	shallowExes := filterShallowestExecutables(incomingExes)
	inMetaMap := make(map[string]winutil.FileMetadata, len(shallowExes))
	firstInVer := ""
	for _, ex := range shallowExes {
		m := winutil.GetFileMetadata(ex)
		inMetaMap[ex] = m
		if firstInVer == "" && m.Version != "" {
			firstInVer = m.Version
		}
	}
	inStem, _ := normalizeSoftwareIdentityName(incomingName)

	type matchCandidate struct {
		sw    model.Software
		tier  int
		curV  string
		inV   string
		alive bool
	}
	var best *matchCandidate

	for i := range managed {
		sw := managed[i]
		if sw.Status != model.StatusManaged || sw.IsExternal {
			continue
		}
		var swMeta winutil.FileMetadata
		if sw.ExecutablePath != "" {
			swMeta = winutil.GetFileMetadata(sw.ExecutablePath)
		}
		swNameStem, _ := normalizeSoftwareIdentityName(sw.Name)
		swDirStem, _ := normalizeSoftwareIdentityName(filepath.Base(sw.InstallPath))

		bestTier := 0
		bestInVer := firstInVer

		// 按各最浅候选可执行文件评估 Tier 4 -> Tier 2
		for _, ex := range shallowExes {
			exMeta := inMetaMap[ex]
			exBase := filepath.Base(ex)
			swBase := filepath.Base(sw.ExecutablePath)

			tier := 0
			// Tier 4: PE OriginalFilename 匹配
			if exMeta.OriginalFilename != "" && swMeta.OriginalFilename != "" &&
				strings.EqualFold(exMeta.OriginalFilename, swMeta.OriginalFilename) &&
				!isGenericExeName(exMeta.OriginalFilename) {
				if exMeta.Description == "" || swMeta.Description == "" ||
					strings.EqualFold(exMeta.Description, swMeta.Description) ||
					(exMeta.ProductName != "" && swMeta.ProductName != "" && strings.EqualFold(exMeta.ProductName, swMeta.ProductName)) ||
					(inStem != "" && (inStem == swNameStem || inStem == swDirStem)) {
					tier = 4
				}
			}

			// Tier 3: PE FileDescription 匹配
			if tier == 0 && exMeta.Description != "" && swMeta.Description != "" &&
				!isGenericDescription(exMeta.Description) && !isGenericDescription(swMeta.Description) &&
				strings.EqualFold(exMeta.Description, swMeta.Description) {
				if exMeta.OriginalFilename == "" || swMeta.OriginalFilename == "" ||
					strings.EqualFold(exMeta.OriginalFilename, swMeta.OriginalFilename) ||
					(sw.ExecutablePath != "" && strings.EqualFold(exBase, swBase)) ||
					(inStem != "" && (inStem == swNameStem || inStem == swDirStem)) {
					tier = 3
				}
			}

			// Tier 2: 非通用主程序文件名匹配
			if tier == 0 && sw.ExecutablePath != "" &&
				strings.EqualFold(exBase, swBase) && !isGenericExeName(exBase) {
				if exMeta.Description == "" || swMeta.Description == "" ||
					isGenericDescription(exMeta.Description) || isGenericDescription(swMeta.Description) ||
					strings.EqualFold(exMeta.Description, swMeta.Description) {
					tier = 2
				}
			}

			if tier > bestTier {
				bestTier = tier
				if exMeta.Version != "" {
					bestInVer = exMeta.Version
				}
			}
		}

		// Tier 1: 归一化软件名 stem 匹配
		if bestTier == 0 && len([]rune(inStem)) >= 2 && (inStem == swNameStem || inStem == swDirStem) {
			contradicts := false
			for _, ex := range shallowExes {
				exMeta := inMetaMap[ex]
				if exMeta.Description != "" && swMeta.Description != "" &&
					!isGenericDescription(exMeta.Description) && !isGenericDescription(swMeta.Description) &&
					!strings.EqualFold(exMeta.Description, swMeta.Description) {
					contradicts = true
					break
				}
			}
			if !contradicts {
				bestTier = 1
			}
		}

		if bestTier == 0 {
			continue
		}

		cand := matchCandidate{
			sw:    sw,
			tier:  bestTier,
			curV:  swMeta.Version,
			inV:   bestInVer,
			alive: dirExists(sw.InstallPath),
		}
		if best == nil ||
			cand.tier > best.tier ||
			(cand.tier == best.tier && cand.alive && !best.alive) ||
			(cand.tier == best.tier && cand.alive == best.alive && CompareVersions(cand.curV, best.curV) > 0) {
			cp := cand
			best = &cp
		}
	}

	if best == nil {
		return nil, "", ""
	}
	cp := best.sw
	return &cp, best.curV, best.inV
}

func filterShallowestExecutables(execs []string) []string {
	if len(execs) <= 1 {
		return execs
	}
	minDepth := -1
	depths := make([]int, len(execs))
	for i, ex := range execs {
		d := strings.Count(filepath.ToSlash(filepath.Clean(ex)), "/")
		depths[i] = d
		if minDepth < 0 || d < minDepth {
			minDepth = d
		}
	}
	out := make([]string, 0, len(execs))
	for i, ex := range execs {
		if depths[i] == minDepth {
			out = append(out, ex)
		}
	}
	return out
}

var (
	identTokenSplitRe = regexp.MustCompile(`[-_.\s()\[\]]+`)
	identReplacer     = strings.NewReplacer("x86_64", "x8664", "x86-64", "x8664")
)

func normalizeSoftwareIdentityName(name string) (string, bool) {
	cleaned := identReplacer.Replace(strings.ToLower(strings.TrimSpace(name)))
	rawTokens := identTokenSplitRe.Split(cleaned, -1)
	tokens := make([]string, 0, len(rawTokens))
	for _, tok := range rawTokens {
		if tok != "" {
			tokens = append(tokens, tok)
		}
	}
	if len(tokens) == 0 {
		return "", false
	}

	hasVer := false
	for len(tokens) > 1 {
		last := tokens[len(tokens)-1]
		if isVersionToken(last) {
			hasVer = true
			tokens = tokens[:len(tokens)-1]
			continue
		}
		if isModifierToken(last) {
			tokens = tokens[:len(tokens)-1]
			continue
		}
		break
	}
	return strings.Join(tokens, " "), hasVer
}

func isVersionToken(tok string) bool {
	if tok == "" {
		return false
	}
	allDigits := true
	for i := 0; i < len(tok); i++ {
		if tok[i] < '0' || tok[i] > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return true
	}
	// v/r/b + 数字，如 v10, r2, b102
	if len(tok) >= 2 && (tok[0] == 'v' || tok[0] == 'r' || tok[0] == 'b') {
		restDigits := true
		for i := 1; i < len(tok); i++ {
			if tok[i] < '0' || tok[i] > '9' {
				restDigits = false
				break
			}
		}
		if restDigits {
			return true
		}
	}
	// 数字 + 单字母后缀，如 6p（rufus-4.6p）
	if len(tok) >= 2 && tok[len(tok)-1] >= 'a' && tok[len(tok)-1] <= 'z' {
		headDigits := true
		for i := 0; i < len(tok)-1; i++ {
			if tok[i] < '0' || tok[i] > '9' {
				headDigits = false
				break
			}
		}
		if headDigits {
			return true
		}
	}
	for _, prefix := range []string{"beta", "alpha", "rc", "pre", "dev", "build"} {
		if strings.HasPrefix(tok, prefix) {
			rest := tok[len(prefix):]
			if rest == "" {
				return true
			}
			restDigits := true
			for i := 0; i < len(rest); i++ {
				if rest[i] < '0' || rest[i] > '9' {
					restDigits = false
					break
				}
			}
			if restDigits {
				return true
			}
		}
	}
	return false
}

func isModifierToken(tok string) bool {
	switch tok {
	case "x64", "x86", "x8664", "amd64", "arm64", "aarch64", "i386", "i686",
		"win", "win32", "win64", "windows", "64bit", "32bit",
		"portable", "green", "setup", "installer", "standalone",
		"release", "final", "preview", "nightly", "canary", "snapshot",
		"zh", "cn", "en", "us", "chs", "cht", "enu", "with", "runtime":
		return true
	default:
		return false
	}
}

func isGenericExeName(base string) bool {
	switch strings.ToLower(filepath.Base(strings.TrimSpace(base))) {
	case "", "app.exe", "main.exe", "run.exe", "start.exe", "launcher.exe",
		"setup.exe", "install.exe", "uninstall.exe", "unins000.exe",
		"update.exe", "updater.exe", "cli.exe", "gui.exe", "client.exe",
		"server.exe", "electron.exe", "nw.exe", "java.exe", "javaw.exe",
		"python.exe", "pythonw.exe", "node.exe", "cmd.exe", "powershell.exe",
		"helper.exe", "crashpad_handler.exe":
		return true
	default:
		return false
	}
}

func isGenericDescription(desc string) bool {
	d := strings.ToLower(strings.TrimSpace(desc))
	if len([]rune(d)) < 2 {
		return true
	}
	switch d {
	case "application", "launcher", "installer", "setup", "updater", "windows", "executable":
		return true
	default:
		return false
	}
}

// CompareVersions 比较两个软件版本号字符串，返回 1（a > b）、-1（a < b）或 0（相等或不可比较）。
func CompareVersions(a, b string) int {
	aNums, aPre, aOK := parseVersionParts(a)
	bNums, bPre, bOK := parseVersionParts(b)
	if !aOK || !bOK {
		return 0
	}
	maxLen := max(len(aNums), len(bNums))
	for i := range maxLen {
		var av, bv int
		if i < len(aNums) {
			av = aNums[i]
		}
		if i < len(bNums) {
			bv = bNums[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	if aPre == "" && bPre != "" {
		return 1
	}
	if aPre != "" && bPre == "" {
		return -1
	}
	if aPre != "" && bPre != "" {
		la := strings.ToLower(aPre)
		lb := strings.ToLower(bPre)
		if la > lb {
			return 1
		}
		if la < lb {
			return -1
		}
	}
	return 0
}

func parseVersionParts(raw string) ([]int, string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, "", false
	}
	if len(s) >= 2 && (s[0] == 'v' || s[0] == 'V') && s[1] >= '0' && s[1] <= '9' {
		s = s[1:]
	}
	// 忽略 +build 元数据与括号附注
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexAny(s, " \t("); idx >= 0 {
		s = s[:idx]
	}
	var prerelease string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prerelease = strings.TrimSpace(s[idx+1:])
		s = s[:idx]
	}
	// 剥离尾部单字母后缀（如 4.6p）
	if len(s) >= 2 {
		last := rune(s[len(s)-1])
		prev := s[len(s)-2]
		if unicode.IsLetter(last) && prev >= '0' && prev <= '9' {
			if prerelease == "" {
				prerelease = string(last)
			}
			s = s[:len(s)-1]
		}
	}

	parts := strings.Split(s, ".")
	nums := make([]int, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, "", false
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, "", false
		}
		nums = append(nums, n)
	}
	if len(nums) == 0 {
		return nil, "", false
	}
	return nums, prerelease, true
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

func pickShallowestExecutable(executables []string, root string) string {
	if len(executables) == 0 {
		return ""
	}
	best := executables[0]
	bestDepth := relativeDepth(best, root)
	for _, cand := range executables[1:] {
		d := relativeDepth(cand, root)
		if d < bestDepth || (d == bestDepth && strings.ToLower(cand) < strings.ToLower(best)) {
			best = cand
			bestDepth = d
		}
	}
	return best
}

func relativeDepth(path, root string) int {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return strings.Count(filepath.ToSlash(path), "/")
	}
	return strings.Count(filepath.ToSlash(rel), "/") + 1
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

func hasDirectExecutableInDir(dir string, exts []string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(ent.Name())), ".")
		if ext != "" && slices.Contains(exts, ext) {
			return true
		}
	}
	return false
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
