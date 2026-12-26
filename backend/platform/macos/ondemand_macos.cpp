// SPDX-License-Identifier: GPL-3.0-only
#include "platform/ondemand.h"
#include <stdexcept>

bool OnDemandRoot::available() { return false; }

bool OnDemandRoot::cloudFilesRunning() { return false; }

OnDemandRoot::OnDemandRoot(const Identity &, const QString &, const QString &,
                           const OCC::AccountPtr &, OCC::SyncJournalDb *,
                           bool) {
  throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
}

OnDemandRoot::~OnDemandRoot() = default;

void OnDemandRoot::close() { closed_ = true; }

bool OnDemandRoot::busy() const { return false; }

bool OnDemandRoot::holds(const QString &, const QByteArray &) const {
  return false;
}

OnDemandRoot::Conversion OnDemandRoot::convertExisting(OCC::SyncJournalDb &,
                                                       const QDeadlineTimer &) {
  throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
}

QString OnDemandRoot::ownershipError(const QString &, const Identity &, bool) {
  return {};
}

QString OnDemandRoot::conversionError(const QString &, const Identity &) {
  return QStringLiteral("UNSUPPORTED_FOLDER_MODE");
}

QString OnDemandRoot::navigationTarget(const QString &, const QString &) {
  return {};
}

QString OnDemandRoot::navigationClsid(const QString &, const QString &) {
  return {};
}

QString OnDemandRoot::navigationTitle(const QString &) { return {}; }

bool OnDemandRoot::reconcileNavigation(const QString &, const QString &,
                                       const QList<NavigationFolder> &,
                                       const QString &) {
  return false;
}

QString OnDemandRoot::ownershipReason(long, bool, const QString &, bool) {
  return QStringLiteral("UNSUPPORTED_FOLDER_MODE");
}

QString OnDemandRoot::unregister(const QString &, const Identity &) {
  return {};
}
