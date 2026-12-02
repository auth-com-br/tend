package mcptools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/auth-com-br/tend/sdk/mcp"
	"github.com/auth-com-br/tend/whatsapp/internal/daemon"
	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// inProcess calls the daemon's Handle directly, through JSON as the socket
// would, so the tools are tested against the real daemon and store.
type inProcess struct{ d *daemon.Daemon }

func (c inProcess) Call(ctx context.Context, method string, params, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	out, err := c.d.Handle(ctx, daemon.Request{ID: "t", Method: method, Params: raw}, nil)
	if err != nil {
		return err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, result)
}

type neverSends struct{ sent int }

func (n *neverSends) Status() daemon.ConnStatus {
	return daemon.ConnStatus{Linked: true, Connected: true}
}
func (n *neverSends) Send(context.Context, string, string, *store.Message) (string, error) {
	n.sent++
	return "X", nil
}
func (n *neverSends) Link(context.Context, string, func(daemon.LinkEvent) error) (string, error) {
	return "", nil
}
func (n *neverSends) Unlink(context.Context) error { return nil }

// DownloadMedia is a picture for an image and a PDF for a document; nothing
// for the rest.
func (n *neverSends) DownloadMedia(_ context.Context, m store.Media) ([]byte, error) {
	switch m.Kind {
	case "image":
		return []byte("\xff\xd8 a jpeg"), nil
	case "document":
		return []byte("%PDF-1.4 a pdf"), nil
	}
	return nil, errors.New("nothing to download here")
}

const maria = "5511988887777@s.whatsapp.net"

func setup(t *testing.T) (*Tools, *neverSends, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	base := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	_ = st.PutMessages(ctx,
		store.Message{Chat: maria, ID: "m1", Sender: maria, SenderName: "Maria", At: base, Text: "Oi, o pedido 123 não chegou"},
		store.Message{Chat: maria, ID: "m2", FromMe: true, At: base.Add(time.Minute), Text: "Vou verificar"},
		store.Message{Chat: "5521977776666@s.whatsapp.net", ID: "j1", At: base.Add(2 * time.Minute), Text: "Bom dia"},
	)
	_ = st.NameChat(ctx, maria, "Maria Souza", false)
	conn := &neverSends{}
	d := daemon.New(st, conn)
	d.MediaDir = filepath.Join(t.TempDir(), "media")
	return &Tools{Daemon: inProcess{d}, By: "p_4", Location: time.UTC}, conn, st
}

func call(t *testing.T, tools *Tools, name string, args map[string]any) string {
	t.Helper()
	out, err := tools.Call(name, args)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

// TestTheToolsAreTheseAndNoneSends: the agent is given list_chats,
// read_chat, search, propose_reply, download_media, transcribe_audio and
// name_chat,
// over tend's MCP framing — none of them sends. If it regresses — a send tool appears — an
// agent can write to a customer without the owner.
func TestTheToolsAreTheseAndNoneSends(t *testing.T) {
	tools, _, _ := setup(t)
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n"
	var out bytes.Buffer
	if err := mcp.Serve(tools, "test", strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"name":"whatsapp"`) {
		t.Fatalf("answers = %q", lines)
	}
	var list struct {
		Result struct {
			Tools []struct{ Name string } `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &list); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); got != "list_chats,read_chat,search,propose_reply,download_media,transcribe_audio,name_chat" {
		t.Fatalf("tools = %s", got)
	}
}

// TestReadingAChatShowsWhoSaidWhatWithIDs: each line has the time, the
// writer (the owner as "owner") and the id a reply can quote. If it
// regresses, an agent cannot tell the customer from the owner, or quote.
func TestReadingAChatShowsWhoSaidWhatWithIDs(t *testing.T) {
	tools, _, _ := setup(t)
	out := call(t, tools, "read_chat", map[string]any{"chat": "Maria"})
	for _, want := range []string{"chat Maria Souza (" + maria + ")", "[2026-11-26 09:00] Maria: Oi, o pedido 123 não chegou (id m1)", "owner: Vou verificar (id m2)"} {
		if !strings.Contains(out, want) {
			t.Errorf("read_chat lacks %q:\n%s", want, out)
		}
	}
	list := call(t, tools, "list_chats", nil)
	if !strings.HasPrefix(list, "(no name) — 5521977776666@s.whatsapp.net") || !strings.Contains(list, "Maria Souza") {
		t.Errorf("list_chats:\n%s", list)
	}
	found := call(t, tools, "search", map[string]any{"query": "nao chegou"})
	if !strings.Contains(found, maria) || !strings.Contains(found, "id m1") {
		t.Errorf("search:\n%s", found)
	}
}

// TestProposeReplyOnlyQueues: propose_reply answers with the reply's id and
// says it is not sent, and nothing is sent. If it regresses, the agent
// believes it answered the customer, or it did.
func TestProposeReplyOnlyQueues(t *testing.T) {
	tools, conn, st := setup(t)
	out := call(t, tools, "propose_reply", map[string]any{"chat": "+55 11 98888-7777", "text": "Já verifiquei, chega amanhã.", "quoted": "m1"})
	if !strings.Contains(out, "reply 1 to Maria Souza") || !strings.Contains(out, "not been sent") {
		t.Errorf("propose_reply said %q", out)
	}
	if conn.sent != 0 {
		t.Fatalf("propose_reply sent %d messages", conn.sent)
	}
	replies, _ := st.Replies(context.Background(), store.Pending)
	if len(replies) != 1 || replies[0].By != "p_4" || replies[0].Quoted != "m1" {
		t.Fatalf("pending = %+v", replies)
	}
}

// TestAnAmbiguousChatIsTheAgentsToResolve: two chats matching is a tool
// error naming both. If it regresses, a reply is proposed to the wrong
// customer.
func TestAnAmbiguousChatIsTheAgentsToResolve(t *testing.T) {
	tools, _, st := setup(t)
	_ = st.NameChat(context.Background(), "5521977776666@s.whatsapp.net", "Mariana", false)
	_, err := tools.Call("propose_reply", map[string]any{"chat": "mari", "text": "oi"})
	if err == nil || !strings.Contains(err.Error(), "Mariana") || !strings.Contains(err.Error(), "Maria Souza") {
		t.Fatalf("err = %v", err)
	}
}

// TestAnImageIsShownAndADocumentGivenByItsPath: download_media hands the
// agent an image to see — and its file — and a document by its path, to
// open; read_chat marks the messages that have media. If it regresses, an
// agent told "[image]" cannot see what the customer sent, or cannot read
// the PDF they asked about.
func TestAnImageIsShownAndADocumentGivenByItsPath(t *testing.T) {
	tools, _, st := setup(t)
	ctx := context.Background()
	at := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	_ = st.PutMessages(ctx,
		store.Message{Chat: maria, ID: "i1", Sender: maria, At: at, Kind: "image", Text: "[image] o painel"},
		store.Message{Chat: maria, ID: "d1", Sender: maria, At: at.Add(time.Minute), Kind: "document", Text: "[document nota.pdf]"})
	for _, m := range []store.Media{
		{Chat: maria, ID: "i1", Kind: "image", Mimetype: "image/jpeg", DirectPath: "/i", MediaKey: []byte("k")},
		{Chat: maria, ID: "d1", Kind: "document", Mimetype: "application/pdf", FileName: "nota.pdf", DirectPath: "/d", MediaKey: []byte("k")},
	} {
		if err := st.PutMedia(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if out := call(t, tools, "read_chat", map[string]any{"chat": "Maria"}); !strings.Contains(out, "[image] o painel (download_media to open it) (id i1)") {
		t.Errorf("read_chat does not mark the image:\n%s", out)
	}

	text, images, err := tools.CallImages("download_media", map[string]any{"chat": "Maria", "id": "i1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 1 || images[0].MimeType != "image/jpeg" || string(images[0].Data) != "\xff\xd8 a jpeg" || !strings.Contains(text, ".jpg") {
		t.Errorf("the image: %q, %+v", text, images)
	}

	text, images, err = tools.CallImages("download_media", map[string]any{"chat": "Maria", "id": "d1"})
	if err != nil {
		t.Fatal(err)
	}
	path := text[strings.LastIndex(text, " ")+1:]
	if len(images) != 0 || filepath.Base(path) != "d1.pdf" {
		t.Errorf("the document: %q, %d images", text, len(images))
	}
	if data, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(data), "%PDF") {
		t.Errorf("the PDF at %s: %q, %v", path, data, err)
	}
}

// TestAnAgentNamesOnlyAChatThatIsANumber: list_chats with unnamed lists
// the chats that are only a number; name_chat names one of them, and the
// name is the chat's from then on; a chat the phone or the owner named is
// refused, as are a blank and a multi-line name. If it regresses, an agent
// renames a customer the owner knows by another name, or cannot help name
// the numbers the owner asked it to.
func TestAnAgentNamesOnlyAChatThatIsANumber(t *testing.T) {
	tools, _, st := setup(t)
	const joao = "5521977776666@s.whatsapp.net"
	if out := call(t, tools, "list_chats", map[string]any{"unnamed": true}); !strings.Contains(out, joao) || strings.Contains(out, "Maria") {
		t.Errorf("unnamed chats: %q", out)
	}
	if out := call(t, tools, "name_chat", map[string]any{"chat": joao, "name": " João (Acme) "}); !strings.Contains(out, `"João (Acme)"`) {
		t.Errorf("name_chat = %q", out)
	}
	c, err := st.ResolveChat(context.Background(), joao)
	if err != nil || c.Name != "João (Acme)" {
		t.Errorf("the chat is called %q (%v)", c.Name, err)
	}
	for _, bad := range []map[string]any{
		{"chat": maria, "name": "Outra"},
		{"chat": joao, "name": "Renamed"},
		{"chat": "5599@s.whatsapp.net", "name": "x"},
	} {
		if _, err := tools.Call("name_chat", bad); err == nil {
			t.Errorf("name_chat %v was taken", bad)
		}
	}
	if _, err := tools.Call("name_chat", map[string]any{"chat": joao, "name": "two\nlines"}); err == nil {
		t.Error("a name of two lines was taken")
	}
	if out := call(t, tools, "list_chats", map[string]any{"unnamed": true}); out != "every chat has a name" {
		t.Errorf("after naming: %q", out)
	}
}

// list_chats with a query finds a group among every chat kept, by its words:
// the agent asked for "Cass-Systems chip" had only the 30 latest chats to look
// through and an exact name to guess (the owner's, 2026-12-02).
func TestAnAgentFindsAGroupByTheNameItWasGiven(t *testing.T) {
	tools, _, st := setup(t)
	_ = st.PutMessages(context.Background(), store.Message{Chat: "120363111@g.us", ID: "g1", At: time.Unix(1, 0), Text: "bom dia"})
	_ = st.NameChat(context.Background(), "120363111@g.us", "CASS SYSTEMS - Chip", false)

	if out := call(t, tools, "list_chats", map[string]any{"query": "Cass-Systems chip"}); !strings.Contains(out, "120363111@g.us") {
		t.Errorf("list_chats query: %s", out)
	}
	if out := call(t, tools, "list_chats", map[string]any{"query": "nada parecido"}); !strings.Contains(out, "no chat or group") {
		t.Errorf("list_chats query with no match: %s", out)
	}
	if out := call(t, tools, "read_chat", map[string]any{"chat": "cass systems chip"}); !strings.Contains(out, "bom dia") {
		t.Errorf("read_chat by words: %s", out)
	}
}
