// Package socket is where tend keeps its sockets and its state, for a plugin
// built outside this repository.
//
// It re-exports internal/transport rather than copying it. A plugin that
// computed these paths on its own would drift the day tend moved them, and
// then talk to nothing without an error to say why; going through tend's own
// functions keeps the two in step by construction.
package socket

import (
	"net"

	"github.com/auth-com-br/tend/internal/transport"
)

// DefaultSessionName is the session used when none is named.
const DefaultSessionName = transport.DefaultSessionName

// RuntimeDir is tend's directory for sockets: private, per user, emptied at
// logout. A plugin's own socket belongs in a subdirectory of it, or in the
// plugin's state directory (TEND_PLUGIN_STATE_DIR).
func RuntimeDir() (string, error) { return transport.RuntimeDir() }

// StateDir is tend's directory for what outlives a login.
func StateDir() (string, error) { return transport.StateDir() }

// APISocketPath is the automation socket of the named session ("" is the
// default one). A plugin started by tend is told its session's socket in
// TEND_SOCKET_PATH and should prefer that; this is for a plugin started by
// hand.
func APISocketPath(session string) (string, error) { return transport.APISocketPath(session) }

// CheckSocketPath says whether a socket path fits the platform's limit (108
// bytes on Linux), so a path that is too long is explained before the bind
// fails with a message that does not name the length.
func CheckSocketPath(path string) error { return transport.CheckSocketPath(path) }

// Listen opens a private Unix socket at path, the way tend opens its own:
// directory 0700, socket 0600, and a stale socket from a dead process
// replaced rather than refused.
func Listen(path string) (net.Listener, error) { return transport.Listen(path) }

// Dial connects to a Unix socket, giving up after five seconds.
func Dial(path string) (net.Conn, error) { return transport.Dial(path) }
