package apitest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/ChevalRouting/routier/pkg/types"
	"github.com/ChevalRouting/routier/tests/testkit"
)

func apiKeyRequest(t *testing.T, token, method, url string, body any) (int, []byte) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}

		reader = bytes.NewReader(data)
	}

	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	defer func(action func() error) { _ = action() }(response.Body.Close)

	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, data
}

func TestApplicationAPIKeyLifecycle(t *testing.T) {
	node := testkit.NewNode(t, testkit.MinimalConfig)
	status, body := node.Do(t, http.MethodPost, "/api/auth/api-keys", types.CreateAPIKeyRequest{Name: "automation"})
	if status != http.StatusOK {
		t.Fatalf("create API key: %d: %s", status, body)
	}

	created := testkit.DecodeData[types.CreateAPIKeyResponse](t, body)
	if created.Token == "" || created.APIKey.Name != "automation" || created.APIKey.Prefix == "" {
		t.Fatalf("invalid API key response: %+v", created)
	}

	status, _ = apiKeyRequest(t, created.Token, http.MethodGet, node.URL+"/api/config", nil)
	if status != http.StatusOK {
		t.Fatalf("API key request returned %d", status)
	}

	status, _ = apiKeyRequest(t, created.Token, http.MethodGet, node.URL+"/api/auth/api-keys", nil)
	if status != http.StatusForbidden {
		t.Fatalf("API key managed credentials with status %d", status)
	}

	status, body = node.Do(t, http.MethodGet, "/api/auth/api-keys", nil)
	if status != http.StatusOK {
		t.Fatalf("list API keys: %d: %s", status, body)
	}

	keys := testkit.DecodeData[[]types.APIKey](t, body)
	if len(keys) != 1 || keys[0].ID != created.APIKey.ID {
		t.Fatalf("listed API keys: %+v", keys)
	}

	if bytes.Contains(body, []byte(created.Token)) {
		t.Fatal("API key token returned by list endpoint")
	}

	status, body = node.Do(t, http.MethodDelete, "/api/auth/api-keys/"+created.APIKey.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("revoke API key: %d: %s", status, body)
	}

	status, _ = apiKeyRequest(t, created.Token, http.MethodGet, node.URL+"/api/config", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("revoked API key returned %d", status)
	}
}

const secretConfig = `version: v5.0.0
hostname: rtr1
interfaces:
  lan:
    select: name=eth0
    addresses: ["192.168.1.1/24"]
vpn:
  wireguard:
    wg0:
      private_key: d2dwcml2YXRla2V5
      listen_port: 51820
      addresses: ["10.10.0.1/24"]
      peers:
        - public_key: cGVlcnB1YmxpYw==
          preshared_key: cGVlcnByZXNoYXJlZA==
          allowed_ips: ["10.10.0.2/32"]
friends:
  - name: edge
    url: https://10.0.0.2:8080
    token: friendtokensecret
    identity:
      fingerprint: SHA256:abc
`

var configSecrets = []string{"d2dwcml2YXRla2V5", "cGVlcnByZXNoYXJlZA==", "friendtokensecret"}

type apiKeyCall struct {
	method string
	path   string
}

func createAPIKey(t *testing.T, node *testkit.Node, name string, readOnly bool) types.CreateAPIKeyResponse {
	t.Helper()

	status, body := node.Do(t, http.MethodPost, "/api/auth/api-keys", types.CreateAPIKeyRequest{Name: name, ReadOnly: readOnly})
	if status != http.StatusOK {
		t.Fatalf("create API key %s: %d: %s", name, status, body)
	}

	created := testkit.DecodeData[types.CreateAPIKeyResponse](t, body)
	if created.APIKey.ReadOnly != readOnly {
		t.Fatalf("created API key scope: %+v", created.APIKey)
	}

	return created
}

func assertNoSecrets(t *testing.T, label string, body []byte) {
	t.Helper()

	for _, secret := range configSecrets {
		if bytes.Contains(body, []byte(secret)) {
			t.Fatalf("%s leaked %q: %s", label, secret, body)
		}
	}

	if !bytes.Contains(body, []byte("REDACTED")) {
		t.Fatalf("%s carries no redaction marker: %s", label, body)
	}
}

func TestReadOnlyAPIKeyReadsWithRedactedSecrets(t *testing.T) {
	node := testkit.NewNode(t, secretConfig)
	reader := createAPIKey(t, node, "reader", true)

	for _, path := range []string{"/api/config", "/api/config?source=running", "/api/config/vpn", "/api/config/wireguard", "/api/v1/config"} {
		status, body := apiKeyRequest(t, reader.Token, http.MethodGet, node.URL+path, nil)
		if status != http.StatusOK {
			t.Fatalf("read-only GET %s: %d: %s", path, status, body)
		}

		assertNoSecrets(t, path, body)
	}

	status, body := apiKeyRequest(t, reader.Token, http.MethodGet, node.URL+"/api/config/vpn", nil)
	if status != http.StatusOK || !bytes.Contains(body, []byte("cGVlcnB1YmxpYw==")) {
		t.Fatalf("read-only key lost public keys: %d: %s", status, body)
	}

	for _, path := range []string{"/api/apply/pending", "/api/system/version", "/api/config/schema/version"} {
		status, body := apiKeyRequest(t, reader.Token, http.MethodGet, node.URL+path, nil)
		if status != http.StatusOK {
			t.Fatalf("read-only GET %s: %d: %s", path, status, body)
		}
	}

	status, body = node.Do(t, http.MethodGet, "/api/auth/api-keys", nil)
	if status != http.StatusOK {
		t.Fatalf("list API keys: %d: %s", status, body)
	}

	keys := testkit.DecodeData[[]types.APIKey](t, body)
	if len(keys) != 1 || !keys[0].ReadOnly {
		t.Fatalf("listed API keys: %+v", keys)
	}
}

func TestReadOnlyAPIKeyRefusesWritesAndSensitiveReads(t *testing.T) {
	node := testkit.NewNode(t, secretConfig)
	reader := createAPIKey(t, node, "reader", true)

	calls := []apiKeyCall{
		{http.MethodPost, "/api/config/apply"},
		{http.MethodPost, "/api/v1/sessions"},
		{http.MethodPut, "/api/config/hostname"},
		{http.MethodPatch, "/api/v1/sessions/abc/hostname"},
		{http.MethodDelete, "/api/macros/abc"},
		{http.MethodGet, "/api/ws/exec"},
		{http.MethodGet, "/api/backup/export"},
		{http.MethodGet, "/api/config/diff"},
		{http.MethodGet, "/api/config/render-diff"},
		{http.MethodGet, "/api/macros/abc/diff"},
		{http.MethodGet, "/api/failures/abc/artifact"},
		{http.MethodGet, "/api/failures/abc/export"},
		{http.MethodGet, "/api/snapshots/abc/artifact"},
		{http.MethodGet, "/api/friends/hello?challenge=nonce"},
		{http.MethodGet, "/api/friends/poll"},
		{http.MethodGet, "/api/friends/edge/proxy/api/config"},
		{http.MethodGet, "/api/switches/core/plan"},
		{http.MethodGet, "/api/system/updates?refresh=1"},
		{http.MethodGet, "/api/auth/api-keys"},
	}

	for _, call := range calls {
		status, body := apiKeyRequest(t, reader.Token, call.method, node.URL+call.path, map[string]string{"hostname": "changed"})
		if status != http.StatusForbidden {
			t.Fatalf("read-only %s %s: %d: %s", call.method, call.path, status, body)
		}

		var response types.Response[any]
		if err := json.Unmarshal(body, &response); err != nil || response.ErrorText == "" {
			t.Fatalf("read-only %s %s refusal is not a JSON error: %s", call.method, call.path, body)
		}
	}

	status, body := node.Do(t, http.MethodGet, "/api/config", nil)
	if status != http.StatusOK || bytes.Contains(body, []byte("changed")) {
		t.Fatalf("config changed by a read-only key: %d: %s", status, body)
	}
}

func TestFullAPIKeyKeepsSecretsAndWrites(t *testing.T) {
	node := testkit.NewNode(t, secretConfig)
	full := createAPIKey(t, node, "automation", false)

	status, body := apiKeyRequest(t, full.Token, http.MethodGet, node.URL+"/api/config", nil)
	if status != http.StatusOK {
		t.Fatalf("full GET config: %d: %s", status, body)
	}

	for _, secret := range configSecrets {
		if !bytes.Contains(body, []byte(secret)) {
			t.Fatalf("full key config lost %q: %s", secret, body)
		}
	}

	status, body = apiKeyRequest(t, full.Token, http.MethodPut, node.URL+"/api/config/hostname", "rtr2")
	if status != http.StatusOK {
		t.Fatalf("full key PUT hostname: %d: %s", status, body)
	}
}
