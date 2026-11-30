package core

import (
	"maps"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
)

// TestAGroupFoldedInTheWindowIsFoldedWhenItOpensAgain: a fold outlives the
// window, kept in the file the terminal reads for the same session. If it
// regresses, every group comes back open each time the window is opened.
func TestAGroupFoldedInTheWindowIsFoldedWhenItOpensAgain(t *testing.T) {
	s := openTest(t)
	s.ToggleGroup("acme")
	s.ToggleGroup("globex")
	s.ToggleGroup("globex")
	again, err := Open(s.name, tendBin, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	again.mu.Lock()
	folded := maps.Clone(again.folded)
	again.mu.Unlock()
	if !folded["acme"] || folded["globex"] {
		t.Errorf("after reopening: %v, want acme folded and globex open", folded)
	}
}
