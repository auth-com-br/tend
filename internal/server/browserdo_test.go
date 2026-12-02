package server

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// answer plays the browser: it takes the next request and replies with what
// reply returns for it.
func answer(t *testing.T, s *Server, cmds <-chan BrowserCommand, reply func(BrowserCommand) BrowserAnswer) {
	t.Helper()
	go func() {
		for cmd := range cmds {
			if cmd.Action != BrowserDo {
				continue
			}
			s.BrowserReply(cmd.ID, reply(cmd))
		}
	}()
}

// TestAnAgentsRequestGetsTheBrowsersAnswer: browser.do waits for the browser
// that answers and returns what it said; an error from the page is the
// request's error. If it regresses, an agent's click or snapshot returns
// nothing, or a page that failed looks like one that worked.
func TestAnAgentsRequestGetsTheBrowsersAnswer(t *testing.T) {
	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cmds, detach := s.AttachBrowserWith("tend-desktop", true)
	defer detach()
	answer(t, s, cmds, func(c BrowserCommand) BrowserAnswer {
		if c.Op == "click" {
			return BrowserAnswer{Error: "no element @e9 on the page: take a snapshot"}
		}
		var p map[string]any
		_ = json.Unmarshal(c.Params, &p)
		return BrowserAnswer{Result: json.RawMessage(`{"title":"Login","asked":"` + p["what"].(string) + `"}`)}
	})

	res, err := s.AskBrowser("read", json.RawMessage(`{"what":"text"}`), time.Second)
	if err != nil || !strings.Contains(string(res), `"asked":"text"`) {
		t.Fatalf("read: %s %v", res, err)
	}
	if _, err := s.AskBrowser("click", json.RawMessage(`{"ref":"@e9"}`), time.Second); err == nil || !strings.Contains(err.Error(), "@e9") {
		t.Errorf("click: %v", err)
	}
	if _, err := s.AskBrowser("format_disk", nil, time.Second); err == nil {
		t.Error("an op that is not one is refused")
	}
}

// TestOnlyABrowserThatAnswersIsAsked: the extension's Chromium follows
// commands but cannot answer, and is never sent a request; with only it
// attached, browser.do says no browser can be driven. If it regresses, an
// agent's request waits two minutes for a browser that will never answer.
func TestOnlyABrowserThatAnswersIsAsked(t *testing.T) {
	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	outside, detach := s.AttachBrowser("tend browser")
	defer detach()
	if _, err := s.AskBrowser("tabs", nil, time.Second); !errors.Is(err, ErrNoBrowserControl) {
		t.Fatalf("with only the extension's: %v", err)
	}
	select {
	case c := <-outside:
		t.Errorf("the extension's browser got %+v", c)
	default:
	}
	if n, err := s.SendBrowser(BrowserCommand{Action: BrowserOpen, URL: "https://example.com"}); err != nil || n != 1 {
		t.Errorf("commands still reach it: %d %v", n, err)
	}
}

// TestABrowserThatLeavesAnswersAtOnce: a request waiting on a browser that
// detaches fails then, not at its timeout; one nobody answers times out.
// If it regresses, closing the window holds an agent's tool call for two
// minutes.
func TestABrowserThatLeavesAnswersAtOnce(t *testing.T) {
	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cmds, detach := s.AttachBrowserWith("tend-desktop", true)
	go func() {
		<-cmds // takes the request and leaves without answering
		detach()
	}()
	began := time.Now()
	if _, err := s.AskBrowser("snapshot", nil, 30*time.Second); err == nil || !strings.Contains(err.Error(), "went away") {
		t.Fatalf("gone: %v", err)
	}
	if time.Since(began) > 5*time.Second {
		t.Errorf("took %v to say the browser left", time.Since(began))
	}

	cmds2, detach2 := s.AttachBrowserWith("tend-desktop", true)
	defer detach2()
	go func() { <-cmds2 }()
	if _, err := s.AskBrowser("read", nil, 100*time.Millisecond); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Errorf("silent: %v", err)
	}
	if s.BrowserReply("b999", BrowserAnswer{}) {
		t.Error("an answer to a request nobody waits for was taken")
	}
}

// TestTheNewestWindowIsTheOneDriven: with two windows attached (one opened
// again before the old one left), the request goes to the newest only.
// If it regresses, an agent clicks in a window the owner closed a moment ago.
func TestTheNewestWindowIsTheOneDriven(t *testing.T) {
	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old, d1 := s.AttachBrowserWith("tend-desktop", true)
	defer d1()
	newer, d2 := s.AttachBrowserWith("tend-desktop", true)
	defer d2()
	answer(t, s, newer, func(BrowserCommand) BrowserAnswer { return BrowserAnswer{Result: json.RawMessage(`"newer"`)} })
	res, err := s.AskBrowser("tabs", nil, time.Second)
	if err != nil || string(res) != `"newer"` {
		t.Fatalf("answered %s %v", res, err)
	}
	select {
	case c := <-old:
		t.Errorf("the older window got %+v", c)
	default:
	}
}
