package vrflisten

import (
	"net/netip"
	"testing"
)

func TestSourcePicksTheAddressOfTheDialedFamily(t *testing.T) {
	sources := []netip.Addr{netip.MustParseAddr("2001:db8::2"), netip.MustParseAddr("192.0.2.2")}
	if source, ok := Source("tcp4", sources); !ok || source != netip.MustParseAddr("192.0.2.2") {
		t.Fatalf("tcp4 source = %v, %v", source, ok)
	}

	if source, ok := Source("tcp6", sources); !ok || source != netip.MustParseAddr("2001:db8::2") {
		t.Fatalf("tcp6 source = %v, %v", source, ok)
	}

	if _, ok := Source("tcp6", sources[1:]); ok {
		t.Fatal("no IPv6 source leaves the kernel's choice")
	}
}
