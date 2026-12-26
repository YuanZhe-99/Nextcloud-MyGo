# 账户与登录

SyncD 在控制线程上统一管理账户创建、浏览器登录认证、凭据轮换与账户移除，并将应用密码严格保存在操作系统的原生凭据库中。图形界面与 SQLite 控制数据库全程不会接收或持久化任何应用密码。

## 归属与存储

- **操作系统原生凭据库**：SyncD 仅在内存中保存 Login Flow v2 轮询令牌，签发的应用密码仅写入 Windows 上的 **Windows 凭据管理器**（`backend/credentials_windows.cpp`）或 macOS 上的 **钥匙串服务**（`kSecClassGenericPassword`，服务名 `Nextcloud-MyGo`，`backend/credentials_darwin.cpp`）。
- **崩溃安全的账户创建**：启动登录流程时，先在 `control.sqlite` 中预留状态为 `creating` 的持久化账户记录及其 UUID 与派生凭据引用，随后才允许写入机密。只有当认证用户 UID 与 WebDAV 主目录集合身份（`oc:id`）双双核验通过后，账户才会原子切换为 `ready`。若 SyncD 在 `creating` 阶段重启，启动恢复会自动清理预留的凭据槽位（若底层凭据库清理失败则立即中止启动，绝不遗忘孤立机密）。
- **崩溃安全的重新认证与凭据轮换**。对已有账户执行重新认证（`accounts.reauthenticate`）会完整保留原有账户 UUID、已批准的服务器源、同步目录映射、本地同步根身份、`journals/<folder-id>.sqlite` 以及用户的暂停设置。
  1. 在正式凭据槽位之外额外预留两个派生的原生凭据库槽位：`candidate`（候选新凭据）与 `previous`（旧凭据备份）。
  2. 候选凭据必须验证通过与原账户完全一致的用户 UID、WebDAV 主目录根以及每一个已映射目录根后，才允许进入安装阶段。
  3. 关闭该账户的引擎准入并排空在途同步周期与 Cloud Files 按需下载后，先将旧凭据备份至 `previous` 槽位并在数据库中提交 `prepared` 阶段。若进程在 `prepared` 阶段崩溃，重启后会确定性地从备份恢复旧凭据（清理备份前先提交 `discarding`，若原本无凭据则恢复为空而非凭空捏造）；一旦提交 `installed` 阶段，重启后即保留已验证的新凭据，绝不猜测中断瞬间哪次写入获胜。
  4. 分配全新的同源 epoch 热重载运行时凭据，仅清除与凭据相关的阻塞原因（`AUTH_REQUIRED`、`CREDENTIALS_LOCKED`），保持用户暂停、TLS/身份安全隔离以及目录根/journal 安全门控不变，并对先前因旧凭据失效而受阻的备用地址重新发起命名空间核验。若运行时重载因端点探测忙（如 `QUIESCE_STALLED`）暂被推迟，SyncD 会按 `1 s` 翻倍至 `60 s` 的退避策略自动重试，待重载成功后再清理备份槽位并向规范主源尽最大努力吊销被替换的旧应用密码（若新旧密码完全相同则绝不误吊销）。
- **嵌套核验期间的会话生命周期隔离**：嵌套的 Qt 元数据核验请求通过控制线程共享租约持有创建它的 `LoginFlow` 会话对象，确保用户在核验中途取消登录并立即发起新登录时，既不会提前释放正在使用的对象，也不会让旧会话的迟到回调污染新会话。

## 多账户与移除

- **多账户并发与隔离**：SyncD 支持在同一台或多台不同的 Nextcloud 服务器上同时登录多个账户（`multiAccount` 能力）。端点列表、选择策略、服务器限流、切换意图、活动绑定与 epoch 全部按账户主键隔离，因此某个账户执行地址切换或重新认证时，绝不会暂停或阻塞其他账户的同步目录。
- **重复账户拦截**：一个账户严格对应一台服务器实例上的一个用户。Login Flow v2 完成命名空间证明后，若核验出的用户 UID 与 WebDAV 主目录 `oc:id` 与某个已就绪账户完全相同（无论用户输入的访问地址是公网域名还是内网地址），SyncD 都会以 `ACCOUNT_EXISTS` 拒绝重复添加，并自动吊销本次登录刚获取的应用密码。
- **非阻塞账户移除（`accounts.remove`）**：
  1. 立即将账户标记为 `removing`（后续所有定时器与异步回调均检查 `state == 'ready'`），取消进行中的登录或续期会话，关闭引擎准入，并请求停止、排空在途同步周期、地址探测与 Cloud Files 按需下载。
  2. 卸载该账户的所有目录运行时，并逐一注销 Windows Cloud Files 同步根（若有同步根在 `2 min` 内无法安全释放，则附带原因中止移除并重新挂载目录；本地已不存在的目录无占位文件，直接跳过）。
  3. 将未完成的切换回执标记为 `CANCELLED`，删除端点、切换、续期与目录映射记录及预留凭据槽位，并向主源发送 `DELETE /ocs/v2.php/core/apppassword` 吊销应用密码。本地用户文件与同步 journal 原封不动保留在磁盘上。若移除中途发生进程重启，启动恢复会在不重发网络请求的前提下完成本地清理，并将远端吊销标记为未确认。
- **认证状态投影（`account.auth`）**：当服务器拒绝已保存的应用密码（`AUTH_REQUIRED`）时投影为 `revoked`；当本机系统凭据库处于锁定状态（`CREDENTIALS_LOCKED`）或重新认证正在等待浏览器授权时投影为 `needsSignIn`；其余正常情形为 `signedIn`（重新认证等待期间，未暂停目录统一显示为等待登录，绝不维持陈旧的绿色同步状态）。

## 登录边界

- **严格的 HTTPS 与源校验（`INV-03`）**：输入的服务器地址默认补全 `https://`，拒绝包含用户信息（userinfo）、查询参数、锚点片段或歧义路径的 URL。服务器返回的浏览器登录页 URL 与轮询 URL 必须严格落在用户所选的精确 origin 与安装路径前缀内。登录与核验客户端全程禁用 HTTP 自动重定向并强制开启 TLS 证书校验。轮询令牌与登录链接仅驻留内存，绝不落盘。
- **HTTP 约束分类与账户级限流（`INV-14`）**：`LoginFlow` 与重新认证元数据请求按统一规则区分 `HTTP 403`（`PERMISSION_DENIED`）、`HTTP 423`（`REMOTE_LOCKED`）与 `HTTP 429`（`SERVER_THROTTLED`），绝不将其误判为密码错误或服务器身份不匹配。一旦收到确认的 `429` 响应，立即关闭当前会话的请求门并写入持久化的账户级单调 `Retry-After` 截止时间（下限 `60 s`，上限 `7 d`；超出 7 天的合法限流将禁止自动重试），重启守护进程或切换备用地址均无法绕过服务器限流。
- **20 分钟单调会话有效期与延迟吊销（Held Revocations）**：每次登录会话严格享有 `20 min` 单调时钟有效期（服务器限流延迟不会延长会话寿命），过期或取消后不再接受任何候选凭据。若已取消、失败或判定重复的登录已从服务器获取了应用密码，但吊销该密码的 `DELETE` 请求恰被服务器 `Retry-After` 限流延迟阻挡，SyncD 会在 `control.sqlite` 的 `held_revocations` 表中记录该待吊销项：
  - 在真正发出 `DELETE` 请求**之前**先在事务中删除 `held_revocations` 行；因此若进程在请求发出后崩溃，重启后绝不会盲目重发状态未知的 `DELETE`（而是如实报告 `APP_PASSWORD_REVOCATION_UNCONFIRMED`）。
  - 若进程在限流等待期间重启（库中仍存在 `held_revocations` 行且凭据仍在库中），SyncD 会恢复凭据预留与限流计时，等待至少 `60 s` 保底时间及剩余限流窗口结束后，向服务器发送且仅发送一次 `DELETE` 吊销请求。

## IPC 与能力

- `accounts.login.start` 在操作回执中返回独立的 `loginSessionId`、浏览器 `loginUrl` 与过期时间 `expiresAt`；前端通过 `accounts.login.status(loginSessionId)` 轮询进度，仅当账户正式提交为 `ready` 后才会返回 `accountId`。
- `accounts.reauthenticate(accountId, expectedRevision, operationKey)` 复用相同的浏览器会话回执与 `accounts.login.status` 轮询协议。守护进程重启会使尚未完成的登录或等待浏览器的续期会话安全过期，而不会移除已有的正常账户。
- 当被替换或废弃的应用密码因 `403`、无限期流控或网络中断而无法确认已在服务器端吊销时，状态结果会附带 `APP_PASSWORD_REVOCATION_UNCONFIRMED` 警告（Go 客户端 `WaitLogin` 同时返回保留的 `accountId` 与 `ErrCredentialCleanup`，提示用户可在 Nextcloud 网页端“安全”设置中手动清理旧应用密码）。

## 验证范围

- **确定性 C++ 契约测试**（`SyncDLoginContracts`、`SyncDReauthContracts`）：在可控时钟与脚本化传输层上覆盖非授权源/重定向拦截、`403`/`423`/`429` 与各类 `Retry-After` 头部边界、`20 min` 过期竞态、延迟吊销跨重启恢复、`prepared`/`installed`/`discarding` 三阶段崩溃回滚、相同密码免吊销以及嵌套 `LoginFlow` 取消租约安全。
- **真实 Nextcloud 服务器集成测试**（`tools/test-login.ps1`、`tools/test-reauth-lifetime.ps1`）：在真实 Nextcloud 服务器上验证完整 Login Flow v2 授权、系统凭据库跨重启持久化、`ACCOUNT_EXISTS` 重复登录拦截、多账户并发隔离（`multi-account`）、在线凭据轮换与旧应用密码吊销确认、跨重启延迟吊销（`held-revocation`）以及测试档案与系统凭据的彻底清理。
