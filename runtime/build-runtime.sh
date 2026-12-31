#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${RUNTIME_OUT:-$ROOT/runtime/out/runtime-assets}"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/ankoo-runtime.XXXXXX")"
ROOTFS="$WORK/rootfs"
DEBS="$WORK/termux-debs"
TERMUX_REPO="https://packages.termux.dev/apt/termux-main"
SUITE="trixie"
ROOTFS_VERSION="ankoo-debian-trixie-arm64-v6"
PROOT_VERSION="5.1.107.106"
TALLOC_VERSION="2.6.0"
SHMEM_VERSION="0.7"
PROOT_SOURCE_SHA256="e2c0731f03a8b8812217dd51a08e3cb88586ce96d461d1fd2789050509403cda"
SOURCE_DATE_EPOCH="1767225600"

cleanup() {
  sudo rm -rf -- "$WORK"
}
trap cleanup EXIT

die() {
  printf 'runtime build error: %s\n' "$*" >&2
  exit 1
}

need_command() {
  command -v "$1" >/dev/null 2>&1 || die "missing command: $1"
}

for command in curl sha256sum dpkg-deb debootstrap tar gzip python3 readelf go; do
  need_command "$command"
done

case "$(uname -m)" in
  aarch64|arm64) ;;
  *) die "build the arm64 rootfs on an ARM64 Linux host (found $(uname -m))" ;;
esac

mkdir -p "$OUT" "$DEBS"

packages_index="$DEBS/Packages-aarch64"
curl --fail --location --retry 3 --connect-timeout 20 \
  "$TERMUX_REPO/dists/stable/main/binary-aarch64/Packages" \
  --output "$packages_index" \
  || die "could not download the Termux ARM64 package index"

fetch_deb() {
  local package="$1" version="$2" record filename expected file destination actual
  record="$(python3 - "$packages_index" "$package" "$version" <<'PY'
from pathlib import Path
import re
import sys

index, package, version = sys.argv[1:]
matches = []
for paragraph in Path(index).read_text().split("\n\n"):
    fields = {}
    for line in paragraph.splitlines():
        if line and not line[0].isspace() and ": " in line:
            key, value = line.split(": ", 1)
            fields[key] = value
    if fields.get("Package") == package and fields.get("Version") == version:
        matches.append(fields)

if len(matches) != 1:
    raise SystemExit(f"Termux index must contain exactly one {package} {version} entry")
entry = matches[0]
filename = entry.get("Filename", "")
digest = entry.get("SHA256", "")
if not filename.startswith("pool/") or ".." in Path(filename).parts:
    raise SystemExit(f"invalid Termux package path for {package} {version}")
if not re.fullmatch(r"[0-9a-f]{64}", digest):
    raise SystemExit(f"invalid Termux package SHA-256 for {package} {version}")
print(f"{filename}\t{digest}")
PY
  )" || die "could not resolve $package $version from the Termux package index"
  IFS=$'\t' read -r filename expected <<<"$record"
  file="${filename##*/}"
  destination="$DEBS/$file"
  curl --fail --location --retry 3 --connect-timeout 20 \
    "$TERMUX_REPO/$filename" \
    --output "$destination" \
    || die "could not download $package $version from Termux"
  actual="$(sha256sum "$destination" | cut -d ' ' -f 1)" \
    || die "could not checksum $file"
  [[ "$actual" == "$expected" ]] || die "SHA-256 mismatch for $file"
  printf '%s' "$destination"
}

proot_deb="$(fetch_deb proot "$PROOT_VERSION")"
talloc_deb="$(fetch_deb libtalloc "$TALLOC_VERSION")"
shmem_deb="$(fetch_deb libandroid-shmem "$SHMEM_VERSION")"
proot_source="$DEBS/proot-v$PROOT_VERSION.zip"
curl --fail --location --retry 3 --connect-timeout 20 \
  "https://github.com/termux/proot/archive/v$PROOT_VERSION.zip" \
  --output "$proot_source"
actual_source_sha="$(sha256sum "$proot_source" | cut -d ' ' -f 1)"
[[ "$actual_source_sha" == "$PROOT_SOURCE_SHA256" ]] || die "PRoot source SHA-256 mismatch"

sudo debootstrap \
  --arch=arm64 \
  --variant=minbase \
  --include=ca-certificates,curl,less,locales,nano,procps \
  "$SUITE" "$ROOTFS" https://deb.debian.org/debian

sudo mkdir -p "$ROOTFS/etc/apt/apt.conf.d" "$ROOTFS/etc/profile.d" \
  "$ROOTFS/usr/local/bin" "$ROOTFS/root/workspace" "$ROOTFS/tmp"
sudo chmod 1777 "$ROOTFS/tmp"
sudo tee "$ROOTFS/etc/apt/apt.conf.d/99ankoo-proot" >/dev/null <<'EOF'
APT::Sandbox::User "root";
Acquire::Retries "3";
EOF
sudo tee "$ROOTFS/etc/hostname" >/dev/null <<'EOF'
ankoo
EOF
sudo tee "$ROOTFS/etc/hosts" >/dev/null <<'EOF'
127.0.0.1 localhost ankoo
::1 localhost
EOF
sudo tee "$ROOTFS/etc/issue" >/dev/null <<'EOF'
AnKooOS \n \l
EOF
sudo tee "$ROOTFS/etc/issue.net" >/dev/null <<'EOF'
AnKooOS
EOF
sudo tee "$ROOTFS/etc/motd" >/dev/null <<'EOF'
  AnKooOS · Linux on your droid!
  输入 ankoo 查看系统信息，使用 apt 安装软件。
EOF
sudo tee "$ROOTFS/etc/profile.d/ankoo.sh" >/dev/null <<'EOF'
export HOME="${HOME:-/root}"
export TERM="${TERM:-xterm-256color}"
export LANG="${LANG:-C.UTF-8}"
export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
export EDITOR="${EDITOR:-nano}"
alias ll='ls -alF'
alias la='ls -A'
if [ -n "${PS1-}" ]; then
  export PS1='\[\e[38;5;79m\]ankoo\[\e[0m\]:\[\e[38;5;111m\]\w\[\e[0m\]\$ '
  if [ -z "${ANKOO_QUIET-}" ]; then
    printf '\n  \033[38;5;79mAnKooOS\033[0m · Linux on your droid!\n'
    printf '  Debian %s · arm64 · 输入 \033[1mankoo\033[0m 查看系统信息\n\n' "$(. /etc/os-release 2>/dev/null && printf '%s' "${VERSION_CODENAME:-trixie}")"
  fi
fi
EOF
sudo tee -a "$ROOTFS/etc/bash.bashrc" >/dev/null <<'EOF'

# AnKooOS interactive prompt
if [ -n "${PS1-}" ]; then
  PS1='\[\e[38;5;79m\]ankoo\[\e[0m\]:\[\e[38;5;111m\]\w\[\e[0m\]\$ '
fi
EOF
sudo tee "$ROOTFS/usr/local/bin/ankoo" >/dev/null <<'EOF'
#!/bin/sh
# AnKooOS system summary
. /etc/os-release 2>/dev/null || true
rootfs=""
[ -r /etc/ankoo-release ] && rootfs="$(sed -n 's/^Rootfs: //p' /etc/ankoo-release)"
packages="$(dpkg-query -f '.\n' -W 2>/dev/null | wc -l)"
disk="$(df -h / 2>/dev/null | awk 'NR==2 {print $3 " / " $2 " (" $5 ")"}')"
printf '\n  \033[38;5;79m%s\033[0m\n' "${PRETTY_NAME:-AnKooOS}"
[ -n "$rootfs" ] && printf '  Rootfs    %s\n' "$rootfs"
printf '  Arch      %s\n' "$(uname -m)"
printf '  Disk      %s\n' "${disk:-unknown}"
printf '  Packages  %s\n' "${packages:-0}"
printf '  Sources   %s\n\n' "$(grep -m1 -E '^deb ' /etc/apt/sources.list 2>/dev/null | cut -d' ' -f2)"
EOF
sudo chmod 0755 "$ROOTFS/usr/local/bin/ankoo"

# Build the Agent Local Service for the runtime ABI and ship a tiny client for
# manual checks from inside the terminal.
(cd "$ROOT/services/als" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$WORK/alsd" .)
sudo install -m 0755 "$WORK/alsd" "$ROOTFS/usr/local/bin/alsd"
sudo tee "$ROOTFS/usr/local/bin/alsc" >/dev/null <<'EOF'
#!/bin/sh
# AnKooOS ALS client:
#   alsc [status|approvals|audit|recipes]
#   alsc recipe-lock  /root/recipes/NAME.yaml
#   alsc recipe-apply /root/recipes/NAME.yaml
state="${ALS_STATE_DIR:-/root/.als}"
endpoint="$state/endpoint.json"
if [ ! -r "$endpoint" ]; then
  echo "alsd is not running; open Environment status in the AnKoo app first" >&2
  exit 1
fi
port="$(sed -n 's/.*"port":\([0-9][0-9]*\).*/\1/p' "$endpoint")"
token="$(sed -n 's/.*"token":"\([^"]*\)".*/\1/p' "$endpoint")"
if [ -z "$port" ] || [ -z "$token" ]; then
  echo "cannot read the alsd endpoint" >&2
  exit 1
fi
base="http://127.0.0.1:$port/v1"
auth="Authorization: Bearer $token"
action="${1:-status}"
case "$action" in
  recipe-lock|recipe-apply)
    file="${2-}"
    case "$file" in
      ""|*[!A-Za-z0-9._/-]*)
        echo "usage: alsc $action /root/recipes/NAME.yaml" >&2
        exit 2
        ;;
    esac
    exec curl -sS -X POST -H "$auth" -H "Content-Type: application/json" \
      -d "{\"path\":\"$file\"}" "$base/recipes/${action#recipe-}"
    ;;
esac
exec curl -sS -H "$auth" "$base/$action"
EOF
sudo chmod 0755 "$ROOTFS/usr/local/bin/alsc"
sudo mkdir -p "$ROOTFS/root/recipes"
sudo tee "$ROOTFS/root/recipes/dev-tools.yaml" >/dev/null <<'EOF'
# AnKoo recipe v0: copy this file, edit it, then apply it from Recipes.
name: dev-tools
version: 1
description: Small command line toolbox for AnKooOS
packages:
  - git
  - curl
  - jq
  - ripgrep
setup:
  - git config --global init.defaultBranch main
start: bash
EOF
if [ -f "$ROOTFS/etc/apt/sources.list" ]; then
  sudo sed -i '1i # AnKooOS package sources (Debian trixie)' "$ROOTFS/etc/apt/sources.list"
fi
sudo tee "$ROOTFS/etc/resolv.conf" >/dev/null <<'EOF'
nameserver 223.5.5.5
nameserver 1.1.1.1
options timeout:2 attempts:2
EOF
sudo tee "$ROOTFS/etc/ankoo-release" >/dev/null <<EOF
AnKooOS
Rootfs: $ROOTFS_VERSION
Base: Debian $SUITE (arm64)
Channel: technical preview
EOF
sudo tee "$ROOTFS/etc/os-release" >/dev/null <<EOF
PRETTY_NAME="AnKooOS (Debian $SUITE)"
NAME="AnKooOS"
VERSION="0.1 technical preview"
VERSION_CODENAME=$SUITE
ID=ankoo
ID_LIKE=debian
HOME_URL="https://github.com/ux459/AnKoo"
BUG_REPORT_URL="https://github.com/ux459/AnKoo/issues"
EOF

# Android apps extract the image without root, so device nodes and hard links
# cannot be created. Empty mount points are recreated below and PRoot binds the
# host /dev, /proc and /sys over them at runtime.
sudo rm -rf -- "$ROOTFS/dev" "$ROOTFS/proc" "$ROOTFS/sys" "$ROOTFS/run"
sudo mkdir -p "$ROOTFS/dev" "$ROOTFS/proc" "$ROOTFS/sys" "$ROOTFS/run"

archive="$OUT/rootfs-arm64.tar.gz"
sudo tar \
  --format=gnu \
  --sort=name \
  --numeric-owner \
  --owner=0 \
  --group=0 \
  --mtime="@$SOURCE_DATE_EPOCH" \
  --hard-dereference \
  --exclude=./dev/* \
  --exclude=./proc/* \
  --exclude=./sys/* \
  --exclude=./run/* \
  -C "$ROOTFS" \
  -cf - . | gzip -n -9 >"$archive"
sha256sum "$archive" >"$OUT/rootfs-arm64.sha256"

package_root="$WORK/package-root"
for package in "$proot_deb" "$talloc_deb" "$shmem_deb"; do
  dpkg-deb -x "$package" "$package_root"
done

termux_prefix="$package_root/data/data/com.termux/files/usr"
native_dir="$OUT/jniLibs/arm64-v8a"
mkdir -p "$native_dir" "$OUT/licenses"
cp "$termux_prefix/bin/proot" "$native_dir/libproot.so"
cp "$termux_prefix/libexec/proot/loader" "$native_dir/libproot-loader.so"
cp "$termux_prefix/lib/libtalloc.so.$TALLOC_VERSION" "$native_dir/libtalloc.so"
cp "$termux_prefix/lib/libandroid-shmem.so" "$native_dir/libandroid-shmem.so"
chmod 0755 "$native_dir"/*.so

python3 - "$native_dir/libproot.so" "$native_dir/libtalloc.so" <<'PY'
from pathlib import Path
import sys

old = b"libtalloc.so.2"
new = b"libtalloc.so"
for name in sys.argv[1:]:
    path = Path(name)
    data = path.read_bytes()
    if data.count(old) != 1:
        raise SystemExit(f"expected one {old.decode()} entry in {path}")
    path.write_bytes(data.replace(old, new + b"\0" * (len(old) - len(new)), 1))
PY

cp "$package_root/data/data/com.termux/files/usr/share/doc/libandroid-shmem/copyright" \
  "$OUT/licenses/libandroid-shmem-copyright.txt"
sed -n '1,/\*\//p' "$termux_prefix/include/talloc.h" >"$OUT/licenses/libtalloc-notice.txt"
python3 - "$proot_source" "$OUT/licenses/proot-COPYING.txt" <<'PY'
from pathlib import Path
import sys
import zipfile

with zipfile.ZipFile(sys.argv[1]) as archive:
    copying = [
        name for name in archive.namelist()
        if name.endswith("/COPYING") and name.count("/") == 1
    ]
    if len(copying) != 1:
        raise SystemExit("could not identify PRoot's COPYING file")
    Path(sys.argv[2]).write_bytes(archive.read(copying[0]))
PY

for library in "$native_dir"/*.so; do
  readelf -h "$library" | grep -q 'AArch64' || die "unexpected ABI in $library"
done
readelf -d "$native_dir/libproot.so" | grep -q 'Shared library: \[libtalloc.so\]' \
  || die "PRoot is not linked to the packaged libtalloc.so"
[[ -x "$native_dir/libproot.so" && -f "$native_dir/libproot-loader.so" ]] \
  || die "Termux PRoot runtime files are incomplete"

python3 - "$OUT" "$ROOTFS_VERSION" "$PROOT_VERSION" "$TALLOC_VERSION" "$SHMEM_VERSION" <<'PY'
import hashlib
import json
from pathlib import Path
import sys

out = Path(sys.argv[1])
rootfs_version, proot_version, talloc_version, shmem_version = sys.argv[2:]
archive = out / "rootfs-arm64.tar.gz"
manifest = {
    "schema": 1,
    "rootfsVersion": rootfs_version,
    "debianSuite": "trixie",
    "abi": "arm64-v8a",
    "rootfsSha256": hashlib.sha256(archive.read_bytes()).hexdigest(),
    "termuxPackages": {
        "proot": proot_version,
        "libtalloc": talloc_version,
        "libandroid-shmem": shmem_version,
    },
}
(out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
PY

printf 'Built AnKoo runtime assets in %s\n' "$OUT"
