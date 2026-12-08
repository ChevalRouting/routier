package mail

import (
	"context"
	"strings"
	"testing"
)

func TestCompose(t *testing.T) {
	raw := string(compose("Routier", "routier@example.org", Message{To: "a@example.org", Subject: "Rapport réseau", Body: "line one\nline two"}))
	if !strings.Contains(raw, "Subject: =?utf-8?q?") || !strings.Contains(raw, "line one\r\nline two") {
		t.Fatalf("unexpected message:\n%s", raw)
	}
}

func TestSendRejectsHeaderInjection(t *testing.T) {
	config := Config{Host: "127.0.0.1", From: "routier@example.org", Port: 1}
	if err := Send(context.Background(), config, Message{To: "a@example.org\r\nBcc: x@example.org"}); err == nil || !strings.Contains(err.Error(), "header") {
		t.Fatalf("header injection must be refused, got %v", err)
	}

	if err := Send(context.Background(), Config{}, Message{To: "a@example.org"}); err != ErrNotConfigured {
		t.Fatalf("unconfigured mail must fail, got %v", err)
	}
}
