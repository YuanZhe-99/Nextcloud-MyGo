// SPDX-License-Identifier: GPL-3.0-only
#define __STDC_WANT_LIB_EXT1__ 1
#include "login.h"
#include <CoreFoundation/CoreFoundation.h>
#include <QScopeGuard>
#include <Security/Security.h>
#include <cstring>
#include <stdexcept>

namespace {
constexpr qsizetype maxCredentialBytes = 65536;

/// cfString converts a UTF-8 QString into an owned CFStringRef.
CFStringRef cfString(const QString &value) {
  const auto utf8 = value.toUtf8();
  return CFStringCreateWithBytes(
      kCFAllocatorDefault, reinterpret_cast<const UInt8 *>(utf8.constData()),
      utf8.size(), kCFStringEncodingUTF8, false);
}

/// zeroBytes clears secret bytes in place before their container is freed.
void zeroBytes(QByteArray &bytes) {
  if (!bytes.isEmpty())
    memset_s(bytes.data(), static_cast<rsize_t>(bytes.size()), 0,
             static_cast<rsize_t>(bytes.size()));
}
} // namespace

void writeCredential(const QString &reference, const QString &user,
                     const QString &password) {
  auto bytes = password.toUtf8();
  const auto wipe = qScopeGuard([&] { zeroBytes(bytes); });
  if (bytes.isEmpty() || bytes.size() > maxCredentialBytes)
    throw std::runtime_error("Credential cannot be stored");

  CFStringRef account = cfString(reference);
  CFStringRef label = cfString(QStringLiteral("Nextcloud MyGo (") + user + ')');
  CFDataRef data = CFDataCreate(
      kCFAllocatorDefault, reinterpret_cast<const UInt8 *>(bytes.constData()),
      bytes.size());
  const auto release = qScopeGuard([&] {
    if (account)
      CFRelease(account);
    if (label)
      CFRelease(label);
    if (data)
      CFRelease(data);
  });
  if (!account || !label || !data)
    throw std::runtime_error("CREDENTIALS_LOCKED");

  const void *addKeys[] = {kSecClass, kSecAttrService, kSecAttrAccount,
                           kSecAttrLabel, kSecValueData};
  const void *addValues[] = {kSecClassGenericPassword, CFSTR("Nextcloud-MyGo"),
                             account, label, data};
  CFDictionaryRef addQuery = CFDictionaryCreate(
      kCFAllocatorDefault, addKeys, addValues, 5, &kCFTypeDictionaryKeyCallBacks,
      &kCFTypeDictionaryValueCallBacks);
  if (!addQuery)
    throw std::runtime_error("CREDENTIALS_LOCKED");
  const auto releaseAdd = qScopeGuard([&] { CFRelease(addQuery); });

  OSStatus status = SecItemAdd(addQuery, nullptr);
  if (status == errSecDuplicateItem) {
    const void *findKeys[] = {kSecClass, kSecAttrService, kSecAttrAccount};
    const void *findValues[] = {kSecClassGenericPassword,
                                CFSTR("Nextcloud-MyGo"), account};
    CFDictionaryRef findQuery = CFDictionaryCreate(
        kCFAllocatorDefault, findKeys, findValues, 3,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    const void *updKeys[] = {kSecAttrLabel, kSecValueData};
    const void *updValues[] = {label, data};
    CFDictionaryRef updAttrs = CFDictionaryCreate(
        kCFAllocatorDefault, updKeys, updValues, 2,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    const auto releaseUpd = qScopeGuard([&] {
      if (findQuery)
        CFRelease(findQuery);
      if (updAttrs)
        CFRelease(updAttrs);
    });
    if (!findQuery || !updAttrs)
      throw std::runtime_error("CREDENTIALS_LOCKED");
    status = SecItemUpdate(findQuery, updAttrs);
  }
  if (status != errSecSuccess)
    throw std::runtime_error("CREDENTIALS_LOCKED");
}

QString readCredential(const QString &reference) {
  const auto value = findCredential(reference);
  if (!value)
    throw std::runtime_error("AUTH_REQUIRED");
  return *value;
}

std::optional<QString> findCredential(const QString &reference) {
  CFStringRef account = cfString(reference);
  if (!account)
    throw std::runtime_error("CREDENTIALS_LOCKED");
  const auto releaseAccount = qScopeGuard([&] { CFRelease(account); });

  const void *keys[] = {kSecClass, kSecAttrService, kSecAttrAccount,
                        kSecReturnData, kSecMatchLimit};
  const void *values[] = {kSecClassGenericPassword, CFSTR("Nextcloud-MyGo"),
                          account, kCFBooleanTrue, kSecMatchLimitOne};
  CFDictionaryRef query = CFDictionaryCreate(
      kCFAllocatorDefault, keys, values, 5, &kCFTypeDictionaryKeyCallBacks,
      &kCFTypeDictionaryValueCallBacks);
  if (!query)
    throw std::runtime_error("CREDENTIALS_LOCKED");
  const auto releaseQuery = qScopeGuard([&] { CFRelease(query); });

  CFTypeRef result = nullptr;
  const OSStatus status = SecItemCopyMatching(query, &result);
  if (status == errSecItemNotFound)
    return std::nullopt;
  if (status != errSecSuccess || !result)
    throw std::runtime_error("CREDENTIALS_LOCKED");
  const auto releaseResult = qScopeGuard([&] { CFRelease(result); });
  if (CFGetTypeID(result) != CFDataGetTypeID())
    throw std::runtime_error("CREDENTIALS_LOCKED");

  auto data = static_cast<CFDataRef>(result);
  const auto length = CFDataGetLength(data);
  QByteArray bytes(static_cast<qsizetype>(length), '\0');
  const auto wipe = qScopeGuard([&] { zeroBytes(bytes); });
  if (length > 0)
    CFDataGetBytes(data, CFRangeMake(0, length),
                   reinterpret_cast<UInt8 *>(bytes.data()));
  return QString::fromUtf8(bytes);
}

void removeCredential(const QString &reference) {
  CFStringRef account = cfString(reference);
  if (!account)
    throw std::runtime_error("Credential cleanup failed");
  const auto releaseAccount = qScopeGuard([&] { CFRelease(account); });

  const void *keys[] = {kSecClass, kSecAttrService, kSecAttrAccount};
  const void *values[] = {kSecClassGenericPassword, CFSTR("Nextcloud-MyGo"),
                          account};
  CFDictionaryRef query = CFDictionaryCreate(
      kCFAllocatorDefault, keys, values, 3, &kCFTypeDictionaryKeyCallBacks,
      &kCFTypeDictionaryValueCallBacks);
  if (!query)
    throw std::runtime_error("Credential cleanup failed");
  const auto releaseQuery = qScopeGuard([&] { CFRelease(query); });

  const OSStatus status = SecItemDelete(query);
  if (status != errSecSuccess && status != errSecItemNotFound)
    throw std::runtime_error("Credential cleanup failed");
}
