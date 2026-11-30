package core

import (
	"strconv"

	"github.com/auth-com-br/tend/internal/copymode"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/tools"
)

// Finding text in a pane's history: the TUI's copy-mode search (prefix+[
// then / or ?, cmd/tend/tui_copy.go), as a desktop terminal's find bar
// (Ctrl+Shift+F). The search is the server's (pane.copy_search,
// copymode.Search): literal, case-blind unless the query has a capital,
// wrapped rows searched as the one line they are, round past either end.
// What the window adds is showing the match: the pane is scrolled back to it
// and the match is marked, as a selection is.
//
// A search starts at the bottom and goes up, toward older text — what a
// person looks for in a terminal is nearly always something that scrolled
// away — and Shift+Enter goes back down.

// FindState is the find bar, while it is open.
type FindState struct {
	Pane  uint64 `json:"pane"`
	Query string `json:"query,omitempty"`
	// Total is how many matches the pane has, Found whether the last
	// search found one; Message says what happened in words.
	Total   int    `json:"total,omitempty"`
	Found   bool   `json:"found,omitempty"`
	Message string `json:"message,omitempty"`
}

type findState struct {
	state FindState
	// at is the last match's start, where the next search goes on from;
	// none until the query has been searched once.
	at  proto.CopyPoint
	has bool
}

// OpenFind opens the find bar on the pane in focus, or closes it.
func (s *Session) OpenFind() {
	s.mu.Lock()
	if s.find != nil {
		s.find = nil
	} else if s.focus != 0 {
		s.find = &findState{state: FindState{Pane: s.focus}}
	}
	s.mu.Unlock()
	s.stateChanged()
}

// CloseFind closes the find bar and takes the mark off the match. The pane
// stays where the search left it, to be read; typing returns it to the
// present.
func (s *Session) CloseFind() {
	s.mu.Lock()
	f := s.find
	s.find = nil
	if f != nil {
		if pv := s.panes[f.state.Pane]; pv != nil {
			pv.sel = selection{}
		}
	}
	s.mu.Unlock()
	if f != nil {
		s.paneChanged(f.state.Pane)
	}
	s.stateChanged()
}

// Find goes to the next match of query: older (up) unless newer.
func (s *Session) Find(query string, newer bool) error {
	s.mu.Lock()
	f, c := s.find, s.client
	if f == nil || query == "" {
		s.mu.Unlock()
		return nil
	}
	pane := f.state.Pane
	from := f.at
	if !f.has || f.state.Query != query {
		// A new query is looked for from the bottom of the pane.
		from = proto.CopyPoint{Row: 1 << 30}
		f.state.Query, f.has = query, false
	}
	s.mu.Unlock()
	if !c.Supports(proto.MethodPaneCopySearch) {
		return s.findSay(pane, "this server is older than finding text; "+tools.HandoffCommand(s.name)+" moves it to this build")
	}

	direction := copymode.Backward
	if newer {
		direction = copymode.Forward
	}
	res, err := c.CopySearch(pane, from, query, direction)
	if err != nil {
		return err
	}
	if !res.Found {
		s.mu.Lock()
		if s.find == f {
			f.state.Found, f.state.Total, f.has = false, 0, false
			f.state.Message = "not found"
			if pv := s.panes[pane]; pv != nil {
				pv.sel = selection{}
			}
		}
		s.mu.Unlock()
		s.paneChanged(pane)
		s.stateChanged()
		return nil
	}
	if err := s.revealMatch(pane, res); err != nil {
		return err
	}
	s.mu.Lock()
	if s.find == f {
		f.at, f.has = res.To, true
		f.state.Found, f.state.Total = true, res.Total
		f.state.Message = strconv.Itoa(res.Total) + " found"
		if res.Total == 1 {
			f.state.Message = "1 found"
		}
	}
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

func (s *Session) findSay(pane uint64, msg string) error {
	s.mu.Lock()
	if s.find != nil && s.find.state.Pane == pane {
		s.find.state.Message = msg
	}
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

// revealMatch scrolls a pane so a match is in view — a third of the way
// down, with what came before it above — and marks it. The match's rows
// count from the oldest line of the history; the screen's first row is
// row History.
func (s *Session) revealMatch(pane uint64, res proto.PaneCopyResult) error {
	start, end := res.To, res.End
	if end.Row < start.Row || (end.Row == start.Row && end.Col < start.Col) {
		end = start
	}
	offset := 0
	if start.Row < res.History {
		offset = min(res.History, res.History-start.Row+res.Rows/3)
	}
	s.mu.Lock()
	pv := s.panes[pane]
	current := 0
	if pv != nil {
		current = pv.offset
	}
	s.mu.Unlock()
	if pv == nil {
		return nil
	}
	if offset == 0 {
		s.leaveScroll(pane)
	} else if offset != current {
		if err := s.ScrollBy(pane, offset-current); err != nil {
			return err
		}
	}
	s.mu.Lock()
	if pv := s.panes[pane]; pv != nil {
		top := res.History - pv.offset
		pv.sel = selection{
			done:    true,
			anchorX: start.Col, anchorY: start.Row - top,
			x: end.Col, y: end.Row - top,
		}
	}
	s.mu.Unlock()
	s.paneChanged(pane)
	return nil
}
