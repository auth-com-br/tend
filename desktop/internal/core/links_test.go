package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/ui"
	"github.com/auth-com-br/tend/internal/vt"
)

// linkSession is a session with one pane, 1, showing text, started in dir
// (wide, so a temporary directory's long path is not wrapped):
// enough for what a ctrl+click finds, with no server behind it.
func linkSession(t *testing.T, dir string, text string) *Session {
	t.Helper()
	screen := vt.NewScreen(200, 4, 0)
	if _, err := screen.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	return &Session{
		panes: map[uint64]*paneView{1: {screen: screen, cols: 200, rows: 4}},
		snap:  proto.SessionSnapshot{Panes: []proto.PaneInfo{{ID: 1, Dir: dir}}},
	}
}

// TestTheLinkUnderTheCellIsFoundInOrder: a ctrl+click acts on the link the
// program wrote over its text first, then a web URL in the row, then a
// file path that is there, resolved from the pane's folder with the line it
// names. If it regresses, the window's link menu opens on the wrong thing,
// or on a word that names no file.
func TestTheLinkUnderTheCellIsFoundInOrder(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// An OSC 8 link over words: Claude Code writes markdown links so.
	s := linkSession(t, dir, "see \x1b]8;;https://tend.example/docs\x1b\\the docs\x1b]8;;\x1b\\ now")
	got, ok := s.linkAt(1, 6, 0)
	if !ok || got.Kind != linkWeb || got.URL != "https://tend.example/docs" || got.Start != 4 || got.End != 11 {
		t.Errorf("OSC 8: %+v %v", got, ok)
	}

	s = linkSession(t, dir, "open https://x.org/a.go please")
	if got, ok := s.linkAt(1, 10, 0); !ok || got.Kind != linkWeb || got.URL != "https://x.org/a.go" {
		t.Errorf("a URL in the text: %+v %v", got, ok)
	}

	s = linkSession(t, dir, "edited src/main.go:7 and missing/file.go")
	got, ok = s.linkAt(1, 9, 0)
	if !ok || got.Kind != linkFile || got.Path != filepath.Join(dir, "src", "main.go") || got.Line != 7 {
		t.Errorf("a relative path: %+v %v", got, ok)
	}
	if got, ok := s.linkAt(1, 26, 0); ok {
		t.Errorf("a path to nothing was taken: %+v", got)
	}

	s = linkSession(t, dir, "in "+filepath.Join(dir, "src")+" today")
	if got, ok := s.linkAt(1, 4, 0); !ok || got.Kind != linkDir || got.Path != filepath.Join(dir, "src") {
		t.Errorf("a folder: %+v %v", got, ok)
	}

	// A window on another machine: its files are not here.
	s = linkSession(t, dir, "edited src/main.go https://x.org")
	s.place.Host = "elsewhere"
	if got, ok := s.linkAt(1, 9, 0); ok {
		t.Errorf("a remote session's path was taken: %+v", got)
	}
	if _, ok := s.linkAt(1, 22, 0); !ok {
		t.Error("a remote session's URL was not")
	}
}

// TestALinksMenuOffersWhatItsKindCanDo: a web link opens in either browser
// or is copied; a file opens in the editor, is shown in its folder or has
// its path copied; a folder is shown or copied. If it regresses, the menu
// offers to edit a URL, or leaves out the browser the person asked for.
func TestALinksMenuOffersWhatItsKindCanDo(t *testing.T) {
	labels := func(m ui.Menu) []string {
		var out []string
		for _, it := range m.Items {
			out = append(out, it.Label)
		}
		return out
	}
	for _, tc := range []struct {
		kind linkKind
		want []string
	}{
		{linkWeb, []string{"Open in tend's browser", "Open in system browser", "Copy link"}},
		{linkFile, []string{"Open in editor", "Show in folder", "Copy path"}},
		{linkDir, []string{"Show in folder", "Copy path"}},
	} {
		got := labels(linkMenu(linkTarget{Kind: tc.kind}))
		if len(got) != len(tc.want) {
			t.Errorf("kind %d: %q, want %q", tc.kind, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("kind %d: %q, want %q", tc.kind, got, tc.want)
				break
			}
		}
	}
}

// TestCtrlOverALinkUnderlinesItAndCtrlClickOpensItsMenu: with ctrl held the
// link under the pointer is underlined in the frame and nothing else is; a
// move without ctrl, or new output, takes the underline away; a ctrl+press
// on it opens its menu and is not the program's, nor are its drag and
// release; a ctrl+press on nothing is left alone. If it regresses, a
// ctrl+click in Claude Code goes to Claude Code and nothing opens, a stale
// underline sits on other text, or a ctrl+click in vim on a blank is eaten.
func TestCtrlOverALinkUnderlinesItAndCtrlClickOpensItsMenu(t *testing.T) {
	s := linkSession(t, t.TempDir(), "go to https://x.org now")
	ctrl := ui.MouseMod(ui.ModCtrl)
	underlined := func() string {
		f, _ := s.Frame(1, nil)
		out := ""
		for x := 0; x < 24; x++ {
			if f.Cells[x].Attrs&AttrUnderline != 0 {
				out += "_"
			} else {
				out += "."
			}
		}
		return out
	}

	s.linkMouse(1, ui.MouseEvent{Kind: ui.MouseMove, X: 8, Y: 0, Mods: ctrl})
	if got, want := underlined(), "......_____________....."; got != want {
		t.Errorf("with ctrl: %s, want %s", got, want)
	}
	s.linkMouse(1, ui.MouseEvent{Kind: ui.MouseMove, X: 9, Y: 0})
	if got, want := underlined(), "........................"; got != want {
		t.Errorf("without ctrl: %s, want %s", got, want)
	}

	// New output may move the text: the underline goes with it.
	s.linkMouse(1, ui.MouseEvent{Kind: ui.MouseMove, X: 8, Y: 0, Mods: ctrl})
	s.PaneOutput(1, []byte("\r\n"))
	if got, want := underlined(), "........................"; got != want {
		t.Errorf("after output: %s, want %s", got, want)
	}

	if s.linkMouse(1, ui.MouseEvent{Kind: ui.MousePress, X: 1, Y: 0, Mods: ctrl}) {
		t.Error("a ctrl+press on no link was taken")
	}
	if s.menu != nil {
		t.Errorf("a menu opened on no link: %+v", s.menu)
	}
	if !s.linkMouse(1, ui.MouseEvent{Kind: ui.MousePress, X: 10, Y: 0, Mods: ctrl}) {
		t.Fatal("a ctrl+press on a link was not taken")
	}
	if s.menu == nil || s.menu.Title != "https://x.org" || s.link.URL != "https://x.org" {
		t.Fatalf("menu %+v, link %+v", s.menu, s.link)
	}
	if !s.linkMouse(1, ui.MouseEvent{Kind: ui.MouseDrag, X: 11, Y: 0, Mods: ctrl}) ||
		!s.linkMouse(1, ui.MouseEvent{Kind: ui.MouseRelease, X: 11, Y: 0, Mods: ctrl}) {
		t.Error("the link's drag or release went on to the program")
	}
	if s.linkMouse(1, ui.MouseEvent{Kind: ui.MouseRelease, X: 11, Y: 0}) {
		t.Error("a later release was taken too")
	}
}

// TestALinkMenuItemDoesWhatItSays: tend's browser is asked to open the URL,
// and a copy puts the URL or path on the clipboard. If it regresses, the
// item closes the menu and does nothing.
func TestALinkMenuItemDoesWhatItSays(t *testing.T) {
	s := linkSession(t, t.TempDir(), "")
	var opened, copied string
	s.browserCmd = func(action, url string, on bool) { opened = action + " " + url }
	s.Copied = func(text string) { copied = text }

	s.link = linkTarget{Kind: linkWeb, URL: "https://x.org"}
	if err := s.runLinkMenu(linkOpenBrowser); err != nil || opened != "open https://x.org" {
		t.Errorf("tend's browser: %q, %v", opened, err)
	}
	if err := s.runLinkMenu(linkCopy); err != nil || copied != "https://x.org" {
		t.Errorf("copy link: %q, %v", copied, err)
	}
	s.link = linkTarget{Kind: linkFile, Path: "/a/b.go", Line: 3}
	if err := s.runLinkMenu(linkCopy); err != nil || copied != "/a/b.go" {
		t.Errorf("copy path: %q, %v", copied, err)
	}
	s.browserCmd = nil
	s.link = linkTarget{Kind: linkWeb, URL: "https://x.org"}
	if err := s.runLinkMenu(linkOpenBrowser); err == nil {
		t.Error("with no browser attached, opening in it said nothing")
	}
}

// TestCtrlClickOnALinkIsTendsAndOtherClicksAreNot: in a pane whose program
// holds the mouse — as Claude Code does — a ctrl+click on a link opens its
// menu and the program is sent nothing of it, while a plain click still
// reaches the program. Against a real server and shell, through Mouse: if
// the link's turn is moved below the program's, the menu never opens in an
// agent's pane, and this sees the program get the click.
func TestCtrlClickOnALinkIsTendsAndOtherClicksAreNot(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 30); err != nil {
		t.Fatal(err)
	}
	pane := s.State().Panes[0].Pane
	if err := s.ResizePane(pane, 98, 28); err != nil {
		t.Fatal(err)
	}
	// SGR mouse reports, and cat -v to show any that arrive.
	for _, k := range `printf '\033[?1000h\033[?1006h'; echo; echo https://x.org; cat -v` + "\r" {
		if err := s.Key(pane, int(k), 0, string(k)); err != nil {
			t.Fatal(err)
		}
	}
	row := -1
	waitFor(t, "the URL and the mouse taken", func() bool {
		for y, line := range strings.Split(screenText(s, pane), "\n") {
			if strings.HasPrefix(line, "https://x.org") {
				row = y
			}
		}
		s.mu.Lock()
		held := s.paneInfoLocked(pane).Mouse
		s.mu.Unlock()
		return row >= 0 && held
	})

	ctrl := ui.MouseMod(ui.ModCtrl)
	for _, ev := range []ui.MouseEvent{
		{Kind: ui.MousePress, X: 3, Y: row, Mods: ctrl},
		{Kind: ui.MouseRelease, X: 3, Y: row, Mods: ctrl},
	} {
		if err := s.Mouse(pane, ev); err != nil {
			t.Fatal(err)
		}
	}
	s.mu.Lock()
	menu := s.menu
	s.mu.Unlock()
	if menu == nil || menu.Title != "https://x.org" {
		t.Fatalf("a ctrl+click on the link opened %+v", menu)
	}

	// The control: a plain click on blank is the program's.
	for _, ev := range []ui.MouseEvent{
		{Kind: ui.MousePress, X: 40, Y: row + 2},
		{Kind: ui.MouseRelease, X: 40, Y: row + 2},
	} {
		if err := s.Mouse(pane, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Key(pane, '\r', 0, "\r"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the plain click at the program", func() bool {
		return strings.Contains(screenText(s, pane), "[<0;41;")
	})
	if text := screenText(s, pane); strings.Contains(text, "[<16;") {
		t.Errorf("the program was sent the ctrl+click:\n%s", text)
	}
}
