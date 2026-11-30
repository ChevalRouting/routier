#!/bin/sh
set -e

cd /app

alpine=$(cut -d. -f1,2 /etc/alpine-release)
source_dir="packaging/frr/$alpine"
[ -f "$source_dir/APKBUILD" ] || { echo "no FRR package source for this Alpine release in $source_dir" >&2; exit 1; }

build=$(. "./$source_dir/APKBUILD" && echo "$pkgver-r$pkgrel")
dependencies=$(. "./$source_dir/APKBUILD" && echo "$depends $makedepends $checkdepends")
OUTDIR="dist/$alpine/$(apk --print-arch)"
mkdir -p "$OUTDIR" /app/dist/cache/distfiles
chmod a+rwX /app/dist/cache /app/dist/cache/distfiles

apk add --no-cache --virtual .frr-build $dependencies

rm -rf /work/frr /work/packages
mkdir -p /work/frr /work/packages
cp "$source_dir"/* /work/frr/
chown -R builder:builder /work/frr /work/packages

setup_signing() {
	mkdir -p /home/builder/.abuild
	cp -v /app/routier.rsa /home/builder/.abuild/
	cp -v /app/routier.rsa.pub /home/builder/.abuild/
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
}

index_dist() {
	outdir=$1
	cp /home/builder/.abuild/*.pub "/app/$outdir/" || true
	chown -R builder:builder "/app/$outdir"
	su builder -c "cd /app/$outdir && apk index --rewrite-arch \$(apk --print-arch) -o APKINDEX.tar.gz *.apk" 2>&1 \
		| awk '
			/^WARNING: No provider/ { skip = 1; next }
			skip && /^[[:space:]]/  { next }
			{ skip = 0 }
			/^WARNING: Total of .*unsatisfiable/ { next }
			/Your repository may be broken/ { next }
			{ print }
		' || true
	su builder -c "cd /app/$outdir && abuild-sign APKINDEX.tar.gz"
}

index_build() {
	outdir=$1
	build_index=$2
	shift 2
	su builder -c "cd /app/$outdir && apk index --rewrite-arch \$(apk --print-arch) -o $build_index $*" >/dev/null 2>&1 || true
	su builder -c "cd /app/$outdir && abuild-sign $build_index"
}

setup_signing

su builder -c "cd /work/frr && SRCDEST=/app/dist/cache/distfiles REPODEST=/work/packages abuild -F"

packages=$(find /work/packages -name "frr*-$build.apk" -exec basename {} \; | sort)
[ -n "$packages" ] || { echo "abuild produced no frr-$build packages" >&2; exit 1; }
find /work/packages -name "frr*-$build.apk" -exec cp {} "$OUTDIR/" \;

index_dist "$OUTDIR"

router_packages=$(printf '%s\n' $packages | grep -v -e '^frr-dbg-' -e '^frr-doc-' | tr '\n' ' ')
index_build "$OUTDIR" "frr-$build.APKINDEX.tar.gz" $router_packages

rm -rf /work/frr /work/packages
chown -R 0:0 "/app/dist"
