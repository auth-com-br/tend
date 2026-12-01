// Package plugin reads what tend tells a plugin's command when it runs it.
//
// tend passes everything through the environment, as herdr does: there is no
// handshake and nothing on stdin. These names are internal/plugin's, re-exported
// so a plugin built elsewhere spells them the way tend sets them.
package plugin

import (
	"encoding/json"
	"os"

	"github.com/auth-com-br/tend/internal/api"
	iplugin "github.com/auth-com-br/tend/internal/plugin"
)

// The environment of a plugin's command.
const (
	EnvRoot          = iplugin.EnvPluginRoot
	EnvID            = iplugin.EnvPluginID
	EnvConfigDir     = iplugin.EnvPluginConfigDir
	EnvStateDir      = iplugin.EnvPluginStateDir
	EnvActionID      = iplugin.EnvPluginActionID
	EnvEvent         = iplugin.EnvPluginEvent
	EnvEventJSON     = iplugin.EnvPluginEventJSON
	EnvContext       = iplugin.EnvPluginContext
	EnvClickedURL    = iplugin.EnvPluginClickedURL
	EnvLinkHandlerID = iplugin.EnvPluginLinkHandlerID
	EnvSocketPath    = api.EnvSocketPath
	EnvPaneID        = api.EnvPaneID
)

// Env is the environment a plugin's command was started with. A field tend
// did not set is empty: an action has no Event, a hook has no ActionID, a
// command started by hand has nothing at all.
type Env struct {
	ID        string
	Root      string
	ConfigDir string
	StateDir  string
	// SocketPath is the automation socket of the session that ran the
	// command — the one to call back, rather than the default session's.
	SocketPath    string
	PaneID        string
	ActionID      string
	Event         string
	EventJSON     json.RawMessage
	Context       json.RawMessage
	ClickedURL    string
	LinkHandlerID string
}

// FromEnv reads Env from the process's environment.
func FromEnv() Env {
	return Env{
		ID:            os.Getenv(EnvID),
		Root:          os.Getenv(EnvRoot),
		ConfigDir:     os.Getenv(EnvConfigDir),
		StateDir:      os.Getenv(EnvStateDir),
		SocketPath:    os.Getenv(EnvSocketPath),
		PaneID:        os.Getenv(EnvPaneID),
		ActionID:      os.Getenv(EnvActionID),
		Event:         os.Getenv(EnvEvent),
		EventJSON:     raw(os.Getenv(EnvEventJSON)),
		Context:       raw(os.Getenv(EnvContext)),
		ClickedURL:    os.Getenv(EnvClickedURL),
		LinkHandlerID: os.Getenv(EnvLinkHandlerID),
	}
}

// FromTend says whether tend started this command, so a plugin binary run by
// hand can tell it should find its directories itself.
func (e Env) FromTend() bool { return e.ID != "" }

// raw keeps an empty variable nil rather than an empty RawMessage, which
// json.Unmarshal would refuse as "unexpected end of JSON input".
func raw(s string) json.RawMessage {
	if s == "" {
		return nil
	}
	return json.RawMessage(s)
}
