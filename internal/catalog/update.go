package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"carrydock/internal/updater"
)

type githubLatestRelease struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckPackageUpdate 使用清单声明的 update.githubRelease / assetPattern 探测独立单软件包的 GitHub 最新版本。
// 若发现更高版本且成功匹配资产，返回更新后的 PackageManifest 副本与 hasUpdate=true。
func (s *Service) CheckPackageUpdate(ctx context.Context, pkg PackageManifest) (*PackageManifest, bool, error) {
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
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", apiBase, repo)
	data, err := s.fetchBytes(ctx, endpoint, 4<<20)
	if err != nil {
		return nil, false, err
	}

	var rel githubLatestRelease
	if err := json.Unmarshal(data, &rel); err != nil {
		return nil, false, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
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

	updated := pkg
	updated.Version = latestVer
	newArtifacts := make(map[string]ArtifactGroup, len(pkg.Artifacts)+1)
	for k, v := range pkg.Artifacts {
		newArtifacts[k] = v
	}
	targetArch := HostArch()
	var prevFile ArtifactFile
	if _, grp, ok := pkg.ResolveArtifact(targetArch); ok && len(grp.Files) > 0 {
		prevFile = grp.Files[0]
	}
	newArtifacts[targetArch] = ArtifactGroup{
		Files: []ArtifactFile{{
			URL:        matchedURL,
			Filename:   matchedName,
			Packer:     prevFile.Packer,
			ExtractDir: prevFile.ExtractDir,
			ExtractTo:  prevFile.ExtractTo,
			Flatten:    prevFile.Flatten,
		}},
	}
	updated.Artifacts = newArtifacts
	return &updated, true, nil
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
