# Nextcloud MyGo

**Nextcloud MyGo** is a network-aware native desktop client for [Nextcloud](https://nextcloud.com) file synchronization on **Windows 11 (x64 and ARM64)** and **macOS 14.4+ (Apple Silicon)**, pairing a native Go + [MyGo](https://github.com/egoist/mygo) interface with **SyncD**, a per-user C++/Qt background daemon powered by the upstream [Nextcloud Desktop](https://github.com/nextcloud/desktop) sync engine.

It lets you bind one Nextcloud account to multiple verified addresses of the same server — such as a public domain, a home LAN address, and a private VPN endpoint — and switches between them automatically or on request only at proven safe points between sync cycles, keeping your existing sync journals intact.

**[English Documentation](doc/en-us/README.md)** · **[中文文档](doc/zh-cn/README.md)** · **[User Guide](doc/en-us/user-guide.md)** · **[用户指南](doc/zh-cn/user-guide.md)** · **[Changelog](doc/en-us/version-history.md)**

---

## Supported Platforms

| Platform | Architectures | Package Format | File Sync Modes & OS Integration |
|---|---|---|---|
| **Windows 11** | Native ARM64, x64 | Per-user installer (`nextcloud-mygo-<version>-windows-<arch>-setup.exe`) | Full local files & Windows Cloud Files (`CFAPI`) on-demand placeholders, Windows Credential Manager, File Explorer navigation integration |
| **macOS 14.4+** | Apple Silicon (`arm64`) | Disk image (`nextcloud-mygo-<version>-darwin-arm64-installer.dmg` with `Nextcloud MyGo.app`) | Full local files, macOS Keychain Services, FSEvents watcher, menu bar & optional Dock-hiding background mode |

Every binary and shared library in each package is strictly native to its target architecture (verified automatically during packaging; no x64 emulation or hybrid binaries in ARM64 packages beyond Microsoft's ARM64X Visual C++ runtime on Windows).

## Key Features

### Multi-Address Network Awareness
- **One account, multiple verified addresses**: Register WAN, home LAN, and VPN URLs for the same Nextcloud account. SyncD probes reachability and round-trip latency, verifies TLS certificates and WebDAV user/folder namespace identities (`oc:id`), and blocks any address that fails certificate or server-identity validation.
- **Quiescent safe-point switching**: Choose **Automatic** selection (preferring faster, higher-priority verified LAN/VPN paths with debounce and circuit breakers) or **Always use one address**. Switches wait for active transfers or on-demand hydrations to reach a quiescent boundary and transition all folders of the account together under a new monotonic epoch — never mid-transfer and never rebuilding sync journals.
- **Portable transfer recovery**: Interrupted chunked uploads (`chunking v2`), resumable downloads, and committed writes whose network replies were lost recover cleanly across address switches via remote rediscovery rather than blind request replay.

### Upstream Sync Engine & File Safety
- **Authentic Nextcloud Desktop sync engine**: Discovery, conflict detection, propagation, and per-folder SQLite sync journals (`SyncJournalDb`) come directly from upstream Nextcloud Desktop (`libsync`), adapted with a focused, hash-locked patch set (`patches/nextcloud/`).
- **Windows Cloud Files on-demand sync**: On Windows 11, remote files appear immediately in File Explorer as lightweight placeholders that hydrate on open, with per-folder and Explorer context-menu controls for **Always keep on this PC**, **On demand**, and **Free up space**, plus in-place conversion of existing full-file folders without re-downloading.
- **Deletion protection & non-destructive conflict handling**: Bulk deletions exceeding safety thresholds and vanished external storage mounts (`files_external`) pause propagation and ask for explicit user confirmation in **Activity**. Conflicting edits preserve both versions on disk until you review and mark them resolved. Offline or unreadable folders are reported as unavailable — never misinterpreted as empty folders.

### Secure Two-Process Desktop Design
- **Unprivileged per-user isolation**: Both the MyGo interface and SyncD run strictly under your standard desktop user account (never as `LocalSystem`, `root`, or an elevated Administrator) and keep separate configuration directories, IPC endpoints, and registry/Keychain entries so Nextcloud MyGo coexists safely alongside the official Nextcloud Desktop client.
- **Browser sign-in & OS credential storage**: Authentication uses Nextcloud Login Flow v2 in your default browser. SyncD stores application passwords exclusively in Windows Credential Manager or macOS Keychain; the UI communicates over an authenticated local Named Pipe or Unix domain socket and never sees passwords, tokens, or sync journals.
- **Clean, responsive native interface**: Frameless Mica / macOS vibrancy window with collapsible **Sidebar** or **Top tabs** navigation, live ~500 ms transfer progress, a tray / menu-bar flyout with crisp status badges, signed Ed25519 in-app updates (opt-in, applied at a sync safe point), and English, Simplified Chinese, Traditional Chinese and Japanese localization.

## Installation & Quick Start

Download the package matching your OS and CPU architecture from [GitHub Releases](https://github.com/YuanZhe-99/Nextcloud-MyGo/releases) and verify its digest against `SHA256SUMS`:

- **Windows 11 (`arm64` or `x64`)**: Run `nextcloud-mygo-<version>-windows-<arch>-setup.exe` as your normal desktop user (do not select *Run as administrator*). Windows installers are not Authenticode-signed, so Windows SmartScreen may show a first-run prompt (*More info* → *Run anyway*).
- **macOS 14.4+ (`arm64`)**: Open `nextcloud-mygo-<version>-darwin-arm64-installer.dmg` and drag **Nextcloud MyGo** to `Applications`. Release builds are signed with an Apple Development certificate rather than Apple-notarized; if Gatekeeper blocks first launch, allow it in **System Settings › Privacy & Security** or clear quarantine in Terminal:
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Nextcloud MyGo.app"
  ```

On first launch, the setup tour walks through entering your Nextcloud server URL, granting access in your browser, selecting folders (and **On demand** vs. **Full files** on Windows), and optionally adding a second LAN or VPN address before clicking **Start syncing**. Closing the main window leaves SyncD syncing quietly in the background; choose **Quit and stop syncing** from the tray / menu-bar icon whenever you want to stop the background daemon completely.

For full step-by-step usage and troubleshooting, see the **[User Guide](doc/en-us/user-guide.md)** ([中文用户指南](doc/zh-cn/user-guide.md)).

### CLI & Installer Quick Reference

SyncD is managed through the graphical app, while the executables and Windows installer expose scriptable flags for automation, upgrades, and diagnostics:

```bash
# Print SyncD version, IPC protocol version, Control DB schema, and engine linkage as JSON
nextcloud-mygo-syncd --version

# Launch the UI against an isolated profile or the read-only sample-data Mock
NEXTCLOUD_MYGO_PROFILE=work Nextcloud-MyGo
NEXTCLOUD_MYGO_MOCK=1 Nextcloud-MyGo
```

```powershell
# Silent per-user install, upgrade without auto-launch, or full uninstall on Windows
nextcloud-mygo-<version>-windows-<arch>-setup.exe -quiet
nextcloud-mygo-<version>-windows-<arch>-setup.exe -quiet -no-launch
"$env:LOCALAPPDATA\Programs\Nextcloud-MyGo\uninstall.exe" -uninstall -quiet
"$env:LOCALAPPDATA\Programs\Nextcloud-MyGo\uninstall.exe" -uninstall -remove-user-data -quiet
```

## Build from Source

### Prerequisites

- **Go 1.27.5+** (`mygo` is managed via `go.mod` and invoked as `go tool mygo`).
- **Git submodule**: `git submodule update --init third_party/nextcloud`.
- **Windows 11 (`ARM64` / `x64`)**: Visual Studio 2026 (or Build Tools) with C++ ARM64/x64 compilers, Windows 11 SDK, CMake, and Ninja.
- **macOS 14.4+ (`arm64`)**: Xcode Command Line Tools and Homebrew `cmake`, `ninja`, `pkgconf`, and `sevenzip`.

### Build & Package Commands

Bootstrap the pinned native dependency tree (`Qt 6.12.0`, `OpenSSL`, `SQLite`, `zlib`, `ECM`, `QtKeychain`, `KDSingleApplication`, `KArchive`, `libp11`), build the patched Nextcloud Desktop engine and SyncD, run the fast verification tier, and assemble the native package:

```powershell
# Windows (PowerShell — ARM64 or x64)
./tools/bootstrap-deps.ps1 -Architecture ARM64
./tools/build-upstream.ps1 -Architecture ARM64 -Mode engine   # using prefixes from .dev/deps/env-arm64.json
./tools/build-syncd.ps1 -Architecture ARM64                   # builds SyncD and runs CTest contracts
./tools/test-all.ps1 -Tier fast -Architecture ARM64
./tools/package.ps1 -Arch ARM64
```

```bash
# macOS Apple Silicon
./tools/bootstrap-deps-macos.sh --arch arm64
./tools/build-upstream-macos.sh --arch arm64 --mode engine
./tools/build-syncd-macos.sh --arch arm64
./tools/test-all-macos.sh
./tools/package-macos.sh --arch arm64
```

See [doc/en-us/development.md](doc/en-us/development.md) for full build parameters, UI development commands, and disposable-server integration tests.

## Network Access & Privacy

Nextcloud MyGo communicates over the network only with servers you configure:
- **Your Nextcloud server addresses**: SyncD sends credentials exclusively over verified HTTPS to exact origins and installation paths you explicitly approved, never follows cross-origin or HTTP downgrade redirects, and suppresses upstream telemetry, push notifications, user-status broadcasts, and server-managed client branding.
- **GitHub Releases** (`github.com`): Contacted only when you click **Check now** or explicitly enable **Check daily** in **Settings › About & updates** (off by default, and disabled completely in unsigned local builds).

Application passwords live solely in the OS credential store and never enter the Control DB, IPC messages, logs, or exported diagnostic bundles. Diagnostic exports (`Settings › Diagnostics › Export support bundle`) contain only sanitized runtime counters, state projections, and version metadata — never filenames, local paths, URLs, or credentials.

## Documentation

- **For Users**: [User Guide](doc/en-us/user-guide.md) · [Platform Notes](doc/en-us/platform-notes.md) · [Version History](doc/en-us/version-history.md)
- **For Developers**: [Architecture](doc/en-us/architecture.md) · [Package & Module Index](doc/en-us/functions/INDEX.md) · [SyncD IPC](doc/en-us/ipc.md) · [Accounts & Login](doc/en-us/accounts.md) · [Engine & Switching](doc/en-us/engine.md) · [On-Demand Files (Windows)](doc/en-us/on-demand.md) · [GUI Design](doc/en-us/gui.md) · [Development](doc/en-us/development.md) · [Packaging](doc/en-us/packaging.md) · [CI & Releases](doc/en-us/ci.md)
- **Audits, Contracts & Licensing**: [Upstream Contracts](doc/en-us/upstream.md) · [URL & Origin Audit](doc/en-us/url-usage-audit.md) · [Verification Matrix](doc/en-us/acceptance.md) · [Third-Party Code](doc/en-us/third-party.md) · [Translation Guide](doc/en-us/translation-guide.md)
- **中文文档**: [文档首页](doc/zh-cn/README.md) · [用户指南](doc/zh-cn/user-guide.md) · [架构设计](doc/zh-cn/architecture.md) · [平台说明](doc/zh-cn/platform-notes.md) · [开发指南](doc/zh-cn/development.md)

## Acknowledgements

- **[Nextcloud Desktop](https://github.com/nextcloud/desktop)** — Open-source synchronization engine (`libsync`, `csync`), Windows Cloud Files VFS plugin, and Nextcloud icon artwork (GPL-2.0-or-later and file-level licenses).
- **[MyGo](https://github.com/egoist/mygo)** & **[MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI)** — Native cross-platform Go UI framework, window chrome, and form/tray components (MIT).
- **[Lucide](https://lucide.dev)** — Interface line icons (ISC).

## License

Nextcloud-MyGo is licensed under [GPL-3.0](LICENSE). Third-party components, notices, and corresponding-source obligations are documented in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and [doc/en-us/third-party.md](doc/en-us/third-party.md), and every binary package bundles complete license texts under `licenses/`. Nextcloud and the Nextcloud logo are trademarks of Nextcloud GmbH; Nextcloud MyGo is an independent project and is not affiliated with or endorsed by Nextcloud GmbH.
