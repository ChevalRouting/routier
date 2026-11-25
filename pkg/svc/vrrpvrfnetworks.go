package svc

import (
	"bufio"
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
)

type runningVRFNetworks struct {
	Router   string
	Networks []string
}

func parseRunningVRFNetworks(running []byte) map[string]*runningVRFNetworks {
	vrfs := map[string]*runningVRFNetworks{}
	var current *runningVRFNetworks

	scanner := bufio.NewScanner(bytes.NewReader(running))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		switch {
		case len(fields) == 5 && fields[0] == "router" && fields[1] == "bgp" && fields[3] == "vrf":
			current = &runningVRFNetworks{Router: line}
			vrfs[fields[4]] = current
		case current == nil || len(fields) == 0:
		case !strings.HasPrefix(line, " ") && line != "!":
			current = nil
		case len(fields) >= 2 && fields[0] == "network":
			current.Networks = append(current.Networks, fields[1])
		}
	}

	return vrfs
}

func vrfNetworkArgs(router string, networks []string, master bool) []string {
	args := []string{"vtysh", "-c", "configure terminal", "-c", router}
	for _, network := range networks {
		family := "ipv4"
		if strings.Contains(network, ":") {
			family = "ipv6"
		}

		line := "network " + network
		if !master {
			line = "no " + line
		}

		args = append(args, "-c", "address-family "+family+" unicast", "-c", line, "-c", "exit-address-family")
	}

	return args
}

func vrfNetworksHook(_ *config.Config, t VRRPTransition) error {
	want := t.Instance.VRFNetworks
	if want == nil {
		return nil
	}

	out, err := runCombined([]string{"vtysh", "-c", "show running-config bgpd"}, vtyshPrependTimeout)
	if err != nil {
		return fmt.Errorf("read bgpd running config: %w", err)
	}

	running := parseRunningVRFNetworks(out)
	for _, vrf := range want.VRFs {
		have, ok := running[vrf]
		if !ok {
			return fmt.Errorf("bgp vrf %s is not loaded in bgpd", vrf)
		}

		var stale []string
		for _, network := range want.Networks {
			if slices.Contains(have.Networks, network) != t.Master() {
				stale = append(stale, network)
			}
		}

		if len(stale) == 0 {
			continue
		}

		if err := runCmdOutput(vrfNetworkArgs(have.Router, stale, t.Master()), vtyshPrependTimeout); err != nil {
			return err
		}

		log.Info().Str("instance", t.Instance.KeepalivedName()).Str("state", t.State).Str("vrf", vrf).Strs("networks", stale).Bool("announce", t.Master()).Msg("vrrp: synced vrf networks")
	}

	return nil
}
