//go:build unix

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/client"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/pty"
	"github.com/auth-com-br/tend/internal/transport"
	"github.com/auth-com-br/tend/internal/vt"
)

var (
	fakeACPOnce sync.Once
	fakeACPPath string
)

// fakeACP builds the fixture ACP agent (internal/acp/testdata/fakeagent):
// a stand-in for claude-agent-acp, not evidence of how it behaves.
func fakeACP(t *testing.T) string {
	t.Helper()
	fakeACPOnce.Do(func() {
		dir, err := os.MkdirTemp("", "fakeacp")
		if err != nil {
			t.Fatal(err)
		}
		fakeACPPath = filepath.Join(dir, "fakeagent")
		if out, err := exec.Command("go", "build", "-o", fakeACPPath, "../../internal/acp/testdata/fakeagent").CombinedOutput(); err != nil {
			t.Fatalf("building the fake agent: %v\n%s", err, out)
		}
	})
	return fakeACPPath
}

type quietHandler struct{}

func (quietHandler) Disconnected()             {}
func (quietHandler) Event(proto.Event)         {}
func (quietHandler) PaneOutput(uint64, []byte) {}

// dialUntil reaches the session's server, waiting while it is being
// replaced.
func dialUntil(t *testing.T, name string) *client.Client {
	t.Helper()
	path, err := transport.SocketPath(name)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		c, err := client.Dial(path, quietHandler{})
		if err == nil {
			t.Cleanup(func() { _ = c.Close() })
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server did not answer: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// chatSession is a session whose first pane runs `tend acp` on the fake
// agent.
func chatSession(t *testing.T, name string) (bin string, env []string, pane uint64) {
	t.Helper()
	runtimeDir := t.TempDir()
	t.Setenv("TEND_RUNTIME_DIR", runtimeDir)
	env = append(os.Environ(), "TEND_RUNTIME_DIR="+runtimeDir, "SHELL=/bin/sh")
	bin = buildBinary(t)
	fake := fakeACP(t)
	p, err := pty.Start(bin, []string{"attach", "-s", name}, pty.Options{Size: pty.Size{Cols: 100, Rows: 30}, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	a := &attached{pty: p, screen: vt.NewScreen(100, 30, 100)}
	go func() { _, _ = io.Copy(a, p) }()
	t.Cleanup(func() {
		_ = p.Close()
		stopSession(t, name)
	})
	a.waitForScreen(t, "a pane", func(s string) bool { return strings.Contains(s, "┌") })
	a.send(t, "exec "+bin+" acp "+fake+"\n")

	c := dialUntil(t, name)
	waitFor(t, "the pane to be a chat pane", func() bool {
		snap, err := c.Snapshot()
		if err != nil {
			return false
		}
		for _, p := range snap.Panes {
			if p.Chat {
				pane = p.ID
				return true
			}
		}
		return false
	})
	return bin, env, pane
}

// waitFor waits up to 15 seconds for cond.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func transcriptOf(c *client.Client, pane uint64) proto.PaneTranscript {
	tr, _ := c.PaneTranscript(proto.PaneTranscriptParams{Pane: pane})
	return tr
}

func blocksOf(tr proto.PaneTranscript) []proto.ChatBlock {
	var b []proto.ChatBlock
	for _, m := range tr.Messages {
		b = append(b, m.Blocks...)
	}
	return b
}

// TestAChatPaneTalksToItsAgent: a window's prompt reaches the agent of a
// chat pane, its question comes back to be answered, and the answer lets
// it finish — the chat ending with the call completed, the answer, and the
// turn over. Tested with a fixture agent, not claude-agent-acp. If it
// regresses, the chat pane's window can say nothing to its agent, or the
// agent waits for ever on a question.
func TestAChatPaneTalksToItsAgent(t *testing.T) {
	_, _, pane := chatSession(t, "acpchat")
	c := dialUntil(t, "acpchat")
	if err := c.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Text: "write it"}); err != nil {
		t.Fatal(err)
	}
	var q *proto.ChatQuestion
	waitFor(t, "the agent's question", func() bool {
		q = transcriptOf(c, pane).Question
		return q != nil
	})
	if err := c.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Question: q.ID, Option: "allow-once"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the turn to end with the answer", func() bool {
		tr := transcriptOf(c, pane)
		b := blocksOf(tr)
		return !tr.Working && tr.Question == nil && len(b) == 4 &&
			b[0].Text == "write it" && b[1].Status == "completed" && b[3].Text == "done"
	})
}

// TestAChatPaneComesBackAfterTheServerIsReplaced: after `tend handoff`,
// the helper reaches the new server, tells it the chat again — once, not
// twice — and goes on taking what windows say. Tested with a fixture agent.
// If it regresses, a handoff leaves a chat pane's window empty, doubled, or
// deaf.
func TestAChatPaneComesBackAfterTheServerIsReplaced(t *testing.T) {
	bin, env, pane := chatSession(t, "acphandoff")
	c := dialUntil(t, "acphandoff")
	if err := c.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the echo", func() bool { return len(transcriptOf(c, pane).Messages) == 2 })

	cmd := exec.Command(bin, "handoff", "-s", "acphandoff")
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tend handoff: %v\n%s", err, out)
	}
	c2 := dialUntil(t, "acphandoff")
	waitFor(t, "the chat told again to the new server", func() bool {
		tr := transcriptOf(c2, pane)
		return len(tr.Messages) == 2 && tr.Messages[1].Blocks[0].Text == "echo: hello"
	})
	if err := c2.PaneChatSend(proto.PaneChatSendParams{Pane: pane, Text: "again"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "its echo", func() bool {
		tr := transcriptOf(c2, pane)
		return len(tr.Messages) == 4 && tr.Messages[3].Blocks[0].Text == "echo: again"
	})
}
