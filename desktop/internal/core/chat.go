package core

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/auth-com-br/tend/internal/proto"
)

// A pane can be shown as its agent's chat instead of its terminal, as
// Orca's native chat does ("Chat UI and terminal, switch any time"): the
// conversation the agent writes is read by the server (pane.transcript) and
// drawn as messages, and what is written in the chat is typed into the
// pane. The terminal stays the source of truth and stays subscribed under
// the chat, so its output is what tells the chat to look again. Which panes
// are shown as chat is this window's, not the session's: it is never sent.
// herdr has no chat view; see docs/PORTING.md.

// The limits on a chat. chatKeep is what the window is given of a
// conversation; chatEvery is how often a busy pane's output may make the
// chat look again.
// chatPaneEvery is how soon a chat pane's chat is read once its helper has
// told the server more.
const (
	chatKeep      = 150
	chatEvery     = 300 * time.Millisecond
	chatPaneEvery = 50 * time.Millisecond
)

// chatPane is one pane's chat.
type chatPane struct {
	messages []proto.ChatMessage
	cursor   int64
	// source is the file the cursor is into (pane.transcript's Source).
	source string
	more   bool
	// raw is the chat as the window is given it, made once per read rather
	// than on every state the window is sent.
	raw json.RawMessage
	// rev moves each time the messages change, and only then: the window
	// is sent its whole state again on every change of anything, and the
	// view adds to its list only when this moved, so its scroll and the
	// lines opened in it last.
	rev int
	// timer is a look already due; fetching a read under way, and again
	// output that came during it.
	timer    *time.Timer
	fetching bool
	again    bool

	// acp is a chat pane (`tend acp`): its chat is the helper's, told to
	// the server, and what the window says goes to the helper rather than
	// being typed into the pane. The plan, question and turn come with it.
	acp      bool
	plan     []proto.ChatPlanEntry
	question *proto.ChatQuestion
	working  bool
	ended    bool
}

// mergeChat adds what a read brought to the chat: a message already shown
// (the same id) is replaced where it is, as a chat pane's streamed answer
// is told again each time it grows; a new one is added at the end.
func mergeChat(have, news []proto.ChatMessage) []proto.ChatMessage {
	at := make(map[string]int, len(have))
	for i, m := range have {
		at[m.ID] = i
	}
	for _, m := range news {
		if i, ok := at[m.ID]; ok && m.ID != "" {
			have[i] = m
			continue
		}
		at[m.ID] = len(have)
		have = append(have, m)
	}
	return have
}

// errChatReconnecting is input for a chat pane the snapshot does not call
// one: its helper has not yet told a new server its chat.
var errChatReconnecting = errors.New("the chat is reconnecting to its agent; try again in a moment")

// chatPaneUnsureLocked is a pane once seen as a chat pane that the
// snapshot does not now call one. It is never written to as a terminal:
// under the helper there may be a shell, which would run the chat's text
// as a command. Called with s.mu held.
func (s *Session) chatPaneUnsureLocked(pane uint64) bool {
	return s.chatSeen[pane] && !s.isACPLocked(pane)
}

// isACP is a pane shown as a chat pane's chat. Called with s.mu held.
func (s *Session) isACPLocked(pane uint64) bool {
	for _, p := range s.snap.Panes {
		if p.ID == pane {
			return p.Chat
		}
	}
	return false
}

// SetChat shows a pane as its agent's chat, or as its terminal again.
func (s *Session) SetChat(pane uint64, on bool) error {
	s.mu.Lock()
	if s.chats == nil {
		s.chats = map[uint64]*chatPane{}
	}
	if cp := s.chats[pane]; cp != nil && !on {
		if cp.timer != nil {
			cp.timer.Stop()
		}
		delete(s.chats, pane)
	} else if cp == nil && on {
		s.chats[pane] = &chatPane{}
	}
	s.mu.Unlock()
	s.stateChanged()
	if on {
		return s.fetchChat(pane)
	}
	return nil
}

// ChatSend types what was written in the chat into the pane and enters it:
// a paste, bracketed when the program asked, so several lines are one
// message to an agent, then Enter.
//
// In a chat pane, it is a prompt to the pane's agent, through the server.
func (s *Session) ChatSend(pane uint64, text string) error {
	s.mu.Lock()
	acp, unsure, c := s.isACPLocked(pane), s.chatPaneUnsureLocked(pane), s.client
	s.mu.Unlock()
	if unsure {
		return errChatReconnecting
	}
	if acp {
		return c.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Text: text})
	}
	if err := s.Paste(pane, text); err != nil {
		return err
	}
	return c.SendInput(pane, []byte("\r"))
}

// ChatStop is Esc in the pane, which is how an agent's turn is stopped; in
// a chat pane, a cancel sent to its agent.
func (s *Session) ChatStop(pane uint64) error {
	s.mu.Lock()
	acp, unsure, c := s.isACPLocked(pane), s.chatPaneUnsureLocked(pane), s.client
	s.mu.Unlock()
	if unsure {
		return errChatReconnecting
	}
	if acp {
		return c.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Cancel: true})
	}
	return c.SendInput(pane, []byte{0x1b})
}

// ChatAnswer answers a chat pane's question with one of its options.
func (s *Session) ChatAnswer(pane uint64, question, option string) error {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	return c.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Question: question, Option: option})
}

// scheduleChat makes a chat pane look again soon, at most once per
// chatEvery however much output comes.
func (s *Session) scheduleChat(pane uint64) { s.scheduleChatIn(pane, chatEvery) }

// scheduleChatIn makes a chat look again after d, unless a look is already
// due.
func (s *Session) scheduleChatIn(pane uint64, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.chats[pane]
	if cp == nil || cp.timer != nil {
		return
	}
	cp.timer = time.AfterFunc(d, func() {
		s.mu.Lock()
		if s.chats[pane] == cp {
			cp.timer = nil
		}
		s.mu.Unlock()
		_ = s.fetchChat(pane)
	})
}

// scheduleChatsLocked makes every chat look again, after a snapshot, and
// forgets those of panes that are gone. Called with s.mu held.
//
// A chat pane seen for the first time is shown as its chat: that is what
// it is for, and its terminal is only the helper's log.
func (s *Session) scheduleChatsLocked() []uint64 {
	live := make(map[uint64]bool, len(s.snap.Panes))
	for _, p := range s.snap.Panes {
		live[p.ID] = true
		if p.Chat && !s.chatSeen[p.ID] {
			if s.chatSeen == nil {
				s.chatSeen = map[uint64]bool{}
			}
			s.chatSeen[p.ID] = true
			if s.chats == nil {
				s.chats = map[uint64]*chatPane{}
			}
			if s.chats[p.ID] == nil {
				s.chats[p.ID] = &chatPane{}
			}
		}
	}
	for pane := range s.chatSeen {
		if !live[pane] {
			delete(s.chatSeen, pane)
		}
	}
	var due []uint64
	for pane, cp := range s.chats {
		if !live[pane] {
			if cp.timer != nil {
				cp.timer.Stop()
			}
			delete(s.chats, pane)
			continue
		}
		due = append(due, pane)
	}
	return due
}

// fetchChat reads what is new in a chat pane's conversation. The read is
// done outside the lock; output that comes while it runs makes it read once
// more when it is done, so the last of a burst is not missed.
func (s *Session) fetchChat(pane uint64) error {
	s.mu.Lock()
	cp := s.chats[pane]
	if cp == nil {
		s.mu.Unlock()
		return nil
	}
	if cp.fetching {
		cp.again = true
		s.mu.Unlock()
		return nil
	}
	cp.fetching = true
	cursor, source, c := cp.cursor, cp.source, s.client
	acp := s.isACPLocked(pane)
	s.mu.Unlock()

	res, err := c.PaneTranscript(proto.PaneTranscriptParams{Pane: pane, Cursor: cursor, Source: source, Limit: chatKeep})

	s.mu.Lock()
	if s.chats[pane] != cp {
		s.mu.Unlock()
		return err
	}
	cp.fetching = false
	again := cp.again
	cp.again = false
	changed := false
	if err == nil && res.Available {
		if cursor == 0 || res.Reset {
			cp.messages, cp.more = res.Messages, res.More
			changed = true
		} else if len(res.Messages) > 0 {
			cp.messages = mergeChat(cp.messages, res.Messages)
			changed = true
		}
		// The plan, question and turn are as the server has them now; a
		// change of only these is a change too (a question answered).
		if acp != cp.acp || res.Working != cp.working || res.Ended != cp.ended || !sameQuestion(res.Question, cp.question) || !samePlan(res.Plan, cp.plan) {
			changed = true
		}
		cp.acp, cp.plan, cp.question, cp.working, cp.ended = acp, res.Plan, res.Question, res.Working, res.Ended
		if n := len(cp.messages); n > chatKeep {
			cp.messages = append([]proto.ChatMessage(nil), cp.messages[n-chatKeep:]...)
			cp.more = true
		}
		cp.cursor, cp.source = res.Cursor, res.Source
	}
	if changed || cp.raw == nil {
		cp.rev++
		cp.raw, _ = json.Marshal(struct {
			Rev       int                   `json:"rev"`
			Messages  []proto.ChatMessage   `json:"messages"`
			More      bool                  `json:"more"`
			Available bool                  `json:"available"`
			ACP       bool                  `json:"acp,omitempty"`
			Plan      []proto.ChatPlanEntry `json:"plan,omitempty"`
			Question  *proto.ChatQuestion   `json:"question,omitempty"`
			Working   bool                  `json:"working,omitempty"`
			Ended     bool                  `json:"ended,omitempty"`
		}{cp.rev, cp.messages, cp.more, err == nil && res.Available, cp.acp, cp.plan, cp.question, cp.working, cp.ended})
	}
	s.mu.Unlock()
	if changed {
		s.stateChanged()
	}
	if again {
		s.scheduleChat(pane)
	}
	return err
}

func sameQuestion(a, b *proto.ChatQuestion) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.ID == b.ID
}

func samePlan(a, b []proto.ChatPlanEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
