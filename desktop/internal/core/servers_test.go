package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/machines"
)

// farMachine stands in for ssh to another machine, as cmd/tend's tests do:
// TEND_SSH is a script that drops the host and runs tend there, in a
// runtime directory of its own — a session the window can only reach
// through the pipe, as it would over ssh. The far server is stopped when
// the test ends.
func farMachine(t *testing.T) {
	t.Helper()
	far, err := os.MkdirTemp("/tmp", "tdf")
	if err != nil {
		t.Fatal(err)
	}
	stand := filepath.Join(t.TempDir(), "fake-ssh")
	script := "#!/bin/sh\nshift\nshift\nTEND_RUNTIME_DIR=" + far + " exec " + tendBin + " \"$@\"\n"
	if err := os.WriteFile(stand, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEND_SSH", stand)
	t.Cleanup(func() {
		kill := exec.Command(tendBin, "kill", "-s", "far", "-server")
		kill.Env = append(os.Environ(), "TEND_RUNTIME_DIR="+far)
		_ = kill.Run()
		_ = os.RemoveAll(far)
	})
}

// saveMachine saves a machine as `tend machine add` would, without the
// check it makes there.
func saveMachine(t *testing.T, label, target, session string) machines.Machine {
	t.Helper()
	c, err := machines.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.Add(label, target, session)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	return m
}

func serverRow(s *Session, id string) (ServerRow, bool) {
	st := s.State()
	if st.Servers == nil {
		return ServerRow{}, false
	}
	for _, r := range st.Servers.Rows {
		if r.ID == id {
			return r, true
		}
	}
	return ServerRow{}, false
}

// TestTheServersScreenChecksEachMachineAndOpensOneInAWindow: the screen
// lists this computer and the saved machines, finds out what each one has
// by connecting to it, and opening one asks for a window on it — at start,
// closing the window that only asked. If it regresses, the owner chooses a
// machine blind, or chooses one and nothing opens.
func TestTheServersScreenChecksEachMachineAndOpensOneInAWindow(t *testing.T) {
	s := openTest(t)
	farMachine(t)
	m := saveMachine(t, "farbox", "user@farhost", "far")
	off := saveMachine(t, "sleeping", "user@other", "far")
	if err := s.editMachines("", func(c *machines.Catalog) error {
		found, err := c.Find(off.ID)
		if err == nil {
			found.Enabled = false
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var opened []Place
	quit := false
	s.OpenServerWindow = func(p Place) error {
		mu.Lock()
		defer mu.Unlock()
		opened = append(opened, p)
		return nil
	}
	s.Quit = func() { mu.Lock(); quit = true; mu.Unlock() }

	if !AskServerAtStart(config.Defaults()) {
		t.Fatal("with a machine saved, the window does not ask where to work")
	}
	s.OpenServers(true)
	local, ok := serverRow(s, localServer)
	if !ok || !local.Here || !local.Local {
		t.Fatalf("this computer's row: %+v (found %v)", local, ok)
	}
	waitFor(t, "the far machine checked", func() bool {
		r, _ := serverRow(s, m.ID)
		return r.Status == "ready"
	})
	r, _ := serverRow(s, m.ID)
	if !strings.Contains(r.Detail, "space") {
		t.Errorf("what the far machine has: %q", r.Detail)
	}
	if r, _ := serverRow(s, off.ID); r.Status != "off" {
		t.Errorf("a machine turned off was %q, not off", r.Status)
	}

	if err := s.Servers(ServersAction{Do: "connect", ID: m.ID}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(opened) != 1 || opened[0] != (Place{Host: "user@farhost", Session: "far", Label: "farbox", ID: m.ID}) {
		t.Errorf("windows opened: %+v", opened)
	}
	if !quit {
		t.Error("at start, the window that only asked stayed open behind the one chosen")
	}
}

// TestAWindowOnAnotherMachineWorksThereAndSaysSo: a window opened on a
// saved machine is a client of the session there — its terminal runs
// there — names the machine, and does not show this computer's files as
// that machine's project. If it regresses, a window looks remote and works
// here, or the dock shows the wrong machine's folder as the project's.
func TestAWindowOnAnotherMachineWorksThereAndSaysSo(t *testing.T) {
	_ = openTest(t)
	farMachine(t)
	s, err := OpenAt(Place{Host: "user@farhost", Session: "far", Label: "farbox"}, tendBin, config.Defaults())
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	defer s.Close()
	// A first space, which a window no longer makes on its own.
	if err := s.ensurePane(); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Machine != "farbox" || st.Session != "far" {
		t.Errorf("the window says machine %q, session %q", st.Machine, st.Session)
	}
	if err := s.SetArea(80, 24); err != nil {
		t.Fatal(err)
	}
	pane := s.Focused()
	if pane == 0 {
		t.Fatal("the far session has no pane in focus")
	}
	// Smaller than the layout's, as the window's item is: the size the
	// layout gives is the screen's already, and asking for it again is
	// nothing, which left the far terminal at its own width.
	if err := s.ResizePane(pane, 78, 22); err != nil {
		t.Fatal(err)
	}
	for _, k := range "echo FAR-$((40+2))\r" {
		if err := s.Key(pane, int(k), 0, string(k)); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the far shell to answer", func() bool { return strings.Contains(screenText(s, pane), "FAR-42") })

	s.ToggleDock("files")
	waitFor(t, "the files tab to say it is not there", func() bool {
		d := s.State().Dock
		return d != nil && !d.Loading && strings.Contains(d.Error, "farbox")
	})
}

// TestAMachineThatCannotBeReachedSaysWhy: a machine ssh is refused on is
// shown as unreachable, with what to do about it in words, and is not
// offered to open. If it regresses, the row says "checking" forever, or the
// owner reads ssh's raw complaint.
func TestAMachineThatCannotBeReachedSaysWhy(t *testing.T) {
	s := openTest(t)
	stand := filepath.Join(t.TempDir(), "refusing-ssh")
	script := "#!/bin/sh\necho 'user@locked: Permission denied (publickey).' >&2\nexit 255\n"
	if err := os.WriteFile(stand, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEND_SSH", stand)
	m := saveMachine(t, "locked", "user@locked", "default")
	s.OpenServers(false)
	waitFor(t, "the locked machine checked", func() bool {
		r, _ := serverRow(s, m.ID)
		return r.Status == "unreachable"
	})
	r, _ := serverRow(s, m.ID)
	if !strings.Contains(r.Detail, "key") {
		t.Errorf("why it cannot be reached: %q", r.Detail)
	}
}

// TestServersAreAddedRenamedAndForgottenInTheTerminalsList: the screen
// adds through `tend machine add` and edits the same file `tend machine`
// does, forgetting only after asking. If it regresses, the window and the
// terminal keep two lists of machines, or one click forgets a machine.
func TestServersAreAddedRenamedAndForgottenInTheTerminalsList(t *testing.T) {
	s := openTest(t)
	farMachine(t)
	s.OpenServers(false)
	if err := s.Servers(ServersAction{Do: "add", Target: "user@newbox", Label: "new box", Session: "far"}); err != nil {
		t.Fatal(err)
	}
	var id string
	waitFor(t, "the machine added", func() bool {
		for _, r := range s.State().Servers.Rows {
			if r.Label == "new box" {
				id = r.ID
				return true
			}
		}
		return false
	})
	out, err := exec.Command(tendBin, "machine", "list").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "user@newbox") {
		t.Errorf("tend machine list does not have it: %v\n%s", err, out)
	}

	if err := s.Servers(ServersAction{Do: "rename", ID: id, Label: "build"}); err != nil {
		t.Fatal(err)
	}
	if r, _ := serverRow(s, id); r.Label != "build" {
		t.Errorf("renamed to %q", r.Label)
	}

	if err := s.Servers(ServersAction{Do: "remove", ID: id}); err != nil {
		t.Fatal(err)
	}
	if _, ok := serverRow(s, id); !ok {
		t.Fatal("forgotten before the question was answered")
	}
	if q := s.State().Servers.Confirm; !strings.Contains(q, "build") {
		t.Errorf("the question: %q", q)
	}
	if err := s.Servers(ServersAction{Do: "answer", Yes: true}); err != nil {
		t.Fatal(err)
	}
	if _, ok := serverRow(s, id); ok {
		t.Error("still listed once forgotten")
	}
}

// TestStayingHereCanStopTheQuestion: at start, staying on this computer
// with "next time without asking" writes [desktop] servers_at_start =
// "here". If it regresses, the owner is asked at every start however often
// they say no.
func TestStayingHereCanStopTheQuestion(t *testing.T) {
	s := openTest(t)
	saveMachine(t, "farbox", "user@farhost", "far")
	s.OpenServers(true)
	if err := s.Servers(ServersAction{Do: "stay", Remember: true}); err != nil {
		t.Fatal(err)
	}
	if p := s.State().Panel; p != "" {
		t.Errorf("the screen stayed open: %q", p)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if AskServerAtStart(cfg) {
		t.Error("the window would still ask at start")
	}
}

// TestSSHFailuresAreSaidInWords: the failures a window with no terminal
// turns ssh's questions into are said as what to do. If it regresses, the
// owner reads "exit status 255".
func TestSSHFailuresAreSaidInWords(t *testing.T) {
	for msg, want := range map[string]string{
		"Host key verification failed.":                        "accept it",
		"Permission denied (publickey).":                       "key",
		"sh: 1: tend: not found":                               "not installed",
		"ssh: connect to host x port 22: Connection timed out": "did not answer",
	} {
		if got := explainSSH(errString(msg)); !strings.Contains(got, want) {
			t.Errorf("%q said as %q, without %q", msg, got, want)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
