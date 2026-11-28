package session

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// A task that repeats — charge the customers on the 5th, look at the servers
// every Monday — is one task done again and again. The rule is a short text
// a person can type and read back, as the CLI and an agent write it:
//
//	daily            every day
//	weekdays         Monday to Friday
//	weekly:mon,thu   the days named (sun mon tue wed thu fri sat)
//	monthly:5        that day of every month (the last day in a shorter one)
//	every:3d         every three days (also 2w, every other week)
//
// Doing a repeating task makes the next one (Session.UpdateTask): the same
// task, to do, at the next time the rule gives after this one's — and after
// now, so a task left undone for a week is not owed seven times.

// ErrBadRepeat is a rule that is none of the above.
var ErrBadRepeat = errors.New("session: a repeat is daily, weekdays, weekly:mon,thu, monthly:5 or every:3d")

// Repeat is a parsed rule. The zero value repeats nothing.
type Repeat struct {
	// Every is the step in days, for daily and every:Nd/Nw.
	Every int
	// Weekdays are the days of the week, for weekdays and weekly.
	Weekdays []time.Weekday
	// MonthDay is the day of the month, for monthly.
	MonthDay int
}

var weekdayNames = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// ParseRepeat reads a rule; "" is none.
func ParseRepeat(rule string) (Repeat, error) {
	rule = strings.ToLower(strings.TrimSpace(rule))
	kind, arg, _ := strings.Cut(rule, ":")
	switch kind {
	case "":
		return Repeat{}, nil
	case "daily":
		if arg == "" {
			return Repeat{Every: 1}, nil
		}
	case "weekdays":
		if arg == "" {
			return Repeat{Weekdays: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}}, nil
		}
	case "weekly":
		var days []time.Weekday
		seen := map[time.Weekday]bool{}
		for _, name := range strings.Split(arg, ",") {
			d, ok := weekdayNames[strings.TrimSpace(name)[:min(3, len(strings.TrimSpace(name)))]]
			if !ok {
				return Repeat{}, fmt.Errorf("%w: %q is not a day", ErrBadRepeat, name)
			}
			if !seen[d] {
				seen[d] = true
				days = append(days, d)
			}
		}
		if len(days) > 0 {
			return Repeat{Weekdays: days}, nil
		}
	case "monthly":
		if d, err := strconv.Atoi(arg); err == nil && d >= 1 && d <= 31 {
			return Repeat{MonthDay: d}, nil
		}
	case "every":
		unit := 1
		n := arg
		switch {
		case strings.HasSuffix(arg, "d"):
			n = strings.TrimSuffix(arg, "d")
		case strings.HasSuffix(arg, "w"):
			n, unit = strings.TrimSuffix(arg, "w"), 7
		}
		if k, err := strconv.Atoi(n); err == nil && k >= 1 && k <= 366 {
			return Repeat{Every: k * unit}, nil
		}
	}
	return Repeat{}, fmt.Errorf("%w: %q", ErrBadRepeat, rule)
}

// Zero reports a rule that repeats nothing.
func (r Repeat) Zero() bool { return r.Every == 0 && len(r.Weekdays) == 0 && r.MonthDay == 0 }

// Next is the first time the rule gives after from, at from's time of day.
func (r Repeat) Next(from time.Time) time.Time {
	switch {
	case r.Every > 0:
		return from.AddDate(0, 0, r.Every)
	case len(r.Weekdays) > 0:
		for i := 1; i <= 7; i++ {
			t := from.AddDate(0, 0, i)
			for _, d := range r.Weekdays {
				if t.Weekday() == d {
					return t
				}
			}
		}
	case r.MonthDay > 0:
		y, m, _ := from.Date()
		for i := 0; i < 24; i++ {
			// The month after from, then the one after: a day that has
			// already passed in from's month is next month's.
			first := time.Date(y, m+time.Month(i), 1, from.Hour(), from.Minute(), from.Second(), 0, from.Location())
			last := first.AddDate(0, 1, -1).Day()
			t := first.AddDate(0, 0, min(r.MonthDay, last)-1)
			if t.After(from) {
				return t
			}
		}
	}
	return time.Time{}
}

// NextAfter is Next, stepped until it is after now: the occurrence to plan,
// not the ones missed.
func (r Repeat) NextAfter(from, now time.Time) time.Time {
	t := r.Next(from)
	for i := 0; i < 1000 && !t.IsZero() && !t.After(now); i++ {
		t = r.Next(t)
	}
	return t
}
