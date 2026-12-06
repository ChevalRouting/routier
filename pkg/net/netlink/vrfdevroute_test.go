//go:build linux

package netlink

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const turnaroundDefines = `define core_prefixes = 10.1.0.0/24
define core_prefixes6 = 2001:db8:c::/64`

const turnaroundForward = `ip daddr 198.51.100.1 icmp type echo-request counter comment "forward passes"
ct state established,related accept
iifname $wan_interfaces oifname $vrf_customers_interfaces accept
iifname $vrf_infra_interfaces oifname $vrf_interco_interfaces accept
iifname $vrf_customers_interfaces oifname $vrf_interco_interfaces ip6 daddr != $core_prefixes6 accept
iifname $vrf_customers_interfaces oifname $vrf_interco_interfaces ip6 daddr 2001:db8:c::10 tcp dport 22 accept`

var forwardPasses = regexp.MustCompile(`counter packets (\d+) bytes \d+ comment "forward passes"`)

type turnaroundLab struct {
	router   *irbNetns
	core     *irbNetns
	customer *irbNetns
	internet *irbNetns
}

type turnaroundHost struct {
	ns      *irbNetns
	link    string
	address []string
	gateway []string
}

func TestVRFDeviceRoutesTurnaround(t *testing.T) {
	for _, tool := range []string{"ip", "nft", "ping", "sysctl", "conntrack"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required for the vrf turnaround lab", tool)
		}
	}

	lab := newTurnaroundLab(t)
	cfg := turnaroundConfig()
	enterIRBNetns(t, lab.router)
	for range 2 {
		applyTurnaround(t, cfg)
	}

	loadTurnaroundFirewall(t, cfg)
	expectPing(t, lab.core, "2001:db8:a::10", true)
	expectPing(t, lab.core, "198.51.100.1", true)
	expectPing(t, lab.core, "2001:db8:f::1", true)
	expectPing(t, lab.internet, "2001:db8:a::10", true)
	expectPing(t, lab.customer, "2001:db8:f::1", true)
	expectPing(t, lab.customer, "2001:db8:c::10", false)
	expectTCP(t, lab, 22, true)
	expectTCP(t, lab, 80, false)

	enterIRBNetns(t, lab.router)
	assertSingleForwardPass(t)
	assertConntrack(t, []string{"-p", "tcp", "--dport", "22", "-d", "2001:db8:c::10", "--status", "ASSURED"}, 1, "")
	assertConntrack(t, []string{"-p", "icmp", "-d", "198.51.100.1"}, 1, "dst=198.51.100.2")
	assertNoCustomerRoute(t, cfg.VRFs["infra"].Table)
	assertDefaultThroughVRF(t, cfg.VRFs["infra"].Table, "interco", true)

	cfg.Routing.VRFs["infra"].Static = nil
	applyTurnaround(t, cfg)
	assertDefaultThroughVRF(t, cfg.VRFs["infra"].Table, "interco", false)
}

func turnaroundConfig() *config.Config {
	return &config.Config{
		Hostname: "turnaround-lab",
		Interfaces: map[string]*config.Interface{
			"core":     {Select: "core0", Device: "core0", VRF: "infra", Addresses: []string{"10.1.0.1/24", "2001:db8:c::1/64"}},
			"customer": {Select: "cust0", Device: "cust0", VRF: "customers", Addresses: []string{"2001:db8:a::1/64"}},
			"wan":      {Select: "wan0", Device: "wan0", Addresses: []string{"198.51.100.2/24", "2001:db8:f::2/64"}},
		},
		VRFs: map[string]*config.VRFConfig{
			"infra":     {Table: 1010},
			"customers": {Table: 1020},
			"interco":     {Table: 1090},
		},
		Routing: &config.Routing{
			Static: []config.StaticRoute{
				{Destination: "2001:db8:a::/64", Dev: "customers"},
				{Destination: "2001:db8:c::/64", Dev: "infra"},
				{Destination: "10.1.0.0/24", Dev: "infra"},
			},
			VRFs: map[string]*config.VRFRouting{
				"infra": {Static: []config.StaticRoute{
					{Destination: "::/0", Dev: "interco", Metric: 1},
					{Destination: "0.0.0.0/0", Dev: "interco", Metric: 1},
				}},
				"customers": {Static: []config.StaticRoute{
					{Destination: "::/0", Dev: "interco", Metric: 1},
				}},
				"interco": {Static: []config.StaticRoute{
					{Destination: "10.1.0.0/24", Dev: "infra"},
					{Destination: "2001:db8:c::/64", Dev: "infra"},
					{Destination: "2001:db8:a::/48", Dev: "customers"},
					{Destination: "::/0", Via: "2001:db8:f::1", Dev: "wan"},
					{Destination: "0.0.0.0/0", Via: "198.51.100.1", Dev: "wan"},
				}},
			},
		},
		Nftables: &config.NftablesConfig{
			Defines: turnaroundDefines,
			Chains: map[string]*config.NftChain{
				"input":       {Rules: "meta l4proto ipv6-icmp accept"},
				"forward":     {Rules: turnaroundForward},
				"postrouting": {Rules: "oifname $wan_interfaces ip saddr 10.0.0.0/8 masquerade"},
			},
		},
	}
}

func newTurnaroundLab(t *testing.T) *turnaroundLab {
	t.Helper()
	enterTestNetns(t)
	original, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = original.Close() })
	prefix := fmt.Sprintf("rtta%d", os.Getpid())
	lab := &turnaroundLab{
		router:   newIRBNetns(t, original, prefix+"r"),
		core:     newIRBNetns(t, original, prefix+"h"),
		customer: newIRBNetns(t, original, prefix+"c"),
		internet: newIRBNetns(t, original, prefix+"i"),
	}

	enterIRBNetns(t, lab.router)
	runIRB(t, "sysctl", "-qw", "net.ipv4.ip_forward=1", "net.ipv6.conf.all.forwarding=1", "net.ipv6.conf.default.forwarding=1")
	hosts := map[string]turnaroundHost{
		"core0": {ns: lab.core, address: []string{"10.1.0.10/24", "2001:db8:c::10/64"}, gateway: []string{"10.1.0.1", "2001:db8:c::1"}},
		"cust0": {ns: lab.customer, address: []string{"2001:db8:a::10/64"}, gateway: []string{"2001:db8:a::1"}},
		"wan0":  {ns: lab.internet, address: []string{"198.51.100.1/24", "2001:db8:f::1/64"}},
	}

	for _, name := range sortedKeys(hosts) {
		host := hosts[name]
		host.link = "eth0"
		enterIRBNetns(t, lab.router)
		if err := vnl.LinkAdd(&vnl.Veth{LinkAttrs: vnl.LinkAttrs{Name: name}, PeerName: name + "p"}); err != nil {
			t.Fatal(err)
		}

		moveIRBLink(t, name+"p", host.ns, host.link)
		setupTurnaroundHost(t, host)
	}

	enterIRBNetns(t, lab.internet)
	runIRB(t, "ip", "-6", "route", "add", "2001:db8::/32", "via", "2001:db8:f::2")
	return lab
}

func setupTurnaroundHost(t *testing.T, host turnaroundHost) {
	t.Helper()
	enterIRBNetns(t, host.ns)
	runIRB(t, "ip", "link", "set", host.link, "up")
	for _, address := range host.address {
		args := []string{"addr", "add", address, "dev", host.link}
		if strings.Contains(address, ":") {
			args = append(args, "nodad")
		}

		runIRB(t, "ip", args...)
	}

	for _, gateway := range host.gateway {
		runIRB(t, "ip", "route", "add", "default", "via", gateway)
	}
}

func applyTurnaround(t *testing.T, cfg *config.Config) {
	t.Helper()
	if errs := config.Validate(cfg, false); len(errs) > 0 {
		t.Fatalf("config: %v", errs)
	}

	if err := ReconcileLinks(cfg, false); err != nil {
		t.Fatal(err)
	}

	if err := reconcileAddrs(cfg, false); err != nil {
		t.Fatal(err)
	}

	if err := reconcileRoutes(cfg, false); err != nil {
		t.Fatal(err)
	}
}

func loadTurnaroundFirewall(t *testing.T, cfg *config.Config) {
	t.Helper()
	outputs, err := render.All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, output := range outputs {
		if output.Name != "nftables/routier.nft" {
			continue
		}

		cmd := exec.Command("nft", "-f", "-")
		cmd.Stdin = strings.NewReader(output.Content)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("nft: %v: %s\n%s", err, out, output.Content)
		}

		return
	}

	t.Fatal("no nftables output rendered")
}

func expectPing(t *testing.T, from *irbNetns, target string, reachable bool) {
	t.Helper()
	enterIRBNetns(t, from)
	err := exec.Command("ping", "-c", "3", "-W", "1", target).Run()
	if (err == nil) != reachable {
		t.Errorf("ping %s from %s: reachable=%v, want %v", target, from.name, err == nil, reachable)
	}
}

func expectTCP(t *testing.T, lab *turnaroundLab, port int, reachable bool) {
	t.Helper()
	enterIRBNetns(t, lab.core)
	listener, err := net.Listen("tcp6", net.JoinHostPort("2001:db8:c::10", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()
	go acceptAndClose(listener)
	enterIRBNetns(t, lab.customer)
	conn, err := net.DialTimeout("tcp6", listener.Addr().String(), 2*time.Second)
	if err == nil {
		_ = conn.Close()
	}

	if (err == nil) != reachable {
		t.Errorf("tcp %d from the customer: reachable=%v, want %v (%v)", port, err == nil, reachable, err)
	}
}

func acceptAndClose(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		_ = conn.Close()
	}
}

func assertSingleForwardPass(t *testing.T) {
	t.Helper()
	match := forwardPasses.FindStringSubmatch(outputIRB("nft", "list", "chain", "inet", "routier", "forward"))
	if match == nil || match[1] != "3" {
		t.Fatalf("three echo requests to the internet must cross the forward hook three times, got %v", match)
	}
}

func assertConntrack(t *testing.T, filter []string, entries int, contains string) {
	t.Helper()
	out := outputIRB("conntrack", append([]string{"-L"}, filter...)...)
	var lines []string
	for line := range strings.Lines(out) {
		if strings.Contains(line, "src=") {
			lines = append(lines, line)
		}
	}

	if len(lines) != entries {
		t.Fatalf("conntrack %v: %d entries, want %d:\n%s", filter, len(lines), entries, out)
	}

	if contains != "" && !strings.Contains(out, contains) {
		t.Fatalf("conntrack %v lacks %q:\n%s", filter, contains, out)
	}
}

func assertNoCustomerRoute(t *testing.T, table int) {
	t.Helper()
	_, customer, _ := net.ParseCIDR("2001:db8:a::/48")
	for _, route := range tableRoutes(t, table, vnl.FAMILY_V6) {
		if route.Dst != nil && route.Dst.IP != nil && customer.Contains(route.Dst.IP) {
			t.Fatalf("table %d holds the customer route %s", table, route.Dst)
		}
	}
}

func assertDefaultThroughVRF(t *testing.T, table int, vrf string, want bool) {
	t.Helper()
	link, err := vnl.LinkByName(vrf)
	if err != nil {
		t.Fatal(err)
	}

	found := 0
	for _, route := range tableRoutes(t, table, vnl.FAMILY_ALL) {
		if route.Protocol == rtprotRoutier && route.LinkIndex == link.Attrs().Index && route.Priority == 1 {
			found++
		}
	}

	if (found == 2) != want {
		t.Fatalf("table %d defaults through %s: %d routes, want both=%v", table, vrf, found, want)
	}
}

func tableRoutes(t *testing.T, table, family int) []vnl.Route {
	t.Helper()
	routes, err := vnl.RouteListFiltered(family, &vnl.Route{Table: table}, vnl.RT_FILTER_TABLE)
	if err != nil {
		t.Fatal(err)
	}

	return routes
}
