package config

import (
	"strings"
	"testing"
)

func wireguardVRFConfig(wg *Wireguard) *Config {
	return &Config{
		Hostname: "router",
		VRFs:     map[string]*VRFConfig{"services": {Table: 1010}},
		VPN:      VPNConfig{Wireguard: map[string]*Wireguard{"wg-admin": wg}},
	}
}

func wireguardErrors(cfg *Config) []string {
	var found []string
	for _, err := range Validate(cfg, false) {
		if strings.HasPrefix(err.Error(), "vpn.wireguard.wg-admin") {
			found = append(found, err.Error())
		}
	}

	return found
}

func TestWireguardVRFAccepted(t *testing.T) {
	cfg := wireguardVRFConfig(&Wireguard{PrivateKeyFile: "/etc/wireguard/adm.key", VRF: "services", Table: "off", Addresses: []string{"203.0.113.242/32"}})
	if errs := wireguardErrors(cfg); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	cfg.VPN.Wireguard["wg-admin"].Table = ""
	if errs := wireguardErrors(cfg); len(errs) != 0 {
		t.Fatalf("an empty table renders off: %v", errs)
	}
}

func TestWireguardVRFMustExist(t *testing.T) {
	cfg := wireguardVRFConfig(&Wireguard{PrivateKey: "key", VRF: "missing"})
	errs := wireguardErrors(cfg)
	if len(errs) != 1 || !strings.Contains(errs[0], `vrf "missing" not declared in vrfs`) {
		t.Fatalf("errors = %v", errs)
	}
}

func TestWireguardVRFRequiresTableOff(t *testing.T) {
	for _, table := range []string{"auto", "1010"} {
		cfg := wireguardVRFConfig(&Wireguard{PrivateKey: "key", VRF: "services", Table: table})
		errs := wireguardErrors(cfg)
		if len(errs) != 1 || !strings.Contains(errs[0], "table must be off with a vrf") {
			t.Fatalf("table %s: errors = %v", table, errs)
		}
	}
}
