# URL 使用审计

由于 Nextcloud MyGo 允许将同一个账户绑定到同一台 Nextcloud 服务器的多个已核验 HTTPS 地址，SyncD 对上游 `libsync`（`third_party/nextcloud`）内部的每一处网络请求面进行了逐项审计与收口约束，确保凭据绝不跨源泄露、重定向绝不逃逸出已批准路径，且同步 journal 在切换地址后能够安全恢复对账。

## 范围

下表所有源码路径均相对于 `third_party/nextcloud`（Nextcloud Desktop `v35.0.7`）。SyncD 在 `backend/`（`OriginBoundAccessManager`、`LoginFlow`、`EngineAdapter`、`RequestLifetime`、`resume_context.*`）中结合 `build-lock.json` 记录的最小化上游补丁共同实施以下安全边界（[upstream.md](upstream.md)）。

## 请求面

| 上游请求面 | 上游原始行为 | SyncD 强制边界与安全契约 |
|---|---|---|
| **凭据注入**（`src/libsync/creds/httpcredentials.cpp`） | 只要未设置 `DontAddCredentialsAttribute` 即附加 HTTP Basic `Authorization`，自身不校验目标 origin 是否获批 | `OriginBoundAccessManager` 在注入凭据前严格校验精确的已批准 `https://` 协议、主机、端口与安装路径前缀，剥离任何内嵌 URL userinfo，直接拒绝未批准目标（`INV-03`）。 |
| **HTTP 重定向**（`src/libsync/abstractnetworkjob.cpp`） | 解析相对 `Location`，跨主机/端口时移除 `Authorization`，但允许调用方覆盖重定向策略 | SyncD 在登录、元数据与 `libsync` 网络管理器上统一强制手动重定向策略；活动端点一旦返回跨源或降级为明文 HTTP 的 `3xx` 重定向，立即触发 `ENDPOINT_UNTRUSTED` 安全隔离。 |
| **网络请求日志**（`src/libsync/accessmanager.cpp`） | 向 Qt 日志分类输出完整请求 URL 与部分响应头 | SyncD 抑制并脱敏上游网络日志，同时保持稳定的 HTTP/1.1 传输模式，确保签名查询参数、认证头与任何机密绝不进入日志或诊断包。 |
| **远端 `MOVE`**（`src/libsync/propagateremotemove.cpp`） | 基于当前运行时 DAV 基地址与目标相对路径拼装 WebDAV `Destination` 头 | 已在根路径与子路径（`/nc/`）部署及 Unicode 文件名下完整验证；补丁 `0019` 保护网络中断时的本地重命名，丢失 `MOVE` 应答后通过 `oc:fileid` 重新发现对账恢复，绝不重复重放（`INV-08`）。 |
| **分块上传 v2**（`src/libsync/propagateuploadng.cpp`） | 创建相对路径上传会话（`MKCOL`），逐块上传后发送带 `Destination` 的最终 `MOVE` | 补丁 `0018` 使覆盖已有文件的修改统一走 `chunking-v2` 以防服务器原地截断；分块 URL 始终相对于当前 epoch 的账户地址派生，中断的分块会话或丢失应答的最终 `MOVE` 可在新源上按分块列表与校验和无缝续传或接纳（补丁 `0016`，`INV-08`、`INV-09`）。 |
| **直连下载优化**（`src/libsync/propagatedownload.cpp`） | 支持跳转到服务器下发的外部直连下载 URL 并附带可选 `Cookie` | 禁用跨源直连下载分支，确保所有文件传输严格限制在用户批准且经 TLS 验证的 Nextcloud 源之内（`INV-03`）。 |
| **Journal 断点续传表**（`src/common/syncjournaldb.h`） | 持久化 `DownloadInfo`、`UploadInfo` 与 `PollInfo`（其中 `PollInfo` 含在发现阶段之前消费的特定端点 URL） | 跨源重绑定前，`resume_context.*` 只读检查 `journals/<folder-id>.sqlite`。放行带 ETag 的相对路径下载（补丁 `0014`）、带校验和的单次 `PUT` 及带校验和的 `chunking-v2` 会话。若存在 `PollInfo` URL 或旧版 `v1` 分块记录则以 `RESUME_CONTEXT_UNSUPPORTED` 安全阻断切换，绝不篡改或删除 journal（`INV-02`、`INV-09`）。 |
| **WebDAV `207 Multi-Status`**（`src/libsync/networkjobs.cpp`） | 解析 `href`、`oc:id`、`oc:fileid`、`ETag`、权限串及属性级 `propstat` 状态 | 命名空间核验（`backend/namespace.*`）比对包含实例标识的完整 `oc:id`，严格区分 `403`/`423`/`429` 约束与身份不匹配，拦截消失的 `files_external` 挂载点（`DISCOVERY_INCOMPLETE`），并捕获同秒不同大小的覆写（补丁 `0022`）。 |
| **Login Flow v2 与 OCS 能力集** | 上游 GUI 将账户 URL、钥匙串键名、在线状态轮询与服务器主题配置耦合在一起 | SyncD 运行独立限源的 `LoginFlow`，使用 UUID 凭据引用存储应用密码，并在每个 epoch 以无界面模式仅安装与文件同步相关的 OCS 能力子集（补丁 `0012`、`0015`）。 |
| **WebSocket 推送与签名分享链接** | 可选的 `pushNotifications` 长连接及浏览器分享/头像链接 | 在 SyncD 无界面账户运行时中保持禁用，杜绝后台长连接跨越端点 epoch 存活（`INV-06`），且服务器返回的任何链接绝不自动获得凭据发送授权。 |

## 源与重定向强制边界

1. **零隐式源信任**：每个网络管理器仅归属于单一账户 epoch 及单一经用户显式批准的 `(scheme = https, host, port, basePath)` 四元组。任何超出该前缀的请求在离开进程前即被直接拒绝。
2. **禁止跟随重定向转发凭据或请求体**：`LoginFlow`、`probeEndpoint` 与 `OriginBoundAccessManager` 均不跟随自动重定向。已批准端点一旦返回重定向响应，立即转入 `ENDPOINT_UNTRUSTED` 安全隔离，绝不将 WebDAV 请求体或凭据转发至第三方主机。
3. **零机密泄露验证**：自动化真实服务器凭据吊销与文件扫描测试（`R22`）验证 `control.sqlite`、守护进程日志及 `diagnostics.export` 导出的诊断支持包中均不存在密码、应用密码、`Authorization` 头、轮询令牌、本机路径或用户文件名。

## 跨源传输恢复

将账户切换到另一处已核验地址时，SyncD 严格区分**旧 Epoch 资源排空**与**新 Epoch 发现对账**两个阶段：

- **排空与原子提交**：SyncD 等待旧 epoch 下所有活动的 `QNetworkReply`、`QNetworkAccessManager` 及 Cloud Files 按需回调彻底结束并析构，核实 `SyncJournalDb` 未发生粘性 SQLite 提交错误（补丁 `0011`），并以只读方式运行 `resume_context.*` 检查。
- **允许跨源续传的三类无源状态**：
  - *断点续传下载*：使用相对本地 `.~` 临时路径且携带非空 `ETag` 的记录（`GETFileJob` 在新源上核对 `ETag`、`Content-Range` 与字节长度后安全续传）。
  - *结果未确认的单次 `PUT` 上传*：`transferid = 0`、`chunk = 0`、大小非负、`modtime` 为正且携带非空内容校验和的记录（新源上的远端发现会先比对服务器文件校验和，确认上次写入是否已落盘）。
  - *分块上传会话（`chunking v2`）*：`transferid != 0`、`chunk = 0`、本地大小与修改时间仍匹配且携带非空内容校验和的记录（`PropagateUploadFileNG` 在新源上通过 `PROPFIND` 列举已上传分块并从最后一个连续分块处续传，或在发现阶段按校验和直接接纳已组装完成的文件）。
- **失败关闭兜底**：若 journal 中包含绑定 URL 的 `PollInfo` 记录、旧版 `v1` 分块索引、畸形相对路径或损坏的 SQLite 头部（补丁 `0013`），跨源重绑定会直接拒绝并返回 `RESUME_CONTEXT_UNSUPPORTED` 或 `JOURNAL_ERROR`，同时原字节不动地保护同步 journal。
