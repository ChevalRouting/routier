package render

import (
	"strings"
	"testing"
)

func TestBootFirewall(t *testing.T) {
	content, err := BootFirewall()
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"hook input priority filter; policy drop;",
		"hook forward priority filter; policy drop;",
		"ct state established,related accept",
		"tcp dport { ssh, 8080 } accept",
		"meta l4proto 112 accept",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("missing %q in:\n%s", want, content)
		}
	}

	if strings.Contains(content, "flush") {
		t.Errorf("boot firewall must not flush:\n%s", content)
	}
}
