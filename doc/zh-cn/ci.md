# 持续集成与版本发布

GitHub Actions 工作流定义在 `.github/workflows/` 目录下，在 **Windows x64**、**Windows ARM64** 与 **macOS Apple Silicon（`arm64`）** 三类原生硬件运行器上自动执行构建、测试与打包发布。

| 工作流 | 触发条件 | 用途说明 |
|---|---|---|
| `.github/workflows/ci.yml` | 任意分支推送、拉取请求、手动触发 | 调用 `build.yml` 在全部三类原生硬件运行器上执行合并前质量验证。 |
| `.github/workflows/build.yml` | 由 `ci.yml` 与 `release.yml` 复用的核心工作流 | 执行 Go 与文档门禁、引导并缓存原生 C++/Qt 依赖树、编译打补丁的 Nextcloud Desktop 引擎与 SyncD、运行快速验证层（含 macOS 临时签名实包测试）；当传入 `package: true` 时额外产出安装程序、`.dmg` 映像、签名更新包与许可证包。 |
| `.github/workflows/release.yml` | 推送 `v*` 版本标签 | 校验标签、Go、`mygo.json` 与 `backend/CMakeLists.txt` 版本号完全一致，以 `package: true` 调用 `build.yml`，从 `doc/en-us/version-history.md` 提取当次更新说明，计算 `SHA256SUMS` 并正式发布 GitHub Release。 |

## 运行器

- **Windows（`windows-latest` x64 与 `windows-11-arm` ARM64）**：每种架构均在各自对应的原生硬件上使用 Visual Studio 2026 C++ / CMake 工具链（`Visual Studio 18 2026`）编译并运行测试，绝不交叉编译或通过仿真产出一个架构的发布包。在 `windows-11-arm` 上，仅构建期借用宿主 Qt SDK 的代码生成工具（`moc`、`rcc`），而最终分发包中的每一个可执行文件与 DLL 均经 `tools/pkg check` 验证为纯原生 `ARM64`。在未运行 Cloud Files 微过滤器（`CldFlt`）的 Windows Server 运行器镜像上，`SyncDOnDemandContracts` 会打印过滤器诊断信息并以 CTest 退出码 `77` 明确标记在线注册子用例为跳过（[on-demand.md](on-demand.md#验证)）。
- **macOS（`macos-latest` Apple Silicon `arm64`）**：自动补齐构建工具（`cmake`、`ninja`、`pkgconf`、`sevenzip`），严格指定 `MACOSX_DEPLOYMENT_TARGET=14.4` 引导编译 Qt `6.12.0`、vcpkg（`arm64-osx-dynamic`）与各原生库，同时显式屏蔽 `/opt/homebrew` 与 `/usr/local` 搜索路径并关闭 KArchive 的宿主机可选编解码器，彻底杜绝未记录的宿主机 Homebrew 动态库混入应用包。常规 CI 运行也会构建一份临时签名的 `.dmg`，通过 `tools/pkg check -os darwin -arch ARM64` 检查，并在清空 `QT_PLUGIN_PATH` 的纯净环境下直接启动打包好的 `Nextcloud MyGo.app` 完成配对 Unix 套接字与配置目录权限恢复测试。

macOS 应用包测试在暂停同步后强制结束独立测试配置下的 SyncD，确认套接字残留，再由桌面客户端重新启动服务。CI 要求恢复后仍保持暂停，明确停止后释放套接字和配置档案锁。另一项测试确认锁被占用时不会启动新服务。

## `build.yml` 执行步骤

1. **Go、界面、本地化与文档门禁**：依次运行 `gofmt -l`、`go vet ./...`、`go test ./...`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`、`go tool mygo i18n check` 与 `go run ./tools/checkdocs`。
2. **原生依赖引导**：执行 `tools/bootstrap-deps.ps1`（Windows）或 `tools/bootstrap-deps-macos.sh`（macOS），将依赖安装至 `.dev/deps`。
3. **打补丁上游引擎构建**：执行 `tools/build-upstream.ps1 -Mode engine` 或 `tools/build-upstream-macos.sh --mode engine`，基于 `third_party/nextcloud` 与 `patches/nextcloud/` 编译 `libsync`、`csync` 及（Windows 上的）`nextcloudsync_vfs_cfapi`。
4. **SyncD 编译与 CTest 契约测试**：执行 `tools/build-syncd.ps1` 或 `tools/build-syncd-macos.sh`。
5. **快速验证层**：执行 `tools/test-all.ps1 -Tier fast` 或 `tools/test-all-macos.sh`（2 分钟时间预算内完成真实 Go ↔ C++ 命名管道 / Unix 套接字套件及全量 CTest 契约测试）。
6. **安装包构建与校验（`package: true` 时）**：执行 `tools/package.ps1` / `tools/package-macos.sh`，通过 `go run ./tools/pkg check` 检查 PE / Mach-O 架构纯度与动态库闭包，在配置私钥时生成 Ed25519 签名自更新包，并上传安装包与许可证包制品。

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

在推送发布提交之后推送带注释的 `vX.Y.Z` 标签，即可触发 `.github/workflows/release.yml`：

1. **版本一致性与更新日志提取**：核实 `vX.Y.Z` 与 `internal/version/version.go`、`mygo.json` 及 `backend/CMakeLists.txt` 中的版本号完全相等，并从 `doc/en-us/version-history.md` 提取对应的 `## X.Y.Z` 章节。
2. **全平台原生构建与签名**：
   - 在 macOS 运行器上将 `MACOS_CERT_P12`（`MACOS_CERT_PASSWORD`）导入一次性临时钥匙串（在 `always()` 清理步骤中强制销毁），使用持久化的 Apple Development 证书对 `Nextcloud MyGo.app` 与 `.dmg` 签名（未经过 Apple 公证；Windows 安装器无 Authenticode 签名）。
   - 仅向打包步骤传入 `MYGO_UPDATER_PRIVATE_KEY`（`tools/pkg sign-update`），为全部三个平台目标生成 Ed25519 签名更新归档与 `update-<goos>-<goarch>.json` 清单（[packaging.md](packaging.md#签名更新)）。
3. **发布制品上传**：发布 `Nextcloud-MyGo-X.Y.Z-arm64-setup.exe`、`Nextcloud-MyGo-X.Y.Z-x64-setup.exe`、`Nextcloud-MyGo-X.Y.Z-macos-arm64.dmg`、`Nextcloud-MyGo-X.Y.Z-licenses.zip`、三个目标成套的签名更新文件（若不完整则直接令流水线失败）以及覆盖全部产物的 `SHA256SUMS`。附带签名更新源的发布标记为 **Latest** 正式版，无更新密钥的构建标记为 **Pre-release** 预发布版。

### 许可证包

`tools/licenses.ps1`（Windows）与 `tools/licenses-macos.sh`（macOS）直接从当次构建实际链接的依赖前缀与 Go 模块图收集并生成：

- `LICENSE.txt`（`GPL-3.0`）与 `THIRD_PARTY_NOTICES.md`。
- `SOURCE.txt`：写明 Nextcloud-MyGo 仓库地址、标签与提交哈希、`third_party/nextcloud` 子模块标签与提交哈希、按 `build-lock.json` 顺序排列的 `patches/nextcloud/` 补丁说明，以及所有原生 C++ 依赖的版本与提交哈希。
- `licenses/Nextcloud-Desktop/`（含 `COPYING` 与上游文件级 SPDX `LICENSES/`）。
- `licenses/Qt/<模块>/`、`OpenSSL/`、`SQLite/`、`zlib/`、`QtKeychain/`、`KArchive/` 与 `libp11/`。
- `licenses/Go/`（含 Go 工具链许可证及所有实际链接的 Go 模块许可证文件）。

该许可证包同时内嵌在每一个安装器与 `.app` 应用包内接受清单 SHA-256 校验（[packaging.md](packaging.md#许可证文本)），并随 GitHub Release 独立提供 `Nextcloud-MyGo-X.Y.Z-licenses.zip` 下载。
