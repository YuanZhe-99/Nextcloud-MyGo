# URL usage audit

Because Nextcloud MyGo binds a single account to multiple verified HTTPS addresses of the same Nextcloud server, SyncD audits and constrains every network request surface inside upstream `libsync` (`third_party/nextcloud`) so credentials never leak across origins, redirects never escape approved paths, and sync journals recover cleanly after switching addresses.

## Scope

All source paths below are relative to `third_party/nextcloud` (Nextcloud Desktop `v35.0.7`). SyncD enforces these boundaries in `backend/` (`OriginBoundAccessManager`, `LoginFlow`, `EngineAdapter`, `RequestLifetime`, `resume_context.*`) augmented by targeted upstream patches recorded in `build-lock.json` ([upstream.md](upstream.md)).

## Request surfaces

| Upstream Surface | Upstream Behavior | SyncD Enforcement & Safety Contract |
|---|---|---|
| **Credential injection** (`src/libsync/creds/httpcredentials.cpp`) | Attaches HTTP Basic `Authorization` unless `DontAddCredentialsAttribute` is set, without checking destination origin consent | `OriginBoundAccessManager` validates exact approved `https://` scheme, host, port, and installation path prefix before injecting credentials, strips any embedded URL userinfo, and rejects unapproved destinations (`INV-03`). |
| **HTTP redirects** (`src/libsync/abstractnetworkjob.cpp`) | Resolves relative `Location` headers and strips `Authorization` across host/port changes, while allowing caller-specified redirect policies | SyncD forces manual redirect handling across login, metadata, and `libsync` managers and treats unexpected cross-origin or HTTP-downgrade `3xx` redirects on active endpoints as untrusted (`ENDPOINT_UNTRUSTED` security quarantine). |
| **Network logging** (`src/libsync/accessmanager.cpp`) | Logs full request URLs and selected response headers to Qt logging categories | SyncD suppresses/redacts upstream network logging and keeps HTTP/1.1 framing enabled so neither signed query strings, headers, nor secrets enter logs or diagnostic bundles. |
| **Remote `MOVE`** (`src/libsync/propagateremotemove.cpp`) | Constructs WebDAV `Destination` headers from the active runtime DAV base URL and relative target path | Verified across root and subpath (`/nc/`) installations and Unicode names; patch `0019` preserves local renames across transport interruptions, and lost `MOVE` replies recover via `oc:fileid` rediscovery without duplicate replay (`INV-08`). |
| **Chunked upload v2** (`src/libsync/propagateuploadng.cpp`) | Creates relative transfer sessions (`MKCOL`), uploads chunks, and finalizes via `MOVE` with `Destination` | Patch `0018` routes existing-file modifications through chunking v2 to prevent in-place server truncation; chunk URLs derive relative to the active epoch's account, and interrupted sessions or lost final-`MOVE` replies resume/adopt across origins by chunk listing and content checksum (`patch 0016`, `INV-08`, `INV-09`). |
| **Direct download** (`src/libsync/propagatedownload.cpp`) | Can branch to a server-supplied direct-download URL with optional `Cookie` headers | Cross-origin direct-download shortcuts stay disabled so file transfers remain strictly inside the approved, TLS-verified Nextcloud origin (`INV-03`). |
| **Journal resume tables** (`src/common/syncjournaldb.h`) | Persists `DownloadInfo`, `UploadInfo`, and `PollInfo` (`PollInfo` stores an endpoint-bound URL consumed before normal discovery) | Before rebinding across origins, `resume_context.*` reads `journals/<folder-id>.sqlite`. It admits relative ETag downloads (patch `0014`), checksummed single-`PUT` and checksummed `chunking-v2` rows, and blocks `PollInfo` URLs or legacy `v1` chunk rows (`RESUME_CONTEXT_UNSUPPORTED`) without editing or deleting the journal (`INV-02`, `INV-09`). |
| **WebDAV `207 Multi-Status`** (`src/libsync/networkjobs.cpp`) | Parses `href`, `oc:id`, `oc:fileid`, `ETag`, permissions, and per-property `propstat` statuses | Namespace checks (`backend/namespace.*`) validate full instance-scoped `oc:id` values, distinguish `403`/`423`/`429` constraints from identity mismatches, detect vanished `files_external` mounts (`DISCOVERY_INCOMPLETE`), and catch same-second different-size rewrites (`patch 0022`). |
| **Login Flow v2 & OCS capabilities** | Stock GUI couples account URLs, keychain keys, user-status polling, and server branding | SyncD runs its own origin-locked `LoginFlow`, stores secrets under UUID vault references, and filters OCS capabilities per epoch to sync-only fields in headless mode (`patches 0012`, `0015`). |
| **Push / WebSocket & signed user links** | Optional `pushNotifications` WebSocket connector and browser sharing/avatar links | Kept disabled in SyncD's headless account runtime so background sockets cannot outlive an endpoint epoch (`INV-06`), and server-returned links never grant credential origin approval. |

## Origin and redirect enforcement

1. **Zero implicit origin trust**: Every network manager belongs to a single account epoch and a single user-approved `(scheme = https, host, port, basePath)` tuple. Requests outside that prefix fail immediately before leaving the process.
2. **No redirect credential or body forwarding**: Neither `LoginFlow`, `probeEndpoint`, nor `OriginBoundAccessManager` follows automatic redirects. Redirect responses on an approved endpoint trigger `ENDPOINT_UNTRUSTED` quarantine rather than forwarding WebDAV request bodies or credentials to a secondary host.
3. **Zero secret leakage**: Automated real-server revocation and diagnostic scans (`R22`) verify that no password, app password, `Authorization` header, poll token, local path, or filename appears in `control.sqlite`, daemon stderr/logs, or `diagnostics.export` bundles.

## Cross-origin transfer recovery

Switching an account to another verified address separates **old-epoch drainage** from **new-epoch reconciliation**:

- **Drainage & commit**: SyncD waits for all active `QNetworkReply` objects, `QNetworkAccessManager` instances, and Cloud Files hydration callbacks on the retiring epoch to finish and destroy, verifies `SyncJournalDb` had no sticky SQLite commit failure (`patch 0011`), and checks `resume_context.*` read-only.
- **Portable resume classes**:
  - *Resumable downloads*: Relative local `.~` temporary paths with a nonempty `ETag` (`GETFileJob` validates `ETag`, `Content-Range`, and byte length on the new origin).
  - *Uncertain single-`PUT` uploads*: `transferid = 0`, `chunk = 0`, nonnegative size, positive `modtime`, and a nonempty content checksum (remote discovery compares server checksums before deciding whether the write already landed).
  - *Chunked uploads (`chunking v2`)*: `transferid != 0`, `chunk = 0`, matching local file size/`modtime`, and a nonempty content checksum (`PropagateUploadFileNG` lists already uploaded chunks on the target origin via `PROPFIND` and resumes after the last consecutive chunk, or adopts an already assembled file by checksum).
- **Fail-closed fallback**: If a journal contains an endpoint-bound `PollInfo` row, a legacy `v1` chunk index, a malformed relative path, or a corrupt SQLite header (`patch 0013`), cross-origin rebinding refuses with `RESUME_CONTEXT_UNSUPPORTED` or `JOURNAL_ERROR` while keeping the journal untouched byte-for-byte.
