# Development

Nextcloud MyGo builds natively on **Windows 11 (`ARM64` and `x64`)** and **macOS 14.4+ (`arm64`)**. All build trees, bootstrapped native dependencies, and disposable test profiles stay inside git-ignored `.dev/` and `build/` directories while `third_party/nextcloud` remains an unmodified Git submodule.

## Requirements

- **Go 1.27.5+** (`go.mod`). MyGo is declared as a Go `tool` dependency and invoked via `go tool mygo …` without a global install.
- **Git submodule**: Initialize the upstream Nextcloud Desktop checkout once:
  ```bash
  git submodule update --init third_party/nextcloud
  ```
- **Windows 11 (`ARM64` / `x64`)**:
  - Visual Studio 2026 (or Build Tools) with C++ `ARM64` and `x64` compilers and the Windows 11 SDK, plus CMake and Ninja.
  - Optional for upstream GUI test builds (`-Mode tests`): portable Inkscape on `PATH` (for upstream SVG test assets).
  - Optional for the real-server test tier (`-Tier server`): WSL container runtime (`wslc`) or Docker capable of running Linux containers (`tools/test-server.ps1`).
- **macOS 14.4+ (Apple Silicon `arm64`)**:
  - Xcode Command Line Tools (`xcode-select --install`).
  - Homebrew `cmake`, `ninja`, `pkgconf`, and `sevenzip` (`brew install cmake ninja pkgconf sevenzip`).

## Commands

### 1. Go, UI, Localization, and Documentation Gate

During iterative editing, start with the smallest package test covering your change (for example `GOWORK=off go test ./internal/gui`) and keep Go build and test caches warm — avoid routine `go clean -cache` or repo-wide `-count=1` test runs, and use `t.TempDir()` for temporary files. Before finishing a change, run the full Go, UI, localization, and documentation gate from the repository root:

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

### 2. Native Dependency Bootstrap, Engine, SyncD, and Packaging (Windows)

`tools/bootstrap-deps.ps1` downloads and compiles the exact native C++ dependency versions recorded in `build-lock.json` (`Qt 6.12.0`, `OpenSSL`, `SQLite`, `zlib`, `ECM`, `QtKeychain`, `KDSingleApplication`, `KArchive`, `libp11`, `pkgconf`, and license texts) into `.dev/deps` and writes `.dev/deps/env-<arch>.json`:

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

To run upstream Nextcloud Desktop's own test suite on Windows (`101` CTest targets), build `-Mode tests` with `$env:QT_QUICK_CONTROLS_STYLE = 'Universal'` (which satisfies upstream QML offscreen label-width checks across translations). `UtilityTest` is excluded automatically so tests never write host startup entries, and Windows Cloud Files upstream tests run in isolation via `./tools/test-cfapi-upstream.ps1 -Build <build/at-fingerprint>`. Whenever running upstream CTest (`SyncCfApiTest`, `RemoteWipeTest`), Cloud Files integration suites, or installer tests on a developer workstation, verify afterward that no `HKCU` startup values, Explorer `Desktop\NameSpace` / `CLSID` registrations, or `Nextcloud-MyGo!` / test Cloud Files sync roots remain registered.

### 3. Native Dependency Bootstrap, Engine, SyncD, and Packaging (macOS Apple Silicon)

```bash
./tools/bootstrap-deps-macos.sh --arch arm64
./tools/build-upstream-macos.sh --arch arm64 --mode engine
./tools/build-syncd-macos.sh --arch arm64
./tools/test-all-macos.sh
./tools/package-macos.sh --arch arm64
go run ./tools/pkg check -os darwin -arch ARM64 "build/package/macos-arm64/Nextcloud MyGo.app"
```

To run the Go real-socket / real-pipe integration tests directly against any built `nextcloud-mygo-syncd` binary:

```bash
SYNCD_TEST_EXE="$PWD/build/syncd-macos-arm64/nextcloud-mygo-syncd" go test ./internal/syncd ./internal/gui -count=1
```

## Test tiers

`tools/test-all.ps1` (Windows) and `tools/test-all-macos.sh` (macOS) organize automated verification into clear tiers, wrapping child processes inside kill-on-close Job Objects (`tools/test-job.ps1`) so no daemon, relay, or test process ever outlives an interrupted run:

| Tier / Script | Budget | Requires Server | Coverage |
|---|---|---|---|
| **Fast tier** (`test-all.ps1 -Tier fast`, `test-all-macos.sh`) | `2 min` | No | `gofmt`, `go vet`, Go unit tests, real Go ↔ C++ Named Pipe / Unix socket suites (`internal/syncd`, `internal/gui`), and all SyncD CTest contract & property suites (`25` on Windows, `24` on macOS). Runs on every CI push. |
| **Server tier** (`test-all.ps1 -Tier server`) | `10 min` | Disposable container (`test-server.ps1`) | Starts an isolated Nextcloud Server (`-ServerVersion 35.0.4` and previous major `34.0.7`) with a process-local TLS CA (never modifying OS trust stores, `hosts`, or proxy settings) and runs parallel isolated lanes covering active-transfer failover (`network-active`), lost write replies (`network-uncertain`), 5-stage `switch-kill` recovery, automatic switching & quarantine (`switching`), file & journal safety (`data-safety`, `file-safety`, `file-safety-bulk`), 112 MiB chunk resume (`network-chunked`), `multi-account` & `switch-quota`, `slow-server`, `held-revocation`, simulated `sleep-resume`, and instance-wide `maintenance`. |
| **Extended & large server options** (`-Extended`, `-Large`, `-SharedServer`) | Opt-in | Disposable or shared server | `-Extended` adds extra circuit, subpath, root-change, long-name, watcher-overflow, and excluded-tree cases; `-Large` exercises >4 GiB chunked-upload failover (`network-large`); `-SharedServer` runs 4-lane `tools/test-login.ps1 -SyncFolders -Reauthenticate` against user-supplied `NEXTCLOUD_TEST_*` credentials over public TLS. |
| **Windows On-demand suite** (`tools/test-ondemand.ps1`) | `2.5 min` | Disposable container | Exercises real Windows Cloud Files placeholder hydration, directory population, pin-state availability, full-file conversion, online-only single & bulk deletions, sparse files, mid-hydration kill/restart, switch quiescence, and zero leftover `Nextcloud-MyGo!` sync roots. (Run from a standard unpackaged terminal when inspecting `HKCU` Explorer navigation keys.) |
| **Accelerated soak** (`tools/test-soak.ps1 -Minutes 60`) | `60 min` | Disposable container | Runs one SyncD with 2 accounts × 2 folders at 24× timer acceleration (simulating ~24 hours of polls, probes, outages, flaps, chunked uploads, credential renewals, daemon restarts, and continuous UI reconnects) while verifying per-cycle SHA-256 convergence and memory/handle/TCP/SQLite slope limits. |

## Running the interface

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

## Testing principles

- **Zero idle storage churn**: `syncd_network_tests --idle` exercises 180 successful folder checks, probes, and subscribed reads across three folders while measuring SQLite row changes and WAL bytes after the fixture checkpoint; `SyncEngineTest idleJournalWrites` measures ten full discoveries and confirms that a subsequent server change still synchronizes; and both the disposable server's `data-safety` journal case and the Windows Cloud Files suite assert unchanged journal bytes and modification times across real idle cycles.
- **Invariant-driven coverage**: Write table-driven tests protecting product invariants (`INV-01`–`INV-15`), security boundaries, IPC schemas, and recovery state machines, naming the invariant or [acceptance matrix](acceptance.md) case each test covers.
- **Deterministic clocks & regression coverage**: Run all time-dependent logic (scheduling, endpoint scoring, debounce, circuit recovery, Retry-After throttling) on a controllable clock, and include a regression test for every bug fix.
- **Real boundaries without host pollution**: Do not write brittle tests asserting exact UI prose strings (`go tool mygo i18n check` validates catalogs) or unexported internal details, never substitute an HTTP mock for a real Nextcloud Server when verifying WebDAV, locking, or chunked-upload semantics, and ensure every test cleans up its own temporary directories, `HKCU` registry entries, and Cloud Files sync roots on both pass and fail paths.
