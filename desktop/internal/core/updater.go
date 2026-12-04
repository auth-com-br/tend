package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/transport"
	"github.com/auth-com-br/tend/internal/update"
)

// The window updates itself, the tend it runs and the store's plugins, in
// one click (design §3).
//
// It looks at start and every six hours, on the channel `tend channel`
// set, and offers a newer release in the status line, the palette and the
// about screen. The update then goes in the design's order, each step named
// in the state so a failure says which one it was:
//
//  1. download — the window's new build (the AppImage, or the .deb) and,
//     for an AppImage, the release's tend, each verified against the
//     manifest's SHA-256 before anything is replaced (update.Download);
//  2. install — the AppImage renamed over $APPIMAGE and the tend over
//     <data>/bin/tend, or the .deb given to apt as root (pkexec);
//  3. plugins — the store's plugins brought to the new release's builds,
//     before the restart, so the new server finds them. A plugin that
//     fails here (a checksum, the network, the store busy) does not stop
//     the update: tend and the window are already replaced by then, and
//     stopping would leave the old server and window running beside them.
//     The failure is kept (updateNote) and said once the window is back;
//     the Plugins screen offers the plugin's update as before;
//  4. handoff — the session's server replaced by the new tend, keeping
//     the programs in its panes;
//  5. restart — the window executes its new self with the same arguments.
//
// The whole run holds the store's "update" lock: two windows pressing
// Update at once would rename over each other and hand the server over
// twice. The plugins' installs take the store's own "plugins" lock inside
// it, a different one, so nothing is taken twice; the store's own installs
// and removals are turned away while "update" is held (addons.Install), so
// none slips in between the steps.

// UpdateState is a newer release on offer: its version and notes, how this
// window was installed ("appimage", "deb", or "none" for a build from a
// checkout, which is offered no button), and while it runs, the step it is
// on; when it failed, the step and what went wrong.
type UpdateState struct {
	Version string `json:"version"`
	Notes   string `json:"notes,omitempty"`
	Kind    string `json:"kind"`
	Step    string `json:"step,omitempty"`
	Error   string `json:"error,omitempty"`
	Busy    bool   `json:"busy,omitempty"`
}

// updateEvery is how often the window looks for a newer release after the
// look at start.
const updateEvery = 6 * time.Hour

var (
	errFromSource      = errors.New("built from source: update it with git pull and make")
	errUpdateRunning   = errors.New("an update is already running")
	errUpdateCancelled = errors.New("Update cancelled")
	errNoUpdate        = errors.New("there is no newer release to update to")
)

// manifestURL is the manifest of the channel tend is set to follow, as
// `tend update` reads it: the stable channel's, published with each
// release, unless the settings name another or the preview channel's.
// TEND_RELEASE_BASE, which the store reads for a release's own manifest,
// stands for the stable channel too when it is set: the newest release's
// manifest is where GitHub puts it beside that base (addons.ReleaseBase
// says the layout). A variable so a test can serve one of its own.
var manifestURL = func() string {
	cfg, _ := config.LoadLenient()
	url := cfg.ManifestURL()
	if mirror := addons.LatestManifest(); mirror != "" && url == update.StableManifest {
		url = mirror
	}
	return url
}

// installKind is how the running window was installed, and its path,
// taken before anything replaces it: on Linux, the path of a file that apt
// has replaced reads " (deleted)". A variable so a test can be any of the
// three.
var installKind = func() (InstallKind, string) {
	self, err := os.Executable()
	if err != nil {
		return KindNone, ""
	}
	return DetectInstall(self), self
}

// pluginAgents is the MCP manager the store registers plugins with, the
// same as `tend plugin store`'s; a variable so tests never write an agent's
// real configuration.
var pluginAgents = func() (addons.Agents, error) {
	dir, err := transport.StateDir()
	if err != nil {
		return nil, err
	}
	return mcp.NewManager(dir), nil
}

// sessionHandOff replaces the session's server with the tend at path and
// waits for the window to be on the new one; a variable so a test can
// record the handoff without a server behind the session.
var sessionHandOff = func(s *Session, path string) error { return s.handOff(path) }

func kindName(k InstallKind) string {
	switch k {
	case KindAppImage:
		return "appimage"
	case KindDeb:
		return "deb"
	}
	return "none"
}

// WatchUpdates looks for a newer release now and every updateEvery, until
// the session is closed, unless the settings turned the check off
// ([update] version_check, as the server's own check honours it).
func (s *Session) WatchUpdates() {
	s.mu.Lock()
	on := s.cfg.Update.VersionCheck
	s.mu.Unlock()
	if !on {
		return
	}
	go func() {
		s.CheckUpdate()
		tick := time.NewTicker(updateEvery)
		defer tick.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-tick.C:
				s.CheckUpdate()
			}
		}
	}()
}

// noWindowBuild is a newer release that publishes no window for how this
// one was installed.
type noWindowBuild struct{ version string }

func (e noWindowBuild) Error() string {
	return "tend " + e.version + " is out, without a window build for this system"
}

// hasWindowBuild is whether m publishes the window this one would update
// to: the AppImage or the .deb for this platform, with a URL. A window
// built from a checkout is offered the release (to say how to update it)
// whatever the manifest holds.
func hasWindowBuild(m update.Manifest, kind InstallKind) bool {
	var assets map[string]update.Asset
	switch kind {
	case KindAppImage:
		if m.Desktop != nil {
			assets = m.Desktop.AppImage
		}
	case KindDeb:
		if m.Desktop != nil {
			assets = m.Desktop.Deb
		}
	default:
		return true
	}
	a, ok := assets[update.Platform()]
	return ok && a.URL != ""
}

// CheckUpdate reads the channel's manifest and offers its release when it
// is newer than this window. A check that fails (no network, a manifest
// that is not one) says nothing: a laptop offline is not news, and the next
// check will try again. It is the timer's check; CheckUpdateNow is the
// person's.
func (s *Session) CheckUpdate() { _, _ = s.checkUpdate() }

// CheckUpdateNow is a check the person asked for, which says what it found:
// the release out, tend up to date, or the release server not reached.
func (s *Session) CheckUpdateNow() {
	newer, err := s.checkUpdate()
	var noBuild noWindowBuild
	switch {
	case errors.As(err, &noBuild):
		s.status(noBuild.Error())
	case err != nil:
		s.status("could not reach the release server: " + err.Error())
	case newer != "":
		s.status("tend " + newer + " is out")
	default:
		s.status("tend " + Version + " is up to date")
	}
}

// checkUpdate is the check: the newer release's version when there is one,
// and why the manifest could not be read.
//
// A release with no window for how this one was installed (no AppImage,
// or no .deb, for this platform) is not offered: the button would only
// fail at its first step. The check asked for says it is out without one
// (errNoWindowBuild); the timer's says nothing, as for no release.
func (s *Session) checkUpdate() (string, error) {
	url := manifestURL()
	if url == "" {
		return "", errors.New("no manifest is configured for the update channel")
	}
	m, err := update.Fetch(url)
	if err != nil {
		return "", err
	}
	newer := update.Newer(m.Version, Version)
	kind, _ := installKind()
	if newer && !hasWindowBuild(m, kind) {
		v, _ := update.ParseVersion(m.Version)
		s.mu.Lock()
		busy := s.update != nil && s.update.Busy
		was := s.update
		if !busy {
			s.update = nil
		}
		s.mu.Unlock()
		if !busy && was != nil {
			s.stateChanged()
		}
		return "", noWindowBuild{v.String()}
	}
	s.mu.Lock()
	if s.update != nil && s.update.Busy {
		v := s.update.Version
		s.mu.Unlock()
		return v, nil
	}
	was := s.update
	version := ""
	if !newer {
		s.update = nil
	} else {
		v, _ := update.ParseVersion(m.Version)
		version = v.String()
		s.update = &UpdateState{Version: version, Notes: m.Notes, Kind: kindName(kind)}
		s.manifest = m
	}
	changed := (was == nil) != (s.update == nil) || (was != nil && *was != *s.update)
	s.mu.Unlock()
	if changed {
		s.stateChanged()
	}
	return version, nil
}

// updateStateLocked is the offer for the window's state. The caller holds
// the lock.
func (s *Session) updateStateLocked() *UpdateState {
	if s.update == nil {
		return nil
	}
	u := *s.update
	return &u
}

// setUpdate changes the offer under the lock and tells the window.
func (s *Session) setUpdate(change func(u *UpdateState)) {
	s.mu.Lock()
	if s.update != nil {
		change(s.update)
	}
	s.mu.Unlock()
	s.stateChanged()
}

// RunUpdate installs the release on offer and restarts the window on it;
// it returns only when that did not happen, saying why. It waits for the
// downloads and, for a .deb, for the person to give the password, so it
// runs off the main thread, as every dispatched action does; meanwhile the
// state says Busy and the step.
func (s *Session) RunUpdate() error {
	kind, self := installKind()
	if kind == KindNone {
		return errFromSource
	}
	s.mu.Lock()
	u, m := s.update, s.manifest
	busy := u != nil && u.Busy
	s.mu.Unlock()
	if u == nil {
		return errNoUpdate
	}
	if busy {
		return errUpdateRunning
	}
	unlock, err := addons.Lock("update")
	if errors.Is(err, addons.ErrBusy) {
		return errUpdateRunning
	}
	if err != nil {
		return err
	}
	defer unlock()
	s.setUpdate(func(u *UpdateState) { u.Busy, u.Error, u.Step = true, "", "download" })

	if kind == KindDeb {
		err = s.updateDeb(self, m)
	} else {
		err = s.updateAppImage(self, m)
	}
	if err != nil {
		if pkexecRefused(err) {
			err = errUpdateCancelled
		}
		s.setUpdate(func(u *UpdateState) { u.Busy, u.Error = false, err.Error() })
		return updateFailed{err}
	}
	// Only a test's stand-in for exec returns: in the window, the process
	// is the new one by now.
	s.mu.Lock()
	s.update = nil
	s.mu.Unlock()
	s.stateChanged()
	return nil
}

// updateFailed is an update that stopped at one of its steps, which the
// update's own line already says (UpdateState.Error).
type updateFailed struct{ err error }

func (e updateFailed) Error() string { return e.err.Error() }
func (e updateFailed) Unwrap() error { return e.err }

// UpdateFailed is whether err, from RunUpdate, is already shown in the
// update's line, so the window's general status line need not say it
// again. One that stopped the update before it began (no update, one
// already running) is not, and is for the status line.
func UpdateFailed(err error) bool {
	var f updateFailed
	return errors.As(err, &f)
}

// step names the step the update is on.
func (s *Session) step(name string) {
	s.setUpdate(func(u *UpdateState) { u.Step = name })
}

// releaseAsset is this platform's asset in a map of the manifest's,
// refused when it has no checksum: every download is verified.
func releaseAsset(m update.Manifest, assets map[string]update.Asset, what string) (update.Release, error) {
	a, ok := assets[update.Platform()]
	if !ok || a.URL == "" {
		return update.Release{}, fmt.Errorf("%w: no %s for %s in %s", update.ErrNoAsset, what, update.Platform(), m.Version)
	}
	if !addons.ValidSHA256(a.SHA256) {
		return update.Release{}, fmt.Errorf("the release gives no checksum for its %s, so it cannot be verified", what)
	}
	return update.Release{Version: m.Version, URL: a.URL, SHA256: a.SHA256, Platform: update.Platform()}, nil
}

// updateAppImage is the update of an AppImage's window: the new AppImage
// over $APPIMAGE and the release's tend over <data>/bin/tend, both
// downloaded and verified before either is replaced, then the plugins, the
// handoff to the new tend, and the window run again from $APPIMAGE.
//
// From $APPIMAGE, always: a window running from the browser's copy in /opt
// (sandbox.go) is the AppImage too, and the copy is not refreshed here (it
// takes the password, a second one); the new AppImage starts, finds the
// copy another version's and offers "Update the browser's copy" instead of
// becoming it.
func (s *Session) updateAppImage(self string, m update.Manifest) error {
	appImage := os.Getenv("APPIMAGE")
	if appImage == "" {
		return errors.New("the AppImage's runtime did not say where the AppImage is ($APPIMAGE)")
	}
	if m.Desktop == nil {
		return fmt.Errorf("%w: %s publishes no window", update.ErrNoAsset, m.Version)
	}
	win, err := releaseAsset(m, m.Desktop.AppImage, "AppImage")
	if err != nil {
		return err
	}
	tendRel, err := update.ReleaseFor(m)
	if err != nil {
		return err
	}
	if !addons.ValidSHA256(tendRel.SHA256) {
		return errors.New("the release gives no checksum for tend, so it cannot be verified")
	}
	data, err := addons.DataDir()
	if err != nil {
		return err
	}
	dataTend := filepath.Join(data, "bin", "tend")

	newWin, err := update.Download(win, appImage)
	if errors.Is(err, fs.ErrPermission) {
		s.step("install")
		return fmt.Errorf("the AppImage at %s cannot be replaced: its directory is not yours to write (%w)", appImage, err)
	}
	if err != nil {
		return err
	}
	// The downloads are removed whatever happens next; once renamed into
	// place there is nothing at these paths to remove.
	defer os.Remove(newWin)
	// tend only when the one there is older than the release's: one the
	// person updated past it is kept (never a downgrade), as the copy
	// out of the AppImage keeps it (BundledTend).
	newTend := ""
	if have, ok := ToolVersion(dataTend); !ok || have.Less(mustVersion(m.Version)) {
		if err := os.MkdirAll(filepath.Dir(dataTend), 0o755); err != nil {
			return err
		}
		if newTend, err = update.Download(tendRel, dataTend); err != nil {
			return err
		}
		defer os.Remove(newTend)
	}

	s.step("install")
	if newTend != "" {
		// Renamed over: a server running the old file keeps it until the
		// handoff below.
		if err := os.Rename(newTend, dataTend); err != nil {
			return fmt.Errorf("putting the new tend at %s: %w", dataTend, err)
		}
	}
	if err := os.Rename(newWin, appImage); err != nil {
		return fmt.Errorf("putting the new AppImage at %s: %w", appImage, err)
	}

	if err := s.finishUpdate(m, tendPathOf(dataTend)); err != nil {
		return err
	}
	return s.restartAs(appImage)
}

// tendPathOf is the tend at p as the agents' MCP entries name it
// (addons.TendPath, as the CLI and the Plugins screen name it), or p when
// it cannot be resolved: compared unresolved, a data directory reached
// through a link rewrote every agent's entry at each update.
func tendPathOf(p string) string {
	if real, err := addons.TendPath(p); err == nil {
		return real
	}
	return p
}

// mustVersion is v parsed, or the zero version, which every release is
// newer than: CheckUpdate offered it only as a release.
func mustVersion(v string) update.Version {
	out, _ := update.ParseVersion(v)
	return out
}

// updateDeb is the update of a window apt installed: the .deb downloaded
// and verified, then given to apt as root once the person gives the
// password, the plugins, the handoff to the tend the package put beside the
// window, and the window run again from where apt put it.
//
// There is no tend-whatsapp package to replace here: this updater ships in
// the package that Conflicts with and Replaces it, so apt took it out when
// this window was installed (the upgrade from v0.22.0 is by hand, and
// CHANGELOG says to install WhatsApp from the store after it).
func (s *Session) updateDeb(self string, m update.Manifest) error {
	if m.Desktop == nil {
		return fmt.Errorf("%w: %s publishes no window", update.ErrNoAsset, m.Version)
	}
	pkg, err := releaseAsset(m, m.Desktop.Deb, ".deb")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "tend-desktop-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	downloaded, err := update.Download(pkg, filepath.Join(dir, "tend-desktop.deb"))
	if err != nil {
		return err
	}
	tend := filepath.Join(filepath.Dir(self), "tend")

	s.step("install")
	f, err := os.Open(downloaded)
	if err != nil {
		return err
	}
	err = runCommandInput(f, "pkexec", "/bin/sh", "-c", debScript(), "sh", pkg.SHA256)
	f.Close()
	if err != nil {
		return err
	}

	if err := s.finishUpdate(m, tendPathOf(tend)); err != nil {
		return err
	}
	return s.restartAs(self)
}

// debScript is what pkexec runs as root, with the package's SHA-256 ($1)
// as its argument and the package on stdin.
//
// The package comes on stdin, not as a path, so root reads nothing of the
// user's by name: a file in their directory could be swapped by another of
// their processes between the window's check and apt's reading it, and
// apt would install as root whatever was there. Root writes what came into
// a directory of its own, made by mktemp (0700, nobody else's to enter),
// checks it against the checksum itself, and only then gives that copy to
// apt; the directory is removed however the script ends. The script is a
// constant and the checksum an argument, checked to be one before it is
// used, so nothing passed in can become a command. Every failure exits 1,
// so pkexec's 126 and 127 (the password refused) mean only that.
//
// apt-get waits up to two minutes for dpkg's lock (DPkg::Lock::Timeout)
// rather than failing at once: Ubuntu's unattended upgrades hold it for
// minutes at a time, often just after the machine starts, which is when
// the window has just offered the update.
func debScript() string {
	return `set -u
umask 077
S=$1
case "$S" in *[!0-9a-f]*|"") echo "not a checksum: $S" >&2; exit 1;; esac
[ "${#S}" -eq 64 ] || { echo "not a checksum: $S" >&2; exit 1; }
D=$(mktemp -d /tmp/tend-desktop-update.XXXXXXXXXX) || exit 1
trap 'rm -rf -- "$D"' EXIT
trap 'exit 1' HUP INT TERM
P=$D/tend-desktop.deb
cat > "$P" || exit 1
printf '%s  %s\n' "$S" "$P" | sha256sum -c --status - || { echo "the package does not match its checksum; nothing was installed" >&2; exit 1; }
apt-get -o DPkg::Lock::Timeout=120 install -y "$P" || exit 1
`
}

// finishUpdate brings the store's plugins to the release's builds, then
// hands the session's server over to the tend at path. A session on
// another machine keeps its own server, on its own version.
//
// A plugin that fails does not stop it (see the steps above): what failed
// is kept for the window to say once it has restarted (saveUpdateNote),
// and the update goes on to the handoff and the restart.
func (s *Session) finishUpdate(m update.Manifest, tend string) error {
	s.step("plugins")
	if err := installPlugins(m, tend); err != nil {
		saveUpdateNote("tend is updated, but its plugins were not: " + err.Error() + "; the Plugins screen offers their update")
	}
	if s.place.Host != "" {
		return nil
	}
	s.step("handoff")
	if err := sessionHandOff(s, tend); err != nil {
		return fmt.Errorf("the new version is installed, but the server was not handed over to it: %w", err)
	}
	return nil
}

// installPlugins installs the release's build of each installed plugin
// whose build differs from the release's. A registration with an agent
// that fails does not fail it: the plugin is in place, and the store
// screen says which agent to fix. One plugin that fails does not stop the
// others; the error names each that failed.
func installPlugins(m update.Manifest, tend string) error {
	list, err := addons.List()
	if err != nil {
		return err
	}
	have := map[string]addons.Installed{}
	for _, in := range list {
		have[in.ID] = in
	}
	var agents addons.Agents
	var errs []error
	for _, p := range m.Plugins {
		in, installed := have[p.ID]
		if !installed {
			continue
		}
		if a, ok := p.Assets[update.Platform()]; ok && a.SHA256 == in.SHA256 {
			continue
		}
		if agents == nil {
			if agents, err = pluginAgents(); err != nil {
				return err
			}
		}
		if _, err := addons.InstallForUpdate(p, m.Version, tend, agents); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.ID, err))
		}
	}
	return errors.Join(errs...)
}

// updateNoteFile is where an update keeps what it has to say after the
// restart: the window that would have said it is replaced by then.
func updateNoteFile() (string, error) {
	dir, err := addons.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".update-note"), nil
}

// saveUpdateNote keeps msg for the window after the restart (TakeUpdateNote).
// Failing to keep it costs only the note: the Plugins screen still offers
// what was not updated.
func saveUpdateNote(msg string) {
	if path, err := updateNoteFile(); err == nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, []byte(msg), 0o600)
	}
}

// TakeUpdateNote is what the last update had to say after its restart,
// once, and "" when it had nothing: the main window says it at start.
func TakeUpdateNote() string {
	path, err := updateNoteFile()
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	_ = os.Remove(path)
	return string(b)
}

// restartAs executes the window at path with this window's arguments,
// less a page it was asked to open (withoutURL): that was opened once, and
// a restart is not asked to open it again.
func (s *Session) restartAs(path string) error {
	s.step("restart")
	if err := execSelf(path, copyArgs(path, withoutURL(os.Args))); err != nil {
		return fmt.Errorf("the new version is installed; close the window and open it again (%w)", err)
	}
	return nil
}
