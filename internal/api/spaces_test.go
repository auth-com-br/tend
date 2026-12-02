package api

import (
	"testing"
)

// TestAScriptArrangesSpacesInGroupsAndCompanies: a space is put in a group
// and a company over the socket, and the lists say so. If it regresses, an
// agent asked to make a space for a client, in its group and its company,
// can start agents but not arrange the session it starts them in (the
// owner's, 2026-12-02).
func TestAScriptArrangesSpacesInGroupsAndCompanies(t *testing.T) {
	h := start(t)
	made := result(t, call(t, h, MethodWorkspaceCreate, map[string]any{"name": "acme-api"}))
	ws, _ := made["workspace"].(map[string]any)
	id, _ := ws["workspace_id"].(string)

	grouped := result(t, call(t, h, MethodWorkspaceGroup, map[string]any{"workspace_id": id, "group": "Clientes"}))
	if g, _ := grouped["workspace"].(map[string]any); g["group"] != "Clientes" {
		t.Errorf("workspace.group = %v, want the space in Clientes", grouped)
	}
	groups := result(t, call(t, h, MethodGroupList, nil))["groups"].([]any)
	if len(groups) != 1 || groups[0].(map[string]any)["name"] != "Clientes" {
		t.Fatalf("group.list = %v", groups)
	}

	company := result(t, call(t, h, MethodCompanyCreate, map[string]any{"name": "Acme", "workspace_id": id}))["company"].(map[string]any)
	cid, _ := company["company_id"].(string)
	if cid == "" || company["name"] != "Acme" {
		t.Fatalf("company.create = %v", company)
	}
	if spaces, _ := company["workspaces"].([]any); len(spaces) != 1 || spaces[0] != id {
		t.Errorf("the company was made with %v, want %s in it", spaces, id)
	}
	listed := result(t, call(t, h, MethodWorkspaceGet, map[string]any{"workspace_id": id}))["workspace"].(map[string]any)
	if cs, _ := listed["companies"].([]any); len(cs) != 1 || cs[0] != cid {
		t.Errorf("workspace.get companies = %v, want [%s]", listed["companies"], cid)
	}

	result(t, call(t, h, MethodCompanyUnassign, map[string]any{"company_id": cid, "workspace_id": id}))
	result(t, call(t, h, MethodGroupRename, map[string]any{"group": "Clientes", "name": "Clientes 2026"}))
	listed = result(t, call(t, h, MethodWorkspaceGet, map[string]any{"workspace_id": id}))["workspace"].(map[string]any)
	if listed["group"] != "Clientes 2026" || listed["companies"] != nil {
		t.Errorf("after unassign and rename: %v", listed)
	}

	if code := errorCode(call(t, h, MethodCompanyAssign, map[string]any{"company_id": "c_99", "workspace_id": id})); code != "company_not_found" {
		t.Errorf("a company that is not there: code %q", code)
	}
	if code := errorCode(call(t, h, MethodGroupRename, map[string]any{"group": "nope", "name": "x"})); code != "group_not_found" {
		t.Errorf("a group that is not there: code %q", code)
	}
	if code := errorCode(call(t, h, MethodWorkspaceGroup, map[string]any{"workspace_id": "w_99", "group": "x"})); code != "workspace_not_found" {
		t.Errorf("a space that is not there: code %q", code)
	}
}
