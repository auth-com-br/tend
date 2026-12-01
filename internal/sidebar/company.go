package sidebar

import (
	"slices"
	"strings"

	"github.com/auth-com-br/tend/internal/privacy"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/ui"
)

// The companies screen's two lists, laid out from a snapshot: the terminal's
// panel (cmd/tend/tui_companies.go) and the window's screen
// (desktop/internal/core/companies.go) list the same companies with the
// same counts, and the same spaces to tick, because both are made here.

// WaitingIn is how many of a space's agents want the user.
func WaitingIn(w proto.WorkspaceInfo, info map[uint64]proto.PaneInfo) int {
	n := 0
	for _, tab := range w.Tabs {
		for _, id := range tab.Panes {
			if p := info[id]; p.Agent != "" && p.State == "blocked" {
				n++
			}
		}
	}
	return n
}

// CompanyEntries are the companies as the screen lists them: every space
// first, with ID zero, then each company with how many spaces it holds and
// how many of their agents want the user — said for each, chosen or not,
// since that is how a stopped agent in another company is noticed.
func CompanyEntries(snap *proto.SessionSnapshot, names *privacy.Names) []ui.CompanyEntry {
	waiting := map[uint64]int{}
	info := PaneIndex(snap)
	all := ui.CompanyEntry{Spaces: len(snap.Workspaces)}
	for _, w := range snap.Workspaces {
		waiting[w.ID] = WaitingIn(w, info)
		all.Waiting += waiting[w.ID]
	}
	out := []ui.CompanyEntry{all}
	for _, c := range snap.Companies {
		e := ui.CompanyEntry{ID: c.ID, Name: names.Company(c), Spaces: len(c.Workspaces)}
		for _, ws := range c.Workspaces {
			e.Waiting += waiting[ws]
		}
		out = append(out, e)
	}
	return out
}

// CompanySpaces is every space of the session, in its order, each ticked
// when the company holds it, and the company's name; ok is false when the
// session has no such company (deleted, here or by another client).
func CompanySpaces(snap *proto.SessionSnapshot, company uint64, names *privacy.Names) (name string, spaces []ui.CompanySpace, ok bool) {
	var c proto.CompanyInfo
	for _, co := range snap.Companies {
		if co.ID == company {
			c, ok = co, true
		}
	}
	if !ok {
		return "", nil, false
	}
	for _, w := range snap.Workspaces {
		detail := names.Text(w.Branch)
		if w.Group != "" {
			detail = strings.TrimSpace(names.Group(w.Group) + " · " + detail)
		}
		label := names.Space(w)
		if label == "" {
			label = "-"
		}
		spaces = append(spaces, ui.CompanySpace{
			ID: w.ID, Name: label, Detail: strings.TrimSuffix(detail, " ·"),
			In: slices.Contains(c.Workspaces, w.ID),
		})
	}
	return names.Company(c), spaces, true
}

// CompanyHolding is the company to show for a space about to be shown that
// the company chosen does not hold: the first that holds it, else zero —
// every space. Somewhere the person has just gone to is never hidden.
func CompanyHolding(snap *proto.SessionSnapshot, ws uint64) uint64 {
	for _, c := range snap.Companies {
		if slices.Contains(c.Workspaces, ws) {
			return c.ID
		}
	}
	return 0
}
