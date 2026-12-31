# Versioning and APK releases

[简体中文](release-versioning.zh.md)

## Version source

`app/pubspec.yaml` is the single source of truth for the app version. Flutter
interprets its `version` value as:

```text
MAJOR.MINOR.PATCH[-rc.N]+ANDROID_BUILD
```

For example, `0.1.1-rc.1+3` means app version `0.1.1-rc.1` and Android
`versionCode` 3. Android uses the build number after `+` to decide whether an
APK can update an installed app, so increase it for every distributed APK.
Never reuse a build number, even when rebuilding the same RC.

AnKoo is expected to remain in a breaking-change RC phase for a while:

- Keep `MAJOR.MINOR` at `0.1` until the project deliberately leaves the RC era.
- Increase `PATCH` for each product iteration; do not advance the major or
  minor component for ordinary development releases.
- Use `-rc.N` to identify a release candidate. Start at `rc.1`; increment `N`
  only when issuing another candidate for the same patch.
- Increase the `+ANDROID_BUILD` number for every APK distributed to testers.

The initial preview used build number 1 (`0.1.0+1`); its rootfs packaging fix was
build 2 (`0.1.0+2`), the extraction, signing, icon, and legal-screen fixes were
build 3 (`0.1.0+3`), guided onboarding plus the AnKooOS image identity were
build 4 (`0.1.1+4`), the Agent Local Service was build 5 (`0.1.2+5`),
approvals plus the session supervisor were build 6 (`0.1.3+6`), and recipes v0
are build 7 (`0.1.4+7`). Therefore, the first RC must use at least build number
8, for example `0.1.5-rc.1+8`. If the same candidate needs another build, use
`0.1.5-rc.2+9`.

`0.1.4+7` is the current technical-preview update, not an RC. Do not change it
just to produce routine CI debug artifacts; update it when cutting the next
candidate or release. Preview builds are signed with the committed key in
`app/native/android/signing/`, so a later preview installs over an earlier one
and CI verifies the certificate fingerprint after every build.

## Signing keys

- `app/native/android/signing/ankoo-preview.p12` is the public technical-preview
  key. It is committed so reproducible builds stay updateable, and it must never
  sign a production release.
- `app/native/android/signing/ankoo-preview.sha256` holds the expected
  certificate fingerprint. The build workflow fails when the produced APK does
  not match it.
- Production releases will use a key supplied through repository secrets. When
  that key is introduced, document its fingerprint in the matching release
  notes and keep the preview key separate.

## Release title and notes

Use version-controlled files as the canonical release metadata:

- Derive the Git tag from the app version, prefixed with `v`, such as
  `v0.1.2-rc.1`.
- Derive the title from the tag: `AnKoo v0.1.2-rc.1`.
- Keep the English description for that version in
  `release/notes/v0.1.2-rc.1.md`.
- Keep its Simplified Chinese translation in
  `release/notes/v0.1.2-rc.1.zh.md`.

Start from [`../release/notes/TEMPLATE.md`](../release/notes/TEMPLATE.md) and
its [Chinese template](../release/notes/TEMPLATE.zh.md). This keeps each
published description reviewable and permanently attached to the version it
describes. A future release workflow should validate that the tag matches
`app/pubspec.yaml`, use the matching notes files for the GitHub Release body,
and allow optional environment-variable overrides only for one-off manual
corrections.

## Automated preview releases

Every push to `main` publishes or updates the release for the version in
`app/pubspec.yaml` once the runtime, APK build, tests, signature check, and
rootfs verification pass:

- The tag is `v` plus the app version, for example `v0.1.0+3`.
- `release/notes/<tag>.md` becomes the release body; the job appends the APK
  SHA-256 and links `release/notes/<tag>.zh.md`.
- The APK is attached as `ankoo-v<version>-arm64-debug.apk`.
- Releases stay marked as prereleases while they are signed with the public
  preview key.
- Re-running the workflow for the same version replaces the asset and body;
  advance the version in `app/pubspec.yaml` to publish a new release entry.

The workflow creates CI APK artifacts, verifies the preview signature, and
publishes the release. Before issuing an updateable RC or a stable release,
configure and verify a persistent release signing key from repository secrets
and publish its fingerprint. Do not present a preview-signed APK as a stable
release.
