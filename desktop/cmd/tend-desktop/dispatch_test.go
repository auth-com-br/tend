package main

import (
	"encoding/json"
	"testing"

	"github.com/auth-com-br/tend/desktop/internal/core"
)

// TestCallsWithNamesAsIdsAreDecoded: an agent's, a session's and a plugin's
// id is a name, a task's a number. The common arguments read every call's
// "id" before the switch, and as a number they refused the names, so the
// agents and sessions screens' actions failed. If it regresses, those
// screens do nothing when clicked.
func TestCallsWithNamesAsIdsAreDecoded(t *testing.T) {
	for _, raw := range []string{
		`{"do":"choose","id":"claude"}`,
		`{"do":"resume","id":"abc-123"}`,
		`{"do":"install","id":"whatsapp","accept":true}`,
	} {
		var a callArgs
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if _, err := a.numericID(); err == nil {
			t.Errorf("%s: a name read as a number", raw)
		}
	}
	var ag core.AgentsAction
	var ss core.SessionsAction
	var st core.StoreAction
	for raw, into := range map[string]any{
		`{"do":"choose","id":"claude"}`:    &ag,
		`{"do":"resume","id":"abc-123"}`:   &ss,
		`{"do":"install","id":"whatsapp"}`: &st,
	} {
		if err := json.Unmarshal([]byte(raw), into); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	if ag.ID != "claude" || ss.ID != "abc-123" || st.ID != "whatsapp" {
		t.Errorf("ids = %q %q %q", ag.ID, ss.ID, st.ID)
	}
	var task callArgs
	if err := json.Unmarshal([]byte(`{"id":42,"status":"done"}`), &task); err != nil {
		t.Fatal(err)
	}
	if n, err := task.numericID(); err != nil || n != 42 {
		t.Errorf("numeric id = %d, %v", n, err)
	}
}
