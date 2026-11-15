package apitest

import (
	"net/http"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/nftables/nat"
	"github.com/ChevalRouting/routier/tests/testkit"
)

func TestNATSettingsStageAtomically(t *testing.T) {
	node := testkit.NewNode(t, testkit.MinimalConfig)
	settings := nat.Settings{
		Rules: []nat.Spec{{Kind: nat.KindMasquerade, Out: "lan"}},
		NAT64: map[string]*config.NAT64Subnet{"test": {ID: 1}},
	}
	status, raw := node.Do(t, http.MethodPut, "/api/nat/config", settings)
	if status != http.StatusOK {
		t.Fatalf("stage NAT settings %d: %s", status, raw)
	}

	settings.Rules = []nat.Spec{{Kind: nat.KindSNAT, Out: "lan", To: "192.0.2.1"}}
	settings.NAT64["test"].Enabled = true
	status, raw = node.Do(t, http.MethodPut, "/api/nat/config", settings)
	if status != http.StatusBadRequest {
		t.Fatalf("expected invalid NAT64 to reject entire draft %d: %s", status, raw)
	}

	status, raw = node.Do(t, http.MethodGet, "/api/nat/config", nil)
	if status != http.StatusOK {
		t.Fatalf("read NAT settings %d: %s", status, raw)
	}

	saved := testkit.DecodeData[nat.Settings](t, raw)
	if len(saved.Rules) != 1 || saved.Rules[0].Kind != nat.KindMasquerade || saved.NAT64["test"].Enabled {
		t.Fatalf("failed save partially changed draft: %+v", saved)
	}

	status, raw = node.Do(t, http.MethodPut, "/api/nat", []nat.Spec{})
	if status != http.StatusOK {
		t.Fatalf("legacy NAT save %d: %s", status, raw)
	}

	_, raw = node.Do(t, http.MethodGet, "/api/nat/config", nil)
	if testkit.DecodeData[nat.Settings](t, raw).NAT64["test"] == nil {
		t.Fatal("legacy NAT save erased NAT64 settings")
	}
}
