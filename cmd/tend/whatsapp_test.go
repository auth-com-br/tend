package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestTendWhatsAppIsFoundOnPathOrExplainedWhenMissing: `tend whatsapp` runs
// the tend-whatsapp it finds, and without one says how to install it — from
// the store, since the package an upgrade removes is gone. If it regresses,
// the command fails with a bare "not found", runs nothing, or sends the
// person to build it from a checkout.
func TestTendWhatsAppIsFoundOnPathOrExplainedWhenMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for the binary")
	}
	t.Setenv("TEND_DATA_DIR", t.TempDir())
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	if _, err := findWhatsApp(); !errors.Is(err, errNoWhatsApp) {
		t.Fatalf("with none installed: err = %v", err)
	} else if !strings.Contains(err.Error(), "tend plugin store install whatsapp -yes") || !strings.Contains(err.Error(), "Plugins") {
		t.Errorf("with none installed: %q; want the store named, where WhatsApp comes from now", err)
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "tend-whatsapp")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	got, err := findWhatsApp()
	if err != nil || got != fake {
		t.Fatalf("found %q, %v; want %q", got, err, fake)
	}
}

// TestTheStoresWhatsAppComesFirst: a tend-whatsapp installed from the store
// wins over one on PATH. If it regresses, an update from the window installs
// a binary that `tend whatsapp` never runs.
func TestTheStoresWhatsAppComesFirst(t *testing.T) {
	data := t.TempDir()
	t.Setenv("TEND_DATA_DIR", data)
	onPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(onPath, "tend-whatsapp"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", onPath)
	stored := filepath.Join(data, "plugins", "whatsapp", "tend-whatsapp")
	if err := os.MkdirAll(filepath.Dir(stored), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stored, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := findWhatsApp(); err != nil || got != stored {
		t.Fatalf("found %q, %v; want %q", got, err, stored)
	}
}
