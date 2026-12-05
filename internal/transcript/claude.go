// Package transcript reads the conversations agents write to disk as the
// chat view's messages. It is not herdr's: herdr has no chat view. It ports
// Orca's native chat transcript decoding (src/main/native-chat/
// transcript-line-decoders-claude.ts and transcript-record-blocks.ts), where
// the terminal stays the source of truth and the chat is read beside it.
//
// The formats are the agents' own and undocumented, so everything is read
// loosely: a line that does not parse, or is not part of the conversation,
// is left out rather than refused.
package transcript

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/auth-com-br/tend/internal/proto"
)

// The limits on what a message carries, so one Read of a big file or one
// large Write does not make every refresh of the window carry megabytes.
// The patch limits are Orca's.
const (
	maxInput     = 400
	maxResult    = 4000
	maxHunks     = 40
	maxHunkLines = 400
)

// interrupted is the note an interruption leaves, Orca's wording.
const interrupted = "Conversation interrupted"

// claudeLine is the part of a Claude Code line the chat reads.
type claudeLine struct {
	Type                 string          `json:"type"`
	UUID                 string          `json:"uuid"`
	Timestamp            string          `json:"timestamp"`
	IsMeta               bool            `json:"isMeta"`
	IsSynthetic          bool            `json:"isSynthetic"`
	IsCompactSummary     bool            `json:"isCompactSummary"`
	InterruptedMessageID string          `json:"interruptedMessageId"`
	ToolUseResult        json.RawMessage `json:"toolUseResult"`
	Message              struct {
		ID      string          `json:"id"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// claudeBlock is one item of a message's content.
type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// DecodeClaude reads one line of a Claude Code conversation. fallbackID
// names the message when the line carries no id of its own; the caller
// gives one unique to the line. It reports false for a line that is not a
// message of the conversation.
func DecodeClaude(line []byte, fallbackID string) (proto.ChatMessage, bool) {
	var l claudeLine
	if json.Unmarshal(line, &l) != nil || (l.Type != "user" && l.Type != "assistant") {
		return proto.ChatMessage{}, false
	}
	m := proto.ChatMessage{ID: l.UUID, Time: millis(l.Timestamp)}
	if m.ID == "" {
		m.ID = l.Message.ID
	}
	if m.ID == "" {
		m.ID = fallbackID
	}
	if l.Type == "user" && l.InterruptedMessageID != "" {
		// Claude's injected notice, not the user's words: a quiet note.
		m.Role, m.Blocks = "system", []proto.ChatBlock{{Type: "text", Text: interrupted}}
		return m, true
	}
	blocks, thinking := claudeBlocks(l.Message.Content)
	if patch := claudePatch(l.ToolUseResult); patch != nil {
		for i := range blocks {
			if blocks[i].Type == "tool-result" {
				blocks[i].Patch = patch
				break
			}
		}
	}
	if l.Type == "user" && (l.IsMeta || l.IsSynthetic || l.IsCompactSummary) {
		// A turn Claude made up (a command's output, a summary) is not the
		// user's; a tool's result inside one is genuine output and stays.
		kept := blocks[:0]
		for _, b := range blocks {
			if b.Type == "tool-result" {
				kept = append(kept, b)
			}
		}
		blocks = kept
	}
	if len(blocks) == 0 {
		return proto.ChatMessage{}, false
	}
	m.Blocks = blocks
	switch {
	case l.Type == "assistant" && thinking == len(blocks):
		m.Role = "reasoning"
	case l.Type == "assistant":
		m.Role = "assistant"
	case allResults(blocks):
		m.Role = "tool"
	default:
		m.Role = "user"
	}
	return m, true
}

// claudeBlocks reads a message's content, a string or a list of blocks, and
// counts the thinking blocks among them.
func claudeBlocks(raw json.RawMessage) (out []proto.ChatBlock, thinking int) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if strings.TrimSpace(s) != "" {
			out = append(out, proto.ChatBlock{Type: "text", Text: s})
		}
		return out, 0
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, 0
	}
	for _, it := range items {
		if json.Unmarshal(it, &s) == nil {
			if strings.TrimSpace(s) != "" {
				out = append(out, proto.ChatBlock{Type: "text", Text: s})
			}
			continue
		}
		var b claudeBlock
		if json.Unmarshal(it, &b) != nil {
			continue
		}
		switch b.Type {
		case "text":
			if b.Text != "" {
				out = append(out, proto.ChatBlock{Type: "text", Text: b.Text})
			}
		case "thinking":
			text := b.Thinking
			if text == "" {
				text = b.Text
			}
			if text != "" {
				// Its own kind, unlike Orca's (which marks only a message that
				// is all reasoning): the window folds it wherever it is, so the
				// thinking before an answer does not read as the answer.
				out = append(out, proto.ChatBlock{Type: "thinking", Text: text})
				thinking++
			}
		case "tool_use":
			name := b.Name
			if name == "" {
				name = "tool"
			}
			out = append(out, proto.ChatBlock{Type: "tool-use", Tool: name, CallID: b.ID, Input: clip(compact(b.Input), maxInput)})
		case "tool_result":
			out = append(out, proto.ChatBlock{Type: "tool-result", CallID: b.ToolUseID,
				Text: clip(resultText(b.Content), maxResult), IsError: b.IsError})
		}
	}
	return out, thinking
}

// resultText is a tool result's content as one text: a string, or the
// texts of a list of parts, one per line.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var out []string
	for _, p := range parts {
		if json.Unmarshal(p, &s) == nil {
			out = append(out, s)
			continue
		}
		var b struct {
			Text    string `json:"text"`
			Content string `json:"content"`
		}
		if json.Unmarshal(p, &b) == nil {
			if b.Text != "" {
				out = append(out, b.Text)
			} else if b.Content != "" {
				out = append(out, b.Content)
			}
		}
	}
	return strings.Join(out, "\n")
}

// claudePatch is the hunks an edit's result carries: Claude reports an edit
// as a pair of snippets on the call, which cannot place it in the file, and
// the hunks it resolved against the real file on the result.
func claudePatch(raw json.RawMessage) *proto.ChatPatch {
	if len(raw) == 0 {
		return nil
	}
	var r struct {
		FilePath        string `json:"filePath"`
		StructuredPatch []struct {
			OldStart *int     `json:"oldStart"`
			OldLines int      `json:"oldLines"`
			NewStart *int     `json:"newStart"`
			NewLines int      `json:"newLines"`
			Lines    []string `json:"lines"`
		} `json:"structuredPatch"`
	}
	if json.Unmarshal(raw, &r) != nil || len(r.StructuredPatch) == 0 {
		return nil
	}
	p := &proto.ChatPatch{File: r.FilePath}
	for _, h := range r.StructuredPatch {
		if len(p.Hunks) == maxHunks {
			break
		}
		if h.OldStart == nil || h.NewStart == nil || h.Lines == nil {
			continue
		}
		lines := h.Lines
		if len(lines) > maxHunkLines {
			lines = lines[:maxHunkLines]
		}
		p.Hunks = append(p.Hunks, proto.ChatHunk{OldStart: *h.OldStart, OldLines: h.OldLines,
			NewStart: *h.NewStart, NewLines: h.NewLines, Lines: lines})
	}
	if len(p.Hunks) == 0 {
		return nil
	}
	return p
}

func allResults(blocks []proto.ChatBlock) bool {
	for _, b := range blocks {
		if b.Type != "tool-result" {
			return false
		}
	}
	return true
}

// compact is JSON without its spaces, "" for none.
func compact(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return string(raw)
	}
	return b.String()
}

// clip cuts s to n bytes on a rune boundary, marking the cut.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// millis is an RFC 3339 time in Unix milliseconds, 0 when it is not one.
func millis(s string) int64 {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}
