# On-demand files (Windows Cloud Files)

On Windows 11, an on-demand folder represents remote files as lightweight Windows Cloud Files (`CFAPI`) placeholders: File Explorer displays every file's name, byte size, and modification time immediately, and file contents download (hydrate) automatically only when an application opens the file.

SyncD advertises the `virtualFiles` capability whenever it is built with the sync engine, its Control DB state is available, and `OnDemandRoot::available()` confirms that Windows Cloud Files (`CldFlt`) is active on the host. New folders on Windows default to **On demand** (with **Full files** selectable during setup), and existing full-file folders can convert to on-demand placeholders in place without re-downloading ([below](#automatic-conversion-of-full-file-folders)). On macOS, `OnDemandRoot::available()` returns `false` and folders synchronize as full local files.

## Reused upstream code

SyncD loads upstream Nextcloud Desktop's CFAPI VFS plugin (`src/libsync/vfs/cfapi`, `nextcloudsync_vfs_cfapi.dll`) and attaches it to `SyncEngine`. Placeholder creation, hydration, dehydration, pin-state inheritance, and on-demand directory population reuse upstream's tested implementation, adapted for a headless multi-address daemon via patch `0017` ([upstream.md](upstream.md#modern-cloud-file-frameworks)):

- **`BUILD_CFAPI_VFS`**: Compiles `nextcloudsync_vfs_cfapi.dll` without upstream's GUI-coupled Explorer shell-extension DLL. Windows File Explorer natively supplies the Cloud Files status column, cloud/checkmark icons, transfer progress UI, and **Always keep on this device** / **Free up space** context-menu commands (custom Nextcloud lock/share overlays and server thumbnails are omitted).
- **Endpoint-independent sync-root ID (`VfsSetupParams::syncRootAccountId`)**: Replaces `user@host[:port]` in the OS registration key with SyncD's immutable account UUID so switching server addresses never creates duplicate Explorer sync roots.
- **Clean COM registration**: Omits unregistered thumbnail, custom-state, and navigation handler CLSIDs so Windows Explorer never invokes classes belonging to another client installation.
- **Quiescence hooks (`Vfs::refuseNewRequests`, `Vfs::hasRequestsInFlight`)**: Allow SyncD to close hydration/population admission and observe active Cloud Files callbacks draining to zero before switching endpoints or detaching a runtime.

## Registration

`OnDemandRoot` (`backend/platform/windows/`) registers and connects a folder's sync root per binding epoch under:

- **Sync root ID**: `Nextcloud-MyGo!<user SID>!<account ID>!<folder ID>` in `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager` (written per-user via Cloud Files APIs without administrator elevation).
- **Provider & display names**: Provider ID `Nextcloud-MyGo` (distinct from the official client's `Nextcloud!...`) and display name `Nextcloud MyGo - <folder name>`.

Before registering, SyncD verifies that the target directory is a local fixed NTFS folder not already owned by or nested inside another Cloud Files sync root (`FOLDER_OWNED`) and that the `CldFlt` minifilter service is running (returning `UNSUPPORTED_CAPABILITY` / `UNSUPPORTED_FOLDER_MODE` when Cloud Files is unavailable on stripped Windows Server hosts rather than misclassifying unavailability as `FOLDER_OWNED`). For an already-configured on-demand folder whose local root identity matches `control.sqlite`, if Windows cleared its `SyncRootManager` registry entry (for example during an OS feature upgrade) while NTFS still records `Nextcloud-MyGo` as the sync-root provider on that exact directory (`SyncRootFileId`) and no other `SyncRootManager` key claims the path, SyncD automatically restores the `SyncRootManager` registration instead of blocking with `FOLDER_OWNED`. `RootLease(path, true)` admits the folder's own Cloud Files reparse tag and placeholders while continuing to block symlinks, junctions, and third-party placeholders, and avoids enumerating unpopulated virtual directories so preflight scans never trigger recursive self-population.

## Requests and the switch boundary

Hydration and directory-population requests execute within the account's active endpoint epoch using that epoch's origin-bound `QNetworkAccessManager`, guaranteeing credentials only ever reach the approved origin (`INV-03`).

When an account quiesces for an endpoint switch or credential renewal (`INV-05`):
1. SyncD closes every `OnDemandRoot` of that account (`refuseNewRequests`): newly arriving hydration callbacks fail fast while any in-flight hydration finishes like an active transfer.
2. The account reaches quiescence only once both `SyncEngine` cycles and in-flight Cloud Files requests reach zero.
3. Retirement disconnects and destroys the old `OnDemandRoot` (releasing the old `Account`), and rebinding connects a fresh `OnDemandRoot` to the new epoch's `Account` under the exact same OS sync-root registration. While disconnected (or while SyncD is stopped), Windows reports the cloud provider as temporarily unavailable when opening an online-only file — never returning empty/zero-byte content — while already hydrated local files remain readable offline.

## Crash during a hydration

If SyncD terminates unexpectedly mid-hydration, Windows Cloud Files aborts the pending file-open request. Because upstream records hydration completion in `SyncJournalDb` only after the full transfer finishes and verifies, the entry remains marked virtual and online-only; reopening the file after SyncD restarts cleanly re-downloads the complete file from the beginning.

## Automatic conversion of full-file folders

Existing full-file folders on Windows (either upgraded from an earlier full-file database schema or switched via **Use on-demand files** in the folder menu) convert to Cloud Files placeholders in place without deleting, re-downloading, or re-uploading synced content and without rebuilding the sync journal.

`Control::attachFolder` drives the durable conversion state machine (`folders.conversion`: `''`, `pending`, `converting`, `converted`, plus `folders.conversion_reason`):

1. **Eligibility check (`OnDemandRoot::conversionError`)**: Confirms Cloud Files availability, local fixed NTFS support (`UNSUPPORTED_FOLDER_MODE`), and absence of conflicting sync-root ownership (`FOLDER_OWNED`). Ineligible folders remain `full` with `pending` and their reason code, retrying safely on future startups.
2. **Transactional flip**: Eligible folders commit `mode = 'onDemand'` and `conversion = 'converting'` in `control.sqlite` before modifying any filesystem attributes so `RootLease` permits mixed plain/placeholder trees across crash recovery.
3. **Bounded control-thread pass (`Binding::convertExisting`)**: `EngineAdapter` registers and connects the sync root, then runs `OnDemandRoot::convertExisting` before the first sync cycle.
4. **Completion**: On successful attachment, the folder commits `conversion = 'converted'`.

### What the pass converts

`OnDemandRoot::convertExisting` reads `SyncJournalDb` read-only (never mutating journal rows, never deleting or dehydrating local data, and preserving existing pin states):

- **All directories** convert unconditionally (upstream discovery repairs plain files in a Cloud Files root via `UPDATE_METADATA`, whereas directories have no discovery repair path).
- **Synced files** convert within a `3 s` control-thread budget (`EngineAdapter::conversionBudgetMs`, ~2,000 small files on typical hardware) **only** when their on-disk byte size and modification timestamp still match the journal record — ensuring locally modified, not-yet-uploaded files are never marked in-sync where "Free up space" could discard unsynced bytes.
- Converted placeholders receive the journal's exact remote `fileId` and are marked **hydrated and in-sync**. Already converted placeholders, missing paths, excluded names, `.lnk` shortcuts, and delete-pending handles are skipped safely (files held open exclusively by other apps still convert because `convertToPlaceholder` opens handles with zero data-access rights). Any remaining unchanged plain files convert automatically without network downloads via `UPDATE_METADATA` during the first on-demand discovery cycle.

### Crash and rollback

| Interruption Point | State on Restart | Recovery Behavior |
|---|---|---|
| Before transactional mode flip | `full`, `pending` | Retries full eligibility check and conversion on next attach |
| Between mode flip and `converted` | `onDemand`, `converting` | Re-runs `convertExisting` idempotently (skipping already converted placeholders) |
| After `converted` commit | `onDemand`, `converted` | Operates as a standard on-demand folder; never reconverted |

If `EngineAdapter` construction fails while `converting` (for example due to an unreadable journal or locked credentials before any online-only placeholders exist), `OnDemandRoot::unregister` reverts converted placeholders back into ordinary local files without data loss, returning the mapping to `full` + `pending` with the recorded `conversionReason`.

## Availability

Users control folder-level pin states through `folders.setAvailability` (**Folders** tab › folder `⋯` menu; [ipc.md](ipc.md#implementation-scope)), which invokes upstream `Vfs::setPinState` on the sync root and schedules an immediate `FilesystemOnly` local discovery cycle:

- **`alwaysLocal` (Always keep on this PC)**: Pins the tree so discovery downloads all online-only placeholders and keeps future files local.
- **`onDemand` (On demand)**: Sets root pin state to `Unspecified` — currently downloaded files stay on disk while new remote files arrive as online-only placeholders. On a `full` folder, selecting `onDemand` (**Use on-demand files**) triggers the in-place conversion pass above when the folder is idle.
- **`onlineOnly` (Free up space)**: Dehydrates in-sync local files back to online-only placeholders to reclaim disk space.

`EngineAdapter::availability` reads the live root pin state back from Cloud Files on every snapshot projection, so changes made directly on the sync root in Windows File Explorer reflect automatically in the Nextcloud MyGo interface. Converting from full files to on-demand is one-way (**Always keep on this PC** provides full offline retention without unregistering the Cloud Files root).

## Local deletions and sparse files

### Local deletions

- **Carried discovery-restart flag (patch `0020`)**: Preserves upstream `SyncEngine`'s one-time post-deletion discovery restart across SyncD's per-cycle engine instances as a non-failing `Result::restarted` follow-up after `2 s` (`EngineRuntime::restartDelayMs`), ensuring single deletions and user-approved bulk deletions in on-demand folders propagate reliably to the server ([engine.md](engine.md#local-deletions-in-on-demand-folders)).
- **First-cycle concurrent listing race & exact placeholder identity (patch `0023`)**: When File Explorer issues `FETCH_PLACEHOLDERS` during a folder's initial sync cycle, upstream's directory-listing callback populates placeholders before the cycle's own bulk placeholder creation runs. Patch `0023` fixes an out-of-bounds buffer read in `cfApiSendPlaceholdersTransferInfo` (storing the exact UTF-8 `fileId` bytes rather than sizing UTF-8 data as `wchar_t`), while `OnDemandRoot::holds` recognizes both exact UTF-8 `fileId` bytes (created/listed placeholders) and NUL-terminated UTF-16 `fileId` strings (written by `convertToPlaceholder`), allowing `EngineAdapter::excused` to reschedule that benign race once without surfacing a false `SYNC_FAILED` error.

### Sparse files

Stock upstream `VfsCfApi` treated any file carrying `FILE_ATTRIBUTE_SPARSE_FILE` as a dehydrated virtual placeholder, causing ordinary local NTFS sparse files to be deleted locally or skipped during upload. Patch `0021` updates `VfsCfApi::isDehydratedPlaceholder` and `statTypeVirtualFile` to classify a file as a dehydrated placeholder **only** when it carries both a Cloud Files reparse tag and `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` (and is not a directory), allowing NTFS sparse files to synchronize and convert identically to normal files ([upstream.md](upstream.md#modern-cloud-file-frameworks)).

## Navigation pane entry and icon

Synced folders of ready accounts located beneath a common parent directory (`%USERPROFILE%\Nextcloud` by default) — both **On demand** and **Full files** folders whose target directory exists on disk — share a single File Explorer navigation-pane shortcut (`OnDemandRoot::navigationTarget`), named **Nextcloud MyGo** (or `Nextcloud MyGo - <parent>` when the parent folder is not named `Nextcloud`; root-drive or `/` whole-account mappings receive their own entry).

- **Per-user `HKCU` registration**: Computed via a deterministic case-insensitive UUID (`OnDemandRoot::navigationClsid`) and written strictly under `HKCU` (`Software\Classes\CLSID\{clsid}`, `Software\Classes\Wow6432Node\CLSID\{clsid}`, `Explorer\Desktop\NameSpace\{clsid}`, and `HideDesktopIcons\NewStartPanel`) using Windows' built-in `shell32.dll` in-process server so zero third-party DLLs load into `explorer.exe`.
- **Coexistence, profile ownership, and self-healing**: Every registry key carries `ApplicationName=Nextcloud-MyGo` (distinct from the official client's `Nextcloud`), records owning SyncD profile directories under `Explorer\Desktop\NameSpace\{clsid}\Profiles`, and links to each on-demand sync root's `NamespaceCLSID`. `OnDemandRoot::reconcileNavigation` checks all required `HKCU` keys/values (including `System.IsPinnedToNameSpaceTree`, `TargetFolderPath`, and `DefaultIcon` pointing to the running versioned `nextcloud-mygo-syncd.exe,0` which embeds `backend/platform/windows/syncd.ico` as icon resource `0`, enforced by `tools/pkg check`) plus active `SyncRootManager` shell values at startup, on account/folder changes, on network/power resume, and every `60 s`. Healthy entries perform zero registry writes; missing, unpinned, or stale entries are rebuilt automatically and announced to File Explorer via `SHChangeNotify`. When all folders or accounts are removed (including on startup with zero accounts), SyncD automatically unregisters unused `Nextcloud-MyGo` navigation entries and dead `SyncRootManager` ghost keys while preserving entries owned by any other live profile.

## Removal

Removing an on-demand folder (`folders.remove` or account removal) detaches its engine runtime first, opens a temporary non-hydrating Cloud Files connection, enumerates children safely through directory handles without following junctions, converts hydrated files back into ordinary local files, deletes online-only placeholders locally (their contents remain on the server), unregisters the sync root via `CfApiWrapper::unregisterSyncRoot` (never calling upstream's `unregisterFolder`, which deletes shared shell-extension class keys), and cleans up unreferenced `Nextcloud-MyGo` navigation-pane keys. If the local directory was already deleted on a mounted fixed drive (or its NTFS sync-root tag was already removed externally), SyncD directly removes the stale `SyncRootManager` registry key and unreferenced navigation entry so removal completes cleanly without leaving ghost registrations behind. If an existing subdirectory cannot be read or any placeholder handle cannot be released, SyncD preserves the registration for retry rather than leaving broken placeholders behind (`INV-07`). Uninstalling Nextcloud MyGo executes this release sequence across all on-demand folders before removing program binaries ([packaging.md](packaging.md#uninstall)).

## Verification

- **Offline Cloud Files contracts (`SyncDOnDemandContracts`, `SyncDFolderErrorContracts`, `SyncDEngineContracts`)**: Exercise sync-root registration identity, foreign/nested root rejection, switch quiescence gates, both UTF-8 and UTF-16 `OnDemandRoot::holds` file-ID formats, shared navigation-pane CLSID sharing/cleanup, full-file `convertExisting` budgets/rollbacks/sparse files, `availability` pin transitions, and `Result::restarted` scheduling bounds (exiting with CTest skip code `77` only on stripped hosts where `CldFlt` cannot run). Note that shell-registry assertions must run from a standard unpackaged Win32 terminal rather than inside an MSIX-packaged terminal whose virtualized registry view is invisible to `explorer.exe`.
- **Patched upstream & live-server suites (`tools/test-cfapi-upstream.ps1`, `tools/test-ondemand.ps1`)**: Run upstream `SyncCfApiTest` (verifying zero leftover `OC-TEST` roots or shell keys) and full end-to-end disposable-server lifecycles covering placeholder listing, hydration on open, dehydration, pin-state changes, switch quiescence during active hydration, mid-hydration process kill/restart, full-file folder conversion, online-only single and bulk-protected deletions, directory moves, NTFS sparse-file sync/conflicts, and clean unregistration.

## Known risks

- **Sub-second server rewrites (`patch 0022`)**: Nextcloud Server can reuse the same HTTP `ETag` when a file is overwritten twice within the same second. Patch `0022` treats any server size mismatch under an identical `ETag` as a remote modification (excluding directories, E2EE items, and mangled journal names), preventing local edits from overwriting newer different-sized server files. A sub-second server rewrite that preserves the exact same byte size (or a custom server that fails to advance parent-collection ETags) remains undetectable via standard WebDAV `PROPFIND`.
- **Control-thread bounded nested waits**: SyncD executes bounded nested Qt event loops during `status.php` probes (`8 s`), authenticated metadata/collection reads (`15–30 s`), and `~OnDemandRoot` busy teardown (`60 s`). Every IPC and timer handler re-entering during those waits either refuses concurrent mutations, defers via timer retry, or flags cancellation checked immediately on return, preserving single-writer journal and epoch safety (`INV-01`, `INV-05`).
