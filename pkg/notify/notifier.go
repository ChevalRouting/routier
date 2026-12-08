package notify

import (
	"context"
	"errors"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	webdb "github.com/ChevalRouting/routier/pkg/db"
	"github.com/ChevalRouting/routier/pkg/mail"
	"github.com/rs/zerolog/log"
)

const (
	flushBatch  = 20
	hourlyLimit = 60
	maxAttempts = 5
)

var (
	ErrNoRecipients = errors.New("no recipients configured")
	retryDelays     = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}
)

func SiteOf(cfg *config.Config) Site {
	site := Site{Router: cfg.Hostname, BaseURL: cfg.WebURL()}
	if site.Router == "" {
		site.Router = "routier"
	}

	return site
}

func MailConfigOf(cfg *config.Config) mail.Config {
	if !cfg.Notifications.MailEnabled() {
		return mail.Config{}
	}

	m := cfg.Notifications.Mail
	name := m.Name
	if name == "" {
		name = SiteOf(cfg).Router
	}

	return mail.Config{Host: m.Host, Port: m.Port, Username: m.Username, Password: m.Password, From: m.From, Name: name, Security: m.Security}
}

func Recipients(cfg *config.Config) []string {
	if !cfg.Notifications.MailEnabled() {
		return nil
	}

	return cfg.Notifications.Mail.Recipients
}

func Enqueue(ctx context.Context, db *webdb.DB, kind string, reportID *int64, email mail.Email, recipients []string) error {
	if len(recipients) == 0 {
		return ErrNoRecipients
	}

	now := time.Now().Unix()
	for _, to := range recipients {
		message, err := mail.Render(email, to)
		if err != nil {
			return err
		}

		if err := webdb.EnqueueMail(ctx, db, webdb.OutboxMessage{Kind: kind, ReportID: reportID, Recipient: to, Subject: message.Subject, Body: message.Body, HTML: message.HTML}, now); err != nil {
			return err
		}
	}

	return nil
}

func Flush(ctx context.Context, db *webdb.DB, cfg *config.Config) {
	settings := MailConfigOf(cfg)
	if !settings.Enabled() {
		return
	}

	now := time.Now()
	sent, err := webdb.MailSentSince(ctx, db, now.Add(-time.Hour).Unix())
	if err != nil || sent >= hourlyLimit {
		return
	}

	due, err := webdb.DueMail(ctx, db, now.Unix(), min(flushBatch, int(hourlyLimit-sent)))
	if err != nil {
		log.Error().Err(err).Msg("notify: read outbox")
		return
	}

	for _, msg := range due {
		deliver(ctx, db, settings, msg)
	}
}

func deliver(ctx context.Context, db *webdb.DB, settings mail.Config, msg webdb.OutboxMessage) {
	err := mail.Send(ctx, settings, mail.Message{To: msg.Recipient, Subject: msg.Subject, Body: msg.Body, HTML: msg.HTML})
	now := time.Now()
	switch {
	case err == nil:
		err = webdb.MarkMailSent(ctx, db, msg.ID, now.Unix())
	case int(msg.Attempts)+1 >= maxAttempts:
		log.Warn().Err(err).Str("to", msg.Recipient).Str("kind", msg.Kind).Msg("notify: giving up on a mail")
		err = webdb.MarkMailFailed(ctx, db, msg.ID, err.Error())
	default:
		delay := retryDelays[min(int(msg.Attempts), len(retryDelays)-1)]
		log.Warn().Err(err).Str("to", msg.Recipient).Dur("retry_in", delay).Msg("notify: mail delivery failed")
		err = webdb.MarkMailRetry(ctx, db, msg.ID, now.Add(delay).Unix(), err.Error())
	}

	if err != nil {
		log.Error().Err(err).Msg("notify: update outbox")
	}
}

func SendTest(ctx context.Context, cfg *config.Config, to []string, by string) error {
	settings := MailConfigOf(cfg)
	if !settings.Enabled() {
		return mail.ErrNotConfigured
	}

	if len(to) == 0 {
		to = Recipients(cfg)
	}

	if len(to) == 0 {
		return ErrNoRecipients
	}

	email := TestEmail(SiteOf(cfg), by, time.Now())
	for _, recipient := range to {
		message, err := mail.Render(email, recipient)
		if err != nil {
			return err
		}

		if err := mail.Send(ctx, settings, message); err != nil {
			return err
		}
	}

	return nil
}
