package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
	"github.com/ChevalRouting/routier/pkg/types"
)

func TestReportFromStoredFlows(t *testing.T) {
	ctx := context.Background()
	database, err := InitDB(ctx, filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = database.Close() }()

	day := time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC)
	at := day.Add(10 * time.Hour).Unix()
	flows := []types.Flow{
		{Start: at, End: at + 30, InIf: "wan", OutIf: "lan", Family: 6, Proto: 6, Src: "2001:db8::1", Dst: "2001:db8:1::2", SrcPort: 443, DstPort: 50000, Packets: 1000, Bytes: 3_000_000},
		{Start: at, End: at + 40, InIf: "lan", OutIf: "wan", Family: 4, Proto: 17, Src: "192.0.2.10", Dst: "198.51.100.1", SrcPort: 40000, DstPort: 53, Packets: 10, Bytes: 1_000},
	}

	if err := InsertFlows(ctx, database, flows); err != nil {
		t.Fatal(err)
	}

	store := NewReportStore(database)
	watches := []reports.WatchSpec{{Name: "lan to wan", Interface: "lan", Peer: "wan", Device: "lan", PeerDev: "wan"}}
	sources := []reports.WatchSource{watches[0].Source()}
	for range 4 {
		if err := reports.RollupBuckets(ctx, store, sources, day.Add(11*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	if err := reports.RollupHours(ctx, store, day.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	if ready, err := reports.Ready(ctx, store, sources, day.Add(10*time.Hour+50*time.Minute)); err != nil || !ready {
		t.Fatalf("rollups should cover the morning: %v %v", ready, err)
	}

	if ready, _ := reports.Ready(ctx, store, sources, day.Add(24*time.Hour)); ready {
		t.Fatal("5 minute rollups stop at 11:00, the day cannot be ready")
	}

	report, err := reports.Build(ctx, store, reports.Spec{Router: "rt1", Period: reports.PeriodDaily, Start: day, End: day.Add(24 * time.Hour), Top: 10, Watches: watches})
	if err != nil {
		t.Fatal(err)
	}

	if report.Totals.Bytes != 3_001_000 || report.Totals.Speakers != 4 || len(report.Families) != 2 {
		t.Fatalf("totals %+v families %+v", report.Totals, report.Families)
	}

	if report.Totals.PeakBps != float64(3_001_000)*8/reports.BucketSeconds {
		t.Fatalf("peak %v", report.Totals.PeakBps)
	}

	watch := report.Watches[0]
	if watch.Forward != 1_000 || watch.Reverse != 3_000_000 || len(watch.Speakers) != 4 {
		t.Fatalf("watch %+v", watch)
	}

	if len(report.Services) == 0 || report.Services[0].Port != 443 {
		t.Fatalf("services %+v", report.Services)
	}

	id, err := store.SaveReport(ctx, report)
	if err != nil {
		t.Fatal(err)
	}

	again, err := store.SaveReport(ctx, report)
	if err != nil || again != id {
		t.Fatalf("saving the same period twice gave ids %d and %d (%v)", id, again, err)
	}

	stored, err := GetReport(ctx, database, id)
	if err != nil || stored.Report.Totals.Bytes != report.Totals.Bytes || stored.Report.ID != id {
		t.Fatalf("stored report %+v (%v)", stored.Report, err)
	}
}
