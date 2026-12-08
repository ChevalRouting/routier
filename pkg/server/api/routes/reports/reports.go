package reports

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	webdb "github.com/ChevalRouting/routier/pkg/db"
	mailer "github.com/ChevalRouting/routier/pkg/mail"
	"github.com/ChevalRouting/routier/pkg/notify"
	appctx "github.com/ChevalRouting/routier/pkg/server/api/app"
	"github.com/ChevalRouting/routier/pkg/server/api/requests"
	"github.com/ChevalRouting/routier/pkg/telemetry/reports"
	"github.com/ChevalRouting/routier/pkg/types"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
)

const (
	maxBodySize  = 1 << 14
	listSize     = 100
	maxRecipient = 20
)

func loadConfig(w http.ResponseWriter, r *http.Request) (*config.Config, bool) {
	cfg, err := config.Load(appctx.FromContext(r.Context()).ConfigPath)
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "load config"))
		return nil, false
	}

	config.ResolveInterfaces(cfg)
	return cfg, true
}

func deliveryStatus(deliveries []webdb.Delivery) (string, string) {
	if len(deliveries) == 0 {
		return types.DeliveryNotSent, ""
	}

	latest := deliveries[0].CreatedAt
	counts := map[string]int{}
	var lastError string
	for _, d := range deliveries {
		if d.CreatedAt != latest {
			continue
		}

		counts[d.Status]++
		if d.Error != "" {
			lastError = d.Error
		}
	}

	switch {
	case counts[webdb.OutboxPending] > 0:
		return types.DeliveryPending, lastError
	case counts[webdb.OutboxFailed] > 0 && counts[webdb.OutboxSent] > 0:
		return types.DeliveryPartial, lastError
	case counts[webdb.OutboxFailed] > 0:
		return types.DeliveryFailed, lastError
	default:
		return types.DeliverySent, ""
	}
}

func latestRecipients(deliveries []webdb.Delivery) int {
	if len(deliveries) == 0 {
		return 0
	}

	count := 0
	for _, d := range deliveries {
		if d.CreatedAt == deliveries[0].CreatedAt {
			count++
		}
	}

	return count
}

func limitHit(report reports.Report) bool {
	for _, w := range report.Watches {
		if w.LimitReached {
			return true
		}
	}

	return false
}

// @Summary  Traffic reports
// @Description Lists generated daily, weekly and monthly traffic reports, newest first, with the delivery status of their last mailing.
// @Tags reports
// @Produce json
// @Param period query string false "daily, weekly or monthly"
// @Success 200 {object} types.Response[types.ReportsResponse]
// @Security BearerAuth
// @Router /api/reports [get]
func List(w http.ResponseWriter, r *http.Request) {
	cfg, ok := loadConfig(w, r)
	if !ok {
		return
	}

	app := appctx.FromContext(r.Context())
	stored, err := webdb.ListReports(r.Context(), app.DB, r.URL.Query().Get("period"), listSize)
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "list reports"))
		return
	}

	out := types.ReportsResponse{Reports: []types.ReportSummary{}, MailConfigured: cfg.Notifications.MailEnabled(), Recipients: notify.Recipients(cfg)}
	if out.Recipients == nil {
		out.Recipients = []string{}
	}

	for _, s := range stored {
		deliveries, err := webdb.ReportDeliveries(r.Context(), app.DB, s.Report.ID)
		if err != nil {
			types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "read deliveries"))
			return
		}

		status, lastError := deliveryStatus(deliveries)
		out.Reports = append(out.Reports, types.ReportSummary{
			ID: s.Report.ID, Period: s.Report.Period, Start: s.Report.Start.Unix(), End: s.Report.End.Unix(), CreatedAt: s.CreatedAt,
			Bytes: s.Report.Totals.Bytes, PeakBps: s.Report.Totals.PeakBps, LimitHit: limitHit(s.Report),
			Status: status, Recipients: latestRecipients(deliveries), Error: lastError,
		})
	}

	types.OK(w, out)
}

// @Summary  Watched flows
// @Description Live state of every watched flow: month-to-date percentile, thresholds, current rate and the last 24 hours in 5-minute samples.
// @Tags reports
// @Produce json
// @Success 200 {object} types.Response[types.WatchesResponse]
// @Security BearerAuth
// @Router /api/reports/watches [get]
func Watches(w http.ResponseWriter, r *http.Request) {
	cfg, ok := loadConfig(w, r)
	if !ok {
		return
	}

	store := webdb.NewReportStore(appctx.FromContext(r.Context()).DB)
	out := types.WatchesResponse{Watches: []reports.LiveWatch{}}
	for _, spec := range notify.WatchSpecs(cfg) {
		live, err := reports.Live(r.Context(), store, spec, time.Now())
		if err != nil {
			types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "read watched flow"))
			return
		}

		out.Watches = append(out.Watches, live)
	}

	types.OK(w, out)
}

func reportFromPath(w http.ResponseWriter, r *http.Request) (webdb.StoredReport, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		types.Err(http.StatusBadRequest, "invalid id").Write(w)
		return webdb.StoredReport{}, false
	}

	stored, err := webdb.GetReport(r.Context(), appctx.FromContext(r.Context()).DB, id)
	if errors.Is(err, sql.ErrNoRows) {
		types.Err(http.StatusNotFound, "report not found").Write(w)
		return webdb.StoredReport{}, false
	}

	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "read report"))
		return webdb.StoredReport{}, false
	}

	return stored, true
}

// @Summary  Traffic report
// @Description Returns one stored report with every mailing made of it.
// @Tags reports
// @Produce json
// @Param id path int true "report id"
// @Success 200 {object} types.Response[types.ReportDetail]
// @Security BearerAuth
// @Router /api/reports/{id} [get]
func Get(w http.ResponseWriter, r *http.Request) {
	stored, ok := reportFromPath(w, r)
	if !ok {
		return
	}

	deliveries, err := webdb.ReportDeliveries(r.Context(), appctx.FromContext(r.Context()).DB, stored.Report.ID)
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "read deliveries"))
		return
	}

	status, _ := deliveryStatus(deliveries)
	detail := types.ReportDetail{Report: stored.Report, CreatedAt: stored.CreatedAt, Status: status, Deliveries: make([]types.ReportDelivery, len(deliveries))}
	for i, d := range deliveries {
		detail.Deliveries[i] = types.ReportDelivery{ID: d.ID, Recipient: d.Recipient, Status: d.Status, Attempts: d.Attempts, Error: d.Error, CreatedAt: d.CreatedAt, SentAt: d.SentAt}
	}

	types.OK(w, detail)
}

// @Summary  Report email preview
// @Description Renders the stored report as the HTML email Routier sends.
// @Tags reports
// @Produce html
// @Param id path int true "report id"
// @Success 200 {string} string "HTML email"
// @Security BearerAuth
// @Router /api/reports/{id}/email [get]
func Email(w http.ResponseWriter, r *http.Request) {
	stored, ok := reportFromPath(w, r)
	if !ok {
		return
	}

	cfg, ok := loadConfig(w, r)
	if !ok {
		return
	}

	message, err := mailer.Render(notify.ReportEmail(notify.SiteOf(cfg), stored.Report), "")
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "render report"))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, message.HTML)
}

func decodeRecipients(r *http.Request) ([]string, *types.AppError) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize))
	if err != nil {
		return nil, types.Errorf(http.StatusBadRequest, "failed to read body")
	}

	var req types.SendMailRequest
	if len(strings.TrimSpace(string(body))) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, types.Errorf(http.StatusBadRequest, "invalid request: %v", err)
		}
	}

	if len(req.To) > maxRecipient {
		return nil, types.Errorf(http.StatusBadRequest, "at most %d recipients", maxRecipient)
	}

	for _, to := range req.To {
		if _, err := mail.ParseAddress(to); err != nil || strings.ContainsAny(to, "<>\r\n") {
			return nil, types.Errorf(http.StatusBadRequest, "%q is not a plain email address", to)
		}
	}

	return req.To, nil
}

// @Summary  Resend a report
// @Description Queues the stored report for mailing again, to the configured recipients or to the given addresses.
// @Tags reports
// @Produce json
// @Param id path int true "report id"
// @Param body body types.SendMailRequest false "recipients, defaults to notifications.mail.recipients"
// @Success 200 {object} types.Response[types.StatusResponse]
// @Security BearerAuth
// @Router /api/reports/{id}/send [post]
func Send(w http.ResponseWriter, r *http.Request) {
	stored, ok := reportFromPath(w, r)
	if !ok {
		return
	}

	to, appErr := decodeRecipients(r)
	if appErr != nil {
		types.Error(log.Logger, w, appErr)
		return
	}

	cfg, ok := loadConfig(w, r)
	if !ok {
		return
	}

	if !cfg.Notifications.MailEnabled() {
		types.Err(http.StatusConflict, "outgoing mail is not configured").Write(w)
		return
	}

	if len(to) == 0 {
		to = notify.Recipients(cfg)
	}

	if err := notify.SendReport(requests.DurableContext(r), appctx.FromContext(r.Context()).DB, cfg, stored.Report, to); err != nil {
		if errors.Is(err, notify.ErrNoRecipients) {
			types.Err(http.StatusConflict, "no recipients configured").Write(w)
			return
		}

		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "queue report"))
		return
	}

	types.OK(w, types.StatusResponse{Status: "queued"})
}

// @Summary  Generate a report now
// @Description Builds the last complete daily, weekly or monthly report again from stored traffic and optionally mails it.
// @Tags reports
// @Produce json
// @Param body body types.GenerateReportRequest true "period"
// @Success 200 {object} types.Response[types.GeneratedReport]
// @Security BearerAuth
// @Router /api/reports/generate [post]
func Generate(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize))
	if err != nil {
		types.Err(http.StatusBadRequest, "failed to read body").Write(w)
		return
	}

	var req types.GenerateReportRequest
	if err := json.Unmarshal(body, &req); err != nil {
		types.Err(http.StatusBadRequest, "invalid request").Write(w)
		return
	}

	switch req.Period {
	case reports.PeriodDaily, reports.PeriodWeekly, reports.PeriodMonthly:
	default:
		types.Err(http.StatusBadRequest, "period must be daily, weekly or monthly").Write(w)
		return
	}

	cfg, ok := loadConfig(w, r)
	if !ok {
		return
	}

	window := reports.LastComplete(req.Period, time.Now())
	id, err := notify.GenerateReport(requests.DurableContext(r), appctx.FromContext(r.Context()).DB, cfg, window, req.Send && cfg.Notifications.MailEnabled())
	if err != nil && !errors.Is(err, notify.ErrNoRecipients) {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "generate report"))
		return
	}

	types.OK(w, types.GeneratedReport{ID: id})
}

// @Summary  Send a test mail
// @Description Sends a test mail right away with the saved notifications.mail settings and returns the SMTP error if delivery fails.
// @Tags reports
// @Produce json
// @Param body body types.SendMailRequest false "recipients, defaults to notifications.mail.recipients"
// @Success 200 {object} types.Response[types.StatusResponse]
// @Security BearerAuth
// @Router /api/notifications/test [post]
func TestMail(w http.ResponseWriter, r *http.Request) {
	to, appErr := decodeRecipients(r)
	if appErr != nil {
		types.Error(log.Logger, w, appErr)
		return
	}

	cfg, ok := loadConfig(w, r)
	if !ok {
		return
	}

	by := appctx.UsernameFromContext(r.Context())
	if by == "" {
		by = "An API client"
	}

	if err := notify.SendTest(requests.DurableContext(r), cfg, to, by); err != nil {
		switch {
		case errors.Is(err, mailer.ErrNotConfigured):
			types.Err(http.StatusConflict, "outgoing mail is not configured").Write(w)
		case errors.Is(err, notify.ErrNoRecipients):
			types.Err(http.StatusConflict, "no recipients configured").Write(w)
		default:
			types.Err(http.StatusBadGateway, "mail server: "+err.Error()).Write(w)
		}

		return
	}

	types.OK(w, types.StatusResponse{Status: "sent"})
}
