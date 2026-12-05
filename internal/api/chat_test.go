package api

import (
	"encoding/json"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

// TestTheHelperReportsAndTakesOverTheSocket: a chat pane's helper reports
// its chat and takes what windows said over the automation socket, and is
// woken by pane.chat_input on a stream filtered to its pane. If it
// regresses, `tend acp` cannot reach the server at all.
func TestTheHelperReportsAndTakesOverTheSocket(t *testing.T) {
	h := start(t)
	a := New(h.srv, "test-build", []string{"/bin/sh"})
	pane := PaneID(h.pane)
	report := `{"id":"1","method":"pane.chat_report","params":{"pane_id":"` + pane +
		`","report":{"reset":true,"agent":"claude","messages":[{"id":"acp-1","role":"user","blocks":[{"type":"text","text":"hi"}]}]}}}`
	if r := h.call(t, report); r["error"] != nil {
		t.Fatalf("report: %v", r)
	}
	tr, err := h.srv.PaneTranscript(proto.PaneTranscriptParams{Pane: uint64(h.pane)})
	if err != nil || len(tr.Messages) != 1 || tr.Agent != "claude" {
		t.Fatalf("transcript %+v %v", tr, err)
	}

	var pend pending
	params, _ := json.Marshal(map[string]any{"kinds": []string{"pane.chat_input"}, "pane_id": pane})
	if _, err := a.call(Request{ID: "2", Method: MethodEventsSubscribe, Params: params}, &pend); err != nil {
		t.Fatal(err)
	}
	if err := h.srv.ChatSend(proto.PaneChatSendParams{Pane: uint64(h.pane), Text: "go"}); err != nil {
		t.Fatal(err)
	}
	if ev := streamLine(t, pend.stream); ev["event"] != "pane.chat_input" || ev["pane_id"] != pane {
		t.Errorf("woken by %v", ev)
	}
	r := h.call(t, `{"id":"3","method":"pane.chat_take","params":{"pane_id":"`+pane+`"}}`)
	res, _ := r["result"].(map[string]any)
	inputs, _ := res["inputs"].([]any)
	if len(inputs) != 1 || inputs[0].(map[string]any)["text"] != "go" {
		t.Errorf("took %v", r)
	}
}
