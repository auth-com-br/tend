package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// The owner writing to a chat, and taking this machine off the number.
//
// A message the owner writes goes the way an agent's reply goes, through
// the daemon's one way out: proposed (by the owner), then shown whole in
// the confirmation — the chat and the exact text — and sent only from
// there. The window has one way to send, and it is the one the agents'
// replies were already held to; a message typed and sent by a slip of
// Enter, to the wrong chat, is what the confirmation is for.

// ownerBy is who a message the owner wrote is proposed by.
const ownerBy = "you, in tend-desktop"

// writeWhatsApp proposes what the owner wrote to a chat and shows it in the
// confirmation; nothing is sent until "send" there.
func (s *Session) writeWhatsApp(ctx context.Context, chat, text string) error {
	text = strings.TrimSpace(text)
	if chat == "" || text == "" {
		return errors.New("a chat and something to send, both")
	}
	var res struct {
		Reply waReply `json:"reply"`
	}
	if err := waCall(ctx, "replies.propose", map[string]any{"chat": chat, "text": text, "by": ownerBy}, &res); err != nil {
		return err
	}
	s.mu.Lock()
	r := res.Reply
	s.wa.confirm = &r
	s.mu.Unlock()
	return nil
}

// unlinkWhatsApp takes this machine off the number, as `tend whatsapp
// unlink` does; with forget, the conversations kept here go too.
func (s *Session) unlinkWhatsApp(ctx context.Context, forget bool) (string, error) {
	if err := waCall(ctx, "unlink", map[string]any{"forget": forget}, nil); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.wa.open, s.wa.messages, s.wa.chats, s.wa.replies, s.wa.confirm = nil, nil, nil, nil, nil
	s.wa.query, s.wa.results = "", nil
	s.mu.Unlock()
	if err := s.loadWhatsApp(); err != nil {
		return "", err
	}
	if forget {
		return "unlinked, and the conversations kept here erased", nil
	}
	return fmt.Sprintf("unlinked: the conversations stay on this machine (%s)", "tend whatsapp unlink -forget erases them"), nil
}

// labelWhatsApp gives a chat the owner's name for it — a customer the
// phone has no contact for is otherwise a bare number — or, with an empty
// name, takes it away. It is the daemon's (chats.label): the agents find
// the chat by it too.
func (s *Session) labelWhatsApp(ctx context.Context, chat, name string) error {
	if chat == "" {
		return errors.New("no chat to name")
	}
	var res struct {
		Chat waChat `json:"chat"`
	}
	if err := waCall(ctx, "chats.label", map[string]any{"chat": chat, "name": strings.TrimSpace(name)}, &res); err != nil {
		return err
	}
	s.mu.Lock()
	if s.wa.open != nil && s.wa.open.JID == chat {
		c := res.Chat
		s.wa.open = &c
	}
	s.mu.Unlock()
	return s.loadWhatsApp()
}
