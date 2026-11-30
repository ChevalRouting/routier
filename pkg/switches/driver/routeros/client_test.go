package routeros

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"testing"
)

func TestNewClientDialsInsideTheVRF(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = ln.Close() }()

	plain := NewClient(ClientConfig{Host: "10.0.0.2"}).http.Transport.(*http.Transport)
	conn, err := plain.DialContext(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("a switch without a vrf dials normally: %v", err)
	}

	_ = conn.Close()

	bound := NewClient(ClientConfig{Host: "10.0.0.2", VRF: "missing-vrf"}).http.Transport.(*http.Transport)
	conn, err = bound.DialContext(context.Background(), "tcp", ln.Addr().String())
	if err == nil {
		_ = conn.Close()
		t.Fatal("a switch in a vrf must bind its connections to the vrf device")
	}

	if errors.Is(err, syscall.EPERM) {
		t.Skipf("SO_BINDTODEVICE requires CAP_NET_RAW on this kernel: %v", err)
	}
}
