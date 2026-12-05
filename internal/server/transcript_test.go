package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/auth-com-br/tend/internal/agent"
	"github.com/auth-com-br/tend/internal/proto"
)

// TestAPanesConversationIsReadAsChat: pane.transcript reads the
// conversation the pane's agent is known to be in, the tail first and then
// what was appended past the cursor; a pane with no known conversation, or
// whose agent's conversations cannot be read yet, says it is not available
// rather than failing. If it regresses, the window's chat view shows nothing
// for a Claude pane, or errors on every other pane.
func TestAPanesConversationIsReadAsChat(t *testing.T) {
	s := persistentServer(t, "")
	ws, err := s.NewWorkspaceIn("w", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, pane, err := s.NewTab(ws, "t", PaneSpec{Command: []string{"/bin/sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane)}); err != nil || got.Available {
		t.Fatalf("no conversation known: %+v, %v", got, err)
	}

	path := filepath.Join(t.TempDir(), "c.jsonl")
	line := func(id, text string) string {
		return `{"type":"user","uuid":"` + id + `","message":{"content":"` + text + `"}}` + "\n"
	}
	if err := os.WriteFile(path, []byte(line("u1", "a")+line("u2", "b")+line("u3", "c")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.RememberAgentSession(pane, agent.PersistedSession{Source: "test", Agent: "claude",
		Session: agent.SessionRef{ID: "11111111-2222-3333-4444-555555555555", Path: path}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane)})
	if err != nil || !got.Available || got.Agent != "claude" || len(got.Messages) != 3 || got.Messages[2].ID != "u3" {
		t.Fatalf("the tail: %+v, %v", got, err)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(line("u4", "d"))
	_ = f.Close()
	next, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane), Cursor: got.Cursor})
	if err != nil || len(next.Messages) != 1 || next.Messages[0].ID != "u4" || next.Reset {
		t.Fatalf("appended: %+v, %v", next, err)
	}

	if err := s.RememberAgentSession(pane, agent.PersistedSession{Source: "test", Agent: "codex",
		Session: agent.SessionRef{ID: "x", Path: path}}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane)}); err != nil || got.Available || got.Agent != "codex" {
		t.Errorf("a codex pane: %+v, %v", got, err)
	}
	if _, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: 9999}); err == nil {
		t.Error("a pane that is not there was read")
	}
}
