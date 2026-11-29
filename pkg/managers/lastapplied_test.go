package managers

import (
	"path/filepath"
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
)

func TestWriteLastAppliedReportsChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "last-applied.yml")
	first := &config.Config{Hostname: "rt1"}
	second := &config.Config{Hostname: "rt2"}

	if !writeLastApplied(path, first) {
		t.Fatal("first write not reported as a change")
	}

	if writeLastApplied(path, first) {
		t.Fatal("identical config reported as a change")
	}

	if !writeLastApplied(path, second) {
		t.Fatal("different config not reported as a change")
	}
}

type shouldArmCase struct {
	name          string
	timeout       int
	snapID        string
	changed       []string
	configChanged bool
	want          bool
}

func TestShouldArm(t *testing.T) {
	cases := []shouldArmCase{
		{name: "rendered file changed", timeout: 60, snapID: "s", changed: []string{"frr/frr.conf"}, want: true},
		{name: "only interfaces changed", timeout: 240, snapID: "s", configChanged: true, want: true},
		{name: "nothing changed", timeout: 60, snapID: "s"},
		{name: "no confirm requested", snapID: "s", changed: []string{"frr/frr.conf"}, configChanged: true},
		{name: "no snapshot", timeout: 60, configChanged: true},
	}

	for _, c := range cases {
		if got := shouldArm(c.timeout, c.snapID, c.changed, c.configChanged); got != c.want {
			t.Errorf("%s: shouldArm = %v, want %v", c.name, got, c.want)
		}
	}
}
