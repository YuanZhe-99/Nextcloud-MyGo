# Third-party notices

Nextcloud-MyGo is licensed under GPL-3.0 (`LICENSE`). It includes or links the components below.
The inventory of reused code (repository, commit, files, modifications, obligations) is
[doc/en-us/third-party.md](doc/en-us/third-party.md); release builds regenerate the full list of
Go and native dependencies with their license texts.

## Go modules (interface)

| Component | License | Source |
|---|---|---|
| MyGo | MIT | https://github.com/egoist/mygo |
| MyGo-UI | MIT | https://github.com/YuanZhe-99/MyGo-UI |
| purego (through MyGo) | Apache-2.0 | https://github.com/ebitengine/purego |
| go-text/typesetting (through MyGo) | Unlicense OR BSD-3-Clause | https://github.com/go-text/typesetting |
| golang.org/x/image, x/net, x/text | BSD-3-Clause | https://go.googlesource.com |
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

## Planned components (SyncD)

| Component | License | Used for |
|---|---|---|
| Nextcloud Desktop (latest release) | GPL-2.0-or-later and other file-level licenses | sync engine, application icon |
| Qt, QtKeychain, TLS backend, SQLite | recorded when chosen in M0 | runtime of SyncD |
