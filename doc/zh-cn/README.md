# Nextcloud MyGo 文档

Nextcloud MyGo 是一款具备多网络感知能力的原生桌面端 [Nextcloud](https://nextcloud.com) 文件同步客户端，支持 **Windows 11（x64 与原生 ARM64）** 和 **macOS 14.4+（Apple Silicon）**。应用由 Go + [MyGo](https://github.com/egoist/mygo) 编写的原生图形界面与链接上游 [Nextcloud Desktop](https://github.com/nextcloud/desktop) 同步引擎的当前用户后台守护进程 **SyncD**（C++/Qt）协同组成。

`doc/en-us/` 为权威英文规范，`doc/zh-cn/` 为结构与内容完全对应的简体中文镜像。

## 指南与参考文档

| 文档 | 面向读者 | 内容概览 |
|---|---|---|
| [user-guide.md](user-guide.md) | 普通用户 | 下载安装、首次启动向导、目录同步模式与按需可用性、多地址网络切换、批量删除确认与文件冲突处理、托盘与菜单栏、命令行与安装器参数、本地数据与卸载清理、故障排查 |
| [platform-notes.md](platform-notes.md) | 用户与开发者 | Windows 11（x64 与 ARM64）及 macOS 14.4+（Apple Silicon）的系统集成实现细节、自动化验证覆盖范围与当前已知限制 |
| [architecture.md](architecture.md) | 开发者 | 双进程拓扑、存储隔离边界、端点 epoch 与静止安全时机切换生命周期、全局安全与数据完整性不变量（`INV-01`–`INV-15`） |
| [functions/INDEX.md](functions/INDEX.md) | 开发者 | 严格单包/单模块单行的职责目录与首选阅读入口声明 |
| [gui.md](gui.md) | 开发者 | 桌面界面架构：主线程区域与响应式信号、服务连接状态、无边框窗口外壳、侧边栏与顶部标签、首次设置引导、设置面板、托盘浮出面板与状态角标、更新与视图测试 |
| [ipc.md](ipc.md) | 开发者 | SyncD JSON-RPC 2.0 协议（`1.13`）、Win32 命名管道与 macOS Unix 域套接字双向身份认证、会话握手、实时进度推送、幂等变更命令、快照与活动结构 |
| [accounts.md](accounts.md) | 开发者 | 账户生命周期、Login Flow v2 浏览器认证边界、Windows 凭据管理器与 macOS 钥匙串存储、崩溃安全的重新认证、多账户隔离与移除、延迟吊销 |
| [engine.md](engine.md) | 开发者 | 进程内 `libsync` 适配器、端点选择策略与切换状态机、跨源传输恢复、文件安全防护、串行调度器、递归文件监听与本地同步根租约 |
| [on-demand.md](on-demand.md) | 用户与开发者 | Windows Cloud Files（`CFAPI`）集成：同步根注册、切换边界处的按需下载排空、完整文件目录原地转换、可用性固定状态、稀疏文件、文件资源管理器导航条目与卸载释放 |
| [url-usage-audit.md](url-usage-audit.md) | 开发者 | 上游 HTTP/WebDAV 请求面审计、凭据注入与重定向拦截规则、跨源 journal 断点续传准入规范 |
| [upstream.md](upstream.md) | 开发者 | Nextcloud Desktop、Nextcloud 服务器 API、Qt、MyGo、Go 与 Windows 的已验证上游契约与平台特性，以及 Nextcloud Desktop 补丁清单 |
| [third-party.md](third-party.md) | 用户与开发者 | 复用的开源组件、原生 C++ 依赖许可证、GPL-3.0 对应源代码义务、图标来源与商标声明 |
| [acceptance.md](acceptance.md) | 开发者 | 产品验证矩阵（`S01`–`S21`、`N01`–`N23`、`R01`–`R22`、`P01`–`P09`）、运行时能力门控与测试边界说明 |
| [development.md](development.md) | 开发者 | 构建前置条件、原生依赖引导、上游引擎与 SyncD 编译命令、快速层与真实服务器测试分层、本地界面开发命令 |
| [packaging.md](packaging.md) | 开发者 | Windows 当前用户图形/命令行安装器、macOS `.app` 与 `.dmg` 打包、PE 与 Mach-O 架构纯度校验、安全时机升级、Ed25519 签名自更新、与官方客户端共存 |
| [ci.md](ci.md) | 维护者 | GitHub Actions 工作流、运行器路由与 Linux 宿主 Darwin 辅助校验、Windows x64/ARM64 与 macOS ARM64 原生构建、分层缓存、发布整理与许可证包生成 |
| [translation-guide.md](translation-guide.md) | 贡献者 | `doc/en-us/` 与 `doc/zh-cn/` 的结构镜像规则、行文规范与中英术语对照表 |
| [version-history.md](version-history.md) | 用户与开发者 | 历次版本发布说明及各版本所使用的上游依赖版本记录 |

## 上游版本基线

Go、MyGo 与 Nextcloud 始终跟踪各自最新的稳定发布版本，而非长期锁定旧分支。`build-lock.json` 记录当前构建基线实际验证的精确标签、提交哈希、有序补丁校验和及原生 C++ 依赖版本：

| 组件 | 跟踪策略 | 当前已验证基线 | 权威定义位置 |
|---|---|---|---|
| Nextcloud MyGo | 产品与 SyncD 版本 | 0.3.5（IPC 协议 `1.13`，控制数据库 schema `13`） | `internal/version/version.go`、`mygo.json`、`backend/CMakeLists.txt`、`protocol/contract.json` |
| Go | 最新稳定版 | 1.27.5 | `go.mod` |
| MyGo | 最新标签 | v1.0.0-beta.18 | `go.mod` |
| MyGo-UI / `purego` / `golang.org/x/sys` | 已发布标签 | v0.3.1 / v0.11.3 / v0.51.0 | `go.mod` |
| Nextcloud Desktop（`libsync`） | 最新稳定版标签 | v35.0.7（23 个补丁：`0001`–`0005`、`0007`–`0024`） | `third_party/nextcloud`、`build-lock.json` |
| Nextcloud Server（测试基线） | 最新稳定版 + 上一支持主版本 | 35.0.4 / 34.0.7 | `build-lock.json`、`tools/test-server.ps1` |
| Qt / QtKeychain | 记录的原生前缀版本 | 6.12.0 / 0.14.0 | `build-lock.json` |
| OpenSSL / SQLite / zlib | 记录的 vcpkg 端口版本 | 3.6.5 / 3.54.1 / 1.3.2 | `build-lock.json` |
| ECM / KArchive / KDSingleApplication / libp11 | 记录的原生前缀版本 | 6.31.0 / 6.31.0 / 1.2.1 / 0.4.21 | `build-lock.json` |
