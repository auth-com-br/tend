//go:build unix

package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/agent"
	"github.com/auth-com-br/tend/internal/detect"
	"github.com/auth-com-br/tend/internal/session"
)

// asleepAgent is a pane in a space of its own whose claude (a stand-in) is
// put to sleep, in conversation conv-7.
func asleepAgent(t *testing.T, s *Server, space string) session.PaneID {
	t.Helper()
	ws, _ := s.NewWorkspace(space)
	_, pane, err := s.NewTab(ws, "t", PaneSpec{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Submit(pane, "claude --resume first-run"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the agent detected", func() bool { return statusOf(t, s, pane).Agent == "claude" })
	if _, err := s.ReportAgentSession(pane, "tend:claude", "claude",
		agent.SessionRefFromReport("tend:claude", "claude", "conv-7", ""), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SleepAgent(pane); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(t, s, pane); st.Dormant != "claude" {
		t.Fatalf("not asleep: %+v", st)
	}
	return pane
}

// readingClaude puts a stand-in for claude on PATH that says how it was
// started and then echoes each line it reads, as got:[line].
func readingClaude(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'resumed: %s\\n' \"$*\"\nwhile read l; do echo \"got:[$l]\"; done\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestARequestWakesASleepingAgent: a request to an agent tend put to sleep
// wakes it in its conversation and is typed into it once it is up, its
// Enter pressed once more when the agent does not start on it — a
// just-woken Claude Code can lose the first, as a just-started one does
// (givePrompt). If it regresses, the box refuses every sleeping agent with
// "no agent is running in that pane" — most of a session's agents, on a
// day after a restart — or the request sits unsent in its prompt box.
func TestARequestWakesASleepingAgent(t *testing.T) {
	readingClaude(t)
	was := relaySettle
	relaySettle = 300 * time.Millisecond
	t.Cleanup(func() { relaySettle = was })
	s := sleepyServer(t, "")
	to := asleepAgent(t, s, "mailflare")
	a, _ := s.NewWorkspace("billing")
	_, from, err := s.NewTab(a, "a", shell("cat"))
	if err != nil {
		t.Fatal(err)
	}
	state(t, s, from, detect.StateIdle)
	if sent := send(t, s, from, to, "what is done so far?", true); !sent.Queued {
		t.Error("a sleeping agent's request was not said to wait")
	}
	waitFor(t, "the agent woken in its conversation", func() bool { return screenHas(s, to, "resumed: --resume conv-7") })
	waitFor(t, "the request read by the agent", func() bool { return screenHasFlat(s, to, "request #1] what is done so far?]") })
	waitFor(t, "Enter pressed once more", func() bool { return screenHas(s, to, "got:[]") })
}

// TestAnAnswerWakesASleepingOrigin: an origin that fell asleep while the
// other agent worked — idle and unwatched long enough — is woken for its
// answer. If it regresses, the answer waits for ever, then expires.
func TestAnAnswerWakesASleepingOrigin(t *testing.T) {
	fakeClaude(t)
	s := sleepyServer(t, "")
	b, _ := s.NewWorkspace("email")
	_, to, err := s.NewTab(b, "b", shell("read l; echo ANSWER-42; cat"))
	if err != nil {
		t.Fatal(err)
	}
	state(t, s, to, detect.StateIdle)
	from := asleepAgent(t, s, "billing")
	s.mu.Lock()
	s.session.AddRelay(session.Relay{From: from, To: to, Text: "make /call", Reply: true,
		Stage: session.RelayAnswered, Answer: "ANSWER-42", Created: s.cfg.Now()})
	s.mu.Unlock()
	s.wakeRelays()
	waitFor(t, "the origin woken", func() bool { return screenHas(s, from, "resumed: --resume conv-7") })
	state(t, s, from, detect.StateIdle)
	waitFor(t, "the answer typed into it", func() bool { return screenHasFlat(s, from, "ANSWER-42") })
}

// TestASleepingAgentIsNeverTypedInto: a pane whose agent is asleep is a
// shell, whatever state was last said of it — a hook that arrives late, a
// detection read before the sleep and written after it. If it regresses,
// the answer is typed into the shell as a command line and the agent is
// never woken; CI saw it as an origin that never woke.
func TestASleepingAgentIsNeverTypedInto(t *testing.T) {
	fakeClaude(t)
	s := sleepyServer(t, "")
	b, _ := s.NewWorkspace("email")
	_, to, err := s.NewTab(b, "b", shell("cat"))
	if err != nil {
		t.Fatal(err)
	}
	state(t, s, to, detect.StateIdle)
	from := asleepAgent(t, s, "billing")
	state(t, s, from, detect.StateIdle) // its Stop hook, late
	if s.relayIdle(from) {
		t.Error("a sleeping agent's pane is taken for an idle agent")
	}
	s.mu.Lock()
	s.session.AddRelay(session.Relay{From: from, To: to, Text: "make /call", Reply: true,
		Stage: session.RelayAnswered, Answer: "ANSWER-42", Created: s.cfg.Now()})
	s.mu.Unlock()
	s.wakeRelays()
	waitFor(t, "the origin woken", func() bool { return screenHas(s, from, "resumed: --resume conv-7") })
}
