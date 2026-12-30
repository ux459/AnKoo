#!/usr/bin/env python3
from pathlib import Path
import gzip
import hashlib
import re
import shutil
import sys


ROOT = Path(__file__).resolve().parents[1]
APP = ROOT / "app"
ANDROID = APP / "android"
NATIVE = APP / "native" / "android"
RUNTIME_ASSETS = ROOT / "runtime" / "out" / "runtime-assets"

SIGNING_KEYSTORE = "ankoo-preview.p12"
SIGNING_ALIAS = "ankoo-preview"
SIGNING_PASSWORD = "ankoo-preview"


def copy_file(source: Path, target: Path) -> None:
    if not source.is_file():
        raise FileNotFoundError(f"Required build input is missing: {source}")
    target.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(source, target)


def copy_tree(source: Path, target: Path) -> None:
    if not source.is_dir():
        raise FileNotFoundError(f"Required build directory is missing: {source}")
    target.mkdir(parents=True, exist_ok=True)
    shutil.copytree(source, target, dirs_exist_ok=True)


def prepare_rootfs_asset(
    source: Path,
    source_checksum: Path,
    target: Path,
    target_checksum: Path,
) -> None:
    expected_source_hash = source_checksum.read_text(encoding="utf-8").split(maxsplit=1)[0]
    if not re.fullmatch(r"[0-9a-f]{64}", expected_source_hash):
        raise ValueError(f"Invalid rootfs source checksum in {source_checksum}")

    source_hash = hashlib.sha256()
    with source.open("rb") as archive:
        for chunk in iter(lambda: archive.read(1024 * 1024), b""):
            source_hash.update(chunk)
    if source_hash.hexdigest() != expected_source_hash:
        raise ValueError(f"Rootfs archive checksum mismatch: {source}")

    target.parent.mkdir(parents=True, exist_ok=True)
    target_hash = hashlib.sha256()
    with gzip.open(source, "rb") as compressed, target.open("wb") as unpacked:
        for chunk in iter(lambda: compressed.read(1024 * 1024), b""):
            target_hash.update(chunk)
            unpacked.write(chunk)
    target_checksum.write_text(
        f"{target_hash.hexdigest()}  {target.name}\n",
        encoding="ascii",
    )


def configure_gradle_text(text: str) -> str:
    if not re.search(r"(?m)^[ \t]*minSdk[ \t]*=[ \t]*31[ \t]*$", text):
        text, replacements = re.subn(
            r"(?m)^([ \t]*)minSdk[ \t]*=[ \t]*flutter\.minSdkVersion[ \t]*$",
            r"\g<1>minSdk = 31",
            text,
            count=1,
        )
        if replacements != 1:
            raise RuntimeError(
                "Could not set the Android 12 minimum SDK in app/build.gradle.kts."
            )

    if "useLegacyPackaging" not in text:
        text, replacements = re.subn(
            r"(?m)^([ \t]*)ndkVersion[ \t]*=[ \t]*flutter\.ndkVersion[ \t]*$",
            r"\g<1>ndkVersion = flutter.ndkVersion\n\n"
            r"\g<1>packaging {\n"
            r"\g<1>    jniLibs {\n"
            r"\g<1>        useLegacyPackaging = true\n"
            r"\g<1>    }\n"
            r"\g<1>}",
            text,
            count=1,
        )
        if replacements != 1:
            raise RuntimeError("Could not configure Android native library extraction.")

    if "ankooPreview" not in text:
        text = _inject_signing_config(text)
    return text


def _inject_signing_config(text: str) -> str:
    match = re.search(r"(?m)^([ \t]*)buildTypes[ \t]*\{[ \t]*$", text)
    if match is None:
        raise RuntimeError("Could not locate buildTypes in app/build.gradle.kts.")
    indent = match.group(1)
    inner = indent + "    "
    signing_configs = (
        f"{indent}signingConfigs {{\n"
        f'{inner}create("ankooPreview") {{\n'
        f'{inner}    storeFile = file("{SIGNING_KEYSTORE}")\n'
        f'{inner}    storePassword = "{SIGNING_PASSWORD}"\n'
        f'{inner}    keyAlias = "{SIGNING_ALIAS}"\n'
        f'{inner}    keyPassword = "{SIGNING_PASSWORD}"\n'
        f"{inner}}}\n"
        f"{indent}}}\n\n"
    )
    debug_build_type = (
        f"{indent}buildTypes {{\n"
        f"{inner}debug {{\n"
        f'{inner}    signingConfig = signingConfigs.getByName("ankooPreview")\n'
        f"{inner}}}\n"
    )
    text = text[: match.start()] + signing_configs + debug_build_type + text[match.end() :]
    return re.sub(
        r'signingConfig = signingConfigs\.getByName\("debug"\)',
        'signingConfig = signingConfigs.getByName("ankooPreview")',
        text,
    )


def main() -> int:
    if not (ANDROID / "app" / "build.gradle.kts").is_file():
        print(
            "Android scaffolding is missing; run `cd app && flutter create "
            "--platforms=android --org com.ux459 --project-name ankoo .` first.",
            file=sys.stderr,
        )
        return 1

    copy_file(
        NATIVE / "MainActivity.kt",
        ANDROID / "app" / "src" / "main" / "kotlin" / "com" / "ux459" / "ankoo" / "MainActivity.kt",
    )
    copy_file(
        NATIVE / "AnkooService.kt",
        ANDROID / "app" / "src" / "main" / "kotlin" / "com" / "ux459" / "ankoo" / "AnkooService.kt",
    )
    copy_file(
        NATIVE / "AndroidManifest.xml",
        ANDROID / "app" / "src" / "main" / "AndroidManifest.xml",
    )
    copy_tree(
        NATIVE / "res",
        ANDROID / "app" / "src" / "main" / "res",
    )
    copy_file(
        NATIVE / "signing" / SIGNING_KEYSTORE,
        ANDROID / "app" / SIGNING_KEYSTORE,
    )

    gradle_file = ANDROID / "app" / "build.gradle.kts"
    gradle_file.write_text(
        configure_gradle_text(gradle_file.read_text(encoding="utf-8")),
        encoding="utf-8",
    )

    prepare_rootfs_asset(
        RUNTIME_ASSETS / "rootfs-arm64.tar.gz",
        RUNTIME_ASSETS / "rootfs-arm64.sha256",
        ANDROID / "app" / "src" / "main" / "assets" / "runtime" / "rootfs-arm64.tar",
        ANDROID / "app" / "src" / "main" / "assets" / "runtime" / "rootfs-arm64.sha256",
    )

    native_source = RUNTIME_ASSETS / "jniLibs" / "arm64-v8a"
    native_target = ANDROID / "app" / "src" / "main" / "jniLibs" / "arm64-v8a"
    native_target.mkdir(parents=True, exist_ok=True)
    for name in ("libproot.so", "libproot-loader.so", "libtalloc.so", "libandroid-shmem.so"):
        copy_file(native_source / name, native_target / name)

    licenses = RUNTIME_ASSETS / "licenses"
    if licenses.is_dir():
        shutil.copytree(
            licenses,
            ANDROID / "app" / "src" / "main" / "assets" / "runtime" / "licenses",
            dirs_exist_ok=True,
        )

    print("Prepared Android host, launcher icon, preview signing key, Debian image, and PRoot libraries.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
