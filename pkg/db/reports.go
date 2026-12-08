package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/ChevalRouting/routier/pkg/db/generated"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
)

const (
	OutboxPending = "pending"
	OutboxSent    = "sent"
	OutboxFailed  = "failed"

	reportRetention = 400 * 24 * time.Hour
	outboxRetention = 90 * 24 * time.Hour
)

type ReportStore struct {
	db *DB
}

func NewReportStore(db *DB) ReportStore {
	return ReportStore{db: db}
}

func (s ReportStore) FlowsEndedBetween(ctx context.Context, start, end int64) ([]reports.FlowSample, error) {
	rows, err := s.db.queries.FlowsEndedBetween(ctx, generated.FlowsEndedBetweenParams{StartTs: start, EndTs: end})
	if err != nil {
		return nil, err
	}

	out := make([]reports.FlowSample, len(rows))
	for i, r := range rows {
		out[i] = reports.FlowSample{
			InIf: r.InIf, OutIf: r.OutIf, Family: uint8(r.Family), Proto: uint8(r.Proto), Src: r.Src, Dst: r.Dst,
			SrcPort: uint16(r.SrcPort), DstPort: uint16(r.DstPort), Packets: uint64(max(r.Packets, 0)), Bytes: uint64(max(r.Bytes, 0)),
		}
	}

	return out, nil
}

func (s ReportStore) OldestFlowEnd(ctx context.Context) (int64, error) {
	return s.db.queries.OldestFlowEnd(ctx)
}

func (s ReportStore) IfaceCounters(ctx context.Context, iface string, start, end int64) ([]reports.Counter, error) {
	rows, err := s.db.queries.IfaceCountersBetween(ctx, generated.IfaceCountersBetweenParams{Iface: iface, StartTs: start, EndTs: end})
	if err != nil {
		return nil, err
	}

	out := make([]reports.Counter, len(rows))
	for i, r := range rows {
		out[i] = reports.Counter{TS: r.Ts, Rx: uint64(max(r.RxBytes, 0)), Tx: uint64(max(r.TxBytes, 0))}
	}

	return out, nil
}

func (s ReportStore) SaveTraffic(ctx context.Context, watch string, b reports.Bucket) error {
	return s.db.queries.UpsertTraffic5m(ctx, generated.UpsertTraffic5mParams{Watch: watch, Ts: b.TS, RxBytes: int64(b.Rx), TxBytes: int64(b.Tx)})
}

func (s ReportStore) Traffic(ctx context.Context, watch string, start, end int64) ([]reports.Bucket, error) {
	rows, err := s.db.queries.Traffic5mBetween(ctx, generated.Traffic5mBetweenParams{Watch: watch, StartTs: start, EndTs: end})
	if err != nil {
		return nil, err
	}

	out := make([]reports.Bucket, len(rows))
	for i, r := range rows {
		out[i] = reports.Bucket{TS: r.Ts, Rx: uint64(max(r.RxBytes, 0)), Tx: uint64(max(r.TxBytes, 0))}
	}

	return out, nil
}

func (s ReportStore) SaveHour(ctx context.Context, rollup reports.HourRollup) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()

	queries := s.db.queries.WithTx(tx)
	for _, p := range rollup.Paths {
		if err := queries.UpsertHourlyPath(ctx, generated.UpsertHourlyPathParams{Hour: rollup.Hour, InIf: p.InIf, OutIf: p.OutIf, Family: int64(p.Family), Bytes: int64(p.Bytes), Packets: int64(p.Packets)}); err != nil {
			return err
		}
	}

	for _, sp := range rollup.Speakers {
		if err := queries.UpsertHourlySpeaker(ctx, generated.UpsertHourlySpeakerParams{Hour: rollup.Hour, InIf: sp.InIf, OutIf: sp.OutIf, Address: sp.Address, Sent: int64(sp.Sent), Recv: int64(sp.Recv)}); err != nil {
			return err
		}
	}

	for _, sv := range rollup.Services {
		if err := queries.UpsertHourlyService(ctx, generated.UpsertHourlyServiceParams{Hour: rollup.Hour, Proto: int64(sv.Proto), Port: int64(sv.Port), Bytes: int64(sv.Bytes)}); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s ReportStore) HourlyPaths(ctx context.Context, start, end int64) ([]reports.PathTotal, error) {
	rows, err := s.db.queries.HourlyPathsBetween(ctx, generated.HourlyPathsBetweenParams{StartTs: start, EndTs: end})
	if err != nil {
		return nil, err
	}

	out := make([]reports.PathTotal, len(rows))
	for i, r := range rows {
		out[i] = reports.PathTotal{InIf: r.InIf, OutIf: r.OutIf, Family: int(r.Family), Bytes: uint64(max(r.Bytes, 0)), Packets: uint64(max(r.Packets, 0))}
	}

	return out, nil
}

func (s ReportStore) HourlySpeakers(ctx context.Context, start, end int64) ([]reports.SpeakerTotal, error) {
	rows, err := s.db.queries.HourlySpeakersBetween(ctx, generated.HourlySpeakersBetweenParams{StartTs: start, EndTs: end})
	if err != nil {
		return nil, err
	}

	out := make([]reports.SpeakerTotal, len(rows))
	for i, r := range rows {
		out[i] = reports.SpeakerTotal{InIf: r.InIf, OutIf: r.OutIf, Address: r.Address, Sent: uint64(max(r.Sent, 0)), Recv: uint64(max(r.Recv, 0))}
	}

	return out, nil
}

func (s ReportStore) HourlyServices(ctx context.Context, start, end int64, limit int) ([]reports.Service, error) {
	rows, err := s.db.queries.HourlyServicesBetween(ctx, generated.HourlyServicesBetweenParams{StartTs: start, EndTs: end, RowLimit: int64(limit)})
	if err != nil {
		return nil, err
	}

	out := make([]reports.Service, len(rows))
	for i, r := range rows {
		out[i] = reports.Service{Proto: uint8(r.Proto), Port: uint16(r.Port), Bytes: uint64(max(r.Bytes, 0))}
	}

	return out, nil
}

func (s ReportStore) RollupDone(ctx context.Context, name string) (int64, error) {
	done, err := s.db.queries.RollupDone(ctx, name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return done, err
}

func (s ReportStore) SetRollupDone(ctx context.Context, name string, done int64) error {
	return s.db.queries.SetRollupDone(ctx, generated.SetRollupDoneParams{Name: name, Done: done})
}

func (s ReportStore) FlowNames(ctx context.Context, addresses []string) (map[string]string, error) {
	return FlowNames(ctx, s.db, addresses)
}

func (s ReportStore) SaveReport(ctx context.Context, report reports.Report) (int64, error) {
	data, err := json.Marshal(report)
	if err != nil {
		return 0, err
	}

	return s.db.queries.SaveReport(ctx, generated.SaveReportParams{
		Period: report.Period, StartTs: report.Start.Unix(), EndTs: report.End.Unix(), CreatedAt: time.Now().Unix(), Data: string(data),
	})
}

func (s ReportStore) ReportExists(ctx context.Context, period string, start int64) (bool, error) {
	count, err := s.db.queries.ReportExists(ctx, generated.ReportExistsParams{Period: period, StartTs: start})
	return count > 0, err
}

type StoredReport struct {
	Report    reports.Report
	CreatedAt int64
}

func decodeReport(row generated.Report) (StoredReport, error) {
	var report reports.Report
	if err := json.Unmarshal([]byte(row.Data), &report); err != nil {
		return StoredReport{}, err
	}

	report.ID = row.ID
	return StoredReport{Report: report, CreatedAt: row.CreatedAt}, nil
}

func GetReport(ctx context.Context, db *DB, id int64) (StoredReport, error) {
	row, err := db.queries.GetReport(ctx, id)
	if err != nil {
		return StoredReport{}, err
	}

	return decodeReport(row)
}

func ListReports(ctx context.Context, db *DB, period string, limit int) ([]StoredReport, error) {
	rows, err := db.queries.ListReports(ctx, generated.ListReportsParams{Period: period, RowLimit: int64(limit)})
	if err != nil {
		return nil, err
	}

	out := make([]StoredReport, 0, len(rows))
	for _, row := range rows {
		stored, err := decodeReport(row)
		if err != nil {
			continue
		}

		out = append(out, stored)
	}

	return out, nil
}

type OutboxMessage struct {
	ID        int64
	Kind      string
	ReportID  *int64
	Recipient string
	Subject   string
	Body      string
	HTML      string
	Attempts  int64
}

type Delivery struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Recipient string `json:"recipient"`
	Status    string `json:"status"`
	Attempts  int64  `json:"attempts"`
	Error     string `json:"error"`
	CreatedAt int64  `json:"created_at"`
	SentAt    *int64 `json:"sent_at,omitempty"`
}

func EnqueueMail(ctx context.Context, db *DB, msg OutboxMessage, now int64) error {
	return db.queries.InsertOutbox(ctx, generated.InsertOutboxParams{
		Kind: msg.Kind, ReportID: msg.ReportID, Recipient: msg.Recipient, Subject: msg.Subject, Body: msg.Body, Html: msg.HTML, NextAt: now, CreatedAt: now,
	})
}

func DueMail(ctx context.Context, db *DB, now int64, limit int) ([]OutboxMessage, error) {
	rows, err := db.queries.DueOutbox(ctx, generated.DueOutboxParams{Now: now, RowLimit: int64(limit)})
	if err != nil {
		return nil, err
	}

	out := make([]OutboxMessage, len(rows))
	for i, r := range rows {
		out[i] = OutboxMessage{ID: r.ID, Kind: r.Kind, ReportID: r.ReportID, Recipient: r.Recipient, Subject: r.Subject, Body: r.Body, HTML: r.Html, Attempts: r.Attempts}
	}

	return out, nil
}

func MarkMailSent(ctx context.Context, db *DB, id, now int64) error {
	return db.queries.MarkOutboxSent(ctx, generated.MarkOutboxSentParams{ID: id, SentAt: &now})
}

func MarkMailRetry(ctx context.Context, db *DB, id, next int64, reason string) error {
	return db.queries.MarkOutboxRetry(ctx, generated.MarkOutboxRetryParams{ID: id, NextAt: next, Error: reason})
}

func MarkMailFailed(ctx context.Context, db *DB, id int64, reason string) error {
	return db.queries.MarkOutboxFailed(ctx, generated.MarkOutboxFailedParams{ID: id, Error: reason})
}

func MailSentSince(ctx context.Context, db *DB, since int64) (int64, error) {
	return db.queries.CountOutboxSentSince(ctx, &since)
}

func ReportDeliveries(ctx context.Context, db *DB, reportID int64) ([]Delivery, error) {
	rows, err := db.queries.OutboxForReport(ctx, &reportID)
	if err != nil {
		return nil, err
	}

	out := make([]Delivery, len(rows))
	for i, r := range rows {
		out[i] = Delivery{ID: r.ID, Kind: r.Kind, Recipient: r.Recipient, Status: r.Status, Attempts: r.Attempts, Error: r.Error, CreatedAt: r.CreatedAt, SentAt: r.SentAt}
	}

	return out, nil
}

type Alert struct {
	Key      string
	Since    int64
	Notified bool
}

func GetAlert(ctx context.Context, db *DB, key string) (Alert, bool, error) {
	row, err := db.queries.GetAlert(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return Alert{Key: key}, false, nil
	}

	if err != nil {
		return Alert{}, false, err
	}

	return Alert{Key: row.Key, Since: row.Since, Notified: row.Notified != 0}, true, nil
}

func SaveAlert(ctx context.Context, db *DB, alert Alert) error {
	notified := int64(0)
	if alert.Notified {
		notified = 1
	}

	return db.queries.UpsertAlert(ctx, generated.UpsertAlertParams{Key: alert.Key, Since: alert.Since, Notified: notified})
}

func DeleteAlert(ctx context.Context, db *DB, key string) error {
	return db.queries.DeleteAlert(ctx, key)
}

func AlertsWithPrefix(ctx context.Context, db *DB, prefix string) ([]Alert, error) {
	rows, err := db.queries.AlertsWithPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}

	out := make([]Alert, len(rows))
	for i, r := range rows {
		out[i] = Alert{Key: r.Key, Since: r.Since, Notified: r.Notified != 0}
	}

	return out, nil
}

func PruneReportData(ctx context.Context, db *DB, now time.Time) error {
	before := now.Add(-reportRetention).Unix()
	prunes := []func(context.Context, int64) error{
		db.queries.PruneTraffic5m,
		db.queries.PruneHourlyPaths,
		db.queries.PruneHourlySpeakers,
		db.queries.PruneHourlyServices,
		db.queries.PruneReports,
	}

	for _, prune := range prunes {
		if err := prune(ctx, before); err != nil {
			return err
		}
	}

	return db.queries.PruneOutbox(ctx, now.Add(-outboxRetention).Unix())
}
