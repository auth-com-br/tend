package core

import (
	"errors"
	"fmt"

	"github.com/auth-com-br/tend/internal/proto"
)

// A tab docked beside the main area, as Orca and editors' groups do: a
// browser or file tab dragged onto an edge of the content is shown there,
// the terminals in the space left. One split, per space, as the browser
// tabs are. It is what one person is looking at, so it is the window's
// alone: the server never hears of it (AGENTS.md), and the terminals only
// get the smaller area, as when the window is resized.

// Split is the tab docked in the space shown: a browser tab (its id is
// QML's), a document tab or a terminal tab (the server's tab id), on an
// edge, taking Ratio of the content.
type Split struct {
	Kind  string  `json:"kind"` // browser, doc, tab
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
	var mainTab uint64 // the tab shown instead, when the one docked was it
	switch kind {
	case "tab":
		// A terminal tab: laid out by the server in the side's area, as the
		// tab shown is in the main one (layout), both live.
		ws, ok := workspaceIn(s.snap, s.workspace)
		if !ok || !hasTab(ws, uint64(id)) {
			s.mu.Unlock()
			return errors.New("that tab is not in this space")
		}
		if uint64(id) == s.tab {
			for _, t := range ws.Tabs {
				if t.ID != uint64(id) {
					mainTab = t.ID
					break
				}
			}
			if mainTab == 0 {
				s.mu.Unlock()
				return errors.New("the space's only tab has nothing to be beside")
			}
		}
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
	default:
		s.mu.Unlock()
		return fmt.Errorf("a %s tab cannot be docked", kind)
	}
	hadTab := s.splits[s.workspace].Kind == "tab"
	s.mu.Unlock()
	// apply docks it, with s.mu held. A terminal tab is docked in the same
	// step as the refresh that lays it out: a refresh between the two saw
	// the tab still shown in the main area as well, and undocked it.
	apply := func() {
		if kind == "doc" && s.docs.active == id {
			// Shown on the side now, not in the main area as well.
			s.docs.active = 0
		}
		if s.splits == nil {
			s.splits = map[uint64]Split{}
		}
		ratio := 0.5
		if old, ok := s.splits[s.workspace]; ok {
			ratio = old.Ratio // the divider stays where it was put
		}
		s.splits[s.workspace] = Split{Kind: kind, ID: id, Edge: edge, Ratio: ratio}
		s.sideRects = nil
		if mainTab != 0 {
			s.tab, s.focus = mainTab, 0
		}
	}
	if kind == "tab" || hadTab {
		// The panes are laid out again: the side's tab in the side, or the
		// main area's without a tab that was docked.
		return s.refreshWith(apply)
	}
	s.mu.Lock()
	apply()
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

// Undock takes the space shown's docked tab back to the tab bar alone.
func (s *Session) Undock() {
	s.mu.Lock()
	wasTab := s.splits[s.workspace].Kind == "tab"
	delete(s.splits, s.workspace)
	s.sideRects = nil
	connected := s.client != nil
	s.mu.Unlock()
	if wasTab && connected {
		// Its panes leave the side; a refresh lays out what is left.
		_ = s.refresh()
		return
	}
	s.stateChanged()
}

// SetSideArea is the side's area in cells, which a docked terminal tab is
// laid out in, as SetArea is the main area's.
func (s *Session) SetSideArea(cols, rows int) error {
	s.mu.Lock()
	if cols == s.sideCols && rows == s.sideRows {
		s.mu.Unlock()
		return nil
	}
	s.sideCols, s.sideRows = cols, rows
	tab, mainCols, mainRows, docked := s.tab, s.areaCols, s.areaRows, s.sideTabLocked() != 0
	s.mu.Unlock()
	if !docked {
		return nil
	}
	if err := s.layout(tab, mainCols, mainRows); err != nil {
		return err
	}
	s.stateChanged()
	return nil
}

// sideTabLocked is the terminal tab docked in the space shown, 0 for none.
// Called with s.mu held.
func (s *Session) sideTabLocked() uint64 {
	if sp, ok := s.splits[s.workspace]; ok && sp.Kind == "tab" {
		return uint64(sp.ID)
	}
	return 0
}

// shownRectsLocked is every pane drawn: the tab shown's and the docked
// tab's. A new slice: appending to s.rects could write into its array.
// Called with s.mu held.
func (s *Session) shownRectsLocked() []proto.PaneRect {
	all := make([]proto.PaneRect, 0, len(s.rects)+len(s.sideRects))
	all = append(all, s.rects...)
	return append(all, s.sideRects...)
}

// hasTab is whether a space has a tab: tabIn falls back on the first one.
func hasTab(ws proto.WorkspaceInfo, id uint64) bool {
	for _, t := range ws.Tabs {
		if t.ID == id {
			return true
		}
	}
	return false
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
