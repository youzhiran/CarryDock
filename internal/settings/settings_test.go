package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"carrydock/internal/storage"
)

func TestGetFontFamilyDefaultAndCustom(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if got := svc.GetFontFamily(); got != "" {
		t.Fatalf("expected empty default font family, got %q", got)
	}

	if err := svc.SaveFontFamily("HarmonyOS Sans SC"); err != nil {
		t.Fatalf("SaveFontFamily failed: %v", err)
	}
	if got := svc.GetFontFamily(); got != "HarmonyOS Sans SC" {
		t.Fatalf("expected saved font family, got %q", got)
	}
}

func TestResolveDefaultFontPriority(t *testing.T) {
	cases := []struct {
		name      string
		installed []string
		want      string
	}{
		{
			name:      "pingfang_first",
			installed: []string{"Microsoft YaHei UI", "HarmonyOS Sans SC", "PingFang SC"},
			want:      "PingFang SC",
		},
		{
			name:      "pingfang_generic_second",
			installed: []string{"Microsoft YaHei UI", "HarmonyOS Sans SC", "pingfang"},
			want:      "pingfang",
		},
		{
			name:      "harmony_before_yahei",
			installed: []string{"Microsoft YaHei UI", "harmonyos sans sc"},
			want:      "harmonyos sans sc",
		},
		{
			name:      "harmony_generic_before_yahei",
			installed: []string{"Microsoft YaHei", "HarmonyOS Sans"},
			want:      "HarmonyOS Sans",
		},
		{
			name:      "yahei_ui_fallback",
			installed: []string{"Segoe UI", "Microsoft YaHei", "Microsoft YaHei UI"},
			want:      "Microsoft YaHei UI",
		},
		{
			name:      "none_matched",
			installed: []string{"Arial", "Segoe UI"},
			want:      "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveDefaultFont(tc.installed); got != tc.want {
				t.Fatalf("ResolveDefaultFont(%v) = %q, want %q", tc.installed, got, tc.want)
			}
		})
	}
}

func TestBuildFontStack(t *testing.T) {
	wantDefault := "PingFang SC, PingFang, HarmonyOS Sans SC, HarmonyOS Sans, Microsoft YaHei UI, Microsoft YaHei"
	if got := BuildFontStack(""); got != wantDefault {
		t.Fatalf("BuildFontStack(\"\") = %q, want %q", got, wantDefault)
	}

	wantArial := "Arial, " + wantDefault
	if got := BuildFontStack("Arial"); got != wantArial {
		t.Fatalf("BuildFontStack(\"Arial\") = %q, want %q", got, wantArial)
	}

	// 已在优先级中的字体不会重复出现，且被提升到最前面
	wantHarmony := "HarmonyOS Sans SC, PingFang SC, PingFang, HarmonyOS Sans, Microsoft YaHei UI, Microsoft YaHei"
	if got := BuildFontStack("HarmonyOS Sans SC"); got != wantHarmony {
		t.Fatalf("BuildFontStack(\"HarmonyOS Sans SC\") = %q, want %q", got, wantHarmony)
	}
}

func TestFilterSystemFonts(t *testing.T) {
	raw := []string{
		"",
		"  ",
		"@Microsoft YaHei",
		"@SimSun",
		"Wingdings",
		"wingdings 2",
		"Segoe MDL2 Assets",
		"Segoe Fluent Icons",
		"Segoe UI Emoji",
		"Segoe UI Symbol",
		"Segoe UI Historic",
		"Webdings",
		"Symbol",
		"Marlett",
		"MT Extra",
		"HoloLens MDL2 Assets",
		"JetBrains Mono",
		"jetbrains mono",
		"Arial",
		"PingFang SC",
	}

	got := FilterSystemFonts(raw)
	want := []string{"Arial", "JetBrains Mono", "PingFang SC"}
	if !slices.Equal(got, want) {
		t.Fatalf("FilterSystemFonts = %v, want %v", got, want)
	}
}

func TestThemeModeAndThemeColorSettings(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	// 默认值校验
	if got := svc.GetThemeMode(); got != DefaultThemeMode {
		t.Fatalf("expected default theme mode %q, got %q", DefaultThemeMode, got)
	}
	if got := svc.GetThemeColor(); got != DefaultThemeColor {
		t.Fatalf("expected default theme color %q, got %q", DefaultThemeColor, got)
	}

	// 规范化与预设校验
	modeCases := map[string]string{
		"":        ThemeModeSystem,
		"system":  ThemeModeSystem,
		" LIGHT ": ThemeModeLight,
		"Dark":    ThemeModeDark,
		"invalid": ThemeModeSystem,
	}
	for in, want := range modeCases {
		if got := NormalizeThemeMode(in); got != want {
			t.Fatalf("NormalizeThemeMode(%q) = %q, want %q", in, got, want)
		}
	}

	colorCases := map[string]string{
		"":         "",
		"  ":       "",
		"system":   "",
		"SYSTEM":   "",
		"#2563EB":  "#2563eb",
		"7C3AED":   "#7c3aed",
		" #0d9488": "#0d9488",
		"#123":     "",
		"#gggggg":  "",
		"red":      "",
	}
	for in, want := range colorCases {
		if got := NormalizeThemeColor(in); got != want {
			t.Fatalf("NormalizeThemeColor(%q) = %q, want %q", in, got, want)
		}
	}

	if !IsPresetThemeColor("#7C3AED") {
		t.Fatalf("expected #7C3AED to be recognized as preset theme color")
	}
	if IsPresetThemeColor("#123456") || IsPresetThemeColor("") {
		t.Fatalf("did not expect #123456 or empty string to be preset theme color")
	}

	// 持久化读写校验
	if err := svc.SaveThemeMode("Dark"); err != nil {
		t.Fatalf("SaveThemeMode failed: %v", err)
	}
	if got := svc.GetThemeMode(); got != ThemeModeDark {
		t.Fatalf("expected saved theme mode %q, got %q", ThemeModeDark, got)
	}

	if err := svc.SaveThemeColor("7C3AED"); err != nil {
		t.Fatalf("SaveThemeColor failed: %v", err)
	}
	if got := svc.GetThemeColor(); got != "#7c3aed" {
		t.Fatalf("expected saved theme color #7c3aed, got %q", got)
	}

	if err := svc.SaveThemeColor("invalid"); err != nil {
		t.Fatalf("SaveThemeColor(invalid) failed: %v", err)
	}
	if got := svc.GetThemeColor(); got != "" {
		t.Fatalf("expected invalid color to reset to empty, got %q", got)
	}
}

func TestLogLevelSettings(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if got := svc.GetLogLevel(); got != DefaultLogLevel {
		t.Fatalf("expected default log level %q, got %q", DefaultLogLevel, got)
	}

	cases := map[string]string{
		"":         LogLevelInfo,
		"debug":    LogLevelDebug,
		" DEBUG ":  LogLevelDebug,
		"INFO":     LogLevelInfo,
		"warn":     LogLevelWarn,
		"WARNING":  LogLevelWarn,
		"Error":    LogLevelError,
		"nonsense": LogLevelInfo,
	}
	for in, want := range cases {
		if got := NormalizeLogLevel(in); got != want {
			t.Fatalf("NormalizeLogLevel(%q) = %q, want %q", in, got, want)
		}
	}

	for _, lvl := range []string{"DEBUG", "warn", "error", "info"} {
		if err := svc.SaveLogLevel(lvl); err != nil {
			t.Fatalf("SaveLogLevel(%q) failed: %v", lvl, err)
		}
		if got := svc.GetLogLevel(); got != NormalizeLogLevel(lvl) {
			t.Fatalf("GetLogLevel() = %q, want %q", got, NormalizeLogLevel(lvl))
		}
	}
}

func TestCheckUpdateOnStartupSetting(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if !svc.GetCheckUpdateOnStartup() {
		t.Fatalf("expected default CheckUpdateOnStartup to be true")
	}

	if err := svc.SaveCheckUpdateOnStartup(false); err != nil {
		t.Fatalf("SaveCheckUpdateOnStartup(false) failed: %v", err)
	}
	if svc.GetCheckUpdateOnStartup() {
		t.Fatalf("expected CheckUpdateOnStartup to be false after saving false")
	}

	if err := svc.SaveCheckUpdateOnStartup(true); err != nil {
		t.Fatalf("SaveCheckUpdateOnStartup(true) failed: %v", err)
	}
	if !svc.GetCheckUpdateOnStartup() {
		t.Fatalf("expected CheckUpdateOnStartup to be true after saving true")
	}
}

func TestCheckPrereleaseUpdatesSetting(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if svc.GetCheckPrereleaseUpdates() {
		t.Fatalf("expected default CheckPrereleaseUpdates to be false")
	}

	if err := svc.SaveCheckPrereleaseUpdates(true); err != nil {
		t.Fatalf("SaveCheckPrereleaseUpdates(true) failed: %v", err)
	}
	if !svc.GetCheckPrereleaseUpdates() {
		t.Fatalf("expected CheckPrereleaseUpdates to be true after saving true")
	}

	if err := svc.SaveCheckPrereleaseUpdates(false); err != nil {
		t.Fatalf("SaveCheckPrereleaseUpdates(false) failed: %v", err)
	}
	if svc.GetCheckPrereleaseUpdates() {
		t.Fatalf("expected CheckPrereleaseUpdates to be false after saving false")
	}
}

func TestPortablePathHelpers(t *testing.T) {
	base := filepath.Join(t.TempDir(), "CarryDock")
	sub := filepath.Join(base, "Apps", "7-Zip")
	parent := filepath.Join(filepath.Dir(base), "SharedApps")

	if IsAbsOrHasVolume("") || IsAbsOrHasVolume(`.\Apps`) || IsAbsOrHasVolume(`..\Shared`) || IsAbsOrHasVolume(".") {
		t.Fatalf("expected relative paths not to be treated as absolute")
	}
	if !IsAbsOrHasVolume(base) {
		t.Fatalf("expected %q to be treated as absolute", base)
	}
	if runtime.GOOS == "windows" {
		if !IsAbsOrHasVolume(`D:Apps`) || !IsAbsOrHasVolume(`\RootDir`) || !IsAbsOrHasVolume(`\\server\share\dir`) {
			t.Fatalf("expected drive-relative, root-slash, and UNC paths to be treated as non-relative on Windows")
		}
	}

	if got := ResolvePath(base, `.\Apps/7-Zip`); got != sub {
		t.Fatalf("ResolvePath(%q, .\\Apps/7-Zip) = %q, want %q", base, got, sub)
	}
	if got := ResolvePath(base, "."); got != base {
		t.Fatalf("ResolvePath(%q, .) = %q, want %q", base, got, base)
	}
	if got := ResolvePath(base, sub); got != sub {
		t.Fatalf("ResolvePath absolute = %q, want %q", got, sub)
	}

	if rel, ok := ToRelativePath(base, sub); !ok || rel != "."+string(filepath.Separator)+filepath.Join("Apps", "7-Zip") {
		t.Fatalf("ToRelativePath(sub) = (%q, %v)", rel, ok)
	}
	if rel, ok := ToRelativePath(base, base); !ok || rel != "." {
		t.Fatalf("ToRelativePath(same) = (%q, %v), want (\".\", true)", rel, ok)
	}
	if rel, ok := ToRelativePath(base, parent); !ok || rel != ".."+string(filepath.Separator)+"SharedApps" {
		t.Fatalf("ToRelativePath(parent) = (%q, %v)", rel, ok)
	}

	// Windows 盘符大小写差异与跨盘符回退校验
	if runtime.GOOS == "windows" {
		vol := filepath.VolumeName(base)
		if len(vol) == 2 && vol[1] == ':' {
			altVol := strings.ToLower(vol)
			if altVol == vol {
				altVol = strings.ToUpper(vol)
			}
			altSub := altVol + sub[len(vol):]
			if rel, ok := ToRelativePath(base, altSub); !ok || rel != `.\Apps\7-Zip` {
				t.Fatalf("ToRelativePath with diff drive case = (%q, %v), want (.\\Apps\\7-Zip, true)", rel, ok)
			}

			otherDrive := "Z:"
			if strings.EqualFold(vol, "Z:") {
				otherDrive = "Y:"
			}
			cross := otherDrive + `\External\Apps`
			if CanRelativize(base, cross) {
				t.Fatalf("expected CanRelativize(%q, %q) = false", base, cross)
			}
			if stored, isRel := FormatPathForMode(base, cross, true); isRel || stored != cross {
				t.Fatalf("expected cross-drive fallback (%q, false), got (%q, %v)", cross, stored, isRel)
			}
		}
	}
}

func TestApplyRelativePathsModeAndAlwaysResolveOnRead(t *testing.T) {
	base := filepath.Join(t.TempDir(), "CarryDock")
	store := storage.NewAtBaseDir(base)
	svc := NewService(store)

	absInstall := filepath.Join(base, "Portable")
	absArchive := filepath.Join(base, "Archives")
	absLog := filepath.Join(base, "logs", "custom.log")
	if err := svc.SaveInstallPath(absInstall); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveArchivePath(absArchive); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLogFilePath(absLog); err != nil {
		t.Fatal(err)
	}

	// 开启相对路径模式，自动转换已设置路径
	mig, err := svc.ApplyRelativePathsMode(true)
	if err != nil {
		t.Fatalf("ApplyRelativePathsMode(true) failed: %v", err)
	}
	if mig.Converted != 3 || len(mig.Unconvertible) != 0 {
		t.Fatalf("unexpected migration result: %+v", mig)
	}
	if got := svc.GetRawInstallPath(); got != "."+string(filepath.Separator)+"Portable" {
		t.Fatalf("GetRawInstallPath() = %q", got)
	}
	if got := svc.GetInstallPath(); got != absInstall {
		t.Fatalf("GetInstallPath() = %q, want %q", got, absInstall)
	}
	if got := svc.GetRawArchivePath(); got != "."+string(filepath.Separator)+"Archives" {
		t.Fatalf("GetRawArchivePath() = %q", got)
	}
	if got := svc.GetArchivePath(); got != absArchive {
		t.Fatalf("GetArchivePath() = %q, want %q", got, absArchive)
	}
	if got := svc.GetRawLogFilePath(); got != "."+string(filepath.Separator)+filepath.Join("logs", "custom.log") {
		t.Fatalf("GetRawLogFilePath() = %q", got)
	}
	if got := svc.GetLogFilePath(); got != absLog {
		t.Fatalf("GetLogFilePath() = %q, want %q", got, absLog)
	}

	// 即使关闭开关，已有相对路径在读取时依然会被正确解析为绝对路径
	if err := svc.SaveUseRelativePaths(false); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetInstallPath(); got != absInstall {
		t.Fatalf("expected GetInstallPath to resolve relative path even when toggle is off, got %q", got)
	}

	// 完整关闭并还原为绝对路径，同时确认未设置的选填路径不会凭空写入
	store2 := storage.NewAtBaseDir(filepath.Join(t.TempDir(), "CarryDock2"))
	svc2 := NewService(store2)
	_ = svc2.SaveInstallPath(filepath.Join(store2.BaseDir(), "Apps"))
	if _, err := svc2.ApplyRelativePathsMode(true); err != nil {
		t.Fatal(err)
	}
	if svc2.GetRawArchivePath() != "" || svc2.GetRawLogFilePath() != "" {
		t.Fatalf("expected unset archive/log paths to stay empty")
	}

	migOff, err := svc.ApplyRelativePathsMode(false)
	if err != nil {
		t.Fatalf("ApplyRelativePathsMode(false) failed: %v", err)
	}
	if migOff.Converted != 3 {
		t.Fatalf("expected 3 restored paths, got %+v", migOff)
	}
	if got := svc.GetRawInstallPath(); got != absInstall {
		t.Fatalf("expected restored absolute install path %q, got %q", absInstall, got)
	}
}

func TestLauncherSettings(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if !svc.GetLauncherEnabled() || svc.GetLauncherHotkey() != DefaultLauncherHotkey {
		t.Fatalf("unexpected default launcher settings: enabled=%v hotkey=%q", svc.GetLauncherEnabled(), svc.GetLauncherHotkey())
	}
	if !svc.GetLauncherHideOnLaunch() || !svc.GetLauncherHideOnBlur() || !svc.GetCloseToTray() {
		t.Fatalf("expected default launcher behavior flags to be true")
	}

	hotkeyCases := map[string]string{
		"alt+space":          "Alt+Space",
		" ctrl + alt + q ":   "Ctrl+Alt+Q",
		"control+shift+f12":  "Ctrl+Shift+F12",
		"win+space":          "Super+Space",
		"cmdorctrl+shift+l":  "CmdOrCtrl+Shift+L",
		"alt+`":              "Alt+`",
		"alt+alt+space":      "Alt+Space",
		"space":              "",
		"Ctrl+Alt":           "",
		"Ctrl+A+B":           "",
		"":                   "",
		"Ctrl+UnknownKey123": "",
	}
	for in, want := range hotkeyCases {
		if got := NormalizeLauncherHotkey(in); got != want {
			t.Fatalf("NormalizeLauncherHotkey(%q) = %q, want %q", in, got, want)
		}
	}

	if err := svc.SaveLauncherEnabled(false); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLauncherHotkey("ctrl+shift+space"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLauncherHideOnLaunch(false); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLauncherHideOnBlur(false); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCloseToTray(false); err != nil {
		t.Fatal(err)
	}

	if svc.GetLauncherEnabled() || svc.GetLauncherHotkey() != "Ctrl+Shift+Space" {
		t.Fatalf("expected persisted launcher enabled=false and hotkey=Ctrl+Shift+Space, got %v / %q", svc.GetLauncherEnabled(), svc.GetLauncherHotkey())
	}
	if svc.GetLauncherHideOnLaunch() || svc.GetLauncherHideOnBlur() || svc.GetCloseToTray() {
		t.Fatalf("expected persisted launcher behavior flags to be false")
	}

	if svc.GetLauncherGridCols() != DefaultLauncherGridCols {
		t.Fatalf("unexpected default gridCols=%d", svc.GetLauncherGridCols())
	}
	if err := svc.SaveLauncherGridCols(8); err != nil {
		t.Fatal(err)
	}
	if svc.GetLauncherGridCols() != 8 {
		t.Fatalf("expected persisted gridCols=8, got %d", svc.GetLauncherGridCols())
	}
}

func TestExternalFolderPrefsLifecycle(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	root := `C:\Users\Demo\Downloads`
	igA := `C:\Users\Demo\Downloads\setupA.exe`
	igB := `C:\Users\Demo\Downloads\setupB.exe`

	if err := svc.UpsertExternalFolderPref(root, "exe", 2, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddExternalFolderIgnoredPaths(root, []string{igA, igB, igA}); err != nil {
		t.Fatal(err)
	}

	pref, ok := svc.GetExternalFolderPref(`c:\users\demo\downloads\`)
	if !ok {
		t.Fatalf("expected saved external folder pref")
	}
	if pref.Mode != "exe" || pref.MaxDepth != 2 || len(pref.IgnoredPaths) != 2 {
		t.Fatalf("unexpected pref: %+v", pref)
	}

	// 导入 setupA 后自动从忽略列表移除
	if err := svc.UpsertExternalFolderPref(root, "exe", 3, []string{igA}); err != nil {
		t.Fatal(err)
	}
	pref, _ = svc.GetExternalFolderPref(root)
	if pref.MaxDepth != 3 || len(pref.IgnoredPaths) != 1 {
		t.Fatalf("expected depth=3 and 1 remaining ignored path, got %+v", pref)
	}

	// 清空忽略列表
	if err := svc.ClearExternalFolderIgnoredPaths(root); err != nil {
		t.Fatal(err)
	}
	pref, _ = svc.GetExternalFolderPref(root)
	if len(pref.IgnoredPaths) != 0 {
		t.Fatalf("expected ignored paths cleared, got %+v", pref.IgnoredPaths)
	}
}

func TestCatalogGitHubTokenEncryptedStorageAndFallback(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	const secret = "github_pat_11ABCDEF_secret_token"
	if err := svc.SaveCatalogGitHubToken("  " + secret + "  "); err != nil {
		t.Fatalf("SaveCatalogGitHubToken failed: %v", err)
	}
	if got := svc.GetCatalogGitHubToken(); got != secret {
		t.Fatalf("GetCatalogGitHubToken = %q, want %q", got, secret)
	}

	rawJSON, err := os.ReadFile(store.FilePath())
	if err != nil {
		t.Fatalf("read app_data.json failed: %v", err)
	}
	if runtime.GOOS == "windows" {
		if strings.Contains(string(rawJSON), secret) {
			t.Fatalf("app_data.json must not contain plaintext GitHub token")
		}
		if !strings.Contains(string(rawJSON), "dpapi:v1:") {
			t.Fatalf("expected app_data.json to store dpapi:v1: protected token, got:\n%s", string(rawJSON))
		}
	}

	// 模拟便携盘迁移到另一台设备导致 DPAPI 密文无法解密：应安全返回空字符串，不得返回密文本身
	if err := store.Set(KeyCatalogGitHubToken, "dpapi:v1:AQIDBAUGBwg="); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetCatalogGitHubToken(); runtime.GOOS == "windows" && got != "" {
		t.Fatalf("expected empty token on undecryptable DPAPI blob, got %q", got)
	}

	// 兼容旧版明文存储读取
	if err := store.Set(KeyCatalogGitHubToken, "ghp_legacy_plain"); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetCatalogGitHubToken(); got != "ghp_legacy_plain" {
		t.Fatalf("expected legacy plaintext token compat, got %q", got)
	}

	// 清空令牌应写空字符串
	if err := svc.SaveCatalogGitHubToken("   "); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetCatalogGitHubToken(); got != "" {
		t.Fatalf("expected cleared token to be empty, got %q", got)
	}
}

func TestAutoStartDefaultsOffAndPersists(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if svc.GetAutoStart() {
		t.Fatal("expected AutoStart to default to false (off)")
	}
	if !svc.GetAutoStartSilent() {
		t.Fatal("expected AutoStartSilent to default to true")
	}
	if err := svc.SaveAutoStart(true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveAutoStartSilent(false); err != nil {
		t.Fatal(err)
	}
	if !svc.GetAutoStart() || svc.GetAutoStartSilent() {
		t.Fatalf("expected saved auto-start settings (true, false), got (%v, %v)", svc.GetAutoStart(), svc.GetAutoStartSilent())
	}
}

func TestCatalogEnabledDefaultsOffAndPersists(t *testing.T) {
	store := storage.NewAtDir(filepath.Join(t.TempDir(), "data"))
	svc := NewService(store)

	if svc.GetCatalogEnabled() {
		t.Fatal("expected CatalogEnabled to default to false (off)")
	}
	if err := svc.SaveCatalogEnabled(true); err != nil {
		t.Fatalf("SaveCatalogEnabled(true) failed: %v", err)
	}
	if !svc.GetCatalogEnabled() {
		t.Fatal("expected CatalogEnabled to persist as true")
	}
	if err := svc.SaveCatalogEnabled(false); err != nil {
		t.Fatalf("SaveCatalogEnabled(false) failed: %v", err)
	}
	if svc.GetCatalogEnabled() {
		t.Fatal("expected CatalogEnabled to persist as false")
	}
}
