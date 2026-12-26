package catalog

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/software"
	"carrydock/internal/version"
)

// InstallStage 描述软件包在线下载与安装过程中的当前阶段。
type InstallStage string

const (
	StageDownloading InstallStage = "downloading"
	StageVerifying   InstallStage = "verifying"
	StageInstalling  InstallStage = "installing"
	StageCompleted   InstallStage = "completed"
)

// InstallProgress 用于向 UI 层实时汇报下载与安装进度。
type InstallProgress struct {
	Stage           InstallStage
	FileIndex       int
	FileCount       int
	FileName        string
	BytesDownloaded int64
	BytesTotal      int64
	Fraction        float64 // [0, 1]
}

// InstallOptions 控制单个软件包的安装/升级行为。
type InstallOptions struct {
	SourceID            string
	CustomName          string
	TargetArch          string
	AllowOverride       bool
	ReplaceTarget       *model.Software
	RetainArchive       *bool // 为 nil 时跟随全局设置 GetRetainCatalogArchives
	BackupBeforeUpgrade bool  // 升级覆盖前是否先创建本地备份
}

// ApplyGitHubMirror 当配置了镜像前缀时，对 GitHub 域名下载链接自动拼接加速前缀。
func ApplyGitHubMirror(rawURL, mirrorPrefix string) string {
	return settings.ApplyGitHubMirror(rawURL, mirrorPrefix)
}

// ResolveScoopZipballURL 将 GitHub owner/repo 或仓库 URL 规范化为可下载的 Zipball 地址。
func ResolveScoopZipballURL(location, branch string) string {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return ""
	}
	lower := strings.ToLower(loc)
	if strings.HasSuffix(lower, ".zip") && (strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")) {
		return loc
	}
	br := strings.TrimSpace(branch)
	if br == "" {
		br = "master"
	}
	if strings.HasPrefix(lower, "https://github.com/") || strings.HasPrefix(lower, "http://github.com/") {
		u, err := url.Parse(loc)
		if err == nil {
			parts := strings.Split(strings.Trim(strings.TrimSuffix(u.Path, ".git"), "/"), "/")
			if len(parts) >= 2 {
				return fmt.Sprintf("https://codeload.github.com/%s/%s/zip/refs/heads/%s", parts[0], parts[1], br)
			}
		}
	}
	if !strings.Contains(loc, "://") && strings.Count(loc, "/") == 1 {
		parts := strings.Split(strings.Trim(loc, "/"), "/")
		if parts[0] != "" && parts[1] != "" {
			return fmt.Sprintf("https://codeload.github.com/%s/%s/zip/refs/heads/%s", parts[0], parts[1], br)
		}
	}
	return loc
}

// VerifyFileHash 校验文件是否匹配 expectedHash（格式 <algo>:<hex>，省略前缀默认 sha256）。
func VerifyFileHash(filePath, expectedHash string) error {
	algo, wantHex, err := parseHashSpec(expectedHash)
	if err != nil {
		return err
	}
	h, err := newHasher(algo)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	gotHex := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
	if gotHex != wantHex {
		return fmt.Errorf("文件哈希校验失败 (%s): 期望 %s, 实际 %s", algo, wantHex, gotHex)
	}
	return nil
}

func parseHashSpec(spec string) (algo, wantHex string, err error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return "", "", nil
	}
	if strings.Contains(s, ":") {
		parts := strings.SplitN(s, ":", 2)
		algo = strings.ToLower(strings.TrimSpace(parts[0]))
		wantHex = strings.ToLower(strings.TrimSpace(parts[1]))
	} else {
		algo = "sha256"
		wantHex = strings.ToLower(s)
	}
	if wantHex == "" {
		return "", "", fmt.Errorf("无效的哈希格式: %q", spec)
	}
	return algo, wantHex, nil
}

func newHasher(algo string) (hash.Hash, error) {
	switch algo {
	case "sha256":
		return sha256.New(), nil
	case "sha512":
		return sha512.New(), nil
	case "sha1":
		return sha1.New(), nil
	case "md5":
		return md5.New(), nil
	default:
		return nil, fmt.Errorf("不支持的哈希算法: %s", algo)
	}
}

const (
	downloadMaxAttempts = 3
)

type hashMismatchError struct {
	msg string
}

func (e hashMismatchError) Error() string { return e.msg }

type httpStatusError struct {
	statusCode int
	url        string
}

func (e httpStatusError) Error() string {
	return fmt.Sprintf("下载失败: HTTP %d (%s)", e.statusCode, e.url)
}

func isRetryableDownloadErr(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var hm hashMismatchError
	if errors.As(err, &hm) {
		return false
	}
	var hs httpStatusError
	if errors.As(err, &hs) {
		return hs.statusCode == http.StatusTooManyRequests ||
			hs.statusCode == http.StatusRequestTimeout ||
			hs.statusCode >= 500
	}
	return true
}

func parseContentRangeTotal(header string) int64 {
	// 形如 "bytes 100-199/500"
	slash := strings.LastIndexByte(header, '/')
	if slash < 0 {
		return -1
	}
	totalStr := strings.TrimSpace(header[slash+1:])
	if totalStr == "" || totalStr == "*" {
		return -1
	}
	n, err := strconv.ParseInt(totalStr, 10, 64)
	if err != nil || n <= 0 {
		return -1
	}
	return n
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// DownloadFileWithHash 流式下载文件并完成可选哈希校验，内置瞬断重试与 HTTP Range 断点续传，支持随时取消。
func DownloadFileWithHash(
	ctx context.Context,
	client *http.Client,
	rawURL, dstPath, expectedHash string,
	onProgress func(downloaded, total int64),
) error {
	cleanURL := StripURLFragment(rawURL)

	var algo, wantHex string
	if strings.TrimSpace(expectedHash) != "" {
		var err error
		algo, wantHex, err = parseHashSpec(expectedHash)
		if err != nil {
			return err
		}
		if _, err := newHasher(algo); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}

	var lastErr error
	for attempt := 0; attempt < downloadMaxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 500 * time.Millisecond
			if err := sleepWithContext(ctx, backoff); err != nil {
				_ = os.Remove(dstPath)
				return err
			}
		}

		var resumeOffset int64
		if st, err := os.Stat(dstPath); err == nil && st.Size() > 0 {
			resumeOffset = st.Size()
		}

		err, resetPartial := downloadAttempt(ctx, client, cleanURL, dstPath, resumeOffset, algo, wantHex, onProgress)
		if err == nil {
			return nil
		}
		lastErr = err
		if resetPartial {
			_ = os.Remove(dstPath)
		}
		if !isRetryableDownloadErr(err) {
			_ = os.Remove(dstPath)
			return err
		}
	}

	_ = os.Remove(dstPath)
	return lastErr
}

func downloadAttempt(
	ctx context.Context,
	client *http.Client,
	cleanURL, dstPath string,
	resumeOffset int64,
	algo, wantHex string,
	onProgress func(downloaded, total int64),
) (err error, resetPartial bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cleanURL, nil)
	if err != nil {
		return fmt.Errorf("构造下载请求失败: %w", err), true
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)
	if resumeOffset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeOffset))
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("网络请求失败: %w", err), false
	}
	defer resp.Body.Close()

	resuming := false
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if resumeOffset > 0 {
			resuming = true
		}
	case http.StatusOK:
		resumeOffset = 0
	case http.StatusRequestedRangeNotSatisfiable:
		return httpStatusError{statusCode: resp.StatusCode, url: cleanURL}, true
	default:
		return httpStatusError{statusCode: resp.StatusCode, url: cleanURL}, false
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resuming {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	out, err := os.OpenFile(dstPath, flags, 0o644)
	if err != nil {
		return err, true
	}

	var h hash.Hash
	var writer io.Writer = out
	if algo != "" && !resuming {
		h, err = newHasher(algo)
		if err != nil {
			_ = out.Close()
			return err, true
		}
		writer = io.MultiWriter(out, h)
	}

	total := resp.ContentLength
	if resuming {
		if crTotal := parseContentRangeTotal(resp.Header.Get("Content-Range")); crTotal > 0 {
			total = crTotal
		} else if total > 0 {
			total += resumeOffset
		}
	}

	const progressEmitInterval = 60 * time.Millisecond
	buf := make([]byte, 32*1024)
	received := resumeOffset
	lastEmittedBytes := resumeOffset
	var lastEmit time.Time
	for {
		if err := ctx.Err(); err != nil {
			_ = out.Close()
			return err, true
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := writer.Write(buf[:n]); writeErr != nil {
				_ = out.Close()
				return writeErr, true
			}
			received += int64(n)
			if onProgress != nil {
				now := time.Now()
				if lastEmit.IsZero() || now.Sub(lastEmit) >= progressEmitInterval || (total > 0 && received >= total) {
					onProgress(received, total)
					lastEmit = now
					lastEmittedBytes = received
				}
			}
		}
		if readErr == io.EOF {
			if onProgress != nil && received > lastEmittedBytes {
				onProgress(received, total)
			}
			break
		}
		if readErr != nil {
			_ = out.Close()
			return fmt.Errorf("读取下载数据流失败: %w", readErr), false
		}
	}
	if err := out.Close(); err != nil {
		return err, true
	}

	if algo != "" {
		if h != nil {
			gotHex := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
			if gotHex != wantHex {
				return hashMismatchError{msg: fmt.Sprintf("文件哈希校验失败 (%s): 期望 %s, 实际 %s", algo, wantHex, gotHex)}, true
			}
		} else {
			if verifyErr := VerifyFileHash(dstPath, algo+":"+wantHex); verifyErr != nil {
				return hashMismatchError{msg: verifyErr.Error()}, true
			}
		}
	}
	return nil, false
}

// DownloadFileWithMirrorFallback 在配置了 GitHub 镜像时优先走镜像下载；若镜像失败（非用户取消/非哈希不匹配）则自动回退直连原地址。
func DownloadFileWithMirrorFallback(
	ctx context.Context,
	client *http.Client,
	rawURL, mirrorPrefix, dstPath, expectedHash string,
	onProgress func(downloaded, total int64),
) error {
	cleanURL := StripURLFragment(rawURL)
	mirroredURL := ApplyGitHubMirror(cleanURL, mirrorPrefix)
	err := DownloadFileWithHash(ctx, client, mirroredURL, dstPath, expectedHash, onProgress)
	if err == nil || mirroredURL == cleanURL || errors.Is(err, context.Canceled) {
		return err
	}
	var hm hashMismatchError
	if errors.As(err, &hm) {
		return err
	}
	logger.Warn("镜像下载失败，自动回退直连 (%s -> %s): %v", mirroredURL, cleanURL, err)
	_ = os.Remove(dstPath)
	return DownloadFileWithHash(ctx, client, cleanURL, dstPath, expectedHash, onProgress)
}

// PrefetchedPackage 保存已完成下载与哈希校验的预拉取安装包构建物，供批量队列解耦并发下载与串行安装。
type PrefetchedPackage struct {
	Pkg                 PackageManifest
	Opts                InstallOptions
	ResolvedArch        string
	Group               ArtifactGroup
	TempDir             string
	LocalArtifacts      []software.PackageInstallArtifact
	TotalDownloadedSize int64
}

// Cleanup 删除预拉取临时目录（在取消队列或异常中止时调用）。
func (p *PrefetchedPackage) Cleanup() {
	if p == nil || p.TempDir == "" {
		return
	}
	_ = os.RemoveAll(p.TempDir)
	p.TempDir = ""
}

// PrefetchPackage 下载并校验指定软件包的全部构建物到临时目录，不执行解压与写入，支持多包并发预拉取。
func (s *Service) PrefetchPackage(
	ctx context.Context,
	pkg PackageManifest,
	opts InstallOptions,
	onProgress func(InstallProgress),
) (*PrefetchedPackage, error) {
	if pkg.EffectiveCompatStatus() == CompatStatusUnsupported {
		reason := "该软件包标记为暂不支持便携安装"
		if pkg.Compat != nil && len(pkg.Compat.Warnings) > 0 {
			reason = pkg.Compat.Warnings[0]
		}
		return nil, errors.New(reason)
	}

	installRoot := s.settings.GetInstallPath()
	if installRoot == "" {
		return nil, errors.New("请先在设置中配置软件安装目录")
	}
	if err := os.MkdirAll(installRoot, 0o755); err != nil {
		return nil, err
	}

	resolvedArch, grp, ok := pkg.ResolveArtifact(opts.TargetArch)
	if !ok || len(grp.Files) == 0 {
		return nil, errors.New("该软件包没有适用于当前系统的下载文件")
	}

	dlDir, err := os.MkdirTemp(installRoot, ".carrydock_dl_")
	if err != nil {
		return nil, fmt.Errorf("创建临时下载目录失败: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(dlDir)
		}
	}()

	mirror := s.settings.GetCatalogGitHubMirror()
	localArtifacts := make([]software.PackageInstallArtifact, 0, len(grp.Files))
	fileCount := len(grp.Files)
	var totalDownloadedSize int64

	for i, f := range grp.Files {
		origName := strings.TrimSpace(f.Filename)
		if origName == "" {
			origName = InferFilenameFromURL(f.URL)
		}
		if origName == "" {
			origName = fmt.Sprintf("%s_%d.bin", SanitizePackageID(pkg.ID), i+1)
		}
		safeBase := filepath.Base(strings.ReplaceAll(origName, `\`, "/"))
		if safeBase == "" || safeBase == "." || safeBase == ".." {
			safeBase = fmt.Sprintf("artifact_%d.bin", i+1)
		}
		localPath := filepath.Join(dlDir, fmt.Sprintf("%02d_%s", i+1, safeBase))

		emit := func(stage InstallStage, got, total int64) {
			if onProgress == nil {
				return
			}
			var frac float64
			if fileCount > 0 {
				base := float64(i) / float64(fileCount)
				step := 0.85 / float64(fileCount)
				if total > 0 {
					ratio := float64(got) / float64(total)
					if ratio > 1 {
						ratio = 1
					}
					frac = base*0.85 + ratio*step
				} else {
					frac = base * 0.85
				}
			}
			onProgress(InstallProgress{
				Stage:           stage,
				FileIndex:       i + 1,
				FileCount:       fileCount,
				FileName:        safeBase,
				BytesDownloaded: got,
				BytesTotal:      total,
				Fraction:        frac,
			})
		}

		emit(StageDownloading, 0, 0)
		dlErr := DownloadFileWithMirrorFallback(ctx, s.downloadClient(), f.URL, mirror, localPath, f.Hash, func(got, total int64) {
			emit(StageDownloading, got, total)
		})
		if dlErr != nil {
			return nil, dlErr
		}

		if info, statErr := os.Stat(localPath); statErr == nil && !info.IsDir() && info.Size() > 0 {
			totalDownloadedSize += info.Size()
		}

		localArtifacts = append(localArtifacts, software.PackageInstallArtifact{
			LocalPath:        localPath,
			OriginalFilename: safeBase,
			Packer:           f.Packer,
			ExtractDir:       f.ExtractDir,
			ExtractTo:        f.ExtractTo,
			Flatten:          f.Flatten,
		})
	}
	if totalDownloadedSize > 0 {
		s.RecordPackageSize(opts.SourceID, pkg.ID, pkg.Version, resolvedArch, totalDownloadedSize)
	}

	cleanup = false
	return &PrefetchedPackage{
		Pkg:                 pkg,
		Opts:                opts,
		ResolvedArch:        resolvedArch,
		Group:               grp,
		TempDir:             dlDir,
		LocalArtifacts:      localArtifacts,
		TotalDownloadedSize: totalDownloadedSize,
	}, nil
}

// InstallPrefetchedPackage 将已完成预拉取与校验的构建物执行解压、覆盖/安装与元数据绑定，并接管清理其临时目录。
func (s *Service) InstallPrefetchedPackage(
	pre *PrefetchedPackage,
	onProgress func(InstallProgress),
) software.AddResult {
	if pre == nil {
		return software.AddResult{Type: software.AddError, Err: errors.New("预拉取安装包为空")}
	}
	pkg := pre.Pkg
	opts := pre.Opts
	grp := pre.Group
	dlDir := pre.TempDir
	localArtifacts := pre.LocalArtifacts
	fileCount := len(localArtifacts)

	keepDLDir := false
	defer func() {
		if !keepDLDir && dlDir != "" {
			_ = os.RemoveAll(dlDir)
		}
		pre.TempDir = ""
	}()

	if onProgress != nil {
		onProgress(InstallProgress{
			Stage:     StageInstalling,
			FileIndex: fileCount,
			FileCount: fileCount,
			Fraction:  0.90,
		})
	}

	retainArchive := s.settings.GetRetainCatalogArchives()
	if opts.RetainArchive != nil {
		retainArchive = *opts.RetainArchive
	}

	// 按目标架构组优先合并主程序、启动参数、环境变量、PATH 与快捷预设（支持跨架构便携缓存与手动切架构）
	preferredExe := strings.TrimSpace(grp.Main)
	if preferredExe == "" {
		preferredExe = strings.TrimSpace(pkg.Executables.Main)
	}
	launchArgs := strings.TrimSpace(grp.LaunchArgs)
	if launchArgs == "" {
		launchArgs = strings.TrimSpace(pkg.Launch.Args)
	}
	var launchEnv map[string]string
	if len(pkg.Launch.Env) > 0 || len(grp.LaunchEnv) > 0 {
		launchEnv = make(map[string]string, len(pkg.Launch.Env)+len(grp.LaunchEnv))
		for k, v := range pkg.Launch.Env {
			launchEnv[k] = v
		}
		for k, v := range grp.LaunchEnv {
			launchEnv[k] = v
		}
	}
	pathEntries := append([]string(nil), pkg.Launch.PathEntries...)
	for _, pe := range grp.PathEntries {
		dup := false
		for _, ex := range pathEntries {
			if strings.EqualFold(ex, pe) {
				dup = true
				break
			}
		}
		if !dup {
			pathEntries = append(pathEntries, pe)
		}
	}
	presetSpecs := pkg.Launch.Presets
	if len(grp.Presets) > 0 {
		presetSpecs = grp.Presets
	}
	var presets []model.LaunchPreset
	for _, p := range presetSpecs {
		presets = append(presets, model.LaunchPreset{
			Name:           p.Name,
			Args:           p.Args,
			ExecutablePath: p.Executable,
		})
	}
	var firstInstall []software.FirstInstallRule
	for _, fi := range pkg.FirstInstall {
		firstInstall = append(firstInstall, software.FirstInstallRule{
			Path:    fi.Path,
			Kind:    fi.Kind,
			Content: fi.Content,
		})
	}

	portableEnabled := false
	portableDir := ""
	if pkg.Launch.PortableData != nil {
		portableEnabled = pkg.Launch.PortableData.Enabled
		portableDir = pkg.Launch.PortableData.Dir
	}

	replaceTarget := opts.ReplaceTarget
	if opts.BackupBeforeUpgrade && replaceTarget != nil && replaceTarget.InstallPath != "" {
		if createdBackup, bakErr := s.software.CreateBackupForSoftware(*replaceTarget); bakErr != nil {
			return software.AddResult{Type: software.AddError, Err: fmt.Errorf("升级前创建备份失败: %w", bakErr)}
		} else if createdBackup != "" {
			cp := *replaceTarget
			cp.BackupPath = createdBackup
			replaceTarget = &cp
		}
	}

	res := s.software.InstallFromPackageArtifacts(software.PackageInstallRequest{
		SoftwareName:           pkg.Name,
		CustomName:             opts.CustomName,
		PreferredExecutableRel: preferredExe,
		Artifacts:              localArtifacts,
		AllowOverride:          opts.AllowOverride,
		ReplaceTarget:          replaceTarget,
		RetainArchive:          retainArchive,
		LaunchArgs:             launchArgs,
		LaunchEnv:              launchEnv,
		LaunchPresets:          presets,
		PathEntries:            pathEntries,
		PortableData:           portableEnabled,
		PortableDataDir:        portableDir,
		PersistPaths:           pkg.PersistPathStrings(),
		FirstInstall:           firstInstall,
		CatalogSourceID:        opts.SourceID,
		CatalogPackageID:       pkg.ID,
		CatalogVersion:         pkg.Version,
	})

	if res.Type == software.AddDuplicate && res.DuplicateInfo != nil {
		// 发生重名冲突时将临时下载目录所有权移交给 DuplicateInfo，避免用户确认覆盖/重命名时文件已被删除
		res.DuplicateInfo.TempCleanupDir = dlDir
		keepDLDir = true
	}

	if res.Type == software.AddSuccess {
		if strings.TrimSpace(opts.SourceID) == "" && strings.TrimSpace(pkg.ID) != "" {
			_ = s.store.SaveStandalonePackage(pkg)
		}
		if onProgress != nil {
			onProgress(InstallProgress{
				Stage:     StageCompleted,
				FileIndex: fileCount,
				FileCount: fileCount,
				Fraction:  1.0,
			})
		}
	}
	return res
}

// InstallPackage 下载、校验并安装（或原地升级）指定软件包。
func (s *Service) InstallPackage(
	ctx context.Context,
	pkg PackageManifest,
	opts InstallOptions,
	onProgress func(InstallProgress),
) software.AddResult {
	pre, err := s.PrefetchPackage(ctx, pkg, opts, onProgress)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return software.AddResult{Type: software.AddCancelled}
		}
		return software.AddResult{Type: software.AddError, Err: err}
	}
	return s.InstallPrefetchedPackage(pre, onProgress)
}
