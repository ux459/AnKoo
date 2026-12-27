<div align="center">
  <img src="docs/assets/hero.zh.svg" alt="AnKoo——口袋里的 Linux，更多可能。" width="100%">
  <br>
  <a href="docs/assets/ankoo-logo.svg"><img src="docs/assets/ankoo-logo.svg" alt="AnKoo 标志" width="72"></a>
  <p><strong>为 Android 而生的口袋 Debian Linux</strong></p>
  <p><a href="README.md">English</a></p>
  <p><a href="https://github.com/ux459/AnKoo/releases">下载技术预览版 · Download the technical preview</a></p>
  <p>
    <a href="#关于-ankoo">项目简介</a> ·
    <a href="#首个里程碑">里程碑</a> ·
    <a href="#从源码构建">构建</a> ·
    <a href="#版本与发行">版本与发行</a>
  </p>
  <p>
    <a href="https://github.com/ux459/AnKoo/actions/workflows/build.yml"><img src="https://github.com/ux459/AnKoo/actions/workflows/build.yml/badge.svg" alt="构建工作流"></a>
    <img src="https://img.shields.io/badge/platform-Android%2012%2B-62D6A8?style=flat&logo=android&logoColor=white" alt="Android 12 及以上">
    <img src="https://img.shields.io/badge/architecture-arm64--v8a-54B8D9?style=flat" alt="arm64-v8a">
    <img src="https://img.shields.io/badge/app%20UI-English%20%7C%20Chinese-B8FFE0?style=flat" alt="应用界面支持中英文">
  </p>
</div>

<br>

## 关于 AnKoo

AnKoo 是一个面向 Android 手机的 Debian 衍生 Linux 环境。它结合定制的
Debian rootfs、Termux PRoot 与 Flutter 宿主应用，让熟悉的 Linux Shell 进入手机。

首个里程碑先做好一件事：**安装后离线首次启动，并进入可用的 Shell**。
APK 内置 ARM64 文件系统；首次启动时会校验完整性，并解压到应用私有目录。
基础工具可离线使用；更新软件索引或通过 `apt` 安装软件需要网络。

> **项目状态：**仍处于早期开发阶段。首次启动运行时与终端已搭建并通过 CI
> 检查，仍需在 Android 设备上验证实际运行情况。PRoot 提供用户态运行环境，
> **不构成安全隔离边界**。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## 当前与后续方向

| 当前 | 后续规划 |
| --- | --- |
| 内置 Debian Trixie ARM64 rootfs | 提供手机能力的 ALS 本地桥接 |
| 首次启动校验并解压 | Git、SSH、XFCE、VNC、noVNC 等可选插件 |
| 支持中英文界面的 Flutter 终端 | 插件管理、主题与更丰富的终端界面 |

插件系统、ALS/MCP 集成、Shizuku 能力与桌面工具均为**后续规划**，尚未包含
在当前里程碑中。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="首个里程碑"></a>

## 首个里程碑

1. 构建 Debian Trixie ARM64 rootfs，并打包固定版本的 Termux PRoot 运行时。
2. 将二者打包进面向 Android 12+（`arm64-v8a`）的 APK。
3. 首次启动时校验 rootfs、完成解压并打开交互式终端。

## 从源码构建

rootfs 构建需要安装 `debootstrap`、`dpkg-dev`、`curl` 和 `readelf` 的
**ARM64 Linux 主机**。APK 构建需要 Flutter stable 与 Android SDK；GitHub
Actions 在 Linux x64 环境执行 Android 构建。

```sh
# 在 ARM64 Linux 主机上
runtime/build-runtime.sh

# 在安装 Flutter 与 Android SDK 的 Linux 主机上
cd app
flutter create --platforms=android --org com.ux459 --project-name ankoo .
cd ..
python3 tooling/prepare_android.py
cd app
flutter pub get
flutter test
flutter build apk --debug --target-platform android-arm64
```

生成的 rootfs 与原生运行时资源属于构建产物，不提交到仓库。
`.github/workflows/build.yml` 会在推送、Pull Request 和手动触发时构建运行时与 APK。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## 仓库结构

```text
app/                 Flutter 应用与 Android 宿主
modules/engine/      运行时路径与共享引擎契约
modules/ui/          Flutter 终端与启动界面
runtime/             Debian rootfs 与 Termux PRoot 构建
tooling/             Android 工程准备工具
docs/assets/         README 标志与插图
```

## 许可证

AnKoo 组合应用以 **AGPL-3.0** 发布；独立实现的 Engine 与 UI 模块采用 MIT
许可证。Debian 软件包及第三方运行时组件遵循各自的许可证并保留版权声明，
详见 [`LICENSES.zh.md`](LICENSES.zh.md)（[English](LICENSES.md)）。

## 版本与发行

AnKoo 将长期处于允许破坏性变更的 RC 阶段，`MAJOR.MINOR` 暂定保持 `0.1`，
每次产品迭代递增 `PATCH`。当前技术预览版 Build 2 可在
[GitHub Releases 页面](https://github.com/ux459/AnKoo/releases)下载，修复了首次启动
rootfs 加载和长按选择文本的问题。APK 使用 CI Debug 签名，签名密钥不会在不同构建间
保持一致；安装后续版本可能需要先卸载此版。尚未配置稳定的发布签名。
版本号、Android build number、标题与发行说明约定见
[`docs/release-versioning.zh.md`](docs/release-versioning.zh.md)
（[English](docs/release-versioning.md)）。

<div align="center">
  <img src="docs/assets/footer.zh.svg" alt="给 Linux 多一点空间，也给想法多一种可能。" width="100%">
  <sub><br>由 <a href="mailto:ux459@foxmail.com">ux459</a> 创建 · 开源建设，一步一步来。</sub>
</div>
