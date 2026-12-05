package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/ui"
)

// These tests drive Session against a real tend server, built from this
// checkout, in a runtime and state directory of their own: what the window
// does is what the server is asked, and only the real server says whether
// it was asked right.

var tendBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tend-desktop-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	tendBin = filepath.Join(dir, "tend")
	// Built in the repository's root, by its own go.mod: the desktop's
	// module needs only the packages it imports, not all of tend's.
	build := exec.Command("go", "build", "-o", tendBin, "./cmd/tend")
	build.Dir = filepath.Join("..", "..", "..")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building tend: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

var sessionCount atomic.Int32

// openBare opens a session of its own on a server of its own, stopped when
// the test ends, with nothing in it: what the welcome screen is shown over.
func openBare(t *testing.T) *Session {
	t.Helper()
	// A short directory: a unix socket's path is limited to about a
	// hundred bytes, and t.TempDir's are long.
	run, err := os.MkdirTemp("/tmp", "tdt")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	// The prompt the tests wait for: /bin/sh's own is "# " for root, which
	// a CI container runs as.
	t.Setenv("PS1", "$ ")
	// Commits made by the tests, by a person nobody configured on CI.
	for k, v := range map[string]string{
		"GIT_AUTHOR_NAME": "tend test", "GIT_AUTHOR_EMAIL": "test@tend.invalid",
		"GIT_COMMITTER_NAME": "tend test", "GIT_COMMITTER_EMAIL": "test@tend.invalid",
	} {
		t.Setenv(k, v)
	}
	t.Setenv(skipOnboardingEnv, "1")
	name := fmt.Sprintf("t%d", sessionCount.Add(1))
	s, err := Open(name, tendBin, config.Defaults())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		// The servers serving the session now: after a handoff
		// (TestTheWindowFollowsAHandoffToANewServer) the server is not
		// the one serverExited is for, which has already gone, and the
		// state directory's removal raced the new one's last writes.
		pids := serverPIDs(run)
		_ = s.Close()
		_ = exec.Command(tendBin, "kill", "-s", name, "-server").Run()
		// The server writes the session's history as it stops, after it
		// has answered the shutdown: its state directory is removed only
		// once it has gone, or the removal races the write.
		if s.serverExited != nil {
			select {
			case <-s.serverExited:
			case <-time.After(10 * time.Second):
				t.Error("the server did not stop")
			}
		}
		deadline := time.Now().Add(10 * time.Second)
		for _, pid := range pids {
			for !processGone(pid) {
				if time.Now().After(deadline) {
					t.Errorf("the server (pid %d) did not stop", pid)
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
		_ = os.RemoveAll(run)
	})
	return s
}

// openTest is openBare's session with a space and a shell in it, as the
// welcome screen's "new space" makes: a window no longer makes one on its
// own (session.go's Open), and most tests start from one.
func openTest(t *testing.T) *Session {
	t.Helper()
	s := openBare(t)
	if err := s.ensurePane(); err != nil {
		t.Fatalf("a first space: %v", err)
	}
	return s
}

// waitFor polls until cond holds, or fails the test.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// screenText is what a pane's terminal here shows, live.
func screenText(s *Session, pane uint64) string {
	f, ok := s.Frame(pane, nil)
	if !ok {
		return ""
	}
	var b strings.Builder
	for i, c := range f.Cells {
		if i > 0 && i%f.Cols == 0 {
			b.WriteByte('\n')
		}
		if c.Width != 0 {
			b.WriteRune(rune(c.Ch))
		}
	}
	return b.String()
}

// TestTheWindowShowsASessionsPaneAtItsSize: a new session has a shell, laid
// out over the window's area, and what the shell prints reaches the pane's
// terminal here. If it regresses, the window opens empty, as its first
// version did on Wayland.
func TestTheWindowShowsASessionsPaneAtItsSize(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if len(st.Panes) != 1 || st.Panes[0].Cols != 100 || st.Panes[0].Rows != 40 {
		t.Fatalf("panes %+v, want one of 100x40", st.Panes)
	}
	pane := st.Panes[0].Pane
	if err := s.ResizePane(pane, 98, 38); err != nil {
		t.Fatal(err)
	}
	for _, k := range "echo hello-desktop\r" {
		if err := s.Key(pane, int(k), 0, string(k)); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the shell's output", func() bool {
		return strings.Count(screenText(s, pane), "hello-desktop") >= 2
	})
	if len(st.Spaces) != 1 || len(st.Tabs) != 1 {
		t.Errorf("sidebar %d spaces, %d tabs; want one each", len(st.Spaces), len(st.Tabs))
	}
}

// TestSplitsAndDividersAreTheServers: a split adds a pane beside the one in
// focus and gives it the focus; dragging the divider moves it by whole
// cells. If it regresses, the window's splits and the TUI's disagree.
func TestSplitsAndDividersAreTheServers(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	first := s.Focused()
	if err := s.Split("columns"); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if len(st.Panes) != 2 {
		t.Fatalf("%d panes after a split, want 2", len(st.Panes))
	}
	if s.Focused() == first {
		t.Error("the new pane did not get the focus")
	}
	var before int
	for _, p := range st.Panes {
		if p.Pane == first {
			before = p.Cols
		}
	}
	if err := s.AdjustSplit(first, "right", 7); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.State().Panes {
		if p.Pane == first && p.Cols != before+7 {
			t.Errorf("the divider moved the pane from %d to %d columns, want %d", before, p.Cols, before+7)
		}
	}
}

// TestATabOpensAndIsShown: + opens a tab in the space shown and goes to it.
func TestATabOpensAndIsShown(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(80, 24); err != nil {
		t.Fatal(err)
	}
	if err := s.NewTab(); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if len(st.Tabs) != 2 || !st.Tabs[1].Active {
		t.Fatalf("tabs %+v, want two with the new one shown", st.Tabs)
	}
	if len(st.Panes) != 1 {
		t.Errorf("the new tab shows %d panes, want its one", len(st.Panes))
	}
}

// TestExitClosesThePane: a shell that exits takes its pane, as herdr's do,
// and the window shows what is left.
func TestExitClosesThePane(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	if err := s.Split("rows"); err != nil {
		t.Fatal(err)
	}
	gone := s.Focused()
	for _, k := range "exit\r" {
		_ = s.Key(gone, int(k), 0, string(k))
	}
	waitFor(t, "the pane to close", func() bool {
		for _, p := range s.State().Panes {
			if p.Pane == gone {
				return false
			}
		}
		return len(s.State().Panes) == 1
	})
}

// TestTheWheelScrollsAShellsHistory: in a pane whose program did not ask
// for the mouse, the wheel looks back through tend's history, and typing
// returns to the present.
func TestTheWheelScrollsAShellsHistory(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(80, 24); err != nil {
		t.Fatal(err)
	}
	pane := s.Focused()
	if err := s.ResizePane(pane, 80, 24); err != nil {
		t.Fatal(err)
	}
	for _, k := range "seq 1 200\r" {
		_ = s.Key(pane, int(k), 0, string(k))
	}
	waitFor(t, "the output", func() bool { return strings.Contains(screenText(s, pane), "200") })
	waitFor(t, "the history to be scrollable", func() bool {
		_ = s.Mouse(pane, ui.MouseEvent{Kind: ui.MouseWheelUp})
		for _, p := range s.State().Panes {
			if p.Pane == pane && p.Scroll > 0 {
				return true
			}
		}
		return false
	})
	_ = s.Key(pane, 'x', 0, "x")
	for _, p := range s.State().Panes {
		if p.Pane == pane && p.Scroll != 0 {
			t.Errorf("typing left the pane %d lines back", p.Scroll)
		}
	}
}

// TestTheMenusDoWhatTheTUIsDo: the space menu renames through a prompt,
// a group made for a space holds it, the tab menu closes a tab, and the pane
// menu splits and zooms. If it regresses, a right click in the window offers
// what the TUI offers and does something else.
func TestTheMenusDoWhatTheTUIsDo(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	ws := s.State().Workspace
	pick := func(label string) {
		t.Helper()
		st := s.State()
		if st.Menu == nil {
			t.Fatalf("no menu open to pick %q from", label)
		}
		for i, it := range st.Menu.Items {
			if it == label {
				if err := s.PickMenu(i); err != nil {
					t.Fatalf("%s: %v", label, err)
				}
				return
			}
		}
		t.Fatalf("menu %q has no %q: %v", st.Menu.Title, label, st.Menu.Items)
	}

	s.OpenMenu("space", 0, 0, ws, "", 10, 10)
	pick("rename")
	if st := s.State(); st.Prompt == nil || st.Prompt.Kind != promptRenameSpace {
		t.Fatalf("rename asked for %+v", st.Prompt)
	}
	if err := s.SubmitPrompt("api"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the space renamed", func() bool {
		_ = s.refresh()
		sp := s.State().Spaces
		return len(sp) > 0 && sp[0].Label == "api"
	})

	s.OpenMenu("space", 0, 0, ws, "", 10, 10)
	pick("new group...")
	if err := s.SubmitPrompt("acme"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the space in its group", func() bool {
		_ = s.refresh()
		sp := s.State().Spaces
		return len(sp) == 2 && sp[0].Kind == "group" && sp[0].Label == "acme"
	})

	pane := s.Focused()
	s.OpenMenu("pane", pane, 0, 0, "", 10, 10)
	pick("split right")
	waitFor(t, "two panes", func() bool { return len(s.State().Panes) == 2 })
	s.OpenMenu("pane", pane, 0, 0, "", 10, 10)
	pick("zoom")
	if st := s.State(); !st.Zoomed || len(st.Panes) != 1 || st.Panes[0].Cols != 100 {
		t.Errorf("zoom shows %+v", st.Panes)
	}

	if err := s.NewTab(); err != nil {
		t.Fatal(err)
	}
	tab := s.State().Tabs[1].ID
	s.OpenMenu("tab", 0, tab, 0, "", 10, 10)
	pick("close tab")
	waitFor(t, "the tab closed", func() bool {
		_ = s.refresh()
		return len(s.State().Tabs) == 1
	})
}

// TestAnAgentThatNeedsYouIsAnnounced: an agent in a pane says it is working,
// then that it waits on a question (OSC 7501, as Claude Code says it); with
// the window behind another, the window shows a card and raises the system's
// notification, and a click on it goes to the agent. If it regresses, the
// agent that needs you is not the one on screen and nothing says so — the
// reason tend exists.
func TestAnAgentThatNeedsYouIsAnnounced(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	type raised struct{ title, body string }
	got := make(chan raised, 4)
	var click func()
	s.mu.Lock()
	s.notifyHook = func(title, body string, clicked func()) error {
		click = clicked
		got <- raised{title, body}
		return nil
	}
	s.mu.Unlock()
	if err := s.SetWindowFocused(false); err != nil {
		t.Fatal(err)
	}
	script := `printf '\033]7501;state=working:app=claude-code\007'; sleep 1; ` +
		`printf '\033]7501;state=blocked:app=claude-code:kind=question\007'; sleep 30`
	ws := s.State().Workspace
	_, pane, err := s.client.NewTab(ws, "agent", proto.PaneSpec{Command: []string{"/bin/sh", "-c", script}, Agent: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-got:
		if !strings.Contains(r.title, "claude needs attention") {
			t.Errorf("the notification says %q", r.title)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("no notification for an agent that needs an answer")
	}
	if toasts := s.State().Toasts; len(toasts) == 0 || toasts[0].Pane != pane {
		t.Errorf("the window's cards: %+v", toasts)
	}
	click()
	waitFor(t, "the click to go to the agent", func() bool { return s.Focused() == pane })
}

// TestASettingChangedInTheWindowIsWrittenAndWorn: stepping the window's
// theme in the settings screen writes it to the settings file ([desktop]
// theme), as the TUI's screen writes its settings, and the window wears it
// at once. If it regresses, the window's screen
// changes something only it can see, or nothing at all.
func TestASettingChangedInTheWindowIsWrittenAndWorn(t *testing.T) {
	s := openTest(t)
	s.OpenPanel("settings")
	st := s.State()
	if st.Settings == nil || len(st.Settings.Rows) == 0 || st.Settings.Rows[0].Label != "window theme" {
		t.Fatalf("the screen is %+v", st.Settings)
	}
	before := st.Theme.Base
	if _, err := s.ChangeSetting(0, 2); err != nil {
		t.Fatal(err)
	}
	path, _ := config.Path()
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "[desktop]") {
		t.Fatalf("the settings file is %q (%v)", raw, err)
	}
	after := s.State()
	if after.Theme.Base == before {
		t.Errorf("the window still wears %s", before)
	}
	if after.Settings.Rows[0].Current != 2 {
		t.Errorf("the screen shows choice %d, want 2", after.Settings.Rows[0].Current)
	}
}

// TestTheWelcomeIsShownOnceForBothClients: with no settings file the window
// opens on herdr's welcome; going on writes onboarding = false — the TUI's
// switch too — and opens the settings. If it regresses, the welcome comes
// back every time, or never.
func TestTheWelcomeIsShownOnceForBothClients(t *testing.T) {
	s := openTest(t)
	os.Unsetenv(skipOnboardingEnv)
	s.startOnboarding()
	if p := s.State().Panel; p != "welcome" {
		t.Fatalf("a first window opens on %q, want the welcome", p)
	}
	if err := s.FinishOnboarding(); err != nil {
		t.Fatal(err)
	}
	if p := s.State().Panel; p != "settings" {
		t.Errorf("going on opened %q, want the settings", p)
	}
	cfg, err := config.Load()
	if err != nil || cfg.ShowOnboarding() {
		t.Errorf("the welcome would show again (%v)", err)
	}
}

// TestATaskIsPlannedFromTheDock: the tasks tab lists what the server keeps;
// a task made in its form, with a time typed as a person types it and an
// agent, is the server's (so it starts with the window closed), and is
// marked done and deleted from the same list. If it regresses, the window's
// plan and the session's disagree.
func TestATaskIsPlannedFromTheDock(t *testing.T) {
	s := openTest(t)
	s.ToggleDock("tasks")
	waitFor(t, "the tasks tab", func() bool { st := s.State(); return st.Dock != nil && !st.Dock.Loading })
	if err := s.CreateTask(NewTask{Title: "review the PR", At: "+2h", Agent: "claude", Prompt: "review it", Here: true}); err != nil {
		t.Fatal(err)
	}
	var task TaskRow
	waitFor(t, "the task listed", func() bool {
		d := s.State().Dock
		if d == nil || len(d.Tasks) != 1 {
			return false
		}
		task = d.Tasks[0]
		return true
	})
	if task.Title != "review the PR" || task.StartAt == "" || task.Agent != "claude" || task.Workspace == "" {
		t.Errorf("the task is %+v", task)
	}
	if err := s.SetTaskStatus(task.ID, "done"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the task done", func() bool { d := s.State().Dock; return len(d.Tasks) == 1 && d.Tasks[0].Status == "done" })
	if err := s.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the task gone", func() bool { return len(s.State().Dock.Tasks) == 0 })
	if err := s.CreateTask(NewTask{Title: "x", At: "someday"}); err == nil {
		t.Error("a time nobody can read was taken")
	}
}

// TestTheFilesTabIsTheFilesPanel: the dock's files tab shows the folder the
// pane in focus works in, through explorer.Panel — the tree with git's
// letters, a change's diff side by side, stage and commit — and opens a
// file highlighted. If it regresses, the window's files and the TUI's
// panel disagree about the same repository.
func TestTheFilesTabIsTheFilesPanel(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "first")
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\n// hello\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ws := s.State().Workspace
	tab, _, err := s.client.NewTab(ws, "repo", proto.PaneSpec{Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ShowTab(tab); err != nil {
		t.Fatal(err)
	}
	s.ToggleDock("files")
	waitFor(t, "the tree", func() bool {
		d := s.State().Dock
		if d == nil || d.Files == nil {
			return false
		}
		for _, e := range d.Files.Entries {
			if e.Name == "main.go" && e.Status == "M" {
				return true
			}
		}
		return false
	})
	if err := s.Files(FilesAction{Do: "view", View: "changes"}); err != nil {
		t.Fatal(err)
	}
	ch := s.State().Dock.Files.Changes
	if len(ch) != 1 || len(ch[0].Unstaged) != 1 || ch[0].Unstaged[0].Path != "main.go" {
		t.Fatalf("changes %+v", ch)
	}
	if err := s.Files(FilesAction{Do: "diff", Repo: ch[0].Repo, Path: "main.go"}); err != nil {
		t.Fatal(err)
	}
	doc := s.State().Doc
	if doc == nil || doc.Kind != "diff" || len(doc.Hunks) != 1 {
		t.Fatalf("the diff is %+v", doc)
	}
	added := false
	for _, r := range doc.Hunks[0].Rows {
		added = added || (r.New == "// hello" && r.NewK == 1 && r.Old == "")
	}
	if !added {
		t.Errorf("the added line is not on the new side alone: %+v", doc.Hunks[0].Rows)
	}
	if err := s.Files(FilesAction{Do: "stage", Repo: ch[0].Repo, Path: "main.go"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Files(FilesAction{Do: "commit", Repo: ch[0].Repo, Message: "say hello"}); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command("git", "-C", repo, "log", "--format=%s", "-1").Output()
	if strings.TrimSpace(string(out)) != "say hello" {
		t.Errorf("the last commit is %q", out)
	}
	if err := s.OpenFile(filepath.Join(repo, "main.go"), 3); err != nil {
		t.Fatal(err)
	}
	// Opened to edit, at the line asked for: its text is the editor's,
	// read through DocText, and coloured there (editor_test.go).
	doc = s.State().Doc
	if doc.View != "text" || !doc.Editable || doc.Line != 3 {
		t.Errorf("main.go opened as %s, editable %v, at line %d", doc.View, doc.Editable, doc.Line)
	}

	// History lists the commit just made, and shows it as a diff.
	if err := s.Files(FilesAction{Do: "history", Kind: "commits"}); err != nil {
		t.Fatal(err)
	}
	h := s.State().Dock.Files.History
	if len(h) != 2 || h[0].Subject != "say hello" {
		t.Fatalf("history %+v", h)
	}
	if err := s.Files(FilesAction{Do: "show", Ref: h[0].Ref}); err != nil {
		t.Fatal(err)
	}
	if d := s.State().Doc; d.Kind != "diff" || len(d.Hunks) == 0 {
		t.Errorf("the commit shows as %+v", d)
	}
	// The branch picker lists the branches, and switches.
	git("branch", "other")
	if err := s.Files(FilesAction{Do: "branches", Repo: ch[0].Repo}); err != nil {
		t.Fatal(err)
	}
	if b := s.State().Dock.Files.Branches; len(b) != 2 {
		t.Fatalf("branches %+v", b)
	}
	if err := s.Files(FilesAction{Do: "switch", Repo: ch[0].Repo, Name: "other"}); err != nil {
		t.Fatal(err)
	}
	cur, _ := exec.Command("git", "-C", repo, "branch", "--show-current").Output()
	if strings.TrimSpace(string(cur)) != "other" {
		t.Errorf("on branch %q after switching", cur)
	}
}

// TestATabInAWindowOfItsOwn: a window pinned to a tab shows that tab alone
// and stays on it, and the window it came from moves to another tab, so the
// two do not each size the same panes. If it regresses, a tab dragged out of
// the window is shown twice, its panes resized back and forth.
func TestATabInAWindowOfItsOwn(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 40); err != nil {
		t.Fatal(err)
	}
	first := s.State().Tabs[0].ID
	if err := s.NewTab(); err != nil {
		t.Fatal(err)
	}
	second := s.State().Tabs[1].ID

	other, err := Open(s.Name(), tendBin, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := other.Pin(second); err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveTab(second); err != nil {
		t.Fatal(err)
	}
	st := other.State()
	if !st.Pinned || len(st.Tabs) != 1 || st.Tabs[0].ID != second {
		t.Errorf("the pinned window shows %+v", st.Tabs)
	}
	if err := other.ShowTab(first); err != nil {
		t.Fatal(err)
	}
	if got := other.State().Tabs[0].ID; got != second {
		t.Errorf("the pinned window went to tab %d", got)
	}
	if got := s.State(); !got.Tabs[0].Active || got.Tabs[0].ID != first {
		t.Errorf("the first window stayed on the tab it gave away: %+v", got.Tabs)
	}
}

// TestTheWindowIsABrowserTheSessionDrives: the window attaches as a browser
// (#74); a page an agent or script opens through the session (browser.open)
// comes to it, and an element picked on a page goes to the context buffer
// as the extension's do. If it regresses, an agent asking to open a page
// finds "no browser" with the window open, or a pick goes nowhere.
func TestTheWindowIsABrowserTheSessionDrives(t *testing.T) {
	s := openTest(t)
	got := make(chan string, 4)
	s.AttachBrowser(func(action, url string, on bool) { got <- action + " " + url })
	waitFor(t, "the window attached", func() bool {
		res, err := s.apiCall("browser.status", nil)
		if err != nil {
			return false
		}
		b, _ := json.Marshal(res)
		return strings.Contains(string(b), browserName)
	})
	if _, err := s.apiCall("browser.open", map[string]any{"url": "https://example.com/"}); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-got:
		if c != "open https://example.com/" {
			t.Errorf("the window was told %q", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the window was not told to open the page")
	}
	if err := s.SendPicked(Picked{URL: "https://example.com/", Title: "Example", Selector: "h1", Tag: "h1", Text: "Example Domain"}); err != nil {
		t.Fatal(err)
	}
	res, err := s.apiCall("context.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(res); !strings.Contains(string(b), `"selector":"h1"`) {
		t.Errorf("the context buffer holds %s", b)
	}
}

// TestWhatAScriptSaysIsShown: tend notify — a script, a hook, a task's
// reminder — is shown on the window as a card, and raised by the system
// with the window behind others, as the TUI shows it. If it regresses, the
// window says nothing of what the TUI says.
func TestWhatAScriptSaysIsShown(t *testing.T) {
	s := openTest(t)
	raised := make(chan string, 2)
	s.mu.Lock()
	s.notifyHook = func(title, body string, clicked func()) error { raised <- title; return nil }
	s.mu.Unlock()
	if err := s.SetWindowFocused(false); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(tendBin, "notify", "-s", s.Name(), "deploy finished").CombinedOutput()
	if err != nil {
		t.Fatalf("tend notify: %v\n%s", err, out)
	}
	waitFor(t, "the card", func() bool {
		for _, c := range s.State().Toasts {
			if strings.Contains(c.Title+" "+c.Body, "deploy finished") {
				return true
			}
		}
		return false
	})
	select {
	case <-raised:
	case <-time.After(5 * time.Second):
		t.Error("the system's notification was not raised")
	}
}

// TestTheAgentsAreListedActiveFirstWhenAsked: the sidebar's switch sets
// the agents' order — Active is herdr's priority order, written to the
// settings file as ui.agent_panel_sort so the TUI and the next window list
// them so too; All and By tab are the session's order, flat or under their
// tabs. If it regresses, the owner cannot see at a glance which agents are
// in use, or the choice is forgotten on the next start.
func TestTheAgentsAreListedActiveFirstWhenAsked(t *testing.T) {
	s := openTest(t)
	if got := s.State().AgentOrder; got != "all" {
		t.Fatalf("the default order is %q", got)
	}
	if err := s.SetAgentOrder("active"); err != nil {
		t.Fatal(err)
	}
	if got := s.State().AgentOrder; got != "active" {
		t.Errorf("after Active: %q", got)
	}
	cfg, err := config.Load()
	if err != nil || cfg.UI.AgentPanelSort != "priority" {
		t.Errorf("the settings file says %q (%v)", cfg.UI.AgentPanelSort, err)
	}
	if err := s.SetAgentOrder("tab"); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.AgentOrder != "tab" || !st.Grouped {
		t.Errorf("after By tab: %q, grouped %v", st.AgentOrder, st.Grouped)
	}
	if cfg, _ := config.Load(); cfg.UI.AgentPanelSort != "spaces" {
		t.Errorf("the settings file still says %q", cfg.UI.AgentPanelSort)
	}
}

// TestAnAgentsRequestReachesTheWindowAndItsAnswerTheAgent: browser.do goes
// to the window as one "do" command carrying the id, op and params; the
// answer QML sends (Bridge.call "browser.reply", with the id as a string)
// is the agent's result, and a screenshot saved to a file goes back as
// base64 and the file is removed. If it regresses, an agent's tool call
// waits for an answer the window gave and nobody took.
func TestAnAgentsRequestReachesTheWindowAndItsAnswerTheAgent(t *testing.T) {
	s := openTest(t)
	reqs := make(chan string, 4)
	s.AttachBrowser(func(action, url string, on bool) {
		if action == "do" {
			reqs <- url
		}
	})
	waitFor(t, "the window attached", func() bool {
		res, err := s.apiCall("browser.status", nil)
		b, _ := json.Marshal(res)
		return err == nil && strings.Contains(string(b), browserName)
	})
	// The window: answers a snapshot with text, a screenshot with a file.
	go func() {
		for req := range reqs {
			var r struct {
				ID     string         `json:"id"`
				Op     string         `json:"op"`
				Params map[string]any `json:"params"`
			}
			_ = json.Unmarshal([]byte(req), &r)
			var raw []byte
			switch r.Op {
			case "snapshot":
				raw, _ = json.Marshal(map[string]any{"id": r.ID, "result": map[string]any{"text": "[@e1] button \"" + r.Params["tab_id"].(string) + "\""}})
			case "screenshot":
				path, _ := ShotPath()
				_ = os.WriteFile(path, []byte("png bytes"), 0o600)
				raw, _ = json.Marshal(map[string]any{"id": r.ID, "file": path, "url": "https://example.com/", "width": 10, "height": 5})
			default:
				continue
			}
			if _, ok, err := s.BrowserCall("browser.reply", raw); !ok || err != nil {
				t.Errorf("the reply was refused: %v", err)
			}
		}
	}()
	res, err := s.apiCall("browser.do", map[string]any{"op": "snapshot", "params": map[string]any{"tab_id": "Sign in"}, "timeout_ms": 5000})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(res); !strings.Contains(string(b), `[@e1] button \"Sign in\"`) {
		t.Errorf("the agent got %s", b)
	}
	res, err = s.apiCall("browser.do", map[string]any{"op": "screenshot", "timeout_ms": 5000})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := res["result"].(map[string]any)
	if data, _ := base64.StdEncoding.DecodeString(fmt.Sprint(m["data"])); string(data) != "png bytes" || m["mime"] != "image/png" {
		t.Errorf("the screenshot came as %v", m)
	}
}

// TestWhatIsPickedInTheWindowGoesToTheContextBuffer: the extension's
// picking, in the window's tabs, sends its items as the extension does —
// several at once, with the message over them, without the page's own id
// and sent marks. If it regresses, "send all" in the window's panel goes
// nowhere.
func TestWhatIsPickedInTheWindowGoesToTheContextBuffer(t *testing.T) {
	s := openTest(t)
	raw := []byte(`{"items":[{"id":1,"sent":false,"kind":"element","url":"https://example.com/","selector":"h1","tag":"h1","text":"Example Domain","note":"this title"}],"message":"make it bigger"}`)
	said, ok, err := s.BrowserCall("browser.context", raw)
	if !ok || err != nil || !strings.Contains(said, "1 picked") {
		t.Fatalf("%q %v %v", said, ok, err)
	}
	res, err := s.apiCall("context.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	for _, want := range []string{`"selector":"h1"`, "make it bigger", "this title"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the context buffer has no %s: %s", want, b)
		}
	}
	if _, _, err := s.BrowserCall("browser.context", []byte(`{"items":[],"message":" "}`)); err == nil {
		t.Error("an empty send was taken")
	}
}

// TestWhatIsSentFromTheWindowsBrowserIsShown: "Send all to tend" in the
// window's own browser opens its context screen, where what arrived is
// looked over and sent on. If it regresses, the send works and nothing says
// so: the owner sent one element three times, thinking it had not gone
// (2026-12-03). An empty send, refused, opens nothing.
func TestWhatIsSentFromTheWindowsBrowserIsShown(t *testing.T) {
	s := openTest(t)
	if _, _, err := s.BrowserCall("browser.context", []byte(`{"items":[],"message":" "}`)); err == nil {
		t.Fatal("an empty send was taken")
	}
	if s.panel == "context" {
		t.Fatal("a refused send opened the context screen")
	}
	// One element sent on its own (Send to tend) is shown too: when only
	// Send all opened the screen, the owner took one that went for one
	// that did not (2026-12-03).
	one := []byte(`{"items":[{"id":1,"kind":"element","url":"https://example.com/","selector":"h1","tag":"h1","text":"Example"}],"message":""}`)
	if _, _, err := s.BrowserCall("browser.context", one); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	panel := s.panel
	s.mu.Unlock()
	if panel != "context" {
		t.Errorf("after a send the panel is %q, want the context screen", panel)
	}
}

// TestTheWindowFollowsAHandoffToANewServer: restarting the server must leave
// the window on the new one, with its pane, saying nothing of the session
// ending. If it regresses the window is left on a dead connection that still
// offers the restart.
func TestTheWindowFollowsAHandoffToANewServer(t *testing.T) {
	s := openTest(t)
	var said []string
	var mu sync.Mutex
	s.Status = func(m string) { mu.Lock(); said = append(said, m); mu.Unlock() }
	pane := s.Focused()
	before := s.client
	if err := s.restartServer(tendBin); err != nil {
		t.Fatalf("restartServer: %v", err)
	}
	if s.client == before {
		t.Fatal("the window still holds the old connection")
	}
	if got := s.Focused(); got != pane {
		t.Errorf("focus moved from pane %d to %d", pane, got)
	}
	if _, err := s.client.Snapshot(); err != nil {
		t.Errorf("the new connection does not answer: %v", err)
	}
	// Give the old connection's drop time to be reported, if it will be.
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(said, "the session ended") {
		t.Errorf("a handoff was reported as the session ending: %v", said)
	}
	if len(said) == 0 || said[len(said)-1] != "the server now runs the new build" {
		t.Errorf("the last thing said: %v", said)
	}
}
