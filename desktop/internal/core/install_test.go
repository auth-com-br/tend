package core

import (
	"os"
	"path/filepath"
	"testing"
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
	t.Setenv("APPIMAGE", "/home/me/tend.AppImage")
	if k := DetectInstall(self); k != KindAppImage {
		t.Errorf("APPIMAGE set: %v, want KindAppImage", k)
	}
}
