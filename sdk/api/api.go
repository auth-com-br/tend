// Package api calls a tend session's automation socket, the door every plugin
// and script uses to change the session.
//
// The wire is newline-delimited JSON: one request {"id","method","params"},
// one answer {"id","result"} or {"id","error":{"code","message"}}. That is
// internal/api's protocol; this package is its client for code outside this
// repository, which cannot import internal/api.
package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"

	iapi "github.com/auth-com-br/tend/internal/api"
	"github.com/auth-com-br/tend/internal/transport"
)

// Environment a pane's program and a plugin's command are given.
const (
	EnvSocketPath = iapi.EnvSocketPath
	EnvPaneID     = iapi.EnvPaneID
)

// Methods a plugin is likely to call. Every method is reachable through Call
// by name; these are named here so a plugin is not the one to misspell them.
const (
	MethodNotificationShow = iapi.MethodNotificationShow
	MethodTaskList         = iapi.MethodTaskList
	MethodTaskCreate       = iapi.MethodTaskCreate
	MethodTaskUpdate       = iapi.MethodTaskUpdate
	MethodTaskDelete       = iapi.MethodTaskDelete
	MethodPluginList       = iapi.MethodPluginList
)

// DefaultTimeout bounds a call when the context has no deadline of its own. A
// server that has stopped answering must fail the plugin, not hang it.
const DefaultTimeout = 30 * time.Second

// Error is a call the server refused, with the code a plugin can switch on.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// ErrNoSession means no session answers at the socket: tend is not running,
// or not under that name.
var ErrNoSession = errors.New("tend: no session is running at that socket")

// Client calls one session's automation socket. The zero value calls the
// session the process was started in (TEND_SOCKET_PATH), or the default
// session when it was started outside tend.
type Client struct {
	// Path is the socket; empty means SocketPath("").
	Path string
}

// SocketPath is the socket to call: TEND_SOCKET_PATH when tend set it, which
// is the session that started this process, else the named session's.
func SocketPath(session string) (string, error) {
	if session == "" {
		if p := os.Getenv(EnvSocketPath); p != "" {
			return p, nil
		}
	}
	return transport.APISocketPath(session)
}

// Call makes one request and decodes its result into result, which may be nil
// when the answer does not matter. A refusal is an *Error.
func (c Client) Call(ctx context.Context, method string, params, result any) error {
	path := c.Path
	if path == "" {
		p, err := SocketPath("")
		if err != nil {
			return err
		}
		path = p
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		// No file is a session never started; a refusal is one whose server
		// died and left its socket behind. Both mean nobody is there.
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
			return fmt.Errorf("%w (%s)", ErrNoSession, path)
		}
		return fmt.Errorf("tend: connecting to %s: %w", path, err)
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(DefaultTimeout)
	}
	_ = conn.SetDeadline(deadline)
	// A cancelled context ends the read now rather than at the deadline.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	req := map[string]any{"id": "plugin", "method": method}
	if params != nil {
		req["params"] = params
	}
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("tend: %s: %w", method, err)
	}
	reply, err := bufio.NewReaderSize(conn, 1<<16).ReadBytes('\n')
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("tend: %s: the server did not answer: %w", method, err)
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.Unmarshal(reply, &out); err != nil {
		return fmt.Errorf("tend: %s: the answer could not be read: %w", method, err)
	}
	if out.Error != nil {
		return out.Error
	}
	if result == nil || len(out.Result) == 0 {
		return nil
	}
	return json.Unmarshal(out.Result, result)
}

// Notify shows a notification in the session, as `tend notify` does.
func (c Client) Notify(ctx context.Context, title, body string) error {
	return c.Call(ctx, MethodNotificationShow, map[string]any{"title": title, "body": body}, nil)
}
