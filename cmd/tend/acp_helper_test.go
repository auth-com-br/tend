//go:build unix

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/acp"
	"github.com/auth-com-br/tend/internal/proto"
)

// fakeAutomation is an automation socket that keeps the chat reports it
// applies, in the order it applies them. holdFirst makes it wait a moment
// on the first report for a second connection and apply that one first,
// as two connections racing to a real server may be.
type fakeAutomation struct {
	path      string
	holdFirst bool

	mu      sync.Mutex
	applied []proto.ChatReport
	first   chan net.Conn
}

func newFakeAutomation(t *testing.T, holdFirst bool) *fakeAutomation {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "acph")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	f := &fakeAutomation{path: filepath.Join(dir, "api.sock"), holdFirst: holdFirst, first: make(chan net.Conn, 1)}
	l, err := net.Listen("unix", f.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		n := 0
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			n++
			if f.holdFirst && n == 1 {
				// Applied after a second report, if one comes soon.
				go func() {
					time.Sleep(300 * time.Millisecond)
					f.serve(conn)
				}()
				continue
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *fakeAutomation) serve(conn net.Conn) {
	defer conn.Close()
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Report proto.ChatReport `json:"report"`
		} `json:"params"`
	}
	_ = json.Unmarshal(line, &req)
	if req.Method == "pane.chat_report" {
		f.mu.Lock()
		f.applied = append(f.applied, req.Params.Report)
		f.mu.Unlock()
	}
	b, _ := json.Marshal(map[string]any{"id": req.ID, "result": map[string]any{}})
	_, _ = conn.Write(append(b, '\n'))
}

func (f *fakeAutomation) reports() []proto.ChatReport {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]proto.ChatReport(nil), f.applied...)
}

func testHelper(f *fakeAutomation) *acpHelper {
	return &acpHelper{name: "x", socket: f.path, pane: "p_1", out: io.Discard,
		chat: acp.NewChat(), answers: map[string]func(string){}, prompts: make(chan string, 1)}
}

// TestReportsReachTheServerInOrder: a report made after another is never
// applied before it. If it regresses, an older report — "working" — lands
// after the last one, and a chat whose agent has exited spins for ever.
func TestReportsReachTheServerInOrder(t *testing.T) {
	f := newFakeAutomation(t, true)
	h := testHelper(f)
	h.mu.Lock()
	h.chat.SetWorking(true)
	h.mu.Unlock()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); h.flush() }()
	time.Sleep(50 * time.Millisecond)
	h.mu.Lock()
	h.chat.SetWorking(false)
	h.mu.Unlock()
	go func() { defer wg.Done(); h.flush() }()
	wg.Wait()
	r := f.reports()
	if len(r) == 0 || r[len(r)-1].Working {
		t.Errorf("the last report applied is %+v of %d", r[len(r)-1], len(r))
	}
}

// TestAChatPaneIsOneBeforeItsAgentAnswers: the helper tells the server
// the pane is a chat pane before the agent has started, which may take
// seconds. If it regresses, what a window says while the agent starts is
// refused, or typed into the helper's log.
func TestAChatPaneIsOneBeforeItsAgentAnswers(t *testing.T) {
	defer func(d time.Duration) { acp.StartTimeout = d }(acp.StartTimeout)
	acp.StartTimeout = 2 * time.Second
	f := newFakeAutomation(t, false)
	t.Setenv("TEND_SOCKET_PATH", f.path)
	t.Setenv("TEND_PANE_ID", "p_1")
	// An agent that says nothing until the start timeout gives up on it.
	mute := filepath.Join(t.TempDir(), "mute")
	if err := os.WriteFile(mute, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = runACP([]string{mute})
		close(done)
	}()
	deadline := time.Now().Add(time.Second)
	for len(f.reports()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no report while the agent was starting")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r := f.reports()[0]; !r.Reset {
		t.Errorf("first report %+v", r)
	}
	<-done
	// The agent that did not start is said, and the chat is over.
	r := f.reports()
	if last := r[len(r)-1]; !last.Ended {
		t.Errorf("last report %+v", last)
	}
}
