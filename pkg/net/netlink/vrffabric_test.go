//go:build linux

package netlink

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const (
	fabricAnycast   = "2001:db8:ff::100"
	fabricCustomer  = "2001:db8:a1::10"
	fabricPublished = "2001:db8:b1::10"
)

const fabricDefines = `define customer6 = 2001:db8:a1::/64
define anycast6 = 2001:db8:ff::100
define published6 = 2001:db8:b1::10`

const fabricForward = `ct state established,related accept
iifname $vrf_infra_interfaces oifname $vrf_transit_interfaces ip6 daddr $customer6 accept
iifname $vrf_transit_interfaces ip6 daddr $customer6 accept
iifname $vrf_customers_interfaces oifname $vrf_transit_interfaces ip6 daddr $anycast6 tcp dport 443 accept
iifname $vrf_transit_interfaces ip6 daddr $anycast6 tcp dport 443 accept
iifname $vrf_customers_interfaces oifname $vrf_transit_interfaces ip6 daddr $published6 tcp dport 22 accept
iifname $vrf_transit_interfaces ip6 daddr $published6 tcp dport 22 accept`

type fabricLab struct {
	routerA  *irbNetns
	routerB  *irbNetns
	customer *irbNetns
	anyA     *irbNetns
	core     *irbNetns
	anyB     *irbNetns
}

type fabricFlow struct {
	from   *irbNetns
	to     *irbNetns
	listen string
	port   int
	answer string
}

func TestVRFDeviceRoutesFabricInterconnect(t *testing.T) {
	for _, tool := range []string{"ip", "nft", "sysctl", "conntrack"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required for the interconnect fabric lab", tool)
		}
	}

	lab := newFabricLab(t)
	siteA, siteB := fabricSiteA(), fabricSiteB()
	applyFabricSite(t, lab.routerA, siteA)
	applyFabricSite(t, lab.routerB, siteB)

	expectFabricFlow(t, fabricFlow{from: lab.customer, to: lab.anyA, listen: fabricAnycast, port: 443, answer: "a"})
	assertAssured(t, lab.routerA, fabricCustomer, fabricAnycast, 443)

	expectFabricFlow(t, fabricFlow{from: lab.customer, to: lab.core, listen: fabricPublished, port: 22, answer: "core"})
	assertAssured(t, lab.routerA, fabricCustomer, fabricPublished, 22)
	assertAssured(t, lab.routerB, fabricCustomer, fabricPublished, 22)

	expectFabricFlow(t, fabricFlow{from: lab.core, to: lab.customer, listen: fabricCustomer, port: 80, answer: "customer"})
	assertAssured(t, lab.routerB, fabricPublished, fabricCustomer, 80)
	assertAssured(t, lab.routerA, fabricPublished, fabricCustomer, 80)

	expectFabricBlocked(t, lab.customer, lab.core, fabricPublished, 80)

	siteA.Routing.VRFs["transit"].Static = siteA.Routing.VRFs["transit"].Static[1:]
	applyFabricSite(t, lab.routerA, siteA)
	expectFabricFlow(t, fabricFlow{from: lab.customer, to: lab.anyB, listen: fabricAnycast, port: 443, answer: "b"})
	assertAssured(t, lab.routerA, fabricCustomer, fabricAnycast, 443)
	assertAssured(t, lab.routerB, fabricCustomer, fabricAnycast, 443)

	assertMembersWithoutCustomers(t, lab.routerA, siteA)
	assertMembersWithoutCustomers(t, lab.routerB, siteB)
}

func assertMembersWithoutCustomers(t *testing.T, router *irbNetns, cfg *config.Config) {
	t.Helper()
	enterIRBNetns(t, router)
	for _, vrf := range []string{"infra", "dmz"} {
		assertNoCustomerRouteIn(t, cfg.VRFs[vrf].Table, "2001:db8:a1::/48")
	}
}

func fabricSite(name string, interfaces map[string]*config.Interface, routes map[string][]config.StaticRoute) *config.Config {
	vrfs := map[string]*config.VRFRouting{}
	for vrf, static := range routes {
		vrfs[vrf] = &config.VRFRouting{Static: static}
	}

	return &config.Config{
		Hostname:   name,
		Interfaces: interfaces,
		VRFs: map[string]*config.VRFConfig{
			"infra":     {Table: 1010},
			"customers": {Table: 1020},
			"dmz":       {Table: 1030},
			"transit":   {Table: 1090},
		},
		Routing: &config.Routing{VRFs: vrfs},
		Nftables: &config.NftablesConfig{
			Defines: fabricDefines,
			Chains: map[string]*config.NftChain{
				"input":   {Rules: "meta l4proto ipv6-icmp accept"},
				"forward": {Rules: fabricForward},
			},
		},
	}
}

func fabricSiteA() *config.Config {
	return fabricSite("site-a", map[string]*config.Interface{
		"customer": {Select: "cust0", Device: "cust0", VRF: "customers", Addresses: []string{"2001:db8:a1::1/64"}},
		"public":   {Select: "pub0", Device: "pub0", VRF: "dmz", Addresses: []string{"2001:db8:a2::1/64"}},
		"interco":  {Select: "ic0", Device: "ic0", VRF: "transit", Addresses: []string{"fd00:1c::1/64"}},
	}, map[string][]config.StaticRoute{
		"customers": {{Destination: "::/0", Dev: "transit", Metric: 1}},
		"dmz": {
			{Destination: "::/0", Dev: "transit", Metric: 1},
			{Destination: fabricAnycast + "/128", Via: "2001:db8:a2::10", Dev: "public"},
		},
		"transit": {
			{Destination: fabricAnycast + "/128", Dev: "dmz", Metric: 1},
			{Destination: "2001:db8:a1::/64", Dev: "customers"},
			{Destination: "2001:db8:b1::/64", Via: "fd00:1c::2", Dev: "interco"},
			{Destination: fabricAnycast + "/128", Via: "fd00:1c::2", Dev: "interco", Metric: 100},
		},
	})
}

func fabricSiteB() *config.Config {
	return fabricSite("site-b", map[string]*config.Interface{
		"core":    {Select: "core0", Device: "core0", VRF: "infra", Addresses: []string{"2001:db8:b1::1/64"}},
		"public":  {Select: "pub0", Device: "pub0", VRF: "dmz", Addresses: []string{"2001:db8:b2::1/64"}},
		"interco": {Select: "ic0", Device: "ic0", VRF: "transit", Addresses: []string{"fd00:1c::2/64"}},
	}, map[string][]config.StaticRoute{
		"infra": {{Destination: "::/0", Dev: "transit", Metric: 1}},
		"dmz": {
			{Destination: "::/0", Dev: "transit", Metric: 1},
			{Destination: fabricAnycast + "/128", Via: "2001:db8:b2::10", Dev: "public"},
		},
		"transit": {
			{Destination: "2001:db8:b1::/64", Dev: "infra"},
			{Destination: fabricAnycast + "/128", Dev: "dmz"},
			{Destination: "2001:db8:a1::/64", Via: "fd00:1c::1", Dev: "interco"},
		},
	})
}

func newFabricLab(t *testing.T) *fabricLab {
	t.Helper()
	enterTestNetns(t)
	original, err := os.Open("/proc/self/task/" + strconv.Itoa(unix.Gettid()) + "/ns/net")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = original.Close() })
	prefix := fmt.Sprintf("rtfb%d", os.Getpid())
	lab := &fabricLab{
		routerA:  newIRBNetns(t, original, prefix+"ra"),
		routerB:  newIRBNetns(t, original, prefix+"rb"),
		customer: newIRBNetns(t, original, prefix+"c"),
		anyA:     newIRBNetns(t, original, prefix+"xa"),
		core:     newIRBNetns(t, original, prefix+"h"),
		anyB:     newIRBNetns(t, original, prefix+"xb"),
	}

	for _, router := range []*irbNetns{lab.routerA, lab.routerB} {
		enterIRBNetns(t, router)
		runIRB(t, "sysctl", "-qw", "net.ipv6.conf.all.forwarding=1", "net.ipv6.conf.default.forwarding=1")
	}

	enterIRBNetns(t, lab.routerA)
	if err := vnl.LinkAdd(&vnl.Veth{LinkAttrs: vnl.LinkAttrs{Name: "ic0"}, PeerName: "ic0p"}); err != nil {
		t.Fatal(err)
	}

	moveIRBLink(t, "ic0p", lab.routerB, "ic0")
	attachFabricHost(t, lab.routerA, "cust0", turnaroundHost{ns: lab.customer, address: []string{fabricCustomer + "/64"}, gateway: []string{"2001:db8:a1::1"}})
	attachFabricHost(t, lab.routerA, "pub0", turnaroundHost{ns: lab.anyA, address: []string{"2001:db8:a2::10/64"}, gateway: []string{"2001:db8:a2::1"}})
	attachFabricHost(t, lab.routerB, "core0", turnaroundHost{ns: lab.core, address: []string{fabricPublished + "/64"}, gateway: []string{"2001:db8:b1::1"}})
	attachFabricHost(t, lab.routerB, "pub0", turnaroundHost{ns: lab.anyB, address: []string{"2001:db8:b2::10/64"}, gateway: []string{"2001:db8:b2::1"}})
	for _, host := range []*irbNetns{lab.anyA, lab.anyB} {
		enterIRBNetns(t, host)
		runIRB(t, "ip", "addr", "add", fabricAnycast+"/128", "dev", "lo")
	}

	return lab
}

func attachFabricHost(t *testing.T, router *irbNetns, link string, host turnaroundHost) {
	t.Helper()
	enterIRBNetns(t, router)
	if err := vnl.LinkAdd(&vnl.Veth{LinkAttrs: vnl.LinkAttrs{Name: link}, PeerName: link + "p"}); err != nil {
		t.Fatal(err)
	}

	host.link = "eth0"
	moveIRBLink(t, link+"p", host.ns, host.link)
	setupTurnaroundHost(t, host)
}

func applyFabricSite(t *testing.T, router *irbNetns, cfg *config.Config) {
	t.Helper()
	enterIRBNetns(t, router)
	applyTurnaround(t, cfg)
	loadTurnaroundFirewall(t, cfg)
}

func expectFabricFlow(t *testing.T, flow fabricFlow) {
	t.Helper()
	got, err := fabricExchange(t, flow)
	if err != nil || got != flow.answer {
		t.Fatalf("tcp [%s]:%d from %s: answer %q, want %q (%v)", flow.listen, flow.port, flow.from.name, got, flow.answer, err)
	}
}

func expectFabricBlocked(t *testing.T, from, to *irbNetns, listen string, port int) {
	t.Helper()
	if got, err := fabricExchange(t, fabricFlow{from: from, to: to, listen: listen, port: port, answer: "open"}); err == nil {
		t.Fatalf("tcp [%s]:%d from %s must be blocked, got %q", listen, port, from.name, got)
	}
}

func fabricExchange(t *testing.T, flow fabricFlow) (string, error) {
	t.Helper()
	enterIRBNetns(t, flow.to)
	listener, err := net.Listen("tcp6", net.JoinHostPort(flow.listen, strconv.Itoa(flow.port)))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()
	go answerAndClose(listener, flow.answer)
	enterIRBNetns(t, flow.from)
	conn, err := net.DialTimeout("tcp6", listener.Addr().String(), 3*time.Second)
	if err != nil {
		return "", err
	}

	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	data, err := io.ReadAll(conn)
	return string(data), err
}

func answerAndClose(listener net.Listener, answer string) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		_, _ = conn.Write([]byte(answer))
		_ = conn.Close()
	}
}

func assertAssured(t *testing.T, router *irbNetns, src, dst string, port int) {
	t.Helper()
	enterIRBNetns(t, router)
	out := outputIRB("conntrack", "-L", "-p", "tcp", "-s", src, "-d", dst, "--dport", strconv.Itoa(port), "--status", "ASSURED")
	if !strings.Contains(out, "dport="+strconv.Itoa(port)) {
		t.Fatalf("%s saw only one direction of [%s] -> [%s]:%d:\n%s", router.name, src, dst, port, out)
	}
}

func assertNoCustomerRouteIn(t *testing.T, table int, prefix string) {
	t.Helper()
	_, customer, _ := net.ParseCIDR(prefix)
	for _, route := range tableRoutes(t, table, vnl.FAMILY_V6) {
		if route.Dst != nil && route.Dst.IP != nil && customer.Contains(route.Dst.IP) {
			t.Fatalf("table %d holds the customer route %s", table, route.Dst)
		}
	}
}
