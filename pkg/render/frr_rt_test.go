package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestRenderFRRVRFOwnRouteTargetAuto(t *testing.T) {
	cfg := &config.Config{
		Hostname: "edge",
		VRFs: map[string]*config.VRFConfig{
			"infra": {Table: 2110, L3VNI: &config.VRFL3VNI{VNI: 20110, Transport: "evpn", VLAN: 3910}},
		},
		Routing: &config.Routing{
			BGP: &config.BGP{ASN: 64500, RouterID: "192.0.2.1"},
			VRFs: map[string]*config.VRFRouting{"infra": {BGP: &config.BGP{
				ASN:      64500,
				RouterID: "192.0.2.1",
				AddressFamilies: map[string]*config.BGPAddressFamily{"l2vpn-evpn": {
					RouteTargetImport: []string{"65000:20110", "64500:20110", "64501:20110"},
				}},
			}}},
		},
	}

	out, err := All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, o := range out {
		if o.Name != "frr/frr.conf" {
			continue
		}

		want := "  route-target import auto\n  route-target import 65000:20110\n  route-target import 64501:20110\n"
		if !strings.Contains(o.Content, want) {
			t.Fatalf("route-target imports not rewritten:\n%s", o.Content)
		}

		if strings.Contains(o.Content, "route-target import 64500:20110") {
			t.Fatalf("own auto route-target still rendered explicitly:\n%s", o.Content)
		}

		return
	}

	t.Fatal("frr.conf not rendered")
}

func TestVRFRouteTargetImportKeepsListWithoutOwnRT(t *testing.T) {
	cfg := &config.Config{VRFs: map[string]*config.VRFConfig{"v": {L3VNI: &config.VRFL3VNI{VNI: 10}}}}
	rts := []string{"65000:10", "64501:10"}

	got := vrfRouteTargetImport(cfg, "v", 64500, rts)
	if strings.Join(got, ",") != "65000:10,64501:10" {
		t.Fatalf("got %v", got)
	}

	if got := vrfRouteTargetImport(cfg, "v", 4200000000, []string{"4200000000:10"}); got[0] != "4200000000:10" {
		t.Fatalf("4-byte asn rewritten: %v", got)
	}
}
