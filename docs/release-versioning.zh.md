# 版本与 APK 发行

[English](release-versioning.md)

## 版本号来源

`app/pubspec.yaml` 是应用版本号的唯一来源。Flutter 将 `version` 解析为：

```text
MAJOR.MINOR.PATCH[-rc.N]+ANDROID_BUILD
```

例如，`0.1.1-rc.1+3` 表示应用版本为 `0.1.1-rc.1`，Android
`versionCode` 为 3。Android 通过 `+` 后面的 build number 判断 APK 能否更新
已安装的应用，因此每个分发的 APK 都必须递增 build number。即使重新构建同一个
RC，也不要重复使用 build number。

AnKoo 预计会长期处于允许破坏性变更的 RC 阶段：

- 在项目明确结束 RC 阶段前，`MAJOR.MINOR` 保持 `0.1`。
- 每次产品迭代递增 `PATCH`；日常开发发行不递增主版本或次版本。
- 使用 `-rc.N` 标记候选版，从 `rc.1` 开始；同一 patch 再发候选版时递增 `N`。
- 每次向测试者分发 APK 都递增 `+ANDROID_BUILD`。

首个预览版使用 build number 1（`0.1.0+1`）；rootfs 打包修复版使用 build
number 2（`0.1.0+2`）。因此首个 RC 至少应使用 build number 3，例如
`0.1.1-rc.1+3`。如果同一候选版需要再次构建，则使用 `0.1.1-rc.2+4`。

`0.1.0+2` 是当前技术预览版更新，不是 RC。不要为了日常 CI Debug APK 而改版本号；
在准备下一个候选版或正式发行版时再更新。该预览版通过 GitHub Releases 发布，
但 CI Debug 签名密钥不会在不同构建间保持一致；安装其他构建时可能需要先卸载。

## 发行标题与说明

以仓库中版本控制的文件作为发行信息的标准来源：

- Git tag 由应用版本生成，并添加 `v` 前缀，例如 `v0.1.2-rc.1`。
- 标题从 tag 生成，例如 `AnKoo v0.1.2-rc.1`。
- 英文发行说明存放在 `release/notes/v0.1.2-rc.1.md`。
- 对应的简体中文说明存放在 `release/notes/v0.1.2-rc.1.zh.md`。

可从 [`../release/notes/TEMPLATE.zh.md`](../release/notes/TEMPLATE.zh.md)
及[英文模板](../release/notes/TEMPLATE.md)开始编写。每个版本的发行说明都应
可审阅，并与它描述的版本一一对应。后续 Release 工作流应验证 tag 与
`app/pubspec.yaml` 一致，并使用对应语言的说明生成 GitHub Release 内容；
环境变量只用于单次手动修正。

当前工作流会生成 CI APK artifact；首个预览版另行发布为 GitHub 预发行版。
发布可覆盖安装的 RC 或稳定版前，必须配置并验证持久的发布签名密钥。
不要将 CI Debug APK 标记为稳定发行版。
