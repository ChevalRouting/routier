//go:build linux

package netlink

import (
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

const ixgbeFeatures = `Features for core:
rx-checksumming: on
tx-checksumming: on
	tx-checksum-ipv4: off [fixed]
tx-udp_tnl-segmentation: on
tx-udp_tnl-csum-segmentation: on
generic-receive-offload: on
`

const udp6HashIPOnly = `UDP over IPV6 flows use these fields for computing Hash flow key:
IP SA
IP DA
`

const udp6HashPorts = `UDP over IPV6 flows use these fields for computing Hash flow key:
IP SA
IP DA
L4 bytes 0 & 1 [TCP/UDP src port]
L4 bytes 2 & 3 [TCP/UDP dst port]
`

type ethtoolRecorder struct {
	replies map[string]string
	calls   []string
}

func (r *ethtoolRecorder) run(args ...string) ([]byte, error) {
	call := strings.Join(args, " ")
	r.calls = append(r.calls, call)
	return []byte(r.replies[call]), nil
}

func useEthtool(t *testing.T, replies map[string]string) *ethtoolRecorder {
	t.Helper()

	r := &ethtoolRecorder{replies: replies}
	prev := ethtoolRun
	ethtoolRun = r.run
	t.Cleanup(func() { ethtoolRun = prev })
	return r
}

func TestParseFeatures(t *testing.T) {
	got := parseFeatures(ixgbeFeatures)
	if !got["tx-udp_tnl-csum-segmentation"] || got["tx-checksum-ipv4"] || !got["generic-receive-offload"] {
		t.Fatalf("features = %v", got)
	}
}

func TestParseFlowHash(t *testing.T) {
	if got := parseFlowHash(udp6HashIPOnly); got != "sd" {
		t.Fatalf("ip only = %q", got)
	}

	if got := parseFlowHash(udp6HashPorts); got != "sdfn" {
		t.Fatalf("with ports = %q", got)
	}

	if got := normalizeFlowHash("nfds"); got != "sdfn" {
		t.Fatalf("normalized = %q", got)
	}
}

func TestApplyEthtoolChangesOnlyWhatDiffers(t *testing.T) {
	r := useEthtool(t, map[string]string{
		"-k core":                   ixgbeFeatures,
		"-n eth1 rx-flow-hash udp6": udp6HashIPOnly,
		"-n eth1 rx-flow-hash udp4": udp6HashPorts,
	})

	cfg := &config.Config{Interfaces: map[string]*config.Interface{
		"core":  {Device: "core", Offload: map[string]bool{"tx-udp_tnl-csum-segmentation": false, "generic-receive-offload": true}},
		"core1": {Device: "eth1", RxFlowHash: map[string]string{"udp4": "sdfn", "udp6": "sdfn"}},
		"isp":   {Device: "isp"},
	}}

	applyEthtool(cfg, false)

	want := map[string]bool{
		"-K core tx-udp_tnl-csum-segmentation off": true,
		"-N eth1 rx-flow-hash udp6 sdfn":           true,
	}
	for _, call := range r.calls {
		if strings.HasPrefix(call, "-K") || strings.HasPrefix(call, "-N") {
			if !want[call] {
				t.Errorf("unexpected change: %s", call)
			}

			delete(want, call)
		}
	}

	if len(want) > 0 {
		t.Errorf("missing changes: %v (calls %v)", want, r.calls)
	}
}

func TestApplyEthtoolDryRunChangesNothing(t *testing.T) {
	r := useEthtool(t, map[string]string{"-k core": ixgbeFeatures})
	cfg := &config.Config{Interfaces: map[string]*config.Interface{
		"core": {Device: "core", Offload: map[string]bool{"tx-udp_tnl-csum-segmentation": false}},
	}}

	applyEthtool(cfg, true)

	for _, call := range r.calls {
		if strings.HasPrefix(call, "-K") {
			t.Fatalf("dry run changed a feature: %s", call)
		}
	}
}

func TestEthtoolPlanReportsChanges(t *testing.T) {
	useEthtool(t, map[string]string{
		"-k core":                   ixgbeFeatures,
		"-n eth1 rx-flow-hash udp6": udp6HashPorts,
	})

	cfg := &config.Config{Interfaces: map[string]*config.Interface{
		"core":  {Device: "core", Offload: map[string]bool{"tx-udp_tnl-csum-segmentation": false}},
		"core1": {Device: "eth1", RxFlowHash: map[string]string{"udp6": "sdfn"}},
	}}

	got := strings.Join(EthtoolPlan(cfg), "\n")
	want := "core (core): offload tx-udp_tnl-csum-segmentation off [will change from on]\n" +
		"core1 (eth1): rx-flow-hash udp6 sdfn [unchanged]"
	if got != want {
		t.Fatalf("plan =\n%s\nwant\n%s", got, want)
	}
}
