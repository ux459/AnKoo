<div align="center">
  <img src="docs/assets/hero.svg" alt="AnKoo — A little Linux. A lot of possibility." width="100%">
  <br>
  <a href="docs/assets/ankoo-logo.svg"><img src="docs/assets/ankoo-logo.svg" alt="AnKoo logo" width="72"></a>
  <p><strong>Debian in your pocket, built for Android.</strong></p>
  <p><a href="README.zh.md">简体中文</a></p>
  <p><a href="https://github.com/ux459/AnKoo/releases">Download the technical preview · 下载技术预览版</a></p>
  <p>
    <a href="#about-ankoo">About</a> ·
    <a href="#first-milestone">Milestone</a> ·
    <a href="#build-from-source">Build</a> ·
    <a href="#versioning-and-releases">Releases</a>
  </p>
  <p>
    <a href="https://github.com/ux459/AnKoo/actions/workflows/build.yml"><img src="https://github.com/ux459/AnKoo/actions/workflows/build.yml/badge.svg" alt="Build workflow"></a>
    <img src="https://img.shields.io/badge/platform-Android%2012%2B-62D6A8?style=flat&logo=android&logoColor=white" alt="Android 12 and newer">
    <img src="https://img.shields.io/badge/architecture-arm64--v8a-54B8D9?style=flat" alt="arm64-v8a">
    <img src="https://img.shields.io/badge/app%20UI-English%20%7C%20Chinese-B8FFE0?style=flat" alt="English and Chinese app UI">
  </p>
</div>

<br>

## About AnKoo

AnKoo is an early-stage, Debian-based Linux environment for Android phones. It
combines a customized Debian root filesystem, Termux PRoot, and a Flutter host
app to bring a familiar Linux shell to mobile.

The first milestone is focused on one thing: **install, start offline, and get
to a working shell**. The APK bundles the ARM64 root filesystem; first launch
verifies and extracts it into app-private storage. The base tools are available
offline; refreshing package indexes and installing packages with `apt` require
network access.

> **Status:** early development. The first-launch runtime and terminal are
> assembled and CI-tested; device behavior still needs validation on Android
> hardware. PRoot provides a userspace environment, **not a security boundary**.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## What we're building

| Today | Next |
| --- | --- |
| Bundled Debian Trixie ARM64 rootfs | ALS local bridge for app capabilities |
| First-launch checksum and extraction | Optional Git, SSH, XFCE, VNC and noVNC plugins |
| Flutter terminal with English and Chinese UI | Plugin manager, themes, and richer terminal UI |

The plugin ecosystem, ALS/MCP integration, Shizuku capabilities, and desktop
tools are **planned**, not yet available in this milestone.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="first-milestone"></a>

## First milestone

1. Build a Debian Trixie ARM64 root filesystem and package the pinned Termux
   PRoot runtime.
2. Bundle both in an Android APK for Android 12+ (`arm64-v8a`).
3. On first launch, verify the rootfs checksum, extract it, and open an
   interactive terminal.

## Build from source

The rootfs builder requires an **ARM64 Linux host** with `debootstrap`,
`dpkg-dev`, `curl`, and `readelf`. The APK build requires Flutter stable and
the Android SDK; GitHub Actions runs the Android build on Linux x64.

```sh
# On an ARM64 Linux host
runtime/build-runtime.sh

# On a Linux host with Flutter and the Android SDK
cd app
flutter create --platforms=android --org com.ux459 --project-name ankoo .
cd ..
python3 tooling/prepare_android.py
cd app
flutter pub get
flutter test
flutter build apk --debug --target-platform android-arm64
```

Generated rootfs and native runtime assets are build artifacts and are not
committed. The workflow in `.github/workflows/build.yml` builds the runtime and
APK on pushes, pull requests, and manual dispatch.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## Repository map

```text
app/                 Flutter application and Android host
modules/engine/      Runtime paths and shared engine contracts
modules/ui/          Flutter terminal and startup UI
runtime/             Debian rootfs and Termux PRoot build
tooling/             Android project preparation
docs/assets/         README logo and illustrations
```

## License

The combined application is distributed under **AGPL-3.0**. The independently
implemented Engine and UI modules are MIT-licensed. Debian packages and
third-party runtime components retain their respective licenses and notices;
see [`LICENSES.md`](LICENSES.md) ([中文](LICENSES.zh.md)).

## Versioning and releases

AnKoo is in a long-running breaking-change RC phase. Keep `MAJOR.MINOR` fixed
at `0.1` and advance `PATCH` for each product iteration. The current technical
preview, build 2, is available from the
[Releases page](https://github.com/ux459/AnKoo/releases). It fixes first-launch
rootfs loading and long-press text selection. The APK is debug-signed; its
signing key is not stable between builds, so installing a later build may
require uninstalling this preview first. See
[`docs/release-versioning.md`](docs/release-versioning.md)
([中文](docs/release-versioning.zh.md)) for version, Android build-number,
title, and release-notes conventions.

<div align="center">
  <img src="docs/assets/footer.svg" alt="Make room for Linux. Room for ideas." width="100%">
  <sub><br>Created by <a href="mailto:ux459@foxmail.com">ux459</a> · Open source, built one step at a time.</sub>
</div>
