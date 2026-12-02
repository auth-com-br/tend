package api

import (
	"errors"
	"slices"
	"strconv"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/session"
)

// Groups and companies over the socket, tend's own: herdr has neither (its
// only grouping is a repository's worktrees). The window and the terminal
// reach them through the client protocol (proto.MethodCompanyCreate and the
// rest); these are the same operations — the server's Company, Group and
// GroupWorkspace — for a script and for tend's MCP server, so an agent asked
// to "make a space for this client, in its group" can (the owner asked,
// 2026-12-02: an agent could start agents but not arrange the session).
//
// Spaces are named by id here as everywhere on the socket (w_3); companies
// are c_3. Groups have no id: a group is its name, as it is in the session.

// Methods for groups and companies.
const (
	MethodWorkspaceGroup  = "workspace.group"
	MethodGroupList       = "group.list"
	MethodGroupRename     = "group.rename"
	MethodGroupSetDir     = "group.set_dir"
	MethodCompanyList     = "company.list"
	MethodCompanyCreate   = "company.create"
	MethodCompanyRename   = "company.rename"
	MethodCompanyDelete   = "company.delete"
	MethodCompanyAssign   = "company.assign"
	MethodCompanyUnassign = "company.unassign"
)

// CompanyID names a company as panes and spaces are named: "c_3".
func CompanyID(id session.CompanyID) string { return "c_" + strconv.FormatUint(uint64(id), 10) }

// CompanyInfo describes a company and the spaces in it.
type CompanyInfo struct {
	CompanyID  string   `json:"company_id"`
	Name       string   `json:"name"`
	Workspaces []string `json:"workspaces"`
}

// GroupInfo describes a group: its folder, and the spaces in it. An empty
// group is listed too — it lasts until it is deleted (session.Group).
type GroupInfo struct {
	Name       string   `json:"name"`
	Dir        string   `json:"dir,omitempty"`
	Workspaces []string `json:"workspaces"`
}

// callSpaces answers the group and company methods, and reports whether the
// method was one of them.
func (a *API) callSpaces(req Request) (any, bool, error) {
	switch req.Method {
	case MethodWorkspaceGroup:
		var p WorkspaceGroupParams
		if err := decode(req.Params, &p); err != nil {
			return nil, true, err
		}
		ws, err := a.workspaceID(p.WorkspaceID)
		if err != nil {
			return nil, true, err
		}
		if err := a.srv.GroupWorkspace(ws, p.Group); err != nil {
			return nil, true, workspaceErr(p.WorkspaceID, err)
		}
		r, err := a.workspaceResult(ws)
		return r, true, err

	case MethodGroupList:
		return map[string]any{"type": "group_list", "groups": a.groups()}, true, nil

	case MethodGroupRename, MethodGroupSetDir:
		var p GroupParams
		if err := decode(req.Params, &p); err != nil {
			return nil, true, err
		}
		method, params := proto.MethodGroupRename, proto.GroupParams{Group: p.Group, Name: p.Name}
		if req.Method == MethodGroupSetDir {
			method, params = proto.MethodGroupSetDir, proto.GroupParams{Group: p.Group, Dir: p.Dir}
		}
		if err := a.srv.Group(method, params); err != nil {
			return nil, true, groupErr(p.Group, err)
		}
		return ok2(), true, nil

	case MethodCompanyList:
		return map[string]any{"type": "company_list", "companies": a.companies()}, true, nil

	case MethodCompanyCreate:
		var p CompanyCreateParams
		if err := decode(req.Params, &p); err != nil {
			return nil, true, err
		}
		params := proto.CompanyParams{Name: p.Name}
		if p.WorkspaceID != "" {
			ws, err := a.workspaceID(p.WorkspaceID)
			if err != nil {
				return nil, true, err
			}
			params.Workspace = uint64(ws)
		}
		r, err := a.srv.Company(proto.MethodCompanyCreate, params)
		if err != nil {
			return nil, true, companyErr("", err)
		}
		made, _ := r.(proto.CompanyCreateResult)
		res, err := a.companyResult(session.CompanyID(made.Company))
		return res, true, err

	case MethodCompanyRename, MethodCompanyDelete:
		var p CompanyParams
		if err := decode(req.Params, &p); err != nil {
			return nil, true, err
		}
		id, ok := parseID("c_", p.CompanyID)
		if !ok {
			return nil, true, fail("company_not_found", "company %s not found", p.CompanyID)
		}
		method := proto.MethodCompanyRename
		if req.Method == MethodCompanyDelete {
			method = proto.MethodCompanyDelete
		}
		if _, err := a.srv.Company(method, proto.CompanyParams{Company: id, Name: p.Name}); err != nil {
			return nil, true, companyErr(p.CompanyID, err)
		}
		if req.Method == MethodCompanyDelete {
			return ok2(), true, nil
		}
		res, err := a.companyResult(session.CompanyID(id))
		return res, true, err

	case MethodCompanyAssign, MethodCompanyUnassign:
		var p CompanyAssignParams
		if err := decode(req.Params, &p); err != nil {
			return nil, true, err
		}
		id, ok := parseID("c_", p.CompanyID)
		if !ok {
			return nil, true, fail("company_not_found", "company %s not found", p.CompanyID)
		}
		ws, err := a.workspaceID(p.WorkspaceID)
		if err != nil {
			return nil, true, err
		}
		method := proto.MethodCompanyAssign
		if req.Method == MethodCompanyUnassign {
			method = proto.MethodCompanyUnassign
		}
		if _, err := a.srv.Company(method, proto.CompanyParams{Company: id, Workspace: uint64(ws)}); err != nil {
			if errors.Is(err, session.ErrNoSuchWorkspace) {
				return nil, true, workspaceErr(p.WorkspaceID, err)
			}
			return nil, true, companyErr(p.CompanyID, err)
		}
		res, err := a.companyResult(session.CompanyID(id))
		return res, true, err
	}
	return nil, false, nil
}

// workspaceID is a space's id as the socket names it, checked.
func (a *API) workspaceID(name string) (session.WorkspaceID, error) {
	id, ok := parseID("w_", name)
	if !ok {
		return 0, fail("workspace_not_found", "workspace %s not found", name)
	}
	return session.WorkspaceID(id), nil
}

func (a *API) groups() []GroupInfo {
	out := []GroupInfo{}
	a.srv.Session(func(sess *session.Session) {
		for _, g := range sess.Groups() {
			info := GroupInfo{Name: g.Name, Dir: g.Dir, Workspaces: []string{}}
			for _, w := range sess.Workspaces() {
				if w.Group == g.Name {
					info.Workspaces = append(info.Workspaces, WorkspaceID(w.ID))
				}
			}
			out = append(out, info)
		}
	})
	return out
}

func (a *API) companies() []CompanyInfo {
	out := []CompanyInfo{}
	a.srv.Session(func(sess *session.Session) {
		for _, c := range sess.Companies() {
			out = append(out, companyInfo(c))
		}
	})
	return out
}

func companyInfo(c *session.Company) CompanyInfo {
	info := CompanyInfo{CompanyID: CompanyID(c.ID), Name: c.Name, Workspaces: []string{}}
	for _, w := range c.Workspaces {
		info.Workspaces = append(info.Workspaces, WorkspaceID(w))
	}
	return info
}

func (a *API) companyResult(id session.CompanyID) (any, error) {
	var (
		info  CompanyInfo
		found bool
	)
	a.srv.Session(func(sess *session.Session) {
		if c, ok := sess.Company(id); ok {
			info, found = companyInfo(c), true
		}
	})
	if !found {
		return nil, fail("company_not_found", "company %s not found", CompanyID(id))
	}
	return map[string]any{"type": "company_info", "company": info}, nil
}

// companiesOf is the names of the companies a space is in, for
// workspace.list: an agent arranging spaces needs to see where each is.
func companiesOf(sess *session.Session, ws session.WorkspaceID) []string {
	var out []string
	for _, c := range sess.Companies() {
		if slices.Contains(c.Workspaces, ws) {
			out = append(out, CompanyID(c.ID))
		}
	}
	return out
}

func companyErr(name string, err error) error {
	switch {
	case errors.Is(err, session.ErrNoSuchCompany):
		return fail("company_not_found", "company %s not found", name)
	case errors.Is(err, session.ErrEmptyName):
		return fail("invalid_params", "a company needs a name")
	}
	return err
}

func groupErr(name string, err error) error {
	switch {
	case errors.Is(err, session.ErrNoSuchGroup):
		return fail("group_not_found", "group %q not found", name)
	case errors.Is(err, session.ErrEmptyName):
		return fail("invalid_params", "a group needs a name")
	}
	return fail("group_change_failed", "%v", err)
}
