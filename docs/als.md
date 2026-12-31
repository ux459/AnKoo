# Agent Local Service (ALS)

[简体中文](als.zh.md)

AnKooOS ships `alsd`, a single static Go binary at `/usr/local/bin/alsd`. It is
the first layer of the agent runtime: a local service that lets an agent inspect
the environment and run audited commands inside the container.

## Security model

- The service binds to `127.0.0.1` with port `0`, so it never listens on a
  public interface.
- A 32-byte token is generated on first start and stored at
  `/root/.als/token` (mode `0600`). Every request needs
  `Authorization: Bearer <token>`.
- The endpoint is published at `/root/.als/endpoint.json` (mode `0600`) with
  the port, token, and PID.
- PRoot is a userspace environment and **not a security boundary**. `exec` runs
  as root inside the container, so destructive commands require approval.

## Endpoint discovery

```sh
cat /root/.als/endpoint.json
# {"port":34087,"token":"…","pid":1234}
```

Inside the terminal, `alsc` reads the endpoint for you:

```sh
alsc status
alsc audit
```

## `GET /v1/status`

```sh
alsc status
```

Returns the service name and version, the AnKooOS release, rootfs version,
architecture, uptime, memory, and goroutine count.

## `POST /v1/exec`

```sh
curl -s -X POST \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"command":"ls -la /root","cwd":"/root","timeoutSeconds":30}' \
  "http://127.0.0.1:$PORT/v1/exec"
```

Body fields:

| Field | Default | Notes |
| --- | --- | --- |
| `command` | required | Passed to `/bin/bash -lc`, max 8 KiB |
| `cwd` | `/root` | Must be an absolute existing directory, otherwise `/root` |
| `timeoutSeconds` | `30` | Clamped to 300 seconds |

Response fields: `exitCode`, `output` (last 256 KiB), `truncated`, `timedOut`,
`requiresApproval`, `approvalId`, `reason`, `durationMs`.

When a command matches the approval policy, the service queues it, returns HTTP
200 with `requiresApproval: true`, an `approvalId`, and a `reason`, and does not
run it. The request waits in the approval list for ten minutes.

## `GET /v1/approvals`

Returns the pending approval requests as JSON, oldest first. Each entry has
`id`, `command`, `cwd`, `reason`, `status`, and `createdAt`.

## `POST /v1/approvals/{id}`

```sh
curl -s -X POST \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"approve":true}' \
  "http://127.0.0.1:$PORT/v1/approvals/$ID"
```

`{"approve":false}` marks the request denied. `{"approve":true}` runs the queued
command and returns `{"status":"executed","result":{…}}` with the usual exec
fields. Deciding twice returns `409`, an unknown id returns `404`, and an expired
request returns `410`.

The **Approvals** screen in the app lists pending requests with the command and
reason, and approves or denies them.

Recipe applications from `/root/recipes` use the same queue; see
[`recipes.md`](recipes.md) for the document format and lock files.

## `GET /v1/audit?limit=20`

Returns the most recent audit entries as JSON, oldest first. Each entry records
the UTC time, action, command, decision (`executed`, `failed`,
`requires_approval`, `denied`, or `executed` after approval), approval id, exit
code, duration, and output size. The log lives at `/root/.als/audit.jsonl`.

## Approval policy

These commands are queued for approval instead of running immediately:

- recursive deletion of `/`
- `mkfs`, `dd if=…`, writes to `/dev/…`
- `shutdown`, `reboot`
- `apt`/`apt-get` install, remove, purge, upgrade; `dpkg -i` / `dpkg -r`
- piping `curl` or `wget` output into a shell

## Limits and lifecycle

- Output is capped at 256 KiB; only the tail is returned.
- Commands are killed when their timeout expires and report `timedOut: true`.
- `alsd` is started by the app when a terminal opens, probed every 15 seconds,
  and restarted when it stops answering. A dedicated supervisor with task
  tracking replaces the watchdog later.
- Open terminal sessions also start an Android foreground service so the Linux
  process is less likely to be killed in the background.
- Manual start inside the container:

```sh
alsd --listen 127.0.0.1:0 --state-dir /root/.als
```
