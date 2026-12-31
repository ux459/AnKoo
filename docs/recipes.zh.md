# 环境配方（Recipe v0）

[English](recipes.md)

配方是一份 YAML 文件，描述“在这台 AnKooOS 上要得到什么环境”：安装哪些
软件包、复制哪些文件、执行哪些初始化命令。配方放在 `/root/recipes`，可以整
目录纳入 Git 管理；应用终端菜单中的 **环境配方** 页面会列出它们。

Recipe v0 刻意保持很小：没有远程配方仓库，也不解析任意 YAML。解析器只接受
下面这种结构，其余内容会带着行号报错，避免一个拼写错误悄悄改变环境。

## 示例

```yaml
# /root/recipes/dev-tools.yaml
name: dev-tools
version: 1
description: Small command line toolbox for AnKooOS
packages:
  - git
  - curl
  - jq
setup:
  - git config --global init.defaultBranch main
start: bash
```

## 字段

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `name` | 是 | 1–40 个字符，只能使用 `a-z`、`0-9` 与 `-` |
| `version` | 否 | 配方格式版本，默认 `1` |
| `description` | 否 | 不超过 200 字符，展示在配方页面 |
| `rootfs` | 否 | 说明目标镜像，例如 `ankooroot/debian-trixie-arm64`，仅作记录 |
| `packages` | 否 | 软件包列表，最多 64 个 |
| `files` | 否 | 复制进容器的文件，最多 32 个，每个不超过 1 MiB |
| `setup` | 否 | 初始化命令，最多 32 条，每条不超过 2 KiB |
| `start` | 否 | 应用完成后建议的启动命令，仅展示，不自动执行 |

软件包、文件与初始化命令不能同时为空。列表项使用 `- ` 前缀；`files` 的每一项
是 `source:`/`target:` 映射：

```yaml
files:
  - source: dotfiles/bashrc
    target: /root/.bashrc
```

`source` 必须是配方目录内的相对路径，`target` 必须是 `/root` 下的绝对路径。
不允许 `..` 越出配方目录，也不允许写到 `/root` 之外。

## 锁文件

执行 `alsc recipe-lock`、或在应用里点击 **生成锁文件**，会写入与配方同名的
`.lock` 文件（`dev-tools.yaml` → `dev-tools.lock`）：

```json
{
  "schema": 1,
  "recipe": "dev-tools",
  "recipeSha256": "…",
  "generatedAt": "2026-12-31T03:00:00Z",
  "rootfs": "ankoo-debian-trixie-arm64-v6",
  "arch": "arm64",
  "packages": [{"name": "git", "version": "1:2.45.2-1"}],
  "files": [{"source": "dotfiles/bashrc", "target": "/root/.bashrc", "sha256": "…"}]
}
```

- `packages` 的版本来自 `dpkg` 状态：已安装的包会写入实际版本，未安装的包
  版本为空；应用成功后会自动刷新锁文件，因此“应用 → 再锁一次”即可固定版本。
- `files` 记录每个源文件的 SHA-256，便于比对配方引用的内容是否被改动。
- 目录与锁文件都属于普通文件，建议一起提交到 Git，用 diff 观察环境变化。

## 接口

| 接口 | 用途 |
| --- | --- |
| `GET /v1/recipes` | 列出配方目录下的 YAML，带校验结果、包数量与锁状态 |
| `POST /v1/recipes/import` | `{fileName, content}`：校验后写入配方目录 |
| `POST /v1/recipes/lock` | `{path}`：生成并写入锁文件，返回锁内容 |
| `POST /v1/recipes/apply` | `{path}`：进入审批队列，返回 `approvalId` |
| `GET /v1/recipes/export?path=…` | 以 JSON 返回配方原文与锁文件，便于分享 |

`path` 可以是绝对路径，也可以是配方目录内的文件名。所有路径必须位于
`/root/recipes` 内。

## 应用流程

审批通过后，`alsd` 在容器内按顺序执行：

1. `apt-get install -y --no-install-recommends <packages>`（设置
   `DEBIAN_FRONTEND=noninteractive`），最多等待 10 分钟；
2. 逐个复制 `files`，创建父目录，权限 `0644`；
3. 依次执行 `setup`，每条最多等待 5 分钟；
4. 重新生成锁文件，并输出 `start` 命令供参考。

任何一步失败都会立即停止，返回退出码与已有输出；整个应用过程会写入
`/root/.als/audit.jsonl`，审计记录包含配方名与退出码。

## 命令行

```sh
alsc recipes
alsc recipe-lock  /root/recipes/dev-tools.yaml
alsc recipe-apply /root/recipes/dev-tools.yaml
```

`recipe-apply` 只负责排队：仍需在应用内批准，或在 `/v1/approvals` 上决策。

## 限制

- 锁文件不解析依赖，也不下载 `.deb`；依赖仍由 `apt` 解析。
- 同一时间只会执行一个应用请求，审批请求十分钟后过期。
- 配方没有权限模型：所有步骤以容器内 root 运行，审批是唯一的关卡。
- PRoot 是用户态运行环境，**不是安全边界**。
