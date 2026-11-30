package core

import "github.com/auth-com-br/tend/internal/prefs"

// The groups folded shut are kept between runs, in the file the terminal
// keeps them in for the same session (internal/prefs, herdr's
// client/shell/preferences.rs): a group folded in the window is folded the
// next time either one opens. A window on another machine has that
// machine's file, kept on this computer, as its folds are this person's.

// loadFolds reads the file for the place the window opens on.
func (s *Session) loadFolds() {
	path, err := prefs.Path(s.place.Host, s.name)
	if err != nil {
		return
	}
	p := prefs.Load(path)
	s.mu.Lock()
	s.prefsPath = path
	for g := range prefs.Folded(p.CollapsedGroups) {
		s.folded[g] = true
	}
	s.mu.Unlock()
}

// foldsLocked is what to write down now, with s.mu held; the file is
// written after it is let go.
func (s *Session) foldsLocked() *prefs.Prefs {
	if s.prefsPath == "" {
		return nil
	}
	return &prefs.Prefs{CollapsedGroups: prefs.Groups(s.folded)}
}

// saveFolds writes it. The terminal's other machines are kept as they
// were: the window has no list of them, and writing the file without them
// would unfold them there.
func (s *Session) saveFolds(p *prefs.Prefs) {
	if p == nil {
		return
	}
	s.mu.Lock()
	path := s.prefsPath
	s.mu.Unlock()
	p.RemoteCollapsedGroups = prefs.Load(path).RemoteCollapsedGroups
	if err := prefs.Store(path, *p); err != nil {
		s.say(err.Error())
	}
}
