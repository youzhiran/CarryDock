package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// ParseSPSManifest 解析 SyMenu Standard for Portable Software (.sps) XML 文件并转换为 CarryDock 原生 PackageManifest。
// 兼容社区各版本 SPS XML 字段命名差异（大小写及驼峰变体），自动丢弃内嵌 Base64 图标。
func ParseSPSManifest(data []byte, fallbackName, originRef string) (PackageManifest, error) {
	utf8Data := decodeXMLToUTF8(data)
	trimmed := bytes.TrimSpace(utf8Data)
	if len(trimmed) == 0 {
		return PackageManifest{}, fmt.Errorf("SPS 清单内容为空")
	}

	fields, err := extractSPSXMLFields(trimmed)
	if err != nil {
		return PackageManifest{}, fmt.Errorf("解析 SPS XML 失败: %w", err)
	}

	name := firstNonEmpty(fields, "name", "title", "programname", "appname", "softname")
	if name == "" {
		base := strings.TrimSpace(fallbackName)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if name == "" {
		return PackageManifest{}, fmt.Errorf("SPS 清单缺少软件名称与有效字段")
	}

	downloadURL := firstNonEmpty(fields, "downloadurl", "url", "downloadlink", "link", "download")
	if downloadURL == "" {
		return PackageManifest{}, fmt.Errorf("SPS 清单 %q 缺少 DownloadUrl 字段", name)
	}

	guid := firstNonEmpty(fields, "guid", "id", "programid")
	pkgID := SanitizePackageID(name)
	if pkgID == "package" && guid != "" {
		pkgID = SanitizePackageID(guid)
	}

	version := firstNonEmpty(fields, "version", "programversion", "release")
	desc := firstNonEmpty(fields, "description", "summary", "info", "notes")
	homepage := firstNonEmpty(fields, "homepage", "website", "web", "urlsite", "site")
	license := firstNonEmpty(fields, "license", "licence")
	category := firstNonEmpty(fields, "category", "group", "section")
	packerRaw := firstNonEmpty(fields, "packerformat", "packer", "archiveformat", "format", "extractiontype")
	subFolder := firstNonEmpty(fields, "subfolder", "extractdir", "basedir")
	hashRaw := firstNonEmpty(fields, "sha256", "hash", "checksum", "md5")

	compat := &CompatReport{
		OriginFormat: SourceKindSPS,
		OriginRef:    originRef,
		Status:       CompatStatusFull,
	}

	packer, unsupported := mapSPSPacker(packerRaw, downloadURL)
	if unsupported != "" {
		compat.Status = CompatStatusUnsupported
		compat.Warnings = append(compat.Warnings, unsupported)
	}

	// 解析 MainExeNames（常见格式："DisplayName|bin\Foo.exe" 或每行/分号分隔相对路径）
	var mainExe string
	var bins []string
	var presets []LaunchPresetSpec
	rawMains := collectFieldValues(fields, "mainexenames", "mainexe", "executable", "exename", "exepath")
	for _, block := range rawMains {
		for _, token := range splitSPSMultiValue(block) {
			label, relPath := parseSPSExeToken(token)
			clean, ok := cleanRelativeManifestPath(relPath)
			if !ok {
				continue
			}
			if !slices.Contains(bins, clean) {
				bins = append(bins, clean)
			}
			if mainExe == "" {
				mainExe = clean
			} else if label != "" {
				presets = append(presets, LaunchPresetSpec{
					Name:       label,
					Executable: clean,
				})
			}
		}
	}

	// 解析 UpdateNoCopyFiles → PersistRule（核心更新保护白名单）
	var persistRules []PersistRule
	seenPersist := make(map[string]struct{})
	for _, block := range collectFieldValues(fields, "updatenocopyfiles", "nocopyfiles", "preservefiles", "persist") {
		for _, token := range splitSPSMultiValue(block) {
			isDirHint := strings.HasSuffix(token, "/") || strings.HasSuffix(token, `\`)
			clean, ok := cleanRelativeManifestPath(token)
			if !ok {
				continue
			}
			key := strings.ToLower(clean)
			if _, dup := seenPersist[key]; dup {
				continue
			}
			seenPersist[key] = struct{}{}
			typ := "auto"
			if isDirHint {
				typ = "dir"
			}
			persistRules = append(persistRules, PersistRule{
				Path:     clean,
				Type:     typ,
				Optional: true,
			})
		}
	}

	// 解析 FirstInstallCreateFiles → FirstInstallRule（首次安装自动建目录/占位文件）
	var firstInstallRules []FirstInstallRule
	seenFirst := make(map[string]struct{})
	for _, block := range collectFieldValues(fields, "firstinstallcreatefiles", "createfiles", "firstinstall") {
		for _, token := range splitSPSMultiValue(block) {
			// 支持 "dir:Data" 或 "Data/" 或 "portable.txt"
			kind := "file"
			rawPath := token
			lowerTok := strings.ToLower(token)
			switch {
			case strings.HasPrefix(lowerTok, "dir:"):
				kind = "dir"
				rawPath = strings.TrimSpace(token[4:])
			case strings.HasPrefix(lowerTok, "folder:"):
				kind = "dir"
				rawPath = strings.TrimSpace(token[7:])
			case strings.HasPrefix(lowerTok, "file:"):
				kind = "file"
				rawPath = strings.TrimSpace(token[5:])
			case strings.HasSuffix(token, "/") || strings.HasSuffix(token, `\`):
				kind = "dir"
			}
			clean, ok := cleanRelativeManifestPath(rawPath)
			if !ok {
				continue
			}
			key := strings.ToLower(clean)
			if _, dup := seenFirst[key]; dup {
				continue
			}
			seenFirst[key] = struct{}{}
			firstInstallRules = append(firstInstallRules, FirstInstallRule{
				Path: clean,
				Kind: kind,
			})
		}
	}

	file := ArtifactFile{
		URL:      downloadURL,
		Filename: InferFilenameFromURL(downloadURL),
		Hash:     normalizeSPSHash(hashRaw),
		Packer:   packer,
	}
	if cleanSub, ok := cleanRelativeManifestPath(subFolder); ok {
		file.ExtractDir = cleanSub
	}

	var categories []string
	if category != "" {
		categories = []string{category}
	}

	pkg := PackageManifest{
		SchemaVersion: CurrentSchemaVersion,
		ID:            pkgID,
		Name:          name,
		Version:       version,
		Summary:       firstLine(desc),
		Description:   desc,
		Homepage:      homepage,
		License:       license,
		Categories:    categories,
		Artifacts: map[string]ArtifactGroup{
			"any": {Files: []ArtifactFile{file}},
		},
		Executables: ExecutablesSpec{
			Main: mainExe,
			Bin:  bins,
		},
		Launch: LaunchSpec{
			Presets: presets,
		},
		Persist:      persistRules,
		FirstInstall: firstInstallRules,
		Compat:       compat,
	}
	return pkg, nil
}

// LoadSPSCatalogFromDir 从本地目录扫描 *.sps XML 清单编译软件库索引。
func LoadSPSCatalogFromDir(dir, sourceName string) (CatalogIndex, error) {
	var pkgs []CatalogEntry
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".sps") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		pkg, err := ParseSPSManifest(raw, d.Name(), p)
		if err != nil {
			return nil
		}
		pkgs = append(pkgs, pkg.ToCatalogEntry(true))
		return nil
	})
	if err != nil {
		return CatalogIndex{}, err
	}
	if len(pkgs) == 0 {
		return CatalogIndex{}, fmt.Errorf("目录中未找到有效的 .sps 文件")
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

// LoadSPSCatalogFromZip 流式解析 SyMenuSuite 缓存 .zip 中的全部 *.sps 文件。
func LoadSPSCatalogFromZip(zipPath, sourceName string) (CatalogIndex, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return CatalogIndex{}, fmt.Errorf("打开 SPS 压缩包失败: %w", err)
	}
	defer zr.Close()

	var pkgs []CatalogEntry
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(f.Name), ".sps") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, 4<<20))
		_ = rc.Close()
		if readErr != nil {
			continue
		}
		pkg, err := ParseSPSManifest(raw, path.Base(strings.ReplaceAll(f.Name, `\`, "/")), f.Name)
		if err != nil {
			continue
		}
		pkgs = append(pkgs, pkg.ToCatalogEntry(true))
	}
	if len(pkgs) == 0 {
		return CatalogIndex{}, fmt.Errorf("ZIP 中未解析到任何有效 .sps 软件清单")
	}
	slices.SortFunc(pkgs, func(a, b CatalogEntry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	name := strings.TrimSpace(sourceName)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(zipPath), filepath.Ext(zipPath))
	}
	return CatalogIndex{
		SchemaVersion: CurrentSchemaVersion,
		ID:            SanitizePackageID(name),
		Name:          name,
		Packages:      pkgs,
	}, nil
}

// extractSPSXMLFields 通用流式提取 SPS XML 中所有叶子元素与常见属性（按归一化小写键聚合），
// 自动跳过大体积 Base64 图标节点以节省内存。
func extractSPSXMLFields(data []byte) (map[string][]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(strings.TrimSpace(charset)) {
		case "iso-8859-1", "latin1", "windows-1252", "cp1252":
			return charmap.Windows1252.NewDecoder().Reader(input), nil
		default:
			return input, nil
		}
	}

	fields := make(map[string][]string)
	var stack []string
	var textBuf strings.Builder
	skipDepth := 0

	appendField := func(rawKey, val string) {
		v := strings.TrimSpace(val)
		if v == "" {
			return
		}
		k := normalizeXMLKey(rawKey)
		if k == "" || k == "icon" || k == "iconbase64" || k == "imagedata" {
			return
		}
		fields[k] = append(fields[k], v)
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			k := normalizeXMLKey(t.Name.Local)
			if skipDepth > 0 || k == "icon" || k == "iconbase64" || k == "imagedata" {
				skipDepth++
				continue
			}
			for _, attr := range t.Attr {
				appendField(attr.Name.Local, attr.Value)
			}
			stack = append(stack, k)
			textBuf.Reset()
		case xml.CharData:
			if skipDepth == 0 && len(stack) > 0 {
				textBuf.Write(t)
			}
		case xml.EndElement:
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			if len(stack) > 0 {
				cur := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if val := strings.TrimSpace(textBuf.String()); val != "" {
					// 支持嵌套 <MainExeNames><Item>...</Item></MainExeNames> 归属到父键
					if len(stack) > 0 && (cur == "item" || cur == "file" || cur == "entry" || cur == "exe" || cur == "string" || cur == "value") {
						appendField(stack[len(stack)-1], val)
					} else {
						appendField(cur, val)
					}
				}
				textBuf.Reset()
			}
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("XML 中未包含任何有效元素")
	}
	return fields, nil
}

func decodeXMLToUTF8(raw []byte) []byte {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		if out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(raw); err == nil {
			return out
		}
	}
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		if out, err := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(raw); err == nil {
			return out
		}
	}
	return bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
}

func normalizeXMLKey(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteByte(ch)
		} else if ch >= 'A' && ch <= 'Z' {
			b.WriteByte(ch + ('a' - 'A'))
		}
	}
	return b.String()
}

func firstNonEmpty(fields map[string][]string, keys ...string) string {
	for _, k := range keys {
		for _, v := range fields[k] {
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		}
	}
	return ""
}

func collectFieldValues(fields map[string][]string, keys ...string) []string {
	var out []string
	for _, k := range keys {
		out = append(out, fields[k]...)
	}
	return out
}

func splitSPSMultiValue(raw string) []string {
	replaced := strings.ReplaceAll(raw, "\r\n", "\n")
	replaced = strings.ReplaceAll(replaced, "\r", "\n")
	lines := strings.Split(replaced, "\n")
	var out []string
	for _, line := range lines {
		for _, part := range strings.Split(line, ";") {
			if t := strings.TrimSpace(part); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func parseSPSExeToken(token string) (label, relPath string) {
	// 兼容 "显示名|bin\foo.exe" 或 "bin\foo.exe|显示名" 或纯路径 "bin\foo.exe"
	if strings.Contains(token, "|") {
		parts := strings.SplitN(token, "|", 2)
		left := strings.TrimSpace(parts[0])
		right := strings.TrimSpace(parts[1])
		if looksLikeExePath(right) {
			return left, right
		}
		if looksLikeExePath(left) {
			return right, left
		}
		return left, right
	}
	return "", strings.TrimSpace(token)
}

func looksLikeExePath(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	return strings.HasSuffix(lower, ".exe") ||
		strings.HasSuffix(lower, ".bat") ||
		strings.HasSuffix(lower, ".cmd") ||
		strings.HasSuffix(lower, ".com") ||
		strings.ContainsAny(lower, `/\`)
}

func mapSPSPacker(packerRaw, downloadURL string) (packer string, unsupportedMsg string) {
	norm := strings.ToLower(strings.TrimSpace(packerRaw))
	switch {
	case norm == "" || norm == "auto":
		fn := strings.ToLower(InferFilenameFromURL(downloadURL))
		if strings.HasSuffix(fn, ".msi") {
			return "auto", "该 SPS 条目下载链接为 MSI 安装包，暂不支持直接便携解包"
		}
		return "auto", ""
	case strings.Contains(norm, "inno"):
		return "auto", fmt.Sprintf("该 SPS 条目使用 %s 安装器格式，暂不支持直接便携解包", packerRaw)
	case strings.Contains(norm, "msi"):
		return "auto", fmt.Sprintf("该 SPS 条目使用 %s 安装器格式，暂不支持直接便携解包", packerRaw)
	case strings.Contains(norm, "zip"):
		return "zip", ""
	case strings.Contains(norm, "7z") && strings.Contains(norm, "sfx"):
		return "sfx", ""
	case strings.Contains(norm, "sfx") || strings.Contains(norm, "nsis"):
		return "sfx", ""
	case strings.Contains(norm, "7z"):
		return "7z", ""
	case strings.Contains(norm, "rar"):
		return "rar", ""
	case strings.Contains(norm, "tar.gz") || strings.Contains(norm, "tgz"):
		return "tar.gz", ""
	case strings.Contains(norm, "tar.bz2"):
		return "tar.bz2", ""
	case strings.Contains(norm, "tar.xz"):
		return "tar.xz", ""
	case strings.Contains(norm, "copy") || strings.Contains(norm, "none") || strings.Contains(norm, "exe") || strings.Contains(norm, "single"):
		return "exe", ""
	default:
		return "auto", ""
	}
}

func normalizeSPSHash(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, ":") {
		parts := strings.SplitN(s, ":", 2)
		return strings.ToLower(strings.TrimSpace(parts[0])) + ":" + strings.ToLower(strings.TrimSpace(parts[1]))
	}
	switch len(s) {
	case 32:
		return "md5:" + strings.ToLower(s)
	case 40:
		return "sha1:" + strings.ToLower(s)
	case 64:
		return "sha256:" + strings.ToLower(s)
	case 128:
		return "sha512:" + strings.ToLower(s)
	default:
		return "sha256:" + strings.ToLower(s)
	}
}

func firstLine(s string) string {
	t := strings.TrimSpace(s)
	if idx := strings.IndexAny(t, "\r\n"); idx >= 0 {
		return strings.TrimSpace(t[:idx])
	}
	return t
}
