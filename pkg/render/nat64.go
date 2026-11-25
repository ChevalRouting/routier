package render

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
)

const NAT64Name = "nat64/config.json"

func renderNAT64(cfg *config.Config) (Output, error) {
	content, err := json.MarshalIndent(cfg.NAT64Entries(), "", "  ")
	if err != nil {
		return Output{}, err
	}

	return Output{Name: NAT64Name, Dest: "/etc/routier/nat64.json", Content: string(content) + "\n"}, nil
}

func nat64Prefixes(cfg *config.Config) []string {
	unique := map[string]bool{}
	for _, entry := range cfg.NAT64Entries() {
		unique[entry.PrefixOrDefault()] = true
	}

	var prefixes []string
	for prefix := range unique {
		prefixes = append(prefixes, prefix)
	}

	slices.Sort(prefixes)
	return prefixes
}

func nat64DNS(cfg *config.Config) string {
	var blocks []string
	for _, prefix := range nat64Prefixes(cfg) {
		var clients []string
		for _, entry := range cfg.NAT64Entries() {
			if entry.DNS64 && entry.PrefixOrDefault() == prefix && !slices.Contains(clients, entry.Source+";") {
				clients = append(clients, entry.Source+";")
			}
		}

		if len(clients) > 0 {
			blocks = append(blocks, fmt.Sprintf("dns64 %s { clients { %s }; mapped { !10.0.0.0/8; !100.64.0.0/10; !127.0.0.0/8; !169.254.0.0/16; !172.16.0.0/12; !192.168.0.0/16; !224.0.0.0/4; !240.0.0.0/4; any; }; recursive-only yes; break-dnssec no; };", prefix, strings.Join(clients, " ")))
		}
	}

	return strings.Join(blocks, "\n    ")
}

func nat64PREF64(cfg *config.Config, iface string) string {
	var blocks []string
	for _, entry := range cfg.NAT64Entries() {
		if entry.Interface != iface {
			continue
		}

		block := "nat64prefix " + entry.PrefixOrDefault() + " { AdvValidLifetime 600; };"
		if !slices.Contains(blocks, block) {
			blocks = append(blocks, block)
		}
	}

	return strings.Join(blocks, "\n    ")
}

func nat64Client(cfg *config.Config, entry config.NAT64Entry, direction string) string {
	if entry.VRF != "" {
		return ""
	}

	return fmt.Sprintf("%s %q ", direction, config.NAT64Device(cfg, entry.Interface))
}

func nat64ForwardRules(cfg *config.Config) []string {
	var rules []string
	for _, entry := range cfg.NAT64Entries() {
		egress := config.NAT64Device(cfg, entry.Egress)
		device := entry.Device()
		for _, source := range entry.Sources() {
			rules = append(rules,
				fmt.Sprintf("%soifname %q ip6 saddr %s ip6 daddr %s accept", nat64Client(cfg, entry, "iifname"), device, source, entry.PrefixOrDefault()),
				fmt.Sprintf("iifname %q %sip6 saddr %s ip6 daddr %s accept", device, nat64Client(cfg, entry, "oifname"), entry.PrefixOrDefault(), source),
			)
		}

		rules = append(rules,
			fmt.Sprintf("iifname %q oifname %q ip saddr %s accept", device, egress, entry.Pool4),
			fmt.Sprintf("iifname %q oifname %q ip daddr %s ct state established,related accept", egress, device, entry.Pool4),
		)
	}

	return rules
}

func nat64Table(cfg *config.Config) string {
	entries := cfg.NAT64Entries()
	if len(entries) == 0 {
		return ""
	}

	var b strings.Builder
	_, _ = b.WriteString("table inet routier_nat64 {\n chain guard {\n  type filter hook forward priority -20; policy accept;\n")
	for _, entry := range entries {
		egress := config.NAT64Device(cfg, entry.Egress)
		device := entry.Device()
		_, _ = fmt.Fprintf(&b, "  iifname %q ip daddr { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.0.2.0/24, 192.168.0.0/16, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24, 224.0.0.0/4, 240.0.0.0/4 } drop\n", device)
		_, _ = fmt.Fprintf(&b, "  ip saddr %s iifname != %q drop\n", entry.Pool4, device)
		_, _ = fmt.Fprintf(&b, "  iifname %q ip saddr %s oifname %q accept\n", device, entry.Pool4, egress)
		for _, source := range entry.Sources() {
			_, _ = fmt.Fprintf(&b, "  iifname %q ip6 saddr %s ip6 daddr %s %saccept\n", device, entry.PrefixOrDefault(), source, nat64Client(cfg, entry, "oifname"))
		}

		_, _ = fmt.Fprintf(&b, "  iifname %q drop\n", device)
		_, _ = fmt.Fprintf(&b, "  oifname %q ip daddr %s iifname %q ct state established,related accept\n", device, entry.Pool4, egress)
		for _, source := range entry.Sources() {
			_, _ = fmt.Fprintf(&b, "  oifname %q ip6 saddr %s ip6 daddr %s %saccept\n", device, source, entry.PrefixOrDefault(), nat64Client(cfg, entry, "iifname"))
		}

		_, _ = fmt.Fprintf(&b, "  oifname %q drop\n", device)
	}

	for _, entry := range entries {
		for _, source := range entry.Sources() {
			_, _ = fmt.Fprintf(&b, "  %sip6 saddr %s ip6 daddr %s accept\n", nat64Client(cfg, entry, "iifname"), source, entry.PrefixOrDefault())
		}
	}

	for _, prefix := range nat64Prefixes(cfg) {
		_, _ = fmt.Fprintf(&b, "  ip6 daddr %s drop\n", prefix)
	}

	_, _ = b.WriteString(" }\n chain egress {\n  type nat hook postrouting priority 101; policy accept;\n")
	for _, entry := range entries {
		translate := "masquerade"
		if entry.EgressAddress != "" {
			translate = "snat ip to " + entry.EgressAddress
		}

		_, _ = fmt.Fprintf(&b, "  ip saddr %s oifname %q %s\n", entry.Pool4, config.NAT64Device(cfg, entry.Egress), translate)
	}

	_, _ = b.WriteString(" }\n}\n")
	return b.String()
}

func nat64RDNSS(cfg *config.Config, iface string) string {
	for _, entry := range cfg.NAT64Entries() {
		if entry.Interface == iface && entry.DNS64 {
			client := cfg.Interfaces[iface]
			if client == nil {
				continue
			}

			for _, address := range client.Addresses {
				prefix, err := netip.ParsePrefix(address)
				if err == nil && prefix.Addr().Is6() && prefix.Addr().IsGlobalUnicast() {
					return fmt.Sprintf("RDNSS %s { AdvRDNSSLifetime 600; };", prefix.Addr())
				}
			}
		}
	}

	return ""
}
