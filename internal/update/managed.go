package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A tend a package manager installed is updated by that package manager:
// replacing its file from under it would leave the manager's record wrong
// and the next upgrade undoing it. herdr's update_install_command and
// self_update (`update.rs`), whose paths and words these are.

// Manager is the package manager that installed a tend, when one did.
type Manager struct {
	// Name is "Homebrew", "mise", "Nix" or ".deb".
	Name string
	// Command is how that manager updates tend, as a person types it.
	Command string
	// Advice, when set, is said instead of "run `Command`": a .deb is
	// updated by the window's Update or a file of the release, neither a
	// command to type.
	Advice string
}

// How says how the manager updates tend, to end a sentence with:
// "run `brew update && brew upgrade tend`".
func (m Manager) How() string {
	if m.Advice != "" {
		return m.Advice
	}
	return "run `" + m.Command + "`"
}

var (
	homebrew = Manager{Name: "Homebrew", Command: "brew update && brew upgrade tend"}
	mise     = Manager{Name: "mise", Command: "mise upgrade tend"}
	nix      = Manager{Name: "Nix", Command: "nix profile upgrade, or update the flake input that provides tend"}
)

// debManager is the .deb that installed tend, by its package: tend's own or
// the window's, which carries tend too. There is no apt repository: the
// .deb is a file of the release's (`make deb`), installed over the old
// one, which the window's Update does for its package. Only the window's
// package is pointed at the window: where tend's own is the one installed,
// there may be no window to update it from, and its command is the advice.
func debManager(pkg string) Manager {
	m := Manager{Name: ".deb", Command: "sudo apt install ./" + pkg + "_<version>_<arch>.deb"}
	if pkg == "tend-desktop" {
		m.Advice = "update it from tend-desktop's Update, or install the new .deb"
	}
	return m
}

// dpkgInfo is where dpkg records the files of each installed package; a
// variable so a test can stand one up.
var dpkgInfo = "/var/lib/dpkg/info"

// fromDeb is a tend that the tend .deb put at p: listed in the package's
// file list. herdr has no .deb, so this is tend's own. Without it `tend
// update` on /usr/bin/tend fails for want of root, and as root replaces a
// file dpkg believes is the package's, which the next upgrade or `dpkg
// --verify` then contradicts.
//
// The window's package carries tend too (/usr/bin/tend, in place of the
// tend package, which it conflicts with), and that tend is dpkg's as much.
// pkg is the package whose list names it.
func fromDeb(p string) (pkg string, ok bool) {
	for _, pkg := range []string{"tend", "tend-desktop"} {
		list, err := os.ReadFile(filepath.Join(dpkgInfo, pkg+".list"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(list), "\n") {
			if line == p {
				return pkg, true
			}
		}
	}
	return "", false
}

// ManagerOf is the package manager that put exe where it is, following its
// links: Homebrew's bin/tend is a link into its Cellar.
func ManagerOf(exe string) (Manager, bool) {
	paths := []string{exe}
	if real, err := filepath.EvalSymlinks(exe); err == nil && real != exe {
		paths = append(paths, real)
	}
	for _, p := range paths {
		switch {
		case strings.HasPrefix(p, "/nix/store/"):
			return nix, true
		case inCellar(p):
			return homebrew, true
		case inMise(p):
			return mise, true
		}
		if pkg, ok := fromDeb(p); ok {
			return debManager(pkg), true
		}
	}
	return Manager{}, false
}

// inCellar is …/Cellar/tend/<version>/bin/tend.
func inCellar(p string) bool {
	version, ok := toolVersionDir(p)
	return ok && filepath.Base(filepath.Dir(filepath.Dir(version))) == "Cellar"
}

// inMise is …/installs/tend/<version>/bin/tend, or under MISE_INSTALLS_DIR.
func inMise(p string) bool {
	version, ok := toolVersionDir(p)
	if !ok {
		return false
	}
	installs := filepath.Dir(filepath.Dir(version))
	if dir := os.Getenv("MISE_INSTALLS_DIR"); dir != "" && filepath.Clean(dir) == installs {
		return true
	}
	return filepath.Base(installs) == "installs"
}

// toolVersionDir is <version> in …/tend/<version>/bin/tend.
func toolVersionDir(p string) (string, bool) {
	if filepath.Base(p) != "tend" {
		return "", false
	}
	bin := filepath.Dir(p)
	if filepath.Base(bin) != "bin" {
		return "", false
	}
	version := filepath.Dir(bin)
	if filepath.Base(filepath.Dir(version)) != "tend" {
		return "", false
	}
	return version, true
}

// ErrManaged is a self-update refused because a package manager owns the
// file, saying what to run instead.
func ErrManaged(m Manager) error {
	return fmt.Errorf("self-update is off for %s installs; %s", m.Name, m.How())
}
