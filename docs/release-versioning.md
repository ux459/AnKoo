# Versioning and APK releases

[简体中文](release-versioning.zh.md)

## Version source

`app/pubspec.yaml` is the single source of truth for the app version. Flutter
interprets its `version` value as:

```text
MAJOR.MINOR.PATCH[-rc.N]+ANDROID_BUILD
```

For example, `0.1.1-rc.1+2` means app version `0.1.1-rc.1` and Android
`versionCode` 2. Android uses the build number after `+` to decide whether an
APK can update an installed app, so increase it for every distributed APK.
Never reuse a build number, even when rebuilding the same RC.

AnKoo is expected to remain in a breaking-change RC phase for a while:

- Keep `MAJOR.MINOR` at `0.1` until the project deliberately leaves the RC era.
- Increase `PATCH` for each product iteration; do not advance the major or
  minor component for ordinary development releases.
- Use `-rc.N` to identify a release candidate. Start at `rc.1`; increment `N`
  only when issuing another candidate for the same patch.
- Increase the `+ANDROID_BUILD` number for every APK distributed to testers.

For example, `0.1.1-rc.1+2` can be followed by `0.1.2-rc.1+3` for the next
product iteration. If the same `0.1.2` candidate needs another build, use
`0.1.2-rc.2+4`.

`0.1.0+1` is the current development version. It is not an RC release tag.
Do not change it just to produce routine CI debug artifacts; update it when
cutting the next candidate or release.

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

The current workflow only creates a debug APK artifact; it does not create a
GitHub Release. Configure and verify release signing before distributing a
public release. Do not present a CI debug APK as an official release.
