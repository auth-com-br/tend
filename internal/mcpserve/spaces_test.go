package mcpserve

import (
	"strings"
	"testing"
)

// spacesFake is a session with two spaces — the caller's, and acme — a
// group with a folder, and one company.
func spacesFake() *fakeAPI {
	f := newFake()
	f.answers["workspace.list"] = map[string]any{"workspaces": []any{
		map[string]any{"workspace_id": "w_2", "name": "tend", "dir": "/work", "tabs": 2.0},
		map[string]any{"workspace_id": "w_5", "name": "acme-api", "dir": "/acme", "group": "Clientes", "companies": []any{"c_1"}, "tabs": 1.0},
	}}
	f.answers["group.list"] = map[string]any{"groups": []any{
		map[string]any{"name": "Clientes", "dir": "/clientes", "workspaces": []any{"w_5"}},
	}}
	f.answers["company.list"] = map[string]any{"companies": []any{
		map[string]any{"company_id": "c_1", "name": "Acme", "workspaces": []any{"w_5"}},
	}}
	f.answers["workspace.create"] = map[string]any{"workspace": map[string]any{"workspace_id": "w_7", "name": "novo", "dir": "/clientes"}}
	f.answers["company.create"] = map[string]any{"company": map[string]any{"company_id": "c_3", "name": "Beta"}}
	return f
}

func run(t *testing.T, s *Server, tool string, args map[string]any) (string, bool) {
	t.Helper()
	return toolText(t, session(t, s, callTool(tool, args))[0])
}

func called(f *fakeAPI, prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// TestAnAgentMakesASpaceInAGroupAndACompanyByTheirNames: asked to make a
// space for a client, the agent names the group and the company as the
// person said them, and the space starts in the group's folder. If it
// regresses, an agent asked to "make a new space" cannot (the owner's,
// 2026-12-02).
func TestAnAgentMakesASpaceInAGroupAndACompanyByTheirNames(t *testing.T) {
	f := spacesFake()
	s := &Server{API: f, Caller: "p_1"}
	out, isErr := run(t, s, "create_space", map[string]any{"name": "novo", "group": "Clientes", "company": "acme"})
	if isErr || !strings.Contains(out, "w_7") || !strings.Contains(out, `"Clientes"`) || !strings.Contains(out, "c_1") {
		t.Fatalf("create_space = %q (error %v)", out, isErr)
	}
	for _, want := range []string{
		`workspace.create {"dir":"/clientes","name":"novo"}`,
		`tab.create {"dir":"/clientes","workspace_id":"w_7"}`,
		`workspace.group {"group":"Clientes","workspace_id":"w_7"}`,
		`company.assign {"company_id":"c_1","workspace_id":"w_7"}`,
	} {
		if !called(f, want) {
			t.Errorf("not called: %s; calls: %v", want, f.calls)
		}
	}
}

// TestACompanyThatIsNotThereMakesNoSpace: the company is looked up first, so
// a name the session does not have makes nothing and says which there are.
func TestACompanyThatIsNotThereMakesNoSpace(t *testing.T) {
	f := spacesFake()
	out, isErr := run(t, &Server{API: f}, "create_space", map[string]any{"name": "x", "company": "Globex"})
	if !isErr || !strings.Contains(out, `"Acme" (c_1)`) {
		t.Errorf("create_space with an unknown company = %q (error %v)", out, isErr)
	}
	if called(f, "workspace.create") {
		t.Error("a space was made although its company is not there")
	}
}

// TestListSpacesShowsGroupsCompaniesAndYours: what an agent needs to arrange
// the session — each space's group and companies by name, which is its own.
func TestListSpacesShowsGroupsCompaniesAndYours(t *testing.T) {
	out, _ := run(t, &Server{API: spacesFake(), Caller: "p_1"}, "list_spaces", nil)
	for _, want := range []string{`w_2 name="tend" dir=/work tabs=2 (yours)`, `group="Clientes" companies=Acme (c_1)`, `"Clientes" dir=/clientes: w_5`, `c_1 "Acme": w_5`} {
		if !strings.Contains(out, want) {
			t.Errorf("list_spaces lacks %q:\n%s", want, out)
		}
	}
}

// TestAnAgentCannotCloseItsOwnSpace: closing it would stop the agent asking
// and every agent beside it, mid-task. Another space it may close.
func TestAnAgentCannotCloseItsOwnSpace(t *testing.T) {
	f := spacesFake()
	s := &Server{API: f, Caller: "p_1"}
	if out, isErr := run(t, s, "close_space", map[string]any{"space": "tend"}); !isErr || !strings.Contains(out, "your own") {
		t.Errorf("closing its own space = %q (error %v)", out, isErr)
	}
	if called(f, "workspace.close") {
		t.Fatal("the caller's own space was closed")
	}
	if out, isErr := run(t, s, "close_space", map[string]any{"space": "acme-api"}); isErr || !called(f, `workspace.close {"workspace_id":"w_5"}`) {
		t.Errorf("closing another space = %q (error %v)", out, isErr)
	}
}

// TestASpaceNamedTwiceIsAskedForByItsID: a name two spaces share is not
// guessed at; the agent is told their ids.
func TestASpaceNamedTwiceIsAskedForByItsID(t *testing.T) {
	f := spacesFake()
	f.answers["workspace.list"] = map[string]any{"workspaces": []any{
		map[string]any{"workspace_id": "w_2", "name": "api"},
		map[string]any{"workspace_id": "w_3", "name": "API"},
	}}
	out, isErr := run(t, &Server{API: f}, "rename_space", map[string]any{"space": "api", "name": "x"})
	if !isErr || !strings.Contains(out, "w_2, w_3") || called(f, "workspace.rename") {
		t.Errorf("rename of an ambiguous name = %q (error %v), calls %v", out, isErr, f.calls)
	}
}

// TestACompanyIsMadeWithItsSpaces: the spaces are found first, so a name
// that is no space makes no company.
func TestACompanyIsMadeWithItsSpaces(t *testing.T) {
	f := spacesFake()
	out, isErr := run(t, &Server{API: f}, "create_company", map[string]any{"name": "Beta", "spaces": "acme-api, w_2"})
	if isErr || !strings.Contains(out, "c_3") || !called(f, `company.assign {"company_id":"c_3","workspace_id":"w_5"}`) || !called(f, `company.assign {"company_id":"c_3","workspace_id":"w_2"}`) {
		t.Errorf("create_company = %q (error %v), calls %v", out, isErr, f.calls)
	}
	f = spacesFake()
	if _, isErr := run(t, &Server{API: f}, "create_company", map[string]any{"name": "Beta", "spaces": "nada"}); !isErr || called(f, "company.create") {
		t.Errorf("a company was made with a space that is not there: %v", f.calls)
	}
}
