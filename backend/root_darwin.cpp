// SPDX-License-Identifier: GPL-3.0-only
#include "root.h"
#include <CoreFoundation/CoreFoundation.h>
#include <DiskArbitration/DiskArbitration.h>
#include <QCryptographicHash>
#include <QDir>
#include <QFileInfo>
#include <QScopeGuard>
#include <cerrno>
#include <cstring>
#include <dirent.h>
#include <fcntl.h>
#include <limits.h>
#include <stdexcept>
#include <sys/attr.h>
#include <sys/file.h>
#include <sys/mount.h>
#include <sys/param.h>
#include <sys/stat.h>
#include <unistd.h>
#include <vector>

#ifndef SF_DATALESS
#define SF_DATALESS 0x40000000u
#endif

namespace {
/// normalizeMacSystemPrefix rewrites macOS's three sealed-volume root symlinks
/// (/var, /tmp, /etc -> /private/...) so component-wise O_NOFOLLOW traversal
/// rejects only user/external symlinks.
QString normalizeMacSystemPrefix(const QString &path) {
  const auto clean = QDir::cleanPath(path);
  for (const auto *prefix : {"/var", "/tmp", "/etc"}) {
    const auto p = QString::fromLatin1(prefix);
    if (clean == p || clean.startsWith(p + '/'))
      return QStringLiteral("/private") + clean;
  }
  return clean;
}

/// fdPath resolves the current canonical filesystem path of an open directory
/// descriptor via F_GETPATH.
QString fdPath(int fd) {
  char buf[MAXPATHLEN]{};
  if (::fcntl(fd, F_GETPATH, buf) != 0)
    return {};
  return QDir::cleanPath(QString::fromUtf8(buf));
}

/// volumeUuid reads the persistent volume UUID of mountPath, falling back to
/// f_fsid when a local volume exposes no UUID.
QByteArray volumeUuid(const struct statfs &sfs) {
  struct attrlist attrs {};
  attrs.bitmapcount = ATTR_BIT_MAP_COUNT;
  attrs.volattr = ATTR_VOL_INFO | ATTR_VOL_UUID;
  struct {
    uint32_t length;
    uuid_t uuid;
  } __attribute__((aligned(4), packed)) buf{};
  if (::getattrlist(sfs.f_mntonname, &attrs, &buf, sizeof(buf), 0) == 0 &&
      buf.length >= sizeof(buf))
    return QByteArray(reinterpret_cast<const char *>(buf.uuid),
                      sizeof(buf.uuid))
        .toHex();
  return QByteArray::number(static_cast<qulonglong>(
             (static_cast<uint64_t>(static_cast<uint32_t>(sfs.f_fsid.val[0]))
              << 32) |
             static_cast<uint32_t>(sfs.f_fsid.val[1])),
         16);
}

/// identityOf reads a directory descriptor's stable volume-UUID and inode
/// identity, independent of mount path and endpoint URL.
QString identityOf(int fd) {
  struct stat st {};
  struct statfs sfs {};
  if (::fstat(fd, &st) != 0 || ::fstatfs(fd, &sfs) != 0)
    return {};
  return QString::fromLatin1(volumeUuid(sfs)) + ':' +
         QString::number(static_cast<qulonglong>(st.st_ino), 16);
}

/// isSupportedLocalFixedVolume requires a local APFS or HFS+ non-removable
/// volume (PLAN §2.2, §6.4).
bool isSupportedLocalFixedVolume(const struct statfs &sfs) {
  if ((sfs.f_flags & MNT_LOCAL) == 0)
    return false;
  const bool apfsOrHfs = std::strcmp(sfs.f_fstypename, "apfs") == 0 ||
                         std::strcmp(sfs.f_fstypename, "hfs") == 0;
  if (!apfsOrHfs)
    return false;
  DASessionRef session = DASessionCreate(kCFAllocatorDefault);
  if (!session)
    return true;
  const auto releaseSession = qScopeGuard([&] { CFRelease(session); });
  DADiskRef disk =
      DADiskCreateFromBSDName(kCFAllocatorDefault, session, sfs.f_mntfromname);
  if (!disk)
    return true;
  const auto releaseDisk = qScopeGuard([&] { CFRelease(disk); });
  CFDictionaryRef desc = DADiskCopyDescription(disk);
  if (!desc)
    return true;
  const auto releaseDesc = qScopeGuard([&] { CFRelease(desc); });
  const auto boolTrue = [&](CFStringRef key) {
    const void *val = CFDictionaryGetValue(desc, key);
    return val && CFGetTypeID(val) == CFBooleanGetTypeID() &&
           CFBooleanGetValue(static_cast<CFBooleanRef>(val));
  };
  if (boolTrue(kDADiskDescriptionMediaRemovableKey) ||
      boolTrue(kDADiskDescriptionMediaEjectableKey))
    return false;
  return true;
}

/// lockDirectory ensures the user-private 0700 directory for flock-based root
/// ownership locks.
QByteArray lockDirectory() {
  const auto dir = QDir::homePath() + "/Library/Caches/Nextcloud-MyGo/locks";
  if (!QDir().mkpath(dir))
    throw std::runtime_error("FOLDER_OWNED");
  const auto utf8 = dir.toUtf8();
  if (::chmod(utf8.constData(), 0700) != 0)
    throw std::runtime_error("FOLDER_OWNED");
  struct stat st {};
  if (::lstat(utf8.constData(), &st) != 0 || !S_ISDIR(st.st_mode) ||
      st.st_uid != ::geteuid() || (st.st_mode & 0777) != 0700)
    throw std::runtime_error("FOLDER_OWNED");
  return utf8;
}

/// lockFilePath maps a directory identity to a stable lock filename without
/// recording user paths.
QByteArray lockFilePath(const QByteArray &dir, const QString &name) {
  return dir + '/' + name.toUtf8();
}

/// hasUpstreamJournal reports whether dir contains an official client's
/// upstream sync journal.
bool hasUpstreamJournal(const QString &dir) {
  return !QDir(dir)
              .entryList({".sync_*.db", ".csync_journal.db"},
                         QDir::Files | QDir::Hidden | QDir::System)
              .isEmpty();
}
} // namespace

/// Handles retains open ancestor directory descriptors and BSD flock descriptors
/// (LOCK_EX on root, LOCK_SH on ancestors). Kernel descriptor cleanup releases
/// all ownership automatically on process death (S19, INV-01).
struct RootLease::Handles {
  std::vector<int> directories;
  std::vector<int> locks;
  ~Handles() {
    for (int fd : locks)
      if (fd >= 0)
        ::close(fd);
    for (int fd : directories)
      if (fd >= 0)
        ::close(fd);
  }
};

RootLease::RootLease(const QString &path, bool onDemand)
    : onDemand_(onDemand), handles_(std::make_unique<Handles>()) {
  if (onDemand_)
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
  const QFileInfo info(path);
  if (!info.isAbsolute())
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
  const auto normalized = normalizeMacSystemPrefix(info.absoluteFilePath());
  if (normalized == "/")
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");

  // Walk from '/' component by component using openat(..., O_NOFOLLOW) so any
  // symlink in the root or any ancestor is rejected without TOCTOU races.
  const auto parts = normalized.split('/', Qt::SkipEmptyParts);
  if (parts.isEmpty())
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");

  int cur = ::open("/", O_SEARCH | O_DIRECTORY | O_CLOEXEC);
  if (cur < 0)
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
  std::vector<int> chain;
  chain.push_back(cur);
  const auto closeChain = qScopeGuard([&] {
    for (int fd : chain)
      if (fd >= 0)
        ::close(fd);
  });

  for (qsizetype i = 0; i < parts.size(); ++i) {
    const auto utf8 = parts.at(i).toUtf8();
    const bool isRoot = (i + 1 == parts.size());
    const int mode = (isRoot ? O_RDONLY : O_SEARCH) | O_DIRECTORY | O_NOFOLLOW |
                     O_CLOEXEC;
    const int next = ::openat(cur, utf8.constData(), mode);
    if (next < 0) {
      if (errno == ELOOP || errno == ENOTDIR) {
        // Distinguish a symlink (ELOOP or lstat S_ISLNK) from a missing/non-dir
        // target.
        struct stat lst {};
        if (::fstatat(cur, utf8.constData(), &lst, AT_SYMLINK_NOFOLLOW) == 0 &&
            S_ISLNK(lst.st_mode))
          throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
      }
      throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
    }
    chain.push_back(next);
    cur = next;
  }

  // Store root first, then ancestors up to '/'.
  for (auto it = chain.rbegin(); it != chain.rend(); ++it)
    handles_->directories.push_back(*it);
  chain.clear();

  const int rootFd = handles_->directories.front();
  struct statfs rootFs {};
  if (::fstatfs(rootFd, &rootFs) != 0 || !isSupportedLocalFixedVolume(rootFs))
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");

  path_ = fdPath(rootFd);
  if (path_.isEmpty() || path_ == "/")
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");

  QStringList identities;
  for (int fd : handles_->directories) {
    const auto id = identityOf(fd);
    if (id.isEmpty())
      throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
    identities.append(id);
    const auto dirPath = fdPath(fd);
    if (!dirPath.isEmpty() && hasUpstreamJournal(dirPath))
      throw std::runtime_error("FOLDER_OWNED");
  }
  identity_ = identities.front();

  if (!verify())
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");

  // Serialize admission across processes of this user with admission.lock.
  // Root holds LOCK_EX; every ancestor holds LOCK_SH. On BSD/macOS flock is
  // per open file description, so same-process and cross-process overlapping
  // leases conflict identically while unrelated siblings share ancestor LOCK_SH.
  const auto lockDir = lockDirectory();
  const auto admissionPath = lockFilePath(lockDir, QStringLiteral("admission.lock"));
  const int admissionFd = ::open(admissionPath.constData(),
                                 O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0600);
  if (admissionFd < 0 || ::flock(admissionFd, LOCK_EX) != 0) {
    if (admissionFd >= 0)
      ::close(admissionFd);
    throw std::runtime_error("FOLDER_OWNED");
  }
  const auto releaseAdmission = qScopeGuard([&] { ::close(admissionFd); });

  for (qsizetype i = 0; i < identities.size(); ++i) {
    const auto hash = QString::fromLatin1(
        QCryptographicHash::hash(identities.at(i).toUtf8(),
                                 QCryptographicHash::Sha256)
            .toHex());
    const auto file = lockFilePath(lockDir, QStringLiteral("root-") + hash +
                                                QStringLiteral(".lock"));
    const int lockFd =
        ::open(file.constData(), O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0600);
    if (lockFd < 0)
      throw std::runtime_error("FOLDER_OWNED");
    struct stat lst {};
    if (::fstat(lockFd, &lst) != 0 || !S_ISREG(lst.st_mode) ||
        lst.st_uid != ::geteuid()) {
      ::close(lockFd);
      throw std::runtime_error("FOLDER_OWNED");
    }
    const int op = (i == 0 ? LOCK_EX : LOCK_SH) | LOCK_NB;
    if (::flock(lockFd, op) != 0) {
      ::close(lockFd);
      throw std::runtime_error("FOLDER_OWNED");
    }
    handles_->locks.push_back(lockFd);
  }
}

RootLease::~RootLease() = default;

bool RootLease::verify() const {
  if (!handles_ || handles_->directories.empty())
    return false;
  const int rootFd = handles_->directories.front();
  if (identityOf(rootFd) != identity_)
    return false;
  for (int fd : handles_->directories) {
    struct stat st {};
    if (::fstat(fd, &st) != 0 || st.st_nlink == 0)
      return false;
  }
  if (fdPath(rootFd) != path_)
    return false;
  const auto utf8 = path_.toUtf8();
  const int probe =
      ::open(utf8.constData(), O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC);
  if (probe < 0)
    return false;
  const bool same = identityOf(probe) == identity_;
  ::close(probe);
  return same;
}

bool RootLease::validateTree() const {
  if (!verify())
    return false;
  const int startFd = ::dup(handles_->directories.front());
  if (startFd < 0)
    return false;
  std::vector<int> pending{startFd};
  const auto closePending = qScopeGuard([&] {
    for (int fd : pending)
      if (fd >= 0)
        ::close(fd);
  });

  while (!pending.empty()) {
    const int dirFd = pending.back();
    pending.pop_back();
    DIR *dir = ::fdopendir(dirFd);
    if (!dir) {
      ::close(dirFd);
      return false;
    }
    const auto closeDir = qScopeGuard([&] { ::closedir(dir); });
    for (;;) {
      errno = 0;
      struct dirent *ent = ::readdir(dir);
      if (!ent) {
        if (errno != 0)
          return false;
        break;
      }
      if (std::strcmp(ent->d_name, ".") == 0 ||
          std::strcmp(ent->d_name, "..") == 0)
        continue;
      const auto name = QString::fromUtf8(ent->d_name);
      if ((name.startsWith(".sync_") && name.endsWith(".db")) ||
          name == ".csync_journal.db")
        return false;
      struct stat st {};
      if (::fstatat(dirFd, ent->d_name, &st, AT_SYMLINK_NOFOLLOW) != 0)
        return false;
      if (S_ISLNK(st.st_mode))
        return false;
      // Reject APFS dataless / iCloud / File Provider placeholders (PLAN §2.3, §11.4).
      if ((st.st_flags & SF_DATALESS) != 0)
        return false;
      if (S_ISDIR(st.st_mode)) {
        const int child = ::openat(
            dirFd, ent->d_name, O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC);
        if (child < 0)
          return false;
        pending.push_back(child);
      } else if (!S_ISREG(st.st_mode)) {
        return false;
      }
    }
  }
  return verify();
}
