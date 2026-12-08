package types

import "github.com/ChevalRouting/routier/pkg/telemetry/reports"

const (
	DeliveryNotSent = "not_sent"
	DeliveryPending = "pending"
	DeliverySent    = "sent"
	DeliveryFailed  = "failed"
	DeliveryPartial = "partial"
)

type ReportSummary struct {
	ID         int64   `json:"id"`
	Period     string  `json:"period"`
	Start      int64   `json:"start"`
	End        int64   `json:"end"`
	CreatedAt  int64   `json:"created_at"`
	Bytes      uint64  `json:"bytes"`
	PeakBps    float64 `json:"peak_bps"`
	LimitHit   bool    `json:"limit_hit"`
	Status     string  `json:"status"`
	Recipients int     `json:"recipients"`
	Error      string  `json:"error,omitempty"`
}

type ReportsResponse struct {
	Reports        []ReportSummary `json:"reports"`
	MailConfigured bool            `json:"mail_configured"`
	Recipients     []string        `json:"recipients"`
}

type ReportDelivery struct {
	ID        int64  `json:"id"`
	Recipient string `json:"recipient"`
	Status    string `json:"status"`
	Attempts  int64  `json:"attempts"`
	Error     string `json:"error,omitempty"`
	CreatedAt int64  `json:"created_at"`
	SentAt    *int64 `json:"sent_at,omitempty"`
}

type ReportDetail struct {
	Report     reports.Report   `json:"report"`
	CreatedAt  int64            `json:"created_at"`
	Status     string           `json:"status"`
	Deliveries []ReportDelivery `json:"deliveries"`
}

type SendMailRequest struct {
	To []string `json:"to,omitempty" validate:"optional"`
}

type GenerateReportRequest struct {
	Period string `json:"period"`
	Send   bool   `json:"send,omitempty" validate:"optional"`
}

type GeneratedReport struct {
	ID int64 `json:"id"`
}

type WatchesResponse struct {
	Watches []reports.LiveWatch `json:"watches"`
}
