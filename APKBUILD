# Maintainer: ChevalRouting <chevalrouting@protonmail.com>
pkgname=routier
pkgver=${VERSION}
pkgrel=${RELEASE}
pkgdesc="Declarative router/firewall manager with web UI (BGP/OSPF, nftables, WireGuard)"
url="https://github.com/ChevalRouting/routier"
arch="all"
license="MIT"
depends="doas nftables frr wireguard-tools iproute2 dhcpcd cronie frr-pythontools openssl chrony keepalived conntrack-tools zstd rrdtool radvd kea-dhcp4 kea-dhcp6 kea-dhcp-ddns kea-hook-lease-cmds kea-hook-ha bind mtr traceroute iputils bind-tools curl nmap lldpd ethtool"
makedepends="go nodejs npm build-base"
options="net"
install="$pkgname.post-install $pkgname.post-upgrade $pkgname.pre-deinstall $pkgname-openrc.post-install $pkgname-openrc.pre-deinstall"
subpackages="$pkgname-openrc"
source="$pkgname-$pkgver.tar.gz"

_jool_version=4.1.15
_kernels=$(cat "$startdir/kernels")
source="$source https://github.com/NICMx/Jool/releases/download/v$_jool_version/jool-$_jool_version.tar.gz"
for _flavor in $(printf '%s\n' "$_kernels" | awk 'NF == 3 { print $1 }'); do
	subpackages="$subpackages $pkgname-kernel-$_flavor:_kernel"
	install="$install $pkgname-kernel-$_flavor.post-install $pkgname-kernel-$_flavor.post-upgrade $pkgname-kernel-$_flavor.post-deinstall"
done

for _flavor in $(printf '%s\n' "$_kernels" | awk '$3 == "build" { print $1 }'); do
	makedepends="$makedepends linux-$_flavor-dev=$(printf '%s\n' "$_kernels" | awk -v flavor="$_flavor" '$1 == flavor { print $2 }')"
done

_kernel_version() {
	printf '%s\n' "$_kernels" | awk -v flavor="$1" '$1 == flavor { print $2 }'
}

_kernel_jool() {
	printf '%s\n' "$_kernels" | awk -v flavor="$1" '$1 == flavor { print $3 }'
}

_kernel_release() {
	_v=$(_kernel_version "$1")
	printf '%s-%s-%s\n' "${_v%-r*}" "${_v##*-r}" "$1"
}

prepare() {
	default_prepare
	printf '%s  %s\n' 51604bcf6a9f7fbb9080876102d05da01dc91d8c73cd5828fd73d5895643f8cd "$srcdir/jool-$_jool_version.tar.gz" | sha256sum -c -
}

build() {
	unset GOCACHE
	unset GOMODCACHE
	unset GOTMPDIR

	( cd web && npm ci --prefer-offline && npm run build )

	_ldflags="-s -w -X main.VERSION=${pkgver}-r${pkgrel} -X github.com/ChevalRouting/routier/pkg/server/api/app.Version=${pkgver}-r${pkgrel}"
	CGO_ENABLED=1 go build -tags prod -ldflags="$_ldflags" -o routier ./cmd/routier
	CGO_ENABLED=1 go build -tags prod -ldflags="$_ldflags" -o routier-ui ./cmd/routier-ui

	for flavor in $(printf '%s\n' "$_kernels" | awk '$3 == "build" { print $1 }'); do
		release=$(_kernel_release "$flavor")
		rm -rf "$srcdir/jool-$flavor"
		cp -a "$srcdir/jool-$_jool_version" "$srcdir/jool-$flavor"
		for component in common nat64; do
			(cd "$srcdir/jool-$flavor/src/mod/$component" && make KERNEL_DIR="/lib/modules/$release/build")
		done

		for module in common/jool_common nat64/jool; do
			vermagic=$(modinfo -F vermagic "$srcdir/jool-$flavor/src/mod/$module.ko")
			[ "${vermagic%% *}" = "$release" ] || return 1
		done
	done
}

check() {
	go vet ./...
}

package() {
	install -Dm755 routier "$pkgdir/usr/bin/routier"
	chgrp wheel "$pkgdir/usr/bin/routier"
	chmod 4750 "$pkgdir/usr/bin/routier"
	install -Dm755 routier-ui "$pkgdir/usr/bin/routier-ui"

	install -dm755 "$pkgdir/usr/sbin"
	ln -s /usr/bin/routier "$pkgdir/usr/sbin/setup-routier"
	install -Dm640 scripts/routier.doas "$pkgdir/etc/doas.d/routier.conf"
	install -Dm644 scripts/routier.crontab "$pkgdir/etc/cron.d/routier"
	install -Dm755 scripts/routier.commit-hook "$pkgdir/etc/apk/commit_hooks.d/10-routier"
	install -Dm644 scripts/routier.profile "$pkgdir/etc/profile.d/routier.sh"
	install -Dm644 scripts/routier-bonding.modprobe "$pkgdir/etc/modprobe.d/routier-bonding.conf"
	install -Dm644 scripts/routier-dummy.modprobe "$pkgdir/etc/modprobe.d/routier-dummy.conf"
	install -dm750 "$pkgdir/etc/routier"
	install -dm755 "$pkgdir/etc/routier/templates"
	install -dm755 "$pkgdir/etc/nftables.d"
}

openrc() {
	depends="$pkgname=$pkgver-r$pkgrel openrc util-linux-openrc"
	install_if="$pkgname=$pkgver-r$pkgrel openrc"
	install -Dm755 "$builddir/scripts/routier-net.initd" "$subpkgdir/etc/init.d/routier-net"
	install -Dm755 "$builddir/scripts/routier.initd" "$subpkgdir/etc/init.d/routier"
	install -Dm755 "$builddir/scripts/routier-ui.initd" "$subpkgdir/etc/init.d/routier-ui"
	install -Dm755 "$builddir/scripts/routier-firstboot.initd" "$subpkgdir/etc/init.d/routier-firstboot"
	install -Dm755 "$builddir/scripts/routier-upgrade.initd" "$subpkgdir/etc/init.d/routier-upgrade"
	install -Dm755 "$builddir/scripts/routier-live.initd" "$subpkgdir/etc/init.d/routier-live"
	install -Dm755 "$builddir/scripts/routier-cloud.initd" "$subpkgdir/etc/init.d/routier-cloud"
}

_kernel() {
	_flavor=${subpkgname#"$pkgname"-kernel-}
	_version=$(_kernel_version "$_flavor")
	_release=$(_kernel_release "$_flavor")
	pkgdesc="Kernel pinned by Routier $pkgver-r$pkgrel for linux-$_flavor, with the Jool NAT64 modules"
	depends="$pkgname=$pkgver-r$pkgrel linux-$_flavor=$_version jool-tools kmod"
	install_if="$pkgname=$pkgver-r$pkgrel linux-$_flavor"
	replaces="$pkgname-nat64"

	install -Dm755 "$builddir/scripts/routier-depmod" "$subpkgdir/usr/libexec/routier/depmod-$_flavor"

	if [ "$(_kernel_jool "$_flavor")" = alpine ]; then
		depends="$depends jool-modules-$_flavor=$_version"
	else
		for module in common/jool_common nat64/jool; do
			install -Dm644 "$srcdir/jool-$_flavor/src/mod/$module.ko" "$subpkgdir/lib/modules/$_release/extra/routier/${module##*/}.ko"
		done
	fi

	install -dm755 "$subpkgdir/usr/share/routier"
	printf '%s\n' "$_release" > "$subpkgdir/usr/share/routier/kernel-$_flavor"
}
