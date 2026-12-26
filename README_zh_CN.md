<div align="center">

<img src="assets/icon.png" alt="CarryDock" width="96" height="96"/>

# CarryDock (绿驿管家)

[![Release](https://img.shields.io/github/v/release/youzhiran/CarryDock)](https://github.com/youzhiran/CarryDock/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platform: Windows](https://img.shields.io/badge/Platform-Windows-0078D6?logo=windows&logoColor=white)](https://github.com/youzhiran/CarryDock/releases)

一站式管理你的 Windows 便携软件，支持压缩包归档托管、外部目录只读纳管、健康巡检与便携数据隔离。内置类磁贴悬浮启动器与开发者环境配置，让便携应用随手启动、随身带走。

[官方网站](https://carrydock.devyi.com) · [GitHub Releases](https://github.com/youzhiran/CarryDock/releases) · [更新日志](CHANGELOG.md) · [**English**](README.md)

</div>

<table>
  <tr>
    <td align="center" width="33%">
      <img src="snapshots/home.png" alt="主页" width="100%"/>
      <br/><sub><b>主页</b></sub>
    </td>
    <td align="center" width="33%">
      <img src="snapshots/launcher.png" alt="启动器" width="100%"/>
      <br/><sub><b>启动器</b></sub>
    </td>
    <td align="center" width="33%">
      <img src="snapshots/setting.png" alt="设置" width="100%"/>
      <br/><sub><b>设置</b></sub>
    </td>
  </tr>
</table>

## 核心功能

- **软件库（实验室）、Scoop 兼容与装机清单**：
  - 可在「设置 → 实验室」中启用原生软件库（默认关闭，支持 CarryDock 原生 `.cdpkg.json` / 源索引、Scoop Bucket 与离线 `.sps` 源），支持分类侧边栏筛选、按体积/名称/状态排序、拼音首字母检索与批量并发预下载安装。
  - 支持单包 `update.githubRelease` 远程版本探测（自动匹配同 Release 下的 SHA256/SHA512 校验文件并预览更新日志 Markdown），可选配置 GitHub 镜像加速与 Windows DPAPI 加密存储的 GitHub API Token。
  - 支持将已安装软件库应用导出为 `*.cdbundle.json` 装机清单并一键批量恢复。
- **归档托管与外部目录纳管**：
  - 拖拽压缩包（`ZIP` / `TAR` / `TAR.GZ` / `TAR.BZ2` / `TAR.XZ` / `GZ` / `BZ2` / `XZ` / `RAR` / `7Z`）、可执行文件或本地文件夹即可导入托管，支持安全流式解压（Zip-Slip 与符号链接防护、解压体积与条目数上限、GB18030 中文文件名兼容、冗余嵌套目录自动展开）、可选打包 ZIP 归档与新版覆盖更新。
  - 支持对任意外部目录进行只读扫描并导入为「外部快捷方式」（按目录聚合或按文件平铺，不改动原文件），主页提供拼音首字母与标签/备注检索、标签筛选、默认/最近使用/最常使用/名称排序、列表/网格视图、拖拽排序及完整批量管理。
- **类磁贴启动器、悬浮面板与桌面集成**：
  - 支持小 / 中 / 宽 / 大四种磁贴尺寸、多分组、磁贴文件夹合并、自定义底色/自定义图标、快捷启动方式固定及批量调整。
  - 配套独立悬浮启动器窗口与系统托盘，支持全局快捷键一键呼出、拼音实时检索与键盘导航、悬浮置顶、启动/失焦自动隐藏，以及可选的 Windows 开机自动启动（默认关闭，支持静默启动到托盘）。
- **健康巡检与一键恢复**：
  - 刷新列表时自动巡检失效目录、缺失主程序与外部源目录新增软件，支持推荐替代主程序一键修复、从归档或备份快速重新托管恢复，以及记住各外部目录扫描偏好与忽略列表。
- **便携数据隔离、快照迁移与相对路径模式**：
  - 支持按软件开启便携数据隔离，启动时将 `APPDATA`、`LOCALAPPDATA`、`USERPROFILE` 与 `HOME` 重定向至独立隔离目录，并内置后台残留进程检测提醒与删除软件时同步清理。
  - 支持将所有托管软件的便携隔离目录与 `persist` 持久化配置一键打包为数据快照（ZIP）并在新设备一键还原，配合相对路径与绝对路径原子切换实现配置与软件随身带走。
- **开发者启动与环境配置**：
  - 支持自定义命令行启动参数（同步写入开始菜单与桌面 `.lnk` 快捷方式）、自定义工作目录、以管理员身份运行（右键单次或单软件默认 UAC 提权）、自定义图标/标签/备注、多可执行程序「快捷启动方式」预设、进程级临时环境变量注入（支持 `%INSTALL_DIR%`、`%EXE_DIR%`、`%PORTABLE_DATA_DIR%`、`%PATH%` 展开）以及无黑框查看程序 `--help` 输出。
  - 支持一键将软件根目录或常见开发子目录（`bin`、`cmd`、`Scripts`、`usr\bin`、`tools` 等）注册或移除到系统用户 `Path`，移除、重命名或更新时自动维护清理。
- **归档与备份管理**：
  - 集中管理原始压缩包与带时间戳的 ZIP 备份，支持手动关联/取消关联、备份还原、重新托管以及批量扫描整理。
- **个性化、配置防损坏与安全自更新**：
  - 支持浅色 / 深色 / 跟随系统主题、预设与自定义强调色、自定义字体及中英文双语切换。
  - 配置文件与托管列表内置跨进程独占锁、原子写入、最近 3 份滚动备份（`.bak.1`～`.bak.3`）及损坏自动恢复。
  - 内置「当前版本 / 最新版本 / 全部版本」更新日志浏览（支持跨版本更新汇总与离线回退）、启动后台静默检查更新、可选「检测测试版更新」开关（默认关闭）以及支持系统代理与 SHA256 完整性校验的安全自更新。

## 开发与构建

环境要求：Go 1.27+

```powershell
# 运行测试与静态检查
go test ./...
go vet ./...
go tool mygo vet

# 开发模式运行
go run -tags mygo_nowebview .
# 或带热重载：
go tool mygo dev

# 构建单文件 Windows 可执行程序
$now = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
$env:CGO_ENABLED="0"
$env:GOFLAGS="-tags=mygo_nowebview"
$env:MYGO_LDFLAGS="-X 'carrydock/internal/version.BuildTime=$now'"
go tool mygo build -platform windows/amd64 -skip-installer
# 产物位于 build/windows-amd64/CarryDock.exe
```

## 数据文件

- **应用配置**：`可执行文件目录/data/app_data.json`（配套 `app_data.lock` 独占锁与原子写入）
- **托管列表**：`归档目录/software_list.json`（配套 `software_list.lock`）
- 支持相对路径便携模式，方便跨设备迁移与备份。

## 更新日志

完整版本变更记录请查看 [CHANGELOG.md](CHANGELOG.md)。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
