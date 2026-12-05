// fakeagent is a fixture: an ACP agent that answers the way the real
// claude-agent-acp did in the captured exchange (../claude-write.jsonl),
// enough to drive tend's client through a turn, a permission request and a
// cancel. It is not evidence of how a real agent behaves.
//
// A prompt containing "write" calls a tool that asks leave first; "slow"
// streams until cancelled, and "plan" does too after a plan and a call in
// progress; "die" exits mid-turn; anything else is echoed.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

type msg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
}

var (
	wmu       sync.Mutex
	out       = os.Stdout
	answers   = make(chan json.RawMessage, 1)
	cancelled = make(chan struct{}, 1)
)

func send(v any) {
	b, _ := json.Marshal(v)
	wmu.Lock()
	_, _ = out.Write(append(b, '\n'))
	wmu.Unlock()
}

func reply(id json.RawMessage, result any) {
	send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func update(u map[string]any) {
	send(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": "s1", "update": u}})
}

func chunk(text string) {
	update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": text}})
}

func prompt(id json.RawMessage, text string) {
	switch {
	case strings.Contains(text, "write"):
		update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t1", "title": "Write a.txt", "kind": "edit", "status": "pending"})
		// Id 0, as the real adapter's first request was.
		send(map[string]any{"jsonrpc": "2.0", "id": 0, "method": "session/request_permission", "params": map[string]any{
			"sessionId": "s1",
			"toolCall":  map[string]any{"toolCallId": "t1", "title": "Write a.txt"},
			"options": []map[string]string{
				{"optionId": "allow-once", "name": "Yes", "kind": "allow_once"},
				{"optionId": "reject", "name": "No", "kind": "reject_once"},
			},
		}})
		var r struct {
			Outcome struct {
				Outcome  string `json:"outcome"`
				OptionID string `json:"optionId"`
			} `json:"outcome"`
		}
		_ = json.Unmarshal(<-answers, &r)
		if r.Outcome.Outcome == "cancelled" {
			reply(id, map[string]string{"stopReason": "cancelled"})
			return
		}
		if r.Outcome.OptionID != "allow-once" {
			update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t1", "status": "failed", "rawOutput": "refused"})
			reply(id, map[string]string{"stopReason": "end_turn"})
			return
		}
		update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t1", "status": "completed",
			"content": []map[string]any{{"type": "diff", "path": "/work/a.txt", "oldText": nil, "newText": "a"}}})
		chunk("do")
		chunk("ne")
		reply(id, map[string]string{"stopReason": "end_turn"})
	case strings.Contains(text, "plan"):
		update(map[string]any{"sessionUpdate": "plan", "entries": []map[string]string{
			{"content": "Read the code", "priority": "high", "status": "completed"},
			{"content": "Write the change", "priority": "high", "status": "in_progress"},
			{"content": "Run the tests", "priority": "medium", "status": "pending"},
		}})
		update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t2", "title": "Run make check", "kind": "execute", "status": "in_progress"})
		slow(id)
	case strings.Contains(text, "slow"):
		slow(id)
	case strings.Contains(text, "die"):
		chunk("bye")
		os.Exit(3)
	default:
		chunk("echo: " + text)
		reply(id, map[string]string{"stopReason": "end_turn"})
	}
}

// slow streams until the turn is cancelled.
func slow(id json.RawMessage) {
	for {
		select {
		case <-cancelled:
			reply(id, map[string]string{"stopReason": "cancelled"})
			return
		case <-time.After(30 * time.Millisecond):
			chunk(".")
		}
	}
}

func main() {
	in := bufio.NewReader(os.Stdin)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return
		}
		var m msg
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		switch m.Method {
		case "initialize":
			reply(m.ID, map[string]any{"protocolVersion": 1})
		case "session/new":
			reply(m.ID, map[string]string{"sessionId": "s1"})
		case "session/prompt":
			var p struct {
				Prompt []struct{ Text string } `json:"prompt"`
			}
			_ = json.Unmarshal(m.Params, &p)
			text := ""
			if len(p.Prompt) > 0 {
				text = p.Prompt[0].Text
			}
			go prompt(m.ID, text)
		case "session/cancel":
			select {
			case cancelled <- struct{}{}:
			default:
			}
		case "":
			if len(m.ID) > 0 && len(m.Result) > 0 {
				answers <- m.Result
			}
		}
	}
}
