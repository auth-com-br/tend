package accounts

import (
	"errors"
	"testing"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/tickets"
)

// TestNothingIsTriedWithoutWhatItNeeds: a server with no address or no
// token, Jira with no site, and an account with no token are refused before
// anything is asked of the network or written. If it regresses, a half-
// filled form reaches a tracker, or the settings file.
func TestNothingIsTriedWithoutWhatItNeeds(t *testing.T) {
	cfg := config.Defaults()
	for _, c := range [][2]string{{"", "t"}, {"https://", "t"}, {"https://glitchtip.example", ""}} {
		if _, err := ErrorServer(cfg, c[0], c[1]); !errors.Is(err, ErrBothNeeded) {
			t.Errorf("ErrorServer(%q, %q) = %v", c[0], c[1], err)
		}
	}
	if _, err := Tracker(cfg, tickets.Account{Kind: tickets.Jira, URL: "https://", Token: "t"}); err == nil {
		t.Error("Jira was tried with no site")
	}
	if _, err := Tracker(cfg, tickets.Account{Kind: tickets.Linear}); err == nil {
		t.Error("an account was tried with no token")
	}
}

// TestATrackerAccountIsNamedUniquely: an account is kept under its tracker
// and who it is — Jira's under its site — and a second of the same name
// gets a number. If it regresses, a second account replaces the first.
func TestATrackerAccountIsNamedUniquely(t *testing.T) {
	cfg := config.Defaults()
	if n := TrackerSourceName(cfg, "linear", "ana@shop.com", ""); n != "linear-"+config.ErrorSourceName("ana@shop.com") {
		t.Errorf("linear's name is %q", n)
	}
	if n := TrackerSourceName(cfg, "jira", "ana", "https://shop.atlassian.net"); n != "jira-"+config.ErrorSourceName("https://shop.atlassian.net") {
		t.Errorf("jira's name is %q", n)
	}
	first := TrackerSourceName(cfg, "linear", "ana", "")
	cfg.Tickets.Sources = map[string]config.TicketSource{first: {Kind: "linear"}}
	if second := TrackerSourceName(cfg, "linear", "ana", ""); second == first || second != first+"-2" {
		t.Errorf("the second account is %q (the first is %q)", second, first)
	}
}
