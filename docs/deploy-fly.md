# Deploy to fly.io

Every app carries `fly.toml`. Releases deploy an image **digest**, never a
tag: the release workflow publishes once and hands `<image>@sha256:…` to
`flyctl deploy --image`. `fly.toml` has no `[build]` image for that reason.

Template defaults: region `iad`, one shared-cpu 256 MB machine, a
`/data` volume for sqlite, `/healthz` check, `auto_stop_machines = "stop"`
with `min_machines_running = 0` (therefore's settings: a hobby app sleeps
when idle and wakes on the next request). Use BandWidth's always-on settings
(`auto_stop_machines = false`, `min_machines_running = 1`) for apps with
background jobs.

## One-time setup

```sh
fly apps create my-app
fly volumes create my_app_data --app my-app --region iad --size 1
fly secrets set --app my-app MY_APP_SOME_SECRET=...   # app secrets, if any
fly tokens create deploy --app my-app --expiry 8760h | gh secret set FLY_API_TOKEN
```

The volume name must match `[[mounts]] source` in `fly.toml`. The release
image starts as root, chowns `/data` (fly volumes mount root-owned), then
drops to the `app` user (uid 10001); that is the `dataDir` and `chownData`
setting in `dagger.json`.

fly pulls the image from GHCR. Make the package public (GitHub, package
settings) or deploys fail to pull. Private packages are untested.

Then opt in, in `.github/workflows/release.yml`:

```yaml
    with:
      fly: true
    secrets:
      FLY_API_TOKEN: ${{ secrets.FLY_API_TOKEN }}
```

With `fly: true` and no token the `fly` job fails before deploying.

## First deploy

```sh
task release:tag TAG=v0.1.0      # tags origin/main and pushes; the release workflow deploys
```

The run summary lists the image digest, the chart and the deploy.

## Redeploy or roll back

Any published digest can be deployed again from a laptop:

```sh
fly releases --app my-app --image          # digests that ran before
task deploy:fly DIGEST=sha256:<digest>     # refuses anything but a digest
```

The release run summary and `docker buildx imagetools inspect
ghcr.io/<owner>/my-app:vX.Y.Z` also show digests. The database stays on the
volume across deploys; a rollback does not roll back schema migrations.

## Env and secrets

Non-secret config goes in `fly.toml` `[env]` as `MY_APP_*` variables (the
app's viper prefix). Secrets go in `fly secrets set`, never in `fly.toml` or
the Taskfile. Setting a secret restarts the machine.
