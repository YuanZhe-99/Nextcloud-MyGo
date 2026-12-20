# Version history

## 0.3.0

Desktop v35.0.6 includes the UTC date boundary correction. Retired patch 0006 and kept 22 patches, with no new patch. Updated MyGo to v1.0.0-beta.14 and adopted MyGo-UI v0.1.0. Go 1.27.5, test servers 35.0.4 and 34.0.7, protocol 1.13 and Control schema 13 were checked and unchanged.

The desktop client distinguishes missing, blocked, busy, unpaired and prematurely exited services. A retry can rediscover the endpoint or restart an authenticated diagnostic session. A running healthy service keeps its accounts, folders and pauses. No elevation or profile reset is required.

If an in-app update cannot confirm shutdown, the client skips installation and resumes monitoring. An explicit stop stays in effect. On macOS, full-file sync remains available on Apple Silicon. On-demand files require Windows.

## 0.2.1

macOS Dock hiding when closed, high-DPI menu bar / tray icon with sync status indicators, and independent logo and badge color settings.

- **macOS Dock icon hides when closed.** Closing the main window into the menu bar—or starting hidden at login—now hides the Dock icon by default (minimizing keeps it), and opening the window restores it, matching EasyTier MyGo. Clicking the Dock icon when kept reopens the window (`OnActivate`). Configurable in **Settings › General › Start and close** (`Hide the Dock icon when the window is closed`).
- **Crisper high-DPI menu bar / tray icon.** Replaced the faint 32×32 placeholder with solid full-alpha strokes following upstream Nextcloud's three-ring proportions (`80×64` on macOS for a crisp `22.5×18 pt` menu bar slot; `64×64` on Windows) and live menu bar / taskbar appearance tracking (`OnAppearanceChange`).
- **Sync status indicators.** Added bottom-right status badges with transparent cutout halos: a checkmark when up to date, an 8-frame clockwise spinning indicator while syncing (running a lightweight timer only during active sync), an amber warning triangle when attention is needed, pause bars when paused, and a dimmed disconnected cross when offline or unknown (never shown green or checked, `INV-15`; builds without `fullSync` show no badge).
- **Separate logo and status color settings.** **Settings › General › Language and look** now separates **Menu bar icon / Tray icon** color (Follow wallpaper / Follow taskbar, White, Color) from **Status indicator color** (Color, Follow icon). All six combinations work independently, including wallpaper-following logos paired with colored status badges on macOS.

Known limitations: as for 0.2.0.

Protocol 1.13 and Control schema 13 (unchanged). Versions checked 2026-12-13: MyGo moved to v1.0.0-beta.13; unchanged: Go 1.27.5, Nextcloud Desktop v35.0.5 (23 upstream patches, 0 added), Nextcloud test servers 35.0.4 and 34.0.7.

## 0.2.0

macOS Apple Silicon support (full-file sync), MyGo 1.0 interface redesign, and network trust refinements.

- **macOS (Apple Silicon, macOS 14.4+) support.** Full native ARM64 port of both the MyGo UI and
  SyncD without adding any new upstream Nextcloud Desktop patches:
  - Native macOS SyncD platform layer: Keychain Services credential store (`kSecClassGenericPassword`,
    service `Nextcloud-MyGo`), exclusive per-user Unix domain socket IPC
    (`~/Library/Caches/Nextcloud-MyGo/<hash>-v1.sock` with `getpeereid` / `LOCAL_PEERPID`),
    local fixed APFS/HFS+ root validation (`DiskArbitration`, `ATTR_VOL_UUID`, hierarchical BSD
    `flock`, rejecting symlinks and APFS `SF_DATALESS` placeholders), recursive FSEvents file watcher,
    and `SCDynamicStore` + IOKit sleep/wake network monitor.
  - Native Go macOS client (`CGO_ENABLED=0` via `purego` for `proc_pidpath` peer verification and
    `CGEventSourceSecondsSinceLastEventType` idle detection), macOS copy and Mac mini first-run art.
  - Self-contained `Nextcloud MyGo.app` and `Nextcloud-MyGo-0.2.0-macos-arm64.dmg` packaging
    (`tools/package-macos.sh`, `tools/licenses-macos.sh`, Mach-O architecture and dylib closure checker
    in `tools/pkg`), thinned to pure ARM64 (`minos <= 14.4`), with GitHub Actions CI (`macos-latest`),
    persistent Apple Development code signing in releases, and Ed25519 signed macOS in-app updates
    (`update-darwin-arm64.json`, atomic `.app` bundle swap via `-apply-update`).
- **Interface redesign & MyGo 1.0 migration.** Moved to MyGo `v1.0.0-beta.12` retained views (regions
  following `App.rev`, signals for controls, styles as attributes) and adopted the frameless
  sidebar/rail/top-tabs design language across Windows and macOS (Home replacing Overview, per-account
  Folders and Network panes, grouped Settings sheet, illustrated first-run setup tour, redesigned tray
  flyout).
- **Network trust states & automatic verification.** Automatic verification publishes recovered
  addresses through snapshots; Network clearly distinguishes waiting for verification, refused sign-in
  and security quarantine, and never lets a stale failed Verify receipt overwrite a verified snapshot.

Known limitations:

- macOS 0.2.0 supports Apple Silicon (`arm64`) and full-file sync only (`virtualFiles: false`);
  macOS File Provider on-demand files require a paid Apple Developer Program account and remain future
  work.
- macOS releases are signed with a persistent Apple Development certificate (preserving Keychain trust
  across updates) but are not notarized by Apple; Gatekeeper may require allowing the app in System
  Settings → Privacy & Security on first launch.
- Real Nextcloud server sync on macOS, upstream macOS tests, and CI runs on GitHub's runners were not
  run locally prior to tagging ([platform notes](platform-notes.md#macos)).

Protocol 1.13 and Control schema 13 (unchanged). Versions checked 2026-12-12: Go 1.27.5, MyGo
v1.0.0-beta.12 (pre-release used ahead of v1.0.0 at the user's request), Nextcloud Desktop v35.0.5
(unchanged, 23 upstream patches, 0 added), Nextcloud test servers 35.0.4 and 34.0.7.

## 0.1.4

Upstream upgrades, service-connection stability fixes, Network address controls, icon centering,
and live sync feedback.

- **Service-connection stability.** Fixed false disconnects between the interface and SyncD:
  post-handshake RPC timeouts or caller cancellations no longer tear down the shared Named Pipe
  (late replies are discarded safely), read-only RPCs remain responsive during nested event loops,
  `PipeServer` resets peer stall timers after network/power transitions, reconnect uses fast
  backoff, and the interface supervises SyncD relaunch unless the user explicitly stopped it.
  Aligned `EndpointPolicy`'s freshness window (90 s) to the 60 s ±20% standby poll interval,
  raised unauthenticated probe deadlines to 8 s for high-latency VPN/WAN links, and computed
  `network.why` from live reachability and latency instead of stale switch history.
- **Re-verify and fuller per-address options.** Quarantined addresses on the Network page now
  offer an inline **Verify again** button; transient network errors during `endpoints.verify` no
  longer mark an address `rejected` (`ENDPOINT_IDENTITY_MISMATCH`), and already-verified alternate
  addresses re-verify in place. Every address card's `⋯` menu now provides **Switch to this
  address**, **Always use this address**, **Verify again**, **Open in browser**, **Copy address**,
  **Rename…**, and (for non-main addresses) **Remove this address** (disabled with explanation
  while in use).
- **Centered icon buttons.** Fixed icon-only buttons (`⋯`) rendering off-center in a wide button
  due to an empty text slot; icon-only buttons now render as a centered 32×32 square with crisp
  dots, and pills center their labels.
- **Live sync feedback.** Added memory-only progress pushes (~500 ms, zero SQLite writes) carrying
  `daemon.checkedAt` and per-folder `lastSync`, `queued`, `hydrating`, `transferredBytes`, and
  `bytesPerSecond`. Overview, Accounts & folders, Sidebar, Tray flyout, and a new **Happening now**
  section on Activity show animated spinners, indeterminate progress bars, live byte counts and
  rates, queued/hydrating states, and auto-refreshing relative timestamps.

Protocol 1.13 (`daemon.checkedAt`, `folder.{lastSync, queued, hydrating, transferredBytes,
bytesPerSecond}`) and Control schema 13 (unchanged). Versions, checked 2026-12-01: MyGo moved to
v0.11.1, Nextcloud Desktop moved to v35.0.5 (engine; 23 upstream patches rebased); unchanged:
Go 1.27.4, Nextcloud servers 35.0.3 and 34.0.6 for tests.

## 0.1.3

Fixes and small features the user reported on 2026-11-15 after using 0.1.2.

- **Setup creates the base folder.** Adding folders failed when the base folder (`Nextcloud` in your
  user folder by default) did not exist yet: SyncD creates only the synced folder itself and needs its
  parent. The interface now creates the parent first.
- **Warning before merging.** When a chosen local folder already holds files, setup now stops once,
  names it and says how syncing merges it with the server's (nothing is deleted; a different file of the
  same name is kept as a conflict copy), with Merge and continue.
- **Several folders at once.** Only the first of several chosen folders was added: SyncD announces the
  new configuration revision in an event after it answers, so the next `folders.add` went out with the
  old revision and was refused (`REVISION_CONFLICT`), and setup stopped there. `Remote.AddFolder` now
  waits for the new revision and tries again with a fresh inspection, and setup adds every folder and
  names any that failed.
- **In-app updates.** No in-app update could install: the interface held SyncD at the update safe point
  and the installer asked again, which SyncD refuses while one holds, so the installer gave up after two
  minutes. The interface now stops SyncD at the safe point before it starts the installer, and starts it
  again if the installer refuses.
- **Installer.** Setup and the uninstaller are windows instead of consoles: icon, version, Install or
  Remove, progress and the result, with version details and a manifest on both executables
  ([packaging](packaging.md#install-and-upgrade)). The installer is now
  `Nextcloud-MyGo-<version>-<arch>-setup.exe`; `-quiet` keeps the console behavior for scripts.
- **How a folder keeps its files.** An on-demand folder's menu offers Always keep on this PC, On demand
  and Free up space, and a full-file folder's offers Use on-demand files (converted in place, nothing
  downloaded again) ([on-demand](on-demand.md#availability)). Explorer offers "Always keep on this device"
  and "Free up space" only inside a synced folder, not on the sidebar entry's base folder.
- **Never elevated.** The 0.1.2 setup had no manifest, so Windows' installer detection elevated it and
  the app it started then ran as administrator, against the rule that it never does. The 0.1.3
  installer runs as the invoking user (`asInvoker`), refuses to run as administrator, and refuses before
  closing anything when the running app is elevated: quit it from the tray first. An elevated SyncD
  also made the lease checks of a second, normal SyncD on the same machine refuse every folder below a
  shared parent (`FOLDER_OWNED`), which is how this was found.
- **Renaming an address.** Every approved address, the main one too, can be renamed and given its kind.
- **Tests.** Real-daemon tests remove their profile bottom-up, as setup does: `os.RemoveAll` fails with
  "too many levels of symbolic links" below `AppData\Local` on the ARM64 test machine (build 26300),
  where every profile had been left behind; CI had not shown it.

Protocol 1.12 (`folders.setAvailability`, the folder's `availability`, `endpoints.rename`) and Control
schema 13 (`accounts.main_name`, `accounts.main_kind`). Versions, checked 2026-11-15, unchanged: Go 1.27.4,
MyGo v0.9.1, Nextcloud Desktop v35.0.3 (engine; the 23 upstream patches, fingerprint `CF0C68C10DD7`),
Nextcloud servers 35.0.3 and 34.0.6 for tests.
## 0.1.2

One Explorer entry instead of one per folder, by the user's request of 2026-11-15.

- **Explorer.** On-demand folders now share one navigation pane entry per folder that holds them. With
  setup's layout that is a single entry, "Nextcloud MyGo", which opens the base folder (`Nextcloud` in
  your user folder by default). A folder elsewhere gets an entry for the folder that holds it, named
  "Nextcloud MyGo - <that folder>"; a folder that maps the whole account, or sits directly on a drive,
  keeps an entry of its own. The 0.1.1 per-folder entries are removed when SyncD next starts each folder.
  The entry goes when the last folder that uses it is removed; the uninstaller keeps an entry another
  profile's folder still uses ([on-demand](on-demand.md#navigation-pane-entry-and-icon)).
- **Tests.** The real-pipe tests give every pipe write a deadline and the `--version` probe a timeout,
  and the tier log keeps the names of tests running when Go's package timeout fires: the v0.1.1
  release run had hung in one of them on ARM64 without saying which.

Known limitations: as for 0.1.1. Not yet verified: the shared entry as Explorer shows it, and an
upgrade from an installed 0.1.1 with the shipped installers.

Versions, checked 2026-11-15: MyGo moved to v0.9.1 (a patch release, no UI migration needed);
unchanged: Nextcloud Desktop v35.0.3 (engine), Nextcloud servers 35.0.3 and 34.0.6 for tests, Go 1.27.4.
Protocol 1.11, Control schema 12 and the 23 upstream patches (fingerprint `CF0C68C10DD7`) are unchanged.

## 0.1.1

On-demand files for Windows, by the user's decisions of 2026-11-14.

- **On-demand files.** Folders keep every remote file as a placeholder that downloads when an
  application opens it (Windows Cloud Files). New folders default to on demand; full files stay
  selectable. The capability is on where Cloud Files runs.
- **Folders added by 0.1.0 switch once, automatically.** SyncD turns their files into in-sync
  placeholders when it starts, without downloading, deleting or uploading anything and without
  writing the journal: files that changed since their last sync and files it cannot open
  stay ordinary until the first cycle makes them placeholders, and a folder that cannot switch (inside
  a folder another app syncs, on a network drive) keeps full files and tries again at every start. The
  folder's row says what happened or why not.
- **Explorer.** Each on-demand folder has a navigation pane entry named "Nextcloud MyGo - <folder>",
  and the sync roots show the Nextcloud icon.
- **Uninstall releases on-demand folders first.** Downloaded files become ordinary files, online-only
  placeholders are deleted locally (the server keeps them), and nothing is removed if a folder cannot be
  released. Full-file folders, journals, accounts and settings stay.
- **Two fixes found by acceptance.** A local deletion in an on-demand folder never reached the server (the folder stayed in `SYNC_FAILED`): patch 0020 lets SyncD carry upstream's restart flag between cycles, and a restarted cycle is no failure. An ordinary sparse file was read as an online-only placeholder and was deleted locally or not uploaded: patch 0021 requires the placeholder's recall flag, and sparse files convert like any other ([on-demand](on-demand.md#local-deletions-and-sparse-files)).
- **First-cycle race.** While an on-demand folder's first cycle runs, another process can ask Cloud Files for the directory listing; the listing creates the placeholders first and the cycle used to end as `SYNC_FAILED`. SyncD now recognizes this (the placeholder holds the same server file ID) and reports a restarted cycle, excused once in a row ([on-demand](on-demand.md#local-deletions)).
- **Same-second ETag handled.** Nextcloud 35.0.3 can keep a file's ETag when it is rewritten twice within one second, so a file also edited locally could replace newer server content. Patch 0022 treats a different server size under an equal ETag as a server change: the file is downloaded, or becomes a conflict copy when it was also edited locally. Still undetectable: a same-size rewrite within one second, and a rewrite on a server whose parent folder also keeps its ETag ([on-demand](on-demand.md#known-risks)).
- **Listing identity.** Patch 0023 stores the file identity of placeholders created by the Cloud Files listing exactly, without the bytes read past the buffer ([upstream](upstream.md#nextcloud-desktop)).
- Protocol 1.11 and Control schema 12 (the conversion state of each folder). Upstream patches 0020 to 0023 added (23 in all, fingerprint `CF0C68C10DD7`).

Known limitations:

- Downgrade: 0.1.0 refuses a schema 12 database. Remove the folders in 0.1.1 first, then reinstall 0.1.0.
- Uninstall handles only the running profile, and a Windows registration with no folder behind it (for
  example after the Control DB was lost) blocks it, with no remedy in the app yet.
- Thumbnails and lock or share overlays in Explorer need upstream's shell extension, which is not
  built.
- Not yet verified: the shipped installers and executables against a server (installing over a real
  0.1.0, the uninstaller's release of on-demand folders); SyncD's own navigation entry and icon in Explorer;
  behavior where Cloud Files is unavailable; conversion timing at 10,000 and 100,000 files in the real
  daemon ([platform notes](platform-notes.md#further-011-evidence)).
- The 0.1.0 limitations otherwise remain.

Versions, checked 2026-11-14 and unchanged: Nextcloud Desktop v35.0.3 (engine), Nextcloud servers
35.0.3 and 34.0.6 for tests; Go 1.27.4; MyGo v0.9.0. Qt and OpenSSL as recorded in `build-lock.json`.

## 0.1.0

The first release: a test build for Windows 11, one per-user installer per architecture (x64 and
native ARM64).

- **One account, several addresses.** Each account can have several trusted addresses of the same
  server (internet, home network, VPN). An address serves the account only after its server, its
  TLS certificate and its folder namespace are verified. SyncD picks the address automatically, or
  keeps the one you fix, and switches only between sync cycles, all folders of the account together.
  A sign-in or certificate failure blocks an address; no score overrides it.
- **The Nextcloud Desktop engine.** Discovery, reconcile, propagation and the journal are upstream
  Nextcloud Desktop's, with 19 small patches, in SyncD, a background process of the current user.
  The interface (Go and MyGo) talks to it over a local Named Pipe, protocol 1.10; closing the
  window never stops sync.
- **File safety.** Deletion protection holds large or unusual deletions for your review. An
  unconfirmed upload, move or deletion is recovered by rediscovery; an unreachable server or an
  unreadable folder never reads as empty. A modification cut mid-transfer leaves the server's
  previous version in place (it is sent as a chunked upload). A local rename whose move fails on
  the network stays renamed and is sent again.
- **Several accounts**, each with several folders; signing in through the browser; renewal and
  revocation of the app password; a full server or a slow one each reported as such.
- **The interface:** Overview, Accounts & folders, Network, Activity with the deletion review,
  Settings, the tray and its flyout; English and Simplified Chinese.
- **Installation and updates:** per-user installers that upgrade in place and check that every
  binary matches the architecture. In-app updates install only an archive signed with the
  project's update key; they are off until turned on in Settings.

Known limitations:

- On-demand files are built but not offered (`virtualFiles`).
- The installers are not Authenticode-signed, so Windows SmartScreen warns on the first install.
- Tested on one native ARM64 machine. x64 binaries passed their tests under emulation there; the x64
  installer has not run on x64 hardware.
- Not shown: a real sleep and resume (simulated only), a 24-hour run (replaced by a 1-hour
  accelerated soak), strict VPN egress, a second Windows session or user, end-to-end encrypted
  folders, drive-letter reuse by another volume, and a journal restored by hand. Start at sign-in
  is checked after the release.
- Deletion protection counts each sync cycle on its own: deletions spread over several cycles are
  not added up.
- A safety block (a changed certificate, a server that is not the expected one) stays until SyncD
  restarts.
- On the test machine, Windows Credential Manager lost updates when several processes wrote to it
  at the same moment. SyncD's own writes never overlap, but another program writing at that moment
  could make an account ask you to sign in again.
- One access violation in SyncD during a 20-minute test run was not reproduced in about five hours
  of later runs and is not explained.
- macOS is not part of this release.

Versions: Nextcloud Desktop v35.0.3 (engine), tested against Nextcloud server 35.0.3, 35.0.2 and
the previous major 34.0.6; Go 1.27.4; MyGo v0.9.0; Qt 6.12.0; OpenSSL 3.6.5.

## Development of 0.1.0

- Release readiness (2026-11-13): patch 0019 keeps a local rename whose MOVE got no answer; the
  pipe frees its instance when a client vanishes; the uninstaller removes the settings folder under
  `%APPDATA%` (Go's `os.RemoveAll` failed there on this Windows build). A real cycle's renames and
  deletions showed in the installed interface's Activity, and the user enabled `fullSync` for engine
  builds. Tests: P09 runs 20 seeds (the CI x64 runner hit the 60 s limit), and the tests that use
  the Windows credential store no longer run in parallel (concurrent writes lose updates). Go
  1.27.4 / MyGo v0.9.0 / Desktop v35.0.3 checked, unchanged; the test server moved to v35.0.3
  (previous major v34.0.6), both passing the server tier on ARM64.

- Multi-account and protocol 1.9 (2026-11-12): several accounts (`multiAccount` after a real 2×2
  run), account removal that never waits on a stuck switch, credential renewal that reconciles with
  a full quota and retries a refused reload instead of stopping SyncD, a full quota that retries
  instead of freezing its folder, separate reach and metadata deadlines so a slow server is not
  unreachable, `daemon.prepareUpdate`, `--version`, DLL loading limited to the install folder.
  Control schema 11. The interface shows them; the display name is Nextcloud MyGo. Per-user
  packages per architecture with a PE architecture check (ARM64X Visual C++ runtime accepted by the
  user). Test tiers: fast about 37 s per architecture, server about 7–8 min on ARM64 with its own
  container. Server tier passed against 35.0.2 and the previous major 34.0.5 on ARM64. Go 1.27.4 /
  MyGo v0.9.0 / Desktop v35.0.3 / server v35.0.2 checked, unchanged. Committed and pushed to
  `origin`; no tag.

- Windows on-demand files (M6, 2026-11-12): upstream's CFAPI plugin serves on-demand folders through
  SyncD; patch 0017 (plugin without shell extension, endpoint-independent sync-root identity, no
  unregistered handler classes, a request gate for the switch boundary). Protocol 1.8 adds the
  folder `mode`; Control schema 10 stores it. Real on-demand runs against server 35.0.2 passed on
  native ARM64 and emulated x64; `virtualFiles` stays `false`. Go 1.27.4 / MyGo v0.9.0 / Desktop
  v35.0.3 / server v35.0.2 checked, unchanged. No commit, tag or push.

- Reliability package (2026-11-11): fresh sixteen-patch upstream builds with the full suite on
  both architectures; real lost-reply recovery for a MOVE and a DELETE of existing entries and for
  a chunk session's final MOVE; process kills at five durable switch stages with restart recovery;
  real file-safety cases; a chunk session above 4 GiB on native ARM64. Control schema 9 lets a
  restarted daemon send a new login's held revocation once. Protocol 1.7 and the sixteen patches
  are unchanged; `fullSync` and `endpointAutoSwitch` stay `false`. Go 1.27.4 / MyGo v0.9.0 (moved
  by the interface work; `migrate-ui` reported no changes) / Desktop v35.0.3 (checked, unchanged) /
  server v35.0.2 (previous major v34.0.5; checked, unchanged). No commit, tag or push.

- LoginFlow classifies 403/423/429 with the shared metadata rules, gates requests behind a
  confirmed server delay, never extends its 20-minute validity and keeps an acquired password owned
  while its revocation is throttled. A successful half-open probe no longer fails a verified switch
  onto a recovering address. Shared rebuild: 21/21 CTest targets and real Go↔C++ entrypoints on
  native ARM64 and emulated x64; the real active-transfer fixture (upload fault, download fault,
  withheld PUT acknowledgement) passed on both against server 35.0.2. Chunking-v2 sessions are admitted across origins: test-only upstream patch 0016 and a real
  112 MiB upload interrupted in its second chunk, resumed without resending the first chunk on both
  architectures against an isolated server 35.0.2. Protocol 1.7 and Control schema 8 are unchanged;
  sixteen patches. Go 1.27.3 / MyGo v0.8.3 / Desktop v35.0.3 / server v35.0.2 (previous major v34.0.5)
  checked again on 2026-11-09, unchanged; `origin` only, fetch 0/0. No commit, tag or push.

- Protocol 1.7 adds explicit startup availability and folder reasons. Control schema 8 durable
  account-throttle integration is in progress and not yet accepted. Shared startup suites and actual
  Go↔C++ entrypoints passed on both architectures; bounded 32-receipt
  diagnostic shutdown passed isolated regression, awaiting final shared reruns. Real independent
  instance N02 passed on both architectures with process-local CA trust and owned-resource cleanup.
  Active-transfer withheld-acknowledgement and metadata-constraint fixes remain unfinished. No new
  upstream patch. On 2026-11-09 Go 1.27.3 / MyGo v0.8.3 / Desktop v35.0.3 / server v35.0.2
  (previous major v34.0.5) checked, unchanged. Product remains 0.1.0; no commit, tag or push.

- Protocol 1.6 / Control schema 7 connect durable selection policy, network events/probes, failed-target
  fresh-epoch recovery, aggregate activity and local sanitized diagnostics. Patch 0015 preserves headless
  capability updates. Both consuming suites passed 14/14; final real cross-origin transfer acceptance and
  serial upstream reruns remain pending. Go 1.27.3 / MyGo v0.8.3 / Desktop v35.0.3 / server v35.0.2
  (previous major v34.0.5) checked, unchanged. No release bump, tag or push; remote remains `origin` only.

- Protocol 1.5 / Control schema 6 add account-preserving reauthentication, reserved native-vault
  candidate/backup slots, restart-safe rollback/cleanup and same-origin runtime reload. Final ARM64 and
  emulated x64 contracts, real consent/renewal/restart uploads, original journals and cleanup passed.
  The nested cancellation/replacement lifetime regression reproduced `0xC0000005` before the local
  session-lease fix and passed on both architectures afterward. Fresh upstream suites passed 96/96
  per architecture, excluding startup registration. Automatic switching and full fault recovery remain open.
  Go 1.27.3 / MyGo v0.8.3 / Desktop v35.0.3 / server v35.0.2 (previous major v34.0.5) checked, unchanged.
  No upstream patch or release version change; configured remote remains `origin` only, fetch 0/0.

- Protocol 1.4 connects manual account-wide switch acceptance and new-epoch reconciliation; interrupted
  operations recover through fresh verification of the committed origin. Both architecture real-daemon
  roundtrips, paused-reconciliation restart/process-kill recovery and original-journal identity checks
  passed. Active-transfer/uncertain-write fault acceptance remains open. No new upstream patch or release bump.
- Go 1.27.3, MyGo v0.8.3, Desktop v35.0.3, server v35.0.2 and previous-major server v34.0.5 checked,
  unchanged on 2026-11-08. Only `origin` is configured; fetch found zero commits ahead/behind.

- Control schema 5 adds transactional switch intent/epoch storage and restart gates; protocol remains
  1.3. Both architecture contract suites and schema-change real-daemon regressions passed. Runtime
  activation through IPC and complete switching/recovery acceptance remain unfinished.

- Latest follow-up check: Go 1.27.3, Desktop v35.0.3 and server v35.0.2 checked, unchanged;
  previous supported server major is v34 (latest stable v34.0.5). MyGo upgraded to v0.8.3;
  migration preview required no source changes. Patches 0011–0013 add observable journal commit
  failure, headless account lifetime and corrupt-journal preservation; the combined upstream suites
  passed on ARM64 and emulated x64. Patch 0014 fixes completed-download resume cleanup; ARM64
  focused and real alternate-address adapter acceptance passed, with combined acceptance in progress.

- 2026-11-07: protocol 1.3 and Control schema 4 connect alternate-origin staging/consent and
  read-only namespace verification. Go 1.27.3, MyGo v0.8.1 and Desktop v35.0.3 checked, unchanged;
  latest stable server tag remains v35.0.2. Switching remains disabled.

- Upstream check on 2026-11-06: Go 1.27.3 and Desktop v35.0.3 checked, unchanged;
  MyGo upgraded to v0.8.1. The UI migration preview required no source changes.

- Connected SyncD foundation: durable pause/operation receipts, authenticated local pipe, Go client,
  default frontend connection and standalone epoch/quiescence switch guards. Login/full sync remain disabled.
- Upstream check on 2026-11-05: Go 1.27.3 and MyGo v0.7.4 unchanged; Desktop snapshot advanced to
  v35.0.3. Its native ARM64 engine passed the isolated basic real-server fixture and cleanup against
  server 35.0.2; full acceptance remains pending. Prior v35.0.2 engine evidence is historical.

- M0 started: unmodified Desktop v35.0.2 submodule and audit-input build record; Go 1.27.3
  and MyGo v0.7.4 checked, unchanged. Native engine builds and sync acceptance are pending.

- Repository scaffold: working conventions (`AGENTS.md`), the plan (`PLAN.md`), mirrored
  documentation, the documentation mirror check and the Go module.
- The interface against sample data: main window (Overview, Accounts & folders, Network,
  Activity with the deletion review), Add an address, first-run setup, Settings, tray and
  flyout, close to the tray, open at sign-in, signed self-update; English and Simplified
  Chinese; `internal/syncd` with the Mock standing in for SyncD.
- Go, MyGo and Nextcloud follow their latest releases instead of being pinned. Latest on
  2026-11-03: Go 1.27.3, MyGo v0.7.4, Nextcloud Desktop v35.0.2.
