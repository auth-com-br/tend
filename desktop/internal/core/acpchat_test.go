package core

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/proto"
)

var (
	fakeACPOnce sync.Once
	fakeACPPath string
	fakeACPErr  error
)

// fakeACP builds the fixture ACP agent of tend's own module
// (internal/acp/testdata/fakeagent): a stand-in for claude-agent-acp.
func fakeACP(t *testing.T) string {
	t.Helper()
	fakeACPOnce.Do(func() {
		fakeACPPath = filepath.Join(filepath.Dir(tendBin), "fakeagent")
		build := exec.Command("go", "build", "-o", fakeACPPath, "./internal/acp/testdata/fakeagent")
		build.Dir = filepath.Join("..", "..", "..")
		if out, err := build.CombinedOutput(); err != nil {
			fakeACPErr = fmt.Errorf("%v\n%s", err, out)
		}
	})
	if fakeACPErr != nil {
		t.Fatal(fakeACPErr)
	}
	return fakeACPPath
}

// acpChat is the chat the window is given for a pane.
type acpChat struct {
	Messages []proto.ChatMessage   `json:"messages"`
	Question *proto.ChatQuestion   `json:"question"`
	Plan     []proto.ChatPlanEntry `json:"plan"`
	Working  bool                  `json:"working"`
	ACP      bool                  `json:"acp"`
}

func acpChatOf(s *Session, pane uint64) *acpChat {
	raw, ok := s.State().Chats[fmt.Sprint(pane)]
	if !ok {
		return nil
	}
	var c acpChat
	if json.Unmarshal(raw, &c) != nil {
		return nil
	}
	return &c
}

// chatTab opens a chat tab on the fixture agent and waits for its pane to
// be shown as chat.
func chatTab(t *testing.T) (*Session, uint64) {
	t.Helper()
	s := openTest(t)
	if err := s.SetArea(100, 30); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.tendPath = tendBin
	s.mu.Unlock()
	if err := s.NewChatTab(fakeACP(t)); err != nil {
		t.Fatal(err)
	}
	var pane uint64
	waitFor(t, "the chat pane shown as chat", func() bool {
		for _, p := range s.State().Panes {
			if p.ACP && p.Chat && acpChatOf(s, p.Pane) != nil {
				pane = p.Pane
				return true
			}
		}
		return false
	})
	return s, pane
}

// TestAChatTabOpensAsChat: a chat tab's pane opens as its chat, marked as
// a chat pane, with the switch to show its log. If it regresses, "New
// chat" opens on the helper's log.
func TestAChatTabOpensAsChat(t *testing.T) {
	s, pane := chatTab(t)
	b := paneBox(s, pane)
	if !b.ChatAble || !b.ACP {
		t.Errorf("box %+v", b)
	}
	if c := acpChatOf(s, pane); c == nil || !c.ACP {
		t.Errorf("chat %+v", c)
	}
	// Switched to its log, it stays there: the chat pane is opened as chat
	// once, not every time the session is read again.
	if err := s.SetChat(pane, false); err != nil {
		t.Fatal(err)
	}
	if err := s.refreshOnce(); err != nil {
		t.Fatal(err)
	}
	if paneBox(s, pane).Chat {
		t.Error("the log was switched back to the chat")
	}
}

// TestChatSendInAChatPaneIsAPrompt: what is written in a chat pane's chat
// is a prompt to its agent, whose answer comes back into the chat. If it
// regresses, the text is typed into the helper's log instead.
func TestChatSendInAChatPaneIsAPrompt(t *testing.T) {
	s, pane := chatTab(t)
	if err := s.ChatSend(pane, "hello"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the echo in the chat", func() bool {
		c := acpChatOf(s, pane)
		return c != nil && len(c.Messages) == 2 && c.Messages[1].Blocks[0].Text == "echo: hello" && !c.Working
	})
}

// TestAQuestionIsAnsweredFromTheWindow: the agent's question reaches the
// window, the window's answer reaches the agent, and the turn finishes;
// the call, replaced in place as it changed, is in the chat once. If it
// regresses, the agent waits for ever, or the chat shows the call twice.
func TestAQuestionIsAnsweredFromTheWindow(t *testing.T) {
	s, pane := chatTab(t)
	if err := s.ChatSend(pane, "write"); err != nil {
		t.Fatal(err)
	}
	var q *proto.ChatQuestion
	waitFor(t, "the question", func() bool {
		if c := acpChatOf(s, pane); c != nil && c.Question != nil {
			q = c.Question
			return true
		}
		return false
	})
	if err := s.ChatAnswer(pane, q.ID, "allow-once"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the turn to end", func() bool {
		c := acpChatOf(s, pane)
		if c == nil || c.Working || c.Question != nil || len(c.Messages) != 2 {
			return false
		}
		b := c.Messages[1].Blocks
		return len(b) == 3 && b[0].Status == "completed" && b[2].Text == "done"
	})
}

// TestStopInAChatPaneCancelsTheTurn: Stop in a chat pane cancels the
// agent's turn. If it regresses, Stop sends Esc to the helper's log and the
// agent goes on.
func TestStopInAChatPaneCancelsTheTurn(t *testing.T) {
	s, pane := chatTab(t)
	if err := s.ChatSend(pane, "slow"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the turn to begin", func() bool {
		c := acpChatOf(s, pane)
		return c != nil && c.Working
	})
	if err := s.ChatStop(pane); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the turn to end stopped", func() bool {
		c := acpChatOf(s, pane)
		if c == nil || c.Working || len(c.Messages) == 0 {
			return false
		}
		last := c.Messages[len(c.Messages)-1]
		return last.Role == "system" && last.Blocks[0].Text == "Stopped."
	})
}

// TestAStreamedMessageIsReplacedNotRepeated: a message read again with the
// same id — a chat pane's answer, told again each time it grows — takes
// its own place, and a new one is added after. If it regresses, a
// streamed answer shows once per chunk.
func TestAStreamedMessageIsReplacedNotRepeated(t *testing.T) {
	msg := func(id, text string) proto.ChatMessage {
		return proto.ChatMessage{ID: id, Role: "assistant", Blocks: []proto.ChatBlock{{Type: "text", Text: text}}}
	}
	have := []proto.ChatMessage{msg("a", "q"), msg("b", "an")}
	got := mergeChat(have, []proto.ChatMessage{msg("b", "answer"), msg("c", "next")})
	if len(got) != 3 || got[1].Blocks[0].Text != "answer" || got[2].ID != "c" {
		t.Errorf("merged %+v", got)
	}
}

// forgetChat makes the window's snapshot say the pane is not a chat pane,
// as one read from a new server before the helper has told it again is.
func forgetChat(s *Session, pane uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.snap.Panes {
		if s.snap.Panes[i].ID == pane {
			s.snap.Panes[i].Chat = false
		}
	}
}

// TestAChatPaneUnknownToTheSnapshotIsReadAgain: a chat pane's event for a
// pane the snapshot does not call a chat pane reads the snapshot again.
// If it regresses, after a handoff the window treats a chat pane as a
// terminal until something else refreshes it, and Stop does nothing.
func TestAChatPaneUnknownToTheSnapshotIsReadAgain(t *testing.T) {
	s, pane := chatTab(t)
	forgetChat(s, pane)
	s.Event(proto.Event{Kind: proto.EventPaneChat, Pane: pane})
	waitFor(t, "the pane known as a chat pane again", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.isACPLocked(pane)
	})
}

// TestChatSendNeverTypesIntoAChatPane: a chat pane the window is not sure
// of is never written to as a terminal. If it regresses, after a handoff a
// chat message is pasted into the shell under the helper and run as a
// command.
func TestChatSendNeverTypesIntoAChatPane(t *testing.T) {
	s, pane := chatTab(t)
	forgetChat(s, pane)
	if err := s.ChatSend(pane, "echo typed-into-the-pane"); err == nil {
		t.Error("sent as if to a terminal")
	}
	if err := s.ChatStop(pane); err == nil {
		t.Error("stopped as if a terminal")
	}
	time.Sleep(300 * time.Millisecond)
	if strings.Contains(screenText(s, pane), "typed-into-the-pane") {
		t.Error("the text reached the pane")
	}
}

// TestAnEndedChatSaysSo: when a chat pane's agent exits, the chat the
// window is given says it ended. If it regresses, the box goes on taking
// prompts for an agent that is gone.
func TestAnEndedChatSaysSo(t *testing.T) {
	s, pane := chatTab(t)
	if err := s.ChatSend(pane, "die"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the chat ended", func() bool {
		raw, ok := s.State().Chats[fmt.Sprint(pane)]
		var c struct {
			Ended bool `json:"ended"`
		}
		return ok && json.Unmarshal(raw, &c) == nil && c.Ended
	})
}
