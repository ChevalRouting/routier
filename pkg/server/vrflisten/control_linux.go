//go:build linux

package vrflisten

import (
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
