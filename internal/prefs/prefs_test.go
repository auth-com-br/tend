package prefs

import (
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

// TestEachSessionHasAFileOfItsOwn: the file is the same each run for a
// session, and another for another session or the same name on another
// machine. If it regresses, folds are lost on reopening, or one session's
// folds fold another's groups.
func TestEachSessionHasAFileOfItsOwn(t *testing.T) {
	t.Setenv("TEND_STATE_DIR", t.TempDir())
	first, _ := Path("", "work")
	again, _ := Path("", "work")
	other, _ := Path("", "home")
	far, _ := Path("user@box", "work")
	def, _ := Path("", "")
	named, _ := Path("", "default")
	if first != again || first == other || first == far || def != named {
		t.Errorf("paths: %q %q %q %q, default %q %q", first, again, other, far, def, named)
	}
}

// TestFoldsAreReadBackAsTheyWereWritten: what one run stores, the next
// loads, and a missing or broken file is every group open. If it
// regresses, groups come back open, or tend will not start over a bad file.
func TestFoldsAreReadBackAsTheyWereWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client-shell", "x.json")
	if p := Load(path); len(p.CollapsedGroups) != 0 {
		t.Fatalf("no file: %+v", p)
	}
	want := Prefs{
		CollapsedGroups:       Groups(map[string]bool{"b": true, "a": true, "open": false}),
		RemoteCollapsedGroups: []Remote{{ProfileID: "m1", CollapsedGroups: []string{"far"}}},
	}
	if err := Store(path, want); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if !slices.Equal(got.CollapsedGroups, []string{"a", "b"}) || len(got.RemoteCollapsedGroups) != 1 || got.RemoteCollapsedGroups[0].CollapsedGroups[0] != "far" {
		t.Errorf("read back: %+v", got)
	}
	if !Folded(got.CollapsedGroups)["a"] {
		t.Error("a is not folded once read")
	}
}

// TestTwoClientsFoldingAtOnceLeaveAWholeFile: herdr's concurrent-stores
// test. If it regresses, the terminal and the window folding together leave
// a file neither can read, and every group opens.
func TestTwoClientsFoldingAtOnceLeaveAWholeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Store(path, Prefs{CollapsedGroups: []string{string(rune('a' + i))}}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if p := Load(path); len(p.CollapsedGroups) != 1 {
		t.Errorf("after eight stores at once: %+v", p)
	}
}

// TestEachClientKeepsOnlyItsOwnPart: the terminal writing its folds keeps
// the window's dock, and the other way round. If it regresses, folding a
// group in the terminal closes the window's dock the next time it opens.
func TestEachClientKeepsOnlyItsOwnPart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	if err := Update(path, func(p *Prefs) { p.Desktop = &Desktop{Dock: "files", DockWidth: 400} }); err != nil {
		t.Fatal(err)
	}
	if err := Update(path, func(p *Prefs) { p.CollapsedGroups = []string{"acme"} }); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if got.Desktop == nil || got.Desktop.Dock != "files" || !slices.Equal(got.CollapsedGroups, []string{"acme"}) {
		t.Errorf("after both: %+v (desktop %+v)", got, got.Desktop)
	}
}
