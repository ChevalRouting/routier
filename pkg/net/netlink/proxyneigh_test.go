//go:build linux

package netlink

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func proxyNeighborConfig() *config.Config {
	return &config.Config{Interfaces: map[string]*config.Interface{
		"services-site-a": {Type: "vnet", VRF: "services", Device: "services-site-a", ProxyNeighbors: []string{"2001:db8:250:1:0::2", "10.250.1.2"}},
		"legacy":          {Type: "vnet", Device: "legacy", ProxyNeighbors: []string{"10.250.2.2"}},
		"uplink":          {Device: "eth0"},
	}}
}

func TestDesiredProxyNeighborsUseDevices(t *testing.T) {
	desired := desiredProxyNeighbors(proxyNeighborConfig())
	if len(desired) != 2 {
		t.Fatalf("desired = %v", desired)
	}

	if _, ok := desired["services-site-a"]["2001:db8:250:1::2"]; !ok || !desired["services-site-a"].hasIPv6() {
		t.Fatalf("services-site-a = %v", desired["services-site-a"])
	}

	if desired["legacy"].hasIPv6() {
		t.Fatal("an IPv4 only list needs no proxy_ndp")
	}
}

func TestPlanProxyNeighbors(t *testing.T) {
	want := proxyNeighborSet{"10.250.1.2": net.ParseIP("10.250.1.2"), "2001:db8::2": net.ParseIP("2001:db8::2")}
	current := []vnl.Neigh{
		{LinkIndex: 4, IP: net.ParseIP("10.250.1.2"), Flags: vnl.NTF_PROXY},
		{LinkIndex: 4, IP: net.ParseIP("2001:db8::9"), Flags: vnl.NTF_PROXY},
	}

	plan := planProxyNeighbors(want, current)
	if len(plan.add) != 1 || plan.add[0].String() != "2001:db8::2" {
		t.Fatalf("add = %v", plan.add)
	}

	if len(plan.remove) != 1 || plan.remove[0].IP.String() != "2001:db8::9" {
		t.Fatalf("remove = %v", plan.remove)
	}

	if plan := planProxyNeighbors(nil, current); len(plan.remove) != 2 || len(plan.add) != 0 {
		t.Fatalf("undeclared entries must go: %+v", plan)
	}
}

func TestProxyNDPFollowsIPv6Entries(t *testing.T) {
	keys := []string{"net.ipv6.conf.services-site-a.proxy_ndp", "net.ipv6.conf.legacy.proxy_ndp", "net.ipv6.conf.eth0.proxy_ndp"}
	root := fakeSysctls(t, keys, "1")
	if err := os.WriteFile(filepath.Join(root, "net/ipv6/conf/services-site-a/proxy_ndp"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := proxyNeighborConfig()
	cfg.Sysctl = map[string]string{"net.ipv6.conf.eth0.proxy_ndp": "1"}
	devices := map[string]vnl.Link{}
	for _, name := range []string{"services-site-a", "legacy", "eth0"} {
		devices[name] = &vnl.Dummy{LinkAttrs: vnl.LinkAttrs{Name: name}}
	}

	syncProxyNDP(cfg, root, desiredProxyNeighbors(cfg), devices, false)
	if sysctlValue(t, root, keys[0]) != "1" {
		t.Fatal("an IPv6 proxy entry enables proxy_ndp")
	}

	if sysctlValue(t, root, keys[1]) != "0" {
		t.Fatal("proxy_ndp is reverted on an interface without IPv6 proxy entries")
	}

	if sysctlValue(t, root, keys[2]) != "1" {
		t.Fatal("a value set in sysctl is kept")
	}
}

func TestProxyNDPOverrideMatchesVLANDevices(t *testing.T) {
	cfg := &config.Config{Sysctl: map[string]string{"net.ipv6.conf.eth0/10.proxy_ndp": "1"}}
	if !proxyNDPOverridden(cfg, "eth0.10") {
		t.Fatal("the slash form of a dotted device name overrides proxy_ndp")
	}
}

func TestReconcileProxyNeighborsInNamespace(t *testing.T) {
	ns := enterTestNamespace(t)
	defer ns.restore(t)
	if err := vnl.LinkAdd(&vnl.Dummy{LinkAttrs: vnl.LinkAttrs{Name: "services-site-a"}}); err != nil {
		t.Fatal(err)
	}

	link, err := vnl.LinkByName("services-site-a")
	if err != nil {
		t.Fatal(err)
	}

	stale := &vnl.Neigh{LinkIndex: link.Attrs().Index, IP: net.ParseIP("2001:db8::99"), Flags: vnl.NTF_PROXY, State: vnl.NUD_PERMANENT, Family: unix.AF_INET6}
	if err := vnl.NeighAdd(stale); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Interfaces: map[string]*config.Interface{
		"services-site-a": {Type: "vnet", Device: "services-site-a", ProxyNeighbors: []string{"10.250.1.2", "2001:db8::2"}},
	}}
	if err := reconcileProxyNeighbors(cfg, false); err != nil {
		t.Fatal(err)
	}

	assertProxyNeighbors(t, link.Attrs().Index, "10.250.1.2", "2001:db8::2")
	cfg.Interfaces["services-site-a"].ProxyNeighbors = nil
	if err := reconcileProxyNeighbors(cfg, false); err != nil {
		t.Fatal(err)
	}

	assertProxyNeighbors(t, link.Attrs().Index)
}

func assertProxyNeighbors(t *testing.T, index int, want ...string) {
	t.Helper()
	current, err := listProxyNeighbors()
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, neigh := range current[index] {
		got[neigh.IP.String()] = true
	}

	if len(got) != len(want) {
		t.Fatalf("proxy neighbors = %v, want %v", got, want)
	}

	for _, addr := range want {
		if !got[addr] {
			t.Fatalf("proxy neighbors = %v, want %v", got, want)
		}
	}
}
