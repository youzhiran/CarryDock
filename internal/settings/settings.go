package settings

import (
	"cmp"
	"encoding/json"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"carrydock/internal/logger"
	"carrydock/internal/storage"
	"carrydock/internal/winutil"
)

const (
	KeyInstallPath             = "install_path"
	KeyArchivePath             = "archive_path"
	KeyFontFamily              = "font_family"
	KeyMaxExecutableDepth      = "executable_search_max_depth"
	KeyExecutableExtensions    = "executable_extensions"
	KeyDeveloperOptionsEnabled = "developer_options_enabled"
	KeyRemoveNestedFolders     = "remove_nested_folders"
	KeyUseGridLayout           = "use_grid_layout"
	KeyEnableFileLogging       = "enable_file_logging"
	KeyLogFilePath             = "log_file_path"
	KeyLogLevel                = "log_level"
	KeyLanguage                = "language"
	KeyThemeMode               = "theme_mode"
	KeyThemeColor              = "theme_color"
	KeyCheckUpdateOnStartup    = "check_update_on_startup"
	KeyCheckPrereleaseUpdates  = "check_prerelease_updates"
	KeyUseRelativePaths        = "use_relative_paths"
	KeyLauncherEnabled         = "launcher_enabled"
	KeyLauncherHotkey          = "launcher_hotkey"
	KeyLauncherHideOnLaunch    = "launcher_hide_on_launch"
	KeyLauncherHideOnBlur      = "launcher_hide_on_blur"
	KeyCloseToTray             = "close_to_tray"
	KeyAutoStart               = "auto_start"
	KeyAutoStartSilent         = "auto_start_silent"
	KeyLauncherGridCols        = "launcher_grid_cols"
	KeyExternalFolderPrefs     = "external_folder_prefs"
	KeyCatalogEnabled          = "catalog_enabled"
	KeyRetainCatalogArchives   = "retain_catalog_archives"
	KeyCatalogGitHubMirror     = "catalog_github_mirror"
	KeyCatalogGitHubToken      = "catalog_github_token"

	DefaultExecutableSearchMaxDepth = 3
	MinSearchDepth                  = 1
	MaxSearchDepth                  = 20
	DefaultRemoveNestedFolders      = true
	DefaultUseGridLayout            = false
	DefaultEnableFileLogging        = false
	DefaultLanguage                 = "zh_CN"
	DefaultFontFamily               = ""
	DefaultCheckUpdateOnStartup     = true
	DefaultCheckPrereleaseUpdates   = false
	DefaultUseRelativePaths         = false
	DefaultLauncherEnabled          = true
	DefaultLauncherHotkey           = "Alt+Space"
	DefaultLauncherHideOnLaunch     = true
	DefaultLauncherHideOnBlur       = true
	DefaultCloseToTray              = true
	DefaultAutoStart                = false
	DefaultAutoStartSilent          = true
	DefaultLauncherGridCols         = 6
	DefaultCatalogEnabled           = false
	DefaultRetainCatalogArchives    = true
	DefaultCatalogGitHubMirror      = ""
	DefaultCatalogGitHubToken       = ""

	LogLevelDebug   = "debug"
	LogLevelInfo    = "info"
	LogLevelWarn    = "warn"
	LogLevelError   = "error"
	DefaultLogLevel = LogLevelInfo

	ThemeModeSystem   = "system"
	ThemeModeLight    = "light"
	ThemeModeDark     = "dark"
	DefaultThemeMode  = ThemeModeSystem
	DefaultThemeColor = ""
)

// DefaultExecutableExtensions 为默认识别的可执行文件扩展名。
var DefaultExecutableExtensions = []string{"exe", "bat"}

// CommonExecutableExtensions 为扩展名弹窗中的常用候选列表。
var CommonExecutableExtensions = []string{
	"exe", "bat", "cmd", "com", "lnk", "msi", "ps1", "vbs",
}

// DefaultFontPriority 定义默认字体的优先使用顺序：PingFang → 鸿蒙 → 微软雅黑。
var DefaultFontPriority = []string{
	"PingFang SC",
	"PingFang",
	"HarmonyOS Sans SC",
	"HarmonyOS Sans",
	"Microsoft YaHei UI",
	"Microsoft YaHei",
}

// PresetFonts 为界面预设的推荐字体列表（空字符串代表自动默认优先级序列）。
var PresetFonts = []string{
	"", // 自动默认
	"PingFang SC",
	"HarmonyOS Sans SC",
	"Microsoft YaHei UI",
	"Segoe UI",
	"Maple Mono Normal NF CN",
	"SimSun",
	"Arial",
	"Verdana",
}

// PresetThemeColors 为界面预设的主题强调色列表（小写 #rrggbb）。
var PresetThemeColors = []string{
	"#2563eb", // 经典蓝
	"#0284c7", // 天空蓝
	"#0d9488", // 青碧色
	"#16a34a", // 翡翠绿
	"#7c3aed", // 紫罗兰
	"#db2777", // 玫红色
	"#ea580c", // 琥珀橙
	"#dc2626", // 绯红色
}

// PresetLauncherHotkeys 为启动器设置中提供的常用全局快捷键预设。
var PresetLauncherHotkeys = []string{
	"Alt+Space",
	"Ctrl+Alt+Space",
	"Ctrl+Shift+Space",
	"Alt+Q",
	"Ctrl+Alt+L",
}

// excludedSystemFonts 为不适合作为界面文字的纯图标/符号字体（小写键）。
var excludedSystemFonts = map[string]struct{}{
	"marlett":              {},
	"symbol":               {},
	"webdings":             {},
	"wingdings":            {},
	"wingdings 2":          {},
	"wingdings 3":          {},
	"mt extra":             {},
	"hololens mdl2 assets": {},
	"segoe mdl2 assets":    {},
	"segoe fluent icons":   {},
	"segoe ui emoji":       {},
	"segoe ui symbol":      {},
	"segoe ui historic":    {},
}

// ResolveDefaultFont 根据已安装系统字体列表，按 PingFang → 鸿蒙 → 微软雅黑 顺序返回首个可用字体规范名。
func ResolveDefaultFont(installed []string) string {
	lookup := make(map[string]string, len(installed))
	for _, raw := range installed {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := lookup[key]; !exists {
			lookup[key] = name
		}
	}
	for _, cand := range DefaultFontPriority {
		if canonical, ok := lookup[strings.ToLower(cand)]; ok {
			return canonical
		}
	}
	return ""
}

// BuildFontStack 构建用于主题渲染的逗号分隔字体回退链。
// 当 configured 非空时将其置于首位，随后按默认优先顺序附加 PingFang → 鸿蒙 → 微软雅黑（去重）。
func BuildFontStack(configured string) string {
	configured = strings.TrimSpace(configured)
	seen := make(map[string]struct{}, len(DefaultFontPriority)+1)
	stack := make([]string, 0, len(DefaultFontPriority)+1)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		stack = append(stack, name)
	}
	if configured != "" {
		add(configured)
	}
	for _, f := range DefaultFontPriority {
		add(f)
	}
	return strings.Join(stack, ", ")
}

// FilterSystemFonts 过滤不可用于界面排版的 @ 竖排字体及纯符号/图标字体，去重并按名称不区分大小写排序。
func FilterSystemFonts(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" || strings.HasPrefix(name, "@") {
			continue
		}
		key := strings.ToLower(name)
		if _, excluded := excludedSystemFonts[key]; excluded {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})
	return out
}

// SettingsPathMigration 描述切换相对/绝对路径模式时配置项路径的转换统计。
type SettingsPathMigration struct {
	Converted     int
	Unconvertible []string
}

// Service 封装应用各项设置的读取与持久化逻辑，与原版 app_data.json 字段保持一致。
type Service struct {
	store *storage.JSONStorage
}

// NewService 使用指定存储实例创建配置服务；若传入 nil 则使用全局默认存储。
func NewService(store *storage.JSONStorage) *Service {
	if store == nil {
		store = storage.Default()
	}
	return &Service{store: store}
}

// NormalizeExtensions 清洗、去重并排序扩展名列表（不含前导点号）。
func NormalizeExtensions(exts []string) []string {
	seen := make(map[string]struct{}, len(exts))
	out := make([]string, 0, len(exts))
	for _, raw := range exts {
		s := strings.ToLower(strings.TrimSpace(raw))
		s = strings.TrimPrefix(s, ".")
		s = strings.TrimSpace(s)
		if s == "" || strings.ContainsAny(s, `\/:*?"<>| `) {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// NormalizeDepth 将搜索深度限制在合法范围内。
func NormalizeDepth(depth int) int {
	if depth < MinSearchDepth {
		return MinSearchDepth
	}
	if depth > MaxSearchDepth {
		return MaxSearchDepth
	}
	return depth
}

// NormalizeThemeMode 规范化主题模式配置值，非法值回退为跟随系统。
func NormalizeThemeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ThemeModeLight:
		return ThemeModeLight
	case ThemeModeDark:
		return ThemeModeDark
	default:
		return ThemeModeSystem
	}
}

// NormalizeLogLevel 规范化日志输出级别配置值，非法值回退为 info。
func NormalizeLogLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case LogLevelDebug:
		return LogLevelDebug
	case LogLevelInfo:
		return LogLevelInfo
	case LogLevelWarn, "warning":
		return LogLevelWarn
	case LogLevelError:
		return LogLevelError
	default:
		return DefaultLogLevel
	}
}

// NormalizeThemeColor 规范化主题强调色（#rrggbb）；空值或 "system" 返回 "" 表示跟随系统，非法值返回 ""。
func NormalizeThemeColor(color string) string {
	s := strings.ToLower(strings.TrimSpace(color))
	if s == "" || s == ThemeModeSystem {
		return ""
	}
	if !strings.HasPrefix(s, "#") && len(s) == 6 {
		s = "#" + s
	}
	if len(s) != 7 || s[0] != '#' {
		return ""
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isHex := c >= 'a' && c <= 'f'
		if !isDigit && !isHex {
			return ""
		}
	}
	return s
}

// IsPresetThemeColor 判断给定颜色是否属于预设主题强调色。
func IsPresetThemeColor(color string) bool {
	norm := NormalizeThemeColor(color)
	if norm == "" {
		return false
	}
	return slices.Contains(PresetThemeColors, norm)
}

// NormalizeLauncherHotkey 规范化全局快捷键表达式（例如 "ctrl + alt + space" -> "Ctrl+Alt+Space"）。
// 至少需要包含一个修饰键与一个非修饰主键，非法表达式返回空字符串。
func NormalizeLauncherHotkey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "+")
	var mods []string
	seenMods := make(map[string]struct{}, 4)
	var mainKey string

	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			return ""
		}
		lower := strings.ToLower(tok)
		var modName string
		switch lower {
		case "ctrl", "control":
			modName = "Ctrl"
		case "alt", "option":
			modName = "Alt"
		case "shift":
			modName = "Shift"
		case "cmd", "command", "meta", "win", "super":
			modName = "Super"
		case "cmdorctrl":
			modName = "CmdOrCtrl"
		}
		if modName != "" {
			if _, exists := seenMods[modName]; exists {
				continue
			}
			seenMods[modName] = struct{}{}
			mods = append(mods, modName)
			continue
		}
		if mainKey != "" {
			// 仅允许单个主键
			return ""
		}
		mainKey = normalizeHotkeyMainKey(lower)
		if mainKey == "" {
			return ""
		}
	}

	if len(mods) == 0 || mainKey == "" {
		return ""
	}
	return strings.Join(append(mods, mainKey), "+")
}

func normalizeHotkeyMainKey(lower string) string {
	switch lower {
	case "space", "spacebar":
		return "Space"
	case "enter", "return":
		return "Return"
	case "tab":
		return "Tab"
	case "esc", "escape":
		return "Escape"
	case "backspace":
		return "Backspace"
	case "del", "delete":
		return "Delete"
	case "ins", "insert":
		return "Insert"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pageup", "pgup":
		return "PageUp"
	case "pagedown", "pgdn":
		return "PageDown"
	case "up":
		return "Up"
	case "down":
		return "Down"
	case "left":
		return "Left"
	case "right":
		return "Right"
	}
	if len(lower) == 1 {
		ch := lower[0]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			return strings.ToUpper(lower)
		}
		switch ch {
		case ',', '-', '.', '=', ';', '/', '`', '[', '\\', ']', '\'':
			return string(ch)
		}
		return ""
	}
	if strings.HasPrefix(lower, "f") && len(lower) >= 2 && len(lower) <= 3 {
		num := lower[1:]
		allDigits := true
		for i := 0; i < len(num); i++ {
			if num[i] < '0' || num[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return strings.ToUpper(lower)
		}
	}
	return ""
}

// BaseDir 返回相对路径解析所锚定的程序根目录（CarryDock.exe 所在目录）。
func (s *Service) BaseDir() string {
	return s.store.BaseDir()
}

// ResolvePath 将原始路径（绝对或相对）解析为基于程序根目录的运行时路径。
func (s *Service) ResolvePath(raw string) string {
	return ResolvePath(s.BaseDir(), raw)
}

// CanRelativize 判断给定路径是否可转换为相对于程序根目录的路径。
func (s *Service) CanRelativize(raw string) bool {
	return CanRelativize(s.BaseDir(), raw)
}

// FormatPathForStorage 按当前相对路径模式格式化待保存的路径字符串。
func (s *Service) FormatPathForStorage(raw string) (string, bool) {
	return FormatPathForMode(s.BaseDir(), raw, s.GetUseRelativePaths())
}

// ConfigFilePath 返回配置文件绝对路径。
func (s *Service) ConfigFilePath() string {
	return s.store.FilePath()
}

func (s *Service) GetUseRelativePaths() bool {
	v, ok := s.store.GetBool(KeyUseRelativePaths)
	if !ok {
		return DefaultUseRelativePaths
	}
	return v
}

func (s *Service) SaveUseRelativePaths(enabled bool) error {
	return s.store.Set(KeyUseRelativePaths, enabled)
}

// ApplyRelativePathsMode 切换相对路径模式，并批量转换 app_data.json 中已配置的安装/归档/日志路径。
func (s *Service) ApplyRelativePathsMode(enabled bool) (SettingsPathMigration, error) {
	var mig SettingsPathMigration
	updates := map[string]any{
		KeyUseRelativePaths: enabled,
	}

	convertKey := func(key, raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		formatted, isRel := FormatPathForMode(s.BaseDir(), trimmed, enabled)
		updates[key] = formatted
		if enabled && !isRel {
			mig.Unconvertible = append(mig.Unconvertible, formatted)
			return
		}
		if formatted != trimmed {
			mig.Converted++
		}
	}

	convertKey(KeyInstallPath, s.GetRawInstallPath())
	convertKey(KeyArchivePath, s.GetRawArchivePath())
	if rawLog, hasLog := s.store.GetString(KeyLogFilePath); hasLog && strings.TrimSpace(rawLog) != "" {
		convertKey(KeyLogFilePath, rawLog)
	}

	if err := s.store.SetBatch(updates); err != nil {
		return SettingsPathMigration{}, err
	}
	return mig, nil
}

// GetRawInstallPath 返回配置文件中保存的原始安装目录字符串（未解析相对路径）。
func (s *Service) GetRawInstallPath() string {
	v, _ := s.store.GetString(KeyInstallPath)
	return strings.TrimSpace(v)
}

func (s *Service) GetInstallPath() string {
	return s.ResolvePath(s.GetRawInstallPath())
}

func (s *Service) SaveInstallPath(path string) error {
	trimmed := strings.TrimSpace(path)
	if trimmed != "" && s.GetUseRelativePaths() {
		trimmed, _ = FormatPathForMode(s.BaseDir(), trimmed, true)
	}
	return s.store.Set(KeyInstallPath, trimmed)
}

// GetRawArchivePath 返回配置文件中保存的原始归档目录字符串（未解析相对路径）。
func (s *Service) GetRawArchivePath() string {
	v, _ := s.store.GetString(KeyArchivePath)
	return strings.TrimSpace(v)
}

func (s *Service) GetArchivePath() string {
	return s.ResolvePath(s.GetRawArchivePath())
}

func (s *Service) SaveArchivePath(path string) error {
	trimmed := strings.TrimSpace(path)
	if trimmed != "" && s.GetUseRelativePaths() {
		trimmed, _ = FormatPathForMode(s.BaseDir(), trimmed, true)
	}
	return s.store.Set(KeyArchivePath, trimmed)
}

func (s *Service) GetFontFamily() string {
	v, ok := s.store.GetString(KeyFontFamily)
	if !ok {
		return DefaultFontFamily
	}
	return strings.TrimSpace(v)
}

func (s *Service) SaveFontFamily(font string) error {
	return s.store.Set(KeyFontFamily, strings.TrimSpace(font))
}

func (s *Service) GetExecutableSearchMaxDepth() int {
	v, ok := s.store.GetInt(KeyMaxExecutableDepth)
	if !ok || v < MinSearchDepth {
		return DefaultExecutableSearchMaxDepth
	}
	return NormalizeDepth(v)
}

func (s *Service) SaveExecutableSearchMaxDepth(depth int) error {
	return s.store.Set(KeyMaxExecutableDepth, NormalizeDepth(depth))
}

func (s *Service) GetExecutableExtensions() []string {
	raw, ok := s.store.GetStringSlice(KeyExecutableExtensions)
	if !ok {
		return slices.Clone(DefaultExecutableExtensions)
	}
	norm := NormalizeExtensions(raw)
	if len(norm) == 0 {
		return slices.Clone(DefaultExecutableExtensions)
	}
	return norm
}

func (s *Service) SaveExecutableExtensions(exts []string) error {
	norm := NormalizeExtensions(exts)
	if len(norm) == 0 {
		norm = slices.Clone(DefaultExecutableExtensions)
	}
	return s.store.Set(KeyExecutableExtensions, norm)
}

func (s *Service) GetDeveloperOptionsEnabled() bool {
	v, ok := s.store.GetBool(KeyDeveloperOptionsEnabled)
	if !ok {
		return false
	}
	return v
}

func (s *Service) SaveDeveloperOptionsEnabled(enabled bool) error {
	return s.store.Set(KeyDeveloperOptionsEnabled, enabled)
}

func (s *Service) GetRemoveNestedFoldersEnabled() bool {
	v, ok := s.store.GetBool(KeyRemoveNestedFolders)
	if !ok {
		return DefaultRemoveNestedFolders
	}
	return v
}

func (s *Service) SaveRemoveNestedFoldersEnabled(enabled bool) error {
	return s.store.Set(KeyRemoveNestedFolders, enabled)
}

func (s *Service) GetUseGridLayout() bool {
	v, ok := s.store.GetBool(KeyUseGridLayout)
	if !ok {
		return DefaultUseGridLayout
	}
	return v
}

func (s *Service) SaveUseGridLayout(useGrid bool) error {
	return s.store.Set(KeyUseGridLayout, useGrid)
}

func (s *Service) GetEnableFileLogging() bool {
	v, ok := s.store.GetBool(KeyEnableFileLogging)
	if !ok {
		return DefaultEnableFileLogging
	}
	return v
}

func (s *Service) SaveEnableFileLogging(enabled bool) error {
	return s.store.Set(KeyEnableFileLogging, enabled)
}

// GetRawLogFilePath 返回配置文件中显式保存的日志路径（未配置时返回空字符串）。
func (s *Service) GetRawLogFilePath() string {
	v, ok := s.store.GetString(KeyLogFilePath)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func (s *Service) GetLogFilePath() string {
	if raw := s.GetRawLogFilePath(); raw != "" {
		return s.ResolvePath(raw)
	}
	return filepath.Join(filepath.Dir(s.store.FilePath()), "carrydock.log")
}

func (s *Service) SaveLogFilePath(path string) error {
	trimmed := strings.TrimSpace(path)
	if trimmed != "" && s.GetUseRelativePaths() {
		trimmed, _ = FormatPathForMode(s.BaseDir(), trimmed, true)
	}
	return s.store.Set(KeyLogFilePath, trimmed)
}

func (s *Service) GetLogLevel() string {
	v, ok := s.store.GetString(KeyLogLevel)
	if !ok {
		return DefaultLogLevel
	}
	return NormalizeLogLevel(v)
}

func (s *Service) SaveLogLevel(level string) error {
	return s.store.Set(KeyLogLevel, NormalizeLogLevel(level))
}

func (s *Service) GetLanguage() string {
	v, ok := s.store.GetString(KeyLanguage)
	if !ok || strings.TrimSpace(v) == "" {
		return DefaultLanguage
	}
	return strings.TrimSpace(v)
}

func (s *Service) SaveLanguage(lang string) error {
	return s.store.Set(KeyLanguage, strings.TrimSpace(lang))
}

func (s *Service) GetThemeMode() string {
	v, ok := s.store.GetString(KeyThemeMode)
	if !ok {
		return DefaultThemeMode
	}
	return NormalizeThemeMode(v)
}

func (s *Service) SaveThemeMode(mode string) error {
	return s.store.Set(KeyThemeMode, NormalizeThemeMode(mode))
}

func (s *Service) GetThemeColor() string {
	v, ok := s.store.GetString(KeyThemeColor)
	if !ok {
		return DefaultThemeColor
	}
	return NormalizeThemeColor(v)
}

func (s *Service) SaveThemeColor(color string) error {
	return s.store.Set(KeyThemeColor, NormalizeThemeColor(color))
}

func (s *Service) GetCheckUpdateOnStartup() bool {
	v, ok := s.store.GetBool(KeyCheckUpdateOnStartup)
	if !ok {
		return DefaultCheckUpdateOnStartup
	}
	return v
}

func (s *Service) SaveCheckUpdateOnStartup(enabled bool) error {
	return s.store.Set(KeyCheckUpdateOnStartup, enabled)
}

func (s *Service) GetCheckPrereleaseUpdates() bool {
	v, ok := s.store.GetBool(KeyCheckPrereleaseUpdates)
	if !ok {
		return DefaultCheckPrereleaseUpdates
	}
	return v
}

func (s *Service) SaveCheckPrereleaseUpdates(enabled bool) error {
	return s.store.Set(KeyCheckPrereleaseUpdates, enabled)
}

func (s *Service) GetLauncherEnabled() bool {
	v, ok := s.store.GetBool(KeyLauncherEnabled)
	if !ok {
		return DefaultLauncherEnabled
	}
	return v
}

func (s *Service) SaveLauncherEnabled(enabled bool) error {
	return s.store.Set(KeyLauncherEnabled, enabled)
}

func (s *Service) GetLauncherHotkey() string {
	v, ok := s.store.GetString(KeyLauncherHotkey)
	if !ok {
		return DefaultLauncherHotkey
	}
	norm := NormalizeLauncherHotkey(v)
	if norm == "" {
		return DefaultLauncherHotkey
	}
	return norm
}

func (s *Service) SaveLauncherHotkey(hotkey string) error {
	norm := NormalizeLauncherHotkey(hotkey)
	if norm == "" {
		norm = DefaultLauncherHotkey
	}
	return s.store.Set(KeyLauncherHotkey, norm)
}

func (s *Service) GetLauncherHideOnLaunch() bool {
	v, ok := s.store.GetBool(KeyLauncherHideOnLaunch)
	if !ok {
		return DefaultLauncherHideOnLaunch
	}
	return v
}

func (s *Service) SaveLauncherHideOnLaunch(enabled bool) error {
	return s.store.Set(KeyLauncherHideOnLaunch, enabled)
}

func (s *Service) GetLauncherHideOnBlur() bool {
	v, ok := s.store.GetBool(KeyLauncherHideOnBlur)
	if !ok {
		return DefaultLauncherHideOnBlur
	}
	return v
}

func (s *Service) SaveLauncherHideOnBlur(enabled bool) error {
	return s.store.Set(KeyLauncherHideOnBlur, enabled)
}

func (s *Service) GetCloseToTray() bool {
	v, ok := s.store.GetBool(KeyCloseToTray)
	if !ok {
		return DefaultCloseToTray
	}
	return v
}

func (s *Service) SaveCloseToTray(enabled bool) error {
	return s.store.Set(KeyCloseToTray, enabled)
}

func (s *Service) GetLauncherGridCols() int {
	v, ok := s.store.GetInt(KeyLauncherGridCols)
	if !ok {
		return DefaultLauncherGridCols
	}
	if v == 8 {
		return 8
	}
	return DefaultLauncherGridCols
}

func (s *Service) SaveLauncherGridCols(cols int) error {
	norm := DefaultLauncherGridCols
	if cols == 8 {
		norm = 8
	}
	return s.store.Set(KeyLauncherGridCols, norm)
}

// ExternalFolderPref 记录外部文件夹的扫描偏好及维护检查中用户忽略的新增项路径。
type ExternalFolderPref struct {
	RootDir      string   `json:"rootDir"`
	Mode         string   `json:"mode,omitempty"`
	MaxDepth     int      `json:"maxDepth,omitempty"`
	IgnoredPaths []string `json:"ignoredPaths,omitempty"`
}

func normalizeExternalPrefPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

func externalPrefPathKey(p string) string {
	norm := normalizeExternalPrefPath(p)
	if norm == "" {
		return ""
	}
	return strings.ToLower(norm)
}

func normalizeIgnoredPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		norm := normalizeExternalPrefPath(raw)
		if norm == "" {
			continue
		}
		key := strings.ToLower(norm)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, norm)
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})
	return out
}

// GetExternalFolderPrefs 读取全部已保存的外部文件夹扫描偏好与忽略列表。
func (s *Service) GetExternalFolderPrefs() []ExternalFolderPref {
	raw, ok := s.store.GetRaw(KeyExternalFolderPrefs)
	if !ok || raw == nil {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var prefs []ExternalFolderPref
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nil
	}
	out := make([]ExternalFolderPref, 0, len(prefs))
	seen := make(map[string]struct{}, len(prefs))
	for _, pref := range prefs {
		root := normalizeExternalPrefPath(pref.RootDir)
		key := strings.ToLower(root)
		if root == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		pref.RootDir = root
		pref.Mode = strings.ToLower(strings.TrimSpace(pref.Mode))
		pref.IgnoredPaths = normalizeIgnoredPaths(pref.IgnoredPaths)
		out = append(out, pref)
	}
	return out
}

// GetExternalFolderPref 按目录路径查找指定外部文件夹的扫描偏好。
func (s *Service) GetExternalFolderPref(rootDir string) (ExternalFolderPref, bool) {
	targetKey := externalPrefPathKey(rootDir)
	if targetKey == "" {
		return ExternalFolderPref{}, false
	}
	for _, pref := range s.GetExternalFolderPrefs() {
		if externalPrefPathKey(pref.RootDir) == targetKey {
			return pref, true
		}
	}
	return ExternalFolderPref{}, false
}

// SaveExternalFolderPrefs 保存全部外部文件夹偏好列表。
func (s *Service) SaveExternalFolderPrefs(prefs []ExternalFolderPref) error {
	clean := make([]ExternalFolderPref, 0, len(prefs))
	seen := make(map[string]struct{}, len(prefs))
	for _, pref := range prefs {
		root := normalizeExternalPrefPath(pref.RootDir)
		key := strings.ToLower(root)
		if root == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		pref.RootDir = root
		pref.Mode = strings.ToLower(strings.TrimSpace(pref.Mode))
		pref.IgnoredPaths = normalizeIgnoredPaths(pref.IgnoredPaths)
		clean = append(clean, pref)
	}
	if len(clean) == 0 {
		return s.store.Set(KeyExternalFolderPrefs, nil)
	}
	return s.store.Set(KeyExternalFolderPrefs, clean)
}

// UpsertExternalFolderPref 更新或新增外部文件夹的扫描模式与深度，并可顺便从忽略列表中移除已导入路径。
func (s *Service) UpsertExternalFolderPref(rootDir, mode string, maxDepth int, unignorePaths []string) error {
	root := normalizeExternalPrefPath(rootDir)
	targetKey := externalPrefPathKey(root)
	if targetKey == "" {
		return nil
	}
	unignoreSet := make(map[string]struct{}, len(unignorePaths))
	for _, p := range unignorePaths {
		if k := externalPrefPathKey(p); k != "" {
			unignoreSet[k] = struct{}{}
		}
	}
	prefs := s.GetExternalFolderPrefs()
	found := false
	for i := range prefs {
		if externalPrefPathKey(prefs[i].RootDir) == targetKey {
			prefs[i].RootDir = root
			if m := strings.ToLower(strings.TrimSpace(mode)); m != "" {
				prefs[i].Mode = m
			}
			if maxDepth > 0 {
				prefs[i].MaxDepth = maxDepth
			}
			if len(unignoreSet) > 0 && len(prefs[i].IgnoredPaths) > 0 {
				kept := make([]string, 0, len(prefs[i].IgnoredPaths))
				for _, ig := range prefs[i].IgnoredPaths {
					if _, drop := unignoreSet[externalPrefPathKey(ig)]; !drop {
						kept = append(kept, ig)
					}
				}
				prefs[i].IgnoredPaths = kept
			}
			found = true
			break
		}
	}
	if !found {
		prefs = append(prefs, ExternalFolderPref{
			RootDir:  root,
			Mode:     strings.ToLower(strings.TrimSpace(mode)),
			MaxDepth: maxDepth,
		})
	}
	return s.SaveExternalFolderPrefs(prefs)
}

// AddExternalFolderIgnoredPaths 将若干候选路径加入指定外部文件夹的维护忽略列表。
func (s *Service) AddExternalFolderIgnoredPaths(rootDir string, paths []string) error {
	root := normalizeExternalPrefPath(rootDir)
	targetKey := externalPrefPathKey(root)
	if targetKey == "" || len(paths) == 0 {
		return nil
	}
	prefs := s.GetExternalFolderPrefs()
	found := false
	for i := range prefs {
		if externalPrefPathKey(prefs[i].RootDir) == targetKey {
			prefs[i].IgnoredPaths = normalizeIgnoredPaths(append(prefs[i].IgnoredPaths, paths...))
			found = true
			break
		}
	}
	if !found {
		prefs = append(prefs, ExternalFolderPref{
			RootDir:      root,
			IgnoredPaths: normalizeIgnoredPaths(paths),
		})
	}
	return s.SaveExternalFolderPrefs(prefs)
}

// ClearExternalFolderIgnoredPaths 清空指定外部文件夹的忽略列表。
func (s *Service) ClearExternalFolderIgnoredPaths(rootDir string) error {
	targetKey := externalPrefPathKey(rootDir)
	if targetKey == "" {
		return nil
	}
	prefs := s.GetExternalFolderPrefs()
	changed := false
	for i := range prefs {
		if externalPrefPathKey(prefs[i].RootDir) == targetKey && len(prefs[i].IgnoredPaths) > 0 {
			prefs[i].IgnoredPaths = nil
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}
	return s.SaveExternalFolderPrefs(prefs)
}

// GetCatalogEnabled 返回是否启用实验室中的软件库功能（默认关闭）。
func (s *Service) GetCatalogEnabled() bool {
	v, ok := s.store.GetBool(KeyCatalogEnabled)
	if !ok {
		return DefaultCatalogEnabled
	}
	return v
}

// SaveCatalogEnabled 保存实验室中软件库功能的启用状态。
func (s *Service) SaveCatalogEnabled(enabled bool) error {
	return s.store.Set(KeyCatalogEnabled, enabled)
}

// GetRetainCatalogArchives 返回软件库在线安装后是否将下载的源压缩包保留到归档目录。
func (s *Service) GetRetainCatalogArchives() bool {
	v, ok := s.store.GetBool(KeyRetainCatalogArchives)
	if !ok {
		return DefaultRetainCatalogArchives
	}
	return v
}

// SaveRetainCatalogArchives 保存软件库在线安装后保留源压缩包的开关状态。
func (s *Service) SaveRetainCatalogArchives(enabled bool) error {
	return s.store.Set(KeyRetainCatalogArchives, enabled)
}

// NormalizeCatalogGitHubMirror 规范化 GitHub 镜像前缀 URL（允许为空；非空时保证以 / 结尾且为 http/https）。
func NormalizeCatalogGitHubMirror(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return ""
	}
	if !strings.HasSuffix(trimmed, "/") {
		trimmed += "/"
	}
	return trimmed
}

// ApplyGitHubMirror 当配置了镜像前缀时，对 GitHub 域名下载链接自动拼接加速前缀。
func ApplyGitHubMirror(rawURL, mirrorPrefix string) string {
	cleanURL := strings.TrimSpace(rawURL)
	mirror := NormalizeCatalogGitHubMirror(mirrorPrefix)
	if cleanURL == "" || mirror == "" {
		return cleanURL
	}
	u, err := url.Parse(cleanURL)
	if err != nil {
		return cleanURL
	}
	switch strings.ToLower(u.Hostname()) {
	case "github.com", "raw.githubusercontent.com", "codeload.github.com", "objects.githubusercontent.com":
		return mirror + cleanURL
	default:
		return cleanURL
	}
}

// GetCatalogGitHubMirror 返回用户配置的 GitHub 镜像前缀（为空表示直连）。
func (s *Service) GetCatalogGitHubMirror() string {
	v, ok := s.store.GetString(KeyCatalogGitHubMirror)
	if !ok {
		return DefaultCatalogGitHubMirror
	}
	return NormalizeCatalogGitHubMirror(v)
}

// SaveCatalogGitHubMirror 保存用户配置的 GitHub 镜像前缀。
func (s *Service) SaveCatalogGitHubMirror(mirror string) error {
	return s.store.Set(KeyCatalogGitHubMirror, NormalizeCatalogGitHubMirror(mirror))
}

// GetCatalogGitHubToken 返回用户可选配置的 GitHub API Token（用于提升 Release 更新检测限额）。
// 若配置以 Windows DPAPI 密文存储则自动解密；解密失败（例如便携盘迁移至其他设备/用户）时安全返回空字符串并记录告警。
func (s *Service) GetCatalogGitHubToken() string {
	v, ok := s.store.GetString(KeyCatalogGitHubToken)
	if !ok {
		return DefaultCatalogGitHubToken
	}
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return ""
	}
	if winutil.IsProtectedSecret(trimmed) {
		plain, err := winutil.UnprotectSecret(trimmed)
		if err != nil {
			logger.Warn("无法解密已保存的 GitHub API Token（可能来自其他 Windows 用户或设备），将按匿名访问处理: %v", err)
			return ""
		}
		return strings.TrimSpace(plain)
	}
	return trimmed
}

// SaveCatalogGitHubToken 保存用户配置的 GitHub API Token（在 Windows 上使用当前用户 DPAPI 加密后落盘）。
func (s *Service) SaveCatalogGitHubToken(token string) error {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return s.store.Set(KeyCatalogGitHubToken, "")
	}
	protected, err := winutil.ProtectSecret(trimmed)
	if err != nil {
		return err
	}
	return s.store.Set(KeyCatalogGitHubToken, protected)
}

// GetAutoStart 返回是否启用开机自启动（默认关闭）。
func (s *Service) GetAutoStart() bool {
	v, ok := s.store.GetBool(KeyAutoStart)
	if !ok {
		return DefaultAutoStart
	}
	return v
}

// SaveAutoStart 保存开机自启动开关状态。
func (s *Service) SaveAutoStart(enabled bool) error {
	return s.store.Set(KeyAutoStart, enabled)
}

// GetAutoStartSilent 返回开机自启时是否静默启动到系统托盘（默认开启）。
func (s *Service) GetAutoStartSilent() bool {
	v, ok := s.store.GetBool(KeyAutoStartSilent)
	if !ok {
		return DefaultAutoStartSilent
	}
	return v
}

// SaveAutoStartSilent 保存开机静默启动到系统托盘开关状态。
func (s *Service) SaveAutoStartSilent(silent bool) error {
	return s.store.Set(KeyAutoStartSilent, silent)
}
