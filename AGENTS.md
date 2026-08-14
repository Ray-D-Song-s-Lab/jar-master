# Repository Guidelines

## Project Structure & Module Organization

JarMaster combines a Go backend with a React administrative UI. The Go entry point is `main.go`; HTTP handlers live in `api/`, persistence adapters in `db/`, service lifecycle code in `svc/`, and shared helpers in `util/`. Platform-specific implementations use Go build suffixes such as `*_linux.go` and `*_windows.go`. Installation components are under `component/`, while command-line actions are in `cli/` and developer utilities in `tools/`.

The frontend is in `web/`: feature screens belong in `web/src/features/<feature>/`, shared application code in `web/src/app/`, and API clients in `web/src/api/`. Runtime templates and packaged dependencies are kept in `resources/`; do not edit generated `resources/embed/` contents directly. Build scripts belong in `scripts/`.

## Build, Test, and Development Commands

- `task dev:web` starts the Vite frontend with hot reload.
- `task dev` builds the frontend and runs the Go server locally.
- `task build` produces a binary for the current platform in `build/`.
- `task build:all` cross-compiles Windows amd64 and Linux amd64/arm64 releases.
- `go test ./...` compiles and runs all Go package tests.
- `pnpm --dir web check` runs TypeScript checking and ESLint; `pnpm --dir web build` validates and bundles the UI.
- `task fetch-build-resources` downloads runtime and chroot bundles required by release/headless-test builds.
- `sudo bash scripts/headless-test/run-linux.sh` runs the Linux headless integration smoke test (requires root and a prior `task build:linux-amd64`).

Use Go 1.26.2 (see `go.mod`) and pnpm for frontend work. Run `task build-rabbitmq-res` only when changing RabbitMQ installation bundles; its Linux build requires Podman.

## Coding Style & Naming Conventions

Format Go code with `gofmt`; use package names in lowercase and keep platform variants paired (`foo_linux.go`, `foo_windows.go`). Follow the existing handler and adapter layout: `api/<area>/imp.go` and `db/<area>/imp.go`.

For TypeScript and React, follow the existing ESLint configuration: two-space indentation, no semicolons, single quotes, PascalCase components, and kebab-case filenames such as `device-session.ts`. Keep feature-local API calls beside the feature when possible.

## Testing Guidelines

Add Go tests as `*_test.go` next to the code they cover and exercise behavior through public functions or handlers. Add frontend tests only with the matching runner configuration; until then, `pnpm --dir web check` and `go test ./...` are required validation for relevant changes.

## Commit & Pull Request Guidelines

Use concise Conventional Commit-style subjects consistent with history: `feat: add proxy health check`, `fix: handle Windows path`, or `chore: update build assets`. Keep commits focused. Pull requests should explain the user-facing change, list validation commands run, link the issue when available, and include screenshots for visible UI changes. Call out changes to bundled resources, service installation, or platform-specific behavior explicitly.
