package boot

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	mountsPath = "/proc/mounts"
	fiFreeze   = 0xc0045877
	fiThaw     = 0xc0045878
	blkFlsBuf  = 0x1261
)

type Mount struct {
	Device string
	Point  string
}

func Settle(flavor string) error {
	unix.Sync()

	m, err := mountOf(mountsPath, "/boot")
	if err != nil {
		return err
	}

	if err := freezeThaw(m.Point); err != nil {
		return fmt.Errorf("flush %s: %w", m.Point, err)
	}

	if _, err := exec.LookPath("grub-fstest"); err != nil {
		return nil
	}

	if err := flushBuffers(m.Device); err != nil {
		return fmt.Errorf("drop the cached blocks of %s: %w", m.Device, err)
	}

	for _, name := range []string{"vmlinuz-" + flavor, "initramfs-" + flavor} {
		path := filepath.Join("/boot", name)
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("%s is missing", path)
		}

		if err := exec.Command("grub-fstest", m.Device, "cmp", innerPath(m.Point, path), path).Run(); err != nil {
			return fmt.Errorf("the bootloader does not read %s as written on %s", path, m.Device)
		}
	}

	return nil
}

func freezeThaw(point string) error {
	f, err := os.Open(point)
	if err != nil {
		return err
	}

	defer func() { _ = f.Close() }()

	if err := unix.IoctlSetInt(int(f.Fd()), fiFreeze, 0); err != nil {
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOTTY) {
			return nil
		}

		return fmt.Errorf("freeze: %w", err)
	}

	var thawErr error
	for range 3 {
		if thawErr = unix.IoctlSetInt(int(f.Fd()), fiThaw, 0); thawErr == nil {
			return nil
		}
	}

	return fmt.Errorf("thaw: %w", thawErr)
}

func flushBuffers(device string) error {
	f, err := os.Open(device)
	if err != nil {
		return err
	}

	defer func() { _ = f.Close() }()

	return unix.IoctlSetInt(int(f.Fd()), blkFlsBuf, 0)
}

func mountOf(mounts, target string) (Mount, error) {
	f, err := os.Open(mounts)
	if err != nil {
		return Mount{}, err
	}

	defer func() { _ = f.Close() }()

	var best Mount
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "/dev/") {
			continue
		}

		if within(fields[1], target) && len(fields[1]) >= len(best.Point) {
			best = Mount{Device: fields[0], Point: fields[1]}
		}
	}

	if err := scanner.Err(); err != nil {
		return Mount{}, err
	}

	if best.Point == "" {
		return Mount{}, fmt.Errorf("no block device mounted under %s", target)
	}

	return best, nil
}

func within(point, target string) bool {
	return point == "/" || target == point || strings.HasPrefix(target, point+"/")
}

func innerPath(point, path string) string {
	if point == "/" {
		return path
	}

	return "/" + strings.TrimPrefix(strings.TrimPrefix(path, point), "/")
}
