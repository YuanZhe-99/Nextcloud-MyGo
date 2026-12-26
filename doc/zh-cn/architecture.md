# 架构设计

Nextcloud MyGo 将无特权的桌面交互界面与底层文件同步、凭据托管及多网络恢复严格解耦：无状态的 Go + [MyGo](https://github.com/egoist/mygo) 原生图形界面通过双向认证的本机 IPC 通道连接 **SyncD**——一个以当前登录用户身份运行、在进程内直接链接上游 [Nextcloud Desktop](https://github.com/nextcloud/desktop) 同步引擎（`libsync`）的 C++/Qt 后台守护进程。

## 进程拓扑

| 进程 | 可执行文件 | 运行身份 | 职责 |
|---|---|---|---|
| **图形界面（UI）** | `Nextcloud-MyGo.exe`（Windows）/ `Nextcloud-MyGo`（macOS） | 当前桌面用户（绝不提权） | 渲染无边框桌面主窗口、首次启动向导、设置面板及托盘 / 菜单栏浮出面板。作为纯粹的 IPC 客户端，绝不直接读取同步 journal、控制数据库或系统凭据库。 |
| **SyncD** | `nextcloud-mygo-syncd.exe`（Windows）/ `nextcloud-mygo-syncd`（macOS） | 当前桌面用户（绝不提权，绝不作为 `LocalSystem` 或 `root` 服务） | 独占管理 SQLite 控制数据库、系统凭据库引用、Login Flow v2 登录会话、端点健康探测、按 epoch 门控的安全时机地址切换、递归文件监听、同步根租约、Windows Cloud Files（`CFAPI`）同步根，以及进程内 `libsync` 同步周期。 |
| **Windows 安装 / 卸载器** | `setup.exe` / `uninstall.exe`（`packaging/windows/setup`） | 当前桌面用户（`asInvoker`） | 校验安装包清单、与运行中的 SyncD 协商更新安全时机（`daemon.prepareUpdate`）、原子切换版本目录，并在卸载前请求 SyncD 安全释放所有 Windows Cloud Files 同步根。 |

图形界面与 SyncD 始终作为经过成对校验的单一组合进行构建、版本核验与分发。当界面启动且当前配置档案尚无监听中的 SyncD 时，界面会启动同目录下的 `nextcloud-mygo-syncd` 一次，并在发送任何业务 RPC 前双向校验对端用户、会话及可执行文件路径。关闭界面窗口不会停止 SyncD；只有用户显式点击**退出并停止同步**（`daemon.shutdown`）或执行安装器交接时才会关闭 SyncD。

## 组件与存储边界

Nextcloud MyGo 在控制元数据、各目录同步 journal、应用凭据、界面偏好以及系统中可能并存的官方 Nextcloud Desktop 客户端之间保持严格隔离：

| 存储 / 边界 | 路径位置 | 归属与安全规则 |
|---|---|---|
| **控制数据库**（`control.sqlite`） | Windows：`%LOCALAPPDATA%\Nextcloud-MyGo\syncd\<profile-hash>\`<br>macOS：`~/Library/Application Support/Nextcloud-MyGo/syncd/<profile-hash>/` | 由 SyncD 控制线程独占读写（schema `13`，WAL + `FULL` 同步持久化）。保存账户、已批准源、端点策略、切换意图与 epoch、目录映射、服务器限流截止时间、幂等操作回执、有界活动摘要及最近 100 条事件 outbox。绝不存储密码或令牌。 |
| **同步数据库**（`SyncJournalDb`） | SyncD 配置目录下与控制数据库相邻的 `journals/<folder-id>.sqlite` | 由 SyncD 控制线程上的 `libsync` 独占写入，跨进程租约（`RootLease`）保证每个同步根最多只有一个写入者。切换地址时目录 ID 保持不变。遇到错误绝不通过删除、重建或手工篡改 journal 来掩盖。 |
| **系统原生凭据库** | Windows 凭据管理器 / macOS 钥匙串（服务名 `Nextcloud-MyGo`） | 仅由 SyncD 通过稳定的 UUID 派生凭据引用读写（重新认证期间额外预留候选与备份槽位），绝不跨越 IPC、日志或诊断支持包。 |
| **本机 IPC 通道** | Windows：`\\.\pipe\Nextcloud-MyGo-<user-sid>-<profile-hash>-v1`<br>macOS：`~/Library/Caches/Nextcloud-MyGo/<profile-hash>-v1.sock` | 4 字节长度前缀 JSON-RPC 2.0（`protocol/` 版本 `1.13`），严格限制为当前用户与登录会话，并执行对端可执行文件路径配对校验（[ipc.md](ipc.md)）。 |
| **界面偏好文件**（`gui.json`） | Windows：`%APPDATA%\Nextcloud-MyGo\`<br>macOS：`~/Library/Application Support/Nextcloud-MyGo/` | 由 `internal/gui` 原子写入。仅保存显示偏好（语言、外观、导航布局、托盘图标与角标颜色、关闭与程序坞行为、更新检查开关、已关闭的按需转换提示 ID），不保存同步状态。 |

控制数据库在 WAL 达到 128 页时请求自动检查点。SQLite 复用 WAL 时最多保留 1 MiB，活动事务或读者可能使它暂时超过该值。最近 100 条持久化事件保留完整快照。对至少 4 KiB 且压缩后能节省空间的 outbox 内容，使用 `qz:` 前缀加 Qt `qCompress` 数据，其余保留紧凑 JSON。启动时压缩已有的大型 JSON 行，若空闲页至少占控制数据库的一半且达到 1 MiB，可在开放同步前通过 `VACUUM` 回收空间。同步 journal 不做定时整理。

## 账户 Epoch 与安全时机切换模型

上游 `libsync` 在单次同步周期内将 `OCC::Account`、`QNetworkAccessManager` 及发现/传播任务与单一服务器 URL 紧耦合，运行中途调用 `Account::setUrl()` 极易破坏请求归属与状态一致性。SyncD 将每次生效的账户地址绑定建模为**不可变的单调递增 epoch**：

1. **两阶段端点信任**：添加备用地址时，先执行无凭据的 HTTPS `status.php` 公开探测（`endpoints.stage`）。只有在用户核对证书并显式批准该源（`endpoints.approveOrigin`）后，SyncD 才会在禁用自动重定向、强制验证 TLS 证书的前提下发送凭据，确认该地址返回完全一致的 Nextcloud 用户 UID、有效的同步能力集，以及账户主目录与所有已映射同步目录一致的 WebDAV `oc:id` 命名空间标识（[accounts.md](accounts.md)、[url-usage-audit.md](url-usage-audit.md)）。
2. **只提议不越权的策略评分**：`EndpointPolicy` 接收网卡/路由变化与系统休眠唤醒事件，使用绑定网络代次的探测票据，结合地址类型基础优先级（`home` 90、`vpn` 70、`internet` 50）、延迟优势阈值、驻留与稳定窗口以及断路器生成切换提议。任何 TLS 证书错误、不可信重定向或命名空间不匹配都会写入持久化的**安全隔离**状态，任何分数或自动重试都无法越过隔离。
3. **静止边界排空与旧运行时退役**：在切换账户活动地址（手动、自动优选或传输故障转移）前，`SwitchCoordinator` 与 `EngineRuntime` 先关闭该账户的新同步周期与按需下载准入，等待正在运行的同步周期和 Cloud Files 按需回调结束（仅在故障触发切换时请求取消卡住的传输），校验 `SyncJournalDb` 提交无误，并彻底销毁旧 epoch 的 `Account`、`QNetworkAccessManager` 与所有在途 `QNetworkReply`（[engine.md](engine.md)、[on-demand.md](on-demand.md)）。
4. **目标复核与新 Epoch 对账**：在准入仍处于关闭状态时，SyncD 重新核验目标地址的 UID、能力集、所有映射目录根以及跨源 journal 续传上下文（`resume_context.*`），在 `control.sqlite` 中原子提交新地址绑定与新 epoch，复用原有本地同步 journal 与根租约挂载全新的 `EngineAdapter`，并逐目录追踪新 epoch 下的首次对账完成情况。同一 SyncD 进程中的其他账户全程继续正常同步，不受任何暂停影响。

## 核心不变量

`backend/`、`patches/nextcloud/`、`protocol/`、`internal/` 与 `packaging/` 中的所有实现均严格守护以下 15 条核心不变量：

| 编号 | 不变量契约 | 守护组件 |
|---|---|---|
| `INV-01` | **单一 journal 写入者与复用上游引擎**：任意时刻全进程最多运行一个 `SyncEngine` 同步周期，且每个本地同步根及其祖先/子孙路径跨进程最多被一个 SyncD 映射持有。 | `Scheduler`、`EngineRuntime`、`RootLease`（`backend/`） |
| `INV-02` | **与端点无关的身份及 journal 保护**。账户 ID、凭据库键名、Windows Cloud Files 同步根 ID 及 journal 路径绝不依赖当前服务器 URL。损坏的 journal 原字节保留并失败关闭，绝不自动重建或强制全量重同步。 | `Control`、`EngineAdapter`、补丁 `0011`、`0013`、`0017`、`0024` |
| `INV-03` | **严格限源的凭据发送**：凭据仅通过已验证的 HTTPS 发送至用户显式批准的精确 origin 与安装路径前缀——绝不跨主机/端口/协议重定向转发，绝不进入 IPC、日志、诊断包或 SQLite。 | `OriginBoundAccessManager`、`LoginFlow`、`diagnosticsProjection` |
| `INV-04` | **命名空间证明与硬性安全隔离**：可达不等于可信；端点必须通过用户 UID 及所有已映射 WebDAV `oc:id` 根核验，任何 TLS、重定向或身份异常均立即持久隔离，直至用户显式复核。 | `namespace.*`、`control_endpoints.cpp`、`EndpointPolicy` |
| `INV-05` | **静止边界整账户切换**：地址切换与凭据热重载仅在该账户全部同步周期、网络响应及 Cloud Files 按需下载排空且 journal 提交成功后执行。 | `SwitchCoordinator`、`EngineRuntime::quiesceAccount`、`OnDemandRoot` |
| `INV-06` | **不可变的单调递增 epoch**：每次同步周期、探测票据与完成回调均携带所属绑定 epoch 或网络代次；来自已退役 epoch 或过期网络代次的迟到结果一律丢弃。 | `SwitchState`、`Control::cycleFinished`、`EndpointPolicy` |
| `INV-07` | **离线不等于空目录**：传输中断、服务器维护模式（`503`）、外部存储挂载点消失（`files_external`）以及不可读的本地目录均安全阻塞或退避重试，绝不误判为空目录而传播删除。 | `EngineAdapter`、`assessDeletion`、`emptiesMount` |
| `INV-08` | **以重新发现恢复未知写操作，禁止盲目重放**：丢失网络应答的变更类 WebDAV 请求（`PUT`、`MOVE`、`DELETE`、分块最终 `MOVE`）绝不盲目重发，下一周期通过完整远端发现按服务器 ETag、文件 ID 与校验和对账恢复。 | `RequestLifetime`、`EngineAdapter`、补丁 `0016`、`0018`、`0019` |
| `INV-09` | **保守的跨源断点续传准入**：跨源切换仅放行经审计与端点无关的 journal 续传记录（带 ETag 的下载、带校验和的单次 `PUT` 及带校验和的 `chunking-v2` 会话），阻塞绑定 URL 的 `PollInfo` 或旧版 `v1` 分块记录且绝不篡改 journal。 | `resume_context.*`、补丁 `0014` |
| `INV-10` | **控制线程单一归属**：所有 Qt 对象（`Account`、`SyncEngine`、`QNetworkAccessManager`）、状态机与 SQLite 事务均在 SyncD 控制线程运行；文件监听、网络、电源与 IPC 回调均携带代次排队投递至控制线程。 | `Control`、`PipeServer`、`RootWatcher`、`NetworkMonitor` |
| `INV-11` | **无状态 UI 与认证的当前用户 IPC**：界面仅通过限制在当前用户/会话且校验配对程序路径的命名管道或 Unix 套接字交互；SyncD 重启不影响界面存活，关闭界面也绝不停止 SyncD。 | `PipeServer`、`internal/syncd.Remote`、`internal/gui` |
| `INV-12` | **事务化幂等变更命令**：每条变更 RPC 在同一 SQLite 事务中原子写入 `operationKey` 请求摘要、操作回执与状态版本；断线重连后使用同一键重试可安全返回原回执而不会重复执行。 | `Control`、`startup_control.cpp`、`internal/syncd` |
| `INV-13` | **用户对暂停与破坏性操作的最高控制权**：批量删除必须等待摘要匹配的一次性用户批准；自动恢复、全部继续、地址切换与软件更新绝不清除单个目录的用户暂停状态。 | `deletion.*`、`Scheduler`、`control_update.cpp` |
| `INV-14` | **有界探测、服务器限流遵循与崩溃退避**：服务器 `Retry-After`（`429`/`503`）截止时间跨重启与备用地址持久生效；断路器限制失效地址探测频率；10 分钟内连续 6 次非正常退出自动进入诊断崩溃退避。 | `Startup`、`EndpointPolicy`、`control_network.cpp` |
| `INV-15` | **诚实的能力与健康状态呈现**：状态不可用、断线、退避或未核验时绝不渲染为绿色“已是最新”或空账户，未实现的平台能力（如 macOS 上的 `virtualFiles`）如实报告 `false`。 | `Control`、`protocol/`、`internal/gui` |
