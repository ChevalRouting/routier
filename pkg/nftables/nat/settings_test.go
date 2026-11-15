package nat

import (
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestSettingsPreserveUnrelatedFirewallRules(t *testing.T) {
	cfg := &config.Config{Nftables: &config.NftablesConfig{Chains: map[string]*config.NftChain{
		"postrouting": {Managed: []config.ManagedRule{{Action: "accept", Tag: "other"}}},
	}}}
	settings := Settings{
		Rules: []Spec{{Kind: KindMasquerade, Out: "wg-exit"}},
		NAT64: map[string]*config.NAT64Subnet{"public": {Enabled: true, ID: 1}},
	}
	ApplySettings(cfg, settings)
	read := ReadSettings(cfg)
	if len(read.Rules) != 1 || read.NAT64["public"].ID != 1 || len(cfg.Nftables.Chains["postrouting"].Managed) != 2 {
		t.Fatalf("settings lost NAT64 or unrelated rules: %#v", read)
	}

	Apply(cfg, nil)
	if cfg.Nftables.NAT64["public"] == nil {
		t.Fatal("legacy NAT endpoint erased NAT64")
	}
}
