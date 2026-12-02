package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/auth-com-br/tend/internal/api"
	"github.com/auth-com-br/tend/internal/config"
)

// `tend browser`, the session's browsers from a shell (server/browser.go):
// status names the ones attached, open and select tell them what to do, and
// attach makes this terminal one — it prints each command it is sent, one
// JSON line each — which is what the bridge a browser extension talks
// through will do, and how that road is tried before there is an extension.
func runBrowser(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tend browser status|open <url>|navigate <url>|select on|off|do <op> [json]|attach|launch [url]|bridge")
	}
	if args[0] == "keep" {
		// Before the flags: what follows is the browser's own, which
		// tend's parser would refuse.
		return browserKeep(args[1:])
	}
	fs := flag.NewFlagSet("browser "+args[0], flag.ExitOnError)
	name := sessionFlag(fs)
	label := fs.String("name", "terminal", "attach: what to call this browser in status")
	if err := fs.Parse(hoistFlags(args[1:], map[string]bool{"s": true, "name": true})); err != nil {
		return err
	}
	switch args[0] {
	case "status":
		out, err := apiCall(*name, api.MethodBrowserStatus, nil, false)
		if err != nil {
			return err
		}
		browsers, _ := out["browsers"].([]any)
		if len(browsers) == 0 {
			fmt.Println("no browser attached")
		}
		for _, b := range browsers {
			fmt.Println(b)
		}
		return nil
	case "open":
		if fs.NArg() != 1 {
			return errors.New("usage: tend browser open <url>")
		}
		_, err := apiCall(*name, api.MethodBrowserOpen, map[string]any{"url": fs.Arg(0)}, false)
		return err
	case "navigate":
		if fs.NArg() != 1 {
			return errors.New("usage: tend browser navigate <url>")
		}
		_, err := apiCall(*name, api.MethodBrowserNavigate, map[string]any{"url": fs.Arg(0)}, false)
		return err
	case "do":
		// What an agent's browser_* tools do, from a shell: tend browser do
		// snapshot, tend browser do click '{"ref":"@e3"}'. The answer is
		// printed as the browser gave it.
		if fs.NArg() < 1 || fs.NArg() > 2 {
			return errors.New("usage: tend browser do <op> [json params]   (ops: tabs open navigate snapshot read click type select hover press scroll wait screenshot eval back forward reload tab)")
		}
		params := map[string]any{}
		if fs.NArg() == 2 {
			if err := json.Unmarshal([]byte(fs.Arg(1)), &params); err != nil {
				return fmt.Errorf("tend browser do: params are not a JSON object: %w", err)
			}
		}
		out, err := apiCall(*name, api.MethodBrowserDo, map[string]any{"op": fs.Arg(0), "params": params, "timeout_ms": int64(60000)}, true)
		if err != nil {
			return err
		}
		if s, ok := out["result"].(string); ok {
			fmt.Println(s)
			return nil
		}
		// A snapshot or a page's words: the text, as an agent reads it.
		if m, ok := out["result"].(map[string]any); ok {
			if s, ok := m["text"].(string); ok {
				fmt.Println(s)
				return nil
			}
		}
		return printJSON(out["result"])
	case "select":
		on := fs.Arg(0)
		if on != "on" && on != "off" {
			return errors.New("usage: tend browser select on|off")
		}
		_, err := apiCall(*name, api.MethodBrowserSelect, map[string]any{"on": on == "on"}, false)
		return err
	case "attach":
		return browserAttach(*name, *label)
	case "bridge":
		return runBrowserBridge()
	case "launch":
		cfg, _ := config.LoadLenient()
		used, err := launchTendBrowser(*name, remoteHost, cfg.Browser.Program, fs.Arg(0))
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s opened %s with tend's extension, for session %q\n", tag(), used, *name)
		return nil
	}
	return fmt.Errorf("tend browser: %q is not status, open, navigate, select, do, attach, launch or bridge", args[0])
}

// browserAttach holds a browser.attach stream open and prints what comes.
func browserAttach(session, label string) error {
	conn, err := dialAPI(session)
	if err != nil {
		return err
	}
	defer conn.Close()
	req, _ := json.Marshal(map[string]any{"id": "attach", "method": api.MethodBrowserAttach,
		"params": map[string]any{"name": label}})
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return err
	}
	r := bufio.NewReader(conn)
	first, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.Contains(first, "browser_attached") {
		return fmt.Errorf("attach: %s", strings.TrimSpace(first))
	}
	fmt.Fprintf(os.Stderr, "%s attached as %q; commands follow, one a line\n", tag(), label)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil
		}
		fmt.Print(line)
	}
}
