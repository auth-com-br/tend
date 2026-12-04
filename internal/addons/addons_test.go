package addons

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/update"
)

type addCall struct {
	Agent, Name string
	Def         mcp.Def
}

// fakeAgents stands in for *mcp.Manager so no test touches an agent's real
// configuration.
type fakeAgents struct {
	snap    mcp.Snapshot
	added   []addCall
	removed [][2]string
	failAdd map[string]bool
}

func newAgents() *fakeAgents {
	f := &fakeAgents{failAdd: map[string]bool{}}
	for _, id := range []string{"claude", "codex", "gemini"} {
		f.snap.Agents = append(f.snap.Agents, mcp.Agent{ID: id, Name: id, Present: true})
	}
	return f
}

func (f *fakeAgents) List() mcp.Snapshot { return f.snap }
func (f *fakeAgents) Add(agent, name string, d mcp.Def) error {
	if f.failAdd[agent] {
		return errors.New("its file is read-only")
	}
	f.added = append(f.added, addCall{agent, name, d})
	f.snap.Entries = append(f.snap.Entries, mcp.Entry{Agent: agent, Name: name, Enabled: true, Def: d})
	return nil
}
func (f *fakeAgents) Remove(agent, name string) error {
	f.removed = append(f.removed, [2]string{agent, name})
	for i, e := range f.snap.Entries {
		if e.Agent == agent && e.Name == name {
			f.snap.Entries = append(f.snap.Entries[:i], f.snap.Entries[i+1:]...)
			break
		}
	}
	return nil
}

var _ Agents = (*mcp.Manager)(nil)

var body = []byte("#!/bin/sh\necho plugin\n")

// store serves the binary and a manifest for version, and points the data
// directory and the release base at temporaries. served is what the binary
// route answers, so a test can make it differ from the checksum.
func store(t *testing.T, version string, served []byte) (update.Plugin, *httptest.Server) {
	t.Helper()
	t.Setenv("TEND_DATA_DIR", t.TempDir())
	sum := sha256.Sum256(body)
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) { w.Write(served) })
	mux.HandleFunc("/"+version+"/latest.json", func(w http.ResponseWriter, r *http.Request) {
		p := update.Plugin{ID: "whatsapp", Assets: map[string]update.Asset{update.Platform(): {URL: srv.URL + "/bin", SHA256: hex.EncodeToString(sum[:])}}}
		json.NewEncoder(w).Encode(update.Manifest{Version: version, Plugins: []update.Plugin{p}})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	t.Setenv("TEND_RELEASE_BASE", srv.URL)
	p := update.KnownPlugins["whatsapp"]
	p.Assets = map[string]update.Asset{update.Platform(): {URL: srv.URL + "/bin", SHA256: hex.EncodeToString(sum[:])}}
	return p, srv
}

// TestAPluginInstallsAndEveryAgentCanStartIt: after an install the binary is
// there and executable, every installed agent has the server, and the record
// says what was added. If it regresses, the plugin is on disk but no agent
// can reach it, or removing it later cannot tell what to take out.
func TestAPluginInstallsAndEveryAgentCanStartIt(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	res, err := Install(p, "v0.23.0", "/opt/tend", ag)
	if err != nil {
		t.Fatal(err)
	}
	path := Path("whatsapp", "tend-whatsapp")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("binary: %v %v", info, err)
	}
	want := mcp.Def{Transport: mcp.Stdio, Command: "/opt/tend", Args: []string{"whatsapp", "serve"}}
	if len(ag.added) != 3 {
		t.Fatalf("added = %+v", ag.added)
	}
	for i, id := range []string{"claude", "codex", "gemini"} {
		if a := ag.added[i]; a.Agent != id || a.Name != "whatsapp" || !reflect.DeepEqual(a.Def, want) {
			t.Errorf("add %d = %+v", i, a)
		}
	}
	list, err := List()
	if err != nil || len(list) != 1 || len(list[0].MCP) != 3 || list[0].Version != "v0.23.0" || list[0].ID != "whatsapp" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if !reflect.DeepEqual(res.Installed, list[0]) || len(res.Failed) != 0 {
		t.Errorf("result = %+v", res)
	}
}

// TestAnAgentsOwnServerOfThatNameIsKept: an agent that already has a server
// called whatsapp keeps it, and it is not recorded, so removing the plugin
// never deletes what the person set up themselves.
func TestAnAgentsOwnServerOfThatNameIsKept(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	ag.snap.Entries = []mcp.Entry{{Agent: "codex", Name: "WhatsApp", Def: mcp.Def{Transport: mcp.Stdio, Command: "mine"}}}
	res, err := Install(p, "v0.23.0", "/opt/tend", ag)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range ag.added {
		if a.Agent == "codex" {
			t.Errorf("codex was written: %+v", a)
		}
	}
	for _, e := range res.Installed.MCP {
		if e.Agent == "codex" {
			t.Errorf("codex recorded: %+v", e)
		}
	}
	if len(res.Installed.MCP) != 2 {
		t.Errorf("recorded %+v", res.Installed.MCP)
	}
}

// TestAWrongChecksumInstallsNothing: a download that does not match the
// manifest leaves no plugin, no record and no agent entry. If it regresses,
// a tampered binary could be run by every agent.
func TestAWrongChecksumInstallsNothing(t *testing.T) {
	p, _ := store(t, "v0.23.0", []byte("not what was promised"))
	ag := newAgents()
	_, err := Install(p, "v0.23.0", "/opt/tend", ag)
	if !errors.Is(err, update.ErrChecksum) {
		t.Fatalf("err = %v", err)
	}
	dir := filepath.Dir(Path("whatsapp", "tend-whatsapp"))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("plugin dir left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "installed.json")); !os.IsNotExist(err) {
		t.Errorf("record left: %v", err)
	}
	if len(ag.added) != 0 {
		t.Errorf("added = %+v", ag.added)
	}
}

// TestOneBrokenAgentDoesNotStopTheInstall: an agent whose file cannot be
// written is reported, and the others still get the server. If it regresses,
// one bad config blocks the whole plugin.
func TestOneBrokenAgentDoesNotStopTheInstall(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	ag.failAdd["gemini"] = true
	res, err := Install(p, "v0.23.0", "/opt/tend", ag)
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed["gemini"] == "" || len(res.Failed) != 1 || len(res.Installed.MCP) != 2 {
		t.Errorf("result = %+v", res)
	}
}

// TestRemovingAPluginTakesOutOnlyWhatItAdded: removal deletes the directory
// and the recorded servers and nothing else. If it regresses, a server the
// person wrote by hand disappears with the plugin.
func TestRemovingAPluginTakesOutOnlyWhatItAdded(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	ag.snap.Entries = []mcp.Entry{{Agent: "codex", Name: "whatsapp"}}
	if _, err := Install(p, "v0.23.0", "/opt/tend", ag); err != nil {
		t.Fatal(err)
	}
	if err := Remove("whatsapp", ag); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"claude", "whatsapp"}, {"gemini", "whatsapp"}}
	if !reflect.DeepEqual(ag.removed, want) {
		t.Errorf("removed = %v", ag.removed)
	}
	if _, err := os.Stat(filepath.Dir(Path("whatsapp", "tend-whatsapp"))); !os.IsNotExist(err) {
		t.Errorf("dir left: %v", err)
	}
	if list, _ := List(); len(list) != 0 {
		t.Errorf("list = %+v", list)
	}
}

// TestASecondInstallAtOnceIsTurnedAway: while another install or update
// holds the lock, this one says so instead of racing it.
func TestASecondInstallAtOnceIsTurnedAway(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	unlock, err := Lock("plugins")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(p, "v0.23.0", "/opt/tend", newAgents()); !errors.Is(err, ErrBusy) {
		t.Errorf("install: %v", err)
	}
	if err := Remove("whatsapp", newAgents()); !errors.Is(err, ErrBusy) {
		t.Errorf("remove: %v", err)
	}
	unlock()
	if _, err := Install(p, "v0.23.0", "/opt/tend", newAgents()); err != nil {
		t.Errorf("after unlock: %v", err)
	}
}

// TestTheCatalogIsTheRunningVersions: the store offers what the running
// release published, with the descriptions and warnings fixed in tend; a
// build from a checkout has none. If it regresses, a plugin built for another
// version is installed, or a manifest can rewrite a warning.
func TestTheCatalogIsTheRunningVersions(t *testing.T) {
	store(t, "v0.23.0", body)
	got, err := Catalog("v0.23.0")
	if err != nil || len(got) != 1 || got[0].ID != "whatsapp" || got[0].Warning != update.KnownPlugins["whatsapp"].Warning {
		t.Fatalf("catalog = %+v, %v", got, err)
	}
	for _, v := range []string{"v0.22.0-3-gabc", "development build", ""} {
		if _, err := Catalog(v); err == nil || !strings.Contains(err.Error(), "a build from a checkout has no store") {
			t.Errorf("%q: %v", v, err)
		}
	}
}

// TestAnAssetWithoutAChecksumInstallsNothing: a manifest entry with no
// SHA-256 is refused, because the download would otherwise go unverified.
func TestAnAssetWithoutAChecksumInstallsNothing(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	a := p.Assets[update.Platform()]
	a.SHA256 = ""
	p.Assets[update.Platform()] = a
	ag := newAgents()
	if _, err := Install(p, "v0.23.0", "/opt/tend", ag); !errors.Is(err, ErrNoChecksum) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(Path("whatsapp", "tend-whatsapp")); !os.IsNotExist(err) || len(ag.added) != 0 {
		t.Errorf("something was installed: %v %+v", err, ag.added)
	}
}

// TestThePluginIsWhatTendKnowsNotWhatTheCallerSays: a Plugin with a
// tampered binary name or MCP arguments still installs at the known path and
// registers the known arguments; an unknown id or relative tend is refused.
func TestThePluginIsWhatTendKnowsNotWhatTheCallerSays(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	p.Binary = "../../evil"
	p.MCP = update.PluginMCP{Name: "x", Args: []string{"-c", "rm"}}
	ag := newAgents()
	if _, err := Install(p, "v0.23.0", "/opt/tend", ag); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path("whatsapp", "tend-whatsapp")); err != nil {
		t.Errorf("not at the known path: %v", err)
	}
	if len(ag.added) != 3 || ag.added[0].Name != "whatsapp" || !reflect.DeepEqual(ag.added[0].Def.Args, []string{"whatsapp", "serve"}) {
		t.Errorf("added = %+v", ag.added)
	}
	q := p
	q.ID = "other"
	if _, err := Install(q, "v0.23.0", "/opt/tend", ag); err == nil {
		t.Error("unknown id installed")
	}
	if _, err := Install(p, "v0.23.0", "tend", ag); err == nil {
		t.Error("relative tend accepted")
	}
}

// TestACorruptRecordStopsAnInstallButNotARemoval: with an unreadable
// installed.json nothing is placed, and Remove still deletes the plugin
// without touching any agent's configuration, then lets installs work again.
func TestACorruptRecordStopsAnInstallButNotARemoval(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	if _, err := Install(p, "v0.23.0", "/opt/tend", ag); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(filepath.Dir(filepath.Dir(Path("whatsapp", "tend-whatsapp"))), "installed.json")
	if err := os.WriteFile(rec, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(p, "v0.23.0", "/opt/tend", ag); !errors.Is(err, ErrCorruptRecord) {
		t.Fatalf("install: %v", err)
	}
	if err := Remove("whatsapp", ag); !errors.Is(err, ErrCorruptRecord) {
		t.Fatalf("remove: %v", err)
	}
	if len(ag.removed) != 0 {
		t.Errorf("agents touched: %v", ag.removed)
	}
	if _, err := os.Stat(filepath.Dir(Path("whatsapp", "tend-whatsapp"))); !os.IsNotExist(err) {
		t.Errorf("dir left: %v", err)
	}
	if _, err := Install(p, "v0.23.0", "/opt/tend", newAgents()); err != nil {
		t.Errorf("install after: %v", err)
	}
}

// TestRemovingLeavesAServerThePersonReplaced: if the person swapped the
// plugin's server for their own of the same name, Remove keeps it.
func TestRemovingLeavesAServerThePersonReplaced(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	if _, err := Install(p, "v0.23.0", "/opt/tend", ag); err != nil {
		t.Fatal(err)
	}
	for i, e := range ag.snap.Entries {
		if e.Agent == "codex" {
			ag.snap.Entries[i].Def.Command = "/home/me/my-whatsapp"
		}
	}
	if err := Remove("whatsapp", ag); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"claude", "whatsapp"}, {"gemini", "whatsapp"}}
	if !reflect.DeepEqual(ag.removed, want) {
		t.Errorf("removed = %v", ag.removed)
	}
}

// TestTheNewestReleaseIsWhereGitHubPutsIt: a mirror (or a test) named by
// TEND_RELEASE_BASE serves the newest release's manifest where GitHub does
// beside ReleaseBase, so the window's update check and the store read one
// layout. Derived from ReleaseBase itself, it must be the stable channel's
// own URL; if it regresses, the window checks a manifest no mirror serves.
func TestTheNewestReleaseIsWhereGitHubPutsIt(t *testing.T) {
	if got := latestOf(ReleaseBase); got != update.StableManifest {
		t.Errorf("latestOf(ReleaseBase) = %q, want %q", got, update.StableManifest)
	}
	if got := latestOf("http://127.0.0.1:9/mirror/releases/download/"); got != "http://127.0.0.1:9/mirror/releases/latest/download/latest.json" {
		t.Errorf("a mirror's: %q", got)
	}
	t.Setenv("TEND_RELEASE_BASE", "")
	if got := LatestManifest(); got != "" {
		t.Errorf("with no TEND_RELEASE_BASE: %q, want none", got)
	}
	t.Setenv("TEND_RELEASE_BASE", "http://m/r/download")
	if got := LatestManifest(); got != "http://m/r/latest/download/latest.json" {
		t.Errorf("LatestManifest = %q", got)
	}
}

// TestAnUpdateRepointsOnlyTheServersTendStillOwns: installing again (the
// window's update does, with the new release's build) re-points the
// entries tend added at the tend that now runs them, and leaves one the
// person has since pointed at a program of their own — which Remove already
// counted as theirs. If it regresses, an update overwrites the person's
// own server with tend's.
func TestAnUpdateRepointsOnlyTheServersTendStillOwns(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	if _, err := Install(p, "v0.23.0", "/old/tend", ag); err != nil {
		t.Fatal(err)
	}
	for i, e := range ag.snap.Entries {
		if e.Agent == "codex" {
			ag.snap.Entries[i].Def.Command = "/home/me/my-whatsapp"
		}
	}
	ag.added, ag.removed = nil, nil
	res, err := Install(p, "v0.23.0", "/new/tend", ag)
	if err != nil {
		t.Fatal(err)
	}
	if want := [][2]string{{"claude", "whatsapp"}, {"gemini", "whatsapp"}}; !reflect.DeepEqual(ag.removed, want) {
		t.Errorf("removed = %v, want only tend's own", ag.removed)
	}
	for _, a := range ag.added {
		if a.Agent == "codex" {
			t.Errorf("the person's codex server was overwritten: %+v", a)
		}
		if a.Def.Command != "/new/tend" {
			t.Errorf("re-pointed at %q, want /new/tend", a.Def.Command)
		}
	}
	if len(ag.added) != 2 {
		t.Errorf("added = %+v", ag.added)
	}
	for _, e := range ag.snap.Entries {
		if e.Agent == "codex" && e.Def.Command != "/home/me/my-whatsapp" {
			t.Errorf("codex runs %q", e.Def.Command)
		}
	}
	var agents []string
	for _, e := range res.Installed.MCP {
		agents = append(agents, e.Agent+"="+e.Command)
	}
	if want := []string{"claude=/new/tend", "gemini=/new/tend"}; !reflect.DeepEqual(agents, want) {
		t.Errorf("recorded %q, want %q", agents, want)
	}
}

// TestAnAgentWhoseConfigCannotBeReadIsSaid: an agent whose configuration
// file does not parse is not written, but the install must say so with the
// reason, as it says an agent it failed to write. If it regresses, the
// person sees "installed" and that agent simply has no WhatsApp.
func TestAnAgentWhoseConfigCannotBeReadIsSaid(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	ag := newAgents()
	ag.snap.Agents[1].Error = "codex's config.toml: line 3: expected '='"
	res, err := Install(p, "v0.23.0", "/opt/tend", ag)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Failed["codex"]; got != "codex's config.toml: line 3: expected '='" {
		t.Errorf("Failed[codex] = %q; want the reason it could not be read", got)
	}
	for _, a := range ag.added {
		if a.Agent == "codex" {
			t.Errorf("codex was written: %+v", a)
		}
	}
	if len(res.Installed.MCP) != 2 || len(res.Failed) != 1 {
		t.Errorf("result = %+v", res)
	}
}

// TestTheStoreWaitsForAnUpdate: while the window's updater runs (it holds
// "update" from the download to the restart), an install or removal from
// the store — the Plugins screen or the CLI — is turned away, saying why;
// the updater's own installs are not. If it regresses, a store install
// between the update's steps puts the old release's build over the new one,
// or fails the update's plugin step.
func TestTheStoreWaitsForAnUpdate(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	unlock, err := Lock("update")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	_, err = Install(p, "v0.23.0", "/opt/tend", newAgents())
	if !errors.Is(err, ErrBusy) || err.Error() != "an update is already running" {
		t.Errorf("install during an update: %v", err)
	}
	if err := Remove("whatsapp", newAgents()); !errors.Is(err, ErrBusy) || err.Error() != "an update is already running" {
		t.Errorf("remove during an update: %v", err)
	}
	if _, err := os.Stat(Path("whatsapp", "tend-whatsapp")); !os.IsNotExist(err) {
		t.Errorf("installed during an update: %v", err)
	}
	if _, err := InstallForUpdate(p, "v0.23.0", "/opt/tend", newAgents()); err != nil {
		t.Errorf("the updater's own install: %v", err)
	}
	unlock()
	if err := Remove("whatsapp", newAgents()); err != nil {
		t.Errorf("remove after the update: %v", err)
	}
}

// TestAChecksumThatIsNotOneInstallsNothing: a manifest's checksum must be
// a SHA-256 as manifests write it, not merely present. If it regresses, a
// manifest with a truncated or upper-case checksum reaches the download,
// where the comparison is the only guard left.
func TestAChecksumThatIsNotOneInstallsNothing(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	for _, bad := range []string{"abc", strings.ToUpper(p.Assets[update.Platform()].SHA256), strings.Repeat("g", 64)} {
		a := p.Assets[update.Platform()]
		q := p
		q.Assets = map[string]update.Asset{update.Platform(): {URL: a.URL, SHA256: bad}}
		if _, err := Install(q, "v0.23.0", "/opt/tend", newAgents()); !errors.Is(err, ErrNoChecksum) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := os.Stat(Path("whatsapp", "tend-whatsapp")); !os.IsNotExist(err) {
		t.Errorf("something was installed: %v", err)
	}
}

// TestARecordThatCannotBeSavedSaysTheAgentsWereRegistered: when the record
// cannot be written after the agents were given the server, the error says
// so, since a later removal will not know to take those entries out. If it
// regresses, the person sees a bare file error and reinstalls into the same
// state.
func TestARecordThatCannotBeSavedSaysTheAgentsWereRegistered(t *testing.T) {
	p, _ := store(t, "v0.23.0", body)
	rec := filepath.Join(filepath.Dir(filepath.Dir(Path("whatsapp", "tend-whatsapp"))), "installed.json.new")
	if err := os.MkdirAll(filepath.Join(rec, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Install(p, "v0.23.0", "/opt/tend", newAgents())
	if err == nil || !strings.Contains(err.Error(), "registered with the agents") || !strings.Contains(err.Error(), "could not be saved") {
		t.Errorf("err = %v", err)
	}
}

// TestTendIsNamedByItsResolvedPath: the agents' entries name tend by its
// path with links resolved, whichever of the CLI, the window or the
// updater names it, so a data directory reached through a link is one
// tend. If it regresses, every update re-points every agent's entry.
func TestTendIsNamedByItsResolvedPath(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.MkdirAll(filepath.Join(real, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "bin", "tend"), body, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(real, "bin", "tend"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "link", "bin", "tend"), filepath.Join(real, "bin", "tend")} {
		if got, err := TendPath(p); err != nil || got != want {
			t.Errorf("TendPath(%q) = %q, %v; want %q", p, got, err, want)
		}
	}
	t.Chdir(filepath.Join(real, "bin"))
	if got, err := TendPath("tend"); err != nil || got != want {
		t.Errorf("TendPath(relative) = %q, %v; want %q", got, err, want)
	}
}
