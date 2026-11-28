package session

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

// TestARepeatRuleIsReadAndGivesTheNextTime: the rules a person or an agent
// types are read, and each gives the next time it should: the next day, the
// next weekday named, the day of next month — the last one in a month
// shorter than it — and the missed ones skipped. A rule that is none of
// them is refused. If it regresses, "charge on the 5th" lands on the wrong
// day, or a typo repeats nothing and says nothing.
func TestARepeatRuleIsReadAndGivesTheNextTime(t *testing.T) {
	// A Thursday, 9:00.
	thu := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		rule string
		want time.Time
	}{
		{"daily", time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)},
		{"weekdays", time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)},
		{"weekly:mon,thu", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)},
		{"Weekly: Monday", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)},
		{"monthly:5", time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)},
		{"monthly:30", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)},
		{"every:3d", time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)},
		{"every:2w", time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)},
	} {
		r, err := ParseRepeat(c.rule)
		if err != nil {
			t.Errorf("%q: %v", c.rule, err)
			continue
		}
		if got := r.Next(thu); !got.Equal(c.want) {
			t.Errorf("%q after %s: %s, want %s", c.rule, thu, got, c.want)
		}
	}
	// The 31st of a month of 30 is its last day.
	r, _ := ParseRepeat("monthly:31")
	if got := r.Next(time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)); !got.Equal(time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("monthly:31 after 31 October: %s", got)
	}
	// Missed ones are skipped, to the next after now.
	r, _ = ParseRepeat("daily")
	now := thu.AddDate(0, 0, 10).Add(time.Hour)
	if got := r.NextAfter(thu, now); !got.Equal(thu.AddDate(0, 0, 11)) {
		t.Errorf("daily, missed ten days: %s", got)
	}
	for _, bad := range []string{"hourly", "weekly:", "weekly:funday", "monthly:0", "monthly:32", "every:0d", "every:x"} {
		if _, err := ParseRepeat(bad); !errors.Is(err, ErrBadRepeat) {
			t.Errorf("%q was taken: %v", bad, err)
		}
	}
}

// TestDoingARepeatingTaskPlansTheNextOne: a repeating task done is
// completed, and the next one is made — to do, at the next time, its start
// moved with its due — once: done again, it makes no second next one. If
// it regresses, a monthly charge is done once and never comes back, or
// comes back twice.
func TestDoingARepeatingTaskPlansTheNextOne(t *testing.T) {
	s := New()
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	due := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)
	start := due.Add(-time.Hour)
	charge, err := s.AddTask(TaskChange{Title: ptr("cobrar clientes"), Due: ptr(due), StartAt: ptr(start),
		Repeat: ptr("monthly:5"), Priority: ptr(PriorityHigh), Project: ptr("Financeiro"), Tags: ptr([]string{"#cobrança"})}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask(charge.ID, TaskChange{Status: ptr(TaskDone)}, now); err != nil {
		t.Fatal(err)
	}
	if charge.Completed.IsZero() || charge.Repeat != "" {
		t.Errorf("the one done: completed %v, repeat %q", charge.Completed, charge.Repeat)
	}
	tasks := s.Tasks()
	if len(tasks) != 2 {
		t.Fatalf("%d tasks, want the done one and the next", len(tasks))
	}
	next := tasks[1]
	if next.Status != TaskTodo || next.Repeat != "monthly:5" || !next.Due.Equal(time.Date(2027, 1, 5, 18, 0, 0, 0, time.UTC)) ||
		!next.StartAt.Equal(time.Date(2027, 1, 5, 17, 0, 0, 0, time.UTC)) || next.Project != "Financeiro" || next.Priority != PriorityHigh {
		t.Errorf("the next one: %+v", *next)
	}
	// Reopened and done again: no second next one.
	_ = s.UpdateTask(charge.ID, TaskChange{Status: ptr(TaskTodo)}, now)
	_ = s.UpdateTask(charge.ID, TaskChange{Status: ptr(TaskDone)}, now)
	if len(s.Tasks()) != 2 {
		t.Errorf("done twice made %d tasks", len(s.Tasks()))
	}
}

// TestATasksFieldsAreCheckedAndKept: a priority past high, a parent that
// is the task or one of its steps, and a bad repeat are refused; labels are
// cleaned; a step's parent deleted leaves the step on its own; everything
// survives a save and a restore. If it regresses, a planner's fields are
// lost on a restart, or a loop of steps hangs whoever walks it.
func TestATasksFieldsAreCheckedAndKept(t *testing.T) {
	s := New()
	now := time.Unix(1_800_000_000, 0)
	plan, _ := s.AddTask(TaskChange{Title: ptr("migrar servidor")}, now)
	step, err := s.AddTask(TaskChange{Title: ptr("backup"), Parent: ptr(plan.ID), Duration: ptr(90 * time.Minute),
		Tags: ptr([]string{" infra", "#Infra", "", "urgente"}),
		Link: ptr(TaskLink{Kind: "whatsapp", Chat: "5544@s.whatsapp.net", Message: "m1", Label: "Raduan"})}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(step.Tags, []string{"infra", "urgente"}) {
		t.Errorf("labels: %q", step.Tags)
	}
	if err := s.UpdateTask(plan.ID, TaskChange{Parent: ptr(step.ID)}, now); !errors.Is(err, ErrBadParent) {
		t.Errorf("a loop of steps: %v", err)
	}
	if err := s.UpdateTask(plan.ID, TaskChange{Parent: ptr(plan.ID)}, now); !errors.Is(err, ErrBadParent) {
		t.Errorf("its own parent: %v", err)
	}
	if err := s.UpdateTask(plan.ID, TaskChange{Priority: ptr(4)}, now); !errors.Is(err, ErrBadPriority) {
		t.Errorf("priority 4: %v", err)
	}
	if err := s.UpdateTask(plan.ID, TaskChange{Repeat: ptr("hourly")}, now); !errors.Is(err, ErrBadRepeat) {
		t.Errorf("a bad repeat: %v", err)
	}

	back, err := Restore(s.Snapshot(nil))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := back.Task(step.ID)
	if !reflect.DeepEqual(*got, *step) {
		t.Errorf("restored\n %+v\nwant\n %+v", *got, *step)
	}

	if err := s.RemoveTask(plan.ID); err != nil {
		t.Fatal(err)
	}
	if step.Parent != 0 {
		t.Errorf("a step kept a parent that is gone: %d", step.Parent)
	}
}
