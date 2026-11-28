package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func adminVPNConfig() *config.Config {
	return &config.Config{
		VRFs: map[string]*config.VRFConfig{"services": {Table: 1010}},
		VPN: config.VPNConfig{Wireguard: map[string]*config.Wireguard{"wg-admin": {
			PrivateKeyFile: "/etc/wireguard/wg-admin.key",
			ListenPort:     51821,
			VRF:            "services",
			Addresses:      []string{"203.0.113.242/32", "2001:db8:29::1/128"},
			PostUp:         []string{"logger wg-admin up"},
			Peers: []config.WGPeer{{
				Name:             "laptop",
				PublicKey:        "cGVlcg==",
				PresharedKeyFile: "/etc/wireguard/laptop.psk",
				AllowedIPs:       []string{"10.250.1.2/32"},
			}},
		}}},
	}
}

func TestWireguardVRFEnslavesBeforeHooks(t *testing.T) {
	out, err := renderWireguard(adminVPNConfig())
	if err != nil {
		t.Fatal(err)
	}

	if len(out) != 1 {
		t.Fatalf("outputs = %d", len(out))
	}

	conf := out[0].Content
	order := []string{
		"Table = off",
		"Address = 203.0.113.242/32",
		"PostUp = ip link set dev %i master services",
		"PostUp = ip address replace 203.0.113.242/32 dev %i",
		"PostUp = ip address replace 2001:db8:29::1/128 dev %i",
		"PostUp = wg set %i private-key /etc/wireguard/wg-admin.key",
		"PostUp = wg set %i peer cGVlcg== preshared-key /etc/wireguard/laptop.psk",
		"PostUp = logger wg-admin up",
	}
	last := -1
	for _, line := range order {
		index := strings.Index(conf, line+"\n")
		if index < 0 {
			t.Fatalf("missing %q in:\n%s", line, conf)
		}

		if index < last {
			t.Fatalf("%q is out of order in:\n%s", line, conf)
		}

		last = index
	}
}

func TestWireguardWithoutVRFHasNoMasterHook(t *testing.T) {
	cfg := adminVPNConfig()
	cfg.VPN.Wireguard["wg-admin"].VRF = ""
	out, err := renderWireguard(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(out[0].Content, "master") || strings.Contains(out[0].Content, "ip address replace") {
		t.Fatalf("unexpected vrf hooks:\n%s", out[0].Content)
	}
}

func TestWireguardVRFJoinsNftVRFMembers(t *testing.T) {
	for _, variable := range NftVars(adminVPNConfig()) {
		if variable.Name == "vrf_services_members" {
			if !strings.Contains(variable.Value, `"wg-admin"`) {
				t.Fatalf("members = %q", variable.Value)
			}

			return
		}
	}

	t.Fatal("vrf_services_members not defined")
}
