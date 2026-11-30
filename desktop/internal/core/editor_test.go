package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// openEditor opens path in an editor tab and reads it as the editor does
// when its tab is made.
func openEditor(t *testing.T, s *Session, path string) (int, string) {
	t.Helper()
	if err := s.OpenFile(path, 0); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Doc == nil || !st.Doc.Editable {
		t.Fatalf("%s did not open in an editor: %+v", path, st.Doc)
	}
	if len(st.Doc.Lines) != 0 {
		t.Error("an editor's tab sends the file's lines in the state at every change")
	}
	text, err := s.DocText(st.Doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	return st.Doc.ID, text
}

func editorTab(s *Session, id int) EditorTab {
	for _, e := range s.State().Editors {
		if e.ID == id {
			return e
		}
	}
	return EditorTab{}
}

// TestAFileIsEditedAndSavedInItsTab: a text file opens in an editor, what
// is typed is saved to it, and the tab says while it is not saved. If it
// regresses, the owner edits in a terminal again, or closes a tab and
// loses what was typed.
func TestAFileIsEditedAndSavedInItsTab(t *testing.T) {
	s := openTest(t)
	path := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	id, text := openEditor(t, s, path)
	if text != "package main\n" {
		t.Fatalf("the editor was given %q", text)
	}
	s.SetDocDirty(id, true)
	if d := s.State().Docs; len(d) != 1 || !d[0].Dirty {
		t.Errorf("the tab does not say it is not saved: %+v", d)
	}
	if err := s.SaveDoc(id, "package main\n\nfunc main() {}\n", false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "package main\n\nfunc main() {}\n" {
		t.Errorf("on disk: %q", got)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o640 {
		t.Errorf("saving changed the mode to %v", fi.Mode().Perm())
	}
	if d := s.State().Docs; d[0].Dirty {
		t.Error("still not saved, once saved")
	}
	// Opened again, it is the same tab, at the line asked for.
	if err := s.OpenFile(path, 3); err != nil {
		t.Fatal(err)
	}
	if len(s.State().Docs) != 1 {
		t.Errorf("the file opened twice is two tabs: %+v", s.State().Docs)
	}
	if e := editorTab(s, id); e.Line != 3 || e.LineRev == 0 {
		t.Errorf("not taken to line 3: %+v", e)
	}
}

// TestAChangeOnDiskIsNoticedAndNotSavedOver: a file an agent changes while
// it is open is said to have changed, and saving over it is a question
// until the owner chooses. If it regresses, the editor silently writes
// over an agent's work, or shows a file that is no longer what is on disk.
func TestAChangeOnDiskIsNoticedAndNotSavedOver(t *testing.T) {
	s := openTest(t)
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, _ := openEditor(t, s, path)
	// The agent's write, a moment later: a file system's times can be
	// coarse, and the contents are what tell.
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte("the agent's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the change to be noticed", func() bool { return editorTab(s, id).Disk == "changed" })
	rev := editorTab(s, id).DiskRev

	if err := s.SaveDoc(id, "mine, edited\n", false); err != ErrChangedOnDisk {
		t.Fatalf("saving over it: %v, want ErrChangedOnDisk", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "the agent's\n" {
		t.Fatalf("the agent's change was written over: %q", got)
	}
	answer := s.AskDoc("doc.save", []byte(`{"id":`+itoa(id)+`,"text":"x"}`))
	var a map[string]any
	if json.Unmarshal([]byte(answer), &a) != nil || a["conflict"] != true {
		t.Errorf("the editor is told %s, not that it is a conflict", answer)
	}

	// Kept mine: the next save goes through.
	s.KeepMine(id)
	if err := s.SaveDoc(id, "mine, edited\n", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine, edited\n" {
		t.Errorf("after keeping mine: %q", got)
	}
	// Its own save is not taken for somebody else's change.
	time.Sleep(3 * editWatchEvery)
	if e := editorTab(s, id); e.Disk != "" || e.DiskRev != rev {
		t.Errorf("the editor's own save was noticed as a change on disk: %+v", e)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the deletion to be noticed", func() bool { return editorTab(s, id).Disk == "deleted" })
	if err := s.SaveDoc(id, "back\n", true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "back\n" {
		t.Errorf("saved again after deletion: %q", got)
	}
}

// TestSavingKeepsWindowsLineEndsAndLinks: a file whose lines end in \r\n
// keeps them, and a link is written through, not replaced. If it
// regresses, saving one line of a Windows file changes all of them in the
// diff, or a linked config file becomes a copy that the link no longer
// reaches.
func TestSavingKeepsWindowsLineEndsAndLinks(t *testing.T) {
	s := openTest(t)
	dir := t.TempDir()
	real := filepath.Join(dir, "real.ini")
	if err := os.WriteFile(real, []byte("a=1\r\nb=2\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.ini")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	id, text := openEditor(t, s, link)
	if text != "a=1\nb=2\n" {
		t.Fatalf("the editor was given %q", text)
	}
	if err := s.SaveDoc(id, "a=1\nb=3\n", false); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced by a file: %v %v", fi.Mode(), err)
	}
	if got, _ := os.ReadFile(real); string(got) != "a=1\r\nb=3\r\n" {
		t.Errorf("the file the link points to: %q", got)
	}
}

// TestAFileThatCannotBeEditedWholeIsOnlyShown: a file cut short to be
// shown, or not UTF-8, opens read-only. If it regresses, saving a large
// file cuts it short on disk, or a Latin-1 file is saved as replacement
// characters.
func TestAFileThatCannotBeEditedWholeIsOnlyShown(t *testing.T) {
	s := openTest(t)
	dir := t.TempDir()
	latin := filepath.Join(dir, "latin1.txt")
	if err := os.WriteFile(latin, []byte("caf\xe9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(dir, "big.log")
	line := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde\n")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < (3<<20)/len(line); i++ {
		_, _ = f.Write(line)
	}
	_ = f.Close()
	for _, p := range []string{latin, big} {
		if err := s.OpenFile(p, 0); err != nil {
			t.Fatal(err)
		}
		if d := s.State().Doc; d == nil || d.Editable {
			t.Errorf("%s opened to edit: %+v", filepath.Base(p), d != nil && d.Editable)
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
