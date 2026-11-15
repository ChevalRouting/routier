package config

import (
	"fmt"
	"net/netip"
	"slices"
)

const NAT64Prefix = "64:ff9b::/96"

type NAT64Subnet struct {
	Enabled   bool   `yaml:"enabled,omitempty" json:"enabled,omitempty" validate:"optional"`
	ID        int    `yaml:"id" json:"id"`
	Interface string `yaml:"interface" json:"interface"`
	Source    string `yaml:"source" json:"source"`
	Egress    string `yaml:"egress" json:"egress"`
	Gateway   string `yaml:"gateway,omitempty" json:"gateway,omitempty" validate:"optional"`
	Pool4     string `yaml:"pool4" json:"pool4"`
	Prefix    string `yaml:"prefix,omitempty" json:"prefix,omitempty" validate:"optional"`
	DNS64     bool   `yaml:"dns64,omitempty" json:"dns64,omitempty" validate:"optional"`
}

type NAT64Entry struct {
	Name string `json:"name"`
	NAT64Subnet
}

func (cfg *Config) NAT64Entries() []NAT64Entry {
	var entries []NAT64Entry
	if cfg == nil || cfg.Nftables == nil {
		return entries
	}

	var names []string
	for name, subnet := range cfg.Nftables.NAT64 {
		if subnet != nil && subnet.Enabled {
			names = append(names, name)
		}
	}

	slices.Sort(names)
	for _, name := range names {
		entries = append(entries, NAT64Entry{Name: name, NAT64Subnet: *cfg.Nftables.NAT64[name]})
	}

	return entries
}

func (s NAT64Subnet) PrefixOrDefault() string {
	if s.Prefix == "" {
		return NAT64Prefix
	}

	return s.Prefix
}

func (e NAT64Entry) Namespace() string {
	return fmt.Sprintf("routier-nat64-%d", e.ID)
}

func (e NAT64Entry) Device() string {
	return fmt.Sprintf("rn64%d", e.ID)
}

func (e NAT64Entry) Table() string {
	return fmt.Sprint(64000 + e.ID)
}

func (e NAT64Entry) Priority() string {
	return fmt.Sprint(20000 + e.ID)
}

func (e NAT64Entry) Transit(host bool) string {
	offset := 2
	if host {
		offset = 1
	}

	address := netip.MustParseAddr("169.254.64.0").As4()
	n := e.ID*4 + offset
	address[2] += byte(n / 256)
	address[3] = byte(n % 256)
	return netip.AddrFrom4(address).String()
}

func NAT64Device(cfg *Config, name string) string {
	if iface := cfg.Interfaces[name]; iface != nil && iface.Device != "" {
		return iface.Device
	}

	return name
}

func validateNAT64(cfg *Config, add addfunc) {
	ids := map[int]string{}
	pools := map[string]string{}
	entries := cfg.NAT64Entries()
	if cfg.Nftables != nil {
		for name := range cfg.Nftables.NAT64 {
			if !isValidDNSLabel(name) {
				add("nftables.nat64: %q must be a nonempty DNS label", name)
			}
		}
	}

	for i, entry := range entries {
		path := "nftables.nat64." + entry.Name
		if entry.ID < 1 || entry.ID > 4095 {
			add("%s.id: must be between 1 and 4095", path)
		}

		if previous := ids[entry.ID]; previous != "" {
			add("%s.id: already used by %s", path, previous)
		}

		ids[entry.ID] = entry.Name
		translation, translationErr := netip.ParsePrefix(entry.PrefixOrDefault())
		if translationErr != nil || !translation.Addr().Is6() || translation.Addr().Is4In6() || !translation.Addr().IsGlobalUnicast() || translation != translation.Masked() || !slices.Contains([]int{32, 40, 48, 56, 64, 96}, translation.Bits()) {
			add("%s.prefix: must be a canonical unicast IPv6 /32, /40, /48, /56, /64 or /96", path)
		}

		source, err := netip.ParsePrefix(entry.Source)
		if err != nil || !source.Addr().Is6() || source.Addr().Is4In6() || source != source.Masked() || source.Bits() < 16 || source.Overlaps(translation) {
			add("%s.source: must be a canonical IPv6 client prefix outside %s", path, entry.PrefixOrDefault())
		}

		for _, other := range entries[:i] {
			prefix, parseErr := netip.ParsePrefix(other.Source)
			otherTranslation, otherErr := netip.ParsePrefix(other.PrefixOrDefault())
			if err == nil && parseErr == nil && source.Overlaps(prefix) && translation.Overlaps(otherTranslation) && entry.Interface == other.Interface {
				add("%s.source: overlaps %s with an overlapping translation prefix on the same interface", path, other.Name)
			}

			if translationErr == nil && parseErr == nil && translation.Overlaps(prefix) || err == nil && otherErr == nil && source.Overlaps(otherTranslation) {
				add("%s.prefix: translation and client prefixes must not overlap across instances", path)
			}
		}

		pool, poolErr := netip.ParseAddr(entry.Pool4)
		if poolErr != nil || !pool.Is4() || !pool.IsGlobalUnicast() || pool.IsLinkLocalUnicast() {
			add("%s.pool4: must be a dedicated unicast IPv4 address", path)
		}

		if previous := pools[entry.Pool4]; previous != "" {
			add("%s.pool4: already used by %s", path, previous)
		}

		pools[entry.Pool4] = entry.Name
		for _, iface := range cfg.Interfaces {
			for _, address := range iface.Addresses {
				assigned, parseErr := netip.ParsePrefix(address)
				if parseErr == nil && assigned.Addr() == pool {
					add("%s.pool4: address is already assigned to a router interface", path)
				}
			}
		}

		if iface := cfg.Interfaces[entry.Interface]; iface != nil && iface.VRF != "" {
			add("%s.interface: VRF clients are not supported", path)
		}

		if iface := cfg.Interfaces[entry.Egress]; iface != nil && iface.VRF != "" {
			add("%s.egress: VRF egress is not supported", path)
		}

		for name, vrf := range cfg.VRFs {
			if vrf != nil && vrf.Table == 64000+entry.ID {
				add("%s.id: routing table is used by VRF %s", path, name)
			}
		}

		if cfg.Routing != nil {
			for _, route := range cfg.Routing.Static {
				prefix, parseErr := netip.ParsePrefix(route.Destination)
				if parseErr == nil && poolErr == nil && prefix.Bits() == 32 && prefix.Addr() == pool {
					add("%s.pool4: conflicts with a static route", path)
				}
			}
		}

		if cfg.Interfaces[entry.Interface] == nil {
			add("%s.interface: must name a configured interface", path)
		}

		if cfg.Interfaces[entry.Egress] == nil && cfg.VPN.Wireguard[entry.Egress] == nil {
			add("%s.egress: must name a configured interface or WireGuard tunnel", path)
		}

		if entry.Gateway == "" && cfg.VPN.Wireguard[entry.Egress] == nil {
			iface := cfg.Interfaces[entry.Egress]
			if iface != nil && iface.Type != "tunnel" {
				add("%s.gateway: required for an egress that is not a point-to-point tunnel", path)
			}
		}

		if entry.Gateway != "" {
			gateway, parseErr := netip.ParseAddr(entry.Gateway)
			if parseErr != nil || !gateway.Is4() {
				add("%s.gateway: must be an IPv4 address", path)
			}
		}

		if cfg.Routing == nil || cfg.Routing.RADVD == nil || cfg.Routing.RADVD.Interfaces[entry.Interface] == nil || !cfg.Routing.RADVD.Interfaces[entry.Interface].AdvSendAdvert {
			add("%s.interface: requires router advertisements to publish PREF64", path)
		}

		if entry.DNS64 && (cfg.DNS == nil || cfg.DNS.Server == nil || !cfg.DNS.Server.Enabled || cfg.DNS.Server.ResolvedMode() == "authoritative" || len(cfg.DNS.Server.Views) > 0 || len(cfg.DNS.Server.VRFs) > 0) {
			add("%s.dns64: requires a recursive DNS server without views or VRF servers", path)
		}

		if entry.DNS64 && cfg.DNS != nil && cfg.DNS.Server != nil {
			if cfg.DNS.Server.Port != 0 && cfg.DNS.Server.Port != 53 {
				add("%s.dns64: requires DNS on port 53", path)
			}

			hasAddress := false
			if iface := cfg.Interfaces[entry.Interface]; iface != nil {
				for _, address := range iface.Addresses {
					prefix, parseErr := netip.ParsePrefix(address)
					if parseErr == nil && prefix.Addr().Is6() && prefix.Addr().IsGlobalUnicast() {
						hasAddress = true
					}
				}
			}

			if !hasAddress {
				add("%s.dns64: requires a static IPv6 address on the client interface", path)
			}
		}
	}

	if len(entries) > 0 && cfg.Nftables.DisableAutoRules {
		add("nftables.nat64: requires automatic firewall rules")
	}

	for _, key := range []string{"net.ipv4.ip_forward", "net.ipv6.conf.all.forwarding"} {
		if len(entries) > 0 && cfg.Sysctl[key] != "" && cfg.Sysctl[key] != "1" {
			add("nftables.nat64: conflicts with sysctl %s", key)
		}
	}
}
