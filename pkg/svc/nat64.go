package svc

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
)

var nat64StatePath = "/run/routier/nat64.json"

type nat64Runtime struct {
	Entry       config.NAT64Entry `json:"entry"`
	Ingress     string            `json:"ingress"`
	Egress      string            `json:"egress"`
	ReturnTable int               `json:"return_table,omitempty"`
}

type nat64Change struct {
	Previous []nat64Runtime
	Desired  []nat64Runtime
	Created  []nat64Runtime
	Retired  []nat64Runtime
}

func nat64Desired(cfg *config.Config) []nat64Runtime {
	var entries []nat64Runtime
	for _, entry := range cfg.NAT64Entries() {
		runtime := nat64Runtime{Entry: entry, Ingress: config.NAT64Device(cfg, entry.Ingress()), Egress: config.NAT64Device(cfg, entry.Egress)}
		if vrf := cfg.VRFs[entry.VRF]; vrf != nil && len(entry.RemoteSources) > 0 {
			runtime.ReturnTable = vrf.Table
		}

		entries = append(entries, runtime)
	}

	return entries
}

func readNAT64State() ([]nat64Runtime, error) {
	content, err := os.ReadFile(nat64StatePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var entries []nat64Runtime
	if err := json.Unmarshal(content, &entries); err != nil {
		return nil, fmt.Errorf("read NAT64 runtime state: %w", err)
	}

	return entries, nil
}

func nat64Contains(entries []nat64Runtime, entry nat64Runtime) bool {
	for _, candidate := range entries {
		left, right := candidate, entry
		left.Entry.Name, right.Entry.Name = "", ""
		left.Entry.DNS64, right.Entry.DNS64 = false, false
		left.Entry.Prefix = left.Entry.PrefixOrDefault()
		right.Entry.Prefix = right.Entry.PrefixOrDefault()
		left.Entry.Interface, right.Entry.Interface = left.Ingress, right.Ingress
		left.Entry.Egress, right.Entry.Egress = left.Egress, right.Egress
		left.Entry.EgressAddress, right.Entry.EgressAddress = "", ""
		if reflect.DeepEqual(left, right) {
			return true
		}
	}

	return false
}

func prepareNAT64(cfg *config.Config, dryRun bool) (*nat64Change, error) {
	if cfg == nil {
		return nil, nil
	}

	previous, err := readNAT64State()
	if err != nil {
		return nil, err
	}

	change := &nat64Change{Previous: previous, Desired: nat64Desired(cfg)}
	if len(change.Previous) == 0 && len(change.Desired) == 0 {
		return nil, nil
	}

	if dryRun {
		log.Info().Int("subnets", len(change.Desired)).Msg("would reconcile NAT64 namespaces")
		return nil, nil
	}

	if len(change.Desired) > 0 {
		for _, tool := range []string{"ip", "jool", "nft", "sysctl", "modprobe"} {
			if err := runCmdOutput([]string{"sh", "-c", "command -v " + tool + " >/dev/null"}, 0); err != nil {
				return nil, fmt.Errorf("NAT64 requires %s; install routier-nat64 for the running kernel: %w", tool, err)
			}
		}

		if err := runCmdOutput([]string{"modprobe", "jool"}, 0); err != nil {
			return nil, fmt.Errorf("load NAT64 kernel module (install routier-nat64 matching the running kernel): %w", err)
		}
	}

	if err := change.retireConflicts(); err != nil {
		return nil, errors.Join(err, change.rollback())
	}

	for _, entry := range change.Desired {
		if nat64Contains(previous, entry) {
			if err := runCmdOutput([]string{"ip", "netns", "exec", entry.Entry.Namespace(), "jool", "-i", "routier", "global", "display"}, 0); err != nil {
				return nil, errors.Join(fmt.Errorf("existing NAT64 instance %s is unavailable: %w", entry.Entry.Name, err), change.rollback())
			}

			for _, command := range nat64Restore(entry) {
				if err := runCmdOutput(command, 0); err != nil {
					return nil, errors.Join(fmt.Errorf("restore NAT64 instance %s routes: %w", entry.Entry.Name, err), change.rollback())
				}
			}

			continue
		}

		if err := createNAT64(entry); err != nil {
			return nil, errors.Join(err, change.rollback())
		}

		change.Created = append(change.Created, entry)
	}

	return change, nil
}

func (change *nat64Change) rollback() error {
	if change == nil {
		return nil
	}

	var failures []error
	for _, entry := range change.Created {
		failures = append(failures, removeNAT64(entry))
	}

	for _, entry := range change.Retired {
		if err := removeNAT64(entry); err != nil {
			failures = append(failures, err)
			continue
		}

		failures = append(failures, createNAT64(entry))
	}

	return errors.Join(failures...)
}

func (change *nat64Change) retireConflicts() error {
	for _, old := range change.Previous {
		if nat64Contains(change.Desired, old) {
			continue
		}

		for _, desired := range change.Desired {
			if old.Entry.ID == desired.Entry.ID || old.Entry.Pool4 == desired.Entry.Pool4 {
				change.Retired = append(change.Retired, old)
				if err := removeNAT64(old); err != nil {
					return fmt.Errorf("retire NAT64 %s: %w", old.Entry.Name, err)
				}

				break
			}
		}
	}

	return nil
}

func (change *nat64Change) finish() error {
	if change == nil {
		return nil
	}

	for _, old := range change.Previous {
		if !nat64Contains(change.Desired, old) && !nat64Contains(change.Retired, old) {
			change.Retired = append(change.Retired, old)
			if err := removeNAT64(old); err != nil {
				return err
			}
		}
	}

	content, err := json.MarshalIndent(change.Desired, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(nat64StatePath), 0750); err != nil {
		return err
	}

	temporary := nat64StatePath + ".new"
	if err := os.WriteFile(temporary, content, 0600); err != nil {
		return err
	}

	return os.Rename(temporary, nat64StatePath)
}

func createNAT64(runtime nat64Runtime) error {
	entry := runtime.Entry
	if err := checkNAT64Ownership(entry); err != nil {
		return err
	}

	namespace, device := entry.Namespace(), entry.Device()
	if err := runCmdOutput([]string{"ip", "netns", "add", namespace}, 0); err != nil {
		return fmt.Errorf("create NAT64 namespace %s: %w", namespace, err)
	}

	commands := nat64CreateCommands(runtime)
	for _, command := range commands {
		if err := runCmdOutput(command, 0); err != nil {
			return errors.Join(fmt.Errorf("configure NAT64 %s (%s): %w", entry.Name, strings.Join(command, " "), err), removeNAT64(runtime))
		}
	}

	log.Info().Str("subnet", entry.Name).Str("device", device).Msg("created NAT64 instance")
	return nil
}

func nat64CreateCommands(runtime nat64Runtime) [][]string {
	entry := runtime.Entry
	ns, device := entry.Namespace(), entry.Device()
	commands := [][]string{
		{"ip", "link", "add", device, "type", "veth", "peer", "name", "uplink", "netns", ns},
		{"ip", "addr", "add", entry.Transit(true) + "/30", "dev", device},
		{"ip", "-6", "addr", "add", "fe80::1/64", "dev", device, "nodad"},
		{"ip", "link", "set", device, "up"},
		{"ip", "-n", ns, "link", "set", "lo", "up"},
		{"ip", "-n", ns, "addr", "add", entry.Transit(false) + "/30", "dev", "uplink"},
		{"ip", "-n", ns, "-6", "addr", "add", "fe80::2/64", "dev", "uplink", "nodad"},
		{"ip", "-n", ns, "link", "set", "uplink", "up"},
		{"ip", "-n", ns, "addr", "add", entry.Pool4 + "/32", "dev", "lo"},
		{"ip", "-n", ns, "route", "add", "default", "via", entry.Transit(true), "dev", "uplink"},
		{"ip", "-n", ns, "-6", "route", "add", "default", "via", "fe80::1", "dev", "uplink"},
		{"ip", "netns", "exec", ns, "sysctl", "-w", "net.ipv4.ip_forward=1", "net.ipv6.conf.all.forwarding=1", "net.ipv4.conf.all.arp_announce=2", "net.ipv4.conf.uplink.arp_announce=2"},
		{"ip", "netns", "exec", ns, "jool", "instance", "add", "routier", "--netfilter", "--pool6", entry.PrefixOrDefault()},
	}
	for _, protocol := range []string{"--tcp", "--udp", "--icmp"} {
		commands = append(commands, []string{"ip", "netns", "exec", ns, "jool", "-i", "routier", "pool4", "add", protocol, entry.Pool4, "61001-65535"})
	}

	commands = append(commands,
		[]string{"ip", "route", "add", entry.Pool4 + "/32", "via", entry.Transit(false), "dev", device, "proto", "103"},
	)
	commands = append(commands, nat64IngressAdd(runtime)...)
	commands = append(commands, nat64EgressRoute(runtime, "add"),
		[]string{"ip", "rule", "add", "priority", entry.Priority(), "from", entry.Pool4 + "/32", "iif", device, "lookup", entry.Table()},
	)
	return commands
}

func nat64EgressRoute(runtime nat64Runtime, verb string) []string {
	route := []string{"ip", "route", verb, "table", runtime.Entry.Table(), "default"}
	if runtime.Entry.Gateway != "" {
		route = append(route, "via", runtime.Entry.Gateway, "onlink")
	}

	return append(route, "dev", runtime.Egress)
}

func nat64Restore(runtime nat64Runtime) [][]string {
	commands := [][]string{
		{"ip", "netns", "exec", runtime.Entry.Namespace(), "sysctl", "-w", "net.ipv4.conf.all.arp_announce=2", "net.ipv4.conf.uplink.arp_announce=2"},
		nat64EgressRoute(runtime, "replace"),
	}
	if runtime.Entry.VRF != "" {
		route := nat64IngressAdd(runtime)[0]
		route[3] = "replace"
		commands = append(commands, route)
	}

	return commands
}

func nat64IngressAdd(runtime nat64Runtime) [][]string {
	entry := runtime.Entry
	if entry.VRF != "" {
		commands := [][]string{{"ip", "-6", "route", "add", "vrf", runtime.Ingress, entry.PrefixOrDefault(), "via", "fe80::2", "dev", entry.Device(), "proto", "103"}}
		return append(commands, nat64ReturnRules(runtime, "add")...)
	}

	return [][]string{
		{"ip", "-6", "route", "add", "table", entry.Table(), entry.PrefixOrDefault(), "via", "fe80::2", "dev", entry.Device()},
		{"ip", "-6", "rule", "add", "priority", entry.Priority(), "from", entry.Source, "to", entry.PrefixOrDefault(), "iif", runtime.Ingress, "lookup", entry.Table()},
	}
}

func nat64ReturnRules(runtime nat64Runtime, verb string) [][]string {
	entry := runtime.Entry
	var rules [][]string
	if runtime.ReturnTable == 0 {
		return rules
	}

	for _, source := range entry.RemoteSources {
		rules = append(rules, []string{"ip", "-6", "rule", verb, "priority", entry.Priority(), "iif", entry.Device(), "to", source, "lookup", fmt.Sprint(runtime.ReturnTable)})
	}

	return rules
}

func nat64IngressDel(runtime nat64Runtime) []string {
	entry := runtime.Entry
	if entry.VRF != "" {
		return []string{"ip", "-6", "route", "del", "vrf", runtime.Ingress, entry.PrefixOrDefault(), "via", "fe80::2", "dev", entry.Device(), "proto", "103"}
	}

	return []string{"ip", "-6", "rule", "del", "priority", entry.Priority(), "from", entry.Source, "to", entry.PrefixOrDefault(), "iif", runtime.Ingress, "lookup", entry.Table()}
}

func removeNAT64(runtime nat64Runtime) error {
	entry := runtime.Entry
	commands := [][]string{nat64IngressDel(runtime)}
	commands = append(commands, nat64ReturnRules(runtime, "del")...)
	commands = append(commands, [][]string{
		{"ip", "rule", "del", "priority", entry.Priority(), "from", entry.Pool4 + "/32", "iif", entry.Device(), "lookup", entry.Table()},
		{"ip", "-6", "route", "flush", "table", entry.Table()},
		{"ip", "route", "flush", "table", entry.Table()},
		{"ip", "route", "del", entry.Pool4 + "/32", "via", entry.Transit(false), "dev", entry.Device(), "proto", "103"},
		{"ip", "link", "del", entry.Device()},
		{"ip", "netns", "del", entry.Namespace()},
	}...)
	var failures []error
	for _, command := range commands {
		output, err := runCombined(command, 0)
		if err != nil && !nat64AlreadyAbsent(string(output)) {
			failures = append(failures, fmt.Errorf("%s: %w: %s", strings.Join(command, " "), err, output))
		}
	}

	return errors.Join(failures...)
}

func nat64AlreadyAbsent(output string) bool {
	for _, message := range []string{"No such file or directory", "Cannot find device", "does not exist", "FIB table does not exist", "No such process"} {
		if strings.Contains(output, message) {
			return true
		}
	}

	return false
}

type nat64Rule struct {
	Priority int `json:"priority"`
	Table    any `json:"table"`
}

func checkNAT64Ownership(entry config.NAT64Entry) error {
	output, err := runCombined([]string{"ip", "-j", "link", "show", "dev", entry.Device()}, 0)
	if err != nil && !nat64AlreadyAbsent(string(output)) {
		return fmt.Errorf("inspect NAT64 device: %w: %s", err, output)
	}

	if err == nil && strings.TrimSpace(string(output)) != "" && strings.TrimSpace(string(output)) != "[]" {
		return fmt.Errorf("NAT64 device %s is already in use", entry.Device())
	}

	output, err = runCombined([]string{"ip", "-j", "-4", "route", "show", "exact", entry.Pool4 + "/32"}, 0)
	if err != nil {
		return fmt.Errorf("inspect NAT64 IPv4 return route: %w", err)
	}

	if strings.TrimSpace(string(output)) != "" && strings.TrimSpace(string(output)) != "[]" {
		return fmt.Errorf("NAT64 %s: translation address %s already has an IPv4 host route; choose an unused address or remove the conflicting route through its owner", entry.Name, entry.Pool4)
	}

	for _, family := range []string{"-4", "-6"} {
		output, err := runCombined([]string{"ip", "-j", family, "route", "show", "table", entry.Table()}, 0)
		if err != nil && !nat64AlreadyAbsent(string(output)) {
			return fmt.Errorf("inspect NAT64 routing table %s: %w: %s", entry.Table(), err, output)
		}

		if err == nil && strings.TrimSpace(string(output)) != "" && strings.TrimSpace(string(output)) != "[]" {
			return fmt.Errorf("NAT64 routing table %s is already in use", entry.Table())
		}

		output, err = runCombined([]string{"ip", "-j", family, "rule", "show"}, 0)
		if err != nil {
			return err
		}

		if len(output) == 0 {
			continue
		}

		var rules []nat64Rule
		if err := json.Unmarshal(output, &rules); err != nil {
			return err
		}

		for _, rule := range rules {
			if rule.Priority == 20000+entry.ID || fmt.Sprint(rule.Table) == entry.Table() {
				return fmt.Errorf("NAT64 routing table or priority for id %d is already in use", entry.ID)
			}
		}
	}

	return nil
}

func (change *nat64Change) rollbackUnlessCompleted(completed *bool) {
	if *completed {
		return
	}

	if err := change.rollback(); err != nil {
		log.Error().Err(err).Msg("roll back NAT64 instances")
	}
}
