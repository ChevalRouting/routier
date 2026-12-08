#!/bin/sh
set -eu

usage='usage: REPO_TARGET=<directory> repo.sh <command>
  add <channel> <arch> <version> <release>   publish dist/<X.Y>/<arch> packages and the frr-*.APKINDEX.tar.gz builds,
                                             then prune the channel
  remove <channel> <arch> <version>-r<release>
  promote <arch> <version>-r<release> [vX.Y] copy a nightly build into stable
  prune <channel> <arch>                     drop packages older than KEEP_DAYS and nightly builds beyond NIGHTLY_KEEP
  reindex <channel> <arch>
  list
  iso <arch> [flavor] [nightly]              publish the newest dist/iso image of a flavor (installer), keep ISO_KEEP,
                                             or only the latest one under iso/nightly
  cloud <arch>                               publish the newest dist/cloud qcow2 image, keep ISO_KEEP
  counter next <arch> <version>              print the next release number of a version
  counter set <arch> <version> <release>
  site                                       mirror website/build into the directory, keeping repo/
  page                                       rewrite the index.html of every directory
  receive                                    unpack a tar of <X.Y>/<arch>/*.apk, iso/*.iso and cloud/*.qcow2 from stdin into dist/
<channel> is vX.Y/nightly or vX.Y/stable for the Alpine release X.Y; a bare nightly or
stable is the unversioned path that Alpine 3.23 installs use, also kept by v3.23 commands'

die() {
	echo "$*" >&2
	exit 1
}

receive() {
	inbox=$(mktemp "$root/dist/.receive.XXXXXX")
	trap 'rm -f "$inbox"' EXIT
	cat > "$inbox"
	tar -tf "$inbox" | while read -r name; do
		echo "$name" | grep -Eq '^(([0-9]+\.[0-9]+/)?(x86_64|aarch64)/[A-Za-z0-9._-]+\.apk|iso/[A-Za-z0-9._-]+\.iso|cloud/[A-Za-z0-9._-]+\.qcow2)$' || die "refusing $name"
	done
	tar -xf "$inbox" -C "$root/dist" --no-same-owner --no-same-permissions
	tar -tf "$inbox" | sed 's/^/received /'
}

[ $# -ge 1 ] || die "$usage"
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p "$root/dist/iso" "$root/dist/cloud" "$root/dist/x86_64" "$root/dist/aarch64"

if [ "$1" = receive ]; then
	[ $# -eq 1 ] || die "$usage"
	receive
	exit 0
fi

TARGET="${REPO_TARGET:?$usage}"
mkdir -p "$TARGET"
TARGET=$(CDPATH= cd -- "$TARGET" && pwd)
SIGN_KEY="${SIGN_KEY:-$root/routier.rsa}"
IMAGE="${REPO_IMAGE:-routier-repo:latest}"
CONTAINER="${CONTAINER:-$(command -v podman >/dev/null 2>&1 && echo podman || echo docker)}"
command_args="$*"

set -- -e TARGET=/target -e KEEP_DAYS -e NIGHTLY_KEEP -e ISO_KEEP -e REPO_URL -e SITE_URL \
	-v "$TARGET:/target" \
	-v "$root/scripts/repo:/repo:ro" \
	-v "$root/assets/browse-routier.html:/browse.html:ro" \
	-v "$root/dist/iso:/images/iso:ro" \
	-v "$root/dist/cloud:/images/cloud:ro"

case "$command_args" in
	site)
		[ -d "$root/website/build" ] && set -- "$@" -v "$root/website/build:/site:ro"
		;;
	add\ *)
		channel=$(echo "$command_args" | cut -d ' ' -f 2)
		pkgs="$root/dist/$(echo "$command_args" | cut -d ' ' -f 3)"
		case "$channel" in
			v[0-9]*/*) pkgs="$root/dist/$(echo "${channel%/*}" | cut -c 2-)/$(echo "$command_args" | cut -d ' ' -f 3)" ;;
		esac
		[ -d "$pkgs" ] && set -- "$@" -v "$pkgs:/pkgs:ro"
		;;
esac

if [ -f "$SIGN_KEY" ]; then
	set -- "$@" -v "$SIGN_KEY:/key/routier.rsa:ro" -v "$SIGN_KEY.pub:/key/routier.rsa.pub:ro"
fi

ALPINE_VERSION="${ALPINE_VERSION:-$(sed -n 's/^  ALPINE_VERSION: .*default "\([0-9.]*\)".*/\1/p' "$root/Taskfile.yml")}"
[ -n "$ALPINE_VERSION" ] || [ -n "${ALPINE_IMAGE:-}" ] || die "set ALPINE_VERSION or ALPINE_IMAGE"
export KEEP_DAYS="${KEEP_DAYS:-}" NIGHTLY_KEEP="${NIGHTLY_KEEP:-}" ISO_KEEP="${ISO_KEEP:-5}"
export REPO_URL="${PUBLIC_REPO_URL:-https://routier.chevalrouting.org/repo}" SITE_URL="${SITE_URL:-https://routier.chevalrouting.org}"
[ -n "${REPO_IMAGE:-}" ] || "$CONTAINER" build -q -t "$IMAGE" \
	--build-arg ALPINE_IMAGE="${ALPINE_IMAGE:-docker.io/library/alpine:$ALPINE_VERSION}" "$root/scripts/repo" >/dev/null

lock=
command -v flock >/dev/null 2>&1 && lock="flock $root/dist/.repo.lock"
exec $lock "$CONTAINER" run --rm "$@" "$IMAGE" $command_args
