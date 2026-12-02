// Package wa is the one piece that talks to WhatsApp: whatsmeow
// (go.mau.fi/whatsmeow), linked to the owner's number as a companion
// device, the way WhatsApp Web is. It implements daemon.Conn, and writes
// what arrives — live messages and the history the phone syncs after
// linking — into the store.
//
// whatsmeow speaks WhatsApp Web's protocol without WhatsApp's consent; it is
// against WhatsApp's terms, and a number used through it can be banned. The
// owner chose it knowing so (docs/DESKTOP.md), and `tend whatsapp link` says
// it before pairing.
//
// Nothing here is exercised by the tests against WhatsApp itself: they have
// no phone to pair. What is tested is what it hands the store
// (content_test.go) and that its databases open with the pure-Go driver.
package wa

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	wastore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"

	"github.com/auth-com-br/tend/whatsapp/internal/daemon"
	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// DeviceFile is whatsmeow's database, beside the messages: the device's
// keys, the Signal sessions, the contacts the phone shares.
const DeviceFile = "device.db"

// Conn is the connection.
type Conn struct {
	container *sqlstore.Container
	store     *store.Store
	log       waLog.Logger
	// OnLoggedOut is told when the phone removed this device.
	OnLoggedOut func()

	mu     sync.Mutex
	client *whatsmeow.Client
	// linking is set while a link is in progress: there is one connection,
	// and a second link would replace the first one's websocket.
	linking bool

	// The requests waiting for the phone's answer (refetch.go): history by
	// chat, a media's new path by message id.
	waitMu       sync.Mutex
	historyWaits map[string]chan daemon.HistoryBatch
	retryWaits   map[string]chan *events.MediaRetry
}

var _ daemon.Conn = (*Conn)(nil)

// Open opens whatsmeow's database in dir and makes the client, unconnected.
func Open(ctx context.Context, dir string, st *store.Store, log waLog.Logger) (*Conn, error) {
	if log == nil {
		log = waLog.Noop
	}
	// What the phone lists under "Linked devices".
	wastore.SetOSInfo("tend", [3]uint32{1, 0, 0})
	path := filepath.Join(dir, DeviceFile)
	if err := store.CreatePrivate(path); err != nil {
		return nil, err
	}
	// "sqlite" is modernc's driver name; go.mau.fi/util/dbutil reads any
	// name starting with "sqlite" as the SQLite dialect, so whatsmeow's
	// sqlstore runs on it as it does on mattn's cgo driver ("sqlite3").
	container, err := sqlstore.New(ctx, "sqlite", store.DSN(path), log.Sub("store"))
	if err != nil {
		return nil, fmt.Errorf("whatsapp: opening %s: %w", path, err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		return nil, err
	}
	c := &Conn{container: container, store: st, log: log}
	c.client = c.newClient(device)
	return c, nil
}

func (c *Conn) newClient(device *wastore.Device) *whatsmeow.Client {
	cli := whatsmeow.NewClient(device, c.log.Sub("client"))
	cli.AddEventHandler(func(evt any) { c.handle(cli, evt) })
	return cli
}

func (c *Conn) current() *whatsmeow.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.client
}

// Start connects when a number is linked. Unlinked, it waits for Link.
func (c *Conn) Start() error {
	cli := c.current()
	if cli.Store.ID == nil {
		return nil
	}
	return cli.Connect()
}

// Close disconnects and closes the database.
func (c *Conn) Close() error {
	c.current().Disconnect()
	return c.container.Close()
}

// Status says whether a number is linked and the connection up.
func (c *Conn) Status() daemon.ConnStatus {
	cli := c.current()
	s := daemon.ConnStatus{Linked: cli.Store.ID != nil, Connected: cli.IsConnected() && cli.IsLoggedIn()}
	if cli.Store.ID != nil {
		s.JID = cli.Store.ID.ToNonAD().String()
		s.Name = cli.Store.PushName
	}
	return s
}

// Send sends a text message, quoting the message it answers.
func (c *Conn) Send(ctx context.Context, chat, text string, quoted *store.Message) (string, error) {
	to, err := types.ParseJID(chat)
	if err != nil {
		return "", fmt.Errorf("whatsapp: %q is not a chat: %w", chat, err)
	}
	msg := &waE2E.Message{Conversation: &text}
	if quoted != nil {
		ctxInfo := &waE2E.ContextInfo{
			StanzaID:      new(quoted.ID),
			Participant:   new(quoted.Sender),
			QuotedMessage: &waE2E.Message{Conversation: new(quoted.Text)},
		}
		msg = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &text, ContextInfo: ctxInfo}}
	}
	resp, err := c.current().SendMessage(ctx, to, msg)
	if err != nil {
		return "", explain(err)
	}
	return resp.ID, nil
}

// explain says what WhatsApp's bare codes mean, where it is known. 420 was
// four of the owner's twelve announcements to groups, three of them groups
// where only the admins post.
func explain(err error) error {
	if errors.Is(err, whatsmeow.ErrServerReturnedError) && strings.HasSuffix(err.Error(), " 420") {
		return fmt.Errorf("%w: WhatsApp refused the message — most often a group where only its admins send, "+
			"else a number sending too much too fast", err)
	}
	return err
}

// GroupInfo reads a group's settings from WhatsApp: whether only its admins
// send, and whether this number is one.
func (c *Conn) GroupInfo(ctx context.Context, jid string) (daemon.GroupInfo, error) {
	cli := c.current()
	if cli.Store.ID == nil {
		return daemon.GroupInfo{}, errors.New("no number is linked")
	}
	to, err := types.ParseJID(jid)
	if err != nil {
		return daemon.GroupInfo{}, fmt.Errorf("whatsapp: %q is not a chat: %w", jid, err)
	}
	g, err := cli.GetGroupInfo(ctx, to)
	if errors.Is(err, whatsmeow.ErrGroupNotFound) || errors.Is(err, whatsmeow.ErrNotInGroup) {
		return daemon.GroupInfo{}, fmt.Errorf("%w: %v", daemon.ErrNoSuchGroup, err)
	}
	if err != nil {
		return daemon.GroupInfo{}, err
	}
	info := daemon.GroupInfo{JID: jid, Name: g.Name, AdminsOnly: g.IsAnnounce, Members: len(g.Participants)}
	me, meLID := cli.Store.ID.User, cli.Store.LID.User
	for _, p := range g.Participants {
		if (p.IsAdmin || p.IsSuperAdmin) && (p.PhoneNumber.User == me || p.JID.User == me || (meLID != "" && (p.LID.User == meLID || p.JID.User == meLID))) {
			info.Admin = true
		}
	}
	return info, nil
}

// Link pairs the number: QR codes for the phone to scan, or, given a phone
// number, the code to type on it (WhatsApp → Linked devices → Link with
// phone number instead).
func (c *Conn) Link(ctx context.Context, phone string, report func(daemon.LinkEvent) error) (jid string, err error) {
	c.mu.Lock()
	cli := c.client
	if cli.Store.ID != nil {
		c.mu.Unlock()
		return "", errors.New("a number is already linked; unlink it first")
	}
	if c.linking {
		c.mu.Unlock()
		return "", errors.New("a link is already in progress")
	}
	c.linking = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.linking = false
		c.mu.Unlock()
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// A link that did not end linked leaves no half-open websocket behind,
	// and a device whatsmeow deleted on a failed pairing (it does, on a
	// PairError) is replaced: it would refuse to connect again.
	defer func() {
		if err == nil {
			return
		}
		cli.Disconnect()
		if cli.Store.Deleted {
			c.fresh()
		}
	}()
	qr, err := cli.GetQRChannel(ctx)
	if err != nil {
		return "", err
	}
	if err := cli.Connect(); err != nil {
		return "", err
	}
	if phone = digits(phone); phone != "" {
		// whatsmeow: the name must read "Browser (OS)", from a list the
		// server accepts.
		code, err := cli.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
		if err != nil {
			return "", err
		}
		if err := report(daemon.LinkEvent{Type: "pair_code", Code: code, Timeout: 160}); err != nil {
			return "", err
		}
	}
	for item := range qr {
		switch item.Event {
		case whatsmeow.QRChannelEventCode:
			if phone != "" {
				continue
			}
			if err := report(daemon.LinkEvent{Type: "code", Code: item.Code, Timeout: int(item.Timeout / time.Second)}); err != nil {
				// Whoever asked is gone: nobody is looking at the code.
				return "", err
			}
		case whatsmeow.QRChannelSuccess.Event:
			if cli.Store.ID == nil {
				return "", errors.New("whatsapp: paired, but no device id was kept")
			}
			return cli.Store.ID.ToNonAD().String(), nil
		case whatsmeow.QRChannelEventError:
			return "", fmt.Errorf("whatsapp: pairing failed: %w", item.Error)
		case whatsmeow.QRChannelTimeout.Event:
			return "", errors.New("whatsapp: the codes ran out before the phone linked; run link again")
		default:
			return "", fmt.Errorf("whatsapp: pairing ended: %s", item.Event)
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", errors.New("whatsapp: pairing ended without a result")
}

func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Unlink removes this device from the number. When WhatsApp cannot be told
// (offline), the keys are deleted here anyway: the phone then shows the
// device until it notices it is gone, and the owner can remove it there.
func (c *Conn) Unlink(ctx context.Context) error {
	cli := c.current()
	if cli.Store.ID == nil {
		return nil
	}
	if err := cli.Logout(ctx); err != nil {
		cli.Disconnect()
		if derr := cli.Store.Delete(ctx); derr != nil {
			return fmt.Errorf("whatsapp: logging out: %v; deleting the keys: %w", err, derr)
		}
	}
	c.fresh()
	return nil
}

// fresh replaces a client whose device was deleted, which whatsmeow will not
// connect again, with one on a new device, ready to link.
func (c *Conn) fresh() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.client = c.newClient(c.container.NewDevice())
}

func (c *Conn) handle(cli *whatsmeow.Client, evt any) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	switch e := evt.(type) {
	case *events.Message:
		m, ok := fromEvent(e)
		if !ok {
			return
		}
		if err := c.store.PutMessages(ctx, m); err != nil {
			c.log.Errorf("keeping message %s: %v", m.ID, err)
		}
		if media, ok := mediaOf(m.Chat, m.ID, e.Message); ok {
			_ = c.store.PutMedia(ctx, media)
		}
		if !e.Info.IsGroup && !e.Info.IsFromMe {
			_ = c.store.NameChat(ctx, m.Chat, e.Info.PushName, true)
		}
	case *events.HistorySync:
		c.history(ctx, cli, e)
	case *events.MediaRetry:
		c.retryArrived(e)
	case *events.Connected:
		c.nameFromContacts(ctx, cli)
		go func() {
			gctx, gcancel := context.WithTimeout(context.Background(), time.Minute)
			defer gcancel()
			if n, err := c.syncGroups(gctx, cli); err != nil {
				c.log.Warnf("listing the groups: %v", err)
			} else {
				c.log.Infof("%d groups listed", n)
			}
		}()
	case *events.JoinedGroup:
		_ = c.store.NameChat(ctx, e.GroupInfo.JID.ToNonAD().String(), e.GroupInfo.GroupName.Name, false)
	case *events.GroupInfo:
		// A group renamed, here or on the phone: the new name, or an agent
		// asked for it by the name it now has finds nothing.
		if e.Name != nil {
			_ = c.store.NameChat(ctx, e.JID.ToNonAD().String(), e.Name.Name, false)
		}
	case *events.LoggedOut:
		// The phone removed the device, or WhatsApp did. whatsmeow has
		// deleted the keys already.
		c.fresh()
		if c.OnLoggedOut != nil {
			c.OnLoggedOut()
		}
	}
}

// history keeps what the phone sends after linking: the recent chats and
// their messages, in batches.
func (c *Conn) history(ctx context.Context, cli *whatsmeow.Client, e *events.HistorySync) {
	// What each chat got, for a request waiting on it (FetchOlder).
	batches := map[string]daemon.HistoryBatch{}
	defer func() { c.historyArrived(e, batches) }()
	for _, conv := range e.Data.GetConversations() {
		chat, err := types.ParseJID(conv.GetID())
		if err != nil || chat.Server == types.BroadcastServer {
			continue
		}
		if name := conv.GetName(); name != "" {
			_ = c.store.NameChat(ctx, chat.ToNonAD().String(), name, false)
		}
		var batch []store.Message
		got := daemon.HistoryBatch{}
		for _, hm := range conv.GetMessages() {
			evt, err := cli.ParseWebMessage(chat, hm.GetMessage())
			if err != nil {
				continue
			}
			if m, ok := fromEvent(evt); ok {
				batch = append(batch, m)
				got.Messages++
				if got.Oldest.ID == "" || m.At.Before(got.Oldest.At) {
					got.Oldest = m
				}
				if media, ok := mediaOf(m.Chat, m.ID, evt.Message); ok {
					if c.store.PutMedia(ctx, media) == nil {
						got.Media++
					}
				}
			}
		}
		if err := c.store.PutMessages(ctx, batch...); err != nil {
			c.log.Errorf("keeping history of %s: %v", chat, err)
		}
		batches[chat.ToNonAD().String()] = got
	}
	c.nameFromContacts(ctx, cli)
}

// syncGroups keeps every group the owner is in, by its name, whether or not
// a message of it was ever kept: a chat used to be known only once a message
// of it arrived, or came in the history the phone sends on linking, and an
// agent asked for a quiet group found nothing (the owner's, 2026-12-02, "the
// AI could not find the group"). One query per connection, as WhatsApp Web
// lists the groups when it opens.
func (c *Conn) syncGroups(ctx context.Context, cli *whatsmeow.Client) (int, error) {
	if cli.Store.ID == nil {
		return 0, errors.New("no number is linked")
	}
	groups, err := cli.GetJoinedGroups(ctx)
	if err != nil {
		return 0, err
	}
	for _, g := range groups {
		_ = c.store.NameChat(ctx, g.JID.ToNonAD().String(), g.Name, false)
	}
	return len(groups), nil
}

// SyncGroups lists the owner's groups again, on demand (daemon groups.sync).
func (c *Conn) SyncGroups(ctx context.Context) (int, error) {
	return c.syncGroups(ctx, c.current())
}

// nameFromContacts names the chats with the names the owner's phone has for
// them, which whatsmeow keeps from the phone's contact sync.
func (c *Conn) nameFromContacts(ctx context.Context, cli *whatsmeow.Client) {
	contacts, err := cli.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return
	}
	for jid, info := range contacts {
		name := info.FullName
		if name == "" {
			name = info.BusinessName
		}
		weak := false
		if name == "" {
			name, weak = info.PushName, true
		}
		_ = c.store.RenameChat(ctx, jid.ToNonAD().String(), name, weak)
	}
}

// DownloadMedia is a message's media, downloaded again from what was kept
// of it (store.Media): an audio's Ogg/Opus, an image, a document.
func (c *Conn) DownloadMedia(ctx context.Context, m store.Media) ([]byte, error) {
	cli := c.current()
	if cli.Store.ID == nil {
		return nil, errors.New("no number is linked")
	}
	kinds := map[string]whatsmeow.MediaType{
		"audio": whatsmeow.MediaAudio, "image": whatsmeow.MediaImage, "sticker": whatsmeow.MediaImage,
		"video": whatsmeow.MediaVideo, "document": whatsmeow.MediaDocument,
	}
	kind, ok := kinds[m.Kind]
	if !ok {
		return nil, fmt.Errorf("a %s cannot be downloaded", m.Kind)
	}
	data, err := cli.DownloadMediaWithPath(ctx, m.DirectPath, m.EncSHA256, m.SHA256, m.MediaKey, kind, "", false)
	// WhatsApp's servers keep media for a while; past that they answer 404
	// or 410 — or, for 21 of one chat's old photos, a file that is not the
	// one asked for, whose hash does not match — and the phone has to send
	// it again (RetryMedia).
	if errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) || errors.Is(err, whatsmeow.ErrInvalidMediaEncSHA256) {
		return nil, fmt.Errorf("%w (%v)", daemon.ErrMediaExpired, err)
	}
	return data, err
}

// pictureHTTP downloads profile pictures from WhatsApp's CDN (pps.whatsapp.net),
// the URL the picture query answers with. A small cap: previews are a few
// kilobytes, and nothing larger is a picture this asks for.
var pictureHTTP = &http.Client{Timeout: 20 * time.Second}

const maxPicture = 512 << 10

// ProfilePicture is a chat's profile picture as WhatsApp Web shows it in a
// list: the small preview. knownID, the id kept from last time, lets WhatsApp
// answer "unchanged" without the picture (daemon.ErrPictureUnchanged); a chat
// with none, or one hidden from this number, is daemon.ErrNoPicture.
func (c *Conn) ProfilePicture(ctx context.Context, jid, knownID string) (string, []byte, error) {
	cli := c.current()
	if cli.Store.ID == nil || !cli.IsConnected() {
		return "", nil, errors.New("not connected")
	}
	to, err := types.ParseJID(jid)
	if err != nil {
		return "", nil, fmt.Errorf("whatsapp: %q is not a chat: %w", jid, err)
	}
	info, err := cli.GetProfilePictureInfo(ctx, to, &whatsmeow.GetProfilePictureParams{Preview: true, ExistingID: knownID})
	switch {
	case errors.Is(err, whatsmeow.ErrProfilePictureNotSet), errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized):
		return "", nil, daemon.ErrNoPicture
	case err != nil:
		return "", nil, err
	case info == nil:
		return knownID, nil, daemon.ErrPictureUnchanged
	case !strings.HasPrefix(info.URL, "https://"):
		return "", nil, fmt.Errorf("whatsapp: picture URL is not https")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return "", nil, err
	}
	resp, err := pictureHTTP.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("whatsapp: picture download: %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPicture+1))
	if err != nil {
		return "", nil, err
	}
	if len(raw) > maxPicture {
		return "", nil, errors.New("whatsapp: picture larger than a preview")
	}
	return info.ID, raw, nil
}
