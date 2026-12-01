package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTheCompanyChosenIsKeptWhereTheTerminalAlwaysKeptIt: a session of this
// computer keeps the company chosen in "company-<session>", the file the
// terminal wrote before the window read it, and a session of the same name
// on another machine keeps its own. If it regresses, updating tend forgets
// the company each person had chosen, or a window on a server shows a
// company of this computer's session — the ids are each session's own.
func TestTheCompanyChosenIsKeptWhereTheTerminalAlwaysKeptIt(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEND_STATE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "company-work"), []byte("7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadCompany("", "work"); got != 7 {
		t.Fatalf("the terminal's file read as %d, want 7", got)
	}
	if got := LoadCompany("user@box", "work"); got != 0 {
		t.Errorf("another machine's session read this one's company: %d", got)
	}

	SaveCompany("user@box", "work", 3)
	SaveCompanySpaces("user@box", "work", map[uint64]uint64{3: 12, 0: 4})
	if got := LoadCompany("user@box", "work"); got != 3 {
		t.Errorf("another machine's company read back as %d", got)
	}
	if got := LoadCompanySpaces("user@box", "work"); got[3] != 12 || got[0] != 4 || len(got) != 2 {
		t.Errorf("another machine's spaces read back as %v", got)
	}
	if got := LoadCompany("", "work"); got != 7 {
		t.Errorf("saving another machine's changed this one's: %d", got)
	}

	SaveCompany("", "work", 0)
	if _, err := os.Stat(filepath.Join(dir, "company-work")); !os.IsNotExist(err) {
		t.Errorf("choosing every space left the file: %v", err)
	}
}

// TestHidingNamesIsRememberedAcrossClients: what one client turns on, the
// next client to start reads, and off removes it. If it regresses, a
// recording that reconnects shows every name it was hiding.
func TestHidingNamesIsRememberedAcrossClients(t *testing.T) {
	t.Setenv("TEND_STATE_DIR", t.TempDir())
	if LoadPrivacy() {
		t.Fatal("on before anyone turned it on")
	}
	SavePrivacy(true)
	if !LoadPrivacy() {
		t.Fatal("turned on and read as off")
	}
	SavePrivacy(false)
	if LoadPrivacy() {
		t.Fatal("turned off and read as on")
	}
}
