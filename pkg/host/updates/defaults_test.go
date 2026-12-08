package updates

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

var release324 = Release{Major: 3, Minor: 24}

func TestPackagesFromBuildRepositories(t *testing.T) {
	content := "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\nhttps://dl-cdn.alpinelinux.org/alpine/v3.24/community\nhttps://routier.chevalrouting.org/repo/v3.24/stable\n"
	repos := PackagesFromRepositories(content, release324)
	if repos == nil {
		t.Fatal("standard repositories not recognised")
	}

	if repos.Mirror != "" || repos.Alpine != nil || repos.Routier == nil || repos.Routier.URL != "" || repos.Routier.Channel != config.RoutierChannelStable || len(repos.Extra) != 0 {
		t.Fatalf("got %+v routier %+v", repos, repos.Routier)
	}
}

func TestPackagesFromCustomRepositories(t *testing.T) {
	content := "# mirrors\nhttps://mirror.example.net/alpine/v3.24/main\n\n@testing https://mirror.example.net/alpine/edge/testing\n/var/lib/packages\n"
	repos := PackagesFromRepositories(content, release324)
	if repos == nil {
		t.Fatal("custom repositories not recognised")
	}

	want := []string{"https://mirror.example.net/alpine/v3.24/main", "@testing https://mirror.example.net/alpine/edge/testing", "/var/lib/packages"}
	if got := repos.Lines("v3.24"); !slices.Equal(got, want) || repos.Routier.Channel != config.RoutierChannelNone {
		t.Fatalf("lines %q routier %+v", got, repos.Routier)
	}
}

func TestPackagesFromUnrepresentableRepositories(t *testing.T) {
	for _, content := range []string{
		"",
		"https://routier.chevalrouting.org/repo/v3.24/nightly\nhttps://dl-cdn.alpinelinux.org/alpine/v3.24/main\n",
		"https://dl-cdn.alpinelinux.org/alpine/v3.23/main\n",
	} {
		if repos := PackagesFromRepositories(content, release324); repos != nil {
			t.Errorf("%q gave %+v", content, repos)
		}
	}
}

func TestHostPackages(t *testing.T) {
	root := t.TempDir()
	if HostPackages(root) != nil {
		t.Fatal("packages without files")
	}

	if err := os.MkdirAll(filepath.Join(root, "etc/apk"), 0755); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"etc/alpine-release":   "3.24.4\n",
		"etc/apk/repositories": "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\nhttps://dl-cdn.alpinelinux.org/alpine/v3.24/community\nhttps://routier.chevalrouting.org/repo/v3.24/nightly\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	p := HostPackages(root)
	if p == nil || p.Repositories == nil || p.Repositories.RoutierChannel() != config.RoutierChannelNightly || p.VRF != "" || p.Proxy != "" {
		t.Fatalf("got %+v", p)
	}
}
