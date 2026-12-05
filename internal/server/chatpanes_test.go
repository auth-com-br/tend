package server

import (
	"errors"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/session"
)

func chatPane(t *testing.T) (*Server, session.PaneID) {
	t.Helper()
	s := persistentServer(t, "")
	ws, _ := s.NewWorkspaceIn("w", t.TempDir())
	_, pane, err := s.NewTab(ws, "t", PaneSpec{Command: []string{"/bin/sh"}})
	if err != nil {
		t.Fatal(err)
	}
	return s, pane
}

func msg(id, text string) proto.ChatMessage {
	return proto.ChatMessage{ID: id, Role: "assistant", Blocks: []proto.ChatBlock{{Type: "text", Text: text}}}
}

func read(t *testing.T, s *Server, pane session.PaneID, cursor int64, source string) proto.PaneTranscript {
	t.Helper()
	r, err := s.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(pane), Cursor: cursor, Source: source, Limit: 150})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestAChatPanesReportIsReadAsItsTranscript: what a chat pane's helper
// reports is what a window reads of the pane, with its plan, question and
// turn. If it regresses, a chat pane's window shows nothing.
func TestAChatPanesReportIsReadAsItsTranscript(t *testing.T) {
	s, pane := chatPane(t)
	q := &proto.ChatQuestion{ID: "q1", Title: "Write a.txt", Options: []proto.ChatOption{{ID: "allow-once", Name: "Yes", Kind: "allow_once"}}}
	if err := s.ChatReport(pane, proto.ChatReport{Reset: true, Agent: "claude", Messages: []proto.ChatMessage{msg("a", "hi")},
		Plan: []proto.ChatPlanEntry{{Content: "step"}}, Question: q, Working: true}); err != nil {
		t.Fatal(err)
	}
	r := read(t, s, pane, 0, "")
	if !r.Available || r.Agent != "claude" || len(r.Messages) != 1 || r.Messages[0].ID != "a" || !r.Reset ||
		len(r.Plan) != 1 || r.Question == nil || r.Question.ID != "q1" || !r.Working || r.Source == "" {
		t.Fatalf("read %+v", r)
	}
}

// TestOnlyWhatChangedSinceTheCursorIsRead: after a first read, a window
// reads only the messages reported since — a message whose text grew comes
// back whole, once, under its id. If it regresses, every chunk of a
// streamed answer resends the whole chat, or repeats the message.
func TestOnlyWhatChangedSinceTheCursorIsRead(t *testing.T) {
	s, pane := chatPane(t)
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true, Messages: []proto.ChatMessage{msg("a", "one"), msg("b", "t")}})
	first := read(t, s, pane, 0, "")
	_ = s.ChatReport(pane, proto.ChatReport{Messages: []proto.ChatMessage{msg("b", "two")}})
	next := read(t, s, pane, first.Cursor, first.Source)
	if next.Reset || len(next.Messages) != 1 || next.Messages[0].ID != "b" || next.Messages[0].Blocks[0].Text != "two" {
		t.Fatalf("next %+v", next)
	}
	if again := read(t, s, pane, next.Cursor, next.Source); len(again.Messages) != 0 {
		t.Errorf("read again with nothing new: %+v", again.Messages)
	}
}

// TestAResetReportStartsOver: a helper that reports everything again (it
// reconnected after a handoff) replaces the chat, and a window reading from
// before is told to start over. If it regresses, the chat shows every
// message twice after a handoff.
func TestAResetReportStartsOver(t *testing.T) {
	s, pane := chatPane(t)
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true, Messages: []proto.ChatMessage{msg("a", "one")}})
	first := read(t, s, pane, 0, "")
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true, Messages: []proto.ChatMessage{msg("a", "one"), msg("b", "two")}})
	next := read(t, s, pane, first.Cursor, first.Source)
	if !next.Reset || len(next.Messages) != 2 || next.Source == first.Source {
		t.Fatalf("next %+v", next)
	}
}

// TestAnInputWaitsForTheHelper: what a window sends is kept until the
// helper takes it, and taken once. If it regresses, a message sent while
// the helper reconnects is lost, or sent to the agent twice.
func TestAnInputWaitsForTheHelper(t *testing.T) {
	s, pane := chatPane(t)
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true})
	if err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	in := s.ChatTake(pane)
	if len(in) != 1 || in[0].Kind != "prompt" || in[0].Text != "hello" {
		t.Fatalf("took %+v", in)
	}
	if again := s.ChatTake(pane); len(again) != 0 {
		t.Errorf("taken twice: %+v", again)
	}
}

// TestAQuestionIsAnsweredOnce: the pending question is answered once; a
// second answer — another window, or a click after Stop — is refused, as is
// an answer to a question that is not the one waiting. If it regresses, the
// agent is sent two answers to one request.
func TestAQuestionIsAnsweredOnce(t *testing.T) {
	s, pane := chatPane(t)
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true, Question: &proto.ChatQuestion{ID: "q1", Options: []proto.ChatOption{{ID: "allow-once"}}}})
	if err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Question: "q0", Option: "allow-once"}); !errors.Is(err, ErrNoSuchQuestion) {
		t.Errorf("an answer to another question: %v", err)
	}
	if err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Question: "q1", Option: "allow-once"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Question: "q1", Option: "allow-once"}); !errors.Is(err, ErrNoSuchQuestion) {
		t.Errorf("a second answer: %v", err)
	}
	in := s.ChatTake(pane)
	if len(in) != 1 || in[0].Kind != "answer" || in[0].Question != "q1" || in[0].Option != "allow-once" {
		t.Errorf("took %+v", in)
	}
	if r := read(t, s, pane, 0, ""); r.Question != nil {
		t.Errorf("the answered question still shows: %+v", r.Question)
	}
}

// TestSendingToATerminalPaneIsRefused: a pane that no helper has reported
// for is not a chat pane. If it regresses, a window's message vanishes
// into a queue nobody takes.
func TestSendingToATerminalPaneIsRefused(t *testing.T) {
	s, pane := chatPane(t)
	if err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Text: "x"}); !errors.Is(err, ErrNotAChat) {
		t.Errorf("got %v", err)
	}
}

// TestAChatPaneIsMarkedInTheSnapshot: a window learns which panes are chat
// panes from the session's snapshot. If it regresses, a chat pane opens on
// its helper's log instead of its chat.
func TestAChatPaneIsMarkedInTheSnapshot(t *testing.T) {
	s, pane := chatPane(t)
	marked := func() bool {
		for _, p := range s.Snapshot().Panes {
			if p.ID == uint64(pane) {
				return p.Chat
			}
		}
		return false
	}
	if marked() {
		t.Fatal("a terminal pane marked as a chat")
	}
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true})
	if !marked() {
		t.Error("a chat pane not marked")
	}
}

// TestAnEndedChatRefusesInput: once the helper says its agent has ended,
// what a window says is refused, and the transcript says it ended. If it
// regresses, prompts written to a chat whose agent is gone queue for ever
// and are lost without a word.
func TestAnEndedChatRefusesInput(t *testing.T) {
	s, pane := chatPane(t)
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true, Ended: true})
	if err := s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Text: "hello"}); !errors.Is(err, ErrChatEnded) {
		t.Errorf("sent to an ended chat: %v", err)
	}
	if tr, ok := s.chatTranscript(proto.PaneTranscriptParams{Pane: uint64(pane)}, 150); !ok || !tr.Ended {
		t.Errorf("transcript %+v", tr)
	}
}

// TestChatInputsAreBounded: inputs nobody takes stop being kept past a
// bound. If it regresses, a helper that stopped taking lets windows grow
// the server's memory without end.
func TestChatInputsAreBounded(t *testing.T) {
	s, pane := chatPane(t)
	_ = s.ChatReport(pane, proto.ChatReport{Reset: true})
	var err error
	for i := 0; i <= maxChatInputs && err == nil; i++ {
		err = s.ChatSend(proto.PaneChatSendParams{Pane: uint64(pane), Text: "x"})
	}
	if !errors.Is(err, ErrChatBusy) {
		t.Errorf("the queue took more than %d: %v", maxChatInputs, err)
	}
}

// TestAChatsSourceIsTheServers: the transcript's Source differs between
// two servers at the same epoch. If it regresses, a window that reconnects
// after a handoff keeps its cursor into the old server's chat and misses
// what the new one was told at revisions under it.
func TestAChatsSourceIsTheServers(t *testing.T) {
	s1, p1 := chatPane(t)
	s2, p2 := chatPane(t)
	_ = s1.ChatReport(p1, proto.ChatReport{Reset: true})
	_ = s2.ChatReport(p2, proto.ChatReport{Reset: true})
	a, _ := s1.chatTranscript(proto.PaneTranscriptParams{Pane: uint64(p1)}, 150)
	b, _ := s2.chatTranscript(proto.PaneTranscriptParams{Pane: uint64(p2)}, 150)
	if a.Source == b.Source {
		t.Errorf("both servers say %q", a.Source)
	}
}
