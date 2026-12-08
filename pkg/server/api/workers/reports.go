package workers

import (
	"context"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	webdb "github.com/ChevalRouting/routier/pkg/db"
	"github.com/ChevalRouting/routier/pkg/notify"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
	"github.com/rs/zerolog/log"
)

const (
	reportsTick     = 30 * time.Second
	rollupInterval  = time.Minute
	limitInterval   = 10 * time.Minute
	reportsPruneAge = 24 * time.Hour
)

type reportRunner struct {
	db       *webdb.DB
	store    webdb.ReportStore
	rollupAt time.Time
	limitAt  time.Time
	prunedAt time.Time
}

func StartReports(ctx context.Context, g *Group, db *webdb.DB, configPath string) {
	r := &reportRunner{db: db, store: webdb.NewReportStore(db)}
	g.Go(func() { r.run(ctx, configPath) })
}

func (r *reportRunner) run(ctx context.Context, configPath string) {
	ticker := time.NewTicker(reportsTick)
	defer ticker.Stop()

	for {
		r.tick(ctx, configPath, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *reportRunner) tick(ctx context.Context, configPath string, now time.Time) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return
	}

	config.ResolveInterfaces(cfg)
	notify.Flush(ctx, r.db, cfg)
	if now.Sub(r.rollupAt) >= rollupInterval {
		r.rollupAt = now
		r.minutely(ctx, cfg, now)
	}

	if now.Sub(r.limitAt) >= limitInterval {
		r.limitAt = now
		logFailure("limits", notify.CheckLimits(ctx, r.db, r.store, cfg, now), cfg.Notifications.MailEnabled())
	}

	if now.Sub(r.prunedAt) >= reportsPruneAge {
		r.prunedAt = now
		logFailure("prune", webdb.PruneReportData(ctx, r.db, now), true)
	}
}

func (r *reportRunner) minutely(ctx context.Context, cfg *config.Config, now time.Time) {
	logFailure("hourly rollup", reports.RollupHours(ctx, r.store, now), true)
	logFailure("5 minute rollup", reports.RollupBuckets(ctx, r.store, notify.WatchSources(cfg), now), true)
	for _, window := range reports.Due(notify.Periods(cfg), notify.ReportHour(cfg), now) {
		exists, err := r.store.ReportExists(ctx, window.Period, window.Start.Unix())
		if err != nil || exists {
			continue
		}

		if ready, err := reports.Ready(ctx, r.store, notify.WatchSources(cfg), window.End); err != nil || !ready {
			continue
		}

		_, err = notify.GenerateReport(ctx, r.db, cfg, window, cfg.Notifications.MailEnabled())
		logFailure("generate "+window.Period+" report", err, true)
	}

	if cfg.Notifications.BGPAlerts() {
		logFailure("bgp alerts", notify.CheckBGP(ctx, r.db, cfg, now), true)
	}

	if cfg.Notifications.RollbackAlerts() {
		logFailure("rollback alerts", notify.CheckRollbacks(ctx, r.db, cfg, now), true)
	}
}

func logFailure(task string, err error, enabled bool) {
	if err != nil && enabled {
		log.Error().Err(err).Str("task", task).Msg("reports")
	}
}
