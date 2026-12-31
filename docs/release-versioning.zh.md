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
number 2（`0.1.0+2`）；解压、签名、图标与法律界面修复版使用 build number 3
（`0.1.0+3`）；阶段式引导与 AnKooOS 镜像身份使用 build number 4（`0.1.1+4`）；
Agent Local Service 使用 build number 5（`0.1.2+5`）；审批与会话守护使用
build number 6（`0.1.3+6`）；环境配方 v0 使用 build number 7（`0.1.4+7`）。
因此首个 RC 至少应使用 build number 8，例如 `0.1.5-rc.1+8`。如果同一候选版
需要再次构建，则使用 `0.1.5-rc.2+9`。

`0.1.4+7` 是当前技术预览版更新，不是 RC。不要为了日常 CI Debug APK 而改版本号；
在准备下一个候选版或正式发行版时再更新。预览版使用
`app/native/android/signing/` 中受版本控制的密钥签名，因此新预览可以覆盖安装旧
预览；每次构建后 CI 都会校验证书指纹。

## 签名密钥

- `app/native/android/signing/ankoo-preview.p12` 是公开的技术预览密钥。提交它是
  为了让可重复构建保持可覆盖安装；它绝不能用于签署正式发行版。
- `app/native/android/signing/ankoo-preview.sha256` 保存预期的证书指纹。构建产物
  不匹配时工作流会失败。
- 正式发行将使用通过仓库 Secrets 提供的密钥。引入该密钥时，请在对应发行说明中
  公布其指纹，并与预览密钥保持分离。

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

## 自动发布预览版

每次推送到 `main`，在运行时构建、APK 构建、测试、签名校验与 rootfs 校验全部
通过后，工作流会创建或更新 `app/pubspec.yaml` 对应版本的发行版：

- tag 由 `v` 加应用版本组成，例如 `v0.1.0+3`。
- `release/notes/<tag>.md` 作为发行说明正文，工作流会在末尾追加 APK 的
  SHA-256 并链接 `release/notes/<tag>.zh.md`。
- APK 以 `ankoo-v<version>-arm64-debug.apk` 名称附加到发行版。
- 使用公开预览密钥签名期间，发行版始终标记为预发行版（prerelease）。
- 同一版本重复运行会替换资产与正文；要发布新的发行版条目，请递增
  `app/pubspec.yaml` 中的版本号。

工作流会生成 CI APK artifact、校验预览签名并发布发行版。发布可覆盖安装的 RC 或
稳定版前，必须通过仓库 Secrets 配置并验证持久的发布签名密钥，并公布其指纹。
不要将预览签名的 APK 标记为稳定发行版。
