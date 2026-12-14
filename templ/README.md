# Blank Slate

Server-rendered pages (Go, Echo v5, templ) with htmx and React islands,
from the app-base `templ/` template. It ships one worked resource, notes:
an htmx list with a validated create form and a confirmed delete, and a
React island that talks to the JSON API and tells htmx to refresh.

Host tools: git, docker, [go-task](https://taskfile.dev), dagger and Go.
bun runs only in containers.

## Run

```sh
task dev        # http://localhost:8080: Vite in front (HMR), proxying pages to Go (air)
task dev:logs   # follow both containers
task dev:stop   # stop; the database, caches and node_modules stay in named volumes
```

`.tsx` and `.css` edits hot-update in place. `.go` and `.templ` edits make
air run `go generate` and `go build -tags dev`; the restarted server pings
Vite, which reloads the browser.

Config is `BLANK_SLATE_*` environment variables (`ADDR`, `LOG_LEVEL`,
`DB_PATH`, `SECURE_COOKIES`, `DEV_RELOAD_URL`) or an optional
`blank-slate.yaml` (`--config`).

## Test and build

```sh
task check      # Go lint + tests (-race), ESLint, typecheck, Prettier, Vitest
task lint       # golangci-lint and ESLint only
task test       # Go tests and Vitest only
task fmt        # format Go, templ and frontend code in place
task generate   # templ code (go generate) and the Vite build into internal/static/dist
task build      # bin/blank-slate with the frontend embedded
task release    # release image loaded into Docker as blank-slate:<version>
```

Everything runs through the shared Dagger module (`dagger.json` toolchain
`app-base`, with `templ` on). On a fresh clone `go generate ./... && go
build ./...` works: the committed `internal/static/dist/.gitkeep` keeps
`go:embed` compiling. A binary built without the frontend refuses to start
and says to run `task generate`.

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
| `internal/handlers/` | handlers on one `App` struct, `Render`/`Fragment`/`Redirect`/`Trigger`, error handler |
| `internal/views/` | one `.templ` + `.go` pair per feature: pages (`XPage`), fragments, view models (`XVM`) |
| `internal/views/components/` | DaisyUI wrappers: `Alert`, `Toasts`, `Field`, `ConfirmModal` |
| `internal/repository/` | GORM + SQLite; the only package importing gorm |
| `internal/model/` | stored and JSON types |
| `internal/static/` | `//go:embed all:dist`, the Vite manifest helper, dev-server tags (`dev` tag) |
| `version/` | `Version`, stamped with `-ldflags -X` |
| `frontend/src/main.ts` | the one entry: htmx, its config, toasts, dialogs, islands |
| `frontend/src/islands/` | `<react-island>`, the typed lazy registry, one file per island |

## Patterns

- **Page or fragment, one URL.** `Render(c, status, page, fragment)` sends
  the fragment to htmx and the full page otherwise (`Vary: HX-Request`).
- **Mutations.** Success is a 303 redirect for plain forms (with a flash
  cookie) or a fragment swap plus `HX-Trigger` events for htmx. Validation
  errors re-render the form at 422, which htmx is configured to swap.
- **Errors.** One handler: JSON under `/api`, an alert swapped into
  `#toasts` for htmx, an HTML error or not-found page otherwise. Every 5xx
  is logged with its cause.
- **Toasts.** One channel, the `#toasts` container: server flashes, htmx
  error alerts, `HX-Trigger: {"toast": …}` and islands' `toast()`.
- **Islands.** Each has a typed Go constructor (`views.NoteDuplicate`) that
  renders `<react-island data-name data-props>` around a required no-JS
  fallback, and a lazy entry in `frontend/src/islands/registry.ts`. The
  element mounts itself on insertion (including htmx swaps) and unmounts on
  removal. Islands tell htmx to refresh with body events
  (`notes-changed`, see `frontend/src/events.ts`).

Authentication is not in the template. The planned add-on is argon2id
password hashing with server-side sessions in the database. CSRF
protection is Echo's `Sec-Fetch-Site` check on every route, with no tokens.
Browsers send that header only to https or localhost origins, so in dev
open `http://localhost:8080`, not a LAN address.
