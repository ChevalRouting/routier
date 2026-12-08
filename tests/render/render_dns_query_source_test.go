package rendertest

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
	"github.com/ChevalRouting/routier/tests/testkit"
)

const querySourceYAML = `version: v5.0.0
hostname: gw
interfaces:
  lan:
    select: name=eth0
    addresses: ["10.0.0.1/24"]
  svc0:
    type: dummy
    vrf: services
    addresses: ["192.0.2.53/32", "2001:db8::53/128"]
vrfs:
  services:
    table: 100
dns:
  server:
    enabled: true
    listen: [10.0.0.1]
    allow_from: [10.0.0.0/24]
    upstreams: [198.51.100.1]
%MAIN%    vrfs:
      services:
        enabled: true
        listen: [192.0.2.53, "2001:db8::53"]
        allow_from: [192.0.2.0/24]
        upstreams: [198.51.100.1]
%VRF%`

func renderQuerySource(t *testing.T, main, vrf string) (string, string) {
	t.Helper()

	yaml := strings.NewReplacer("%MAIN%", main, "%VRF%", vrf).Replace(querySourceYAML)
	cfg, err := config.Load(testkit.WriteConfig(t, t.TempDir(), yaml))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	outputs, err := render.All(cfg)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	var mainConf, vrfConf string
	for _, output := range outputs {
		switch output.Name {
		case render.NamedConfName:
			mainConf = output.Content
		case "bind/vrfs/services/named.conf":
			vrfConf = output.Content
		}
	}

	if mainConf == "" || vrfConf == "" {
		t.Fatal("named.conf for the main or the VRF resolver was not rendered")
	}

	return mainConf, vrfConf
}

func TestRenderDNSQuerySourceVRF(t *testing.T) {
	mainConf, vrfConf := renderQuerySource(t, "", "        query_source: 192.0.2.53\n        query_source_v6: 2001:db8::53\n")
	for _, line := range []string{"    query-source address 192.0.2.53;", "    query-source-v6 address 2001:db8::53;"} {
		if !strings.Contains(vrfConf, line+"\n") {
			t.Fatalf("VRF named.conf lacks %q:\n%s", line, vrfConf)
		}
	}

	if strings.Contains(mainConf, "query-source") {
		t.Fatalf("main named.conf inherits the VRF query source:\n%s", mainConf)
	}
}

func TestRenderDNSQuerySourceMain(t *testing.T) {
	mainConf, vrfConf := renderQuerySource(t, "    query_source: 10.0.0.1\n    query_source_v6: 2001:db8:1::1\n", "")
	for _, line := range []string{"    query-source address 10.0.0.1;", "    query-source-v6 address 2001:db8:1::1;"} {
		if !strings.Contains(mainConf, line+"\n") {
			t.Fatalf("main named.conf lacks %q:\n%s", line, mainConf)
		}
	}

	if strings.Contains(vrfConf, "query-source") {
		t.Fatalf("VRF named.conf inherits the main query source:\n%s", vrfConf)
	}
}

func TestRenderDNSQuerySourceUnset(t *testing.T) {
	mainConf, vrfConf := renderQuerySource(t, "", "")
	if strings.Contains(mainConf, "query-source") || strings.Contains(vrfConf, "query-source") {
		t.Fatalf("query-source rendered without query_source:\n%s\n%s", mainConf, vrfConf)
	}
}
