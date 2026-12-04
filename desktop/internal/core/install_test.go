package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/auth-com-br/tend/internal/update"
)

// fakeTend writes a shell script that answers `version` like a tend would.
func fakeTend(t *testing.T, path, says string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n[ \"$1\" = version ] && echo '" + says + "'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestTheAppImagesTendIsCopiedOutWhenNewer: the server must run from a file
// that outlives the AppImage's mount, so the mount's tend is copied to the
// data directory when it is newer, and a newer one already there is never
// replaced by an older one. If it regresses, a session's server dies with
// the window, or an update is undone by the next start.
func TestTheAppImagesTendIsCopiedOutWhenNewer(t *testing.T) {
	mount, data := t.TempDir(), t.TempDir()
	fakeTend(t, filepath.Join(mount, "tend"), "tend v0.23.0")
	want := filepath.Join(data, "bin", "tend")

	path, newer, err := BundledTend(mount, data)
	if err != nil || path != want || !newer {
		t.Fatalf("first start: path %q newer %v err %v", path, newer, err)
	}
	info, err := os.Stat(want)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("the copy is %v, %v; want mode 0755", info, err)
	}
	if _, err := os.Stat(filepath.Join(data, "bin", ".tend.new")); err == nil {
		t.Error("the file written beside was left behind")
	}
	if path, newer, _ = BundledTend(mount, data); path != want || newer {
		t.Errorf("same version again: path %q newer %v; want no copy", path, newer)
	}

	fakeTend(t, want, "tend v0.24.0")
	before, _ := os.ReadFile(want)
	path, newer, err = BundledTend(mount, data)
	after, _ := os.ReadFile(want)
	if err != nil || path != want || newer || string(before) != string(after) {
		t.Errorf("a newer tend in the data dir was touched: path %q newer %v err %v", path, newer, err)
	}

	fakeTend(t, want, "tend development build")
	if _, newer, _ = BundledTend(mount, data); !newer {
		t.Error("a data tend that reports no release was not replaced by one that does")
	}

	fakeTend(t, filepath.Join(mount, "tend"), "tend development build")
	fakeTend(t, want, "tend v0.1.0")
	if _, newer, _ = BundledTend(mount, data); newer {
		t.Error("a development build replaced a release")
	}
}

// TestTheUsersOwnTendIsLeftAlone: an agent calls `tend` by name, and a tend
// the user put on ~/.local/bin is theirs. If it regresses, the window
// overwrites a binary it did not install.
func TestTheUsersOwnTendIsLeftAlone(t *testing.T) {
	home, target := t.TempDir(), "/data/bin/tend"
	link := filepath.Join(home, ".local", "bin", "tend")

	if linked, err := LinkUserTend(target, home); err != nil || !linked {
		t.Fatalf("no tend there: linked %v err %v", linked, err)
	}
	if dest, err := os.Readlink(link); err != nil || dest != target {
		t.Fatalf("the link is %q, %v", dest, err)
	}
	if linked, _ := LinkUserTend(target, home); !linked {
		t.Error("an existing link to the target was not recognised as the link")
	}

	os.Remove(link)
	if err := os.WriteFile(link, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if linked, err := LinkUserTend(target, home); err != nil || linked {
		t.Errorf("a regular file: linked %v err %v", linked, err)
	}
	if b, _ := os.ReadFile(link); string(b) != "mine" {
		t.Errorf("the user's file was changed to %q", b)
	}
}

// TestTheInstallIsKnownByHowItWasMade: the window offers an update by the
// means that installed it, so mistaking one install for another offers the
// wrong update or none.
func TestTheInstallIsKnownByHowItWasMade(t *testing.T) {
	self := "/usr/bin/tend-desktop"
	info := t.TempDir()
	old := dpkgInfo
	dpkgInfo = info
	defer func() { dpkgInfo = old }()
	t.Setenv("APPIMAGE", "")

	if k := DetectInstall(self); k != KindNone {
		t.Errorf("no dpkg list: %v, want KindNone", k)
	}
	if err := os.WriteFile(filepath.Join(info, "tend-desktop.list"), []byte("/usr\n"+self+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if k := DetectInstall(self); k != KindDeb {
		t.Errorf("listed by dpkg: %v, want KindDeb", k)
	}
	if k := DetectInstall("/home/me/tend-desktop"); k != KindNone {
		t.Errorf("a file dpkg does not list: %v, want KindNone", k)
	}
	mount := t.TempDir()
	inside := filepath.Join(mount, "usr", "bin", "tend-desktop")
	fakeTend(t, inside, "x")
	t.Setenv("APPIMAGE", "/home/me/tend.AppImage")
	t.Setenv("APPDIR", mount)
	if k := DetectInstall(inside); k != KindAppImage {
		t.Errorf("inside the mount: %v, want KindAppImage", k)
	}
	if k := DetectInstall("/home/me/tend-desktop"); k != KindNone {
		t.Errorf("the variables inherited by a window outside the mount: %v, want KindNone", k)
	}
	link := filepath.Join(t.TempDir(), "tend-desktop")
	if err := os.Symlink(inside, link); err != nil {
		t.Fatal(err)
	}
	if k := DetectInstall(link); k != KindAppImage {
		t.Errorf("a link into the mount: %v, want KindAppImage", k)
	}
}

// TestAServerOlderThanTheBundledTendIsOffered: the palette offers the
// restart only when a release server is behind the tend this window carries.
// If it regresses, the entry is offered with nothing to restart to, or a
// stale server is never offered the update.
func TestAServerOlderThanTheBundledTendIsOffered(t *testing.T) {
	v := update.Version{Major: 0, Minor: 23, Patch: 0}
	for _, c := range []struct {
		name, build string
		bundled     *update.Version
		want        bool
	}{
		{"an older release", "v0.22.0", &v, true},
		{"the same release", "v0.23.0", &v, false},
		{"a newer release", "v0.24.1", &v, false},
		{"a development server", "v0.22.0-6-g9b5b181-dirty", &v, false},
		{"a server that says nothing", "", &v, false},
		{"no bundled tend", "v0.22.0", nil, false},
	} {
		if got := olderThan(c.build, c.bundled); got != c.want {
			t.Errorf("%s: olderThan(%q) = %v, want %v", c.name, c.build, got, c.want)
		}
	}
}

// TestTheAppImagesWindowRunsTheCopyInTheDataDir: with the AppImage's
// variables and the window inside the mount, tend is the data directory's
// copy and the user's own ~/.local/bin/tend is named. If it regresses the
// server runs from the mount, or the user is not told which tend the agents
// call.
func TestTheAppImagesWindowRunsTheCopyInTheDataDir(t *testing.T) {
	mount, data, home := t.TempDir(), t.TempDir(), t.TempDir()
	fakeTend(t, filepath.Join(mount, "usr", "bin", "tend"), "tend v0.23.0")
	t.Setenv("APPDIR", mount)
	t.Setenv("TEND_DATA_DIR", data)
	t.Setenv("HOME", home)

	path, user, err := appImageTend(os.Getenv("APPDIR"))
	if err != nil || path != filepath.Join(data, "bin", "tend") || user != "" {
		t.Fatalf("first start: %q, %q, %v", path, user, err)
	}
	if dest, _ := os.Readlink(filepath.Join(home, ".local", "bin", "tend")); dest != path {
		t.Errorf("~/.local/bin/tend -> %q, want %q", dest, path)
	}

	own := filepath.Join(home, ".local", "bin", "tend")
	os.Remove(own)
	if err := os.WriteFile(own, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, user, err = appImageTend(os.Getenv("APPDIR")); err != nil || user != own {
		t.Errorf("the user's own tend: %q, %v; want it named", user, err)
	}

	// FindTendNoted takes this branch only from inside the mount; the test
	// binary is outside it, so it must not.
	t.Setenv("APPIMAGE", "/x/tend.AppImage")
	if p, _, _ := FindTendNoted(""); strings.HasPrefix(p, data) {
		t.Errorf("a process outside the mount took the AppImage's tend %q", p)
	}
}

// TestTheServerDoesNotInheritTheAppImagesRuntime: the server's environment
// is every pane's, and APPIMAGE there makes a tend-desktop started from a
// pane think it is an AppImage. If it regresses, that window copies from a
// mount that may be gone.
func TestTheServerDoesNotInheritTheAppImagesRuntime(t *testing.T) {
	in := []string{
		"HOME=/h", "APPIMAGE=/x/t.AppImage", "APPDIR=/tmp/.mount_t", "ARGV0=tend-desktop", "OWD=/w",
		"LD_LIBRARY_PATH=/tmp/.mount_t/usr/lib:/opt/lib", "QT_PLUGIN_PATH=/tmp/.mount_t/usr/plugins",
		"PATH=/tmp/.mount_t/usr/bin:/usr/bin",
	}
	want := []string{"HOME=/h", "LD_LIBRARY_PATH=/opt/lib", "PATH=/usr/bin"}
	if got := serverEnv(in); !slices.Equal(got, want) {
		t.Errorf("serverEnv = %v, want %v", got, want)
	}
}

// TestTwoStartsCopyingTendAtOnceLeaveAWholeOne: every window start may copy
// the AppImage's tend out, and two windows starting together each wrote the
// same file beside it, truncating what the other had written, and renamed
// it into place: a tend cut short, which every server after then failed to
// run from. Each copy must go by a file of its own, and leave none behind.
func TestTwoStartsCopyingTendAtOnceLeaveAWholeOne(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "mount", "tend")
	body := []byte(strings.Repeat("a whole tend\n", 1<<18))
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, body, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "data", "bin", "tend")
	for round := 0; round < 5; round++ {
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs <- copyExecutable(src, dst)
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
		}
		got, err := os.ReadFile(dst)
		if err != nil || len(got) != len(body) {
			t.Fatalf("round %d: tend holds %d bytes (%v), want %d", round, len(got), err, len(body))
		}
	}
	if info, err := os.Stat(dst); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("tend: %v, %v; want mode 0755", info, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), ".tend*")); len(left) > 0 {
		t.Errorf("files left beside tend: %q", left)
	}
}
