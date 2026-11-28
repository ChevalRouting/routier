package vrflisten

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
)

type fakeBinder struct {
	fail    map[string]error
	address map[string]string
}

func (b *fakeBinder) listen(ctx context.Context, listener config.WebVRFListener) (net.Listener, error) {
	if err := b.fail[Key(listener)]; err != nil {
		return nil, err
	}

	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	b.address[Key(listener)] = ln.Addr().String()
	return ln, nil
}

func okHandler(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, "routier")
}

func get(address string) (string, error) {
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://" + address + "/")
	if err != nil {
		return "", err
	}

	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return string(body), err
}

func newTestManager(t *testing.T) (*Manager, *fakeBinder) {
	t.Helper()
	binder := &fakeBinder{fail: map[string]error{}, address: map[string]string{}}
	manager := NewManager(http.HandlerFunc(okHandler), nil, binder.listen)
	t.Cleanup(manager.Close)
	return manager, binder
}

func TestManagerServesOnlyListedSources(t *testing.T) {
	manager, binder := newTestManager(t)
	allowed := config.WebVRFListener{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"127.0.0.0/8"}}
	refused := config.WebVRFListener{VRF: "infra", Address: "192.0.2.10", Port: 8081, Allow: []string{"192.0.2.0/24"}}
	manager.Apply(context.Background(), []config.WebVRFListener{allowed, refused})
	if body, err := get(binder.address[Key(allowed)]); err != nil || body != "routier" {
		t.Fatalf("allowed source: body %q, err %v", body, err)
	}

	if _, err := get(binder.address[Key(refused)]); err == nil {
		t.Fatal("unlisted source must be refused")
	}

	refused.Allow = []string{"127.0.0.1/32"}
	manager.Apply(context.Background(), []config.WebVRFListener{refused})
	if body, err := get(binder.address[Key(refused)]); err != nil || body != "routier" {
		t.Fatalf("updated allow list: body %q, err %v", body, err)
	}

	if running := manager.Running(); len(running) != 1 || running[0] != Key(refused) {
		t.Fatalf("removed listener must be closed, running %v", running)
	}
}

func TestManagerRetriesListenersThatCannotBind(t *testing.T) {
	manager, binder := newTestManager(t)
	listener := config.WebVRFListener{VRF: "infra", Address: "192.0.2.10", Port: 8080, Allow: []string{"127.0.0.0/8"}}
	binder.fail[Key(listener)] = errors.New("cannot assign requested address")
	manager.Apply(context.Background(), []config.WebVRFListener{listener})
	if running := manager.Running(); len(running) != 0 {
		t.Fatalf("failed bind must not run, got %v", running)
	}

	delete(binder.fail, Key(listener))
	manager.Reconcile(context.Background())
	if body, err := get(binder.address[Key(listener)]); err != nil || body != "routier" {
		t.Fatalf("retried listener: body %q, err %v", body, err)
	}
}

func TestManagerFollowsTheAppliedConfig(t *testing.T) {
	manager, _ := newTestManager(t)
	dir := t.TempDir()
	applied, fallback := filepath.Join(dir, "last-applied.yml"), filepath.Join(dir, "config.yml")
	if err := os.WriteFile(fallback, []byte("version: v5.0.0\nhostname: rt\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state := manager.poll(context.Background(), watchState{}, applied, fallback)
	if state.path != fallback || len(manager.Running()) != 0 {
		t.Fatalf("fallback config: state %+v, running %v", state, manager.Running())
	}

	content := "version: v5.0.0\nhostname: rt\nweb:\n  vrf_listeners:\n    - vrf: infra\n      address: 192.0.2.10\n      port: 8080\n      allow: [127.0.0.0/8]\n"
	if err := os.WriteFile(applied, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	state = manager.poll(context.Background(), state, applied, fallback)
	if running := manager.Running(); state.path != applied || len(running) != 1 || running[0] != "infra|192.0.2.10:8080" {
		t.Fatalf("applied config: state %+v, running %v", state, running)
	}
}
