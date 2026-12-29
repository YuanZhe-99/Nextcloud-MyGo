# Continuous integration and releases

GitHub Actions workflows live in `.github/workflows/` and build, test, and package Nextcloud MyGo natively on **Windows x64**, **Windows ARM64**, and **macOS Apple Silicon (`arm64`)**.

| Workflow | Trigger | Purpose |
|---|---|---|
| `.github/workflows/ci.yml` | Push to `main`, PRs, manual | Classifies changes and runs `build.yml` on three native platforms for code changes. |
| `.github/workflows/build.yml` | Reusable workflow called by `ci.yml` and `release.yml` | Executes the Go & docs gate, bootstraps cached native C++/Qt dependencies, builds the patched Nextcloud Desktop engine and SyncD, runs the fast verification tier (and macOS ad-hoc bundle smoke tests), and — when `package: true` — produces installers, `.dmg` images, signed update archives, and license bundles. |
| `.github/workflows/release.yml` | Version tag or preview | Checks version parity, runs `build.yml` with `package: true` and verifies bilingual notes and distribution files. Only tag pushes can publish. |

## Runners

- **Windows (`windows-latest` x64 & `windows-11-arm` ARM64)**: Each architecture compiles and executes tests natively on its own hardware using Visual Studio 2026 C++ / CMake toolchains (`Visual Studio 18 2026`) — neither runner cross-compiles the other architecture's shipping binaries. On `windows-11-arm`, build-time Qt code generators (`moc`, `rcc`) run from the host Qt SDK while every shipped DLL and executable is verified pure native `ARM64` (`tools/pkg check`). On Windows Server runner images where the Cloud Files minifilter (`CldFlt`) is not active, `SyncDOnDemandContracts` logs diagnostic filter status and skips live registration cases via CTest exit code `77` ([on-demand.md](on-demand.md#verification)).
- **macOS (`macos-latest` Apple Silicon `arm64`)**: Installs build tools (`cmake`, `ninja`, `pkgconf`, `sevenzip`), bootstraps Qt `6.12.0`, vcpkg (`arm64-osx-dynamic`), and native libraries compiled strictly with `MACOSX_DEPLOYMENT_TARGET=14.4` while isolating CMake searches away from `/opt/homebrew` and `/usr/local` (and disabling KArchive's optional host codecs) so zero unrecorded host dylibs leak into the app bundle. Standard CI runs also build an ad-hoc signed `.dmg`, pass `tools/pkg check -os darwin -arch ARM64`, and execute paired Unix-socket and profile-permission recovery tests against the bundled `Nextcloud MyGo.app` with `QT_PLUGIN_PATH` unset.

The macOS bundle tests kill a disposable SyncD after pausing sync, check that its socket remains, and use the desktop client to restart it. CI requires the recovered service to preserve pause and to release the socket and profile on explicit shutdown. A separate test checks that an occupied lock blocks recovery.

## Steps of `build.yml`

On Windows, an isolated PowerShell job runs Go checks alongside dependency bootstrap. Download progress and localization statistics remain visible in the log. Each tool’s exit status determines whether the job succeeds. The native build requires both tasks to succeed. On macOS, the fast tier includes the static checks and runs the tests again with the real SyncD executable.

1. **Go, UI, i18n, and documentation gate**: `gofmt -l`, `go vet ./...`, `go test ./...`, `CGO_ENABLED=0 go test ./...`, `go tool mygo vet .`, `go tool mygo i18n check`, and `go run ./tools/checkdocs`.
2. **Native dependency bootstrap**: `tools/bootstrap-deps.ps1` (Windows) or `tools/bootstrap-deps-macos.sh` (macOS) into `.dev/deps`.
3. **Patched upstream engine build**: `tools/build-upstream.ps1 -Mode engine` or `tools/build-upstream-macos.sh --mode engine`, compiling `libsync`, `csync`, and (on Windows) `nextcloudsync_vfs_cfapi` from `third_party/nextcloud` + `patches/nextcloud/`.
4. **SyncD build & CTest contracts**: `tools/build-syncd.ps1` or `tools/build-syncd-macos.sh`.
5. **Fast verification tier**: `tools/test-all.ps1 -Tier fast` or `tools/test-all-macos.sh` (`2 min` budget covering real Go ↔ C++ Named Pipe / Unix socket suites and all CTest contracts).
6. **Packaging (when `package: true`)**: Runs `tools/package.ps1` / `tools/package-macos.sh`, verifies PE / Mach-O purity and dylib/DLL closure via `go run ./tools/pkg check`, generates optional Ed25519 signed update archives, and uploads installers and license bundles.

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

Pushing an annotated `vX.Y.Z` tag after pushing its release commit triggers `.github/workflows/release.yml`:

1. Check that the annotated tag matches the Go, JSON and CMake versions, both histories and a successful full CI run on the same commit.
2. **Native builds & signing**:
   - Imports `MACOS_CERT_P12` (`MACOS_CERT_PASSWORD`) into an ephemeral macOS runner keychain when configured (deleted in an `always()` cleanup step) to sign `Nextcloud MyGo.app` and the `.dmg` with a persistent Apple Development identity (without Apple notarization; Windows installers are not Authenticode-signed).
   - Passes `MYGO_UPDATER_PRIVATE_KEY` exclusively to the packaging step (`tools/pkg sign-update`) to emit Ed25519-signed update archives and `update-<goos>-<goarch>.json` manifests across all three targets ([packaging.md](packaging.md#signed-updates)).
3. Publish the Windows installers and Apple Silicon disk image using `.github/distribution.json`. Keep the signed update filenames, license archive and `SHA256SUMS` unchanged. Reject partial update sets.

### License bundle

`tools/licenses.ps1` (Windows) and `tools/licenses-macos.sh` (macOS) inspect the actual linked build trees and Go module graph to assemble:

- `LICENSE.txt` (`GPL-3.0`) and `THIRD_PARTY_NOTICES.md`.
- `SOURCE.txt` recording the exact Nextcloud-MyGo repository URL, tag, and commit, the `third_party/nextcloud` tag and commit, the ordered `patches/nextcloud/` patch list from `build-lock.json`, and every native C++ dependency version and commit.
- `licenses/Nextcloud-Desktop/` (`COPYING` and all file-level SPDX `LICENSES/`).
- `licenses/Qt/<module>/`, `OpenSSL/`, `SQLite/`, `zlib/`, `QtKeychain/`, `KArchive/`, and `libp11/` from the bootstrapped native prefix.
- `licenses/Go/` containing the Go toolchain license and every linked Go module's license file.

This bundle is embedded and SHA-256-verified inside every installer and `.app` bundle ([packaging.md](packaging.md#license-texts)) and published alongside release downloads in `Nextcloud-MyGo-X.Y.Z-licenses.zip`.

## CI and release verification

Dependabot checks GitHub Actions and Go modules weekly. For MyGo updates, preview the migration with `go tool mygo migrate-ui .` and test the affected UI behavior before merging.

`CI` runs on pull requests, pushes to `main` and manual dispatch. The `Result` job checks the expected jobs against the change classification. Ordinary documentation edits can omit platform jobs. An unknown base, a change to the version history or a manual check runs the full matrix. `GOWORK=off` isolates the module. CI runs `python3 -B -m unittest discover -s .github/scripts` and validates the workflow syntax with a checksum-pinned actionlint binary.

Run `Release` manually for a preview without production signing keys or publication. Pull requests that change delivery scripts also get a preview. Only a pushed annotated `vX.Y.Z` tag can publish. Push the commit first, let the full `main` CI pass, then push the tag. Preflight checks the exact commit, the version and both histories. Publication verifies the remote draft and the published files. A conflicting draft or a public release is never overwritten. The `release-preview` artifact contains the bilingual page.

`.github/distribution.json` lists the platform targets and the mapping from build outputs to manual downloads. Only the public names of standalone installers, disk images and portable ZIPs change during staging. Older releases keep their original names. The application continues to read the existing `update-<os>-<arch>.json` feed. Every signed update must have a matching target, URL, byte count and signature. The release publishes the platform download table, signing status, checksums and links to the tagged sources.

The default `MYGO_RELEASE_CHANNEL=stable` requires all three signed ZIP feeds. Explicitly select `prerelease` for a test tag without updater feeds and restore the default before the next stable tag. Missing credentials never demote a stable release automatically. The license bundle, `SOURCE.txt`, `SHA256SUMS` and the signed ZIP layout are preserved.

### Runner selection

Hosted runners are the default. `MYGO_MACOS_ARM64_RUNNER`, `MYGO_MACOS_X64_RUNNER` and `MYGO_LINUX_ARM64_RUNNER` select `github` or `self-hosted` for existing targets. `MYGO_MACOS_RELEASE_RUNNER` selects a separate signing Mac where applicable. Provide a read-only `MYGO_RUNNER_READ_TOKEN` for the repository runner inventory. Before dispatch, `MYGO_RUNNER_FALLBACK=github` chooses the matching hosted platform if no eligible runner is available. Set `stop` to fail instead. After dispatch, GitHub queues the selected job. Cancel and rerun it if the machine goes offline.

Use isolated ephemeral workers restricted to trusted workflows. Standard self-hosted labels must include OS, architecture and `mygo-native` for tests, `mygo-release` for signing or `mygo-apple-lab` for the isolated Linux ARM64 job. Labels alone cannot restrict access. Keep untrusted pull requests on hosted runners. Configure access controls before registering a worker.

Run **macOS under Linux** manually on `main` with `hosted-arm64` or `hosted-x64` for a single GitHub-hosted check, even when the lab is off. It builds Darwin ARM64 with `CGO_ENABLED=0`, links `./cmd/nextcloud-mygo` and verifies the Mach-O architecture with the [owngoal verifier](https://github.com/owngoal-dev/xcodebuild-linux-action-arm64/releases). Each run selects the highest published stable `vX.Y.Z`, including new major versions. Drafts, previews and toolchain releases are excluded. The job records the tag and commit in its summary. These runs use no Apple SDK, guest, signing keys or release uploads.

`configured` follows `MYGO_MACOS_UNDER_LINUX`. The default `off` disables this route. `manual` enables manual runs and `shadow` also runs on pushes to `main`. Only a separately authorized, disposable Linux ARM64 worker with `MYGO_APPLE_LAB_APPROVED=true` may run a guest. The default `adapter` driver calls `/opt/mygo-lab/bin/macos-under-linux` with `--source`, `--output` and `--commit`. For `MYGO_APPLE_LAB_DRIVER=idroid`, provision an isolated guest at `/opt/mygo-lab/guest/root` and the matching `/opt/mygo-lab/guest/build-ikernel/ikernel`. The launcher comes from the same checkout as the verifier. The probe checks it against the digest captured at checkout, locks the guest and requires `TestOlder` to pass. The operator must verify applicable Apple authorization before provisioning. Discard the worker after the job. Native macOS checks and release signing stay separate.
