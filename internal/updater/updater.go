package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"carrydock/internal/archive"
	"carrydock/internal/logger"
	"carrydock/internal/version"
	"carrydock/internal/winutil"
	"github.com/egoist/mygo/netproxy"
)

const defaultGitHubReleaseURL = "https://api.github.com/repos/youzhiran/CarryDock/releases/latest"

// ReleaseInfo 描述远程发行版信息。
type ReleaseInfo struct {
	Version     string
	Changelog   string
	PublishedAt string
	HTMLURL     string
	DownloadURL string
	AssetName   string
}

// Service 负责 GitHub Release 版本检查、更新包下载（支持取消与系统代理）及安全替换安装。
type Service struct {
	client  *http.Client
	repoURL string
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
// 修复了原版一次检查请求两次 GitHub API、以及无 +buildNumber 后缀时无法判断更新的问题。
func (s *Service) CheckForUpdate(ctx context.Context, forceReinstall bool) (hasUpdate bool, info *ReleaseInfo, err error) {
	logger.Info("开始检查应用更新: 当前版本=%s (强制重装=%v)", version.FullVersion(), forceReinstall)
	info, err = s.fetchReleaseFromURL(ctx, s.repoURL, true)
	if err != nil {
		logger.Warn("检查应用更新失败: %v", err)
		return false, nil, err
	}
	if forceReinstall {
		logger.Info("准备重新安装最新版本: %s (%s)", info.Version, info.AssetName)
		return true, info, nil
	}
	hasUpdate = IsNewerVersion(version.FullVersion(), info.Version)
	logger.Info("检查应用更新完成: 远程版本=%s, 是否有更新=%v", info.Version, hasUpdate)
	return hasUpdate, info, nil
}

// FetchLatestRelease 获取最新发行版元数据与更新日志（不强制要求包含 Windows 安装包附件）。
func (s *Service) FetchLatestRelease(ctx context.Context) (*ReleaseInfo, error) {
	return s.fetchReleaseFromURL(ctx, s.repoURL, false)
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

func buildTagReleaseURL(repoURL, tag string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(repoURL), "/")
	escaped := url.PathEscape(tag)
	if strings.HasSuffix(trimmed, "/latest") {
		return strings.TrimSuffix(trimmed, "/latest") + "/tags/" + escaped
	}
	return trimmed + "/tags/" + escaped
}

func (s *Service) fetchReleaseFromURL(ctx context.Context, rawURL string, requireAsset bool) (*ReleaseInfo, error) {
	info, _, err := s.fetchReleaseWithStatus(ctx, rawURL, requireAsset)
	return info, err
}

func (s *Service) fetchReleaseWithStatus(ctx context.Context, rawURL string, requireAsset bool) (*ReleaseInfo, int, error) {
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

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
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

	var release struct {
		TagName     string `json:"tag_name"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
	}

	publishedDate := strings.TrimSpace(release.PublishedAt)
	if parsed, err := time.Parse(time.RFC3339, publishedDate); err == nil {
		publishedDate = parsed.In(time.Local).Format("2006-01-02")
	}

	info := &ReleaseInfo{
		Version:     release.TagName,
		Changelog:   release.Body,
		PublishedAt: publishedDate,
		HTMLURL:     strings.TrimSpace(release.HTMLURL),
	}
	for _, asset := range release.Assets {
		lower := strings.ToLower(asset.Name)
		if strings.HasSuffix(lower, ".zip") || strings.Contains(lower, "windows") {
			info.DownloadURL = asset.BrowserDownloadURL
			info.AssetName = asset.Name
			return info, resp.StatusCode, nil
		}
	}
	if requireAsset {
		return nil, resp.StatusCode, fmt.Errorf("GitHub Release (%s) 中未找到 Windows 更新包", release.TagName)
	}
	return info, resp.StatusCode, nil
}

var buildNumberRe = regexp.MustCompile(`\+(\d+)$`)

// IsNewerVersion 比较本地与远程版本号；同时支持 +buildNumber 及 SemVer (x.y.z)。
func IsNewerVersion(localVer, remoteVer string) bool {
	lm := buildNumberRe.FindStringSubmatch(strings.TrimSpace(localVer))
	rm := buildNumberRe.FindStringSubmatch(strings.TrimSpace(remoteVer))
	if len(lm) == 2 && len(rm) == 2 {
		lb, _ := strconv.Atoi(lm[1])
		rb, _ := strconv.Atoi(rm[1])
		if rb != lb {
			return rb > lb
		}
	}
	return compareSemver(remoteVer, localVer) > 0
}

func parseSemver(v string) [3]int {
	v = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(v), "v"))
	if idx := strings.IndexAny(v, "+-"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		out[i], _ = strconv.Atoi(parts[i])
	}
	return out
}

func compareSemver(a, b string) int {
	pa, pb := parseSemver(a), parseSemver(b)
	for i := range 3 {
		if pa[i] != pb[i] {
			if pa[i] > pb[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

// DownloadUpdate 下载更新包到 savePath，通过 ctx 支持随时取消，并实时回调下载进度 [0, 1]。
func (s *Service) DownloadUpdate(ctx context.Context, downloadURL, savePath string, onProgress func(progress float64)) error {
	dlClient := &http.Client{
		Transport: netproxy.Transport(),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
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
