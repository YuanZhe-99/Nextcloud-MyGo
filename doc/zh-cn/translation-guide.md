# 翻译指南

## 1. 范围

`doc/en-us/` 为权威版本。`doc/zh-cn/` 镜像它；界面字符串位于 ARB 目录中。`PLAN.md` 以中文撰写，不做镜像。

## 2. 结构一致

两棵目录树包含相同的文件，标题、表格行和代码块数量相同；代码块逐字节一致。由
`go run ./tools/checkdocs` 强制检查。

## 3. 不翻译的内容

代码、命令、路径、配置键、标识符、错误码、不变量编号（`INV-01` 等）、版本号、产品与公司名称（Nextcloud、
Nextcloud-MyGo、MyGo、Qt、Microsoft），以及协议与 API 名称（WebDAV、JSON-RPC、Login Flow v2、CFAPI）。

## 4. 风格

句子平实简短。中文使用全角标点，中英文之间仅在有助阅读时加空格。

## 5. 术语表

| English | 简体中文 |
|---|---|
| sync | 同步 |
| sync root | 同步根 |
| folder (sync mapping) | 目录（同步映射） |
| journal | journal（同步数据库） |
| SyncD | SyncD（同步服务进程） |
| Control DB | 控制数据库（Control DB） |
| crash ledger | 崩溃记录 |
| state availability | 状态可用性 |
| ancestor-presence event | 祖先存在事件 |
| endpoint | 端点 |
| origin | origin |
| canonical URL | 规范地址 |
| endpoint epoch | 端点 epoch |
| switch | 切换 |
| quiescent boundary | 静止边界 |
| safe point (interface words for a quiescent boundary) | 安全时机 |
| rename | 重命名 |
| namespace verification | 命名空间核验 |
| acknowledge (an origin) | 认可（origin） |
| credential reference | 凭据引用 |
| reauthentication | 重新认证 |
| credential rotation | 凭据轮换 |
| rollback | 回滚 |
| reserved vault slot | 预留凭据库槽位 |
| app password | 应用密码 |
| conflict | 冲突 |
| conflict copy | 冲突副本 |
| deletion protection | 删除保护 |
| proposal | 提案 |
| dirty generation | dirty generation |
| circuit breaker | 断路器 |
| debounce | 防抖 |
| blocking reason | 阻塞原因 |
| operation ID | operationId |
| snapshot | 快照 |
| rediscovery | 重新发现 |
| test build | 测试构建 |
| dependency bootstrap | 依赖引导 |
| runner (CI) | 运行器 |
| Restart Manager (Windows) | 重启管理器 |
| pre-release | 预发布 |
| license bundle | 许可证包 |
| corresponding source | 对应源代码 |
| version directory | 版本目录 |
| Apps entry | 应用列表条目 |
| on-demand files | 按需文件 |
| full files (folder mode) | 完整文件 |
| availability (how an on-demand folder keeps its files) | 可用性 |
| Always keep on this PC | 始终保留在此电脑上 |
| Free up space | 释放空间 |
| online only | 仅在线 |
| Merge and continue | 合并并继续 |
| rename (an address) | 重命名 |
| security quarantine (an address) | 安全隔离 |
| waiting for verification | 等待核验 |
| review (lifting a quarantine) | 复核 |
| operation receipt | 回执 |
| region (of a MyGo view) | 区域 |
| signal (MyGo state) | 信号 |
| flyout (tray panel) | 浮出面板 |
| Home (the main page) | 主页 |
| sidebar | 边栏 |
| rail (the folded sidebar) | 窄栏 |
| top tabs (navigation) | 顶部标签 |
| pane (the main window's) | 面板 |
| This PC (in the interface) | 本机 |
| server storage full (quota) | 服务器存储空间已满 |
| start report | 启动报告 |
| placeholder | 占位文件 |
| hydration | 按需下载（hydration） |
| free up space (dehydration) | 释放空间（dehydration） |
| always keep on this device | 始终保留在此设备上 |
| directory population | 目录填充（population） |
| Cloud Files provider | 提供程序（provider） |
| switch to on-demand files (automatic conversion) | 改用按需文件 |
| conversion pass | 转换流程 |
| navigation pane entry (Explorer) | 导航窗格条目 |
| Dismiss (a note) | 关闭 |
| sleep and resume | 休眠与唤醒 |
| simulation, simulated (sleep) | 模拟，模拟休眠（emulated x64 仍是“仿真”） |
| suspend (a process) | 挂起（进程） |
| soak run | 浸泡运行 |
| property test, seed, minimal failing sequence | 性质测试、seed、最小失败序列 |
| application bundle (`.app`) | 应用包（`.app`） |
| disk image (`.dmg`) | 磁盘映像（`.dmg`） |
| Keychain (macOS) | 钥匙串 |
| Apple Development certificate | Apple Development 证书 |
| ad-hoc signing | 临时签名（ad-hoc） |
| Dock icon (macOS) | 程序坞图标 |
| menu bar icon (macOS) | 菜单栏图标 |
| status indicator (tray badge) | 状态标识 |
| paired executable | 配对程序 |
| retry startup | 重试启动 |
| reconnect | 重新连接 |
| diagnostic mode | 诊断模式 |

## 6. 审阅清单

- 两棵树的文件、标题、表格和代码块一致。
- 术语使用一致。
- 链接在各自目录树中指向相同的文档。
