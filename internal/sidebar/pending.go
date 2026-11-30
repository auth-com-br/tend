package sidebar

import (
	"sort"

	"github.com/auth-com-br/tend/internal/proto"
)

// The queue of agents waiting for the person, which the terminal's prefix+u
// and the window's Ctrl+Shift+J walk: the same order in both.

// PendingAgent is an agent as the queue of what waits for the user sees it.
type PendingAgent struct {
	Machine string
	Pane    uint64
	// Rank is 0 for blocked, 1 for finished unseen or marked unread; an
	// agent that waits for nothing is not in the queue.
	Rank int
	Seq  uint64
}

// PendingRank places an agent in the queue: blocked first, then finished
// unseen or marked unread by hand (whatever it is doing now), and -1 for one
// that waits for nothing.
func PendingRank(p proto.PaneInfo) int {
	switch {
	case !p.Running || p.Dormant:
		return -1
	case p.State == "blocked":
		return 0
	case p.Done || p.Marked:
		return 1
	}
	return -1
}

// NextPending picks, from the agents waiting for the user, the one to go to
// next: the blocked before the rest, the one that has waited longest first
// within each, never the pane already in view.
func NextPending(agents []PendingAgent, focusMachine string, focus uint64) (PendingAgent, bool) {
	var queue []PendingAgent
	for _, a := range agents {
		if a.Rank >= 0 && !(a.Machine == focusMachine && a.Pane == focus) {
			queue = append(queue, a)
		}
	}
	if len(queue) == 0 {
		return PendingAgent{}, false
	}
	sort.SliceStable(queue, func(i, j int) bool {
		if queue[i].Rank != queue[j].Rank {
			return queue[i].Rank < queue[j].Rank
		}
		return queue[i].Seq < queue[j].Seq
	})
	return queue[0], true
}
