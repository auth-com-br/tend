package mcpserve

import (
	"errors"
	"fmt"
	"strings"
)

// The space tools: an agent arranges the session as the person does from the
// sidebar — makes a space for a piece of work, files it in a group and a
// company, names it, opens a tab in it, closes it. The owner asked for it
// (2026-12-02): an agent could start agents but, asked to "make a new space"
// or "a group of spaces", had nothing to do it with but `tend api` and the
// JSON of each method guessed.
//
// Each tool is calls on the automation socket (api/spaces.go and the
// workspace and tab methods), so what the sidebar shows changes at once for
// every client. Spaces and companies are named by id (w_3, c_2) or by their
// name; a group is its name.

var spaceArg = str("The space: its id (w_3) or its name, from list_spaces.")

var spaceTools = []map[string]any{
	{
		"name": "list_spaces",
		"description": "The tend session's spaces — id, name, folder, group, companies, tabs — then its groups and its " +
			"companies. A space is a project's workspace in the sidebar; groups gather spaces under a heading; " +
			"a company is a set of spaces shown on its own (a client's).",
		"inputSchema": schema(map[string]any{}),
	},
	{
		"name": "create_space",
		"description": "Make a new space, with a shell in it, optionally in a group (made when it is new) and in a " +
			"company. With a group that has a folder and no dir given, the space starts in the group's folder. Returns its id.",
		"inputSchema": schema(map[string]any{
			"name":    str("Its name, as the sidebar shows it."),
			"dir":     str("The folder it starts in. Default: the group's folder, or the home folder."),
			"group":   str("The group to put it in; made if there is none by that name."),
			"company": str("The company to put it in: its id (c_2) or its name. It must exist: create_company makes one."),
		}, "name"),
	},
	{
		"name":        "rename_space",
		"description": "Give a space another name.",
		"inputSchema": schema(map[string]any{"space": spaceArg, "name": str("The new name.")}, "space", "name"),
	},
	{
		"name": "set_space_group",
		"description": "Put a space in a group, made when it is new, or take it out of its group with an empty group. " +
			"The group it leaves stays, even empty.",
		"inputSchema": schema(map[string]any{
			"space": spaceArg,
			"group": str("The group's name; empty to take the space out of any."),
		}, "space", "group"),
	},
	{
		"name": "update_group",
		"description": "Rename a group (every space in it goes with it; a name another group has merges the two), " +
			"or set the folder its new spaces start in.",
		"inputSchema": schema(map[string]any{
			"group": str("The group's name, from list_spaces."),
			"name":  str("Its new name."),
			"dir":   str("The folder its new spaces start in; it must exist."),
		}, "group"),
	},
	{
		"name":        "create_company",
		"description": "Make a company — a set of spaces shown on its own, as a client's — optionally with spaces in it.",
		"inputSchema": schema(map[string]any{
			"name":   str("Its name."),
			"spaces": str("Spaces to put in it, comma-separated ids or names (optional)."),
		}, "name"),
	},
	{
		"name":        "set_space_company",
		"description": "Put a space in a company, or with remove take it out. A space may be in several companies.",
		"inputSchema": schema(map[string]any{
			"space":   spaceArg,
			"company": str("The company: its id (c_2) or its name."),
			"remove":  map[string]any{"type": "boolean", "description": "Take the space out of the company instead."},
		}, "space", "company"),
	},
	{
		"name":        "open_tab",
		"description": "Open a new tab with a shell in a space. Returns its pane id; start_agent starts an agent in your own space instead.",
		"inputSchema": schema(map[string]any{
			"space": spaceArg,
			"name":  str("The tab's name (optional)."),
			"dir":   str("The folder its shell starts in. Default: the space's."),
		}, "space"),
	},
	{
		"name": "close_space",
		"description": "Close a space and stop every program in it — agents mid-task included, which are lost. " +
			"Only when the person asked for it. Your own space cannot be closed from here.",
		"inputSchema": schema(map[string]any{"space": spaceArg}, "space"),
	},
}

func init() { tools = append(tools, spaceTools...) }

// spaceCall runs one of the space tools; ok is false for a tool that is not
// one of them.
func (s *Server) spaceCall(name string, args map[string]any) (string, bool, error) {
	var out string
	var err error
	switch name {
	case "list_spaces":
		out, err = s.listSpaces()
	case "create_space":
		out, err = s.createSpace(args)
	case "rename_space":
		out, err = s.renameSpace(args)
	case "set_space_group":
		out, err = s.setSpaceGroup(args)
	case "update_group":
		out, err = s.updateGroup(args)
	case "create_company":
		out, err = s.createCompany(args)
	case "set_space_company":
		out, err = s.setSpaceCompany(args)
	case "open_tab":
		out, err = s.openTab(args)
	case "close_space":
		out, err = s.closeSpace(args)
	default:
		return "", false, nil
	}
	return out, true, err
}

func list(r map[string]any, key string) []map[string]any {
	var out []map[string]any
	items, _ := r[key].([]any)
	for _, v := range items {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func strs(v any) []string {
	var out []string
	items, _ := v.([]any)
	for _, i := range items {
		out = append(out, text(i))
	}
	return out
}

// mySpace is the space the caller's pane is in, or "" outside tend.
func (s *Server) mySpace() string {
	if s.Caller == "" {
		return ""
	}
	here, err := s.where()
	if err != nil {
		return ""
	}
	return text(here["workspace_id"])
}

func (s *Server) listSpaces() (string, error) {
	ws, err := s.API.Call("workspace.list", nil)
	if err != nil {
		return "", err
	}
	cs, err := s.API.Call("company.list", nil)
	if err != nil {
		return "", err
	}
	gs, err := s.API.Call("group.list", nil)
	if err != nil {
		return "", err
	}
	companyName := map[string]string{}
	for _, c := range list(cs, "companies") {
		companyName[text(c["company_id"])] = text(c["name"])
	}
	mine := s.mySpace()
	var b strings.Builder
	spaces := list(ws, "workspaces")
	if len(spaces) == 0 {
		b.WriteString("no spaces\n")
	}
	for _, w := range spaces {
		id := text(w["workspace_id"])
		parts := []string{id, fmt.Sprintf("name=%q", text(w["name"]))}
		if d := text(w["dir"]); d != "" {
			parts = append(parts, "dir="+d)
		}
		if g := text(w["group"]); g != "" {
			parts = append(parts, fmt.Sprintf("group=%q", g))
		}
		var in []string
		for _, c := range strs(w["companies"]) {
			in = append(in, fmt.Sprintf("%s (%s)", companyName[c], c))
		}
		if len(in) > 0 {
			parts = append(parts, "companies="+strings.Join(in, ", "))
		}
		if n, ok := w["tabs"].(float64); ok {
			parts = append(parts, fmt.Sprintf("tabs=%d", int(n)))
		}
		line := strings.Join(parts, " ")
		if id == mine {
			line += " (yours)"
		}
		b.WriteString(line + "\n")
	}
	if groups := list(gs, "groups"); len(groups) > 0 {
		b.WriteString("groups:\n")
		for _, g := range groups {
			line := fmt.Sprintf("  %q", text(g["name"]))
			if d := text(g["dir"]); d != "" {
				line += " dir=" + d
			}
			sp := strs(g["workspaces"])
			if len(sp) == 0 {
				line += " (empty)"
			} else {
				line += ": " + strings.Join(sp, ", ")
			}
			b.WriteString(line + "\n")
		}
	}
	if companies := list(cs, "companies"); len(companies) > 0 {
		b.WriteString("companies:\n")
		for _, c := range companies {
			line := fmt.Sprintf("  %s %q", text(c["company_id"]), text(c["name"]))
			sp := strs(c["workspaces"])
			if len(sp) == 0 {
				line += " (no spaces)"
			} else {
				line += ": " + strings.Join(sp, ", ")
			}
			b.WriteString(line + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// resolve finds one item by its id or its name, the name taken blind to
// case: what an agent was told by the person is a name, not an id.
func resolve(kind, ref, idPrefix, idKey string, items []map[string]any) (map[string]any, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("%s is required", kind)
	}
	for _, it := range items {
		if text(it[idKey]) == ref {
			return it, nil
		}
	}
	var found []map[string]any
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(text(it["name"])), ref) {
			found = append(found, it)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		var names []string
		for _, it := range items {
			names = append(names, fmt.Sprintf("%q (%s)", text(it["name"]), text(it[idKey])))
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("no %s is called %q: there are none", kind, ref)
		}
		return nil, fmt.Errorf("no %s is called %q; there are: %s", kind, ref, strings.Join(names, ", "))
	}
	var ids []string
	for _, it := range found {
		ids = append(ids, text(it[idKey]))
	}
	return nil, fmt.Errorf("several %ss are called %q: %s; name one by its id (%s…)", kind, ref, strings.Join(ids, ", "), idPrefix)
}

func (s *Server) space(ref string) (map[string]any, error) {
	r, err := s.API.Call("workspace.list", nil)
	if err != nil {
		return nil, err
	}
	return resolve("space", ref, "w_", "workspace_id", list(r, "workspaces"))
}

func (s *Server) company(ref string) (map[string]any, error) {
	r, err := s.API.Call("company.list", nil)
	if err != nil {
		return nil, err
	}
	return resolve("company", ref, "c_", "company_id", list(r, "companies"))
}

func (s *Server) createSpace(args map[string]any) (string, error) {
	name, err := need(args, "name")
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(text(args["dir"]))
	group := strings.TrimSpace(text(args["group"]))
	// The company is looked up before anything is made: a space made and
	// then left out of the company asked for is half a request done.
	var company map[string]any
	if ref := strings.TrimSpace(text(args["company"])); ref != "" {
		if company, err = s.company(ref); err != nil {
			return "", err
		}
	}
	if group != "" && dir == "" {
		// A group's folder is where its spaces start, as a space made from
		// the sidebar inside the group does.
		if gs, err := s.API.Call("group.list", nil); err == nil {
			for _, g := range list(gs, "groups") {
				if text(g["name"]) == group {
					dir = text(g["dir"])
				}
			}
		}
	}
	params := map[string]any{"name": name}
	if dir != "" {
		params["dir"] = dir
	}
	r, err := s.API.Call("workspace.create", params)
	if err != nil {
		return "", err
	}
	w, _ := r["workspace"].(map[string]any)
	id := text(w["workspace_id"])
	if id == "" {
		return "", errors.New("tend made no space")
	}
	done := fmt.Sprintf("made space %s %q", id, name)
	if d := text(w["dir"]); d != "" {
		done += " in " + d
	}
	// workspace.create makes a space with no tab (herdr's makes its first
	// one; see PORTING.md), and a space with none shows nothing to work in.
	// Its first tab, with a shell, as the sidebar's "new space" opens one.
	tab := map[string]any{"workspace_id": id}
	if d := text(w["dir"]); d != "" {
		tab["dir"] = d
	}
	t, err := s.API.Call("tab.create", tab)
	if err != nil {
		return "", fmt.Errorf("%s, but opening its first tab failed: %w", done, err)
	}
	root, _ := t["root_pane"].(map[string]any)
	done += ", its shell pane " + text(root["pane_id"])
	if group != "" {
		if _, err := s.API.Call("workspace.group", map[string]any{"workspace_id": id, "group": group}); err != nil {
			return "", fmt.Errorf("%s, but putting it in group %q failed: %w", done, group, err)
		}
		done += fmt.Sprintf(", in group %q", group)
	}
	if company != nil {
		cid := text(company["company_id"])
		if _, err := s.API.Call("company.assign", map[string]any{"company_id": cid, "workspace_id": id}); err != nil {
			return "", fmt.Errorf("%s, but putting it in company %s failed: %w", done, cid, err)
		}
		done += fmt.Sprintf(", in company %q (%s)", text(company["name"]), cid)
	}
	return done, nil
}

func (s *Server) renameSpace(args map[string]any) (string, error) {
	name, err := need(args, "name")
	if err != nil {
		return "", err
	}
	w, err := s.space(text(args["space"]))
	if err != nil {
		return "", err
	}
	id := text(w["workspace_id"])
	if _, err := s.API.Call("workspace.rename", map[string]any{"workspace_id": id, "name": name}); err != nil {
		return "", err
	}
	return fmt.Sprintf("space %s is now %q", id, name), nil
}

func (s *Server) setSpaceGroup(args map[string]any) (string, error) {
	w, err := s.space(text(args["space"]))
	if err != nil {
		return "", err
	}
	id := text(w["workspace_id"])
	group := strings.TrimSpace(text(args["group"]))
	if _, err := s.API.Call("workspace.group", map[string]any{"workspace_id": id, "group": group}); err != nil {
		return "", err
	}
	if group == "" {
		return fmt.Sprintf("space %s is in no group", id), nil
	}
	return fmt.Sprintf("space %s is in group %q", id, group), nil
}

func (s *Server) updateGroup(args map[string]any) (string, error) {
	group, err := need(args, "group")
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(text(args["name"]))
	dir, hasDir := args["dir"].(string)
	if name == "" && !hasDir {
		return "", errors.New("say what to change: name or dir")
	}
	var done []string
	// The folder first, under the name the group still has.
	if hasDir {
		if _, err := s.API.Call("group.set_dir", map[string]any{"group": group, "dir": strings.TrimSpace(dir)}); err != nil {
			return "", err
		}
		if strings.TrimSpace(dir) == "" {
			done = append(done, "its folder cleared")
		} else {
			done = append(done, "its new spaces start in "+strings.TrimSpace(dir))
		}
	}
	if name != "" {
		if _, err := s.API.Call("group.rename", map[string]any{"group": group, "name": name}); err != nil {
			return "", err
		}
		done = append(done, fmt.Sprintf("renamed %q", name))
	}
	return fmt.Sprintf("group %q: %s", group, strings.Join(done, "; ")), nil
}

func (s *Server) createCompany(args map[string]any) (string, error) {
	name, err := need(args, "name")
	if err != nil {
		return "", err
	}
	// The spaces are looked up first, so a typo makes nothing.
	var spaces []string
	for _, ref := range strings.Split(text(args["spaces"]), ",") {
		if ref = strings.TrimSpace(ref); ref == "" {
			continue
		}
		w, err := s.space(ref)
		if err != nil {
			return "", err
		}
		spaces = append(spaces, text(w["workspace_id"]))
	}
	r, err := s.API.Call("company.create", map[string]any{"name": name})
	if err != nil {
		return "", err
	}
	c, _ := r["company"].(map[string]any)
	cid := text(c["company_id"])
	for _, id := range spaces {
		if _, err := s.API.Call("company.assign", map[string]any{"company_id": cid, "workspace_id": id}); err != nil {
			return "", fmt.Errorf("made company %s %q, but putting %s in it failed: %w", cid, name, id, err)
		}
	}
	out := fmt.Sprintf("made company %s %q", cid, name)
	if len(spaces) > 0 {
		out += " with " + strings.Join(spaces, ", ")
	}
	return out, nil
}

func (s *Server) setSpaceCompany(args map[string]any) (string, error) {
	w, err := s.space(text(args["space"]))
	if err != nil {
		return "", err
	}
	c, err := s.company(text(args["company"]))
	if err != nil {
		return "", err
	}
	id, cid := text(w["workspace_id"]), text(c["company_id"])
	method, done := "company.assign", "is in"
	if remove, _ := args["remove"].(bool); remove {
		method, done = "company.unassign", "is out of"
	}
	if _, err := s.API.Call(method, map[string]any{"company_id": cid, "workspace_id": id}); err != nil {
		return "", err
	}
	return fmt.Sprintf("space %s %s company %q (%s)", id, done, text(c["name"]), cid), nil
}

func (s *Server) openTab(args map[string]any) (string, error) {
	w, err := s.space(text(args["space"]))
	if err != nil {
		return "", err
	}
	id := text(w["workspace_id"])
	params := map[string]any{"workspace_id": id}
	if n := strings.TrimSpace(text(args["name"])); n != "" {
		params["name"] = n
	}
	dir := strings.TrimSpace(text(args["dir"]))
	if dir == "" {
		dir = text(w["dir"])
	}
	if dir != "" {
		params["dir"] = dir
	}
	r, err := s.API.Call("tab.create", params)
	if err != nil {
		return "", err
	}
	tab, _ := r["tab"].(map[string]any)
	pane, _ := r["root_pane"].(map[string]any)
	return fmt.Sprintf("opened tab %s in space %s; its shell is pane %s", text(tab["tab_id"]), id, text(pane["pane_id"])), nil
}

func (s *Server) closeSpace(args map[string]any) (string, error) {
	w, err := s.space(text(args["space"]))
	if err != nil {
		return "", err
	}
	id := text(w["workspace_id"])
	// Closing its own space would stop the agent asking, mid-answer, and
	// every agent working beside it: not something to do by a tool call.
	if id == s.mySpace() {
		return "", fmt.Errorf("space %s is your own: closing it would stop you; the person can close it", id)
	}
	if _, err := s.API.Call("workspace.close", map[string]any{"workspace_id": id}); err != nil {
		return "", err
	}
	return fmt.Sprintf("closed space %s %q and stopped what ran in it", id, text(w["name"])), nil
}
