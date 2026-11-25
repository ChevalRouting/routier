package svc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

type nat64TestRunner struct {
	commands []string
	fail     string
}

func (r *nat64TestRunner) run(_ context.Context, name string, args ...string) ([]byte, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	r.commands = append(r.commands, command)
	if r.fail != "" && strings.Contains(command, r.fail) {
		return []byte("test failure"), errors.New("test failure")
	}

	return nil, nil
}

func nat64RuntimeConfig() *config.Config {
	return &config.Config{Nftables: &config.NftablesConfig{NAT64: map[string]*config.NAT64Subnet{
		"test": {Enabled: true, ID: 1, Interface: "public", Source: "2001:db8:1::/64", Egress: "wg-exit", Pool4: "192.0.2.64"},
	}}}
}

func setupNAT64Test(t *testing.T, runner *nat64TestRunner) {
	t.Helper()
	previous := nat64StatePath
	nat64StatePath = filepath.Join(t.TempDir(), "nat64.json")
	restore := SetCommandRunner(runner.run)
	t.Cleanup(func() { nat64StatePath = previous; restore() })
}

func TestNAT64PreservesUnchangedSessions(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	cfg := nat64RuntimeConfig()
	change, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	runner.commands = nil
	change, err = prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	for _, command := range runner.commands {
		if strings.Contains(command, "instance add") || strings.Contains(command, "netns del") || strings.Contains(command, "pool4 add") {
			t.Fatalf("unchanged apply altered translator: %s", command)
		}
	}
}

func TestNAT64FailedCreateCleansNamespace(t *testing.T) {
	runner := &nat64TestRunner{fail: "pool4 add --udp"}
	setupNAT64Test(t, runner)
	if _, err := prepareNAT64(nat64RuntimeConfig(), false); err == nil {
		t.Fatal("expected creation failure")
	}

	if !strings.Contains(strings.Join(runner.commands, "\n"), "ip netns del routier-nat64-1") {
		t.Fatal("partial instance was not removed")
	}

	if _, err := os.Stat(nat64StatePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed create saved state: %v", err)
	}
}

func TestNAT64RemovalIsDeferredUntilFinish(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	cfg := nat64RuntimeConfig()
	change, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	cfg.Nftables.NAT64["test"].Enabled = false
	runner.commands = nil
	change, err = prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(runner.commands) != 0 {
		t.Fatal("translator removed before advertisements were reloaded")
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(strings.Join(runner.commands, "\n"), "ip netns del routier-nat64-1") {
		t.Fatal("disabled translator was not removed")
	}
}

func TestNAT64ExistingFailureRollsBackEarlierCreations(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	cfg := nat64RuntimeConfig()
	change, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	cfg.Nftables.NAT64["aaa"] = &config.NAT64Subnet{Enabled: true, ID: 2, Interface: "public", Source: "2001:db8:2::/64", Egress: "wg-exit", Pool4: "192.0.2.65"}
	runner.commands = nil
	runner.fail = "routier-nat64-1 jool -i routier global display"
	if _, err := prepareNAT64(cfg, false); err == nil {
		t.Fatal("expected existing translator probe failure")
	}

	if !strings.Contains(strings.Join(runner.commands, "\n"), "ip netns del routier-nat64-2") {
		t.Fatal("earlier created translator leaked after another entry failed")
	}
}

func TestNAT64PoolPortsExcludeLinuxEphemeralRange(t *testing.T) {
	runtime := nat64Desired(nat64RuntimeConfig())[0]
	protocols := map[string]bool{}
	for _, command := range nat64CreateCommands(runtime) {
		if !strings.Contains(strings.Join(command, " "), "pool4 add") {
			continue
		}

		var first, last int
		if _, err := fmt.Sscanf(command[len(command)-1], "%d-%d", &first, &last); err != nil {
			t.Fatal(err)
		}

		if first <= 61000 && last >= 32768 {
			t.Fatalf("translation pool overlaps Linux ephemeral ports: %v", command)
		}

		if first < 1 || last > 65535 || first > last || strings.Contains(strings.Join(command, " "), "--force") {
			t.Fatalf("invalid or forced translation pool: %v", command)
		}

		protocols[command[len(command)-3]] = true
	}

	for _, protocol := range []string{"--tcp", "--udp", "--icmp"} {
		if !protocols[protocol] {
			t.Errorf("missing pool for %s", protocol)
		}
	}
}

func TestNAT64ReplacesInstanceUsingSameIPv4Address(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	cfg := nat64RuntimeConfig()
	initial, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := initial.finish(); err != nil {
		t.Fatal(err)
	}

	cfg.Nftables.NAT64["test"].ID = 2
	cfg.Nftables.NAT64["test"].Prefix = "64:ff9b:1:2::/96"
	runner.commands = nil
	replacement, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	commands := strings.Join(runner.commands, "\n")
	removed := strings.Index(commands, "ip netns del routier-nat64-1")
	created := strings.Index(commands, "ip netns add routier-nat64-2")
	if removed < 0 || created <= removed || !strings.Contains(commands, "--pool6 64:ff9b:1:2::/96") {
		t.Fatalf("old return route was not released before replacement: %s", commands)
	}

	if err := replacement.finish(); err != nil {
		t.Fatal(err)
	}
}

func TestNAT64FailedReplacementRestoresPreviousInstance(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	cfg := nat64RuntimeConfig()
	initial, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := initial.finish(); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(nat64StatePath)
	if err != nil {
		t.Fatal(err)
	}

	cfg.Nftables.NAT64["test"].ID = 2
	runner.commands = nil
	runner.fail = "routier-nat64-2 jool -i routier pool4 add --udp"
	if _, err := prepareNAT64(cfg, false); err == nil {
		t.Fatal("expected replacement failure")
	}

	commands := strings.Join(runner.commands, "\n")
	if !strings.Contains(commands, "ip netns del routier-nat64-2") || !strings.Contains(commands, "ip netns add routier-nat64-1") {
		t.Fatalf("previous instance was not restored: %s", commands)
	}

	after, err := os.ReadFile(nat64StatePath)
	if err != nil || string(before) != string(after) {
		t.Fatalf("failed replacement changed committed ownership: %v", err)
	}
}

func TestNAT64RenameDNSAndExplicitDefaultPreserveSessions(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	cfg := nat64RuntimeConfig()
	initial, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := initial.finish(); err != nil {
		t.Fatal(err)
	}

	entry := cfg.Nftables.NAT64["test"]
	delete(cfg.Nftables.NAT64, "test")
	cfg.Nftables.NAT64["renamed"] = entry
	entry.DNS64 = true
	entry.Prefix = config.NAT64Prefix
	runner.commands = nil
	change, err := prepareNAT64(cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	for _, command := range runner.commands {
		if strings.Contains(command, "netns del") || strings.Contains(command, "instance add") {
			t.Fatalf("metadata edit restarted an instance: %s", command)
		}
	}
}

func TestNAT64VRFRoutesThePrefixInTheVRF(t *testing.T) {
	entry := config.NAT64Entry{Name: "infra", NAT64Subnet: config.NAT64Subnet{Enabled: true, ID: 11, VRF: "infra", Source: "2001:db8:3::/64", Egress: "wan", Gateway: "192.0.2.1", Pool4: "192.0.2.65"}}
	runtime := nat64Runtime{Entry: entry, Ingress: "infra", Egress: "wan"}
	var created []string
	for _, command := range nat64CreateCommands(runtime) {
		created = append(created, strings.Join(command, " "))
	}

	joined := strings.Join(created, "\n")
	if !strings.Contains(joined, "ip -6 route add vrf infra 64:ff9b::/96 via fe80::2 dev rn6411 proto 103") {
		t.Fatalf("missing VRF route in:\n%s", joined)
	}

	if strings.Contains(joined, "ip -6 rule add") {
		t.Fatalf("VRF mode added an IPv6 policy rule:\n%s", joined)
	}

	if removal := strings.Join(nat64IngressDel(runtime), " "); removal != "ip -6 route del vrf infra 64:ff9b::/96 via fe80::2 dev rn6411 proto 103" {
		t.Fatalf("removal = %s", removal)
	}
}

func TestNAT64RestoresRoutesOfUnchangedInstances(t *testing.T) {
	entry := config.NAT64Entry{Name: "infra", NAT64Subnet: config.NAT64Subnet{Enabled: true, ID: 11, VRF: "infra", Source: "2001:db8:3::/64", Egress: "wan", Gateway: "192.0.2.1", Pool4: "192.0.2.65"}}
	var restored []string
	for _, command := range nat64Restore(nat64Runtime{Entry: entry, Ingress: "infra", Egress: "eth1"}) {
		restored = append(restored, strings.Join(command, " "))
	}

	want := []string{
		"ip netns exec routier-nat64-11 sysctl -w net.ipv4.conf.all.arp_announce=2 net.ipv4.conf.uplink.arp_announce=2",
		"ip route replace table 64011 default via 192.0.2.1 onlink dev eth1",
		"ip -6 route replace vrf infra 64:ff9b::/96 via fe80::2 dev rn6411 proto 103",
	}
	if strings.Join(restored, "\n") != strings.Join(want, "\n") {
		t.Fatalf("restore = %v", restored)
	}
}

func TestNAT64NamespaceARPsFromTheTransitAddress(t *testing.T) {
	entry := config.NAT64Entry{Name: "infra", NAT64Subnet: config.NAT64Subnet{Enabled: true, ID: 11, VRF: "infra", Source: "2001:db8:3::/64", Egress: "wan", Gateway: "192.0.2.1", Pool4: "192.0.2.65"}}
	for _, command := range nat64CreateCommands(nat64Runtime{Entry: entry, Ingress: "infra", Egress: "wan"}) {
		if strings.Contains(strings.Join(command, " "), "net.ipv4.conf.uplink.arp_announce=2") {
			return
		}
	}

	t.Fatal("the namespace would ARP from pool4, which the pool4 policy rule sends away from the local table")
}
