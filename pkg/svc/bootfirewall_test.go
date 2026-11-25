package svc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

type bootFirewallRunner struct {
	loaded bool
	fail   bool
	steps  []string
}

func (r *bootFirewallRunner) run(_ context.Context, _ string, args ...string) ([]byte, error) {
	r.steps = append(r.steps, args[0])
	if args[0] == "list" && !r.loaded || args[0] == "-f" && r.fail {
		return []byte("failed"), errors.New("exit status 1")
	}

	return nil, nil
}

const bootFirewallContent = "table inet routier {}\n"

func setBootFirewallPath(t *testing.T) {
	t.Helper()
	previous := bootFirewallPath
	bootFirewallPath = filepath.Join(t.TempDir(), "routier", "boot.nft")
	t.Cleanup(func() { bootFirewallPath = previous })
}

func loadBootFirewall(t *testing.T, runner *bootFirewallRunner) error {
	t.Helper()
	setBootFirewallPath(t)
	t.Cleanup(SetCommandRunner(runner.run))
	return LoadBootFirewall(bootFirewallContent)
}

func TestLoadBootFirewallWithoutTable(t *testing.T) {
	runner := &bootFirewallRunner{}
	if err := loadBootFirewall(t, runner); err != nil {
		t.Fatal(err)
	}

	if want := []string{"list", "-f"}; !reflect.DeepEqual(runner.steps, want) {
		t.Fatalf("steps = %v, want %v", runner.steps, want)
	}

	content, err := os.ReadFile(bootFirewallPath)
	if err != nil || string(content) != bootFirewallContent {
		t.Fatalf("content = %q, %v", content, err)
	}
}

func TestLoadBootFirewallKeepsTable(t *testing.T) {
	runner := &bootFirewallRunner{loaded: true}
	if err := loadBootFirewall(t, runner); err != nil {
		t.Fatal(err)
	}

	if want := []string{"list"}; !reflect.DeepEqual(runner.steps, want) {
		t.Fatalf("steps = %v, want %v", runner.steps, want)
	}
}

func TestLoadBootFirewallFailure(t *testing.T) {
	if err := loadBootFirewall(t, &bootFirewallRunner{fail: true}); err == nil {
		t.Fatal("expected an error")
	}
}

func haConfig() *config.Config {
	return &config.Config{HA: &config.HA{VRRP: []*config.VRRPInstance{{}}}}
}

func withdrawSteps(t *testing.T, cfg *config.Config) []string {
	t.Helper()
	runner := &bootFirewallRunner{}
	t.Cleanup(SetCommandRunner(runner.run))
	WithdrawFailedBoot(cfg)
	return runner.steps
}

func TestWithdrawFailedBoot(t *testing.T) {
	if err := loadBootFirewall(t, &bootFirewallRunner{}); err != nil {
		t.Fatal(err)
	}

	if want, got := []string{"keepalived", "frr"}, withdrawSteps(t, haConfig()); !reflect.DeepEqual(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}

	if got := withdrawSteps(t, &config.Config{}); len(got) != 0 {
		t.Fatalf("a router without HA must keep its services: %v", got)
	}
}

func TestConfiguredFirewallPreventsWithdrawal(t *testing.T) {
	if err := loadBootFirewall(t, &bootFirewallRunner{}); err != nil {
		t.Fatal(err)
	}

	ordering := &orderingRunner{}
	setOrderingNetwork(t, ordering)
	t.Cleanup(SetCommandRunner(ordering.run))
	if err := ReloadFromOutputs([]string{"nftables/routier.nft"}, orderingConfig(), false); err != nil {
		t.Fatal(err)
	}

	if got := withdrawSteps(t, haConfig()); len(got) != 0 {
		t.Fatalf("a forwarding router must keep its services: %v", got)
	}
}

func TestFirewallFailureAllowsWithdrawal(t *testing.T) {
	if err := loadBootFirewall(t, &bootFirewallRunner{}); err != nil {
		t.Fatal(err)
	}

	ordering := &orderingRunner{fail: "nft -f"}
	setOrderingNetwork(t, ordering)
	t.Cleanup(SetCommandRunner(ordering.run))
	if err := ReloadFromOutputs([]string{"nftables/routier.nft"}, orderingConfig(), false); err == nil {
		t.Fatal("want firewall failure")
	}

	if got := withdrawSteps(t, haConfig()); len(got) != 2 {
		t.Fatalf("steps = %v", got)
	}
}
