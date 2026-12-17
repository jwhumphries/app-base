# Migrating an existing app

Order: **BandWidth** (closest to `spa/`), **ReadWillBe** (`templ/`),
**therefore** (`spa/` plus a templ SSG hook), **blog**. One app at a time,
each a series of small PRs into its `dev` branch. Defects found on the way
get their own Linear ticket and their own PR.

Scaffold a reference copy of the matching flavor next to the app and copy
files from it rather than writing them by hand:

```sh
task new -- --flavor spa --name bandwidth --module github.com/jwhumphries/bandwidth --dir /tmp/bandwidth-ref
```

## PR sequence

Each step leaves the app releasable.

1. **Taskfile.** Replace `justfile` with the flavor's `Taskfile.yml`. Same
   task names as the template (`dev`, `check`, `lint`, `test`, `fmt`,
   `generate`, `build`, `release`, `setup`).
2. **Thin Dagger entry.** Delete `.dagger/` and the second `dagger.json`;
   the root `dagger.json` gets the `app-base` toolchain entry from the
   reference copy, with the app's settings as customizations (`appName`,
   `templ`, `dataDir`, `chownData`, `hook`, `goInclude`). `task check`
   must pass through it, so step 5 may need to land first with the strict
   configs held back.
3. **Compose dev on the dev image.** The flavor's `docker-compose.yml` and
   `.air.toml`; delete the per-app dev `Dockerfile` and the `frontend` image.
   Vite faces the browser on 8080 and proxies to Go.
4. **`go generate` and generated output.** `//go:generate go tool templ
   generate` in `internal/views`; templ pinned by a go.mod `tool` directive;
   Vite builds into `internal/static/dist` with a committed `.gitkeep` and
   `//go:embed all:dist`. `git rm --cached` every generated file and ignore
   it (copy the flavor's `.gitignore`).
5. **Lint configs and their fixes.** Copy `.golangci.yml`,
   `frontend/eslint.config.js`, `tsconfig*.json`, `.prettierrc.json` byte for
   byte. Fix the violations in follow-up PRs by area; never weaken the
   config. Expected counts are in the per-app sections; they predate the
   2026-12-15 afero rule, so expect extra `forbidigo` hits for raw `os`
   file calls (move them behind an injected `afero.Fs`).
6. **Workflows and hook.** The flavor's `.github/workflows/ci.yml` and
   `release.yml` (pinned to the current app-base release), `.githooks/`,
   `.attest/allowed_signers`, `task setup`, and `go get -tool
   github.com/jwhumphries/app-base/attest@vX.Y.Z`. Delete the old CI and
   publish workflows in the same PR. Set the `DOCKERHUB_USERNAME` and
   `DOCKERHUB_TOKEN` repo secrets ([ci.md](ci.md#docker-hub-login)). Then
   branch protection on `main` requiring `checks / checks` ([ci.md](ci.md)).
7. **Renovate.** `.github/renovate.json` extends `renovate-config:grouped`,
   `:dagger` and `:go`, with no `ignorePaths`. Delete the repo's
   `.github/workflows/renovate.yml` and add the repo to
   `RENOVATE_REPOSITORIES` in renovate-config, merged together.
8. **Deploy files.** `fly.toml` and `chart/` from the reference copy, keeping
   the app's region, sizing and volume name; `task release:tag` replaces any
   version file ([deploy-fly.md](deploy-fly.md),
   [deploy-helm.md](deploy-helm.md)). Keep the template's
   `rollingUpdate: null` under `strategy`: an existing Deployment that used
   RollingUpdate keeps that field under server-side apply (ArgoCD), and the
   switch to `Recreate` is rejected with `spec.strategy.rollingUpdate: Forbidden`.
9. **Slim AGENTS.md.** The flavor's AGENTS.md plus the app's real deviations
   from app-base; drop links to style-guides and anything the docs here
   already say. `CLAUDE.md` is a symlink to it, if kept.

Module paths become `github.com/jwhumphries/<app>` and the version variable
becomes `version.Version` in step 1 or 2, whichever first touches ldflags.

## BandWidth (M1, `spa`)

- `justfile`; `.dagger/` with its own pipeline (engine v0.21.4, unpinned
  images, `goimports@latest`); Vite outputs to `frontend/dist` and Dagger
  copies it into `internal/static/dist`; point Vite there directly.
- Go lint, 22: `forbidigo` 11 (`viper.Get*` in `runServer`), `depguard` 5
  (gorm in five handler files: move behind `repository.ErrNotFound`),
  `gosec` 3 (G124 on config-driven `Secure` cookies: reasoned nolint),
  `gochecknoglobals` 2, `sloglint` 1.
- Frontend lint, about 105 from the A2 dry run: 47 default exports, 20
  deprecated `FormEvent`, 5 `set-state-in-effect` (form state copied from
  query data); `tsc` 10.
- Repository methods take no `ctx`; the hand-written `http.Server` and
  shutdown become `echo.StartConfig{...}.Start(ctx, e)`.
- CI runs on `push: **` and builds three times on `main`; `publish.yml`
  deploys `:latest`, not the built digest. Both go in step 6.
- fly: app `bandwidth` in `ord`, one always-on machine. Keep
  `auto_stop_machines = false` and `min_machines_running = 1` (background
  jobs).

## ReadWillBe (M2, `templ`)

- Module `readwillbe` becomes `github.com/jwhumphries/readwillbe`;
  `versioninfo.Tag` becomes `version.Version`.
- Two `dagger.json` files that disagree (v0.20.8 and v0.21.11); CI uses the
  `.dagger/` one.
- `docker run` dev with a custom `cmd/dev` runner, templ proxy, esbuild and
  the standalone Tailwind CLI: all replaced by compose, air and Vite. Move
  the root `package.json` and `assets/js` into `frontend/`; add `@source` for
  `.templ` files in the CSS. htmx moves from unpkg to a bun dependency.
  air's `post_cmd` reload hook is wrong (it runs only when air exits); the
  flavor's reload ping replaces it.
- Untrack `static/js/bundle.js` and its map; drop `static_dev.go` (its `dev`-tag disk FS; Vite serves dev assets now).
- 13 handler files live in `cmd/readwillbe`: move them to
  `internal/handlers`.
- Go lint, 113: `forbidigo` 44 (22 viper and getenv reads in
  `model/config.go`, 15 `fmt.Print*`), `perfsprint` 30, `depguard` 17
  (pkg/errors in 8 files, logrus, bcrypt), `gochecknoglobals` 9,
  `testifylint` 8 (not in the flavor config; its copy exempts testify from
  depguard, recorded as a deviation in AGENTS.md, until the tests are
  converted), `gochecknoinits` 4, `gosec` 1.
  Frontend lint about 42, `tsc` 12.
- **logrus to slog** in its own PR before the lint fixes; sloglint hits
  appear only after it.
- **argon2id and DB sessions.** bcrypt and the gorilla signed-cookie store
  go; sessions move to the database (BandWidth's model). John is the only
  user: switch outright and set the password once after the migration, no
  rehash-on-login path. This also fixes the slow tests (bcrypt cost 12 per
  test user, 62 s under `-race`).
- DaisyUI 4 class names (`input-bordered` and others) fail the views
  conventions test; drop the gsi components and keep the template's few
  wrappers.
- Release: `.version` plus `version-check.yml` and a `release-image.yml`
  that runs the release twice give way to tags and the reusable release.
  The chart exists (`oci://ghcr.io/jwhumphries/charts`); realign it with the
  template's. Add `fly.toml`.

## therefore (M3, `spa` plus SSG)

- Module `therefore` becomes `github.com/jwhumphries/therefore`;
  `version.Tag` becomes `version.Version`.
- SSG: the toolchain entry's `hook` runs the SSG step after the Vite build
  and `goInclude` adds the embedded posts. If that is not enough, keep a
  small `.dagger/` module that calls the shared one. The `.dagger/go.mod`
  is missing today.
- Untrack the committed `*_templ.go` (they no longer compile against the
  pinned templ, so host `go test` fails in 4 packages).
- Go lint, 47: `contextcheck` 14 (SSG renders templ without the request
  context), `sloglint` 9 (global `slog.*`), `forbidigo` 7 (`viper.Get*` in
  `cmd`), `gochecknoglobals` 5, `gochecknoinits` 2. Frontend lint about 62
  (index keys, nullish coalescing), `tsc` 42, mostly
  `noUncheckedIndexedAccess`.
- `react-router-dom` 7 becomes `react-router` 8.
- `views.DevMode` / `THEREFORE_DEV` is dead config; delete it.
- CI is red at HEAD for a reason not yet found; find it before step 2.
- fly: `therefore-blog` in `iad`, scale to zero, but nothing publishes the
  image it deploys. The reusable release is its first publish path; add the
  chart.
- **HeroUI to DaisyUI** is a later, separate ticket (M5), after the stack
  migration.

## blog (M4, Hugo, no `frontend/`)

Done in one PR (blog#80, one commit per step) and released as v1.0.0. The
blog has only `main`, no `dev`.

- **Build:** the toolchain's `hugoDir: site` (app-base v0.4.0) builds the
  Hugo site into `internal/static/dist` and runs `hugo-build` in place of
  the bun checks. `.dagger/` goes.
- **Hugo runs in the official image** (`ghcr.io/gohugoio/hugo`, pinned by
  digest), with its own Go, Node.js and npm. No bun: Hugo starts `node`
  itself for Tailwind, with Node permission flags and a
  `module.registerHooks` import bun lacks. `site/hugo-docker-entrypoint.sh`
  (the image's own hook) runs `hugo mod npm pack` and `npm install`;
  compose runs the stock image for `task dev` (`hugo server` on :1313).
  The tailwindcss image, `site/Dockerfile` and `dev.sh` go.
- **Hugo 0.172** needs `site/config/_default/security.toml` allowing
  `tailwindcss` (`[exec]`, not `[security.exec]`, in a config dir), and
  `node_modules` below the site. Theme packages come from shiloh's
  `package.hugo.json`; `site/package.json` is generated and ignored.
- **shiloh v1.2.0** is required: earlier tags lack `@tailwindcss/cli`, and
  their Tailwind `@source` path missed `hugo_stats.json`.
- **Server:** root `main.go`, `internal/server` and `internal/compress`
  become `cmd/blog` (cobra, viper, slog, Echo v5) and `internal/site`, which
  keeps the brotli variants made at startup and adds the `/dir` to `/dir/`
  redirect, Hugo's `404.html` with a 404 and immutable caching for
  fingerprinted assets. Metrics stay on :9101 (fly `[[metrics]]`) with their
  own registry; 404s are labelled `unmatched`.
- Env renames: `PORT`, `METRICS_PORT`, `LOG_LEVEL` become `BLOG_ADDR`,
  `BLOG_METRICS_ADDR`, `BLOG_LOG_LEVEL`.
- **Renovate:** `site/go.mod` only pins Hugo modules, marked `// indirect`.
  The go preset disables indirect deps, and `go mod tidy` would drop them,
  so a rule re-enables that file with `postUpdateOptions: []`.
- `publish.yml` deployed `:latest` on every push to `main`; the reusable
  release deploys the tag's digest instead. fly: `blog-johnhumphries-dev`
  in `ord`, scale to zero, no volume. The chart has persistence off.
