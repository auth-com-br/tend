package core

import (
	"context"
	"fmt"
	"time"
)

// reimportWhatsApp asks the phone for a chat again (tend-whatsapp's
// chats.reimport), so its old photos, videos and documents can be opened:
// what it takes to download them was not kept when the chat first came.
// It takes a minute or two for a long chat, so it runs on its own, the
// chat says so while it does, and what it brought is said when it ends —
// the owner's button for `tend whatsapp reimport <chat>`.
func (s *Session) reimportWhatsApp(chat string) {
	if chat == "" {
		return
	}
	s.mu.Lock()
	if s.wa.reimporting == nil {
		s.wa.reimporting, s.wa.reimported = map[string]bool{}, map[string]string{}
	}
	if s.wa.reimporting[chat] {
		s.mu.Unlock()
		return
	}
	s.wa.reimporting[chat] = true
	delete(s.wa.reimported, chat)
	s.mu.Unlock()
	s.stateChanged()
	s.say("asking the phone for the chat again — keep it on and online")
	go func() {
		// The daemon bounds each request to the phone (90 s each, up to
		// 200 of them); this bounds the whole.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		var r struct {
			Requests    int    `json:"requests"`
			Received    int    `json:"received"`
			MediaBefore int    `json:"media_before"`
			MediaAfter  int    `json:"media_after"`
			MediaAll    int    `json:"media_all"`
			Complete    bool   `json:"complete"`
			Note        string `json:"note"`
		}
		err := waCall(ctx, "chats.reimport", map[string]any{"chat": chat}, &r)
		said := reimportSaid(r.Received, r.MediaBefore, r.MediaAfter, r.MediaAll, r.Complete, r.Note, err)
		s.mu.Lock()
		delete(s.wa.reimporting, chat)
		s.wa.reimported[chat] = said
		open := s.wa.open != nil && s.wa.open.JID == chat
		s.mu.Unlock()
		s.say(said)
		if open && err == nil {
			rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
			_ = s.readChat(rctx, chat)
			rcancel()
		}
		s.stateChanged()
	}()
}

// reimportSaid is what a reimport brought, in a line.
func reimportSaid(received, before, after, all int, complete bool, note string, err error) string {
	if err != nil {
		return "reimport: " + err.Error()
	}
	out := fmt.Sprintf("reimported: %d messages from the phone · media that opens: %d of %d (was %d)", received, after, all, before)
	if !complete && note != "" {
		out += " · " + note
	}
	return out
}
