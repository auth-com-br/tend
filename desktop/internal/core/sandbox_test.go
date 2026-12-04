package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sandboxSeams points the sandbox's files at a temp directory for one test:
// restrict holds what the kernel's switch would read ("" leaves it absent),
// and the profile's path is in the directory, absent until a test writes it.
func sandboxSeams(t *testing.T, restrict string) (profile string) {
	t.Helper()
	dir := t.TempDir()
	oldRestrict, oldProfile := restrictFile, profilePath
	oldRun, oldInput := runCommand, runCommandInput
	t.Cleanup(func() {
		restrictFile, profilePath = oldRestrict, oldProfile
		runCommand, runCommandInput = oldRun, oldInput
	})
	// Nothing real runs from a test that touches the sandbox: a slip here
	// once started the real pkexec, a password dialog on the desktop.
	runCommand = func(name string, args ...string) error {
		t.Errorf("a real command was about to run: %s %q", name, args)
		return errors.New("not in a test")
	}
	runCommandInput = func(_ []byte, name string, args ...string) error {
		t.Errorf("a real command was about to run: %s %q", name, args)
		return errors.New("not in a test")
	}
	restrictFile = filepath.Join(dir, "apparmor_restrict_unprivileged_userns")
	profilePath = filepath.Join(dir, "tend-desktop-webengine")
	if restrict != "" {
		if err := os.WriteFile(restrictFile, []byte(restrict+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return profilePath
}

// fakeRunner replaces runCommandInput, the seam pkexec goes through, for
// one test. run is what the fake does when called; every call is recorded,
// with what it was given on stdin.
type fakeRunner struct {
	calls  [][]string
	stdins []string
	run    func(name string, args ...string) error
}

func useFakeRunner(t *testing.T, run func(name string, args ...string) error) *fakeRunner {
	t.Helper()
	f := &fakeRunner{run: run}
	old := runCommandInput
	t.Cleanup(func() { runCommandInput = old })
	runCommandInput = func(stdin []byte, name string, args ...string) error {
		f.calls = append(f.calls, append([]string{name}, args...))
		f.stdins = append(f.stdins, string(stdin))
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
// newer, an AppImage's browser tab crashes the window's Chromium unless a
// profile lets it make namespaces; if the window did not notice, the tab
// would never open, and where nothing blocks it, offering a password prompt
// would be asking for root for nothing.
func TestTheBrowserIsOfferedTheSandboxWhereUbuntuBlocksIt(t *testing.T) {
	profile := sandboxSeams(t, "1")
	t.Setenv("APPDIR", "/tmp/.mount_tend-dAb12Cd")
	if !SandboxBlocked(KindAppImage) {
		t.Fatal("an AppImage, restricted namespaces, no profile: not called blocked")
	}
	if SandboxBlocked(KindDeb) {
		t.Fatal("the .deb, which uses Ubuntu's own QtWebEngine, was called blocked")
	}
	if SandboxBlocked(KindNone) {
		t.Fatal("a window built from a checkout was called blocked")
	}
	if err := os.WriteFile(profile, []byte(SandboxProfile("/tmp/.mount_*")), 0o644); err != nil {
		t.Fatal(err)
	}
	if SandboxBlocked(KindAppImage) {
		t.Fatal("blocked with the profile already installed")
	}

	sandboxSeams(t, "0")
	if SandboxBlocked(KindAppImage) {
		t.Fatal("blocked where the kernel's restriction is off")
	}
	sandboxSeams(t, "")
	if SandboxBlocked(KindAppImage) {
		t.Fatal("blocked on a kernel with no such restriction (Ubuntu 22.04, Pop!_OS)")
	}
}

// TestTheProfileGrantsNamespacesToTheWindowAndItsBrowserHelperOnly: the
// profile is written as root and loaded into the kernel; one that attached
// to more than the AppImage's own two programs would hand namespaces, the
// thing Ubuntu restricts, to whatever else matched.
func TestTheProfileGrantsNamespacesToTheWindowAndItsBrowserHelperOnly(t *testing.T) {
	text := SandboxProfile("/tmp/.mount_*")
	var attached []string
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[0] == "profile" {
			attached = append(attached, f[2])
		}
	}
	want := []string{"/tmp/.mount_*/usr/libexec/QtWebEngineProcess", "/tmp/.mount_*/usr/bin/tend-desktop"}
	if strings.Join(attached, " ") != strings.Join(want, " ") {
		t.Fatalf("profiles attach to %q, want %q\n%s", attached, want, text)
	}
	if n := strings.Count(text, "userns,"); n != len(want) {
		t.Fatalf("userns granted %d times, want once per profile:\n%s", n, text)
	}
	if strings.Contains(text, "/**") || strings.Contains(text, "capability") {
		t.Fatalf("the profile grants more than namespaces:\n%s", text)
	}
	if !strings.HasPrefix(text, "abi <abi/4.0>,\ninclude <tunables/global>\n") {
		t.Fatalf("the profile does not start with the abi and tunables:\n%s", text)
	}
}

// TestTheMountIsNamedWhateverTheFileIsCalled: the runtime names its mount
// after the first letters of the name the AppImage was started by, so a
// profile naming "tend-d" stops matching the day someone renames the file,
// and the browser crashes again with the profile installed.
func TestTheMountIsNamedWhateverTheFileIsCalled(t *testing.T) {
	cases := map[string]string{
		"/tmp/.mount_tend-dAb12Cd":             "/tmp/.mount_*",
		"/tmp/.mount_TendAp9x8y7z":             "/tmp/.mount_*",
		"/home/me/tmp/.mount_tend-dQwErTy":     "/home/me/tmp/.mount_*",
		"/tmp/appimage_extracted_0123456789ab": "/tmp/appimage_extracted_0123456789ab",
	}
	for appDir, want := range cases {
		got, err := mountGlob(appDir)
		if err != nil || got != want {
			t.Errorf("mountGlob(%q) = %q, %v; want %q", appDir, got, err, want)
		}
	}
	for _, bad := range []string{"/tmp/my dir/.mount_tend-dX", "/tmp/a,b/.mount_x", "/tmp/{x}/.mount_y", "relative/.mount_z", "/tmp/\"/.mount_q"} {
		if got, err := mountGlob(bad); err == nil {
			t.Errorf("mountGlob(%q) = %q: a path AppArmor would read as more than itself was accepted", bad, got)
		}
	}
}

// TestAllowingTheBrowserAsksForThePasswordOnce: one pkexec, which writes
// the profile to exactly its place and loads it; two would ask the password
// twice, a script built from paths would let a path run as root, and a file
// of the user's handed to root could be swapped for a link to another while
// the password dialog is open, so the profile goes on pkexec's stdin.
func TestAllowingTheBrowserAsksForThePasswordOnce(t *testing.T) {
	profile := sandboxSeams(t, "1")
	t.Setenv("APPDIR", "/tmp/.mount_tend-dAb12Cd")
	f := useFakeRunner(t, nil)
	s := &Session{sandbox: &SandboxState{Blocked: true}}
	if err := s.AllowSandbox(); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("ran %d commands, want one pkexec: %q", len(f.calls), f.calls)
	}
	c := f.calls[0]
	want := []string{"pkexec", "/bin/sh", "-c", sandboxScript, "sh", profile}
	if strings.Join(c, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("ran %q, want %q", c, want)
	}
	if strings.Contains(sandboxScript, profile) || !strings.Contains(sandboxScript, `apparmor_parser -r "$1"`) {
		t.Fatalf("the script must take the path as an argument and load the profile:\n%s", sandboxScript)
	}
	if f.stdins[0] != SandboxProfile("/tmp/.mount_*") {
		t.Fatalf("the profile given to pkexec on stdin:\n%s\nwant:\n%s", f.stdins[0], SandboxProfile("/tmp/.mount_*"))
	}
	if st := s.sandboxStateLocked(); st != nil {
		t.Fatalf("still offered after the profile was loaded: %+v", st)
	}
}

// TestAStaleProfileStillCountsAsBlocked: a profile written for another
// mount (TMPDIR changed, or an extract-and-run directory, whose name
// changes with each release) is a file that exists and matches nothing; if
// its presence were enough, the window would start Chromium and crash with
// no offer to fix it.
func TestAStaleProfileStillCountsAsBlocked(t *testing.T) {
	profile := sandboxSeams(t, "1")
	t.Setenv("APPDIR", "/tmp/.mount_tend-dAb12Cd")
	if err := os.WriteFile(profile, []byte(SandboxProfile("/var/tmp/.mount_*")), 0o644); err != nil {
		t.Fatal(err)
	}
	if !SandboxBlocked(KindAppImage) {
		t.Fatal("a profile for another mount was taken for this one's")
	}
	if err := os.WriteFile(profile, []byte(SandboxProfile("/tmp/.mount_*")), 0o644); err != nil {
		t.Fatal(err)
	}
	if SandboxBlocked(KindAppImage) {
		t.Fatal("blocked with this mount's profile installed")
	}
}

// TestTheScriptLeavesNoProfileTheParserRefused runs the script pkexec runs,
// as this user on a temp path, with apparmor_parser stood in for: a profile
// the parser refuses must not stay in /etc/apparmor.d, where it would be
// taken for installed (and loaded at every boot); one it accepts must be
// there whole, readable by all, with nothing left beside it.
func TestTheScriptLeavesNoProfileTheParserRefused(t *testing.T) {
	bin := t.TempDir()
	parser := filepath.Join(bin, "apparmor_parser")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	target := filepath.Join(dir, "tend-desktop-webengine")
	text := SandboxProfile("/tmp/.mount_*")

	if err := os.WriteFile(parser, []byte("#!/bin/sh\necho refused >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := runCommandInput([]byte(text), "/bin/sh", "-c", sandboxScript, "sh", target)
	if err == nil || pkexecRefused(err) {
		t.Fatalf("a refused profile: error %v, want a failure that is not a refused password", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Fatalf("a profile the parser refused was left: %q", left)
	}

	if err := os.WriteFile(parser, []byte("#!/bin/sh\n[ \"$1\" = -r ] && [ -f \"$2\" ] || exit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runCommandInput([]byte(text), "/bin/sh", "-c", sandboxScript, "sh", target); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(target)
	if err != nil || string(b) != text {
		t.Fatalf("the installed profile: %q, %v", b, err)
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o644 {
		t.Fatalf("the profile is %v, want 0644", info.Mode().Perm())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Fatalf("files left beside the profile: %q", left)
	}
}

// TestARefusedPasswordKeepsTheTabClosed: pkexec exits 126 when the dialog
// is dismissed and 127 when the password is wrong; the window must say it
// was not allowed and keep offering, not open a tab that would crash.
func TestARefusedPasswordKeepsTheTabClosed(t *testing.T) {
	sandboxSeams(t, "1")
	t.Setenv("APPDIR", "/tmp/.mount_tend-dAb12Cd")
	for _, code := range []int{126, 127} {
		useFakeRunner(t, func(string, ...string) error { return exitStatus(code) })
		s := &Session{sandbox: &SandboxState{Blocked: true}}
		if err := s.AllowSandbox(); err == nil {
			t.Fatalf("exit %d: no error", code)
		}
		st := s.sandboxStateLocked()
		if st == nil || !st.Blocked || st.Busy || st.Error != "Not allowed" {
			t.Fatalf("exit %d: state %+v, want blocked with \"Not allowed\"", code, st)
		}
	}
	useFakeRunner(t, func(string, ...string) error { return errors.New("pkexec: not found") })
	s := &Session{sandbox: &SandboxState{Blocked: true}}
	if err := s.AllowSandbox(); err == nil {
		t.Fatal("a failure that is not a refusal was not reported")
	}
	if st := s.sandboxStateLocked(); st == nil || !st.Blocked || st.Error == "" || st.Error == "Not allowed" {
		t.Fatalf("another failure: state %+v, want blocked with what failed", st)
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
