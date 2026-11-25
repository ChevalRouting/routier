package svc

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

const vrfNetworksRunning = `frr version 10.5
!
router bgp 64500
 address-family ipv6 unicast
  network 64:ff9b::/96
 exit-address-family
exit
!
router bgp 64500 vrf infra
 address-family ipv6 unicast
  network 64:ff9b::/96
 exit-address-family
exit
!
router bgp 64500 vrf dmz
 address-family l2vpn evpn
  advertise ipv6 unicast
 exit-address-family
exit
!
`

func vrfNetworksConfig(vrfs ...string) *config.Config {
	return &config.Config{HA: &config.HA{VRRP: []*config.VRRPInstance{
		{ID: 3, Interface: "wan", VIPs: []string{"192.0.2.4"}, VRFNetworks: &config.VRRPVRFNetworks{VRFs: vrfs, Networks: []string{"64:ff9b::/96"}}},
	}}}
}

func TestVRFNetworksHookFollowsState(t *testing.T) {
	calls := fakeVtysh(t, vrfNetworksRunning)
	cases := map[string]string{
		"BACKUP": "vtysh -c | configure terminal | -c | router bgp 64500 vrf infra | -c | address-family ipv6 unicast | -c | no network 64:ff9b::/96 | -c | exit-address-family",
		"MASTER": "vtysh -c | configure terminal | -c | router bgp 64500 vrf dmz | -c | address-family ipv6 unicast | -c | network 64:ff9b::/96 | -c | exit-address-family",
	}
	for state, want := range cases {
		*calls = nil
		if err := RunVRRPHooks(vrfNetworksConfig("infra", "dmz"), map[string]string{"VI_wan_3": state}); err != nil {
			t.Fatal(err)
		}

		if len(*calls) != 1 || (*calls)[0] != want {
			t.Fatalf("%s vtysh calls: %v\nwant: %s", state, *calls, want)
		}
	}
}

func TestVRFNetworksHookVRFMissing(t *testing.T) {
	calls := fakeVtysh(t, vrfNetworksRunning)
	err := RunVRRPHooks(vrfNetworksConfig("services"), map[string]string{"VI_wan_3": "MASTER"})
	if err == nil || !strings.Contains(err.Error(), "not loaded in bgpd") || len(*calls) != 0 {
		t.Fatalf("missing vrf must fail so the next sync retries: %v %v", err, *calls)
	}
}
