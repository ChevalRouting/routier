#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

: "${VERSION:?usage: VERSION=<version> build-site.sh}"
NODE_IMAGE="${NODE_IMAGE:-docker.io/library/node:24-bookworm-slim}"
CONTAINER="${CONTAINER:-$(command -v podman >/dev/null 2>&1 && echo podman || echo docker)}"

"$CONTAINER" run --rm \
	-v "$root/website:/src" \
	-v "$root/docs:/docs:ro" \
	-w /src \
	-e HOME=/tmp \
	-e npm_config_cache=/tmp/.npm-cache \
	-e SITE_URL="${SITE_URL:-https://routier.chevalrouting.org}" \
	-e REPO_URL="${PUBLIC_REPO_URL:-https://routier.chevalrouting.org/repo}" \
	-e SITE_COMMIT="${SITE_COMMIT:-$(git rev-parse --short HEAD)}" \
	-e SITE_VERSION="$VERSION" \
	"$NODE_IMAGE" \
	sh -c 'npm ci --no-audit --no-fund && sh scripts/version-dev.sh && npm run build'
