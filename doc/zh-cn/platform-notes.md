# 平台说明

Nextcloud MyGo 支持 **Windows 11（原生 ARM64 与 x64）** 和 **macOS 14.4+（Apple Silicon）**。本文总结各操作系统在后台同步服务（**SyncD**）、本机 IPC 安全、系统凭据托管、文件系统监听、按需文件与打包签名方面的具体实现，以及自动化验证覆盖范围和当前已知限制。

## 平台概览

| 平台 | 处理器架构 | 本机 IPC 与配对校验 | 系统凭据库 | 文件系统与按需文件同步 | 安装包与签名机制 |
|---|---|---|---|---|---|
| **Windows 11** | 原生 ARM64、x64 | Win32 命名管道（`\\.\pipe\Nextcloud-MyGo-<sid>-<hash>-v1`），登录会话 SID DACL + 双向进程 PID/路径校验 | Windows 凭据管理器（`CredWriteW` / `CredReadW`，当前用户通用凭据） | NTFS 根租约、`ReadDirectoryChangesW` 子树监听、Windows Cloud Files（`CFAPI`）按需占位文件与文件资源管理器导航条目 | 当前用户图形/命令行安装器（`setup.exe` / `uninstall.exe`），Ed25519 签名应用内更新（无 Authenticode 证书） |
| **macOS 14.4+** | Apple Silicon（`arm64`） | Unix 域套接字（`~/Library/Caches/Nextcloud-MyGo/<hash>-v1.sock`），`0700`/`0600` 权限 + `getpeereid` / `LOCAL_PEERPID` / `proc_pidpath` | macOS 钥匙串服务（`kSecClassGenericPassword`，服务名 `Nextcloud-MyGo`） | APFS/HFS+ 卷 UUID 与 `flock` 根租约、FSEvents 递归监听、完整文件同步（`virtualFiles: false`） | 自包含 `Nextcloud MyGo.app` 与 `.dmg`，Apple Development 代码签名（未提交 Apple 公证），Ed25519 签名应用包更新 |

## Windows

- **当前用户非特权运行与动态库隔离**：`Nextcloud-MyGo.exe` 与 `nextcloud-mygo-syncd.exe` 始终在当前登录用户的中等完整性级别（`asInvoker`）下运行。Windows 安装程序检测到自身处于 UAC 管理员提权令牌下时会直接拒绝执行，防止启动提权的应用或 SyncD 实例（否则普通用户进程将无法打开共享互斥体或命名管道）。在已安装的目录布局下（可执行文件旁存在 `qt.conf`），SyncD 启动时即调用 `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_APPLICATION_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32)`、清空 `SetDllDirectory("")` 并移除环境变量中的 `QT_PLUGIN_PATH`，确保所有 DLL 与 Qt 插件仅从当前版本目录和 `System32` 加载。
- **双向认证的命名管道 IPC**：SyncD 使用 `PIPE_REJECT_REMOTE_CLIENTS`、`FILE_FLAG_FIRST_PIPE_INSTANCE` 以及仅授权当前登录会话 SID（且不授予客户端创建新管道实例权限）的显式 DACL 创建重叠 I/O 命名管道。Go 客户端（`internal/syncd`）与 SyncD 在接受 `session.hello` 前均会核验对端进程 PID、用户/会话 SID 以及配对可执行文件路径。
- **NTFS 同步根租约与超长路径支持**：`RootLease`（`backend/root_windows.cpp`）仅接纳本机固定 NTFS 卷上的普通目录，打开同步根及各级祖先目录句柄并禁止删除共享，通过当前用户跨进程内核互斥体与祖先存在事件阻止相同或嵌套的同步目录映射，拒绝 `DefineDosDevice` 驱动器别名与外部重解析点，并统一采用扩展长度路径（`\\?\`）扫描目录树，使超过 `MAX_PATH`（260 字符）的深层路径也能正常校验与同步。
- **Windows Cloud Files（`CFAPI`）按需同步与资源管理器导航**：SyncD 在进程内加载上游 `nextcloudsync_vfs_cfapi.dll` 插件（构建时剥离耦合 GUI 的资源管理器外壳扩展 DLL），提供按需占位文件、三种可用性固定状态（**始终保留在此电脑上**、**按需文件**、**释放空间**）及已有完整文件目录的原地无损转换（[on-demand.md](on-demand.md)）。按需文件与完整文件目录共享基于系统原生 `shell32.dll` 的 `HKCU` 文件资源管理器导航窗格快捷入口，SyncD 在运行期间自动巡检与重建该入口，并在没有账户或同步目录时自动注销。当宿主机未运行 `CldFlt` 微过滤器服务时（例如精简版 Windows Server 镜像），SyncD 会自动报告 `virtualFiles: false` 并以完整文件模式运行。
- **网络与休眠唤醒监听**：SyncD 订阅 IP Helper 网卡/地址/路由变更通知（`NotifyIpInterfaceChange` / `CancelMibChangeNotify2`），并在控制线程上通过进程私有的仅消息窗口接收 `WM_POWERBROADCAST` 挂起与唤醒广播，在系统唤醒瞬间立即使休眠前的健康探测失效，并重置 IPC 对端超时计时器。
- **原生架构纯度检查**：`tools/pkg check` 逐一检查 `x64` 与 `ARM64` 安装包中的全部 PE 二进制文件，拒绝任何跨架构映像、`ARM64EC`、未闭合的 DLL 导入以及缺失图标资源（`RT_GROUP_ICON`）的可执行文件。微软官方仅以 `ARM64X` 形态提供的 Visual C++ 运行时 DLL 是 Windows ARM64 包中唯一允许的混合映像例外（原生 ARM64 进程仅映射其原生 ARM64 代码页）。

## macOS

- **原生 Apple Silicon 应用包（`arm64`，最低系统要求 `14.4`）**：`Nextcloud MyGo.app` 内置无 cgo 依赖的 `Nextcloud-MyGo`（`CGO_ENABLED=0`，通过 `purego` 调用 `libproc` 与 CoreGraphics 空闲检测）和原生 `nextcloud-mygo-syncd`，以及裁剪为纯 `arm64` 架构的 Qt 6 框架与插件、`libsync`/`csync`、`QtKeychain`、`KArchive`、`OpenSSL`、`SQLite`、`zlib` 和 `libp11`。`tools/pkg check -os darwin -arch ARM64` 校验每一个 Mach-O 文件，确保零 `x86_64` 通用切片、零 `/opt/homebrew` 或 `/usr/local` 外部动态库引用、所有 `@rpath` 均在应用包内闭环，且完整通过 `codesign --verify --deep --strict` 严格签名校验（[packaging.md](packaging.md#macos-应用包与-dmg)）。
- **认证的 Unix 域套接字 IPC**：SyncD 在 `0700` 权限目录下绑定独占套接字 `~/Library/Caches/Nextcloud-MyGo/<profile-hash>-v1.sock`（套接字权限 `0600`，配合独占 `.lock` 文件锁）。服务端通过 `getpeereid` 与 `LOCAL_PEERPID` 校验客户端身份，Go 客户端则校验目录与套接字属主、`LOCAL_PEERCRED` UID 以及通过 `LOCAL_PEERPID` + `proc_pidpath` 解析出的服务端真实程序路径。
- **钥匙串、APFS/HFS+ 根租约与 FSEvents**：应用密码保存在当前用户的登录钥匙串中（`kSecClassGenericPassword`，服务名 `Nextcloud-MyGo`）。`RootLease`（`backend/root_darwin.cpp`）借助 `DiskArbitration` 与 `getattrlist`（`ATTR_VOL_UUID`）校验本机固定 APFS 或 HFS+ 卷，通过层级 `flock` 文件锁实现跨进程目录互斥，并拒绝符号链接、网络挂载卷及外部 File Provider 无数据占位文件（`SF_DATALESS`）。递归目录监听采用 `FSEvents`（`kFSEventStreamCreateFlagFileEvents`），网络与电源状态监听采用 `SCDynamicStore` 与 `IOKit` 休眠/唤醒通知。
- **窗口外观、菜单栏与程序坞集成**：窗口采用 `TitleBarHiddenInset` 原生保留 AppKit 红绿灯窗口按钮，并与 14 pt 圆角内容面板顶栏垂直居中对齐。`80×64` 高清菜单栏图标可实时跟随系统壁纸明暗变化并独立保留彩色状态角标；**设置 › 常规**中默认开启**关闭窗口时隐藏程序坞图标**，关闭主窗口后自动切换为清爽的纯菜单栏后台模式，重新打开窗口时立即恢复程序坞图标。
- **完整文件同步范围**：在 macOS 上，SyncD 报告 `virtualFiles: false`（`backend/platform/macos/ondemand_macos.cpp`），所有目录均使用完整本地文件同步。接入 Apple `FileProvider` 按需文件框架需要付费 Apple Developer Program 专属权限配置与 App Group XPC 架构支持，留作后续工作。

## 验证覆盖范围

- **持续集成与 Linux 宿主 Darwin 辅助检查（`ci.yml`、`build.yml`、`macos-under-linux.yml`）**：执行工作流 `actionlint` 校验、`.github/scripts` 交付脚本单元测试、`gofmt`、`go mod tidy -diff`、`go mod verify`、`go vet`、Go 单元测试（默认模式与 `CGO_ENABLED=0`）、`go tool mygo vet .`、`go tool mygo i18n check`（`en`、`zh-Hans`、`zh-Hant`、`ja` 四语词表）及 `go run ./tools/checkdocs`。涉及代码改动时，在原生 **Windows x64**（`windows-latest`）、**Windows ARM64**（`windows-11-arm`）与 **macOS ARM64**（`macos-latest` 或配置的 `mygo-native` 运行器）上引导构建锁定的 C++ 原生依赖树、打补丁的 Nextcloud Desktop 引擎及 SyncD，运行全部 SyncD CTest 契约目标（Windows 25 个，macOS 24 个，不含仅限 Windows 的 `SyncDOnDemandContracts`）与真实 Go ↔ C++ 命名管道 / Unix 套接字恢复测试套件，并在 macOS 上完成 `.dmg` 打包与实包套接字核验。此外，`macos-under-linux.yml` 提供免 Apple SDK 的 Linux 辅助检查，交叉编译 `CGO_ENABLED=0` 的 `darwin/arm64` Go 图形界面（`./cmd/nextcloud-mygo`）并通过最新稳定版 `owngoal` 验证器核验 Mach-O 架构头（[ci.md](ci.md#运行器路由与-linux-darwin-辅助检查)）。
- **打补丁上游引擎回归套件**：搭载 23 个已记录补丁（`0001`–`0005`、`0007`–`0024`）的 Nextcloud Desktop `v35.0.7` 在 Windows 上通过 `101/101` 个 CTest 目标（QML 离屏测试使用 `QT_QUICK_CONTROLS_STYLE=Universal`；自动排除会写入宿主机开机启动项的 `UtilityTest`，并通过 `tools/test-cfapi-upstream.ps1` 独立运行 `SyncCfApiTest` 且强制校验零残留同步根）。
- **真实服务器与故障注入测试套件（`tools/test-all.ps1 -Tier server`、`tools/test-ondemand.ps1`、`tools/test-soak.ps1`）**：针对一次性 Nextcloud Server `35.0.4` 与上一支持主版本 `34.0.7` 容器验证超过 36 项端到端场景，覆盖双向 WebDAV 同步、超 4 GiB 分块上传、传输中途断连、`PUT`/`MOVE`/`DELETE` 应答丢失对账、切换状态机全部 5 个持久化阶段的进程强杀恢复、命名空间/TLS/重定向安全隔离、多账户并发隔离与存储配额耗尽、模拟系统挂起唤醒故障转移、Windows Cloud Files 按需下载/原地转换/可用性固定/稀疏文件全生命周期，以及 1 小时 24 倍时钟加速多账户浸泡测试（[acceptance.md](acceptance.md)、[development.md](development.md)）。

## 已知限制

- **代码签名与系统首次启动提示**：Windows 安装程序未附带 Authenticode 数字签名（首次安装时 SmartScreen 会弹出提示）。macOS 发布包使用 Apple Development 证书签名而未经过 Apple 公证（通过浏览器下载后首次启动需在系统设置中允许一次，或移除 `com.apple.quarantine` 隔离属性）。应用内更新仍通过内置于 `mygo.json` 的公钥严格校验 Ed25519 签名。
- **macOS 按需文件与 Intel Mac**：macOS 安装包目前面向运行 macOS 14.4+ 的 Apple Silicon（`arm64`）设备，仅支持完整文件同步（`virtualFiles: false`，未内置 macOS File Provider 扩展）。暂不构建 Linux 与 Intel（`x86_64`）macOS 安装包。
- **Windows 文件资源管理器外壳叠加图标**：SyncD 仅嵌入 Windows Cloud Files VFS 插件而未构建上游耦合 GUI 的资源管理器外壳扩展 DLL，因此资源管理器使用 Windows 原生的云状态列图标、下载进度条和可用性菜单，不展示自定义 Nextcloud 文件锁定/共享叠加角标与服务器缩略图。
- **不支持的目录类型**：Nextcloud 端到端加密（`E2EE`）目录、网络映射盘、非 NTFS（Windows）或非 APFS/HFS+（macOS）分区，以及包含目录联接点（Junction）、符号链接或其他同步客户端占位文件/journal 的目录树会在传播前被安全拒绝（`UNSUPPORTED_FOLDER_MODE` / `FOLDER_OWNED`）。
- **按单周期统计删除阈值与硬性安全锁存**：批量删除保护将每次同步周期与上一版 journal 基线单独对比，不会跨多个独立周期累加零散删除。硬性目录安全阻塞（`JOURNAL_ERROR`、`FOLDER_ROOT_CHANGED`、`UNSUPPORTED_FOLDER_MODE`）会一直保持锁存直至 SyncD 重启，防止自动重试掩盖底层存储异常。
- **同一秒内同字节大小的服务器覆写**：补丁 `0022` 能够在服务器同一秒内覆写文件且复用相同 `ETag` 时通过字节大小变化识别远端修改；但若一秒内的两次覆写恰好保持完全相同的字节大小与 `ETag`，标准 WebDAV 元数据将无法区分（[on-demand.md](on-demand.md#已知风险)）。
- **Windows 卸载作用范围**：Windows 卸载程序负责释放当前配置档案（默认档案或 `NEXTCLOUD_MYGO_PROFILE` 指定档案）注册的 Cloud Files 同步根。若控制数据库已被手工删除但系统中仍残留孤立同步根，卸载程序会中止并列出对应目录，而不会直接删除程序导致仅在线占位文件失效（[packaging.md](packaging.md#卸载)）。
