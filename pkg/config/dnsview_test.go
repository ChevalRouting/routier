package config

import (
	"net/netip"
	"strings"
	"testing"
)

func inheritConfig(views ...DNSView) *Config {
	return &Config{
		Hostname:   "edge",
		Interfaces: map[string]*Interface{"lan": {Type: "dummy", Addresses: []string{"192.168.0.1/24", "2001:db8:1::1/64"}}},
		DNS: &DNS{Server: &DNSServer{
			Enabled:   true,
			Listen:    []string{"iface(lan)"},
			AllowFrom: []string{"192.168.0.0/24", "10.0.0.0/8"},
			Upstreams: []string{"1.1.1.1"},
			Forward:   []DNSForward{{Domain: "box.test", Servers: []string{"192.168.0.254"}}},
			Zones: []DNSZone{
				{
					Name:        "example.net",
					Nameservers: []string{"ns1.example.net."},
					SOA:         &DNSSOA{Email: "hostmaster@example.net"},
					Secondaries: []string{"10.0.0.2"},
					Records: []DNSRecord{
						{Name: "ns1", Type: "A", Value: "10.0.0.1"},
						{Name: "ns1", Type: "AAAA", Value: "fd00:1::1"},
						{Name: "api", Type: "A", Value: "10.0.1.5"},
						{Name: "api", Type: "AAAA", Value: "fd00:1:23::5"},
						{Name: "www", Type: "AAAA", Value: "2001:db8:2::80"},
						{Name: "mix", Type: "AAAA", Value: "2001:db8:2::81"},
						{Name: "mix", Type: "AAAA", Value: "fd00:1:23::81"},
					},
				},
				{Name: "other.test", Nameservers: []string{"ns1.example.net."}, SOA: &DNSSOA{Email: "hostmaster@other.test"}, Records: []DNSRecord{{Name: "a", Type: "A", Value: "10.0.2.1"}}},
				{Name: "secondary.test", Primaries: []string{"10.0.0.9"}},
			},
			Views: views,
		}},
	}
}

func lanView() DNSView {
	return DNSView{
		Name:             "lan",
		MatchFrom:        []string{"192.168.0.0/24", "2001:db8:1::/64"},
		ExcludeAddresses: []string{"fc00::/7"},
		Overrides:        []DNSViewOverride{{Zone: "example.net", Records: []DNSRecord{{Name: "ns1", Type: "AAAA", Value: "2001:db8:1::1"}}}},
	}
}

func TestDNSViewRewrites(t *testing.T) {
	cfg := inheritConfig(lanView())
	server := cfg.DNS.Server

	var got []string
	for _, rewrite := range DNSViewRewrites(server.Views[0], server.Zones) {
		var records []string
		for _, record := range rewrite.Records {
			records = append(records, record.Type+" "+record.Value)
		}

		got = append(got, rewrite.Zone+" "+rewrite.Owner+": "+strings.Join(records, ","))
	}

	want := "example.net ns1.example.net: A 10.0.0.1,AAAA 2001:db8:1::1|example.net mix.example.net: AAAA 2001:db8:2::81"
	if strings.Join(got, "|") != want {
		t.Fatalf("rewrites = %v", got)
	}

	if len(server.Zones[0].Records) != 7 {
		t.Fatal("rewrites changed the top-level zone")
	}

	if errs := Validate(cfg, false); len(errs) != 0 {
		t.Fatalf("valid inheriting view rejected: %v", errs)
	}
}

func TestDNSViewAddressRewrites(t *testing.T) {
	view := lanView()
	view.RewriteAddresses = []DNSAddressRewrite{{Prefix: "fd00:1:23::/64", Addresses: []string{"2001:db8:9::38", "2001:db8:a::38"}}}
	cfg := inheritConfig(view)
	server := cfg.DNS.Server

	var got []string
	for _, rewrite := range DNSViewRewrites(server.Views[0], server.Zones) {
		var records []string
		for _, record := range rewrite.Records {
			records = append(records, record.Type+" "+record.Value)
		}

		got = append(got, rewrite.Owner+": "+strings.Join(records, ","))
	}

	want := "ns1.example.net: A 10.0.0.1,AAAA 2001:db8:1::1|mix.example.net: AAAA 2001:db8:2::81,AAAA 2001:db8:9::38,AAAA 2001:db8:a::38"
	if strings.Join(got, "|") != want {
		t.Fatalf("rewrites = %v", got)
	}

	rules := DNSViewAddressRules(server.Views[0])
	for address, wantRule := range map[string]string{"fd00:1:23::5": "fd00:1:23::/64", "fd00:1::1": "fc00::/7"} {
		if rule, ok := bestAddressRule(netip.MustParseAddr(address), rules); !ok || rule.Prefix.String() != wantRule {
			t.Errorf("%s matched %v, want %s", address, rule.Prefix, wantRule)
		}
	}

	if errs := Validate(cfg, false); len(errs) != 0 {
		t.Fatalf("valid rewriting view rejected: %v", errs)
	}
}

func TestDNSInheritedViewValidation(t *testing.T) {
	authoritative := lanView()
	authoritative.Recursion = new(bool)

	cases := map[string]DNSView{
		"is reserved":                                 {Name: "default", MatchFrom: []string{"192.168.0.0/24"}},
		"may only contain":                            {Name: "home lan", MatchFrom: []string{"192.168.0.0/24"}},
		"match_from must list":                        {Name: "lan", MatchFrom: []string{"any"}},
		"is not a top-level zone":                     {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Overrides: []DNSViewOverride{{Zone: "missing.test", Records: []DNSRecord{{Name: "a", Type: "A", Value: "10.0.0.1"}}}}},
		"is a secondary zone":                         {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Overrides: []DNSViewOverride{{Zone: "secondary.test", Records: []DNSRecord{{Name: "a", Type: "A", Value: "10.0.0.1"}}}}},
		"from exclude_addresses or rewrite_addresses": {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, ExcludeAddresses: []string{"10.0.0.0/8"}, Overrides: []DNSViewOverride{{Zone: "other.test", Records: []DNSRecord{{Name: "a", Type: "A", Value: "10.0.2.2"}}}}},
		"is already a top-level zone":                 {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Zones: []DNSZone{{Name: "other.test", Primaries: []string{"10.0.0.9"}}}},
		"enable recursion for this view":              authoritative,
		"alongside other records":                     {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Overrides: []DNSViewOverride{{Zone: "example.net", Records: []DNSRecord{{Name: "www", Type: "CNAME", Value: "api.example.net."}}}}},
		"must be one of":                              {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Overrides: []DNSViewOverride{{Zone: "example.net", Records: []DNSRecord{{Name: "www", Type: "BOGUS", Value: "x"}}}}},
		"is not a valid IP or CIDR":                   {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, ExcludeAddresses: []string{"nope"}},
		"at least one record":                         {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Overrides: []DNSViewOverride{{Zone: "example.net"}}},
		"is also an authoritative zone":               {Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, Forward: []DNSForward{{Domain: "other.test", Servers: []string{"10.0.0.9"}}}},
	}

	rewrite := func(prefix string, addresses ...string) DNSView {
		return DNSView{Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, ExcludeAddresses: []string{"fc00::/7"}, RewriteAddresses: []DNSAddressRewrite{{Prefix: prefix, Addresses: addresses}}}
	}

	cases["not in the same address family"] = rewrite("fd00:1:23::/64", "192.0.2.38")
	cases["which this view also rewrites"] = rewrite("fd00:1:23::/64", "fd00:9::38")
	cases["appears more than once"] = rewrite("fc00::/7", "2001:db8::38")
	cases["must not cover the whole address family"] = rewrite("::/0", "2001:db8::38")
	cases["at least one address is required"] = rewrite("fd00:1:23::/64")
	cases["is not a valid IP address"] = rewrite("fd00:1:23::/64", "lb1")

	for want, view := range cases {
		errs := strings.Join(errorStrings(Validate(inheritConfig(view), false)), "\n")
		if !strings.Contains(errs, want) {
			t.Errorf("%s: errors = %v", want, errs)
		}
	}
}

func TestDNSViewOverridesNeedTopLevelZones(t *testing.T) {
	cfg := inheritConfig(DNSView{Name: "lan", MatchFrom: []string{"192.168.0.0/24"}, ExcludeAddresses: []string{"fc00::/7"}, Zones: []DNSZone{{Name: "lan.test", Primaries: []string{"10.0.0.9"}}}})
	cfg.DNS.Server.Zones = nil
	cfg.DNS.Server.Forward = nil

	errs := strings.Join(errorStrings(Validate(cfg, false)), "\n")
	if !strings.Contains(errs, "declare the zones top-level") {
		t.Fatalf("errors = %v", errs)
	}
}

func TestDNSInheritedViewAllowsDDNS(t *testing.T) {
	cfg := inheritConfig(lanView())
	cfg.DHCP = &DHCP{DDNS: &DHCPDDNS{Enabled: true, Domain: "dhcp.example.net", Key: "c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0"}}

	for _, err := range Validate(cfg, false) {
		if strings.Contains(err.Error(), "views") {
			t.Fatalf("inheriting view rejected with dhcp.ddns: %v", err)
		}
	}
}
