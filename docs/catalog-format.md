# CarryDock 软件库格式规范（v1）

本文档定义 **CarryDock 原生软件库与单软件包清单格式（v1）**，以及 CarryDock 对 **Scoop Manifest** 与 **SyMenu `.sps`** 两种外部生态格式的兼容与安全降级规则。

> 如需了解界面操作、源管理、离线缓存、拖拽导入与自建软件库教程，请阅读：[CarryDock 软件库使用指南](./catalog-guide.md)。

## 1. 设计原则

- **纯 JSON、零脚本执行**：所有清单均为声明式 JSON，客户端绝不自动执行任意 PowerShell / 批处理安装脚本。
- **双层组织形态**：
  - 单软件包清单：`*.cdpkg.json`（适合 Git PR 单文件维护、个人分享与直接拖入 CarryDock 安装）。
  - 软件库汇总索引：`catalog.json`（支持引用单清单路径，也支持内联完整清单对象；可托管在 HTTPS / GitHub Raw，或打包为离线 `.zip`）。
- **U 盘友好（零符号链接）**：软件升级时对 `persist` 白名单采用**同盘原子迁出/迁回**策略，无需管理员权限，100% 兼容 FAT32 / exFAT 移动存储。
- **深度融合 CarryDock 能力**：原生支持声明启动参数（`launch.args`）、临时环境变量（`launch.env`）、快捷启动预设（`launch.presets`）、用户 PATH 注册（`launch.pathEntries`）以及 CarryDock 环境变量数据隔离（`launch.portableData`）。

---

## 2. 单软件包清单（`*.cdpkg.json`）

JSON Schema：`docs/schemas/cdpkg.v1.schema.json`

### 2.1 完整示例

```json
{
  "$schema": "./schemas/cdpkg.v1.schema.json",
  "schemaVersion": 1,
  "id": "everything",
  "name": "Everything",
  "version": "1.4.1.1026",
  "summary": "极速本地文件搜索引擎",
  "description": "基于 NTFS USN 日志的实时文件名索引与即时搜索工具。",
  "homepage": "https://www.voidtools.com/",
  "license": "MIT",
  "categories": ["Utility", "Search"],
  "tags": ["search", "ntfs", "portable"],
  "notes": "首次运行建议开启索引服务或以管理员权限运行一次。",
  "artifacts": {
    "amd64": {
      "files": [
        {
          "url": "https://www.voidtools.com/Everything-1.4.1.1026.x64.zip",
          "filename": "Everything-1.4.1.1026.x64.zip",
          "hash": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
          "size": 1785420,
          "packer": "auto",
          "extractDir": "",
          "extractTo": "",
          "flatten": true
        }
      ]
    },
    "386": {
      "files": [
        {
          "url": "https://www.voidtools.com/Everything-1.4.1.1026.x86.zip",
          "packer": "auto",
          "flatten": true
        }
      ]
    }
  },
  "executables": {
    "main": "Everything.exe",
    "bin": ["Everything.exe"]
  },
  "launch": {
    "args": "",
    "env": {},
    "presets": [
      {
        "name": "后台静默启动",
        "args": "-startup",
        "executable": "Everything.exe"
      }
    ],
    "pathEntries": ["."],
    "portableData": {
      "enabled": false,
      "dir": ""
    }
  },
  "persist": [
    { "path": "Everything.ini", "type": "file" },
    { "path": "Bookmarks.csv", "type": "file", "optional": true }
  ],
  "firstInstall": [
    { "path": "Everything.ini", "kind": "file", "content": "[Everything]\napp_data=0\n" }
  ],
  "update": {
    "githubRelease": "",
    "assetPattern": ""
  }
}
```

### 2.2 字段说明

| 字段 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- |
| `schemaVersion` | 是 | integer | 当前固定为 `1`。 |
| `id` | 是 | string | 源内唯一标识，匹配 `^[a-z0-9][a-z0-9._-]{0,63}$`。 |
| `name` | 是 | string | 软件展示名与默认安装目录名。 |
| `version` | 否 | string | 版本号（兼容 SemVer 与 Windows 四段数字版本）。 |
| `summary` | 否 | string | 一句话简介（用于列表展示）。 |
| `description` | 否 | string | 详细说明（用于详情弹窗）。 |
| `homepage` | 否 | string | 官方网站 URL。 |
| `license` | 否 | string | SPDX 协议标识或协议名称。 |
| `categories` | 否 | string[] | 分类标签。 |
| `tags` | 否 | string[] | 搜索关键字标签。 |
| `notes` | 否 | string | 安装前后给用户的注意事项。 |
| `artifacts` | 是 | object | 键为目标架构：`amd64`、`386`、`arm64`、`any`。按 `本机架构 → amd64(arm64回退) → 386 → any` 解析。 |
| `artifacts.<arch>.files[]` | 是 | array | 下载与解包条目列表，支持单包或多文件组合。 |
| `files[].url` | 是 | string | `https://` 或 `http://` 直链（明文 HTTP 在安装弹窗给予提示）。 |
| `files[].filename` | 否 | string | 保存/识别用的文件名（省略时自动从 URL 路径推断）。 |
| `files[].hash` | 否 | string | 校验和：`<algo>:<hex>`（支持 `sha256`/`sha512`/`sha1`/`md5`，无前缀默认 `sha256`）。声明后强制校验。 |
| `files[].size` | 否 | integer | 下载文件体积（单位：字节，非负整数），用于在软件库列表与详情页展示大小并支持按体积排序。 |
| `files[].packer` | 否 | string | 解包方式：`auto`（默认）、`zip`、`7z`、`rar`、`tar`、`tar.gz`、`tar.bz2`、`tar.xz`、`gz`、`bz2`、`xz`、`sfx`（调用 7z 解压自解压包）、`exe`、`copy`（原样复制）。 |
| `files[].extractDir` | 否 | string | 仅提取归档内指定相对子目录中的内容。 |
| `files[].extractTo` | 否 | string | 解压/复制到目标安装目录下的相对子目录。 |
| `files[].flatten` | 否 | boolean | 是否展开单层冗余顶层目录（省略时跟随 CarryDock 全局设置）。 |
| `executables.main` | 否 | string | 相对安装目录的主可执行文件路径（如 `bin/app.exe`）。留空时自动扫描。 |
| `executables.bin` | 否 | string[] | 额外可执行文件列表。 |
| `launch.args` | 否 | string | 默认命令行启动参数。 |
| `launch.env` | 否 | object | 临时注入的环境变量键值映射。 |
| `launch.presets` | 否 | array | 快捷启动预设（`name`/`args`/`executable`）。 |
| `launch.pathEntries` | 否 | string[] | 安装目录内需要注册到用户 PATH 的相对子目录（`.` 表示安装根目录）。 |
| `launch.portableData` | 否 | object | CarryDock 环境变量数据隔离预设（`enabled`、`dir`）。 |
| `persist` | 否 | array | 升级保护白名单：`path`（相对路径，禁止 `..` 与绝对路径）、`type`（`auto`/`file`/`dir`）、`optional`。 |
| `firstInstall` | 否 | array | 首次安装初始化项：`path`、`kind`（`dir`/`file`）、`content`（可选初始文本）。仅在目标不存在时创建。 |
| `update` | 否 | object | 预留的独立更新探测规则：`githubRelease`（`owner/repo`）、`assetPattern`（文件名匹配模式）。 |

---

## 3. 软件库汇总索引（`catalog.json`）

JSON Schema：`docs/schemas/catalog.v1.schema.json`

```json
{
  "schemaVersion": 1,
  "id": "carrydock-community",
  "name": "CarryDock 社区软件库",
  "description": "便携绿色软件精选库",
  "homepage": "https://example.com/carrydock-catalog",
  "updatedAt": "2026-12-15T00:00:00Z",
  "packages": [
    {
      "id": "everything",
      "name": "Everything",
      "version": "1.4.1.1026",
      "summary": "极速本地文件搜索引擎",
      "categories": ["Utility"],
      "architectures": ["amd64", "386"],
      "size": 1785420,
      "manifest": "packages/everything.cdpkg.json"
    }
  ]
}
```

每个条目可以：
- 通过 `manifest` 引用相对路径或完整 HTTPS URL（列表浏览零开销，安装时按需拉取）；
- 或直接通过 `package` 字段内联完整的 `PackageManifest` 对象。

---

## 4. 外部生态兼容规则

### 4.1 Scoop Manifest 兼容

CarryDock 支持直接导入单个 Scoop `.json`、本地 Scoop Bucket 目录或远程 GitHub Scoop Bucket（通过 Zipball 同步编译本地缓存）：
- **完整映射**：`version`、`description`、`homepage`、`license`、`url`（含 `#/renamed.ext` 片段）、`hash`、`architecture`（`64bit`/`32bit`/`arm64`）、`extract_dir`、`extract_to`、`bin`、`shortcuts`、`persist`、`env_add_path`、`env_set`、`notes`。
- **安全降级**：
  - `pre_install`、`installer.script`、`post_install`、`uninstaller` 中的 PowerShell 脚本**绝不自动执行**，而是收集到 `compat.skippedScripts` 并在安装弹窗中高亮展示供用户知情。
  - `innosetup: true` 或 `.msi` 安装包标记为 `compat.status = "unsupported"`，避免误把传统安装器当绿色软件解包。

### 4.2 SyMenu `.sps` 兼容

CarryDock 支持直接拖入单个 `.sps` XML 文件、本地 `.sps` 目录或 `SyMenuSuite` 缓存 `.zip`：
- **完整映射**：`DownloadUrl`、`PackerFormat`、`MainExeNames`、`UpdateNoCopyFiles` → `persist`、`FirstInstallCreateFiles` → `firstInstall`、`Name`/`Version`/`Description`/`Web`。
- **工程边界**：不内置也不自动轮询 `ugmfree.it` 官方服务器；丢弃 `.sps` 内嵌 Base64 图标，统一使用 CarryDock 原生高清 PE 图标提取。
