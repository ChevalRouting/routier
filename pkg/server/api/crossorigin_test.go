package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	webdb "github.com/ChevalRouting/routier/pkg/db"
	appctx "github.com/ChevalRouting/routier/pkg/server/api/app"
	"github.com/golang-jwt/jwt/v5"
)

const hubOrigin = "https://board.example.test"

type crossOriginCase struct {
	name    string
	method  string
	target  string
	body    string
	headers map[string]string
	status  int
}

func crossOriginRouter(t *testing.T) (http.Handler, []byte) {
	t.Helper()
	dir := t.TempDir()
	db, err := webdb.InitDB(context.Background(), filepath.Join(dir, "web.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })
	secret := []byte("cross-origin-test-secret")
	app := &appctx.App{DB: db, ConfigPath: filepath.Join(dir, "config.yml"), JWTSecret: secret, Validator: appctx.NewValidator()}
	return buildRouter(app, nil), secret
}

func signedToken(t *testing.T, secret []byte) string {
	t.Helper()
	claims := jwt.MapClaims{"sub": "routier", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}

	return signed
}

func serveCrossOrigin(handler http.Handler, tc crossOriginCase) *httptest.ResponseRecorder {
	request := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
	request.Header.Set("Origin", hubOrigin)
	for name, value := range tc.headers {
		request.Header.Set(name, value)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestCrossOriginBearerSessions(t *testing.T) {
	handler, secret := crossOriginRouter(t)
	bearer := map[string]string{"Authorization": "Bearer " + signedToken(t, secret)}
	cases := []crossOriginCase{
		{"login preflight", http.MethodOptions, "/api/auth/login", "", map[string]string{"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type"}, http.StatusNoContent},
		{"api preflight", http.MethodOptions, "/api/auth/api-keys", "", map[string]string{"Access-Control-Request-Method": "GET", "Access-Control-Request-Headers": "authorization"}, http.StatusNoContent},
		{"probe", http.MethodGet, "/api/v1/docs/", "", nil, http.StatusOK},
		{"rejected login", http.MethodPost, "/api/auth/login", `{"username":"guest","password":"wrong-password"}`, map[string]string{"Content-Type": "application/json"}, http.StatusUnauthorized},
		{"missing token", http.MethodGet, "/api/auth/api-keys", "", nil, http.StatusUnauthorized},
		{"forged token", http.MethodGet, "/api/auth/api-keys", "", map[string]string{"Authorization": "Bearer " + signedToken(t, []byte("other-secret"))}, http.StatusUnauthorized},
		{"bearer token", http.MethodGet, "/api/auth/api-keys", "", bearer, http.StatusOK},
	}

	for _, tc := range cases {
		response := serveCrossOrigin(handler, tc)
		header := response.Header()
		if response.Code != tc.status {
			t.Errorf("%s: status %d, want %d: %s", tc.name, response.Code, tc.status, response.Body.String())
		}

		if header.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(header.Get("Access-Control-Allow-Headers"), "Authorization") {
			t.Errorf("%s: browser cannot read the answer: %v", tc.name, header)
		}

		if header.Get("Access-Control-Allow-Credentials") != "" || header.Get("Set-Cookie") != "" {
			t.Errorf("%s: cross-origin answers must not carry ambient credentials: %v", tc.name, header)
		}
	}
}
