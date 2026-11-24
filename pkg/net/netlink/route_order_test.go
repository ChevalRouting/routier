//go:build linux

package netlink

import (
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestDesiredRoutesKeepConfigurationOrder(t *testing.T) {
	cfg := &config.Config{
		VRFs: map[string]*config.VRFConfig{"infra": {Table: 2110}},
		Routing: &config.Routing{
			Static: []config.StaticRoute{
				{Destination: "100.100.100.1/32", Dev: "lo", Scope: "link"},
				{Destination: "0.0.0.0/0", Via: "100.100.100.1", Dev: "lo"},
			},
			VRFs: map[string]*config.VRFRouting{"infra": {Static: []config.StaticRoute{
				{Destination: "100.100.100.1/32", Dev: "lo", Scope: "link"},
				{Destination: "0.0.0.0/0", Via: "100.100.100.1", Dev: "lo"},
			}}},
		},
	}

	routes, err := buildDesiredRoutes(cfg)
	if err != nil {
		t.Fatal(err)
	}

	var order []string
	for _, r := range routes {
		order = append(order, routeKey(r))
	}

	want := []string{
		"100.100.100.1/32",
		"0.0.0.0/0 via 100.100.100.1",
		"table2110:100.100.100.1/32",
		"table2110:0.0.0.0/0 via 100.100.100.1",
	}
	if len(order) != len(want) {
		t.Fatalf("order = %v", order)
	}

	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}
