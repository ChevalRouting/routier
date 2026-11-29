package updates

import (
	"strings"
	"testing"
)

const simulatedRelease = `fetch https://dl-cdn.alpinelinux.org/alpine/v3.24/main/x86_64/APKINDEX.tar.gz
(  1/304) Upgrading musl (1.2.5-r24 -> 1.2.6-r3)
(  6/304) Replacing alpine-keys (2.6-r0 -> 2.6-r0)
(  7/304) Upgrading alpine-release (3.23.8-r0 -> 3.24.4-r0)
(141/304) Upgrading linux-stable (7.0.10-r0 -> 7.1.5-r0)
(163/304) Upgrading frr (10.5.3-r1 -> 10.6.1-r0)
(194/304) Downgrading keepalived (2.3.4-r3 -> 2.3.4-r2)
(200/304) Installing libfoo (1.0-r0)
(276/304) Upgrading routier (0.0.5-r901 -> 0.0.5-r910)
(278/304) Replacing routier-kernel-stable (0.0.5-r901 -> 0.0.5-r901)
(300/304) Purging nettle (3.10.2-r0)
OK: 1131.9 MiB in 300 packages
`

func TestParsePlan(t *testing.T) {
	plan := ParsePlan(simulatedRelease)
	if len(plan.Steps) != 10 {
		t.Fatalf("got %d steps: %+v", len(plan.Steps), plan.Steps)
	}

	frr, ok := plan.Find("frr")
	if !ok || frr.Action != ActionUpgrade || frr.Old != "10.5.3-r1" || frr.New != "10.6.1-r0" {
		t.Fatalf("frr = %+v", frr)
	}

	if s, _ := plan.Find("nettle"); s.Action != ActionPurge || s.Old != "3.10.2-r0" || s.New != "" {
		t.Fatalf("nettle = %+v", s)
	}

	if s, _ := plan.Find("libfoo"); s.Action != ActionInstall || s.New != "1.0-r0" || s.String() != "libfoo 1.0-r0 (new)" {
		t.Fatalf("libfoo = %+v", s)
	}

	if plan.Count(ActionUpgrade) != 5 || plan.Count(ActionDowngrade) != 1 || plan.Count(ActionPurge) != 1 {
		t.Fatalf("counts upgrade=%d downgrade=%d purge=%d", plan.Count(ActionUpgrade), plan.Count(ActionDowngrade), plan.Count(ActionPurge))
	}

	if got := strings.Join(plan.Names(ActionDowngrade), ","); got != "keepalived" {
		t.Fatalf("downgrades %s", got)
	}

	if !plan.Replaces("routier") || !plan.Replaces("routier-kernel-stable") || !plan.Replaces("keepalived") || plan.Replaces("libfoo") || plan.Replaces("missing") {
		t.Fatal("Replaces")
	}
}

func TestParsePlanKeepsLastStepOfAName(t *testing.T) {
	plan := ParsePlan("(1/1) Upgrading apk-tools (3.0.9-r0 -> 3.0.10-r0)\n(1/2) Upgrading apk-tools (3.0.10-r0 -> 3.0.11-r0)\n(2/2) Upgrading musl (1 -> 2)\n")
	if len(plan.Steps) != 2 || plan.Steps[0].New != "3.0.11-r0" {
		t.Fatalf("steps %+v", plan.Steps)
	}
}

func TestCheckReleasePlan(t *testing.T) {
	target := Release{3, 24}
	plan := ParsePlan(simulatedRelease)
	if err := CheckReleasePlan(plan, target, []string{"routier", "routier-kernel-stable"}); err != nil {
		t.Fatal(err)
	}

	if err := CheckReleasePlan(plan, target, []string{"routier-openrc"}); err == nil || !strings.Contains(err.Error(), "--packages") {
		t.Fatalf("missing routier-openrc: %v", err)
	}

	if err := CheckReleasePlan(plan, Release{3, 25}, nil); err == nil || !strings.Contains(err.Error(), "alpine-release") {
		t.Fatalf("wrong target: %v", err)
	}

	if err := CheckReleasePlan(Plan{}, target, nil); err == nil {
		t.Fatal("empty plan accepted")
	}
}
