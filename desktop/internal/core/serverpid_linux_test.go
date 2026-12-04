package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// serverPIDs are the servers of a test's own runtime directory: processes
// whose command is a `serve` and whose environment names run as
// XDG_RUNTIME_DIR. After a handoff the server is another process than the
// one the window started, and the socket cannot say which: SO_PEERCRED on
// a socket accepted from an inherited listener names the process that
// called listen(), the old server, already gone.
func serverPIDs(run string) []int {
	var pids []int
	want := []byte("XDG_RUNTIME_DIR=" + run + "\x00")
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	for _, d := range dirs {
		cmd, err := os.ReadFile(d + "/cmdline")
		if err != nil || !bytes.Contains(cmd, []byte("\x00serve\x00")) {
			continue
		}
		env, err := os.ReadFile(d + "/environ")
		if err != nil || !bytes.Contains(append(env, 0), want) {
			continue
		}
		if pid, err := strconv.Atoi(filepath.Base(d)); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// processGone is whether pid has ended: no longer there, or a zombie,
// which writes nothing more.
func processGone(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	// The state follows the command's closing parenthesis.
	s := string(b)
	if i := strings.LastIndexByte(s, ')'); i >= 0 && i+2 < len(s) {
		return s[i+2] == 'Z'
	}
	return false
}
