//go:build linux

package vrflisten

import (
	"net/netip"
	"syscall"

	"golang.org/x/sys/unix"
)

func bindToDevice(device string, conn syscall.RawConn) error {
	var bindErr error
	if err := conn.Control(func(fd uintptr) { bindErr = unix.BindToDevice(int(fd), device) }); err != nil {
		return err
	}

	return bindErr
}

func bindAddress(address netip.Addr, conn syscall.RawConn) error {
	var sockaddr unix.Sockaddr = &unix.SockaddrInet6{Addr: address.As16()}
	if address.Is4() {
		sockaddr = &unix.SockaddrInet4{Addr: address.As4()}
	}

	var bindErr error
	if err := conn.Control(func(fd uintptr) { bindErr = unix.Bind(int(fd), sockaddr) }); err != nil {
		return err
	}

	return bindErr
}
