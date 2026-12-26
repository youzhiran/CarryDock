package catalog

import (
	"fmt"
	"net/url"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	// CurrentSchemaVersion 是当前 CarryDock 原生软件库与单软件包清单支持的规范主版本号。
	CurrentSchemaVersion = 1

	SourceKindNative = "native"
	SourceKindScoop  = "scoop"
	SourceKindSPS    = "sps"

	CompatStatusFull        = "full"
	CompatStatusPartial     = "partial"
	CompatStatusUnsupported = "unsupported"
)

// PackageManifest 表示 CarryDock 原生单软件包清单（*.cdpkg.json）的完整内存与序列化结构。
type PackageManifest struct {
	Schema        string                   `json:"$schema,omitempty"`
	SchemaVersion int                      `json:"schemaVersion"`
	ID            string                   `json:"id"`
	Name          string                   `json:"name"`
	Version       string                   `json:"version,omitempty"`
	Summary       string                   `json:"summary,omitempty"`
	Description   string                   `json:"description,omitempty"`
	Homepage      string                   `json:"homepage,omitempty"`
	License       string                   `json:"license,omitempty"`
	Categories    []string                 `json:"categories,omitempty"`
	Tags          []string                 `json:"tags,omitempty"`
	Notes         string                   `json:"notes,omitempty"`
	Artifacts     map[string]ArtifactGroup `json:"artifacts"`
	Executables   ExecutablesSpec          `json:"executables,omitempty"`
	Launch        LaunchSpec               `json:"launch,omitempty"`
	Persist       []PersistRule            `json:"persist,omitempty"`
	FirstInstall  []FirstInstallRule       `json:"firstInstall,omitempty"`
	Update        *UpdateSpec              `json:"update,omitempty"`

	// Compat 仅用于运行时与转换诊断展示，导出原生 .cdpkg.json 时默认不污染标准规范字段（按需清除）。
	Compat *CompatReport `json:"compat,omitempty"`

	// 以下为运行时更新探测结果字段（不持久化到清单 JSON）。
	LatestReleaseNotes string `json:"-"`
	LatestReleaseURL   string `json:"-"`
}

// ArtifactGroup 描述单一目标架构（amd64/386/arm64/any）对应的下载构建物集合及可选架构级启动覆盖。
type ArtifactGroup struct {
	Files       []ArtifactFile     `json:"files"`
	Main        string             `json:"main,omitempty"`
	Bin         []string           `json:"bin,omitempty"`
	LaunchArgs  string             `json:"launchArgs,omitempty"`
	LaunchEnv   map[string]string  `json:"launchEnv,omitempty"`
	PathEntries []string           `json:"pathEntries,omitempty"`
	Presets     []LaunchPresetSpec `json:"presets,omitempty"`
}

// ArtifactFile 描述单个远程/本地可下载文件及其解包规则。
type ArtifactFile struct {
	URL        string `json:"url"`
	Filename   string `json:"filename,omitempty"`
	Hash       string `json:"hash,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Packer     string `json:"packer,omitempty"`
	ExtractDir string `json:"extractDir,omitempty"`
	ExtractTo  string `json:"extractTo,omitempty"`
	Flatten    *bool  `json:"flatten,omitempty"`
}

// ExecutablesSpec 声明软件包的主程序与附属可执行文件相对路径。
type ExecutablesSpec struct {
	Main string   `json:"main,omitempty"`
	Bin  []string `json:"bin,omitempty"`
}

// LaunchSpec 声明 CarryDock 专属的启动参数、环境变量、快捷预设、PATH 注册与便携数据隔离。
type LaunchSpec struct {
	Args         string             `json:"args,omitempty"`
	Env          map[string]string  `json:"env,omitempty"`
	Presets      []LaunchPresetSpec `json:"presets,omitempty"`
	PathEntries  []string           `json:"pathEntries,omitempty"`
	PortableData *PortableDataSpec  `json:"portableData,omitempty"`
}

// LaunchPresetSpec 描述清单中声明的快捷启动预设。
type LaunchPresetSpec struct {
	Name       string `json:"name"`
	Args       string `json:"args,omitempty"`
	Executable string `json:"executable,omitempty"`
}

// PortableDataSpec 描述清单建议的 CarryDock 环境变量数据隔离配置。
type PortableDataSpec struct {
	Enabled bool   `json:"enabled"`
	Dir     string `json:"dir,omitempty"`
}

// PersistRule 描述覆盖升级期间应保护的相对文件或目录路径。
type PersistRule struct {
	Path     string `json:"path"`
	Type     string `json:"type,omitempty"` // "", "auto", "file", "dir"
	Optional bool   `json:"optional,omitempty"`
}

// FirstInstallRule 描述首次安装时若目标不存在则自动创建的空目录或占位文件。
type FirstInstallRule struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"` // "dir" 或 "file"
	Content string `json:"content,omitempty"`
}

// UpdateSpec 为无集中索引维护的独立单软件清单预留的更新探测规则。
type UpdateSpec struct {
	GitHubRelease     string `json:"githubRelease,omitempty"`
	AssetPattern      string `json:"assetPattern,omitempty"`
	IncludePrerelease bool   `json:"includePrerelease,omitempty"`
}

// SkippedScript 记录在外部清单（如 Scoop）中被安全拦截而未执行的脚本片段。
type SkippedScript struct {
	Phase  string `json:"phase"`
	Script string `json:"script"`
}

// CompatReport 描述从 Scoop / SPS 等外部生态转换而来时的兼容性与安全提示。
type CompatReport struct {
	OriginFormat   string          `json:"originFormat,omitempty"` // "native", "scoop", "sps"
	OriginRef      string          `json:"originRef,omitempty"`
	Status         string          `json:"status,omitempty"` // "full", "partial", "unsupported"
	Warnings       []string        `json:"warnings,omitempty"`
	SkippedScripts []SkippedScript `json:"skippedScripts,omitempty"`
}

// CatalogIndex 表示软件库汇总索引（catalog.json）。
type CatalogIndex struct {
	Schema        string         `json:"$schema,omitempty"`
	SchemaVersion int            `json:"schemaVersion"`
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Description   string         `json:"description,omitempty"`
	Homepage      string         `json:"homepage,omitempty"`
	UpdatedAt     string         `json:"updatedAt,omitempty"`
	Packages      []CatalogEntry `json:"packages"`
}

// CatalogEntry 表示软件库索引中的单条软件摘要；既可引用独立 manifest，也可直接内联完整 PackageManifest。
type CatalogEntry struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Version       string           `json:"version,omitempty"`
	Summary       string           `json:"summary,omitempty"`
	Homepage      string           `json:"homepage,omitempty"`
	License       string           `json:"license,omitempty"`
	Categories    []string         `json:"categories,omitempty"`
	Tags          []string         `json:"tags,omitempty"`
	Architectures []string         `json:"architectures,omitempty"`
	Size          int64            `json:"size,omitempty"`
	Manifest      string           `json:"manifest,omitempty"`
	Package       *PackageManifest `json:"package,omitempty"`
	CompatStatus  string           `json:"compatStatus,omitempty"`
}

// SourceConfig 表示一个已配置的软件库源（原生源 / Scoop Bucket / 本地 SPS 包）。
type SourceConfig struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`     // "native", "scoop", "sps"
	Location     string `json:"location"` // HTTPS URL、GitHub owner/repo 或本地文件/目录路径
	Branch       string `json:"branch,omitempty"`
	Enabled      bool   `json:"enabled"`
	Preset       bool   `json:"preset,omitempty"`
	LastSyncedAt string `json:"lastSyncedAt,omitempty"`
	LastError    string `json:"lastError,omitempty"`
	PackageCount int    `json:"packageCount,omitempty"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
}

// SyncProgress 用于向 UI 层汇报软件库源同步过程中的下载与缓存命中状态。
type SyncProgress struct {
	SourceID        string
	SourceName      string
	BytesDownloaded int64
	BytesTotal      int64
	NotModified     bool
}

// CachedCatalog 是编译到本地 data/catalogs/cache/<sourceID>.json 的统一离线索引。
type CachedCatalog struct {
	SourceID    string         `json:"sourceId"`
	SourceName  string         `json:"sourceName"`
	SourceKind  string         `json:"sourceKind"`
	BaseRef     string         `json:"baseRef,omitempty"` // 原始 catalog.json 的目录或基准 URL，用于解析相对 manifest 路径
	SyncedAt    time.Time      `json:"syncedAt"`
	Description string         `json:"description,omitempty"`
	Homepage    string         `json:"homepage,omitempty"`
	Packages    []CatalogEntry `json:"packages"`
}

// HostArch 返回当前运行平台对应的 CarryDock 标准架构键。
func HostArch() string {
	switch runtime.GOARCH {
	case "amd64", "386", "arm64":
		return runtime.GOARCH
	default:
		return "amd64"
	}
}

// ResolveArtifact 按目标架构优先级从清单中选出最匹配的下载构建物组。
// 优先级：指定架构 → amd64（若请求 arm64）→ 386 → any → 任一可用架构。
func (p *PackageManifest) ResolveArtifact(targetArch string) (string, ArtifactGroup, bool) {
	if p == nil || len(p.Artifacts) == 0 {
		return "", ArtifactGroup{}, false
	}
	arch := strings.ToLower(strings.TrimSpace(targetArch))
	if arch == "" {
		arch = HostArch()
	}

	candidates := []string{arch}
	switch arch {
	case "arm64":
		candidates = append(candidates, "amd64", "386", "any")
	case "amd64":
		candidates = append(candidates, "386", "any")
	case "386":
		candidates = append(candidates, "any")
	default:
		candidates = append(candidates, "amd64", "386", "any")
	}

	for _, cand := range candidates {
		if grp, ok := p.Artifacts[cand]; ok && len(grp.Files) > 0 {
			return cand, grp, true
		}
	}
	// 兜底：按确定性顺序取第一个非空架构
	keys := make([]string, 0, len(p.Artifacts))
	for k := range p.Artifacts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if len(p.Artifacts[k].Files) > 0 {
			return k, p.Artifacts[k], true
		}
	}
	return "", ArtifactGroup{}, false
}

// AvailableArchitectures 返回清单包含的所有非空架构名称（有序）。
func (p *PackageManifest) AvailableArchitectures() []string {
	if p == nil || len(p.Artifacts) == 0 {
		return nil
	}
	out := make([]string, 0, len(p.Artifacts))
	for k, grp := range p.Artifacts {
		if len(grp.Files) > 0 {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// HasAllHashes 判断给定架构的所有构建物是否均声明了完整性哈希。
func (p *PackageManifest) HasAllHashes(targetArch string) bool {
	_, grp, ok := p.ResolveArtifact(targetArch)
	if !ok || len(grp.Files) == 0 {
		return false
	}
	for _, f := range grp.Files {
		if strings.TrimSpace(f.Hash) == "" {
			return false
		}
	}
	return true
}

// HasPlainHTTPURL 判断给定架构中是否存在未加密的 http:// 下载链接。
func (p *PackageManifest) HasPlainHTTPURL(targetArch string) bool {
	_, grp, ok := p.ResolveArtifact(targetArch)
	if !ok {
		return false
	}
	for _, f := range grp.Files {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(f.URL)), "http://") {
			return true
		}
	}
	return false
}

// EffectiveCompatStatus 返回清单的兼容状态（未显式设置时默认视为 full）。
func (p *PackageManifest) EffectiveCompatStatus() string {
	if p == nil || p.Compat == nil || strings.TrimSpace(p.Compat.Status) == "" {
		return CompatStatusFull
	}
	return p.Compat.Status
}

// PersistPathStrings 提取清单中声明的所有持久化相对路径字符串。
func (p *PackageManifest) PersistPathStrings() []string {
	if p == nil || len(p.Persist) == 0 {
		return nil
	}
	out := make([]string, 0, len(p.Persist))
	for _, rule := range p.Persist {
		if s := strings.TrimSpace(rule.Path); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// EstimateSize 返回指定目标架构下清单声明的下载文件总字节数；若均未声明则返回 0。
func (p *PackageManifest) EstimateSize(targetArch string) int64 {
	_, grp, ok := p.ResolveArtifact(targetArch)
	if !ok || len(grp.Files) == 0 {
		return 0
	}
	var total int64
	for _, f := range grp.Files {
		if f.Size > 0 {
			total += f.Size
		}
	}
	return total
}

// ToCatalogEntry 将完整 PackageManifest 转换为带内联清单的索引摘要项。
func (p PackageManifest) ToCatalogEntry(inline bool) CatalogEntry {
	summary := strings.TrimSpace(p.Summary)
	if summary == "" {
		summary = strings.TrimSpace(p.Description)
		if idx := strings.IndexAny(summary, "\r\n"); idx > 0 {
			summary = strings.TrimSpace(summary[:idx])
		}
	}
	entry := CatalogEntry{
		ID:            p.ID,
		Name:          p.Name,
		Version:       p.Version,
		Summary:       summary,
		Homepage:      p.Homepage,
		License:       p.License,
		Categories:    slices.Clone(p.Categories),
		Tags:          slices.Clone(p.Tags),
		Architectures: p.AvailableArchitectures(),
		Size:          p.EstimateSize(""),
		CompatStatus:  p.EffectiveCompatStatus(),
	}
	if inline {
		cp := p
		entry.Package = &cp
	}
	return entry
}

// SanitizePackageID 将任意名称规范化为合法的 CarryDock 包 ID（小写字母/数字/._-）。
func SanitizePackageID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "package"
	}
	var b strings.Builder
	b.Grow(len(s))
	lastDash := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		isAllowed := isAlphaNum || ch == '.' || ch == '_' || ch == '-'
		if isAllowed {
			if b.Len() == 0 && !isAlphaNum {
				continue
			}
			b.WriteByte(ch)
			lastDash = ch == '-'
		} else if b.Len() > 0 && !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	res := strings.TrimRight(b.String(), "-_.")
	if len(res) > 64 {
		res = strings.TrimRight(res[:64], "-_.")
	}
	if res == "" {
		return "package"
	}
	return res
}

// InferFilenameFromURL 从下载 URL（含 Scoop #/renamed.ext 片段）中推断安全文件名。
func InferFilenameFromURL(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	// Scoop 约定：https://example.com/download?id=1#/app.zip 表示将下载文件重命名为 app.zip
	if frag := strings.TrimSpace(u.Fragment); strings.HasPrefix(frag, "/") {
		base := path.Base(strings.TrimPrefix(frag, "/"))
		if base != "" && base != "." && base != "/" {
			return base
		}
	}
	base := path.Base(u.Path)
	if base == "" || base == "." || base == "/" {
		return ""
	}
	if unescaped, err := url.PathUnescape(base); err == nil && strings.TrimSpace(unescaped) != "" {
		base = unescaped
	}
	return base
}

// StripURLFragment 移除 Scoop 风格 #/... 片段，返回可用于 HTTP 请求的干净 URL。
func StripURLFragment(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx])
	}
	return trimmed
}

// ValidatePackageID 校验 ID 是否符合规范（小写字母/数字开头，长度 1..64）。
func ValidatePackageID(id string) error {
	if len(id) == 0 || len(id) > 64 {
		return fmt.Errorf("软件包 ID 长度无效: %q", id)
	}
	for i := 0; i < len(id); i++ {
		ch := id[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		if i == 0 && !isAlphaNum {
			return fmt.Errorf("软件包 ID 必须以小写字母或数字开头: %q", id)
		}
		if !isAlphaNum && ch != '.' && ch != '_' && ch != '-' {
			return fmt.Errorf("软件包 ID 包含非法字符: %q", id)
		}
	}
	return nil
}
