// Package browserext is the browser tend opens: a Chromium-family browser
// in a profile of tend's own, with tend's extension loaded in it and the
// native messaging host the extension talks to tend through registered in
// that profile — so the browser comes up with the extension installed and
// working, and the user's own browser and profile are not touched.
//
// The extension is in extension/, built into the binary, and written out
// each time the browser is prepared, so it is always the one of the tend
// that opened it. Its manifest carries a fixed public key, which fixes its
// ID (ExtensionID) wherever it is written: the host's registration names the
// extension allowed to start it by that ID. The host is `tend browser
// bridge` (docs/BROWSER.md).
package browserext

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed extension
var files embed.FS

// ExtensionID is the extension's, fixed by the key in its manifest.
const ExtensionID = "kafdikfjfbpngnlobakdlnepmciniffa"

// HostName is the native messaging host the extension connects to.
const HostName = "dev.tend.browser"

// Profile is the browser's place on disk, under Root: the extension, the
// script that starts the host, and the browser's own data directory.
type Profile struct {
	Root      string
	Extension string
	Host      string
	UserData  string
}

// DefaultRoot is where the browser's profile lives: tend's data directory.
func DefaultRoot() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, "tend", "browser"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "tend", "browser"), nil
}

// Prepare writes the extension, the host's start script — which runs tend,
// the binary at tendBin, as the bridge — and the host's registration in the
// profile's data directory, where a browser started with that directory
// looks for it. It is safe to run each time the browser is opened.
func Prepare(root, tendBin string) (Profile, error) {
	p := Profile{
		Root:      root,
		Extension: filepath.Join(root, "extension"),
		Host:      filepath.Join(root, "tend-browser-host"),
		UserData:  filepath.Join(root, "profile"),
	}
	if err := writeExtension(p.Extension); err != nil {
		return p, err
	}
	// A script, since a host's registration names a program and no
	// arguments: this one is `tend browser bridge`.
	script := "#!/bin/sh\nexec " + shellQuote(tendBin) + " browser bridge \"$@\"\n"
	if err := os.WriteFile(p.Host, []byte(script), 0o755); err != nil {
		return p, err
	}
	manifest, err := json.MarshalIndent(map[string]any{
		"name":            HostName,
		"description":     "tend: the session this browser was opened for",
		"path":            p.Host,
		"type":            "stdio",
		"allowed_origins": []string{"chrome-extension://" + ExtensionID + "/"},
	}, "", "  ")
	if err != nil {
		return p, err
	}
	hosts := filepath.Join(p.UserData, "NativeMessagingHosts")
	if err := os.MkdirAll(hosts, 0o755); err != nil {
		return p, err
	}
	return p, os.WriteFile(filepath.Join(hosts, HostName+".json"), append(manifest, '\n'), 0o644)
}

// writeExtension replaces the extension on disk with the one built in.
func writeExtension(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return fs.WalkDir(files, "extension", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dir, strings.TrimPrefix(path, "extension"))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		raw, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, raw, 0o644)
	})
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// candidates are the browsers tried, in order, when none is set. Google's
// Chrome stopped honouring --load-extension in 2025, and Brave with it, so
// they were left out at first — and on the owner's second machine, with
// only Chrome, the page opened in the desktop's browser without the
// extension. The extension is now also loaded the way Google left for this,
// DevTools' Extensions.loadUnpacked over --remote-debugging-pipe (see Args
// and `tend browser keep`), which Chrome 154, Edge and Chromium took on
// 2026-09-24, the bridge attaching from each. Brave 153 loaded it too, but
// never started the bridge — its native messaging hosts are looked for
// elsewhere — so it is not tried, and naming it gets the extension without
// its way to tend. They all load the extension the same way, through the
// keeper's DevTools pipe; Vivaldi and Chrome for Testing are in on their
// makers' word, untried.
var candidates = []string{
	"chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable",
	"vivaldi", "google-chrome-for-testing",
	"google-chrome", "google-chrome-stable",
}

// ErrNoBrowser is a machine with none of the browsers that can load the
// extension.
var ErrNoBrowser = errors.New("no browser that can load tend's extension (chromium, google-chrome, microsoft-edge)")

// ErrSnapBrowser is a browser installed as a snap, which is Ubuntu's only
// Chromium. The snap's confinement runs the extension's native host inside
// it, with XDG_RUNTIME_DIR moved to /run/user/<uid>/snap.chromium, and its
// AppArmor profile refuses the connection to tend's socket even when the
// host is pointed at the right one ("connect: permission denied", seen with
// Chromium 157 from the snap, November 2026). The extension loads and never
// reaches tend: status says no browser is attached, and open fails.
var ErrSnapBrowser = errors.New("the browser is installed as a snap, whose confinement keeps tend's extension from reaching tend; install Chromium, Chrome or Edge from a .deb or another package instead")

// IsSnapPackaged reports whether the program at path runs from a snap: a
// path under /snap/, or Ubuntu's /usr/bin/chromium-browser, a small script
// that runs /snap/bin/chromium.
func IsSnapPackaged(path string) bool {
	if strings.HasPrefix(path, "/snap/") {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && strings.HasPrefix(resolved, "/snap/") {
		return true
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > 64<<10 {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(raw, []byte("#!")) {
		return false
	}
	return bytes.Contains(raw, []byte("/snap/bin/"))
}

// snapPackaged is IsSnapPackaged, replaced in tests.
var snapPackaged = IsSnapPackaged

// Find is the browser to run: the program given, else the first candidate on
// the PATH.
func Find(program string, lookPath func(string) (string, error)) (string, error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if program != "" {
		path, err := lookPath(program)
		if err != nil {
			return "", fmt.Errorf("browser %q: %w", program, err)
		}
		if snapPackaged(path) {
			return "", fmt.Errorf("browser %q: %w", program, ErrSnapBrowser)
		}
		return path, nil
	}
	// A snap is passed over for the next candidate: a machine with a snap
	// Chromium and a Chrome from Google's .deb gets the Chrome. Only when
	// a snap is all there is, is the reason given rather than "none".
	sawSnap := false
	for _, c := range candidates {
		path, err := lookPath(c)
		if err != nil {
			continue
		}
		if snapPackaged(path) {
			sawSnap = true
			continue
		}
		return path, nil
	}
	if sawSnap {
		return "", ErrSnapBrowser
	}
	return "", ErrNoBrowser
}

// Args are the browser's arguments: the profile's data directory, the
// DevTools pipe the keeper loads the extension through, no first-run
// questions, and the page, if any. The extension is not also given on
// --load-extension: Chrome ignores that switch, and Chromium and Edge
// honour it, so they loaded the extension twice — the keeper's
// loadUnpacked then replaced the first, and the first bridge went with
// it. A command sent in that gap (the test's open, or prefix+B once
// status already showed a browser) never became a tab. The pipe is the
// keeper's alone; no port is opened, and the unsafe-extension-debugging
// switch reaches only it.
func Args(p Profile, url string) []string {
	args := []string{
		"--user-data-dir=" + p.UserData,
		"--remote-debugging-pipe",
		"--enable-unsafe-extension-debugging",
		"--no-first-run",
		"--no-default-browser-check",
	}
	if url != "" {
		args = append(args, url)
	}
	return args
}

// ContentScript is the extension's picking script (content.js): tend-desktop
// injects it into its own browser tabs, behind a small stand-in for the
// chrome.runtime calls it makes, so picking there is the extension's, not a
// second one that drifts from it.
func ContentScript() ([]byte, error) { return files.ReadFile("extension/content.js") }
