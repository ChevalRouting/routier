package svc

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

const evpnDefaultRunning = `frr version 10.5
!
router bgp 64500
 !
 address-family l2vpn evpn
  advertise-all-vni
 exit-address-family
exit
!
router bgp 64500 vrf infra
 bgp router-id 192.0.2.1
 !
 address-family ipv6 unicast
  network 64:ff9b::/96
 exit-address-family
 !
 address-family l2vpn evpn
  default-originate ipv4
  default-originate ipv6
 exit-address-family
exit
!
router bgp 64500 vrf dmz
 !
 address-family l2vpn evpn
  default-originate ipv4
 exit-address-family
exit
!
`

func evpnDefaultConfig(vrfs ...string) *config.Config {
	return &config.Config{HA: &config.HA{VRRP: []*config.VRRPInstance{
		{ID: 4, Interface: "wan", VIPs: []string{"fe80:42::1/64"}, EVPNDefault: &config.VRRPEVPNDefault{VRFs: vrfs, Families: []string{"ipv6"}}},
	}}}
}

func TestEVPNDefaultHookFollowsState(t *testing.T) {
	calls := fakeVtysh(t, evpnDefaultRunning)
	cfg := evpnDefaultConfig("infra", "dmz")

	if err := RunVRRPHooks(cfg, map[string]string{"VI_wan_4": "BACKUP"}); err != nil {
		t.Fatal(err)
	}

	want := "vtysh -c | configure terminal | -c | router bgp 64500 vrf infra | -c | address-family l2vpn evpn | -c | no default-originate ipv6"
	if len(*calls) != 1 || (*calls)[0] != want {
		t.Fatalf("vtysh calls: %v\nwant: %s", *calls, want)
	}

	*calls = nil
	if err := RunVRRPHooks(cfg, map[string]string{"VI_wan_4": "MASTER"}); err != nil {
		t.Fatal(err)
	}

	want = "vtysh -c | configure terminal | -c | router bgp 64500 vrf dmz | -c | address-family l2vpn evpn | -c | default-originate ipv6"
	if len(*calls) != 1 || (*calls)[0] != want {
		t.Fatalf("vtysh calls: %v\nwant: %s", *calls, want)
	}
}

func TestEVPNDefaultHookVRFMissing(t *testing.T) {
	calls := fakeVtysh(t, evpnDefaultRunning)

	err := RunVRRPHooks(evpnDefaultConfig("services"), map[string]string{"VI_wan_4": "MASTER"})
	if err == nil || !strings.Contains(err.Error(), "not loaded in bgpd") {
		t.Fatalf("missing vrf must fail so the next sync retries: %v", err)
	}

	if len(*calls) != 0 {
		t.Fatalf("no vtysh configure expected: %v", *calls)
	}
}

func TestEVPNDefaultHookUnset(t *testing.T) {
	calls := fakeVtysh(t, evpnDefaultRunning)
	cfg := evpnDefaultConfig("infra")
	cfg.HA.VRRP[0].EVPNDefault = nil

	if err := RunVRRPHooks(cfg, map[string]string{"VI_wan_4": "BACKUP"}); err != nil || len(*calls) != 0 {
		t.Fatalf("instances without evpn_default must not touch bgpd: %v %v", err, *calls)
	}
}
