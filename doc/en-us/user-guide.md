# User Guide

This guide covers installing Nextcloud MyGo on Windows and macOS, signing in to your Nextcloud server, managing synced and on-demand folders, configuring multiple server addresses (WAN, LAN, and VPN), reviewing bulk deletions and file conflicts, managing local data, updates, and uninstallation, and troubleshooting common issues.

## 1. Installation

Download the package matching your operating system and processor architecture from [GitHub Releases](https://github.com/YuanZhe-99/Nextcloud-MyGo/releases) and compare its SHA-256 checksum against `SHA256SUMS` on the release page:

| Platform | Package | How to Install |
|---|---|---|
| **Windows 11 ARM64** | `nextcloud-mygo-<version>-windows-arm64-setup.exe` | Run the installer as your standard desktop user and click **Install**. Installs per-user under `%LOCALAPPDATA%\Programs\Nextcloud-MyGo` without administrator elevation. |
| **Windows 11 x64** | `nextcloud-mygo-<version>-windows-amd64-setup.exe` | Same per-user installation on 64-bit Intel/AMD PCs (refuses to run under emulation on ARM64 PCs so you always get native binaries). |
| **macOS 14.4+ (Apple Silicon)** | `nextcloud-mygo-<version>-darwin-arm64-installer.dmg` | Open the `.dmg` disk image and drag **Nextcloud MyGo** into `Applications`. |

### First-Launch Security Prompts

- **Windows SmartScreen & UAC**: Windows installers are not signed with an Authenticode publisher certificate, so SmartScreen may warn on first run (*More info* → *Run anyway*). Always run both the installer and Nextcloud MyGo as your normal desktop user — never select *Run as administrator*.
- **macOS Gatekeeper**: macOS release bundles are signed with an Apple Development certificate (preserving Keychain access across updates) rather than Apple-notarized. If macOS says the app cannot be verified on first launch, allow it in **System Settings › Privacy & Security**, or remove the quarantine attribute once in Terminal:
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Nextcloud MyGo.app"
  ```

### Coexistence with the Official Nextcloud Client

Nextcloud MyGo uses its own install directory, background daemon (**SyncD**), configuration folders, OS credential entries, and Windows Cloud Files provider ID (`Nextcloud-MyGo`). It never modifies an existing official Nextcloud Desktop installation or takes over `nc://` links. However, **never point two sync clients at the same local folder**; Nextcloud MyGo checks for existing sync roots and foreign sync journals and refuses overlapping local directories.

## 2. First-Run Setup and Signing In

When no account is configured yet (or when you click **+** › **Add an account**), Nextcloud MyGo opens a four-step illustrated setup tour:

1. **Your server**: Enter your Nextcloud server's HTTPS URL (for example `https://cloud.example.com` or `https://cloud.example.com/nextcloud`). Nextcloud MyGo probes the server without sending credentials and verifies its TLS certificate.
2. **Sign in**: Click **Sign in in browser**. Your default web browser opens Nextcloud's standard **Login Flow v2** page where you sign in (including 2FA / SSO) and grant access. SyncD receives a dedicated application password directly and stores it in **Windows Credential Manager** or **macOS Keychain** — the user interface never sees your password.
3. **Folders**:
   - Select which top-level remote folders to synchronize (click **Refresh** to reload newly created server folders) and choose a local base directory (`~/Nextcloud` or `%USERPROFILE%\Nextcloud` by default).
   - **File mode (Windows 11)**: When Windows Cloud Files is available, choose **On demand** (recommended default — files appear immediately and download when opened) or **Full files** (every file stays downloaded on disk). On macOS, folders use **Full files**.
   - **Existing local files**: If a chosen local folder already contains files, setup pauses once to explain how synchronization merges both sides (local-only files upload, remote-only files download, differing files with the same name preserve both copies as a conflict, and nothing is deleted). Click **Merge and continue** to confirm.
4. **Start**: Choose whether to open Nextcloud MyGo automatically at sign-in, enable desktop notifications, and optionally register an alternate LAN or VPN address right away. Nothing transfers until you click **Start syncing**.

## 3. Managing Accounts and Synced Folders

- **Home**: Shows aggregate account and folder counts, live sync phase (`Checking`, `Uploading`, `Downloading`) with completed file counts and transfer rates, the active server address, any items waiting for your attention, and quick **Pause sync / Resume sync** and **Check now** actions.
- **Language, navigation & Settings shortcuts**: Choose the system language, **English**, **简体中文**, **繁體中文**, or **日本語** during first-run setup or under **Settings › General** (Windows setup and uninstall windows also follow your Windows display language across those four languages). Press `Ctrl+,` (`⌘,` on macOS) to open Settings, or `Ctrl+K` (`⌘K` on macOS) in the main window to search preferences directly; clicking outside the Settings sheet keeps your current page and search query open. Switch between **Sidebar** (collapsible to an icon rail) and **Top tabs** under **Settings › General › Navigation layout**.
- **Multiple accounts**: Click **+** in the sidebar (or **Settings › General › Add another account**) to connect additional Nextcloud accounts on the same server or different servers. Each account maintains independent folders, credentials, and network switching state. Expand **Account details** on any account page to inspect the active address, folder modes, last full check, and OS credential store.
- **Folder actions**: Open an account in the sidebar and select the **Folders** tab. Each folder card provides **Open**, **Pause / Resume**, and a `⋯` menu with **Check now**, file availability options (Windows), and **Stop syncing** (which removes the sync mapping while leaving all local and remote files intact).

### Windows On-Demand Files & Availability

On Windows 11, synced folders (both on-demand and full-file) add a **Nextcloud MyGo** shortcut to the File Explorer navigation pane that repairs itself automatically if removed or unpinned and unregisters automatically when all accounts or folders are removed; on-demand folders additionally register with Windows Cloud Files:

- **In the app** (`Folders` tab › folder `⋯` menu):
  - **On demand**: Keeps already downloaded files locally while newly synced remote files arrive as online-only placeholders.
  - **Always keep on this PC**: Downloads every file in the folder and keeps all future changes available offline.
  - **Free up space**: Dehydrates synced local files back to online-only placeholders to reclaim disk space (files remain safe on the server).
  - **Use on-demand files** (shown on full-file folders): Converts an existing full-file folder to on-demand placeholders in place without re-downloading or re-uploading existing files.
- **In File Explorer**: Right-click any file or subfolder inside a synced on-demand folder to choose Windows' native **Always keep on this device** or **Free up space** commands.

## 4. Multi-Address Network Switching

If you reach the same Nextcloud server over different addresses depending on where you are — for example `https://cloud.example.com` outside, `https://nc.lan.example.com` at home, and `https://nc.vpn.example.com` over EasyTier, Tailscale, or WireGuard — open the account's **Network** tab (or jump there from **Settings › Network**, where **Open Network** opens the selected account and **Back to settings** restores your Settings search):

### Adding a Trusted Address
1. Click **Add an address**, enter the alternate HTTPS URL, and label where it leads (**Home network**, **VPN**, or **Internet**; labels set default automatic preference order — Home > VPN > Internet — and never bypass security checks).
2. Review the server's TLS certificate details and click to approve sending this account's credentials to that exact HTTPS origin (going back to edit a checked address clears prior consent and requires a fresh check).
3. SyncD verifies that the address authenticates the exact same Nextcloud user UID and exposes the exact same WebDAV root and folder identities (`oc:id`) before allowing it to sync.

### Automatic vs. Fixed Address Policy
- **Automatic**: SyncD monitors network changes, sleep/wake transitions, and endpoint latency in the background. When a higher-priority or meaningfully faster verified address is stably reachable — or when the active address becomes unreachable — SyncD waits for any active sync cycle or file hydration to finish, drains old connections, and switches all folders of the account together.
- **Always use one address**: Pins the account to a single chosen address (or open any address card's `⋯` menu and click **Switch to this address** / **Always use this address**). If a requested manual switch cannot reach a safe point within 30 seconds because a large transfer is still running, SyncD leaves the current transfer undisturbed and records the postponed attempt in **Activity › Network**.

### Understanding Address Trust States & Actions
- **Verified**: Ready for automatic or manual use.
- **Waiting for verification**: Approved by you, currently unreachable or awaiting namespace verification; SyncD re-checks automatically when connectivity changes.
- **Sign-in not accepted**: The address rejected the stored app password (`HTTP 401`) without failing TLS or identity checks.
- **Security quarantine**: The address returned an invalid/changed TLS certificate, redirected to an untrusted host or plain HTTP, or answered with a different Nextcloud server/namespace. Quarantined addresses are **hard-blocked** and never retried automatically; only clicking **Verify again** after you inspect and fix the server lifts a quarantine.
- **Per-address `⋯` menu**: Every address card also lets you **Rename…** the display name or kind, **Open in browser**, **Copy address**, or **Remove this address** (for any non-primary address not currently active).

## 5. Reviewing Bulk Deletions and File Conflicts

Nextcloud MyGo never applies ambiguous or large destructive changes silently:

- **Bulk deletion protection**: When a sync cycle detects a large batch of deletions (or when an external storage mount on the server disappears), SyncD holds propagation before deleting anything and posts a review card on **Home** and **Activity**:
  - Choose **Review** to see this folder first, even after filtering history. Check the account, folder, direction (deletions on this computer vs. deletions on the server), total count, and affected top-level folder groups.
  - Click **Open folder** to inspect local files, **Decide later** to keep holding, or **Allow the deletions** (which asks for explicit confirmation once; proposals expire automatically after 10 minutes or if the set of deleted files changes, triggering a fresh check).
- **File conflicts**: When a file is modified on both your computer and the server between syncs, Nextcloud's engine downloads the server version and saves your local edit beside it as a conflict copy (`<name> (conflicted copy <date>)`) so zero work is lost. Open both files, merge what you need, and click **Mark as resolved** in **Activity**.

## 6. System Tray and Menu Bar

- **Background sync on window close**: Closing the main window hides Nextcloud MyGo to the Windows notification area or macOS menu bar while SyncD continues syncing in the background. On macOS, **Hide the Dock icon when the window is closed** (**Settings › General**, enabled by default) keeps your Dock clean until you reopen the window.
- **Tray / menu-bar icon & flyout**:
  - Displays a crisp Nextcloud three-ring icon with a live status badge (checkmark when up to date, animated spinner during active transfers, warning triangle when action is needed, pause bars when paused, dimmed disconnected cross when offline). Logo color and status badge color can be customized independently in **Settings › General**.
  - **Single-click** the icon to open the compact flyout showing overall status, items needing review, a scrollable folder list, **Show main window**, **Pause / Resume**, **Check now**, **Settings**, **Quit and keep syncing**, and **Quit and stop syncing**. **Double-click** the icon to open the main window directly, or **right-click** to open the native OS context menu.
- **Stopping sync completely**: **Quit and keep syncing** exits the graphical interface while SyncD continues running. Choose **Quit and stop syncing** in the tray flyout or context menu to shut down both the interface and SyncD cleanly.

## 7. Command-Line and Installer Options

### Application & Daemon Environment / Flags

| Command / Variable | Platform | Description |
|---|---|---|
| `nextcloud-mygo-syncd --version` | Windows, macOS | Prints a single JSON line with `version`, `protocol` (`major`, `minor`), `controlSchema`, and `engine`, then exits without starting SyncD. |
| `NEXTCLOUD_MYGO_PROFILE=<name>` | Windows, macOS | Runs the UI (and its paired SyncD or Windows installer) against an isolated user profile (`dev`, `work`, etc.) separate from the default profile. |
| `NEXTCLOUD_MYGO_MOCK=1` | Windows, macOS | Runs the UI against an in-memory demonstration backend (`syncd.Mock`) with labeled sample data; makes zero disk or network changes. Add `NEXTCLOUD_MYGO_FRESH=1` to preview first-run setup. |

### Windows Installer & Uninstaller (`setup.exe` / `uninstall.exe`)

| Command | Behavior |
|---|---|
| `nextcloud-mygo-<version>-windows-<arch>-setup.exe` | Opens the graphical per-user install / upgrade window. |
| `nextcloud-mygo-<version>-windows-<arch>-setup.exe -quiet` | Performs a silent console install or safe-point upgrade and launches the updated app. |
| `nextcloud-mygo-<version>-windows-<arch>-setup.exe -quiet -no-launch` | Performs a silent install or upgrade without starting the app afterward. |
| `uninstall.exe -uninstall` | Opens the graphical uninstaller: cleanly unregisters all Windows Cloud Files on-demand folders first (converting downloaded files back to normal files and removing online-only placeholders locally while server files stay untouched), then removes the application. |
| `uninstall.exe -uninstall -remove-user-data` | Pre-selects **Also remove my accounts and settings** (or executes it directly when paired with `-quiet`), revoking stored app passwords and deleting local Nextcloud MyGo profile settings while still preserving your synced local files. |

## 8. Local Data, Credentials, Updates and Uninstallation

### Local Storage & Credential Custody
- **Application passwords**: Stored exclusively in **Windows Credential Manager** or **macOS Keychain Services** (`Nextcloud-MyGo`). Choose **Sign in again** from an account's `⋯` menu to rotate credentials cleanly, or **Remove this account** to detach folders, delete local vault secrets, and request server app-password revocation while keeping local files intact.
- **Control DB & sync journals**:
  - **Windows**: `%LOCALAPPDATA%\Nextcloud-MyGo\syncd\<profile-hash>\` (`control.sqlite`, `journals/<folder-id>.sqlite`, and exported `diagnostics/`).
  - **macOS**: `~/Library/Application Support/Nextcloud-MyGo/syncd/<profile-hash>/` (with the `0700`-restricted local Unix socket under `~/Library/Caches/Nextcloud-MyGo/`).
  - **Never delete or hand-edit `journals/<folder-id>.sqlite`** — SyncD relies on each folder's journal to track synced file baselines safely across address switches.
- **UI display preferences**: Stored in `gui.json` under `%APPDATA%\Nextcloud-MyGo\` (Windows) or `~/Library/Application Support/Nextcloud-MyGo/` (macOS).

### Signed Safe-Point Updates
Official GitHub Releases ship Ed25519-signed full-package update archives so the UI and SyncD always upgrade together as a verified pair. Open **Settings › About & updates** to click **Check now** or enable **Check daily** (with manual installation, **When idle**, or **Every day at 03:00**). Before applying an update, Nextcloud MyGo requests a sync safe point from SyncD (`daemon.prepareUpdate`), writes a pre-update Control DB backup, shuts SyncD down cleanly, and swaps versions atomically.

### Clean Uninstallation
- **Windows**: Run **Uninstall Nextcloud MyGo** from Windows **Settings › Apps › Installed apps** (or run `%LOCALAPPDATA%\Programs\Nextcloud-MyGo\uninstall.exe -uninstall`). The uninstaller releases all Windows Cloud Files sync roots first (turning hydrated files back into regular local files and clearing online-only placeholders without touching server copies) and removes File Explorer navigation entries; check **Also remove my accounts and settings** if you also want to delete OS credentials and profile databases.
- **macOS**: Choose **Quit and stop syncing** from the menu-bar icon, then drag `Nextcloud MyGo.app` from `Applications` to Trash. If you also want to erase saved accounts and preferences, remove `~/Library/Application Support/Nextcloud-MyGo`, `~/Library/Caches/Nextcloud-MyGo`, and any `Nextcloud-MyGo` entries in **Keychain Access**.

## 9. Troubleshooting and Diagnostics

- **Service cannot connect at startup**: Open **Settings › Diagnostics** (also reachable directly from the startup status card whenever SyncD is unavailable):
  - **Missing or unpaired service**: Reinstall Nextcloud MyGo from an official release package so the UI and its paired `nextcloud-mygo-syncd` match.
  - **Access denied or elevated process**: Make sure neither Nextcloud MyGo nor SyncD was started as Administrator; quit any elevated instance and relaunch as your regular user.
  - **After a Mac restart**: If the previous service left a socket behind, the app checks whether it is still in use and retries startup automatically. You can also choose **Retry startup**. Keep the socket and lock files in place; if a stop cannot be confirmed, check **Diagnostics** before assuming sync has stopped.
  - **Profile busy**: Another instance of SyncD is already serving this profile, or an upgrade is finishing; wait a few seconds and click **Reconnect** or **Retry startup**.
  - **Diagnostic mode**: If SyncD entered crash backoff or diagnostic mode, **Settings › Diagnostics** displays SyncD's startup self-check report and offers **Restart sync service** while preserving your profile and sync journals.
- **Exporting a support bundle**: Open **Settings › Diagnostics** and click **Export support bundle** to write a sanitized local JSON snapshot (versions, capabilities, epochs, folder states, reason codes, and aggregate request counters). Support bundles never include passwords, tokens, URLs, filenames, local file paths, or file contents, and are never uploaded automatically.
