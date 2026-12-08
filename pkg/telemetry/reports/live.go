package reports

import (
	"context"
	"time"
)

const liveHistory = 24 * time.Hour

type Point struct {
	TS     int64   `json:"ts"`
	InBps  float64 `json:"in_bps"`
	OutBps float64 `json:"out_bps"`
}

type LiveWatch struct {
	Watch      Watch   `json:"watch"`
	MonthStart int64   `json:"month_start"`
	CurrentIn  float64 `json:"current_in_bps"`
	CurrentOut float64 `json:"current_out_bps"`
	History    []Point `json:"history"`
}

func Live(ctx context.Context, store Store, spec WatchSpec, now time.Time) (LiveWatch, error) {
	month := MonthToDate(now)
	watch, err := buildWatch(ctx, store, Spec{Period: PeriodMonthly, Start: month.Start, End: month.End, Top: 5}, spec, nil)
	if err != nil {
		return LiveWatch{}, err
	}

	live := LiveWatch{Watch: watch, MonthStart: month.Start.Unix(), History: []Point{}}
	buckets, err := store.Traffic(ctx, WatchKey(spec.Name), now.Add(-liveHistory).Unix(), now.Unix())
	if err != nil {
		return live, err
	}

	for _, b := range buckets {
		live.History = append(live.History, Point{TS: b.TS, InBps: bucketBps(b.Rx), OutBps: bucketBps(b.Tx)})
	}

	if n := len(live.History); n > 0 {
		live.CurrentIn, live.CurrentOut = live.History[n-1].InBps, live.History[n-1].OutBps
	}

	return live, nil
}
