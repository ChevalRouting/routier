package config

import (
	"slices"
	"testing"
)

const testPackageKey = `-----BEGIN PUBLIC KEY-----
MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAETmbsFSq2xCI+mNLOEl+BR4kDOeG1
MzkW4M+Xq/TJKrHVnEimAK8RmbNZ1wzcv25S1+M5jYwBhrW8QVWnBUjjqQ==
-----END PUBLIC KEY-----
`

func TestValidatePackages(t *testing.T) {
	cfg := &Config{
		VRFs: map[string]*VRFConfig{"mgmt": {}},
		Packages: &PackagesConfig{
			VRF:     "blue",
			Proxy:   "socks5://proxy.example.net:1080",
			Timeout: -1,
			Keys:    map[string]string{"../evil": "not a key", "local.rsa.pub": "x"},
			Repositories: &PackageRepositories{
				Mirror:  "ftp://mirror.example.net/alpine",
				Alpine:  []string{"main", "testing"},
				Routier: &RoutierRepository{URL: "routier.example.net/repo", Channel: "beta"},
				Extra:   []string{"@local https://packages.example.net/repo", "@a @b https://x.example.net", "relative/path", "https:///nohost"},
			},
		},
	}

	errs := Validate(cfg, false)
	for _, want := range []string{
		`packages.vrf: vrf "blue" not declared in vrfs`,
		"packages.proxy must be an http or https URL",
		"packages.timeout must be a positive number of seconds",
		"packages.keys.../evil: name must be a file name",
		"packages.keys.../evil must be a PEM public key",
		"packages.keys.local.rsa.pub: name must be a file name",
		"packages.repositories.mirror must be an http or https URL",
		`packages.repositories.alpine[1] "testing" must be main or community`,
		"packages.repositories.routier.url must be an http or https URL",
		"packages.repositories.routier.channel must be nightly, stable or none",
		"packages.repositories.extra[1]",
		"packages.repositories.extra[2]",
		"packages.repositories.extra[3]",
	} {
		if !hasErr(errs, want) {
			t.Errorf("missing %q in %v", want, errs)
		}
	}

	if hasErr(errs, "packages.repositories.extra[0]") {
		t.Errorf("tagged extra repository rejected: %v", errs)
	}
}

func TestValidPackagesConfig(t *testing.T) {
	cfg := &Config{
		VRFs: map[string]*VRFConfig{"mgmt": {}},
		Packages: &PackagesConfig{
			VRF:          "mgmt",
			Proxy:        "http://proxy.example.net:3128",
			Timeout:      120,
			Cache:        true,
			Keys:         map[string]string{"builder@example.net-6165ee59": testPackageKey},
			Repositories: &PackageRepositories{Routier: &RoutierRepository{Channel: "stable"}, Extra: []string{"/var/lib/packages", "file:///srv/repo"}},
		},
	}

	for _, err := range Validate(cfg, false) {
		if hasErr([]error{err}, "packages") {
			t.Errorf("unexpected error %v", err)
		}
	}
}

func TestPackageRepositoryLines(t *testing.T) {
	got := (&PackageRepositories{}).Lines("v3.24")
	want := []string{
		"https://dl-cdn.alpinelinux.org/alpine/v3.24/main",
		"https://dl-cdn.alpinelinux.org/alpine/v3.24/community",
		"https://routier.chevalrouting.org/repo/v3.24/nightly",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("default lines %q", got)
	}

	repos := &PackageRepositories{
		Mirror:  "https://mirror.example.net/alpine/",
		Alpine:  []string{"main"},
		Testing: true,
		Routier: &RoutierRepository{Channel: RoutierChannelNone},
		Extra:   []string{"@local   https://packages.example.net/repo"},
	}
	got = repos.Lines("v3.25")
	want = []string{
		"https://mirror.example.net/alpine/v3.25/main",
		"@testing https://mirror.example.net/alpine/edge/testing",
		"@local https://packages.example.net/repo",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("custom lines %q", got)
	}
}
