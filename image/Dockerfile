FROM oven/bun:1.5.0-alpine@sha256:7e147893b5d516a55e86dddb9e2613c9ff255533f43d88ae870f5fc86e897645 AS bun

FROM golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS air
# renovate: datasource=go depName=github.com/air-verse/air
ARG AIR_VERSION=v1.68.0
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" github.com/air-verse/air@${AIR_VERSION}

FROM golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa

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
