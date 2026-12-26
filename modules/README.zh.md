# 原子化模块

[English](README.md)

AnKoo 模块以目录形式存放在同一个仓库中。Git 分支用于发布与开发，不用作
模块依赖来源。

计划中的分层如下：

- `engine`：模块发现、清单、版本约束与生命周期管理。
- `als`：Android 能力 API，包括文件访问、通知与 Shizuku 操作。
- `ui`：Flutter 原生视图与通用交互模式。
- `agent`：AnKoo Agent 会话与集成层。
- `os`：Debian rootfs 组合与操作系统默认配置。

模块可以使用 Dart、Kotlin 或 Node.js 实现。模块通过统一的能力清单格式发布，
并调用注册的服务。依赖关系按拓扑顺序加载；检测到依赖循环时拒绝启动。
当前里程碑优先完成 AnKoo Shell 与 rootfs 初始化，再逐步实现模块运行时。
