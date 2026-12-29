# Continuous integration and releases

GitHub Actions workflows live in `.github/workflows/` and build, test, and package Nextcloud MyGo natively on **Windows x64**, **Windows ARM64**, and **macOS Apple Silicon (`arm64`)**, supplemented by delivery-contract verification and auxiliary Linux-hosted Darwin Go UI checks.

## Workflow overview and change classification

| Workflow | Trigger | Purpose |
|---|---|---|
| `.github/workflows/ci.yml` | Push to `main`, PRs, manual (`workflow_dispatch`) | Classifies changed paths, runs `.github/scripts` delivery contract tests and checksum-pinned `actionlint`, verifies documentation parity on doc-only edits, or invokes `build.yml` across all three native platforms on code/workflow changes. |
| `.github/workflows/build.yml` | Reusable workflow called by `ci.yml` and `release.yml` | Executes the Go & docs gate, bootstraps cached native C++/Qt dependencies, builds the patched Nextcloud Desktop engine and SyncD, runs the fast verification tier (plus macOS ad-hoc bundle recovery tests), and — when `package: true` — emits installers, `.dmg` images, signed update archives, and license bundles. |
| `.github/workflows/release.yml` | Annotated `v*` tag push, manual preview, or delivery-path PR | Verifies version parity and `main` CI status (`Preflight`), runs `build.yml` with `package: true`, renders non-publishing `release-preview` artifacts on manual/PR runs, and publishes verified GitHub Releases exclusively on pushed annotated `vX.Y.Z` tags. |
| `.github/workflows/macos-under-linux.yml` | Manual (`workflow_dispatch`) or `main` push (when configured) | Compiles `CGO_ENABLED=0` `GOOS=darwin GOARCH=arm64` Go packages and `./cmd/nextcloud-mygo` on Linux and verifies Mach-O headers via the latest stable `owngoal` verifier release (with optional disposable Linux ARM64 lab smoke execution). |

All workflows run with `GOWORK=off` to isolate the repository's `go.mod`. In `ci.yml`, the `Changes` job runs `python3 -B .github/scripts/ci.py changes`, executes `.github/scripts` unit tests (`python3 -B -m unittest discover -s .github/scripts -p 'test_*.py'`), and lints `.github/workflows/*.yml` with a SHA-256-verified `actionlint v1.7.12` binary:

- **Documentation-only fast path**: Ordinary Markdown edits outside `version-history.md` (`code == 'false'`) run `go run ./tools/checkdocs` directly on Ubuntu and skip native C++/Qt platform jobs.
- **Full native matrix**: Any code, build-script, packaging, localization, workflow, or `doc/*/version-history.md` change — as well as an unknown base commit or manual `workflow_dispatch` — triggers the full three-platform `build.yml` matrix.
- **Result gate**: The `Result` job (`python3 -B .github/scripts/ci.py result`) validates every expected upstream job against the change classification so skipped or canceled required jobs fail the workflow run.

`.github/dependabot.yml` checks GitHub Actions (minor and patch updates) and Go modules weekly. When reviewing a `MyGo` or `MyGo-UI` dependency update, preview framework migrations locally with `go tool mygo migrate-ui .` and verify affected UI views before merging.

## Runners, routing and Linux Darwin checks

### Native platform runners

- **Windows (`windows-latest` x64 & `windows-11-arm` ARM64)**: Each architecture compiles and executes tests natively on its own hardware using Visual Studio 2026 C++ / CMake toolchains (`Visual Studio 18 2026`) — neither runner cross-compiles or emulates the other architecture's shipping binaries. On `windows-11-arm`, build-time Qt code generators (`moc`, `rcc`) run from the host Qt SDK while every shipped executable and DLL is verified pure native `ARM64` (`tools/pkg check`). On Windows Server runner images where the Cloud Files minifilter (`CldFlt`) is not active, `SyncDOnDemandContracts` logs filter diagnostics and skips live registration cases via CTest exit code `77` ([on-demand.md](on-demand.md#verification)).
- **macOS (`macos-latest` Apple Silicon `arm64`)**: Installs build tools (`cmake`, `ninja`, `pkgconf`, `sevenzip`), bootstraps Qt `6.12.0`, vcpkg (`arm64-osx-dynamic`), and native libraries compiled strictly with `MACOSX_DEPLOYMENT_TARGET=14.4`, and isolates CMake searches away from `/opt/homebrew` and `/usr/local` (while disabling KArchive's optional host codecs) so zero unrecorded host dylibs leak into the bundle. Standard CI runs also package an ad-hoc signed `.dmg`, run `tools/pkg check -os darwin -arch ARM64`, and execute paired Unix-socket and profile-permission recovery tests directly against the bundled `Nextcloud MyGo.app` with `QT_PLUGIN_PATH` unset: one test pauses sync under a disposable profile, terminates SyncD so its socket remains stale on disk, relaunches via the desktop client, and verifies that pause state is preserved and both socket and profile lock are released on explicit shutdown; a companion test confirms that an actively held profile lock blocks daemon recovery.

### Runner routing and self-hosted workers

GitHub-hosted runners are the default across all workflows. Repository variables allow trusted `main` and tag runs to route existing jobs onto isolated self-hosted machines through `.github/scripts/ci.py`:

- **Target variables**: `MYGO_MACOS_ARM64_RUNNER` and `MYGO_LINUX_ARM64_RUNNER` (plus `MYGO_MACOS_X64_RUNNER` in the shared routing helper) select `github` or `self-hosted` for CI and lab targets, while `MYGO_MACOS_RELEASE_RUNNER` selects a dedicated signing Mac for `release.yml`.
- **Inventory probe & fallback**: Provide a read-only `MYGO_RUNNER_READ_TOKEN` secret so pre-dispatch routing can query online runner availability. When no matching self-hosted worker is idle before dispatch, `MYGO_RUNNER_FALLBACK=github` (default) falls back automatically to the matching GitHub-hosted runner, whereas `MYGO_RUNNER_FALLBACK=stop` fails fast. Once a job has been dispatched, GitHub queues it on the selected label set (cancel and rerun if a self-hosted machine goes offline after dispatch).
- **Worker isolation & role labels**: Self-hosted workers must be ephemeral, isolated, and restricted to trusted workflows via repository access controls before registration — labels alone are not an access boundary, and pull requests always stay on GitHub-hosted runners. Beyond OS, architecture, and `self-hosted`, each worker carries a single role label: `mygo-native` for native CI builds, `mygo-release` for release signing, or `mygo-apple-lab` for isolated Linux ARM64 lab checks.

### Auxiliary Linux-hosted Darwin checks

Native macOS runners remain mandatory for Apple SDK access, C++/Qt `SyncD` compilation, live Keychain / Unix-socket / FSEvents integration suites, Apple Development code signing, and `.app` / `.dmg` packaging. Alongside native macOS CI, `.github/workflows/macos-under-linux.yml` provides a fast, low-cost Linux check for the pure-Go (`CGO_ENABLED=0`, `purego`) Darwin ARM64 frontend:

- **One-off GitHub-hosted runs (`hosted-arm64` / `hosted-x64`)**: Manually dispatching **macOS under Linux** on `main` with `target=hosted-arm64` (`ubuntu-24.04-arm`) or `target=hosted-x64` (`ubuntu-24.04`) runs even when `MYGO_MACOS_UNDER_LINUX` is `off`. The job compiles all Go packages and links `./cmd/nextcloud-mygo` with `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0`, then verifies the Mach-O header and architecture slice using `.github/scripts/owngoal.py` ([owngoal-dev/xcodebuild-linux-action-arm64](https://github.com/owngoal-dev/xcodebuild-linux-action-arm64/releases)). Each run queries published releases and automatically selects the highest stable `vX.Y.Z` tag across major versions — excluding drafts, pre-releases/previews, and toolchain archives — and records the selected tag and resolved commit SHA in `$GITHUB_STEP_SUMMARY`. Hosted runs never use an Apple SDK, guest OS, signing keys, or release uploads.
- **Configured mode & optional authorized lab (`configured`)**: `target=configured` follows `MYGO_MACOS_UNDER_LINUX` (`off` by default; `manual` enables manual dispatch; `shadow` also runs alongside pushes to `main`). Guest execution runs only on a separately authorized, disposable self-hosted Linux ARM64 worker (`mygo-apple-lab`) with `MYGO_APPLE_LAB_APPROVED=true`. The default `adapter` driver invokes `/opt/mygo-lab/bin/macos-under-linux --source --output --commit`; setting `MYGO_APPLE_LAB_DRIVER=idroid` uses a pre-provisioned isolated guest at `/opt/mygo-lab/guest/root` with `/opt/mygo-lab/guest/build-ikernel/ikernel`, verifies the launcher from the same `owngoal` checkout against `launcher_sha256`, locks the guest exclusively, and requires a compiled Darwin `arm64` test binary (`./internal/version` `-test.run ^TestOlder$`) to pass. Operators must verify applicable Apple authorization before provisioning and discard the worker after each job.

## Steps of `build.yml`

On Windows, an isolated PowerShell step runs the Go, UI, localization, and documentation checks in parallel with native dependency bootstrap (`bootstrap-deps.ps1`), keeping dependency download progress and translation statistics visible in the build log while failing the job if either task exits non-zero. On macOS, `test-all-macos.sh` runs the static and unit checks first and then re-runs the real Unix-socket integration suites against the freshly compiled `SyncD` binary and packaged `.app` bundle.

1. **Go, UI, i18n, and documentation gate**: `gofmt -l`, `go vet ./...`, `go test ./...`, `CGO_ENABLED=0 go test ./...`, `go tool mygo vet .`, `go tool mygo i18n check`, and `go run ./tools/checkdocs`.
2. **Native dependency bootstrap**: `tools/bootstrap-deps.ps1` (Windows) or `tools/bootstrap-deps-macos.sh` (macOS) into `.dev/deps`.
3. **Patched upstream engine build**: `tools/build-upstream.ps1 -Mode engine` or `tools/build-upstream-macos.sh --mode engine`, compiling `libsync`, `csync`, and (on Windows) `nextcloudsync_vfs_cfapi` from `third_party/nextcloud` + `patches/nextcloud/`.
4. **SyncD build & CTest contracts**: `tools/build-syncd.ps1` or `tools/build-syncd-macos.sh`.
5. **Fast verification tier**: `tools/test-all.ps1 -Tier fast` or `tools/test-all-macos.sh` (`2 min` budget covering real Go ↔ C++ Named Pipe / Unix socket suites and all CTest contracts).
6. **Packaging (when `package: true`)**: Runs `tools/package.ps1` / `tools/package-macos.sh`, verifies PE / Mach-O purity and dylib/DLL closure via `go run ./tools/pkg check`, generates Ed25519-signed update archives when signing keys are present, and uploads package artifacts and license bundles.

Real-server integration suites (`tools/test-all.ps1 -Tier server`, `tools/test-ondemand.ps1`, `tools/test-soak.ps1`) require a Linux container runtime for the disposable Nextcloud Server (`tools/test-server.ps1`), which GitHub's hosted Windows runners do not provide; those tiers run locally before release ([development.md](development.md#test-tiers)).

## Dependency bootstrap

`tools/bootstrap-deps.ps1` and `tools/bootstrap-deps-macos.sh` assemble the complete native C++ prefix inside `<Prefix>` (default `.dev/deps`) at the exact versions, commits, and port revisions recorded in `build-lock.json` (`preparedDependencies`), writing `<Prefix>/env-<arch>.json` without modifying system directories or global `PATH`:

| Component | Bootstrap Source | Verification & Build Rules |
|---|---|---|
| **Qt 6.12.0** | Official `download.qt.io` online repositories | Downloads base + `qt5compat`, `qtwebsockets`, `qtsvg`, and `qtshadertools` archives; verifies SHA-1 digests; extracts unmodified SDK trees. |
| **OpenSSL, SQLite (`json1`), zlib** | `vcpkg` at the recorded commit and tool release | Builds classic-mode target triplets (`<arch>-windows`, `arm64-osx-dynamic`) and verifies exact installed port versions against `build-lock.json`. |
| **pkgconf (`pkg-config`)** | Pinned MSYS2 `pkgconf` archive (Windows) or Homebrew build tool (macOS) | SHA-512 verified on Windows so CMake resolves `libp11` deterministically even when `vcpkg` restores binary caches. |
| **ECM, QtKeychain, KDSingleApplication, KArchive** | Shallow clones of official release tags | Verifies tag commit SHA against `build-lock.json`; builds `Release` targets into `native/<arch>`. |
| **libp11 (`0.4.21`)** | Official release tag / tarball | Verifies commit SHA and links shared `libp11` against the bootstrapped `OpenSSL` prefix. |
| **Component license texts** | Upstream `LICENSES/`, `vcpkg` copyright files, and source tarballs | Staged under `native/<arch>/share/licenses` for `tools/licenses.ps1` / `tools/licenses-macos.sh`. |

Any version, commit, hash, or binary architecture mismatch fails the bootstrap immediately rather than falling back to unverified versions. Completed prefixes write `native/<arch>/bootstrap.json` stamps so subsequent runs skip unchanged native builds.

## Caches

CI saves three layered caches per target architecture immediately after each stage succeeds:

| Cache Key Prefix | Cached Contents | Invalidation Inputs |
|---|---|---|
| `qt-…` | Downloaded Qt SDK archives (`.dev/deps/downloads`) | Qt version and bootstrap script hash |
| `deps-…` | Compiled `native/<arch>` prefix, `vcpkg` installed tree, and `tools/` | Bootstrap script hash, compiler toolchain version, and `build-lock.json` `preparedDependencies` |
| `upstream-…` | Patched upstream source tree and compiled `libsync` engine output (excluding intermediate `.obj` / `.pdb` files) | `deps-…` key, `third_party/nextcloud` commit, recorded patch SHA-256 hashes, and `build-upstream` script hash |

## Release

`.github/workflows/release.yml` enforces a commit-first, verified annotated-tag release pipeline while also supporting non-publishing previews:

- **Non-publishing preview (`workflow_dispatch` & delivery PRs)**: Manual dispatch and pull requests modifying release workflows, `.github/scripts/**`, `.github/distribution.json`, `packaging/**`, or `tools/package*` run `Preflight` and `build.yml` (`package: true`) without production signing secrets, then run `Preview` (`python3 -B .github/scripts/release.py preview`) to validate every package asset and upload the rendered bilingual release page as the `release-preview` artifact. Only a pushed annotated `vX.Y.Z` tag can publish a GitHub Release.
- **Commit-first release sequence & `Preflight`**: Push the release commit to `main` first and wait for full `main` CI to succeed on that exact commit before creating and pushing the annotated `vX.Y.Z` tag. `Preflight` (`python3 -B .github/scripts/release.py preflight`) verifies that the tag is an annotated Git tag matching `internal/version/version.go`, `mygo.json`, `backend/CMakeLists.txt`, and the top entry of both `doc/en-us/version-history.md` and `doc/zh-cn/version-history.md`, and confirms a successful `CI` run on the tagged commit.
- **Native builds, code signing & release channels**:
  - On macOS tag builds, `MACOS_CERT_P12` (`MACOS_CERT_PASSWORD`) is imported into an ephemeral keychain (destroyed in an `always()` cleanup step) to sign `Nextcloud MyGo.app` and the `.dmg` with a persistent Apple Development identity (without Apple notarization; Windows installers are not Authenticode-signed).
  - `MYGO_UPDATER_PRIVATE_KEY` is passed exclusively to the packaging step (`tools/pkg sign-update`) to emit Ed25519-signed update archives and `update-<os>-<arch>.json` manifests across all three targets ([packaging.md](packaging.md#signed-updates)).
  - Default `MYGO_RELEASE_CHANNEL=stable` requires all three signed update feeds (`windows-amd64`, `windows-arm64`, `darwin-arm64`) with verified target metadata, download URL, byte count, and Ed25519 signature — missing credentials fail the release rather than silently demoting a stable tag. Set `MYGO_RELEASE_CHANNEL=prerelease` explicitly only for test tags intentionally built without updater feeds, and restore `stable` before the next production tag.
- **Asset mapping & non-destructive publication (`Publish and audit`)**: `.github/distribution.json` maps build outputs to normalized manual download filenames (`nextcloud-mygo-<version>-windows-amd64-setup.exe`, `nextcloud-mygo-<version>-windows-arm64-setup.exe`, and `nextcloud-mygo-<version>-darwin-arm64-installer.dmg`; historical releases keep their original asset names), while preserving `update-<os>-<arch>.json`, `Nextcloud-MyGo-<version>-*-update.zip`, `Nextcloud-MyGo-<version>-licenses.zip`, `SOURCE.txt`, and `SHA256SUMS` unchanged and rejecting partial update sets. `Publish and audit` stages via a draft release, never overwrites a conflicting draft or existing public release, and verifies every published file, bilingual download table, signing summary, SHA-256 checksum, and tagged source link.

### License bundle

`tools/licenses.ps1` (Windows) and `tools/licenses-macos.sh` (macOS) inspect the actual linked build trees and Go module graph to assemble:

- `LICENSE.txt` (`GPL-3.0`) and `THIRD_PARTY_NOTICES.md`.
- `SOURCE.txt` recording the exact Nextcloud-MyGo repository URL, tag, and commit, the `third_party/nextcloud` tag and commit, the ordered `patches/nextcloud/` patch list from `build-lock.json`, and every native C++ dependency version and commit.
- `licenses/Nextcloud-Desktop/` (`COPYING` and all file-level SPDX `LICENSES/`).
- `licenses/Qt/<module>/`, `OpenSSL/`, `SQLite/`, `zlib/`, `QtKeychain/`, `KArchive/`, and `libp11/` from the bootstrapped native prefix.
- `licenses/Go/` containing the Go toolchain license and every linked Go module's license file.

This bundle is embedded and SHA-256-verified inside every installer and `.app` bundle ([packaging.md](packaging.md#license-texts)) and published alongside release downloads in `Nextcloud-MyGo-<version>-licenses.zip`.
