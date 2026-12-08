package reports

import (
	"testing"
	"time"
)

func TestCounterBytesSplitsSamplesAcrossBuckets(t *testing.T) {
	counters := []Counter{{TS: 0, Rx: 0, Tx: 0}, {TS: 600, Rx: 600, Tx: 1200}}
	rx, tx := counterBytes(counters, 300, 600)
	if rx != 300 || tx != 600 {
		t.Fatalf("got rx %d tx %d, want 300 and 600", rx, tx)
	}
}

func TestCounterBytesSkipsCounterResets(t *testing.T) {
	counters := []Counter{{TS: 0, Rx: 900}, {TS: 60, Rx: 10}, {TS: 120, Rx: 70}}
	if rx, _ := counterBytes(counters, 0, 300); rx != 60 {
		t.Fatalf("got rx %d, want 60", rx)
	}
}

func TestPercentileDropsTheTopSamples(t *testing.T) {
	values := make([]float64, 100)
	for i := range values {
		values[i] = float64(i + 1)
	}

	if got := percentileOf(values, 95); got != 95 {
		t.Fatalf("p95 = %v, want 95", got)
	}

	if got := percentileOf(values, 90); got != 90 {
		t.Fatalf("p90 = %v, want 90", got)
	}

	if got := percentileOf(values, 100); got != 100 {
		t.Fatalf("p100 = %v, want the maximum", got)
	}

	if got := percentileOf(nil, 95); got != 0 {
		t.Fatalf("p95 of nothing = %v", got)
	}
}

func TestRatesOfConvertsBucketsToBits(t *testing.T) {
	rates := RatesOf([]Bucket{{TS: 0, Rx: 375_000_000, Tx: 37_500_000}, {TS: 300, Rx: 37_500_000}}, 95)
	if rates.PeakBps != 1e7 || rates.PeakAt.Unix() != 0 || rates.Rx != 412_500_000 {
		t.Fatalf("unexpected rates %+v", rates)
	}
}

func TestPairBytesSplitsDirections(t *testing.T) {
	samples := []FlowSample{
		{InIf: "lan", OutIf: "wan", Bytes: 10},
		{InIf: "wan", OutIf: "lan", Bytes: 30},
		{InIf: "wan", OutIf: "dmz", Bytes: 99},
	}

	if forward, reverse := pairBytes(samples, "lan", "wan"); forward != 10 || reverse != 30 {
		t.Fatalf("got %d %d", forward, reverse)
	}
}

func TestRollupHourKeepsServicePortAndSpeakers(t *testing.T) {
	rollup := rollupHour(3600, []FlowSample{
		{InIf: "wan", OutIf: "lan", Family: 6, Proto: protoTCP, Src: "2001:db8::1", Dst: "2001:db8::2", SrcPort: 443, DstPort: 50000, Bytes: 100, Packets: 1},
		{InIf: "lan", OutIf: "wan", Family: 6, Proto: protoTCP, Src: "2001:db8::2", Dst: "2001:db8::1", SrcPort: 50000, DstPort: 443, Bytes: 20, Packets: 1},
	})

	if len(rollup.Services) != 1 || rollup.Services[0].Port != 443 || rollup.Services[0].Bytes != 120 {
		t.Fatalf("services %+v", rollup.Services)
	}

	if len(rollup.Paths) != 2 || len(rollup.Speakers) != 4 {
		t.Fatalf("paths %+v speakers %+v", rollup.Paths, rollup.Speakers)
	}
}

func TestLastCompleteWindows(t *testing.T) {
	now := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	cases := map[string][2]string{
		PeriodDaily:   {"2026-12-08", "2026-12-09"},
		PeriodWeekly:  {"2026-11-30", "2026-12-07"},
		PeriodMonthly: {"2026-11-01", "2026-12-01"},
	}

	for period, want := range cases {
		w := LastComplete(period, now)
		if w.Start.Format(time.DateOnly) != want[0] || w.End.Format(time.DateOnly) != want[1] {
			t.Fatalf("%s window %s to %s, want %v", period, w.Start, w.End, want)
		}
	}
}

func TestDueWaitsForTheHour(t *testing.T) {
	early := time.Date(2026, 12, 9, 6, 59, 0, 0, time.UTC)
	if due := Due([]string{PeriodDaily}, 7, early); len(due) != 0 {
		t.Fatalf("reports due before the hour: %+v", due)
	}

	if due := Due([]string{PeriodDaily, PeriodMonthly}, 7, early.Add(time.Minute)); len(due) != 2 {
		t.Fatalf("want two windows, got %+v", due)
	}
}
