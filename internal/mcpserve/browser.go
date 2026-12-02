package mcpserve

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The browser tools: an agent drives tend-desktop's browser tabs through
// browser.do (server/browserdo.go), the way it would drive a browser of its
// own — read the page, take a snapshot of what can be acted on, click, type,
// press keys, scroll, run a script, take a screenshot it then sees. The tabs
// are the owner's window, signed in where the owner signed in; the owner
// chose (2026-12-01) that agents do this without asking each time, and the
// window shows on the tab when an agent is driving it.

var tabID = map[string]any{"type": "integer", "description": "The browser tab, from browser_tabs; the one in front when left out."}

var refOrSelector = map[string]any{
	"ref":      str("An element's ref from browser_snapshot (@e3). Refs last until the next snapshot or page change."),
	"selector": str("A CSS selector, when there is no ref."),
}

func withTab(props map[string]any) map[string]any {
	props["tab_id"] = tabID
	return props
}

func merge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

var browserTools = []map[string]any{
	{
		"name":        "browser_tabs",
		"description": "The browser tabs open in tend-desktop: each tab's id, title, address, whether it is in front and loading. Start here.",
		"inputSchema": schema(map[string]any{}),
	},
	{
		"name":        "browser_open",
		"description": "Open a page in tend-desktop's browser, in a new tab (the default) or in the tab in front. Waits for the page to load.",
		"inputSchema": schema(map[string]any{
			"url":     str("The page: http(s)://…"),
			"new_tab": map[string]any{"type": "boolean", "description": "true (default): a new tab; false: the tab in front goes there."},
		}, "url"),
	},
	{
		"name":        "browser_snapshot",
		"description": "What can be seen and acted on in the page, as lines with refs: [@e3] button \"Sign in\", [@e4] textbox \"Email\" value=\"\", headings and links. Use the refs with browser_click, browser_type, browser_select and browser_hover. Take a new one after the page changes.",
		"inputSchema": schema(withTab(map[string]any{})),
	},
	{
		"name":        "browser_read",
		"description": "The page's text, its title and address: what a person reading it would see.",
		"inputSchema": schema(withTab(map[string]any{
			"max_chars": map[string]any{"type": "integer", "description": "Cut the text at this many characters (default 20000)."},
		})),
	},
	{
		"name":        "browser_click",
		"description": "Click an element: by its ref from browser_snapshot, or a CSS selector. Answers with the address after the click.",
		"inputSchema": schema(withTab(merge(refOrSelector, map[string]any{}))),
	},
	{
		"name":        "browser_type",
		"description": "Type text into a field (by ref or selector), replacing what is there unless append is true. submit presses Enter after.",
		"inputSchema": schema(withTab(merge(refOrSelector, map[string]any{
			"text":   str("What to type."),
			"submit": map[string]any{"type": "boolean", "description": "Press Enter after typing."},
			"append": map[string]any{"type": "boolean", "description": "Add to what the field holds instead of replacing it."},
		})), "text"),
	},
	{
		"name":        "browser_select",
		"description": "Choose an option of a <select> (by ref or selector), by its value or the text shown.",
		"inputSchema": schema(withTab(merge(refOrSelector, map[string]any{"value": str("The option's value or its text.")})), "value"),
	},
	{
		"name":        "browser_hover",
		"description": "Move the pointer over an element (by ref or selector), for menus that open on hover.",
		"inputSchema": schema(withTab(merge(refOrSelector, map[string]any{}))),
	},
	{
		"name":        "browser_press",
		"description": "Press a key in the page, on the element with the focus: Enter, Tab, Escape, Backspace, ArrowDown, a letter… With modifiers as Control+a.",
		"inputSchema": schema(withTab(map[string]any{"key": str("The key, as Enter or Control+a.")}), "key"),
	},
	{
		"name":        "browser_scroll",
		"description": "Scroll the page: down, up, top or bottom, or bring an element (ref or selector) into view.",
		"inputSchema": schema(withTab(merge(refOrSelector, map[string]any{"direction": str("down, up, top or bottom.")}))),
	},
	{
		"name":        "browser_wait",
		"description": "Wait until the page shows some text, or an element matching a selector, is there (or the page has loaded, with neither).",
		"inputSchema": schema(withTab(map[string]any{
			"text":            str("Text to wait for."),
			"selector":        str("A CSS selector to wait for."),
			"timeout_seconds": map[string]any{"type": "number", "description": "How long to wait (default 15)."},
		})),
	},
	{
		"name":        "browser_screenshot",
		"description": "A picture of the tab as it is on screen, which you then see.",
		"inputSchema": schema(withTab(map[string]any{})),
	},
	{
		"name":        "browser_eval",
		"description": "Run JavaScript in the page and answer with its result (the value of the last expression, as JSON). The page is the owner's, signed in: do only what the task needs.",
		"inputSchema": schema(withTab(map[string]any{"script": str("The script.")}), "script"),
	},
	{
		"name":        "browser_history",
		"description": "Go back, forward or reload the tab.",
		"inputSchema": schema(withTab(map[string]any{"action": str("back, forward or reload.")}), "action"),
	},
	{
		"name":        "browser_tab",
		"description": "Bring a tab to the front, or close it.",
		"inputSchema": schema(map[string]any{
			"tab_id": tabID,
			"action": str("select or close."),
		}, "tab_id", "action"),
	},
}

func init() { tools = append(tools, browserTools...) }

// browserTimeout is how long a request waits: a page that loads slowly is
// still a page, but an agent's call must end.
const browserTimeout = 45 * time.Second

// do is one browser.do and its result, decoded.
func (s *Server) do(op string, params map[string]any, timeout time.Duration) (any, error) {
	if timeout <= 0 {
		timeout = browserTimeout
	}
	r, err := s.API.Call("browser.do", map[string]any{"op": op, "params": params, "timeout_ms": timeout.Milliseconds() + 5000})
	if err != nil {
		return nil, err
	}
	return r["result"], nil
}

// pass copies the arguments a browser op takes, as the agent gave them.
func pass(args map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := args[k]; ok && v != nil && v != "" {
			out[k] = v
		}
	}
	return out
}

// browserCall runs a browser tool; ok is false for a name that is not one.
func (s *Server) browserCall(name string, args map[string]any) (string, []Image, bool, error) {
	var op string
	var params map[string]any
	timeout := browserTimeout
	switch name {
	case "browser_tabs":
		op = "tabs"
	case "browser_open":
		url, err := need(args, "url")
		if err != nil {
			return "", nil, true, err
		}
		op, params = "open", map[string]any{"url": url}
		if b, ok := args["new_tab"].(bool); ok && !b {
			op = "navigate"
		}
	case "browser_snapshot":
		op, params = "snapshot", pass(args, "tab_id")
	case "browser_read":
		op, params = "read", pass(args, "tab_id", "max_chars")
	case "browser_click":
		op, params = "click", pass(args, "tab_id", "ref", "selector")
	case "browser_type":
		op, params = "type", pass(args, "tab_id", "ref", "selector", "text", "submit", "append")
	case "browser_select":
		op, params = "select", pass(args, "tab_id", "ref", "selector", "value")
	case "browser_hover":
		op, params = "hover", pass(args, "tab_id", "ref", "selector")
	case "browser_press":
		op, params = "press", pass(args, "tab_id", "key")
	case "browser_scroll":
		op, params = "scroll", pass(args, "tab_id", "ref", "selector", "direction")
	case "browser_wait":
		op, params = "wait", pass(args, "tab_id", "text", "selector")
		wait := 15 * time.Second
		if n, ok := args["timeout_seconds"].(float64); ok && n > 0 {
			wait = time.Duration(n * float64(time.Second))
		}
		params["timeout_ms"] = wait.Milliseconds()
		timeout = wait + 5*time.Second
	case "browser_screenshot":
		op, params = "screenshot", pass(args, "tab_id")
	case "browser_eval":
		op, params = "eval", pass(args, "tab_id", "script")
	case "browser_history":
		action := text(args["action"])
		switch action {
		case "back", "forward", "reload":
		default:
			return "", nil, true, errors.New("action is back, forward or reload")
		}
		op, params = action, pass(args, "tab_id")
	case "browser_tab":
		op, params = "tab", pass(args, "tab_id", "action")
	default:
		return "", nil, false, nil
	}
	if params == nil {
		params = map[string]any{}
	}
	res, err := s.do(op, params, timeout)
	if err != nil {
		return "", nil, true, err
	}
	if op == "screenshot" {
		m, _ := res.(map[string]any)
		data, err := base64.StdEncoding.DecodeString(text(m["data"]))
		if err != nil || len(data) == 0 {
			return "", nil, true, errors.New("the browser sent no picture")
		}
		mime := text(m["mime"])
		if mime == "" {
			mime = "image/png"
		}
		return fmt.Sprintf("screenshot of %s (%v×%v)", text(m["url"]), m["width"], m["height"]), []Image{{Data: data, MimeType: mime}}, true, nil
	}
	return browserText(res), nil, true, nil
}

// browserText is a result as the agent reads it: a text as it is (the
// snapshot, the page's words), anything else as JSON. The snapshot's text
// already starts with the page's title and address; the page's words get
// them put first.
func browserText(res any) string {
	switch v := res.(type) {
	case string:
		return v
	case map[string]any:
		if t, ok := v["text"].(string); ok {
			if strings.HasPrefix(t, "Page: ") {
				return t
			}
			head := ""
			if title, ok := v["title"].(string); ok && title != "" {
				head = title + "\n"
			}
			if url, ok := v["url"].(string); ok && url != "" {
				head += url + "\n"
			}
			if head != "" {
				return head + "\n" + t
			}
			return t
		}
	}
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Sprint(res)
	}
	return strings.TrimSpace(string(b))
}

// CallImages is Call for a tool that may answer with a picture: the
// browser's screenshot.
func (s *Server) CallImages(name string, args map[string]any) (string, []Image, error) {
	if out, imgs, ok, err := s.browserCall(name, args); ok {
		return out, imgs, err
	}
	out, err := s.call(name, args)
	return out, nil, err
}
