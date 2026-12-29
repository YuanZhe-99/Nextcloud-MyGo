# 翻译指南

## 1. 范围

`doc/en-us/` 是权威英文文档树，`doc/zh-cn/` 是其完整对应的简体中文镜像。用户界面文案独立存放在 ARB 本地化词表中（`locales/en.json`、`locales/zh-Hans.json`、`locales/zh-Hant.json` 与 `locales/ja.json`，由 `go tool mygo i18n check` 自动校验）。

## 2. 结构一致性

`doc/` 下的每个语言目录必须包含完全相同的 Markdown 文件集合，且每个对应文件的标题层级序列、表格总行数以及围栏代码块内容必须完全一致（代码块须逐字节相同）。本地验证与 CI 中的 `go run ./tools/checkdocs` 会自动强制检查结构一致性。

## 3. 保持原样不翻译的内容

源码、命令行命令与参数、文件路径、JSON/SQLite 键名、Go 与 C++ 标识符、原因码（`AUTH_REQUIRED`、`QUIESCE_STALLED` 等）、不变量与测试用例编号（`INV-01`、`S01`、`N01`、`R01`、`P01`）、版本号、产品与公司名称（`Nextcloud`、`Nextcloud MyGo`、`Nextcloud-MyGo`、`MyGo`、`MyGo-UI`、`Qt`、`Apple`、`Microsoft`）以及协议和 API 名称（`WebDAV`、`JSON-RPC 2.0`、`Login Flow v2`、`CFAPI`、`FSEvents`）一律保留原文。

## 4. 行文风格

面向普通用户与外部开发者编写清晰、自然、地道的中文，避免生硬的逐词直译。中文正文使用全角标点符号，并在汉字与内联西文标识符或数字之间按需保留空格以提升可读性。

## 5. 术语表

| English | 简体中文 |
|---|---|
| user guide | 用户指南 |
| architecture | 架构设计 |
| Function Explanation Layer | 函数说明层 |
| invariant | 不变量 |
| sync | 同步 |
| sync root | 同步根 |
| folder (sync mapping) | 目录（同步映射） |
| journal (`SyncJournalDb`) | journal（同步数据库） |
| idle poll | 空载轮询 |
| WAL checkpoint | WAL 检查点 |
| SyncD | SyncD（后台同步服务进程） |
| Control DB (`control.sqlite`) | 控制数据库（Control DB） |
| crash ledger | 崩溃账本 |
| state availability | 状态可用性 |
| diagnostic mode | 诊断模式 |
| service recovery | 服务连接恢复 |
| retry startup / reconnect | 重试启动 / 重新连接 |
| paired executable | 配对程序 |
| peer credentials | 对端凭据 |
| trust anchor | 信任锚点 |
| endpoint | 端点（服务器地址） |
| origin | origin（源） |
| canonical URL / primary address | 规范地址 / 主地址 |
| endpoint epoch | 端点 epoch |
| switch | 切换 |
| quiescent boundary | 静止边界 |
| safe point | 安全时机 |
| namespace verification | 命名空间核验 |
| acknowledge / approve (an origin) | 认可 / 批准（origin） |
| waiting for verification | 等待核验 |
| security quarantine | 安全隔离 |
| review / Verify again | 复核 / 重新核验 |
| credential reference | 凭据引用 |
| reserved vault slot | 预留凭据库槽位 |
| app password | 应用密码 |
| reauthentication / credential rotation | 重新认证 / 凭据轮换 |
| held revocation | 延迟吊销 |
| rollback | 回滚 |
| conflict / conflict copy | 冲突 / 冲突副本 |
| deletion protection | 删除保护 |
| proposal | 提案 |
| dirty generation | dirty generation |
| circuit breaker | 断路器 |
| debounce | 防抖 |
| blocking reason | 阻塞原因 |
| operation key / operation receipt | `operationKey` / 操作回执 |
| snapshot | 快照 |
| rediscovery | 重新发现 |
| on-demand files | 按需文件 |
| full files (folder mode) | 完整文件 |
| placeholder | 占位文件 |
| hydration | 按需下载（hydration） |
| dehydration / Free up space | 释放空间（dehydration） |
| availability | 可用性 |
| Always keep on this PC / device | 始终保留在此电脑 / 设备上 |
| online only | 仅在线 |
| Use on-demand files (conversion pass) | 改用按需文件（转换流程） |
| navigation pane entry (File Explorer) | 导航窗格条目（文件资源管理器） |
| Merge and continue | 合并并继续 |
| first-run tour | 首次启动引导 |
| Home (main page) | 主页 |
| navigation island | 导航岛 |
| sidebar / side rail | 侧边导航栏 / 窄栏 |
| top tabs | 顶部标签 |
| pane (content pane) | 面板（内容面板） |
| region / signal (MyGo UI) | 区域 / 信号 |
| flyout (tray panel) | 浮出面板（托盘快捷面板） |
| menu bar icon / tray icon | 菜单栏图标 / 托盘图标 |
| Dock icon (macOS) | 程序坞图标 |
| status indicator (badge) | 状态标识（角标） |
| server storage full (quota) | 服务器存储空间已满 |
| startup report | 启动报告 |
| support bundle | 诊断支持包 |
| dependency bootstrap | 依赖引导 |
| runner (CI) | 运行器 |
| annotated tag | 附注标签 |
| application bundle (`.app`) | 应用包（`.app`） |
| disk image (`.dmg`) | 磁盘映像（`.dmg`） |
| stale socket | 残留套接字 |
| Keychain (macOS) | 钥匙串 |
| Windows Credential Manager | Windows 凭据管理器 |
| Apple Development certificate | Apple Development 证书 |
| notarization / quarantine (macOS) | 公证 / 隔离属性 |
| ad-hoc signing | 临时签名（ad-hoc） |
| license bundle / corresponding source | 许可证包 / 对应源代码 |
| version directory | 版本目录 |
| soak run | 浸泡测试 |
| property test / seed | 性质测试 / 随机种子（seed） |

## 6. 审校清单

- `go run ./tools/checkdocs` 检查通过（两侧文件列表、标题数量、表格行数与围栏代码块完全一致）。
- 术语表译法在各篇文档中保持统一，中文表达自然流畅。
- `doc/zh-cn/` 内部的相对文档链接、`#anchor` 章节锚点以及跨仓库双语文档链接均准确指向对应的 `doc/zh-cn/` 文件与中文标题锚点。
