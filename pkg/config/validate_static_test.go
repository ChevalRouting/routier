package config

import (
	"fmt"
	"strings"
	"testing"
)

func staticErrors(routes ...StaticRoute) string {
	var messages []string
	add := func(msg string, args ...any) { messages = append(messages, fmt.Sprintf(msg, args...)) }
	validateStaticRoutes(routes, "routing.static", add)
	return strings.Join(messages, "\n")
}

func TestStaticRouteSource(t *testing.T) {
	good := []StaticRoute{
		{Destination: "::/0", Via: "fe80::1", Dev: "wan", Src: "2001:db8::10"},
		{Destination: "0.0.0.0/0", Via: "192.0.2.1", Src: "192.0.2.10"},
	}

	if got := staticErrors(good...); got != "" {
		t.Fatalf("valid sources were rejected:\n%s", got)
	}

	cases := map[string]StaticRoute{
		"is not a valid IP":                 {Destination: "::/0", Dev: "wan", Src: "2001:db8::/64"},
		"is not in the same address family": {Destination: "::/0", Dev: "wan", Src: "192.0.2.10"},
	}

	for want, route := range cases {
		if got := staticErrors(route); !strings.Contains(got, want) {
			t.Errorf("src %q: got %q, want %q", route.Src, got, want)
		}
	}
}

func TestVRFStaticRouteThroughAnotherVRF(t *testing.T) {
	cfg := &Config{
		VRFs: map[string]*VRFConfig{"blue": {Table: 1010}, "hub": {Table: 1090}},
		Routing: &Routing{VRFs: map[string]*VRFRouting{
			"blue": {Static: []StaticRoute{{Destination: "::/0", Dev: "hub", Metric: 1}, {Destination: "0.0.0.0/0", Dev: "blue"}}},
			"hub":  {Static: []StaticRoute{{Destination: "2001:db8:b::/48", Dev: "blue"}}},
		}},
	}

	got := collectErrors(func(add addfunc) { validateRouting(cfg, add) })
	want := `routing.vrfs.blue.static[1]: dev "blue" is the vrf's own device`
	if !strings.Contains(got, want) || strings.Count(got, "\n") != 0 {
		t.Fatalf("got %q, want only %q", got, want)
	}
}
