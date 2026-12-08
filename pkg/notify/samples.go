package notify

import (
	"time"

	"github.com/ChevalRouting/routier/pkg/mail"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
)

const gigabyte = 1_000_000_000

var Kinds = []string{KindDailyReport, KindWeeklyReport, KindMonthlyReport, KindWatchLimit, KindBGPDown, KindRollback, KindTest}

func sampleSpeakers(scale uint64) []reports.Speaker {
	return []reports.Speaker{
		{Address: "2001:db8:10::25", Name: "storage1.example.net", Sent: 41 * scale, Recv: 12 * scale},
		{Address: "2001:db8:20::8", Name: "media.example.net", Sent: 3 * scale, Recv: 29 * scale},
		{Address: "198.51.100.40", Name: "backup.example.org", Sent: 1 * scale, Recv: 18 * scale},
		{Address: "2001:db8:30::1c", Sent: 9 * scale, Recv: 4 * scale},
		{Address: "192.0.2.15", Name: "laptop.lan.example.net", Sent: scale / 2, Recv: 7 * scale},
		{Address: "203.0.113.9", Name: "cdn.example.com", Sent: 5 * scale, Recv: scale / 4},
	}
}

func sampleReport(period string, now time.Time) reports.Report {
	start, scale := now.Truncate(24*time.Hour).AddDate(0, 0, -1), uint64(gigabyte)
	end := start.AddDate(0, 0, 1)
	switch period {
	case reports.PeriodWeekly:
		start, scale = start.AddDate(0, 0, -6), 7*gigabyte
	case reports.PeriodMonthly:
		start = time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location())
		end, scale = start.AddDate(0, 1, 0), 30*gigabyte
	}

	speakers := sampleSpeakers(scale)
	total := 132 * scale
	return reports.Report{
		ID:       42,
		Period:   period,
		Start:    start,
		End:      end,
		Sampling: 200,
		Totals:   reports.Totals{Bytes: total, Packets: total / 900, Speakers: 318, PeakBps: 1.7e9, PeakAt: start.Add(21 * time.Hour)},
		Previous: &reports.Totals{Bytes: total * 9 / 10, Speakers: 290},
		Families: []reports.Family{{Family: 6, Bytes: total * 7 / 10}, {Family: 4, Bytes: total * 3 / 10}},
		Watches: []reports.Watch{
			{Name: "Internet uplink", Interface: "wan", Forward: 88 * scale, Reverse: 21 * scale, Previous: 96 * scale, PeakBps: 1.7e9, PeakAt: start.Add(21 * time.Hour), Percentile: 95, PctIn: 7.4e8, PctOut: 2.1e8, Speakers: speakers, LimitMbps: 1000, Thresholds: []reports.Threshold{{Percent: 70, Bps: 7e8, Reached: true}, {Percent: 90, Bps: 9e8}, {Percent: 100, Bps: 1e9}}},
			{Name: "Office to datacenter", Interface: "lan", Peer: "tunnel1", Forward: 14 * scale, Reverse: 6 * scale, Previous: 11 * scale, PeakBps: 4.2e8, PeakAt: start.Add(10 * time.Hour), Percentile: 90, PctIn: 1.9e8, PctOut: 0.8e8, Speakers: speakers[3:]},
		},
		Speakers: speakers,
		Interfaces: []reports.Interface{
			{Name: "wan", In: 88 * scale, Out: 21 * scale},
			{Name: "lan", In: 19 * scale, Out: 70 * scale},
			{Name: "tunnel1", In: 6 * scale, Out: 14 * scale},
			{Name: "dmz", In: 4 * scale, Out: 12 * scale},
		},
		Pairs: []reports.Pair{
			{From: "wan", To: "lan", Bytes: 64 * scale},
			{From: "lan", To: "wan", Bytes: 17 * scale},
			{From: "lan", To: "tunnel1", Bytes: 14 * scale},
			{From: "wan", To: "dmz", Bytes: 12 * scale},
			{From: "wan", Bytes: 2 * scale},
		},
		Services: []reports.Service{
			{Proto: protoTCP, Port: 443, Bytes: 71 * scale},
			{Proto: protoUDP, Port: 443, Bytes: 22 * scale},
			{Proto: protoUDP, Port: 51820, Bytes: 19 * scale},
			{Proto: protoTCP, Port: 22, Bytes: 6 * scale},
			{Proto: protoICMP6, Bytes: scale / 10},
		},
	}
}

func Sample(site Site, kind string, now time.Time) mail.Email {
	switch kind {
	case KindDailyReport:
		return ReportEmail(site, sampleReport(reports.PeriodDaily, now))
	case KindWeeklyReport:
		return ReportEmail(site, sampleReport(reports.PeriodWeekly, now))
	case KindMonthlyReport:
		report := sampleReport(reports.PeriodMonthly, now)
		report.Watches[0].PctIn, report.Watches[0].LimitReached = 1.12e9, true
		for i := range report.Watches[0].Thresholds {
			report.Watches[0].Thresholds[i].Reached = true
		}

		return ReportEmail(site, report)
	case KindWatchLimit:
		watch := sampleReport(reports.PeriodMonthly, now).Watches[0]
		watch.Forward, watch.Reverse = 140*30*gigabyte, 12*30*gigabyte
		watch.PctIn = 9.3e8
		watch.Thresholds[1].Reached = true
		return WatchThresholdEmail(site, watch, watch.Thresholds[1], now.AddDate(0, 0, -now.Day()+1))
	case KindBGPDown:
		return BGPEmail(site, BGPEvent{Neighbor: "2001:db8:ffff::1", Name: "transit-a", VRF: "default", State: "Active", Since: now.Add(-7 * time.Minute), Prefixes: 212034})
	case KindRollback:
		return RollbackEmail(site, RollbackEvent{At: now.Add(-3 * time.Minute), By: "admin", Reason: "no confirmation within 300 s"})
	default:
		return TestEmail(site, "admin", now)
	}
}
