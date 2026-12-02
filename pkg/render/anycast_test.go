package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestAnycastGatewayTableKeepsTheGatewayLocal(t *testing.T) {
	cfg := &config.Config{Interfaces: map[string]*config.Interface{
		"fabric": {Type: "vxlan-bridge"},
		"campus": {Type: "vnet", Select: "fabric", VNet: &config.VNet{VNI: 10040, VLAN: 40, Gateway: &config.VNetGateway{IPs: []string{"10.50.0.1", "fd50::1"}}}},
		"office": {Type: "vnet", Select: "fabric", VNet: &config.VNet{VNI: 10030, VLAN: 30}},
	}}
	if got := renderAnycastGatewayTable(&config.Config{Interfaces: map[string]*config.Interface{"office": cfg.Interfaces["office"]}}); got != "" {
		t.Fatalf("a vnet without gateway rendered a table:\n%s", got)
	}

	got := renderAnycastGatewayTable(cfg)
	fabric := config.VNetLinkName("campus", "b")
	for _, want := range []string{
		"table bridge routier_anycast {",
		"type filter hook forward priority filter; policy accept;",
		"type filter hook output priority filter; policy accept;",
		`iifname "` + fabric + `" ether saddr 02:cb:00:27:38:01 drop`,
		`oifname "` + fabric + `" ether saddr 02:cb:00:27:38:01 drop`,
		`oifname "` + fabric + `" ether daddr 02:cb:00:27:38:01 drop`,
		`oifname "` + fabric + `" arp daddr ip 10.50.0.1 drop`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}

	if strings.Contains(got, config.VNetLinkName("office", "b")) {
		t.Fatalf("office has no gateway:\n%s", got)
	}
}

func TestAnycastGatewayTableKeepsTheRoutedGatewayOffTheFabric(t *testing.T) {
	legacy := &config.Config{Interfaces: map[string]*config.Interface{
		"fabric": {Type: "vxlan-bridge"},
		"campus": {Type: "vnet", Select: "fabric", VNet: &config.VNet{VNI: 10040, VLAN: 40, Gateway: &config.VNetGateway{IPs: []string{"10.50.0.1", "fd50::1"}}}},
	}}
	if got := renderAnycastGatewayTable(legacy); strings.Contains(got, "chain input") || strings.Contains(got, "meta protocol") {
		t.Fatalf("a host gateway changed its table:\n%s", got)
	}

	cfg := &config.Config{Interfaces: map[string]*config.Interface{
		"evpn": {Type: "vxlan-bridge"},
		"infra-site-a": {Type: "vnet", Select: "evpn", VRF: "infra", VNet: &config.VNet{VNI: 10100, VLAN: 100, Gateway: &config.VNetGateway{
			IPs: []string{"10.20.0.1/24", "10.21.0.1/24", "fd20::1/64"}, MAC: "02:00:00:0a:bc:01",
		}}},
	}}
	svd := config.VNetLinkName("evpn", "x")
	comment := ` drop comment "routier: infra-site-a gateway stays on this site"`
	want := "table bridge routier_anycast {\n" +
		"\tchain forward {\n\t\ttype filter hook forward priority filter; policy accept;\n" +
		"\t\tiifname \"" + svd + "\" ether saddr 02:00:00:0a:bc:01" + comment + "\n" +
		"\t\toifname \"" + svd + "\" ether saddr 02:00:00:0a:bc:01" + comment + "\n" +
		"\t\toifname \"" + svd + "\" ether daddr 02:00:00:0a:bc:01" + comment + "\n" +
		"\t\toifname \"" + svd + "\" meta protocol arp arp daddr ip { 10.20.0.1, 10.21.0.1 }" + comment + "\n" +
		"\t\tiifname \"" + svd + "\" meta protocol arp arp daddr ip { 10.20.0.1, 10.21.0.1 }" + comment + "\n" +
		"\t\toifname \"" + svd + "\" meta protocol ip6 icmpv6 type nd-neighbor-solicit icmpv6 taddr fd20::1" + comment + "\n" +
		"\t\tiifname \"" + svd + "\" meta protocol ip6 icmpv6 type nd-neighbor-solicit icmpv6 taddr fd20::1" + comment + "\n" +
		"\t}\n\tchain input {\n\t\ttype filter hook input priority filter; policy accept;\n" +
		"\t\tiifname \"" + svd + "\" ether saddr 02:00:00:0a:bc:01" + comment + "\n" +
		"\t\tiifname \"" + svd + "\" meta protocol arp arp daddr ip { 10.20.0.1, 10.21.0.1 }" + comment + "\n" +
		"\t\tiifname \"" + svd + "\" meta protocol ip6 icmpv6 type nd-neighbor-solicit icmpv6 taddr fd20::1" + comment + "\n" +
		"\t}\n\tchain output {\n\t\ttype filter hook output priority filter; policy accept;\n" +
		"\t\toifname \"" + svd + "\" ether saddr 02:00:00:0a:bc:01" + comment + "\n" +
		"\t}\n}\n"
	if got := renderAnycastGatewayTable(cfg); got != want {
		t.Fatalf("routed gateway table:\n%s\nwant:\n%s", got, want)
	}
}
