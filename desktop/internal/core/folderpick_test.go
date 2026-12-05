package core

import (
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
)

// TestAGroupsFolderCanBeChosenRatherThanTyped: "set folder" on a group
// offers the desktop's folder chooser, opening in the folder already set,
// and a window on another machine does not offer this computer's folders.
// If it regresses, the whole path is typed out by hand again, or a remote
// group is given a folder that exists only here.
func TestAGroupsFolderCanBeChosenRatherThanTyped(t *testing.T) {
	s := openTest(t)
	dir := t.TempDir()
	if err := s.client.GroupWorkspace(spaceOf(s), "work"); err != nil {
		t.Fatal(err)
	}
	if err := s.client.SetGroupDir("work", dir); err != nil {
		t.Fatal(err)
	}
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	ask := func(s *Session) *Prompt {
		t.Helper()
		s.OpenMenu("group", 0, 0, 0, "work", 10, 10)
		st := s.State()
		if st.Menu == nil {
			t.Fatal("no group menu")
		}
		for i, it := range st.Menu.Items {
			if strings.HasPrefix(it, "folder: ") || it == "set folder..." {
				if err := s.PickMenu(i); err != nil {
					t.Fatal(err)
				}
				return s.State().Prompt
			}
		}
		t.Fatalf("no folder item in %+v", st.Menu.Items)
		return nil
	}
	if p := ask(s); p == nil || p.Browse != dir {
		t.Errorf("the prompt: %+v, want the chooser opening in %s", p, dir)
	}
	s.CancelPrompt()

	farMachine(t)
	far, err := OpenAt(Place{Host: "user@farhost", Session: "far"}, tendBin, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer far.Close()
	// A first space, which a window no longer makes on its own.
	if err := far.ensurePane(); err != nil {
		t.Fatal(err)
	}
	if err := far.client.GroupWorkspace(spaceOf(far), "work"); err != nil {
		t.Fatal(err)
	}
	if p := ask(far); p == nil || p.Browse != "" {
		t.Errorf("a window on another machine offers this one's folders: %+v", p)
	}
}

func spaceOf(s *Session) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workspace
}
