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
setting in `dagger.toml`.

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

## Backups

Off by default. An app opts in to continuous backup with
[Litestream](https://litestream.io), which copies every change to a bucket
about once a second and restores the database when the volume is empty.

1. Name the variable that holds the database path in `dagger.toml`, then
   release:

   ```toml
   [modules.app-base.settings]
   litestreamDbVar = "MY_APP_DB_PATH"
   ```

2. Create a private Tigris bucket. This sets `BUCKET_NAME`,
   `AWS_ENDPOINT_URL_S3`, `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` as
   secrets on the app:

   ```sh
   fly storage create --app my-app
   ```

3. Set the rest in `fly.toml`. `kill_timeout` goes above the first table; the
   default of 5 s can cut off the last upload.

   ```toml
   kill_timeout = "30s"

   [env]
     MY_APP_DB_PATH = "/data/my_app.db"
     LITESTREAM_PATH = "my-app"
     AWS_REGION = "auto"
   ```

Any S3-compatible store works with the same six variables. All of them and the
database path are required: if one is missing, the image names it and exits.
To run the image without backups, for example on a laptop, set
`LITESTREAM_DISABLED=true`; it logs a warning.

Only one machine may write to a `LITESTREAM_PATH`. Never point a laptop or a
staging app at the production one.

### Check that a backup exists

```sh
fly ssh console --app my-app -C "litestream ltx -level all /data/my_app.db"
fly logs --app my-app | grep level=ERROR
```

The first lists the files in the bucket; the newest `created` should match the
last write. Check both after setup and after changing the keys. With wrong keys
an app whose volume is empty refuses to start, but **one that already has its
database starts and only logs errors**.

To get an alert, make a check at a service that expects regular pings, such as
healthchecks.io, and store its URL (optional):

```sh
fly secrets set --app my-app LITESTREAM_HEARTBEAT_URL=https://...
```

Litestream requests it every 5 minutes while replication works and stops when
it fails, so the service alerts on silence. Two limits: an app that sleeps when
idle also goes silent, so use it with `min_machines_running = 1` and
`auto_stop_machines = false`; and keys that break while the app runs show up
only at the next write or restart.

The real check is a restore, which does not touch the live database:

```sh
fly ssh console --app my-app -C "litestream restore -integrity-check full -o /tmp/check.db /data/my_app.db"
```

### Restore

**Lost volume:** create a new one and deploy. The app finds no database,
restores the latest copy, then starts.

**An earlier state**, such as before a bad migration: restore beside the live
database, then point the app at the copy.

```sh
fly ssh console --app my-app -C "litestream restore -timestamp 2026-01-31T09:00:00Z -o /data/restored.db /data/my_app.db"
```

In `fly.toml` set `MY_APP_DB_PATH = "/data/restored.db"` and a new
`LITESTREAM_PATH`, such as `my-app-2`, and deploy. The old database and its
backup stay as they were.

Daily snapshots are kept for 7 days, so a restore can reach back at least 6
days and at most 7, once the backup is that old. The changes between snapshots
are kept as long as the snapshots: to about 1 s for the last 5 minutes and to
30 s before that. The bucket holds about eight compressed copies of the
database plus a week of changes.

### What can be lost

- A clean stop or deploy uploads everything first. The one exception is a
  database created within the last second, which uploads at the next start.
- A crash that keeps the volume loses nothing: the next start uploads the rest.
- If the machine and its volume are lost together, so are the last seconds of
  writes: up to 1 s in tests at 250 writes a second, up to 4 s at full load.
