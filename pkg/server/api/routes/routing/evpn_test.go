package routing

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ChevalRouting/routier/pkg/daemon/vtysh"
	"github.com/ChevalRouting/routier/pkg/types"
)

type arpCacheEnvelope struct {
	Error  string                     `json:"error"`
	Result types.EVPNArpCacheResponse `json:"result"`
}

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestParseEVPNArpCache(t *testing.T) {
	entries, err := parseEVPNArpCache(readSample(t, "arp-cache-vni100.json"))
	if err != nil {
		t.Fatal(err)
	}

	want := []types.EVPNArpCacheEntry{
		{IP: "10.20.0.1", Type: "local", State: "active", MAC: "aa:bb:cc:00:00:01", DefaultGateway: true},
		{IP: "10.20.0.12", Type: "remote", State: "active", MAC: "52:54:00:12:34:56", VTEP: "2001:db8:ff::2", RemoteSeq: 3},
		{IP: "10.20.0.13", Type: "remote", State: "inactive", MAC: "52:54:00:12:34:57", VTEP: "192.0.2.3", RemoteSeq: 1},
		{IP: "2001:db8:20::14", Type: "remote", State: "active", MAC: "52:54:00:ab:cd:ef", ES: "03:44:38:39:ff:ff:01:00:00:01", LocalSeq: 2, RemoteSeq: 2, Duplicate: true},
		{IP: "fe80::5054:ff:fe12:3456", Type: "remote", State: "active", MAC: "52:54:00:12:34:56", VTEP: "2001:db8:ff::2"},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestParseEVPNArpCacheEmpty(t *testing.T) {
	for _, sample := range [][]byte{nil, []byte("\n"), readSample(t, "arp-cache-unknown-vni.json")} {
		entries, err := parseEVPNArpCache(sample)
		if err != nil || entries == nil || len(entries) != 0 {
			t.Fatalf("sample %q: entries %+v, err %v", sample, entries, err)
		}
	}
}

func TestParseEVPNArpCacheSkipsUnknownRows(t *testing.T) {
	entries, err := parseEVPNArpCache(readSample(t, "arp-cache-null-row.json"))
	if err != nil {
		t.Fatal(err)
	}

	want := []types.EVPNArpCacheEntry{{IP: "10.20.0.8", Type: "local", State: "inactive", MAC: "aa:bb:cc:00:00:08", LocalSeq: 4}}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestParseEVPNArpCacheRejectsGarbage(t *testing.T) {
	if _, err := parseEVPNArpCache([]byte("% Unknown command")); err == nil {
		t.Fatal("accepted non-JSON output")
	}
}

func TestEVPNArpCacheRejectsInvalidVNI(t *testing.T) {
	restore := vtysh.SetRunner(func(string) ([]byte, error) { return nil, errors.New("vtysh must not run") })
	defer restore()

	for _, vni := range []string{"", "0", "16777216", "-1", "+5", "1.5", "abc", "100 json", "100;show run"} {
		w := httptest.NewRecorder()
		EVPNArpCache(w, httptest.NewRequest(http.MethodGet, "/api/routing/evpn/arp-cache?vni="+url.QueryEscape(vni), nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("vni %q: status %d", vni, w.Code)
		}
	}
}

func TestEVPNArpCacheResponse(t *testing.T) {
	var commands []string
	restore := vtysh.SetRunner(func(cmd string) ([]byte, error) {
		commands = append(commands, cmd)
		return readSample(t, "arp-cache-vni100.json"), nil
	})
	defer restore()

	w := httptest.NewRecorder()
	EVPNArpCache(w, httptest.NewRequest(http.MethodGet, "/api/routing/evpn/arp-cache?vni=16777215", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}

	if !reflect.DeepEqual(commands, []string{"show evpn arp-cache vni 16777215 json"}) {
		t.Fatalf("commands = %q", commands)
	}

	var body arpCacheEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if body.Result.VNI != 16777215 || len(body.Result.Entries) != 5 || body.Result.Entries[2].State != "inactive" || body.Result.Entries[2].VTEP != "192.0.2.3" {
		t.Fatalf("result = %+v", body.Result)
	}
}

func TestEVPNArpCacheEmptyVNI(t *testing.T) {
	restore := vtysh.SetRunner(func(string) ([]byte, error) { return nil, nil })
	defer restore()

	w := httptest.NewRecorder()
	EVPNArpCache(w, httptest.NewRequest(http.MethodGet, "/api/routing/evpn/arp-cache?vni=100", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	if want := `{"result":{"vni":100,"entries":[]}}` + "\n"; w.Body.String() != want {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestEVPNArpCacheVtyshFailure(t *testing.T) {
	restore := vtysh.SetRunner(func(string) ([]byte, error) { return nil, errors.New("zebra is not running") })
	defer restore()

	w := httptest.NewRecorder()
	EVPNArpCache(w, httptest.NewRequest(http.MethodGet, "/api/routing/evpn/arp-cache?vni=100", nil))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status %d", w.Code)
	}
}
