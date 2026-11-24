package config

import (
	"strings"
	"testing"
)

func mirrorConfig(instance *DNSServer) *Config {
	return &Config{
		Hostname:   "edge",
		Interfaces: map[string]*Interface{"dns-red": {Type: "dummy", VRF: "red", Addresses: []string{"10.0.0.53/32"}}},
		VRFs:       map[string]*VRFConfig{"red": {Table: 1001}},
		DNS: &DNS{Server: &DNSServer{
			Enabled:   true,
			Listen:    []string{"127.0.0.1"},
			AllowFrom: []string{"127.0.0.0/8"},
			Zones: []DNSZone{
				{Name: "primary.test", Nameservers: []string{"ns.example.net."}, SOA: &DNSSOA{Email: "hostmaster.primary.test."}, Secondaries: []string{"192.0.2.2"}, NotifySource: "192.0.2.1", Records: []DNSRecord{{Name: "host", Type: "A", Value: "10.0.0.42"}}},
				{Name: "secondary.test", Primaries: []string{"192.0.2.9"}, TransferSource: "192.0.2.1", TransferSourceV6: "2001:db8::1"},
			},
			VRFs: map[string]*DNSServer{"red": instance},
		}},
	}
}

func TestDNSVRFServerMirrorsMainZones(t *testing.T) {
	cfg := mirrorConfig(&DNSServer{Enabled: true, Listen: []string{"10.0.0.53"}, AllowFrom: []string{"10.0.0.0/8"}, MirrorZones: true, MirrorPrimaries: []string{"10.0.0.2"}, MirrorSecondaries: []string{"10.0.0.3"}, MirrorSource: "10.0.0.53"})

	zones := DNSVRFServer(cfg, "red").Zones
	if len(zones) != 2 {
		t.Fatalf("zones = %+v", zones)
	}

	primary, secondary := zones[0], zones[1]
	if strings.Join(primary.Secondaries, ",") != "10.0.0.3" || primary.NotifySource != "10.0.0.53" || len(primary.Records) != 1 {
		t.Fatalf("primary zone = %+v", primary)
	}

	if strings.Join(secondary.Primaries, ",") != "10.0.0.2" || secondary.TransferSource != "10.0.0.53" || secondary.TransferSourceV6 != "" {
		t.Fatalf("secondary zone = %+v", secondary)
	}

	if strings.Join(cfg.DNS.Server.Zones[0].Secondaries, ",") != "192.0.2.2" || cfg.DNS.Server.Zones[1].TransferSource != "192.0.2.1" {
		t.Fatal("mirroring changed the main resolver zones")
	}

	if errs := Validate(cfg, false); len(errs) != 0 {
		t.Fatalf("valid mirror rejected: %v", errs)
	}
}

func TestDNSVRFServerKeepsExplicitZones(t *testing.T) {
	cfg := mirrorConfig(&DNSServer{Enabled: true, MirrorZones: true, MirrorPrimaries: []string{"10.0.0.2"}, Zones: []DNSZone{{Name: "primary.test", Primaries: []string{"10.0.0.7"}}}})

	zones := DNSVRFServer(cfg, "red").Zones
	if len(zones) != 2 || zones[0].Name != "secondary.test" || strings.Join(zones[1].Primaries, ",") != "10.0.0.7" {
		t.Fatalf("zones = %+v", zones)
	}
}

func TestDNSMirrorValidation(t *testing.T) {
	cases := map[string]*DNSServer{
		"mirror_primaries is required": {Enabled: true, MirrorZones: true},
		"need mirror_zones":            {Enabled: true, MirrorSource: "10.0.0.53"},
		"is not an IP address":         {Enabled: true, MirrorZones: true, MirrorPrimaries: []string{"10.0.0.2"}, MirrorSource: "dns-red"},
	}

	for want, instance := range cases {
		errs := Validate(mirrorConfig(instance), false)
		if !strings.Contains(strings.Join(errorStrings(errs), "\n"), want) {
			t.Errorf("%s: errors = %v", want, errs)
		}
	}
}

func errorStrings(errs []error) []string {
	out := make([]string, 0, len(errs))
	for _, err := range errs {
		out = append(out, err.Error())
	}

	return out
}
