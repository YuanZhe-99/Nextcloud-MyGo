<p align="center">
  <img src="resources/icon.png" width="88" height="88" alt="Nextcloud MyGo icon" />
</p>

<h1 align="center">Nextcloud MyGo</h1>

<p align="center">
  <a href="https://github.com/YuanZhe-99/Nextcloud-MyGo/actions/workflows/ci.yml">
    <img src="https://github.com/YuanZhe-99/Nextcloud-MyGo/actions/workflows/ci.yml/badge.svg" alt="CI" />
  </a>
</p>

<p align="center">
  <strong>Network-aware native Nextcloud desktop file sync for Windows 11 (x64 &amp; ARM64) and macOS 14.4+ (Apple Silicon)</strong><br>
  Built with a native Go + <a href="https://github.com/egoist/mygo">MyGo</a> interface and <strong>SyncD</strong>, a per-user C++/Qt daemon powered by the upstream <a href="https://github.com/nextcloud/desktop">Nextcloud Desktop</a> sync engine.
</p>

<p align="center">
  <strong><a href="doc/en-us/README.md">English Documentation</a></strong> ·
  <strong><a href="doc/zh-cn/README.md">中文文档</a></strong> ·
  <strong><a href="doc/en-us/user-guide.md">User Guide</a></strong> ·
  <strong><a href="doc/zh-cn/user-guide.md">用户指南</a></strong> ·
  <strong><a href="doc/en-us/version-history.md">Changelog</a></strong>
</p>

---

## Overview & Use Cases

Standard Nextcloud desktop clients bind each account to a single server URL. If you host or access the same Nextcloud instance across a public domain outside, a fast gigabit/10GbE LAN address at home, and a private overlay or VPN address (such as EasyTier, Tailscale, or WireGuard) on the road, switching networks forces traffic through slower external Hairpin/WAN paths or requires separate duplicate sync folders.

**Nextcloud MyGo** solves multi-network mobility without sacrificing upstream sync compatibility or journal safety:

- **One account, multiple verified addresses**: Register WAN, home LAN, and VPN HTTPS endpoints for a single Nextcloud account. Every alternate address must pass explicit user origin approval, TLS validation, and WebDAV user/folder namespace verification (`oc:id`) before receiving credentials or syncing files.
- **Safe-point switching with intact sync journals**: Automatic or manual address switches wait for active file transfers and Windows Cloud Files hydrations to reach a quiescent boundary, transitioning all folders of the account together under a new monotonic epoch—never mutating URLs mid-transfer and never rebuilding sync journals.
- **Native ARM64 & x64 desktop integration**: Runs strictly unprivileged under your desktop user account alongside (and isolated from) any official Nextcloud Desktop client installation, supporting Windows Cloud Files (`CFAPI`) on-demand placeholders on Windows 11 and full-file synchronization on macOS Apple Silicon.

## Supported Platforms

| Platform | System Requirements | Architectures | Public Package Format | File Sync Modes & OS Integration |
|---|---|---|---|---|
| **Windows** | Windows 11 | Native `ARM64` (`arm64`), `x64` (`amd64`) | Per-user installer (`nextcloud-mygo-<version>-windows-<arch>-setup.exe`) | Full local files & Windows Cloud Files (`CFAPI`) on-demand placeholders, Windows Credential Manager, self-healing File Explorer navigation shortcut |
| **macOS** | macOS 14.4+ | Apple Silicon (`arm64`) | Disk image (`nextcloud-mygo-<version>-darwin-arm64-installer.dmg` with `Nextcloud MyGo.app`) | Full local files (`virtualFiles: false`; macOS File Provider is not yet implemented), macOS Keychain Services, FSEvents watcher, menu bar & optional Dock-hiding background mode |

Every executable, DLL, framework, and dylib in each package is strictly native to its target architecture (`tools/pkg check` rejects x64 emulation, `ARM64EC`, and universal fat binaries, with Microsoft's `ARM64X` Visual C++ runtime DLLs as the sole documented Windows ARM64 exception). For OS mechanisms, verification coverage, and known limitations, see [Platform Notes](doc/en-us/platform-notes.md) ([平台说明](doc/zh-cn/platform-notes.md)).

## Core Capabilities

### Multi-Address Network Awareness
- **Two-Stage Endpoint Trust & Hard Quarantine**: Staging an address probes `status.php` without credentials first. Only after you inspect and approve the HTTPS origin does SyncD verify matching Nextcloud user UID, capabilities, and WebDAV `oc:id` identities across every mapped folder. Invalid/changed TLS certificates, cross-origin or HTTP-downgrade redirects, and server-identity mismatches enter durable **security quarantine** until you review and click **Verify again**.
- **Automatic Policy or Pinned Address**: Choose **Automatic** (scoring verified **Home network** > **VPN** > **Internet** paths by priority, latency margin, dwell timers, and circuit breakers across network and sleep/wake changes) or **Always use one address**.
- **Cross-Origin Transfer Recovery**: Interrupted chunked uploads (`chunking v2`), resumable ETag downloads, and server-committed writes whose network replies were lost recover cleanly across address switches via remote rediscovery rather than blind replay.

### Upstream Sync Engine & File Safety
- **Authentic Nextcloud Desktop Engine**: Discovery, conflict detection, propagation, and per-folder SQLite sync journals (`SyncJournalDb`) come directly from upstream Nextcloud Desktop (`libsync` `v35.0.7`), adapted through 23 ordered, SHA-256-locked patches (`patches/nextcloud/`), including reduced idle journal disk writes on unchanged polls.
- **Windows Cloud Files On-Demand Sync**: On Windows 11, remote files appear immediately in File Explorer as lightweight placeholders that download on open, with app and Explorer context-menu controls for **Always keep on this PC**, **On demand**, and **Free up space**, plus download-free in-place conversion of existing full-file folders.
- **Bulk Deletion Protection & Conflict Preservation**: Large deletion batches and vanished external storage mounts (`files_external`) hold propagation and post a two-step review card in **Home** and **Activity**. Conflicting edits preserve both versions on disk until marked resolved, and offline or unreadable folders never report as empty or green (`INV-07`, `INV-15`).

### Secure Two-Process Desktop Design
- **Unprivileged Per-User Isolation**: Both the stateless MyGo UI and **SyncD** run strictly as the current desktop user (never as `LocalSystem`, `root`, or an elevated Administrator) and maintain independent directories, pipes/sockets, credential entries, and Cloud Files provider IDs (`Nextcloud-MyGo`) for clean coexistence with the official Nextcloud client.
- **Browser Login Flow v2 & Native Credential Vaults**: Sign in through your default browser (supporting 2FA and SSO). SyncD stores issued application passwords exclusively in **Windows Credential Manager** or **macOS Keychain**; the UI connects over an authenticated local Named Pipe or Unix domain socket and never sees passwords, tokens, or sync journals.
- **Four-Language Native Interface & Safe-Point Updates**: Frameless Mica / macOS vibrancy shell with **Sidebar** (collapsible to an icon rail) or **Top tabs**, live ~500 ms transfer progress, crisp high-DPI tray / menu-bar status badges, opt-in Ed25519-signed full-package updates applied only at a sync safe point, and **English (`en`), Simplified Chinese (`zh-Hans`), Traditional Chinese (`zh-Hant`), and Japanese (`ja`)** across both the desktop app and Windows installer.

## Download, Installation & Quick Start

Download the package matching your OS and CPU architecture from [GitHub Releases](https://github.com/YuanZhe-99/Nextcloud-MyGo/releases) and verify its digest against `SHA256SUMS`:

- **Windows 11 (`arm64` or `amd64`)**: Run `nextcloud-mygo-<version>-windows-arm64-setup.exe` or `nextcloud-mygo-<version>-windows-amd64-setup.exe` as your standard desktop user (do not select *Run as administrator*). Windows installers are not Authenticode-signed, so SmartScreen may prompt on first run (*More info* → *Run anyway*).
- **macOS 14.4+ (`arm64`)**: Open `nextcloud-mygo-<version>-darwin-arm64-installer.dmg` and drag **Nextcloud MyGo** into `Applications`. Release builds are signed with an Apple Development certificate rather than Apple-notarized; if Gatekeeper blocks first launch, allow it in **System Settings › Privacy & Security** or clear quarantine once in Terminal:
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Nextcloud MyGo.app"
  ```

On first launch, the four-step setup tour guides you through entering your Nextcloud HTTPS URL, signing in via your browser, choosing synced folders (and **On demand** vs. **Full files** on Windows), and optionally registering a second LAN or VPN address before clicking **Start syncing**. Closing the window keeps SyncD syncing in the background; select **Quit and stop syncing** from the tray or menu-bar icon whenever you want to stop the daemon completely.

For full usage, folder availability, multi-address configuration, uninstallation, and troubleshooting, see the **[User Guide](doc/en-us/user-guide.md)** ([中文用户指南](doc/zh-cn/user-guide.md)).

## CLI, Shortcut & Installer Quick Reference

```bash
# Print SyncD version, IPC protocol version, Control DB schema, and engine linkage as JSON
nextcloud-mygo-syncd --version

# Launch the UI against an isolated user profile or the read-only sample-data Mock
NEXTCLOUD_MYGO_PROFILE=work Nextcloud-MyGo
NEXTCLOUD_MYGO_MOCK=1 Nextcloud-MyGo
```

```powershell
# Silent per-user install, upgrade without auto-launch, or clean uninstall on Windows
nextcloud-mygo-<version>-windows-<arch>-setup.exe -quiet
nextcloud-mygo-<version>-windows-<arch>-setup.exe -quiet -no-launch
"$env:LOCALAPPDATA\Programs\Nextcloud-MyGo\uninstall.exe" -uninstall -quiet
"$env:LOCALAPPDATA\Programs\Nextcloud-MyGo\uninstall.exe" -uninstall -remove-user-data -quiet
```

| Shortcut / Tray Action | Windows | macOS | Behavior |
|---|---|---|---|
| Open **Settings** | `Ctrl+,` | `⌘,` | Opens the searchable Settings sheet |
| Search settings | `Ctrl+K` | `⌘K` | Searches settings directly from the main window |
| Single-click / Double-click / Right-click tray icon | Notification area | Menu bar | Opens compact status flyout / opens main window / opens native context menu |

## Build from Source

### Prerequisites

- **Go 1.27.5+** (`mygo v1.0.0-beta.18` is managed via `go.mod` and invoked via `go tool mygo`; set `GOWORK=off` if a parent directory has a `go.work`).
- **Git submodule**: `git submodule update --init third_party/nextcloud`.
- **Windows 11 (`ARM64` / `x64`)**: Visual Studio 2026 (or Build Tools) with C++ `ARM64`/`x64` compilers, Windows 11 SDK, CMake, and Ninja.
- **macOS 14.4+ (`arm64`)**: Xcode Command Line Tools and Homebrew `cmake`, `ninja`, `pkgconf`, and `sevenzip`.

### Build & Package Commands

Bootstrap the recorded native C++ dependency tree (`Qt 6.12.0`, `OpenSSL 3.6.5`, `SQLite 3.54.1`, `zlib 1.3.2`, `ECM 6.31.0`, `QtKeychain 0.14.0`, `KDSingleApplication 1.2.1`, `KArchive 6.31.0`, `libp11 0.4.21`), compile the patched Nextcloud Desktop engine and SyncD, run the fast verification tier, and build the native package:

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

See [Development Guide](doc/en-us/development.md) ([开发指南](doc/zh-cn/development.md)) for full build options, UI preview commands, and disposable-server integration suites.

## Network Access, Permissions, Local Storage & Privacy

Nextcloud MyGo includes **zero telemetry, analytics, or automatic crash uploads** and runs strictly without administrator or `root` privileges. Network connections are limited to:

- **Your approved Nextcloud HTTPS origins**: SyncD transmits credentials only over verified TLS to exact `(https, host, port, basePath)` origins you explicitly approved, disables automatic redirects, and turns off upstream user-status broadcasts, push WebSockets, and server-managed client theming.
- **GitHub Releases** (`github.com`): Contacted only when you click **Check now** or opt into **Check daily** under **Settings › About & updates** (disabled by default, and inactive in unsigned local builds).

Local storage boundaries:
- **Credentials**: Stored exclusively in **Windows Credential Manager** or **macOS Keychain** (`Nextcloud-MyGo`), never in SQLite, IPC messages, or logs.
- **Control DB & Sync Journals**: `%LOCALAPPDATA%\Nextcloud-MyGo\syncd\<profile-hash>\` on Windows or `~/Library/Application Support/Nextcloud-MyGo/syncd/<profile-hash>/` on macOS (`~/Library/Caches/Nextcloud-MyGo/` holds the `0700`-scoped macOS Unix socket); UI display preferences live separately in `gui.json` (`%APPDATA%\Nextcloud-MyGo\` or `~/Library/Application Support/Nextcloud-MyGo/`).
- **Sanitized Diagnostics**: Support bundles exported via **Settings › Diagnostics › Export support bundle** write local JSON containing only version metadata, capabilities, epochs, state reason codes, and aggregate request counters—never passwords, tokens, URLs, filenames, or local paths.

## Documentation

- **For Users**: [Documentation Index](doc/en-us/README.md) · [User Guide](doc/en-us/user-guide.md) · [Platform Notes](doc/en-us/platform-notes.md) · [On-Demand Files (Windows)](doc/en-us/on-demand.md) · [Third-Party Code](doc/en-us/third-party.md) · [Version History](doc/en-us/version-history.md)
- **For Developers**: [Architecture](doc/en-us/architecture.md) · [Functions Index](doc/en-us/functions/INDEX.md) · [SyncD IPC](doc/en-us/ipc.md) · [Accounts & Login](doc/en-us/accounts.md) · [Engine & Switching](doc/en-us/engine.md) · [GUI Design](doc/en-us/gui.md) · [Development](doc/en-us/development.md) · [Packaging](doc/en-us/packaging.md) · [CI & Releases](doc/en-us/ci.md)
- **Audits, Contracts & Translation**: [Upstream Contracts](doc/en-us/upstream.md) · [URL & Origin Audit](doc/en-us/url-usage-audit.md) · [Acceptance Matrix](doc/en-us/acceptance.md) · [Translation Guide](doc/en-us/translation-guide.md)
- **中文文档**: [文档首页](doc/zh-cn/README.md) · [用户指南](doc/zh-cn/user-guide.md) · [平台说明](doc/zh-cn/platform-notes.md) · [架构设计](doc/zh-cn/architecture.md) · [函数索引](doc/zh-cn/functions/INDEX.md) · [按需文件](doc/zh-cn/on-demand.md) · [开发指南](doc/zh-cn/development.md) · [打包与安装](doc/zh-cn/packaging.md) · [持续集成与发布](doc/zh-cn/ci.md) · [版本历史](doc/zh-cn/version-history.md)

## Acknowledgements

- **[Nextcloud Desktop](https://github.com/nextcloud/desktop)** — Open-source synchronization engine (`libsync`, `csync`), Windows Cloud Files VFS plugin, and Nextcloud icon artwork (`GPL-2.0-or-later` and file-level SPDX licenses).
- **[MyGo](https://github.com/egoist/mygo)** & **[MyGo-UI](https://github.com/YuanZhe-99/MyGo-UI)** — Native cross-platform Go UI framework, frameless window chrome, and form/tray/tour components (`MIT`).
- **[Lucide](https://lucide.dev)** — Interface line icons (`ISC`).

## License & Trademarks

Nextcloud-MyGo is licensed under **[GPL-3.0](LICENSE)**. Third-party components, notices, and corresponding-source obligations are documented in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and [doc/en-us/third-party.md](doc/en-us/third-party.md), and every binary package bundles complete license texts, `SOURCE.txt`, and upstream patches under `licenses/`.

Nextcloud and the Nextcloud three-ring logo are trademarks of Nextcloud GmbH. Nextcloud MyGo is an independent open-source project and is not affiliated with or endorsed by Nextcloud GmbH.
