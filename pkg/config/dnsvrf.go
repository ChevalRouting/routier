package config

import (
	"fmt"
	"net/netip"
	"strings"
)

func validateDNSVRFs(cfg *Config, server *DNSServer, add addfunc) {
	for name, instance := range server.VRFs {
		if name == "." || name == ".." || !isValidIfname(name) || isReservedIfname(name) || cfg.VRFs[name] == nil {
			add("dns.server.vrfs.%s: VRF does not exist", name)
			continue
		}

		if instance == nil {
			add("dns.server.vrfs.%s: resolver is required", name)
			continue
		}

		if len(instance.VRFs) > 0 {
			add("dns.server.vrfs.%s: nested resolvers are not supported", name)
			continue
		}

		for _, iface := range instance.AllowInbound {
			if cfg.Interfaces[iface] == nil || cfg.Interfaces[iface].VRF != name {
				add("dns.server.vrfs.%s: inbound interface %s does not belong to the VRF", name, iface)
			}
		}

		validateDNSMirror(cfg.DNS.Server, name, instance, add)

		local := *cfg
		local.DNS = &DNS{Server: DNSVRFServer(cfg, name)}
		local.DHCP = nil
		validateDNSServer(&local, dnsVRFErrors(name, add))
		for _, listen := range instance.Listen {
			addresses, err := ResolveListen(cfg, listen)
			if err != nil {
				continue
			}

			for _, address := range addresses {
				if !vrfAddress(cfg, name, address) {
					add("dns.server.vrfs.%s: listen address %s does not belong to the VRF", name, address)
				}
			}
		}
	}
}

func validateDNSMirror(main *DNSServer, name string, instance *DNSServer, add addfunc) {
	if !instance.MirrorZones {
		if len(instance.MirrorPrimaries) > 0 || len(instance.MirrorSecondaries) > 0 || instance.MirrorSource != "" {
			add("dns.server.vrfs.%s: mirror_primaries, mirror_secondaries and mirror_source need mirror_zones", name)
		}

		return
	}

	if instance.MirrorSource != "" {
		if _, err := netip.ParseAddr(instance.MirrorSource); err != nil {
			add("dns.server.vrfs.%s: mirror_source %s is not an IP address", name, instance.MirrorSource)
		}
	}

	for _, zone := range main.Zones {
		if len(zone.Primaries) > 0 && len(instance.MirrorPrimaries) == 0 {
			add("dns.server.vrfs.%s: mirror_primaries is required to mirror the secondary zone %s", name, zone.Name)
			return
		}
	}
}

func DNSVRFServer(cfg *Config, name string) *DNSServer {
	if cfg.DNS == nil || cfg.DNS.Server == nil {
		return nil
	}

	instance := cfg.DNS.Server.VRFs[name]
	if instance == nil || !instance.MirrorZones {
		return instance
	}

	mirrored := *instance
	mirrored.Zones = append(mirrorZones(cfg.DNS.Server.Zones, instance), instance.Zones...)
	return &mirrored
}

func mirrorZones(zones []DNSZone, instance *DNSServer) []DNSZone {
	own := map[string]bool{}
	for _, zone := range instance.Zones {
		own[zone.Name] = true
	}

	source, err := netip.ParseAddr(instance.MirrorSource)
	v6 := err == nil && source.Is6()

	var out []DNSZone
	for _, zone := range zones {
		if own[zone.Name] {
			continue
		}

		zone.NotifySource, zone.NotifySourceV6 = "", ""
		zone.TransferSource, zone.TransferSourceV6 = "", ""
		if len(zone.Primaries) > 0 {
			zone.Primaries = instance.MirrorPrimaries
			zone.TransferSource, zone.TransferSourceV6 = splitSource(instance.MirrorSource, v6)
		} else {
			zone.Secondaries = instance.MirrorSecondaries
			zone.NotifySource, zone.NotifySourceV6 = splitSource(instance.MirrorSource, v6)
		}

		out = append(out, zone)
	}

	return out
}

func splitSource(source string, v6 bool) (string, string) {
	if v6 {
		return "", source
	}

	return source, ""
}

func dnsVRFErrors(name string, add addfunc) addfunc {
	return func(format string, args ...any) {
		add("%s", strings.Replace(fmt.Sprintf(format, args...), "dns.server", "dns.server.vrfs."+name, 1))
	}
}

func vrfAddress(cfg *Config, name, address string) bool {
	for _, iface := range cfg.Interfaces {
		if iface.VRF != name {
			continue
		}

		for _, value := range iface.Addresses {
			prefix, err := netip.ParsePrefix(value)
			if err == nil && prefix.Addr().String() == address {
				return true
			}
		}
	}

	return false
}
