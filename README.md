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

- **Archive-Backed Hosting & Read-Only External Folders**:
  - Drag and drop archives (`ZIP`, `TAR`, `TAR.GZ`, `TAR.BZ2`, `TAR.XZ`, `GZ`, `BZ2`, `XZ`, `RAR`, `7Z`), executables, or local folders to host as managed apps with safe streaming extraction (Zip-Slip protection, GB18030/UTF-8 filename compatibility, nested folder flattening), optional ZIP archiving, and in-place updates.
  - Scan external directories read-only and link them as External Shortcuts (grouped by folder or flattened by executable without touching original files), with instant search, list/grid views, drag-and-drop sorting, and full batch management.
- **Tile Launcher & Floating Panel**:
  - Organize apps with Small / Medium / Wide / Large tiles, custom groups, tile folders, custom colors, pinned launch presets, and batch editing.
  - Includes a standalone floating launcher window and system tray integration with customizable global hotkey, instant search, keyboard navigation, pin-on-top, and auto-hide on launch or blur.
- **Health Checks & One-Click Recovery**:
  - Automatically detects missing folders, broken executables, and newly added apps in external folders on refresh; suggests replacement executables, supports one-click re-hosting from archives/backups, and remembers per-folder scan preferences and ignore lists.
- **Portable Data Isolation & Relative Path Mode**:
  - Enable per-app portable data isolation to redirect `APPDATA`, `LOCALAPPDATA`, `USERPROFILE`, and `HOME` to an isolated folder at launch, complete with background process detection warnings and optional cleanup on removal.
  - Atomically switch between relative and absolute paths so your configuration and apps travel seamlessly on USB or external drives.
- **Developer Launch & Environment Configuration**:
  - Configure custom CLI launch arguments (also applied to Start Menu `.lnk` shortcuts), multi-executable launch presets, temporary per-process environment variables (expanding `%INSTALL_DIR%`, `%EXE_DIR%`, `%PORTABLE_DATA_DIR%`, and `%PATH%`), and windowless `--help` output inspection.
  - Register or remove app roots and common dev subdirectories (`bin`, `cmd`, `Scripts`, `usr\bin`, `tools`, or custom paths) in Windows User `Path` with automatic cleanup on removal, rename, or update.
- **Archive & Backup Manager**:
  - Centrally manage original archives and timestamped ZIP backups with manual link/unlink, backup/restore, re-hosting, and batch scanning.
- **Personalization & Auto-Updates**:
  - Light / dark / system theme sync, preset and custom accent colors, custom fonts, and English / Chinese UI.
  - Built-in Current / Latest / All Releases changelog viewer (with multi-version update aggregation and offline fallback), silent startup update check, opt-in beta (pre-release) update channel (off by default), and proxy-aware self-updater.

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
