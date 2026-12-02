// Package mcpserve is tend's own MCP server: tools with which an agent
// drives the session it runs in — starts another agent beside it, hands it
// a task, waits for it to finish and reads what it said.
//
// herdr has none; its agents reach the session through its CLI and socket
// API, which a person has to teach each agent to call. An MCP server is
// what every agent tend knows already speaks, so the same tools reach
// Claude Code, Codex, Gemini CLI and the rest without a word of
// instruction. Each tool is one or two calls on the automation socket
// (internal/api), so the policies and companies hold as they do for a
// script: agent.start asks the policy before it types anything, and a new
// agent opens in a tab of the caller's own space, which keeps it in the
// caller's companies.
//
// The transport is stdio, one JSON-RPC message per line, as the MCP spec's
// stdio transport has it; `tend mcp serve` is the command an agent's MCP
// settings name.
package mcpserve

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ProtocolVersion is the MCP revision answered when the client asks for
// one this server does not know.
const ProtocolVersion = "2025-06-18"

// known are the MCP revisions a client may ask for and be answered in: the
// tools used here are the same in all of them.
var known = map[string]bool{"2024-11-05": true, "2025-03-26": true, "2025-06-18": true}

// Caller is the automation socket: one method, its result object.
type Caller interface {
	Call(method string, params map[string]any) (map[string]any, error)
}

// Server answers one MCP client.
type Server struct {
	API Caller
	// Caller is the pane the agent runs in (TEND_PANE_ID), whose space new
	// agents open in. Empty outside a tend pane: they open in the space
	// the person is looking at.
	Caller  string
	Version string

	// ReadyTimeout bounds how long start_agent waits for a new agent to be
	// ready for its first prompt.
	ReadyTimeout time.Duration
	// Settle bounds how long a new agent is given to start on its first
	// task before Enter is pressed again.
	Settle time.Duration
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Tools is what an MCP server over stdio is made of: the tools it lists and
// the one call that runs them. tend's own server is one; tend-whatsapp, in a
// module of its own so that its dependencies stay out of this binary, is
// another, and both share the framing below rather than each keeping a copy
// of the JSON-RPC.
type Tools interface {
	// Info is the server's name and the instructions an MCP client hands
	// its model on initialize.
	Info() (name, instructions string)
	// List is the tools/list answer: each tool's name, description and
	// inputSchema.
	List() []map[string]any
	// Call runs one tool. An error wrapping ErrUnknownTool is a protocol
	// error; any other is the tool's own failure, which the agent reads.
	Call(name string, args map[string]any) (string, error)
}

// Image is a picture a tool answers with beside its text, which the agent
// sees: an image a customer sent, handed to a model that has vision.
type Image struct {
	Data     []byte
	MimeType string
}

// ImageTools is Tools whose calls may answer with images too. A server
// implementing it is called through CallImages; Call is still its
// text-only form.
type ImageTools interface {
	CallImages(name string, args map[string]any) (string, []Image, error)
}

// ErrUnknownTool is a tools/call naming a tool the server does not have.
var ErrUnknownTool = errors.New("unknown tool")

// Info is tend's server's name and instructions.
func (s *Server) Info() (string, string) {
	return "tend", "These tools drive the tend session you run in: start another coding agent " +
		"beside you, give it a task, wait for it and read what it says. An agent is named by its " +
		"pane id (p_7) or the name it was started with. The session's tasks are the person's plan of the " +
		"work: list_tasks, add_task (with an agent and a time, tend starts the agent then), complete_task. " +
		"The session's spaces are arranged as the person does from the sidebar: list_spaces, create_space (in a group " +
		"and a company), rename_space, set_space_group, update_group, create_company, set_space_company, open_tab, " +
		"close_space (only when asked: it stops what runs there). " +
		"The browser_* tools drive the browser tabs of tend-desktop, the person's window: browser_tabs, " +
		"browser_open, then browser_snapshot for refs to browser_click and browser_type, browser_read for the " +
		"text, browser_screenshot to see it. Those tabs are signed in as the person: do only what the task needs."
}

// List is tend's tools.
func (s *Server) List() []map[string]any { return tools }

// Call runs one of tend's tools.
func (s *Server) Call(name string, args map[string]any) (string, error) { return s.call(name, args) }

// Serve reads requests from in and answers on out until in ends.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	return ServeTools(s, s.Version, in, out)
}

// ServeTools answers one MCP client with t's tools until in ends.
func ServeTools(t Tools, version string, in io.Reader, out io.Writer) error {
	r := bufio.NewReaderSize(in, 1<<20)
	enc := json.NewEncoder(out)
	for {
		line, err := r.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			if resp, ok := handle(t, version, line); ok {
				if err := enc.Encode(resp); err != nil {
					return err
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// handle answers one message; a notification gets no answer.
func handle(t Tools, version string, line []byte) (response, bool) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}}, true
	}
	if len(req.ID) == 0 {
		return response{}, false
	}
	resp := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		answer := ProtocolVersion
		if known[p.ProtocolVersion] {
			answer = p.ProtocolVersion
		}
		name, instructions := t.Info()
		resp.Result = map[string]any{
			"protocolVersion": answer,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": name, "version": version},
			"instructions":    instructions,
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": t.List()}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{-32602, "invalid params"}
			break
		}
		var text string
		var images []Image
		var err error
		if it, ok := t.(ImageTools); ok {
			text, images, err = it.CallImages(p.Name, p.Arguments)
		} else {
			text, err = t.Call(p.Name, p.Arguments)
		}
		if errors.Is(err, ErrUnknownTool) {
			resp.Error = &rpcError{-32602, err.Error()}
			break
		}
		// A tool that failed answers with what went wrong as its result,
		// marked as an error, so the agent reads why and can try again:
		// the spec keeps protocol errors for a call that could not be made.
		if err != nil {
			resp.Result = map[string]any{"content": []any{textContent(err.Error())}, "isError": true}
			break
		}
		content := []any{textContent(text)}
		for _, img := range images {
			content = append(content, map[string]any{
				"type": "image", "data": base64.StdEncoding.EncodeToString(img.Data), "mimeType": img.MimeType,
			})
		}
		resp.Result = map[string]any{"content": content}
	default:
		resp.Error = &rpcError{-32601, "method not found: " + req.Method}
	}
	return resp, true
}

func textContent(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// errUnknownTool is the name tend's own tools have always wrapped.
var errUnknownTool = ErrUnknownTool

// --- the tools ---------------------------------------------------------------

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var target = str("The agent: its pane id (p_7) or the name it was given.")

var tools = []map[string]any{
	{
		"name":        "list_agents",
		"description": "Every agent in the tend session: its pane id, name, which agent it is, its state (idle, working, blocked), its title and directory.",
		"inputSchema": schema(map[string]any{}),
	},
	{
		"name": "start_agent",
		"description": "Start a coding agent (claude, codex, gemini, opencode, …) in a new tab of your own space, " +
			"optionally with a first task. Returns its pane id. The session's policies decide which agents may start.",
		"inputSchema": schema(map[string]any{
			"agent":  str("Which agent to start: the command, as claude or codex."),
			"name":   str("A name to address it by afterwards, as reviewer."),
			"prompt": str("A first task, typed once the agent is ready."),
			"dir":    str("The directory to start it in. Default: where you are."),
			"split":  map[string]any{"type": "boolean", "description": "Open it beside you in your tab instead of in a tab of its own."},
		}, "agent"),
	},
	{
		"name": "send_message",
		"description": "Type a message into an agent's prompt and send it. With wait, return once the agent " +
			"has worked on it and stopped (idle or blocked), with its state; then read_screen has its answer.",
		"inputSchema": schema(map[string]any{
			"target":          target,
			"text":            str("What to send."),
			"wait":            map[string]any{"type": "boolean", "description": "Wait for the agent to finish with it."},
			"timeout_seconds": map[string]any{"type": "integer", "description": "With wait, how long at most. Default 600."},
		}, "target", "text"),
	},
	{
		"name":        "read_screen",
		"description": "What an agent's terminal shows: its last lines, scrollback included.",
		"inputSchema": schema(map[string]any{
			"target": target,
			"lines":  map[string]any{"type": "integer", "description": "How many of its last lines. Default 80."},
		}, "target"),
	},
	{
		"name": "wait_for_agent",
		"description": "Wait until an agent is idle (finished) or blocked (asking something), then return its state. " +
			"An agent just sent a message may not have started yet: send_message with wait waits for the answer itself.",
		"inputSchema": schema(map[string]any{
			"target": target,
			"until": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"idle", "blocked", "working"}},
				"description": "The states that end the wait. Default idle and blocked."},
			"timeout_seconds": map[string]any{"type": "integer", "description": "How long to wait at most. Default 600."},
		}, "target"),
	},
	{
		"name":        "list_tasks",
		"description": "The tend session's tasks: the person's plan of the work, with id, status (todo, doing, done), due date, the agent to start and when, and the pane it was started in.",
		"inputSchema": schema(map[string]any{
			"all": map[string]any{"type": "boolean", "description": "Include the tasks already done."},
		}),
	},
	{
		"name": "add_task",
		"description": "Add a task to the tend session's plan. With agent and start_at, tend starts that agent at that time " +
			"in a new tab of the task's space and gives it prompt, as start_agent does; the session's policies decide whether it may start.",
		"inputSchema": schema(map[string]any{
			"title":    str("What is to be done, in a line."),
			"notes":    str("More about it."),
			"due":      str("When it is to be done by, RFC 3339 (2026-11-27T18:00:00-03:00)."),
			"start_at": str("When to start its agent, RFC 3339. Needs agent."),
			"agent":    str("The agent to start for it: the command, as claude or codex."),
			"prompt":   str("The first message for that agent."),
			"space":    str("The space it belongs to (w_3). Default: your own space; none for a space of its own."),
			"duration": map[string]any{"type": "integer", "description": "How long it takes, in minutes: its place in the calendar."},
			"priority": map[string]any{"type": "integer", "description": "0 none, 1 low, 2 medium, 3 high."},
			"project":  str("The project or customer it is for."),
			"tags":     str("Labels, comma-separated (infra, cobrança)."),
			"parent":   map[string]any{"type": "integer", "description": "The task this is a step of, by id."},
			"repeat":   str("A rule to repeat it by: daily, weekdays, weekly:mon,thu, monthly:5, every:3d. Done, the next one is planned."),
			"whatsapp_chat": str("When the task comes from a WhatsApp message: its chat's id, as the WhatsApp tools give it (5511…@s.whatsapp.net). " +
				"The task then opens that chat, at that message, from the owner's agenda."),
			"whatsapp_message": str("That message's id, from read_chat or search."),
			"whatsapp_label":   str("The chat's name, as the owner knows it."),
		}, "title"),
	},
	{
		"name": "update_task",
		"description": "Change a task of the session's plan: reschedule it, retitle it, set its priority, project, labels, " +
			"duration or repeat, make it a step of another, or set its status. Only what you give is changed; an empty text clears it.",
		"inputSchema": schema(map[string]any{
			"task_id":  map[string]any{"type": "integer", "description": "The task's id, from list_tasks."},
			"title":    str("Its title."),
			"notes":    str("More about it."),
			"status":   str("todo, doing or done."),
			"due":      str("When it is to be done by, RFC 3339; empty clears it."),
			"start_at": str("When to start its agent, RFC 3339; empty clears it."),
			"duration": map[string]any{"type": "integer", "description": "How long it takes, in minutes."},
			"priority": map[string]any{"type": "integer", "description": "0 none, 1 low, 2 medium, 3 high."},
			"project":  str("The project or customer it is for."),
			"tags":     str("Labels, comma-separated; empty clears them."),
			"parent":   map[string]any{"type": "integer", "description": "The task this is a step of; 0 for none."},
			"repeat":   str("daily, weekdays, weekly:mon,thu, monthly:5, every:3d; empty for none."),
		}, "task_id"),
	},
	{
		"name":        "complete_task",
		"description": "Mark one of the session's tasks done.",
		"inputSchema": schema(map[string]any{
			"task_id": map[string]any{"type": "integer", "description": "The task's id, from list_tasks."},
		}, "task_id"),
	},
	{
		"name":        "focus_agent",
		"description": "Show an agent's pane to the person using tend.",
		"inputSchema": schema(map[string]any{"target": target}, "target"),
	},
}

func (s *Server) call(name string, args map[string]any) (string, error) {
	if out, _, ok, err := s.browserCall(name, args); ok {
		return out, err
	}
	if out, ok, err := s.spaceCall(name, args); ok {
		return out, err
	}
	switch name {
	case "list_agents":
		return s.listAgents()
	case "start_agent":
		return s.startAgent(args)
	case "send_message":
		t, err := need(args, "target")
		if err != nil {
			return "", err
		}
		text, err := need(args, "text")
		if err != nil {
			return "", err
		}
		params := map[string]any{"target": t, "text": text}
		wait, _ := args["wait"].(bool)
		timeout := timeoutOf(args)
		if wait {
			// agent.prompt's own wait: for the agent to leave the state it
			// was in first, so an agent still idle from before is not
			// taken to have answered already.
			params["wait"], params["timeout_ms"] = true, timeout.Milliseconds()
		}
		r, err := s.API.Call("agent.prompt", params)
		if err != nil {
			return "", err
		}
		if !wait {
			return "sent to " + t, nil
		}
		return waited(r, timeout), nil
	case "read_screen":
		t, err := need(args, "target")
		if err != nil {
			return "", err
		}
		lines := 80
		if n, ok := args["lines"].(float64); ok && n > 0 {
			lines = int(n)
		}
		r, err := s.API.Call("agent.read", map[string]any{"target": t, "source": "recent", "lines": lines})
		if err != nil {
			return "", err
		}
		return strings.TrimRight(text(r["text"]), "\n"), nil
	case "wait_for_agent":
		return s.waitForAgent(args)
	case "list_tasks":
		return s.listTasks(args)
	case "add_task":
		return s.addTask(args)
	case "update_task":
		return s.updateTask(args)
	case "complete_task":
		id, ok := args["task_id"].(float64)
		if !ok || id <= 0 {
			return "", errors.New("task_id is required")
		}
		if _, err := s.API.Call("task.update", map[string]any{"task_id": int64(id), "status": "done"}); err != nil {
			return "", err
		}
		return fmt.Sprintf("task %d is done", int64(id)), nil
	case "focus_agent":
		t, err := need(args, "target")
		if err != nil {
			return "", err
		}
		if _, err := s.API.Call("agent.focus", map[string]any{"target": t}); err != nil {
			return "", err
		}
		return "showing " + t, nil
	}
	return "", fmt.Errorf("%w: %s", errUnknownTool, name)
}

func need(args map[string]any, key string) (string, error) {
	v := strings.TrimSpace(text(args[key]))
	if v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// describe is one agent as a line an agent reads.
func describe(m map[string]any) string {
	parts := []string{text(m["pane_id"])}
	if n := text(m["name"]); n != "" {
		parts = append(parts, "name="+n)
	}
	if a := text(m["agent"]); a != "" {
		parts = append(parts, "agent="+a)
	}
	parts = append(parts, "state="+text(m["agent_state"]))
	if t := text(m["title"]); t != "" {
		parts = append(parts, fmt.Sprintf("title=%q", t))
	}
	dir := text(m["foreground_cwd"])
	if dir == "" {
		dir = text(m["cwd"])
	}
	if dir != "" {
		parts = append(parts, "dir="+dir)
	}
	if msg := text(m["message"]); msg != "" {
		parts = append(parts, fmt.Sprintf("says=%q", msg))
	}
	return strings.Join(parts, " ")
}

func (s *Server) listAgents() (string, error) {
	r, err := s.API.Call("agent.list", nil)
	if err != nil {
		return "", err
	}
	list, _ := r["agents"].([]any)
	if len(list) == 0 {
		return "no agents in the session", nil
	}
	var b strings.Builder
	for _, v := range list {
		m, _ := v.(map[string]any)
		line := describe(m)
		if text(m["pane_id"]) == s.Caller {
			line += " (you)"
		}
		b.WriteString(line + "\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// where is the pane a new agent opens beside: the caller's, or the one the
// person last focused.
func (s *Server) where() (map[string]any, error) {
	if s.Caller != "" {
		r, err := s.API.Call("pane.get", map[string]any{"pane_id": s.Caller})
		if err != nil {
			return nil, err
		}
		m, _ := r["pane"].(map[string]any)
		return m, nil
	}
	r, err := s.API.Call("pane.current", nil)
	if err != nil {
		return nil, errors.New("there is no pane to start the agent beside: run the tools from a tend pane, or focus one")
	}
	m, _ := r["pane"].(map[string]any)
	return m, nil
}

func (s *Server) startAgent(args map[string]any) (string, error) {
	agentName, err := need(args, "agent")
	if err != nil {
		return "", err
	}
	here, err := s.where()
	if err != nil {
		return "", err
	}
	dir := text(args["dir"])
	if dir == "" {
		dir = text(here["foreground_cwd"])
	}
	if dir == "" {
		dir = text(here["cwd"])
	}

	// A shell first, the agent typed into it, as agent.start does it: the
	// agent runs as the shell's child, and quitting it leaves a prompt.
	var pane string
	if split, _ := args["split"].(bool); split {
		r, err := s.API.Call("pane.split", map[string]any{"pane_id": text(here["pane_id"]), "direction": "right", "dir": dir})
		if err != nil {
			return "", err
		}
		m, _ := r["pane"].(map[string]any)
		pane = text(m["pane_id"])
	} else {
		label := text(args["name"])
		if label == "" {
			label = agentName
		}
		r, err := s.API.Call("tab.create", map[string]any{
			"workspace_id": text(here["workspace_id"]), "name": label, "dir": dir,
		})
		if err != nil {
			return "", err
		}
		m, _ := r["root_pane"].(map[string]any)
		pane = text(m["pane_id"])
	}
	if pane == "" {
		return "", errors.New("tend opened no pane for the agent")
	}
	start := map[string]any{"pane_id": pane, "agent": agentName}
	if n := text(args["name"]); n != "" {
		start["name"] = n
	}
	if _, err := s.API.Call("agent.start", start); err != nil {
		// The pane was opened for the agent; without it, it is litter.
		_, _ = s.API.Call("pane.close", map[string]any{"pane_id": pane})
		return "", err
	}

	prompt := strings.TrimSpace(text(args["prompt"]))
	if prompt == "" {
		return fmt.Sprintf("started %s in %s", agentName, pane), nil
	}
	// Typed before the agent draws its prompt box, a task is read by the
	// shell or lost in the agent's start-up. Detection says when it is
	// ready: idle, or blocked on a question of its own (a folder to trust),
	// which the task must not answer.
	ready := s.ReadyTimeout
	if ready <= 0 {
		ready = 90 * time.Second
	}
	r, err := s.API.Call("agent.wait", map[string]any{
		"target": pane, "until": []string{"idle", "blocked"}, "timeout_ms": ready.Milliseconds(),
	})
	if err != nil {
		return "", fmt.Errorf("started %s in %s, but waiting for it to be ready failed: %w", agentName, pane, err)
	}
	info, _ := r["agent"].(map[string]any)
	if timedOut, _ := r["timed_out"].(bool); timedOut {
		return "", fmt.Errorf("started %s in %s, but it was not ready for the task within %s; read_screen says why", agentName, pane, ready)
	}
	if text(info["agent_state"]) == "blocked" {
		return "", fmt.Errorf("started %s in %s, but it is asking something before it takes a task: %s; read_screen shows it, focus_agent shows it to the person", agentName, pane, text(info["message"]))
	}
	if _, err := s.API.Call("agent.prompt", map[string]any{"target": pane, "text": prompt}); err != nil {
		return "", fmt.Errorf("started %s in %s, but the task could not be sent: %w", agentName, pane, err)
	}
	// A new agent's first Enter can be lost: Claude Code 2.1.325 draws its
	// prompt box — which detection reads as idle — a moment before it acts
	// on Enter, and the task sat typed in the box, never sent (seen with the
	// real one; a prompt to it a few seconds later went through). So the
	// task is taken to be sent once the agent starts on it, and Enter is
	// pressed again if it does not.
	for try := 0; ; try++ {
		r, err := s.API.Call("agent.wait", map[string]any{
			"target": pane, "until": []string{"working", "blocked"}, "timeout_ms": s.settle().Milliseconds(),
		})
		if err != nil {
			return "", fmt.Errorf("started %s in %s and typed the task, but watching it failed: %w", agentName, pane, err)
		}
		if timedOut, _ := r["timed_out"].(bool); !timedOut {
			break
		}
		if try == 1 {
			// Or it did, quickly, before it was watched: the screen says.
			return fmt.Sprintf("started %s in %s and sent the task, but did not see it start on it — it may already be done; read_screen %s shows where it is", agentName, pane, pane), nil
		}
		if _, err := s.API.Call("agent.send_keys", map[string]any{"target": pane, "keys": []string{"enter"}}); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("started %s in %s and it is working on the task; wait_for_agent %s waits for it to finish", agentName, pane, pane), nil
}

// settle is how long a new agent is given to start on its first task.
func (s *Server) settle() time.Duration {
	if s.Settle > 0 {
		return s.Settle
	}
	return 8 * time.Second
}

func (s *Server) waitForAgent(args map[string]any) (string, error) {
	t, err := need(args, "target")
	if err != nil {
		return "", err
	}
	timeout := timeoutOf(args)
	params := map[string]any{"target": t, "timeout_ms": timeout.Milliseconds()}
	if until, ok := args["until"].([]any); ok && len(until) > 0 {
		var states []string
		for _, u := range until {
			states = append(states, text(u))
		}
		params["until"] = states
	}
	r, err := s.API.Call("agent.wait", params)
	if err != nil {
		return "", err
	}
	return waited(r, timeout), nil
}

func timeoutOf(args map[string]any) time.Duration {
	if n, ok := args["timeout_seconds"].(float64); ok && n > 0 {
		return time.Duration(n) * time.Second
	}
	return 600 * time.Second
}

// waited says where a wait ended.
func waited(r map[string]any, timeout time.Duration) string {
	info, _ := r["agent"].(map[string]any)
	line := describe(info)
	if timedOut, _ := r["timed_out"].(bool); timedOut {
		return "not done after " + timeout.String() + ": " + line
	}
	return line
}

// listTasks is the session's tasks as lines an agent reads.
func (s *Server) listTasks(args map[string]any) (string, error) {
	r, err := s.API.Call("task.list", nil)
	if err != nil {
		return "", err
	}
	all, _ := args["all"].(bool)
	list, _ := r["tasks"].([]any)
	var b strings.Builder
	for _, v := range list {
		m, _ := v.(map[string]any)
		if !all && text(m["status"]) == "done" {
			continue
		}
		b.WriteString(describeTask(m) + "\n")
	}
	if b.Len() == 0 {
		return "no tasks in the session", nil
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// describeTask is one task as a line.
func describeTask(m map[string]any) string {
	parts := []string{fmt.Sprintf("task %v", m["task_id"]), "status=" + text(m["status"]), fmt.Sprintf("title=%q", text(m["title"]))}
	for _, k := range []string{"due", "start_at", "agent", "workspace_id", "pane_id", "project", "repeat", "completed", "error"} {
		if v := text(m[k]); v != "" {
			if k == "error" || k == "project" {
				v = fmt.Sprintf("%q", v)
			}
			parts = append(parts, k+"="+v)
		}
	}
	for _, k := range []string{"duration", "priority", "parent_id"} {
		if n, _ := m[k].(float64); n != 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", k, int64(n)))
		}
	}
	if tags, _ := m["tags"].([]any); len(tags) > 0 {
		var ts []string
		for _, t := range tags {
			ts = append(ts, text(t))
		}
		parts = append(parts, "tags="+strings.Join(ts, ","))
	}
	if l, _ := m["link"].(map[string]any); l != nil {
		parts = append(parts, fmt.Sprintf("from=%s:%s/%s", text(l["kind"]), text(l["chat"]), text(l["message"])))
	}
	return strings.Join(parts, " ")
}

func (s *Server) addTask(args map[string]any) (string, error) {
	title, err := need(args, "title")
	if err != nil {
		return "", err
	}
	params := map[string]any{"title": title}
	for _, k := range []string{"notes", "due", "start_at", "agent", "prompt"} {
		if v := strings.TrimSpace(text(args[k])); v != "" {
			params[k] = v
		}
	}
	if params["start_at"] != nil && params["agent"] == nil {
		return "", errors.New("start_at starts an agent: name it with agent")
	}
	agendaParams(args, params)
	if chat := strings.TrimSpace(text(args["whatsapp_chat"])); chat != "" {
		params["link"] = map[string]any{"kind": "whatsapp", "chat": chat,
			"message": strings.TrimSpace(text(args["whatsapp_message"])), "label": strings.TrimSpace(text(args["whatsapp_label"]))}
	}
	// The caller's own space unless it says otherwise: a task an agent
	// plans is most often about the project it is in.
	switch space := strings.TrimSpace(text(args["space"])); space {
	case "none":
	case "":
		if s.Caller != "" {
			if here, err := s.where(); err == nil && text(here["workspace_id"]) != "" {
				params["workspace_id"] = text(here["workspace_id"])
			}
		}
	default:
		params["workspace_id"] = space
	}
	r, err := s.API.Call("task.create", params)
	if err != nil {
		return "", err
	}
	m, _ := r["task"].(map[string]any)
	return "added " + describeTask(m), nil
}

// agendaParams copies the agenda's fields an agent gave into a task.create
// or task.update's params: numbers as numbers, labels split on commas, and
// parent as the socket's parent_id. A text given empty is kept empty, which
// clears it on an update.
func agendaParams(args, params map[string]any) {
	for _, k := range []string{"duration", "priority"} {
		if n, ok := args[k].(float64); ok {
			params[k] = int(n)
		}
	}
	if n, ok := args["parent"].(float64); ok {
		params["parent_id"] = int64(n)
	}
	for _, k := range []string{"project", "repeat"} {
		if v, ok := args[k].(string); ok {
			params[k] = strings.TrimSpace(v)
		}
	}
	if v, ok := args["tags"].(string); ok {
		tags := []string{}
		for _, t := range strings.Split(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
		params["tags"] = tags
	}
}

func (s *Server) updateTask(args map[string]any) (string, error) {
	id, ok := args["task_id"].(float64)
	if !ok || id <= 0 {
		return "", errors.New("task_id is required")
	}
	params := map[string]any{"task_id": int64(id)}
	for _, k := range []string{"title", "notes", "status", "due", "start_at"} {
		if v, ok := args[k].(string); ok {
			params[k] = strings.TrimSpace(v)
		}
	}
	agendaParams(args, params)
	if len(params) == 1 {
		return "", errors.New("say what to change")
	}
	r, err := s.API.Call("task.update", params)
	if err != nil {
		return "", err
	}
	m, _ := r["task"].(map[string]any)
	return "changed " + describeTask(m), nil
}
