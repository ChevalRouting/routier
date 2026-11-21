//go:build linux

package netlink

import (
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestL3VNISVIAcceptsLeakedReturns(t *testing.T) {
	blue, red := config.L3VNILinkName("blue"), config.L3VNILinkName("red")
	keyBlue, keyRed := "net.ipv4.conf."+blue+".rp_filter", "net.ipv4.conf."+red+".rp_filter"
	dir := fakeSysctls(t, []string{keyBlue, keyRed}, "2")
	cfg := &config.Config{
		VRFs: map[string]*config.VRFConfig{
			"blue":  {Table: 100, L3VNI: &config.VRFL3VNI{VNI: 5000, Transport: "fabric", VLAN: 3999}},
			"red":   {Table: 101, L3VNI: &config.VRFL3VNI{VNI: 5001, Transport: "fabric", VLAN: 3998}},
			"local": {Table: 102},
		},
		Sysctl: map[string]string{keyRed: "1"},
	}

	acceptLeakedReturns(cfg, dir, false)
	if sysctlValue(t, dir, keyBlue) != "0" {
		t.Fatal("an L3VNI SVI must accept returns routed through another VRF")
	}

	if sysctlValue(t, dir, keyRed) != "2" {
		t.Fatal("a value set in sysctl is kept")
	}
}
