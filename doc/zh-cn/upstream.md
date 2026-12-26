# 上游契约

Nextcloud MyGo 持续跟踪 Nextcloud Desktop、Nextcloud Server、Go 与 MyGo 的最新稳定发布版，并搭配经 `build-lock.json` 精确锁定的原生 C++/Qt 依赖前缀。本文总结塑造 SyncD 与 Windows/macOS 打包流水线的各项上游行为契约、平台特性，以及 `patches/nextcloud/` 下记录的上游补丁清单。

## Nextcloud Desktop

`third_party/nextcloud` 保持与上游未修改的正式发布标签（当前为 `v35.0.7`）一致。SyncD 在进程内直接链接 `libsync` 与 `csync`（Windows 上另链接 `nextcloudsync_vfs_cfapi`），不构建也不分发上游的 Qt Widgets/QML 桌面图形客户端。

| 上游契约 | 在 Nextcloud MyGo 中的架构影响 |
|---|---|
| `BUILD_GUI=OFF` 会跳过上游 GUI 可执行文件及 CTest 测试目标，但 `src/libsync` 依然链接 Qt `Core`、`Network`、`Sql`、`Xml`、`WebSockets`、`Gui`、`Svg`、`Widgets`、`Core5Compat` 以及 `Qt6Keychain`、`KF6Archive`、`OpenSSL`、`libp11`、`SQLite` 和 `zlib` | 引擎构建（`-Mode engine`）与完整上游测试构建（`-Mode tests`，Windows 下配合 `QT_QUICK_CONTROLS_STYLE=Universal`）采用独立构建树分别编译与验证；所有实际链接的 Qt 与原生动态库均按目标平台精确收集并执行架构纯度检查。 |
| `SyncEngine` 通过全局 `s_anySyncRunning` 强制全进程单周期串行，且 `finalize()` 在延迟销毁（`deleteLater`）尚未排空前即发出 `finished` 信号 | `Scheduler` 在跨账户层面严格串行调度每次 `SyncEngine` 周期（`INV-01`），`EngineAdapter` 则在收到信号后显式销毁引擎并排空所有延迟销毁的发现与网络任务，随后才释放 journal 或宣告静止（`INV-05`）。 |
| 上游默认 `SyncJournalDb` 命名、`Account` 与 `HttpCredentials` 均从服务器 URL 派生数据库文件名和钥匙串键名 | SyncD 显式传入 `journals/<folder-id>.sqlite` 路径，使用基于 UUID 的系统凭据库引用保存密码，切换地址时退役旧 `Account` epoch 并挂载全新实例（`INV-02`、`INV-06`）。 |
| `Account::create()` 会通过 `ClientSideEncryption::_account` 与 `OcsUserStatusConnector` 形成强引用环，且 `setCapabilities()` 会重新拉起在线状态与推送服务 | 补丁 `0012` 与 `0015` 使无界面账户在创建和更新能力集时始终不启动用户状态、推送及客户端状态服务；`EngineAdapter` 在拆卸时清理未使用的 `ClientSideEncryption` 回环引用，确保退役账户与 `QNetworkAccessManager` 确定性归零释放。 |
| `aboutToPropagate` 无内置中止分支，命令行模式下 `handleMassDeletion` 会跳过批量删除提示，且 `promptUserBeforePropagation`（传入 `true` 表示取消）采用延迟销毁 | 补丁 `0010` 在构造 `OwncloudPropagator` 前响应预传播中止请求；SyncD 在此基础上为所有目录统一实施绑定摘要的一次性批量删除确认门控（`INV-13`）。 |
| `SyncJournalDb::commitInternal` 仅打印 SQLite 提交失败日志而未跨 `close()` 保留错误状态，且 `SqlDatabase::openHelper` 在完整性校验失败时可能自动删库重建 | 补丁 `0011` 暴露跨关闭/重开粘性保留的 `hasCommitError()` 状态；补丁 `0013` 针对同步 journal 禁用自动重建，确保损坏的 journal 原字节保留并失败关闭（`INV-02`）。 |
| `PropagateDownloadFile::updateMetadata` 在明文文件下载完成时误按空的加密文件名键删除断点记录 | 补丁 `0014` 统一使用传输开始时 `setDownloadInfo` 写入的同一文件键清理续传记录，防止已完成的下载残留 `DownloadInfo` 行而阻断后续跨源切换（`INV-09`）。 |
| `PropagateRemoteMove::slotMoveJobFinished` 在 `MOVE` 因任何原因（含网络中断）失败时都会将本地文件改回旧名 | 补丁 `0019` 在 `MOVE` 未获服务器应答或收到 `502`/`503`/`504` 时保留本地重命名与旧 journal 记录，待下一周期按本地 inode 重新配对发送 `MOVE`，仅在收到明确的 `4xx`/`500`/`507` 业务拒绝时回退原名（[engine.md](engine.md#完成与安全)）。 |
| 上游源码带有 `GPL-2.0-or-later` 及多种宽松文件级 SPDX 许可证头 | Nextcloud MyGo 以 `GPL-3.0` 发布，完整保留所有上游文件头，并在每个发布包中随附全套许可证正文、`SOURCE.txt` 及 `patches/nextcloud/` 补丁集（[third-party.md](third-party.md)）。 |

### 已记录补丁清单

`build-lock.json` 按应用顺序记录 `patches/nextcloud/` 中的 23 个活动补丁，并校验其 SHA-256。

| 补丁编号 | 用途说明 |
|---|---|
| `0001`–`0004` | 无界面与多配置构建清理：关闭 `BUILD_GUI` 或 `BUILD_SHELL_INTEGRATION` 时干净隔离 CFAPI/外壳目标、生成 Windows 公共图标配置头，并修正多配置生成器下的测试头文件路径。 |
| `0005` | 在超时或拆卸销毁借用的 VFS 实例前，先汇合本地发现阶段的工作线程，消除析构竞态崩溃。 |
| `0007`–`0009` | 上游测试隔离：在多配置构建中准确定位 CLI 二进制、为 provisioning 测试子进程分配临时配置目录，并隔离外壳 IPC 测试管道名称。 |
| `0010`–`0015` | SyncD 引擎核心契约：传播前安全中止（`0010`）、journal 提交失败粘性可观测（`0011`）、无界面 `Account` 创建与能力更新隔离（`0012`、`0015`）、损坏 journal 原字节保留（`0013`）以及已完成下载续传记录清理（`0014`）。 |
| `0016` | 纯测试补丁：在不改动库源码的前提下证明跨源切换后 `chunking-v2` 分块会话可无缝续传、丢失应答的最终 `MOVE` 可按校验和直接接纳。 |
| `0017` | 支持单独构建不含资源管理器外壳扩展 DLL 的 Windows `BUILD_CFAPI_VFS` 插件，引入与地址无关的 `syncRootAccountId`，省略未注册的 COM 处理类 CLSID，并暴露 `refuseNewRequests` / `hasRequestsInFlight` 切换静止门控。 |
| `0018`–`0019` | 网络故障下的数据安全：替换已有服务器文件时强制使用 `chunking-v2` 分块上传以防原地截断（`0018`），以及在 `MOVE` 未获应答或网关错误时保留用户的本地重命名（`0019`）。 |
| `0020`–`0023` | Windows Cloud Files 与服务器 ETag 精确性：跨单周期引擎实例传递 `_restartedSyncAfterDiscovery`（`0020`）、要求同时具备云重解析标签与 `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` 才判定为未下载占位文件以保护 NTFS 稀疏文件（`0021`）、在相同同秒 ETag 下通过服务器大小变化识别远端更新（`0022`），以及修复按需列目录写入 `FileIdentity` 时的缓冲区越界读取（`0023`）。 |
| `0024` | 服务器数据指纹相同时跳过重写，成功且只读的周期保留 journal 中的 `last_sync`。首次记录时间、journal 有实际变更或周期失败时仍沿用上游写入逻辑。 |

### 现代云文件框架

在 **Windows** 上，`src/libsync/vfs/cfapi`（`VfsCfApi`、`HydrationJob`、`CfApiWrapper`）驱动按需文件目录（[on-demand.md](on-demand.md)）：

- **与端点无关的同步根及安全注销**：补丁 `0017` 使用不可变账户 UUID 替代 `user@host` 构造同步根 ID，省略未注册的外壳扩展 CLSID，并使 SyncD 仅调用 `CfApiWrapper::unregisterSyncRoot` 注销自身同步根（避免调用 `unregisterFolder` 误删官方客户端在 `HKCU` 下注册的共享外壳扩展类）。
- **按需回调跨线程排空**：Cloud Files 在系统工作线程触发按需下载与目录填充回调，并在局部事件循环中阻塞等待 VFS/控制线程完成处理。补丁 `0017` 新增的 `Vfs::refuseNewRequests` 与 `Vfs::hasRequestsInFlight` 由回调自身精确计数，使 SyncD 能在退役账户 epoch 前安全排空在途请求。
- **已有完整文件目录的原地转换**：上游 `SyncEngine::switchToVirtualFiles` 以空条目调用占位转换；SyncD 改为通过只读读取 journal 记录执行 `OnDemandRoot::convertExisting`，为所有目录与未修改文件赋予精确的远端 `fileId`，其余普通文件则交由上游发现阶段免下载的 `UPDATE_METADATA` 自动补齐（[on-demand.md](on-demand.md#完整文件目录的自动转换)）。
- **NTFS 稀疏文件与未下载占位文件属性区分（补丁 `0021`）**：Windows Cloud Files 通过云重解析标签与 `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` 将未下载占位文件与已下载文件或普通 NTFS 稀疏文件严格区分开来：

| NTFS 文件状态 | 文件属性标志 | 重解析标签 | CF 占位状态 |
|---|---|---|---|
| 未下载的仅在线占位文件 | `0x00401620` | `0x9000401A` | `0x39`（`PARTIAL`） |
| 已固定但尚待下载的占位文件 | `0x00481620` | `0x9000401A` | `0x39`（`PARTIAL`） |
| 已下载且已同步的占位文件 | `0x00000420` | `0x9000601A` | `0x09`（`IN_SYNC`） |
| 已转换为占位文件的本地非空 NTFS 稀疏文件 | `0x00000620` | `0x9000601A` | `0x09`（`IN_SYNC`） |
| 普通 NTFS 稀疏文件（非占位文件） | `0x00000220` | `0` | `0` |

- **单周期发现重扫（补丁 `0020`）、资源管理器导航条目与列目录身份（补丁 `0023`）**：SyncD 在单周期引擎实例间传递 `_restartedSyncAfterDiscovery`（[engine.md](engine.md#按需目录中的本地删除)），在 `HKCU` 下写入基于系统 `shell32.dll` 的导航窗格快捷入口（[on-demand.md](on-demand.md#导航窗格条目与图标)），并在 `OnDemandRoot::holds` 中同时兼容补丁 `0023` 的精确 UTF-8 `fileId` 字节与原地转换写入的带结束符 UTF-16 `fileId`（[on-demand.md](on-demand.md#本地删除)）。

在 **macOS** 上，上游 `NextcloudFileProviderKit`（`shell_integration/MacOSX/`）独立维护网络栈、App Group 存储并依赖付费 Apple Developer Program 专属权限，无法直接纳入 `libsync` 单写入者 journal 边界；因此 SyncD 在 macOS 上如实报告 `virtualFiles: false` 并提供完整本地文件同步。

## Nextcloud 服务器 API

| 服务器行为 | 在 SyncD 中的处理策略 |
|---|---|
| **Login Flow v2**（`/index.php/login/v2`）在系统默认浏览器完成认证并签发客户端专用应用密码 | SyncD 负责轮询并将应用密码直接写入系统凭据库；图形界面全程不接触应用密码。 |
| **WebDAV `oc:id` 与 `oc:fileid`**：`oc:id` 包含服务器实例命名空间，而 `oc:fileid` 仅在单实例内部唯一 | 命名空间核验（`backend/namespace.*`）始终比对账户根与目录根的完整 `oc:id`（`INV-04`）。 |
| **写操作丢失应答后的幂等发现对账**：`MOVE` 保持 `oc:fileid` 不变，`chunking-v2` 的最终 `MOVE` 仅在文件拼装完成后才返回 | 绝不重放未确认写请求；下一周期通过完整远端发现按 `oc:fileid` 识别重命名条目、按内容校验和接纳已拼装上传（`INV-08`）。 |
| **覆盖已有文件的单次 `PUT` 原地覆写**：Nextcloud 处理替换已有文件的单次 `PUT` 时直接覆写原文件而不经 `.part` 暂存，请求体截断会留下残缺文件 | 补丁 `0018` 将所有覆盖已有文件的非空修改统一走 `chunking-v2` 分块上传，由最终 `MOVE` 在服务器端原子替换（[engine.md](engine.md#完成与安全)）。 |
| **底层不可达的 `files_external` 外部存储**：挂载源消失时服务器在父目录 `PROPFIND` 中省略该项或返回空 `207` 列表 | 凡会移除 journal 中已记录挂载点（`M`）或其下全部基线文件的周期均以 `DISCOVERY_INCOMPLETE` 安全挂起（`INV-07`）。 |
| **同一秒内覆写复用相同 `ETag`**：Nextcloud 35 在一秒内连续两次写入同一文件时可能保持 `ETag` 不变 | 补丁 `0022` 将相同 `ETag` 下服务器字节大小不同的文件视为远端已变更（排除目录与端到端加密条目；[on-demand.md](on-demand.md#已知风险)）。 |

## Qt

| 行为特性 | 在 SyncD 中的处理策略 |
|---|---|
| **原生 Windows ARM64、Windows x64 与 macOS ARM64 SDK（`Qt 6.12.0`）** | 从官方在线仓库下载并校验 SHA-1；Windows ARM64 构建期仅借用宿主 Qt 代码生成工具（`moc`、`rcc`），产物不含任何非原生文件；macOS 通用框架在打包时裁剪为纯 `arm64`。 |
| **HTTP `CONNECT` 代理隧道无应答直接关闭**会导致同一个 `QNetworkAccessManager` 上带请求体的请求（`PROPFIND`）及后续请求一直卡到传输超时 | SyncD 在每次未成功的同步周期后调用 `resetNetworkAccessManager()` 重建网络管理器（[engine.md](engine.md#完成与安全)），且故障注入测试中继对故障源统一返回明确的 `503` 拒绝（[development.md](development.md#测试分层)）。 |

## MyGo

| 行为特性 | 在 Nextcloud MyGo 中的处理策略 |
|---|---|
| **原生支持 `windows/arm64`、`windows/amd64` 与 `darwin/arm64`** | 图形界面与平台辅助程序均直接编译为目标架构原生机器码，无需 x64 仿真，也不依赖 WebKit 或 Electron。 |
| **Go `tool` 工具依赖声明（`go tool mygo …`）** | 构建工具版本随 `go.mod` 精确锁定，确保本机开发与 CI 环境完全一致。 |

## Go

| 行为特性 | 在 Nextcloud MyGo 中的处理策略 |
|---|---|
| **Windows `AppData` 目录下的 `os.RemoveAll`**：以 `OBJ_DONT_REPARSE` 打开子目录时，在新版 Windows 11 上直接位于 `%APPDATA%` 或 `%LOCALAPPDATA%` 下的非空顶层目录可能报 `STATUS_REPARSE_POINT_ENCOUNTERED`（`too many levels of symbolic links`）失败 | Windows 卸载程序（`packaging/windows/setup` 中的 `removeTree`）与真实守护进程测试清理辅助库（`internal/testprofile.Remove`）均改用自底向上的 `os.Remove` 递归清理目录。 |

## Windows

| 行为特性 | 在 Nextcloud MyGo 中的处理策略 |
|---|---|
| **多进程同一时刻并发调用 `CredWriteW` / `CredDeleteW`**：多个独立进程同时读写 Windows 凭据管理器偶发丢失更新 | SyncD 对同一配置档案的所有凭据写入严格在单一控制线程串行执行；CTest 中所有访问 Windows 凭据管理器的测试目标共享同一个 `RESOURCE_LOCK`（`backend/CMakeLists.txt`），避免并行测试进程互相争用。 |
