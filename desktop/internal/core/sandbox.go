package core

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The browser's sandbox on Ubuntu 24.04 and newer (design §1b, as revised
// after the security review).
//
// Chromium's sandbox, QtWebEngine's, is built from unprivileged user
// namespaces, and Ubuntu 24.04 lets a program make one only when an
// AppArmor profile names it. Nothing names a program in an AppImage's
// mount, so the AppImage's browser tab would crash the window's Chromium.
// The owner's choice: ask for the password once, keep the sandbox on.
//
// The first version attached its profile to the mount, `/tmp/.mount_*`,
// and the review found two holes in it: /tmp is world-writable, so any
// local program could make a matching path and get namespaces, undoing the
// restriction for everyone; and the window, being Chromium's browser
// process, needs the profile itself, so the server and every pane it
// started inherited it. So "Allow the browser" now copies the AppImage to
// /opt/tend-desktop, root's, where nobody else can make a path, and the
// profile names only the two programs there; the AppImage re-executes that
// copy when it starts (RunFromSandboxCopy), and the copy starts servers
// through the user's systemd, whose child they are, not the window's
// (connect.go).

// SandboxState is the offer the window makes while the sandbox is blocked:
// Update when the copy in /opt is another version's (the AppImage was
// updated), Busy while pkexec waits for the password, Error what went
// wrong the last time ("Not allowed" when the password was refused).
type SandboxState struct {
	Blocked bool   `json:"blocked"`
	Update  bool   `json:"update,omitempty"`
	Busy    bool   `json:"busy,omitempty"`
	Error   string `json:"error,omitempty"`
}

// restrictFile is the kernel's switch for Ubuntu's restriction; it does not
// exist on kernels without it (Ubuntu 22.04, Pop!_OS). profilePath is where
// the profile is installed. Both are variables for the tests, as optDir
// (install.go) is.
var (
	restrictFile = "/proc/sys/kernel/apparmor_restrict_unprivileged_userns"
	profilePath  = "/etc/apparmor.d/tend-desktop-webengine"
)

// optBinary is the window in the copy, the program the profile names and
// the AppImage re-executes.
func optBinary() string { return filepath.Join(optDir, "usr", "bin", "tend-desktop") }

// SandboxProfile is the profile's text. It names two programs, both in the
// copy in /opt, root-owned paths nobody else can create: the window, which
// is Chromium's browser process and makes the zygote's namespace, and the
// helper, QtWebEngineProcess. Ubuntu's own profiles for QtWebEngine
// programs (plasmashell, digikam) grant the namespace to the program, not
// to the helper alone.
//
// flags=(unconfined) is Ubuntu's form for these profiles (its chrome,
// plasmashell and the rest): the programs are confined no more than they
// were, and gain only `userns`, the right to make a namespace.
func SandboxProfile() string {
	return "abi <abi/4.0>,\n" +
		"include <tunables/global>\n" +
		"\n" +
		"# Written by tend-desktop when its browser tab was allowed (\"Allow the\n" +
		"# browser\"): Chromium's sandbox needs user namespaces, which Ubuntu\n" +
		"# grants only through a profile. Removing this file turns it off again.\n" +
		"profile tend-desktop-webengine " + optDir + "/usr/libexec/QtWebEngineProcess flags=(unconfined) {\n" +
		"  userns,\n" +
		"  include if exists <local/tend-desktop-webengine>\n" +
		"}\n" +
		"\n" +
		"profile tend-desktop " + optDir + "/usr/bin/tend-desktop flags=(unconfined) {\n" +
		"  userns,\n" +
		"  include if exists <local/tend-desktop>\n" +
		"}\n"
}

// sandboxCheck says, for the window at self, what to do about the sandbox:
// nothing (offer nil, runFrom ""), offer to allow it (or to update the
// copy), or run from the copy in /opt (runFrom, its window).
//
// Only an AppImage's window, or its copy, is concerned (the .deb uses
// Ubuntu's own QtWebEngine, which Ubuntu's profiles cover), and only where
// the kernel restricts namespaces. The installed profile is compared with
// the one this build writes, not only found: one an older build wrote, or
// one left by hand, matches nothing of ours, and taking it for installed
// would start Chromium to crash with no offer to fix it. A profile that
// cannot be read (AppArmor's are 0644, so it is unusual) is taken for
// current: the window cannot tell, and asking for root would be asking
// blind.
func sandboxCheck(self string) (offer *SandboxState, runFrom string) {
	inCopy := InSandboxCopy(self)
	if !inCopy && !InAppImage(self) {
		return nil, ""
	}
	b, err := os.ReadFile(restrictFile)
	if err != nil || strings.TrimSpace(string(b)) != "1" {
		return nil, ""
	}
	current := true
	if have, err := os.ReadFile(profilePath); err == nil {
		current = string(have) == SandboxProfile()
	} else if errors.Is(err, os.ErrNotExist) {
		current = false
	}
	if inCopy {
		if current {
			return nil, ""
		}
		return &SandboxState{Blocked: true}, ""
	}
	version := ""
	if v, err := os.ReadFile(filepath.Join(optDir, "VERSION")); err == nil {
		version = strings.TrimSpace(string(v))
	}
	if current && version == Version {
		if info, err := os.Stat(optBinary()); err == nil && info.Mode().IsRegular() {
			return nil, optBinary()
		}
	}
	return &SandboxState{Blocked: true, Update: version != "" && version != Version}, ""
}

// sandboxOffer is the offer for the window's state. A window that should
// have become the copy in /opt and is still here (the exec failed) is
// blocked, saying so: its own Chromium is the one that would crash.
func sandboxOffer(self string) *SandboxState {
	offer, runFrom := sandboxCheck(self)
	if runFrom != "" {
		return &SandboxState{Blocked: true, Error: "the browser's copy in " + optDir + " did not start"}
	}
	return offer
}

// RunFromSandboxCopy re-executes the window from the copy in /opt, with
// the same arguments and environment, when it is an AppImage's on a system
// that restricts namespaces and the copy is this version's with the
// profile current: only there may the browser make its sandbox. It returns
// only when the window stays where it is: nothing to do, or the exec
// failed (the error), in which case the browser tab says so.
func RunFromSandboxCopy(args []string) error {
	self, err := os.Executable()
	if err != nil {
		return nil
	}
	if _, runFrom := sandboxCheck(self); runFrom != "" {
		return execSelf(runFrom, copyArgs(runFrom, args))
	}
	return nil
}

// copyArgs is args for the window re-executed at path: the same, but for
// argv[0], which names the program that runs, as a shell would.
func copyArgs(path string, args []string) []string {
	out := append([]string{path}, args...)
	if len(args) > 0 {
		out = append(out[:1], args[1:]...)
	}
	return out
}

// withoutURL is args less any -url flag and its value (-url x, -url=x, and
// the same with two dashes). The page is one the window opened once: a
// window that became its copy to open it was given it again by
// becomeSandboxCopy, and every restart after (an update's, the next
// becoming) reused those arguments, so each reopened that page.
func withoutURL(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if i > 0 && (a == "-url" || a == "--url") {
			i++ // and its value
			continue
		}
		if i > 0 && (strings.HasPrefix(a, "-url=") || strings.HasPrefix(a, "--url=")) {
			continue
		}
		out = append(out, a)
		if i > 0 && a == "--" {
			// After --, nothing is a flag.
			out = append(out, args[i+1:]...)
			break
		}
	}
	return out
}

// sandboxScript is what pkexec runs as root, with the copy's directory
// ($1), this build's version ($2) and the profile's path ($3) as its
// arguments and the AppImage's tree on stdin, as a tar the window writes
// (sandboxTree).
//
// The tree comes on stdin because root cannot read the mount: the AppImage
// runtime mounts its FUSE file system for the user alone, without
// allow_other, and root is refused too. A stream also leaves nothing of
// the user's for root to read by path, which another process of the user
// could swap for a link while the password dialog is open (the first
// version's temp file). What the stream may hold is checked before it is
// used: tar unpacks one level down in a fresh directory beside the copy,
// $N/t inside $N, and $N is 0700 throughout, so no one else can reach what
// tar makes there (a device node, from a stream another process of the
// user's substituted through /proc/<pid>/fd) before the check removes it.
// One level down because a "./" member sets the mode of the directory tar
// unpacks into as tar finishes, and no member can name the one above it
// (GNU tar refuses ".."). The tree is owned by no one it names (--no-same-owner) and with the
// umask's permissions; GNU tar has no switch to refuse special files, so
// they are refused after it, in that closed directory: anything
// that is not a file, a directory or a link is refused (a device node, a
// fifo), and so is a link whose target, resolved, leaves the tree. While
// it unpacks, GNU tar itself keeps a later member from being written
// through such a link: one that is absolute or climbs with ".." is made a
// placeholder file until the end. Then
// the tree is root's (chown -h, so links are changed, not followed), no
// one else's to write, with no set-id bit, and is renamed over the old
// copy, so a failure leaves the old one whole: when the new tree cannot be
// moved into place once the old has been moved aside, the old is moved
// back. The old copy is then removed. A window still running it keeps the
// files it has open, but what it opens later by path (a QtWebEngineProcess
// it starts, a plugin it loads) is the new copy's, another version's: such
// a window is to be reopened (docs/DESKTOP.md says so). The whole run holds a lock beside the copy (flock): a second
// run's removal and unpacking of the new directory, between this one's
// check and its rename, would put an unchecked tree in /opt. The lock is
// 0600 (an older one is made so), since flock works on a read-only
// descriptor and anyone who could open it could hold it forever; and it is
// waited on for sandboxLockWait seconds, then the script says why, rather
// than leave the window waiting after the password.
//
// The profile is this script's own text, a quoted here-document: it is a
// constant of the build, not anything read. It is written beside its place
// and renamed, then loaded; a profile the parser refuses is removed, or it
// would be taken for installed at the next start and the browser would
// crash with nothing offered.
//
// The script is a constant and the paths are arguments, never part of its
// text, so nothing in a path can become a command.
func sandboxScript() string {
	return `set -u
umask 022
O=$1 V=$2 P=$3
N=$O.new
T=$N/t
mkdir -p -- "$(dirname -- "$O")" || exit 1
umask 077
exec 9>>"$O.lock" || exit 1
umask 022
chmod 0600 -- "$O.lock" || exit 1
flock -w ` + strconv.Itoa(sandboxLockWait) + ` 9 || { echo "another installation of the browser's copy holds $O.lock; try again later" >&2; exit 1; }
fail() { rm -rf -- "$N"; exit 1; }
rm -rf -- "$N" && mkdir -m 0700 -- "$N" && mkdir -m 0700 -- "$T" || fail
tar -x --no-same-owner --no-same-permissions -C "$T" -f - || fail
if [ -n "$(find "$T" ! -type f ! -type d ! -type l -print -quit)" ]; then
  echo "the copy holds something that is not a file, a directory or a link" >&2; fail
fi
R=$(readlink -f -- "$T") || fail
find "$T" -type l -exec sh -c 'r=$1; shift; for l; do t=$(readlink -f -- "$l") || exit 1; case "$t" in "$r"/*) ;; *) echo "a link leaves the copy: $l" >&2; exit 1;; esac; done' sh "$R" {} + || fail
chown -R -h 0:0 -- "$T" && chmod -R u-s,g-s,go-w -- "$T" && chmod 0755 -- "$T" || fail
printf '%s\n' "$V" > "$T/VERSION" || fail
rm -rf -- "$O.old"
if [ -e "$O" ]; then mv -- "$O" "$O.old" || fail; fi
mv -- "$T" "$O" || { if [ -e "$O.old" ]; then mv -- "$O.old" "$O"; fi; fail; }
rm -rf -- "$O.old" "$N"
cat > "$P.new" <<'TEND_PROFILE_END' || { rm -f -- "$P.new"; exit 1; }
` + SandboxProfile() + `TEND_PROFILE_END
mv -f -- "$P.new" "$P" || { rm -f -- "$P.new"; exit 1; }
apparmor_parser -r "$P" || { rm -f -- "$P"; exit 1; }
`
}

// sandboxTree writes the tree at root to w as a tar: files, directories and
// links, by their paths under root. Anything else is refused here, as the
// script refuses it there.
func sandboxTree(w io.Writer, root string) error {
	tw := tar.NewWriter(w)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		link := ""
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			if link, err = os.Readlink(path); err != nil {
				return err
			}
		case info.Mode().IsRegular(), info.IsDir():
		default:
			return fmt.Errorf("%s is not a file, a directory or a link", path)
		}
		hdr, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			hdr.Name += "/"
		}
		hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, "", ""
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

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

// SandboxNote is what the window says once at start when the browser's
// copy in /opt is another version's: after the AppImage updated itself,
// which does not refresh the copy (that takes the password again, a second
// time in one update), until the person asks. "" when there is nothing to
// say.
func (s *Session) SandboxNote() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sandbox == nil || !s.sandbox.Blocked || !s.sandbox.Update {
		return ""
	}
	return "the browser's copy in " + optDir + " is the previous version's: Update the browser's copy, in the palette, brings it up to date"
}

// AllowSandbox copies the AppImage to /opt and installs the browser's
// profile, asking for the password once (pkexec), then, in the AppImage's
// window, becomes the copy, opening url there in a browser tab when one
// was being opened: this process, run from the mount, is one the profile
// does not name, and its browser would still crash. It waits for the
// person, so it runs off the main thread, as every dispatched action does;
// meanwhile the state says Busy.
func (s *Session) AllowSandbox(url string) error {
	s.mu.Lock()
	if s.sandbox == nil || !s.sandbox.Blocked || s.sandbox.Busy {
		s.mu.Unlock()
		return nil
	}
	s.sandbox.Busy, s.sandbox.Error = true, ""
	s.mu.Unlock()
	s.stateChanged()

	err := installSandboxCopy()
	if err == nil {
		err = becomeSandboxCopy(url)
	}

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

// becomeSandboxCopy re-executes the window from the copy just installed:
// the AppImage's, which runs from the mount, and the copy's own too.
// AppArmor labels a process when it execs, so a copy that started while no
// profile named it (the profile removed, as the undo says, and allowed
// again from that window) stays unconfined after the profile is loaded,
// and its Chromium would crash all the same.
func becomeSandboxCopy(url string) error {
	if _, err := os.Executable(); err != nil {
		return nil
	}
	args := copyArgs(optBinary(), withoutURL(os.Args))
	if url != "" {
		args = append(args, "-url", url)
	}
	if err := execSelf(optBinary(), args); err != nil {
		return fmt.Errorf("the browser was allowed, but its copy did not start: %w", err)
	}
	return nil
}

// installSandboxCopy has pkexec copy the AppImage's tree ($APPDIR) to /opt
// and install the profile (sandboxScript), the tree streamed on its stdin.
func installSandboxCopy() error {
	appDir := os.Getenv("APPDIR")
	if appDir == "" {
		return errors.New("the AppImage's runtime did not say where it is mounted ($APPDIR), so there is nothing to copy")
	}
	r, w := io.Pipe()
	go func() { w.CloseWithError(sandboxTree(w, appDir)) }()
	err := runCommandInput(r, "pkexec", "/bin/sh", "-c", sandboxScript(), "sh", optDir, Version, profilePath)
	// A pkexec that stopped early (the password refused) leaves the
	// writer blocked on a pipe nobody reads; closing the reader ends it.
	r.Close()
	return err
}

// sandboxLockWait is how many seconds the script waits for another run's
// lock before it gives up and says so; a variable for the tests.
var sandboxLockWait = 60
