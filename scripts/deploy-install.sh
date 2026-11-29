#!/bin/sh
set -eu

arch=${1:?architecture required}
version=${2:?package version required}
upgrade=${3:-}
if [ "$(id -u)" != 0 ]; then
	if command -v doas >/dev/null 2>&1; then
		exec doas sh "$0" "$@"
	elif command -v sudo >/dev/null 2>&1; then
		exec sudo sh "$0" "$@"
	fi
	echo 'Deploy as root or install doas/sudo for privilege elevation.' >&2
	exit 1
fi

cd -- "$(dirname -- "$0")"
[ "$(apk --print-arch)" = "$arch" ] || { echo 'Host architecture changed; refusing install.' >&2; exit 1; }
if [ -n "$upgrade" ]; then
	if ! routier upgrade --help 2>/dev/null | grep -q -- '--release'; then
		echo 'The installed routier has no upgrade --release: deploy this version for the current Alpine release first.' >&2
		exit 1
	fi
	install -d -m 755 /etc/apk/keys
	install -m 644 routier.rsa.pub /etc/apk/keys/routier.rsa.pub
	exec routier upgrade --release "$upgrade" --packages "$(pwd)/repo" --dry-run
fi

if apk info -e "routier=$version" >/dev/null 2>&1; then
	echo 'This version is already installed. Bump VERSION or RELEASE to deploy a new build.' >&2
	exit 1
fi

install -d -m 755 /etc/apk/keys
install -m 644 routier.rsa.pub /etc/apk/keys/routier.rsa.pub
running=$(uname -r)
if apk info -e routier-nat64 >/dev/null 2>&1; then
	apk del routier-nat64
fi
apk update -q
apk add --upgrade ./routier.apk ./routier-openrc.apk ./routier-kernel.apk
for package in routier routier-openrc; do
	if ! apk info -e "$package=$version" >/dev/null 2>&1; then
		printf 'Expected %s-%s after installation.\n' "$package" "$version" >&2
		exit 1
	fi
done
world=${APK_WORLD:-/etc/apk/world}
if [ -f "$world" ] && grep -q '^routier[a-z-]*><' "$world"; then
	sed 's/^\(routier[a-z-]*\)><.*/\1/' "$world" > "$world.new"
	cat "$world.new" > "$world"
	rm -f "$world.new"
fi
routier version
installed=$(cat /usr/share/routier/kernel-"${running##*-}" 2>/dev/null || true)
if [ -n "$installed" ] && [ "$installed" != "$running" ]; then
	printf 'Routier pins kernel %s; reboot to replace the running %s.\n' "$installed" "$running"
fi
