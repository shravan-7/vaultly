# syntax=docker/dockerfile:1
# Vaultly API and worker images (Slice 6.3). Build from apps/api:
#   docker build -f docker/server.Dockerfile --target api    apps/api
#   docker build -f docker/server.Dockerfile --target worker apps/api
# Static Go binaries on distroless, as a non-root user, with no shell.

# Base images are pinned by digest (the tag says which release line);
# Dependabot updates the digests (.github/dependabot.yml).
# The build runs on the builder's own platform and cross-compiles for the
# target (amd64, arm64): no emulation, so multi-arch release builds are fast.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build
ARG TARGETOS=linux
ARG TARGETARCH
# The release, shown in the admin area (Slice 9.3); "dev" for a local build.
ARG VERSION=dev
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X github.com/shravan-7/vaultly/internal/buildinfo.Version=${VERSION}" -o /out/ ./cmd/api ./cmd/worker ./cmd/migrate
# The export volume's mount point, owned by the runtime user so a new named
# volume starts out writable (Slice 6.6).
RUN mkdir -p /rootfs/var/lib/vaultly/exports

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS base
LABEL org.opencontainers.image.source="https://github.com/shravan-7/vaultly" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
COPY --from=build --chown=65532:65532 /rootfs/ /
USER nonroot:nonroot

# The API, and the one-shot migrate command run as the database owner
# (`--entrypoint /usr/local/bin/migrate`).
FROM base AS api
COPY --from=build /out/api /out/migrate /usr/local/bin/
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/local/bin/api", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/api"]

FROM base AS worker
COPY --from=build /out/worker /usr/local/bin/
ENV WORKER_HEALTH_ADDR=127.0.0.1:8081
HEALTHCHECK --interval=10s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/local/bin/worker", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/worker"]
