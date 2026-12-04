// Package core is the desktop client's view of a session, with no Qt in it:
// the connection, each pane's terminal state, and the translation of keys
// into the bytes a terminal sends. It is kept apart from the Qt code so it
// can be tested by `go test` on a machine with no display, and so the
// QML side only ever draws what this package has already decided.
package core

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/auth-com-br/tend/internal/client"
	"github.com/auth-com-br/tend/internal/transport"
)

// ErrNoTend is a desktop with no terminal tend to start a server with. The
// server is the tend binary's (`tend serve`), not the desktop's: one server
// serves both clients, and the desktop does not carry a second copy of it.
var ErrNoTend = errors.New("tend is not installed: the desktop needs the tend binary to start a session (make install)")

// FindTend is the tend binary the desktop starts servers with: the one given,
// else (in an AppImage) the copy in the data directory, else the one beside
// the desktop's own binary, else the one on PATH.
//
// The AppImage's own comes before "beside", though it is the one beside the
// window: that file is inside a mount that goes away when the window
// closes, and a server started from it would be running from nothing. The
// data directory's copy is the same tend, kept where it stays.
//
// Beside next, because a desktop and a tend installed together should be
// the same version; a tend found on PATH may be an older one, whose server
// would then be talking to a newer client.
func FindTend(given string) (string, error) {
	path, _, err := FindTendNoted(given)
	return path, err
}

// FindTendNoted is FindTend and, when the window is an AppImage whose
// ~/.local/bin/tend is the user's own, what to tell them once: the agents
// run that one, not the window's.
func FindTendNoted(given string) (path, note string, err error) {
	if given != "" {
		return given, "", nil
	}
	if self, err := os.Executable(); err == nil && (InAppImage(self) || InSandboxCopy(self)) {
		// The copy in /opt is the AppImage's, and its tend is handled the
		// same way: copied out to the data directory, which the updater
		// manages, rather than run from a directory the next copy replaces.
		mount := os.Getenv("APPDIR")
		if InSandboxCopy(self) {
			mount = optDir
		}
		path, user, err := appImageTend(mount)
		if err != nil {
			return "", "", err
		}
		if user != "" {
			note = "the agents will use " + user + ", not the tend the window runs"
		}
		return path, note, nil
	}
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), "tend")
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside, "", nil
		}
	}
	if p, err := exec.LookPath("tend"); err == nil {
		return p, "", nil
	}
	return "", "", ErrNoTend
}

// OpenSession connects to the named session, starting its server with the
// tend binary at tendPath when there is none.
//
// This is cmd/tend's openSessionOn for the local case, written again rather
// than shared because that one lives in package main and starts its own
// binary. The behaviour is the same: dial, start a server only when nothing
// is listening, and wait for it, since two clients starting one at once is
// resolved by the second server failing to take the socket.
//
// started is closed when a server this call started has exited, and nil
// when it found one already running.
func OpenSession(name, tendPath string, handler client.Handler) (c *client.Client, started <-chan struct{}, err error) {
	path, err := transport.SocketPath(name)
	if err != nil {
		return nil, nil, err
	}
	c, err = client.Dial(path, handler)
	if err == nil {
		return c, nil, nil
	}
	if !notRunning(err) {
		return nil, nil, err
	}
	exited, err := startServer(tendPath, name, path)
	if err != nil {
		return nil, nil, err
	}
	deadline := time.Now().Add(serverStartWait)
	for time.Now().Before(deadline) {
		if c, err := client.Dial(path, handler); err == nil {
			return c, exited, nil
		} else if !notRunning(err) {
			return nil, nil, err
		}
		time.Sleep(25 * time.Millisecond)
	}
	return nil, nil, fmt.Errorf("started a server for %q but it never came up; see %s", name, serverLog(path))
}

// OpenRemoteSession connects to a session on another machine over ssh, as
// `tend attach -ssh` does: `tend bridge` on the far side joins the pipe to
// its socket, starting its server there when none runs.
//
// With herdr's non-interactive options (transport.WatchArgv): the window
// has no terminal for ssh to ask a password or a host key on, and an ssh
// waiting on a question nobody can see is a window that never opens. A
// machine is reached with a key ssh can use on its own, or not at all, and
// the error says why.
func OpenRemoteSession(host, name string, handler client.Handler) (*client.Client, error) {
	c, err := client.DialRemote(transport.WatchArgv(host, name), handler)
	if err != nil {
		return nil, fmt.Errorf("%s: %s", host, explainSSH(err))
	}
	return c, nil
}

// explainSSH says, in words a person acts on, the ssh failures the
// non-interactive options turn a question into.
func explainSSH(err error) string {
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "host key verification failed"):
		return "ssh does not know this machine's key yet: connect once from a terminal (ssh and the target) to accept it"
	case strings.Contains(low, "remote host identification has changed"):
		return "the machine's key has changed since ssh last saw it: check it, then fix ~/.ssh/known_hosts"
	case strings.Contains(low, "permission denied"):
		return "ssh was refused: the window logs in with a key only (ssh-copy-id puts yours there), never a password"
	case strings.Contains(low, "command not found") || strings.Contains(low, "not found"):
		return "tend is not installed there: tend machine add, in a terminal, offers to install it"
	case strings.Contains(low, "could not resolve") || strings.Contains(low, "name or service not known"):
		return "no machine by that name: " + msg
	case strings.Contains(low, "timed out") || strings.Contains(low, "no route") || strings.Contains(low, "connection refused"):
		return "the machine did not answer: " + msg
	}
	return msg
}

// serverStartWait is how long OpenSession waits for a server it started to
// answer.
const serverStartWait = 10 * time.Second

// serverLog is cmd/tend's serverLog: the socket's name with .log for .sock.
func serverLog(socket string) string {
	return strings.TrimSuffix(socket, ".sock") + ".log"
}

func notRunning(err error) bool {
	return errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED)
}

// startServer runs `tend serve -s name` in a session of its own, so closing
// the desktop window does not take the server, and with it every pane, along.
// Its output goes to the same log file cmd/tend's server writes, which is
// the only record of why a session failed to start.
//
// The server is this process's child until it exits, and is waited for:
// released instead, a server that stopped while the window was open stayed
// a zombie until the window closed. The channel returned is closed when it
// has exited.
func startServer(tendPath, name, socket string) (<-chan struct{}, error) {
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return nil, fmt.Errorf("creating the runtime directory: %w", err)
	}
	log, err := os.OpenFile(serverLog(socket), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening the server log: %w", err)
	}
	defer log.Close()
	if self, err := os.Executable(); err == nil && InSandboxCopy(self) {
		// The window run from /opt carries the AppArmor profile that lets
		// it make namespaces, and what it starts inherits it: a server
		// started as below, and every shell and agent in its panes, would
		// have the right Ubuntu took away. systemd starts it instead, so
		// it is the user manager's child, not the window's.
		err := runDetached("systemd-run", detachedServerArgs(tendPath, name, serverLog(socket), serverEnv(os.Environ()))...)
		if err == nil {
			// Not this process's child: nothing to wait for, as for a
			// server found running.
			return nil, nil
		}
		serverNote.Store("the session's server could not be started through systemd (" + err.Error() + "): it runs as the window's child, so its agents may create namespaces")
	}
	cmd := exec.Command(tendPath, "serve", "-s", name)
	cmd.Env = serverEnv(os.Environ())
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting a server for %q with %s: %w", name, tendPath, err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	return exited, nil
}

// serverNote is what a start of a server had to say once (startServer), for
// the window's status line: TakeServerNote.
var serverNote atomic.Value

// TakeServerNote is what starting the session's server had to say, once,
// and "" when it had nothing to say.
func TakeServerNote() string {
	n, _ := serverNote.Swap("").(string)
	return n
}

// detachedServerArgs is systemd-run's command line for a server started
// through the user's systemd: a transient unit, removed when it ends
// (--collect), in this directory, with the server's environment (a user
// unit starts with the manager's, not the caller's, and the server's is
// every pane's) and its output appended to the server's log, which
// startServer has just emptied.
//
// ExitType=cgroup is what lets a handoff work: the replacement server is
// the old one's child (cmd/tend/handoff.go), in the same unit, and the old
// one exits once it has handed over. With systemd's default, ExitType=main,
// the unit ends when its first process does, and its KillMode then kills
// everything left in it — the new server, every shell and every agent. With
// cgroup the unit lives while anything in it does. systemd added it in 250;
// every system that blocks namespaces (Ubuntu 24.04 and newer, the only
// ones the copy in /opt is made on) has 253 or later, and an older one
// refuses the property, which is the fallback below, not a lost session.
//
// KillMode stays the default, control-group, on purpose. Once the main
// process's exit no longer stops the unit, KillMode matters only when the
// unit is stopped — `systemctl --user stop`, or the user's manager ending
// at logout — and then ending all of the session is what is meant;
// KillMode=process would kill only a first server that, after a handoff,
// is long gone, and leave the session running in a stopped unit.
func detachedServerArgs(tendPath, name, log string, env []string) []string {
	args := []string{"--user", "--collect", "--quiet", "--same-dir",
		"-p", "ExitType=cgroup",
		"-p", "StandardOutput=append:" + log, "-p", "StandardError=append:" + log}
	for _, kv := range env {
		// systemd refuses the whole command line for one name outside
		// [A-Za-z0-9_] (an exported bash function, BASH_FUNC_x%%, or a
		// name with a dot), and a refused systemd-run would put the
		// server, and every pane, back under the window's profile. Such
		// a name is left out: a program reads none of them by name.
		if name, value, _ := strings.Cut(kv, "="); systemdEnvName(name) && systemdEnvValue(value) {
			args = append(args, "--setenv="+kv)
		}
	}
	return append(args, "--", tendPath, "serve", "-s", name)
}

// systemdEnvValue is whether systemd accepts value as an environment
// variable's, conservatively: valid UTF-8, no control character but a tab
// or a newline (its env_value_is_valid), and not over 32 KiB, well under
// the limit it puts on a whole assignment.
func systemdEnvValue(value string) bool {
	if len(value) > 32<<10 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if (r < 0x20 && r != '\t' && r != '\n') || r == 0x7f {
			return false
		}
	}
	return true
}

// systemdEnvName is whether systemd accepts name as an environment
// variable's (its env_name_is_valid): letters, digits and underscores, not
// starting with a digit.
func systemdEnvName(name string) bool {
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		return false
	}
	for _, r := range name {
		if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

// appRuntimeVars are what an AppImage's runtime exports to the window: where
// it is mounted, the file it came from, how it was called and where it was
// started. None is the server's business, and the server's environment is
// every pane's.
var appRuntimeVars = []string{"APPIMAGE", "APPDIR", "ARGV0", "OWD"}

// appPathVars are search paths a runtime may have pointed into its mount.
var appPathVars = []string{"LD_LIBRARY_PATH", "QT_PLUGIN_PATH", "QML_IMPORT_PATH", "QML2_IMPORT_PATH", "XDG_DATA_DIRS", "PATH"}

// serverEnv is the environment the server is started with: the window's,
// less what an AppImage's runtime added. Left in, a tend-desktop started
// from a pane would believe it is an AppImage and look for a mount that may
// have gone, and panes would search libraries inside it.
func serverEnv(environ []string) []string {
	appDir := ""
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "APPDIR="); ok {
			appDir = v
		}
	}
	out := make([]string, 0, len(environ))
next:
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		for _, v := range appRuntimeVars {
			if name == v {
				continue next
			}
		}
		if appDir != "" {
			for _, v := range appPathVars {
				if name != v {
					continue
				}
				var keep []string
				for _, e := range strings.Split(value, ":") {
					if e != "" && e != appDir && !strings.HasPrefix(e, appDir+"/") {
						keep = append(keep, e)
					}
				}
				if len(keep) == 0 {
					continue next
				}
				kv = name + "=" + strings.Join(keep, ":")
			}
		}
		out = append(out, kv)
	}
	return out
}
