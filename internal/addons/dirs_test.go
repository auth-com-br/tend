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

// TestARelativeDataDirIsIgnored: the XDG spec says a relative path in its
// variables is invalid and is to be ignored, as launcher.DataHome does. If
// it regresses, a relative TEND_DATA_DIR or XDG_DATA_HOME names a different
// directory from each working directory, and the plugins and the
// AppImage's tend are put in one and looked for in another.
func TestARelativeDataDirIsIgnored(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("TEND_DATA_DIR", "rel/tend")
	t.Setenv("XDG_DATA_HOME", "rel/xdg")
	if d, _ := DataDir(); d != filepath.Join("/h", ".local", "share", "tend") {
		t.Errorf("relative both: %q", d)
	}
	t.Setenv("XDG_DATA_HOME", "/x")
	if d, _ := DataDir(); d != "/x/tend" {
		t.Errorf("relative TEND_DATA_DIR, absolute XDG: %q", d)
	}
}
