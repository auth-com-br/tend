package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/auth-com-br/tend/internal/privacy"
	"github.com/auth-com-br/tend/internal/proto"
	"github.com/auth-com-br/tend/internal/sidebar"
	"github.com/auth-com-br/tend/internal/ui"
)

// State is what the window shows besides the terminals' contents: the
// sidebar's two lists, the tabs of the space shown, and where each pane goes.
// It crosses to QML as JSON, small and only when something changes; the
// panes' contents, which change all the time, never go this way.
type State struct {
	Session string `json:"session"`
	// Privacy is names hidden for a recording: the session's are aliases
	// already, and the WhatsApp screens blur their contacts (privacy.go).
	Privacy bool `json:"privacy,omitempty"`
	// Machine is the machine the session is on, by its label, when it is
	// not this one (servers.go).
	Machine string `json:"machine,omitempty"`
	Spaces  []Row  `json:"spaces"`
	Agents  []Row  `json:"agents"`
	Grouped bool   `json:"grouped"`
	// AgentOrder is how the agents are listed: "active" (herdr's priority
	// — what needs you, then what finished unseen, then what works, then
	// the idle; the latest change first in each), "all" (the session's
	// order) or "tab" (the session's, under their tabs).
	AgentOrder string `json:"agentOrder"`
	// Company is the company the sidebar shows, by name, "" for every
	// space; Companies how many the session has; CompaniesOffered whether
	// the server has companies at all; WaitingElsewhere how many agents
	// want the person in spaces the company hides (companies.go).
	// DimUnfocused and SidebarRight are the TUI's [ui] dim_unfocused and
	// sidebar_side = "right", which the window wears too.
	DimUnfocused bool `json:"dimUnfocused,omitempty"`
	SidebarRight bool `json:"sidebarRight,omitempty"`
	// Find is the find bar, while it is open (find.go).
	Find *FindState `json:"find,omitempty"`
	// SendBox is F2's box, while it is open (relay.go).
	SendBox *SendBoxState `json:"sendBox,omitempty"`
	// Synced is whether what is typed goes to every pane of the tab shown.
	Synced           bool      `json:"synced,omitempty"`
	Company          string    `json:"company,omitempty"`
	Companies        int       `json:"companies"`
	CompaniesOffered bool      `json:"companiesOffered,omitempty"`
	WaitingElsewhere int       `json:"waitingElsewhere,omitempty"`
	Waiting          int       `json:"waiting"`
	Workspace        uint64    `json:"workspace"`
	Tabs             []TabRow  `json:"tabs"`
	Panes            []PaneBox `json:"panes"`
	Focus            uint64    `json:"focus"`
	AreaCols         int       `json:"areaCols"`
	AreaRows         int       `json:"areaRows"`
	// SideCols and SideRows are the side's area a docked terminal tab is
	// laid out in.
	SideCols int `json:"sideCols,omitempty"`
	SideRows int `json:"sideRows,omitempty"`
	// NewAgents are the agents installed on the server's machine, which
	// the new-tab menu offers.
	NewAgents []NewAgent `json:"newAgents"`
	// Menu is the menu open, Prompt the line the window asks for, Panel the
	// screen the global menu opened: this window's, never the session's.
	Menu   *MenuState `json:"menu,omitempty"`
	Prompt *Prompt    `json:"prompt,omitempty"`
	Panel  string     `json:"panel,omitempty"`
	Zoomed bool       `json:"zoomed,omitempty"`
	// Update is a newer release the server found, for the menu's mark.
	Update string `json:"update,omitempty"`
	// ServerOlder is a running server older than the tend this AppImage
	// carries, which the palette offers to replace ("Restart the server to
	// finish updating"); the panes' programs keep running through it.
	ServerOlder bool `json:"serverOlder,omitempty"`
	// SelfUpdate is a newer release of the window, its tend and its
	// plugins, which the status line, the palette and the about screen
	// offer (updater.go); while it is installed, its step. Not Update,
	// which is already the server's release notes' mark.
	SelfUpdate *UpdateState `json:"selfUpdate,omitempty"`
	// Sandbox is the offer to allow the browser's sandbox where Ubuntu
	// blocks it (sandbox.go): while it is here, a browser tab shows the
	// offer instead of a page, and the palette has "Allow the browser".
	Sandbox *SandboxState `json:"sandbox,omitempty"`
	// Pinned is a window kept on one tab: no sidebar, no dock, only its tab.
	Pinned bool `json:"pinned,omitempty"`
	// Toasts are the cards up now.
	Toasts []Toast `json:"toasts,omitempty"`
	// Theme is the window's colours.
	Theme Theme `json:"theme"`
	// Buttons is where the window's own title bar puts its buttons.
	Buttons ButtonLayout `json:"buttons"`
	// Settings is the settings screen, while it is open.
	Settings *SettingsState `json:"settings,omitempty"`
	// Spending is the spending screen, while it is open, and Spent what
	// the agents open now have cost, for the status line.
	Spending *SpendingState `json:"spending,omitempty"`
	Spent    float64        `json:"spent,omitempty"`
	// Agenda is the agenda's screen, while it is open (agenda.go).
	Agenda *AgendaState `json:"agenda,omitempty"`
	// Messenger is the WhatsApp screen, while it is open: the dock's tab's
	// state, drawn large (whatsapp.go).
	Messenger *WhatsAppState `json:"messenger,omitempty"`
	// The global menu's tools' screens, each while it is open (tools.go).
	MCP             *MCPState       `json:"mcp,omitempty"`
	Perm            *PermState      `json:"perm,omitempty"`
	AgentsScreen    *AgentsState    `json:"agentsScreen,omitempty"`
	Sessions        *SessionsState  `json:"sessions,omitempty"`
	Context         *ContextState   `json:"context,omitempty"`
	About           *AboutState     `json:"about,omitempty"`
	Notes           *NotesState     `json:"notes,omitempty"`
	Phone           *PhoneState     `json:"phone,omitempty"`
	Servers         *ServersState   `json:"servers,omitempty"`
	CompaniesScreen *CompaniesState `json:"companiesScreen,omitempty"`
	Store           *StoreState     `json:"store,omitempty"`
	// Dock is the right side, while it is open; DockWidth the width its
	// panel was last dragged to, kept between runs (0, its own).
	Dock      *DockState `json:"dock,omitempty"`
	DockWidth int        `json:"dockWidth,omitempty"`
	// Docs are the document tabs of the space shown, and Doc the one in
	// view, whole; nil while the terminals are.
	Docs []DocTab `json:"docs,omitempty"`
	Doc  *Doc     `json:"doc,omitempty"`
	// Split is the tab docked beside the main area in the space shown, and
	// SideDoc the document docked there, in full (split.go).
	Split   *Split `json:"split,omitempty"`
	SideDoc *Doc   `json:"sideDoc,omitempty"`
	// Chats are the conversations of the panes shown as chat, by the
	// pane's id as text: {messages, more, available} (chat.go).
	Chats map[string]json.RawMessage `json:"chats,omitempty"`
	// Editors are the file editors open in every space (editor.go).
	Editors []EditorTab `json:"editors,omitempty"`
}

// MenuState is a menu as QML draws it.
type MenuState struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
	X     int      `json:"x"`
	Y     int      `json:"y"`
}

// NewAgent is an agent the new-tab menu can start.
type NewAgent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Row is one sidebar entry, from the same ui.SidebarRow the TUI draws, so
// the two lists say the same things in the same order. The tokens are kept
// as they are resolved (text and kind), for QML to style.
type Row struct {
	Kind      string    `json:"kind"`
	Label     string    `json:"label"`
	Trailing  string    `json:"trailing,omitempty"`
	State     string    `json:"state,omitempty"`
	Running   bool      `json:"running,omitempty"`
	Active    bool      `json:"active,omitempty"`
	Folded    bool      `json:"folded,omitempty"`
	Depth     int       `json:"depth"`
	Group     string    `json:"group,omitempty"`
	Pane      uint64    `json:"pane,omitempty"`
	Tab       uint64    `json:"tab,omitempty"`
	Workspace uint64    `json:"workspace,omitempty"`
	Lines     [][]Token `json:"lines,omitempty"`
	// Space and Agent are the row as the window lays it out (sidebar.qml):
	// what it says, field by field, rather than the TUI's tokens laid in
	// columns of a terminal. The tokens stay, for the settings' own layout.
	Space *SpaceCard `json:"space,omitempty"`
	Agent *AgentCard `json:"agent,omitempty"`
}

// SpaceCard is a space in the window's sidebar.
type SpaceCard struct {
	// Name is the space's, or its folder's when it has none.
	Name string `json:"name"`
	// Folder is where it is, the home folder as ~.
	Folder string `json:"folder,omitempty"`
	Branch string `json:"branch,omitempty"`
	Ahead  int    `json:"ahead,omitempty"`
	Behind int    `json:"behind,omitempty"`
	// Agents are the agents running in it; Working, Waiting and Done how
	// many are working, waiting for the person, or finished and unseen.
	Agents int `json:"agents,omitempty"`
	// Terminals are its terminals, one entry each, for their icons on the
	// space's card: the agent running in it (claude, codex…), or "" for a
	// shell. The agents come first, in the order of its tabs, so that the
	// three the card has room for are the ones worth seeing.
	Terminals []string `json:"terminals,omitempty"`
	Working   int      `json:"working,omitempty"`
	Waiting   int      `json:"waiting,omitempty"`
	Done      int      `json:"done,omitempty"`
}

// AgentCard is an agent in the window's sidebar.
type AgentCard struct {
	// Kind is the agent (claude, codex…), Name what to call it.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Doing is what its terminal title says it is doing, or the name the
	// person gave the pane.
	Doing string `json:"doing,omitempty"`
	// Where is its space and tab.
	Where string `json:"where,omitempty"`
	// StateText is the state in words: a hook's own label when it gave one.
	StateText    string `json:"stateText,omitempty"`
	Cost         string `json:"cost,omitempty"`
	Context      int    `json:"context"`
	ContextLevel uint8  `json:"contextLevel,omitempty"`
}

// Token is one resolved sidebar token.
type Token struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Level uint8  `json:"level,omitempty"`
}

// TabRow is a tab of the space shown.
type TabRow struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
	// State is the most urgent state of an agent in it, for the tab's mark,
	// and Agent that agent (claude, codex…), for its icon before the name.
	State string `json:"state,omitempty"`
	Agent string `json:"agent,omitempty"`
}

// tabRow is a tab as the tab bar draws it: its mark the most urgent state
// of an agent in it, its icon that agent's — or the first agent's, when
// none is in a state that asks for the eye.
func tabRow(t proto.TabInfo, info map[uint64]proto.PaneInfo, active bool) TabRow {
	tr := TabRow{ID: t.ID, Name: t.Name, Active: active}
	if tr.Name == "" {
		tr.Name = "tab"
	}
	best := 0
	for _, id := range t.Panes {
		p := info[id]
		if p.Agent == "" {
			continue
		}
		state := sidebar.DisplayState(p)
		if pr := sidebar.AttentionPriority(state, p.Running); pr > best {
			best, tr.State, tr.Agent = pr, state, p.Agent
		}
		if tr.Agent == "" {
			tr.Agent = p.Agent
		}
	}
	return tr
}

// PaneBox is where a pane goes in the panes' area, in cells.
type PaneBox struct {
	Pane    uint64 `json:"pane"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Cols    int    `json:"cols"`
	Rows    int    `json:"rows"`
	Title   string `json:"title,omitempty"`
	Agent   string `json:"agent,omitempty"`
	State   string `json:"state,omitempty"`
	Focused bool   `json:"focused"`
	// Side is a pane of the terminal tab docked beside (split.go): its X
	// and Y are in the side's area.
	Side bool `json:"side,omitempty"`
	// Scroll is how far back the pane is shown, 0 live, of History lines.
	Scroll  int `json:"scroll,omitempty"`
	History int `json:"history,omitempty"`
	// Images are the images its program drew, to lay over it (graphics.go).
	Images []PaneImage `json:"images,omitempty"`
	// ChatAble is a pane whose agent's conversation can be shown as a
	// chat (only Claude Code's so far); Chat is it shown so (chat.go).
	ChatAble bool `json:"chatAble,omitempty"`
	Chat     bool `json:"chat,omitempty"`
	// ACP is a chat pane (`tend acp`): its chat is its agent's own, and
	// its terminal only the helper's log.
	ACP bool `json:"acp,omitempty"`
}

var rowKinds = map[ui.SidebarKind]string{
	ui.SidebarHeading:    "heading",
	ui.SidebarSpace:      "space",
	ui.SidebarAgent:      "agent",
	ui.SidebarGroup:      "tab",
	ui.SidebarSpaceGroup: "group",
	ui.SidebarAction:     "action",
	ui.SidebarBlank:      "blank",
	ui.SidebarMachine:    "machine",
}

var tokenKinds = map[ui.TokenKind]string{
	ui.TokenStateIcon: "stateIcon",
	ui.TokenStateText: "stateText",
	ui.TokenPrimary:   "primary",
	ui.TokenSecondary: "secondary",
	ui.TokenValue:     "value",
	ui.TokenGitStatus: "git",
	ui.TokenGauge:     "gauge",
}

func rowOf(r ui.SidebarRow) Row {
	out := Row{
		Kind: rowKinds[r.Kind], Label: r.Label, Trailing: r.Trailing, State: r.State,
		Running: r.Running, Active: r.Active, Folded: r.Folded, Depth: r.Depth, Group: r.Group,
		Pane: r.Pane, Tab: r.Tab, Workspace: r.Workspace,
	}
	for _, line := range r.Lines {
		var toks []Token
		for _, t := range line {
			text := t.Text
			if t.Kind == ui.TokenGitStatus {
				text = gitStatus(t.Ahead, t.Behind)
			}
			if text == "" {
				continue
			}
			toks = append(toks, Token{Kind: tokenKinds[t.Kind], Text: text, Level: t.Level})
		}
		if len(toks) > 0 {
			out.Lines = append(out.Lines, toks)
		}
	}
	return out
}

func gitStatus(ahead, behind int) string {
	var b strings.Builder
	if ahead > 0 {
		b.WriteString("↑")
		b.WriteString(strconv.Itoa(ahead))
	}
	if behind > 0 {
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		b.WriteString("↓")
		b.WriteString(strconv.Itoa(behind))
	}
	return b.String()
}

// State is what the window shows now.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noteFocusLocked()
	snap := &s.snap
	names := s.namesLocked()
	view := sidebar.View{
		UI: s.ui, Snap: snap, Company: s.company,
		Workspace: s.workspace, Tab: s.tab, Focus: s.focus,
		Grouped: s.grouped, Now: time.Now(), Names: sidebarNames(names),
	}
	st := State{
		Session: s.name, Machine: s.machineLabelLocked(), Grouped: s.grouped, AgentOrder: agentOrder(s.ui.AgentPanelSort, s.grouped),
		Workspace: s.workspace, Focus: s.focus,
		AreaCols: s.areaCols, AreaRows: s.areaRows, Privacy: names.On(),
	}
	if m := s.menu; m != nil {
		ms := &MenuState{Title: m.Title, X: m.X, Y: m.Y}
		for _, it := range m.Items {
			ms.Items = append(ms.Items, it.Label)
		}
		st.Menu = ms
	}
	st.Prompt = s.prompt
	st.SendBox = s.sendBoxStateLocked()
	st.Panel = s.panel
	st.Zoomed = s.zoom != 0
	st.Synced = s.synced[s.tab]
	st.DimUnfocused, st.SidebarRight = s.ui.DimUnfocused, s.ui.SidebarSide == "right"
	if f := s.find; f != nil {
		fs := f.state
		st.Find = &fs
	}
	st.Pinned = s.pinned != 0
	st.Theme = s.theme
	st.Buttons = s.buttonsLocked()
	st.Dock = s.dockStateLocked()
	st.DockWidth = s.dockWidth
	for _, d := range s.docs.list {
		if d.Workspace == s.workspace {
			st.Docs = append(st.Docs, DocTab{ID: d.ID, Kind: d.Kind, Title: d.Title, Workspace: d.Workspace, Dirty: d.Dirty})
			if d.ID == s.docs.active {
				doc := d
				st.Doc = &doc
			}
		}
	}
	if sp, ok := s.splits[s.workspace]; ok {
		st.Split = &sp
		if sp.Kind == "doc" {
			for _, d := range s.docs.list {
				if d.ID == sp.ID {
					doc := d
					st.SideDoc = &doc
				}
			}
			if st.Doc != nil && st.Doc.ID == sp.ID {
				st.Doc = nil // drawn on the side, not twice
			}
		}
	}
	st.Editors = s.editorsLocked()
	if s.panel == "settings" {
		st.Settings = s.settingsStateLocked()
	}
	if s.panel == "spending" {
		st.Spending = s.spendingStateLocked(view.Now)
	}
	if s.panel == panelAgenda {
		st.Agenda = s.agendaStateLocked(view.Now)
	}
	if s.panel == panelWhatsApp {
		st.Messenger = s.whatsAppStateLocked()
	}
	st.Spent = s.liveCostLocked()
	s.toolStateLocked(&st)
	s.companyHeadingLocked(&st)
	st.Toasts = append([]Toast(nil), s.notes.shown...)
	if s.snap.Update != nil {
		st.Update = s.snap.Update.Ready
	}
	st.ServerOlder = s.serverOlderLocked()
	st.Sandbox = s.sandboxStateLocked()
	st.SelfUpdate = s.updateStateLocked()
	for _, a := range s.catalog {
		// Installed, and agents rather than the memory tools the catalog
		// lists with them, as the TUI's installedAgents.
		if a.Installed && a.Kind != "memory" {
			st.NewAgents = append(st.NewAgents, NewAgent{ID: a.ID, Name: a.Name})
		}
	}
	for _, r := range view.SpaceRows(sidebar.SpaceSource{Snap: snap, Folded: s.folded, Current: s.workspace}) {
		st.Spaces = append(st.Spaces, rowOf(r))
	}
	for _, r := range view.AgentRows("") {
		st.Agents = append(st.Agents, rowOf(r))
	}
	info := sidebar.PaneIndex(snap)
	cards(st.Spaces, st.Agents, snap, info, view.Now, names)
	for _, p := range snap.Panes {
		if p.Agent != "" && p.Running && sidebar.DisplayState(p) == "blocked" {
			st.Waiting++
		}
	}
	if ws, ok := workspaceIn(*snap, s.workspace); ok {
		for _, t := range ws.Tabs {
			if s.pinned != 0 && t.ID != s.pinned {
				continue
			}
			row := tabRow(t, info, t.ID == s.tab)
			if t.Name != "" {
				row.Name = names.Tab(t)
			}
			st.Tabs = append(st.Tabs, row)
		}
	}
	sideOf := make(map[uint64]bool, len(s.sideRects))
	for _, r := range s.sideRects {
		sideOf[r.Pane] = true
	}
	if len(s.sideRects) > 0 {
		st.SideCols, st.SideRows = s.sideCols, s.sideRows
	}
	for _, r := range s.shownRectsLocked() {
		p := info[r.Pane]
		title := sidebar.StrippedTerminalTitle(names.Pane(p))
		box := PaneBox{
			Pane: r.Pane, X: r.X, Y: r.Y, Cols: r.Cols, Rows: r.Rows,
			Title: title, Agent: p.Agent, State: sidebar.DisplayState(p),
			Focused: r.Pane == s.focus, Side: sideOf[r.Pane],
			ChatAble: p.Agent == "claude" || p.Chat, Chat: s.chats[r.Pane] != nil, ACP: p.Chat,
		}
		if cp := s.chats[r.Pane]; cp != nil && cp.raw != nil {
			if st.Chats == nil {
				st.Chats = map[string]json.RawMessage{}
			}
			st.Chats[strconv.FormatUint(r.Pane, 10)] = cp.raw
		}
		if pv := s.panes[r.Pane]; pv != nil && pv.scroll != nil {
			box.Scroll, box.History = pv.offset, pv.history
		}
		rows := r.Rows
		if pv := s.panes[r.Pane]; pv != nil && pv.rows > 0 {
			rows = pv.rows
		}
		box.Images = s.paneImagesLocked(r.Pane, rows)
		st.Panes = append(st.Panes, box)
	}
	hideNamesInState(&st, names)
	return st
}

// StateJSON is State as QML reads it.
func (s *Session) StateJSON() []byte {
	b, _ := json.Marshal(s.State())
	return b
}

// Waiting is how many agents wait for an answer, and which has waited
// longest (the one whose state changed first: the attention queue's last
// word on equals), for the tray's "go to".
func (s *Session) Waiting() (count int, oldest uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var seq uint64
	for _, p := range s.snap.Panes {
		if p.Agent == "" || !p.Running || sidebar.DisplayState(p) != "blocked" {
			continue
		}
		count++
		if oldest == 0 || p.StateSeq < seq {
			oldest, seq = p.ID, p.StateSeq
		}
	}
	return count, oldest
}

// cards puts each space's and agent's card on its row.
//
// names are what to call them, nil for their own.
func cards(spaces, agents []Row, snap *proto.SessionSnapshot, info map[uint64]proto.PaneInfo, now time.Time, names *privacy.Names) {
	home, _ := os.UserHomeDir()
	type place struct {
		w   proto.WorkspaceInfo
		tab proto.TabInfo
	}
	where := map[uint64]place{}
	spaceOf := map[uint64]proto.WorkspaceInfo{}
	tally := map[uint64]*SpaceCard{}
	for _, w := range snap.Workspaces {
		spaceOf[w.ID] = w
		c := &SpaceCard{Name: names.Space(w), Branch: names.Text(w.Branch), Ahead: w.Ahead, Behind: w.Behind}
		if w.Dir != "" {
			c.Folder = w.Dir
			if home != "" && (w.Dir == home || strings.HasPrefix(w.Dir, home+"/")) {
				c.Folder = "~" + strings.TrimPrefix(w.Dir, home)
			}
			// A project's folder is usually named as its space is.
			c.Folder = names.Text(c.Folder)
			if c.Name == "" {
				c.Name = filepath.Base(w.Dir)
			}
		}
		if c.Name == "" {
			c.Name = "space"
		}
		shells := 0
		for _, t := range w.Tabs {
			for _, id := range t.Panes {
				where[id] = place{w, t}
				p := info[id]
				if p.Agent == "" && p.Title == tuiFilesTitle && len(t.Panes) > 1 {
					// The TUI's files panel, which the window does not draw
					// (tuipanel.go): not a terminal of the space's. Counted,
					// it was a shell's icon on every space the TUI had
					// shown its files in, beside a lone agent.
					continue
				}
				if p.Agent == "" || !p.Running {
					shells++
					continue
				}
				c.Agents++
				c.Terminals = append(c.Terminals, p.Agent)
				switch sidebar.DisplayState(p) {
				case "working":
					c.Working++
				case "blocked":
					c.Waiting++
				case "done":
					c.Done++
				}
			}
		}
		for range shells {
			c.Terminals = append(c.Terminals, "")
		}
		tally[w.ID] = c
	}
	for i := range spaces {
		if spaces[i].Kind == "space" {
			spaces[i].Space = tally[spaces[i].Workspace]
		}
	}
	for i := range agents {
		r := &agents[i]
		if r.Kind != "agent" || r.Pane == 0 {
			continue
		}
		p, ok := info[r.Pane]
		if !ok {
			continue
		}
		state := sidebar.DisplayState(p)
		c := &AgentCard{Kind: p.Agent, Name: p.Agent, StateText: stateWords[state], Context: -1}
		if p.Display != "" {
			c.Name = names.Display(p)
		}
		if label := p.StateLabels[state]; label != "" {
			c.StateText = label
		}
		if p.Named {
			c.Doing = names.Pane(p)
		} else {
			c.Doing = sidebar.StrippedTerminalTitle(names.Pane(p))
		}
		if d := strings.TrimSpace(c.Doing); strings.EqualFold(d, c.Name) || strings.EqualFold(d, c.Kind) || shellTitle.MatchString(d) {
			// A title that only names the agent, or a shell's
			// user@host:folder left from before it started, says nothing
			// about what it is doing.
			c.Doing = ""
		}
		if pl, ok := where[r.Pane]; ok {
			name := names.Space(pl.w)
			if name == "" {
				if sc := tally[pl.w.ID]; sc != nil {
					name = sc.Name
				}
			}
			c.Where = name
			if t := names.Tab(pl.tab); t != "" {
				c.Where += " · " + t
			}
		}
		u := ui.FormatUsage(p.Usage, now)
		c.Cost = u.Cost
		c.Context = p.Usage.ContextPercent()
		c.ContextLevel = u.ContextLevel
		r.Agent = c
	}
}

// shellTitle is a shell's own terminal title: user@host:folder.
var shellTitle = regexp.MustCompile(`^[^\s@]+@[^\s:]+:`)

// stateWords are the states as the sidebar says them.
var stateWords = map[string]string{
	"working": "working",
	"blocked": "needs you",
	"idle":    "idle",
	"done":    "done",
	"asleep":  "asleep",
}
