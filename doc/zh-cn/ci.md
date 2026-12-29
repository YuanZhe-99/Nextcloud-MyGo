# 持续集成与版本发布

GitHub Actions 工作流定义在 `.github/workflows/` 目录下，在 **Windows x64**、**Windows ARM64** 与 **macOS Apple Silicon（`arm64`）** 三类原生硬件运行器上自动执行构建、测试与打包发布，并配套交付契约单测与 Linux 宿主 Darwin Go 界面辅助检查。

## 工作流概览与变更分类

| 工作流 | 触发条件 | 用途说明 |
|---|---|---|
| `.github/workflows/ci.yml` | 推送至 `main`、拉取请求、手动（`workflow_dispatch`） | 分类变更路径，运行 `.github/scripts` 交付契约单测与摘要锁定的 `actionlint`；纯文档改动直接校验双语镜像结构，代码或工作流改动调用三平台原生 `build.yml`。 |
| `.github/workflows/build.yml` | 由 `ci.yml` 与 `release.yml` 复用的核心工作流 | 执行 Go 与文档门禁、引导并缓存原生 C++/Qt 依赖树、编译打补丁的 Nextcloud Desktop 引擎与 SyncD、运行快速验证层（含 macOS 临时签名实包恢复测试）；传入 `package: true` 时产出安装器、`.dmg` 映像、签名更新包与许可证包。 |
| `.github/workflows/release.yml` | 推送附注标签 `v*`、手动预览或交付路径拉取请求 | 核验版本一致性与 `main` CI 状态（`Preflight`），以 `package: true` 运行 `build.yml`；手动或 PR 运行生成不公开的 `release-preview` 预览产物，仅在推送附注标签 `vX.Y.Z` 时正式发布 GitHub Release。 |
| `.github/workflows/macos-under-linux.yml` | 手动（`workflow_dispatch`）或 `main` 推送（按配置开启） | 在 Linux 上以 `CGO_ENABLED=0` 交叉编译 `GOOS=darwin GOARCH=arm64` Go 包与 `./cmd/nextcloud-mygo`，并通过最新稳定版 `owngoal` 验证器核验 Mach-O 文件头（可选在授权一次性 Linux ARM64 实验节点执行冒烟测试）。 |

所有工作流均设置 `GOWORK=off` 以隔离当前仓库的 `go.mod`。在 `ci.yml` 中，`Changes` 任务依次运行 `python3 -B .github/scripts/ci.py changes`、执行 `.github/scripts` 单元测试（`python3 -B -m unittest discover -s .github/scripts -p 'test_*.py'`），并使用经 SHA-256 摘要校验的 `actionlint v1.7.12` 检查 `.github/workflows/*.yml` 语法：

- **纯文档快速通道**：不涉及 `version-history.md` 的普通 Markdown 文档修改（`code == 'false'`）直接在 Ubuntu 运行器上执行 `go run ./tools/checkdocs`，跳过耗时的原生 C++/Qt 平台矩阵。
- **全平台原生矩阵**：任何代码、构建脚本、打包逻辑、本地化词表、工作流文件或 `doc/*/version-history.md` 的修改，以及基准提交未知或手动触发 `workflow_dispatch` 时，均完整运行三平台 `build.yml` 矩阵。
- **汇总门禁（`Result`）**：`Result` 任务（`python3 -B .github/scripts/ci.py result`）按变更分类逐项核对所有应运行任务的结果，任何必跑任务被跳过或取消均直接判定失败。

`.github/dependabot.yml` 每周自动检查 GitHub Actions（次版本与补丁更新）和 Go 模块依赖。评估 `MyGo` 或 `MyGo-UI` 更新时，合并前应先在本地运行 `go tool mygo migrate-ui .` 预览迁移建议并实测受影响的界面行为。

## 运行器路由与 Linux Darwin 辅助检查

### 原生平台运行器

- **Windows（`windows-latest` x64 与 `windows-11-arm` ARM64）**：每种架构均在各自对应的原生硬件上使用 Visual Studio 2026 C++ / CMake 工具链（`Visual Studio 18 2026`）编译并运行测试，绝不交叉编译或通过仿真产出一个架构的发布包。在 `windows-11-arm` 上，仅构建期借用宿主 Qt SDK 的代码生成工具（`moc`、`rcc`），而最终分发包中的每一个可执行文件与 DLL 均经 `tools/pkg check` 验证为纯原生 `ARM64`。在未运行 Cloud Files 微过滤器（`CldFlt`）的 Windows Server 运行器镜像上，`SyncDOnDemandContracts` 会输出过滤器诊断状态并以 CTest 退出码 `77` 明确标记在线注册子用例为跳过（[on-demand.md](on-demand.md#验证)）。
- **macOS（`macos-latest` Apple Silicon `arm64`）**：自动补齐构建工具（`cmake`、`ninja`、`pkgconf`、`sevenzip`），严格指定 `MACOSX_DEPLOYMENT_TARGET=14.4` 引导编译 Qt `6.12.0`、vcpkg（`arm64-osx-dynamic`）与各原生库，同时显式屏蔽 `/opt/homebrew` 与 `/usr/local` 搜索路径并关闭 KArchive 的宿主机可选编解码器，彻底杜绝未记录的宿主机动态库混入应用包。常规 CI 运行也会构建临时签名的 `.dmg`、通过 `tools/pkg check -os darwin -arch ARM64` 检查，并在清空 `QT_PLUGIN_PATH` 的纯净环境下直接针对打包好的 `Nextcloud MyGo.app` 执行配对 Unix 套接字与配置目录权限恢复测试：其中一项测试在独立临时配置下暂停同步后强行终止 SyncD，确认残留套接字仍在磁盘上，再由桌面客户端重新拉起服务，验证恢复后仍保持暂停且显式停止后套接字与配置锁均被干净释放；配套测试则验证配置锁被占用时不会误启动新服务实例。

### 运行器路由与自建节点

所有工作流默认使用 GitHub 托管运行器。在受信任的 `main` 分支与标签运行中，可通过仓库变量配合 `.github/scripts/ci.py` 将既有任务路由至隔离的自建运行器：

- **目标路由变量**：`MYGO_MACOS_ARM64_RUNNER` 与 `MYGO_LINUX_ARM64_RUNNER`（以及共享路由脚本支持的 `MYGO_MACOS_X64_RUNNER`）可为 CI 与实验任务选择 `github` 或 `self-hosted`；`MYGO_MACOS_RELEASE_RUNNER` 则为 `release.yml` 单独指定签名用 Mac。
- **在线清单探测与回退策略**：配置只读的 `MYGO_RUNNER_READ_TOKEN` 密钥后，派发前路由脚本可查询当前空闲的自建运行器清单。若派发前无符合条件的空闲自建节点，默认的 `MYGO_RUNNER_FALLBACK=github` 会自动回退至同平台 GitHub 托管运行器；设为 `MYGO_RUNNER_FALLBACK=stop` 则立即报错停止。任务一旦派发即由 GitHub 按标签排队，若自建机在排队中途离线需手动取消并重跑。
- **节点隔离与单一职责标签**：自建运行器必须采用隔离的一次性环境，并在注册前配置仓库访问控制以仅向受信任的工作流开放——标签本身不构成权限边界，外部拉取请求始终留在 GitHub 托管运行器上执行。除操作系统、架构与 `self-hosted` 标签外，每台节点按单一职责携带角色标签：常规原生测试使用 `mygo-native`，发布签名使用 `mygo-release`，隔离的 Linux ARM64 实验任务使用 `mygo-apple-lab`。

### Linux 宿主 Darwin 辅助检查

Apple SDK 头文件与框架、C++/Qt `SyncD` 原生编译、真实钥匙串 / Unix 套接字 / FSEvents 联调测试、Apple Development 代码签名以及 `.app` / `.dmg` 打包始终必须在原生 macOS 运行器上完成。在此基础上，`.github/workflows/macos-under-linux.yml` 为纯 Go（`CGO_ENABLED=0`、`purego`）编写的 Darwin ARM64 图形前端提供低成本、免 Apple SDK 的 Linux 辅助检查：

- **单次 GitHub 托管运行（`hosted-arm64` / `hosted-x64`）**：在 `main` 分支手动触发 **macOS under Linux** 并选择 `target=hosted-arm64`（`ubuntu-24.04-arm`）或 `target=hosted-x64`（`ubuntu-24.04`）时，即使 `MYGO_MACOS_UNDER_LINUX` 处于关闭状态也会执行单次托管检查。该任务以 `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0` 编译全部 Go 包并链接 `./cmd/nextcloud-mygo`，随后运行 `.github/scripts/owngoal.py` 调用 [owngoal-dev/xcodebuild-linux-action-arm64](https://github.com/owngoal-dev/xcodebuild-linux-action-arm64/releases) 核验产出二进制文件的 Mach-O 结构与架构切片。每次运行都会自动查询已发布版本并选取跨大版本中最高的 `vX.Y.Z` 正式稳定版（自动排除草稿、预发布/预览版及工具链归档），同时将所选标签与解析后的提交 SHA 记录至 `$GITHUB_STEP_SUMMARY`。托管运行全程不使用 Apple SDK、客体系统、签名密钥或发布上传权限。
- **按配置运行与可选授权实验节点（`configured`）**：`target=configured` 遵循 `MYGO_MACOS_UNDER_LINUX` 变量（默认 `off` 关闭；`manual` 允许手动触发；`shadow` 还会随 `main` 分支推送并行运行）。仅当另行授权的独立一次性 Linux ARM64 自建节点（`mygo-apple-lab`）显式设置 `MYGO_APPLE_LAB_APPROVED=true` 时才会启动客体测试：默认的 `adapter` 驱动向 `/opt/mygo-lab/bin/macos-under-linux` 传入 `--source`、`--output` 与 `--commit`；设为 `MYGO_APPLE_LAB_DRIVER=idroid` 时，使用预置的隔离客体 `/opt/mygo-lab/guest/root` 与配套 `/opt/mygo-lab/guest/build-ikernel/ikernel`，按同次检出记录的 `launcher_sha256` 摘要校验启动器、独占锁定客体，并要求交叉编译的 Darwin `arm64` 测试二进制（`./internal/version` `-test.run ^TestOlder$`）实际运行通过。运维人员在部署前须核实适用的 Apple 授权并在单次任务结束后销毁节点；该辅助路径绝不替代原生 macOS 门禁与发布签名。

## `build.yml` 执行步骤

在 Windows 上，独立 PowerShell 步骤会与原生依赖引导（`bootstrap-deps.ps1`）并行执行 Go、界面、本地化与文档门禁，在构建日志中完整保留依赖下载进度与翻译统计，任一步骤退出码非零即判定任务失败。在 macOS 上，`test-all-macos.sh` 先执行静态与单元测试，随后结合刚编译完成的真实 `SyncD` 可执行文件及打包后的 `.app` 应用包再次运行 Unix 套接字联调测试。

1. **Go、界面、本地化与文档门禁**：依次运行 `gofmt -l`、`go vet ./...`、`go test ./...`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`、`go tool mygo i18n check` 与 `go run ./tools/checkdocs`。
2. **原生依赖引导**：执行 `tools/bootstrap-deps.ps1`（Windows）或 `tools/bootstrap-deps-macos.sh`（macOS），将依赖安装至 `.dev/deps`。
3. **打补丁上游引擎构建**：执行 `tools/build-upstream.ps1 -Mode engine` 或 `tools/build-upstream-macos.sh --mode engine`，基于 `third_party/nextcloud` 与 `patches/nextcloud/` 编译 `libsync`、`csync` 及（Windows 上的）`nextcloudsync_vfs_cfapi`。
4. **SyncD 编译与 CTest 契约测试**：执行 `tools/build-syncd.ps1` 或 `tools/build-syncd-macos.sh`。
5. **快速验证层**：执行 `tools/test-all.ps1 -Tier fast` 或 `tools/test-all-macos.sh`（2 分钟时间预算内完成真实 Go ↔ C++ 命名管道 / Unix 套接字套件及全量 CTest 契约测试）。
6. **安装包构建与校验（`package: true` 时）**：执行 `tools/package.ps1` / `tools/package-macos.sh`，通过 `go run ./tools/pkg check` 检查 PE / Mach-O 架构纯度与动态库闭包，在注入签名私钥时生成 Ed25519 签名自更新包，并上传安装包与许可证包制品。

需要一次性 Nextcloud Server 容器（`tools/test-server.ps1`）的真实服务器测试层（`tools/test-all.ps1 -Tier server`、`tools/test-ondemand.ps1`、`tools/test-soak.ps1`）依赖 Linux 容器运行时；由于 GitHub 托管的 Windows 运行器不支持运行 Linux 容器，该层作为发布前的本地必测门禁执行（[development.md](development.md#测试分层)）。

## 依赖引导

`tools/bootstrap-deps.ps1` 与 `tools/bootstrap-deps-macos.sh` 严格按照 `build-lock.json`（`preparedDependencies`）记录的版本、提交哈希与端口修订号在 `<Prefix>`（默认 `.dev/deps`）内组装完整的原生 C++ 依赖前缀，生成 `<Prefix>/env-<arch>.json`，全程不触碰系统全局目录或系统 `PATH`：

| 组件 | 引导来源 | 校验与构建规则 |
|---|---|---|
| **Qt 6.12.0** | 官方 `download.qt.io` 在线软件源 | 下载基础包及 `qt5compat`、`qtwebsockets`、`qtsvg`、`qtshadertools` 归档，逐一校验 SHA-1 摘要后原样解压。 |
| **OpenSSL、SQLite（`json1`）、zlib** | 锁定提交与工具版本的 `vcpkg` | 按目标 triplet（`<arch>-windows`、`arm64-osx-dynamic`）执行经典模式编译，并核对实际安装版本与 `build-lock.json` 完全一致。 |
| **pkgconf（`pkg-config`）** | 锁定的 MSYS2 `pkgconf` 归档（Windows）或 Homebrew 构建工具（macOS） | Windows 下校验 SHA-512 并独立解包，确保即使命中 `vcpkg` 二进制缓存也能确定性解析 `libp11`。 |
| **ECM、QtKeychain、KDSingleApplication、KArchive** | 官方发布标签浅克隆 | 校验标签解析出的提交 SHA 与 `build-lock.json` 完全一致后，以 `Release` 模式编译安装至 `native/<arch>`。 |
| **libp11（`0.4.21`）** | 官方发布标签 / 源码归档 | 校验提交 SHA，并链接刚引导完成的 `OpenSSL` 前缀构建动态库。 |
| **各组件许可证正文** | 上游 `LICENSES/`、`vcpkg` 版权文件及各源码包许可证 | 统一收集至 `native/<arch>/share/licenses`，供 `tools/licenses.ps1` 与 `tools/licenses-macos.sh` 打包检验。 |

任何版本号、提交哈希、校验和或二进制目标架构不匹配均会立即中止构建，绝不静默回退至未验证的其他版本。构建完成后写入 `native/<arch>/bootstrap.json` 指纹印章，配置未变时后续运行可直接跳过重复编译。

## 缓存

CI 按目标架构分层保存三组缓存，每完成一个阶段即刻保存，避免后续步骤偶发失败时浪费已完成的编译成果：

| 缓存键前缀 | 缓存内容 | 触发失效的输入因子 |
|---|---|---|
| `qt-…` | 已下载的 Qt SDK 压缩归档（`.dev/deps/downloads`） | Qt 版本号与依赖引导脚本哈希 |
| `deps-…` | 编译完成的 `native/<arch>` 前缀、`vcpkg` 安装树与 `tools/` | 依赖引导脚本哈希、编译器版本与 `build-lock.json` 中的 `preparedDependencies` |
| `upstream-…` | 打好补丁的上游源码树及编译完成的 `libsync` 引擎产物（剔除 `.obj` / `.pdb` 中间文件） | `deps-…` 缓存键、`third_party/nextcloud` 子模块提交、已记录补丁 SHA-256 哈希与 `build-upstream` 脚本哈希 |

## 发布

`.github/workflows/release.yml` 采用“先提交过 CI、后推附注标签”的受控发布流水线，同时支持无副作用的发布预览：

- **非公开预览（`workflow_dispatch` 与交付路径 PR）**：手动触发或修改发布工作流、`.github/scripts/**`、`.github/distribution.json`、`packaging/**`、`tools/package*` 的拉取请求会在不注入正式签名密钥的前提下运行 `Preflight` 与 `build.yml`（`package: true`），随后由 `Preview`（`python3 -B .github/scripts/release.py preview`）校验全部安装包制品并将渲染好的双语发布页上传为 `release-preview` 构建产物，绝不公开发布。唯有推送附注标签 `vX.Y.Z` 才能触发正式发布。
- **先提交后打标签与发布预检（`Preflight`）**：发布时必须先将版本提交推送至 `main` 并等待该提交上的完整 `main` CI 通过，随后再基于该提交创建并推送附注标签 `vX.Y.Z`。`Preflight`（`python3 -B .github/scripts/release.py preflight`）会核验该标签为 Git 附注标签，确认标签版本与 `internal/version/version.go`、`mygo.json`、`backend/CMakeLists.txt` 及 `doc/en-us/version-history.md`、`doc/zh-cn/version-history.md` 顶部条目完全一致，并验证同一提交已通过 `CI` 工作流。
- **全平台原生构建、代码签名与发布通道**：
  - 在 macOS 标签构建中，将 `MACOS_CERT_P12`（`MACOS_CERT_PASSWORD`）导入一次性临时钥匙串（在 `always()` 清理步骤中强制销毁），使用持久化的 Apple Development 证书对 `Nextcloud MyGo.app` 与 `.dmg` 签名（未提交 Apple 公证；Windows 安装器无 Authenticode 签名）。
  - 仅向打包步骤传入 `MYGO_UPDATER_PRIVATE_KEY`（`tools/pkg sign-update`），为全部三个平台目标生成 Ed25519 签名更新归档与 `update-<os>-<arch>.json` 清单（[packaging.md](packaging.md#签名更新)）。
  - 默认 `MYGO_RELEASE_CHANNEL=stable` 要求三个目标（`windows-amd64`、`windows-arm64`、`darwin-arm64`）的签名更新源齐全且目标平台、下载地址、字节数与 Ed25519 签名全部校验通过——缺少签名凭据会直接中止发布，绝不会把正式版静默降级为预发布版。仅无更新源的测试标签可显式将 `MYGO_RELEASE_CHANNEL` 设为 `prerelease`，并在下次正式发布前恢复为 `stable`。
- **制品命名映射与非破坏性发布审计（`Publish and audit`）**：`.github/distribution.json` 将构建产物映射为规范化的手动下载文件名（`nextcloud-mygo-<version>-windows-amd64-setup.exe`、`nextcloud-mygo-<version>-windows-arm64-setup.exe` 与 `nextcloud-mygo-<version>-darwin-arm64-installer.dmg`；历史版本保留原有文件名），同时保持 `update-<os>-<arch>.json`、`Nextcloud-MyGo-<version>-*-update.zip`、`Nextcloud-MyGo-<version>-licenses.zip`、`SOURCE.txt` 与 `SHA256SUMS` 原名不变并拒绝不完整的更新集合。`Publish and audit` 先通过远端草稿暂存校验，绝不覆盖存在冲突的草稿或已公开版本，并在公开后逐项核验已发布文件、双语平台下载表、签名状态说明、SHA-256 校验和及对应标签的源码链接。

### 许可证包

`tools/licenses.ps1`（Windows）与 `tools/licenses-macos.sh`（macOS）直接从当次构建实际链接的依赖前缀与 Go 模块图收集并生成：

- `LICENSE.txt`（`GPL-3.0`）与 `THIRD_PARTY_NOTICES.md`。
- `SOURCE.txt`：写明 Nextcloud-MyGo 仓库地址、标签与提交哈希、`third_party/nextcloud` 子模块标签与提交哈希、按 `build-lock.json` 顺序排列的 `patches/nextcloud/` 补丁说明，以及所有原生 C++ 依赖的版本与提交哈希。
- `licenses/Nextcloud-Desktop/`（含 `COPYING` 与上游文件级 SPDX `LICENSES/`）。
- `licenses/Qt/<模块>/`、`OpenSSL/`、`SQLite/`、`zlib/`、`QtKeychain/`、`KArchive/` 与 `libp11/`。
- `licenses/Go/`（含 Go 工具链许可证及所有实际链接的 Go 模块许可证文件）。

该许可证包同时内嵌在每一个安装器与 `.app` 应用包内接受清单 SHA-256 校验（[packaging.md](packaging.md#许可证文本)），并随 GitHub Release 独立提供 `Nextcloud-MyGo-<version>-licenses.zip` 下载。
