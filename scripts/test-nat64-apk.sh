#!/bin/sh
set -eu

kernel=${JOOL_KERNEL_RELEASE:-7.0.10-0-stable}
source_directory=${SOURCE_DIRECTORY:-/source}
packages="$source_directory/dist/$(apk --print-arch)"
release=${ROUTIER_APK_VERSION:-0.0.0-r427}
previous_release=${ROUTIER_PREVIOUS_APK_VERSION:-0.0.0-r426}

cp "$source_directory/routier.rsa.pub" /etc/apk/keys/routier.rsa.pub
apk add --no-cache --no-scripts linux-stable=7.0.10-r0 kmod
mkdir -p /etc/routier
printf 'version: v5.0.0\nhostname: addon-test\n' > /etc/routier/config.yml
sha256sum /etc/routier/config.yml > /tmp/config.before

if [ "$1" = upgrade ]; then
  apk add --no-cache "$packages/routier-$previous_release.apk" "$packages/routier-openrc-$previous_release.apk"
else
  apk add --no-cache "$packages/routier-$release.apk" "$packages/routier-openrc-$release.apk"
  test ! -e "/lib/modules/$kernel/extra/routier/jool.ko"
  test ! -e /usr/share/routier/jool-kernel
fi

apk verify "$packages/routier-$release.apk" "$packages/routier-openrc-$release.apk" "$packages/routier-nat64-$release.apk"
apk add --no-cache "$packages/routier-$release.apk" "$packages/routier-openrc-$release.apk" "$packages/routier-nat64-$release.apk"
sha256sum -c /tmp/config.before
routier --version | grep -F "$release"

for module in jool_common jool; do
  file="/lib/modules/$kernel/extra/routier/$module.ko"
  modinfo -F vermagic "$file" | grep -F "$kernel "
  apk info -W "$file" | grep -F routier-nat64
done

if apk info -R routier | grep -E 'jool|linux-stable|kmod'; then
  echo 'base package still depends on NAT64 components' >&2
  exit 1
fi

apk info -R routier-nat64 | grep -F jool-tools
apk info -R routier-nat64 | grep -F linux-stable=7.0.10-r0
grep -F 'extra/routier/jool.ko:' "/lib/modules/$kernel/modules.dep"
modprobe -S "$kernel" -n -v jool

apk del routier-nat64
apk info -e routier
test ! -e "/lib/modules/$kernel/extra/routier/jool.ko"
if grep -F 'extra/routier/jool.ko:' "/lib/modules/$kernel/modules.dep"; then
  exit 1
fi

sha256sum -c /tmp/config.before
printf 'PASS: %s optional add-on install, removal and configuration preservation\n' "$1"
