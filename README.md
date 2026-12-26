<div align="center">
  <img src="docs/assets/hero.svg" alt="AnKoo — A little Linux. A lot of possibility." width="100%">
  <br>
  <a href="docs/assets/ankoo-logo.svg"><img src="docs/assets/ankoo-logo.svg" alt="AnKoo logo" width="72"></a>
  <p><strong>Debian in your pocket, built for Android.</strong><br>为 Android 而生的口袋 Debian Linux</p>
  <p>
    <a href="#about-ankoo">About</a> ·
    <a href="#项目简介">中文简介</a> ·
    <a href="#first-milestone">Milestone</a> ·
    <a href="#build-from-source">Build</a>
  </p>
  <p>
    <a href="https://github.com/ux459/AnKoo/actions/workflows/build.yml"><img src="https://github.com/ux459/AnKoo/actions/workflows/build.yml/badge.svg" alt="Build workflow"></a>
    <img src="https://img.shields.io/badge/platform-Android%2012%2B-62D6A8?style=flat&logo=android&logoColor=white" alt="Android 12 and newer">
    <img src="https://img.shields.io/badge/architecture-arm64--v8a-54B8D9?style=flat" alt="arm64-v8a">
    <img src="https://img.shields.io/badge/language-English%20%7C%20中文-B8FFE0?style=flat" alt="English and Chinese">
  </p>
</div>

<br>

<a id="about-ankoo"></a>

## About AnKoo

AnKoo is an early-stage, Debian-based Linux environment for Android phones. It
combines a customized Debian root filesystem, Termux PRoot, and a Flutter host
app to bring a familiar Linux shell to mobile.

The first milestone is focused on one thing: **install, start offline, and get
to a working shell**. The APK bundles the ARM64 root filesystem; first launch
verifies and extracts it into app-private storage. The base tools are available
offline; refreshing package indexes and installing packages with `apt` require
network access.

> **Status:** early development. The first-launch runtime and terminal are being
> assembled; builds and device behavior still need validation in CI and on
> Android hardware. PRoot provides a userspace environment, **not a security
> boundary**.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="项目简介"></a>

## 项目简介

AnKoo 是一个面向 Android 手机的 Debian 衍生 Linux 环境。它将定制的
Debian rootfs、Termux PRoot 与 Flutter 应用组合起来，让 Linux 终端进入口袋。

首个里程碑先做好一件事：**安装后无需联网即可首次启动并进入 Shell**。
APK 内置 ARM64 文件系统；首次启动时会校验完整性，并解压到应用私有目录。
基础命令可离线使用；更新软件索引或通过 `apt` 安装软件需要网络。

> **项目状态：**仍处于早期开发阶段。首次启动运行时和终端正在搭建中，
> 还需要 CI 与 Android 设备上的构建、运行验证。PRoot 提供用户态运行环境，
> **不构成安全隔离边界**。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## What we're building · 目标能力

| Today · 当前 | Next · 后续方向 |
| --- | --- |
| Bundled Debian Trixie ARM64 rootfs<br>内置 Debian Trixie ARM64 文件系统 | ALS local bridge for app capabilities<br>连接手机能力的 ALS 本地桥接 |
| First-launch checksum and extraction<br>首次启动校验与解压 | Optional Git, SSH, XFCE, VNC and noVNC plugins<br>Git、SSH、XFCE、VNC、noVNC 等可选插件 |
| Flutter terminal with English and Chinese UI<br>支持中英文界面的 Flutter 终端 | Plugin manager, themes, and richer terminal UI<br>插件管理、主题与更丰富的终端界面 |

The plugin ecosystem, ALS/MCP integration, Shizuku capabilities, and desktop
tools are **planned**, not yet available in this milestone.

插件系统、ALS/MCP 集成、Shizuku 能力与桌面工具均为**后续规划**，尚未包含
在当前里程碑中。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## First milestone · 首个里程碑

1. Build a Debian Trixie ARM64 root filesystem and package the pinned Termux
   PRoot runtime.
2. Bundle both in an Android APK for Android 12+ (`arm64-v8a`).
3. On first launch, verify the rootfs checksum, extract it, and open an
   interactive terminal.

1. 构建 Debian Trixie ARM64 rootfs，并打包固定版本的 Termux PRoot 运行时。
2. 将它们打包进面向 Android 12+（`arm64-v8a`）的 APK。
3. 首次启动时校验 rootfs、完成解压并打开交互式终端。

## Build from source · 从源码构建

The rootfs builder requires an **ARM64 Linux host** with `debootstrap`,
`dpkg-dev`, `curl`, and `readelf`. The APK build requires Flutter stable and
the Android SDK; GitHub Actions runs the Android build on Linux x64.

rootfs 构建需要安装 `debootstrap`、`dpkg-dev`、`curl` 和 `readelf` 的
**ARM64 Linux 主机**。APK 构建需要 Flutter stable 与 Android SDK；GitHub
Actions 在 Linux x64 环境执行 Android 构建。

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

生成的 rootfs 与原生运行时资源属于构建产物，不提交到仓库。
`.github/workflows/build.yml` 会在推送、Pull Request 和手动触发时构建运行时与 APK。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## Repository map · 仓库结构

```text
app/                 Flutter application and Android host
modules/engine/      Runtime paths and shared engine contracts
modules/ui/          Flutter terminal and startup UI
runtime/             Debian rootfs and Termux PRoot build
tooling/             Android project preparation
docs/assets/         README logo and illustrations
```

## License · 许可证

The combined application is distributed under **AGPL-3.0**. The independently
implemented Engine and UI modules are MIT-licensed. Debian packages and
third-party runtime components retain their respective licenses and notices;
see [`LICENSES.md`](LICENSES.md).

整个应用以 **AGPL-3.0** 发布；独立实现的 Engine 与 UI 模块采用 MIT 许可证。
Debian 软件包及第三方运行时组件遵循各自的许可证并保留版权声明，详见
[`LICENSES.md`](LICENSES.md)。

## Versioning and releases · 版本与发行

AnKoo is in a long-running breaking-change RC phase. Keep `MAJOR.MINOR` fixed
at `0.1` and advance `PATCH` for each product iteration. The current CI artifact
is a debug APK; signed public releases are not configured yet. See
[`docs/release-versioning.md`](docs/release-versioning.md) for the version,
Android build-number, title, and release-notes conventions.

AnKoo 将长期处于允许破坏性变更的 RC 阶段，`MAJOR.MINOR` 暂定保持 `0.1`，
每次产品迭代递增 `PATCH`。当前 CI 产物是 Debug APK，尚未配置签名发行版。
版本号、Android build number、标题与发行说明约定见
[`docs/release-versioning.md`](docs/release-versioning.md)。

<div align="center">
  <img src="docs/assets/footer.svg" alt="Make room for Linux. 给 Linux 多一点空间，也给想法多一种可能。" width="100%">
  <sub><br>Created by <a href="mailto:ux459@foxmail.com">ux459</a> · Open source, built one step at a time.</sub>
</div>
