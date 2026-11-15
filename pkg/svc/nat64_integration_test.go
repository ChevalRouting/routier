package svc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
)

func nat64IntegrationRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "ip" && len(args) > 4 && args[0] == "netns" && args[1] == "exec" && args[3] == "jool" {
		return nil, nil
	}

	return execRunner(ctx, name, args...)
}

func TestNAT64LinuxNetworkIntegration(t *testing.T) {
	if os.Getenv("ROUTIER_NAT64_INTEGRATION") != "1" {
		t.Skip("requires an isolated privileged Linux container")
	}

	for _, device := range []string{"nat64-in", "nat64-out"} {
		if output, err := exec.Command("ip", "link", "add", device, "type", "dummy").CombinedOutput(); err != nil {
			t.Fatalf("create dummy: %s: %v", output, err)
		}

		t.Cleanup(func() { _ = exec.Command("ip", "link", "del", device).Run() })
		if err := exec.Command("ip", "link", "set", device, "up").Run(); err != nil {
			t.Fatal(err)
		}
	}

	restore := SetCommandRunner(nat64IntegrationRunner)
	defer restore()

	runtime := nat64Runtime{Entry: config.NAT64Entry{Name: "test", NAT64Subnet: config.NAT64Subnet{
		Enabled: true, ID: 1, Interface: "public", Source: "2001:db8:1::/64", Egress: "wg-exit", Pool4: "192.0.2.64", DNS64: true,
	}}, Ingress: "nat64-in", Egress: "nat64-out"}
	if err := createNAT64(runtime); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := removeNAT64(runtime); err != nil {
			t.Error(err)
		}
	})

	cfg := &config.Config{
		Hostname: "nat64-test",
		Interfaces: map[string]*config.Interface{
			"public": {Device: "nat64-in", Addresses: []string{"2001:db8:1::1/64"}},
			"wg-exit":    {Device: "nat64-out"},
		},
		Routing: &config.Routing{RADVD: &config.RADVDConfig{Interfaces: map[string]*config.RADVDInterface{
			"public": {AdvSendAdvert: true, Prefixes: []config.RADVDPrefix{{Prefix: "2001:db8:1::/64", AdvOnLink: true, AdvAutonomous: true}}},
		}}},
		DNS:      &config.DNS{Server: &config.DNSServer{Enabled: true}},
		Nftables: &config.NftablesConfig{NAT64: map[string]*config.NAT64Subnet{"test": &runtime.Entry.NAT64Subnet}},
	}
	outputs, err := render.All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, artifact := range outputs {
		var command []string
		switch artifact.Name {
		case "nftables/routier.nft":
			command = []string{"nft", "-c", "-f"}
		case render.NamedConfName:
			command = []string{"named-checkconf"}
		case "radvd/radvd.conf":
			command = []string{"radvd", "-c", "-C"}
		default:
			continue
		}

		file := filepath.Join(t.TempDir(), "config")
		if err := os.WriteFile(file, []byte(artifact.Content), 0600); err != nil {
			t.Fatal(err)
		}

		command = append(command, file)
		output, err := exec.Command(command[0], command[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("validate %s: %s: %v", artifact.Name, output, err)
		}
	}

	output, err := exec.Command("ip", "-6", "route", "get", "64:ff9b::101:101", "from", "2001:db8:1::10", "iif", "nat64-in").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "dev rn641") {
		t.Fatalf("IPv6 traffic did not select translator: %s: %v", output, err)
	}

	output, err = exec.Command("ip", "route", "get", "1.1.1.1", "from", "192.0.2.64", "iif", "rn641").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "dev nat64-out") {
		t.Fatalf("translated traffic did not select egress: %s: %v", output, err)
	}

	testNAT64Replacement(t, runtime)
}

func testNAT64Replacement(t *testing.T, previous nat64Runtime) {
	t.Helper()
	replacement := previous
	replacement.Entry.ID = 2
	replacement.Entry.Prefix = "64:ff9b:1::/96"
	change := &nat64Change{Previous: []nat64Runtime{previous}, Desired: []nat64Runtime{replacement}}
	if err := change.retireConflicts(); err != nil {
		t.Fatal(err)
	}

	if err := createNAT64(replacement); err != nil {
		t.Fatal(err)
	}

	change.Created = append(change.Created, replacement)
	output, err := exec.Command("ip", "-6", "route", "get", "64:ff9b:1::101:101", "from", "2001:db8:1::10", "iif", "nat64-in").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "dev rn642") {
		t.Fatalf("replacement did not use its custom prefix: %s: %v", output, err)
	}

	if err := change.rollback(); err != nil {
		t.Fatal(err)
	}

	output, err = exec.Command("ip", "-6", "route", "get", "64:ff9b::101:101", "from", "2001:db8:1::10", "iif", "nat64-in").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "dev rn641") {
		t.Fatalf("rollback did not restore previous translator: %s: %v", output, err)
	}
}
