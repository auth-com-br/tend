# Plugins beyond herdr — WhatsApp and the calendar out of the core

Status: **phase 0 done** (see below); phases 1–5 not started. Decided by the owner on 2026-12-01:

- WhatsApp and the calendar become plugins, and so will what comes after them.
- The calendar is **entirely** a plugin: its own store, its own scheduling of
  repeats, its own tools. tend's core keeps only tasks that start agents.
- A plugin draws its desktop screens with **its own QML**, loaded by
  tend-desktop from the plugin's directory.
- Official plugins live in **their own repositories** and are installed with
  `tend plugin install owner/repo`, as herdr's are. The `tend-whatsapp` .deb
  is gone: WhatsApp is installed from the window's Plugins screen (or
  `tend plugin store install whatsapp`), see PORTING.md, "Different from herdr
  on purpose".

## Where this starts from

tend already has herdr's plugin host (`internal/plugin`, `internal/server/plugins.go`,
`cmd/tend/pluginscmd.go`; see PORTING.md §4). herdr's plugin is terminal-only on
purpose: a manifest of argv commands — build, startup, actions, event hooks,
terminal panes, link handlers — that talk back through the CLI and the socket.
No plugin in herdr can add an MCP tool, keep a long-running process, add a CLI
command or draw anything that is not a terminal (herdr's `plugins.mdx`,
`app/api/plugins/`). Everything below is therefore **different from herdr on
purpose**, and each piece goes into PORTING.md's section of that name as it
lands.

What the two features are today:

- **WhatsApp** is already a separate module (`whatsapp/`, binary
  `tend-whatsapp`) with its own daemon and socket. In the core it leaves:
  the `tend whatsapp` dispatcher (`cmd/tend/whatsapp.go`), `add_task`'s
  `whatsapp_*` arguments (`internal/mcpserve/serve.go:319,734`), the
  WhatsApp-shaped `TaskLink` (`internal/session/task.go:87`), and ~1350 lines
  of desktop Go (`desktop/internal/core/whatsapp.go`, `wasend.go`,
  `walink.go`, `waaudio.go`) plus `Whatsapp.qml`, `Messenger.qml`,
  `WAMessage.qml` and their entry points.
- **The agenda** is not separate at all: its fields (Duration, Priority,
  Project, Tags, Parent, Repeat, Link, Completed) live on `session.Task`, are
  persisted in the snapshot, gated by `proto.FeatureAgenda`, exposed by the
  `task.*` methods, `add_task`/`update_task`, `tend task -dur -prio …`, and drawn
  by `desktop/internal/core/agenda.go` and `Agenda.qml`.

## The blocker for separate repositories: `internal/`

`whatsapp/` imports `internal/api`, `internal/mcpserve` and `internal/transport`.
Go checks `internal/` by import path, not by directory: the old code still
builds from another checkout as long as its module is called
`github.com/auth-com-br/tend/whatsapp`, and fails with "use of internal
package … not allowed" as soon as it is called `github.com/auth-com-br/tend-whatsapp`
(checked both ways, 2026-12-01). Keeping the old name to slip past the rule
would tie a plugin to packages that promise nothing, so phase 0 gives plugins
a public surface instead.

## Phases

Each phase ends green on `make check` (and `make desktop-check` where the
desktop is touched) and is committed on its own.

### 0. A public SDK — `sdk/`

Thin public packages in the main module, re-exporting what plugins need and
nothing else. The internal packages keep their code; `sdk/` is the promise.

- `sdk/socket`: tend's runtime and state directories, the automation socket
  path, `CheckSocketPath` (today `internal/transport`).
- `sdk/api`: a client for the automation socket and the request/response
  shapes a plugin uses: `notification.show`, `task.*`, `plugin.*`
  (today `internal/api`).
- `sdk/mcp`: the `Tools` interface and `ServeTools` (today
  `internal/mcpserve`), so a plugin's MCP server is served exactly as tend's is.
- `sdk/plugin`: the `TEND_PLUGIN_*` environment read into a struct.

`whatsapp/` switches to `sdk/` while still in this repository, which proves the
surface is enough before anything moves.

**Done.** `sdk/socket`, `sdk/api` (a `Client` with `Call` and `Notify`,
`*Error` carrying the server's code, `ErrNoSession`), `sdk/mcp` (`Serve`) and
`sdk/plugin` (`FromEnv`). The types are aliases of the internal ones, so
there is one implementation. `whatsapp/` imports nothing under `internal/`
any more; a copy of it outside the tree, renamed to module
`github.com/auth-com-br/tend-whatsapp`, builds and vets.

### 1. Manifest extensions in the core

New sections in `tend-plugin.toml` (`internal/plugin/manifest.go`), validated
like herdr's sections are (ids, argv commands, platforms, warnings for what is
unknown):

```toml
# `tend whatsapp link` runs this with the user's arguments appended.
# A built-in command of the same name always wins.
[[commands]]
name = "whatsapp"
description = "WhatsApp for the agents"
command = ["bin/tend-whatsapp"]

# An MCP server offered to the agents. tend registers it through internal/mcp
# (the same manager that installs tend's own server into claude, codex,
# gemini and dsh), as `tend plugin mcp <plugin-id> <id>`, so disabling the
# plugin makes the server refuse rather than leaving a dangling entry.
[[mcp]]
id = "whatsapp"
title = "WhatsApp"
command = ["bin/tend-whatsapp", "serve"]

# A long-running process. The server starts it when the plugin is enabled,
# restarts it with backoff when it dies, stops it when the plugin is disabled
# or unlinked, and leaves it running across a handoff. `socket` is where it
# answers JSON lines; it is what desktop screens talk to.
[service]
command = ["bin/tend-whatsapp", "daemon"]
socket = "daemon.sock"          # relative to TEND_PLUGIN_STATE_DIR
```

- `tend <name> …` falls through to `[[commands]]` of enabled plugins, executed
  with `reexec` as `tend whatsapp` is today, so `serve` keeps the agent's stdio.
- `tend plugin service status|start|stop|logs <id>`, and `plugin.service.*` on
  the socket.
- `[service]` is the one piece with real supervision in it; herdr's startup
  hooks are one-shot and unsupervised on purpose. The reason to differ: the
  WhatsApp connection and a calendar's reminders must outlive the command that
  started them, and today `tend-whatsapp` detaches itself with no one watching.

### 2. Desktop plugin host

tend-desktop reads the registry (`plugin.list`) and, for enabled plugins:

```toml
[[desktop.panels]]
id = "chats"
title = "WhatsApp"
icon = "✆"
qml = "qml/Chats.qml"           # relative to the plugin root
placement = "dock"              # "dock" tab, or "screen" (full window)
shortcut = "Ctrl+Shift+W"       # optional; the owner's keys config wins
palette = true                  # listed in the command palette

[desktop]
open_ref = "messenger"          # the panel that opens one of this plugin's refs
```

- The panel's QML gets a `Plugin` object: `call(method, params, done)` sends a
  JSON-lines request to the plugin's `[service]` socket; `onEvent` receives
  what the service pushes; `openRef(source, ref)` asks the window to open
  another plugin's ref (WhatsApp chat from a calendar event); `tend.*` exposes
  a short fixed list of the window's own actions (open a pane, notify).
- Dock tabs, the palette, the sidebar and `main.qml`'s screens stop listing
  WhatsApp and the agenda by name; they list what plugins declare.
- QML runs inside tend-desktop with the user's full trust, as plugin commands
  already run with it. Install previews it like any other command.
- Read `docs/DESKTOP.md` first; `make desktop-check` is the gate.

### 3. WhatsApp moves out

- The logic in `desktop/internal/core/whatsapp.go`, `wasend.go`, `walink.go`
  and `waaudio.go` becomes daemon methods where it is not one already (most of
  it is a client of the daemon); the QML moves into the plugin, talking to
  `Plugin.call`.
- `whatsapp/` becomes repository `auth-com-br/tend-whatsapp` with a
  `tend-plugin.toml` (`[[build]]` = `go build`, `[[commands]]`, `[[mcp]]`,
  `[service]`, `[[desktop.panels]]`).
- Removed from tend: `cmd/tend/whatsapp.go`, the Makefile's `whatsapp*`
  targets and its place in `make check`, CI, the site's download card, the `whatsapp_*` arguments of
  `add_task`.
- The linked device and its SQLite store move with a one-time copy from
  `$STATE/tend/whatsapp/` to the plugin's state directory, so the owner does
  not relink the phone.

### 4. The calendar plugin

Repository `auth-com-br/tend-calendar`, id `tend.calendar`:

- **Its own store** (a file under its state directory): events with title,
  notes, start, duration, priority, project, tags, parent, repeat rule, done,
  and `link {source, ref, label}` — `source` a plugin id, `ref` opaque to
  everyone but that plugin.
- **Starting an agent** is the core's job: an event with an agent and a prompt
  creates a tend task (`task.create` with `start_at`) and keeps its id. Its
  `task.changed` hook mirrors the task's status onto the event.
- **Repeats** are the plugin's: when an occurrence is done, it creates the next
  (the rules in today's `internal/session/repeat.go` move with it).
- **Tools**: `[[mcp]]` with list/add/update/complete for events, replacing the
  agenda arguments of tend's `add_task`. WhatsApp's `read_chat` description
  points the agent at the calendar's add tool with a link
  `{source: "tend.whatsapp", ref: "<chat>/<message>"}`.
- **CLI**: `tend calendar …` through `[[commands]]`, replacing `tend task`'s
  `-dur -prio -project -tags -parent -repeat`.
- **Desktop**: today's `Agenda.qml` and `agenda.go` logic as the plugin's
  `screen` panel, Ctrl+Shift+A kept as its declared shortcut.
- **Import**: on first start it reads `task.list` and copies every task that
  has agenda fields into its store, once, recording that it did.

### 5. The core loses the agenda

Only after the calendar has imported the owner's data:

- `session.Task` drops Duration, Priority, Project, Tags, Parent, Repeat, Link,
  Completed; the snapshot stops writing them and ignores them when read.
  `FeatureAgenda` is retired (kept in `KnownFeatures` as absent so an old
  desktop sees it gone, rather than failing).
- `internal/session/repeat.go`, the agenda parts of `mcpserve`, `api`,
  `taskcmd.go`, and `desktop/internal/core/agenda.go`, `Agenda.qml` and their
  entry points go.
- What stays: tasks with title, notes, status, due, start time, workspace,
  agent, prompt, pane — the scheduler that starts agents, and the dock's
  Tasks tab.

This is a server change: `make restart` loses running agents. On the owner's
machine it goes in with `tend handoff`.

## What is verified how

- MCP from a plugin: with the real `claude` in a pane, calling a WhatsApp tool
  and a calendar tool — not a fixture.
- Service supervision: kill the daemon, see it come back; handoff, see it keep
  running.
- Desktop panels: the window opened on the owner's machine with both plugins
  installed from their repositories, not linked from a checkout.
- Data: the owner's real agenda imported and compared, count by count, before
  phase 5.

## Still to decide

- Repository names and owner: `auth-com-br/tend-whatsapp` and
  `auth-com-br/tend-calendar` assumed.
- Plugin ids: `tend.whatsapp`, `tend.calendar` assumed.
