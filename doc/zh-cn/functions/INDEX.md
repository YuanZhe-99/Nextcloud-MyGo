# 函数索引

每个 Go 包、C++ 模块或工具目录严格占一行：说明其职责以及阅读代码时应首先查看的核心类型、函数或入口脚本。所有关键的 Go 与 C++ 声明均在源码中附带函数说明层文档注释（首句陈述职责，非平凡声明依次补充 `Inputs:`、`Returns:`、`Side effects:` 与 `Notes:`）。

| 包 / 模块 | 职责说明 | 首选阅读入口 |
|---|---|---|
| `cmd/nextcloud-mygo` | 桌面图形界面入口、恢复语言偏好、单实例互斥、托盘与 macOS 程序坞生命周期、配对 SyncD 守护监管、macOS `-apply-update` 应用包替换及演示模式入口 | `main` |
| `internal/version` | 单一产品版本号常量与语义化版本顺序比较函数 | `Version`, `Older` |
| `internal/syncd` | 基于认证 Win32 命名管道与 macOS Unix 域套接字的 JSON-RPC 2.0 客户端、残留套接字恢复、有界 SyncD 启动、诊断、快照投影、幂等操作等待及确定性演示后端 `Mock` | `Client`, `Remote`, `ConnectRemote`, `dialPipe`, `socketLaunchError`, `ConnectionStatus`, `Snapshot`, `Availability`, `Conversion`, `Mock` |
| `internal/gui` | 基于 MyGo 1.0 响应式区域的桌面视图、无边框窗口外壳、侧边栏/窄栏/顶部标签、首次启动图文向导、账户/目录/网络/活动面板、设置面板、托盘浮出面板与状态角标及应用内更新交接 | `App`, `App.view`, `App.region`, `App.act`, `App.do`, `serviceMessage`, `statusView`, `setupServer`, `accountPane`, `networkTab`, `settingsSheet`, `preferenceLanguages`, `diagnosticsPage`, `buildTrayIconSet`, `Tray.openFlyout`, `Tray.openMenu`, `handOver`, `App.windowButtons` |
| `internal/release` | 安装包清单校验、Ed25519 签名更新包生成与验签、Windows `setup -update` 交接启动以及 macOS `.app` 应用包原子替换 | `Manifest`, `Parse`, `Verify`, `SignUpdateFor`, `CheckUpdateFor`, `Update.DownloadFor`, `StartSetup`, `ApplyMacUpdate` |
| `internal/testprofile` | 真实守护进程集成测试的临时配置档案清理与 Windows 重启管理器文件锁诊断辅助库 | `Remove` |
| `locales` | 英文、简体中文、繁体中文与日文 ARB 本地化词表及自动生成的类型安全访问器 | `Catalog`, `Messages`, `In`, `en.json`, `zh-Hans.json`, `zh-Hant.json`, `ja.json` |
| `packaging/windows/setup` | 原生 Go 编写的 Windows 当前用户图形/命令行安装与卸载程序、更新安全时机协商、Cloud Files 同步根释放与文件资源管理器导航条目清理 | `install`, `prepareUpdate`, `uninstallApp`, `releaseOnDemand`, `removeNavigation`, `removeTree`, `runWindow`, `setupLocale` |
| `backend` | 当前用户 C++/Qt 后台守护进程 **SyncD**，负责控制线程 RPC、SQLite 事件持久化、空载检查的内存状态、启动崩溃与迁移防护、系统原生凭据库、Login Flow v2 与重新认证、`libsync`、串行调度、地址切换、递归监视、根租约及脱敏诊断 | `Control`, `Control::cycleFinished`, `Control::publishEvent`, `Startup`, `PipeServer`, `LoginFlow`, `EngineAdapter`, `EngineRuntime`, `Scheduler`, `EndpointPolicy`, `SwitchCoordinator`, `SwitchState`, `RootLease`, `RootWatcher`, `RequestLifetime`, `resumeContextError` |
| `backend/platform/windows` | Windows Cloud Files（`CFAPI`）按需文件集成：与端点无关的同步根注册、按需下载切换门控、完整文件目录原地转换、可用性固定状态、自愈式资源管理器导航条目及安全本地释放 | `OnDemandRoot`, `ownershipError`, `convertExisting`, `conversionError`, `holds`, `navigationTarget`, `navigationClsid`, `reconcileNavigation`, `releaseTree`, `unregister` |
| `backend/platform/macos` | macOS 按需文件平台抽象桩实现（在 macOS File Provider 实现前固定返回 `available() == false`） | `OnDemandRoot::available` |
| `protocol` | SyncD JSON-RPC 2.0 协议 `1.13` 契约清单、JSON Schema、消息示例与 Go/C++ 共享边界测试夹具 | `contract.json`, `message.schema.json`, `folders.schema.json`, `endpoints.schema.json`, `switch.schema.json`, `policy.schema.json`, `reauthentication.schema.json`, `fixtures.json` |
| `patches/nextcloud` | 在 `build-lock.json` 中按顺序记录并校验 SHA-256 的 Nextcloud Desktop 补丁集（`0001`–`0005`、`0007`–`0024`），涵盖无界面构建、CFAPI VFS 嵌入、journal 完整性与空载写入、分块修改上传、本地重命名保留及稀疏文件识别 | `0001-honor-shell-integration-for-cfapi.patch`, `0010-honor-pre-propagation-abort.patch`, `0017-embed-cfapi-vfs-in-sync-service.patch`, `0018-chunk-uploads-that-replace-a-server-file.patch`, `0024-avoid-idle-journal-writes.patch` |
| `tools/checkdocs` | `doc/en-us` 与 `doc/zh-cn` 文档树文件、标题、表格行及代码块结构一致性校验工具 | `main`, `read` |
| `tools/pkg` | 原生 PE 与 Mach-O 架构纯度及动态库导入闭包检查器、DLL/框架收集器、许可证包校验器、Windows `.syso` 资源编译器与 Ed25519 更新签名工具 | `stageCommand`, `manifestCommand`, `check`, `checkMacOS`, `requireNotices`, `resourcesCommand`, `signUpdateCommand` |
| `tools/test-login` | 多通道真实服务器配对守护进程集成测试程序，覆盖 Login Flow v2、双目录同步、地址切换、传输中断恢复与凭据轮换 | `mapFolders`, `exerciseLocal`, `exerciseEndpoints`, `exercisePolicy`, `exerciseActiveCrash`, `exerciseReauthentication` |
| `tools/test-soak` | 加速多账户浸泡测试配套的持续管道重连与事件订阅监控客户端 | `main` |
| `tools` | 跨平台原生依赖引导、打补丁上游引擎与 SyncD 编译脚本、安装包与许可证收集脚本，以及一次性 Nextcloud 服务器容器测试运行器 | `bootstrap-deps.ps1`, `bootstrap-deps-macos.sh`, `build-upstream.ps1`, `build-upstream-macos.sh`, `build-syncd.ps1`, `build-syncd-macos.sh`, `package.ps1`, `package-macos.sh`, `test-all.ps1`, `test-all-macos.sh`, `test-server.ps1` |
