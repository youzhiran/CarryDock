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
	"strings"
	"time"

	"carrydock/internal/model"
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
	SourceID      string
	CustomName    string
	TargetArch    string
	AllowOverride bool
	ReplaceTarget *model.Software
	RetainArchive *bool // 为 nil 时跟随全局设置 GetRetainCatalogArchives
}

// ApplyGitHubMirror 当配置了镜像前缀时，对 GitHub 域名下载链接自动拼接加速前缀。
func ApplyGitHubMirror(rawURL, mirrorPrefix string) string {
	cleanURL := strings.TrimSpace(rawURL)
	mirror := strings.TrimSpace(mirrorPrefix)
	if cleanURL == "" || mirror == "" {
		return cleanURL
	}
	u, err := url.Parse(cleanURL)
	if err != nil {
		return cleanURL
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com", "raw.githubusercontent.com", "codeload.github.com", "objects.githubusercontent.com":
		if !strings.HasSuffix(mirror, "/") {
			mirror += "/"
		}
		return mirror + cleanURL
	default:
		return cleanURL
	}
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

// DownloadFileWithHash 流式下载文件并在写入同时完成可选哈希校验，支持随时取消。
func DownloadFileWithHash(
	ctx context.Context,
	client *http.Client,
	rawURL, dstPath, expectedHash string,
	onProgress func(downloaded, total int64),
) error {
	cleanURL := StripURLFragment(rawURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cleanURL, nil)
	if err != nil {
		return fmt.Errorf("构造下载请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "CarryDock/"+version.Version)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("网络请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: HTTP %d (%s)", resp.StatusCode, cleanURL)
	}

	var algo, wantHex string
	var h hash.Hash
	if strings.TrimSpace(expectedHash) != "" {
		algo, wantHex, err = parseHashSpec(expectedHash)
		if err != nil {
			return err
		}
		h, err = newHasher(algo)
		if err != nil {
			return err
		}
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	var writer io.Writer = out
	if h != nil {
		writer = io.MultiWriter(out, h)
	}

	const progressEmitInterval = 60 * time.Millisecond
	buf := make([]byte, 32*1024)
	var received int64
	var lastEmittedBytes int64
	var lastEmit time.Time
	total := resp.ContentLength
	for {
		if err := ctx.Err(); err != nil {
			_ = out.Close()
			_ = os.Remove(dstPath)
			return err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := writer.Write(buf[:n]); writeErr != nil {
				_ = out.Close()
				_ = os.Remove(dstPath)
				return writeErr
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
			_ = os.Remove(dstPath)
			return fmt.Errorf("读取下载数据流失败: %w", readErr)
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dstPath)
		return err
	}
	if h != nil {
		gotHex := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
		if gotHex != wantHex {
			_ = os.Remove(dstPath)
			return fmt.Errorf("文件哈希校验失败 (%s): 期望 %s, 实际 %s", algo, wantHex, gotHex)
		}
	}
	return nil
}

// InstallPackage 下载、校验并安装（或原地升级）指定软件包。
func (s *Service) InstallPackage(
	ctx context.Context,
	pkg PackageManifest,
	opts InstallOptions,
	onProgress func(InstallProgress),
) software.AddResult {
	if pkg.EffectiveCompatStatus() == CompatStatusUnsupported {
		reason := "该软件包标记为暂不支持便携安装"
		if pkg.Compat != nil && len(pkg.Compat.Warnings) > 0 {
			reason = pkg.Compat.Warnings[0]
		}
		return software.AddResult{Type: software.AddError, Err: errors.New(reason)}
	}

	installRoot := s.settings.GetInstallPath()
	if installRoot == "" {
		return software.AddResult{Type: software.AddError, Err: errors.New("请先在设置中配置软件安装目录")}
	}
	if err := os.MkdirAll(installRoot, 0o755); err != nil {
		return software.AddResult{Type: software.AddError, Err: err}
	}

	_, grp, ok := pkg.ResolveArtifact(opts.TargetArch)
	if !ok || len(grp.Files) == 0 {
		return software.AddResult{Type: software.AddError, Err: errors.New("该软件包没有适用于当前系统的下载文件")}
	}

	dlDir, err := os.MkdirTemp(installRoot, ".carrydock_dl_")
	if err != nil {
		return software.AddResult{Type: software.AddError, Err: fmt.Errorf("创建临时下载目录失败: %w", err)}
	}
	keepDLDir := false
	defer func() {
		if !keepDLDir {
			_ = os.RemoveAll(dlDir)
		}
	}()

	mirror := s.settings.GetCatalogGitHubMirror()
	localArtifacts := make([]software.PackageInstallArtifact, 0, len(grp.Files))
	fileCount := len(grp.Files)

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

		downloadURL := ApplyGitHubMirror(StripURLFragment(f.URL), mirror)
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
		dlErr := DownloadFileWithHash(ctx, s.downloadClient(), downloadURL, localPath, f.Hash, func(got, total int64) {
			emit(StageDownloading, got, total)
		})
		if dlErr != nil {
			if errors.Is(dlErr, context.Canceled) {
				return software.AddResult{Type: software.AddCancelled}
			}
			return software.AddResult{Type: software.AddError, Err: dlErr}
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

	var presets []model.LaunchPreset
	for _, p := range pkg.Launch.Presets {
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

	res := s.software.InstallFromPackageArtifacts(software.PackageInstallRequest{
		SoftwareName:           pkg.Name,
		CustomName:             opts.CustomName,
		PreferredExecutableRel: pkg.Executables.Main,
		Artifacts:              localArtifacts,
		AllowOverride:          opts.AllowOverride,
		ReplaceTarget:          opts.ReplaceTarget,
		RetainArchive:          retainArchive,
		LaunchArgs:             pkg.Launch.Args,
		LaunchEnv:              pkg.Launch.Env,
		LaunchPresets:          presets,
		PathEntries:            pkg.Launch.PathEntries,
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

	if res.Type == software.AddSuccess && onProgress != nil {
		onProgress(InstallProgress{
			Stage:     StageCompleted,
			FileIndex: fileCount,
			FileCount: fileCount,
			Fraction:  1.0,
		})
	}
	return res
}
