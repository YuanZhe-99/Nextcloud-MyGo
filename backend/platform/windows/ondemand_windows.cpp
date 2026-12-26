// SPDX-License-Identifier: GPL-3.0-only
// windows.h and winternl.h (NTSTATUS) must precede cfapi.h.
#include <windows.h>
#include <winternl.h>

#include <cfapi.h>
#include <shlobj.h>

#include "account.h"
#include "common/filesystembase.h"
#include "common/path.h"
#include "common/syncjournaldb.h"
#include "common/syncjournalfilerecord.h"
#include "common/vfs.h"
#include "platform/ondemand.h"
#include "syncfileitem.h"
#include "vfs/cfapi/cfapiwrapper.h"
#include <QCoreApplication>
#include <QDeadlineTimer>
#include <QDir>
#include <QFileInfo>
#include <QMap>
#include <QScopeGuard>
#include <QSet>
#include <QUuid>
#include <QVariant>
#include <sddl.h>
#include <stdexcept>
#include <vector>

namespace {
constexpr auto syncRoots =
    LR"(SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager)";

/// nativeRoot is the root as upstream registers it: native separators and one
/// trailing backslash.
QString nativeRoot(const QString &path) {
  auto native = QDir::toNativeSeparators(QDir::cleanPath(path));
  if (!native.endsWith('\\'))
    native += '\\';
  return native;
}

/// sameRoot compares registered and leased roots case-insensitively, ignoring
/// trailing separators (NTFS names are case-insensitive for this user).
bool sameRoot(const QString &a, const QString &b) {
  return nativeRoot(a).compare(nativeRoot(b), Qt::CaseInsensitive) == 0;
}

/// userSid reads the process owner's string SID, the second part of every sync
/// root ID of this user.
QString userSid() {
  HANDLE token = nullptr;
  if (!OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &token))
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
  const auto close = qScopeGuard([&] { CloseHandle(token); });
  DWORD size = 0;
  GetTokenInformation(token, TokenUser, nullptr, 0, &size);
  std::vector<BYTE> data(size);
  LPWSTR text = nullptr;
  if (!GetTokenInformation(token, TokenUser, data.data(), size, &size) ||
      !ConvertSidToStringSidW(
          reinterpret_cast<const TOKEN_USER *>(data.data())->User.Sid, &text))
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
  const auto sid = QString::fromWCharArray(text);
  LocalFree(text);
  return sid;
}

/// registeredRoot reads the local root recorded for one sync root ID.
/// Returns: empty when the ID is not registered.
QString registeredRoot(const QString &id, const QString &sid) {
  const auto key =
      QString::fromWCharArray(syncRoots) + '\\' + id + "\\UserSyncRoots";
  wchar_t value[MAX_PATH * 4]{};
  DWORD bytes = sizeof(value) - sizeof(wchar_t);
  if (RegGetValueW(HKEY_LOCAL_MACHINE, reinterpret_cast<LPCWSTR>(key.utf16()),
                   reinterpret_cast<LPCWSTR>(sid.utf16()), RRF_RT_REG_SZ,
                   nullptr, value, &bytes) != ERROR_SUCCESS)
    return {};
  return QString::fromWCharArray(value);
}

/// syncRootId names this folder's registration (upstream's provider!SID!
/// account!alias format).
QString syncRootId(const OnDemandRoot::Identity &identity, const QString &sid) {
  return QString(OnDemandRoot::provider) + '!' + sid + '!' + identity.account +
         '!' + identity.folder;
}

/// placeholderState reads the Cloud Files state of a directory entry without
/// opening it, so no hydration or population is requested.
CF_PLACEHOLDER_STATE placeholderState(const WIN32_FIND_DATAW &entry) {
  return CfGetPlaceholderStateFromFindData(&entry);
}

/// revertPlaceholder turns a placeholder whose content is on disk into an
/// ordinary file or directory.
bool revertPlaceholder(const QString &path) {
  auto handle = CreateFileW(
      reinterpret_cast<LPCWSTR>(path.utf16()),
      FILE_READ_ATTRIBUTES | FILE_WRITE_ATTRIBUTES,
      FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, nullptr,
      OPEN_EXISTING, FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT,
      nullptr);
  if (handle == INVALID_HANDLE_VALUE)
    return false;
  const auto result = CfRevertPlaceholder(handle, CF_REVERT_FLAG_NONE, nullptr);
  CloseHandle(handle);
  return SUCCEEDED(result);
}

/// releaseTree reverts hydrated placeholders below root and deletes
/// online-only ones; it never deletes an entry whose content is on disk.
/// Returns: false when an entry could not be released.
bool releaseTree(const QString &root) {
  // After the VFS disconnects, Windows can refuse even a plain child
  // directory with ERROR_FLT_INVALID_NAME_REQUEST. Keep a local-only
  // connection for the walk without installing hydration callbacks.
  CF_CONNECTION_KEY key{};
  const CF_CALLBACK_REGISTRATION callbacks[] = {CF_CALLBACK_REGISTRATION_END};
  if (FAILED(CfConnectSyncRoot(
          reinterpret_cast<LPCWSTR>(root.utf16()), callbacks, nullptr,
          CF_CONNECT_FLAG_BLOCK_SELF_IMPLICIT_HYDRATION, &key)))
    return false;
  const auto disconnect = qScopeGuard([&] { CfDisconnectSyncRoot(key); });
  alignas(FILE_ID_EXTD_DIR_INFO) BYTE buffer[32768];
  QStringList pending{root}, directories;
  while (!pending.isEmpty()) {
    const auto directory = pending.takeLast();
    directories.append(directory);
    const auto longPath = OCC::FileSystem::longWinPath(directory);
    const auto handle =
        CreateFileW(reinterpret_cast<LPCWSTR>(longPath.utf16()),
                    FILE_LIST_DIRECTORY | FILE_READ_ATTRIBUTES,
                    FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE,
                    nullptr, OPEN_EXISTING,
                    FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT |
                        FILE_FLAG_OPEN_NO_RECALL,
                    nullptr);
    if (handle == INVALID_HANDLE_VALUE)
      return false;
    const auto close = qScopeGuard([&] { CloseHandle(handle); });
    while (GetFileInformationByHandleEx(handle, FileIdExtdDirectoryInfo, buffer,
                                        sizeof(buffer))) {
      ULONG offset = 0;
      do {
        const auto &entry =
            *reinterpret_cast<const FILE_ID_EXTD_DIR_INFO *>(buffer + offset);
        offset = entry.NextEntryOffset ? offset + entry.NextEntryOffset : 0;
        const auto name = QString::fromWCharArray(
            entry.FileName, entry.FileNameLength / sizeof(WCHAR));
        if (name == "." || name == "..")
          continue;
        const auto path = directory + '\\' + name;
        if (IsReparseTagNameSurrogate(entry.ReparsePointTag))
          continue;
        const auto state = CfGetPlaceholderStateFromAttributeTag(
            entry.FileAttributes, entry.ReparsePointTag);
        const bool placeholder = state != CF_PLACEHOLDER_STATE_INVALID &&
                                 (state & CF_PLACEHOLDER_STATE_PLACEHOLDER);
        const bool directoryEntry =
            entry.FileAttributes & FILE_ATTRIBUTE_DIRECTORY;
        const bool online = state & (CF_PLACEHOLDER_STATE_PARTIAL |
                                     CF_PLACEHOLDER_STATE_PARTIALLY_ON_DISK);
        if (directoryEntry) {
          // An unpopulated directory has no local children to keep; it is
          // removed below only if it really is empty.
          if (!placeholder || !online)
            pending.append(path);
          else
            directories.append(path);
        } else if (placeholder && online) {
          if (!DeleteFileW(reinterpret_cast<LPCWSTR>(path.utf16())))
            return false;
        } else if (placeholder && !revertPlaceholder(path)) {
          return false;
        }
      } while (offset);
    }
    if (GetLastError() != ERROR_NO_MORE_FILES)
      return false;
  }
  // Children before parents; the root's own state ends with unregistration.
  for (auto it = directories.crbegin(); it != directories.crend(); ++it) {
    if (*it == root)
      continue;
    WIN32_FIND_DATAW entry{};
    auto search = FindFirstFileExW(reinterpret_cast<LPCWSTR>(it->utf16()),
                                   FindExInfoBasic, &entry,
                                   FindExSearchNameMatch, nullptr, 0);
    if (search == INVALID_HANDLE_VALUE)
      return false;
    FindClose(search);
    const auto state = placeholderState(entry);
    if (state == CF_PLACEHOLDER_STATE_INVALID ||
        !(state & CF_PLACEHOLDER_STATE_PLACEHOLDER))
      continue;
    if (state & (CF_PLACEHOLDER_STATE_PARTIAL |
                 CF_PLACEHOLDER_STATE_PARTIALLY_ON_DISK)) {
      if (!RemoveDirectoryW(reinterpret_cast<LPCWSTR>(it->utf16())) &&
          !revertPlaceholder(*it))
        return false;
    } else if (!revertPlaceholder(*it)) {
      return false;
    }
  }
  return true;
}

constexpr auto classesKey = LR"(Software\Classes\CLSID\)";
constexpr auto classesWow64Key = LR"(Software\Classes\Wow6432Node\CLSID\)";
constexpr auto namespaceKey =
    LR"(Software\Microsoft\Windows\CurrentVersion\Explorer\Desktop\NameSpace\)";
constexpr auto hiddenIconsKey =
    LR"(Software\Microsoft\Windows\CurrentVersion\Explorer\HideDesktopIcons\NewStartPanel)";
/// applicationName tags our navigation entries, as upstream tags its own, so
/// an uninstaller can find what is left (never the official client's name).
constexpr auto applicationName = L"Nextcloud-MyGo";
constexpr auto folderInstanceClsid = L"{0E5AAE11-A475-4c5b-AB00-C66DE400274E}";
constexpr auto shell32InProcServer = L"%systemroot%\\system32\\shell32.dll";
constexpr uint defaultSyncRootFlags = 0x22u;

/// notifyExplorerNavigationChanged notifies Windows Shell that the Desktop
/// namespace root (which populates File Explorer's navigation pane) changed.
void notifyExplorerNavigationChanged() {
  const ITEMIDLIST desktop{};
  SHChangeNotify(SHCNE_UPDATEDIR, SHCNF_IDLIST | SHCNF_FLUSHNOWAIT, &desktop,
                 nullptr);
}

/// iconResource formats an executable path as a Windows icon location
/// ("<exe>,0"), matching SyncRootManager's IconResource format.
QString iconResource(const QString &exePath) {
  const auto native = QDir::toNativeSeparators(exePath);
  return native.endsWith(QStringLiteral(",0")) ? native
                                               : native + QStringLiteral(",0");
}

/// setRegValue writes one registry value under root, creating its key.
/// Returns: false when the value was not written.
bool setRegValue(HKEY root, const QString &key, const wchar_t *name, DWORD type,
                 const QVariant &value) {
  LSTATUS result;
  if (type == REG_DWORD) {
    const DWORD number = value.toUInt();
    result = RegSetKeyValueW(root, reinterpret_cast<LPCWSTR>(key.utf16()), name,
                             type, &number, sizeof(number));
  } else {
    const auto text = value.toString();
    result = RegSetKeyValueW(root, reinterpret_cast<LPCWSTR>(key.utf16()), name,
                             type, text.utf16(),
                             DWORD((text.size() + 1) * sizeof(wchar_t)));
  }
  return result == ERROR_SUCCESS;
}

/// setValue writes one HKCU value, creating its key.
/// Returns: false when the value was not written.
bool setValue(const QString &key, const wchar_t *name, DWORD type,
              const QVariant &value) {
  return setRegValue(HKEY_CURRENT_USER, key, name, type, value);
}

/// readRegString reads a string registry value without expanding REG_EXPAND_SZ
/// when RRF_NOEXPAND is included in flags.
bool readRegString(HKEY root, const QString &key, const wchar_t *name,
                   DWORD flags, QString &out) {
  DWORD bytes = 0;
  if (RegGetValueW(root, reinterpret_cast<LPCWSTR>(key.utf16()), name, flags,
                   nullptr, nullptr, &bytes) != ERROR_SUCCESS ||
      bytes < sizeof(wchar_t))
    return false;
  std::vector<wchar_t> buffer((bytes / sizeof(wchar_t)) + 1, 0);
  if (RegGetValueW(root, reinterpret_cast<LPCWSTR>(key.utf16()), name, flags,
                   nullptr, buffer.data(), &bytes) != ERROR_SUCCESS)
    return false;
  out = QString::fromWCharArray(buffer.data());
  return true;
}

/// readRegDword reads one REG_DWORD value.
bool readRegDword(HKEY root, const QString &key, const wchar_t *name,
                  DWORD &out) {
  DWORD bytes = sizeof(out);
  return RegGetValueW(root, reinterpret_cast<LPCWSTR>(key.utf16()), name,
                      RRF_RT_REG_DWORD, nullptr, &out,
                      &bytes) == ERROR_SUCCESS;
}

/// hasRegKey reports whether a registry key exists under root.
bool hasRegKey(HKEY root, const QString &key) {
  HKEY handle = nullptr;
  if (RegOpenKeyExW(root, reinterpret_cast<LPCWSTR>(key.utf16()), 0, KEY_READ,
                    &handle) != ERROR_SUCCESS)
    return false;
  RegCloseKey(handle);
  return true;
}

/// hasRegValue reports whether a registry value exists under root.
bool hasRegValue(HKEY root, const QString &key, const wchar_t *name) {
  return RegGetValueW(root, reinterpret_cast<LPCWSTR>(key.utf16()), name,
                      RRF_RT_ANY | RRF_NOEXPAND, nullptr, nullptr,
                      nullptr) == ERROR_SUCCESS;
}

/// subKeyNames lists immediate subkey names of root\key.
QStringList subKeyNames(HKEY root, const QString &key) {
  HKEY handle = nullptr;
  if (RegOpenKeyExW(root, reinterpret_cast<LPCWSTR>(key.utf16()), 0,
                    KEY_ENUMERATE_SUB_KEYS, &handle) != ERROR_SUCCESS)
    return {};
  const auto close = qScopeGuard([&] { RegCloseKey(handle); });
  QStringList names;
  wchar_t name[512];
  for (DWORD i = 0;; ++i) {
    DWORD length = DWORD(sizeof(name) / sizeof(name[0]));
    const auto result = RegEnumKeyExW(handle, i, name, &length, nullptr,
                                      nullptr, nullptr, nullptr);
    if (result == ERROR_NO_MORE_ITEMS)
      break;
    if (result == ERROR_SUCCESS)
      names.append(QString::fromWCharArray(name, int(length)));
  }
  return names;
}

/// stringValues reads all REG_SZ (name, value) pairs under root\key.
QMap<QString, QString> stringValues(HKEY root, const QString &key) {
  HKEY handle = nullptr;
  if (RegOpenKeyExW(root, reinterpret_cast<LPCWSTR>(key.utf16()), 0, KEY_READ,
                    &handle) != ERROR_SUCCESS)
    return {};
  const auto close = qScopeGuard([&] { RegCloseKey(handle); });
  QMap<QString, QString> values;
  wchar_t name[256];
  std::vector<BYTE> data(4096);
  for (DWORD i = 0;; ++i) {
    DWORD nameLen = DWORD(sizeof(name) / sizeof(name[0]));
    DWORD type = 0;
    DWORD dataLen = DWORD(data.size());
    auto result = RegEnumValueW(handle, i, name, &nameLen, nullptr, &type,
                                data.data(), &dataLen);
    if (result == ERROR_MORE_DATA) {
      data.resize(dataLen + sizeof(wchar_t));
      nameLen = DWORD(sizeof(name) / sizeof(name[0]));
      dataLen = DWORD(data.size());
      result = RegEnumValueW(handle, i, name, &nameLen, nullptr, &type,
                             data.data(), &dataLen);
    }
    if (result == ERROR_NO_MORE_ITEMS)
      break;
    if (result == ERROR_SUCCESS && type == REG_SZ && dataLen >= sizeof(wchar_t)) {
      const auto valueName = QString::fromWCharArray(name, int(nameLen));
      const auto text = QString::fromWCharArray(
          reinterpret_cast<const wchar_t *>(data.data()));
      values.insert(valueName, text);
    }
  }
  return values;
}

/// pruneDeadProfiles removes stale profile entries under NameSpace\<clsid>\
/// Profiles whose control.sqlite no longer exists on disk and collects other
/// live profiles still owning clsid.
QMap<QString, QString> pruneDeadProfiles(const QString &clsid,
                                         const QString &excludeProfileKey) {
  const auto profilesKey =
      QString::fromWCharArray(namespaceKey) + clsid + QStringLiteral("\\Profiles");
  const auto entries = stringValues(HKEY_CURRENT_USER, profilesKey);
  QMap<QString, QString> liveOthers;
  for (auto it = entries.cbegin(); it != entries.cend(); ++it) {
    if (!excludeProfileKey.isEmpty() &&
        it.key().compare(excludeProfileKey, Qt::CaseInsensitive) == 0)
      continue;
    const auto dbPath =
        QDir::fromNativeSeparators(it.value()) + QStringLiteral("/control.sqlite");
    if (!it.value().isEmpty() && QFileInfo::exists(dbPath))
      liveOthers.insert(it.key(), it.value());
    else
      RegDeleteKeyValueW(HKEY_CURRENT_USER,
                         reinterpret_cast<LPCWSTR>(profilesKey.utf16()),
                         reinterpret_cast<LPCWSTR>(it.key().utf16()));
  }
  return liveOthers;
}

/// fileIndex64 reads the 64-bit NTFS file reference number of path without
/// opening file content or following reparse points.
bool fileIndex64(const QString &path, LARGE_INTEGER &out) {
  const auto extended = OCC::FileSystem::longWinPath(
      QDir::toNativeSeparators(QDir::cleanPath(path)));
  const auto handle = CreateFileW(
      reinterpret_cast<LPCWSTR>(extended.utf16()), FILE_READ_ATTRIBUTES,
      FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, nullptr,
      OPEN_EXISTING, FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT,
      nullptr);
  if (handle == INVALID_HANDLE_VALUE)
    return false;
  BY_HANDLE_FILE_INFORMATION info{};
  const bool ok = GetFileInformationByHandle(handle, &info) != 0;
  CloseHandle(handle);
  if (!ok)
    return false;
  out.LowPart = info.nFileIndexLow;
  out.HighPart = static_cast<LONG>(info.nFileIndexHigh);
  return true;
}

/// claimedByOtherSyncRoot reports whether another SyncRootManager entry for
/// this user already records localPath.
bool claimedByOtherSyncRoot(const QString &localPath, const QString &ownId,
                            const QString &sid) {
  for (const auto &id :
       subKeyNames(HKEY_LOCAL_MACHINE, QString::fromWCharArray(syncRoots))) {
    if (id.compare(ownId, Qt::CaseInsensitive) == 0)
      continue;
    const auto recorded = registeredRoot(id, sid);
    if (!recorded.isEmpty() && sameRoot(recorded, localPath))
      return true;
  }
  return false;
}

/// hasAnyNavigationKey reports whether any HKCU key or desktop-hide value for
/// clsid currently exists.
bool hasAnyNavigationKey(const QString &clsid) {
  if (clsid.isEmpty())
    return false;
  for (const auto *prefix : {classesKey, classesWow64Key, namespaceKey})
    if (hasRegKey(HKEY_CURRENT_USER, QString::fromWCharArray(prefix) + clsid))
      return true;
  return hasRegValue(HKEY_CURRENT_USER, QString::fromWCharArray(hiddenIconsKey),
                     reinterpret_cast<const wchar_t *>(clsid.utf16()));
}

/// removeNavigationEntry deletes the Explorer navigation pane entry of a CLSID
/// (upstream's NavigationPaneHelper removal, HKCU only).
/// Returns: false when a part that exists could not be removed.
/// Side effects: sets *didChange true when at least one key/value existed.
/// Notes: an empty CLSID names no entry; it must never reach RegDeleteTreeW,
/// which would then delete every class of this user.
bool removeNavigationEntry(const QString &clsid, bool *didChange = nullptr) {
  if (clsid.isEmpty())
    return true;
  const bool existed = hasAnyNavigationKey(clsid);
  bool removed = true;
  for (const auto *prefix : {classesKey, classesWow64Key, namespaceKey}) {
    const auto key = QString::fromWCharArray(prefix) + clsid;
    const auto result = RegDeleteTreeW(HKEY_CURRENT_USER,
                                       reinterpret_cast<LPCWSTR>(key.utf16()));
    removed &= result == ERROR_SUCCESS || result == ERROR_FILE_NOT_FOUND;
  }
  const auto result = RegDeleteKeyValueW(
      HKEY_CURRENT_USER, hiddenIconsKey,
      reinterpret_cast<LPCWSTR>(clsid.utf16()));
  const bool ok =
      removed && (result == ERROR_SUCCESS || result == ERROR_FILE_NOT_FOUND);
  if (didChange && existed && ok)
    *didChange = true;
  return ok;
}

/// isNavigationEntryHealthy checks that all HKCU CLSID, Wow6432Node, NameSpace
/// and HideDesktopIcons values match the expected title, target, icon and
/// optional profile ownership.
bool isNavigationEntryHealthy(const QString &clsid, const QString &title,
                              const QString &targetFolderPath,
                              const QString &iconPath,
                              const QString &profileKey,
                              const QString &nativeProfileDir) {
  const auto appTag = QString::fromWCharArray(applicationName);
  const auto expectedClsid = QString::fromWCharArray(folderInstanceClsid);
  const auto expectedServer = QString::fromWCharArray(shell32InProcServer);
  for (const auto *prefix : {classesKey, classesWow64Key}) {
    const auto key = QString::fromWCharArray(prefix) + clsid;
    QString text;
    DWORD number = 0;
    if (!readRegString(HKEY_CURRENT_USER, key, nullptr, RRF_RT_REG_SZ, text) ||
        text != title)
      return false;
    if (!readRegString(HKEY_CURRENT_USER, key + QStringLiteral("\\DefaultIcon"),
                       nullptr, RRF_RT_REG_SZ, text) ||
        text != iconPath)
      return false;
    if (!readRegDword(HKEY_CURRENT_USER, key, L"System.IsPinnedToNameSpaceTree",
                      number) ||
        number != 0x1)
      return false;
    if (!readRegDword(HKEY_CURRENT_USER, key, L"SortOrderIndex", number) ||
        number != 0x41)
      return false;
    if (!readRegString(HKEY_CURRENT_USER,
                       key + QStringLiteral("\\InProcServer32"), nullptr,
                       RRF_RT_REG_EXPAND_SZ | RRF_NOEXPAND, text) ||
        text.compare(expectedServer, Qt::CaseInsensitive) != 0)
      return false;
    if (!readRegString(HKEY_CURRENT_USER, key + QStringLiteral("\\Instance"),
                       L"CLSID", RRF_RT_REG_SZ, text) ||
        text.compare(expectedClsid, Qt::CaseInsensitive) != 0)
      return false;
    if (!readRegDword(HKEY_CURRENT_USER,
                      key + QStringLiteral("\\Instance\\InitPropertyBag"),
                      L"Attributes", number) ||
        number != 0x11)
      return false;
    if (!readRegString(HKEY_CURRENT_USER,
                       key + QStringLiteral("\\Instance\\InitPropertyBag"),
                       L"TargetFolderPath", RRF_RT_REG_SZ, text) ||
        text != targetFolderPath)
      return false;
    if (!readRegDword(HKEY_CURRENT_USER, key + QStringLiteral("\\ShellFolder"),
                      L"FolderValueFlags", number) ||
        number != 0x28)
      return false;
    if (!readRegDword(HKEY_CURRENT_USER, key + QStringLiteral("\\ShellFolder"),
                      L"Attributes", number) ||
        number != 0xF080004Du)
      return false;
    if (!readRegString(HKEY_CURRENT_USER, key, L"ApplicationName",
                       RRF_RT_REG_SZ, text) ||
        text != appTag)
      return false;
  }
  const auto space = QString::fromWCharArray(namespaceKey) + clsid;
  QString text;
  DWORD hidden = 0;
  if (!readRegString(HKEY_CURRENT_USER, space, nullptr, RRF_RT_REG_SZ, text) ||
      text != title)
    return false;
  if (!readRegString(HKEY_CURRENT_USER, space, L"ApplicationName",
                     RRF_RT_REG_SZ, text) ||
      text != appTag)
    return false;
  if (!profileKey.isEmpty() && !nativeProfileDir.isEmpty()) {
    if (!readRegString(HKEY_CURRENT_USER, space + QStringLiteral("\\Profiles"),
                       reinterpret_cast<LPCWSTR>(profileKey.utf16()),
                       RRF_RT_REG_SZ, text) ||
        text != nativeProfileDir)
      return false;
  }
  if (!readRegDword(HKEY_CURRENT_USER, QString::fromWCharArray(hiddenIconsKey),
                    reinterpret_cast<LPCWSTR>(clsid.utf16()), hidden) ||
      hidden != 0x1)
    return false;
  return true;
}

/// writeNavigationEntry pins a sync root to the Explorer navigation pane, as
/// upstream's NavigationPaneHelper does (Microsoft's "integrate a cloud storage
/// provider" steps), for the current user only.
/// Inputs: clsid in registry form ("{…}"); title as Explorer shows it;
/// targetFolderPath the root; iconPath the executable icon resource;
/// profileKey/nativeProfileDir optional profile ownership tag; preserved
/// carries sibling live profile records across a NameSpace subkey rebuild.
/// Side effects: writes HKCU keys; the in-process server is the system's
/// shell32.dll, so no module of ours is loaded into Explorer.
/// Returns: false, with any partial entry removed, when a value failed.
bool writeNavigationEntry(
    const QString &clsid, const QString &title, const QString &targetFolderPath,
    const QString &iconPath, const QString &profileKey = {},
    const QString &nativeProfileDir = {},
    const QMap<QString, QString> &preserved = {}) {
  struct Value {
    QString key;
    const wchar_t *name;
    DWORD type;
    QVariant value;
  };
  QList<Value> values;
  for (const auto *prefix : {classesKey, classesWow64Key}) {
    const auto key = QString::fromWCharArray(prefix) + clsid;
    values += {
        {key, nullptr, REG_SZ, title},
        {key + "\\DefaultIcon", nullptr, REG_SZ, iconPath},
        {key, L"System.IsPinnedToNameSpaceTree", REG_DWORD, 0x1},
        {key, L"SortOrderIndex", REG_DWORD, 0x41},
        {key + "\\InProcServer32", nullptr, REG_EXPAND_SZ,
         QString::fromWCharArray(shell32InProcServer)},
        {key + "\\Instance", L"CLSID", REG_SZ,
         QString::fromWCharArray(folderInstanceClsid)},
        {key + "\\Instance\\InitPropertyBag", L"Attributes", REG_DWORD, 0x11},
        {key + "\\Instance\\InitPropertyBag", L"TargetFolderPath", REG_SZ,
         targetFolderPath},
        {key + "\\ShellFolder", L"FolderValueFlags", REG_DWORD, 0x28},
        {key + "\\ShellFolder", L"Attributes", REG_DWORD, 0xF080004Du},
        {key, L"ApplicationName", REG_SZ,
         QString::fromWCharArray(applicationName)},
    };
  }
  const auto space = QString::fromWCharArray(namespaceKey) + clsid;
  values += {
      {QString::fromWCharArray(hiddenIconsKey),
       reinterpret_cast<const wchar_t *>(clsid.utf16()), REG_DWORD, 0x1},
      {space, nullptr, REG_SZ, title},
      {space, L"ApplicationName", REG_SZ,
       QString::fromWCharArray(applicationName)},
  };
  for (const auto &value : std::as_const(values))
    if (!setValue(value.key, value.name, value.type, value.value)) {
      removeNavigationEntry(clsid);
      return false;
    }
  const auto profilesKey = space + QStringLiteral("\\Profiles");
  for (auto it = preserved.cbegin(); it != preserved.cend(); ++it)
    if (!setValue(profilesKey, reinterpret_cast<LPCWSTR>(it.key().utf16()),
                  REG_SZ, it.value()))
      return false;
  if (!profileKey.isEmpty() && !nativeProfileDir.isEmpty())
    if (!setValue(profilesKey, reinterpret_cast<LPCWSTR>(profileKey.utf16()),
                  REG_SZ, nativeProfileDir))
      return false;
  return true;
}

/// repairNavigationEntry rebuilds an unhealthy navigation entry, recreating its
/// NameSpace subkey when it already existed so Explorer's REG_NOTIFY_CHANGE_NAME
/// watch fires for in-place CLSID repairs.
bool repairNavigationEntry(const QString &clsid, const QString &title,
                           const QString &targetFolderPath,
                           const QString &iconPath,
                           const QString &profileKey = {},
                           const QString &nativeProfileDir = {}) {
  const auto preserved = pruneDeadProfiles(clsid, profileKey);
  const auto space = QString::fromWCharArray(namespaceKey) + clsid;
  if (hasRegKey(HKEY_CURRENT_USER, space))
    RegDeleteTreeW(HKEY_CURRENT_USER, reinterpret_cast<LPCWSTR>(space.utf16()));
  return writeNavigationEntry(clsid, title, targetFolderPath, iconPath,
                              profileKey, nativeProfileDir, preserved);
}

/// recordedClsid reads the navigation CLSID a sync root registration names.
/// Returns: empty when the registration or the value is missing.
QString recordedClsid(const QString &id) {
  const auto key = QString::fromWCharArray(syncRoots) + '\\' + id;
  wchar_t value[64]{};
  DWORD bytes = sizeof(value) - sizeof(wchar_t);
  if (RegGetValueW(HKEY_LOCAL_MACHINE, reinterpret_cast<LPCWSTR>(key.utf16()),
                   L"NamespaceCLSID", RRF_RT_REG_SZ, nullptr, value,
                   &bytes) != ERROR_SUCCESS)
    return {};
  return QString::fromWCharArray(value);
}

/// navigationInUse reports whether a sync root of this provider and user,
/// of any profile or account, still names the CLSID as its navigation entry.
bool navigationInUse(const QString &clsid, const QString &sid) {
  HKEY roots = nullptr;
  if (RegOpenKeyExW(HKEY_LOCAL_MACHINE, syncRoots, 0, KEY_READ, &roots) !=
      ERROR_SUCCESS)
    return false;
  const auto close = qScopeGuard([&] { RegCloseKey(roots); });
  const auto prefix = QString(OnDemandRoot::provider) + '!' + sid + '!';
  wchar_t name[512];
  for (DWORD i = 0;; ++i) {
    DWORD length = DWORD(sizeof(name) / sizeof(name[0]));
    const auto result =
        RegEnumKeyExW(roots, i, name, &length, nullptr, nullptr, nullptr, nullptr);
    if (result == ERROR_NO_MORE_ITEMS)
      return false;
    if (result != ERROR_SUCCESS)
      continue;
    const auto id = QString::fromWCharArray(name, int(length));
    if (id.startsWith(prefix, Qt::CaseInsensitive) &&
        recordedClsid(id).compare(clsid, Qt::CaseInsensitive) == 0)
      return true;
  }
}

/// releaseNavigation removes the entries among clsids that no sync root of
/// this user still names and no other live profile owns.
/// Returns: false when an unused entry could not be removed.
bool releaseNavigation(const QStringList &clsids, const QString &sid) {
  bool removed = true;
  bool changed = false;
  for (const auto &clsid : clsids) {
    if (clsid.isEmpty())
      continue;
    if (!pruneDeadProfiles(clsid, {}).isEmpty() || navigationInUse(clsid, sid))
      continue;
    removed &= removeNavigationEntry(clsid, &changed);
  }
  if (changed)
    notifyExplorerNavigationChanged();
  return removed;
}

/// legacyClsid is the per-folder entry 0.1.1 wrote: the folder ID in registry
/// form, or empty when the ID is not a UUID.
QString legacyClsid(const OnDemandRoot::Identity &identity) {
  const QUuid id(identity.folder);
  return id.isNull() ? QString{} : id.toString(QUuid::WithBraces);
}

/// unixTime converts a FILETIME as upstream's local discovery does
/// (csync_vio_local_win.cpp, rounding toward negative infinity), so a size
/// and time comparison with the journal agrees with what the next cycle sees.
qint64 unixTime(const FILETIME &time) {
  auto t = (qint64(time.dwHighDateTime) << 32) + qint64(time.dwLowDateTime) -
           116444736000000000LL;
  return t < 0 ? -1 - (-t - 1) / 10000000 : t / 10000000;
}
} // namespace

bool OnDemandRoot::available() {
  static const bool value = cloudFilesRunning() &&
                            OCC::isVfsPluginAvailable(OCC::Vfs::WindowsCfApi);
  return value;
}

bool OnDemandRoot::cloudFilesRunning() {
  const auto manager = OpenSCManagerW(nullptr, nullptr, SC_MANAGER_CONNECT);
  if (!manager)
    return false;
  const auto closeManager = qScopeGuard([&] { CloseServiceHandle(manager); });
  const auto service = OpenServiceW(manager, L"CldFlt", SERVICE_QUERY_STATUS);
  if (!service)
    return false;
  const auto closeService = qScopeGuard([&] { CloseServiceHandle(service); });
  SERVICE_STATUS status{};
  return QueryServiceStatus(service, &status) &&
         status.dwCurrentState == SERVICE_RUNNING;
}

QString OnDemandRoot::ownershipReason(long queried, bool running,
                                      const QString &provider,
                                      bool ownRecord) {
  if (queried == HRESULT_FROM_WIN32(ERROR_CLOUD_FILE_NOT_UNDER_SYNC_ROOT))
    return {};
  if (SUCCEEDED(queried))
    return provider == QString(OnDemandRoot::provider) && ownRecord
               ? QString{}
               : "FOLDER_OWNED";
  for (const DWORD unavailable :
       {DWORD(ERROR_CLOUD_FILE_PROVIDER_NOT_RUNNING),
        DWORD(ERROR_CLOUD_FILE_NOT_SUPPORTED), DWORD(ERROR_NOT_SUPPORTED),
        DWORD(ERROR_INVALID_FUNCTION)})
    if (queried == HRESULT_FROM_WIN32(unavailable))
      return "UNSUPPORTED_FOLDER_MODE";
  return running ? "FOLDER_OWNED" : "UNSUPPORTED_FOLDER_MODE";
}

OnDemandRoot::OnDemandRoot(const Identity &identity, const QString &localPath,
                           const QString &remotePath,
                           const OCC::AccountPtr &account,
                           OCC::SyncJournalDb *journal, bool recoverKnown) {
  if (const auto reason = ownershipError(localPath, identity, recoverKnown);
      !reason.isEmpty())
    throw std::runtime_error(reason.toStdString());
  auto plugin = OCC::createVfsFromPlugin(OCC::Vfs::WindowsCfApi);
  if (!plugin)
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
  vfs_.reset(plugin.release());
  OCC::VfsSetupParams params;
  params.filesystemPath = QDir::fromNativeSeparators(nativeRoot(localPath));
  root_ = params.filesystemPath;
  params.rootPath = OCC::FileSystem::Path{params.filesystemPath};
  params.displayName = identity.name;
  params.alias = identity.folder;
  params.remotePath = remotePath.endsWith('/') ? remotePath : remotePath + '/';
  params.account = account;
  params.journal = journal;
  params.providerName = provider;
  params.providerVersion = SYNCD_VERSION;
  params.syncRootAccountId = identity.account;
  // The entry is checked on every start and rewritten whenever missing,
  // damaged, unpinned or pointing at another version's SyncD. A missing entry
  // only costs the sidebar, so registration goes on without it.
  const auto sid = userSid();
  const bool registered =
      !registeredRoot(syncRootId(identity, sid), sid).isEmpty();
  // One entry for the folder that holds the on-demand folders, shared by
  // every root under it (0.1.2); 0.1.1 wrote one entry per folder.
  const auto target = navigationTarget(localPath, remotePath);
  const auto clsid = navigationClsid(localPath, remotePath);
  const auto title = navigationTitle(target);
  const auto icon = iconResource(QCoreApplication::applicationFilePath());
  bool navChanged = false;
  if (isNavigationEntryHealthy(clsid, title, target, icon, {}, {})) {
    params.navigationPaneClsid = clsid;
  } else if (repairNavigationEntry(clsid, title, target, icon)) {
    params.navigationPaneClsid = clsid;
    navChanged = true;
  }
  removeNavigationEntry(legacyClsid(identity), &navChanged);
  // A folder that was never registered leaves no entry nothing else uses.
  auto forget = qScopeGuard([&] {
    if (!registered)
      releaseNavigation({clsid}, sid);
  });
  vfs_->start(params);
  // Upstream only logs a failed registration; require the exact record.
  if (!sameRoot(registeredRoot(syncRootId(identity, sid), sid), localPath)) {
    vfs_->stop();
    vfs_.reset();
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
  }
  forget.dismiss();
  if (navChanged)
    notifyExplorerNavigationChanged();
}

QString OnDemandRoot::navigationTarget(const QString &localPath,
                                      const QString &remotePath) {
  const QFileInfo folder(QDir::cleanPath(localPath));
  const auto parent = QDir::cleanPath(folder.absolutePath());
  const bool whole = remotePath.isEmpty() || remotePath == "/";
  return QDir::toNativeSeparators(
      whole || QDir(parent).isRoot() ? QDir::cleanPath(localPath) : parent);
}

QString OnDemandRoot::navigationClsid(const QString &localPath,
                                     const QString &remotePath) {
  // A fixed namespace keeps the ID stable across starts and versions; NTFS
  // names compare case-insensitively for this user.
  static const QUuid space("{6f1d2c58-3b8e-4a7e-9d0c-5e2a9b14c7f3}");
  return QUuid::createUuidV5(space,
                             navigationTarget(localPath, remotePath).toLower())
      .toString(QUuid::WithBraces);
}

QString OnDemandRoot::navigationTitle(const QString &target) {
  const auto name = QFileInfo(QDir::fromNativeSeparators(target)).fileName();
  return name.isEmpty() || name.compare("Nextcloud", Qt::CaseInsensitive) == 0
             ? QStringLiteral("Nextcloud MyGo")
             : "Nextcloud MyGo - " + name;
}

QString OnDemandRoot::conversionError(const QString &localPath,
                                      const Identity &identity) {
  if (!available() ||
      !OCC::Vfs::checkAvailability(localPath, OCC::Vfs::WindowsCfApi).isValid())
    return "UNSUPPORTED_FOLDER_MODE";
  return ownershipError(localPath, identity);
}

OnDemandRoot::~OnDemandRoot() {
  if (!vfs_)
    return;
  close();
  // A Cloud Files callback may be waiting for this thread; serve it rather
  // than disconnecting underneath it.
  const QDeadlineTimer deadline(60000);
  while (busy() && !deadline.hasExpired())
    QCoreApplication::processEvents(QEventLoop::AllEvents, 10);
  if (busy())
    qFatal("On-demand requests failed to drain before disconnect");
  vfs_->stop();
}

void OnDemandRoot::close() {
  closed_ = true;
  vfs_->refuseNewRequests();
}

bool OnDemandRoot::busy() const {
  return vfs_->isHydrating() || vfs_->hasRequestsInFlight();
}

bool OnDemandRoot::holds(const QString &relativePath,
                         const QByteArray &fileId) const {
  if (fileId.isEmpty() || relativePath.isEmpty())
    return false;
  const auto path = QDir::toNativeSeparators(root_ + relativePath);
  auto handle = CreateFileW(
      reinterpret_cast<LPCWSTR>(path.utf16()), FILE_READ_ATTRIBUTES,
      FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, nullptr,
      OPEN_EXISTING, FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT,
      nullptr);
  if (handle == INVALID_HANDLE_VALUE)
    return false;
  std::vector<char> buffer(sizeof(CF_PLACEHOLDER_STANDARD_INFO) + 4096);
  DWORD length = 0;
  const auto result =
      CfGetPlaceholderInfo(handle, CF_PLACEHOLDER_INFO_STANDARD, buffer.data(),
                           DWORD(buffer.size()), &length);
  CloseHandle(handle);
  if (FAILED(result))
    return false;
  const auto *info =
      reinterpret_cast<const CF_PLACEHOLDER_STANDARD_INFO *>(buffer.data());
  const QByteArray identity(reinterpret_cast<const char *>(info->FileIdentity),
                            int(info->FileIdentityLength));
  // The listing's length counts UTF-16 units of the UTF-8 bytes it stores
  // (cfApiSendPlaceholdersTransferInfo): the file ID, its terminator, then as
  // many bytes again from past its end, which say nothing.
  return identity == fileId ||
         (identity.size() == 2 * (fileId.size() + 1) &&
          identity.startsWith(fileId + '\0'));
}

OnDemandRoot::Conversion
OnDemandRoot::convertExisting(OCC::SyncJournalDb &journal,
                              const QDeadlineTimer &budget) {
  struct Record {
    QString path;
    QByteArray fileId;
    ItemType type;
    qint64 modtime, size;
  };
  // Collected first: the journal holds its lock while it calls back.
  std::vector<Record> records;
  if (!journal.getFilesBelowPath(
          {}, [&](const OCC::SyncJournalFileRecord &record) {
            records.push_back({record.path(), record._fileId, record._type,
                               qint64(record._modtime), record._fileSize});
          }))
    throw std::runtime_error("JOURNAL_ERROR");
  Conversion done;
  for (const auto &record : records) {
    const bool directory = record.type == ItemTypeDirectory;
    if ((!directory && record.type != ItemTypeFile) || record.fileId.isEmpty() ||
        OCC::FileSystem::isExcludeFile(QFileInfo(record.path).fileName())) {
      ++done.skipped;
      continue;
    }
    if (!directory && budget.hasExpired()) {
      ++done.deferred;
      continue;
    }
    const auto local = root_ + record.path;
    // One directory lookup gives type, size, time and Cloud Files state
    // without opening the entry.
    const auto pattern =
        OCC::FileSystem::longWinPath(QDir::toNativeSeparators(local));
    WIN32_FIND_DATAW entry{};
    const auto search = FindFirstFileExW(
        reinterpret_cast<LPCWSTR>(pattern.utf16()), FindExInfoBasic, &entry,
        FindExSearchNameMatch, nullptr, 0);
    if (search == INVALID_HANDLE_VALUE) {
      ++done.skipped;
      continue;
    }
    FindClose(search);
    const auto state = placeholderState(entry);
    if (state != CF_PLACEHOLDER_STATE_INVALID &&
        (state & CF_PLACEHOLDER_STATE_PLACEHOLDER)) {
      ++done.present;
      continue;
    }
    const bool isDirectory = entry.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY;
    const auto size =
        (qint64(entry.nFileSizeHigh) << 32) + qint64(entry.nFileSizeLow);
    // A sparse file is converted like any other: it keeps its content and
    // reads as hydrated (patch 0021).
    if (isDirectory != directory ||
        (entry.dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT) ||
        (!directory && (size != record.size ||
                        unixTime(entry.ftLastWriteTime) != record.modtime))) {
      ++done.skipped;
      continue;
    }
    // The journal's identity and type: an empty item (upstream's
    // switchToVirtualFiles) gives a directory a file's flags and every entry
    // an empty identity. The entry as its own replacement keeps its pin state.
    OCC::SyncFileItem item;
    item._file = record.path;
    item._type = record.type;
    item._fileId = record.fileId;
    const auto result = vfs_->convertToPlaceholder(
        local, item, local, OCC::Vfs::UpdateMetadataType::DatabaseMetadata);
    if (result && *result == OCC::Vfs::ConvertToPlaceholderResult::Ok)
      ++done.converted;
    else
      ++done.failed;
  }
  return done;
}

QString OnDemandRoot::ownershipError(const QString &localPath,
                                     const Identity &identity,
                                     bool recoverKnown) {
  const auto native = nativeRoot(localPath);
  std::vector<BYTE> buffer(sizeof(CF_SYNC_ROOT_STANDARD_INFO) + 4096);
  DWORD length = 0;
  auto result = CfGetSyncRootInfoByPath(
      reinterpret_cast<LPCWSTR>(native.utf16()), CF_SYNC_ROOT_INFO_STANDARD,
      buffer.data(), DWORD(buffer.size()), &length);
  if (result == HRESULT_FROM_WIN32(ERROR_MORE_DATA) && length > buffer.size()) {
    buffer.resize(length);
    result = CfGetSyncRootInfoByPath(reinterpret_cast<LPCWSTR>(native.utf16()),
                                     CF_SYNC_ROOT_INFO_STANDARD, buffer.data(),
                                     DWORD(buffer.size()), &length);
  }
  if (FAILED(result))
    return ownershipReason(result, cloudFilesRunning(), {}, false);
  const auto *info =
      reinterpret_cast<const CF_SYNC_ROOT_STANDARD_INFO *>(buffer.data());
  // Our provider name alone is not enough: the record must be this folder's,
  // for exactly this root, not another profile's or a parent root.
  const auto name = QString::fromWCharArray(info->ProviderName);
  const auto sid = userSid();
  const auto id = syncRootId(identity, sid);
  const auto recorded = registeredRoot(id, sid);
  bool ownRecord = name == QString(provider) && sameRoot(recorded, localPath);
  if (!ownRecord && recoverKnown && name == QString(provider) &&
      recorded.isEmpty()) {
    // A Windows OS upgrade can wipe HKLM\...\SyncRootManager while NTFS keeps
    // the Cloud Files sync-root tag on this exact directory. Recover only when
    // localPath itself is the sync root (SyncRootFileId matches) and no other
    // SyncRootManager entry claims it.
    LARGE_INTEGER localId{};
    if (fileIndex64(localPath, localId) &&
        info->SyncRootFileId.QuadPart == localId.QuadPart &&
        !claimedByOtherSyncRoot(localPath, id, sid))
      ownRecord = true;
  }
  return ownershipReason(result, true, name, ownRecord);
}

bool OnDemandRoot::reconcileNavigation(const QString &profileKey,
                                       const QString &profileDirectory,
                                       const QList<NavigationFolder> &folders,
                                       const QString &iconExecutable) {
  QString sid;
  try {
    sid = userSid();
  } catch (...) {
    return false;
  }
  const auto exe = iconExecutable.isEmpty()
                       ? QCoreApplication::applicationFilePath()
                       : iconExecutable;
  const auto icon = iconResource(exe);
  const auto nativeProfile =
      profileDirectory.isEmpty()
          ? QString{}
          : QDir::toNativeSeparators(QDir::cleanPath(profileDirectory));
  bool changed = false;

  // Phase 1: repair SyncRootManager shell values for active on-demand folders
  // and prune provably dead SyncRootManager ghost keys on mounted fixed drives.
  QMap<QString, NavigationFolder> desiredOnDemand;
  for (const auto &folder : folders) {
    if (!folder.onDemand || folder.account.isEmpty() || folder.folder.isEmpty())
      continue;
    const auto id =
        syncRootId({folder.account, folder.folder, folder.name}, sid);
    desiredOnDemand.insert(id.toLower(), folder);
  }
  const auto providerPrefix = QString(provider) + '!' + sid + '!';
  for (const auto &id :
       subKeyNames(HKEY_LOCAL_MACHINE, QString::fromWCharArray(syncRoots))) {
    if (!id.startsWith(providerPrefix, Qt::CaseInsensitive))
      continue;
    const auto key = QString::fromWCharArray(syncRoots) + '\\' + id;
    const auto found = desiredOnDemand.constFind(id.toLower());
    if (found != desiredOnDemand.cend()) {
      const auto &folder = found.value();
      if (!QFileInfo(folder.localPath).isDir())
        continue;
      const auto wantRoot = nativeRoot(folder.localPath);
      CF_SYNC_ROOT_PROVIDER_INFO pinfo{};
      DWORD plen = 0;
      if (FAILED(CfGetSyncRootInfoByPath(
              reinterpret_cast<LPCWSTR>(wantRoot.utf16()),
              CF_SYNC_ROOT_INFO_PROVIDER, &pinfo, sizeof(pinfo), &plen)) ||
          QString::fromWCharArray(pinfo.ProviderName) != QString(provider))
        continue;
      const auto wantClsid =
          navigationClsid(folder.localPath, folder.remotePath);
      const auto wantDisplay =
          folder.name.isEmpty()
              ? QStringLiteral("Nextcloud MyGo - ") +
                    QFileInfo(QDir::cleanPath(folder.localPath)).fileName()
              : folder.name;
      DWORD flags = 0;
      if (!readRegDword(HKEY_LOCAL_MACHINE, key, L"Flags", flags)) {
        if (setRegValue(HKEY_LOCAL_MACHINE, key, L"Flags", REG_DWORD,
                        defaultSyncRootFlags))
          changed = true;
      }
      QString current;
      if (!readRegString(HKEY_LOCAL_MACHINE, key, L"DisplayNameResource",
                         RRF_RT_REG_EXPAND_SZ | RRF_RT_REG_SZ | RRF_NOEXPAND,
                         current) ||
          current != wantDisplay) {
        if (setRegValue(HKEY_LOCAL_MACHINE, key, L"DisplayNameResource",
                        REG_EXPAND_SZ, wantDisplay))
          changed = true;
      }
      if (!readRegString(HKEY_LOCAL_MACHINE, key, L"IconResource",
                         RRF_RT_REG_EXPAND_SZ | RRF_RT_REG_SZ | RRF_NOEXPAND,
                         current) ||
          current != icon) {
        if (setRegValue(HKEY_LOCAL_MACHINE, key, L"IconResource", REG_EXPAND_SZ,
                        icon))
          changed = true;
      }
      if (!readRegString(HKEY_LOCAL_MACHINE, key, L"NamespaceCLSID",
                         RRF_RT_REG_SZ, current) ||
          current.compare(wantClsid, Qt::CaseInsensitive) != 0) {
        if (setRegValue(HKEY_LOCAL_MACHINE, key, L"NamespaceCLSID", REG_SZ,
                        wantClsid))
          changed = true;
      }
      if (!sameRoot(registeredRoot(id, sid), folder.localPath)) {
        if (setRegValue(HKEY_LOCAL_MACHINE,
                        key + QStringLiteral("\\UserSyncRoots"),
                        reinterpret_cast<LPCWSTR>(sid.utf16()), REG_SZ,
                        wantRoot))
          changed = true;
      }
      continue;
    }
    const auto rec = registeredRoot(id, sid);
    bool ghost = rec.isEmpty();
    if (!ghost) {
      const auto drive = nativeRoot(rec).left(3);
      if (drive.size() == 3 &&
          GetDriveTypeW(reinterpret_cast<LPCWSTR>(drive.utf16())) ==
              DRIVE_FIXED) {
        const auto extended = OCC::FileSystem::longWinPath(
            QDir::toNativeSeparators(QDir::cleanPath(rec)));
        const auto attr =
            GetFileAttributesW(reinterpret_cast<LPCWSTR>(extended.utf16()));
        if (attr == INVALID_FILE_ATTRIBUTES) {
          const auto err = GetLastError();
          if (err == ERROR_FILE_NOT_FOUND || err == ERROR_PATH_NOT_FOUND)
            ghost = true;
        } else {
          CF_SYNC_ROOT_PROVIDER_INFO pinfo{};
          DWORD plen = 0;
          if (CfGetSyncRootInfoByPath(
                  reinterpret_cast<LPCWSTR>(nativeRoot(rec).utf16()),
                  CF_SYNC_ROOT_INFO_PROVIDER, &pinfo, sizeof(pinfo), &plen) ==
              HRESULT_FROM_WIN32(ERROR_CLOUD_FILE_NOT_UNDER_SYNC_ROOT))
            ghost = true;
        }
      }
    }
    if (ghost &&
        RegDeleteTreeW(HKEY_LOCAL_MACHINE,
                       reinterpret_cast<LPCWSTR>(key.utf16())) == ERROR_SUCCESS)
      changed = true;
  }

  // Phase 2: ensure every desired HKCU navigation entry (both on-demand and
  // full-file folders whose target directory exists on disk) is healthy.
  struct Desired {
    QString clsid, title, target;
  };
  QMap<QString, Desired> desired;
  for (const auto &folder : folders) {
    removeNavigationEntry(
        legacyClsid({folder.account, folder.folder, folder.name}), &changed);
    const auto target = navigationTarget(folder.localPath, folder.remotePath);
    if (!QFileInfo(QDir::fromNativeSeparators(target)).isDir())
      continue;
    const auto clsid = navigationClsid(folder.localPath, folder.remotePath);
    desired.insert(clsid.toLower(), {clsid, navigationTitle(target), target});
  }
  for (auto it = desired.cbegin(); it != desired.cend(); ++it) {
    const auto &entry = it.value();
    pruneDeadProfiles(entry.clsid, profileKey);
    if (isNavigationEntryHealthy(entry.clsid, entry.title, entry.target, icon,
                                 profileKey, nativeProfile))
      continue;
    if (repairNavigationEntry(entry.clsid, entry.title, entry.target, icon,
                              profileKey, nativeProfile))
      changed = true;
  }

  // Phase 3: unregister undesired or zero-account Nextcloud-MyGo entries that
  // no other live profile and no live SyncRootManager registration still use.
  const auto appTag = QString::fromWCharArray(applicationName);
  QMap<QString, QString> candidates;
  for (const auto *prefix : {classesKey, classesWow64Key, namespaceKey}) {
    const auto parent = QString::fromWCharArray(prefix).chopped(1);
    for (const auto &sub : subKeyNames(HKEY_CURRENT_USER, parent)) {
      if (sub.isEmpty())
        continue;
      QString tag;
      if (readRegString(HKEY_CURRENT_USER,
                        QString::fromWCharArray(prefix) + sub,
                        L"ApplicationName", RRF_RT_REG_SZ, tag) &&
          tag == appTag)
        candidates.insert(sub.toLower(), sub);
    }
  }
  for (auto it = candidates.cbegin(); it != candidates.cend(); ++it) {
    if (desired.contains(it.key()))
      continue;
    const auto &clsid = it.value();
    if (!profileKey.isEmpty()) {
      const auto profilesKey = QString::fromWCharArray(namespaceKey) + clsid +
                               QStringLiteral("\\Profiles");
      RegDeleteKeyValueW(HKEY_CURRENT_USER,
                         reinterpret_cast<LPCWSTR>(profilesKey.utf16()),
                         reinterpret_cast<LPCWSTR>(profileKey.utf16()));
    }
    if (!pruneDeadProfiles(clsid, profileKey).isEmpty())
      continue;
    if (navigationInUse(clsid, sid))
      continue;
    removeNavigationEntry(clsid, &changed);
  }

  if (changed)
    notifyExplorerNavigationChanged();
  return changed;
}

QString OnDemandRoot::unregister(const QString &localPath,
                                 const Identity &identity) {
  const auto sid = userSid();
  const auto id = syncRootId(identity, sid);
  const auto recorded = registeredRoot(id, sid);
  if (!recorded.isEmpty() && !sameRoot(recorded, localPath))
    return "FOLDER_OWNED";
  // The entries this folder may have had: the one its record names, the
  // shared entry of either location rule, and 0.1.1's own. Each is removed
  // only when no sync root of this user names it any more.
  const auto entries = [&](const QString &named) {
    return QStringList{named, navigationClsid(localPath, "/"),
                       navigationClsid(localPath, "/folder"),
                       legacyClsid(identity)};
  };
  const auto deleteSyncRootKey = [&] {
    const auto key = QString::fromWCharArray(syncRoots) + '\\' + id;
    const auto del = RegDeleteTreeW(HKEY_LOCAL_MACHINE,
                                    reinterpret_cast<LPCWSTR>(key.utf16()));
    return (del == ERROR_SUCCESS || del == ERROR_FILE_NOT_FOUND) &&
           registeredRoot(id, sid).isEmpty();
  };
  // When the folder was already deleted on a mounted fixed drive, there are no
  // local placeholders left to revert; remove our SyncRootManager key and
  // navigation entry directly instead of failing with FOLDER_OWNED.
  const auto extended = OCC::FileSystem::longWinPath(
      QDir::toNativeSeparators(QDir::cleanPath(localPath)));
  if (GetFileAttributesW(reinterpret_cast<LPCWSTR>(extended.utf16())) ==
      INVALID_FILE_ATTRIBUTES) {
    const auto err = GetLastError();
    const auto drive = nativeRoot(localPath).left(3);
    const bool fixedDrive =
        drive.size() == 3 &&
        GetDriveTypeW(reinterpret_cast<LPCWSTR>(drive.utf16())) == DRIVE_FIXED;
    if (fixedDrive &&
        (err == ERROR_FILE_NOT_FOUND || err == ERROR_PATH_NOT_FOUND)) {
      const auto named = recordedClsid(id);
      if (!recorded.isEmpty() && !deleteSyncRootKey())
        return "UNSUPPORTED_FOLDER_MODE";
      return releaseNavigation(entries(named), sid) ? QString{}
                                                    : "UNSUPPORTED_FOLDER_MODE";
    }
  }
  const auto owner = ownershipError(localPath, identity);
  if (!owner.isEmpty())
    return owner;
  // Ownership passed without a record: the folder is under no sync root, so
  // nothing of ours is left to release (removal is idempotent).
  if (recorded.isEmpty())
    return releaseNavigation(entries({}), sid) ? QString{}
                                               : "UNSUPPORTED_FOLDER_MODE";
  const auto named = recordedClsid(id);
  // If NTFS already has no sync root on localPath, CfConnectSyncRoot would
  // fail; clean up the stale SyncRootManager key directly.
  CF_SYNC_ROOT_PROVIDER_INFO probe{};
  DWORD probeLength = 0;
  if (CfGetSyncRootInfoByPath(
          reinterpret_cast<LPCWSTR>(nativeRoot(localPath).utf16()),
          CF_SYNC_ROOT_INFO_PROVIDER, &probe, sizeof(probe), &probeLength) ==
      HRESULT_FROM_WIN32(ERROR_CLOUD_FILE_NOT_UNDER_SYNC_ROOT)) {
    if (!deleteSyncRootKey())
      return "UNSUPPORTED_FOLDER_MODE";
    return releaseNavigation(entries(named), sid) ? QString{}
                                                  : "UNSUPPORTED_FOLDER_MODE";
  }
  if (!releaseTree(nativeRoot(localPath).chopped(1)))
    return "LOCAL_ROOT_UNAVAILABLE";
  // Never upstream's unregisterFolder: when no root of this provider remains
  // it deletes shell-extension classes that may belong to the official client.
  if (!OCC::CfApiWrapper::unregisterSyncRoot(recorded, provider,
                                             identity.account))
    return "UNSUPPORTED_FOLDER_MODE";
  if (!registeredRoot(id, sid).isEmpty())
    return "UNSUPPORTED_FOLDER_MODE";
  if (!releaseNavigation(entries(named), sid))
    return "UNSUPPORTED_FOLDER_MODE";
  return {};
}
