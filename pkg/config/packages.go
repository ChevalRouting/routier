package config

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	DefaultAlpineMirror = "https://dl-cdn.alpinelinux.org/alpine"
	DefaultRoutierRepo  = "https://routier.chevalrouting.org/repo"

	RoutierChannelNightly = "nightly"
	RoutierChannelStable  = "stable"
	RoutierChannelNone    = "none"
)

var (
	alpineComponents     = []string{"main", "community"}
	packageKeyPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@._+-]{0,127}$`)
	repositoryTagPattern = regexp.MustCompile(`^@[A-Za-z0-9][A-Za-z0-9_-]*$`)
)

func (p *PackagesConfig) APKVRF() string {
	if p == nil {
		return ""
	}

	return p.VRF
}

func (p *PackagesConfig) APKProxy() string {
	if p == nil {
		return ""
	}

	return p.Proxy
}

func (r *PackageRepositories) MirrorOrDefault() string {
	if r.Mirror == "" {
		return DefaultAlpineMirror
	}

	return strings.TrimRight(r.Mirror, "/")
}

func (r *PackageRepositories) AlpineOrDefault() []string {
	if len(r.Alpine) == 0 {
		return alpineComponents
	}

	return r.Alpine
}

func (r *PackageRepositories) RoutierURL() string {
	if r.Routier == nil || r.Routier.URL == "" {
		return DefaultRoutierRepo
	}

	return strings.TrimRight(r.Routier.URL, "/")
}

func (r *PackageRepositories) RoutierChannel() string {
	if r.Routier == nil || r.Routier.Channel == "" {
		return RoutierChannelNightly
	}

	return r.Routier.Channel
}

func (r *PackageRepositories) Lines(branch string) []string {
	mirror := r.MirrorOrDefault()
	var lines []string
	for _, component := range r.AlpineOrDefault() {
		lines = append(lines, mirror+"/"+branch+"/"+component)
	}

	if r.Testing {
		lines = append(lines, "@testing "+mirror+"/edge/testing")
	}

	if channel := r.RoutierChannel(); channel != RoutierChannelNone {
		lines = append(lines, r.RoutierURL()+"/"+branch+"/"+channel)
	}

	for _, extra := range r.Extra {
		lines = append(lines, strings.Join(strings.Fields(extra), " "))
	}

	return lines
}

func PackageKeyFile(name string) string {
	return name + ".rsa.pub"
}

func validatePackages(cfg *Config, add addfunc) {
	p := cfg.Packages
	if p == nil {
		return
	}

	if p.VRF != "" && cfg.VRFs[p.VRF] == nil {
		add("packages.vrf: vrf %q not declared in vrfs", p.VRF)
	}

	if p.Proxy != "" && !isHTTPURL(p.Proxy) {
		add("packages.proxy must be an http or https URL")
	}

	if p.Timeout < 0 {
		add("packages.timeout must be a positive number of seconds")
	}

	for name, key := range p.Keys {
		validatePackageKey(name, key, add)
	}

	validatePackageRepositories(p.Repositories, add)
}

func validatePackageKey(name, key string, add addfunc) {
	if !packageKeyPattern.MatchString(name) || strings.HasSuffix(name, ".pub") {
		add("packages.keys.%s: name must be a file name without a directory or the .rsa.pub suffix", name)
	}

	block, _ := pem.Decode([]byte(key))
	if block == nil || block.Type != "PUBLIC KEY" {
		add("packages.keys.%s must be a PEM public key", name)
		return
	}

	if _, err := x509.ParsePKIXPublicKey(block.Bytes); err != nil {
		add("packages.keys.%s: %v", name, err)
	}
}

func validatePackageRepositories(r *PackageRepositories, add addfunc) {
	if r == nil {
		return
	}

	if r.Mirror != "" && !isHTTPURL(r.Mirror) {
		add("packages.repositories.mirror must be an http or https URL")
	}

	for i, component := range r.Alpine {
		if !slices.Contains(alpineComponents, component) {
			add("packages.repositories.alpine[%d] %q must be main or community", i, component)
		}
	}

	if r.Routier != nil {
		if r.Routier.URL != "" && !isHTTPURL(r.Routier.URL) {
			add("packages.repositories.routier.url must be an http or https URL")
		}

		switch r.Routier.Channel {
		case "", RoutierChannelNightly, RoutierChannelStable, RoutierChannelNone:
		default:
			add("packages.repositories.routier.channel must be nightly, stable or none")
		}
	}

	for i, extra := range r.Extra {
		if err := checkExtraRepository(extra); err != nil {
			add("packages.repositories.extra[%d]: %v", i, err)
		}
	}
}

func checkExtraRepository(line string) error {
	fields := strings.Fields(line)
	if len(fields) == 2 && repositoryTagPattern.MatchString(fields[0]) {
		fields = fields[1:]
	}

	if len(fields) != 1 {
		return fmt.Errorf("%q must be a repository URL, optionally preceded by an @tag", line)
	}

	location := fields[0]
	if strings.HasPrefix(location, "/") {
		return nil
	}

	u, err := url.Parse(location)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "file") || (u.Scheme != "file" && u.Host == "") {
		return fmt.Errorf("%q must be an http, https or file URL, or an absolute path", location)
	}

	return nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
