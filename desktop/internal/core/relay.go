package core

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/sidebar"
)

// The box F2 opens: a request to another agent of the session (relay.send,
// internal/server/relay.go). The window only asks; following the request
// and bringing its answer back is the server's, which has the agents'
// states and screens and outlives the window.

var (
	// errNoRelays is a server from before relay.send.
	errNoRelays = errors.New("this server cannot send between agents: run tend handoff")
	// errNoAgentToAnswer is Ctrl+Enter with no agent in focus.
	errNoAgentToAnswer = errors.New("the answer needs an agent to come back to: focus one first")
)

// SendBoxState is the box, while it is open: the agent picked from a menu,
// the agents it can send to, and why the last send was refused.
type SendBoxState struct {
	To      uint64       `json:"to,omitempty"`
	Targets []SendTarget `json:"targets"`
	Error   string       `json:"error,omitempty"`
}

// SendTarget is an agent the box offers under @. Self is the one the
// request comes from, shown so as not to be looked for, and not offered.
type SendTarget struct {
	Pane uint64 `json:"pane"`
	// Agent is what it is called (claude, or its hook's name for it);
	// Name the name the person gave its pane, if any.
	Agent string `json:"agent"`
	Name  string `json:"name,omitempty"`
	Space string `json:"space"`
	// State is the sidebar's: working, blocked, done or idle.
	State     string `json:"state"`
	StateText string `json:"stateText,omitempty"`
	Self      bool   `json:"self,omitempty"`
}

// sendBox is the box's own state: from is the pane in focus when it was
// opened, which the request comes from whatever the focus does after.
type sendBox struct {
	to, from uint64
	err      string
}

// OpenSendBox opens the box, with an agent already picked when to is not
// zero (an agent's menu).
func (s *Session) OpenSendBox(to uint64) error {
	s.mu.Lock()
	s.sendBox = &sendBox{to: to, from: s.focus}
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

// CloseSendBox puts the box away.
func (s *Session) CloseSendBox() error {
	s.mu.Lock()
	had := s.sendBox != nil
	s.sendBox = nil
	s.mu.Unlock()
	if had {
		s.stateChanged()
	}
	return nil
}

// SendToAgent sends the box's request. A refusal is said in the box, which
// stays open with the text in it; a request that has to wait for a busy
// agent is said in a card once the box is gone.
func (s *Session) SendToAgent(to uint64, text string, reply bool) error {
	s.mu.Lock()
	from := s.focus
	if b := s.sendBox; b != nil {
		from = b.from
	}
	fromAgent := false
	var target SendTarget
	for _, tg := range s.sendTargetsLocked(from) {
		if tg.Pane == from {
			fromAgent = true
		}
		if tg.Pane == to {
			target = tg
		}
	}
	c := s.client
	s.mu.Unlock()

	var out proto.RelaySent
	var err error
	switch {
	case !slices.Contains(c.Server().Features, proto.FeatureRelays):
		err = errNoRelays
	case reply && !fromAgent:
		err = errNoAgentToAnswer
	default:
		out, err = c.RelaySend(proto.RelaySendParams{From: from, To: to, Text: text, Reply: reply})
	}
	if err != nil {
		s.mu.Lock()
		if b := s.sendBox; b != nil {
			b.err = strings.TrimPrefix(err.Error(), "server: ")
			s.mu.Unlock()
			s.stateChanged()
			return nil
		}
		s.mu.Unlock()
		return err
	}
	_ = s.CloseSendBox()
	if out.Queued {
		title, body := queuedNotice(target)
		s.announceCustom(title, body, to)
	}
	return nil
}

// queuedNotice is the card after a send that waits for its agent: asleep
// (the server wakes it) or busy. A target the box no longer lists — it
// stopped running as the send went — is "the agent".
func queuedNotice(target SendTarget) (title, body string) {
	name := target.Agent
	if target.Name != "" {
		name = target.Name
	}
	if name == "" {
		name = "The agent"
	}
	if target.State == "asleep" {
		return name + " is asleep", "It is woken, and gets this once it is up."
	}
	return name + " is busy", "It gets this when it stops."
}

// sendBoxStateLocked is the box as the window draws it. The caller holds
// the lock.
func (s *Session) sendBoxStateLocked() *SendBoxState {
	b := s.sendBox
	if b == nil {
		return nil
	}
	return &SendBoxState{To: b.to, Targets: s.sendTargetsLocked(b.from), Error: b.err}
}

// sendTargetsLocked is every agent running in the session — every space,
// whatever company the sidebar shows: the agent asked for is usually
// somewhere else. The caller holds the lock.
func (s *Session) sendTargetsLocked(self uint64) []SendTarget {
	snap := &s.snap
	names := s.namesLocked()
	info := sidebar.PaneIndex(snap)
	out := []SendTarget{}
	for _, w := range snap.Workspaces {
		// Named as the sidebar's card names it (cards, state.go).
		space := names.Space(w)
		if space == "" && w.Dir != "" {
			space = filepath.Base(w.Dir)
		}
		if space == "" {
			space = "space"
		}
		for _, t := range w.Tabs {
			for _, id := range t.Panes {
				p := info[id]
				if p.Agent == "" || !p.Running {
					continue
				}
				state := sidebar.DisplayState(p)
				tg := SendTarget{Pane: id, Agent: p.Agent, Space: space, State: state, StateText: stateWords[state], Self: id == self}
				if p.Display != "" {
					tg.Agent = names.Display(p)
				}
				if label := p.StateLabels[state]; label != "" {
					tg.StateText = label
				}
				if p.Named {
					tg.Name = names.Pane(p)
				}
				out = append(out, tg)
			}
		}
	}
	return out
}
