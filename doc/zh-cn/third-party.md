# 第三方代码

Nextcloud-MyGo 以 GPL-3.0 授权。本清单列出它复用或内嵌的每个上游、用途及相应义务。许可声明本身见
`THIRD_PARTY_NOTICES.md`。

## 清单

| 组件 | 仓库与版本 | 用途 | 许可证 | 修改 | 义务 |
|---|---|---|---|---|---|
| MyGo | `egoist/mygo`，最新标签 | 界面框架、打包 | MIT | 无 | 保留版权声明；其内嵌的 Kage 编译器与 MingCute 图标为 Apache-2.0 |
| MyGo-UI | `YuanZhe-99/MyGo-UI` v0.1.0 | 窗口配置与控件 | MIT | 无 | 随包附上模块许可证 |
| Kyokai 与 Easytier-MyGo 的文件 | `YuanZhe-99/Kyokai`、`YuanZhe-99/Easytier-MyGo` | `tools/checkdocs`、`internal/version` 模式、MyGo 维护技能、工作规范、界面的设计语言与窗口外观、首次设置插图中的电脑（`setupart.go`） | AGPL-3.0 / GPL-3.0，由作者本人改以 GPL-3.0 授权 | 调整名称与注释 | 无，除 Nextcloud-MyGo 自身许可证外 |
| Nextcloud Desktop | `nextcloud/desktop`，最新发行标签 | 链接进 SyncD 的同步引擎（`libsync`、`common`），以及用于按需目录的 Windows CFAPI 插件（`nextcloudsync_vfs_cfapi.dll`，不含 Shell 扩展）；应用图标 | GPL-2.0-or-later 及其他文件级许可证 | 仅通过 `patches/nextcloud/` 中的补丁 | 保留文件头；随发布提供许可证文本、对应源代码与构建补丁 |
| Lucide | `lucide-icons/lucide` | 界面图标，内联于 `internal/gui/style.go` | ISC | 以 SVG 路径形式复制 | 保留版权与许可声明（`THIRD_PARTY_NOTICES.md`） |
| Simple Icons | `simple-icons/simple-icons` | macOS 上首次设置插图中电脑的 Apple 标志 | CC0 1.0 | 无 | 无；该标志是 Apple 的商标（见下文） |

## 商标

未经修改的 Desktop v35.0.3 快照为 `third_party/nextcloud` 中的 Git 子模块，
提交为 `809fadb79180eeacb3fd5b83c804765822e2cd09`。原有许可证文件保留于其中。
`build-lock.json` 记录此审计输入；目前尚不代表已验证的 SyncD 构建。

Nextcloud 名称与图标是 Nextcloud GmbH 的商标。产品名称与图标复用遵循用户的决定；首次发布前核对商标条款。
`resources/icon.png` 是 `third_party/nextcloud/theme/colored/Nextcloud-icon.svg` 未经修改、以 1024×1024
渲染的结果；`mygo build` 将其制成可执行文件图标，快捷方式与应用列表条目显示该图标。
`backend/platform/windows/syncd.ico`（`nextcloud-mygo-syncd.exe` 的图标，资源管理器用它显示其 Cloud Files 同步根与导航窗格条目）由
`resources/icon.png` 生成，尺寸为 16、20、24、32、40、48、64、128 和 256 px，条目为 PNG 压缩格式。
菜单栏 / 托盘图标渲染器（`internal/gui/trayicon.go`）沿用 `third_party/nextcloud/theme/white/nextcloud/state-ok.svg` 中的
Nextcloud 三环比例，以及同目录 `state-sync.svg`、`state-warning.svg`、`state-pause.svg` 和 `state-offline.svg` 的状态徽章约定。

首次设置的插图在这台电脑上画出其系统的标志：macOS 上为 Apple 标志（Simple Icons），Windows 上为画成四块窗格的 Windows
标志。它们分别是 Apple Inc. 和 Microsoft Corporation 的商标，仅用于标明这台电脑的系统。

## 计划中的组件

Qt、QtKeychain、TLS 后端与 SQLite 在 M0 选定并记录于 `build-lock.json` 后，连同确切版本与许可证加入本清单。
