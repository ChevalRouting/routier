package updates

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type releaseCase struct {
	in   string
	want Release
}

type jumpCase struct {
	running string
	target  string
	fail    string
}

func mustRelease(t *testing.T, s string) Release {
	t.Helper()
	r, err := ParseRelease(s)
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func TestParseRelease(t *testing.T) {
	cases := []releaseCase{
		{"3.24", Release{3, 24}},
		{"v3.23", Release{3, 23}},
		{"3.23.4\n", Release{3, 23}},
		{"3.24.0_alpha20260101", Release{3, 24}},
		{"10.2", Release{10, 2}},
	}

	for _, c := range cases {
		if got := mustRelease(t, c.in); got != c.want {
			t.Fatalf("ParseRelease(%q) = %v, want %v", c.in, got, c.want)
		}
	}

	for _, bad := range []string{"", "3", "edge", "3.x", "v3.24/main"} {
		if _, err := ParseRelease(bad); err == nil {
			t.Fatalf("ParseRelease(%q) accepted", bad)
		}
	}
}

func TestReadRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alpine-release")
	if err := os.WriteFile(path, []byte("3.23.4\n"), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadRelease(path)
	if err != nil || got != (Release{3, 23}) {
		t.Fatalf("ReadRelease = %v, %v", got, err)
	}
}

func TestReleaseOrder(t *testing.T) {
	if !mustRelease(t, "3.23").Less(mustRelease(t, "3.24")) || mustRelease(t, "3.24").Less(mustRelease(t, "3.24")) {
		t.Fatal("minor order")
	}

	if !mustRelease(t, "3.99").Less(mustRelease(t, "4.0")) || mustRelease(t, "4.0").Less(mustRelease(t, "3.99")) {
		t.Fatal("major order")
	}

	if mustRelease(t, "3.23").Next() != (Release{3, 24}) {
		t.Fatal("next")
	}
}

func TestCheckReleaseJump(t *testing.T) {
	supported := []string{"3.23", "3.24", "3.26"}
	cases := []jumpCase{
		{"3.23", "3.24", ""},
		{"3.24", "3.24", "not newer"},
		{"3.24", "3.23", "downgrades are not supported"},
		{"3.23", "3.25", "no packages for Alpine 3.25"},
		{"3.24", "3.26", "one Alpine release at a time"},
		{"3.23", "4.0", "no packages"},
	}

	for _, c := range cases {
		err := CheckReleaseJump(mustRelease(t, c.running), mustRelease(t, c.target), supported)
		if c.fail == "" {
			if err != nil {
				t.Fatalf("%s -> %s: %v", c.running, c.target, err)
			}

			continue
		}

		if err == nil || !strings.Contains(err.Error(), c.fail) {
			t.Fatalf("%s -> %s: got %v, want %q", c.running, c.target, err, c.fail)
		}
	}
}

func TestSupportedReleasesMatchKernelPins(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("..", "..", "..", "kernels"))
	if err != nil {
		t.Fatal(err)
	}

	var pins []string
	for _, e := range entries {
		pins = append(pins, e.Name())
	}

	sort.Strings(pins)
	if strings.Join(pins, " ") != strings.Join(SupportedReleases, " ") {
		t.Fatalf("SupportedReleases %v do not match kernels/ %v", SupportedReleases, pins)
	}
}

func TestRewriteRepositories(t *testing.T) {
	in := strings.Join([]string{
		"https://dl-cdn.alpinelinux.org/alpine/v3.23/main",
		"https://dl-cdn.alpinelinux.org/alpine/v3.23/community",
		"#https://dl-cdn.alpinelinux.org/alpine/v3.23/testing",
		"@mirror http://mirrors.example.net/pub/alpine/v3.23/main/",
		"https://routier.chevalrouting.org/repo/nightly",
		"https://routier.chevalrouting.org/repo/v3.23/stable",
		"/media/cdrom/apks",
		"https://packages.example.com/custom/v3.23/extra",
		"",
	}, "\n")

	out, changes, err := RewriteRepositories(in, mustRelease(t, "3.23"), mustRelease(t, "3.24"))
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Join([]string{
		"https://dl-cdn.alpinelinux.org/alpine/v3.24/main",
		"https://dl-cdn.alpinelinux.org/alpine/v3.24/community",
		"#https://dl-cdn.alpinelinux.org/alpine/v3.23/testing",
		"@mirror http://mirrors.example.net/pub/alpine/v3.24/main/",
		"https://routier.chevalrouting.org/repo/v3.24/nightly",
		"https://routier.chevalrouting.org/repo/v3.24/stable",
		"/media/cdrom/apks",
		"https://packages.example.com/custom/v3.23/extra",
		"",
	}, "\n")

	if out != want {
		t.Fatalf("rewrite:\n%s\nwant:\n%s", out, want)
	}

	if len(changes) != 5 {
		t.Fatalf("got %d changes: %+v", len(changes), changes)
	}

	if changes[0].Old != "https://dl-cdn.alpinelinux.org/alpine/v3.23/main" || changes[0].New != "https://dl-cdn.alpinelinux.org/alpine/v3.24/main" {
		t.Fatalf("first change %+v", changes[0])
	}
}

func TestRewriteRepositoriesRefusals(t *testing.T) {
	from, to := mustRelease(t, "3.23"), mustRelease(t, "3.24")
	cases := map[string]string{
		"https://example.com/other/repo\n":                                                                       "no Alpine v3.23 repository",
		"https://dl-cdn.alpinelinux.org/alpine/v3.22/main\n":                                                     "pinned to v3.22",
		"https://dl-cdn.alpinelinux.org/alpine/v3.23/main\nhttps://dl-cdn.alpinelinux.org/alpine/edge/testing\n": "follows edge",
		"https://dl-cdn.alpinelinux.org/alpine/v3.23/main\nhttps://r.example/repo/v3.22/nightly\n":               "pinned to v3.22",
		"# https://dl-cdn.alpinelinux.org/alpine/v3.23/main\n":                                                   "no Alpine v3.23 repository",
	}

	for in, fail := range cases {
		_, _, err := RewriteRepositories(in, from, to)
		if err == nil || !strings.Contains(err.Error(), fail) {
			t.Fatalf("%q: got %v, want %q", in, err, fail)
		}
	}
}

func TestRewriteRepositoriesResumes(t *testing.T) {
	in := "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\nhttps://dl-cdn.alpinelinux.org/alpine/v3.23/community\nhttps://r.example/repo/v3.24/nightly\n"
	want := "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\nhttps://dl-cdn.alpinelinux.org/alpine/v3.24/community\nhttps://r.example/repo/v3.24/nightly\n"
	out, changes, err := RewriteRepositories(in, mustRelease(t, "3.23"), mustRelease(t, "3.24"))
	if err != nil || out != want || len(changes) != 1 {
		t.Fatalf("resume: %q %+v %v", out, changes, err)
	}
}

func TestPinRoutierRepositories(t *testing.T) {
	in := "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\nhttps://routier.chevalrouting.org/repo/nightly\nhttps://routier.chevalrouting.org/repo/v3.24/stable\n/media/usb/apks\n"
	want := "https://dl-cdn.alpinelinux.org/alpine/v3.24/main\nhttps://routier.chevalrouting.org/repo/v3.24/nightly\nhttps://routier.chevalrouting.org/repo/v3.24/stable\n/media/usb/apks\n"
	if got := PinRoutierRepositories(in, mustRelease(t, "3.24")); got != want {
		t.Fatalf("pin:\n%s\nwant:\n%s", got, want)
	}
}
