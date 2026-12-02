package rendertest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
)

func renderNft(t *testing.T, cfg *config.Config) string {
	t.Helper()
	outs, err := render.All(cfg)
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	for _, o := range outs {
		if o.Name == "nftables/routier.nft" {
			return o.Content
		}
	}

	t.Fatal("nftables/routier.nft not rendered")
	return ""
}

func TestNftRoutierOwnsChains(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "rtr",
		Interfaces: map[string]*config.Interface{"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}}},
		Nftables: &config.NftablesConfig{
			Chains: map[string]*config.NftChain{
				"input": {
					Policy: "drop",
					Rules:  "tcp dport 443 accept",
					Managed: []config.ManagedRule{
						{Match: &config.RuleMatch{Protocol: "tcp", DPort: "179"}, Action: "accept", Comment: "bgp"},
					},
				},
				"postrouting": {
					Rules: `oifname "eth0" masquerade`,
				},
			},
		},
	}

	out := renderNft(t, cfg)

	if !strings.Contains(out, "table inet routier {") {
		t.Fatalf("expected routier table, got:\n%s", out)
	}

	for _, want := range []string{
		"type filter hook input priority filter; policy drop;",
		"type filter hook forward priority filter; policy drop;",
		"type filter hook output priority filter; policy accept;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q, got:\n%s", want, out)
		}
	}

	if strings.Contains(out, "tcp dport { ssh, 8080 } accept") {
		t.Fatalf("base rules should not be injected, got:\n%s", out)
	}

	if !strings.Contains(out, "tcp dport 443 accept") {
		t.Fatalf("expected user rule, got:\n%s", out)
	}

	if !strings.Contains(out, `tcp dport 179 accept comment "bgp"`) {
		t.Fatalf("expected managed rule, got:\n%s", out)
	}

	if strings.Index(out, `tcp dport 179 accept comment "bgp"`) > strings.Index(out, "tcp dport 443 accept") {
		t.Fatalf("managed rules must render before hand-written rules, got:\n%s", out)
	}

	if !strings.Contains(out, "type nat hook postrouting priority srcnat; policy accept;") ||
		!strings.Contains(out, `oifname "eth0" masquerade`) {
		t.Fatalf("expected postrouting nat chain, got:\n%s", out)
	}

	if strings.Contains(out, "hook prerouting") {
		t.Fatalf("prerouting should not be emitted when unused, got:\n%s", out)
	}
}

func TestNftDefinesAndPolicyOverride(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "rtr",
		Interfaces: map[string]*config.Interface{"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}}},
		Nftables: &config.NftablesConfig{
			Defines: "define my_set = { 10.0.0.0/8 }",
			Chains: map[string]*config.NftChain{
				"input": {Policy: "accept", Rules: "ip saddr $my_set accept"},
			},
		},
	}
	out := renderNft(t, cfg)

	defIdx := strings.Index(out, "define my_set =")
	tableIdx := strings.Index(out, "table inet routier {")
	if defIdx < 0 || tableIdx < 0 || defIdx > tableIdx {
		t.Fatalf("custom define must precede routier table, got:\n%s", out)
	}

	if !strings.Contains(out, "type filter hook input priority filter; policy accept;") {
		t.Fatalf("expected input policy override to accept, got:\n%s", out)
	}
}

func TestNftFileAndInclude(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "in.nft"), []byte("ip daddr 10.0.0.0/8 accept\n\nmeta l4proto icmp accept\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "custom.nft"), []byte("table ip my_nat {\n  chain x {}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Hostname:   "rtr",
		BaseDir:    dir,
		Interfaces: map[string]*config.Interface{"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}}},
		Nftables: &config.NftablesConfig{
			Chains:  map[string]*config.NftChain{"forward": {Files: []string{"in.nft"}}},
			Include: []string{"custom.nft"},
		},
	}
	out := renderNft(t, cfg)

	if !strings.Contains(out, "ip daddr 10.0.0.0/8 accept") {
		t.Fatalf("expected file rule injected into forward chain, got:\n%s", out)
	}

	tableIdx := strings.Index(out, "table inet routier {")
	incIdx := strings.Index(out, "table ip my_nat {")
	if incIdx < 0 || incIdx < tableIdx {
		t.Fatalf("expected include rendered after routier table, got:\n%s", out)
	}
}

func TestNftVRFDefines(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		VRFs: map[string]*config.VRFConfig{
			"vm-public": {Table: 100},
			"mgmt":      {Table: 200},
		},
		Interfaces: map[string]*config.Interface{
			"wan":  {Device: "eth0", Addresses: []string{"203.0.113.2/24"}, VRF: "vm-public"},
			"wan2": {Device: "eth1", VRF: "vm-public"},
		},
	}
	out := renderNft(t, cfg)

	if !strings.Contains(out, `define vrf_vm_public_interfaces = "vm-public"`) {
		t.Fatalf("expected vrf master device define, got:\n%s", out)
	}

	if !strings.Contains(out, `define vrf_vm_public_members = { "eth0", "eth1" }`) {
		t.Fatalf("expected vrf members define, got:\n%s", out)
	}

	if !strings.Contains(out, `define vrf_mgmt_interfaces = "mgmt"`) {
		t.Fatalf("expected second vrf interface define, got:\n%s", out)
	}

	if strings.Contains(out, "define vrf_mgmt_members") {
		t.Fatalf("vrf with no members should not emit a members define, got:\n%s", out)
	}

	if !strings.Contains(out, `define vrfs = { "mgmt", "vm-public" }`) {
		t.Fatalf("expected vrfs aggregate define, got:\n%s", out)
	}
}

func TestNftVRFNameCollision(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "rtr",
		VRFs:       map[string]*config.VRFConfig{"wan": {Table: 100}},
		Interfaces: map[string]*config.Interface{"wan": {Device: "eth0", VRF: "wan"}},
	}
	out := renderNft(t, cfg)

	if strings.Count(out, "define wan_interfaces = ") != 1 {
		t.Fatalf("expected a single wan_interfaces define, got:\n%s", out)
	}

	if !strings.Contains(out, `define wan_interfaces = "eth0"`) {
		t.Fatalf("expected the interface define, got:\n%s", out)
	}

	if !strings.Contains(out, `define vrf_wan_interfaces = "wan"`) {
		t.Fatalf("expected the vrf define prefixed, got:\n%s", out)
	}
}

func TestNftWireguardAllowOptIn(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "rtr",
		Interfaces: map[string]*config.Interface{"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}}},
		VPN: config.VPNConfig{Wireguard: map[string]*config.Wireguard{
			"wg0": {ListenPort: 51900, AllowInbound: true},
			"wg1": {ListenPort: 51820, AllowInbound: true},
			"wg2": {ListenPort: 51000},
		}},
	}
	out := renderNft(t, cfg)
	if !strings.Contains(out, `udp dport { 51820, 51900 } accept comment "routier: wireguard"`) {
		t.Fatalf("expected opted-in wireguard ports allowed, got:\n%s", out)
	}

	if strings.Contains(out, "51000") {
		t.Fatalf("non-opted-in wireguard port should not be allowed, got:\n%s", out)
	}
}

func TestNftContextAllows(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}},
			"lan": {Device: "eth1", Addresses: []string{"10.0.0.1/24", "2a0c:1::1/64"}},
			"dmz": {Device: "eth3"},
		},
		Routing: &config.Routing{
			BGP:  &config.BGP{ASN: 65000, AllowInbound: []string{"lan"}},
			OSPF: &config.OSPF{AllowInbound: []string{"lan"}},
		},
		HA: &config.HA{
			Conntrackd: &config.Conntrackd{Interface: "eth2", Port: 3780, AllowInbound: true},
			VRRP: []*config.VRRPInstance{
				{ID: 10, Interface: "lan", VIPs: []string{"10.0.0.1/24"}, AllowInbound: true},
				{ID: 20, Interface: "dmz", VIPs: []string{"10.0.1.1/24"}},
			},
		},
	}
	out := renderNft(t, cfg)
	if !strings.Contains(out, `iifname "eth2" udp dport 3780 accept comment "routier: conntrackd"`) {
		t.Fatalf("expected conntrackd allow, got:\n%s", out)
	}

	if !strings.Contains(out, `iifname "eth1" meta l4proto 112 accept comment "routier: vrrp"`) {
		t.Fatalf("expected vrrp allow on eth1, got:\n%s", out)
	}

	if strings.Contains(out, `iifname "eth3" meta l4proto 112`) {
		t.Fatalf("non-opted-in vrrp instance should not be allowed, got:\n%s", out)
	}

	if !strings.Contains(out, `iifname $lan_interfaces ip saddr $lan_network tcp dport 179 accept comment "routier: bgp"`) {
		t.Fatalf("expected scoped bgp v4 allow, got:\n%s", out)
	}

	if !strings.Contains(out, `iifname $lan_interfaces ip6 saddr $lan_network6 tcp dport 179 accept comment "routier: bgp"`) {
		t.Fatalf("expected scoped bgp v6 allow, got:\n%s", out)
	}

	if !strings.Contains(out, `iifname $lan_interfaces ip saddr $lan_network meta l4proto 89 accept comment "routier: ospf"`) {
		t.Fatalf("expected scoped ospf v4 allow, got:\n%s", out)
	}
}

func bfdAllowConfig(allow []string, neighbors ...config.BGPNeighbor) *config.Config {
	return &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}},
			"hv":  {Device: "eth1", Addresses: []string{"10.20.0.1/24", "2a0c:20::1/64"}},
		},
		Routing: &config.Routing{
			BGP: &config.BGP{ASN: 65000, RouterID: "10.20.0.1", AllowInbound: allow, Neighbors: neighbors},
		},
	}
}

func TestNftBGPAllowInboundOpensBFD(t *testing.T) {
	out := renderNft(t, bfdAllowConfig([]string{"hv"}, config.BGPNeighbor{Address: "10.20.0.10", RemoteASN: 65010, BFD: true}))

	want := []string{
		`iifname $hv_interfaces ip saddr $hv_network tcp dport 179 accept comment "routier: bgp"`,
		`iifname $hv_interfaces ip6 saddr $hv_network6 tcp dport 179 accept comment "routier: bgp"`,
		`iifname $hv_interfaces ip saddr $hv_network udp dport { 3784, 3785 } accept comment "routier: bfd"`,
		`iifname $hv_interfaces ip6 saddr $hv_network6 udp dport { 3784, 3785 } accept comment "routier: bfd"`,
	}
	for _, rule := range want {
		if !strings.Contains(out, rule) {
			t.Fatalf("expected %q, got:\n%s", rule, out)
		}
	}

	if strings.Contains(out, "4784") {
		t.Fatalf("single-hop neighbors must not open multihop bfd, got:\n%s", out)
	}

	if strings.Contains(out, `$wan_interfaces ip saddr $wan_network udp dport`) {
		t.Fatalf("bfd must only be allowed on allow_inbound interfaces, got:\n%s", out)
	}
}

func TestNftBGPAllowInboundBFDRulesFollowBGP(t *testing.T) {
	out := renderNft(t, bfdAllowConfig([]string{"hv"}))

	bgp := strings.Index(out, `ip6 saddr $hv_network6 tcp dport 179 accept`)
	bfd := strings.Index(out, `ip saddr $hv_network udp dport { 3784, 3785 } accept`)
	if bgp < 0 || bfd < bgp {
		t.Fatalf("bfd rules must follow the bgp rules of the interface, got:\n%s", out)
	}
}

func TestNftBGPAllowInboundMultihopBFD(t *testing.T) {
	cfg := bfdAllowConfig([]string{"hv", "wan"},
		config.BGPNeighbor{Address: "2a0c:20::10", RemoteASN: 65010, EBGPMultihop: 2, BFD: true},
		config.BGPNeighbor{Address: "203.0.113.9", RemoteASN: 65020, EBGPMultihop: 2},
		config.BGPNeighbor{Address: "198.51.100.1", RemoteASN: 65030, EBGPMultihop: 4, BFD: true},
	)
	out := renderNft(t, cfg)

	if !strings.Contains(out, `iifname $hv_interfaces ip6 saddr $hv_network6 udp dport { 3784, 3785, 4784 } accept comment "routier: bfd"`) {
		t.Fatalf("a multihop bfd neighbor on the subnet must open 4784, got:\n%s", out)
	}

	if !strings.Contains(out, `iifname $wan_interfaces ip saddr $wan_network udp dport { 3784, 3785 } accept comment "routier: bfd"`) {
		t.Fatalf("multihop without bfd, or off the subnet, must not open 4784, got:\n%s", out)
	}
}

func TestNftNoBGPAllowInboundNoBFD(t *testing.T) {
	out := renderNft(t, bfdAllowConfig(nil,
		config.BGPNeighbor{Address: "10.20.0.10", RemoteASN: 65010, BFD: true},
		config.BGPNeighbor{Address: "10.20.0.11", RemoteASN: 65011, EBGPMultihop: 2, BFD: true},
	))

	for _, s := range []string{"3784", "3785", "4784", "routier: bfd", "routier: bgp"} {
		if strings.Contains(out, s) {
			t.Fatalf("no allow_inbound must emit no %q, got:\n%s", s, out)
		}
	}
}

func TestNftAnycastInMe(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24", "2a0c:1::2/64"}},
		},
		Routing: &config.Routing{
			Anycast: &config.AnycastConfig{
				Services: []config.AnycastService{
					{
						Name:       "dns",
						AnycastIPs: []string{"192.0.2.53/32", "2001:db8::53/128"},
						Endpoints:  []config.AnycastEndpoint{{IP: "10.0.0.53"}},
					},
				},
			},
		},
	}
	out := renderNft(t, cfg)

	if !strings.Contains(out, `define me = { 203.0.113.2, 192.0.2.53 }`) {
		t.Fatalf("expected anycast v4 IP folded into me, got:\n%s", out)
	}

	if !strings.Contains(out, `define me6 = { 2a0c:1::2, 2001:db8::53 }`) {
		t.Fatalf("expected anycast v6 IP folded into me6, got:\n%s", out)
	}

	if !strings.Contains(out, `define anycast_dns = 192.0.2.53`) {
		t.Fatalf("expected per-service anycast v4 define, got:\n%s", out)
	}

	if !strings.Contains(out, `define anycast_dns6 = 2001:db8::53`) {
		t.Fatalf("expected per-service anycast v6 define, got:\n%s", out)
	}

	if strings.Contains(out, "10.0.0.53") && strings.Contains(out, "define me = { 203.0.113.2, 192.0.2.53, 10.0.0.53") {
		t.Fatalf("anycast endpoint IPs should not be part of me, got:\n%s", out)
	}
}

func TestNftDNSAutoAllow(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"lan": {Device: "eth1", Addresses: []string{"10.0.0.1/24"}},
			"wan": {Device: "eth0", Addresses: []string{"203.0.113.2/24"}},
		},
		DNS: &config.DNS{
			Server: &config.DNSServer{
				Enabled:      true,
				Listen:       []string{"iface(lan)"},
				AllowFrom:    []string{"10.0.0.0/24", "2a0c:1::/64"},
				AllowInbound: []string{"lan"},
				Upstreams:    []string{"1.1.1.1"},
			},
		},
	}
	out := renderNft(t, cfg)

	for _, want := range []string{
		"define dns_allow_from = 10.0.0.0/24",
		"define dns_allow_from6 = 2a0c:1::/64",
		"define dns_listen = 10.0.0.1",
		`iifname $lan_interfaces ip saddr $dns_allow_from meta l4proto { tcp, udp } th dport 53 accept comment "routier: dns"`,
		`iifname $lan_interfaces ip6 saddr $dns_allow_from6 meta l4proto { tcp, udp } th dport 53 accept comment "routier: dns"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}

	if strings.Contains(out, "$wan_interfaces ip saddr $dns_allow_from") {
		t.Fatalf("dns must only be allowed on allow_inbound interfaces, got:\n%s", out)
	}
}

func TestNftDNSAutoAllowOptIn(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "rtr",
		Interfaces: map[string]*config.Interface{"lan": {Device: "eth1", Addresses: []string{"10.0.0.1/24"}}},
		DNS: &config.DNS{
			Server: &config.DNSServer{
				Enabled:   true,
				Listen:    []string{"iface(lan)"},
				AllowFrom: []string{"10.0.0.0/24"},
				Upstreams: []string{"1.1.1.1"},
			},
		},
	}

	if out := renderNft(t, cfg); strings.Contains(out, "routier: dns") {
		t.Fatalf("no allow_inbound must emit no dns rule, got:\n%s", out)
	}
}

func TestNftDNSAutoAllowHonoursPort(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "rtr",
		Interfaces: map[string]*config.Interface{"lan": {Device: "eth1", Addresses: []string{"10.0.0.1/24"}}},
		DNS: &config.DNS{
			Server: &config.DNSServer{
				Enabled:      true,
				Port:         5353,
				Listen:       []string{"iface(lan)"},
				AllowFrom:    []string{"10.0.0.0/24"},
				AllowInbound: []string{"lan"},
				Upstreams:    []string{"1.1.1.1"},
			},
		},
	}

	out := renderNft(t, cfg)
	if !strings.Contains(out, "th dport 5353 accept") {
		t.Fatalf("expected the configured port in the dns allow, got:\n%s", out)
	}

	if strings.Contains(out, "th dport 53 accept") {
		t.Fatalf("must not hardcode port 53, got:\n%s", out)
	}
}

func TestNftScopedAllowResolvesVLANAndWireguard(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"lan": {
				Device:    "eth1",
				Addresses: []string{"10.0.0.1/24"},
			},
			"servers": {
				Type:      "vlan",
				Select:    "lan",
				Device:    "servers",
				Addresses: []string{"10.0.100.1/24"},
				VLAN:      &config.VLAN{ID: 100},
			},
		},
		VPN: config.VPNConfig{Wireguard: map[string]*config.Wireguard{
			"tun0": {Addresses: []string{"172.31.0.1/29"}, PrivateKey: "dGVzdA=="},
		}},
		Routing: &config.Routing{
			BGP:  &config.BGP{ASN: 65000, RouterID: "10.0.0.1", AllowInbound: []string{"tun0"}},
			OSPF: &config.OSPF{RouterID: "10.0.0.1", AllowInbound: []string{"servers"}},
		},
	}
	out := renderNft(t, cfg)

	if !strings.Contains(out, `iifname $tun0_interfaces ip saddr $tun0_network tcp dport 179 accept comment "routier: bgp"`) {
		t.Fatalf("bgp allow_inbound on a wireguard interface must emit a rule, got:\n%s", out)
	}

	if !strings.Contains(out, `iifname $servers_interfaces ip saddr $servers_network meta l4proto 89 accept comment "routier: ospf"`) {
		t.Fatalf("ospf allow_inbound on a vlan must emit a rule, got:\n%s", out)
	}
}

func TestNftVRRPAllowResolvesTransportDevice(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"lan":  {Device: "eth1", Addresses: []string{"10.0.0.2/24"}},
			"sync": {Device: "eth2", Addresses: []string{"10.255.255.1/30"}},
		},
		HA: &config.HA{
			VRRP: []*config.VRRPInstance{{ID: 1, Interface: "lan", Transport: "sync", VIPs: []string{"10.0.0.1/32"}, AllowInbound: true}},
		},
	}

	out := renderNft(t, cfg)
	if !strings.Contains(out, `iifname "eth2" meta l4proto 112 accept comment "routier: vrrp"`) {
		t.Fatalf("vrrp allow must use the resolved transport device, got:\n%s", out)
	}

	if strings.Contains(out, `iifname "sync"`) {
		t.Fatalf("vrrp allow must not use the logical name, got:\n%s", out)
	}
}

func TestNftDisableAutoRules(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"lan": {Device: "eth1", Addresses: []string{"10.0.0.1/24", "2001:db8::1/64"}},
		},
		VPN: config.VPNConfig{Wireguard: map[string]*config.Wireguard{"wg0": {ListenPort: 51820, AllowInbound: true}}},
		Routing: &config.Routing{
			BGP:   &config.BGP{ASN: 65000, AllowInbound: []string{"lan"}},
			OSPF:  &config.OSPF{AllowInbound: []string{"lan"}},
			OSPF6: &config.OSPF6{AllowInbound: []string{"lan"}},
		},
		HA: &config.HA{
			Conntrackd: &config.Conntrackd{Interface: "lan", AllowInbound: true},
			VRRP:       []*config.VRRPInstance{{ID: 1, Interface: "lan", VIPs: []string{"10.0.0.2/24"}, AllowInbound: true}},
		},
		DNS: &config.DNS{Server: &config.DNSServer{Enabled: true, Listen: []string{"iface(lan)"}, AllowFrom: []string{"10.0.0.0/24"}, AllowInbound: []string{"lan"}}},
		Nftables: &config.NftablesConfig{Chains: map[string]*config.NftChain{
			"input": {Policy: "accept", Rules: "tcp dport 443 accept", Managed: []config.ManagedRule{{Action: "accept", Comment: "my rule"}}},
		}},
	}
	for _, disabled := range []bool{false, true} {
		cfg.Nftables.DisableAutoRules = disabled
		out := renderNft(t, cfg)
		for _, service := range []string{"wireguard", "bgp", "ospf", "ospf6", "conntrackd", "vrrp", "dns"} {
			if present := strings.Contains(out, "routier: "+service+`"`); present == disabled {
				t.Errorf("disable_auto_rules=%v: unexpected automatic %s rule presence", disabled, service)
			}
		}

		for _, want := range []string{"policy accept;", "tcp dport 443 accept", `accept comment "my rule"`, "define lan_interfaces"} {
			if !strings.Contains(out, want) {
				t.Errorf("disable_auto_rules=%v: missing %q", disabled, want)
			}
		}
	}
}

func TestNftTypedTunnelDefinesOnceWithVRF(t *testing.T) {
	cfg := &config.Config{
		Hostname: "router",
		Interfaces: map[string]*config.Interface{
			"lan":        {Type: "dummy", Addresses: []string{"10.0.0.1/24"}},
			"gre-office": {Type: "tunnel", Mode: "gre", Local: "192.0.2.1", Remote: "192.0.2.2", Addresses: []string{"10.1.0.1/30"}, VRF: "blue"},
		},
		VRFs: map[string]*config.VRFConfig{"blue": {Table: 100}},
	}
	config.ResolveInterfaces(cfg)
	out := renderNft(t, cfg)
	if strings.Count(out, "define gre_office_interfaces = ") != 1 {
		t.Fatalf("tunnel must have exactly one interface define: %s", out)
	}

	for _, want := range []string{`define gre_office_interfaces = "gre-office"`, `define tunnels = "gre-office"`, `define vrf_blue_members = "gre-office"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q: %s", want, out)
		}
	}
}

func TestNftExporterAllowInbound(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		Interfaces: map[string]*config.Interface{
			"lan": {Device: "eth1", Addresses: []string{"10.0.0.1/24"}},
		},
		Monitoring: &config.MonitoringConfig{Exporter: &config.ExporterConfig{Enabled: true, Port: 9500, AllowInbound: []string{"lan"}}},
	}
	out := renderNft(t, cfg)
	if !strings.Contains(out, `iifname $lan_interfaces ip saddr $lan_network tcp dport 9500 accept comment "routier: exporter"`) {
		t.Fatalf("expected scoped exporter allow, got:\n%s", out)
	}

	cfg.Monitoring.Exporter.Enabled = false
	if out := renderNft(t, cfg); strings.Contains(out, "routier: exporter") {
		t.Fatalf("disabled exporter must not open the firewall, got:\n%s", out)
	}
}

func TestNftWebVRFListenerAllowsOnlyListedSources(t *testing.T) {
	cfg := &config.Config{
		Hostname: "rtr",
		VRFs:     map[string]*config.VRFConfig{"infra": {Table: 100}},
		Interfaces: map[string]*config.Interface{
			"wan":      {Device: "eth0", Addresses: []string{"203.0.113.2/24"}},
			"api-core": {Type: "dummy", Device: "api-core", VRF: "infra", Addresses: []string{"192.0.2.10/32", "2001:db8:23::2/128"}},
		},
		Web: &config.Web{VRFListeners: []config.WebVRFListener{
			{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"198.51.100.11/32", "198.51.100.12/32", "198.51.100.13/32"}},
			{VRF: "infra", Address: "2001:db8:23::2", Port: 8443, Allow: []string{"2001:db8:20::1/48"}},
		}},
	}
	out := renderNft(t, cfg)
	for _, want := range []string{
		`iifname "infra" ip saddr { 198.51.100.11/32, 198.51.100.12/32, 198.51.100.13/32 } ip daddr 192.0.2.10 tcp dport 8080 accept comment "routier: web in VRF infra"`,
		`iifname "infra" ip6 saddr 2001:db8:20::/48 ip6 daddr 2001:db8:23::2 tcp dport 8443 accept comment "routier: web in VRF infra"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	if got := strings.Count(out, "routier: web in VRF"); got != 2 {
		t.Errorf("expected exactly two web VRF rules, got %d", got)
	}

	cfg.Nftables = &config.NftablesConfig{DisableAutoRules: true}
	if out := renderNft(t, cfg); strings.Contains(out, "routier: web in VRF") {
		t.Errorf("disable_auto_rules should drop the web VRF rules, got:\n%s", out)
	}
}
