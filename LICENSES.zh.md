# 许可证说明

[English](LICENSES.md)

AnKoo 组合应用以 AGPL-3.0 发布。独立实现的模块可以采用各自的许可证，
具体以模块目录中的许可证文件和源码声明为准。

| 组件 | 许可证 | 说明 |
| --- | --- | --- |
| 主应用与操作系统发行版 | AGPL-3.0 | 组合产品许可证 |
| 基于 DSH-Go 的运行时与桥接 | AGPL-3.0 | 计划复用；保留上游声明与来源信息 |
| `modules/agent` | AGPL-3.0 | 计划实现的 AnKoo Agent 集成层 |
| `modules/engine`、`modules/ui` | MIT | 独立实现的可复用模块 |
| `modules/als` | MIT | 计划独立实现的可复用模块 |
| Termux PRoot 运行时二进制 | GPL-2.0-only | 从固定版本的 Termux 软件包构建；APK 内包含相关声明 |
| Debian 根文件系统 | 按软件包分别适用 | Debian 软件包版权与许可证文件保留在 rootfs 中 |
| Flutter 依赖 | 按软件包分别适用 | Flutter 生成的 `NOTICES.Z` 会包含在 APK 中 |

构建脚本会固定 Termux PRoot 软件包版本，并校验下载文件。更新 APK 第三方声明
时，不要删除或替换生成的 `runtime/licenses` 资源。
