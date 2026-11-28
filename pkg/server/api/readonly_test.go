package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ChevalRouting/routier/pkg/types"
)

type readOnlyCase struct {
	method  string
	target  string
	refused bool
}

func TestReadOnlyRefusal(t *testing.T) {
	cases := []readOnlyCase{
		{http.MethodGet, "/api/config", false},
		{http.MethodGet, "/api/config/vpn", false},
		{http.MethodGet, "/api/stats", false},
		{http.MethodGet, "/api/v1/config", false},
		{http.MethodHead, "/api/stats", false},
		{http.MethodOptions, "/api/config", false},
		{http.MethodGet, "/api/system/updates", false},
		{http.MethodGet, "/api/routing/routes?refresh=1", false},
		{http.MethodPost, "/api/config/apply", true},
		{http.MethodPut, "/api/config/vpn", true},
		{http.MethodPatch, "/api/config/vpn", true},
		{http.MethodDelete, "/api/macros/abc", true},
		{http.MethodGet, "/api/ws/exec?name=debug", true},
		{http.MethodGet, "/api/backup/export", true},
		{http.MethodGet, "/api/config/diff", true},
		{http.MethodGet, "/api/config/render-diff", true},
		{http.MethodGet, "/api/macros/abc/diff", true},
		{http.MethodGet, "/api/failures/abc/artifact?path=x", true},
		{http.MethodGet, "/api/failures/abc/export", true},
		{http.MethodGet, "/api/failures/a%2Fb/export", true},
		{http.MethodGet, "/api/snapshots/abc/artifact", true},
		{http.MethodGet, "/api/friends/hello?challenge=x", true},
		{http.MethodGet, "/api/friends/poll", true},
		{http.MethodGet, "/api/friends/edge/proxy/api/ws/exec", true},
		{http.MethodGet, "/api/switches/core/plan", true},
		{http.MethodGet, "/api/system/updates?refresh=1", true},
		{http.MethodGet, "/api//backup/export/", true},
		{http.MethodGet, "/api/failures/abc", false},
		{http.MethodGet, "/api/friends/edge/config", false},
	}

	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		if got := readOnlyRefusal(r) != ""; got != tc.refused {
			t.Errorf("%s %s refused=%v, want %v", tc.method, tc.target, got, tc.refused)
		}
	}
}

func writeSecretSection(w http.ResponseWriter, _ *http.Request) {
	types.OK(w, map[string]any{"wg0": map[string]string{"private_key": "priv", "public_key": "pub"}})
}

func writePlainText(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte("private_key = priv"))
}

func TestServeReadOnlyRedactsConfigReads(t *testing.T) {
	recorder := httptest.NewRecorder()
	serveReadOnly(http.HandlerFunc(writeSecretSection), recorder, httptest.NewRequest(http.MethodGet, "/api/config/vpn.wireguard", nil))

	body := recorder.Body.String()
	if recorder.Code != http.StatusOK || strings.Contains(body, "priv\"") || !strings.Contains(body, `"private_key":"REDACTED"`) || !strings.Contains(body, `"public_key":"pub"`) {
		t.Fatalf("redacted section %d: %s", recorder.Code, body)
	}

	recorder = httptest.NewRecorder()
	serveReadOnly(http.HandlerFunc(writeSecretSection), recorder, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if !strings.Contains(recorder.Body.String(), `"private_key":"priv"`) {
		t.Fatalf("non-config read should pass through: %s", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	serveReadOnly(http.HandlerFunc(writePlainText), recorder, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "priv") {
		t.Fatalf("non-json config read must fail closed: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestServeReadOnlyRefusesWithJSON(t *testing.T) {
	recorder := httptest.NewRecorder()
	serveReadOnly(http.HandlerFunc(writeSecretSection), recorder, httptest.NewRequest(http.MethodPost, "/api/config/apply", nil))
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "read-only API key") {
		t.Fatalf("refusal %d: %s", recorder.Code, recorder.Body.String())
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("refusal content type %q", got)
	}
}
