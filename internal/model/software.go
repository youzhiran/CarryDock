package model

// SoftwareStatus 表示软件条目的托管状态。
type SoftwareStatus int

const (
	StatusManaged SoftwareStatus = iota
	StatusUnknownInstall
	StatusUnknownArchive
)

// LaunchPreset 表示用户配置的自定义命令行参数快捷启动项，展示在「启动其他程序」菜单中。
type LaunchPreset struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Args           string `json:"args"`
	ExecutablePath string `json:"executablePath,omitempty"`
}

// Software 表示一个绿色软件或未托管目录/归档条目。
// JSON 字段与旧版 Flutter CarryDock 的 software_list.json 保持完全兼容。
type Software struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	InstallPath      string            `json:"installPath"`
	ExecutablePath   string            `json:"executablePath"`
	ArchivePath      string            `json:"archivePath"`
	BackupPath       string            `json:"backupPath"`
	IconPath         string            `json:"iconPath,omitempty"`
	SortOrder        int               `json:"sortOrder"`
	LaunchArgs       string            `json:"launchArgs,omitempty"`
	LaunchEnv        map[string]string `json:"launchEnv,omitempty"`
	PortableData     bool              `json:"portableData,omitempty"`
	PortableDataDir  string            `json:"portableDataDir,omitempty"`
	RunAsAdmin       bool              `json:"runAsAdmin,omitempty"`
	WorkDir          string            `json:"workDir,omitempty"`
	Tags             []string          `json:"tags,omitempty"`
	Notes            string            `json:"notes,omitempty"`
	LaunchCount      int               `json:"launchCount,omitempty"`
	LastLaunchedAt   int64             `json:"lastLaunchedAt,omitempty"`
	AltLaunchArgs    map[string]string `json:"altLaunchArgs,omitempty"`
	LaunchPresets    []LaunchPreset    `json:"launchPresets,omitempty"`
	PathEntries      []string          `json:"pathEntries,omitempty"`
	IsExternal       bool              `json:"isExternal,omitempty"`
	ExternalRoot     string            `json:"externalRoot,omitempty"`
	CustomName       string            `json:"customName,omitempty"`
	CatalogSourceID  string            `json:"catalogSourceId,omitempty"`
	CatalogPackageID string            `json:"catalogPackageId,omitempty"`
	CatalogVersion   string            `json:"catalogVersion,omitempty"`
	PersistPaths     []string          `json:"persistPaths,omitempty"`

	// 以下为运行时状态字段，不持久化到 software_list.json。
	ArchiveExists    bool           `json:"-"`
	InstallExists    bool           `json:"-"`
	ExecutableExists bool           `json:"-"`
	Status           SoftwareStatus `json:"-"`
	IsBackupArchive  bool           `json:"-"`
}
