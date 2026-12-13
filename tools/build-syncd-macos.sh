#!/usr/bin/env bash
# Builds and tests SyncD on macOS ARM64 without installation or system registration.
# Inputs: [--arch arm64] [--env <env-macos-arm64.json>] [--upstream <dir>] [--build <dir>]
#   [--test-version <X.Y.Z>] [--no-tests].
# Side effects: writes the build tree and runs disposable SyncD contract tests unless --no-tests.
set -euo pipefail

ARCH="arm64"
ENV_JSON=""
UPSTREAM_BUILD=""
BUILD_DIR=""
TEST_VERSION=""
RUN_TESTS=1
while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch) ARCH="${2:?missing value for --arch}"; shift 2 ;;
    --env) ENV_JSON="${2:?missing value for --env}"; shift 2 ;;
    --upstream) UPSTREAM_BUILD="${2:?missing value for --upstream}"; shift 2 ;;
    --build) BUILD_DIR="${2:?missing value for --build}"; shift 2 ;;
    --test-version) TEST_VERSION="${2:?missing value for --test-version}"; shift 2 ;;
    --no-tests) RUN_TESTS=0; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

ARCH="$(printf '%s' "$ARCH" | tr '[:upper:]' '[:lower:]')"
if [[ "$ARCH" != "arm64" ]]; then
  echo "unsupported macOS architecture: $ARCH" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "$ENV_JSON" ]]; then
  ENV_JSON="$ROOT/.dev/deps/env-macos-$ARCH.json"
fi
if [[ -z "$BUILD_DIR" ]]; then
  BUILD_DIR="$ROOT/build/syncd-macos-$ARCH"
fi

eval "$(python3 - "$ENV_JSON" <<'PY'
import json, shlex, sys
env = json.load(open(sys.argv[1], encoding="utf-8"))
prefixes = [env["QtPrefix"]] + env["DependencyPrefix"]
print(f"QT_PREFIX={shlex.quote(env['QtPrefix'])}")
print(f"QT_HOST_PREFIX={shlex.quote(env['QtHostPrefix'])}")
print(f"CMAKE_PREFIXES={shlex.quote(';'.join(prefixes))}")
PY
)"

MIN_OS="$(python3 - "$QT_PREFIX/lib/QtCore.framework/Versions/A/QtCore" <<'PY'
import re, subprocess, sys
out = subprocess.check_output(["otool", "-l", sys.argv[1]], text=True)
m = re.search(r"minos\s+([0-9]+\.[0-9]+)", out)
print(m.group(1) if m else "14.0")
PY
)"

TESTING_OPT="ON"
if [[ "$RUN_TESTS" -eq 0 ]]; then
  TESTING_OPT="OFF"
fi

ARGS=(
  -S "$ROOT/backend"
  -B "$BUILD_DIR"
  -G Ninja
  -DCMAKE_BUILD_TYPE=Release
  -DCMAKE_OSX_ARCHITECTURES="$ARCH"
  -DCMAKE_OSX_DEPLOYMENT_TARGET="$MIN_OS"
  -DCMAKE_PREFIX_PATH="$CMAKE_PREFIXES"
  -DCMAKE_IGNORE_PREFIX_PATH="/opt/homebrew;/usr/local"
  -DQT_HOST_PATH="$QT_HOST_PREFIX"
  -DBUILD_TESTING="$TESTING_OPT"
)
if [[ -z "$UPSTREAM_BUILD" ]]; then
  matches=("$ROOT"/build/me-*)
  if [[ ${#matches[@]} -eq 1 && -d "${matches[0]}" ]]; then
    UPSTREAM_BUILD="${matches[0]}"
  fi
fi
if [[ -n "$UPSTREAM_BUILD" ]]; then
  ARGS+=(-DSYNCD_UPSTREAM_BUILD="$UPSTREAM_BUILD")
fi
if [[ -n "$TEST_VERSION" ]]; then
  ARGS+=(-DSYNCD_TEST_VERSION="$TEST_VERSION")
fi

cmake "${ARGS[@]}"
cmake --build "$BUILD_DIR" --parallel

if [[ "$RUN_TESTS" -eq 1 ]]; then
  QT_PLUGIN_PATH="$QT_PREFIX/plugins" \
    ctest --test-dir "$BUILD_DIR" --output-on-failure --no-tests=error
fi
