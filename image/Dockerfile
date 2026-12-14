FROM oven/bun:1.4.5-alpine@sha256:da816670775f4c2b4e990b6b1847cf5540dcdc721a42033dd331ce7a88ba6a3b AS bun

FROM golang:1.27.5-alpine3.25@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS air
# renovate: datasource=go depName=github.com/air-verse/air
ARG AIR_VERSION=v1.67.6
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" github.com/air-verse/air@${AIR_VERSION}

FROM golang:1.27.5-alpine3.25@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1

RUN apk add --no-cache \
      build-base \
      ca-certificates \
      curl \
      git \
      libgcc \
      libstdc++ \
      tzdata \
 && git config --system --add safe.directory '*' \
 && mkdir -p /cache/go-build /cache/go-mod /cache/bun /home/dev /usr/local/bun-node-fallback-bin \
 && chmod 1777 /cache /cache/go-build /cache/go-mod /cache/bun /home/dev

ENV HOME=/home/dev \
    GOCACHE=/cache/go-build \
    GOMODCACHE=/cache/go-mod \
    BUN_INSTALL_CACHE_DIR=/cache/bun \
    BUN_RUNTIME_TRANSPILER_CACHE_PATH=0 \
    PATH=/go/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/bun-node-fallback-bin

COPY --from=air /go/bin/air /usr/local/bin/air
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN ln -s bun /usr/local/bin/bunx \
 && ln -s /usr/local/bin/bun /usr/local/bun-node-fallback-bin/node

WORKDIR /app
