package nat

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNAT64CapabilityRequiresToolsAndMatchingModule(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("PATH", directory)
	if nat64Available(context.Background()) {
		t.Fatal("advertised NAT64 without Jool")
	}

	if err := os.WriteFile(filepath.Join(directory, "jool"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}

	if nat64Available(context.Background()) {
		t.Fatal("advertised NAT64 without a module loader")
	}

	probe := filepath.Join(directory, "modinfo")
	if err := os.WriteFile(probe, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}

	if nat64Available(context.Background()) {
		t.Fatal("advertised NAT64 with no module for the running kernel")
	}

	if err := os.WriteFile(probe, []byte("#!/bin/sh\n[ \"$1\" = -F ] && [ \"$2\" = filename ] && [ \"$3\" = jool ]\n"), 0755); err != nil {
		t.Fatal(err)
	}

	if !nat64Available(context.Background()) {
		t.Fatal("missing available NAT64 capability")
	}
}
