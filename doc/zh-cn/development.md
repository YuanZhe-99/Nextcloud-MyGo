# 开发指南

Nextcloud MyGo 支持在 **Windows 11（`ARM64` 与 `x64`）** 和 **macOS 14.4+（Apple Silicon `arm64`）** 上执行全原生构建。所有构建产物、引导编译的原生 C++ 依赖前缀以及一次性测试配置档案均位于被 Git 忽略的 `.dev/` 与 `build/` 目录下，`third_party/nextcloud` 子模块始终保持整洁无修改。

## 要求

- **Go 1.27.5+**（见 `go.mod`）。MyGo 作为 Go `tool` 工具依赖声明在模块内，直接通过 `go tool mygo …` 调用，无需全局安装。
- **Git 子模块**：首次克隆后初始化上游 Nextcloud Desktop 检出树：
  ```bash
  git submodule update --init third_party/nextcloud
  ```
- **Windows 11（`ARM64` / `x64`）**：
  - 安装带有 C++ `ARM64` 与 `x64` 编译工具链及 Windows 11 SDK 的 Visual Studio 2026（或 Build Tools），并配备 CMake 与 Ninja。
  - 可选（运行上游完整 GUI 测试构建 `-Mode tests` 时）：将便携版 Inkscape 加入 `PATH`（供上游测试生成 SVG 资源）。
  - 可选（运行真实服务器集成层 `-Tier server` 时）：具备能够运行 Linux 容器的 WSL 容器运行时（`wslc`）或 Docker（供 `tools/test-server.ps1` 启动一次性测试服务器）。
- **macOS 14.4+（Apple Silicon `arm64`）**：
  - Xcode Command Line Tools（`xcode-select --install`）。
  - Homebrew 安装的 `cmake`、`ninja`、`pkgconf` 与 `sevenzip`（`brew install cmake ninja pkgconf sevenzip`）。

## 命令

### 1. Go、界面、本地化与文档门禁

日常迭代修改时，优先从覆盖当前改动的最小包级测试起步（例如 `GOWORK=off go test ./internal/gui`），并保持 Go 编译与测试缓存温热——避免常规性执行 `go clean -cache` 或全仓 `-count=1` 测试，临时文件统一使用 `t.TempDir()`。完成修改前，在仓库根目录运行完整的 Go、界面、本地化与文档验证门禁：

```bash
export GOWORK=off
gofmt -l cmd internal tools packaging
go mod tidy -diff
go mod verify
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs           # verifies doc/en-us and doc/zh-cn structural parity
python3 -B -m unittest discover -s .github/scripts -p 'test_*.py'
```

### 2. 原生依赖引导、引擎、SyncD 与打包（Windows）

`tools/bootstrap-deps.ps1` 按照 `build-lock.json` 精确锁定的版本与提交哈希下载并构建全部原生 C++ 依赖（`Qt 6.12.0`、`OpenSSL`、`SQLite`、`zlib`、`ECM`、`QtKeychain`、`KDSingleApplication`、`KArchive`、`libp11`、`pkgconf` 及组件许可证文本），安装至 `.dev/deps` 并输出 `.dev/deps/env-<arch>.json`：

```powershell
# 1. Bootstrap native dependencies (run ARM64 and x64 sequentially when building both)
./tools/bootstrap-deps.ps1 -Architecture ARM64

# 2. Build patched upstream Nextcloud Desktop libraries (applies patches/nextcloud/ to a clean clone in build/)
$envJson = Get-Content .dev/deps/env-arm64.json | ConvertFrom-Json
$env:PKG_CONFIG = $envJson.PkgConfig
./tools/build-upstream.ps1 -Architecture ARM64 -Mode engine `
    -QtPrefix $envJson.QtPrefix -QtHostPrefix $envJson.QtHostPrefix `
    -DependencyPrefix $envJson.DependencyPrefix

# 3. Build SyncD against the patched engine and execute all 25 CTest contract targets
./tools/build-syncd.ps1 -Architecture ARM64 `
    -QtPrefix $envJson.QtPrefix -QtHostPrefix $envJson.QtHostPrefix `
    -UpstreamBuild <build/ae-fingerprint>

# 4. Run the fast verification tier (Go checks + real Go <-> C++ Named Pipe + SyncD CTest)
./tools/test-all.ps1 -Tier fast -Architecture ARM64

# 5. Stage, architecture-verify, and smoke-test the per-user Windows installer
./tools/package.ps1 -Arch ARM64
go run ./tools/pkg check -arch ARM64 build/package/ARM64/Nextcloud-MyGo-*-ARM64
./tools/package-smoke.ps1 -Setup build/package/Nextcloud-MyGo-*-arm64-setup.exe
```

如需在 Windows 上运行上游 Nextcloud Desktop 自身的测试套件（`101` 个 CTest 目标），请在测试终端中设置 `$env:QT_QUICK_CONTROLS_STYLE = 'Universal'` 后执行 `-Mode tests`（确保上游离屏 QML 向导在多语种标签宽度下正常通过断言）。脚本默认自动排除会修改宿主机开机启动项的 `UtilityTest`，而上游 Cloud Files 测试则通过 `./tools/test-cfapi-upstream.ps1 -Build <build/at-fingerprint>` 独立运行并强制核查零残留。在开发机上执行任何上游 CTest（如 `SyncCfApiTest`、`RemoteWipeTest`）、Cloud Files 集成测试或安装器冒烟测试后，均应确认系统中未残留任何测试写入的 `HKCU` 开机启动项、文件资源管理器 `Desktop\NameSpace` / `CLSID` 导航项或 `Nextcloud-MyGo!` / 测试 Cloud Files 同步根。

### 3. 原生依赖引导、引擎、SyncD 与打包（macOS Apple Silicon）

```bash
./tools/bootstrap-deps-macos.sh --arch arm64
./tools/build-upstream-macos.sh --arch arm64 --mode engine
./tools/build-syncd-macos.sh --arch arm64
./tools/test-all-macos.sh
./tools/package-macos.sh --arch arm64
go run ./tools/pkg check -os darwin -arch ARM64 "build/package/macos-arm64/Nextcloud MyGo.app"
```

如需针对任意已编译的 `nextcloud-mygo-syncd` 直接运行 Go 真实套接字 / 命名管道联调测试：

```bash
SYNCD_TEST_EXE="$PWD/build/syncd-macos-arm64/nextcloud-mygo-syncd" go test ./internal/syncd ./internal/gui -count=1
```

## 测试分层

`tools/test-all.ps1`（Windows）与 `tools/test-all-macos.sh`（macOS）将自动化验证划分为清晰的测试层，所有包装脚本均将子进程置于关闭即销毁的 Job Object（`tools/test-job.ps1`）中，确保测试失败或中断后绝无残留的守护进程、中继或测试子进程：

| 测试层 / 脚本 | 时间预算 | 是否需要服务器 | 覆盖内容 |
|---|---|---|---|
| **快速层**（`test-all.ps1 -Tier fast`、`test-all-macos.sh`） | `2 min` | 否 | `gofmt`、`go vet`、Go 单元测试、真实 Go ↔ C++ 命名管道 / Unix 套接字联调套件（`internal/syncd`、`internal/gui`），以及全部 SyncD CTest 契约与随机化性质套件（Windows `25` 个目标，macOS `24` 个目标）。每次 CI 推送均自动运行。 |
| **服务器层**（`test-all.ps1 -Tier server`） | `10 min` | 一次性容器（`test-server.ps1`） | 自动拉起隔离的 Nextcloud Server（`-ServerVersion 35.0.4` 及上一主版本 `34.0.7`），仅在测试进程内信任临时根证书（绝不修改系统信任库、`hosts` 或系统代理），多通道并行执行活动传输故障转移（`network-active`）、写应答丢失对账（`network-uncertain`）、5 阶段 `switch-kill` 崩溃恢复、自动切换与安全隔离（`switching`）、文件与 journal 安全（`data-safety`、`file-safety`、`file-safety-bulk`）、112 MiB 分块续传（`network-chunked`）、`multi-account` 与 `switch-quota`、`slow-server`、`held-revocation`、模拟休眠 `sleep-resume` 以及整实例 `maintenance` 维护模式。 |
| **扩展与大文件服务器选项**（`-Extended`、`-Large`、`-SharedServer`） | 按需开启 | 一次性或共享测试服务器 | `-Extended` 增跑断路器风暴、子路径部署、远端根替换、超长特殊文件名、监听溢出与排除目录树用例；`-Large` 验证 >4 GiB 超大文件分块跨源续传（`network-large`）；`-SharedServer` 使用终端提供的 `NEXTCLOUD_TEST_*` 环境变量在公共 TLS 链下执行 4 通道 `tools/test-login.ps1 -SyncFolders -Reauthenticate`。 |
| **Windows 按需文件专项**（`tools/test-ondemand.ps1`） | `2.5 min` | 一次性容器 | 验证真实 Windows Cloud Files 占位文件按需下载、虚拟目录列举、可用性固定状态切换、完整文件目录原地转换、仅在线单文件与批量保护删除、稀疏文件、下载半途强杀重启、切换静止等待，并强制校验零 `Nextcloud-MyGo!` 同步根残留。（如需检验 `HKCU` 资源管理器导航条目，请在非 MSIX 打包的常规终端中执行。） |
| **加速浸泡测试**（`tools/test-soak.ps1 -Minutes 60`） | `60 min` | 一次性容器 | 以 24 倍定时器加速运行单个承载 2 账户 × 2 目录的 SyncD（1 小时等效模拟约 24 小时的轮询、探测、断网、抖动、分块上传、凭据轮换、守护进程重启及高频界面重连），逐周期核对双端 SHA-256 收敛并校验内存、句柄、TCP 连接与 SQLite 体积增长斜率上限。 |

## 运行界面

```bash
# Run against the deterministic sample-data Mock (safe offline UI preview; zero disk/network sync)
NEXTCLOUD_MYGO_MOCK=1 go run ./cmd/nextcloud-mygo

# Preview the four-step first-run setup tour against the Mock
NEXTCLOUD_MYGO_MOCK=1 NEXTCLOUD_MYGO_FRESH=1 go run ./cmd/nextcloud-mygo

# Launch against an isolated local SyncD profile (with paired nextcloud-mygo-syncd placed alongside the binary)
NEXTCLOUD_MYGO_PROFILE=dev go run ./cmd/nextcloud-mygo

# Render offscreen PNG screenshots of every screen across themes and languages
SCREENSHOT_DIR=build/shots go test ./internal/gui

# Regenerate typed localization accessors after editing locales/*.json
go tool mygo generate
```

## 测试原则

- **空载零落盘损耗**：`syncd_network_tests --idle` 对三个目录执行 180 次成功检查并同时触发健康探活与订阅读取，测量测试库完成检查点后的 SQLite 行变更数与 WAL 字节数；`SyncEngineTest idleJournalWrites` 测量十次完整发现并验证后续服务器变更仍能正常同步；临时服务器的 `data-safety` journal 用例与 Windows Cloud Files 套件则校验真实空载周期内 journal 的字节内容与修改时间保持不变。
- **不变量驱动覆盖**：优先编写表格驱动测试，严格守护产品不变量（`INV-01`–`INV-15`）、安全边界、IPC 协议模式与故障恢复状态机，并在测试注释中注明所覆盖的不变量或[验收矩阵](acceptance.md)用例编号。
- **确定性时钟与回归覆盖**：所有依赖时间的逻辑（串行调度、端点评分、防抖、断路器恢复、`Retry-After` 限流）均运行在可控注入时钟之上；每次修复缺陷必须同步补充回归测试。
- **真实边界与宿主机零污染**：不编写绑定具体界面文案措辞（由 `go tool mygo i18n check` 统一校验词表）或私有内部状态细节的脆弱测试；涉及 WebDAV、文件锁或分块上传语义的验收绝不用 HTTP 模拟桩替代真实 Nextcloud Server；每项测试在成功与失败路径下均须清理自身的临时目录、`HKCU` 注册表项与 Cloud Files 同步根。
