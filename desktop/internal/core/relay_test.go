package core

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// reportAgent makes a pane an agent in the given state, as its hook would.
func reportAgent(t *testing.T, s *Session, pane uint64, state string, seq int) {
	t.Helper()
	call := fmt.Sprintf(`{"pane_id":"p_%d","source":"tend:claude","agent":"claude","state":%q,"seq":%d}`, pane, state, seq)
	if out, err := exec.Command(tendBin, "api", "-s", s.Name(), "pane.report_agent", call).CombinedOutput(); err != nil {
		t.Fatalf("pane.report_agent: %v\n%s", err, out)
	}
}

// paneRead is a pane's screen as the server has it: the window draws only
// the space it shows, and the agent written to is in another.
func paneRead(t *testing.T, s *Session, pane uint64) string {
	t.Helper()
	out, err := exec.Command(tendBin, "api", "-s", s.Name(), "pane.read",
		fmt.Sprintf(`{"pane_id":"p_%d","source":"visible"}`, pane)).CombinedOutput()
	if err != nil {
		t.Fatalf("pane.read: %v\n%s", err, out)
	}
	return string(out)
}

// twoAgents is a session with an agent in each of two spaces, the first in
// focus.
func twoAgents(t *testing.T) (s *Session, here, there uint64) {
	t.Helper()
	s = openTest(t)
	here = s.State().Focus
	if err := s.NewWorkspace(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second space's pane", func() bool {
		f := s.State().Focus
		return f != 0 && f != here
	})
	there = s.State().Focus
	reportAgent(t, s, here, "idle", 1)
	reportAgent(t, s, there, "idle", 1)
	if err := s.JumpToPane(here); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first agent in focus", func() bool { return s.State().Focus == here })
	waitFor(t, "both panes known as agents", func() bool {
		if err := s.OpenSendBox(0); err != nil {
			t.Fatal(err)
		}
		b := s.State().SendBox
		return b != nil && len(b.Targets) == 2
	})
	if err := s.CloseSendBox(); err != nil {
		t.Fatal(err)
	}
	return s, here, there
}

// TestSendTargetsListEveryAgent: the box lists the agents of every space,
// the one in focus marked as itself. If it regresses, @ offers only the
// agents of the space one is in — none of the others the feature is for.
func TestSendTargetsListEveryAgent(t *testing.T) {
	s, here, there := twoAgents(t)
	if err := s.OpenSendBox(0); err != nil {
		t.Fatal(err)
	}
	b := s.State().SendBox
	if b == nil {
		t.Fatal("no box")
	}
	seen := map[uint64]SendTarget{}
	for _, tg := range b.Targets {
		seen[tg.Pane] = tg
	}
	if !seen[here].Self || seen[there].Self || seen[there].Agent != "claude" || seen[there].Space == "" || seen[there].State != "idle" {
		t.Errorf("targets %+v", b.Targets)
	}
	if err := s.CloseSendBox(); err != nil || s.State().SendBox != nil {
		t.Errorf("the box stayed open: %v", err)
	}
}

// TestSendToAgentTypesIntoTheTarget: a request sent from the box reaches
// the other agent's pane, headed by where it came from, and closes the box.
// If it regresses, F2's Enter does nothing.
func TestSendToAgentTypesIntoTheTarget(t *testing.T) {
	s, _, there := twoAgents(t)
	if err := s.OpenSendBox(0); err != nil {
		t.Fatal(err)
	}
	if err := s.SendToAgent(there, "echo relayed-request", false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the request in the other pane", func() bool {
		return strings.Contains(paneRead(t, s, there), "relayed-request")
	})
	if b := s.State().SendBox; b != nil {
		t.Errorf("the box stayed open: %+v", b)
	}
}

// TestReplyNeedsAnAgentInFocus: Ctrl+Enter from a plain shell is refused in
// the box, which stays open; Enter still works. If it regresses, the answer
// is lost, or typed into a shell.
func TestReplyNeedsAnAgentInFocus(t *testing.T) {
	s := openTest(t)
	shell := s.State().Focus
	if err := s.NewWorkspace(); err != nil {
		t.Fatal(err)
	}
	var there uint64
	waitFor(t, "the second space's pane", func() bool {
		there = s.State().Focus
		return there != 0 && there != shell
	})
	reportAgent(t, s, there, "idle", 1)
	if err := s.JumpToPane(shell); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the shell in focus", func() bool { return s.State().Focus == shell })
	if err := s.OpenSendBox(there); err != nil {
		t.Fatal(err)
	}
	if err := s.SendToAgent(there, "echo answer-me", true); err != nil {
		t.Fatal(err)
	}
	b := s.State().SendBox
	if b == nil || !strings.Contains(b.Error, "agent to come back to") {
		t.Fatalf("box %+v", b)
	}
	time.Sleep(300 * time.Millisecond)
	if strings.Contains(paneRead(t, s, there), "answer-me") {
		t.Error("the refused request was typed")
	}
	if err := s.SendToAgent(there, "echo no-answer", false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the request without an answer", func() bool {
		return strings.Contains(paneRead(t, s, there), "no-answer")
	})
}

// TestTheAgentMenuOpensTheBoxForIt: "send message…" in an agent's menu opens
// the box with that agent picked. If it regresses, the sidebar's way in does
// nothing.
func TestTheAgentMenuOpensTheBoxForIt(t *testing.T) {
	s, _, there := twoAgents(t)
	s.OpenMenu("agent", there, 0, 0, "", 0, 0)
	st := s.State()
	if st.Menu == nil {
		t.Fatal("no menu")
	}
	pick := -1
	for i, label := range st.Menu.Items {
		if label == "send message…" {
			pick = i
		}
	}
	if pick < 0 {
		t.Fatalf("menu %v", st.Menu.Items)
	}
	if err := s.PickMenu(pick); err != nil {
		t.Fatal(err)
	}
	if b := s.State().SendBox; b == nil || b.To != there {
		t.Errorf("box %+v", b)
	}
}

// TestAQueuedSendSaysWhyItWaits: the card after a send that waits says
// whether the agent is asleep or busy, and names it even when the box had
// lost it. If it regresses, a sleeping agent is called busy — or a card
// reads " is busy".
func TestAQueuedSendSaysWhyItWaits(t *testing.T) {
	for _, c := range []struct {
		target      SendTarget
		title, body string
	}{
		{SendTarget{Agent: "claude", State: "asleep"}, "claude is asleep", "It is woken, and gets this once it is up."},
		{SendTarget{Agent: "claude", Name: "api", State: "working"}, "api is busy", "It gets this when it stops."},
		{SendTarget{}, "The agent is busy", "It gets this when it stops."},
	} {
		title, body := queuedNotice(c.target)
		if title != c.title || body != c.body {
			t.Errorf("%+v: %q / %q", c.target, title, body)
		}
	}
}
