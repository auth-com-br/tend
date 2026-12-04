package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/update"
)

// InstallKind is how this window came to be on the machine, which decides
// whether it can update itself and by what means.
type InstallKind int

const (
	// KindNone is a window built from a checkout or copied by hand: nothing
	// installed it, so nothing here updates it.
	KindNone InstallKind = iota
	// KindDeb is a window dpkg lists as a file of tend-desktop.
	KindDeb
	// KindAppImage is a window running from an AppImage's mount.
	KindAppImage
)

// dpkgInfo is where dpkg keeps each package's file list; a variable so a
// test can point it at a directory of its own.
var dpkgInfo = "/var/lib/dpkg/info"

// InAppImage is whether the window at self is running from an AppImage's
// mount: $APPIMAGE and $APPDIR are set and self, symlinks resolved, is under
// $APPDIR. The variables alone are not enough: the runtime exports them to
// everything it starts, so a tend-desktop started from a pane of a window
// that is an AppImage inherits them, and would take itself for one, copying
// from a mount that may be gone and, later, updating a file that is not its.
func InAppImage(self string) bool {
	appImage, appDir := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	if appImage == "" || appDir == "" || self == "" {
		return false
	}
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		return false
	}
	dir, err := filepath.EvalSymlinks(appDir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, real)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// optDir is where "Allow the browser" copies the AppImage on systems that
// restrict namespaces (sandbox.go); a variable for the tests.
var optDir = "/opt/tend-desktop"

// InSandboxCopy is whether the window at self is the AppImage's copy in
// optDir, which an AppImage window re-executes on a system that restricts
// namespaces (sandbox.go). The copy is the AppImage's still: it runs with
// the environment the AppImage's runtime set ($APPIMAGE, $APPDIR), the
// mount alive for as long as the window runs, since the runtime waits on
// the process the window became.
func InSandboxCopy(self string) bool {
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		return false
	}
	copied, err := filepath.EvalSymlinks(filepath.Join(optDir, "usr", "bin", "tend-desktop"))
	if err != nil {
		return false
	}
	return real == copied
}

// DetectInstall says how the window at self was installed. An AppImage is
// checked first: a window inside its mount is in no dpkg list anyway. The
// AppImage's copy in optDir, started by the AppImage ($APPIMAGE set), is
// the AppImage too: updating means replacing that file, after which the
// copy is offered again.
func DetectInstall(self string) InstallKind {
	if InAppImage(self) || (InSandboxCopy(self) && os.Getenv("APPIMAGE") != "") {
		return KindAppImage
	}
	f, err := os.Open(filepath.Join(dpkgInfo, "tend-desktop.list"))
	if err != nil {
		return KindNone
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if sc.Text() == self {
			return KindDeb
		}
	}
	return KindNone
}

// ToolVersion is the release version a tend binary reports from
// `tend version` ("tend v0.23.0"). ok is false for a development build,
// for a file that is not a tend, and for one that does not answer.
func ToolVersion(path string) (update.Version, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").Output()
	if err != nil {
		return update.Version{}, false
	}
	for _, w := range strings.Fields(string(out)) {
		if v, ok := update.ParseVersion(w); ok {
			return v, true
		}
	}
	return update.Version{}, false
}

// BundledTend makes sure the data directory holds a tend at least as new as
// the one inside the AppImage's mount, and returns the one to use.
//
// The copy is the point: a server started from the mount would run from a
// file that vanishes when the window closes, taking the session's panes'
// footing with it. So the mount's tend is copied to <data>/bin/tend, written
// beside and renamed so a server that is running that file is never handed
// a half-written one.
//
// It is copied only when it is a release newer than what is there, or when
// nothing is there: a user who updated tend by other means keeps the newer
// one (never a downgrade), a data tend that reports no release counts as
// older than one that does, and a development build, which has no order,
// never replaces anything. newer is whether the copy happened, which is
// when a server already running may be behind the tend that now exists.
func BundledTend(mount, data string) (path string, newer bool, err error) {
	src := filepath.Join(mount, "tend")
	dst := filepath.Join(data, "bin", "tend")
	have, haveOK := ToolVersion(dst)
	_, statErr := os.Stat(dst)
	missing := errors.Is(statErr, os.ErrNotExist)
	if !missing {
		if statErr != nil {
			return "", false, statErr
		}
		bundled, ok := ToolVersion(src)
		if !ok || (haveOK && !have.Less(bundled)) {
			return dst, false, nil
		}
	}
	if err := copyExecutable(src, dst); err != nil {
		return "", false, fmt.Errorf("copying tend out of the AppImage: %w", err)
	}
	return dst, true, nil
}

// copyExecutable writes src to dst as an executable, by way of a file
// beside dst that is renamed over it.
//
// The file beside it has a name of its own (CreateTemp), not a fixed one:
// every window start may copy, and two starting together each truncated
// and wrote the same .tend.new, so one renamed into place a file the other
// had just cut short — a tend that did not run, for every server after.
func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(dir, ".tend-*")
	if err != nil {
		return err
	}
	tmp := out.Name()
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		// CreateTemp makes it 0600; the file must be 0755.
		err = os.Chmod(tmp, 0o755)
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// LinkUserTend puts ~/.local/bin/tend at target, so the agents, which call
// tend by name, find the one the window runs. A tend already there that is
// not this link is the user's own and is left alone: linked is false then,
// and the window says which one the agents will use.
func LinkUserTend(target, home string) (linked bool, err error) {
	link := filepath.Join(home, ".local", "bin", "tend")
	if dest, err := os.Readlink(link); err == nil && dest == target {
		return true, nil
	}
	if _, err := os.Lstat(link); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return false, err
	}
	if err := os.Symlink(target, link); err != nil {
		return false, err
	}
	return true, nil
}

// appImageTend is the tend an AppImage's window runs servers with: the copy
// in the data directory, refreshed from the mount, and the user's
// ~/.local/bin/tend linked to it. userTend is the user's own tend when it is
// not that link, for the window to say once that the agents use it.
//
// mount is the AppImage's tree: its mount, or the copy in optDir.
func appImageTend(mount string) (path, userTend string, err error) {
	if mount == "" {
		return "", "", errors.New("APPIMAGE is set but APPDIR is not: the AppImage's runtime did not say where it is mounted")
	}
	data, err := addons.DataDir()
	if err != nil {
		return "", "", err
	}
	path, _, err = BundledTend(filepath.Join(mount, "usr", "bin"), data)
	if err != nil {
		return "", "", err
	}
	if home, herr := os.UserHomeDir(); herr == nil {
		// Failing to link is not failing to start: the window works, only
		// the agents' bare `tend` is not this one.
		if linked, lerr := LinkUserTend(path, home); lerr == nil && !linked {
			userTend = filepath.Join(home, ".local", "bin", "tend")
		}
	}
	return path, userTend, nil
}
