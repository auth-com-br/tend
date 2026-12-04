package addons

import (
	"path/filepath"
	"testing"
)

// TestTheDataDirFollowsTendThenXDGThenHome: the AppImage's tend is copied
// to the data directory, so which directory that is must be predictable and
// overridable. If it regresses, tests write into the real home or a user's
// override is ignored.
func TestTheDataDirFollowsTendThenXDGThenHome(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("TEND_DATA_DIR", "")
	if d, _ := DataDir(); d != filepath.Join("/h", ".local", "share", "tend") {
		t.Errorf("home: %q", d)
	}
	t.Setenv("XDG_DATA_HOME", "/x")
	if d, _ := DataDir(); d != "/x/tend" {
		t.Errorf("xdg: %q", d)
	}
	t.Setenv("TEND_DATA_DIR", "/t")
	if d, _ := DataDir(); d != "/t" {
		t.Errorf("override: %q", d)
	}
}
