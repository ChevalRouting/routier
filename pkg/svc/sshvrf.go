package svc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
)

const sshdPath = "/usr/sbin/sshd"

var (
	sshVRFRoot      = render.SSHVRFRoot
	procRoot        = "/proc"
	signalProcess   = syscall.Kill
	sshVRFStartWait = 100 * time.Millisecond
)

func applySSHVRFs(cfg *config.Config) error {
	names := render.EnabledSSHVRFs(cfg)
	desired := map[string]bool{}
	for _, name := range names {
		desired[name] = true
	}

	paths, err := filepath.Glob(sshVRFRoot + "/*/run/launcher.pid")
	if err != nil {
		return err
	}

	for _, path := range paths {
		name := filepath.Base(filepath.Dir(filepath.Dir(path)))
		if desired[name] {
			continue
		}

		if err := stopSSHVRF(name, path); err != nil {
			return fmt.Errorf("SSH in VRF %s: %w", name, err)
		}
	}

	for _, name := range names {
		if err := applySSHVRF(name); err != nil {
			return fmt.Errorf("SSH in VRF %s: %w", name, err)
		}
	}

	return nil
}

func sshVRFConfig(name string) string { return filepath.Join(sshVRFRoot, name, "sshd_config") }

func sshVRFPID(path, conf string) (int, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid < 2 {
		return 0, fmt.Errorf("invalid sshd pid file %s", path)
	}

	if err := signalProcess(pid, 0); errors.Is(err, syscall.ESRCH) {
		return 0, nil
	}

	cmdline, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cmdline"))
	if os.IsNotExist(err) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	if !sshdServes(cmdline, conf) {
		return 0, nil
	}

	return pid, nil
}

func sshdServes(cmdline []byte, conf string) bool {
	args := strings.ReplaceAll(string(cmdline), "\x00", " ") + " "
	return strings.Contains(args, "sshd") && strings.Contains(args, " -f "+conf+" ")
}

func stopSSHVRF(name, path string) error {
	pid, err := sshVRFPID(path, sshVRFConfig(name))
	if err != nil || pid == 0 {
		return err
	}

	return runCmdOutput([]string{"start-stop-daemon", "--stop", "--pidfile", path, "--retry", "TERM/5/KILL/1"}, 10*time.Second)
}

func applySSHVRF(name string) error {
	run := filepath.Join(sshVRFRoot, name, "run")
	if err := os.MkdirAll(run, 0755); err != nil {
		return err
	}

	conf := sshVRFConfig(name)
	if err := runCmdOutput([]string{sshdPath, "-t", "-f", conf}, 15*time.Second); err != nil {
		return err
	}

	path := filepath.Join(run, "launcher.pid")
	pid, err := sshVRFPID(path, conf)
	if err != nil {
		return err
	}

	if pid > 0 {
		return signalProcess(pid, syscall.SIGHUP)
	}

	daemonPID := filepath.Join(run, "sshd.pid")
	if err := os.Remove(daemonPID); err != nil && !os.IsNotExist(err) {
		return err
	}

	args := []string{"start-stop-daemon", "--start", "--background", "--make-pidfile", "--pidfile", path, "--exec", "/sbin/ip", "--", "vrf", "exec", name, sshdPath, "-D", "-f", conf}
	if err := runCmdOutput(args, 10*time.Second); err != nil {
		return err
	}

	for attempt := 0; attempt < 30; attempt++ {
		if _, err := os.Stat(daemonPID); err == nil {
			pid, err := sshVRFPID(path, conf)
			if err == nil && pid > 0 {
				return nil
			}
		}

		time.Sleep(sshVRFStartWait)
	}

	return fmt.Errorf("sshd did not start; inspect the system log")
}
