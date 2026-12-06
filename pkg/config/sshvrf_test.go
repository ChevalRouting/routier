package config

import (
	"slices"
	"strings"
	"testing"
)

func sshVRFConfig(instance *SSHVRF) *Config {
	return &Config{
		Interfaces: map[string]*Interface{
			"mgmt": {VRF: "mgmt", Addresses: []string{"192.0.2.1/24", "2001:db8::1/64"}},
			"lan":  {Addresses: []string{"198.51.100.1/24"}},
		},
		VRFs: map[string]*VRFConfig{"mgmt": {Table: 1001}},
		SSH:  &SSH{Port: 22, VRFs: map[string]*SSHVRF{"mgmt": instance}},
	}
}

func sshVRFErrors(cfg *Config) string {
	return collectErrors(func(add addfunc) { validateSSH(cfg, add) })
}

func TestValidateSSHVRFAcceptsVRFAddresses(t *testing.T) {
	cfg := sshVRFConfig(&SSHVRF{Enabled: true, Listen: []string{"iface(mgmt)", "192.0.2.1"}, AllowInbound: []string{"mgmt"}, Port: 2222})
	if got := sshVRFErrors(cfg); got != "" {
		t.Fatalf("unexpected errors: %s", got)
	}
}

func TestValidateSSHVRFAllowsEmptyListen(t *testing.T) {
	if got := sshVRFErrors(sshVRFConfig(&SSHVRF{Enabled: true})); got != "" {
		t.Fatalf("unexpected errors: %s", got)
	}
}

func TestValidateSSHVRFRejectsUnknownVRF(t *testing.T) {
	cfg := sshVRFConfig(&SSHVRF{Enabled: true})
	cfg.SSH.VRFs["blue"] = &SSHVRF{Enabled: true}
	cfg.SSH.VRFs["../x"] = &SSHVRF{Enabled: true}
	got := sshVRFErrors(cfg)
	for _, want := range []string{"ssh.vrfs.blue: VRF does not exist", "ssh.vrfs.../x: VRF does not exist"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestValidateSSHVRFRejectsNilInstance(t *testing.T) {
	if got := sshVRFErrors(sshVRFConfig(nil)); !strings.Contains(got, "ssh.vrfs.mgmt: instance is required") {
		t.Fatalf("nil instance not reported: %q", got)
	}
}

func TestValidateSSHVRFRejectsForeignAddresses(t *testing.T) {
	cfg := sshVRFConfig(&SSHVRF{Enabled: true, Listen: []string{"iface(lan)", "203.0.113.1"}, AllowInbound: []string{"lan", "missing"}})
	got := sshVRFErrors(cfg)
	for _, want := range []string{
		"ssh.vrfs.mgmt: listen address 198.51.100.1 does not belong to the VRF",
		"ssh.vrfs.mgmt: listen address 203.0.113.1 does not belong to the VRF",
		"ssh.vrfs.mgmt: inbound interface lan does not belong to the VRF",
		"ssh.vrfs.mgmt: inbound interface missing does not belong to the VRF",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestValidateSSHVRFRejectsUnresolvableListen(t *testing.T) {
	got := sshVRFErrors(sshVRFConfig(&SSHVRF{Enabled: true, Listen: []string{"iface(nope)", "not an address"}}))
	if strings.Count(got, "ssh.vrfs.mgmt: listen") != 2 {
		t.Fatalf("unresolvable listen not reported: %q", got)
	}
}

func TestValidateSSHVRFChecksSettings(t *testing.T) {
	got := sshVRFErrors(sshVRFConfig(&SSHVRF{Port: 70000, PasswordAuth: "maybe", MaxAuthTries: -1}))
	for _, want := range []string{
		"ssh.vrfs.mgmt: port must be between 1 and 65535",
		"ssh.vrfs.mgmt: password_auth must be yes or no",
		"ssh.vrfs.mgmt: max_auth_tries must be positive",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}

	if strings.Contains(got, "ssh: ") {
		t.Fatalf("instance error attributed to the main sshd: %q", got)
	}
}

func TestSSHWithVRFOverridesAndInherits(t *testing.T) {
	main := &SSH{Port: 22, PasswordAuth: "no", PermitRootLogin: "no", AllowUsers: []string{"admin"}, Banner: "/etc/issue.net", VRFs: map[string]*SSHVRF{"mgmt": {}}}
	merged := main.WithVRF(&SSHVRF{Port: 2222, PermitRootLogin: "prohibit-password", AllowGroups: []string{"wheel"}})
	if merged.Port != 2222 || merged.PermitRootLogin != "prohibit-password" || !slices.Equal(merged.AllowGroups, []string{"wheel"}) {
		t.Fatalf("overrides not applied: %+v", merged)
	}

	if merged.PasswordAuth != "no" || !slices.Equal(merged.AllowUsers, []string{"admin"}) || merged.Banner != "/etc/issue.net" {
		t.Fatalf("main settings not inherited: %+v", merged)
	}

	if merged.VRFs != nil || main.Port != 22 || main.VRFs == nil {
		t.Fatalf("merge leaked into the main settings: %+v %+v", merged, main)
	}
}
