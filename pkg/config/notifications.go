package config

import (
	"fmt"
	"net/mail"
	"net/url"
	"strings"
)

const (
	DefaultReportHour   = 7
	DefaultReportTop    = 10
	MaxReportTop        = 50
	MaxThresholdPercent = 200
	DefaultPercentile   = 95
	DefaultWebPort      = 8080

	MailSecurityStartTLS = "starttls"
	MailSecurityTLS      = "tls"
	MailSecurityNone     = "none"
)

func (cfg *Config) WebURL() string {
	if cfg.Notifications != nil && cfg.Notifications.BaseURL != "" {
		return cfg.Notifications.BaseURL
	}

	host := cfg.Hostname
	scheme := "http"
	if cfg.Web != nil && cfg.Web.TLS != nil {
		scheme = "https"
		if acme := cfg.Web.TLS.ACME; acme != nil && len(acme.Domains) > 0 {
			host = acme.Domains[0]
		}
	}

	if host == "" {
		return ""
	}

	return fmt.Sprintf("%s://%s:%d", scheme, host, DefaultWebPort)
}

func (n *NotificationsConfig) MailEnabled() bool {
	return n != nil && n.Mail != nil && n.Mail.Host != "" && n.Mail.From != ""
}

func (n *NotificationsConfig) BGPAlerts() bool {
	return n.MailEnabled() && n.Alerts != nil && n.Alerts.BGP
}

func (n *NotificationsConfig) RollbackAlerts() bool {
	return n.MailEnabled() && n.Alerts != nil && n.Alerts.Rollback
}

func (r *ReportsConfig) HourOrDefault() int {
	if r == nil || r.Hour == nil {
		return DefaultReportHour
	}

	return *r.Hour
}

func (r *ReportsConfig) TopOrDefault() int {
	if r == nil || r.Top <= 0 {
		return DefaultReportTop
	}

	return min(r.Top, MaxReportTop)
}

func (r *ReportsConfig) Enabled() bool {
	return r != nil && (r.Daily || r.Weekly || r.Monthly)
}

func (m *MonitoringConfig) ReportWatches() []FlowWatch {
	if m == nil || m.Reports == nil {
		return nil
	}

	return m.Reports.Watches
}

func (cfg *Config) knownInterface(name string) bool {
	_, iface := cfg.Interfaces[name]
	_, wg := cfg.VPN.Wireguard[name]
	_, vrf := cfg.VRFs[name]
	return iface || wg || vrf
}

func validateNotifications(cfg *Config, add addfunc) {
	n := cfg.Notifications
	if n == nil {
		return
	}

	if n.BaseURL != "" {
		if u, err := url.Parse(n.BaseURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			add("notifications.base_url must be an http or https URL")
		}
	}

	if n.Alerts != nil && (n.Alerts.BGP || n.Alerts.Rollback) && !n.MailEnabled() {
		add("notifications.alerts needs notifications.mail with a host and a sender")
	}

	validateMail(n.Mail, add)
}

func validateMail(m *MailConfig, add addfunc) {
	if m == nil {
		return
	}

	if strings.TrimSpace(m.Host) == "" {
		add("notifications.mail.host is required")
	}

	if m.Port < 0 || m.Port > 65535 {
		add("notifications.mail.port must be between 1 and 65535")
	}

	switch m.Security {
	case "", MailSecurityStartTLS, MailSecurityTLS, MailSecurityNone:
	default:
		add("notifications.mail.security must be starttls, tls or none")
	}

	if _, err := mail.ParseAddress(m.From); err != nil || strings.ContainsAny(m.From, "<>\r\n") {
		add("notifications.mail.from %q is not a plain email address", m.From)
	}

	if strings.ContainsAny(m.Name, "\r\n") {
		add("notifications.mail.name must be a single line")
	}

	for i, to := range m.Recipients {
		if _, err := mail.ParseAddress(to); err != nil || strings.ContainsAny(to, "<>\r\n") {
			add("notifications.mail.recipients[%d] %q is not a plain email address", i, to)
		}
	}
}

func (w FlowWatch) PercentileOrDefault() int {
	if w.Percentile <= 0 {
		return DefaultPercentile
	}

	return w.Percentile
}

func (w FlowWatch) ThresholdsOrDefault() []int {
	if w.LimitMbps <= 0 {
		return nil
	}

	if len(w.Thresholds) == 0 {
		return []int{100}
	}

	return w.Thresholds
}

func validateThresholds(path string, w FlowWatch, add addfunc) {
	if len(w.Thresholds) > 0 && w.LimitMbps <= 0 {
		add("%s.thresholds needs limit_mbps", path)
	}

	seen := map[int]bool{}
	for i, t := range w.Thresholds {
		if t < 1 || t > MaxThresholdPercent {
			add("%s.thresholds[%d] must be between 1 and %d percent", path, i, MaxThresholdPercent)
		}

		if seen[t] {
			add("%s.thresholds[%d] repeats %d", path, i, t)
		}

		seen[t] = true
	}
}

func validateReports(cfg *Config, add addfunc) {
	r := cfg.Monitoring.Reports
	if r == nil {
		return
	}

	if r.Hour != nil && (*r.Hour < 0 || *r.Hour > 23) {
		add("monitoring.reports.hour must be between 0 and 23")
	}

	if r.Top < 0 || r.Top > MaxReportTop {
		add("monitoring.reports.top must be between 1 and %d", MaxReportTop)
	}

	names := map[string]bool{}
	for i, w := range r.Watches {
		path := fmt.Sprintf("monitoring.reports.watches[%d]", i)
		if strings.TrimSpace(w.Name) == "" {
			add("%s.name is required", path)
		}

		if names[w.Name] {
			add("%s.name %q is used twice", path, w.Name)
		}

		names[w.Name] = true
		if !cfg.knownInterface(w.Interface) {
			add("%s.interface %q is not a configured interface", path, w.Interface)
		}

		if w.Peer != "" && !cfg.knownInterface(w.Peer) {
			add("%s.peer %q is not a configured interface", path, w.Peer)
		}

		if w.Peer != "" && w.Peer == w.Interface {
			add("%s.peer must differ from interface", path)
		}

		if w.Peer != "" && !cfg.Monitoring.FlowsEnabled() {
			add("%s.peer needs monitoring.flows to be enabled", path)
		}

		if w.LimitMbps < 0 {
			add("%s.limit_mbps must be positive", path)
		}

		if w.Percentile < 0 || w.Percentile > 100 {
			add("%s.percentile must be between 1 and 100", path)
		}

		validateThresholds(path, w, add)
	}
}
