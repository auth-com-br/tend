package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/transport"
)

// The dock's WhatsApp tab (issue #73): tend-whatsapp's daemon, seen from the
// window. The daemon holds the one connection to WhatsApp and answers on a
// unix socket (whatsapp/internal/daemon/protocol.go); this tab is one more
// client of it, beside the agents' MCP server and the owner's CLI, and
// never connects to WhatsApp itself.
//
// The protocol is mirrored here rather than imported: the daemon's package
// is internal to the whatsapp module, which Go does not let another module
// import, and importing it would also bring whatsmeow and its SQL driver
// into the window for the sake of a few JSON shapes.
//
// The rule the daemon keeps holds here too: an agent proposes, only the
// owner sends. A reply is approved in two steps — "approve" shows the exact
// text and the chat in the window, and only "send" there calls the
// daemon's replies.approve, with the id of the reply that was shown.

// waRequest and waResponse are the protocol's lines.
type waRequest struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

type waResponse struct {
	Result json.RawMessage `json:"result"`
	Event  json.RawMessage `json:"event"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// errNoWhatsApp is a socket nobody answers on: tend-whatsapp is not
// installed, or its daemon is not running.
var errNoWhatsApp = errors.New("tend-whatsapp's daemon is not running")

// waSocketPath is the daemon's socket, as daemon.SocketPath puts it: a
// directory of its own under tend's runtime directory.
func waSocketPath() (string, error) {
	dir, err := transport.RuntimeDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "whatsapp", "daemon.sock")
	if err := transport.CheckSocketPath(path); err != nil {
		return "", err
	}
	return path, nil
}

var waNextID atomic.Int64

// whatsAppPoll is how often the open tab reads the daemon again.
var whatsAppPoll = 4 * time.Second

// waCall makes one call on a connection of its own, as the daemon's own
// client does, and decodes its result into result (when not nil). The
// window never calls link, the one method that answers with events first:
// linking needs a terminal to show the QR code in.
func waCall(ctx context.Context, method string, params, result any) error {
	path, err := waSocketPath()
	if err != nil {
		return err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return errNoWhatsApp
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	line, err := json.Marshal(waRequest{ID: strconv.FormatInt(waNextID.Add(1), 10), Method: method, Params: params})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return err
	}
	r := bufio.NewReaderSize(conn, 1<<20)
	for {
		reply, err := r.ReadBytes('\n')
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("tend-whatsapp's daemon hung up: %w", err)
		}
		var resp waResponse
		if err := json.Unmarshal(reply, &resp); err != nil {
			return err
		}
		switch {
		case resp.Error != nil:
			return errors.New(resp.Error.Message)
		case len(resp.Event) > 0 && string(resp.Event) != "null":
			continue
		}
		if result != nil && len(resp.Result) > 0 {
			return json.Unmarshal(resp.Result, result)
		}
		return nil
	}
}

// The daemon's shapes (whatsapp/internal/store), as far as the tab reads
// them.
type (
	waStatus struct {
		Linked    bool   `json:"linked"`
		Connected bool   `json:"connected"`
		JID       string `json:"jid"`
		Name      string `json:"name"`
		Chats     int    `json:"chats"`
		Messages  int    `json:"messages"`
		Pending   int    `json:"pending"`
	}
	waChat struct {
		JID      string    `json:"jid"`
		Name     string    `json:"name"`
		LastAt   time.Time `json:"last_at"`
		LastText string    `json:"last_text"`
		Messages int       `json:"messages"`
	}
	waMessage struct {
		Chat       string    `json:"chat"`
		ID         string    `json:"id"`
		Sender     string    `json:"sender"`
		SenderName string    `json:"sender_name"`
		FromMe     bool      `json:"from_me"`
		At         time.Time `json:"at"`
		Kind       string    `json:"kind"`
		Text       string    `json:"text"`
		Transcript string    `json:"transcript"`
		Audio      bool      `json:"audio"`
		Media      bool      `json:"media"`
	}
	waReply struct {
		ID        int64     `json:"id"`
		Chat      string    `json:"chat"`
		ChatName  string    `json:"chat_name"`
		Text      string    `json:"text"`
		Quoted    string    `json:"quoted"`
		By        string    `json:"by"`
		State     string    `json:"state"`
		CreatedAt time.Time `json:"created_at"`
		Error     string    `json:"error"`
	}
)

// waTab is what the session keeps of the tab.
type waTab struct {
	running bool
	status  waStatus
	chats   []waChat
	// open is the chat being read, and messages what was read of it.
	open     *waChat
	messages []waMessage
	// focus is the message a task came from, shown marked when the chat
	// is opened from the task (agenda.go), until another chat is read.
	focus string
	// find is a search for a contact as it is typed, and found the chats
	// it found among every chat kept (the list holds only the latest).
	find    string
	found   []waChat
	query   string
	results []waMessage
	replies []waReply
	// confirm is the reply the owner pressed "approve" on, shown whole
	// until they send it or cancel.
	confirm *waReply
	busy    bool
	// polling is a poller running while the tab is open: the daemon has no
	// events to subscribe to, and a reply an agent proposes should appear
	// without the owner pressing anything.
	polling atomic.Bool
	// transcribing are the voice messages being transcribed now, by id;
	// transcribeReady and transcribeMissing are whether it is set up
	// (waaudio.go).
	transcribing map[string]bool
	// avatars are the chats' profile picture URLs, by JID, as of the last
	// refresh (WAChatRow.Avatar).
	avatars map[string]string
	// opening are the media being downloaded to be opened, by message id.
	opening map[string]bool
	// reimporting are the chats being asked of the phone again, by JID,
	// and reimported what the last one of each brought (wareimport.go).
	reimporting       map[string]bool
	reimported        map[string]string
	transcribeReady   bool
	transcribeMissing []string
	settingUp         bool
	// link is a link under way, and linkCancel gives it up (walink.go).
	link       *WALinkState
	linkCancel context.CancelFunc
}

// WhatsAppState is the tab as QML draws it.
type WhatsAppState struct {
	Running   bool   `json:"running"`
	Linked    bool   `json:"linked"`
	Connected bool   `json:"connected"`
	Number    string `json:"number,omitempty"`
	Name      string `json:"name,omitempty"`
	// Kept says what the daemon holds, and that it is on this machine.
	Kept     string         `json:"kept,omitempty"`
	Chats    []WAChatRow    `json:"chats"`
	Open     *WAChatRow     `json:"open,omitempty"`
	Messages []WAMessageRow `json:"messages,omitempty"`
	// Focus is the id of the message a task came from, to scroll to and
	// mark: the chat was opened from that task.
	Focus string `json:"focus,omitempty"`
	// Find is a search for a contact, and Contacts the chats it found.
	Find     string         `json:"find,omitempty"`
	Contacts []WAChatRow    `json:"contacts,omitempty"`
	Query    string         `json:"query,omitempty"`
	Results  []WAMessageRow `json:"results,omitempty"`
	Replies  []WAReplyRow   `json:"replies"`
	Confirm  *WAReplyRow    `json:"confirm,omitempty"`
	Busy     bool           `json:"busy,omitempty"`
	// Link is a link under way (walink.go).
	Link *WALinkState `json:"link,omitempty"`
	// Transcribe is whether voice messages can be transcribed here, and
	// what is missing when they cannot (waaudio.go).
	Transcribe WATranscribe `json:"transcribe"`
}

// WAChatRow is a chat in the list.
type WAChatRow struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
	// Named is a name kept for it, WhatsApp's or the owner's; Number its
	// number, said beside a name.
	Named    bool   `json:"named,omitempty"`
	Number   string `json:"number,omitempty"`
	Last     string `json:"last,omitempty"`
	LastText string `json:"lastText,omitempty"`
	Count    int    `json:"count"`
	// For the WhatsApp screen's list, as a messenger shows a chat: When,
	// the last message's day or time (09:12, Yesterday, Mon, 27/11);
	// Preview, the last message with its media said by an icon; Group,
	// that it is a group; Initials, for its avatar.
	When     string `json:"when,omitempty"`
	Preview  string `json:"preview,omitempty"`
	Group    bool   `json:"group,omitempty"`
	Initials string `json:"initials,omitempty"`
	// Avatar is the chat's profile picture, a file:// URL of a PNG cut to a
	// circle by tend-whatsapp (its avatars.get), or empty for the initials.
	// The query is the file's time, so a picture that changed is not the
	// one Qt cached under the same path.
	Avatar string `json:"avatar,omitempty"`
	// Reimporting is the chat being asked of the phone again now, and
	// Reimported what the last time brought (wareimport.go).
	Reimporting bool   `json:"reimporting,omitempty"`
	Reimported  string `json:"reimported,omitempty"`
}

// WAMessageRow is a message as the tab shows it.
type WAMessageRow struct {
	Chat   string `json:"chat"`
	ID     string `json:"id"`
	From   string `json:"from"`
	FromMe bool   `json:"fromMe"`
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	// Transcript is a voice message's words, once transcribed;
	// CanTranscribe that it can be (its download was kept), and
	// Transcribing that it is being, now.
	Transcript    string `json:"transcript,omitempty"`
	CanTranscribe bool   `json:"canTranscribe,omitempty"`
	Transcribing  bool   `json:"transcribing,omitempty"`
	// How the chat is laid out, decided here (waLayout): the day it is
	// on, said once above the first message of each day (DayBreak); its
	// time alone, in the bubble's corner; whether it begins a run of one
	// person's messages (First), which alone carries their name in a
	// group; and that its media can be opened (CanOpen).
	Day      string `json:"day,omitempty"`
	DayBreak bool   `json:"dayBreak,omitempty"`
	Time     string `json:"time,omitempty"`
	First    bool   `json:"first,omitempty"`
	CanOpen  bool   `json:"canOpen,omitempty"`
	Opening  bool   `json:"opening,omitempty"`
	// Caption is what a media card says under what it is: a photo's or a
	// video's caption, a document's name, a voice message's length.
	Caption string `json:"caption,omitempty"`
}

// WAReplyRow is a reply an agent proposed.
type WAReplyRow struct {
	ID       int64  `json:"id"`
	Chat     string `json:"chat"`
	ChatName string `json:"chatName"`
	Text     string `json:"text"`
	By       string `json:"by,omitempty"`
	State    string `json:"state"`
	At       string `json:"at"`
	Error    string `json:"error,omitempty"`
}

func waStamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.Local()
	now := time.Now()
	if y, m, d := now.Date(); t.Year() == y && t.Month() == m && t.Day() == d {
		return t.Format("15:04")
	}
	return t.Format("02 Jan 15:04")
}

// waAvatars asks tend-whatsapp for the listed chats' pictures. It answers
// with those it has kept and fetches the rest slowly in the background, so a
// picture shows on a later refresh (the tab polls). A daemon from before
// pictures does not know the method: then there are none, as before.
func waAvatars(ctx context.Context, chats []waChat) map[string]string {
	jids := make([]string, 0, len(chats))
	for _, c := range chats {
		jids = append(jids, c.JID)
	}
	var res struct {
		Avatars map[string]string `json:"avatars"`
	}
	if len(jids) == 0 || waCall(ctx, "avatars.get", map[string]any{"chats": jids}, &res) != nil {
		return nil
	}
	out := make(map[string]string, len(res.Avatars))
	for jid, path := range res.Avatars {
		st, err := os.Stat(path)
		if err != nil || !filepath.IsAbs(path) {
			continue
		}
		out[jid] = (&url.URL{Scheme: "file", Path: path, RawQuery: strconv.FormatInt(st.ModTime().Unix(), 10)}).String()
	}
	return out
}

// withAvatar is a row with its chat's picture, when there is one kept.
func (w *waTab) withAvatar(r WAChatRow) WAChatRow {
	r.Avatar = w.avatars[r.JID]
	return r
}

func waChatRow(c waChat) WAChatRow {
	name := c.Name
	if name == "" {
		// A customer the phone has no contact for, and who set no push
		// name: their number, which the owner can name (chats.label).
		name = waNumber(c.JID)
	}
	return WAChatRow{JID: c.JID, Name: oneLine(name), Named: c.Name != "", Number: waNumber(c.JID),
		Last: waStamp(c.LastAt), LastText: oneLine(c.LastText), Count: c.Messages,
		When: waWhen(c.LastAt, time.Now()), Preview: waPreview(oneLine(c.LastText)),
		Group: strings.HasSuffix(c.JID, "@g.us"), Initials: waInitials(c.Name)}
}

// oneLine is text for one line of a list: its line breaks and runs of
// spaces made one space. The chat list shows the last message under each
// chat, a line tall; a message of many lines — a broadcast's, a list —
// drew every one of them over the chats below it, which the owner found
// unreadable.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func waMessageRow(m waMessage) WAMessageRow {
	from := m.SenderName
	if m.FromMe {
		from = "you"
	} else if from == "" {
		from = m.Sender
	}
	return WAMessageRow{Chat: m.Chat, ID: m.ID, From: from, FromMe: m.FromMe, At: waStamp(m.At), Kind: m.Kind, Text: m.Text,
		Transcript: m.Transcript, CanTranscribe: m.Kind == "audio" && m.Audio && m.Transcript == ""}
}

func waReplyRow(r waReply) WAReplyRow {
	name := r.ChatName
	if name == "" {
		name = r.Chat
	}
	return WAReplyRow{ID: r.ID, Chat: r.Chat, ChatName: name, Text: r.Text, By: r.By, State: r.State, At: waStamp(r.CreatedAt), Error: r.Error}
}

// whatsAppStateLocked is the tab now. The caller holds the lock.
func (s *Session) whatsAppStateLocked() *WhatsAppState {
	w := &s.wa
	st := &WhatsAppState{
		Running: w.running, Linked: w.status.Linked, Connected: w.status.Connected,
		Number: waNumber(w.status.JID), Name: w.status.Name, Query: w.query, Busy: w.busy,
		Chats: []WAChatRow{}, Replies: []WAReplyRow{},
	}
	if w.link != nil {
		l := *w.link
		st.Link = &l
	}
	st.Transcribe = WATranscribe{Ready: w.transcribeReady, Missing: append([]string(nil), w.transcribeMissing...), SettingUp: w.settingUp}
	if w.running && w.status.Linked {
		st.Kept = fmt.Sprintf("%d chats, %d messages kept on this machine", w.status.Chats, w.status.Messages)
	}
	for _, c := range w.chats {
		st.Chats = append(st.Chats, w.withAvatar(waChatRow(c)))
	}
	if w.find != "" {
		st.Find, st.Contacts = w.find, []WAChatRow{}
		for _, c := range w.found {
			st.Contacts = append(st.Contacts, w.withAvatar(waChatRow(c)))
		}
	}
	if w.open != nil {
		row := w.withAvatar(waChatRow(*w.open))
		row.Reimporting, row.Reimported = w.reimporting[row.JID], w.reimported[row.JID]
		st.Open = &row
		st.Focus = w.focus
		for i, m := range w.messages {
			mr := waMessageRow(m)
			mr.Transcribing = w.transcribing[m.ID]
			var prev *waMessage
			if i > 0 {
				prev = &w.messages[i-1]
			}
			waLayout(&mr, m, prev, time.Now())
			mr.Opening = w.opening[m.ID]
			// A one-to-one chat's other side is called by the chat's
			// name — the owner's for it, when they gave one — not by the
			// push name the customer chose for themselves.
			if !m.FromMe && strings.HasSuffix(w.open.JID, "@s.whatsapp.net") && w.open.Name != "" {
				mr.From = w.open.Name
			}
			st.Messages = append(st.Messages, mr)
		}
	}
	if w.query != "" {
		st.Results = []WAMessageRow{}
		for _, m := range w.results {
			st.Results = append(st.Results, waMessageRow(m))
		}
	}
	for _, r := range w.replies {
		st.Replies = append(st.Replies, waReplyRow(r))
	}
	if w.confirm != nil {
		row := waReplyRow(*w.confirm)
		st.Confirm = &row
	}
	if s.privacy {
		hideSenders(st)
	}
	return st
}

// hideSenders takes the sender's name off a group's last message while names
// are hidden (privacy.go): "Maria: chego às 3" is the message and a name,
// and the message is what stays legible. The names and numbers drawn on
// their own are blurred in QML; this one is inside the text.
func hideSenders(st *WhatsAppState) {
	strip := func(c *WAChatRow) {
		if !c.Group {
			return
		}
		for _, text := range []*string{&c.LastText, &c.Preview} {
			if i := strings.Index(*text, ": "); i > 0 {
				*text = (*text)[i+2:]
			}
		}
	}
	for i := range st.Chats {
		strip(&st.Chats[i])
	}
	for i := range st.Contacts {
		strip(&st.Contacts[i])
	}
	if st.Open != nil {
		strip(st.Open)
	}
}

// waNumber is a JID as a phone number: 5511…@s.whatsapp.net, or with a
// device after a colon, is +5511….
func waNumber(jid string) string {
	for i := 0; i < len(jid); i++ {
		if jid[i] == '@' || jid[i] == ':' {
			if i == 0 {
				return ""
			}
			return "+" + jid[:i]
		}
	}
	return jid
}

// waAwaiting are the replies the owner is asked about: the pending ones,
// and the ones whose send failed, which may be approved again.
func waAwaiting(ctx context.Context) ([]waReply, error) {
	var out []waReply
	for _, state := range []string{"pending", "failed"} {
		var res struct {
			Replies []waReply `json:"replies"`
		}
		if err := waCall(ctx, "replies.list", map[string]any{"state": state}, &res); err != nil {
			return nil, err
		}
		out = append(out, res.Replies...)
	}
	return out, nil
}

// loadWhatsApp reads the daemon's status, chats and the replies waiting,
// and the chat open when there is one. A daemon that is not running is not
// an error: the tab says so and offers to start it.
func (s *Session) loadWhatsApp() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var st waStatus
	err := waCall(ctx, "status", nil, &st)
	if errors.Is(err, errNoWhatsApp) {
		s.mu.Lock()
		s.wa.running, s.wa.status, s.wa.chats, s.wa.replies = false, waStatus{}, nil, nil
		s.mu.Unlock()
		return nil
	}
	if err != nil {
		return err
	}
	var chats struct {
		Chats []waChat `json:"chats"`
	}
	if err := waCall(ctx, "chats.list", map[string]any{"limit": 100}, &chats); err != nil {
		return err
	}
	replies, err := waAwaiting(ctx)
	if err != nil {
		return err
	}
	var ts struct {
		Ready   bool     `json:"ready"`
		Missing []string `json:"missing"`
	}
	if waCall(ctx, "transcribe.status", nil, &ts) != nil {
		// A daemon from before transcribing: it says nothing of it.
		ts.Missing = []string{"a WhatsApp that transcribes: update WhatsApp from the Plugins screen, then restart it"}
	}
	avatars := waAvatars(ctx, chats.Chats)
	s.mu.Lock()
	s.wa.transcribeReady, s.wa.transcribeMissing = ts.Ready, ts.Missing
	s.wa.running, s.wa.status, s.wa.chats, s.wa.replies = true, st, chats.Chats, replies
	s.wa.avatars = avatars
	open := s.wa.open
	s.mu.Unlock()
	if open != nil {
		return s.readChat(ctx, open.JID)
	}
	return nil
}

func (s *Session) readChat(ctx context.Context, chat string) error {
	var res struct {
		Chat     waChat      `json:"chat"`
		Messages []waMessage `json:"messages"`
	}
	if err := waCall(ctx, "messages.read", map[string]any{"chat": chat, "limit": 200}, &res); err != nil {
		return err
	}
	s.mu.Lock()
	s.wa.open, s.wa.messages = &res.Chat, res.Messages
	s.mu.Unlock()
	return nil
}

// pollWhatsApp reads the tab again every few seconds while it is open, and
// stops when it is not: one poller at a time.
func (s *Session) pollWhatsApp(every time.Duration) {
	if !s.wa.polling.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.wa.polling.Store(false)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-t.C:
			}
			s.mu.Lock()
			open, confirming := s.dock.tab == "whatsapp" || s.panel == panelWhatsApp, s.wa.confirm != nil
			s.mu.Unlock()
			if !open {
				return
			}
			// While the owner reads a reply to approve, the list under it is
			// left as it is.
			if confirming {
				continue
			}
			if err := s.loadWhatsApp(); err == nil {
				s.stateChanged()
			}
		}
	}()
}

// WhatsAppAction is one thing the tab asks for.
type WhatsAppAction struct {
	Do    string `json:"do"`
	Chat  string `json:"chat"`
	Query string `json:"query"`
	ID    int64  `json:"id"`
	Text  string `json:"text"`
	// Accept is the owner having accepted the link's warning in the tab,
	// and Phone the number to link by code instead of a QR code.
	Accept bool   `json:"accept"`
	Phone  string `json:"phone"`
	// Message is a message's id: the voice message to transcribe.
	Message string `json:"message"`
}

// WhatsApp does what the tab asks.
func (s *Session) WhatsApp(a WhatsAppAction) error {
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	var err error
	say := ""
	switch a.Do {
	case "refresh":
		err = s.loadWhatsApp()
	case "start":
		// tend whatsapp status starts the daemon when none answers, as
		// every command of it does.
		s.setWABusy(true)
		out, xerr := exec.CommandContext(ctx, s.tendPath, "whatsapp", "status").CombinedOutput()
		s.setWABusy(false)
		if xerr != nil {
			err = fmt.Errorf("tend whatsapp status: %v: %s", xerr, firstLine(string(out)))
		} else {
			err = s.loadWhatsApp()
		}
	case "link":
		err = s.startWALink(a.Phone, a.Accept)
	case "link-cancel":
		s.stopWALink()
	case "link-terminal":
		// The terminal's way, still there for a pane wide enough for it.
		err = s.openLinkTab()
	case "chat":
		s.mu.Lock()
		s.wa.focus = ""
		s.mu.Unlock()
		err = s.readChat(ctx, a.Chat)
	case "find":
		err = s.findChats(ctx, strings.TrimSpace(a.Query))
	case "back":
		s.mu.Lock()
		s.wa.open, s.wa.messages, s.wa.focus = nil, nil, ""
		s.mu.Unlock()
	case "search":
		if a.Query == "" {
			s.mu.Lock()
			s.wa.query, s.wa.results = "", nil
			s.mu.Unlock()
			break
		}
		var res struct {
			Messages []waMessage `json:"messages"`
		}
		err = waCall(ctx, "messages.search", map[string]any{"query": a.Query, "limit": 50}, &res)
		if err == nil {
			s.mu.Lock()
			s.wa.query, s.wa.results = a.Query, res.Messages
			s.mu.Unlock()
		}
	case "confirm":
		// The reply is read from the daemon again, not taken from the list
		// the window has: what the owner is shown is what will be sent.
		var replies []waReply
		replies, err = waAwaiting(ctx)
		if err == nil {
			err = fmt.Errorf("reply %d is no longer waiting for you", a.ID)
			for _, r := range replies {
				if r.ID == a.ID {
					r := r
					s.mu.Lock()
					s.wa.confirm = &r
					s.mu.Unlock()
					err = nil
				}
			}
		}
	case "cancel":
		s.mu.Lock()
		shown := s.wa.confirm
		s.wa.confirm = nil
		s.mu.Unlock()
		// A message the owner wrote and then did not send is not left
		// among the replies waiting: it is turned down, as one of an
		// agent's is not — that one stays for the owner to decide.
		if shown != nil && shown.By == ownerBy {
			_ = waCall(ctx, "replies.reject", map[string]any{"id": shown.ID, "reason": "not sent"}, nil)
			err = s.loadWhatsApp()
		}
	case "label":
		err = s.labelWhatsApp(ctx, a.Chat, a.Text)
	case "transcribe":
		s.transcribeWhatsApp(a.Chat, a.Message)
	case "open-media":
		s.openWhatsAppMedia(a.Chat, a.Message)
	case "reimport":
		s.reimportWhatsApp(a.Chat)
	case "transcribe-setup":
		s.setupTranscribing()
	case "write":
		err = s.writeWhatsApp(ctx, a.Chat, a.Text)
	case "unlink":
		say, err = s.unlinkWhatsApp(ctx)
	case "approve":
		say, err = s.approveWhatsApp(ctx, a.ID)
	case "reject":
		err = waCall(ctx, "replies.reject", map[string]any{"id": a.ID, "reason": a.Text}, nil)
		if err == nil {
			say = fmt.Sprintf("reply %d rejected: it will not be sent", a.ID)
			err = s.loadWhatsApp()
		}
	default:
		return fmt.Errorf("the WhatsApp tab asked for %q", a.Do)
	}
	if say != "" && s.Status != nil {
		s.Status(say)
	}
	s.stateChanged()
	return err
}

// approveWhatsApp sends the reply the owner confirmed. Only the reply shown
// in the confirmation is sent, and only once: a second press, or an id
// that is not the one shown, sends nothing.
func (s *Session) approveWhatsApp(ctx context.Context, id int64) (string, error) {
	s.mu.Lock()
	shown := s.wa.confirm
	if shown == nil || shown.ID != id {
		s.mu.Unlock()
		return "", fmt.Errorf("reply %d was not the one shown to you: nothing was sent", id)
	}
	s.wa.confirm = nil
	s.wa.busy = true
	s.mu.Unlock()
	s.stateChanged()
	var res struct {
		Reply waReply `json:"reply"`
	}
	err := waCall(ctx, "replies.approve", map[string]any{"id": id}, &res)
	s.setWABusy(false)
	if lerr := s.loadWhatsApp(); err == nil {
		err = lerr
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sent to %s", waReplyRow(*shown).ChatName), nil
}

func (s *Session) setWABusy(busy bool) {
	s.mu.Lock()
	s.wa.busy = busy
	s.mu.Unlock()
	s.stateChanged()
}

// openLinkTab opens `tend whatsapp link` in a new tab of the space shown:
// linking shows a QR code to scan, which needs a terminal, and is the
// owner's to do — it is never done behind their back.
func (s *Session) openLinkTab() error {
	s.mu.Lock()
	c, ws, tend := s.client, s.workspace, s.tendPath
	s.mu.Unlock()
	if ws == 0 {
		if err := s.ensurePane(); err != nil {
			return err
		}
		s.mu.Lock()
		ws = s.workspace
		s.mu.Unlock()
	}
	if tend == "" {
		tend = "tend"
	}
	spec := proto.PaneSpec{Command: []string{"/bin/sh", "-c", resumeScript, "tend-whatsapp", tend, "whatsapp", "link"}}
	tab, _, err := c.NewTab(ws, "WhatsApp link", spec)
	if err != nil {
		return err
	}
	return s.ShowTab(tab)
}

func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}

// waLayout lays a message out as a messenger does: the day above the
// first message of each day, its time alone in its bubble, and one
// person's messages in a run — the same sender, within a few minutes —
// carrying their name once. Every bubble had its sender and its full date
// over it, which the owner found hard to read.
func waLayout(r *WAMessageRow, m waMessage, prev *waMessage, now time.Time) {
	at := m.At.Local()
	r.Time = at.Format("15:04")
	r.Day = waDay(at, now)
	r.DayBreak = prev == nil || waDay(prev.At.Local(), now) != r.Day
	r.First = r.DayBreak || prev.FromMe != m.FromMe || prev.Sender != m.Sender || m.At.Sub(prev.At) > 5*time.Minute
	r.CanOpen = m.Media && m.Kind != "audio"
	r.Caption = waCaption(m.Kind, m.Text)
}

// waCaption is a media message's caption, out of the placeholder the store
// keeps for it (whatsapp/internal/wa/content.go): "[image] the panel",
// "[document nota.pdf] see this", "[audio, 42s]".
func waCaption(kind, text string) string {
	if !strings.HasPrefix(text, "[") {
		return ""
	}
	end := strings.Index(text, "]")
	if end < 0 {
		return ""
	}
	inside, after := text[1:end], strings.TrimSpace(text[end+1:])
	switch kind {
	case "audio", "video":
		var secs int
		if _, err := fmt.Sscanf(strings.TrimPrefix(inside, kind+", "), "%ds", &secs); err == nil && secs > 0 {
			length := fmt.Sprintf("%d:%02d", secs/60, secs%60)
			if after != "" {
				return length + " · " + after
			}
			return length
		}
	case "document":
		if name := strings.TrimSpace(strings.TrimPrefix(inside, "document")); name != "" {
			if after != "" {
				return name + " · " + after
			}
			return name
		}
	}
	return after
}

// waDay is a day as a chat says it: today, yesterday, a weekday this week,
// else its date.
func waDay(t, now time.Time) string {
	y, mo, d := now.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	switch days := int(today.Sub(day).Hours() / 24); {
	case days == 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days > 1 && days < 7:
		return t.Format("Monday")
	case t.Year() == now.Year():
		return t.Format("2 January")
	}
	return t.Format("2 January 2006")
}

// waWhen is a chat's last message's time as a messenger's list says it:
// the time today, Yesterday, the weekday this week, else the date.
func waWhen(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.In(now.Location())
	switch day := waDay(t, now); day {
	case "Today":
		return t.Format("15:04")
	case "Yesterday":
		return day
	}
	y, mo, d := now.Date()
	if days := int(time.Date(y, mo, d, 0, 0, 0, 0, now.Location()).Sub(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())).Hours() / 24); days < 7 {
		return t.Format("Mon")
	}
	if t.Year() == now.Year() {
		return t.Format("02/01")
	}
	return t.Format("02/01/06")
}

// waPreview is a chat's last message for its line in the list: media said
// with an icon and a word ("🎤 Voice message 0:42", "📷 Photo · its
// caption", "📄 relatorio.pdf") rather than the daemon's "[audio, 42s]",
// keeping a group's "Name: " before it.
func waPreview(text string) string {
	who, body := "", text
	if i := strings.Index(text, ": ["); i > 0 && !strings.Contains(text[:i], "[") {
		who, body = text[:i+2], text[i+2:]
	}
	if !strings.HasPrefix(body, "[") {
		return text
	}
	end := strings.Index(body, "]")
	if end < 0 {
		return text
	}
	inside := body[1:end]
	kind := strings.Fields(strings.ReplaceAll(inside, ",", " "))
	if len(kind) == 0 {
		return text
	}
	icon, word := "", ""
	switch kind[0] {
	case "audio":
		icon, word = "🎤", "Voice message"
	case "image":
		icon, word = "📷", "Photo"
	case "video":
		icon, word = "🎬", "Video"
	case "document":
		icon, word = "📄", "Document"
	case "sticker":
		icon, word = "🙂", "Sticker"
	default:
		return text
	}
	// A document is said by its name, a photo by its caption when it has
	// one; a voice message or a video keeps its word and adds its length.
	if c := waCaption(kind[0], body); c != "" {
		switch kind[0] {
		case "document", "image", "sticker":
			word = c
		default:
			word += " " + c
		}
	}
	return who + icon + " " + word
}

// waInitials is a name's first letters, two at most, for an avatar; a
// number gets none, and its avatar a person's outline.
func waInitials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		r := []rune(w)
		if len(r) == 0 || !unicode.IsLetter(r[0]) {
			continue
		}
		out = append(out, unicode.ToUpper(r[0]))
		if len(out) == 2 {
			break
		}
	}
	return string(out)
}

// panelWhatsApp is the WhatsApp screen: the dock's tab drawn large, as a
// messenger's window — the chats on the left, the one open on the right.
// The owner found the tab, a column at the window's edge, cramped to read
// a conversation in. The tab stays, for a glance.
const panelWhatsApp = "whatsapp"

// OpenWhatsApp opens the WhatsApp screen and reads the chats, then keeps
// them read while it is open.
func (s *Session) OpenWhatsApp() {
	s.mu.Lock()
	s.panel = panelWhatsApp
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		if err := s.loadWhatsApp(); err != nil {
			s.say(err.Error())
		}
		s.stateChanged()
		s.pollWhatsApp(whatsAppPoll)
	}()
}

// findChats looks for a contact among every chat kept, by name or number,
// as the WhatsApp screen's search box is typed in. An answer to a search
// typed past is dropped: the box has moved on.
func (s *Session) findChats(ctx context.Context, query string) error {
	s.mu.Lock()
	s.wa.find = query
	if query == "" {
		s.wa.found = nil
	}
	s.mu.Unlock()
	if query == "" {
		return nil
	}
	var res struct {
		Chats []waChat `json:"chats"`
	}
	if err := waCall(ctx, "chats.list", map[string]any{"query": query, "limit": 50}, &res); err != nil {
		return err
	}
	s.mu.Lock()
	if s.wa.find == query {
		s.wa.found = res.Chats
	}
	s.mu.Unlock()
	return nil
}

// whatsAppInstalled is whether `tend whatsapp` would find tend-whatsapp,
// looked for as cmd/tend's findWhatsApp looks: the store's, beside the
// tend the window runs, or on PATH.
func (s *Session) whatsAppInstalled() bool {
	const name = "tend-whatsapp"
	var places []string
	if p := addons.Path("whatsapp", name); p != "" {
		places = append(places, p)
	}
	if s.tendPath != "" {
		tend := s.tendPath
		if real, err := filepath.EvalSymlinks(tend); err == nil {
			tend = real
		}
		places = append(places, filepath.Join(filepath.Dir(tend), name))
	}
	for _, p := range places {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return true
		}
	}
	_, err := exec.LookPath(name)
	return err == nil
}

// whatsAppSetUp is whether this machine was using WhatsApp: tend-whatsapp's
// state (its linked device, its chats) is there, or an agent has a server
// called whatsapp. Either survives the tend-whatsapp package's removal.
func whatsAppSetUp() bool {
	if dir, err := transport.StateDir(); err == nil {
		if _, err := os.Stat(filepath.Join(dir, "whatsapp", "device.db")); err == nil {
			return true
		}
	}
	agents, err := pluginAgents()
	if err != nil {
		return false
	}
	for _, e := range agents.List().Entries {
		if mcp.Key(e.Name) == mcp.Key("whatsapp") {
			return true
		}
	}
	return false
}

// whatsAppNoteFile marks that WhatsAppNote has been said on this machine.
func whatsAppNoteFile() (string, error) {
	dir, err := addons.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".whatsapp-not-installed-said"), nil
}

// WhatsAppNote is what the window says once, at a start, when WhatsApp was
// set up here but tend-whatsapp is no longer found: an upgrade from
// v0.22.0 removes the tend-whatsapp package (the new one replaces it), and
// the link, the chats and the agents' entries are all still there with
// nothing to run them. Said once on this machine, not at every start: a
// person who took WhatsApp out on purpose is not reminded of it each day.
// It reads the agents' files, so it runs off the window's thread.
func (s *Session) WhatsAppNote() string {
	mark, err := whatsAppNoteFile()
	if err != nil {
		return ""
	}
	if _, err := os.Stat(mark); err == nil {
		return ""
	}
	if s.whatsAppInstalled() || !whatsAppSetUp() {
		return ""
	}
	_ = os.MkdirAll(filepath.Dir(mark), 0o755)
	_ = os.WriteFile(mark, nil, 0o644)
	return "WhatsApp is set up but not installed; install it from Plugins"
}
