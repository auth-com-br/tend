package core

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Voice messages, transcribed when the owner asks in the tab — tend-
// whatsapp's daemon does it (audio.transcribe): on this machine, with
// whisper's small model, at the lowest priority, one at a time, and only
// when asked, never for every message that arrives, so the owner's laptop
// is not kept busy by it. The words are kept, read with the chat and found
// by the agents.

// WATranscribe is whether voice messages can be transcribed here.
type WATranscribe struct {
	Ready bool `json:"ready"`
	// Missing is what is not set up, in words the owner can act on.
	Missing []string `json:"missing,omitempty"`
	// SettingUp is the model being downloaded now.
	SettingUp bool `json:"settingUp,omitempty"`
}

// transcribeWhatsApp transcribes a voice message, off the main thread: it
// can wait for one running before it, then take its own while.
func (s *Session) transcribeWhatsApp(chat, id string) {
	s.mu.Lock()
	if s.wa.transcribing == nil {
		s.wa.transcribing = map[string]bool{}
	}
	if s.wa.transcribing[id] {
		s.mu.Unlock()
		return
	}
	s.wa.transcribing[id] = true
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		var res struct {
			Text string `json:"text"`
		}
		err := waCall(ctx, "audio.transcribe", map[string]any{"chat": chat, "id": id}, &res)
		s.mu.Lock()
		delete(s.wa.transcribing, id)
		open := s.wa.open
		s.mu.Unlock()
		if err != nil {
			s.say("transcribing: " + err.Error())
		} else if open != nil && open.JID == chat {
			_ = s.readChat(ctx, chat)
		}
		s.stateChanged()
	}()
}

// setupTranscribing downloads whisper's model, as `tend whatsapp
// transcribe-setup` does; what has to be installed with apt is said, not
// done — it needs the owner's password.
func (s *Session) setupTranscribing() {
	s.mu.Lock()
	if s.wa.settingUp {
		s.mu.Unlock()
		return
	}
	s.wa.settingUp = true
	tend := s.tendPath
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		if tend == "" {
			tend = "tend"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, tend, "whatsapp", "transcribe-setup").CombinedOutput()
		s.mu.Lock()
		s.wa.settingUp = false
		s.mu.Unlock()
		if err != nil {
			s.say(fmt.Sprintf("setting up transcription: %v: %s", err, firstLine(strings.TrimSpace(string(out)))))
		} else {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			s.say(lines[len(lines)-1])
		}
		_ = s.loadWhatsApp()
		s.stateChanged()
	}()
}

// openWhatsAppMedia downloads a message's media — an image, a PDF — and
// opens it with the desktop's program for it (media.download, then
// xdg-open): the owner looking at what a customer sent.
func (s *Session) openWhatsAppMedia(chat, id string) {
	s.mu.Lock()
	if s.wa.opening == nil {
		s.wa.opening = map[string]bool{}
	}
	if s.wa.opening[id] {
		s.mu.Unlock()
		return
	}
	s.wa.opening[id] = true
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var res struct {
			Path string `json:"path"`
		}
		err := waCall(ctx, "media.download", map[string]any{"chat": chat, "id": id}, &res)
		s.mu.Lock()
		delete(s.wa.opening, id)
		s.mu.Unlock()
		if err == nil {
			cmd := exec.Command("xdg-open", res.Path)
			if err = cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
			}
		}
		if err != nil {
			s.say("opening it: " + err.Error())
		}
		s.stateChanged()
	}()
}
