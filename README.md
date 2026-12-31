<div align="center">
  <img src="docs/assets/hero.svg" alt="AnKoo — A little Linux. A lot of possibility." width="100%">
  <br>
  <a href="docs/assets/ankoo-logo.svg"><img src="docs/assets/ankoo-logo.svg" alt="AnKoo logo" width="72"></a>
  <p><strong>Debian in your pocket, built for Android.</strong></p>
  <p><a href="README.zh.md">简体中文</a></p>
  <p><a href="https://github.com/ux459/AnKoo/releases">Download the technical preview · 下载技术预览版</a></p>
  <p>
    <a href="#about-ankoo">About</a> ·
    <a href="#whats-new-in-build-7">Build 7</a> ·
    <a href="#whats-new-in-build-6">Build 6</a> ·
    <a href="#whats-new-in-build-5">Build 5</a> ·
    <a href="#whats-new-in-build-4">Build 4</a> ·
    <a href="#what-build-3-fixes">Build 3</a> ·
    <a href="#agent-local-service">ALS</a> ·
    <a href="#runtime-pipeline">Runtime</a> ·
    <a href="#build-from-source">Build</a> ·
    <a href="#preview-signing">Signing</a> ·
    <a href="#versioning-and-releases">Releases</a>
  </p>
  <p>
    <a href="https://github.com/ux459/AnKoo/actions/workflows/build.yml"><img src="https://github.com/ux459/AnKoo/actions/workflows/build.yml/badge.svg" alt="Build workflow"></a>
    <img src="https://img.shields.io/badge/platform-Android%2012%2B-62D6A8?style=flat&logo=android&logoColor=white" alt="Android 12 and newer">
    <img src="https://img.shields.io/badge/architecture-arm64--v8a-54B8D9?style=flat" alt="arm64-v8a">
    <img src="https://img.shields.io/badge/app%20UI-English%20%7C%20Chinese-B8FFE0?style=flat" alt="English and Chinese app UI">
    <img src="https://img.shields.io/badge/licence-AGPL--3.0-9AA7B3?style=flat" alt="AGPL-3.0">
  </p>
</div>

<br>

## About AnKoo

AnKoo is an early-stage, Debian-based Linux environment for Android phones. It
combines a customized Debian root filesystem, Termux PRoot, and a Flutter host
app to bring a familiar Linux shell to mobile.

The first milestone is focused on one thing: **install, start offline, and get
to a working shell**. The APK bundles the ARM64 root filesystem; first launch
verifies the checksum, extracts it into app-private storage, checks the result,
runs the guided first-run setup, and opens the terminal. The base tools are
available offline; refreshing package indexes and installing software with
`apt` need network access.

> **Status:** early development. The runtime pipeline, terminal, launcher icon,
> signing, and in-app legal screens are in place and CI-tested; behaviour still
> needs validation on real Android hardware. PRoot provides a userspace
> environment, **not a security boundary**.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="whats-new-in-build-7"></a>

## What's new in build 7

Technical preview build 7 (`0.1.4+7`) turns “an agent can run commands” into
“an environment can be described, reviewed, and reproduced”:

- **Recipes v0.** A small YAML document under `/root/recipes` lists packages,
  files, and setup commands. The parser accepts only that structure and reports
  the line number for anything else.
- **Lock files.** `dev-tools.lock` records the recipe digest, rootfs and arch,
  installed package versions, and a SHA-256 for every copied file, so the
  environment can be reviewed in Git.
- **Apply needs approval.** `POST /v1/recipes/apply` queues the run like any
  other dangerous action; approving it installs packages, copies files, runs
  setup, and refreshes the lock. The run is audited with its exit code.
- **Recipes in the app.** The terminal menu lists every recipe with validation
  state, packages, lock status, and Apply / Write lock actions.
- **Image v6.** `ankoo-debian-trixie-arm64-v6` ships `alsd` 0.3.0, an example
  recipe, and `alsc recipe-lock` / `alsc recipe-apply`.

See [`docs/recipes.md`](docs/recipes.md) ([中文](docs/recipes.zh.md)).

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="whats-new-in-build-6"></a>

## What's new in build 6

Technical preview build 6 (`0.1.3+6`) puts a person in control of the agent
runtime:

- **Approvals.** Dangerous commands are queued instead of running. `exec`
  returns an `approvalId`, `GET /v1/approvals` lists pending requests, and
  `POST /v1/approvals/{id}` approves (and executes) or denies. Requests expire
  after ten minutes.
- **Approvals in the app.** The terminal menu shows the exact command,
  directory, reason, and time, with Approve and Deny actions. Every decision is
  audited.
- **Session supervisor.** `alsd` is probed every 15 seconds and restarted when
  it stops answering.
- **Foreground session.** Opening a terminal starts an AnKooOS foreground
  service, which makes Android less likely to kill the Linux session in the
  background.
- **Image v5.** The runtime is rebuilt as `ankoo-debian-trixie-arm64-v5`; `alsc`
  also reaches the approval endpoints.

See [`docs/als.md`](docs/als.md) ([中文](docs/als.zh.md)) for the approval
protocol.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="whats-new-in-build-5"></a>

## What's new in build 5

Technical preview build 5 (`0.1.2+5`) adds the first layer of the agent
runtime, the **Agent Local Service**:

- **`alsd` ships inside the image.** A static Go binary, rebuilt into
  `ankoo-debian-trixie-arm64-v4`, listens on loopback with a per-install bearer
  token and exposes `status`, `exec`, and `audit`.
- **Every command is audited.** `/root/.als/audit.jsonl` records the decision,
  exit code, duration, and output size for each call.
- **Dangerous commands wait for approval.** Destructive and package-changing
  commands return `requiresApproval` with a reason instead of running; the
  approval UI is the next milestone.
- **Environment status in the app.** The terminal menu shows the service
  version, AnKooOS release, uptime, memory, and the latest audit entries, and
  starts `alsd` automatically when a terminal opens.
- **`alsc` for manual checks.** A tiny client inside the container wraps the
  token and port: `alsc status`, `alsc audit`.

See [`docs/als.md`](docs/als.md) ([中文](docs/als.zh.md)) for the protocol,
limits, and approval policy.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="agent-local-service"></a>

## Agent Local Service

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/status` | Service version, AnKooOS release, architecture, uptime, memory |
| `POST /v1/exec` | Run one shell command with `cwd` and timeout, return exit code and output |
| `GET /v1/audit` | Recent audit entries from `/root/.als/audit.jsonl` |
| `GET /v1/approvals` | Pending approval requests, including recipe applications |
| `GET /v1/recipes` | Recipes under `/root/recipes` with validation and lock state |

`alsd` binds to `127.0.0.1:0`, writes `/root/.als/endpoint.json` with its port
and a 32-byte token, and requires `Authorization: Bearer <token>` on every
request. PRoot is still a userspace environment, **not a security boundary**:
`exec` runs as root inside the container, so the approval policy queues
recursive deletes, disk writes, power changes, package changes, and
download-into-shell commands until a person approves them in the app.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="whats-new-in-build-4"></a>

## What's new in build 4

Technical preview build 4 (`0.1.1+4`) turns the first launch into a guided
setup and gives the Debian image an AnKooOS identity:

- **Staged onboarding.** Welcome → choose a distribution → refresh package
  lists → pick software → start → tips. The welcome action fades and scales the
  hero before advancing, and each step animates in.
- **Network-aware setup.** `apt-get update` runs during onboarding with live
  output, a retry path when it fails, a back action, and an explicit skip. The
  software step installs the chosen packages with the same feedback.
- **AnKooOS inside the image.** `/etc/os-release` reports `AnKooOS`, the
  interactive prompt is `ankoo@…` with a branded banner, `/etc/motd`,
  `/etc/issue`, and `/etc/hostname` are set, and a new `ankoo` command prints
  the release, architecture, disk usage, package count, and package source. The
  image is rebuilt as `ankoo-debian-trixie-arm64-v3`.
- **Tips and legal stay reachable.** The terminal menu opens the onboarding tips
  and the licence/privacy screens at any time.
- **Choices are remembered.** The onboarding result is stored in the runtime
  home, so later launches go straight to the terminal.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="what-build-3-fixes"></a>

## What build 3 fixes

Technical preview build 3 (`0.1.0+3`) replaces build 2 and addresses every
issue reported against the previous preview:

- **Copying no longer crashes.** Material widgets now use the localization
  delegates shipped by `material_ui`, and `MaterialUiCompatibilityBridge`
  supplies the legacy theme and localizations the terminal widget still reads.
  Long-pressing selected text and copying works on the startup screen and in
  the terminal.
- **Extraction is no longer a single optimistic `tar` call.** The image is
  verified, unpacked into a staging directory, validated, and renamed into place
  atomically. The UI shows the current stage, byte progress for the checksum,
  and the number of restored entries.
- **Device nodes and hard links are gone from the image.** Android apps extract
  without root, so `./dev/*` entries and `perl`-style hard links used to fail
  with `Operation not permitted`. The runtime build now excludes `/dev`,
  `/proc`, `/sys`, and `/run` contents and dereferences hard links; a new check
  in `tooling/verify_android_apk.py` rejects either in future builds.
- **The launcher shows the AnKoo icon.** The generated Android host no longer
  loses `android:icon`; a dark adaptive icon with the terminal glyph is copied
  into the APK.
- **Every build shares one signing key.** `app/native/android/signing/` contains
  the preview key used for debug and release builds, and CI verifies the APK
  certificate fingerprint after building.
- **Legal screens exist.** The startup screen and terminal menu open the licence
  agreement and privacy policy in English and Chinese; backups are disabled so
  the privacy policy matches the manifest.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## What we're building

| Today | Next |
| --- | --- |
| Bundled Debian Trixie ARM64 rootfs | Recipe-based environment profiles |
| ALS status, exec, audit, and approvals | Task queue with background jobs |
| Session supervisor and foreground service | OTA updates with rollback |
| Verified, staged, validated extraction | Optional Git, SSH, XFCE, VNC and noVNC plugins |
| Flutter terminal with English and Chinese UI | Plugin manager, themes, and richer terminal UI |
| Stable preview signing and adaptive icon | Release signing backed by repository secrets |
| Guided first-run setup with package choices | Recipe-based environment profiles |
| In-app licence and privacy screens | Exportable logs and diagnostics |

The plugin ecosystem, ALS/MCP integration, Shizuku capabilities, and desktop
tools are **planned**, not yet available in this milestone.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="first-milestone"></a>

## First milestone

1. Build a Debian Trixie ARM64 root filesystem and package the pinned Termux
   PRoot runtime.
2. Bundle both in an Android APK for Android 12+ (`arm64-v8a`).
3. On first launch, verify the rootfs checksum, extract it with visible
   progress, validate critical paths, run the guided setup, and open an
   interactive terminal.

<a id="runtime-pipeline"></a>

## Runtime pipeline

The Android host owns preparation, and the Flutter side only renders progress.

1. **Verify.** `assets/runtime/rootfs-arm64.tar` is streamed to the cache
   directory while its SHA-256 is compared against the bundled checksum. The
   cached copy is deleted afterwards.
2. **Extract.** The archive is unpacked with Android's `toybox tar` into
   `.rootfs-staging` next to the target directory. Verbose entries are counted
   and reported to Dart, and the last lines are kept for diagnostics.
3. **Validate.** `etc/ankoo-release`, `etc/passwd`, `etc/group`, `bin/bash`,
   `usr/bin/env`, `usr/bin/apt`, `usr/bin/dpkg`, and `var/lib/dpkg/status` must
   exist, and at least 500 entries must have been restored.
4. **Install.** The staging directory replaces the target only after all checks
   pass, so an interrupted extraction never leaves a half-installed rootfs.
5. **Boot.** PRoot binds the host `/dev`, `/proc`, and `/sys` and starts
   `/bin/bash --login` with the app-private home directory.

Progress is delivered over `com.ux459.ankoo/runtime_progress`; the terminal
starts once `prepareRuntime` returns the runtime paths.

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
flutter analyze --fatal-infos
flutter test
flutter build apk --debug --target-platform android-arm64
```

`tooling/prepare_android.py` copies the Android host sources, the launcher icon
resources, the preview keystore, the decompressed rootfs, and the PRoot
libraries, then patches `build.gradle.kts` for Android 12, native library
extraction, and signing. Generated assets are build artifacts and are not
committed.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="preview-signing"></a>

## Preview signing

| Item | Value |
| --- | --- |
| Keystore | `app/native/android/signing/ankoo-preview.p12` |
| Alias | `ankoo-preview` |
| Password | `ankoo-preview` |
| Certificate | `CN=AnKoo Preview, O=AnKoo, C=CN` |
| SHA-256 | `83:08:52:23:DC:9A:46:0D:67:3C:BD:AE:84:BA:59:14:16:6A:45:44:9E:68:D2:71:4D:A6:73:CB:71:59:20:41` |

The key is committed on purpose: the technical preview must be installable over
the previous build, and a per-run debug keystore breaks that. CI compares the
built APK certificate against
`app/native/android/signing/ankoo-preview.sha256`, so any drift fails the
build. **This key is public and must never be used for a production release.**
Production signing will move to repository secrets, and the fingerprint will be
published with that release.

Builds up to `0.1.0+2` used ephemeral debug keys, so upgrading from them may
still require uninstalling the old preview. Uninstalling removes app-private
data, including the extracted Linux environment and your files.

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## Troubleshooting

| Symptom | What to do |
| --- | --- |
| `RUNTIME_PREPARATION_FAILED` with checksum text | The APK asset is corrupt; reinstall a downloaded build instead of a locally modified one. |
| Extraction fails with `Operation not permitted` | The APK contains a rootfs built before the `/dev` and hard-link fix; use build 3 or newer. |
| `INSTALL_FAILED_UPDATE_INCOMPATIBLE` | The installed preview was signed with an older key; back up the home directory, then uninstall the old preview. |
| `apt` cannot reach a mirror | The app only has `INTERNET`; check device connectivity, then run `apt update` again in the terminal. |
| Terminal opens but commands are missing | Extraction validation failed earlier; retry from the startup screen and check the reported stage. |

## Repository map

```text
app/                 Flutter application and Android host
modules/engine/      Runtime paths, progress contract, and shared engine types
modules/ui/          Flutter terminal, startup, legal, and status screens
services/als/        Agent Local Service (Go, shipped inside the image)
runtime/             Debian rootfs and Termux PRoot build
tooling/             Android project preparation and APK verification
docs/assets/         README logo and illustrations
```

## License

The combined application is distributed under **AGPL-3.0**. The independently
implemented Engine and UI modules are MIT-licensed. Debian packages and
third-party runtime components retain their respective licenses and notices;
see [`LICENSES.md`](LICENSES.md) ([中文](LICENSES.zh.md)). The licence agreement
and privacy policy are also available inside the app under **Legal &
agreements**.

## Versioning and releases

AnKoo is in a long-running breaking-change RC phase. Keep `MAJOR.MINOR` fixed
at `0.1` and advance `PATCH` for each product iteration. The current technical
preview is build 7 (`0.1.4+7`) and is available from the
[Releases page](https://github.com/ux459/AnKoo/releases). See
[`docs/release-versioning.md`](docs/release-versioning.md)
([中文](docs/release-versioning.zh.md)) for version, Android build-number,
title, and release-notes conventions.

<div align="center">
  <img src="docs/assets/footer.svg" alt="Make room for Linux. Room for ideas." width="100%">
  <sub><br>Created by <a href="mailto:ux459@foxmail.com">ux459</a> · Open source, built one step at a time.</sub>
</div>
