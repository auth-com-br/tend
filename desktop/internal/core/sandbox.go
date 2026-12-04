package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The browser's sandbox on Ubuntu 24.04 and newer (design §1b).
//
// Chromium's sandbox, QtWebEngine's, is built from unprivileged user
// namespaces, and Ubuntu 24.04 lets a program make one only when an
// AppArmor profile says it may. Ubuntu ships such profiles for the
// programs it installs — its own QtWebEngine programs among them — but none
// can name a program inside an AppImage's mount, so the AppImage's browser
// tab would crash the window's Chromium the moment it started. The owner's
// choice, of three: ask for the password once and install one profile that
// grants namespaces to the AppImage's own two programs, keeping the sandbox
// on. Turning the sandbox off was rejected: the tabs are signed in as the
// person, and a page exploiting a Chromium bug would reach their accounts.

// SandboxState is the offer the window makes while the sandbox is blocked:
// Busy while pkexec waits for the password, Error what went wrong the last
// time ("Not allowed" when the password was refused).
type SandboxState struct {
	Blocked bool   `json:"blocked"`
	Busy    bool   `json:"busy,omitempty"`
	Error   string `json:"error,omitempty"`
}

// restrictFile is the kernel's switch for Ubuntu's restriction; it does not
// exist on kernels without it (Ubuntu 22.04, Pop!_OS). profilePath is where
// the profile is installed. Both are variables for the tests.
var (
	restrictFile = "/proc/sys/kernel/apparmor_restrict_unprivileged_userns"
	profilePath  = "/etc/apparmor.d/tend-desktop-webengine"
)

// SandboxBlocked is whether a window installed as kind would find its
// browser's sandbox refused: it is an AppImage (the .deb uses Ubuntu's own
// QtWebEngine, which Ubuntu's profiles cover), the kernel restricts
// namespaces, and the profile for this mount is not installed. AppArmor
// loads the profiles in /etc/apparmor.d at boot, so one there is in force.
//
// The installed file is compared with the one this mount needs, not only
// found: a profile written for another mount — TMPDIR changed since, or an
// extract-and-run directory, whose name changes with each release — exists
// and matches nothing, and taking it for installed would start Chromium to
// crash with no offer to fix it. A file that cannot be read (AppArmor's are
// 0644, so it is unusual) is taken for installed: the window cannot tell,
// and asking for root to rewrite it would be asking blind.
func SandboxBlocked(kind InstallKind) bool {
	if kind != KindAppImage {
		return false
	}
	b, err := os.ReadFile(restrictFile)
	if err != nil || strings.TrimSpace(string(b)) != "1" {
		return false
	}
	have, err := os.ReadFile(profilePath)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	mount, err := mountGlob(os.Getenv("APPDIR"))
	if err != nil {
		// No profile can name this mount: blocked, so the tab says why
		// (AllowSandbox's error) instead of crashing.
		return true
	}
	return string(have) != SandboxProfile(mount)
}

// SandboxProfile is the profile's text for an AppImage mounted at mount, an
// AppArmor glob (mountGlob). It names two programs, both inside the mount
// and both the AppImage's: the window, which is Chromium's browser process
// and makes the zygote's namespace when it starts the helper, and the
// helper, QtWebEngineProcess. Ubuntu's own profiles for QtWebEngine
// programs (plasmashell, digikam) grant the namespace to the program
// itself, not to the helper alone, which is why the window is named too.
//
// flags=(unconfined) is Ubuntu's form for these profiles (its chrome,
// plasmashell and the rest): the programs are confined no more than they
// were, and gain only `userns`, the right to make a namespace.
func SandboxProfile(mount string) string {
	return "abi <abi/4.0>,\n" +
		"include <tunables/global>\n" +
		"\n" +
		"# Written by tend-desktop when its browser tab was allowed (\"Allow the\n" +
		"# browser\"): Chromium's sandbox needs user namespaces, which Ubuntu\n" +
		"# grants only through a profile. Removing this file turns it off again.\n" +
		"profile tend-desktop-webengine " + mount + "/usr/libexec/QtWebEngineProcess flags=(unconfined) {\n" +
		"  userns,\n" +
		"  include if exists <local/tend-desktop-webengine>\n" +
		"}\n" +
		"\n" +
		"profile tend-desktop " + mount + "/usr/bin/tend-desktop flags=(unconfined) {\n" +
		"  userns,\n" +
		"  include if exists <local/tend-desktop>\n" +
		"}\n"
}

// mountGlob is the AppArmor glob that matches the mount at appDir every
// time the AppImage runs. The runtime mounts at $TMPDIR (else /tmp)
// /.mount_ + up to six letters of the name the file was started by + six
// random ones, so the random part must be a glob, and so must the name's:
// a profile naming "tend-d" would stop matching the day the file is
// renamed, and the browser would crash with its profile installed, the
// window no longer offering to fix it. A mount that is not the runtime's
// (--appimage-extract-and-run's appimage_extracted_<hash>, the same every
// time) is named as it is.
//
// A path with anything AppArmor would read as more than a path — a space,
// a glob or quote character, a comma — is refused rather than escaped: a
// profile is loaded as root, and the window's mount never has one unless
// TMPDIR is unusual.
func mountGlob(appDir string) (string, error) {
	if !filepath.IsAbs(appDir) {
		return "", fmt.Errorf("the AppImage's mount %q is not an absolute path", appDir)
	}
	if real, err := filepath.EvalSymlinks(appDir); err == nil {
		appDir = real
	}
	parent, base := filepath.Dir(filepath.Clean(appDir)), filepath.Base(appDir)
	for _, r := range parent + "/" + base {
		ok := r == '/' || r == '.' || r == '_' || r == '-' || r == '+' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !ok {
			return "", fmt.Errorf("the AppImage is mounted at %s, a path the browser's profile cannot name (set TMPDIR to a plain directory)", appDir)
		}
	}
	if strings.HasPrefix(base, ".mount_") {
		base = ".mount_*"
	}
	if parent == "/" {
		return "/" + base, nil
	}
	return parent + "/" + base, nil
}

// sandboxScript is what pkexec runs as root: write the profile, read from
// stdin, beside its place ($1) and rename it there, readable by all as
// AppArmor's are, then load it. A profile the parser refuses is removed:
// left, it would be taken for installed at the next start (SandboxBlocked)
// and the browser would crash with nothing offered. It is a constant and
// the path is its argument, never part of its text, so nothing in a path
// can become a command; and the profile comes on stdin, not as a file of
// the user's that root reads, which another process of theirs could swap
// for a link while the password dialog is open.
const sandboxScript = `umask 022; cat > "$1.new" && mv -f "$1.new" "$1" || { rm -f "$1.new"; exit 1; }; apparmor_parser -r "$1" || { rm -f "$1"; exit 1; }`

// errSandboxRefused is AllowSandbox's error when the password was not
// given; the status line says it, as the tab does.
var errSandboxRefused = errors.New("the browser was not allowed: the password was not given")

// sandboxStateLocked is the offer for the state, nil once there is none.
// The caller holds the lock.
func (s *Session) sandboxStateLocked() *SandboxState {
	if s.sandbox == nil || !s.sandbox.Blocked {
		return nil
	}
	st := *s.sandbox
	return &st
}

// AllowSandbox installs the browser's profile and loads it, asking for the
// password once (pkexec). It waits for the person, so it runs off the main
// thread, as every dispatched action does; meanwhile the state says Busy.
func (s *Session) AllowSandbox() error {
	s.mu.Lock()
	if s.sandbox == nil || !s.sandbox.Blocked {
		s.mu.Unlock()
		return nil
	}
	if s.sandbox.Busy {
		s.mu.Unlock()
		return nil
	}
	s.sandbox.Busy, s.sandbox.Error = true, ""
	s.mu.Unlock()
	s.stateChanged()

	err := installSandboxProfile()

	s.mu.Lock()
	switch {
	case err == nil:
		s.sandbox = nil
	case pkexecRefused(err):
		s.sandbox.Busy, s.sandbox.Error = false, "Not allowed"
		err = errSandboxRefused
	default:
		s.sandbox.Busy, s.sandbox.Error = false, err.Error()
	}
	s.mu.Unlock()
	s.stateChanged()
	return err
}

// installSandboxProfile has pkexec write the profile for this AppImage's
// mount to its place and load it, the profile on its stdin.
func installSandboxProfile() error {
	mount, err := mountGlob(os.Getenv("APPDIR"))
	if err != nil {
		return err
	}
	return runCommandInput([]byte(SandboxProfile(mount)), "pkexec", "/bin/sh", "-c", sandboxScript, "sh", profilePath)
}
