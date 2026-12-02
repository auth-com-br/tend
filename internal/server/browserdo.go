package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// Agents drive a browser with browser.do: read the page, take a snapshot of
// what can be acted on, click, type, press a key, scroll, run a script, take
// a screenshot, go back. Unlike the other browser commands, these need an
// answer, so a request goes to one browser — not every one attached — with
// an id, and waits for that browser's browser.reply.
//
// The owner chose (2026-12-01) that agents drive only tend-desktop's own
// browser tabs, with no confirmation per action; the window says so on the
// tab and can turn it off. A browser that can answer says so when it
// attaches (BrowserCanDo); an outside Chromium through the extension does
// not, and is never asked.
//
// The snapshot's shape follows Orca's (../orca/src/main/browser/
// snapshot-engine.ts): each element that can be acted on gets a ref, @e1,
// @e2…, kept by the page until the next snapshot, which is what click and
// type take.

// BrowserDo is the action that carries a request.
const BrowserDo = "do"

// BrowserOps are the requests a browser that answers takes. tabs, open,
// navigate, back, forward, reload, tab (select or close one) are about tabs;
// read, snapshot, screenshot, eval, wait about a page; click, type, press,
// scroll act on it.
var BrowserOps = map[string]bool{
	"tabs": true, "open": true, "navigate": true, "back": true, "forward": true, "reload": true, "tab": true,
	"read": true, "snapshot": true, "screenshot": true, "eval": true, "wait": true,
	"click": true, "type": true, "press": true, "scroll": true, "hover": true, "select": true,
}

// ErrNoBrowserControl is browser.do with no attached browser that answers.
var ErrNoBrowserControl = errors.New("no browser that agents can drive is attached: open tend-desktop (a browser tab opens when asked)")

// ErrBrowserGone is a request whose browser left before answering.
var ErrBrowserGone = errors.New("the browser went away before answering")

// MaxBrowserWait bounds a request: a page that never loads must not hold an
// agent's tool call for ever.
const MaxBrowserWait = 2 * time.Minute

// BrowserAnswer is what a browser said back: a result, or an error.
type BrowserAnswer struct {
	Result json.RawMessage
	Error  string
}

type browserWaiter struct {
	browser int
	ch      chan BrowserAnswer
}

// browserRequests are the requests waiting for an answer, by id, under
// their own lock.
type browserRequests struct {
	mu      sync.Mutex
	seq     uint64
	waiting map[string]browserWaiter
}

// AskBrowser sends one request to the browser that answers and waits for its
// answer, up to timeout (MaxBrowserWait at most). The most recently attached
// one is asked: a window opened again replaces the one before it.
func (s *Server) AskBrowser(op string, params json.RawMessage, timeout time.Duration) (json.RawMessage, error) {
	if !BrowserOps[op] {
		return nil, fmt.Errorf("browser: unknown op %q", op)
	}
	if timeout <= 0 || timeout > MaxBrowserWait {
		timeout = MaxBrowserWait
	}
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}

	h := &s.browsers
	h.mu.Lock()
	target, found := 0, false
	for id, b := range h.conns {
		if b.canDo && id > target {
			target, found = id, true
		}
	}
	if !found {
		h.mu.Unlock()
		return nil, ErrNoBrowserControl
	}
	b := h.conns[target]
	h.mu.Unlock()

	r := &s.browserReqs
	r.mu.Lock()
	if r.waiting == nil {
		r.waiting = map[string]browserWaiter{}
	}
	r.seq++
	id := "b" + strconv.FormatUint(r.seq, 10)
	w := browserWaiter{browser: target, ch: make(chan BrowserAnswer, 1)}
	r.waiting[id] = w
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.waiting, id)
		r.mu.Unlock()
	}()

	select {
	case b.ch <- BrowserCommand{Action: BrowserDo, ID: id, Op: op, Params: params}:
	default:
		return nil, errors.New("browser: too many requests waiting for the browser")
	}

	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case a := <-w.ch:
		if a.Error != "" {
			return nil, errors.New(a.Error)
		}
		if len(a.Result) == 0 {
			return json.RawMessage("null"), nil
		}
		return a.Result, nil
	case <-t.C:
		return nil, fmt.Errorf("browser: no answer to %s after %s", op, timeout.Round(time.Second))
	}
}

// BrowserReply hands a browser's answer to the request waiting for it. An
// answer nobody waits for any more (it timed out) is dropped.
func (s *Server) BrowserReply(id string, a BrowserAnswer) bool {
	r := &s.browserReqs
	r.mu.Lock()
	w, ok := r.waiting[id]
	r.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case w.ch <- a:
	default:
	}
	return true
}

// failBrowserRequests answers every request waiting on a browser that left,
// so its callers hear it at once rather than at their timeout.
func (s *Server) failBrowserRequests(browser int) {
	r := &s.browserReqs
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, w := range r.waiting {
		if w.browser == browser {
			select {
			case w.ch <- BrowserAnswer{Error: ErrBrowserGone.Error()}:
			default:
			}
		}
	}
}
