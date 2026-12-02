package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// The file editor: a document tab that edits its file (Editor.qml), asked
// for by the owner instead of a terminal with an editor in it. The text
// lives in the window's TextEdit — its undo, its cursor, what is typed —
// and crosses to Go only when the file is read or saved, through
// Bridge.ask; it is never in the state sent at every change, which a large
// file would make slow to send each time something else moved.
//
// What Go keeps is what the file was when the editor last read or wrote
// it, so that a save over a file somebody else changed meanwhile (an agent,
// as often as not) is a question rather than their work lost, and so that
// the change is noticed while the file is open (watchEditors).

// editWatchEvery is how often the files open in editors are looked at for
// changes made outside them. A second: an agent's edit shows while the
// owner is still looking, and a stat a second per open file costs nothing.
const editWatchEvery = time.Second

// diskFile is what a file was when the editor read or wrote it: enough to
// tell, from a stat, that it may have changed, and from its contents that
// it has.
type diskFile struct {
	modTime time.Time
	size    int64
	sum     [32]byte
	missing bool
}

// editing is the Go side of an editor tab.
type editing struct {
	base diskFile
	// crlf is the file's lines ending in \r\n: the TextEdit holds lines
	// ending in \n, and they are given back their \r when saved, so that
	// saving a Windows file does not change every one of its lines.
	crlf bool
}

// ErrChangedOnDisk is a save refused because the file changed since the
// editor read it.
var ErrChangedOnDisk = errors.New("the file changed on disk since it was opened")

// editableText is whether a file shown in a document tab is edited there:
// text, whole, in UTF-8. A file cut short to be shown is not, or saving it
// would cut it short on disk; a file in another encoding would be saved as
// replacement characters.
func editableText(source string, truncated bool) bool {
	return !truncated && utf8.ValidString(source)
}

// readForEdit reads a file for the editor: its text with \n line ends,
// and what it was.
func readForEdit(path string) (text string, ed editing, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", editing{}, err
	}
	if !utf8.Valid(data) {
		return "", editing{}, fmt.Errorf("%s is not UTF-8 text: shown, not edited", filepath.Base(path))
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", editing{}, err
	}
	ed.base = diskFile{modTime: fi.ModTime(), size: fi.Size(), sum: sha256.Sum256(data)}
	text = string(data)
	if strings.Contains(text, "\r\n") {
		ed.crlf = true
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	return text, ed, nil
}

// statDisk is what the file is now, its contents read only when the stat
// says it may have changed from was.
func statDisk(path string, was diskFile) diskFile {
	fi, err := os.Stat(path)
	if err != nil {
		return diskFile{missing: true}
	}
	now := diskFile{modTime: fi.ModTime(), size: fi.Size()}
	if !was.missing && now.modTime.Equal(was.modTime) && now.size == was.size {
		now.sum = was.sum
		return now
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return diskFile{missing: true}
	}
	now.sum = sha256.Sum256(data)
	return now
}

// changedFrom is whether the file is not what the editor last had: gone,
// or other contents. Touched with the same contents is not a change.
func (d diskFile) changedFrom(was diskFile) bool {
	return d.missing != was.missing || d.sum != was.sum
}

// saveFileSafely writes a file whole and safely: to a file beside it, then
// renamed over it, so a crash mid-save leaves the old file rather than half
// of the new one. A link is followed, and the file it points to written,
// not replaced by a file where the link was; the mode is kept. (A file with
// several hard links is left with this name pointing at the new contents
// and the others at the old: what most editors' safe save does too.)
func saveFileSafely(path string, data []byte) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tend-*")
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	done = true
	return nil
}

// docLocked is the open document with this id. Called with s.mu held.
func (s *Session) docLocked(id int) *Doc {
	for i := range s.docs.list {
		if s.docs.list[i].ID == id {
			return &s.docs.list[i]
		}
	}
	return nil
}

// openEditorLocked brings forward the tab already editing path, in this
// space, at line; false when there is none. A file opened twice is one
// tab: two editors on one file would each save over the other.
func (s *Session) openEditorLocked(path string, line int) bool {
	for i := range s.docs.list {
		d := &s.docs.list[i]
		if d.Kind != "file" || !d.Editable || d.Path != path {
			continue
		}
		d.Workspace = s.workspace
		if line > 0 {
			d.Line = line
			d.LineRev++
		}
		s.docs.active = d.ID
		return true
	}
	return false
}

// DocText reads an editor tab's file, for its TextEdit to hold: when the
// tab opens, and when it is loaded again after a change on disk. What it
// read is what a save is compared with.
func (s *Session) DocText(id int) (string, error) {
	s.mu.Lock()
	d := s.docLocked(id)
	if d == nil || !d.Editable {
		s.mu.Unlock()
		return "", fmt.Errorf("no file open in tab %d", id)
	}
	path := d.Path
	s.mu.Unlock()

	text, ed, err := readForEdit(path)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	if d := s.docLocked(id); d != nil {
		d.edit = &ed
		d.Disk, d.Dirty = "", false
	}
	s.mu.Unlock()
	s.stateChanged()
	return text, nil
}

// SaveDoc writes an editor tab's text to its file. A file changed on disk
// since the editor read it is not written over unless force says so:
// ErrChangedOnDisk, for the editor to ask.
func (s *Session) SaveDoc(id int, text string, force bool) error {
	s.mu.Lock()
	d := s.docLocked(id)
	if d == nil || !d.Editable || d.edit == nil {
		s.mu.Unlock()
		return fmt.Errorf("no file open in tab %d", id)
	}
	path, ed := d.Path, *d.edit
	s.mu.Unlock()

	if !force && statDisk(path, ed.base).changedFrom(ed.base) {
		s.mu.Lock()
		if d := s.docLocked(id); d != nil && d.Disk == "" {
			d.Disk = "changed"
			d.DiskRev++
		}
		s.mu.Unlock()
		s.stateChanged()
		return ErrChangedOnDisk
	}
	data := []byte(text)
	if ed.crlf {
		data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	}
	if err := saveFileSafely(path, data); err != nil {
		return fmt.Errorf("could not save %s: %w", filepath.Base(path), err)
	}
	ed.base = statDisk(path, diskFile{missing: true})
	s.mu.Lock()
	if d := s.docLocked(id); d != nil {
		d.edit = &ed
		d.Dirty, d.Disk = false, ""
	}
	s.mu.Unlock()
	s.stateChanged()
	s.say("saved " + filepath.Base(path))
	return nil
}

// KeepMine answers a change on disk by keeping what the editor has: the
// file as it is now becomes what a save is compared with, so the next save
// writes over it without asking again.
func (s *Session) KeepMine(id int) {
	s.mu.Lock()
	d := s.docLocked(id)
	if d == nil || d.edit == nil {
		s.mu.Unlock()
		return
	}
	path, was := d.Path, d.edit.base
	s.mu.Unlock()
	now := statDisk(path, was)
	s.mu.Lock()
	if d := s.docLocked(id); d != nil && d.edit != nil {
		d.edit.base = now
		d.Disk = ""
	}
	s.mu.Unlock()
	s.stateChanged()
}

// SetDocDirty is the editor saying its text is or is not what was last
// read or saved: the tab shows a dot, and closing it asks.
func (s *Session) SetDocDirty(id int, dirty bool) {
	s.mu.Lock()
	d := s.docLocked(id)
	changed := d != nil && d.Dirty != dirty
	if changed {
		d.Dirty = dirty
	}
	s.mu.Unlock()
	if changed {
		s.stateChanged()
	}
}

// watchEditors looks at the files open in editors every editWatchEvery,
// and marks one changed or deleted on disk when it is no longer what its
// editor read or wrote. Started with the first editor, it runs until the
// session closes.
func (s *Session) watchEditors() {
	s.editWatch.Do(func() {
		go func() {
			tick := time.NewTicker(editWatchEvery)
			defer tick.Stop()
			for {
				select {
				case <-s.done:
					return
				case <-tick.C:
					s.checkEditors()
				}
			}
		}()
	})
}

// checkEditors is one look. No file is read under the lock; a tab whose
// base moved while its file was being looked at (it was saved, or read
// again) is left for the next look, or its own save would be taken for
// somebody else's change.
func (s *Session) checkEditors() {
	type look struct {
		id   int
		path string
		base diskFile
	}
	var looks []look
	s.mu.Lock()
	for _, d := range s.docs.list {
		if d.Editable && d.edit != nil && d.Disk == "" {
			looks = append(looks, look{d.ID, d.Path, d.edit.base})
		}
	}
	s.mu.Unlock()
	changed := false
	for _, l := range looks {
		now := statDisk(l.path, l.base)
		if !now.changedFrom(l.base) {
			continue
		}
		s.mu.Lock()
		if d := s.docLocked(l.id); d != nil && d.edit != nil && d.edit.base == l.base && d.Disk == "" {
			d.Disk = "changed"
			if now.missing {
				d.Disk = "deleted"
			}
			d.DiskRev++
			changed = true
		}
		s.mu.Unlock()
	}
	if changed {
		s.stateChanged()
	}
}

// EditorTab is an editor kept open in the window, in any space: the
// window keeps one TextEdit for each, so what is typed in one, its undo
// and its place, are there when its tab is shown again.
type EditorTab struct {
	ID        int    `json:"id"`
	Path      string `json:"path"`
	Workspace uint64 `json:"workspace"`
	// DiskRev counts the changes on disk noticed; Line and LineRev a line
	// to go to, asked for again each time LineRev moves.
	DiskRev int    `json:"diskRev"`
	Disk    string `json:"disk,omitempty"`
	Line    int    `json:"line,omitempty"`
	LineRev int    `json:"lineRev,omitempty"`
	Dirty   bool   `json:"dirty,omitempty"`
}

// editorsLocked is every editor open. Called with s.mu held.
func (s *Session) editorsLocked() []EditorTab {
	var out []EditorTab
	for _, d := range s.docs.list {
		if d.Kind == "file" && d.Editable {
			out = append(out, EditorTab{ID: d.ID, Path: d.Path, Workspace: d.Workspace, DiskRev: d.DiskRev, Disk: d.Disk, Line: d.Line, LineRev: d.LineRev, Dirty: d.Dirty})
		}
	}
	return out
}

// AskDoc answers the editor's Bridge.ask calls: "doc.text" and
// "doc.save", as JSON — {"text"} or {"error"}, and {"conflict":true} for
// a save over a file changed on disk.
func (s *Session) AskDoc(method string, raw []byte) string {
	var a struct {
		ID    int    `json:"id"`
		Text  string `json:"text"`
		Force bool   `json:"force"`
	}
	answer := map[string]any{}
	if err := json.Unmarshal(raw, &a); err != nil {
		answer["error"] = err.Error()
	} else {
		switch method {
		case "doc.text":
			text, err := s.DocText(a.ID)
			if err != nil {
				answer["error"] = err.Error()
			} else {
				answer["text"] = text
			}
		case "doc.save":
			switch err := s.SaveDoc(a.ID, a.Text, a.Force); {
			case errors.Is(err, ErrChangedOnDisk):
				answer["conflict"] = true
			case err != nil:
				answer["error"] = err.Error()
			default:
				answer["ok"] = true
			}
		case "browser.scripts":
			// What a browser tab injects (browser.go): asked once per tab.
			answer["agent"], answer["pick"] = BrowserScripts()
		case "browser.shot":
			path, err := ShotPath()
			if err != nil {
				answer["error"] = err.Error()
			} else {
				answer["path"] = path
			}
		default:
			answer["error"] = "unknown: " + method
		}
	}
	out, _ := json.Marshal(answer)
	return string(out)
}
