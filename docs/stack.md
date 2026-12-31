# The stack

A Go web app with a Vite frontend, one sqlite database on a volume, checked
on the laptop before every push and released from a tag to GHCR, fly.io and
a Helm chart. Every app starts as a copy of one of two flavors in this repo
and builds through one shared Dagger module.

## Flavors

| | `templ/` | `spa/` |
|---|---|---|
| Pages | Go renders templ; htmx swaps fragments | React 19 renders everything |
| Interactivity | React islands (`<react-island>`) where htmx is not enough | react-router 8, TanStack Query |
| Go side | handlers return pages or fragments, plus a JSON API for islands | JSON API under `/api`, SPA fallback for the rest |
| Reference app | ReadWillBe | BandWidth |

Choose `templ` when most screens are forms and lists that the server can
render: no client routing, no client cache, working without JS. Choose `spa`
when the UI keeps a lot of client state between screens (editors, offline,
PWA). Both share the Go layout, the database layer, the lint configs, the
frontend tooling and the deploy files.

## Fixed versions and where they are pinned

| What | Version | Pinned in |
|---|---|---|
| Go | 1.27.5 | each `go.mod` `go` line; `image/Dockerfile` |
| Dagger engine and CLI | v1.0.0 | `checks.yml`, `release.yml` and `ci.yml`; `engineVersion` in each `dagger-module.toml` |
| Go in the Dagger modules | 1.27.3 | `dagger/go.mod`, `dagger/tests/go.mod`; no newer than the engine's bundled Go, or the module does not load |
| golangci-lint | v2.16.0 | `dagger/images.go` (moves with Go: `renovate-config:go`) |
| Dev image (Go, bun 1.4.5, air v1.67.6, git) | `app-base-dev:latest@sha256:…` | `image/Dockerfile`; digest in each `docker-compose.yml` and `dagger/images.go` |
| Release base | alpine 3.25 | `dagger/images.go` |
| Litestream (apps that set `litestreamDbVar`) | 0.5.21 | `dagger/images.go` |
| Hugo (`hugoDir` apps; brings its own Go, Node.js and npm) | v0.172.3 | `dagger/images.go`; digest in the app's `docker-compose.yml` |
| Echo v5, cobra, viper, GORM + ncruces sqlite, templ | | each flavor's `go.mod`; templ through a `tool` directive |
| attest | `attest/vX.Y.Z` | app `go.mod` `tool` directive (`go tool attest`) |
| auth (apps with sign-in) | `auth/vX.Y.Z` | app `go.mod` `require` |
| React 19, Vite 8, Tailwind 4, DaisyUI 5, TypeScript 6, Vitest, ESLint 10, Prettier | exact | `frontend/package.json` + `bun.lock` |
| Shared Dagger module | commit SHA `# vX.Y.Z` | app `dagger.toml` module `source` (Dagger ignores `pin`) |
| Reusable workflows | commit SHA `# vX.Y.Z` | app `.github/workflows/{ci,release}.yml` |

Only Renovate moves versions. TypeScript stays below 7 until
typescript-eslint supports it.

## Repo layout

| Path | What |
|---|---|
| `templ/`, `spa/` | runnable template apps, both named `blank-slate`; `cmd/new` renames them |
| `shared-files.txt` | files both flavors carry byte for byte (`task shared-files:check`) |
| `dagger/` | shared Dagger module, its tests and fixture apps |
| `image/` | dev image, `ghcr.io/jwhumphries/app-base-dev` |
| `attest/` | sign and verify check attestations (`attest/README.md`) |
| `auth/` | Go module for sign-in: passwords, tokens, Google, GitHub, passkeys (`auth/README.md`) |
| `cmd/new/` | the scaffolding tool behind `task new` |
| `.github/workflows/checks.yml`, `release.yml` | reusable workflows apps call |
| `.github/workflows/ci.yml` | app-base's own PR checks, gated by the `required` job |
| `docs/` | this documentation |

## How the pieces fit

```
laptop                                   GitHub                      deploy
task dev ── compose: vite :8080 ─► air (Go)
task check ─► dagger check ─► app-base module (pinned) ─► lint, test, typecheck, format
git push ─► .githooks/pre-push ─► go tool attest run
             └─ dagger check on git archive of the tree, sign, push refs/notes/checks
                                         ci.yml ─► checks.yml: verify note or run checks
tag vX.Y.Z ────────────────────────────► release.yml: verify or check, publish image
                                           and chart by digest ─────► fly deploy <digest>
                                                                      helm upgrade (by hand)
```

- **Dev image.** Compose runs two services on it: `vite` (faces the browser
  on 8080, HMR, proxies pages and `/api` to Go) and `app` (air rebuilds Go;
  the templ flavor runs `go generate` first). The Dagger module uses the same
  image for bun steps, so dev and CI run the same tools.
- **Dagger module.** Apps carry no Dagger code. `dagger.toml` installs
  `github.com/jwhumphries/app-base/dagger` as `app-base` and holds its
  settings (`dagger/README.md`). The module's own generated code is committed;
  `task dagger:generate` refreshes it and CI fails when it is stale.
  `task check`, `lint`, `test`, `fmt`, `generate`, `build` and `release` all
  call it.
- **App generated output** (`*_templ.go`, `internal/static/dist`) is never
  committed. `go generate ./...` covers templ only; the Vite build is a
  container step (`task generate`). `dist/.gitkeep` keeps `go:embed`
  compiling on a fresh clone.
- **Backups.** Off by default. With `litestreamDbVar` set in `dagger.toml`,
  the release image runs the app under Litestream, which copies the sqlite
  database to an S3-compatible bucket about once a second and restores it when
  the volume is empty. It shares the file with the app's ncruces driver through
  ordinary SQLite locks, so do not build with the `sqlite3_flock` or
  `sqlite3_dotlk` tags, and keep WAL mode and the 5 s `busy_timeout`. See
  [deploy-fly.md](deploy-fly.md#backups).
- **attest.** The pre-push hook runs the checks on the exact tree being
  pushed and stores a signed note on it. CI trusts keys from
  `.attest/allowed_signers` on `main` and skips the checks when the note is
  valid. See [ci.md](ci.md).
- **Reusable workflows.** `checks.yml` (verify or run checks) and
  `release.yml` (verify or check, publish image and chart, deploy to fly).
  Apps call them pinned by SHA. See [ci.md](ci.md),
  [deploy-fly.md](deploy-fly.md), [deploy-helm.md](deploy-helm.md).
- **Renovate.** Apps extend `renovate-config:grouped`, `:dagger` and `:go`:
  one weekly grouped PR, one Dagger PR (engine, CLI and the module pin),
  one Go + golangci-lint PR, monthly lock file maintenance. One central
  workflow in renovate-config runs it for every listed repo.
