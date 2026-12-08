package reports

import (
	"math"
	"sort"
	"time"
)

type Rates struct {
	PeakBps float64
	PeakAt  time.Time
	PctIn   float64
	PctOut  float64
	Rx      uint64
	Tx      uint64
}

func bucketBps(bytes uint64) float64 {
	return float64(bytes) * 8 / BucketSeconds
}

func percentileOf(values []float64, percent int) float64 {
	if len(values) == 0 {
		return 0
	}

	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	index := int(math.Ceil(float64(percent)/100*float64(len(sorted)))) - 1
	return sorted[max(index, 0)]
}

func RatesOf(buckets []Bucket, percent int) Rates {
	var r Rates
	in := make([]float64, 0, len(buckets))
	out := make([]float64, 0, len(buckets))
	for _, b := range buckets {
		r.Rx += b.Rx
		r.Tx += b.Tx
		rx, tx := bucketBps(b.Rx), bucketBps(b.Tx)
		in, out = append(in, rx), append(out, tx)
		if peak := max(rx, tx); peak > r.PeakBps {
			r.PeakBps, r.PeakAt = peak, time.Unix(b.TS, 0)
		}
	}

	r.PctIn, r.PctOut = percentileOf(in, percent), percentileOf(out, percent)
	return r
}
