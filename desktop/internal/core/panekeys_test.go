package core

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

// rectOf is a pane's place in the tab shown.
func rectOf(s *Session, pane uint64) PaneBox {
	for _, p := range s.State().Panes {
		if p.Pane == pane {
			return p
		}
	}
	return PaneBox{}
}

// splitTest is a session with two panes side by side, the left one in
// focus.
func splitTest(t *testing.T) (s *Session, left, right uint64) {
	t.Helper()
	s = openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	left = s.Focused()
	if err := s.Split("columns"); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.State().Panes {
		if p.Pane != left {
			right = p.Pane
		}
	}
	if right == 0 {
		t.Fatalf("no second pane: %+v", s.State().Panes)
	}
	if err := s.Focus(left); err != nil {
		t.Fatal(err)
	}
	return s, left, right
}

// TestPanesAreFocusedGrownAndSwappedByKeys: the TUI's prefix keys for panes
// as the window's — Ctrl+Shift+arrows focus the pane on that side,
// Ctrl+Shift+L goes back to the one before, Ctrl+Shift+Alt+arrows grow the
// pane in focus, and a swap trades places with the focus kept on the pane.
// If it regresses, a pane in the window can only be reached with the mouse.
func TestPanesAreFocusedGrownAndSwappedByKeys(t *testing.T) {
	s, left, right := splitTest(t)
	s.State()

	if err := s.FocusToward("right"); err != nil {
		t.Fatal(err)
	}
	if got := s.Focused(); got != right {
		t.Fatalf("right of the left pane: focus %d, want %d", got, right)
	}
	s.State()
	if err := s.FocusToward("right"); err != nil || s.Focused() != right {
		t.Errorf("at the edge: focus %d, err %v; want it kept", s.Focused(), err)
	}
	if err := s.LastPane(); err != nil {
		t.Fatal(err)
	}
	if got := s.Focused(); got != left {
		t.Fatalf("back to the last pane: focus %d, want %d", got, left)
	}

	before := rectOf(s, left).Cols
	if err := s.GrowPane("right"); err != nil {
		t.Fatal(err)
	}
	if after := rectOf(s, left).Cols; after != before+resizeStep {
		t.Errorf("grown: %d columns, want %d", after, before+resizeStep)
	}

	if err := s.SwapPane("right"); err != nil {
		t.Fatal(err)
	}
	if l, r := rectOf(s, left), rectOf(s, right); l.X <= r.X {
		t.Errorf("after a swap the left pane is at %d and the right at %d", l.X, r.X)
	}
	if got := s.Focused(); got != left {
		t.Errorf("the focus did not go with the pane: %d", got)
	}
}

// TestTypingGoesToEveryPaneOfASyncedTab: Ctrl+Shift+Y makes what is typed
// go to every pane of the tab, and again to the focused one only. If it
// regresses, the key does nothing, or a command meant for one shell runs in
// all of them after it was turned off.
func TestTypingGoesToEveryPaneOfASyncedTab(t *testing.T) {
	s, left, right := splitTest(t)
	typeIn := func(text string) {
		for _, k := range text {
			if err := s.Key(left, int(k), 0, string(k)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Each pane's screen comes here once its item says the size it draws
	// at, as the window's terminals do: a little inside the layout's, for
	// the item's margins.
	for _, p := range []uint64{left, right} {
		b := rectOf(s, p)
		if err := s.ResizePane(p, b.Cols-2, b.Rows-1); err != nil {
			t.Fatal(err)
		}
	}
	// Typed once both shells are up: a key sent to a pane whose shell has
	// not started yet is lost by the shell, not by the window.
	for _, p := range []uint64{left, right} {
		waitFor(t, "a prompt", func() bool { return strings.Contains(screenText(s, p), "$") })
	}
	s.ToggleSync()
	if !s.State().Synced {
		t.Fatal("the state does not say the tab is synced")
	}
	typeIn("echo both-$((40+2))\r")
	for _, p := range []uint64{left, right} {
		waitFor(t, "the command in both panes", func() bool { return strings.Contains(screenText(s, p), "both-42") })
	}

	s.ToggleSync()
	typeIn("echo alone-$((40+3))\r")
	waitFor(t, "the command in the focused pane", func() bool { return strings.Contains(screenText(s, left), "alone-43") })
	if strings.Contains(screenText(s, right), "alone") {
		t.Error("typing went to the other pane after it was turned off")
	}
}

// TestTheAgentWaitingLongestIsGoneTo: Ctrl+Shift+J goes to the agent that
// waits for the person, past one that is working, and Ctrl+Shift+PgDown
// walks the agents from a shell. If it regresses, an agent that stopped is
// found only by looking through the list.
func TestTheAgentWaitingLongestIsGoneTo(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	shell := s.Focused()
	ws := s.State().Workspace
	agent := func(state string) uint64 {
		script := `printf '\033]7501;state=` + state + `:app=claude-code\007'; sleep 30`
		_, pane, err := s.client.NewTab(ws, state, proto.PaneSpec{Command: []string{"/bin/sh", "-c", script}, Agent: "claude"})
		if err != nil {
			t.Fatal(err)
		}
		return pane
	}
	working := agent("working")
	blocked := agent("blocked")
	waitFor(t, "the agents' states", func() bool {
		_ = s.refresh()
		s.mu.Lock()
		defer s.mu.Unlock()
		got := map[uint64]string{}
		for _, p := range s.snap.Panes {
			got[p.ID] = p.State
		}
		return got[working] == "working" && got[blocked] == "blocked"
	})
	if err := s.JumpToPane(shell); err != nil {
		t.Fatal(err)
	}

	if err := s.NextWaiting(); err != nil {
		t.Fatal(err)
	}
	if got := s.Focused(); got != blocked {
		t.Fatalf("next waiting: focus %d, want the blocked agent %d (working is %d)", got, blocked, working)
	}
	// Nothing else waits: the key says so and stays.
	if err := s.NextWaiting(); err != nil || s.Focused() != blocked {
		t.Errorf("with nothing else waiting: focus %d, err %v", s.Focused(), err)
	}

	if err := s.JumpToPane(shell); err != nil {
		t.Fatal(err)
	}
	if err := s.AgentStep(1); err != nil {
		t.Fatal(err)
	}
	first := s.Focused()
	if first != working && first != blocked {
		t.Fatalf("from a shell the next agent is %d, not an agent", first)
	}
	if err := s.AgentStep(1); err != nil {
		t.Fatal(err)
	}
	if second := s.Focused(); second == first || (second != working && second != blocked) {
		t.Errorf("the agent after %d is %d", first, second)
	}
}

// TestFindScrollsToTheMatchAndMarksIt: Ctrl+Shift+F finds text that has
// scrolled out of view, scrolls the pane back to it and marks it, goes on
// to the next with Enter, and says when there is none. If it regresses,
// text that scrolled away can be found only by scrolling and reading.
func TestFindScrollsToTheMatchAndMarksIt(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(80, 20); err != nil {
		t.Fatal(err)
	}
	pane := s.Focused()
	b := rectOf(s, pane)
	if err := s.ResizePane(pane, b.Cols-2, b.Rows-1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a prompt", func() bool { return strings.Contains(screenText(s, pane), "$") })
	for _, k := range "for i in $(seq 1 200); do [ $i = 5 ] && echo marker-$((i*1000)); [ $i = 9 ] && echo marker-$((i*1000)); echo line $i; done\r" {
		if err := s.Key(pane, int(k), 0, string(k)); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the lines", func() bool { return strings.Contains(screenText(s, pane), "line 200") })

	s.OpenFind()
	if f := s.State().Find; f == nil || f.Pane != pane {
		t.Fatalf("the find bar is %+v", f)
	}
	if err := s.Find("marker-", false); err != nil {
		t.Fatal(err)
	}
	f := s.State().Find
	// Four: the two printed, and the two in the command line typed.
	if !f.Found || f.Total != 4 {
		t.Fatalf("found %+v, want four", f)
	}
	marked := func() string {
		s.mu.Lock()
		pv := s.panes[pane]
		sel, scrolled := pv.sel, pv.scroll != nil
		s.mu.Unlock()
		if !sel.done || !scrolled {
			return ""
		}
		row := strings.Split(screenText(s, pane), "\n")[sel.anchorY]
		r := []rune(row)
		return string(r[sel.anchorX : sel.x+1])
	}
	if got := marked(); got != "marker-" {
		t.Fatalf("the mark is on %q, want marker- in a scrolled pane", got)
	}
	// Up first: the newer of the two, then the older.
	row := func() string {
		s.mu.Lock()
		y := s.panes[pane].sel.anchorY
		s.mu.Unlock()
		return strings.Split(screenText(s, pane), "\n")[y]
	}
	if !strings.Contains(row(), "marker-9000") {
		t.Errorf("first match is on %q, want marker-9000 (the nearest going up)", row())
	}
	if err := s.Find("marker-", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(row(), "marker-5000") {
		t.Errorf("next match is on %q, want marker-5000", row())
	}

	if err := s.Find("nowhere-to-be-found", false); err != nil {
		t.Fatal(err)
	}
	if f := s.State().Find; f.Found || f.Message != "not found" {
		t.Errorf("a query with no match: %+v", f)
	}
	s.CloseFind()
	if s.State().Find != nil {
		t.Error("the bar stayed open")
	}
}

// TestThePanesHistoryOpensInTheEditorOverTheTab: Ctrl+Shift+H opens the
// pane's history in the editor, in a pane of its own zoomed over the tab
// with the keyboard on it, and closing the editor leaves the tab as it was.
// If it regresses, the key does nothing, or the editor opens squeezed beside
// the pane it reads.
func TestThePanesHistoryOpensInTheEditorOverTheTab(t *testing.T) {
	// An "editor" that shows the file and stays until it is told to go.
	t.Setenv("VISUAL", "sh -c 'cat \"$1\"; read x' editor")
	s := openTest(t)
	if err := s.SetArea(80, 20); err != nil {
		t.Fatal(err)
	}
	pane := s.Focused()
	if err := s.EditScrollback(); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	editor := s.Focused()
	if editor == pane || !st.Zoomed || len(st.Panes) != 1 || st.Panes[0].Pane != editor {
		t.Fatalf("after the key: focus %d (was %d), zoomed %v, panes %+v", editor, pane, st.Zoomed, st.Panes)
	}
	if err := s.Key(editor, '\r', 0, "\r"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the tab as it was", func() bool {
		_ = s.refresh()
		st := s.State()
		return !st.Zoomed && len(st.Panes) == 1 && st.Panes[0].Pane == pane && s.Focused() == pane
	})
}

// TestAnImageAProgramDrawsIsLaidOverItsPane: an image sent with the kitty
// graphics protocol — what chafa or an agent's chart sends — becomes a file
// the window draws over the pane, at the cell the program drew it at and over
// the cells it asked for. If it regresses, the window shows blank cells
// where the terminal tend shows the picture.
func TestAnImageAProgramDrawsIsLaidOverItsPane(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(80, 20); err != nil {
		t.Fatal(err)
	}
	pane := s.Focused()
	b := rectOf(s, pane)
	if err := s.ResizePane(pane, b.Cols-2, b.Rows-1); err != nil {
		t.Fatal(err)
	}
	var pic bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	// Two lines down, after "ab " — three cells in — over 6×2 cells.
	cmd := `printf '\n\nab \033_Gf=100,a=T,c=6,r=2;` + base64.StdEncoding.EncodeToString(pic.Bytes()) + `\033\\'` + "\r"
	waitFor(t, "a prompt", func() bool { return strings.Contains(screenText(s, pane), "$") })
	for _, k := range "clear\r" {
		_ = s.Key(pane, int(k), 0, string(k))
	}
	waitFor(t, "a clear screen", func() bool { return strings.TrimSpace(screenText(s, pane)) == "$" })
	for _, k := range cmd {
		if err := s.Key(pane, int(k), 0, string(k)); err != nil {
			t.Fatal(err)
		}
	}
	var got PaneImage
	// Not refreshed by hand: the window has to learn of the image from the
	// session as it changes, as it does when nobody is testing it.
	waitFor(t, "the image in the state", func() bool {
		for _, p := range s.State().Panes {
			if p.Pane == pane && len(p.Images) == 1 {
				got = p.Images[0]
				return true
			}
		}
		return false
	})
	if got.Cols != 6 || got.Rows != 2 || got.Col != 3 || got.W != 4 || got.H != 2 {
		t.Errorf("image %+v, want 6×2 cells at column 3, 4×2 pixels", got)
	}
	// On the row the program wrote "ab " before it on.
	want := -1
	for i, l := range strings.Split(screenText(s, pane), "\n") {
		if strings.HasPrefix(l, "ab ") && want < 0 {
			want = i
		}
	}
	if want < 0 || got.Row != want {
		t.Errorf("image on row %d, want %d, the row its text is on", got.Row, want)
	}
	path := strings.TrimPrefix(got.Src, "file://")
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, pic.Bytes()) {
		t.Errorf("the file %s: %v, same bytes %v", path, err, bytes.Equal(data, pic.Bytes()))
	}
	_ = s.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the image outlived the window: %v", err)
	}
}
