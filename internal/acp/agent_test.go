package acp

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/proto"
)

var (
	fakeOnce sync.Once
	fakePath string
	fakeErr  error
)

// fakeAgent builds the fixture agent (testdata/fakeagent) once.
func fakeAgent(t *testing.T) string {
	t.Helper()
	fakeOnce.Do(func() {
		dir, err := os.MkdirTemp("", "fakeagent")
		if err != nil {
			fakeErr = err
			return
		}
		fakePath = filepath.Join(dir, "fakeagent")
		out, err := exec.Command("go", "build", "-o", fakePath, "./testdata/fakeagent").CombinedOutput()
		if err != nil {
			fakeErr = err
			t.Logf("%s", out)
		}
	})
	if fakeErr != nil {
		t.Fatal(fakeErr)
	}
	return fakePath
}

// session starts the fixture agent, folding what it says into a chat.
type session struct {
	mu   sync.Mutex
	chat *Chat
	asks chan func(string)
	a    *Agent
}

func startFake(t *testing.T) *session {
	t.Helper()
	s := &session{chat: NewChat(), asks: make(chan func(string), 1)}
	a, err := Start(context.Background(), []string{fakeAgent(t)}, t.TempDir(), io.Discard,
		func(u json.RawMessage) {
			s.mu.Lock()
			s.chat.Update(u)
			s.mu.Unlock()
		},
		func(q proto.ChatQuestion, answer func(string)) {
			if q.Title != "Write a.txt" || len(q.Options) != 2 || q.Options[0].ID != "allow-once" || q.Options[0].Kind != "allow_once" {
				t.Errorf("question %+v", q)
			}
			s.asks <- answer
		})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	s.a = a
	return s
}

func (s *session) blocks() []proto.ChatBlock {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, _ := s.chat.Report(true)
	var b []proto.ChatBlock
	for _, m := range r.Messages {
		b = append(b, m.Blocks...)
	}
	return b
}

// TestTheAdapterIsNamedForEachAgent: claude and codex are their ACP
// adapters, anything else is run as it is named. If it regresses, "New
// chat › Claude" runs the Claude Code TUI, which speaks no ACP.
func TestTheAdapterIsNamedForEachAgent(t *testing.T) {
	for _, c := range []struct{ name, bin, pkg string }{
		{"claude", "claude-agent-acp", "@agentclientprotocol/claude-agent-acp"},
		{"codex", "codex-acp", "@agentclientprotocol/codex-acp"},
		{"/opt/x/my-agent", "/opt/x/my-agent", ""},
	} {
		argv, pkg := Adapter(c.name)
		if len(argv) != 1 || argv[0] != c.bin || pkg != c.pkg {
			t.Errorf("%s: %v %q", c.name, argv, pkg)
		}
	}
}

// TestAMissingAdapterNamesItsPackage: an adapter that is not installed is
// an error saying what to install. If it regresses, the chat pane says
// "executable file not found" and nothing about what to do.
func TestAMissingAdapterNamesItsPackage(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := Resolve("claude")
	if err == nil || !strings.Contains(err.Error(), "npm install -g @agentclientprotocol/claude-agent-acp") {
		t.Errorf("got %v", err)
	}
}

// TestAPromptStreamsUpdatesAndEnds: a prompt's answer arrives as updates
// while the turn runs, and the turn ends with the agent's stop reason. If it
// regresses, nothing shows until the end, or the turn never ends.
func TestAPromptStreamsUpdatesAndEnds(t *testing.T) {
	s := startFake(t)
	stop, err := s.a.Prompt("hello")
	if err != nil || stop != "end_turn" {
		t.Fatalf("%q %v", stop, err)
	}
	if b := s.blocks(); len(b) != 1 || b[0].Text != "echo: hello" {
		t.Errorf("blocks %+v", b)
	}
}

// TestAPermissionIsAskedAndAnswered: the agent's request for leave reaches
// the asker with its options, and the option chosen reaches the agent,
// which goes on. If it regresses, the agent waits for ever for an answer
// the chat cannot give.
func TestAPermissionIsAskedAndAnswered(t *testing.T) {
	s := startFake(t)
	go func() { (<-s.asks)("allow-once") }()
	stop, err := s.a.Prompt("write it")
	if err != nil || stop != "end_turn" {
		t.Fatalf("%q %v", stop, err)
	}
	b := s.blocks()
	if len(b) != 3 || b[0].Status != "completed" || b[1].Patch == nil || b[2].Text != "done" {
		t.Errorf("blocks %+v", b)
	}
}

// TestCancelEndsATurn: Stop ends the turn the agent is in, and a question
// waiting is answered as cancelled, as ACP requires. If it regresses, Stop
// does nothing, or leaves the agent waiting on a question nobody can see.
func TestCancelEndsATurn(t *testing.T) {
	s := startFake(t)
	done := make(chan string, 1)
	go func() {
		stop, _ := s.a.Prompt("slow")
		done <- stop
	}()
	time.Sleep(100 * time.Millisecond)
	s.a.Cancel()
	select {
	case stop := <-done:
		if stop != "cancelled" {
			t.Errorf("stopped with %q", stop)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the turn did not end")
	}

	go func() {
		stop, _ := s.a.Prompt("write")
		done <- stop
	}()
	<-s.asks // the question is waiting
	s.a.Cancel()
	select {
	case stop := <-done:
		if stop != "cancelled" {
			t.Errorf("stopped with %q", stop)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the turn with a question waiting did not end")
	}
}

// TestAnAgentThatDiesEndsItsTurn: an agent exiting mid-turn ends the turn
// with an error and closes Done. If it regresses, the helper says
// "working" for ever over a dead agent.
func TestAnAgentThatDiesEndsItsTurn(t *testing.T) {
	s := startFake(t)
	if _, err := s.a.Prompt("die"); err == nil {
		t.Error("a turn whose agent died ended well")
	}
	select {
	case <-s.a.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Done not closed")
	}
}

// TestAnAgentThatNeverAnswersTimesOut: a command that is not an ACP agent
// and does not exit (cat echoes what it is sent) fails to start after the
// start timeout. If it regresses, `tend acp vim` hangs with nothing said.
func TestAnAgentThatNeverAnswersTimesOut(t *testing.T) {
	defer func(d time.Duration) { StartTimeout = d }(StartTimeout)
	StartTimeout = 300 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, err := Start(context.Background(), []string{"cat"}, t.TempDir(), io.Discard,
			func(json.RawMessage) {}, func(proto.ChatQuestion, func(string)) {})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("cat started as an agent")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not give up")
	}
}
