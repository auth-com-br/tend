package daemon

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// fakeConn is WhatsApp without the network: it records what it is asked to
// send.
type fakeConn struct {
	mu        sync.Mutex
	connected bool
	sent      []sent
	fail      error
	linkCodes []string
	// holdLink keeps a link going after its codes until it is given up,
	// as WhatsApp's does between codes; linkEnded says when it was.
	holdLink  bool
	linkEnded chan error
	// downloaded is each audio downloaded, by message id.
	downloaded []string
	// groups is what WhatsApp says of each group; one not there does not
	// exist.
	groups map[string]GroupInfo
}

func (f *fakeConn) GroupInfo(_ context.Context, jid string) (GroupInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.groups[jid]
	if !ok {
		return GroupInfo{}, ErrNoSuchGroup
	}
	return g, nil
}

type sent struct {
	chat, text string
	quoted     *store.Message
}

func (f *fakeConn) Status() ConnStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return ConnStatus{Linked: true, Connected: f.connected, JID: "5511000000000@s.whatsapp.net"}
}

func (f *fakeConn) Send(_ context.Context, chat, text string, quoted *store.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return "", f.fail
	}
	f.sent = append(f.sent, sent{chat, text, quoted})
	return "SENT" + string(rune('0'+len(f.sent))), nil
}

func (f *fakeConn) Link(ctx context.Context, phone string, report func(LinkEvent) error) (string, error) {
	for _, c := range f.linkCodes {
		if err := report(LinkEvent{Type: "code", Code: c, Timeout: 20}); err != nil {
			return "", err
		}
	}
	if f.holdLink {
		<-ctx.Done()
		f.linkEnded <- ctx.Err()
		return "", ctx.Err()
	}
	return "5511000000000@s.whatsapp.net", nil
}

func (f *fakeConn) Unlink(context.Context) error { return nil }

func (f *fakeConn) DownloadMedia(_ context.Context, m store.Media) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downloaded = append(f.downloaded, m.ID)
	return []byte("OggS stand-in sound of " + m.ID), nil
}

func (f *fakeConn) sends() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sent(nil), f.sent...)
}

const customer = "5511988887777@s.whatsapp.net"

// serving is a daemon on a real socket in a private runtime directory, with
// one chat kept.
func serving(t *testing.T) (*Client, *fakeConn, *Daemon) {
	t.Helper()
	dir, err := os.MkdirTemp("", "wa")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("TEND_RUNTIME_DIR", dir)
	st, err := store.Open(filepath.Join(dir, "state", "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	_ = st.PutMessages(ctx, store.Message{Chat: customer, ID: "q1", Sender: customer, SenderName: "Maria",
		At: time.Now().Add(-time.Minute), Text: "Vocês entregam sábado?"})
	_ = st.NameChat(ctx, customer, "Maria Souza", false)

	conn := &fakeConn{connected: true}
	d := New(st, conn)
	path, err := SocketPath()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = d.Serve(ln) }()
	t.Cleanup(func() { _ = ln.Close() })
	return &Client{Path: path}, conn, d
}

func propose(t *testing.T, c *Client) store.Reply {
	t.Helper()
	var r ReplyResult
	if err := c.Call(context.Background(), "replies.propose", ProposeParams{Chat: "maria", Text: "Entregamos sim!", Quoted: "q1", By: "p_2"}, &r); err != nil {
		t.Fatal(err)
	}
	return r.Reply
}

// TestTheDaemonSocketIsTheOwnersOnly: the socket is 0600 in a 0700
// directory, beside — not among — the sessions' sockets. If it regresses,
// another user on the machine reads the conversations and approves replies,
// or `tend ls` lists the daemon as a session.
func TestTheDaemonSocketIsTheOwnersOnly(t *testing.T) {
	c, _, _ := serving(t)
	info, err := os.Stat(c.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("socket mode = %v, want 0600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(c.Path))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("socket directory mode = %v, want 0700", dirInfo.Mode().Perm())
	}
	if filepath.Dir(c.Path) == os.Getenv("TEND_RUNTIME_DIR") {
		t.Error("the socket is beside the sessions' sockets")
	}
	// A second daemon is refused: one number has one connection.
	if _, err := Listen(c.Path); err == nil {
		t.Error("a second daemon took the socket")
	}
}

// TestProposingNeverSends: an agent's proposal waits for the owner. If it
// regresses, an agent writes to a customer in the owner's name.
func TestProposingNeverSends(t *testing.T) {
	c, conn, _ := serving(t)
	r := propose(t, c)
	if r.State != store.Pending || r.ID == 0 || r.Chat != customer {
		t.Fatalf("reply = %+v", r)
	}
	if got := conn.sends(); len(got) != 0 {
		t.Fatalf("a proposal sent %+v", got)
	}
}

// TestApprovingSendsExactlyOnce: an approval sends the reply, quoting the
// message it answers; approving it again sends nothing more. If it
// regresses, the customer gets nothing, or the same message twice.
func TestApprovingSendsExactlyOnce(t *testing.T) {
	c, conn, _ := serving(t)
	r := propose(t, c)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- c.Call(ctx, "replies.approve", DecideParams{ID: r.ID}, nil)
		}()
	}
	wg.Wait()
	close(errs)
	ok := 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case !IsCode(err, "decided"):
			t.Errorf("approval failed with %v", err)
		}
	}
	got := conn.sends()
	if ok != 1 || len(got) != 1 {
		t.Fatalf("%d approvals succeeded, %d sends; want 1 and 1", ok, len(got))
	}
	if got[0].chat != customer || got[0].text != "Entregamos sim!" || got[0].quoted == nil || got[0].quoted.ID != "q1" {
		t.Errorf("sent %+v", got[0])
	}
	var after ReplyResult
	if err := c.Call(ctx, "replies.approve", DecideParams{ID: r.ID}, &after); !IsCode(err, "decided") {
		t.Errorf("approving a sent reply: %v", err)
	}
	// The sent reply is in the chat, for the agent reading it next.
	var read ReadResult
	_ = c.Call(ctx, "messages.read", ReadParams{Chat: customer}, &read)
	if n := len(read.Messages); n != 2 || !read.Messages[n-1].FromMe {
		t.Errorf("chat after sending = %+v", read.Messages)
	}
}

// TestRejectingNeverSends: a rejected reply is never sent, approved after or
// not. If it regresses, a reply the owner turned down reaches the customer.
func TestRejectingNeverSends(t *testing.T) {
	c, conn, _ := serving(t)
	r := propose(t, c)
	ctx := context.Background()
	if err := c.Call(ctx, "replies.reject", DecideParams{ID: r.ID, Reason: "não"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, "replies.approve", DecideParams{ID: r.ID}, nil); !IsCode(err, "decided") {
		t.Errorf("approving a rejected reply: %v", err)
	}
	if got := conn.sends(); len(got) != 0 {
		t.Fatalf("a rejected reply was sent: %+v", got)
	}
}

// TestAnApprovalWhileOfflineLeavesTheReplyPending: nothing can go, so
// nothing is marked as tried. If it regresses, the owner is told a send
// failed and asked to check the chat for a message that cannot be there.
func TestAnApprovalWhileOfflineLeavesTheReplyPending(t *testing.T) {
	c, conn, _ := serving(t)
	r := propose(t, c)
	conn.mu.Lock()
	conn.connected = false
	conn.mu.Unlock()
	if err := c.Call(context.Background(), "replies.approve", DecideParams{ID: r.ID}, nil); !IsCode(err, "not_connected") {
		t.Fatalf("err = %v", err)
	}
	var list RepliesResult
	_ = c.Call(context.Background(), "replies.list", RepliesParams{State: store.Pending}, &list)
	if len(list.Replies) != 1 {
		t.Fatalf("pending = %+v", list.Replies)
	}
}

// TestAFailedSendCanBeApprovedAgain: a send WhatsApp refused is the owner's
// to try again. If it regresses, the reply is stuck.
func TestAFailedSendCanBeApprovedAgain(t *testing.T) {
	c, conn, _ := serving(t)
	r := propose(t, c)
	conn.mu.Lock()
	conn.fail = errors.New("websocket closed")
	conn.mu.Unlock()
	if err := c.Call(context.Background(), "replies.approve", DecideParams{ID: r.ID}, nil); err == nil {
		t.Fatal("a failed send was reported as sent")
	}
	conn.mu.Lock()
	conn.fail = nil
	conn.mu.Unlock()
	var ok ReplyResult
	if err := c.Call(context.Background(), "replies.approve", DecideParams{ID: r.ID}, &ok); err != nil {
		t.Fatal(err)
	}
	if ok.Reply.State != store.Sent || len(conn.sends()) != 1 {
		t.Fatalf("reply = %+v, sends = %d", ok.Reply, len(conn.sends()))
	}
}

// TestAProposalIsAnnounced: the owner is told a reply waits, with the
// command that decides it. If it regresses, replies wait unseen.
func TestAProposalIsAnnounced(t *testing.T) {
	c, _, d := serving(t)
	told := make(chan string, 1)
	d.Notify = func(title, body string) { told <- title + " | " + body }
	r := propose(t, c)
	select {
	case got := <-told:
		want := "approve " + strconv.FormatInt(r.ID, 10)
		if !strings.Contains(got, "Maria Souza") || !strings.Contains(got, want) {
			t.Errorf("notice = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nobody was told")
	}
}

// TestLinkStreamsItsCodes: the QR codes reach the client one by one before
// the result. If it regresses, `tend whatsapp link` shows nothing to scan.
func TestLinkStreamsItsCodes(t *testing.T) {
	c, conn, _ := serving(t)
	conn.linkCodes = []string{"2@first", "2@second"}
	var codes []string
	var r LinkResult
	err := c.Stream(context.Background(), "link", LinkParams{}, func(ev LinkEvent) { codes = append(codes, ev.Code) }, &r)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 2 || codes[1] != "2@second" || r.JID == "" {
		t.Fatalf("codes = %q, result = %+v", codes, r)
	}
}

// TestALinkWhoseCallerHangsUpIsGivenUpAtOnce: a link whose caller has gone
// — a window closed, a terminal tab shut, "give up" pressed — ends when the
// caller hangs up, not when the next code is due. If it regresses, the
// daemon refuses every link for up to a minute ("a link is already in
// progress"), and the owner, linking again, gets nothing: their daemon was
// found refusing them all.
func TestALinkWhoseCallerHangsUpIsGivenUpAtOnce(t *testing.T) {
	c, fc, _ := serving(t)
	fc.linkCodes, fc.holdLink, fc.linkEnded = []string{"2@first"}, true, make(chan error, 1)

	conn, err := net.Dial("unix", c.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte(`{"id":"1","method":"link","params":{"phone":""}}` + "\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(conn).ReadBytes('\n'); err != nil {
		t.Fatalf("the code: %v", err)
	}
	_ = conn.Close() // the caller gone, between codes

	select {
	case <-fc.linkEnded:
	case <-time.After(3 * time.Second):
		t.Fatal("the link went on after its caller hung up")
	}
}

// TestAChatIsNamedByItsJIDOnly: chats.label names a chat the owner points
// at — its JID, from the window — and takes no name or number an agent
// might give, which could name the wrong customer. The name is then the
// chat's. If it regresses, a chat is renamed by a guess.
func TestAChatIsNamedByItsJIDOnly(t *testing.T) {
	c, _, _ := serving(t)
	ctx := context.Background()
	if err := c.Call(ctx, "chats.label", LabelParams{Chat: "maria", Name: "Wrong"}, nil); err == nil {
		t.Error("a chat was named by a name, not its JID")
	}
	var r ChatResult
	if err := c.Call(ctx, "chats.label", LabelParams{Chat: customer, Name: "Maria (padaria)"}, &r); err != nil {
		t.Fatal(err)
	}
	if r.Chat.Name != "Maria (padaria)" {
		t.Errorf("the chat is named %q", r.Chat.Name)
	}
}

// TestUnlinkingAlwaysErasesWhatIsKept: an unlink erases the conversations,
// the owner's names for them and the replies, asked to or not — the
// conversations are the owner's customers', kept here only while the
// number is linked. If it regresses, a customer's messages outlive the
// number on this machine.
func TestUnlinkingAlwaysErasesWhatIsKept(t *testing.T) {
	c, _, d := serving(t)
	ctx := context.Background()
	propose(t, c)
	if err := c.Call(ctx, "chats.label", LabelParams{Chat: customer, Name: "Maria (padaria)"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, "unlink", UnlinkParams{}, nil); err != nil {
		t.Fatal(err)
	}
	chats, _ := d.Store.Chats(ctx, 10)
	replies, _ := d.Store.Replies(ctx, "")
	if len(chats) != 0 || len(replies) != 0 {
		t.Errorf("after unlinking: %d chats, %d replies kept", len(chats), len(replies))
	}
}

// fakeTranscriber stands in for whisper: it counts what it was asked.
type fakeTranscriber struct {
	mu    sync.Mutex
	heard []string
}

func (f *fakeTranscriber) Transcribe(_ context.Context, audio []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heard = append(f.heard, string(audio))
	return "o pedido ainda não chegou", nil
}

func (f *fakeTranscriber) Missing() []string { return nil }

// TestAVoiceMessageIsTranscribedOnceWhenAsked: a voice message whose
// download was kept is downloaded and transcribed when asked, its words
// kept — read with the chat and found by search — so asking again does not
// transcribe it again; one that arrived before tend kept audio says so; a
// message that is not audio is not transcribed. If it regresses, the
// owner's laptop transcribes the same message every time an agent reads
// it, or an agent gets nothing it can act on.
func TestAVoiceMessageIsTranscribedOnceWhenAsked(t *testing.T) {
	c, fc, d := serving(t)
	ft := &fakeTranscriber{}
	d.Transcriber = ft
	ctx := context.Background()
	now := time.Now()
	_ = d.Store.PutMessages(ctx,
		store.Message{Chat: customer, ID: "v1", Sender: customer, At: now, Kind: "audio", Text: "[audio, 7s]"},
		store.Message{Chat: customer, ID: "v0", Sender: customer, At: now.Add(-time.Hour), Kind: "audio", Text: "[audio, 3s]"})
	if err := d.Store.PutMedia(ctx, store.Media{Chat: customer, ID: "v1", DirectPath: "/v/t62/x", MediaKey: []byte("key"),
		EncSHA256: []byte("e"), SHA256: []byte("s"), Seconds: 7}); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		var r TranscriptResult
		if err := c.Call(ctx, "audio.transcribe", MessageParams{Chat: customer, ID: "v1"}, &r); err != nil {
			t.Fatal(err)
		}
		if r.Text != "o pedido ainda não chegou" {
			t.Errorf("the words are %q", r.Text)
		}
	}
	if len(ft.heard) != 1 || len(fc.downloaded) != 1 {
		t.Errorf("transcribed %d times, downloaded %d: once each", len(ft.heard), len(fc.downloaded))
	}
	var read ReadResult
	_ = c.Call(ctx, "messages.read", ReadParams{Chat: customer, Limit: 10}, &read)
	found := false
	for _, m := range read.Messages {
		found = found || (m.ID == "v1" && m.Transcript == "o pedido ainda não chegou" && m.Audio)
	}
	if !found {
		t.Errorf("the chat read does not have the words: %+v", read.Messages)
	}
	var hits MessagesResult
	_ = c.Call(ctx, "messages.search", SearchParams{Query: "ainda nao chegou"}, &hits)
	if len(hits.Messages) != 1 || hits.Messages[0].ID != "v1" {
		t.Errorf("searching the words found %+v", hits.Messages)
	}

	if err := c.Call(ctx, "audio.transcribe", MessageParams{Chat: customer, ID: "v0"}, nil); err == nil || !strings.Contains(err.Error(), "arrived before") {
		t.Errorf("an audio with no download kept: %v", err)
	}
	if err := c.Call(ctx, "audio.transcribe", MessageParams{Chat: customer, ID: "q1"}, nil); err == nil {
		t.Error("a text message was transcribed")
	}
}

// TestAMessagesMediaIsDownloadedToAFileOnce: an image whose download was
// kept is downloaded when asked, to a file of the owner's alone under
// MediaDir, named so the agent knows what it is; asked again, the file is
// the one kept; media from before has no download; unlinking erases the
// files with the rest. If it regresses, an agent cannot see what a customer
// sent, or a customer's photos outlive the number on this machine.
func TestAMessagesMediaIsDownloadedToAFileOnce(t *testing.T) {
	c, fc, d := serving(t)
	d.MediaDir = filepath.Join(t.TempDir(), "media")
	d.Forget = func() error { return os.RemoveAll(d.MediaDir) }
	ctx := context.Background()
	now := time.Now()
	_ = d.Store.PutMessages(ctx,
		store.Message{Chat: customer, ID: "img1", Sender: customer, At: now, Kind: "image", Text: "[image] o painel"},
		store.Message{Chat: customer, ID: "img0", Sender: customer, At: now.Add(-time.Hour), Kind: "image", Text: "[image]"})
	if err := d.Store.PutMedia(ctx, store.Media{Chat: customer, ID: "img1", Kind: "image", Mimetype: "image/jpeg",
		DirectPath: "/v/t62/i", MediaKey: []byte("key"), EncSHA256: []byte("e"), SHA256: []byte("s")}); err != nil {
		t.Fatal(err)
	}
	var r MediaResult
	for range 2 {
		if err := c.Call(ctx, "media.download", MessageParams{Chat: customer, ID: "img1"}, &r); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(r.Path, d.MediaDir) || filepath.Ext(r.Path) != ".jpg" || r.Kind != "image" {
		t.Errorf("downloaded as %+v", r)
	}
	info, err := os.Stat(r.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file: %v, %v", info, err)
	}
	if len(fc.downloaded) != 1 {
		t.Errorf("downloaded %d times: the second ask is the file kept", len(fc.downloaded))
	}
	if err := c.Call(ctx, "media.download", MessageParams{Chat: customer, ID: "img0"}, nil); err == nil || !strings.Contains(err.Error(), "arrived before") {
		t.Errorf("media from before: %v", err)
	}
	if err := c.Call(ctx, "unlink", UnlinkParams{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.MediaDir); !os.IsNotExist(err) {
		t.Errorf("the media outlived the unlink: %v", err)
	}
}

// TestAGroupThatWouldRefuseIsSaidWhenProposing: groups.info says whether a
// group takes a message from the number, and a reply proposed to one where
// only the admins send, or to one that is gone, is refused there and then,
// saying why — not left for WhatsApp to refuse with a bare 420 once
// approved. A group that takes it is proposed. If it regresses, the owner
// approves announcements that cannot go, as four of twelve did.
func TestAGroupThatWouldRefuseIsSaidWhenProposing(t *testing.T) {
	c, conn, d := serving(t)
	ctx := context.Background()
	const open, announce, gone = "120363001@g.us", "120363002@g.us", "120363003@g.us"
	for _, g := range []string{open, announce, gone} {
		_ = d.Store.PutMessages(ctx, store.Message{Chat: g, ID: "m" + g, Sender: customer, At: time.Now(), Text: "oi"})
	}
	conn.mu.Lock()
	conn.groups = map[string]GroupInfo{
		open:     {JID: open, Name: "Devs", Members: 40},
		announce: {JID: announce, Name: "Avisos", AdminsOnly: true, Members: 300},
	}
	conn.mu.Unlock()

	var info GroupResult
	if err := c.Call(ctx, "groups.info", ChatParams{Chat: announce}, &info); err != nil {
		t.Fatal(err)
	}
	if !info.Group.AdminsOnly || info.Group.CanSend() || info.Group.Members != 300 {
		t.Errorf("groups.info: %+v", info.Group)
	}
	if err := c.Call(ctx, "replies.propose", ProposeParams{Chat: announce, Text: "novidades"}, nil); err == nil ||
		!strings.Contains(err.Error(), "only the group's admins") {
		t.Errorf("proposed to an admins-only group: %v", err)
	}
	if err := c.Call(ctx, "replies.propose", ProposeParams{Chat: gone, Text: "novidades"}, nil); err == nil ||
		!strings.Contains(err.Error(), "does not exist") {
		t.Errorf("proposed to a group that is gone: %v", err)
	}
	var r ReplyResult
	if err := c.Call(ctx, "replies.propose", ProposeParams{Chat: open, Text: "novidades"}, &r); err != nil || r.Reply.State != "pending" {
		t.Errorf("a group that takes it: %+v, %v", r.Reply, err)
	}
}
