# a2ax — A2A v1.0 gateway for an existing agent service
#
# Stage 1 builds two static binaries from one module: the gateway and the
# bundled mock upstream used by docker-compose.yml. Stage 2 is a non-root
# runtime image. There is no database and no writable state: the declarative
# config is mounted read-only, credentials come from the process environment,
# and TLS is expected to be terminated by a fronting proxy.
#
# Build & run:
#   cp .env.example .env            # set A2AX_INBOUND_TOKEN
#   docker compose up -d --build
#   curl -s http://127.0.0.1:8080/.well-known/agent-card.json
#
# Optional build args:
#   BUILD_PROXY   HTTP(S) proxy for `go mod download`; use --network=host when
#                 the proxy listens on the host loopback.
#   GOPROXY       Go module proxy (default: goproxy.cn, then direct).
#   ALPINE_MIRROR Mirror root for apk add (default: mirrors.aliyun.com).
#   APK_TIMEOUT   Seconds allowed per apk attempt (default: 60).
#
# The image intentionally has no version command: a2ax exposes no /version or
# build-stamp endpoint, so passing VERSION only changes the Compose image tag.

# ---------- build ----------
FROM golang:1.27.3-alpine AS build

ARG BUILD_PROXY=
ARG GOPROXY=https://goproxy.cn,direct

ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOPROXY=${GOPROXY} \
    GOFLAGS=-mod=mod \
    HTTP_PROXY=${BUILD_PROXY} \
    HTTPS_PROXY=${BUILD_PROXY} \
    http_proxy=${BUILD_PROXY} \
    https_proxy=${BUILD_PROXY}

WORKDIR /src

COPY go.mod go.sum ./
# BUILD_PROXY commonly points at 127.0.0.1 on the host, which is not reachable
# from the bridge network. Retry without it before failing with a clear hint.
RUN go mod download || \
    env -u HTTP_PROXY -u HTTPS_PROXY -u http_proxy -u https_proxy go mod download || \
    { echo "go mod download failed: pass --build-arg BUILD_PROXY=<proxy> with --network=host, or --build-arg GOPROXY=<mirror>"; exit 1; }

COPY a2ax.go ./
COPY cmd ./cmd
COPY internal ./internal
COPY examples ./examples

RUN mkdir -p /out && \
    go build -trimpath -ldflags="-s -w" -o /out/a2ax ./cmd/a2ax && \
    go build -trimpath -ldflags="-s -w" -o /out/mock-agent ./examples/mock-agent

# ---------- runtime ----------
FROM alpine:3.21

ARG BUILD_PROXY=
ARG ALPINE_MIRROR=https://mirrors.aliyun.com
ARG APK_TIMEOUT=60

# BusyBox wget already backs the healthcheck; ca-certificates and tzdata support
# outbound HTTPS and readable timestamps. The proxy is command-local so it does
# not survive into the running container and proxy the gateway's own upstreams.
RUN sed -i "s|https://dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories && \
    ( http_proxy="${BUILD_PROXY}" https_proxy="${BUILD_PROXY}" \
        timeout "${APK_TIMEOUT}" apk add --no-cache ca-certificates tzdata || \
      timeout "${APK_TIMEOUT}" apk add --no-cache ca-certificates tzdata || \
      { echo "apk add failed: retry with --build-arg ALPINE_MIRROR=https://dl-cdn.alpinelinux.org"; exit 1; } ) && \
    addgroup -g 10001 a2ax && \
    adduser -D -u 10001 -G a2ax a2ax && \
    mkdir -p /etc/a2ax

WORKDIR /app
COPY --from=build /out/a2ax /app/a2ax
COPY --from=build /out/mock-agent /app/mock-agent
# Container-ready config: listens on 0.0.0.0 and points at the bundled `demo`
# service. Compose mounts over it at the same path.
COPY deploy/a2ax.docker.yml /etc/a2ax/a2ax.yml

ENV TZ=UTC

USER a2ax
EXPOSE 8080

# The Agent Card is intentionally public, so it doubles as a safe health probe.
HEALTHCHECK --interval=15s --timeout=5s --start-period=5s --retries=5 \
    CMD wget -qO- http://127.0.0.1:8080/.well-known/agent-card.json >/dev/null || exit 1

ENTRYPOINT ["/app/a2ax"]
CMD ["serve", "--config", "/etc/a2ax/a2ax.yml", "--env-file="]
