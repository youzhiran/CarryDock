package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"carrydock/internal/version"
)

const probeSizeTimeout = 5 * time.Second

// ProbeURLSize 轻量探测远程下载链接（或本地文件）的字节体积。
// 优先发起 HTTP HEAD 读取 Content-Length；若服务端不支持 HEAD 或未返回长度，则回退发送 Range: bytes=0-0 的 GET 请求解析 Content-Range，不下载正文。
func ProbeURLSize(ctx context.Context, client *http.Client, rawURL, mirrorPrefix string) (int64, error) {
	cleanURL := StripURLFragment(rawURL)
	if cleanURL == "" {
		return 0, errors.New("下载链接为空")
	}
	if !isHTTPURL(cleanURL) {
		if info, err := os.Stat(cleanURL); err == nil && !info.IsDir() && info.Size() > 0 {
			return info.Size(), nil
		}
		return 0, fmt.Errorf("非 HTTP 下载链接，无法探测体积: %s", cleanURL)
	}

	mirroredURL := ApplyGitHubMirror(cleanURL, mirrorPrefix)
	size, err := probeSingleURLSize(ctx, client, mirroredURL)
	if err == nil && size > 0 {
		return size, nil
	}
	if mirroredURL == cleanURL || errors.Is(err, context.Canceled) {
		return 0, err
	}
	return probeSingleURLSize(ctx, client, cleanURL)
}

func probeSingleURLSize(ctx context.Context, client *http.Client, targetURL string) (int64, error) {
	probeCtx, cancel := context.WithTimeout(ctx, probeSizeTimeout)
	defer cancel()

	// 1. 尝试 HTTP HEAD
	req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, targetURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)

	resp, err := client.Do(req)
	if err == nil {
		cl := resp.ContentLength
		status := resp.StatusCode
		_ = resp.Body.Close()
		if status >= 200 && status < 300 && cl > 0 {
			return cl, nil
		}
		// 明确不存在或请求非法时直接结束，不再额外发起 Range 回退请求
		if status == http.StatusNotFound || status == http.StatusGone || status == http.StatusBadRequest {
			return 0, fmt.Errorf("无法获取远程文件大小 (HTTP %d)", status)
		}
	} else if errors.Is(err, context.Canceled) {
		return 0, err
	}

	// 2. 回退 Range: bytes=0-0（避免拉取整个安装包）
	rangeReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, err
	}
	rangeReq.Header.Set("User-Agent", "CarryDock/"+version.Version)
	rangeReq.Header.Set("Range", "bytes=0-0")

	rangeResp, err := client.Do(rangeReq)
	if err != nil {
		return 0, err
	}
	defer rangeResp.Body.Close()

	if rangeResp.StatusCode == http.StatusPartialContent {
		if total := parseContentRangeTotal(rangeResp.Header.Get("Content-Range")); total > 0 {
			return total, nil
		}
	}
	if rangeResp.StatusCode == http.StatusOK && rangeResp.ContentLength > 0 {
		return rangeResp.ContentLength, nil
	}
	return 0, fmt.Errorf("无法获取远程文件大小 (HTTP %d)", rangeResp.StatusCode)
}

// GetCachedPackageSize 同步查询本地缓存中该软件包的体积（不发起网络请求）。
func (s *Service) GetCachedPackageSize(sourceID, pkgID, pkgVersion, arch string) int64 {
	if size, ok := s.store.GetPackageSize(sourceID, pkgID, pkgVersion, arch); ok {
		return size
	}
	return 0
}

// RecordPackageSize 将已知的软件包下载体积写入本地缓存。
func (s *Service) RecordPackageSize(sourceID, pkgID, pkgVersion, arch string, size int64) {
	if size <= 0 || strings.TrimSpace(pkgID) == "" {
		return
	}
	_ = s.store.SavePackageSize(sourceID, pkgID, pkgVersion, arch, size)
}

// ProbePackageSize 获取目标架构下软件包的总下载字节数：
// 优先使用清单声明与本地缓存；缺失时按需发轻量 HEAD/Range 请求探测，探测成功后自动持久化到本地缓存。
func (s *Service) ProbePackageSize(ctx context.Context, sourceID string, pkg PackageManifest, targetArch string) (int64, error) {
	resolvedArch, grp, ok := pkg.ResolveArtifact(targetArch)
	if !ok || len(grp.Files) == 0 {
		return 0, errors.New("无可用下载构建物")
	}

	allDeclared := true
	var declaredTotal int64
	for _, f := range grp.Files {
		if f.Size <= 0 {
			allDeclared = false
			break
		}
		declaredTotal += f.Size
	}
	if allDeclared && declaredTotal > 0 {
		return declaredTotal, nil
	}

	if cached, ok := s.store.GetPackageSize(sourceID, pkg.ID, pkg.Version, resolvedArch); ok && cached > 0 {
		return cached, nil
	}

	mirror := s.settings.GetCatalogGitHubMirror()
	client := s.metaClient()
	var total int64
	for _, f := range grp.Files {
		if f.Size > 0 {
			total += f.Size
			continue
		}
		sz, err := ProbeURLSize(ctx, client, f.URL, mirror)
		if err != nil {
			return 0, err
		}
		if sz <= 0 {
			return 0, errors.New("远程未返回有效文件体积")
		}
		total += sz
	}
	if total <= 0 {
		return 0, errors.New("未获取到有效文件体积")
	}
	_ = s.store.SavePackageSize(sourceID, pkg.ID, pkg.Version, resolvedArch, total)
	return total, nil
}
