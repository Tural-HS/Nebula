# syntax=docker/dockerfile:1.7
# Edge image: Caddy + the built Nebula web UI. Build from the repository root:
#   docker build -f deploy/production/web.Dockerfile -t nebula-web:<version> web
# (context is web/; web.Dockerfile.dockerignore keeps node_modules and test output out of it)

FROM node:26.14.0-alpine3.24@sha256:0b8e30cad39525bc7475b098af04fae90f37a981945a51bc129288087ec9129f AS build
WORKDIR /web
COPY package.json package-lock.json ./
# --ignore-scripts: no dependency lifecycle scripts run during the build (supply-chain hardening).
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts --no-audit --no-fund
COPY . .
# public/config.json is the dev config; production serves /config.json from Caddy instead.
RUN npm run build && rm -f dist/config.json && find dist -name '*.map' -delete

# Caddy 2.11.9 is rebuilt with fixed dependencies: the stock binary carries klauspost/compress v1.20.1
# (CVE-2026-116591, zstd DoS) and golang.org/x/net v0.60.0 (CVE-2026-78661, html DoS), and no Caddy
# release has the fixes yet. Drop this stage, and the COPY of /caddy below, once a caddy image ships
# compress >= 1.20.2 and x/net >= 0.62.0.
FROM golang:1.27.5-alpine3.24@sha256:b06f2e2c1335c73a9a528db388690cf5190e2d93d1352bfe962ddd2cfc21b968 AS caddy
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go install github.com/caddyserver/xcaddy/cmd/xcaddy@v0.4.7 \
 && xcaddy build v2.11.9 --output /caddy \
      --replace github.com/klauspost/compress=github.com/klauspost/compress@v1.20.5 \
      --replace golang.org/x/net=golang.org/x/net@v0.64.0 \
 && /caddy version

FROM caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0
# The rebuilt binary replaces the stock one, which carries file capabilities (cap_net_bind_service+ep):
# under no-new-privileges and cap_drop ALL such a binary cannot be executed. The copy has none; port
# 80/443 binding comes from the namespaced sysctl net.ipv4.ip_unprivileged_port_start=0 in compose.
# The base image lags Alpine security fixes (busybox CVE-2026-140044, OpenSSL CVE-2026-107494 and
# CVE-2026-124709 in caddy:2.11.9-alpine): take the fixed packages until a newer base is published.
RUN apk upgrade --no-cache busybox busybox-binsh ssl_client libssl3 libcrypto3 \
 && mkdir -p /data/caddy /config/caddy \
 && chown -R 65532:65532 /data /config
COPY --from=caddy --chmod=0755 /caddy /usr/bin/caddy
COPY --from=build /web/dist /srv
USER 65532:65532
