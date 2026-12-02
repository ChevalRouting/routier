package config

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
)

func VNetLinkName(name, role string) string {
	return fmt.Sprintf("rt%s%x", role, sha256.Sum256([]byte(name)))[:15]
}

func VNetGatewayMAC(vn *VNet) string {
	if vn.Gateway != nil && vn.Gateway.MAC != "" {
		return vn.Gateway.MAC
	}

	return fmt.Sprintf("02:cb:%02x:%02x:%02x:01", byte(vn.VNI>>16), byte(vn.VNI>>8), byte(vn.VNI))
}

func VNetIRB(vn *VNet) bool {
	if vn == nil || vn.Gateway == nil || len(vn.Gateway.IPs) == 0 {
		return false
	}

	for _, ip := range vn.Gateway.IPs {
		if !strings.Contains(ip, "/") {
			return false
		}
	}

	return true
}

func VNetBridgeName(name string, iface *Interface) string {
	if VNetIRB(iface.VNet) {
		return VNetLinkName(name, "l")
	}

	return iface.Device
}

func VNetGatewayPrefixes(gw *VNetGateway) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, ip := range gw.IPs {
		if prefix, err := netip.ParsePrefix(ip); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}

	return prefixes
}

func vnetRoles(iface *Interface) []string {
	switch {
	case VNetIRB(iface.VNet):
		return []string{"a", "b", "l"}
	case iface.VNet != nil && iface.VNet.Gateway != nil:
		return []string{"a", "b", "g"}
	}

	return []string{"a", "b"}
}

func validateVNetGateway(cfg *Config, name string, iface *Interface, add addfunc) {
	gw := iface.VNet.Gateway
	if len(gw.IPs) == 0 {
		add("interfaces.%s.vnet.gateway: at least one ip is required", name)
	}

	prefixed := 0
	for _, ip := range gw.IPs {
		if strings.Contains(ip, "/") {
			prefixed++
		}
	}

	switch {
	case prefixed == 0:
		validateVNetGatewayHosts(name, gw, add)
	case prefixed == len(gw.IPs):
		validateVNetGatewayIRB(cfg, name, iface, add)
	default:
		add("interfaces.%s.vnet.gateway: give every ip with a prefix length or none of them", name)
	}

	if gw.MAC != "" {
		if mac, err := net.ParseMAC(gw.MAC); err != nil || len(mac) != 6 || mac[0]&1 == 1 {
			add("interfaces.%s.vnet.gateway: mac %q must be a unicast ethernet address", name, gw.MAC)
			return
		}
	}

	mac := VNetGatewayMAC(iface.VNet)
	for _, other := range slices.Sorted(maps.Keys(cfg.Interfaces)) {
		if m := macSelectorRe.FindStringSubmatch(cfg.Interfaces[other].Select); m != nil && strings.EqualFold(m[1], mac) {
			add("interfaces.%s.vnet.gateway: mac %s is the mac of interface %s", name, mac, other)
		}
	}
}

func validateVNetGatewayHosts(name string, gw *VNetGateway, add addfunc) {
	for _, ip := range gw.IPs {
		if addr, err := netip.ParseAddr(ip); err != nil || addr.IsUnspecified() || addr.IsMulticast() {
			add("interfaces.%s.vnet.gateway: %q is not a host address", name, ip)
		}
	}
}

func validateVNetGatewayIRB(cfg *Config, name string, iface *Interface, add addfunc) {
	var prefixes []netip.Prefix
	for _, ip := range iface.VNet.Gateway.IPs {
		prefix, err := netip.ParsePrefix(ip)
		if err != nil || !gatewayInSubnet(prefix) {
			add("interfaces.%s.vnet.gateway: %q is not a host address inside its subnet", name, ip)
			continue
		}

		for _, other := range prefixes {
			if other.Overlaps(prefix) {
				add("interfaces.%s.vnet.gateway: %q overlaps %q", name, ip, other.String())
			}
		}

		prefixes = append(prefixes, prefix)
	}

	vrf := cfg.VRFs[iface.VRF]
	switch {
	case iface.VRF == "":
		add("interfaces.%s.vnet.gateway: a gateway with prefixes routes in the vnet vrf, set vrf", name)
	case vrf != nil && (vrf.L3VNI == nil || vrf.L3VNI.Transport != iface.Select):
		add("interfaces.%s.vnet.gateway: vrf %s needs an l3vni on transport %s for symmetric irb", name, iface.VRF, iface.Select)
	}

	for i, address := range iface.Addresses {
		own, err := netip.ParsePrefix(address)
		if err != nil {
			add("interfaces.%s.addresses[%d]: a vnet with a routed gateway takes static addresses only", name, i)
			continue
		}

		if !slices.ContainsFunc(prefixes, func(gw netip.Prefix) bool { return gw.Masked() == own.Masked() && gw.Addr() != own.Addr() }) {
			add("interfaces.%s.addresses[%d]: %q is not another address in a gateway subnet", name, i, address)
		}
	}
}

func gatewayInSubnet(prefix netip.Prefix) bool {
	addr := prefix.Addr()
	if addr.IsUnspecified() || addr.IsMulticast() || addr.IsLoopback() || prefix.Bits() >= addr.BitLen() || prefix.Bits() < 1 {
		return false
	}

	return addr != prefix.Masked().Addr()
}

func InterfaceVXLAN(iface *Interface) *VXLAN {
	if iface.VXLAN == nil || iface.Type != "vxlan-bridge" {
		return iface.VXLAN
	}

	vx := *iface.VXLAN
	learning := false
	vx.External = true
	vx.Learning = &learning
	return &vx
}

func validateVNets(cfg *Config, add addfunc) {
	vlans := map[string]map[int]string{}
	vnis := map[int]string{}
	generated := map[string]string{}
	for name, iface := range cfg.Interfaces {
		roles := []string{}
		if iface.Type == "vxlan-bridge" {
			roles = []string{"x"}
			if iface.MTU == 0 {
				add("interfaces.%s: vxlan-bridge requires an explicit overlay mtu", name)
			}

			if iface.VXLAN == nil || iface.VXLAN.Local == "" {
				add("interfaces.%s: vxlan-bridge requires a local VTEP address", name)
			}

			if iface.VXLAN != nil && (iface.VXLAN.VNIFilter || iface.VXLAN.Remote != "" || iface.VXLAN.Group != "" || (iface.VXLAN.Learning != nil && *iface.VXLAN.Learning)) {
				add("interfaces.%s: vxlan-bridge uses EVPN; vnifilter, remote, group and learning are not supported", name)
			}

			if len(iface.Addresses) != 0 || iface.VRF != "" {
				add("interfaces.%s: put addresses and vrf on a vnet, not the transport bridge", name)
			}
		}

		if iface.Type != "vnet" {
			if iface.VNet != nil {
				add("interfaces.%s: vnet settings require type vnet", name)
			}
		} else {
			roles = []string{"a", "b"}
			parent := cfg.Interfaces[iface.Select]
			if parent == nil || parent.Type != "vxlan-bridge" {
				add("interfaces.%s: vnet parent must be a vxlan-bridge", name)
			}

			if iface.VNet == nil {
				add("interfaces.%s: vnet settings are required", name)
			} else {
				vn := iface.VNet
				if parent != nil && parent.MTU > 0 && iface.MTU > parent.MTU {
					add("interfaces.%s: vnet mtu cannot exceed transport mtu", name)
				}

				if vn.VLAN < 1 || vn.VLAN > 4094 {
					add("interfaces.%s.vnet: vlan must be between 1 and 4094", name)
				}

				if vn.VNI < 1 || vn.VNI > 16777215 {
					add("interfaces.%s.vnet: vni must be between 1 and 16777215", name)
				}

				if vlans[iface.Select] == nil {
					vlans[iface.Select] = map[int]string{}
				}

				if other := vlans[iface.Select][vn.VLAN]; other != "" {
					add("interfaces.%s.vnet: vlan already used by %s", name, other)
				}

				if other := vnis[vn.VNI]; other != "" {
					add("interfaces.%s.vnet: vni already used by %s", name, other)
				}

				vlans[iface.Select][vn.VLAN] = name
				vnis[vn.VNI] = name
				roles = vnetRoles(iface)
				if vn.Gateway != nil {
					validateVNetGateway(cfg, name, iface, add)
				}
			}

			if iface.VLAN != nil || iface.Bond != nil || iface.VXLAN != nil {
				add("interfaces.%s: vnet cannot have vlan, bond or vxlan settings", name)
			}
		}

		for _, role := range roles {
			dev := VNetLinkName(name, role)
			if cfg.Interfaces[dev] != nil || cfg.VRFs[dev] != nil || cfg.VPN.Wireguard[dev] != nil || generated[dev] != "" {
				add("interfaces.%s: generated device %s conflicts with another interface", name, dev)
			}

			generated[dev] = name
		}
	}

	validateL3VNIs(cfg, add, vlans, vnis, generated)
}

func L3VNILinkName(vrf string) string {
	return VNetLinkName("vrf:"+vrf, "s")
}

func validateL3VNIs(cfg *Config, add addfunc, vlans map[string]map[int]string, vnis map[int]string, generated map[string]string) {
	for _, name := range slices.Sorted(maps.Keys(cfg.VRFs)) {
		l3 := cfg.VRFs[name].L3VNI
		if l3 == nil {
			continue
		}

		owner := "vrf " + name
		if l3.VNI < 1 || l3.VNI > 16777215 {
			add("vrfs.%s.l3vni: vni must be between 1 and 16777215", name)
		}

		if l3.VLAN < 1 || l3.VLAN > 4094 {
			add("vrfs.%s.l3vni: vlan must be between 1 and 4094", name)
		}

		if transport := cfg.Interfaces[l3.Transport]; transport == nil || transport.Type != "vxlan-bridge" {
			add("vrfs.%s.l3vni: transport must be a vxlan-bridge", name)
		}

		if other := vnis[l3.VNI]; other != "" {
			add("vrfs.%s.l3vni: vni already used by %s", name, other)
		}

		if vlans[l3.Transport] == nil {
			vlans[l3.Transport] = map[int]string{}
		}

		if other := vlans[l3.Transport][l3.VLAN]; other != "" {
			add("vrfs.%s.l3vni: vlan already used by %s", name, other)
		}

		dev := L3VNILinkName(name)
		if cfg.Interfaces[dev] != nil || cfg.VRFs[dev] != nil || generated[dev] != "" {
			add("vrfs.%s.l3vni: generated device %s conflicts with another interface", name, dev)
		}

		vnis[l3.VNI] = owner
		vlans[l3.Transport][l3.VLAN] = owner
		generated[dev] = owner
	}
}
