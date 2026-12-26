# 按需文件（Windows Cloud Files）

在 Windows 11 上，按需文件目录将服务器上的远端文件映射为轻量的 Windows Cloud Files（`CFAPI`）占位文件：文件资源管理器立即展示每个文件的名称、字节大小与修改时间，而文件内容仅在应用程序实际打开该文件时才按需下载（hydration）。

当 SyncD 链接了同步引擎、控制数据库状态可用且 `OnDemandRoot::available()` 确认宿主机 Windows Cloud Files 微过滤器（`CldFlt`）正常运行时，SyncD 会宣告 `virtualFiles: true`。Windows 上新建同步目录默认选用**按需文件**（向导中也可切换为**完整文件**），已有的完整文件目录还可原地无损转换为按需占位文件而无需重新下载（见[下文](#完整文件目录的自动转换)）。在 macOS 上，`OnDemandRoot::available()` 返回 `false`，目录统一采用完整本地文件同步。

## 复用的上游代码

SyncD 直接加载上游 Nextcloud Desktop 的 CFAPI VFS 插件（`src/libsync/vfs/cfapi`、`nextcloudsync_vfs_cfapi.dll`）并将其挂载至 `SyncEngine`。发现阶段的占位文件创建、按需下载、释放空间、固定状态（Pin State）继承及虚拟目录按需列举均复用上游经过长期验证的实现，并通过补丁 `0017` 适配无界面多地址守护进程（[upstream.md](upstream.md#现代云文件框架)）：

- **`BUILD_CFAPI_VFS`**：单独编译 `nextcloudsync_vfs_cfapi.dll`，不构建依赖上游 GUI 代码的资源管理器外壳扩展 DLL。Windows 文件资源管理器原生提供云状态列图标、下载进度提示以及**始终保留在此设备上**和**释放空间**右键菜单（省略自定义 Nextcloud 锁定/共享叠加角标与服务器缩略图）。
- **与服务器地址无关的同步根 ID（`VfsSetupParams::syncRootAccountId`）**：将系统同步根注册键中的 `user@host[:port]` 替换为 SyncD 不可变的账户 UUID，使切换服务器地址时绝不会产生重复的资源管理器同步根。
- **纯净的 COM 类注册**：不写入任何未注册的缩略图、自定义状态或导航处理程序 CLSID，杜绝资源管理器误调用本机其他客户端的外壳扩展。
- **切换静止门控接口（`Vfs::refuseNewRequests`、`Vfs::hasRequestsInFlight`）**：支持在地址切换或卸载运行时前拒绝新到达的按需请求，并精确等待正在执行的按需下载与目录填充回调全部归零。

## 注册

`OnDemandRoot`（`backend/platform/windows/`）在每个绑定 epoch 下以当前普通用户权限（无需管理员提权）注册并连接同步根：

- **同步根标识**：写入 `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager` 下的 `Nextcloud-MyGo!<用户 SID>!<账户 ID>!<目录 ID>`。
- **提供程序与显示名称**：提供程序标识固定为 `Nextcloud-MyGo`（与官方客户端的 `Nextcloud!...` 完全隔离），显示名称为 `Nextcloud MyGo - <目录名>`。

注册前，SyncD 会确认目标路径位于本机固定 NTFS 分区且既不是也未嵌套在任何其他 Cloud Files 同步根之内（否则拒绝并返回 `FOLDER_OWNED`），同时核实 `CldFlt` 服务已启动（在未启用 `CldFlt` 的精简版 Windows Server 上如实返回 `UNSUPPORTED_CAPABILITY` / `UNSUPPORTED_FOLDER_MODE`，绝不误报为 `FOLDER_OWNED`）。对于已在 `control.sqlite` 中配置且本地目录身份一致的按需目录，若系统更新清除了 `SyncRootManager` 注册表项而 NTFS 仍在该精确目录上保留 `Nextcloud-MyGo` 同步根标识（`SyncRootFileId`）且无其他 `SyncRootManager` 条目占用该路径，SyncD 会自动重建 `SyncRootManager` 注册项而不会误报 `FOLDER_OWNED`。`RootLease(path, true)` 允许目录根自身的 Cloud Files 重解析标签及树内自有占位文件，继续拦截符号链接、目录联接点与第三方占位文件，并在预检扫描时跳过尚未填充的虚拟子目录以免触发自我回环列举。

## 请求与切换边界

每次按需下载（hydration）与虚拟目录填充请求均运行在当前生效的端点 epoch 下，复用该 epoch 限源绑定的 `QNetworkAccessManager`，确保凭据始终仅发往用户已批准的服务器源（`INV-03`）。

当账户为切换服务器地址或重新认证而进入静止排空阶段时（`INV-05`）：
1. SyncD 关闭该账户下的所有 `OnDemandRoot`（调用 `refuseNewRequests`）：此后新到达的按需打开请求会立即快速失败，而已在传输中的按需下载则与常规同步传输一样继续完成。
2. 唯有当同步引擎周期与在途 Cloud Files 回调同时降为零时，账户才算抵达静止边界。
3. 退役流程断开并销毁旧 `OnDemandRoot`（从而彻底释放旧 `Account`），随后重绑定流程在同一个操作系统同步根注册项下将新 `OnDemandRoot` 连接到新 epoch 的 `Account`。在同步根短暂断开期间（或 SyncD 未运行时），应用程序打开仅在线占位文件会收到系统标准的“云文件提供程序暂不可用”错误——绝不会读到空文件——而已下载到本地的文件在离线状态下始终可正常读取。

## 按需下载期间崩溃

若 SyncD 在按需下载文件半途意外终止，Windows Cloud Files 会直接令该次文件打开请求失败。由于上游仅在整份文件内容下载并校验完毕后才会更新 `SyncJournalDb`，该条目在 journal 与文件系统中仍保持虚拟仅在线状态；SyncD 重启后再次打开该文件即可从头完整重新下载。

## 完整文件目录的自动转换

Windows 上已有的完整文件目录（无论是从早期完整文件数据库 schema 升级而来，还是用户在目录菜单中主动点击**改用按需文件**）均可原地转换为 Cloud Files 占位文件，全程不删除、不重新下载也不重新上传已同步内容，且不改动或重建同步 journal。

`Control::attachFolder` 驱动持久化的转换状态机（`folders.conversion` 取值 `''`、`pending`、`converting`、`converted`，辅以 `folders.conversion_reason`）：

1. **资格预检（`OnDemandRoot::conversionError`）**：检查当前系统是否支持 Cloud Files、路径是否为合法本机固定 NTFS 目录（否则记录 `UNSUPPORTED_FOLDER_MODE`）以及是否与其他同步根冲突（`FOLDER_OWNED`）。不满足条件的目录保持 `full` 模式并记录 `pending` 及原因码，后续每次启动自动重试。
2. **事务翻转**：符合条件的目录在触碰任何磁盘文件之前，先在单事务中将数据库更新为 `mode = 'onDemand'` 与 `conversion = 'converting'`，使 `RootLease` 在崩溃重启后也能接纳转换中途普通文件与占位文件并存的目录树。
3. **有界控制线程转换（`Binding::convertExisting`）**：`EngineAdapter` 完成同步根注册与连接后，在首个同步周期启动前于控制线程执行 `OnDemandRoot::convertExisting`。
4. **标记完成**：挂载成功后，数据库记录提交为 `conversion = 'converted'`。

### 转换流程处理的内容

`OnDemandRoot::convertExisting` 以纯只读方式读取 `SyncJournalDb`（绝不写入 journal、不删除也不释放本地数据，并保留原有的固定状态）：

- **所有子目录**无条件全部转换（上游发现阶段可自动通过 `UPDATE_METADATA` 修复普通文件，但对未转换的普通目录没有自动修复路径）。
- **已同步文件**在控制线程 `3 s` 时间预算内（`EngineAdapter::conversionBudgetMs`，常规硬件约可转换 2,000 个小文件）逐一转换，且**仅转换当前磁盘字节大小与修改时间仍与 journal 记录完全一致的文件**——任何本地已修改但尚未上传的文件绝不会被标为“已同步”，防止用户随后执行“释放空间”时丢失未上传内容。
- 转换生成的占位文件写入 journal 中精确的远端 `fileId`，并标记为**已下载且已同步（hydrated & in-sync）**。已是占位文件的条目、缺失条目、排除列表名称、`.lnk` 快捷方式以及处于待删除状态的句柄均安全跳过（被其他程序独占打开的文件仍能成功转换，因为 `convertToPlaceholder` 以零数据访问权限打开句柄）。超出 3 秒预算剩余的未修改普通文件会在首次按需同步周期的发现阶段由上游自动通过 `UPDATE_METADATA` 原地补齐占位元数据，零网络下载。

### 崩溃与回滚

| 中断发生位置 | 重启后状态 | 恢复行为 |
|---|---|---|
| 模式翻转事务提交之前 | `full`, `pending` | 下次挂载时从头重试资格检查与转换 |
| 模式翻转之后、`converted` 提交之前 | `onDemand`, `converting` | 幂等重跑 `convertExisting`（自动跳过已转换完成的占位文件） |
| `converted` 提交之后 | `onDemand`, `converted` | 作为标准按需目录正常运行，永不再次转换 |

若 `EngineAdapter` 构造过程在 `converting` 阶段抛出异常（例如 journal 损坏不可读或账户需重新登录，此时尚未运行任何按需周期、不存在仅在线占位文件），`OnDemandRoot::unregister` 会将已转换的占位文件全部无损还原为普通本地文件，并将目录状态回退至 `full` + `pending` 及对应原因码。

## 可用性

用户可在**目录**标签页的目录 `⋯` 菜单中通过 `folders.setAvailability` 调整整目录文件保存策略（[ipc.md](ipc.md#实现范围)）。SyncD 调用上游 `Vfs::setPinState` 更新同步根固定状态，并立即唤醒一次读取真实文件系统的本地发现周期（`FilesystemOnly`）：

- **`alwaysLocal`（始终保留在此电脑上）**：固定整个同步根，使发现阶段自动下载所有仅在线占位文件，并让后续新文件始终保留在本地。
- **`onDemand`（按需文件）**：将根固定状态设为 `Unspecified`——当前已下载的文件保留在本地，后续新增远端文件以仅在线占位文件到达。对 `full` 完整文件目录调用 `onDemand`（**改用按需文件**）则会在目录空闲时立即触发上述原地转换流程。
- **`onlineOnly`（释放空间）**：将目录内已同步的本地文件脱水释放为仅在线占位文件以回收磁盘空间。

每次生成状态快照时，`EngineAdapter::availability` 都会从 Cloud Files 实时回读同步根当前的固定状态，因此用户在 Windows 文件资源管理器中直接对同步根执行的“始终保留在此设备上”或“释放空间”也会实时反映在 Nextcloud MyGo 界面中。完整文件目录转为按需目录是单向操作（如需离线保留全部文件，直接选择**始终保留在此电脑上**即可，无需注销同步根）。

## 本地删除与稀疏文件

### 本地删除

- **跨引擎实例保持发现重扫标志（补丁 `0020`）**：将上游 `SyncEngine` 检测到按需目录本地删除后的单次重扫标志跨 SyncD 的单周期引擎实例保存下来，并映射为不计错的 `Result::restarted`，在 `2 s` 后（`EngineRuntime::restartDelayMs`）无退避自动跟进下一周期，确保按需目录中的单文件删除与用户批准的批量删除均能可靠同步至服务器（[engine.md](engine.md#按需目录中的本地删除)）。
- **首周期并发列目录竞态与精确文件身份存储（补丁 `0023`）**：当文件资源管理器在按需目录首次同步周期运行期间并发请求 `FETCH_PLACEHOLDERS` 时，上游列目录回调会先于同步周期创建占位文件。补丁 `0023` 修复了 `cfApiSendPlaceholdersTransferInfo` 按 `wchar_t` 计算 UTF-8 `fileId` 长度导致的缓冲区越界读取，确保列目录与常规创建均写入精确的 UTF-8 `fileId` 字节；同时 `OnDemandRoot::holds` 兼容识别精确 UTF-8 `fileId` 与 `convertToPlaceholder` 写入的带结束符 UTF-16 `fileId`，使 `EngineAdapter::excused` 能够将该良性竞态平稳重扫一次（最多连续一次），不向用户误报 `SYNC_FAILED`。

### 稀疏文件

上游原版 `VfsCfApi` 将所有带有 `FILE_ATTRIBUTE_SPARSE_FILE` 属性的文件一律视为未下载的虚拟占位文件，导致用户在本地新建或编辑普通 NTFS 稀疏文件时被误删或跳过上传。补丁 `0021` 收紧了 `VfsCfApi::isDehydratedPlaceholder` 与 `statTypeVirtualFile` 的判定条件：**仅当**文件同时携带云文件重解析标签与 `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` 属性（且非目录）时才判定为未下载占位文件，从而使 NTFS 稀疏文件能够像普通文件一样正常同步和原地转换（属性对照表见 [upstream.md](upstream.md#现代云文件框架)）。

## 导航窗格条目与图标

同一父目录（默认为 `%USERPROFILE%\Nextcloud`）下属于已就绪账户的同步目录——同时涵盖**按需文件**与**完整文件**两种模式，且目标目录在磁盘上真实存在——在 Windows 文件资源管理器左侧导航窗格共享同一个快捷入口（`OnDemandRoot::navigationTarget`），标题为 **Nextcloud MyGo**（若父目录名不是 `Nextcloud`，则显示为 `Nextcloud MyGo - <父目录名>`；直接映射整账户根目录 `/` 或直接位于磁盘根目录下的映射则拥有各自独立的入口）。

- **纯 `HKCU` 用户态注册**：基于目标路径大小写不敏感哈希生成确定性 CLSID（`OnDemandRoot::navigationClsid`），仅在 `HKCU` 下写入 `Software\Classes\CLSID\{clsid}`、`Software\Classes\Wow6432Node\CLSID\{clsid}`、`Explorer\Desktop\NameSpace\{clsid}` 与 `HideDesktopIcons\NewStartPanel`，进程内组件直接指向系统自带的 `shell32.dll`，绝不向 `explorer.exe` 注入任何第三方 DLL。
- **隔离共存、Profile 归属与自动巡检自愈**：所有注册表键均标注 `ApplicationName=Nextcloud-MyGo`（官方客户端为 `Nextcloud`），在 `Explorer\Desktop\NameSpace\{clsid}\Profiles` 下记录所属 SyncD 配置档案路径，并与各按需同步根的 `NamespaceCLSID` 关联。`OnDemandRoot::reconcileNavigation` 会在启动、账户/目录变更、网络或系统休眠唤醒时以及每 `60 s` 巡检全部必需的 `HKCU` 键值（包括 `System.IsPinnedToNameSpaceTree`、`TargetFolderPath` 以及指向当前运行版本 `nextcloud-mygo-syncd.exe,0` 的 `DefaultIcon`，该可执行文件内置 `backend/platform/windows/syncd.ico` 作为 0 号图标资源并由 `tools/pkg check` 强制校验）与在用 `SyncRootManager` 外壳键值。条目完整时执行零写入；检测到缺失、取消固定或路径过期时自动重建并通过 `SHChangeNotify` 通知文件资源管理器刷新。当所有同步目录或账户被移除（包括启动时无任何账户）时，SyncD 会自动注销不再被使用的 `Nextcloud-MyGo` 导航入口并清理失效的 `SyncRootManager` 幽灵键，同时保留仍被其他存活配置档案使用的条目。

## 移除

移除按需目录（`folders.remove` 或移除账户）时，SyncD 先卸载其引擎运行时，再建立不带按需下载回调的临时 Cloud Files 连接，通过目录句柄在不跟随联接点的前提下遍历子项：将已下载文件还原为普通本地文件，在本地删除仅在线占位文件（服务器副本完好保留），调用 `CfApiWrapper::unregisterSyncRoot` 注销同步根（绝不调用上游会误删共享外壳扩展类键的 `unregisterFolder`），并清理不再被任何同步根引用的 `Nextcloud-MyGo` 导航窗格注册表项。若本地目录在已挂载固定磁盘上早已被手动删除（或其 NTFS 同步根标签已在外部被移除），SyncD 会直接删除失效的 `SyncRootManager` 注册表键并释放未被引用的导航入口，确保移除干净无残留。若现有子目录无法读取或某个占位文件正在被占用无法释放，SyncD 会保留同步根注册供后续重试，绝不将读取失败误判为空目录（`INV-07`）。卸载 Nextcloud MyGo 时会先对所有按需目录执行完整的释放流程，确认零残留后再移除程序文件（[packaging.md](packaging.md#卸载)）。

## 验证

- **离线 Cloud Files 契约测试（`SyncDOnDemandContracts`、`SyncDFolderErrorContracts`、`SyncDEngineContracts`）**：在无需服务器的情况下直接针对真实 Cloud Files API 验证同步根注册身份、外部/嵌套同步根拒绝、切换静止门控、UTF-8 与 UTF-16 双格式 `OnDemandRoot::holds` 识别、共享导航条目 CLSID 复用与清理、`convertExisting` 预算/崩溃回滚/稀疏文件转换、`availability` 三态切换以及 `Result::restarted` 调度边界（在未运行 `CldFlt` 的精简宿主机上以退出码 `77` 明确标记为 CTest `SKIP`）。注意检查 `HKCU` 外壳注册表项时须在常规非打包终端中运行，以免 MSIX 打包宿主终端的私有虚拟注册表视图遮蔽真实注册表。
- **打补丁上游与真实服务器验收套件（`tools/test-cfapi-upstream.ps1`、`tools/test-ondemand.ps1`）**：运行上游 `SyncCfApiTest`（强制断言零 `OC-TEST` 同步根或外壳键残留），并在一次性 Nextcloud 服务器容器上完整检验占位文件列举、打开触发下载、释放空间、固定状态切换、按需下载期间的地址切换静止等待、下载中途强杀重启恢复、完整文件目录原地转换、仅在线单文件与批量保护删除、目录重命名、NTFS 稀疏文件同步与冲突保留以及彻底注销清理。

## 已知风险

- **同一秒内的服务器覆写（补丁 `0022`）**：Nextcloud 服务器在一秒内连续两次覆写同一文件时可能返回完全相同的 `ETag`。补丁 `0022` 将相同 `ETag` 下服务器字节大小发生变化的文件识别为远端已更新（排除目录、端到端加密条目及改写名称的记录），避免本地编辑覆盖服务器上更新的不同大小文件。但一秒内字节大小也恰好完全相同的覆写（或父目录也不更新 `ETag` 的非标服务器）仍无法通过标准 WebDAV `PROPFIND` 检测。
- **控制线程有界嵌套事件循环**：SyncD 在无凭据 `status.php` 探测（`8 s`）、带凭据元数据/集合读取（`15–30 s`）以及 `~OnDemandRoot` 繁忙等待（`60 s`）三处使用有界嵌套事件循环。此期间重入的任何定时器或管道命令均会被拒绝并发变更、推迟到定时器重试或仅标记取消供外层返回后检查，严格保证不会出现第二个 journal 写入者或运行中途变更 epoch（`INV-01`、`INV-05`）。
