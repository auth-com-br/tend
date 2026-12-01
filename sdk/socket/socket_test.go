package socket

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAPluginsSocketIsPrivateAndAnswers: a socket opened through this package
// is reachable by Dial and, like tend's own, closed to other users. If it
// regresses, a plugin's daemon — WhatsApp's, which can send messages as the
// owner — is a door anyone on the machine can open.
func TestAPluginsSocketIsPrivateAndAnswers(t *testing.T) {
	dir, err := os.MkdirTemp("", "sdk")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "plugin", "daemon.sock")
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
		}
	}()
	conn, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("socket mode %v is open to others", info.Mode().Perm())
	}
}

// TestATooLongSocketPathIsSaidBeforeTheBind: the length check names the
// problem. If it regresses, a plugin whose state directory is deep fails with
// "invalid argument" and nothing pointing at the path.
func TestATooLongSocketPathIsSaidBeforeTheBind(t *testing.T) {
	if err := CheckSocketPath("/" + strings.Repeat("d", 200) + "/x.sock"); err == nil {
		t.Fatal("a 200-byte path was accepted")
	}
}
