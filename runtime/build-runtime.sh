#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${RUNTIME_OUT:-$ROOT/runtime/out/runtime-assets}"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/ankoo-runtime.XXXXXX")"
ROOTFS="$WORK/rootfs"
DEBS="$WORK/termux-debs"
TERMUX_REPO="https://packages.termux.dev/apt/termux-main"
SUITE="trixie"
ROOTFS_VERSION="ankoo-debian-trixie-arm64-v1"
PROOT_VERSION="5.1.107.105"
TALLOC_VERSION="2.6.0"
SHMEM_VERSION="0.7"
PROOT_SHA256="da329490a50b9708d3be17357013cb3cd1c20b84c1849b51d437cb19ea2b1439"
TALLOC_SHA256="9e1a28ccd53d96cf3f45ee51275f006f642cada4ee551dc38a1a96d4978d753d"
SHMEM_SHA256="0da3a24d558b93c92bcf8d611e0826a99ff96e396b148e6cdf33b47c47c57ff6"
PROOT_SOURCE_SHA256="d41ccba799f2998b19f13b89cf1bcc756cdd1f264f8d74f41fbf6bcf77990971"
SOURCE_DATE_EPOCH="1767225600"

cleanup() {
  rm -rf -- "$WORK"
}
trap cleanup EXIT

die() {
  printf 'runtime build error: %s\n' "$*" >&2
  exit 1
}

need_command() {
  command -v "$1" >/dev/null 2>&1 || die "missing command: $1"
}

for command in curl sha256sum dpkg-deb debootstrap tar gzip python3 readelf; do
  need_command "$command"
done

case "$(uname -m)" in
  aarch64|arm64) ;;
  *) die "build the arm64 rootfs on an ARM64 Linux host (found $(uname -m))" ;;
esac

mkdir -p "$OUT" "$DEBS"

fetch_deb() {
  local package="$1" version="$2" pool="$3" expected="$4"
  local file="${package}_${version}_aarch64.deb"
  local destination="$DEBS/$file"
  curl --fail --location --retry 3 --connect-timeout 20 \
    "$TERMUX_REPO/pool/main/$pool/$package/$file" \
    --output "$destination"
  local actual
  actual="$(sha256sum "$destination" | cut -d ' ' -f 1)"
  [[ "$actual" == "$expected" ]] || die "SHA-256 mismatch for $file"
  printf '%s' "$destination"
}

proot_deb="$(fetch_deb proot "$PROOT_VERSION" p "$PROOT_SHA256")"
talloc_deb="$(fetch_deb libtalloc "$TALLOC_VERSION" libt "$TALLOC_SHA256")"
shmem_deb="$(fetch_deb libandroid-shmem "$SHMEM_VERSION" liba "$SHMEM_SHA256")"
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
  "$ROOTFS/root/workspace" "$ROOTFS/tmp"
sudo chmod 1777 "$ROOTFS/tmp"
sudo tee "$ROOTFS/etc/apt/apt.conf.d/99ankoo-proot" >/dev/null <<'EOF'
APT::Sandbox::User "root";
Acquire::Retries "3";
EOF
sudo tee "$ROOTFS/etc/profile.d/ankoo.sh" >/dev/null <<'EOF'
export HOME="${HOME:-/root}"
export TERM="${TERM:-xterm-256color}"
export LANG="${LANG:-C.UTF-8}"
export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
EOF
sudo tee "$ROOTFS/etc/resolv.conf" >/dev/null <<'EOF'
nameserver 223.5.5.5
nameserver 1.1.1.1
options timeout:2 attempts:2
EOF
sudo tee "$ROOTFS/etc/ankoo-release" >/dev/null <<EOF
AnKoo Linux
Rootfs: $ROOTFS_VERSION
Base: Debian $SUITE (arm64)
EOF
sudo tee "$ROOTFS/etc/os-release" >/dev/null <<EOF
PRETTY_NAME="AnKoo Linux (Debian $SUITE)"
NAME="AnKoo Linux"
ID=debian
ID_LIKE=debian
VERSION_CODENAME=$SUITE
EOF

archive="$OUT/rootfs-arm64.tar.gz"
sudo tar \
  --format=gnu \
  --sort=name \
  --numeric-owner \
  --owner=0 \
  --group=0 \
  --mtime="@$SOURCE_DATE_EPOCH" \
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
