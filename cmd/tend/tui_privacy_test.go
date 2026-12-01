package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/ui"
)

// secrets are names a recording must not show; the session below is made of
// them.
var secrets = []string{"Banco Fulano", "Acme", "acme-api", "deploy-acme", "Fix Acme login", "revisor-banco", "Revisor"}

func privateTUI() *tui {
	tu := &tui{config: config.Defaults(), privacy: true, companyLoaded: true, grouped: true, sidebar: true, cols: 120, rows: 40}
	tu.snap = proto.SessionSnapshot{
		Workspaces: []proto.WorkspaceInfo{
			{ID: 1, Name: "acme-api", Group: "Acme", Branch: "feat/acme-api-login", Tabs: []proto.TabInfo{
				{ID: 1, Name: "deploy-acme", Panes: []uint64{1, 2}},
			}},
		},
		Groups:    []proto.GroupInfo{{Name: "Acme"}},
		Companies: []proto.CompanyInfo{{ID: 5, Name: "Banco Fulano", Workspaces: []uint64{1}}},
		Panes: []proto.PaneInfo{
			{ID: 1, Agent: "claude", Title: "Fix Acme login", Running: true, State: "working"},
			{ID: 2, Agent: "codex", Title: "revisor-banco", Named: true, Display: "Revisor", Running: true, State: "idle"},
		},
	}
	// seenFocus too: a focus the frame has not seen is told to a server,
	// and there is none here.
	tu.workspace, tu.tab, tu.focus, tu.seenFocus = 1, 1, 1, 1
	return tu
}

// leaks walks every string a value holds and returns those with a secret in
// them. keys are fields that hold the real name on purpose: what a click
// sends to the server, which is never drawn.
func leaks(v reflect.Value, path string, keys map[string]bool, out *[]string) {
	switch v.Kind() {
	case reflect.String:
		for _, s := range secrets {
			if strings.Contains(v.String(), s) {
				*out = append(*out, path+" = "+v.String())
			}
		}
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			leaks(v.Elem(), path, keys, out)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if keys[f.Name] || !f.IsExported() {
				continue
			}
			leaks(v.Field(i), path+"."+f.Name, keys, out)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			leaks(v.Index(i), path, keys, out)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			leaks(v.MapIndex(k), path, keys, out)
		}
	}
}

// TestAHiddenFrameHasNoNameOfTheSessionInIt: with names hidden, nothing the
// frame draws — sidebar rows and their lines, tab bar, pane titles, status
// line, a menu with group names, a toast, a message — says a name of the
// session. If it regresses, a recording published to the internet shows a
// client's name in whichever place was forgotten.
func TestAHiddenFrameHasNoNameOfTheSessionInIt(t *testing.T) {
	tu := privateTUI()
	tu.message = "moved Acme to Banco Fulano"
	tu.menu = &ui.Menu{Title: "move acme-api to", Items: []ui.MenuItem{{Label: "Acme", Arg: "Acme"}, {Label: "new group..."}}}
	// The companies panel up, choosing the spaces of the company.
	tu.companies = &ui.CompaniesView{Choosing: 5}
	tu.fillCompaniesLocked()
	f := tu.buildFrame()
	if f.Toast == nil {
		f.Toast = &ui.Toast{Title: "claude needs attention", Body: "acme-api · deploy-acme"}
		hideNamesInFrame(&f, tu.namesLocked())
	}

	var found []string
	leaks(reflect.ValueOf(f), "frame", map[string]bool{"Group": true, "Arg": true, "DropGroup": true}, &found)
	for _, l := range found {
		t.Errorf("leak: %s", l)
	}
	if f.Workspace != "espaço 1" || f.Tabs[0].Name != "aba 1" {
		t.Errorf("workspace %q, tab %q", f.Workspace, f.Tabs[0].Name)
	}
	if f.Companies == nil || len(f.Companies.Spaces) == 0 || f.Companies.ChoosingName != "empresa 1" {
		t.Errorf("companies panel: %+v", f.Companies)
	}
	if tu.menu.Items[0].Label != "Acme" || f.Menu.Items[0].Arg != "Acme" {
		t.Error("hiding changed the client's own menu, or the key the item sends")
	}
}

// TestAGroupRowKeepsItsRealNameAsItsKey: the group's heading reads "grupo 1"
// but folds, drops and opens its menu by the real name. If it regresses,
// folding a group on camera folds nothing, or renames a group that does not
// exist.
func TestAGroupRowKeepsItsRealNameAsItsKey(t *testing.T) {
	tu := privateTUI()
	for _, r := range tu.spacesSectionLocked().Rows {
		if r.Kind == ui.SidebarSpaceGroup && (r.Label != "grupo 1" || r.Group != "Acme") {
			t.Errorf("group row: label %q, key %q", r.Label, r.Group)
		}
	}
}

// TestShownAgainTheNamesComeBack: turning the mode off leaves no alias
// behind. If it regresses, the owner's own session reads "espaço 1" after
// the recording.
func TestShownAgainTheNamesComeBack(t *testing.T) {
	tu := privateTUI()
	tu.privacy = false
	f := tu.buildFrame()
	if f.Workspace != "acme-api" || f.Tabs[0].Name != "deploy-acme" {
		t.Errorf("workspace %q, tab %q", f.Workspace, f.Tabs[0].Name)
	}
}

// TestTheWindowTitleSaysNothingWhileHidden: a script's title and the
// template's tokens are both replaced by "tend". If it regresses, the screen
// recorder's window list or the taskbar shows the client's name.
func TestTheWindowTitleSaysNothingWhileHidden(t *testing.T) {
	tu := privateTUI()
	tu.snap.WindowTitle = "Acme — deploy"
	if title, ok := tu.windowTitleLocked(); !ok || title != "tend" {
		t.Errorf("title %q (%v)", title, ok)
	}
}

// TestRenamingWhileHiddenStartsEmpty: the field a rename opens with is the
// name being changed, and the frame cannot swap the text being edited. If it
// regresses, renaming a space on camera shows its real name in the field.
func TestRenamingWhileHiddenStartsEmpty(t *testing.T) {
	tu := privateTUI()
	tu.startPrompt(promptRenameSpace)
	if tu.promptText != "" {
		t.Errorf("rename seeded with %q", tu.promptText)
	}
	tu.privacy = false
	tu.startPrompt(promptRenameSpace)
	if tu.promptText != "acme-api" {
		t.Errorf("shown, the rename should start from the name: %q", tu.promptText)
	}
}
