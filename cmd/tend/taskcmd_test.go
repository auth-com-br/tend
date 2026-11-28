package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestTheAgendaIsKeptFromTheShell: tend task add takes the agenda's flags,
// list filters by project and label, edit changes only what it names, and
// doing a repeating task plans the next one. If it regresses, the planner
// is a list of titles from the shell, or an edit blanks a task.
func TestTheAgendaIsKeptFromTheShell(t *testing.T) {
	bin, env := startRealSession(t, "agenda")
	run := func(args ...string) string {
		t.Helper()
		return tendOutput(t, bin, env, append(args[:1:1], append([]string{args[1], "-s", "agenda"}, args[2:]...)...)...)
	}
	list := func(args ...string) []map[string]any {
		t.Helper()
		out := run(append([]string{"task", "list", "-json"}, args...)...)
		var tasks []map[string]any
		if err := json.Unmarshal([]byte(out), &tasks); err != nil {
			t.Fatalf("list %v: %v\n%s", args, err, out)
		}
		return tasks
	}

	out := run("task", "add", "-due", "2027-01-05 18:00", "-dur", "1h30m", "-prio", "high", "-project", "Financeiro",
		"-tag", "cobrança,#mensal", "-repeat", "monthly:5", "cobrar", "clientes")
	if !strings.Contains(out, "added task 1: cobrar clientes") {
		t.Fatalf("add: %s", out)
	}
	run("task", "add", "-project", "Infra", "revisar servidores")

	got := list("-project", "financeiro")
	if len(got) != 1 || got[0]["duration"] != float64(90) || got[0]["priority"] != float64(3) ||
		got[0]["repeat"] != "monthly:5" || len(got[0]["tags"].([]any)) != 2 {
		t.Fatalf("listed by project: %+v", got)
	}
	if got := list("-tag", "mensal"); len(got) != 1 {
		t.Errorf("listed by label: %+v", got)
	}

	if out := run("task", "edit", "1", "-prio", "low"); !strings.Contains(out, "changed task 1") {
		t.Fatalf("edit: %s", out)
	}
	if got := list("-project", "Financeiro"); got[0]["priority"] != float64(1) || got[0]["duration"] != float64(90) {
		t.Errorf("an edit of the priority changed more: %+v", got[0])
	}

	run("task", "done", "1")
	next := list("-project", "Financeiro")
	if len(next) != 1 || next[0]["task_id"] == float64(1) || next[0]["repeat"] != "monthly:5" ||
		!strings.HasPrefix(next[0]["due"].(string), "2027-02-05T18:00") {
		t.Errorf("after doing it, the next one: %+v", next)
	}
}
