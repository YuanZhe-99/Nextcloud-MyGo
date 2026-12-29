# Third-party code

Nextcloud-MyGo is licensed under **GPL-3.0** (`LICENSE`). This document lists the open-source libraries, upstream components, and visual assets reused or bundled in binary distributions, along with their license obligations. Complete copyright and license notices live in [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md), and every built package carries full component license texts under `licenses/`.

## Inventory

### Go, UI, and Vendored Sources

| Component | Repository & Baseline | Role in Nextcloud MyGo | License | Modifications & Obligations |
|---|---|---|---|---|
| **MyGo** | `github.com/egoist/mygo` (`v1.0.0-beta.18`) | Native cross-platform Go UI framework and build tool | MIT (embedded Kage compiler & MingCute icon: Apache-2.0) | Unmodified. Retain MIT and Apache-2.0 notices in binary packages. |
| **MyGo-UI** | `github.com/YuanZhe-99/MyGo-UI` (`v0.3.1`) | Frameless desktop window chrome, form dialogs, Settings sheet, tray helpers, and setup tour primitives | MIT | Unmodified; bundle module license file. |
| **Go standard library, `golang.org/x/*` & `purego`** | `go.dev` (`1.27.5`), `golang.org/x/*` (`x/sys v0.51.0`), `ebitengine/purego` (`v0.11.3`) | Go runtime, Windows/Unix system bindings, and cgo-free macOS dynamic symbol calls | BSD-3-Clause (`go`, `x/*`) & Apache-2.0 (`purego`) | Unmodified; `tools/licenses*` collects every linked Go module license into `licenses/Go/`. |
| **Nextcloud Desktop** | `github.com/nextcloud/desktop` (`v35.0.7`, submodule `third_party/nextcloud`) | Synchronization engine (`libsync`, `csync`), Windows Cloud Files VFS plugin (`nextcloudsync_vfs_cfapi`), and Nextcloud icon SVG | GPL-2.0-or-later plus file-level SPDX licenses | Submodule kept clean. Apply ordered patches in `patches/nextcloud/`. Preserve file headers and ship `COPYING`, file-level `LICENSES/`, `SOURCE.txt`, and patches. |
| **Lucide** | `github.com/lucide-icons/lucide` | Interface vector line icons embedded in `internal/gui/style.go` | ISC | Copied as SVG path data; retain ISC notice in `THIRD_PARTY_NOTICES.md`. |
| **Simple Icons** | `github.com/simple-icons/simple-icons` | Apple mark rendered on the macOS first-run computer illustration (`internal/gui/setupart.go`) | CC0 1.0 | Unmodified geometry; nominative OS identification only. |

### Native C++ Dependencies Linked by SyncD

Bootstrapped deterministically from `build-lock.json` via `tools/bootstrap-deps.ps1` and `tools/bootstrap-deps-macos.sh` ([ci.md](ci.md#dependency-bootstrap)):

| Component | Recorded Version | Role in SyncD | License |
|---|---|---|---|
| **Qt 6** (`qtbase`, `qt5compat`, `qtsvg`, `qtwebsockets`, `qtshadertools`) | `6.12.0` | Event loop, networking, SQLite driver, TLS plugin interface, XML/JSON, and library runtime dependencies of `libsync` | LGPL-3.0-only or GPL-2.0-only / GPL-3.0-only (compatible with GPL-3.0 distribution) |
| **QtKeychain** | `0.14.0` | Credential helper dependency linked by `libsync` | BSD-3-Clause |
| **KDE Extra CMake Modules (ECM)** | `6.31.0` | Build-time CMake configuration macros for `libsync` and `KArchive` | BSD-3-Clause |
| **KArchive** (`KF6Archive`) | `6.31.0` | Archive support linked by `libsync` (built with zlib only; host optional codecs disabled) | LGPL-2.0-or-later |
| **KDSingleApplication** | `1.2.1` | Build dependency required by Nextcloud Desktop's CMake configuration | MIT |
| **OpenSSL** | `3.6.5` | TLS 1.2/1.3 cryptography and Qt OpenSSL backend (`qopensslbackend`) | Apache-2.0 |
| **libp11** | `0.4.21` | PKCS#11 engine/provider wrapper linked by `libsync` | LGPL-2.1-or-later |
| **SQLite** (`json1`) | `3.54.1` | SyncD Control DB (`control.sqlite`) and `libsync` folder sync journals (`SyncJournalDb`) | Blessing (Public Domain) |
| **zlib** | `1.3.2` | HTTP and archive compression | Zlib |

## Trademarks

- **Nextcloud**: The Nextcloud name and three-ring logo are trademarks of Nextcloud GmbH. Nextcloud MyGo is an independent open-source client and is not affiliated with or endorsed by Nextcloud GmbH.
  - `resources/icon.png` is rendered directly from `third_party/nextcloud/theme/colored/Nextcloud-icon.svg` at `1024×1024` for the main application executable, macOS `AppIcon.icns`, shortcuts, and installer windows.
  - `backend/platform/windows/syncd.ico` is generated from `resources/icon.png` (`16`–`256 px` PNG frames) and embedded into `nextcloud-mygo-syncd.exe` for Windows Cloud Files sync roots and File Explorer navigation-pane entries.
  - `internal/gui/trayicon.go` renders the menu-bar and system-tray icon following the three-ring proportions of `third_party/nextcloud/theme/white/nextcloud/state-ok.svg` and the status-badge conventions of its sibling `state-*.svg` assets.
- **Operating system marks**: The Apple logo (on macOS) and four-pane Windows mark (on Windows) in the first-run setup illustration are trademarks of Apple Inc. and Microsoft Corporation, used solely to depict the user's own computer.
