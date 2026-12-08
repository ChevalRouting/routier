package reports

import (
	"context"
	"sort"
	"time"
)

const (
	BucketSeconds      = 300
	hourSeconds        = 3600
	hourlyName         = "hourly"
	fiveMinuteName     = "5m"
	TotalWatch         = ""
	flowLag            = 2 * time.Minute
	counterLag         = 3 * time.Minute
	maxHoursPerRun     = 24
	maxBucketsPerRun   = 288
	firstBucketBacklog = 72 * time.Hour
	speakersPerPair    = 50
	servicesPerHour    = 50
	protoTCP           = 6
	protoUDP           = 17
	protoSCTP          = 132
)

type WatchSource struct {
	Key       string
	Interface string
	Peer      string
}

func WatchKey(name string) string {
	return "watch:" + name
}

func RollupHours(ctx context.Context, store Store, now time.Time) error {
	done, err := store.RollupDone(ctx, hourlyName)
	if err != nil || done == 0 {
		oldest, oerr := store.OldestFlowEnd(ctx)
		if oerr != nil || oldest == 0 {
			return oerr
		}

		done = oldest - oldest%hourSeconds - hourSeconds
	}

	limit := now.Add(-flowLag).Unix()
	for range maxHoursPerRun {
		hour := done + hourSeconds
		if hour+hourSeconds > limit {
			return nil
		}

		samples, err := store.FlowsEndedBetween(ctx, hour, hour+hourSeconds)
		if err != nil {
			return err
		}

		if err := store.SaveHour(ctx, rollupHour(hour, samples)); err != nil {
			return err
		}

		if err := store.SetRollupDone(ctx, hourlyName, hour); err != nil {
			return err
		}

		done = hour
	}

	return nil
}

type pathKey struct {
	in, out string
	family  int
}

type speakerKey struct {
	in, out, address string
}

type serviceKey struct {
	proto uint8
	port  uint16
}

func servicePort(s FlowSample) uint16 {
	if s.Proto != protoTCP && s.Proto != protoUDP && s.Proto != protoSCTP {
		return 0
	}

	return min(s.SrcPort, s.DstPort)
}

func rollupHour(hour int64, samples []FlowSample) HourRollup {
	paths := map[pathKey]*PathTotal{}
	speakers := map[speakerKey]*SpeakerTotal{}
	services := map[serviceKey]uint64{}
	for _, s := range samples {
		pk := pathKey{s.InIf, s.OutIf, int(s.Family)}
		path := paths[pk]
		if path == nil {
			path = &PathTotal{InIf: s.InIf, OutIf: s.OutIf, Family: int(s.Family)}
			paths[pk] = path
		}

		path.Bytes += s.Bytes
		path.Packets += s.Packets
		speakerAt(speakers, s.InIf, s.OutIf, s.Src).Sent += s.Bytes
		speakerAt(speakers, s.InIf, s.OutIf, s.Dst).Recv += s.Bytes
		services[serviceKey{s.Proto, servicePort(s)}] += s.Bytes
	}

	rollup := HourRollup{Hour: hour}
	for _, path := range paths {
		rollup.Paths = append(rollup.Paths, *path)
	}

	rollup.Speakers = topSpeakersPerPair(speakers)
	for key, bytes := range services {
		rollup.Services = append(rollup.Services, Service{Proto: key.proto, Port: key.port, Bytes: bytes})
	}

	sort.Slice(rollup.Services, func(i, j int) bool { return rollup.Services[i].Bytes > rollup.Services[j].Bytes })
	rollup.Services = rollup.Services[:min(len(rollup.Services), servicesPerHour)]
	return rollup
}

func speakerAt(speakers map[speakerKey]*SpeakerTotal, in, out, address string) *SpeakerTotal {
	key := speakerKey{in, out, address}
	speaker := speakers[key]
	if speaker == nil {
		speaker = &SpeakerTotal{InIf: in, OutIf: out, Address: address}
		speakers[key] = speaker
	}

	return speaker
}

func topSpeakersPerPair(speakers map[speakerKey]*SpeakerTotal) []SpeakerTotal {
	pairs := map[[2]string][]SpeakerTotal{}
	for _, speaker := range speakers {
		pair := [2]string{speaker.InIf, speaker.OutIf}
		pairs[pair] = append(pairs[pair], *speaker)
	}

	var out []SpeakerTotal
	for _, list := range pairs {
		sort.Slice(list, func(i, j int) bool { return list[i].Sent+list[i].Recv > list[j].Sent+list[j].Recv })
		out = append(out, list[:min(len(list), speakersPerPair)]...)
	}

	return out
}

func bucketState(key string) string {
	return fiveMinuteName + ":" + key
}

func RollupBuckets(ctx context.Context, store Store, watches []WatchSource, now time.Time) error {
	for _, source := range append([]WatchSource{{Key: TotalWatch}}, watches...) {
		if err := rollupSource(ctx, store, source, now); err != nil {
			return err
		}
	}

	return nil
}

func rollupSource(ctx context.Context, store Store, source WatchSource, now time.Time) error {
	done, err := store.RollupDone(ctx, bucketState(source.Key))
	first := now.Add(-firstBucketBacklog).Unix()
	if err != nil || done < first {
		done = first - first%BucketSeconds - BucketSeconds
	}

	limit := now.Add(-counterLag).Unix()
	for range maxBucketsPerRun {
		start := done + BucketSeconds
		if start+BucketSeconds > limit {
			return nil
		}

		bucket, err := sourceBucket(ctx, store, source, start)
		if err != nil {
			return err
		}

		if err := store.SaveTraffic(ctx, source.Key, bucket); err != nil {
			return err
		}

		if err := store.SetRollupDone(ctx, bucketState(source.Key), start); err != nil {
			return err
		}

		done = start
	}

	return nil
}

func sourceBucket(ctx context.Context, store Store, source WatchSource, start int64) (Bucket, error) {
	bucket := Bucket{TS: start}
	if source.Key != TotalWatch && source.Peer == "" {
		counters, err := store.IfaceCounters(ctx, source.Interface, start-BucketSeconds, start+2*BucketSeconds)
		if err != nil {
			return bucket, err
		}

		bucket.Rx, bucket.Tx = counterBytes(counters, start, start+BucketSeconds)
		return bucket, nil
	}

	samples, err := store.FlowsEndedBetween(ctx, start, start+BucketSeconds)
	if err != nil {
		return bucket, err
	}

	if source.Key != TotalWatch {
		bucket.Rx, bucket.Tx = pairBytes(samples, source.Interface, source.Peer)
		return bucket, nil
	}

	for _, s := range samples {
		bucket.Rx += s.Bytes
	}

	return bucket, nil
}

func Ready(ctx context.Context, store Store, watches []WatchSource, end time.Time) (bool, error) {
	hourly, err := store.RollupDone(ctx, hourlyName)
	if err != nil || hourly+hourSeconds < end.Unix() {
		return false, err
	}

	for _, source := range append([]WatchSource{{Key: TotalWatch}}, watches...) {
		done, err := store.RollupDone(ctx, bucketState(source.Key))
		if err != nil || done+BucketSeconds < end.Unix() {
			return false, err
		}
	}

	return true, nil
}

func pairBytes(samples []FlowSample, a, b string) (uint64, uint64) {
	var forward, reverse uint64
	for _, s := range samples {
		switch {
		case s.InIf == a && s.OutIf == b:
			forward += s.Bytes
		case s.InIf == b && s.OutIf == a:
			reverse += s.Bytes
		}
	}

	return forward, reverse
}

func overlap(a0, a1, b0, b1 int64) int64 {
	return max(0, min(a1, b1)-max(a0, b0))
}

func counterBytes(counters []Counter, start, end int64) (uint64, uint64) {
	var rx, tx float64
	for i := 1; i < len(counters); i++ {
		prev, cur := counters[i-1], counters[i]
		span := cur.TS - prev.TS
		shared := overlap(prev.TS, cur.TS, start, end)
		if span <= 0 || shared == 0 || cur.Rx < prev.Rx || cur.Tx < prev.Tx {
			continue
		}

		part := float64(shared) / float64(span)
		rx += float64(cur.Rx-prev.Rx) * part
		tx += float64(cur.Tx-prev.Tx) * part
	}

	return uint64(rx), uint64(tx)
}
