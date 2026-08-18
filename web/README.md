# JarMaster Web UI

React admin console for JarMaster, built with Vite and embedded into the Go binary (`web/dist`).

## Browser baseline

- **Production build** (`pnpm build`): Chrome **63+**. The build uses `@vitejs/plugin-legacy` with `renderModernChunks: false`, so all users load SystemJS legacy bundles and polyfills.
- **Local dev** (`pnpm dev` / `task dev:web`): requires a modern browser with `import.meta` support (roughly Chrome 64+). Vite dev mode does not apply the legacy transform.

Large dependencies (Monaco Editor, xterm) may still have runtime limits on very old browsers; verify SSH and static file editing if you rely on Chrome 63.

## Commands

```bash
pnpm install
pnpm dev      # Vite dev server (modern browser)
pnpm check    # TypeScript + ESLint
pnpm build    # Production bundle to dist/
```

See the repository root `README.md` and `AGENTS.md` for full project workflows.
