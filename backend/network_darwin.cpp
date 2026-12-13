// SPDX-License-Identifier: GPL-3.0-only
#include "network_monitor.h"
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOMessage.h>
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <QCryptographicHash>
#include <QScopeGuard>
#include <SystemConfiguration/SystemConfiguration.h>
#include <algorithm>
#include <arpa/inet.h>
#include <dispatch/dispatch.h>
#include <ifaddrs.h>
#include <net/if.h>
#include <netinet/in.h>
#include <sys/socket.h>

namespace {
/// appendCFStrings appends all UTF-8 string items from an array/dictionary key
/// into out without persisting or logging interface identifiers.
void appendCFStringValue(CFTypeRef value, QByteArray &out) {
  if (!value)
    return;
  if (CFGetTypeID(value) == CFStringGetTypeID()) {
    auto str = static_cast<CFStringRef>(value);
    const CFIndex len = CFStringGetMaximumSizeForEncoding(
                            CFStringGetLength(str), kCFStringEncodingUTF8) +
                        1;
    QByteArray buf(static_cast<qsizetype>(len), '\0');
    if (CFStringGetCString(str, buf.data(), len, kCFStringEncodingUTF8)) {
      out.append(buf.constData());
      out.append('\0');
    }
  } else if (CFGetTypeID(value) == CFArrayGetTypeID()) {
    auto arr = static_cast<CFArrayRef>(value);
    const CFIndex count = CFArrayGetCount(arr);
    for (CFIndex i = 0; i < count; ++i)
      appendCFStringValue(CFArrayGetValueAtIndex(arr, i), out);
  }
}
} // namespace

/// State owns SystemConfiguration and IOKit power handles on a dedicated serial
/// queue; callbacks touch only an atomic bit and destruction drains the queue.
struct NetworkMonitor::State {
  std::atomic_bool dirty{true};
  dispatch_queue_t queue = nullptr;
  SCDynamicStoreRef store = nullptr;
  IONotificationPortRef powerPort = nullptr;
  io_object_t powerNotifier = 0;
  io_connect_t rootPort = 0;
  QByteArray fingerprint;
  unsigned polls = 0;

  static void storeChanged(SCDynamicStoreRef, CFArrayRef, void *info) {
    static_cast<State *>(info)->dirty.store(true);
  }

  static void powerChanged(void *info, io_service_t, natural_t messageType,
                           void *messageArgument) {
    auto *s = static_cast<State *>(info);
    switch (messageType) {
    case kIOMessageCanSystemSleep:
      IOAllowPowerChange(s->rootPort,
                         reinterpret_cast<intptr_t>(messageArgument));
      break;
    case kIOMessageSystemWillSleep:
      s->dirty.store(true);
      IOAllowPowerChange(s->rootPort,
                         reinterpret_cast<intptr_t>(messageArgument));
      break;
    case kIOMessageSystemWillPowerOn:
    case kIOMessageSystemHasPoweredOn:
      s->dirty.store(true);
      break;
    default:
      break;
    }
  }
};

NetworkMonitor::NetworkMonitor() : state_(std::make_unique<State>()) {
  auto *s = state_.get();
  s->queue = dispatch_queue_create("com.yuanzhe.nextcloud-mygo.network",
                                   DISPATCH_QUEUE_SERIAL);
  if (s->queue) {
    SCDynamicStoreContext ctx{};
    ctx.info = s;
    s->store = SCDynamicStoreCreate(kCFAllocatorDefault,
                                    CFSTR("Nextcloud-MyGo-SyncD"),
                                    State::storeChanged, &ctx);
    if (s->store) {
      const void *keys[] = {CFSTR("State:/Network/Global/IPv4"),
                            CFSTR("State:/Network/Global/IPv6"),
                            CFSTR("State:/Network/Global/DNS")};
      const void *patterns[] = {CFSTR("State:/Network/Interface/[^/]+/IPv4"),
                                CFSTR("State:/Network/Interface/[^/]+/IPv6"),
                                CFSTR("State:/Network/Interface/[^/]+/Link")};
      CFArrayRef keyArr =
          CFArrayCreate(kCFAllocatorDefault, keys, 3, &kCFTypeArrayCallBacks);
      CFArrayRef patArr = CFArrayCreate(kCFAllocatorDefault, patterns, 3,
                                        &kCFTypeArrayCallBacks);
      if (keyArr && patArr)
        SCDynamicStoreSetNotificationKeys(s->store, keyArr, patArr);
      if (keyArr)
        CFRelease(keyArr);
      if (patArr)
        CFRelease(patArr);
      SCDynamicStoreSetDispatchQueue(s->store, s->queue);
    }
    s->rootPort = IORegisterForSystemPower(s, &s->powerPort,
                                           State::powerChanged,
                                           &s->powerNotifier);
    if (s->rootPort && s->powerPort)
      IONotificationPortSetDispatchQueue(s->powerPort, s->queue);
  }
  timer_.setInterval(250);
  QObject::connect(&timer_, &QTimer::timeout, this, [this] { poll(); });
  timer_.start();
}

NetworkMonitor::~NetworkMonitor() {
  timer_.stop();
  auto *s = state_.get();
  if (s->store) {
    SCDynamicStoreSetDispatchQueue(s->store, nullptr);
    CFRelease(s->store);
    s->store = nullptr;
  }
  if (s->rootPort) {
    IODeregisterForSystemPower(&s->powerNotifier);
    if (s->powerPort) {
      IONotificationPortDestroy(s->powerPort);
      s->powerPort = nullptr;
    }
    IOServiceClose(s->rootPort);
    s->rootPort = 0;
  }
  if (s->queue) {
    dispatch_sync(s->queue, ^{});
    dispatch_release(s->queue);
    s->queue = nullptr;
  }
}

void NetworkMonitor::poll() {
  const bool notified = state_->dirty.exchange(false);
  if (!notified && ++state_->polls % 120 != 0)
    return;

  struct ifaddrs *addrs = nullptr;
  const bool enumerated = ::getifaddrs(&addrs) == 0;
  const auto freeAddrs = qScopeGuard([&] {
    if (addrs)
      ::freeifaddrs(addrs);
  });

  // Enumeration failure is unknown, not offline; still invalidate old health.
  bool online = !enumerated;
  QList<QByteArray> parts;
  if (enumerated) {
    for (auto *a = addrs; a; a = a->ifa_next) {
      if (!a->ifa_addr)
        continue;
      if ((a->ifa_flags & IFF_LOOPBACK) != 0 ||
          (a->ifa_flags & (IFF_UP | IFF_RUNNING)) != (IFF_UP | IFF_RUNNING))
        continue;
      const auto family = a->ifa_addr->sa_family;
      if (family != AF_INET && family != AF_INET6)
        continue;
      online = true;
      QByteArray part;
      if (a->ifa_name) {
        part.append(a->ifa_name);
        part.append('\0');
      }
      if (family == AF_INET) {
        const auto *in = reinterpret_cast<const sockaddr_in *>(a->ifa_addr);
        part.append(reinterpret_cast<const char *>(&in->sin_addr),
                    sizeof(in->sin_addr));
      } else {
        const auto *in6 = reinterpret_cast<const sockaddr_in6 *>(a->ifa_addr);
        part.append(reinterpret_cast<const char *>(&in6->sin6_addr),
                    sizeof(in6->sin6_addr));
      }
      parts.append(part);
    }
  }

  if (state_->store) {
    for (CFStringRef key : {CFSTR("State:/Network/Global/DNS"),
                            CFSTR("State:/Network/Global/IPv4"),
                            CFSTR("State:/Network/Global/IPv6")}) {
      CFPropertyListRef val = SCDynamicStoreCopyValue(state_->store, key);
      if (!val)
        continue;
      const auto releaseVal = qScopeGuard([&] { CFRelease(val); });
      if (CFGetTypeID(val) == CFDictionaryGetTypeID()) {
        auto dict = static_cast<CFDictionaryRef>(val);
        QByteArray meta;
        appendCFStringValue(CFDictionaryGetValue(dict, CFSTR("ServerAddresses")),
                            meta);
        appendCFStringValue(CFDictionaryGetValue(dict, CFSTR("SearchDomains")),
                            meta);
        appendCFStringValue(CFDictionaryGetValue(dict, CFSTR("Router")), meta);
        appendCFStringValue(CFDictionaryGetValue(dict, CFSTR("PrimaryService")),
                            meta);
        if (!meta.isEmpty())
          parts.append(meta);
      }
    }
  }

  std::sort(parts.begin(), parts.end());
  QByteArray joined(1, online ? '1' : '0');
  for (const auto &part : parts)
    joined.append(part);
  const auto hash =
      QCryptographicHash::hash(joined, QCryptographicHash::Sha256);
  if (notified || hash != state_->fingerprint) {
    state_->fingerprint = hash;
    if (changed)
      changed(online);
  }
}
