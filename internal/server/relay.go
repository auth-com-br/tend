package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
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
	// relayTranscriptMessages is how much of a conversation is read for
	// an answer: as much as pane.transcript gives.
	relayTranscriptMessages = 500
	// relayQuote bounds the request quoted in a notification.
	relayQuote = 80
)

// relayAnswerWait is how long an agent's conversation file is waited for
// to have the answer, and relayQuiet how long a pane its person typed into
// is left alone before something is typed into it. Variables for tests,
// which wait less.
var (
	relayAnswerWait = 5 * time.Second
	relayQuiet      = 3 * time.Second
	// relaySettle is how long a just-woken agent is given to start on what
	// was typed into it before its Enter is pressed again: start_agent's.
	relaySettle = taskSettleDefault
)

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
	// An agent tend put to sleep is an agent: the loop wakes it, and the
	// request waits for it to be up, as for one that is busy.
	if st.Agent == "" && st.Dormant == "" {
		return proto.RelaySent{}, ErrNotAnAgentPane
	}
	if from != 0 {
		fst, err := s.PaneStatus(from)
		if err != nil {
			return proto.RelaySent{}, err
		}
		if p.Reply && fst.Agent == "" && fst.Dormant == "" {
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
	return proto.RelaySent{Queued: st.Dormant != "" || st.State != detect.StateIdle}, nil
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

// relayRun is the loop's own state, none of it the session's: what is
// being typed or read beside it, and when each request was found free.
type relayRun struct {
	typed   chan relayTyped
	typing  map[session.RelayID]bool
	read    chan relayRead
	reading map[session.RelayID]bool
	// sentAt is the last event published when each request was found free
	// to type: only a "working" published after it is the target working on
	// the request. Events cannot simply be heard first — between hearing
	// them and reading the target's state, the target's earlier turn can
	// publish its "working" and end; the request is then typed, and that
	// stale "working", heard next, would arm it, the end of the earlier
	// turn coming back as its answer. A relay come over a handoff has
	// none: every event of the new server is after it.
	sentAt map[session.RelayID]uint64
	// woken are the panes whose agent the loop woke and has not typed
	// into since: the first thing typed into one is given its Enter again
	// if the agent does not start on it (typeIntoWoken).
	woken map[session.PaneID]bool
}

func (s *Server) relayLoop() {
	defer s.wg.Done()
	sub := s.Subscribe(1024)
	defer sub.Close()
	tick := time.NewTicker(relayLook)
	defer tick.Stop()
	run := &relayRun{
		typed: make(chan relayTyped, 16), typing: make(map[session.RelayID]bool),
		// An answer is read beside the loop too: it may have to wait for
		// the agent's conversation file to catch up (relayAnswer).
		read: make(chan relayRead, 16), reading: make(map[session.RelayID]bool),
		sentAt: make(map[session.RelayID]uint64),
		woken:  make(map[session.PaneID]bool),
	}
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
				if !s.hasRelays() {
					continue
				}
				for _, r := range s.relaySaw(ev, run.sentAt) {
					s.readAnswer(run, r)
				}
			case EventPaneClosed:
			default:
				continue
			}
		case a := <-run.read:
			delete(run.reading, a.id)
			s.relayAnswered(a)
		case t := <-run.typed:
			delete(run.typing, t.id)
			if s.relayWasTyped(t) {
				delete(run.sentAt, t.id)
			}
		case <-s.relayWake:
		case <-tick.C:
		}
		s.stepRelays(run)
	}
}

// hasRelays says whether there is anything for the loop to do: most of
// the events it hears are screens redrawn.
func (s *Server) hasRelays() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.session.Relays()) > 0
}

// readAnswer reads a relay's answer beside the loop, once at a time.
func (s *Server) readAnswer(run *relayRun, r session.Relay) {
	if run.reading[r.ID] {
		return
	}
	run.reading[r.ID] = true
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		answer, ok := s.relayAnswer(r.To, r.ID)
		select {
		case run.read <- relayRead{id: r.ID, answer: answer, ok: ok}:
		case <-s.done:
		}
	}()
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

// relayRead is an answer read, handed back to the loop; ok false when none
// could be.
type relayRead struct {
	id     session.RelayID
	answer string
	ok     bool
}

// relayAnswered keeps an answer read for its relay, which waits for its
// origin to be free; one that could not be read ends the relay, said —
// never typed as a header with nothing after it. A relay gone meanwhile
// has nothing to keep it for.
func (s *Server) relayAnswered(a relayRead) {
	var lost *session.Relay
	s.mu.Lock()
	for _, r := range s.session.Relays() {
		if r.ID != a.id || r.Stage != session.RelayWorking {
			continue
		}
		if !a.ok {
			s.session.RemoveRelay(r.ID)
			lost = &r
			break
		}
		r.Stage, r.Answer = session.RelayAnswered, a.answer
		_ = s.session.SetRelay(r)
	}
	s.mu.Unlock()
	if lost != nil {
		agent, _ := s.relayWho(lost.To)
		s.Notify("No answer brought back", fmt.Sprintf("The answer to %s could not be read: it is in %s's pane.",
			quoteRequest(lost.Text), agent))
	}
}

// stepRelays ends the relays whose pane went or whose time ran out, and
// types what is ready into whichever agent is free for it.
func (s *Server) stepRelays(run *relayRun) {
	typing, sentAt := run.typing, run.sentAt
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
		case session.RelayWorking:
			// A stop the loop did not hear — a handoff in the middle of
			// reading, an event dropped — is seen here, or the relay would
			// wait for the target's next turn and take its words.
			if !run.reading[r.ID] && s.relayIdle(r.To) {
				s.readAnswer(run, r)
			}
			continue
		case session.RelayWaiting:
			if !s.relayFree(r.To) {
				s.wakeForRelay(run, r.To)
				continue
			}
			sentAt[r.ID] = s.events.published()
			pane, text = r.To, s.relayHeader(r.From, r.ID)+r.Text
			// Sent before it is typed: the target's working, which typing it
			// causes, must find it sent, and the loop that hears it is this one.
			r.Stage = session.RelaySent
			s.mu.Lock()
			_ = s.session.SetRelay(r)
			s.mu.Unlock()
		case session.RelayAnswered:
			// The origin may have fallen asleep while the other agent
			// worked: idle and unwatched is when tend puts one to sleep.
			if !s.relayFree(r.From) {
				s.wakeForRelay(run, r.From)
				continue
			}
			agent, space := s.relayWho(r.To)
			// The request quoted: the agent it is typed into did not ask
			// it, its person did, from this agent's pane.
			pane, text = r.From, fmt.Sprintf("[answer from %s in %s, to request #%d sent from here: %s] %s",
				agent, space, r.ID, quoteRequest(r.Text), r.Answer)
		default:
			continue
		}
		typing[r.ID] = true
		answer := r.Stage == session.RelayAnswered
		woken := run.woken[pane]
		delete(run.woken, pane)
		s.wg.Add(1)
		go func(id session.RelayID) {
			defer s.wg.Done()
			var err error
			if woken {
				err = s.typeIntoWoken(pane, text)
			} else {
				err = s.typeInto(pane, text)
			}
			select {
			case run.typed <- relayTyped{id: id, answer: answer, err: err}:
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

// wakeForRelay wakes a pane's agent tend put to sleep, for a relay that
// has something to type into it; the relay waits for it to be up and
// idle. Beside the loop: waking types the resume command, which waits
// SubmitDelay before its Enter. Wake takes the agent out of its sleep
// before it types, so a second look meanwhile wakes nothing twice.
func (s *Server) wakeForRelay(run *relayRun, pane session.PaneID) {
	st, err := s.PaneStatus(pane)
	if err != nil || st.Dormant == "" {
		return
	}
	run.woken[pane] = true
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if err := s.Wake(pane); err != nil {
			s.logf("pane %d: waking its agent for a request: %v", pane, err)
		}
	}()
}

// typeIntoWoken types into an agent just woken. Claude Code draws its
// prompt box — which detection reads as idle — a moment before it acts on
// Enter, so a just-started agent's first Enter can be lost; givePrompt
// found it with the real one, and a woken agent is a just-started one. The
// Enter is pressed once more if the agent has not started on it after
// relaySettle.
func (s *Server) typeIntoWoken(pane session.PaneID, text string) error {
	if err := s.typeInto(pane, text); err != nil {
		return err
	}
	_, timedOut, err := s.awaitState(pane, relaySettle, detect.StateWorking, detect.StateBlocked)
	if err != nil || !timedOut {
		return err
	}
	return s.SendKeys(pane, []string{"enter"})
}

// relayIdle is an agent neither working nor waiting for its person. A pane
// whose agent is asleep is a shell, whatever state was last said of it: a
// Stop hook arriving late, or a detection read before the sleep and written
// after it, left it "idle", and the answer was typed into the shell as a
// command line, the agent never woken (seen on CI). Asleep is said by the
// runtime itself, so it is the word that counts.
func (s *Server) relayIdle(pane session.PaneID) bool {
	st, err := s.PaneStatus(pane)
	return err == nil && st.Dormant == "" && st.State == detect.StateIdle
}

// relayFree is an agent that may be typed into: idle, and not being typed
// into by its person. Idle says only that no turn is running; the person
// who pressed Ctrl+Enter in an agent may well go on writing there, and a
// paste and its Enter in the middle of that would send the two mixed. The
// loop is woken when the quiet is long enough.
func (s *Server) relayFree(pane session.PaneID) bool {
	if !s.relayIdle(pane) {
		return false
	}
	if wait := s.typed.quietIn(pane, relayQuiet); wait > 0 {
		time.AfterFunc(wait, s.wakeRelays)
		return false
	}
	return true
}

// paneTyping is when a client last typed or pasted into each pane.
type paneTyping struct {
	mu sync.Mutex
	at map[session.PaneID]time.Time
}

func (p *paneTyping) note(pane session.PaneID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.at == nil {
		p.at = make(map[session.PaneID]time.Time)
	}
	p.at[pane] = time.Now()
}

// quietIn is how long until the pane has had quiet long enough; zero when
// it has.
func (p *paneTyping) quietIn(pane session.PaneID, quiet time.Duration) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	at, ok := p.at[pane]
	if !ok {
		return 0
	}
	return max(time.Until(at.Add(quiet)), 0)
}

// pointerReport is input that is not the person writing: a mouse report
// (SGR or legacy) or a focus change. Claude Code asks for every mouse
// move, so a pointer resting on its pane would otherwise keep it "being
// typed into" for as long as it rests there.
func pointerReport(data []byte) bool {
	s := string(data)
	return strings.HasPrefix(s, "\x1b[<") || strings.HasPrefix(s, "\x1b[M") || s == "\x1b[I" || s == "\x1b[O"
}

// noteTyped records a client's typing or paste into a pane: its person is
// writing there.
func (s *Server) noteTyped(pane session.PaneID) { s.typed.note(pane) }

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
//
// The header carries the request's mark, "request #N]", unique in the
// session: the answer is found after it in the target's conversation. The
// request's own words would not do — "run the tests" asked twice would
// find the first time, and its answer.
func (s *Server) relayHeader(from session.PaneID, id session.RelayID) string {
	if from == 0 {
		return fmt.Sprintf("[sent from tend, request #%d] ", id)
	}
	agent, space := s.relayWho(from)
	if agent == "" {
		return fmt.Sprintf("[from %s, request #%d] ", space, id)
	}
	return fmt.Sprintf("[from %s in %s, request #%d] ", agent, space, id)
}

// requestMark is how a request is recognised in a conversation.
func requestMark(id session.RelayID) string { return fmt.Sprintf("request #%d]", id) }

// relayAnswer is what an agent said to a request: the text its turn ended
// with, found after the request in its conversation when that can be read;
// its screen's last lines when it cannot. ok is false when there is no
// answer to bring back.
//
// Claude Code's Stop hook — which says the agent stopped — runs before the
// turn's last lines are in its conversation file. So the answer is taken
// only when the conversation has caught up: the request is there, the
// newest message is the agent's and ends in text (not a tool's result, nor
// words said on the way before a tool), and two reads in a row agree. Until
// then the file is read again, for a while; past that, nothing is made up.
func (s *Server) relayAnswer(pane session.PaneID, id session.RelayID) (string, bool) {
	deadline := time.Now().Add(relayAnswerWait)
	last := ""
	for {
		answer, found, readable := s.relayConversationAnswer(pane, requestMark(id))
		if !readable {
			break
		}
		if found && answer == last {
			return clipAnswer(answer), true
		}
		if !found {
			answer = ""
		}
		last = answer
		if time.Now().After(deadline) {
			return "", false
		}
		select {
		case <-time.After(relayAnswerPoll):
		case <-s.done:
			return "", false
		}
	}
	text, _ := s.ScreenText(pane)
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimRight(l, " "); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return "", false
	}
	if len(lines) > relayScreenLines {
		lines = lines[len(lines)-relayScreenLines:]
	}
	return clipAnswer(strings.Join(lines, "\n")), true
}

// relayConversationAnswer finds the request in a pane's conversation and,
// when the newest message after it is the agent's ending in text, that
// text. readable is false for a pane whose conversation cannot be read.
// The newest relayTranscriptMessages are read: a turn of many tool calls
// is many messages.
func (s *Server) relayConversationAnswer(pane session.PaneID, mark string) (answer string, found, readable bool) {
	tr, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane), Limit: relayTranscriptMessages})
	if err != nil || !tr.Available {
		return "", false, false
	}
	asked := -1
	for i := len(tr.Messages) - 1; i >= 0 && asked < 0; i-- {
		if m := tr.Messages[i]; m.Role == "user" && strings.Contains(blocksText(m), mark) {
			asked = i
		}
	}
	if asked < 0 || asked == len(tr.Messages)-1 {
		return "", false, true
	}
	newest := tr.Messages[len(tr.Messages)-1]
	if newest.Role != "assistant" || !endsInText(newest) {
		return "", false, true
	}
	return blocksText(newest), true, true
}

// endsInText is a message whose last block with anything in it is text.
func endsInText(m proto.ChatMessage) bool {
	for i := len(m.Blocks) - 1; i >= 0; i-- {
		b := m.Blocks[i]
		if b.Type == "text" {
			return strings.TrimSpace(b.Text) != ""
		}
		if b.Type != "" && (b.Text != "" || b.Tool != "") {
			return false
		}
	}
	return false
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
