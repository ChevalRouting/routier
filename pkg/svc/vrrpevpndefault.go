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

type runningEVPNDefault struct {
	Router   string
	Families []string
}

func parseRunningEVPNDefaults(running []byte) map[string]*runningEVPNDefault {
	defaults := map[string]*runningEVPNDefault{}
	var current *runningEVPNDefault
	evpn := false

	scanner := bufio.NewScanner(bytes.NewReader(running))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		switch {
		case len(fields) == 5 && fields[0] == "router" && fields[1] == "bgp" && fields[3] == "vrf":
			current = &runningEVPNDefault{Router: line}
			defaults[fields[4]] = current
			evpn = false
		case current == nil || len(fields) == 0:
		case !strings.HasPrefix(line, " ") && line != "!":
			current = nil
		case fields[0] == "address-family":
			evpn = line == " address-family l2vpn evpn"
		case fields[0] == "exit-address-family":
			evpn = false
		case evpn && len(fields) == 2 && fields[0] == "default-originate":
			current.Families = append(current.Families, fields[1])
		}
	}

	return defaults
}

func evpnDefaultArgs(router string, families []string, master bool) []string {
	args := []string{"vtysh", "-c", "configure terminal", "-c", router, "-c", "address-family l2vpn evpn"}
	for _, family := range families {
		line := "default-originate " + family
		if !master {
			line = "no " + line
		}

		args = append(args, "-c", line)
	}

	return args
}

func evpnDefaultHook(cfg *config.Config, t VRRPTransition) error {
	want := t.Instance.EVPNDefault
	if want == nil {
		return nil
	}

	out, err := runCombined([]string{"vtysh", "-c", "show running-config bgpd"}, vtyshPrependTimeout)
	if err != nil {
		return fmt.Errorf("read bgpd running config: %w", err)
	}

	running := parseRunningEVPNDefaults(out)
	for _, vrf := range want.VRFs {
		have, ok := running[vrf]
		if !ok {
			return fmt.Errorf("bgp vrf %s is not loaded in bgpd", vrf)
		}

		var stale []string
		for _, family := range want.FamiliesOrDefault() {
			if slices.Contains(have.Families, family) != t.Master() {
				stale = append(stale, family)
			}
		}

		if len(stale) == 0 {
			continue
		}

		if err := runCmdOutput(evpnDefaultArgs(have.Router, stale, t.Master()), vtyshPrependTimeout); err != nil {
			return err
		}

		log.Info().Str("instance", t.Instance.KeepalivedName()).Str("state", t.State).Str("vrf", vrf).Strs("families", stale).Bool("originate", t.Master()).Msg("vrrp: synced evpn default")
	}

	return nil
}
