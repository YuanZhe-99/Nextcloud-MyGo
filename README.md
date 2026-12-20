# Nextcloud MyGo

**Nextcloud file sync that follows you across networks**

Nextcloud MyGo uses the Nextcloud Desktop sync engine. You can give the same account several
trusted addresses for a public connection, LAN or VPN. The client verifies each address and waits
for a safe point before switching. Your folders keep their existing sync journals.

[Download a test build](https://github.com/YuanZhe-99/Nextcloud-MyGo/releases/latest) ·
[Platform notes](doc/en-us/platform-notes.md) · [中文文档](doc/zh-cn/README.md)

| Platform | Package | File availability |
|---|---|---|
| Windows 11 on Arm | `arm64-setup.exe` | Full files and Cloud Files on demand |
| Windows 11 x64 | `x64-setup.exe` | Full files and Cloud Files on demand |
| Apple Silicon, macOS 14.4 or later | `macos-arm64.dmg` | Full files |

Compare each download with `SHA256SUMS` on the release page. Windows installers lack an
Authenticode signature. The macOS app has no Apple notarization. See [packaging](doc/en-us/packaging.md)
for signing, updates and installation details.

## Features

- Sign in through your browser. SyncD keeps credentials in the operating system's credential store.
- Sync folders in both directions, pause or resume them, and review conflicts and large deletions.
- Close the window while sync continues in the background.
- Review the current address and switch between verified addresses for one account.

## If the service cannot connect

Open the app as your usual desktop user. Check whether the message identifies a missing service,
an access denial, an occupied profile or a pairing problem. Use **Retry startup** or **Reconnect**
after addressing the cause. **Diagnostics** remains available before the first connection.
When the service can only provide diagnostics, the app can offer a restart. Keep your profile and
sync journals in place. See [service recovery](doc/en-us/gui.md) and [已验证范围](doc/zh-cn/platform-notes.md).

## Architecture

The application and SyncD ship together.

- **SyncD** — a C++/Qt background process of the current user. It links the upstream Nextcloud
  Desktop sync engine and owns sync, credentials, endpoint choice and recovery.
- **The interface** — a Go + [MyGo](https://github.com/egoist/mygo) application, talking to SyncD
  over an authenticated Windows named pipe or macOS Unix socket using JSON-RPC 2.0. It never reads
  the sync journals or credential store directly.

Nextcloud-MyGo keeps its own configuration, identity and update channel, separate from the official
client.

## Building from Source

See the [development guide](doc/en-us/development.md) for dependency setup, builds and verification.

## Documentation

- [English documentation](doc/en-us/README.md) · [中文文档](doc/zh-cn/README.md)

## Acknowledgements

- **[Nextcloud Desktop](https://github.com/nextcloud/desktop)** — for its open-source sync engine.
- **[MyGo](https://github.com/egoist/mygo)** — for its cross-platform desktop application framework.

## Open Source Licenses

Nextcloud-MyGo is licensed under [GPL-3.0](LICENSE). Third-party components and their licenses are
listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[doc/en-us/third-party.md](doc/en-us/third-party.md). Nextcloud and the Nextcloud logo are
trademarks of Nextcloud GmbH. This project is independent of Nextcloud GmbH.
