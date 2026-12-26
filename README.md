<div align="center">

<img src="assets/icon.png" alt="CarryDock" width="96" height="96"/>

# CarryDock

[![Release](https://img.shields.io/github/v/release/youzhiran/CarryDock)](https://github.com/youzhiran/CarryDock/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platform: Windows](https://img.shields.io/badge/Platform-Windows-0078D6?logo=windows&logoColor=white)](https://github.com/youzhiran/CarryDock/releases)

An all-in-one portable software manager for Windows, supporting archive-backed hosting, read-only external folder linking, health checks, and portable data isolation. Built-in tile-style floating launcher and developer environment configuration keep your portable apps ready to launch and ready to travel.

[Homepage](https://carrydock.devyi.com) · [GitHub Releases](https://github.com/youzhiran/CarryDock/releases) · [Changelog](CHANGELOG.md) · [**简体中文**](README_zh_CN.md)

</div>

<table>
  <tr>
    <td align="center" width="33%">
      <img src="snapshots/home.png" alt="Home Page" width="100%"/>
      <br/><sub><b>Home</b></sub>
    </td>
    <td align="center" width="33%">
      <img src="snapshots/launcher.png" alt="Launcher Page" width="100%"/>
      <br/><sub><b>Launcher</b></sub>
    </td>
    <td align="center" width="33%">
      <img src="snapshots/setting.png" alt="Settings Page" width="100%"/>
      <br/><sub><b>Settings</b></sub>
    </td>
  </tr>
</table>

## Key Features

- **Software Catalog (Labs), Scoop Compatibility & Install Bundles**:
  - Opt-in native portable app catalog in **Settings → Labs** (off by default), supporting CarryDock native `.cdpkg.json` sources, Scoop buckets, and offline `.sps` packs, with category rail filtering, size/name/status sorting, Pinyin initial search, and bounded concurrent pre-downloading for batch queues.
  - Automatic GitHub Releases update detection (`update.githubRelease`) with companion SHA256/SHA512 checksum matching, Markdown release notes preview, configurable GitHub mirror acceleration, and Windows DPAPI-encrypted GitHub API token storage.
  - Export installed catalog apps to a portable `*.cdbundle.json` install bundle and restore them in one click on a new machine.
- **Archive-Backed Hosting & Read-Only External Folders**:
  - Drag and drop archives (`ZIP`, `TAR`, `TAR.GZ`, `TAR.BZ2`, `TAR.XZ`, `GZ`, `BZ2`, `XZ`, `RAR`, `7Z`), executables, or local folders to host as managed apps with hardened streaming extraction (Zip-Slip & symlink protection, total/per-file size and file-count limits, GB18030/UTF-8 filename compatibility, nested folder flattening), optional ZIP archiving, and in-place updates.
  - Scan external directories read-only and link them as External Shortcuts (grouped by folder or flattened by executable without touching original files), with Pinyin/tag/notes search, tag filtering, Default / Recently Used / Most Used / Name sorting, list/grid views, drag-and-drop sorting, and full batch management.
- **Tile Launcher, Floating Panel & Windows Desktop Integration**:
  - Organize apps with Small / Medium / Wide / Large tiles, custom groups, tile folders, custom colors & custom icons, pinned launch presets, and batch editing.
  - Includes a standalone floating launcher window and system tray integration with customizable global hotkey, Pinyin instant search, keyboard navigation, pin-on-top, auto-hide on launch or blur, and opt-in Windows startup launch (disabled by default, with silent-to-tray option).
- **Health Checks & One-Click Recovery**:
  - Automatically detects missing folders, broken executables, and newly added apps in external folders on refresh; suggests replacement executables, supports one-click re-hosting from archives/backups, and remembers per-folder scan preferences and ignore lists.
- **Portable Data Isolation, Config Snapshots & Relative Path Mode**:
  - Enable per-app portable data isolation to redirect `APPDATA`, `LOCALAPPDATA`, `USERPROFILE`, and `HOME` to an isolated folder at launch, complete with background process detection warnings and optional cleanup on removal.
  - One-click export and restore of a unified Portable Data & Config Snapshot (ZIP) covering all isolated `_data` folders and `persist` configs, paired with atomic relative/absolute path switching for true USB portability.
- **Developer Launch & Environment Configuration**:
  - Configure custom CLI launch arguments (also applied to Start Menu and Desktop `.lnk` shortcuts), custom working directories, Run as Administrator (one-off context menu or per-app UAC default), custom icons/tags/notes, multi-executable launch presets, temporary per-process environment variables (expanding `%INSTALL_DIR%`, `%EXE_DIR%`, `%PORTABLE_DATA_DIR%`, and `%PATH%`), and windowless `--help` output inspection.
  - Register or remove app roots and common dev subdirectories (`bin`, `cmd`, `Scripts`, `usr\bin`, `tools`, or custom paths) in Windows User `Path` with automatic cleanup on removal, rename, or update.
- **Archive & Backup Manager**:
  - Centrally manage original archives and timestamped ZIP backups with manual link/unlink, backup/restore, re-hosting, and batch scanning.
- **Personalization, Resilient Storage & Verified Auto-Updates**:
  - Light / dark / system theme sync, preset and custom accent colors, custom fonts, and English / Chinese UI.
  - Config and software lists use cross-process file locks, atomic writes, 3-generation rolling backups (`.bak.1`–`.bak.3`), and automatic recovery on JSON corruption.
  - Built-in Current / Latest / All Releases changelog viewer (with multi-version update aggregation and offline fallback), silent startup update check, opt-in beta (pre-release) update channel (off by default), and proxy-aware self-updater with SHA256 integrity verification.

## Development & Build

Requires Go 1.27+.

```powershell
# Run tests and static checks
go test ./...
go vet ./...
go tool mygo vet

# Run locally
go run -tags mygo_nowebview .
# Or with live reload:
go tool mygo dev

# Build standalone Windows binary
$now = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
$env:CGO_ENABLED="0"
$env:GOFLAGS="-tags=mygo_nowebview"
$env:MYGO_LDFLAGS="-X 'carrydock/internal/version.BuildTime=$now'"
go tool mygo build -platform windows/amd64 -skip-installer
# Output: build/windows-amd64/CarryDock.exe
```

## Data Files

- **App Config**: `<exe_dir>/data/app_data.json` (protected by `app_data.lock` and atomic writes)
- **Managed List**: `<archive_dir>/software_list.json` (protected by `software_list.lock`)
- Supports portable relative paths for effortless migration across machines.

## Changelog

See [CHANGELOG.md](CHANGELOG.md) for release history and detailed changes.

## License

This project is licensed under the [MIT License](LICENSE).
