package notify

import "testing"

func TestParseBGPSummaryAcrossVRFs(t *testing.T) {
	raw := []byte(`{
		"default": {"ipv4Unicast": {"peers": {"192.0.2.1": {"state": "Established", "desc": "transit", "pfxRcd": 10}}},
		            "ipv6Unicast": {"peers": {"192.0.2.1": {"state": "Established"}}}},
		"blue": {"l2VpnEvpn": {"peers": {"eth3": {"state": "Active", "hostname": "leaf2"}}}, "vrfId": 7}
	}`)

	peers, err := ParseBGPSummary(raw)
	if err != nil {
		t.Fatal(err)
	}

	if len(peers) != 2 {
		t.Fatalf("want two peers, got %+v", peers)
	}

	for _, p := range peers {
		switch p.VRF {
		case "default":
			if p.Name != "transit" || p.State != "Established" || p.Prefixes != 10 {
				t.Fatalf("default peer %+v", p)
			}
		case "blue":
			if p.Name != "leaf2" || p.State != "Active" || p.key() != "bgp:blue:eth3" {
				t.Fatalf("blue peer %+v", p)
			}
		}
	}
}
