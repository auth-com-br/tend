package mcpserve

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// TestAnAgentDrivesTheBrowserThroughBrowserDo: each browser tool is one
// browser.do with its op and the arguments the agent gave, and a snapshot
// comes back as the text the browser made. If it regresses, an agent's click
// goes to the wrong op, or loses the ref it named.
func TestAnAgentDrivesTheBrowserThroughBrowserDo(t *testing.T) {
	api := &fakeAPI{answers: map[string]map[string]any{
		"browser.do": {"type": "browser_result", "result": map[string]any{"elements": 2, "title": "Login", "url": "https://example.com/",
			"text": "Page: Login\nURL: https://example.com/\n\n[@e1] button \"Sign in\"\n[@e2] textbox \"Email\""}},
	}}
	s := &Server{API: api}
	out, err := s.Call("browser_snapshot", map[string]any{})
	if err != nil || !strings.HasPrefix(out, "Page: Login") || !strings.Contains(out, `[@e1] button "Sign in"`) {
		t.Fatalf("snapshot: %q %v", out, err)
	}
	if _, err := s.Call("browser_type", map[string]any{"ref": "@e2", "text": "maria@example.com", "submit": true}); err != nil {
		t.Fatal(err)
	}
	last := api.calls[len(api.calls)-1]
	for _, want := range []string{`"op":"type"`, `"ref":"@e2"`, `"text":"maria@example.com"`, `"submit":true`} {
		if !strings.Contains(last, want) {
			t.Errorf("type sent %s, missing %s", last, want)
		}
	}
	if _, err := s.Call("browser_open", map[string]any{"url": "https://example.com", "new_tab": false}); err != nil {
		t.Fatal(err)
	}
	if last := api.calls[len(api.calls)-1]; !strings.Contains(last, `"op":"navigate"`) {
		t.Errorf("open in the tab in front sent %s", last)
	}
	if _, err := s.Call("browser_history", map[string]any{"action": "format"}); err == nil {
		t.Error("an unknown history action is refused before reaching the browser")
	}
}

// TestTheScreenshotIsAnImageTheAgentSees: browser_screenshot answers with
// the picture as an image, not base64 text. If it regresses, the agent gets
// a wall of characters instead of seeing the page.
func TestTheScreenshotIsAnImageTheAgentSees(t *testing.T) {
	png := []byte("\x89PNG fake")
	api := &fakeAPI{answers: map[string]map[string]any{
		"browser.do": {"result": map[string]any{"data": base64.StdEncoding.EncodeToString(png), "mime": "image/png", "url": "https://example.com", "width": 800, "height": 600}},
	}}
	s := &Server{API: api}
	out, imgs, err := s.CallImages("browser_screenshot", map[string]any{})
	if err != nil || len(imgs) != 1 || string(imgs[0].Data) != string(png) || imgs[0].MimeType != "image/png" {
		t.Fatalf("got %q %d images %v", out, len(imgs), err)
	}
	if !strings.Contains(out, "example.com") {
		t.Errorf("caption %q", out)
	}
}

// TestNoBrowserIsSaidPlainly: with no window to drive, the tool says why.
// If it regresses, an agent sees an empty answer and keeps trying.
func TestNoBrowserIsSaidPlainly(t *testing.T) {
	api := &fakeAPI{fail: map[string]error{"browser.do": errors.New("no_browser: no browser that agents can drive is attached")}}
	s := &Server{API: api}
	if _, err := s.Call("browser_tabs", nil); err == nil || !strings.Contains(err.Error(), "no browser") {
		t.Fatalf("got %v", err)
	}
}
