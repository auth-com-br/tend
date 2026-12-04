//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/auth-com-br/tend/internal/update"
)

// TestThePluginsAreListedInstalledAndRemovedFromTheTerminal: `tend plugin
// store` lists the release's plugins, install shows the WhatsApp warning and
// refuses without -yes, -yes puts the binary in place and into the agent's
// file, and remove undoes both; an agent whose file does not parse is named,
// with why, rather than left out in silence. If it regresses, the terminal cannot add or
// take out a plugin, or installs one whose cost the person never saw. The
// child runs with every directory it could write to pointed at temp ones, so
// the owner's own ~/.claude.json is never touched.
func TestThePluginsAreListedInstalledAndRemovedFromTheTerminal(t *testing.T) {
	binary := []byte("#!/bin/sh\nexit 0\n")
	sum := sha256.Sum256(binary)
	var base string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/latest.json"):
			_ = json.NewEncoder(w).Encode(update.Manifest{
				Version: "9.9.9",
				Plugins: []update.Plugin{{ID: "whatsapp", Assets: map[string]update.Asset{
					update.Platform(): {URL: base + "/files/tend-whatsapp", SHA256: hex.EncodeToString(sum[:])},
				}}},
			})
		case strings.HasSuffix(r.URL.Path, "/files/tend-whatsapp"):
			_, _ = w.Write(binary)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	base = srv.URL

	bin := filepath.Join(t.TempDir(), "tend")
	build := exec.Command("go", "build", "-ldflags", "-X main.version=v9.9.9", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building: %v\n%s", err, out)
	}

	home := t.TempDir()
	claude := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claude, []byte(`{"mcpServers": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Codex is installed, but its file does not parse: the install must
	// say so rather than leave it out in silence.
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("[mcp_servers\nnot toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(home, "data")
	run := func(args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		// Anything of the owner's running tend (a pane's socket, state
		// directory, pane id) is dropped, and the state directories are
		// set to temp ones: transport.StateDir prefers them over XDG.
		var env []string
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "TEND_") {
				continue
			}
			env = append(env, kv)
		}
		cmd.Env = append(env,
			"TEND_STATE_DIR="+filepath.Join(home, "tendstate"),
			"TEND_RUNTIME_DIR="+filepath.Join(home, "tendrun"),
			"HOME="+home,
			"XDG_CONFIG_HOME="+filepath.Join(home, "config"),
			"XDG_DATA_HOME="+filepath.Join(home, "xdgdata"),
			"XDG_STATE_HOME="+filepath.Join(home, "state"),
			"XDG_RUNTIME_DIR="+filepath.Join(home, "run"),
			"TEND_DATA_DIR="+data,
			"TEND_RELEASE_BASE="+srv.URL+"/rel",
			"CLAUDE_CONFIG_DIR=", "CODEX_HOME="+filepath.Join(home, ".codex"),
			"CURSOR_CONFIG_DIR="+filepath.Join(home, ".cursor"),
			"GEMINI_CLI_HOME="+home, "DSH_HOME="+filepath.Join(home, ".dsh"),
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	// claudeEntry is what Claude's file says about the whatsapp server, or
	// nil when it has none.
	claudeEntry := func() map[string]any {
		var f struct {
			Servers map[string]map[string]any `json:"mcpServers"`
		}
		_ = json.Unmarshal([]byte(mustRead(claude)), &f)
		return f.Servers["whatsapp"]
	}
	claudeHas := func() bool { return claudeEntry() != nil }
	wantBin, err := filepath.EvalSymlinks(bin)
	if err != nil {
		t.Fatal(err)
	}

	out, err := run("plugin", "store")
	if err != nil || !strings.Contains(out, "whatsapp  WhatsApp  not installed") {
		t.Fatalf("store list = %q, %v", out, err)
	}

	out, err = run("plugin", "store", "install", "whatsapp")
	if err == nil || !strings.Contains(out, "re-run with -yes to accept") || !strings.Contains(out, update.KnownPlugins["whatsapp"].Warning) {
		t.Fatalf("install without -yes = %q, %v; want the warning and a refusal", out, err)
	}
	if claudeHas() {
		t.Fatal("a refused install registered the plugin")
	}

	out, err = run("plugin", "store", "install", "whatsapp", "-yes")
	if err != nil || !strings.Contains(out, "installed WhatsApp") {
		t.Fatalf("install -yes = %q, %v", out, err)
	}
	if !strings.Contains(out, "could not register with codex: ") {
		t.Errorf("install -yes = %q; want codex's unreadable file said", out)
	}
	if e := claudeEntry(); e == nil {
		t.Errorf("claude's file does not list whatsapp after the install:\n%s", mustRead(claude))
	} else if args := fmt.Sprint(e["args"]); e["command"] != wantBin || args != "[whatsapp serve]" {
		t.Errorf("claude's whatsapp entry = %v, want command %s and args [whatsapp serve]", e, wantBin)
	}
	if _, err := os.Stat(filepath.Join(data, "plugins", "whatsapp", "tend-whatsapp")); err != nil {
		t.Errorf("the binary is not in place: %v", err)
	}
	if out, _ := run("plugin", "store"); !strings.Contains(out, "whatsapp  WhatsApp  installed") {
		t.Errorf("store list after install = %q", out)
	}

	out, err = run("plugin", "store", "remove", "whatsapp")
	if err != nil {
		t.Fatalf("remove = %q, %v", out, err)
	}
	if claudeHas() {
		t.Errorf("claude's file still lists whatsapp after the remove:\n%s", mustRead(claude))
	}
	if _, err := os.Stat(filepath.Join(data, "plugins", "whatsapp")); !os.IsNotExist(err) {
		t.Errorf("the plugin's directory is still there: %v", err)
	}
}

func mustRead(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}
