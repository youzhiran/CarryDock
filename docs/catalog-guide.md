# CarryDock 软件库使用指南

本文档面向 CarryDock 用户与软件库维护者，完整介绍 **软件库（Catalog）** 的日常使用、**源（Source）管理**、**索引（Index）与离线缓存**、**拖拽导入/导出**、**安全更新保护** 以及 **自建软件库** 方法。

> 如果你需要查阅字段定义、JSON Schema 与 Scoop / SPS 协议映射细节，请阅读：[CarryDock 软件库格式规范（v1）](./catalog-format.md)。

---

## 目录

1. [核心概念与工作流程](#1-核心概念与工作流程)
2. [快速上手](#2-快速上手)
3. [软件库源（Source）管理](#3-软件库源source管理)
   - [3.1 支持的三类源格式](#31-支持的三类源格式)
   - [3.2 推荐预设源与自定义源](#32-推荐预设源与自定义源)
   - [3.3 GitHub 镜像加速与系统代理](#33-github-镜像加速与系统代理)
4. [索引（Index）与离线缓存机制](#4-索引index与离线缓存机制)
   - [4.1 双层索引架构](#41-双层索引架构)
   - [4.2 本地缓存与便携迁移](#42-本地缓存与便携迁移)
   - [4.3 搜索、筛选与快捷键](#43-搜索筛选与快捷键)
5. [拖拽导入与清单导出](#5-拖拽导入与清单导出)
6. [安装、原地升级与数据保护](#6-安装原地升级与数据保护)
7. [安全模型与生态兼容边界](#7-安全模型与生态兼容边界)
8. [自建 CarryDock 软件库实战](#8-自建-carrydock-软件库实战)
9. [常见问题排查（FAQ）](#9-常见问题排查faq)

---

## 1. 核心概念与工作流程

CarryDock 软件库以 **CarryDock 原生双层 JSON 格式** 为统一内核，同时原生适配 **Scoop Bucket** 与 **SyMenu `.sps`** 两种社区生态：

```mermaid
flowchart LR
    A["软件库源<br/>原生源 / Scoop / 本地 SPS"] -->|刷新索引| B["本地离线索引缓存<br/>data/catalogs/cache/*.json"]
    B -->|搜索 / 筛选 / 版本比对| C["侧边栏「软件库」页"]
    D["拖拽或导入单清单<br/>.cdpkg.json / .sps / Scoop .json"] --> E["软件包详情与安全确认弹窗"]
    C -->|点击条目| E
    E -->|流式下载 + 哈希校验| F["解压组装 + 原子迁出/迁回保护"]
    F --> G["主页已托管软件 & 归档目录"]
```

核心角色说明：
- **源（Source）**：指向一组软件的来源配置，可以是远程 HTTPS 索引、GitHub Scoop 仓库，或本地目录 / 离线 `.zip`。
- **索引（Index）**：某个源包含的所有软件包摘要目录。同步后编译为本地 JSON 缓存，支持断网秒开搜索与自动检测已安装软件的新版本。
- **单软件清单（Manifest）**：描述单个软件下载地址、哈希、解包方式、主程序、启动预设、数据隔离与升级保护规则的声明文件（原生后缀为 `*.cdpkg.json`）。

---

## 2. 快速上手

1. **确认基础目录**：确保已在「设置 → 存储」中配置好**绿色软件安装目录**。
2. **进入软件库**：点击左侧导航栏 **「软件库」**（或按快捷键 `Ctrl+6`）。
3. **启用首个源**：
   - 若尚未启用任何源，页面会显示引导卡片，可直接点击 **「一键启用 Scoop Main」**，立即同步并浏览上千个社区维护的便携软件；
   - 或点击 **「管理源」** 添加自定义源，或点击 **「导入清单」** 选择本地清单文件。
4. **搜索并安装**：
   - 在顶部搜索框输入软件名（如 `everything`、`7zip`、`ripgrep`），点击条目打开**软件包详情弹窗**；
   - 查看哈希校验状态、下载链接与保留数据项后，点击 **「下载并安装」**，等待进度条完成即可自动纳管到主页与启动器。

---

## 3. 软件库源（Source）管理

点击软件库页面右上角的 **「管理源」** 按钮可打开源管理弹窗。

### 3.1 支持的三类源格式

| 源类型 | 界面标识 | 支持的 `Location` 写法 | 说明 |
| --- | --- | --- | --- |
| **CarryDock 原生源** | `CarryDock 原生源` (`native`) | `https://.../catalog.json`、本地 `catalog.json`、本地含 `*.cdpkg.json` 的目录、离线 `.zip` | 原生支持 CarryDock 数据隔离、启动预设、首次安装初始化与多架构定义 |
| **Scoop Bucket** | `Scoop Bucket` (`scoop`) | `owner/repo`（如 `ScoopInstaller/Main`）、`https://github.com/owner/repo`、Zipball URL、本地目录或 `.zip` | 通过下载仓库 Zipball 流式解析 `bucket/*.json`，无需本机安装 Git 或 Scoop CLI |
| **本地 SPS 包** | `本地 SPS 包` (`sps`) | 本地含 `*.sps` 的目录、本地 `SyMenuSuite` 缓存 `.zip` | 兼容 SyMenu 开放 XML 格式（含 UTF-8 / UTF-16），**禁止**填远程 HTTP 链接，不主动轮询 `ugmfree.it` |

### 3.2 推荐预设源与自定义源

- **内置推荐预设（默认关闭）**：
  - `Scoop Main`（`ScoopInstaller/Main`，偏开发者与命令行工具）
  - `Scoop Extras`（`ScoopInstaller/Extras`，偏桌面 GUI 与日常实用软件）
  - 出于隐私与流量克制原则，预设源默认处于**关闭**状态，打开开关后才会首次同步。
- **自定义源操作**：
  - **添加并同步**：选择源类型 → 填写名称与位置（支持点击「浏览」选取本地 `.zip` / `catalog.json`）→ 可选填写分支（Scoop 仓库默认 `master`，如遇 `main` 分支仓库可在此填入 `main`）→ 点击「添加并同步」。
  - **启用 / 禁用**：通过每行左侧开关控制该源是否参与列表展示与全量刷新。
  - **刷新索引**：单源点击行内「刷新索引」，或在软件库主页面点击右上角「刷新索引」批量刷新全部已启用源。
  - **删除源**：自定义源点击垃圾桶图标将移除配置并清理其本地索引缓存；预设源仅支持关闭。

### 3.3 GitHub 镜像加速与系统代理

- **系统代理**：CarryDock 内置 `netproxy.Transport()`，所有软件库同步与资产下载自动遵循 Windows 系统代理配置，无需额外设置。
- **GitHub 下载镜像前缀**：
  - 在「设置 → 归档处理 → **GitHub 下载镜像前缀**」中可填写镜像前缀（例如 `https://gh-proxy.com/`，留空表示直连）。
  - 配置后，同步 Scoop 仓库或下载托管在以下域名的资产时会自动拼接前缀：
    - `github.com`
    - `raw.githubusercontent.com`
    - `codeload.github.com`
    - `objects.githubusercontent.com`
  - 非 GitHub 官方域名的直链保持原样不受影响。

---

## 4. 索引（Index）与离线缓存机制

### 4.1 双层索引架构

CarryDock 原生索引（`catalog.json`）支持两种软件声明模式，兼顾大型仓库浏览速度与小型仓库极简维护：

1. **引用模式（推荐用于大型仓库）**：`catalog.json` 仅记录软件的 `id`、`name`、`version`、`summary`、`categories`、`tags` 与相对清单路径 `manifest`（如 `packages/everything.cdpkg.json`）。列表浏览零负担，仅在用户点击某条目时按需拉取完整清单。
2. **内联模式（适合离线包与编译缓存）**：条目中直接通过 `package` 字段嵌入完整的 `PackageManifest`，点击详情零网络延迟。Scoop Bucket 和 SPS 包在同步时会自动编译为内联缓存。

### 4.2 本地缓存与便携迁移

所有软件库配置与编译后的索引均存放在 `CarryDock.exe` 同级的 `data/catalogs/` 目录中，随 U 盘整包便携迁移：

```text
CarryDock/
├── CarryDock.exe
└── data/
    ├── app_data.json
    ├── software_list.json
    └── catalogs/
        ├── sources.json          # 已配置的源列表、启用状态与最近同步信息（带跨进程文件锁保护）
        └── cache/
            ├── scoop-main.json   # 各源编译后的统一离线索引缓存
            └── my-repo.json
```

即使处于**完全断网环境**，打开「软件库」页仍可即时浏览、搜索已缓存的软件条目与详情。

### 4.3 搜索、筛选与快捷键

- **关键词搜索**：同时匹配软件名称（`name`）、包 ID（`id`）、简介（`summary`）、分类（`categories`）与标签（`tags`）。当匹配结果超过 120 条时，页面会优先渲染前 120 条并提示输入更精确关键词以保持流畅渲染。
- **状态筛选胶囊**：
  - **全部**：当前源范围内的所有条目
  - **已安装**：已与本机托管软件关联或同名的条目
  - **有更新**：检测到索引版本高于本机已安装版本（`UpdateAvailable`）的条目，列表默认置顶且侧边栏「软件库」导航项会显示可更新数量角标
  - **纯便携**：仅显示完全兼容（无跳过脚本、非受限安装包）的纯绿色软件
- **多源切换**：当启用了 2 个及以上源时，筛选栏右侧会自动出现源切换下拉框，支持在「全部已启用源」与单个源之间快速切换。
- **常用快捷键**：
  - `Ctrl+6`：快速切换到「软件库」页面
  - `Ctrl+F`：聚焦当前页面搜索框
  - `F5` 或 `Ctrl+R`：重新加载当前页面缓存与状态

---

## 5. 拖拽导入与清单导出

### 5.1 直接拖入文件

将文件直接拖入 **主页** 或 **软件库页面**（或点击「导入清单」选择文件），CarryDock 会自动识别文件类型：

| 拖入文件类型 | 自动识别行为 |
| --- | --- |
| `*.cdpkg.json` | 直接打开「软件包详情」弹窗，可查看信息并下载安装 |
| Scoop 单软件 `*.json` | 转换为 CarryDock 原生模型并打开「软件包详情」弹窗（含脚本安全提示） |
| SyMenu `*.sps` | 解析 XML（提取下载链接、主程序、`UpdateNoCopyFiles`、`FirstInstallCreateFiles`）并打开详情弹窗 |
| `catalog.json` | 弹出确认框，询问是否添加为本地原生软件库源并立即同步 |
| 原生离线库 `.zip` / Scoop Bucket `.zip` / `SyMenuSuite` `.zip` | 毫秒级扫描 ZIP 中央目录头识别为对应类型软件库源，确认后一键加入并跳转浏览 |
| 普通绿色软件 `.zip` / `.7z` / `.exe` | **完全不受影响**，仍按 CarryDock 原有本地软件托管流程解压安装 |

### 5.2 一键导出 `.cdpkg.json`

在任意软件包（包括从 Scoop 或 `.sps` 解析而来的条目）的详情弹窗左下角，点击 **「导出 .cdpkg.json」** 即可将其导出为符合 `cdpkg.v1.schema.json` 的标准 CarryDock 原生清单文件：
- 导出时会自动剥离运行时 `compat` 诊断字段，生成干净可提交到 Git 仓库的清单；
- 你可以在此基础上补充 CarryDock 独有的 `launch.portableData`（环境变量数据隔离）、`launch.presets`（快捷启动参数预设）或 `firstInstall` 规则，沉淀为自己的私有软件库。

---

## 6. 安装、原地升级与数据保护

### 6.1 安装流程与架构选择

点击 **「下载并安装」** 后，CarryDock 按以下管线执行（全程可随时点击「取消」中止并自动清理临时文件）：
1. **自动匹配架构**：按 `本机架构 → amd64(arm64回退) → 386 → any` 选中构建物。
2. **流式下载与校验**：边写盘边计算校验和（支持 `sha256` / `sha512` / `sha1` / `md5`），若声明了哈希且不匹配则立即终止并删除损坏文件。
3. **临时 `staging` 解包组装**：支持 `extractDir`（仅取归档内某子目录）、`extractTo`（落到安装目录子路径）、顶层冗余目录自动展开，以及多构建物组合安装。
4. **纳管与元数据记录**：自动应用清单声明的主程序、启动参数、环境变量、快捷启动预设、用户 PATH 注册与便携数据隔离，并在 `data/software_list.json` 中记录 `catalogSourceId`、`catalogPackageId`、`catalogVersion` 与 `persistPaths`。

### 6.2 升级期数据保护（同盘原子迁出 / 迁回）

当已安装软件出现新版本，点击 **「原地升级（保护数据）」** 时：
1. 在删除旧安装目录**之前**，CarryDock 将 `persist` 白名单（以及软件历史保存的 `persistPaths`）指向的用户文件或目录，通过 `os.Rename` **同盘原子迁出**到临时暂存目录；
2. 将新版软件的 `staging` 目录原子替换为目标安装目录（若替换失败，自动将暂存数据**回滚**回旧目录）；
3. 将暂存的用户文件/目录**迁回合并**到新目录：**用户已有配置优先**（覆盖新版默认同名配置），同时保留新版新增的资源文件；
4. 最后执行 `firstInstall` 规则（仅在目标不存在时创建占位目录/文件，绝不覆盖用户数据）。

> [!TIP]
> 该保护机制**不使用 NTFS 符号链接/Junction**，无需管理员权限，**100% 兼容 FAT32 / exFAT 移动 U 盘**；并且因为 `persistPaths` 已记录在 `software_list.json` 中，日后即使你从官网手工下载新版压缩包拖入 CarryDock 覆盖升级同一软件，也会自动触发同样的原子迁出/迁回保护！

### 6.3 在线下载归档留存策略

在「设置 → 归档处理 → **软件库在线安装后保留源压缩包**」中可切换策略：
- **默认开启**：在线下载的压缩包会同步留存到归档目录（`archivePath`），出现在「归档管理」页中，便于日后断网重装或重新托管；
- **关闭**：解压安装完成后立即清理下载临时包，适合小容量 U 盘节省空间。

---

## 7. 安全模型与生态兼容边界

CarryDock 在兼容外部社区软件库时坚持**安全默认（Safe by Default）**：

- **绝不自动执行任意脚本**：解析 Scoop 清单中的 `pre_install`、`post_install`、`installer.script`、`uninstaller` 时，CarryDock 不会调用 PowerShell 执行，而是将条目状态标为「含脚本提示」，并在详情弹窗的醒目警告框中展示脚本原文供用户知情参考。
- **非便携安装器保护**：遇到 Scoop 的 `innosetup: true` 或 `.msi` / `.msp` / `.msix` 安装包，以及 SPS 中声明为 Inno/MSI 的条目时，状态标为「暂不支持」并禁用安装按钮，防止误把传统系统安装器当作绿色软件处理。
- **哈希与传输协议透明展示**：
  - 声明了哈希的包显示绿色徽章 **「已配置完整性哈希校验」** 并强制校验；
  - 未提供哈希的包（如部分老旧 `.sps`）允许安装，但会显示黄色徽章 **「未提供哈希校验」**；
  - 使用明文 `http://` 链接时会额外显示传输未加密提示。
- **路径穿越防护**：清单中的 `extractDir`、`extractTo`、`executables.main`、`persist`、`firstInstall` 均禁止绝对路径、`..` 越界与通配符，解压过程全面经过 Zip-Slip 校验。

---

## 8. 自建 CarryDock 软件库实战

你可以在 3 分钟内搭建属于自己或团队的私有 CarryDock 软件库：

### 8.1 推荐仓库目录结构

```text
my-carrydock-catalog/
├── catalog.json
└── packages/
    ├── everything.cdpkg.json
    └── notepad3.cdpkg.json
```

### 8.2 编写 `catalog.json`

```json
{
  "$schema": "https://carrydock.dev/schemas/catalog.v1.schema.json",
  "schemaVersion": 1,
  "id": "my-tools",
  "name": "我的便携工具库",
  "description": "个人常用绿色软件集合",
  "packages": [
    {
      "id": "everything",
      "name": "Everything",
      "version": "1.4.1.1026",
      "summary": "极速本地文件搜索引擎",
      "categories": ["Utility"],
      "tags": ["search", "ntfs"],
      "architectures": ["amd64", "386"],
      "manifest": "packages/everything.cdpkg.json"
    }
  ]
}
```

### 8.3 托管与分发方式

1. **GitHub Raw / GitHub Pages**：将仓库推送到 GitHub 后，在 CarryDock「管理源」中选择 `CarryDock 原生源`，填入 `catalog.json` 的 Raw 链接（如 `https://raw.githubusercontent.com/<user>/<repo>/main/catalog.json`）即可订阅。
2. **局域网 / 本地目录**：直接把 `my-carrydock-catalog` 文件夹路径填入 `CarryDock 原生源`。
3. **离线 `.zip` 分发**：将整个目录压缩为 `.zip`，发给同事或拷入 U 盘，直接拖入 CarryDock 窗口即可一键添加为离线源。
4. **编辑器智能提示**：在 VS Code 中可将 `.cdpkg.json` 和 `catalog.json` 的 `$schema` 指向本仓库的 `docs/schemas/cdpkg.v1.schema.json` 与 `docs/schemas/catalog.v1.schema.json`，获得实时字段校验与补全。

---

## 9. 常见问题排查（FAQ）

- **同步 Scoop Main / Extras 时超时或连接失败？**
  - 检查 Windows 系统代理是否开启，或在「设置 → 归档处理 → GitHub 下载镜像前缀」中配置可用的加速前缀后重试。
  - 若第三方 Scoop 仓库默认分支是 `main` 而非 `master`，请在添加自定义源时在「分支」输入框填入 `main`。
- **安装 `.7z`、`.rar` 或 SFX 自解压包时提示未找到 7-Zip？**
  - ZIP / TAR / GZ / BZ2 / XZ 由 CarryDock 纯 Go 引擎内置解压；`.7z`、`.rar` 与 `sfx` 需本机存在 7-Zip。可在「设置 → 归档处理 → 检测 7-Zip 路径」查看检测结果。
- **为什么提示「文件哈希校验失败」？**
  - 可能是下载中断、上游静默替换了文件，或镜像站点返回了错误页面。请检查网络/镜像配置，或前往软件官网核对校验和。
- **为什么软件库列表底部提示「已显示前 120 条结果」？**
  - Scoop Main / Extras 单个源即包含上千个软件，为保证原生界面滚动流畅与低内存占用，列表默认仅渲染前 120 条匹配项；在搜索框输入更具体的关键字或按源/状态筛选即可精确定位。
- **安装后主页已安装，为什么软件库里没有显示「有更新」？**
  - 「有更新」基于上次同步后的本地索引版本与已安装软件记录的 `catalogVersion` 比对。请先点击软件库右上角 **「刷新索引」** 拉取最新清单；若该软件此前是通过手工拖入压缩包纳管（未记录 `catalogVersion`），可执行一次软件库「原地升级」建立版本关联。
