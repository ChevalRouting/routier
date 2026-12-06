package config

func (v *SSHVRF) Settings() *SSH {
	return &SSH{
		Port:                v.Port,
		PermitRootLogin:     v.PermitRootLogin,
		PasswordAuth:        v.PasswordAuth,
		PubkeyAuth:          v.PubkeyAuth,
		AllowTcpForwarding:  v.AllowTcpForwarding,
		X11Forwarding:       v.X11Forwarding,
		MaxAuthTries:        v.MaxAuthTries,
		LoginGraceTime:      v.LoginGraceTime,
		ClientAliveInterval: v.ClientAliveInterval,
		ClientAliveCountMax: v.ClientAliveCountMax,
		AllowUsers:          v.AllowUsers,
		AllowGroups:         v.AllowGroups,
		Banner:              v.Banner,
	}
}

func (s *SSH) WithVRF(v *SSHVRF) *SSH {
	merged := *s
	merged.VRFs = nil
	o := v.Settings()
	merged.Port = firstInt(o.Port, merged.Port)
	merged.PermitRootLogin = firstString(o.PermitRootLogin, merged.PermitRootLogin)
	merged.PasswordAuth = firstString(o.PasswordAuth, merged.PasswordAuth)
	merged.PubkeyAuth = firstString(o.PubkeyAuth, merged.PubkeyAuth)
	merged.AllowTcpForwarding = firstString(o.AllowTcpForwarding, merged.AllowTcpForwarding)
	merged.X11Forwarding = firstString(o.X11Forwarding, merged.X11Forwarding)
	merged.MaxAuthTries = firstInt(o.MaxAuthTries, merged.MaxAuthTries)
	merged.LoginGraceTime = firstInt(o.LoginGraceTime, merged.LoginGraceTime)
	merged.ClientAliveInterval = firstInt(o.ClientAliveInterval, merged.ClientAliveInterval)
	merged.ClientAliveCountMax = firstInt(o.ClientAliveCountMax, merged.ClientAliveCountMax)
	merged.Banner = firstString(o.Banner, merged.Banner)
	if len(o.AllowUsers) > 0 {
		merged.AllowUsers = o.AllowUsers
	}

	if len(o.AllowGroups) > 0 {
		merged.AllowGroups = o.AllowGroups
	}

	return &merged
}

func firstString(override, base string) string {
	if override != "" {
		return override
	}

	return base
}

func firstInt(override, base int) int {
	if override != 0 {
		return override
	}

	return base
}

func validateSSHVRFs(cfg *Config, s *SSH, add addfunc) {
	for name, instance := range s.VRFs {
		if name == "." || name == ".." || !isValidIfname(name) || isReservedIfname(name) || cfg.VRFs[name] == nil {
			add("ssh.vrfs.%s: VRF does not exist", name)
			continue
		}

		if instance == nil {
			add("ssh.vrfs.%s: instance is required", name)
			continue
		}

		validateSSHSettings("ssh.vrfs."+name, instance.Settings(), add)
		for _, iface := range instance.AllowInbound {
			if cfg.Interfaces[iface] == nil || cfg.Interfaces[iface].VRF != name {
				add("ssh.vrfs.%s: inbound interface %s does not belong to the VRF", name, iface)
			}
		}

		for _, listen := range instance.Listen {
			addresses, err := ResolveListen(cfg, listen)
			if err != nil {
				add("ssh.vrfs.%s: listen %v", name, err)
				continue
			}

			for _, address := range addresses {
				if !vrfAddress(cfg, name, address) {
					add("ssh.vrfs.%s: listen address %s does not belong to the VRF", name, address)
				}
			}
		}
	}
}
