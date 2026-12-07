package software

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

const (
	// DefaultExternalScanMaxDepth 为外部文件夹扫描的默认目录递归深度。
	DefaultExternalScanMaxDepth = 5
	// MinExternalScanMaxDepth 为允许设置的最小外部文件夹扫描深度。
	MinExternalScanMaxDepth = 1
	// MaxExternalScanMaxDepth 为允许设置的最大外部文件夹扫描深度。
	MaxExternalScanMaxDepth = 10
)

// ErrExternalDirInsideManaged 表示目标外部目录位于 CarryDock 自身安装或归档目录内。
var ErrExternalDirInsideManaged = errors.New("目标文件夹位于 CarryDock 安装或归档目录内，请直接扫描安装目录进行托管")

// ExternalScanMode 定义外部文件夹的扫描聚类模式。
type ExternalScanMode string

const (
	// ExternalScanModeByDir 按软件目录智能聚合（每个软件目录聚合成 1 个候选项并优选主程序）。
	ExternalScanModeByDir ExternalScanMode = "dir"
	// ExternalScanModeByExe 按可执行文件平铺（每个可执行文件作为独立候选项）。
	ExternalScanModeByExe ExternalScanMode = "exe"
)

// ExternalCandidate 表示从外部文件夹中识别出的单个待导入软件候选。
type ExternalCandidate struct {
	Key          string
	Name         string
	InstallPath  string
	RelativeDir  string
	SelectedExe  string
	Executables  []string
	AlreadyAdded bool
}

// ExternalScanResult 表示扫描外部文件夹后的聚合结果。
type ExternalScanResult struct {
	RootDir          string
	RootName         string
	MaxDepth         int
	Mode             ExternalScanMode
	Candidates       []ExternalCandidate
	TotalExecutables int
}

// ExternalImportItem 表示用户确认导入的单条外部快捷方式配置。
type ExternalImportItem struct {
	Name           string
	InstallPath    string
	ExecutablePath string
	ExternalRoot   string
}

// ExternalImportSummary 表示批量导入外部快捷方式的结果摘要。
type ExternalImportSummary struct {
	Added   []model.Software
	Skipped int
}

var ignoredExternalDirNames = map[string]struct{}{
	".git":                      {},
	".svn":                      {},
	".hg":                       {},
	"node_modules":              {},
	"__pycache__":               {},
	"$recycle.bin":              {},
	"system volume information": {},
}

var helperSubdirNames = map[string]struct{}{
	"config":    {},
	"drivers":   {},
	"driver":    {},
	"altexe":    {},
	"32-bit":    {},
	"64-bit":    {},
	"x86":       {},
	"x64":       {},
	"amd64":     {},
	"arm64":     {},
	"win32":     {},
	"win64":     {},
	"bin":       {},
	"lib":       {},
	"libs":      {},
	"plugins":   {},
	"plugin":    {},
	"resources": {},
	"locales":   {},
	"lang":      {},
	"data":      {},
	"skin":      {},
	"skins":     {},
	"cache":     {},
	"logs":      {},
	"temp":      {},
	"tmp":       {},
	"redist":    {},
	"runtime":   {},
	"jre":       {},
	"python":    {},
}

var genericExeStems = map[string]struct{}{
	"start":  {},
	"run":    {},
	"launch": {},
	"main":   {},
	"app":    {},
	"index":  {},
}

// NormalizeExternalScanMode 将扫描模式字符串规整为受支持的模式值。
func NormalizeExternalScanMode(mode ExternalScanMode) ExternalScanMode {
	if strings.EqualFold(strings.TrimSpace(string(mode)), string(ExternalScanModeByExe)) {
		return ExternalScanModeByExe
	}
	return ExternalScanModeByDir
}

// NormalizeExternalScanDepth 规范化外部文件夹扫描深度。
func NormalizeExternalScanDepth(depth int) int {
	if depth <= 0 {
		return DefaultExternalScanMaxDepth
	}
	if depth < MinExternalScanMaxDepth {
		return MinExternalScanMaxDepth
	}
	if depth > MaxExternalScanMaxDepth {
		return MaxExternalScanMaxDepth
	}
	return depth
}

// ScanExternalFolder 只读扫描外部文件夹，按指定聚类模式提取软件候选并标记已添加项。
func (s *Service) ScanExternalFolder(rootDir string, mode ExternalScanMode, maxDepth int) (*ExternalScanResult, error) {
	managed, _ := s.LoadManagedSoftware()
	return s.scanExternalFolderWithManaged(rootDir, mode, maxDepth, managed)
}

func (s *Service) scanExternalFolderWithManaged(rootDir string, mode ExternalScanMode, maxDepth int, managed []model.Software) (*ExternalScanResult, error) {
	trimmed := strings.TrimSpace(rootDir)
	if trimmed == "" {
		return nil, errors.New("外部文件夹路径不能为空")
	}
	cleanRoot := filepath.Clean(trimmed)
	if abs, err := filepath.Abs(cleanRoot); err == nil {
		cleanRoot = abs
	}
	if !dirExists(cleanRoot) {
		return nil, fmt.Errorf("外部文件夹不存在或无法访问: %s", cleanRoot)
	}

	installPath := strings.TrimSpace(s.settings.GetInstallPath())
	if installPath != "" && winutil.IsPathUnderOrEqual(cleanRoot, installPath) {
		return nil, ErrExternalDirInsideManaged
	}
	if archDir, err := s.resolveArchiveDirectoryPathReadOnly(); err == nil && archDir != "" {
		if winutil.IsPathUnderOrEqual(cleanRoot, archDir) {
			return nil, ErrExternalDirInsideManaged
		}
	}

	normMode := NormalizeExternalScanMode(mode)
	normDepth := NormalizeExternalScanDepth(maxDepth)
	allowedExts := buildAllowedExtMap(s.settings.GetExecutableExtensions())

	var candidates []ExternalCandidate
	totalExes := 0
	if normMode == ExternalScanModeByExe {
		candidates, totalExes = scanExternalByExe(cleanRoot, normDepth, allowedExts)
	} else {
		candidates, totalExes = scanExternalByDir(cleanRoot, normDepth, allowedExts)
	}

	markAlreadyAddedCandidates(candidates, managed, normMode)
	sortExternalCandidates(candidates)

	rootName := filepath.Base(cleanRoot)
	if rootName == "" || rootName == "." || rootName == string(filepath.Separator) {
		rootName = cleanRoot
	}

	logger.Info("外部文件夹扫描完成: 根目录=%s, 模式=%s, 深度=%d, 候选=%d, 可执行文件=%d",
		cleanRoot, normMode, normDepth, len(candidates), totalExes)

	return &ExternalScanResult{
		RootDir:          cleanRoot,
		RootName:         rootName,
		MaxDepth:         normDepth,
		Mode:             normMode,
		Candidates:       candidates,
		TotalExecutables: totalExes,
	}, nil
}

// ImportExternalShortcuts 将用户勾选的外部软件以只读引用形式写入托管列表。
func (s *Service) ImportExternalShortcuts(items []ExternalImportItem) (*ExternalImportSummary, error) {
	list, err := s.LoadManagedSoftware()
	if err != nil {
		return nil, err
	}
	summary := &ExternalImportSummary{}
	if len(items) == 0 {
		return summary, nil
	}

	nextOrder := nextSortOrder(list)
	changed := false

	for _, item := range items {
		dirPath := strings.TrimSpace(item.InstallPath)
		exePath := strings.TrimSpace(item.ExecutablePath)
		rootPath := strings.TrimSpace(item.ExternalRoot)
		if dirPath == "" {
			summary.Skipped++
			continue
		}
		if abs, err := filepath.Abs(filepath.Clean(dirPath)); err == nil {
			dirPath = abs
		}
		if !dirExists(dirPath) {
			summary.Skipped++
			continue
		}
		if exePath != "" {
			if abs, err := filepath.Abs(filepath.Clean(exePath)); err == nil {
				exePath = abs
			}
			if !fileExists(exePath) {
				summary.Skipped++
				continue
			}
		}
		if rootPath != "" {
			if abs, err := filepath.Abs(filepath.Clean(rootPath)); err == nil {
				rootPath = abs
			}
		}

		dup := false
		for _, existing := range list {
			if exePath != "" {
				if existing.ExecutablePath != "" && winutil.SamePath(existing.ExecutablePath, exePath) {
					dup = true
					break
				}
			} else if existing.InstallPath != "" && winutil.SamePath(existing.InstallPath, dirPath) {
				dup = true
				break
			}
		}
		if dup {
			summary.Skipped++
			continue
		}

		name := strings.TrimSpace(item.Name)
		if name == "" {
			if exePath != "" {
				stem := strings.TrimSuffix(filepath.Base(exePath), filepath.Ext(exePath))
				if stem != "" && !isGenericExeStem(stem) {
					name = stem
				}
			}
			if name == "" {
				name = filepath.Base(dirPath)
			}
		}

		sw := model.Software{
			ID:               newUUID(),
			Name:             name,
			InstallPath:      dirPath,
			ExecutablePath:   exePath,
			SortOrder:        nextOrder,
			IsExternal:       true,
			ExternalRoot:     rootPath,
			InstallExists:    true,
			ExecutableExists: exePath != "" && fileExists(exePath),
			Status:           model.StatusManaged,
		}
		nextOrder++
		list = append(list, sw)
		summary.Added = append(summary.Added, sw)
		changed = true
	}

	if changed {
		if err := s.saveManagedSoftware(list); err != nil {
			return nil, err
		}
		logger.Info("已导入外部软件快捷方式: 新增=%d, 跳过=%d", len(summary.Added), summary.Skipped)
	}
	return summary, nil
}

// RenameExternalSoftware 仅修改外部快捷方式在 CarryDock 中的显示名称，绝不修改磁盘文件夹名称。
func (s *Service) RenameExternalSoftware(softwareID, newDisplayName string) error {
	trimmed := strings.TrimSpace(newDisplayName)
	if trimmed == "" {
		return errors.New("快捷方式名称不能为空")
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return errors.New("快捷方式名称不能包含换行符")
	}

	list, err := s.LoadManagedSoftware()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == softwareID {
			if !list[i].IsExternal {
				return errors.New("仅外部快捷方式支持仅改显示名")
			}
			list[i].Name = trimmed
			list[i].CustomName = trimmed
			logger.Info("已重命名外部快捷方式: ID=%s -> %s", softwareID, trimmed)
			return s.saveManagedSoftware(list)
		}
	}
	return fmt.Errorf("未找到指定软件记录 (ID: %s)", softwareID)
}

func scanExternalByDir(rootDir string, maxDepth int, allowedExts map[string]struct{}) ([]ExternalCandidate, int) {
	var candidates []ExternalCandidate
	totalExes := 0

	var collectSubtree func(dir string, depth int) []string
	collectSubtree = func(dir string, depth int) []string {
		if depth > maxDepth {
			return nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		var out []string
		for _, ent := range entries {
			name := ent.Name()
			full := filepath.Join(dir, name)
			if ent.IsDir() {
				if shouldSkipExternalDir(name) {
					continue
				}
				if depth < maxDepth {
					out = append(out, collectSubtree(full, depth+1)...)
				}
				continue
			}
			if isAllowedExecutableFile(name, allowedExts) && !isUninstallerExecutable(full) {
				out = append(out, full)
			}
		}
		return out
	}

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if depth > maxDepth {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var directExes []string
		var subdirs []os.DirEntry
		for _, ent := range entries {
			name := ent.Name()
			full := filepath.Join(dir, name)
			if ent.IsDir() {
				if shouldSkipExternalDir(name) {
					continue
				}
				subdirs = append(subdirs, ent)
				continue
			}
			if isAllowedExecutableFile(name, allowedExts) && !isUninstallerExecutable(full) {
				directExes = append(directExes, full)
			}
		}

		if depth == 0 {
			var rootExes []string
			rootExes = append(rootExes, directExes...)
			for _, sub := range subdirs {
				subFull := filepath.Join(dir, sub.Name())
				if isHelperSubdirName(sub.Name()) {
					if depth < maxDepth {
						rootExes = append(rootExes, collectSubtree(subFull, depth+1)...)
					}
					continue
				}
				if depth < maxDepth {
					walk(subFull, depth+1)
				}
			}
			if len(rootExes) > 0 {
				sortedExes := sortExternalExecutables(dir, dedupeCleanPaths(rootExes))
				totalExes += len(sortedExes)
				candidates = append(candidates, ExternalCandidate{
					Key:         "dir:" + strings.ToLower(filepath.Clean(dir)),
					Name:        filepath.Base(dir),
					InstallPath: dir,
					RelativeDir: ".",
					SelectedExe: sortedExes[0],
					Executables: sortedExes,
				})
			}
			return
		}

		// 非根目录分支上，首个直接包含非卸载可执行文件的目录视为软件根目录
		if len(directExes) > 0 {
			allExes := append([]string(nil), directExes...)
			if depth < maxDepth {
				for _, sub := range subdirs {
					subFull := filepath.Join(dir, sub.Name())
					allExes = append(allExes, collectSubtree(subFull, depth+1)...)
				}
			}
			sortedExes := sortExternalExecutables(dir, dedupeCleanPaths(allExes))
			totalExes += len(sortedExes)
			relDir := relativeDisplayPath(rootDir, dir)
			candidates = append(candidates, ExternalCandidate{
				Key:         "dir:" + strings.ToLower(filepath.Clean(dir)),
				Name:        filepath.Base(dir),
				InstallPath: dir,
				RelativeDir: relDir,
				SelectedExe: sortedExes[0],
				Executables: sortedExes,
			})
			return
		}

		if depth < maxDepth {
			for _, sub := range subdirs {
				walk(filepath.Join(dir, sub.Name()), depth+1)
			}
		}
	}

	walk(rootDir, 0)
	return candidates, totalExes
}

func scanExternalByExe(rootDir string, maxDepth int, allowedExts map[string]struct{}) ([]ExternalCandidate, int) {
	var candidates []ExternalCandidate
	seen := make(map[string]struct{})

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if depth > maxDepth {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, ent := range entries {
			name := ent.Name()
			full := filepath.Join(dir, name)
			if ent.IsDir() {
				if shouldSkipExternalDir(name) {
					continue
				}
				if depth < maxDepth {
					walk(full, depth+1)
				}
				continue
			}
			if !isAllowedExecutableFile(name, allowedExts) || isUninstallerExecutable(full) {
				continue
			}
			key := strings.ToLower(filepath.Clean(full))
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}

			stem := strings.TrimSuffix(name, filepath.Ext(name))
			displayName := stem
			if displayName == "" || isGenericExeStem(stem) {
				if parentName := filepath.Base(dir); parentName != "" && parentName != "." {
					displayName = parentName
				}
			}
			candidates = append(candidates, ExternalCandidate{
				Key:         "exe:" + key,
				Name:        displayName,
				InstallPath: dir,
				RelativeDir: relativeDisplayPath(rootDir, dir),
				SelectedExe: full,
				Executables: []string{full},
			})
		}
	}

	walk(rootDir, 0)
	return candidates, len(candidates)
}

func markAlreadyAddedCandidates(candidates []ExternalCandidate, managed []model.Software, mode ExternalScanMode) {
	if len(candidates) == 0 || len(managed) == 0 {
		return
	}
	for i := range candidates {
		c := &candidates[i]
		for _, m := range managed {
			if mode == ExternalScanModeByDir {
				if (m.InstallPath != "" && winutil.SamePath(m.InstallPath, c.InstallPath)) ||
					(m.ExecutablePath != "" && c.SelectedExe != "" && winutil.SamePath(m.ExecutablePath, c.SelectedExe)) {
					c.AlreadyAdded = true
					break
				}
			} else {
				if m.ExecutablePath != "" && c.SelectedExe != "" && winutil.SamePath(m.ExecutablePath, c.SelectedExe) {
					c.AlreadyAdded = true
					break
				}
			}
		}
	}
}

func sortExternalCandidates(candidates []ExternalCandidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		aRoot := a.RelativeDir == "."
		bRoot := b.RelativeDir == "."
		if aRoot != bRoot {
			return aRoot
		}
		ra := strings.ToLower(a.RelativeDir)
		rb := strings.ToLower(b.RelativeDir)
		if ra != rb {
			return ra < rb
		}
		na := strings.ToLower(a.Name)
		nb := strings.ToLower(b.Name)
		if na != nb {
			return na < nb
		}
		return strings.ToLower(a.SelectedExe) < strings.ToLower(b.SelectedExe)
	})
}

func buildAllowedExtMap(exts []string) map[string]struct{} {
	allowed := make(map[string]struct{}, len(exts))
	for _, e := range exts {
		trimmed := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(e, ".")))
		if trimmed != "" {
			allowed[trimmed] = struct{}{}
		}
	}
	return allowed
}

func isAllowedExecutableFile(fileName string, allowedExts map[string]struct{}) bool {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")
	if ext == "" {
		return false
	}
	_, ok := allowedExts[ext]
	return ok
}

func shouldSkipExternalDir(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return true
	}
	if strings.HasPrefix(lower, ".") && lower != "." {
		return true
	}
	_, ignored := ignoredExternalDirNames[lower]
	return ignored
}

func isHelperSubdirName(name string) bool {
	_, ok := helperSubdirNames[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func isGenericExeStem(stem string) bool {
	_, ok := genericExeStems[strings.ToLower(strings.TrimSpace(stem))]
	return ok
}

func isUninstallerExecutable(path string) bool {
	base := filepath.Base(path)
	stem := strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
	if stem == "" {
		return false
	}
	if strings.Contains(stem, "unins000") || strings.HasPrefix(stem, "uninstall") || strings.HasPrefix(stem, "uninst") {
		return true
	}
	if strings.HasPrefix(stem, "unins") {
		rest := stem[len("unins"):]
		if rest == "" {
			return true
		}
		allDigits := true
		for _, r := range rest {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true
		}
	}
	return false
}

func relativeDisplayPath(rootDir, targetDir string) string {
	rel, err := filepath.Rel(rootDir, targetDir)
	if err != nil || rel == "" || rel == "." {
		return "."
	}
	return filepath.Clean(rel)
}

func dedupeCleanPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func sortExternalExecutables(dir string, exes []string) []string {
	out := slices.Clone(exes)
	sort.SliceStable(out, func(i, j int) bool {
		si := scoreExternalExecutable(dir, out[i])
		sj := scoreExternalExecutable(dir, out[j])
		if si != sj {
			return si > sj
		}
		bi := strings.ToLower(filepath.Base(out[i]))
		bj := strings.ToLower(filepath.Base(out[j]))
		if len(bi) != len(bj) {
			return len(bi) < len(bj)
		}
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// pickBestExternalExecutable 从目录的一组候选可执行文件中选出最可能为主程序的路径。
func pickBestExternalExecutable(dir string, exes []string) string {
	if len(exes) == 0 {
		return ""
	}
	return sortExternalExecutables(dir, exes)[0]
}

func scoreExternalExecutable(dir, exePath string) int {
	score := 0
	depth := relativeDepth(exePath, dir)
	if depth <= 1 {
		score += 1000
	} else {
		score -= (depth - 1) * 100
	}

	if isUninstallerExecutable(exePath) {
		score -= 2000
	} else {
		score += 500
	}

	ext := strings.ToLower(filepath.Ext(exePath))
	switch ext {
	case ".exe":
		score += 200
	case ".bat", ".cmd":
		score += 50
	}

	dirNorm := normalizeNameForMatch(filepath.Base(dir))
	stem := strings.TrimSuffix(filepath.Base(exePath), filepath.Ext(exePath))
	stemLower := strings.ToLower(stem)
	stemNorm := normalizeNameForMatch(stem)
	if dirNorm != "" && stemNorm != "" {
		switch {
		case stemNorm == dirNorm:
			score += 400
		case strings.Contains(stemNorm, dirNorm) || strings.Contains(dirNorm, stemNorm):
			score += 200
		}
	}

	// 架构偏好
	isAMD64 := runtime.GOARCH == "amd64"
	switch {
	case strings.Contains(stemLower, "arm64") || strings.HasSuffix(stemLower, "_arm") || strings.Contains(stemLower, "arm"):
		if runtime.GOARCH == "arm64" {
			score += 80
		} else {
			score -= 100
		}
	case strings.Contains(stemLower, "x64") || strings.Contains(stemLower, "amd64") ||
		strings.HasSuffix(stemLower, "_64") || strings.HasSuffix(stemLower, "-64") || strings.HasSuffix(stemLower, "64"):
		if isAMD64 {
			score += 80
		} else {
			score += 10
		}
	case strings.Contains(stemLower, "x86") || strings.Contains(stemLower, "x32") ||
		strings.Contains(stemLower, "win32") || strings.HasSuffix(stemLower, "_32") || strings.HasSuffix(stemLower, "-32"):
		if isAMD64 {
			score += 10
		} else {
			score += 60
		}
	default:
		score += 40
	}

	// 惩罚辅助工具/CLI/升级器等关键词
	for _, kw := range []string{
		"crash", "helper", "update", "updater", "elevate",
		"driver", "service", "daemon", "console", "cli", "unins",
	} {
		if strings.Contains(stemLower, kw) {
			score -= 80
		}
	}

	return score
}

func normalizeNameForMatch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r == ' ' || r == '_' || r == '-' || r == '.' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
