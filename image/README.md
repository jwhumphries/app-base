# app-base-dev image

`ghcr.io/jwhumphries/app-base-dev` is the dev image for app-base apps. Docker
compose runs `air` and Vite in it, and the Dagger module uses it for bun
steps. Pin it by digest, not by tag.

## Contents

| Tool | Source |
|---|---|
| Go | `golang` alpine base image (tag and digest in the `FROM` line) |
| bun, `bunx`, `node` | copied from `oven/bun` alpine; `node` is a symlink to bun |
| air | `go install` at `AIR_VERSION` |
| git, curl, ca-certificates, tzdata | apk |
| build-base | apk, so `go test -race` (cgo) works |

Not included: templ (apps pin it with a go.mod `tool` directive),
golangci-lint (it must match its Go version, so lint runs in the
golangci-lint image) and the Tailwind binary (`@tailwindcss/vite` replaces
it). Renovate updates the `FROM` digests and the `# renovate:` marked `ARG`.

## Caches and users

The image runs as root by default but works under any uid
(`user: "1000:1000"` in compose). Caches live in fixed directories, each mode
1777:

| Path | Env var | Holds |
|---|---|---|
| `/cache/go-build` | `GOCACHE` | Go build and test cache |
| `/cache/go-mod` | `GOMODCACHE` | Go module downloads |
| `/cache/bun` | `BUN_INSTALL_CACHE_DIR` | bun package cache |
| `/home/dev` | `HOME` | anything else a tool writes under `$HOME` |

Mount named volumes on these paths. Docker copies the directory mode into a
new named volume, so the volume is writable by any uid. Use one uid per set
of volumes; files written by one uid are not always writable by another.

```yaml
volumes:
  - gobuild:/cache/go-build
  - gomod:/cache/go-mod
  - bun:/cache/bun
```

git's `safe.directory` is `*` system-wide, so `go build` can stamp VCS info
from a bind-mounted checkout owned by another uid.

## Build locally

```sh
task image:build     # docker build -> app-base-dev:local
task image:versions  # print go, bun, air and git versions
```

CI (`.github/workflows/dev-image.yml`) builds linux/amd64 and linux/arm64 on
pull requests that touch `image/`, and on `main` pushes `latest` and a
`YYYYMMDD-<sha>` tag with a build provenance attestation.
