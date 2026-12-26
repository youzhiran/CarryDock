# Repository Guidelines

## 项目结构与模块组织

本项目已采用 **Go + [MyGo](https://mygo.run/zh/docs/ui) 原生 GPU UI** 重写，纯 Go 实现（`CGO_ENABLED=0`，无需 WebView2 或前端构建）。

- `main.go`：应用入口，负责单实例锁、命令行参数（含 `--silent` 静默托盘启动）、日志、配置、核心服务及 MyGo 主窗口初始化。
- `mygo.json`：MyGo 应用打包与元数据配置（图标位于 `assets/icon.png`）。
- `internal/app/`：MyGo 1.0 保留模式（信号驱动）原生 UI 视图层与交互状态：
  - `app.go` / `signals.go` / `theme.go` / `toast.go` / `window_state.go`：主窗口框架、主题、标题栏、可折叠侧边栏、信号初始化、自定义图标与异步元数据缓存、Toast 卡片与窗口状态记忆。
  - `home_view.go`：主页（软件列表/网格、拼音/标签/备注搜索、标签筛选、最近/最常/名称排序、拖拽添加、右键菜单含管理员运行与桌面快捷方式、批量管理）。
  - `launcher_view.go` / `launcher_window.go`：类磁贴启动器页、独立悬浮启动器窗口与系统托盘集成。
  - `catalog_view.go` / `catalog_modals.go` / `catalog_queue.go`：软件库视图、分类侧边栏、体积排序、详情与更新日志 Markdown 预览、装机清单弹窗及 3 路并发预下载安装队列。
  - `archive_view.go`：归档管理页（归档与备份列表、手动关联、还原、创建备份、删除）。
  - `settings_view.go` / `changelog.go` / `markdown_lite.go`：设置页（存储与便携数据快照、归档/镜像与 DPAPI 加密 Token、7-Zip 检测、可执行识别、启动器与开机自启、外观字体/语言、日志、关于与自更新）。
  - `modals.go` / `software_settings_modal.go` / `program_help_modal.go` / `batch_modals.go` / `external_folder_modal.go` / `maintenance_modal.go`：按领域拆分的原生模态对话框（含软件设置六标签页、标签/备注/自定义图标/工作目录/UAC 提权配置、`--help` 输出查看、外部目录扫描与健康巡检）。
  - `dev_view.go` / `icons.go`：开发者选项页与内置矢量 SVG 图标集。
- `internal/software/`：核心业务层，按子域拆分为 `service.go`（托管列表与相对路径）、`install.go`（添加/覆盖/重托管/重命名）、`launch_ops.go`（启动配置/Path/便携隔离/删除/启动统计）、`archive_ops.go`（归档与备份）、`identity.go`（可执行扫描与同名匹配）、`external.go`（外部目录只读纳管）、`maintenance.go`（健康巡检）、`persist.go`（持久化路径与包安装组装）及 `portable_snapshot.go`（便携数据与配置快照导出/还原）。
- `internal/catalog/`：软件库引擎（原生 `.cdpkg.json`、Scoop Bucket、离线 `.sps` 源同步、分类与体积探测、预拉取下载与哈希校验、GitHub Release 更新探测与 `.cdbundle.json` 装机清单）。
- `internal/launcher/` & `internal/pinyin/`：磁贴启动器网格布局引擎与中文拼音首字母检索。
- `internal/archive/`：多格式流式归档解压（ZIP/TAR/GZ/BZ2/XZ/RAR/7Z）、Zip-Slip 与符号链接防护、解压体积/条目数上限保护、GB18030 中文文件名兼容与 7-Zip 检测（带超时与 `--` 参数隔离）。
- `internal/settings/` & `internal/storage/`：跨进程文件锁保护、原子写入、最近 3 份滚动备份与损坏自动恢复的 JSON 配置存储（完全兼容旧版 `data/app_data.json`）。
- `internal/winutil/`：纯 Go Win32 API 交互（`version.dll` 文件说明、`ExtractIconExW`/`DrawIconEx`、`ShellExecuteW` 启动与 `runas` UAC 提权、Windows DPAPI 凭据加密、开机自启注册表、开始菜单/桌面 `.lnk` 快捷方式、用户 `Path`、7-Zip 注册表与进程管理）。
- `internal/updater/`：GitHub Releases 更新检查、可取消流式下载（支持系统代理与镜像回退）、SHA256 完整性校验与安全自更新。
- `internal/i18n/`：中英文双语界面文案（含全字段非空与占位符一致性单测）。
- `internal/logger/` & `internal/version/`：控制台/纯文本文件日志（支持运行时热切换）与版本/内嵌更新日志管理。

## 构建、测试与开发命令

- 开发运行：`go tool mygo dev` 或 `go run -tags mygo_nowebview .`
- 单元测试与 UI 测试：`go test ./...`
- 静态检查：`go vet ./...` 与 `go tool mygo vet`
- 发布构建（Windows 无 WebView 精简版，自动内嵌 PE 图标、DPI 清单与版本信息）：
  - `$now = Get-Date -Format "yyyy-MM-dd HH:mm:ss"; $env:CGO_ENABLED="0"; $env:GOFLAGS="-tags=mygo_nowebview"; $env:MYGO_LDFLAGS="-X 'carrydock/internal/version.BuildTime=$now'"; go tool mygo build -platform windows/amd64 -skip-installer`
  - 可通过 `MYGO_LDFLAGS` 追加 `-X carrydock/internal/version.Version=... -X carrydock/internal/version.BuildNumber=...` 注入版本号与构建号
  - 输出位于 `build/windows-amd64/CarryDock.exe`

## 编码规范

- 遵循标准 `gofmt` 与 Go 惯例；基于 MyGo 1.0 保留模式开发，视图函数仅在挂载时运行一次，动态状态通过 `*ui.Signal[T]`、`ui.Show`/`ui.For`/`ui.Dynamic` 与 `style` 属性绑定驱动，避免在视图构建体中写入信号或遗漏追踪读取。
- 后台耗时操作（IO、解压、网络、系统对话框）一律在 goroutine 中执行，通过 `win.Update(...)`（或 `c.Post(...)`）回到主线程更新信号与 UI 状态。
- 重要逻辑保持清晰简洁的中文注释。
