// SPDX-License-Identifier: GPL-3.0-only
#include "control.h"
#include "namespace.h"
#include "platform/ondemand.h"
#include "root.h"
#include "switch_state.h"
#include <QCoreApplication>
#include <QDir>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QMap>
#include <QSqlError>
#include <QSqlQuery>
#include <QUuid>
#include <array>
#include <stdexcept>

namespace {
/// execute requires SQL success without returning database details to IPC.
void execute(QSqlQuery &q) {
  if (!q.exec())
    throw std::runtime_error("INTERNAL_ERROR");
}
/// overlaps compares canonical collection/local paths including ancestor
/// relationships.
bool overlaps(const QString &a, const QString &b,
              Qt::CaseSensitivity sensitivity) {
  return a.compare(b, sensitivity) == 0 || a == "/" || b == "/" ||
         a.startsWith(b + '/', sensitivity) ||
         b.startsWith(a + '/', sensitivity);
}
/// failure builds a sanitized terminal operation error.
QJsonObject failure(const QString &reason) {
  return {{"code", -32000},
          {"message", "Request could not be completed"},
          {"data", QJsonObject{{"reasonCode", reason}}}};
}
#ifdef SYNCD_WITH_ENGINE
/// attachmentReason preserves recognized root/runtime blockers without exposing
/// exception details. Returns: empty for unexpected or Control-storage
/// failures, which must stop admission instead of masquerading as a root
/// problem (INV-10).
QString attachmentReason(const std::exception &error) {
  const auto reason = QString::fromUtf8(error.what());
  const QStringList known{"AUTH_REQUIRED",
                          "CREDENTIALS_LOCKED",
                          "JOURNAL_ERROR",
                          "UNSUPPORTED_FOLDER_MODE",
                          "LOCAL_ROOT_UNAVAILABLE",
                          "FOLDER_ROOT_CHANGED",
                          "FOLDER_OWNED",
                          "ENDPOINT_UNTRUSTED",
                          "ENDPOINT_IDENTITY_MISMATCH",
                          "TLS_ERROR",
                          "RESUME_CONTEXT_UNSUPPORTED"};
  return known.contains(reason) ? reason : QString{};
}
#endif
} // namespace

QJsonArray Control::folderProjection() const {
  QJsonArray result;
  QSqlQuery q(db_);
  q.prepare("SELECT f.id,f.account_id,f.local_path,f.remote_path,f.paused,CASE "
            "WHEN r.phase IN ('waiting','prepared','discarding') THEN "
            "'waitingSignIn' ELSE f.status END,f.reason,f.mode,f.conversion,"
            "f.conversion_reason,f.last_sync FROM "
            "folders f JOIN accounts a ON a.id=f.account_id AND "
            "a.state='ready' LEFT JOIN reauthentication r ON "
            "r.account_id=f.account_id ORDER BY f.id");
  execute(q);
  while (q.next()) {
    const auto id = q.value(0).toString();
    auto status = q.value(5).toString();
    auto reason = q.value(6).toString();
    auto lastSync = q.value(10).toString();
    bool running = false;
#ifdef SYNCD_WITH_ENGINE
    running = runtime_ && runtime_->running(id);
    if (running && status != "waitingSignIn" &&
        !(status == "offline" && !reason.isEmpty())) {
      status = QStringLiteral("syncing");
      reason.clear();
    }
    lastSync = idleChecks_.value(id, lastSync);
#endif
    // A running cycle stays syncing while it cancels; a restarted cycle's
    // folder waiting for its follow-up is paused like any idle one.
    if ((status != "syncing" || !running) && (paused_ || q.value(4).toBool()))
      status = "paused";
    // Protocol 1.9 / 1.13: what a running cycle does now, plus queued and
    // on-demand hydration state; nothing while idle.
    QString phase;
    quint64 filesDone = 0;
    quint64 transferredBytes = 0;
    quint64 bytesPerSecond = 0;
    bool queued = false;
    bool hydrating = false;
#ifdef SYNCD_WITH_ENGINE
    if (runtime_) {
      queued = status != "paused" && runtime_->queued(id);
      hydrating = runtime_->hydrating(id);
      if (status == "syncing") {
        if (const auto progress = runtime_->progress(id)) {
          phase = progress->phase;
          filesDone = progress->filesDone;
          transferredBytes = progress->transferredBytes;
          bytesPerSecond = progress->bytesPerSecond;
        } else
          phase = QStringLiteral("checking");
      }
    }
#endif
    // Protocol 1.11: a pass in progress is still pending to the interface.
    auto conversion = q.value(8).toString();
    if (conversion == "converting")
      conversion = QStringLiteral("pending");
    // Protocol 1.12: the on-demand root's pin, read from Cloud Files, so a
    // change made in Explorer shows too; "" while unknown or for full files.
    QString availability;
#ifdef SYNCD_WITH_ENGINE
    if (runtime_ && q.value(7).toString() == "onDemand")
      availability = runtime_->availability(id);
#endif
    QJsonObject entry{
        {"id", id},
        {"accountId", q.value(1).toString()},
        {"name", QFileInfo(q.value(2).toString()).fileName()},
        {"localPath", q.value(2).toString()},
        {"remotePath", q.value(3).toString()},
        {"userPaused", q.value(4).toBool()},
        {"state", status},
        {"reasonCode", reason},
        {"mode", q.value(7).toString()},
        {"phase", phase},
        {"filesDone", qint64(filesDone)},
        {"transferredBytes", qint64(transferredBytes)},
        {"bytesPerSecond", qint64(bytesPerSecond)},
        {"queued", queued},
        {"hydrating", hydrating},
        {"conversion", conversion},
        {"conversionReason",
         conversion == "pending" ? q.value(9).toString() : QString{}},
        {"availability", availability}};
    if (!lastSync.isEmpty())
      entry.insert("lastSync", lastSync);
    result.append(entry);
  }
  return result;
}

QJsonValue Control::folderRead(const QString &method,
                               const QJsonObject &params) try {
  if (method == "folders.list" && !params.value("remote").toBool())
    return folderProjection();
#ifndef SYNCD_WITH_ENGINE
  throw std::runtime_error("UNSUPPORTED_CAPABILITY");
#else
  const auto account = params.value("accountId").toString();
  if (throttleRemaining(account) > 0)
    throw std::runtime_error("SERVER_THROTTLED");
  if (reauthenticating(account))
    throw std::runtime_error("QUIESCE_STALLED");
  if (SwitchState(db_).gated(account))
    throw std::runtime_error("QUIESCE_STALLED");
  QSqlQuery q(db_);
  q.prepare("SELECT base_url,uid,login_name,credential_ref FROM accounts WHERE "
            "id=? AND state='ready'");
  q.addBindValue(account);
  execute(q);
  if (!q.next())
    throw std::runtime_error("NOT_FOUND");
  const auto base = SwitchState(db_).binding(account).server;
  const auto uid = q.value(1).toString(), login = q.value(2).toString(),
             credential = q.value(3).toString();
  q.finish();
  if (credential != credentialReference(account))
    throw std::runtime_error("AUTH_REQUIRED");
  if (method == "folders.list") {
    const auto list = readCollections(base, uid, login, credential, "/", true);
    QJsonArray result;
    for (const auto &entry : list)
      if (entry.path != "/")
        result.append(
            QJsonObject{{"path", entry.path}, {"encrypted", entry.encrypted}});
    return result;
  }
  if (!params.value("localPath").isString() ||
      !params.value("remotePath").isString())
    throw std::runtime_error("INVALID_PARAMS");
  const QFileInfo local(params.value("localPath").toString());
  if (!local.isAbsolute())
    throw std::runtime_error("INVALID_PARAMS");
  const auto path =
      QDir::cleanPath(QDir::fromNativeSeparators(local.absoluteFilePath()));
  // A folder that does not exist yet is created empty by folders.add; its
  // parent must exist. Its empty identity binds the token to that absence.
  QString identity;
  if (local.exists()) {
    RootLease lease(path);
    identity = lease.identity();
  } else if (!QFileInfo(QFileInfo(path).absolutePath()).isDir() ||
             QFileInfo(path).absolutePath() == path)
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
  const auto remote = remotePath(params.value("remotePath").toString());
  q.prepare("SELECT account_id,local_path,remote_path FROM folders");
  execute(q);
  while (q.next())
    if (overlaps(path, q.value(1).toString(), Qt::CaseInsensitive) ||
        (account == q.value(0).toString() &&
         overlaps(remote, q.value(2).toString(), Qt::CaseSensitive)))
      throw std::runtime_error("FOLDER_OWNED");
  q.finish();
  const auto roots =
      readCollections(base, uid, login, credential, remote, false);
  if (roots.front().encrypted)
    throw std::runtime_error("UNSUPPORTED_FOLDER_MODE");
  std::erase_if(inspections_, [](const auto &item) {
    return item.second.expiry.hasExpired();
  });
  if (inspections_.size() >= 32)
    throw std::runtime_error("RATE_LIMITED");
  const auto token = QUuid::createUuid().toString(QUuid::WithoutBraces);
  inspections_.emplace(token, Inspection{account, path, remote, identity,
                                         roots.front().identity});
  return QJsonObject{{"inspectToken", token},
                     {"localExists", local.exists()},
                     {"mergeExisting", local.isDir() && !QDir(path).isEmpty()},
                     {"expiresInSeconds", 300}};
#endif
} catch (const std::exception &error) {
  metadataFailed(params.value("accountId").toString(), error);
  throw;
}

void Control::operationFinished(const QString &id, const QString &reason) {
  accountChange([&] {
    QJsonObject receipt{{"operationId", id},
                        {"state", reason.isEmpty() ? "succeeded" : "failed"},
                        {"result", QJsonObject{}}};
    if (!reason.isEmpty())
      receipt.insert("error", failure(reason));
    QSqlQuery q(db_);
    q.prepare("UPDATE operations SET receipt=? WHERE id=?");
    q.addBindValue(QJsonDocument(receipt).toJson(QJsonDocument::Compact));
    q.addBindValue(id);
    execute(q);
  });
}

void Control::attachFolder(const QString &id) {
#ifdef SYNCD_WITH_ENGINE
  QSqlQuery q(db_);
  q.prepare("SELECT "
            "f.account_id,a.base_url,a.login_name,a.uid,a.credential_ref,f."
            "local_path,f.remote_path,f.journal_path,f.local_identity,f.remote_"
            "identity,f.paused,f.mode,f.conversion,f.conversion_reason FROM "
            "folders f JOIN accounts a ON a.id=f.account_id WHERE f.id=? AND "
            "a.state='ready'");
  q.addBindValue(id);
  execute(q);
  if (!q.next())
    throw std::runtime_error("NOT_FOUND");
  if (runtime_->contains(id))
    throw std::logic_error("Folder already has a runtime");
  const auto account = q.value(0).toString();
  auto excludePath =
      QCoreApplication::applicationDirPath() + "/sync-exclude.lst";
#ifdef __APPLE__
  if (!QFileInfo::exists(excludePath)) {
    const auto bundled = QCoreApplication::applicationDirPath() +
                         "/../Resources/sync-exclude.lst";
    if (QFileInfo::exists(bundled))
      excludePath = bundled;
  }
#endif
  EngineAdapter::Binding binding{canonicalServer(q.value(1).toString()),
                                 q.value(2).toString(),
                                 q.value(3).toString(),
                                 q.value(4).toString(),
                                 q.value(5).toString(),
                                 q.value(6).toString(),
                                 q.value(7).toString(),
                                 excludePath,
                                 q.value(8).toString(),
                                 q.value(9).toString()};
  const bool paused = q.value(10).toBool();
  auto mode = q.value(11).toString();
  const auto conversion = q.value(12).toString(),
             storedReason = q.value(13).toString();
  q.finish();
  if (binding.credentialReference != credentialReference(account) ||
      binding.journalPath != directory_ + "/journals/" + id + ".sqlite")
    throw std::runtime_error("INVALID_PARAMS");
  const auto committed = SwitchState(db_).binding(account);
  binding.server = committed.server;
  binding.epoch = quint64(committed.epoch);
  if (!QFileInfo(binding.localPath).isDir())
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
  // Schema 12 conversion state, written as one transaction per step.
  const auto record = [&](const QString &newMode, const QString &state,
                          const QString &reason) {
    accountChange([&] {
      QSqlQuery u(db_);
      u.prepare("UPDATE folders SET mode=?,conversion=?,conversion_reason=? "
                "WHERE id=?");
      u.addBindValue(newMode);
      u.addBindValue(state);
      // A default QString binds as SQL NULL; no reason is ''.
      u.addBindValue(reason.isNull() ? QStringLiteral("") : reason);
      u.addBindValue(id);
      execute(u);
    });
    mode = newMode;
  };
  const auto block = [&] {
    runtime_->block(id, "userPaused", paused);
    runtime_->block(id, "switchInProgress", SwitchState(db_).gated(account));
    runtime_->block(id, "reauthInProgress", reauthenticating(account));
  };
  const auto attach = [&] {
    binding.onDemand = mode == "onDemand";
    runtime_->add(id, account, binding);
    block();
  };
  const OnDemandRoot::Identity identity{account, id, {}};
  bool converting = mode == "onDemand" && conversion == "converting";
  if (mode == "full" && conversion == "pending") {
    const auto reason =
        OnDemandRoot::conversionError(binding.localPath, identity);
    if (!reason.isEmpty()) {
      if (reason != storedReason)
        record("full", "pending", reason);
      attach();
      return;
    }
    // A full-file lease refuses placeholders and an on-demand one admits a
    // mixed tree: the mode turns before the first file does, so a crash from
    // here on restarts as an on-demand conversion.
    record("onDemand", "converting", {});
    converting = true;
  }
  if (!converting) {
    attach();
    return;
  }
  // 'converting': no on-demand cycle ran yet, so every placeholder is
  // hydrated; the pass is idempotent after a crash.
  binding.onDemand = true;
  binding.convertExisting = true;
  try {
    runtime_->add(id, account, binding);
  } catch (const std::exception &error) {
    // Nothing is deleted here: unregister deletes only online-only
    // placeholders, and this folder has none.
    if (!OnDemandRoot::unregister(binding.localPath, identity).isEmpty())
      throw;
    auto reason = attachmentReason(error);
    record("full", "pending",
           reason.isEmpty() ? QStringLiteral("UNSUPPORTED_FOLDER_MODE")
                            : reason);
    binding.convertExisting = false;
    attach();
    return;
  }
  // The pass ran in the adapter's constructor; cycles start only later.
  block();
  record("onDemand", "converted", {});
#else
  Q_UNUSED(id);
#endif
}

void Control::restoreFolders() {
  QSqlQuery cleanup(db_);
  cleanup.prepare("DELETE FROM decisions WHERE boot!=?");
  cleanup.addBindValue(boot_);
  execute(cleanup);
  cleanup.prepare("SELECT id,receipt FROM operations WHERE method IN "
                  "('daemon.shutdown','diagnostics.export')");
  execute(cleanup);
  QStringList interrupted;
  while (cleanup.next())
    if (QJsonDocument::fromJson(cleanup.value(1).toByteArray())
            .object()
            .value("state") == "running")
      interrupted.append(cleanup.value(0).toString());
  cleanup.finish();
  for (const auto &id : interrupted)
    operationFinished(id, "OPERATION_INTERRUPTED");
#ifdef SYNCD_WITH_ENGINE
  runtime_ = std::make_unique<EngineRuntime>();
  for (const auto &[account, until] : accountThrottleUntil_) {
    const auto remaining = throttleRemaining(account);
    if (remaining > 0)
      runtime_->throttleAccount(account, until < 0 ? -1 : remaining);
  }
  runtime_->pause(paused_);
  runtime_->stopped = [this] {
    if (storageFailed_) {
      shutdown_ = true;
      return;
    }
    if (!shutdownOperation_.isEmpty()) {
      operationFinished(shutdownOperation_);
      shutdownReady_ = true;
      // Let the connected caller observe terminal completion; an absent caller
      // cannot prevent exit.
      QTimer::singleShot(5000, &networkTasks_, [this] { shutdown_ = true; });
    }
  };
  // Admission is already visible through runtime_->running(). Recovery resets
  // every previously healthy folder to offline before attaching its root.
  runtime_->started = [this](const QString &) { publishProgress(); };
  runtime_->progressed = [this] { publishProgress(); };
  runtime_->cycle = [this](const QString &id,
                           const EngineAdapter::Result &result) {
    cycleFinished(id, result);
  };
  runtime_->serverThrottled = [this](const QString &account, qint64 delayMs) {
    throttleAccount(account, delayMs);
  };
  // A cycle the previous process stopped at shutdown ended CANCELLED; that is
  // not a fault of the folder, and its next cycle rediscovers (B14).
  QSqlQuery q(db_);
  q.prepare("UPDATE folders SET status='offline',reason='' WHERE "
            "status='syncing' OR status='upToDate' OR "
            "(status='error' AND reason='CANCELLED')");
  execute(q);
  QTimer::singleShot(0, &networkTasks_, [this] {
    try {
      QSqlQuery q(db_);
      q.prepare("SELECT id FROM folders");
      execute(q);
      QStringList ids;
      while (q.next())
        ids.append(q.value(0).toString());
      q.finish();
      for (const auto &id : ids) {
        if (runtime_->contains(id))
          continue;
        try {
          attachFolder(id);
        } catch (const std::exception &error) {
          const auto reason = attachmentReason(error);
          if (reason.isEmpty())
            throw;
          accountChange([&] {
            q.prepare("UPDATE folders SET status='error',reason=? WHERE id=?");
            q.addBindValue(reason);
            q.addBindValue(id);
            execute(q);
          });
        }
      }
      recoverSwitches();
      resumeReauthentication();
      reconcileNavigation();
      selfCheck();
    } catch (...) {
      qCritical("SyncD stopped because folder restoration could not complete");
      stopForStorageFailure();
    }
  });
#endif
}

#ifdef SYNCD_WITH_ENGINE
void Control::cycleFinished(const QString &id,
                            const EngineAdapter::Result &result) {
  try {
    QSqlQuery binding(db_);
    binding.prepare(
        "SELECT COALESCE(b.epoch,0),COALESCE(s.phase,''),f.account_id,"
        "f.status,f.reason,f.last_sync FROM "
        "folders f LEFT "
        "JOIN endpoint_bindings b ON b.account_id=f.account_id LEFT JOIN "
        "switch_intents s ON s.account_id=f.account_id WHERE f.id=?");
    binding.addBindValue(id);
    execute(binding);
    if (!binding.next()) {
      if (binding.lastError().isValid())
        throw std::runtime_error("INTERNAL_ERROR");
      return;
    }
    if (binding.value(0).toULongLong() != result.epoch ||
        binding.value(1).toString() == "blocked")
      return;
    const auto account = binding.value(2).toString();
    const bool stable = binding.value(1).toString().isEmpty() &&
                        binding.value(3) == "upToDate" &&
                        binding.value(4).toString().isEmpty() &&
                        !binding.value(5).toString().isEmpty();
    binding.finish();
    QSqlQuery renewal(db_);
    renewal.prepare("SELECT phase FROM reauthentication WHERE account_id=?");
    renewal.addBindValue(account);
    execute(renewal);
    if (renewal.next() &&
        (renewal.value(0) == "waiting" || renewal.value(0) == "prepared" ||
         renewal.value(0) == "discarding"))
      return;
    renewal.finish();

    // An omitted list carries no evidence. An explicit [] closes all notices.
    // Match by copy, including dismissed notices, as in the unique index.
    QMap<QString, QString> added;
    QStringList gone;
    if (!result.conflicts.isEmpty()) {
      for (const auto entry :
           QJsonDocument::fromJson(result.conflicts).array()) {
        const auto pair = entry.toArray();
        added.insert(pair.at(0).toString(), pair.at(1).toString());
      }
      QSqlQuery existing(db_);
      existing.prepare("SELECT copy FROM conflicts WHERE folder_id=?");
      existing.addBindValue(id);
      execute(existing);
      while (existing.next()) {
        const auto copy = existing.value(0).toString();
        if (!added.remove(copy))
          gone.append(copy);
      }
      if (existing.lastError().isValid())
        throw std::runtime_error("INTERNAL_ERROR");
    }
    const auto checked =
        QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs);
    if (stable && result.success && result.reason.isEmpty() &&
        !result.restarted && !result.journalChanged &&
        result.proposalDigest.isEmpty() && !result.uploaded &&
        !result.downloaded && !result.deletedRemote && !result.deletedLocal &&
        !result.renamedRemote && !result.renamedLocal && added.isEmpty() &&
        gone.isEmpty()) {
      idleChecks_.insert(id, checked);
      publishProgress();
      endpointResult(account, true, result.reason, result.epoch,
                     result.networkGeneration);
      return;
    }
    const auto lastSync = result.success ? checked : idleChecks_.value(id);
    accountChange([&] {
      QSqlQuery q(db_);
      q.prepare("UPDATE folders SET status=?,reason=?,last_sync=COALESCE(?,"
                "last_sync) WHERE id=?");
      // A restarted cycle is no error: its follow-up is already queued.
      q.addBindValue(result.success     ? "upToDate"
                     : result.restarted ? "syncing"
                     : result.reason == "DELETION_CONFIRMATION_REQUIRED"
                         ? "needsReview"
                         : "error");
      // A default QString binds as SQL NULL; successful cycles have no
      // reason.
      q.addBindValue(result.reason.isNull() ? QStringLiteral("")
                                            : result.reason);
      q.addBindValue(lastSync);
      q.addBindValue(id);
      execute(q);
      idleChecks_.remove(id);
      recordActivity(account, id, "uploaded", result.uploaded);
      recordActivity(account, id, "downloaded", result.downloaded);
      recordActivity(account, id, "deletedRemote", result.deletedRemote);
      recordActivity(account, id, "deletedLocal", result.deletedLocal);
      recordActivity(account, id, "renamedRemote", result.renamedRemote);
      recordActivity(account, id, "renamedLocal", result.renamedLocal);
      if (!result.proposalDigest.isEmpty()) {
        q.prepare("INSERT OR REPLACE INTO "
                  "decisions(id,folder_id,digest,boot,expires,local_count,"
                  "remote_count,baseline,groups) VALUES(?,?,?,?,?,?,?,?,?)");
        q.addBindValue(QUuid::createUuid().toString(QUuid::WithoutBraces));
        q.addBindValue(id);
        q.addBindValue(result.proposalDigest);
        q.addBindValue(boot_);
        q.addBindValue(QDateTime::currentDateTimeUtc().addSecs(600).toString(
            Qt::ISODateWithMs));
        q.addBindValue(qint64(result.localDeletes));
        q.addBindValue(qint64(result.remoteDeletes));
        q.addBindValue(qint64(result.baseline));
        q.addBindValue(result.groups.isEmpty()
                           ? QStringLiteral("[]")
                           : QString::fromUtf8(result.groups));
        execute(q);
      }
      for (auto it = added.cbegin(); it != added.cend(); ++it) {
        q.prepare("INSERT INTO conflicts(id,folder_id,file,copy) "
                  "VALUES(?,?,?,?)");
        q.addBindValue(QUuid::createUuid().toString(QUuid::WithoutBraces));
        q.addBindValue(id);
        q.addBindValue(it.value());
        q.addBindValue(it.key());
        execute(q);
      }
      for (const auto &copy : gone) {
        q.prepare("DELETE FROM conflicts WHERE folder_id=? AND copy=?");
        q.addBindValue(id);
        q.addBindValue(copy);
        execute(q);
      }
      // A cycle that reached the server at the new epoch and was refused only
      // by its full quota reconciled the root: the address and credential
      // work, and waiting for free space must not hold the switch open.
      if (result.success || result.reason == "REMOTE_QUOTA_EXCEEDED") {
        q.prepare("SELECT operation_id FROM switch_intents WHERE account_id=? "
                  "AND target_epoch=? AND phase='reconciling'");
        q.addBindValue(account);
        q.addBindValue(qint64(result.epoch));
        execute(q);
        const auto operation = q.next() ? q.value(0).toString() : QString{};
        q.finish();
        SwitchState store(db_);
        if (!operation.isEmpty() &&
            store.reconciled(account, qint64(result.epoch), id) &&
            !store.gated(account)) {
          completePolicy(operation);
          const QJsonObject receipt{{"operationId", operation},
                                    {"state", "succeeded"},
                                    {"result", QJsonObject{}}};
          q.prepare("UPDATE operations SET receipt=? WHERE id=?");
          q.addBindValue(QJsonDocument(receipt).toJson(QJsonDocument::Compact));
          q.addBindValue(operation);
          execute(q);
        }
      }
    });
    endpointResult(account, result.success, result.reason, result.epoch,
                   result.networkGeneration);
  } catch (...) {
    // Completion is delivered only after the engine and journal writer are
    // gone. A failed Control transaction must not masquerade as a live stalled
    // sync.
    qCritical("SyncD stopped because cycle completion could not be persisted");
    stopForStorageFailure();
  }
}
#endif

QJsonArray Control::decisionProjection() const {
  QJsonArray result;
  QSqlQuery q(db_);
  q.prepare("SELECT "
            "d.id,f.account_id,d.folder_id,d.digest,d.local_count,d.remote_"
            "count,d.expires,d.groups FROM decisions d JOIN folders f ON "
            "f.id=d.folder_id ORDER BY d.id");
  execute(q);
  while (q.next())
    result.append(QJsonObject{
        {"id", q.value(0).toString()},
        {"kind", "bulkDeletions"},
        {"accountId", q.value(1).toString()},
        {"folderId", q.value(2).toString()},
        {"digest", q.value(3).toString()},
        {"count", q.value(4).toLongLong() + q.value(5).toLongLong()},
        {"localDeletes", q.value(4).toLongLong()},
        {"remoteDeletes", q.value(5).toLongLong()},
        {"expires", q.value(6).toString()},
        {"groups", QJsonDocument::fromJson(q.value(7).toByteArray()).array()}});
  q.finish();
  // Protocol 1.9: a conflict copy upstream kept, until the user closes it.
  q.prepare("SELECT c.id,f.account_id,c.folder_id,c.file,c.copy FROM "
            "conflicts c JOIN folders f ON f.id=c.folder_id WHERE "
            "c.dismissed=0 ORDER BY c.id");
  execute(q);
  while (q.next())
    result.append(QJsonObject{{"id", q.value(0).toString()},
                              {"kind", "conflict"},
                              {"accountId", q.value(1).toString()},
                              {"folderId", q.value(2).toString()},
                              {"file", q.value(3).toString()},
                              {"copy", q.value(4).toString()}});
  return result;
}

QJsonObject Control::decisionMutation(const QJsonObject &params,
                                      const QByteArray &digest) {
#ifndef SYNCD_WITH_ENGINE
  Q_UNUSED(params);
  Q_UNUSED(digest);
  throw std::runtime_error("UNSUPPORTED_CAPABILITY");
#else
  for (auto it = params.begin(); it != params.end(); ++it)
    if (it.key() != "operationKey" && it.key() != "expectedRevision" &&
        it.key() != "decisionId" && it.key() != "proposalDigest" &&
        it.key() != "action")
      throw std::runtime_error("INVALID_PARAMS");
  const auto id = params.value("decisionId").toString(),
             action = params.value("action").toString();
  const auto operation = QUuid::createUuid().toString(QUuid::WithoutBraces);
  const QJsonObject receipt{{"operationId", operation},
                            {"state", "succeeded"},
                            {"result", QJsonObject{}}};
  const auto record = [&](const std::function<void(QSqlQuery &)> &change) {
    accountChange([&] {
      QSqlQuery q(db_);
      change(q);
      q.prepare("INSERT INTO operations(key,id,digest,receipt,method) "
                "VALUES(?,?,?,?,'decisions.resolve')");
      q.addBindValue(params.value("operationKey").toString());
      q.addBindValue(operation);
      q.addBindValue(digest);
      q.addBindValue(QJsonDocument(receipt).toJson(QJsonDocument::Compact));
      execute(q);
    });
  };
  QSqlQuery q(db_);
  // Protocol 1.9: a conflict notice is closed once; both copies stay.
  q.prepare("SELECT 1 FROM conflicts WHERE id=? AND dismissed=0");
  q.addBindValue(id);
  execute(q);
  if (q.next()) {
    q.finish();
    if (action != "resolved")
      throw std::runtime_error("INVALID_PARAMS");
    record([&](QSqlQuery &u) {
      u.prepare("UPDATE conflicts SET dismissed=1 WHERE id=?");
      u.addBindValue(id);
      execute(u);
    });
    return receipt;
  }
  q.finish();
  if (action != "approveDeletion" && action != "later")
    throw std::runtime_error("INVALID_PARAMS");
  q.prepare("SELECT folder_id,digest,boot,expires FROM decisions WHERE id=?");
  q.addBindValue(id);
  execute(q);
  if (!q.next())
    throw std::runtime_error("NOT_FOUND");
  const auto folder = q.value(0).toString(), proposal = q.value(1).toString();
  const auto remaining = QDateTime::currentDateTimeUtc().msecsTo(
      QDateTime::fromString(q.value(3).toString(), Qt::ISODateWithMs));
  if (q.value(2).toString() != boot_ || remaining <= 0 ||
      params.value("proposalDigest").toString() != proposal)
    throw std::runtime_error("REVISION_CONFLICT");
  q.finish();
  if (!runtime_->contains(folder))
    throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
  record([&](QSqlQuery &u) {
    if (action != "later") {
      u.prepare("DELETE FROM decisions WHERE id=?");
      u.addBindValue(id);
      execute(u);
    }
  });
  if (action == "approveDeletion")
    runtime_->authorize(folder, proposal, remaining);
  return receipt;
#endif
}

QJsonObject Control::folderMutation(const QString &method,
                                    const QJsonObject &params,
                                    const QByteArray &digest) {
#ifndef SYNCD_WITH_ENGINE
  Q_UNUSED(method);
  Q_UNUSED(params);
  Q_UNUSED(digest);
  throw std::runtime_error("UNSUPPORTED_CAPABILITY");
#else
  if (params.value("expectedRevision").toString() != QString::number(revision_))
    throw std::runtime_error("REVISION_CONFLICT");
  const auto field = method == "folders.add" ? "inspectToken" : "folderId";
  const bool availability = method == "folders.setAvailability";
  for (auto it = params.begin(); it != params.end(); ++it)
    if (it.key() != "operationKey" && it.key() != "expectedRevision" &&
        it.key() != field && !(method == "folders.add" && it.key() == "mode") &&
        !(availability && it.key() == "availability"))
      throw std::runtime_error("INVALID_PARAMS");
  // Protocol 1.12: how an on-demand folder keeps its files, or "onDemand" to
  // convert a full-file folder in place.
  const auto wanted = params.value("availability").toString();
  if (availability && wanted != "alwaysLocal" && wanted != "onDemand" &&
      wanted != "onlineOnly")
    throw std::runtime_error("INVALID_PARAMS");
  bool convert = false;
  // The file mode is chosen once, at add; on-demand needs the CFAPI plugin.
  const auto mode = params.value("mode").toString("full");
  if ((params.contains("mode") && !params.value("mode").isString()) ||
      (mode != "full" && mode != "onDemand"))
    throw std::runtime_error("INVALID_PARAMS");
  if (mode == "onDemand" && !OnDemandRoot::available())
    throw std::runtime_error("UNSUPPORTED_CAPABILITY");
  const auto operation = QUuid::createUuid().toString(QUuid::WithoutBraces);
  QString id = params.value("folderId").toString();
  Inspection inspection;
  if (method == "folders.add") {
    const auto it = inspections_.find(params.value("inspectToken").toString());
    if (it == inspections_.end() || it->second.expiry.hasExpired())
      throw std::runtime_error("REVISION_CONFLICT");
    inspection = it->second;
    if (reauthenticating(inspection.account))
      throw std::runtime_error("QUIESCE_STALLED");
    if (SwitchState(db_).gated(inspection.account))
      throw std::runtime_error("QUIESCE_STALLED");
    const auto rechecked =
        folderRead("folders.inspect", {{"accountId", inspection.account},
                                       {"localPath", inspection.local},
                                       {"remotePath", inspection.remote}})
            .toObject();
    const auto fresh =
        inspections_.at(rechecked.value("inspectToken").toString());
    inspections_.erase(rechecked.value("inspectToken").toString());
    if (fresh.localIdentity != inspection.localIdentity ||
        fresh.remoteIdentity != inspection.remoteIdentity)
      throw std::runtime_error("FOLDER_ROOT_CHANGED");
    if (inspection.localIdentity.isEmpty() && !QDir().mkdir(inspection.local))
      throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
    {
      RootLease lease(inspection.local);
      inspection.localIdentity = lease.identity();
    }
    if (!QDir().mkpath(directory_ + "/journals"))
      throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
    id = QUuid::createUuid().toString(QUuid::WithoutBraces);
  } else {
    QSqlQuery q(db_);
    q.prepare("SELECT paused,account_id FROM folders WHERE id=?");
    q.addBindValue(id);
    execute(q);
    if (!q.next())
      throw std::runtime_error("NOT_FOUND");
    if (method == "folders.remove" &&
        (SwitchState(db_).gated(q.value(1).toString()) ||
         reauthenticating(q.value(1).toString())))
      throw std::runtime_error("QUIESCE_STALLED");
    if (method == "folders.syncNow" && (paused_ || q.value(0).toBool()))
      throw std::runtime_error("PAUSED");
    if (method == "folders.syncNow" &&
        throttleRemaining(q.value(1).toString()) > 0)
      throw std::runtime_error("SERVER_THROTTLED");
    if (method == "folders.remove" &&
        (runtime_->running(id) ||
         (runtime_->contains(id) && !runtime_->quiescent(id))))
      throw std::runtime_error("QUIESCE_STALLED");
    const auto account = q.value(1).toString();
    q.finish();
    if (availability) {
      q.prepare("SELECT mode FROM folders WHERE id=?");
      q.addBindValue(id);
      execute(q);
      q.next();
      convert = q.value(0).toString() == "full";
      q.finish();
      if (convert) {
        // The schema 12 conversion at a fresh attach, asked for now: the
        // folder must be idle, as for a removal, and Cloud Files present.
        if (wanted != "onDemand")
          throw std::runtime_error("INVALID_PARAMS");
        if (!OnDemandRoot::available())
          throw std::runtime_error("UNSUPPORTED_CAPABILITY");
        if (SwitchState(db_).gated(account) || reauthenticating(account) ||
            runtime_->running(id) ||
            (runtime_->contains(id) && !runtime_->quiescent(id)))
          throw std::runtime_error("QUIESCE_STALLED");
      } else if (!runtime_->setAvailability(id, wanted))
        throw std::runtime_error("LOCAL_ROOT_UNAVAILABLE");
    }
    if (method == "folders.remove") {
      // An on-demand root is released before its row goes: online-only
      // placeholders cannot outlive their provider (on-demand.md).
      q.prepare("SELECT mode,local_path,account_id FROM folders WHERE id=?");
      q.addBindValue(id);
      execute(q);
      if (q.next() && q.value(0).toString() == "onDemand") {
        const auto local = q.value(1).toString();
        const OnDemandRoot::Identity identity{q.value(2).toString(), id, {}};
        q.finish();
        runtime_->remove(id);
        const auto reason = OnDemandRoot::unregister(local, identity);
        if (!reason.isEmpty()) {
          attachFolder(id);
          throw std::runtime_error(reason.toStdString());
        }
      }
    }
  }
  const QJsonObject receipt{{"operationId", operation},
                            {"state", "succeeded"},
                            {"result", QJsonObject{{"folderId", id}}}};
  accountChange([&] {
    QSqlQuery q(db_);
    if (method == "folders.add") {
      q.prepare("INSERT INTO "
                "folders(id,account_id,local_path,remote_path,local_identity,"
                "remote_identity,journal_path,mode) VALUES(?,?,?,?,?,?,?,?)");
      q.addBindValue(id);
      q.addBindValue(inspection.account);
      q.addBindValue(inspection.local);
      q.addBindValue(inspection.remote);
      q.addBindValue(inspection.localIdentity);
      q.addBindValue(inspection.remoteIdentity);
      q.addBindValue(directory_ + "/journals/" + id + ".sqlite");
      q.addBindValue(mode);
      execute(q);
      q.prepare("UPDATE endpoints SET state='approved' WHERE account_id=? AND "
                "state='verified'");
      q.addBindValue(inspection.account);
      execute(q);
    } else if (method == "folders.remove") {
      q.prepare("UPDATE endpoints SET state='approved' WHERE state='verified' "
                "AND account_id=(SELECT account_id FROM folders WHERE id=?)");
      q.addBindValue(id);
      execute(q);
      q.prepare("DELETE FROM folders WHERE id=?");
      q.addBindValue(id);
      execute(q);
    } else if (method == "folders.pause" || method == "folders.resume") {
      q.prepare("UPDATE folders SET paused=? WHERE id=?");
      q.addBindValue(method == "folders.pause");
      q.addBindValue(id);
      execute(q);
    } else if (convert) {
      q.prepare("UPDATE folders SET conversion='pending',conversion_reason='' "
                "WHERE id=?");
      q.addBindValue(id);
      execute(q);
    }
    q.prepare("INSERT INTO operations(key,id,digest,receipt,method) "
              "VALUES(?,?,?,?,?)");
    q.addBindValue(params.value("operationKey").toString());
    q.addBindValue(operation);
    q.addBindValue(digest);
    q.addBindValue(QJsonDocument(receipt).toJson(QJsonDocument::Compact));
    q.addBindValue(method);
    execute(q);
  });
  if (method == "folders.add") {
    inspections_.erase(params.value("inspectToken").toString());
    try {
      try {
        attachFolder(id);
      } catch (const std::exception &error) {
        const auto reason = attachmentReason(error);
        if (reason.isEmpty())
          throw;
        accountChange([&] {
          QSqlQuery q(db_);
          q.prepare("UPDATE folders SET status='error',reason=? WHERE id=?");
          q.addBindValue(reason);
          q.addBindValue(id);
          execute(q);
        });
      }
    } catch (...) {
      stopForStorageFailure();
      throw;
    }
  } else if (method == "folders.remove") {
    idleChecks_.remove(id);
    runtime_->remove(id);
  } else if (availability) {
    // A conversion runs as at a start: the idle runtime goes and the folder
    // attaches again, converting or saying why not (conversionReason). One
    // that cannot be released now converts at the next start.
    if (convert && (!runtime_->contains(id) || runtime_->remove(id))) {
      try {
        attachFolder(id);
      } catch (const std::exception &error) {
        const auto reason = attachmentReason(error);
        if (reason.isEmpty()) {
          stopForStorageFailure();
          throw;
        }
        accountChange([&] {
          QSqlQuery q(db_);
          q.prepare("UPDATE folders SET status='error',reason=? WHERE id=?");
          q.addBindValue(reason);
          q.addBindValue(id);
          execute(q);
        });
      }
    }
    // The next cycle's full local discovery applies the new pin.
    if (runtime_->contains(id))
      runtime_->wake(id, Scheduler::Reason::User);
  } else {
    if (!runtime_->contains(id))
      attachFolder(id);
    if (method == "folders.syncNow") {
      runtime_->wake(id, Scheduler::Reason::User);
      publishProgress();
    } else
      runtime_->block(id, "userPaused", method == "folders.pause");
  }
  if (method == "folders.add" || method == "folders.remove" || availability)
    reconcileNavigation();
  return receipt;
#endif
}

bool Control::reconcileNavigation(bool force) {
#ifdef SYNCD_WITH_ENGINE
  if (force)
    navigationManaged_ = true;
  if (storageFailed_ || shutdown_ || !db_.isOpen() || !navigationManaged_ ||
      (!stateAvailable_ && !force))
    return false;
  try {
    QSqlQuery q(db_);
    q.prepare("SELECT 1 FROM accounts WHERE state='removing' LIMIT 1");
    execute(q);
    const bool removing = q.next();
    q.finish();
    q.prepare("SELECT f.account_id,f.id,f.local_path,f.remote_path,f.mode FROM "
              "folders f JOIN accounts a ON a.id=f.account_id WHERE "
              "a.state='ready' ORDER BY f.id");
    execute(q);
    QList<OnDemandRoot::NavigationFolder> folders;
    while (q.next()) {
      const auto localPath = q.value(2).toString();
      folders.append({q.value(0).toString(), q.value(1).toString(),
                      QStringLiteral("Nextcloud MyGo - ") +
                          QFileInfo(QDir::cleanPath(localPath)).fileName(),
                      localPath, q.value(3).toString(),
                      q.value(4).toString() == "onDemand"});
    }
    q.finish();
    // Wait until in-flight account removal finishes unregistering its roots
    // before pruning zero-account navigation entries.
    if (removing && folders.isEmpty())
      return false;
    return OnDemandRoot::reconcileNavigation(profileKey_, directory_, folders);
  } catch (...) {
    return false;
  }
#else
  Q_UNUSED(force);
  return false;
#endif
}

void Control::releaseAccount(const QString &account, const QString &operation,
                             QDeadlineTimer deadline) {
  try {
    if (storageFailed_ || shutdown_ || !shutdownOperation_.isEmpty())
      return; // A restarted daemon finishes a 'removing' account in recovery.
    QSqlQuery q(db_);
    q.prepare("SELECT 1 FROM accounts WHERE id=? AND state='removing' AND "
              "operation_id=?");
    q.addBindValue(account);
    q.addBindValue(operation);
    execute(q);
    if (!q.next())
      return;
    q.finish();
    // A sign-in or renewal of this account ends first; a flow retiring a
    // password it acquired keeps running until that DELETE is answered.
    // An address check in flight finishes first (it is bounded by its
    // transfer timeout); restart recovery fails an interrupted one.
    bool busy = endpointChecks_.contains(account);
    q.prepare("SELECT 1 FROM endpoints WHERE account_id=? AND state IN "
              "('probing','verifying')");
    q.addBindValue(account);
    execute(q);
    busy = q.next() || busy;
    q.finish();
    for (const auto &[id, flow] : logins_) {
      if (flow->accountId != account)
        continue;
      const auto status = flow->status();
      if (status == "starting" || status == "waiting" ||
          status == "verifying") {
        flow->cancel();
        busy = true;
      } else if (status == "discarding")
        busy = true;
    }
#ifdef SYNCD_WITH_ENGINE
    // Admission closes for good; a running cycle or hydration is asked to
    // stop and is waited for. Nothing is removed while an engine runs.
    runtime_->blockAccount(account, "accountRemoving", true);
    busy = !runtime_->quiesceAccount(account, true) || busy;
#endif
    if (busy) {
      QTimer::singleShot(50, &networkTasks_,
                         [this, account, operation, deadline] {
                           releaseAccount(account, operation, deadline);
                         });
      return;
    }
    q.prepare("SELECT id,mode,local_path FROM folders WHERE account_id=?");
    q.addBindValue(account);
    execute(q);
    QList<std::array<QString, 3>> folders;
    while (q.next())
      folders.append({q.value(0).toString(), q.value(1).toString(),
                      q.value(2).toString()});
    q.finish();
#ifdef SYNCD_WITH_ENGINE
    for (const auto &folder : folders)
      runtime_->remove(folder[0]);
    // Online-only placeholders must not outlive their provider: every
    // on-demand registration ends before its mapping goes (on-demand.md).
    for (const auto &folder : folders) {
      if (folder[1] != "onDemand")
        continue;
      const auto reason = OnDemandRoot::unregister(
          folder[2], OnDemandRoot::Identity{account, folder[0], {}});
      // A root that no longer exists holds no placeholder to orphan.
      if (reason.isEmpty() || !QFileInfo::exists(folder[2]))
        continue;
      if (!deadline.hasExpired()) {
        QTimer::singleShot(1000, &networkTasks_,
                           [this, account, operation, deadline] {
                             releaseAccount(account, operation, deadline);
                           });
        return;
      }
      // The registration could not end: the account stays, its engines are
      // attached again and the removal fails with the reason.
      accountChange([&] {
        QSqlQuery u(db_);
        u.prepare("UPDATE accounts SET state='ready' WHERE id=?");
        u.addBindValue(account);
        execute(u);
        u.prepare("UPDATE operations SET receipt=? WHERE id=?");
        u.addBindValue(QJsonDocument(QJsonObject{{"operationId", operation},
                                                 {"state", "failed"},
                                                 {"error", failure(reason)}})
                           .toJson(QJsonDocument::Compact));
        u.addBindValue(operation);
        execute(u);
      });
      for (const auto &other : folders) {
        try {
          if (!runtime_->contains(other[0]))
            attachFolder(other[0]);
        } catch (const std::exception &error) {
          if (attachmentReason(error).isEmpty())
            throw;
        }
      }
      return;
    }
#endif
    // Reserved renewal slots go with the account; files and journals stay.
    q.prepare("SELECT session_id FROM reauthentication WHERE account_id=? AND "
              "phase IN ('waiting','prepared','installed','discarding')");
    q.addBindValue(account);
    execute(q);
    const auto session = q.next() ? q.value(0).toString() : QString{};
    q.finish();
    if (!session.isEmpty()) {
      try {
        removeCredential(reauthReference(account, session));
        removeCredential(reauthReference(account, session, true));
      } catch (...) {
        // The vault refused: the account stays 'removing' and a restart
        // retries it, as for the account's own slot (finishRemoval).
        accountChange([&] {
          QSqlQuery u(db_);
          u.prepare("UPDATE operations SET receipt=? WHERE id=?");
          u.addBindValue(
              QJsonDocument(
                  QJsonObject{{"operationId", operation},
                              {"state", "failed"},
                              {"error", failure("CREDENTIALS_LOCKED")}})
                  .toJson(QJsonDocument::Compact));
          u.addBindValue(operation);
          execute(u);
        });
        return;
      }
    }
    accountChange([&] {
      QSqlQuery u(db_);
      // A switch that cannot finish (a missing root, a refused target) ends
      // with the account: its receipt fails, nothing is replayed.
      u.prepare("SELECT o.id,o.receipt FROM switch_intents s JOIN operations "
                "o ON o.id=s.operation_id WHERE s.account_id=?");
      u.addBindValue(account);
      execute(u);
      if (u.next() && QJsonDocument::fromJson(u.value(1).toByteArray())
                              .object()
                              .value("state") == "running") {
        const auto id = u.value(0).toString();
        u.finish();
        u.prepare("UPDATE operations SET receipt=? WHERE id=?");
        u.addBindValue(
            QJsonDocument(QJsonObject{{"operationId", id},
                                      {"state", "failed"},
                                      {"error", failure("CANCELLED")}})
                .toJson(QJsonDocument::Compact));
        u.addBindValue(id);
        execute(u);
      }
      u.finish();
      for (const auto &table :
           {"switch_intents", "switch_context", "pending_policies"}) {
        u.prepare(QStringLiteral("DELETE FROM %1 WHERE account_id=?")
                      .arg(QLatin1String(table)));
        u.addBindValue(account);
        execute(u);
      }
      u.prepare("UPDATE reauthentication SET phase='failed',reason='CANCELLED' "
                "WHERE account_id=? AND phase IN "
                "('waiting','prepared','installed','discarding')");
      u.addBindValue(account);
      execute(u);
      u.prepare("DELETE FROM folders WHERE account_id=?");
      u.addBindValue(account);
      execute(u);
    });
#ifdef SYNCD_WITH_ENGINE
    for (const auto &folder : folders)
      idleChecks_.remove(folder[0]);
#endif
    std::erase_if(inspections_, [&](const auto &item) {
      return item.second.account == account;
    });
    if (network_)
      network_->accounts.erase(account);
    removeAccount(account, operation);
  } catch (...) {
    stopForStorageFailure();
  }
}
