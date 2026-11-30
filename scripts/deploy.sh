#!/bin/sh
set -eu

host=${1:?usage: deploy.sh user@host version release}
version=${2:?version required}
release=${3:?release required}
upgrade=${UPGRADE_RELEASE:-}
wanted=${DEPLOY_ALPINE:-}
frr_mode=${DEPLOY_FRR:-}
case "$host" in
	-*|*[!a-zA-Z0-9_.@:\[\]-]*)
		echo 'Use an SSH hostname, user@host, or SSH config alias for HOST.' >&2
		exit 1
		;;
esac
case "$version" in
	''|*[!a-zA-Z0-9._+~-]*) echo 'Invalid package version.' >&2; exit 1 ;;
esac
case "$release" in
	''|*[!0-9]*) echo 'RELEASE must be a nonnegative integer.' >&2; exit 1 ;;
esac

case "$frr_mode" in
	''|0) frr_mode= ;;
	1|install) frr_mode=install ;;
	restart) ;;
	*) echo 'DEPLOY_FRR takes install (or 1) or restart.' >&2; exit 1 ;;
esac
if [ -n "$frr_mode" ] && [ -n "$upgrade" ]; then
	echo 'DEPLOY_FRR cannot be combined with UPGRADE_RELEASE.' >&2
	exit 1
fi

valid_alpine() {
	case "$1" in
		*[!0-9.]*|*.*.*|.*|*.) return 1 ;;
		*.*) return 0 ;;
		*) return 1 ;;
	esac
}

for value in "$upgrade" "$wanted"; do
	[ -z "$value" ] || valid_alpine "$value" || { echo 'UPGRADE_RELEASE and DEPLOY_ALPINE take an Alpine release (X.Y).' >&2; exit 1; }
done

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
arch=$(ssh -- "$host" 'apk --print-arch')
case "$arch" in
	x86_64|aarch64) ;;
	*) printf 'Unsupported Alpine architecture: %s\n' "$arch" >&2; exit 1 ;;
esac

running=$(ssh -- "$host" 'cut -d. -f1,2 /etc/alpine-release')
valid_alpine "$running" || { printf 'Cannot read the Alpine release of %s: %s\n' "$host" "$running" >&2; exit 1; }
alpine=${upgrade:-$running}
if [ -n "$upgrade" ] && [ "$upgrade" = "$running" ]; then
	printf '%s already runs Alpine %s; deploy without UPGRADE_RELEASE.\n' "$host" "$running" >&2
	exit 1
fi

if [ -n "$wanted" ] && [ "$wanted" != "$alpine" ]; then
	printf '%s runs Alpine %s, refusing to deploy a build for Alpine %s. Move the router first with UPGRADE_RELEASE=%s.\n' \
		"$host" "$running" "$wanted" "$wanted" >&2
	exit 1
fi

dist="$root/dist/$alpine/$arch"
package="$dist/routier-$version-r$release.apk"
openrc="$dist/routier-openrc-$version-r$release.apk"
index="$dist/routier-$version-r$release.APKINDEX.tar.gz"
if [ ! -f "$package" ] || [ ! -f "$openrc" ] || { [ -n "$upgrade" ] && [ ! -f "$index" ]; }; then
	"${TASK_BIN:-task}" --dir "$root" apk "ARCH=$arch" "VERSION=$version" "RELEASE=$release" "ALPINE_VERSION=$alpine" \
		"CONTAINER=${CONTAINER:-docker}" "LOCAL_ANYK=${LOCAL_ANYK:-0}" "PODMAN_TTY=${PODMAN_TTY:-}"
else
	printf 'Using existing Routier %s-r%s packages for Alpine %s %s\n' "$version" "$release" "$alpine" "$arch"
fi

flavor=$(ssh -- "$host" 'uname -r' | sed 's/.*-//')
kernel="$dist/routier-kernel-$flavor-$version-r$release.apk"
[ -f "$kernel" ] || { printf 'No routier-kernel-%s package for this release; add the flavor to kernels/%s.\n' "$flavor" "$alpine" >&2; exit 1; }

for file in "$package" "$openrc" "$kernel" "$root/routier.rsa.pub"; do
	[ -f "$file" ] || { printf 'Missing deployment artifact: %s\n' "$file" >&2; exit 1; }
done

pinned=$(awk -v flavor="$flavor" '$1 == flavor { print $2 }' "$root/kernels/$alpine" 2>/dev/null || true)
built=$(tar -xzOf "$kernel" .PKGINFO 2>/dev/null | sed -n "s/^depend = linux-$flavor=//p")
if [ -z "$pinned" ] || [ "$built" != "$pinned" ]; then
	printf '%s depends on linux-%s=%s but kernels/%s pins %s: it was not built for Alpine %s.\n' \
		"$(basename "$kernel")" "$flavor" "${built:-?}" "$alpine" "${pinned:-nothing}" "$alpine" >&2
	exit 1
fi

frr_build=
frr_files=
if [ -n "$frr_mode" ]; then
	apkbuild="$root/packaging/frr/$alpine/APKBUILD"
	[ -f "$apkbuild" ] || { printf 'No FRR package source for Alpine %s in packaging/frr/%s.\n' "$alpine" "$alpine" >&2; exit 1; }
	frr_build=$(awk -F= '$1 == "pkgver" { v = $2 } $1 == "pkgrel" { r = $2 } END { if (v != "") print v "-r" r }' "$apkbuild")
	case "$frr_build" in
		''|*[!a-zA-Z0-9._+~-]*) printf 'Cannot read the FRR version from %s.\n' "$apkbuild" >&2; exit 1 ;;
	esac
	frr_index="$dist/frr-$frr_build.APKINDEX.tar.gz"
	if [ ! -f "$frr_index" ]; then
		"${TASK_BIN:-task}" --dir "$root" frr "ARCH=$arch" "VERSION=$version" "RELEASE=$release" "ALPINE_VERSION=$alpine" \
			"CONTAINER=${CONTAINER:-docker}" "PODMAN_TTY=${PODMAN_TTY:-}"
	else
		printf 'Using existing FRR %s packages for Alpine %s %s\n' "$frr_build" "$alpine" "$arch"
	fi
	[ -f "$frr_index" ] || { printf 'Missing deployment artifact: %s\n' "$frr_index" >&2; exit 1; }
	for name in $(tar -xzOf "$frr_index" APKINDEX | sed -n 's/^P://p'); do
		case "$name" in
			frr|frr-*) ;;
			*) printf 'Unexpected package %s in %s\n' "$name" "$frr_index" >&2; exit 1 ;;
		esac
		file="$dist/$name-$frr_build.apk"
		[ -f "$file" ] || { printf 'Missing deployment artifact: %s\n' "$file" >&2; exit 1; }
		frr_files="$frr_files $file"
	done
	[ -n "$frr_files" ] || { printf '%s lists no packages.\n' "$frr_index" >&2; exit 1; }
fi

remote_dir=$(ssh -- "$host" 'mktemp -d /tmp/routier-deploy.XXXXXXXX')
case "$remote_dir" in
	/tmp/routier-deploy.*)
		suffix=${remote_dir#/tmp/routier-deploy.}
		case "$suffix" in
			''|*[!a-zA-Z0-9]*) echo 'Invalid remote staging directory.' >&2; exit 1 ;;
		esac
		;;
	*) echo 'Invalid remote staging directory.' >&2; exit 1 ;;
esac

complete=false
finish() {
	if [ "$complete" != true ]; then
		printf 'Deployment failed; staged files remain at %s:%s\n' "$host" "$remote_dir" >&2
	fi
}
trap finish EXIT

if [ -n "$upgrade" ]; then
	printf 'Staging Routier %s-r%s for Alpine %s on %s\n' "$version" "$release" "$upgrade" "$host"
	ssh -- "$host" "mkdir -p '$remote_dir/repo/$arch'"
	scp -- "$package" "$openrc" "$dist"/routier-kernel-*-"$version-r$release.apk" "$host:$remote_dir/repo/$arch/"
	scp -- "$index" "$host:$remote_dir/repo/$arch/APKINDEX.tar.gz"
	scp -- "$root/routier.rsa.pub" "$root/scripts/deploy-install.sh" "$host:$remote_dir/"
	ssh -t -- "$host" "sh '$remote_dir/deploy-install.sh' '$arch' '$version-r$release' '$upgrade'"
	complete=true
	printf 'Staged on %s. After reviewing the plan, run there:\n  routier upgrade --release %s --packages %s/repo\n' \
		"$host" "$upgrade" "$remote_dir"
	exit 0
fi

printf 'Uploading Routier %s-r%s for Alpine %s %s to %s\n' "$version" "$release" "$alpine" "$arch" "$host"
scp -- "$package" "$host:$remote_dir/routier.apk"
scp -- "$openrc" "$host:$remote_dir/routier-openrc.apk"
scp -- "$kernel" "$host:$remote_dir/routier-kernel.apk"
scp -- "$root/routier.rsa.pub" "$root/scripts/deploy-install.sh" "$host:$remote_dir/"
if [ -n "$frr_mode" ]; then
	printf 'Uploading FRR %s for Alpine %s %s to %s\n' "$frr_build" "$alpine" "$arch" "$host"
	ssh -- "$host" "mkdir -p '$remote_dir/frr/$arch'"
	scp -- $frr_files "$host:$remote_dir/frr/$arch/"
	scp -- "$frr_index" "$host:$remote_dir/frr/$arch/APKINDEX.tar.gz"
	ssh -t -- "$host" "sh '$remote_dir/deploy-install.sh' '$arch' '$version-r$release' '' '$frr_mode' '$frr_build'"
else
	ssh -t -- "$host" "sh '$remote_dir/deploy-install.sh' '$arch' '$version-r$release'"
fi
ssh -- "$host" "rm -rf -- '$remote_dir'"
complete=true
printf 'Routier %s-r%s installed on %s.\n' "$version" "$release" "$host"
