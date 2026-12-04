package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/auth-com-br/tend/internal/addons"
	"github.com/auth-com-br/tend/internal/mcp"
	"github.com/auth-com-br/tend/internal/transport"
	"github.com/auth-com-br/tend/internal/update"
)

// `tend plugin store …` is the terminal face of the plugin store; the
// window's Plugins screen is the other, and both run internal/addons. It is
// a subcommand of its own rather than `tend plugin install <id>`, which is
// herdr's install from GitHub and keeps meaning that.

// storeAgents is the manager the store registers plugins with: the same
// agents, and the same backups, as the MCP manager.
func storeAgents() (*mcp.Manager, error) {
	dir, err := transport.StateDir()
	if err != nil {
		return nil, err
	}
	return mcp.NewManager(dir), nil
}

// ownBinary is the absolute path agents are told to run: the tend that is
// running now, named as addons.TendPath names it (symlinks resolved, so a
// `make install` link or a PATH shim does not end up in the agents' files,
// and the window's updater names the same tend the same way).
func ownBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return addons.TendPath(exe)
}

func runPluginStore(args []string) error {
	if len(args) == 0 {
		return storeList()
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list":
		return storeList()
	case "install":
		fs := flag.NewFlagSet("plugin store install", flag.ContinueOnError)
		yes := fs.Bool("yes", false, "accept the plugin's warning")
		if err := fs.Parse(hoistFlags(rest, map[string]bool{"yes": false})); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("usage: tend plugin store install <id> [-yes]")
		}
		return storeInstall(fs.Arg(0), *yes)
	case "remove", "uninstall":
		if len(rest) != 1 {
			return errors.New("usage: tend plugin store remove <id>")
		}
		return storeRemove(rest[0])
	}
	return fmt.Errorf("unknown store command %q (list, install <id>, remove <id>)", sub)
}

func storeList() error {
	catalog, err := addons.Catalog(version)
	if err != nil {
		return err
	}
	installed, err := addons.List()
	if err != nil {
		return err
	}
	have := map[string]addons.Installed{}
	for _, in := range installed {
		have[in.ID] = in
	}
	t := newTable("PLUGIN", "NAME", "STATE")
	for _, p := range catalog {
		state := "not installed"
		if in, ok := have[p.ID]; ok {
			state = "installed"
			if asset, ok := p.Assets[update.Platform()]; ok && asset.SHA256 != "" && asset.SHA256 != in.SHA256 {
				state = "installed, an update is available"
			}
		}
		t.row(p.ID, p.Name, state)
	}
	return t.flush()
}

func storeInstall(id string, yes bool) error {
	catalog, err := addons.Catalog(version)
	if err != nil {
		return err
	}
	var plug *update.Plugin
	for i := range catalog {
		if catalog[i].ID == id {
			plug = &catalog[i]
		}
	}
	if plug == nil {
		return fmt.Errorf("the store has no plugin called %q", id)
	}
	// The warning is a cost the person accepts knowingly: shown every time,
	// and the install does not go on without -yes.
	if plug.Warning != "" {
		fmt.Fprintf(os.Stderr, "%s %s: %s\n", tag(), plug.Name, plug.Warning)
		if !yes {
			return errors.New("re-run with -yes to accept")
		}
	}
	exe, err := ownBinary()
	if err != nil {
		return err
	}
	agents, err := storeAgents()
	if err != nil {
		return err
	}
	// Taken before the install, to tell an agent that was left alone from one
	// that was not there.
	before := agents.List()
	res, err := addons.Install(*plug, version, exe, agents)
	if err != nil {
		return storeError(err)
	}
	fmt.Printf("installed %s %s\n", plug.Name, res.Installed.Version)
	got := map[string]bool{}
	for _, e := range res.Installed.MCP {
		got[e.Agent] = true
	}
	var added, skipped []string
	for _, a := range before.Agents {
		if a.Error != "" || !a.Present {
			continue
		}
		switch {
		case res.Failed[a.ID] != "":
		case got[a.ID]:
			added = append(added, a.ID)
		default:
			skipped = append(skipped, a.ID)
		}
	}
	if len(added) > 0 {
		fmt.Printf("registered with: %s\n", strings.Join(added, ", "))
	}
	if len(skipped) > 0 {
		fmt.Printf("left alone, already had a %q server of their own: %s\n", plug.MCP.Name, strings.Join(skipped, ", "))
	}
	failed := make([]string, 0, len(res.Failed))
	for a := range res.Failed {
		failed = append(failed, a)
	}
	sort.Strings(failed)
	for _, a := range failed {
		fmt.Fprintf(os.Stderr, "%s could not register with %s: %s\n", tag(), a, res.Failed[a])
	}
	return nil
}

func storeRemove(id string) error {
	agents, err := storeAgents()
	if err != nil {
		return err
	}
	if err := addons.Remove(id, agents); err != nil {
		if errors.Is(err, addons.ErrCorruptRecord) {
			// The error already says the files went and the agents' entries
			// were left; it is printed once, by the caller.
			return fmt.Errorf("removed %s's directory, but: %w", id, err)
		}
		return storeError(err)
	}
	fmt.Printf("removed %s\n", id)
	return nil
}

// storeError says plainly what the store's named failures mean.
func storeError(err error) error {
	switch {
	case errors.Is(err, addons.ErrBusy):
		return fmt.Errorf("%w; try again when it has finished", err)
	}
	return err
}
