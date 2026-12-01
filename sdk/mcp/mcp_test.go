package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type echo struct{}

func (echo) Info() (string, string) { return "echo", "repeats what it is told" }

func (echo) List() []map[string]any {
	return []map[string]any{{"name": "say", "description": "say it", "inputSchema": map[string]any{"type": "object"}}}
}

func (echo) Call(name string, args map[string]any) (string, error) {
	if name != "say" {
		return "", fmt.Errorf("%w: %s", ErrUnknownTool, name)
	}
	return fmt.Sprint(args["text"]), nil
}

// TestAPluginsToolsAreServedAsTendsAre: a plugin's Tools, served through
// this package, answers initialize, tools/list and tools/call the way tend's
// own server does, and a tool it does not have is a protocol error. If it
// regresses, an agent sees a plugin's MCP server connect and then list
// nothing, or a typo in a tool name reported as the tool's own failure.
func TestAPluginsToolsAreServedAsTendsAre(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"say","arguments":{"text":"oi"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"shout","arguments":{}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := Serve(echo{}, "test", strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	answers := map[float64]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var a map[string]any
		if err := json.Unmarshal([]byte(line), &a); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		answers[a["id"].(float64)] = a
	}
	if info, _ := answers[1]["result"].(map[string]any)["serverInfo"].(map[string]any); info["name"] != "echo" {
		t.Errorf("initialize: %v", answers[1])
	}
	if tools, _ := answers[2]["result"].(map[string]any)["tools"].([]any); len(tools) != 1 {
		t.Errorf("tools/list: %v", answers[2])
	}
	if !strings.Contains(fmt.Sprint(answers[3]["result"]), "oi") {
		t.Errorf("tools/call: %v", answers[3])
	}
	if answers[4]["error"] == nil {
		t.Errorf("an unknown tool should be a protocol error: %v", answers[4])
	}
}
