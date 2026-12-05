package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

// pickItem picks the item of the menu open whose label starts with label.
func pickItem(t *testing.T, s *Session, label string) {
	t.Helper()
	st := s.State()
	if st.Menu == nil {
		t.Fatalf("no menu open to pick %q from", label)
	}
	for i, it := range st.Menu.Items {
		if strings.HasPrefix(it, label) {
			if err := s.PickMenu(i); err != nil {
				t.Fatalf("%s: %v", label, err)
			}
			return
		}
	}
	t.Fatalf("menu %q has no %q: %v", st.Menu.Title, label, st.Menu.Items)
}

// spaceIn is the space opened in dir, once the window has seen it.
func spaceIn(t *testing.T, s *Session, dir string) proto.WorkspaceInfo {
	t.Helper()
	var found proto.WorkspaceInfo
	waitFor(t, "a space in "+dir, func() bool {
		_ = s.refresh()
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, w := range s.snap.Workspaces {
			if w.Dir == dir {
				found = w
				return true
			}
		}
		return false
	})
	return found
}

// TestAnEmptySessionOpensOnNothing: a window on a session with nothing in
// it shows nothing — the welcome screen — rather than a shell in a space
// it made up. If it regresses, every first start opens a "main" space in
// whatever folder the server started in.
func TestAnEmptySessionOpensOnNothing(t *testing.T) {
	s := openBare(t)
	st := s.State()
	if len(st.Tabs) != 0 || len(st.Panes) != 0 || st.Workspace != 0 {
		t.Fatalf("an empty session opened on workspace %d, tabs %+v, panes %+v", st.Workspace, st.Tabs, st.Panes)
	}
}

// TestAProjectFolderIsOpenedIntoANewGroup: "add project", a new group named
// in it, then "open folder…": the folder is a space in that group, shown,
// with a terminal there. If it regresses, the sidebar's + adds nothing, or
// the project lands outside the group chosen for it.
func TestAProjectFolderIsOpenedIntoANewGroup(t *testing.T) {
	s := openBare(t)
	if err := s.SetArea(80, 24); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	s.OpenMenu("add-project", 0, 0, 0, "", 10, 10)
	if st := s.State(); st.Menu == nil || st.Menu.Items[0] != "group: none ›" {
		t.Fatalf("add project menu %+v", st.Menu)
	}
	pickItem(t, s, "group:")
	pickItem(t, s, "new group")
	if st := s.State(); st.Prompt == nil || st.Prompt.Kind != promptProjectGroup {
		t.Fatalf("new group asked for %+v", st.Prompt)
	}
	if err := s.SubmitPrompt("work"); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Menu == nil || st.Menu.Items[0] != "group: work ›" {
		t.Fatalf("after naming the group, menu %+v", st.Menu)
	}
	pickItem(t, s, "open folder")
	st := s.State()
	if st.Prompt == nil || st.Prompt.Kind != promptProjectOpen || st.Prompt.Browse == "" {
		t.Fatalf("open folder asked for %+v", st.Prompt)
	}
	if err := s.SubmitPrompt(filepath.Join(dir, "nowhere")); err == nil {
		t.Error("a folder that is not there was opened")
	}
	s.OpenMenu("add-project", 0, 0, 0, "work", 10, 10)
	pickItem(t, s, "open folder")
	if err := s.SubmitPrompt(dir); err != nil {
		t.Fatal(err)
	}
	ws := spaceIn(t, s, dir)
	if ws.Group != "work" {
		t.Errorf("the project's space is in group %q, want work", ws.Group)
	}
	st = s.State()
	if st.Workspace != ws.ID || len(st.Tabs) != 1 || len(st.Panes) != 1 {
		t.Errorf("shown: workspace %d (want %d), tabs %+v, panes %+v", st.Workspace, ws.ID, st.Tabs, st.Panes)
	}
}

// TestAProjectIsClonedAndANewOneMade: "clone from URL…" clones into the
// folder asked for, named as git names it, and opens it; "new project…"
// makes a folder a git repository and opens it, and refuses a name that
// is a path or a folder with files in it. If it regresses, the menu's
// other two ways of adding a project do nothing, or write over a folder.
func TestAProjectIsClonedAndANewOneMade(t *testing.T) {
	s := openBare(t)
	parent := t.TempDir()

	cloned := ""
	old := cloneRun
	cloneRun = func(url, dest string) ([]byte, error) {
		cloned = url
		return nil, os.MkdirAll(filepath.Join(dest, ".git"), 0o755)
	}
	t.Cleanup(func() { cloneRun = old })

	if err := s.StartProject("clone", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitPrompt("git@github.com:acme/widgets.git"); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Prompt == nil || st.Prompt.Kind != promptProjectCloneInto {
		t.Fatalf("where to clone asked for %+v", st.Prompt)
	}
	if err := s.SubmitPrompt(parent); err != nil {
		t.Fatal(err)
	}
	spaceIn(t, s, filepath.Join(parent, "widgets"))
	if cloned != "git@github.com:acme/widgets.git" {
		t.Errorf("cloned %q", cloned)
	}

	if err := s.StartProject("new", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitPrompt("a/b"); err == nil {
		t.Error("a name with a slash was taken")
	}
	if err := s.StartProject("new", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitPrompt("fresh"); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitPrompt(parent); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(parent, "fresh")
	spaceIn(t, s, fresh)
	if _, err := os.Stat(filepath.Join(fresh, ".git")); err != nil {
		t.Errorf("the new project is not a git repository: %v", err)
	}

	// A folder with files in it is not made a new project over.
	if err := s.StartProject("new", ""); err != nil {
		t.Fatal(err)
	}
	_ = s.SubmitPrompt("widgets")
	if err := s.SubmitPrompt(parent); err == nil {
		t.Error("a new project was made over a folder with files in it")
	}
}

// TestAGroupsMenuAddsAProjectInIt: a group's menu has "add project here…",
// which opens the add-project menu with the group chosen. If it regresses,
// a project cannot be added straight into a group.
func TestAGroupsMenuAddsAProjectInIt(t *testing.T) {
	s := openTest(t)
	s.mu.Lock()
	ws := s.workspace
	c := s.client
	s.mu.Unlock()
	if err := c.GroupWorkspace(ws, "clients"); err != nil {
		t.Fatal(err)
	}
	_ = s.refresh()
	s.OpenMenu("group", 0, 0, 0, "clients", 10, 10)
	pickItem(t, s, "add project here")
	if st := s.State(); st.Menu == nil || st.Menu.Title != "add project" || st.Menu.Items[0] != "group: clients ›" {
		t.Fatalf("add project here opened %+v", st.Menu)
	}
}

// TestARepositorysFolderIsNamedAsGitNamesIt: the folder a clone goes in.
func TestARepositorysFolderIsNamedAsGitNamesIt(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/acme/widgets.git": "widgets",
		"https://github.com/acme/widgets/":    "widgets",
		"git@github.com:acme/widgets.git":     "widgets",
		"git@host:widgets":                    "widgets",
		"":                                    "project",
	} {
		if got := repoName(url); got != want {
			t.Errorf("repoName(%q) = %q, want %q", url, got, want)
		}
	}
}

// TestAnEmptyGroupIsMadeFromTheAddMenu: "new group…" in the + menu makes a
// group with no space in it, listed in the sidebar, and a space can be put
// in it afterwards; "new group…" in the group submenu makes it at once too.
// If it regresses, a group can only be made from a space, which is not how
// the owner works: the group first, then its spaces.
func TestAnEmptyGroupIsMadeFromTheAddMenu(t *testing.T) {
	s := openBare(t)
	s.OpenMenu("add-project", 0, 0, 0, "", 10, 10)
	pickItem(t, s, "new group")
	if st := s.State(); st.Prompt == nil || st.Prompt.Kind != promptMakeGroup {
		t.Fatalf("new group asked for %+v", st.Prompt)
	}
	if err := s.SubmitPrompt("clients"); err != nil {
		t.Fatal(err)
	}
	s.OpenMenu("add-project", 0, 0, 0, "", 10, 10)
	pickItem(t, s, "group:")
	pickItem(t, s, "new group")
	if err := s.SubmitPrompt("internal"); err != nil {
		t.Fatal(err)
	}
	s.CancelPrompt()
	s.mu.Lock()
	var names []string
	for _, g := range s.snap.Groups {
		names = append(names, g.Name)
	}
	s.mu.Unlock()
	if strings.Join(names, ",") != "clients,internal" {
		t.Fatalf("groups %v, want clients and internal, empty", names)
	}
	// Listed in the sidebar while empty.
	listed := false
	for _, sp := range s.State().Spaces {
		listed = listed || sp.Group == "clients"
	}
	if !listed {
		t.Errorf("the empty group is not in the sidebar: %+v", s.State().Spaces)
	}
}

// TestANewProjectsFolderIsAlwaysAskedFor: with a group that has a folder,
// "new project…" still asks where to make it, the group's folder written in
// ready to confirm or change, and makes it where the answer says. If it
// regresses, a new project lands in the group's folder without the owner
// choosing, which is what they asked not to happen.
func TestANewProjectsFolderIsAlwaysAskedFor(t *testing.T) {
	s := openBare(t)
	home, other := t.TempDir(), t.TempDir()
	if err := s.NewGroup("clients"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if err := c.SetGroupDir("clients", home); err != nil {
		t.Fatal(err)
	}
	_ = s.refresh()
	if err := s.StartProject("new", "clients"); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitPrompt("fresh"); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Prompt == nil || st.Prompt.Kind != promptProjectNewIn {
		t.Fatalf("the folder was not asked for: %+v", st.Prompt)
	}
	if st.Prompt.Text != tildeHome(home) {
		t.Errorf("the folder prompt starts on %q, want the group's %q", st.Prompt.Text, tildeHome(home))
	}
	if err := s.SubmitPrompt(other); err != nil {
		t.Fatal(err)
	}
	spaceIn(t, s, filepath.Join(other, "fresh"))
}
