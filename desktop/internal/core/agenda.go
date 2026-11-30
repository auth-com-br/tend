package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/when"
)

// The agenda: the session's tasks in a calendar, a screen of the window's
// own (the owner chose one, over the dock's narrow tab, which stays the
// quick list). Day, week or month; each task placed at its start, or its
// due time, as tall as its duration; the ones with no date and the ones
// overdue beside it; filtered by project, label or priority; a task picked
// is edited on the right, moved by dragging it to another time or day, and
// made longer by dragging its bottom edge. The tasks are the server's
// (task.*), so the TUI, the agents and the phone see the same agenda; what
// the screen shows — which view, which week, the filter — is this window's.

// panelAgenda is the agenda's screen.
const panelAgenda = "agenda"

// AgendaState is the screen as QML draws it.
type AgendaState struct {
	// Supported is the server keeping the agenda's fields: one older takes
	// a task's duration or repeat and drops it without a word.
	Supported bool   `json:"supported"`
	View      string `json:"view"` // day, week, month
	// Title is the range shown, said: "24 – 30 November 2026".
	Title string      `json:"title"`
	Days  []AgendaDay `json:"days"`
	// NoDate are the tasks to do with no time; Overdue the ones whose time
	// has passed, not done.
	NoDate  []AgendaItem `json:"noDate"`
	Overdue []AgendaItem `json:"overdue"`
	// What the filter can be, and is.
	Projects []string `json:"projects"`
	Tags     []string `json:"tags"`
	Project  string   `json:"project"`
	Tag      string   `json:"tag"`
	Priority int      `json:"priority"` // -1 any
	// Edit is the task open on the right, or a new one being made.
	Edit    *AgendaEdit `json:"edit,omitempty"`
	Loading bool        `json:"loading,omitempty"`
	Error   string      `json:"error,omitempty"`
	// Now is the minute of the day, for the line across today.
	Now int `json:"now"`
}

// AgendaDay is a day of the range.
type AgendaDay struct {
	Date    string `json:"date"`  // 2026-11-28
	Label   string `json:"label"` // Sat 28
	Today   bool   `json:"today"`
	InMonth bool   `json:"inMonth"` // a month's days of the weeks around it are not
	// AllDay are the tasks on the day with no time of day: a due date.
	AllDay []AgendaItem `json:"allDay"`
	Timed  []AgendaItem `json:"timed"`
}

// AgendaItem is a task as the calendar places it.
type AgendaItem struct {
	ID       uint64   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Project  string   `json:"project,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Repeat   string   `json:"repeat,omitempty"`
	Agent    string   `json:"agent,omitempty"`
	Link     string   `json:"link,omitempty"` // what it came from, said
	// Start is its minute of the day, and Minutes how long it is shown
	// (its duration, or half an hour); Time is when, said.
	Start   int    `json:"start"`
	Minutes int    `json:"minutes"`
	Time    string `json:"time,omitempty"`
	// Column and Columns place it beside the tasks it overlaps.
	Column  int  `json:"column"`
	Columns int  `json:"columns"`
	Steps   int  `json:"steps,omitempty"`
	Step    bool `json:"step,omitempty"`
}

// AgendaEdit is the task on the right, as its fields are typed.
type AgendaEdit struct {
	ID       uint64          `json:"id"` // 0 is a new one
	Title    string          `json:"title"`
	Notes    string          `json:"notes"`
	Status   string          `json:"status"`
	When     string          `json:"when"`     // 2026-11-28 09:00, or a date
	Duration int             `json:"duration"` // minutes
	Priority int             `json:"priority"`
	Project  string          `json:"project"`
	Tags     string          `json:"tags"` // comma-separated
	Repeat   string          `json:"repeat"`
	Agent    string          `json:"agent"`
	Prompt   string          `json:"prompt"`
	Link     *proto.TaskLink `json:"link,omitempty"`
	Error    string          `json:"error,omitempty"`
}

// agendaTab is what the window keeps of the screen.
type agendaTab struct {
	view     string
	anchor   time.Time // a day of the range shown
	project  string
	tag      string
	priority int
	edit     *AgendaEdit
	tasks    []proto.TaskInfo
	loading  bool
	err      string
}

// OpenAgenda opens the screen, on this week.
func (s *Session) OpenAgenda() {
	s.mu.Lock()
	s.panel = panelAgenda
	a := &s.agenda
	if a.view == "" {
		a.view, a.priority = "week", -1
	}
	if a.anchor.IsZero() {
		a.anchor = time.Now()
	}
	a.loading = true
	s.mu.Unlock()
	s.stateChanged()
	go s.loadAgenda()
}

// loadAgenda reads the tasks again.
func (s *Session) loadAgenda() {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	tasks, err := c.Tasks()
	s.mu.Lock()
	a := &s.agenda
	a.loading = false
	a.err = ""
	if err != nil {
		a.err = err.Error()
	} else {
		a.tasks = tasks
	}
	s.mu.Unlock()
	s.stateChanged()
}

// reloadAgendaIf reads the tasks again when the screen is open: what the
// server saying they changed asks for.
func (s *Session) reloadAgendaIf() {
	s.mu.Lock()
	open := s.panel == panelAgenda
	s.mu.Unlock()
	if open {
		go s.loadAgenda()
	}
}

// agendaSupported is the server keeping the agenda's fields.
func (s *Session) agendaSupportedLocked() bool {
	if s.client == nil {
		return false
	}
	for _, f := range s.client.Server().Features {
		if f == proto.FeatureAgenda {
			return true
		}
	}
	return false
}

// agendaRange is the first and the last day the view shows.
func agendaRange(view string, anchor time.Time) (time.Time, time.Time) {
	day := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, anchor.Location())
	switch view {
	case "day":
		return day, day
	case "month":
		first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
		last := first.AddDate(0, 1, -1)
		// Whole weeks, Monday to Sunday, as a month's page.
		from := first.AddDate(0, 0, -((int(first.Weekday()) + 6) % 7))
		to := last.AddDate(0, 0, (7-int(last.Weekday()))%7)
		return from, to
	}
	from := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	return from, from.AddDate(0, 0, 6)
}

// agendaStateLocked is the screen now. The caller holds the lock.
func (s *Session) agendaStateLocked(now time.Time) *AgendaState {
	a := &s.agenda
	st := &AgendaState{
		Supported: s.agendaSupportedLocked(), View: a.view, Project: a.project, Tag: a.tag, Priority: a.priority,
		Edit: a.edit, Loading: a.loading, Error: a.err, Now: now.Hour()*60 + now.Minute(),
		Days: []AgendaDay{}, NoDate: []AgendaItem{}, Overdue: []AgendaItem{}, Projects: []string{}, Tags: []string{},
	}
	from, to := agendaRange(a.view, a.anchor)
	st.Title = agendaTitle(a.view, from, to, a.anchor)

	projects, tags := map[string]bool{}, map[string]bool{}
	steps := map[uint64]int{}
	for _, t := range a.tasks {
		if t.Project != "" {
			projects[t.Project] = true
		}
		for _, tag := range t.Tags {
			tags[tag] = true
		}
		if t.Parent != 0 {
			steps[t.Parent]++
		}
	}
	st.Projects, st.Tags = sortedKeys(projects), sortedKeys(tags)

	byDay := map[string]*AgendaDay{}
	today := now.Format("2006-01-02")
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		st.Days = append(st.Days, AgendaDay{Date: key, Label: d.Format("Mon 2"), Today: key == today,
			InMonth: a.view != "month" || d.Month() == a.anchor.Month(), AllDay: []AgendaItem{}, Timed: []AgendaItem{}})
	}
	for i := range st.Days {
		byDay[st.Days[i].Date] = &st.Days[i]
	}

	for _, t := range a.tasks {
		if !a.shows(t) {
			continue
		}
		item := agendaItem(t, steps[t.ID])
		at := agendaTime(t)
		if at.IsZero() {
			if t.Status != "done" {
				st.NoDate = append(st.NoDate, item)
			}
			continue
		}
		at = at.Local()
		// A task with a date and no time of day is the whole day: overdue
		// only once the day is over, and said by its date alone.
		wholeDay := at.Hour() == 0 && at.Minute() == 0 && t.Duration == 0
		late := at.Before(now)
		if wholeDay {
			late = at.AddDate(0, 0, 1).Before(now)
		}
		if t.Status != "done" && late && (t.Due == 0 || time.Unix(t.Due, 0).Before(now)) {
			o := item
			o.Time = at.Format("2 Jan 15:04")
			if wholeDay {
				o.Time = at.Format("2 Jan")
			}
			st.Overdue = append(st.Overdue, o)
		}
		d := byDay[at.Format("2006-01-02")]
		if d == nil {
			continue
		}
		if wholeDay {
			d.AllDay = append(d.AllDay, item)
			continue
		}
		item.Start = at.Hour()*60 + at.Minute()
		item.Minutes = max(t.Duration, 30)
		item.Time = at.Format("15:04")
		if t.Duration > 0 {
			item.Time += "–" + at.Add(time.Duration(t.Duration)*time.Minute).Format("15:04")
		}
		d.Timed = append(d.Timed, item)
	}
	for i := range st.Days {
		layoutColumns(st.Days[i].Timed)
	}
	sort.SliceStable(st.Overdue, func(i, j int) bool { return st.Overdue[i].Priority > st.Overdue[j].Priority })
	sort.SliceStable(st.NoDate, func(i, j int) bool { return st.NoDate[i].Priority > st.NoDate[j].Priority })
	return st
}

// shows is a task the filter lets through.
func (a *agendaTab) shows(t proto.TaskInfo) bool {
	if a.project != "" && !strings.EqualFold(t.Project, a.project) {
		return false
	}
	if a.priority >= 0 && t.Priority != a.priority {
		return false
	}
	if a.tag != "" {
		for _, tag := range t.Tags {
			if strings.EqualFold(tag, a.tag) {
				return true
			}
		}
		return false
	}
	return true
}

// agendaTime is where a task goes in the calendar: when its agent starts,
// else when it is due.
func agendaTime(t proto.TaskInfo) time.Time {
	if t.StartAt != 0 {
		return time.Unix(t.StartAt, 0)
	}
	if t.Due != 0 {
		return time.Unix(t.Due, 0)
	}
	return time.Time{}
}

func agendaItem(t proto.TaskInfo, steps int) AgendaItem {
	it := AgendaItem{ID: t.ID, Title: t.Title, Status: t.Status, Priority: t.Priority, Project: t.Project,
		Tags: t.Tags, Repeat: t.Repeat, Agent: t.Agent, Steps: steps, Step: t.Parent != 0, Columns: 1}
	if t.Link != nil {
		it.Link = t.Link.Label
		if it.Link == "" {
			it.Link = t.Link.Chat
		}
	}
	return it
}

// layoutColumns places a day's timed tasks side by side where they overlap,
// as a calendar does: each in the first column free at its start, and every
// one of a cluster of overlapping tasks as narrow as the cluster needs.
func layoutColumns(items []AgendaItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Start != items[j].Start {
			return items[i].Start < items[j].Start
		}
		return items[i].Minutes > items[j].Minutes
	})
	clusterStart, clusterEnd := 0, -1
	var ends []int // each column's end, in the cluster
	flush := func(upTo int) {
		for k := clusterStart; k < upTo; k++ {
			items[k].Columns = max(1, len(ends))
		}
	}
	for i := range items {
		it := &items[i]
		if it.Start >= clusterEnd {
			flush(i)
			clusterStart, ends = i, nil
		}
		col := -1
		for c, end := range ends {
			if end <= it.Start {
				col = c
				break
			}
		}
		if col < 0 {
			col = len(ends)
			ends = append(ends, 0)
		}
		ends[col] = it.Start + it.Minutes
		it.Column = col
		clusterEnd = max(clusterEnd, it.Start+it.Minutes)
	}
	flush(len(items))
}

func agendaTitle(view string, from, to, anchor time.Time) string {
	switch view {
	case "day":
		return from.Format("Monday, 2 January 2006")
	case "month":
		return anchor.Format("January 2006")
	}
	if from.Month() == to.Month() {
		return fmt.Sprintf("%d – %s", from.Day(), to.Format("2 January 2006"))
	}
	return from.Format("2 Jan") + " – " + to.Format("2 Jan 2006")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

// AgendaAction is what the screen asks.
type AgendaAction struct {
	Do       string      `json:"do"`
	View     string      `json:"view"`
	ID       uint64      `json:"id"`
	Date     string      `json:"date"`   // 2026-11-28
	Minute   int         `json:"minute"` // of the day; -1 for none
	Minutes  int         `json:"minutes"`
	Project  *string     `json:"project"`
	Tag      *string     `json:"tag"`
	Priority *int        `json:"priority"`
	Edit     *AgendaEdit `json:"edit"`
	// From a WhatsApp message (from-whatsapp): its chat, its id, its
	// words, and the chat's name.
	Chat    string `json:"chat"`
	Message string `json:"message"`
	Text    string `json:"text"`
	Label   string `json:"label"`
}

// Agenda does what the screen asks.
func (s *Session) Agenda(a AgendaAction) error {
	s.mu.Lock()
	ag := &s.agenda
	c := s.client
	switch a.Do {
	case "view":
		if a.View == "day" || a.View == "week" || a.View == "month" {
			ag.view = a.View
		}
	case "prev", "next":
		step := 1
		if a.Do == "prev" {
			step = -1
		}
		switch ag.view {
		case "day":
			ag.anchor = ag.anchor.AddDate(0, 0, step)
		case "month":
			ag.anchor = ag.anchor.AddDate(0, step, 0)
		default:
			ag.anchor = ag.anchor.AddDate(0, 0, 7*step)
		}
	case "today":
		ag.anchor = time.Now()
	case "go":
		if d, err := time.ParseInLocation("2006-01-02", a.Date, time.Local); err == nil {
			ag.anchor, ag.view = d, "day"
		}
	case "filter":
		if a.Project != nil {
			ag.project = *a.Project
		}
		if a.Tag != nil {
			ag.tag = *a.Tag
		}
		if a.Priority != nil {
			ag.priority = *a.Priority
		}
	case "close-edit":
		ag.edit = nil
	case "from-whatsapp":
		// A message made a task: the agenda opens on a new one, its title
		// the message's first line, its notes the message, and the link
		// back to it — kept by the server, so the task opens the chat
		// from any client.
		s.panel = panelAgenda
		if ag.view == "" {
			ag.view, ag.priority = "week", -1
		}
		if ag.anchor.IsZero() {
			ag.anchor = time.Now()
		}
		ag.loading = true
		ag.edit = whatsAppEdit(a)
		s.mu.Unlock()
		s.stateChanged()
		go s.loadAgenda()
		return nil
	case "open-link":
		var link *proto.TaskLink
		for _, t := range ag.tasks {
			if t.ID == a.ID {
				link = t.Link
			}
		}
		if link == nil || link.Kind != "whatsapp" || link.Chat == "" {
			s.mu.Unlock()
			return fmt.Errorf("task %d came from nothing this window opens", a.ID)
		}
		// The agenda gives way to the WhatsApp tab, on the chat, the
		// message marked.
		s.panel = ""
		s.dock.tab, s.dock.loading = "whatsapp", true
		s.wa.focus = link.Message
		s.mu.Unlock()
		s.stateChanged()
		s.saveDock()
		go s.openTaskChat(link.Chat, link.Message)
		return nil
	case "new":
		e := &AgendaEdit{Status: "todo", Duration: 30, Project: ag.project, Tags: ag.tag}
		if a.Date != "" {
			e.When = a.Date
			if a.Minute >= 0 {
				e.When += fmt.Sprintf(" %02d:%02d", a.Minute/60, a.Minute%60)
			}
		}
		ag.edit = e
	case "open":
		for _, t := range ag.tasks {
			if t.ID == a.ID {
				ag.edit = agendaEdit(t)
			}
		}
	default:
		s.mu.Unlock()
		return s.agendaChange(c, a)
	}
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

// agendaChange is an action that changes a task on the server.
func (s *Session) agendaChange(c interface {
	CreateTask(proto.TaskParams) (proto.TaskInfo, error)
	UpdateTask(proto.TaskParams) (proto.TaskInfo, error)
	DeleteTask(uint64) error
}, a AgendaAction) error {
	var err error
	switch a.Do {
	case "save":
		if a.Edit == nil {
			return nil
		}
		var p proto.TaskParams
		p, err = agendaParams(*a.Edit, time.Now())
		if err == nil {
			var saved proto.TaskInfo
			if a.Edit.ID == 0 {
				saved, err = c.CreateTask(p)
			} else {
				p.Task = a.Edit.ID
				saved, err = c.UpdateTask(p)
			}
			if err == nil {
				s.mu.Lock()
				s.agenda.edit = agendaEdit(saved)
				s.mu.Unlock()
			}
		}
		if err != nil {
			s.mu.Lock()
			e := *a.Edit
			e.Error = err.Error()
			s.agenda.edit = &e
			s.mu.Unlock()
			s.stateChanged()
			return nil
		}
	case "move":
		// Dropped at a day and a minute: the start moves, or the due time
		// when it has no start; its duration and the rest stay.
		var t proto.TaskInfo
		if t, err = s.agendaTask(a.ID); err == nil {
			day, perr := time.ParseInLocation("2006-01-02", a.Date, time.Local)
			if perr != nil {
				return perr
			}
			at := day
			if a.Minute >= 0 {
				at = day.Add(time.Duration(a.Minute) * time.Minute)
			} else if old := agendaTime(t); !old.IsZero() {
				o := old.Local()
				at = day.Add(time.Duration(o.Hour()*60+o.Minute()) * time.Minute)
			}
			sec := at.Unix()
			p := proto.TaskParams{Task: a.ID}
			if t.StartAt != 0 {
				p.StartAt = &sec
			} else {
				p.Due = &sec
			}
			_, err = c.UpdateTask(p)
		}
	case "resize":
		m := max(15, a.Minutes)
		_, err = c.UpdateTask(proto.TaskParams{Task: a.ID, Duration: &m})
	case "status":
		st := a.View // todo, doing, done
		_, err = c.UpdateTask(proto.TaskParams{Task: a.ID, Status: &st})
	case "delete":
		err = c.DeleteTask(a.ID)
		if err == nil {
			s.mu.Lock()
			s.agenda.edit = nil
			s.mu.Unlock()
		}
	default:
		return fmt.Errorf("the agenda asked for %q", a.Do)
	}
	if err != nil {
		s.say(err.Error())
	}
	go s.loadAgenda()
	return nil
}

func (s *Session) agendaTask(id uint64) (proto.TaskInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.agenda.tasks {
		if t.ID == id {
			return t, nil
		}
	}
	return proto.TaskInfo{}, fmt.Errorf("task %d is not in the agenda", id)
}

// agendaEdit is a task as its fields are typed on the right.
func agendaEdit(t proto.TaskInfo) *AgendaEdit {
	e := &AgendaEdit{ID: t.ID, Title: t.Title, Notes: t.Notes, Status: t.Status, Duration: t.Duration,
		Priority: t.Priority, Project: t.Project, Tags: strings.Join(t.Tags, ", "), Repeat: t.Repeat,
		Agent: t.Agent, Prompt: t.Prompt, Link: t.Link}
	if at := agendaTime(t); !at.IsZero() {
		at = at.Local()
		if at.Hour() == 0 && at.Minute() == 0 && t.Duration == 0 {
			e.When = at.Format("2006-01-02")
		} else {
			e.When = at.Format("2006-01-02 15:04")
		}
	}
	return e
}

// agendaParams is what the right side's fields set on the task. Its time is
// its start when it has an agent to start, its due time otherwise.
func agendaParams(e AgendaEdit, now time.Time) (proto.TaskParams, error) {
	title := strings.TrimSpace(e.Title)
	if title == "" {
		return proto.TaskParams{}, errors.New("a task needs a title")
	}
	agent := strings.TrimSpace(e.Agent)
	p := proto.TaskParams{Title: &title, Notes: &e.Notes, Agent: &agent, Prompt: &e.Prompt}
	if e.Status != "" {
		p.Status = &e.Status
	}
	var sec int64
	if w := strings.TrimSpace(e.When); w != "" {
		at, err := when.Parse(w, now)
		if err != nil {
			return proto.TaskParams{}, err
		}
		sec = at.Unix()
	}
	zero := int64(0)
	if agent != "" {
		p.StartAt, p.Due = &sec, &zero
	} else {
		p.Due, p.StartAt = &sec, &zero
	}
	d, prio := max(0, e.Duration), e.Priority
	project, repeat := strings.TrimSpace(e.Project), strings.TrimSpace(e.Repeat)
	tags := []string{}
	for _, t := range strings.Split(e.Tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	p.Duration, p.Priority, p.Project, p.Tags, p.Repeat = &d, &prio, &project, &tags, &repeat
	if e.Link != nil {
		p.Link = e.Link
	}
	return p, nil
}

// whatsAppEdit is a new task from a WhatsApp message.
func whatsAppEdit(a AgendaAction) *AgendaEdit {
	text := strings.TrimSpace(a.Text)
	title := text
	if i := strings.IndexByte(title, '\n'); i >= 0 {
		title = strings.TrimSpace(title[:i])
	}
	if r := []rune(title); len(r) > 80 {
		title = strings.TrimSpace(string(r[:79])) + "…"
	}
	if title == "" {
		title = "WhatsApp: " + a.Label
	}
	notes := text
	if a.Label != "" {
		notes = strings.TrimSpace("From " + a.Label + " on WhatsApp:\n" + text)
	}
	return &AgendaEdit{Title: title, Notes: notes, Status: "todo", Duration: 30,
		Link: &proto.TaskLink{Kind: "whatsapp", Chat: a.Chat, Message: a.Message, Label: a.Label}}
}

// openTaskChat reads the chat a task came from into the WhatsApp tab, and
// keeps it read while the tab is open. A message older than what is read
// of the chat is not there to mark: said, rather than nothing shown.
func (s *Session) openTaskChat(chat, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := s.loadWhatsApp()
	if err == nil {
		err = s.readChat(ctx, chat)
	}
	s.pollWhatsApp(whatsAppPoll)
	s.mu.Lock()
	s.dock.loading = false
	found := false
	for _, m := range s.wa.messages {
		found = found || m.ID == message
	}
	if s.wa.open == nil || s.wa.open.JID != chat {
		found = true // nothing to say: the chat did not open, err says why
	}
	s.mu.Unlock()
	switch {
	case err != nil:
		s.say(err.Error())
	case message != "" && !found:
		s.say("the task's message is older than the chat's last 200: search the chat for it")
	}
	s.stateChanged()
}
