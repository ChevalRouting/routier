package svc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

const replacedWireguardConf = "# routier:wg-admin\n[Interface]\nTable = off\nPostUp = ip link set dev %i master services\n"

type fakeWireguardHost struct {
	links      map[string]bool
	deleted    []string
	commands   []string
	downConf   string
	dropOnDown bool
}

func (h *fakeWireguardHost) exists(name string) bool {
	return h.links[name]
}

func (h *fakeWireguardHost) managed() []string {
	return sortedLinkNames(h.links)
}

func (h *fakeWireguardHost) remove(name string) error {
	h.deleted = append(h.deleted, name)
	delete(h.links, name)
	return nil
}

func (h *fakeWireguardHost) run(_ context.Context, bin string, args ...string) ([]byte, error) {
	if bin == "rc-service" && args[len(args)-1] == "status" {
		return []byte("status: started"), nil
	}

	h.commands = append(h.commands, strings.Join(append([]string{bin}, args...), " "))
	if bin != "wg-quick" {
		return nil, nil
	}

	if !strings.HasSuffix(args[1], ".conf") && !wireguardConfExists(args[1]) {
		return []byte("`" + wireguardConfPath(args[1]) + "' does not exist"), errors.New("exit status 1")
	}

	if args[0] == "down" && strings.HasSuffix(args[1], ".conf") {
		data, _ := os.ReadFile(args[1])
		h.downConf = string(data)
		if h.dropOnDown {
			delete(h.links, strings.TrimSuffix(filepath.Base(args[1]), ".conf"))
		}
	}

	return nil, nil
}

func (h *fakeWireguardHost) noTunnels(_ *config.Config, _ bool) error {
	return nil
}

func (h *fakeWireguardHost) reconcileLinks(_ *config.Config, _ bool, applyVPN func() error) error {
	return applyVPN()
}

func (h *fakeWireguardHost) state(_ *config.Config, _ bool) error {
	return nil
}

func sortedLinkNames(links map[string]bool) []string {
	names := make([]string, 0, len(links))
	for name := range links {
		names = append(names, name)
	}

	return names
}

type wireguardHostHooks struct {
	exists     func(string) bool
	managed    func() []string
	remove     func(string) error
	dir        string
	retired    string
	ruleset    string
	links      func(*config.Config, bool, func() error) error
	state      func(*config.Config, bool) error
	tunnels    func(*config.Config, bool) error
	runRestore func()
}

func (hooks wireguardHostHooks) restore() {
	hooks.runRestore()
	wireguardLinkExists, managedWireguardLinks, deleteWireguardLink = hooks.exists, hooks.managed, hooks.remove
	wireguardDir, retiredWireguardDir, firewallRuleset = hooks.dir, hooks.retired, hooks.ruleset
	reconcileNetworkLinks, reconcileNetworkState, reconcileVPNTunnels = hooks.links, hooks.state, hooks.tunnels
}

func installFakeWireguardHost(t *testing.T, host *fakeWireguardHost) {
	t.Helper()
	saved := wireguardHostHooks{
		exists: wireguardLinkExists, managed: managedWireguardLinks, remove: deleteWireguardLink,
		dir: wireguardDir, retired: retiredWireguardDir, ruleset: firewallRuleset,
		links: reconcileNetworkLinks, state: reconcileNetworkState, tunnels: reconcileVPNTunnels,
	}
	wireguardLinkExists, managedWireguardLinks, deleteWireguardLink = host.exists, host.managed, host.remove
	wireguardDir, retiredWireguardDir = t.TempDir(), filepath.Join(t.TempDir(), "retired")
	firewallRuleset = filepath.Join(t.TempDir(), "routier.nft")
	reconcileNetworkLinks, reconcileNetworkState, reconcileVPNTunnels = host.reconcileLinks, host.state, host.noTunnels
	saved.runRestore = SetCommandRunner(host.run)
	t.Cleanup(saved.restore)
}

func TestPlanVPNDoesNotBringUpARemovedConfig(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{"wg-admin": true}}
	installFakeWireguardHost(t, host)
	plan := planVPN([]string{"wireguard/wg-admin.conf"}, &config.Config{})
	if len(plan.wireguard) != 0 || !reflect.DeepEqual(plan.removed, []string{"wg-admin"}) {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestRemovedWireguardWithoutConfigIsDeleted(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{"wg-admin": true}}
	installFakeWireguardHost(t, host)
	if err := applyVPN(&config.Config{}, vpnPlan{removed: []string{"wg-admin"}}, false, nil); err != nil {
		t.Fatal(err)
	}

	if len(host.commands) != 0 || !reflect.DeepEqual(host.deleted, []string{"wg-admin"}) {
		t.Fatalf("commands = %v, deleted = %v", host.commands, host.deleted)
	}
}

func TestTearDownRemovedWireguardWithItsPreviousConfig(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{"wg-admin": true}, dropOnDown: true}
	installFakeWireguardHost(t, host)
	if err := TearDownReplacedWireguard(map[string]string{"wg-admin": replacedWireguardConf}); err != nil {
		t.Fatal(err)
	}

	want := "wg-quick down " + filepath.Join(retiredWireguardDir, "wg-admin.conf")
	if !reflect.DeepEqual(host.commands, []string{want}) || host.downConf != replacedWireguardConf {
		t.Fatalf("commands = %v, conf = %q", host.commands, host.downConf)
	}

	if len(host.deleted) != 0 {
		t.Fatalf("wg-quick already removed the link: %v", host.deleted)
	}

	if _, err := os.Stat(filepath.Join(retiredWireguardDir, "wg-admin.conf")); !os.IsNotExist(err) {
		t.Fatalf("the retired config holds keys and must not stay: %v", err)
	}
}

func TestTearDownDeletesALinkThatSurvivesDown(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{"wg-admin": true}}
	installFakeWireguardHost(t, host)
	if err := TearDownReplacedWireguard(map[string]string{"wg-admin": replacedWireguardConf}); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.deleted, []string{"wg-admin"}) {
		t.Fatalf("deleted = %v", host.deleted)
	}
}

func TestTearDownSkipsUnchangedWireguard(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{"wg0": true}}
	installFakeWireguardHost(t, host)
	if err := os.WriteFile(wireguardConfPath("wg0"), []byte(replacedWireguardConf), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := TearDownReplacedWireguard(map[string]string{"wg0": replacedWireguardConf}); err != nil {
		t.Fatal(err)
	}

	if len(host.commands) != 0 || len(host.deleted) != 0 {
		t.Fatalf("commands = %v, deleted = %v", host.commands, host.deleted)
	}
}

func TestRollbackOfAWireguardInterfaceReloadsTheFirewall(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{"wg-admin": true}}
	installFakeWireguardHost(t, host)
	if err := os.WriteFile(firewallRuleset, []byte("flush ruleset\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	names := WithFirewall([]string{"wireguard/wg-admin.conf"})
	if err := ReloadFromOutputs(names, &config.Config{}, false); err != nil {
		t.Fatal(err)
	}

	want := []string{"nft -c -f " + firewallRuleset, "nft -f " + firewallRuleset}
	if !reflect.DeepEqual(host.commands, want) || !reflect.DeepEqual(host.deleted, []string{"wg-admin"}) {
		t.Fatalf("commands = %v, deleted = %v", host.commands, host.deleted)
	}
}

func TestWithFirewallNeedsTheRuleset(t *testing.T) {
	host := &fakeWireguardHost{links: map[string]bool{}}
	installFakeWireguardHost(t, host)
	if got := WithFirewall([]string{"frr/frr.conf"}); !reflect.DeepEqual(got, []string{"frr/frr.conf"}) {
		t.Fatalf("names = %v", got)
	}

	if err := RestoreFirewall(); err != nil || len(host.commands) != 0 {
		t.Fatalf("err = %v, commands = %v", err, host.commands)
	}

	if err := os.WriteFile(firewallRuleset, []byte("flush ruleset\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := WithFirewall([]string{firewallOutputName}); len(got) != 1 {
		t.Fatalf("names = %v", got)
	}

	if err := RestoreFirewall(); err != nil || len(host.commands) != 2 {
		t.Fatalf("err = %v, commands = %v", err, host.commands)
	}
}
