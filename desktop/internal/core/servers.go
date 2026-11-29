package core

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/machines"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/sidebar"
	"github.com/auth-com-br/tend/internal/transport"
)

// The servers screen: the machines tend can work on, and the way to one.
//
// The list is the terminal's own — herdr's saved SSH endpoints, `tend
// machine` (internal/machines) — so a machine saved here is one `tend
// machine list` shows, and the other way round. It keeps a label, an ssh
// target and a session there; keys and passwords stay OpenSSH's.
//
// Choosing a machine opens a window of its own on it, as the owner chose
// over moving this window between machines (the TUI's way, its sidebar of
// machines): two machines side by side, and each window as simple as a
// window on one session. At start, when machines are saved and the settings
// say to ask ([desktop] servers_at_start), the window opens on this screen;
// choosing another machine there opens its window and closes this one.

const panelServers = "servers"

// Place is where a window's session is: a session on this machine when Host
// is empty, else one reached over ssh at Host. Label and ID are the saved
// machine's, when it is one.
type Place struct {
	Host    string
	Session string
	Label   string
	ID      string
}

// Remote reports whether the session is on another machine.
func (p Place) Remote() bool { return p.Host != "" }

// Name is what the window calls the machine: its label, else its target.
func (p Place) Name() string {
	if p.Label != "" {
		return p.Label
	}
	return p.Host
}

// localServer is the id of this computer's row.
const localServer = "local"

// ServersState is the screen as QML draws it.
type ServersState struct {
	Rows []ServerRow `json:"rows"`
	// Start is the screen opened as the window opens, to choose where to
	// work: it offers to stay, and to stop asking.
	Start   bool   `json:"start,omitempty"`
	Message string `json:"message,omitempty"`
	Busy    bool   `json:"busy,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	// Terminal is an add that needs a person to answer ssh or the
	// installer: the command, offered to run in a tab.
	Terminal string `json:"terminal,omitempty"`
	// Remote is a window on another machine, which cannot run that tab:
	// it would run on the far machine.
	Remote bool `json:"remote,omitempty"`
	// Path is the file the machines are saved in.
	Path string `json:"path"`
}

// ServerRow is one machine.
type ServerRow struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Target  string `json:"target,omitempty"`
	Session string `json:"session"`
	Enabled bool   `json:"enabled"`
	Local   bool   `json:"local,omitempty"`
	// Here is the machine this window is on.
	Here bool `json:"here,omitempty"`
	// Status is "checking", "ready", "unreachable" or "off"; Detail what
	// was found there, or why it could not be reached.
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// ServersAction is what the screen asks for: Do "reload", "add" (Target,
// Label, Session), "terminal" (the add, in a tab), "rename" (ID, Label),
// "toggle" (ID), "remove" (ID, after asking), "answer" (Yes), "connect"
// (ID), or "stay" (Remember: stop asking at start). The machine's id goes
// as "machine": every call's "id" is read as a number first (main.go's
// dispatch), and a saved machine's is text.
type ServersAction struct {
	Do       string `json:"do"`
	ID       string `json:"machine"`
	Label    string `json:"label"`
	Target   string `json:"target"`
	Session  string `json:"session"`
	Yes      bool   `json:"yes"`
	Remember bool   `json:"remember"`
}

type serversScreen struct {
	state   ServersState
	catalog machines.Catalog
	// probes are what was found of each machine, by id.
	probes map[string]serverProbe
	// seq tells a probe's answer from one for a list read since.
	seq int
	// add is the last add asked for, which "terminal" runs.
	add ServersAction
}

type serverProbe struct{ status, detail string }

// probeTimeout bounds a check of one machine: ssh's own ConnectTimeout is
// 10s (transport.WatchArgv), and the far side's tend may have to start its
// server first.
var probeTimeout = 25 * time.Second

// AskServerAtStart reports whether a window opening with nothing said of
// where should ask: the settings say to, and there is a machine to choose.
func AskServerAtStart(cfg config.Config) bool {
	if !cfg.Desktop.AsksServerAtStart() {
		return false
	}
	c, err := machines.Load()
	return err == nil && len(c.Enabled()) > 0
}

// OpenServers opens the servers screen; start says it is the window's
// first, choosing where to work.
func (s *Session) OpenServers(start bool) {
	s.OpenPanel(panelServers)
	s.mu.Lock()
	if v := s.tools.servers; v != nil {
		v.state.Start = start
	}
	s.mu.Unlock()
	s.stateChanged()
}

// loadServers reads the saved machines again and checks each one that is on.
func (s *Session) loadServers(message string) {
	c, err := machines.Load()
	path, _ := machines.Path()
	s.mu.Lock()
	v := s.tools.servers
	if v == nil {
		s.mu.Unlock()
		return
	}
	v.seq++
	seq := v.seq
	v.state.Path = path
	v.state.Message = message
	if err != nil {
		v.state.Message = "could not read the machines: " + err.Error()
	}
	v.catalog = c
	probes := map[string]serverProbe{}
	var check []machines.Machine
	for _, m := range c.Machines {
		switch {
		case !m.Enabled:
			probes[m.ID] = serverProbe{status: "off"}
		case s.isHereLocked(m):
			probes[m.ID] = serverProbe{status: "ready", detail: summary(s.snap)}
		default:
			probes[m.ID] = serverProbe{status: "checking"}
			check = append(check, m)
		}
	}
	v.probes = probes
	s.mu.Unlock()
	s.stateChanged()
	for _, m := range check {
		go s.probeServer(v, seq, m)
	}
}

// isHereLocked reports whether this window is on m. The caller holds the
// lock.
func (s *Session) isHereLocked(m machines.Machine) bool {
	if !s.place.Remote() {
		return false
	}
	if s.place.ID != "" {
		return s.place.ID == m.ID
	}
	return s.place.Host == m.Target && s.place.Session == m.Session
}

// probeServer connects to a machine the way its window would, reads what is
// there, and lets go. The connection asks for nothing but a snapshot: it is
// a look, not a client.
func (s *Session) probeServer(v *serversScreen, seq int, m machines.Machine) {
	type result struct {
		snap proto.SessionSnapshot
		err  error
	}
	done := make(chan result, 1)
	go func() {
		c, err := OpenRemoteSession(m.Target, m.Session, quietHandler{})
		if err != nil {
			done <- result{err: err}
			return
		}
		defer c.Close()
		snap, err := c.Snapshot()
		done <- result{snap: snap, err: err}
	}()
	var p serverProbe
	select {
	case r := <-done:
		if r.err != nil {
			p = serverProbe{status: "unreachable", detail: strings.TrimPrefix(r.err.Error(), m.Target+": ")}
		} else {
			p = serverProbe{status: "ready", detail: summary(r.snap)}
		}
	case <-time.After(probeTimeout):
		p = serverProbe{status: "unreachable", detail: "no answer in " + probeTimeout.String()}
	}
	s.mu.Lock()
	if s.tools.servers == v && v.seq == seq {
		v.probes[m.ID] = p
	}
	s.mu.Unlock()
	s.stateChanged()
}

// summary is what a machine's session has: its spaces and its agents, the
// ones working and the ones waiting for somebody.
func summary(snap proto.SessionSnapshot) string {
	agents, working, waiting := 0, 0, 0
	for _, p := range snap.Panes {
		if p.Agent == "" || !p.Running {
			continue
		}
		agents++
		switch sidebar.DisplayState(p) {
		case "working":
			working++
		case "blocked":
			waiting++
		}
	}
	out := plural(len(snap.Workspaces), "space")
	if agents > 0 {
		out += " · " + plural(agents, "agent")
		if working > 0 {
			out += fmt.Sprintf(", %d working", working)
		}
		if waiting > 0 {
			out += fmt.Sprintf(", %d waiting for you", waiting)
		}
	}
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// quietHandler is a connection that only looks: nothing it hears is shown.
type quietHandler struct{}

func (quietHandler) Disconnected()             {}
func (quietHandler) Event(proto.Event)         {}
func (quietHandler) PaneOutput(uint64, []byte) {}

// serversStateLocked is the screen now. The caller holds the lock.
func (s *Session) serversStateLocked() *ServersState {
	v := s.tools.servers
	if v == nil {
		return nil
	}
	st := v.state
	local := ServerRow{ID: localServer, Label: "This computer", Session: transport.DefaultSessionName, Enabled: true, Local: true, Status: "ready"}
	if !s.place.Remote() {
		local.Session, local.Here, local.Detail = s.name, true, summary(s.snap)
	}
	st.Rows = []ServerRow{local}
	for _, m := range v.catalog.Machines {
		p := v.probes[m.ID]
		st.Rows = append(st.Rows, ServerRow{
			ID: m.ID, Label: m.Label, Target: m.Target, Session: m.Session, Enabled: m.Enabled,
			Here: s.isHereLocked(m), Status: p.status, Detail: p.detail,
		})
	}
	return &st
}

func (s *Session) serversSay(msg string) {
	s.mu.Lock()
	if v := s.tools.servers; v != nil {
		v.state.Message, v.state.Busy = msg, false
	}
	s.mu.Unlock()
	s.stateChanged()
}

// editMachines changes the saved machines and saves them, reading them
// first: `tend machine` in a terminal may have changed the file since the
// screen read it.
func (s *Session) editMachines(said string, change func(*machines.Catalog) error) error {
	c, err := machines.Load()
	if err == nil {
		err = change(&c)
	}
	if err == nil {
		err = c.Save()
	}
	if err != nil {
		s.serversSay(err.Error())
		return nil
	}
	s.loadServers(said)
	return nil
}

// addMu keeps adds one at a time: each probes, and may install, tend on a
// machine.
var addMu sync.Mutex

// Servers does what the screen asks.
func (s *Session) Servers(act ServersAction) error {
	s.mu.Lock()
	v := s.tools.servers
	s.mu.Unlock()
	if v == nil {
		return nil
	}
	switch act.Do {
	case "reload":
		s.loadServers("")
	case "answer":
		return s.answer(act.Yes, func() { v.state.Confirm = "" })
	case "add":
		return s.addServer(v, act)
	case "terminal":
		return s.addServerInTerminal(v)
	case "rename":
		return s.editMachines("renamed", func(c *machines.Catalog) error { return c.Rename(act.ID, act.Label) })
	case "toggle":
		return s.editMachines("", func(c *machines.Catalog) error {
			m, err := c.Find(act.ID)
			if err == nil {
				m.Enabled = !m.Enabled
			}
			return err
		})
	case "remove":
		label := act.ID
		for _, m := range v.catalog.Machines {
			if m.ID == act.ID {
				label = m.Label
			}
		}
		// Asked first, though nothing there is touched: its sessions keep
		// running, and only the way to them here is forgotten.
		s.ask("forget "+label+"? Its sessions there keep running.",
			func(q string) { v.state.Confirm = q },
			func() error {
				return s.editMachines("forgot "+label, func(c *machines.Catalog) error { return c.Remove(act.ID) })
			})
	case "connect":
		return s.connectServer(v, act.ID)
	case "stay":
		if act.Remember {
			if err := config.Set("desktop", "servers_at_start", config.Quote("here")); err != nil {
				return err
			}
			if err := s.ReloadSettings(); err != nil {
				return err
			}
		}
		s.OpenPanel("")
	}
	return nil
}

// addServer saves a machine the way `tend machine add` does — by running
// it: it is that command that checks tend is there, in the version this one
// talks to, before anything is saved, and a machine saved unready would be a
// row that fails each time it is chosen. When the machine needs a person
// (a host key to accept, tend to install), the command is offered to run in
// a tab, where they can answer.
func (s *Session) addServer(v *serversScreen, act ServersAction) error {
	target, label := strings.TrimSpace(act.Target), strings.TrimSpace(act.Label)
	session := strings.TrimSpace(act.Session)
	if session == "" {
		session = transport.DefaultSessionName
	}
	if target == "" {
		s.serversSay("an ssh target is needed: user@host, or a Host of ~/.ssh/config")
		return nil
	}
	if label == "" {
		label = target
	}
	s.mu.Lock()
	v.add = ServersAction{Target: target, Label: label, Session: session}
	v.state.Busy, v.state.Terminal = true, ""
	v.state.Message = "checking " + target + "…"
	tendPath := s.tendPath
	s.mu.Unlock()
	s.stateChanged()

	go func() {
		addMu.Lock()
		defer addMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, tendPath, "machine", "add", target, "-label", label, "-session", session)
		out, err := cmd.CombinedOutput()
		said := strings.TrimSpace(string(out))
		if err == nil {
			s.loadServers("saved " + label)
			return
		}
		if said == "" {
			said = err.Error()
		}
		said = strings.TrimPrefix(said, "tend: ")
		s.mu.Lock()
		v.state.Busy = false
		v.state.Message = explainSSH(fmt.Errorf("%s", said))
		if needsPerson(said) {
			v.state.Terminal = terminalAdd(v.add)
		}
		s.mu.Unlock()
		s.stateChanged()
	}()
	return nil
}

// needsPerson reports whether an add failed on a question only a person
// can answer: a host key not known yet, or tend to install there.
func needsPerson(said string) bool {
	low := strings.ToLower(said)
	for _, w := range []string{"interactive terminal", "host key verification failed", "permission denied"} {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

// terminalAdd is the add as a shell command, run in a tab: ssh first, so a
// host key is asked about where it can be answered, then tend's add, which
// asks before installing tend there.
func terminalAdd(a ServersAction) string {
	return "ssh " + shellQuote(a.Target) + " true && tend machine add " + shellQuote(a.Target) +
		" -label " + shellQuote(a.Label) + " -session " + shellQuote(a.Session)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// addServerInTerminal runs the add in a new tab of the space shown, for a
// person to answer what it asks. Only in a window on this computer: in one
// on another machine, the tab would run there.
func (s *Session) addServerInTerminal(v *serversScreen) error {
	s.mu.Lock()
	cmd, remote := v.state.Terminal, s.place.Remote()
	s.mu.Unlock()
	if cmd == "" {
		return nil
	}
	if remote {
		s.serversSay("add it from a window on this computer: a tab here runs on " + s.place.Name())
		return nil
	}
	s.mu.Lock()
	c, ws := s.client, s.workspace
	s.mu.Unlock()
	if ws == 0 {
		if err := s.ensurePane(); err != nil {
			return err
		}
		s.mu.Lock()
		ws = s.workspace
		s.mu.Unlock()
	}
	tab, _, err := c.NewTab(ws, "add server", proto.PaneSpec{Command: []string{"/bin/sh", "-c", cmd + "; echo; echo 'done: the servers screen (Ctrl+Shift+M) shows it'; exec \"${SHELL:-/bin/sh}\""}})
	if err != nil {
		s.serversSay("could not open the tab: " + err.Error())
		return nil
	}
	s.OpenPanel("")
	return s.ShowTab(tab)
}

// connectServer opens a window on a machine. At start, this window, which
// was only asking where to go, closes behind it.
func (s *Session) connectServer(v *serversScreen, id string) error {
	s.mu.Lock()
	start := v.state.Start
	var place Place
	here := false
	if id == localServer {
		place = Place{Session: transport.DefaultSessionName}
		here = !s.place.Remote()
	} else {
		found := false
		for _, m := range v.catalog.Machines {
			if m.ID == id {
				place, found = Place{Host: m.Target, Session: m.Session, Label: m.Label, ID: m.ID}, true
				here = s.isHereLocked(m)
			}
		}
		if !found {
			s.mu.Unlock()
			return fmt.Errorf("no saved machine %s", id)
		}
	}
	open, quit := s.OpenServerWindow, s.Quit
	s.mu.Unlock()
	if here {
		// This window is on it already.
		s.OpenPanel("")
		return nil
	}
	if open == nil {
		return fmt.Errorf("this window cannot open another")
	}
	s.mu.Lock()
	v.state.Busy, v.state.Message = true, "opening "+place.Name()+"…"
	s.mu.Unlock()
	s.stateChanged()
	if err := open(place); err != nil {
		s.serversSay(err.Error())
		return nil
	}
	if start && quit != nil {
		quit()
		return nil
	}
	s.OpenPanel("")
	s.status(place.Name() + " is open in a window of its own")
	return nil
}

// remoteDockErr is a dock tab that reads this computer's disk, in a window
// on another machine: the files, and the project each of issues, errors and
// tickets finds from its folder, are the far machine's, which this window
// cannot read yet.
func (s *Session) remoteDockErr(tab string) error {
	if !s.place.Remote() || !spaceTabs[tab] {
		return nil
	}
	return fmt.Errorf("%s reads the project's folder on this computer, and this window is on %s: not in a window on another machine yet", tab, s.place.Name())
}

// Place is where the session is.
func (s *Session) Place() Place { return s.place }

// machineLabelLocked is the machine's name for the window's title, empty on
// this computer. The caller holds the lock.
func (s *Session) machineLabelLocked() string {
	if !s.place.Remote() {
		return ""
	}
	return s.place.Name()
}
