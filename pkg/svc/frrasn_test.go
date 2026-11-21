package svc

import "testing"

func TestDefaultBGPASN(t *testing.T) {
	cases := map[string]string{
		"router bgp 64503 vrf infra\n bgp router-id 1.1.1.1\nexit\nrouter bgp 64500\n": "64500",
		"frr version 10.5\n!\nrouter bgp 65100\n neighbor 10.0.0.1 remote-as 65100\n":    "65100",
		"router ospf\n":                 "",
		"router bgp 65100 vrf public\n": "",
	}

	for conf, want := range cases {
		if got := defaultBGPASN(conf); got != want {
			t.Errorf("defaultBGPASN(%q) = %q, want %q", conf, got, want)
		}
	}
}
