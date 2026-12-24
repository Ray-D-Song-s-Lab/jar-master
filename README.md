# JarMaster

Go backend + React admin UI for Jar/WAR deployment and component lifecycle (Redis, RabbitMQ, MySQL, PostgreSQL, Nginx).

On Linux, new installations keep components, data, configuration, logs, and backups under `run/` next to the executable by default. See the [installation layout](docs/home-install-linux.md) and [offline reinstall guide](docs/offline-reinstall-linux.md) for an example using a dedicated `/data` volume.

## Development

```bash
task dev:web          # frontend hot reload
task dev              # build UI + run Go server
go test ./...         # unit tests
pnpm --dir web check  # TypeScript + ESLint
```

Release builds embed platform resources via `task fetch-build-resources` (or `task fetch-runtime-resources` for Go tests only).
Building the Linux amd64 release also requires Zig 0.16.0 to compile its SELinux compatibility helper for the CentOS 7 glibc ABI.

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
| [`headless-test.yml`](.github/workflows/headless-test.yml) | GitHub Ubuntu, GitHub Windows, self-hosted CentOS 7.6 (暂时跳过) | Real CLI install + Jar deploy smoke tests |

### Headless-test platforms

- **Ubuntu (GitHub-hosted)**: redis, rabbitmq, mysql, postgres, jar deploy
- **Windows (GitHub-hosted)**: redis, rabbitmq, jar deploy (MySQL/PostgreSQL are linux-amd64 chroot only)
- **CentOS 7.6 (self-hosted, 暂时跳过)**: same as Ubuntu; RabbitMQ 使用 Debian 12 chroot 运行环境，因此不依赖宿主 glibc，且已启用延迟消息插件

Self-hosted runner labels: `self-hosted`, `linux`, `x64`, `centos7-kernel310-jarmaster`. Deploy with:

```bash
bash scripts/ci/setup-centos7-runner.sh --register-via-gh Ray-D-Song-s-Lab/jar-master
```

The runner tree is cloned from an existing CentOS 7 runner (Node 20 substituted for Node 24, `compat/lib` for GLIBCXX, systemd drop-in for `LD_LIBRARY_PATH`). Headless CI on CentOS 7 builds with `compat/node` (Node 20) via [`.github/actions/prepare-headless-linux-centos7`](.github/actions/prepare-headless-linux-centos7/action.yml); do not use `actions/setup-node` with Node 22 on that runner.

### Local headless smoke (Linux, root)

```bash
task fetch-build-resources
task build:linux-amd64
sudo bash scripts/headless-test/run-linux.sh --binary build/jarmaster-linux-amd64
```

Linux seeding uses `sqlite3` via `scripts/headless-test/seed-project.sh`. Windows CI still builds `build/headless-seed-project.exe` from `scripts/headless-test/seed-project/`.

CentOS 7 恢复 CI 后也会验证 chroot RabbitMQ 与延迟消息插件。
