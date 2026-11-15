package config

import (
	"fmt"
	"strings"
	"testing"
)

func nat64TestConfig() *Config {
	return &Config{
		Interfaces: map[string]*Interface{"public": {}, "isp": {}},
		Routing:    &Routing{RADVD: &RADVDConfig{Interfaces: map[string]*RADVDInterface{"public": {AdvSendAdvert: true}}}},
		Nftables:   &NftablesConfig{NAT64: map[string]*NAT64Subnet{"public": {Enabled: true, ID: 1, Interface: "public", Source: "2001:db8:1::/64", Egress: "isp", Gateway: "192.0.2.1", Pool4: "192.0.2.64"}}},
	}
}

func TestNAT64Validation(t *testing.T) {
	cfg := nat64TestConfig()
	var failures []string
	add := func(format string, args ...any) { failures = append(failures, fmt.Sprintf(format, args...)) }
	validateNAT64(cfg, add)
	if len(failures) > 0 {
		t.Fatal(failures)
	}

	cfg.Nftables.NAT64["duplicate"] = &NAT64Subnet{Enabled: true, ID: 1, Interface: "missing", Source: "2001:db8:1::/80", Egress: "missing", Pool4: "192.0.2.64", DNS64: true}
	validateNAT64(cfg, add)
	result := strings.Join(failures, "\n")
	for _, expected := range []string{"already used", "configured interface", "requires router advertisements", "requires a recursive DNS"} {
		if !strings.Contains(result, expected) {
			t.Errorf("missing %q in %s", expected, result)
		}
	}
}

func TestNAT64DisabledEntriesDoNotRequireDependencies(t *testing.T) {
	cfg := &Config{Nftables: &NftablesConfig{NAT64: map[string]*NAT64Subnet{"draft": {}}}}
	validateNAT64(cfg, func(format string, args ...any) { t.Errorf(format, args...) })
}

func TestNAT64RejectsInvalidNetworks(t *testing.T) {
	for _, source := range []string{"192.0.2.0/24", "2001:db8:1::1/64", "64:ff9b::/96", "::/0", "invalid"} {
		cfg := nat64TestConfig()
		cfg.Nftables.NAT64["public"].Source = source
		count := 0
		validateNAT64(cfg, func(_ string, _ ...any) { count++ })
		if count == 0 {
			t.Errorf("accepted source %s", source)
		}
	}
}

func TestNAT64TransitAddresses(t *testing.T) {
	for _, id := range []int{1, 63, 64, 4095} {
		entry := NAT64Entry{NAT64Subnet: NAT64Subnet{ID: id}}
		if entry.Transit(true) == entry.Transit(false) || len(entry.Device()) > 15 {
			t.Fatalf("invalid transit for id %d", id)
		}
	}
}

func TestNAT64InstancePrefixes(t *testing.T) {
	cfg := nat64TestConfig()
	first := cfg.Nftables.NAT64["public"]
	first.Prefix = "64:ff9b:1:1::/96"
	second := *first
	second.ID = 2
	second.Pool4 = "192.0.2.65"
	second.Prefix = "64:ff9b:1:2::/96"
	cfg.Nftables.NAT64["second"] = &second
	validateNAT64(cfg, func(format string, args ...any) { t.Errorf(format, args...) })

	second.Prefix = first.Prefix
	count := 0
	validateNAT64(cfg, func(_ string, _ ...any) { count++ })
	if count == 0 {
		t.Fatal("accepted ambiguous overlapping client and translation prefixes")
	}
}

func TestNAT64RejectsInvalidTranslationPrefixes(t *testing.T) {
	for _, prefix := range []string{"192.0.2.0/24", "64:ff9b::1/96", "2001:db8::/80", "ff00::/96", "fe80::/64", "invalid"} {
		cfg := nat64TestConfig()
		cfg.Nftables.NAT64["public"].Prefix = prefix
		count := 0
		validateNAT64(cfg, func(_ string, _ ...any) { count++ })
		if count == 0 {
			t.Errorf("accepted translation prefix %s", prefix)
		}
	}
}

func TestNAT64RejectsEmptyDisabledName(t *testing.T) {
	cfg := &Config{Nftables: &NftablesConfig{NAT64: map[string]*NAT64Subnet{"": {}}}}
	count := 0
	validateNAT64(cfg, func(_ string, _ ...any) { count++ })
	if count == 0 {
		t.Fatal("accepted an empty name")
	}
}
