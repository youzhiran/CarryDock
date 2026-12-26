package updater

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/settings"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo/netproxy"
)

const (
	defaultGitHubReleaseURL = "https://api.github.com/repos/youzhiran/CarryDock/releases/latest"
	defaultReleasesPerPage  = 20
	maxReleasesPerPage      = 100
)

// ReleaseInfo 描述远程发行版信息。
type ReleaseInfo struct {
	Version         string
	Name            string
	Changelog       string
	PublishedAt     string
	HTMLURL         string
	DownloadURL     string
	AssetName       string
	ChecksumURL     string
	ChecksumName    string
	Prerelease      bool
	IncludedUpdates []ReleaseInfo // 跨版本更新时包含的各待更新版本详情（按版本从新到旧排列）
}

// CheckOptions 控制更新检查策略。
type CheckOptions struct {
	ForceReinstall    bool
	IncludePrerelease bool
}

// UpdateCheckResult 描述一次更新检查的完整结果，包含最新版本、跨越的待更新版本列表及近期发行版列表。
type UpdateCheckResult struct {
	HasUpdate bool
	Latest    *ReleaseInfo
	Pending   []ReleaseInfo
	Releases  []ReleaseInfo
}

// Service 负责 GitHub Release 版本检查、更新包下载（支持取消与系统代理）及安全替换安装。
type Service struct {
	client   *http.Client
	repoURL  string
	mirrorFn func() string
}

// SetGitHubMirrorFunc 注入动态获取 GitHub 下载镜像前缀的回调（自更新下载时复用软件库镜像配置）。
func (s *Service) SetGitHubMirrorFunc(fn func() string) {
	if s == nil {
		return
	}
	s.mirrorFn = fn
}

// NewService 创建一个自动跟随系统代理的更新服务实例。
func NewService() *Service {
	return NewServiceWithEndpoint(defaultGitHubReleaseURL, nil)
}

// NewServiceWithEndpoint 创建指定发布源 URL 与 HTTP 客户端的更新服务实例。
// 当 repoURL 为空时使用默认 GitHub Releases 地址；当 client 为 nil 时使用跟随系统代理的默认客户端。
func NewServiceWithEndpoint(repoURL string, client *http.Client) *Service {
	if strings.TrimSpace(repoURL) == "" {
		repoURL = defaultGitHubReleaseURL
	}
	if client == nil {
		client = &http.Client{
			Transport: netproxy.Transport(),
			Timeout:   30 * time.Second,
		}
	}
	return &Service{
		client:  client,
		repoURL: repoURL,
	}
}

// CheckForUpdate 仅发起一次网络请求获取远程版本并与当前版本比对。
// 命中跨版本更新时会在返回的 ReleaseInfo.IncludedUpdates 中附带所有待更新版本详情。
func (s *Service) CheckForUpdate(ctx context.Context, forceReinstall bool) (hasUpdate bool, info *ReleaseInfo, err error) {
	res, err := s.CheckForUpdateDetail(ctx, forceReinstall)
	if err != nil {
		return false, nil, err
	}
	return res.HasUpdate, res.Latest, nil
}

// CheckForUpdateDetail 一次性拉取近期正式发行版列表，返回最新版本、跨版本待更新日志以及完整近期版本列表。
func (s *Service) CheckForUpdateDetail(ctx context.Context, forceReinstall bool) (*UpdateCheckResult, error) {
	return s.CheckForUpdateWithOptions(ctx, CheckOptions{
		ForceReinstall: forceReinstall,
	})
}

// CheckForUpdateWithOptions 按指定选项一次性拉取近期发行版列表，支持可选包含测试版（预发布版）。
func (s *Service) CheckForUpdateWithOptions(ctx context.Context, opts CheckOptions) (*UpdateCheckResult, error) {
	curVer := version.FullVersion()
	logger.Info("开始检查应用更新: 当前版本=%s (强制重装=%v, 包含测试版=%v)", curVer, opts.ForceReinstall, opts.IncludePrerelease)

	releases, err := s.FetchReleasesWithPrerelease(ctx, defaultReleasesPerPage, opts.IncludePrerelease)
	if err != nil {
		logger.Warn("检查应用更新失败: %v", err)
		return nil, err
	}
	if len(releases) == 0 {
		err = fmt.Errorf("未找到可用的 GitHub Release 版本")
		logger.Warn("检查应用更新失败: %v", err)
		return nil, err
	}

	latest := pickLatestRelease(releases)
	if latest.DownloadURL == "" {
		err = fmt.Errorf("GitHub Release (%s) 中未找到 Windows 更新包", latest.Version)
		logger.Warn("检查应用更新失败: %v", err)
		return nil, err
	}

	pending := FilterNewerReleases(curVer, releases)
	latestIsNewer := IsNewerVersion(curVer, latest.Version)
	if latestIsNewer && len(pending) == 0 {
		pending = []ReleaseInfo{stripIncludedUpdates(latest)}
	}

	latestCopy := stripIncludedUpdates(latest)
	if len(pending) > 0 {
		latestCopy.IncludedUpdates = cloneReleaseSlice(pending)
	}

	hasUpdate := opts.ForceReinstall || latestIsNewer
	if opts.ForceReinstall {
		logger.Info("准备重新安装最新版本: %s (%s, 预发布=%v)", latestCopy.Version, latestCopy.AssetName, latestCopy.Prerelease)
	} else {
		logger.Info("检查应用更新完成: 远程版本=%s (预发布=%v), 是否有更新=%v, 跨越版本数=%d", latestCopy.Version, latestCopy.Prerelease, hasUpdate, len(pending))
	}

	return &UpdateCheckResult{
		HasUpdate: hasUpdate,
		Latest:    &latestCopy,
		Pending:   pending,
		Releases:  releases,
	}, nil
}

// FetchLatestRelease 获取最新发行版元数据与更新日志（不强制要求包含 Windows 安装包附件）。
func (s *Service) FetchLatestRelease(ctx context.Context) (*ReleaseInfo, error) {
	return s.fetchReleaseFromURL(ctx, s.repoURL, false)
}

// FetchReleases 一次性从 GitHub Releases 列表 API 获取近期多个正式发行版（自动跳过草稿与预发布版本）。
// 若自定义端点仅支持 /releases/latest 单条接口，会在遇到 404 时自动回退。
func (s *Service) FetchReleases(ctx context.Context, limit int) ([]ReleaseInfo, error) {
	return s.FetchReleasesWithPrerelease(ctx, limit, false)
}

// FetchReleasesWithPrerelease 一次性从 GitHub Releases 列表 API 获取近期发行版（始终跳过草稿，按需包含预发布版本）。
// 若自定义端点仅支持 /releases/latest 单条接口，会在遇到 404 时自动回退。
func (s *Service) FetchReleasesWithPrerelease(ctx context.Context, limit int, includePrerelease bool) ([]ReleaseInfo, error) {
	listURL, canFallbackLatest := buildReleasesListURL(s.repoURL, limit)
	releases, statusCode, err := s.fetchReleasesFromURL(ctx, listURL, includePrerelease)
	if err != nil {
		if canFallbackLatest && statusCode == http.StatusNotFound {
			info, fallbackErr := s.fetchReleaseFromURL(ctx, s.repoURL, false)
			if fallbackErr != nil {
				return nil, fallbackErr
			}
			if info == nil || (!includePrerelease && info.Prerelease) {
				return nil, nil
			}
			return []ReleaseInfo{*info}, nil
		}
		return nil, err
	}
	if len(releases) == 0 && canFallbackLatest {
		if info, fallbackErr := s.fetchReleaseFromURL(ctx, s.repoURL, false); fallbackErr == nil && info != nil {
			if includePrerelease || !info.Prerelease {
				return []ReleaseInfo{*info}, nil
			}
		}
	}
	return releases, nil
}

// FetchReleaseByTag 按版本号获取对应 GitHub Release Tag 的发行版信息与更新日志。
func (s *Service) FetchReleaseByTag(ctx context.Context, targetVersion string) (*ReleaseInfo, error) {
	ver := strings.TrimSpace(targetVersion)
	ver = strings.TrimPrefix(ver, "v")
	ver = strings.TrimPrefix(ver, "V")
	if ver == "" {
		return nil, fmt.Errorf("版本号为空")
	}
	candidates := []string{"v" + ver, ver}
	var lastErr error
	for _, tag := range candidates {
		tagURL := buildTagReleaseURL(s.repoURL, tag)
		info, statusCode, err := s.fetchReleaseWithStatus(ctx, tagURL, false)
		if err == nil {
			return info, nil
		}
		lastErr = err
		if statusCode != http.StatusNotFound {
			return nil, err
		}
	}
	return nil, lastErr
}

func buildReleasesListURL(repoURL string, perPage int) (listURL string, canFallbackLatest bool) {
	if perPage <= 0 {
		perPage = defaultReleasesPerPage
	}
	if perPage > maxReleasesPerPage {
		perPage = maxReleasesPerPage
	}
	trimmed := strings.TrimSpace(repoURL)
	u, err := url.Parse(trimmed)
	if err != nil {
		noSlash := strings.TrimRight(trimmed, "/")
		if strings.HasSuffix(noSlash, "/latest") {
			return fmt.Sprintf("%s?per_page=%d", strings.TrimSuffix(noSlash, "/latest"), perPage), true
		}
		return trimmed, false
	}

	cleanPath := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(cleanPath, "/latest") {
		u.Path = strings.TrimSuffix(cleanPath, "/latest")
		q := u.Query()
		q.Set("per_page", strconv.Itoa(perPage))
		u.RawQuery = q.Encode()
		return u.String(), true
	}
	if strings.HasSuffix(cleanPath, "/releases") {
		u.Path = cleanPath
		q := u.Query()
		if q.Get("per_page") == "" {
			q.Set("per_page", strconv.Itoa(perPage))
			u.RawQuery = q.Encode()
		}
		return u.String(), false
	}
	return trimmed, false
}

func buildTagReleaseURL(repoURL, tag string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(repoURL), "/")
	escaped := url.PathEscape(tag)
	if strings.HasSuffix(trimmed, "/latest") {
		return strings.TrimSuffix(trimmed, "/latest") + "/tags/" + escaped
	}
	return trimmed + "/tags/" + escaped
}

type githubReleasePayload struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func releaseInfoFromPayload(rel githubReleasePayload) ReleaseInfo {
	publishedDate := strings.TrimSpace(rel.PublishedAt)
	if parsed, err := time.Parse(time.RFC3339, publishedDate); err == nil {
		publishedDate = parsed.In(time.Local).Format("2006-01-02")
	}
	ver := strings.TrimSpace(rel.TagName)
	if ver == "" {
		ver = strings.TrimSpace(rel.Name)
	}
	info := ReleaseInfo{
		Version:     ver,
		Name:        strings.TrimSpace(rel.Name),
		Changelog:   rel.Body,
		PublishedAt: publishedDate,
		HTMLURL:     strings.TrimSpace(rel.HTMLURL),
		Prerelease:  rel.Prerelease,
	}
	for _, asset := range rel.Assets {
		lower := strings.ToLower(strings.TrimSpace(asset.Name))
		if isChecksumAssetName(lower) {
			continue
		}
		if strings.HasSuffix(lower, ".zip") || strings.Contains(lower, "windows") {
			info.DownloadURL = asset.BrowserDownloadURL
			info.AssetName = asset.Name
			break
		}
	}
	if info.AssetName != "" {
		info.ChecksumURL, info.ChecksumName = pickChecksumAsset(rel.Assets, info.AssetName)
	}
	return info
}

func isChecksumAssetName(lowerName string) bool {
	if lowerName == "" {
		return false
	}
	return strings.HasSuffix(lowerName, ".sha256") ||
		strings.HasSuffix(lowerName, ".sha256sum") ||
		strings.HasSuffix(lowerName, ".sha256sums") ||
		lowerName == "sha256sums" ||
		lowerName == "sha256sums.txt" ||
		lowerName == "checksums.txt" ||
		(strings.Contains(lowerName, "sha256") && strings.HasSuffix(lowerName, ".txt"))
}

func pickChecksumAsset(assets []struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}, assetName string) (checksumURL, checksumName string) {
	lowerTarget := strings.ToLower(strings.TrimSpace(assetName))
	var fallbackURL, fallbackName string
	for _, asset := range assets {
		name := strings.TrimSpace(asset.Name)
		dlURL := strings.TrimSpace(asset.BrowserDownloadURL)
		if name == "" || dlURL == "" {
			continue
		}
		lower := strings.ToLower(name)
		if !isChecksumAssetName(lower) {
			continue
		}
		// 精确伴生校验文件优先（例如 carrydock-v1.0.0.zip.sha256）
		if lower == lowerTarget+".sha256" || lower == lowerTarget+".sha256sum" {
			return dlURL, name
		}
		if fallbackURL == "" {
			fallbackURL = dlURL
			fallbackName = name
		}
	}
	return fallbackURL, fallbackName
}

func parseReleasesJSON(body []byte, includePrerelease bool) ([]ReleaseInfo, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, fmt.Errorf("GitHub Release 响应为空")
	}
	if strings.HasPrefix(trimmed, "[") {
		var payloads []githubReleasePayload
		if err := json.Unmarshal([]byte(trimmed), &payloads); err != nil {
			return nil, fmt.Errorf("解析 GitHub Releases 列表响应失败: %w", err)
		}
		out := make([]ReleaseInfo, 0, len(payloads))
		for _, rel := range payloads {
			if rel.Draft || (!includePrerelease && rel.Prerelease) {
				continue
			}
			info := releaseInfoFromPayload(rel)
			if info.Version == "" {
				continue
			}
			out = append(out, info)
		}
		sortReleasesDescending(out)
		return out, nil
	}

	var single githubReleasePayload
	if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
		return nil, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
	}
	if single.Draft || (!includePrerelease && single.Prerelease) {
		return nil, nil
	}
	info := releaseInfoFromPayload(single)
	if info.Version == "" {
		return nil, nil
	}
	return []ReleaseInfo{info}, nil
}

func stripIncludedUpdates(r ReleaseInfo) ReleaseInfo {
	r.IncludedUpdates = nil
	return r
}

func cloneReleaseSlice(in []ReleaseInfo) []ReleaseInfo {
	if len(in) == 0 {
		return nil
	}
	out := make([]ReleaseInfo, len(in))
	for i, r := range in {
		out[i] = stripIncludedUpdates(r)
	}
	return out
}

func sortReleasesDescending(releases []ReleaseInfo) {
	sort.SliceStable(releases, func(i, j int) bool {
		return CompareVersions(releases[i].Version, releases[j].Version) > 0
	})
}

func pickLatestRelease(releases []ReleaseInfo) ReleaseInfo {
	best := releases[0]
	for _, r := range releases[1:] {
		if CompareVersions(r.Version, best.Version) > 0 {
			best = r
		}
	}
	return best
}

// FilterNewerReleases 从发行版列表中筛选出严格高于 localVer 的版本，去重并按版本号从新到旧排序。
// 例如当前为 0.9.0+100，列表包含 103/102/101/100/99，将返回 [103, 102, 101]。
func FilterNewerReleases(localVer string, releases []ReleaseInfo) []ReleaseInfo {
	if len(releases) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(releases))
	out := make([]ReleaseInfo, 0, len(releases))
	for _, r := range releases {
		ver := strings.TrimSpace(r.Version)
		if ver == "" || !IsNewerVersion(localVer, ver) {
			continue
		}
		key := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(ver, "v"), "V"))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, stripIncludedUpdates(r))
	}
	sortReleasesDescending(out)
	return out
}

func (s *Service) doGitHubGet(ctx context.Context, rawURL string, maxBytes int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("连接 GitHub 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		var errPayload struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &errPayload) == nil && errPayload.Message != "" {
			return nil, resp.StatusCode, fmt.Errorf("GitHub HTTP %d: %s", resp.StatusCode, errPayload.Message)
		}
		return nil, resp.StatusCode, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}

func (s *Service) fetchReleasesFromURL(ctx context.Context, rawURL string, includePrerelease bool) ([]ReleaseInfo, int, error) {
	body, statusCode, err := s.doGitHubGet(ctx, rawURL, 4<<20)
	if err != nil {
		return nil, statusCode, err
	}
	releases, err := parseReleasesJSON(body, includePrerelease)
	if err != nil {
		return nil, statusCode, err
	}
	return releases, statusCode, nil
}

func (s *Service) fetchReleaseFromURL(ctx context.Context, rawURL string, requireAsset bool) (*ReleaseInfo, error) {
	info, _, err := s.fetchReleaseWithStatus(ctx, rawURL, requireAsset)
	return info, err
}

func (s *Service) fetchReleaseWithStatus(ctx context.Context, rawURL string, requireAsset bool) (*ReleaseInfo, int, error) {
	body, statusCode, err := s.doGitHubGet(ctx, rawURL, 2<<20)
	if err != nil {
		return nil, statusCode, err
	}

	var release githubReleasePayload
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, statusCode, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
	}

	info := releaseInfoFromPayload(release)
	if requireAsset && info.DownloadURL == "" {
		return nil, statusCode, fmt.Errorf("GitHub Release (%s) 中未找到 Windows 更新包", release.TagName)
	}
	return &info, statusCode, nil
}

type parsedVersion struct {
	core       []int
	prerelease string
	buildNum   int
	hasBuild   bool
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// parseVersion 解析版本号，兼容标准 SemVer（v0.9.8-beta.1+113）、构建号前置写法（v0.9.8+113-beta.1）以及四段及以上的数字版本号（如 1.4.1.1026）。
func parseVersion(raw string) parsedVersion {
	v := strings.TrimSpace(raw)
	if len(v) > 0 && (v[0] == 'v' || v[0] == 'V') {
		v = v[1:]
	}
	var pv parsedVersion
	coreStr := v
	var buildStr string

	plusIdx := strings.IndexByte(v, '+')
	dashIdx := strings.IndexByte(v, '-')
	switch {
	case plusIdx >= 0 && dashIdx >= 0:
		if dashIdx < plusIdx {
			coreStr = v[:dashIdx]
			pv.prerelease = strings.TrimSpace(v[dashIdx+1 : plusIdx])
			buildStr = strings.TrimSpace(v[plusIdx+1:])
		} else {
			coreStr = v[:plusIdx]
			buildStr = strings.TrimSpace(v[plusIdx+1 : dashIdx])
			pv.prerelease = strings.TrimSpace(v[dashIdx+1:])
		}
	case dashIdx >= 0:
		coreStr = v[:dashIdx]
		pv.prerelease = strings.TrimSpace(v[dashIdx+1:])
	case plusIdx >= 0:
		coreStr = v[:plusIdx]
		buildStr = strings.TrimSpace(v[plusIdx+1:])
	}

	if isAllDigits(buildStr) {
		if n, err := strconv.Atoi(buildStr); err == nil {
			pv.buildNum = n
			pv.hasBuild = true
		}
	}

	parts := strings.Split(coreStr, ".")
	pv.core = make([]int, len(parts))
	for i, part := range parts {
		pv.core[i], _ = strconv.Atoi(strings.TrimSpace(part))
	}
	return pv
}

// CompareVersions 比较两个版本号大小；返回 >0 表示 a > b，<0 表示 a < b，0 表示相等。
// 当双方均携带 +buildNumber 且构建号不同时优先比较构建号；
// 否则按多段数字主版本（支持 SemVer x.y.z、Windows 四段版本 x.y.z.w 等，缺失低位按 0 补齐）与预发布标识（正式版 > 预发布版，如 1.0.0 > 1.0.0-rc.1 > 1.0.0-beta.2 > 1.0.0-beta.1）比较。
func CompareVersions(a, b string) int {
	pa, pb := parseVersion(a), parseVersion(b)
	if pa.hasBuild && pb.hasBuild && pa.buildNum != pb.buildNum {
		if pa.buildNum > pb.buildNum {
			return 1
		}
		return -1
	}
	limit := max(len(pa.core), len(pb.core))
	for i := range limit {
		va, vb := 0, 0
		if i < len(pa.core) {
			va = pa.core[i]
		}
		if i < len(pb.core) {
			vb = pb.core[i]
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	return comparePrerelease(pa.prerelease, pb.prerelease)
}

// IsNewerVersion 比较本地与远程版本号；同时支持 +buildNumber、SemVer (x.y.z) 及预发布版本标识。
func IsNewerVersion(localVer, remoteVer string) bool {
	return CompareVersions(remoteVer, localVer) > 0
}

// IsSameVersion 判断两个版本号是否等价（忽略 v 前缀差异）。
func IsSameVersion(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	return CompareVersions(a, b) == 0
}

func comparePrerelease(a, b string) int {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	limit := min(len(pa), len(pb))
	for i := range limit {
		if c := comparePrereleaseIdent(pa[i], pb[i]); c != 0 {
			return c
		}
	}
	if len(pa) != len(pb) {
		if len(pa) > len(pb) {
			return 1
		}
		return -1
	}
	return 0
}

func comparePrereleaseIdent(a, b string) int {
	la := strings.ToLower(strings.TrimSpace(a))
	lb := strings.ToLower(strings.TrimSpace(b))
	if la == lb {
		return 0
	}
	aNum := isAllDigits(la)
	bNum := isAllDigits(lb)
	switch {
	case aNum && bNum:
		na, _ := strconv.Atoi(la)
		nb, _ := strconv.Atoi(lb)
		if na > nb {
			return 1
		}
		if na < nb {
			return -1
		}
		return 0
	case aNum:
		return -1
	case bNum:
		return 1
	}
	// 对类似 beta2 / beta10 或 rc1 / rc10 的字母数字混合标识进行自然排序比较
	ia, ib := 0, 0
	for ia < len(la) && ib < len(lb) {
		da := la[ia] >= '0' && la[ia] <= '9'
		db := lb[ib] >= '0' && lb[ib] <= '9'
		if da && db {
			ja := ia
			for ja < len(la) && la[ja] >= '0' && la[ja] <= '9' {
				ja++
			}
			jb := ib
			for jb < len(lb) && lb[jb] >= '0' && lb[jb] <= '9' {
				jb++
			}
			na, _ := strconv.Atoi(la[ia:ja])
			nb, _ := strconv.Atoi(lb[ib:jb])
			if na != nb {
				if na > nb {
					return 1
				}
				return -1
			}
			ia, ib = ja, jb
			continue
		}
		if la[ia] != lb[ib] {
			if la[ia] > lb[ib] {
				return 1
			}
			return -1
		}
		ia++
		ib++
	}
	if len(la) > len(lb) {
		return 1
	}
	if len(la) < len(lb) {
		return -1
	}
	return 0
}

// DownloadUpdate 下载更新包到 savePath，通过 ctx 支持随时取消，并实时回调下载进度 [0, 1]。
func (s *Service) DownloadUpdate(ctx context.Context, downloadURL, savePath string, onProgress func(progress float64)) error {
	effectiveURL := downloadURL
	if s.mirrorFn != nil {
		effectiveURL = settings.ApplyGitHubMirror(downloadURL, s.mirrorFn())
	}
	err := s.downloadUpdateFromURL(ctx, effectiveURL, savePath, onProgress)
	if err != nil && effectiveURL != downloadURL && ctx.Err() == nil {
		logger.Warn("镜像下载更新包失败，自动回退直连 (%s -> %s): %v", effectiveURL, downloadURL, err)
		return s.downloadUpdateFromURL(ctx, downloadURL, savePath, onProgress)
	}
	return err
}

func (s *Service) downloadTransport() http.RoundTripper {
	if s != nil && s.client != nil && s.client.Transport != nil {
		return s.client.Transport
	}
	return netproxy.Transport()
}

func (s *Service) downloadUpdateFromURL(ctx context.Context, targetURL, savePath string, onProgress func(progress float64)) error {
	dlClient := &http.Client{
		Transport: s.downloadTransport(),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)

	resp, err := dlClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(savePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	buf := make([]byte, 32*1024)
	var received int64
	total := resp.ContentLength
	for {
		if err := ctx.Err(); err != nil {
			_ = out.Close()
			_ = os.Remove(savePath)
			return err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				_ = out.Close()
				_ = os.Remove(savePath)
				return writeErr
			}
			received += int64(n)
			if total > 0 && onProgress != nil {
				p := float64(received) / float64(total)
				if p > 1 {
					p = 1
				}
				onProgress(p)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = out.Close()
			_ = os.Remove(savePath)
			return readErr
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(savePath)
		return err
	}
	if onProgress != nil {
		onProgress(1)
	}
	return nil
}

// DownloadAndVerifyUpdate 下载更新包并在发行版附带 SHA256 校验文件时执行完整性校验。
// 若校验文件存在但校验失败或下载校验文件失败，会删除已下载文件并返回错误。
func (s *Service) DownloadAndVerifyUpdate(ctx context.Context, info ReleaseInfo, savePath string, onProgress func(progress float64)) error {
	if err := s.DownloadUpdate(ctx, info.DownloadURL, savePath, onProgress); err != nil {
		return err
	}
	if strings.TrimSpace(info.ChecksumURL) == "" {
		logger.Warn("发行版 %s 未附带 SHA256 校验文件，跳过完整性校验", info.Version)
		return nil
	}
	expectedHash, err := s.FetchExpectedSHA256(ctx, info)
	if err != nil {
		_ = os.Remove(savePath)
		return fmt.Errorf("获取更新包 SHA256 校验值失败: %w", err)
	}
	if err := VerifyFileSHA256(savePath, expectedHash); err != nil {
		_ = os.Remove(savePath)
		return fmt.Errorf("更新包完整性校验失败（文件可能已损坏或被篡改）: %w", err)
	}
	logger.Info("更新包 SHA256 完整性校验通过: %s (%s)", info.AssetName, expectedHash)
	return nil
}

// FetchExpectedSHA256 下载并解析发行版校验文件中对应更新包的期望 SHA256 摘要。
func (s *Service) FetchExpectedSHA256(ctx context.Context, info ReleaseInfo) (string, error) {
	checksumURL := strings.TrimSpace(info.ChecksumURL)
	if checksumURL == "" {
		return "", nil
	}
	effectiveURL := checksumURL
	if s.mirrorFn != nil {
		effectiveURL = settings.ApplyGitHubMirror(checksumURL, s.mirrorFn())
	}
	body, err := s.fetchTextLimited(ctx, effectiveURL, 256*1024)
	if err != nil && effectiveURL != checksumURL && ctx.Err() == nil {
		logger.Warn("镜像下载校验文件失败，自动回退直连 (%s -> %s): %v", effectiveURL, checksumURL, err)
		body, err = s.fetchTextLimited(ctx, checksumURL, 256*1024)
	}
	if err != nil {
		return "", err
	}
	return ParseSHA256Checksum(body, info.AssetName)
}

func (s *Service) fetchTextLimited(ctx context.Context, targetURL string, maxBytes int64) (string, error) {
	client := &http.Client{
		Transport: s.downloadTransport(),
		Timeout:   20 * time.Second,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ParseSHA256Checksum 从常见格式（GNU sha256sum、PowerShell Get-FileHash、BSD SHA256、单值文件）中提取目标资产的 SHA256 摘要。
func ParseSHA256Checksum(content, assetName string) (string, error) {
	targetBase := strings.ToLower(filepath.Base(strings.TrimSpace(assetName)))
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")

	var singleBareHash string
	nonEmptyLines := 0

	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\uFEFF"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		nonEmptyLines++

		// BSD 格式: SHA256 (carrydock-v1.0.0.zip) = <64-hex>
		if strings.HasPrefix(strings.ToUpper(line), "SHA256") && strings.Contains(line, "(") && strings.Contains(line, ")=") ||
			(strings.HasPrefix(strings.ToUpper(line), "SHA256") && strings.Contains(line, "(") && strings.Contains(line, ") =")) {
			lParen := strings.Index(line, "(")
			rParen := strings.LastIndex(line, ")")
			eq := strings.LastIndex(line, "=")
			if lParen >= 0 && rParen > lParen && eq > rParen {
				name := strings.TrimSpace(line[lParen+1 : rParen])
				hashCand := strings.TrimSpace(line[eq+1:])
				if isValidSHA256Hex(hashCand) && (targetBase == "" || strings.EqualFold(filepath.Base(name), targetBase)) {
					return strings.ToLower(hashCand), nil
				}
			}
			continue
		}

		fields := strings.Fields(line)
		if len(fields) == 1 {
			if isValidSHA256Hex(fields[0]) {
				singleBareHash = strings.ToLower(fields[0])
			}
			continue
		}
		if len(fields) >= 2 && isValidSHA256Hex(fields[0]) {
			fileToken := strings.TrimSpace(strings.Join(fields[1:], " "))
			fileToken = strings.TrimPrefix(fileToken, "*")
			fileToken = strings.TrimPrefix(fileToken, "./")
			fileToken = strings.TrimPrefix(fileToken, `.\\`)
			if targetBase == "" || strings.EqualFold(filepath.Base(fileToken), targetBase) {
				return strings.ToLower(fields[0]), nil
			}
		}
	}

	if nonEmptyLines == 1 && singleBareHash != "" {
		return singleBareHash, nil
	}
	return "", fmt.Errorf("校验文件中未找到 %q 的有效 SHA256 记录", assetName)
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// VerifyFileSHA256 流式计算 filePath 的 SHA256 并与期望的 64 位十六进制摘要比对。
func VerifyFileSHA256(filePath, expectedHex string) error {
	want := strings.ToLower(strings.TrimSpace(expectedHex))
	if !isValidSHA256Hex(want) {
		return fmt.Errorf("无效的期望 SHA256 摘要: %q", expectedHex)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return fmt.Errorf("SHA256 不匹配: 期望 %s, 实际 %s", want, got)
	}
	return nil
}

// LaunchUpdate 安全解压更新包、生成带安全引号且保护 data/ 目录的更新脚本，并拉起更新脚本。
// 返回 nil 表示更新脚本已成功启动，调用方应尽快优雅退出当前应用进程以便脚本替换可执行文件。
func (s *Service) LaunchUpdate(updateZipPath string) error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法确定当前可执行文件路径: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	appDir := filepath.Dir(exePath)
	oldExeName := filepath.Base(exePath)

	tempDir, err := os.MkdirTemp("", "carrydock_update_")
	if err != nil {
		return err
	}
	extractDir := filepath.Join(tempDir, "pkg")
	if err := archive.Extract(updateZipPath, extractDir, archive.FormatZip); err != nil {
		_ = os.RemoveAll(tempDir)
		return fmt.Errorf("解压更新包失败: %w", err)
	}

	sourceDir := findDirWithExe(extractDir)
	if sourceDir == "" {
		_ = os.RemoveAll(tempDir)
		return fmt.Errorf("更新包中未找到包含 .exe 可执行文件的目录")
	}

	newExeName := selectTargetExeName(sourceDir, oldExeName)

	zipToDelete := ""
	if isPathUnderDir(updateZipPath, os.TempDir()) {
		if absZip, err := filepath.Abs(filepath.Clean(updateZipPath)); err == nil {
			zipToDelete = absZip
		}
	}

	scriptPath := filepath.Join(tempDir, "update.bat")
	script := buildUpdateScript(updateScriptParams{
		AppDir:     appDir,
		SourceDir:  sourceDir,
		OldExeName: oldExeName,
		NewExeName: newExeName,
		TempDir:    tempDir,
		ZipPath:    zipToDelete,
		OldPID:     os.Getpid(),
	})

	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		_ = os.RemoveAll(tempDir)
		return err
	}

	logger.Info("启动更新脚本: %s (appDir=%s, srcDir=%s, oldExe=%s, newExe=%s)", scriptPath, appDir, sourceDir, oldExeName, newExeName)
	logger.Close()

	if err := winutil.LaunchBatchScript(scriptPath); err != nil {
		_ = os.RemoveAll(tempDir)
		return fmt.Errorf("启动更新脚本失败: %w", err)
	}
	return nil
}

// InstallUpdate 启动更新脚本并立即退出当前进程（供非 UI 场景直接调用）。
func (s *Service) InstallUpdate(updateZipPath string) error {
	if err := s.LaunchUpdate(updateZipPath); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}

func selectTargetExeName(sourceDir, fallback string) string {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return fallback
	}
	var firstExe string
	for _, ent := range entries {
		if !ent.IsDir() && strings.EqualFold(filepath.Ext(ent.Name()), ".exe") {
			if strings.EqualFold(ent.Name(), "CarryDock.exe") {
				return ent.Name()
			}
			if firstExe == "" {
				firstExe = ent.Name()
			}
		}
	}
	if firstExe != "" {
		return firstExe
	}
	return fallback
}

type updateScriptParams struct {
	AppDir     string
	SourceDir  string
	OldExeName string
	NewExeName string
	TempDir    string
	ZipPath    string
	OldPID     int
}

func escapeBatchValue(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

func normalizeBatchDir(dir string) string {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return ""
	}
	cleaned := strings.ReplaceAll(filepath.Clean(trimmed), "/", `\`)
	// 保留盘符根目录（如 C:\）末尾的反斜杠，其余路径移除末尾反斜杠以免与引号冲突。
	for len(cleaned) > 1 && strings.HasSuffix(cleaned, `\`) {
		if len(cleaned) == 3 && cleaned[1] == ':' {
			break
		}
		cleaned = strings.TrimSuffix(cleaned, `\`)
	}
	return cleaned
}

func buildUpdateScript(p updateScriptParams) string {
	appDir := escapeBatchValue(normalizeBatchDir(p.AppDir))
	srcDir := escapeBatchValue(normalizeBatchDir(p.SourceDir))
	tempDir := escapeBatchValue(normalizeBatchDir(p.TempDir))
	oldExe := escapeBatchValue(strings.TrimSpace(p.OldExeName))
	newExe := escapeBatchValue(strings.TrimSpace(p.NewExeName))
	if newExe == "" {
		newExe = oldExe
	}
	zipPath := escapeBatchValue(strings.ReplaceAll(strings.TrimSpace(p.ZipPath), "/", `\`))

	lines := []string{
		"@echo off",
		"chcp 65001 >nul",
		"setlocal",
		"title CarryDock Update",
		"echo ============================================",
		"echo CarryDock Auto Update",
		"echo ============================================",
		fmt.Sprintf(`set "appDir=%s"`, appDir),
		fmt.Sprintf(`set "srcDir=%s"`, srcDir),
		fmt.Sprintf(`set "oldExeName=%s"`, oldExe),
		fmt.Sprintf(`set "exeName=%s"`, newExe),
		fmt.Sprintf(`set "tempDir=%s"`, tempDir),
	}
	if zipPath != "" {
		lines = append(lines, fmt.Sprintf(`set "zipPath=%s"`, zipPath))
	}

	lines = append(lines, "", "echo Waiting for CarryDock to exit...")
	if p.OldPID > 0 {
		pidStr := strconv.Itoa(p.OldPID)
		lines = append(lines,
			fmt.Sprintf(`set "oldPid=%s"`, pidStr),
			"for /l %%i in (1,1,15) do (",
			`    tasklist /FI "PID eq %oldPid%" 2>nul | find "%oldPid%" >nul`,
			"    if errorlevel 1 goto :wait_done",
			"    timeout /t 1 /nobreak >nul",
			")",
			`taskkill /PID %oldPid% /F >nul 2>nul`,
			":wait_done",
		)
	} else {
		lines = append(lines, "timeout /t 2 /nobreak >nul")
	}
	// 清理同目录下可能仍在托盘驻留的其他旧版实例（仅精确匹配当前安装目录的可执行文件路径，不依赖 WMI/CIM 服务）
	lines = append(lines,
		`powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "$dir = $env:appDir; $targets = @(); if ($env:oldExeName) { $targets += [System.IO.Path]::Combine($dir, $env:oldExeName).ToLowerInvariant() }; if ($env:exeName) { $targets += [System.IO.Path]::Combine($dir, $env:exeName).ToLowerInvariant() }; $targets = $targets | Select-Object -Unique; Get-Process -ErrorAction SilentlyContinue | Where-Object { $p = $null; try { $p = $_.Path } catch {}; $p -and ($targets -contains $p.ToLowerInvariant()) } | ForEach-Object { Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue }" >nul 2>nul`,
		"timeout /t 1 /nobreak >nul",
	)

	lines = append(lines,
		"",
		`if not exist "%srcDir%\%exeName%" (`,
		`    echo ERROR: Update executable not found: "%srcDir%\%exeName%"`,
		"    pause",
		"    exit /b 1",
		")",
		"",
		`set "exeBackedUp=0"`,
		`if not "%oldExeName%"=="" (`,
		`    if exist "%appDir%\%oldExeName%" (`,
		`        if exist "%appDir%\%oldExeName%.update.bak" del /f /q "%appDir%\%oldExeName%.update.bak" 2>nul`,
		`        move /y "%appDir%\%oldExeName%" "%appDir%\%oldExeName%.update.bak" >nul`,
		`        if not errorlevel 1 set "exeBackedUp=1"`,
		"    )",
		")",
		"",
		"echo Copying new files ^(preserving data folder^)...",
		`robocopy "%srcDir%" "%appDir%" /E /XD data ~archives /R:5 /W:1 >nul`,
		"if %errorlevel% GEQ 8 (",
		`    if "%exeBackedUp%"=="1" (`,
		`        if exist "%appDir%\%oldExeName%.update.bak" (`,
		`            move /y "%appDir%\%oldExeName%.update.bak" "%appDir%\%oldExeName%" >nul`,
		"        )",
		"    )",
		"    echo ERROR: Failed to copy update files.",
		"    pause",
		"    exit /b 1",
		")",
		`if "%exeBackedUp%"=="1" (`,
		`    if exist "%appDir%\%oldExeName%.update.bak" del /f /q "%appDir%\%oldExeName%.update.bak" 2>nul`,
		")",
		"",
		"echo Cleaning up legacy files...",
	)

	for _, name := range legacyRootFiles {
		escaped := escapeBatchValue(name)
		lines = append(lines, fmt.Sprintf(`if exist "%%appDir%%\%s" del /f /q "%%appDir%%\%s" 2>nul`, escaped, escaped))
	}
	for _, name := range legacyDataFiles {
		escaped := escapeBatchValue(name)
		lines = append(lines, fmt.Sprintf(`if exist "%%appDir%%\data\%s" del /f /q "%%appDir%%\data\%s" 2>nul`, escaped, escaped))
	}
	for _, name := range legacyDataDirs {
		escaped := escapeBatchValue(name)
		lines = append(lines, fmt.Sprintf(`if exist "%%appDir%%\data\%s" rmdir /s /q "%%appDir%%\data\%s" 2>nul`, escaped, escaped))
	}

	lines = append(lines,
		fmt.Sprintf(`if exist "%%appDir%%\%s" (`, legacyUpdateScriptName),
		fmt.Sprintf(`    findstr /C:"%s" "%%appDir%%\%s" >nul 2>nul`, legacyUpdateScriptMarker, legacyUpdateScriptName),
		"    if not errorlevel 1 (",
		fmt.Sprintf(`        del /f /q "%%appDir%%\%s" 2>nul`, legacyUpdateScriptName),
		fmt.Sprintf(`        if exist "%%appDir%%\%s" del /f /q "%%appDir%%\%s" 2>nul`, legacyConfigBackupName, legacyConfigBackupName),
		"    )",
		")",
		"",
		"echo Restarting CarryDock...",
		`start "" /D "%appDir%" "%appDir%\%exeName%"`,
	)

	if zipPath != "" {
		lines = append(lines, `if exist "%zipPath%" del /f /q "%zipPath%" 2>nul`)
	}

	lines = append(lines,
		`cd /d "%TEMP%"`,
		`start /b "" cmd.exe /c "timeout /t 2 /nobreak >nul & rmdir /s /q "%tempDir%" 2>nul"`,
		"exit /b 0",
		"",
	)

	return strings.Join(lines, "\r\n")
}

func findDirWithExe(root string) string {
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".exe") {
			found = filepath.Dir(path)
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
