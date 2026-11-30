package main

import (
	"testing"

	"github.com/auth-com-br/tend/internal/config"
)

// TestFoldedGroupsAreFoldedWhenTendIsOpenedAgain: a group folded shut, on
// this machine or another one in the list, is shut in the next client on
// the same session, and a group opened again is open. If it regresses,
// every group comes back open each time tend is opened.
func TestFoldedGroupsAreFoldedWhenTendIsOpenedAgain(t *testing.T) {
	t.Setenv("TEND_STATE_DIR", t.TempDir())
	open := func(session string) *tui {
		tu := &tui{config: config.Defaults(), session: session, folded: make(map[string]bool)}
		tu.loadFolds()
		tu.machines = &machinesState{folded: make(map[string]bool), remoteFolded: tu.takeSavedRemote()}
		return tu
	}

	first := open("work")
	first.toggleGroup("acme")
	first.toggleGroup("globex")
	first.toggleGroup("globex") // opened again
	first.toggleRemoteGroup("m1", "builds")

	again := open("work")
	if !again.folded["acme"] || again.folded["globex"] {
		t.Errorf("after reopening: %v, want acme folded and globex open", again.folded)
	}
	if !again.machines.remoteFolded["m1"]["builds"] {
		t.Errorf("the other machine's group: %v", again.machines.remoteFolded)
	}
	if other := open("home"); other.folded["acme"] {
		t.Error("another session's group folded by this one's")
	}

}
