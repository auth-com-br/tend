package server

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/agent"
	"github.com/auth-com-br/tend/internal/detect"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/session"
)

// relayPair is a server with two agent panes in two spaces, "billing" and
// "email", each a cat that echoes what is typed into it; email's answers
// one line with ANSWER-42 after its first line.
func relayPair(t *testing.T, s *Server) (from, to session.PaneID) {
	t.Helper()
	a, _ := s.NewWorkspace("billing")
	b, _ := s.NewWorkspace("email")
	_, from, err := s.NewTab(a, "a", shell("cat"))
	if err != nil {
		t.Fatal(err)
	}
	_, to, err = s.NewTab(b, "b", shell("read l; echo ANSWER-42; cat"))
	if err != nil {
		t.Fatal(err)
	}
	state(t, s, from, detect.StateIdle)
	state(t, s, to, detect.StateIdle)
	return from, to
}

var reportSeq sync.Map

// screenHasFlat is screenHas over the screen's lines joined: a long line
// typed into a pane wraps at its width.
func screenHasFlat(s *Server, id session.PaneID, want string) bool {
	text, _ := s.RecentText(id, 0)
	return strings.Contains(strings.ReplaceAll(text, "\n", ""), want)
}

// state reports an agent's state as its hook would.
func state(t *testing.T, s *Server, pane session.PaneID, st detect.State) {
	t.Helper()
	v, _ := reportSeq.LoadOrStore(pane, new(uint64))
	n := v.(*uint64)
	*n++
	seq := *n
	if _, err := s.ReportAgent(pane, agent.Report{Source: "test", Agent: "claude", State: st, Seq: &seq}); err != nil {
		t.Fatal(err)
	}
}

// stays checks that want does not appear on a pane for a moment.
func stays(t *testing.T, s *Server, pane session.PaneID, want, why string) {
	t.Helper()
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		if screenHas(s, pane, want) {
			t.Fatalf("%s: %q reached the pane", why, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func send(t *testing.T, s *Server, from, to session.PaneID, text string, reply bool) proto.RelaySent {
	t.Helper()
	r, err := s.SendToAgent(proto.RelaySendParams{From: uint64(from), To: uint64(to), Text: text, Reply: reply})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestARequestIsTypedIntoAFreeAgent: a request to an idle agent is typed
// into it, headed by where it came from, and not into the origin. If it
// regresses, F2's Enter does nothing, or types into the wrong pane.
func TestARequestIsTypedIntoAFreeAgent(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	if r := send(t, s, from, to, "make /call", false); r.Queued {
		t.Error("an idle agent's request was queued")
	}
	waitFor(t, "the request in the target", func() bool { return screenHas(s, to, "[from claude in billing, request #1] make /call") })
	stays(t, s, from, "make /call", "the origin")
	if _, err := s.SendToAgent(proto.RelaySendParams{From: uint64(from), To: uint64(from), Text: "x"}); !errors.Is(err, ErrSameAgent) {
		t.Errorf("a request to oneself: %v", err)
	}
}

// TestARequestWaitsForABusyAgent: a request to an agent that is working,
// or asking its person something, waits until it is free. If it regresses,
// the request's Enter answers a permission prompt in the other agent.
func TestARequestWaitsForABusyAgent(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	state(t, s, to, detect.StateBlocked)
	if r := send(t, s, from, to, "make /call", false); !r.Queued {
		t.Error("a busy agent's request was not said to wait")
	}
	stays(t, s, to, "make /call", "a blocked agent")
	state(t, s, to, detect.StateWorking)
	stays(t, s, to, "make /call", "a working agent")
	state(t, s, to, detect.StateIdle)
	waitFor(t, "the request once free", func() bool { return screenHas(s, to, "make /call") })
}

// TestTheAnswerComesBackToTheOrigin: with the answer asked for, when the
// target has worked on the request and stopped, what it said is typed into
// the origin. If it regresses, Ctrl+Enter is Enter.
func TestTheAnswerComesBackToTheOrigin(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	send(t, s, from, to, "make /call", true)
	waitFor(t, "the request", func() bool { return screenHas(s, to, "ANSWER-42") })
	state(t, s, to, detect.StateWorking)
	state(t, s, to, detect.StateIdle)
	waitFor(t, "the answer in the origin", func() bool {
		return screenHasFlat(s, from, "[answer from claude in email, to request #1 sent from here: “make /call”]") && screenHas(s, from, "ANSWER-42")
	})
	waitFor(t, "the relay gone", func() bool { return len(s.relays()) == 0 })
}

// TestTheAnswerWaitsForABusyOrigin: an answer is not typed into an origin
// that is working. If it regresses, the answer lands in the middle of the
// origin agent's turn.
func TestTheAnswerWaitsForABusyOrigin(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	send(t, s, from, to, "make /call", true)
	waitFor(t, "the request", func() bool { return screenHas(s, to, "ANSWER-42") })
	state(t, s, from, detect.StateWorking)
	state(t, s, to, detect.StateWorking)
	state(t, s, to, detect.StateIdle)
	stays(t, s, from, "[answer from", "a working origin")
	state(t, s, from, detect.StateIdle)
	waitFor(t, "the answer once free", func() bool {
		return screenHasFlat(s, from, "[answer from claude in email, to request #1 sent from here: “make /call”]")
	})
}

// TestAnAnswerIsFromTheRequestsTurn: a target that was working when the
// request was made answers it only after a turn begun after it was typed.
// If it regresses, the end of an earlier turn comes back as the answer.
func TestAnAnswerIsFromTheRequestsTurn(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	state(t, s, to, detect.StateWorking)
	send(t, s, from, to, "make /call", true)
	state(t, s, to, detect.StateIdle) // the earlier turn ends; the request is typed now
	waitFor(t, "the request", func() bool { return screenHas(s, to, "ANSWER-42") })
	stays(t, s, from, "[answer from", "the end of the earlier turn")
	state(t, s, to, detect.StateWorking)
	state(t, s, to, detect.StateIdle)
	waitFor(t, "the answer", func() bool { return screenHas(s, from, "[answer from") })
}

// TestARelayEndsWhenAPaneCloses: a relay whose target closed ends, said in
// a notification. If it regresses, a request waits for ever, or is lost
// without a word.
func TestARelayEndsWhenAPaneCloses(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	state(t, s, to, detect.StateWorking)
	sub := s.Subscribe(64)
	defer sub.Close()
	send(t, s, from, to, "make /call", true)
	if err := s.ClosePane(to); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the relay gone", func() bool { return len(s.relays()) == 0 })
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventNotify && strings.Contains(ev.Body, "make /call") {
				return
			}
		case <-deadline:
			t.Fatal("no notification of the dropped request")
		}
	}
}

// TestARelayExpires: a relay older than two hours ends, said. If it
// regresses, a request to an agent that never stops waits for ever.
func TestARelayExpires(t *testing.T) {
	var mu sync.Mutex
	now := time.Unix(1_800_000_000, 0)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	s, err := New(Config{DetectInterval: 10 * time.Millisecond, Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	from, to := relayPair(t, s)
	state(t, s, to, detect.StateWorking)
	send(t, s, from, to, "make /call", true)
	mu.Lock()
	now = now.Add(relayLife + time.Minute)
	mu.Unlock()
	s.wakeRelays()
	waitFor(t, "the relay expired", func() bool { return len(s.relays()) == 0 })
}

// TestRelaysCrossAHandoff: a relay waiting goes over to the replacement
// server and is carried on there. If it regresses, `tend handoff` — how the
// owner deploys — drops every request waiting between agents.
func TestRelaysCrossAHandoff(t *testing.T) {
	old := newServer(t)
	from, to := relayPair(t, old)
	state(t, old, to, detect.StateWorking)
	send(t, old, from, to, "make /call", false)
	h, err := old.BeginHandoff()
	if err != nil {
		t.Fatal(err)
	}
	files := h.Files
	h.Files = nil
	next, err := NewFromHandoff(handoffConfig(), h.Manifest, files, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = next.Close() })
	if err := old.CommitHandoff(h); err != nil {
		t.Fatal(err)
	}
	if r := next.relays(); len(r) != 1 || r[0].Text != "make /call" {
		t.Fatalf("the replacement has %+v", r)
	}
	reportSeq.Delete(to)
	state(t, next, to, detect.StateIdle)
	waitFor(t, "the request typed by the replacement", func() bool { return screenHas(next, to, "make /call") })
}

// TestRelaysFromTheStateFileAreDropped: a server started from the state
// file — its panes new programs — does not carry relays on. If it
// regresses, a request is typed into the new shell where the agent was.
func TestRelaysFromTheStateFileAreDropped(t *testing.T) {
	file := t.TempDir() + "/state.json"
	first := persistentServer(t, file)
	from, to := relayPair(t, first)
	state(t, first, to, detect.StateWorking)
	send(t, first, from, to, "make /call", false)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := persistentServer(t, file)
	if r := second.relays(); len(r) != 0 {
		t.Errorf("restarted with %+v", r)
	}
}

// TestAChatPaneGetsTheRequestAsAPrompt: a chat pane (tend acp) is given the
// request as a prompt, and its answer is read from its chat. If it
// regresses, the request is typed into the helper's log — a shell — and the
// answer is never found.
func TestAChatPaneGetsTheRequestAsAPrompt(t *testing.T) {
	s := newServer(t)
	from, _ := relayPair(t, s)
	ws, _ := s.NewWorkspace("chat")
	_, chat, err := s.NewTab(ws, "c", shell("cat"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChatReport(chat, proto.ChatReport{Reset: true, Agent: "claude"}); err != nil {
		t.Fatal(err)
	}
	state(t, s, chat, detect.StateIdle)
	send(t, s, from, chat, "make /call", true)
	var got []proto.ChatInput
	waitFor(t, "the prompt", func() bool { got = append(got, s.ChatTake(chat)...); return len(got) > 0 })
	if got[0].Kind != "prompt" || got[0].Text != "[from claude in billing, request #1] make /call" {
		t.Errorf("the chat was given %+v", got)
	}
	stays(t, s, chat, "make /call", "the helper's log")
	state(t, s, chat, detect.StateWorking)
	if err := s.ChatReport(chat, proto.ChatReport{Messages: []proto.ChatMessage{userMsg("y", got[0].Text), msg("z", "CHAT-ANSWER")}}); err != nil {
		t.Fatal(err)
	}
	state(t, s, chat, detect.StateIdle)
	waitFor(t, "the chat's answer in the origin", func() bool { return screenHasFlat(s, from, "CHAT-ANSWER") })
}

// TestAnUnnamedSpaceIsCalledByItsFolder: a request from a space with no
// name of its own names it as the sidebar does, by its folder. If it
// regresses, the other agent reads "[from claude in ]" and cannot tell
// where the request came from.
func TestAnUnnamedSpaceIsCalledByItsFolder(t *testing.T) {
	s := newServer(t)
	dir := t.TempDir() + "/billing-api"
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	a, _ := s.NewWorkspaceIn("", dir)
	b, _ := s.NewWorkspace("email")
	_, from, _ := s.NewTab(a, "a", shell("cat"))
	_, to, _ := s.NewTab(b, "b", shell("cat"))
	state(t, s, from, detect.StateIdle)
	state(t, s, to, detect.StateIdle)
	send(t, s, from, to, "make /call", false)
	waitFor(t, "the request", func() bool { return screenHas(s, to, "[from claude in billing-api, request #1] make /call") })
}

func userMsg(id, text string) proto.ChatMessage {
	return proto.ChatMessage{ID: id, Role: "user", Blocks: []proto.ChatBlock{{Type: "text", Text: text}}}
}

// chatPair is relayPair's origin with a chat pane as the target, its
// conversation told by the test as the helper would.
func chatPair(t *testing.T, s *Server) (from, chat session.PaneID) {
	t.Helper()
	from, _ = relayPair(t, s)
	ws, _ := s.NewWorkspace("chat")
	_, chat, err := s.NewTab(ws, "c", shell("cat"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChatReport(chat, proto.ChatReport{Reset: true, Agent: "claude",
		Messages: []proto.ChatMessage{userMsg("a", "an earlier request"), msg("b", "EARLIER-ANSWER")}}); err != nil {
		t.Fatal(err)
	}
	state(t, s, chat, detect.StateIdle)
	return from, chat
}

// TestTheAnswerWaitsForTheConversationToBeWritten: an agent that says it
// stopped before its answer is in its conversation file — Claude Code's
// Stop hook runs before the line is written — is read again until it is.
// If it regresses, the answer brought back is the agent's screen, its
// whole interface, instead of what it said; seen with the real Claude Code,
// where the origin agent then went searching the disk for what it meant.
func TestTheAnswerWaitsForTheConversationToBeWritten(t *testing.T) {
	s := newServer(t)
	from, chat := chatPair(t, s)
	send(t, s, from, chat, "2+2", true)
	var got []proto.ChatInput
	waitFor(t, "the prompt", func() bool { got = append(got, s.ChatTake(chat)...); return len(got) > 0 })
	state(t, s, chat, detect.StateWorking)
	state(t, s, chat, detect.StateIdle)
	time.Sleep(300 * time.Millisecond)
	if err := s.ChatReport(chat, proto.ChatReport{Messages: []proto.ChatMessage{userMsg("c", got[0].Text), msg("d", "FOUR")}}); err != nil {
		t.Fatal(err)
	}
	// Headed by the request it answers: the agent it is typed into did not
	// ask it — its person did, from the box — and, seen with the real Claude
	// Code, an answer alone left it asking what the question had been.
	waitFor(t, "the answer", func() bool {
		return screenHasFlat(s, from, "[answer from claude in chat, to request #1 sent from here: “2+2”] FOUR")
	})
}

// TestAnAnswerIsNeverAnEarlierTurns: while the request is not yet in the
// conversation, the last answer there is an earlier turn's, and is not the
// request's. If it regresses, Ctrl+Enter brings back an answer to
// something else, as if it were this one's.
func TestAnAnswerIsNeverAnEarlierTurns(t *testing.T) {
	shortWait(t)
	s := newServer(t)
	from, chat := chatPair(t, s)
	sub := s.Subscribe(256)
	defer sub.Close()
	askChat(t, s, from, chat, "what is 2+2")
	state(t, s, chat, detect.StateIdle)
	notified(t, sub, "what is 2+2")
	if screenHas(s, from, "EARLIER-ANSWER") {
		t.Error("an earlier turn's answer came back as the request's")
	}
}

func toolMsg(id string) proto.ChatMessage {
	return proto.ChatMessage{ID: id, Role: "tool", Blocks: []proto.ChatBlock{{Type: "tool-result", Text: "ok"}}}
}

// shortWait makes the server wait less for a conversation to catch up.
func shortWait(t *testing.T) {
	t.Helper()
	was := relayAnswerWait
	relayAnswerWait = 700 * time.Millisecond
	t.Cleanup(func() { relayAnswerWait = was })
}

// askChat sends a request with its answer asked for to a chat pane, and
// returns the prompt the chat was given, with the target seen working.
func askChat(t *testing.T, s *Server, from, chat session.PaneID, text string) string {
	t.Helper()
	send(t, s, from, chat, text, true)
	var got []proto.ChatInput
	waitFor(t, "the prompt", func() bool { got = append(got, s.ChatTake(chat)...); return len(got) > 0 })
	state(t, s, chat, detect.StateWorking)
	return got[0].Text
}

// notified waits for a notification whose body has want.
func notified(t *testing.T, sub *Subscription, want string) {
	t.Helper()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case ev := <-sub.C:
			if ev.Kind == EventNotify && strings.Contains(ev.Body, want) {
				return
			}
		case <-deadline:
			t.Fatalf("no notification saying %q", want)
		}
	}
}

// TestAnAnswerIsTheTurnsLastMessage: an agent that said something on its
// way — "let me look at the routes" — before tools, and whose final words
// are not yet in its file when it says it stopped, is read again until they
// are. If it regresses, the origin is told "let me look at the routes" as
// the answer to its request.
func TestAnAnswerIsTheTurnsLastMessage(t *testing.T) {
	s := newServer(t)
	from, chat := chatPair(t, s)
	prompt := askChat(t, s, from, chat, "make /call")
	onTheWay := proto.ChatMessage{ID: "w", Role: "assistant", Blocks: []proto.ChatBlock{
		{Type: "text", Text: "ON-THE-WAY"}, {Type: "tool-use", Tool: "Read"}}}
	if err := s.ChatReport(chat, proto.ChatReport{Messages: []proto.ChatMessage{userMsg("q", prompt), onTheWay, toolMsg("r")}}); err != nil {
		t.Fatal(err)
	}
	state(t, s, chat, detect.StateIdle)
	time.Sleep(300 * time.Millisecond)
	if err := s.ChatReport(chat, proto.ChatReport{Messages: []proto.ChatMessage{msg("f", "FINAL-WORDS")}}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the answer", func() bool { return screenHasFlat(s, from, "FINAL-WORDS") })
	if screenHasFlat(s, from, "ON-THE-WAY") {
		t.Error("what it said on the way came back as the answer")
	}
}

// TestALongTurnsAnswerIsFound: a turn of many tool calls still has its
// request found. If it regresses, a long task — the kind one asks another
// agent for — comes back as a header with nothing after it.
func TestALongTurnsAnswerIsFound(t *testing.T) {
	s := newServer(t)
	from, chat := chatPair(t, s)
	prompt := askChat(t, s, from, chat, "make /call")
	msgs := []proto.ChatMessage{userMsg("q", prompt)}
	for i := 0; i < 120; i++ {
		msgs = append(msgs, toolMsg(fmt.Sprint("t", i)))
	}
	msgs = append(msgs, msg("f", "LONG-DONE"))
	if err := s.ChatReport(chat, proto.ChatReport{Messages: msgs}); err != nil {
		t.Fatal(err)
	}
	state(t, s, chat, detect.StateIdle)
	waitFor(t, "the answer", func() bool { return screenHasFlat(s, from, "LONG-DONE") })
}

// TestAnAnswerNotFoundIsSaidNotTyped: an agent whose conversation never
// shows an answer to the request is said in a notification, and nothing is
// typed into the origin. If it regresses, the origin gets a header with
// nothing after it, or an agent's screen as if it were its answer.
func TestAnAnswerNotFoundIsSaidNotTyped(t *testing.T) {
	shortWait(t)
	s := newServer(t)
	from, chat := chatPair(t, s)
	sub := s.Subscribe(256)
	defer sub.Close()
	askChat(t, s, from, chat, "make /call")
	state(t, s, chat, detect.StateIdle)
	notified(t, sub, "make /call")
	stays(t, s, from, "[answer from", "an answer not found")
}

// TestARepeatedRequestIsNotAnsweredByTheOldOne: a request asked before —
// the same words — is recognised by its own mark, not its words, so the
// earlier time's answer is not taken for this one's. If it regresses,
// "run the tests" sent twice brings back the first run's result.
func TestARepeatedRequestIsNotAnsweredByTheOldOne(t *testing.T) {
	shortWait(t)
	s := newServer(t)
	from, chat := chatPair(t, s)
	if err := s.ChatReport(chat, proto.ChatReport{Messages: []proto.ChatMessage{
		userMsg("o", "[from claude in billing] make /call"), msg("p", "OLD-ANSWER")}}); err != nil {
		t.Fatal(err)
	}
	sub := s.Subscribe(256)
	defer sub.Close()
	askChat(t, s, from, chat, "make /call")
	state(t, s, chat, detect.StateIdle)
	notified(t, sub, "make /call")
	if screenHasFlat(s, from, "OLD-ANSWER") {
		t.Error("the earlier time's answer came back")
	}
}

// TestAnAnswerWaitsForThePersonToStopTyping: an origin its person is typing
// into is not free, idle as its agent is. If it regresses, the answer is
// pasted into the middle of what the person is writing and sent with it.
func TestAnAnswerWaitsForThePersonToStopTyping(t *testing.T) {
	was := relayQuiet
	relayQuiet = 800 * time.Millisecond
	t.Cleanup(func() { relayQuiet = was })
	s := newServer(t)
	from, to := relayPair(t, s)
	send(t, s, from, to, "make /call", true)
	waitFor(t, "the request", func() bool { return screenHas(s, to, "ANSWER-42") })
	s.noteTyped(from)
	state(t, s, to, detect.StateWorking)
	state(t, s, to, detect.StateIdle)
	stays(t, s, from, "[answer from", "an origin being typed into")
	waitFor(t, "the answer once the person paused", func() bool { return screenHasFlat(s, from, "ANSWER-42") })
}

// TestAMissedStopIsSeenOnTheNextLook: a relay whose target stopped without
// the loop hearing it — a handoff in the middle of reading, an event
// dropped — is answered when the loop next looks. If it regresses, the
// request waits for the target's next turn, and that turn's words come back
// as its answer.
func TestAMissedStopIsSeenOnTheNextLook(t *testing.T) {
	s := newServer(t)
	from, to := relayPair(t, s)
	send(t, s, from, to, "make /call", true)
	waitFor(t, "the request", func() bool { return screenHas(s, to, "ANSWER-42") })
	s.mu.Lock()
	r := s.session.Relays()[0]
	r.Stage = session.RelayWorking // as a relay come over a handoff mid-read
	_ = s.session.SetRelay(r)
	s.mu.Unlock()
	s.wakeRelays()
	waitFor(t, "the answer", func() bool { return screenHasFlat(s, from, "ANSWER-42") })
}

// TestThePointerIsNotTyping: mouse and focus reports are not the person
// writing. If it regresses, a pointer resting over an agent that follows
// the mouse (Claude Code) keeps every answer and request from it.
func TestThePointerIsNotTyping(t *testing.T) {
	for _, in := range []string{"\x1b[<35;10;5M", "\x1b[M #!", "\x1b[I", "\x1b[O"} {
		if !pointerReport([]byte(in)) {
			t.Errorf("%q taken for typing", in)
		}
	}
	for _, in := range []string{"a", "\r", "\x1b[A", "\x1b"} {
		if pointerReport([]byte(in)) {
			t.Errorf("%q not taken for typing", in)
		}
	}
}
