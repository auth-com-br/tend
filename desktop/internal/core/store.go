package core

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/update"
)

// The Plugins screen: the window's face of the plugin store, as `tend
// plugin store` (cmd/tend/storecmd.go) is the terminal's. A card for each
// plugin of the running release's catalog and for each one installed,
// with Install, Remove or Update, and the plugin's warning shown before an
// install that has one. Everything is internal/addons'; this is only the
// screen's state and the choice of the two things the store needs from the
// window: the MCP manager (pluginAgents) and the tend agents are told to
// run.

const panelStore = "store"

// StorePlugin is one card. Updatable is an installed plugin whose build
// differs from the catalog's (the recorded checksum is not the catalog's);
// Busy, one being installed, updated or removed now.
type StorePlugin struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Warning     string `json:"warning,omitempty"`
	Installed   bool   `json:"installed"`
	Updatable   bool   `json:"updatable,omitempty"`
	Busy        bool   `json:"busy,omitempty"`
}

// StoreState is the screen as QML draws it.
type StoreState struct {
	Plugins []StorePlugin `json:"plugins"`
	Message string        `json:"message,omitempty"`
	Alert   bool          `json:"alert,omitempty"`
	Loading bool          `json:"loading,omitempty"`
}

// StoreAction is what the screen asks for: Do one of "open", "reload",
// "install", "remove" and "update", on the plugin ID. Accept says the
// person has seen the plugin's warning.
type StoreAction struct {
	Do     string `json:"do"`
	ID     string `json:"id"`
	Accept bool   `json:"accept"`
}

// storeScreen is the screen's state and the catalog it was drawn from.
type storeScreen struct {
	catalog   []update.Plugin
	installed []addons.Installed
	busy      string
	loading   bool
	message   string
	alert     bool
}

// afterInstall is what a plugin's install tells the person to do next,
// when there is something: WhatsApp is useless until the phone is linked.
var afterInstall = map[string]string{
	"whatsapp": "; link your phone from the WhatsApp tab",
}

// storeVersion is the release whose catalog the store reads: the window's
// own, as the terminal passes its own, so a plugin is the build made with
// this tend. A build from a checkout has none.
func storeVersion() string { return Version }

// storeStateLocked builds the screen's state from what was read. The caller
// holds the lock.
func (s *Session) storeStateLocked() *StoreState {
	v := s.tools.store
	if v == nil {
		return nil
	}
	have := map[string]addons.Installed{}
	for _, in := range v.installed {
		have[in.ID] = in
	}
	st := &StoreState{Plugins: []StorePlugin{}, Message: v.message, Alert: v.alert, Loading: v.loading}
	seen := map[string]bool{}
	for _, p := range v.catalog {
		seen[p.ID] = true
		in, ok := have[p.ID]
		c := StorePlugin{ID: p.ID, Name: p.Name, Description: p.Description, Warning: p.Warning, Installed: ok, Busy: v.busy == p.ID}
		if a, has := p.Assets[update.Platform()]; ok && has && a.SHA256 != "" && a.SHA256 != in.SHA256 {
			c.Updatable = true
		}
		st.Plugins = append(st.Plugins, c)
	}
	// An installed plugin the catalog does not list (the list could not be
	// read, or this release no longer ships it) keeps its card, so it can
	// still be removed.
	var rest []string
	for id := range have {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	for _, id := range rest {
		k := update.KnownPlugins[id]
		name := k.Name
		if name == "" {
			name = id
		}
		st.Plugins = append(st.Plugins, StorePlugin{ID: id, Name: name, Description: k.Description, Warning: k.Warning, Installed: true, Busy: v.busy == id})
	}
	return st
}

// loadStore reads the catalog and the record again; message, when set, is
// said once it has been (in red when alert). The network is read with no
// lock held, off the window's thread (every dispatched action and the
// screen's own load run there), and the screen says it is reading.
func (s *Session) loadStore(message string, alert bool) {
	s.mu.Lock()
	v := s.tools.store
	if v == nil {
		s.mu.Unlock()
		return
	}
	v.loading = true
	s.mu.Unlock()
	s.stateChanged()

	catalog, catErr := addons.Catalog(storeVersion())
	installed, listErr := addons.List()

	s.mu.Lock()
	if s.tools.store != v {
		s.mu.Unlock()
		return // closed while it read
	}
	v.loading = false
	v.catalog, v.installed = catalog, installed
	switch {
	case message != "":
		v.message, v.alert = message, alert
	case listErr != nil:
		v.message, v.alert = "The list of installed plugins could not be read: "+listErr.Error(), true
	case catErr != nil && strings.Contains(catErr.Error(), "has no store"):
		v.message, v.alert = "This is a development build: it has no plugin store. Releases have one.", true
	case catErr != nil:
		v.message, v.alert = "The plugin list could not be reached", true
	default:
		v.message, v.alert = "", false
	}
	s.mu.Unlock()
	s.stateChanged()
}

// storeSay changes the line at the screen's foot.
func (s *Session) storeSay(msg string, alert bool) {
	s.mu.Lock()
	if v := s.tools.store; v != nil {
		v.message, v.alert = msg, alert
	}
	s.mu.Unlock()
	s.stateChanged()
}

// ownTend is the absolute path agents are told to run: the tend the window
// uses (FindTendNoted: beside the window, or the data directory's for an
// AppImage), named as addons.TendPath names it — symlinks resolved, so
// neither a link nor the AppImage's mount, which is gone with the window,
// ends up in an agent's file, and the updater names the same tend the same
// way.
func (s *Session) ownTend() (string, error) {
	if s.tendPath == "" {
		return "", errors.New("the window does not know where tend is")
	}
	p, err := addons.TendPath(s.tendPath)
	if err != nil {
		return "", fmt.Errorf("tend is not at %s: %w", s.tendPath, err)
	}
	return p, nil
}

// Store does what the screen asks. An install or an update waits for the
// download, so it runs off the main thread, as every dispatched action
// does; meanwhile the card says it is busy.
func (s *Session) Store(a StoreAction) error {
	switch a.Do {
	case "open":
		s.OpenPanel(panelStore)
		return nil
	case "reload":
		s.loadStore("", false)
		return nil
	case "install", "update":
		return s.storeInstall(a)
	case "remove":
		return s.storeRemove(a.ID)
	}
	return fmt.Errorf("the plugins screen has no %q", a.Do)
}

// storeBegin marks id busy, refusing when the screen is closed or another
// card is already at work.
func (s *Session) storeBegin(id string) (*storeScreen, bool) {
	s.mu.Lock()
	v := s.tools.store
	if v == nil {
		s.mu.Unlock()
		return nil, false
	}
	if v.busy != "" {
		v.message, v.alert = "Another plugin is being installed or removed; wait for it", true
		s.mu.Unlock()
		s.stateChanged()
		return nil, false
	}
	v.busy = id
	v.message, v.alert = "", false
	s.mu.Unlock()
	s.stateChanged()
	return v, true
}

func (s *Session) storeEnd(v *storeScreen) {
	s.mu.Lock()
	v.busy = ""
	s.mu.Unlock()
}

func (s *Session) storeInstall(a StoreAction) error {
	s.mu.Lock()
	v := s.tools.store
	var plug *update.Plugin
	have := false
	if v != nil {
		for _, in := range v.installed {
			have = have || in.ID == a.ID
		}
		for i := range v.catalog {
			if v.catalog[i].ID == a.ID {
				p := v.catalog[i]
				plug = &p
			}
		}
	}
	s.mu.Unlock()
	if v == nil {
		return nil
	}
	if plug == nil {
		s.storeSay(fmt.Sprintf("The store has no plugin called %q", a.ID), true)
		return nil
	}
	// An update of what is not installed is an install, and gets the same
	// gate: only an installed plugin's warning was accepted already.
	if !have {
		a.Do = "install"
	}
	// The warning is a cost the person accepts knowingly: said, and the
	// install waits for the screen to ask again with it accepted.
	if plug.Warning != "" && !a.Accept && a.Do == "install" {
		s.storeSay(plug.Warning, false)
		return nil
	}
	tend, err := s.ownTend()
	if err != nil {
		s.storeSay(err.Error(), true)
		return nil
	}
	agents, err := pluginAgents()
	if err != nil {
		s.storeSay(err.Error(), true)
		return nil
	}
	if _, ok := s.storeBegin(a.ID); !ok {
		return nil
	}
	res, err := addons.Install(*plug, storeVersion(), tend, agents)
	s.storeEnd(v)
	if err != nil {
		s.loadStore(storeFailure(err), true)
		return nil
	}
	msg := plug.Name + " is installed" + afterInstall[plug.ID]
	if a.Do == "update" {
		msg = plug.Name + " is updated"
	}
	alert := false
	if len(res.Failed) > 0 {
		var bad []string
		for ag, why := range res.Failed {
			bad = append(bad, ag+": "+why)
		}
		sort.Strings(bad)
		msg += " (could not register with " + strings.Join(bad, "; ") + ")"
		alert = true
	}
	s.loadStore(msg, alert)
	return nil
}

func (s *Session) storeRemove(id string) error {
	agents, err := pluginAgents()
	if err != nil {
		s.storeSay(err.Error(), true)
		return nil
	}
	v, ok := s.storeBegin(id)
	if !ok {
		return nil
	}
	err = addons.Remove(id, agents)
	s.storeEnd(v)
	if err != nil {
		s.loadStore(storeFailure(err), true)
		return nil
	}
	name := id
	if k, ok := update.KnownPlugins[id]; ok {
		name = k.Name
	}
	s.loadStore(name+" is removed", false)
	return nil
}

// storeFailure says plainly what the store's named failures mean.
func storeFailure(err error) string {
	switch {
	case errors.Is(err, addons.ErrUpdateRunning):
		return "An update of tend is running; try again when it has finished"
	case errors.Is(err, addons.ErrBusy):
		return "An update or install is already running; try again when it has finished"
	case errors.Is(err, addons.ErrNoChecksum):
		return "The release gives no checksum for this plugin, so it cannot be verified"
	}
	return err.Error()
}
