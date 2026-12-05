package core

import (
	"testing"

	"github.com/auth-com-br/tend/internal/config"
)

// TestATabIsDockedPerSpaceAndUndockedWhenClosed: a browser or file tab is
// docked on an edge of the space it was docked in, the doc docked is sent
// in full and no longer as the doc shown in the main area, closing it
// undocks, and the side's share stays between a fifth and four fifths. If
// it regresses, the browser docked beside one space's terminals shows in
// every space, a file is drawn twice, or an empty side is left behind.
func TestATabIsDockedPerSpaceAndUndockedWhenClosed(t *testing.T) {
	s := &Session{workspace: 1, notes: newNotifier(config.Defaults()), folded: map[string]bool{}}
	s.docs.list = []Doc{{ID: 7, Kind: "file", Title: "a.go", Workspace: 1}, {ID: 8, Kind: "file", Title: "b.go", Workspace: 2}}
	s.docs.active = 7

	if err := s.Dock("browser", 3, "right"); err != nil {
		t.Fatal(err)
	}
	if sp := s.State().Split; sp == nil || sp.Kind != "browser" || sp.ID != 3 || sp.Edge != "right" || sp.Ratio != 0.5 {
		t.Fatalf("split %+v", sp)
	}
	s.workspace = 2
	if sp := s.State().Split; sp != nil {
		t.Errorf("another space shows %+v", sp)
	}
	s.workspace = 1
	if sp := s.State().Split; sp == nil || sp.ID != 3 {
		t.Errorf("back in the space: %+v", sp)
	}

	if err := s.Dock("doc", 8, "left"); err == nil {
		t.Error("a doc of another space was docked")
	}
	if err := s.Dock("doc", 7, "bottom"); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Split == nil || st.Split.Kind != "doc" || st.SideDoc == nil || st.SideDoc.ID != 7 {
		t.Fatalf("doc docked: split %+v side %+v", st.Split, st.SideDoc)
	}
	if st.Doc != nil {
		t.Errorf("the docked doc is also the main area's: %+v", st.Doc)
	}

	s.SetSplitRatio(0.1)
	if r := s.State().Split.Ratio; r != 0.2 {
		t.Errorf("ratio 0.1 kept as %v", r)
	}
	s.SetSplitRatio(0.95)
	if r := s.State().Split.Ratio; r != 0.8 {
		t.Errorf("ratio 0.95 kept as %v", r)
	}

	s.CloseDoc(7)
	if sp := s.State().Split; sp != nil {
		t.Errorf("closing the docked doc left %+v", sp)
	}

	if err := s.Dock("browser", 3, "middle"); err == nil {
		t.Error("an edge that is none was taken")
	}
	if err := s.Dock("terminal", 3, "left"); err == nil {
		t.Error("a kind that cannot dock was taken")
	}
	_ = s.Dock("browser", 3, "top")
	s.Undock()
	if sp := s.State().Split; sp != nil {
		t.Errorf("undocked, still %+v", sp)
	}
}
