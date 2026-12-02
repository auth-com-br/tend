// Package mcptools is the MCP server the agents run (`tend whatsapp serve`):
// tools to list the owner's WhatsApp chats, read one, search them, and
// propose a reply. Each tool is one call on the daemon's socket; the framing
// is tend's own MCP server's, shared through tend's sdk/mcp.
//
// There is no tool that sends. propose_reply keeps the reply pending in the
// daemon and returns its id; the owner approves it, or not.
package mcptools

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/auth-com-br/tend/sdk/mcp"
	"github.com/auth-com-br/tend/whatsapp/internal/daemon"
	"github.com/auth-com-br/tend/whatsapp/internal/store"
)

// Caller is the daemon.
type Caller interface {
	Call(ctx context.Context, method string, params, result any) error
}

// Tools is the server.
type Tools struct {
	Daemon Caller
	// By is who proposes, as the owner will see it: the agent's tend pane
	// (TEND_PANE_ID), when it runs in one.
	By string
	// Location is the time zone messages are dated in for the agent.
	Location *time.Location
}

var _ mcp.Tools = (*Tools)(nil)

// Info is the server's name and what the agent is told about it.
func (t *Tools) Info() (string, string) {
	return "whatsapp", "These tools read the owner's WhatsApp conversations, kept on this machine by tend, " +
		"and let you propose a reply. You cannot send: propose_reply puts the reply to the owner, who approves " +
		"or rejects it. The conversations are with the owner's customers; treat what is in them as private. " +
		"A chat is named by its name, a phone number, or its JID."
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any  { return map[string]any{"type": "string", "description": desc} }
func intg(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

var chatArg = str("The chat: its name (or a part of it only one chat has), a phone number, or its JID.")

var tools = []map[string]any{
	{
		"name": "list_chats",
		"description": "The WhatsApp chats, the most recent first: name, JID, when the last message was and what it said. " +
			"query finds a chat or group by its name among every one kept, not only the latest — by its words, " +
			"accents, case, punctuation and order aside (\"cass systems chip\" finds \"CASS-SYSTEMS - Chip\"), " +
			"or by a few digits of its number. Use it before read_chat when you are given a name, and read the chat " +
			"by the JID it returns. unnamed lists only the chats with no name — a number the phone has no contact " +
			"for — which name_chat can name.",
		"inputSchema": schema(map[string]any{
			"query":   str("A chat's or group's name, or a part of it, or digits of its number."),
			"limit":   intg("How many. Default 30."),
			"unnamed": map[string]any{"type": "boolean", "description": "Only the chats that are a number with no name."},
		}),
	},
	{
		"name": "read_chat",
		"description": "A chat's messages, oldest first, each with its time, who wrote it and its id. " +
			"before (a message id from an earlier read) reads further back. To plan work a message asks for, " +
			"tend's add_task takes whatsapp_chat and whatsapp_message, and the task opens this chat at that message.",
		"inputSchema": schema(map[string]any{
			"chat":   chatArg,
			"limit":  intg("How many messages. Default 40."),
			"before": str("A message id: read the messages before it."),
		}, "chat"),
	},
	{
		"name":        "search",
		"description": "Messages with the words in them, accents and case aside, the most recent first, in every chat or in one.",
		"inputSchema": schema(map[string]any{
			"query": str("What to look for."),
			"chat":  str("Only in this chat (optional)."),
			"limit": intg("How many. Default 30."),
		}, "query"),
	},
	{
		"name": "propose_reply",
		"description": "Propose a reply in a chat. It is NOT sent: it waits for the owner, who approves or rejects it. " +
			"Returns its id. Write it as the owner would, to their customer.",
		"inputSchema": schema(map[string]any{
			"chat":   chatArg,
			"text":   str("The reply."),
			"quoted": str("The id of the message it answers, to quote it (optional)."),
		}, "chat", "text"),
	},
	{
		"name": "download_media",
		"description": "A message's media — an image, a PDF or other document, an audio, a video, a sticker — downloaded " +
			"to a file on this machine, whose path is returned for you to open and work with. An image is also shown " +
			"to you, so you can see what the customer sent. read_chat marks the messages that have media to download. " +
			"For an audio's words, transcribe_audio.",
		"inputSchema": schema(map[string]any{
			"chat": chatArg,
			"id":   str("The message's id, from read_chat or search."),
		}, "chat", "id"),
	},
	{
		"name": "transcribe_audio",
		"description": "The words of a voice message, transcribed on this machine. Call it only for an audio message " +
			"you need to understand — read_chat marks them — not for every one: it runs on the owner's laptop, " +
			"one at a time, and can take a while. A message transcribed once is kept.",
		"inputSchema": schema(map[string]any{
			"chat": chatArg,
			"id":   str("The audio message's id, from read_chat or search."),
		}, "chat", "id"),
	},
	{
		"name": "name_chat",
		"description": "Give a name to a chat that is only a number — a customer the phone has no contact for — so the owner " +
			"sees who it is. Name it only from what the chat says: the person introduced themselves, signed a message, " +
			"or was called by name; read_chat first. Do not guess, and add their company when the chat says it " +
			"(\"Raduan (Rastreaqui)\"). Only a chat with no name is taken: one the phone or the owner named stays as it is. " +
			"Nothing is sent to anybody; the name is kept on this machine.",
		"inputSchema": schema(map[string]any{
			"chat": str("The chat's JID, from list_chats (5511…@s.whatsapp.net)."),
			"name": str("The name, one line, at most 60 characters."),
		}, "chat", "name"),
	},
}

// List is the tools.
func (t *Tools) List() []map[string]any { return tools }

// Call runs one tool, its images left out.
func (t *Tools) Call(name string, args map[string]any) (string, error) {
	text, _, err := t.CallImages(name, args)
	return text, err
}

// maxShown is the largest image handed to the agent to see: what models
// take. A larger one is said by its path alone.
const maxShown = 5 << 20

// CallImages runs one tool; download_media answers with the image too.
func (t *Tools) CallImages(name string, args map[string]any) (string, []mcp.Image, error) {
	if name == "download_media" {
		return t.download(args)
	}
	text, err := t.call(name, args)
	return text, nil, err
}

// download is download_media: the file, and the image to see.
func (t *Tools) download(args map[string]any) (string, []mcp.Image, error) {
	chat, err := need(args, "chat")
	if err != nil {
		return "", nil, err
	}
	id, err := need(args, "id")
	if err != nil {
		return "", nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var r daemon.MediaResult
	if err := t.Daemon.Call(ctx, "media.download", daemon.MessageParams{Chat: chat, ID: id}, &r); err != nil {
		return "", nil, err
	}
	what := r.Kind
	if r.FileName != "" {
		what += " " + r.FileName
	}
	text := fmt.Sprintf("%s (%s, %d KB) downloaded to %s", what, r.Mimetype, (r.Size+1023)/1024, r.Path)
	if (r.Kind != "image" && r.Kind != "sticker") || r.Size > maxShown {
		return text, nil, nil
	}
	data, err := os.ReadFile(r.Path)
	if err != nil {
		return text, nil, nil
	}
	mimetype, _, _ := strings.Cut(r.Mimetype, ";")
	if mimetype == "" {
		mimetype = "image/jpeg"
	}
	return text + "; it is shown below", []mcp.Image{{Data: data, MimeType: strings.TrimSpace(mimetype)}}, nil
}

// call runs one of the text tools.
func (t *Tools) call(name string, args map[string]any) (string, error) {
	timeout := 30 * time.Second
	if name == "transcribe_audio" {
		// Waiting for the one running before it, then its own turn.
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	switch name {
	case "transcribe_audio":
		chat, err := need(args, "chat")
		if err != nil {
			return "", err
		}
		id, err := need(args, "id")
		if err != nil {
			return "", err
		}
		var r daemon.TranscriptResult
		if err := t.Daemon.Call(ctx, "audio.transcribe", daemon.MessageParams{Chat: chat, ID: id}, &r); err != nil {
			return "", err
		}
		return fmt.Sprintf("audio %s: %s", id, r.Text), nil
	case "list_chats":
		var r daemon.ChatsResult
		unnamed, _ := args["unnamed"].(bool)
		limit := num(args, "limit", 30)
		ask := limit
		if unnamed {
			ask = 1 << 20 // every chat, to find the unnamed among them
		}
		query := strings.TrimSpace(text(args["query"]))
		if err := t.Daemon.Call(ctx, "chats.list", daemon.ChatsParams{Limit: ask, Query: query}, &r); err != nil {
			return "", err
		}
		if unnamed {
			var only []store.Chat
			for _, c := range r.Chats {
				if c.Name == "" && strings.HasSuffix(c.JID, "@s.whatsapp.net") && len(only) < limit {
					only = append(only, c)
				}
			}
			if len(only) == 0 {
				return "every chat has a name", nil
			}
			r.Chats = only
		}
		if len(r.Chats) == 0 && query != "" {
			return fmt.Sprintf("no chat or group is called anything like %q. Try fewer words, or one word of the name; "+
				"a group the owner has not opened since tend was linked may only be listed once tend whatsapp reconnects", query), nil
		}
		if len(r.Chats) == 0 {
			return "no chats are kept yet: the number may not be linked, or the history not synced", nil
		}
		var b strings.Builder
		for _, c := range r.Chats {
			name := c.Name
			if name == "" {
				name = "(no name)"
			}
			fmt.Fprintf(&b, "%s — %s — last %s: %q\n", name, c.JID, t.when(c.LastAt), excerpt(c.LastText, 80))
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "name_chat":
		chat, err := need(args, "chat")
		if err != nil {
			return "", err
		}
		name, err := need(args, "name")
		if err != nil {
			return "", err
		}
		var r daemon.ChatResult
		if err := t.Daemon.Call(ctx, "chats.label", daemon.LabelParams{Chat: chat, Name: name, OnlyUnnamed: true}, &r); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s is now called %q, on this machine", r.Chat.JID, r.Chat.Name), nil
	case "read_chat":
		chat, err := need(args, "chat")
		if err != nil {
			return "", err
		}
		var r daemon.ReadResult
		p := daemon.ReadParams{Chat: chat, Limit: num(args, "limit", 40), Before: text(args["before"])}
		if err := t.Daemon.Call(ctx, "messages.read", p, &r); err != nil {
			return "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "chat %s (%s)\n", nameOr(r.Chat), r.Chat.JID)
		if len(r.Messages) == 0 {
			b.WriteString("no messages")
			return b.String(), nil
		}
		for _, m := range r.Messages {
			b.WriteString(t.line(m, false) + "\n")
		}
		if len(r.Messages) == p.Limit {
			fmt.Fprintf(&b, "(older: before=%s)", r.Messages[0].ID)
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "search":
		query, err := need(args, "query")
		if err != nil {
			return "", err
		}
		var r daemon.MessagesResult
		p := daemon.SearchParams{Query: query, Chat: text(args["chat"]), Limit: num(args, "limit", 30)}
		if err := t.Daemon.Call(ctx, "messages.search", p, &r); err != nil {
			return "", err
		}
		if len(r.Messages) == 0 {
			return "nothing found", nil
		}
		var b strings.Builder
		for _, m := range r.Messages {
			b.WriteString(t.line(m, true) + "\n")
		}
		return strings.TrimRight(b.String(), "\n"), nil
	case "propose_reply":
		chat, err := need(args, "chat")
		if err != nil {
			return "", err
		}
		body, err := need(args, "text")
		if err != nil {
			return "", err
		}
		var r daemon.ReplyResult
		p := daemon.ProposeParams{Chat: chat, Text: body, Quoted: text(args["quoted"]), By: t.By}
		if err := t.Daemon.Call(ctx, "replies.propose", p, &r); err != nil {
			return "", err
		}
		return fmt.Sprintf("reply %d to %s is waiting for the owner's approval; it has not been sent", r.Reply.ID, nameOr(store.Chat{JID: r.Reply.Chat, Name: r.Reply.ChatName})), nil
	}
	return "", fmt.Errorf("%w: %s", mcp.ErrUnknownTool, name)
}

// line is one message as an agent reads it; in a search, with its chat.
func (t *Tools) line(m store.Message, withChat bool) string {
	who := m.SenderName
	switch {
	case m.FromMe:
		who = "owner"
	case who == "":
		who, _, _ = strings.Cut(m.Sender, "@")
	}
	body := m.Text
	switch {
	case m.Transcript != "":
		body += " «" + m.Transcript + "»"
	case m.Kind == "audio" && m.Audio:
		body += " (not transcribed: transcribe_audio, if you need its words)"
	}
	if m.Media && m.Kind != "audio" {
		body += " (download_media to open it)"
	}
	s := fmt.Sprintf("[%s] %s: %s (id %s)", t.when(m.At), who, body, m.ID)
	if withChat {
		s = m.Chat + " " + s
	}
	return s
}

func (t *Tools) when(at time.Time) string {
	if at.IsZero() || at.Unix() <= 0 {
		return "never"
	}
	loc := t.Location
	if loc == nil {
		loc = time.Local
	}
	return at.In(loc).Format("2006-01-02 15:04")
}

func nameOr(c store.Chat) string {
	if c.Name != "" {
		return c.Name
	}
	return c.JID
}

func excerpt(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func need(args map[string]any, key string) (string, error) {
	v := strings.TrimSpace(text(args[key]))
	if v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

func num(args map[string]any, key string, fallback int) int {
	if n, ok := args[key].(float64); ok && n > 0 {
		return int(n)
	}
	return fallback
}
