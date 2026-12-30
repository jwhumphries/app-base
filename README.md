# app-base

The base for jwhumphries Go web apps: two runnable template apps (templ-first
and React-first), the shared Dagger module they build with, the dev image
they run in, the canonical lint configs and the docs for the stack. New apps
are copied out of a template; existing apps migrate onto it.

## Quick start

Host tools: git, docker, [go-task](https://taskfile.dev), dagger and Go.

```sh
task new -- --flavor templ --name my-app --module github.com/jwhumphries/my-app --dir ../my-app
cd ../my-app && git add -A && git commit -m "Scaffold my-app"
task dev     # http://localhost:8080
task check   # every check through the pinned Dagger module
```

Then the one-time steps in [docs/new-app.md](docs/new-app.md).

## Docs

| Doc | What |
|---|---|
| [stack.md](docs/stack.md) | flavors, pinned versions, layout, how the pieces fit |
| [conventions.md](docs/conventions.md) | Go, React/TS and templ rules and what enforces each |
| [new-app.md](docs/new-app.md) | creating an app end to end |
| [ci.md](docs/ci.md) | attested pushes and the reusable workflows |
| [deploy-fly.md](docs/deploy-fly.md), [deploy-helm.md](docs/deploy-helm.md) | releases and deploys |
| [migration.md](docs/migration.md) | moving an existing app onto app-base |

## Layout

| Path | What |
|---|---|
| `templ/` | template app: Go + templ + htmx + React islands (Vite) |
| `spa/` | template app: React SPA (Vite) + Go JSON API |
| `cmd/new/` | `task new`: copies a flavor and renames it |
| `dagger/` | shared Dagger module and its tests |
| `image/` | dev image, `ghcr.io/jwhumphries/app-base-dev` |
| `attest/` | sign and verify check attestations |
| `auth/` | Go module for sign-in: passwords, tokens, Google, GitHub, passkeys ([README](auth/README.md)) |
| `docs/` | stack, conventions, new app, CI, deploy and migration docs |
| `.github/workflows/` | reusable `checks.yml` and `release.yml`, and app-base's own CI |
| `shared-files.txt` | files both flavors carry identically (`task shared-files:check`) |
| `Taskfile.yml` | go-task entry point (`task` lists tasks) |

## Releases

One `vX.Y.Z` tag versions the Dagger module, the reusable workflows and
`cmd/new`; `attest/vX.Y.Z` on the same commit versions the attest module.
New apps pin both. `auth/vX.Y.Z` versions the auth module, which an app adds
with `go get` when it needs sign-in.

## Working on app-base

```sh
task templ:dev                  # or spa:dev
task templ:check                # or spa:check
task new:test                   # scaffold both flavors and build them
task dagger:test attest:test auth:test shared-files:check workflows:check
task image:build image:versions
```
