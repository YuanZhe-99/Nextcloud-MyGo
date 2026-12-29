# Interface

The graphical interface (`cmd/nextcloud-mygo`, `internal/gui`) is a native desktop application built with [MyGo](https://github.com/egoist/mygo) and shared window/form primitives from `MyGo-UI` (`design/`). It holds no synchronization state of its own: **SyncD** owns accounts, folders, endpoints, and safety decisions, while the interface renders SyncD's state snapshots and dispatches user commands through `internal/syncd.Remote` ([ipc.md](ipc.md)).

By default the UI connects to (or starts) its paired `nextcloud-mygo-syncd` executable. Setting `NEXTCLOUD_MYGO_MOCK=1` selects the deterministic in-memory `syncd.Mock` backend, which labels its sample accounts and folders clearly and modifies nothing on disk or over the network.

## Threads and state

- **Main-thread state & retained regions**: Every field of `gui.App` is read and mutated exclusively on the UI main thread. Views mount once and divide into reactive regions (`App.region`, `show`, `App.each`); mutations go through `App.act`, advancing `App.rev` so only regions whose projected model changed rebuild. Background snapshot pushes therefore never close an open context menu, steal text focus, or reset scroll positions elsewhere in the window.
- **Asynchronous RPC dispatch**: Outgoing commands to SyncD execute on background goroutines (`App.do`) and post results back through `App.later` to refresh the main window, tray flyout, and tray menu together. Form inputs (server URLs, dialog drafts, Settings search, setup selections) live in control-local signals, and action buttons disable while their command is in flight.
- **Error presentation & UI preferences**: Connection guidance renders inline; command rejections display plain-language toasts mapped from SyncD's reason codes (never raw error codes, operation UUIDs, epochs, or file paths). UI-only preferences live in `gui.json` (`%APPDATA%\Nextcloud-MyGo` on Windows, `~/Library/Application Support/Nextcloud-MyGo` on macOS), written atomically and storing zero sync state beyond `conversionNotesClosed` (IDs of folders whose one-time Cloud Files conversion banner was dismissed).

## Connection and capabilities

- **Unknown is not empty (`INV-15`)**: Before the initial bootstrap — or whenever SyncD reports `stateAvailable: false` (crash backoff, diagnostic mode, intentional stop, or Control DB error) — the interface renders a dedicated connection status card offering **Settings** and **Diagnostics** (or shows equivalent inline guidance if setup was open). Missing collections remain explicitly unknown rather than displaying empty-account states or green status indicators.
- **Disconnect handling**: If the local pipe or Unix socket drops after bootstrap, last-known lists remain visible beneath an out-of-date warning banner while mutating sync actions wait for a fresh snapshot. In-progress setup steps and address dialog drafts stay preserved across disconnects, whereas open confirmation alerts close so destructive actions require fresh confirmation after reconnecting.
- **Service recovery**: `Client.ConnectionStatus` classifies startup in progress, missing/stopped daemon binaries, early daemon exit, profile/socket access denial, occupied single-client endpoints, and binary/version pairing mismatches into plain-language guidance without leaking raw OS error strings or paths. Retryable states offer **Retry startup**, **Reconnect**, or (when connected to a diagnostic-only session) **Restart sync service**, coalesced through one shared `Client.RetryConnection` call.
- **Capability gating**: UI features adapt strictly to the capabilities advertised by SyncD:
  - `login`: Enables browser sign-in.
  - `fullSync`: Enables standard green "Up to date" indicators (builds without the sync engine show "Last sync finished" and a verification notice).
  - `endpointAutoSwitch`: Exposes **Automatic** vs. **Always use one address** policy selection on the Network tab.
  - `multiAccount`: Enables adding additional accounts beyond the first.
  - `virtualFiles`: Exposes **On demand** (default) vs. **Full files** during folder setup, per-folder availability menus, and Cloud Files conversion notices (enabled on Windows when Cloud Files is active; `false` on macOS).
- **Reauthentication & storage quota notices**: `account.auth` distinguishes `signedIn`, `needsSignIn` (OS credential store locked or renewal awaiting browser completion), and `revoked` (server rejected the stored app password). Folders reporting `REMOTE_QUOTA_EXCEEDED` display "Server storage full" with an account-level explanation and elevate overall status to "Needs you".

## Main window

### Window

- **Frameless desktop chrome**: Uses `chrome.WindowOptions` (`MyGo-UI`) without a standard OS title bar, placing navigation and one rounded content pane (8 pt outer margin) directly onto native window materials (Mica on Windows 11, sidebar vibrancy on macOS). The pane header serves as the draggable title bar, holding the page icon or account avatar, title and subtitle, status badge, primary actions, and (on Windows) custom Minimize, Maximize/Snap-Layouts, and Close buttons (`chrome.WindowButtons`). Closing the Settings sheet restores the native Windows Snap Layouts target on the main window's Maximize button.
- **Platform corner geometry & traffic lights**: Content panes use a 4 pt radius on Windows and 14 pt on macOS (`chrome.PaneCorner`). On macOS, native AppKit traffic-light controls remain visible and align vertically with the top header controls (`chrome.TitleBarMetrics`). Neutral surfaces use a zinc palette paired with the OS accent color, semantic state colors (green, amber, red), and Lucide icons.

### Sidebar

- **Navigation structure**: `chrome.DesktopShell` places the content pane beside a collapsible **Sidebar** (or compact icon/avatar **Rail** with tooltips) or beneath a horizontal **Top tabs** bar (**Settings › General › Navigation layout**).
- **Items**: Top controls provide **Hide sidebar** and **+** (**Add an account** / **Add a folder**), followed by **Home**, an **Accounts** list (initial avatar, live status dot, server host — disambiguated with username when multiple accounts share a server — and active address subtitle), and a footer containing **Activity** (with pending review badge), theme toggle (System / Light / Dark), **Settings**, and the aggregate sync status chip.
- **Aggregate status priority**: An unavailable service takes precedence, then a global pause and pending actions. A known empty list, unknown folder state, active transfer, offline account, individually paused or partially offline folders, and queued work each have distinct states. The green check requires fully supported sync with every folder up to date.

### Pages and Panes

- **Home**: Displays account and folder totals, **Pause sync / Resume sync**, **Check now**, a live **Sync** card (`phase`, `filesDone`, `transferredBytes`, `bytesPerSecond` — never fabricating an unknown total), a count linking to pending reviews, an account-specific **Connected through** summary linking to the account's **Network** tab, actionable **Needs you** cards, and **All | Needs you** folder cards across accounts.
- **Account & Folders tab**: Shows account identity, **Add a folder** or **Sign in with browser** (with **Open browser again** / **Cancel** while pending), an overflow menu (**Sign in again**, **Remove this account**), a summary of affected folders and four expandable **Account details** tiles (Active address, Folders & modes, Last full check, Credential store — Credential Manager on Windows or Keychain on macOS), and the **Folders | Network** tabs. Each folder row displays its file mode and availability (**Always on this PC** / **Online only** / **On demand**), local and remote paths, live status or plain-language reason, **Open**, **Pause / Resume**, **Review**, and a `⋯` menu (**Check now**, availability modes or **Use on-demand files**, and **Stop syncing**). One-time automatic Cloud Files conversion status (`pending` reason or dismissible `converted` note) renders directly beneath affected folder rows.
- **Network tab**: Provides **Automatic | Always use one address** policy controls and **Add an address**, the active URL and most recent switch reason, followed by address cards ordered with the active address first and quarantined addresses last. Each card displays its label and kind (**Home network**, **VPN**, **Internet**), two-step trust status (user-approved → server namespace verified, waiting for verification, sign-in refused, or security quarantine), round-trip `latencyMs`, inline **Verify now** / **Verify again** / **Use this one** controls, and a `⋯` menu (**Switch to this address**, **Always use this address**, **Verify again**, **Open in browser**, **Copy address**, **Rename…**, and **Remove this address** for inactive non-primary endpoints). Also summarizes why the active address was chosen (`network.why`) and recent switch history (including postponed `switchFailed` requests). SyncD re-verifies transient endpoints automatically via snapshot events; the UI invokes `endpoints.verify` only on explicit user click and never overwrites a newer verified snapshot with a stale failed receipt.
- **Activity**: Surfaces **Happening now** live transfers, pending **Bulk deletion** reviews (account and folder identity, file counts per direction repeated at confirmation, top-level folder groups, expiry time, **Decide later**, **Open folder**, and two-step **Allow the deletions**), unresolved **Conflicts** (**Mark as resolved**), and filterable **Files** (uploads, downloads, local/remote deletions, local/remote renames) and **Network** (committed and failed/postponed switches) history formatted in local time (**Today**, **Yesterday**, or date).

## Dialogs

- **Add an address**: Three-stage flow with scrollable details and a fixed action row; editing a previously checked address clears prior consent and requires a fresh check (`forms.FormDialog`). (1) unauthenticated HTTPS probe and address-kind selection (**Internet**, **Home network**, **VPN**); (2) TLS certificate and server inspection requiring explicit user credential consent (invalid certificates cannot be approved); (3) SyncD namespace verification.
- **Rename address**: Edits the display name and kind (`endpoints.rename`) for any approved endpoint (including the primary address) without altering server trust.
- **Confirmations & modal safety**: Destructive or state-changing alerts (removing folders/accounts, allowing bulk deletions) default focus to **Cancel**. Clicking outside a form dialog preserves user input rather than dismissing drafts, and window caption buttons remain interactive above modal scrims (`chrome.ScrimWindowButtons` for forms and `chrome.PanelButtons` for Settings).

## First-run setup

Displayed whenever SyncD reports zero accounts (and reused when adding another account or folder) as a split-pane illustrated tour: platform-aware vector artwork on the left (`setupart.go`, `tour.ComputerModel`) and step controls, progress dots, and language switcher on the right:

1. **Your server**: Validates and probes the canonical HTTPS server URL.
2. **Sign in**: Launches Login Flow v2 in the default browser (detecting duplicate accounts cleanly via `ACCOUNT_EXISTS`).
3. **Folders**: Lists remote top-level folders (refreshing on entry and on **Refresh**, pre-selecting `Documents` and `Photos` initially while rejecting encrypted folders), chooses **On demand** (default when `virtualFiles` is supported) or **Full files**, warns once with **Merge and continue** if chosen local directories already contain files, creates missing base directories, and adds all selected mappings.
4. **Start**: Configures **Open at sign-in**, desktop notifications, and an optional alternate address. Synchronization starts only when the user clicks **Start syncing**.

## Settings

Opened via the gear button (`Ctrl+,` / `⌘,`) or directly into search (`Ctrl+K` / `⌘K`) as a searchable modal sheet (`forms.Preferences`, `forms.Search`) grouped into **Preferences**, **This computer / This Mac**, and **Nextcloud MyGo** (dragging the strip above the panel moves the window, outside clicks preserve the current page and search query, narrow windows expose a compact section directory in the heading, and search results jump directly to individual settings):

| Page | Controls |
|---|---|
| **General** | Interface language (Follow OS, English, 简体中文, 繁體中文, 日本語), appearance (System, Light, Dark), navigation (**Sidebar** or **Top tabs**), tray / menu-bar icon color (Follow taskbar / wallpaper, White, Color), status indicator color (Color or Follow icon), open at sign-in, start hidden in tray, close-button behavior, **Hide the Dock icon when the window is closed** (macOS, default on), add another account |
| **Notifications** | Per-category toggles for deletion reviews, re-authentication prompts, file conflicts, and app updates |
| **Sync and storage** | Global **Pause every folder** toggle and always-on deletion-protection summary |
| **Network** | Identifies the destination account before opening **Network**; **Back to settings** restores the active search query and selected Settings page |
| **Diagnostics** | Service connection guidance, retry/restart actions, SyncD's startup report (`previousVersion`, `previousSchema`, `schema`, `selfCheck` & reason codes), last disconnect phrase (`Remote.Disconnect`), live runtime counters (`diagnostics.snapshot`), and **Export support bundle** (`diagnostics.export` with **Open folder** and **Copy path**) |
| **About & updates** | Ed25519 signed self-update controls (**Check now**, **Check daily**, auto-install **Never** / **When idle** / **Every day at 03:00**), UI & SyncD version and IPC protocol readout, source repository, and open-source licenses |

## Tray and closing

- **High-DPI icon & status badges** (`internal/gui/trayicon.go`): Renders crisp solid-alpha Nextcloud three-ring icons (`80×64` on macOS for a `22.5×18 pt` menu-bar slot; `64×64` on Windows) with bottom-right cutout status badges — checkmark (up to date), 8-frame clockwise spinner (active sync only; zero timer wakeups while idle), warning triangle (needs attention), pause bars (paused), or dimmed disconnected cross (offline/unknown, `INV-15`). Tracks OS taskbar/menu-bar theme changes live (`OnAppearanceChange`).
- **Flyout, double-click & native context menu**: Single-clicking opens a themed flyout pane summarizing state, pending user actions, and a scrollable folder list, placing **Show main window** on its own row separated from **Pause / Resume**, **Check now**, **Settings**, **Quit and keep syncing**, and **Quit and stop syncing**. Double-clicking the icon opens the main window directly, and right-clicking opens the native OS menu with independently reachable actions.
- **Window lifecycle, macOS Dock & stop confirmation**: Closing the window keeps SyncD syncing in the background (hiding to the tray when configured). **Quit and stop syncing** sends `daemon.shutdown` and disables automatic daemon relaunch until the next app launch; if the service is disconnected when requested or if the shutdown reply fails/times out, the interface stays open and reports that it could not confirm the stop. On macOS, closing to the menu bar (or starting hidden at login) hides the Dock icon when enabled and restores it automatically whenever the main window opens (`tray.SetDockVisible`, `OnActivate`).

## Updates

In-app updates are active only in packages built with the release signing key (`release.UpdateFeed` and `UpdateKey`; [packaging.md](packaging.md#signed-updates)). Update checks stay off until **Check daily** is enabled (manual **Check now** is always available in signed builds). When installing an update from `update-<goos>-<goarch>.json`:

1. The UI downloads the archive over HTTPS and verifies its Ed25519 signature, product name, target OS/architecture, and strictly newer version.
2. It asks SyncD for a sync safe point (`daemon.prepareUpdate`), postponing cleanly if a bulk deletion awaits user review (`DECISION_PENDING`) or an active sync/switch cannot quiesce yet (`QUIESCE_STALLED`).
3. Once ready, the UI shuts SyncD down (`daemon.shutdown`), waits up to 30 seconds for clean disconnect, and hands over to `setup.exe -update` on Windows or the staged bundle's `-apply-update` helper on macOS (`handOver`). If shutdown cannot be confirmed or the installer fails to start, `Remote.StartAgain` restores normal daemon supervision without losing the installed version.

## Languages

Interface strings reside in `locales/en.json` (authoritative English source), `locales/zh-Hans.json` (Simplified Chinese), `locales/zh-Hant.json` (Traditional Chinese), and `locales/ja.json` (Japanese). `go tool mygo generate` updates `locales/catalog_gen.go`, and `go tool mygo i18n check` verifies completeness and placeholder parity.

## Tests

- **Offscreen view & state suites** (`internal/gui/*_test.go`): Render every page, setup step, dialog, Settings sheet, and tray flyout across light/dark themes and all four languages (exporting PNGs when `SCREENSHOT_DIR` is set). Cover connection retry/recovery rules (`connection_test.go`), deletion-review double confirmation, independent folder pause preservation across global pause/resume, capability gating, reason-code localization, multi-account/quota/availability/quarantine states, automatic verification event handoff, and all six tray logo/badge color combinations (`tray_test.go`).
- **Paired real-daemon UI integration** (`real_daemon_test.go`): When `SYNCD_TEST_EXE` is set, exercises cold-profile connection recovery, live SyncD launch, Diagnostics refresh, folder pause/resume, support-bundle export, continued daemon operation after window close, and (with `NEXTCLOUD_TEST_URL`) browser login start/cancellation over the real Named Pipe or Unix domain socket.
