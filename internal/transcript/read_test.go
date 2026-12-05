package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func userLine(i int) string {
	return fmt.Sprintf(`{"type":"user","uuid":"u%d","message":{"content":"message %d %s"}}`+"\n", i, i, strings.Repeat("p", 200))
}

func writeLines(t *testing.T, path string, from, to int) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for i := from; i < to; i++ {
		if _, err := f.WriteString(userLine(i)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTheTailIsReadWithoutTheWholeFile: opening a long conversation reads
// its newest messages from the end, says there are older ones, and leaves
// the cursor at the end. If it regresses, opening the chat on a conversation
// of a day's work reads megabytes, or shows its start instead of now.
func TestTheTailIsReadWithoutTheWholeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	writeLines(t, path, 0, 5000)
	info, _ := os.Stat(path)
	if info.Size() < 1<<20 {
		t.Fatalf("the file is only %d bytes", info.Size())
	}
	p, err := Read(path, 0, 150, DecodeClaude)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Messages) != 150 || p.Messages[0].ID != "u4850" || p.Messages[149].ID != "u4999" {
		t.Fatalf("got %d messages, %s…%s", len(p.Messages), p.Messages[0].ID, p.Messages[len(p.Messages)-1].ID)
	}
	if !p.More || p.Cursor != info.Size() {
		t.Errorf("more %v, cursor %d of %d", p.More, p.Cursor, info.Size())
	}
	small := filepath.Join(t.TempDir(), "s.jsonl")
	writeLines(t, small, 0, 3)
	if p, _ := Read(small, 0, 150, DecodeClaude); len(p.Messages) != 3 || p.More {
		t.Errorf("a short conversation: %d messages, more %v", len(p.Messages), p.More)
	}
}

// TestOnlyWholeNewLinesAreRead: with a cursor, only the lines appended
// since are read, and a line still being written waits for its end. If it
// regresses, the chat repeats messages, or decodes half a line Claude is in
// the middle of writing and loses the message.
func TestOnlyWholeNewLinesAreRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	writeLines(t, path, 0, 2)
	p, _ := Read(path, 0, 150, DecodeClaude)
	cursor := p.Cursor
	line := userLine(2)
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(userLine(1)[:0] + line + userLine(3)[:40])
	p, err := Read(path, cursor, 150, DecodeClaude)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Messages) != 1 || p.Messages[0].ID != "u2" || p.Cursor != cursor+int64(len(line)) || p.Reset {
		t.Fatalf("appended: %+v", p)
	}
	_, _ = f.WriteString(userLine(3)[40:])
	_ = f.Close()
	p, _ = Read(path, p.Cursor, 150, DecodeClaude)
	if len(p.Messages) != 1 || p.Messages[0].ID != "u3" {
		t.Errorf("the line finished afterwards: %+v", p.Messages)
	}
	if again, _ := Read(path, p.Cursor, 150, DecodeClaude); len(again.Messages) != 0 {
		t.Errorf("read again with nothing new: %+v", again.Messages)
	}
}

// TestAShorterFileStartsOver: a cursor past the end means the file is not
// the one read before (rewritten, or another conversation), and the tail is
// read again, saying so. If it regresses, /clear in the agent leaves the chat
// stuck on the old conversation or showing nothing.
func TestAShorterFileStartsOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	writeLines(t, path, 0, 4)
	p, err := Read(path, 1<<20, 150, DecodeClaude)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Reset || len(p.Messages) != 4 {
		t.Errorf("reset %v with %d messages", p.Reset, len(p.Messages))
	}
}

// TestALineWithoutAnIDIsNamedByWhereItStarts: the fallback id of a line is
// where it starts in the file, so the same line read twice — from the tail,
// then again after a reset — has the same id. If it regresses, the window
// shows such a message twice.
func TestALineWithoutAnIDIsNamedByWhereItStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	first := `{"type":"user","message":{"content":"a"}}` + "\n"
	_ = os.WriteFile(path, []byte(first+`{"type":"user","message":{"content":"b"}}`+"\n"), 0o644)
	p, _ := Read(path, 0, 150, DecodeClaude)
	if len(p.Messages) != 2 || p.Messages[0].ID != "l0" || p.Messages[1].ID != fmt.Sprintf("l%d", len(first)) {
		t.Errorf("ids %+v", p.Messages)
	}
}
