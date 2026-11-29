//go:build linux

package netlink

import (
	"os/exec"
	"sort"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
)

var ethtoolRun = runEthtool

type flowHashField struct {
	label  string
	letter byte
}

var flowHashFields = []flowHashField{
	{"L2DA", 'm'},
	{"VLAN tag", 'v'},
	{"L3 proto", 't'},
	{"IP SA", 's'},
	{"IP DA", 'd'},
	{"L4 bytes 0 & 1", 'f'},
	{"L4 bytes 2 & 3", 'n'},
}

func runEthtool(args ...string) ([]byte, error) {
	return exec.Command("ethtool", args...).CombinedOutput()
}

func applyEthtool(cfg *config.Config, dryRun bool) {
	for _, iface := range cfg.Interfaces {
		if iface.Device == "" || (len(iface.Offload) == 0 && len(iface.RxFlowHash) == 0) {
			continue
		}

		applyOffload(iface.Device, iface.Offload, dryRun)
		applyRxFlowHash(iface.Device, iface.RxFlowHash, dryRun)
	}
}

func applyOffload(dev string, want map[string]bool, dryRun bool) {
	if len(want) == 0 {
		return
	}

	out, err := ethtoolRun("-k", dev)
	if err != nil {
		log.Warn().Err(err).Str("link", dev).Msg("read offload features")
		return
	}

	current := parseFeatures(string(out))
	for _, feature := range sortedKeys(want) {
		state := onOff(want[feature])
		if have, ok := current[feature]; ok && have == want[feature] {
			continue
		}

		if dryRun {
			log.Info().Str("link", dev).Str("feature", feature).Str("state", state).Msg("would set offload")
			continue
		}

		if out, err := ethtoolRun("-K", dev, feature, state); err != nil {
			log.Warn().Err(err).Str("link", dev).Str("feature", feature).Str("output", strings.TrimSpace(string(out))).Msg("set offload")
		}
	}
}

func applyRxFlowHash(dev string, want map[string]string, dryRun bool) {
	for _, flow := range sortedKeys(want) {
		fields := normalizeFlowHash(want[flow])
		out, err := ethtoolRun("-n", dev, "rx-flow-hash", flow)
		if err == nil && parseFlowHash(string(out)) == fields {
			continue
		}

		if dryRun {
			log.Info().Str("link", dev).Str("flow", flow).Str("fields", fields).Msg("would set rx flow hash")
			continue
		}

		if out, err := ethtoolRun("-N", dev, "rx-flow-hash", flow, fields); err != nil {
			log.Warn().Err(err).Str("link", dev).Str("flow", flow).Str("output", strings.TrimSpace(string(out))).Msg("set rx flow hash")
		}
	}
}

func EthtoolPlan(cfg *config.Config) []string {
	var lines []string
	for _, name := range sortedKeys(cfg.Interfaces) {
		iface := cfg.Interfaces[name]
		if len(iface.Offload) == 0 && len(iface.RxFlowHash) == 0 {
			continue
		}

		dev := iface.Device
		if dev == "" {
			dev = name
		}

		lines = append(lines, offloadPlan(name, dev, iface.Offload)...)
		lines = append(lines, rxFlowHashPlan(name, dev, iface.RxFlowHash)...)
	}

	return lines
}

func offloadPlan(name, dev string, want map[string]bool) []string {
	if len(want) == 0 {
		return nil
	}

	var current map[string]bool
	if out, err := ethtoolRun("-k", dev); err == nil {
		current = parseFeatures(string(out))
	}

	var lines []string
	for _, feature := range sortedKeys(want) {
		have := "unknown"
		if state, ok := current[feature]; ok {
			have = onOff(state)
		}

		lines = append(lines, planLine(name, dev, "offload "+feature, onOff(want[feature]), have))
	}

	return lines
}

func rxFlowHashPlan(name, dev string, want map[string]string) []string {
	var lines []string
	for _, flow := range sortedKeys(want) {
		have := "unknown"
		if out, err := ethtoolRun("-n", dev, "rx-flow-hash", flow); err == nil {
			have = parseFlowHash(string(out))
		}

		lines = append(lines, planLine(name, dev, "rx-flow-hash "+flow, normalizeFlowHash(want[flow]), have))
	}

	return lines
}

func planLine(name, dev, setting, want, have string) string {
	status := "unchanged"
	switch {
	case have == "unknown":
		status = "current state unknown"
	case have != want:
		status = "will change from " + have
	}

	return name + " (" + dev + "): " + setting + " " + want + " [" + status + "]"
}

func onOff(on bool) string {
	if on {
		return "on"
	}

	return "off"
}

func parseFeatures(out string) map[string]bool {
	features := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		name, rest, ok := strings.Cut(strings.TrimSpace(line), ": ")
		if !ok || strings.Contains(name, " ") {
			continue
		}

		state, _, _ := strings.Cut(rest, " ")
		if state == "on" || state == "off" {
			features[name] = state == "on"
		}
	}

	return features
}

func parseFlowHash(out string) string {
	var fields []byte
	for _, f := range flowHashFields {
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), f.label) {
				fields = append(fields, f.letter)
				break
			}
		}
	}

	return string(fields)
}

func normalizeFlowHash(fields string) string {
	var out []byte
	for _, f := range flowHashFields {
		if strings.IndexByte(fields, f.letter) >= 0 {
			out = append(out, f.letter)
		}
	}

	return string(out)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	sort.Strings(keys)
	return keys
}
