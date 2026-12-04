package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/auth-com-br/tend/internal/addons"
)

// `tend whatsapp …` is tend-whatsapp, a binary of its own: whatsmeow and the
// pure-Go SQLite it needs made tend 16 MB heavier (22.2 to 38.3 MB) when
// measured, for a module only some will use, so it lives in its own Go
// module (whatsapp/) and is found here when installed. Beside tend first, as
// tend-desktop finds tend: the two installed together are one version.

// errNoWhatsApp is tend-whatsapp not being installed. It names the store,
// where WhatsApp comes from since the tend-whatsapp package was retired:
// an upgrade from v0.22.0 removes that package, and the agents' WhatsApp
// server, still configured, lands here.
var errNoWhatsApp = errors.New("WhatsApp is not installed: install it from the window's Plugins screen, or with `tend plugin store install whatsapp -yes` (its link and chats are kept)")

// findWhatsApp is the tend-whatsapp to run: the one the store installed, else
// beside this tend, else on PATH. The store's comes first because it is the
// one the person chose to install and update from the window.
func findWhatsApp() (string, error) {
	name := "tend-whatsapp"
	if p := addons.Path("whatsapp", name); p != "" {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	if self, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(self); err == nil {
			self = real
		}
		beside := filepath.Join(filepath.Dir(self), name)
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", errNoWhatsApp
}

func runWhatsApp(args []string) error {
	path, err := findWhatsApp()
	if err != nil {
		return err
	}
	// Replaced rather than run as a child where the system allows it: as
	// `tend whatsapp serve` it is an agent's MCP server on stdio, and a tend
	// in the middle would be one more process holding the pipe.
	argv := append([]string{path}, args...)
	if err := reexec(path, argv, os.Environ()); err == nil {
		return nil
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		return fmt.Errorf("running %s: %w", path, err)
	}
	return nil
}
