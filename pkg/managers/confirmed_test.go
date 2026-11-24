package managers

import (
	"os"
	"path/filepath"
	"testing"
)

func useConfirmedFile(t *testing.T) {
	t.Helper()

	t.Cleanup(SetConfirmedFile(filepath.Join(t.TempDir(), "confirmed.json")))
}

func TestConfirmedContentRoundTrip(t *testing.T) {
	useConfirmedFile(t)
	configPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(configPath, []byte("hostname: confirmed\n"), 0600); err != nil {
		t.Fatal(err)
	}

	saveConfirmed(configPath)
	if err := os.WriteFile(configPath, []byte("hostname: candidate\n"), 0600); err != nil {
		t.Fatal(err)
	}

	got, ok := confirmedContent(configPath)
	if !ok || got != "hostname: confirmed\n" {
		t.Fatalf("confirmed content = %q, %v", got, ok)
	}

	if _, ok := confirmedContent(filepath.Join(t.TempDir(), "other.yml")); ok {
		t.Fatal("confirmed content returned for a different config path")
	}
}

func TestConfirmedContentMissing(t *testing.T) {
	useConfirmedFile(t)

	if _, ok := confirmedContent("/etc/routier/config.yml"); ok {
		t.Fatal("confirmed content reported without a saved copy")
	}
}

func TestPendingRecordsConfigPathWithoutPersist(t *testing.T) {
	usePendingFile(t)
	configPath := filepath.Join(t.TempDir(), "config.yml")

	if err := setPending("snap-1", 60, "cli", configPath, nil); err != nil {
		t.Fatal(err)
	}

	state, err := readPending()
	if err != nil {
		t.Fatal(err)
	}

	if state.ConfigPath != configPath || state.Config != nil {
		t.Fatalf("pending = %+v", state)
	}

	if _, ok := PendingConfig(configPath); ok {
		t.Fatal("cli pending apply reported a config to persist")
	}

	if err := persistPending(state); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("persisting a cli pending apply wrote the config: %v", err)
	}
}
