package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/update"
)

// storeWorld is one store test's machine: a release's manifest and a
// WhatsApp build served over httptest as TEND_RELEASE_BASE, tend's data,
// state and home in temp directories (never the owner's ~/.claude.json),
// and the agents faked.
type storeWorld struct {
	srv      *httptest.Server
	data     string
	manifest update.Manifest
	down     bool
}

func storeSeams(t *testing.T) *storeWorld {
	t.Helper()
	dir := t.TempDir()
	w := &storeWorld{data: filepath.Join(dir, "data")}
	build := []byte("#!/bin/sh\necho whatsapp\n")
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if w.down {
			http.Error(rw, "down", http.StatusBadGateway)
			return
		}
		switch r.URL.Path {
		case "/v0.22.0/latest.json":
			_ = json.NewEncoder(rw).Encode(w.manifest)
		case "/whatsapp":
			_, _ = rw.Write(build)
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(w.srv.Close)
	w.manifest = update.Manifest{Version: "v0.22.0", Plugins: []update.Plugin{{
		ID:     "whatsapp",
		Assets: map[string]update.Asset{update.Platform(): {URL: w.srv.URL + "/whatsapp", SHA256: sum(build)}},
	}}}
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg-data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "xdg-state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg-config"))
	t.Setenv("TEND_DATA_DIR", w.data)
	t.Setenv("TEND_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("TEND_RUNTIME_DIR", filepath.Join(dir, "run"))
	t.Setenv("TEND_RELEASE_BASE", w.srv.URL)

	oldVersion, oldAgents := Version, pluginAgents
	t.Cleanup(func() { Version, pluginAgents = oldVersion, oldAgents })
	Version = "v0.22.0"
	pluginAgents = func() (addons.Agents, error) { return fakeAgents{}, nil }
	return w
}

// storeSession is a session with the store's screen open and read.
func storeSession(t *testing.T) *Session {
	t.Helper()
	s := bareSession()
	s.tendPath = tendBin
	if tendBin == "" {
		s.tendPath = filepath.Join(t.TempDir(), "tend")
	}
	if err := s.Store(StoreAction{Do: "open"}); err != nil {
		t.Fatal(err)
	}
	waitStore(t, s, func(st *StoreState) bool { return !storeLoading(s) })
	return s
}

func storeLoading(s *Session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tools.store == nil || s.tools.store.loading
}

// storeOf is the store screen's state as QML would be given it.
func storeOf(s *Session) *StoreState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.storeStateLocked()
}

func waitStore(t *testing.T, s *Session, done func(*StoreState) bool) *StoreState {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if st := storeOf(s); st != nil && done(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("the store never got there: %+v", storeOf(s))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func card(t *testing.T, st *StoreState, id string) StorePlugin {
	t.Helper()
	for _, p := range st.Plugins {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no card %q in %+v", id, st.Plugins)
	return StorePlugin{}
}

// TestTheStoreListsTheCatalogAndWhatIsInstalled: opening the screen shows a
// card for each plugin of the running release's catalog, not installed
// until it is. If it regresses, the person sees an empty screen or a
// plugin marked installed that is not.
func TestTheStoreListsTheCatalogAndWhatIsInstalled(t *testing.T) {
	storeSeams(t)
	s := storeSession(t)
	st := storeOf(s)
	if len(st.Plugins) != 1 {
		t.Fatalf("cards = %+v; want one", st.Plugins)
	}
	c := card(t, st, "whatsapp")
	if c.Installed || c.Updatable || c.Busy || c.Name != "WhatsApp" || c.Warning != update.KnownPlugins["whatsapp"].Warning {
		t.Errorf("card = %+v", c)
	}
}

// TestInstallingAPluginWithAWarningNeedsItAccepted: WhatsApp links the
// person's number against WhatsApp's terms, so an install that did not
// accept the warning only says it. If it regresses, one click installs a
// plugin whose cost was never shown.
func TestInstallingAPluginWithAWarningNeedsItAccepted(t *testing.T) {
	w := storeSeams(t)
	s := storeSession(t)
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp"}); err != nil {
		t.Fatal(err)
	}
	st := storeOf(s)
	if st.Message != update.KnownPlugins["whatsapp"].Warning || card(t, st, "whatsapp").Installed {
		t.Errorf("without Accept: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(w.data, "plugins")); err == nil {
		t.Error("something was installed without the warning accepted")
	}
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	st = storeOf(s)
	if c := card(t, st, "whatsapp"); c.Busy {
		t.Errorf("card still busy after the install: %+v", c)
	}
	if !card(t, st, "whatsapp").Installed || st.Message != "WhatsApp is installed; link your phone from the WhatsApp tab" || st.Alert {
		t.Errorf("with Accept: %+v", st)
	}
	if in, _ := addons.List(); len(in) != 1 || in[0].ID != "whatsapp" {
		t.Errorf("record = %+v", in)
	}
}

// TestTheStoreWithoutNetworkKeepsWhatIsInstalled: with the release server
// out of reach the screen still lists the installed plugins, so they can
// be removed, and says the list is the problem. If it regresses, a laptop
// offline loses its Remove button.
func TestTheStoreWithoutNetworkKeepsWhatIsInstalled(t *testing.T) {
	w := storeSeams(t)
	s := storeSession(t)
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	w.down = true
	if err := s.Store(StoreAction{Do: "reload"}); err != nil {
		t.Fatal(err)
	}
	st := storeOf(s)
	if st.Message != "The plugin list could not be reached" || !st.Alert {
		t.Errorf("message = %q alert=%v", st.Message, st.Alert)
	}
	if c := card(t, st, "whatsapp"); !c.Installed || c.Updatable {
		t.Errorf("card = %+v", c)
	}
	if err := s.Store(StoreAction{Do: "remove", ID: "whatsapp"}); err != nil {
		t.Fatal(err)
	}
	if in, _ := addons.List(); len(in) != 0 {
		t.Errorf("record after remove = %+v", in)
	}
}

// TestAPluginWhoseBuildChangedOffersTheUpdate: the catalog's checksum
// differing from the recorded one marks the card Updatable, and Update
// installs the catalog's build. If it regresses, a plugin stays at an old
// build until tend itself updates.
func TestAPluginWhoseBuildChangedOffersTheUpdate(t *testing.T) {
	w := storeSeams(t)
	s := storeSession(t)
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	// The record says an older build than the catalog's.
	rec := filepath.Join(w.data, "plugins", "installed.json")
	raw, _ := os.ReadFile(rec)
	old := strings.Replace(string(raw), w.manifest.Plugins[0].Assets[update.Platform()].SHA256, strings.Repeat("0", 64), 1)
	if err := os.WriteFile(rec, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Store(StoreAction{Do: "reload"}); err != nil {
		t.Fatal(err)
	}
	if c := card(t, storeOf(s), "whatsapp"); !c.Installed || !c.Updatable {
		t.Fatalf("card = %+v; want installed and updatable", c)
	}
	if err := s.Store(StoreAction{Do: "update", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	if c := card(t, storeOf(s), "whatsapp"); c.Updatable {
		t.Errorf("still updatable after Update: %+v", c)
	}
	if in, _ := addons.List(); len(in) != 1 || in[0].SHA256 != w.manifest.Plugins[0].Assets[update.Platform()].SHA256 {
		t.Errorf("the record still has the old build: %+v", in)
	}
}

// TestADevelopmentBuildSaysItHasNoStore: a build from a checkout has no
// release to take plugins from, and the screen says so instead of showing
// an empty list. If it regresses, the person sees a blank screen and no
// reason.
func TestADevelopmentBuildSaysItHasNoStore(t *testing.T) {
	storeSeams(t)
	Version = "development build"
	s := storeSession(t)
	st := storeOf(s)
	if !strings.Contains(st.Message, "development build") || !st.Alert || len(st.Plugins) != 0 {
		t.Errorf("state = %+v", st)
	}
}

// TestUpdatingAPluginThatIsNotInstalledStillAsksForTheWarning: "update" on
// an uninstalled plugin is an install, and gets the install's gate. If it
// regresses, a call with do=update installs WhatsApp without its warning
// ever being accepted.
func TestUpdatingAPluginThatIsNotInstalledStillAsksForTheWarning(t *testing.T) {
	w := storeSeams(t)
	s := storeSession(t)
	if err := s.Store(StoreAction{Do: "update", ID: "whatsapp"}); err != nil {
		t.Fatal(err)
	}
	if st := storeOf(s); st.Message != update.KnownPlugins["whatsapp"].Warning || card(t, st, "whatsapp").Installed {
		t.Errorf("state = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(w.data, "plugins")); err == nil {
		t.Error("installed without the warning accepted")
	}
}

// TestASecondActionWhileOneRunsSaysSo: the store does one plugin at a time,
// and a refused click says why instead of doing nothing. If it regresses,
// the person clicks and sees no reaction.
func TestASecondActionWhileOneRunsSaysSo(t *testing.T) {
	storeSeams(t)
	s := storeSession(t)
	s.mu.Lock()
	s.tools.store.busy = "other"
	s.mu.Unlock()
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	st := storeOf(s)
	if !st.Alert || !strings.Contains(st.Message, "Another plugin") || card(t, st, "whatsapp").Installed {
		t.Errorf("state = %+v", st)
	}
}

// unreadableAgent is the MCP manager with one agent installed whose
// configuration does not parse, as mcp.Manager.List reports it.
type unreadableAgent struct{ fakeAgents }

func (unreadableAgent) List() mcp.Snapshot {
	return mcp.Snapshot{Agents: []mcp.Agent{{ID: "codex", Name: "Codex", Present: true, Error: "config.toml: expected '='"}}}
}

// TestAnAgentWhoseConfigCannotBeReadIsShownOnTheScreen: the install says
// which agent did not get the plugin because its file does not parse, and
// why, in red. If it regresses, the screen says "installed" and that agent
// has no WhatsApp with nothing to say so.
func TestAnAgentWhoseConfigCannotBeReadIsShownOnTheScreen(t *testing.T) {
	storeSeams(t)
	pluginAgents = func() (addons.Agents, error) { return unreadableAgent{}, nil }
	s := storeSession(t)
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	st := storeOf(s)
	if !st.Alert || !strings.Contains(st.Message, "could not register with codex: config.toml: expected '='") {
		t.Errorf("state = %+v", st)
	}
}

// TestTheScreenWaitsForAnUpdateOfTend: while the window's updater runs, an
// install from the Plugins screen is turned away and says why. If it
// regresses, the install races the update's own plugin step.
func TestTheScreenWaitsForAnUpdateOfTend(t *testing.T) {
	w := storeSeams(t)
	s := storeSession(t)
	unlock, err := addons.Lock("update")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := s.Store(StoreAction{Do: "install", ID: "whatsapp", Accept: true}); err != nil {
		t.Fatal(err)
	}
	st := storeOf(s)
	if !st.Alert || st.Message != "An update of tend is running; try again when it has finished" || card(t, st, "whatsapp").Installed {
		t.Errorf("state = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(w.data, "plugins", "whatsapp")); err == nil {
		t.Error("installed during an update")
	}
}
