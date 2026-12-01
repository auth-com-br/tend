package core

import (
	"reflect"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/privacy"
	"github.com/auth-com-br/tend/internal/proto"
)

// TestTheWindowsStateHasNoNameOfTheSessionWhileHidden: with names hidden,
// the state sent to QML — sidebar rows, cards, tabs, pane titles, a menu, a
// rename prompt's field, a toast — says no name of the session, and the
// prompt's field opens empty. If it regresses, the window shows a client's
// name on a recording, or a bare enter in a rename saves "espaço 1".
func TestTheWindowsStateHasNoNameOfTheSessionWhileHidden(t *testing.T) {
	s := &Session{notes: newNotifier(config.Defaults()), folded: map[string]bool{}}
	s.mu.Lock()
	s.snap = proto.SessionSnapshot{
		Workspaces: []proto.WorkspaceInfo{{ID: 1, Name: "acme-api", Group: "Acme", Dir: "/srv/acme-api", Branch: "feat/acme-api",
			Tabs: []proto.TabInfo{{ID: 1, Name: "deploy-acme", Panes: []uint64{1}}}}},
		Groups:    []proto.GroupInfo{{Name: "Acme"}},
		Companies: []proto.CompanyInfo{{ID: 5, Name: "Banco Fulano", Workspaces: []uint64{1}}},
		Panes:     []proto.PaneInfo{{ID: 1, Agent: "claude", Title: "Fix Acme login", Running: true}},
	}
	s.workspace, s.tab, s.focus, s.privacy = 1, 1, 1, true
	s.prompt = &Prompt{Kind: promptRenameSpace, Title: "rename space", Text: "acme-api", Workspace: 1}
	s.notes.shown = []Toast{{Title: "claude needs attention · acme-api", Body: "Banco Fulano"}}
	s.mu.Unlock()

	st := s.State()
	var found []string
	walkStrings(reflect.ValueOf(st), "state", func(path, v string) {
		for _, secret := range []string{"acme", "Acme", "Banco Fulano", "deploy-acme", "Fix Acme"} {
			if strings.Contains(v, secret) {
				found = append(found, path+" = "+v)
			}
		}
	}, map[string]bool{"Group": true, "Theme": true})
	for _, f := range found {
		t.Errorf("leak: %s", f)
	}
	if !st.Privacy || st.Prompt == nil || st.Prompt.Text != "" {
		t.Errorf("privacy %v, prompt %+v", st.Privacy, st.Prompt)
	}
	if s.prompt.Text != "acme-api" {
		t.Error("hiding changed the session's own prompt")
	}
}

// TestAWhatsAppContactIsTakenOutOfATasksTitleAndNotes: a task made from a
// message says "WhatsApp: Maria" and "From Maria on WhatsApp:", and the rows
// drawn say neither name while hidden; a note that only starts with "From"
// is left. If it regresses, the agenda on a recording names the customer.
func TestAWhatsAppContactIsTakenOutOfATasksTitleAndNotes(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"WhatsApp: Maria Souza", "WhatsApp: •••••"},
		{"From Maria Souza on WhatsApp:\nquero o boleto", "From ••••• on WhatsApp:\nquero o boleto"},
		{"From now on, deploy on fridays", "From now on, deploy on fridays"},
		{"quero o boleto", "quero o boleto"},
	} {
		if got := hideContact(c.in); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

// TestAGroupsLastMessageLosesItsSenderWhileHidden: "Maria: chego às 3" is
// listed as "chego às 3"; a one-to-one chat's is left alone. If it
// regresses, the chat list names every group member who wrote last.
func TestAGroupsLastMessageLosesItsSenderWhileHidden(t *testing.T) {
	st := &WhatsAppState{Chats: []WAChatRow{
		{Group: true, LastText: "Maria: chego às 3", Preview: "Maria: chego às 3"},
		{LastText: "obs: ok", Preview: "obs: ok"},
	}}
	hideSenders(st)
	if st.Chats[0].LastText != "chego às 3" || st.Chats[0].Preview != "chego às 3" || st.Chats[1].LastText != "obs: ok" {
		t.Errorf("%+v", st.Chats)
	}
}

var _ = privacy.For

func walkStrings(v reflect.Value, path string, visit func(path, v string), skip map[string]bool) {
	switch v.Kind() {
	case reflect.String:
		visit(path, v.String())
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			walkStrings(v.Elem(), path, visit, skip)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if f.IsExported() && !skip[f.Name] {
				walkStrings(v.Field(i), path+"."+f.Name, visit, skip)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			walkStrings(v.Index(i), path, visit, skip)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			walkStrings(v.MapIndex(k), path, visit, skip)
		}
	}
}
