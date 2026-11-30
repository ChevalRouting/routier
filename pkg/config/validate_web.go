package config

import (
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

var webTLSFilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

var webTLSDomainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

func (a *WebACME) NormalizedDomains() []string {
	domains := make([]string, 0, len(a.Domains))
	for _, domain := range a.Domains {
		domains = append(domains, NormalizeDomain(domain))
	}

	return domains
}

func ValidWebTLSFileName(name string) bool {
	return webTLSFilePattern.MatchString(name)
}

func NormalizeDomain(domain string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
}

func validateWeb(cfg *Config, add addfunc) {
	if cfg.Web == nil {
		return
	}

	validateWebVRFListeners(cfg, add)
	if cfg.Web.TLS == nil {
		return
	}

	t := cfg.Web.TLS
	if (t.CertFile == "") != (t.KeyFile == "") {
		add("web.tls: cert_file and key_file must be set together")
	}

	for field, name := range map[string]string{"cert_file": t.CertFile, "key_file": t.KeyFile} {
		if name != "" && !webTLSFilePattern.MatchString(name) {
			add("web.tls.%s %q must be a file name in /var/lib/routier/tls, without a directory", field, name)
		}
	}

	if t.ACME != nil && t.CertFile != "" {
		add("web.tls: set either cert_file and key_file or acme, not both")
	}

	if t.ACME != nil {
		validateWebACME(cfg, t.ACME, add)
	}
}

func validateWebACME(cfg *Config, a *WebACME, add addfunc) {
	if len(a.Domains) == 0 {
		add("web.tls.acme.domains is required")
	}

	seen := map[string]bool{}
	for _, domain := range a.NormalizedDomains() {
		if !webTLSDomainPattern.MatchString(domain) {
			add("web.tls.acme.domains: %q must be a fully qualified domain name", domain)
		}

		if seen[domain] {
			add("web.tls.acme.domains: %q is duplicated", domain)
		}

		seen[domain] = true
	}

	if a.Directory != "" && !strings.HasPrefix(a.Directory, "https://") {
		add("web.tls.acme.directory must be an https URL")
	}

	if a.HTTPPort != 0 && !isValidPort(a.HTTPPort) {
		add("web.tls.acme.http_port must be between 1 and 65535")
	}

	if a.CAPEM != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(a.CAPEM)) {
		add("web.tls.acme.ca_pem must contain a PEM certificate")
	}

	if (a.EABKID == "") != (a.EABKey == "") {
		add("web.tls.acme: eab_kid and eab_key must be set together")
	}

	if a.VRF != "" && cfg.VRFs[a.VRF] == nil {
		add("web.tls.acme.vrf %q not found in vrfs", a.VRF)
	}

	if len(a.Sources) > 0 && a.VRF == "" {
		add("web.tls.acme.sources needs web.tls.acme.vrf")
	}

	for _, source := range a.Sources {
		address, err := netip.ParseAddr(source)
		if err != nil {
			add("web.tls.acme.sources: %q is not an IP address", source)
		} else if a.VRF != "" && !vrfHasAddress(cfg, a.VRF, address) {
			add("web.tls.acme.sources: %s is not an address of an interface in vrf %s", source, a.VRF)
		}
	}

	if _, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(a.EABKey, "=")); a.EABKey != "" && err != nil {
		add("web.tls.acme.eab_key must be base64url encoded")
	}
}

func validateWebVRFListeners(cfg *Config, add addfunc) {
	seen := map[string]bool{}
	for index, listener := range cfg.Web.VRFListeners {
		field := fmt.Sprintf("web.vrf_listeners[%d]", index)
		if cfg.VRFs[listener.VRF] == nil {
			add("%s: vrf %q not declared in vrfs", field, listener.VRF)
		}

		if !isValidPort(listener.Port) {
			add("%s: port must be between 1 and 65535", field)
		}

		address, ok := webListenerAddress(listener.Address)
		if !ok {
			add("%s: address %q must be a unicast IP address", field, listener.Address)
		} else if cfg.VRFs[listener.VRF] != nil && !vrfHasAddress(cfg, listener.VRF, address) {
			add("%s: address %s is not an address of an interface in vrf %s", field, address, listener.VRF)
		}

		validateWebVRFAllow(field, listener.Allow, address, ok, add)
		key := fmt.Sprintf("%s|%s|%d", listener.VRF, address, listener.Port)
		if ok && seen[key] {
			add("%s: %s port %d in vrf %s is duplicated", field, address, listener.Port, listener.VRF)
		}

		seen[key] = true
	}
}

func validateWebVRFAllow(field string, allow []string, address netip.Addr, known bool, add addfunc) {
	if len(allow) == 0 {
		add("%s: allow must list at least one source prefix", field)
	}

	for _, source := range allow {
		prefix, err := netip.ParsePrefix(source)
		if err != nil || prefix.Addr().Zone() != "" || prefix.Addr().Is4In6() {
			add("%s: allow %q must be a CIDR prefix", field, source)
			continue
		}

		if known && prefix.Addr().Is4() != address.Is4() {
			add("%s: allow %s is not the same address family as %s", field, source, address)
		}
	}
}

func webListenerAddress(value string) (netip.Addr, bool) {
	address, err := netip.ParseAddr(value)
	if err != nil || address.Zone() != "" || address.Is4In6() {
		return netip.Addr{}, false
	}

	return address, address.IsGlobalUnicast()
}

func vrfHasAddress(cfg *Config, vrf string, address netip.Addr) bool {
	for _, iface := range cfg.Interfaces {
		if iface == nil || iface.VRF != vrf {
			continue
		}

		for _, value := range iface.Addresses {
			prefix, err := netip.ParsePrefix(value)
			if err == nil && prefix.Addr() == address {
				return true
			}
		}
	}

	return false
}
