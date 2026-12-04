// Package addons is where tend keeps what is added to it after it is
// installed: the data directory that outlives any one binary, and (in the
// files beside this one) the plugins that live there.
package addons

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrNoDataDir is a machine where neither TEND_DATA_DIR, XDG_DATA_HOME nor
// HOME says where tend's data goes.
var ErrNoDataDir = errors.New("addons: no TEND_DATA_DIR, XDG_DATA_HOME or HOME to keep tend's data in")

// DataDir is the directory for what tend installs for itself: $TEND_DATA_DIR
// when set (tests, and anyone who wants it elsewhere), else tend under
// $XDG_DATA_HOME, else ~/.local/share/tend.
//
// It is where the AppImage copies its tend to, so the server runs from a
// file that is still there once the window's mount has gone.
//
// A relative TEND_DATA_DIR or XDG_DATA_HOME is ignored, as the XDG spec
// says of its variables and launcher.DataHome does: relative, it named a
// different directory from every working directory, and the MCP entries
// and the server's tend would be found in one place and looked for in
// another.
func DataDir() (string, error) {
	if d := os.Getenv("TEND_DATA_DIR"); filepath.IsAbs(d) {
		return d, nil
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "tend"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", ErrNoDataDir
	}
	return filepath.Join(home, ".local", "share", "tend"), nil
}
