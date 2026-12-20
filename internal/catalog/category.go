package catalog

import (
	"slices"
	"strings"
)

// 标准分类标识常量（兼容原生 catalog.json 的英文分类值，UI 层按当前语言做本地化展示）。
const (
	CategoryDevelopment = "Development"
	CategoryCLI         = "CLI"
	CategoryNetwork     = "Network"
	CategoryMedia       = "Media"
	CategorySystem      = "System"
	CategoryUtility     = "Utility"
	CategoryArchive     = "Archive"
	CategoryEditor      = "Editor"
	CategorySecurity    = "Security"
	CategoryGame        = "Game"
)

// knownPackageCategories 覆盖 Scoop Main/Extras 等常见高频便携软件的精确分类映射。
var knownPackageCategories = map[string]string{
	// Development
	"git":               CategoryDevelopment,
	"gh":                CategoryDevelopment,
	"glab":              CategoryDevelopment,
	"go":                CategoryDevelopment,
	"nodejs":            CategoryDevelopment,
	"nodejs-lts":        CategoryDevelopment,
	"bun":               CategoryDevelopment,
	"deno":              CategoryDevelopment,
	"python":            CategoryDevelopment,
	"uv":                CategoryDevelopment,
	"poetry":            CategoryDevelopment,
	"miniconda3":        CategoryDevelopment,
	"rustup":            CategoryDevelopment,
	"rust":              CategoryDevelopment,
	"zig":               CategoryDevelopment,
	"gcc":               CategoryDevelopment,
	"mingw":             CategoryDevelopment,
	"llvm":              CategoryDevelopment,
	"cmake":             CategoryDevelopment,
	"ninja":             CategoryDevelopment,
	"make":              CategoryDevelopment,
	"maven":             CategoryDevelopment,
	"gradle":            CategoryDevelopment,
	"openjdk":           CategoryDevelopment,
	"temurin-jdk":       CategoryDevelopment,
	"dotnet-sdk":        CategoryDevelopment,
	"php":               CategoryDevelopment,
	"composer":          CategoryDevelopment,
	"ruby":              CategoryDevelopment,
	"perl":              CategoryDevelopment,
	"lua":               CategoryDevelopment,
	"flutter":           CategoryDevelopment,
	"adb":               CategoryDevelopment,
	"scrcpy":            CategoryDevelopment,
	"vscode":            CategoryDevelopment,
	"vscodium":          CategoryDevelopment,
	"zed":               CategoryDevelopment,
	"sublime-text":      CategoryDevelopment,
	"neovim":            CategoryDevelopment,
	"vim":               CategoryDevelopment,
	"helix":             CategoryDevelopment,
	"emacs":             CategoryDevelopment,
	"cursor":            CategoryDevelopment,
	"jetbrains-toolbox": CategoryDevelopment,
	"idea":              CategoryDevelopment,
	"goland":            CategoryDevelopment,
	"pycharm":           CategoryDevelopment,
	"webstorm":          CategoryDevelopment,
	"clion":             CategoryDevelopment,
	"rider":             CategoryDevelopment,
	"datagrip":          CategoryDevelopment,
	"dbeaver":           CategoryDevelopment,
	"heidisql":          CategoryDevelopment,
	"sqlite":            CategoryDevelopment,
	"sqlitebrowser":     CategoryDevelopment,
	"postman":           CategoryDevelopment,
	"insomnia":          CategoryDevelopment,
	"bruno":             CategoryDevelopment,
	"hoppscotch":        CategoryDevelopment,
	"docker":            CategoryDevelopment,
	"kubectl":           CategoryDevelopment,
	"helm":              CategoryDevelopment,
	"k9s":               CategoryDevelopment,
	"terraform":         CategoryDevelopment,
	"lazygit":           CategoryDevelopment,
	"gitui":             CategoryDevelopment,
	"delta":             CategoryDevelopment,
	"difftastic":        CategoryDevelopment,
	"fork":              CategoryDevelopment,
	"sourcetree":        CategoryDevelopment,
	"tortoisegit":       CategoryDevelopment,
	"meld":              CategoryDevelopment,
	"winmerge":          CategoryDevelopment,
	"beyondcompare":     CategoryDevelopment,
	"linqpad":           CategoryDevelopment,
	"ilspy":             CategoryDevelopment,
	"dnspy":             CategoryDevelopment,
	"x64dbg":            CategoryDevelopment,
	"ghidra":            CategoryDevelopment,
	"jq":                CategoryDevelopment,
	"yq":                CategoryDevelopment,
	"protobuf":          CategoryDevelopment,
	"pnpm":              CategoryDevelopment,
	"yarn":              CategoryDevelopment,
	"nvm":               CategoryDevelopment,
	"fnm":               CategoryDevelopment,
	"mise":              CategoryDevelopment,

	// CLI & Terminal
	"ripgrep":          CategoryCLI,
	"fd":               CategoryCLI,
	"fzf":              CategoryCLI,
	"bat":              CategoryCLI,
	"eza":              CategoryCLI,
	"lsd":              CategoryCLI,
	"zoxide":           CategoryCLI,
	"starship":         CategoryCLI,
	"oh-my-posh":       CategoryCLI,
	"pwsh":             CategoryCLI,
	"nu":               CategoryCLI,
	"nushell":          CategoryCLI,
	"busybox":          CategoryCLI,
	"coreutils":        CategoryCLI,
	"gow":              CategoryCLI,
	"unxutils":         CategoryCLI,
	"less":             CategoryCLI,
	"sed":              CategoryCLI,
	"gawk":             CategoryCLI,
	"grep":             CategoryCLI,
	"findutils":        CategoryCLI,
	"tree":             CategoryCLI,
	"dust":             CategoryCLI,
	"duf":              CategoryCLI,
	"btop":             CategoryCLI,
	"bottom":           CategoryCLI,
	"procs":            CategoryCLI,
	"hyperfine":        CategoryCLI,
	"tokei":            CategoryCLI,
	"tealdeer":         CategoryCLI,
	"tldr":             CategoryCLI,
	"yazi":             CategoryCLI,
	"lf":               CategoryCLI,
	"ranger":           CategoryCLI,
	"mc":               CategoryCLI,
	"windows-terminal": CategoryCLI,
	"wezterm":          CategoryCLI,
	"alacritty":        CategoryCLI,
	"rio":              CategoryCLI,
	"tabby":            CategoryCLI,
	"hyper":            CategoryCLI,
	"conemu":           CategoryCLI,
	"cmder":            CategoryCLI,
	"clink":            CategoryCLI,
	"gsudo":            CategoryCLI,
	"sudo":             CategoryCLI,

	// Network
	"curl":            CategoryNetwork,
	"wget":            CategoryNetwork,
	"aria2":           CategoryNetwork,
	"motrix":          CategoryNetwork,
	"qbittorrent":     CategoryNetwork,
	"transmission":    CategoryNetwork,
	"deluge":          CategoryNetwork,
	"yt-dlp":          CategoryNetwork,
	"youtube-dl":      CategoryNetwork,
	"gallery-dl":      CategoryNetwork,
	"rclone":          CategoryNetwork,
	"syncthing":       CategoryNetwork,
	"filezilla":       CategoryNetwork,
	"winscp":          CategoryNetwork,
	"cyberduck":       CategoryNetwork,
	"putty":           CategoryNetwork,
	"mobaxterm":       CategoryNetwork,
	"termius":         CategoryNetwork,
	"openssh":         CategoryNetwork,
	"mosh":            CategoryNetwork,
	"wireshark":       CategoryNetwork,
	"nmap":            CategoryNetwork,
	"iperf3":          CategoryNetwork,
	"mtr":             CategoryNetwork,
	"nexttrace":       CategoryNetwork,
	"gping":           CategoryNetwork,
	"bandwhich":       CategoryNetwork,
	"frp":             CategoryNetwork,
	"ngrok":           CategoryNetwork,
	"cloudflared":     CategoryNetwork,
	"tailscale":       CategoryNetwork,
	"wireguard":       CategoryNetwork,
	"clash-verge":     CategoryNetwork,
	"clash-verge-rev": CategoryNetwork,
	"mihomo":          CategoryNetwork,
	"sing-box":        CategoryNetwork,
	"v2rayn":          CategoryNetwork,
	"nekoray":         CategoryNetwork,
	"fiddler":         CategoryNetwork,
	"charles":         CategoryNetwork,
	"mitmproxy":       CategoryNetwork,
	"proxifier":       CategoryNetwork,
	"firefox":         CategoryNetwork,
	"googlechrome":    CategoryNetwork,
	"chromium":        CategoryNetwork,
	"brave":           CategoryNetwork,
	"vivaldi":         CategoryNetwork,
	"librewolf":       CategoryNetwork,
	"waterfox":        CategoryNetwork,
	"tor-browser":     CategoryNetwork,
	"thunderbird":     CategoryNetwork,
	"telegram":        CategoryNetwork,
	"discord":         CategoryNetwork,
	"slack":           CategoryNetwork,
	"localsend":       CategoryNetwork,
	"rustdesk":        CategoryNetwork,
	"anydesk":         CategoryNetwork,
	"parsec":          CategoryNetwork,
	"moonlight":       CategoryNetwork,
	"sunshine":        CategoryNetwork,
	"caddy":           CategoryNetwork,
	"nginx":           CategoryNetwork,
	"httpie":          CategoryNetwork,
	"xh":              CategoryNetwork,

	// Media & Graphics
	"ffmpeg":          CategoryMedia,
	"vlc":             CategoryMedia,
	"mpv":             CategoryMedia,
	"potplayer":       CategoryMedia,
	"mpc-hc":          CategoryMedia,
	"mpc-be":          CategoryMedia,
	"foobar2000":      CategoryMedia,
	"aimp":            CategoryMedia,
	"musicbee":        CategoryMedia,
	"audacity":        CategoryMedia,
	"spotify":         CategoryMedia,
	"obs-studio":      CategoryMedia,
	"handbrake":       CategoryMedia,
	"shutter-encoder": CategoryMedia,
	"mkvtoolnix":      CategoryMedia,
	"losslesscut":     CategoryMedia,
	"shotcut":         CategoryMedia,
	"kdenlive":        CategoryMedia,
	"olive":           CategoryMedia,
	"blender":         CategoryMedia,
	"gimp":            CategoryMedia,
	"inkscape":        CategoryMedia,
	"krita":           CategoryMedia,
	"paint.net":       CategoryMedia,
	"darktable":       CategoryMedia,
	"rawtherapee":     CategoryMedia,
	"imagemagick":     CategoryMedia,
	"graphicsmagick":  CategoryMedia,
	"exiftool":        CategoryMedia,
	"irfanview":       CategoryMedia,
	"xnviewmp":        CategoryMedia,
	"faststone":       CategoryMedia,
	"imageglass":      CategoryMedia,
	"nomacs":          CategoryMedia,
	"honeyview":       CategoryMedia,
	"bandiview":       CategoryMedia,
	"jpegview":        CategoryMedia,
	"sharex":          CategoryMedia,
	"flameshot":       CategoryMedia,
	"snipaste":        CategoryMedia,
	"pixpin":          CategoryMedia,
	"screentogif":     CategoryMedia,
	"upscayl":         CategoryMedia,
	"mediainfo":       CategoryMedia,
	"mediainfo-gui":   CategoryMedia,
	"sox":             CategoryMedia,
	"optipng":         CategoryMedia,
	"oxipng":          CategoryMedia,
	"pngquant":        CategoryMedia,
	"webp":            CategoryMedia,

	// System
	"sysinternals":    CategorySystem,
	"processhacker":   CategorySystem,
	"systeminformer":  CategorySystem,
	"procexp":         CategorySystem,
	"procmon":         CategorySystem,
	"autoruns":        CategorySystem,
	"hwinfo":          CategorySystem,
	"hwmonitor":       CategorySystem,
	"cpu-z":           CategorySystem,
	"gpu-z":           CategorySystem,
	"crystaldiskinfo": CategorySystem,
	"crystaldiskmark": CategorySystem,
	"aida64":          CategorySystem,
	"rufus":           CategorySystem,
	"ventoy":          CategorySystem,
	"balenaetcher":    CategorySystem,
	"wiztree":         CategorySystem,
	"windirstat":      CategorySystem,
	"treesizefree":    CategorySystem,
	"spacesniffer":    CategorySystem,
	"bleachbit":       CategorySystem,
	"geekuninstaller": CategorySystem,
	"bcuninstaller":   CategorySystem,
	"ddu":             CategorySystem,
	"nvcleanstall":    CategorySystem,
	"msi-afterburner": CategorySystem,
	"fancontrol":      CategorySystem,
	"powertoys":       CategorySystem,
	"windhawk":        CategorySystem,
	"translucenttb":   CategorySystem,
	"explorerpatcher": CategorySystem,
	"winaero-tweaker": CategorySystem,
	"shut-up-10":      CategorySystem,
	"dismplusplus":    CategorySystem,
	"sandboxie-plus":  CategorySystem,
	"virtualbox":      CategorySystem,
	"qemu":            CategorySystem,
	"nssm":            CategorySystem,
	"winsw":           CategorySystem,
	"fastfetch":       CategorySystem,
	"neofetch":        CategorySystem,
	"wingetui":        CategorySystem,
	"unigetui":        CategorySystem,
	"monitorian":      CategorySystem,
	"twinkle-tray":    CategorySystem,
	"ear-trumpet":     CategorySystem,

	// Archive & Backup
	"7zip":         CategoryArchive,
	"7zip-zstd":    CategoryArchive,
	"nanazip":      CategoryArchive,
	"peazip":       CategoryArchive,
	"bandizip":     CategoryArchive,
	"winrar":       CategoryArchive,
	"unrar":        CategoryArchive,
	"zstd":         CategoryArchive,
	"gzip":         CategoryArchive,
	"bzip2":        CategoryArchive,
	"xz":           CategoryArchive,
	"lz4":          CategoryArchive,
	"brotli":       CategoryArchive,
	"tar":          CategoryArchive,
	"unzip":        CategoryArchive,
	"zip":          CategoryArchive,
	"ouch":         CategoryArchive,
	"restic":       CategoryArchive,
	"kopia":        CategoryArchive,
	"duplicati":    CategoryArchive,
	"freefilesync": CategoryArchive,
	"teracopy":     CategoryArchive,
	"fastcopy":     CategoryArchive,

	// Editor & Office
	"notepadplusplus": CategoryEditor,
	"notepad3":        CategoryEditor,
	"notepad4":        CategoryEditor,
	"notepadnext":     CategoryEditor,
	"obsidian":        CategoryEditor,
	"logseq":          CategoryEditor,
	"joplin":          CategoryEditor,
	"siyuan":          CategoryEditor,
	"typora":          CategoryEditor,
	"marktext":        CategoryEditor,
	"zettlr":          CategoryEditor,
	"libreoffice":     CategoryEditor,
	"onlyoffice":      CategoryEditor,
	"sumatrapdf":      CategoryEditor,
	"okular":          CategoryEditor,
	"pdf24":           CategoryEditor,
	"pdfarranger":     CategoryEditor,
	"qpdf":            CategoryEditor,
	"poppler":         CategoryEditor,
	"pandoc":          CategoryEditor,
	"typst":           CategoryEditor,
	"miktex":          CategoryEditor,
	"texlive":         CategoryEditor,
	"calibre":         CategoryEditor,
	"anki":            CategoryEditor,
	"draw.io":         CategoryEditor,
	"xmind":           CategoryEditor,
	"freemind":        CategoryEditor,
	"zotero":          CategoryEditor,
	"jabref":          CategoryEditor,
	"hxd":             CategoryEditor,
	"imhex":           CategoryEditor,

	// Security & Privacy
	"keepass":       CategorySecurity,
	"keepassxc":     CategorySecurity,
	"bitwarden":     CategorySecurity,
	"bitwarden-cli": CategorySecurity,
	"1password-cli": CategorySecurity,
	"veracrypt":     CategorySecurity,
	"cryptomator":   CategorySecurity,
	"gnupg":         CategorySecurity,
	"gpg4win":       CategorySecurity,
	"age":           CategorySecurity,
	"sops":          CategorySecurity,
	"openssl":       CategorySecurity,
	"mkcert":        CategorySecurity,
	"step":          CategorySecurity,
	"clamav":        CategorySecurity,
	"rhash":         CategorySecurity,
	"hashmyfiles":   CategorySecurity,

	// Utility
	"everything":          CategoryUtility,
	"everything-alpha":    CategoryUtility,
	"listary":             CategoryUtility,
	"flow-launcher":       CategoryUtility,
	"wox":                 CategoryUtility,
	"utools":              CategoryUtility,
	"keypirinha":          CategoryUtility,
	"autohotkey":          CategoryUtility,
	"ditto":               CategoryUtility,
	"copyq":               CategoryUtility,
	"quicklook":           CategoryUtility,
	"doublecmd":           CategoryUtility,
	"totalcommander":      CategoryUtility,
	"xyplorer":            CategoryUtility,
	"onecommander":        CategoryUtility,
	"files":               CategoryUtility,
	"q-dir":               CategoryUtility,
	"bulk-rename-utility": CategoryUtility,
	"ant-renamer":         CategoryUtility,
	"czkawka":             CategoryUtility,
	"dupeguru":            CategoryUtility,
	"fclones":             CategoryUtility,
	"pot":                 CategoryUtility,
	"goldendict-ng":       CategoryUtility,
	"spacedesk":           CategoryUtility,
	"barrier":             CategoryUtility,
	"input-leap":          CategoryUtility,
	"deskflow":            CategoryUtility,

	// Game
	"steam":         CategoryGame,
	"playnite":      CategoryGame,
	"heroic":        CategoryGame,
	"prismlauncher": CategoryGame,
	"hmcl":          CategoryGame,
	"retroarch":     CategoryGame,
	"dolphin":       CategoryGame,
	"ppsspp":        CategoryGame,
	"pcsx2":         CategoryGame,
	"rpcs3":         CategoryGame,
	"ryujinx":       CategoryGame,
	"cemu":          CategoryGame,
	"mgba":          CategoryGame,
	"desmume":       CategoryGame,
	"melonds":       CategoryGame,
	"dosbox":        CategoryGame,
	"dosbox-x":      CategoryGame,
	"scummvm":       CategoryGame,
	"godot":         CategoryGame,
	"godot-mono":    CategoryGame,
	"love":          CategoryGame,
	"itch":          CategoryGame,
}

type categoryRule struct {
	category string
	phrases  []weightedTerm
	tokens   []weightedTerm
}

type weightedTerm struct {
	term   string
	weight int
}

var categoryRules = []categoryRule{
	{
		category: CategoryArchive,
		phrases: []weightedTerm{
			{"file archiver", 6},
			{"archive manager", 6},
			{"data compression", 5},
			{"file compression", 5},
			{"backup tool", 5},
			{"backup software", 5},
			{"file synchronization", 4},
			{"file sync", 4},
			{"folder sync", 4},
		},
		tokens: []weightedTerm{
			{"archiver", 5},
			{"archive", 3},
			{"compress", 4},
			{"compression", 4},
			{"decompressor", 5},
			{"unzip", 5},
			{"unrar", 5},
			{"7z", 4},
			{"zstd", 4},
			{"tarball", 4},
			{"backup", 4},
		},
	},
	{
		category: CategorySecurity,
		phrases: []weightedTerm{
			{"password manager", 7},
			{"disk encryption", 6},
			{"file encryption", 6},
			{"two-factor", 5},
			{"2fa", 5},
			{"certificate authority", 5},
			{"tls certificate", 5},
			{"secret manager", 5},
			{"malware scanner", 6},
			{"antivirus", 6},
		},
		tokens: []weightedTerm{
			{"password", 4},
			{"passwords", 4},
			{"encrypt", 4},
			{"encryption", 5},
			{"decrypt", 4},
			{"cryptography", 5},
			{"crypto", 3},
			{"gpg", 5},
			{"pgp", 5},
			{"tls", 3},
			{"ssl", 3},
			{"x509", 4},
			{"authenticator", 5},
			{"totp", 5},
			{"keychain", 5},
			{"vault", 3},
			{"antivirus", 6},
			{"checksum", 4},
			{"firewall", 5},
		},
	},
	{
		category: CategoryGame,
		phrases: []weightedTerm{
			{"game engine", 6},
			{"game launcher", 6},
			{"minecraft launcher", 7},
			{"console emulator", 6},
			{"nintendo", 5},
			{"playstation", 5},
			{"game boy", 6},
			{"retro gaming", 6},
		},
		tokens: []weightedTerm{
			{"game", 4},
			{"games", 4},
			{"gaming", 5},
			{"emulator", 5},
			{"emulation", 5},
			{"minecraft", 6},
			{"chess", 5},
			{"arcade", 5},
			{"roguelike", 6},
			{"godot", 5},
			{"rom", 3},
		},
	},
	{
		category: CategoryMedia,
		phrases: []weightedTerm{
			{"video player", 6},
			{"media player", 6},
			{"music player", 6},
			{"audio player", 6},
			{"audio editor", 6},
			{"video editor", 6},
			{"image viewer", 6},
			{"image editor", 6},
			{"photo editor", 6},
			{"screen recorder", 6},
			{"screen capture", 6},
			{"screenshot tool", 6},
			{"vector graphics", 6},
			{"3d modeling", 6},
			{"pixel art", 6},
			{"raw photo", 5},
			{"video converter", 6},
			{"audio converter", 6},
		},
		tokens: []weightedTerm{
			{"video", 3},
			{"audio", 3},
			{"music", 4},
			{"player", 3},
			{"media", 3},
			{"multimedia", 5},
			{"ffmpeg", 5},
			{"codec", 4},
			{"transcode", 5},
			{"transcoder", 5},
			{"subtitle", 5},
			{"subtitles", 5},
			{"image", 3},
			{"images", 3},
			{"photo", 4},
			{"graphics", 4},
			{"svg", 3},
			{"png", 3},
			{"jpeg", 3},
			{"webp", 3},
			{"gif", 4},
			{"screenshot", 5},
			{"screencast", 5},
			{"podcast", 5},
			{"midi", 5},
			{"synthesizer", 5},
			{"blender", 5},
			{"render", 3},
			{"mp3", 4},
			{"mp4", 4},
			{"flac", 4},
			{"mkv", 4},
			{"exif", 4},
			{"ocr", 4},
		},
	},
	{
		category: CategoryNetwork,
		phrases: []weightedTerm{
			{"web browser", 7},
			{"download manager", 6},
			{"bittorrent client", 7},
			{"torrent client", 7},
			{"ftp client", 6},
			{"sftp client", 6},
			{"ssh client", 6},
			{"mail client", 6},
			{"email client", 6},
			{"remote desktop", 6},
			{"packet analyzer", 6},
			{"network scanner", 6},
			{"proxy server", 6},
			{"reverse proxy", 6},
			{"http client", 5},
			{"dns server", 5},
			{"instant messaging", 6},
			{"chat client", 6},
			{"cloud storage", 5},
		},
		tokens: []weightedTerm{
			{"browser", 5},
			{"http", 3},
			{"https", 3},
			{"ftp", 4},
			{"sftp", 5},
			{"ssh", 4},
			{"vpn", 5},
			{"proxy", 5},
			{"torrent", 6},
			{"bittorrent", 6},
			{"downloader", 5},
			{"network", 4},
			{"networking", 4},
			{"dns", 4},
			{"ping", 4},
			{"traceroute", 5},
			{"packet", 4},
			{"tcp", 3},
			{"udp", 3},
			{"websocket", 4},
			{"telnet", 5},
			{"irc", 5},
			{"email", 4},
			{"imap", 4},
			{"smtp", 4},
			{"rss", 4},
			{"feed", 3},
			{"vnc", 5},
			{"rdp", 5},
			{"ngrok", 5},
			{"wireguard", 5},
			{"socks5", 5},
		},
	},
	{
		category: CategoryEditor,
		phrases: []weightedTerm{
			{"text editor", 6},
			{"markdown editor", 6},
			{"note taking", 6},
			{"note-taking", 6},
			{"pdf viewer", 6},
			{"pdf reader", 6},
			{"pdf editor", 6},
			{"office suite", 7},
			{"word processor", 6},
			{"spreadsheet", 5},
			{"mind map", 6},
			{"mind mapping", 6},
			{"e-book", 5},
			{"ebook", 5},
			{"hex editor", 6},
			{"document converter", 5},
			{"knowledge base", 5},
			{"flashcard", 5},
		},
		tokens: []weightedTerm{
			{"markdown", 4},
			{"notes", 4},
			{"notebook", 4},
			{"pdf", 5},
			{"epub", 5},
			{"ebook", 5},
			{"latex", 5},
			{"tex", 4},
			{"office", 4},
			{"document", 3},
			{"documents", 3},
			{"docx", 5},
			{"xlsx", 5},
			{"pptx", 5},
			{"diagram", 4},
			{"flowchart", 5},
			{"notepad", 5},
			{"writer", 3},
			{"typst", 5},
			{"wiki", 4},
			{"bibliography", 5},
			{"citation", 5},
		},
	},
	{
		category: CategorySystem,
		phrases: []weightedTerm{
			{"system monitor", 6},
			{"task manager", 6},
			{"process monitor", 6},
			{"disk usage", 6},
			{"disk space", 6},
			{"bootable usb", 7},
			{"hardware info", 6},
			{"hardware monitor", 6},
			{"system information", 6},
			{"windows service", 6},
			{"registry editor", 6},
			{"virtual machine", 6},
			{"hypervisor", 6},
			{"driver", 4},
			{"uninstaller", 5},
			{"benchmark", 5},
			{"cpu monitor", 6},
			{"gpu monitor", 6},
			{"fan control", 6},
			{"window manager", 5},
		},
		tokens: []weightedTerm{
			{"hardware", 4},
			{"cpu", 4},
			{"gpu", 4},
			{"nvme", 5},
			{"smart", 3},
			{"disk", 4},
			{"partition", 5},
			{"usb", 3},
			{"bios", 5},
			{"uefi", 5},
			{"registry", 5},
			{"uninstaller", 5},
			{"cleaner", 4},
			{"benchmark", 5},
			{"telemetry", 4},
			{"tweaker", 5},
			{"tweak", 4},
			{"tweaks", 4},
			{"sandbox", 4},
			{"virtualization", 5},
			{"vm", 3},
			{"sysinternals", 6},
			{"kernel", 4},
			{"brightness", 4},
			{"monitor", 3},
			{"system", 2},
			{"windows", 2},
		},
	},
	{
		category: CategoryCLI,
		phrases: []weightedTerm{
			{"terminal emulator", 7},
			{"command-line", 4},
			{"command line", 4},
			{"shell prompt", 6},
			{"fuzzy finder", 6},
			{"file manager", 4},
			{"unix utilities", 6},
			{"gnu coreutils", 6},
		},
		tokens: []weightedTerm{
			{"terminal", 5},
			{"shell", 5},
			{"powershell", 4},
			{"bash", 4},
			{"zsh", 4},
			{"prompt", 4},
			{"cli", 3},
			{"tui", 5},
			{"console", 4},
			{"grep", 5},
			{"awk", 5},
			{"sed", 5},
			{"pager", 5},
			{"fzf", 5},
			{"tmux", 5},
		},
	},
	{
		category: CategoryDevelopment,
		phrases: []weightedTerm{
			{"programming language", 7},
			{"code editor", 6},
			{"source code", 5},
			{"version control", 6},
			{"build tool", 6},
			{"build system", 6},
			{"package manager", 5},
			{"api client", 6},
			{"database client", 6},
			{"database manager", 6},
			{"sql client", 6},
			{"language server", 6},
			{"static analysis", 6},
			{"container runtime", 6},
			{"kubernetes", 6},
			{"decompiler", 6},
			{"disassembler", 6},
			{"reverse engineering", 6},
			{"code formatter", 6},
			{"static site", 5},
		},
		tokens: []weightedTerm{
			{"compiler", 5},
			{"interpreter", 5},
			{"runtime", 4},
			{"sdk", 5},
			{"ide", 5},
			{"debugger", 5},
			{"linter", 5},
			{"formatter", 4},
			{"git", 4},
			{"github", 3},
			{"gitlab", 4},
			{"svn", 5},
			{"mercurial", 5},
			{"docker", 5},
			{"kubernetes", 6},
			{"k8s", 5},
			{"terraform", 5},
			{"ansible", 5},
			{"sql", 5},
			{"sqlite", 5},
			{"postgres", 5},
			{"postgresql", 5},
			{"mysql", 5},
			{"mariadb", 5},
			{"redis", 5},
			{"mongodb", 5},
			{"database", 5},
			{"graphql", 5},
			{"grpc", 5},
			{"protobuf", 5},
			{"json", 3},
			{"yaml", 3},
			{"toml", 3},
			{"xml", 3},
			{"regex", 4},
			{"wasm", 5},
			{"webassembly", 5},
			{"python", 4},
			{"golang", 5},
			{"rust", 4},
			{"java", 4},
			{"jvm", 5},
			{"jdk", 5},
			{"kotlin", 5},
			{"scala", 5},
			{"nodejs", 5},
			{"typescript", 5},
			{"javascript", 4},
			{"dotnet", 5},
			{"csharp", 5},
			{"cpp", 5},
			{"clang", 5},
			{"llvm", 5},
			{"cmake", 5},
			{"gradle", 5},
			{"maven", 5},
			{"npm", 5},
			{"cargo", 5},
			{"pip", 4},
			{"dev", 3},
			{"developer", 4},
			{"developers", 4},
			{"development", 4},
			{"programming", 5},
			{"diff", 4},
			{"decompiler", 6},
		},
	},
	{
		category: CategoryUtility,
		phrases: []weightedTerm{
			{"file manager", 6},
			{"file search", 6},
			{"clipboard manager", 6},
			{"app launcher", 6},
			{"application launcher", 6},
			{"batch rename", 6},
			{"file renamer", 6},
			{"duplicate file", 6},
			{"duplicate finder", 6},
			{"automation tool", 5},
			{"keyboard shortcut", 5},
			{"color picker", 5},
			{"dictionary", 5},
			{"translator", 5},
			{"time tracker", 5},
			{"pomodoro", 5},
		},
		tokens: []weightedTerm{
			{"clipboard", 5},
			{"launcher", 5},
			{"renamer", 5},
			{"duplicate", 4},
			{"duplicates", 4},
			{"hotkey", 5},
			{"macro", 4},
			{"automation", 4},
			{"calculator", 5},
			{"calendar", 4},
			{"clock", 4},
			{"timer", 4},
			{"dictionary", 5},
			{"translate", 4},
			{"translation", 4},
			{"utility", 3},
			{"utilities", 3},
			{"tool", 2},
			{"toolkit", 3},
			{"helper", 3},
		},
	},
}

// InferPackageCategories 为未声明分类的 PackageManifest 推断标准分类。
// 若清单本身已显式声明分类，则直接原样保留。
func InferPackageCategories(pkg PackageManifest) []string {
	if len(pkg.Categories) > 0 {
		return slices.Clone(pkg.Categories)
	}
	var bins []string
	if pkg.Executables.Main != "" {
		bins = append(bins, pkg.Executables.Main)
	}
	bins = append(bins, pkg.Executables.Bin...)
	return InferCategories(pkg.ID, pkg.Name, pkg.Summary, pkg.Description, pkg.Homepage, pkg.Tags, bins)
}

// InferEntryCategories 为未声明分类的 CatalogEntry 推断标准分类。
// 若条目本身已显式声明分类，则直接原样保留。
func InferEntryCategories(entry CatalogEntry) []string {
	if len(entry.Categories) > 0 {
		return slices.Clone(entry.Categories)
	}
	if entry.Package != nil && len(entry.Package.Categories) > 0 {
		return slices.Clone(entry.Package.Categories)
	}
	var desc string
	var bins []string
	if entry.Package != nil {
		desc = entry.Package.Description
		if entry.Package.Executables.Main != "" {
			bins = append(bins, entry.Package.Executables.Main)
		}
		bins = append(bins, entry.Package.Executables.Bin...)
	}
	return InferCategories(entry.ID, entry.Name, entry.Summary, desc, entry.Homepage, entry.Tags, bins)
}

// InferCategories 基于软件 ID、名称、简介、主页、标签与可执行文件名推断最匹配的标准分类。
func InferCategories(id, name, summary, description, homepage string, tags, bins []string) []string {
	// 1. 优先查已知常见软件精确映射（兼容 -np / -portable / -beta / -nightly 等常见变体后缀）
	for _, cand := range candidatePackageIDs(id, name) {
		if cat, ok := knownPackageCategories[cand]; ok {
			return []string{cat}
		}
	}

	// 2. 构造文本语料与独立词集合，按规则加权计分
	var b strings.Builder
	appendField := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strings.ToLower(s))
		}
	}
	appendField(id)
	appendField(name)
	appendField(summary)
	if description != "" && !strings.EqualFold(strings.TrimSpace(description), strings.TrimSpace(summary)) {
		appendField(description)
	}
	appendField(homepage)
	for _, t := range tags {
		appendField(t)
	}
	for _, bin := range bins {
		appendField(bin)
	}

	corpus := b.String()
	if corpus == "" {
		return nil
	}
	tokenSet := tokenizeCorpus(corpus)

	bestCat := ""
	bestScore := 0
	for _, rule := range categoryRules {
		score := 0
		for _, p := range rule.phrases {
			if strings.Contains(corpus, p.term) {
				score += p.weight
			}
		}
		for _, tk := range rule.tokens {
			if _, ok := tokenSet[tk.term]; ok {
				score += tk.weight
			}
		}
		if score > bestScore {
			bestScore = score
			bestCat = rule.category
		}
	}
	// 至少达到阈值 4 才输出推断分类，弱命中保持未分类以减少误判
	if bestScore < 4 || bestCat == "" {
		return nil
	}
	return []string{bestCat}
}

func candidatePackageIDs(id, name string) []string {
	var raw []string
	if s := strings.ToLower(strings.TrimSpace(id)); s != "" {
		raw = append(raw, s)
	}
	if s := SanitizePackageID(name); s != "" && s != "package" {
		raw = append(raw, s)
	}
	suffixes := []string{"-np", "-portable", "-beta", "-alpha", "-nightly", "-canary", "-dev", "-pre", "-lts"}
	out := make([]string, 0, len(raw)*2)
	add := func(v string) {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	for _, s := range raw {
		add(s)
		for _, suf := range suffixes {
			if trimmed, ok := strings.CutSuffix(s, suf); ok && trimmed != "" {
				add(trimmed)
			}
		}
	}
	return out
}

func tokenizeCorpus(s string) map[string]struct{} {
	tokens := make(map[string]struct{}, 32)
	start := -1
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isWord := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		if isWord {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			tokens[s[start:i]] = struct{}{}
			start = -1
		}
	}
	if start >= 0 {
		tokens[s[start:]] = struct{}{}
	}
	return tokens
}
