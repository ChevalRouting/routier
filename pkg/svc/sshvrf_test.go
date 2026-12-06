package svc

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
)

type sshVRFHost struct {
	t        *testing.T
	root     string
	proc     string
	alive    map[int]bool
	signals  []string
	commands []string
	nextPID  int
	starts   bool
}

func newSSHVRFHost(t *testing.T) *sshVRFHost {
	t.Helper()
	dir := t.TempDir()
	host := &sshVRFHost{t: t, root: filepath.Join(dir, "vrfs"), proc: filepath.Join(dir, "proc"), alive: map[int]bool{}, nextPID: 500, starts: true}
	root, proc, wait, signal := sshVRFRoot, procRoot, sshVRFStartWait, signalProcess
	sshVRFRoot, procRoot, sshVRFStartWait, signalProcess = host.root, host.proc, time.Millisecond, host.signal
	restore := SetCommandRunner(host.run)
	t.Cleanup(func() {
		restore()
		sshVRFRoot, procRoot, sshVRFStartWait, signalProcess = root, proc, wait, signal
	})

	return host
}

func (h *sshVRFHost) signal(pid int, signal syscall.Signal) error {
	if !h.alive[pid] {
		return syscall.ESRCH
	}

	if signal != 0 {
		h.signals = append(h.signals, strconv.Itoa(pid)+" "+signal.String())
	}

	return nil
}

func (h *sshVRFHost) run(_ context.Context, name string, args ...string) ([]byte, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	h.commands = append(h.commands, command)
	if name != "start-stop-daemon" {
		return nil, nil
	}

	pidfile := args[slices.Index(args, "--pidfile")+1]
	if args[0] == "--stop" {
		pid, err := strconv.Atoi(strings.TrimSpace(h.read(pidfile)))
		if err == nil {
			delete(h.alive, pid)
		}

		return nil, nil
	}

	if !h.starts {
		return nil, nil
	}

	h.nextPID++
	conf := args[len(args)-1]
	h.process(h.nextPID, "/usr/sbin/sshd\x00-D\x00-f\x00"+conf+"\x00")
	h.write(pidfile, strconv.Itoa(h.nextPID)+"\n")
	h.write(filepath.Join(filepath.Dir(pidfile), "sshd.pid"), strconv.Itoa(h.nextPID)+"\n")
	return nil, nil
}

func (h *sshVRFHost) process(pid int, cmdline string) {
	h.alive[pid] = true
	h.write(filepath.Join(h.proc, strconv.Itoa(pid), "cmdline"), cmdline)
}

func (h *sshVRFHost) instance(name string, pid int, cmdline string) {
	h.write(filepath.Join(h.root, name, "sshd_config"), "Port 22\n")
	if pid > 0 {
		h.write(filepath.Join(h.root, name, "run/launcher.pid"), strconv.Itoa(pid)+"\n")
	}

	if cmdline != "" {
		h.process(pid, cmdline)
	}
}

func (h *sshVRFHost) conf(name string) string { return filepath.Join(h.root, name, "sshd_config") }

func (h *sshVRFHost) read(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	return string(data)
}

func (h *sshVRFHost) write(path, content string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		h.t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *sshVRFHost) ran(prefix string) bool {
	for _, command := range h.commands {
		if strings.HasPrefix(command, prefix) {
			return true
		}
	}

	return false
}

func sshVRFTestConfig(instances map[string]*config.SSHVRF) *config.Config {
	return &config.Config{SSH: &config.SSH{VRFs: instances}}
}

func TestSSHVRFNothingToDo(t *testing.T) {
	host := newSSHVRFHost(t)
	for _, cfg := range []*config.Config{nil, {}, sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {}})} {
		if err := applySSHVRFs(cfg); err != nil {
			t.Fatal(err)
		}
	}

	if len(host.commands) != 0 || len(host.signals) != 0 {
		t.Fatalf("commands = %v, signals = %v", host.commands, host.signals)
	}
}

func TestSSHVRFStartsMissingInstance(t *testing.T) {
	host := newSSHVRFHost(t)
	host.instance("mgmt", 0, "")
	if err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {Enabled: true}})); err != nil {
		t.Fatal(err)
	}

	conf := host.conf("mgmt")
	want := []string{
		"/usr/sbin/sshd -t -f " + conf,
		"start-stop-daemon --start --background --make-pidfile --pidfile " + filepath.Join(host.root, "mgmt/run/launcher.pid") + " --exec /sbin/ip -- vrf exec mgmt /usr/sbin/sshd -D -f " + conf,
	}
	if !slices.Equal(host.commands, want) {
		t.Fatalf("commands = %q, want %q", host.commands, want)
	}
}

func TestSSHVRFRestartsDeadInstance(t *testing.T) {
	host := newSSHVRFHost(t)
	host.instance("mgmt", 42, "")
	host.write(filepath.Join(host.root, "mgmt/run/sshd.pid"), "42\n")
	if err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {Enabled: true}})); err != nil {
		t.Fatal(err)
	}

	if !host.ran("start-stop-daemon --start") || host.read(filepath.Join(host.root, "mgmt/run/launcher.pid")) != "501\n" {
		t.Fatalf("dead instance not restarted: %v", host.commands)
	}
}

func TestSSHVRFReloadsRunningInstance(t *testing.T) {
	host := newSSHVRFHost(t)
	host.instance("mgmt", 42, "")
	host.process(42, "sshd: /usr/sbin/sshd -D -f "+host.conf("mgmt")+" [listener] 0 of 10-100 startups\x00\x00\x00")
	if err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {Enabled: true}})); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(host.signals, []string{"42 hangup"}) || host.ran("start-stop-daemon") {
		t.Fatalf("signals = %v, commands = %v", host.signals, host.commands)
	}

	if !host.ran("/usr/sbin/sshd -t -f " + host.conf("mgmt")) {
		t.Fatalf("configuration not checked before reload: %v", host.commands)
	}
}

func TestSSHVRFDoesNotReloadInvalidConfig(t *testing.T) {
	host := newSSHVRFHost(t)
	host.instance("mgmt", 42, "/usr/sbin/sshd\x00-D\x00-f\x00"+host.conf("mgmt")+"\x00")
	restore := SetCommandRunner(failingSSHDTest)
	defer restore()

	err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {Enabled: true}}))
	if err == nil || !strings.Contains(err.Error(), "SSH in VRF mgmt") {
		t.Fatalf("err = %v", err)
	}

	if len(host.signals) != 0 {
		t.Fatalf("invalid configuration reloaded: %v", host.signals)
	}
}

func failingSSHDTest(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "/usr/sbin/sshd" && args[0] == "-t" {
		return []byte("bad configuration option"), syscall.EINVAL
	}

	return nil, nil
}

func TestSSHVRFIgnoresUnrelatedProcess(t *testing.T) {
	host := newSSHVRFHost(t)
	host.instance("mgmt", 42, "/usr/sbin/sshd\x00-D\x00-f\x00"+host.conf("other")+"\x00")
	if err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {Enabled: true}})); err != nil {
		t.Fatal(err)
	}

	if len(host.signals) != 0 || !host.ran("start-stop-daemon --start") {
		t.Fatalf("signals = %v, commands = %v", host.signals, host.commands)
	}
}

func TestSSHVRFStopsRemovedAndDisabledInstances(t *testing.T) {
	host := newSSHVRFHost(t)
	host.instance("old", 41, "/usr/sbin/sshd\x00-D\x00-f\x00"+host.conf("old")+"\x00")
	host.instance("off", 42, "/usr/sbin/sshd\x00-D\x00-f\x00"+host.conf("off")+"\x00")
	host.instance("gone", 43, "")
	if err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"off": {}})); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"start-stop-daemon --stop --pidfile " + filepath.Join(host.root, "off/run/launcher.pid") + " --retry TERM/5/KILL/1",
		"start-stop-daemon --stop --pidfile " + filepath.Join(host.root, "old/run/launcher.pid") + " --retry TERM/5/KILL/1",
	}
	if !slices.Equal(host.commands, want) {
		t.Fatalf("commands = %q, want %q", host.commands, want)
	}
}

func TestSSHVRFFailsWhenInstanceDoesNotStart(t *testing.T) {
	host := newSSHVRFHost(t)
	host.starts = false
	host.instance("mgmt", 0, "")
	err := applySSHVRFs(sshVRFTestConfig(map[string]*config.SSHVRF{"mgmt": {Enabled: true}}))
	if err == nil || !strings.Contains(err.Error(), "sshd did not start") {
		t.Fatalf("err = %v", err)
	}
}
