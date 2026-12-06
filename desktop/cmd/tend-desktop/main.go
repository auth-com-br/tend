// tend-desktop is tend in a window: a Qt Quick client of the same session
// server the terminal tend runs, so the two can be open on one session at
// once. It is built apart from tend (desktop/go.mod), because it needs cgo
// and Qt and the terminal tend must stay pure Go. See docs/DESKTOP.md.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
	"github.com/mappu/miqt/qt6/qml"

	"github.com/auth-com-br/tend/internal/config"
	"github.com/auth-com-br/tend/internal/launcher"
	"github.com/auth-com-br/tend/internal/transport"
	"github.com/auth-com-br/tend/internal/ui"

	"github.com/auth-com-br/tend/desktop/internal/core"
	"github.com/auth-com-br/tend/desktop/internal/qtterm"
)

// qmlFiles are the window's QML: main.qml and a file per panel, each made
// only when it is opened (docs/DESKTOP.md, rule 3). They are written to a
// private directory when the window opens and loaded from there, so QML's
// own loading — Loader, imports between files — works as it does for any
// QML application, and the binary is still all there is to install.
//
//go:embed qml
var qmlFiles embed.FS

// writeQML puts the window's QML in a new directory of its own, private to
// this user, and says where.
func writeQML() (string, error) {
	base, err := transport.RuntimeDir()
	if err != nil {
		base = os.TempDir()
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(base, "desktop-qml-")
	if err != nil {
		return "", err
	}
	err = fs.WalkDir(qmlFiles, "qml", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dir, strings.TrimPrefix(path, "qml"))
		if d.IsDir() {
			return os.MkdirAll(out, 0o700)
		}
		data, err := qmlFiles.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o600)
	})
	return dir, err
}

// Qt wants its objects made and used on the thread that made the
// application, and Go moves goroutines between threads; locking main to the
// first thread keeps Qt's main thread the one main runs on.
func init() { runtime.LockOSThread() }

// version is this build, set by the Makefile's -X main.version as tend's
// is; the about screen says it beside the server's.
var version = "development build"

func main() {
	session := flag.String("s", "default", "the session to open")
	tendBin := flag.String("tend", "", "the tend binary to start a session's server with (default: beside this one, else on PATH)")
	shot := flag.String("shot", "", "save the window as a PNG at this path a moment after it opens, and quit (for checking it without looking)")
	startURL := flag.String("url", "", "open this page in a browser tab when the window opens")
	pinTab := flag.Uint64("tab", 0, "a window of its own for this tab of the session: only it, no sidebar")
	shotCall := flag.String("shot-call", "", "with -shot: Bridge calls made first, as 'method {json args}', several separated by ' ;; ', to capture what they open")
	shotOpen := flag.String("shot-open", "", "with -shot: the objectName of an item whose open property is set first, to capture a menu")
	sshTarget := flag.String("ssh", "", "open the session on another machine, over ssh (user@host): a saved machine's window (the servers screen, Ctrl+Shift+M)")
	machineLabel := flag.String("label", "", "with -ssh: what the window calls that machine")
	machineID := flag.String("machine", "", "with -ssh: the saved machine's id")
	flag.Parse()
	// Where to work was said when a session or a machine was named.
	placeSaid := *sshTarget != ""
	flag.Visit(func(f *flag.Flag) { placeSaid = placeSaid || f.Name == "s" })
	debug = os.Getenv("TEND_DESKTOP_DEBUG") != ""
	core.Version = version
	// On a system that restricts namespaces, the AppImage's window becomes
	// its copy in /opt, the one the browser's profile names, before it
	// does anything else (core/sandbox.go). It returns only when the
	// window stays where it is; a failed exec is said in the browser tab.
	if err := core.RunFromSandboxCopy(os.Args); err != nil {
		logf("running the browser's copy: %v", err)
	}

	tendPath, tendNote, err := core.FindTendNoted(*tendBin)
	if err != nil {
		fail(err)
	}
	// The terminal tend's settings: the same sidebar rows, sort and
	// indicators. A file with a mistake in it still opens the window, with
	// what could be read, as the TUI does.
	cfg, settingsErr := config.LoadLenient()
	if settingsErr != nil {
		logf("settings: %v", settingsErr)
	}

	// QtWebEngine shares OpenGL contexts with the window, and asks for it
	// before the application exists (what QtWebEngineQuick::initialize
	// does); set here, it costs nothing until a browser tab is opened.
	qt.QCoreApplication_SetAttribute2(qt.AA_ShareOpenGLContexts, true)
	// The window's name to the desktop: its launcher entry is
	// tend-desktop.desktop (internal/launcher, StartupWMClass=tend-desktop),
	// and on Wayland it is the desktop file name, not a window class, that
	// puts the window under that entry's icon in the dock.
	qt.QCoreApplication_SetApplicationName("tend-desktop")
	qt.QGuiApplication_SetDesktopFileName("tend-desktop")
	qt.NewQApplication(os.Args)
	// The window's own icon, tend's: on Wayland the dock takes it from the
	// launcher entry, but an X11 session, alt-tab and a window opened before
	// the entry was installed take it from here.
	appIcon := qt.NewQPixmap()
	appIcon.LoadFromData4(launcher.Icon(), "SVG")
	qt.QGuiApplication_SetWindowIcon(qt.NewQIcon2(appIcon))
	qtterm.Register()
	qtterm.SetStartURL(*startURL)

	place := core.Place{Host: *sshTarget, Session: *session, Label: *machineLabel, ID: *machineID}
	sess, err := core.OpenAt(place, tendPath, cfg)
	if err != nil {
		fail(err)
	}
	defer sess.Close()
	// Machines saved and nothing said of where: the window asks first
	// ([desktop] servers_at_start), unless the welcome is up — a first
	// start is not the time to choose among machines.
	if !placeSaid && *pinTab == 0 && *shot == "" && core.AskServerAtStart(cfg) && sess.State().Panel == "" {
		sess.OpenServers(true)
	}
	if cfg.Desktop.OwnTitleBar() {
		sess.WatchButtonLayout()
	}
	if *pinTab != 0 {
		if err := sess.Pin(*pinTab); err != nil {
			fail(err)
		}
	}

	// Everything that reports to Go is wired up before the QML is loaded,
	// not after: on Wayland the items are given their size while the QML
	// loads, and a size reported to a handler not yet set was lost — the
	// pane was never sized or subscribed to, and the window stayed empty.
	qtterm.Handlers.Key = func(pane uint64, key, mods int, text string) {
		logf("key pane=%d key=%#x mods=%#x text=%q", pane, key, mods, text)
		background(func() error { return sess.Key(pane, key, mods, text) })
	}
	qtterm.Handlers.Resize = func(pane uint64, cols, rows int) {
		logf("resize pane=%d %dx%d", pane, cols, rows)
		background(func() error { return sess.ResizePane(pane, cols, rows) })
	}
	qtterm.Handlers.Mouse = func(pane uint64, kind, button, x, y, mods int) {
		ev := ui.MouseEvent{Kind: ui.MouseKind(kind), Button: button, X: x, Y: y, Mods: ui.MouseMod(mods)}
		background(func() error { return sess.Mouse(pane, ev) })
	}
	qtterm.Handlers.Paste = func(pane uint64, text string) {
		background(func() error { return sess.Paste(pane, text) })
	}
	sess.ClipboardText = func() string {
		return mainthread.Wait2(func() string { return qt.QGuiApplication_Clipboard().Text() })
	}
	sess.Copied = func(text string) {
		mainthread.Start(func() { qtterm.SetClipboard(text) })
	}
	// The file editor's questions (core/editor.go): its file's text, and
	// whether a save went through. Answered here, on the main thread: a
	// file read or written, nothing that waits on the server.
	qtterm.Handlers.Ask = func(method string, args []byte) string {
		logf("ask %s", method)
		return sess.AskDoc(method, args)
	}
	qtterm.Handlers.Call = func(method string, args []byte) {
		if strings.HasPrefix(method, "browser.") {
			// What a page says and an agent types are not the log's: a
			// password typed, a signed-in page's text, a screenshot.
			logf("call %s (%d bytes)", method, len(args))
		} else {
			logf("call %s %s", method, args)
		}
		background(func() error { return dispatch(sess, method, args) })
	}

	// Paints and state are coalesced: what changes while one is waiting for
	// the main thread is taken by that one, so a burst of output is one
	// paint per pane rather than a queue the window falls behind on.
	var (
		dirtyMu  sync.Mutex
		dirty    = map[uint64]bool{}
		pending  atomic.Bool
		stateDue atomic.Bool
		buf      []core.Cell
	)
	flush := func() {
		pending.Store(false)
		if stateDue.Swap(false) {
			qtterm.SetState(sess.StateJSON())
			count, oldest := sess.Waiting()
			systemTray.update(*session, count, oldest)
		}
		dirtyMu.Lock()
		panes := make([]uint64, 0, len(dirty))
		for p := range dirty {
			panes = append(panes, p)
		}
		clear(dirty)
		dirtyMu.Unlock()
		for _, p := range panes {
			f, ok := sess.Frame(p, buf)
			if !ok {
				continue
			}
			buf = f.Cells
			qtterm.Set(p, f)
		}
	}
	schedule := func() {
		if pending.CompareAndSwap(false, true) {
			mainthread.Start(flush)
		}
	}
	sess.PaneChanged = func(pane uint64) {
		dirtyMu.Lock()
		dirty[pane] = true
		dirtyMu.Unlock()
		schedule()
	}
	sess.StateChanged = func() {
		stateDue.Store(true)
		// A new layout shows panes whose items are new: give them what
		// their panes show now.
		dirtyMu.Lock()
		for _, p := range sess.State().Panes {
			dirty[p.Pane] = true
		}
		dirtyMu.Unlock()
		schedule()
	}
	sess.Status = func(msg string) { setStatus(msg) }

	engine := qml.NewQQmlApplicationEngine()
	// Whether the window draws its own title bar is decided before it is
	// shown: a window's frame changed once it is up is a new platform
	// window on Wayland, and flickers on X11.
	engine.RootContext().SetContextProperty2("ownTitleBar", qt.NewQVariant8(cfg.Desktop.OwnTitleBar() && *pinTab == 0))
	qtterm.SetState(sess.StateJSON())
	qmlDir, err := writeQML()
	if err != nil {
		fail(fmt.Errorf("writing the window's QML: %w", err))
	}
	defer os.RemoveAll(qmlDir)
	engine.Load(qt.QUrl_FromLocalFile(filepath.Join(qmlDir, "main.qml")))
	if len(engine.RootObjects()) == 0 {
		fail(fmt.Errorf("the window's QML did not load"))
	}
	// A click on a notification brings the window to the front.
	window := qt.UnsafeNewQWindow(engine.RootObjects()[0].UnsafePointer())
	sess.Raise = func() { mainthread.Start(func() { raiseWindow(window) }) }
	sess.OpenTabWindow = func(tab uint64) error { return openTabWindow(sess, tab) }
	sess.OpenServerWindow = openServerWindow
	sess.Quit = func() { mainthread.Start(qt.QCoreApplication_Quit) }
	systemTray = newTray(sess, window, *session)
	// The window's browser tabs are a browser the session drives (#74).
	sess.AttachBrowser(func(action, url string, on bool) {
		if action == "do" {
			logf("browser request (%d bytes)", len(url)) // an agent's: may carry what it types
		} else {
			logf("browser %s %s %v", action, url, on)
		}
		mainthread.Start(func() { qtterm.BrowserCommand(action, url, on) })
	})
	logf("window loaded, focus on pane %d", sess.Focused())
	sayReady()
	if tendNote != "" {
		// Once per start, after the window is up to show it.
		setStatus(tendNote)
	}
	if note := core.TakeServerNote(); note != "" {
		setStatus(note)
	}
	if settingsErr != nil {
		// Said, as the TUI says it: the window opened with what could be
		// read, and the rest is the file's to fix.
		setStatus("settings: " + settingsErr.Error())
	}
	if note := sess.SandboxNote(); note != "" {
		setStatus(note)
	}
	if *pinTab == 0 && *shot == "" {
		// What the update that restarted this window could not do (a
		// plugin it did not bring up to date), said by the main window
		// alone, once: a tab's window taking it would leave the main one
		// silent.
		if note := core.TakeUpdateNote(); note != "" {
			setStatus(note)
		}
		go func() {
			if note := sess.WhatsAppNote(); note != "" {
				setStatus(note)
			}
		}()
	}
	sess.StateChanged()
	background(sess.LoadAgents)
	// A window of its own for one tab is the main window's too: the main
	// one looks for updates, and only it offers them. Nor does a window
	// opened to be photographed (-shot).
	if *pinTab == 0 && *shot == "" {
		sess.WatchUpdates()
	}

	if *shot != "" {
		go func() {
			time.Sleep(3 * time.Second)
			// Several calls are separated by " ;; ", made in order.
			for _, call := range strings.Split(*shotCall, " ;; ") {
				if call = strings.TrimSpace(call); call == "" {
					continue
				}
				method, args, _ := strings.Cut(call, " ")
				if err := dispatch(sess, method, []byte(args)); err != nil {
					fmt.Fprintln(os.Stderr, "tend-desktop: -shot-call:", err)
				}
				time.Sleep(400 * time.Millisecond)
			}
			mainthread.Start(func() {
				if *shotOpen != "" {
					if item := findObject(engine.RootObjects()[0], *shotOpen); item != nil {
						item.SetProperty("open", qt.NewQVariant8(true))
					}
				}
			})
			time.Sleep(300 * time.Millisecond)
			mainthread.Start(func() {
				if err := qtterm.Grab(*shot); err != nil {
					fmt.Fprintln(os.Stderr, "tend-desktop:", err)
				}
				qt.QCoreApplication_Quit()
			})
		}()
	}

	qt.QApplication_Exec()
}

// systemTray is the tray icon, nil where the desktop has no tray. Main
// thread only.
var systemTray *tray

// callArgs are the arguments most calls share. ID is kept raw: a task's or a
// pane's is a number, but an agent's, a session's and a plugin's is a name,
// and the screens that take one decode their own action (AgentsAction,
// SessionsAction, StoreAction). Decoding it as a number here refused every
// call that sent a name, before the switch was reached.
type callArgs struct {
	Pane      uint64          `json:"pane"`
	Tab       uint64          `json:"tab"`
	Workspace uint64          `json:"workspace"`
	Group     string          `json:"group"`
	Direction string          `json:"direction"`
	Agent     string          `json:"agent"`
	Text      string          `json:"text"`
	Side      string          `json:"side"`
	Cells     int             `json:"cells"`
	Kind      string          `json:"kind"`
	X         int             `json:"x"`
	Y         int             `json:"y"`
	Index     int             `json:"index"`
	Delta     int             `json:"delta"`
	Name      string          `json:"name"`
	ID        json.RawMessage `json:"id"`
	Status    string          `json:"status"`
	Focused   bool            `json:"focused"`
	Light     bool            `json:"light"`
	Cols      int             `json:"cols"`
	Rows      int             `json:"rows"`
	Path      string          `json:"path"`
	Rel       string          `json:"rel"`
	Dir       bool            `json:"dir"`
}

// numericID is the call's id as a number, for the methods that take one.
func (a callArgs) numericID() (uint64, error) {
	var n uint64
	if err := json.Unmarshal(a.ID, &n); err != nil {
		return 0, fmt.Errorf("the id %s is not a number", a.ID)
	}
	return n, nil
}

// dispatch is every action the window can take, by the name QML calls it
// with (Bridge.call). It runs off the main thread: each one talks to the
// server.
func dispatch(sess *core.Session, method string, raw []byte) error {
	// The browser's calls have shapes of their own (a request's id is a
	// string, "b3"), which the common arguments below would refuse.
	if said, ok, err := sess.BrowserCall(method, raw); ok {
		if err == nil && said != "" {
			setStatus(said)
		}
		return err
	}
	var a callArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
	}
	switch method {
	case "area":
		return sess.SetArea(a.Cols, a.Rows)
	case "focus":
		return sess.Focus(a.Pane)
	case "jump":
		return sess.JumpToPane(a.Pane)
	case "workspace":
		return sess.ShowWorkspace(a.Workspace)
	case "tab":
		return sess.ShowTab(a.Tab)
	case "tab.new":
		return sess.NewTab()
	case "tab.agent":
		return sess.NewAgentTab(a.Agent)
	case "tab.chat":
		// A chat pane with an agent, over ACP (core.NewChatTab).
		return sess.NewChatTab(a.Agent)
	case "tab.close":
		return sess.CloseTab(a.Tab)
	case "workspace.new":
		return sess.NewWorkspace()
	case "pane.split":
		return sess.Split(a.Direction)
	// The TUI's prefix keys for panes and agents (core/panekeys.go).
	case "pane.toward":
		return sess.FocusToward(a.Side)
	case "pane.last":
		return sess.LastPane()
	case "pane.swap":
		return sess.SwapPane(a.Side)
	case "pane.grow":
		return sess.GrowPane(a.Side)
	case "pane.history":
		return sess.EditScrollback()
	case "agent.step":
		return sess.AgentStep(a.Delta)
	case "agent.waiting":
		return sess.NextWaiting()
	case "tab.sync":
		sess.ToggleSync()
		return nil
	case "find.open":
		sess.OpenFind()
		return nil
	case "find.close":
		sess.CloseFind()
		return nil
	case "find":
		// kind "newer" goes down, toward the present.
		return sess.Find(a.Text, a.Kind == "newer")
	case "pane.adjust":
		return sess.AdjustSplit(a.Pane, a.Side, a.Cells)
	case "pane.close":
		return sess.ClosePane()
	case "menu.open":
		sess.OpenMenu(a.Kind, a.Pane, a.Tab, a.Workspace, a.Group, a.X, a.Y)
		return nil
	case "phone":
		var p core.PhoneAction
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		return sess.Phone(p)
	case "files.menu":
		sess.OpenFileMenu(a.Path, a.Rel, a.Dir, a.X, a.Y)
		return nil
	case "menu.pick":
		return sess.PickMenu(a.Index)
	case "menu.close":
		sess.CloseMenu()
		return nil
	case "prompt.submit":
		return sess.SubmitPrompt(a.Text)
	case "prompt.cancel":
		sess.CancelPrompt()
		return nil
	case "tab.window":
		return openTabWindow(sess, a.Tab)
	case "pane.paste":
		return sess.Paste(a.Pane, a.Text)
	case "chat.toggle":
		// A pane shown as its agent's chat or as its terminal (core/chat.go).
		var c struct {
			On bool `json:"on"`
		}
		_ = json.Unmarshal(raw, &c)
		return sess.SetChat(a.Pane, c.On)
	case "chat.send":
		return sess.ChatSend(a.Pane, a.Text)
	case "chat.stop":
		return sess.ChatStop(a.Pane)
	case "sendbox.open":
		// F2's box, with an agent already picked from its menu or not.
		var b struct {
			To uint64 `json:"to"`
		}
		_ = json.Unmarshal(raw, &b)
		return sess.OpenSendBox(b.To)
	case "sendbox.close":
		return sess.CloseSendBox()
	case "relay.send":
		// The box's request; reply brings the answer back to the agent in
		// focus (core/relay.go).
		var r struct {
			To    uint64 `json:"to"`
			Text  string `json:"text"`
			Reply bool   `json:"reply"`
		}
		_ = json.Unmarshal(raw, &r)
		return sess.SendToAgent(r.To, r.Text, r.Reply)
	case "chat.answer":
		// A chat pane's question answered with one of its options.
		var c struct {
			Question string `json:"question"`
			Option   string `json:"option"`
		}
		_ = json.Unmarshal(raw, &c)
		return sess.ChatAnswer(a.Pane, c.Question, c.Option)
	case "pane.zoom":
		return sess.ToggleZoom(a.Pane)
	case "appearance":
		sess.SetAppearance(a.Light)
		return nil
	case "window.focus":
		return sess.SetWindowFocused(a.Focused)
	case "toast.dismiss":
		sess.DismissToast(a.Index)
		return nil
	case "toast.open":
		sess.DismissToast(a.Index)
		return sess.JumpToPane(a.Pane)
	case "panel":
		sess.OpenPanel(a.Name)
		return nil
	case "server.restart":
		return sess.RestartServer()
	case "update.check":
		// Asked for: it says what it found, unlike the check on its timer.
		sess.CheckUpdateNow()
		return nil
	case "update.run":
		// It returns only when the window was not restarted on the new
		// version. A step that failed is said in the update's own line,
		// once; what stopped it before it began is said here.
		if err := sess.RunUpdate(); err != nil && !core.UpdateFailed(err) {
			return err
		}
		return nil
	case "sandbox.allow":
		// text is the address the browser tab was opened at, for the copy
		// in /opt the window becomes to open it.
		if err := sess.AllowSandbox(a.Text); err != nil {
			return err
		}
		setStatus("the browser is allowed")
		return nil
	case "settings.reload":
		if err := sess.ReloadSettings(); err != nil {
			return err
		}
		setStatus("settings reloaded")
		return nil
	case "welcome.done":
		return sess.FinishOnboarding()
	case "setting.change":
		said, err := sess.ChangeSetting(a.Index, a.Delta)
		if err != nil {
			return err
		}
		setStatus(said)
		return nil
	case "dock":
		sess.ToggleDock(a.Name)
		return nil
	case "files":
		var f core.FilesAction
		if err := json.Unmarshal(raw, &f); err != nil {
			return err
		}
		return sess.Files(f)
	case "issues":
		var i core.IssuesAction
		if err := json.Unmarshal(raw, &i); err != nil {
			return err
		}
		return sess.Issues(i)
	case "errors":
		var e core.ErrorsAction
		if err := json.Unmarshal(raw, &e); err != nil {
			return err
		}
		return sess.Errors(e)
	case "tickets":
		var t core.TicketsAction
		if err := json.Unmarshal(raw, &t); err != nil {
			return err
		}
		return sess.Tickets(t)
	case "doc.show":
		sess.ShowDoc(a.Index)
		return nil
	case "dock.width":
		var d struct {
			Width int `json:"width"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return err
		}
		sess.SetDockWidth(d.Width)
		return nil
	case "doc.dirty", "doc.keep":
		var d struct {
			ID    int  `json:"id"`
			Dirty bool `json:"dirty"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return err
		}
		if method == "doc.keep" {
			sess.KeepMine(d.ID)
		} else {
			sess.SetDocDirty(d.ID, d.Dirty)
		}
		return nil
	case "doc.close":
		sess.CloseDoc(a.Index)
		return nil
	case "split.dock", "split.ratio":
		// A tab docked beside the main area (core/split.go). Read apart:
		// the common arguments' "id" is a name or a number, kept raw.
		var d struct {
			Kind  string  `json:"kind"`
			ID    int     `json:"id"`
			Edge  string  `json:"edge"`
			Ratio float64 `json:"ratio"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		if method == "split.ratio" {
			sess.SetSplitRatio(d.Ratio)
			return nil
		}
		return sess.Dock(d.Kind, d.ID, d.Edge)
	case "split.undock":
		sess.Undock()
		return nil
	case "split.area":
		return sess.SetSideArea(a.Cols, a.Rows)
	case "project":
		// The welcome screen's buttons (core/addproject.go): "open",
		// "clone" or "new", into a group or none.
		var d struct {
			Do    string `json:"do"`
			Group string `json:"group"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		return sess.StartProject(d.Do, d.Group)
	case "spending":
		sess.OpenSpending(a.Name)
		return nil
	case "whatsapp.open":
		sess.OpenWhatsApp()
		return nil
	case "agenda.open":
		sess.OpenAgenda()
		return nil
	case "privacy":
		sess.TogglePrivacy()
		return nil
	case "agenda":
		var g core.AgendaAction
		if err := json.Unmarshal(raw, &g); err != nil {
			return err
		}
		return sess.Agenda(g)
	case "whatsapp":
		var w core.WhatsAppAction
		if err := json.Unmarshal(raw, &w); err != nil {
			return err
		}
		return sess.WhatsApp(w)
	case "task.create":
		var n core.NewTask
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		return sess.CreateTask(n)
	case "task.status":
		id, err := a.numericID()
		if err != nil {
			return err
		}
		return sess.SetTaskStatus(id, a.Status)
	case "task.delete":
		id, err := a.numericID()
		if err != nil {
			return err
		}
		return sess.DeleteTask(id)
	case "status":
		setStatus(a.Text)
		return nil
	case "mcp":
		var m core.MCPAction
		if err := json.Unmarshal(raw, &m); err != nil {
			return err
		}
		return sess.MCP(m)
	case "store":
		var v core.StoreAction
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return sess.Store(v)
	case "perm":
		var p core.PermAction
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		return sess.Perm(p)
	case "agents":
		var g core.AgentsAction
		if err := json.Unmarshal(raw, &g); err != nil {
			return err
		}
		return sess.AgentsScreen(g)
	case "sessions":
		var v core.SessionsAction
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return sess.Sessions(v)
	case "context":
		var c core.ContextAction
		if err := json.Unmarshal(raw, &c); err != nil {
			return err
		}
		return sess.Context(c)
	case "notes.close":
		return sess.CloseNotes()
	case "group.toggle":
		sess.ToggleGroup(a.Group)
		return nil
	case "agents.grouped":
		sess.ToggleGrouped()
		return nil
	case "agents.order":
		return sess.SetAgentOrder(a.Name)
	case "servers.open":
		// kind "start" is the screen as the window opens with it, for a
		// capture (-shot does not ask where to work on its own).
		sess.OpenServers(a.Kind == "start")
		return nil
	case "companies.open":
		sess.OpenCompanies()
		return nil
	case "companies":
		var v core.CompaniesAction
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return sess.Companies(v)
	case "servers":
		var v core.ServersAction
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return sess.Servers(v)
	}
	return fmt.Errorf("the window asked for %q, which it does not know", method)
}

// findObject is the object of that name under root, for -shot-open.
func findObject(root *qt.QObject, name string) *qt.QObject {
	if root.ObjectName() == name {
		return root
	}
	for _, c := range root.Children() {
		if found := findObject(c, name); found != nil {
			return found
		}
	}
	return nil
}

// placeArgs are the flags that open a window where place is.
func placeArgs(place core.Place) []string {
	args := []string{"-s", place.Session}
	if place.Remote() {
		args = append(args, "-ssh", place.Host)
		if place.Label != "" {
			args = append(args, "-label", place.Label)
		}
		if place.ID != "" {
			args = append(args, "-machine", place.ID)
		}
	}
	return args
}

// openServerWindow opens a window on a machine: this program again, in a
// session of its own so it outlives this window, as a tab's window does.
//
// It waits until that window is up, or has failed: a window that cannot
// reach its machine exits with the reason on its standard error, and
// started on its own that reason went nowhere — the window simply never
// appeared. So its standard error goes to a file, and it says on a pipe of
// its own (readyFDEnv) once its window is loaded; ended without saying so,
// what it wrote is the error.
func openServerWindow(place core.Place) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := transport.RuntimeDir()
	if err != nil {
		dir = os.TempDir()
	}
	_ = os.MkdirAll(dir, 0o700)
	logFile, err := os.CreateTemp(dir, "desktop-window-*.log")
	if err != nil {
		return err
	}
	defer os.Remove(logFile.Name())
	defer logFile.Close()
	readR, readW, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, placeArgs(place)...)
	cmd.Stderr = logFile
	cmd.ExtraFiles = []*os.File{readW}
	cmd.Env = append(os.Environ(), readyFDEnv+"=3")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	readW.Close()
	if err != nil {
		readR.Close()
		return fmt.Errorf("opening a window on %s: %w", place.Name(), err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	line := make([]byte, 16)
	n, _ := readR.Read(line)
	readR.Close()
	if strings.HasPrefix(string(line[:n]), "ready") {
		return nil
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
	}
	said, _ := os.ReadFile(logFile.Name())
	why := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(said)), "tend-desktop:"))
	if why == "" {
		why = "the window closed before it opened"
	}
	return fmt.Errorf("%s: %s", place.Name(), why)
}

// readyFDEnv names the descriptor a window opened by openServerWindow says
// "ready" on once it is up.
const readyFDEnv = "TEND_DESKTOP_READY_FD"

// sayReady tells the window that opened this one that it is up.
func sayReady() {
	fd := os.Getenv(readyFDEnv)
	if fd == "" {
		return
	}
	os.Unsetenv(readyFDEnv)
	n, err := strconv.Atoi(fd)
	if err != nil {
		return
	}
	f := os.NewFile(uintptr(n), "ready")
	_, _ = f.WriteString("ready\n")
	_ = f.Close()
}

// openTabWindow puts a tab in a window of its own (#71): this program again,
// a second client of the same session kept on that tab, which can go to
// another monitor. This window moves to another tab, so the two do not each
// size the tab's panes to their own area.
func openTabWindow(sess *core.Session, tab uint64) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	args := append(placeArgs(sess.Place()), "-tab", strconv.FormatUint(tab, 10))
	cmd := exec.Command(self, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("opening a window for the tab: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	if sess.Pinned() == 0 {
		return sess.LeaveTab(tab)
	}
	return nil
}

// background runs an action off the main thread and shows its error.
func background(f func() error) {
	go func() {
		if err := f(); err != nil {
			setStatus(err.Error())
		}
	}()
}

// setStatus shows a line at the bottom of the window. Safe from any
// goroutine.
func setStatus(msg string) {
	logf("status: %s", msg)
	mainthread.Start(func() { qtterm.SetStatus(msg) })
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "tend-desktop:", err)
	os.Exit(1)
}

// debug is TEND_DESKTOP_DEBUG set: what the window is told and does, on
// standard error.
var debug bool

func logf(format string, args ...any) {
	if debug {
		fmt.Fprintf(os.Stderr, "tend-desktop: "+format+"\n", args...)
	}
}
