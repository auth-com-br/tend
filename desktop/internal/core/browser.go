package core

import (
	"bufio"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/auth-com-br/tend/internal/browserext"
	"github.com/auth-com-br/tend/internal/transport"
)

// The window's browser tabs are a browser the session can drive (#74),
// attached as tend's extension attaches an outside Chromium
// (docs/BROWSER.md, "The protocol"): browser.attach on the automation
// socket, and from then on the commands any agent or script sends —
// tend browser open, the MCP server's tools — come to the window: open a
// page in a new browser tab, navigate the one in front, turn element
// picking on or off. What is picked goes back as browser.context, into the
// session's context buffer, from where it is handed to an agent — the
// extension's own path, so an agent cannot tell the two browsers apart.

// browserName is what the window attaches as, which browser.status lists.
const browserName = "tend-desktop"

// AttachBrowser keeps the window attached as a browser while the session is
// open, attaching again when the connection ends (a server handed over, a
// restart). command is called with each command, off the main thread.
func (s *Session) AttachBrowser(command func(action, url string, on bool)) {
	s.mu.Lock()
	s.browserCmd = command
	s.mu.Unlock()
	go func() {
		for {
			// An error is not said: a server older than the browser
			// protocol, or one being handed over, is tried again quietly,
			// and the window's own browser tabs work either way.
			_ = s.attachOnce(command)
			select {
			case <-s.done:
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
}

func (s *Session) attachOnce(command func(action, url string, on bool)) error {
	path, err := transport.APISocketPath(s.name)
	if err != nil {
		return err
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		return err
	}
	go func() {
		<-s.done
		_ = conn.Close()
	}()
	defer conn.Close()
	req, _ := json.Marshal(map[string]any{
		"id": "desktop-browser", "method": "browser.attach",
		// do: this window answers agents' requests (browser.do) too
		"params": map[string]any{"name": browserName, "do": true},
	})
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return err
	}
	r := bufio.NewReaderSize(conn, 1<<16)
	first, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	var reply struct {
		Result struct {
			Type string `json:"type"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(first), &reply); err != nil {
		return err
	}
	if reply.Error != nil {
		return fmt.Errorf("browser.attach: %s", reply.Error.Message)
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		var c struct {
			Type   string          `json:"type"`
			Action string          `json:"action"`
			URL    string          `json:"url"`
			On     bool            `json:"on"`
			ID     string          `json:"id"`
			Op     string          `json:"op"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal([]byte(line), &c) != nil || c.Type != "browser_command" {
			continue
		}
		if c.Action == "do" {
			// An agent's request: the whole of it goes to QML in the url's
			// place, so the bridge's signal needs no new shape (and no new
			// moc), and QML answers with browser.reply.
			req, _ := json.Marshal(map[string]any{"id": c.ID, "op": c.Op, "params": c.Params})
			command("do", string(req), false)
			continue
		}
		command(c.Action, c.URL, c.On)
	}
}

// Picked is what element picking captured on a page: the extension's item.
type Picked struct {
	URL        string            `json:"url"`
	Title      string            `json:"title"`
	Selector   string            `json:"selector"`
	Tag        string            `json:"tag"`
	Text       string            `json:"text"`
	Attributes map[string]string `json:"attributes"`
	Note       string            `json:"note"`
}

// SendPicked hands what was picked to the session's context buffer, as the
// extension does (browser.context, an element from the browser).
func (s *Session) SendPicked(p Picked) error {
	params := map[string]any{
		"kind": "element", "source": "browser", "url": p.URL, "title": p.Title,
		"selector": p.Selector, "tag": p.Tag, "text": p.Text, "attributes": p.Attributes,
	}
	if p.Note != "" {
		params["note"] = p.Note
	}
	_, err := s.apiCall("browser.context", params)
	return err
}

// The scripts the window's tabs run: the agent's side of browser.do, and the
// stand-in for chrome.runtime the extension's picking script needs.
//
//go:embed browseragent.js
var browserAgentJS string

//go:embed browserpick.js
var browserPickShim string

// BrowserScripts are what Browser.qml injects into a page: agent, for an
// agent's request, and pick, the extension's picking with its stand-in.
func BrowserScripts() (agent, pick string) {
	content, err := browserext.ContentScript()
	if err != nil {
		return browserAgentJS, ""
	}
	return browserAgentJS, browserPickShim + "\n" + string(content)
}

// BrowserReply is the window's answer to an agent's request, as QML sends it
// (Bridge.call "browser.reply"): a result or an error, or, for a screenshot,
// the file QML saved the picture in, which is read here, sent as base64 and
// removed.
type BrowserReply struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
	File   string `json:"file,omitempty"`
	URL    string `json:"url,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// SendBrowserReply hands the server the answer to request r.ID.
func (s *Session) SendBrowserReply(r BrowserReply) error {
	if r.File != "" {
		data, err := os.ReadFile(r.File)
		_ = os.Remove(r.File)
		if err != nil {
			r.Error = "the screenshot was not saved: " + err.Error()
		} else {
			mime := "image/png"
			if strings.HasSuffix(r.File, ".jpg") {
				mime = "image/jpeg"
			}
			r.Result = map[string]any{"data": base64.StdEncoding.EncodeToString(data), "mime": mime, "url": r.URL, "width": r.Width, "height": r.Height}
		}
	}
	params := map[string]any{"id": r.ID}
	if r.Error != "" {
		params["error"] = r.Error
	} else {
		params["result"] = r.Result
	}
	_, err := s.apiCall("browser.reply", params)
	return err
}

// ShotPath is a new file for a screenshot, in a directory of the window's
// own: QML saves the picture there and SendBrowserReply takes it.
func ShotPath() (string, error) {
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("tend-desktop-%d", os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "shot-*.png")
	if err != nil {
		return "", err
	}
	name := f.Name()
	_ = f.Close()
	return name, nil
}

// SendPickedItems hands the session the items picked with the extension's
// picking (several, with the message over them), as the extension does:
// browser.context, without the page's own id and sent marks.
func (s *Session) SendPickedItems(raw []byte) (int, error) {
	var in struct {
		Items   []map[string]any `json:"items"`
		Message string           `json:"message"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return 0, err
	}
	items := make([]map[string]any, 0, len(in.Items))
	for _, it := range in.Items {
		delete(it, "id")
		delete(it, "sent")
		items = append(items, it)
	}
	if len(items) == 0 && strings.TrimSpace(in.Message) == "" {
		return 0, fmt.Errorf("nothing picked")
	}
	_, err := s.apiCall("browser.context", map[string]any{"items": items, "message": in.Message})
	return len(items), err
}

// BrowserCall is a call from the window's browser tabs, as QML makes it
// (Bridge.call): browser.reply, an agent's answer, and browser.context,
// what was picked. ok is false for any other method. said is for the
// status line. They are decoded here, not with the window's other calls,
// whose arguments take id as a number: a request's id is "b3", and the
// first answer the real window sent was refused for it.
func (s *Session) BrowserCall(method string, raw []byte) (said string, ok bool, err error) {
	switch method {
	case "browser.reply":
		var r BrowserReply
		if err := json.Unmarshal(raw, &r); err != nil {
			return "", true, fmt.Errorf("%s: %w", method, err)
		}
		return "", true, s.SendBrowserReply(r)
	case "browser.context":
		n, err := s.SendPickedItems(raw)
		if err != nil {
			return "", true, err
		}
		// Any send, one element or all: the context screen opens on it, as
		// the terminal's
		// panel does when the extension sends: it is where it is looked
		// over and handed to an agent. Without it the send went and nothing
		// said so but the status line, and the owner sent one element
		// three times (2026-12-03) — and again, one element sent on its own,
		// when only Send all opened it. It is this window's own send, so the
		// keyboard is not taken from a pane being typed in — the reason a
		// capture from elsewhere does not open it (EventContextArrived).
		s.OpenPanel("context")
		return fmt.Sprintf("%d picked — in the context screen; send it to an agent from there", n), true, nil
	}
	return "", false, nil
}
