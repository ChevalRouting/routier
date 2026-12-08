package config

import "testing"

func TestValidateNotificationsAndReports(t *testing.T) {
	badHour := 24
	cfg := &Config{
		Interfaces: map[string]*Interface{"wan": {Device: "eth0"}},
		Notifications: &NotificationsConfig{
			Mail:   &MailConfig{Host: "", From: "Routier <noc@example.net>", Security: "ssl", Recipients: []string{"ops@example.net", "bad\r\nBcc: x@example.net"}},
			Alerts: &AlertsConfig{BGP: true},
		},
		Monitoring: &MonitoringConfig{Reports: &ReportsConfig{Hour: &badHour, Watches: []FlowWatch{
			{Name: "uplink", Interface: "wan"},
			{Name: "uplink", Interface: "lan", Peer: "wan"},
		}}},
	}

	errs := Validate(cfg, false)
	for _, want := range []string{
		"notifications.mail.host is required",
		"notifications.mail.security must be starttls, tls or none",
		"notifications.mail.from",
		"notifications.mail.recipients[1]",
		"notifications.alerts needs notifications.mail",
		"monitoring.reports.hour must be between 0 and 23",
		`monitoring.reports.watches[1].name "uplink" is used twice`,
		`monitoring.reports.watches[1].interface "lan" is not a configured interface`,
		"monitoring.reports.watches[1].peer needs monitoring.flows",
	} {
		if !hasErr(errs, want) {
			t.Errorf("missing %q in %v", want, errs)
		}
	}
}

func TestValidMailConfig(t *testing.T) {
	cfg := &Config{
		Interfaces:    map[string]*Interface{"wan": {Device: "eth0"}},
		Notifications: &NotificationsConfig{Mail: &MailConfig{Host: "smtp.example.net", From: "noc@example.net", Recipients: []string{"ops@example.net"}}, Alerts: &AlertsConfig{BGP: true}},
		Monitoring:    &MonitoringConfig{Reports: &ReportsConfig{Daily: true, Watches: []FlowWatch{{Name: "uplink", Interface: "wan", LimitMbps: 500}}}},
	}

	for _, err := range Validate(cfg, false) {
		if hasErr([]error{err}, "notifications") || hasErr([]error{err}, "monitoring.reports") {
			t.Errorf("unexpected error %v", err)
		}
	}
}

func TestValidateThresholds(t *testing.T) {
	cfg := &Config{
		Interfaces: map[string]*Interface{"wan": {Device: "eth0"}, "lan": {Device: "br0"}},
		Monitoring: &MonitoringConfig{Reports: &ReportsConfig{Watches: []FlowWatch{
			{Name: "a", Interface: "wan", Thresholds: []int{80}},
			{Name: "b", Interface: "lan", LimitMbps: 100, Thresholds: []int{80, 80, 0}, Percentile: 101},
		}}},
	}

	errs := Validate(cfg, false)
	for _, want := range []string{
		"monitoring.reports.watches[0].thresholds needs limit_mbps",
		"monitoring.reports.watches[1].thresholds[1] repeats 80",
		"monitoring.reports.watches[1].thresholds[2] must be between 1 and 200 percent",
		"monitoring.reports.watches[1].percentile must be between 1 and 100",
	} {
		if !hasErr(errs, want) {
			t.Errorf("missing %q in %v", want, errs)
		}
	}

	if got := (FlowWatch{}).PercentileOrDefault(); got != 95 {
		t.Fatalf("default percentile %d", got)
	}

	if got := (FlowWatch{LimitMbps: 100}).ThresholdsOrDefault(); len(got) != 1 || got[0] != 100 {
		t.Fatalf("default thresholds %v", got)
	}
}

func TestWebURL(t *testing.T) {
	cfg := &Config{Hostname: "rt1.example.net"}
	if got := cfg.WebURL(); got != "http://rt1.example.net:8080" {
		t.Fatalf("plain url %q", got)
	}

	cfg.Web = &Web{TLS: &WebTLS{ACME: &WebACME{Domains: []string{"router.example.net"}}}}
	if got := cfg.WebURL(); got != "https://router.example.net:8080" {
		t.Fatalf("tls url %q", got)
	}

	cfg.Notifications = &NotificationsConfig{BaseURL: "https://ui.example.net"}
	if got := cfg.WebURL(); got != "https://ui.example.net" {
		t.Fatalf("explicit url %q", got)
	}
}
