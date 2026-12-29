# 第三方代码

Nextcloud-MyGo 采用 **GPL-3.0** 许可证（`LICENSE`）发布。本文列出二进制分发包中所复用或内嵌的开源库、上游组件与视觉素材及其许可证义务。完整的版权声明与许可证条款载于仓库根目录的 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md)，且每个构建生成的安装包均在 `licenses/` 目录下附带全套第三方组件许可证正文。

## 组件清单

### Go、界面与源码级复用组件

| 组件 | 仓库与基线版本 | 在 Nextcloud MyGo 中的用途 | 许可证 | 修改说明与合规义务 |
|---|---|---|---|---|
| **MyGo** | `github.com/egoist/mygo`（`v1.0.0-beta.18`） | 原生跨平台 Go 图形界面框架与构建工具 | MIT（内置 Kage 着色器编译器与 MingCute 图标为 Apache-2.0） | 未作修改。发布包保留 MIT 与 Apache-2.0 版权声明。 |
| **MyGo-UI** | `github.com/YuanZhe-99/MyGo-UI`（`v0.3.1`） | 无边框桌面窗口外壳、表单对话框、设置面板、托盘辅助与首次引导组件 | MIT | 未作修改；随安装包分发模块许可证文件。 |
| **Go 标准库、`golang.org/x/*` 与 `purego`** | `go.dev`（`1.27.5`）、`golang.org/x/*`（`x/sys v0.51.0`）、`ebitengine/purego`（`v0.11.3`） | Go 运行时、Windows/Unix 系统调用绑定及免 cgo 的 macOS 动态库符号调用 | BSD-3-Clause（`go`、`x/*`）与 Apache-2.0（`purego`） | 未作修改；由 `tools/licenses*` 自动收集所有链接的 Go 模块许可证至 `licenses/Go/`。 |
| **Nextcloud Desktop** | `github.com/nextcloud/desktop`（`v35.0.7`，子模块 `third_party/nextcloud`） | 同步核心引擎（`libsync`、`csync`）、Windows Cloud Files VFS 插件（`nextcloudsync_vfs_cfapi`）及 Nextcloud 图标 SVG | GPL-2.0-or-later 及多种文件级 SPDX 许可证 | 子模块保持原样，按顺序应用 `patches/nextcloud/` 中的补丁。保留原文件头并随附 `COPYING`、文件级 `LICENSES/`、`SOURCE.txt` 与补丁文件。 |
| **Lucide** | `github.com/lucide-icons/lucide` | 内嵌于 `internal/gui/style.go` 的界面线性矢量图标 | ISC | 复制为 SVG 路径数据；在 `THIRD_PARTY_NOTICES.md` 中保留 ISC 版权与许可声明。 |
| **Simple Icons** | `github.com/simple-icons/simple-icons` | macOS 首次启动引导插画中电脑机身绘制的 Apple 标志（`internal/gui/setupart.go`） | CC0 1.0 | 几何路径未作修改；仅用于指代当前运行的操作平台。 |

### SyncD 链接的原生 C++ 依赖

由 `tools/bootstrap-deps.ps1` 与 `tools/bootstrap-deps-macos.sh` 严格按照 `build-lock.json` 记录的版本和提交哈希引导构建（[ci.md](ci.md#依赖引导)）：

| 组件 | 已记录版本 | 在 SyncD 中的职责 | 许可证 |
|---|---|---|---|
| **Qt 6**（`qtbase`、`qt5compat`、`qtsvg`、`qtwebsockets`、`qtshadertools`） | `6.12.0` | 事件循环、网络栈、SQLite 驱动、TLS 插件接口、XML/JSON 解析及 `libsync` 运行时依赖库 | LGPL-3.0-only 或 GPL-2.0-only / GPL-3.0-only（与 GPL-3.0 分发兼容） |
| **QtKeychain** | `0.14.0` | `libsync` 编译链接所需的凭据辅助库依赖 | BSD-3-Clause |
| **KDE Extra CMake Modules（ECM）** | `6.31.0` | 构建 `libsync` 与 `KArchive` 所需的 CMake 配置宏 | BSD-3-Clause |
| **KArchive**（`KF6Archive`） | `6.31.0` | `libsync` 链接的归档处理库（仅启用 zlib，显式禁用宿主机可选编解码库） | LGPL-2.0-or-later |
| **KDSingleApplication** | `1.2.1` | Nextcloud Desktop CMake 配置要求的单实例构建依赖 | MIT |
| **OpenSSL** | `3.6.5` | TLS 1.2/1.3 加密算法与 Qt OpenSSL 后端插件（`qopensslbackend`） | Apache-2.0 |
| **libp11** | `0.4.21` | `libsync` 链接的 PKCS#11 硬件密钥引擎封装库 | LGPL-2.1-or-later |
| **SQLite**（`json1`） | `3.54.1` | SyncD 控制数据库（`control.sqlite`）与目录同步数据库（`SyncJournalDb`） | Blessing（公有领域） |
| **zlib** | `1.3.2` | HTTP 传输与归档压缩 | Zlib |

## 商标声明

- **Nextcloud**：Nextcloud 名称及三环标志是 Nextcloud GmbH 的商标。Nextcloud MyGo 是独立的第三方开源客户端，与 Nextcloud GmbH 无隶属关系，亦未获其背书。
  - `resources/icon.png` 直接从 `third_party/nextcloud/theme/colored/Nextcloud-icon.svg` 按 `1024×1024` 无改动渲染生成，用作主程序可执行文件图标、macOS `AppIcon.icns`、快捷方式与安装器窗口图标。
  - `backend/platform/windows/syncd.ico` 由 `resources/icon.png` 生成（包含 `16`–`256 px` PNG 压缩帧）并嵌入 `nextcloud-mygo-syncd.exe`，供 Windows Cloud Files 同步根与文件资源管理器导航窗格条目展示。
  - `internal/gui/trayicon.go` 按照 `third_party/nextcloud/theme/white/nextcloud/state-ok.svg` 的三环比例及同目录 `state-*.svg` 的状态角标惯例动态绘制菜单栏与系统托盘图标。
- **操作系统标志**：首次启动向导插画中用于标识当前电脑系统的 Apple 标志（macOS）与四格视窗标志（Windows）分别为 Apple Inc. 与 Microsoft Corporation 的商标，仅作指示设备操作系统的指称性用途。
