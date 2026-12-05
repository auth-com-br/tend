package acp

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/auth-com-br/tend/internal/proto"
)

// The bounds of what the chat keeps, the same as phase 1's transcript
// reader's: the chat shows a conversation, it is not its archive.
const (
	maxInput    = 400
	maxOutput   = 4000
	maxMessages = 500
)

// Chat is a conversation as an ACP agent tells it, folded into the
// messages the window's chat view draws (proto.ChatMessage, the shape
// phase 1 reads from Claude Code's transcript). It is the helper's: the
// server keeps what it is told of it, so the helper can tell it again whole
// after the server is replaced.
//
// It is not safe for concurrent use; the helper holds it under its lock.
type Chat struct {
	msgs []*chatMsg
	next int
	// open is the assistant message being said, which chunks and calls go
	// into; a user message closes it.
	open *chatMsg
	// calls finds a tool call's message by its id, for its updates.
	calls map[string]*chatMsg

	plan     []proto.ChatPlanEntry
	question *proto.ChatQuestion
	working  bool
	ended    bool
	// changed is the plan, question or turn having changed since the last
	// report; a message's own dirty says the same of it.
	changed bool
}

type chatMsg struct {
	m     proto.ChatMessage
	dirty bool
}

// NewChat is an empty conversation.
func NewChat() *Chat { return &Chat{calls: map[string]*chatMsg{}} }

func (c *Chat) add(role string) *chatMsg {
	c.next++
	m := &chatMsg{m: proto.ChatMessage{ID: "acp-" + strconv.Itoa(c.next), Role: role, Blocks: []proto.ChatBlock{}}, dirty: true}
	c.msgs = append(c.msgs, m)
	if len(c.msgs) > maxMessages {
		gone := c.msgs[0]
		c.msgs = c.msgs[1:]
		for id, at := range c.calls {
			if at == gone {
				delete(c.calls, id)
			}
		}
		if c.open == gone {
			c.open = nil
		}
	}
	return m
}

// User is the user's words, sent as a prompt.
func (c *Chat) User(text string) {
	m := c.add("user")
	m.m.Blocks = append(m.m.Blocks, proto.ChatBlock{Type: "text", Text: text})
	c.open = nil
}

// System is a quiet line of the chat's own: the agent stopped, or failed.
func (c *Chat) System(text string) {
	m := c.add("system")
	m.m.Blocks = append(m.m.Blocks, proto.ChatBlock{Type: "text", Text: text})
	c.open = nil
}

// SetWorking is a turn begun or ended.
func (c *Chat) SetWorking(w bool) {
	if c.working != w {
		c.working, c.changed = w, true
	}
}

// Ask is the agent waiting for leave to run a tool.
func (c *Chat) Ask(q proto.ChatQuestion) { c.question, c.changed = &q, true }

// Answered is the question gone: answered, or the turn cancelled.
func (c *Chat) Answered() {
	if c.question != nil {
		c.question, c.changed = nil, true
	}
}

// End is the agent gone: the chat stays to be read and takes nothing more.
func (c *Chat) End() {
	if !c.ended {
		c.ended, c.changed = true, true
	}
}

// Question is the question waiting, nil when none.
func (c *Chat) Question() *proto.ChatQuestion { return c.question }

func (c *Chat) assistant() *chatMsg {
	if c.open == nil {
		c.open = c.add("assistant")
	}
	return c.open
}

// say grows the last block of the open message when it is of this kind, or
// starts one.
func (c *Chat) say(m *chatMsg, kind, text string) {
	m.dirty = true
	if n := len(m.m.Blocks); n > 0 && m.m.Blocks[n-1].Type == kind {
		m.m.Blocks[n-1].Text += text
		return
	}
	m.m.Blocks = append(m.m.Blocks, proto.ChatBlock{Type: kind, Text: text})
}

// acpUpdate is the union of the session/update kinds the chat draws; the
// rest of each is not read.
type acpUpdate struct {
	Kind    string          `json:"sessionUpdate"`
	Content json.RawMessage `json:"content"`

	ToolCallID string          `json:"toolCallId"`
	Title      *string         `json:"title"`
	ToolKind   string          `json:"kind"`
	Name       string          `json:"name"`
	Status     string          `json:"status"`
	RawInput   json.RawMessage `json:"rawInput"`
	RawOutput  json.RawMessage `json:"rawOutput"`
	Meta       struct {
		ClaudeCode struct {
			ToolName string `json:"toolName"`
		} `json:"claudeCode"`
	} `json:"_meta"`

	Entries []proto.ChatPlanEntry `json:"entries"`
}

type contentBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Content json.RawMessage `json:"content"`
	Path    string          `json:"path"`
	OldText *string         `json:"oldText"`
	NewText string          `json:"newText"`
}

// Update folds one session/update into the chat. A kind it does not draw,
// or a line it cannot read, changes nothing: a newer adapter saying more
// must not break the chat.
func (c *Chat) Update(raw json.RawMessage) {
	var u acpUpdate
	if json.Unmarshal(raw, &u) != nil {
		return
	}
	switch u.Kind {
	case "agent_message_chunk", "agent_thought_chunk":
		var b contentBlock
		if json.Unmarshal(u.Content, &b) != nil || b.Type != "text" {
			return
		}
		kind := "text"
		if u.Kind == "agent_thought_chunk" {
			kind = "thinking"
		}
		c.say(c.assistant(), kind, b.Text)
	case "user_message_chunk":
		var b contentBlock
		if json.Unmarshal(u.Content, &b) != nil || b.Type != "text" {
			return
		}
		if n := len(c.msgs); c.open != nil || n == 0 || c.msgs[n-1].m.Role != "user" {
			c.User("")
		}
		c.say(c.msgs[len(c.msgs)-1], "text", b.Text)
	case "tool_call":
		if u.ToolCallID == "" {
			return
		}
		m := c.assistant()
		m.m.Blocks = append(m.m.Blocks, proto.ChatBlock{Type: "tool-use", CallID: u.ToolCallID})
		c.calls[u.ToolCallID] = m
		c.toolUpdate(m, u)
	case "tool_call_update":
		if m := c.calls[u.ToolCallID]; m != nil {
			c.toolUpdate(m, u)
		}
	case "plan":
		c.plan, c.changed = u.Entries, true
	}
}

func (c *Chat) block(m *chatMsg, kind, call string) int {
	for i, b := range m.m.Blocks {
		if b.Type == kind && b.CallID == call {
			return i
		}
	}
	return -1
}

// toolUpdate changes a call's block, and its result block, which follows
// the call wherever the message has got to since.
func (c *Chat) toolUpdate(m *chatMsg, u acpUpdate) {
	i := c.block(m, "tool-use", u.ToolCallID)
	if i < 0 {
		return
	}
	m.dirty = true
	b := &m.m.Blocks[i]
	if u.Title != nil && *u.Title != "" {
		b.Tool = *u.Title
	} else if b.Tool == "" {
		b.Tool = firstOf(u.Meta.ClaudeCode.ToolName, u.Name, u.ToolKind, "tool")
	}
	if u.Status != "" {
		b.Status = u.Status
	}
	if in := compact(u.RawInput); in != "" && in != "{}" {
		b.Input = clip(in, maxInput)
	}

	var text string
	var patch *proto.ChatPatch
	var blocks []contentBlock
	_ = json.Unmarshal(u.Content, &blocks)
	for _, cb := range blocks {
		switch cb.Type {
		case "diff":
			old := ""
			if cb.OldText != nil {
				old = *cb.OldText
			}
			patch = Diff(cb.Path, old, cb.NewText)
		case "content":
			var inner contentBlock
			if json.Unmarshal(cb.Content, &inner) == nil && inner.Type == "text" {
				text += inner.Text
			}
		}
	}
	if len(u.RawOutput) > 0 && string(u.RawOutput) != "null" {
		var s string
		if json.Unmarshal(u.RawOutput, &s) == nil {
			text = s
		} else if text == "" {
			text = compact(u.RawOutput)
		}
	}
	failed := u.Status == "failed"
	if text == "" && patch == nil && !failed {
		return
	}
	r := c.block(m, "tool-result", u.ToolCallID)
	if r < 0 {
		r = i + 1
		m.m.Blocks = append(m.m.Blocks[:r], append([]proto.ChatBlock{{Type: "tool-result", CallID: u.ToolCallID}}, m.m.Blocks[r:]...)...)
	}
	res := &m.m.Blocks[r]
	if text != "" {
		res.Text = clip(text, maxOutput)
	}
	if patch != nil {
		res.Patch = patch
	}
	if failed {
		res.IsError = true
	}
}

// Report is what changed since the last report: the messages that did, and
// the plan, question and turn as they are. With all, every message, as a
// reset — what the helper sends a server it has just reached. False is
// nothing to say.
func (c *Chat) Report(all bool) (proto.ChatReport, bool) {
	r := proto.ChatReport{Reset: all, Plan: c.plan, Question: c.question, Working: c.working, Ended: c.ended}
	for _, m := range c.msgs {
		if all || m.dirty {
			r.Messages = append(r.Messages, copyMsg(m.m))
		}
		m.dirty = false
	}
	changed := all || c.changed || len(r.Messages) > 0
	c.changed = false
	return r, changed
}

// copyMsg detaches a message from the chat, which goes on growing it while
// the report is on its way.
func copyMsg(m proto.ChatMessage) proto.ChatMessage {
	m.Blocks = append([]proto.ChatBlock(nil), m.Blocks...)
	return m
}

func firstOf(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func compact(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return ""
	}
	return b.String()
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// Said is the text of the answer being given this turn, its blocks a line
// apart, without thinking or tools: what the pane's plain log prints when
// the turn ends.
func (c *Chat) Said() string {
	if c.open == nil {
		return ""
	}
	var parts []string
	for _, b := range c.open.m.Blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}
