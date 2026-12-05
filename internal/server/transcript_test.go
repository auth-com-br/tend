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

// TestAnotherConversationIsReadFromItsStart: a cursor belongs to the file
// it was read from; when the pane's agent moves to another conversation
// (/resume, claude -r) whose file is longer than the old cursor, the new
// one is read from its tail as a reset, not from the old offset. If it
// regresses, the chat splices the two conversations together and stays
// wrong until it is switched off and on.
func TestAnotherConversationIsReadFromItsStart(t *testing.T) {
	s := persistentServer(t, "")
	ws, _ := s.NewWorkspaceIn("w", t.TempDir())
	_, pane, err := s.NewTab(ws, "t", PaneSpec{Command: []string{"/bin/sh"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	line := func(id string) string {
		return `{"type":"user","uuid":"` + id + `","message":{"content":"` + id + `"}}` + "\n"
	}
	a, b := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
	_ = os.WriteFile(a, []byte(line("a1")), 0o600)
	var long string
	for _, id := range []string{"b1", "b2", "b3", "b4", "b5", "b6"} {
		long += line(id)
	}
	_ = os.WriteFile(b, []byte(long), 0o600)
	remember := func(path string) {
		if err := s.RememberAgentSession(pane, agent.PersistedSession{Source: "test", Agent: "claude",
			Session: agent.SessionRef{ID: "11111111-2222-3333-4444-555555555555", Path: path}}); err != nil {
			t.Fatal(err)
		}
	}
	remember(a)
	first, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane)})
	if err != nil || first.Source == "" {
		t.Fatalf("first read: %+v, %v", first, err)
	}
	remember(b)
	next, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane), Cursor: first.Cursor, Source: first.Source})
	if err != nil || !next.Reset || len(next.Messages) != 6 || next.Messages[0].ID != "b1" || next.Source == first.Source {
		t.Fatalf("after moving to another conversation: %+v, %v", next, err)
	}
}
