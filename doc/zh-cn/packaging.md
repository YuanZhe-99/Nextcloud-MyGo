# 打包与安装

Nextcloud MyGo 按目标平台与架构分发自包含的全原生安装包，将图形界面与后台服务 **SyncD** 作为经过成对校验的单一整体交付：**Windows 11（`ARM64` 与 `x64`）** 提供当前用户 `setup.exe` 安装程序，**macOS 14.4+（`arm64`）** 提供内含 `Nextcloud MyGo.app` 的 `.dmg` 磁盘映像。

## 工具链

在 Windows 上，Nextcloud MyGo 采用专门编写的原生 Go 安装器（`packaging/windows/setup`）而非 NSIS 或 WiX MSI：NSIS 会向安装目录写入 32 位 `x86` 卸载程序（违反纯原生 ARM64 安装包要求），而 Go 安装器可直接编译为纯正的原生 `ARM64` 与 `x64` 可执行文件、始终以非特权用户态（`asInvoker`）运行、直接通过 SyncD 的 JSON-RPC 协议协商更新安全时机并释放 Cloud Files 同步根，且与主程序一样接受统一的 PE 架构纯度校验。

| 组件 | 路径 | 职责说明 |
|---|---|---|
| **打包入口脚本** | `tools/package.ps1`、`tools/package-macos.sh` | 编译图形界面、收集开源许可证包、提取动态库运行时闭包、校验二进制架构并生成 `.exe` 安装器或 `.app` / `.dmg`（配置签名密钥时同步产出签名更新包）。 |
| **收集与架构校验工具** | `tools/pkg` | 计算 Windows DLL 与 macOS 框架/动态库依赖闭包、生成 `manifest.json` 与 Windows `.syso` COFF 资源、检查 PE 与 Mach-O 架构纯度并签发 Ed25519 更新清单。 |
| **Windows 安装 / 卸载程序** | `packaging/windows/setup` | 支持英语、简体中文、繁体中文与日语四语界面及 `-quiet` 命令行静默模式的当前用户安装器、安全时机升级器与 Cloud Files 感知卸载器。 |
| **发布清单与自更新运行时** | `internal/release` | 安装清单校验、Ed25519 更新包验签、Windows `setup.exe -update` 交接以及 macOS `.app` 应用包原子替换。 |
| **Windows 实装冒烟测试** | `tools/package-smoke.ps1` | 在隔离配置档案下执行真实的当前用户安装、覆盖重装、跨版本安全时机升级、本地回环签名更新与彻底卸载验证。 |

## 构建安装包

### Windows（`ARM64` 或 `x64`）

```powershell
./tools/bootstrap-deps.ps1 -Architecture ARM64
# (after building upstream engine and SyncD into build/syncd-ARM64 — see development.md)
./tools/package.ps1 -Arch ARM64
go run ./tools/pkg check -arch ARM64 build/package/ARM64/Nextcloud-MyGo-*-ARM64
./tools/package-smoke.ps1 -Setup build/package/Nextcloud-MyGo-*-arm64-setup.exe
```

`tools/package.ps1` 自动解析 `build/syncd-<Arch>/CMakeCache.txt` 以定位 SyncD 实际链接的打补丁上游构建树与 Qt/vcpkg 前缀，仅收集运行所需的动态库闭包（含 `qopensslbackend.dll`、`qsqlite.dll`、OpenSSL `libssl-3` / `libcrypto-3`、`nextcloudsync_vfs_cfapi.dll` 及对应 Visual C++ 运行时），生成 `qt.conf` 将 Qt 插件搜索范围严格锁定在版本目录内，执行 `nextcloud-mygo-syncd.exe --version` 核对版本号、协议版本与数据库 schema 与 `manifest.json` 完全一致后，在本地输出 `build/package/Nextcloud-MyGo-<version>-<arch>-setup.exe`（发布至 GitHub Release 时按 `.github/distribution.json` 映射为 `nextcloud-mygo-<version>-windows-amd64-setup.exe` 与 `nextcloud-mygo-<version>-windows-arm64-setup.exe`）。

### 测试版本

向 `tools/package.ps1` 传入 `-TestVersion X.Y.Z` 可在不修改已提交的 `internal/version/version.go`、`mygo.json` 或 `backend/CMakeLists.txt` 的前提下，于独立的 `build/syncd-<Arch>-testversion` 构建树中生成供跨版本升级测试使用的安装包（`Nextcloud-MyGo-X.Y.Z-testversion-<arch>-setup.exe`，清单标注 `testVersion: true`）：

```powershell
./tools/package.ps1 -Arch ARM64 -TestVersion 0.3.6
./tools/package-smoke.ps1 -Setup build/package/Nextcloud-MyGo-0.3.5-arm64-setup.exe `
    -UpgradeTo build/package/Nextcloud-MyGo-0.3.6-testversion-arm64-setup.exe
```

### 许可证文本

每个安装包均内嵌由 `tools/licenses.ps1` 或 `tools/licenses-macos.sh` 生成并写入 `manifest.json` 哈希校验的完整开源许可证包（[ci.md](ci.md#许可证包)）。若缺少以下任一文件，`tools/pkg stage` 会直接拒绝打包：`LICENSE.txt`（`GPL-3.0`）、`THIRD_PARTY_NOTICES.md`、`SOURCE.txt`（精确记录仓库标签/提交、Nextcloud Desktop 标签/提交、有序补丁清单及各原生依赖提交哈希）、Nextcloud Desktop 的 `COPYING` 与文件级 `LICENSES/`、实际链接的各 Qt 模块与原生库（`OpenSSL`、`SQLite`、`zlib`、`QtKeychain`、`KArchive`、`libp11`）许可证目录，以及包含 Go 工具链与全部所链接 Go 模块许可证的 `licenses/Go/`。

## 安装目录布局

在 **Windows** 上，安装器采用不可变的版本子目录结构，确保正在运行或升级切换中的 SyncD 绝不会混用不同版本的 Qt 或引擎 DLL：

```text
%LOCALAPPDATA%\Programs\Nextcloud-MyGo\
  install.json                 {"current": "versions/0.3.5-1a2b3c4d"}
  uninstall.exe                current version's uninstaller
  versions\0.3.5-1a2b3c4d\
    Nextcloud-MyGo.exe         UI client
    nextcloud-mygo-syncd.exe   SyncD daemon
    Qt6*.dll, nextcloudsync.dll, nextcloud_csync.dll, nextcloudsync_vfs_cfapi.dll,
    qt6keychain.dll, KF6Archive.dll, libssl-3-*.dll, libcrypto-3-*.dll,
    sqlite3.dll, zlib1.dll, libp11.dll, MSVCP140*.dll, VCRUNTIME140*.dll, ...
    plugins\tls\qopensslbackend.dll
    plugins\sqldrivers\qsqlite.dll
    qt.conf, sync-exclude.lst, manifest.json,
    LICENSE.txt, THIRD_PARTY_NOTICES.md, SOURCE.txt, licenses\
```

用户数据始终独立保存在安装目录之外：SyncD 配置档案位于 `%LOCALAPPDATA%\Nextcloud-MyGo\syncd\<profile-hash>`，图形界面设置位于 `%APPDATA%\Nextcloud-MyGo`。

## 清单文件

`manifest.json` 记录 `product`、`version`、`arch`、`os`、前后端可执行文件名、`protocol`（取自 `protocol/contract.json` 的 `major` 与 `minor`）、`controlSchema`（解析自 `backend/control.cpp` 中唯一的 `PRAGMA user_version` 赋值）、签名与更新标志，以及包内每个文件的精确字节大小与 SHA-256 校验和。安装器与更新器在切换当前版本指针前均会逐文件核对 SHA-256。

## 架构检查

`go run ./tools/pkg check` 直接解析二进制文件头与动态库导入表，无需运行目标程序即可完成严苛校验：

| 检查目标 | 触发失败拒绝的条件 |
|---|---|
| **Windows PE（`-os windows -arch ARM64\|x64`）** | 出现任何跨架构映像（`ARM64` 包混入 `x86`/`x64`，或 `x64` 包混入 `ARM64`/`x86`）或 `ARM64EC` 映像；除微软官方 Visual C++ 运行时 DLL 之外的任何 `ARM64X` 混合映像；无法由版本目录自身或 Windows 系统 DLL 满足的任何导入项；依赖系统已安装 VC++ Redistributable 才能解析的运行时导入；或 `nextcloud-mygo-syncd.exe`、`setup.exe`、`uninstall.exe` 缺少 `RT_GROUP_ICON` 图标资源。 |
| **macOS Mach-O（`-os darwin -arch ARM64`）** | 出现任何 `x86_64` 或多架构通用（Universal）胖二进制切片；引用任何 `/opt/homebrew`、`/usr/local` 或非系统外部 dylib；指向应用包外部的 `LC_RPATH`；最低系统部署目标 `minos` 高于 `LSMinimumSystemVersion`（`14.4`）；`Contents/MacOS/` 下混入非 Mach-O 数据文件；悬空或越界符号链接；以及缺失任何必需许可证文件。 |

## 安装与升级

在 Windows 上，`setup.exe` 与 `uninstall.exe` 均为支持每显示器高 DPI 的原生图形窗口程序（内嵌 `asInvoker` 清单及由 `tools/pkg resources` 编译的 Nextcloud 图标与版本信息），同时完整支持命令行静默控制。安装与卸载窗口自动跟随 Windows 系统显示语言匹配英语、简体中文、繁体中文或日语（其他系统语言回退为英语），且卸载确认窗口默认将键盘焦点置于**取消**按钮以防止误触：

| 参数 | 行为说明 |
|---|---|
| *（无参数）* | 打开图形化安装 / 升级 / 重装向导窗口。 |
| `-update` | 供应用内自更新直接打开进度窗口并执行更新，完成后自动启动新版本（若中途被拒则自动重新打开原版界面）。 |
| `-uninstall` [`-remove-user-data`] | 打开图形化卸载窗口（传入 `-remove-user-data` 时默认勾选**同时移除我的账户和设置**）。 |
| `-quiet` | 无窗口控制台静默执行并输出步骤日志（成功退出码 `0`，失败 `1`，参数非法 `2`）。 |
| `-no-launch` | 安装或升级完成后不自动启动 `Nextcloud-MyGo.exe`。 |

安装前预检一旦发现以下任一情况，会在写入任何文件前直接中止并给出说明：
- 安装包架构与当前 Windows 系统原生架构不一致（阻止在 Windows ARM64 上安装运行于仿真模式的 `x64` 包）。
- 已安装版本或现有控制数据库 schema 高于当前安装包（禁止不安全的降级覆盖）。
- 已安装版本属于另一处理器架构（提示先卸载旧架构包；同步文件与配置数据均会保留）。
- 安装器自身或正在运行的 Nextcloud MyGo 处于管理员提权状态（杜绝启动提权守护进程）。

安全时机安装与升级顺序：
1. 将文件解压至 `versions\<version>-<随机串>.partial`，按 `manifest.json` 完整校验 SHA-256 后重命名就位（校验失败仅清理 `.partial` 临时目录）。
2. 关闭无状态图形界面窗口，既释放单客户端 SyncD 管道供安装器连接，又防止界面在切换中途重新拉起旧版 SyncD。
3. 若当前配置档案有运行中的已安装版 SyncD，通过绝不自动拉起进程的 `syncd.ConnectRemote` 连接并调用 `daemon.prepareUpdate(<目标版本>)`：若存在待用户复核的批量删除（`DECISION_PENDING`）则立即中止安装（安装器绝不替用户做决定）；若活动同步或地址切换尚未结束（`QUIESCE_STALLED`）则每秒重试、最多等待 `2 min`。若超时或被拒，安装器会清理刚解压的新目录、重新启动原版图形界面并保持原 SyncD 继续运行。
4. 发送 `daemon.shutdown`（最多等待 `30 s`），更新根目录 `uninstall.exe`、`install.json`、开始菜单快捷方式、应用列表注册表项及开机启动项路径，清理旧版本目录后启动新版图形界面（由其拉起配对的新版 SyncD）。

## 签名更新

配置了 `MYGO_UPDATER_PRIVATE_KEY`（由 `go tool mygo keygen` 生成，对应 `mygo.json` 中的公钥 `updates.publicKey`）的正式发布流程会生成 Ed25519 签名的整包更新归档（`Nextcloud-MyGo-<version>-<arch>-update.zip` + `update-windows-<goarch>.json` 以及 `Nextcloud-MyGo-<version>-macos-arm64-update.zip` + `update-darwin-arm64.json`）。项目故意不使用仅替换单个前端可执行文件的默认更新方式，从而保证图形界面、SyncD 以及配套 Qt/引擎动态库始终成对原子升级。未注入私钥的本地构建不包含更新源，界面上的更新按钮会自动禁用并如实说明。

安装签名更新时（[gui.md](gui.md#更新)）：
1. `internal/release` 通过 HTTPS 下载更新包，使用内置公钥校验文件大小与 Ed25519 签名，并核验签名包内 `update.json` 的产品名、操作系统、处理器架构及必须严格更新的版本号（防止篡改未签名外部清单导致降级或错装架构）。
2. 界面向 SyncD 请求 `daemon.prepareUpdate` 安全时机并发送 `daemon.shutdown` 干净停止守护进程；若 `30 s` 内未能确认断开连接，则立即中止更新并调用 `Remote.StartAgain` 恢复监管。
3. **Windows** 上通过 `release.StartSetup` 启动 `setup.exe -update`（日志写入 `update\setup.log`）；**macOS** 上将校验通过的新版 `.app` 暂存至 `~/Library/Caches/Nextcloud-MyGo/update/` 并启动其 `-apply-update` 辅助进程（`release.ApplyMacUpdate`），等待旧界面退出后原子替换 `Nextcloud MyGo.app`（失败自动回滚）并重新启动应用。

## 卸载

在 Windows 上，`uninstall.exe -uninstall` 严格保证在删除任何程序文件之前先释放全部 Windows Cloud Files 按需同步根，防止留下无法打开的孤立仅在线占位文件：

1. 关闭无状态图形界面客户端。
2. 启动或连接当前配置档案的已安装 SyncD，等待最多 `20 s` 让可能正在收尾的启动自动转换稳定下来，随后对每个 `onDemand` 按需目录调用 `folders.remove`（遇到繁忙状态每秒重试，最多等待 `5 min`）：已下载到本地的文件无损还原为普通文件，仅在线占位文件在本地清理（服务器端文件完好保留），完整文件目录不受任何触碰（[on-demand.md](on-demand.md#移除)）。若勾选了 `-remove-user-data`，接着对每个账户调用 `accounts.remove` 删除系统凭据并尽最大努力吊销服务器应用密码。
3. 关闭 SyncD，并核查系统中已不存在属于当前配置档案账户的 `Nextcloud-MyGo!<SID>!` 同步根（其他独立开发档案的同步根予以保留）。若任一同步根未能安全释放，卸载会立即中止并重新打开界面提示具体受阻目录路径，绝不强删程序文件。
4. 清理不再被任何活动同步根引用的 `ApplicationName=Nextcloud-MyGo` `HKCU` 资源管理器导航条目、开机启动项、开始菜单快捷方式、系统应用列表条目、可选的用户配置目录（启用 `-remove-user-data` 时通过自底向上的 `removeTree` 彻底删除）以及程序安装目录。

## 与官方客户端共存

面向用户展示的快捷方式、窗口标题与系统应用列表统一显示为 **Nextcloud MyGo**；而文件系统目录、可执行文件名、命名管道 / Unix 套接字、注册表标识（`ApplicationName=Nextcloud-MyGo`）、钥匙串服务名以及 Cloud Files 提供程序标识（`Nextcloud-MyGo!...`）统一使用 **Nextcloud-MyGo**。安装器与应用均不注册 `nc://` 协议处理器、不抢占文件关联，也绝不读取或改动系统中已安装的官方 Nextcloud Desktop 客户端。

## macOS 应用包与 DMG

`tools/package-macos.sh --arch arm64` 在本地构建面向 macOS 14.4+ Apple Silicon 的自包含应用包与 `Nextcloud-MyGo-<version>-macos-arm64.dmg`（附带 `/Applications` 拖拽安装符号链接；发布至 GitHub Release 时按 `.github/distribution.json` 映射为 `nextcloud-mygo-<version>-darwin-arm64-installer.dmg`）：

```text
Nextcloud MyGo.app/
  Contents/
    Info.plist
    MacOS/
      Nextcloud-MyGo           UI executable (CGO_ENABLED=0 arm64)
      nextcloud-mygo-syncd     SyncD daemon (native arm64)
    Frameworks/
      Qt*.framework            thinned to pure arm64 with @rpath install names
      libnextcloudsync.0.dylib, libnextcloud_csync.0.dylib, libqt6keychain.1.dylib,
      libKF6Archive.6.dylib, libssl.3.dylib, libcrypto.3.dylib, libsqlite3.dylib,
      libz.1.3.2.dylib, libp11.3.dylib
    PlugIns/
      tls/libqopensslbackend.dylib
      sqldrivers/libqsqlite.dylib
    Resources/
      AppIcon.icns, qt.conf, sync-exclude.lst, manifest.json,
      LICENSE.txt, THIRD_PARTY_NOTICES.md, SOURCE.txt, licenses/
```

所有非代码资源（`qt.conf`、`sync-exclude.lst`、`manifest.json` 及许可证文件）均置于 `Contents/Resources/` 下，确保 `Contents/MacOS/` 仅包含纯 Mach-O 可执行文件并完整通过 `codesign --verify --deep --strict`。CI 正式发布使用持久化的 Apple Development 证书签名（`MACOS_SIGNING_IDENTITY`，升级后无缝保留 macOS 钥匙串访问信任；未提交 Apple 公证），本地开发构建则自动回退至临时签名（`-`）。

## 守护进程打包钩子

打包校验与安全时机升级依赖 SyncD 与 `internal/syncd` 共同提供的四项契约接口：

- **`daemon.prepareUpdate(targetVersion)` 与 `snapshot.daemon.startupReport`**：冻结新同步周期、等待在途任务自然收尾、写出 `control.pre-update.<id>.sqlite` 备份，并在新版本首次启动时汇报 schema 迁移与启动自检结果（[ipc.md](ipc.md#实现范围)）。
- **`syncd.ConnectRemote(ctx, profile, executable)`**：仅连接已运行的 SyncD 实例，绝不自行拉起子进程。
- **`nextcloud-mygo-syncd --version`**：无需配置档案或监听端口，直接输出单行 JSON 元数据（`version`、`protocol`、`controlSchema`、`engine`）。
- **已安装布局的动态库加载隔离**：Windows 上检测到同目录存在 `qt.conf` 时，立即将 Win32 DLL 搜索路径锁定为当前版本目录与 `System32` 并忽略外部 `QT_PLUGIN_PATH` 环境变量（macOS 上则通过 `@executable_path/../Frameworks` `@rpath` 与 `Contents/Resources/qt.conf` 实现同等的应用包内闭环隔离）。
