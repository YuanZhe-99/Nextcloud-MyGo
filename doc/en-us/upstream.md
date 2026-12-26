# Upstream contracts

Nextcloud MyGo tracks the latest stable releases of Nextcloud Desktop, Nextcloud Server, Go, and MyGo, pairing them with a recorded native C++/Qt dependency prefix (`build-lock.json`). This document summarizes the upstream contracts and platform behaviors that shape SyncD and the Windows/macOS packaging pipeline, together with the recorded patch set under `patches/nextcloud/`.

## Nextcloud Desktop

`third_party/nextcloud` tracks the unmodified upstream release tag (`v35.0.7`). SyncD links `libsync` and `csync` directly in-process (plus `nextcloudsync_vfs_cfapi` on Windows) without building or shipping upstream's Qt Widgets/QML desktop GUI.

| Upstream Contract | Architectural Consequence in Nextcloud MyGo |
|---|---|
| `BUILD_GUI=OFF` skips upstream GUI executables and CTest targets, while `src/libsync` still links Qt `Core`, `Network`, `Sql`, `Xml`, `WebSockets`, `Gui`, `Svg`, `Widgets`, `Core5Compat`, `Qt6Keychain`, `KF6Archive`, `OpenSSL`, `libp11`, `SQLite`, and `zlib` | Engine builds (`-Mode engine`) and full upstream test builds (`-Mode tests`, with `QT_QUICK_CONTROLS_STYLE=Universal` on Windows) are configured and verified as distinct build trees; all required Qt and native libraries are staged and architecture-checked per platform. |
| `SyncEngine` enforces process-wide `s_anySyncRunning` serialization and emits `finished` in `finalize()` before deferred `deleteLater` cleanup completes | `Scheduler` runs one `SyncEngine` cycle at a time across accounts (`INV-01`), and `EngineAdapter` explicitly destroys the engine and drains deferred discovery/reply destruction before releasing the journal or reporting quiescence (`INV-05`). |
| Stock `SyncJournalDb` naming, `Account`, and `HttpCredentials` derive filenames and keychain entries from the server URL | SyncD passes explicit `journals/<folder-id>.sqlite` paths, stores credentials under UUID-based OS vault keys, and switches addresses by retiring the old `Account` epoch and binding a fresh one (`INV-02`, `INV-06`). |
| `Account::create()` retains strong reference cycles through `ClientSideEncryption::_account` and `OcsUserStatusConnector`, and `setCapabilities()` re-triggers interactive status/push services | Patches `0012` and `0015` keep headless accounts free of user-status, push, and client-status services, and `EngineAdapter` clears the unused `ClientSideEncryption` reference on teardown so retired accounts and `QNetworkAccessManager` objects destroy deterministically. |
| `aboutToPropagate` has no built-in abort branch, `handleMassDeletion` bypasses prompts in CLI mode, and `promptUserBeforePropagation` (`cancelSyncOrContinue(true)` cancels) uses deferred deletion | Patch `0010` honors pre-propagation aborts before `OwncloudPropagator` construction, and SyncD implements its own digest-bound, one-use bulk-deletion gate across all folders (`INV-13`). |
| `SyncJournalDb::commitInternal` logs failed SQLite commits without surfacing sticky status across `close()`, and `SqlDatabase::openHelper` can recreate corrupt databases | Patch `0011` exposes sticky `hasCommitError()` state across close/reopen, and patch `0013` disables automatic recreation for sync journals so corrupt journals fail closed byte-for-byte (`INV-02`). |
| `PropagateDownloadFile::updateMetadata` deleted an empty encrypted-filename key instead of the plaintext download key on completion | Patch `0014` deletes the exact resume key written by `setDownloadInfo` so completed downloads leave no stale `DownloadInfo` rows blocking cross-origin switches (`INV-09`). |
| `PropagateRemoteMove::slotMoveJobFinished` reverts local renames on any failed `MOVE` (including transient network drops) | Patch `0019` preserves local renames and the old journal record when `MOVE` receives no server answer or `502`/`503`/`504`, retrying via inode pairing on the next cycle while still reverting explicit `4xx`/`500`/`507` server refusals ([engine.md](engine.md#completion-and-safety)). |
| Upstream files carry `GPL-2.0-or-later` alongside permissive file-level SPDX headers | Nextcloud MyGo ships under `GPL-3.0`, preserves upstream headers intact, and bundles complete license texts, `SOURCE.txt`, and `patches/nextcloud/` in every release ([third-party.md](third-party.md)). |

### Recorded patch inventory

`build-lock.json` lists the 23 active patches in `patches/nextcloud/` in application order with SHA-256 verification.

| Patch(es) | Purpose |
|---|---|
| `0001`–`0004` | Headless & multi-config build hygiene: gate CFAPI/shell targets cleanly when `BUILD_GUI` or `BUILD_SHELL_INTEGRATION` is off, generate Windows icon headers, and resolve multi-config test header paths. |
| `0005` | Join local discovery worker threads before their borrowed VFS instance is destroyed on timeout/teardown. |
| `0007`–`0009` | Upstream test isolation: locate multi-config CLI binaries, isolate provisioning test profiles from host configs, and isolate Shell IPC test pipe names. |
| `0010`–`0015` | SyncD engine contracts: pre-propagation abort (`0010`), sticky journal commit-failure observation (`0011`), headless `Account` creation and capability updates (`0012`, `0015`), corrupt-journal byte preservation (`0013`), and completed download-resume row cleanup (`0014`). |
| `0016` | Upstream regression test proving cross-origin `chunking-v2` session resume and lost-final-`MOVE` checksum adoption without library changes. |
| `0017` | Build standalone Windows `BUILD_CFAPI_VFS` plugin without Explorer shell-extension DLLs, use endpoint-independent `syncRootAccountId`, omit unregistered COM handler CLSIDs, and expose `refuseNewRequests` / `hasRequestsInFlight` switch gates. |
| `0018`–`0019` | Data safety under network faults: force `chunking-v2` uploads when replacing existing server files (`0018`), and preserve local renames across unanswered/gateway-error `MOVE` requests (`0019`). |
| `0020`–`0023` | Windows Cloud Files & server ETag correctness: carry `_restartedSyncAfterDiscovery` across per-cycle engines (`0020`), require `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` + cloud reparse tag so NTFS sparse files sync normally (`0021`), detect server size changes under identical same-second ETags (`0022`), and fix out-of-bounds `FileIdentity` length in on-demand directory listings (`0023`). |
| `0024` | Skip identical server data fingerprints and avoid advancing the journal's `last_sync` on successful read-only cycles. The first timestamp, journal mutations and failed cycles retain the upstream write path. |

### Modern cloud-file frameworks

On **Windows**, `src/libsync/vfs/cfapi` (`VfsCfApi`, `HydrationJob`, `CfApiWrapper`) powers on-demand folders ([on-demand.md](on-demand.md)):

- **Endpoint-independent sync roots & safe unregistration**: Patch `0017` keys sync roots by immutable account UUID rather than `user@host`, omits unregistered shell-extension CLSIDs, and lets SyncD unregister individual roots via `CfApiWrapper::unregisterSyncRoot` without calling `unregisterFolder` (which would delete shared `HKCU` shell-extension classes belonging to an official client installation).
- **Hydration callback threading**: Cloud Files invokes hydration and directory-population callbacks on worker threads that block in a local event loop while marshaling work onto the VFS/control thread. `Vfs::refuseNewRequests` and `Vfs::hasRequestsInFlight` (`patch 0017`) allow SyncD to drain active callbacks safely before retiring an account epoch.
- **In-place full-file conversion**: Stock `SyncEngine::switchToVirtualFiles` converts files with empty metadata items; SyncD instead performs its own read-only journal pass (`OnDemandRoot::convertExisting`) so directories and unchanged files receive exact server `fileId` identities, leaving remaining plain files to upstream's download-free `UPDATE_METADATA` discovery repair ([on-demand.md](on-demand.md#automatic-conversion-of-full-file-folders)).
- **NTFS sparse files vs. dehydrated placeholders (`patch 0021`)**: Windows Cloud Files distinguishes dehydrated placeholders from hydrated or ordinary NTFS sparse files via cloud reparse tags and `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS`:

| File State on NTFS | File Attributes | Reparse Tag | CF Placeholder State |
|---|---|---|---|
| Dehydrated online-only placeholder | `0x00401620` | `0x9000401A` | `0x39` (`PARTIAL`) |
| Pinned placeholder awaiting hydration | `0x00481620` | `0x9000401A` | `0x39` (`PARTIAL`) |
| Hydrated in-sync placeholder | `0x00000420` | `0x9000601A` | `0x09` (`IN_SYNC`) |
| Converted NTFS sparse file with local content | `0x00000620` | `0x9000601A` | `0x09` (`IN_SYNC`) |
| Plain NTFS sparse file (non-placeholder) | `0x00000220` | `0` | `0` |

- **Per-cycle discovery restarts (`patch 0020`), Explorer sidebar entries & listing identities (`patch 0023`)**: SyncD carries `_restartedSyncAfterDiscovery` across per-cycle engines ([engine.md](engine.md#local-deletions-in-on-demand-folders)), writes per-user `HKCU` navigation-pane entries backed by `shell32.dll` ([on-demand.md](on-demand.md#navigation-pane-entry-and-icon)), and accepts both exact UTF-8 `fileId` bytes (`patch 0023`) and NUL-terminated UTF-16 conversion identities in `OnDemandRoot::holds` ([on-demand.md](on-demand.md#local-deletions)).

On **macOS**, upstream's `NextcloudFileProviderKit` (`shell_integration/MacOSX/`) couples networking, App Group storage, and Apple Developer Program entitlements outside `libsync`'s single-writer journal model; SyncD therefore keeps `virtualFiles: false` on macOS and uses full-file synchronization.

## Nextcloud server APIs

| Server Behavior | Consequence in SyncD |
|---|---|
| **Login Flow v2** (`/index.php/login/v2`) authenticates in the system browser and issues a per-client app password | SyncD owns the polling session and stores the issued app password directly in the OS credential store; the UI never sees credentials. |
| **WebDAV `oc:id` vs. `oc:fileid`**: `oc:id` embeds the server instance namespace, whereas `oc:fileid` is unique only within one server | Namespace verification (`backend/namespace.*`) always compares full `oc:id` identifiers across account and folder roots (`INV-04`). |
| **Idempotent discovery after lost write replies**: `MOVE` preserves `oc:fileid`, and `chunking-v2` final `MOVE` replies only after server assembly | Unconfirmed writes are never replayed; full remote discovery reconciles renamed entries by `oc:fileid` and assembled uploads by content checksum (`INV-08`). |
| **In-place single-`PUT` overwrites**: Nextcloud overwrites existing target files directly on single `PUT` (without a `.part` staging file), leaving a truncated file if interrupted mid-body | Patch `0018` sends every nonempty modification of an existing server file via `chunking-v2` so server assembly happens atomically at final `MOVE` ([engine.md](engine.md#completion-and-safety)). |
| **Unavailable `files_external` mounts**: Missing external backing storage disappears from parent `PROPFIND` responses or lists as empty (`207` with zero members) | SyncD aborts any cycle that would delete a journal-recorded mount point (`M`) or all of its descendants (`DISCOVERY_INCOMPLETE`, `INV-07`). |
| **Sub-second `ETag` reuse**: Two writes to the same file within one second on Nextcloud 35 can return an identical `ETag` | Patch `0022` treats a server byte-size change under an equal `ETag` as a remote modification (excluding directories and E2EE items; [on-demand.md](on-demand.md#known-risks)). |

## Qt

| Behavior | Consequence in SyncD |
|---|---|
| **Native Windows ARM64, Windows x64, and macOS ARM64 SDKs (`Qt 6.12.0`)** | Bootstrapped from official SHA-1-verified archives; on Windows ARM64, host build tools (`moc`, `rcc`) run at build time only and are never shipped, while macOS universal frameworks are thinned to pure `arm64`. |
| **HTTP `CONNECT` proxy tunnel drops without an HTTP response** leave `QNetworkAccessManager` body-bearing requests (`PROPFIND`) waiting until transfer timeout across subsequent requests | SyncD resets the account's `QNetworkAccessManager` (`resetNetworkAccessManager()`) after every unsuccessful sync cycle ([engine.md](engine.md#completion-and-safety)), and fault-injection test relays return explicit `503` refusals ([development.md](development.md#test-tiers)). |

## MyGo

| Behavior | Consequence in Nextcloud MyGo |
|---|---|
| **Native `windows/arm64`, `windows/amd64`, and `darwin/arm64` targets** | Both UI and platform helpers compile natively without x64 emulation or WebKit/Electron dependencies. |
| **Go `tool` directive (`go tool mygo …`)** | Toolchain version tracks `go.mod` deterministically across developer machines and CI. |

## Go

| Behavior | Consequence in Nextcloud MyGo |
|---|---|
| **`os.RemoveAll` under Windows `AppData`**: Opens subdirectories with `OBJ_DONT_REPARSE`, which can fail with `STATUS_REPARSE_POINT_ENCOUNTERED` (`too many levels of symbolic links`) on non-empty top-level directories directly beneath `%APPDATA%` or `%LOCALAPPDATA%` on recent Windows 11 builds | Both the Windows uninstaller (`packaging/windows/setup`, `removeTree`) and real-daemon test cleanup (`internal/testprofile.Remove`) traverse and delete directories bottom-up via `os.Remove`. |

## Windows

| Behavior | Consequence in Nextcloud MyGo |
|---|---|
| **Concurrent multi-process `CredWriteW` / `CredDeleteW` calls**: Simultaneous writes across multiple processes to Windows Credential Manager can occasionally drop updates | SyncD serializes all credential writes for its profile on its single control thread; CTest suites exercising Windows Credential Manager share a single `RESOURCE_LOCK` (`backend/CMakeLists.txt`) so parallel test processes never race each other. |
