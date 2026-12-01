// Package mcp serves a plugin's tools to coding agents over MCP, the same way
// `tend mcp serve` serves tend's own.
//
// The types are aliases of internal/mcpserve's, not copies: the protocol
// handling — initialize, tools/list, tools/call, images beside text, a
// failing tool answered as a result the agent reads rather than a protocol
// error — is one piece of code for tend and every plugin, so a fix to it
// reaches them all.
package mcp

import (
	"io"

	"github.com/auth-com-br/tend/internal/mcpserve"
)

// Tools is what a server offers: its name and instructions, the list of
// tools, and a call.
type Tools = mcpserve.Tools

// ImageTools is Tools whose calls may answer with images beside their text.
type ImageTools = mcpserve.ImageTools

// Image is a picture a tool answers with.
type Image = mcpserve.Image

// ErrUnknownTool is what Call wraps for a tool it does not have; it becomes a
// protocol error instead of a failed result.
var ErrUnknownTool = mcpserve.ErrUnknownTool

// Serve answers MCP on in and out (an agent's stdio) until in ends.
func Serve(t Tools, version string, in io.Reader, out io.Writer) error {
	return mcpserve.ServeTools(t, version, in, out)
}
