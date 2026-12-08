package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/daemon/vtysh"
	webdb "github.com/ChevalRouting/routier/pkg/db"
	"github.com/ChevalRouting/routier/pkg/state/applylog"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
)

const (
	BGPDownAfter     = 5 * time.Minute
	bgpPrefix        = "bgp:"
	rollbackKey      = "rollback:last"
	limitPrefix      = "limit:"
	stateEstablished = "Established"
)

type bgpPeer struct {
	State    string `json:"state"`
	Hostname string `json:"hostname"`
	Desc     string `json:"desc"`
	Prefixes int    `json:"pfxRcd"`
}

type bgpFamily struct {
	Peers map[string]bgpPeer `json:"peers"`
}

type PeerState struct {
	VRF      string
	Address  string
	Name     string
	State    string
	Prefixes int
}

func (p PeerState) key() string {
	return bgpPrefix + p.VRF + ":" + p.Address
}

func ParseBGPSummary(raw []byte) ([]PeerState, error) {
	var vrfs map[string]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &vrfs); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	var peers []PeerState
	for vrf, families := range vrfs {
		for _, rawFamily := range families {
			var family bgpFamily
			if json.Unmarshal(rawFamily, &family) != nil {
				continue
			}

			for address, peer := range family.Peers {
				state := PeerState{VRF: vrf, Address: address, Name: peerName(peer), State: peer.State, Prefixes: peer.Prefixes}
				if seen[state.key()] {
					continue
				}

				seen[state.key()] = true
				peers = append(peers, state)
			}
		}
	}

	return peers, nil
}

func peerName(peer bgpPeer) string {
	if peer.Desc != "" {
		return peer.Desc
	}

	return peer.Hostname
}

func CheckBGP(ctx context.Context, db *webdb.DB, cfg *config.Config, now time.Time) error {
	raw, err := vtysh.BGPVRFSummaryJSON()
	if err != nil || len(raw) == 0 {
		return err
	}

	peers, err := ParseBGPSummary(raw)
	if err != nil {
		return err
	}

	current := map[string]bool{}
	for _, peer := range peers {
		current[peer.key()] = true
		if err := checkPeer(ctx, db, cfg, peer, now); err != nil {
			return err
		}
	}

	stale, err := webdb.AlertsWithPrefix(ctx, db, bgpPrefix)
	if err != nil {
		return err
	}

	for _, alert := range stale {
		if !current[alert.Key] {
			_ = webdb.DeleteAlert(ctx, db, alert.Key)
		}
	}

	return nil
}

func checkPeer(ctx context.Context, db *webdb.DB, cfg *config.Config, peer PeerState, now time.Time) error {
	alert, exists, err := webdb.GetAlert(ctx, db, peer.key())
	if err != nil {
		return err
	}

	event := BGPEvent{Neighbor: peer.Address, Name: peer.Name, VRF: peer.VRF, State: peer.State, Prefixes: peer.Prefixes}
	if peer.State == stateEstablished {
		if !exists {
			return nil
		}

		if alert.Notified {
			event.Up, event.Since = true, now
			if err := Enqueue(ctx, db, KindBGPDown, nil, BGPEmail(SiteOf(cfg), event), Recipients(cfg)); err != nil {
				return err
			}
		}

		return webdb.DeleteAlert(ctx, db, peer.key())
	}

	if !exists {
		return webdb.SaveAlert(ctx, db, webdb.Alert{Key: peer.key(), Since: now.Unix()})
	}

	if alert.Notified || now.Sub(time.Unix(alert.Since, 0)) < BGPDownAfter {
		return nil
	}

	event.Since = time.Unix(alert.Since, 0)
	if err := Enqueue(ctx, db, KindBGPDown, nil, BGPEmail(SiteOf(cfg), event), Recipients(cfg)); err != nil {
		return err
	}

	alert.Notified = true
	return webdb.SaveAlert(ctx, db, alert)
}

func CheckRollbacks(ctx context.Context, db *webdb.DB, cfg *config.Config, now time.Time) error {
	last, exists, err := webdb.GetAlert(ctx, db, rollbackKey)
	if err != nil {
		return err
	}

	if !exists {
		return webdb.SaveAlert(ctx, db, webdb.Alert{Key: rollbackKey, Since: now.Unix()})
	}

	newest := last.Since
	for _, record := range applylog.List() {
		if record.RolledBackAt == nil || record.RolledBackAt.Unix() <= last.Since {
			continue
		}

		event := RollbackEvent{At: *record.RolledBackAt, By: record.Source, Reason: rollbackReason(record)}
		if err := Enqueue(ctx, db, KindRollback, nil, RollbackEmail(SiteOf(cfg), event), Recipients(cfg)); err != nil {
			return err
		}

		newest = max(newest, record.RolledBackAt.Unix())
	}

	if newest == last.Since {
		return nil
	}

	return webdb.SaveAlert(ctx, db, webdb.Alert{Key: rollbackKey, Since: newest})
}

func rollbackReason(record applylog.Record) string {
	if record.Result != "" && record.Result != "rolledback" {
		return record.Result
	}

	return "the apply was not confirmed before the watchdog expired"
}

func CheckLimits(ctx context.Context, db *webdb.DB, store reports.Store, cfg *config.Config, now time.Time) error {
	month := reports.MonthToDate(now)
	for _, spec := range WatchSpecs(cfg) {
		if len(spec.Thresholds) == 0 {
			continue
		}

		report, err := reports.Build(ctx, store, reports.Spec{Router: SiteOf(cfg).Router, Period: reports.PeriodMonthly, Start: month.Start, End: month.End, Top: 5, Watches: []reports.WatchSpec{spec}})
		if err != nil {
			return err
		}

		if err := alertThresholds(ctx, db, cfg, report.Watches[0], month.Start, now); err != nil {
			return err
		}
	}

	return nil
}

func alertThresholds(ctx context.Context, db *webdb.DB, cfg *config.Config, watch reports.Watch, since, now time.Time) error {
	for _, threshold := range watch.Thresholds {
		if !threshold.Reached {
			continue
		}

		key := fmt.Sprintf("%s%s:%s:%d", limitPrefix, watch.Name, since.Format("2006-01"), threshold.Percent)
		_, exists, err := webdb.GetAlert(ctx, db, key)
		if err != nil {
			return err
		}

		if exists {
			continue
		}

		if err := Enqueue(ctx, db, KindWatchLimit, nil, WatchThresholdEmail(SiteOf(cfg), watch, threshold, since), Recipients(cfg)); err != nil {
			return err
		}

		if err := webdb.SaveAlert(ctx, db, webdb.Alert{Key: key, Since: now.Unix(), Notified: true}); err != nil {
			return err
		}
	}

	return nil
}

func WatchSpecs(cfg *config.Config) []reports.WatchSpec {
	var specs []reports.WatchSpec
	for _, w := range cfg.Monitoring.ReportWatches() {
		spec := reports.WatchSpec{Name: w.Name, Interface: w.Interface, Peer: w.Peer, Device: cfg.DeviceOf(w.Interface), Percentile: w.PercentileOrDefault(), LimitMbps: w.LimitMbps, Thresholds: w.ThresholdsOrDefault()}
		if w.Peer != "" {
			spec.PeerDev = cfg.DeviceOf(w.Peer)
		}

		specs = append(specs, spec)
	}

	return specs
}

func WatchSources(cfg *config.Config) []reports.WatchSource {
	specs := WatchSpecs(cfg)
	sources := make([]reports.WatchSource, len(specs))
	for i, spec := range specs {
		sources[i] = spec.Source()
	}

	return sources
}

func reportsConfig(cfg *config.Config) *config.ReportsConfig {
	if cfg.Monitoring == nil {
		return nil
	}

	return cfg.Monitoring.Reports
}

func ReportHour(cfg *config.Config) int {
	return reportsConfig(cfg).HourOrDefault()
}

func Periods(cfg *config.Config) []string {
	r := reportsConfig(cfg)
	if r == nil {
		return nil
	}

	var periods []string
	if r.Daily {
		periods = append(periods, reports.PeriodDaily)
	}

	if r.Weekly {
		periods = append(periods, reports.PeriodWeekly)
	}

	if r.Monthly {
		periods = append(periods, reports.PeriodMonthly)
	}

	return periods
}

func sampling(cfg *config.Config) int {
	if !cfg.Monitoring.FlowsEnabled() {
		return 0
	}

	return cfg.Monitoring.Flows.SamplingRate()
}

func GenerateReport(ctx context.Context, db *webdb.DB, cfg *config.Config, window reports.Window, send bool) (int64, error) {
	store := webdb.NewReportStore(db)
	report, err := reports.Build(ctx, store, reports.Spec{
		Router: SiteOf(cfg).Router, Period: window.Period, Start: window.Start, End: window.End,
		Sampling: sampling(cfg), Top: reportsConfig(cfg).TopOrDefault(), Watches: WatchSpecs(cfg),
	})
	if err != nil {
		return 0, err
	}

	id, err := store.SaveReport(ctx, report)
	if err != nil || !send {
		return id, err
	}

	report.ID = id
	return id, SendReport(ctx, db, cfg, report, Recipients(cfg))
}

func SendReport(ctx context.Context, db *webdb.DB, cfg *config.Config, report reports.Report, to []string) error {
	return Enqueue(ctx, db, reportKind(report.Period), &report.ID, ReportEmail(SiteOf(cfg), report), to)
}

func reportKind(period string) string {
	return "report." + strings.ToLower(period)
}
