# Blank Slate

A React SPA (Vite) served by a Go JSON API (Echo v5), from the app-base
`spa/` template. It ships one worked resource, notes, end to end.

Host tools: git, docker, [go-task](https://taskfile.dev), dagger and Go.
bun runs only in containers.

## Run

```sh
task dev        # http://localhost:8080: Vite with HMR, proxying /api and /healthz to Go (air)
task dev:logs   # follow both containers
task dev:stop   # stop; the database, caches and node_modules stay in named volumes
```

Config is `BLANK_SLATE_*` environment variables (`ADDR`, `LOG_LEVEL`,
`DB_PATH`, `SECURE_COOKIES`) or an optional `blank-slate.yaml` (`--config`).

## Test and build

```sh
task check      # Go lint + tests (-race), ESLint, typecheck, Prettier, Vitest
task lint       # golangci-lint and ESLint only
task test       # Go tests and Vitest only
task fmt        # format Go and frontend code in place
task generate   # Vite build into internal/static/dist (needed before go build serves the SPA)
task build      # bin/blank-slate with the frontend embedded
task release    # release image loaded into Docker as blank-slate:<version>
```

Everything runs through the shared Dagger module (`dagger.json` toolchain
`app-base`). `go build ./...` works on a fresh clone: the committed
`internal/static/dist/.gitkeep` keeps `go:embed` compiling.

## Attested pushes

```sh
task setup           # once per clone: use .githooks/pre-push, report what is missing
task attest:verify   # check the attestation for HEAD's tree
```

The pre-push hook runs `dagger check` on the committed tree being pushed,
signs the result and pushes it as a git note, so CI can skip the checks.
`git push --no-verify` skips it and CI runs the checks instead. Key setup and
details: `attest init` and app-base's `attest/README.md`.

## Release and deploy

```sh
task release:tag TAG=v0.1.0             # tag origin/main; the release workflow publishes
task deploy:fly DIGEST=sha256:<digest>  # deploy or roll back a published digest
task deploy:helm CHART_VERSION=0.1.0    # install the published chart in the current kube context
```

A `v*` tag runs `.github/workflows/release.yml`, which calls app-base's
reusable release workflow: verify-or-run the checks, publish
`ghcr.io/jwhumphries/blank-slate`, push the chart stamped with the image
digest, and deploy that digest to fly.io once `fly: true` is set. Pull
requests run `.github/workflows/ci.yml` (verify-or-run only). Setup: app-base
`docs/ci.md`, `docs/deploy-fly.md`, `docs/deploy-helm.md`.

## Layout

| Path | What |
|---|---|
| `cmd/blank-slate/` | cobra root, `runServer`, `newServer` (the route table) |
| `internal/config/` | the only reader of viper and the environment |
| `internal/handlers/` | handlers on one `API` struct, SPA fallback, error handler |
| `internal/repository/` | GORM + SQLite; the only package importing gorm |
| `internal/model/` | stored and JSON types |
| `internal/static/` | `//go:embed all:dist` of the Vite build |
| `version/` | `Version`, stamped with `-ldflags -X` |
| `frontend/src/api/` | the fetch client, API types and TanStack Query hooks |
| `frontend/src/pages/` | one route element per file |

Authentication is not in the template. The planned add-on is argon2id
password hashing with server-side sessions in the database (BandWidth's
approach). CSRF protection is Echo's `Sec-Fetch-Site` check on `/api`, with
no tokens. Browsers send that header only to https or localhost origins, so
in dev open `http://localhost:8080`, not a LAN address; non-browser clients
send `Sec-Fetch-Site: same-origin` on writes.
