package config

import (
	"fmt"
	"strings"
	"testing"
)

func nat64VRFTestConfig() *Config {
	return &Config{
		Interfaces: map[string]*Interface{"wan": {}},
		VRFs:       map[string]*VRFConfig{"infra": {Table: 2110}},
		Nftables: &NftablesConfig{NAT64: map[string]*NAT64Subnet{
			"infra": {Enabled: true, ID: 11, VRF: "infra", Source: "2001:db8:3::/64", Egress: "wan", Gateway: "192.0.2.1", Pool4: "192.0.2.65"},
		}},
	}
}

func TestNAT64VRFNeedsNoInterfaceOrAdvertisements(t *testing.T) {
	validateNAT64(nat64VRFTestConfig(), func(format string, args ...any) { t.Errorf(format, args...) })
}

func TestNAT64VRFRejectsMisconfiguration(t *testing.T) {
	cfg := nat64VRFTestConfig()
	entry := cfg.Nftables.NAT64["infra"]
	entry.VRF = "missing"
	entry.Interface = "wan"
	entry.DNS64 = true
	var failures []string
	validateNAT64(cfg, func(format string, args ...any) { failures = append(failures, fmt.Sprintf(format, args...)) })
	result := strings.Join(failures, "\n")
	for _, expected := range []string{"configured VRF", "either interface or vrf", "not supported for VRF clients"} {
		if !strings.Contains(result, expected) {
			t.Errorf("missing %q in %s", expected, result)
		}
	}
}

func TestNAT64InterfaceInVRFPointsToVRFSetting(t *testing.T) {
	cfg := nat64TestConfig()
	cfg.Interfaces["public"].VRF = "infra"
	var failures []string
	validateNAT64(cfg, func(format string, args ...any) { failures = append(failures, fmt.Sprintf(format, args...)) })
	if !strings.Contains(strings.Join(failures, "\n"), "need the vrf setting") {
		t.Fatal(failures)
	}
}
