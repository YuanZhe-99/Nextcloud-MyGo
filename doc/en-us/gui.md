# Interface

The interface is a native MyGo application (`cmd/nextcloud-mygo`, `internal/gui`) for the person
using Nextcloud MyGo, built from the screens in `design/`. It holds no sync state of its own: SyncD
owns accounts, folders, addresses and decisions; the interface shows the snapshot SyncD reports
and sends it commands through `internal/syncd.Remote` (protocol 1.13, see [IPC](ipc.md)). The paired
SyncD executable is the default; `NEXTCLOUD_MYGO_MOCK=1` explicitly selects `syncd.Mock`, which
labels its sample data, declares the capabilities it simulates, reports the protocol minor this
client speaks, shows one folder SyncD switched to on-demand files and one still waiting, and changes
nothing on this PC.

## Threads and state

Every field of `gui.App` is read and written on the main thread. Views run there; a command to
SyncD runs on its own goroutine (`App.do`) and hands its result back through `App.later`, which
shows the change in the window, the flyout and the tray menu. The views follow MyGo 1.0: each runs
once and is made of regions, each with a model taken from `App` (`App.region`, `show`, `App.each`);
a change to `App` moves `App.rev`, and only the regions whose model changed are made again, so a
snapshot event never takes an open menu, a focused field or a scroll position from another part of
the window. A handler that changes `App` goes through `App.act`. What a control edits (the server
address, a dialog's fields, Settings' search, setup's choices) is a signal its control holds. A
command keeps its button disabled until it returns. Failed connection attempts appear inline.
Other commands use a toast with a plain-language explanation of SyncD's reason code. The next
snapshot shows the outcome of an accepted command. The interface's own
settings are in `gui.json` in `%AppData%\Nextcloud-MyGo`, written atomically; nothing about sync is
kept there except `conversionNotesClosed`, the IDs of folders whose "now uses on-demand files" note
was dismissed (folders SyncD no longer lists are dropped the next time a note is dismissed).

## Connection and capabilities

- **Unknown is not empty.** Before the first snapshot, and while SyncD runs without its state
  (`stateAvailable` false during backoff, diagnostic mode, a stop or database failure), a status
  card offers Diagnostics and Settings. If setup was already open, it shows the same guidance in
  place. Lists SyncD did not send remain unknown. The interface avoids empty-list messages.
- **A lost connection.** After the pipe drops, the last known lists stay under a banner that marks
  them as out of date. Sync commands wait for a fresh snapshot. Setup keeps the server address and
  folder choices through a disconnect. A connection failure alone never opens first-run setup.
  Address forms keep their drafts. After reconnecting, check a new address again before
  approving it. Pending confirmations close so a command from an earlier session needs a
  fresh review.
- **Recovery.** The status card, banner, setup and Diagnostics use `Client.ConnectionStatus` to
  distinguish a service still starting, a missing or stopped service, an early exit, denied access,
  a busy connection, an unverified service identity or version, and other failures. Run Nextcloud
  MyGo with the usual user's permissions. If the service is missing or the pair cannot be verified,
  reinstall the app and service together. The interface never shows operating-system errors or
  paths from them. Only a retryable status offers Retry startup, Reconnect or Restart sync service.
  Restart applies to a service running only for diagnostics. Backoff, an intentional stop and a
  healthy connection offer no retry. All views share one pending `App.do` call to
  `Client.RetryConnection`. Only the next snapshot can confirm recovery.
- **Capabilities gate features.** Sign-in needs `login`. While `fullSync` is false (a SyncD without
  the engine; engine builds report it `true` since 0.1.0), adding folders
  first says that file sync is still being verified, and no state is ever green: a folder SyncD
  reports up to date reads "Last sync finished". Automatic and Always use one address are offered
  only while SyncD reports `endpointAutoSwitch`; without it each account uses the one address chosen. A further account needs `multiAccount`
  (the first never does). On demand or Full files is offered only with `virtualFiles`, On demand
  first and chosen by default; without the capability no mode is sent and SyncD keeps full files.
- **Signing in again.** An account needs it as its `auth` says: `needsSignIn` (the saved sign-in
  cannot be used on this PC, or a renewal waits for the browser) or `revoked` (the server refused
  the app password), each in its own words. Only a daemon before 1.9, which sends no `auth`, is
  inferred from a signed-out account or a folder reporting `AUTH_REQUIRED`.
- **A full server.** A folder reporting `REMOTE_QUOTA_EXCEEDED` finished its cycle, but its
  uploads were refused: it reads "Server storage full", its account gets a notice with what that
  means, and the overall state needs the user.

## Main window

- **Window:** the design language of Kyokai and EasyTier MyGo (`design/`): no system title bar
  (`chrome.WindowOptions` from MyGo-UI); on the window's material (Mica on Windows 11) the navigation and one pane
  with rounded corners, 8 points from the window's edges. The pane's header is the title bar: what
  leads (the page's icon or the account's avatar), the title and one line, a state, the page's
  actions, and on Windows the window's minimize, maximize (with Windows 11's snap layouts) and close
  drawn by `chrome.WindowButtons` after a separator. The app supplies the icons, translated labels
  and close handler. The header's empty room moves the window. Neutral colors are
  zinc; the accent follows the desktop's accent color (MyGo's default themes); state colors are
  words of their own (green, amber, red); icons are Lucide. Pane corners are 4 points on Windows and
  Linux and 14 on macOS (`chrome.PaneCorner`). On macOS the traffic lights stay and the header lines up
  with them (`chrome.TitleBarMetrics`). That path is not yet verified on a Mac (M6).
- **Sidebar:** `chrome.DesktopShell` places the page beside the sidebar or rail, or below the top
  tabs. Hide the sidebar and + (Add an account where SyncD supports another, Add a folder)
  at the top; Home with the mark; Accounts and how many, each account with its initial, the
  state's dot, its server (with the user where two accounts share one), and its state in words
  with the address it uses (each opens its pane); at the foot Activity with the count of what
  waits, the appearance (system, light, dark in turn), Settings, and the overall state as a dot and
  a word (opens Home). Hidden, the sidebar folds to a rail of icons and avatars, their names in
  tooltips. Settings › General › Navigation puts the same items in a bar of tabs across the top
  instead. The overall state is the first that applies: unknown, paused, needs you (a deletion
  review, an account to sign in again, a full server, a folder waiting or failing), syncing,
  offline, last sync finished (without `fullSync`), up to date.
- **Home:** how many accounts and folders and the overall state; Pause sync / Resume sync and
  Check now; Sync, what sync does now, with the phase and the files so far (`phase`, `filesDone`)
  rather than an invented total, also on each syncing folder's card; Connected through, the
  address the chosen account uses and why, with Addresses (its Network tab); every item that needs
  the user, each with its one button (a full server has none: only freeing space there helps);
  the folders of every account as cards, All or Needs you.
- **Account:** its initial, server, user and state; Add a folder or Sign in in browser (then Open
  the browser again and Cancel while it waits), and in a menu Sign in again and Remove this
  account; what needs the user for this account; four figures (the address in use, the folders
  and their modes, the last full check, the sign-in and where the app password is kept: Credential
  Manager on Windows, Keychain on macOS); then the tabs Folders and Network. **Folders:** each
  folder with its mode (when `virtualFiles` is on or the folder is
  on demand; for an on-demand folder its availability: Always on this PC or Online only, from protocol
  1.12 `availability`), paths, state, the reason in words, and Open, Pause or Resume, Review, and in a
  menu Check now, how the files stay on this PC, and Stop syncing. With protocol 1.12 an on-demand
  folder offers Always keep on this PC, On demand and Free up space (asked first), each with one line
  saying what it does, the current one marked; a full-file folder offers Use on-demand files where
  `virtualFiles` is on (asked first: what is on the PC stays, nothing is downloaded again), all
  through `folders.setAvailability`. A folder added by 0.1.0 shows one plain line under its row for SyncD's
  switch to on-demand files (protocol 1.11 `conversion`): while pending, why it still downloads every
  file (soon, unavailable on this PC, inside a folder another app syncs, or waiting, each from the
  reason code and never showing it); once converted, that it now uses on-demand files and keeps what
  is already on the PC, with Dismiss, which is remembered in `gui.json`. Removing a folder or an account asks first and says that the files
  stay on both sides; removing an account is one `accounts.remove`, which stops its folders itself
  after a running cycle.
- **Network tab:** Automatic or Always use one address (only with `endpointAutoSwitch`) and Add an
  address beside the tabs; the account's
  addresses, the one in use first and those under a security quarantine last, each with where it
  leads (its kind, when the name does not say it), its two trust steps (approved, then same server
  verified, waiting for verification, or a sign-in not accepted at this address), why it is blocked
  in words (its certificate, a different server, an address never allowed, a sign-in, another
  network; a verification under way is its trust step), how fast it answers (`latencyMs`), Verify
  now (Verify again for a quarantine), Use this one, a pending switch, and in a menu Rename (every
  approved address, the main one too, from protocol 1.12) and Remove this address (not the main
  address or the one in use); why
  the address in use was chosen (`network.why`: verified, faster with both answer times, stable,
  your choice, the network joined, the others not answering, a postponed switch) and when and why
  the last switch happened; the recent switches, with each requested switch that did not happen
  (`switchFailed`: "Switch to the address didn't happen", and why in words). A switch is requested
  (`endpoints.setPolicy`) and shown pending until SyncD reaches a safe point.
- **Verification is SyncD's.** SyncD verifies approved addresses again by itself; the card turns
  from waiting to verified when the snapshot says so, through an event or the snapshot fetched again
  after a reconnect. The interface never asks for it on a timer (`endpoints.verify` only on Verify).
  Three states stay apart: waiting for verification (`VERIFICATION_PENDING`, checked again
  automatically, not used until it passes), a sign-in the address refused (`AUTH_REQUIRED`, not a
  security block), and a security quarantine (`TLS_ERROR`, `ENDPOINT_IDENTITY_MISMATCH`,
  `ENDPOINT_UNTRUSTED`, a hard block that only Verify again, the user's review, lifts). A Verify
  whose operation fails after the snapshot already shows the address verified says it is verified:
  the snapshot is newer than the receipt.
- **Activity:** every deletion review (how many files, each direction with its count, the groups
  SyncD names with their file counts, when the proposal expires; Decide later first, Open folder,
  and Allow the deletions only after a second question; nothing else answers a review); conflicts,
  each closed with Mark as resolved (`resolved`, both copies stay); what else needs the user; the
  recent history, filtered: uploads, downloads, deletions and renames (protocol 1.10) each with the
  side they happened on and their count, under Files; switches and switches that did not happen,
  with why in words (a sync that did not reach a safe point in time for `QUIESCE_STALLED`), under
  Network. Its times, like the Network tab's recent switches, are on the local
  clock (SyncD reports UTC): today as a time, then Yesterday, then a date.

## Dialogs

- **Add an address:** step 1 looks at the address, with where it leads (Internet, Home network,
  VPN; it never affects trust), without sending any credential; step 2 shows
  the certificate and the server and asks for the user's explicit permission; step 3, the
  verification, is SyncD's after approval. An invalid certificate cannot be approved; a refused
  address says why.
- **Rename address:** the name and where the address leads (`endpoints.rename`), saved with Save or
  Enter; it says that neither changes which server is trusted.
- **Questions:** removing, stopping and allowing deletions use an alert with Cancel first.
- Address dialogs use MyGo-UI's `forms.FormDialog`. Esc and × close them. A click beside a dialog
  preserves the draft. The window buttons stay usable over the dimming (`chrome.ScrimWindowButtons`),
  as over Settings.

## First-run setup

Shown instead of the pages while SyncD reports no account, and for Add an account, as a tour: on
the left an illustration of each step (the server, this computer and the ways between them; the
browser where access is granted; folders on their way; everything in place), drawn by the view
(`setupart.go`). MyGo-UI supplies the computer drawing and animation timing (`tour.ComputerModel`,
`tour.Phase`). Nextcloud MyGo supplies the system marks, server, labels and step illustrations.
The right pane holds the step, its dots, the language selector, window buttons and footer actions.
The steps: Your server,
Sign in (Login Flow v2 in the browser; the interface never sees a password; an account already
added says so plainly and setup stays at Your server), Folders (the server's folders are listed
again each time the step is shown and on Refresh, so a folder made on the server since appears; a
listing that fails keeps the folders listed before and says why; the first listing chooses
Documents and Photos where the server has them, as `design/SetupFolders.html` shows, and later
listings keep the user's choices and drop any folder the server no longer has; encrypted folders
cannot be chosen; with `virtualFiles`, On demand (recommended, the default) or Full files for the
folders chosen, which the folder's menu can change later; Continue first looks at the chosen local
folders, and when any already holds files it stays on the step once, names them and says how syncing
merges them with the server's (files only here uploaded, files only there added, a different file of
the same name kept as a conflict copy, nothing deleted), with Merge and continue; changing the choice
or the base folder asks again. SyncD creates a local folder that does not exist yet and the interface
creates its parent, the base folder at first, before adding it. Every chosen folder is added even
when one fails, and one message names those that could not be added), Start (Start when I
sign in to Windows and notifications, both on; an optional other address). Nothing syncs before
Start syncing. Add a folder opens the Folders step for an account that exists.

## Settings

The navigation gear opens `forms.SettingsSheet` over the dimmed window. Close it with × or Esc.
The search field uses `forms.Search` to match all terms, including the recovery actions under
Diagnostics. Pages on the left fall into three groups. Preferences contains General and
Notifications. This PC contains Sync and storage, Network and Diagnostics. Nextcloud MyGo contains
About & updates. The page on the right groups settings into rows with an icon, title, hint and control.

| Page | Settings |
|---|---|
| General | language (Follow Windows / Follow macOS, English, 简体中文), appearance, navigation (Sidebar or Top tabs), tray / menu bar icon color (Follow taskbar / Follow wallpaper, White, Color), status indicator color (Color or Follow icon), open at sign-in, start in the tray, the close button, hide the Dock icon when the window is closed (macOS, default on), add another account |
| Notifications | deletions to review, signing in again, conflicts, updates |
| Sync and storage | pause every folder; deletion protection, always on |
| Network | opens the chosen account's Network tab |
| About & updates | the update, check daily, install automatically (never, when idle, every day at 03:00), version with SyncD's version and protocol, source code, licenses |
| Diagnostics | Connection guidance and any available recovery action. Only this page shows SyncD's start report (previous version and schema, schema, self-check and its reason codes) and the sanitized reason the pipe last ended (`Remote.Disconnect`). A live service, including one in diagnostic mode, provides runtime readings (`diagnostics.snapshot`) and support bundles (`diagnostics.export`, Open folder and Copy path). On reconnect the open page refreshes automatically and ignores late readings from the previous connection. |

## Tray and closing

- The menu bar / tray icon draws the high-DPI Nextcloud three-ring mark (solid full-alpha strokes,
  `80×64` on macOS for a crisp `22.5×18 pt` menu bar slot and `64×64` square on Windows) with a
  status indicator in its bottom-right corner: a checkmark when up to date, a rotating spinner
  while syncing (animated only while active, zero timer overhead when idle), a warning triangle
  when attention is needed, pause bars when paused, and a disconnected cross with a dimmed mark
  when offline or unknown (never green or checked, `INV-15`; a build without `fullSync` shows no
  badge). Logo color (Follow wallpaper / Follow taskbar, White, or Nextcloud Color) and status
  indicator color (Color or Follow icon) are configured independently in Settings › General; the
  icon tracks menu bar and taskbar appearance changes live (`OnAppearanceChange`). Only the
  `Follow wallpaper + Follow icon` pair uses native template mode so colored status indicators
  retain their color on macOS while the logo still adapts to dark and light wallpapers.
- A click on the tray icon opens the flyout, a small pane in the same style (state, what needs
  the user, the folders, Open, Pause, Check now, Settings, Close window only, Quit and stop
  syncing); a right click opens the same actions as a menu. Both call what the window calls.
- The close button keeps the app in the tray (explained once) or closes the window, as set in
  General. SyncD keeps syncing in either case. Quit and stop syncing requests `daemon.shutdown`
  and leaves automatic startup off. If the request fails, the interface stays open and says so.
- The main window exists only while shown. Opened at sign-in with Start in the tray on, the app
  shows only the tray icon. On macOS, with Hide the Dock icon when the window is closed enabled
  (default on), the Dock icon hides when the main window closes into the tray or starts hidden at
  sign-in (minimizing keeps it) and returns whenever the main window opens (`tray.SetDockVisible`).
  Clicking the Dock icon when kept reopens the window (`OnActivate`). A second start only raises
  the running window.

## Updates

Only an installed package built with the update signing key updates itself (`release.UpdateFeed`
and `UpdateKey`, [packaging](packaging.md#signed-updates)); others say so and their update controls
are disabled. Checking is off until the user turns on Check daily (saved as `updateChecks`, so the
value builds without an update channel saved by default never turns it on); Check now works either
way. A check reads the latest release's `update-<goos>-<goarch>.json` (`update-windows-arm64.json`,
`update-windows-amd64.json` or `update-darwin-arm64.json`). Installing downloads the
signed archive and verifies it, then asks SyncD for a safe point (`PrepareUpdate`); a refusal
postpones it and says which: a deletion waiting for the user (`DECISION_PENDING`, with Review), or
sync not yet at a safe point (`QUIESCE_STALLED`), told apart by `syncd.ReasonOf`. At the safe point it
stops SyncD (`daemon.shutdown`) and waits up to 30 seconds for the connection to end, then hands over
to the update's installer (`setup -update` on Windows, which closes the interface, upgrades UI and SyncD together
and starts the new version; or `-apply-update` inside the staged macOS `.app` bundle, which waits for the
interface to exit, atomically swaps the `.app` bundle and relaunches it) (`handOver`). Until 0.1.2 the interface left SyncD held at the safe point
and the installer asked it again; SyncD refuses a second request while one holds, so the installer
waited out its two minutes and every in-app update failed. A failed download or signature check, or
an installer that stops while the interface still runs, keeps the installed version and says the
update could not be installed. If the update loses the stop reply, times out waiting for SyncD to
exit or fails to start the installer, `Remote.StartAgain` restores automatic startup. An update
that encounters a separate stop already in progress leaves that request alone. Automatic installs
run after 15 minutes of idle time or during the hour starting at 03:00, as chosen. The interface
tries a failed installation again only on a later run.

## Languages

Strings are in `locales/en.json` (the source) and `locales/zh-Hans.json`; `go tool mygo
generate` writes `locales/catalog_gen.go` and `go tool mygo i18n check -generated` checks it.
Traditional Chinese and Japanese follow.

## Tests

`connection_test.go` exercises retry eligibility and duplicate clicks, recovery with setup input
or cached lists, stale diagnostic and address checks, and the caption controls at narrow and wide
sizes in English and Simplified Chinese. Tests with inline callbacks subscribe to the client
without starting the app's timers, keeping view updates on the test thread.
`go test ./internal/gui` renders every page and Settings page in both appearances and both
languages. It checks the deletion review (Decide later keeps it, allowing asks twice), the Settings
pause and that resuming everything keeps a folder's own pause, that unknown state is neither empty
nor healthy, SyncD's real capabilities (no Automatic, no green, the file-sync notice), signing in
again for a refused password, that every protocol reason code has words, times on the local clock
in a fixed non-UTC zone, the whole first-run setup against the Mock through Start syncing (a
folder made on the server after sign-in, a failed listing, a folder gone from the server), and
that Notifications' switches survive a restart. The protocol 1.9
states are table-driven (`protocol19_test.go`): each account `auth`, several accounts in the
sidebar, `multiAccount`, a duplicate account, account removal as one command, phases and a full
server, the folder mode with and without `virtualFiles` and on demand as the default for new folders, the
conversion line and its dismissal kept across a restart, every blocked reason, the reasons for
the address in use, several reviews and a conflict closed, the update's postponement, and the
start report only in Diagnostics. `protocol113_test.go` checks the Network handoff: an address SyncD
verifies by itself turns verified through an event and after a reconnect without the interface
asking (`endpoints.verify` never called), a stale failed receipt never shows over a verified
snapshot, and the three trust states read apart. `TestFlyout` renders the tray's flyout and pauses from it. `tray_test.go` verifies all six logo
and status-indicator color combinations across dark/light bars, macOS/Windows canvases, sync
spinner frames, solid stroke opacity, `INV-15`, Dock hide/show lifecycle preferences and General
settings controls/search.
The Mock's sample shows each of these states. With
`SYNCD_TEST_EXE` set, `TestRealDaemonInterface` opens a fresh profile before its pipe exists,
tries again from Diagnostics and checks for an automatic reading once the test starts SyncD.
It then checks setup, pause, a support bundle and continued operation after the interface closes.
With `NEXTCLOUD_TEST_URL`, it also starts and cancels a browser sign-in.
The test queue signals a view update after each callback, just as `App.onMain` does, so the
export result appears without another user action. With `SCREENSHOT_DIR` set the test writes
each window as a PNG to compare with `design/`.
