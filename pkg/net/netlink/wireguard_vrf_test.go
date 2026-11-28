//go:build linux

package netlink

import (
	"os"
	"runtime"
	"strconv"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func TestWireguardLinkSpecKeepsVRF(t *testing.T) {
	cfg := &config.Config{
		VRFs: map[string]*config.VRFConfig{"services": {Table: 1010}},
		VPN: config.VPNConfig{Wireguard: map[string]*config.Wireguard{
			"wg-admin": {VRF: "services"},
			"wg0":        {},
		}},
	}

	desired := buildDesiredLinks(cfg)
	if spec := desired["wg-admin"]; spec.kind != kindWireguard || spec.vrf != "services" {
		t.Fatalf("wg-admin spec = %+v", spec)
	}

	if spec := desired["wg0"]; spec.vrf != "" {
		t.Fatalf("wg0 must stay out of vrfs: %+v", spec)
	}
}

type testNamespace struct {
	original *os.File
}

func enterTestNamespace(t *testing.T) testNamespace {
	t.Helper()
	runtime.LockOSThread()
	original, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		runtime.UnlockOSThread()
		t.Fatal(err)
	}

	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		_ = original.Close()
		runtime.UnlockOSThread()
		t.Skipf("network namespace requires CAP_SYS_ADMIN: %v", err)
	}

	return testNamespace{original: original}
}

func (ns testNamespace) restore(t *testing.T) {
	defer runtime.UnlockOSThread()
	defer func(action func() error) { _ = action() }(ns.original.Close)
	if err := unix.Setns(int(ns.original.Fd()), unix.CLONE_NEWNET); err != nil {
		t.Fatalf("restore network namespace: %v", err)
	}
}

func wireguardMaster(t *testing.T, name string) string {
	t.Helper()
	link, err := vnl.LinkByName(name)
	if err != nil {
		t.Fatal(err)
	}

	if link.Attrs().MasterIndex == 0 {
		return ""
	}

	master, err := vnl.LinkByIndex(link.Attrs().MasterIndex)
	if err != nil {
		t.Fatal(err)
	}

	return master.Attrs().Name
}

func TestReconcileKeepsWireguardInItsVRF(t *testing.T) {
	ns := enterTestNamespace(t)
	defer ns.restore(t)
	if err := vnl.LinkAdd(&vnl.Wireguard{LinkAttrs: vnl.LinkAttrs{Name: "wg-admin"}}); err != nil {
		t.Skipf("wireguard link: %v", err)
	}

	cfg := &config.Config{
		VRFs: map[string]*config.VRFConfig{"services": {Table: 1010}},
		VPN:  config.VPNConfig{Wireguard: map[string]*config.Wireguard{"wg-admin": {VRF: "services"}}},
	}
	noVPN := func() error { return nil }
	if err := ReconcileLinksWithVPN(cfg, false, noVPN); err != nil {
		t.Fatal(err)
	}

	if master := wireguardMaster(t, "wg-admin"); master != "services" {
		t.Fatalf("master = %q, want services", master)
	}

	cfg.VPN.Wireguard["wg-admin"].VRF = ""
	if err := ReconcileLinksWithVPN(cfg, false, noVPN); err != nil {
		t.Fatal(err)
	}

	if master := wireguardMaster(t, "wg-admin"); master != "" {
		t.Fatalf("a device without vrf is taken out of the vrf, master = %q", master)
	}
}
