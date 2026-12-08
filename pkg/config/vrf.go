package config

import (
	"maps"
	"net/netip"
	"slices"
)

func validateVRFAddresses(cfg *Config, name string, vrf *VRFConfig, add addfunc) {
	seen := map[netip.Addr]bool{}
	for i, value := range vrf.Addresses {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			add("vrfs.%s.addresses[%d]: %q is not a valid CIDR", name, i, value)
			continue
		}

		address := prefix.Addr()
		if seen[address] {
			add("vrfs.%s.addresses[%d]: duplicate address %s", name, i, address)
			continue
		}

		seen[address] = true
		if owner := vrfMemberWithAddress(cfg, name, address); owner != "" {
			add("vrfs.%s.addresses[%d]: %s is already configured on %s in the same vrf", name, i, address, owner)
		}
	}
}

func vrfMemberWithAddress(cfg *Config, vrf string, address netip.Addr) string {
	for _, name := range slices.Sorted(maps.Keys(cfg.Interfaces)) {
		iface := cfg.Interfaces[name]
		if iface != nil && iface.VRF == vrf && hasHostAddress(iface.Addresses, address) {
			return "interface " + name
		}
	}

	for _, name := range slices.Sorted(maps.Keys(cfg.VPN.Wireguard)) {
		wg := cfg.VPN.Wireguard[name]
		if wg != nil && wg.VRF == vrf && hasHostAddress(wg.Addresses, address) {
			return "wireguard " + name
		}
	}

	return ""
}

func hasHostAddress(values []string, address netip.Addr) bool {
	for _, value := range values {
		prefix, err := netip.ParsePrefix(value)
		if err == nil && prefix.Addr() == address {
			return true
		}
	}

	return false
}

func vrfHasAddress(cfg *Config, vrf string, address netip.Addr) bool {
	if device := cfg.VRFs[vrf]; device != nil && hasHostAddress(device.Addresses, address) {
		return true
	}

	for _, iface := range cfg.Interfaces {
		if iface != nil && iface.VRF == vrf && hasHostAddress(iface.Addresses, address) {
			return true
		}
	}

	return false
}

func vrfAddress(cfg *Config, vrf, value string) bool {
	address, err := netip.ParseAddr(value)
	return err == nil && vrfHasAddress(cfg, vrf, address)
}
