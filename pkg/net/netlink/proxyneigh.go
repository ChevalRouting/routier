//go:build linux

package netlink

import (
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

type proxyNeighborSet map[string]net.IP

type proxyNeighborPlan struct {
	add    []net.IP
	remove []vnl.Neigh
}

func desiredProxyNeighbors(cfg *config.Config) map[string]proxyNeighborSet {
	out := map[string]proxyNeighborSet{}
	for _, iface := range cfg.Interfaces {
		if iface.Device == "" || len(iface.ProxyNeighbors) == 0 {
			continue
		}

		set := out[iface.Device]
		if set == nil {
			set = proxyNeighborSet{}
			out[iface.Device] = set
		}

		for _, addr := range iface.ProxyNeighbors {
			if ip := net.ParseIP(addr); ip != nil {
				set[ip.String()] = ip
			}
		}
	}

	return out
}

func (set proxyNeighborSet) hasIPv6() bool {
	for _, ip := range set {
		if ip.To4() == nil {
			return true
		}
	}

	return false
}

func planProxyNeighbors(want proxyNeighborSet, current []vnl.Neigh) proxyNeighborPlan {
	plan := proxyNeighborPlan{}
	present := map[string]bool{}
	for _, neigh := range current {
		key := neigh.IP.String()
		if _, ok := want[key]; ok && !present[key] {
			present[key] = true
			continue
		}

		plan.remove = append(plan.remove, neigh)
	}

	keys := make([]string, 0, len(want))
	for key := range want {
		if !present[key] {
			keys = append(keys, key)
		}
	}

	sort.Strings(keys)
	for _, key := range keys {
		plan.add = append(plan.add, want[key])
	}

	return plan
}

func proxyNeighborDevices(cfg *config.Config, links []vnl.Link) map[string]vnl.Link {
	declared := map[string]bool{}
	for _, iface := range cfg.Interfaces {
		if iface.Device != "" {
			declared[iface.Device] = true
		}
	}

	out := map[string]vnl.Link{}
	for _, l := range links {
		name := l.Attrs().Name
		if declared[name] || l.Attrs().Alias == managedAlias {
			out[name] = l
		}
	}

	return out
}

func listProxyNeighbors() (map[int][]vnl.Neigh, error) {
	out := map[int][]vnl.Neigh{}
	for _, family := range []int{vnl.FAMILY_V4, vnl.FAMILY_V6} {
		entries, err := vnl.NeighProxyList(0, family)
		if err != nil {
			return nil, err
		}

		for _, neigh := range entries {
			if neigh.Flags&vnl.NTF_PROXY == 0 || neigh.IP == nil {
				continue
			}

			out[neigh.LinkIndex] = append(out[neigh.LinkIndex], neigh)
		}
	}

	return out, nil
}

func reconcileProxyNeighbors(cfg *config.Config, dryRun bool) error {
	links, err := vnl.LinkList()
	if err != nil {
		return err
	}

	current, err := listProxyNeighbors()
	if err != nil {
		return err
	}

	desired := desiredProxyNeighbors(cfg)
	devices := proxyNeighborDevices(cfg, links)
	for name, link := range devices {
		applyProxyNeighborPlan(name, link.Attrs().Index, planProxyNeighbors(desired[name], current[link.Attrs().Index]), dryRun)
	}

	syncProxyNDP(cfg, sysctlRoot, desired, devices, dryRun)
	return nil
}

func applyProxyNeighborPlan(dev string, index int, plan proxyNeighborPlan, dryRun bool) {
	for i := range plan.remove {
		neigh := plan.remove[i]
		if dryRun {
			log.Info().Str("dev", dev).Str("addr", neigh.IP.String()).Msg("would remove proxy neighbor")
			continue
		}

		log.Info().Str("dev", dev).Str("addr", neigh.IP.String()).Msg("remove proxy neighbor")
		neigh.Flags = vnl.NTF_PROXY
		if err := neighDel(&neigh); err != nil {
			log.Warn().Err(err).Str("dev", dev).Str("addr", neigh.IP.String()).Msg("remove proxy neighbor")
		}
	}

	for _, ip := range plan.add {
		if dryRun {
			log.Info().Str("dev", dev).Str("addr", ip.String()).Msg("would add proxy neighbor")
			continue
		}

		log.Info().Str("dev", dev).Str("addr", ip.String()).Msg("add proxy neighbor")
		neigh := &vnl.Neigh{LinkIndex: index, IP: ip, Flags: vnl.NTF_PROXY, State: vnl.NUD_PERMANENT, Family: proxyFamily(ip)}
		if err := neighAdd(neigh); err != nil {
			log.Warn().Err(err).Str("dev", dev).Str("addr", ip.String()).Msg("add proxy neighbor")
		}
	}
}

func proxyFamily(ip net.IP) int {
	if ip.To4() != nil {
		return unix.AF_INET
	}

	return unix.AF_INET6
}

func proxyNDPKeys(dev string) []string {
	return []string{
		"net.ipv6.conf." + dev + ".proxy_ndp",
		"net.ipv6.conf." + strings.ReplaceAll(dev, ".", "/") + ".proxy_ndp",
		"net/ipv6/conf/" + dev + "/proxy_ndp",
	}
}

func proxyNDPOverridden(cfg *config.Config, dev string) bool {
	for _, key := range proxyNDPKeys(dev) {
		if _, set := cfg.Sysctl[key]; set {
			return true
		}
	}

	return false
}

func syncProxyNDP(cfg *config.Config, root string, desired map[string]proxyNeighborSet, devices map[string]vnl.Link, dryRun bool) {
	names := make([]string, 0, len(devices))
	for name := range devices {
		names = append(names, name)
	}

	sort.Strings(names)
	for _, dev := range names {
		if proxyNDPOverridden(cfg, dev) {
			continue
		}

		want := "0"
		if desired[dev].hasIPv6() {
			want = "1"
		}

		writeProxyNDP(root, dev, want, dryRun)
	}
}

func writeProxyNDP(root, dev, want string, dryRun bool) {
	path := filepath.Join(root, "net", "ipv6", "conf", dev, "proxy_ndp")
	current, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(current)) == want {
		return
	}

	if dryRun {
		log.Info().Str("dev", dev).Str("proxy_ndp", want).Msg("would set proxy_ndp")
		return
	}

	if err := os.WriteFile(path, []byte(want+"\n"), 0o644); err != nil {
		log.Warn().Err(err).Str("dev", dev).Msg("set proxy_ndp")
		return
	}

	log.Info().Str("dev", dev).Str("proxy_ndp", want).Msg("set proxy_ndp")
}
