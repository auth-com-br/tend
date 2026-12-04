package core

import (
	"os/exec"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/config"
)

// TestAWindowFollowsAHandoffItDidNotStart: a tab in a window of its own is
// another tend-desktop process, with a session of its own on the same
// server, and every update hands that server over. The window that did not
// ask for the handoff must find the new server by itself, with its panes,
// and not call it the session's end. If it regresses, every tab window goes
// dead at every update.
func TestAWindowFollowsAHandoffItDidNotStart(t *testing.T) {
	s := openTest(t)
	other, err := Open(s.Name(), tendBin, config.Defaults())
	if err != nil {
		t.Fatalf("a second window on the session: %v", err)
	}
	defer other.Close()
	var said []string
	var mu sync.Mutex
	other.Status = func(m string) { mu.Lock(); said = append(said, m); mu.Unlock() }
	pane := other.Focused()
	other.mu.Lock()
	before := other.client
	other.mu.Unlock()

	if err := s.restartServer(tendBin); err != nil {
		t.Fatalf("restartServer: %v", err)
	}
	waitFor(t, "the other window to reconnect", func() bool {
		other.mu.Lock()
		defer other.mu.Unlock()
		return other.client != before && !other.reconnecting
	})
	other.mu.Lock()
	c := other.client
	other.mu.Unlock()
	if _, err := c.Snapshot(); err != nil {
		t.Errorf("the other window's new connection does not answer: %v", err)
	}
	if got := other.Focused(); got != pane {
		t.Errorf("the other window's focus moved from pane %d to %d", pane, got)
	}
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(said, "the session ended") {
		t.Errorf("the other window called the handoff the session's end: %v", said)
	}
	if !slices.Contains(said, "reconnected") {
		t.Errorf("the other window did not say it reconnected: %v", said)
	}
}

// TestAConnectionThatIsNotInUseDoesNotReconnect: the end of a connection
// the window no longer uses (the old one, closed after a reconnect, or one
// that failed its handshake while being dialled) must not start another
// reconnect, which would replace a working connection for nothing.
func TestAConnectionThatIsNotInUseDoesNotReconnect(t *testing.T) {
	s := openTest(t)
	s.mu.Lock()
	gen, before := s.gen, s.client
	s.mu.Unlock()
	link{Session: s, gen: gen + 100}.Disconnected()
	s.mu.Lock()
	reconnecting, c := s.reconnecting, s.client
	s.mu.Unlock()
	if reconnecting || c != before {
		t.Errorf("a stale connection's end started a reconnect")
	}
}

// TestAWindowWhoseServerStoppedComesBackOnANewOne: a server that went away
// without a handoff (stopped, or crashed) is followed as the TUI follows
// it: the window dials again, starting a server when none answers, and the
// session comes back with its layout. If it regresses, the window is left
// on a dead connection, showing panes nothing feeds.
func TestAWindowWhoseServerStoppedComesBackOnANewOne(t *testing.T) {
	s := openTest(t)
	var said []string
	var mu sync.Mutex
	s.Status = func(m string) { mu.Lock(); said = append(said, m); mu.Unlock() }
	s.mu.Lock()
	before := s.client
	s.mu.Unlock()
	if out, err := exec.Command(tendBin, "kill", "-s", s.Name(), "-server").CombinedOutput(); err != nil {
		t.Fatalf("stopping the server: %v\n%s", err, out)
	}
	waitFor(t, "the window to reconnect", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.client != before && !s.reconnecting && len(s.snap.Panes) > 0
	})
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if _, err := c.Snapshot(); err != nil {
		t.Errorf("the new connection does not answer: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(said, "lost the session; reconnecting…") || !slices.Contains(said, "reconnected") {
		t.Errorf("said %q; want the loss and the reconnect", said)
	}
}
