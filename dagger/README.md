# dagger

The shared Dagger module (Go SDK, engine v1.0.0) that checks, builds and
releases app-base apps. Apps carry no Dagger code: their `dagger.toml` installs
the module and holds its constructor arguments as settings.

## Use it from an app

```toml
[modules.app-base]
source = "github.com/jwhumphries/app-base/dagger@918ac6b9063f8ac62b4757e85ceba385f6ee8c05" # v0.5.1
legacy-default-path = true

[modules.app-base.settings]
appName = "my-app"
templ = true
dataDir = "/data"
chownData = true
```

Put the commit in `source`: Dagger ignores a `pin` key. `legacy-default-path`
makes the module read the app's directory. `appName` also names the released
image.

Then `dagger check` (or `dagger call app-base check`), `dagger call app-base
build --version v1.2.3 export --path bin/my-app`, and so on.
`dagger call app-base settings` prints the resolved settings.

Customization keys (all optional; list values are comma-separated text,
booleans are `"true"`/`"false"`):

| Key | Default | Meaning |
|---|---|---|
| `source` (`defaultPath`) | `/` (git root) | App root; app-base's own templates set it |
| `appName` | last element of the go.mod module path | Binary and chart name |
| `cmdPath` | `./cmd/<appName>` | Main package |
| `versionVar` | `version.Version` | `-X <module>/<versionVar>=<version>` |
| `frontendDir` | `frontend` | Vite app with `package.json` and `bun.lock` |
| `distPath` | `internal/static/dist` | Vite output, embedded by Go |
| `templ` | `false` | Run `go generate ./...` before compiling |
| `race` | `true` | `go test -race` |
| `hook` | none | Command run after the Vite build, before `go build` (SSG) |
| `goInclude` | none | Extra globs Go needs, such as `go:embed` inputs |
| `hugoDir` | none | Hugo site built into `distPath` in place of Vite; no `frontendDir` needed |
| `chartDir` | `chart` | Helm chart; `values.yaml` needs an `image.digest` key |
| `dataDir` | none | Directory in the release image owned by the app user |
| `chownData` | `false` | Start as root, chown `dataDir`, then drop to the app user |
| `litestreamDbVar` | none | Name of the environment variable that holds the sqlite path, such as `MY_APP_DB_PATH`; the release image then backs that database up with Litestream ([docs/deploy-fly.md](../docs/deploy-fly.md#backups)) |

## Functions

- `check`: every check below in parallel; reports every failure.
- `lint-go`, `test-go [--run] [--pkg]`, `lint-js`, `typecheck`,
  `format-check`, `test-js`, `templ-fmt` (templ apps only): one check each.
  `lint-go` and `test-go` run twice, for the default build and with
  `-tags dev`. `templ-fmt` lists `.templ` files that `templ fmt` would
  change. The bun checks run the `lint`, `typecheck`, `format:check` and
  `test` package scripts.
- `hugo-build` (Hugo apps, in place of the bun checks): the site builds.
  It runs in the official Hugo image (pinned in `images.go`), which has
  the Go, Node.js and npm Hugo uses: `hugo mod npm pack`, `npm install`,
  then `hugo --gc --minify`. The site's own `package.json` holds its
  packages; pack adds the theme modules' workspace. Sites must allow
  `^tailwindcss$` in `security.exec.allow`.
- `generate`: templ output and the Vite (or Hugo) build, to export over the app.
- `hugo`: the built Hugo site.
- `build [--version] [--platform]`: static binary, frontend embedded.
- `release [--version] [--platform]`: alpine image, non-root `app` user.
- `publish --image --tags [--platforms] [--username --token]`: pushes the
  release image, returns `image@sha256:…`.
- `chart --version --image-digest`, `chart-push … --registry oci://…`.
- `fmt`: gofmt/goimports, `templ fmt` and prettier (not for Hugo apps), as a changeset.
- `go-check-base`, `go-build-base`, `bun-base`, `go-source`,
  `frontend-source`, `frontend`: building blocks for an app's own module.

## Cache rules

1. Each check gets only its sources: Go checks get Go files, `go.mod`,
   `go.sum`, `.templ` files and the dist `.gitkeep`; bun checks get only
   `frontendDir`.
2. A complete `+ignore` list on `source`.
3. `bun install --frozen-lockfile` from `package.json` and `bun.lock`
   before the source copy; `go mod download` before the Go source copy.
4. Every image is a digest-pinned constant with a `// renovate:` marker.
5. Cache volumes for the Go module and build caches, golangci-lint and bun.
6. Go lint and test run in the golangci-lint image, whose Go matches the
   linter; Go and golangci-lint move together.

`task dagger:cache-demo` shows it. Measured 2026-12-14 on an M4 Pro:

| Step | Isolated engine | Warm engine | Execs that ran |
|---|---|---|---|
| First run | 84.8 s | 0.9 s | all |
| No change | 0.6 s | 0.7 s | none |
| README edit | 0.6 s | 0.8 s | none |
| Go edit | 0.9 s | 1.1 s | Go lint, Go test |
| `.tsx` edit | 2.0 s | 2.0 s | the four bun scripts |

## Tests

`task dagger:test` runs `tests/` against the fixture apps in `testdata/`. The
Litestream tests use the `spa/` template, because the fixtures have no
database, and a local S3 server.
`task dagger:check-fixtures` runs `dagger check` in each fixture through its
`dagger.toml`. `task dagger:generate` refreshes the committed generated code.
