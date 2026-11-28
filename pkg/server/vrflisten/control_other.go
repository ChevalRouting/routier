//go:build !linux

package vrflisten

import (
	"errors"
	"syscall"
)

func bindToDevice(string, syscall.RawConn) error {
	return errors.ErrUnsupported
}
