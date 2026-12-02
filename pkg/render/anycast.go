package render

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
)

func renderAnycastGatewayTable(cfg *config.Config) string {
	var names []string
	for name, iface := range cfg.Interfaces {
		if iface.Type == "vnet" && iface.VNet != nil && iface.VNet.Gateway != nil {
			names = append(names, name)
		}
	}

	if len(names) == 0 {
		return ""
	}

	slices.Sort(names)
	var forward, input, output strings.Builder
	for _, name := range names {
		iface := cfg.Interfaces[name]
		if config.VNetIRB(iface.VNet) {
			writeIRBGatewayRules(&forward, &input, &output, name, iface)
			continue
		}

		vn := iface.VNet
		fabric, mac := config.VNetLinkName(name, "b"), config.VNetGatewayMAC(vn)
		comment := fmt.Sprintf("comment \"routier: %s gateway stays on this site\"", name)
		_, _ = fmt.Fprintf(&forward, "\t\tiifname %q ether saddr %s drop %s\n", fabric, mac, comment)
		_, _ = fmt.Fprintf(&forward, "\t\toifname %q ether saddr %s drop %s\n", fabric, mac, comment)
		_, _ = fmt.Fprintf(&forward, "\t\toifname %q ether daddr %s drop %s\n", fabric, mac, comment)
		if ips := gatewayIPv4s(vn.Gateway); ips != "" {
			_, _ = fmt.Fprintf(&forward, "\t\toifname %q arp daddr ip %s drop %s\n", fabric, ips, comment)
		}

		_, _ = fmt.Fprintf(&output, "\t\toifname %q ether saddr %s drop %s\n", fabric, mac, comment)
	}

	var b strings.Builder
	_, _ = b.WriteString("table bridge routier_anycast {\n")
	_, _ = b.WriteString("\tchain forward {\n\t\ttype filter hook forward priority filter; policy accept;\n")
	_, _ = b.WriteString(forward.String())
	if input.Len() > 0 {
		_, _ = b.WriteString("\t}\n\tchain input {\n\t\ttype filter hook input priority filter; policy accept;\n")
		_, _ = b.WriteString(input.String())
	}

	_, _ = b.WriteString("\t}\n\tchain output {\n\t\ttype filter hook output priority filter; policy accept;\n")
	_, _ = b.WriteString(output.String())
	_, _ = b.WriteString("\t}\n}\n")
	return b.String()
}

func writeIRBGatewayRules(forward, input, output *strings.Builder, name string, iface *config.Interface) {
	fabric, mac := config.VNetLinkName(iface.Select, "x"), config.VNetGatewayMAC(iface.VNet)
	comment := fmt.Sprintf("comment \"routier: %s gateway stays on this site\"", name)
	v4, v6 := gatewayPrefixAddrs(iface.VNet.Gateway)
	var neighbors []string
	if v4 != "" {
		neighbors = append(neighbors, "meta protocol arp arp daddr ip "+v4)
	}

	if v6 != "" {
		neighbors = append(neighbors, "meta protocol ip6 icmpv6 type nd-neighbor-solicit icmpv6 taddr "+v6)
	}

	_, _ = fmt.Fprintf(forward, "\t\tiifname %q ether saddr %s drop %s\n", fabric, mac, comment)
	_, _ = fmt.Fprintf(forward, "\t\toifname %q ether saddr %s drop %s\n", fabric, mac, comment)
	_, _ = fmt.Fprintf(forward, "\t\toifname %q ether daddr %s drop %s\n", fabric, mac, comment)
	_, _ = fmt.Fprintf(input, "\t\tiifname %q ether saddr %s drop %s\n", fabric, mac, comment)
	for _, match := range neighbors {
		_, _ = fmt.Fprintf(forward, "\t\toifname %q %s drop %s\n", fabric, match, comment)
		_, _ = fmt.Fprintf(forward, "\t\tiifname %q %s drop %s\n", fabric, match, comment)
		_, _ = fmt.Fprintf(input, "\t\tiifname %q %s drop %s\n", fabric, match, comment)
	}

	_, _ = fmt.Fprintf(output, "\t\toifname %q ether saddr %s drop %s\n", fabric, mac, comment)
}

func gatewayPrefixAddrs(gw *config.VNetGateway) (string, string) {
	var v4, v6 []string
	for _, prefix := range config.VNetGatewayPrefixes(gw) {
		if prefix.Addr().Is4() {
			v4 = append(v4, prefix.Addr().String())
		} else {
			v6 = append(v6, prefix.Addr().String())
		}
	}

	return nftAddrSet(v4), nftAddrSet(v6)
}

func nftAddrSet(addrs []string) string {
	switch len(addrs) {
	case 0:
		return ""
	case 1:
		return addrs[0]
	}

	return "{ " + strings.Join(addrs, ", ") + " }"
}

func gatewayIPv4s(gw *config.VNetGateway) string {
	var ips []string
	for _, ip := range gw.IPs {
		if addr, err := netip.ParseAddr(ip); err == nil && addr.Is4() {
			ips = append(ips, addr.String())
		}
	}

	switch len(ips) {
	case 0:
		return ""
	case 1:
		return ips[0]
	}

	return "{ " + strings.Join(ips, ", ") + " }"
}
