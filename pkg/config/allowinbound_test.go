package config

import (
	"strings"
	"testing"
)

func vrfAllowInboundConfig(names ...string) *Config {
	return &Config{
		Interfaces: map[string]*Interface{
			"core":   {Addresses: []string{"192.0.2.1/31"}},
			"public": {VRF: "dmz", Addresses: []string{"198.51.100.1/24"}},
		},
		VRFs: map[string]*VRFConfig{"dmz": {Table: 1001}},
		VPN:  VPNConfig{Wireguard: map[string]*Wireguard{"wg0": {VRF: "dmz"}}},
		Routing: &Routing{VRFs: map[string]*VRFRouting{"dmz": {
			BGP:   &BGP{ASN: 65000, RouterID: "192.0.2.1", AllowInbound: names},
			OSPF6: &OSPF6{AllowInbound: names},
		}}},
	}
}

func vrfAllowInboundErrors(cfg *Config) string {
	return collectErrors(func(add addfunc) { validateRouting(cfg, add) })
}

func TestValidateVRFAllowInboundAcceptsMembers(t *testing.T) {
	if got := vrfAllowInboundErrors(vrfAllowInboundConfig("public", "wg0")); strings.Contains(got, "allow_inbound") {
		t.Fatalf("unexpected errors: %s", got)
	}
}

func TestValidateVRFAllowInboundRejectsForeignInterfaces(t *testing.T) {
	got := vrfAllowInboundErrors(vrfAllowInboundConfig("public", "core", "missing"))
	for _, want := range []string{
		"routing.vrfs.dmz.bgp.allow_inbound[1]: interface core does not belong to vrf dmz",
		"routing.vrfs.dmz.bgp.allow_inbound[2]: interface missing does not belong to vrf dmz",
		"routing.vrfs.dmz.ospf6.allow_inbound[1]: interface core does not belong to vrf dmz",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}

	if strings.Contains(got, "allow_inbound[0]") {
		t.Errorf("member rejected: %q", got)
	}
}
