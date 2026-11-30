// Package prefs keeps what one person arranged in a client between runs:
// the groups folded shut. herdr's client/shell/preferences.rs, ported.
//
// It is the client's, not the session's. Which groups are folded is what
// one viewer is looking at and is never sent to the server (AGENTS.md), so
// it cannot be kept in the session's state file either: it is kept beside
// it, in a file per session the client attaches to, as herdr keeps a file
// per endpoint. The terminal and the window on the same session share that
// file, so a group folded in one is folded in the other the next time it
// opens — the last one to fold or unfold wins, as in herdr.
package prefs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"

	"github.com/auth-com-br/tend/internal/transport"
)

// Prefs is the file's contents. The names are herdr's.
type Prefs struct {
	CollapsedGroups []string `json:"collapsed_groups,omitempty"`
	// RemoteCollapsedGroups are the groups folded on the other machines a
	// terminal shows in its list, by the machine's id in the catalog.
	RemoteCollapsedGroups []Remote `json:"remote_collapsed_groups,omitempty"`
	// Desktop is what only the window keeps (tend's own, not herdr's):
	// the dock's tab open and its width.
	Desktop *Desktop `json:"desktop,omitempty"`
}

// Desktop is the window's part of the file.
type Desktop struct {
	// Dock is the dock's tab open ("files", "tasks", …), "" for none.
	Dock string `json:"dock,omitempty"`
	// DockWidth is the dock's panel's width in pixels, 0 for its own.
	DockWidth int `json:"dock_width,omitempty"`
}

// Remote is one other machine's folded groups.
type Remote struct {
	ProfileID       string   `json:"profile_id"`
	CollapsedGroups []string `json:"collapsed_groups,omitempty"`
}

// Path is the file for a session: host is "" for this computer's, else
// what ssh reaches the other machine as. The name is a hash of the two, as
// herdr's is of the socket path: stable, and safe as a file name whatever
// the host is spelled with.
func Path(host, session string) (string, error) {
	if session == "" {
		session = transport.DefaultSessionName
	}
	dir, err := transport.StateDir()
	if err != nil {
		return "", err
	}
	key, kind := session, "local"
	if host != "" {
		key, kind = host+"\x00"+session, "ssh"
	}
	hash := uint64(0xcbf29ce484222325)
	for _, b := range []byte(key) {
		hash ^= uint64(b)
		hash *= 0x100000001b3
	}
	return filepath.Join(dir, "client-shell", fmt.Sprintf("%s-%016x.json", kind, hash)), nil
}

// Load reads the file. One missing or unreadable is no preferences: a
// client starts with every group open, as it did before there was a file.
func Load(path string) Prefs {
	var p Prefs
	data, err := os.ReadFile(path)
	if err != nil {
		return Prefs{}
	}
	if json.Unmarshal(data, &p) != nil {
		return Prefs{}
	}
	return p
}

var nextTemp atomic.Uint64

// Store writes the file whole, through a temporary file renamed over it,
// so that two clients folding at once leave one's preferences complete
// rather than a mix of both half-written.
func Store(path string, p Prefs) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("could not keep the client's preferences: %w", err)
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp-%d-%d", path, os.Getpid(), nextTemp.Add(1))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("could not keep the client's preferences: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("could not keep the client's preferences: %w", err)
	}
	return nil
}

// Update changes the file in place: what is in it now is read, change
// sets its own part, and the whole is written. Each client keeps only its
// part — the terminal its folds, the window its folds and its dock — so a
// client writing what it knows must not drop what the other wrote.
// Two clients updating at the same moment can still lose one's change;
// the file is a preference, not a record, and the next change writes it.
func Update(path string, change func(*Prefs)) error {
	p := Load(path)
	change(&p)
	return Store(path, p)
}

// Folded is a list of groups as the set the clients keep.
func Folded(groups []string) map[string]bool {
	m := make(map[string]bool, len(groups))
	for _, g := range groups {
		m[g] = true
	}
	return m
}

// Groups is the set as the sorted list the file keeps: only the groups
// folded, so that a group unfolded is not a line in the file forever.
func Groups(folded map[string]bool) []string {
	var out []string
	for g, shut := range folded {
		if shut {
			out = append(out, g)
		}
	}
	sort.Strings(out)
	return out
}
