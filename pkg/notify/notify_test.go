package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/mail"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
)

func TestSamplesRender(t *testing.T) {
	site := Site{Router: "rt1.example.net", BaseURL: "https://rt1.example.net"}
	now := time.Date(2026, 3, 9, 7, 0, 0, 0, time.UTC)
	for _, kind := range Kinds {
		message, err := mail.Render(Sample(site, kind, now), "ops@example.net")
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}

		if message.Subject == "" || !strings.Contains(message.HTML, "rt1.example.net") || !strings.Contains(message.Body, "rt1.example.net") {
			t.Fatalf("%s: incomplete message %q", kind, message.Subject)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[uint64]string{0: "0 B", 999: "999 B", 1500: "1.5 kB", 132_000_000_000: "132 GB", 4_200_000_000_000: "4.2 TB"}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Fatalf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestEmptyWatchHasNoPeakDate(t *testing.T) {
	site := Site{Router: "rt1.example.net"}
	report := sampleReport("daily", time.Date(2026, 3, 9, 7, 0, 0, 0, time.UTC))
	report.Watches[0] = reports.Watch{Name: "idle", Interface: "wan"}
	message, err := mail.Render(ReportEmail(site, report), "ops@example.net")
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(message.Body, "0001") || !strings.Contains(message.Body, "no traffic") {
		t.Fatalf("an idle watch should say no traffic:\n%s", message.Body)
	}
}

func TestOrdinal(t *testing.T) {
	for n, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 11: "11th", 12: "12th", 22: "22nd", 90: "90th", 95: "95th", 99: "99th", 100: "100th"} {
		if got := ordinal(n); got != want {
			t.Fatalf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
}
