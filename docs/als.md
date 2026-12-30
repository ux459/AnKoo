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
`requiresApproval`, `reason`, `durationMs`.

When a command matches the approval policy, the service returns HTTP 200 with
`requiresApproval: true` and a `reason`, does not run it, and records the
decision in the audit log.

## `GET /v1/audit?limit=20`

Returns the most recent audit entries as JSON, oldest first. Each entry records
the UTC time, action, command, decision (`executed` or `requires_approval`),
exit code, duration, and output size. The log lives at `/root/.als/audit.jsonl`.

## Approval policy

Until the approval UI lands, these commands are refused with a reason:

- recursive deletion of `/`
- `mkfs`, `dd if=…`, writes to `/dev/…`
- `shutdown`, `reboot`
- `apt`/`apt-get` install, remove, purge, upgrade; `dpkg -i` / `dpkg -r`
- piping `curl` or `wget` output into a shell

## Limits and lifecycle

- Output is capped at 256 KiB; only the tail is returned.
- Commands are killed when their timeout expires and report `timedOut: true`.
- `alsd` is started by the app when a terminal opens. A dedicated supervisor
  with restart and task tracking is the next milestone.
- Manual start inside the container:

```sh
alsd --listen 127.0.0.1:0 --state-dir /root/.als
```
