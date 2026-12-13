// SPDX-License-Identifier: GPL-3.0-only
#pragma once
#include "control.h"
#include <memory>

/// PipeServer serves local, user-authenticated IPC connections on the Qt
/// control thread (Named Pipe on Windows, Unix domain socket on macOS).
/// Notes: bounded buffers and deadlines prevent a stalled peer from blocking
/// sync control.
class PipeServer {
public:
  /// PipeServer reserves the exclusive profile endpoint and starts accepting
  /// UI connections.
  PipeServer(Control &control, const QString &profile);
  /// ~PipeServer cancels pending I/O and releases transport resources before
  /// returning.
  ~PipeServer();

private:
  struct Impl;
  std::unique_ptr<Impl> impl_;
};
