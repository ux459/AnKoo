#!/usr/bin/env python3
from pathlib import Path
import re
import shutil
import sys


ROOT = Path(__file__).resolve().parents[1]
APP = ROOT / "app"
ANDROID = APP / "android"
RUNTIME_ASSETS = ROOT / "runtime" / "out" / "runtime-assets"


def copy_file(source: Path, target: Path) -> None:
    if not source.is_file():
        raise FileNotFoundError(f"Required build input is missing: {source}")
    target.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(source, target)


def main() -> int:
    if not (ANDROID / "app" / "build.gradle.kts").is_file():
        print(
            "Android scaffolding is missing; run `cd app && flutter create "
            "--platforms=android --org com.ux459 --project-name ankoo .` first.",
            file=sys.stderr,
        )
        return 1

    copy_file(
        APP / "native" / "android" / "MainActivity.kt",
        ANDROID / "app" / "src" / "main" / "kotlin" / "com" / "ux459" / "ankoo" / "MainActivity.kt",
    )
    copy_file(
        APP / "native" / "android" / "AndroidManifest.xml",
        ANDROID / "app" / "src" / "main" / "AndroidManifest.xml",
    )

    gradle_file = ANDROID / "app" / "build.gradle.kts"
    gradle_text = gradle_file.read_text(encoding="utf-8")
    gradle_text, replacements = re.subn(
        r"(?m)^(\s*)minSdk\s*=\s*flutter\.minSdkVersion\s*$",
        r"\g<1>minSdk = 31",
        gradle_text,
        count=1,
    )
    if replacements != 1:
        raise RuntimeError("Could not set the Android 12 minimum SDK in app/build.gradle.kts.")
    gradle_text, replacements = re.subn(
        r"(?m)^(\s*)ndkVersion\s*=\s*flutter\.ndkVersion\s*$",
        r"\g<1>ndkVersion = flutter.ndkVersion\n\n"
        r"\g<1>packaging {\n"
        r"\g<1>    jniLibs {\n"
        r"\g<1>        useLegacyPackaging = true\n"
        r"\g<1>    }\n"
        r"\g<1>}",
        gradle_text,
        count=1,
    )
    if replacements != 1:
        raise RuntimeError("Could not configure Android native library extraction.")
    gradle_file.write_text(gradle_text, encoding="utf-8")

    copy_file(
        RUNTIME_ASSETS / "rootfs-arm64.tar.gz",
        ANDROID / "app" / "src" / "main" / "assets" / "runtime" / "rootfs-arm64.tar.gz",
    )
    copy_file(
        RUNTIME_ASSETS / "rootfs-arm64.sha256",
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

    print("Prepared Android host, Debian image, and Termux PRoot libraries.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
