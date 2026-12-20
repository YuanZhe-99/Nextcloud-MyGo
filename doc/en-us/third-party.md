# Third-party code

Nextcloud-MyGo is licensed under GPL-3.0. This inventory lists every upstream it reuses or embeds,
what it uses, and what that obliges. `THIRD_PARTY_NOTICES.md` holds the notices themselves.

## Inventory

| Component | Repository and version | Used for | License | Modifications | Obligations |
|---|---|---|---|---|---|
| MyGo | `egoist/mygo`, latest tag | UI framework, packaging | MIT | none | keep the copyright notice; its embedded Kage compiler and MingCute icon are Apache-2.0 |
| MyGo-UI | `YuanZhe-99/MyGo-UI` v0.1.0 | Window configuration and controls | MIT | none | include the module license with the package |
| Kyokai and Easytier-MyGo files | `YuanZhe-99/Kyokai`, `YuanZhe-99/Easytier-MyGo` | `tools/checkdocs`, the `internal/version` pattern, the MyGo maintenance skill, the conventions, the interface's design language and window chrome, the first-run illustration's computer (`setupart.go`) | AGPL-3.0 / GPL-3.0, relicensed under GPL-3.0 by their author | adapted names and comments | none beyond Nextcloud-MyGo's own license |
| Nextcloud Desktop | `nextcloud/desktop`, latest release tag | the sync engine (`libsync`, `common`) linked into SyncD, and its Windows CFAPI plugin (`nextcloudsync_vfs_cfapi.dll`, without the shell extension) for on-demand folders; the application icon | GPL-2.0-or-later and other file-level licenses | patches in `patches/nextcloud/` only | keep file headers; ship the license texts, the corresponding source and the build patches |
| Lucide | `lucide-icons/lucide` | the interface's icons, inline in `internal/gui/style.go` | ISC | copied as SVG paths | keep the copyright and permission notice (`THIRD_PARTY_NOTICES.md`) |
| Simple Icons | `simple-icons/simple-icons` | the Apple logo on the first-run illustration's computer on macOS | CC0 1.0 | none | none; the logo is Apple's trademark (below) |

## Trademarks

The unmodified Desktop v35.0.3 snapshot is the Git submodule at `third_party/nextcloud`,
commit `809fadb79180eeacb3fd5b83c804765822e2cd09`. Its original license files remain there.
`build-lock.json` records this audit input; it does not yet describe a verified SyncD build.

The Nextcloud name and icon are trademarks of Nextcloud GmbH. The product name and the reuse of the
icon follow the user's decision; the trademark terms are checked before the first release.
`resources/icon.png` is `third_party/nextcloud/theme/colored/Nextcloud-icon.svg` rendered unchanged
at 1024×1024; `mygo build` makes it the executable's icon, which the shortcut and the Apps entry show.
`backend/platform/windows/syncd.ico` (the icon of `nextcloud-mygo-syncd.exe`, shown by Explorer for its Cloud
Files sync roots and navigation entries) is generated from `resources/icon.png` at 16, 20, 24, 32, 40, 48, 64,
128 and 256 px, as PNG-compressed entries.
The menu bar / tray icon renderer (`internal/gui/trayicon.go`) follows the Nextcloud three-ring proportions from
`third_party/nextcloud/theme/white/nextcloud/state-ok.svg` and the status-badge conventions of its sibling
`state-sync.svg`, `state-warning.svg`, `state-pause.svg` and `state-offline.svg` glyphs.

The first-run illustration draws this computer with its system's mark: the Apple logo (Simple
Icons) on macOS and the Windows logo, drawn as four panes, on Windows. They are trademarks of
Apple Inc. and Microsoft Corporation, used only to identify the computer's system.

## Planned components

Qt, QtKeychain, the TLS backend and SQLite enter this inventory with their exact versions and
licenses when M0 chooses them and records them in `build-lock.json`.
