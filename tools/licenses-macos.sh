#!/usr/bin/env bash
# Assembles the license and notice bundle of one macOS package from what it was actually built with.
# Inputs: --syncd-build <dir> [--arch arm64] --out <dir> [--version <X.Y.Z>].
# Returns: <out>/LICENSE.txt (GPL-3.0, the product), THIRD_PARTY_NOTICES.md, SOURCE.txt (where the
#   corresponding source is) and licenses/: Nextcloud Desktop's COPYING and file-level LICENSES, the
#   native libraries' texts staged by tools/bootstrap-deps-macos.sh, and the Go toolchain's and every
#   linked Go module's license files.
# Side effects: writes only <out>; runs `go list` and `git`.
# Notes: fails when a dependency prefix carries no share/licenses or a linked Go module has no license
#   file, so a bundle is never silently incomplete.
set -euo pipefail

SYNCD_BUILD=""
ARCH="arm64"
OUT=""
VERSION=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --syncd-build) SYNCD_BUILD="${2:?missing value for --syncd-build}"; shift 2 ;;
    --arch) ARCH="${2:?missing value for --arch}"; shift 2 ;;
    --out) OUT="${2:?missing value for --out}"; shift 2 ;;
    --version) VERSION="${2:?missing value for --version}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

ARCH="$(printf '%s' "$ARCH" | tr '[:upper:]' '[:lower:]')"
if [[ "$ARCH" != "arm64" ]]; then
  echo "unsupported macOS architecture: $ARCH" >&2
  exit 2
fi
if [[ -z "$SYNCD_BUILD" || -z "$OUT" ]]; then
  echo "usage: licenses-macos.sh --syncd-build <dir> --out <dir> [--arch arm64] [--version X.Y.Z]" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "$VERSION" ]]; then
  VERSION="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$ROOT/mygo.json")"
fi

if [[ -d "$OUT" ]] && [[ -n "$(ls -A "$OUT")" ]]; then
  echo "$OUT is not empty" >&2
  exit 1
fi
mkdir -p "$OUT"
cp "$ROOT/LICENSE" "$OUT/LICENSE.txt"
cp "$ROOT/THIRD_PARTY_NOTICES.md" "$OUT/"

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

UPSTREAM="$(read_cache "$SYNCD_BUILD" SYNCD_UPSTREAM_BUILD)"
mkdir -p "$OUT/licenses/Nextcloud-Desktop"
cp "$ROOT/third_party/nextcloud/COPYING" "$OUT/licenses/Nextcloud-Desktop/"
cp -R "$ROOT/third_party/nextcloud/LICENSES" "$OUT/licenses/Nextcloud-Desktop/"

# Copy staged native + Qt license texts from the upstream build's dependency prefixes.
PREFIXES="$(read_cache "$UPSTREAM" CMAKE_PREFIX_PATH)"
FOUND_STAGED=0
IFS=';' read -r -a PREFIX_ARR <<< "$PREFIXES"
for ((i=1; i<${#PREFIX_ARR[@]}; i++)); do
  p="${PREFIX_ARR[$i]}"
  if [[ -n "$p" && -d "$p/share/licenses" ]]; then
    mkdir -p "$OUT/licenses"
    cp -R "$p/share/licenses/"* "$OUT/licenses/"
    FOUND_STAGED=1
  fi
done
if [[ "$FOUND_STAGED" -eq 0 ]]; then
  echo "No dependency prefix of $UPSTREAM has share/licenses: rebuild dependencies with tools/bootstrap-deps-macos.sh" >&2
  exit 1
fi

# Go: toolchain standard library and every module linked into the macOS UI.
GOROOT_DIR="$(GOOS=darwin GOARCH="$ARCH" go -C "$ROOT" env GOROOT)"
mkdir -p "$OUT/licenses/Go"
if [[ -f "$GOROOT_DIR/LICENSE" ]]; then
  cp "$GOROOT_DIR/LICENSE" "$OUT/licenses/Go/LICENSE"
elif [[ -f "$(dirname "$GOROOT_DIR")/LICENSE" ]]; then
  cp "$(dirname "$GOROOT_DIR")/LICENSE" "$OUT/licenses/Go/LICENSE"
else
  echo "Go LICENSE file not found in $GOROOT_DIR or its parent" >&2
  exit 1
fi

GO_LIST_FILE="$(mktemp)"
trap 'rm -f "$GO_LIST_FILE"' EXIT
GOOS=darwin GOARCH="$ARCH" go -C "$ROOT" list -deps \
  -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}}|{{.Dir}}{{end}}{{end}}|{{.Dir}}' \
  ./cmd/nextcloud-mygo > "$GO_LIST_FILE"

python3 - "$OUT/licenses/Go" "$GO_LIST_FILE" <<'PY'
import os, re, shutil, sys

out_base, list_file = sys.argv[1], sys.argv[2]
pat = re.compile(r"^(LICEN[CS]E|COPYING|NOTICE)(\..*)?$", re.IGNORECASE)
modules = {}
mod_dirs = {}

with open(list_file, encoding="utf-8") as fh:
    for raw in fh:
        line = raw.rstrip("\r\n")
        parts = line.split("|")
        if len(parts) != 3 or not parts[0]:
            continue
        mod, mod_dir, pkg_dir = parts
        mod_dirs.setdefault(mod, mod_dir)
        found = modules.setdefault(mod, set())
        for d in (mod_dir, pkg_dir):
            if not d or not os.path.isdir(d):
                continue
            for name in os.listdir(d):
                full = os.path.join(d, name)
                if os.path.isfile(full) and pat.match(name):
                    found.add(full)

for mod in sorted(modules):
    files = sorted(modules[mod])
    if not files:
        raise SystemExit(f"Go module {mod} has no license file")
    mod_dir = mod_dirs[mod]
    safe = re.sub(r"[\\/:@]", "_", mod)
    for f in files:
        rel = os.path.relpath(os.path.dirname(f), mod_dir)
        dst_dir = os.path.join(out_base, safe) if rel == "." else os.path.join(out_base, safe, rel)
        os.makedirs(dst_dir, exist_ok=True)
        shutil.copy2(f, os.path.join(dst_dir, os.path.basename(f)))
PY
rm -f "$GO_LIST_FILE"
trap - EXIT

# Corresponding source statement.
COMMIT="$(git -C "$ROOT" rev-parse HEAD)"
TAG="$(git -C "$ROOT" describe --tags --exact-match 2>/dev/null || true)"
python3 - "$ROOT/build-lock.json" "$OUT/SOURCE.txt" "$VERSION" "$(printf '%s' "$ARCH" | tr '[:lower:]' '[:upper:]')" "$COMMIT" "$TAG" <<'PY'
import json, sys

lock = json.load(open(sys.argv[1], encoding="utf-8"))
out_path, version, arch, commit, tag = sys.argv[2:7]
nc = lock["nextcloudDesktop"]
pd = lock["preparedDependencies"]

dep_lines = []
for name, v in pd.items():
    if name == "qt":
        continue
    shown = v.get("version") or f"tool {v.get('toolVersion', '')}"
    extra = ""
    if v.get("commit"):
        extra = f" (commit {v['commit']})"
    elif v.get("portVersion"):
        extra = f" (vcpkg port version {v['portVersion']})"
    dep_lines.append(f"  {name} {shown}{extra}")

tag_part = f"tag {tag}, " if tag else ""
text = f"""Nextcloud MyGo {version} for macOS {arch}: corresponding source

Nextcloud MyGo is free software under the GNU General Public License version 3 (LICENSE.txt). Its
complete corresponding source, including the scripts used to build this package, is the public
repository https://github.com/YuanZhe-99/Nextcloud-MyGo at {tag_part}commit {commit}.

It links Nextcloud Desktop {nc['tag']} (commit {nc['commit']}), the Git
submodule third_party/nextcloud, unmodified, with the patches in patches/nextcloud/ applied in the order
build-lock.json lists them ({len(nc['patches'])} patches). Nextcloud Desktop is GPL-2.0-or-later with other
file-level licenses (licenses/Nextcloud-Desktop).

Native libraries, built or fetched by tools/bootstrap-deps-macos.sh at exactly these versions:
  Qt {pd['qt']['version']} (official binaries from download.qt.io; LGPL-3.0, source at https://download.qt.io/official_releases/qt/)
{chr(10).join(dep_lines)}

Their license texts are in licenses/. Build steps: doc/en-us/development.md and doc/en-us/ci.md in the repository.
"""
with open(out_path, "w", encoding="utf-8") as f:
    f.write(text)
PY

COUNT="$(find "$OUT" -type f | wc -l | tr -d ' ')"
echo "$COUNT files in $OUT"
