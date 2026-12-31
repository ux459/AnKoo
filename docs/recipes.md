# Recipes (v0)

[简体中文](recipes.zh.md)

A recipe is a YAML file that describes an environment on top of AnKooOS: which
packages to install, which files to copy, and which setup commands to run.
Recipes live in `/root/recipes` and the whole directory can be kept in Git. The
**Recipes** screen in the terminal menu lists them.

Recipe v0 is deliberately small: there is no remote registry and no general
YAML parser. The reader accepts only the structure below and reports the line
number for anything else, so a typo can never silently change an environment.

## Example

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

## Fields

| Field | Required | Notes |
| --- | --- | --- |
| `name` | yes | 1–40 characters of `a-z`, `0-9` and `-` |
| `version` | no | Document version, defaults to `1` |
| `description` | no | At most 200 characters, shown in the app |
| `rootfs` | no | Informational target, for example `ankooroot/debian-trixie-arm64` |
| `packages` | no | Up to 64 package names |
| `files` | no | Up to 32 files, each at most 1 MiB |
| `setup` | no | Up to 32 commands, each at most 2 KiB |
| `start` | no | Suggested command after apply; printed, never executed automatically |

Packages, files and setup commands cannot all be empty. List items use the
`- ` prefix; each file entry is a `source:`/`target:` mapping:

```yaml
files:
  - source: dotfiles/bashrc
    target: /root/.bashrc
```

`source` stays inside the recipe directory and `target` must be an absolute
path under `/root`. Neither `..` escapes nor writes outside the home directory
are accepted.

## Lock file

`alsc recipe-lock` or **Write lock** in the app writes a sibling `.lock` file
(`dev-tools.yaml` → `dev-tools.lock`):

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

- Package versions come from the `dpkg` status file: installed packages are
  pinned to their real version, missing ones stay empty. Applying a recipe
  refreshes the lock, so “apply, then lock again” pins the environment.
- Each file digest records the exact source content the recipe referenced.
- Recipes and lock files are ordinary files; commit both to Git and review the
  diff to see how an environment changes.

## Endpoints

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/recipes` | List YAML documents with validation state, package count and lock state |
| `POST /v1/recipes/import` | `{fileName, content}`: validate, then write into the recipes directory |
| `POST /v1/recipes/lock` | `{path}`: write and return the lock file |
| `POST /v1/recipes/apply` | `{path}`: queue an approval, return its `approvalId` |
| `GET /v1/recipes/export?path=…` | Return the document and lock file as JSON for sharing |

`path` is either absolute or relative to the recipes directory, and must stay
inside `/root/recipes`.

## Apply sequence

After approval, `alsd` runs, in order:

1. `apt-get install -y --no-install-recommends <packages>` with
   `DEBIAN_FRONTEND=noninteractive`, waiting up to ten minutes;
2. copies each file, creating parent directories, mode `0644`;
3. runs each setup command, waiting up to five minutes per command;
4. refreshes the lock file and prints the `start` command for reference.

The first failure stops the run and returns its exit code with the output so
far. The whole run is appended to `/root/.als/audit.jsonl` with the recipe name
and exit code.

## Command line

```sh
alsc recipes
alsc recipe-lock  /root/recipes/dev-tools.yaml
alsc recipe-apply /root/recipes/dev-tools.yaml
```

`recipe-apply` only queues the request: it still has to be approved in the app
or through `/v1/approvals`.

## Limitations

- The lock file does not resolve dependencies or download `.deb` files; `apt`
  still does that.
- One apply runs at a time, and approval requests expire after ten minutes.
- Recipes carry no permission model: everything runs as container root, and
  approval is the only gate.
- PRoot is a user-space runtime, **not a security boundary**.
