# Creating an app

## 1. Scaffold

From an app-base checkout (host tools: git, Go):

```sh
task new -- --flavor templ --name my-app --module github.com/jwhumphries/my-app --dir ../my-app
```

Or without a checkout, at a release:

```sh
go run github.com/jwhumphries/app-base/cmd/new@vX.Y.Z --flavor spa --name my-app \
  --module github.com/jwhumphries/my-app --dir my-app
```

| Flag | Default | Meaning |
|---|---|---|
| `--flavor` | | `templ` or `spa` ([stack.md](stack.md#flavors)) |
| `--name` | | kebab-case, at most 30 characters; becomes `my_app`, `MY_APP`, `My App` |
| `--module` | | Go module path |
| `--dir` | | created, or must be empty |
| `--owner` | from `github.com/<owner>/…` | owner of `ghcr.io/<owner>/<name>` and `oci://ghcr.io/<owner>/charts` |
| `--license` | `agpl-3.0` | `agpl-3.0`, `mit` or `none` |
| `--holder`, `--year` | `git config user.name`, this year | copyright line in `LICENSE` (MIT) and the README |
| `--ref` | `HEAD` of the checkout; the tool's version with `go run` | app-base commit the template is copied from |
| `--pin` | newest `vX.Y.Z` tag at or before `--ref` | app-base release the app builds against |
| `--commit` | off | make the first commit |
| `--offline` | off | skip `go get` for attest (run `go mod tidy` later) |

What it does:

1. `git archive <ref> <flavor>/`: tracked files only, modes and symlinks
   kept, generated and ignored files never copied.
2. Renames every spelling of `blank-slate` and the template module path:
   Go imports, ldflags path, `cmd/<name>/`, env prefix, compose project and
   volumes, Taskfile vars, `fly.toml` app and volume, chart name and image,
   `package.json`, README and AGENTS.md.
3. Pins the release: `dagger.json` toolchain
   `github.com/jwhumphries/app-base/dagger@<pin>` with its commit `pin`,
   the reusable workflows `@<sha> # <pin>`, and
   `go get -tool github.com/jwhumphries/app-base/attest@<pin>`.
4. Writes `LICENSE`, then `git init -b main`.
5. Fails, removing what it wrote, if any spelling of the placeholder is left.

Copy and pin from the same release. When `--ref` is newer than `--pin` the
tool says so: the pinned module and workflows may lack what the template
uses.

## 2. Run it

```sh
cd ../my-app
git add -A && git commit -m "Scaffold my-app"
task dev          # http://localhost:8080; edits to .go, .templ, .tsx and .css reload
task check        # every check through the pinned Dagger module
task dev:stop
```

## 3. Attested pushes (once per machine, then once per clone)

```sh
task setup                 # core.hooksPath=.githooks; lists what is missing
go tool attest init        # key and identity steps; --write adds the allowed_signers line
git add .attest/allowed_signers && git commit -m "Trust my attest key"
```

Use a dedicated ed25519 key per machine in the macOS ssh-agent
(`attest/README.md`). CI trusts `.attest/allowed_signers` from `main` only, so
the line must reach `main` before notes verify.

## 4. GitHub

```sh
gh repo create jwhumphries/my-app --private --source . --push
```

- Protect `main` (ruleset or branch protection): require a pull request, the
  status check `checks / checks`, and branches up to date. Turn on "Allow
  auto-merge" so Renovate can merge its PRs ([ci.md](ci.md)).
- Secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` (read-only Docker Hub
  token), so CI's image pulls are not rate limited
  ([ci.md](ci.md#docker-hub-login)).
- Packages: the first release creates `ghcr.io/<owner>/my-app`. Make it
  public, or fly cannot pull it.

## 5. Renovate

`.github/renovate.json` already extends the presets. In renovate-config, add
`jwhumphries/my-app` to `RENOVATE_REPOSITORIES` in
`.github/workflows/renovate.yml`. The app has no Renovate workflow of its
own.

## 6. fly.io

```sh
fly apps create my-app
fly volumes create my_app_data --app my-app --region iad --size 1
fly tokens create deploy --app my-app --expiry 8760h | gh secret set FLY_API_TOKEN
```

Then set `fly: true` in `.github/workflows/release.yml`. Details and rollback:
[deploy-fly.md](deploy-fly.md).

## 7. Helm chart

Nothing to create: the release pushes `oci://ghcr.io/<owner>/charts/my-app`
at the tag's version, stamped with the image digest. Installing it is
`task deploy:helm CHART_VERSION=X.Y.Z` ([deploy-helm.md](deploy-helm.md)).

## 8. First release

```sh
task release:tag TAG=v0.1.0
```
