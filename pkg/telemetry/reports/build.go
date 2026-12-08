package reports

import (
	"context"
	"sort"
	"time"
)

type WatchSpec struct {
	Name       string
	Interface  string
	Peer       string
	Device     string
	PeerDev    string
	Percentile int
	LimitMbps  int
	Thresholds []int
}

type Spec struct {
	Router   string
	Period   string
	Start    time.Time
	End      time.Time
	Sampling int
	Top      int
	Watches  []WatchSpec
}

func (w WatchSpec) Source() WatchSource {
	return WatchSource{Key: WatchKey(w.Name), Interface: w.Device, Peer: w.PeerDev}
}

func (w WatchSpec) matches(s SpeakerTotal) bool {
	if w.PeerDev == "" {
		return s.InIf == w.Device || s.OutIf == w.Device
	}

	return (s.InIf == w.Device && s.OutIf == w.PeerDev) || (s.InIf == w.PeerDev && s.OutIf == w.Device)
}

func Build(ctx context.Context, store Store, spec Spec) (Report, error) {
	start, end := spec.Start.Unix(), spec.End.Unix()
	report := Report{Router: spec.Router, Period: spec.Period, Start: spec.Start, End: spec.End, Sampling: spec.Sampling, Watches: []Watch{}}

	paths, err := store.HourlyPaths(ctx, start, end)
	if err != nil {
		return report, err
	}

	speakers, err := store.HourlySpeakers(ctx, start, end)
	if err != nil {
		return report, err
	}

	services, err := store.HourlyServices(ctx, start, end, spec.Top)
	if err != nil {
		return report, err
	}

	total, err := store.Traffic(ctx, TotalWatch, start, end)
	if err != nil {
		return report, err
	}

	report.Totals = totalsOf(paths, speakers, total)
	report.Families, report.Interfaces, report.Pairs = breakdown(paths, spec.Top)
	report.Speakers = topSpeakers(speakers, nil, spec.Top)
	report.Services = services
	if report.Services == nil {
		report.Services = []Service{}
	}

	previous, err := previousTotals(ctx, store, spec)
	if err != nil {
		return report, err
	}

	report.Previous = previous
	for _, w := range spec.Watches {
		watch, err := buildWatch(ctx, store, spec, w, speakers)
		if err != nil {
			return report, err
		}

		report.Watches = append(report.Watches, watch)
	}

	return report, nameSpeakers(ctx, store, &report)
}

func totalsOf(paths []PathTotal, speakers []SpeakerTotal, total []Bucket) Totals {
	var t Totals
	for _, p := range paths {
		t.Bytes += p.Bytes
		t.Packets += p.Packets
	}

	seen := map[string]bool{}
	for _, s := range speakers {
		seen[s.Address] = true
	}

	t.Speakers = len(seen)
	rates := RatesOf(total, 100)
	t.PeakBps, t.PeakAt = rates.PeakBps, rates.PeakAt
	return t
}

func previousTotals(ctx context.Context, store Store, spec Spec) (*Totals, error) {
	prevStart := PreviousStart(spec.Period, spec.Start)
	paths, err := store.HourlyPaths(ctx, prevStart.Unix(), spec.Start.Unix())
	if err != nil || len(paths) == 0 {
		return nil, err
	}

	speakers, err := store.HourlySpeakers(ctx, prevStart.Unix(), spec.Start.Unix())
	if err != nil {
		return nil, err
	}

	totals := totalsOf(paths, speakers, nil)
	return &totals, nil
}

func breakdown(paths []PathTotal, top int) ([]Family, []Interface, []Pair) {
	families := map[int]uint64{}
	interfaces := map[string]*Interface{}
	pairs := map[[2]string]uint64{}
	for _, p := range paths {
		families[p.Family] += p.Bytes
		interfaceAt(interfaces, p.InIf).In += p.Bytes
		if p.OutIf != "" {
			interfaceAt(interfaces, p.OutIf).Out += p.Bytes
		}

		pairs[[2]string{p.InIf, p.OutIf}] += p.Bytes
	}

	fams := []Family{}
	for family, bytes := range families {
		fams = append(fams, Family{Family: family, Bytes: bytes})
	}

	sort.Slice(fams, func(i, j int) bool { return fams[i].Bytes > fams[j].Bytes })
	ifaces := []Interface{}
	for _, iface := range interfaces {
		ifaces = append(ifaces, *iface)
	}

	sort.Slice(ifaces, func(i, j int) bool { return ifaces[i].Total() > ifaces[j].Total() })
	list := []Pair{}
	for key, bytes := range pairs {
		list = append(list, Pair{From: key[0], To: key[1], Bytes: bytes})
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Bytes > list[j].Bytes })
	return fams, ifaces[:min(len(ifaces), top)], list[:min(len(list), top)]
}

func interfaceAt(interfaces map[string]*Interface, name string) *Interface {
	iface := interfaces[name]
	if iface == nil {
		iface = &Interface{Name: name}
		interfaces[name] = iface
	}

	return iface
}

func topSpeakers(rows []SpeakerTotal, keep func(SpeakerTotal) bool, top int) []Speaker {
	byAddress := map[string]*Speaker{}
	for _, row := range rows {
		if keep != nil && !keep(row) {
			continue
		}

		speaker := byAddress[row.Address]
		if speaker == nil {
			speaker = &Speaker{Address: row.Address}
			byAddress[row.Address] = speaker
		}

		speaker.Sent += row.Sent
		speaker.Recv += row.Recv
	}

	list := make([]Speaker, 0, len(byAddress))
	for _, speaker := range byAddress {
		list = append(list, *speaker)
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Total() > list[j].Total() })
	return list[:min(len(list), top)]
}

func buildWatch(ctx context.Context, store Store, spec Spec, w WatchSpec, speakers []SpeakerTotal) (Watch, error) {
	watch := Watch{Name: w.Name, Interface: w.Interface, Peer: w.Peer, Percentile: w.Percentile, LimitMbps: w.LimitMbps, Thresholds: []Threshold{}}
	buckets, err := store.Traffic(ctx, WatchKey(w.Name), spec.Start.Unix(), spec.End.Unix())
	if err != nil {
		return watch, err
	}

	rates := RatesOf(buckets, w.Percentile)
	watch.Forward, watch.Reverse = rates.Rx, rates.Tx
	watch.PeakBps, watch.PeakAt = rates.PeakBps, rates.PeakAt
	watch.PctIn, watch.PctOut = rates.PctIn, rates.PctOut
	watch.LimitReached = w.LimitMbps > 0 && watch.Billed() > watch.LimitBps()
	for _, percent := range w.Thresholds {
		bps := watch.LimitBps() * float64(percent) / 100
		watch.Thresholds = append(watch.Thresholds, Threshold{Percent: percent, Bps: bps, Reached: watch.Billed() >= bps})
	}

	previous, err := store.Traffic(ctx, WatchKey(w.Name), PreviousStart(spec.Period, spec.Start).Unix(), spec.Start.Unix())
	if err != nil {
		return watch, err
	}

	prev := RatesOf(previous, w.Percentile)
	watch.Previous = prev.Rx + prev.Tx
	watch.Speakers = topSpeakers(speakers, w.matches, min(spec.Top, 5))
	return watch, nil
}

func nameSpeakers(ctx context.Context, store Store, report *Report) error {
	var addresses []string
	for _, s := range report.Speakers {
		addresses = append(addresses, s.Address)
	}

	for _, w := range report.Watches {
		for _, s := range w.Speakers {
			addresses = append(addresses, s.Address)
		}
	}

	names, err := store.FlowNames(ctx, addresses)
	if err != nil {
		return err
	}

	for i := range report.Speakers {
		report.Speakers[i].Name = names[report.Speakers[i].Address]
	}

	for wi := range report.Watches {
		for i := range report.Watches[wi].Speakers {
			report.Watches[wi].Speakers[i].Name = names[report.Watches[wi].Speakers[i].Address]
		}
	}

	return nil
}
