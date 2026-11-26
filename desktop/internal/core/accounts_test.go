package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
)

// TestTheErrorsTabConnectsAServer: with no server kept, the errors tab
// connects one in the window, as the TUI's connect box does — a token the
// server refuses is said and nothing is kept; one it takes is written to
// the settings file and the errors are listed. If it regresses, the window
// says to connect and gives no way to, as the owner found.
func TestTheErrorsTabConnectsAServer(t *testing.T) {
	// A keyring of the test's own: with secret-tool on the PATH, a token
	// would otherwise go to the keyring of whoever runs the tests.
	bin, store := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
cmd=$1; shift
name=""
while [ $# -gt 0 ]; do [ "$1" = account ] && name=$2; shift; done
f="` + store + `/$(echo "$name" | tr ':/' '__')"
case $cmd in
store) cat > "$f" ;;
lookup) [ -f "$f" ] || exit 1; cat "$f" ;;
clear) rm -f "$f" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "secret-tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	srv, _ := fakeGlitchTip(t)

	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	s.ToggleDock("errors")
	waitFor(t, "the tab, with nothing connected", func() bool {
		d := s.State().Dock
		return d != nil && d.Errors != nil && !d.Errors.Connected
	})

	if err := s.Errors(ErrorsAction{Do: "connect", URL: srv.URL, Token: "wrong"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the refusal said", func() bool { c := s.State().Dock.Errors.Connect; return !c.Testing && c.Error != "" })
	path, _ := config.Path()
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "wrong") {
		t.Fatal("a token the server refused was kept")
	}

	if err := s.Errors(ErrorsAction{Do: "connect", URL: srv.URL, Token: "good"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the errors of the server connected", func() bool {
		e := s.State().Dock.Errors
		return e.Connected && len(e.Errors) == 1 && e.Errors[0].ShortID == "API-26"
	})
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "[errors.sources.") || !strings.Contains(string(raw), `token = "keyring:glitchtip:`) {
		t.Errorf("the settings file is:\n%s", raw)
	}
	if strings.Contains(string(raw), `"good"`) {
		t.Error("the token was written to the file with a keyring there")
	}
}
