package configtest

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/tests/testkit"
)

const dnsQuerySourceVRFBase = `version: v5.0.0
hostname: gw
interfaces:
  svc0:
    type: dummy
    vrf: services
    addresses: ["192.0.2.53/32", "2001:db8::53/128"]
vrfs:
  services:
    table: 100
dns:
  server:
    vrfs:
      services:
        enabled: true
        listen: [192.0.2.53, "2001:db8::53"]
        allow_from: [192.0.2.0/24]
        upstreams: [198.51.100.1]
`

func TestValidateDNSQuerySource(t *testing.T) {
	cases := map[string]dnsCase{
		"main sources":        {yaml: dnsServerBase + "    query_source: 10.255.0.53\n    query_source_v6: 2001:db8::53\n"},
		"main IPv6 in IPv4":   {yaml: dnsServerBase + "    query_source: 2001:db8::53\n", wantErr: "dns.server.query_source:"},
		"main IPv4 in IPv6":   {yaml: dnsServerBase + "    query_source_v6: 10.255.0.53\n", wantErr: "dns.server.query_source_v6:"},
		"main mapped IPv4":    {yaml: dnsServerBase + "    query_source: ::ffff:10.255.0.53\n", wantErr: "dns.server.query_source:"},
		"main invalid":        {yaml: dnsServerBase + "    query_source: invalid\n", wantErr: "dns.server.query_source:"},
		"main wildcard":       {yaml: dnsServerBase + "    query_source: '*'\n", wantErr: "dns.server.query_source:"},
		"vrf sources":         {yaml: dnsQuerySourceVRFBase + "        query_source: 192.0.2.53\n        query_source_v6: 2001:db8::53\n"},
		"vrf IPv6 in IPv4":    {yaml: dnsQuerySourceVRFBase + "        query_source: 2001:db8::53\n", wantErr: "dns.server.vrfs.services.query_source:"},
		"vrf IPv4 in IPv6":    {yaml: dnsQuerySourceVRFBase + "        query_source_v6: 192.0.2.53\n", wantErr: "dns.server.vrfs.services.query_source_v6:"},
		"vrf IPv6 link-local": {yaml: dnsQuerySourceVRFBase + "        query_source_v6: fe80::1%svc0\n", wantErr: "dns.server.vrfs.services.query_source_v6:"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) { validateDNSQuerySourceCase(t, tc) })
	}
}

func validateDNSQuerySourceCase(t *testing.T, tc dnsCase) {
	_, err := config.LoadAndValidate(testkit.WriteConfig(t, t.TempDir(), tc.yaml), false)
	if tc.wantErr == "" {
		if err != nil {
			t.Fatal(err)
		}

		return
	}

	if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
		t.Fatalf("wanted %q, got %v", tc.wantErr, err)
	}
}
