# syntax=docker/dockerfile:1
# Vaultly web image (Slice 6.3): the built web app, as files behind Caddy, run
# by a user without rights (ADR-104). Build from apps/web:
#   docker build -f docker/web.Dockerfile apps/web
#
# Nothing about the instance is baked in: the browser calls the API on the
# same origin (/api/v1, routed by the reverse proxy), and SOURCE_URL is
# read when the server runs. One image serves any domain.

# Base images are pinned by digest (the tag says which release line);
# Dependabot updates the digests (.github/dependabot.yml).
FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY . .
# Same origin by default. Override only for an image whose API lives on
# another origin (that image then serves that deployment only, and runs with
# CONNECT_SRC set to that origin).
ARG VITE_API_URL=/api/v1
ENV VITE_API_URL=${VITE_API_URL}
RUN npm run build

# Port 3000 needs no privileges. With the capability its image gives the file,
# a container that drops them all couldn't start it.
FROM caddy:2-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 AS caddy
RUN setcap -r /usr/bin/caddy

FROM alpine:3@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS web
LABEL org.opencontainers.image.source="https://github.com/shravan-7/vaultly" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
# Caddy keeps nothing here; its housekeeping wants a place to write all the same.
ENV PORT=3000 SOURCE_URL="" CONNECT_SRC="" XDG_DATA_HOME=/tmp
COPY --from=caddy /usr/bin/caddy /usr/bin/caddy
# Up to 0.8.0 the image had Node.js, and docker-compose.yml checked its health
# with it. A deployment that keeps that file gets the same answer.
COPY --chmod=755 <<'EOF' /usr/local/bin/node
#!/bin/sh
exec wget -q -O /dev/null "http://127.0.0.1:${PORT:-3000}/healthz"
EOF
COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=build /app/dist /srv
USER 1000:1000
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${PORT:-3000}/healthz"
CMD ["caddy", "run", "--config", "/etc/caddy/Caddyfile"]
