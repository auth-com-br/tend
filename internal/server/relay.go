package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/auth-com-br/tend/internal/detect"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/session"
)

// Requests between agents (relay.send; F2 in tend-desktop). The owner works
// with an agent per system, each in its own space, and one often needs
// something of another: "api, make an endpoint /call". A relay is that
// request, kept in the session (session/relay.go) so it crosses a handoff,
// and moved along here as the two agents' states change:
//
//	waiting  — typed only when the target is free (idle). Typed into a
//	           permission prompt, the request's Enter would answer it; typed
//	           mid-turn, "the answer" would be the end of some other turn.
//	sent     — typed; the target not yet seen working on it.
//	working  — seen working since; when it stops, what it said is the
//	           request's answer.
//	answered — read, and typed into the origin when that one is free.
//
// Without an answer asked for, a relay ends once its request is typed.
//
// The loop that moves them does nothing slow itself: it hears every
// event the session has, the screens' redraws among them, and a loop that
// spent Submit's pause typing would let the state changes it waits for
// fall out of its subscription. Typing is done beside it, one relay at a
// time each, and the result handed back.

const (
	// relayLife bounds how long a request waits, for an agent that never
	// stops or never comes back from a question.
	relayLife = 2 * time.Hour
	// relayLook is how often the relays are looked at with nothing
	// happening, which is what notices one has expired.
	relayLook = time.Minute
	// relayAnswerMax bounds an answer, so one cannot flood the agent it is
	// typed into; relayScreenLines is how much of a screen is an answer
	// when no conversation can be read.
	relayAnswerMax   = 8 << 10
	relayScreenLines = 40
	// relayAnswerPoll is how often an agent's conversation file is read
	// again while it has not caught up.
	relayAnswerPoll = 100 * time.Millisecond
	// relayQuote bounds the request quoted in a notification.
	relayQuote = 80
)

// relayAnswerWait is how long an agent's conversation file is waited for
// to have the answer. A variable for tests, which wait less.
var relayAnswerWait = 5 * time.Second

var (
	// ErrSameAgent is a request to the agent it comes from.
	ErrSameAgent = errors.New("server: that is the agent the request comes from")
	// ErrNoAgentToAnswer is an answer asked for with no agent to bring it
	// back to.
	ErrNoAgentToAnswer = errors.New("server: the answer needs an agent to come back to")
	// ErrEmptyRequest is a request with nothing in it.
	ErrEmptyRequest = errors.New("server: the request is empty")
)

// SendToAgent keeps a request for another agent and wakes the loop that
// types it. Queued says the target is busy and gets it when it stops.
func (s *Server) SendToAgent(p proto.RelaySendParams) (proto.RelaySent, error) {
	to, from := session.PaneID(p.To), session.PaneID(p.From)
	text := strings.TrimSpace(p.Text)
	switch {
	case text == "":
		return proto.RelaySent{}, ErrEmptyRequest
	case to == from:
		return proto.RelaySent{}, ErrSameAgent
	}
	st, err := s.PaneStatus(to)
	if err != nil {
		return proto.RelaySent{}, err
	}
	if st.Agent == "" {
		return proto.RelaySent{}, ErrNotAnAgentPane
	}
	if from != 0 {
		fst, err := s.PaneStatus(from)
		if err != nil {
			return proto.RelaySent{}, err
		}
		if p.Reply && fst.Agent == "" {
			return proto.RelaySent{}, ErrNoAgentToAnswer
		}
	} else if p.Reply {
		return proto.RelaySent{}, ErrNoAgentToAnswer
	}
	s.mu.Lock()
	s.session.AddRelay(session.Relay{
		From: from, To: to, Text: text, Reply: p.Reply,
		Stage: session.RelayWaiting, Created: s.cfg.Now(),
	})
	s.mu.Unlock()
	s.wakeRelays()
	return proto.RelaySent{Queued: st.State != detect.StateIdle}, nil
}

// relays is the session's relays, for tests.
func (s *Server) relays() []session.Relay {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.session.Relays()
}

// wakeRelays asks the loop to look at the relays now.
func (s *Server) wakeRelays() {
	select {
	case s.relayWake <- struct{}{}:
	default:
	}
}

// relayTyped is the typing of a request or an answer, handed back.
type relayTyped struct {
	id     session.RelayID
	answer bool
	err    error
}

func (s *Server) relayLoop() {
	defer s.wg.Done()
	sub := s.Subscribe(1024)
	defer sub.Close()
	tick := time.NewTicker(relayLook)
	defer tick.Stop()
	typed := make(chan relayTyped, 16)
	typing := make(map[session.RelayID]bool)
	// sentAt is the last event published when each request was found free
	// to type: only a "working" published after it is the target working on
	// the request. Events cannot simply be heard first — between hearing
	// them and reading the target's state, the target's earlier turn can
	// publish its "working" and end; the request is then typed, and that
	// stale "working", heard next, would arm it, the end of the earlier
	// turn coming back as its answer. A relay come over a handoff has
	// none: every event of the new server is after it.
	sentAt := make(map[session.RelayID]uint64)
	// An answer is read beside the loop too: it may have to wait for the
	// agent's conversation file to catch up (relayAnswer).
	read := make(chan relayRead, 16)
	reading := make(map[session.RelayID]bool)
	s.noteDroppedRelays()
	for {
		select {
		case <-s.done:
			return
		case ev, ok := <-sub.C:
			if !ok {
				return
			}
			switch ev.Kind {
			case EventPaneState:
				for _, r := range s.relaySaw(ev, sentAt) {
					if reading[r.ID] {
						continue
					}
					reading[r.ID] = true
					s.wg.Add(1)
					go func(r session.Relay) {
						defer s.wg.Done()
						answer := s.relayAnswer(r.To, r.Text)
						select {
						case read <- relayRead{id: r.ID, answer: answer}:
						case <-s.done:
						}
					}(r)
				}
			case EventPaneClosed:
			default:
				continue
			}
		case a := <-read:
			delete(reading, a.id)
			s.relayAnswered(a)
		case t := <-typed:
			delete(typing, t.id)
			if s.relayWasTyped(t) {
				delete(sentAt, t.id)
			}
		case <-s.relayWake:
		case <-tick.C:
		}
		s.stepRelays(typing, typed, sentAt)
	}
}

// relaySaw moves the relays waiting on a target's turn: working after the
// request was typed arms them, and stopping after that is returned, for
// their answer to be read. Done on the event, not by looking at the state
// later, so a turn that begins and ends between two looks is still seen.
func (s *Server) relaySaw(ev Event, sentAt map[session.RelayID]uint64) []session.Relay {
	pane, st := ev.Pane, ev.State
	if st == detect.StateUnknown {
		// Most of what publishes EventPaneState says only "look again":
		// detection from the screen among them.
		cur, err := s.PaneStatus(pane)
		if err != nil {
			return nil
		}
		st = cur.State
	}
	var stopped []session.Relay
	s.mu.Lock()
	for _, r := range s.session.Relays() {
		if r.To != pane || !r.Reply {
			continue
		}
		switch {
		case r.Stage == session.RelaySent && st == detect.StateWorking && ev.Seq > sentAt[r.ID]:
			r.Stage = session.RelayWorking
			_ = s.session.SetRelay(r)
		case r.Stage == session.RelayWorking && st == detect.StateIdle:
			stopped = append(stopped, r)
		}
	}
	s.mu.Unlock()
	return stopped
}

// relayRead is an answer read, handed back to the loop.
type relayRead struct {
	id     session.RelayID
	answer string
}

// relayAnswered keeps an answer read for its relay, which waits for its
// origin to be free. A relay gone meanwhile has nothing to keep it for.
func (s *Server) relayAnswered(a relayRead) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.session.Relays() {
		if r.ID == a.id && r.Stage == session.RelayWorking {
			r.Stage, r.Answer = session.RelayAnswered, a.answer
			_ = s.session.SetRelay(r)
		}
	}
}

// stepRelays ends the relays whose pane went or whose time ran out, and
// types what is ready into whichever agent is free for it.
func (s *Server) stepRelays(typing map[session.RelayID]bool, typed chan<- relayTyped, sentAt map[session.RelayID]uint64) {
	s.mu.Lock()
	gone := s.session.PruneRelays()
	rs := s.session.Relays()
	s.mu.Unlock()
	for _, r := range gone {
		delete(sentAt, r.ID)
		s.Notify("Request not delivered", "Its agent's pane closed: "+quoteRequest(r.Text))
	}
	now := s.cfg.Now()
	for _, r := range rs {
		if typing[r.ID] {
			continue
		}
		if now.Sub(r.Created) > relayLife {
			delete(sentAt, r.ID)
			s.endRelay(r.ID)
			s.Notify("Request expired", "No answer after two hours: "+quoteRequest(r.Text))
			continue
		}
		var pane session.PaneID
		var text string
		switch r.Stage {
		case session.RelayWaiting:
			if !s.relayFree(r.To) {
				continue
			}
			sentAt[r.ID] = s.events.published()
			pane, text = r.To, s.relayHeader(r.From)+r.Text
			// Sent before it is typed: the target's working, which typing it
			// causes, must find it sent, and the loop that hears it is this one.
			r.Stage = session.RelaySent
			s.mu.Lock()
			_ = s.session.SetRelay(r)
			s.mu.Unlock()
		case session.RelayAnswered:
			if !s.relayFree(r.From) {
				continue
			}
			agent, space := s.relayWho(r.To)
			// The request quoted: the agent it is typed into did not ask
			// it, its person did, from this agent's pane.
			pane, text = r.From, fmt.Sprintf("[answer from %s in %s, to the request sent from here: %s] %s",
				agent, space, quoteRequest(r.Text), r.Answer)
		default:
			continue
		}
		typing[r.ID] = true
		answer := r.Stage == session.RelayAnswered
		s.wg.Add(1)
		go func(id session.RelayID) {
			defer s.wg.Done()
			err := s.typeInto(pane, text)
			select {
			case typed <- relayTyped{id: id, answer: answer, err: err}:
			case <-s.done:
			}
		}(r.ID)
	}
}

// relayWasTyped ends a relay whose work is done, or that could not be
// typed, and says whether it ended.
func (s *Server) relayWasTyped(t relayTyped) bool {
	s.mu.Lock()
	var r session.Relay
	found := false
	for _, have := range s.session.Relays() {
		if have.ID == t.id {
			r, found = have, true
		}
	}
	s.mu.Unlock()
	if !found {
		return true
	}
	if t.err != nil {
		s.endRelay(t.id)
		s.Notify("Request not delivered", t.err.Error()+": "+quoteRequest(r.Text))
		return true
	}
	if t.answer || !r.Reply {
		s.endRelay(t.id)
		return true
	}
	return false
}

func (s *Server) endRelay(id session.RelayID) {
	s.mu.Lock()
	s.session.RemoveRelay(id)
	s.mu.Unlock()
}

// relayFree is an agent that may be typed into: idle, neither working nor
// waiting for its person.
func (s *Server) relayFree(pane session.PaneID) bool {
	st, err := s.PaneStatus(pane)
	return err == nil && st.State == detect.StateIdle
}

// typeInto gives a pane text as its person would: a prompt to a chat
// pane's agent, a paste and Enter to a terminal.
func (s *Server) typeInto(pane session.PaneID, text string) error {
	err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Text: text})
	if errors.Is(err, ErrNotAChat) {
		return s.Submit(pane, text)
	}
	return err
}

// relayWho is what a pane's agent is called and the space it is in.
func (s *Server) relayWho(pane session.PaneID) (agent, space string) {
	agent = s.AgentName(pane)
	if agent == "" {
		if st, err := s.PaneStatus(pane); err == nil {
			agent = st.Agent
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if tab, ok := s.session.TabOf(pane); ok {
		if w, ok := s.session.Workspace(s.workspaceOfTabLocked(tab.ID)); ok {
			// Called as the sidebar calls it: a space with no name of its
			// own is its folder's.
			space = w.Name
			if space == "" && w.Dir != "" {
				space = filepath.Base(w.Dir)
			}
		}
	}
	if space == "" {
		space = "space"
	}
	return agent, space
}

// relayHeader heads a request with where it came from, for the agent that
// gets it to know it is not its own person speaking.
func (s *Server) relayHeader(from session.PaneID) string {
	if from == 0 {
		return "[sent from tend] "
	}
	agent, space := s.relayWho(from)
	if agent == "" {
		return fmt.Sprintf("[from %s] ", space)
	}
	return fmt.Sprintf("[from %s in %s] ", agent, space)
}

// relayAnswer is what an agent said to a request: the text of its
// conversation's last answer after the request, when its conversation can
// be read; its screen's last lines otherwise.
//
// The answer is found after the request, never just last: Claude Code's
// Stop hook — which says the agent stopped — runs before the turn's lines
// are in its conversation file, and the last answer there is then an
// earlier turn's. Until the request and an answer after it are there, the
// file is read again, for a while, and the screen is the answer only after
// that.
func (s *Server) relayAnswer(pane session.PaneID, request string) string {
	deadline := time.Now().Add(relayAnswerWait)
	for {
		answer, found, readable := s.relayConversationAnswer(pane, request)
		if found {
			return clipAnswer(answer)
		}
		if !readable || time.Now().After(deadline) {
			break
		}
		select {
		case <-time.After(relayAnswerPoll):
		case <-s.done:
			return ""
		}
	}
	text, _ := s.ScreenText(pane)
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimRight(l, " "); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > relayScreenLines {
		lines = lines[len(lines)-relayScreenLines:]
	}
	return clipAnswer(strings.Join(lines, "\n"))
}

// relayConversationAnswer finds the request in a pane's conversation and
// the last answer with text after it. readable is false for a pane whose
// conversation cannot be read at all.
func (s *Server) relayConversationAnswer(pane session.PaneID, request string) (answer string, found, readable bool) {
	tr, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane), Limit: 60})
	if err != nil || !tr.Available {
		return "", false, false
	}
	anchor := requestAnchor(request)
	asked := -1
	for i := len(tr.Messages) - 1; i >= 0 && asked < 0; i-- {
		if m := tr.Messages[i]; m.Role == "user" && strings.Contains(blocksText(m), anchor) {
			asked = i
		}
	}
	if asked < 0 {
		return "", false, true
	}
	for i := len(tr.Messages) - 1; i > asked; i-- {
		if m := tr.Messages[i]; m.Role == "assistant" {
			if text := blocksText(m); text != "" {
				return text, true, true
			}
		}
	}
	return "", false, true
}

// requestAnchor is what a request is recognised by in a conversation: its
// first line, shortened, which survives an agent keeping a long paste in a
// form of its own.
func requestAnchor(request string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(request), "\n")
	if r := []rune(strings.TrimSpace(line)); len(r) > 60 {
		line = string(r[:60])
	}
	return strings.TrimSpace(line)
}

// blocksText is a message's text, its text blocks joined.
func blocksText(m proto.ChatMessage) string {
	var parts []string
	for _, b := range m.Blocks {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			parts = append(parts, strings.TrimSpace(b.Text))
		}
	}
	return strings.Join(parts, "\n\n")
}

// clipAnswer keeps an answer's end within the bound: the end is where an
// agent says what it did.
func clipAnswer(s string) string {
	if len(s) <= relayAnswerMax {
		return s
	}
	cut := len(s) - relayAnswerMax
	for cut < len(s) && !utf8.RuneStart(s[cut]) {
		cut++
	}
	return "…" + s[cut:]
}

func quoteRequest(text string) string {
	if utf8.RuneCountInString(text) > relayQuote {
		r := []rune(text)
		text = string(r[:relayQuote]) + "…"
	}
	return "“" + text + "”"
}

// dropRestoredRelaysLocked forgets the relays a server started from the
// state file finds there: its panes are new programs — a shell, or an agent
// resumed into a turn of its own — and neither is the agent the request was
// for. It is said when the loop starts. The caller holds the lock.
func (s *Server) dropRestoredRelaysLocked() {
	for _, r := range s.session.Relays() {
		s.session.RemoveRelay(r.ID)
		s.droppedRelays = append(s.droppedRelays, r.Text)
	}
}

func (s *Server) noteDroppedRelays() {
	s.mu.Lock()
	dropped := s.droppedRelays
	s.droppedRelays = nil
	s.mu.Unlock()
	for _, text := range dropped {
		s.logf("request between agents dropped by the restart: %s", quoteRequest(text))
		s.Notify("Request not delivered", "The server restarted: "+quoteRequest(text))
	}
}
