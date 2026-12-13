#!/usr/bin/env bash
# Builds the recorded patched Nextcloud Desktop engine (libsync/csync) or its test suite on macOS.
# Inputs: [--arch arm64] --mode engine|tests --env <env-macos-arm64.json> [--build-root <dir>].
# Side effects: writes only the isolated patched source clone and build tree under build/.
set -euo pipefail

ARCH="arm64"
MODE="engine"
ENV_JSON=""
BUILD_ROOT=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch) ARCH="${2:?missing value for --arch}"; shift 2 ;;
    --mode) MODE="${2:?missing value for --mode}"; shift 2 ;;
    --env) ENV_JSON="${2:?missing value for --env}"; shift 2 ;;
    --build-root) BUILD_ROOT="${2:?missing value for --build-root}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

ARCH="$(printf '%s' "$ARCH" | tr '[:upper:]' '[:lower:]')"
if [[ "$ARCH" != "arm64" ]]; then
  echo "unsupported macOS architecture: $ARCH" >&2
  exit 2
fi
if [[ "$MODE" != "engine" && "$MODE" != "tests" ]]; then
  echo "unsupported mode: $MODE (expected engine or tests)" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "$ENV_JSON" ]]; then
  ENV_JSON="$ROOT/.dev/deps/env-macos-$ARCH.json"
fi
if [[ -z "$BUILD_ROOT" ]]; then
  BUILD_ROOT="$ROOT/build"
fi
SOURCE="$ROOT/third_party/nextcloud"
LOCK_FILE="$ROOT/build-lock.json"

eval "$(python3 - "$LOCK_FILE" "$ENV_JSON" "$ROOT" <<'PY'
import hashlib, json, os, shlex, sys
lock = json.load(open(sys.argv[1], encoding="utf-8"))["nextcloudDesktop"]
env = json.load(open(sys.argv[2], encoding="utf-8"))
root = sys.argv[3]
patches = []
hashes = []
for p in lock["patches"]:
    path = os.path.join(root, p["path"])
    got = hashlib.sha256(open(path, "rb").read()).hexdigest()
    if got != p["sha256"]:
        raise SystemExit(f"Upstream patch hash mismatch: {p['path']}")
    patches.append(path)
    hashes.append(p["sha256"])
commit = lock["commit"]
source_id = commit[:12]
if patches:
    digest = hashlib.sha256(":".join(hashes).encode("utf-8")).hexdigest()[:12].upper()
    source_id += "-" + digest
fingerprint = hashlib.sha256(source_id.encode("utf-8")).hexdigest()[:12].upper()
prefixes = [env["QtPrefix"]] + env["DependencyPrefix"]
print(f"UPSTREAM_COMMIT={shlex.quote(commit)}")
print(f"SOURCE_ID={shlex.quote(source_id)}")
print(f"FINGERPRINT={shlex.quote(fingerprint)}")
print(f"QT_PREFIX={shlex.quote(env['QtPrefix'])}")
print(f"QT_HOST_PREFIX={shlex.quote(env['QtHostPrefix'])}")
print(f"CMAKE_PREFIXES={shlex.quote(';'.join(prefixes))}")
print(f"PKG_CONFIG_BIN={shlex.quote(env['PkgConfig'])}")
print(f"DEP_PREFIXES=({' '.join(shlex.quote(d) for d in env['DependencyPrefix'])})")
print(f"PATCH_FILES=({' '.join(shlex.quote(p) for p in patches)})")
PY
)"

GOT_COMMIT="$(git -C "$SOURCE" rev-parse HEAD)"
if [[ "$GOT_COMMIT" != "$UPSTREAM_COMMIT" ]]; then
  echo "Initialize the recorded upstream submodule ($UPSTREAM_COMMIT) before building." >&2
  exit 1
fi
if [[ -n "$(git -C "$SOURCE" status --porcelain --untracked-files=normal)" ]]; then
  echo "Upstream snapshot must be unmodified." >&2
  exit 1
fi

PATCHED="$ROOT/build/src-$SOURCE_ID"
if [[ ! -d "$PATCHED" ]]; then
  mkdir -p "$ROOT/build"
  git clone --quiet --no-hardlinks --no-checkout "$SOURCE" "$PATCHED"
  git -C "$PATCHED" checkout --quiet --detach "$UPSTREAM_COMMIT"
  for patch in "${PATCH_FILES[@]}"; do
    git -C "$PATCHED" apply --check "$patch"
    git -C "$PATCHED" apply "$patch"
  done
else
  # Verify existing patched source against the exact recorded patch set in a private index.
  INDEX_FILE="$ROOT/build/patch-check-$$"
  cleanup_index() { rm -f "$INDEX_FILE"; }
  trap cleanup_index EXIT
  GIT_INDEX_FILE="$INDEX_FILE" git -C "$PATCHED" read-tree HEAD
  GIT_INDEX_FILE="$INDEX_FILE" git -C "$PATCHED" add --update
  for ((i=${#PATCH_FILES[@]}-1; i>=0; i--)); do
    GIT_INDEX_FILE="$INDEX_FILE" git -C "$PATCHED" apply --cached --reverse "${PATCH_FILES[$i]}"
  done
  GIT_INDEX_FILE="$INDEX_FILE" git -C "$PATCHED" diff --cached --quiet "$UPSTREAM_COMMIT"
  cleanup_index
  trap - EXIT
fi

MODE_INITIAL="${MODE:0:1}"
BUILD_DIR="$BUILD_ROOT/m${MODE_INITIAL}-${FINGERPRINT}"
GUI_OPT="OFF"
if [[ "$MODE" == "tests" ]]; then
  GUI_OPT="ON"
fi

PKG_CONFIG_PATHS=""
for dep in "${DEP_PREFIXES[@]}"; do
  if [[ -d "$dep/lib/pkgconfig" ]]; then
    PKG_CONFIG_PATHS="${PKG_CONFIG_PATHS:+$PKG_CONFIG_PATHS:}$dep/lib/pkgconfig"
  fi
done
export PKG_CONFIG="$PKG_CONFIG_BIN"
export PKG_CONFIG_LIBDIR="$PKG_CONFIG_PATHS"
unset PKG_CONFIG_PATH

# Detect Qt's minimum macOS deployment target from QtCore so C++ compilation matches the SDK.
MIN_OS="$(python3 - "$QT_PREFIX/lib/QtCore.framework/Versions/A/QtCore" <<'PY'
import re, subprocess, sys
out = subprocess.check_output(["otool", "-l", sys.argv[1]], text=True)
m = re.search(r"minos\s+([0-9]+\.[0-9]+)", out)
print(m.group(1) if m else "14.0")
PY
)"

cmake -S "$PATCHED" -B "$BUILD_DIR" -G Ninja \
  -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_OSX_ARCHITECTURES="$ARCH" \
  -DCMAKE_OSX_DEPLOYMENT_TARGET="$MIN_OS" \
  -DCMAKE_PREFIX_PATH="$CMAKE_PREFIXES" \
  -DCMAKE_IGNORE_PREFIX_PATH="/opt/homebrew;/usr/local" \
  -DQT_HOST_PATH="$QT_HOST_PREFIX" \
  -DCMAKE_INSTALL_PREFIX="$BUILD_DIR/staging" \
  -DBUILD_OWNCLOUD_OSX_BUNDLE=OFF \
  -DBUILD_GUI="$GUI_OPT" \
  -DBUILD_TESTING="$GUI_OPT" \
  -DBUILD_SHELL_INTEGRATION=OFF \
  -DBUILD_UPDATER=OFF \
  -DWITH_CRASHREPORTER=OFF \
  -DKDE_INSTALL_USE_QT_SYS_PATHS=OFF \
  -DKDE_SKIP_UNINSTALL_TARGET=ON

if [[ "$MODE" == "engine" ]]; then
  cmake --build "$BUILD_DIR" --target nextcloudcmd --parallel
else
  cmake --build "$BUILD_DIR" --parallel
  QT_PLUGIN_PATH="$QT_PREFIX/plugins" \
    ctest --test-dir "$BUILD_DIR" --output-on-failure --no-tests=error -E '^(UtilityTest)$'
fi
printf '%s\n' "$BUILD_DIR"
