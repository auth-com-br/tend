package core

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/auth-com-br/tend/internal/prefs"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/sidebar"
	"github.com/auth-com-br/tend/internal/tools"
)

// The companies screen: the TUI's companies panel (cmd/tend/tui_companies.go,
// prefix O, or the mark beside the "spaces" heading). Companies are herdr's
// user-defined Spaces (src/user_space.rs) — named sets of spaces, kept by the
// server so every client sees the same ones — which herdr has the data and
// the API for and no screen. The window had the filter (sidebar.View's
// Company) and no way to set it: a company made in the terminal could not be
// chosen here, and none could be made, renamed, filled or deleted.
//
// Which company is chosen is this window's — what one person is looking
// at — and kept in the file the terminal keeps it in (internal/prefs), so the
// two open on the same one. While one is chosen the sidebar lists its spaces
// and their agents only, a new space goes into it, and going to a space
// outside it, from an agent's notice or the palette, chooses a company that
// has it, or all of them: somewhere the person has just gone to is never
// hidden. The lists are internal/sidebar's, the TUI's own.

const panelCompanies = "companies"

// CompaniesState is the screen as QML draws it.
type CompaniesState struct {
	Entries []CompanyRow `json:"entries"`
	// Active is the company the sidebar shows, zero for every space.
	Active uint64 `json:"active"`
	// Choosing is the company whose spaces are being ticked, zero while the
	// companies are listed; Spaces are the session's, in its order.
	Choosing     uint64            `json:"choosing,omitempty"`
	ChoosingName string            `json:"choosingName,omitempty"`
	Spaces       []CompanySpaceRow `json:"spaces,omitempty"`
	Message      string            `json:"message,omitempty"`
	// Confirm is the question a delete asks first.
	Confirm string `json:"confirm,omitempty"`
	// Old is a server older than companies: nothing here can be done.
	Old bool `json:"old,omitempty"`
}

// CompanyRow is one company; the first, ID zero, is every space.
type CompanyRow struct {
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Spaces  int    `json:"spaces"`
	Waiting int    `json:"waiting"`
}

// CompanySpaceRow is one space while a company's spaces are ticked.
type CompanySpaceRow struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
	In     bool   `json:"in"`
}

// CompaniesAction is what the screen asks for: Do "choose" (ID; zero is
// every space), "new" (Name), "rename" (ID, Name), "spaces" (ID: tick its
// spaces), "back" (to the list), "tick" (ID, Space), "delete" (ID) or
// "answer" (Yes).
type CompaniesAction struct {
	Do    string `json:"do"`
	ID    uint64 `json:"id"`
	Space uint64 `json:"space"`
	Name  string `json:"name"`
	Yes   bool   `json:"yes"`
}

type companiesScreen struct {
	choosing uint64
	message  string
	confirm  string
}

// OpenCompanies opens the screen.
func (s *Session) OpenCompanies() { s.OpenPanel(panelCompanies) }

// loadCompany reads the company last chosen for the session, and the space
// last shown in each, as the window opens.
func (s *Session) loadCompany() {
	company := prefs.LoadCompany(s.place.Host, s.name)
	spaces := prefs.LoadCompanySpaces(s.place.Host, s.name)
	s.mu.Lock()
	s.company, s.companySpace = company, spaces
	s.mu.Unlock()
}

// saveCompanyLocked writes the company chosen down. The files are a few
// bytes in the state directory; the caller holds the window's lock, never
// the server's.
func (s *Session) saveCompanyLocked() {
	prefs.SaveCompany(s.place.Host, s.name, s.company)
}

// shownLocked reports whether the sidebar lists a space: every one with no
// company chosen, the company's otherwise.
func (s *Session) shownLocked(ws uint64) bool {
	return sidebar.View{Snap: &s.snap, Company: s.company}.Shown(ws)
}

// companyLocked is the company chosen, when the session still has it.
func (s *Session) companyLocked() (proto.CompanyInfo, bool) {
	return sidebar.View{Snap: &s.snap, Company: s.company}.CompanyOf()
}

// rememberCompanySpaceLocked notes the space shown as the one to come back
// to in the company chosen, before the company changes.
func (s *Session) rememberCompanySpaceLocked() {
	if s.workspace == 0 || !s.shownLocked(s.workspace) {
		return
	}
	if s.companySpace == nil {
		s.companySpace = map[uint64]uint64{}
	}
	if s.companySpace[s.company] == s.workspace {
		return
	}
	s.companySpace[s.company] = s.workspace
	prefs.SaveCompanySpaces(s.place.Host, s.name, s.companySpace)
}

// landingSpaceLocked is where choosing the company chosen goes, zero to
// stay: the space last shown in it, so going back to a company lands where
// it was left; else, when the space shown is not in it, its first space in
// the session's order — the TUI's landingSpaceLocked.
func (s *Session) landingSpaceLocked() uint64 {
	if ws := s.companySpace[s.company]; ws != 0 && s.shownLocked(ws) {
		if _, ok := workspaceIn(s.snap, ws); ok {
			if ws == s.workspace {
				return 0
			}
			return ws
		}
	}
	if s.shownLocked(s.workspace) {
		return 0
	}
	return s.firstShownLocked()
}

// firstShownLocked is the first space the sidebar lists, zero for none.
func (s *Session) firstShownLocked() uint64 {
	for _, w := range s.snap.Workspaces {
		if s.shownLocked(w.ID) {
			return w.ID
		}
	}
	return 0
}

// settleCompanyLocked keeps the company chosen and the space shown
// together after a snapshot is read, before the view is resolved: a company
// deleted, here or by another client, stops being chosen; a window just
// opened on a space the company does not hold opens on one it does; and a
// space gone to that it does not hold chooses a company that does.
// opening is the window's first look, when the space was not chosen by
// the person but taken from the server.
func (s *Session) settleCompanyLocked(opening bool) {
	if s.company == 0 || len(s.snap.Workspaces) == 0 {
		// Only once there is a session to judge by: an empty snapshot
		// must not throw the choice away.
		return
	}
	if _, ok := s.companyLocked(); !ok {
		s.company = 0
		s.saveCompanyLocked()
		return
	}
	if s.workspace == 0 || s.shownLocked(s.workspace) {
		return
	}
	// A company chosen while on a space it does not hold — one with no
	// spaces, whose landing is nowhere — stays chosen until the person goes
	// to another space, as the TUI's does: there the company follows a space
	// only when one is gone to (revealCompanyLocked), never on a snapshot.
	// Doing it here on every snapshot undid the choice at once (2026-12-02).
	if !opening && s.workspace == s.companyChosenOn {
		return
	}
	if opening {
		if ws := s.landingSpaceLocked(); ws != 0 {
			s.workspace, s.tab, s.focus = ws, 0, 0
			return
		}
	}
	s.rememberCompanySpaceLocked()
	s.company = sidebar.CompanyHolding(&s.snap, s.workspace)
	s.saveCompanyLocked()
}

// intoCompany puts a space just made into the company chosen: the person
// is organising that company's work, and a space that appeared nowhere in
// the list would be lost the moment it was made — the TUI's newWorkspace.
func (s *Session) intoCompany(ws uint64) error {
	s.mu.Lock()
	c := s.client
	company, chosen := s.companyLocked()
	s.mu.Unlock()
	if !chosen {
		return nil
	}
	return c.AssignCompany(company.ID, ws, true)
}

// chooseCompany shows a company's spaces, or every space for zero, and
// goes to the space last shown in it, or to one of them when the space
// shown is not.
func (s *Session) chooseCompany(id uint64) error {
	return s.refreshWith(func() {
		s.rememberCompanySpaceLocked()
		s.company = id
		s.saveCompanyLocked()
		if ws := s.landingSpaceLocked(); ws != 0 {
			s.workspace, s.tab, s.focus = ws, 0, 0
		}
		s.companyChosenOn = s.workspace
	})
}

// companyHeadingLocked is what the "Spaces" heading says of the company
// shown, for the state.
func (s *Session) companyHeadingLocked(st *State) {
	if s.client == nil || !s.client.Supports(proto.MethodCompanyCreate) {
		return
	}
	st.CompaniesOffered = true
	st.Companies = len(s.snap.Companies)
	c, ok := s.companyLocked()
	if !ok {
		return
	}
	st.Company = c.Name
	info := sidebar.PaneIndex(&s.snap)
	for _, w := range s.snap.Workspaces {
		if !s.shownLocked(w.ID) {
			st.WaitingElsewhere += sidebar.WaitingIn(w, info)
		}
	}
}

// companiesStateLocked is the screen, laid out from the snapshot each time
// the state is read, so a company another client changes shows at once.
func (s *Session) companiesStateLocked() *CompaniesState {
	v := s.tools.companies
	st := &CompaniesState{Message: v.message, Confirm: v.confirm}
	st.Old = s.client == nil || !s.client.Supports(proto.MethodCompanyCreate)
	if st.Old {
		st.Message = "this server is older than companies; " + tools.HandoffCommand(s.name) + " moves it to this build"
	}
	names := s.namesLocked()
	for _, e := range sidebar.CompanyEntries(&s.snap, names) {
		st.Entries = append(st.Entries, CompanyRow{ID: e.ID, Name: e.Name, Spaces: e.Spaces, Waiting: e.Waiting})
	}
	if _, ok := s.companyLocked(); ok {
		st.Active = s.company
	}
	if v.choosing != 0 {
		name, spaces, ok := sidebar.CompanySpaces(&s.snap, v.choosing, names)
		if !ok {
			// Deleted while its spaces were being ticked: back to the list.
			v.choosing = 0
		} else {
			st.Choosing, st.ChoosingName = v.choosing, name
			for _, sp := range spaces {
				row := CompanySpaceRow{ID: sp.ID, Name: sp.Name, Detail: sp.Detail, In: sp.In}
				// Named as its card in the sidebar is — its name, else its
				// folder's — rather than the TUI's "-": a list of dashes
				// gave no way to tell the spaces apart.
				if w, ok := workspaceIn(s.snap, sp.ID); ok && w.Name == "" {
					row.Name = "space"
					if w.Dir != "" {
						row.Name = filepath.Base(w.Dir)
						row.Detail = strings.TrimPrefix(strings.TrimSpace(tools.TildeHome(w.Dir)+" · "+row.Detail), " · ")
						row.Detail = strings.TrimSuffix(row.Detail, " ·")
					}
				}
				st.Spaces = append(st.Spaces, row)
			}
		}
	}
	return st
}

// companiesSay puts a line under the list.
func (s *Session) companiesSay(msg string) {
	s.mu.Lock()
	if v := s.tools.companies; v != nil {
		v.message = msg
	}
	s.mu.Unlock()
	s.stateChanged()
}

// Companies does what the screen asks.
func (s *Session) Companies(act CompaniesAction) error {
	s.mu.Lock()
	v, c := s.tools.companies, s.client
	s.mu.Unlock()
	if v == nil {
		return nil
	}
	if act.Do != "answer" && act.Do != "back" && !c.Supports(proto.MethodCompanyCreate) {
		return nil
	}
	// What went wrong is said on the screen, where the person is looking,
	// not in the window's status line behind it.
	if err := s.companiesDo(v, act); err != nil {
		s.companiesSay(err.Error())
	}
	return nil
}

func (s *Session) companiesDo(v *companiesScreen, act CompaniesAction) error {
	s.mu.Lock()
	c := s.client
	v.message = ""
	s.mu.Unlock()
	switch act.Do {
	case "choose":
		if err := s.chooseCompany(act.ID); err != nil {
			return err
		}
		// Chosen is done with: the screen closes onto the list it chose,
		// as the TUI's panel does on enter.
		s.OpenPanel("")
		return nil
	case "new":
		name := strings.TrimSpace(act.Name)
		if name == "" {
			return fmt.Errorf("a company needs a name")
		}
		id, err := c.CreateCompany(name, 0)
		if err != nil {
			return err
		}
		// A new company is offered its spaces to tick at once: an empty
		// company chosen would only show an empty list.
		s.mu.Lock()
		v.choosing = id
		s.mu.Unlock()
		return s.refresh()
	case "rename":
		name := strings.TrimSpace(act.Name)
		if act.ID == 0 || name == "" {
			return nil
		}
		if err := c.RenameCompany(act.ID, name); err != nil {
			return err
		}
		return s.refresh()
	case "spaces":
		if act.ID == 0 {
			return fmt.Errorf("choose a company first: all spaces is not one")
		}
		s.mu.Lock()
		v.choosing = act.ID
		s.mu.Unlock()
		s.stateChanged()
		return nil
	case "back":
		s.mu.Lock()
		v.choosing = 0
		s.mu.Unlock()
		s.stateChanged()
		return nil
	case "tick":
		// Ticked against the snapshot: a tick flips what the space is now.
		s.mu.Lock()
		co, ok := sidebar.View{Snap: &s.snap, Company: act.ID}.CompanyOf()
		s.mu.Unlock()
		if !ok {
			return nil
		}
		in := !slices.Contains(co.Workspaces, act.Space)
		if err := c.AssignCompany(act.ID, act.Space, in); err != nil {
			return err
		}
		return s.refresh()
	case "delete":
		if act.ID == 0 {
			return fmt.Errorf("choose a company first: all spaces is not one")
		}
		name := ""
		s.mu.Lock()
		for _, co := range s.snap.Companies {
			if co.ID == act.ID {
				name = co.Name
			}
		}
		s.mu.Unlock()
		s.ask("delete the company "+name+"? Its spaces are all still there.",
			func(q string) { v.confirm = q },
			func() error {
				if err := c.DeleteCompany(act.ID); err != nil {
					return err
				}
				s.companiesSay("deleted; its spaces are all still there")
				return s.refresh()
			})
		return nil
	case "answer":
		return s.answer(act.Yes, func() { v.confirm = "" })
	}
	return nil
}
