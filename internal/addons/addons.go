package addons

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/update"
)

// ErrBusy is another install, remove or update holding the store's lock.
var ErrBusy = errors.New("an update or install is already running")

// ReleaseBase is where a release's files are, before its tag: overridden by
// TEND_RELEASE_BASE so tests (and mirrors) can serve a manifest of their own.
//
// A mirror is laid out as GitHub lays out releases, the one layout both
// readers of it use: <root>/download/<tag>/latest.json for a release (the
// store's catalog, Catalog) and <root>/latest/download/latest.json for the
// newest one (the window's update check, LatestManifest), where
// TEND_RELEASE_BASE is <root>/download.
const ReleaseBase = "https://github.com/auth-com-br/tend/releases/download"

// LatestManifest is the newest release's manifest under TEND_RELEASE_BASE,
// and "" when it is not set: then the update channel's own manifest is the
// one to read.
func LatestManifest() string {
	base := os.Getenv("TEND_RELEASE_BASE")
	if base == "" {
		return ""
	}
	return latestOf(base)
}

// latestOf is where GitHub puts the newest release's manifest for a base
// laid out as ReleaseBase is.
func latestOf(base string) string {
	root := strings.TrimSuffix(strings.TrimRight(base, "/"), "/download")
	return root + "/latest/download/latest.json"
}

// ErrNoChecksum is an asset the manifest gave without a SHA-256. Every
// download is verified, so one with nothing to verify against is refused.
var ErrNoChecksum = errors.New("addons: the manifest gives no checksum for this download")

// ErrCorruptRecord is installed.json that cannot be read. Nothing is
// installed over a record that cannot say what is already there.
var ErrCorruptRecord = errors.New("addons: the record of installed plugins is unreadable")

// MCPEntry is one agent's server that installing a plugin added, and so the
// only one removing it may take out. Command is the tend it was pointed at:
// a server of that name that runs something else is the person's own now
// (empty in records written before it was kept, which count as ours).
type MCPEntry struct {
	Agent   string `json:"agent"`
	Name    string `json:"name"`
	Command string `json:"command,omitempty"`
}

// Installed is the record of one plugin on this machine.
type Installed struct {
	ID      string     `json:"id"`
	Version string     `json:"version"`
	SHA256  string     `json:"sha256"`
	MCP     []MCPEntry `json:"mcp,omitempty"`
}

// Agents is the part of the MCP manager the store needs; *mcp.Manager
// satisfies it and tests use a fake, so they never write an agent's real
// configuration.
type Agents interface {
	List() mcp.Snapshot
	Add(agent, name string, d mcp.Def) error
	Remove(agent, name string) error
}

// Result is what Install did. A registration that failed does not undo the
// install: the plugin works from the CLI and the agent can be fixed later.
type Result struct {
	Installed Installed
	// Failed maps an agent id to why registering with it failed.
	Failed map[string]string
}

// Lock takes the named lock, <data>/.<name>.lock, without waiting: the
// updater holds "update" for its whole run and Install and Remove hold
// "plugins", so no one takes the same lock twice.
func Lock(name string) (unlock func(), err error) {
	dir, err := DataDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return flock(filepath.Join(dir, "."+name+".lock"))
}

func pluginsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "plugins"), nil
}

// Path is where a plugin's binary is (or would be) installed, or "" when
// there is no data directory to say.
func Path(id, binary string) string {
	dir, err := pluginsDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, id, binary)
}

// Catalog is the store's plugins: the running version's release manifest.
// Only a release has one; a build from a checkout is not tied to a release
// whose binaries would match it.
func Catalog(version string) ([]update.Plugin, error) {
	v, ok := update.ParseVersion(version)
	if !ok || strings.TrimPrefix(strings.TrimSpace(version), "v") != v.String() {
		return nil, errors.New("a build from a checkout has no store")
	}
	base := os.Getenv("TEND_RELEASE_BASE")
	if base == "" {
		base = ReleaseBase
	}
	m, err := update.Fetch(strings.TrimRight(base, "/") + "/v" + v.String() + "/latest.json")
	if err != nil {
		return nil, err
	}
	// What a plugin may claim (its name, warning, how it is registered) is
	// fixed in tend; the manifest only says where the binaries are.
	var out []update.Plugin
	for _, p := range m.Plugins {
		known, ok := update.KnownPlugins[p.ID]
		if !ok {
			continue
		}
		known.Assets = p.Assets
		out = append(out, known)
	}
	return out, nil
}

func recordPath() (string, error) {
	dir, err := pluginsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "installed.json"), nil
}

// List is the plugins installed here.
func List() ([]Installed, error) {
	path, err := recordPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Installed
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCorruptRecord, path, err)
	}
	return out, nil
}

func save(list []Installed) error {
	path, err := recordPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// plain is a name safe to use as one path element.
func plain(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s && !strings.ContainsAny(s, `/\`)
}

// Install downloads a plugin for this platform, verifies it against the
// manifest's checksum, puts it in place and registers it as an MCP server
// with every agent that is installed and does not already have a server of
// that name. tend is the absolute path of the tend the agents are to run.
func Install(p update.Plugin, version, tend string, agents Agents) (Result, error) {
	var res Result
	// What a plugin is (its binary, its name, how agents start it) is fixed
	// in tend; the caller's Plugin, which may have been decoded from a
	// manifest, contributes only where the binaries are.
	known, ok := update.KnownPlugins[p.ID]
	if !ok {
		return res, fmt.Errorf("addons: %q is not a plugin this tend knows", p.ID)
	}
	known.Assets = p.Assets
	p = known
	if !plain(p.ID) || !plain(p.Binary) {
		return res, fmt.Errorf("addons: %q/%q is not a plugin name", p.ID, p.Binary)
	}
	if !filepath.IsAbs(tend) {
		return res, fmt.Errorf("addons: %q is not an absolute path to tend", tend)
	}
	asset, ok := p.Assets[update.Platform()]
	if !ok || asset.URL == "" {
		return res, fmt.Errorf("%w: %s has no build for %s", update.ErrNoAsset, p.Name, update.Platform())
	}
	if asset.SHA256 == "" {
		return res, fmt.Errorf("%w: %s", ErrNoChecksum, p.Name)
	}
	unlock, err := Lock("plugins")
	if err != nil {
		return res, err
	}
	defer unlock()

	// Read before anything is placed, so a record that cannot be read stops
	// the install while there is still nothing to undo.
	list, err := List()
	if err != nil {
		return res, err
	}
	target := Path(p.ID, p.Binary)
	if target == "" {
		return res, ErrNoDataDir
	}
	dir := filepath.Dir(target)
	_, statErr := os.Stat(dir)
	fresh := os.IsNotExist(statErr)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return res, err
	}
	// A failed first install leaves no directory behind, so "installed" is
	// never half true.
	undo := func() {
		if fresh {
			_ = os.RemoveAll(dir)
		}
	}
	// Downloaded beside its destination: the rename that puts it in place
	// only works within one filesystem, and nothing is made executable
	// before its checksum has matched.
	tmp, err := update.Download(update.Release{Version: version, URL: asset.URL, SHA256: asset.SHA256, Platform: update.Platform()}, filepath.Join(dir, "."+p.Binary+".new"))
	if err != nil {
		undo()
		return res, err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		undo()
		return res, err
	}

	var prev Installed
	rest := list[:0:0]
	for _, in := range list {
		if in.ID == p.ID {
			prev = in
			continue
		}
		rest = append(rest, in)
	}
	res.Installed = Installed{ID: p.ID, Version: version, SHA256: asset.SHA256, MCP: register(p, tend, agents, prev, &res)}
	if err := save(append(rest, res.Installed)); err != nil {
		return res, err
	}
	return res, nil
}

// register adds the plugin's server to each agent that can take it and
// returns the entries this plugin owns afterwards: those it added now, and
// those a previous install added that are still there (re-pointed when the
// tend they run has moved). An agent's own server of the same name is left
// alone and is not ours to remove later.
func register(p update.Plugin, tend string, agents Agents, prev Installed, res *Result) []MCPEntry {
	if agents == nil || p.MCP.Name == "" {
		return nil
	}
	def := mcp.Def{Transport: mcp.Stdio, Command: tend, Args: p.MCP.Args}
	snap := agents.List()
	ours := map[string]bool{}
	for _, e := range prev.MCP {
		ours[e.Agent+"\x00"+mcp.Key(e.Name)] = true
	}
	var out []MCPEntry
	for _, a := range snap.Agents {
		if a.Error != "" || !a.Present {
			continue
		}
		var existing *mcp.Entry
		for i, e := range snap.Entries {
			if e.Agent == a.ID && mcp.Key(e.Name) == mcp.Key(p.MCP.Name) {
				existing = &snap.Entries[i]
				break
			}
		}
		entry := MCPEntry{Agent: a.ID, Name: p.MCP.Name, Command: tend}
		if existing != nil {
			if !ours[a.ID+"\x00"+mcp.Key(existing.Name)] {
				continue
			}
			if existing.Def.Command == tend && strings.Join(existing.Def.Args, "\x00") == strings.Join(def.Args, "\x00") {
				out = append(out, MCPEntry{Agent: a.ID, Name: existing.Name, Command: tend})
				continue
			}
			if err := agents.Remove(a.ID, existing.Name); err != nil {
				addFailure(res, a.ID, err)
				out = append(out, MCPEntry{Agent: a.ID, Name: existing.Name, Command: existing.Def.Command})
				continue
			}
		}
		if err := agents.Add(a.ID, p.MCP.Name, def); err != nil {
			addFailure(res, a.ID, err)
			continue
		}
		out = append(out, entry)
	}
	return out
}

func addFailure(res *Result, agent string, err error) {
	if res.Failed == nil {
		res.Failed = map[string]string{}
	}
	res.Failed[agent] = err.Error()
}

// Remove deletes a plugin and takes out of the agents only the servers its
// install added. An agent that fails to let go does not keep the plugin
// installed; the error says which.
func Remove(id string, agents Agents) error {
	if !plain(id) {
		return fmt.Errorf("addons: %q is not a plugin name", id)
	}
	unlock, err := Lock("plugins")
	if err != nil {
		return err
	}
	defer unlock()
	list, err := List()
	var errs []error
	if err != nil {
		if !errors.Is(err, ErrCorruptRecord) {
			return err
		}
		// With no record there is no telling which servers were ours, so
		// the agents' configuration is left alone; the directory goes, and
		// the unreadable file is set aside so the store works again.
		if path, perr := recordPath(); perr == nil {
			_ = os.Rename(path, path+".corrupt")
		}
		errs = append(errs, err, errors.New("addons: the plugin's files were removed; its servers in the agents' configuration were left, as nothing says which are tend's"))
		list = nil
	}
	var mine Installed
	found := false
	rest := list[:0:0]
	for _, in := range list {
		if in.ID == id {
			mine, found = in, true
			continue
		}
		rest = append(rest, in)
	}
	if agents != nil && len(mine.MCP) > 0 {
		snap := agents.List()
		for _, e := range mine.MCP {
			// Only a server still running the tend we pointed it at: one
			// the person has since replaced with their own is theirs.
			cur, ok := lookup(snap, e)
			if !ok || (e.Command != "" && cur.Def.Command != e.Command) {
				continue
			}
			if err := agents.Remove(e.Agent, cur.Name); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", e.Agent, err))
			}
		}
	}
	dir, err := pluginsDir()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, id)); err != nil {
		errs = append(errs, err)
	}
	if found {
		if err := save(rest); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// lookup finds a recorded entry in what the agents list now.
func lookup(snap mcp.Snapshot, e MCPEntry) (mcp.Entry, bool) {
	for _, cur := range snap.Entries {
		if cur.Agent == e.Agent && mcp.Key(cur.Name) == mcp.Key(e.Name) {
			return cur, true
		}
	}
	return mcp.Entry{}, false
}
