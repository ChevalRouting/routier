package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/ChevalRouting/routier/pkg/mail"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
)

const (
	KindDailyReport   = "report.daily"
	KindWeeklyReport  = "report.weekly"
	KindMonthlyReport = "report.monthly"
	KindWatchLimit    = "watch.limit"
	KindBGPDown       = "bgp.down"
	KindRollback      = "apply.rollback"
	KindTest          = "test"

	topRows = 10
)

type Site struct {
	Router  string
	BaseURL string
}

func (s Site) url(path string) string {
	if s.BaseURL == "" {
		return ""
	}

	return strings.TrimRight(s.BaseURL, "/") + path
}

func (s Site) email(subject, preheader string, blocks ...mail.Block) mail.Email {
	email := mail.Email{
		Subject:   subject,
		Preheader: preheader,
		Title:     s.Router,
		Context:   "Routier",
		Blocks:    blocks,
		Footer:    "Sent by " + s.Router + ". Change recipients in General › Notifications and reports in General › Monitoring.",
	}

	if base := s.url("/"); base != "" {
		email.Links = []mail.Link{{Label: "Open Routier", URL: base}, {Label: "Notifications", URL: s.url("/system?system-config=notifications")}}
	}

	return email
}

func periodTitle(period string) string {
	switch period {
	case reports.PeriodDaily:
		return "Daily traffic report"
	case reports.PeriodWeekly:
		return "Weekly traffic report"
	default:
		return "Monthly traffic report"
	}
}

func periodRange(r reports.Report) string {
	last := r.End.Add(-time.Second)
	switch r.Period {
	case reports.PeriodDaily:
		return formatDay(r.Start)
	case reports.PeriodMonthly:
		return r.Start.Format("January 2006")
	default:
		return r.Start.Format("2 Jan") + " to " + last.Format("2 Jan 2006")
	}
}

func ReportEmail(site Site, r reports.Report) mail.Email {
	title := periodTitle(r.Period)
	subject := fmt.Sprintf("[%s] %s · %s", site.Router, title, periodRange(r))
	preheader := fmt.Sprintf("%s through %s, peak %s.", formatBytes(r.Totals.Bytes), site.Router, formatRate(r.Totals.PeakBps))

	blocks := []mail.Block{summaryBlock(site, r, title)}
	blocks = append(blocks, watchBlocks(r)...)
	blocks = append(blocks, speakersBlock(r), interfacesBlock(r), pairsBlock(r), servicesBlock(r))

	link := mail.Block{Note: fmt.Sprintf("Volumes are estimated from 1 in %d sampled packets entering the sampled interfaces, so small flows may be missing.", r.Sampling)}
	if url := site.url(fmt.Sprintf("/monitor/network?monitor=reports&report=%d", r.ID)); url != "" {
		link.Action = &mail.Link{Label: "Open the report", URL: url}
	}

	return site.email(subject, preheader, append(blocks, link)...)
}

func summaryBlock(site Site, r reports.Report, title string) mail.Block {
	var previous reports.Totals
	if r.Previous != nil {
		previous = *r.Previous
	}

	totalChange, totalTrend := change(r.Totals.Bytes, previous.Bytes)
	speakerChange, speakerTrend := change(uint64(r.Totals.Speakers), uint64(previous.Speakers))
	block := mail.Block{
		Kicker:  periodRange(r),
		Heading: title,
		Stats: []mail.Stat{
			{Value: formatBytes(r.Totals.Bytes), Label: "Traffic", Change: totalChange, Trend: totalTrend},
			{Value: formatRate(r.Totals.PeakBps), Label: peakLabel(r.Totals.PeakAt)},
			{Value: fmt.Sprint(r.Totals.Speakers), Label: "Speakers", Change: speakerChange, Trend: speakerTrend},
		},
	}

	var facts []mail.Fact
	for _, family := range r.Families {
		facts = append(facts, mail.Fact{Label: fmt.Sprintf("IPv%d", family.Family), Value: formatBytes(family.Bytes) + " (" + percentOf(family.Bytes, r.Totals.Bytes) + ")"})
	}

	block.Facts = facts
	for _, watch := range r.Watches {
		if watch.LimitReached {
			block.Alert = &mail.Alert{Level: mail.AlertWarning, Tag: "LIMIT", Text: fmt.Sprintf("%s: %s percentile at %s, above the %s limit.", watch.Name, ordinal(watch.Percentile), formatRate(watch.Billed()), formatRate(watch.LimitBps()))}
		}
	}

	return block
}

func peakText(bps float64, at time.Time) string {
	if bps == 0 || at.IsZero() {
		return "no traffic"
	}

	return formatRate(bps) + ", " + formatStamp(at)
}

func peakLabel(at time.Time) string {
	if at.IsZero() {
		return "Peak"
	}

	return "Peak, " + at.Format("Mon 15:04")
}

func watchTarget(w reports.Watch) string {
	if w.Peer == "" {
		return "on " + w.Interface
	}

	return "between " + w.Interface + " and " + w.Peer
}

func watchBlocks(r reports.Report) []mail.Block {
	blocks := make([]mail.Block, 0, len(r.Watches))
	for _, watch := range r.Watches {
		forward, reverse := "In", "Out"
		if watch.Peer != "" {
			forward, reverse = watch.Interface+" → "+watch.Peer, watch.Peer+" → "+watch.Interface
		}

		totalChange, totalTrend := change(watch.Total(), watch.Previous)
		block := mail.Block{
			Kicker:  "Watched flow",
			Heading: watch.Name,
			Text:    []string{"Traffic " + watchTarget(watch) + "."},
			Stats: []mail.Stat{
				{Value: formatBytes(watch.Total()), Label: "Total", Change: totalChange, Trend: totalTrend},
				{Value: formatBytes(watch.Forward), Label: forward},
				{Value: formatBytes(watch.Reverse), Label: reverse},
			},
			Facts: []mail.Fact{
				{Label: ordinal(watch.Percentile) + " percentile", Value: formatRate(watch.Billed())},
				{Label: ordinal(watch.Percentile) + ", " + strings.ToLower(forward), Value: formatRate(watch.PctIn)},
				{Label: ordinal(watch.Percentile) + ", " + strings.ToLower(reverse), Value: formatRate(watch.PctOut)},
				{Label: "Peak (5 min)", Value: peakText(watch.PeakBps, watch.PeakAt)},
			},
		}

		if watch.LimitMbps > 0 {
			block.Facts = append(block.Facts, mail.Fact{Label: "Limit", Value: fmt.Sprintf("%s (%.0f%% used)", formatRate(watch.LimitBps()), watch.Billed()/watch.LimitBps()*100)})
			block.Facts = append(block.Facts, thresholdFacts(watch)[2:]...)
		}

		if watch.LimitReached {
			block.Alert = &mail.Alert{Level: mail.AlertWarning, Tag: "OVER LIMIT", Text: fmt.Sprintf("The %s percentile is %s, above the %s limit.", ordinal(watch.Percentile), formatRate(watch.Billed()), formatRate(watch.LimitBps()))}
		}

		if len(watch.Speakers) > 0 {
			block.Table = speakerTable(watch.Speakers, watch.Total(), 5)
		}

		blocks = append(blocks, block)
	}

	return blocks
}

func speakerLabel(s reports.Speaker) (string, string) {
	if s.Name == "" {
		return s.Address, ""
	}

	return s.Name, s.Address
}

func speakerTable(speakers []reports.Speaker, total uint64, limit int) *mail.Table {
	table := &mail.Table{Columns: []string{"Speaker", "Sent", "Received", "Share"}}
	for _, speaker := range speakers[:min(len(speakers), limit)] {
		label, detail := speakerLabel(speaker)
		table.Rows = append(table.Rows, mail.Row{
			Label:  label,
			Detail: detail,
			Values: []string{formatBytes(speaker.Sent), formatBytes(speaker.Recv), percentOf(speaker.Total(), total)},
			Share:  share(speaker.Total(), total),
		})
	}

	return table
}

func speakersBlock(r reports.Report) mail.Block {
	return mail.Block{Kicker: "Top speakers", Heading: "Who moved the most data", Table: speakerTable(r.Speakers, r.Totals.Bytes, topRows)}
}

func interfacesBlock(r reports.Report) mail.Block {
	table := &mail.Table{Columns: []string{"Interface", "In", "Out", "Share"}}
	for _, iface := range r.Interfaces[:min(len(r.Interfaces), topRows)] {
		table.Rows = append(table.Rows, mail.Row{
			Label:  iface.Name,
			Values: []string{formatBytes(iface.In), formatBytes(iface.Out), percentOf(iface.Total(), r.Totals.Bytes*2)},
			Share:  share(iface.Total(), r.Totals.Bytes*2),
		})
	}

	return mail.Block{Kicker: "Interfaces", Heading: "Traffic per interface", Table: table}
}

func pairsBlock(r reports.Report) mail.Block {
	table := &mail.Table{Columns: []string{"From → to", "Traffic", "Share"}}
	for _, pair := range r.Pairs[:min(len(r.Pairs), topRows)] {
		to := pair.To
		if to == "" {
			to = "router"
		}

		table.Rows = append(table.Rows, mail.Row{
			Label:  pair.From + " → " + to,
			Values: []string{formatBytes(pair.Bytes), percentOf(pair.Bytes, r.Totals.Bytes)},
			Share:  share(pair.Bytes, r.Totals.Bytes),
		})
	}

	return mail.Block{Kicker: "Paths", Heading: "Busiest interface pairs", Table: table}
}

func servicesBlock(r reports.Report) mail.Block {
	table := &mail.Table{Columns: []string{"Service", "Traffic", "Share"}}
	for _, service := range r.Services[:min(len(r.Services), topRows)] {
		label := protoName(service.Proto)
		if service.Port != 0 {
			label = fmt.Sprintf("%s/%d", label, service.Port)
		}

		table.Rows = append(table.Rows, mail.Row{
			Label:  label,
			Values: []string{formatBytes(service.Bytes), percentOf(service.Bytes, r.Totals.Bytes)},
			Share:  share(service.Bytes, r.Totals.Bytes),
		})
	}

	return mail.Block{Kicker: "Services", Heading: "Top destination ports", Table: table}
}

func thresholdLevel(t reports.Threshold) string {
	if t.Percent >= 100 {
		return mail.AlertCritical
	}

	return mail.AlertWarning
}

func WatchThresholdEmail(site Site, watch reports.Watch, threshold reports.Threshold, since time.Time) mail.Email {
	subject := fmt.Sprintf("[%s] %s reached %d%% of its limit", site.Router, watch.Name, threshold.Percent)
	text := fmt.Sprintf("The %s percentile %s since %s is %s, %.0f%% of the %s limit.", ordinal(watch.Percentile), watchTarget(watch), formatDay(since), formatRate(watch.Billed()), watch.Billed()/watch.LimitBps()*100, formatRate(watch.LimitBps()))
	return site.email(subject, text, mail.Block{
		Kicker:  "Watched flow",
		Heading: fmt.Sprintf("%s reached %d%% of its limit", watch.Name, threshold.Percent),
		Alert:   &mail.Alert{Level: thresholdLevel(threshold), Tag: fmt.Sprintf("%d%%", threshold.Percent), Text: text},
		Facts:   append(thresholdFacts(watch), mail.Fact{Label: "Traffic so far", Value: formatBytes(watch.Total())}),
		Table:   speakerTable(watch.Speakers, watch.Total(), 5),
		Note:    fmt.Sprintf("The %s percentile drops the busiest %d%% of 5-minute samples, as burstable billing does. Each threshold sends one mail per month.", ordinal(watch.Percentile), 100-watch.Percentile),
	})
}

func thresholdFacts(watch reports.Watch) []mail.Fact {
	facts := []mail.Fact{
		{Label: ordinal(watch.Percentile) + " percentile, in", Value: formatRate(watch.PctIn)},
		{Label: ordinal(watch.Percentile) + " percentile, out", Value: formatRate(watch.PctOut)},
	}

	for _, t := range watch.Thresholds {
		state := "not reached"
		if t.Reached {
			state = "reached"
		}

		facts = append(facts, mail.Fact{Label: fmt.Sprintf("Threshold %d%%", t.Percent), Value: formatRate(t.Bps) + ", " + state})
	}

	return facts
}

type BGPEvent struct {
	Neighbor string
	Name     string
	VRF      string
	State    string
	Since    time.Time
	Prefixes int
	Up       bool
}

func BGPEmail(site Site, event BGPEvent) mail.Email {
	peer := event.Neighbor
	if event.Name != "" {
		peer = event.Name + " (" + event.Neighbor + ")"
	}

	alert := &mail.Alert{Level: mail.AlertCritical, Tag: "DOWN", Text: fmt.Sprintf("The session with %s is %s since %s.", peer, event.State, formatStamp(event.Since))}
	subject := fmt.Sprintf("[%s] BGP session down: %s", site.Router, peer)
	if event.Up {
		alert = &mail.Alert{Level: mail.AlertOK, Tag: "UP", Text: fmt.Sprintf("The session with %s is established again since %s.", peer, formatStamp(event.Since))}
		subject = fmt.Sprintf("[%s] BGP session up: %s", site.Router, peer)
	}

	block := mail.Block{
		Kicker:  "Routing",
		Heading: "BGP session " + strings.ToLower(alert.Tag),
		Alert:   alert,
		Facts:   []mail.Fact{{Label: "Neighbor", Value: peer}, {Label: "VRF", Value: event.VRF}, {Label: "Prefixes before the change", Value: fmt.Sprint(event.Prefixes)}},
	}

	if url := site.url("/monitor/network?monitor=bgp"); url != "" {
		block.Action = &mail.Link{Label: "Open BGP", URL: url}
	}

	return site.email(subject, alert.Text, block)
}

type RollbackEvent struct {
	At     time.Time
	By     string
	Reason string
}

func RollbackEmail(site Site, event RollbackEvent) mail.Email {
	text := fmt.Sprintf("A configuration applied by %s was not confirmed in time and was rolled back at %s.", event.By, formatStamp(event.At))
	block := mail.Block{
		Kicker:  "Configuration",
		Heading: "Configuration rolled back",
		Alert:   &mail.Alert{Level: mail.AlertWarning, Tag: "ROLLBACK", Text: text},
		Facts:   []mail.Fact{{Label: "Reason", Value: event.Reason}},
	}

	if url := site.url("/system?system-config=apply"); url != "" {
		block.Action = &mail.Link{Label: "Review the configuration", URL: url}
	}

	return site.email("["+site.Router+"] Configuration rolled back", text, block)
}

func TestEmail(site Site, by string, at time.Time) mail.Email {
	return site.email("["+site.Router+"] Test mail", "Outgoing mail works.", mail.Block{
		Kicker:  "Notifications",
		Heading: "Outgoing mail works",
		Text:    []string{fmt.Sprintf("%s sent this test from %s at %s. Reports and alerts will reach this address.", by, site.Router, formatStamp(at))},
	})
}
