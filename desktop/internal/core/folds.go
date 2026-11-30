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
	if d := p.Desktop; d != nil {
		s.dockWidth = d.DockWidth
		s.dockAtStart = d.Dock
	}
	s.mu.Unlock()
}

// The dock is kept as it was left, as the folds are: the tab open, or
// none, and the width it was dragged to. Without it, a window opened again
// had lost both, whatever it had been doing with them.

// saveDock writes the dock's tab open now.
func (s *Session) saveDock() {
	s.mu.Lock()
	tab := s.dock.tab
	s.mu.Unlock()
	s.updatePrefs(func(on *prefs.Prefs) {
		if on.Desktop == nil {
			on.Desktop = &prefs.Desktop{}
		}
		on.Desktop.Dock = tab
	})
}

// SetDockWidth is the dock's panel dragged to a width, kept for the next
// time the window opens.
func (s *Session) SetDockWidth(width int) {
	if width <= 0 {
		return
	}
	s.mu.Lock()
	same := s.dockWidth == width
	s.dockWidth = width
	s.mu.Unlock()
	if same {
		return
	}
	s.updatePrefs(func(on *prefs.Prefs) {
		if on.Desktop == nil {
			on.Desktop = &prefs.Desktop{}
		}
		on.Desktop.DockWidth = width
	})
}

// reopenDock opens the tab the dock had open when the window was last
// closed, once the session is there to read it from.
func (s *Session) reopenDock() {
	s.mu.Lock()
	tab := s.dockAtStart
	s.dockAtStart = ""
	open := s.dock.tab != ""
	s.mu.Unlock()
	if tab != "" && !open {
		s.ToggleDock(tab)
	}
}

// foldsLocked is what to write down now, with s.mu held; the file is
// written after it is let go.
func (s *Session) foldsLocked() *prefs.Prefs {
	if s.prefsPath == "" {
		return nil
	}
	return &prefs.Prefs{CollapsedGroups: prefs.Groups(s.folded)}
}

// saveFolds writes it, the window's folds alone: the terminal's other
// machines and the dock are kept as they were.
func (s *Session) saveFolds(p *prefs.Prefs) {
	if p == nil {
		return
	}
	s.updatePrefs(func(on *prefs.Prefs) { on.CollapsedGroups = p.CollapsedGroups })
}

// updatePrefs changes the window's part of the file. A failure is said:
// the change stands for this run, only the next will not have it.
func (s *Session) updatePrefs(change func(*prefs.Prefs)) {
	s.mu.Lock()
	path := s.prefsPath
	s.mu.Unlock()
	if path == "" {
		return
	}
	if err := prefs.Update(path, change); err != nil {
		s.say(err.Error())
	}
}
