// SPDX-License-Identifier: GPL-3.0-only
#include "engine_runtime.h"
#include "namespace.h"
#include <QPointer>
#include <QRandomGenerator>
#include <algorithm>
#include <limits>
#include <stdexcept>

EngineRuntime::EngineRuntime() {
  clock_.start();
  timer_.setInterval(250);
  QObject::connect(&timer_, &QTimer::timeout, this, [this] { tick(); });
  timer_.start();
}

EngineRuntime::~EngineRuntime() {
  if (!idle())
    qFatal("Engine runtime destroyed before shutdown completed");
}

void EngineRuntime::add(const QString &folder, const QString &account,
                        const EngineAdapter::Binding &binding) {
  if (stopping_ || folders_.contains(folder))
    throw std::logic_error("Cannot register folder runtime");
  auto bound = binding;
  bound.networkGeneration = networkGeneration_;
  bound.folderId = folder;
  bound.accountId = account;
  auto adapter = std::make_unique<EngineAdapter>(bound);
  adapter->constrained = [owner = QPointer(this),
                          account](const QString &reason, qint64 delayMs) {
    if (owner && reason == "SERVER_THROTTLED")
      owner->throttleObserved(account, delayMs);
  };
  adapter->completed = [this, folder](const EngineAdapter::Result &result) {
    if (!active_ || active_->folder != folder)
      qFatal("Engine completion does not match active generation");
    auto &entry = folders_.at(folder);
    if (result.reason == "SERVER_THROTTLED" && result.retryAfterMs != 0)
      throttleObserved(entry.account, result.retryAfterMs);
    settle(scheduler_, *active_, result, entry.failures, clock_.elapsed());
    active_.reset();
    const bool completingShutdown = stopping_;
    if (cycle)
      cycle(folder, result);
    if (completingShutdown)
      finishShutdown();
  };
  const auto now = clock_.elapsed();
  auto watcher = std::make_unique<RootWatcher>(binding.localPath);
  watcher->changed = [this, folder](bool audit) {
    wake(folder, audit ? Scheduler::Reason::Audit : Scheduler::Reason::Local);
  };
  scheduler_.add(folder, account);
  folders_.emplace(folder,
                   Folder{account, std::move(adapter), std::move(watcher),
                          now + 60000, now + 86400000});
  scheduler_.enqueue(folder, Scheduler::Reason::Recovery, now);
}

void EngineRuntime::settle(Scheduler &scheduler, const Scheduler::Run &run,
                           const EngineAdapter::Result &result,
                           unsigned &failures, qint64 now) {
  // A restarted cycle is no failure: its work stays pending and its
  // follow-up discovers again shortly, without backoff and without a
  // blocker (EngineAdapter::Result::restarted).
  if (!result.restarted)
    failures = result.success ? 0 : std::min(failures + 1, 8u);
  auto retryAt = now + (result.restarted
                            ? restartDelayMs
                            : std::min<qint64>(300000, 1000LL << failures));
  if (result.reason == "REMOTE_LOCKED" || result.reason == "SERVER_THROTTLED")
    retryAt =
        result.retryAfterMs < 0
            ? std::numeric_limits<qint64>::max()
            : std::max(retryAt,
                       now + std::min(result.retryAfterMs,
                                      std::numeric_limits<qint64>::max() - now));
  if (result.success || result.restarted)
    scheduler.complete(run, result.success, retryAt);
  else
    scheduler.fail(run, result.reason, retryAt);
  if (result.followUp)
    scheduler.enqueue(run.folder, Scheduler::Reason::FollowUp, now);
}

bool EngineRuntime::remove(const QString &folder) {
  if (active_ && active_->folder == folder)
    return false;
  scheduler_.remove(folder);
  return folders_.erase(folder) != 0;
}

void EngineRuntime::wake(const QString &folder, Scheduler::Reason reason) {
  if (!stopping_) {
    if (reason == Scheduler::Reason::User)
      scheduler_.block(folder, "PERMISSION_DENIED", false);
    scheduler_.enqueue(folder, reason, clock_.elapsed());
  }
}

void EngineRuntime::block(const QString &folder, const QString &reason,
                          bool blocked) {
  scheduler_.block(folder, reason, blocked);
  if (blocked && active_ && active_->folder == folder)
    folders_.at(folder).adapter->stop();
}

void EngineRuntime::pause(bool value) {
  if (stopping_)
    return;
  paused_ = value;
  scheduler_.freeze(paused_ || held_);
  if (value && active_)
    folders_.at(active_->folder).adapter->stop();
}

void EngineRuntime::hold(bool value) {
  if (stopping_)
    return;
  held_ = value;
  scheduler_.freeze(paused_ || held_);
}

void EngineRuntime::authorize(const QString &folder, const QString &digest,
                              qint64 remainingMilliseconds) {
  folders_.at(folder).adapter->authorize(digest, remainingMilliseconds);
  scheduler_.block(folder, "awaitingDecision", false);
  scheduler_.enqueue(folder, Scheduler::Reason::User, clock_.elapsed());
}

void EngineRuntime::shutdown() {
  if (stopping_)
    return;
  stopping_ = true;
  shutdownStarted_ = clock_.elapsed();
  scheduler_.freeze(true);
  timer_.stop();
  if (active_)
    folders_.at(active_->folder).adapter->stop();
  else
    finishShutdown();
}

void EngineRuntime::finishShutdown() {
  if (shutdownFinished_ || active_)
    return;
  bool drained = true;
  for (auto &[id, entry] : folders_) {
    entry.watcher.reset();
    drained = entry.adapter->retire().networkDrained && drained;
  }
  if (!drained) {
    if (clock_.elapsed() - shutdownStarted_ >= 120000)
      qFatal("Network context failed to drain during bounded shutdown");
    QTimer::singleShot(10, this, [this] { finishShutdown(); });
    return;
  }
  shutdownFinished_ = true;
  if (stopped)
    stopped();
}

bool EngineRuntime::idle() const { return !active_; }

bool EngineRuntime::quiesceAccount(const QString &account, bool cancelActive) {
  // On-demand requests of the old epoch are refused from now on; running
  // hydrations finish like a transfer (PLAN §2.3).
  bool quiescent = true;
  for (const auto &[id, entry] : folders_)
    if (entry.account == account) {
      scheduler_.block(id, "switchInProgress", true);
      entry.adapter->closeRequests();
      quiescent = entry.adapter->quiescent() && quiescent;
    }
  if (active_ && folders_.at(active_->folder).account == account) {
    if (cancelActive)
      folders_.at(active_->folder).adapter->stop();
    return false;
  }
  return quiescent;
}

QString EngineRuntime::retireAccount(const QString &account) {
  if (!quiesceAccount(account, false))
    return "QUIESCE_STALLED";
  QString reason;
  for (const auto &[id, entry] : folders_) {
    if (entry.account != account)
      continue;
    const auto proof = entry.adapter->retire();
    if (!proof.journalCommitted)
      reason = "JOURNAL_ERROR";
    else if (!proof.networkDrained && reason.isEmpty())
      reason = "QUIESCE_STALLED";
  }
  return reason;
}

void EngineRuntime::rebindAccount(const QString &account, const QUrl &server,
                                  quint64 epoch, const QString &login) {
  if (stopping_)
    throw std::runtime_error("CANCELLED");
  const auto reason = retireAccount(account);
  if (!reason.isEmpty())
    throw std::runtime_error(reason.toStdString());
  for (auto &[id, entry] : folders_)
    if (entry.account == account) {
      entry.adapter->rebind(server, epoch, login);
      // Rebinding invalidates authorization; fresh discovery must produce a new
      // proposal.
      scheduler_.block(id, "awaitingDecision", false);
      // Failures on the old address say nothing about the new one: its
      // reconciliation starts now, not after their backoff (sleep-resume
      // regression: it waited out 60 s earned on the unreachable primary).
      scheduler_.clearRetry(id);
      entry.failures = 0;
    }
}

void EngineRuntime::blockAccount(const QString &account, const QString &reason,
                                 bool blocked) {
  for (const auto &[id, entry] : folders_)
    if (entry.account == account)
      block(id, reason, blocked);
}

void EngineRuntime::throttleAccount(const QString &account, qint64 delayMs) {
  scheduler_.throttleAccount(account, delayMs, clock_.elapsed());
  if (active_ && folders_.at(active_->folder).account == account)
    folders_.at(active_->folder).adapter->stop();
}

void EngineRuntime::throttleObserved(const QString &account, qint64 delayMs) {
  try {
    if (serverThrottled)
      serverThrottled(account, delayMs);
  } catch (...) {
    qFatal("Server throttle persistence failed");
  }
  throttleAccount(account, delayMs);
}

void EngineRuntime::credentialsRenewed(const QString &account) {
  for (const auto &[id, entry] : folders_) {
    if (entry.account != account)
      continue;
    scheduler_.block(id, "AUTH_REQUIRED", false);
    scheduler_.block(id, "CREDENTIALS_LOCKED", false);
  }
}

void EngineRuntime::endpointVerified(const QString &account) {
  for (const auto &[id, entry] : folders_) {
    if (entry.account != account)
      continue;
    for (const auto &reason :
         {"TLS_ERROR", "ENDPOINT_UNTRUSTED", "ENDPOINT_IDENTITY_MISMATCH"})
      scheduler_.block(id, reason, false);
  }
}

QString EngineRuntime::rebindError(const QString &account,
                                   const QUrl &server) const {
  for (const auto &[id, entry] : folders_) {
    if (entry.account != account)
      continue;
    const auto reason = entry.adapter->rebindError(server);
    if (!reason.isEmpty())
      return reason;
  }
  return {};
}

void EngineRuntime::resumeAccount(const QString &account) {
  if (stopping_)
    return;
  for (const auto &[id, entry] : folders_) {
    if (entry.account == account) {
      scheduler_.enqueue(id, Scheduler::Reason::Recovery, clock_.elapsed());
      scheduler_.block(id, "switchInProgress", false);
    }
  }
}

EngineAdapter::Requests EngineRuntime::requests(const QString &folder) const {
  return folders_.at(folder).adapter->requests();
}

void EngineRuntime::tick() {
  if (stopping_)
    return;
  const auto now = clock_.elapsed();
  for (auto &[id, entry] : folders_) {
    if (now >= entry.pollAt) {
      scheduler_.enqueue(id, Scheduler::Reason::Remote, now);
      entry.pollAt = now + 48000 + QRandomGenerator::global()->bounded(24001);
    }
    if (now >= entry.auditAt) {
      scheduler_.enqueue(id, Scheduler::Reason::Audit, now);
      entry.auditAt = now + 86400000;
    }
  }
  QSet<QString> hydratingNow, queuedNow;
  for (const auto &[id, entry] : folders_) {
    if (entry.adapter->hydrating())
      hydratingNow.insert(id);
    if (queued(id))
      queuedNow.insert(id);
  }
  const bool statusChanged =
      hydratingNow != publishedHydrating_ || queuedNow != publishedQueued_;
  if (active_) {
    const auto &adapter = *folders_.at(active_->folder).adapter;
    const auto bytes = adapter.cycleBytes();
    if (rateAt_ == 0) {
      rateAt_ = now;
      rateBytes_ = bytes;
      bytesPerSecond_ = 0;
    } else if (now - rateAt_ >= 500) {
      const auto dt = now - rateAt_;
      const auto delta = bytes >= rateBytes_ ? bytes - rateBytes_ : 0;
      const auto instant = (delta * 1000) / quint64(dt);
      if (delta > 0)
        bytesPerSecond_ = bytesPerSecond_ == 0
                              ? instant
                              : (bytesPerSecond_ * 2 + instant * 3) / 5;
      else if (now - rateAt_ >= 1500)
        bytesPerSecond_ = 0;
      rateAt_ = now;
      rateBytes_ = bytes;
    }
    // Publish memory-only progress at most every ~500 ms (or immediately when
    // hydrating/queued state changes).
    const auto current = progress(active_->folder);
    if (progressed &&
        (statusChanged || (current != published_ && now - progressAt_ >= 500))) {
      published_ = current;
      publishedHydrating_ = hydratingNow;
      publishedQueued_ = queuedNow;
      progressAt_ = now;
      progressed();
    }
    return;
  }
  published_.reset();
  rateAt_ = 0;
  rateBytes_ = 0;
  bytesPerSecond_ = 0;
  if (progressed && statusChanged) {
    publishedHydrating_ = hydratingNow;
    publishedQueued_ = queuedNow;
    progressAt_ = now;
    progressed();
  }
  active_ = scheduler_.take(now);
  if (!active_)
    return;
  const auto id = active_->folder;
  try {
    if (started)
      started(id);
    folders_.at(id).adapter->start();
  } catch (const std::exception &error) {
    // Metadata exceptions carry an internal delay, not an IPC field. Preserve
    // it before converting to the sanitized completion reason.
    const auto *metadata = dynamic_cast<const MetadataError *>(&error);
    if (metadata && QString::fromUtf8(error.what()) == "SERVER_THROTTLED") {
      const auto account = folders_.at(id).account;
      throttleObserved(account, metadata->retryAfterMs);
    }
    const auto reason = QString::fromUtf8(error.what());
    const auto finishedAt = clock_.elapsed();
    const auto delay =
        metadata &&
                (reason == "REMOTE_LOCKED" || reason == "SERVER_THROTTLED") &&
                metadata->retryAfterMs != 0
            ? metadata->retryAfterMs
            : 60000;
    scheduler_.fail(
        *active_, reason,
        delay < 0
            ? std::numeric_limits<qint64>::max()
            : finishedAt + std::min(delay, std::numeric_limits<qint64>::max() -
                                               finishedAt));
    active_.reset();
    if (cycle)
      cycle(id, {false,
                 false,
                 reason,
                 {},
                 0,
                 0,
                 0,
                 folders_.at(id).adapter->epoch(),
                 0,
                 0,
                 0,
                 folders_.at(id).adapter->networkGeneration(),
                 metadata ? metadata->retryAfterMs : 0});
    if (stopping_)
      finishShutdown();
  }
}

std::optional<EngineRuntime::Progress>
EngineRuntime::progress(const QString &folder) const {
  if (!active_ || active_->folder != folder)
    return {};
  const auto &adapter = *folders_.at(folder).adapter;
  const auto counts = adapter.requests();
  return Progress{counts.activeUploads     ? QStringLiteral("uploading")
                  : counts.activeDownloads ? QStringLiteral("downloading")
                                           : QStringLiteral("checking"),
                  adapter.filesDone(), adapter.cycleBytes(), bytesPerSecond_};
}
