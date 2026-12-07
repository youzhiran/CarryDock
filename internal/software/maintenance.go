package software

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

// MaintenanceIssueKind 描述软件条目的失效原因分类。
type MaintenanceIssueKind string

const (
	// IssueExternalRootMissing 外部快捷方式所在的根文件夹整体不存在或不可访问。
	IssueExternalRootMissing MaintenanceIssueKind = "external_root_missing"
	// IssueExternalDirMissing 外部快捷方式指向的软件目录已不存在。
	IssueExternalDirMissing MaintenanceIssueKind = "external_dir_missing"
	// IssueExternalExeMissing 外部目录存在，但指向的主程序文件已不存在。
	IssueExternalExeMissing MaintenanceIssueKind = "external_exe_missing"
	// IssueManagedDirMissing 已托管软件的安装目录已被删除。
	IssueManagedDirMissing MaintenanceIssueKind = "managed_dir_missing"
	// IssueManagedExeMissing 已托管软件的安装目录仍存在，但主程序文件已缺失。
	IssueManagedExeMissing MaintenanceIssueKind = "managed_exe_missing"
)

// InvalidSoftwareIssue 描述单条失效软件记录及其自动探测到的修复建议。
type InvalidSoftwareIssue struct {
	Software      model.Software
	Kind          MaintenanceIssueKind
	CanRehost     bool
	SuggestedExes []string
	BestExe       string
}

// ExternalFolderChange 描述单个已关联外部文件夹的变更检查结果（含失效/删除与新增软件）。
type ExternalFolderChange struct {
	RootDir      string
	RootName     string
	RootExists   bool
	Mode         ExternalScanMode
	MaxDepth     int
	TrackedCount int
	InvalidItems []InvalidSoftwareIssue
	AddedItems   []ExternalCandidate
	IgnoredCount int
	ScanError    string
}

// MaintenanceReport 描述刷新后的软件健康检查与外部文件夹变更报告。
type MaintenanceReport struct {
	InvalidManaged  []InvalidSoftwareIssue
	InvalidExternal []InvalidSoftwareIssue
	ExternalFolders []ExternalFolderChange
	TotalInvalid    int
	TotalAdded      int
}

// HasFindings 返回本次检查是否发现了任何失效条目或外部文件夹新增软件。
func (r *MaintenanceReport) HasFindings() bool {
	if r == nil {
		return false
	}
	return r.TotalInvalid > 0 || r.TotalAdded > 0
}

// AllInvalidIssues 返回按展示顺序汇总的全部失效条目（外部快捷方式与已托管软件）。
func (r *MaintenanceReport) AllInvalidIssues() []InvalidSoftwareIssue {
	if r == nil {
		return nil
	}
	out := make([]InvalidSoftwareIssue, 0, len(r.InvalidExternal)+len(r.InvalidManaged))
	out = append(out, r.InvalidExternal...)
	out = append(out, r.InvalidManaged...)
	return out
}

// ExecutableRepairItem 描述待更新主程序路径的修复项。
type ExecutableRepairItem struct {
	SoftwareID string
	NewExePath string
}

// MaintenancePlan 描述用户确认后要执行的维护操作集合。
type MaintenancePlan struct {
	RemoveItems  []model.Software
	RepairExes   []ExecutableRepairItem
	ImportItems  []ExternalImportItem
	IgnoreByRoot map[string][]string
}

// MaintenanceApplyResult 描述执行维护操作后的汇总结果。
type MaintenanceApplyResult struct {
	Removed      int
	Repaired     int
	Added        []model.Software
	AddedSkipped int
	Ignored      int
	Errors       []string
}

// ExternalCandidateIgnorePath 返回用于在忽略列表中唯一标识外部候选的路径。
func ExternalCandidateIgnorePath(cand ExternalCandidate, mode ExternalScanMode) string {
	if NormalizeExternalScanMode(mode) == ExternalScanModeByExe && strings.TrimSpace(cand.SelectedExe) != "" {
		return filepath.Clean(cand.SelectedExe)
	}
	if strings.TrimSpace(cand.InstallPath) != "" {
		return filepath.Clean(cand.InstallPath)
	}
	return filepath.Clean(cand.SelectedExe)
}

// InspectSoftwareMaintenance 检查已托管软件与外部快捷方式的失效状态，
// 并对所有已关联的外部文件夹只读扫描检查新增/删除的软件。
func (s *Service) InspectSoftwareMaintenance(managed []model.Software) *MaintenanceReport {
	report := &MaintenanceReport{}
	if len(managed) == 0 {
		return report
	}

	// 建立已追踪可执行文件路径集合，避免将同目录中其他已添加快捷方式误推荐为替代主程序。
	trackedExeSet := make(map[string]struct{}, len(managed))
	for _, sw := range managed {
		if sw.ExecutablePath != "" {
			trackedExeSet[strings.ToLower(filepath.Clean(sw.ExecutablePath))] = struct{}{}
		}
	}

	type rootGroup struct {
		rootDir     string
		hasExplicit bool
		items       []model.Software
	}
	rootGroups := make(map[string]*rootGroup)
	var rootKeys []string

	for _, sw := range managed {
		if sw.Status != model.StatusManaged {
			continue
		}
		if !sw.IsExternal {
			if !sw.InstallExists {
				report.InvalidManaged = append(report.InvalidManaged, InvalidSoftwareIssue{
					Software:  sw,
					Kind:      IssueManagedDirMissing,
					CanRehost: sw.ArchiveExists || sw.IsBackupArchive,
				})
				continue
			}
			if sw.ExecutablePath == "" || !sw.ExecutableExists {
				suggested := s.findReplacementExecutables(sw.InstallPath, nil)
				issue := InvalidSoftwareIssue{
					Software:      sw,
					Kind:          IssueManagedExeMissing,
					CanRehost:     sw.ArchiveExists || sw.IsBackupArchive,
					SuggestedExes: suggested,
				}
				if len(suggested) > 0 {
					issue.BestExe = suggested[0]
				}
				report.InvalidManaged = append(report.InvalidManaged, issue)
			}
			continue
		}

		// 外部快捷方式按外部根目录分组，便于整体判断根目录可达性及增量扫描新增项。
		rawRoot := strings.TrimSpace(sw.ExternalRoot)
		hasExplicit := rawRoot != ""
		if !hasExplicit {
			rawRoot = strings.TrimSpace(sw.InstallPath)
		}
		if rawRoot == "" {
			report.InvalidExternal = append(report.InvalidExternal, InvalidSoftwareIssue{
				Software: sw,
				Kind:     IssueExternalDirMissing,
			})
			continue
		}
		cleanRoot := filepath.Clean(rawRoot)
		key := strings.ToLower(cleanRoot)
		grp, ok := rootGroups[key]
		if !ok {
			grp = &rootGroup{rootDir: cleanRoot, hasExplicit: hasExplicit}
			rootGroups[key] = grp
			rootKeys = append(rootKeys, key)
		} else if hasExplicit {
			grp.hasExplicit = true
		}
		grp.items = append(grp.items, sw)
	}

	// 检查每个外部根文件夹及其下所有快捷方式
	for _, key := range rootKeys {
		grp := rootGroups[key]
		rootDir := grp.rootDir
		rootExists := dirExists(rootDir)
		rootName := filepath.Base(rootDir)
		if rootName == "" || rootName == "." || rootName == string(filepath.Separator) {
			rootName = rootDir
		}

		pref, hasPref := s.settings.GetExternalFolderPref(rootDir)
		mode := ExternalScanModeByDir
		depth := DefaultExternalScanMaxDepth
		if hasPref && pref.Mode != "" {
			mode = NormalizeExternalScanMode(ExternalScanMode(pref.Mode))
		}
		if hasPref && pref.MaxDepth > 0 {
			depth = NormalizeExternalScanDepth(pref.MaxDepth)
		}

		change := ExternalFolderChange{
			RootDir:      rootDir,
			RootName:     rootName,
			RootExists:   rootExists,
			Mode:         mode,
			MaxDepth:     depth,
			TrackedCount: len(grp.items),
		}

		for _, sw := range grp.items {
			if !rootExists {
				kind := IssueExternalDirMissing
				if grp.hasExplicit {
					kind = IssueExternalRootMissing
				}
				issue := InvalidSoftwareIssue{
					Software: sw,
					Kind:     kind,
				}
				change.InvalidItems = append(change.InvalidItems, issue)
				report.InvalidExternal = append(report.InvalidExternal, issue)
				continue
			}
			if !sw.InstallExists {
				issue := InvalidSoftwareIssue{
					Software: sw,
					Kind:     IssueExternalDirMissing,
				}
				change.InvalidItems = append(change.InvalidItems, issue)
				report.InvalidExternal = append(report.InvalidExternal, issue)
				continue
			}
			if sw.ExecutablePath != "" && !sw.ExecutableExists {
				issue := InvalidSoftwareIssue{
					Software: sw,
					Kind:     IssueExternalExeMissing,
				}
				// 仅当该外部软件拥有独立子目录（非直接位于共享根目录下）时，尝试推荐替代主程序。
				if grp.hasExplicit && sw.InstallPath != "" && !winutil.SamePath(sw.InstallPath, rootDir) {
					suggested := s.findReplacementExecutables(sw.InstallPath, trackedExeSet)
					issue.SuggestedExes = suggested
					if len(suggested) > 0 {
						issue.BestExe = suggested[0]
					}
				}
				change.InvalidItems = append(change.InvalidItems, issue)
				report.InvalidExternal = append(report.InvalidExternal, issue)
			}
		}

		// 仅对带有显式外部根目录且目录可访问的外部文件夹扫描新增软件
		if grp.hasExplicit && rootExists {
			scanRes, err := s.scanExternalFolderWithManaged(rootDir, mode, depth, managed)
			if err != nil {
				change.ScanError = err.Error()
			} else if scanRes != nil {
				ignoredSet := make(map[string]struct{}, len(pref.IgnoredPaths))
				for _, ig := range pref.IgnoredPaths {
					if clean := strings.TrimSpace(ig); clean != "" {
						ignoredSet[strings.ToLower(filepath.Clean(clean))] = struct{}{}
					}
				}
				for _, cand := range scanRes.Candidates {
					if cand.AlreadyAdded {
						continue
					}
					ignoreKey := strings.ToLower(ExternalCandidateIgnorePath(cand, mode))
					if _, isIgnored := ignoredSet[ignoreKey]; isIgnored {
						change.IgnoredCount++
						continue
					}
					change.AddedItems = append(change.AddedItems, cand)
				}
			}
		}

		if !change.RootExists || len(change.InvalidItems) > 0 || len(change.AddedItems) > 0 || change.ScanError != "" {
			report.ExternalFolders = append(report.ExternalFolders, change)
			report.TotalAdded += len(change.AddedItems)
		}
	}

	sort.SliceStable(report.ExternalFolders, func(i, j int) bool {
		li := strings.ToLower(report.ExternalFolders[i].RootName)
		lj := strings.ToLower(report.ExternalFolders[j].RootName)
		if li != lj {
			return li < lj
		}
		return strings.ToLower(report.ExternalFolders[i].RootDir) < strings.ToLower(report.ExternalFolders[j].RootDir)
	})

	report.TotalInvalid = len(report.InvalidManaged) + len(report.InvalidExternal)

	logger.Info("软件维护检查完成: 失效已托管=%d, 失效外部=%d, 外部新增=%d, 变更外部目录=%d",
		len(report.InvalidManaged), len(report.InvalidExternal), report.TotalAdded, len(report.ExternalFolders))

	return report
}

// ApplyMaintenance 执行用户确认的软件维护计划：移除失效记录、修复主程序、导入外部新增软件并保存忽略项。
func (s *Service) ApplyMaintenance(plan MaintenancePlan) (*MaintenanceApplyResult, error) {
	result := &MaintenanceApplyResult{}

	// 1. 移除失效条目（仅移除托管记录/外部快捷方式，绝不删除磁盘目录或归档）
	if len(plan.RemoveItems) > 0 {
		delSum, err := s.BatchDeleteSoftware(plan.RemoveItems, false, false)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("移除失效记录失败: %v", err))
		} else if delSum != nil {
			result.Removed = delSum.Deleted
			for _, f := range delSum.Failed {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", f.Name, f.Error))
			}
		}
	}

	// 2. 修复主程序路径
	for _, rep := range plan.RepairExes {
		exe := strings.TrimSpace(rep.NewExePath)
		if rep.SoftwareID == "" || exe == "" {
			continue
		}
		if !fileExists(exe) {
			result.Errors = append(result.Errors, fmt.Sprintf("目标主程序不存在: %s", exe))
			continue
		}
		if err := s.UpdateSoftwareExecutable(rep.SoftwareID, exe); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("修复主程序失败: %v", err))
			continue
		}
		result.Repaired++
	}

	// 3. 导入勾选的外部文件夹新增软件
	if len(plan.ImportItems) > 0 {
		impSum, err := s.ImportExternalShortcuts(plan.ImportItems)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("导入外部软件失败: %v", err))
		} else if impSum != nil {
			result.Added = impSum.Added
			result.AddedSkipped = impSum.Skipped
			// 若导入项曾位于忽略列表中，顺便解除忽略
			unignoreByRoot := make(map[string][]string)
			for _, sw := range impSum.Added {
				if sw.ExternalRoot == "" {
					continue
				}
				unignoreByRoot[sw.ExternalRoot] = append(unignoreByRoot[sw.ExternalRoot], sw.InstallPath, sw.ExecutablePath)
			}
			for root, paths := range unignoreByRoot {
				_ = s.settings.UpsertExternalFolderPref(root, "", 0, paths)
			}
		}
	}

	// 4. 持久化用户标记为忽略的新增候选路径
	for root, paths := range plan.IgnoreByRoot {
		if root == "" || len(paths) == 0 {
			continue
		}
		if err := s.settings.AddExternalFolderIgnoredPaths(root, paths); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("保存忽略列表失败: %v", err))
			continue
		}
		result.Ignored += len(paths)
	}

	logger.Info("执行软件维护完成: 移除=%d, 修复=%d, 新增=%d, 忽略=%d, 错误=%d",
		result.Removed, result.Repaired, len(result.Added), result.Ignored, len(result.Errors))
	return result, nil
}

// RescanExternalFolderAdded 持久化外部文件夹的新扫描模式与深度，并重新扫描未添加的新增候选（自动过滤已忽略项）。
func (s *Service) RescanExternalFolderAdded(rootDir string, mode ExternalScanMode, maxDepth int) ([]ExternalCandidate, int, ExternalScanMode, int, error) {
	normMode := NormalizeExternalScanMode(mode)
	normDepth := NormalizeExternalScanDepth(maxDepth)
	if err := s.settings.UpsertExternalFolderPref(rootDir, string(normMode), normDepth, nil); err != nil {
		return nil, 0, normMode, normDepth, err
	}
	managed, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, 0, normMode, normDepth, err
	}
	scanRes, err := s.scanExternalFolderWithManaged(rootDir, normMode, normDepth, managed)
	if err != nil {
		return nil, 0, normMode, normDepth, err
	}
	pref, _ := s.settings.GetExternalFolderPref(rootDir)
	ignoredSet := make(map[string]struct{}, len(pref.IgnoredPaths))
	for _, ig := range pref.IgnoredPaths {
		if clean := strings.TrimSpace(ig); clean != "" {
			ignoredSet[strings.ToLower(filepath.Clean(clean))] = struct{}{}
		}
	}
	var added []ExternalCandidate
	ignoredCount := 0
	for _, cand := range scanRes.Candidates {
		if cand.AlreadyAdded {
			continue
		}
		ignoreKey := strings.ToLower(ExternalCandidateIgnorePath(cand, normMode))
		if _, isIgnored := ignoredSet[ignoreKey]; isIgnored {
			ignoredCount++
			continue
		}
		added = append(added, cand)
	}
	return added, ignoredCount, normMode, normDepth, nil
}

func (s *Service) findReplacementExecutables(dir string, exclude map[string]struct{}) []string {
	if dir == "" || !dirExists(dir) {
		return nil
	}
	raw := s.FindExecutablesInDirectory(dir)
	if len(raw) == 0 {
		return nil
	}
	var nonUninst []string
	var fallback []string
	for _, p := range raw {
		clean := filepath.Clean(p)
		if exclude != nil {
			if _, skip := exclude[strings.ToLower(clean)]; skip {
				continue
			}
		}
		if isUninstallerExecutable(clean) {
			fallback = append(fallback, clean)
		} else {
			nonUninst = append(nonUninst, clean)
		}
	}
	pool := nonUninst
	if len(pool) == 0 {
		pool = fallback
	}
	if len(pool) == 0 {
		return nil
	}
	return sortExternalExecutables(dir, dedupeCleanPaths(pool))
}
