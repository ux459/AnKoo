# Agent Local Service（ALS）

[English](als.md)

AnKooOS 内置 `alsd`：位于 `/usr/local/bin/alsd` 的静态 Go 单二进制。它是 Agent
运行时的第一层——一个本地服务，让 Agent 能查看环境并在容器内执行可审计的命令。

## 安全模型

- 服务只绑定 `127.0.0.1` 且端口为 `0`，不会监听公开网卡。
- 首次启动生成 32 字节 Token，保存在 `/root/.als/token`（权限 `0600`）。每个请求
  都需要 `Authorization: Bearer <token>`。
- 端点信息写入 `/root/.als/endpoint.json`（权限 `0600`），包含端口、Token 与 PID。
- PRoot 是用户态运行环境，**不是安全边界**。`exec` 在容器内以 root 运行，因此
  破坏性命令必须走审批。

## 发现端点

```sh
cat /root/.als/endpoint.json
# {"port":34087,"token":"…","pid":1234}
```

终端内可直接使用 `alsc`：

```sh
alsc status
alsc audit
```

## `GET /v1/status`

```sh
alsc status
```

返回服务名称与版本、AnKooOS 发行版、rootfs 版本、架构、运行时长、内存与协程数。

## `POST /v1/exec`

```sh
curl -s -X POST \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"command":"ls -la /root","cwd":"/root","timeoutSeconds":30}' \
  "http://127.0.0.1:$PORT/v1/exec"
```

请求字段：

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `command` | 必填 | 交给 `/bin/bash -lc`，上限 8 KiB |
| `cwd` | `/root` | 必须是存在的绝对目录，否则回退到 `/root` |
| `timeoutSeconds` | `30` | 最大 300 秒 |

响应字段：`exitCode`、`output`（最后 256 KiB）、`truncated`、`timedOut`、
`requiresApproval`、`approvalId`、`reason`、`durationMs`。

命中审批策略时，命令会进入待审批队列，返回 HTTP 200 与 `requiresApproval: true`、
`approvalId` 与原因，不会立即执行。请求会在审批列表中等待十分钟。

## `GET /v1/approvals`

按时间顺序返回待审批请求（JSON）。每条包含 `id`、`command`、`cwd`、`reason`、
`status` 与 `createdAt`。

## `POST /v1/approvals/{id}`

```sh
curl -s -X POST \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"approve":true}' \
  "http://127.0.0.1:$PORT/v1/approvals/$ID"
```

`{"approve":false}` 标记为拒绝；`{"approve":true}` 会执行排队的命令，并返回
`{"status":"executed","result":{…}}`（字段与 exec 相同）。重复决策返回 `409`，
未知 id 返回 `404`，过期请求返回 `410`。

应用内的 **待审批** 页面会列出请求、命令与原因，并提供批准/拒绝。

环境配方（`/root/recipes`）的应用请求也走同一队列；配方格式与锁文件见
[`recipes.zh.md`](recipes.zh.md)。

## `GET /v1/audit?limit=20`

按时间顺序返回最近审计记录（JSON）。每条包含 UTC 时间、动作、命令、决策
（`executed`、`failed`、`requires_approval`、`denied` 或审批后的 `executed`）、
审批 id、退出码、耗时与输出大小。日志位于 `/root/.als/audit.jsonl`。

## 审批策略

以下命令会进入审批队列，而不是立即执行：

- 递归删除 `/`
- `mkfs`、`dd if=…`、写入 `/dev/…`
- `shutdown`、`reboot`
- `apt`/`apt-get` 的安装、卸载、升级；`dpkg -i` / `dpkg -r`
- 把 `curl`/`wget` 的输出通过管道交给 shell

## 限制与生命周期

- 输出上限 256 KiB，只返回尾部。
- 超时会杀死命令并返回 `timedOut: true`。
- `alsd` 由应用在打开终端时启动，并有 15 秒守护检查：无响应时会自动重启。
- 会话期间应用会启动 Android 前台服务，降低后台被杀导致运行时中断的概率。
- 也可以在容器内手动启动：

```sh
alsd --listen 127.0.0.1:0 --state-dir /root/.als
```
