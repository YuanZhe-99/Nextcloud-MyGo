# SyncD IPC

图形界面（`internal/syncd`）、Windows 安装器（`packaging/windows/setup`）与后台服务 **SyncD**（`backend/`）之间仅通过协议 `1.13`（`protocol/contract.json`）通信——一种运行在双向身份认证本机通道上的 4 字节长度前缀 JSON-RPC 2.0 协议。界面与安装器绝不直接读写 SyncD 的 SQLite 控制数据库、同步 journal 或系统凭据库。

## 契约

- **帧格式与边界限制**：每帧由 4 字节小端序无符号长度前缀和紧随其后的 UTF-8 JSON-RPC 2.0 负载组成（单帧最大 `1 MiB`，JSON 容器嵌套深度最多 `64` 层；含重复对象键的 JSON 在解析边界即被拒绝）。协议字段统一采用 `lowerCamelCase` 命名。
- **Schema 与跨语言共享夹具**：`protocol/contract.json` 定义协议版本号（`1.13`）、RPC 方法列表及能力门控；`protocol/*.schema.json` 与 `protocol/*.examples.json` 描述请求参数与快照结构；`protocol/fixtures.json` 提供由 Go（`internal/syncd`）与 C++（`backend/`）契约测试共同执行的畸形帧与边界输入向量。
- **双向认证的本机传输层**：
  - **Windows**：采用重叠 I/O Win32 命名管道 `\\.\pipe\Nextcloud-MyGo-<user-sid>-<profile-hash>-v1`，创建时指定 `PIPE_REJECT_REMOTE_CLIENTS`、`FILE_FLAG_FIRST_PIPE_INSTANCE`，并配置仅允许当前登录会话 SID 访问（且剥离客户端创建新管道实例权限）的 DACL（`backend/pipe_windows.cpp`、`internal/syncd/pipe_windows.go`）。通信双方互相校验对端用户与会话 SID，Go 客户端额外核验管道服务端 PID 对应的可执行文件路径必须为配对的 `nextcloud-mygo-syncd.exe`。
  - **macOS**：采用位于 `0700` 私有目录下的独占 Unix 域套接字 `~/Library/Caches/Nextcloud-MyGo/<profile-hash>-v1.sock`（套接字权限 `0600`，配合独占 `.lock` 文件锁与活动监听探测；`backend/pipe_darwin.cpp`、`internal/syncd/pipe_darwin.go`）。SyncD 使用 `getpeereid` 与 `LOCAL_PEERPID` 认证对端，Go 客户端校验目录与套接字属主、`LOCAL_PEERCRED` 有效 UID 以及通过 `LOCAL_PEERPID` + `proc_pidpath` 解析出的规范服务端程序路径。
- **单客户端监听生命周期**：SyncD 同一时刻服务一个活动客户端连接，设有有界发送队列（`4 MiB` 背压上限）与 `15 s` 半包停滞超时（在系统休眠唤醒与网络代次变化时自动重置计时器）。客户端无论因何断开，SyncD 均丢弃其尚未派发的请求，并在一个轮询周期（`10 ms`）内释放监听实例供下次连接使用。

## 会话与状态

- **协议握手与原子引导（Bootstrap）**：每次连接必须先调用 `session.hello` 协商主版本号（`major = 1`），再调用 `state.bootstrap`。`state.bootstrap` 原子返回当前进程 `bootId`、单调递增的十进制事件序号 `seq`、十进制配置修订号 `revision` 及完整初始 `snapshot`，并同时将该连接注册为状态推送订阅者。`events.resume` 始终返回 `RESYNC_REQUIRED` 引导客户端重新执行完整 bootstrap，从而使控制数据库 outbox 只需保留最近 `100` 条事件而不会无限膨胀。
- **零磁盘写入的实时传输进度推送**：持久化的配置与生命周期变更写入 SQLite 并推送 `event` 通知；而在同步传输或按需文件下载进行期间，`EngineRuntime` 每隔约 500 ms 仅通过递增内存序号 `Control::transientSequence()` 推送实时进度（`daemon.checkedAt`、`folder.phase`、`filesDone`、`transferredBytes`、`bytesPerSecond`、`queued`、`hydrating`），全程不产生任何 SQLite outbox 磁盘写入。
- **进程监管与故障恢复**：
  - 本地端点不存在时，`Remote` 可启动配对的 `nextcloud-mygo-syncd`。在 macOS 上，进程退出后可能留下套接字。收到 `ECONNREFUSED` 时，客户端核对所有者并以非阻塞方式检查套接字锁。锁被占用、访问被拒或身份不符时不会启动服务。只有 SyncD 取得配置档案锁和套接字锁并再次检查监听状态后才能移除残留套接字。`ConnectRemote` 从不启动 SyncD。
  - 只读 RPC（`session.hello`、`state.bootstrap`、`operations.get`、`diagnostics.snapshot`）在控制线程执行嵌套元数据检查期间依然保持即时响应。握手完成后的单次调用若发生超时（`40 s`）或调用方主动取消上下文，客户端保持底层共享管道不断开，并按请求 ID 自动丢弃迟到的回复。
  - 断线重连采用快速退避（`100 ms → 250 ms → 500 ms → 1 s`），子守护进程重拉起采用有界退避（`2 s → 5 s → 15 s → 60 s`）。SyncD 退出码 `3` 表示本地配置档案访问被拒，退出码 `4` 表示已有另一个活动写入进程持有该档案。
  - 关闭图形界面不会关闭 SyncD。显式调用 `daemon.shutdown` 后会停止自动拉起监管，直至应用内更新中止回退时显式调用 `Remote.StartAgain`。
- **启动状态可用性（`INV-15`）**：`snapshot.daemon.startupState` 如实报告 `normal`、`backoff`（10 分钟内连续 `6` 次非正常退出后进入）、`diagnostic`、`stopped` 或 `databaseUnavailable`（例如遇到更高 schema 版本的控制数据库时原字节保留并拒绝写入）。只要 `stateAvailable` 为 `false`，快照便省略所有账户、目录、端点、决策与活动数组，防止客户端将异常状态误读为空账户；此时仅允许调用 `diagnostics.*` 与 `daemon.shutdown`（控制数据库不可用期间的关闭请求记录在最多保存 32 条回执的原子 JSON 文件中，待存储恢复后在单事务中导入回数据库）。

## 命令

- **幂等执行与乐观并发控制（`INV-12`）**：所有变更命令均须携带 UUID `operationKey`，修改配置的命令还须携带 `expectedRevision`（版本过期时拒绝并返回 `REVISION_CONFLICT`）。SyncD 在回复客户端前，于同一个 SQLite 事务中原子提交请求摘要、操作回执与新状态事件。若因断线丢失回复而在重连或重启后使用同一 `operationKey` 重试，SyncD 直接返回原回执而不会重复执行；若复用同一 `operationKey` 却传入不同参数，则立即拒绝并返回 `OPERATION_KEY_CONFLICT`。
- **异步长耗时操作**：登录、重新认证、端点核验、手动地址切换与更新准备等耗时操作会立即返回已受理回执，调用方通过 `operations.get` 轮询完成结果（或直接观察后续快照更新）。客户端取消本地等待不会撤销守护进程已受理的操作。请求未实现或当前环境不支持的能力时统一返回 `UNSUPPORTED_CAPABILITY`。

## 实现范围

控制数据库 schema `13` 与协议 `1.13` 完整覆盖桌面端账户、目录、多地址网络切换、安全决策、历史活动、平滑更新与脱敏诊断接口：

| 类别 | RPC 方法 | 核心语义与快照投影字段 |
|---|---|---|
| **会话与生命周期** | `session.hello`, `state.bootstrap`, `operations.get`, `daemon.prepareUpdate`, `daemon.shutdown` | 能力协商（`engine`、`login`、`fullSync`、`endpointAutoSwitch`、`multiAccount`、`virtualFiles`）、启动自检报告（`previousVersion`、`previousSchema`、`schema`、`selfCheck`、`reasonCodes`）、最长 10 分钟的更新安全时机冻结与 `control.pre-update.<id>.sqlite` 一致性快照备份，以及受控停机。 |
| **账户与认证** | `accounts.login.start`, `accounts.login.status`, `accounts.login.cancel`, `accounts.reauthenticate`, `accounts.remove` | 同服或跨服多账户支持（基于 UID 与根 `oc:id` 拦截重复登录 `ACCOUNT_EXISTS`）、Login Flow v2 浏览器会话轮询、崩溃安全的凭据轮换、`account.auth` 状态（`signedIn`、`needsSignIn`、`revoked`），以及保留本地文件与同步 journal 的非阻塞账户移除（[accounts.md](accounts.md)）。 |
| **目录与按需可用性** | `folders.inspect`, `folders.add`, `folders.pause`, `folders.resume`, `folders.syncNow`, `folders.setAvailability`, `folders.remove`, `sync.pauseAll`, `sync.resumeAll` | 5 分钟有效期的目录预检令牌（支持父目录已存在时自动创建尚不存在的目标空目录）、同步模式 `mode`（`full` 或 `onDemand`）、Cloud Files `availability`（`alwaysLocal`、`onDemand`、`onlineOnly`）与完整目录转按需 `conversion`（`pending`、`converted`、`conversionReason`）、实时传输进度与脱敏 `reasonCode`（[on-demand.md](on-demand.md)）。 |
| **端点与网络切换** | `endpoints.stage`, `endpoints.approveOrigin`, `endpoints.verify`, `endpoints.rename`, `endpoints.remove`, `endpoints.setPolicy`, `endpoints.requestSwitch` | 10 分钟有效期的无凭据 HTTPS 预探测、显式源凭据授权、UID/能力集/全目录根命名空间核验、地址类型 `kind`（`home`、`vpn`、`internet` 对应自动优选基础分 `90`、`70`、`50`）、`latencyMs`、`blockedReason`（安全隔离、`AUTH_REQUIRED`、`VERIFICATION_PENDING`、`NETWORK_UNAVAILABLE`）、`auto` 与 `fixed` 策略、实时入选原因 `network.why` 及 30 秒手动切换安全时机等待。 |
| **安全决策与活动历史** | `decisions.list`, `decisions.resolve`, `activity.list` | 绑定摘要且 10 分钟有效的 `bulkDeletions` 批量删除提案与顶层目录 `groups`（支持 `approveDeletion` 或 `later`）、`conflict` 冲突副本提示（`resolved`），以及基于十进制游标分页的汇总历史（`uploaded`、`downloaded`、`deletedRemote`、`deletedLocal`、`renamedRemote`、`renamedLocal`、`switched`、`switchFailed`；库内最多保留 `1,000` 条，初始快照携带最近 `100` 条，绝不记录具体文件名或路径）。 |
| **诊断信息** | `diagnostics.snapshot`, `diagnostics.export` | 不含路径与机密的运行时汇总计数器、不可变 epoch 读数，以及原子写入本机 `<profile>/diagnostics/` 的脱敏 JSON 诊断支持包（仅保留最近 `5` 份自有导出包，绝不自动联网上传）。 |

除 IPC 接口外，直接运行 `nextcloud-mygo-syncd --version` 会输出单行 JSON（包含 `version`、`protocol`、`controlSchema` 与 `engine`）并立即退出，供打包流程在生成安装程序前核验界面与守护进程版本完全一致（[packaging.md](packaging.md)）。

## 验证

- **Go 与 C++ 共享边界契约测试**：`SyncDContractTests`（`backend/`）与 `go test ./internal/syncd` 共同校验帧长度上限、重复键与非法 UTF-8 拒绝、`operationKey` 幂等回放与参数冲突检测、100 条有界 outbox 裁剪（`testOutboxBounded`）、`contract.json` 与 `session.hello`/诊断输出的版本号一致性（`testProtocolVersion`），以及确定性 `EndpointPolicy` / `SwitchCoordinator` 状态机。
- **真实命名管道与 Unix 域套接字联调套件**：当 `SYNCD_TEST_EXE` 指向编译后的 SyncD 二进制时，Go 集成测试套件（`pipe_windows_test.go`、`pipe_darwin_test.go`、`recovery*_test.go`）在真实传输通道上检验拆包/粘包/畸形帧、15 秒半包停滞清理、4 MiB 慢读者驱逐、同名抢占进程拒绝、远程网络管道拦截、高版本 schema `databaseUnavailable` 原字节保护、只读目录权限故障恢复、崩溃退避状态转换以及跨守护进程重启的未确认变更幂等重放。
