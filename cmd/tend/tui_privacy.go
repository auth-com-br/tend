package main

import (
	"github.com/auth-com-br/tend/internal/prefs"
	"github.com/auth-com-br/tend/internal/privacy"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/ui"
)

// Hiding names is for recording the screen: the spaces, agents, tabs, groups
// and companies are named after clients and their work, and a video of the
// tool should not publish them. It is this client's (internal/privacy says
// why) and is remembered across runs, so a recording that reconnects does
// not show what it was hiding.
//
// What runs inside a pane is not touched: a shell prompt or an agent's
// banner printing the project's folder is the program's output, and tend
// draws it as it came.

// togglePrivacy turns hiding names on or off.
func (t *tui) togglePrivacy() {
	t.mu.Lock()
	t.privacy = !t.privacy
	on := t.privacy
	if t.companies != nil {
		// The panel keeps its lists between snapshots; they were filled
		// under the other mode.
		t.fillCompaniesLocked()
	}
	t.dirty = true
	t.mu.Unlock()
	prefs.SavePrivacy(on)
	if on {
		t.setMessage("names hidden (prefix+V to show them)", false)
	} else {
		t.setMessage("names shown", false)
	}
	t.wakeUp()
}

// namesLocked is the session's names as this client shows them now: nil, the
// real ones, unless they are being hidden. The caller holds the lock.
func (t *tui) namesLocked() *privacy.Names {
	if !t.privacy {
		return nil
	}
	return privacy.For(&t.snap)
}

// sidebarNamesLocked is the sidebar's way to the names of each snapshot it
// lays out — this session's and every other machine's — built once per
// snapshot per frame. Nil while names are shown.
func (t *tui) sidebarNamesLocked() func(*proto.SessionSnapshot) *privacy.Names {
	if !t.privacy {
		return nil
	}
	built := make(map[*proto.SessionSnapshot]*privacy.Names)
	return func(snap *proto.SessionSnapshot) *privacy.Names {
		n, ok := built[snap]
		if !ok {
			n = privacy.For(snap)
			built[snap] = n
		}
		return n
	}
}

// hideNamesInFrame swaps the names left in a frame once it is built: what
// the sidebar package does not lay out. Keys stay real — a menu item's Arg,
// a tab's ID — so what is clicked acts on what is there. The menu and the
// panels are copied before they are changed: the frame shares them with the
// client, which must still have the real names when the mode is turned off.
func hideNamesInFrame(f *ui.Frame, n *privacy.Names) {
	if !n.On() {
		return
	}
	f.Message = n.Text(f.Message)
	f.Prompt = n.Text(f.Prompt)
	f.PromptHint = n.Text(f.PromptHint)
	for i := range f.Status {
		f.Status[i].Text = n.Text(f.Status[i].Text)
	}
	if f.Menu != nil {
		m := *f.Menu
		m.Title = n.Text(m.Title)
		m.Items = append([]ui.MenuItem(nil), m.Items...)
		for i := range m.Items {
			m.Items[i].Label = n.Text(m.Items[i].Label)
		}
		f.Menu = &m
	}
	if f.Toast != nil {
		toast := *f.Toast
		toast.Title, toast.Body = n.Text(toast.Title), n.Text(toast.Body)
		f.Toast = &toast
	}
	if f.Companies != nil {
		c := *f.Companies
		c.ChoosingName = n.Text(c.ChoosingName)
		c.Message = n.Text(c.Message)
		f.Companies = &c
	}
}
