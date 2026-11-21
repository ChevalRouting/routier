//go:build linux

package netlink

import (
	"github.com/ChevalRouting/routier/pkg/config"
)

func acceptLeakedReturns(cfg *config.Config, root string, dryRun bool) {
	for name, vrf := range cfg.VRFs {
		if vrf.L3VNI == nil {
			continue
		}

		svi := config.L3VNILinkName(name)
		ensureSysctl(cfg, root, "net.ipv4.conf."+svi+".rp_filter", "0", "accept traffic whose return route leaks to another VRF", dryRun)
	}
}
