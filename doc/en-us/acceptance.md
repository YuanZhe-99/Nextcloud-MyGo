# Acceptance matrix

This matrix defines Nextcloud MyGo's product verification cases across file synchronization, multi-address network trust and switching, daemon lifecycle and IPC safety, and randomized state-machine properties. Automated Go tests, C++ CTest contracts, and real-server integration scripts (`tools/test-*.ps1`, `tools/test-all-macos.sh`) reference these stable case IDs (`S01`–`S21`, `N01`–`N23`, `R01`–`R22`, `P01`–`P09`).

## Reading the tables

| Status | Meaning |
|---|---|
| `verified` | Covered and passing in automated CTest / Go contract suites and, for DAV or server cases, real Nextcloud Server runs (`35.0.4` and `34.0.7`) |
| `verified (simulated)` | Verified via deterministic OS-level process/network simulation where physical hardware state changes (such as physical machine sleep) are not automated |
| `partial` | Core safety contract is verified, while an optional environment permutation (noted under **Boundaries / Notes**) is not automated |
| `unsupported` | Capability is intentionally not advertised or outside current product scope ([Known limitations](#known-limitations)) |

## Basic sync and file safety

| Case | Contract | Automated Coverage | Status | Boundaries / Notes |
|---|---|---|---|---|
| `S01` | Initial bidirectional sync & zero DAV content transfers on unchanged follow-up cycles | `tools/test-upstream.ps1`, `tools/test-login.ps1` | `verified` | Request-level zero-GET/PUT check |
| `S02` | Bidirectional file modifications reusing a stable endpoint-independent sync journal | `syncd_engine_acceptance`, `tools/test-login.ps1` | `verified` | — |
| `S03` | Concurrent local & remote edits preserve both file versions and surface a `conflict` decision | `syncd_engine_acceptance`, `internal/gui` conflict resolution tests | `verified` | — |
| `S04` | File & directory renames/moves preserve server `oc:fileid` without re-uploading content, including across dropped `MOVE` connections (`patch 0019`) | `file-safety`, `data-safety -Case rename-cut`, `tools/test-ondemand.ps1` | `verified` | — |
| `S05` | Mid-transfer connection drops leave existing server files intact (`patch 0018` chunking v2), clean temporary `.~` files, and converge on a fresh network manager | `network-active`, `data-safety -Case interrupted-change` | `verified` | Servers without chunking v2 fall back to single `PUT` |
| `S06` | Interrupted large chunked uploads (including >4 GiB) and downloads resume across origin switches without resending completed chunks | `ChunkingNgTest` (`patch 0016`), `network-chunked` (112 MiB), `network-large` (>4 GiB) | `verified` | — |
| `S07` | Server-committed `PUT` and chunked final `MOVE` with lost network replies recover via remote discovery without duplicate writes | `network-active` (`unacknowledged-upload`), `network-uncertain` (`final-move`) | `verified` | — |
| `S08` | Server-committed `MOVE` and `DELETE` with lost replies do not overwrite or delete paths recreated by another client before recovery | `network-uncertain` (`move`, `delete`) | `verified` | — |
| `S09` | Local filesystem modifications written after discovery during an active upload trigger an automatic follow-up cycle | `data-safety -Case watcher`, `SyncDWatcherContracts` | `verified` | — |
| `S10` | OS file-watcher buffer overflows trigger a full local discovery audit without missing changes | `data-safety -Case watcher` (300-file burst overflow), `SyncDWatcherContracts` | `verified` | — |
| `S11` | Bulk deletions exceeding ratio or absolute (`100` files) thresholds hold propagation until explicit one-use user approval | `SyncDDeletionContracts`, `file-safety`, `file-safety-bulk` (100 of 510 files), `tools/test-ondemand.ps1` | `verified` | Evaluated per sync cycle |
| `S12` | Deleting a local directory counts all tracked descendants toward deletion protection (and propagates cleanly in Cloud Files folders via `patch 0020`) | `file-safety` (13 remote deletions), `tools/test-ondemand.ps1` | `verified` | — |
| `S13` | Permission-denied local sync roots fail closed (`UNSUPPORTED_FOLDER_MODE`) without deleting remote files | `data-safety -Case root-denied` | `verified` | Safety block latches until SyncD restart |
| `S14` | Server maintenance (`503`), `404` roots, and vanished `files_external` mounts (`DISCOVERY_INCOMPLETE`) hold sync without deleting local data | `data-safety -Case maintenance`, `partial-listing`, `file-safety` | `verified` | Permanently unmounted external storage stays held until local cleanup |
| `S15` | Local sync root replaced by an empty folder while offline blocks propagation (`FOLDER_ROOT_CHANGED`); drive aliases are rejected | `data-safety -Case root-replaced`, `SyncDRootContracts` | `verified` | Cross-volume drive-letter reuse requires manual hardware setup |
| `S16` | Corrupt sync journals fail closed (`JOURNAL_ERROR`) preserving exact bytes (`patches 0011`, `0013`) without automatic rebuild or resync | `data-safety -Case journal`, `SyncJournalDBTest` | `verified` | — |
| `S17` | Case clashes, invalid OS characters, NFD/non-BMP Unicode, locked files, and paths >300 chars (`\\?\`) sync healthy siblings safely | `data-safety -Case names`, `SyncDRootContracts` | `verified` | — |
| `S18` | New folders containing junctions, symlinks, or foreign offline placeholders are refused before propagation | `data-safety -Case excluded`, `SyncDRootContracts` | `partial` | Server-side E2EE folders refused in setup (`unsupported`) |
| `S19` | Cross-process hierarchical root leases reject equal or nested sync roots across processes and profiles | `SyncDRootContracts` (144 concurrent admission races) | `partial` | Same-user scope; cross-user logon sessions not automated |
| `S20` | Deletion approval digest invalidates automatically if additional deletions occur before propagation | `file-safety`, `SyncDFolderErrorContracts` | `verified` | — |
| `S21` | Junctions or foreign reparse points introduced into an already synced tree halt propagation safely | `data-safety -Case excluded` | `partial` | E2EE subfolders outside scope |

## Network, trust and switching

| Case | Contract | Automated Coverage | Status | Boundaries / Notes |
|---|---|---|---|---|
| `N01` | Multiple HTTPS addresses registered, verified, latency-probed, and switched for a single account | `tools/test-login.ps1`, `SyncDEndpointContracts` | `verified` | — |
| `N02` | Distinct Nextcloud server instance sharing the same username/UID is rejected by WebDAV `oc:id` namespace mismatch and quarantined | `wrong-instance` (two isolated Nextcloud instances) | `verified` | — |
| `N03` | Unapproved reachable origins never receive credentials or authenticated probes, even when all approved origins are offline | `switching -Case tls-trust` | `verified` | Wi-Fi SSIDs never influence trust |
| `N04` | Expired, wrong-host, or untrusted-CA TLS certificates are rejected at staging and quarantine approved alternates (`TLS_ERROR`) until user review | `switching -Case tls-trust` | `verified` | — |
| `N05` | Cross-origin or HTTP-downgrade `3xx` redirects are never followed and quarantine the endpoint (`ENDPOINT_UNTRUSTED`) | `switching -Case redirect` | `verified` | — |
| `N06` | Nextcloud installations hosted under a URL subpath (`/nc/`) map `PROPFIND` hrefs, uploads, and `MOVE` `Destination` headers accurately | `switching -Case subpath` | `verified` | — |
| `N07` | Strict OS interface/VPN route-table egress pinning | — | `unsupported` | Endpoints score by `kind` priority and latency rather than OS interface binding |
| `N08` | Rapid network-interface flapping and stale-generation probe replies never trigger premature switches | `switching -Case auto-switch`, `SyncDSwitchingContracts` | `verified` | — |
| `N09` | Automatic selection enforces priority weights (`home` 90, `vpn` 70, `internet` 50), score margins, 15 s stability, freshness, and 120 s dwell | `SyncDSwitchingContracts`, `switching -Case auto-switch` | `verified` | — |
| `N10` | Three independent transport failures (`≥5 s` apart) open the endpoint circuit breaker | `switching -Case tls-circuit`, `SyncDEndpointPolicyTests` | `verified` | — |
| `N11` | Healthy optimization switch waits beyond the 30 s drain window for an active upload to finish naturally before switching epochs | `switching -Case auto-switch` | `verified` | — |
| `N12` | Transport failure during an active transfer cancels, drains old replies, and fails over to a verified alternate at a new epoch | `network-active` (`upload`, `download`) | `verified` | — |
| `N13` | Late WebDAV or probe replies from a retired epoch cannot advance or corrupt the newly committed epoch | `switching -Case late-epoch`, `SyncDSwitchingContracts` | `verified` | — |
| `N14` | If a newly committed better endpoint fails its first business request, SyncD re-verifies and falls back to the previous endpoint at a newer epoch | `switching -Case auto-fallback` | `verified` | — |
| `N15` | Simultaneous outage of all endpoints suppresses ping-pong switching and bounds background probing via circuit breakers | `switching -Case tls-circuit`, `network` | `verified` | — |
| `N16` | `HTTP 401` on one alternate blocks only that endpoint (`AUTH_REQUIRED`) while keeping the account active on the working primary | `switching -Case tls-auth` | `verified` | — |
| `N17` | Server-side app-password revocation during a pending switch aborts the switch (`AUTH_REQUIRED`) and prompts for re-sign-in without probing alternates | `switching -Case revoke-switch` | `verified` | — |
| `N18` | `HTTP 429` (`Retry-After`) enforces an account-wide monotonic throttle across all origins and daemon restarts without triggering failover | `switching -Case tls-auth`, `SyncDConstraintTests` | `verified` | — |
| `N19` | Adding a new folder invalidates alternate readiness until the alternate verifies the new folder's remote root | `switching -Case new-folder` | `verified` | — |
| `N20` | Replacing a mapped remote folder on the server with a new folder of the same path halts writes (`ENDPOINT_IDENTITY_MISMATCH`) | `switching -Case root-change` | `verified` | — |
| `N21` | Round-trip primary → alternate → primary switches reuse the same folder journals with zero redundant content transfers | `tools/test-login.ps1`, `syncd_engine_acceptance` | `verified` | — |
| `N22` | Bursts of network-change notifications against an open circuit issue at most one rate-limited half-open recovery probe | `switching -Case tls-circuit`, `SyncDSwitchingContracts` | `verified` | — |
| `N23` | Metered-connection / strict VPN interface exclusion | — | `unsupported` | Outside current scope |

## Lifecycle, IPC and upgrade

| Case | Contract | Automated Coverage | Status | Boundaries / Notes |
|---|---|---|---|---|
| `R01` | Closing or force-killing the UI client leaves SyncD running and syncing; reopening reattaches cleanly | `TestRealDaemonInterface`, `TestRealPipeINV12INV13` | `verified` | — |
| `R02` | Killing SyncD mid-discovery, mid-upload, mid-download, or mid-hydration recovers cleanly on restart using the original journal | `tools/test-login.ps1` (`crash`), `data-safety -Case discovery-kill`, `tools/test-ondemand.ps1` | `verified` | — |
| `R03` | Killing SyncD at any durable switch stage (`prepared`, `quiescing`, `verifying`, `committed`, `reconciling`) recovers deterministically on the last committed binding | `switch-kill` (all 5 stages) | `verified` | — |
| `R04` | Global and per-folder user pauses survive address switches, restarts, updates, and Resume all | `tools/test-login.ps1`, `SyncDSchedulerContracts`, `internal/gui` tests | `verified` | — |
| `R05` | Multiple accounts sync concurrently on one SyncD instance; switching, quota exhaustion, or removing one account never stalls the other | `multi-account`, `switch-quota` | `verified` | — |
| `R06` | Multi-session isolation across concurrent Windows desktop logon sessions | — | `partial` | Enforced via logon-SID pipe DACLs; multi-user interactive logon not automated in CI |
| `R07` | Server app-password revocation transitions the account to `revoked`, halts requests, and recovers cleanly via `accounts.reauthenticate` | `data-safety -Case revocation`, `tools/test-login.ps1 -Reauthenticate` | `verified` | — |
| `R08` | Split, coalesced, oversized (>1 MiB), malformed UTF-8/JSON, deep (>64), duplicate-key, and stalled (15 s) frames drop only the offending client | `TestRealPipeFramingR08R12`, `protocol/fixtures.json` | `verified` | — |
| `R09` | Impostor pipe/socket processes, unexpected daemon paths, read-only profile permissions, and remote network pipe clients are rejected cleanly | `TestRealPipeImpostorR09`, `TestRealProfilePermissionINV11`, `recovery*_test.go` | `partial` | Cross-user logon session spoofing not automated |
| `R10` | Retrying an `operationKey` after lost reply, reconnect, or daemon restart returns the original receipt without re-executing the mutation | `TestRealPipeReplayR10R11R14` | `verified` | — |
| `R11` | Reusing an `operationKey` with altered parameters fails with `OPERATION_KEY_CONFLICT` without mutating state | `TestRealPipeReplayR10R11R14` | `verified` | — |
| `R12` | Durable mutations during `state.bootstrap` advance `seq`. Live progress at the same cursor reaches subscribers, and older events cannot overwrite it. | `TestRealPipeConcurrentSourceR12`, `TestRealPipeFramingR08R12`, `TestIdleProgressR12` | `verified` | — |
| `R13` | Unresponsive clients exceeding the 4 MiB output queue are evicted without stalling SyncD; `events.resume` triggers `RESYNC_REQUIRED` bootstrap | `TestRealPipeSlowClientR13` | `verified` | — |
| `R14` | Incompatible protocol major versions and pre-`session.hello` commands fail with `PROTOCOL_MISMATCH` | `TestRealPipeReplayR10R11R14` | `verified` | — |
| `R15` | Process suspend/resume across a network transition fails dead sockets, preserves local files, switches at quiescence, and completes transfers once | `sleep-resume` (35 s `NtSuspendProcess`), `SyncDEndpointPolicyTests` | `verified (simulated)` | Simulated via process suspension + connection reset rather than physical S3/Modern Standby |
| `R16` | Signed update verification rejects tampered/downgrade/wrong-arch archives and interrupted downloads, and swaps versions only after `daemon.prepareUpdate` | `internal/release` tests, `tools/package-smoke.ps1 -UpdateDir` | `verified` | — |
| `R17` | Opening a Control DB from a newer schema version enters `databaseUnavailable` without modifying a single byte; installers refuse downgrades | `TestRealNewerControlSchemaR17`, `SyncDStartupContracts`, `packaging/windows/setup` tests | `verified` | — |
| `R18` | Detection of out-of-band manual restoration of an older folder journal | — | `unsupported` | SyncD never backs up or overwrites sync journals |
| `R19` | Per-user install, safe-point upgrade, Cloud Files sync-root release on uninstall, optional user-data wipe, and official-client coexistence | `tools/package-smoke.ps1`, `packaging/windows/setup` tests | `verified` | — |
| `R20` | Pure native binary and dependency closure verification on Windows ARM64, Windows x64, and macOS ARM64 | `tools/pkg check` (CI & release gate on all 3 targets) | `verified` | — |
| `R21` | Sustained multi-account stability under continuous file edits, chunked uploads, network outages/flaps, credential renewals, daemon restarts, and UI reconnects | `tools/test-soak.ps1 -Minutes 60` (24× timer acceleration ≈ 24 h schedule; bounded memory/handle/DB slopes) | `verified (simulated)` | 1-hour 24× accelerated soak |
| `R22` | Zero credentials, tokens, URLs, filenames, or local paths in Control DB logs or exported diagnostic support bundles | `data-safety -Case revocation`, `SyncDDiagnosticsContracts` | `verified` | — |

## Properties

Seeded randomized property suites (`SyncDSwitchingContracts`, `SyncDPropertyContracts`) execute hundreds of multi-hundred-step event sequences per build and shrink any failure to a minimal reproducible sequence (`SYNCD_PROPERTY_SEED` replays a specific seed):

| ID | Property | Suite | Status |
|---|---|---|---|
| `P01` | At most one `SyncEngine` cycle runs at any instant across arbitrary admission, completion, and retry sequences (`INV-01`) | `SyncDSwitchingContracts` (`schedulerProperties`) | `verified` |
| `P02` | `OriginBoundAccessManager` admits exclusively `https://` URLs matching the exact approved host, port, and installation prefix (`INV-03` — 20,000 hostile URL permutations) | `SyncDSwitchingContracts` (`originProperty`) | `verified` |
| `P03` | Every sync cycle finishes at the exact epoch it started on, and epochs advance by `+1` only after all frozen folders prove quiescence (`INV-05`, `INV-06`) | `SyncDSwitchingContracts` (`switchProperties`) | `verified` |
| `P04` | Stale-generation, stale-revision, post-quarantine, or already-consumed probe tickets never mutate endpoint health state (`INV-06`) | `SyncDPropertyContracts` (`backend/property_tests.cpp`) | `verified` |
| `P05` | A user-paused folder is never admitted to sync regardless of retries, wakeups, throttle expiries, or global unfreeze events (`INV-13`) | `SyncDSwitchingContracts` (`schedulerProperties`) | `verified` |
| `P06` | Switch requests or reconciliation proofs carrying mismatched epochs or untrusted targets are rejected (`INV-04`, `INV-06`) | `SyncDSwitchingContracts` (`switchProperties`) | `verified` |
| `P07` | Full-filesystem model-checking equivalence fuzzing | — | `unsupported` | Covered via real-server DAV scenarios (`S01`–`S21`) instead of synthetic FS mocks |
| `P08` | Neither `auto` nor `fixed` policy ever proposes an unapproved, unverified, quarantined, auth-blocked, or circuit-open endpoint, and `fixed` never falls back to another address (`INV-04`) | `SyncDPropertyContracts` (`backend/property_tests.cpp`) | `verified` |
| `P09` | Accepted mutation receipts survive arbitrary sequences of replays, parameter conflicts, stale revisions, and SQLite daemon restarts unchanged (`INV-12`) | `SyncDSwitchingContracts` (`durableProperty`) | `verified` |

## Capability evidence

SyncD advertises each runtime capability flag in `session.hello` and `snapshot.daemon.capabilities` strictly where verified:

| Capability | Advertised When | Governing Scope |
|---|---|---|
| `engine` | Built and linked against patched upstream `libsync` | `true` in all shipping Windows and macOS packages (`false` only in standalone IPC-only test targets). |
| `login` | Control DB state is `normal` | Browser Login Flow v2, OS credential custody, and crash-safe reauthentication (`accounts.md`). |
| `fullSync` | `engine && stateAvailable` | Bidirectional WebDAV sync, chunked uploads, conflict preservation, and bulk deletion protection (`S01`–`S21`). |
| `endpointAutoSwitch` | `engine && stateAvailable` | Multi-address staging, namespace verification, `auto` / `fixed` policies, and quiescent failover (`N01`–`N22`). |
| `multiAccount` | `stateAvailable` | Concurrent accounts across same or distinct servers with isolated switching and non-blocking removal (`R05`). |
| `virtualFiles` | `engine && stateAvailable && OnDemandRoot::available()` | `true` on Windows 11 hosts with active Cloud Files (`CldFlt`); `false` on macOS and stripped Windows Server hosts ([on-demand.md](on-demand.md)). |

## Known limitations

Current product and verification boundaries are summarized in [platform-notes.md](platform-notes.md#known-limitations):

- **Strict VPN egress & metered networks (`N07`, `N23`)**: Not advertised; endpoint selection uses verified origin reachability, `kind` priority, and latency rather than OS interface binding.
- **macOS on-demand files**: `virtualFiles` is `false` on macOS (full-file sync only; File Provider integration remains future work).
- **End-to-end encrypted folders (`S18`, `S21`) and manual journal rollbacks (`R18`)**. Folder selection excludes E2EE server folders. SyncD cannot detect manual replacement of `journals/<folder-id>.sqlite` with an earlier copy.
- **Physical machine sleep (`R15`) & wall-clock 24 h soak (`R21`)**: Automated via deterministic 35 s process suspension with connection resets (`sleep-resume`) and 1-hour 24× timer-accelerated soak runs (`tools/test-soak.ps1`).
