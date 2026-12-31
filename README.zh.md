<div align="center">
  <img src="docs/assets/hero.zh.svg" alt="AnKoo——口袋里的 Linux，更多可能。" width="100%">
  <br>
  <a href="docs/assets/ankoo-logo.svg"><img src="docs/assets/ankoo-logo.svg" alt="AnKoo 标志" width="72"></a>
  <p><strong>为 Android 而生的口袋 Debian Linux</strong></p>
  <p><a href="README.md">English</a></p>
  <p><a href="https://github.com/ux459/AnKoo/releases">下载技术预览版 · Download the technical preview</a></p>
  <p>
    <a href="#关于-ankoo">项目简介</a> ·
    <a href="#build-7-新增了什么">Build 7</a> ·
    <a href="#build-6-新增了什么">Build 6</a> ·
    <a href="#build-5-新增了什么">Build 5</a> ·
    <a href="#build-4-新增了什么">Build 4</a> ·
    <a href="#build-3-修复了什么">Build 3</a> ·
    <a href="#agent-local-service">ALS</a> ·
    <a href="#运行时流程">运行流程</a> ·
    <a href="#从源码构建">构建</a> ·
    <a href="#预览版签名">签名</a> ·
    <a href="#版本与发行">版本与发行</a>
  </p>
  <p>
    <a href="https://github.com/ux459/AnKoo/actions/workflows/build.yml"><img src="https://github.com/ux459/AnKoo/actions/workflows/build.yml/badge.svg" alt="构建工作流"></a>
    <img src="https://img.shields.io/badge/platform-Android%2012%2B-62D6A8?style=flat&logo=android&logoColor=white" alt="Android 12 及以上">
    <img src="https://img.shields.io/badge/architecture-arm64--v8a-54B8D9?style=flat" alt="arm64-v8a">
    <img src="https://img.shields.io/badge/app%20UI-English%20%7C%20Chinese-B8FFE0?style=flat" alt="应用界面支持中英文">
    <img src="https://img.shields.io/badge/licence-AGPL--3.0-9AA7B3?style=flat" alt="AGPL-3.0">
  </p>
</div>

<br>

## 关于 AnKoo

AnKoo 是一个面向 Android 手机的 Debian 衍生 Linux 环境。它结合定制的
Debian rootfs、Termux PRoot 与 Flutter 宿主应用，让熟悉的 Linux Shell 进入手机。

首个里程碑先做好一件事：**安装后离线首次启动，并进入可用的 Shell**。
APK 内置 ARM64 文件系统；首次启动会校验完整性，解压到应用私有目录，检查关键
路径，走完阶段式引导后打开终端。基础工具可离线使用；更新软件索引或通过 `apt`
安装软件需要网络。

> **项目状态：**仍处于早期开发阶段。运行时流程、终端、启动图标、签名与应用内
> 法律界面已搭建并通过 CI 检查，仍需在 Android 设备上验证实际运行情况。PRoot
> 提供用户态运行环境，**不构成安全隔离边界**。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="build-7-新增了什么"></a>

## Build 7 新增了什么

技术预览 Build 7（`0.1.4+7`）让“环境可被描述、审阅与复现”成为可能：

- **环境配方 v0。** `/root/recipes` 下的 YAML 描述软件包、文件与初始化命令；
  解析器只接受这套结构，其他内容会带着行号报错。
- **锁文件。** `dev-tools.lock` 记录配方摘要、镜像与架构、已安装软件包版本，
  以及每个复制文件的 SHA-256，环境变化可以直接看 Git diff。
- **应用也要审批。** `POST /v1/recipes/apply` 与危险命令一样进入队列；批准后
  安装软件包、复制文件、执行初始化并刷新锁文件，退出码写入审计。
- **应用内配方页。** 终端菜单列出全部配方，展示校验状态、软件包、锁定状态，
  并提供“应用”与“生成锁文件”。
- **镜像 v6。** `ankoo-debian-trixie-arm64-v6` 内置 `alsd` 0.3.0、一份示例配方，
  以及 `alsc recipe-lock` / `alsc recipe-apply`。

协议、字段与限制见 [`docs/recipes.zh.md`](docs/recipes.zh.md)（[English](docs/recipes.md)）。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="build-6-新增了什么"></a>

## Build 6 新增了什么

技术预览 Build 6（`0.1.3+6`）把控制权交回使用者：

- **审批。** 危险命令不再直接执行，而是进入队列。`exec` 返回 `approvalId`，
  `GET /v1/approvals` 列出请求，`POST /v1/approvals/{id}` 批准（并执行）或拒绝；
  请求十分钟后过期。
- **应用内审批。** 终端菜单展示完整命令、目录、原因与时间，提供批准/拒绝，
  每次决策都会写入审计。
- **会话守护。** 每 15 秒检查一次 `alsd`，失联时自动重启。
- **前台会话。** 打开终端会启动 AnKooOS 前台服务，降低应用切后台后 Linux 会话
  被杀掉的概率。
- **镜像 v5。** 运行时重建为 `ankoo-debian-trixie-arm64-v5`，`alsc` 也能访问
  审批接口。

审批协议见 [`docs/als.zh.md`](docs/als.zh.md)（[English](docs/als.md)）。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="build-5-新增了什么"></a>

## Build 5 新增了什么

技术预览 Build 5（`0.1.2+5`）加入 Agent 运行时的第一层：**Agent Local Service**。

- **镜像内置 `alsd`。** 静态 Go 单二进制随 `ankoo-debian-trixie-arm64-v4` 一起
  发布，只监听回环地址，使用每次安装随机生成的 Bearer Token，提供 `status`、
  `exec`、`audit`。
- **每条命令都有审计。** `/root/.als/audit.jsonl` 记录决策、退出码、耗时与
  输出大小。
- **危险命令先等审批。** 破坏性与装包类命令返回 `requiresApproval` 与原因而不
  执行；审批界面是下一个里程碑。
- **应用内环境状态。** 终端菜单展示服务版本、AnKooOS 发行版、运行时长、内存与
  最近审计记录，并在打开终端时自动启动 `alsd`。
- **`alsc` 手动检查。** 容器内的轻量客户端自动带上 Token 与端口：
  `alsc status`、`alsc audit`。

协议、限制与审批策略见 [`docs/als.zh.md`](docs/als.zh.md)（[English](docs/als.md)）。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="agent-local-service"></a>

## Agent Local Service

| 接口 | 用途 |
| --- | --- |
| `GET /v1/status` | 服务版本、AnKooOS 发行版、架构、运行时长、内存 |
| `POST /v1/exec` | 执行一条命令，支持 `cwd` 与超时，返回退出码与输出 |
| `GET /v1/audit` | 读取 `/root/.als/audit.jsonl` 的最近记录 |
| `GET /v1/approvals` | 待审批请求，包含配方应用 |
| `GET /v1/recipes` | `/root/recipes` 下的配方与校验、锁定状态 |

`alsd` 绑定 `127.0.0.1:0`，把端口与 32 字节 Token 写入
`/root/.als/endpoint.json`，每个请求都需要 `Authorization: Bearer <token>`。
PRoot 仍是用户态运行环境，**不是安全边界**：`exec` 在容器内以 root 运行，因此
递归删除、磁盘写入、电源操作、装包与“下载即执行”都会进入审批队列，等待在
应用内被批准后才会执行。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="build-4-新增了什么"></a>

## Build 4 新增了什么

技术预览 Build 4（`0.1.1+4`）把首次启动变成阶段式引导，并让 Debian 镜像真正
以 AnKooOS 自我介绍：

- **阶段式引导。** 开始使用 → 选择 Linux → 更新软件源 → 选择软件 → 开始使用！→
  小提示；点击“开始使用”会有淡出缩放的过场动画，每一步都有进入动画。
- **联网感知的初始化。** 引导过程中自动执行 `apt-get update` 并实时显示输出；
  失败可重试、返回上一步，也可明确跳过。选软件步骤同样带进度与重试。
- **镜像里的 AnKooOS。** `/etc/os-release` 报告 `AnKooOS`，交互提示符为
  `ankoo@…` 并带品牌横幅，写入 `/etc/motd`、`/etc/issue`、`/etc/hostname`；
  新增 `ankoo` 命令输出发行版、架构、磁盘、软件包数量与软件源。镜像重建为
  `ankoo-debian-trixie-arm64-v3`。
- **小提示与协议随时可查。** 终端菜单可随时打开引导小提示与许可/隐私协议。
- **选择会被记住。** 引导结果保存在运行时 home 目录，之后启动直接进入终端。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="build-3-修复了什么"></a>

## Build 3 修复了什么

技术预览 Build 3（`0.1.0+3`）替代 Build 2，逐项修复了上一版反馈的问题：

- **复制不再崩溃。** Material 组件改用 `material_ui` 提供的本地化代理，
  并用 `MaterialUiCompatibilityBridge` 为终端组件补齐旧版主题与本地化。启动页
  与终端中的长按选择、复制均正常。
- **解压不再是“一把梭”的单次 `tar`。** 镜像先校验，再解压到暂存目录，做完整性
  检查后原子替换；界面会显示当前阶段、校验字节进度与已还原条目数。
- **镜像不再包含设备节点与硬链接。** Android 应用以非 root 身份解压，
  `./dev/*` 与 `perl` 之类的硬链接曾直接报 `Operation not permitted`。运行时
  构建现在排除 `/dev`、`/proc`、`/sys`、`/run` 内容并展开硬链接；
  `tooling/verify_android_apk.py` 会在后续构建中拒绝这两类条目。
- **启动器有 AnKoo 图标。** 生成的 Android 宿主不再丢失 `android:icon`，深色
  自适应图标（终端提示符图形）会打包进 APK。
- **所有构建共用一个签名密钥。** 预览密钥存放在
  `app/native/android/signing/`，debug 与 release 构建都用它签名，CI 在构建后
  校验 APK 证书指纹。
- **新增法律界面。** 启动页与终端菜单都能打开中英文许可协议与用户隐私协议；
  同时关闭了应用备份，使隐私协议的表述与清单一致。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## 当前与后续方向

| 当前 | 后续规划 |
| --- | --- |
| 内置 Debian Trixie ARM64 rootfs | 基于 Recipe 的环境配置 |
| ALS status / exec / audit / 审批 | 带后台任务的任务队列 |
| 会话守护与前台服务 | 支持回滚的 OTA 更新 |
| 校验、暂存、校验后原子安装的解压流程 | Git、SSH、XFCE、VNC、noVNC 等可选插件 |
| 支持中英文界面的 Flutter 终端 | 插件管理、主题与更丰富的终端界面 |
| 稳定的预览签名与自适应图标 | 基于仓库 Secrets 的正式发行签名 |
| 阶段式首次引导与软件选择 | 基于 Recipe 的环境配置 |
| 应用内许可协议与隐私协议 | 日志导出与诊断信息 |

插件系统、ALS/MCP 集成、Shizuku 能力与桌面工具均为**后续规划**，尚未包含
在当前里程碑中。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="首个里程碑"></a>

## 首个里程碑

1. 构建 Debian Trixie ARM64 rootfs，并打包固定版本的 Termux PRoot 运行时。
2. 将二者打包进面向 Android 12+（`arm64-v8a`）的 APK。
3. 首次启动时校验 rootfs、带进度解压、校验关键路径，走完阶段式引导后打开
   交互式终端。

<a id="运行时流程"></a>

## 运行时流程

准备流程由 Android 宿主负责，Flutter 只渲染状态与进度。

1. **校验。** `assets/runtime/rootfs-arm64.tar` 流式写入缓存目录，同时比对内置
   的 SHA-256；校验结束后删除缓存副本。
2. **解压。** 使用 Android 的 `toybox tar` 解压到目标目录旁的
   `.rootfs-staging`，统计详细条目并回传进度，只保留最后几行用于诊断。
3. **校验结果。** 要求存在 `etc/ankoo-release`、`etc/passwd`、`etc/group`、
   `bin/bash`、`usr/bin/env`、`usr/bin/apt`、`usr/bin/dpkg` 与
   `var/lib/dpkg/status`，且至少还原 500 个条目。
4. **安装。** 全部检查通过后才用暂存目录替换目标目录，中断的解压不会留下
   半成品环境。
5. **启动。** PRoot 绑定宿主 `/dev`、`/proc`、`/sys`，并以应用私有 home 启动
   `/bin/bash --login`。

进度通过 `com.ux459.ankoo/runtime_progress` 事件通道发送；`prepareRuntime`
返回运行时路径后进入终端。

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
flutter analyze --fatal-infos
flutter test
flutter build apk --debug --target-platform android-arm64
```

`tooling/prepare_android.py` 会复制 Android 宿主源码、启动图标资源、预览签名
密钥、解压后的 rootfs 与 PRoot 库，并改写 `build.gradle.kts` 以设置 Android 12、
原生库解压方式与签名配置。rootfs 与原生运行时资源属于构建产物，不提交到仓库。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

<a id="预览版签名"></a>

## 预览版签名

| 项目 | 值 |
| --- | --- |
| 密钥库 | `app/native/android/signing/ankoo-preview.p12` |
| Alias | `ankoo-preview` |
| 密码 | `ankoo-preview` |
| 证书 | `CN=AnKoo Preview, O=AnKoo, C=CN` |
| SHA-256 | `83:08:52:23:DC:9A:46:0D:67:3C:BD:AE:84:BA:59:14:16:6A:45:44:9E:68:D2:71:4D:A6:73:CB:71:59:20:41` |

该密钥被有意提交：技术预览必须能覆盖安装旧版本，而每次运行临时生成的 debug
密钥做不到这一点。CI 会把构建出的 APK 证书与
`app/native/android/signing/ankoo-preview.sha256` 比对，出现漂移即失败。
**该密钥是公开的，绝不能用于正式发行。** 正式签名将迁移到仓库 Secrets，并在
对应发行说明中公布指纹。

`0.1.0+2` 及更早的构建使用临时 debug 密钥，从它们升级时可能仍需先卸载旧预览版。
卸载会删除应用私有数据，包括已解压的 Linux 环境与用户文件。

<div align="center"><img src="docs/assets/section-divider.svg" alt="" width="100%"></div>

## 常见问题

| 现象 | 处理方式 |
| --- | --- |
| `RUNTIME_PREPARATION_FAILED` 并提示校验失败 | APK 内置资源已损坏，请重新下载官方构建，不要使用被修改过的 APK。 |
| 解压报 `Operation not permitted` | 使用的是修复前的 rootfs 构建，请换用 Build 3 或更新版本。 |
| `INSTALL_FAILED_UPDATE_INCOMPATIBLE` | 已安装的预览版由旧密钥签名；先备份 home 目录，再卸载旧预览版。 |
| `apt` 无法连接镜像 | 应用只声明 `INTERNET` 权限；检查网络后在终端重新执行 `apt update`。 |
| 终端能打开但命令缺失 | 之前的解压校验未通过；在启动页重试，并查看显示的阶段信息。 |

## 仓库结构

```text
app/                 Flutter 应用与 Android 宿主
modules/engine/      运行时路径、进度契约与共享引擎类型
modules/ui/          Flutter 终端、启动、法律与环境状态界面
services/als/        Agent Local Service（Go，随镜像发布）
runtime/             Debian rootfs 与 Termux PRoot 构建
tooling/             Android 工程准备与 APK 校验
docs/assets/         README 标志与插图
```

## 许可证

AnKoo 组合应用以 **AGPL-3.0** 发布；独立实现的 Engine 与 UI 模块采用 MIT
许可证。Debian 软件包及第三方运行时组件遵循各自的许可证并保留版权声明，
详见 [`LICENSES.zh.md`](LICENSES.zh.md)（[English](LICENSES.md)）。应用内的
**法律与协议**页面同样提供许可协议与用户隐私协议。

## 版本与发行

AnKoo 将长期处于允许破坏性变更的 RC 阶段，`MAJOR.MINOR` 暂定保持 `0.1`，
每次产品迭代递增 `PATCH`。当前技术预览版为 Build 7（`0.1.4+7`），可在
[GitHub Releases 页面](https://github.com/ux459/AnKoo/releases)下载。
版本号、Android build number、标题与发行说明约定见
[`docs/release-versioning.zh.md`](docs/release-versioning.zh.md)
（[English](docs/release-versioning.md)）。

<div align="center">
  <img src="docs/assets/footer.zh.svg" alt="给 Linux 多一点空间，也给想法多一种可能。" width="100%">
  <sub><br>由 <a href="mailto:ux459@foxmail.com">ux459</a> 创建 · 开源建设，一步一步来。</sub>
</div>
