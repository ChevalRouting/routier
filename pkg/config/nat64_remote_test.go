package config

import (
	"fmt"
	"strings"
	"testing"
)

func nat64RemoteConfig() *Config {
	cfg := nat64VRFTestConfig()
	entry := cfg.Nftables.NAT64["infra"]
	entry.RemoteSources = []string{"2001:db8:4::/64", "2001:db8:5::/64"}
	entry.EgressAddress = "192.0.2.4"
	cfg.HA = &HA{VRRP: []*VRRPInstance{{ID: 3, Interface: "wan", VIPs: []string{"192.0.2.4"}}}}
	return cfg
}

func TestNAT64RemoteSources(t *testing.T) {
	validateNAT64(nat64RemoteConfig(), func(format string, args ...any) { t.Errorf(format, args...) })
}

func TestNAT64RemoteSourcesRejected(t *testing.T) {
	cases := map[string]func(cfg *Config){
		"canonical IPv6 client prefix": func(cfg *Config) { cfg.Nftables.NAT64["infra"].RemoteSources = []string{"192.0.2.0/24"} },
		"requires the vrf setting":     func(cfg *Config) { cfg.Nftables.NAT64["infra"].VRF = "" },
		"VRRP instance":                func(cfg *Config) { cfg.Nftables.NAT64["infra"].EgressAddress = "192.0.2.5" },
		"overlaps": func(cfg *Config) {
			other := *cfg.Nftables.NAT64["infra"]
			other.ID, other.Pool4, other.RemoteSources, other.Source = 12, "192.0.2.66", nil, "2001:db8:5::/80"
			cfg.Nftables.NAT64["other"] = &other
		},
	}
	for expected, change := range cases {
		cfg := nat64RemoteConfig()
		change(cfg)
		var failures []string
		validateNAT64(cfg, func(format string, args ...any) { failures = append(failures, fmt.Sprintf(format, args...)) })
		if !strings.Contains(strings.Join(failures, "\n"), expected) {
			t.Errorf("missing %q in %v", expected, failures)
		}
	}
}

func TestNAT64EgressAddressMayBeAnInterfaceAddress(t *testing.T) {
	cfg := nat64RemoteConfig()
	cfg.HA = nil
	cfg.Interfaces["wan"].Addresses = []string{"192.0.2.4/32"}
	validateNAT64(cfg, func(format string, args ...any) { t.Errorf(format, args...) })
}

func TestVRRPVRFNetworksValidation(t *testing.T) {
	cfg := &Config{Routing: &Routing{VRFs: map[string]*VRFRouting{"dmz": {BGP: &BGP{AddressFamilies: map[string]*BGPAddressFamily{"ipv6-unicast": {Networks: []string{"64:ff9b::/96"}}}}}}}}
	validateVRRPVRFNetworks(cfg, &VRRPVRFNetworks{VRFs: []string{"dmz"}, Networks: []string{"64:ff9b::/96"}}, 0, func(format string, args ...any) { t.Errorf(format, args...) })

	for _, invalid := range []VRRPVRFNetworks{{}, {VRFs: []string{"missing"}, Networks: []string{"64:ff9b::/96"}}, {VRFs: []string{"dmz"}, Networks: []string{"2001:db8::/32"}}} {
		count := 0
		validateVRRPVRFNetworks(cfg, &invalid, 0, func(_ string, _ ...any) { count++ })
		if count == 0 {
			t.Errorf("accepted %+v", invalid)
		}
	}
}
