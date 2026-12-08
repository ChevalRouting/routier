package updates

import (
	"context"
	"slices"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestAPKCommandDefault(t *testing.T) {
	cmd := APKFor(nil).Command(context.Background(), "update")
	if got := cmd.Args; !slices.Equal(got, []string{"apk", "update"}) {
		t.Fatalf("args %q", got)
	}

	if cmd.Env != nil {
		t.Fatalf("env %q", cmd.Env)
	}
}

func TestAPKCommandVRFAndProxy(t *testing.T) {
	apk := APKFor(&config.PackagesConfig{VRF: "mgmt", Proxy: "http://proxy.example.net:3128"})
	cmd := apk.Command(context.Background(), "upgrade", "--available")
	if got := cmd.Args; !slices.Equal(got, []string{"ip", "vrf", "exec", "mgmt", "apk", "upgrade", "--available"}) {
		t.Fatalf("args %q", got)
	}

	for _, want := range []string{"http_proxy=http://proxy.example.net:3128", "https_proxy=http://proxy.example.net:3128"} {
		if !slices.Contains(cmd.Env, want) {
			t.Errorf("missing %s in env", want)
		}
	}
}

func TestLoadAPKWithoutConfig(t *testing.T) {
	if apk := LoadAPK(t.TempDir() + "/missing.yml"); apk != (APK{}) {
		t.Fatalf("got %+v", apk)
	}
}
