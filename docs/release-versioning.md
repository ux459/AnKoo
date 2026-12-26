# Versioning and APK releases · 版本与 APK 发行

## Version source · 版本来源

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

## Title and description · 标题与描述

Use version-controlled files as the canonical release metadata, not environment
variables:

- Derive the Git tag from the app version, prefixed with `v`, such as
  `v0.1.2-rc.1`.
- Derive the title from the tag: `AnKoo v0.1.2-rc.1 · RC 候选版`.
- Write the bilingual description for that exact version in
  `release/notes/v0.1.2-rc.1.md`. Start from
  [`../release/notes/TEMPLATE.md`](../release/notes/TEMPLATE.md).

This keeps each published description reviewable and permanently attached to
the version it describes. A future release workflow should validate that the
tag matches `app/pubspec.yaml`, use the matching notes file as the GitHub
Release body, and allow optional environment-variable overrides only for
one-off manual corrections.

当前 workflow 只生成 Debug APK artifact，不会创建 GitHub Release。正式向外
发布 APK 前，还需要配置并验证发布签名密钥；不要把 CI Debug APK 当作正式发行版。
