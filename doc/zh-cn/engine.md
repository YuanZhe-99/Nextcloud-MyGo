# 引擎集成

SyncD 在控制线程上直接以进程内方式嵌入上游 Nextcloud Desktop 的 `libsync`（`OCC::SyncEngine`、`OCC::Account`、`OCC::SyncJournalDb`；见 `backend/engine.*`、`backend/engine_runtime.*`），在完整复用上游发现、冲突消解与传播能力的基础上，补齐了与服务器地址无关的目录身份、严格限源的网络管理器、按 epoch 门控的静止边界切换，以及跨账户串行调度机制。

## 归属

- **无界面进程内适配器（`EngineAdapter`）**。SyncD 在控制线程上为每个挂载的同步目录创建一个 `EngineAdapter`（`INV-10`），传入配置目录下的 `journals/<folder-id>.sqlite` 路径与带尾部斜杠的本地根目录路径。上游 `sync-exclude.lst` 依赖尾部斜杠才能匹配并忽略中断下载留下的 `.<文件名>.~<id>` 临时文件。无界面账户（`Account::create(false)`，补丁 `0012` 与 `0015`）禁用交互式用户在线状态服务、WebSocket 推送、客户端状态上报与服务器主题下发。拆卸时清除未使用的 `ClientSideEncryption::_account` 强引用，确保已退役的 `Account`、`QNetworkAccessManager` 与 `QNetworkReply` 实例能够销毁。
- **按 Epoch 加载能力集与限源校验（`INV-03`）**：每次在新的绑定 epoch 启动 `libsync` 前，`EngineAdapter` 从当前已批准源拉取一次 OCS 能力元数据，校验 OCS 信封格式与 WebDAV `chunking` 声明，仅注入与文件同步直接相关的能力分组。凭据直接从系统原生凭据库的稳定引用读取（完全绕开上游基于服务器 URL 拼接钥匙串键名的路径），禁用自动重定向，保持稳定的 HTTP/1.1 传输，并由 `OriginBoundAccessManager` 在附加 `Authorization` 头之前严格核验精确的已批准 HTTPS origin 与安装路径前缀。
- **网络与电源状态监听（`NetworkMonitor`、`EndpointPolicy`）**：操作系统的网卡/地址/路由变化与 DNS 更新通知（Windows 上的 `NotifyIpInterfaceChange` + `WM_POWERBROADCAST`；macOS 上的 `SCDynamicStore` + `IOKit` 休眠唤醒）统一投递至控制线程，立即作废旧健康证据，并在 `2–10 s` 防抖后触发绑定网络代次的只读健康探测序列（无凭据 `status.php` 探测限时 `8 s`，随后的带凭据用户信息核验限时 `15 s` `metadataDeadline`，每账户最多并发 `2` 路、全局最多 `4` 路）。健康探测绝不读写用户文件，在每一步带凭据请求前都会重新核查源授权与冻结的目录根，且仅输出切换提议，绝不绕过 `SwitchCoordinator` 静止边界。
- **持久化切换状态机（`SwitchState`、`SwitchCoordinator`）**：
  - `endpoints.setPolicy` 支持 `auto`（守护进程在已核验源之间自动择优）与 `fixed`（固定指定目标地址，在所有映射目录完成新 epoch 对账前将待生效目标与当前实际绑定分开保存）。
  - 手动切换与健康网络下的自动优化切换最多等待 `30 s` 让当前传输自然完成（若超时仍未结束，则推迟并在“活动”中记录 `QUIESCE_STALLED` 的 `switchFailed` 条目，绝不粗暴打断健康的大文件上传）；故障触发的切换则会请求上游取消当前周期，并给予 `120 s` 排空预算。
  - 待活动同步周期与 Windows Cloud Files 按需下载彻底排空后，SyncD 退役旧 epoch 的全部账户/网络管理器/响应对象，重新核验目标地址的用户 UID、OCS 文件能力、主目录与全部映射目录根的可读性（`G`）以及跨源 journal 续传安全性，随后在控制数据库中原子提交新绑定与单调递增的新 epoch（`INV-05`、`INV-06`）。
  - 若进程在切换中途被强杀或重启，启动恢复会将未完成的切换回执标记为 `OPERATION_INTERRUPTED`，基于**最后一次已提交**的绑定恢复运行（若在 `prepared`、`quiescing` 或 `verifying` 阶段中断则留在原地址；若在 `committed` 或 `reconciling` 阶段中断则恢复到已提交的新地址），分配高于所有历史值的新 epoch，并在原有同步 journal 上完成对账，绝不重复传输已对账完成的文件。

## 完成与安全

- **彻底的周期拆卸与全新网络管理器**：上游 `SyncEngine::finalize` 在延迟析构（`deleteLater`）尚未完成时便发出 `finished` 信号，因此 `EngineAdapter` 会主动销毁引擎并排空所有延迟销毁的发现任务与网络回复，随后才释放 journal 并上报完成。任何未成功结束的同步周期（包括上传请求体写入中途遭遇连接重置——Qt 报告为未知网络错误，SyncD 统一归类为 `NETWORK_UNAVAILABLE` 以便休眠唤醒断连后立即触发全地址探测），在下一周期启动时都会调用 `Account::resetNetworkAccessManager()` 创建全新的网络管理器，避免残留的半关闭套接字或代理隧道卡死后续 `PROPFIND` 发现。
- **传输断路器与持久化安全隔离（`INV-04`）**：单次探测失败会立即作废先前的优选健康证据，而打开传输断路器则需要至少间隔 `5 s` 的 `3` 次独立传输失败。断路器处于半开恢复期时，成功的探测会作为恢复证据而不会阻断刚激活的切换。任何 TLS 证书错误、不可信重定向或 WebDAV 命名空间不匹配均在 `control.sqlite` 中持久记入安全隔离；迟到的成功探测无法清除隔离，唯有用户手动触发复核（`endpoints.verify`）方可解除。
- **以分块上传 v2 保证服务器端覆盖原子性（补丁 `0018`）**：由于 Nextcloud 服务器在处理覆盖已有文件的单次 `PUT` 请求时会原地直接覆写目标文件（若连接在请求体半途断开，服务器文件会残缺截断），补丁 `0018` 在服务器支持分块时将所有替换已有文件的非空修改统一走 `chunking-v2` 上传（`MKCOL` → 上传分块 → 最终 `MOVE` 在服务器端原子拼装）。小于分块阈值的新建文件仍使用单次 `PUT`（新文件使用 `.part` 临时文件，中途断开不会留下残缺文件）。
- **在网络故障期间保护用户的本地重命名（补丁 `0019`）**：上游 `PropagateRemoteMove` 在 `MOVE` 请求因任何原因失败时都会将本地文件改回旧名。补丁 `0019` 在 `MOVE` 未收到服务器业务裁决时（连接被拒或中断、超时、因切换中止，或收到网关错误 `502`/`503`/`504`）保留用户的本地新文件名与 journal 中的旧记录：下一次发现阶段通过本地文件 ID（inode）将新名称与旧记录重新配对并重发 `MOVE`（若上次丢失应答的 `MOVE` 实际已在服务器生效，则直接无损接纳）。对于服务器针对移动操作本身返回的明确拒绝（`4xx`、`500`、`507`），仍按上游规范回退原名。
- **外部存储挂载点消失保护（`INV-07`）**：当 Nextcloud `files_external` 外部存储的底层目录不可达时，服务器会在目录列表中省略该挂载点或返回空目录。一旦某次同步周期的本地待删集合将移除 journal 中记录的挂载点（权限含 `M`）或其下全部基线文件，SyncD 会在传播前以 `DISCOVERY_INCOMPLETE`（`emptiesMount`）中止该周期并等待重试，绝不误删本地副本。
- **跨源断点续传与应答丢失恢复（`INV-08`、`INV-09`）**：
  - `RequestLifetime` 精确统计在途与滞留的 `QNetworkReply`，将任何未收到确认应答即销毁或断开的变更类 WebDAV 请求记为“未确认写入”；SyncD 绝不盲目重放未确认写入，而是在下一周期通过完整远端发现对账恢复。
  - 在跨源重新绑定前，`resume_context.*` 以只读方式校验目录 journal（拒绝路径穿越、Win32 尾部点号/空格组件及通配符），仅放行带非空 ETag 的相对路径下载续传行（由补丁 `0014` 保证正常完成后及时清理）、带非空校验和的单次 `PUT` 待确认行（`transferid = 0, chunk = 0`）以及带非空校验和的 `chunking-v2` 分块会话行（`transferid != 0, chunk = 0`，由补丁 `0016` 证明跨源可安全续传与接纳）。若存在绑定特定 URL 的 `PollInfo` 或旧版 `v1` 分块索引，则以 `RESUME_CONTEXT_UNSUPPORTED` 安全阻断跨源切换，绝不修改或删除 journal。
- **同步 Journal 完整性与提交核验（`INV-02`）**：补丁 `0011` 使 SQLite 提交失败标志（`hasCommitError()`）在 journal 关闭与重开后依然粘性可见，确保提交失败如实报告 `JOURNAL_ERROR` 而不会被误判为安全静止。补丁 `0013` 针对同步 journal 禁用 SQLite 完整性校验失败后的自动删库重建，原字节保留损坏现场。若向 `control.sqlite` 写入周期完成事务本身失败，SyncD 会在拆卸引擎后关闭准入并干净退出，绝不继续对外提供陈旧的内存状态。

### 按需目录中的本地删除

在 Windows Cloud Files 按需目录下，上游 `SyncEngine::shouldRestartSync` 每逢发现阶段检测到本地删除时，都会故意让当次周期结束一次，以便下一周期再次执行发现确认后再向服务器传播删除。由于 SyncD 每次周期都会新建一个 `SyncEngine` 实例，`EngineAdapter` 通过补丁 `0020` 在两次引擎实例之间传递 `_restartedSyncAfterDiscovery` 标志，并将这类预期的内部重扫上报为 `Result::restarted` 而非同步错误：`EngineRuntime` 不计失败次数、不设阻塞位、保留待生效的批量删除批准与用户暂停，并在 `2 s` 后（`restartDelayMs`）无退避地直接调度后续周期。

`Result::restarted` 同时用于消解按需目录首次同步时的并发列目录竞态（由 `EngineAdapter::excused` 严格限制为**最多连续豁免一次**）：若文件资源管理器在首次同步运行期间并发触发 `FETCH_PLACEHOLDERS` 列目录回调，抢先在磁盘上创建了携带相同服务器 `fileId` 的占位文件（`OnDemandRoot::holds`），致使引擎随后的批量建占位文件报“文件已存在”，适配器会将其视作 `restarted` 在 `2 s` 后干净补跑一次；若紧接着的下一周期依然失败或夹杂任何其他错误项，则照常报告 `SYNC_FAILED`（[on-demand.md](on-demand.md#本地删除与稀疏文件)）。

## 进度、决策与更新冻结

- **实时周期进度**：同步周期运行期间，`EngineRuntime::progress` 根据实时在途请求计数推导当前阶段 `phase`（`uploading`、`downloading` 或 `checking`），结合已完成文件数 `filesDone`、已传输字节 `transferredBytes` 与平滑速率 `bytesPerSecond`，以约 500 ms 间隔推送纯内存快照更新，绝不编造未知的总文件数。
- **批量删除提案与冲突通知（`INV-13`）**：传播前拦截机制（补丁 `0010`）会挂起超出删除保护阈值的同步周期，生成绑定摘要的 `bulkDeletions` 决策及最多 8 个顶层目录分组计数（`groups`）。提案仅接受 `approveDeletion`（10 分钟内对摘要完全一致的重发现结果生效一次）或 `later`；SyncD 绝不通过抹除 journal 记录来在本地“凭空恢复”已删条目（误删远端文件可通过服务器回收站找回）。每次周期结束后，journal 中的冲突记录会同步映射为 `conflict` 决策（含原文件 `file` 与冲突副本 `copy`）；用户标记 `resolved` 后关闭提示，两份文件均完好保留。
- **安全时机更新冻结（`daemon.prepareUpdate`）**：`EngineRuntime::hold` 冻结新周期准入但允许当前正在运行的周期自然收尾（独立保存每个目录原有的用户暂停状态），写出一致性备份 `control.pre-update.<id>.sqlite`，并维持最多 `10 min` 冻结直至收到 `daemon.shutdown`。若当前存在待用户复核的批量删除则立即返回 `DECISION_PENDING`，若存在进行中的地址切换、登录、重新认证或账户移除则返回 `QUIESCE_STALLED`。

## 调度

- **空载轮询**仍会校验本地目录树和 DAV 命名空间并执行上游发现，单凭根 ETag 相同无法排除本地修改。补丁 `0024` 先比较服务器数据指纹再决定是否替换，并检查 SQLite 连接在发现与传播期间的行变更计数。成功且 journal 无变更的周期保留已有时间戳。提交、关闭和错误检查照常执行。目录无变化时，最近成功检查时间只在内存中更新。状态变化、活动记录、冲突变化、删除提案和切换对账仍通过控制数据库事务持久化。
- **确定性串行调度器（`Scheduler`）**：完全运行在调用方注入的单调时钟之上，为每个目录维护独立的脏数据代次（dirty/captured generations）、阻塞原因位图、本地变更防抖窗口以及账户/目录轮转队列，防止高频变更目录饿死其他目录或账户（`INV-01`）。唯有被捕获代次顺利完成才会清除对应待同步标记；解除某一项暂停或阻塞绝不会顺带清除其他独立的阻塞原因。
- **瞬态退避重试与硬性安全锁存分离**：网络传输错误、本地目录暂不可达以及服务器端约束——包括 `REMOTE_QUOTA_EXCEEDED`（空间已满时仍视为已完成新 epoch 对账以便不卡死地址切换，同时按退避周期继续尝试）、`REMOTE_LOCKED`（`423`）以及 `SERVER_THROTTLED`（`429`，作为账户级单调截止时间持久化在 `control.sqlite` 中，跨重启与跨源严格生效）——均保留待同步工作并按有界指数退避自动重试（常规轮询 `60 s ± 20%`，每日一次全量审计，失败退避上限 `300 s`）。当账户切换绑定至新地址时，自动清零在旧失效地址上累积的目录重试等待延迟，同时保留账户级限流与安全阻塞。硬性安全阻塞（`TLS_ERROR`、`ENDPOINT_IDENTITY_MISMATCH`、`AUTH_REQUIRED`、`CREDENTIALS_LOCKED`、`JOURNAL_ERROR`、`FOLDER_ROOT_CHANGED`、`UNSUPPORTED_FOLDER_MODE`）各自独立锁存；凭据重新认证仅能清除 `AUTH_REQUIRED` 与 `CREDENTIALS_LOCKED`。
- **递归文件系统监听（`RootWatcher`）**：Windows 采用重叠 I/O 子树 `ReadDirectoryChangesW`，macOS 采用 `FSEvents`。文件变更回调仅在控制线程标记脏代次（实际差异始终以引擎发现阶段为准），缓冲区溢出时自动请求全树审计，销毁前先取消并彻底排空底层监听句柄。

## 本地同步根租约

- **跨进程单写入者互斥（`RootLease`，`INV-01`）**：仅接纳本机固定文件系统上的普通目录（Windows 为 `NTFS`；macOS 为 `APFS` 或 `HFS+`），拒绝驱动器别名、祖先路径重解析点/符号链接以及目录自身或祖先目录中已存在的外部 Nextcloud 同步 journal；通过操作系统内核同步原语（Windows 上的当前用户全局准入互斥体、目录精确互斥体、禁止删除共享的目录句柄与祖先存在事件；macOS 上的卷 UUID 校验与层级 `flock` 文件锁）在跨进程与跨配置档案层面彻底阻止相同或父子嵌套的同步目录映射。所有权完全绑定内核句柄，进程崩溃即由操作系统自动释放。
- **目录树安全扫描与 Cloud Files 协同**：预检与传播前递归扫描（Windows 上使用 `\\?\` 扩展路径）会拦截目录树内的联接点、符号链接、不可读子目录、第三方离线占位文件以及外部 `.sync_*.db`。在开启按需文件的 Windows 目录下（`RootLease(path, true)`），租约允许同步根自身的 Cloud Files 重解析标签与自有占位文件，且不主动遍历尚未填充的虚拟子目录（避免触发自身提供程序回环填充）；同时将在途按需下载计入活跃工作以配合 `quiesceAccount` 排空，并在转换旧完整文件目录时于控制线程执行限时 `3 s` 的 `convertExisting` 转换流程（[on-demand.md](on-demand.md)）。

## 构建与验收

- **启动崩溃账本与数据库迁移保护（`Startup`）**：在获取配置档案独占锁后立即核查原子崩溃账本（10 分钟内连续 `6` 次非正常退出即进入 `2 / 5 / 15 / 60 s` 单调退避并暂停引擎准入，绝不篡改用户暂停或显式停止意图）。在升级 `control.sqlite` schema 之前，先执行只读 `PRAGMA integrity_check` 并生成经独立校验的 WAL 一致性备份快照，全程不触碰任何同步 journal。
- **构建与契约测试入口**：`tools/build-syncd.ps1`（Windows `ARM64` 与 `x64`）和 `tools/build-syncd-macos.sh`（macOS `arm64`）将 SyncD 与打补丁后的 `libsync` 链接构建，并自动执行全套 CTest 契约目标（`SyncDEngineContracts`、`SyncDSchedulerContracts`、`SyncDRootContracts`、`SyncDSwitchingContracts`、`SyncDPropertyContracts`、`SyncDFolderErrorContracts`、`SyncDOnDemandContracts` 等）。完整的真实服务器故障注入与多账户端到端套件通过 `tools/test-all.ps1 -Tier server` 执行（[development.md](development.md)）。
