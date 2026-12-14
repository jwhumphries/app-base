# Blank Slate

Go (Echo v5, cobra, viper, slog, GORM + SQLite) JSON API serving a React 19
SPA (Vite, react-router, TanStack Query, Tailwind 4, DaisyUI 5). Built from
the app-base `spa/` template.

## Commands

- `task dev` / `task dev:logs` / `task dev:stop`: the dev stack on :8080.
- `task check`: every check through Dagger. Run it before pushing.
- `task lint`, `task test`, `task fmt`, `task generate`, `task build`, `task release`.
- `task release:tag TAG=vX.Y.Z` cuts a release; `task deploy:fly` and `task deploy:helm` deploy a published digest or chart. Never put secrets in `fly.toml`, `chart/values.yaml` or the Taskfile.
- Do not run bun or node on the host; use the containers or Dagger.

## Conventions

This app follows the app-base stack docs; read them before changing
structure, tooling or CI:

- [stack.md](https://github.com/jwhumphries/app-base/blob/main/docs/stack.md): versions, where each is pinned, how the pieces fit
- [conventions.md](https://github.com/jwhumphries/app-base/blob/main/docs/conventions.md): Go, React/TS and templ rules, and which lint rule enforces each
- [ci.md](https://github.com/jwhumphries/app-base/blob/main/docs/ci.md): the pre-push attestation and the reusable workflows
- [deploy-fly.md](https://github.com/jwhumphries/app-base/blob/main/docs/deploy-fly.md), [deploy-helm.md](https://github.com/jwhumphries/app-base/blob/main/docs/deploy-helm.md): releases and deploys

The lint configs (`.golangci.yml`, `frontend/eslint.config.js`) enforce most of them.

## Deviations from app-base

None yet.
