// Package privacy is what a client shows instead of the session's names while
// the owner records a screen: "espaço 2" for a space called after a client,
// "agente 3" for an agent named after the task it is on.
//
// It is the client's, not the session's. One person recording does not hide
// the names from another client attached to the same session, and nothing of
// it goes over the wire. That is the line AGENTS.md draws: a fact about the
// session is the server's, what one person is looking at stays in the client.
//
// Names are swapped only where they are drawn. A group has no identifier of
// its own — its name is the key every group action sends — so a client that
// put the alias into its copy of the session would rename, fold and move a
// group that does not exist. Callers keep the real values in their keys and
// pass display strings through Names.
//
// The labels are in Portuguese, the language the owner records in; they are
// what the owner chose from a preview, not translations of tend's English UI.
package privacy

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/auth-com-br/tend/internal/proto"
)

// minTextRunes is the shortest name Text replaces inside free text. A space
// called "go" or "ui" would otherwise turn every "go" in a message into
// "espaço 2", which says more than it hides. Where a name is a field of its
// own — a sidebar row, a tab — it is replaced whatever its length.
const minTextRunes = 3

// Names maps one snapshot's names to what is shown instead. A nil *Names is
// privacy off: every method hands back the real name, so a caller does not
// branch on whether the mode is on.
type Names struct {
	space   map[uint64]string
	tab     map[uint64]string
	pane    map[uint64]string
	group   map[string]string
	company map[uint64]string
	text    *strings.Replacer
}

// For builds the names for a snapshot. The numbering does not follow the
// sidebar's order on purpose: moving a space up would renumber every space
// on camera. A space is numbered by its identifier among all of the
// session's spaces — not the company's shown, or choosing a company would
// renumber them too — and keeps its number until one before it is closed.
func For(snap *proto.SessionSnapshot) *Names {
	n := &Names{
		space:   make(map[uint64]string),
		tab:     make(map[uint64]string),
		pane:    make(map[uint64]string),
		group:   make(map[string]string),
		company: make(map[uint64]string),
	}
	if snap == nil {
		n.text = strings.NewReplacer()
		return n
	}
	var pairs [][2]string
	add := func(real, alias string) {
		if utf8.RuneCountInString(real) >= minTextRunes {
			pairs = append(pairs, [2]string{real, alias})
		}
	}

	ids := make([]uint64, 0, len(snap.Workspaces))
	for _, w := range snap.Workspaces {
		ids = append(ids, w.ID)
	}
	slices.Sort(ids)
	for _, w := range snap.Workspaces {
		alias := fmt.Sprintf("espaço %d", slices.Index(ids, w.ID)+1)
		n.space[w.ID] = alias
		add(w.Name, alias)
		// A tab is numbered within its space, as prefix+1..9 counts them, so
		// "aba 2" is the tab the owner reaches with prefix+2.
		for i, tab := range w.Tabs {
			alias := fmt.Sprintf("aba %d", i+1)
			n.tab[tab.ID] = alias
			add(tab.Name, alias)
		}
	}

	// Groups in the order they were made; an old server sends none, and then
	// the order they first appear in, as the sidebar falls back to.
	groups := make([]string, 0, len(snap.Groups))
	for _, g := range snap.Groups {
		groups = append(groups, g.Name)
	}
	if len(groups) == 0 {
		for _, w := range snap.Workspaces {
			if w.Group != "" && !slices.Contains(groups, w.Group) {
				groups = append(groups, w.Group)
			}
		}
	}
	for i, g := range groups {
		alias := fmt.Sprintf("grupo %d", i+1)
		n.group[g] = alias
		add(g, alias)
	}

	for i, c := range snap.Companies {
		alias := fmt.Sprintf("empresa %d", i+1)
		n.company[c.ID] = alias
		add(c.Name, alias)
	}

	// Agents by identifier among the agents only, so a shell opened between
	// two agents does not make "agente 3" of the second. A pane's title is
	// either the user's name for it or what its program put in the terminal
	// title — Claude Code puts a summary of the task there — and both go.
	panes := slices.Clone(snap.Panes)
	sort.Slice(panes, func(i, j int) bool { return panes[i].ID < panes[j].ID })
	agents := 0
	for _, p := range panes {
		alias := "terminal"
		if p.Agent != "" {
			agents++
			alias = fmt.Sprintf("agente %d", agents)
		}
		n.pane[p.ID] = alias
		add(p.Title, alias)
		add(p.Display, alias)
	}

	// The longest first: strings.Replacer tries its pairs in order at each
	// position, and "acme" before "acme-api" would leave "espaço 1-api".
	sort.SliceStable(pairs, func(i, j int) bool { return len(pairs[i][0]) > len(pairs[j][0]) })
	args := make([]string, 0, 2*len(pairs))
	for _, p := range pairs {
		args = append(args, p[0], p[1])
	}
	n.text = strings.NewReplacer(args...)
	return n
}

// On reports whether names are being hidden.
func (n *Names) On() bool { return n != nil }

// Space is what to call a space.
func (n *Names) Space(w proto.WorkspaceInfo) string {
	if n == nil {
		return w.Name
	}
	if alias, ok := n.space[w.ID]; ok {
		return alias
	}
	return "espaço"
}

// Tab is what to call a tab. An unnamed tab stays unnamed: the tab bar shows
// its number then, which says nothing.
func (n *Names) Tab(t proto.TabInfo) string {
	if n == nil || t.Name == "" {
		return t.Name
	}
	if alias, ok := n.tab[t.ID]; ok {
		return alias
	}
	return "aba"
}

// TabID is Tab for a caller that has only the identifier and the real name.
func (n *Names) TabID(id uint64, name string) string {
	return n.Tab(proto.TabInfo{ID: id, Name: name})
}

// Pane is what to call a pane's title, the user's or its program's.
func (n *Names) Pane(p proto.PaneInfo) string {
	if n == nil {
		return p.Title
	}
	return n.PaneID(p.ID, p.Title)
}

// PaneID is Pane for a caller that has only the identifier and the title.
// A pane with no title keeps none: there is nothing to hide.
func (n *Names) PaneID(id uint64, title string) string {
	if n == nil || title == "" {
		return title
	}
	if alias, ok := n.pane[id]; ok {
		return alias
	}
	return "terminal"
}

// Display is what to call an agent where the session says what a hook calls
// it (PaneInfo.Display): the alias when it has been named, else the agent's
// kind, which is not a secret.
func (n *Names) Display(p proto.PaneInfo) string {
	if n == nil {
		return p.Display
	}
	if p.Display == "" {
		return ""
	}
	return n.pane[p.ID]
}

// Group is what to call a group, by its name.
func (n *Names) Group(name string) string {
	if n == nil || name == "" {
		return name
	}
	if alias, ok := n.group[name]; ok {
		return alias
	}
	return "grupo"
}

// Company is what to call a company.
func (n *Names) Company(c proto.CompanyInfo) string {
	if n == nil {
		return c.Name
	}
	return n.CompanyID(c.ID)
}

// CompanyID is Company for a caller that has only the identifier.
func (n *Names) CompanyID(id uint64) string {
	if n == nil {
		return ""
	}
	if alias, ok := n.company[id]; ok {
		return alias
	}
	return "empresa"
}

// Text replaces every name of the session that appears in a free text — a
// message, a menu title, a notification — with what is shown instead. It is
// the net under the fields swapped one by one: a sentence built somewhere
// with a group's name in it is caught here without knowing where it came
// from. Names shorter than minTextRunes are left (see there).
func (n *Names) Text(s string) string {
	if n == nil || s == "" {
		return s
	}
	return n.text.Replace(s)
}
