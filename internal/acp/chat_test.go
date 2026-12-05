package acp

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

func update(t *testing.T, c *Chat, u string) {
	t.Helper()
	c.Update(json.RawMessage(u))
}

func chunk(kind, text string) string {
	b, _ := json.Marshal(map[string]any{"sessionUpdate": kind, "content": map[string]string{"type": "text", "text": text}})
	return string(b)
}

func report(t *testing.T, c *Chat, all bool) proto.ChatReport {
	t.Helper()
	r, ok := c.Report(all)
	if !ok {
		t.Fatal("nothing to report")
	}
	return r
}

// TestTheCapturedExchangeBecomesAChat: the updates the real
// claude-agent-acp sent while writing a file (testdata, captured on
// 2026-12-05) become the user's words, one Write call that completed with
// its diff and result, and the answer. If it regresses, the chat of a real
// agent shows nothing, or a call stuck as pending after it ran.
func TestTheCapturedExchangeBecomesAChat(t *testing.T) {
	f, err := os.Open("testdata/claude-write.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := NewChat()
	c.User("Crie o arquivo oi.txt")
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m struct {
			Method string `json:"method"`
			Params struct {
				Update json.RawMessage `json:"update"`
			} `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Method == "session/update" {
			c.Update(m.Params.Update)
		}
	}
	r := report(t, c, true)
	if len(r.Messages) != 2 || r.Messages[0].Role != "user" || r.Messages[1].Role != "assistant" {
		t.Fatalf("messages %+v", r.Messages)
	}
	b := r.Messages[1].Blocks
	if len(b) != 3 || b[0].Type != "tool-use" || b[1].Type != "tool-result" || b[2].Type != "text" {
		t.Fatalf("blocks %+v", b)
	}
	if b[0].Tool != "Write oi.txt" || b[0].Status != "completed" || !strings.Contains(b[0].Input, `"file_path":"/work/oi.txt"`) {
		t.Errorf("call %+v", b[0])
	}
	if b[1].CallID != b[0].CallID || !strings.HasPrefix(b[1].Text, "File created successfully") ||
		b[1].Patch == nil || b[1].Patch.File != "/work/oi.txt" || len(b[1].Patch.Hunks) != 1 ||
		strings.Join(b[1].Patch.Hunks[0].Lines, "|") != "+oi do acp" {
		t.Errorf("result %+v patch %+v", b[1], b[1].Patch)
	}
	if b[2].Text != "pronto" {
		t.Errorf("answer %q", b[2].Text)
	}
}

// TestChunksGrowOneMessage: the chunks of an answer grow one message, and a
// report taken between them carries that message again, whole, with the
// same id. If it regresses, the window shows each chunk as its own message.
func TestChunksGrowOneMessage(t *testing.T) {
	c := NewChat()
	c.User("hi")
	update(t, c, chunk("agent_message_chunk", "a"))
	first := report(t, c, false)
	update(t, c, chunk("agent_message_chunk", "b"))
	update(t, c, chunk("agent_message_chunk", "c"))
	second := report(t, c, false)
	if len(second.Messages) != 1 || second.Messages[0].ID != first.Messages[len(first.Messages)-1].ID {
		t.Fatalf("first %+v second %+v", first.Messages, second.Messages)
	}
	if b := second.Messages[0].Blocks; len(b) != 1 || b[0].Text != "abc" {
		t.Errorf("blocks %+v", b)
	}
}

// TestThinkingThenTextAreTwoBlocks: thought and answer chunks are kept
// apart, so the thinking can be folded away. If it regresses, the thinking
// reads as the answer.
func TestThinkingThenTextAreTwoBlocks(t *testing.T) {
	c := NewChat()
	update(t, c, chunk("agent_thought_chunk", "hmm"))
	update(t, c, chunk("agent_thought_chunk", "…"))
	update(t, c, chunk("agent_message_chunk", "yes"))
	r := report(t, c, true)
	if len(r.Messages) != 1 {
		t.Fatalf("messages %+v", r.Messages)
	}
	b := r.Messages[0].Blocks
	if len(b) != 2 || b[0].Type != "thinking" || b[0].Text != "hmm…" || b[1].Type != "text" || b[1].Text != "yes" {
		t.Errorf("blocks %+v", b)
	}
}

// TestAPlanReplacesThePlan: each plan the agent sends is the whole plan.
// If it regresses, finished steps pile up beside their newer selves.
func TestAPlanReplacesThePlan(t *testing.T) {
	c := NewChat()
	update(t, c, `{"sessionUpdate":"plan","entries":[{"content":"a","priority":"high","status":"pending"},{"content":"b","priority":"low","status":"pending"}]}`)
	update(t, c, `{"sessionUpdate":"plan","entries":[{"content":"a","priority":"high","status":"completed"}]}`)
	r := report(t, c, false)
	if len(r.Plan) != 1 || r.Plan[0].Status != "completed" {
		t.Errorf("plan %+v", r.Plan)
	}
}

// TestReportCarriesOnlyWhatChanged: a report after another carries only
// the messages that changed since, and there is none when nothing did. If
// it regresses, every chunk of a streamed answer resends the whole
// conversation.
func TestReportCarriesOnlyWhatChanged(t *testing.T) {
	c := NewChat()
	c.User("one")
	c.User("two")
	report(t, c, false)
	if _, ok := c.Report(false); ok {
		t.Error("a report with nothing new")
	}
	update(t, c, chunk("agent_message_chunk", "x"))
	r := report(t, c, false)
	if len(r.Messages) != 1 || r.Messages[0].Role != "assistant" || r.Reset {
		t.Errorf("report %+v", r)
	}
	all := report(t, c, true)
	if !all.Reset || len(all.Messages) != 3 {
		t.Errorf("whole report %+v", all)
	}
}

// TestAnUnknownUpdateIsIgnored: an update of a kind this build does not
// know changes nothing. If it regresses, a newer adapter breaks the chat.
func TestAnUnknownUpdateIsIgnored(t *testing.T) {
	c := NewChat()
	update(t, c, `{"sessionUpdate":"something_new","x":1}`)
	update(t, c, `not json`)
	if _, ok := c.Report(false); ok {
		t.Error("an unknown update changed the chat")
	}
}

// TestToolOutputIsClipped: a tool's output is kept to 4000 bytes and its
// input to 400, as phase 1's transcript is. If it regresses, one large
// Read makes every refresh of the window carry megabytes.
func TestToolOutputIsClipped(t *testing.T) {
	c := NewChat()
	long := strings.Repeat("x", 5000)
	b, _ := json.Marshal(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t", "title": "Read", "status": "in_progress", "rawInput": map[string]string{"path": long}})
	c.Update(b)
	b, _ = json.Marshal(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t", "status": "completed", "content": []any{map[string]any{"type": "content", "content": map[string]string{"type": "text", "text": long}}}})
	c.Update(b)
	r := report(t, c, true)
	blocks := r.Messages[0].Blocks
	if len(blocks[0].Input) > 400+len("…") || len(blocks[1].Text) > 4000+len("…") {
		t.Errorf("input %d, output %d", len(blocks[0].Input), len(blocks[1].Text))
	}
}

// TestAFailedCallIsAnError: a call that failed has its result marked as an
// error. If it regresses, a failed command reads as a success.
func TestAFailedCallIsAnError(t *testing.T) {
	c := NewChat()
	update(t, c, `{"sessionUpdate":"tool_call","toolCallId":"t","title":"Bash","status":"in_progress"}`)
	update(t, c, `{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"failed","rawOutput":"exit 1"}`)
	b := report(t, c, true).Messages[0].Blocks
	if b[0].Status != "failed" || len(b) != 2 || !b[1].IsError || b[1].Text != "exit 1" {
		t.Errorf("blocks %+v", b)
	}
}

// TestADiffBecomesHunks: an edit's old and new text become hunks with
// their context, and a new file is all additions. If it regresses, the
// chat's diff card shows the whole file, or nothing.
func TestADiffBecomesHunks(t *testing.T) {
	p := Diff("a.go", "a\nb\nc\n", "a\nB\nc\n")
	if len(p.Hunks) != 1 || strings.Join(p.Hunks[0].Lines, "|") != " a|-b|+B| c" || p.Hunks[0].OldStart != 1 {
		t.Errorf("hunks %+v", p.Hunks)
	}
	p = Diff("n.txt", "", "x\ny")
	if len(p.Hunks) != 1 || strings.Join(p.Hunks[0].Lines, "|") != "+x|+y" {
		t.Errorf("new file %+v", p.Hunks)
	}
	far := strings.Repeat("l\n", 20)
	p = Diff("f", "x\n"+far+"y\n", "X\n"+far+"Y\n")
	if len(p.Hunks) != 2 {
		t.Errorf("two changes far apart: %d hunks", len(p.Hunks))
	}
}

// TestSaidIsTheTurnsAnswer: Said is the text of the answer being given,
// without its thinking, for the pane's plain log. If it regresses, the log
// that the TUI shows of a chat pane is empty, or full of thinking.
func TestSaidIsTheTurnsAnswer(t *testing.T) {
	c := NewChat()
	c.User("q")
	update(t, c, chunk("agent_thought_chunk", "hmm"))
	update(t, c, chunk("agent_message_chunk", "one "))
	update(t, c, `{"sessionUpdate":"tool_call","toolCallId":"t","title":"Bash","status":"completed"}`)
	update(t, c, chunk("agent_message_chunk", "two"))
	if s := c.Said(); s != "one \ntwo" {
		t.Errorf("said %q", s)
	}
	c.User("next")
	if s := c.Said(); s != "" {
		t.Errorf("a new turn has said %q", s)
	}
}

// TestAnEndIsReported: the chat's end — the agent gone — is in the next
// report, and in every whole one after. If it regresses, a window goes on
// offering to write to an agent that is not there.
func TestAnEndIsReported(t *testing.T) {
	c := NewChat()
	report(t, c, true)
	c.End()
	if r := report(t, c, false); !r.Ended {
		t.Errorf("report %+v", r)
	}
	if r := report(t, c, true); !r.Ended {
		t.Errorf("whole report %+v", r)
	}
}
