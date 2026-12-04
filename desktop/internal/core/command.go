package core

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// runCommand runs a program to its end, and is a variable so a test can
// stand in for it: the commands that go through it are the ones a test must
// never really run, pkexec above all, which asks for the password and
// writes as root. The updater's install of a new .deb runs through it.
//
// The error, when the program failed, keeps exec's *exec.ExitError in its
// chain, so exitCode can read how it exited, and carries what it printed.
var runCommand = func(name string, args ...string) error {
	return runWith(nil, name, args...)
}

// runCommandInput is runCommand with stdin given: what root is to write
// goes this way, not as a file of the user's, which another process of
// theirs could swap for a link while the password dialog is open (pkexec
// passes stdin through). The browser's sandbox profile (sandbox.go) runs
// through it. A variable for the same reason as runCommand.
var runCommandInput = func(stdin []byte, name string, args ...string) error {
	return runWith(stdin, name, args...)
}

func runWith(stdin []byte, name string, args ...string) error {
	var out bytes.Buffer
	cmd := exec.Command(name, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if said := strings.TrimSpace(out.String()); said != "" {
			return fmt.Errorf("%s: %w: %s", name, err, said)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// exitCode is the status a command run by runCommand exited with, and -1
// when it did not exit (it could not be started, or the error is another).
func exitCode(err error) int {
	var e interface{ ExitCode() int }
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

// pkexecRefused is whether pkexec's exit status says the person did not
// authorise it: 126 when the dialog was dismissed, 127 when the password
// was not accepted (pkexec(1)). A program that pkexec ran and that failed
// on its own exits with its own status, which is never mistaken for these
// unless it is a shell that could not find a command.
func pkexecRefused(err error) bool {
	c := exitCode(err)
	return c == 126 || c == 127
}
