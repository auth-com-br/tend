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
	return nil
}
func (f *fakeAgents) Remove(agent, name string) error {
	f.removed = append(f.removed, [2]string{agent, name})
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
