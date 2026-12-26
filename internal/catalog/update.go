package catalog

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"carrydock/internal/model"
	"carrydock/internal/updater"
	"carrydock/internal/version"
)

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubLatestRelease struct {
	TagName    string               `json:"tag_name"`
	Name       string               `json:"name"`
	HTMLURL    string               `json:"html_url"`
	Body       string               `json:"body"`
	Draft      bool                 `json:"draft"`
	Prerelease bool                 `json:"prerelease"`
	Assets     []githubReleaseAsset `json:"assets"`
}

// PackageUpdateHit 表示批量探测独立单软件包更新时发现的可升级目标。
type PackageUpdateHit struct {
	Software         model.Software
	SourceID         string
	CurrentVersion   string
	UpdatedManifest  PackageManifest
	MatchedHashCheck bool
	ReleaseNotes     string
	ReleaseURL       string
}

// CheckPackageUpdate 使用清单声明的 update.githubRelease / assetPattern 探测独立单软件包的 GitHub 最新版本。
// 若发现更高版本且成功匹配资产，返回更新后的 PackageManifest 副本与 hasUpdate=true。
func (s *Service) CheckPackageUpdate(ctx context.Context, pkg PackageManifest) (*PackageManifest, bool, error) {
	includePre := pkg.Update != nil && pkg.Update.IncludePrerelease
	return s.CheckPackageUpdateWithOptions(ctx, pkg, includePre)
}

// CheckPackageUpdateWithOptions 支持按需包含预发布版本（Prerelease），自动携带可选 GitHub Token、
// 检测 API 限流，并在发现新版本时尝试匹配同 Release 下的 SHA256/SHA512/SHA1/MD5 校验文件自动填充 Hash。
func (s *Service) CheckPackageUpdateWithOptions(ctx context.Context, pkg PackageManifest, includePrerelease bool) (*PackageManifest, bool, error) {
	if pkg.Update == nil || strings.TrimSpace(pkg.Update.GitHubRelease) == "" {
		return nil, false, errors.New("该清单未配置 update.githubRelease 更新探测规则")
	}
	repo := strings.Trim(strings.TrimSpace(pkg.Update.GitHubRelease), "/")
	if !looksLikeGitHubSlug(repo) {
		return nil, false, fmt.Errorf("无效的 githubRelease 仓库格式（应为 owner/repo）: %q", pkg.Update.GitHubRelease)
	}

	apiBase := s.githubAPIBase
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}

	var rel githubLatestRelease
	if includePrerelease {
		endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=10", apiBase, repo)
		data, err := s.fetchGitHubAPI(ctx, endpoint)
		if err != nil {
			return nil, false, err
		}
		var list []githubLatestRelease
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, false, fmt.Errorf("解析 GitHub Releases 列表失败: %w", err)
		}
		found := false
		for _, item := range list {
			if item.Draft {
				continue
			}
			rel = item
			found = true
			break
		}
		if !found {
			return nil, false, errors.New("该仓库未找到可用的 GitHub Release")
		}
	} else {
		endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", apiBase, repo)
		data, err := s.fetchGitHubAPI(ctx, endpoint)
		if err != nil {
			return nil, false, err
		}
		if err := json.Unmarshal(data, &rel); err != nil {
			return nil, false, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
		}
	}

	latestVer := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"), "V")
	if latestVer == "" {
		latestVer = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.Name), "v"), "V")
	}
	if latestVer == "" {
		return nil, false, errors.New("GitHub Release 未返回有效版本号")
	}

	curVer := strings.TrimSpace(pkg.Version)
	if curVer != "" && updater.CompareVersions(latestVer, curVer) <= 0 {
		return nil, false, nil
	}

	pattern := strings.TrimSpace(pkg.Update.AssetPattern)
	var matchedName, matchedURL string
	for _, a := range rel.Assets {
		name := strings.TrimSpace(a.Name)
		dlURL := strings.TrimSpace(a.BrowserDownloadURL)
		if name == "" || dlURL == "" {
			continue
		}
		if pattern != "" {
			if matchAssetPattern(name, pattern) {
				matchedName = name
				matchedURL = dlURL
				break
			}
		} else if isPreferredPortableAsset(name, HostArch()) {
			matchedName = name
			matchedURL = dlURL
			break
		}
	}
	// 无 pattern 时兜底匹配首个常见压缩包
	if matchedURL == "" && pattern == "" {
		for _, a := range rel.Assets {
			lower := strings.ToLower(strings.TrimSpace(a.Name))
			if strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".7z") || strings.HasSuffix(lower, ".tar.gz") {
				matchedName = strings.TrimSpace(a.Name)
				matchedURL = strings.TrimSpace(a.BrowserDownloadURL)
				break
			}
		}
	}
	if matchedURL == "" {
		return nil, true, fmt.Errorf("检测到新版本 %s，但未找到匹配的 Release 资产", latestVer)
	}

	// 尝试从同 Release 下的伴生或汇总校验文件自动解析目标资产哈希
	matchedHash := s.resolveReleaseAssetHash(ctx, rel.Assets, matchedName)

	updated := pkg
	updated.Version = latestVer
	newArtifacts := make(map[string]ArtifactGroup, len(pkg.Artifacts)+1)
	for k, v := range pkg.Artifacts {
		newArtifacts[k] = v
	}
	targetArch := HostArch()
	var prevGroup ArtifactGroup
	var prevFile ArtifactFile
	if _, grp, ok := pkg.ResolveArtifact(targetArch); ok {
		prevGroup = grp
		if len(grp.Files) > 0 {
			prevFile = grp.Files[0]
		}
	}
	prevGroup.Files = []ArtifactFile{{
		URL:        matchedURL,
		Filename:   matchedName,
		Hash:       matchedHash,
		Packer:     prevFile.Packer,
		ExtractDir: prevFile.ExtractDir,
		ExtractTo:  prevFile.ExtractTo,
		Flatten:    prevFile.Flatten,
	}}
	newArtifacts[targetArch] = prevGroup
	updated.Artifacts = newArtifacts
	updated.LatestReleaseNotes = strings.TrimSpace(rel.Body)
	updated.LatestReleaseURL = strings.TrimSpace(rel.HTMLURL)
	return &updated, true, nil
}

// CheckStandalonePackageUpdates 批量并发检测所有已托管软件中配置了 update.githubRelease 的单包更新（支持独立导入包与原生源包）。
func (s *Service) CheckStandalonePackageUpdates(ctx context.Context, managed []model.Software, includePrerelease bool) ([]PackageUpdateHit, []error) {
	type checkCandidate struct {
		sw       model.Software
		sourceID string
		pkg      PackageManifest
	}

	// 收集独立缓存清单
	standaloneByID := make(map[string]PackageManifest)
	if list, err := s.store.ListStandalonePackages(); err == nil {
		for _, p := range list {
			standaloneByID[strings.ToLower(strings.TrimSpace(p.ID))] = p
		}
	}

	// 收集已启用源缓存中内联的清单（带 githubRelease）
	sourcePkgByKey := make(map[string]PackageManifest)
	if sources, err := s.store.LoadSources(); err == nil {
		for _, src := range sources {
			if !src.Enabled {
				continue
			}
			cached, cErr := s.store.LoadCache(src.ID)
			if cErr != nil {
				continue
			}
			for _, entry := range cached.Packages {
				if entry.Package != nil && entry.Package.Update != nil && strings.TrimSpace(entry.Package.Update.GitHubRelease) != "" {
					key := strings.ToLower(src.ID + "/" + entry.ID)
					sourcePkgByKey[key] = *entry.Package
				}
			}
		}
	}

	var candidates []checkCandidate
	for _, sw := range managed {
		if sw.IsExternal || strings.TrimSpace(sw.CatalogPackageID) == "" {
			continue
		}
		pkgIDKey := strings.ToLower(strings.TrimSpace(sw.CatalogPackageID))
		var pkg PackageManifest
		var found bool
		if sw.CatalogSourceID != "" {
			if p, ok := sourcePkgByKey[strings.ToLower(sw.CatalogSourceID)+"/"+pkgIDKey]; ok {
				pkg = p
				found = true
			}
		}
		if !found {
			if p, ok := standaloneByID[pkgIDKey]; ok {
				pkg = p
				found = true
			}
		}
		if !found || pkg.Update == nil || strings.TrimSpace(pkg.Update.GitHubRelease) == "" {
			continue
		}
		if strings.TrimSpace(sw.CatalogVersion) != "" {
			pkg.Version = strings.TrimSpace(sw.CatalogVersion)
		}
		candidates = append(candidates, checkCandidate{
			sw:       sw,
			sourceID: sw.CatalogSourceID,
			pkg:      pkg,
		})
	}

	if len(candidates) == 0 {
		return nil, nil
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var hits []PackageUpdateHit
	var errs []error
	sem := make(chan struct{}, syncMaxConcurrency)

	for _, cand := range candidates {
		c := cand
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			incPre := includePrerelease || (c.pkg.Update != nil && c.pkg.Update.IncludePrerelease)
			updated, hasUpd, err := s.CheckPackageUpdateWithOptions(ctx, c.pkg, incPre)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					errs = append(errs, fmt.Errorf("%s: %w", c.sw.Name, err))
				}
				return
			}
			if hasUpd && updated != nil {
				hits = append(hits, PackageUpdateHit{
					Software:         c.sw,
					SourceID:         c.sourceID,
					CurrentVersion:   strings.TrimSpace(c.sw.CatalogVersion),
					UpdatedManifest:  *updated,
					MatchedHashCheck: updated.HasAllHashes(HostArch()),
					ReleaseNotes:     updated.LatestReleaseNotes,
					ReleaseURL:       updated.LatestReleaseURL,
				})
			}
		}()
	}
	wg.Wait()
	return hits, errs
}

func (s *Service) fetchGitHubAPI(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := strings.TrimSpace(s.settings.GetCatalogGitHubToken()); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := s.metaClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		remaining := strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining"))
		if remaining == "0" || resp.StatusCode == http.StatusTooManyRequests {
			resetHint := ""
			if resetUnix, parseErr := strconv.ParseInt(strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")), 10, 64); parseErr == nil && resetUnix > 0 {
				wait := time.Until(time.Unix(resetUnix, 0)).Round(time.Minute)
				if wait > 0 {
					resetHint = fmt.Sprintf("（约 %v 后重置）", wait)
				}
			}
			return nil, fmt.Errorf("GitHub API 请求已触发速率限制%s，可在「设置 → 归档与软件库」中配置 GitHub Token 提升限额", resetHint)
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API 请求失败: HTTP %d (%s)", resp.StatusCode, endpoint)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func (s *Service) resolveReleaseAssetHash(ctx context.Context, assets []githubReleaseAsset, targetAssetName string) string {
	type checksumCandidate struct {
		url        string
		algoHint   string
		exactMatch bool
	}

	lowerTarget := strings.ToLower(strings.TrimSpace(targetAssetName))
	var candidates []checksumCandidate

	for _, a := range assets {
		name := strings.TrimSpace(a.Name)
		dlURL := strings.TrimSpace(a.BrowserDownloadURL)
		if name == "" || dlURL == "" || strings.EqualFold(name, targetAssetName) {
			continue
		}
		lower := strings.ToLower(name)

		// 1. 精确伴生校验文件（如 foo.zip.sha256）
		exactExts := []struct {
			suffix string
			algo   string
		}{
			{".sha256", "sha256"},
			{".sha256sum", "sha256"},
			{".sha256.txt", "sha256"},
			{".sha512", "sha512"},
			{".sha512sum", "sha512"},
			{".sha1", "sha1"},
			{".md5", "md5"},
		}
		matchedExact := false
		for _, ex := range exactExts {
			if lower == lowerTarget+ex.suffix {
				candidates = append(candidates, checksumCandidate{url: dlURL, algoHint: ex.algo, exactMatch: true})
				matchedExact = true
				break
			}
		}
		if matchedExact {
			continue
		}

		// 2. 常见汇总校验文件（SHA256SUMS / checksums.txt 等）
		if strings.Contains(lower, "sha256") || strings.Contains(lower, "checksum") || strings.Contains(lower, "shasum") || strings.Contains(lower, "hashes") {
			if !strings.HasSuffix(lower, ".sig") && !strings.HasSuffix(lower, ".asc") && !strings.HasSuffix(lower, ".pem") {
				algo := "sha256"
				if strings.Contains(lower, "sha512") {
					algo = "sha512"
				} else if strings.Contains(lower, "sha1") {
					algo = "sha1"
				} else if strings.Contains(lower, "md5") {
					algo = "md5"
				}
				candidates = append(candidates, checksumCandidate{url: dlURL, algoHint: algo, exactMatch: false})
			}
		}
	}

	// 优先尝试伴生文件
	for _, exactOnly := range []bool{true, false} {
		for _, cand := range candidates {
			if cand.exactMatch != exactOnly {
				continue
			}
			data, _, err := s.fetchBytesConditionalWithMirrorFallback(ctx, cand.url, 1<<20, "", "")
			if err != nil {
				continue
			}
			if h := extractHashFromChecksumText(string(data), targetAssetName, cand.algoHint, cand.exactMatch); h != "" {
				return h
			}
		}
	}
	return ""
}

// extractHashFromChecksumText 从常见校验文件（GNU coreutils / BSD / 单行裸哈希）中解析指定文件名的哈希值。
func extractHashFromChecksumText(content, targetAssetName, algoHint string, allowBareSingleHash bool) string {
	targetLower := strings.ToLower(strings.TrimSpace(targetAssetName))
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")

	var nonEmptyLines []string
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		nonEmptyLines = append(nonEmptyLines, line)
	}

	// 精确伴生文件常只含单个裸哈希
	if allowBareSingleHash && len(nonEmptyLines) == 1 {
		fields := strings.Fields(nonEmptyLines[0])
		if len(fields) == 1 {
			if formatted := formatVerifiedHexHash(fields[0], algoHint); formatted != "" {
				return formatted
			}
		}
	}

	for _, line := range nonEmptyLines {
		// BSD 格式：SHA256 (filename.zip) = <hex>
		if eqIdx := strings.IndexByte(line, '='); eqIdx > 0 {
			left := strings.TrimSpace(line[:eqIdx])
			right := strings.TrimSpace(line[eqIdx+1:])
			lParen := strings.IndexByte(left, '(')
			rParen := strings.LastIndexByte(left, ')')
			if lParen >= 0 && rParen > lParen {
				fname := strings.TrimSpace(left[lParen+1 : rParen])
				if strings.EqualFold(path.Base(strings.ReplaceAll(fname, `\`, "/")), targetLower) {
					hint := algoHint
					algoPrefix := strings.ToLower(strings.TrimSpace(left[:lParen]))
					if algoPrefix == "sha256" || algoPrefix == "sha512" || algoPrefix == "sha1" || algoPrefix == "md5" {
						hint = algoPrefix
					}
					if formatted := formatVerifiedHexHash(right, hint); formatted != "" {
						return formatted
					}
				}
			}
		}

		// GNU coreutils 格式：<hex>  filename 或 <hex> *filename
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			hexToken := fields[0]
			fileToken := strings.TrimPrefix(fields[len(fields)-1], "*")
			fileToken = strings.TrimPrefix(fileToken, "./")
			if strings.EqualFold(path.Base(strings.ReplaceAll(fileToken, `\`, "/")), targetLower) {
				if formatted := formatVerifiedHexHash(hexToken, algoHint); formatted != "" {
					return formatted
				}
			}
		}
	}
	return ""
}

func formatVerifiedHexHash(rawHex, algoHint string) string {
	s := strings.ToLower(strings.TrimSpace(rawHex))
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	switch len(s) {
	case 64:
		return "sha256:" + s
	case 128:
		return "sha512:" + s
	case 40:
		return "sha1:" + s
	case 32:
		return "md5:" + s
	default:
		if algoHint != "" && len(s) > 0 {
			return ""
		}
		return ""
	}
}

func matchAssetPattern(name, pattern string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	if err == nil && ok {
		return true
	}
	return strings.Contains(strings.ToLower(name), strings.ToLower(pattern))
}

func isPreferredPortableAsset(name, hostArch string) bool {
	lower := strings.ToLower(name)
	if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".7z") && !strings.HasSuffix(lower, ".tar.gz") {
		return false
	}
	isWin := strings.Contains(lower, "win") || strings.Contains(lower, "windows") ||
		(!strings.Contains(lower, "linux") && !strings.Contains(lower, "darwin") && !strings.Contains(lower, "macos") && !strings.Contains(lower, "osx"))
	if !isWin {
		return false
	}
	switch strings.ToLower(hostArch) {
	case "arm64":
		return strings.Contains(lower, "arm64") || strings.Contains(lower, "aarch64")
	case "386":
		return strings.Contains(lower, "386") || strings.Contains(lower, "x86") && !strings.Contains(lower, "x86_64") || strings.Contains(lower, "win32")
	default:
		return strings.Contains(lower, "amd64") || strings.Contains(lower, "x86_64") || strings.Contains(lower, "x64") || strings.Contains(lower, "win64")
	}
}
