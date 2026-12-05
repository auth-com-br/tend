package ui

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"
)

// File paths in a pane are tend's own; herdr finds web URLs alone. What an
// agent prints names files all the time — `src/main.go:12`, a full path in
// a diff's header — and tend-desktop offers to open one in its editor or
// show it in its folder. PathAt only reads the text: whether the file is
// there is for the caller to ask, and a word that merely looks like a path
// ("and/or") is told apart that way, not here.

// PathSpan is a file path on a row: its columns, from Start up to and
// including End (the :line:col after it included), the path as written,
// and the line and column it names, 0 when it names none.
type PathSpan struct {
	Start, End int
	Path       string
	Line, Col  int
}

// position is a path's :line or :line:col, or a GitHub anchor's #L12.
var position = regexp.MustCompile(`(?::(\d+)(?::(\d+))?|#L(\d+)(?:-L?\d+)?)$`)

// after is a position written just after a path: tsc's (12,5), or a Python
// traceback's `", line 12`, whose quote ends the path.
var after = regexp.MustCompile(`^(?:\((\d+),(\d+)\)|",? line (\d+))`)

// extension is a file's: a dot and a name that starts with a letter, so a
// version ("v1.2") is not taken for one.
var extension = regexp.MustCompile(`[^./]\.[A-Za-z][A-Za-z0-9]{0,7}$`)

// pathBreak is what a path is cut at around the click, besides spaces: the
// brackets, quotes and emphasis that agents wrap one in — Claude Code's
// Update(src/main.go), markdown's [a](b) and **a**, a backticked name.
const pathBreak = " \t()[]{}<>\"'`*,;|"

// PathAt is the file path covering column col of a row of text, if one does.
func PathAt(row string, col int) (PathSpan, bool) {
	var cells []linkCell
	next := 0
	for _, r := range row {
		w := runewidth.RuneWidth(r)
		if w == 0 {
			continue
		}
		cells = append(cells, linkCell{r: r, start: next, end: next + w - 1})
		next += w
	}
	clicked := -1
	for i, c := range cells {
		if col >= c.start && col <= c.end {
			clicked = i
		}
	}
	if clicked < 0 || strings.ContainsRune(pathBreak, cells[clicked].r) {
		return PathSpan{}, false
	}
	start, end := clicked, clicked
	for start > 0 && !strings.ContainsRune(pathBreak, cells[start-1].r) {
		start--
	}
	for end+1 < len(cells) && !strings.ContainsRune(pathBreak, cells[end+1].r) {
		end++
	}
	for end >= start && strings.ContainsRune(".:!?", cells[end].r) {
		end--
	}
	if start > end || clicked > end {
		return PathSpan{}, false
	}
	text := func(from, to int) string {
		var b strings.Builder
		for _, c := range cells[from : to+1] {
			b.WriteRune(c.r)
		}
		return b.String()
	}
	token := text(start, end)
	if strings.Contains(token, "://") {
		return PathSpan{}, false // a URL: LinkAt's
	}
	span := PathSpan{Start: cells[start].start, End: cells[end].end, Path: token}
	if m := position.FindStringSubmatchIndex(token); m != nil {
		span.Path = token[:m[0]]
		switch {
		case m[2] >= 0:
			span.Line, _ = strconv.Atoi(token[m[2]:m[3]])
			if m[4] >= 0 {
				span.Col, _ = strconv.Atoi(token[m[4]:m[5]])
			}
		case m[6] >= 0:
			span.Line, _ = strconv.Atoi(token[m[6]:m[7]])
		}
	} else if end+1 < len(cells) {
		rest := text(end+1, len(cells)-1)
		if m := after.FindStringSubmatchIndex(rest); m != nil {
			if m[2] >= 0 {
				span.Line, _ = strconv.Atoi(rest[m[2]:m[3]])
				span.Col, _ = strconv.Atoi(rest[m[4]:m[5]])
				// The (12,5) is part of what is underlined and clicked.
				span.End = cells[end+len([]rune(rest[:m[1]]))].end
			} else {
				span.Line, _ = strconv.Atoi(rest[m[6]:m[7]])
			}
		}
	}
	if !looksLikePath(span.Path) {
		return PathSpan{}, false
	}
	return span, true
}

// looksLikePath is whether a token is written the way a file is named: from
// the root, home or here, with a folder in it, or with an extension.
func looksLikePath(p string) bool {
	switch {
	case p == "" || strings.Trim(p, "./") == "":
		return false
	case strings.HasPrefix(p, "/"), strings.HasPrefix(p, "~/"),
		strings.HasPrefix(p, "./"), strings.HasPrefix(p, "../"):
		return true
	case strings.Contains(p, "/"):
		return true
	}
	return extension.MatchString(p)
}
