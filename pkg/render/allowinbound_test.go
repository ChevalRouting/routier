package render

import (
	"slices"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func allowInboundTestConfig() *config.Config {
	return &config.Config{
		Interfaces: map[string]*config.Interface{
			"core":   {Device: "eth0", Addresses: []string{"192.0.2.1/31", "2001:db8::1/127"}},
			"public": {Device: "eth1", VRF: "dmz", Addresses: []string{"198.51.100.1/24", "2001:db8:1::1/64"}},
			"segment": {Type: "vnet", Select: "vx0", Device: "rtseg", VRF: "dmz", VNet: &config.VNet{VNI: 100, VLAN: 100, Gateway: &config.VNetGateway{
				IPs: []string{"203.0.113.1/24", "2001:db8:2::1/64"},
			}}},
		},
		VRFs: map[string]*config.VRFConfig{"dmz": {Table: 1001}},
		Routing: &config.Routing{
			BGP: &config.BGP{ASN: 65000, AllowInbound: []string{"core"}},
			VRFs: map[string]*config.VRFRouting{"dmz": {
				BGP:   &config.BGP{ASN: 65000, AllowInbound: []string{"public", "segment"}},
				OSPF:  &config.OSPF{AllowInbound: []string{"public"}},
				OSPF6: &config.OSPF6{AllowInbound: []string{"public"}},
			}},
		},
	}
}

func assertRules(t *testing.T, got []string, want ...string) {
	t.Helper()
	for _, rule := range want {
		if !slices.Contains(got, rule) {
			t.Errorf("missing %q in:\n%s", rule, strings.Join(got, "\n"))
		}
	}
}

func TestRoutingAllowDefaultVRFMatchesInterface(t *testing.T) {
	assertRules(t, routingAllowRules(allowInboundTestConfig()),
		`iifname $core_interfaces ip saddr $core_network tcp dport 179 accept comment "routier: bgp"`,
		`iifname $core_interfaces ip6 saddr $core_network6 tcp dport 179 accept comment "routier: bgp"`,
		`iifname $core_interfaces ip saddr $core_network udp dport { 3784, 3785 } accept comment "routier: bfd"`,
		`iifname $core_interfaces ip6 saddr $core_network6 udp dport { 3784, 3785 } accept comment "routier: bfd"`,
	)
}

func TestRoutingAllowVRFMemberMatchesVRF(t *testing.T) {
	got := routingAllowRules(allowInboundTestConfig())
	assertRules(t, got,
		`iifname "dmz" ip saddr $public_network tcp dport 179 accept comment "routier: bgp"`,
		`iifname "dmz" ip6 saddr $public_network6 tcp dport 179 accept comment "routier: bgp"`,
		`iifname "dmz" ip saddr $public_network udp dport { 3784, 3785 } accept comment "routier: bfd"`,
		`iifname "dmz" ip6 saddr $public_network6 udp dport { 3784, 3785 } accept comment "routier: bfd"`,
		`iifname "dmz" ip saddr $public_network meta l4proto 89 accept comment "routier: ospf"`,
		`iifname "dmz" ip6 saddr fe80::/10 meta l4proto 89 accept comment "routier: ospf6"`,
	)

	for _, rule := range got {
		if strings.Contains(rule, "$public_interfaces") || strings.Contains(rule, "$segment_interfaces") {
			t.Errorf("vrf member matched by its own name: %s", rule)
		}
	}
}

func TestRoutingAllowVNetGatewayScopesSources(t *testing.T) {
	cfg := allowInboundTestConfig()
	assertRules(t, routingAllowRules(cfg),
		`iifname "dmz" ip saddr $segment_network tcp dport 179 accept comment "routier: bgp"`,
		`iifname "dmz" ip6 saddr $segment_network6 tcp dport 179 accept comment "routier: bgp"`,
	)

	defines := nftDefines(&TemplateData{Config: cfg}, cfg)
	for _, want := range []string{
		"define segment_address = 203.0.113.1\n",
		"define segment_network = 203.0.113.0/24\n",
		"define segment_network6 = 2001:db8:2::/64\n",
	} {
		if !strings.Contains(defines, want) {
			t.Errorf("missing %q in:\n%s", want, defines)
		}
	}

	if strings.Contains(defines, "203.0.113.1,") || strings.Contains(defines, "define me = 203.0.113.1\n") {
		t.Errorf("gateway address must not join $me:\n%s", defines)
	}
}

func TestVNetGatewayNetworkIsNotDuplicated(t *testing.T) {
	cfg := allowInboundTestConfig()
	cfg.Interfaces["segment"].Addresses = []string{"203.0.113.2/24"}
	defines := nftDefines(&TemplateData{Config: cfg}, cfg)
	for _, want := range []string{
		"define segment_address = { 203.0.113.2, 203.0.113.1 }\n",
		"define segment_network = 203.0.113.0/24\n",
	} {
		if !strings.Contains(defines, want) {
			t.Errorf("missing %q in:\n%s", want, defines)
		}
	}
}
