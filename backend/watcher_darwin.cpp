// SPDX-License-Identifier: GPL-3.0-only
#include "watcher.h"
#include <CoreServices/CoreServices.h>
#include <QFileInfo>
#include <QSocketNotifier>
#include <atomic>
#include <cerrno>
#include <dispatch/dispatch.h>
#include <fcntl.h>
#include <unistd.h>

/// State owns the FSEvents stream, its serial dispatch queue, and a self-pipe
/// delivering change notifications to the Qt control thread (INV-06/07).
struct RootWatcher::State {
  FSEventStreamRef stream = nullptr;
  dispatch_queue_t queue = nullptr;
  int pipeFds[2] = {-1, -1};
  std::unique_ptr<QSocketNotifier> notifier;
  std::atomic_bool dirty{false};
  std::atomic_bool audit{false};
  std::atomic<size_t> pendingEvents{0};
  bool started = false;

  static void callback(ConstFSEventStreamRef, void *info, size_t numEvents,
                       void *, const FSEventStreamEventFlags eventFlags[],
                       const FSEventStreamEventId[]) {
    auto *s = static_cast<State *>(info);
    const size_t total =
        s->pendingEvents.fetch_add(numEvents, std::memory_order_relaxed) +
        numEvents;
    bool needAudit = total >= 256;
    for (size_t i = 0; i < numEvents; ++i) {
      const auto f = eventFlags[i];
      if (f & (kFSEventStreamEventFlagMustScanSubDirs |
               kFSEventStreamEventFlagUserDropped |
               kFSEventStreamEventFlagKernelDropped |
               kFSEventStreamEventFlagRootChanged))
        needAudit = true;
    }
    if (needAudit)
      s->audit.store(true);
    s->dirty.store(true);
    const char byte = 1;
    (void)::write(s->pipeFds[1], &byte, 1);
  }
};

RootWatcher::RootWatcher(const QString &path)
    : state_(std::make_unique<State>()) {
  auto &s = *state_;
  const QFileInfo info(path);
  if (!info.exists() || !info.isDir())
    return;
  if (::pipe(s.pipeFds) != 0)
    return;
  for (int fd : s.pipeFds) {
    const int flags = ::fcntl(fd, F_GETFL, 0);
    if (flags < 0 || ::fcntl(fd, F_SETFL, flags | O_NONBLOCK) != 0 ||
        ::fcntl(fd, F_SETFD, FD_CLOEXEC) != 0)
      return;
  }
  const auto utf8 = info.canonicalFilePath().toUtf8();
  CFStringRef cfPath = CFStringCreateWithBytes(
      kCFAllocatorDefault, reinterpret_cast<const UInt8 *>(utf8.constData()),
      utf8.size(), kCFStringEncodingUTF8, false);
  if (!cfPath)
    return;
  const void *paths[] = {cfPath};
  CFArrayRef pathArray =
      CFArrayCreate(kCFAllocatorDefault, paths, 1, &kCFTypeArrayCallBacks);
  CFRelease(cfPath);
  if (!pathArray)
    return;

  FSEventStreamContext ctx{};
  ctx.info = &s;
  s.stream = FSEventStreamCreate(
      kCFAllocatorDefault, State::callback, &ctx, pathArray,
      kFSEventStreamEventIdSinceNow, 0.05,
      kFSEventStreamCreateFlagFileEvents | kFSEventStreamCreateFlagNoDefer |
          kFSEventStreamCreateFlagWatchRoot);
  CFRelease(pathArray);
  if (!s.stream)
    return;

  s.queue = dispatch_queue_create("com.yuanzhe.nextcloud-mygo.watcher",
                                  DISPATCH_QUEUE_SERIAL);
  if (!s.queue)
    return;

  s.notifier = std::make_unique<QSocketNotifier>(
      s.pipeFds[0], QSocketNotifier::Read, this);
  QObject::connect(s.notifier.get(), &QSocketNotifier::activated, this,
                   [this] { ready(); });
  arm();
}

RootWatcher::~RootWatcher() {
  auto &s = *state_;
  s.notifier.reset();
  if (s.stream) {
    if (s.started)
      FSEventStreamStop(s.stream);
    FSEventStreamInvalidate(s.stream);
    FSEventStreamRelease(s.stream);
    s.stream = nullptr;
  }
  if (s.queue) {
    // Drain any in-flight FSEvents callback before releasing State.
    dispatch_sync(s.queue, ^{});
    dispatch_release(s.queue);
    s.queue = nullptr;
  }
  for (int &fd : s.pipeFds) {
    if (fd >= 0) {
      ::close(fd);
      fd = -1;
    }
  }
}

bool RootWatcher::available() const { return state_->started; }

bool RootWatcher::arm() {
  auto &s = *state_;
  if (!s.stream || !s.queue)
    return false;
  FSEventStreamSetDispatchQueue(s.stream, s.queue);
  s.started = FSEventStreamStart(s.stream);
  if (s.notifier)
    s.notifier->setEnabled(s.started);
  return s.started;
}

void RootWatcher::ready() {
  auto &s = *state_;
  char drain[64];
  while (::read(s.pipeFds[0], drain, sizeof(drain)) > 0) {
  }
  if (!s.dirty.exchange(false))
    return;
  s.pendingEvents.store(0, std::memory_order_relaxed);
  const bool needAudit = s.audit.exchange(false);
  if (changed)
    changed(needAudit);
}
