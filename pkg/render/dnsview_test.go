package render

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func inheritingDNSConfig() *config.Config {
	return &config.Config{
		Hostname:   "edge",
		Interfaces: map[string]*config.Interface{"lan": {Type: "dummy", Addresses: []string{"192.168.0.1/24"}}},
		DNS: &config.DNS{Server: &config.DNSServer{
			Enabled:   true,
			Listen:    []string{"iface(lan)"},
			AllowFrom: []string{"192.168.0.0/24", "10.0.0.0/8"},
			Upstreams: []string{"1.1.1.1"},
			Forward:   []config.DNSForward{{Domain: "box.test", Servers: []string{"192.168.0.254"}}},
			Zones: []config.DNSZone{
				{
					Name:         "example.net",
					Nameservers:  []string{"ns1.example.net."},
					SOA:          &config.DNSSOA{Email: "hostmaster@example.net"},
					Secondaries:  []string{"10.0.0.2"},
					NotifySource: "10.0.0.1",
					TransferKey:  &config.DNSTransferKey{Name: "xfer", Secret: "c2VjcmV0c2VjcmV0c2VjcmV0"},
					Records: []config.DNSRecord{
						{Name: "ns1", Type: "A", Value: "10.0.0.1"},
						{Name: "ns1", Type: "AAAA", Value: "fd00:1::1"},
						{Name: "api", Type: "AAAA", Value: "fd00:1:23::5"},
					},
				},
				{Name: "other.test", Nameservers: []string{"ns1.example.net."}, SOA: &config.DNSSOA{Email: "hostmaster@other.test"}, Records: []config.DNSRecord{{Name: "a", Type: "A", Value: "10.0.2.1"}}},
				{Name: "secondary.test", Primaries: []string{"10.0.0.9"}},
			},
			Views: []config.DNSView{{
				Name:             "lan",
				MatchFrom:        []string{"192.168.0.0/24"},
				ExcludeAddresses: []string{"fc00::/7"},
				Overrides:        []config.DNSViewOverride{{Zone: "example.net", Records: []config.DNSRecord{{Name: "ns1", Type: "AAAA", Value: "2001:db8:1::1"}}}},
			}},
		}},
	}
}

func renderedByDest(t *testing.T, cfg *config.Config) map[string]string {
	t.Helper()

	outputs, err := All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]string{}
	for _, output := range outputs {
		found[output.Dest] = output.Content
	}

	return found
}

func viewSection(t *testing.T, conf, name string) string {
	t.Helper()

	start := strings.Index(conf, "view \""+name+"\" {")
	if start < 0 {
		t.Fatalf("view %s missing:\n%s", name, conf)
	}

	end := strings.Index(conf[start:], "\n};")
	return conf[start : start+end]
}

func zoneSection(t *testing.T, view, zone string) string {
	t.Helper()

	start := strings.Index(view, "zone \""+zone+".\" IN {")
	if start < 0 {
		t.Fatalf("zone %s missing:\n%s", zone, view)
	}

	end := strings.Index(view[start:], "\n    };")
	return view[start : start+end]
}

func TestDNSInheritingViewNamedConf(t *testing.T) {
	conf := renderedByDest(t, inheritingDNSConfig())[NamedConfDest]

	if !strings.Contains(conf, "acl \"routier_view_lan\" {\n    192.168.0.0/24;\n};") {
		t.Fatalf("view acl missing:\n%s", conf)
	}

	if strings.Index(conf, "view \"default\"") > strings.Index(conf, "view \"lan\"") {
		t.Fatal("the default view must be declared before the views that share its zones")
	}

	def, lan := viewSection(t, conf, "default"), viewSection(t, conf, "lan")
	if !strings.Contains(def, "match-clients {\n        !routier_view_lan;\n        any;\n    };") {
		t.Fatalf("default view does not exclude the lan clients:\n%s", def)
	}

	if !strings.Contains(lan, "match-clients {\n        routier_view_lan;\n    };") {
		t.Fatalf("lan view match:\n%s", lan)
	}

	for _, view := range []string{def, lan} {
		if !strings.Contains(zoneSection(t, view, "box.test"), "192.168.0.254;") || !strings.Contains(view, "recursion yes;") {
			t.Fatalf("forward zone or recursion not rendered:\n%s", view)
		}
	}

	shared := zoneSection(t, def, "example.net")
	for _, want := range []string{"file \"/etc/bind/zones/example.net.zone\";", "notify-source 10.0.0.1;", "also-notify { 10.0.0.2 key \"xfer\"; };"} {
		if !strings.Contains(shared, want) {
			t.Fatalf("default example.net missing %q:\n%s", want, shared)
		}
	}

	if strings.Contains(def, "response-policy") {
		t.Fatalf("default view rewrites answers:\n%s", def)
	}

	if !strings.Contains(lan, "response-policy { zone \"routier.rpz\" policy given; } break-dnssec yes qname-wait-recurse no;") {
		t.Fatalf("lan view has no response policy:\n%s", lan)
	}

	policy := zoneSection(t, lan, "routier.rpz")
	if !strings.Contains(policy, "file \"/etc/bind/zones/views/lan/routier.rpz.zone\";") || !strings.Contains(policy, "notify no;") || !strings.Contains(policy, "allow-query { none; };") {
		t.Fatalf("lan policy zone:\n%s", policy)
	}

	for _, zone := range []string{"example.net", "other.test", "secondary.test"} {
		if got := zoneSection(t, lan, zone); !strings.Contains(got, "in-view \"default\";") || strings.Contains(got, "file") {
			t.Fatalf("lan %s is not shared with the default view:\n%s", zone, got)
		}
	}

	if !strings.Contains(zoneSection(t, def, "secondary.test"), "type secondary;") {
		t.Fatal("default view lost the secondary zone")
	}
}

func TestDNSInheritingViewPolicyZone(t *testing.T) {
	found := renderedByDest(t, inheritingDNSConfig())

	base, policy := found[NamedZoneDir+"/example.net.zone"], found[NamedZoneDir+"/views/lan/routier.rpz.zone"]
	if !strings.Contains(base, "fd00:1::1") || !strings.Contains(base, "fd00:1:23::5") {
		t.Fatalf("base zone changed:\n%s", base)
	}

	for _, want := range []string{"$ORIGIN routier.rpz.", "7.zz.fc00.rpz-ip IN CNAME *.", "$ORIGIN example.net.", "ns1.example.net.routier.rpz. 3600 IN A    10.0.0.1", "ns1.example.net.routier.rpz. 3600 IN AAAA 2001:db8:1::1"} {
		if !strings.Contains(policy, want) {
			t.Fatalf("policy zone missing %q:\n%s", want, policy)
		}
	}

	if strings.Contains(policy, "fd00:") || strings.Contains(policy, "api.example.net") {
		t.Fatalf("policy zone:\n%s", policy)
	}

	if files := DNSViewZoneFiles(inheritingDNSConfig()); len(files) != 1 || !files["views/lan/routier.rpz.zone"] {
		t.Fatalf("view zone files = %v", files)
	}
}

func TestDNSInheritingViewAddressRewrites(t *testing.T) {
	cfg := inheritingDNSConfig()
	view := &cfg.DNS.Server.Views[0]
	view.RewriteAddresses = []config.DNSAddressRewrite{
		{Prefix: "fd00:1:23::/64", Addresses: []string{"2001:db8:9::38", "2001:db8:a::38"}},
		{Prefix: "10.0.2.0/24", Addresses: []string{"192.0.2.38"}},
	}

	policy := renderedByDest(t, cfg)[NamedZoneDir+"/views/lan/routier.rpz.zone"]
	var lines []string
	for _, line := range strings.Split(policy, "\n") {
		lines = append(lines, strings.Join(strings.Fields(line), " "))
	}

	for _, want := range []string{
		"7.zz.fc00.rpz-ip IN CNAME *.",
		"64.zz.23.1.fd00.rpz-ip IN AAAA 2001:db8:9::38",
		"64.zz.23.1.fd00.rpz-ip IN AAAA 2001:db8:a::38",
		"24.0.2.0.10.rpz-ip IN A 192.0.2.38",
	} {
		if !slices.Contains(lines, want) {
			t.Fatalf("policy zone missing %q:\n%s", want, policy)
		}
	}

	if strings.Contains(policy, "api.example.net") {
		t.Fatalf("a fully rewritten name got a name trigger:\n%s", policy)
	}
}

func TestRPZIPOwner(t *testing.T) {
	cases := map[string]string{
		"fc00::/7":                 "7.zz.fc00.rpz-ip",
		"2001:db8::/32":            "32.zz.db8.2001.rpz-ip",
		"2001:db8:0:1::/64":        "64.zz.1.0.db8.2001.rpz-ip",
		"2001:db8::1/128":          "128.1.zz.db8.2001.rpz-ip",
		"10.65.0.0/16":             "16.0.0.65.10.rpz-ip",
		"2001:db8:100::/48":        "48.zz.100.db8.2001.rpz-ip",
		"2001:db8:1:0:1:0:0:1/128": "128.1.zz.1.0.1.db8.2001.rpz-ip",
	}

	for prefix, want := range cases {
		if got, _ := rpzIPOwner(netip.MustParsePrefix(prefix)); got != want {
			t.Errorf("%s: %q, want %q", prefix, got, want)
		}
	}
}

func TestDNSInheritingViewSharesDDNSZones(t *testing.T) {
	cfg := inheritingDNSConfig()
	cfg.DHCP = &config.DHCP{Enabled: true, DDNS: &config.DHCPDDNS{Enabled: true, Domain: "dhcp.example.net", Key: "c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0"}, Subnets4: []config.KeaSubnet{{Subnet: "10.9.0.0/24"}}}

	conf := renderedByDest(t, cfg)[NamedConfDest]
	def, lan := viewSection(t, conf, "default"), viewSection(t, conf, "lan")
	if !strings.Contains(zoneSection(t, def, "example.net"), "allow-update { key \""+DDNSKeyName+"\"; };") {
		t.Fatalf("default view example.net is not dynamic:\n%s", def)
	}

	if !strings.Contains(zoneSection(t, def, "0.9.10.in-addr.arpa"), "allow-update") || !strings.Contains(zoneSection(t, lan, "0.9.10.in-addr.arpa"), "in-view \"default\";") {
		t.Fatalf("undeclared ddns zone not shared:\n%s", conf)
	}

	if strings.Count(conf, "zone \"0.9.10.in-addr.arpa.\" IN {") != 2 {
		t.Fatalf("undeclared ddns zone rendered outside the views:\n%s", conf)
	}

	if DNSZoneView(cfg) != config.DNSDefaultView {
		t.Fatal("ddns freeze and thaw would not name the view")
	}
}

func TestDNSInheritingViewReloadTargets(t *testing.T) {
	cfg := inheritingDNSConfig()

	if view, origin := ZoneViewFromName(NamedZoneName + "views/lan/routier.rpz.zone"); view != "lan" || origin != "routier.rpz" {
		t.Fatalf("view %q origin %q", view, origin)
	}

	if got := NamedZoneView(cfg, NamedZoneName+"other.test.zone"); got != config.DNSDefaultView {
		t.Fatalf("top-level zone reloads in view %q", got)
	}

	cfg.DNS.Server.Views = nil
	if got := NamedZoneView(cfg, NamedZoneName+"other.test.zone"); got != "" {
		t.Fatalf("plain server reloads in view %q", got)
	}
}

func TestDNSVRFInheritingViewPaths(t *testing.T) {
	cfg := inheritingDNSConfig()
	cfg.VRFs = map[string]*config.VRFConfig{"red": {Table: 1001}}
	cfg.Interfaces["dns-red"] = &config.Interface{Type: "dummy", VRF: "red", Addresses: []string{"10.0.0.53/32"}}
	cfg.DNS.Server.VRFs = map[string]*config.DNSServer{"red": {
		Enabled: true, Listen: []string{"10.0.0.53"}, AllowFrom: []string{"10.0.0.0/8"}, Upstreams: []string{"1.1.1.1"},
		MirrorZones: true, MirrorPrimaries: []string{"10.0.0.2"},
		Views: []config.DNSView{{Name: "lan", MatchFrom: []string{"10.1.0.0/16"}, ExcludeAddresses: []string{"fc00::/7"}, Overrides: []config.DNSViewOverride{{Zone: "example.net", Records: []config.DNSRecord{{Name: "ns1", Type: "AAAA", Value: "2001:db8:1::1"}}}}}},
	}}

	found := renderedByDest(t, cfg)
	directory := DNSVRFDirectory("red")
	if _, ok := found[directory+"/zones/views/lan/routier.rpz.zone"]; !ok {
		t.Fatal("vrf policy zone not rendered under the vrf directory")
	}

	if !strings.Contains(found[directory+"/named.conf"], "file \""+directory+"/zones/views/lan/routier.rpz.zone\";") {
		t.Fatalf("vrf named.conf:\n%s", found[directory+"/named.conf"])
	}

	if errs := config.Validate(cfg, false); len(errs) != 0 {
		t.Fatalf("valid config rejected: %v", errs)
	}
}
