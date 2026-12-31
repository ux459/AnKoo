#!/usr/bin/env python3
from hashlib import sha256
from pathlib import Path
import re
import sys
import tarfile
from zipfile import ZipFile


ROOTFS_ASSET = "assets/runtime/rootfs-arm64.tar"
CHECKSUM_ASSET = "assets/runtime/rootfs-arm64.sha256"
ROOTFS_VERSION = "ankoo-debian-trixie-arm64-v6"
NATIVE_LIBRARIES = (
    "libproot.so",
    "libproot-loader.so",
    "libtalloc.so",
    "libandroid-shmem.so",
)


def verify_apk(apk_path: Path) -> None:
    with ZipFile(apk_path) as apk:
        names = set(apk.namelist())
        if ROOTFS_ASSET not in names or CHECKSUM_ASSET not in names:
            raise ValueError("APK does not contain the expected uncompressed Debian rootfs assets.")
        if "assets/runtime/rootfs-arm64.tar.gz" in names:
            raise ValueError("APK rootfs asset still uses the .gz suffix that Android packaging rewrites.")

        checksum_text = apk.read(CHECKSUM_ASSET).decode("ascii")
        expected = checksum_text.split(maxsplit=1)[0]
        if not re.fullmatch(r"[0-9a-f]{64}", expected):
            raise ValueError("APK rootfs checksum asset is invalid.")

        digest = sha256()
        with apk.open(ROOTFS_ASSET) as rootfs:
            for chunk in iter(lambda: rootfs.read(1024 * 1024), b""):
                digest.update(chunk)
        if digest.hexdigest() != expected:
            raise ValueError("APK rootfs does not match its embedded SHA-256 checksum.")

        with apk.open(ROOTFS_ASSET) as rootfs:
            with tarfile.open(fileobj=rootfs, mode="r:") as archive:
                members = archive.getmembers()
                for entry in members:
                    if entry.isdev():
                        raise ValueError(
                            f"APK rootfs contains a device node Android cannot extract: {entry.name}"
                        )
                    if entry.islnk():
                        raise ValueError(
                            f"APK rootfs contains a hard link Android cannot extract: {entry.name}"
                        )
                marker_entry = next(
                    (
                        entry
                        for entry in members
                        if entry.name.removeprefix("./") == "etc/ankoo-release"
                    ),
                    None,
                )
                marker = archive.extractfile(marker_entry) if marker_entry else None
                if marker is None or ROOTFS_VERSION not in marker.read().decode("utf-8"):
                    raise ValueError("APK rootfs is missing the expected AnKoo release marker.")

                present = {entry.name.removeprefix("./") for entry in members}
                expected = {
                    "usr/local/bin/alsd": "Agent Local Service",
                    "usr/local/bin/alsc": "ALS client",
                    "root/recipes/dev-tools.yaml": "example recipe",
                }
                missing = sorted(name for name in expected if name not in present)
                if missing:
                    raise ValueError(
                        "APK rootfs is missing: "
                        + ", ".join(f"{name} ({expected[name]})" for name in missing)
                    )

        for library in NATIVE_LIBRARIES:
            if f"lib/arm64-v8a/{library}" not in names:
                raise ValueError(f"APK is missing ARM64 runtime library {library}.")


if __name__ == "__main__":
    try:
        verify_apk(Path(sys.argv[1]))
    except (IndexError, OSError, ValueError, tarfile.TarError) as error:
        raise SystemExit(f"APK runtime verification failed: {error}") from error
    print("APK contains a checksum-valid Debian rootfs and the ARM64 PRoot libraries.")
