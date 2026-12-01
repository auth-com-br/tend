package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeSession listens where a session would and answers each request with
// what answer returns for it. The directory is made short on purpose: a Unix
// socket path over 108 bytes fails to bind, and t.TempDir's can be longer.
func fakeSession(t *testing.T, answer func(req map[string]any) map[string]any) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "sdk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "api.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				line, err := bufio.NewReader(conn).ReadBytes('\n')
				if err != nil {
					return
				}
				var req map[string]any
				if json.Unmarshal(line, &req) != nil {
					return
				}
				out, _ := json.Marshal(answer(req))
				conn.Write(append(out, '\n'))
			}()
		}
	}()
	return path
}

// TestAPluginCallsTheSessionAndReadsItsResult: a call sends the method and its
// params on one line and decodes the result into the caller's value. If it
// regresses, every plugin built outside this repository loses its way into
// the session — the calendar cannot make the task that starts an agent.
func TestAPluginCallsTheSessionAndReadsItsResult(t *testing.T) {
	var got map[string]any
	path := fakeSession(t, func(req map[string]any) map[string]any {
		got = req
		return map[string]any{"id": req["id"], "result": map[string]any{"tasks": []any{map[string]any{"task_id": "t_1"}}}}
	})
	var out struct {
		Tasks []struct {
			ID string `json:"task_id"`
		} `json:"tasks"`
	}
	err := Client{Path: path}.Call(context.Background(), MethodTaskList, map[string]any{"status": "todo"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if got["method"] != "task.list" || got["params"].(map[string]any)["status"] != "todo" {
		t.Errorf("sent %v", got)
	}
	if len(out.Tasks) != 1 || out.Tasks[0].ID != "t_1" {
		t.Errorf("decoded %+v", out)
	}
}

// TestARefusalCarriesTheServersCode: an error answer is an *Error with the
// code the server gave, so a plugin can tell "no such task" from a broken
// session. If it regresses, every refusal reads the same to a plugin.
func TestARefusalCarriesTheServersCode(t *testing.T) {
	path := fakeSession(t, func(req map[string]any) map[string]any {
		return map[string]any{"id": req["id"], "error": map[string]any{"code": "task_not_found", "message": "no task t_9"}}
	})
	err := Client{Path: path}.Call(context.Background(), MethodTaskDelete, map[string]any{"task_id": "t_9"}, nil)
	var refused *Error
	if !errors.As(err, &refused) || refused.Code != "task_not_found" {
		t.Fatalf("got %v", err)
	}
}

// TestNoSessionIsSaidAsSuch: calling a socket nobody listens on is
// ErrNoSession, which a plugin's daemon checks to wait for tend rather than
// die. If it regresses, a plugin started before tend's server crashes on its
// first call instead of retrying.
func TestNoSessionIsSaidAsSuch(t *testing.T) {
	dir, err := os.MkdirTemp("", "sdk")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	err = Client{Path: filepath.Join(dir, "gone.sock")}.Notify(context.Background(), "t", "b")
	if !errors.Is(err, ErrNoSession) {
		t.Fatalf("got %v", err)
	}
}

// TestTheZeroClientCallsTheSessionThatStartedIt: with no path, the client
// calls TEND_SOCKET_PATH, so a plugin run by a named session answers to that
// session and not the default one. If it regresses, a plugin in session
// "work" changes session "default" behind the owner's back.
func TestTheZeroClientCallsTheSessionThatStartedIt(t *testing.T) {
	called := make(chan string, 1)
	path := fakeSession(t, func(req map[string]any) map[string]any {
		called <- req["method"].(string)
		return map[string]any{"id": req["id"], "result": map[string]any{}}
	})
	t.Setenv(EnvSocketPath, path)
	if err := (Client{}).Notify(context.Background(), "reply waiting", "Maria"); err != nil {
		t.Fatal(err)
	}
	if m := <-called; m != MethodNotificationShow {
		t.Errorf("called %q", m)
	}
}

// TestACancelledCallReturnsAtOnce: a server that never answers holds the call
// only until the caller's context ends. If it regresses, a plugin's MCP tool
// hangs the agent for the whole default timeout.
func TestACancelledCallReturnsAtOnce(t *testing.T) {
	path := fakeSession(t, func(req map[string]any) map[string]any {
		time.Sleep(10 * time.Second)
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	began := time.Now()
	err := Client{Path: path}.Call(ctx, MethodTaskList, nil, nil)
	if err == nil || time.Since(began) > 5*time.Second {
		t.Fatalf("returned %v after %v", err, time.Since(began))
	}
}
