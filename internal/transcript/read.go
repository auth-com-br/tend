package transcript

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/auth-com-br/tend/internal/proto"
)

// Decoder reads one line of a conversation; fallbackID names a message
// whose line carries no id.
type Decoder func(line []byte, fallbackID string) (proto.ChatMessage, bool)

// Page is what one Read found.
type Page struct {
	Messages []proto.ChatMessage
	// Cursor is the offset just past the last whole line read: the next
	// Read starts there.
	Cursor int64
	// Reset is a cursor that was past the end: the file is not the one read
	// before, and Messages are its tail, to replace what was shown.
	Reset bool
	// More is older messages before the first of Messages.
	More bool
}

// chunk is how much of the file is read at a time from its end.
const chunk = 256 << 10

// maxAppended is how far behind a cursor may be before it is not worth
// catching up: past it, the tail is read again, as a reset.
const maxAppended = 8 << 20

// Read reads a conversation file. With cursor 0 it reads the newest limit
// messages from the end, without reading the rest: a day's conversation is
// megabytes. With a cursor, it reads the whole lines appended since — a
// line still being written waits for its newline, so a message is never
// decoded half-written.
func Read(path string, cursor int64, limit int, decode Decoder) (Page, error) {
	f, err := os.Open(path)
	if err != nil {
		return Page{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Page{}, err
	}
	size := info.Size()
	if cursor == 0 {
		return tail(f, size, limit, decode)
	}
	if cursor > size || size-cursor > maxAppended {
		p, err := tail(f, size, limit, decode)
		p.Reset = true
		return p, err
	}
	data := make([]byte, size-cursor)
	if _, err := f.ReadAt(data, cursor); err != nil && err != io.EOF {
		return Page{}, err
	}
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return Page{Cursor: cursor}, nil
	}
	p := Page{Cursor: cursor + int64(end) + 1}
	start := 0
	for start <= end {
		nl := bytes.IndexByte(data[start:], '\n') + start
		if m, ok := decodeAt(decode, data[start:nl], cursor+int64(start)); ok {
			p.Messages = append(p.Messages, m)
		}
		start = nl + 1
	}
	return p, nil
}

// tail reads the newest limit messages, a chunk at a time from the end.
// Lines are taken from the end of what has been read back to its first
// newline; what comes before that is the end of a line whose start is in
// the chunk before, and waits for it.
func tail(f *os.File, size int64, limit int, decode Decoder) (Page, error) {
	var (
		p     Page
		newer []proto.ChatMessage // newest first
		head  []byte              // the start of what was read, a line not yet whole
		pos   = size
		end   = int64(-1)
	)
	for pos > 0 && len(newer) < limit {
		n := int64(chunk)
		if n > pos {
			n = pos
		}
		pos -= n
		buf := make([]byte, n, n+int64(len(head)))
		if _, err := f.ReadAt(buf, pos); err != nil && err != io.EOF {
			return Page{}, err
		}
		data := append(buf, head...)
		if end < 0 {
			// A last line with no newline is still being written.
			i := bytes.LastIndexByte(data, '\n')
			if i < 0 {
				head = data
				continue
			}
			end = pos + int64(i) + 1
			data = data[:i+1]
		}
		// data ends with a newline; j is the end of the line being taken.
		j := len(data)
		for j > 0 && len(newer) < limit {
			k := bytes.LastIndexByte(data[:j-1], '\n')
			if k < 0 && pos > 0 {
				break // its start is in the chunk before
			}
			if m, ok := decodeAt(decode, data[k+1:j-1], pos+int64(k+1)); ok {
				newer = append(newer, m)
				if len(newer) == limit {
					p.More = pos+int64(k+1) > 0
				}
			}
			j = k + 1
		}
		head = data[:j]
	}
	if end < 0 {
		end = 0
	}
	p.Cursor = end
	p.Messages = make([]proto.ChatMessage, len(newer))
	for i, m := range newer {
		p.Messages[len(newer)-1-i] = m
	}
	return p, nil
}

// decodeAt decodes the line that starts at off, named by its place when it
// has no id: the same line read again, from the tail or after a reset, has
// the same name.
func decodeAt(decode Decoder, line []byte, off int64) (proto.ChatMessage, bool) {
	if len(bytes.TrimSpace(line)) == 0 {
		return proto.ChatMessage{}, false
	}
	return decode(line, fmt.Sprintf("l%d", off))
}
