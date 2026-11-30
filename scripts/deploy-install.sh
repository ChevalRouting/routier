#!/bin/sh
set -eu

arch=${1:?architecture required}
version=${2:?package version required}
upgrade=${3:-}
frr_mode=${4:-}
frr_build=${5:-}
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
case "$frr_mode" in
	'') ;;
	install|restart)
		case "$frr_build" in
			''|*[!a-zA-Z0-9._+~-]*) echo 'Invalid FRR package version.' >&2; exit 1 ;;
		esac
		[ -f "frr/$arch/APKINDEX.tar.gz" ] || { echo 'The FRR repository was not uploaded.' >&2; exit 1; }
		;;
	*) echo 'Unknown FRR mode.' >&2; exit 1 ;;
esac

install_frr() {
	if apk info -e "frr>$frr_build" >/dev/null 2>&1; then
		printf 'FRR newer than %s is installed; FRR left unchanged.\n' "$frr_build"
		return 0
	fi

	repository=${ROUTIER_PACKAGES:-/var/lib/routier-packages}
	repositories=${APK_REPOSITORIES:-/etc/apk/repositories}
	restart_log=${FRR_RESTART_LOG:-/var/log/routier-frr-restart.log}
	rm -rf -- "$repository.new"
	mkdir -p "$repository.new"
	cp -R frr/. "$repository.new/"
	rm -rf -- "$repository"
	mv "$repository.new" "$repository"
	grep -qxF "$repository" "$repositories" 2>/dev/null || printf '%s\n' "$repository" >> "$repositories"

	packages=frr
	for file in frr/"$arch"/frr-*-"$frr_build".apk; do
		[ -f "$file" ] || continue
		name=$(basename "$file" "-$frr_build.apk")
		if apk info -e "$name" >/dev/null 2>&1; then
			packages="$packages $name"
		fi
	done
	apk upgrade $packages
	for package in $packages; do
		if ! apk info -e "$package=$frr_build" >/dev/null 2>&1; then
			printf 'Expected %s-%s after installation.\n' "$package" "$frr_build" >&2
			exit 1
		fi
	done

	if [ "$frr_mode" = restart ]; then
		if ! rc-service frr restart </dev/null >"$restart_log" 2>&1; then
			cat "$restart_log" >&2
			exit 1
		fi

		printf 'FRR %s installed (%s) and restarted.\n' "$frr_build" "$packages"
	else
		printf 'FRR %s installed (%s); the running daemons keep the previous build until rc-service frr restart.\n' "$frr_build" "$packages"
	fi
}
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
if [ -f "$world" ] && grep -Eq '^(routier|frr)[a-z0-9-]*><' "$world"; then
	sed -E 's/^((routier|frr)[a-z0-9-]*)><.*/\1/' "$world" > "$world.new"
	cat "$world.new" > "$world"
	rm -f "$world.new"
fi
[ -z "$frr_mode" ] || install_frr
routier version
installed=$(cat /usr/share/routier/kernel-"${running##*-}" 2>/dev/null || true)
if [ -n "$installed" ] && [ "$installed" != "$running" ]; then
	printf 'Routier pins kernel %s; reboot to replace the running %s.\n' "$installed" "$running"
fi
