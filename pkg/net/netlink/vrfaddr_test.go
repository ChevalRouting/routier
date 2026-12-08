//go:build linux

package netlink

import (
	"net"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func vrfAddressConfig(addresses ...string) *config.Config {
	return &config.Config{
		VRFs: map[string]*config.VRFConfig{"services": {Table: 100, Addresses: addresses}},
		Interfaces: map[string]*config.Interface{
			"uplink":      {Type: "dummy", Device: "uplink", VRF: "services"},
			"lo-services": {Type: "dummy", Device: "lo-services", VRF: "services", Addresses: []string{"198.51.100.6/32"}},
		},
	}
}

func reconcileVRFAddressLab(t *testing.T, cfg *config.Config) {
	t.Helper()
	for range 2 {
		if err := ReconcileLinks(cfg, false); err != nil {
			t.Fatal(err)
		}

		if err := reconcileAddrs(cfg, false); err != nil {
			t.Fatal(err)
		}
	}
}

func vrfDeviceAddresses(t *testing.T) map[string]int {
	t.Helper()
	link, err := vnl.LinkByName("services")
	if err != nil {
		t.Fatal(err)
	}

	addresses, err := vnl.AddrList(link, vnl.FAMILY_ALL)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int{}
	for _, address := range addresses {
		got[address.IPNet.String()] = address.Flags
	}

	return got
}

func vrfSource(t *testing.T, destination string) string {
	t.Helper()
	routes, err := vnl.RouteGetWithOptions(net.ParseIP(destination), &vnl.RouteGetOptions{VrfName: "services"})
	if err != nil || len(routes) == 0 {
		t.Fatalf("route get %s: %v", destination, err)
	}

	return routes[0].Src.String()
}

func TestVRFDeviceAddresses(t *testing.T) {
	enterTestNetns(t)
	reconcileVRFAddressLab(t, vrfAddressConfig())

	uplink, err := vnl.LinkByName("uplink")
	if err != nil {
		t.Fatal(err)
	}

	_, defaultRoute, _ := net.ParseCIDR("0.0.0.0/0")
	if err := vnl.RouteAdd(&vnl.Route{LinkIndex: uplink.Attrs().Index, Dst: defaultRoute, Table: 100, Scope: vnl.SCOPE_LINK}); err != nil {
		t.Fatal(err)
	}

	if got := vrfSource(t, "203.0.113.9"); got != "198.51.100.6" {
		t.Fatalf("source without vrf addresses %s", got)
	}

	cfg := vrfAddressConfig("192.0.2.5/32", "2001:db8::5/128")
	reconcileVRFAddressLab(t, cfg)

	got := vrfDeviceAddresses(t)
	if _, ok := got["192.0.2.5/32"]; !ok || got["2001:db8::5/128"]&unix.IFA_F_NODAD == 0 {
		t.Fatalf("vrf device addresses %v", got)
	}

	if got := vrfSource(t, "203.0.113.9"); got != "192.0.2.5" {
		t.Fatalf("source with vrf addresses %s", got)
	}

	link, _ := vnl.LinkByName("services")
	loopback, _ := vnl.ParseAddr("127.0.0.1/8")
	if err := vnl.AddrAdd(link, loopback); err != nil {
		t.Fatal(err)
	}

	cfg.VRFs["services"].Addresses = []string{"192.0.2.5/32"}
	reconcileVRFAddressLab(t, cfg)

	got = vrfDeviceAddresses(t)
	if _, ok := got["2001:db8::5/128"]; ok {
		t.Fatalf("removed address still on the vrf device: %v", got)
	}

	if _, ok := got["127.0.0.1/8"]; !ok {
		t.Fatalf("loopback address removed from the vrf device: %v", got)
	}

	reconcileVRFAddressLab(t, vrfAddressConfig())
	for address := range vrfDeviceAddresses(t) {
		ip, _, _ := net.ParseCIDR(address)
		if !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
			t.Fatalf("%s left on the vrf device after removing all addresses", address)
		}
	}
}
