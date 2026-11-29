#!/bin/sh
set -eu

flavor=${KERNEL_FLAVOR:-stable}
source_directory=${SOURCE_DIRECTORY:-/source}
packages="$source_directory/dist/$(cut -d. -f1,2 /etc/alpine-release)/$(apk --print-arch)"
release=${ROUTIER_APK_VERSION:-0.0.0-r427}
kernels="$source_directory/kernels/$(cut -d. -f1,2 /etc/alpine-release)"
version=$(awk -v flavor="$flavor" '$1 == flavor { print $2 }' "$kernels")
jool=$(awk -v flavor="$flavor" '$1 == flavor { print $3 }' "$kernels")
kernel="${version%-r*}-${version##*-r}-$flavor"

cp "$source_directory/routier.rsa.pub" /etc/apk/keys/routier.rsa.pub
apk add --no-cache --no-scripts "linux-$flavor=$version" kmod
mkdir -p /etc/routier
printf 'version: v5.0.0\nhostname: kernel-test\n' > /etc/routier/config.yml
sha256sum /etc/routier/config.yml > /tmp/config.before

apk verify "$packages/routier-$release.apk" "$packages/routier-openrc-$release.apk" "$packages/routier-kernel-$flavor-$release.apk"
apk add --no-cache "$packages/routier-$release.apk" "$packages/routier-openrc-$release.apk" "$packages/routier-kernel-$flavor-$release.apk"
sha256sum -c /tmp/config.before
routier --version | grep -F "$release"

for module in jool_common jool; do
  modinfo -k "$kernel" -F vermagic "$module" | grep -F "$kernel "
  file=$(modinfo -k "$kernel" -F filename "$module")
  if [ "$jool" = alpine ]; then
    apk info -W "$file" | grep -F "jool-modules-$flavor"
  else
    apk info -W "$file" | grep -F "routier-kernel-$flavor"
  fi
done

if [ "$jool" = alpine ]; then
  apk info -R "routier-kernel-$flavor" | grep -F "jool-modules-$flavor=$version"
fi

apk info -R "routier-kernel-$flavor" | grep -F "linux-$flavor=$version"
apk info -R "routier-kernel-$flavor" | grep -F jool-tools
grep -F "$kernel" "/usr/share/routier/kernel-$flavor"
modprobe -S "$kernel" -n -v jool

if apk add --simulate "linux-$flavor>$version" >/dev/null 2>&1; then
  echo "linux-$flavor can move past the pinned $version" >&2
  exit 1
fi

sha256sum -c /tmp/config.before
printf 'PASS: routier-kernel-%s pins linux-%s=%s with matching Jool modules\n' "$flavor" "$flavor" "$version"
