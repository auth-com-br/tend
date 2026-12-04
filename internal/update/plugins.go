package update

// Asset is one downloadable file of a release and the checksum it must match.
// The desktop window's updater and the plugin store both verify a download
// against SHA256 before they let it replace or join anything installed.
type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// Desktop is the window's packages in a release, keyed by platform
// ("linux-x86_64"). A window installed from a .deb updates through the deb
// and one run from an AppImage replaces itself, so both are listed.
type Desktop struct {
	Deb      map[string]Asset `json:"deb,omitempty"`
	AppImage map[string]Asset `json:"appimage,omitempty"`
}

// PluginMCP is how an installed plugin is registered with the agents: the
// name of the MCP server and the arguments tend-plugin's binary is run with.
type PluginMCP struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
}

// Plugin is one entry of the store's catalog. Everything but Assets is fixed
// in tend (KnownPlugins), so a release can only offer a binary for a plugin
// the build already knows how to describe and warn about; the manifest says
// where the binaries are, never what they are allowed to claim.
type Plugin struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Binary      string `json:"binary"`
	// Warning is shown before installing, when the plugin has a cost the user
	// should accept knowingly.
	Warning string           `json:"warning,omitempty"`
	Assets  map[string]Asset `json:"assets"`
	MCP     PluginMCP        `json:"mcp"`
}

// KnownPlugins is the catalog's metadata, keyed by plugin id. A release's
// files named tend-<id>-<os>-<arch> are listed only for an id found here.
var KnownPlugins = map[string]Plugin{
	"whatsapp": {
		ID:          "whatsapp",
		Name:        "WhatsApp",
		Binary:      "tend-whatsapp",
		Description: "Your WhatsApp chats for the agents; replies sent only on your approval.",
		Warning:     "Links your number as WhatsApp Web does, which is against WhatsApp's terms.",
		MCP:         PluginMCP{Name: "whatsapp", Args: []string{"whatsapp", "serve"}},
	},
}
