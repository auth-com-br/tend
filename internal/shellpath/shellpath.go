// Package shellpath finds the PATH the person's own shell sets up, for a
// server started where it was not set up.
//
// A server started from a terminal inherits the PATH the person's shell
// rc made: version managers' shims (asdf, nvm), ~/.opencode/bin, the
// folders agents' installers add. One started by the desktop window,
// opened from the desktop's menu, inherits the desktop session's — none
// of those. And a server replaced by a handoff passes its environment to
// the next (cmd/tend/daemon.go, replacement), so once a server started
// that way, every one after it was the same. The owner's machine had
// dsh, codex, gemini, opencode and copilot all reported "not installed" in
// the window's new agent menu, each living in a folder only the shell rc
// puts on PATH. herdr is always started from a terminal and has no need
// of this.
package shellpath

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// marker brackets the PATH in the shell's output, which an rc may have
// written to before it (a greeting, a version manager's notice).
const marker = "__tend_path__"

// Login is the PATH an interactive login shell sets up: shell run as the
// person's terminal would, given timeout to finish. An rc that waits for
// input gets none and is cut off.
func Login(shell string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-l", "-i", "-c", `printf '`+marker+`%s`+marker+`' "$PATH"`)
	// No stdin (an rc that asks reads end of file) and no stderr (an
	// interactive shell with no terminal complains about job control).
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil && !bytes.Contains(out, []byte(marker)) {
		return "", err
	}
	return between(string(out)), nil
}

// between is what is between the first two markers, "" without them.
func between(out string) string {
	_, rest, ok := strings.Cut(out, marker)
	if !ok {
		return ""
	}
	path, _, ok := strings.Cut(rest, marker)
	if !ok {
		return ""
	}
	return strings.TrimSpace(path)
}

// Merge is current with the folders of login it lacks added after it, in
// login's order: what the server was given keeps its precedence, and what
// the shell would have found is found too.
func Merge(current, login string) string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range filepath.SplitList(current) {
		if dir != "" && !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	for _, dir := range filepath.SplitList(login) {
		if dir != "" && !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// Complete adds to this process's PATH the folders shell's login PATH has
// that it lacks. A shell that fails, or takes longer than timeout, leaves
// it as it was.
func Complete(shell string, timeout time.Duration) {
	if shell == "" {
		return
	}
	login, err := Login(shell, timeout)
	if err != nil || login == "" {
		return
	}
	if merged := Merge(os.Getenv("PATH"), login); merged != os.Getenv("PATH") {
		_ = os.Setenv("PATH", merged)
	}
}
