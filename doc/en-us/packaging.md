# Packaging and installation

Nextcloud-MyGo ships one per-user installer per architecture. Each carries the UI, the SyncD it was
verified with and only the DLLs they load. Every package is a **test build** without an Authenticode
signature: there is no Windows code-signing certificate, so SmartScreen warns on the first install, and
the installer, the Apps entry and the shortcut say so. A package built with the update signing key also
has a [signed update](#signed-updates), which installed copies take in the app, off until the user turns
it on.

## Tooling

The installer is a small Go program, `packaging/windows/setup`, cross-compiled for the package's
architecture. MyGo's own NSIS installer was not used: NSIS writes an x86 `Uninstall.exe` into the
install folder, which an ARM64 package must not contain. An MSI built with WiX needs a .NET SDK and
WiX's license acceptance, and its custom actions would still need native code to stop SyncD. The Go
program needs nothing beyond the Go toolchain, runs natively on ARM64 and x64, talks to SyncD through
`internal/syncd`, and is checked by the same architecture checker as the rest of the package.

| Piece | Path | Role |
|---|---|---|
| Package script | `tools/package.ps1`, `tools/package-macos.sh` | builds the UI, stages and checks a package, builds the Windows installer or macOS `.app` and `.dmg` |
| Checker and stager | `tools/pkg` | DLL closure, manifest, PE and Mach-O architecture/closure checks, a running SyncD's report |
| Installer / uninstaller | `packaging/windows/setup` | Windows per-user install, upgrade and uninstall |
| Manifest and updater | `internal/release` | what a package contains, contracts, signed updates and macOS `.app` atomic swap |
| Install test | `tools/package-smoke.ps1` | Windows real install, reinstall, upgrade and uninstall on this machine |

## Building a package

```powershell
./tools/bootstrap-deps.ps1 -Architecture ARM64   # prints .dev/deps/env-arm64.json
./tools/build-syncd.ps1 -Architecture ARM64 -QtPrefix <target Qt> -QtHostPrefix <host Qt>
./tools/package.ps1 -Arch ARM64        # or x64; SyncD from build/syncd-<Arch>
go run ./tools/pkg check -arch ARM64 build/package/ARM64/Nextcloud-MyGo-0.1.0-ARM64
./tools/package-smoke.ps1 -Setup build/package/Nextcloud-MyGo-0.1.0-arm64-setup.exe
```

For an upgrade test between two versions:

```powershell
./tools/package.ps1 -Arch ARM64 -TestVersion 0.1.1
./tools/package-smoke.ps1 -Setup build/package/Nextcloud-MyGo-0.1.0-arm64-setup.exe `
    -UpgradeTo build/package/Nextcloud-MyGo-0.1.1-testversion-arm64-setup.exe
```

`tools/package.ps1` reads the SyncD build's `CMakeCache.txt` for its upstream build and that build's
prefixes (Qt, native dependencies, vcpkg), so DLLs come only from the trees SyncD was linked against,
plus the newest Visual C++ runtime of the installed Visual Studio. Every step has a deadline. It writes
`build/package/<Arch>/Nextcloud-MyGo-<version>-<Arch>/` and
`build/package/Nextcloud-MyGo-<version>-<arch>-setup.exe` (`-test-setup.exe` before 0.1.3), and installs nothing. After staging it
runs the staged SyncD's `--version` and fails unless its version, Control schema and protocol match the
manifest, so a package never pairs a UI with a SyncD built from other sources.

### Test version

`-TestVersion X.Y.Z` builds a package of another version for upgrade tests, without editing
`mygo.json` or `internal/version`. It configures a SyncD tree of its own, `build/syncd-<Arch>-testversion`,
with the Qt prefix, host Qt and upstream build of `-SyncDBuild`'s CMake cache, `BUILD_TESTING=OFF` and
`SYNCD_TEST_VERSION=X.Y.Z` (which replaces `PROJECT_VERSION` as `SYNCD_VERSION`), and builds only SyncD and
the CFAPI plugin there; `-SyncDBuild` is never written. The UI is linked with
`MYGO_LDFLAGS=-X .../internal/version.Version=X.Y.Z` (`Version` is a variable for this), and the stager
gets `-test-version`, which sets the manifest's version and `testVersion: true`. The output is
`build/package/<Arch>-testversion/` and `Nextcloud-MyGo-X.Y.Z-testversion-<arch>-setup.exe`; its
installer says the version was stamped for a test. The UI executable's file properties keep
`mygo.json`'s version. Such a package is never a release.

### License texts

No package is made without the license texts of what it ships (GPL obligations, PLAN.md §16.5).
`tools/package.ps1` runs `tools/licenses.ps1` for the SyncD build ([CI](ci.md#license-bundle)) and passes
the result to the stager as `-notices`. `pkg stage` refuses before writing anything when `-notices` is
missing or lacks one of `LICENSE.txt`, `THIRD_PARTY_NOTICES.md`, `SOURCE.txt`, Nextcloud Desktop's
`COPYING`, the texts of the Qt modules qtbase, qt5compat, qtsvg and qtwebsockets, of OpenSSL, SQLite, zlib,
QtKeychain, KArchive and libp11, and the Go license. The native texts exist only in prefixes built by
`tools/bootstrap-deps.ps1`, so packages are built from those; the hand-assembled `.dev` trees are not a
source for packages, and `tools/licenses.ps1` says to rebuild with the bootstrap.

The installed copy keeps the bundle in its version directory: `LICENSE.txt` (GPL-3.0),
`THIRD_PARTY_NOTICES.md`, `SOURCE.txt` (where the corresponding source is) and `licenses\<component>\`.
These files are listed and hashed in `manifest.json` like every other file, so the installer verifies them,
and an upgrade or uninstall replaces or removes them with the directory. The release's
`Nextcloud-MyGo-<version>-licenses.zip` holds the same bundle per architecture.

The stager starts from the two executables, the Qt plugins `tls/qopensslbackend.dll` and
`sqldrivers/qsqlite.dll` and `uninstall.exe`, follows every normal and delay-load import, copies each
DLL it finds in the search directories and stops at an import that is neither found there nor part of
Windows. `libssl-3-<arch>.dll` and `libcrypto-3-<arch>.dll` are added by name (`-runtime`): Qt's
OpenSSL backend opens them at run time instead of importing them. The Visual C++ runtime is always
shipped, never taken from an installed redistributable. SyncD imports upstream's CFAPI plugin
(`nextcloudsync_vfs_cfapi.dll`), so the closure stages it beside SyncD, where upstream loads it by
name; its shell extension is not built and no Explorer-loaded DLL is shipped.
It writes `qt.conf` so that Qt loads plugins only from the version directory's `plugins`.

## Package layout

```text
%LOCALAPPDATA%\Programs\Nextcloud-MyGo\
  install.json                 {"current": "versions/0.1.0-1a2b3c4d"}
  uninstall.exe                copy of the current version's uninstaller
  versions\0.1.0-1a2b3c4d\
    Nextcloud-MyGo.exe         UI
    nextcloud-mygo-syncd.exe   SyncD
    Qt6*.dll, nextcloudsync.dll, qt6keychain.dll, libssl-3-*.dll, sqlite3.dll, MSVCP140*.dll, ...
    plugins\tls\qopensslbackend.dll
    plugins\sqldrivers\qsqlite.dll
    qt.conf, sync-exclude.lst, manifest.json, LICENSE.txt, THIRD_PARTY_NOTICES.md, SOURCE.txt, licenses\
```

User data stays where the processes keep it, outside the install folder: SyncD's profile under
`%LOCALAPPDATA%\Nextcloud-MyGo\syncd\<profile hash>` and the interface settings under
`%APPDATA%\Nextcloud-MyGo`.

## Manifest

`manifest.json` records the product, version and architecture; `testBuild: true`, `signed: false` and
`autoUpdate: false`; `testVersion: true` only in a `-TestVersion` package; each half's executable and protocol version (from `protocol/contract.json`);
SyncD's Control schema (read from the one `PRAGMA user_version=` assignment in `backend/control.cpp`;
staging fails if there is not exactly one); and every file's size and SHA-256. The installer verifies
the extracted files against it before the new version can become current.

## Architecture check

`go run ./tools/pkg check -arch ARM64|x64 <dir or file>...` needs no server and no Windows APIs. It
reads every file that starts with `MZ`, whatever its name, and fails on:

| Finding | Rule |
|---|---|
| x64 or x86 image in an ARM64 package, ARM64 or x86 in an x64 package | fail |
| ARM64EC image (AMD64 machine with CHPE metadata) | fail |
| ARM64X image (ARM64 machine with CHPE metadata) | fail, except the Visual C++ runtime |
| import that neither the package nor Windows provides | fail |
| Visual C++ runtime import satisfied only by an installed redistributable | fail |
| `nextcloud-mygo-syncd.exe` without an icon resource (`RT_GROUP_ICON`), which Explorer shows for its sync roots | fail |
| `uninstall.exe` or `Nextcloud-MyGo-*-setup.exe` without an icon resource (from 0.1.3) | fail |

Microsoft ships the ARM64 Visual C++ runtime only as ARM64X. An ARM64 process maps its ARM64 code and
never its ARM64EC code, so it runs natively; the checker prints each such file as a note. Every
other hybrid image fails. The user accepted this exception on 2026-11-12. Its tests build synthetic PE files, so CI runs them anywhere.

## Install and upgrade

From 0.1.3 setup and `uninstall.exe` are windowed programs (Windows GUI subsystem, `ui_windows.go`): the
Nextcloud icon, "Nextcloud MyGo" and the version, one message, a progress bar with the current step,
and Install, Remove, Finish or Close with Cancel. The install screen says whether it installs, updates
the installed version (accounts, settings and synced files stay) or reinstalls, with one quiet line that
the copy is not signed by a publisher (and, for a `-TestVersion` package, that its version was stamped
for a test); the console's "TEST BUILD" line is gone, while the manifest, the Apps entry and the
shortcut still say test build. After Install it shows each step, then Open Nextcloud MyGo (ticked) with
Finish; a refusal shows "Setup did not finish." with the same message as below and Close. Nothing can be
closed while the work runs. The uninstall screen asks "Remove Nextcloud MyGo?", says that synced files
stay, and offers Also remove my accounts and settings (`-remove-user-data` ticks it). Both executables
carry the icon, version details (FileDescription "Nextcloud MyGo Setup" or "Nextcloud MyGo Uninstall",
ProductName, FileVersion and ProductVersion, LegalCopyright) and a manifest (Common Controls 6, per-monitor
DPI awareness, `asInvoker`, so Windows never elevates it). `pkg resources` writes them as a COFF object
(`rsrc_windows_<goarch>.syso`, standard library only) that `tools/package.ps1` places before each build
and removes afterwards; `go build` without it still works, without icon or manifest.

| Flag | Behavior |
|---|---|
| none | the window, waiting for Install |
| `-uninstall` [`-remove-user-data`] | the uninstall window |
| `-update` | the progress window at once, no click; on success "updated", then it closes after 2 s and the new version starts; on a failure after it closed the interface it starts the installed interface again |
| `-quiet` | no window; the console output of earlier versions (`tools/package-smoke.ps1` uses it) |
| `-no-launch` | do not start the app afterwards |

The step lines always go to standard output too, so the in-app update keeps them in `update\setup.log`.
`-update` or `-no-launch` with `-uninstall`, `-remove-user-data` without it, and unknown arguments are
refused with exit code 2 (as is Cancel); a failure exits with 1.

The installer refuses before writing anything when:

- Windows runs on another architecture than the package (an x64 package on ARM64 would run
  emulated);
- the installed version is newer, or its Control schema is newer (PLAN.md §16.3);
- the installed package is for the other architecture: uninstall first; files and settings stay;
- setup itself runs with the full token of a UAC administrator (Run as administrator, or Windows'
  installer detection on a setup without a manifest, as 0.1.2's was): it would start the app elevated,
  which the app never is. An account without UAC's split token runs everything at one level and may
  install.

Otherwise it installs, reinstalls or upgrades in this order:

1. Extract into a new `versions\<version>-<random>.partial`, verify it against the manifest, then
   rename it. A failure removes only the partial directory.
2. Close the interface (a stateless client) so that it cannot start SyncD again; SyncD's pipe serves
   one client at a time, so this also frees it for setup.
3. If the installed version's SyncD runs for this profile, connect to it without ever starting one
   (`syncd.ConnectRemote`) and ask for the update safe point, `daemon.prepareUpdate(<version being
   installed>)`. A deletion waiting for review (`DECISION_PENDING`) stops the install at once:
   installing never decides it. A switch, renewal, address check or sign-in still running, the
   running cycle not yet finished (`QUIESCE_STALLED`) or no answer yet is retried every second for up
   to 2 minutes; then, like any other refusal, the install stops. A SyncD that exits meanwhile needs
   nothing. A stop removes the new directory, starts the closed interface again and leaves SyncD
   running; setup says why (below).
4. Send `daemon.shutdown` to SyncD and wait up to 30 seconds; a SyncD that does not stop is
   terminated, which it recovers from like any crash. If a process survives, the new directory is
   removed and the installed version stays current.
5. Copy `uninstall.exe` to the root, point `install.json`, the Start menu shortcut and the Apps entry
   at the new directory, and move startup entries that start this install to the new UI, keeping
   their arguments and the user's Task Manager on/off choice.
6. Remove the other version directories, then start the new UI, which starts its own SyncD.

What setup prints when it stops at step 3, each followed by "the installed version was kept":

| Case | Message |
|---|---|
| app running as administrator (checked before anything is closed, also by the uninstall) | Nextcloud MyGo is running as administrator, so setup cannot close it. Quit Nextcloud MyGo from its tray icon (Quit and stop syncing), then run setup again |
| deletion waiting | Nextcloud MyGo is waiting for you to review a deletion. Open Nextcloud MyGo, review it, then run setup again |
| still busy after 2 minutes | Nextcloud MyGo is still busy (signing in, checking or switching a server address, or finishing a sync) and did not get ready within 2 minutes. Wait a few minutes, then run setup again |
| no answer after 2 minutes | Nextcloud MyGo's background sync is running but did not answer within 2 minutes. Quit Nextcloud MyGo from its tray icon, then run setup again |
| any other refusal | Nextcloud MyGo could not get ready for the update. Quit Nextcloud MyGo from its tray icon, then run setup again |

Only the profile's SyncD running from the installed version directory is prepared; another SyncD
process under the install root (another profile's) is only stopped as in step 4. The uninstall
stops SyncD as in steps 2 and 4, without the safe point.

A new SyncD never shares a directory with another version's Qt DLLs, and the previous version is
removed only after the new one is complete and current. The same rules make a same-version
reinstall a full switch to a fresh directory.

## Signed updates

An update is the per-user installer of the new version, delivered through MyGo's update format and
keys, so that the UI and SyncD still change together through the steps above (PLAN.md §16.2). MyGo's own
`Update.Install` is not used: it replaces the files of the running app's directory, which here would put
a new UI beside the old SyncD and its Qt DLLs.

| Piece | Where | What |
|---|---|---|
| Key pair | `mygo keygen`; the public key in `mygo.json` `updates.publicKey`, the private key only in the GitHub secret `MYGO_UPDATER_PRIVATE_KEY` | Ed25519, base64, as MyGo stores them |
| Archive | `Nextcloud-MyGo-<version>-<arch>-update.zip` (Windows) or `Nextcloud-MyGo-<version>-macos-<arch>-update.zip` (macOS) | `update.json` (`product`, `os`, `version`, `arch`) and `setup.exe` (Windows) or `Nextcloud MyGo.app/` preserving symlinks and permissions (macOS) |
| Manifest | `update-windows-<goarch>.json` (`arm64`, `amd64`) or `update-darwin-arm64.json` | MyGo's manifest: `version`, `notes`, `date`, the archive's `url` (relative to the manifest), `size`, and `signature`, Ed25519 over the archive's SHA-256 |
| Feed | `https://github.com/<updates.github>/releases/latest/download/` | the latest release |

`tools/package.ps1` makes them when `MYGO_UPDATER_PRIVATE_KEY` is set: it links `release.UpdateFeed`
and `release.UpdateKey` (mygo.json's key) into the UI and, after the installer is checked, runs
`pkg sign-update`, which refuses a private key that does not belong to that public key and writes both
files to `build/package/update-<Arch>/`. `mygo build` never gets the key (its own archive would hold the
UI alone; it warns that it is not signing an update). Without the key, as in every local build, the UI has
no feed, offers no update and says so, and no update file is written. `-UpdatePublicKey`, with
`-TestVersion` only, trusts another key, for tests with a throwaway `mygo keygen` pair.

The installed interface (`internal/gui`, [Updates](gui.md#updates)) reads the manifest, and only for a
newer version downloads the archive into `update\` in the install folder (the uninstall removes it; the
next start clears it), checks its size and signature against its built-in key, and refuses it unless the
signed `update.json` names Nextcloud-MyGo, the manifest's version, this architecture and a version newer
than the running one: the manifest is not signed, so a changed one can neither offer an older signed
package nor another architecture's. It then asks SyncD for the safe point, stops it there
(`daemon.shutdown`, waiting up to 30 seconds for the connection to end) and starts `setup.exe -update`
(`release.StartSetup`, output in `update\setup.log`); setup closes the interface and runs steps 1 to 6,
finding no SyncD to prepare, so every refusal and failure above keeps the installed version. If the
stop reply is lost or the service is still connected after 30 seconds, the interface aborts the
update before setup and resumes supervision. The same recovery applies if setup refuses early.
Only a missing endpoint can trigger a launch. This also protects a service that is still running. Until
0.1.2 the interface left SyncD held at the safe point and setup asked again; SyncD refuses a second request
while one holds, so setup waited out its 2 minutes and stopped, and no in-app update ever installed. Only HTTPS is fetched,
or HTTP to a loopback address for tests; a redirect may not leave HTTPS.

## Uninstall

`uninstall.exe -uninstall` (the Apps entry's command) runs in this order, so that no program file goes
while an on-demand folder may still be registered (its online-only files could no longer be opened):

1. Close the interface (a stateless client), as above.
2. Start the profile's installed SyncD and call `folders.remove` for every on-demand folder. SyncD ends
   the folder's Windows sync root registration: downloaded files become ordinary files, online-only
   placeholders are deleted locally (the server keeps them), and the journal, the accounts and the
   settings stay. First the uninstall waits up to 20 seconds for an automatic conversion that is still
   pending to settle ([on-demand](on-demand.md#automatic-conversion-of-full-file-folders)); a busy
   answer (a running cycle, a switch, a sign-in renewal) is asked again every second for up to 5
   minutes. Full-file folders are untouched. With `-remove-user-data` SyncD then also removes each
   account through `accounts.remove`, which deletes its saved credential and revokes its app password
   on the server. An unconfirmed revocation is reported and does not block the uninstall.
3. Shut SyncD down and check that Windows has no `Nextcloud-MyGo!<SID>!` sync root left for the
   profile's accounts. Another profile's roots stay. With `-remove-user-data` the profile's SyncD data and
   interface settings are then deleted.
4. Remove leftover HKCU navigation entries tagged exactly `ApplicationName=Nextcloud-MyGo` (never the
   official client's `Nextcloud`); an entry that a live root of another profile names as its `NamespaceCLSID`
   (the shared entry from 0.1.2), or whose target is such a root (0.1.1), is kept.
5. Remove this install's startup entries, the shortcut, the Apps entry and the install folder.
   Accounts, settings and synced files are otherwise kept. The running `uninstall.exe` is removed by a
   helper that retries once a second for up to 10 minutes, since the window stays on its result until
   closed (`removeLater`).

If step 2 or 3 fails, nothing is removed, the interface is started again so the folder can be removed
there, and setup exits 1 naming the folder's local path. With no installed SyncD, or one that does not
start, the uninstall goes on only when Windows has no Nextcloud-MyGo sync root of this user; otherwise
it stops with the roots named. An account SyncD cannot remove keeps the user data in place and is
reported once the program is gone. The uninstall never touches synced folders beyond releasing the
on-demand folders as described, or server content. Folders are removed bottom-up by path, not with Go's `os.RemoveAll`
([upstream](upstream.md#go)). `tools/package-smoke.ps1` asserts that an uninstall leaves no new sync root or navigation
entry.

Known limits:

- Only the running (default) profile is handled; another profile's registrations stay.
- A registration with no folder behind it (for example after the Control DB was lost) blocks the
  uninstall, and the interface has no way yet to remove it.
- Downgrade: 0.1.0 refuses a Control schema 12 database, in the installer and in SyncD. The supported
  way back is to remove the folders in 0.1.1 first, then reinstall 0.1.0.

The installer and uninstaller act on the default profile; `NEXTCLOUD_MYGO_PROFILE` selects a
development profile, as it does for the interface.

## Coexistence with the official client

The install folder, Apps entry (key `Nextcloud-MyGo`), shortcut, configuration directories and pipe
names are Nextcloud-MyGo's own. The Start menu shortcut and the Apps entry show the display name
**Nextcloud MyGo**; folders, keys and executables keep `Nextcloud-MyGo`. The installer registers no URL scheme (`nc://`) or file association, and
reads or changes nothing of the official client. Startup entries are matched by the executable they
start, so other applications' entries stay untouched.

## macOS application bundle and DMG

From 0.2.0, `tools/package-macos.sh --arch arm64` builds `build/package/macos-arm64/Nextcloud MyGo.app`
and `build/package/Nextcloud-MyGo-<version>-macos-arm64.dmg` (with an `Applications` symlink) for
Apple Silicon Macs running macOS 14.4+:

```text
Nextcloud MyGo.app/
  Contents/
    Info.plist
    MacOS/
      Nextcloud-MyGo           UI (CGO_ENABLED=0 arm64)
      nextcloud-mygo-syncd     SyncD (native arm64)
    Frameworks/
      Qt*.framework            thinned to pure arm64, @rpath install names
      libnextcloudsync.0.dylib, libnextcloud_csync.0.dylib, libqt6keychain.1.dylib,
      libKF6Archive.6.dylib, libssl.3.dylib, libcrypto.3.dylib, libsqlite3.dylib,
      libz.1.3.2.dylib, libp11.3.dylib
    PlugIns/
      tls/libqopensslbackend.dylib
      sqldrivers/libqsqlite.dylib
    Resources/
      AppIcon.icns, qt.conf, sync-exclude.lst, manifest.json,
      LICENSE.txt, THIRD_PARTY_NOTICES.md, SOURCE.txt, licenses/
```

Data files (`qt.conf`, `sync-exclude.lst`, `manifest.json`, notices) live in `Contents/Resources/`
so `Contents/MacOS/` contains only Mach-O executables and `codesign --verify --deep --strict` seals
the bundle cleanly. Universal Qt frameworks and plugins are thinned to pure `arm64` (`lipo -thin arm64`)
and every binary is checked by `go run ./tools/pkg check -os darwin -arch ARM64 "Nextcloud MyGo.app"`,
which rejects universal/foreign Mach-O slices, unresolved or non-system/Homebrew dylib references,
non-bundle `LC_RPATH` entries, deployment targets above `LSMinimumSystemVersion`, escaping or broken
symlinks, non-executable files in `Contents/MacOS/`, and incomplete license bundles.

Code signing uses `MACOS_SIGNING_IDENTITY` when set (in CI releases, a persistent Apple Development
certificate so macOS Keychain trust persists across updates; not notarized by Apple) and falls back
to ad-hoc signing (`-`) for local builds and forks. In-app updates stage the verified `.app` under
`~/Library/Caches/Nextcloud-MyGo/update/`, stop SyncD at the safe point, and launch the staged
binary with `-apply-update` (`release.ApplyMacUpdate`) to wait for the old UI to exit, atomically
swap the `.app` bundle (with rollback on failure) and relaunch it.

## Verified

macOS ARM64 (Apple Silicon, macOS 27.2.1, Xcode 27.2), 2026-12-12 (0.2.0):

- `./tools/package-macos.sh --arch arm64` built `Nextcloud-MyGo-0.2.0-macos-arm64.dmg` (27.2 MB) in
  14 s with ad-hoc signing: `codesign --verify --deep --strict` valid on disk; `tools/pkg check -os
  darwin -arch ARM64` passed on all 24 Mach-O files (pure native ARM64, `minos <= 14.4`, every dylib
  and rpath resolved inside the bundle or macOS); bundled `nextcloud-mygo-syncd --version` matched
  `Contents/Resources/manifest.json` (0.2.0, protocol 1.13, Control schema 13); real Unix-socket Go
  tests (`internal/syncd` and `internal/gui`) passed against the bundled SyncD with
  `QT_PLUGIN_PATH=/nonexistent`.
- Unit tests (`internal/release`, `tools/pkg`) verified macOS symlink-preserving signed update
  roundtrips, escaping-symlink refusal, OS mismatch refusal, atomic `.app` swap and downgrade/schema
  refusal, and synthetic Mach-O universal/Homebrew/rpath rejection. Not verified locally: persistent
  Apple Development signing in GitHub Actions, Gatekeeper first-launch prompt, live in-app update
  from a published GitHub release, and real-server sync on macOS.

ARM64 (Windows 11 on ARM64 hardware), 2026-11-12:

- both packages built (`tools/package.ps1`, 15 s and 16 s) and checked: ARM64, 28 PE files,
  native ARM64, with the Visual C++ runtime as ARM64X; x64, 29 PE files, native x64;
  cross-checking either package against the other architecture fails;
- `tools/package-smoke.ps1` on the ARM64 installer (25 s): install and launch; the UI and the
  SyncD it started run from the version directory as machine `0xAA64` (`GetProcessInformation`), and
  every module SyncD loaded came from the version directory or Windows, with no packaged DLL taken
  from an installed copy; reinstall over the running
  version moved to a fresh directory, stopped SyncD through `daemon.shutdown` without termination,
  removed the old directory and moved the startup entry; uninstall left no process, startup entry,
  shortcut, Apps entry or program file and kept the profile data; a second install and
  `-remove-user-data` removed the profile data and settings; the official client's `nc` registration,
  configuration folder and Apps entries were unchanged;
- the x64 installer refuses to run on ARM64;
- the update safe point and an upgrade between two versions (`tools/package-smoke.ps1 -UpgradeTo`,
  36 s): the 0.1.0 package (SyncD built before this change) and a `-TestVersion 0.1.1` package (16 s
  with its SyncD tree already built; a first build of that tree took 56 s) built from the committed
  sources plus this change. The same-version reinstall (3.7 s) and the upgrade over the running copy
  (3.8 s) each printed `SyncD is ready` before `daemon.shutdown`; the upgrade wrote a new
  `control.pre-update.*.sqlite`; the new SyncD reported version 0.1.1 and `startupReport`
  `previousVersion` 0.1.0, schema 11 to 11, self-check `passed`; the pause of every folder set before
  the upgrade was kept; uninstall then left nothing. Before the interface was closed first, a reinstall
  stopped after 2 minutes with the no-answer message, removed its new directory and kept the
  installed version: SyncD's pipe serves one client at a time.
- the signed update path (`tools/package-smoke.ps1 -UpdateDir`, 41 s in all): a throwaway `mygo keygen`
  pair, the 0.1.0 package built without a key (no update channel) and a `-TestVersion 0.1.1` package
  with its signed update (21 s). `TestInstalledUpdate` served the update directory over loopback HTTP,
  read the manifest, downloaded the 37 MB archive, verified its signature and `update.json`, and started
  its installer with `release.StartSetup` (5.0 s): setup closed the running 0.1.0 interface, printed
  `SyncD is ready`, switched to 0.1.1 and removed 0.1.0; SyncD 0.1.1 reported previous version 0.1.0,
  schema 11 to 11, self-check `passed`, every folder still paused; both uninstalls left nothing and the
  throwaway keys were deleted. Unit tests (`internal/release`) refuse a wrong key, a changed archive, a
  changed manifest signature, version or size, an x64 update served as ARM64 and a version not newer.

Not verified: installing the x64 package (needs x64 hardware); which TLS backend SyncD loads at its
first network request (no server in this run); `-remove-user-data` with a signed-in account; a
failed install on real hardware (covered by unit tests only); the deletion-waiting and still-busy
refusals of the safe point on a real install (unit tests only, `TestPrepare`); an upgrade with a
signed-in account or a Control schema change; the installed interface itself starting the update (the
test plays its part, so the interface's `PrepareUpdate` and its own handover are unit-level only); a
release signed with the project key and read from GitHub; an interrupted download or a failing setup in
the in-app path on a real install. For 0.1.1, the uninstall that releases a real on-demand folder, the
upgrade from an installed 0.1.0 and the package icon in Explorer are not verified either (see
[platform notes](platform-notes.md)).

## What SyncD needs to provide

SyncD now provides all four. The installer uses `daemon.prepareUpdate` and `ConnectRemote`
(step 3) and `tools/package.ps1` checks `--version` against the manifest:

- `daemon.prepareUpdate(targetVersion)` ([IPC](ipc.md)): the safe point of PLAN.md §16.2 (no new
  cycle, the running one finished, a consistent Control copy `control.pre-update.<id>.sqlite`), sent
  in step 3 before `daemon.shutdown`; after the new SyncD starts,
  `snapshot.daemon.startupReport` gives the previous version and schema, the new schema and the
  self-check result with its reason codes (`go run ./tools/pkg report` prints it).
- `internal/syncd.ConnectRemote(ctx, profile, executable)`: a client that never starts SyncD.
- `nextcloud-mygo-syncd.exe --version` prints one JSON line, `{"version", "protocol": {"major",
  "minor"}, "controlSchema", "engine"}`, without a profile. The manifest's schema is still read from
  source; packaging fails when the two differ.
- With a `qt.conf` beside the executable (the installed layout) SyncD calls
  `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_APPLICATION_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32)`
  and `SetDllDirectory("")` before loading anything and removes `QT_PLUGIN_PATH`, so DLLs and Qt
  plugins come only from the version directory and Windows; a development build has no `qt.conf`
  and keeps its PATH. Not yet verified in an installed package.
