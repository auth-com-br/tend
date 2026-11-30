package sidebar

import (
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

// TestNextPendingGoesToWhatWaitsLongest: prefix+u is a queue — the blocked
// before the finished unseen and the marked unread, the one waiting longest
// first in each, never the pane already in view, across machines; an agent
// working or idle and seen waits for nothing. If it regresses, the key walks
// the list in its order and the person has to look at every agent to find
// the one that stopped.
func TestNextPendingGoesToWhatWaitsLongest(t *testing.T) {
	ranks := map[string]int{
		"blocked":         PendingRank(proto.PaneInfo{Running: true, State: "blocked"}),
		"done":            PendingRank(proto.PaneInfo{Running: true, State: "idle", Done: true}),
		"marked, working": PendingRank(proto.PaneInfo{Running: true, State: "working", Marked: true}),
		"working":         PendingRank(proto.PaneInfo{Running: true, State: "working"}),
		"idle":            PendingRank(proto.PaneInfo{Running: true, State: "idle"}),
		"asleep, blocked": PendingRank(proto.PaneInfo{Running: true, State: "blocked", Dormant: true}),
		"ended":           PendingRank(proto.PaneInfo{State: "blocked"}),
	}
	for name, want := range map[string]int{"blocked": 0, "done": 1, "marked, working": 1, "working": -1, "idle": -1, "asleep, blocked": -1, "ended": -1} {
		if ranks[name] != want {
			t.Errorf("%s: rank %d, want %d", name, ranks[name], want)
		}
	}

	agents := []PendingAgent{
		{Pane: 1, Rank: 1, Seq: 5},                 // done, recent
		{Pane: 2, Rank: -1, Seq: 1},                // working
		{Pane: 3, Rank: 1, Seq: 2},                 // done, older
		{Machine: "box", Pane: 4, Rank: 0, Seq: 9}, // blocked on another machine
		{Pane: 5, Rank: 0, Seq: 3},                 // blocked, the one in view
	}
	next, ok := NextPending(agents, "", 5)
	if !ok || next.Machine != "box" || next.Pane != 4 {
		t.Fatalf("got %+v, want the blocked one on box (the other blocked is in view)", next)
	}
	next, _ = NextPending(agents[:3], "", 0)
	if next.Pane != 3 {
		t.Errorf("got pane %d, want 3, done longest ago", next.Pane)
	}
	if _, ok := NextPending([]PendingAgent{{Pane: 2, Rank: -1}}, "", 0); ok {
		t.Error("nothing waiting should say so")
	}
}
