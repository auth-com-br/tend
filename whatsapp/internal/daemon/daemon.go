package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// Conn is the WhatsApp connection, behind an interface so that everything
// above it — the rule, the socket, the tools — is tested without a network
// and without a phone.
type Conn interface {
	// Status is whether a number is linked and the connection is up.
	Status() ConnStatus
	// Send sends text to chat, as a reply to quoted when it is not nil, and
	// returns WhatsApp's id for the message.
	Send(ctx context.Context, chat, text string, quoted *store.Message) (string, error)
	// Link pairs a number, reporting each code to show, until it is linked
	// or ctx ends. With a phone number it is the pairing-code flow (a code
	// typed on the phone) instead of the QR code.
	Link(ctx context.Context, phone string, report func(LinkEvent) error) (jid string, err error)
	// Unlink removes this device from the number and forgets its keys.
	Unlink(ctx context.Context) error
	// DownloadMedia is a message's media — an audio's sound, an image, a
	// document — from what was kept of it.
	DownloadMedia(ctx context.Context, m store.Media) ([]byte, error)
}

// GroupInfoer is a connection that reads a group's settings from WhatsApp
// (wa.Conn): whether only its admins send, and whether the number is one.
// Apart from Conn so a stand-in that has no groups need not have it.
type GroupInfoer interface {
	GroupInfo(ctx context.Context, jid string) (GroupInfo, error)
}

// GroupInfo is a group as WhatsApp says it is now.
type GroupInfo struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
	// AdminsOnly is a group where only its admins send messages
	// (WhatsApp's announcement groups), and Admin that the number is one.
	AdminsOnly bool `json:"admins_only"`
	Admin      bool `json:"admin"`
	Members    int  `json:"members"`
}

// CanSend is whether a message from the number would be taken.
func (g GroupInfo) CanSend() bool { return !g.AdminsOnly || g.Admin }

// ErrNoSuchGroup is a group WhatsApp says does not exist, or that the number
// is no longer in.
var ErrNoSuchGroup = errors.New("WhatsApp says the group does not exist, or this number is not in it")

// ErrAdminsOnly is a message proposed to a group where only its admins send.
var ErrAdminsOnly = errors.New("only the group's admins send messages there, and this number is not one")

// Transcriber turns a voice message into words (internal/transcribe).
type Transcriber interface {
	Transcribe(ctx context.Context, audio []byte) (string, error)
	// Missing is what is not set up yet, in words the owner can act on.
	Missing() []string
}

// ConnStatus is what Status says.
type ConnStatus struct {
	Linked    bool   `json:"linked"`
	Connected bool   `json:"connected"`
	JID       string `json:"jid,omitempty"`
	Name      string `json:"name,omitempty"`
}

// Daemon answers on the socket.
type Daemon struct {
	Store *store.Store
	Conn  Conn
	// Notify, when set, tells the owner a reply is waiting for them: the
	// tend session's notification, the way a blocked agent is announced.
	Notify func(title, body string)
	// Forget erases what is kept besides the store (nothing, in tests).
	Forget func() error
	// Transcriber transcribes voice messages when asked; nil is none.
	Transcriber Transcriber
	// MediaDir is where media downloaded for the agents is kept (the
	// owner's alone, erased with the rest when the number is unlinked);
	// "" downloads nothing.
	MediaDir string
	// AvatarDir is where chats' profile pictures are kept (avatars.go);
	// "" keeps none and answers avatars.get with nothing.
	AvatarDir string

	avatarsOnce sync.Once
	avatars     *avatars

	// reimporting is held while a chat is reimported (reimport.go): the
	// phone's answers name no request, so one at a time.
	reimporting sync.Mutex

	stopOnce sync.Once
	stopped  chan struct{}
}

// ErrNotConnected is an approval while WhatsApp is not connected: the reply
// stays pending rather than becoming a failed send.
var ErrNotConnected = errors.New("WhatsApp is not connected; the reply stays pending")

// ErrChatNamed is an agent asking to name a chat that has a name already:
// the name is the phone's or the owner's, and only the owner changes it.
var ErrChatNamed = errors.New("the chat has a name already; only the owner renames it, in tend-desktop")

// New is a daemon on a store and a connection.
func New(s *store.Store, c Conn) *Daemon {
	return &Daemon{Store: s, Conn: c, stopped: make(chan struct{})}
}

// avatarCache is the profile pictures' cache, nil when there is none to keep:
// no directory, or a connection that cannot read pictures (a test's).
func (d *Daemon) avatarCache() *avatars {
	d.avatarsOnce.Do(func() {
		if f, ok := d.Conn.(AvatarFetcher); ok && d.AvatarDir != "" {
			d.avatars = newAvatars(d.AvatarDir, f)
		}
	})
	return d.avatars
}

// RunAvatars fetches the pictures asked for, one at a time, until ctx ends.
func (d *Daemon) RunAvatars(ctx context.Context) {
	if a := d.avatarCache(); a != nil {
		a.run(ctx)
	}
}

// Stopped is closed when a client asked the daemon to stop.
func (d *Daemon) Stopped() <-chan struct{} { return d.stopped }

// Serve answers every connection on ln until it is closed.
func (d *Daemon) Serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-d.stopped:
				return nil
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go d.serveConn(conn)
	}
}

func (d *Daemon) serveConn(conn net.Conn) {
	defer conn.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The connection is read apart from the calls, so that a caller who
	// hangs up is seen at once and what it asked for is given up. Read only
	// between calls, a link whose caller had gone — a window closed, a
	// terminal tab shut, "give up" pressed — went on until the next code
	// was due, up to a minute, refusing every other link meanwhile ("a link
	// is already in progress"); the owner's daemon was found refusing them
	// all, its last caller long gone.
	lines := make(chan []byte)
	go func() {
		defer cancel()
		defer close(lines)
		r := bufio.NewReaderSize(conn, 1<<20)
		for {
			line, err := r.ReadBytes('\n')
			if len(strings.TrimSpace(string(line))) > 0 {
				select {
				case lines <- line:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	var mu sync.Mutex
	enc := json.NewEncoder(conn)
	write := func(resp Response) error {
		mu.Lock()
		defer mu.Unlock()
		return enc.Encode(resp)
	}
	for line := range lines {
		var req Request
		if jerr := json.Unmarshal(line, &req); jerr != nil {
			_ = write(Response{Error: &ErrorBody{"parse_error", jerr.Error()}})
			continue
		}
		result, herr := d.Handle(ctx, req, func(ev LinkEvent) error {
			return write(Response{ID: req.ID, Event: &ev})
		})
		resp := Response{ID: req.ID, Result: result}
		if herr != nil {
			resp = Response{ID: req.ID, Error: errorBody(herr)}
		}
		if write(resp) != nil {
			return
		}
	}
}

func errorBody(err error) *ErrorBody {
	code := "error"
	switch {
	case errors.Is(err, store.ErrNoSuchChat):
		code = "no_such_chat"
	case errors.Is(err, store.ErrAmbiguousChat):
		code = "ambiguous_chat"
	case errors.Is(err, store.ErrNoSuchReply):
		code = "no_such_reply"
	case errors.Is(err, store.ErrNoSuchMessage):
		code = "no_such_message"
	case errors.Is(err, store.ErrDecided):
		code = "decided"
	case errors.Is(err, ErrNotConnected):
		code = "not_connected"
	case errors.Is(err, errUnknownMethod):
		code = "unknown_method"
	}
	return &ErrorBody{Code: code, Message: err.Error()}
}

var errUnknownMethod = errors.New("unknown method")

// Params of the methods.
type (
	ChatsParams struct {
		Limit int `json:"limit,omitempty"`
		// Query finds chats by name or number instead (FindChats): the
		// window's search for a contact among every chat kept, not only
		// the latest it lists.
		Query string `json:"query,omitempty"`
	}
	ChatParams struct {
		Chat string `json:"chat"`
	}
	// MessageParams is one message: its chat (JID, number or name) and id.
	MessageParams struct {
		Chat string `json:"chat"`
		ID   string `json:"id"`
	}
	// TranscriptResult is a voice message's words.
	TranscriptResult struct {
		Chat string `json:"chat"`
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	// MediaResult is a message's media, downloaded to a file.
	MediaResult struct {
		Chat     string `json:"chat"`
		ID       string `json:"id"`
		Kind     string `json:"kind"`
		Mimetype string `json:"mimetype"`
		FileName string `json:"file_name,omitempty"`
		Path     string `json:"path"`
		Size     int64  `json:"size"`
		// At is when the message was sent: what a copy is named by.
		At time.Time `json:"at,omitzero"`
	}
	// TranscribeStatus is whether transcribing is set up, and what is not.
	TranscribeStatus struct {
		Ready   bool     `json:"ready"`
		Missing []string `json:"missing,omitempty"`
	}
	// LabelParams is the owner's name for a chat; "" takes it away.
	LabelParams struct {
		Chat string `json:"chat"`
		Name string `json:"name"`
		// OnlyUnnamed is an agent naming a chat: taken only for a chat
		// with no name at all — WhatsApp's, the phone's or the owner's —
		// so an agent never renames anybody; the owner can (the window).
		OnlyUnnamed bool `json:"only_unnamed,omitempty"`
	}
	ReadParams struct {
		Chat   string `json:"chat"`
		Limit  int    `json:"limit,omitempty"`
		Before string `json:"before,omitempty"`
	}
	SearchParams struct {
		Query string `json:"query"`
		Chat  string `json:"chat,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}
	ProposeParams struct {
		Chat   string `json:"chat"`
		Text   string `json:"text"`
		Quoted string `json:"quoted,omitempty"`
		By     string `json:"by,omitempty"`
	}
	RepliesParams struct {
		State string `json:"state,omitempty"`
	}
	DecideParams struct {
		ID     int64  `json:"id"`
		Reason string `json:"reason,omitempty"`
	}
	LinkParams struct {
		Phone string `json:"phone,omitempty"`
	}
	UnlinkParams struct {
		Forget bool `json:"forget,omitempty"`
	}
)

// Results of the methods that are more than one thing.
type (
	StatusResult struct {
		ConnStatus
		Chats    int `json:"chats"`
		Messages int `json:"messages"`
		Pending  int `json:"pending"`
	}
	ChatsResult struct {
		Chats []store.Chat `json:"chats"`
	}
	ChatResult struct {
		Chat store.Chat `json:"chat"`
	}
	ReadResult struct {
		Chat     store.Chat      `json:"chat"`
		Messages []store.Message `json:"messages"`
	}
	MessagesResult struct {
		Messages []store.Message `json:"messages"`
	}
	ReplyResult struct {
		Reply store.Reply `json:"reply"`
	}
	RepliesResult struct {
		Replies []store.Reply `json:"replies"`
	}
	LinkResult struct {
		JID string `json:"jid"`
	}
)

// Handle answers one request; emit carries link's events.
func (d *Daemon) Handle(ctx context.Context, req Request, emit func(LinkEvent) error) (any, error) {
	decode := func(v any) error {
		if len(req.Params) == 0 {
			return nil
		}
		if err := json.Unmarshal(req.Params, v); err != nil {
			return fmt.Errorf("%s: invalid params: %w", req.Method, err)
		}
		return nil
	}
	switch req.Method {
	case "status":
		chats, messages, pending, err := d.Store.Counts(ctx)
		if err != nil {
			return nil, err
		}
		return StatusResult{ConnStatus: d.Conn.Status(), Chats: chats, Messages: messages, Pending: pending}, nil
	case "chats.list":
		var p ChatsParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		if strings.TrimSpace(p.Query) != "" {
			chats, err := d.Store.FindChats(ctx, p.Query, p.Limit)
			return ChatsResult{Chats: nonNil(chats)}, err
		}
		chats, err := d.Store.Chats(ctx, p.Limit)
		return ChatsResult{Chats: nonNil(chats)}, err
	case "chats.resolve":
		var p ChatParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		c, err := d.Store.ResolveChat(ctx, p.Chat)
		return ChatResult{Chat: c}, err
	case "chats.label":
		// The owner's name for a chat, over WhatsApp's: tend-desktop's
		// chat view names one the phone has no contact for. Only a chat's
		// JID is taken, not a name or a number an agent might give, which
		// could name the wrong customer. An agent (name_chat) names only a
		// chat with no name at all (OnlyUnnamed): the owner renames.
		var p LabelParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		if !strings.Contains(p.Chat, "@") {
			return nil, fmt.Errorf("%w: a chat's JID, please", store.ErrNoSuchChat)
		}
		if p.OnlyUnnamed {
			// The owner asked that agents name the chats that are only a
			// number — a customer the phone has no contact for — from what
			// the conversation says. A name, one line, not a blank: an
			// agent names, it does not unname.
			name := strings.TrimSpace(p.Name)
			if name == "" || strings.ContainsAny(name, "\n\r@") || len([]rune(name)) > 60 {
				return nil, errors.New("a name is one line of at most 60 characters, with no @")
			}
			c, err := d.Store.ResolveChat(ctx, p.Chat)
			if err != nil {
				return nil, err
			}
			if c.Name != "" {
				return nil, fmt.Errorf("%w: it is %q", ErrChatNamed, c.Name)
			}
			p.Name = name
		}
		if err := d.Store.LabelChat(ctx, p.Chat, p.Name); err != nil {
			return nil, err
		}
		c, err := d.Store.ResolveChat(ctx, p.Chat)
		return ChatResult{Chat: c}, err
	case "audio.transcribe":
		// A voice message's words, when somebody asks — the owner in the
		// window, an agent reading the chat — never for every message that
		// arrives: the owner's laptop must not be kept busy by it. Kept, so
		// it is transcribed once.
		var p MessageParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		return d.transcribe(ctx, p.Chat, p.ID)
	case "media.download":
		// A message's media as a file the agent can open — an image it
		// looks at, a PDF it reads — when an agent asks for it.
		var p MessageParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		return d.download(ctx, p.Chat, p.ID)
	case "chats.reimport":
		// The owner's: a chat asked of the phone again, so that its old
		// media can be downloaded (reimport.go).
		var p ReimportParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		return d.reimport(ctx, p)
	case "media.fetch":
		// Every photo (or video, document…) of a chat, downloaded.
		var p FetchParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		return d.fetch(ctx, p)
	case "transcribe.status":
		var missing []string
		if d.Transcriber == nil {
			missing = []string{"this daemon does not transcribe"}
		} else {
			missing = d.Transcriber.Missing()
		}
		return TranscribeStatus{Ready: len(missing) == 0, Missing: missing}, nil
	case "messages.read":
		var p ReadParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		c, err := d.Store.ResolveChat(ctx, p.Chat)
		if err != nil {
			return nil, err
		}
		msgs, err := d.Store.Messages(ctx, c.JID, p.Limit, p.Before)
		return ReadResult{Chat: c, Messages: nonNil(msgs)}, err
	case "messages.search":
		var p SearchParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		chat := ""
		if p.Chat != "" {
			c, err := d.Store.ResolveChat(ctx, p.Chat)
			if err != nil {
				return nil, err
			}
			chat = c.JID
		}
		msgs, err := d.Store.Search(ctx, p.Query, chat, p.Limit)
		return MessagesResult{Messages: nonNil(msgs)}, err
	case "groups.info":
		// A group's settings, asked of WhatsApp: whether it takes a message
		// from this number. The owner found four of twelve announcements
		// refused with "server returned error 420" and nothing more.
		var p ChatParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		c, err := d.Store.ResolveChat(ctx, p.Chat)
		if err != nil {
			return nil, err
		}
		info, err := d.groupInfo(ctx, c.JID)
		return GroupResult{Group: info}, err
	case "replies.propose":
		var p ProposeParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		return d.propose(ctx, p)
	case "replies.list":
		var p RepliesParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		replies, err := d.Store.Replies(ctx, p.State)
		return RepliesResult{Replies: nonNil(replies)}, err
	case "replies.approve":
		var p DecideParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		r, err := d.approve(ctx, p.ID)
		return ReplyResult{Reply: r}, err
	case "replies.reject":
		var p DecideParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		r, err := d.Store.Reject(ctx, p.ID, p.Reason)
		return ReplyResult{Reply: r}, err
	case "link":
		var p LinkParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		jid, err := d.Conn.Link(ctx, p.Phone, emit)
		return LinkResult{JID: jid}, err
	case "unlink":
		var p UnlinkParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		if err := d.Conn.Unlink(ctx); err != nil {
			return nil, err
		}
		// What was kept goes with the number, always: p.Forget is still
		// read from older callers, and no longer decides anything.
		if err := d.ForgetAll(ctx); err != nil {
			return nil, err
		}
		return struct{}{}, nil
	case "avatars.get":
		var p AvatarsParams
		if err := decode(&p); err != nil {
			return nil, err
		}
		if a := d.avatarCache(); a != nil {
			return a.get(p.Chats), nil
		}
		return AvatarsResult{Avatars: map[string]string{}}, nil
	case "stop":
		d.stopOnce.Do(func() { close(d.stopped) })
		return struct{}{}, nil
	}
	return nil, fmt.Errorf("%w: %s", errUnknownMethod, req.Method)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func (d *Daemon) propose(ctx context.Context, p ProposeParams) (any, error) {
	c, err := d.Store.ResolveChat(ctx, p.Chat)
	if err != nil {
		return nil, err
	}
	// A group that would refuse it is said now, not when the owner
	// approves and WhatsApp answers 420. Only a definite answer refuses: a
	// group not read (offline, a slow server) is proposed as before.
	if strings.HasSuffix(c.JID, "@g.us") {
		info, err := d.groupInfo(ctx, c.JID)
		switch {
		case errors.Is(err, ErrNoSuchGroup):
			return nil, err
		case err == nil && !info.CanSend():
			return nil, fmt.Errorf("%w (%s)", ErrAdminsOnly, info.Name)
		}
	}
	r, err := d.Store.Propose(ctx, c.JID, p.Text, p.Quoted, p.By)
	if err != nil {
		return nil, err
	}
	if d.Notify != nil {
		name := c.Name
		if name == "" {
			name = c.JID
		}
		d.Notify("WhatsApp: a reply to "+name+" waits for you",
			fmt.Sprintf("%s — tend whatsapp approve %d, or reject %d", excerpt(r.Text, 80), r.ID, r.ID))
	}
	return ReplyResult{Reply: r}, nil
}

func excerpt(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// approve sends a reply the owner approved, once.
func (d *Daemon) approve(ctx context.Context, id int64) (store.Reply, error) {
	// Checked before the reply leaves pending: an approval while offline
	// would otherwise become a failed send, and the owner would be asked to
	// look in the chat for a message that cannot have gone.
	if !d.Conn.Status().Connected {
		r, err := d.Store.Reply(ctx, id)
		if err != nil {
			return r, err
		}
		return r, ErrNotConnected
	}
	r, err := d.Store.StartSending(ctx, id)
	if err != nil {
		return r, err
	}
	var quoted *store.Message
	if r.Quoted != "" {
		if m, err := d.Store.Message(ctx, r.Chat, r.Quoted); err == nil {
			quoted = &m
		}
	}
	// The send is given its own time, not the caller's: a client that hangs
	// up mid-send must not leave a message half-decided.
	sendCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
	sentID, sendErr := d.Conn.Send(sendCtx, r.Chat, r.Text, quoted)
	cancel()
	r, err = d.Store.FinishSending(context.Background(), id, sentID, sendErr)
	if err != nil {
		return r, err
	}
	if sendErr != nil {
		return r, fmt.Errorf("sending reply %d: %w", id, sendErr)
	}
	// The sent message is in the chat now; WhatsApp echoes it back too, and
	// the store keeps one copy by its id.
	status := d.Conn.Status()
	_ = d.Store.PutMessages(context.Background(), store.Message{
		Chat: r.Chat, ID: sentID, Sender: status.JID, FromMe: true, At: time.Now(), Kind: "text", Text: r.Text,
	})
	return r, nil
}

// ForgetAll erases everything kept of the number: the conversations, the
// names, the replies, and what the daemon keeps besides (its log). It is
// what unlinking does, always, and what the phone removing this device
// does: the conversations are the owner's customers', and kept here only to
// be read while the number is linked. Unlinking used to keep them unless
// asked (-forget); the owner said they must go with it.
func (d *Daemon) ForgetAll(ctx context.Context) error {
	if err := d.Store.Forget(ctx); err != nil {
		return err
	}
	if d.Forget != nil {
		return d.Forget()
	}
	return nil
}

// transcribe is a voice message's words: kept ones, or transcribed now.
func (d *Daemon) transcribe(ctx context.Context, chat, id string) (TranscriptResult, error) {
	c, err := d.Store.ResolveChat(ctx, chat)
	if err != nil {
		return TranscriptResult{}, err
	}
	m, err := d.Store.Message(ctx, c.JID, id)
	if err != nil {
		return TranscriptResult{}, err
	}
	if m.Kind != "audio" {
		return TranscriptResult{}, fmt.Errorf("message %s is %s, not audio", id, m.Kind)
	}
	if m.Transcript != "" {
		return TranscriptResult{Chat: c.JID, ID: id, Text: m.Transcript}, nil
	}
	if d.Transcriber == nil {
		return TranscriptResult{}, errors.New("this daemon does not transcribe")
	}
	media, err := d.Store.MediaOf(ctx, c.JID, id)
	if err != nil {
		return TranscriptResult{}, err
	}
	if media.Kind != "audio" {
		return TranscriptResult{}, fmt.Errorf("message %s is %s, not audio", id, media.Kind)
	}
	audio, err := d.Conn.DownloadMedia(ctx, media)
	if err != nil {
		return TranscriptResult{}, fmt.Errorf("downloading the audio: %w", err)
	}
	text, err := d.Transcriber.Transcribe(ctx, audio)
	if err != nil {
		return TranscriptResult{}, err
	}
	if text == "" {
		text = "(no words heard)"
	}
	if err := d.Store.PutTranscript(ctx, c.JID, id, text); err != nil {
		return TranscriptResult{}, err
	}
	return TranscriptResult{Chat: c.JID, ID: id, Text: text}, nil
}

// maxMedia is the largest a download may be: a video of an hour must not
// fill the owner's disk for an agent's curiosity.
const maxMedia = 100 << 20

// download is a message's media as a file: the one kept from before, or
// downloaded now.
func (d *Daemon) download(ctx context.Context, chat, id string) (MediaResult, error) {
	if d.MediaDir == "" {
		return MediaResult{}, errors.New("this daemon downloads no media")
	}
	c, err := d.Store.ResolveChat(ctx, chat)
	if err != nil {
		return MediaResult{}, err
	}
	msg, err := d.Store.Message(ctx, c.JID, id)
	if err != nil {
		return MediaResult{}, err
	}
	media, err := d.Store.MediaOf(ctx, c.JID, id)
	if err != nil {
		return MediaResult{}, err
	}
	if media.Length > maxMedia {
		return MediaResult{}, fmt.Errorf("it is %d MB; tend downloads up to %d MB", media.Length>>20, maxMedia>>20)
	}
	r := MediaResult{Chat: c.JID, ID: id, Kind: media.Kind, Mimetype: media.Mimetype, FileName: media.FileName, At: msg.At}
	dir := d.chatMediaDir(c.JID)
	r.Path = filepath.Join(dir, safeName(id)+mediaExt(media))
	if info, err := os.Stat(r.Path); err == nil {
		r.Size = info.Size()
		return r, nil
	}
	data, err := d.Conn.DownloadMedia(ctx, media)
	if errors.Is(err, ErrMediaExpired) {
		// An old media: the phone is asked to send it again, as WhatsApp
		// Web does when one is opened.
		data, err = d.retryDownload(ctx, media, msg)
	}
	if err != nil {
		return MediaResult{}, fmt.Errorf("downloading it: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return MediaResult{}, err
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return MediaResult{}, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return MediaResult{}, err
	}
	if err := tmp.Close(); err != nil {
		return MediaResult{}, err
	}
	if err := os.Rename(tmp.Name(), r.Path); err != nil {
		return MediaResult{}, err
	}
	r.Size = int64(len(data))
	return r, nil
}

// safeName is a name a file can have: what WhatsApp's ids and numbers are
// made of, anything else dropped, so no id reaches outside MediaDir.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

// mediaExt is the extension a downloaded file is given, so the agent and
// the programs it opens it with know what it is: a document's own, else
// the mimetype's.
func mediaExt(m store.Media) string {
	if ext := strings.ToLower(filepath.Ext(m.FileName)); ext != "" && len(ext) <= 8 && safeName(ext[1:]) == ext[1:] {
		return ext
	}
	mimetype, _, _ := strings.Cut(m.Mimetype, ";")
	switch strings.TrimSpace(mimetype) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "audio/ogg":
		return ".ogg"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4", "audio/aac":
		return ".m4a"
	case "video/mp4":
		return ".mp4"
	case "application/pdf":
		return ".pdf"
	}
	if m.Kind == "sticker" {
		return ".webp"
	}
	return ".bin"
}

// GroupResult is groups.info's answer.
type GroupResult struct {
	Group GroupInfo `json:"group"`
}

// groupInfo asks WhatsApp about a group, through a connection that can.
func (d *Daemon) groupInfo(ctx context.Context, jid string) (GroupInfo, error) {
	if !strings.HasSuffix(jid, "@g.us") {
		return GroupInfo{}, fmt.Errorf("%s is not a group", jid)
	}
	g, ok := d.Conn.(GroupInfoer)
	if !ok {
		return GroupInfo{}, errors.New("this daemon does not read groups")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return g.GroupInfo(ctx, jid)
}

// chatMediaDir is where a chat's downloaded media is kept.
func (d *Daemon) chatMediaDir(jid string) string {
	user, _, _ := strings.Cut(jid, "@")
	return filepath.Join(d.MediaDir, safeName(user))
}
