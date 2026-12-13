#!/usr/bin/env bash
# Builds one macOS ARM64 application bundle (Nextcloud MyGo.app) and disk image (.dmg):
# the Go UI, an existing SyncD build, only the native ARM64 Qt frameworks/plugins and dylibs
# they load (thinned from universal Qt slices), license notices, code signature, Mach-O check,
# and optional Ed25519 signed in-app update archive.
# Inputs: [--arch arm64] [--syncd-build <dir>] [--test-version <X.Y.Z>]
#   [--update-public-key <key>] [--sign-identity <id>].
# Environment:
#   MACOS_SIGNING_IDENTITY: codesign identity (default "-" for ad-hoc signing).
#   MYGO_UPDATER_PRIVATE_KEY: when set, embeds update channel into UI and emits signed update
#     archive + update-darwin-arm64.json under build/package/update-macos-arm64/.
# Side effects: writes build/package/macos-arm64/Nextcloud MyGo.app,
#   build/package/Nextcloud-MyGo-<version>[-testversion]-macos-arm64.dmg, and optional update files;
#   never writes into --syncd-build, never installs system-wide, never prints signing keys.
set -euo pipefail

ARCH="arm64"
SYNCD_BUILD=""
TEST_VERSION=""
UPDATE_PUBLIC_KEY=""
SIGN_IDENTITY="${MACOS_SIGNING_IDENTITY:--}"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch) ARCH="${2:?missing value for --arch}"; shift 2 ;;
    --syncd-build) SYNCD_BUILD="${2:?missing value for --syncd-build}"; shift 2 ;;
    --test-version) TEST_VERSION="${2:?missing value for --test-version}"; shift 2 ;;
    --update-public-key) UPDATE_PUBLIC_KEY="${2:?missing value for --update-public-key}"; shift 2 ;;
    --sign-identity) SIGN_IDENTITY="${2:?missing value for --sign-identity}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

ARCH="$(printf '%s' "$ARCH" | tr '[:upper:]' '[:lower:]')"
if [[ "$ARCH" != "arm64" ]]; then
  echo "unsupported macOS architecture: $ARCH (only arm64 is supported)" >&2
  exit 2
fi
PKG_ARCH="ARM64"
if [[ -n "$TEST_VERSION" ]] && ! [[ "$TEST_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "invalid --test-version: $TEST_VERSION" >&2
  exit 2
fi
if [[ -n "$UPDATE_PUBLIC_KEY" && -z "$TEST_VERSION" ]]; then
  echo "--update-public-key is for --test-version packages only; releases trust mygo.json's key" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "$SYNCD_BUILD" ]]; then
  SYNCD_BUILD="$ROOT/build/syncd-macos-$ARCH"
fi
OUT="$ROOT/build/package"
SUFFIX=""
if [[ -n "$TEST_VERSION" ]]; then
  SUFFIX="-testversion"
fi
WORK="$OUT/macos-$ARCH$SUFFIX"
START_TIME="$(python3 -c 'import time; print(time.time())')"

read_cache() {
  local tree="$1" key="$2"
  python3 - "$tree/CMakeCache.txt" "$key" <<'PY'
import re, sys
pat = re.compile(rf"^{re.escape(sys.argv[2])}(:[A-Z]+)?=(.*)$")
with open(sys.argv[1], encoding="utf-8") as f:
    for line in f:
        m = pat.match(line.rstrip("\r\n"))
        if m:
            print(m.group(2))
            raise SystemExit(0)
raise SystemExit(f"{sys.argv[1]} has no {sys.argv[2]}")
PY
}

# A test version rebuilds SyncD in a separate tree without modifying SYNCD_BUILD.
SYNCD_TREE="$SYNCD_BUILD"
if [[ -n "$TEST_VERSION" ]]; then
  SYNCD_TREE="$ROOT/build/syncd-macos-$ARCH-testversion"
  "$ROOT/tools/build-syncd-macos.sh" \
    --arch "$ARCH" \
    --upstream "$(read_cache "$SYNCD_BUILD" SYNCD_UPSTREAM_BUILD)" \
    --build "$SYNCD_TREE" \
    --test-version "$TEST_VERSION" \
    --no-tests
fi

for f in nextcloud-mygo-syncd sync-exclude.lst; do
  if [[ ! -f "$SYNCD_TREE/$f" ]]; then
    echo "$SYNCD_TREE has no $f; run tools/build-syncd-macos.sh first" >&2
    exit 1
  fi
done

UPSTREAM="$(read_cache "$SYNCD_TREE" SYNCD_UPSTREAM_BUILD)"
PREFIXES="$(read_cache "$UPSTREAM" CMAKE_PREFIX_PATH)"
IFS=';' read -r -a PREFIX_ARR <<< "$PREFIXES"
QT_PREFIX="${PREFIX_ARR[0]}"
MIN_OS="$(python3 - "$QT_PREFIX/lib/QtCore.framework/Versions/A/QtCore" <<'PY'
import re, subprocess, sys
out = subprocess.check_output(["otool", "-l", sys.argv[1]], text=True)
m = re.search(r"minos\s+([0-9]+\.[0-9]+)", out)
print(m.group(1) if m else "14.4")
PY
)"

eval "$(python3 - "$ROOT/mygo.json" <<'PY'
import json, shlex, sys
c = json.load(open(sys.argv[1], encoding="utf-8"))
u = c.get("updates") or {}
vals = {
    "CONFIG_VERSION": c["version"],
    "BUNDLE_ID": c["identifier"],
    "COPYRIGHT": c.get("copyright", ""),
    "UPDATE_PUBKEY": u.get("publicKey", ""),
    "UPDATE_GITHUB": u.get("github", ""),
}
for k, v in vals.items():
    print(k + "=" + shlex.quote(v))
PY
)"

VERSION="$CONFIG_VERSION"
NAME_VER="$VERSION"
MANIFEST_FLAGS=()
LDFLAGS=(-s -w)
if [[ -n "$TEST_VERSION" ]]; then
  if [[ "$TEST_VERSION" == "$CONFIG_VERSION" ]]; then
    echo "--test-version must differ from mygo.json's $CONFIG_VERSION" >&2
    exit 1
  fi
  VERSION="$TEST_VERSION"
  NAME_VER="$VERSION-testversion"
  LDFLAGS+=(-X "github.com/YuanZhe-99/Nextcloud-MyGo/internal/version.Version=$VERSION")
  LDFLAGS+=(-X "github.com/egoist/mygo.packageVersion=$VERSION")
  MANIFEST_FLAGS+=(-test-version "$VERSION")
fi

EFFECTIVE_PUBKEY="$UPDATE_PUBKEY"
if [[ -n "$UPDATE_PUBLIC_KEY" ]]; then
  EFFECTIVE_PUBKEY="$(printf '%s' "$UPDATE_PUBLIC_KEY" | tr -d '[:space:]')"
fi

SIGNING_UPDATES=0
if [[ -n "${MYGO_UPDATER_PRIVATE_KEY:-}" ]]; then
  if [[ -z "$EFFECTIVE_PUBKEY" || -z "$UPDATE_GITHUB" ]]; then
    echo "mygo.json has no updates.publicKey and updates.github" >&2
    exit 1
  fi
  SIGNING_UPDATES=1
  LDFLAGS+=(-X "github.com/YuanZhe-99/Nextcloud-MyGo/internal/release.UpdateFeed=https://github.com/$UPDATE_GITHUB/releases/latest/download/")
  LDFLAGS+=(-X "github.com/YuanZhe-99/Nextcloud-MyGo/internal/release.UpdateKey=$EFFECTIVE_PUBKEY")
fi

PERSISTENT_SIGNED=0
if [[ -n "$SIGN_IDENTITY" && "$SIGN_IDENTITY" != "-" ]]; then
  PERSISTENT_SIGNED=1
  MANIFEST_FLAGS+=(-signed)
fi

rm -rf "$WORK"
mkdir -p "$WORK"
TOOL="$OUT/pkg-macos"
go -C "$ROOT" build -o "$TOOL" ./tools/pkg

APP="$WORK/Nextcloud MyGo.app"
CONTENTS="$APP/Contents"
MACOS="$CONTENTS/MacOS"
FRAMEWORKS="$CONTENTS/Frameworks"
PLUGINS="$CONTENTS/PlugIns"
RESOURCES="$CONTENTS/Resources"
mkdir -p "$MACOS" "$FRAMEWORKS" "$PLUGINS/tls" "$PLUGINS/sqldrivers" "$RESOURCES"

# Build the native macOS ARM64 Go UI without cgo.
GOOS=darwin GOARCH="$ARCH" CGO_ENABLED=0 \
  go -C "$ROOT" build -trimpath -ldflags "${LDFLAGS[*]}" -o "$MACOS/Nextcloud-MyGo" ./cmd/nextcloud-mygo

# Stage SyncD executable, Qt plugins, and non-executable resources (data files live in
# Contents/Resources so macOS codesign seals the bundle without unsigned files in Contents/MacOS).
cp "$SYNCD_TREE/nextcloud-mygo-syncd" "$MACOS/nextcloud-mygo-syncd"
cp "$SYNCD_TREE/sync-exclude.lst" "$RESOURCES/sync-exclude.lst"
cp "$QT_PREFIX/plugins/tls/libqopensslbackend.dylib" "$PLUGINS/tls/libqopensslbackend.dylib"
cp "$QT_PREFIX/plugins/sqldrivers/libqsqlite.dylib" "$PLUGINS/sqldrivers/libqsqlite.dylib"

cat > "$RESOURCES/qt.conf" <<'EOF'
[Paths]
Plugins = PlugIns
EOF

# Generate AppIcon.icns from resources/icon.png.
ICONSET="$WORK/AppIcon.iconset"
mkdir -p "$ICONSET"
for sz in 16 32 128 256 512; do
  sips -z "$sz" "$sz" "$ROOT/resources/icon.png" --out "$ICONSET/icon_${sz}x${sz}.png" >/dev/null
  dbl=$((sz * 2))
  sips -z "$dbl" "$dbl" "$ROOT/resources/icon.png" --out "$ICONSET/icon_${sz}x${sz}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$RESOURCES/AppIcon.icns"
rm -rf "$ICONSET"

# Write Info.plist.
cat > "$CONTENTS/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>Nextcloud MyGo</string>
  <key>CFBundleExecutable</key>
  <string>Nextcloud-MyGo</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIdentifier</key>
  <string>$BUNDLE_ID</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>Nextcloud MyGo</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>$VERSION</string>
  <key>CFBundleVersion</key>
  <string>$VERSION</string>
  <key>LSMinimumSystemVersion</key>
  <string>$MIN_OS</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSHumanReadableCopyright</key>
  <string>$COPYRIGHT</string>
  <key>NSPrincipalClass</key>
  <string>NSApplication</string>
</dict>
</plist>
EOF

# Stage the license bundle into Contents/Resources (required by pkg check).
NOTICES="$WORK/notices"
"$ROOT/tools/licenses-macos.sh" --syncd-build "$SYNCD_TREE" --arch "$ARCH" --version "$VERSION" --out "$NOTICES"
cp -R "$NOTICES/"* "$RESOURCES/"

# Resolve, copy, thin to native arm64, and rewrite install names/rpaths for all
# transitive frameworks and dylibs needed by SyncD and its Qt plugins.
python3 - "$APP" "$ARCH" "$SYNCD_TREE" "$UPSTREAM" "$PREFIXES" <<'PY'
import collections, os, re, shutil, stat, subprocess, sys

app, arch, syncd_tree, upstream, prefixes_raw = sys.argv[1:6]
prefixes = [p for p in prefixes_raw.split(";") if p]
frameworks_dir = os.path.join(app, "Contents", "Frameworks")
macos_dir = os.path.join(app, "Contents", "MacOS")
plugins_dir = os.path.join(app, "Contents", "PlugIns")

search_dirs = [
    syncd_tree,
    os.path.join(upstream, "bin"),
    os.path.join(upstream, "src", "libsync"),
    os.path.join(upstream, "src", "csync"),
]
for p in prefixes:
    search_dirs.append(os.path.join(p, "lib"))

def run(cmd):
    subprocess.check_call(cmd)

def otool_deps(path):
    out = subprocess.check_output(["otool", "-L", path], text=True)
    deps = []
    for line in out.splitlines()[1:]:
        line = line.strip()
        if not line:
            continue
        dep = line.split(" (", 1)[0]
        deps.append(dep)
    return deps

def otool_rpaths(path):
    out = subprocess.check_output(["otool", "-l", path], text=True)
    rpaths = []
    lines = out.splitlines()
    for i, line in enumerate(lines):
        if "cmd LC_RPATH" in line:
            for j in range(i + 1, min(i + 6, len(lines))):
                m = re.search(r"path\s+(.+?)\s+\(offset", lines[j])
                if m:
                    rpaths.append(m.group(1))
                    break
    return rpaths

def ensure_writable(path):
    st = os.stat(path)
    if not (st.st_mode & stat.S_IWUSR):
        os.chmod(path, st.st_mode | stat.S_IWUSR)

def thin_arm64(path):
    ensure_writable(path)
    archs = subprocess.check_output(["lipo", "-archs", path], text=True).strip().split()
    if arch not in archs:
        raise SystemExit(f"{path} has archs {archs}, missing {arch}")
    if len(archs) > 1:
        tmp = path + ".thin"
        run(["lipo", "-thin", arch, path, "-output", tmp])
        os.replace(tmp, path)
        ensure_writable(path)

def is_system(dep):
    return dep.startswith("/System/Library/") or dep.startswith("/usr/lib/")

def find_framework(fw_name):
    for d in search_dirs:
        cand = os.path.join(d, fw_name)
        if os.path.isdir(cand):
            return cand
    raise SystemExit(f"framework {fw_name} not found in search paths")

def find_dylib(base):
    for d in search_dirs:
        cand = os.path.join(d, base)
        if os.path.exists(cand):
            return os.path.realpath(cand)
    raise SystemExit(f"dylib {base} not found in search paths")

staged_frameworks = {}  # fw_name -> binary path inside app
staged_dylibs = {}      # basename -> binary path inside app
queue = collections.deque()

def stage_framework(fw_name, rel_bin):
    # rel_bin e.g. Versions/A/QtCore
    if fw_name in staged_frameworks:
        return f"@rpath/{fw_name}/{rel_bin}"
    src_fw = find_framework(fw_name)
    src_bin = os.path.join(src_fw, rel_bin)
    if not os.path.exists(src_bin):
        raise SystemExit(f"{src_bin} missing inside {src_fw}")
    dst_fw = os.path.join(frameworks_dir, fw_name)
    ver = rel_bin.split("/")[1]  # e.g. "A"
    bin_name = os.path.basename(rel_bin)
    dst_ver_dir = os.path.join(dst_fw, "Versions", ver)
    dst_res_dir = os.path.join(dst_ver_dir, "Resources")
    os.makedirs(dst_res_dir, exist_ok=True)
    dst_bin = os.path.join(dst_ver_dir, bin_name)
    shutil.copy2(os.path.realpath(src_bin), dst_bin)
    thin_arm64(dst_bin)
    # Copy Info.plist so codesign treats the framework bundle as valid.
    src_plist = os.path.join(src_fw, "Versions", ver, "Resources", "Info.plist")
    if os.path.isfile(src_plist):
        shutil.copy2(src_plist, os.path.join(dst_res_dir, "Info.plist"))
    # Standard macOS framework symlinks.
    os.symlink(ver, os.path.join(dst_fw, "Versions", "Current"))
    os.symlink(f"Versions/Current/{bin_name}", os.path.join(dst_fw, bin_name))
    os.symlink("Versions/Current/Resources", os.path.join(dst_fw, "Resources"))
    new_id = f"@rpath/{fw_name}/{rel_bin}"
    run(["install_name_tool", "-id", new_id, dst_bin])
    staged_frameworks[fw_name] = dst_bin
    queue.append(("framework", dst_bin))
    return new_id

def stage_dylib(base, src_hint=None):
    if base in staged_dylibs:
        return f"@rpath/{base}"
    src = os.path.realpath(src_hint) if (src_hint and os.path.exists(src_hint)) else find_dylib(base)
    if src.startswith("/opt/homebrew/") or src.startswith("/usr/local/"):
        raise SystemExit(f"refusing to bundle host library outside recorded prefixes: {src}")
    dst = os.path.join(frameworks_dir, base)
    shutil.copy2(src, dst)
    thin_arm64(dst)
    new_id = f"@rpath/{base}"
    run(["install_name_tool", "-id", new_id, dst])
    staged_dylibs[base] = dst
    queue.append(("dylib", dst))
    return new_id

# Seed queue with SyncD, Qt plugins, and runtime-loaded OpenSSL dylibs.
syncd_bin = os.path.join(macos_dir, "nextcloud-mygo-syncd")
thin_arm64(syncd_bin)
queue.append(("exec", syncd_bin))

for plug_rel in ("tls/libqopensslbackend.dylib", "sqldrivers/libqsqlite.dylib"):
    plug = os.path.join(plugins_dir, plug_rel)
    thin_arm64(plug)
    run(["install_name_tool", "-id", f"@rpath/{os.path.basename(plug)}", plug])
    queue.append(("plugin", plug))

# Qt's OpenSSL TLS backend loads libssl.3.dylib and libcrypto.3.dylib via dlopen.
for rt in ("libssl.3.dylib", "libcrypto.3.dylib"):
    stage_dylib(rt)

fw_re = re.compile(r"(?:^|/)([^/]+\.framework)/(Versions/[^/]+/[^/]+)$")

while queue:
    kind, bin_path = queue.popleft()
    ensure_writable(bin_path)
    # Remove any build-tree/host rpaths and install clean bundle-relative ones.
    for rp in otool_rpaths(bin_path):
        run(["install_name_tool", "-delete_rpath", rp, bin_path])
    desired_rpath = {
        "exec": "@executable_path/../Frameworks",
        "plugin": "@loader_path/../../Frameworks",
        "dylib": "@loader_path",
        "framework": "@loader_path/../../..",
    }[kind]
    run(["install_name_tool", "-add_rpath", desired_rpath, bin_path])

    for dep in otool_deps(bin_path):
        if is_system(dep):
            continue
        # Skip self-ID entry (first line of otool -L for dylibs/frameworks).
        if kind in ("dylib", "plugin") and dep == f"@rpath/{os.path.basename(bin_path)}":
            continue
        m = fw_re.search(dep)
        if m:
            fw_name, rel_bin = m.group(1), m.group(2)
            if kind == "framework" and dep == f"@rpath/{fw_name}/{rel_bin}" and bin_path.endswith(f"/{fw_name}/{rel_bin}"):
                continue
            new_ref = stage_framework(fw_name, rel_bin)
            if dep != new_ref:
                run(["install_name_tool", "-change", dep, new_ref, bin_path])
            continue
        base = os.path.basename(dep)
        src_hint = dep if dep.startswith("/") and os.path.exists(dep) else None
        new_ref = stage_dylib(base, src_hint=src_hint)
        if dep != new_ref:
            run(["install_name_tool", "-change", dep, new_ref, bin_path])

print(f"bundled {len(staged_frameworks)} framework(s) and {len(staged_dylibs)} dylib(s)")
PY

# Write Contents/Resources/manifest.json using tools/pkg so protocol/Control schema match Windows.
"$TOOL" manifest -os darwin -arch "$PKG_ARCH" \
  -contract "$ROOT/protocol/contract.json" \
  -control "$ROOT/backend/control.cpp" \
  ${MANIFEST_FLAGS[@]+"${MANIFEST_FLAGS[@]}"} \
  -out "$RESOURCES/manifest.json"

# Code-sign inside-out: dylibs, plugins, frameworks, SyncD, then the outer .app bundle.
# Must happen before running bundled ARM64 Mach-O binaries after install_name_tool edits.
SIGN_ARGS=(--force --sign "$SIGN_IDENTITY")
if [[ "$PERSISTENT_SIGNED" -eq 0 ]]; then
  SIGN_ARGS+=(--timestamp=none)
fi

while IFS= read -r -d '' dylib; do
  codesign "${SIGN_ARGS[@]}" "$dylib"
done < <(find "$FRAMEWORKS" "$PLUGINS" -maxdepth 3 -type f -name '*.dylib' -print0)

for fw in "$FRAMEWORKS"/*.framework; do
  [[ -d "$fw" ]] || continue
  codesign "${SIGN_ARGS[@]}" "$fw"
done

codesign "${SIGN_ARGS[@]}" "$MACOS/nextcloud-mygo-syncd"
codesign "${SIGN_ARGS[@]}" "$APP"

codesign --verify --deep --strict --verbose=2 "$APP"
"$TOOL" check -os darwin -arch "$PKG_ARCH" "$APP"

# Verify staged SyncD --version agrees with manifest.json and runs from inside the signed bundle.
SELF_JSON="$("$MACOS/nextcloud-mygo-syncd" --version)"
python3 - "$RESOURCES/manifest.json" "$SELF_JSON" "$VERSION" "${TEST_VERSION:+1}" <<'PY'
import json, sys
m = json.load(open(sys.argv[1], encoding="utf-8"))
s = json.loads(sys.argv[2])
want_ver, is_test = sys.argv[3], bool(sys.argv[4])
if m["version"] != want_ver or s["version"] != want_ver or bool(m.get("testVersion")) != is_test:
    raise SystemExit(f"versions disagree: manifest {m['version']} (testVersion {m.get('testVersion')}), SyncD {s['version']}, want {want_ver}")
if (
    s["controlSchema"] != m["syncd"]["controlSchema"]
    or s["protocol"]["major"] != m["syncd"]["protocol"]["major"]
    or s["protocol"]["minor"] != m["syncd"]["protocol"]["minor"]
):
    raise SystemExit(f"SyncD reports schema {s['controlSchema']} protocol {s['protocol']}, manifest {m['syncd']}")
print(f"version {want_ver}: manifest and bundled SyncD --version agree")
PY

# Assemble DMG with Nextcloud MyGo.app and /Applications symlink.
DMG_STAGE="$WORK/dmg"
rm -rf "$DMG_STAGE"
mkdir -p "$DMG_STAGE"
cp -R "$APP" "$DMG_STAGE/"
ln -s /Applications "$DMG_STAGE/Applications"

DMG="$OUT/Nextcloud-MyGo-$NAME_VER-macos-$ARCH.dmg"
rm -f "$DMG"
hdiutil create -volname "Nextcloud MyGo" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG" >/dev/null
rm -rf "$DMG_STAGE"

# Optional Ed25519 signed macOS in-app update archive + update-darwin-arm64.json.
UPDATES="$OUT/update-macos-$ARCH$SUFFIX"
rm -rf "$UPDATES"
if [[ "$SIGNING_UPDATES" -eq 1 ]]; then
  "$TOOL" sign-update -os darwin -arch "$PKG_ARCH" -version "$VERSION" -setup "$APP" -key "$EFFECTIVE_PUBKEY" -out "$UPDATES"
else
  echo "MYGO_UPDATER_PRIVATE_KEY is not set: this package offers and publishes no updates"
fi

HASH="$(shasum -a 256 "$DMG" | awk '{print $1}')"
SIZE_MB="$(python3 -c 'import os,sys; print(f"{os.path.getsize(sys.argv[1])/(1024*1024):.1f}")' "$DMG")"
ELAPSED="$(python3 -c 'import sys,time; print(f"{time.time()-float(sys.argv[1]):.0f}")' "$START_TIME")"
echo "$DMG (${SIZE_MB} MB, sha256 $HASH) in ${ELAPSED}s"
