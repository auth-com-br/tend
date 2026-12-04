package core

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// sandboxWorld is one test's machine, as far as the sandbox sees it: the
// kernel's switch, the profile's place, the copy's directory and an
// AppImage's mount with a window in it, all in temp directories.
type sandboxWorld struct {
	profile, opt, appDir, window string
	executed                     [][]string
	detached                     [][]string
}

// sandboxSeams points every sandbox seam at a temp directory for one test.
// restrict is what the kernel's switch reads ("" leaves it absent). The
// pkexec seams fail the test rather than run something real — a slip here
// once started the real pkexec, a password dialog on the desktop — and
// execSelf and runDetached record what would have run instead of running it.
func sandboxSeams(t *testing.T, restrict string) *sandboxWorld {
	t.Helper()
	dir := t.TempDir()
	oldRestrict, oldProfile, oldOpt := restrictFile, profilePath, optDir
	oldRun, oldInput, oldExec, oldDetached := runCommand, runCommandInput, execSelf, runDetached
	oldVersion := Version
	t.Cleanup(func() {
		restrictFile, profilePath, optDir = oldRestrict, oldProfile, oldOpt
		runCommand, runCommandInput, execSelf, runDetached = oldRun, oldInput, oldExec, oldDetached
		Version = oldVersion
	})
	w := &sandboxWorld{}
	runCommand = func(name string, args ...string) error {
		t.Errorf("a real command was about to run: %s %q", name, args)
		return errors.New("not in a test")
	}
	runCommandInput = func(_ io.Reader, name string, args ...string) error {
		t.Errorf("a real command was about to run: %s %q", name, args)
		return errors.New("not in a test")
	}
	execSelf = func(path string, args []string) error {
		w.executed = append(w.executed, append([]string{path}, args...))
		return nil
	}
	runDetached = func(name string, args ...string) error {
		w.detached = append(w.detached, append([]string{name}, args...))
		return nil
	}
	Version = "v0.23.0"
	restrictFile = filepath.Join(dir, "apparmor_restrict_unprivileged_userns")
	profilePath = filepath.Join(dir, "tend-desktop-webengine")
	optDir = filepath.Join(dir, "opt", "tend-desktop")
	w.profile, w.opt = profilePath, optDir
	if restrict != "" {
		if err := os.WriteFile(restrictFile, []byte(restrict+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w.appDir = filepath.Join(dir, ".mount_tend-dAb12Cd")
	w.window = filepath.Join(w.appDir, "usr", "bin", "tend-desktop")
	mustWrite(t, w.window, "window", 0o755)
	mustWrite(t, filepath.Join(w.appDir, "usr", "libexec", "QtWebEngineProcess"), "helper", 0o755)
	if err := os.Symlink("usr/bin/tend-desktop", filepath.Join(w.appDir, "AppRun")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", filepath.Join(dir, "tend-desktop.AppImage"))
	t.Setenv("APPDIR", w.appDir)
	return w
}

func mustWrite(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// installCopy makes the copy in /opt as the script would leave it, for a
// version, with the profile current when profile is true.
func (w *sandboxWorld) installCopy(t *testing.T, version string, profile bool) {
	t.Helper()
	mustWrite(t, filepath.Join(w.opt, "usr", "bin", "tend-desktop"), "window", 0o755)
	mustWrite(t, filepath.Join(w.opt, "VERSION"), version+"\n", 0o644)
	if profile {
		mustWrite(t, w.profile, SandboxProfile(), 0o644)
	}
}

// fakeRunner replaces runCommandInput, the seam pkexec goes through, for
// one test. run is what the fake does when called; every call is recorded,
// with what it was given on stdin, read whole.
type fakeRunner struct {
	calls  [][]string
	stdins [][]byte
	run    func(name string, args ...string) error
}

func useFakeRunner(t *testing.T, run func(name string, args ...string) error) *fakeRunner {
	t.Helper()
	f := &fakeRunner{run: run}
	old := runCommandInput
	t.Cleanup(func() { runCommandInput = old })
	runCommandInput = func(stdin io.Reader, name string, args ...string) error {
		f.calls = append(f.calls, append([]string{name}, args...))
		var b []byte
		if stdin != nil {
			b, _ = io.ReadAll(stdin)
		}
		f.stdins = append(f.stdins, b)
		if f.run != nil {
			return f.run(name, args...)
		}
		return nil
	}
	return f
}

// exitStatus is an error that says how a command exited, as exec's does.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitStatus) ExitCode() int { return int(e) }

// TestTheBrowserIsOfferedTheSandboxWhereUbuntuBlocksIt: on Ubuntu 24.04 and
// newer an AppImage's browser crashes unless it runs from the copy in /opt
// that the profile names. The window must offer the copy where there is
// none, offer to update it where it is another version's, become it where
// it is this one's, and leave everything alone where nothing restricts
// namespaces; offering a password prompt there would ask for root for
// nothing.
func TestTheBrowserIsOfferedTheSandboxWhereUbuntuBlocksIt(t *testing.T) {
	w := sandboxSeams(t, "1")
	offer, runFrom := sandboxCheck(w.window)
	if offer == nil || !offer.Blocked || offer.Update || runFrom != "" {
		t.Fatalf("no copy, no profile: %+v, %q; want the offer", offer, runFrom)
	}
	if offer, _ := sandboxCheck("/usr/bin/tend-desktop"); offer != nil {
		t.Fatalf("a window outside the AppImage (the .deb's) was offered: %+v", offer)
	}

	w.installCopy(t, "v0.23.0", true)
	offer, runFrom = sandboxCheck(w.window)
	if offer != nil || runFrom != filepath.Join(w.opt, "usr", "bin", "tend-desktop") {
		t.Fatalf("this version's copy, profile current: %+v, %q; want to run from the copy", offer, runFrom)
	}
	if offer, runFrom := sandboxCheck(filepath.Join(w.opt, "usr", "bin", "tend-desktop")); offer != nil || runFrom != "" {
		t.Fatalf("the copy itself, profile current: %+v, %q; want nothing to do", offer, runFrom)
	}

	w.installCopy(t, "v0.22.0", true)
	if offer, runFrom := sandboxCheck(w.window); offer == nil || !offer.Update || runFrom != "" {
		t.Fatalf("another version's copy: %+v, %q; want the offer to update it", offer, runFrom)
	}

	w.installCopy(t, "v0.23.0", false)
	mustWrite(t, w.profile, strings.ReplaceAll(SandboxProfile(), w.opt, "/tmp/.mount_*"), 0o644)
	if offer, _ := sandboxCheck(w.window); offer == nil || offer.Update {
		t.Fatalf("an old profile (the mount's): %+v; want the offer", offer)
	}
	if offer, _ := sandboxCheck(filepath.Join(w.opt, "usr", "bin", "tend-desktop")); offer == nil {
		t.Fatal("the copy with an old profile was not offered")
	}

	w = sandboxSeams(t, "0")
	if offer, runFrom := sandboxCheck(w.window); offer != nil || runFrom != "" {
		t.Fatalf("where the kernel's restriction is off: %+v, %q", offer, runFrom)
	}
	w = sandboxSeams(t, "")
	if offer, runFrom := sandboxCheck(w.window); offer != nil || runFrom != "" {
		t.Fatalf("on a kernel with no such restriction (Ubuntu 22.04, Pop!_OS): %+v, %q", offer, runFrom)
	}
}

// TestTheAppImageBecomesItsCopyWithItsArguments: the window from the mount
// is one the profile does not name; it must become the copy with what it
// was started with (its session, a page to open), or the person's window
// opens on another session.
func TestTheAppImageBecomesItsCopyWithItsArguments(t *testing.T) {
	got := copyArgs("/opt/tend-desktop/usr/bin/tend-desktop", []string{"/tmp/.mount_x/usr/bin/tend-desktop", "-s", "work", "-url", "https://a.b"})
	want := []string{"/opt/tend-desktop/usr/bin/tend-desktop", "-s", "work", "-url", "https://a.b"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("copyArgs = %q, want %q", got, want)
	}
}

// TestARestartDoesNotReopenAPageOpenedOnce: a window that became its copy
// to open a page was given "-url page", and every restart after it — the
// next becoming, an update's restart — reused its arguments and opened the
// page again, each time, until the window was closed by hand. A restart
// keeps every other argument and drops the page; becoming the copy for a
// new page asks for that one alone.
func TestARestartDoesNotReopenAPageOpenedOnce(t *testing.T) {
	args := []string{"/w", "-s", "work", "-url", "https://a.b", "--url=https://c.d", "-url=https://e.f", "--url", "https://g.h", "-tab", "2"}
	if got, want := withoutURL(args), []string{"/w", "-s", "work", "-tab", "2"}; !slices.Equal(got, want) {
		t.Errorf("withoutURL = %q, want %q", got, want)
	}
	if got := withoutURL([]string{"/w", "--", "-url", "x"}); !slices.Equal(got, []string{"/w", "--", "-url", "x"}) {
		t.Errorf("after --: %q; want the arguments kept as they are", got)
	}

	w := sandboxSeams(t, "1")
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = []string{"/w", "-s", "work", "-url", "https://first"}
	if err := becomeSandboxCopy("https://second"); err != nil {
		t.Fatal(err)
	}
	if err := bareSession().restartAs("/new/window"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{optBinary(), optBinary(), "-s", "work", "-url", "https://second"},
		{"/new/window", "/new/window", "-s", "work"},
	}
	if len(w.executed) != 2 || !slices.Equal(w.executed[0], want[0]) || !slices.Equal(w.executed[1], want[1]) {
		t.Errorf("executed %q, want %q", w.executed, want)
	}
}

// TestAWindowThatDidNotBecomeItsCopySaysSo: an AppImage window still in its
// mount with the copy ready means the re-exec failed; its own Chromium is
// the one that would crash, so the tab must say why instead of opening.
func TestAWindowThatDidNotBecomeItsCopySaysSo(t *testing.T) {
	w := sandboxSeams(t, "1")
	w.installCopy(t, "v0.23.0", true)
	if st := sandboxOffer(w.window); st == nil || !st.Blocked || !strings.Contains(st.Error, "did not start") {
		t.Fatalf("a window still in the mount with the copy ready: %+v", st)
	}
}

// TestTheProfileGrantsNamespacesToTheCopyInOptOnly: the profile is loaded
// as root; one that named a path under a world-writable directory (the
// first version's /tmp/.mount_*) would hand namespaces to any program that
// made such a path, undoing Ubuntu's restriction for everyone.
func TestTheProfileGrantsNamespacesToTheCopyInOptOnly(t *testing.T) {
	text := SandboxProfile()
	var attached []string
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[0] == "profile" {
			attached = append(attached, f[2])
		}
	}
	want := []string{"/opt/tend-desktop/usr/libexec/QtWebEngineProcess", "/opt/tend-desktop/usr/bin/tend-desktop"}
	if strings.Join(attached, " ") != strings.Join(want, " ") {
		t.Fatalf("profiles attach to %q, want %q\n%s", attached, want, text)
	}
	if n := strings.Count(text, "userns,"); n != len(want) {
		t.Fatalf("userns granted %d times, want once per profile:\n%s", n, text)
	}
	if strings.Contains(text, "*") || strings.Contains(text, "/tmp") || strings.Contains(text, "capability") {
		t.Fatalf("the profile names more than the copy, or grants more than namespaces:\n%s", text)
	}
	if !strings.HasPrefix(text, "abi <abi/4.0>,\ninclude <tunables/global>\n") {
		t.Fatalf("the profile does not start with the abi and tunables:\n%s", text)
	}
}

// tarNames lists a tar stream's entries, "name" or "name -> link".
func tarNames(t *testing.T, b []byte) []string {
	t.Helper()
	var out []string
	tr := tar.NewReader(bytes.NewReader(b))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the stream is not a tar: %v", err)
		}
		if h.Linkname != "" {
			out = append(out, h.Name+" -> "+h.Linkname)
		} else {
			out = append(out, h.Name)
		}
	}
	sort.Strings(out)
	return out
}

// TestAllowingTheBrowserAsksForThePasswordOnce: one pkexec, which copies the
// AppImage to /opt and installs the profile; two would ask the password
// twice, a script built from paths would let a path run as root, and the
// tree goes on stdin, as root cannot read the user's FUSE mount and must
// read no file of the user's by path. The AppImage's window then becomes
// the copy, opening the page the tab was for.
func TestAllowingTheBrowserAsksForThePasswordOnce(t *testing.T) {
	w := sandboxSeams(t, "1")
	f := useFakeRunner(t, nil)
	s := &Session{sandbox: &SandboxState{Blocked: true}}
	if err := s.AllowSandbox("https://example.com"); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("ran %d commands, want one pkexec: %q", len(f.calls), f.calls)
	}
	c := f.calls[0]
	want := []string{"pkexec", "/bin/sh", "-c", sandboxScript(), "sh", w.opt, "v0.23.0", w.profile}
	if strings.Join(c, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("ran %q, want %q", c, want)
	}
	script := sandboxScript()
	if strings.Contains(script, w.profile) || strings.Contains(script, w.appDir) {
		t.Fatalf("the script holds a path; paths are its arguments:\n%s", script)
	}
	if !strings.Contains(script, "<<'TEND_PROFILE_END'") || !strings.Contains(script, SandboxProfile()+"TEND_PROFILE_END\n") {
		t.Fatalf("the profile is not the script's own quoted text:\n%s", script)
	}
	got := tarNames(t, f.stdins[0])
	wantTree := []string{"AppRun -> usr/bin/tend-desktop", "usr/", "usr/bin/", "usr/bin/tend-desktop", "usr/libexec/", "usr/libexec/QtWebEngineProcess"}
	if strings.Join(got, "|") != strings.Join(wantTree, "|") {
		t.Fatalf("the tree on stdin: %q, want %q", got, wantTree)
	}
	if st := s.sandboxStateLocked(); st != nil {
		t.Fatalf("still offered after the copy was installed: %+v", st)
	}
	if len(w.executed) != 1 || len(w.executed[0]) < 2 || w.executed[0][1] != w.executed[0][0] {
		t.Fatalf("argv[0] is not the copy's window: %q", w.executed)
	}
	if len(w.executed) != 1 || w.executed[0][0] != filepath.Join(w.opt, "usr", "bin", "tend-desktop") ||
		strings.Join(w.executed[0][len(w.executed[0])-2:], " ") != "-url https://example.com" {
		t.Fatalf("the window did not become the copy, opening the page: %q", w.executed)
	}
}

// TestARefusedPasswordKeepsTheTabClosed: pkexec exits 126 when the dialog
// is dismissed and 127 when the password is wrong; the window must say it
// was not allowed and keep offering, not become a copy that is not there.
func TestARefusedPasswordKeepsTheTabClosed(t *testing.T) {
	w := sandboxSeams(t, "1")
	for _, code := range []int{126, 127} {
		useFakeRunner(t, func(string, ...string) error { return exitStatus(code) })
		s := &Session{sandbox: &SandboxState{Blocked: true}}
		if err := s.AllowSandbox(""); err == nil {
			t.Fatalf("exit %d: no error", code)
		}
		st := s.sandboxStateLocked()
		if st == nil || !st.Blocked || st.Busy || st.Error != "Not allowed" {
			t.Fatalf("exit %d: state %+v, want blocked with \"Not allowed\"", code, st)
		}
	}
	useFakeRunner(t, func(string, ...string) error { return errors.New("pkexec: not found") })
	s := &Session{sandbox: &SandboxState{Blocked: true}}
	if err := s.AllowSandbox(""); err == nil {
		t.Fatal("a failure that is not a refusal was not reported")
	}
	if st := s.sandboxStateLocked(); st == nil || !st.Blocked || st.Error == "" || st.Error == "Not allowed" {
		t.Fatalf("another failure: state %+v, want blocked with what failed", st)
	}
	if len(w.executed) != 0 {
		t.Fatalf("the window became the copy after a failure: %q", w.executed)
	}
}

// runScript runs sandboxScript as this user, with /bin/sh, on temp paths,
// the tree on stdin: chown, which only root may do, and apparmor_parser
// are stood in for, the parser exiting with parserExit. It returns the
// copy's and the profile's paths and the script's error.
func runScript(t *testing.T, tree []byte, parserExit int) (opt, profile string, err error) {
	t.Helper()
	bin := t.TempDir()
	mustWrite(t, filepath.Join(bin, "chown"), "#!/bin/sh\nexit 0\n", 0o755)
	mustWrite(t, filepath.Join(bin, "apparmor_parser"), fmt.Sprintf("#!/bin/sh\n[ \"$1\" = -r ] && [ -f \"$2\" ] || exit 2\nexit %d\n", parserExit), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	opt, profile = filepath.Join(dir, "opt", "tend-desktop"), filepath.Join(dir, "etc", "tend-desktop-webengine")
	for _, d := range []string{filepath.Dir(opt), filepath.Dir(profile)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	err = runWith(bytes.NewReader(tree), "/bin/sh", "-c", sandboxScript(), "sh", opt, "v0.23.0", profile)
	return opt, profile, err
}

// besides is what is in the copy's directory, the script's lock left out.
func besides(opt string) []string {
	all, _ := filepath.Glob(filepath.Join(filepath.Dir(opt), "*"))
	var out []string
	for _, p := range all {
		if p != opt+".lock" {
			out = append(out, p)
		}
	}
	return out
}

// treeOf is sandboxTree's stream of the tree at root.
func treeOf(t *testing.T, root string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := sandboxTree(&b, root); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestTheScriptInstallsTheCopyAndTheProfile runs the script pkexec runs: the
// tree must land whole in /opt, with its links and the version, nothing
// writable by others, and the profile beside it, loaded.
func TestTheScriptInstallsTheCopyAndTheProfile(t *testing.T) {
	w := sandboxSeams(t, "1")
	if err := os.Chmod(filepath.Join(w.appDir, "usr", "libexec", "QtWebEngineProcess"), 0o777); err != nil {
		t.Fatal(err)
	}
	opt, profile, err := runScript(t, treeOf(t, w.appDir), 0)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(opt, "usr", "bin", "tend-desktop")); string(b) != "window" {
		t.Fatalf("the window in the copy: %q", b)
	}
	if l, _ := os.Readlink(filepath.Join(opt, "AppRun")); l != "usr/bin/tend-desktop" {
		t.Fatalf("AppRun -> %q", l)
	}
	if b, _ := os.ReadFile(filepath.Join(opt, "VERSION")); string(b) != "v0.23.0\n" {
		t.Fatalf("VERSION: %q", b)
	}
	if info, err := os.Stat(filepath.Join(opt, "usr", "libexec", "QtWebEngineProcess")); err != nil || info.Mode().Perm()&0o022 != 0 {
		t.Fatalf("the helper: %v, %v; want it writable by no one but its owner", info, err)
	}
	if b, _ := os.ReadFile(profile); string(b) != SandboxProfile() {
		t.Fatalf("the profile: %q", b)
	}
	// The lock stays: it is the script's, beside the copy, for the next run.
	if left := besides(opt); len(left) != 1 {
		t.Fatalf("beside the copy: %q", left)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(profile), "*")); len(left) != 1 {
		t.Fatalf("beside the profile: %q", left)
	}
}

// TestAFailedSwapPutsTheOldCopyBack: the script moves the old copy aside
// before it moves the new one into place; when that second move fails, the
// old copy must go back where it was. If it regresses, a failed update of
// the browser's copy leaves no copy in /opt at all, and every window that
// runs from it stops starting.
func TestAFailedSwapPutsTheOldCopyBack(t *testing.T) {
	w := sandboxSeams(t, "1")
	opt, profile, err := runScript(t, treeOf(t, w.appDir), 0)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(w.appDir, "usr", "bin", "tend-desktop"), "newer window", 0o755)
	// mv stood in for by one that refuses only the new tree's move into
	// place, the step that fails after the old copy has been moved aside.
	bin := t.TempDir()
	mustWrite(t, filepath.Join(bin, "mv"), "#!/bin/sh\ncase \"$2\" in */tend-desktop.new/t) exit 1;; esac\nexec /bin/mv \"$@\"\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err = runWith(bytes.NewReader(treeOf(t, w.appDir)), "/bin/sh", "-c", sandboxScript(), "sh", opt, "v0.24.0", profile)
	if err == nil {
		t.Fatal("the script succeeded with the swap refused")
	}
	if b, _ := os.ReadFile(filepath.Join(opt, "usr", "bin", "tend-desktop")); string(b) != "window" {
		t.Errorf("the window in the copy after a failed swap: %q; want the old copy back", b)
	}
	if b, _ := os.ReadFile(filepath.Join(opt, "VERSION")); string(b) != "v0.23.0\n" {
		t.Errorf("VERSION after a failed swap: %q", b)
	}
	if left := besides(opt); len(left) != 1 {
		t.Errorf("beside the copy: %q; want the copy alone", left)
	}
}

// TestTheScriptLeavesNoProfileTheParserRefused: a profile the parser
// refuses must not stay in /etc/apparmor.d, where it would be taken for
// installed (and loaded at every boot), and the browser would crash.
func TestTheScriptLeavesNoProfileTheParserRefused(t *testing.T) {
	w := sandboxSeams(t, "1")
	_, profile, err := runScript(t, treeOf(t, w.appDir), 1)
	if err == nil || pkexecRefused(err) {
		t.Fatalf("a refused profile: error %v, want a failure that is not a refused password", err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(profile), "*")); len(left) != 0 {
		t.Fatalf("a profile the parser refused was left: %q", left)
	}
}

// handTar is a tar of the entries given, as a stream might be handed by
// something other than sandboxTree.
func handTar(t *testing.T, hdrs ...*tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, h := range hdrs {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestTheScriptRefusesATreeThatReachesOutsideIt: root unpacks what the
// window streams; a link out of the tree (to /etc, say) would put a path
// root trusts in the user's hands, and a device node or a fifo has no
// business in a program's directory. Refused, nothing is installed.
func TestTheScriptRefusesATreeThatReachesOutsideIt(t *testing.T) {
	cases := map[string][]byte{
		"a link out": handTar(t,
			&tar.Header{Name: "usr/", Typeflag: tar.TypeDir, Mode: 0o755},
			&tar.Header{Name: "usr/etc", Typeflag: tar.TypeSymlink, Linkname: "../../../../../../etc", Mode: 0o777}),
		"an absolute link": handTar(t,
			&tar.Header{Name: "lib", Typeflag: tar.TypeSymlink, Linkname: "/etc", Mode: 0o777}),
		"a fifo": handTar(t,
			&tar.Header{Name: "pipe", Typeflag: tar.TypeFifo, Mode: 0o644}),
	}
	for name, tree := range cases {
		opt, profile, err := runScript(t, tree, 0)
		if err == nil {
			t.Errorf("%s: installed", name)
			continue
		}
		if left := besides(opt); len(left) != 0 {
			t.Errorf("%s: left %q", name, left)
		}
		if _, err := os.Stat(profile); !os.IsNotExist(err) {
			t.Errorf("%s: the profile was installed", name)
		}
	}
}

// TestTheCopysServerIsStartedThroughSystemd: the window run from /opt
// carries the profile that lets it make namespaces, and a server it started
// would pass it on to every shell and agent in its panes. Started through
// systemd-run --user it is the user manager's child instead, with the
// server's environment (a user unit does not get the caller's), and nothing
// is waited for; where that fails it starts as the window's child, as
// before, and the window says so once.
func TestTheCopysServerIsStartedThroughSystemd(t *testing.T) {
	args := detachedServerArgs("/home/me/.local/share/tend/bin/tend", "work", "/run/user/1000/tend/work.log", []string{"HOME=/home/me", "PATH=/usr/bin"})
	want := []string{"--user", "--collect", "--quiet", "--same-dir",
		"-p", "ExitType=cgroup",
		"-p", "StandardOutput=append:/run/user/1000/tend/work.log", "-p", "StandardError=append:/run/user/1000/tend/work.log",
		"--setenv=HOME=/home/me", "--setenv=PATH=/usr/bin",
		"--", "/home/me/.local/share/tend/bin/tend", "serve", "-s", "work"}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("systemd-run %q\nwant %q", args, want)
	}

	w := sandboxSeams(t, "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// optDir laid out so the test binary is its window, through a link.
	farm := t.TempDir()
	if err := os.MkdirAll(filepath.Join(farm, "usr", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(farm, "usr", "bin", "tend-desktop")); err != nil {
		t.Fatal(err)
	}
	optDir = farm
	if !InSandboxCopy(self) {
		t.Fatal("the test binary is not taken for the copy's window")
	}
	socket := filepath.Join(t.TempDir(), "tend", "work.sock")

	exited, err := startServer("/bin/true", "work", socket)
	if err != nil || exited != nil {
		t.Fatalf("through systemd: %v, %v; want started and nothing to wait for", exited, err)
	}
	if len(w.detached) != 1 || w.detached[0][0] != "systemd-run" || strings.Join(w.detached[0][len(w.detached[0])-4:], " ") != "/bin/true serve -s work" {
		t.Fatalf("runDetached got %q", w.detached)
	}
	if note := TakeServerNote(); note != "" {
		t.Fatalf("a note when systemd started it: %q", note)
	}

	runDetached = func(string, ...string) error { return errors.New("Failed to connect to bus") }
	exited, err = startServer("/bin/true", "work", socket)
	if err != nil || exited == nil {
		t.Fatalf("falling back: %v, %v; want the window's own child", exited, err)
	}
	<-exited
	if note := TakeServerNote(); !strings.Contains(note, "namespaces") {
		t.Fatalf("the fallback was not said: %q", note)
	}
	if note := TakeServerNote(); note != "" {
		t.Fatalf("said twice: %q", note)
	}
}

// TestTheCopysServerUnitOutlivesAHandoff: a handoff starts the new server
// as the old one's child, in the same systemd unit, and the old one exits.
// With systemd's default ExitType=main the unit ends with its first process
// and its control-group KillMode kills the new server, every shell and every
// agent: an update from the copy in /opt would end the session. The unit
// must live while any process in it does. (Checked as the command line
// only: systemd-run is not run here, and the unit's behaviour wants a
// real Ubuntu 24.04 to confirm.)
func TestTheCopysServerUnitOutlivesAHandoff(t *testing.T) {
	args := detachedServerArgs("/t", "work", "/l", nil)
	props := map[string]string{}
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-p" || args[i] == "--property" {
			k, v, _ := strings.Cut(args[i+1], "=")
			props[k] = v
		}
	}
	if props["ExitType"] != "cgroup" {
		t.Errorf("ExitType=%q; want cgroup, so the old server's exit does not stop the unit", props["ExitType"])
	}
	if km, ok := props["KillMode"]; ok && km != "control-group" {
		t.Errorf("KillMode=%q; stopping the unit must still end all of the session", km)
	}
	if !slices.Contains(args, "--collect") {
		t.Error("no --collect: a unit that failed would stay behind")
	}
}

// TestARefusalIsReadFromTheExitStatusPkexecGives: the real runCommand must
// keep the exit status in its error, or a dismissed password dialog would
// read as a failure to report, not as "Not allowed".
func TestARefusalIsReadFromTheExitStatusPkexecGives(t *testing.T) {
	for code, refused := range map[string]bool{"126": true, "127": true, "1": false} {
		err := runCommand("/bin/sh", "-c", "echo said; exit "+code)
		if err == nil || pkexecRefused(err) != refused {
			t.Errorf("exit %s: error %v, refused %v; want refused %v", code, err, pkexecRefused(err), refused)
		}
		if err != nil && !strings.Contains(err.Error(), "said") {
			t.Errorf("exit %s: what the command said is not in the error: %v", code, err)
		}
	}
	if err := runCommand("/bin/sh", "-c", "exit 0"); err != nil {
		t.Errorf("a command that succeeded: %v", err)
	}
}

// TestSystemdIsGivenOnlyNamesItAccepts: systemd refuses a whole command
// line whose environment holds a name outside [A-Za-z0-9_] (an exported
// bash function, BASH_FUNC_x%%, or a name with a dot), or a value that is
// not UTF-8 or holds a control character; systemd-run then fails, the
// server falls back to the window's child, and every pane gets
// namespaces. Such variables are left out of the systemd path instead.
func TestSystemdIsGivenOnlyNamesItAccepts(t *testing.T) {
	args := detachedServerArgs("/t", "work", "/l", []string{
		"HOME=/home/me", "BASH_FUNC_x%%=() {  echo hi\n}", "a.b=1", "a-b=2", "1A=3", "=4", "_OK9=5", "EMPTY=",
		"LATIN1=caf\xe9", "BELL=a\x07b", "ESC=\x1b[0m", "DEL=a\x7fb", "TABS=a\tb\nc", "ACCENT=café",
		"HUGE=" + strings.Repeat("x", 40000),
	})
	var set []string
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--setenv="); ok {
			set = append(set, v)
		}
	}
	want := []string{"HOME=/home/me", "_OK9=5", "EMPTY=", "TABS=a\tb\nc", "ACCENT=café"}
	if strings.Join(set, "|") != strings.Join(want, "|") {
		t.Fatalf("--setenv %q, want %q", set, want)
	}
}

// TestTheCopyBecomesItselfAgainAfterAllowing: AppArmor labels a process at
// exec, so a copy that started while no profile named it stays unconfined
// after the profile is loaded; clearing the offer there would let the tab
// make a WebEngineView whose Chromium crashes. The copy re-executes itself.
func TestTheCopyBecomesItselfAgainAfterAllowing(t *testing.T) {
	w := sandboxSeams(t, "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	farm := t.TempDir()
	if err := os.MkdirAll(filepath.Join(farm, "usr", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(farm, "usr", "bin", "tend-desktop")); err != nil {
		t.Fatal(err)
	}
	optDir = farm
	useFakeRunner(t, nil)
	s := &Session{sandbox: &SandboxState{Blocked: true}}
	if err := s.AllowSandbox("https://example.com"); err != nil {
		t.Fatal(err)
	}
	if len(w.executed) != 1 || w.executed[0][0] != filepath.Join(farm, "usr", "bin", "tend-desktop") {
		t.Fatalf("the copy did not re-execute itself after allowing: %q", w.executed)
	}
}

// TestTheScriptUnpacksWhereNoOneElseCanReach: root's tar fills a directory
// before its contents are checked; were it reachable, another process of
// the user's could get at what tar made there (a device node, from a
// stream it substituted) before the check removes it. Closing the
// directory tar unpacks into is not enough: a stream with a "./" member
// sets that directory's mode as tar finishes. So tar unpacks one level
// down, inside a 0700 directory no member can name, which must stay 0700
// before and after tar, a "./" member and a fifo in the stream.
func TestTheScriptUnpacksWhereNoOneElseCanReach(t *testing.T) {
	w := sandboxSeams(t, "1")
	bin := t.TempDir()
	modes := filepath.Join(t.TempDir(), "modes")
	realTar, err := exec.LookPath("tar")
	if err != nil {
		t.Skip("no tar")
	}
	// The stand-in says, before and after the real tar, the mode of the
	// directory above the one tar unpacks into, then of that one.
	mustWrite(t, filepath.Join(bin, "tar"), fmt.Sprintf(`#!/bin/sh
d=; prev=
for a; do [ "$prev" = -C ] && d=$a; prev=$a; done
echo "before $(stat -c %%a "$(dirname "$d")")" >> %[1]s
%[2]s "$@"; st=$?
echo "after $(stat -c %%a "$(dirname "$d")") $(stat -c %%a "$d")" >> %[1]s
exit $st
`, modes, realTar), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	hostile := handTar(t,
		&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755},
		&tar.Header{Name: "./pipe", Typeflag: tar.TypeFifo, Mode: 0o644})
	opt, _, err := runScript(t, hostile, 0)
	if err == nil {
		t.Fatal("a stream with a fifo was installed")
	}
	b, _ := os.ReadFile(modes)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || lines[0] != "before 700" || !strings.HasPrefix(lines[1], "after 700 ") {
		t.Fatalf("the directory around tar's: %q; want 700 before and after", lines)
	}
	if left := besides(opt); len(left) != 0 {
		t.Fatalf("left after a refused stream: %q", left)
	}

	os.Remove(modes)
	opt, _, err = runScript(t, treeOf(t, w.appDir), 0)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(opt); info.Mode().Perm() != 0o755 {
		t.Fatalf("the copy is %v, want 0755", info.Mode().Perm())
	}
	if left := besides(opt); len(left) != 1 {
		t.Fatalf("beside the copy: %q", left)
	}
}

// TestTheLockIsRootsAndNotWaitedOnForever: a lock file anyone can open is
// one anyone can hold (flock works on a read-only descriptor), and a
// script that waited on it forever would leave the window asking for the
// password and then showing "Waiting" for good. The lock is 0600, an
// existing one made so, and the script waits a while, then says why.
func TestTheLockIsRootsAndNotWaitedOnForever(t *testing.T) {
	w := sandboxSeams(t, "1")
	old := sandboxLockWait
	sandboxLockWait = 1
	t.Cleanup(func() { sandboxLockWait = old })
	tree := treeOf(t, w.appDir)
	bin := t.TempDir()
	mustWrite(t, filepath.Join(bin, "chown"), "#!/bin/sh\nexit 0\n", 0o755)
	mustWrite(t, filepath.Join(bin, "apparmor_parser"), "#!/bin/sh\nexit 0\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	opt, profile := filepath.Join(dir, "opt", "tend-desktop"), filepath.Join(dir, "etc", "p")
	os.MkdirAll(filepath.Dir(opt), 0o755)
	os.MkdirAll(filepath.Dir(profile), 0o755)

	// One left readable by all, as an older script made it, and held.
	lock, err := os.OpenFile(opt+".lock", os.O_CREATE|os.O_RDONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	os.Chmod(opt+".lock", 0o644)
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	err = runWith(bytes.NewReader(tree), "/bin/sh", "-c", sandboxScript(), "sh", opt, "v0.23.0", profile)
	if err == nil || !strings.Contains(err.Error(), "another") {
		t.Fatalf("with the lock held: %v; want a failure that says so", err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Fatalf("waited %v on a held lock", took)
	}
	if info, _ := os.Stat(opt + ".lock"); info.Mode().Perm() != 0o600 {
		t.Fatalf("the lock is %v, want 0600", info.Mode().Perm())
	}
	syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	os.Remove(opt + ".lock")
	if err := runWith(bytes.NewReader(tree), "/bin/sh", "-c", sandboxScript(), "sh", opt, "v0.23.0", profile); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(opt + ".lock"); info.Mode().Perm() != 0o600 {
		t.Fatalf("a new lock is %v, want 0600", info.Mode().Perm())
	}
}

// TestTwoAllowsDoNotInterleave: a second run's rm -rf and re-extract of the
// new directory, between the first run's check and its rename, would put an
// unchecked tree in /opt. The script holds a lock beside the copy for its
// whole run.
func TestTwoAllowsDoNotInterleave(t *testing.T) {
	w := sandboxSeams(t, "1")
	tree := treeOf(t, w.appDir)
	bin := t.TempDir()
	mustWrite(t, filepath.Join(bin, "chown"), "#!/bin/sh\nexit 0\n", 0o755)
	mustWrite(t, filepath.Join(bin, "apparmor_parser"), "#!/bin/sh\nexit 0\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	opt, profile := filepath.Join(dir, "opt", "tend-desktop"), filepath.Join(dir, "etc", "p")
	os.MkdirAll(filepath.Dir(opt), 0o755)
	os.MkdirAll(filepath.Dir(profile), 0o755)

	lock, err := os.OpenFile(opt+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- runWith(bytes.NewReader(tree), "/bin/sh", "-c", sandboxScript(), "sh", opt, "v0.23.0", profile)
	}()
	select {
	case err := <-done:
		t.Fatalf("the script ran while another held the lock: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if _, err := os.Stat(opt + ".new"); !os.IsNotExist(err) {
		t.Fatalf("the script touched the new directory while another held the lock: %v", err)
	}
	syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(opt, "VERSION")); err != nil {
		t.Fatalf("after the lock was released: %v", err)
	}
}
