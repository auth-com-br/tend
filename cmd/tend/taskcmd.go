package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/auth-com-br/tend/internal/api"
	"github.com/auth-com-br/tend/internal/when"
)

// `tend task`, the session's planner from a shell: the automation socket's
// task.* with a shell face, as `tend context` is context.*. A task given an
// agent and a time is started by the server at that time, attached or not.
func runTask(args []string) error {
	usage := func(w io.Writer) {
		fmt.Fprint(w,
			"usage: tend task <command> [options]\n\n"+
				"  list                     the tasks not done (-all: every one)\n"+
				"  add [flags] <title…>     a new task; -agent and -at start an agent for it\n"+
				"  edit <id> [flags]        change a task: only the flags given\n"+
				"  show <id>                one task, every field\n"+
				"  done <id>                mark a task done\n"+
				"  rm <id>                  delete a task (its agent, if any, keeps running)\n\n"+
				"a time is 2026-11-27 09:00, 2026-11-27, 09:00 (the next one), +30m, or\n"+
				"RFC 3339. The agenda's flags, for add and edit: -dur 1h30m, -prio high\n"+
				"(none low medium high, or 0-3), -project Acme, -tag infra,urgente,\n"+
				"-parent 3 (a step of task 3), -repeat daily|weekdays|weekly:mon,thu|\n"+
				"monthly:5|every:3d. list takes -project and -tag to filter.\n\n")
	}
	if len(args) == 0 {
		usage(os.Stderr)
		return errors.New("no command given")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("task list", flag.ExitOnError)
		name := sessionFlag(fs)
		all := fs.Bool("all", false, "list the tasks done too")
		asJSON := fs.Bool("json", false, "print the tasks as JSON")
		project := fs.String("project", "", "only the tasks of this project")
		label := fs.String("tag", "", "only the tasks with this label")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		out, err := apiCall(*name, api.MethodTaskList, nil, false)
		if err != nil {
			return err
		}
		tasks, _ := out["tasks"].([]any)
		// Filtered first, for the table and the JSON alike.
		var listed []any
		for _, raw := range tasks {
			t, _ := raw.(map[string]any)
			if !*all && text(t["status"]) == "done" {
				continue
			}
			if *project != "" && !strings.EqualFold(text(t["project"]), *project) {
				continue
			}
			if *label != "" && !hasTag(t, *label) {
				continue
			}
			listed = append(listed, raw)
		}
		if *asJSON {
			if listed == nil {
				listed = []any{}
			}
			return printJSON(listed)
		}
		w := newTable("ID", "STATUS", "PRIO", "DUE", "START", "AGENT", "PROJECT", "TITLE")
		shown := 0
		for _, raw := range listed {
			t, _ := raw.(map[string]any)
			title := text(t["title"])
			if text(t["repeat"]) != "" {
				title += " ↻ " + text(t["repeat"])
			}
			if p, _ := t["parent_id"].(float64); p != 0 {
				title = fmt.Sprintf("↳ %s (step of %d)", title, int64(p))
			}
			start := shortTime(text(t["start_at"]))
			if text(t["error"]) != "" {
				start += " (failed)"
			} else if text(t["pane_id"]) != "" {
				start += " → " + text(t["pane_id"])
			}
			prio, _ := t["priority"].(float64)
			w.row(fmt.Sprint(t["task_id"]), text(t["status"]), priorityNames[int(prio)], shortTime(text(t["due"])), start,
				text(t["agent"]), text(t["project"]), title)
			shown++
		}
		if shown == 0 {
			fmt.Fprintf(os.Stderr, "%s no tasks\n", tag())
			return nil
		}
		return w.flush()

	case "add":
		return runTaskAdd(rest)

	case "edit":
		return runTaskEdit(rest)

	case "show", "done", "rm":
		fs := flag.NewFlagSet("task "+sub, flag.ExitOnError)
		name := sessionFlag(fs)
		if err := fs.Parse(hoistFlags(rest, map[string]bool{"s": true})); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: tend task %s <id>", sub)
		}
		id, err := strconv.ParseUint(strings.TrimPrefix(fs.Arg(0), "#"), 10, 64)
		if err != nil || id == 0 {
			return fmt.Errorf("%q is not a task id", fs.Arg(0))
		}
		switch sub {
		case "done":
			_, err := apiCall(*name, api.MethodTaskUpdate, map[string]any{"task_id": id, "status": "done"}, false)
			return err
		case "rm":
			_, err := apiCall(*name, api.MethodTaskDelete, map[string]any{"task_id": id}, false)
			return err
		}
		out, err := apiCall(*name, api.MethodTaskList, nil, false)
		if err != nil {
			return err
		}
		tasks, _ := out["tasks"].([]any)
		for _, raw := range tasks {
			if t, _ := raw.(map[string]any); fmt.Sprint(t["task_id"]) == strconv.FormatUint(id, 10) {
				return printJSON(t)
			}
		}
		return fmt.Errorf("task %d not found", id)

	case "-h", "--help", "help":
		usage(os.Stdout)
		return nil
	}
	usage(os.Stderr)
	return fmt.Errorf("unknown command %q", sub)
}

func runTaskAdd(args []string) error {
	fs := flag.NewFlagSet("task add", flag.ExitOnError)
	name := sessionFlag(fs)
	notes := fs.String("notes", "", "what the task is about")
	due := fs.String("due", "", "when it is to be done by")
	at := fs.String("at", "", "when to start its agent (needs -agent)")
	agentName := fs.String("agent", "", "the agent to start for it, as claude or codex")
	prompt := fs.String("prompt", "", "the first message for the agent")
	space := fs.String("space", "", "the space it belongs to and its agent starts in (w_3); none: a space of its own")
	agenda := agendaFlags(fs)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "usage: tend task add [flags] <title…>\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(hoistFlags(args, withAgendaFlags(map[string]bool{"s": true, "notes": true, "due": true,
		"at": true, "agent": true, "prompt": true, "space": true}))); err != nil {
		return err
	}
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" {
		return errors.New("usage: tend task add [flags] <title…>")
	}
	if *at != "" && *agentName == "" {
		// Accepted by the server, and nothing would start: say so here.
		return errors.New("-at starts an agent: name it with -agent")
	}
	params := map[string]any{"title": title}
	now := time.Now()
	for _, f := range []struct {
		key, value string
	}{{"due", *due}, {"start_at", *at}} {
		if f.value == "" {
			continue
		}
		t, err := parseWhen(f.value, now)
		if err != nil {
			return err
		}
		params[f.key] = t.Format(time.RFC3339)
	}
	for key, v := range map[string]string{"notes": *notes, "agent": *agentName, "prompt": *prompt, "workspace_id": *space} {
		if v != "" {
			params[key] = v
		}
	}
	if err := agenda.into(fs, params); err != nil {
		return err
	}
	out, err := apiCall(*name, api.MethodTaskCreate, params, false)
	if err != nil {
		return err
	}
	t, _ := out["task"].(map[string]any)
	line := fmt.Sprintf("%s added task %v: %s", tag(), t["task_id"], text(t["title"]))
	if s := text(t["start_at"]); s != "" {
		line += fmt.Sprintf(" (%s at %s)", text(t["agent"]), shortTime(s))
	}
	fmt.Fprintln(os.Stderr, line)
	return nil
}

// parseWhen is when.Parse, shared with tend-desktop's tasks.
func parseWhen(s string, now time.Time) (time.Time, error) { return when.Parse(s, now) }

// shortTime is an RFC 3339 stamp as a list shows it.
func shortTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Local().Format("2006-01-02 15:04")
}

// priorityNames are a task's priorities as the CLI says and takes them.
var priorityNames = []string{"", "low", "medium", "high"}

// agenda is the agenda's flags, for add and edit.
type agenda struct {
	dur, prio, project, tags, repeat *string
	parent                           *uint64
}

func agendaFlags(fs *flag.FlagSet) agenda {
	return agenda{
		dur:     fs.String("dur", "", "how long it takes: 30m, 1h30m, or minutes"),
		prio:    fs.String("prio", "", "none, low, medium or high (or 0-3)"),
		project: fs.String("project", "", "the project or customer it is for"),
		tags:    fs.String("tag", "", "labels, comma-separated"),
		repeat:  fs.String("repeat", "", "daily, weekdays, weekly:mon,thu, monthly:5 or every:3d"),
		parent:  fs.Uint64("parent", 0, "the task this is a step of"),
	}
}

// withAgendaFlags adds the agenda's value flags to a hoistFlags set.
func withAgendaFlags(m map[string]bool) map[string]bool {
	for _, k := range []string{"dur", "prio", "project", "tag", "repeat", "parent"} {
		m[k] = true
	}
	return m
}

// into puts the agenda's flags that were given into params: only those, so
// an edit changes what it names, and a flag given empty clears it.
func (a agenda) into(fs *flag.FlagSet, params map[string]any) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err != nil {
			return
		}
		switch f.Name {
		case "dur":
			var d time.Duration
			if d, err = parseDuration(*a.dur); err == nil {
				params["duration"] = int(d / time.Minute)
			}
		case "prio":
			var p int
			if p, err = parsePriority(*a.prio); err == nil {
				params["priority"] = p
			}
		case "project":
			params["project"] = strings.TrimSpace(*a.project)
		case "tag":
			tags := []string{}
			for _, t := range strings.Split(*a.tags, ",") {
				if t = strings.TrimSpace(t); t != "" {
					tags = append(tags, t)
				}
			}
			params["tags"] = tags
		case "repeat":
			params["repeat"] = strings.TrimSpace(*a.repeat)
		case "parent":
			params["parent_id"] = *a.parent
		}
	})
	return err
}

// parseDuration is a task's length: 1h30m as Go writes it, or minutes.
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 {
		return time.Duration(n) * time.Minute, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("-dur %q is not a length (30m, 1h30m, or minutes)", s)
	}
	return d, nil
}

// parsePriority is a priority by name or number.
func parsePriority(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	for i, n := range priorityNames {
		if s == n || s == strconv.Itoa(i) || (i == 0 && s == "none") {
			return i, nil
		}
	}
	return 0, fmt.Errorf("-prio %q is none, low, medium or high (or 0-3)", s)
}

// hasTag reports whether a listed task has a label, case aside.
func hasTag(t map[string]any, label string) bool {
	tags, _ := t["tags"].([]any)
	for _, raw := range tags {
		if strings.EqualFold(text(raw), strings.TrimPrefix(label, "#")) {
			return true
		}
	}
	return false
}

// runTaskEdit is `tend task edit <id> [flags]`: only the flags given change.
func runTaskEdit(args []string) error {
	fs := flag.NewFlagSet("task edit", flag.ExitOnError)
	name := sessionFlag(fs)
	title := fs.String("title", "", "its title")
	notes := fs.String("notes", "", "what the task is about")
	status := fs.String("status", "", "todo, doing or done")
	due := fs.String("due", "", "when it is to be done by; empty clears it")
	at := fs.String("at", "", "when to start its agent; empty clears it")
	agenda := agendaFlags(fs)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "usage: tend task edit <id> [flags]\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(hoistFlags(args, withAgendaFlags(map[string]bool{"s": true, "title": true, "notes": true,
		"status": true, "due": true, "at": true}))); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: tend task edit <id> [flags]")
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(fs.Arg(0), "#"), 10, 64)
	if err != nil || id == 0 {
		return fmt.Errorf("%q is not a task id", fs.Arg(0))
	}
	params := map[string]any{"task_id": id}
	now := time.Now()
	fs.Visit(func(f *flag.Flag) {
		if err != nil {
			return
		}
		switch f.Name {
		case "title":
			params["title"] = *title
		case "notes":
			params["notes"] = *notes
		case "status":
			params["status"] = *status
		case "due", "at":
			v, key := *due, "due"
			if f.Name == "at" {
				v, key = *at, "start_at"
			}
			if strings.TrimSpace(v) == "" {
				params[key] = ""
				return
			}
			var t time.Time
			if t, err = parseWhen(v, now); err == nil {
				params[key] = t.Format(time.RFC3339)
			}
		}
	})
	if err != nil {
		return err
	}
	if err := agenda.into(fs, params); err != nil {
		return err
	}
	if len(params) == 1 {
		return errors.New("say what to change: tend task edit <id> -prio high -dur 1h …")
	}
	out, err := apiCall(*name, api.MethodTaskUpdate, params, false)
	if err != nil {
		return err
	}
	t, _ := out["task"].(map[string]any)
	fmt.Fprintf(os.Stderr, "%s changed task %v: %s\n", tag(), t["task_id"], text(t["title"]))
	return nil
}
