package core

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/auth-com-br/tend/internal/explorer"
	"github.com/auth-com-br/tend/internal/ui"
	"github.com/auth-com-br/tend/internal/vt"
)

// Links and file paths in a pane, tend-desktop's own (docs/PORTING.md,
// "Different from herdr on purpose"). herdr opens a web URL on ctrl+click
// and the TUI does the same; the window has a browser and an editor of its
// own, so a ctrl+click there asks what to do instead: a web link in tend's
// browser or the system's, a file in the editor at the line it names or
// shown in its folder. With ctrl held, what a click would act on is
// underlined, as in the TUI.
//
// Ctrl+click is taken before the pane's program gets the mouse, which
// agents hold (Claude Code reports every event): a plain click never
// reaches tend in such a pane. A ctrl+click on nothing is left to the
// program, which may have a use for it.

type linkKind int

const (
	linkWeb linkKind = iota + 1
	linkFile
	linkDir
)

// linkTarget is what a ctrl+click is on: a web URL, or a file or folder by
// its absolute path, with the line a path named; and where it is on the
// pane, to underline.
type linkTarget struct {
	Kind            linkKind
	URL, Path       string
	Line            int
	Row, Start, End int
}

// linkHover is the span underlined while ctrl is held over it.
type linkHover struct {
	Row, Start, End int
}

// Menu actions of the link menu, run by runLinkMenu.
const (
	linkOpenBrowser = "link-browser"
	linkOpenSystem  = "link-system"
	linkCopy        = "link-copy"
	linkEdit        = "link-edit"
	linkReveal      = "link-reveal"
)

// linkFound is what was read off a pane under the lock, for linkAt to
// resolve outside it: a path is looked for on disk.
type linkFound struct {
	ok              bool
	web             string
	path            string // as written, or a file:// link's
	line            int
	row, start, end int
	dirs            []string
	remote          bool
}

// linkAt is what a ctrl+click at a pane's cell would act on.
func (s *Session) linkAt(pane uint64, x, y int) (linkTarget, bool) {
	s.mu.Lock()
	f := s.linkFoundLocked(pane, x, y)
	s.mu.Unlock()
	if !f.ok {
		return linkTarget{}, false
	}
	t := linkTarget{Row: f.row, Start: f.start, End: f.end}
	if f.web != "" {
		t.Kind, t.URL = linkWeb, f.web
		return t, true
	}
	if f.remote {
		// The session's files are on another machine, not here.
		return linkTarget{}, false
	}
	path, dir, ok := resolvePath(f.path, f.dirs)
	if !ok {
		return linkTarget{}, false
	}
	t.Kind, t.Path, t.Line = linkFile, path, f.line
	if dir {
		t.Kind, t.Line = linkDir, 0
	}
	return t, true
}

// linkFoundLocked reads the cell's OSC 8 link, else a web URL in its row,
// else a file path in it. Called with s.mu held.
func (s *Session) linkFoundLocked(pane uint64, x, y int) linkFound {
	pv := s.panes[pane]
	if pv == nil {
		return linkFound{}
	}
	screen := pv.screen
	if pv.scroll != nil {
		screen = pv.scroll
	}
	if screen == nil {
		return linkFound{}
	}
	f := linkFound{row: y, remote: s.place.Remote(), dirs: s.paneDirsLocked(pane)}
	if start, end, uri, ok := hyperlinkAt(screen, x, y); ok {
		f.start, f.end = start, end
		switch {
		case strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://"):
			f.ok, f.web = true, uri
			return f
		case strings.HasPrefix(uri, "file://"):
			// A file:// link names its host: another machine's file is
			// not one to open here.
			if u, err := url.Parse(uri); err == nil && u.Path != "" && localHost(u.Host) {
				f.ok, f.path = true, u.Path
				return f
			}
		}
		// Another scheme: the text under it may still name something.
	}
	row := rowText(screen, y)
	if span, ok := ui.LinkAt(row, x); ok {
		f.ok, f.web, f.start, f.end = true, span.URL, span.Start, span.End
		return f
	}
	if span, ok := ui.PathAt(row, x); ok {
		f.ok, f.path, f.line, f.start, f.end = true, span.Path, span.Line, span.Start, span.End
	}
	return f
}

// paneDirsLocked is where a relative path a pane printed is looked for:
// the folder the pane started in, then the folder its space is about.
// Called with s.mu held.
func (s *Session) paneDirsLocked(pane uint64) []string {
	var dirs []string
	if d := s.paneInfoLocked(pane).Dir; d != "" {
		dirs = append(dirs, d)
	}
	for _, ws := range s.snap.Workspaces {
		for _, tab := range ws.Tabs {
			for _, p := range tab.Panes {
				if p == pane && ws.Dir != "" {
					dirs = append(dirs, ws.Dir)
				}
			}
		}
	}
	return dirs
}

// resolvePath is a path as written made absolute, and whether it is a
// folder: from the root or home as it is, else against each of dirs in
// turn. It counts only if it is there.
func resolvePath(p string, dirs []string) (abs string, dir, ok bool) {
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false, false
		}
		p = filepath.Join(home, p[2:])
	}
	candidates := []string{p}
	if !filepath.IsAbs(p) {
		candidates = candidates[:0]
		for _, d := range dirs {
			candidates = append(candidates, filepath.Join(d, p))
		}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil {
			return filepath.Clean(c), info.IsDir(), true
		}
	}
	// git diff's a/ and b/: `diff --git a/x.go b/x.go`, `+++ b/x.go`.
	if rest, ok := strings.CutPrefix(p, "a/"); ok && !filepath.IsAbs(p) {
		return resolvePath(rest, dirs)
	}
	if rest, ok := strings.CutPrefix(p, "b/"); ok && !filepath.IsAbs(p) {
		return resolvePath(rest, dirs)
	}
	return "", false, false
}

// localHost is whether a file:// URI's host is this machine: none, as
// most programs write it, localhost, or this machine's name.
func localHost(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	name, err := os.Hostname()
	return err == nil && strings.EqualFold(host, name)
}

// rowText is a row of a screen a character a column, as the TUI's
// rowTextLocked reads it.
func rowText(screen *vt.Screen, y int) string {
	line := screen.Grid().Line(y)
	if line == nil {
		return ""
	}
	var b strings.Builder
	for x := 0; x < line.Len(); x++ {
		c := line.Cell(x)
		switch {
		case c.Width == 0:
			continue
		case c.R == 0:
			b.WriteByte(' ')
		default:
			b.WriteRune(c.R)
		}
	}
	return b.String()
}

// hyperlinkAt is the OSC 8 link on a cell, spanning the cells beside it
// that carry the same one.
func hyperlinkAt(screen *vt.Screen, x, y int) (start, end int, uri string, ok bool) {
	line := screen.Grid().Line(y)
	if line == nil || x < 0 || x >= line.Len() {
		return 0, 0, "", false
	}
	id := line.Cell(x).Link
	uri = screen.Hyperlink(id)
	if id == 0 || uri == "" {
		return 0, 0, "", false
	}
	start, end = x, x
	for start > 0 && line.Cell(start-1).Link == id {
		start--
	}
	for end+1 < line.Len() && line.Cell(end+1).Link == id {
		end++
	}
	return start, end, uri, true
}

// linkMenu is what can be done with a target, in the order offered.
func linkMenu(t linkTarget) ui.Menu {
	m := ui.Menu{X: -1, Y: -1}
	add := func(action, label string) { m.Items = append(m.Items, ui.MenuItem{Label: label, Action: action}) }
	switch t.Kind {
	case linkWeb:
		m.Title = t.URL
		add(linkOpenBrowser, "Open in tend's browser")
		add(linkOpenSystem, "Open in system browser")
		add(linkCopy, "Copy link")
	case linkFile:
		m.Title = t.Path
		add(linkEdit, "Open in editor")
		add(linkReveal, "Show in folder")
		add(linkCopy, "Copy path")
	case linkDir:
		m.Title = t.Path
		add(linkReveal, "Show in folder")
		add(linkCopy, "Copy path")
	}
	return m
}

// linkMouse takes the mouse events that are the link's: a move updates the
// underline, a ctrl+press on a link opens its menu, and the drag and
// release of that press go nowhere. It reports whether the event was taken.
func (s *Session) linkMouse(pane uint64, ev ui.MouseEvent) bool {
	ctrl := ev.Mods.Has(ui.ModCtrl)
	if ev.Kind != ui.MouseMove {
		s.mu.Lock()
		pv := s.panes[pane]
		cleared := pv != nil && pv.hover != nil
		if cleared {
			// Any click or wheel ends the hover: the menu opens over it,
			// or the person is doing something else.
			pv.hover = nil
		}
		if pv != nil && ev.Kind == ui.MousePress {
			// Every mouse event runs on a goroutine of its own
			// (cmd/tend-desktop's background), so a quick ctrl+click's
			// release can be handled before its press marked it: a press
			// starts afresh, or a mark left that way would eat the next
			// click's drag and release.
			pv.linkPress = false
		}
		s.mu.Unlock()
		if cleared {
			s.paneChanged(pane)
		}
	}
	switch ev.Kind {
	case ui.MouseMove:
		var h *linkHover
		if ctrl {
			if t, ok := s.linkAt(pane, ev.X, ev.Y); ok {
				h = &linkHover{Row: t.Row, Start: t.Start, End: t.End}
			}
		}
		s.mu.Lock()
		pv := s.panes[pane]
		changed := pv != nil && ((h == nil) != (pv.hover == nil) || h != nil && *h != *pv.hover)
		if changed {
			pv.hover = h
		}
		s.mu.Unlock()
		if changed {
			s.paneChanged(pane)
		}
		return false
	case ui.MousePress:
		if !ctrl || ev.Button != 0 {
			return false
		}
		t, ok := s.linkAt(pane, ev.X, ev.Y)
		if !ok {
			return false
		}
		s.mu.Lock()
		if pv := s.panes[pane]; pv != nil {
			pv.linkPress = true
		}
		s.mu.Unlock()
		s.openLinkMenu(pane, t)
		return true
	case ui.MouseDrag, ui.MouseRelease:
		s.mu.Lock()
		defer s.mu.Unlock()
		pv := s.panes[pane]
		if pv == nil || !pv.linkPress {
			return false
		}
		if ev.Kind == ui.MouseRelease {
			pv.linkPress = false
		}
		return true
	}
	return false
}

// openLinkMenu shows what can be done with a target, at the pointer.
func (s *Session) openLinkMenu(pane uint64, t linkTarget) {
	m := linkMenu(t)
	m.Pane = pane
	s.mu.Lock()
	s.link = t
	s.menu = &m
	s.mu.Unlock()
	s.stateChanged()
}

// runLinkMenu does what was picked in the link menu.
func (s *Session) runLinkMenu(action string) error {
	s.mu.Lock()
	t, open := s.link, s.browserCmd
	s.mu.Unlock()
	switch action {
	case linkOpenBrowser:
		if open == nil {
			return errors.New("the window's browser is not ready yet")
		}
		open("open", t.URL, false)
		return nil
	case linkOpenSystem:
		return explorer.OpenWithSystem(t.URL)
	case linkCopy:
		text := t.URL
		if t.Kind != linkWeb {
			text = t.Path
		}
		if s.Copied != nil {
			s.Copied(text)
		}
		return nil
	case linkEdit:
		return s.OpenFile(t.Path, t.Line)
	case linkReveal:
		if t.Kind == linkDir {
			return explorer.OpenWithSystem(t.Path)
		}
		return explorer.RevealInFileManager(t.Path)
	}
	return nil
}

// underlineHover marks the hovered span in a frame.
func underlineHover(f *Frame, h *linkHover) {
	if h == nil || h.Row < 0 || h.Row >= f.Rows {
		return
	}
	for x := max(h.Start, 0); x <= h.End && x < f.Cols; x++ {
		f.Cells[h.Row*f.Cols+x].Attrs |= AttrUnderline
	}
}
