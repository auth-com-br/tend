package session

import (
	"testing"
	"time"
)

// twoPanes is a session with two panes, in two spaces.
func twoPanes(t *testing.T) (*Session, PaneID, PaneID) {
	t.Helper()
	s := New()
	a := s.AddWorkspace("billing")
	b := s.AddWorkspace("email")
	_, pa, err := s.AddTab(a.ID, "a", PaneSpec{Command: []string{"sh"}})
	if err != nil {
		t.Fatal(err)
	}
	_, pb, err := s.AddTab(b.ID, "b", PaneSpec{Command: []string{"sh"}})
	if err != nil {
		t.Fatal(err)
	}
	return s, pa.ID, pb.ID
}

// TestARelayIsKeptInTheSnapshot: a relay, its stage and its answer come
// back from a snapshot. If it regresses, `tend handoff` — which carries the
// snapshot — loses the requests waiting between agents.
func TestARelayIsKeptInTheSnapshot(t *testing.T) {
	s, a, b := twoPanes(t)
	created := time.Unix(1_800_000_000, 0)
	id := s.AddRelay(Relay{From: a, To: b, Text: "make /call", Reply: true, Stage: RelayWorking, Answer: "", Created: created})
	r := s.Relays()[0]
	r.Stage, r.Answer = RelayAnswered, "done"
	if err := s.SetRelay(r); err != nil {
		t.Fatal(err)
	}
	back, err := Restore(s.Snapshot(nil))
	if err != nil {
		t.Fatal(err)
	}
	got := back.Relays()
	if len(got) != 1 || got[0].ID != id || got[0].From != a || got[0].To != b || got[0].Text != "make /call" ||
		!got[0].Reply || got[0].Stage != RelayAnswered || got[0].Answer != "done" || !got[0].Created.Equal(created) {
		t.Errorf("restored %+v", got)
	}
	if next := back.AddRelay(Relay{From: a, To: b}); next == id {
		t.Errorf("an id was given twice: %d", next)
	}
}

// TestARelayWhosePaneIsGoneIsNotRestored: a relay naming a pane the
// snapshot does not have is left out. If it regresses, a request is typed
// into nothing, or the session fails to load.
func TestARelayWhosePaneIsGoneIsNotRestored(t *testing.T) {
	s, a, b := twoPanes(t)
	s.AddRelay(Relay{From: a, To: b})
	snap := s.Snapshot(nil)
	snap.Relays[0].To = 999
	back, err := Restore(snap)
	if err != nil {
		t.Fatal(err)
	}
	if r := back.Relays(); len(r) != 0 {
		t.Errorf("restored %+v", r)
	}
}

// TestRelaysOfGonePanesArePruned: a relay whose pane closed, by any path,
// is taken out and handed back, for the server to say so. If it regresses,
// a request waits for ever for a pane that is gone.
func TestRelaysOfGonePanesArePruned(t *testing.T) {
	s, a, b := twoPanes(t)
	s.AddRelay(Relay{From: a, To: b})
	if err := s.ClosePane(b); err != nil {
		t.Fatal(err)
	}
	gone := s.PruneRelays()
	if len(gone) != 1 || gone[0].To != b {
		t.Errorf("pruned %+v", gone)
	}
	if r := s.Relays(); len(r) != 0 {
		t.Errorf("left %+v", r)
	}
	s.RemoveRelay(12345) // nothing to remove is no error
}
