package acp

import (
	"strings"

	"github.com/auth-com-br/tend/internal/proto"
)

// The bounds of what a chat carries of an edit, as phase 1's transcript
// (internal/transcript): an edit is shown, not reviewed.
const (
	maxHunks     = 40
	maxHunkLines = 400
	// maxDiffCells bounds the table the middle of a diff is aligned with:
	// past it, the middle is shown as removed then added, which is still
	// true, only less fine.
	maxDiffCells = 4_000_000
	diffContext  = 3
)

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
	a, b int // 0-based line in old and new, the next line for an op that has none
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	l := strings.Split(s, "\n")
	if l[len(l)-1] == "" {
		l = l[:len(l)-1]
	}
	return l
}

// Diff is what an ACP agent's edit changed, from the file's text before
// and after (an ACP diff carries both, not hunks): unified hunks with three
// lines of context. Old empty is a new file, all additions.
func Diff(file, old, new string) *proto.ChatPatch {
	a, b := splitLines(old), splitLines(new)
	ops := align(a, b)
	p := &proto.ChatPatch{File: file, Hunks: []proto.ChatHunk{}}
	i := 0
	for i < len(ops) && len(p.Hunks) < maxHunks {
		if ops[i].kind == ' ' {
			i++
			continue
		}
		// A hunk starts diffContext lines before its first change and ends
		// when diffContext*2 unchanged lines in a row part it from the next.
		start := i - diffContext
		if start < 0 {
			start = 0
		}
		end, same := i, 0
		for end < len(ops) {
			if ops[end].kind == ' ' {
				same++
				if same > diffContext*2 {
					break
				}
			} else {
				same = 0
			}
			end++
		}
		// Trailing context is diffContext lines, whatever followed.
		for end > i && ops[end-1].kind == ' ' && same > diffContext {
			end--
			same--
		}
		h := proto.ChatHunk{OldStart: ops[start].a + 1, NewStart: ops[start].b + 1}
		for _, op := range ops[start:end] {
			switch op.kind {
			case ' ':
				h.OldLines++
				h.NewLines++
			case '-':
				h.OldLines++
			case '+':
				h.NewLines++
			}
			if len(h.Lines) < maxHunkLines {
				h.Lines = append(h.Lines, string(op.kind)+op.text)
			}
		}
		if h.OldLines == 0 {
			h.OldStart--
		}
		if h.NewLines == 0 {
			h.NewStart--
		}
		p.Hunks = append(p.Hunks, h)
		i = end
	}
	return p
}

// align lines a and b up: the common start and end as they are, the middle
// by a longest common subsequence when it is small enough to tabulate.
func align(a, b []string) []diffOp {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var ops []diffOp
	for i := 0; i < pre; i++ {
		ops = append(ops, diffOp{' ', a[i], i, i})
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(ma)*len(mb) <= maxDiffCells {
		ops = append(ops, lcs(ma, mb, pre)...)
	} else {
		for i, l := range ma {
			ops = append(ops, diffOp{'-', l, pre + i, pre})
		}
		for j, l := range mb {
			ops = append(ops, diffOp{'+', l, pre + len(ma), pre + j})
		}
	}
	for k := 0; k < suf; k++ {
		ia, ib := len(a)-suf+k, len(b)-suf+k
		ops = append(ops, diffOp{' ', a[ia], ia, ib})
	}
	return ops
}

func lcs(a, b []string, off int) []diffOp {
	n, m := len(a), len(b)
	// t[i][j] is the length of the common subsequence of a[i:] and b[j:].
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else if t[i+1][j] >= t[i][j+1] {
				t[i][j] = t[i+1][j]
			} else {
				t[i][j] = t[i][j+1]
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i], off + i, off + j})
			i++
			j++
		case j < m && (i == n || t[i][j+1] > t[i+1][j]):
			ops = append(ops, diffOp{'+', b[j], off + i, off + j})
			j++
		default:
			ops = append(ops, diffOp{'-', a[i], off + i, off + j})
			i++
		}
	}
	return ops
}
