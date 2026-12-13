#!/usr/bin/env bash
# Assembles SyncD's macOS native dependency prefixes at exactly what build-lock.json records.
# Inputs: [--arch arm64] [--prefix <dir>] (default <repo>/.dev/deps).
# Returns: writes <prefix>/env-macos-<arch>.json naming QtPrefix, QtHostPrefix, DependencyPrefix
#   and PkgConfig for tools/build-upstream-macos.sh and tools/build-syncd-macos.sh, and prints its
#   path on the last line.
# Side effects: downloads Qt archives from download.qt.io (SHA-1 checked), clones vcpkg and source
#   dependencies at their recorded commits, builds and installs them under <prefix>; installs
#   nothing system-wide. See doc/en-us/ci.md.
# Notes: a completed architecture is skipped while its stamp matches the record and this script;
#   a recorded commit, version or port version mismatch is a failure, never a fallback.
set -euo pipefail

ARCH="arm64"
PREFIX=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch) ARCH="${2:?missing value for --arch}"; shift 2 ;;
    --prefix) PREFIX="${2:?missing value for --prefix}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

ARCH="$(printf '%s' "$ARCH" | tr '[:upper:]' '[:lower:]')"
if [[ "$ARCH" != "arm64" ]]; then
  echo "unsupported macOS architecture: $ARCH (only arm64 is supported)" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT_PATH="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
if [[ -z "$PREFIX" ]]; then
  PREFIX="$ROOT/.dev/deps"
fi
mkdir -p "$PREFIX"
PREFIX="$(cd "$PREFIX" && pwd)"

for tool in cmake ninja pkg-config git curl python3 clang++ lipo; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "required host tool not found: $tool" >&2
    exit 1
  fi
done
SEVENZ=""
if command -v 7zz >/dev/null 2>&1; then
  SEVENZ="7zz"
elif command -v 7z >/dev/null 2>&1; then
  SEVENZ="7z"
else
  echo "required host tool not found: 7zz or 7z (brew install sevenzip)" >&2
  exit 1
fi
PKG_CONFIG_BIN="$(command -v pkg-config)"

LOCK_FILE="$ROOT/build-lock.json"
eval "$(python3 - "$LOCK_FILE" "$SCRIPT_PATH" <<'PY'
import hashlib, json, shlex, sys
lock = json.load(open(sys.argv[1], encoding="utf-8"))["preparedDependencies"]
script_hash = hashlib.sha256(open(sys.argv[2], "rb").read()).hexdigest()
stamp = json.dumps({"script": script_hash, "platform": "darwin", "architecture": "arm64", "dependencies": lock}, separators=(",", ":"), sort_keys=True)
vals = {
    "QT_VERSION": lock["qt"]["version"],
    "VCPKG_COMMIT": lock["vcpkg"]["commit"],
    "VCPKG_TOOL_VERSION": lock["vcpkg"]["toolVersion"],
    "OPENSSL_VERSION": lock["openssl"]["version"],
    "OPENSSL_PORT_VERSION": str(lock["openssl"].get("portVersion", 0)),
    "SQLITE_VERSION": lock["sqlite"]["version"],
    "SQLITE_PORT_VERSION": str(lock["sqlite"].get("portVersion", 0)),
    "ZLIB_VERSION": lock["zlib"]["version"],
    "ZLIB_PORT_VERSION": str(lock["zlib"].get("portVersion", 0)),
    "ECM_VERSION": lock["ecm"]["version"],
    "ECM_COMMIT": lock["ecm"]["commit"],
    "QTKEYCHAIN_VERSION": lock["qtKeychain"]["version"],
    "QTKEYCHAIN_COMMIT": lock["qtKeychain"]["commit"],
    "KDSA_VERSION": lock["kdSingleApplication"]["version"],
    "KDSA_COMMIT": lock["kdSingleApplication"]["commit"],
    "KARCHIVE_VERSION": lock["karchive"]["version"],
    "KARCHIVE_COMMIT": lock["karchive"]["commit"],
    "LIBP11_VERSION": lock["libp11"]["version"],
    "LIBP11_COMMIT": lock["libp11"]["commit"],
    "STAMP_WANTED": stamp,
}
for k, v in vals.items():
    print(f"{k}={shlex.quote(v)}")
PY
)"

TRIPLET="${ARCH}-osx-dynamic"
QT_ROOT="$PREFIX/Qt/$QT_VERSION"
QT_DIR="$QT_ROOT/macos"
NATIVE="$PREFIX/native/macos-$ARCH"
VCPKG="$PREFIX/vcpkg"
VCPKG_INSTALLED="$VCPKG/installed/$TRIPLET"
DOWNLOADS="$PREFIX/downloads/macos"
STAMP_FILE="$NATIVE/bootstrap.json"
ENV_FILE="$PREFIX/env-macos-$ARCH.json"
START_TIME="$(python3 -c 'import time; print(time.time())')"

step() {
  local name="$1"; shift
  local t0
  t0="$(python3 -c 'import time; print(time.time())')"
  "$@"
  python3 - "$ARCH" "$name" "$t0" <<'PY'
import sys, time
print(f"[bootstrap macos-{sys.argv[1]}] {sys.argv[2]} {time.time() - float(sys.argv[3]):.1f}s", file=sys.stderr)
PY
}

get_source() {
  local dir_name="$1" url="$2" tag="$3" want="$4"
  local dir="$PREFIX/src/${dir_name}-macos-${ARCH}"
  if [[ -d "$dir/.git" ]] && [[ "$(git -C "$dir" rev-parse HEAD 2>/dev/null || true)" == "$want" ]]; then
    git -C "$dir" clean -fdxq
    git -C "$dir" checkout -q -- .
    printf '%s\n' "$dir"
    return
  fi
  rm -rf "$dir"
  git -c init.defaultBranch=main init -q "$dir"
  git -C "$dir" fetch -q --depth 1 "$url" "refs/tags/$tag"
  local got
  got="$(git -C "$dir" rev-parse 'FETCH_HEAD^{commit}')"
  if [[ "$got" != "$want" ]]; then
    echo "$dir_name tag $tag resolves to $got, build-lock.json records $want" >&2
    exit 1
  fi
  git -C "$dir" checkout -q --detach "$got"
  printf '%s\n' "$dir"
}

cmake_project() {
  local src="$1" name="$2" prefixes="$3"
  shift 3
  local build="$PREFIX/b/${name}-macos-${ARCH}"
  rm -rf "$build"
  PKG_CONFIG_LIBDIR="$VCPKG_INSTALLED/lib/pkgconfig" \
  PKG_CONFIG_PATH="" \
  cmake -S "$src" -B "$build" -G Ninja \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_OSX_ARCHITECTURES="$ARCH" \
    -DCMAKE_OSX_DEPLOYMENT_TARGET="$MIN_OS" \
    -DCMAKE_MACOSX_RPATH=ON \
    -DCMAKE_INSTALL_RPATH="@loader_path" \
    -DCMAKE_PREFIX_PATH="$prefixes" \
    -DCMAKE_IGNORE_PREFIX_PATH="/opt/homebrew;/usr/local" \
    -DQT_HOST_PATH="$QT_DIR" \
    -DCMAKE_INSTALL_PREFIX="$NATIVE" \
    "$@"
  cmake --build "$build" --parallel
  cmake --install "$build"
  rm -rf "$build"
}

bootstrap_qt() {
  local short="${QT_VERSION//./}"
  mkdir -p "$DOWNLOADS"
  local base="https://download.qt.io/online/qtsdkrepository/mac_x64/desktop/qt6_${short}/qt6_${short}"
  local xml_file="$DOWNLOADS/Updates-${QT_VERSION}.xml"
  curl -fsSL --retry 4 --retry-delay 5 "$base/Updates.xml" -o "$xml_file"
  local archives_json
  archives_json="$(python3 - "$xml_file" "$base" "$short" <<'PY'
import json, re, sys, xml.etree.ElementTree as ET
root = ET.parse(sys.argv[1]).getroot()
base, short = sys.argv[2], sys.argv[3]
pat = re.compile(rf"(qt5compat|qtwebsockets|qtshadertools)\.clang_64$|^qt\.qt6\.{re.escape(short)}\.clang_64$")
out = []
for p in root.findall("PackageUpdate"):
    name = p.findtext("Name", "")
    if "debug_information" in name or not pat.search(name):
        continue
    ver = p.findtext("Version", "")
    for a in (p.findtext("DownloadableArchives", "") or "").split(","):
        a = a.strip()
        if a and not re.match(r"^(qtdoc|qttranslations)-", a):
            out.append({"url": f"{base}/{name}/{ver}{a}", "name": a})
if not out:
    raise SystemExit("Qt macOS repository listed no archives")
out.sort(key=lambda x: x["url"])
print(json.dumps(out))
PY
)"
  local list_text
  list_text="$(python3 -c 'import json, sys; print("\n".join(x["url"] for x in json.loads(sys.argv[1])))' "$archives_json")"
  local done_file="$QT_DIR/.bootstrap-archives"
  if [[ -f "$done_file" ]] && [[ "$(cat "$done_file")" == "$list_text" ]] && [[ -f "$QT_DIR/lib/cmake/Qt6/Qt6Config.cmake" ]]; then
    return
  fi
  rm -rf "$QT_DIR"
  mkdir -p "$QT_DIR"
  python3 - "$archives_json" "$DOWNLOADS" "$QT_DIR" "$SEVENZ" <<'PY'
import hashlib, json, os, subprocess, sys, urllib.request

archives = json.loads(sys.argv[1])
downloads, qt_dir, sevenz = sys.argv[2], sys.argv[3], sys.argv[4]

def sha1_file(path):
    h = hashlib.sha1()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest().lower()

for a in archives:
    target = os.path.join(downloads, a["name"])
    expected = subprocess.check_output(
        ["curl", "-fsSL", "--retry", "4", "--retry-delay", "5", a["url"] + ".sha1"],
        text=True,
    ).split()[0].strip().lower()
    if not os.path.exists(target) or sha1_file(target) != expected:
        subprocess.check_call(
            ["curl", "-fsSL", "--retry", "4", "--retry-delay", "5", a["url"], "-o", target]
        )
    if sha1_file(target) != expected:
        raise SystemExit(f"SHA-1 mismatch for {a['name']}")
    subprocess.check_call([sevenz, "x", target, f"-o{qt_dir}", "-y", "-bso0", "-bsp0"])
PY
  # Some Qt archives nest under <version>/macos; normalize if needed.
  if [[ ! -f "$QT_DIR/lib/cmake/Qt6/Qt6Config.cmake" ]] && [[ -f "$QT_DIR/$QT_VERSION/macos/lib/cmake/Qt6/Qt6Config.cmake" ]]; then
    local tmp_qt="$QT_ROOT/.macos-move"
    rm -rf "$tmp_qt"
    mv "$QT_DIR/$QT_VERSION/macos" "$tmp_qt"
    rm -rf "$QT_DIR"
    mv "$tmp_qt" "$QT_DIR"
  fi
  if [[ ! -f "$QT_DIR/lib/cmake/Qt6/Qt6Config.cmake" ]]; then
    echo "$QT_DIR is not a valid Qt SDK (missing lib/cmake/Qt6/Qt6Config.cmake)" >&2
    exit 1
  fi
  printf '%s' "$list_text" > "$done_file"
}

bootstrap_vcpkg() {
  if [[ ! -d "$VCPKG/.git" ]] || [[ "$(git -C "$VCPKG" rev-parse HEAD 2>/dev/null || true)" != "$VCPKG_COMMIT" ]]; then
    rm -rf "$VCPKG"
    git -c init.defaultBranch=main init -q "$VCPKG"
    git -C "$VCPKG" fetch -q --depth 1 https://github.com/microsoft/vcpkg.git "$VCPKG_COMMIT"
    git -C "$VCPKG" checkout -q --detach FETCH_HEAD
  fi
  if [[ ! -x "$VCPKG/vcpkg" ]]; then
    "$VCPKG/bootstrap-vcpkg.sh" -disableMetrics
  fi
  local tool_ver
  tool_ver="$("$VCPKG/vcpkg" version)"
  if [[ "$tool_ver" != *"$VCPKG_TOOL_VERSION"* ]]; then
    echo "vcpkg tool is not $VCPKG_TOOL_VERSION (got: $tool_ver)" >&2
    exit 1
  fi
  local triplets="$PREFIX/triplets"
  mkdir -p "$triplets"
  cat > "$triplets/${TRIPLET}.cmake" <<EOF
set(VCPKG_TARGET_ARCHITECTURE $ARCH)
set(VCPKG_CRT_LINKAGE dynamic)
set(VCPKG_LIBRARY_LINKAGE dynamic)
set(VCPKG_CMAKE_SYSTEM_NAME Darwin)
set(VCPKG_OSX_ARCHITECTURES $ARCH)
set(VCPKG_OSX_DEPLOYMENT_TARGET $MIN_OS)
EOF
  rm -rf "$VCPKG/installed"
  (
    unset VCPKG_ROOT VCPKG_DOWNLOADS VCPKG_DEFAULT_TRIPLET VCPKG_FEATURE_FLAGS
    export VCPKG_DISABLE_METRICS=1
    export MACOSX_DEPLOYMENT_TARGET="$MIN_OS"
    "$VCPKG/vcpkg" install --classic --vcpkg-root="$VCPKG" --overlay-triplets="$triplets" --triplet="$TRIPLET" --clean-after-build \
      openssl 'sqlite3[json1]' zlib
    "$VCPKG/vcpkg" list --classic --vcpkg-root="$VCPKG" --x-json > "$PREFIX/.vcpkg-list.json"
  )
  python3 - "$PREFIX/.vcpkg-list.json" "$TRIPLET" \
    "$OPENSSL_VERSION" "$OPENSSL_PORT_VERSION" \
    "$SQLITE_VERSION" "$SQLITE_PORT_VERSION" \
    "$ZLIB_VERSION" "$ZLIB_PORT_VERSION" <<'PY'
import json, sys
installed = json.load(open(sys.argv[1], encoding="utf-8"))
triplet = sys.argv[2]
checks = [
    ("openssl", sys.argv[3], int(sys.argv[4])),
    ("sqlite3", sys.argv[5], int(sys.argv[6])),
    ("zlib", sys.argv[7], int(sys.argv[8])),
]
for port, ver, pver in checks:
    got = installed.get(f"{port}:{triplet}")
    if not got or got.get("version") != ver or int(got.get("port_version", 0)) != pver:
        raise SystemExit(f"vcpkg installed {port} {got}, build-lock.json records {ver}#{pver}")
PY
  rm -f "$PREFIX/.vcpkg-list.json"
}

bootstrap_ecm() {
  local src
  src="$(get_source extra-cmake-modules https://invent.kde.org/frameworks/extra-cmake-modules.git "v$ECM_VERSION" "$ECM_COMMIT")"
  cmake_project "$src" ecm "$QT_DIR" -DBUILD_TESTING=OFF -DBUILD_DOC=OFF
}

bootstrap_qtkeychain() {
  local src
  src="$(get_source qtkeychain https://github.com/frankosterfeld/qtkeychain.git "v$QTKEYCHAIN_VERSION" "$QTKEYCHAIN_COMMIT")"
  cmake_project "$src" qtkeychain "$QT_DIR" \
    -DBUILD_WITH_QT6=ON -DBUILD_SHARED_LIBS=ON \
    -DBUILD_TEST_APPLICATION=OFF -DBUILD_TRANSLATIONS=ON \
    -DBUILD_TRANSLATIONS_AS_RESOURCES=OFF -DUSE_CREDENTIAL_STORE=ON
}

bootstrap_kdsa() {
  local src
  src="$(get_source kdsingleapplication https://github.com/KDAB/KDSingleApplication.git "v$KDSA_VERSION" "$KDSA_COMMIT")"
  cmake_project "$src" kdsa "$QT_DIR" \
    -DKDSingleApplication_QT6=ON -DKDSingleApplication_STATIC=OFF \
    -DKDSingleApplication_TESTS=OFF -DKDSingleApplication_EXAMPLES=OFF \
    -DKDSingleApplication_DOCS=OFF
}

bootstrap_karchive() {
  local src
  src="$(get_source karchive https://invent.kde.org/frameworks/karchive.git "v$KARCHIVE_VERSION" "$KARCHIVE_COMMIT")"
  # KArchive's WITH_*=OFF flags only downgrade those codecs from REQUIRED to optional;
  # CMAKE_DISABLE_FIND_PACKAGE_*=ON prevents picking up unrecorded Homebrew libraries on CI runners.
  cmake_project "$src" karchive "$QT_DIR;$NATIVE;$VCPKG_INSTALLED" \
    -DBUILD_WITH_QT6=ON -DBUILD_SHARED_LIBS=TRUE \
    -DBUILD_TESTING=OFF -DWITH_BZIP2=OFF -DWITH_LIBLZMA=OFF -DWITH_LIBZSTD=OFF -DWITH_OPENSSL=ON \
    -DCMAKE_DISABLE_FIND_PACKAGE_BZip2=ON \
    -DCMAKE_DISABLE_FIND_PACKAGE_LibLZMA=ON \
    -DCMAKE_DISABLE_FIND_PACKAGE_PkgConfig=ON
}

bootstrap_libp11() {
  # Verify recorded tag commit against build-lock.json, then build from the official release tarball
  # (which includes ./configure so autoconf/automake/libtool are not required).
  local git_src
  git_src="$(get_source libp11 https://github.com/OpenSC/libp11.git "libp11-$LIBP11_VERSION" "$LIBP11_COMMIT")"
  local tarball="$DOWNLOADS/libp11-$LIBP11_VERSION.tar.gz"
  local url="https://github.com/OpenSC/libp11/releases/download/libp11-$LIBP11_VERSION/libp11-$LIBP11_VERSION.tar.gz"
  if [[ ! -f "$tarball" ]]; then
    curl -fsSL --retry 4 --retry-delay 5 "$url" -o "$tarball"
  fi
  local build="$PREFIX/b/libp11-macos-$ARCH"
  rm -rf "$build"
  mkdir -p "$build"
  tar -xzf "$tarball" -C "$build" --strip-components=1
  (
    cd "$build"
    MACOSX_DEPLOYMENT_TARGET="$MIN_OS" \
    PKG_CONFIG="$PKG_CONFIG_BIN" \
    PKG_CONFIG_LIBDIR="$VCPKG_INSTALLED/lib/pkgconfig" \
    PKG_CONFIG_PATH="" \
    CFLAGS="-arch $ARCH -mmacosx-version-min=$MIN_OS -O2 -I$VCPKG_INSTALLED/include" \
    LDFLAGS="-arch $ARCH -mmacosx-version-min=$MIN_OS -L$VCPKG_INSTALLED/lib -Wl,-rpath,@loader_path" \
    ./configure --prefix="$NATIVE" --disable-static --enable-shared --with-enginesdir="$NATIVE/lib/engines-3" --with-modulesdir="$NATIVE/lib/ossl-modules"
    make -j"$(sysctl -n hw.ncpu)"
    make install
  )
  # Ensure clean @rpath install name for libp11 dylib.
  for dylib in "$NATIVE"/lib/libp11*.dylib; do
    [[ -f "$dylib" && ! -L "$dylib" ]] || continue
    install_name_tool -id "@rpath/$(basename "$dylib")" "$dylib"
  done
  rm -rf "$build"
  : "$git_src"
}

bootstrap_licenses() {
  local out="$NATIVE/share/licenses"
  for module in qtbase qt5compat qtsvg qtwebsockets; do
    local dir="$PREFIX/src/qt-licenses/$module"
    if [[ ! -d "$dir/LICENSES" ]]; then
      rm -rf "$dir"
      git -c init.defaultBranch=main init -q "$dir"
      git -C "$dir" sparse-checkout set --no-cone /LICENSES/
      git -C "$dir" fetch -q --depth 1 --filter=blob:none "https://github.com/qt/$module.git" "refs/tags/v$QT_VERSION"
      git -C "$dir" checkout -q --detach FETCH_HEAD
    fi
    mkdir -p "$out/Qt/$module"
    cp -R "$dir/LICENSES/"* "$out/Qt/$module/"
  done
  for pair in openssl:OpenSSL sqlite3:SQLite zlib:zlib; do
    local port="${pair%%:*}" label="${pair#*:}"
    mkdir -p "$out/$label"
    cp "$VCPKG_INSTALLED/share/$port/copyright" "$out/$label/copyright.txt"
  done
  mkdir -p "$out/QtKeychain" "$out/KArchive" "$out/libp11"
  cp "$PREFIX/src/qtkeychain-macos-$ARCH/COPYING" "$out/QtKeychain/"
  cp "$PREFIX/src/karchive-macos-$ARCH/LICENSES/"* "$out/KArchive/"
  cp "$PREFIX/src/libp11-macos-$ARCH/COPYING" "$out/libp11/"
}

step "qt" bootstrap_qt

# Match Qt's minimum macOS deployment target so every native dylib runs on macOS 14.4+ with no linker warnings.
MIN_OS="$(python3 - "$QT_DIR/lib/QtCore.framework/Versions/A/QtCore" <<'PY'
import re, subprocess, sys
out = subprocess.check_output(["otool", "-l", sys.argv[1]], text=True)
m = re.search(r"minos\s+([0-9]+\.[0-9]+)", out)
print(m.group(1) if m else "14.4")
PY
)"

if [[ -f "$STAMP_FILE" ]] && [[ "$(cat "$STAMP_FILE")" == "$STAMP_WANTED" ]] && [[ -f "$ENV_FILE" ]]; then
  echo "[bootstrap macos-$ARCH] native prefix matches the record" >&2
else
  rm -rf "$NATIVE"
  mkdir -p "$NATIVE"
  step "vcpkg" bootstrap_vcpkg
  step "ecm" bootstrap_ecm
  step "qtkeychain" bootstrap_qtkeychain
  step "kdsingleapplication" bootstrap_kdsa
  step "karchive" bootstrap_karchive
  step "libp11" bootstrap_libp11
  step "licenses" bootstrap_licenses

  # Every built native dylib must carry the target macOS architecture and deployment target <= MIN_OS.
  while IFS= read -r -d '' dylib; do
    archs="$(lipo -archs "$dylib")"
    if [[ "$archs" != *"$ARCH"* ]]; then
      echo "$dylib is $archs, expected $ARCH" >&2
      exit 1
    fi
    python3 - "$dylib" "$MIN_OS" <<'PY'
import re, subprocess, sys
out = subprocess.check_output(["otool", "-l", sys.argv[1]], text=True)
m = re.search(r"minos\s+([0-9]+\.[0-9]+)", out)
if m:
    got = tuple(int(x) for x in m.group(1).split("."))
    want = tuple(int(x) for x in sys.argv[2].split("."))
    if got > want:
        raise SystemExit(f"{sys.argv[1]} has minos {m.group(1)} > {sys.argv[2]}")
deps = subprocess.check_output(["otool", "-L", sys.argv[1]], text=True).splitlines()[1:]
for line in deps:
    dep = line.strip().split(" (", 1)[0]
    if dep.startswith("/opt/homebrew/") or dep.startswith("/usr/local/"):
        raise SystemExit(f"{sys.argv[1]} links host library {dep}")
PY
  done < <(find "$NATIVE/lib" "$VCPKG_INSTALLED/lib" -type f -name '*.dylib' -print0)

  rm -rf "$PREFIX/b" "$VCPKG/buildtrees" "$VCPKG/packages"
  python3 - "$ENV_FILE" "$QT_DIR" "$NATIVE" "$VCPKG_INSTALLED" "$PKG_CONFIG_BIN" "$MIN_OS" <<'PY'
import json, sys
data = {
    "Architecture": "ARM64",
    "Platform": "darwin",
    "DeploymentTarget": sys.argv[6],
    "QtPrefix": sys.argv[2],
    "QtHostPrefix": sys.argv[2],
    "DependencyPrefix": [sys.argv[3], sys.argv[4]],
    "PkgConfig": sys.argv[5],
}
with open(sys.argv[1], "w", encoding="utf-8") as f:
    json.dump(data, f, indent=2)
    f.write("\n")
PY
  printf '%s' "$STAMP_WANTED" > "$STAMP_FILE"
fi

python3 - "$ARCH" "$START_TIME" <<'PY'
import sys, time
print(f"[bootstrap macos-{sys.argv[1]}] total {time.time() - float(sys.argv[2]):.1f}s", file=sys.stderr)
PY
printf '%s\n' "$ENV_FILE"
