package plugin

import (
	"encoding/json"
	"testing"
)

// TestAPluginReadsWhatTendToldIt: every variable tend sets for a command is
// read into Env under the name tend sets it by. If it regresses, a plugin
// built outside this repository looks for its state in the wrong place, or
// calls the default session instead of the one that ran it.
func TestAPluginReadsWhatTendToldIt(t *testing.T) {
	for name, value := range map[string]string{
		"TEND_PLUGIN_ID":           "tend.calendar",
		"TEND_PLUGIN_ROOT":         "/p",
		"TEND_PLUGIN_CONFIG_DIR":   "/c",
		"TEND_PLUGIN_STATE_DIR":    "/s",
		"TEND_SOCKET_PATH":         "/run/api.sock",
		"TEND_PANE_ID":             "p_3",
		"TEND_PLUGIN_EVENT":        "task.changed",
		"TEND_PLUGIN_EVENT_JSON":   `{"task_id":"t_1"}`,
		"TEND_PLUGIN_CONTEXT_JSON": `{"workspace_id":"w_1"}`,
	} {
		t.Setenv(name, value)
	}
	e := FromEnv()
	if !e.FromTend() || e.ID != "tend.calendar" || e.Root != "/p" || e.ConfigDir != "/c" || e.StateDir != "/s" ||
		e.SocketPath != "/run/api.sock" || e.PaneID != "p_3" || e.Event != "task.changed" {
		t.Fatalf("read %+v", e)
	}
	var ev struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(e.EventJSON, &ev); err != nil || ev.TaskID != "t_1" {
		t.Errorf("event %s: %v", e.EventJSON, err)
	}
}

// TestACommandRunByHandKnowsItWasNot: outside tend nothing is set, and the
// JSON fields are nil rather than empty, which json.Unmarshal would refuse.
// If it regresses, `tend-calendar` run from a shell fails to start on an
// "unexpected end of JSON input".
func TestACommandRunByHandKnowsItWasNot(t *testing.T) {
	t.Setenv("TEND_PLUGIN_ID", "")
	t.Setenv("TEND_PLUGIN_EVENT_JSON", "")
	t.Setenv("TEND_PLUGIN_CONTEXT_JSON", "")
	e := FromEnv()
	if e.FromTend() || e.EventJSON != nil || e.Context != nil {
		t.Fatalf("read %+v", e)
	}
}
