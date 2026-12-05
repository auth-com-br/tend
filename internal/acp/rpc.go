// Package acp speaks the Agent Client Protocol (agentclientprotocol.com) as
// its client: the side an editor is, here a chat pane's helper (`tend acp`).
// It holds no server and no terminal; it is a connection and a chat model,
// testable on their own.
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// ErrClosed is a call that will not be answered: the agent's output ended.
var ErrClosed = errors.New("acp: the agent is gone")

// Handler receives what the agent says unasked.
//
// Notify is called on the connection's reader, in order — chunks of an
// answer must be folded in the order they came — and must not block for
// long. Request is called on a goroutine of its own, because answering one
// (a permission request) waits for a person, and the reader must go on
// reading meanwhile: the agent may say more while it waits.
type Handler interface {
	Notify(method string, params json.RawMessage)
	Request(id json.RawMessage, method string, params json.RawMessage)
}

// RPCError is the agent refusing a call.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("acp: %s (%d)", e.Message, e.Code) }

// Conn is JSON-RPC 2.0 over newline-delimited JSON, as ACP's stdio
// transport is.
type Conn struct {
	h Handler

	wmu sync.Mutex
	w   io.Writer

	mu      sync.Mutex
	next    int64
	pending map[string]chan reply
	err     error
	done    chan struct{}
}

type reply struct {
	result json.RawMessage
	err    error
}

// message is any line: a call or notification has a method, a reply has a
// result or an error. The id is kept raw: the agent's ids are echoed exactly
// as they came — the real claude-agent-acp's first request is id 0, which a
// decoder into an int pointer or an omitempty field loses.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// NewConn reads r until it ends and writes to w.
func NewConn(r io.Reader, w io.Writer, h Handler) *Conn {
	c := &Conn{h: h, w: w, pending: map[string]chan reply{}, done: make(chan struct{})}
	go c.read(r)
	return c
}

// Done is closed when the agent's output has ended.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err is why it ended: nil for a plain end of output.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conn) read(r io.Reader) {
	// A reader rather than a scanner: one line can be an edit's whole file,
	// past any fixed buffer.
	br := bufio.NewReader(r)
	var err error
	for {
		var line []byte
		line, err = br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			c.dispatch(line)
		}
		if err != nil {
			break
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	c.mu.Lock()
	c.err = err
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()
	for _, ch := range pending {
		ch <- reply{err: ErrClosed}
	}
	close(c.done)
}

func (c *Conn) dispatch(line []byte) {
	var m message
	if json.Unmarshal(line, &m) != nil {
		// Not JSON: an adapter printing to the wrong stream. Passing over
		// it keeps the conversation; ending on it would lose it to a log line.
		return
	}
	switch {
	case m.Method != "" && len(m.ID) > 0:
		go c.h.Request(m.ID, m.Method, m.Params)
	case m.Method != "":
		c.h.Notify(m.Method, m.Params)
	case len(m.ID) > 0:
		c.mu.Lock()
		ch := c.pending[string(m.ID)]
		delete(c.pending, string(m.ID))
		c.mu.Unlock()
		if ch == nil {
			return
		}
		if m.Error != nil {
			ch <- reply{err: m.Error}
			return
		}
		ch <- reply{result: m.Result}
	}
}

func (c *Conn) write(m message) error {
	m.JSONRPC = "2.0"
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err = c.w.Write(append(b, '\n'))
	return err
}

func raw(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

// Call asks the agent and waits for its answer, the context or the end of
// the connection.
func (c *Conn) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	p, err := raw(params)
	if err != nil {
		return nil, err
	}
	ch := make(chan reply, 1)
	c.mu.Lock()
	if c.pending == nil {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.next++
	id := json.RawMessage(strconv.FormatInt(c.next, 10))
	c.pending[string(id)] = ch
	c.mu.Unlock()
	if err := c.write(message{ID: id, Method: method, Params: p}); err != nil {
		c.forget(id)
		return nil, err
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-ctx.Done():
		c.forget(id)
		return nil, ctx.Err()
	}
}

func (c *Conn) forget(id json.RawMessage) {
	c.mu.Lock()
	if c.pending != nil {
		delete(c.pending, string(id))
	}
	c.mu.Unlock()
}

// Notify tells the agent something that has no answer (session/cancel).
func (c *Conn) Notify(method string, params any) error {
	p, err := raw(params)
	if err != nil {
		return err
	}
	return c.write(message{Method: method, Params: p})
}

// Reply answers one of the agent's requests, with its id as it came.
func (c *Conn) Reply(id json.RawMessage, result any) error {
	r, err := raw(result)
	if err != nil {
		return err
	}
	if r == nil {
		r = json.RawMessage("null")
	}
	return c.write(message{ID: id, Result: r})
}

// ReplyError refuses one of the agent's requests (a method this client does
// not offer).
func (c *Conn) ReplyError(id json.RawMessage, code int, msg string) error {
	return c.write(message{ID: id, Error: &RPCError{Code: code, Message: msg}})
}
