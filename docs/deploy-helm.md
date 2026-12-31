# Deploy with Helm

Every app carries `chart/`. On a `vX.Y.Z` tag the release workflow packages
it as chart version `X.Y.Z` with `appVersion: vX.Y.Z` and `image.digest` set
to the digest it just pushed, then pushes it to
`oci://ghcr.io/<owner>/charts/<app>` (`dagger call app-base chart-push`). A
published chart therefore always runs the exact image its release built.

In git, `image.digest` is empty and the chart falls back to
`image.tag`, then to `appVersion` (`latest`). The release workflow refuses
to publish when `image.repository` in `values.yaml` is not the image it
pushes.

## Install or upgrade

```sh
helm registry login ghcr.io -u <user>            # only for private packages
task deploy:helm CHART_VERSION=1.2.3              # current kube context
task deploy:helm CHART_VERSION=1.2.3 NAMESPACE=apps VALUES=prod.yaml
```

The task prints the release, chart, version, namespace and context, then
runs `helm upgrade --install … --create-namespace --wait`. Without the task:

```sh
helm upgrade --install my-app oci://ghcr.io/<owner>/charts/my-app --version 1.2.3 -n my-app --create-namespace
helm show values oci://ghcr.io/<owner>/charts/my-app --version 1.2.3
```

Roll back with `helm rollback my-app -n my-app` or by installing an older
chart version.

## Values

| Key | Default | Notes |
|---|---|---|
| `image.repository` / `digest` / `tag` | GHCR image, digest stamped | digest wins over tag |
| `env` | log level, secure cookies | plain `MY_APP_*` variables |
| `existingSecret` | `""` | every key of that Secret becomes an env var |
| `persistence.*` | enabled, 1Gi, RWO | `existingClaim` to bring your own PVC |
| `ingress.*` | disabled | class, hosts, TLS |
| `resources` | 50m / 64Mi request, 256Mi limit | |
| `podSecurityContext` | uid/gid/fsGroup 10001, non-root | matches the image's `app` user |

Create the secret outside the chart, so nothing secret lives in values:

```sh
kubectl -n my-app create secret generic my-app-env --from-literal=MY_APP_SOME_SECRET=...
echo 'existingSecret: my-app-env' > values.local.yaml
task deploy:helm CHART_VERSION=1.2.3 VALUES=values.local.yaml
```

## sqlite on a PVC

- One replica, `Recreate` strategy, `ReadWriteOnce`: sqlite has one writer,
  so an upgrade stops the old pod before the new one mounts the volume.
- The PVC carries `helm.sh/resource-policy: keep`, so `helm uninstall`
  leaves the data. Delete it by hand when you mean to.
- The pod runs as uid 10001 with `fsGroup: 10001`, so the volume is
  writable without root. The chart sets `command` to the binary, which skips
  the image's root chown entrypoint that fly volumes need. It would skip
  Litestream too, **so an app with `litestreamDbVar` must set**
  `command: ["/usr/local/bin/with-litestream"]`, or it runs without backups.
  The variables are the ones in [deploy-fly.md](deploy-fly.md#backups).
- The root filesystem is read-only; `/tmp` is an `emptyDir`.

## GitOps

Point the tool at the OCI chart and pin the version; bump it in git per
release.

Flux:

```yaml
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: my-app, namespace: flux-system}
spec:
  url: oci://ghcr.io/<owner>/charts/my-app
  ref: {semver: "1.2.3"}
  interval: 10m
---
apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata: {name: my-app, namespace: my-app}
spec:
  chartRef: {kind: OCIRepository, name: my-app, namespace: flux-system}
  interval: 10m
  values:
    existingSecret: my-app-env
```

Argo CD: an `Application` with `repoURL: ghcr.io/<owner>/charts`,
`chart: my-app`, `targetRevision: 1.2.3`, and the OCI repo registered with
`enableOCI: true`. Renovate's flux and argocd managers can bump the pinned
version.
