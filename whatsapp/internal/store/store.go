// Package store keeps what tend-whatsapp knows: the chats, their messages,
// and the replies the agents have proposed, with what the owner decided about
// each.
//
// It is pure data, as internal/session is for tend's server: no connection to
// WhatsApp, no goroutines, testable on its own. The WhatsApp side writes what
// it receives into it; the daemon reads it for the agents and moves replies
// from proposed to sent.
//
// It is SQLite through modernc.org/sqlite, the C library translated to Go, so
// the binary is built with CGO_ENABLED=0 like tend's. The same driver holds
// whatsmeow's device keys in a database of their own (see internal/wa); the
// two are apart so that unlinking can drop the keys and keep the messages, or
// forget both.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	// The pure-Go SQLite: registers the "sqlite" driver.
	_ "modernc.org/sqlite"
)

// Errors a caller tells apart.
var (
	ErrNoSuchChat    = errors.New("no such chat")
	ErrAmbiguousChat = errors.New("more than one chat matches")
	ErrNoSuchReply   = errors.New("no such reply")
	ErrNoSuchMessage = errors.New("no such message")
	// ErrDecided is a reply that is no longer the owner's to decide: it was
	// sent, is being sent, or was rejected.
	ErrDecided = errors.New("the reply was already decided")
)

// Message is one WhatsApp message as it is kept.
type Message struct {
	Chat string `json:"chat"`
	ID   string `json:"id"`
	// Sender is the JID of who wrote it; SenderName the name WhatsApp gave
	// for them when it arrived (the push name), which may be empty.
	Sender     string    `json:"sender"`
	SenderName string    `json:"sender_name,omitempty"`
	FromMe     bool      `json:"from_me"`
	At         time.Time `json:"at"`
	// Kind is "text", or what else it was ("image", "audio", "document",
	// …); Text is the text or the caption, with a placeholder for what has
	// none, so an agent reading the chat knows something was there.
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Transcript is an audio message's words, once transcribed; Audio is
	// that it can be — its download was kept when it arrived.
	Transcript string `json:"transcript,omitempty"`
	Audio      bool   `json:"audio,omitempty"`
	// Media is that its media — an image, a document, an audio — can be
	// downloaded (media.download): its download was kept when it arrived.
	Media bool `json:"media,omitempty"`
}

// Chat is one conversation.
type Chat struct {
	JID      string    `json:"jid"`
	Name     string    `json:"name,omitempty"`
	LastAt   time.Time `json:"last_at"`
	LastText string    `json:"last_text,omitempty"`
	Messages int       `json:"messages"`
}

// Reply states.
const (
	// Pending: proposed by an agent, waiting for the owner.
	Pending = "pending"
	// Sending: approved, being sent now. It is a state of its own so that two
	// approvals arriving together send once: only one of them moves the
	// reply out of pending.
	Sending = "sending"
	Sent    = "sent"
	// Failed: approved, and the send failed; the owner may approve it again.
	Failed   = "failed"
	Rejected = "rejected"
)

// Reply is a reply an agent proposed.
type Reply struct {
	ID   int64  `json:"id"`
	Chat string `json:"chat"`
	// ChatName is the chat's name when the reply was listed, for the owner
	// deciding on it.
	ChatName string `json:"chat_name,omitempty"`
	Text     string `json:"text"`
	// Quoted is the id of a message in the chat the reply answers, empty
	// when it answers none.
	Quoted string `json:"quoted,omitempty"`
	// By is who proposed it: the agent's pane, as the MCP server knows it.
	By        string    `json:"by,omitempty"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	DecidedAt time.Time `json:"decided_at,omitzero"`
	// SentID is WhatsApp's id for the message once sent; Error why the last
	// send failed, or why it was rejected.
	SentID string `json:"sent_id,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Store is the database.
type Store struct {
	db *sql.DB
}

// filePerm and dirPerm keep the conversations the owner's alone: they are
// with customers, and nobody else on the machine is to read them.
const (
	filePerm os.FileMode = 0o600
	dirPerm  os.FileMode = 0o700
)

// Open opens, and creates if need be, the database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return nil, err
	}
	// SQLite creates a database 0644 under the usual umask, and its journal
	// files take the database's mode; made 0600 first, all of them are.
	if err := CreatePrivate(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, err
	}
	// One connection: SQLite has one writer anyway, and a second connection
	// is a second place for "database is locked" to come from.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: %s: %w", path, err)
	}
	return s, nil
}

// CreatePrivate makes an empty file at path, readable by its owner only,
// unless there is one; one that is there is narrowed to the same.
func CreatePrivate(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, filePerm)
	if err != nil {
		return err
	}
	_ = f.Close()
	return os.Chmod(path, filePerm)
}

// DSN is how modernc's driver is told to open a file: foreign keys on (which
// whatsmeow's schema relies on), a wait instead of an error when the file is
// busy, and the write-ahead log, so the agents reading do not hold up a
// message arriving.
func DSN(path string) string {
	return "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS chats (
	jid     TEXT PRIMARY KEY,
	name    TEXT NOT NULL DEFAULT '',
	last_at INTEGER NOT NULL DEFAULT 0
);
-- The names the owner gave chats (LabelChat): apart from chats.name, which
-- WhatsApp's own names — the phone's contacts, push names — write again on
-- every sync, and which would undo the owner's.
CREATE TABLE IF NOT EXISTS chat_labels (
	jid  TEXT PRIMARY KEY,
	name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS messages (
	chat        TEXT NOT NULL,
	id          TEXT NOT NULL,
	sender      TEXT NOT NULL DEFAULT '',
	sender_name TEXT NOT NULL DEFAULT '',
	from_me     INTEGER NOT NULL DEFAULT 0,
	at          INTEGER NOT NULL,
	kind        TEXT NOT NULL DEFAULT 'text',
	text        TEXT NOT NULL DEFAULT '',
	fold        TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (chat, id)
);
CREATE INDEX IF NOT EXISTS messages_by_time ON messages (chat, at);
-- What it takes to download a message's media again — an audio, an image,
-- a document — kept as it arrives: downloading it (media.download) or
-- transcribing it (audio.transcribe) is done when asked, not then, and the
-- message itself keeps only "[audio, 12s]" or "[image]". Media that
-- arrived before this was kept cannot be downloaded.
CREATE TABLE IF NOT EXISTS media (
	chat        TEXT NOT NULL,
	id          TEXT NOT NULL,
	direct_path TEXT NOT NULL,
	media_key   BLOB NOT NULL,
	enc_sha256  BLOB NOT NULL,
	sha256      BLOB NOT NULL,
	length      INTEGER NOT NULL DEFAULT 0,
	mimetype    TEXT NOT NULL DEFAULT '',
	seconds     INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (chat, id)
);
-- An audio message's words, once transcribed: apart from messages.text,
-- which WhatsApp's history sync writes again, and would undo it.
CREATE TABLE IF NOT EXISTS transcripts (
	chat TEXT NOT NULL,
	id   TEXT NOT NULL,
	text TEXT NOT NULL,
	fold TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (chat, id)
);
CREATE TABLE IF NOT EXISTS replies (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	chat       TEXT NOT NULL,
	text       TEXT NOT NULL,
	quoted     TEXT NOT NULL DEFAULT '',
	by         TEXT NOT NULL DEFAULT '',
	state      TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	decided_at INTEGER NOT NULL DEFAULT 0,
	sent_id    TEXT NOT NULL DEFAULT '',
	error      TEXT NOT NULL DEFAULT ''
);
`

func (s *Store) migrate() error {
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	// Columns added to tables a store already has: media was audio's only,
	// and became every kind's (an image, a PDF) for the agents to download.
	for _, c := range []struct{ table, column, def string }{
		{"media", "kind", "TEXT NOT NULL DEFAULT 'audio'"},
		{"media", "file_name", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := s.addColumn(c.table, c.column, c.def); err != nil {
			return err
		}
	}
	return nil
}

// addColumn adds a column to a table that lacks it.
func (s *Store) addColumn(table, column, def string) error {
	rows, err := s.db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + def)
	return err
}

// Fold is text as search compares it: lower case and without accents, so an
// agent searching "nao" finds "Não" — SQLite's own lower() knows only ASCII,
// and Portuguese is written with accents that customers often leave out.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// PutMessages keeps messages, replacing one already kept with the same chat
// and id: an edit arrives as the same message again, and a history sync
// sends what a live message already brought.
func (s *Store) PutMessages(ctx context.Context, msgs ...Message) error {
	if len(msgs) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, m := range msgs {
		if m.Chat == "" || m.ID == "" {
			continue
		}
		kind := m.Kind
		if kind == "" {
			kind = "text"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO messages (chat, id, sender, sender_name, from_me, at, kind, text, fold)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (chat, id) DO UPDATE SET
				kind = excluded.kind, text = excluded.text, fold = excluded.fold,
				sender_name = CASE WHEN excluded.sender_name != '' THEN excluded.sender_name ELSE messages.sender_name END`,
			m.Chat, m.ID, m.Sender, m.SenderName, m.FromMe, m.At.UnixMilli(), kind, m.Text, Fold(m.Text)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chats (jid, last_at) VALUES (?, ?)
			ON CONFLICT (jid) DO UPDATE SET last_at = max(chats.last_at, excluded.last_at)`,
			m.Chat, m.At.UnixMilli()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// NameChat gives a chat its name. A weak name — a sender's push name — is
// only taken when the chat has none: a contact's or a group's name is the
// one the owner knows the chat by, and a customer's self-chosen push name
// must not replace it.
func (s *Store) NameChat(ctx context.Context, jid, name string, weak bool) error {
	name = strings.TrimSpace(name)
	if jid == "" || name == "" {
		return nil
	}
	q := `INSERT INTO chats (jid, name) VALUES (?, ?)
		ON CONFLICT (jid) DO UPDATE SET name = excluded.name`
	if weak {
		q += ` WHERE chats.name = ''`
	}
	_, err := s.db.ExecContext(ctx, q, jid, name)
	return err
}

// RenameChat is NameChat for a chat already kept, and nothing for one that
// is not: the phone's contact list names the chats there are, and must not
// add one per contact the owner has never written to.
func (s *Store) RenameChat(ctx context.Context, jid, name string, weak bool) error {
	name = strings.TrimSpace(name)
	if jid == "" || name == "" {
		return nil
	}
	q := `UPDATE chats SET name = ? WHERE jid = ?`
	if weak {
		q += ` AND name = ''`
	}
	_, err := s.db.ExecContext(ctx, q, name, jid)
	return err
}

// LabelChat gives a chat the owner's name for it, which every list, the
// replies and an agent naming the chat go by, over WhatsApp's: for a
// customer the phone has no contact for, known only by a number or a
// self-chosen push name. An empty name takes the owner's away, and the
// chat goes back to WhatsApp's name. The chat must be one kept.
func (s *Store) LabelChat(ctx context.Context, jid, name string) error {
	name = strings.TrimSpace(name)
	if jid == "" {
		return fmt.Errorf("%w: no chat given", ErrNoSuchChat)
	}
	var kept int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM chats WHERE jid = ?`, jid).Scan(&kept); err != nil {
		return err
	}
	if kept == 0 {
		return fmt.Errorf("%w: %s", ErrNoSuchChat, jid)
	}
	if name == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM chat_labels WHERE jid = ?`, jid)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO chat_labels (jid, name) VALUES (?, ?)
		ON CONFLICT (jid) DO UPDATE SET name = excluded.name`, jid, name)
	return err
}

// Chats lists the chats, the most recent first.
func (s *Store) Chats(ctx context.Context, limit int) ([]Chat, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.jid, coalesce((SELECT l.name FROM chat_labels l WHERE l.jid = c.jid), c.name), c.last_at,
			coalesce((SELECT text FROM messages m WHERE m.chat = c.jid ORDER BY at DESC LIMIT 1), ''),
			(SELECT count(*) FROM messages m WHERE m.chat = c.jid)
		FROM chats c ORDER BY c.last_at DESC, c.jid LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chat
	for rows.Next() {
		var c Chat
		var at int64
		if err := rows.Scan(&c.JID, &c.Name, &at, &c.LastText, &c.Messages); err != nil {
			return nil, err
		}
		c.LastAt = time.UnixMilli(at)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ResolveChat finds the chat an agent means: its JID, a phone number in it
// (digits, with or without + and spaces), or its name — exactly, or a part
// of it that only one chat's name has. Two chats matching is an error that
// names them, so the agent asks again instead of reading the wrong customer.
func (s *Store) ResolveChat(ctx context.Context, ref string) (Chat, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Chat{}, fmt.Errorf("%w: no chat given", ErrNoSuchChat)
	}
	chats, err := s.Chats(ctx, 1<<30)
	if err != nil {
		return Chat{}, err
	}
	for _, c := range chats {
		if c.JID == ref {
			return c, nil
		}
	}
	if digits, ok := phoneNumber(ref); ok {
		var found []Chat
		for _, c := range chats {
			user, _, _ := strings.Cut(c.JID, "@")
			if strings.HasSuffix(user, digits) {
				found = append(found, c)
			}
		}
		if c, err := one(ref, found); !errors.Is(err, ErrNoSuchChat) {
			return c, err
		}
	}
	folded := Fold(ref)
	var exact, part []Chat
	for _, c := range chats {
		name := Fold(c.Name)
		switch {
		case name == "":
		case name == folded:
			exact = append(exact, c)
		case strings.Contains(name, folded):
			part = append(part, c)
		}
	}
	if len(exact) > 0 {
		return one(ref, exact)
	}
	if len(part) > 0 {
		return one(ref, part)
	}
	// By its words, punctuation, order and spacing aside: an agent asked
	// for "Cass-Systems chip" while the group is "CASS SYSTEMS - Chip"
	// (the owner's, 2026-12-02), and the text as typed is in no name.
	want := Words(ref)
	var byWords []Chat
	for _, c := range chats {
		if HasWords(c.Name, want) {
			byWords = append(byWords, c)
		}
	}
	if len(byWords) > 0 {
		return one(ref, byWords)
	}
	return Chat{}, notFound(ref, want, chats)
}

// Words is s folded (accents and case aside) and cut at everything that is
// not a letter or a digit: "Cass-Systems  chip!" is cass, systems, chip.
func Words(s string) []string {
	return strings.FieldsFunc(Fold(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// HasWords is whether every one of want is in name — in any order, and
// inside a word too, so "cass systems" finds "CassSystems".
func HasWords(name string, want []string) bool {
	if len(want) == 0 {
		return false
	}
	joined := " " + strings.Join(Words(name), " ") + " "
	glued := strings.Join(Words(name), "")
	for _, w := range want {
		if !strings.Contains(joined, w) && !strings.Contains(glued, w) {
			return false
		}
	}
	return true
}

// notFound says no chat is ref, and names the ones closest to it, so an
// agent asked for a name it does not have exactly can choose instead of
// giving up.
func notFound(ref string, want []string, chats []Chat) error {
	best := closest(want, chats, 5)
	if len(best) == 0 {
		return fmt.Errorf("%w: %q", ErrNoSuchChat, ref)
	}
	var names []string
	for _, c := range best {
		names = append(names, fmt.Sprintf("%s (%s)", c.Name, c.JID))
	}
	return fmt.Errorf("%w: %q; the closest: %s", ErrNoSuchChat, ref, strings.Join(names, ", "))
}

// closest is the chats sharing the most of want's words, the latest first
// among equals. A word counts when it is in the name, or one letter off a
// word of it: the owner asked for "Cass-Systems chip" and the group is
// "Class-Systems chip" (2026-12-02), a typo the name alone never matches.
func closest(want []string, chats []Chat, limit int) []Chat {
	type scored struct {
		c Chat
		n int
	}
	var best []scored
	for _, c := range chats {
		words := Words(c.Name)
		joined := strings.Join(words, " ")
		n := 0
		for _, w := range want {
			if len(w) < 3 {
				continue
			}
			if strings.Contains(joined, w) {
				n++
				continue
			}
			for _, nw := range words {
				if oneEditApart(w, nw) {
					n++
					break
				}
			}
		}
		if n > 0 {
			best = append(best, scored{c, n})
		}
	}
	sort.SliceStable(best, func(i, j int) bool { return best[i].n > best[j].n })
	var out []Chat
	for i, b := range best {
		if i == limit {
			break
		}
		out = append(out, b.c)
	}
	return out
}

// oneEditApart is whether a and b differ by one letter added, dropped or
// changed — a typo — and are long enough for that to mean anything.
func oneEditApart(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 4 || len(rb) < 4 {
		return false
	}
	if len(ra) > len(rb) {
		ra, rb = rb, ra
	}
	if len(rb)-len(ra) > 1 {
		return false
	}
	i, j, edits := 0, 0, 0
	for i < len(ra) && j < len(rb) {
		if ra[i] == rb[j] {
			i++
			j++
			continue
		}
		edits++
		if edits > 1 {
			return false
		}
		if len(ra) == len(rb) {
			i++
		}
		j++
	}
	return edits+(len(ra)-i)+(len(rb)-j) == 1
}

func one(ref string, found []Chat) (Chat, error) {
	switch len(found) {
	case 0:
		return Chat{}, fmt.Errorf("%w: %q", ErrNoSuchChat, ref)
	case 1:
		return found[0], nil
	}
	var names []string
	for _, c := range found {
		names = append(names, fmt.Sprintf("%s (%s)", c.Name, c.JID))
	}
	return Chat{}, fmt.Errorf("%w %q: %s", ErrAmbiguousChat, ref, strings.Join(names, ", "))
}

// phoneNumber is ref's digits when ref is written as a phone number: digits,
// with the +, spaces, dashes and brackets people write one with. Six digits
// at least, so a name with a number in it is not read as one.
// FindChats is the chats whose name or number has query in it, accents and
// case aside, the latest first, those whose name starts with it before the
// rest: a search for a contact among every chat kept, as a messenger's
// search box finds one as it is typed. Digits find by number (a few
// suffice: "9888" finds +55 11 98888-7777).
func (s *Store) FindChats(ctx context.Context, query string, limit int) ([]Chat, error) {
	if limit <= 0 {
		limit = 50
	}
	folded := Fold(strings.TrimSpace(query))
	if folded == "" {
		return nil, nil
	}
	digits := ""
	for _, r := range query {
		if r >= '0' && r <= '9' {
			digits += string(r)
		}
	}
	all, err := s.Chats(ctx, 1<<30)
	if err != nil {
		return nil, err
	}
	want := Words(query)
	var starts, contains []Chat
	for _, c := range all {
		name := Fold(c.Name)
		user, _, _ := strings.Cut(c.JID, "@")
		switch {
		case strings.HasPrefix(name, folded) || strings.Contains(name, " "+folded):
			starts = append(starts, c)
		case strings.Contains(name, folded) || (len(digits) >= 3 && strings.Contains(user, digits)):
			contains = append(contains, c)
		case len(want) > 1 && HasWords(c.Name, want):
			// Several words, in another order or with other punctuation
			// between them: "cass systems chip" finds "Chip — Cass-Systems".
			contains = append(contains, c)
		}
	}
	out := append(starts, contains...)
	if len(out) == 0 && len(want) > 1 {
		// Nothing has every word: the closest, so a name said with a typo
		// still finds the chat meant (closest).
		out = closest(want, all, limit)
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func phoneNumber(ref string) (string, bool) {
	var b strings.Builder
	for _, r := range ref {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case strings.ContainsRune("+ -()", r):
		default:
			return "", false
		}
	}
	return b.String(), b.Len() >= 6
}

// Messages reads a chat's last messages, oldest first, as a chat reads.
// before, when given, is a message id: the page ends just before it, which
// is how an agent reads further back.
func (s *Store) Messages(ctx context.Context, chat string, limit int, before string) ([]Message, error) {
	if limit <= 0 {
		limit = 50
	}
	until := int64(1 << 62)
	if before != "" {
		m, err := s.Message(ctx, chat, before)
		if err != nil {
			return nil, err
		}
		until = m.At.UnixMilli()
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+messageColumns+` FROM messages m
		WHERE m.chat = ? AND (m.at < ? OR (m.at = ? AND m.id < ?))
		ORDER BY m.at DESC, m.id DESC LIMIT ?`, chat, until, until, before, limit)
	if err != nil {
		return nil, err
	}
	out, err := scanMessages(rows)
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// Message is one message, by chat and id.
func (s *Store) Message(ctx context.Context, chat, id string) (Message, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+messageColumns+` FROM messages m
		WHERE m.chat = ? AND m.id = ?`, chat, id)
	if err != nil {
		return Message{}, err
	}
	out, err := scanMessages(rows)
	if err != nil {
		return Message{}, err
	}
	if len(out) == 0 {
		return Message{}, fmt.Errorf("%w: %s in %s", ErrNoSuchMessage, id, chat)
	}
	return out[0], nil
}

// Search finds messages whose text has query in it, accents and case aside,
// the most recent first; in one chat when chat is given.
func (s *Store) Search(ctx context.Context, query, chat string, limit int) ([]Message, error) {
	query = Fold(strings.TrimSpace(query))
	if query == "" {
		return nil, errors.New("nothing to search for")
	}
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+messageColumns+` FROM messages m
		WHERE (instr(m.fold, ?) > 0 OR instr(coalesce((SELECT t.fold FROM transcripts t WHERE t.chat = m.chat AND t.id = m.id), ''), ?) > 0)
			AND (? = '' OR m.chat = ?)
		ORDER BY m.at DESC LIMIT ?`, query, query, chat, chat, limit)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// messageColumns are a message's, with its transcript and whether its audio
// can be transcribed.
const messageColumns = `m.chat, m.id, m.sender, m.sender_name, m.from_me, m.at, m.kind, m.text,
	coalesce((SELECT t.text FROM transcripts t WHERE t.chat = m.chat AND t.id = m.id), ''),
	EXISTS (SELECT 1 FROM media d WHERE d.chat = m.chat AND d.id = m.id AND d.kind = 'audio'),
	EXISTS (SELECT 1 FROM media d WHERE d.chat = m.chat AND d.id = m.id)`

func scanMessages(rows *sql.Rows) ([]Message, error) {
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		var at int64
		if err := rows.Scan(&m.Chat, &m.ID, &m.Sender, &m.SenderName, &m.FromMe, &at, &m.Kind, &m.Text, &m.Transcript, &m.Audio, &m.Media); err != nil {
			return nil, err
		}
		m.At = time.UnixMilli(at)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Counts is how much is kept, for status.
func (s *Store) Counts(ctx context.Context) (chats, messages, pending int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM chats), (SELECT count(*) FROM messages),
		(SELECT count(*) FROM replies WHERE state = 'pending')`).Scan(&chats, &messages, &pending)
	return
}

// Forget erases every chat, message and reply kept: what the owner asks for
// when unlinking — always — and what a customer's request to be erased
// (LGPD's right to deletion) comes down to when it is all of them.
func (s *Store) Forget(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM messages; DELETE FROM chats; DELETE FROM chat_labels; DELETE FROM replies; DELETE FROM media; DELETE FROM transcripts;`); err != nil {
		return err
	}
	// The rows are gone from the tables; VACUUM takes them out of the file's
	// free pages too, where they would otherwise stay readable.
	_, err := s.db.ExecContext(ctx, `VACUUM`)
	return err
}

// Propose keeps a reply an agent proposed, pending. It sends nothing: that
// is the whole of the rule, and it is here, where the reply is made, rather
// than in a caller that could forget it.
func (s *Store) Propose(ctx context.Context, chat, text, quoted, by string) (Reply, error) {
	if strings.TrimSpace(text) == "" {
		return Reply{}, errors.New("the reply is empty")
	}
	if quoted != "" {
		if _, err := s.Message(ctx, chat, quoted); err != nil {
			return Reply{}, err
		}
	}
	now := time.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO replies (chat, text, quoted, by, state, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		chat, text, quoted, by, Pending, now.UnixMilli())
	if err != nil {
		return Reply{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Reply{}, err
	}
	return s.Reply(ctx, id)
}

const replyColumns = `r.id, r.chat, coalesce((SELECT l.name FROM chat_labels l WHERE l.jid = r.chat), c.name, ''), r.text, r.quoted, r.by, r.state, r.created_at, r.decided_at, r.sent_id, r.error`

// Reply is one reply.
func (s *Store) Reply(ctx context.Context, id int64) (Reply, error) {
	out, err := s.queryReplies(ctx, `WHERE r.id = ?`, id)
	if err != nil {
		return Reply{}, err
	}
	if len(out) == 0 {
		return Reply{}, fmt.Errorf("%w: %d", ErrNoSuchReply, id)
	}
	return out[0], nil
}

// Replies lists replies in a state (every state when it is empty), the
// oldest first: the owner decides them in the order they were asked.
func (s *Store) Replies(ctx context.Context, state string) ([]Reply, error) {
	return s.queryReplies(ctx, `WHERE ? = '' OR r.state = ? ORDER BY r.id`, state, state)
}

func (s *Store) queryReplies(ctx context.Context, where string, args ...any) ([]Reply, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+replyColumns+` FROM replies r LEFT JOIN chats c ON c.jid = r.chat `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reply
	for rows.Next() {
		var r Reply
		var created, decided int64
		if err := rows.Scan(&r.ID, &r.Chat, &r.ChatName, &r.Text, &r.Quoted, &r.By, &r.State, &created, &decided, &r.SentID, &r.Error); err != nil {
			return nil, err
		}
		r.CreatedAt = time.UnixMilli(created)
		if decided != 0 {
			r.DecidedAt = time.UnixMilli(decided)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// StartSending takes a reply the owner approved out of pending (or failed,
// for an approval given again after a failed send) and into sending. Only
// one caller can: the update is conditional on the state, so two approvals
// of one reply send it once, whichever process they come from.
func (s *Store) StartSending(ctx context.Context, id int64) (Reply, error) {
	return s.transition(ctx, id, Sending, "", "", Pending, Failed)
}

// FinishSending records how the send went.
func (s *Store) FinishSending(ctx context.Context, id int64, sentID string, sendErr error) (Reply, error) {
	if sendErr != nil {
		return s.transition(ctx, id, Failed, "", sendErr.Error(), Sending)
	}
	return s.transition(ctx, id, Sent, sentID, "", Sending)
}

// Reject takes a pending (or failed) reply out of the owner's queue for
// good; it is never sent.
func (s *Store) Reject(ctx context.Context, id int64, reason string) (Reply, error) {
	return s.transition(ctx, id, Rejected, "", reason, Pending, Failed)
}

// ResetSending puts back replies a daemon that stopped mid-send left in
// sending: whether WhatsApp got them is not known, so they become failed —
// the owner sees the error and decides — rather than pending, which an
// approval would send a second time without saying so.
func (s *Store) ResetSending(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE replies SET state = ?, error = ? WHERE state = ?`,
		Failed, "tend-whatsapp stopped while sending it; it may or may not have gone — look in the chat before approving it again", Sending)
	return err
}

func (s *Store) transition(ctx context.Context, id int64, to, sentID, reason string, from ...string) (Reply, error) {
	q := `UPDATE replies SET state = ?, decided_at = ?, sent_id = CASE WHEN ? != '' THEN ? ELSE sent_id END, error = ?
		WHERE id = ? AND state IN (` + strings.TrimSuffix(strings.Repeat("?,", len(from)), ",") + `)`
	args := []any{to, time.Now().UnixMilli(), sentID, sentID, reason, id}
	for _, f := range from {
		args = append(args, f)
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return Reply{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Reply{}, err
	}
	r, err := s.Reply(ctx, id)
	if err != nil {
		return Reply{}, err
	}
	if n == 0 {
		return r, fmt.Errorf("%w: reply %d is %s", ErrDecided, id, r.State)
	}
	return r, nil
}

// Media is what it takes to download a message's media again.
type Media struct {
	Chat, ID string
	// Kind is the message's: audio, image, video, document, sticker.
	Kind string
	// FileName is a document's name, as it was sent.
	FileName   string
	DirectPath string
	MediaKey   []byte
	EncSHA256  []byte
	SHA256     []byte
	Length     int64
	Mimetype   string
	Seconds    int
}

// PutMedia keeps an audio message's download, as it arrives.
func (s *Store) PutMedia(ctx context.Context, m Media) error {
	if m.Chat == "" || m.ID == "" || m.DirectPath == "" || len(m.MediaKey) == 0 {
		return nil
	}
	if m.Kind == "" {
		m.Kind = "audio"
	}
	// Hashes WhatsApp left out are kept empty, not NULL, which the table
	// refuses: the download checks what it has.
	for _, b := range []*[]byte{&m.EncSHA256, &m.SHA256} {
		if *b == nil {
			*b = []byte{}
		}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO media (chat, id, kind, file_name, direct_path, media_key, enc_sha256, sha256, length, mimetype, seconds)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (chat, id) DO UPDATE SET kind = excluded.kind, file_name = excluded.file_name,
			direct_path = excluded.direct_path, media_key = excluded.media_key,
			enc_sha256 = excluded.enc_sha256, sha256 = excluded.sha256, length = excluded.length,
			mimetype = excluded.mimetype, seconds = excluded.seconds`,
		m.Chat, m.ID, m.Kind, m.FileName, m.DirectPath, m.MediaKey, m.EncSHA256, m.SHA256, m.Length, m.Mimetype, m.Seconds)
	return err
}

// ErrNoMedia is a message whose media's download was not kept: it arrived
// before tend kept them. Asking the phone for the chat's history again
// (tend whatsapp reimport) brings what it takes to download it.
var ErrNoMedia = errors.New("this arrived before tend kept media to download: `tend whatsapp reimport <chat>` asks the phone for the chat again, and brings it")

// MediaCount is how many of a chat's messages have their media's download
// kept, and how many have media at all (images, audios, videos, documents,
// stickers): what a reimport is for is the difference.
func (s *Store) MediaCount(ctx context.Context, chat string) (kept, all int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM media WHERE chat = ?),
		(SELECT count(*) FROM messages WHERE chat = ? AND kind IN ('image','audio','video','document','sticker'))`,
		chat, chat).Scan(&kept, &all)
	return kept, all, err
}

// MessagesOfKind are a chat's messages of one kind ("image", "video"…),
// oldest first; every kind with media when kind is "".
func (s *Store) MessagesOfKind(ctx context.Context, chat, kind string) ([]Message, error) {
	where, args := "m.kind = ?", []any{chat, kind}
	if kind == "" {
		where, args = "m.kind IN ('image','audio','video','document','sticker')", []any{chat}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+messageColumns+` FROM messages m
		WHERE m.chat = ? AND `+where+` ORDER BY m.at, m.id`, args...)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// MediaOf is an audio message's download.
func (s *Store) MediaOf(ctx context.Context, chat, id string) (Media, error) {
	m := Media{Chat: chat, ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT kind, file_name, direct_path, media_key, enc_sha256, sha256, length, mimetype, seconds
		FROM media WHERE chat = ? AND id = ?`, chat, id).
		Scan(&m.Kind, &m.FileName, &m.DirectPath, &m.MediaKey, &m.EncSHA256, &m.SHA256, &m.Length, &m.Mimetype, &m.Seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, ErrNoMedia
	}
	return m, err
}

// PutTranscript keeps an audio message's words.
func (s *Store) PutTranscript(ctx context.Context, chat, id, text string) error {
	text = strings.TrimSpace(text)
	_, err := s.db.ExecContext(ctx, `INSERT INTO transcripts (chat, id, text, fold) VALUES (?, ?, ?, ?)
		ON CONFLICT (chat, id) DO UPDATE SET text = excluded.text, fold = excluded.fold`, chat, id, text, Fold(text))
	return err
}
