package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type scoopRawManifest struct {
	Version      string                       `json:"version"`
	Description  string                       `json:"description"`
	Homepage     string                       `json:"homepage"`
	License      json.RawMessage              `json:"license"`
	Notes        json.RawMessage              `json:"notes"`
	URL          json.RawMessage              `json:"url"`
	Hash         json.RawMessage              `json:"hash"`
	ExtractDir   json.RawMessage              `json:"extract_dir"`
	ExtractTo    json.RawMessage              `json:"extract_to"`
	Bin          json.RawMessage              `json:"bin"`
	Shortcuts    json.RawMessage              `json:"shortcuts"`
	Persist      json.RawMessage              `json:"persist"`
	EnvAddPath   json.RawMessage              `json:"env_add_path"`
	EnvSet       map[string]string            `json:"env_set"`
	InnoSetup    bool                         `json:"innosetup"`
	PreInstall   json.RawMessage              `json:"pre_install"`
	PostInstall  json.RawMessage              `json:"post_install"`
	Installer    json.RawMessage              `json:"installer"`
	Uninstaller  json.RawMessage              `json:"uninstaller"`
	Architecture map[string]scoopArchOverride `json:"architecture"`
}

type scoopArchOverride struct {
	URL         json.RawMessage   `json:"url"`
	Hash        json.RawMessage   `json:"hash"`
	ExtractDir  json.RawMessage   `json:"extract_dir"`
	ExtractTo   json.RawMessage   `json:"extract_to"`
	Bin         json.RawMessage   `json:"bin"`
	Shortcuts   json.RawMessage   `json:"shortcuts"`
	Persist     json.RawMessage   `json:"persist"`
	EnvAddPath  json.RawMessage   `json:"env_add_path"`
	EnvSet      map[string]string `json:"env_set"`
	PreInstall  json.RawMessage   `json:"pre_install"`
	PostInstall json.RawMessage   `json:"post_install"`
	Installer   json.RawMessage   `json:"installer"`
	Uninstaller json.RawMessage   `json:"uninstaller"`
}

// ParseScoopManifest 将单个 Scoop JSON 清单转换为 CarryDock 原生 PackageManifest。
// 严格遵循安全降级原则：绝不执行 PowerShell 脚本，而是完整记录到 Compat.SkippedScripts 供用户知情。
func ParseScoopManifest(data []byte, fallbackName, originRef string) (PackageManifest, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return PackageManifest{}, fmt.Errorf("Scoop 清单内容为空")
	}
	var raw scoopRawManifest
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return PackageManifest{}, fmt.Errorf("解析 Scoop 清单失败: %w", err)
	}
	if strings.TrimSpace(raw.Version) == "" && len(raw.URL) == 0 && len(raw.Architecture) == 0 {
		return PackageManifest{}, fmt.Errorf("不是有效的 Scoop 清单（缺少 version/url/architecture）")
	}

	baseName := strings.TrimSpace(fallbackName)
	baseName = strings.TrimSuffix(baseName, filepath.Ext(baseName))
	if baseName == "" {
		baseName = "scoop-app"
	}
	pkgID := SanitizePackageID(baseName)
	displayName := baseName

	compat := &CompatReport{
		OriginFormat: SourceKindScoop,
		OriginRef:    originRef,
		Status:       CompatStatusFull,
	}

	// 收集顶层被安全拦截的脚本
	collectScoopScripts(compat, "", raw.PreInstall, raw.PostInstall, raw.Installer, raw.Uninstaller)

	// 提取主程序、快捷方式、路径与环境变量的通用解析器
	parseExecSpec := func(shortcutsRaw, binRaw json.RawMessage, curDisplayName string) (main string, bins []string, args string, presets []LaunchPresetSpec, newDisplayName string) {
		newDisplayName = curDisplayName
		for _, sc := range parseScoopNestedStringList(shortcutsRaw) {
			if len(sc) == 0 {
				continue
			}
			exeRel, ok := cleanRelativeManifestPath(sc[0])
			if !ok {
				continue
			}
			if !slices.Contains(bins, exeRel) {
				bins = append(bins, exeRel)
			}
			if main == "" {
				main = exeRel
				if len(sc) >= 2 && strings.TrimSpace(sc[1]) != "" {
					newDisplayName = strings.TrimSpace(sc[1])
				}
				if len(sc) >= 3 && strings.TrimSpace(sc[2]) != "" && args == "" {
					args = strings.TrimSpace(sc[2])
				}
			} else if len(sc) >= 2 && strings.TrimSpace(sc[1]) != "" {
				preset := LaunchPresetSpec{
					Name:       strings.TrimSpace(sc[1]),
					Executable: exeRel,
				}
				if len(sc) >= 3 {
					preset.Args = strings.TrimSpace(sc[2])
				}
				presets = append(presets, preset)
			}
		}
		for _, b := range parseScoopNestedStringList(binRaw) {
			if len(b) == 0 {
				continue
			}
			exeRel, ok := cleanRelativeManifestPath(b[0])
			if !ok {
				continue
			}
			if !slices.Contains(bins, exeRel) {
				bins = append(bins, exeRel)
			}
			if main == "" {
				main = exeRel
			}
		}
		return main, bins, args, presets, newDisplayName
	}

	parsePathEntries := func(rawPaths json.RawMessage) []string {
		var out []string
		for _, p := range parseScoopStringList(rawPaths) {
			trimmedPath := strings.TrimSpace(p)
			if trimmedPath == "." {
				if !slices.Contains(out, ".") {
					out = append(out, ".")
				}
				continue
			}
			if clean, ok := cleanRelativeManifestPath(trimmedPath); ok && !slices.Contains(out, clean) {
				out = append(out, clean)
			}
		}
		return out
	}

	var persistRules []PersistRule
	seenPersist := make(map[string]struct{})
	appendPersistRules := func(rawPersist json.RawMessage) {
		for _, item := range parseScoopNestedStringList(rawPersist) {
			if len(item) == 0 {
				continue
			}
			if clean, ok := cleanRelativeManifestPath(item[0]); ok {
				key := strings.ToLower(clean)
				if _, dup := seenPersist[key]; dup {
					continue
				}
				seenPersist[key] = struct{}{}
				persistRules = append(persistRules, PersistRule{
					Path: clean,
					Type: "auto",
				})
			}
		}
	}

	mainExe, allBins, launchArgs, presets, displayName := parseExecSpec(raw.Shortcuts, raw.Bin, displayName)
	appendPersistRules(raw.Persist)
	pathEntries := parsePathEntries(raw.EnvAddPath)
	var launchEnv map[string]string
	if len(raw.EnvSet) > 0 {
		launchEnv = make(map[string]string, len(raw.EnvSet))
		for k, v := range raw.EnvSet {
			launchEnv[k] = v
		}
	}

	artifacts := make(map[string]ArtifactGroup)
	unsupportedReason := ""
	var installerExeWarnings []string
	if raw.InnoSetup {
		unsupportedReason = "该 Scoop 清单声明为 Inno Setup 安装程序（innosetup: true），暂不支持直接便携解包"
	}

	buildFiles := func(urlsRaw, hashesRaw, extractDirRaw, extractToRaw json.RawMessage) []ArtifactFile {
		urls := parseScoopStringList(urlsRaw)
		hashes := parseScoopStringList(hashesRaw)
		extDirs := parseScoopStringList(extractDirRaw)
		extTos := parseScoopStringList(extractToRaw)

		files := make([]ArtifactFile, 0, len(urls))
		for i, u := range urls {
			u = strings.TrimSpace(u)
			if u == "" {
				continue
			}
			fn := InferFilenameFromURL(u)
			packer := "auto"
			lowerFN := strings.ToLower(fn)
			if strings.HasSuffix(lowerFN, ".msi") || strings.HasSuffix(lowerFN, ".msp") || strings.HasSuffix(lowerFN, ".msix") {
				if unsupportedReason == "" {
					unsupportedReason = fmt.Sprintf("包含非便携安装器文件 (%s)，暂不支持直接解包", fn)
				}
			}
			// Scoop 常以 #/dl.7z 显式指定用 7z 解压 SFX/NSIS
			if strings.HasSuffix(lowerFN, ".7z") {
				packer = "7z"
			} else if looksLikeInstallerExe(fn) {
				warn := fmt.Sprintf("检测到下载文件 (%s) 可能是传统安装向导程序而非纯绿色单文件，安装后若启动为安装界面请改用便携压缩包。", fn)
				if !slices.Contains(installerExeWarnings, warn) {
					installerExeWarnings = append(installerExeWarnings, warn)
				}
			}
			f := ArtifactFile{
				URL:      u,
				Filename: fn,
				Packer:   packer,
			}
			if i < len(hashes) {
				f.Hash = normalizeScoopHash(hashes[i])
			}
			if len(extDirs) == 1 {
				if clean, ok := cleanRelativeManifestPath(extDirs[0]); ok {
					f.ExtractDir = clean
				}
			} else if i < len(extDirs) {
				if clean, ok := cleanRelativeManifestPath(extDirs[i]); ok {
					f.ExtractDir = clean
				}
			}
			if len(extTos) == 1 {
				if clean, ok := cleanRelativeManifestPath(extTos[0]); ok {
					f.ExtractTo = clean
				}
			} else if i < len(extTos) {
				if clean, ok := cleanRelativeManifestPath(extTos[i]); ok {
					f.ExtractTo = clean
				}
			}
			files = append(files, f)
		}
		return files
	}

	if len(raw.Architecture) > 0 {
		archMap := map[string]string{
			"64bit": "amd64",
			"32bit": "386",
			"arm64": "arm64",
		}
		for _, scoopKey := range []string{"64bit", "arm64", "32bit"} {
			ov, exists := raw.Architecture[scoopKey]
			if !exists {
				continue
			}
			targetKey := archMap[scoopKey]
			collectScoopScripts(compat, scoopKey+".", ov.PreInstall, ov.PostInstall, ov.Installer, ov.Uninstaller)
			appendPersistRules(ov.Persist)

			urls := ov.URL
			if len(urls) == 0 {
				urls = raw.URL
			}
			hashes := ov.Hash
			if len(hashes) == 0 {
				hashes = raw.Hash
			}
			ed := ov.ExtractDir
			if len(ed) == 0 {
				ed = raw.ExtractDir
			}
			et := ov.ExtractTo
			if len(et) == 0 {
				et = raw.ExtractTo
			}
			files := buildFiles(urls, hashes, ed, et)
			if len(files) == 0 {
				continue
			}

			grp := ArtifactGroup{Files: files}
			if len(ov.Shortcuts) > 0 || len(ov.Bin) > 0 {
				ovMain, ovBins, ovArgs, ovPresets, _ := parseExecSpec(ov.Shortcuts, ov.Bin, displayName)
				grp.Main = ovMain
				grp.Bin = ovBins
				grp.LaunchArgs = ovArgs
				grp.Presets = ovPresets
			}
			if len(ov.EnvAddPath) > 0 {
				grp.PathEntries = parsePathEntries(ov.EnvAddPath)
			}
			if len(ov.EnvSet) > 0 {
				grp.LaunchEnv = make(map[string]string, len(ov.EnvSet))
				for k, v := range ov.EnvSet {
					grp.LaunchEnv[k] = v
				}
			}
			artifacts[targetKey] = grp
		}

		// 顶层 Executables/Launch 仍按当前宿主偏好架构填充默认回退值，便于列表/详情展示与向后兼容
		preferredArchKeys := preferredScoopArchOrder(HostArch())
		for _, scoopKey := range preferredArchKeys {
			ov, exists := raw.Architecture[scoopKey]
			if !exists {
				continue
			}
			if len(ov.Shortcuts) > 0 || len(ov.Bin) > 0 {
				ovMain, ovBins, ovArgs, ovPresets, newName := parseExecSpec(ov.Shortcuts, ov.Bin, displayName)
				if displayName == baseName && newName != "" {
					displayName = newName
				}
				if mainExe == "" {
					mainExe = ovMain
				}
				for _, b := range ovBins {
					if !slices.Contains(allBins, b) {
						allBins = append(allBins, b)
					}
				}
				if launchArgs == "" {
					launchArgs = ovArgs
				}
				presets = append(presets, ovPresets...)
				break
			}
		}
		for _, scoopKey := range preferredArchKeys {
			ov, exists := raw.Architecture[scoopKey]
			if !exists {
				continue
			}
			if len(ov.EnvAddPath) > 0 {
				for _, pe := range parsePathEntries(ov.EnvAddPath) {
					if !slices.Contains(pathEntries, pe) {
						pathEntries = append(pathEntries, pe)
					}
				}
			}
			if len(ov.EnvSet) > 0 {
				if launchEnv == nil {
					launchEnv = make(map[string]string, len(ov.EnvSet))
				}
				for k, v := range ov.EnvSet {
					if _, exists := launchEnv[k]; !exists {
						launchEnv[k] = v
					}
				}
			}
			if len(ov.EnvAddPath) > 0 || len(ov.EnvSet) > 0 {
				break
			}
		}
	} else {
		files := buildFiles(raw.URL, raw.Hash, raw.ExtractDir, raw.ExtractTo)
		if len(files) > 0 {
			artifacts["any"] = ArtifactGroup{Files: files}
		}
	}

	if unsupportedReason != "" {
		compat.Status = CompatStatusUnsupported
		compat.Warnings = append(compat.Warnings, unsupportedReason)
	} else {
		if len(compat.SkippedScripts) > 0 {
			compat.Status = CompatStatusPartial
			compat.Warnings = append(compat.Warnings, "该 Scoop 清单包含 PowerShell 安装脚本；出于安全考虑 CarryDock 不会自动执行，请参考下方脚本摘要与说明。")
		}
		if len(installerExeWarnings) > 0 {
			compat.Status = CompatStatusPartial
			compat.Warnings = append(compat.Warnings, installerExeWarnings...)
		}
	}

	notes := strings.Join(parseScoopStringList(raw.Notes), "\n")
	desc := strings.TrimSpace(raw.Description)

	pkg := PackageManifest{
		SchemaVersion: CurrentSchemaVersion,
		ID:            pkgID,
		Name:          displayName,
		Version:       strings.TrimSpace(raw.Version),
		Summary:       desc,
		Description:   desc,
		Homepage:      strings.TrimSpace(raw.Homepage),
		License:       parseScoopLicense(raw.License),
		Notes:         strings.TrimSpace(notes),
		Artifacts:     artifacts,
		Executables: ExecutablesSpec{
			Main: mainExe,
			Bin:  allBins,
		},
		Launch: LaunchSpec{
			Args:        launchArgs,
			Env:         launchEnv,
			Presets:     presets,
			PathEntries: pathEntries,
		},
		Persist: persistRules,
		Compat:  compat,
	}
	pkg.Categories = InferPackageCategories(pkg)
	return pkg, nil
}

func looksLikeInstallerExe(filename string) bool {
	lower := strings.ToLower(strings.TrimSpace(filename))
	if !strings.HasSuffix(lower, ".exe") {
		return false
	}
	if strings.Contains(lower, "portable") {
		return false
	}
	for _, kw := range []string{"setup", "installer", "install", "websetup", "redist", "bootstrapper"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func preferredScoopArchOrder(hostArch string) []string {
	switch strings.ToLower(strings.TrimSpace(hostArch)) {
	case "arm64":
		return []string{"arm64", "64bit", "32bit"}
	case "386":
		return []string{"32bit", "64bit", "arm64"}
	default:
		return []string{"64bit", "32bit", "arm64"}
	}
}

// LoadScoopBucketFromDir 从本地 Scoop Bucket 目录（根或 bucket/ 子目录）扫描编译软件库索引。
func LoadScoopBucketFromDir(dir, sourceName string) (CatalogIndex, error) {
	bucketDir := filepath.Join(dir, "bucket")
	if info, err := os.Stat(bucketDir); err != nil || !info.IsDir() {
		bucketDir = dir
	}
	entries, err := os.ReadDir(bucketDir)
	if err != nil {
		return CatalogIndex{}, fmt.Errorf("读取 Scoop Bucket 目录失败: %w", err)
	}
	var pkgs []CatalogEntry
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") {
			continue
		}
		full := filepath.Join(bucketDir, de.Name())
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		pkg, err := ParseScoopManifest(raw, de.Name(), full)
		if err != nil {
			continue
		}
		pkgs = append(pkgs, pkg.ToCatalogEntry(true))
	}
	if len(pkgs) == 0 {
		return CatalogIndex{}, fmt.Errorf("Scoop Bucket 目录中未解析到有效软件清单")
	}
	slices.SortFunc(pkgs, func(a, b CatalogEntry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	name := strings.TrimSpace(sourceName)
	if name == "" {
		name = filepath.Base(filepath.Clean(dir))
	}
	return CatalogIndex{
		SchemaVersion: CurrentSchemaVersion,
		ID:            SanitizePackageID(name),
		Name:          name,
		Packages:      pkgs,
	}, nil
}

// LoadScoopBucketFromZip 从 Scoop Bucket GitHub Zipball 或离线 .zip 中流式编译软件库索引。
func LoadScoopBucketFromZip(zipPath, sourceName string) (CatalogIndex, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return CatalogIndex{}, fmt.Errorf("打开 Scoop Bucket ZIP 失败: %w", err)
	}
	defer zr.Close()

	// 判断 ZIP 内是否包含 bucket/ 目录；GitHub zipball 形如 Main-master/bucket/7zip.json
	hasBucketSubdir := false
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.ToLower(strings.ReplaceAll(f.Name, `\`, "/"))
		if strings.Contains(norm, "/bucket/") || strings.HasPrefix(norm, "bucket/") {
			if strings.HasSuffix(norm, ".json") {
				hasBucketSubdir = true
				break
			}
		}
	}

	var pkgs []CatalogEntry
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.ReplaceAll(f.Name, `\`, "/")
		lower := strings.ToLower(norm)
		if !strings.HasSuffix(lower, ".json") {
			continue
		}
		if hasBucketSubdir {
			if !strings.Contains(lower, "/bucket/") && !strings.HasPrefix(lower, "bucket/") {
				continue
			}
			// 仅取 bucket/ 下一层文件
			idx := strings.LastIndex(lower, "bucket/")
			rest := norm[idx+len("bucket/"):]
			if strings.Contains(rest, "/") {
				continue
			}
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, 2<<20))
		_ = rc.Close()
		if readErr != nil {
			continue
		}
		pkg, err := ParseScoopManifest(raw, path.Base(norm), norm)
		if err != nil {
			continue
		}
		pkgs = append(pkgs, pkg.ToCatalogEntry(true))
	}
	if len(pkgs) == 0 {
		return CatalogIndex{}, fmt.Errorf("ZIP 中未解析到任何有效 Scoop 软件清单")
	}
	slices.SortFunc(pkgs, func(a, b CatalogEntry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	name := strings.TrimSpace(sourceName)
	if name == "" {
		name = "Scoop Bucket"
	}
	return CatalogIndex{
		SchemaVersion: CurrentSchemaVersion,
		ID:            SanitizePackageID(name),
		Name:          name,
		Packages:      pkgs,
	}, nil
}

func collectScoopScripts(compat *CompatReport, prefix string, pre, post, installer, uninstaller json.RawMessage) {
	add := func(phase string, raw json.RawMessage) {
		lines := parseScoopScriptLines(raw)
		if len(lines) == 0 {
			return
		}
		compat.SkippedScripts = append(compat.SkippedScripts, SkippedScript{
			Phase:  prefix + phase,
			Script: strings.Join(lines, "\n"),
		})
	}
	add("pre_install", pre)
	add("post_install", post)
	add("installer", extractScoopInstallerScript(installer))
	add("uninstaller", extractScoopInstallerScript(uninstaller))
}

func extractScoopInstallerScript(raw json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var obj struct {
		Script json.RawMessage `json:"script"`
		File   string          `json:"file"`
		Args   json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	if len(bytes.TrimSpace(obj.Script)) > 0 {
		return obj.Script
	}
	if strings.TrimSpace(obj.File) != "" {
		msg := "installer.file: " + strings.TrimSpace(obj.File)
		if args := parseScoopStringList(obj.Args); len(args) > 0 {
			msg += " " + strings.Join(args, " ")
		}
		b, _ := json.Marshal(msg)
		return b
	}
	return nil
}

func parseScoopScriptLines(raw json.RawMessage) []string {
	lines := parseScoopStringList(raw)
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseScoopStringList(raw json.RawMessage) []string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var single string
	if err := json.Unmarshal(trimmed, &single); err == nil {
		if strings.TrimSpace(single) == "" {
			return nil
		}
		return []string{single}
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err == nil {
		return list
	}
	return nil
}

func parseScoopNestedStringList(raw json.RawMessage) [][]string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var single string
	if err := json.Unmarshal(trimmed, &single); err == nil {
		if strings.TrimSpace(single) == "" {
			return nil
		}
		return [][]string{{single}}
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil
	}
	out := make([][]string, 0, len(items))
	for _, it := range items {
		var s string
		if err := json.Unmarshal(it, &s); err == nil {
			if strings.TrimSpace(s) != "" {
				out = append(out, []string{s})
			}
			continue
		}
		var arr []string
		if err := json.Unmarshal(it, &arr); err == nil && len(arr) > 0 {
			out = append(out, arr)
		}
	}
	return out
}

func parseScoopLicense(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var single string
	if err := json.Unmarshal(trimmed, &single); err == nil {
		return strings.TrimSpace(single)
	}
	var obj struct {
		Identifier string `json:"identifier"`
	}
	if err := json.Unmarshal(trimmed, &obj); err == nil {
		return strings.TrimSpace(obj.Identifier)
	}
	return ""
}

func normalizeScoopHash(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, ":") {
		parts := strings.SplitN(s, ":", 2)
		return strings.ToLower(strings.TrimSpace(parts[0])) + ":" + strings.ToLower(strings.TrimSpace(parts[1]))
	}
	return "sha256:" + strings.ToLower(s)
}
