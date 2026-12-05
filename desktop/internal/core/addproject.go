package core

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/ui"
)

// Adding a project, as Orca's "add project" does: a folder already on this
// machine, a repository cloned from a URL, or a new folder made a git
// repository — each opened as a space with a terminal in it. tend's own
// twist is the group: chosen in the same menu, or made there, so a project
// lands where it belongs. Window only: the TUI keeps herdr's ways of making
// spaces, and a window on another machine has none of these, since the
// cloning and the folders would be this machine's and not the server's.

// The add-project menu's items, and its prompts.
const (
	menuProjectGroup     = "project-group"     // the group it goes in, a submenu
	menuProjectInto      = "project-into"      // a group chosen in that submenu (Arg)
	menuProjectGroupNew  = "project-group-new" // a new group, named by a prompt
	menuProjectOpen      = "project-open"
	menuProjectClone     = "project-clone"
	menuProjectNew       = "project-new"
	menuProjectHere      = "project-here"       // a group's menu: this menu, in it
	menuProjectMakeGroup = "project-make-group" // an empty group, spaces put in it later

	promptProjectGroup     = "project-group"
	promptMakeGroup        = "make-group"
	promptProjectOpen      = "project-open"
	promptProjectClone     = "project-clone"
	promptProjectCloneInto = "project-clone-into"
	promptProjectNew       = "project-new"
	promptProjectNewIn     = "project-new-in"
)

// errRemoteProject is adding a project from a window on another machine.
var errRemoteProject = errors.New("projects are added from a window on the server's machine")

// addProjectMenu is the "add project" menu, the project going into group
// ("" for none).
func addProjectMenu(group string, x, y int) ui.Menu {
	into := "none"
	if group != "" {
		into = group
	}
	return ui.Menu{
		Title: "add project",
		Items: []ui.MenuItem{
			{Label: "group: " + into + " ›", Action: menuProjectGroup},
			{Label: "open folder…", Action: menuProjectOpen},
			{Label: "clone from URL…", Action: menuProjectClone},
			{Label: "new project…", Action: menuProjectNew},
			{Label: "new group…", Action: menuProjectMakeGroup},
		},
		X: x, Y: y, Group: group,
	}
}

// groupMenuLocked is the submenu choosing the group a project goes in: none,
// each group there is, or a new one. Called with s.mu held.
func (s *Session) groupMenuLocked(m ui.Menu) ui.Menu {
	items := []ui.MenuItem{{Label: "no group", Action: menuProjectInto}}
	for _, g := range s.snap.Groups {
		items = append(items, ui.MenuItem{Label: g.Name, Action: menuProjectInto, Arg: g.Name})
	}
	items = append(items, ui.MenuItem{Label: "new group…", Action: menuProjectGroupNew})
	return ui.Menu{Title: "into group", Items: items, X: m.X, Y: m.Y, Group: m.Group}
}

// groupDirLocked is a group's folder, "" for none or no group. Called with
// s.mu held.
func (s *Session) groupDirLocked(group string) string {
	for _, g := range s.snap.Groups {
		if g.Name == group {
			return g.Dir
		}
	}
	return ""
}

// runProjectMenu does what an item of the add-project menu, or of the group
// submenu, asks.
func (s *Session) runProjectMenu(m ui.Menu, item ui.MenuItem) error {
	if s.place.Remote() {
		return errRemoteProject
	}
	switch item.Action {
	case menuProjectHere:
		s.openSubmenu(addProjectMenu(m.Group, m.X, m.Y))
	case menuProjectGroup:
		s.mu.Lock()
		sub := s.groupMenuLocked(m)
		s.mu.Unlock()
		s.openSubmenu(sub)
	case menuProjectInto:
		s.openSubmenu(addProjectMenu(item.Arg, m.X, m.Y))
	case menuProjectGroupNew:
		s.setPrompt(&Prompt{Kind: promptProjectGroup, Title: "new group for the project"})
	case menuProjectMakeGroup:
		s.setPrompt(&Prompt{Kind: promptMakeGroup, Title: "name of the new group"})
	case menuProjectOpen, menuProjectClone, menuProjectNew:
		return s.StartProject(strings.TrimPrefix(item.Action, "project-"), m.Group)
	}
	return nil
}

// StartProject asks for what adding a project needs: "open" a folder,
// "clone" a URL, or "new" a name, the project going into group.
func (s *Session) StartProject(do, group string) error {
	if s.place.Remote() {
		return errRemoteProject
	}
	s.mu.Lock()
	dir := s.groupDirLocked(group)
	s.mu.Unlock()
	switch do {
	case "open":
		s.setPrompt(&Prompt{Kind: promptProjectOpen, Title: "folder to open", Text: tildeHome(dir), Group: group, Browse: s.browseFrom(dir)})
	case "clone":
		s.setPrompt(&Prompt{Kind: promptProjectClone, Title: "git URL to clone", Group: group})
	case "new":
		s.setPrompt(&Prompt{Kind: promptProjectNew, Title: "name of the new project", Group: group})
	default:
		return fmt.Errorf("no way to add a project called %q", do)
	}
	return nil
}

// projectAnswer is a project prompt's line, typed and confirmed.
func (s *Session) projectAnswer(p *Prompt, text string) error {
	if text == "" {
		return nil
	}
	s.mu.Lock()
	groupDir := s.groupDirLocked(p.Group)
	s.mu.Unlock()
	switch p.Kind {
	case promptProjectGroup:
		// Made now, empty, so it is there even if no project is added.
		if err := s.NewGroup(text); err != nil {
			return err
		}
		s.openSubmenu(addProjectMenu(text, -1, -1))
	case promptMakeGroup:
		return s.NewGroup(text)
	case promptProjectOpen:
		dir := expandHome(text)
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			return fmt.Errorf("no folder %s", text)
		}
		return s.OpenProject(dir, p.Group)
	case promptProjectClone:
		// The folder is always asked for, the group's as the answer ready to
		// confirm: the owner chooses where every project goes.
		s.setPrompt(&Prompt{Kind: promptProjectCloneInto, Title: "folder to clone it into", Text: startDir(groupDir),
			Group: p.Group, Arg: text, Browse: s.browseFrom(groupDir)})
	case promptProjectCloneInto:
		go s.cloneProject(p.Arg, expandHome(text), p.Group)
	case promptProjectNew:
		if strings.ContainsRune(text, '/') || text == "." || text == ".." {
			return fmt.Errorf("%q is not a folder's name", text)
		}
		s.setPrompt(&Prompt{Kind: promptProjectNewIn, Title: "folder to make " + text + " in", Text: startDir(groupDir),
			Group: p.Group, Arg: text, Browse: s.browseFrom(groupDir)})
	case promptProjectNewIn:
		return s.newProject(filepath.Join(expandHome(text), p.Arg), p.Group)
	}
	return nil
}

// NewGroup makes an empty group, for spaces to be put in afterwards — the
// group first, as the owner works — in the company chosen, so it is listed
// where it was made.
func (s *Session) NewGroup(name string) error {
	s.mu.Lock()
	c := s.client
	var company uint64
	if co, chosen := s.companyLocked(); chosen {
		company = co.ID
	}
	s.mu.Unlock()
	if err := c.NewGroup(name, company); err != nil {
		if errors.Is(err, proto.ErrUnknownMethod) {
			return errors.New("the server is older than this window: run tend handoff to make empty groups")
		}
		return err
	}
	return s.refresh()
}

// OpenProject opens a folder as a space, with a terminal in it, in group
// ("" for none), and shows it.
func (s *Session) OpenProject(dir, group string) error {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	ws, err := c.NewWorkspaceIn("", dir)
	if err != nil {
		return err
	}
	if group != "" {
		if err := c.GroupWorkspace(ws, group); err != nil {
			return err
		}
	}
	if err := s.intoCompany(ws); err != nil {
		return err
	}
	tab, _, err := c.NewTab(ws, "", proto.PaneSpec{Dir: dir})
	if err != nil {
		return err
	}
	return s.refreshWith(func() { s.workspace, s.tab, s.focus = ws, tab, 0 })
}

// cloneRun runs git clone; a test puts a stand-in.
var cloneRun = func(url, dest string) ([]byte, error) {
	return exec.Command("git", "clone", "--quiet", "--", url, dest).CombinedOutput()
}

// cloneProject clones url into a folder of parent named after the
// repository, off the main thread, saying so in the status line, and opens
// it as a space.
func (s *Session) cloneProject(url, parent, group string) {
	dest := filepath.Join(parent, repoName(url))
	if _, err := os.Stat(dest); err == nil {
		s.status("already there: " + tildeHome(dest))
		return
	}
	s.status("cloning " + url + "…")
	if out, err := cloneRun(url, dest); err != nil {
		why := strings.TrimSpace(string(out))
		if why == "" {
			why = err.Error()
		}
		s.status("clone failed: " + lastLine(why))
		return
	}
	if err := s.OpenProject(dest, group); err != nil {
		s.status("cloned, but not opened: " + err.Error())
		return
	}
	s.status("cloned " + tildeHome(dest))
}

// newProject makes a folder a git repository and opens it as a space. An
// existing folder with something in it is not taken over.
func (s *Session) newProject(dir, group string) error {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is already there, with files in it", tildeHome(dir))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// A project without git is still a project: git missing is no reason
	// not to open it.
	if _, err := exec.LookPath("git"); err == nil {
		if out, err := exec.Command("git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
			return fmt.Errorf("git init: %s", lastLine(strings.TrimSpace(string(out))))
		}
	}
	return s.OpenProject(dir, group)
}

// startDir is the folder a "where" prompt starts on: the group's, else home.
func startDir(groupDir string) string {
	if groupDir == "" {
		return "~/"
	}
	return tildeHome(groupDir)
}

// repoName is the folder a repository's URL is cloned into, as git names
// it: the last part of the path, without .git.
func repoName(url string) string {
	url = strings.TrimRight(url, "/")
	if i := strings.LastIndexAny(url, "/:"); i >= 0 {
		url = url[i+1:]
	}
	url = strings.TrimSuffix(url, ".git")
	if url == "" {
		return "project"
	}
	return url
}

// lastLine is the last line of what a command printed: git's reason.
func lastLine(s string) string {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}
