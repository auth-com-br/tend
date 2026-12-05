package transcript

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

// TestClaudeLinesBecomeChatMessages: each kind of line Claude Code writes to
// its conversation file becomes the message the chat draws, and the lines
// that are not the conversation are left out. If it regresses, the chat view
// shows Claude's injected notes as the user's words, loses tool calls or
// their results, or breaks on a line it does not know.
func TestClaudeLinesBecomeChatMessages(t *testing.T) {
	for _, c := range []struct {
		name string
		line string
		want *proto.ChatMessage
	}{
		{"user text", `{"type":"user","uuid":"u1","timestamp":"2026-12-05T10:00:00.000Z","message":{"role":"user","content":"fix the bug"}}`,
			&proto.ChatMessage{ID: "u1", Role: "user", Time: 1796464800000, Blocks: []proto.ChatBlock{{Type: "text", Text: "fix the bug"}}}},
		{"assistant thinking, text and a tool", `{"type":"assistant","uuid":"a1","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"Looking."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}]}}`,
			&proto.ChatMessage{ID: "a1", Role: "assistant", Blocks: []proto.ChatBlock{
				{Type: "thinking", Text: "hmm"}, {Type: "text", Text: "Looking."},
				{Type: "tool-use", Tool: "Bash", CallID: "t1", Input: `{"command":"ls"}`}}}},
		{"only thinking", `{"type":"assistant","uuid":"a2","message":{"content":[{"type":"thinking","thinking":"pondering"}]}}`,
			&proto.ChatMessage{ID: "a2", Role: "reasoning", Blocks: []proto.ChatBlock{{Type: "thinking", Text: "pondering"}}}},
		{"a tool's result", `{"type":"user","uuid":"r1","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"a"},{"type":"text","text":"b"}],"is_error":true}]}}`,
			&proto.ChatMessage{ID: "r1", Role: "tool", Blocks: []proto.ChatBlock{{Type: "tool-result", CallID: "t1", Text: "a\nb", IsError: true}}}},
		{"an edit's hunks", `{"type":"user","uuid":"r2","toolUseResult":{"filePath":"/p/a.go","structuredPatch":[{"oldStart":3,"oldLines":1,"newStart":3,"newLines":1,"lines":["-x","+y"]}]},"message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"ok"}]}}`,
			&proto.ChatMessage{ID: "r2", Role: "tool", Blocks: []proto.ChatBlock{{Type: "tool-result", CallID: "t2", Text: "ok",
				Patch: &proto.ChatPatch{File: "/p/a.go", Hunks: []proto.ChatHunk{{OldStart: 3, OldLines: 1, NewStart: 3, NewLines: 1, Lines: []string{"-x", "+y"}}}}}}}},
		{"an injected note", `{"type":"user","uuid":"m1","isMeta":true,"message":{"content":"<command-name>/clear</command-name>"}}`, nil},
		{"an injected turn keeps its results", `{"type":"user","uuid":"m2","isMeta":true,"message":{"content":[{"type":"text","text":"note"},{"type":"tool_result","tool_use_id":"t3","content":"done"}]}}`,
			&proto.ChatMessage{ID: "m2", Role: "tool", Blocks: []proto.ChatBlock{{Type: "tool-result", CallID: "t3", Text: "done"}}}},
		{"an interruption", `{"type":"user","uuid":"i1","interruptedMessageId":"a9","message":{"content":"[Request interrupted by user]"}}`,
			&proto.ChatMessage{ID: "i1", Role: "system", Blocks: []proto.ChatBlock{{Type: "text", Text: "Conversation interrupted"}}}},
		{"a summary line", `{"type":"summary","summary":"x","leafUuid":"a1"}`, nil},
		{"not JSON", `{"type":"user",`, nil},
		{"empty content", `{"type":"assistant","uuid":"e1","message":{"content":[]}}`, nil},
		{"no uuid", `{"type":"user","message":{"content":"hi"}}`,
			&proto.ChatMessage{ID: "fb", Role: "user", Blocks: []proto.ChatBlock{{Type: "text", Text: "hi"}}}},
	} {
		got, ok := DecodeClaude([]byte(c.line), "fb")
		if c.want == nil {
			if ok {
				t.Errorf("%s: decoded %+v, want it left out", c.name, got)
			}
			continue
		}
		if !ok {
			t.Errorf("%s: left out, want %+v", c.name, *c.want)
			continue
		}
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(*c.want)
		if string(g) != string(w) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, g, w)
		}
	}
}

// TestAToolInputIsSummarisedAndResultsClipped: what the chat carries of a
// tool call is bounded — the input to 400 bytes, the result to 4000, an
// edit to 40 hunks of 400 lines. If it regresses, one Read of a large file
// or one big Write makes every refresh of the window carry megabytes.
func TestAToolInputIsSummarisedAndResultsClipped(t *testing.T) {
	long := strings.Repeat("x", 5000)
	use := fmt.Sprintf(`{"type":"assistant","uuid":"a","message":{"content":[{"type":"tool_use","id":"t","name":"Write","input":{"content":%q}}]}}`, long)
	m, ok := DecodeClaude([]byte(use), "f")
	if !ok || len(m.Blocks[0].Input) > 400+len("…") || !strings.HasSuffix(m.Blocks[0].Input, "…") {
		t.Errorf("input kept %d bytes", len(m.Blocks[0].Input))
	}
	var hunks []string
	for i := 0; i < 41; i++ {
		hunks = append(hunks, fmt.Sprintf(`{"oldStart":%d,"oldLines":1,"newStart":%d,"newLines":1,"lines":[%s]}`,
			i, i, strings.TrimSuffix(strings.Repeat(`"+l",`, 401), ",")))
	}
	res := fmt.Sprintf(`{"type":"user","uuid":"r","toolUseResult":{"structuredPatch":[%s]},"message":{"content":[{"type":"tool_result","tool_use_id":"t","content":%q}]}}`,
		strings.Join(hunks, ","), long)
	m, ok = DecodeClaude([]byte(res), "f")
	if !ok {
		t.Fatal("the result was left out")
	}
	b := m.Blocks[0]
	if len(b.Text) > 4000+len("…") {
		t.Errorf("result kept %d bytes", len(b.Text))
	}
	if b.Patch == nil || len(b.Patch.Hunks) != 40 || len(b.Patch.Hunks[0].Lines) != 400 {
		t.Errorf("patch not bounded: %+v", b.Patch != nil)
	}
}
