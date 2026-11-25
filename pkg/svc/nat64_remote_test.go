package svc

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

const nat64ReturnRuleText = "ip -6 rule add priority 20012 iif rn6412 to 2001:db8:4::/64 lookup 2210"

func nat64RemoteConfig(sources ...string) *config.Config {
	return &config.Config{
		VRFs: map[string]*config.VRFConfig{"dmz": {Table: 2210}},
		Nftables: &config.NftablesConfig{NAT64: map[string]*config.NAT64Subnet{
			"dmz": {Enabled: true, ID: 12, VRF: "dmz", Source: "2001:db8:3::/64", RemoteSources: sources, Egress: "wan", Gateway: "192.0.2.1", Pool4: "192.0.2.65"},
		}},
	}
}

func TestNAT64RemoteSourcesReturnInTheVRF(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	change, err := prepareNAT64(nat64RemoteConfig("2001:db8:4::/64"), false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(strings.Join(runner.commands, "\n"), nat64ReturnRuleText) {
		t.Fatalf("missing return rule in:\n%s", strings.Join(runner.commands, "\n"))
	}

	runner.commands = nil
	if err := removeNAT64(change.Desired[0]); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(strings.Join(runner.commands, "\n"), strings.Replace(nat64ReturnRuleText, "rule add", "rule del", 1)) {
		t.Fatalf("return rule left behind:\n%s", strings.Join(runner.commands, "\n"))
	}
}

func TestNAT64EgressAddressChangePreservesSessions(t *testing.T) {
	runner := &nat64TestRunner{}
	setupNAT64Test(t, runner)
	change, err := prepareNAT64(nat64RemoteConfig("2001:db8:4::/64"), false)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.finish(); err != nil {
		t.Fatal(err)
	}

	runner.commands = nil
	cfg := nat64RemoteConfig("2001:db8:4::/64")
	cfg.Nftables.NAT64["dmz"].EgressAddress = "192.0.2.4"
	if _, err := prepareNAT64(cfg, false); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(strings.Join(runner.commands, "\n"), "netns del") {
		t.Fatalf("a firewall-only change replaced the translator:\n%s", strings.Join(runner.commands, "\n"))
	}
}

func TestNAT64WithoutRemoteSourcesIsUnchanged(t *testing.T) {
	runtime := nat64Desired(nat64RemoteConfig())[0]
	if runtime.ReturnTable != 0 {
		t.Fatalf("existing VRF translators must keep their runtime identity: %+v", runtime)
	}
}
