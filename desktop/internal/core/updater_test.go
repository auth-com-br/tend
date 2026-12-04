package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/update"
)

// updateWorld is one updater test's machine: a release served over
// httptest, an AppImage and a data directory in temp directories, and every
// seam that would reach the real machine — pkexec, exec, the handoff, the
// agents' configuration — standing in for it.
type updateWorld struct {
	srv      *httptest.Server
	files    map[string][]byte
	sums     map[string]string
	manifest update.Manifest
	appImage string
	data     string
	dataTend string
	self     string

	mu       sync.Mutex
	executed [][]string
	handoffs []string
}

// sum is the hex SHA-256 of b, as a manifest gives it.
func sum(b []byte) string {
	h := sha256.Sum256(b)
	return fmt.Sprintf("%x", h[:])
}

// fakeAgents is the MCP manager with no agent installed: the store
// registers nothing, and no agent's real configuration is written.
type fakeAgents struct{}

func (fakeAgents) List() mcp.Snapshot                 { return mcp.Snapshot{} }
func (fakeAgents) Add(string, string, mcp.Def) error  { return errors.New("no agent in a test") }
func (fakeAgents) Remove(agent, name string) error    { return errors.New("no agent in a test") }
func (w *updateWorld) url(name string) string         { return w.srv.URL + "/" + name }
func (w *updateWorld) serve(name string, body []byte) { w.files[name] = body; w.sums[name] = sum(body) }
func (w *updateWorld) asset(name string) update.Asset {
	return update.Asset{URL: w.url(name), SHA256: w.sums[name]}
}
func (w *updateWorld) platformAsset(name string) map[string]update.Asset {
	return map[string]update.Asset{update.Platform(): w.asset(name)}
}

// updateSeams sets up the world for kind: the window at v0.22.0, a release
// v0.23.0 with an AppImage, a .deb, tend and WhatsApp, and the seams. The
// pkexec seams fail the test unless a test puts a fake in their place.
func updateSeams(t *testing.T, kind InstallKind) *updateWorld {
	t.Helper()
	dir := t.TempDir()
	w := &updateWorld{files: map[string][]byte{}, sums: map[string]string{}}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "latest.json" || name == "releases/latest/download/latest.json" {
			_ = json.NewEncoder(rw).Encode(w.manifest)
			return
		}
		b, ok := w.files[name]
		if !ok {
			http.NotFound(rw, r)
			return
		}
		_, _ = rw.Write(b)
	}))
	t.Cleanup(w.srv.Close)

	w.data = filepath.Join(dir, "data")
	w.dataTend = filepath.Join(w.data, "bin", "tend")
	t.Setenv("TEND_DATA_DIR", w.data)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("TEND_STATE_DIR", filepath.Join(dir, "state"))
	w.appImage = filepath.Join(dir, "apps", "tend-desktop.AppImage")
	mustWrite(t, w.appImage, "old window", 0o755)
	t.Setenv("APPIMAGE", w.appImage)
	w.self = filepath.Join(dir, "usr", "bin", "tend-desktop")
	if kind == KindAppImage {
		w.self = filepath.Join(dir, ".mount_tend", "usr", "bin", "tend-desktop")
	}

	w.serve("tend-desktop.AppImage", []byte("new window"))
	w.serve("tend-desktop.deb", []byte("!<arch>\nnew package"))
	w.serve("tend", []byte("#!/bin/sh\necho tend v0.23.0\n"))
	w.serve("tend-whatsapp", []byte("new whatsapp"))
	w.manifest = update.Manifest{
		Version: "v0.23.0",
		Notes:   "What is new in 0.23.0.",
		Assets:  map[string]string{update.Platform(): w.url("tend")},
		SHA256:  map[string]string{update.Platform(): w.sums["tend"]},
		Desktop: &update.Desktop{
			AppImage: w.platformAsset("tend-desktop.AppImage"),
			Deb:      w.platformAsset("tend-desktop.deb"),
		},
		Plugins: []update.Plugin{{ID: "whatsapp", Assets: w.platformAsset("tend-whatsapp")}},
	}

	oldURL, oldKind, oldAgents, oldHandoff := manifestURL, installKind, pluginAgents, sessionHandOff
	oldRun, oldInput, oldExec, oldVersion, oldInfo := runCommand, runCommandInput, execSelf, Version, dpkgInfo
	t.Cleanup(func() {
		manifestURL, installKind, pluginAgents, sessionHandOff = oldURL, oldKind, oldAgents, oldHandoff
		runCommand, runCommandInput, execSelf, Version, dpkgInfo = oldRun, oldInput, oldExec, oldVersion, oldInfo
	})
	Version = "v0.22.0"
	dpkgInfo = filepath.Join(dir, "dpkg-info")
	manifestURL = func() string { return w.url("latest.json") }
	installKind = func() (InstallKind, string) { return kind, w.self }
	pluginAgents = func() (addons.Agents, error) { return fakeAgents{}, nil }
	sessionHandOff = func(_ *Session, path string) error {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.handoffs = append(w.handoffs, path)
		return nil
	}
	runCommand = func(name string, args ...string) error {
		t.Errorf("a real command was about to run: %s %q", name, args)
		return errors.New("not in a test")
	}
	runCommandInput = func(_ io.Reader, name string, args ...string) error {
		t.Errorf("a real command was about to run: %s %q", name, args)
		return errors.New("not in a test")
	}
	execSelf = func(path string, args []string) error {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.executed = append(w.executed, append([]string{path}, args...))
		return nil
	}
	return w
}

// bareSession is a session with no server behind it, for the updater's
// tests whose handoff is a recorder: the updater asks nothing else of the
// connection.
func bareSession() *Session {
	return &Session{done: make(chan struct{}), replaced: make(chan struct{}), panes: map[uint64]*paneView{}}
}

// updateOf is the session's update offer, copied under its lock.
func updateOf(s *Session) *UpdateState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.update == nil {
		return nil
	}
	u := *s.update
	return &u
}

// installPlugin records WhatsApp as installed at an older build, as the
// store leaves it.
func installPlugin(t *testing.T, w *updateWorld) {
	t.Helper()
	mustWrite(t, filepath.Join(w.data, "plugins", "whatsapp", "tend-whatsapp"), "old whatsapp", 0o755)
	rec, _ := json.Marshal([]addons.Installed{{ID: "whatsapp", Version: "v0.22.0", SHA256: sum([]byte("old whatsapp"))}})
	mustWrite(t, filepath.Join(w.data, "plugins", "installed.json"), string(rec), 0o644)
}

// TestAnAppImageUpdatesItselfTendAndPlugins: the one click must leave the
// new AppImage where the old was, executable, the new tend in the data
// directory, the store's plugins at the new release's build, the session's
// server handed over to the new tend (the panes' programs kept, through a
// real server here), and the window started again from the new AppImage
// with its arguments. If it regresses, the window says an update is
// installed and the person goes on running the old one, or a server older
// than its window.
func TestAnAppImageUpdatesItselfTendAndPlugins(t *testing.T) {
	s := openTest(t)
	w := updateSeams(t, KindAppImage)
	// The new tend is a real one, so the handoff is real.
	real, err := os.ReadFile(tendBin)
	if err != nil {
		t.Fatal(err)
	}
	w.serve("tend", real)
	w.manifest.Assets[update.Platform()] = w.url("tend")
	w.manifest.SHA256[update.Platform()] = w.sums["tend"]
	sessionHandOff = func(s *Session, path string) error {
		w.mu.Lock()
		w.handoffs = append(w.handoffs, path)
		w.mu.Unlock()
		return s.handOff(path)
	}
	installPlugin(t, w)
	before := s.client

	s.CheckUpdate()
	st := s.State()
	if st.SelfUpdate == nil || st.SelfUpdate.Version != "0.23.0" || st.SelfUpdate.Kind != "appimage" {
		t.Fatalf("after the check: %+v; want 0.23.0 offered for the AppImage", st.SelfUpdate)
	}
	if err := s.RunUpdate(); err != nil {
		t.Fatalf("RunUpdate: %v", err)
	}

	if got := readFile(t, w.appImage); got != "new window" {
		t.Errorf("$APPIMAGE holds %q, want the new window", got)
	}
	if info, err := os.Stat(w.appImage); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("$APPIMAGE: %v, %v; want mode 0755", info, err)
	}
	if got, _ := os.ReadFile(w.dataTend); !bytes.Equal(got, real) {
		t.Errorf("<data>/bin/tend is not the release's tend")
	}
	if got := readFile(t, filepath.Join(w.data, "plugins", "whatsapp", "tend-whatsapp")); got != "new whatsapp" {
		t.Errorf("the plugin holds %q, want the new release's", got)
	}
	list, err := addons.List()
	if err != nil || len(list) != 1 || list[0].SHA256 != w.sums["tend-whatsapp"] {
		t.Errorf("the record after the update: %+v, %v", list, err)
	}
	if !slices.Equal(w.handoffs, []string{w.dataTend}) {
		t.Errorf("handed off to %q, want the new tend %q", w.handoffs, w.dataTend)
	}
	if s.client == before {
		t.Error("the window still holds the old server's connection")
	}
	if _, err := s.client.Snapshot(); err != nil {
		t.Errorf("the new server does not answer: %v", err)
	}
	want := append([]string{w.appImage, w.appImage}, os.Args[1:]...)
	if len(w.executed) != 1 || !slices.Equal(w.executed[0], want) {
		t.Errorf("restarted as %q, want %q", w.executed, want)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(w.appImage), ".tend-update-*")); len(left) > 0 {
		t.Errorf("downloads left beside the AppImage: %q", left)
	}
}

// TestADebUpdateAsksTheSystemForThePassword: a .deb is installed by apt,
// as root, once the person gives the password. Root must not read a file
// of the user's, which another of their processes could swap between the
// check and apt: the package goes on pkexec's stdin, to a constant script,
// with its checksum as an argument for root to check it against.
func TestADebUpdateAsksTheSystemForThePassword(t *testing.T) {
	w := updateSeams(t, KindDeb)
	f := useFakeRunner(t, func(name string, args ...string) error { return nil })
	s := bareSession()
	s.CheckUpdate()
	if u := updateOf(s); u == nil || u.Kind != "deb" {
		t.Fatalf("after the check: %+v; want the .deb offered", u)
	}
	if err := s.RunUpdate(); err != nil {
		t.Fatalf("RunUpdate: %v", err)
	}
	want := []string{"pkexec", "/bin/sh", "-c", debScript(), "sh", w.sums["tend-desktop.deb"]}
	if len(f.calls) != 1 || !slices.Equal(f.calls[0], want) {
		t.Fatalf("ran %q, want %q", f.calls, want)
	}
	if !bytes.Equal(f.stdins[0], w.files["tend-desktop.deb"]) {
		t.Errorf("pkexec's stdin is %q, want the package", f.stdins[0])
	}
	tend := filepath.Join(filepath.Dir(w.self), "tend")
	if !slices.Equal(w.handoffs, []string{tend}) {
		t.Errorf("handed off to %q, want %q", w.handoffs, tend)
	}
	if len(w.executed) != 1 || w.executed[0][0] != w.self {
		t.Errorf("restarted as %q, want the window at %s", w.executed, w.self)
	}
	if got := readFile(t, w.appImage); got != "old window" {
		t.Errorf("a .deb update touched $APPIMAGE: %q", got)
	}
}

// runDebScript runs debScript as this user with /bin/sh, apt-get stood in
// for by a script that keeps the path it was given and what was there.
func runDebScript(t *testing.T, pkg []byte, checksum string) (aptGot, aptPath string, err error) {
	t.Helper()
	bin := t.TempDir()
	rec := filepath.Join(t.TempDir(), "apt")
	mustWrite(t, filepath.Join(bin, "apt-get"),
		"#!/bin/sh\n[ \"$1\" = -o ] && [ \"$2\" = DPkg::Lock::Timeout=120 ] && [ \"$3\" = install ] && [ \"$4\" = -y ] || exit 2\nprintf '%s' \"$5\" > "+rec+".path\ncat \"$5\" > "+rec+".body\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err = runWith(bytes.NewReader(pkg), "/bin/sh", "-c", debScript(), "sh", checksum)
	body, _ := os.ReadFile(rec + ".body")
	path, _ := os.ReadFile(rec + ".path")
	return string(body), string(path), err
}

// TestTheDebScriptChecksThePackageAsRootBeforeInstallingIt runs the script
// pkexec runs: apt must get the bytes that came on stdin, from a directory
// of root's that is gone afterwards, and only when they match the checksum.
// If it regresses, root installs a package nobody checked, or leaves
// packages in /tmp.
func TestTheDebScriptChecksThePackageAsRootBeforeInstallingIt(t *testing.T) {
	pkg := []byte("!<arch>\na package")
	got, path, err := runDebScript(t, pkg, sum(pkg))
	if err != nil {
		t.Fatalf("the script: %v", err)
	}
	if got != string(pkg) {
		t.Errorf("apt read %q, want the package from stdin", got)
	}
	if !strings.HasPrefix(path, "/") {
		t.Errorf("apt was given %q, want an absolute path", path)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("the script's directory %s is still there: %v", filepath.Dir(path), err)
	}

	got, _, err = runDebScript(t, pkg, sum([]byte("something else")))
	if err == nil || exitCode(err) != 1 {
		t.Errorf("a package that does not match: %v; want exit status 1", err)
	}
	if got != "" {
		t.Errorf("apt ran on a package that does not match: %q", got)
	}
	if got, _, err := runDebScript(t, pkg, "not a checksum"); err == nil || got != "" {
		t.Error("the script ran with a checksum that is not one")
	}
}

// TestARefusedPasswordChangesNothing: dismissing the password dialog, or
// giving a wrong one, is the person deciding, not a failure: the window
// says "Update cancelled" and stays as it was, its server untouched.
func TestARefusedPasswordChangesNothing(t *testing.T) {
	for _, code := range []int{126, 127} {
		w := updateSeams(t, KindDeb)
		useFakeRunner(t, func(string, ...string) error { return exitStatus(code) })
		s := bareSession()
		s.CheckUpdate()
		if err := s.RunUpdate(); err == nil {
			t.Fatalf("exit %d: no error", code)
		}
		if u := updateOf(s); u == nil || u.Error != "Update cancelled" || u.Busy {
			t.Errorf("exit %d: %+v; want \"Update cancelled\"", code, u)
		}
		if len(w.handoffs) != 0 || len(w.executed) != 0 {
			t.Errorf("exit %d: handed off %q, restarted %q", code, w.handoffs, w.executed)
		}
	}
}

// TestAFailedDownloadLeavesTheVersionRunning: a download that does not
// match its checksum must leave the AppImage and tend as they were, and
// say that the download is what failed.
func TestAFailedDownloadLeavesTheVersionRunning(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	mustWrite(t, w.dataTend, "#!/bin/sh\necho tend v0.22.0\n", 0o755)
	w.manifest.Desktop.AppImage[update.Platform()] = update.Asset{URL: w.url("tend-desktop.AppImage"), SHA256: sum([]byte("not this"))}
	s := bareSession()
	s.CheckUpdate()
	err := s.RunUpdate()
	if !errors.Is(err, update.ErrChecksum) {
		t.Fatalf("RunUpdate: %v; want the checksum's error", err)
	}
	if u := updateOf(s); u == nil || u.Step != "download" || u.Busy || u.Error == "" {
		t.Errorf("after the failure: %+v; want the download step named", u)
	}
	if got := readFile(t, w.appImage); got != "old window" {
		t.Errorf("$APPIMAGE holds %q", got)
	}
	if got := readFile(t, w.dataTend); !strings.Contains(got, "v0.22.0") {
		t.Errorf("<data>/bin/tend holds %q", got)
	}
	if len(w.handoffs) != 0 || len(w.executed) != 0 {
		t.Errorf("handed off %q, restarted %q", w.handoffs, w.executed)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(w.appImage), ".tend-update-*")); len(left) > 0 {
		t.Errorf("downloads left beside the AppImage: %q", left)
	}
}

// TestAnAppImageThatCannotBeWrittenSaysWhere: an AppImage in a directory
// the person cannot write (one an administrator put in /opt) cannot be
// replaced; the window must say where it is, so they know what to fix, and
// change nothing.
func TestAnAppImageThatCannotBeWrittenSaysWhere(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a read-only directory")
	}
	w := updateSeams(t, KindAppImage)
	mustWrite(t, w.dataTend, "#!/bin/sh\necho tend v0.22.0\n", 0o755)
	dir := filepath.Dir(w.appImage)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	s := bareSession()
	s.CheckUpdate()
	err := s.RunUpdate()
	if err == nil || !strings.Contains(err.Error(), w.appImage) {
		t.Fatalf("RunUpdate: %v; want the AppImage's path named", err)
	}
	if got := readFile(t, w.appImage); got != "old window" {
		t.Errorf("$APPIMAGE holds %q", got)
	}
	if got := readFile(t, w.dataTend); !strings.Contains(got, "v0.22.0") {
		t.Errorf("<data>/bin/tend was replaced: %q", got)
	}
	if len(w.handoffs) != 0 || len(w.executed) != 0 {
		t.Errorf("handed off %q, restarted %q", w.handoffs, w.executed)
	}
}

// TestNoNetworkIsNotAnAlarm: a check that cannot reach the release (a
// laptop offline) is not worth a line in red; the window offers nothing
// and says nothing. Nor does it offer the release it already runs.
func TestNoNetworkIsNotAnAlarm(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	s := bareSession()
	var said []string
	s.Status = func(m string) { said = append(said, m) }
	w.srv.Close()
	s.CheckUpdate()
	if u := updateOf(s); u != nil {
		t.Errorf("offline: %+v; want nothing offered", u)
	}

	w = updateSeams(t, KindAppImage)
	Version = "v0.23.0"
	s.CheckUpdate()
	if u := updateOf(s); u != nil {
		t.Errorf("on the release published: %+v; want nothing offered", u)
	}
	if len(said) > 0 {
		t.Errorf("said %q", said)
	}
}

// TestABuildFromACheckoutOffersNoButton: a window built from a checkout
// was installed by nothing the updater knows; it says how to update it and
// replaces nothing.
func TestABuildFromACheckoutOffersNoButton(t *testing.T) {
	w := updateSeams(t, KindNone)
	s := bareSession()
	s.CheckUpdate()
	if u := updateOf(s); u == nil || u.Kind != "none" {
		t.Fatalf("after the check: %+v; want kind none", u)
	}
	err := s.RunUpdate()
	if err == nil || err.Error() != "built from source: update it with git pull and make" {
		t.Errorf("RunUpdate: %v", err)
	}
	if len(w.handoffs) != 0 || len(w.executed) != 0 {
		t.Errorf("handed off %q, restarted %q", w.handoffs, w.executed)
	}
}

// TestASecondUpdateWaitsForTheFirst: two windows pressing Update at once
// would both rename over the AppImage and hand the server over twice; the
// second is told one is running.
func TestASecondUpdateWaitsForTheFirst(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	unlock, err := addons.Lock("update")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	s := bareSession()
	s.CheckUpdate()
	if err := s.RunUpdate(); err == nil || err.Error() != "an update is already running" {
		t.Errorf("RunUpdate: %v", err)
	}
	if got := readFile(t, w.appImage); got != "old window" {
		t.Errorf("$APPIMAGE holds %q", got)
	}
}

// TestAnUpdateFromTheBrowsersCopyRestartsTheNewAppImage: where Ubuntu
// blocks namespaces the window runs from its copy in /opt, which the update
// does not refresh (that takes the password again). The window must start
// again from the new AppImage, not the copy, and the new AppImage must not
// become the stale copy: it offers to update it instead. If it regresses
// the person updates and keeps running the old window from /opt.
func TestAnUpdateFromTheBrowsersCopyRestartsTheNewAppImage(t *testing.T) {
	sw := sandboxSeams(t, "1")
	sw.installCopy(t, "v0.22.0", true)
	w := updateSeams(t, KindAppImage)
	mustWrite(t, w.dataTend, "#!/bin/sh\necho tend v0.23.0\n", 0o755)
	w.self = optBinary()
	s := bareSession()
	s.CheckUpdate()
	if err := s.RunUpdate(); err != nil {
		t.Fatalf("RunUpdate: %v", err)
	}
	if len(w.executed) != 1 || w.executed[0][0] != w.appImage || w.executed[0][1] != w.appImage {
		t.Fatalf("restarted as %q, want the AppImage %s", w.executed, w.appImage)
	}
	// The new AppImage starts: it is v0.23.0, the copy is v0.22.0's.
	Version = "v0.23.0"
	offer, runFrom := sandboxCheck(sw.window)
	if runFrom != "" || offer == nil || !offer.Update {
		t.Errorf("the new AppImage: %+v, %q; want the offer to update the copy, not the copy", offer, runFrom)
	}
	if _, runFrom := sandboxCheck(optBinary()); runFrom != "" {
		t.Errorf("the stale copy re-executes %q", runFrom)
	}
	// And says so at start, once, so the browser is not found out later.
	restarted := bareSession()
	restarted.sandbox = offer
	if note := restarted.SandboxNote(); !strings.Contains(note, "Update the browser's copy") {
		t.Errorf("the new AppImage says %q at start", note)
	}
	if note := s.SandboxNote(); note != "" {
		t.Errorf("a window with nothing blocked says %q", note)
	}
}

// defaultManifestURL is the window's own manifestURL, before any test
// stands in for it.
var defaultManifestURL = manifestURL

// TestTheCheckReadsAMirrorLaidOutAsGitHub: with TEND_RELEASE_BASE naming a
// mirror's releases/download, as the store reads it, the window's check
// reads the newest release where GitHub puts it beside that base. If it
// regresses, a mirror (and the window's real-window check) offers nothing.
func TestTheCheckReadsAMirrorLaidOutAsGitHub(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	manifestURL = defaultManifestURL
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TEND_CONFIG", filepath.Join(t.TempDir(), "absent.toml"))
	t.Setenv("TEND_RELEASE_BASE", w.url("releases/download"))
	s := bareSession()
	s.CheckUpdate()
	if u := updateOf(s); u == nil || u.Version != "0.23.0" {
		t.Errorf("after the check: %+v; want the mirror's 0.23.0", u)
	}
}

// TestACheckAskedForSaysWhatItFound: the check on its timer is quiet, but
// one the person asked for (the palette) must answer: the release is out,
// tend is up to date, or the release server could not be reached.
func TestACheckAskedForSaysWhatItFound(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	s := bareSession()
	var said []string
	s.Status = func(m string) { said = append(said, m) }
	s.CheckUpdateNow()
	Version = "v0.23.0"
	s.CheckUpdateNow()
	w.srv.Close()
	s.CheckUpdateNow()
	if len(said) != 3 || said[0] != "tend 0.23.0 is out" || said[1] != "tend v0.23.0 is up to date" || !strings.HasPrefix(said[2], "could not reach the release server") {
		t.Errorf("said %q", said)
	}
}

// TestAFailedUpdateIsSaidOnce: what stopped an update is in the update's
// own line; the window's general status line must not say it again, while
// what stopped it before it started (no update, one running) is said there.
func TestAFailedUpdateIsSaidOnce(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	w.manifest.Desktop.AppImage[update.Platform()] = update.Asset{URL: w.url("tend-desktop.AppImage"), SHA256: sum([]byte("not this"))}
	s := bareSession()
	if err := s.RunUpdate(); err == nil || UpdateFailed(err) {
		t.Errorf("before a check: %v; want it said in the status line", err)
	}
	s.CheckUpdate()
	err := s.RunUpdate()
	if err == nil || !UpdateFailed(err) || !errors.Is(err, update.ErrChecksum) {
		t.Errorf("a failed download: %v; want it shown in the update's line only", err)
	}
}

// TestTheRestartWaitsLongerThanAReconnectCanTake: the restart waits for
// the reconnect the handoff starts, whose last dial may start a server and
// wait for it past the reconnect's own deadline; waiting less reported a
// restart as failed just before it succeeded.
func TestTheRestartWaitsLongerThanAReconnectCanTake(t *testing.T) {
	if handOffWait <= reconnectWindow+serverStartWait {
		t.Errorf("handOffWait %s, a reconnect can take %s", handOffWait, reconnectWindow+serverStartWait)
	}
}

// TestAPluginThatFailsDoesNotStopTheUpdate: by the plugins step the
// AppImage and tend are already replaced; a plugin that fails there (its
// download does not match, or the store is busy with it) must not stop the
// handoff and the restart, or the old server and window keep running
// beside the new files. What failed is said once the window is back. If it
// regresses, one plugin's checksum leaves an update half-done.
func TestAPluginThatFailsDoesNotStopTheUpdate(t *testing.T) {
	for _, how := range []string{"checksum", "busy"} {
		t.Run(how, func(t *testing.T) {
			w := updateSeams(t, KindAppImage)
			installPlugin(t, w)
			switch how {
			case "checksum":
				w.manifest.Plugins[0].Assets[update.Platform()] = update.Asset{URL: w.url("tend-whatsapp"), SHA256: sum([]byte("not this"))}
			case "busy":
				unlock, err := addons.Lock("plugins")
				if err != nil {
					t.Fatal(err)
				}
				defer unlock()
			}
			s := bareSession()
			s.CheckUpdate()
			if err := s.RunUpdate(); err != nil {
				t.Fatalf("RunUpdate: %v; want the update finished", err)
			}
			if got := readFile(t, w.appImage); got != "new window" {
				t.Errorf("$APPIMAGE holds %q", got)
			}
			if len(w.handoffs) != 1 || len(w.executed) != 1 {
				t.Fatalf("handed off %q, restarted %q; want both", w.handoffs, w.executed)
			}
			if got := readFile(t, filepath.Join(w.data, "plugins", "whatsapp", "tend-whatsapp")); got != "old whatsapp" {
				t.Errorf("the plugin holds %q, want the old build kept", got)
			}
			note := TakeUpdateNote()
			if !strings.Contains(note, "plugins were not") || !strings.Contains(note, "whatsapp") {
				t.Errorf("the note after the restart: %q", note)
			}
			if again := TakeUpdateNote(); again != "" {
				t.Errorf("said twice: %q", again)
			}
		})
	}
}

// TestAReleaseWithoutThisWindowIsNotOffered: a release whose manifest has
// no window for how this one was installed (no AppImage for this
// platform) is not offered: its button would only fail at the download.
// The check asked for says it is out without one. If it regresses, the
// window offers an update that cannot be done.
func TestAReleaseWithoutThisWindowIsNotOffered(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	w.manifest.Desktop.AppImage = nil
	s := bareSession()
	var said []string
	s.Status = func(m string) { said = append(said, m) }
	s.CheckUpdate()
	if u := updateOf(s); u != nil {
		t.Errorf("offered %+v with no AppImage published", u)
	}
	s.CheckUpdateNow()
	if len(said) != 1 || said[0] != "tend 0.23.0 is out, without a window build for this system" {
		t.Errorf("said %q", said)
	}
	if u := updateOf(s); u != nil {
		t.Errorf("offered %+v after the check asked for", u)
	}
	// The .deb's window is there: a .deb install is offered it.
	installKind = func() (InstallKind, string) { return KindDeb, w.self }
	s.CheckUpdate()
	if u := updateOf(s); u == nil || u.Kind != "deb" {
		t.Errorf("a .deb window: %+v; want the release offered", u)
	}
}

// TestTheDebScriptWaitsForDpkgsLock: apt-get is told to wait for dpkg's
// lock, which unattended upgrades hold for minutes just after the machine
// starts. If it regresses, an update pressed then fails at once with
// "could not get lock".
func TestTheDebScriptWaitsForDpkgsLock(t *testing.T) {
	if !strings.Contains(debScript(), `apt-get -o DPkg::Lock::Timeout=120 install -y "$P"`) {
		t.Errorf("the script's apt-get: %s", debScript())
	}
}

// TestAnUpdateNamesTendByItsResolvedPath: with the data directory reached
// through a link, the update hands over to (and registers the plugins
// with) tend's resolved path, as the CLI and the Plugins screen name it.
// If it regresses, every update rewrites every agent's MCP entry to the
// other spelling of the same tend.
func TestAnUpdateNamesTendByItsResolvedPath(t *testing.T) {
	w := updateSeams(t, KindAppImage)
	real := filepath.Join(t.TempDir(), "real-data")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "data-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEND_DATA_DIR", link)
	s := bareSession()
	s.CheckUpdate()
	if err := s.RunUpdate(); err != nil {
		t.Fatalf("RunUpdate: %v", err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(real, "bin", "tend"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.handoffs, []string{want}) {
		t.Errorf("handed off to %q, want %q", w.handoffs, want)
	}
}
