package core

import (
	"strings"
	"testing"
	"time"
)

// TestTheAgendaPlacesEditsAndMovesTasks: a task made on the agenda's
// screen is the server's, with its duration, priority, project, labels and
// repeat; it is placed on its day at its minute, as tall as it is long;
// dragged to another day and hour it moves there keeping its length, and
// its edge dragged makes it longer; the filter hides the other projects;
// a task with no date waits in its list. If it regresses, the calendar
// and the session disagree, or a drag drops a task somewhere else.
func TestTheAgendaPlacesEditsAndMovesTasks(t *testing.T) {
	s := openTest(t)
	s.OpenAgenda()
	waitFor(t, "the agenda", func() bool { a := s.State().Agenda; return a != nil && !a.Loading })
	if !s.State().Agenda.Supported {
		t.Fatal("the server built from this checkout is not taken as keeping the agenda")
	}
	// Tomorrow at 10:00, so it is in the week shown and not overdue.
	day := time.Now().AddDate(0, 0, 1)
	date := day.Format("2006-01-02")
	if err := s.Agenda(AgendaAction{Do: "save", Edit: &AgendaEdit{Title: "migrar banco", When: date + " 10:00",
		Duration: 90, Priority: 2, Project: "Acme", Tags: "infra, urgente", Repeat: "weekly:mon"}}); err != nil {
		t.Fatal(err)
	}
	_ = s.Agenda(AgendaAction{Do: "save", Edit: &AgendaEdit{Title: "revisar contrato", Project: "Outro"}})
	showWeekOf(t, s, date)

	find := func() (AgendaItem, string, bool) {
		a := s.State().Agenda
		for _, d := range a.Days {
			for _, it := range d.Timed {
				if it.Title == "migrar banco" {
					return it, d.Date, true
				}
			}
		}
		return AgendaItem{}, "", false
	}
	var item AgendaItem
	waitFor(t, "the task on its day", func() bool {
		var on string
		var ok bool
		item, on, ok = find()
		return ok && on == date
	})
	if item.Start != 600 || item.Minutes != 90 || item.Priority != 2 || item.Project != "Acme" ||
		len(item.Tags) != 2 || item.Repeat != "weekly:mon" {
		t.Errorf("placed as %+v", item)
	}
	// The second task saved arrives with a reading of its own.
	waitFor(t, "the task with no date in its list", func() bool {
		a := s.State().Agenda
		return len(a.NoDate) == 1 && a.NoDate[0].Title == "revisar contrato"
	})
	if e := s.State().Agenda.Edit; e == nil || e.ID == 0 {
		t.Errorf("the task saved is not open on the right: %+v", e)
	}

	// Moved a day on, to 14:30, and made two hours long.
	later := day.AddDate(0, 0, 1).Format("2006-01-02")
	_ = s.Agenda(AgendaAction{Do: "move", ID: item.ID, Date: later, Minute: 870})
	_ = s.Agenda(AgendaAction{Do: "resize", ID: item.ID, Minutes: 120})
	waitFor(t, "the task moved and longer", func() bool {
		_ = s.Agenda(AgendaAction{Do: "go", Date: later})
		it, on, ok := find()
		return ok && on == later && it.Start == 870 && it.Minutes == 120
	})

	// A drop on the all-day row keeps its hour.
	_ = s.Agenda(AgendaAction{Do: "move", ID: item.ID, Date: date, Minute: -1})
	waitFor(t, "the task back, at its hour", func() bool {
		_ = s.Agenda(AgendaAction{Do: "go", Date: date})
		it, on, ok := find()
		return ok && on == date && it.Start == 870
	})

	project := "Outro"
	_ = s.Agenda(AgendaAction{Do: "filter", Project: &project})
	if _, _, ok := find(); ok {
		t.Error("the filter by another project shows this one")
	}
	if err := s.Agenda(AgendaAction{Do: "save", Edit: &AgendaEdit{Title: "x", Repeat: "hourly"}}); err != nil {
		t.Fatal(err)
	}
	if e := s.State().Agenda.Edit; e == nil || e.Error == "" {
		t.Errorf("a repeat nobody can read was taken: %+v", e)
	}
}

// TestOverlappingTasksStandSideBySide: tasks at the same time share the
// day's width, and one after them has it whole again. If it regresses,
// two meetings at nine are drawn one over the other.
func TestOverlappingTasksStandSideBySide(t *testing.T) {
	items := []AgendaItem{{ID: 1, Start: 540, Minutes: 90}, {ID: 2, Start: 570, Minutes: 60}, {ID: 3, Start: 660, Minutes: 30}}
	layoutColumns(items)
	for _, c := range []struct {
		id        uint64
		col, cols int
	}{{1, 0, 2}, {2, 1, 2}, {3, 0, 1}} {
		for _, it := range items {
			if it.ID == c.id && (it.Column != c.col || it.Columns != c.cols) {
				t.Errorf("task %d: column %d of %d, want %d of %d", c.id, it.Column, it.Columns, c.col, c.cols)
			}
		}
	}
}

// TestAWhatsAppMessageBecomesATaskThatOpensItsChat: "+ task" on a message
// opens the agenda on a new task — its title the message's first line, its
// notes the message, the link back to it — which the server keeps when it
// is saved; and the task's "open chat" gives way to the WhatsApp tab, on
// that chat, that message marked. If it regresses, a customer's request
// planned in the agenda loses the conversation it came from.
func TestAWhatsAppMessageBecomesATaskThatOpensItsChat(t *testing.T) {
	s := openTest(t)
	if err := s.Agenda(AgendaAction{Do: "from-whatsapp", Chat: "5511@s.whatsapp.net", Message: "ABC",
		Text: "Pode me mandar o boleto de dezembro?\nObrigado", Label: "Raduan"}); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Panel != panelAgenda || st.Agenda == nil || st.Agenda.Edit == nil {
		t.Fatalf("the agenda did not open on a new task: panel %q", st.Panel)
	}
	e := *st.Agenda.Edit
	if e.ID != 0 || e.Title != "Pode me mandar o boleto de dezembro?" || !strings.Contains(e.Notes, "From Raduan on WhatsApp") ||
		e.Link == nil || e.Link.Chat != "5511@s.whatsapp.net" || e.Link.Message != "ABC" {
		t.Fatalf("the new task: %+v", e)
	}
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	e.When = tomorrow + " 10:00"
	if err := s.Agenda(AgendaAction{Do: "save", Edit: &e}); err != nil {
		t.Fatal(err)
	}
	showWeekOf(t, s, tomorrow)
	var id uint64
	waitFor(t, "the task kept with its link", func() bool {
		for _, d := range s.State().Agenda.Days {
			for _, it := range d.Timed {
				if it.Link == "Raduan" {
					id = it.ID
					return true
				}
			}
		}
		return false
	})
	if err := s.Agenda(AgendaAction{Do: "open", ID: id}); err != nil {
		t.Fatal(err)
	}
	if err := s.Agenda(AgendaAction{Do: "open-link", ID: id}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	panel, tab, focus := s.panel, s.dock.tab, s.wa.focus
	s.mu.Unlock()
	if panel != "" || tab != "whatsapp" || focus != "ABC" {
		t.Errorf("open chat: panel %q, dock %q, focus %q", panel, tab, focus)
	}
}

// showWeekOf shows the week a day is in. Tomorrow is in another week on a
// Sunday — the week is Monday to Sunday — and the tests that looked for a
// task made for tomorrow in this week's failed every Sunday.
func showWeekOf(t *testing.T, s *Session, date string) {
	t.Helper()
	if err := s.Agenda(AgendaAction{Do: "go", Date: date}); err != nil {
		t.Fatal(err)
	}
	if err := s.Agenda(AgendaAction{Do: "view", View: "week"}); err != nil {
		t.Fatal(err)
	}
}
