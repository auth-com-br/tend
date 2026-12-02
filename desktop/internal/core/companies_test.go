package core

import (
	"testing"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/prefs"
)

// spaceIDs are the spaces the sidebar lists now.
func spaceIDs(st State) []uint64 {
	var out []uint64
	for _, r := range st.Spaces {
		if r.Kind == "space" {
			out = append(out, r.Workspace)
		}
	}
	return out
}

// newCompany makes a company from the screen and ticks the spaces given,
// as the person does: create, then tick on the screen it opens onto.
func newCompany(t *testing.T, s *Session, name string, spaces ...uint64) uint64 {
	t.Helper()
	s.OpenCompanies()
	if err := s.Companies(CompaniesAction{Do: "new", Name: name}); err != nil {
		t.Fatal(err)
	}
	cs := s.State().CompaniesScreen
	if cs == nil || cs.Choosing == 0 || cs.ChoosingName != name {
		t.Fatalf("after making %q the screen is %+v; want its spaces offered to tick", name, cs)
	}
	for _, ws := range spaces {
		if err := s.Companies(CompaniesAction{Do: "tick", ID: cs.Choosing, Space: ws}); err != nil {
			t.Fatal(err)
		}
	}
	if m := s.State().CompaniesScreen.Message; m != "" {
		t.Fatalf("the screen says %q", m)
	}
	return cs.Choosing
}

// TestACompanyMadeInTheWindowFiltersTheSidebarAndIsKeptForTheTerminal: a
// company is made and filled on the companies screen, choosing it lists its
// spaces only, the heading names it, and the choice is in the file the
// terminal reads, so both open on it. If it regresses, the window can show
// every space only — the owner's report: "the desktop has the groups and
// not the companies".
func TestACompanyMadeInTheWindowFiltersTheSidebarAndIsKeptForTheTerminal(t *testing.T) {
	s := openTest(t)
	first := s.State().Workspace
	if err := s.NewWorkspace(); err != nil {
		t.Fatal(err)
	}
	second := s.State().Workspace
	if first == 0 || second == first {
		t.Fatalf("spaces %d and %d", first, second)
	}

	acme := newCompany(t, s, "acme", second)
	cs := s.State().CompaniesScreen
	for _, sp := range cs.Spaces {
		if sp.In != (sp.ID == second) {
			t.Errorf("space %d ticked %v", sp.ID, sp.In)
		}
		// Named as the sidebar names it: a space made with no name is
		// called by its folder, never the terminal's "-".
		if sp.Name == "" || sp.Name == "-" {
			t.Errorf("space %d is listed as %q", sp.ID, sp.Name)
		}
	}
	if err := s.Companies(CompaniesAction{Do: "choose", ID: acme}); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if got := spaceIDs(st); len(got) != 1 || got[0] != second {
		t.Errorf("with acme chosen the sidebar lists %v, want only %d", got, second)
	}
	if st.Company != "acme" || st.Companies != 1 || !st.CompaniesOffered {
		t.Errorf("heading: company %q of %d (offered %v), want acme of 1", st.Company, st.Companies, st.CompaniesOffered)
	}
	if st.Panel != "" {
		t.Errorf("choosing left the %q screen open", st.Panel)
	}
	if got := prefs.LoadCompany("", s.name); got != acme {
		t.Errorf("the terminal's file says %d, want %d", got, acme)
	}

	again, err := Open(s.name, tendBin, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if st := again.State(); st.Company != "acme" || len(spaceIDs(st)) != 1 {
		t.Errorf("reopened: company %q, spaces %v; want acme and its one space", st.Company, spaceIDs(st))
	}

	// Every space again.
	s.OpenCompanies()
	if err := s.Companies(CompaniesAction{Do: "choose", ID: 0}); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Company != "" || len(spaceIDs(st)) != 2 {
		t.Errorf("all spaces: company %q, spaces %v", st.Company, spaceIDs(st))
	}
}

// TestASpaceMadeWhileACompanyIsChosenGoesIntoIt: a new space appears in the
// list it was made from. If it regresses, a space made while a company is
// shown vanishes from the sidebar the moment it is made.
func TestASpaceMadeWhileACompanyIsChosenGoesIntoIt(t *testing.T) {
	s := openTest(t)
	first := s.State().Workspace
	acme := newCompany(t, s, "acme", first)
	if err := s.Companies(CompaniesAction{Do: "choose", ID: acme}); err != nil {
		t.Fatal(err)
	}
	if err := s.NewWorkspace(); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if got := spaceIDs(st); len(got) != 2 || st.Company != "acme" {
		t.Errorf("after a new space: company %q lists %v, want acme with two", st.Company, got)
	}
}

// TestGoingToASpaceTheCompanyHidesShowsIt: a space gone to from outside
// the list — an agent's notice, the palette — chooses a company that holds
// it, or every space. If it regresses, the window shows a space the sidebar
// does not list, and the person cannot see where they are.
func TestGoingToASpaceTheCompanyHidesShowsIt(t *testing.T) {
	s := openTest(t)
	first := s.State().Workspace
	if err := s.NewWorkspace(); err != nil {
		t.Fatal(err)
	}
	second := s.State().Workspace
	acme := newCompany(t, s, "acme", first)
	if err := s.Companies(CompaniesAction{Do: "choose", ID: acme}); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Workspace != first {
		t.Fatalf("choosing acme shows space %d, want its own %d", st.Workspace, first)
	}
	if err := s.ShowWorkspace(second); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Workspace != second || st.Company != "" || len(spaceIDs(st)) != 2 {
		t.Errorf("went to %d: shows %d, company %q, lists %v", second, st.Workspace, st.Company, spaceIDs(st))
	}
}

// TestACompanyWithNoSpacesStaysChosen: a company just made, or one whose
// spaces are not ticked yet, is chosen like any other — the sidebar lists
// nothing and the heading names it — and stays chosen while the person is on
// the space they chose it from. If it regresses, choosing it bounces straight
// back to every space: the owner's report (2026-12-02), "I search, I choose
// a company and it does not change" — on a company with 0 spaces.
func TestACompanyWithNoSpacesStaysChosen(t *testing.T) {
	s := openTest(t)
	first := s.State().Workspace
	empty := newCompany(t, s, "edimar")
	if err := s.Companies(CompaniesAction{Do: "back"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Companies(CompaniesAction{Do: "choose", ID: empty}); err != nil {
		t.Fatal(err)
	}
	// Another snapshot, as any change in the session brings.
	if err := s.refreshWith(nil); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Company != "edimar" || len(spaceIDs(st)) != 0 {
		t.Errorf("chose edimar: company %q, lists %v; want edimar and no space", st.Company, spaceIDs(st))
	}
	if st.Workspace != first {
		t.Errorf("the pane moved to space %d, want it left on %d", st.Workspace, first)
	}
}

// TestDeletingACompanyAsksFirstAndKeepsItsSpaces: a delete is a question,
// and its answer leaves every space where it was. If it regresses, a
// misclick deletes a company, or deleting one looks like losing work.
func TestDeletingACompanyAsksFirstAndKeepsItsSpaces(t *testing.T) {
	s := openTest(t)
	first := s.State().Workspace
	acme := newCompany(t, s, "acme", first)
	if err := s.Companies(CompaniesAction{Do: "choose", ID: acme}); err != nil {
		t.Fatal(err)
	}
	s.OpenCompanies()
	if err := s.Companies(CompaniesAction{Do: "rename", ID: acme, Name: "globex"}); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Company != "globex" {
		t.Errorf("renamed: heading says %q", st.Company)
	}
	if err := s.Companies(CompaniesAction{Do: "delete", ID: acme}); err != nil {
		t.Fatal(err)
	}
	if q := s.State().CompaniesScreen.Confirm; q == "" {
		t.Fatal("a delete did not ask first")
	}
	if s.State().Companies != 1 {
		t.Fatal("the company went before the answer")
	}
	if err := s.Companies(CompaniesAction{Do: "answer", Yes: true}); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Companies != 0 || st.Company != "" || len(spaceIDs(st)) != 1 {
		t.Errorf("deleted: %d companies, heading %q, spaces %v", st.Companies, st.Company, spaceIDs(st))
	}
	if got := prefs.LoadCompany("", s.name); got != 0 {
		t.Errorf("the terminal's file still chooses %d", got)
	}
}
