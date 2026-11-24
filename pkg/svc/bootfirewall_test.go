package svc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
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

func loadBootFirewall(t *testing.T, runner *bootFirewallRunner) error {
	t.Helper()
	previous := bootFirewallPath
	bootFirewallPath = filepath.Join(t.TempDir(), "routier", "boot.nft")
	t.Cleanup(func() { bootFirewallPath = previous })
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
