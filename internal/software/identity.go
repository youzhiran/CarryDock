package software

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"carrydock/internal/model"
	"carrydock/internal/winutil"
)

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
