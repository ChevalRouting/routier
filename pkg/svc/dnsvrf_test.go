package svc

import (
	"path/filepath"
	"strconv"
	"testing"
)

func TestDNSVRFNoConfiguration(t *testing.T) {
	if err := applyDNSVRFs(nil); err != nil {
		t.Fatal(err)
	}
}

func dnsVRFPIDFile(host *sshVRFHost, name string, pid int) string {
	path := filepath.Join(host.root, name, "run/launcher.pid")
	host.write(path, strconv.Itoa(pid)+"\n")
	return path
}

type dnsVRFPIDCase struct {
	pid  int
	want int
}

func checkDNSVRFPID(t *testing.T, path string, want int) {
	t.Helper()
	pid, err := dnsVRFPID(path)
	if err != nil || pid != want {
		t.Fatalf("pid %d err %v, want %d", pid, err, want)
	}
}

func TestDNSVRFPIDFollowsOnlyItsResolver(t *testing.T) {
	host := newSSHVRFHost(t)
	conf := filepath.Join(host.root, "services", "named.conf")
	other := filepath.Join(host.root, "infra", "named.conf")
	host.process(41, "/usr/sbin/named\x00-f\x00-u\x00named\x00-n\x001\x00-c\x00"+conf+"\x00")
	host.process(42, "/usr/lib/frr/bgpd\x00-d\x00-F\x00traditional\x00")
	host.process(43, "/usr/sbin/named\x00-f\x00-u\x00named\x00-n\x001\x00-c\x00"+other+"\x00")
	host.alive[44] = true

	cases := map[string]dnsVRFPIDCase{
		"its resolver":                    {pid: 41, want: 41},
		"reused by another daemon":        {pid: 42, want: 0},
		"resolver of another vrf":         {pid: 43, want: 0},
		"gone between signal and cmdline": {pid: 44, want: 0},
		"dead":                            {pid: 45, want: 0},
	}

	for name, c := range cases {
		path := dnsVRFPIDFile(host, "services", c.pid)
		t.Run(name, func(t *testing.T) { checkDNSVRFPID(t, path, c.want) })
	}
}

func TestDNSVRFStopLeavesAReusedPIDAlone(t *testing.T) {
	host := newSSHVRFHost(t)
	host.process(42, "/usr/lib/frr/bgpd\x00-d\x00")
	if err := stopDNSVRF(dnsVRFPIDFile(host, "services", 42)); err != nil {
		t.Fatal(err)
	}

	if len(host.commands) != 0 || len(host.signals) != 0 || !host.alive[42] {
		t.Fatalf("commands %v signals %v alive %v", host.commands, host.signals, host.alive[42])
	}
}
