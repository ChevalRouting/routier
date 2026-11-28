package config

import (
	"fmt"
	"strings"
	"testing"
)

func proxyNeighborErrors(iface *Interface) []string {
	var errors []string
	add := func(format string, args ...any) { errors = append(errors, fmt.Sprintf(format, args...)) }
	validateProxyNeighbors("services-site-a", iface, add)
	return errors
}

func TestProxyNeighborsAcceptAddresses(t *testing.T) {
	iface := &Interface{Type: "vnet", VRF: "services", ProxyNeighbors: []string{"10.250.1.2", "2001:db8:250:1::2"}}
	if errs := proxyNeighborErrors(iface); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

func TestProxyNeighborsRejectInvalidEntries(t *testing.T) {
	iface := &Interface{ProxyNeighbors: []string{"10.250.1.0/28", "ff02::1", "::", "2001:db8::2", "2001:db8:0::2"}}
	errs := proxyNeighborErrors(iface)
	if len(errs) != 4 {
		t.Fatalf("errors = %v", errs)
	}

	for i, want := range []string{"[0]", "[1]", "[2]", "duplicate"} {
		if !strings.Contains(errs[i], want) {
			t.Fatalf("error %d = %q, want %q", i, errs[i], want)
		}
	}
}

func TestProxyNeighborsRejectTransport(t *testing.T) {
	errs := proxyNeighborErrors(&Interface{Type: "vxlan-bridge", ProxyNeighbors: []string{"10.0.0.1"}})
	if len(errs) != 1 || !strings.Contains(errs[0], "vxlan-bridge") {
		t.Fatalf("errors = %v", errs)
	}
}
