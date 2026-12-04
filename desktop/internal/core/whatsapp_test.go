package core

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/mcp"
)

// fakeDaemon stands in for tend-whatsapp's daemon on its socket, speaking
// the protocol of whatsapp/internal/daemon/protocol.go. It is a stand-in,
// not the daemon: the daemon's own tests (whatsapp/internal/daemon) prove
// the daemon keeps the rule; these prove the window asks it the right
// things, and that it asks replies.approve only after the owner confirmed.
// Nothing here, or anywhere in the window, connects to WhatsApp.
type fakeDaemon struct {
	mu       sync.Mutex
	replies  map[int64]map[string]any
	approved []int64
	rejected []int64
	// transcript is the voice message's words once transcribed, and
	// transcribed each transcription asked.
	transcript  string
	transcribed []string
	// label is the owner's name for the one chat, once given.
	label string
	// unlinked is each unlink asked, by whether it was to forget.
	unlinked []bool
	// holdLink, when set, holds the link's answer after its code until it
	// is closed: the owner scanning.
	holdLink chan struct{}
	// avatar is the picture file avatars.get answers with for the one
	// chat, "" for none; avatarsAsked the chats each call asked about.
	avatar       string
	avatarsAsked [][]string
	// reimports are the chats reimport was asked for; holdReimport, when
	// set, holds the answer until it is closed: the phone answering.
	reimports    []string
	holdReimport chan struct{}
	// beforeTranscribing is a daemon from before transcribe.status.
	beforeTranscribing bool
}

func startFakeDaemon(t *testing.T) *fakeDaemon {
	t.Helper()
	path, err := waSocketPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	at := time.Date(2026, 11, 26, 9, 30, 0, 0, time.Local)
	d := &fakeDaemon{replies: map[int64]map[string]any{
		7: {"id": 7, "chat": "5511999@s.whatsapp.net", "chat_name": "Maria", "text": "Your order ships tomorrow.",
			"by": "pane 3", "state": "pending", "created_at": at},
	}}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go d.serve(conn, at)
		}
	}()
	return d
}

func (d *fakeDaemon) serve(conn net.Conn, at time.Time) {
	defer conn.Close()
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		Params struct {
			State  string   `json:"state"`
			Chat   string   `json:"chat"`
			Query  string   `json:"query"`
			ID     int64    `json:"id"`
			Text   string   `json:"text"`
			By     string   `json:"by"`
			Forget bool     `json:"forget"`
			Name   string   `json:"name"`
			Chats  []string `json:"chats"`
		} `json:"params"`
	}
	_ = json.Unmarshal(line, &req)
	if req.Method == "link" {
		// An event per code, then the number linked, as the daemon's link
		// answers. The code is a stand-in's, not WhatsApp's.
		enc := json.NewEncoder(conn)
		_ = enc.Encode(map[string]any{"id": req.ID, "event": map[string]any{"type": "code", "code": "2@stand-in-code,not-whatsapps", "timeout_seconds": 60}})
		d.mu.Lock()
		hold := d.holdLink
		d.mu.Unlock()
		if hold != nil {
			<-hold
		}
		_ = enc.Encode(map[string]any{"id": req.ID, "result": map[string]any{"jid": "5511888:3@s.whatsapp.net"}})
		return
	}
	d.mu.Lock()
	var result any
	var fail map[string]string
	name := "Maria"
	if d.label != "" {
		name = d.label
	}
	chat := map[string]any{"jid": "5511999@s.whatsapp.net", "name": name, "last_at": at, "last_text": "is my order coming?", "messages": 2}
	msgs := []map[string]any{
		{"chat": "5511999@s.whatsapp.net", "id": "m1", "sender": "5511999@s.whatsapp.net", "sender_name": "Maria", "at": at, "kind": "text", "text": "hello"},
		{"chat": "5511999@s.whatsapp.net", "id": "m2", "sender": "5511999@s.whatsapp.net", "sender_name": "Maria", "at": at, "kind": "text", "text": "is my order coming?"},
		{"chat": "5511999@s.whatsapp.net", "id": "v1", "sender": "5511999@s.whatsapp.net", "sender_name": "Maria", "at": at, "kind": "audio", "text": "[audio, 7s]",
			"audio": true, "transcript": d.transcript},
	}
	switch req.Method {
	case "status":
		pending := 0
		for _, r := range d.replies {
			if r["state"] == "pending" {
				pending++
			}
		}
		result = map[string]any{"linked": true, "connected": true, "jid": "5511888:3@s.whatsapp.net", "name": "Shop", "chats": 1, "messages": 2, "pending": pending}
	case "chats.list":
		result = map[string]any{"chats": []any{chat}}
		if q := req.Params.Query; q != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(q)) {
			result = map[string]any{"chats": []any{}}
		}
	case "messages.read":
		result = map[string]any{"chat": chat, "messages": msgs}
	case "avatars.get":
		d.avatarsAsked = append(d.avatarsAsked, req.Params.Chats)
		avatars := map[string]string{}
		if d.avatar != "" {
			avatars["5511999@s.whatsapp.net"] = d.avatar
		}
		result = map[string]any{"avatars": avatars}
	case "messages.search":
		var hits []any
		for _, m := range msgs {
			if strings.Contains(m["text"].(string), req.Params.Query) {
				hits = append(hits, m)
			}
		}
		result = map[string]any{"messages": hits}
	case "replies.list":
		list := []any{}
		for _, r := range d.replies {
			if req.Params.State == "" || r["state"] == req.Params.State {
				list = append(list, r)
			}
		}
		result = map[string]any{"replies": list}
	case "replies.approve", "replies.reject":
		r := d.replies[req.Params.ID]
		switch {
		case r == nil:
			fail = map[string]string{"code": "no_such_reply", "message": "no such reply"}
		case r["state"] != "pending" && r["state"] != "failed":
			fail = map[string]string{"code": "decided", "message": "the reply was already decided"}
		case req.Method == "replies.approve":
			r["state"] = "sent"
			d.approved = append(d.approved, req.Params.ID)
			result = map[string]any{"reply": r}
		default:
			r["state"] = "rejected"
			d.rejected = append(d.rejected, req.Params.ID)
			result = map[string]any{"reply": r}
		}
	case "replies.propose":
		id := int64(100 + len(d.replies))
		r := map[string]any{"id": id, "chat": req.Params.Chat, "chat_name": "Maria", "text": req.Params.Text,
			"by": req.Params.By, "state": "pending", "created_at": at}
		d.replies[id] = r
		result = map[string]any{"reply": r}
	case "transcribe.status":
		if d.beforeTranscribing {
			fail = map[string]string{"code": "unknown_method", "message": "unknown method: " + req.Method}
			break
		}
		result = map[string]any{"ready": true}
	case "audio.transcribe":
		// A message's id is a string, a reply's (Params.ID) a number.
		var msg struct {
			Params struct {
				ID string `json:"id"`
			} `json:"params"`
		}
		_ = json.Unmarshal(line, &msg)
		d.transcribed = append(d.transcribed, msg.Params.ID)
		d.transcript = "o pedido chega amanhã?"
		result = map[string]any{"chat": req.Params.Chat, "id": msg.Params.ID, "text": d.transcript}
	case "chats.reimport":
		d.reimports = append(d.reimports, req.Params.Chat)
		hold := d.holdReimport
		d.mu.Unlock()
		if hold != nil {
			<-hold
		}
		d.mu.Lock()
		result = map[string]any{"requests": 65, "received": 3126, "media_before": 324, "media_after": 1118, "media_all": 1118, "complete": true}
	case "chats.label":
		d.label = req.Params.Name
		chat["name"] = req.Params.Name
		result = map[string]any{"chat": chat}
	case "unlink":
		d.unlinked = append(d.unlinked, req.Params.Forget)
		result = map[string]any{}
	default:
		fail = map[string]string{"code": "unknown_method", "message": "unknown method: " + req.Method}
	}
	d.mu.Unlock()
	resp := map[string]any{"id": req.ID, "result": result}
	if fail != nil {
		resp = map[string]any{"id": req.ID, "error": fail}
	}
	_ = json.NewEncoder(conn).Encode(resp)
}

func (d *fakeDaemon) sent() []int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]int64(nil), d.approved...)
}

func (d *fakeDaemon) turnedDown() []int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]int64(nil), d.rejected...)
}

// waState is the WhatsApp tab now, nil while it is not open.
func waState(s *Session) *WhatsAppState {
	st := s.State()
	if st.Dock == nil || st.Dock.Loading {
		return nil
	}
	return st.Dock.WhatsApp
}

// TestTheWhatsAppTabShowsTheDaemonsChatsAndTheRepliesWaiting: the tab reads
// tend-whatsapp's daemon over its socket — that the number is linked, the
// chats, a chat's messages, a search, and the replies the agents proposed.
// If it regresses, the owner has to go to a terminal to see a reply an
// agent is waiting on.
func TestTheWhatsAppTabShowsTheDaemonsChatsAndTheRepliesWaiting(t *testing.T) {
	s := openTest(t)
	startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	var wa *WhatsAppState
	waitFor(t, "the WhatsApp tab", func() bool { wa = waState(s); return wa != nil && wa.Running })
	if !wa.Linked || !wa.Connected || wa.Number != "+5511888" || len(wa.Chats) != 1 || wa.Chats[0].Name != "Maria" {
		t.Errorf("the tab is %+v", wa)
	}
	if len(wa.Replies) != 1 || wa.Replies[0].Text != "Your order ships tomorrow." || wa.Replies[0].ChatName != "Maria" {
		t.Errorf("the replies waiting are %+v", wa.Replies)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "chat", Chat: "5511999@s.whatsapp.net"}); err != nil {
		t.Fatal(err)
	}
	if wa = waState(s); wa.Open == nil || len(wa.Messages) != 3 || wa.Messages[1].From != "Maria" {
		t.Errorf("the chat open is %+v, %+v", wa.Open, wa.Messages)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "search", Query: "order"}); err != nil {
		t.Fatal(err)
	}
	if wa = waState(s); len(wa.Results) != 1 || wa.Results[0].ID != "m2" {
		t.Errorf("the search found %+v", wa.Results)
	}
}

// TestAReplyIsSentOnlyAfterTheOwnerConfirmsIt: "approve" shows the reply's
// exact text and chat, and only "send" on that confirmation calls the
// daemon's replies.approve, once, for the reply shown. If it regresses, a
// click sends a message to a customer in the owner's name that the owner
// did not read.
func TestAReplyIsSentOnlyAfterTheOwnerConfirmsIt(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the WhatsApp tab", func() bool { wa := waState(s); return wa != nil && wa.Running })

	if err := s.WhatsApp(WhatsAppAction{Do: "approve", ID: 7}); err == nil {
		t.Error("a reply was approved without being shown")
	}
	if len(d.sent()) != 0 {
		t.Fatal("a reply was sent without the owner confirming it")
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "confirm", ID: 7}); err != nil {
		t.Fatal(err)
	}
	c := waState(s).Confirm
	if c == nil || c.ID != 7 || c.Text != "Your order ships tomorrow." || c.ChatName != "Maria" {
		t.Fatalf("the confirmation shows %+v", c)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "approve", ID: 8}); err == nil || len(d.sent()) != 0 {
		t.Error("a reply other than the one shown was approved")
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "confirm", ID: 7}); err != nil {
		t.Fatal(err)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "approve", ID: 7}); err != nil {
		t.Fatal(err)
	}
	if got := d.sent(); len(got) != 1 || got[0] != 7 {
		t.Errorf("sent %v; want reply 7 once", got)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "approve", ID: 7}); err == nil || len(d.sent()) != 1 {
		t.Error("a second press sent the reply again")
	}
	if wa := waState(s); wa.Confirm != nil || len(wa.Replies) != 0 {
		t.Errorf("after sending, the tab is %+v", wa)
	}
}

// TestARejectedReplyLeavesTheList: reject tells the daemon, which never
// sends it. If it regresses, a reply the owner turned down stays waiting.
func TestARejectedReplyLeavesTheList(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the WhatsApp tab", func() bool { wa := waState(s); return wa != nil && wa.Running })
	if err := s.WhatsApp(WhatsAppAction{Do: "reject", ID: 7}); err != nil {
		t.Fatal(err)
	}
	if len(d.turnedDown()) != 1 || len(d.sent()) != 0 || len(waState(s).Replies) != 0 {
		t.Errorf("rejected %v, sent %v, still listed %v", d.turnedDown(), d.sent(), waState(s).Replies)
	}
}

// TestWithoutADaemonTheTabSaysSoAndLinksInATab: with no daemon answering
// the tab is not an error but a state, and linking the terminal's way opens
// `tend whatsapp link` in a tab of the session. If it
// regresses, the tab shows a socket error to somebody who has not set
// WhatsApp up yet, or linking has nowhere to show its code.
func TestWithoutADaemonTheTabSaysSoAndLinksInATab(t *testing.T) {
	s := openTest(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the WhatsApp tab", func() bool { return waState(s) != nil })
	if st := s.State(); st.Dock.Error != "" || st.Dock.WhatsApp.Running {
		t.Errorf("with no daemon the tab is %+v, error %q", st.Dock.WhatsApp, st.Dock.Error)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "link-terminal"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the link tab", func() bool {
		for _, tab := range s.State().Tabs {
			if tab.Name == "WhatsApp link" && tab.Active {
				return true
			}
		}
		return false
	})
}

// TestTheTabLinksWithItsOwnQRCodeOnlyOnceTheRiskIsAccepted: linking from
// the tab asks nothing of the daemon until the owner has accepted the
// warning there; accepted, the daemon's code is drawn in the tab as a QR
// code (the terminal's, sixty columns of blocks, wrapped in a narrow pane
// and could not be read, as the owner found), and the number linked ends
// it. If it regresses, a number is linked behind the owner's back, or the
// code cannot be scanned.
func TestTheTabLinksWithItsOwnQRCodeOnlyOnceTheRiskIsAccepted(t *testing.T) {
	s := openTest(t) // first: its runtime directory is where the socket goes
	d := startFakeDaemon(t)
	d.mu.Lock()
	d.holdLink = make(chan struct{})
	d.mu.Unlock()
	s.ToggleDock("whatsapp")
	waitFor(t, "the tab", func() bool { return waState(s) != nil })

	if err := s.WhatsApp(WhatsAppAction{Do: "link"}); err == nil {
		t.Fatal("a link was asked for without the risk accepted")
	}
	if waState(s).Link != nil {
		t.Fatal("a link began without the risk accepted")
	}

	if err := s.WhatsApp(WhatsAppAction{Do: "link", Accept: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the QR code in the tab", func() bool {
		l := waState(s).Link
		return l != nil && l.Size > 0 && len(l.QR) == l.Size && len(l.QR[0]) == l.Size
	})
	want, size, _ := qrRows("2@stand-in-code,not-whatsapps")
	if got := waState(s).Link; got.Size != size || got.QR[0] != want[0] || got.Timeout != 60 {
		t.Errorf("the code drawn is not the daemon's: %d×%d, %ds", got.Size, len(got.QR), got.Timeout)
	}

	close(d.holdLink) // scanned
	waitFor(t, "the link ended", func() bool { return waState(s).Link == nil })
}

// TestTheOwnerWritesToAChatAndConfirmsBeforeItGoes: a message the owner
// writes in a chat is proposed and shown in the confirmation, with the chat
// and the exact text, and sent only from there; written and then not sent,
// it is turned down rather than left among the replies waiting. If it
// regresses, a message goes out by a slip of Enter, or a draft the owner
// dropped waits as if an agent had proposed it.
func TestTheOwnerWritesToAChatAndConfirmsBeforeItGoes(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the tab", func() bool { st := waState(s); return st != nil && st.Linked })
	maria := "5511999@s.whatsapp.net"

	if err := s.WhatsApp(WhatsAppAction{Do: "write", Chat: maria, Text: "  Chega amanhã.  "}); err != nil {
		t.Fatal(err)
	}
	c := waState(s).Confirm
	if c == nil || c.Text != "Chega amanhã." || c.Chat != maria || c.By != ownerBy {
		t.Fatalf("the confirmation: %+v", c)
	}
	if len(d.sent()) != 0 {
		t.Fatal("it was sent before the owner confirmed it")
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "approve", ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if got := d.sent(); len(got) != 1 || got[0] != c.ID {
		t.Errorf("sent: %v, want the message confirmed", got)
	}

	if err := s.WhatsApp(WhatsAppAction{Do: "write", Chat: maria, Text: "never mind"}); err != nil {
		t.Fatal(err)
	}
	dropped := waState(s).Confirm.ID
	if err := s.WhatsApp(WhatsAppAction{Do: "cancel"}); err != nil {
		t.Fatal(err)
	}
	if got := d.turnedDown(); len(got) != 1 || got[0] != dropped {
		t.Errorf("turned down: %v, want the draft dropped", got)
	}
	if len(d.sent()) != 1 {
		t.Error("the dropped draft was sent")
	}
}

// TestDisconnectingErasesWhatIsKept: disconnecting from the tab unlinks the
// number, and says to erase what is kept — the daemon erases it on every
// unlink now; a daemon from before, only when told. If it regresses, a
// customer's conversations stay on the machine after the number is gone.
func TestDisconnectingErasesWhatIsKept(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the tab", func() bool { st := waState(s); return st != nil && st.Linked })
	if err := s.WhatsApp(WhatsAppAction{Do: "unlink"}); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	got := append([]bool(nil), d.unlinked...)
	d.mu.Unlock()
	if len(got) != 1 || !got[0] {
		t.Errorf("unlinked: %v, want one unlink that erases", got)
	}
}

// TestTheOwnerNamesAChat: a chat is named from the tab, through the
// daemon's chats.label, and the name is the chat's in the list, the chat
// open and its messages from the other side — not the push name the
// customer chose. If it regresses, a customer the phone has no contact for
// stays a bare number in the window.
func TestTheOwnerNamesAChat(t *testing.T) {
	s := openTest(t)
	startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the tab", func() bool { st := waState(s); return st != nil && len(st.Chats) == 1 })
	maria := "5511999@s.whatsapp.net"
	if err := s.WhatsApp(WhatsAppAction{Do: "chat", Chat: maria}); err != nil {
		t.Fatal(err)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "label", Chat: maria, Text: "  Maria (loja do centro)  "}); err != nil {
		t.Fatal(err)
	}
	st := waState(s)
	if st.Chats[0].Name != "Maria (loja do centro)" || st.Open == nil || st.Open.Name != "Maria (loja do centro)" {
		t.Errorf("after naming: list %q, open %+v", st.Chats[0].Name, st.Open)
	}
	for _, m := range st.Messages {
		if !m.FromMe && m.From != "Maria (loja do centro)" {
			t.Errorf("a message from the other side says %q", m.From)
		}
	}
}

// TestAChatWithNoNameIsItsNumber: a chat with no name kept is shown by its
// number, marked as not named, rather than by its JID. If it regresses, an
// unnamed customer reads as "5544…@s.whatsapp.net".
func TestAChatWithNoNameIsItsNumber(t *testing.T) {
	r := waChatRow(waChat{JID: "554499998888@s.whatsapp.net"})
	if r.Name != "+554499998888" || r.Named {
		t.Errorf("an unnamed chat is %+v", r)
	}
	if r := waChatRow(waChat{JID: "554499998888@s.whatsapp.net", Name: "Rosa"}); r.Name != "Rosa" || !r.Named || r.Number != "+554499998888" {
		t.Errorf("a named chat is %+v", r)
	}
}

// TestTheOwnerTranscribesAVoiceMessageWhenAsked: a voice message in a chat
// can be transcribed, and only when the owner asks; its words then show
// under it. If it regresses, the owner cannot read a customer's audio in
// the window, or the window transcribes without being asked.
func TestTheOwnerTranscribesAVoiceMessageWhenAsked(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	waitFor(t, "the tab", func() bool { st := waState(s); return st != nil && st.Linked })
	maria := "5511999@s.whatsapp.net"
	if err := s.WhatsApp(WhatsAppAction{Do: "chat", Chat: maria}); err != nil {
		t.Fatal(err)
	}
	voice := func() WAMessageRow {
		for _, m := range waState(s).Messages {
			if m.ID == "v1" {
				return m
			}
		}
		return WAMessageRow{}
	}
	if v := voice(); !v.CanTranscribe || v.Transcript != "" || !waState(s).Transcribe.Ready {
		t.Fatalf("before asking: %+v, %+v", v, waState(s).Transcribe)
	}
	d.mu.Lock()
	asked := len(d.transcribed)
	d.mu.Unlock()
	if asked != 0 {
		t.Fatal("transcribed before anybody asked")
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "transcribe", Chat: maria, Message: "v1"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the words under the message", func() bool { st := waState(s); return st != nil && voice().Transcript == "o pedido chega amanhã?" })
	if v := voice(); v.CanTranscribe || v.Transcribing {
		t.Errorf("after: %+v", v)
	}
}

// TestAChatsPreviewIsOneLine: the chat list's preview of the last message,
// and the chat's name, are one line, however many lines the message had.
// If it regresses, a broadcast of ten lines is drawn over the chats below
// it, as the owner's list was.
func TestAChatsPreviewIsOneLine(t *testing.T) {
	r := waChatRow(waChat{JID: "5544@s.whatsapp.net", Name: "Provedores\n#brasil", LastText: "💡 A solução\n\n*CGNAT*   DETERMINÍSTICO\n✅ pronto"})
	if r.LastText != "💡 A solução *CGNAT* DETERMINÍSTICO ✅ pronto" || r.Name != "Provedores #brasil" {
		t.Errorf("the row is %+v", r)
	}
}

// TestAChatIsLaidOutByDayAndRun: messages carry the day once, above the
// first of each day; a run of one person's within a few minutes begins
// once; a media card says its caption, its file's name or its length, not
// the store's placeholder. If it regresses, every bubble carries its
// sender and date again, or a card says "[audio, 42s]".
func TestAChatIsLaidOutByDayAndRun(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local)
	c := "5544@s.whatsapp.net"
	msgs := []waMessage{
		{Sender: c, At: now.AddDate(0, 0, -1), Kind: "text", Text: "ontem"},
		{Sender: c, At: now.Add(-time.Hour), Kind: "text", Text: "oi"},
		{Sender: c, At: now.Add(-time.Hour + time.Minute), Kind: "audio", Text: "[audio, 42s]", Media: true, Audio: true},
		{FromMe: true, At: now.Add(-50 * time.Minute), Kind: "document", Text: "[document nota.pdf] veja", Media: true},
	}
	var rows []WAMessageRow
	for i, m := range msgs {
		r := waMessageRow(m)
		var prev *waMessage
		if i > 0 {
			prev = &msgs[i-1]
		}
		waLayout(&r, m, prev, now)
		rows = append(rows, r)
	}
	if !rows[0].DayBreak || rows[0].Day != "Yesterday" || !rows[1].DayBreak || rows[1].Day != "Today" || rows[2].DayBreak {
		t.Errorf("days: %+v", rows)
	}
	if !rows[1].First || rows[2].First || !rows[3].First {
		t.Errorf("runs: %v %v %v", rows[1].First, rows[2].First, rows[3].First)
	}
	if rows[2].Caption != "0:42" || rows[2].CanOpen || rows[3].Caption != "nota.pdf · veja" || !rows[3].CanOpen {
		t.Errorf("cards: %+v / %+v", rows[2], rows[3])
	}
}

// TestAChatIsListedAsAMessengerListsIt: the WhatsApp screen's list says
// when a chat last spoke as a messenger does (the time today, Yesterday,
// the weekday this week, else the date), its last message with media said
// by an icon rather than the daemon's "[audio, 42s]" — a group's sender
// kept before it — and its avatar's initials. If it regresses, the list
// reads as a log, not as the owner's chats.
func TestAChatIsListedAsAMessengerListsIt(t *testing.T) {
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, time.Local) // a Saturday
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 11, 28, 8, 32, 0, 0, time.Local), "08:32"},
		{time.Date(2026, 11, 27, 23, 0, 0, 0, time.Local), "Yesterday"},
		{time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local), "Thu"},
		{time.Date(2026, 11, 20, 9, 0, 0, 0, time.Local), "20/11"},
		{time.Date(2025, 12, 31, 9, 0, 0, 0, time.Local), "31/12/25"},
		{time.Time{}, ""},
	} {
		if got := waWhen(c.at, now); got != c.want {
			t.Errorf("waWhen(%s) = %q, want %q", c.at, got, c.want)
		}
	}
	for in, want := range map[string]string{
		"[audio, 42s]":                      "🎤 Voice message 0:42",
		"[image] print do painel":           "📷 print do painel",
		"[image]":                           "📷 Photo",
		"[document relatorio-novembro.pdf]": "📄 relatorio-novembro.pdf",
		"Mãe: [image] foto do almoço":       "Mãe: 📷 foto do almoço",
		"Valeu! [sic]":                      "Valeu! [sic]",
		"[link] something":                  "[link] something",
		"ok":                                "ok",
	} {
		if got := waPreview(in); got != want {
			t.Errorf("waPreview(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"Carla Financeiro": "CF", "Raduan (rastreamento)": "R", "+55 21 9": "", "joão da silva acme": "JD", "": ""} {
		if got := waInitials(in); got != want {
			t.Errorf("waInitials(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestTheWhatsAppScreenFindsAContactAsItIsTyped: the screen opens on the
// chats, and a contact typed in its box is asked of the daemon — among
// every chat kept, by name — and listed; an empty box lists the latest
// chats again. If it regresses, the box only searches messages' words,
// which the owner found useless for finding a person.
func TestTheWhatsAppScreenFindsAContactAsItIsTyped(t *testing.T) {
	s := openTest(t)
	startFakeDaemon(t)
	s.OpenWhatsApp()
	waitFor(t, "the screen's chats", func() bool { m := s.State().Messenger; return m != nil && len(m.Chats) == 1 })
	if err := s.WhatsApp(WhatsAppAction{Do: "find", Query: "mar"}); err != nil {
		t.Fatal(err)
	}
	if m := s.State().Messenger; m.Find != "mar" || len(m.Contacts) != 1 || m.Contacts[0].Name != "Maria" {
		t.Errorf("found for mar: %q %+v", m.Find, m.Contacts)
	}
	_ = s.WhatsApp(WhatsAppAction{Do: "find", Query: "zé"})
	if m := s.State().Messenger; m.Find != "zé" || m.Contacts == nil || len(m.Contacts) != 0 {
		t.Errorf("found for zé: %q %+v", m.Find, m.Contacts)
	}
	_ = s.WhatsApp(WhatsAppAction{Do: "find", Query: ""})
	if m := s.State().Messenger; m.Find != "" || m.Contacts != nil {
		t.Errorf("an empty box still finds: %q %+v", m.Find, m.Contacts)
	}
}

// TestAChatShowsItsProfilePictureOnceTheDaemonHasIt: the tab asks the daemon
// for the listed chats' pictures and a kept one reaches the row as a file
// URL, on the list, in the chat open and with the file's time in the query.
// If it regresses, the window keeps showing initials for every contact.
func TestAChatShowsItsProfilePictureOnceTheDaemonHasIt(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	pic := filepath.Join(t.TempDir(), "maria.png")
	if err := os.WriteFile(pic, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	d.avatar = pic
	d.mu.Unlock()
	s.ToggleDock("whatsapp")
	var wa *WhatsAppState
	waitFor(t, "a picture on the chat", func() bool {
		wa = waState(s)
		return wa != nil && len(wa.Chats) == 1 && wa.Chats[0].Avatar != ""
	})
	if !strings.HasPrefix(wa.Chats[0].Avatar, "file://"+pic+"?") {
		t.Errorf("avatar %q", wa.Chats[0].Avatar)
	}
	d.mu.Lock()
	asked := d.avatarsAsked
	d.mu.Unlock()
	if len(asked) == 0 || len(asked[0]) != 1 || asked[0][0] != "5511999@s.whatsapp.net" {
		t.Errorf("asked about %v", asked)
	}
	if err := s.WhatsApp(WhatsAppAction{Do: "chat", Chat: "5511999@s.whatsapp.net"}); err != nil {
		t.Fatal(err)
	}
	if wa = waState(s); wa.Open == nil || wa.Open.Avatar == "" {
		t.Errorf("the chat open has no picture: %+v", wa.Open)
	}
}

// TestWithoutAPictureTheRowHasNone: a chat the daemon has no picture of, or
// a daemon from before pictures, leaves the avatar empty and the initials in
// place. If it regresses, the window shows a broken image for every contact.
func TestWithoutAPictureTheRowHasNone(t *testing.T) {
	s := openTest(t)
	startFakeDaemon(t)
	s.ToggleDock("whatsapp")
	var wa *WhatsAppState
	waitFor(t, "the WhatsApp tab", func() bool { wa = waState(s); return wa != nil && len(wa.Chats) == 1 })
	if wa.Chats[0].Avatar != "" || wa.Chats[0].Initials == "" {
		t.Errorf("row %+v", wa.Chats[0])
	}
}

// TestTheOwnerReimportsAChatFromItsHeader: "reimport" on an open chat asks
// the daemon to ask the phone for it again, says so on the chat while it
// runs — once, however often it is pressed — and says what it brought when
// it ends. If it regresses, the owner's old photos need the terminal, or a
// second press starts a second reimport the daemon refuses.
func TestTheOwnerReimportsAChatFromItsHeader(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	d.mu.Lock()
	d.holdReimport = make(chan struct{})
	d.mu.Unlock()
	s.ToggleDock("whatsapp")
	waitFor(t, "the tab", func() bool { st := waState(s); return st != nil && st.Linked })
	maria := "5511999@s.whatsapp.net"
	if err := s.WhatsApp(WhatsAppAction{Do: "chat", Chat: maria}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.WhatsApp(WhatsAppAction{Do: "reimport", Chat: maria}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the chat saying it is reimported", func() bool {
		st := waState(s)
		return st != nil && st.Open != nil && st.Open.Reimporting
	})
	close(d.holdReimport)
	waitFor(t, "what it brought", func() bool {
		st := waState(s)
		return st != nil && st.Open != nil && !st.Open.Reimporting && strings.Contains(st.Open.Reimported, "1118 of 1118")
	})
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.reimports) != 1 || d.reimports[0] != maria {
		t.Errorf("reimport asked for %v", d.reimports)
	}
}

// whatsAppAgents is the MCP manager with one agent whose server list is
// entries.
type whatsAppAgents struct {
	fakeAgents
	entries []mcp.Entry
}

func (a whatsAppAgents) List() mcp.Snapshot {
	return mcp.Snapshot{Agents: []mcp.Agent{{ID: "claude", Present: true}}, Entries: a.entries}
}

// TestWhatsAppSetUpButNotInstalledIsSaidOnce: an upgrade from v0.22.0
// removes the tend-whatsapp package, leaving the link, the chats and the
// agents' WhatsApp server with nothing to run them. The window must say,
// once on this machine, that it is set up but not installed and where to
// install it; and say nothing where it is installed or was never set up.
// If it regresses, WhatsApp stops after the upgrade and nothing says why.
func TestWhatsAppSetUpButNotInstalledIsSaidOnce(t *testing.T) {
	dir := t.TempDir()
	world := func(t *testing.T) (*Session, string) {
		t.Helper()
		sub := t.TempDir()
		t.Setenv("TEND_DATA_DIR", filepath.Join(sub, "data"))
		t.Setenv("TEND_STATE_DIR", filepath.Join(sub, "state"))
		t.Setenv("PATH", filepath.Join(dir, "empty"))
		old := pluginAgents
		t.Cleanup(func() { pluginAgents = old })
		pluginAgents = func() (addons.Agents, error) { return whatsAppAgents{}, nil }
		s := bareSession()
		s.tendPath = filepath.Join(sub, "bin", "tend")
		mustWrite(t, s.tendPath, "#!/bin/sh\n", 0o755)
		return s, filepath.Join(sub, "state")
	}
	const want = "WhatsApp is set up but not installed; install it from Plugins"

	t.Run("never set up", func(t *testing.T) {
		s, _ := world(t)
		if note := s.WhatsAppNote(); note != "" {
			t.Errorf("said %q", note)
		}
	})
	t.Run("its link is kept", func(t *testing.T) {
		s, state := world(t)
		mustWrite(t, filepath.Join(state, "whatsapp", "device.db"), "keys", 0o600)
		if note := s.WhatsAppNote(); note != want {
			t.Errorf("said %q, want %q", note, want)
		}
		if note := s.WhatsAppNote(); note != "" {
			t.Errorf("said twice: %q", note)
		}
	})
	t.Run("an agent has its server", func(t *testing.T) {
		s, _ := world(t)
		pluginAgents = func() (addons.Agents, error) {
			return whatsAppAgents{entries: []mcp.Entry{{Agent: "claude", Name: "WhatsApp"}}}, nil
		}
		if note := s.WhatsAppNote(); note != want {
			t.Errorf("said %q, want %q", note, want)
		}
	})
	t.Run("installed from the store", func(t *testing.T) {
		s, state := world(t)
		mustWrite(t, filepath.Join(state, "whatsapp", "device.db"), "keys", 0o600)
		mustWrite(t, addons.Path("whatsapp", "tend-whatsapp"), "#!/bin/sh\n", 0o755)
		if note := s.WhatsAppNote(); note != "" {
			t.Errorf("said %q with WhatsApp installed", note)
		}
	})
}

// TestAWhatsAppThatCannotTranscribeIsUpdatedFromTheStore: a daemon from
// before transcribing says nothing of it, and the window says what is
// missing: a WhatsApp that transcribes, from the Plugins screen, where
// WhatsApp comes from now. If it regresses, the window sends the person to
// build it from a checkout with make.
func TestAWhatsAppThatCannotTranscribeIsUpdatedFromTheStore(t *testing.T) {
	s := openTest(t)
	d := startFakeDaemon(t)
	d.mu.Lock()
	d.beforeTranscribing = true
	d.mu.Unlock()
	s.ToggleDock("whatsapp")
	var wa *WhatsAppState
	waitFor(t, "the WhatsApp tab", func() bool { wa = waState(s); return wa != nil && wa.Running })
	if len(wa.Transcribe.Missing) != 1 || !strings.Contains(wa.Transcribe.Missing[0], "Plugins") || strings.Contains(wa.Transcribe.Missing[0], "make") {
		t.Errorf("missing: %q; want the Plugins screen named", wa.Transcribe.Missing)
	}
}
