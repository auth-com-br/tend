package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// peer is the other end of a Conn: what the Conn writes is read from out,
// and what the peer says is written to in.
type peer struct {
	in  *io.PipeWriter
	out *bufio.Scanner
}

func (p *peer) say(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(p.in, line+"\n"); err != nil {
		t.Fatal(err)
	}
}

func (p *peer) read(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	if !p.out.Scan() {
		t.Fatal("the connection wrote nothing")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(p.out.Bytes(), &m); err != nil {
		t.Fatalf("%s: %v", p.out.Bytes(), err)
	}
	return m
}

type recorder struct {
	mu       sync.Mutex
	notes    []string
	requests chan [3]string
}

func (r *recorder) Notify(method string, params json.RawMessage) {
	r.mu.Lock()
	r.notes = append(r.notes, method)
	r.mu.Unlock()
}

func (r *recorder) Request(id json.RawMessage, method string, params json.RawMessage) {
	r.requests <- [3]string{string(id), method, string(params)}
}

func pair(t *testing.T) (*Conn, *peer, *recorder) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	rec := &recorder{requests: make(chan [3]string, 4)}
	c := NewConn(inR, outW, rec)
	t.Cleanup(func() { _ = inW.Close(); _ = outR.Close() })
	return c, &peer{in: inW, out: bufio.NewScanner(outR)}, rec
}

// TestACallIsAnsweredByItsID: two calls in flight, answered in the other
// order, each get their own answer. If it regresses, a prompt's end is taken
// for another request's reply and the chat shows a turn ending that has not.
func TestACallIsAnsweredByItsID(t *testing.T) {
	c, p, _ := pair(t)
	got := make(chan string, 2)
	for _, m := range []string{"a", "b"} {
		go func() {
			r, err := c.Call(context.Background(), m, nil)
			if err != nil {
				got <- m + ":" + err.Error()
				return
			}
			got <- m + "=" + string(r)
		}()
	}
	ids := map[string]string{}
	for i := 0; i < 2; i++ {
		m := p.read(t)
		var method string
		_ = json.Unmarshal(m["method"], &method)
		ids[method] = string(m["id"])
	}
	p.say(t, `{"jsonrpc":"2.0","id":`+ids["b"]+`,"result":"B"}`)
	p.say(t, `{"jsonrpc":"2.0","id":`+ids["a"]+`,"result":"A"}`)
	want := map[string]bool{`a="A"`: true, `b="B"`: true}
	for i := 0; i < 2; i++ {
		if g := <-got; !want[g] {
			t.Errorf("got %s", g)
		}
	}
}

// TestAnErrorReplyIsAnError: the agent refusing a call is an error carrying
// its message. If it regresses, a refused prompt looks like a turn that ended
// with nothing said.
func TestAnErrorReplyIsAnError(t *testing.T) {
	c, p, _ := pair(t)
	done := make(chan error, 1)
	go func() {
		_, err := c.Call(context.Background(), "x", nil)
		done <- err
	}()
	m := p.read(t)
	p.say(t, `{"jsonrpc":"2.0","id":`+string(m["id"])+`,"error":{"code":-32601,"message":"no such thing"}}`)
	if err := <-done; err == nil || !strings.Contains(err.Error(), "no such thing") {
		t.Errorf("got %v", err)
	}
}

// TestARequestWithIDZeroIsRepliedWithIDZero: the agent's own requests are
// answered with the id they came with, whatever it is — the real
// claude-agent-acp numbered its permission request 0. If it regresses, the
// agent never learns the user's answer and the turn hangs.
func TestARequestWithIDZeroIsRepliedWithIDZero(t *testing.T) {
	c, p, rec := pair(t)
	p.say(t, `{"jsonrpc":"2.0","id":0,"method":"session/request_permission","params":{"x":1}}`)
	r := <-rec.requests
	if r[0] != "0" || r[1] != "session/request_permission" || r[2] != `{"x":1}` {
		t.Fatalf("got %q", r)
	}
	// An io.Pipe holds nothing: the reply is written while it is read.
	replied := make(chan error, 1)
	go func() { replied <- c.Reply(json.RawMessage(r[0]), map[string]string{"ok": "yes"}) }()
	m := p.read(t)
	if err := <-replied; err != nil {
		t.Fatal(err)
	}
	if string(m["id"]) != "0" || string(m["result"]) != `{"ok":"yes"}` {
		t.Errorf("replied %v", m)
	}
}

// TestCallsEndWhenThePeerGoes: when the agent's output ends, a call waiting
// for it ends too. If it regresses, the helper waits for ever on an agent
// that has died, and the chat says "working" with nothing behind it.
func TestCallsEndWhenThePeerGoes(t *testing.T) {
	c, p, _ := pair(t)
	done := make(chan error, 1)
	go func() {
		_, err := c.Call(context.Background(), "x", nil)
		done <- err
	}()
	p.read(t)
	_ = p.in.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the call never ended")
	}
	<-c.Done()
}

// TestUnknownLinesAreSkipped: a line that is not JSON — an adapter printing
// to the wrong stream — is passed over, and what follows is still read. If
// it regresses, one stray line ends the conversation.
func TestUnknownLinesAreSkipped(t *testing.T) {
	_, p, rec := pair(t)
	p.say(t, `loading…`)
	p.say(t, `{"jsonrpc":"2.0","method":"session/update","params":{}}`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec.mu.Lock()
		n := len(rec.notes)
		rec.mu.Unlock()
		if n == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the notification after the stray line was not read")
}
