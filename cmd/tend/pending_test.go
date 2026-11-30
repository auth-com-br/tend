package main

import (
	"testing"

	"github.com/auth-com-br/tend/internal/ui"
)

// TestTheAgentMenuOffersToMarkUnreadOrRead: the agent's menu offers marking
// it unread, or read once it is marked, before "close pane".
func TestTheAgentMenuOffersToMarkUnreadOrRead(t *testing.T) {
	m := ui.WithMarkUnread(ui.AgentMenu(1, 2, 3, 0, 0), false)
	if got := m.Items[len(m.Items)-2]; got.Action != ui.MenuMarkUnread || got.Label != "mark unread" {
		t.Errorf("unmarked: %+v", got)
	}
	if last := m.Items[len(m.Items)-1]; last.Action != ui.MenuClose {
		t.Errorf("close pane should stay last, got %+v", last)
	}
	m = ui.WithMarkUnread(ui.AgentMenu(1, 2, 3, 0, 0), true)
	if got := m.Items[len(m.Items)-2]; got.Action != ui.MenuMarkRead || got.Label != "mark read" {
		t.Errorf("marked: %+v", got)
	}
}
