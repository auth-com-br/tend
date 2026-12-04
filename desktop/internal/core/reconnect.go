package core

import (
	"errors"
	"fmt"
	"time"

	"github.com/auth-com-br/tend/internal/client"
)

// Following the server when it goes away, as the TUI does (cmd/tend/tui.go,
// reconnect): the session's socket is dialled again with a backoff, and the
// window carries on with whatever answers there, re-reading everything.
//
// It was first written for the restart this window asks for (Task 4's
// restartServer), and only that: a drop it had not asked for was "the
// session ended". But a tab in a window of its own is another tend-desktop
// process, and every update hands the server off, so each of those windows
// lost its session at every update with nothing to bring it back. Any loss
// is followed now, the window's own handoff included, which waits for the
// same reconnect rather than dialling on its own.

// link is the client.Handler a connection is dialled with: the session, and
// which of its connections this one is. A connection's Disconnected is
// called for every connection that ends: the one the window uses, but also
// one that failed its handshake while being dialled, and the old one closed
// after a reconnect. Only the loss of the connection in use is a reason to
// reconnect, and the number says which that is.
type link struct {
	*Session
	gen uint64
}

// Disconnected is part of client.Handler.
func (l link) Disconnected() { l.Session.connectionLost(l.gen) }

// nextLink numbers a connection about to be dialled.
func (s *Session) nextLink() link { return link{Session: s, gen: s.gens.Add(1)} }

// closedLocked is whether the window has closed the session. The caller
// holds the lock (or does not need it: done is only ever closed).
func (s *Session) closedLocked() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// connectionLost starts the reconnect when the connection in use ends and
// the window has not closed it.
//
// A drop this window asked for (a handoff replacing the server, counted in
// drops) is not announced as a loss: the restart that asked for it says
// what happened once the new server answers.
func (s *Session) connectionLost(gen uint64) {
	s.mu.Lock()
	if gen != s.gen || s.reconnecting || s.closedLocked() {
		s.mu.Unlock()
		return
	}
	s.reconnecting = true
	s.mu.Unlock()
	expected := s.takeDrop()
	if !expected {
		s.status("lost the session; reconnecting…")
	}
	// Not here: this runs on the dead connection's reader, and a
	// connection dialled from it would be owned by a goroutine that is
	// about to end (the TUI's Disconnected says the same).
	go s.reconnect(expected)
}

// dialAgain opens a new connection to the session, as the window first
// did: on this machine, starting a server when none answers, as the TUI's
// openSessionOn does; on another, over ssh.
func (s *Session) dialAgain(l link) (*client.Client, error) {
	if s.place.Host != "" {
		return OpenRemoteSession(s.place.Host, s.name, l)
	}
	c, _, err := OpenSession(s.name, s.tendPath, l)
	return c, err
}

// reconnect dials the session until it answers or reconnectWindow has
// passed, then swaps the connection in and re-reads the session. What the
// old connection fed the panes' screens is not carried over: the panes on
// the other side are asked for their screens again.
func (s *Session) reconnect(expected bool) {
	deadline := time.Now().Add(reconnectWindow)
	delay := 50 * time.Millisecond
	var (
		c   *client.Client
		l   link
		err error
	)
	for {
		if s.closedLocked() {
			s.reconnected(errors.New("the window closed the session"))
			return
		}
		l = s.nextLink()
		if c, err = s.dialAgain(l); err == nil {
			break
		}
		if time.Now().After(deadline) {
			s.reconnected(err)
			s.status("the session ended")
			return
		}
		select {
		case <-s.done:
		case <-time.After(delay):
		}
		// Back off, but not so far that a server which comes straight
		// back leaves the window waiting on an arbitrary timer.
		if delay < time.Second {
			delay *= 2
		}
	}

	s.mu.Lock()
	if s.closedLocked() {
		s.mu.Unlock()
		_ = c.Close()
		s.reconnected(errors.New("the window closed the session"))
		return
	}
	old := s.client
	s.client, s.gen = c, l.gen
	s.dropGraphicsLocked()
	s.panes = map[uint64]*paneView{}
	s.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	err = s.refresh()
	if err == nil {
		s.mu.Lock()
		empty := len(s.snap.Panes) == 0
		s.mu.Unlock()
		if empty {
			// A server started afresh, with nothing to restore: a pane to
			// show, as at the window's start and the TUI's ensureSession.
			err = s.ensurePane()
		}
	}
	if err != nil {
		s.status(err.Error())
	} else if expected {
		s.status("the server now runs the new build")
	} else {
		s.status("reconnected")
	}
	s.reconnected(nil)
}

// reconnected ends a reconnect, with why it gave up (nil when it did not),
// and wakes whoever waits for it: a restart the window asked for.
func (s *Session) reconnected(err error) {
	s.mu.Lock()
	s.reconnecting = false
	s.reconnectErr = err
	done := s.replaced
	s.replaced = make(chan struct{})
	s.mu.Unlock()
	close(done)
}

// handOffWait is how long a handoff waits for the reconnect it starts: as
// long as that can take, which is its window plus the wait for a server its
// last dial may have started, and a margin, so a reconnect about to succeed
// is not reported as failed.
const handOffWait = reconnectWindow + serverStartWait + 5*time.Second

// handOff asks the server to replace itself with the tend at path, keeping
// the programs in its panes, and waits for the reconnect the drop starts.
// The old server's connection ends once it has handed over, and that drop
// is expected, so it is not reported as one.
func (s *Session) handOff(path string) error {
	s.mu.Lock()
	old, replaced := s.client, s.replaced
	s.mu.Unlock()
	s.drops.Add(1)
	if err := old.HandoffTo(path); err != nil {
		// Taken back only if the drop has not already used it: a
		// connection that ended as the call failed has.
		s.takeDrop()
		return err
	}
	select {
	case <-replaced:
	case <-time.After(handOffWait):
		return errors.New("the server was replaced but the window did not reconnect")
	}
	s.mu.Lock()
	err := s.reconnectErr
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("the server was replaced but did not answer: %w", err)
	}
	return nil
}

// takeDrop uses one expected drop, if there is one, and says whether there
// was.
func (s *Session) takeDrop() bool {
	for {
		n := s.drops.Load()
		if n <= 0 {
			return false
		}
		if s.drops.CompareAndSwap(n, n-1) {
			return true
		}
	}
}
