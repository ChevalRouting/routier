package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestDNSVRFRendersMirroredZones(t *testing.T) {
	cfg := &config.Config{
		Hostname:   "edge",
		Interfaces: map[string]*config.Interface{"dns-red": {Type: "dummy", VRF: "red", Addresses: []string{"10.0.0.53/32"}}},
		VRFs:       map[string]*config.VRFConfig{"red": {Table: 1001}},
		DNS: &config.DNS{Server: &config.DNSServer{
			Enabled: true,
			Zones: []config.DNSZone{
				{Name: "primary.test", Nameservers: []string{"ns.primary.test."}, SOA: &config.DNSSOA{Email: "hostmaster.primary.test."}, Records: []config.DNSRecord{{Name: "host", Type: "A", Value: "10.0.0.42"}}},
				{Name: "secondary.test", Primaries: []string{"192.0.2.9"}},
			},
			VRFs: map[string]*config.DNSServer{"red": {Enabled: true, Listen: []string{"10.0.0.53"}, AllowFrom: []string{"10.0.0.0/8"}, MirrorZones: true, MirrorPrimaries: []string{"10.0.0.2"}, MirrorSource: "10.0.0.53"}},
		}},
	}

	outputs, err := All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]string{}
	for _, output := range outputs {
		found[output.Dest] = output.Content
	}

	conf := found[DNSVRFDirectory("red")+"/named.conf"]
	if !strings.Contains(conf, "\"primary.test\"") || !strings.Contains(conf, "\"secondary.test\"") || !strings.Contains(conf, "10.0.0.2") || strings.Contains(conf, "192.0.2.9") {
		t.Fatalf("vrf named.conf does not mirror the zones:\n%s", conf)
	}

	if _, ok := found[DNSVRFDirectory("red")+"/zones/primary.test.zone"]; !ok {
		t.Fatal("mirrored primary zone file not rendered")
	}
}
