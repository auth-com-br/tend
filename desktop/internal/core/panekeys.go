package core

import (
	"strings"

	"github.com/auth-com-br/tend/internal/session"
	"github.com/auth-com-br/tend/internal/sidebar"
	"github.com/auth-com-br/tend/internal/ui"
)

// The TUI's prefix keys for panes and agents, as the window's own keys
// (main.qml): focus by side, the last pane, the next agent and the next one
// waiting, swapping and growing a pane, typing into every pane of a tab, the
// scrollback in an editor. Each does what the TUI's does (cmd/tend/tui.go's
// command), with the same pieces: session.Neighbor for which pane is beside,
// sidebar.NextPending for the queue, the server's pane.swap and
// split.adjust. The window had all of it by the mouse or not at all — a pane
// could only be focused by clicking it, an agent waiting only found by
// looking for it.

// resizeStep is how many cells a key grows a pane by: the TUI's.
const resizeStep = 3

// sideOf names a side as the keys and the server do.
func sideOf(name string) (session.Side, bool) {
	switch name {
	case "left":
		return session.Left, true
	case "right":
		return session.Right, true
	case "up":
		return session.Up, true
	case "down":
		return session.Down, true
	}
	return 0, false
}

// FocusToward focuses the pane beside the one in focus, on a side; at the
// edge of the tab, nothing.
func (s *Session) FocusToward(side string) error {
	sd, ok := sideOf(side)
	if !ok {
		return nil
	}
	s.mu.Lock()
	focus := s.focus
	rects := make([]session.PaneRect, 0, len(s.rects))
	for _, r := range s.rects {
		rects = append(rects, session.PaneRect{
			Pane: session.PaneID(r.Pane),
			Rect: session.Rect{X: r.X, Y: r.Y, W: r.Cols, H: r.Rows},
		})
	}
	s.mu.Unlock()
	next, ok := session.Neighbor(rects, session.PaneID(focus), sd)
	if !ok {
		return nil
	}
	return s.Focus(uint64(next))
}

// noteFocusLocked keeps the pane focused before the one in focus, for
// LastPane: whatever moved the focus — a click, a key, an agent's notice —
// it is the pane looked at before, as the TUI's lastFocus is the one drawn
// before. The caller holds the lock.
func (s *Session) noteFocusLocked() {
	if s.focus != 0 && s.focus != s.seenFocus {
		if s.seenFocus != 0 {
			s.lastFocus = s.seenFocus
		}
		s.seenFocus = s.focus
	}
}

// LastPane goes back to the pane focused before, wherever it is.
func (s *Session) LastPane() error {
	s.mu.Lock()
	s.noteFocusLocked()
	last, focus := s.lastFocus, s.focus
	s.mu.Unlock()
	if last == 0 || last == focus {
		return nil
	}
	return s.JumpToPane(last)
}

// agentPanesLocked are the agents in the order the sidebar lists them.
func (s *Session) agentPanesLocked() []uint64 {
	view := sidebar.View{UI: s.ui, Snap: &s.snap, Company: s.company, Workspace: s.workspace, Tab: s.tab, Focus: s.focus, Grouped: s.grouped}
	var out []uint64
	for _, r := range view.AgentRows("") {
		if r.Kind == ui.SidebarAgent && !r.Stale && r.Pane != 0 {
			out = append(out, r.Pane)
		}
	}
	return out
}

// AgentStep goes to the agent after (1) or before (-1) the pane in focus, in
// the sidebar's order, wrapping; from a pane that is not an agent, to either
// end — herdr's, and what makes the key useful from a shell.
func (s *Session) AgentStep(step int) error {
	s.mu.Lock()
	agents, focus := s.agentPanesLocked(), s.focus
	s.mu.Unlock()
	if len(agents) == 0 {
		s.status("no agents in this session")
		return nil
	}
	next := agents[0]
	if step < 0 {
		next = agents[len(agents)-1]
	}
	for i, p := range agents {
		if p == focus {
			next = agents[(i+step+len(agents))%len(agents)]
		}
	}
	return s.JumpToPane(next)
}

// NextWaiting goes to the agent that has waited for the person longest:
// the blocked before the finished unseen, never the pane in view.
func (s *Session) NextWaiting() error {
	s.mu.Lock()
	info := sidebar.PaneIndex(&s.snap)
	var agents []sidebar.PendingAgent
	for _, pane := range s.agentPanesLocked() {
		p := info[pane]
		agents = append(agents, sidebar.PendingAgent{Pane: pane, Rank: sidebar.PendingRank(p), Seq: p.StateSeq})
	}
	focus := s.focus
	s.mu.Unlock()
	next, ok := sidebar.NextPending(agents, "", focus)
	if !ok {
		s.status("no agent is waiting for you")
		return nil
	}
	return s.JumpToPane(next.Pane)
}

// SwapPane trades the pane in focus with its neighbour on a side; the focus
// goes with the pane. At the edge of the tab, nothing.
func (s *Session) SwapPane(side string) error {
	s.mu.Lock()
	c, focus, cols, rows := s.client, s.focus, s.areaCols, s.areaRows
	s.mu.Unlock()
	if focus == 0 {
		return nil
	}
	if _, err := c.SwapPaneToward(focus, side, cols, rows); err != nil {
		if strings.HasSuffix(err.Error(), session.ErrNoMove.Error()) {
			return nil
		}
		return err
	}
	return s.refresh()
}

// GrowPane moves the divider on a side of the pane in focus outward, by
// the TUI's step.
func (s *Session) GrowPane(side string) error {
	s.mu.Lock()
	c, focus, cols, rows := s.client, s.focus, s.areaCols, s.areaRows
	s.mu.Unlock()
	if focus == 0 {
		return nil
	}
	if err := c.AdjustSplit(focus, side, resizeStep, cols, rows); err != nil {
		if strings.HasSuffix(err.Error(), session.ErrNoMove.Error()) {
			return nil
		}
		return err
	}
	return s.refresh()
}

// ToggleSync makes what is typed go to every pane of the tab shown, or to
// the focused one again: the TUI's prefix+y. It is the window's — what one
// person is doing with the keyboard — and never sent.
func (s *Session) ToggleSync() {
	s.mu.Lock()
	if s.synced == nil {
		s.synced = map[uint64]bool{}
	}
	if tab := s.tab; !s.synced[tab] {
		s.synced[tab] = true
	} else {
		delete(s.synced, tab)
	}
	s.mu.Unlock()
	// Said by the status line's chip while it lasts (State.Synced), not by
	// a message: the window's status messages are its errors, in red.
	s.stateChanged()
}

// syncTargetsLocked are the panes besides the one typed into that also get
// what is typed: every pane of the tab while it is synchronised, but the
// TUI's files panel, which would take the keys for its commands.
func (s *Session) syncTargetsLocked(pane uint64) []uint64 {
	if !s.synced[s.tab] {
		return nil
	}
	info := sidebar.PaneIndex(&s.snap)
	var out []uint64
	ws, ok := workspaceIn(s.snap, s.workspace)
	if !ok {
		return nil
	}
	for _, t := range ws.Tabs {
		if t.ID != s.tab {
			continue
		}
		for _, p := range t.Panes {
			if p != pane && info[p].Title != tuiFilesTitle {
				out = append(out, p)
			}
		}
	}
	return out
}

// EditScrollback opens the pane's history in the person's editor, in a pane
// of its own shown zoomed over the tab: the TUI's prefix+e (herdr's). Closing
// the editor closes that pane, and the tab is as it was.
func (s *Session) EditScrollback() error {
	s.mu.Lock()
	c, focus := s.client, s.focus
	s.mu.Unlock()
	if focus == 0 {
		return nil
	}
	pane, err := c.EditScrollback(focus)
	if err != nil {
		return err
	}
	if err := s.JumpToPane(pane); err != nil {
		return err
	}
	return s.ToggleZoom(pane)
}
