//go:build linux

package vrflisten

import (
	"context"
	"errors"
	"net"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func boundDevice(t *testing.T, ln net.Listener) string {
	t.Helper()
	raw, err := ln.(*net.TCPListener).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}

	var device string
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		device, sockErr = unix.GetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE)
	}); err != nil {
		t.Fatal(err)
	}

	if sockErr != nil {
		t.Fatal(sockErr)
	}

	return device
}

func TestDeviceControlBindsTheSocketToTheDevice(t *testing.T) {
	lc := net.ListenConfig{Control: DeviceControl("lo")}
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) {
		t.Skipf("SO_BINDTODEVICE requires CAP_NET_RAW on this kernel: %v", err)
	}

	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = ln.Close() }()
	if device := boundDevice(t, ln); device != "lo" {
		t.Fatalf("bound device = %q, want lo", device)
	}
}

func TestDeviceControlRejectsAMissingDevice(t *testing.T) {
	lc := net.ListenConfig{Control: DeviceControl("missing-vrf")}
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err == nil {
		_ = ln.Close()
		t.Fatal("binding to a missing device must fail")
	}
}

type testNamespace struct {
	original *os.File
}

func enterNamespace(t *testing.T) testNamespace {
	t.Helper()
	runtime.LockOSThread()
	original, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		runtime.UnlockOSThread()
		t.Fatal(err)
	}

	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		_ = original.Close()
		runtime.UnlockOSThread()
		t.Skipf("network namespace requires CAP_SYS_ADMIN: %v", err)
	}

	return testNamespace{original: original}
}

func (ns testNamespace) restore(t *testing.T) {
	defer runtime.UnlockOSThread()
	defer func() { _ = ns.original.Close() }()
	if err := unix.Setns(int(ns.original.Fd()), unix.CLONE_NEWNET); err != nil {
		t.Fatal(err)
	}
}

func setupVRF(t *testing.T) {
	t.Helper()
	lo, err := vnl.LinkByName("lo")
	if err != nil {
		t.Fatal(err)
	}

	vrf := &vnl.Vrf{LinkAttrs: vnl.LinkAttrs{Name: "infra"}, Table: 100}
	dummy := &vnl.Dummy{LinkAttrs: vnl.LinkAttrs{Name: "api-core"}}
	for _, link := range []vnl.Link{vrf, dummy} {
		if err := vnl.LinkAdd(link); err != nil {
			t.Skipf("create %s: %v", link.Attrs().Name, err)
		}
	}

	if err := vnl.LinkSetMaster(dummy, vrf); err != nil {
		t.Fatal(err)
	}

	address, err := vnl.ParseAddr("192.0.2.10/32")
	if err != nil {
		t.Fatal(err)
	}

	if err := vnl.AddrAdd(dummy, address); err != nil {
		t.Fatal(err)
	}

	for _, link := range []vnl.Link{lo, vrf, dummy} {
		if err := vnl.LinkSetUp(link); err != nil {
			t.Fatal(err)
		}
	}
}

func dial(device string, address string) error {
	dialer := net.Dialer{Timeout: time.Second}
	if device != "" {
		dialer.Control = DeviceControl(device)
	}

	conn, err := dialer.Dial("tcp", address)
	if err != nil {
		return err
	}

	return conn.Close()
}

func TestListenServesInsideTheVRFOnly(t *testing.T) {
	ns := enterNamespace(t)
	defer ns.restore(t)
	setupVRF(t)
	main, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = main.Close() }()
	port := main.Addr().(*net.TCPAddr).Port
	listener := config.WebVRFListener{VRF: "infra", Address: "192.0.2.10", Port: port, Allow: []string{"192.0.2.10/32"}}
	ln, err := Listen(context.Background(), listener)
	if err != nil {
		t.Fatalf("vrf listener beside the default-vrf listener on port %d: %v", port, err)
	}

	defer func() { _ = ln.Close() }()
	go acceptAll(ln)
	if device := boundDevice(t, ln); device != "infra" {
		t.Fatalf("bound device = %q, want infra", device)
	}

	if err := dial("infra", Address(listener)); err != nil {
		t.Fatalf("dial from the vrf: %v", err)
	}

	if err := dial("", Address(listener)); err == nil {
		t.Fatal("the vrf listener must not be reachable from the default vrf")
	}
}

func acceptAll(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}

		_ = conn.Close()
	}
}
