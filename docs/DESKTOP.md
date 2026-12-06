# tend-desktop — tend in a window

`tend-desktop` is a Qt Quick window on a tend session. It is a second client
of the same server the terminal `tend` attaches to: both can be open on one
session at once, and closing the window leaves the server and every pane
running, as detaching the TUI does.

herdr has no desktop client; this is tend's own (see `docs/PORTING.md`,
"Different from herdr on purpose").

## Build and run

Needs Go, Qt 6 with Qt Quick (6.10 is what it was built against), and
pkg-config. On Ubuntu:

```
sudo apt install build-essential pkg-config qt6-base-dev qt6-declarative-dev \
  qml6-module-qtquick qml6-module-qtquick-controls qml6-module-qtquick-layouts \
  qml6-module-qtquick-window qml6-module-qtquick-templates qml6-module-qtqml-workerscript \
  qml6-module-qtquick-dialogs
```

```
make desktop            # desktop/bin/tend-desktop
make desktop-check      # the desktop's gate: gofmt, vet, tests
make desktop-install    # beside tend in GOBIN or ~/.local/bin
desktop/bin/tend-desktop -s work
```

The first build compiles the Qt bindings and takes a few minutes; later ones
are cached.

**On the owner's machine** the window is built against Qt 6.8.3 from the Qt
installer (`~/Qt/6.8.3/gcc_64`), not the system's Qt 6.2, and the build must be
told both where to find it and where the binary will find it at run time:

```
export PKG_CONFIG_PATH=$HOME/Qt/6.8.3/gcc_64/lib/pkgconfig
export CGO_LDFLAGS="-Wl,-rpath,$HOME/Qt/6.8.3/gcc_64/lib"
make desktop-install INSTALL_DIR=$HOME/.local/bin
```

Without the rpath the binary links against 6.8 and loads the system's 6.2 at
run time: it does not start (`version Qt_6.8 not found`), and the install
replaces a working window with that one — it happened on 2026-12-01.
`~/.local/lib/pkgconfig-qt6` describes the system's 6.2; do not point
`PKG_CONFIG_PATH` at it. `make desktop-check` needs
`LD_LIBRARY_PATH=$HOME/Qt/6.8.3/gcc_64/lib` for the same reason: the test
binary has no rpath. Without `INSTALL_DIR`, asdf's `GOBIN` takes the install
somewhere `~/.local/bin` shadows.

The browser tab needs QtWebEngine **in that Qt**: the window's hint says `apt
install qml6-module-qtwebengine`, which only adds it to the system's 6.2. For
the installer's 6.8.3 it comes from aqt (added 2026-12-01, when the browser
stopped opening after the window moved to 6.8.3):

```
aqt install-qt linux desktop 6.8.3 linux_gcc_64 -m qtwebengine qtwebchannel qtpositioning --noarchives -O ~/Qt
```

`tend-desktop` starts a session's server with the `tend` binary — the one
beside it, else the one on PATH, else `-tend <path>` — so the server is always
the terminal tend's, and a desktop and a tend installed together are the same
version.

To check the window without looking at it: `-shot out.png` saves what it shows
a moment after it opens and quits, and `TEND_DESKTOP_DEBUG=1` logs what it is
told (sizes, frames, keys) to standard error. Both work with
`QT_QPA_PLATFORM=offscreen`, but the offscreen platform does not reproduce
everything: the first bug of this window (below) did not happen there.

### In the application launcher

```
tend shortcut -desktop            # tend-desktop in the launcher, as "tend desktop"
tend shortcut -desktop -s work    # ...opening the session "work"
tend shortcut -desktop -remove    # take it out
```

`-desktop` writes `tend-desktop.desktop` and the icon under
`$XDG_DATA_HOME` (`internal/launcher`), beside — not instead of — the entry
`tend shortcut` writes for tend in a terminal: they are two programs, and a
person may want either or both. It points at the tend-desktop beside tend
(where `make desktop-install` puts it), else the one on PATH, by its full
path. It is for a build from a checkout; the .deb installs the same entry
system-wide.

### Packages

```
make deb                # dist/tend_<v>_<arch>.deb and tend-desktop_… (tend inside it too)
make deb NO_DESKTOP=1   # without tend-desktop, on a machine without Qt
make appimage           # dist/tend-desktop-<v>-<arch>.AppImage (needs appimagetool)
```

`make deb` (`tools/deb`) builds the programs and packages them with
dpkg-deb, offline; it needs `dpkg-dev` besides what the build needs. The
version is `git describe` made a Debian one (`v0.18.0-17-gfb2cbbb` is
`0.18.0+git17.gfb2cbbb`). Run it after `make dist`, which empties `dist/`.

- **tend** — `/usr/bin/tend` (static, no dependencies), the launcher entry
  for tend in a terminal, and the icon.
- **tend-desktop** — `/usr/bin/tend-desktop` and its launcher entry, and
  `/usr/bin/tend` with tend's own entry and icon: the window is the whole of
  tend, so one install and one update cover both (it starts the servers with
  the tend beside it). It provides `tend` at its version and conflicts with
  and replaces `tend` and `tend-whatsapp`; the old WhatsApp package depended
  on `tend` of its own version and would hold the window back. Depends on
  the Qt libraries `dpkg-shlibdeps`
  reads from the binary, and on the QML modules it loads, which no linker
  sees: `qml6-module-qtqml`, `-qtqml-models`, `-qtqml-workerscript`,
  `-qtquick`, `-qtquick-dialogs` (the folder chooser), `-qtquick-window`.
  Recommends `qml6-module-qtwebengine` (the browser tab, loaded only when
  one opens), `qt6-wayland` and `qt6-gtk-platformtheme` (the folder
  chooser as GNOME's own).

WhatsApp has no package: tend's plugin store installs `tend-whatsapp`.
Upgrading from v0.22.0 removes the tend-whatsapp package; WhatsApp is
installed again from the Plugins screen or `tend plugin store install
whatsapp -yes`, and its link and chats, in the user's state directory
(`<state>/whatsapp`), are kept. Until it is, `tend whatsapp` says where to
install it, and the window says once that WhatsApp is set up but not
installed.

```
sudo apt install ./dist/tend-desktop_*.deb   # or ./dist/tend_*.deb alone, no window
```

The tend-desktop package is for the distribution it was built on: it is
linked against that Qt and that glibc (built on Ubuntu 26.04 it needs glibc
2.43 and Qt 6.10). A tend the .deb installed is updated with the next .deb,
not with `tend update`, which says so.

`make appimage` (`tools/appimage`) links tend-desktop again with an rpath to
its own `lib/`, and assembles an AppDir with the Qt libraries, platform
plugins and QML modules it loads (those of its dialogs too: QtQuick.Dialogs
and the Controls the folder chooser is drawn with, found with
`QML_IMPORT_TRACE=1`), QtWebEngine whole (its QML modules with
QtWebChannel, QtPositioning and the dialogs a page opens, the
`QtWebEngineProcess` helper, its resources and locales, pointed at by a
`qt.conf` beside the window and beside the helper), tend at `usr/bin/tend`, the launcher entry and the icon;
then `appimagetool` — the AppImage project's packer, a download, set with
`APPIMAGETOOL=/path` — makes the file. It needs a Qt with QtWebEngine whose
`qtpaths6` is on PATH (Qt's own binaries, from aqtinstall: apt's Qt is
refused when it has no QtWebEngine), and stops naming any library the
machine lacks. Without appimagetool the target stops after the AppDir, which
runs as it is: `dist/tend-desktop.AppDir/AppRun`.

The AppImage is one download: the window, the browser tab and the agents'
`browser_*` tools work on a system without Qt, and tend comes with it. The
server must not run from the AppImage's mount, which is gone when the window
closes: the window copies its tend out to `<data>/bin/tend` on start and runs
that one. On purpose, it does not set `LD_LIBRARY_PATH` (the shells and
agents in the panes would inherit it): the window has a DT_RPATH to its
`lib/`, and so does the helper (Qt ships it with a DT_RUNPATH, which serves
only its own libraries; `tools/appimage` changes the tag). It leaves glibc,
the C++ runtime and the graphics stack to the host, so it runs on systems at
least as new as the one that built it: CI builds it on Ubuntu 22.04. Its
size is an estimate until CI makes the file: about 250–300 MB packed (the
AppDir is 478 MB unpacked with Qt 6.8.3), most of it Chromium.

On Ubuntu 24.04 and newer the browser's sandbox is blocked: Chromium's
sandbox needs unprivileged user namespaces, which Ubuntu grants only to
programs an AppArmor profile names
(`/proc/sys/kernel/apparmor_restrict_unprivileged_userns` = 1), and nothing
names a program in an AppImage's mount. There, a browser tab shows why and
"Allow the browser" (the palette offers it too). That runs `pkexec` once,
which copies the AppImage's contents to `/opt/tend-desktop/` (root's, its
version in `VERSION`) and installs `/etc/apparmor.d/tend-desktop-webengine`,
loaded with `apparmor_parser -r` (`core/sandbox.go`). The profile grants
`userns`, nothing else, to `/opt/tend-desktop/usr/bin/tend-desktop` (Chromium's
browser process, which makes the zygote's namespace) and
`/opt/tend-desktop/usr/libexec/QtWebEngineProcess` — root-owned paths nobody
else can make. The window then re-executes itself from the copy, and does so
at every start while the copy is its version; after the AppImage is updated
the tab offers "Update the browser's copy", the same password. The sandbox
stays on; turning it off was rejected, the tabs being signed in as the
person. Until it is allowed no QtWebEngine object is made, so the window
does not crash.

How it is done, and why: root cannot read the AppImage's mount (a user's
FUSE mount without `allow_other`), so the window streams the tree as a tar on
pkexec's stdin; root unpacks it into a fresh `/opt/tend-desktop.new`, refuses
anything that is not a file, a directory or a link and any link that leaves
the tree, makes it root's and unwritable by others, and renames it over the
old copy. The profile is the script's own text. The script is a constant,
its paths arguments. A profile the parser refuses is removed, and the
installed one is compared with the one the build writes, so a stale one is
offered again. The window run from `/opt` starts a session's server through
`systemd-run --user --collect -p ExitType=cgroup`, so the server — and every
shell and agent in its panes — is not the window's child and does not
inherit its profile; where `systemd-run --user` fails, it starts the server
as before and says once that agents may create namespaces.

What living in a systemd unit means for the session (`connect.go`,
`detachedServerArgs`, says why each property is set):

- A handoff starts the new server as the old one's child, in the same unit,
  and the old one exits. With systemd's default `ExitType=main` the unit
  would end with it and kill the new server and every pane; `ExitType=cgroup`
  keeps the unit while any process in it lives (systemd 250 or newer; 24.04
  has 255, and an older systemd refuses the property, which is the fallback
  above).
- `KillMode` stays the default, `control-group`: stopping the unit
  (`systemctl --user stop`) ends all of the session.
- The unit is the user manager's, and **ends at logout when lingering is
  off** (`loginctl enable-linger` keeps it): the session's server, every
  shell and every agent go with it, where a server started without systemd
  outlives the login. A window started after logging in again starts a new
  server and the panes come back as new shells.
- `tend kill -server` stops the server and its panes' shells; a program a
  pane detached (`setsid`, `nohup … &`) stays in the unit, which ends when
  the last of them does — as it would outlive a server started without
  systemd.

What the window from `/opt` starts directly, not through the server, keeps
its profile — the right to make namespaces: the browser opening a link
outside (`xdg-open`), `tend whatsapp transcribe-setup`, `tend machine add`.
They run for a moment, at the person's click, and are not agents. One
lasts: the WhatsApp screen's "start" runs `tend whatsapp status`, which
starts tend-whatsapp's daemon when none answers, and that daemon keeps the
profile while it runs (a daemon an agent's `tend whatsapp` started, from a
pane, does not).

When the copy is updated, the old tree is moved aside, the new moved into
place (the old one moved back if that fails), and the old one removed. A
window still running from the old copy keeps the files it has open, but
anything it opens later by path — a `QtWebEngineProcess` for a new tab — is
the new copy's, another version's: reopen such windows after "Update the
browser's copy".

The cost: about 470 MB in `/opt`, and a password at each AppImage update on
these systems. To undo it: `sudo apparmor_parser -R
/etc/apparmor.d/tend-desktop-webengine`, then remove that file,
`/opt/tend-desktop` and `/opt/tend-desktop.lock` (the lock two runs of the
copy wait on). Checked on Xvfb with every path pointed at temp
directories and the root script run as the user; the real AppArmor
behaviour, the label's inheritance and `systemd-run --user` on a 24.04 system
— including that a handoff, and so an update, keeps the unit and its panes
with `ExitType=cgroup` — are not yet verified, and must be before a release.

### Updating, and the Plugins screen

The window updates itself: at start and every 6 hours it reads the update
channel's manifest (the palette's "Check for updates" asks at once), and a
newer version shows in the status bar and as "Update tend" in the palette, with
the release's notes. One click downloads the asset for how this window was
installed (the AppImage is replaced in place; a .deb goes through `pkexec
apt-get install`, one password), brings the installed plugins to the new
release's, hands the server over to the new tend so the programs in the
panes keep running, and restarts the window. A window built from a checkout
says so and offers no button. `TEND_RELEASE_BASE` points the check (and the
store's catalog) at a mirror laid out as GitHub lays out releases, described
beside `addons.ReleaseBase` in `internal/addons/addons.go`.

Two things to know: a tab's window (`tend-desktop -tab N`) keeps running the
old binary until it is closed and opened again; and the window, like the
TUI, reconnects after any loss of its server and starts one if none answers,
so `tend kill -server` with a window open brings the session back (a new
shell in each pane).

The Plugins screen (palette "Plugins") is the store's face: a card per
plugin of the release's catalog with Install, Update and Remove, and the
warning WhatsApp carries, accepted before it installs. No password: a plugin
lives in `<data>/plugins/<id>/`, and installing wires it into the MCP
configuration of every agent tend knows. The terminal's is `tend plugin store`.

CI (`.github/workflows/ci.yml`) runs `make check`, and in an Ubuntu 26.04
container with Qt from apt, `make desktop-check` offscreen and `make deb`,
keeping the packages as the run's artifact; and in an Ubuntu 22.04 container
with Qt 6.10 from aqtinstall, `make appimage`, starts the AppImage offscreen
with Qt moved away, checks no library it loads is missing, and keeps it as
the `appimage` artifact.

## How it is built

```
desktop/                 its own Go module: cgo and Qt live only here
  cmd/tend-desktop/      main: flags, the QML engine, wiring
    qml/main.qml         the window, embedded in the binary
  internal/core/         no Qt: connection, pane state, key encoding (tested)
  internal/qtterm/       the Terminal QML item (C++) and its cgo bridge
```

- **The terminal tend is untouched.** `desktop/` is a separate module, so the
  root module's `go build ./...`, `make check` and the `tend` binary do not
  see it and stay pure Go. It imports tend's `internal/` packages (`client`,
  `proto`, `vt`, `transport`) through a `replace` to `../`: Go allows it
  because the import path is under the same root.
- **Bindings: miqt** (`github.com/mappu/miqt`, MIT). It covers the QML engine
  but **not Qt Quick** — there is no `QQuickItem` to subclass from Go. So the
  terminal is drawn by a small C++ `QQuickPaintedItem` (`qtterm/`), compiled
  by cgo, which only paints cells Go gives it and reports keys and its size.
  Everything it paints is decided in Go (`core.FrameOf`). The rest of the
  window is QML.
- **`rsc.io/qr`** (BSD), pure Go, the one other dependency: the WhatsApp tab
  draws the code to link the number as an image (`core/walink.go`). The
  terminal's `tend whatsapp link` draws it with blocks some sixty columns
  wide, which wrapped in the window's narrower panes and could not be read.
  the WhatsApp plugin (`tend-whatsapp`) depends on it too.
- **moc** runs from `go generate` (`make desktop` does it) and writes
  `terminalitem.moc`, which is not committed: its output is tied to the Qt
  version that made it.
- **Same path as the TUI.** The window sizes the pane on the server, then
  subscribes, and keeps a `vt.Screen` per pane fed by the pane's raw output,
  as `cmd/tend/tui.go` does. The difference is the keyboard: the TUI forwards
  bytes its terminal already encoded, and the window has no terminal in front
  of it, so `core.EncodeQtKey` is that terminal, in xterm's encoding.
- **Threads.** Qt objects are touched only on the main thread
  (`mainthread.Start`); the connection's reader never calls the server
  (that deadlocks, as the TUI learned). Repaints are coalesced: one waits for
  the main thread at a time.

## Lessons

- **Wire every callback before loading the QML.** On Wayland the Terminal
  item is given its size while the QML loads. The resize handler was set
  after `LoadData`, the size was dropped, the pane was never sized or
  subscribed to, and the window stayed empty — keys reached the shell, but
  nothing came back to show it. Offscreen the size arrived a second time,
  so the bug only showed on the owner's screen.

## Design: a native client, as light as a terminal

The window is native all the way through: the sidebar, tabs, agent list,
files, diffs, issues and settings are Qt Quick, not the TUI drawn inside a
pane. Only a pane is a terminal. Everything the terminal tend does, the window
does too, from the same code; and it adds what a window can do that a
terminal cannot.

### Rules

1. **No browser engine in the window itself.** The interface is never HTML:
   no QtWebEngine, no QtWebView, no embedded Chromium behind the sidebar or
   the panels. That is what makes Electron apps (Orca among them) weigh
   hundreds of megabytes over several processes. Markdown is Qt's own
   (`Text.MarkdownText`), code is highlighted by tend's highlighter, images
   are `Image`. The one browser there is, is a *browser tab* the owner opens
   (below), and it costs nothing until one is open.
2. **One process.** The window is one process beside the shared server. No
   helper processes, no renderer per tab.
3. **Panels load when opened** (`Loader`), and go when closed. A window with
   only terminals pays for terminals.
4. **The weight is measured, not hoped for.** Budget, checked by running
   `-shot` and reading `/proc` (a test in phase 1):

   | | budget | measured, phase 0 (one pane, GNOME Wayland) |
   |---|---|---|
   | memory (PSS) | ≤ 150 MB with 10 panes and the sidebar | 101 MB with one pane on Wayland; 54 MB with ten offscreen (the weight test) |
   | binary, stripped | ≤ 40 MB | 31 MB |
   | processes | 1 (+ the server, shared with the TUI) | 1 |
   | start to first frame | ≤ 500 ms | not measured yet |

5. **Server facts over the wire, viewer state in the client** — the rule the
   TUI follows (AGENTS.md). What one window looks at (scroll, folded groups,
   the open panel) is never sent.
6. **One implementation of each behaviour.** A decision both clients make —
   what state an agent shows, which agent needs attention first, what a menu
   offers, what a notification says — lives once, in `internal/`, and both
   clients call it. Only drawing and input differ.

### Layers

```
 internal/server           the session: panes, agents, git, issues (unchanged contract)
        │ proto (unix socket)          │ automation socket (api)
 internal/client ── internal/apiclient (moved out of cmd/tend/automation.go)
        │
 shared client logic, no drawing:
   internal/ui menus, palettes, agent rows (exists)       ← both clients
   internal/sidebar  space rows, display state, attention order   (from tui_nav.go)
   internal/announce what to notify and when                      (from notify.go)
   internal/explorer tree, git, jj, grep, history, review, finish (exists; split from its grid)
   internal/tickets, glitchtip, keyring, worktree, preset          (exist)
        │                                   │
   cmd/tend (TUI: draws into cells)    desktop (Qt Quick: draws natively)
```

Moving logic out of `cmd/tend` is a refactor of the terminal client: its
behaviour must not change, and `make check` is what proves that. Each move is
its own commit, before the desktop feature that needs it.

### Go and QML

- **Lists are Go models.** Spaces, agents, tabs, the file tree, issues: each is
  a `QAbstractListModel` implemented in Go (miqt supports subclassing it),
  with roles named for QML. A list changes by rows, not by being rebuilt, so
  the scroll position and selection in the view survive an update.
- **Actions go through one bridge.** A small C++ `Tend.Bridge` object with one
  invokable, `call(method, args)`, into Go, and one signal, `changed(topic)`,
  out of it. QML says `Bridge.call("pane.split", {pane: id, direction:
  "columns"})`; Go maps it to the client. One door, so every action the
  window can take is listed in one Go switch, as the TUI's menu actions are
  (tui_menu.go `runMenu`).
- **Layout comes from the server.** `tab.layout` gives each pane's rectangle in
  cells for an area; the window asks with its area in cells of its font and
  multiplies — the same function the TUI draws with, so the two show the same
  splits. Dividers are dragged with `pane.adjust`, as in the TUI.

### The window

```
┌──────────────┬─────────────────────────────────────────────┬──────────────┐
│ ⌕ go to…  ⌘K │  api ×   web ×   review ×   +               │ FILES  CHANGES│
│              ├──────────────────────┬──────────────────────┤ ISSUES       │
│ SPACES       │                      │                      │ ▾ src/       │
│ ▾ acme       │  claude  (terminal)  │  shell (terminal)    │   app.go  M  │
│   api   main↑2│                      │                      │   db.go   A  │
│   web   feat │                      │                      │ ▸ docs/      │
│ ▸ personal   │                      ├──────────────────────┤              │
│              │                      │  codex (terminal)    │──────────────│
│ AGENTS       │                      │                      │ diff app.go  │
│ ● claude  api│                      │                      │ +12 −3  [r]  │
│   ctx 42%    │                      │                      │              │
│ ◐ codex  web │                      │                      │              │
│ ✓ claude rev │                      │                      │              │
├──────────────┴──────────────────────┴──────────────────────┴──────────────┤
│ desktop · 3 agents · 1 waiting                          $1.20 today       │
└────────────────────────────────────────────────────────────────────────────┘
```

Left, the sidebar as the TUI's (spaces in groups and companies, branch and
ahead/behind, agents with state and context use). Middle, the tab's panes,
real terminals. Right, a dock with the files panel's views (files, search,
changes, history) and the issues, errors and tickets lists, native. Bottom, a
status line. Everything is a mouse target as well as a key.

## Status and plan

All the phases of the design are built (November 2026). What each was
checked against is in its commit; what was not is listed below.

| Phase | What | State |
|---|---|---|
| 0 | Window on a session: the focused pane, keyboard, resize | done |
| 1 | Sidebar (spaces, groups, agents and state, from internal/sidebar); tabs; splits with dividers; focus; the mouse in panes; scrollback; selection and copy; the weight test | done |
| 2 | Menus (internal/ui's), prompts, native notifications (internal/announce) and tend notify, the settings screen (internal/settings), the welcome, the theme, the kitty keyboard protocol, the input method | done |
| 3 | The files tab on explorer.Panel: tree, search, changes (stage, discard, commit, drafted message, merge, PR), history, branches, sync; document tabs for files (code highlighted, markdown, images) and diffs side by side with review comments to the agent | done |
| 4 | Dock tabs for issues and PRs, errors, tickets (servers and accounts are added in the TUI); screens for MCP servers, permissions, the agent manager, agent sessions (and "continue in…"), the context buffer, about, what's new, all tools | done |
| 5 | Command palette (Ctrl+Shift+P / Ctrl+Shift+K), the tray, files dropped on an agent, a tab in its own window, the spending screen | done |
| 6 | Tasks in the dock: the session's plan, with dates, agents started at a time, reminders for tasks without one, and the tracker's tickets beside them | done |
| 7 | WhatsApp for the agents: tend-whatsapp (MCP server, replies sent only when the owner approves) and its dock tab | done |
| 8 | Browser tabs (QtWebEngine, loaded on demand), attached to the session as a browser the agents drive | done |
| 9 | .deb packages, AppImage target, launcher entry, CI | done |
| 10 | Drawn as a window, after the owner's use: a sidebar of cards in two lists that scroll apart with a divider; the files tree as a file manager's (drawn icons, guides, the TUI's tree menu, a tooltip at the pointer, repositories folded); the window's own theme ([desktop] theme); the TUI's files panel left out of the window; the global menu's keybinds (the window's own keys) and phone view | done |

Companies came after the phases, from the owner's use (November 2026): the
sidebar had the filter by company from phase 1 and nothing to set it with,
so a company made in the terminal could not be chosen in the window and none
could be made there. The companies screen (`core/companies.go`,
`panels/Companies.qml`) is the TUI's companies panel: the chip beside the
"Spaces" heading (◆ and the company's name, ◇ all, a ! when an agent waits
in a space it hides) or the palette opens it; a company is made, renamed,
given its spaces by ticking them, chosen and deleted (asked first; its
spaces stay). The lists are `internal/sidebar`'s (`CompanyEntries`,
`CompanySpaces`), the TUI's own, and the company chosen is kept in the files
the terminal keeps it in (`internal/prefs`), so both open on the same one. A
space made while a company is chosen goes into it, and a space gone to that
the company hides chooses one that holds it, or all — as in the TUI.

The TUI's prefix keys the window lacked, after the owner asked what was
missing (November 2026), are its own keys now (`core/panekeys.go`,
`core/find.go`, `core/graphics.go`), on combinations a program in a terminal
does not read:

| Window | TUI | What |
|---|---|---|
| Ctrl+Shift+←→↑↓ | prefix h j k l | focus the pane on that side (session.Neighbor) |
| Ctrl+Shift+Alt+←→↑↓ | prefix r, then arrows | grow the pane in focus (WezTerm's keys for both) |
| Ctrl+Shift+L | prefix ; | back to the pane focused before |
| Ctrl+Shift+J | prefix u | the agent that has waited longest (sidebar.NextPending) |
| Ctrl+Shift+PgDown / PgUp | prefix > < | next / previous agent |
| Ctrl+Shift+Y | prefix y | type into every pane of the tab, each key encoded for each pane's program |
| Ctrl+Shift+F | copy mode / ? n N | find in the pane's history: the server's search, the pane scrolled to the match and the match marked |
| Ctrl+Shift+H | prefix e | the history in $EDITOR, zoomed over the tab |
| palette | prefix H J K L | swap the pane with its neighbour |

Not Ctrl+Shift+U for the next agent waiting: it is the desktop's typing of
a character by its code (IBus). The window also wears `[ui] dim_unfocused`
and `sidebar_side = "right"`, and draws the images a pane's program sends
with the kitty graphics protocol: the server's `pane.graphics`, each image
written once as a PNG to a folder of the window's and laid over the pane's
cells, where the TUI passes them on to its terminal.

The global menu's "detach" is the one item of the TUI's the window does
not offer: a window is left by closing it, and the session goes on either
way.

Not checked, and why:

- Real WhatsApp pairing and sending: no phone here; everything ran against a
  stand-in of the daemon and a fake connection.
- Real GitHub, GitLab, GlitchTip, Sentry and trackers: stand-in servers.
- The AppImage file itself (appimagetool is a download) and the CI workflow
  (GitHub Actions): written, not run.
- The browser's element picking by a real click inside a page, and the 🤖
  switch on the browser tab's toolbar clicked (agents driving the tabs were
  checked through `tend browser do` and `tend mcp serve`).
- Typing with an input method or dead keys into the window, the tray
  icon as drawn, the window's own keys (Ctrl+Shift+T and the others) and
  the tooltip under a real resting pointer: there is no way here to type
  into, point at or look at Wayland's surfaces; captures of the window are
  offscreen, the tooltip's forced on for them.
- The window's light theme on a light desktop: its colours are tested, not
  seen.

### Only in the window

Chosen by the owner (November 2026); all built (phase 5). The palette
opens with Ctrl+Shift+P or Ctrl+Shift+K rather than Ctrl+K, which is the
shell's kill-to-end-of-line in every pane.

- **Command palette** (Ctrl+Shift+P): every action and every space, tab and
  agent by name.
- **Chat or terminal** (`internal/core/chat.go`, `ChatView.qml`): a pane
  whose agent's conversation can be read (Claude Code's, so far) has a
  Chat | Terminal switch in its corner. As chat, the conversation the agent
  writes — read by the server, `pane.transcript`, through
  `internal/transcript`, tail first and then what is appended — is drawn
  over the pane: the user's words, answers in markdown, thinking and tool
  calls as lines that open, an edit's hunks as a diff card, and a card with
  "Open in terminal" while the agent waits for an answer. The box at the
  bottom types into the pane (a paste, then Enter); Stop is Esc. The
  terminal stays where the agent runs and stays subscribed under the chat;
  its output is what makes the chat read again (every 300 ms at most).
  Which panes are chat is this window's, never sent. The newest 150
  messages are kept. Orca's native chat, phase 1
  (`docs/superpowers/specs/2026-12-05-agent-chat-design.md`).
- **Send to an agent** (F2; `internal/server/relay.go`,
  `internal/session/relay.go`, `core/relay.go`, `panels/SendBox.qml`): a box
  over the window, from anywhere in it, the palette ("Send to agent…") or an
  agent's menu ("send message…", the agent picked). `@` lists every agent of
  the session — every space, whatever company the sidebar shows — the one in
  focus last, marked "(you)" and not offered. Enter sends; Ctrl+Enter sends
  and brings the answer back to the agent in focus when F2 was pressed (a
  plain shell in focus is refused in the box). The window only asks
  (`relay.send`); the server keeps the request as a relay in the session —
  so it crosses `tend handoff`; a restart from the state file drops it, said
  — and types it, headed `[from <agent> in <space>, request #N]`, only into
  a target that is idle and that its person has not typed into for 3 s
  (mouse and focus reports do not count): typed into a permission prompt
  its Enter would answer it. An agent tend put to sleep is woken for it in
  its conversation (and an origin asleep by the time its answer is ready),
  and, just woken, has its Enter pressed again if it does not start on the
  request, as `start_agent` does for a new agent. The answer is armed by a "working" published
  after the request was found free to type (events carry a sequence for
  this), and read when the target then stops — or, a stop missed, when the
  loop next looks: the text the turn ended with, found after the request's
  mark in its conversation once the newest message is the agent's ending in
  text and two reads agree (Claude Code's Stop hook runs before the file has
  the turn's last lines), waited for up to 5 s; a pane with no conversation
  to read gives its screen's last 40 lines. Clipped to 8 KB, it is typed as
  `[answer from <agent> in <space>, to request #N sent from here: “…”]` when
  the origin is free the same way; an answer that cannot be read is a
  notification, never an empty header. A pane closing ends its relays, and
  two hours end any; each is a notification. A chat pane gets the request
  as a prompt.
- **Chat panes** (`cmd/tend/acp.go`, `internal/acp`, `internal/server/chatpanes.go`):
  the new-tab menu's CHAT section opens a tab whose pane runs
  `tend acp claude` (or `codex`), which speaks the Agent Client Protocol to
  the agent's adapter (`claude-agent-acp`, `codex-acp`, installed with npm;
  a missing one is said in the chat with the package to install). The
  helper folds the agent's updates into a chat and tells the server
  (`pane.chat_report` on the automation socket, at most every 50 ms); the
  window reads it as it reads phase 1's (`pane.transcript`), 50 ms after a
  `pane-chat` event. So the answer streams as it is written and grows in
  place (a message told again with its id replaces itself), a tool call
  shows its status, the agent's plan is a checklist over the box, and a
  permission request is a card with the adapter's own options. What the
  window says goes to the helper (`pane.chat_send`, taken with
  `pane.chat_take`), not into the terminal: prompts one turn at a time, an
  answer to the question it was for (once), Stop as `session/cancel`. The
  pane opens as its chat; Chat | Log shows the helper's plain log, which is
  all the TUI has of it, and where a typed line is a prompt too. The
  helper owns the conversation: after `tend handoff` it is still running,
  reaches the new server and tells it the whole chat again, mid-turn
  included. Restarting the server (`tend kill -server`) runs the helper
  anew, with a new conversation. Verified against claude-agent-acp
  0.87.0 (streaming, a Write answered from the card, Stop, a handoff
  mid-answer) and codex-acp (one prompt). Design:
  `docs/superpowers/specs/2026-12-05-acp-chat-design.md`.
- **Add a project** (`internal/core/addproject.go`): the "+" beside
  "Spaces" opens "add project": `open folder…` (typed or chosen), `clone
  from URL…` (`git clone` off the main thread, said in the status line) and
  `new project…` (a folder made a git repository), each opened as a space
  with a terminal there. Clone and new always ask for the folder to put the
  project in, the group's folder written in when it has one, with Choose…
  for the system's picker. `group: … ›` at the top chooses the group it
  goes in, or names a new one; `new group…` makes an empty group (the
  server's `group.new`) for spaces to be put in afterwards; a group's own
  menu has `add project here…`. Not on a window over ssh: the
  folders and the clone would be this machine's, not the server's.
- **The welcome screen**: a window on a session with nothing in it, or on a
  space with no tab, shows the mark, the same three ways of adding a
  project (and New space / New tab) and the keys to start with. The window
  no longer opens a shell into an empty session on its own; Ctrl+Shift+N
  makes a new space.
- **A tab beside the main area** (`internal/core/split.go`): a terminal,
  browser or file tab dragged from the tab bar onto an edge of the content
  (within 35% of it, a shadow showing the half it would take) is docked
  there, and the main area — the tab shown, its terminals laid out in what
  is left — keeps the rest. A docked terminal tab is laid out by the server
  in the side's area (`split.area`), as the tab shown is in the main one,
  both live and typed into. Docking the tab shown shows another in its
  place; going to the docked tab takes it back. One split per space; the
  divider is dragged (20%–80%); the × on the side's header, dragging the
  tab back onto the tab bar, or closing it undocks. The split is what one
  person is looking at: the window's, never sent to the server, and not
  kept across restarts. A terminal tab dragged out of the window still
  opens in one of its own.
- **Links and file paths in a pane** (`internal/core/links.go`): ctrl+click
  on a web link opens a menu with tend's browser, the system browser and
  copy; on a file path an agent printed (`src/main.go:12`), the editor at
  that line, "Show in folder" (the file manager, the file selected) and
  copy. A path counts only if it is on this machine: a relative one is
  looked for from the folder the pane started in, then its space's (not a
  shell's later `cd`), and git diff's `a/`/`b/` are dropped when that finds
  nothing; none on a window over ssh. Ctrl held
  underlines what a click would act on. It is taken before the program,
  which holds the mouse in agents' panes; a ctrl+click on nothing still
  reaches the program.
- **The window's own keys**, as a desktop terminal's (Ctrl+Shift and
  Ctrl+PgUp/PgDn, which programs in a pane do not read): new tab, close
  pane, next and previous tab, split, the files tab. The global menu's
  "keybinds" lists them; every other key goes to the pane in focus.
- **Its own theme** ([desktop] theme): neutral greys and one blue, light or
  dark as the desktop is; "tui" wears the TUI's instead.
- **Its own title bar** ([desktop] title_bar, "tend" by default): the
  window has no frame of the system's; the tab bar is its title bar, as a
  browser's, with minimize, maximize and close where the desktop puts every
  window's — GNOME's button-layout, read from gsettings (or the desktop
  portal) and followed as it changes: "close,minimize,maximize:" puts them
  on the left, in the sidebar's header, as a Mac's — and the dock under it. Dragging the bar's empty part or the sidebar's header moves the
  window, a double click maximizes it, and its edges resize it — all through
  the system (startSystemMove, startSystemResize), so snapping and the
  desktop's rules hold on Wayland and X11. A hairline stands for the shadow
  a frameless window loses. "system" gives the desktop's own bar back, for a
  window manager that does badly with a window drawing its own; read when the
  window opens, since a frame changed on a window already up is a new
  platform window. A tab in a window of its own keeps the system's.
- **Tray icon and native notifications** with the agents' states: a blocked
  agent is seen with the window closed, and its question answered from the
  notification.
- **Drag and drop into an agent**: a file or image dropped on its pane is
  given to it (the path, or the image as Claude Code takes a pasted one).
- **A tab in its own window**: drag a tab out to put it on another monitor.
- **Diff and review side by side**, with comments on lines sent to the agent
  (the files panel's `r`, with a real diff view).
- **Spending dashboard**: context, tokens and cost per agent and per company
  over the day and the week, as charts (data from `internal/usage` and
  `internal/activity`).
- **Rendered previews**: markdown, images and PDFs in the dock, natively.

### Modules asked for beyond the TUI

- **Browser in a tab.** A web page as a tab beside the terminals, which the
  agents can drive (tend's browser already lets them, through the extension
  in an outside Chromium: `internal/browserext`). There is no light engine to
  embed in Qt on Linux — WebKitGTK is GTK's and cannot be put inside a Qt
  window on Wayland, and QtWebView falls back to QtWebEngine there — so the
  tab is QtWebEngine (Chromium), held to rule 1 by loading it only when a
  browser tab is opened: the QML for it is a separate component that imports
  QtWebEngine, the Go binary does not link it, and its renderer processes
  exist only while such a tab does. Ubuntu's package is about 200 MB on disk.
  Decided with the owner (November 2026): QtWebEngine, loaded on demand. The
  agents drive it as they drive the outside one.
- **WhatsApp for the agents.** The owner serves customers on WhatsApp, and the
  agents need to read those conversations (and draft replies). Shape: an MCP
  server, `tend whatsapp serve`, beside tend's own (`tend mcp serve`), with
  tools to list chats, read a chat, search, and *propose* a reply — sending
  is put to the owner, as the guard puts a destructive command (the
  conversations are with customers; a reply in the owner's name is theirs to
  approve). Messages stay on the machine. The way in, decided with the owner
  (November 2026): linking the existing number as a companion device, as
  WhatsApp Web does, through whatsmeow (Go, MPL-2.0), for its history and
  its live messages. The owner chose it knowing it is against WhatsApp's
  terms and that the number can be banned for it; tend says so when it is
  set up. The official Business Platform (Cloud API) was the alternative:
  no risk, but only a number registered for it, no history, and a public
  HTTPS webhook. whatsmeow keeps its session in SQL: with a pure-Go driver
  (modernc.org/sqlite), so tend stays without cgo, and in a module of its own
  if its size would weigh on the tend binary — to be measured.
- **Planning.** A place for the work ahead: tasks with dates, as a list and a
  calendar, tied to spaces and agents, with the tickets tend already reads
  (Linear, Jira, ClickUp) among them; a task can be given to an agent to
  start at a time. The tasks are the session's (server state, so the TUI and
  the phone see them too), and an agent started for one is started as
  `agent.start` starts one now. Decided with the owner (November 2026).
  The calendar is the **agenda**, a screen of its own (`core/agenda.go`,
  `panels/Agenda.qml`; the menu's "agenda", the palette, Ctrl+Shift+A): day
  and week as an hour grid, a task as tall as its duration and beside the
  ones it overlaps, month as a page of days; the overdue and undated tasks
  on the left; the task picked edited on the right (time, minutes,
  priority, status, project, labels, repeat, agent, notes). A task is
  dragged to another day and hour — a drop on the all-day row or a month's
  day keeps its hour — and its bottom edge dragged changes its length, in
  quarters of an hour. Filters by project, label and priority are this
  window's; the tasks are the server's, read again on `tasks-changed`. A
  server without the `agenda` feature is said to be older on the screen,
  since it would drop the new fields without a word.
  A WhatsApp message becomes a task from the tab: hovering it offers
  "+ task", which opens the agenda on a new one — the message's first line
  its title, the message its notes — linked to the message. A linked task's
  "open chat" gives way to the WhatsApp tab on that chat, scrolled to the
  message and marked; one older than the chat's last 200 is said to be.
  An agent does the same with add_task's `whatsapp_chat` and
  `whatsapp_message`, from the ids the WhatsApp tools give it.
- **The WhatsApp screen** (`panels/Messenger.qml`; ⤢ on the tab, or the
  palette's "WhatsApp"): the dock's tab drawn as a messenger's window, which
  the owner asked for, finding the tab cramped to read a conversation in.
  The chats on the left, each with an avatar (initials on its colour, 👥 for
  a group, 👤 for a number with no name), when it last spoke (09:12,
  Yesterday, Thu, 20/11) and its last message with media said by an icon
  (🎤 Voice message 0:42, 📷 its caption); the chat open on the right, its
  messages as the tab draws them (`WAMessage.qml`, shared), its agents'
  proposed replies above, and a box to write in whose message is sent only
  once confirmed. The tab stays, for a glance.
- **The file editor** (`core/editor.go`, `Editor.qml`,
  `qtterm/highlighter.cpp`): a file opened from the files tab is edited in
  its tab, asked for by the owner (November 2026) instead of an editor in a
  terminal. Qt's own TextEdit — its cursor, selection, undo, input methods —
  coloured as it is typed by a QSyntaxHighlighter that asks Go's
  highlighter (`explorer.HighlightLine`) for each line, so the editor, the
  read-only view and the TUI's preview colour from one lexer. The text is
  the window's: one Editor per file open, in every space, kept in a
  ListModel updated in place so a state update does not remake them; Go
  reads and writes the file only when asked, through `Bridge.ask`, a call
  answered at once on the main thread (a file read or written, never the
  server). Saving writes beside the file and renames over it, through a
  link, keeping the mode and \r\n line ends, and is saved from the
  document's raw text (TextEdit's text turns non-breaking spaces into
  spaces). The files open are looked at every second: a file changed on
  disk is taken in at once when nothing is unsaved, asked about when
  something is, and a save over it asks before overwriting. A file opened
  twice is one tab; a tab or window closed with changes not saved asks.
  Ctrl+S saves, Ctrl+F finds, Ctrl+H replaces; markdown has a rendered
  preview. Not edited: a file cut short to be shown (over 2 MB), and one
  not in UTF-8 — they are shown read-only as before.
- **Servers** (`core/servers.go`, `panels/Servers.qml`; the button with two
  racks atop the sidebar, the palette, Ctrl+Shift+M): the machines tend works
  on, asked for by the owner (November 2026). The list is `tend machine`'s
  (`internal/machines`, herdr's saved SSH endpoints), so the window and the
  terminal share it; adding one runs `tend machine add`, which checks tend
  is there before saving, and an add that needs a person — a host key to
  accept, tend to install there — is offered to finish in a terminal tab.
  Each machine that is on is checked as the screen opens: connected to as
  its window would be, its spaces and agents counted, let go. **Choosing one
  opens a window of its own on it** (`-ssh target -s session -label …`): the
  owner chose that over moving one window between machines, the TUI's way.
  The new window says on a pipe once it is up, or the one that opened it
  shows why it could not (its error, which a window started on its own wrote
  nowhere). With machines saved, the window opens on this screen to choose
  where to work, unless `[desktop] servers_at_start = "here"` (its "next
  time without asking", or the settings). A window on another machine
  connects with ssh's non-interactive options — there is no terminal for a
  password or a host key — so a machine is reached with a key or not at all,
  and the failure is said in words. Its terminals, agents, tabs, tasks and
  agenda are the far session's; the dock's files, issues, errors and tickets,
  which read the project's folder on this computer, say so instead of
  showing this machine's. Tested against `tend bridge` through a stand-in
  for ssh (TEND_SSH), not a real sshd.
- **The integrations tend has** come over as native panels: git and jj,
  GitHub and GitLab issues and PRs, errors (GlitchTip, and Sentry through the
  same client — tested against a stand-in of Sentry's API, not sentry.io),
  tickets, MCP, permissions.

Programs that already run in a pane (`tend files`, `tend view`) still work in
the window as terminals until their native panels replace them.

