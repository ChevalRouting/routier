package reports

import "context"

type FlowSample struct {
	InIf    string
	OutIf   string
	Family  uint8
	Proto   uint8
	Src     string
	Dst     string
	SrcPort uint16
	DstPort uint16
	Packets uint64
	Bytes   uint64
}

type Counter struct {
	TS int64
	Rx uint64
	Tx uint64
}

type Bucket struct {
	TS int64
	Rx uint64
	Tx uint64
}

type PathTotal struct {
	InIf    string
	OutIf   string
	Family  int
	Bytes   uint64
	Packets uint64
}

type SpeakerTotal struct {
	InIf    string
	OutIf   string
	Address string
	Sent    uint64
	Recv    uint64
}

type HourRollup struct {
	Hour     int64
	Paths    []PathTotal
	Speakers []SpeakerTotal
	Services []Service
}

type Store interface {
	FlowsEndedBetween(ctx context.Context, start, end int64) ([]FlowSample, error)
	OldestFlowEnd(ctx context.Context) (int64, error)
	IfaceCounters(ctx context.Context, iface string, start, end int64) ([]Counter, error)
	SaveTraffic(ctx context.Context, watch string, bucket Bucket) error
	Traffic(ctx context.Context, watch string, start, end int64) ([]Bucket, error)
	SaveHour(ctx context.Context, rollup HourRollup) error
	HourlyPaths(ctx context.Context, start, end int64) ([]PathTotal, error)
	HourlySpeakers(ctx context.Context, start, end int64) ([]SpeakerTotal, error)
	HourlyServices(ctx context.Context, start, end int64, limit int) ([]Service, error)
	RollupDone(ctx context.Context, name string) (int64, error)
	SetRollupDone(ctx context.Context, name string, done int64) error
	FlowNames(ctx context.Context, addresses []string) (map[string]string, error)
	SaveReport(ctx context.Context, report Report) (int64, error)
	ReportExists(ctx context.Context, period string, start int64) (bool, error)
}
