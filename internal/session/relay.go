package session

import (
	"errors"
	"sort"
	"time"
)

// A relay is a request one agent's person sent to another agent (F2 in
// tend-desktop): typed into the target when it is free and, when the
// answer was asked for, the target's answer typed back into the agent it
// came from. It is session data, as tasks are, so it is saved with the
// session and crosses `tend handoff` in the snapshot; the server moves it
// along (internal/server/relay.go).

// RelayID identifies a relay for the life of the session.
type RelayID uint64

// RelayStage is where a relay has got to.
type RelayStage string

const (
	// RelayWaiting is a request not yet typed: its target was busy.
	RelayWaiting RelayStage = "waiting"
	// RelaySent is a request typed, its target not yet seen working on it.
	RelaySent RelayStage = "sent"
	// RelayWorking is a target seen working since the request was typed:
	// when it stops, its answer is the request's.
	RelayWorking RelayStage = "working"
	// RelayAnswered is an answer read, waiting for its origin to be free.
	RelayAnswered RelayStage = "answered"
)

// ErrNoSuchRelay is a relay that is not in the session.
var ErrNoSuchRelay = errors.New("session: no such relay")

// Relay is one request between agents. From is the pane the request came
// from, zero when it was not an agent; Reply is the answer wanted back.
type Relay struct {
	ID       RelayID
	From, To PaneID
	Text     string
	Reply    bool
	Stage    RelayStage
	Answer   string
	Created  time.Time
}

// RelaySnapshot is a relay as the snapshot keeps it.
type RelaySnapshot struct {
	ID      uint64 `json:"id"`
	From    uint64 `json:"from,omitempty"`
	To      uint64 `json:"to"`
	Text    string `json:"text,omitempty"`
	Reply   bool   `json:"reply,omitempty"`
	Stage   string `json:"stage"`
	Answer  string `json:"answer,omitempty"`
	Created int64  `json:"created,omitempty"`
}

// AddRelay keeps a new relay and returns its id.
func (s *Session) AddRelay(r Relay) RelayID {
	s.nextRelay++
	r.ID = RelayID(s.nextRelay)
	s.relays = append(s.relays, &r)
	return r.ID
}

// Relays are the session's relays, copied, in the order they were made.
func (s *Session) Relays() []Relay {
	out := make([]Relay, 0, len(s.relays))
	for _, r := range s.relays {
		out = append(out, *r)
	}
	return out
}

// SetRelay replaces a relay by its id.
func (s *Session) SetRelay(r Relay) error {
	for i, have := range s.relays {
		if have.ID == r.ID {
			c := r
			s.relays[i] = &c
			return nil
		}
	}
	return ErrNoSuchRelay
}

// RemoveRelay forgets a relay; one that is not there is nothing to do.
func (s *Session) RemoveRelay(id RelayID) {
	for i, r := range s.relays {
		if r.ID == id {
			s.relays = append(s.relays[:i], s.relays[i+1:]...)
			return
		}
	}
}

// PruneRelays takes out the relays naming a pane the session no longer
// has, whichever way it went (a pane, a tab or a space closed), and hands
// them back for the server to say so.
func (s *Session) PruneRelays() []Relay {
	var gone []Relay
	kept := s.relays[:0]
	for _, r := range s.relays {
		if s.relayPanesLive(r) {
			kept = append(kept, r)
			continue
		}
		gone = append(gone, *r)
	}
	s.relays = kept
	return gone
}

func (s *Session) relayPanesLive(r *Relay) bool {
	if _, ok := s.Pane(r.To); !ok {
		return false
	}
	if r.From != 0 {
		if _, ok := s.Pane(r.From); !ok {
			return false
		}
	}
	return true
}

func (s *Session) relaySnapshots() []RelaySnapshot {
	var out []RelaySnapshot
	for _, r := range s.relays {
		out = append(out, RelaySnapshot{
			ID: uint64(r.ID), From: uint64(r.From), To: uint64(r.To), Text: r.Text, Reply: r.Reply,
			Stage: string(r.Stage), Answer: r.Answer, Created: unix(r.Created),
		})
	}
	return out
}

// restoreRelays reads the snapshot's relays, leaving out any naming a pane
// it does not have; the counter goes past every id seen, so none is given
// twice.
func (s *Session) restoreRelays(next uint64, rs []RelaySnapshot) {
	s.nextRelay = next
	rs = append([]RelaySnapshot(nil), rs...) // the snapshot is the caller's
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].ID < rs[j].ID })
	for _, rsn := range rs {
		if rsn.ID > s.nextRelay {
			s.nextRelay = rsn.ID
		}
		r := &Relay{
			ID: RelayID(rsn.ID), From: PaneID(rsn.From), To: PaneID(rsn.To), Text: rsn.Text, Reply: rsn.Reply,
			Stage: RelayStage(rsn.Stage), Answer: rsn.Answer, Created: fromUnix(rsn.Created),
		}
		if rsn.ID == 0 || !s.relayPanesLive(r) {
			continue
		}
		s.relays = append(s.relays, r)
	}
}
