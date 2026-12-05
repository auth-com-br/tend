package core

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

const chatSessionID = "11111111-2222-3333-4444-555555555555"

// chatLine is one line of a Claude Code conversation, the user's words.
func chatLine(i int) string {
	return fmt.Sprintf(`{"type":"user","uuid":"u%d","message":{"content":"message %d"}}`+"\n", i, i)
}

// claudePane opens a session whose pane a Claude Code hook has said is in a
// conversation, the conversation's file holding n messages, as the real
// integration reports it (internal/integration/assets/claude): the agent,
// then the conversation by id, found under CLAUDE_CONFIG_DIR.
func claudePane(t *testing.T, n int) (*Session, uint64, string) {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	s := openTest(t)
	if err := s.SetArea(100, 30); err != nil {
		t.Fatal(err)
	}
	pane := s.State().Panes[0].Pane
	dir := filepath.Join(cfg, "projects", "-tmp-proj")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, chatSessionID+".jsonl")
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(chatLine(i))
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprintf("p_%d", pane)
	for _, call := range [][2]string{
		{"pane.report_agent", `{"pane_id":"` + id + `","source":"tend:claude","agent":"claude","state":"idle","seq":1}`},
		{"pane.report_agent_session", `{"pane_id":"` + id + `","source":"tend:claude","agent":"claude","agent_session_id":"` + chatSessionID + `","seq":2}`},
	} {
		if out, err := exec.Command(tendBin, "api", "-s", s.Name(), call[0], call[1]).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", call[0], err, out)
		}
	}
	waitFor(t, "the pane to be Claude's", func() bool {
		for _, p := range s.State().Panes {
			if p.Pane == pane && p.ChatAble {
				return true
			}
		}
		return false
	})
	return s, pane, path
}

// chatOf is the chat the window is given for a pane, nil when none.
func chatOf(s *Session, pane uint64) *struct {
	Messages []proto.ChatMessage `json:"messages"`
	More     bool                `json:"more"`
} {
	raw, ok := s.State().Chats[fmt.Sprint(pane)]
	if !ok {
		return nil
	}
	var c struct {
		Messages []proto.ChatMessage `json:"messages"`
		More     bool                `json:"more"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return nil
	}
	return &c
}

func paneBox(s *Session, pane uint64) PaneBox {
	for _, p := range s.State().Panes {
		if p.Pane == pane {
			return p
		}
	}
	return PaneBox{}
}

// TestAPaneShownAsChatHasItsConversation: a Claude pane put in chat view is
// given its conversation, and what Claude writes afterwards reaches the
// window as the pane's output comes; back in terminal view the chat is
// dropped. If it regresses, the chat view is empty, or stops following the
// agent after it opens.
func TestAPaneShownAsChatHasItsConversation(t *testing.T) {
	s, pane, path := claudePane(t, 3)
	if paneBox(s, pane).Chat {
		t.Fatal("a pane starts as its terminal")
	}
	if err := s.SetChat(pane, true); err != nil {
		t.Fatal(err)
	}
	c := chatOf(s, pane)
	if c == nil || len(c.Messages) != 3 || c.Messages[2].ID != "u2" || !paneBox(s, pane).Chat {
		t.Fatalf("the chat opened with %+v", c)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(chatLine(3))
	_ = f.Close()
	s.PaneOutput(pane, []byte("x"))
	waitFor(t, "the new message in the chat", func() bool {
		c := chatOf(s, pane)
		return c != nil && len(c.Messages) == 4 && c.Messages[3].ID == "u3"
	})
	if err := s.SetChat(pane, false); err != nil {
		t.Fatal(err)
	}
	if chatOf(s, pane) != nil || paneBox(s, pane).Chat {
		t.Error("back in terminal view the chat stayed")
	}
}

// TestAChatKeepsTheNewest150: a long conversation is given to the window as
// its newest 150 messages, saying there are older ones. If it regresses, a
// day's conversation makes every refresh of the window carry all of it.
func TestAChatKeepsTheNewest150(t *testing.T) {
	s, pane, _ := claudePane(t, 200)
	if err := s.SetChat(pane, true); err != nil {
		t.Fatal(err)
	}
	c := chatOf(s, pane)
	if c == nil || len(c.Messages) != 150 || c.Messages[0].ID != "u50" || !c.More {
		t.Fatalf("got %+v", c)
	}
}

// TestChatSendTypesIntoThePane: what is written in the chat is typed into
// the pane and entered, as if typed at its prompt — the terminal stays
// where the agent runs. If it regresses, the chat's composer sends nothing,
// or leaves the text waiting for an Enter the user cannot see.
func TestChatSendTypesIntoThePane(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(100, 30); err != nil {
		t.Fatal(err)
	}
	pane := s.State().Panes[0].Pane
	if err := s.ResizePane(pane, 98, 28); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the prompt", func() bool { return strings.Contains(screenText(s, pane), "$") })
	if err := s.ChatSend(pane, "echo chat-$((40+2))"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the command to run", func() bool { return strings.Contains(screenText(s, pane), "chat-42") })
}

// TestAChatsRevisionMovesOnlyWhenItChanges: the chat the window is given
// carries a revision that moves when a read brings something and stays when
// it brings nothing, which is what lets the view keep its scroll and its
// open lines across every other state the window is sent. If it regresses,
// the chat jumps to the top and closes what was opened on every refresh.
func TestAChatsRevisionMovesOnlyWhenItChanges(t *testing.T) {
	s, pane, path := claudePane(t, 2)
	if err := s.SetChat(pane, true); err != nil {
		t.Fatal(err)
	}
	rev := func() int {
		var c struct {
			Rev int `json:"rev"`
		}
		_ = json.Unmarshal(s.State().Chats[fmt.Sprint(pane)], &c)
		return c.Rev
	}
	first := rev()
	if first == 0 {
		t.Fatal("no revision")
	}
	if err := s.fetchChat(pane); err != nil {
		t.Fatal(err)
	}
	if rev() != first {
		t.Errorf("a read with nothing new moved the revision %d → %d", first, rev())
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(chatLine(2))
	_ = f.Close()
	if err := s.fetchChat(pane); err != nil {
		t.Fatal(err)
	}
	if rev() <= first {
		t.Errorf("a new message left the revision at %d", rev())
	}
}
