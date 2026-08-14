# JarMaster

Go backend + React admin UI for Jar/WAR deployment and component lifecycle (Redis, RabbitMQ, MySQL, PostgreSQL, Nginx).

## Development

```bash
task dev:web          # frontend hot reload
task dev              # build UI + run Go server
go test ./...         # unit tests
pnpm --dir web check  # TypeScript + ESLint
```

Release builds embed platform resources via `task fetch-build-resources` (or `task fetch-runtime-resources` for Go tests only).

## Headless CLI

Command-line installs and Jar startup without the web server:

```bash
jarmaster init
jarmaster install redis [flags]
jarmaster install rabbitmq [flags]
jarmaster install mysql [flags]      # linux-amd64 only
jarmaster install postgres [flags]   # linux-amd64 only
jarmaster start jar <projectID>
```

## CI

| Workflow | Runners | Purpose |
|----------|---------|---------|
| [`ci.yml`](.github/workflows/ci.yml) | `ubuntu-latest` | Frontend check + `go test ./...` |
| [`release.yml`](.github/workflows/release.yml) | `ubuntu-latest` | Tag builds for Windows/Linux amd64 |
| [`headless-test.yml`](.github/workflows/headless-test.yml) | Blacksmith Ubuntu 24, Blacksmith Windows 2025, self-hosted CentOS 7.6 | Real CLI install + Jar deploy smoke tests |

### Headless-test platforms

- **Ubuntu 24 (Blacksmith)**: redis, rabbitmq, mysql, postgres, jar deploy
- **Windows 2025 (Blacksmith)**: redis, rabbitmq, jar deploy (MySQL/PostgreSQL are linux-amd64 chroot only)
- **CentOS 7.6 (self-hosted)**: same as Ubuntu; **RabbitMQ is expected to fail** on glibc 2.17 (bundled el9 Erlang) until a chroot-rabbitmq bundle exists—the workflow continues with the remaining steps

Self-hosted runner labels: `self-hosted`, `linux`, `x64`, `centos7-kernel310-jarmaster`. Deploy with:

```bash
bash scripts/ci/setup-centos7-runner.sh --register-via-gh Ray-D-Song-s-Lab/jar-master
```

The runner tree is cloned from an existing CentOS 7 runner (Node 20 substituted for Node 24, `compat/lib` for GLIBCXX, systemd drop-in for `LD_LIBRARY_PATH`).

### Local headless smoke (Linux, root)

```bash
task fetch-build-resources
task build:linux-amd64
sudo bash scripts/headless-test/run-linux.sh --binary build/jarmaster-linux-amd64
```

Linux seeding uses `sqlite3` via `scripts/headless-test/seed-project.sh`. Windows CI still builds `build/headless-seed-project.exe` from `scripts/headless-test/seed-project/`.

On CentOS 7 add `--allow-rabbitmq-fail`.
