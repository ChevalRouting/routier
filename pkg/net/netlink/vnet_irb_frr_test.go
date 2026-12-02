//go:build linux

package netlink

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

type irbNetns struct {
	name string
	fd   *os.File
}

type irbSite struct {
	ns     *irbNetns
	host   *irbNetns
	local  string
	hostIP string
	hostV6 string
	mac    string
	frr    string
}

type evpnVNI struct {
	VRF          string `json:"tenantVrf"`
	SVIInterface string `json:"sviInterface"`
}

func TestVNetIRBWithFRR(t *testing.T) {
	if os.Getenv("ROUTIER_TEST_FRR") != "1" {
		t.Skip("set ROUTIER_TEST_FRR=1 to run FRR against two netns VTEPs")
	}

	runtime.LockOSThread()
	original, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { leaveTestNetns(t, original) })
	prefix := fmt.Sprintf("rtirb%d", os.Getpid())
	r1 := &irbSite{ns: newIRBNetns(t, original, prefix+"r1"), host: newIRBNetns(t, original, prefix+"h1"), local: "192.0.2.10", hostIP: "10.20.0.10", hostV6: "fd20::10", mac: "02:00:00:00:01:10", frr: prefix + "r1"}
	r2 := &irbSite{ns: newIRBNetns(t, original, prefix+"r2"), host: newIRBNetns(t, original, prefix+"h2"), local: "192.0.2.20", hostIP: "10.20.0.20", hostV6: "fd20::20", mac: "02:00:00:00:02:20", frr: prefix + "r2"}
	enterIRBNetns(t, r1.ns)
	if err := vnl.LinkAdd(&vnl.Veth{LinkAttrs: vnl.LinkAttrs{Name: "underlay"}, PeerName: "underlay2"}); err != nil {
		t.Fatal(err)
	}

	moveIRBLink(t, "underlay2", r2.ns, "underlay")
	for _, site := range []*irbSite{r1, r2} {
		setupIRBSite(t, site)
	}

	for _, site := range []*irbSite{r1, r2} {
		startIRBFRR(t, site, peerOf(site, r1, r2))
	}

	for _, site := range []*irbSite{r1, r2} {
		enterIRBNetns(t, site.host)
		runIRB(t, "ping", "-c", "2", "-W", "1", "10.20.0.1")
		runIRB(t, "ping", "-6", "-c", "2", "-W", "1", "fd20::1")
	}

	vni := waitIRBVNI(t, r1)
	if vni.VRF != "infra" || vni.SVIInterface != "core" {
		t.Fatalf("vni 10100 maps to vrf %q svi %q", vni.VRF, vni.SVIInterface)
	}

	waitIRB(t, "local arp of h1 on r1", func() string { return vtysh(r1, "show evpn arp-cache vni 10100") }, r1.hostIP, "local")
	waitIRB(t, "type-2 of h1 on r2", func() string { return vtysh(r2, "show bgp l2vpn evpn route type macip") }, r1.mac+"]:[32]:["+r1.hostIP)
	waitIRB(t, "type-2 of h1 v6 on r2", func() string { return vtysh(r2, "show bgp l2vpn evpn route type macip") }, r1.mac+"]:[128]:["+r1.hostV6)
	enterIRBNetns(t, r1.ns)
	sviL3 := config.L3VNILinkName("infra")
	waitIRB(t, "host route of h2 on r1", func() string { return outputIRB("ip", "route", "show", "table", "100", r2.hostIP) }, "proto bgp", "dev "+sviL3)
	waitIRB(t, "host route of h2 v6 on r1", func() string { return outputIRB("ip", "-6", "route", "show", "table", "100", r2.hostV6) }, "proto bgp", "dev "+sviL3)
	if route := outputIRB("ip", "route", "get", "vrf", "infra", r2.hostIP); !strings.Contains(route, "dev "+sviL3) {
		t.Fatalf("routed traffic to h2 would be bridged: %s", route)
	}

	enterIRBNetns(t, r2.ns)
	waitIRB(t, "type-5 of the r1 service address on r2", func() string { return outputIRB("ip", "route", "show", "table", "100", "10.99.0.10") }, "proto bgp", "dev "+sviL3)
	enterIRBNetns(t, r1.ns)
	runIRB(t, "ip", "vrf", "exec", "infra", "ping", "-c", "3", "-W", "1", "-I", "10.99.0.10", r2.hostIP)
	if routes := vtysh(r2, "show bgp l2vpn evpn route type macip"); strings.Contains(routes, irbGatewayMAC) {
		t.Fatalf("the gateway mac crossed the fabric:\n%s", routes)
	}

	enterIRBNetns(t, r2.host)
	if replies := outputIRB("arping", "-c", "2", "-I", "client", "10.20.0.1"); !strings.Contains(replies, "Received 2 response(s)") {
		t.Fatalf("h2 got answers for the gateway from beyond its site:\n%s", replies)
	}

	enterIRBNetns(t, r2.ns)
	if fdb := outputIRB("bridge", "fdb", "show", "dev", config.VNetLinkName("fabric", "x")); strings.Contains(fdb, irbGatewayMAC) {
		t.Fatalf("r2 learned the gateway mac behind the fabric:\n%s", fdb)
	}

	if neigh := outputIRB("ip", "neigh", "show", "dev", "core", r1.hostIP); !strings.Contains(neigh, "extern_learn") {
		t.Fatalf("r2 resolved h1 itself instead of through evpn: %s", neigh)
	}
}

func newIRBNetns(t *testing.T, original *os.File, name string) *irbNetns {
	t.Helper()
	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		t.Skipf("network namespace requires CAP_SYS_ADMIN: %v", err)
	}

	fd, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = fd.Close() })
	if lo, err := vnl.LinkByName("lo"); err == nil {
		_ = vnl.LinkSetUp(lo)
	}

	if err := unix.Setns(int(original.Fd()), unix.CLONE_NEWNET); err != nil {
		t.Fatal(err)
	}

	return &irbNetns{name: name, fd: fd}
}

func enterIRBNetns(t *testing.T, ns *irbNetns) {
	t.Helper()
	if err := unix.Setns(int(ns.fd.Fd()), unix.CLONE_NEWNET); err != nil {
		t.Fatal(err)
	}
}

func moveIRBLink(t *testing.T, name string, ns *irbNetns, rename string) {
	t.Helper()
	link, err := vnl.LinkByName(name)
	if err != nil {
		t.Fatal(err)
	}

	if err := vnl.LinkSetNsFd(link, int(ns.fd.Fd())); err != nil {
		t.Fatal(err)
	}

	if rename == name {
		return
	}

	current, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = current.Close() }()
	enterIRBNetns(t, ns)
	moved, err := vnl.LinkByName(name)
	if err != nil {
		t.Fatal(err)
	}

	if err := vnl.LinkSetName(moved, rename); err != nil {
		t.Fatal(err)
	}

	if err := unix.Setns(int(current.Fd()), unix.CLONE_NEWNET); err != nil {
		t.Fatal(err)
	}
}

func setupIRBSite(t *testing.T, site *irbSite) {
	t.Helper()
	enterIRBNetns(t, site.ns)
	underlay, err := vnl.LinkByName("underlay")
	if err != nil {
		t.Fatal(err)
	}

	address, err := vnl.ParseAddr(site.local + "/24")
	if err != nil {
		t.Fatal(err)
	}

	if err := vnl.AddrAdd(underlay, address); err != nil {
		t.Fatal(err)
	}

	if err := vnl.LinkSetUp(underlay); err != nil {
		t.Fatal(err)
	}

	if err := vnl.LinkAdd(&vnl.Veth{LinkAttrs: vnl.LinkAttrs{Name: "tenant"}, PeerName: "client"}); err != nil {
		t.Fatal(err)
	}

	moveIRBLink(t, "client", site.host, "client")
	cfg := irbConfig(site.local, []string{"10.20.0.1/24", "fd20::1/64"})
	cfg.Hostname = site.ns.name
	cfg.Interfaces["svc"] = &config.Interface{Type: "dummy", Device: "svc", VRF: "infra", Addresses: []string{strings.Replace(site.local, "192.0.2", "10.99.0", 1) + "/32"}}
	applyIRBTestConfig(t, cfg)
	loadIRBAnycastTable(t, cfg)
	enterIRBNetns(t, site.host)
	runIRB(t, "ip", "link", "set", "client", "address", site.mac, "up")
	runIRB(t, "ip", "addr", "add", site.hostIP+"/24", "dev", "client")
	runIRB(t, "ip", "addr", "add", site.hostV6+"/64", "dev", "client", "nodad")
	runIRB(t, "ip", "route", "add", "default", "via", "10.20.0.1")
}

func loadIRBAnycastTable(t *testing.T, cfg *config.Config) {
	t.Helper()
	outputs, err := render.All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, output := range outputs {
		start := strings.Index(output.Content, "table bridge routier_anycast {")
		if start < 0 {
			continue
		}

		table := output.Content[start:]
		table = table[:strings.Index(table, "\n}\n")+3]
		cmd := exec.Command("nft", "-f", "-")
		cmd.Stdin = strings.NewReader(table)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("nft: %v: %s\n%s", err, out, table)
		}

		return
	}

	t.Fatal("no routier_anycast table rendered")
}

func peerOf(site, r1, r2 *irbSite) *irbSite {
	if site == r1 {
		return r2
	}

	return r1
}

func startIRBFRR(t *testing.T, site, peer *irbSite) {
	t.Helper()
	frr, err := user.Lookup("frr")
	if err != nil {
		t.Skipf("frr user missing: %v", err)
	}

	uid, _ := strconv.Atoi(frr.Uid)
	gid, _ := strconv.Atoi(frr.Gid)
	for _, dir := range []string{"/etc/frr/", "/var/run/frr/", "/var/lib/frr/", "/lib/frr/"} {
		path := dir + site.frr
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.Chown(path, uid, gid); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = os.RemoveAll(path) })
	}

	if err := os.WriteFile("/etc/frr/"+site.frr+"/vtysh.conf", nil, 0o644); err != nil {
		t.Fatal(err)
	}

	logs := t.TempDir()
	if err := os.Chmod(logs, 0o777); err != nil {
		t.Fatal(err)
	}

	enterIRBNetns(t, site.ns)
	for _, daemon := range []string{"mgmtd", "zebra", "bgpd"} {
		startIRBDaemon(t, site, logs, daemon)
	}

	conf := filepath.Join(logs, "frr.conf")
	if err := os.WriteFile(conf, []byte(irbFRRConfig(site, peer)), 0o644); err != nil {
		t.Fatal(err)
	}

	runIRB(t, "vtysh", "-N", site.frr, "-f", conf)
}

func startIRBDaemon(t *testing.T, site *irbSite, logs, daemon string) {
	t.Helper()
	logFile := filepath.Join(logs, daemon+".log")
	cmd := exec.Command("/usr/lib/frr/"+daemon, "-N", site.frr, "--log", "file:"+logFile)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { stopIRBDaemon(t, cmd, logFile) })
	for range 100 {
		if out, err := exec.Command("vtysh", "-N", site.frr, "-d", daemon, "-c", "show version").CombinedOutput(); err == nil && len(out) > 0 {
			return
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("%s did not start", daemon)
}

func stopIRBDaemon(t *testing.T, cmd *exec.Cmd, logFile string) {
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if t.Failed() {
		data, _ := os.ReadFile(logFile)
		t.Logf("%s:\n%s", logFile, data)
	}
}

func irbFRRConfig(site, peer *irbSite) string {
	return fmt.Sprintf(`vrf infra
 vni 5000
exit-vrf
router bgp 65000
 bgp router-id %[1]s
 no bgp default ipv4-unicast
 neighbor %[2]s remote-as 65000
 address-family l2vpn evpn
  neighbor %[2]s activate
  advertise-all-vni
 exit-address-family
exit
router bgp 65000 vrf infra
 bgp router-id %[1]s
 address-family ipv4 unicast
  redistribute connected
 exit-address-family
 address-family l2vpn evpn
  advertise ipv4 unicast
 exit-address-family
exit
`, site.local, peer.local)
}

func vtysh(site *irbSite, command string) string {
	out, _ := exec.Command("vtysh", "-N", site.frr, "-c", command).CombinedOutput()
	return string(out)
}

func waitIRBVNI(t *testing.T, site *irbSite) evpnVNI {
	t.Helper()
	var vni evpnVNI
	var out string
	for range 200 {
		out = vtysh(site, "show evpn vni 10100 json")
		if json.Unmarshal([]byte(out), &vni) == nil && vni.VRF == "infra" && vni.SVIInterface != "" {
			return vni
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Logf("show evpn vni 10100 json: %s", out)
	return vni
}

func waitIRB(t *testing.T, what string, read func() string, wants ...string) {
	t.Helper()
	var out string
	for range 300 {
		out = read()
		if containsAll(out, wants) {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("%s: missing %q in\n%s", what, wants, out)
}

func containsAll(s string, wants []string) bool {
	for _, want := range wants {
		if !strings.Contains(s, want) {
			return false
		}
	}

	return true
}

func runIRB(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
}

func outputIRB(name string, args ...string) string {
	out, _ := exec.Command(name, args...).CombinedOutput()
	return string(out)
}
