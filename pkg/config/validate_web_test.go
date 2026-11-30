package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"
)

var testCAPEM = selfSignedPEM()

func selfSignedPEM() string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}

	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test ca"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func webErrors(tls *WebTLS) []string {
	var messages []string
	add := func(msg string, args ...any) { messages = append(messages, fmt.Sprintf(msg, args...)) }
	cfg := &Config{Interfaces: map[string]*Interface{"wan": {Type: "ethernet"}}, Web: &Web{TLS: tls}}
	validateWeb(cfg, add)
	return messages
}

func TestValidateWebAcceptsGoodDefinitions(t *testing.T) {
	good := []*WebTLS{
		{},
		{CertFile: "custom.crt", KeyFile: "custom.key"},
		{ACME: &WebACME{Domains: []string{"rt1.example.net"}}},
		{ACME: &WebACME{Directory: "https://ca.internal/acme/directory", Domains: []string{"rt1.internal.example"}, CAPEM: testCAPEM, EABKID: "kid", EABKey: "c2VjcmV0", HTTPPort: 8081}},
	}
	for _, tls := range good {
		if errs := webErrors(tls); len(errs) != 0 {
			t.Fatalf("unexpected errors for %+v: %v", tls, errs)
		}
	}
}

func TestValidateWebReportsMistakes(t *testing.T) {
	cases := map[string]*WebTLS{
		"cert_file and key_file must be set together":           {CertFile: "custom.crt"},
		`web.tls.cert_file "../etc/shadow" must be a file name`: {CertFile: "../etc/shadow", KeyFile: "custom.key"},
		"set either cert_file and key_file or acme, not both":   {CertFile: "a.crt", KeyFile: "a.key", ACME: &WebACME{Domains: []string{"rt1.example.net"}}},
		"web.tls.acme.domains is required":                      {ACME: &WebACME{}},
		`"localhost" must be a fully qualified domain name`:     {ACME: &WebACME{Domains: []string{"localhost"}}},
		`"rt1.example.net" is duplicated`:                       {ACME: &WebACME{Domains: []string{"rt1.example.net", "RT1.example.net."}}},
		"web.tls.acme.directory must be an https URL":           {ACME: &WebACME{Directory: "http://ca", Domains: []string{"rt1.example.net"}}},
		"web.tls.acme.http_port must be between 1 and 65535":    {ACME: &WebACME{HTTPPort: 70000, Domains: []string{"rt1.example.net"}}},
		"eab_kid and eab_key must be set together":              {ACME: &WebACME{EABKID: "kid", Domains: []string{"rt1.example.net"}}},
		"web.tls.acme.eab_key must be base64url encoded":        {ACME: &WebACME{EABKID: "kid", EABKey: "not base64!", Domains: []string{"rt1.example.net"}}},
		`web.tls.acme.ca_pem must contain a PEM certificate`:    {ACME: &WebACME{CAPEM: "not a certificate", Domains: []string{"rt1.example.net"}}},
		`web.tls.acme.vrf "services" not found in vrfs`:        {ACME: &WebACME{VRF: "services", Domains: []string{"rt1.example.net"}}},
		"web.tls.acme.sources needs web.tls.acme.vrf":           {ACME: &WebACME{Sources: []string{"192.0.2.1"}, Domains: []string{"rt1.example.net"}}},
		`web.tls.acme.sources: "nope" is not an IP address`:     {ACME: &WebACME{Sources: []string{"nope"}, Domains: []string{"rt1.example.net"}}},
	}
	for want, tls := range cases {
		errs := strings.Join(webErrors(tls), "\n")
		if !strings.Contains(errs, want) {
			t.Errorf("want %q, got %q", want, errs)
		}
	}
}

func vrfListenerErrors(listeners ...WebVRFListener) []string {
	var messages []string
	add := func(msg string, args ...any) { messages = append(messages, fmt.Sprintf(msg, args...)) }
	cfg := &Config{
		VRFs: map[string]*VRFConfig{"infra": {Table: 100}, "other": {Table: 200}},
		Interfaces: map[string]*Interface{
			"wan":      {Type: "ethernet", Addresses: []string{"192.0.2.1/24"}},
			"api-core": {Type: "dummy", VRF: "infra", Addresses: []string{"192.0.2.10/32", "2001:db8:23::2/128"}},
		},
		Web: &Web{VRFListeners: listeners},
	}
	validateWeb(cfg, add)
	return messages
}

func TestValidateWebVRFListenersAcceptGoodDefinitions(t *testing.T) {
	good := [][]WebVRFListener{
		{{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"198.51.100.11/32", "198.51.100.128/25"}}},
		{{VRF: "infra", Address: "2001:db8:23::2", Port: 443, Allow: []string{"2001:db8:20::/48"}}},
		{
			{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"198.51.100.11/32"}},
			{VRF: "infra", Address: "192.0.2.10", Port: 8443, Allow: []string{"198.51.100.11/32"}},
		},
	}
	for _, listeners := range good {
		if errs := vrfListenerErrors(listeners...); len(errs) != 0 {
			t.Fatalf("unexpected errors for %+v: %v", listeners, errs)
		}
	}
}

func TestValidateWebVRFListenersReportMistakes(t *testing.T) {
	allow := []string{"198.51.100.11/32"}
	cases := map[string][]WebVRFListener{
		`web.vrf_listeners[0]: vrf "nope" not declared in vrfs`:                                    {{VRF: "nope", Address: "192.0.2.10", Port: 8080, Allow: allow}},
		"web.vrf_listeners[0]: port must be between 1 and 65535":                                   {{VRF: "infra", Address: "192.0.2.10", Allow: allow}},
		`web.vrf_listeners[0]: address "0.0.0.0" must be a unicast IP address`:                     {{VRF: "infra", Address: "0.0.0.0", Port: 8080, Allow: allow}},
		`web.vrf_listeners[0]: address "fe80::1" must be a unicast IP address`:                     {{VRF: "infra", Address: "fe80::1", Port: 8080, Allow: []string{"fe80::/64"}}},
		`web.vrf_listeners[0]: address "192.0.2.0/24" must be a unicast IP address`:              {{VRF: "infra", Address: "192.0.2.0/24", Port: 8080, Allow: allow}},
		"web.vrf_listeners[0]: address 192.0.2.1 is not an address of an interface in vrf infra": {{VRF: "infra", Address: "192.0.2.1", Port: 8080, Allow: allow}},
		"web.vrf_listeners[0]: address 192.0.2.10 is not an address of an interface in vrf other": {{VRF: "other", Address: "192.0.2.10", Port: 8080, Allow: allow}},
		"web.vrf_listeners[0]: allow must list at least one source prefix":                         {{VRF: "infra", Address: "192.0.2.10", Port: 8080}},
		`web.vrf_listeners[0]: allow "198.51.100.11" must be a CIDR prefix`:                         {{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"198.51.100.11"}}},
		"web.vrf_listeners[0]: allow 2001:db8::/32 is not the same address family as 192.0.2.10":  {{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"2001:db8::/32"}}},
		"web.vrf_listeners[1]: 192.0.2.10 port 8080 in vrf infra is duplicated": {
			{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: allow},
			{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: allow},
		},
	}
	for want, listeners := range cases {
		errs := strings.Join(vrfListenerErrors(listeners...), "\n")
		if !strings.Contains(errs, want) {
			t.Errorf("want %q, got %q", want, errs)
		}
	}
}

func TestValidateWebACMESourcesMustLiveInTheVRF(t *testing.T) {
	var messages []string
	add := func(msg string, args ...any) { messages = append(messages, fmt.Sprintf(msg, args...)) }
	cfg := &Config{
		VRFs: map[string]*VRFConfig{"services": {Table: 2310}},
		Interfaces: map[string]*Interface{
			"acme-common": {Type: "dummy", VRF: "services", Addresses: []string{"192.0.2.2/32", "2001:db8::2/128"}},
			"dum0":        {Type: "dummy", Addresses: []string{"192.0.2.9/32"}},
		},
		Web: &Web{TLS: &WebTLS{ACME: &WebACME{Domains: []string{"rt1.example.net"}, VRF: "services", Sources: []string{"192.0.2.2", "2001:db8::2", "192.0.2.9"}}}},
	}
	validateWeb(cfg, add)
	joined := strings.Join(messages, "\n")
	if len(messages) != 1 || !strings.Contains(joined, "192.0.2.9 is not an address of an interface in vrf services") {
		t.Fatalf("unexpected errors:\n%s", joined)
	}
}
