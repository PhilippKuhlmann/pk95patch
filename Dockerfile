# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# PK95 Patch – update management for Linux and Windows clients.
#
#   docker buildx build --platform linux/amd64,linux/arm64 --build-arg VERSION=1.0.0 -t pk95patch .
#
# Needs BuildKit (cache mounts, COPY heredoc), like PK95 Monitoring. The Go stages run on the
# build platform and cross-compile (CGO_ENABLED=0).

ARG GO_VERSION=1.27
ARG ALPINE_VERSION=3.22
# The images are pinned by digest: a changed tag must not slip into a release unnoticed. Update
# both digests together with the versions (docker buildx imagetools inspect golang:1.27-alpine).
ARG GO_DIGEST=sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
ARG ALPINE_DIGEST=sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine@${GO_DIGEST} AS base
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .

# Agent binaries (names: internal/agentdist.FileName). In the image of a release CI puts the signed
# files of that release into signed-agents/ (ci.yml): agents install only signed updates. Without
# them the agents are built here and are never updated by the server.
FROM base AS agents
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	set -e; mkdir -p /out/agents; \
	if [ -f signed-agents/release.json ]; then cp signed-agents/* /out/agents/; exit 0; fi; \
	for arch in amd64 arm64; do \
		GOOS=linux GOARCH="$arch" go build -ldflags "-s -w -X main.version=${VERSION}" \
			-o "/out/agents/pk95patch-agent-linux-${arch}" ./cmd/pk95patch-agent; \
		GOOS=windows GOARCH="$arch" go build -ldflags "-s -w -X main.version=${VERSION}" \
			-o "/out/agents/pk95patch-agent-windows-${arch}.exe" ./cmd/pk95patch-agent; \
	done

FROM base AS server
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -ldflags "-s -w -X main.version=${VERSION}" -o /out/pk95patch .

FROM alpine:${ALPINE_VERSION}@${ALPINE_DIGEST}
ARG VERSION=dev
LABEL org.opencontainers.image.title="PK95 Patch" \
	org.opencontainers.image.description="Updates für Linux- und Windows-Clients überwachen und automatisch installieren" \
	org.opencontainers.image.source="https://github.com/PhilippKuhlmann/pk95patch" \
	org.opencontainers.image.version="${VERSION}"

# Packages fixed since the base image was made. ARG VERSION above makes every release run this anew: without it the
# build cache would keep the packages of the first build.
RUN apk upgrade --no-cache \
	&& apk add --no-cache ca-certificates tzdata \
	&& addgroup -S -g 10001 pk95patch \
	&& adduser -S -D -H -u 10001 -G pk95patch -h /data -s /sbin/nologin pk95patch \
	&& mkdir -p /data && chown 10001:10001 /data && chmod 0750 /data

COPY --from=agents /out/agents/ /opt/pk95patch/agents/
COPY --from=server /out/pk95patch /usr/local/bin/pk95patch

COPY --chmod=0755 <<'EOF' /usr/local/bin/pk95patch-healthcheck
#!/bin/sh
listen="${PK95PATCH_LISTEN:-:8445}"
port="${listen##*:}"
host="${listen%:*}"
case "$host" in
"" | 0.0.0.0 | "[::]") host=127.0.0.1 ;;
esac
scheme=https
case "$(printf '%s' "$PK95PATCH_NO_TLS" | tr -d ' ' | tr 'A-Z' 'a-z')" in
1 | true | yes | on) scheme=http ;;
esac
case "$(printf '%s' "$PK95_DEMO" | tr -d ' ' | tr 'A-Z' 'a-z')" in # the public demo speaks HTTP only
1 | true | yes | on) scheme=http ;;
esac
exec wget -q -T 5 --no-check-certificate -O /dev/null "${scheme}://${host}:${port}/api/session"
EOF

ENV PK95PATCH_LISTEN=":8445" \
	PK95PATCH_HTTP_REDIRECT="" \
	PK95PATCH_DATA_DIR="/data" \
	PK95PATCH_AGENT_DIR="/opt/pk95patch/agents" \
	PK95PATCH_PUBLIC_URL="" \
	PK95PATCH_INSTANCE="" \
	PK95PATCH_DEMO="" \
	PK95PATCH_NO_TLS="" \
	PK95_TRUSTED_PROXIES="" \
	PK95_DEMO=""

USER 10001:10001
VOLUME ["/data"]
EXPOSE 8445
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 CMD ["/usr/local/bin/pk95patch-healthcheck"]
ENTRYPOINT ["/usr/local/bin/pk95patch"]
