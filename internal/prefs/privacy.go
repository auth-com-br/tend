package prefs

import (
	"os"
	"path/filepath"

	"github.com/auth-com-br/tend/internal/transport"
)

// privacyFile is where hiding names is remembered. One file for every
// session and both clients: it is the person who is recording, not a
// session, and a recording that reconnects, or opens the window beside the
// terminal, must not show the names it was hiding.
const privacyFile = "privacy"

// LoadPrivacy is whether names were being hidden when a client last said.
func LoadPrivacy() bool {
	dir, err := transport.StateDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, privacyFile))
	return err == nil
}

// SavePrivacy writes the choice down: the file there for on, gone for off.
// Failing to is not worth telling the person about; the choice holds until
// the client is closed.
func SavePrivacy(on bool) {
	dir, err := transport.StateDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, privacyFile)
	if !on {
		_ = os.Remove(path)
		return
	}
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(path, nil, 0o600)
}
