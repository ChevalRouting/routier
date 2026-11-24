package config

import "slices"

var conntrackdModules = []string{"nf_conntrack", "nf_conntrack_netlink"}

func (cfg *Config) KernelModules() []string {
	modules := slices.Clone(cfg.BootModules)
	if cfg.HA == nil || cfg.HA.Conntrackd == nil {
		return modules
	}

	for _, module := range conntrackdModules {
		if !slices.Contains(modules, module) {
			modules = append(modules, module)
		}
	}

	return modules
}
