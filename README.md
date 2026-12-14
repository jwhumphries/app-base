# app-base

The base for jwhumphries Go web apps: two runnable template apps (templ-first
and React-first), the shared Dagger module they build with, the dev image
they run in, the canonical lint configs and the docs for the stack. New apps
are copied out of a template; existing apps migrate onto it.

## Layout

| Path | What |
|---|---|
| `templ/` | template app: Go + templ + htmx + React islands (Vite) |
| `spa/` | template app: React SPA (Vite) + Go JSON API |
| `dagger/` | shared Dagger module and its tests |
| `image/` | dev image, `ghcr.io/jwhumphries/app-base-dev` |
| `attest/` | sign and verify check attestations |
| `docs/` | stack, conventions, CI, Renovate, deploy and migration docs |
| `.github/workflows/` | app-base's own CI, and later the reusable workflows |
| `Taskfile.yml` | go-task entry point (`task` lists tasks) |

## Status

Early. The dev image, the Dagger module and both templates (`spa/` and
`templ/`) exist. The attestation tool and docs are still to come.
`shared-files.txt` lists the config files both templates must carry
identically; `task shared-files:check` (a Go test at the repo root, also in
CI) enforces it.

## Quick start

Needs docker and [go-task](https://taskfile.dev).

```sh
task image:build     # build the dev image locally
task image:versions  # print the tool versions inside it
```

