package core

import (
	"fmt"

	"github.com/auth-com-br/tend/internal/accounts"
	"github.com/auth-com-br/tend/internal/tickets"
)

// The errors and tickets tabs connect a server or an account in the window,
// as the TUI's panels do in their connect boxes: internal/accounts tries
// the token, keeps it (the keyring when there is one) and writes the
// source to the settings file as the one in use; the window then reads the
// settings again and lists from it. Before, the tabs only said to connect
// in the TUI, and the owner found no way to do it from the window.

// ConnectState is a connect form as QML draws it.
type ConnectState struct {
	// Testing is the token being tried.
	Testing bool   `json:"testing,omitempty"`
	Error   string `json:"error,omitempty"`
}

// TrackerKind is a tracker the tickets tab connects, and what its token is.
type TrackerKind struct {
	Kind string `json:"kind"`
	// Site is whether it asks for its site and an email (Jira).
	Site bool   `json:"site,omitempty"`
	Help string `json:"help"`
}

// trackerKinds are the trackers, with the TUI's words for where each
// token is made (internal/ui/tickets.go).
func trackerKinds() []TrackerKind {
	help := map[tickets.Kind]string{
		tickets.Linear:       "a personal API key: Linear → Settings → Security & access",
		tickets.Jira:         "the site; the email and an API token for Jira Cloud, a PAT alone for Server",
		tickets.ClickUp:      "a personal token: ClickUp → Settings → Apps",
		tickets.IssueGateway: "a token from the gateway: issue.auth.com.br → Configurações",
	}
	var out []TrackerKind
	for _, k := range tickets.Kinds {
		out = append(out, TrackerKind{Kind: string(k), Site: k == tickets.Jira, Help: help[k]})
	}
	return out
}

// connectErrorServer tries and keeps a GlitchTip or Sentry server, off the
// main thread, and lists its errors when it is kept.
func (s *Session) connectErrorServer(url, token string) {
	s.mu.Lock()
	t := &s.dock.errors
	t.connect = ConnectState{Testing: true}
	cfg := s.cfg
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		got, err := accounts.ErrorServer(cfg, url, token)
		if err == nil {
			err = s.ReloadSettings()
		}
		s.mu.Lock()
		t := &s.dock.errors
		if err != nil {
			t.connect = ConnectState{Error: err.Error()}
			s.mu.Unlock()
			s.stateChanged()
			return
		}
		// Read anew, from the server just kept: its token, its projects.
		t.connect, t.adding = ConnectState{}, false
		t.opened, t.source, t.projectOf, t.scope = false, got.Name, "", 0
		s.mu.Unlock()
		s.say(fmt.Sprintf("connected to %s: %d organizations", hostOf(url), got.Orgs))
		s.loadDock("errors")
	}()
}

// connectTracker tries and keeps a tracker account, and lists its tickets
// when it is kept.
func (s *Session) connectTracker(acct tickets.Account) {
	s.mu.Lock()
	t := &s.dock.tickets
	t.connect = ConnectState{Testing: true}
	cfg := s.cfg
	s.mu.Unlock()
	s.stateChanged()
	go func() {
		got, err := accounts.Tracker(cfg, acct)
		if err == nil {
			err = s.ReloadSettings()
		}
		s.mu.Lock()
		t := &s.dock.tickets
		if err != nil {
			t.connect = ConnectState{Error: err.Error()}
			s.mu.Unlock()
			s.stateChanged()
			return
		}
		t.connect, t.adding = ConnectState{}, false
		t.opened, t.source, t.scopesOf, t.scope = false, got.Name, "", 0
		s.mu.Unlock()
		s.say("connected to " + string(acct.Kind) + " as " + got.Who)
		s.loadDock("tickets")
	}()
}
