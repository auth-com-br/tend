package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/auth-com-br/tend/internal/proto"
)

// adapters are the ACP adapters of the agents tend knows, with the npm
// package each comes from: Claude Code and Codex speak ACP through these,
// not by themselves.
var adapters = map[string][2]string{
	"claude": {"claude-agent-acp", "@agentclientprotocol/claude-agent-acp"},
	"codex":  {"codex-acp", "@agentclientprotocol/codex-acp"},
}

// Adapter is the command that speaks ACP for an agent, and the npm package
// it comes from. A name tend does not know is run as it is: any agent that
// speaks ACP works without code here.
func Adapter(name string) (argv []string, pkg string) {
	if a, ok := adapters[name]; ok {
		return []string{a[0]}, a[1]
	}
	return []string{name}, ""
}

// Resolve is the adapter's command, or an error saying what to install.
func Resolve(name string) ([]string, error) {
	argv, pkg := Adapter(name)
	path, err := exec.LookPath(argv[0])
	if err != nil {
		if pkg != "" {
			return nil, fmt.Errorf("%s is not installed: npm install -g %s", argv[0], pkg)
		}
		return nil, err
	}
	argv[0] = path
	return argv, nil
}

// StartTimeout bounds the handshake: a command that is not an ACP agent and
// does not exit (an editor, cat) would otherwise leave the chat pane
// starting for ever, with nothing said. npx fetching an adapter takes some
// seconds, hence the margin.
var StartTimeout = 60 * time.Second

// Agent is an ACP agent running as a child process, in one session.
type Agent struct {
	conn    *Conn
	cmd     *exec.Cmd
	stdin   io.Closer
	session string

	onUpdate func(json.RawMessage)
	onAsk    func(proto.ChatQuestion, func(string))

	mu      sync.Mutex
	asked   int
	waiting map[string]func(string)

	done chan struct{}
}

// Start runs the agent in dir and opens a session there. onUpdate is given
// each session/update's update, in order; onAsk each request for leave,
// with the function that answers it (an option id, or "" for cancelled),
// which may be called from any goroutine, once.
func Start(ctx context.Context, argv []string, dir string, stderr io.Writer,
	onUpdate func(json.RawMessage), onAsk func(proto.ChatQuestion, func(string))) (*Agent, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	a := &Agent{cmd: cmd, stdin: in, onUpdate: onUpdate, onAsk: onAsk, waiting: map[string]func(string){}, done: make(chan struct{})}
	a.conn = NewConn(out, in, (*agentHandler)(a))
	go func() {
		<-a.conn.Done()
		_ = cmd.Wait()
		a.cancelWaiting()
		close(a.done)
	}()

	ctx, cancel := context.WithTimeout(ctx, StartTimeout)
	defer cancel()
	if _, err := a.conn.Call(ctx, "initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{},
		"clientInfo":         map[string]string{"name": "tend", "version": "1"},
	}); err != nil {
		a.Close()
		return nil, fmt.Errorf("initialize: %w", err)
	}
	r, err := a.conn.Call(ctx, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}})
	if err != nil {
		a.Close()
		return nil, fmt.Errorf("session/new: %w", err)
	}
	var ns struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(r, &ns) != nil || ns.SessionID == "" {
		a.Close()
		return nil, errors.New("session/new: no session id")
	}
	a.session = ns.SessionID
	return a, nil
}

// Done is closed when the agent has exited.
func (a *Agent) Done() <-chan struct{} { return a.done }

// Prompt says text to the agent and waits for the turn to end: its stop
// reason (end_turn, cancelled, max_tokens, refusal…).
func (a *Agent) Prompt(text string) (string, error) {
	r, err := a.conn.Call(context.Background(), "session/prompt", map[string]any{
		"sessionId": a.session,
		"prompt":    []map[string]string{{"type": "text", "text": text}},
	})
	if err != nil {
		return "", err
	}
	var p struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(r, &p)
	return p.StopReason, nil
}

// Cancel stops the turn the agent is in. A question waiting is answered as
// cancelled, as ACP asks of a client that cancels.
func (a *Agent) Cancel() {
	_ = a.conn.Notify("session/cancel", map[string]string{"sessionId": a.session})
	a.cancelWaiting()
}

func (a *Agent) cancelWaiting() {
	a.mu.Lock()
	waiting := a.waiting
	a.waiting = map[string]func(string){}
	a.mu.Unlock()
	for _, answer := range waiting {
		answer("")
	}
}

// Close ends the agent.
func (a *Agent) Close() {
	_ = a.stdin.Close()
	if a.cmd.Process != nil {
		_ = a.cmd.Process.Kill()
	}
}

// agentHandler is the Agent as the connection's Handler, kept off the
// Agent's own method set.
type agentHandler Agent

func (h *agentHandler) Notify(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var p struct {
		Update json.RawMessage `json:"update"`
	}
	if json.Unmarshal(params, &p) == nil && len(p.Update) > 0 {
		h.onUpdate(p.Update)
	}
}

func (h *agentHandler) Request(id json.RawMessage, method string, params json.RawMessage) {
	a := (*Agent)(h)
	if method != "session/request_permission" {
		// fs/* and terminal/* are not offered (initialize says so); an
		// agent asking anyway is told so rather than left waiting.
		_ = a.conn.ReplyError(id, -32601, "method not found: "+method)
		return
	}
	var p struct {
		ToolCall struct {
			ToolCallID string `json:"toolCallId"`
			Title      string `json:"title"`
			Name       string `json:"name"`
			Meta       struct {
				ClaudeCode struct {
					ToolName string `json:"toolName"`
				} `json:"claudeCode"`
			} `json:"_meta"`
		} `json:"toolCall"`
		Options []struct {
			OptionID string `json:"optionId"`
			Name     string `json:"name"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	_ = json.Unmarshal(params, &p)
	a.mu.Lock()
	a.asked++
	qid := "q" + strconv.Itoa(a.asked)
	var once sync.Once
	answer := func(option string) {
		once.Do(func() {
			a.mu.Lock()
			delete(a.waiting, qid)
			a.mu.Unlock()
			if option == "" {
				_ = a.conn.Reply(id, map[string]any{"outcome": map[string]string{"outcome": "cancelled"}})
				return
			}
			_ = a.conn.Reply(id, map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": option}})
		})
	}
	a.waiting[qid] = answer
	a.mu.Unlock()

	q := proto.ChatQuestion{ID: qid, Title: p.ToolCall.Title, CallID: p.ToolCall.ToolCallID,
		Tool: firstOf(p.ToolCall.Meta.ClaudeCode.ToolName, p.ToolCall.Name)}
	for _, o := range p.Options {
		q.Options = append(q.Options, proto.ChatOption{ID: o.OptionID, Name: o.Name, Kind: o.Kind})
	}
	a.onAsk(q, answer)
}
