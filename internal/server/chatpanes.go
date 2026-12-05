package server

import (
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/session"
)

// A chat pane runs `tend acp <agent>`, a helper that speaks the Agent Client
// Protocol to an agent and tells the server what it says (ChatReport). The
// server keeps the chat so any window, and a window opened later, reads the
// same one; it keeps what windows say for the helper to take (ChatSend,
// ChatTake), so nothing is lost while the helper reconnects after a
// handoff.
//
// The helper is the chat's owner: it holds the conversation and tells it
// again whole when it reaches a new server. The server's copy is what it
// was last told, which is why it is not persisted.

var (
	// ErrNotAChat is a chat input for a pane no helper reports for.
	ErrNotAChat = errors.New("server: the pane is not a chat pane")
	// ErrNoSuchQuestion is an answer to a question that is not the one
	// waiting: answered already, from this window or another, or gone.
	ErrNoSuchQuestion = errors.New("server: that question is no longer waiting")
	// ErrChatEnded is input for a chat pane whose agent is gone.
	ErrChatEnded = errors.New("server: the chat's agent has ended")
	// ErrChatBusy is input past what the helper has left untaken.
	ErrChatBusy = errors.New("server: the chat's helper is not taking input")
)

// maxChatMessages is how many messages the server keeps of a chat pane.
const maxChatMessages = 500

// maxChatInputs is how many inputs wait for a helper that is not taking
// them; past it a window is told so rather than queued for ever.
const maxChatInputs = 64

// chatPanes is under its own lock, taken after the server's and never
// before it: the snapshot asks it which panes are chats while holding the
// server's.
type chatPanes struct {
	mu    sync.Mutex
	panes map[session.PaneID]*chatState
	// nonce is this server's, in every transcript's Source: epochs start
	// again at each server, and a window's cursor into the server a
	// handoff replaced must not pass for one into its successor.
	nonce string
}

type chatState struct {
	agent string
	msgs  []storedMsg
	// rev counts reports' messages: a window's cursor is the rev it has
	// read up to. epoch moves on every reset, so a cursor from before one
	// is known for what it is.
	rev   int64
	epoch int

	plan     []proto.ChatPlanEntry
	question *proto.ChatQuestion
	working  bool
	ended    bool

	inputs []proto.ChatInput
}

type storedMsg struct {
	m   proto.ChatMessage
	rev int64
}

func (c *chatPanes) get(pane session.PaneID) *chatState {
	if c.panes == nil {
		return nil
	}
	return c.panes[pane]
}

// isChat is a pane a helper reports for.
func (c *chatPanes) isChat(pane session.PaneID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.get(pane) != nil
}

func (c *chatPanes) drop(pane session.PaneID) {
	c.mu.Lock()
	delete(c.panes, pane)
	c.mu.Unlock()
}

// paneExists is a pane of the session, running.
func (s *Server) paneExists(pane session.PaneID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.runtimes[pane]
	return ok
}

// ChatReport is a chat pane's helper telling what changed; the first
// report makes the pane a chat pane.
func (s *Server) ChatReport(pane session.PaneID, r proto.ChatReport) error {
	if !s.paneExists(pane) {
		return session.ErrNoSuchPane
	}
	c := &s.chats
	c.mu.Lock()
	if c.panes == nil {
		c.panes = map[session.PaneID]*chatState{}
	}
	st := c.panes[pane]
	if st == nil {
		st = &chatState{}
		c.panes[pane] = st
	}
	if r.Agent != "" {
		st.agent = r.Agent
	}
	if r.Reset {
		st.epoch++
		st.msgs = nil
	}
	for _, m := range r.Messages {
		st.rev++
		at := -1
		for i := len(st.msgs) - 1; i >= 0; i-- {
			if st.msgs[i].m.ID == m.ID {
				at = i
				break
			}
		}
		if at >= 0 {
			st.msgs[at] = storedMsg{m: m, rev: st.rev}
			continue
		}
		st.msgs = append(st.msgs, storedMsg{m: m, rev: st.rev})
	}
	if n := len(st.msgs); n > maxChatMessages {
		st.msgs = append([]storedMsg(nil), st.msgs[n-maxChatMessages:]...)
	}
	st.plan, st.question, st.working, st.ended = r.Plan, r.Question, r.Working, r.Ended
	c.mu.Unlock()
	s.publish(Event{Kind: EventPaneChat, Pane: pane})
	return nil
}

// ChatSend keeps what a window said for the pane's helper, and wakes it.
// An answer is taken for the question waiting only, and only once.
func (s *Server) ChatSend(p proto.PaneChatSendParams) error {
	pane := session.PaneID(p.Pane)
	c := &s.chats
	c.mu.Lock()
	st := c.get(pane)
	if st == nil {
		c.mu.Unlock()
		return ErrNotAChat
	}
	if st.ended {
		c.mu.Unlock()
		return ErrChatEnded
	}
	if len(st.inputs) >= maxChatInputs {
		c.mu.Unlock()
		return ErrChatBusy
	}
	var in proto.ChatInput
	switch {
	case p.Cancel:
		in = proto.ChatInput{Kind: "cancel"}
	case p.Question != "":
		if st.question == nil || st.question.ID != p.Question {
			c.mu.Unlock()
			return ErrNoSuchQuestion
		}
		// Gone at once, not when the helper says so: a second window's
		// click in between must not reach the agent as a second answer.
		st.question = nil
		in = proto.ChatInput{Kind: "answer", Question: p.Question, Option: p.Option}
	default:
		in = proto.ChatInput{Kind: "prompt", Text: p.Text}
	}
	st.inputs = append(st.inputs, in)
	c.mu.Unlock()
	s.publish(Event{Kind: EventPaneChatInput, Pane: pane})
	s.publish(Event{Kind: EventPaneChat, Pane: pane})
	return nil
}

// ChatTake is what windows said that the helper has not taken yet.
func (s *Server) ChatTake(pane session.PaneID) []proto.ChatInput {
	c := &s.chats
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.get(pane)
	if st == nil {
		return nil
	}
	in := st.inputs
	st.inputs = nil
	return in
}

// chatTranscript is a chat pane's chat as pane.transcript answers it, ok
// false for a pane that is not one. The cursor is a revision: a window
// reads the messages reported after it, a message that changed coming back
// whole under its id; a cursor of another epoch, or none, reads the newest
// limit, as a reset.
func (s *Server) chatTranscript(p proto.PaneTranscriptParams, limit int) (proto.PaneTranscript, bool) {
	c := &s.chats
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.get(session.PaneID(p.Pane))
	if st == nil {
		return proto.PaneTranscript{}, false
	}
	out := proto.PaneTranscript{
		Agent: st.agent, Available: true, Cursor: st.rev,
		Source: "acp:" + c.serverNonce() + ":" + strconv.Itoa(st.epoch),
		Plan:   st.plan, Question: st.question, Working: st.working, Ended: st.ended,
	}
	if p.Cursor == 0 || p.Source != out.Source || p.Cursor > st.rev {
		out.Reset = true
		from := 0
		if len(st.msgs) > limit {
			from, out.More = len(st.msgs)-limit, true
		}
		for _, m := range st.msgs[from:] {
			out.Messages = append(out.Messages, m.m)
		}
		return out, true
	}
	for _, m := range st.msgs {
		if m.rev > p.Cursor {
			out.Messages = append(out.Messages, m.m)
		}
	}
	return out, true
}

// transcriptLimit is how many messages a read asks for, 150 when it does
// not say, 500 at most.
func transcriptLimit(n int) int {
	if n <= 0 {
		return 150
	}
	return min(n, 500)
}

// serverNonce is this server's mark in Sources, made on first use. Called
// with c.mu held.
func (c *chatPanes) serverNonce() string {
	if c.nonce == "" {
		c.nonce = strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return c.nonce
}
