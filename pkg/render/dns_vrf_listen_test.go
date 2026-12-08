package render

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestMainResolverLeavesVRFListenAddresses(t *testing.T) {
	cfg := &config.Config{
		Hostname: "edge",
		VRFs:     map[string]*config.VRFConfig{"public": {Table: 120}},
		DNS: &config.DNS{Server: &config.DNSServer{
			Enabled: true,
			Listen:  []string{"0.0.0.0", "::"},
			VRFs: map[string]*config.DNSServer{
				"public":  {Enabled: true, Listen: []string{"10.120.255.53", "2001:db8::53"}},
				"stopped": {Listen: []string{"10.130.255.53"}},
			},
		}},
	}

	if got := bindListen4(cfg); got != "!10.120.255.53; any;" {
		t.Fatalf("listen-on = %q", got)
	}

	if got := bindListen6(cfg); got != "!2001:db8::53; any;" {
		t.Fatalf("listen-on-v6 = %q", got)
	}

	out, err := All(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, o := range out {
		if o.Name == "bind/vrfs/public/named.conf" && strings.Contains(o.Content, "!10.120.255.53") {
			t.Fatalf("vrf resolver excludes its own address:\n%s", o.Content)
		}
	}
}

func TestMainResolverKeepsAddressesSharedWithVRFs(t *testing.T) {
	cfg := &config.Config{
		Hostname: "edge",
		VRFs:     map[string]*config.VRFConfig{"public": {Table: 120}, "core": {Table: 130}},
		DNS: &config.DNS{Server: &config.DNSServer{
			Enabled: true,
			Listen:  []string{"0.0.0.0", "127.0.0.53", "::"},
			VRFs: map[string]*config.DNSServer{
				"core":   {Enabled: true, Listen: []string{"127.0.0.53", "10.130.255.53"}},
				"public": {Enabled: true, Listen: []string{"127.0.0.53", "10.120.255.53"}},
			},
		}},
	}

	if got := bindListen4(cfg); got != "!10.130.255.53; !10.120.255.53; any;" {
		t.Fatalf("listen-on = %q", got)
	}
}
