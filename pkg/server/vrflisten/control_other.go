//go:build !linux

package vrflisten

import (
	"errors"
	"net/netip"
	"syscall"
)

func bindToDevice(string, syscall.RawConn) error {
	return errors.ErrUnsupported
}

func bindAddress(netip.Addr, syscall.RawConn) error {
	return errors.ErrUnsupported
}
