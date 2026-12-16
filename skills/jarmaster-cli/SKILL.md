---
name: jarmaster-cli
description: Operate JarMaster completely via the built-in `jarmaster` CLI without using the Web UI. Use when managing Jar/War projects, native binary services (including project files), Nginx, Redis, RabbitMQ, MySQL/PostgreSQL installation and backups, files, configs, proxies, firewall rules, monitoring metrics, or remote JarMaster nodes.
---

# JarMaster CLI Agent Guide

`jarmaster` includes a full-featured, agent-first CLI that covers 100% of JarMaster's HTTP, SSE, and WebSocket APIs. When stdout is not a TTY (pipe / agent execution), it automatically emits a structured JSON envelope.

## 1. Self-Discovery (Always Prefer Over Guessing)

Do not memorize flags or request schemas. Discover them live:

```bash
# List all commands (or filter by group)
jarmaster schema
jarmaster schema deploy
jarmaster schema native-service

# Inspect exact flags, bodyKey mappings, endpoints, and danger flag
jarmaster describe deploy release
jarmaster describe native-service files upload
```

## 2. Authentication, Profiles & Remote Nodes

The CLI resolves the target server in order:
1. Flags: `--url`, `--token`, `--profile`, `--device`
2. Env vars: `JARMASTER_URL`, `JARMASTER_TOKEN`, `JARMASTER_USERNAME`, `JARMASTER_PASSWORD`, `JARMASTER_PROFILE`, `JARMASTER_DEVICE`
3. Saved profile (`~/.config/jarmaster/profiles.json`, `0600`)
4. Automatic local discovery from `application-custom.yml` / `application.yml` when running on the JarMaster host.

```bash
# Login safely via stdin (never expose passwords in argv when avoidable)
printf '%s' "$JARMASTER_PASSWORD" | jarmaster auth login --url http://127.0.0.1:8080 -u admin --password-stdin

# Verify current identity & active target
jarmaster auth me
jarmaster profile show

# Target a managed remote node directly
jarmaster --device prod-node-2 project list
```

## 3. Agent Best Practices & Safety Guardrails

- **Context budget**: Use `--fields a,b,c` and `--limit N` on list/log commands to avoid flooding context.
- **Dry-run first**: Add `--dry-run` to preview any write or destructive call without executing it.
- **Dangerous operations**: Destructive commands (`delete`, `uninstall`, `stop`, `flush-db`, `purge`, `restore`, `recover`, `command exec`, `ssh exec`) are blocked with exit code `5` unless `--yes` is explicitly passed. Always confirm with the user before passing `--yes`.
- **Semantic exit codes**:
  - `0`: Success
  - `1`: API / business error
  - `2`: Usage / validation error (run `jarmaster describe <cmd>`)
  - `3`: Authentication error (login or check env credentials)
  - `4`: Network / connection error
  - `5`: Dangerous operation blocked (missing `--yes`)
  - `6`: Async `--wait` timeout
  - `7`: Lock / conflict (retry later)

## 4. Common Workflows

### Release a Jar/War Project (One Command)
```bash
jarmaster deploy release <projectID> -f ./target/app.jar --wait
```

### Manage Native Binary Services & Their Project Files
```bash
jarmaster native-service list --fields id,name,status
jarmaster native-service release <id> -f ./build/my-service

# Manage files inside the service's DataDir (equivalent to Jar project files)
jarmaster native-service files list <id>
jarmaster native-service files upload <id> -f ./config.yaml --prefix conf
jarmaster native-service files get <id> --prefix conf --file-name config.yaml
jarmaster native-service files download <id> --prefix conf --file-name config.yaml -o ./config.yaml
jarmaster native-service files delete <id> --prefix conf --file-name old.yaml --yes
```

### Install Middleware (SSE Streaming) & Run Database Backups
```bash
jarmaster nginx install --port 80 --stream-ndjson
jarmaster mysql backup run --type full --wait
jarmaster postgres backup bundle --set-id <setId> -o ./pg-bundle.tar.gz
```

### Fallback for Any Endpoint
```bash
jarmaster api call POST /api/machine/detail
```
