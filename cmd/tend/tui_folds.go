package main

import (
	"slices"
	"strings"

	"github.com/auth-com-br/tend/internal/prefs"
)

// The groups folded shut are kept between runs, as herdr keeps them
// (client/shell/preferences.rs): a file per session attached to, read once
// at start and written whole on every fold. Without it, every group came
// back open each time tend was opened, however it had been left.

// loadFolds reads the file for the session the client starts on. It is
// that session's file for the whole run, as herdr's is its endpoint's:
// going to another machine in the list does not move what is kept.
func (t *tui) loadFolds() {
	path, err := prefs.Path(t.host, t.session)
	if err != nil {
		return
	}
	p := prefs.Load(path)
	t.mu.Lock()
	t.prefsPath = path
	for g := range prefs.Folded(p.CollapsedGroups) {
		t.folded[g] = true
	}
	t.savedRemote = make(map[string]map[string]bool)
	for _, r := range p.RemoteCollapsedGroups {
		t.savedRemote[r.ProfileID] = prefs.Folded(r.CollapsedGroups)
	}
	t.mu.Unlock()
}

// takeSavedRemote is the other machines' folds read at start, for the list
// of machines being made. Called with t.mu held.
func (t *tui) takeSavedRemote() map[string]map[string]bool {
	m := t.savedRemote
	t.savedRemote = nil
	if m == nil {
		m = make(map[string]map[string]bool)
	}
	return m
}

// foldsLocked is what to write down now. Called with t.mu held; the
// writing is done after, since no file is written under the lock every
// frame needs.
func (t *tui) foldsLocked() *prefs.Prefs {
	if t.prefsPath == "" {
		return nil
	}
	p := &prefs.Prefs{CollapsedGroups: prefs.Groups(t.folded)}
	remote := t.savedRemote
	if t.machines != nil {
		remote = t.machines.remoteFolded
	}
	for id, groups := range remote {
		if g := prefs.Groups(groups); len(g) > 0 {
			p.RemoteCollapsedGroups = append(p.RemoteCollapsedGroups, prefs.Remote{ProfileID: id, CollapsedGroups: g})
		}
	}
	slices.SortFunc(p.RemoteCollapsedGroups, func(a, b prefs.Remote) int { return strings.Compare(a.ProfileID, b.ProfileID) })
	return p
}

// saveFolds writes what foldsLocked gave. A failure is said, and the fold
// stands for this run: it is only the next run that will not have it.
func (t *tui) saveFolds(p *prefs.Prefs) {
	if p == nil {
		return
	}
	t.mu.Lock()
	path := t.prefsPath
	t.mu.Unlock()
	if err := prefs.Update(path, func(on *prefs.Prefs) {
		on.CollapsedGroups, on.RemoteCollapsedGroups = p.CollapsedGroups, p.RemoteCollapsedGroups
	}); err != nil {
		t.setMessage(err.Error(), true)
	}
}
