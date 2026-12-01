package privacy

import (
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

func snapshot() *proto.SessionSnapshot {
	return &proto.SessionSnapshot{
		Workspaces: []proto.WorkspaceInfo{
			{ID: 7, Name: "acme-api", Group: "Acme", Tabs: []proto.TabInfo{{ID: 1, Name: "deploy"}, {ID: 2}}},
			{ID: 3, Name: "acme", Group: "Acme", Tabs: []proto.TabInfo{{ID: 4, Name: "logs"}}},
			{ID: 9, Name: "go"},
		},
		Groups:    []proto.GroupInfo{{Name: "Acme"}},
		Companies: []proto.CompanyInfo{{ID: 5, Name: "Banco Fulano"}},
		Panes: []proto.PaneInfo{
			{ID: 30, Agent: "claude", Title: "Fix Acme login", Named: false},
			{ID: 12, Agent: "", Title: "htop"},
			{ID: 20, Agent: "codex", Title: "revisor-banco", Named: true, Display: "Revisor"},
		},
	}
}

// TestASpaceKeepsItsNumberWhenTheSidebarIsReordered: a space is numbered by
// its identifier, not by where it sits. If it regresses, moving a space up on
// camera renumbers every space and the viewer loses track of which is which.
func TestASpaceKeepsItsNumberWhenTheSidebarIsReordered(t *testing.T) {
	s := snapshot()
	n := For(s)
	before := n.Space(s.Workspaces[0])
	s.Workspaces[0], s.Workspaces[1] = s.Workspaces[1], s.Workspaces[0]
	after := For(s).Space(proto.WorkspaceInfo{ID: 7})
	if before != "espaço 2" || after != before {
		t.Fatalf("space 7 was %q and then %q; want espaço 2 both times", before, after)
	}
}

// TestEveryKindOfNameHasItsOwnAlias: spaces, tabs, groups, companies and
// agents each read as what they are. If it regresses, a name the owner chose
// to hide reaches the recording.
func TestEveryKindOfNameHasItsOwnAlias(t *testing.T) {
	s := snapshot()
	n := For(s)
	for _, c := range []struct{ got, want string }{
		{n.Space(s.Workspaces[1]), "espaço 1"},
		{n.Tab(s.Workspaces[0].Tabs[0]), "aba 1"},
		{n.Tab(s.Workspaces[0].Tabs[1]), ""}, // unnamed: the bar shows its number
		{n.Group("Acme"), "grupo 1"},
		{n.Company(s.Companies[0]), "empresa 1"},
		{n.Pane(s.Panes[2]), "agente 1"}, // pane 20 is the first agent by id
		{n.Pane(s.Panes[0]), "agente 2"},
		{n.Pane(s.Panes[1]), "terminal"},
		{n.Display(s.Panes[2]), "agente 1"},
		{n.Display(s.Panes[0]), ""},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// TestNamesInsideFreeTextAreReplacedLongestFirst: a sentence built with a
// name in it — a status message, a notification — comes out with the alias,
// and a name that contains another is replaced whole. If it regresses,
// "acme-api" shows as "espaço 1-api" and the client's name is half on screen.
func TestNamesInsideFreeTextAreReplacedLongestFirst(t *testing.T) {
	n := For(snapshot())
	got := n.Text("moved Acme to Banco Fulano; acme-api and acme are waiting; Fix Acme login")
	for _, leak := range []string{"Acme", "acme", "Banco", "Fix"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q still says %q", got, leak)
		}
	}
	if !strings.Contains(got, "espaço 2 and espaço 1") {
		t.Errorf("got %q", got)
	}
}

// TestAShortNameIsNotReplacedInsideOtherWords: a space called "go" is hidden
// where it is a name of its own, but "go" inside a message stays. If it
// regresses, every message with a common short word in it turns to noise.
func TestAShortNameIsNotReplacedInsideOtherWords(t *testing.T) {
	s := snapshot()
	n := For(s)
	if got := n.Space(s.Workspaces[2]); got != "espaço 3" {
		t.Errorf("the space itself: %q", got)
	}
	if got := n.Text("let it go"); got != "let it go" {
		t.Errorf("free text: %q", got)
	}
}

// TestOffIsTheRealNames: a nil *Names hands back every real name, so callers
// do not branch on the mode. If it regresses, turning privacy off leaves
// aliases on screen.
func TestOffIsTheRealNames(t *testing.T) {
	var n *Names
	s := snapshot()
	if n.On() || n.Space(s.Workspaces[0]) != "acme-api" || n.Group("Acme") != "Acme" ||
		n.Pane(s.Panes[0]) != "Fix Acme login" || n.Text("Acme") != "Acme" || n.Company(s.Companies[0]) != "Banco Fulano" {
		t.Fatal("a nil Names changed a name")
	}
}
