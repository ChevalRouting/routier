package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func sshVRFTestConfig() *config.Config {
	return &config.Config{
		Hostname: "rt1",
		Interfaces: map[string]*config.Interface{
			"mgmt": {VRF: "mgmt", Device: "eth1", Addresses: []string{"192.0.2.1/24", "2001:db8::1/64"}},
			"oob":  {VRF: "oob", Device: "eth2", Addresses: []string{"198.51.100.1/24"}},
		},
		VRFs: map[string]*config.VRFConfig{"mgmt": {Table: 1001}, "oob": {Table: 1002}},
		SSH: &config.SSH{Port: 22, PasswordAuth: "no", AllowUsers: []string{"admin"}, VRFs: map[string]*config.SSHVRF{
			"mgmt": {Enabled: true, Listen: []string{"iface(mgmt)", "192.0.2.1"}, AllowInbound: []string{"mgmt"}, Port: 2222, PermitRootLogin: "prohibit-password"},
			"oob":  {Listen: []string{"iface(oob)"}},
		}},
	}
}

func sshVRFOutputs(t *testing.T, cfg *config.Config) map[string]Output {
	t.Helper()
	outputs, err := All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]Output{}
	for _, output := range outputs {
		found[output.Name] = output
	}

	return found
}

func TestSSHVRFRendersFullConfig(t *testing.T) {
	found := sshVRFOutputs(t, sshVRFTestConfig())
	output, ok := found["ssh/vrfs/mgmt/sshd_config"]
	if !ok {
		t.Fatalf("missing instance output: %v", found)
	}

	if output.Dest != "/etc/ssh/vrfs/mgmt/sshd_config" {
		t.Fatalf("dest = %s", output.Dest)
	}

	for _, want := range []string{
		"ListenAddress 192.0.2.1\nListenAddress 2001:db8::1\nPidFile /etc/ssh/vrfs/mgmt/run/sshd.pid\n",
		"HostKey /etc/ssh/ssh_host_ed25519_key\n",
		"Port 2222\n",
		"PermitRootLogin prohibit-password\n",
		"PasswordAuthentication no\n",
		"AllowUsers admin\n",
	} {
		if !strings.Contains(output.Content, want) {
			t.Errorf("missing %q in:\n%s", want, output.Content)
		}
	}

	if strings.Count(output.Content, "ListenAddress 192.0.2.1\n") != 1 {
		t.Fatalf("duplicate listen address:\n%s", output.Content)
	}

	if _, ok := found["ssh/vrfs/oob/sshd_config"]; ok {
		t.Fatal("disabled instance rendered")
	}

	main := found["ssh/sshd_config"]
	if main.Dest != "/etc/ssh/sshd_config.d/routier.conf" || strings.Contains(main.Content, "ListenAddress") || strings.Contains(main.Content, "Port 2222") || strings.Contains(main.Content, "PidFile") {
		t.Fatalf("main sshd config changed:\n%s", main.Content)
	}
}

func TestSSHVRFWithoutListenBindsTheWholeVRF(t *testing.T) {
	cfg := sshVRFTestConfig()
	cfg.SSH.VRFs["mgmt"].Listen = nil
	output := sshVRFOutputs(t, cfg)["ssh/vrfs/mgmt/sshd_config"]
	if output.Content == "" || strings.Contains(output.Content, "ListenAddress") {
		t.Fatalf("unexpected listen addresses:\n%s", output.Content)
	}
}

func TestSSHVRFNameForDest(t *testing.T) {
	cases := map[string]string{
		"/etc/ssh/vrfs/mgmt/sshd_config":       "ssh/vrfs/mgmt/sshd_config",
		"/etc/ssh/sshd_config.d/routier.conf":  "ssh/sshd_config",
		"/etc/ssh/vrfs/mgmt/run/sshd_config":   "",
		"/etc/ssh/vrfs/mgmt/other":             "",
		"/etc/ssh/vrfs/sshd_config":            "",
		"/etc/ssh/vrfs/mgmt/../x/sshd_config":  "",
		"/etc/ssh/vrfs/mgmt/sshd_config.d/foo": "",
	}
	for dest, want := range cases {
		if got := NameForDest(dest); got != want {
			t.Errorf("NameForDest(%s) = %q, want %q", dest, got, want)
		}
	}
}

func TestSSHVRFAutoRules(t *testing.T) {
	cfg := sshVRFTestConfig()
	rules := strings.Join(sshVRFAutoRules(cfg), "\n")
	for _, want := range []string{
		`iifname "mgmt" ip saddr $mgmt_network tcp dport 2222 accept comment "routier: SSH in VRF mgmt"`,
		`iifname "mgmt" ip6 saddr $mgmt_network6 tcp dport 2222 accept comment "routier: SSH in VRF mgmt"`,
	} {
		if !strings.Contains(rules, want) {
			t.Errorf("missing %q in:\n%s", want, rules)
		}
	}

	if strings.Contains(rules, "oob") {
		t.Fatalf("disabled instance opened:\n%s", rules)
	}

	ruleset := sshVRFOutputs(t, cfg)["nftables/routier.nft"].Content
	if !strings.Contains(ruleset, "define mgmt_network = ") || !strings.Contains(ruleset, `iifname "mgmt" ip saddr $mgmt_network tcp dport 2222 accept`) {
		t.Fatalf("ruleset does not open SSH in the VRF:\n%s", ruleset)
	}

	cfg.SSH.VRFs["mgmt"].DisableAutoRules = true
	if rules := sshVRFAutoRules(cfg); len(rules) != 0 {
		t.Fatalf("auto rules emitted while disabled: %v", rules)
	}

	cfg.SSH.VRFs["mgmt"].DisableAutoRules = false
	cfg.SSH.VRFs["mgmt"].Port = 0
	cfg.SSH.Port = 0
	if rules := strings.Join(sshVRFAutoRules(cfg), "\n"); !strings.Contains(rules, "tcp dport 22 accept") {
		t.Fatalf("default port not used:\n%s", rules)
	}
}

func TestSSHVRFNoInstances(t *testing.T) {
	for _, cfg := range []*config.Config{{}, {SSH: &config.SSH{}}} {
		outputs, err := renderSSHVRFs(cfg, "")
		if err != nil || len(outputs) != 0 {
			t.Fatalf("outputs = %v, err = %v", outputs, err)
		}
	}
}
