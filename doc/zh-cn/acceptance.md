# 验收与测试矩阵

本矩阵定义了 Nextcloud MyGo 在文件同步、多地址网络信任与切换、守护进程生命周期与 IPC 安全，以及随机化状态机性质四个维度的产品验证用例。Go 自动化测试、C++ CTest 契约测试与真实服务器集成脚本（`tools/test-*.ps1`、`tools/test-all-macos.sh`）均使用这些稳定的用例编号（`S01`–`S21`、`N01`–`N23`、`R01`–`R22`、`P01`–`P09`）标注覆盖范围。

## 表格说明

| 状态 | 含义 |
|---|---|
| `verified` | 已在自动化 CTest / Go 契约测试中覆盖通过，且涉及 WebDAV 或服务器端行为的用例已在真实 Nextcloud Server（`35.0.4` 与 `34.0.7`）上运行通过 |
| `verified (simulated)` | 对无法在无人工干预下自动触发的物理硬件状态（如整机物理休眠），采用确定性的操作系统级进程/网络仿真完成验证 |
| `partial` | 核心安全契约已验证通过，个别可选环境组合（在**边界与说明**列注明）未纳入自动化脚本 |
| `unsupported` | 当前明确不对外宣告或超出产品支持范围的能力（见[已知限制](#已知限制)） |

## 基本同步与文件安全

| 用例 | 契约要求 | 自动化覆盖入口 | 状态 | 边界与说明 |
|---|---|---|---|---|
| `S01` | 初始双向文件同步，且无变更的后续周期产生零 DAV 文件内容读写请求 | `tools/test-upstream.ps1`、`tools/test-login.ps1` | `verified` | 请求级零 `GET`/`PUT` 内容传输核验 |
| `S02` | 双端文件修改复用稳定且与服务器地址无关的同步 journal | `syncd_engine_acceptance`、`tools/test-login.ps1` | `verified` | — |
| `S03` | 本机与服务器并发修改同一文件时完整保留双端版本，并生成 `conflict` 冲突决策 | `syncd_engine_acceptance`、`internal/gui` 冲突解决测试 | `verified` | — |
| `S04` | 文件与目录双向重命名/移动保持服务器 `oc:fileid` 不变且不重传正文，包含 `MOVE` 连接中断场景（补丁 `0019`） | `file-safety`、`data-safety -Case rename-cut`、`tools/test-ondemand.ps1` | `verified` | — |
| `S05` | 传输半途断连使已有服务器文件保持完整（补丁 `0018` 分块上传）、不上传 `.~` 临时文件，并在重建网络管理器后收敛 | `network-active`、`data-safety -Case interrupted-change` | `verified` | 不支持 `chunking-v2` 的服务器仍回退单次 `PUT` |
| `S06` | 中断的大文件分块上传（含 >4 GiB）与下载在切换源地址后无缝续传，不重发已完成分块 | `ChunkingNgTest`（补丁 `0016`）、`network-chunked`（112 MiB）、`network-large`（>4 GiB） | `verified` | — |
| `S07` | 服务器已落盘的 `PUT` 与分块最终 `MOVE` 若丢失响应，通过远端重新发现对账恢复，绝不重复写入 | `network-active`（`unacknowledged-upload`）、`network-uncertain`（`final-move`） | `verified` | — |
| `S08` | 服务器已提交的 `MOVE` 与 `DELETE` 若丢失响应，不会误覆盖或误删恢复前已被其他客户端重建的同名路径 | `network-uncertain`（`move`、`delete`） | `verified` | — |
| `S09` | 发现阶段结束后、文件上传进行期间写入的本地新修改会自动触发下一轮同步周期 | `data-safety -Case watcher`、`SyncDWatcherContracts` | `verified` | — |
| `S10` | 操作系统文件监听缓冲区溢出时自动触发全树审计，不遗漏任何变更 | `data-safety -Case watcher`（300 文件突发溢出）、`SyncDWatcherContracts` | `verified` | — |
| `S11` | 超出比例阈值或绝对数量阈值（`100` 个对象）的批量删除在传播前挂起，等待一次性用户批准 | `SyncDDeletionContracts`、`file-safety`、`file-safety-bulk`（510 删 100）、`tools/test-ondemand.ps1` | `verified` | 按单次同步周期统计 |
| `S12` | 本地删除包含子项的目录时按全部受追踪子孙条目计入删除保护（且在 Cloud Files 目录下经补丁 `0020` 正常传播） | `file-safety`（13 项远端删除）、`tools/test-ondemand.ps1` | `verified` | — |
| `S13` | 无列目录权限的本地同步根失败关闭（`UNSUPPORTED_FOLDER_MODE`），绝不向服务器传播删除 | `data-safety -Case root-denied` | `verified` | 安全阻塞锁存至 SyncD 重启 |
| `S14` | 服务器维护模式（`503`）、`404` 根目录以及消失的 `files_external` 挂载点（`DISCOVERY_INCOMPLETE`）均挂起同步而不删本地文件 | `data-safety -Case maintenance`、`partial-listing`、`file-safety` | `verified` | 服务器端真正卸载外部存储后需手动清理本地副本 |
| `S15` | 停止期间本地同步根被替换为空目录时阻断传播（`FOLDER_ROOT_CHANGED`）；拒绝驱动器别名作为根目录 | `data-safety -Case root-replaced`、`SyncDRootContracts` | `verified` | 跨物理卷复用盘符需多磁盘硬件环境 |
| `S16` | 损坏的同步 journal 原字节保留并失败关闭（`JOURNAL_ERROR`，补丁 `0011`、`0013`），绝不自动删库重建或全量重同步 | `data-safety -Case journal`、`SyncJournalDBTest` | `verified` | — |
| `S17` | 大小写冲突、非法系统文件名、NFD/非 BMP Unicode、被锁定文件及超过 300 字符路径（`\\?\`）不影响同目录其他文件正常同步 | `data-safety -Case names`、`SyncDRootContracts` | `verified` | — |
| `S18` | 含有目录联接点、符号链接或外部离线占位文件的新目录在首次传播前即被拒绝 | `data-safety -Case excluded`、`SyncDRootContracts` | `partial` | 服务器端到端加密（E2EE）目录在向导中直接禁用（`unsupported`） |
| `S19` | 跨进程层级同步根租约拒绝相同或父子嵌套的目录映射 | `SyncDRootContracts`（144 组并发准入竞态） | `partial` | 覆盖同用户跨进程与跨档案；多登录会话未自动化 |
| `S20` | 批量删除获批前若待删文件集合再次变化，旧批准摘要自动失效并重新发起提案 | `file-safety`、`SyncDFolderErrorContracts` | `verified` | — |
| `S21` | 已在同步中的目录树内出现目录联接点或外部重解析点时立即在传播前安全阻塞 | `data-safety -Case excluded` | `partial` | E2EE 子目录不在支持范围内 |

## 网络、信任与切换

| 用例 | 契约要求 | 自动化覆盖入口 | 状态 | 边界与说明 |
|---|---|---|---|---|
| `N01` | 同一账户注册、核验、测速并在多个 HTTPS 服务器地址间安全切换 | `tools/test-login.ps1`、`SyncDEndpointContracts` | `verified` | — |
| `N02` | 拥有相同用户名/UID 但属于另一台独立 Nextcloud 实例的地址被 WebDAV `oc:id` 命名空间核验拒绝并进入安全隔离 | `wrong-instance`（两套隔离的真实 Nextcloud 实例） | `verified` | — |
| `N03` | 未获用户批准的可达地址即使在所有已批准地址均断网时也绝不接收任何凭据或带认证探测 | `switching -Case tls-trust` | `verified` | 从不读取或信任 Wi-Fi SSID |
| `N04` | 过期、主机名不符或未知 CA 的 TLS 证书在预探测阶段被拒；在已批准备用地址上出现时立即进入 `TLS_ERROR` 安全隔离直至人工复核 | `switching -Case tls-trust` | `verified` | — |
| `N05` | 跨域名或降级至明文 HTTP 的 `3xx` 重定向绝不被跟随，并立即将该地址置入 `ENDPOINT_UNTRUSTED` 安全隔离 | `switching -Case redirect` | `verified` | — |
| `N06` | 部署在 URL 子路径（如 `/nc/`）下的 Nextcloud 实例准确映射 `PROPFIND` 链接、上传路径与 `MOVE` `Destination` 头 | `switching -Case subpath` | `verified` | — |
| `N07` | 操作系统网卡 / VPN 路由表级别的强制出口绑定 | — | `unsupported` | 端点按 `kind` 优先级与实测延迟评分，不绑定底层网卡名 |
| `N08` | 高频网卡抖动及旧网络代次的迟到探测结果绝不触发误切换 | `switching -Case auto-switch`、`SyncDSwitchingContracts` | `verified` | — |
| `N09` | 自动优选严格遵循类型基础分（`home` 90、`vpn` 70、`internet` 50）、分差阈值、15 s 稳定期、新鲜度与 120 s 驻留期 | `SyncDSwitchingContracts`、`switching -Case auto-switch` | `verified` | — |
| `N10` | 间隔至少 `5 s` 的 3 次独立传输失败打开该端点的断路器 | `switching -Case tls-circuit`、`SyncDEndpointPolicyTests` | `verified` | — |
| `N11` | 健康状态下的优选切换会等待超过 30 s 排空窗口的长耗时上传自然结束，绝不打断传输，随后在单一新 epoch 切换 | `switching -Case auto-switch` | `verified` | — |
| `N12` | 活动传输中途遭遇连接故障时取消并排空旧请求，在全新 epoch 故障转移至已核验备用地址完成同步 | `network-active`（`upload`、`download`） | `verified` | — |
| `N13` | 旧地址上迟到的 WebDAV 或探测回复绝不影响新提交的绑定与 epoch | `switching -Case late-epoch`、`SyncDSwitchingContracts` | `verified` | — |
| `N14` | 新提交的更优地址若在首个业务请求即失败，SyncD 重新核验并在更高 epoch 安全回退至原地址 | `switching -Case auto-fallback` | `verified` | — |
| `N15` | 所有地址同时不可达时禁止来回乒乓切换，并由断路器严格限制后台探测次数 | `switching -Case tls-circuit`、`network` | `verified` | — |
| `N16` | 仅备用地址返回 `HTTP 401` 时仅阻断该地址（`AUTH_REQUIRED`），主地址继续正常保持登录与同步 | `switching -Case tls-auth` | `verified` | — |
| `N17` | 切换等待期间服务器吊销应用密码时，切换以 `AUTH_REQUIRED` 终止并提示重新登录，不再尝试其他地址 | `switching -Case revoke-switch` | `verified` | — |
| `N18` | `HTTP 429`（`Retry-After`）施加跨所有源与跨进程重启的账户级单调限流，且不触发误故障转移 | `switching -Case tls-auth`、`SyncDConstraintTests` | `verified` | — |
| `N19` | 新增同步目录后，备用地址在完成对该新目录远端根的核验前不得参与自动或手动切换 | `switching -Case new-folder` | `verified` | — |
| `N20` | 服务器端已映射目录被替换为同名新目录（`oc:id` 改变）时立即停止写入（`ENDPOINT_IDENTITY_MISMATCH`） | `switching -Case root-change` | `verified` | — |
| `N21` | 主地址 → 备用地址 → 主地址往返切换全程复用同一份目录 journal，且无多余内容重传 | `tools/test-login.ps1`、`syncd_engine_acceptance` | `verified` | — |
| `N22` | 断路器打开期间收到密集网络变更风暴时，仅按冷却间隔发出单次半开恢复探测 | `switching -Case tls-circuit`、`SyncDSwitchingContracts` | `verified` | — |
| `N23` | 按流量计费网络自动避让 / 强制 VPN 接口过滤 | — | `unsupported` | 不在当前产品支持范围内 |

## 生命周期、IPC 与升级

| 用例 | 契约要求 | 自动化覆盖入口 | 状态 | 边界与说明 |
|---|---|---|---|---|
| `R01` | 关闭或强杀图形界面进程后 SyncD 继续在后台运行同步；重新打开界面即可无缝重连 | `TestRealDaemonInterface`、`TestRealPipeINV12INV13` | `verified` | — |
| `R02` | 在远端发现、文件上传、文件下载或按需下载半途强杀 SyncD，重启后在原 journal 上干净恢复 | `tools/test-login.ps1`（`crash`）、`data-safety -Case discovery-kill`、`tools/test-ondemand.ps1` | `verified` | — |
| `R03` | 在地址切换全部 5 个持久化阶段（`prepared`、`quiescing`、`verifying`、`committed`、`reconciling`）强杀 SyncD，重启后均在最后已提交绑定上确定性恢复 | `switch-kill`（全部 5 个阶段） | `verified` | — |
| `R04` | 全局暂停与单目录独立暂停在地址切换、进程重启、软件升级与“全部继续”后完整保留 | `tools/test-login.ps1`、`SyncDSchedulerContracts`、`internal/gui` 测试 | `verified` | — |
| `R05` | 同一 SyncD 并发服务多个账户；任一账户切换地址、配额耗尽或被移除均不影响其他账户同步 | `multi-account`、`switch-quota` | `verified` | — |
| `R06` | Windows 多桌面登录会话间的管道隔离 | — | `partial` | 由登录会话 SID DACL 强制保障；CI 不创建多交互登录会话 |
| `R07` | 服务器吊销应用密码后账户转入 `revoked` 并停止请求，经 `accounts.reauthenticate` 原地恢复同步 | `data-safety -Case revocation`、`tools/test-login.ps1 -Reauthenticate` | `verified` | — |
| `R08` | 拆包、粘包、超长（>1 MiB）、非法 UTF-8/JSON、超深嵌套（>64）、重复键及 15 s 半包停滞仅断开违规连接，不影响下一客户端 | `TestRealPipeFramingR08R12`、`protocol/fixtures.json` | `verified` | — |
| `R09` | 抢占同名管道/套接字的冒充进程、非配对守护进程路径、只读配置目录权限及远程网络管道连接均被安全拒绝与恢复 | `TestRealPipeImpostorR09`、`TestRealProfilePermissionINV11`、`recovery*_test.go` | `partial` | 跨系统用户登录会话冒充未在 CI 自动化 |
| `R10` | 丢失回复、断线重连或守护进程重启后使用相同 `operationKey` 重试直接返回原回执，不重复执行变更 | `TestRealPipeReplayR10R11R14` | `verified` | — |
| `R11` | 复用同一 `operationKey` 但改动请求参数时返回 `OPERATION_KEY_CONFLICT`，不修改任何状态或版本号 | `TestRealPipeReplayR10R11R14` | `verified` | — |
| `R12` | 与 `state.bootstrap` 并发提交的持久变更推进 `seq`。同一游标下的实时进度也能送达订阅者，旧事件不能覆盖新状态。 | `TestRealPipeConcurrentSourceR12`、`TestRealPipeFramingR08R12`、`TestIdleProgressR12` | `verified` | — |
| `R13` | 永不读取响应的慢客户端在超出 4 MiB 发送队列上限后被果断断开；`events.resume` 引导 `RESYNC_REQUIRED` 重新初始化 | `TestRealPipeSlowClientR13` | `verified` | — |
| `R14` | 不兼容的主协议版本号以及在 `session.hello` 握手前发送的任何命令均返回 `PROTOCOL_MISMATCH` 且不执行任何操作 | `TestRealPipeReplayR10R11R14` | `verified` | — |
| `R15` | 进程挂起与唤醒跨越网络切换时快速淘汰死连接、保留全部本地文件、在静止边界切换地址并单次完成剩余上传 | `sleep-resume`（`NtSuspendProcess` 挂起 35 s）、`SyncDEndpointPolicyTests` | `verified (simulated)` | 采用整进程挂起与连接重置仿真替代物理 S3/Modern Standby 休眠 |
| `R16` | 签名更新校验拒绝篡改、降级、错架构归档与半途中断下载，且仅在 `daemon.prepareUpdate` 安全时机完成后切换版本 | `internal/release` 单元测试、`tools/package-smoke.ps1 -UpdateDir` | `verified` | — |
| `R17` | 遇到更高 schema 版本的控制数据库时进入 `databaseUnavailable` 并原字节不动保留文件；安装器拒绝降级覆盖 | `TestRealNewerControlSchemaR17`、`SyncDStartupContracts`、`packaging/windows/setup` 测试 | `verified` | — |
| `R18` | 检测用户在进程外部手工用旧版目录 journal 覆盖当前文件 | — | `unsupported` | SyncD 不做 journal 备份或回滚覆盖 |
| `R19` | 当前用户安装、安全时机升级、卸载前释放 Cloud Files 同步根、可选清理用户数据以及与官方客户端无干扰共存 | `tools/package-smoke.ps1`、`packaging/windows/setup` 测试 | `verified` | — |
| `R20` | Windows ARM64、Windows x64 与 macOS ARM64 安装包全量原生二进制与动态库闭包校验 | `tools/pkg check`（三平台 CI 与发布门禁强制执行） | `verified` | — |
| `R21` | 在持续文件增删改移、分块大文件上传、网络中断/抖动、凭据轮换、守护进程重启与界面频繁重连下的多账户长稳收敛 | `tools/test-soak.ps1 -Minutes 60`（24 倍时钟加速等效约 24 小时调度负载；验证内存/句柄/数据库斜率上限） | `verified (simulated)` | 1 小时 24 倍时钟加速浸泡测试 |
| `R22` | 控制数据库、守护进程日志与导出的诊断支持包中零密码、零令牌、零 URL、零文件名且零本机路径泄露 | `data-safety -Case revocation`、`SyncDDiagnosticsContracts` | `verified` | — |

## 随机化性质验证

基于随机种子的性质测试套件（`SyncDSwitchingContracts`、`SyncDPropertyContracts`）在每次构建中运行数百条包含数百步随机事件的状态序列，并在失败时自动收缩（shrink）出最小复现序列（可通过 `SYNCD_PROPERTY_SEED` 精确重放任意种子）：

| 编号 | 性质契约 | 测试目标 | 状态 |
|---|---|---|---|
| `P01` | 在任意准入、完成与重试事件序列下，任意时刻最多只有一个 `SyncEngine` 同步周期在运行（`INV-01`） | `SyncDSwitchingContracts`（`schedulerProperties`） | `verified` |
| `P02` | `OriginBoundAccessManager` 在 20,000 组恶意构造的 URL 中仅放行精确匹配已批准主机、端口与安装路径前缀的 `https://` 请求（`INV-03`） | `SyncDSwitchingContracts`（`originProperty`） | `verified` |
| `P03` | 每次同步周期必在其启动时的同一 epoch 结束，且唯有全部冻结目录证明静止后 epoch 才会精确递增 `+1`（`INV-05`、`INV-06`） | `SyncDSwitchingContracts`（`switchProperties`） | `verified` |
| `P04` | 来自旧网络代次、旧配置版本、安全隔离之后或已被消费的探测票据一律被拒，绝不改动端点健康字段（`INV-06`） | `SyncDPropertyContracts`（`backend/property_tests.cpp`） | `verified` |
| `P05` | 无论收到何种恢复、重试、限流结束或全局解冻事件，被用户暂停的目录绝不会被准入执行（`INV-13`） | `SyncDSwitchingContracts`（`schedulerProperties`） | `verified` |
| `P06` | 携带错误 epoch、未受信任目标或过期 epoch 对账证明的切换请求一律被拒绝（`INV-04`、`INV-06`） | `SyncDSwitchingContracts`（`switchProperties`） | `verified` |
| `P07` | 合成完整文件系统模型等价性模糊测试 | — | `unsupported` | 直接由真实服务器 DAV 套件（`S01`–`S21`）覆盖而非合成文件系统模拟 |
| `P08` | `auto` 与 `fixed` 策略绝不提议未启用、未批准、未核验、无有效 TLS、安全隔离、认证受阻或断路器打开的端点，且 `fixed` 绝不回退至其他地址（`INV-04`） | `SyncDPropertyContracts`（`backend/property_tests.cpp`） | `verified` |
| `P09` | 已受理的变更操作回执在经历任意重放、参数冲突、过期版本拒绝与真实 SQLite 守护进程重启序列后始终原样返回（`INV-12`） | `SyncDSwitchingContracts`（`durableProperty`） | `verified` |

## 能力证据

SyncD 仅在对应平台与构建形态经过完整验证时，才在 `session.hello` 与 `snapshot.daemon.capabilities` 中将相应运行时能力设为 `true`：

| 能力标志 | 宣告为 `true` 的条件 | 覆盖职责范围 |
|---|---|---|
| `engine` | 编译并链接了打补丁后的上游 `libsync` | 所有正式发布的 Windows 与 macOS 安装包均为 `true`（仅纯传输层独立契约测试构建为 `false`）。 |
| `login` | 控制数据库状态为 `normal` | 浏览器 Login Flow v2 认证、系统凭据库托管与崩溃安全的重新认证（`accounts.md`）。 |
| `fullSync` | `engine && stateAvailable` | 双向 WebDAV 同步、分块上传、冲突双版本保留与批量删除保护（`S01`–`S21`）。 |
| `endpointAutoSwitch` | `engine && stateAvailable` | 多服务器地址预探测、命名空间核验、`auto` / `fixed` 策略与静止边界故障转移（`N01`–`N22`）。 |
| `multiAccount` | `stateAvailable` | 同服或跨服多账户并发同步、独立地址切换与非阻塞账户移除（`R05`）。 |
| `virtualFiles` | `engine && stateAvailable && OnDemandRoot::available()` | 运行着 Cloud Files（`CldFlt`）的 Windows 11 主机为 `true`；macOS 及未启用 `CldFlt` 的精简版 Windows Server 为 `false`（[on-demand.md](on-demand.md)）。 |

## 已知限制

当前产品功能边界与平台限制汇总于 [platform-notes.md](platform-notes.md#已知限制)：

- **强制 VPN 网卡出口绑定与计费网络过滤（`N07`、`N23`）**：未对外宣告；端点选择基于已核验源的可达性、`kind` 优先级与实测延迟，不按操作系统网卡名称过滤。
- **macOS 按需文件**：macOS 上 `virtualFiles` 为 `false`（仅提供完整本地文件同步；File Provider 扩展集成留作后续工作）。
- **端到端加密目录（`S18`、`S21`）与手工回滚 journal（`R18`）**。目录选择向导不支持勾选 E2EE 加密目录。SyncD 无法检测用户在进程外手工用旧副本覆盖 `journals/<folder-id>.sqlite` 的行为。
- **整机物理休眠（`R15`）与真实 24 小时挂机（`R21`）**：自动化回归分别通过确定性的 35 秒整进程挂起断连测试（`sleep-resume`）与 1 小时 24 倍时钟加速浸泡测试（`tools/test-soak.ps1`）持续覆盖。
