package config

func InterfaceVRF(cfg *Config, name string) (string, bool) {
	if iface, ok := cfg.Interfaces[name]; ok {
		return iface.VRF, true
	}

	if wg, ok := cfg.VPN.Wireguard[name]; ok {
		return wg.VRF, true
	}

	return "", false
}

func validateVRFAllowInbound(cfg *Config, vrf, path string, names []string, add addfunc) {
	for i, name := range names {
		if member, known := InterfaceVRF(cfg, name); !known || member != vrf {
			add("%s.allow_inbound[%d]: interface %s does not belong to vrf %s", path, i, name, vrf)
		}
	}
}
