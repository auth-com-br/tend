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

// TestATerminalTabIsDockedBesideAnother: a terminal tab dragged onto an
// edge is laid out in the side's area, beside the tab shown, both live;
// docking the tab shown swaps in another, going to the docked tab takes it
// back to the main area, and closing it undocks. If it regresses, the
// owner's two agents cannot be put side by side, or a closed tab leaves an
// empty side behind.
func TestATerminalTabIsDockedBesideAnother(t *testing.T) {
	s := openTest(t)
	if err := s.SetArea(80, 24); err != nil {
		t.Fatal(err)
	}
	if err := s.Dock("tab", int(s.State().Tabs[0].ID), "right"); err == nil {
		t.Error("the space's only tab was docked beside itself")
	}
	if err := s.NewTab(); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	first, second := st.Tabs[0].ID, st.Tabs[1].ID
	if err := s.SetSideArea(60, 24); err != nil {
		t.Fatal(err)
	}
	if err := s.Dock("tab", int(first), "right"); err != nil {
		t.Fatal(err)
	}
	sides := func(st State) (main, side []PaneBox) {
		for _, p := range st.Panes {
			if p.Side {
				side = append(side, p)
			} else {
				main = append(main, p)
			}
		}
		return main, side
	}
	st = s.State()
	main, side := sides(st)
	if st.Split == nil || st.Split.Kind != "tab" || uint64(st.Split.ID) != first {
		t.Fatalf("split %+v", st.Split)
	}
	if len(main) != 1 || len(side) != 1 || main[0].Pane == side[0].Pane {
		t.Fatalf("main %+v side %+v, want a pane of each tab", main, side)
	}
	if side[0].Cols != 60 || st.SideCols != 60 || st.SideRows != 24 {
		t.Errorf("the side pane is %d columns in a %dx%d side, want 60 in 60x24", side[0].Cols, st.SideCols, st.SideRows)
	}

	// The tab shown, docked: another tab takes the main area.
	if err := s.Dock("tab", int(second), "left"); err != nil {
		t.Fatal(err)
	}
	st = s.State()
	if st.Split == nil {
		t.Fatalf("docking the tab shown left no split; tabs %+v", st.Tabs)
	}
	if uint64(st.Split.ID) != second || !st.Tabs[0].Active {
		t.Fatalf("docking the tab shown: split %+v tabs %+v", st.Split, st.Tabs)
	}
	if main, side := sides(st); len(main) != 1 || len(side) != 1 {
		t.Fatalf("main %+v side %+v", main, side)
	}

	// Going to the docked tab takes it back to the main area.
	if err := s.ShowTab(second); err != nil {
		t.Fatal(err)
	}
	st = s.State()
	if _, side := sides(st); st.Split != nil || len(side) != 0 || !st.Tabs[1].Active {
		t.Fatalf("shown, still docked: split %+v side %+v tabs %+v", st.Split, side, st.Tabs)
	}

	// Closing the docked tab undocks.
	if err := s.Dock("tab", int(first), "bottom"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseTab(first); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the closed tab to be undocked", func() bool {
		st := s.State()
		_, side := sides(st)
		return st.Split == nil && len(side) == 0
	})
}
