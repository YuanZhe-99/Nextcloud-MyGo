# Interface design

The native desktop design covers Windows and macOS. Each screen is a standalone HTML file. Open
[Home.html](Home.html) in a browser. A bar at the bottom of the page (not part of the design)
switches the screen, **Windows / macOS**, **System / Light / Dark** and **Sidebar / Rail / Top tabs**; the
choice is kept in the address (`?os=mac&theme=dark&nav=rail`) and on every link. The sidebar's
buttons work too (the theme button, Hide the sidebar).

They are a reference for layout, wording and states, not code: the interface is native MyGo
(`internal/gui`, [gui.md](../doc/en-us/gui.md)). Sample names, addresses and numbers are
illustrations.

| Screen | File |
|---|---|
| Home: sync now, the address in use, what needs you, every folder | [Home.html](Home.html) |
| An account: sign-in, the address in use, its folders and the folder menu | [Account.html](Account.html) |
| An account's network: addresses and trust steps, why this one, recent switches | [AccountNetwork.html](AccountNetwork.html) |
| Activity: the deletion review, a conflict, the history by day | [Activity.html](Activity.html) |
| Add an address (look, approve, verify) | [AddAddress.html](AddAddress.html) |
| No connection to SyncD (last known state, rail) | [States.html](States.html) |
| Settings: General; About & updates | [Settings.html](Settings.html), [SettingsAbout.html](SettingsAbout.html) |
| First run: your server, sign in, folders, Finder (macOS), ready | [SetupWelcome.html](SetupWelcome.html), [SetupSignIn.html](SetupSignIn.html), [SetupFolders.html](SetupFolders.html), [SetupFinder.html](SetupFinder.html), [SetupFinish.html](SetupFinish.html) |
| Tray flyout (Windows), menu bar popover (macOS) | [Tray.html](Tray.html) |

## Desktop layout

- **No system title bar.** The navigation sits on the window's material (Mica on Windows 11, the
  sidebar material on macOS); beside it one **pane**, a rounded box with a border and a faint
  shadow, 8 points from the window's edges and the navigation. The pane's 44-point **header** is
  the title bar: the page's icon, title and a line beside it, a status pill, the page's actions,
  and on Windows the window's own buttons after a separator.
- **Sidebar** (248 points): Hide the sidebar and **+** at the top (after the traffic lights on
  macOS); **Home** with the app's mark; **Accounts** with how many, a row per account (avatar with
  the state's dot on its corner, the server, the state in words); at the foot **Activity** (with
  how many wait), the appearance (system, light, dark in turn), the gear, and the overall state as
  a dot and a word. Folded, it is a **rail** of icons; Settings › General › Navigation can choose
  **top tabs** instead.
- **Notices** are cards under the header in the warning colour (or the accent for a choice, neutral
  for information), each with a round icon, one sentence and its one button.
- **Cards and lists:** cards on the surface colour with 12-point corners; lists are rounded boxes
  of rows separated by hairlines; a row starts with a tile or round avatar, then its title over one
  short line, and ends with a **state chip** (a light and a neutral word over a detail) and its icon buttons. Figures sit in tiles (label, value, detail).
- **Settings** is a sheet over the whole window, 64 points from its sides, 48 from its top and 32
  from its bottom: search and the sections on the left; a page is a title and one sentence, no
  wider than 720 points, then sections of rows — icon tile, title, one sentence, control.
- **Form dialogs** close with ×, Cancel or Escape, never with a click outside.
- **First run** is a tour shell: the step's drawn illustration (this computer seen from the front
  left above — a Windows Dev Kit or a Mac mini — and the server) on the window's material, the step
  in a pane beside it with the steps as dots, the language, Back and Continue. With Reduce Motion
  nothing moves by itself.
- **Wording:** for the person using the app; no reason codes, operation IDs, epochs or paths of
  internal state in the main interface.

## Windows and macOS

| | Windows 11 | macOS |
|---|---|---|
| Window material | Mica | sidebar material (`TitleBarHiddenInset`) |
| Window controls | drawn at the end of the top-right pane header, Windows 11 glyphs; stay above a sheet's dimming | traffic lights at the system's inset; the sidebar's top row, the rail and the top tabs share their centre line |
| Pane corners | 4 points (a corner meeting the window's never bulges past Windows' 8) | 14 points |
| Type | Segoe UI Variable | SF Pro (system font) |
| Background presence | tray icon and flyout | menu bar icon and popover; Hide the Dock icon while the window is closed |
| Words | this PC, File Explorer, Credential Manager, sign in to Windows | this Mac, Finder, Keychain, log in |
| On-demand files | Windows Cloud Files | Full files only. The Finder screen is a design study. |
| Folder paths | `C:\Users\Alex\Nextcloud\…` | `~/Nextcloud/…` |

## Tokens

MyGo's own light and dark themes, with zinc neutrals. The
accent follows the desktop's accent colour, drawn here with MyGo's blue.

| Token | Light | Dark |
|---|---|---|
| Window material (where the system gives none) | `#F4F4F5` (macOS `#ECECEE`) | `#111113` (macOS `#1C1C1F`) |
| Pane | `#FFFFFF` | `#18181B` |
| Surface: cards, tiles, secondary buttons | `#F4F4F5` | `#27272A` |
| Border | `#E4E4E7` | `#3F3F46` |
| Text / muted | `#18181B` / `#52525B` | `#FAFAFA` / `#A1A1AA` |
| Accent (fill / words) | `#2563EB` / `#1D4ED8` | `#3B82F6` / `#60A5FA` |
| Success (light / words) | `#16A34A` / `#15803D` | `#22C55E` / `#4ADE80` |
| Needs you (light / words) | `#D97706` / `#B45309` | `#F59E0B` / `#FBBF24` |
| Danger (light / words) | `#DC2626` / `#B91C1C` | `#EF4444` / `#F87171` |
| Nextcloud blue (the mark only) | `#0082C9` | `#0082C9` |

A status colour as words is darker in light (lighter in dark) than as a dot or a tint, so words
reach WCAG AA. Type: body 14, small 12 (nothing smaller), headings 16, page titles 20–28; numbers
that change in place use tabular figures. Radii: controls 8, cards 12, sheets and dialogs 14,
pills round. Icons are Lucide line icons (ISC). The mark is a placeholder for
the Nextcloud icon taken from the upstream release.

## Interaction details

- Settings and setup share **Use system language**, English, 简体中文, 繁體中文 and 日本語. The examples illustrate the selector. The native app uses the localized catalogs.
- Settings keeps the search field above the scrolling directory. Outside clicks preserve drafts. Drag the strip above the sheet to move the window. The close button on the sheet dismisses only Settings.
- A 224-point field column aligns the language, appearance, navigation and icon controls. Equal segments give way to a select for long labels. Below 490 points, fields move below their labels.
- Home shows sync status and the number of pending items. Open a review to see the account, folder and count in each direction. **Decide later** keeps the review pending. Approval needs a second confirmation.
- Account details expand above the folder and network tabs. Use the account’s Network tab to check the active address, why it changed and the verification status of each alternative. Changing a staged address requires a new check and consent.
- The tray keeps the main window action above Pause or Resume and Check now. Exiting the interface leaves sync running. Only the separate stop action requests a shutdown.
- The Finder screen is a design study. The macOS app currently syncs full files.
