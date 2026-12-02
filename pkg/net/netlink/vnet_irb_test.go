//go:build linux

package netlink

import (
	"slices"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"github.com/vishvananda/netlink/nl"
	"golang.org/x/sys/unix"
)

const irbGatewayMAC = "02:00:00:0a:bc:01"

func irbConfig(local string, gateway []string) *config.Config {
	return &config.Config{
		Interfaces: map[string]*config.Interface{
			"fabric": {Type: "vxlan-bridge", Device: "fabric", MTU: 1450, VXLAN: &config.VXLAN{Local: local}},
			"core": {
				Type: "vnet", Device: "core", Select: "fabric", VRF: "infra", MTU: 1350,
				Bridge: &config.Bridge{Members: []string{"tenant"}, MemberDevices: []string{"tenant"}},
				VNet:   &config.VNet{VNI: 10100, VLAN: 100, Gateway: &config.VNetGateway{IPs: gateway, MAC: irbGatewayMAC}},
			},
		},
		VRFs: map[string]*config.VRFConfig{"infra": {Table: 100, L3VNI: &config.VRFL3VNI{VNI: 5000, Transport: "fabric", VLAN: 3999}}},
	}
}

func TestVNetIRBDesiredLinks(t *testing.T) {
	desired := buildDesiredLinks(irbConfig("192.0.2.10", []string{"10.20.0.1/24", "fd20::1/64"}))
	svi, bridge := desired["core"], desired[config.VNetLinkName("core", "l")]
	if svi.kind != kindVLAN || svi.parent != "fabric" || svi.vlanID != 100 || svi.vrf != "infra" || svi.mac != irbGatewayMAC || svi.mtu != 1350 {
		t.Fatalf("svi spec %+v", svi)
	}

	if bridge.kind != kindBridge || !slices.Equal(bridge.members, []string{config.VNetLinkName("core", "b"), "tenant"}) || !bridge.preserveUnmanaged {
		t.Fatalf("segment bridge spec %+v", bridge)
	}

	if _, ok := desired[config.VNetLinkName("core", "g")]; ok {
		t.Fatal("a routed gateway must not render the local macvlan")
	}

	if !slices.Contains(desired["fabric"].members, config.VNetLinkName("core", "a")) {
		t.Fatalf("transport members %v", desired["fabric"].members)
	}

	legacy := buildDesiredLinks(irbConfig("192.0.2.10", []string{"10.20.0.1", "fd20::1"}))
	if legacy["core"].kind != kindBridge || legacy[config.VNetLinkName("core", "g")].kind != kindMacvlan {
		t.Fatal("host gateway addresses must keep the bridge and its macvlan")
	}

	if _, ok := legacy[config.VNetLinkName("core", "l")]; ok {
		t.Fatal("host gateway addresses must not render a segment bridge")
	}
}

func TestVNetIRBLifecycle(t *testing.T) {
	enterTestNetns(t)
	if err := vnl.LinkAdd(&vnl.Veth{LinkAttrs: vnl.LinkAttrs{Name: "tenant"}, PeerName: "client"}); err != nil {
		t.Fatal(err)
	}

	legacy := irbConfig("192.0.2.10", []string{"10.20.0.1", "fd20::1"})
	applyIRBTestConfig(t, legacy)
	if link, err := vnl.LinkByName("core"); err != nil || link.Type() != "bridge" {
		t.Fatalf("legacy core: %v %v", link, err)
	}

	routed := irbConfig("192.0.2.10", []string{"10.20.0.1/24", "fd20::1/64"})
	applyIRBTestConfig(t, routed)
	applyIRBTestConfig(t, routed)
	assertIRBLinks(t)

	applyIRBTestConfig(t, legacy)
	if link, err := vnl.LinkByName("core"); err != nil || link.Type() != "bridge" {
		t.Fatalf("core after leaving irb: %v %v", link, err)
	}

	if _, err := vnl.LinkByName(config.VNetLinkName("core", "l")); err == nil {
		t.Fatal("leaving irb left the segment bridge")
	}

	if entry := gatewayFDBEntry(t); entry != nil {
		t.Fatalf("leaving irb left the gateway fdb entry %+v", entry)
	}
}

func applyIRBTestConfig(t *testing.T, cfg *config.Config) {
	t.Helper()
	if err := ReconcileLinks(cfg, false); err != nil {
		t.Fatal(err)
	}

	if err := reconcileAddrs(cfg, false); err != nil {
		t.Fatal(err)
	}
}

func assertIRBLinks(t *testing.T) {
	t.Helper()
	svi, err := vnl.LinkByName("core")
	if err != nil {
		t.Fatal(err)
	}

	fabric, err := vnl.LinkByName("fabric")
	if err != nil {
		t.Fatal(err)
	}

	vrf, err := vnl.LinkByName("infra")
	if err != nil {
		t.Fatal(err)
	}

	vlan, ok := svi.(*vnl.Vlan)
	if !ok || vlan.VlanId != 100 || svi.Attrs().ParentIndex != fabric.Attrs().Index || svi.Attrs().MasterIndex != vrf.Attrs().Index || svi.Attrs().HardwareAddr.String() != irbGatewayMAC {
		t.Fatalf("svi %s vlan %v parent %d master %d mac %s", svi.Type(), ok, svi.Attrs().ParentIndex, svi.Attrs().MasterIndex, svi.Attrs().HardwareAddr)
	}

	addresses, err := vnl.AddrList(svi, vnl.FAMILY_ALL)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int{}
	for _, address := range addresses {
		got[address.IPNet.String()] = address.Flags
	}

	if _, ok := got["10.20.0.1/24"]; !ok || got["fd20::1/64"]&unix.IFA_F_NODAD == 0 {
		t.Fatalf("svi addresses %v", got)
	}

	segment, err := vnl.LinkByName(config.VNetLinkName("core", "l"))
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"tenant", config.VNetLinkName("core", "b")} {
		member, err := vnl.LinkByName(name)
		if err != nil || member.Attrs().MasterIndex != segment.Attrs().Index {
			t.Fatalf("%s is not on the segment bridge: %v", name, err)
		}
	}

	if _, err := vnl.LinkByName(config.VNetLinkName("core", "g")); err == nil {
		t.Fatal("the legacy gateway macvlan remains")
	}

	if readSysctl(t, "net.ipv4.conf."+config.VNetLinkName("core", "l")+".arp_ignore") != "1" {
		t.Fatal("the segment bridge would answer ARP for the gateway with its own mac")
	}

	vlans, err := vnl.BridgeVlanList()
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(vlans[int32(fabric.Attrs().Index)], isVLAN2122) {
		t.Fatalf("transport bridge does not carry vlan 100 itself: %v", vlans[int32(fabric.Attrs().Index)])
	}

	if gatewayFDBEntry(t) == nil {
		t.Fatal("the gateway mac is not local on the transport bridge")
	}
}

func isVLAN2122(info *nl.BridgeVlanInfo) bool {
	return info.Vid == 100
}

func gatewayFDBEntry(t *testing.T) *vnl.Neigh {
	t.Helper()
	fabric, err := vnl.LinkByName("fabric")
	if err != nil {
		t.Fatal(err)
	}

	entries, err := vnl.NeighList(fabric.Attrs().Index, unix.AF_BRIDGE)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.HardwareAddr.String() == irbGatewayMAC && entry.Vlan == 100 && entry.State&vnl.NUD_PERMANENT != 0 {
			return &entry
		}
	}

	return nil
}
