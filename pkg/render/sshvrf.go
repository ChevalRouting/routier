package render

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
)

const (
	SSHVRFRoot     = "/etc/ssh/vrfs"
	sshConfName    = "ssh/sshd_config"
	sshVRFNamePfx  = "ssh/vrfs/"
	sshVRFConfBase = "sshd_config"
)

var sshHostKeys = []string{"/etc/ssh/ssh_host_rsa_key", "/etc/ssh/ssh_host_ecdsa_key", "/etc/ssh/ssh_host_ed25519_key"}

func SSHVRFDirectory(name string) string { return filepath.Join(SSHVRFRoot, name) }

func SSHVRFConfigPath(name string) string {
	return filepath.Join(SSHVRFDirectory(name), sshVRFConfBase)
}

func sshVRFOutputName(name string) string { return sshVRFNamePfx + name + "/" + sshVRFConfBase }

func sshVRFNameForDest(dest string) string {
	if !strings.HasPrefix(dest, SSHVRFRoot+"/") || filepath.Base(dest) != sshVRFConfBase {
		return ""
	}

	name := filepath.Base(filepath.Dir(dest))
	if filepath.Join(SSHVRFRoot, name, sshVRFConfBase) != dest {
		return ""
	}

	return sshVRFOutputName(name)
}

func EnabledSSHVRFs(cfg *config.Config) []string {
	if cfg == nil || cfg.SSH == nil {
		return nil
	}

	names := []string{}
	for name, instance := range cfg.SSH.VRFs {
		if instance != nil && instance.Enabled {
			names = append(names, name)
		}
	}

	sort.Strings(names)
	return names
}

func renderSSHVRFs(cfg *config.Config, raw string) ([]Output, error) {
	out := []Output{}
	for _, name := range EnabledSSHVRFs(cfg) {
		content, err := renderSSHVRF(cfg, name, raw)
		if err != nil {
			return nil, fmt.Errorf("ssh in VRF %s: %w", name, err)
		}

		out = append(out, Output{Name: sshVRFOutputName(name), Dest: SSHVRFConfigPath(name), Content: content})
	}

	return out, nil
}

func renderSSHVRF(cfg *config.Config, name, raw string) (string, error) {
	instance := cfg.SSH.VRFs[name]
	local := *cfg
	local.SSH = cfg.SSH.WithVRF(instance)
	data := TemplateData{Config: &local}
	tpl, err := template.New(sshConfName).Funcs(templateFuncs(data)).Parse(raw)
	if err != nil {
		return "", err
	}

	var settings bytes.Buffer
	if err := tpl.Execute(&settings, data); err != nil {
		return "", err
	}

	lines := []string{"# routier: sshd in VRF " + name}
	for _, address := range sshVRFListenAddresses(cfg, instance) {
		lines = append(lines, "ListenAddress "+address)
	}

	lines = append(lines, "PidFile "+filepath.Join(SSHVRFDirectory(name), "run/sshd.pid"))
	for _, key := range sshHostKeys {
		lines = append(lines, "HostKey "+key)
	}

	lines = append(lines, "AuthorizedKeysFile .ssh/authorized_keys", "Subsystem sftp internal-sftp")
	return strings.Join(lines, "\n") + "\n" + settings.String(), nil
}

func sshVRFListenAddresses(cfg *config.Config, instance *config.SSHVRF) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, entry := range instance.Listen {
		addresses, err := config.ResolveListen(cfg, entry)
		if err != nil {
			log.Warn().Err(err).Str("listen", entry).Msg("ssh: skipping unresolvable listen address")
			continue
		}

		for _, address := range addresses {
			if !seen[address] {
				seen[address] = true
				out = append(out, address)
			}
		}
	}

	sortIPStrings(out)
	return out
}

func sshVRFAutoRules(cfg *config.Config) []string {
	rules := []string{}
	for _, name := range EnabledSSHVRFs(cfg) {
		instance := cfg.SSH.VRFs[name]
		if instance.DisableAutoRules {
			continue
		}

		port := cfg.SSH.WithVRF(instance).Port
		if port == 0 {
			port = 22
		}

		match := fmt.Sprintf("tcp dport %d accept comment %q", port, "routier: SSH in VRF "+name)
		for _, iface := range instance.AllowInbound {
			rules = append(rules, sshVRFAllow(cfg, name, iface, match)...)
		}
	}

	sort.Strings(rules)
	return rules
}

func sshVRFAllow(cfg *config.Config, vrf, iface, match string) []string {
	addresses, known := scopedAddresses(cfg, iface)
	if !known {
		log.Warn().Str("interface", iface).Msg("ssh allow_inbound: unknown interface, no firewall rule emitted")
		return nil
	}

	san := sanitizeNftName(iface)
	v4, v6 := addressFamilies(addresses)
	out := []string{}
	if v4 {
		out = append(out, fmt.Sprintf("iifname %q ip saddr $%s_network %s", vrf, san, match))
	}

	if v6 {
		out = append(out, fmt.Sprintf("iifname %q ip6 saddr $%s_network6 %s", vrf, san, match))
	}

	if len(out) == 0 {
		out = append(out, fmt.Sprintf("iifname %q %s", vrf, match))
	}

	return out
}
