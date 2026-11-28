package render

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
)

func webVRFListenerRules(cfg *config.Config) []string {
	if cfg.Web == nil {
		return nil
	}

	rules := []string{}
	for _, listener := range cfg.Web.VRFListeners {
		address, err := netip.ParseAddr(listener.Address)
		if err != nil {
			continue
		}

		family := "ip"
		if address.Is6() {
			family = "ip6"
		}

		sources := webVRFSources(listener.Allow)
		if len(sources) == 0 {
			continue
		}

		set := sources[0]
		if len(sources) > 1 {
			set = "{ " + strings.Join(sources, ", ") + " }"
		}

		rules = append(rules, fmt.Sprintf("iifname %q %s saddr %s %s daddr %s tcp dport %d accept comment %q", listener.VRF, family, set, family, address, listener.Port, "routier: web in VRF "+listener.VRF))
	}

	return rules
}

func webVRFSources(allow []string) []string {
	sources := []string{}
	for _, source := range allow {
		prefix, err := netip.ParsePrefix(source)
		if err == nil {
			sources = append(sources, prefix.Masked().String())
		}
	}

	return sources
}
