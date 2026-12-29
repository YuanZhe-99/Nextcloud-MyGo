# Third-party notices

Nextcloud-MyGo is licensed under GPL-3.0 (`LICENSE`). It includes or links the components below.
The inventory of reused code (repository, commit, files, modifications, obligations) is
[doc/en-us/third-party.md](doc/en-us/third-party.md); release builds regenerate the full list of
Go and native dependencies with their license texts under `licenses/`.

## Go modules (interface)

| Component | License | Source |
|---|---|---|
| MyGo (`v1.0.0-beta.18`) | MIT | https://github.com/egoist/mygo |
| MyGo-UI (`v0.3.1`) | MIT | https://github.com/YuanZhe-99/MyGo-UI |
| purego (`v0.11.3`) | Apache-2.0 | https://github.com/ebitengine/purego |
| go-text/typesetting (through MyGo) | Unlicense OR BSD-3-Clause | https://github.com/go-text/typesetting |
| golang.org/x/crypto, x/image, x/net, x/sys, x/text | BSD-3-Clause | https://go.googlesource.com |
| Kage shader compiler, inside MyGo | Apache-2.0 | https://github.com/hajimehoshi/ebiten |
| MingCute icon, inside MyGo | Apache-2.0 | https://github.com/Richard9394/MingCute |

## Interface artwork

The interface icons in `internal/gui/style.go` are from Lucide (https://lucide.dev), drawn inline:

    Copyright (c) Lucide Contributors 2022 (portions Copyright (c) 2013-2022 Cole Bemis, as part of Feather)
    License: ISC

    Permission to use, copy, modify, and/or distribute this software for any purpose with or
    without fee is hereby granted, provided that the above copyright notice and this permission
    notice appear in all copies.

    THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH REGARD TO THIS
    SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE
    AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
    WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT,
    NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE
    OF THIS SOFTWARE.

The first-run illustration (`internal/gui/setupart.go`) draws the computer with its system's mark:
the Apple logo from Simple Icons (https://simpleicons.org, CC0 1.0) on macOS, and the Windows logo
as four panes on Windows. The Apple logo is a trademark of Apple Inc. and the Windows logo of
Microsoft Corporation; they only identify this computer's system and imply no affiliation or
endorsement.

## Native C++ and upstream components (SyncD)

| Component | License | Used for |
|---|---|---|
| Nextcloud Desktop (`v35.0.7`, `third_party/nextcloud` + `patches/nextcloud/`) | GPL-2.0-or-later and file-level SPDX licenses | Synchronization engine (`libsync`, `csync`), Windows Cloud Files VFS plugin, and Nextcloud icon artwork |
| Qt 6 (`6.12.0`: `qtbase`, `qt5compat`, `qtsvg`, `qtwebsockets`, `qtshadertools`) | LGPL-3.0-only or GPL-2.0-only / GPL-3.0-only | Event loop, networking, SQLite driver, TLS plugin interface, and `libsync` runtime |
| QtKeychain (`0.14.0`) & KDE Extra CMake Modules (`6.31.0`) | BSD-3-Clause | `libsync` credential helper linkage and CMake build macros |
| KArchive (`6.31.0`) & libp11 (`0.4.21`) | LGPL-2.0-or-later / LGPL-2.1-or-later | Archive handling and PKCS#11 engine wrapper linked by `libsync` |
| KDSingleApplication (`1.2.1`) | MIT | Build dependency required by Nextcloud Desktop's CMake configuration |
| OpenSSL (`3.6.5`), SQLite (`3.54.1`), zlib (`1.3.2`) | Apache-2.0 / Blessing (Public Domain) / Zlib | TLS 1.2/1.3 cryptography, Control DB & sync journals, and HTTP/archive compression |
