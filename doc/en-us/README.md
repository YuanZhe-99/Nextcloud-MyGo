# Nextcloud MyGo Documentation

Nextcloud MyGo is a network-aware native desktop client for [Nextcloud](https://nextcloud.com) file synchronization on **Windows 11 (x64 and ARM64)** and **macOS 14.4+ (Apple Silicon)**, built with a Go + [MyGo](https://github.com/egoist/mygo) interface and **SyncD**, a per-user C++/Qt background daemon linking the upstream [Nextcloud Desktop](https://github.com/nextcloud/desktop) sync engine.

`doc/en-us/` is the authoritative English specification and `doc/zh-cn/` is its complete Simplified Chinese mirror.

## Guides and Reference

| Document | Audience | Covers |
|---|---|---|
| [user-guide.md](user-guide.md) | Users | Installation, first-run setup, folder modes & availability, multi-address network switching, bulk deletion reviews & conflicts, tray/menu bar, CLI & installer flags, local data & uninstallation, troubleshooting |
| [platform-notes.md](platform-notes.md) | Users & Developers | OS-specific implementation details for Windows 11 (x64 & ARM64) and macOS 14.4+ (Apple Silicon), verification coverage, known limitations |
| [architecture.md](architecture.md) | Developers | Two-process topology, storage boundaries, endpoint epochs & quiescent switching lifecycle, cross-cutting security and data-integrity invariants (`INV-01`–`INV-15`) |
| [functions/INDEX.md](functions/INDEX.md) | Developers | One-row-per-package and per-module directory of responsibilities and primary entry declarations |
| [gui.md](gui.md) | Developers | Desktop UI architecture: main-thread regions & signals, service connection states, frameless shell, sidebar & top tabs, setup tour, Settings, tray flyout & status badges, updates, view tests |
| [ipc.md](ipc.md) | Developers | SyncD JSON-RPC 2.0 protocol (`1.13`), Win32 Named Pipe & macOS Unix socket authentication, session bootstrap, live progress streaming, idempotent mutations, snapshot & activity schemas |
| [accounts.md](accounts.md) | Developers | Account lifecycle, Login Flow v2 browser boundary, Windows Credential Manager & macOS Keychain storage, crash-safe reauthentication, multi-account isolation & removal, held revocations |
| [engine.md](engine.md) | Developers | In-process `libsync` adapter, endpoint policy & switching state machine, cross-origin transfer recovery, file-safety guards, serial scheduler, recursive file watcher, local root leases |
| [on-demand.md](on-demand.md) | Users & Developers | Windows Cloud Files (`CFAPI`) integration: sync-root registration, hydration at the switch boundary, full-file folder conversion, availability pin states, sparse files, File Explorer navigation, removal |
| [url-usage-audit.md](url-usage-audit.md) | Developers | Upstream HTTP/WebDAV request surfaces, credential-injection and redirect gates, and cross-origin journal resume admission rules |
| [upstream.md](upstream.md) | Developers | Verified upstream contracts and quirks across Nextcloud Desktop, Nextcloud Server APIs, Qt, MyGo, Go, and Windows, plus the recorded Nextcloud Desktop patch inventory |
| [third-party.md](third-party.md) | Users & Developers | Reused open-source components, native dependency licenses, GPL-3.0 corresponding-source obligations, icons, and trademarks |
| [acceptance.md](acceptance.md) | Developers | Product verification matrix (`S01`–`S21`, `N01`–`N23`, `R01`–`R22`, `P01`–`P09`), capability gates, and current test boundaries |
| [development.md](development.md) | Developers | Build prerequisites, native dependency bootstrap, upstream & SyncD build commands, fast and real-server test tiers, local UI development |
| [packaging.md](packaging.md) | Developers | Windows per-user GUI/CLI installer, macOS `.app` & `.dmg` packaging, PE & Mach-O architecture checks, safe-point upgrades, Ed25519 signed updates, coexistence with the official client |
| [ci.md](ci.md) | Maintainers | GitHub Actions workflows, runner routing & Linux-hosted Darwin checks, native Windows x64/ARM64 & macOS ARM64 builds, caches, release staging & publishing, license bundle generation |
| [translation-guide.md](translation-guide.md) | Contributors | Structural mirror rules between `doc/en-us/` and `doc/zh-cn/`, prose style guidelines, and English–Simplified Chinese glossary |
| [version-history.md](version-history.md) | Users & Developers | Release changelog and tracked upstream versions across releases |

## Upstream versions

Go, MyGo, and Nextcloud follow their latest stable releases rather than staying frozen on legacy branches. `build-lock.json` records the exact tags, commits, ordered patch hashes, and native C++ dependency versions verified in the current build baseline:

| Component | Policy | Current Verified Baseline | Source of Truth |
|---|---|---|---|
| Nextcloud MyGo | Product & SyncD version | 0.3.5 (IPC protocol `1.13`, Control schema `13`) | `internal/version/version.go`, `mygo.json`, `backend/CMakeLists.txt`, `protocol/contract.json` |
| Go | Latest stable release | 1.27.5 | `go.mod` |
| MyGo | Latest tag | v1.0.0-beta.18 | `go.mod` |
| MyGo-UI / `purego` / `golang.org/x/sys` | Published tags | v0.3.1 / v0.11.3 / v0.51.0 | `go.mod` |
| Nextcloud Desktop (`libsync`) | Latest stable release tag | v35.0.7 (23 patches: `0001`–`0005`, `0007`–`0024`) | `third_party/nextcloud`, `build-lock.json` |
| Nextcloud Server (test baseline) | Latest stable + previous major | 35.0.4 / 34.0.7 | `build-lock.json`, `tools/test-server.ps1` |
| Qt / QtKeychain | Recorded native prefix | 6.12.0 / 0.14.0 | `build-lock.json` |
| OpenSSL / SQLite / zlib | Recorded vcpkg ports | 3.6.5 / 3.54.1 / 1.3.2 | `build-lock.json` |
| ECM / KArchive / KDSingleApplication / libp11 | Recorded native prefix | 6.31.0 / 6.31.0 / 1.2.1 / 0.4.21 | `build-lock.json` |
