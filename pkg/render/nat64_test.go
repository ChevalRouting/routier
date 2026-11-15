package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestNAT64ArtifactsStayScoped(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "test",
		Interfaces: map[string]*config.Interface{"public": {Device: "vlan10"}, "wg-exit": {Device: "wg0"}},
		Routing: &config.Routing{RADVD: &config.RADVDConfig{Interfaces: map[string]*config.RADVDInterface{
			"public": {AdvSendAdvert: true}, "other": {AdvSendAdvert: true},
		}}},
		DNS: &config.DNS{Server: &config.DNSServer{Enabled: true}},
		Nftables: &config.NftablesConfig{NAT64: map[string]*config.NAT64Subnet{
			"test":     {Enabled: true, ID: 1, Interface: "public", Source: "2001:db8:1::/64", Egress: "wg-exit", Pool4: "192.0.2.64", DNS64: true},
			"disabled": {ID: 2, Interface: "other", DNS64: true, Source: "2001:db8:2::/64"},
		}},
	}
	outputs, err := All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	artifacts := map[string]string{}
	for _, output := range outputs {
		artifacts[output.Name] = output.Content
	}

	for artifact, expected := range map[string]string{
		"nftables/routier.nft": "ip saddr 192.0.2.64 oifname \"wg0\" masquerade",
		"radvd/radvd.conf":     "nat64prefix 64:ff9b::/96",
		NamedConfName:          "clients { 2001:db8:1::/64; }",
		"sysctl/routier.conf":  "net.ipv6.conf.all.forwarding = 1",
		NAT64Name:              "\"pool4\": \"192.0.2.64\"",
	} {
		if !strings.Contains(artifacts[artifact], expected) {
			t.Errorf("%s missing %q: %s", artifact, expected, artifacts[artifact])
		}
	}

	if strings.Count(artifacts["radvd/radvd.conf"], "nat64prefix") != 1 {
		t.Fatal("PREF64 leaked to another interface")
	}

	if strings.Contains(nat64DNS(cfg), "2001:db8:2::/64") {
		t.Fatal("DNS64 leaked to a disabled subnet")
	}

	guard := nat64Table(cfg)
	for _, expected := range []string{"ip saddr 192.0.2.64 iifname != \"rn641\" drop", "iifname \"rn641\" drop", "ip6 daddr 64:ff9b::/96 drop"} {
		if !strings.Contains(guard, expected) {
			t.Errorf("missing guard %s", expected)
		}
	}
}

func TestNAT64RenderAcceptsIncompleteDraft(t *testing.T) {
	cfg := &config.Config{
		Routing:  &config.Routing{RADVD: &config.RADVDConfig{Interfaces: map[string]*config.RADVDInterface{"public": {AdvSendAdvert: true}}}},
		Nftables: &config.NftablesConfig{NAT64: map[string]*config.NAT64Subnet{"draft": {Enabled: true, Interface: "public", DNS64: true}}},
	}
	if _, err := All(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestNAT64MultipleTranslationPrefixes(t *testing.T) {
	cfg := &config.Config{Nftables: &config.NftablesConfig{NAT64: map[string]*config.NAT64Subnet{
		"one": {Enabled: true, ID: 1, Interface: "public", Source: "2001:db8:1::/64", Prefix: "64:ff9b:1:1::/96", Pool4: "192.0.2.64", DNS64: true},
		"two": {Enabled: true, ID: 2, Interface: "public", Source: "2001:db8:2::/64", Prefix: "64:ff9b:1:2::/96", Pool4: "192.0.2.65", DNS64: true},
	}}}
	dns := nat64DNS(cfg)
	for _, expected := range []string{
		"dns64 64:ff9b:1:1::/96 { clients { 2001:db8:1::/64; }",
		"dns64 64:ff9b:1:2::/96 { clients { 2001:db8:2::/64; }",
	} {
		if !strings.Contains(dns, expected) {
			t.Errorf("missing per-prefix DNS64 configuration: %s", expected)
		}
	}

	if strings.Count(nat64PREF64(cfg, "public"), "nat64prefix") != 2 {
		t.Fatal("did not advertise both translation prefixes")
	}

	firewall := nat64Table(cfg)
	for _, prefix := range []string{"64:ff9b:1:1::/96", "64:ff9b:1:2::/96"} {
		if !strings.Contains(firewall, "ip6 daddr "+prefix+" drop") {
			t.Errorf("missing prefix guard for %s", prefix)
		}
	}
}
