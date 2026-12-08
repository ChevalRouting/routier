#!/bin/sh
set -e

cd /app

alpine=$(cut -d. -f1,2 /etc/alpine-release)
kernels="kernels/$alpine"
[ -f "$kernels" ] || { echo "no kernel pins for this Alpine release in $kernels" >&2; exit 1; }

kernel_packages=$(awk '$3 == "build" { printf "linux-%s-dev=%s linux-%s=%s ", $1, $2, $1, $2 }' "$kernels")
apk_cache=--no-cache
[ -d /etc/apk/cache ] && apk_cache=
apk add $apk_cache --no-scripts $kernel_packages kmod

OUTDIR="dist/$alpine/$(apk --print-arch)"

mkdir -p "$OUTDIR"

mkdir -p /work
chown builder:builder /work

cp APKBUILD \
  scripts/routier.post-install \
  scripts/routier.post-upgrade \
  scripts/routier.pre-deinstall \
  scripts/routier-openrc.post-install \
  scripts/routier-openrc.pre-deinstall \
  /work/
cp "$kernels" /work/kernels

for flavor in $(awk 'NF == 3 { print $1 }' "$kernels"); do
  for hook in post-install post-upgrade post-deinstall; do
    cp "scripts/routier-kernel.$hook" "/work/routier-kernel-$flavor.$hook"
  done
done

mkdir -p /tmp/routier-${VERSION}
for entry in .[!.]* *; do
  [ -e "$entry" ] || continue
  case "$entry" in
    .git|dist|*.rsa|*.rsa.pub) continue ;;
  esac
  cp -r "$entry" /tmp/routier-${VERSION}/
done

rm -rf /tmp/routier-${VERSION}/web/node_modules
rm -rf /tmp/routier-${VERSION}/pkg/server/api/dist
rm -f /tmp/routier-${VERSION}/go.work /tmp/routier-${VERSION}/go.work.sum

EXTRA_DIRS=""
if [ "${LOCAL_ANYK}" = "1" ] && [ -d /anyk ]; then
  cp -r /anyk /tmp/anyk
  rm -rf /tmp/anyk/.git
  [ -f go.work ] && cp go.work /tmp/routier-${VERSION}/
  [ -f go.work.sum ] && cp go.work.sum /tmp/routier-${VERSION}/
  EXTRA_DIRS="${EXTRA_DIRS} anyk"
fi

tar czf /work/routier-${VERSION}.tar.gz -C /tmp routier-${VERSION} ${EXTRA_DIRS}
rm -rf /tmp/routier-${VERSION} /tmp/anyk

chown -Rv builder:builder /work

mkdir -p /home/builder/.abuild
cp -v routier.rsa /home/builder/.abuild/
cp -v routier.rsa.pub /home/builder/.abuild/
chmod -v 600 /home/builder/.abuild/routier.rsa
chmod -v 644 /home/builder/.abuild/routier.rsa.pub
echo "PACKAGER_PRIVKEY=\"/home/builder/.abuild/routier.rsa\"" > /home/builder/.abuild/abuild.conf

chown -R builder:builder /home/builder/.abuild

if command -v openssl >/dev/null 2>&1; then
  openssl rsa -in /home/builder/.abuild/routier.rsa -pubout 2>/dev/null > /tmp/signer.pub || true
  if [ -s /tmp/signer.pub ] && ! cmp -s /tmp/signer.pub /home/builder/.abuild/routier.rsa.pub; then
    echo "ERROR: routier.rsa.pub is not the pair of routier.rsa - packages would get UNTRUSTED signature" >&2
    exit 1
  fi
fi

cp /home/builder/.abuild/*.pub /etc/apk/keys/

npm_cache="${npm_config_cache:-/app/dist/cache/npm}"
mkdir -p "$npm_cache" /home/builder/.cache/go-build /var/cache/distfiles
chmod -R a+rwX "$npm_cache"
chown builder:builder /home/builder/.cache /home/builder/.cache/go-build
chgrp abuild /var/cache/distfiles
chmod 2775 /var/cache/distfiles

rm -rf /home/builder/packages
su builder -c "cd /work && export npm_config_cache='$npm_cache' && abuild checksum && abuild -F"

find /home/builder/packages -name '*.apk' -exec cp {} "$OUTDIR/" \;
cp /home/builder/.abuild/*.pub "$OUTDIR/" || true

chown -R builder:builder "$OUTDIR"
su builder -c "cd /app/$OUTDIR && apk index --rewrite-arch \$(apk --print-arch) -o APKINDEX.tar.gz *.apk" 2>&1 \
    | awk '
        /^WARNING: No provider/ { skip = 1; next }
        skip && /^[[:space:]]/  { next }
        { skip = 0 }
        /^WARNING: Total of .*unsatisfiable/ { next }
        /Your repository may be broken/ { next }
        { print }
      ' || true
su builder -c "cd /app/$OUTDIR && abuild-sign APKINDEX.tar.gz"

build_index="routier-$VERSION-r$RELEASE.APKINDEX.tar.gz"
build_packages=$(find /home/builder/packages -name '*.apk' -exec basename {} \; | sort | tr '\n' ' ')
su builder -c "cd /app/$OUTDIR && apk index --rewrite-arch \$(apk --print-arch) -o $build_index $build_packages" >/dev/null 2>&1 || true
su builder -c "cd /app/$OUTDIR && abuild-sign $build_index"

chown -R 0:0 "/app/dist"
