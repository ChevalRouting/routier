package config

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

const NAT64Prefix = "64:ff9b::/96"

type NAT64Subnet struct {
	Enabled       bool     `yaml:"enabled,omitempty" json:"enabled,omitempty" validate:"optional"`
	ID            int      `yaml:"id" json:"id"`
	Interface     string   `yaml:"interface,omitempty" json:"interface,omitempty" validate:"optional"`
	VRF           string   `yaml:"vrf,omitempty" json:"vrf,omitempty" validate:"optional" extensions:"x-description=Translate for clients in this VRF instead of one interface; the prefix is routed in the VRF table and announced by its BGP networks."`
	Source        string   `yaml:"source" json:"source"`
	RemoteSources []string `yaml:"remote_sources,omitempty" json:"remote_sources,omitempty" validate:"optional" extensions:"x-description=Client prefixes of the same VRF at other sites. Translated replies are then routed back in the VRF table."`
	Egress        string   `yaml:"egress" json:"egress"`
	EgressAddress string   `yaml:"egress_address,omitempty" json:"egress_address,omitempty" validate:"optional" extensions:"x-description=IPv4 address of this router or VRRP address that translated traffic leaves from, instead of the egress interface address."`
	Gateway       string   `yaml:"gateway,omitempty" json:"gateway,omitempty" validate:"optional"`
	Pool4         string   `yaml:"pool4" json:"pool4"`
	Prefix        string   `yaml:"prefix,omitempty" json:"prefix,omitempty" validate:"optional"`
	DNS64         bool     `yaml:"dns64,omitempty" json:"dns64,omitempty" validate:"optional"`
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

func (s NAT64Subnet) Sources() []string {
	return append([]string{s.Source}, s.RemoteSources...)
}

func (s NAT64Subnet) Ingress() string {
	if s.VRF != "" {
		return s.VRF
	}

	return s.Interface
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

		for _, client := range entry.Sources() {
			source, err := netip.ParsePrefix(client)
			if err != nil || !source.Addr().Is6() || source.Addr().Is4In6() || source != source.Masked() || source.Bits() < 16 || source.Overlaps(translation) {
				add("%s.source: %q must be a canonical IPv6 client prefix outside %s", path, client, entry.PrefixOrDefault())
				continue
			}

			for _, other := range entries[:i] {
				validateNAT64Overlap(entry, other, source, translation, translationErr == nil, path, add)
			}
		}

		if len(entry.RemoteSources) > 0 && entry.VRF == "" {
			add("%s.remote_sources: requires the vrf setting", path)
		}

		if entry.EgressAddress != "" && !cfg.ownsIPv4(entry.EgressAddress) {
			add("%s.egress_address: must be an IPv4 address of an interface or a VRRP instance", path)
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

		if entry.VRF != "" {
			if cfg.VRFs[entry.VRF] == nil {
				add("%s.vrf: must name a configured VRF", path)
			}

			if entry.Interface != "" {
				add("%s.interface: set either interface or vrf", path)
			}

			if entry.DNS64 {
				add("%s.dns64: is not supported for VRF clients", path)
			}
		} else if iface := cfg.Interfaces[entry.Interface]; iface != nil && iface.VRF != "" {
			add("%s.interface: VRF clients need the vrf setting instead", path)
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

		if entry.VRF == "" && cfg.Interfaces[entry.Interface] == nil {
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

		if entry.VRF == "" && (cfg.Routing == nil || cfg.Routing.RADVD == nil || cfg.Routing.RADVD.Interfaces[entry.Interface] == nil || !cfg.Routing.RADVD.Interfaces[entry.Interface].AdvSendAdvert) {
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

func validateNAT64Overlap(entry, other NAT64Entry, source, translation netip.Prefix, translates bool, path string, add addfunc) {
	otherTranslation, otherErr := netip.ParsePrefix(other.PrefixOrDefault())
	for _, client := range other.Sources() {
		prefix, err := netip.ParsePrefix(client)
		if err == nil && source.Overlaps(prefix) && translation.Overlaps(otherTranslation) && entry.Ingress() == other.Ingress() {
			add("%s.source: overlaps %s with an overlapping translation prefix on the same interface", path, other.Name)
		}

		if translates && err == nil && translation.Overlaps(prefix) || otherErr == nil && source.Overlaps(otherTranslation) {
			add("%s.prefix: translation and client prefixes must not overlap across instances", path)
		}
	}
}

func (cfg *Config) ownsIPv4(address string) bool {
	wanted, err := netip.ParseAddr(address)
	if err != nil || !wanted.Is4() {
		return false
	}

	var owned []string
	for _, iface := range cfg.Interfaces {
		if iface != nil {
			owned = append(owned, iface.Addresses...)
		}
	}

	if cfg.HA != nil {
		for _, instance := range cfg.HA.VRRP {
			owned = append(owned, instance.VIPs...)
		}
	}

	return slices.ContainsFunc(owned, func(candidate string) bool {
		host, _, _ := strings.Cut(strings.Fields(candidate + " ")[0], "/")
		addr, err := netip.ParseAddr(host)
		return err == nil && addr == wanted
	})
}
