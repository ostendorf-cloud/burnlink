# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

# Frontend stage: builds the Vue SPA bundle straight into cmd/burnlink/dist, the
# same path "task web:build" writes to locally. The Go build stage below only
# ever copies that directory out, never runs Node itself.
#
# Digest for node:26.13.1-bookworm-slim is the multi-platform image index
# (linux/amd64, linux/arm64, linux/ppc64le); re-resolve with
# "docker buildx imagetools inspect node:26.13.1-bookworm-slim" if this
# patch version ever moves. That command reports the index digest below,
# the same one a plain "docker pull" resolves against on either platform.
FROM node:26.14.0-bookworm-slim@sha256:c54438ba7af5c051f986abcbd084d07111a0c442343f3c27941806a4dddcb57c AS frontend

WORKDIR /src/web

# corepack no longer ships with Node: the Node.js TSC voted to stop bundling it
# by default starting with Node.js 25 (nodejs/corepack#722). npm still ships,
# so npm installs corepack first, then corepack installs the pinned pnpm
# version of PNPM_VERSION, the exact one mise.toml's "pnpm" tool resolves to, so
# the lockfile this stage reads was written by the same pnpm a local "task setup"
# installs. Renovate updates PNPM_VERSION through the regex manager in
# renovate.json, in the same pull request as the mise.toml pin (group "pnpm");
# internal/depsync fails when the two differ.
# renovate: datasource=npm depName=pnpm
ARG PNPM_VERSION=12.26.0
RUN npm install -g corepack@0.36.0 && corepack enable && corepack prepare "pnpm@${PNPM_VERSION}" --activate

COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

COPY web/ ./
# web/src/lib/crypto.ts imports the payload format from outside web/. The Go
# client embeds the same file.
COPY internal/payload/format.json /src/internal/payload/format.json

RUN pnpm run build

# Digest for golang:1.27.4-bookworm is the multi-platform image index
# (linux/amd64, linux/arm64, linux/386, linux/arm/v7, linux/ppc64le),
# matching mise.toml's pinned Go patch exactly. Re-resolve with
# "docker buildx imagetools inspect golang:1.27.4-bookworm" if this patch
# version ever moves; that command reports the index digest below.
FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY internal/ internal/
COPY --from=frontend /src/cmd/burnlink/dist cmd/burnlink/dist

# VERSION and COMMIT feed the build endpoint. Without them it reports "unknown",
# because the build context has no .git directory for the toolchain to read.
ARG VERSION=""
ARG COMMIT=""
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X github.com/ostendorf-cloud/burnlink/internal/buildinfo.Version=${VERSION} -X github.com/ostendorf-cloud/burnlink/internal/buildinfo.Commit=${COMMIT}" \
    -o /out/burnlink ./cmd/burnlink

# distroless/static-debian12 carries only a minimal root filesystem,
# ca-certificates and tzdata, no shell, no package manager. The ":nonroot" tag
# runs as uid/gid 65532, not root.
#
# Digest for gcr.io/distroless/static-debian12:nonroot is the multi-platform
# image index (linux/amd64, linux/arm64, linux/arm/v7, linux/s390x,
# linux/ppc64le); re-resolve with
# "docker buildx imagetools inspect gcr.io/distroless/static-debian12:nonroot"
# if this needs refreshing; that command reports the index digest below.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

COPY --from=build /out/burnlink /usr/local/bin/burnlink

# Matches the public listener and govue's own metrics listener (health,
# readiness, metrics); see cmd/burnlink/main.go.
EXPOSE 8080
EXPOSE 9090

# Numeric, not "nonroot:nonroot": the same uid/gid the base image's own
# nonroot user already resolves to, redundant but kept explicit.
USER 65532:65532

ENTRYPOINT ["/usr/local/bin/burnlink"]
