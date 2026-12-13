#!/usr/bin/env bash
# Runs the fast verification tier on macOS ARM64: Go formatting/vet/tests (default and CGO_ENABLED=0)
# including real Go-to-C++ Unix socket tests against SyncD, MyGo vet/i18n, docs check, and SyncD CTest.
# Inputs: [--syncd-build <dir>] (default build/syncd-macos-arm64).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SYNCD_BUILD="$ROOT/build/syncd-macos-arm64"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --syncd-build) SYNCD_BUILD="${2:?missing value for --syncd-build}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

SYNCD_EXE="$SYNCD_BUILD/nextcloud-mygo-syncd"
if [[ ! -x "$SYNCD_EXE" ]]; then
  echo "$SYNCD_EXE not found; run tools/build-syncd-macos.sh first" >&2
  exit 1
fi

START="$(python3 -c 'import time; print(time.time())')"
cd "$ROOT"

BAD="$(gofmt -l cmd internal tools)"
if [[ -n "$BAD" ]]; then
  echo "$BAD" >&2
  echo "gofmt reported unformatted files" >&2
  exit 1
fi

go vet ./...
SYNCD_TEST_EXE="$SYNCD_EXE" go test -count=1 ./...
CGO_ENABLED=0 SYNCD_TEST_EXE="$SYNCD_EXE" go test -count=1 ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs

ENV_JSON="$ROOT/.dev/deps/env-macos-arm64.json"
if [[ -f "$ENV_JSON" ]]; then
  QT_PREFIX="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["QtPrefix"])' "$ENV_JSON")"
  QT_PLUGIN_PATH="$QT_PREFIX/plugins" ctest --test-dir "$SYNCD_BUILD" --output-on-failure --no-tests=error
else
  ctest --test-dir "$SYNCD_BUILD" --output-on-failure --no-tests=error
fi

python3 - "$START" <<'PY'
import sys, time
print(f"[fast tier macos-arm64] passed in {time.time() - float(sys.argv[1]):.1f}s")
PY
