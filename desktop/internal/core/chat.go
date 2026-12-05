package core

import (
	"encoding/json"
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
const (
	chatKeep  = 150
	chatEvery = 300 * time.Millisecond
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
func (s *Session) ChatSend(pane uint64, text string) error {
	if err := s.Paste(pane, text); err != nil {
		return err
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	return c.SendInput(pane, []byte("\r"))
}

// ChatStop is Esc in the pane, which is how an agent's turn is stopped.
func (s *Session) ChatStop(pane uint64) error {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	return c.SendInput(pane, []byte{0x1b})
}

// scheduleChat makes a chat pane look again soon, at most once per
// chatEvery however much output comes.
func (s *Session) scheduleChat(pane uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.chats[pane]
	if cp == nil || cp.timer != nil {
		return
	}
	cp.timer = time.AfterFunc(chatEvery, func() {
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
func (s *Session) scheduleChatsLocked() []uint64 {
	if len(s.chats) == 0 {
		return nil
	}
	live := make(map[uint64]bool, len(s.snap.Panes))
	for _, p := range s.snap.Panes {
		live[p.ID] = true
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
			cp.messages = append(cp.messages, res.Messages...)
			changed = true
		}
		if n := len(cp.messages); n > chatKeep {
			cp.messages = append([]proto.ChatMessage(nil), cp.messages[n-chatKeep:]...)
			cp.more = true
		}
		cp.cursor, cp.source = res.Cursor, res.Source
	}
	if changed || cp.raw == nil {
		cp.rev++
		cp.raw, _ = json.Marshal(struct {
			Rev       int                 `json:"rev"`
			Messages  []proto.ChatMessage `json:"messages"`
			More      bool                `json:"more"`
			Available bool                `json:"available"`
		}{cp.rev, cp.messages, cp.more, err == nil && res.Available})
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
