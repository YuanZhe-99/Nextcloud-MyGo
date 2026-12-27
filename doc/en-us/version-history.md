# Version history

## 0.3.5

- Fixed an issue where hovering over Maximize after closing Settings could stop showing Windows Snap Layouts.
- Updated MyGo-UI to `v0.3.1`. Checked Go `1.27.5`, MyGo `v1.0.0-beta.17`, Nextcloud Desktop `v35.0.7` and Nextcloud Server `35.0.4` / `34.0.7`.

## 0.3.4

- Added Traditional Chinese and Japanese to the desktop app and Windows installer alongside English and Simplified Chinese. The app can follow the system language.
- Keep Settings open on outside clicks. Search the directory in compact windows. The tray puts the main window action on its own line, with sync actions and quitting shown separately. Account and folder views highlight sync problems and actions that require review.
- Updated MyGo-UI to `v0.3.0`. Checked Go `1.27.5`, MyGo `v1.0.0-beta.17`, Nextcloud Desktop `v35.0.7`, Nextcloud Server `35.0.4` and `34.0.7`. Protocol 1.13 and Control schema 13 are unchanged.
- Single-click the tray icon for status, double-click for the main window and right-click for the menu.

## 0.3.3

- On Windows 11, Nextcloud MyGo automatically checks and repairs its File Explorer navigation pane shortcut for both on-demand and full-file folders (at startup, after folder or account changes, on wake from sleep, and every 60 seconds in the background), notifies Explorer when repaired, and automatically unregisters the shortcut when all accounts or synced folders are removed.
- Configured on-demand folders automatically restore missing Windows `SyncRootManager` registry entries if cleared by an OS update while NTFS retains the folder's sync-root identity, and removing an on-demand folder or account whose local directory was already deleted cleans up its OS registrations cleanly.
- Updated MyGo to v1.0.0-beta.17 and MyGo-UI to v0.2.0.
- Checked, unchanged — Go 1.27.5, Nextcloud Desktop v35.0.7 (23 patches), Nextcloud Server 35.0.4 and 34.0.7, protocol 1.13 and Control schema 13.

## 0.3.2

- Nextcloud MyGo writes less to disk while folders are up to date. Background checks still run on the same schedule. The interface shows the latest successful check without saving a new database event for every idle poll.
- SyncD compresses large event snapshots and reclaims unused space in the control database when enough space is available. Your files, sync history, pauses and pending decisions are preserved. No manual database cleanup is needed.
- Updated Nextcloud Desktop to v35.0.7 (23 patches). Patch `0024` avoids rewriting unchanged server fingerprints and journal timestamps after successful read-only checks. Updated MyGo to v1.0.0-beta.16.
- Checked, unchanged — Go 1.27.5, MyGo-UI v0.1.0, Nextcloud Server 35.0.4 and 34.0.7, protocol 1.13 and Control schema 13.

## 0.3.1

- On macOS, Nextcloud MyGo can start the sync service again if an interrupted shutdown left its local socket behind. Recovery works at sign-in and when reopening the app, without administrator access. Paused sync stays paused.
- If the app cannot confirm a stop, it keeps the window available and reports the uncertainty.
- Checked, unchanged — Go 1.27.5, MyGo v1.0.0-beta.14, MyGo-UI v0.1.0, Nextcloud Desktop v35.0.6 (22 patches), Nextcloud Server 35.0.4 and 34.0.7, protocol 1.13 and Control schema 13.

## 0.3.0

Per-user service connection recovery, update handover resilience, and upstream upgrades.

- **Per-user service recovery.** The desktop client classifies missing, blocked, busy, unpaired, and prematurely exited SyncD states cleanly (`Client.ConnectionStatus`). Actionable recovery controls allow rediscovering the local endpoint (**Retry startup** / **Reconnect**) or restarting an authenticated diagnostic-mode daemon (**Restart sync service**) while keeping healthy running services, accounts, sync journals, and user pauses untouched without elevation or profile resets.
- **Resilient update handover.** If an in-app update cannot confirm SyncD shutdown within its timeout or if the installer exits early, the interface skips installation cleanly and restores daemon supervision (`Remote.StartAgain`) while respecting intentional user stops.
- **Upstream upgrades.** Upgraded Nextcloud Desktop to `v35.0.6` (retiring patch `0006` after upstream merged the UTC date-boundary fix; 22 recorded patches retained with 0 added), upgraded MyGo to `v1.0.0-beta.14`, and adopted shared `MyGo-UI` `v0.1.0`. Checked and unchanged: Go `1.27.5`, Nextcloud test servers `35.0.4` and `34.0.7`, protocol `1.13`, and Control schema `13`.

## 0.2.1

macOS Dock hiding when closed, high-DPI menu bar / tray icon with sync status indicators, and independent logo and badge color settings.

- **macOS Dock icon hides when closed.** Closing the main window into the menu bar — or starting hidden at login — hides the Dock icon by default (minimizing keeps it), and opening the window restores it (`tray.SetDockVisible`, `OnActivate`). Configurable in **Settings › General** (`Hide the Dock icon when the window is closed`).
- **Crisp high-DPI menu bar / tray icon.** Replaced the 32×32 placeholder with solid full-alpha strokes following upstream Nextcloud's three-ring proportions (`80×64` on macOS for a `22.5×18 pt` menu-bar slot; `64×64` on Windows) and live menu-bar / taskbar appearance tracking (`OnAppearanceChange`).
- **Sync status indicators.** Added bottom-right status badges with transparent cutout halos: checkmark when up to date, 8-frame clockwise spinning indicator during active sync (zero timer overhead when idle), amber warning triangle when attention is needed, pause bars when paused, and dimmed disconnected cross when offline or unknown (`INV-15`).
- **Independent logo and badge color settings.** **Settings › General** separates **Menu bar icon / Tray icon** color (Follow wallpaper / Follow taskbar, White, Color) from **Status indicator color** (Color, Follow icon).

Protocol `1.13` and Control schema `13` (unchanged). Versions checked `2026-12-13`: MyGo moved to `v1.0.0-beta.13`; unchanged: Go `1.27.5`, Nextcloud Desktop `v35.0.5` (23 patches), Nextcloud test servers `35.0.4` and `34.0.7`.

## 0.2.0

macOS Apple Silicon support (full-file sync), MyGo 1.0 interface redesign, and network trust refinements.

- **macOS (Apple Silicon, macOS 14.4+) support.** Native `arm64` port of both the MyGo UI and SyncD with zero new upstream Nextcloud Desktop patches:
  - Native macOS SyncD platform layer: Keychain Services credential store (`kSecClassGenericPassword`, service `Nextcloud-MyGo`), exclusive per-user Unix domain socket IPC (`~/Library/Caches/Nextcloud-MyGo/<hash>-v1.sock` with `getpeereid` / `LOCAL_PEERPID`), local fixed APFS/HFS+ root validation (`DiskArbitration`, `ATTR_VOL_UUID`, hierarchical BSD `flock`, rejecting symlinks and APFS `SF_DATALESS` placeholders), recursive FSEvents file watcher, and `SCDynamicStore` + IOKit sleep/wake network monitor.
  - Native Go macOS client (`CGO_ENABLED=0` via `purego` for `proc_pidpath` peer verification and CoreGraphics idle detection) and macOS first-run setup artwork.
  - Self-contained `Nextcloud MyGo.app` and `Nextcloud-MyGo-0.2.0-macos-arm64.dmg` packaging (`tools/package-macos.sh`, `tools/licenses-macos.sh`, Mach-O checker in `tools/pkg`), thinned to pure `arm64` (`minos <= 14.4`), with GitHub Actions `macos-latest` CI, Apple Development code signing, and Ed25519 signed macOS in-app updates (`update-darwin-arm64.json`, atomic `.app` swap via `-apply-update`) ([platform notes](platform-notes.md#macos)).
- **Interface redesign & MyGo 1.0 migration.** Migrated to MyGo `v1.0.0-beta.12` retained views and frameless sidebar/rail/top-tabs desktop chrome across Windows and macOS (**Home**, per-account **Folders** and **Network** panes, searchable **Settings** sheet, illustrated first-run setup tour, and tray flyout).
- **Network trust states & automatic verification.** Automatic background re-verification updates recovered addresses through snapshot pushes, distinguishes waiting for verification, refused sign-in, and security quarantine, and prevents stale failed receipts from overwriting verified snapshots.

Protocol `1.13` and Control schema `13` (unchanged). Versions checked `2026-12-12`: Go `1.27.5`, MyGo `v1.0.0-beta.12`, Nextcloud Desktop `v35.0.5` (23 patches), Nextcloud test servers `35.0.4` and `34.0.7`.

## 0.1.4

Upstream upgrades, service-connection stability fixes, Network address controls, icon alignment, and live sync feedback.

- **Service-connection stability.** Post-handshake RPC timeouts or caller cancellations keep the shared Named Pipe open (discarding late replies safely), read-only RPCs remain responsive during nested event loops, `PipeServer` resets peer stall timers after network/power transitions, reconnect uses fast backoff, and the UI supervises SyncD relaunch unless explicitly shut down. Aligned `EndpointPolicy`'s freshness window (`90 s`) with standby polling, raised unauthenticated probe deadlines to `8 s` for high-latency links, and computed `network.why` from live reachability and latency.
- **Re-verify and per-address menu actions.** Added inline **Verify again** on quarantined addresses, kept transient network errors during `endpoints.verify` non-destructive, enabled in-place re-verification of verified alternates, and expanded each address card's `⋯` menu (**Switch to this address**, **Always use this address**, **Verify again**, **Open in browser**, **Copy address**, **Rename…**, **Remove this address**).
- **Live sync feedback.** Added memory-only ~500 ms progress pushes carrying `daemon.checkedAt` and per-folder `lastSync`, `queued`, `hydrating`, `transferredBytes`, and `bytesPerSecond`, plus a **Happening now** section on **Activity**.

Protocol `1.13` and Control schema `13` (unchanged). Versions checked `2026-12-01`: MyGo `v0.11.1`, Nextcloud Desktop `v35.0.5` (23 patches rebased), Go `1.27.4`, Nextcloud test servers `35.0.3` and `34.0.6`.

## 0.1.3

Setup, in-app update, windowed Windows installer, folder availability, and unprivileged execution refinements.

- **First-run folder setup.** Automatically creates missing parent base directories before adding folders, warns once with **Merge and continue** when a chosen local folder already contains files, and retries sequential `folders.add` calls across revision events so multi-folder selection adds all chosen folders reliably.
- **In-app update handover & windowed installer.** The UI shuts SyncD down cleanly after `daemon.prepareUpdate` before launching `setup.exe -update` (preventing double safe-point holds). Converted `setup.exe` and `uninstall.exe` to DPI-aware Windows GUI windows with `-quiet` CLI support ([packaging](packaging.md#install-and-upgrade)).
- **Unprivileged `asInvoker` enforcement.** Embedded `asInvoker` application manifests in `setup.exe` and `uninstall.exe` and added pre-flight refusal when launched elevated so neither the installer nor SyncD ever runs as Administrator.
- **Folder availability & address renaming.** Added **Always keep on this PC**, **On demand**, **Free up space**, and **Use on-demand files** (`folders.setAvailability`; [on-demand](on-demand.md#availability)), plus **Rename…** and kind editing for all approved addresses including the primary address (`endpoints.rename`).
- **Bottom-up `AppData` directory removal.** Replaced `os.RemoveAll` with bottom-up `removeTree` in the uninstaller and test profile cleanup to avoid Windows 11 `OBJ_DONT_REPARSE` failures under `%APPDATA%`.

Protocol `1.12` and Control schema `13`. Versions checked `2026-11-15`: Go `1.27.4`, MyGo `v0.9.1`, Nextcloud Desktop `v35.0.3` (23 patches), Nextcloud test servers `35.0.3` and `34.0.6`.

## 0.1.2

Shared Windows File Explorer navigation entry and pipe test timeout hardening.

- **Shared File Explorer navigation entry.** On-demand folders beneath a shared base directory (`%USERPROFILE%\Nextcloud`) share a single **Nextcloud MyGo** navigation-pane shortcut rather than creating one sidebar entry per folder, automatically migrating per-folder `0.1.1` entries and reference-counting removal across profiles ([on-demand](on-demand.md#navigation-pane-entry-and-icon)).
- **Pipe test deadlines.** Added explicit write and `--version` probe deadlines across real-pipe integration tests.

Protocol `1.11` and Control schema `12` (unchanged). Versions checked `2026-11-15`: MyGo `v0.9.1`, Go `1.27.4`, Nextcloud Desktop `v35.0.3` (23 patches), Nextcloud test servers `35.0.3` and `34.0.6`.

## 0.1.1

Windows Cloud Files (`CFAPI`) on-demand synchronization and automatic full-file folder conversion.

- **On-demand files on Windows.** Enabled Windows Cloud Files placeholder synchronization (`virtualFiles` capability), defaulting new folders to **On demand** while keeping **Full files** selectable.
- **Automatic in-place conversion.** Added a read-only journal conversion pass turning existing `0.1.0` full-file folders into hydrated in-sync Cloud Files placeholders without re-downloading or deleting files, plus clean sync-root release during uninstallation.
- **Cloud Files & ETag safety patches.** Added upstream patches `0020`–`0023` covering per-cycle discovery-restart flag persistence for local deletions, NTFS sparse-file vs. dehydrated-placeholder classification ([on-demand](on-demand.md#local-deletions-and-sparse-files)), first-cycle concurrent listing race handling ([on-demand](on-demand.md#local-deletions)), same-second ETag size-change detection ([on-demand](on-demand.md#known-risks)), and exact UTF-8 `FileIdentity` buffer sizing ([upstream](upstream.md#nextcloud-desktop), [platform notes](platform-notes.md#verification-coverage)).

Protocol `1.11` and Control schema `12`. Versions checked `2026-11-14`: Go `1.27.4`, MyGo `v0.9.0`, Nextcloud Desktop `v35.0.3` (23 patches), Nextcloud test servers `35.0.3` and `34.0.6`.

## 0.1.0

Initial Windows 11 release (`x64` and native `ARM64`).

- **Multi-address network awareness.** Bind multiple trusted HTTPS addresses (WAN, home LAN, VPN) to a single Nextcloud account with two-step origin consent and WebDAV `oc:id` namespace verification, automatic or fixed address selection, and quiescent epoch-gated switching across all folders of the account.
- **In-process Nextcloud Desktop sync engine.** Per-user C++/Qt **SyncD** daemon linking upstream `libsync` over an authenticated Win32 Named Pipe (`protocol 1.10`, Control schema `11`), continuing background sync when the Go + MyGo window closes.
- **File safety & recovery.** Bulk-deletion review protection, non-destructive conflict copies, vanished external-mount protection, chunked existing-file modifications (`patch 0018`), preserved local renames across transport drops (`patch 0019`), and rediscovery recovery for interrupted transfers and lost write replies.
- **Multi-account & native packaging.** Browser Login Flow v2 with Windows Credential Manager storage, crash-safe credential renewal, multiple concurrent accounts, English and Simplified Chinese localization, pure-architecture per-user installers, and opt-in Ed25519 signed in-app updates.

Versions: Go `1.27.4`, MyGo `v0.9.0`, Nextcloud Desktop `v35.0.3` (19 patches), Qt `6.12.0`, OpenSSL `3.6.5`, tested against Nextcloud Server `35.0.3` / `35.0.2` and `34.0.6`.
