package core

import (
	"errors"
	"fmt"
)

// A tab docked beside the main area, as Orca and editors' groups do: a
// browser or file tab dragged onto an edge of the content is shown there,
// the terminals in the space left. One split, per space, as the browser
// tabs are. It is what one person is looking at, so it is the window's
// alone: the server never hears of it (AGENTS.md), and the terminals only
// get the smaller area, as when the window is resized.

// Split is the tab docked in the space shown: a browser tab (its id is
// QML's) or a document tab, on an edge, taking Ratio of the content.
type Split struct {
	Kind  string  `json:"kind"` // browser, doc
	ID    int     `json:"id"`
	Edge  string  `json:"edge"` // left, right, top, bottom
	Ratio float64 `json:"ratio"`
}

// The side's share is kept where both halves stay usable.
const (
	minSplitRatio = 0.2
	maxSplitRatio = 0.8
)

// Dock shows a tab on an edge of the space shown, in place of what was
// docked there.
func (s *Session) Dock(kind string, id int, edge string) error {
	switch edge {
	case "left", "right", "top", "bottom":
	default:
		return fmt.Errorf("no edge %q to dock on", edge)
	}
	s.mu.Lock()
	switch kind {
	case "browser":
	case "doc":
		found := false
		for _, d := range s.docs.list {
			if d.ID == id && d.Workspace == s.workspace {
				found = true
			}
		}
		if !found {
			s.mu.Unlock()
			return errors.New("that tab is not in this space")
		}
		if s.docs.active == id {
			// Shown on the side now, not in the main area as well.
			s.docs.active = 0
		}
	default:
		s.mu.Unlock()
		return fmt.Errorf("a %s tab cannot be docked", kind)
	}
	if s.splits == nil {
		s.splits = map[uint64]Split{}
	}
	ratio := 0.5
	if old, ok := s.splits[s.workspace]; ok {
		ratio = old.Ratio // the divider stays where it was put
	}
	s.splits[s.workspace] = Split{Kind: kind, ID: id, Edge: edge, Ratio: ratio}
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

// Undock takes the space shown's docked tab back to the tab bar alone.
func (s *Session) Undock() {
	s.mu.Lock()
	delete(s.splits, s.workspace)
	s.mu.Unlock()
	s.stateChanged()
}

// SetSplitRatio moves the divider: ratio is the side's share.
func (s *Session) SetSplitRatio(ratio float64) {
	ratio = min(max(ratio, minSplitRatio), maxSplitRatio)
	s.mu.Lock()
	sp, ok := s.splits[s.workspace]
	if ok {
		sp.Ratio = ratio
		s.splits[s.workspace] = sp
	}
	s.mu.Unlock()
	if ok {
		s.stateChanged()
	}
}

// undockDocLocked undocks a document tab that is closing, wherever it is
// docked. Called with s.mu held.
func (s *Session) undockDocLocked(id int) {
	for ws, sp := range s.splits {
		if sp.Kind == "doc" && sp.ID == id {
			delete(s.splits, ws)
		}
	}
}
