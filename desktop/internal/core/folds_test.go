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

// TestTheDockOpensAsItWasLeft: the dock's tab open and the width it was
// dragged to are there when the window opens again on the session. If it
// regresses, the owner opens the tab they were working in, and drags it
// wide again, every time the window opens.
func TestTheDockOpensAsItWasLeft(t *testing.T) {
	s := openTest(t)
	s.ToggleDock("tasks")
	s.SetDockWidth(520)
	again, err := Open(s.name, tendBin, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	st := again.State()
	if st.Dock == nil || st.Dock.Tab != "tasks" || st.DockWidth != 520 {
		t.Errorf("reopened: dock %+v, width %d; want tasks, 520", st.Dock, st.DockWidth)
	}

	// Closed, it stays closed.
	again.ToggleDock("tasks")
	third, err := Open(s.name, tendBin, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer third.Close()
	if d := third.State().Dock; d != nil {
		t.Errorf("a dock closed opened again: %+v", d)
	}
}
