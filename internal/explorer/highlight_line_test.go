package explorer

import (
	"strings"
	"testing"
)

// TestALineColouredAloneIsColouredAsInTheWholeFile: an editor colours one
// line at a time, carrying a number from line to line; that must give the
// tokens Highlight gives the whole file, block comments and raw strings
// across lines included. If it regresses, the editor colours code
// differently from the view, or a comment opened above leaves the lines
// below it plain.
func TestALineColouredAloneIsColouredAsInTheWholeFile(t *testing.T) {
	src := "package main\n/* a comment\nstill */ func x() {\n\ts := `raw\nstill raw`\n\treturn 42 // done\n}"
	lines := strings.Split(src, "\n")
	whole := Highlight("x.go", lines)
	state := -1
	for i, ln := range lines {
		var toks []Token
		toks, state = HighlightLine("x.go", ln, state)
		if len(toks) != len(whole[i]) {
			t.Fatalf("line %d: %v, the whole file's %v", i+1, toks, whole[i])
		}
		for j := range toks {
			if toks[j] != whole[i][j] {
				t.Errorf("line %d token %d: %v, want %v", i+1, j, toks[j], whole[i][j])
			}
		}
	}
	if toks, _ := HighlightLine("x.go", "still */ x", lineState(hlState{inBlock: true})); toks[0].Kind != TokenComment {
		t.Errorf("a line inside a block comment: %v", toks)
	}
}
