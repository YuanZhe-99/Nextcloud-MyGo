// SPDX-License-Identifier: GPL-3.0-only
#include "pipe_server.h"
#include "wire.h"
#include <QCoreApplication>
#include <QCryptographicHash>
#include <QDir>
#include <QElapsedTimer>
#include <QJsonArray>
#include <QTimer>
#include <QtEndian>
#include <array>
#include <cerrno>
#include <cstring>
#include <fcntl.h>
#include <stdexcept>
#include <sys/file.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <unistd.h>

namespace {
/// socketDirectory ensures a user-owned 0700 directory for profile sockets.
QByteArray socketDirectory() {
  const auto dir = QDir::homePath() + "/Library/Caches/Nextcloud-MyGo";
  if (!QDir().mkpath(dir))
    throw std::runtime_error("Cannot reserve SyncD pipe");
  const auto utf8 = dir.toUtf8();
  if (::chmod(utf8.constData(), 0700) != 0)
    throw std::runtime_error("Cannot restrict pipe access");
  struct stat st {};
  if (::lstat(utf8.constData(), &st) != 0 || !S_ISDIR(st.st_mode) ||
      st.st_uid != ::geteuid() || (st.st_mode & 0777) != 0700)
    throw std::runtime_error("Cannot restrict pipe access");
  return utf8;
}

/// socketPath binds a profile to the current user's cache folder and protocol
/// major, staying well within macOS's 104-byte sun_path limit.
QByteArray socketPath(const QString &profile) {
  const auto dir = socketDirectory();
  const auto hash =
      QCryptographicHash::hash(profile.toUtf8(), QCryptographicHash::Sha256)
          .toHex()
          .left(16);
  const auto path = dir + '/' + hash + "-v1.sock";
  if (path.size() >= static_cast<qsizetype>(sizeof(sockaddr_un::sun_path)))
    throw std::runtime_error("Cannot reserve SyncD pipe");
  return path;
}

/// setNonBlocking configures nonblocking I/O, close-on-exec and no-SIGPIPE on a
/// Unix socket descriptor.
bool configureSocket(int fd) {
  const int flags = ::fcntl(fd, F_GETFL, 0);
  if (flags < 0 || ::fcntl(fd, F_SETFL, flags | O_NONBLOCK) != 0)
    return false;
  if (::fcntl(fd, F_SETFD, FD_CLOEXEC) != 0)
    return false;
  int one = 1;
  ::setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof(one));
  return true;
}

/// hasLiveListener reports whether another process is actively accepting on
/// path, preventing unlink from stealing a squatted or active socket.
bool hasLiveListener(const QByteArray &path) {
  const int probe = ::socket(AF_UNIX, SOCK_STREAM, 0);
  if (probe < 0)
    return true;
  struct sockaddr_un addr {};
  addr.sun_family = AF_UNIX;
  std::memcpy(addr.sun_path, path.constData(), static_cast<size_t>(path.size()));
  const int rc = ::connect(probe, reinterpret_cast<const sockaddr *>(&addr),
                           sizeof(addr));
  const int err = errno;
  ::close(probe);
  if (rc == 0)
    return true;
  return err != ECONNREFUSED && err != ENOENT;
}
} // namespace

/// Impl owns the exclusive Unix domain socket listener and serves one local
/// authenticated UI peer at a time on the Qt control thread.
struct PipeServer::Impl {
  struct Peer {
    int fd = -1;
    bool dead = false, negotiated = false, subscribed = false;
    qint64 seq = -1;
    quint64 transientSeq = 0;
    QByteArray input, output, sending;
    QElapsedTimer stalled;
    explicit Peer(int handle) : fd(handle) { stalled.start(); }
    ~Peer() {
      if (fd >= 0)
        ::close(fd);
    }
  };

  Control &control;
  QByteArray path;
  int lockFd = -1;
  int listenFd = -1;
  bool bound = false;
  QTimer timer;
  std::unique_ptr<Peer> peer;
  quint64 powerGeneration = 0;

  /// Impl acquires the exclusive socket lock, binds the 0600 socket and begins
  /// polling on the control thread.
  Impl(Control &c, const QString &profile) : control(c), path(socketPath(profile)) {
    const auto lockPath = path + ".lock";
    lockFd = ::open(lockPath.constData(),
                    O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0600);
    if (lockFd < 0 || ::flock(lockFd, LOCK_EX | LOCK_NB) != 0) {
      cleanup();
      throw std::runtime_error("Cannot reserve SyncD pipe");
    }
    struct stat st {};
    if (::lstat(path.constData(), &st) == 0) {
      if (!S_ISSOCK(st.st_mode) || hasLiveListener(path) ||
          ::unlink(path.constData()) != 0) {
        cleanup();
        throw std::runtime_error("Cannot reserve SyncD pipe");
      }
    } else if (errno != ENOENT) {
      cleanup();
      throw std::runtime_error("Cannot reserve SyncD pipe");
    }

    listenFd = ::socket(AF_UNIX, SOCK_STREAM, 0);
    if (listenFd < 0 || !configureSocket(listenFd)) {
      cleanup();
      throw std::runtime_error("Cannot reserve SyncD pipe");
    }
    struct sockaddr_un addr {};
    addr.sun_family = AF_UNIX;
    std::memcpy(addr.sun_path, path.constData(),
                static_cast<size_t>(path.size()));
    if (::bind(listenFd, reinterpret_cast<const sockaddr *>(&addr),
               sizeof(addr)) != 0) {
      cleanup();
      throw std::runtime_error("Cannot reserve SyncD pipe");
    }
    bound = true;
    if (::chmod(path.constData(), 0600) != 0 || ::listen(listenFd, 1) != 0) {
      cleanup();
      throw std::runtime_error("Cannot accept pipe");
    }
    QObject::connect(&timer, &QTimer::timeout, &timer, [this] { tick(); });
    timer.start(10);
  }

  /// ~Impl closes active connections, unlinks the owned socket and releases the
  /// exclusive lock.
  ~Impl() {
    timer.stop();
    cleanup();
  }

  void cleanup() {
    peer.reset();
    if (listenFd >= 0) {
      ::close(listenFd);
      listenFd = -1;
    }
    if (bound) {
      ::unlink(path.constData());
      bound = false;
    }
    if (lockFd >= 0) {
      ::close(lockFd);
      lockFd = -1;
    }
  }

  /// authenticate verifies that the connected peer runs as the current user.
  bool authenticate(int fd) const {
    uid_t uid = 0;
    gid_t gid = 0;
    if (::getpeereid(fd, &uid, &gid) != 0 || uid != ::geteuid())
      return false;
    pid_t pid = 0;
    socklen_t len = sizeof(pid);
    if (::getsockopt(fd, SOL_LOCAL, LOCAL_PEERPID, &pid, &len) != 0 || pid <= 0)
      return false;
    return true;
  }

  /// queue enforces the bounded 4 MiB output budget before adding a frame.
  void queue(Peer &p, const QJsonDocument &d) {
    const auto frame = frameMessage(d);
    if (frame.size() > 1048580 ||
        p.output.size() + p.sending.size() + frame.size() > 4194304) {
      p.dead = true;
      return;
    }
    p.output += frame;
  }

  /// messages dispatches bounded batches in arrival order and stops on the
  /// first frame that terminates the connection.
  void messages(Peer &p) {
    int processed = 0;
    while (!p.dead && p.input.size() >= 4 && processed++ < 32) {
      const auto size = qFromLittleEndian<quint32>(p.input.constData());
      if (!size || size > 1048576) {
        p.dead = true;
        return;
      }
      if (p.input.size() < static_cast<qsizetype>(size) + 4)
        return;
      QJsonDocument d;
      if (!decodeMessage(p.input.mid(4, static_cast<qsizetype>(size)), d)) {
        p.dead = true;
        return;
      }
      p.input.remove(0, static_cast<qsizetype>(size) + 4);
      if (d.isArray()) {
        if (d.array().isEmpty() || d.array().size() > 32) {
          p.dead = true;
          return;
        }
        QJsonArray replies;
        for (const auto &request : d.array()) {
          const auto reply =
              control.dispatch(request, p.negotiated, p.subscribed);
          if (!reply.isNull())
            replies.append(reply);
        }
        if (!replies.isEmpty())
          queue(p, QJsonDocument(replies));
      } else {
        const auto reply =
            control.dispatch(d.object(), p.negotiated, p.subscribed);
        if (!reply.isNull())
          queue(p, QJsonDocument(reply.toObject()));
      }
    }
  }

  /// tick advances nonblocking socket I/O and publishes state events on the
  /// control thread.
  void tick() {
    const auto power = control.powerGeneration();
    if (power != powerGeneration) {
      powerGeneration = power;
      if (peer && !peer->dead)
        peer->stalled.restart();
    }
    if (!peer && !control.shutdownRequested()) {
      const int fd = ::accept(listenFd, nullptr, nullptr);
      if (fd >= 0) {
        if (!configureSocket(fd) || !authenticate(fd)) {
          ::close(fd);
        } else {
          peer = std::make_unique<Peer>(fd);
        }
      }
    }
    if (peer && !peer->dead) {
      auto &p = *peer;
      if (!control.shutdownRequested()) {
        std::array<char, 16384> chunk{};
        for (int reads = 0; reads < 4 && !p.dead; ++reads) {
          const ssize_t n = ::read(p.fd, chunk.data(), chunk.size());
          if (n > 0) {
            if (p.input.size() + n > 2 * 1024 * 1024) {
              p.dead = true;
              break;
            }
            p.input.append(chunk.data(), static_cast<qsizetype>(n));
            p.stalled.restart();
          } else if (n == 0) {
            p.dead = true;
            break;
          } else if (errno == EAGAIN || errno == EWOULDBLOCK) {
            break;
          } else if (errno != EINTR) {
            p.dead = true;
            break;
          }
        }
      }
      if (!p.dead)
        messages(p);
      if (!p.dead && p.subscribed &&
          (p.seq != control.sequence() ||
           p.transientSeq != control.transientSequence())) {
        queue(p, QJsonDocument(QJsonObject{{"jsonrpc", "2.0"},
                                           {"method", "event"},
                                           {"params", control.projection()}}));
        p.seq = control.sequence();
        p.transientSeq = control.transientSequence();
      }
      while (!p.dead) {
        if (p.sending.isEmpty())
          p.sending.swap(p.output);
        if (p.sending.isEmpty())
          break;
        const ssize_t n = ::write(p.fd, p.sending.constData(),
                                  static_cast<size_t>(p.sending.size()));
        if (n > 0) {
          p.sending.remove(0, static_cast<qsizetype>(n));
          p.stalled.restart();
        } else if (n < 0 && (errno == EAGAIN || errno == EWOULDBLOCK)) {
          break;
        } else if (n < 0 && errno == EINTR) {
          continue;
        } else {
          p.dead = true;
          break;
        }
      }
      if (!p.dead &&
          (!p.input.isEmpty() || !p.sending.isEmpty() || !p.output.isEmpty() ||
           !p.negotiated) &&
          p.stalled.elapsed() > 15000)
        p.dead = true;
    }
    if (peer && peer->dead && !control.shutdownRequested())
      peer.reset();
    if (control.shutdownRequested()) {
      const bool drained =
          !peer || peer->dead ||
          (peer->output.isEmpty() && peer->sending.isEmpty());
      if (drained)
        QCoreApplication::quit();
    }
  }
};

PipeServer::PipeServer(Control &control, const QString &profile)
    : impl_(std::make_unique<Impl>(control, profile)) {}

PipeServer::~PipeServer() = default;
