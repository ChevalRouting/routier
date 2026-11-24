package config

import (
	"slices"
	"testing"
)

func TestKernelModulesIncludeConntrackdRequirements(t *testing.T) {
	cfg := &Config{BootModules: []string{"nf_conntrack", "tcp_bbr"}}
	if got := cfg.KernelModules(); !slices.Equal(got, []string{"nf_conntrack", "tcp_bbr"}) {
		t.Fatalf("modules = %v", got)
	}

	cfg.HA = &HA{Conntrackd: &Conntrackd{}}
	if got := cfg.KernelModules(); !slices.Equal(got, []string{"nf_conntrack", "tcp_bbr", "nf_conntrack_netlink"}) {
		t.Fatalf("modules = %v", got)
	}

	if len(cfg.BootModules) != 2 {
		t.Fatalf("boot modules changed: %v", cfg.BootModules)
	}
}
