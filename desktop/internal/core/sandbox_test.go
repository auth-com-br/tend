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
	t.Cleanup(func() { restrictFile, profilePath = oldRestrict, oldProfile })
	restrictFile = filepath.Join(dir, "apparmor_restrict_unprivileged_userns")
	profilePath = filepath.Join(dir, "tend-desktop-webengine")
	if restrict != "" {
		if err := os.WriteFile(restrictFile, []byte(restrict+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return profilePath
}

// fakeRunner replaces runCommand for one test. run is what the fake does
// when called; every call is recorded.
type fakeRunner struct {
	calls [][]string
	run   func(name string, args ...string) error
}

func useFakeRunner(t *testing.T, run func(name string, args ...string) error) *fakeRunner {
	t.Helper()
	f := &fakeRunner{run: run}
	old := runCommand
	t.Cleanup(func() { runCommand = old })
	runCommand = func(name string, args ...string) error {
		f.calls = append(f.calls, append([]string{name}, args...))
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
// twice, and a script built from paths would let a path run as root.
func TestAllowingTheBrowserAsksForThePasswordOnce(t *testing.T) {
	profile := sandboxSeams(t, "1")
	t.Setenv("APPDIR", "/tmp/.mount_tend-dAb12Cd")
	var written string
	f := useFakeRunner(t, func(name string, args ...string) error {
		// The file the script copies from, read while it exists.
		if len(args) == 6 {
			b, err := os.ReadFile(args[4])
			if err != nil {
				t.Errorf("the profile to copy is not there when pkexec runs: %v", err)
			}
			written = string(b)
		}
		return nil
	})
	s := &Session{sandbox: &SandboxState{Blocked: true}}
	if err := s.AllowSandbox(); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("ran %d commands, want one pkexec: %q", len(f.calls), f.calls)
	}
	c := f.calls[0]
	if c[0] != "pkexec" || len(c) != 7 || c[1] != "/bin/sh" || c[2] != "-c" || c[3] != sandboxScript || c[4] != "sh" || c[6] != profile {
		t.Fatalf("ran %q, want pkexec /bin/sh -c <script> sh <temp> %s", c, profile)
	}
	if strings.Contains(sandboxScript, profile) || !strings.Contains(sandboxScript, `apparmor_parser -r "$2"`) || !strings.Contains(sandboxScript, `"$1" "$2"`) {
		t.Fatalf("the script must take its paths as arguments and load the profile:\n%s", sandboxScript)
	}
	if written != SandboxProfile("/tmp/.mount_*") {
		t.Fatalf("the profile given to pkexec:\n%s\nwant:\n%s", written, SandboxProfile("/tmp/.mount_*"))
	}
	if _, err := os.Stat(c[5]); !os.IsNotExist(err) {
		t.Fatalf("the temp profile %s was left behind: %v", c[5], err)
	}
	if st := s.sandboxStateLocked(); st != nil {
		t.Fatalf("still offered after the profile was loaded: %+v", st)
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
