package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/auth-com-br/tend/internal/acp"
	"github.com/auth-com-br/tend/internal/proto"
)

// `tend acp <agent>` is a chat pane's program: it speaks the Agent Client
// Protocol to the agent's adapter (claude-agent-acp, codex-acp, or any
// command that speaks ACP) and tells the server the chat, which the
// windows draw. It runs in an ordinary pane, so the pane's layout,
// persistence and handoff are a terminal's; what the terminal shows is a
// plain log, which is all the TUI has of a chat ("nada de chat no tui"),
// and a line typed into it is a prompt.
//
// The helper owns the conversation. The server keeps what it was last
// told, and a new server (after `tend handoff`) is told it all again.

// acpReportEvery bounds how often the chat is reported: a streamed answer
// is many chunks a second, and one report per chunk would be one window
// refresh per chunk.
const acpReportEvery = 50 * time.Millisecond

// acpRetry is how soon the helper tries the server again when it is gone:
// a handoff takes a moment.
const acpRetry = 300 * time.Millisecond

type acpHelper struct {
	name   string
	socket string
	pane   string
	out    io.Writer

	// flushMu makes reports one at a time, each sent before the next is
	// made: two on their own connections could reach the server in either
	// order, and an older one applied last — "working", after the agent
	// exited — would stay.
	flushMu sync.Mutex

	mu      sync.Mutex
	chat    *acp.Chat
	answers map[string]func(string)
	// reset is a server that has not been told the whole chat: the first,
	// or a new one after a handoff, or one a report failed to reach.
	reset bool
	// state is the agent state last reported, "" when the server has not
	// been told one.
	state string

	agent   *acp.Agent
	prompts chan string
}

func runACP(args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: tend acp <claude|codex|command> — a chat pane's program, opened by tend-desktop's New chat")
	}
	h := &acpHelper{
		name:    args[0],
		socket:  os.Getenv("TEND_SOCKET_PATH"),
		pane:    os.Getenv("TEND_PANE_ID"),
		out:     os.Stdout,
		chat:    acp.NewChat(),
		answers: map[string]func(string){},
		reset:   true,
		prompts: make(chan string, 64),
	}
	dir, _ := os.Getwd()
	h.log("tend acp: %s in %s", h.name, dir)

	// The pane is a chat pane from now, not once the agent has started,
	// which may take seconds: what windows say meanwhile waits for it.
	h.flush()
	argv, err := acp.Resolve(h.name)
	if err == nil {
		var stderr tailBuffer
		h.agent, err = acp.Start(context.Background(), argv, dir, &stderr, h.update, h.ask)
		if err != nil && stderr.String() != "" {
			err = fmt.Errorf("%w\n%s", err, stderr.String())
		}
		if err == nil {
			defer h.agent.Close()
			return h.run(&stderr)
		}
	}
	h.mu.Lock()
	h.chat.System("The agent did not start: " + err.Error())
	h.chat.End()
	h.mu.Unlock()
	h.log("%v", err)
	h.flush()
	return err
}

// run serves the agent until it exits. The server is followed only from
// here, with the agent there to take what windows say.
func (h *acpHelper) run(stderr *tailBuffer) error {
	if h.socket != "" && h.pane != "" {
		go h.follow()
		go h.reporter()
	}
	h.log("ready: say something in the chat, or type a line here")
	go h.turns()
	go h.readStdin()
	<-h.agent.Done()
	h.mu.Lock()
	h.chat.Answered()
	h.chat.SetWorking(false)
	h.chat.System("The agent exited.")
	h.chat.End()
	h.mu.Unlock()
	h.flush()
	if s := stderr.String(); s != "" {
		h.log("%s", s)
	}
	return errors.New("the agent exited")
}

func (h *acpHelper) log(format string, args ...any) {
	fmt.Fprintf(h.out, format+"\r\n", args...)
}

func (h *acpHelper) update(u json.RawMessage) {
	h.mu.Lock()
	h.chat.Update(u)
	h.mu.Unlock()
}

func (h *acpHelper) ask(q proto.ChatQuestion, answer func(string)) {
	h.mu.Lock()
	h.answers[q.ID] = answer
	h.chat.Ask(q)
	h.mu.Unlock()
	h.log("? %s — answer it in the chat", q.Title)
}

func (h *acpHelper) answer(question, option string) {
	h.mu.Lock()
	f := h.answers[question]
	delete(h.answers, question)
	if q := h.chat.Question(); q != nil && q.ID == question {
		h.chat.Answered()
	}
	h.mu.Unlock()
	if f != nil {
		f(option)
	}
}

func (h *acpHelper) cancel() {
	h.agent.Cancel()
	h.mu.Lock()
	h.answers = map[string]func(string){}
	h.chat.Answered()
	h.mu.Unlock()
}

// turns says the prompts to the agent one at a time: a prompt sent while
// the agent works waits for the turn to end, as typing ahead in a terminal
// does.
func (h *acpHelper) turns() {
	for text := range h.prompts {
		h.mu.Lock()
		h.chat.User(text)
		h.chat.SetWorking(true)
		h.mu.Unlock()
		h.log("› %s", text)
		stop, err := h.agent.Prompt(text)
		h.mu.Lock()
		said := h.chat.Said()
		h.chat.SetWorking(false)
		h.chat.Answered()
		switch {
		case err != nil:
			h.chat.System("The agent failed: " + err.Error())
		case stop == "cancelled":
			h.chat.System("Stopped.")
		case stop != "" && stop != "end_turn":
			h.chat.System("The turn ended: " + stop)
		}
		h.mu.Unlock()
		if said != "" {
			h.log("%s", strings.ReplaceAll(said, "\n", "\r\n"))
		}
		if err != nil {
			h.log("error: %v", err)
		}
	}
}

func (h *acpHelper) readStdin() {
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			h.prompts <- line
		}
	}
}

// follow keeps a stream of the pane's chat inputs open on the automation
// socket, taking what windows said each time it is woken, and starting
// again when the server goes (a handoff) — a new server is then told the
// whole chat.
func (h *acpHelper) follow() {
	for {
		conn, err := net.Dial("unix", h.socket)
		if err != nil {
			time.Sleep(acpRetry)
			continue
		}
		req, _ := json.Marshal(map[string]any{"id": "follow", "method": "events.subscribe",
			"params": map[string]any{"kinds": []string{"pane.chat_input"}, "pane_id": h.pane}})
		r := bufio.NewReader(conn)
		if _, err := conn.Write(append(req, '\n')); err == nil {
			if _, err = r.ReadString('\n'); err == nil {
				// Under flushMu: a whole report still on its way to the old
				// server must not, when it returns, mark this one told.
				h.flushMu.Lock()
				h.mu.Lock()
				h.reset, h.state = true, ""
				h.mu.Unlock()
				h.flushMu.Unlock()
				// Told first, then asked: the server learns this is a chat
				// pane from the report, and a window's input sent before
				// it would have been refused.
				h.flush()
				h.take()
				for {
					if _, err := r.ReadString('\n'); err != nil {
						break
					}
					h.take()
				}
			}
		}
		_ = conn.Close()
		time.Sleep(acpRetry)
	}
}

// take does what windows said.
func (h *acpHelper) take() {
	res, err := h.call("pane.chat_take", map[string]any{"pane_id": h.pane})
	if err != nil {
		return
	}
	var r struct {
		Inputs []proto.ChatInput `json:"inputs"`
	}
	_ = json.Unmarshal(res, &r)
	for _, in := range r.Inputs {
		switch in.Kind {
		case "prompt":
			if strings.TrimSpace(in.Text) != "" {
				h.prompts <- in.Text
			}
		case "answer":
			h.answer(in.Question, in.Option)
		case "cancel":
			h.cancel()
		}
	}
}

func (h *acpHelper) reporter() {
	t := time.NewTicker(acpReportEvery)
	defer t.Stop()
	for range t.C {
		h.flush()
	}
}

// flush tells the server what changed, and the agent's state when it did.
func (h *acpHelper) flush() {
	if h.socket == "" || h.pane == "" {
		return
	}
	h.flushMu.Lock()
	defer h.flushMu.Unlock()
	h.mu.Lock()
	all := h.reset
	r, changed := h.chat.Report(all)
	state := "idle"
	switch {
	case r.Question != nil:
		state = "blocked"
	case r.Working:
		state = "working"
	}
	stateChanged := state != h.state
	h.mu.Unlock()
	if changed {
		r.Agent = h.name
		if _, err := h.call("pane.chat_report", map[string]any{"pane_id": h.pane, "report": r}); err != nil {
			// What was in this report is told again, all of it, when the
			// server is reached.
			h.mu.Lock()
			h.reset = true
			h.mu.Unlock()
			return
		}
		if all {
			h.mu.Lock()
			h.reset = false
			h.mu.Unlock()
		}
	}
	if stateChanged {
		seq := uint64(time.Now().UnixNano())
		if _, err := h.call("pane.report_agent", map[string]any{"pane_id": h.pane, "source": "tend:acp",
			"agent": h.name, "state": state, "seq": seq}); err == nil {
			h.mu.Lock()
			h.state = state
			h.mu.Unlock()
		}
	}
}

// call is one call on the automation socket.
func (h *acpHelper) call(method string, params any) (json.RawMessage, error) {
	conn, err := net.DialTimeout("unix", h.socket, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	req, err := json.Marshal(map[string]any{"id": "acp", "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return nil, err
	}
	line, err := bufio.NewReaderSize(conn, 1<<16).ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(line, &out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, errors.New(out.Error.Message)
	}
	return out.Result, nil
}

// tailBuffer keeps the last lines an adapter wrote to stderr: its debug
// chatter would bury the log, and only matters when it fails.
type tailBuffer struct {
	mu    sync.Mutex
	lines []string
	part  string
}

const tailLines = 20

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.part + string(p)
	parts := strings.Split(s, "\n")
	b.part = parts[len(parts)-1]
	b.lines = append(b.lines, parts[:len(parts)-1]...)
	if n := len(b.lines); n > tailLines {
		b.lines = b.lines[n-tailLines:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\r\n")
}
