package ui

import "testing"

// TestAPathIsFoundWhereItWasClicked: a file path an agent printed, with the
// line it names, is found from any of its columns, without the punctuation
// and quotes around it; a URL is left to LinkAt, and plain words are not
// paths. If it regresses, ctrl+click on `src/main.go:12` in the window opens
// nothing, or opens the editor at the wrong line.
func TestAPathIsFoundWhereItWasClicked(t *testing.T) {
	for _, tc := range []struct {
		row        string
		col        int
		ok         bool
		path       string
		line, c    int
		start, end int
	}{
		{"see src/main.go:12 now", 6, true, "src/main.go", 12, 0, 4, 17},
		{"see src/main.go:12 now", 4, true, "src/main.go", 12, 0, 4, 17},
		{"see src/main.go:12 now", 17, true, "src/main.go", 12, 0, 4, 17},
		{"at /etc/hosts.", 5, true, "/etc/hosts", 0, 0, 3, 12},
		{"(./a.txt:3:9)", 3, true, "./a.txt", 3, 9, 1, 11},
		{"~/notes.md", 0, true, "~/notes.md", 0, 0, 0, 9},
		{"README.md", 2, true, "README.md", 0, 0, 0, 8},
		{"and/or", 1, true, "and/or", 0, 0, 0, 5},
		{`"a/b",`, 2, true, "a/b", 0, 0, 1, 3},
		{"../up/x.go:4:", 3, true, "../up/x.go", 4, 0, 0, 11},
		{"日本 lib/x.go", 6, true, "lib/x.go", 0, 0, 5, 12},
		// Claude Code's tool lines, tsc, markdown, GitHub anchors, Python.
		{"Update(src/main.go)", 9, true, "src/main.go", 0, 0, 7, 17},
		{"Read(/abs/x.go)", 1, false, "", 0, 0, 0, 0},
		{"a/b/c.ts(12,5): error", 2, true, "a/b/c.ts", 12, 5, 0, 13},
		{"[src/a.go](src/a.go)", 13, true, "src/a.go", 0, 0, 11, 18},
		{"[src/a.go](src/a.go)", 2, true, "src/a.go", 0, 0, 1, 8},
		{"**src/a.go** done", 4, true, "src/a.go", 0, 0, 2, 9},
		{"see src/a.go#L12 here", 6, true, "src/a.go", 12, 0, 4, 15},
		{`File "/x/y.py", line 33, in f`, 8, true, "/x/y.py", 33, 0, 6, 12},
		{"`cmd/tend/main.go`", 3, true, "cmd/tend/main.go", 0, 0, 1, 16},
		{"hello world", 2, false, "", 0, 0, 0, 0},
		{"http://x.org/a.go", 3, false, "", 0, 0, 0, 0},
		{"see src/main.go", 1, false, "", 0, 0, 0, 0},
		{"v1.2", 1, false, "", 0, 0, 0, 0},
		{"...", 1, false, "", 0, 0, 0, 0},
		{"", 0, false, "", 0, 0, 0, 0},
	} {
		got, ok := PathAt(tc.row, tc.col)
		if ok != tc.ok {
			t.Errorf("PathAt(%q, %d) found %v (%+v), want %v", tc.row, tc.col, ok, got, tc.ok)
			continue
		}
		if !ok {
			continue
		}
		want := PathSpan{Start: tc.start, End: tc.end, Path: tc.path, Line: tc.line, Col: tc.c}
		if got != want {
			t.Errorf("PathAt(%q, %d) = %+v, want %+v", tc.row, tc.col, got, want)
		}
	}
}
