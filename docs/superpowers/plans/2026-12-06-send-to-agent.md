# Send to agent (F2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** F2 in tend-desktop opens a box where `@` picks a running agent; Enter types a request into it, Ctrl+Enter also brings its answer back to the agent the request came from.

**Architecture:** Relays are session data (`internal/session/relay.go`), so they persist and cross `tend handoff` with the rest of the snapshot. The server (`internal/server/relay.go`) delivers requests to free targets, watches state events, reads the answer (transcript or screen) and types it into the origin when free. The window asks over a new client method `relay.send` and draws the box (`SendBox.qml`).

**Tech Stack:** Go (server, session, proto, client), Qt 6 / QML (tend-desktop, its own module).

**Spec:** `docs/superpowers/specs/2026-12-06-send-to-agent-design.md`

## Global Constraints

- Shortcut: **F2**; palette entry "Send to agent…"; sidebar agent menu entry "Send message…".
- Box help text (English, as all UI): "Type @ to pick an agent. Enter sends it and you carry on here; Ctrl+Enter sends it and brings the answer back to the agent you are in. Esc closes."
- Request header: `[from <agent> in <space>] ` (or `[from <space>] ` when the origin is not an agent); answer header: `[answer from <agent> in <space>] `.
- A request is typed only into a free target (idle or done); otherwise it waits and the box says `<agent> is busy: it gets this when it stops`.
- Answer: last assistant message text when a conversation is readable (`PaneTranscript`), else last 40 lines of the screen; clipped to 8 KB; typed into the origin only when it is free.
- A relay is armed only after its request was typed and the target was then seen working; it fires when the target stops (idle). Blocked keeps it waiting.
- Relays expire after 2 hours; a pane closing ends its relays; a server started from the state file (not a handoff) drops relays found there. Every drop is a `Notify`, never silent.
- AGENTS.md: lock order server → pane runtime; no I/O under the server lock; `relay.send` in `server.Methods` and `proto.KnownMethods`; `proto.FeatureRelays` in `KnownFeatures`; against an older server the box says "this server cannot send between agents: run tend handoff".
- Code, comments, commits in English; commits `-s` with the Co-Authored-By line; `make check` and `make desktop-check` green before each commit.

## Review Focus

1. Target busy at send time (working or blocked on a permission prompt): the request is not typed until it is free, so it can never answer a prompt.
2. Target already working when the relay is made: the answer returned is from the turn the request started, never the end of an earlier turn.
3. Origin working when the answer is ready: the answer waits; it is not typed mid-turn.
4. `tend handoff` with a relay waiting: it continues on the new server; a restart from the state file drops it with a notification.
5. Either pane closed while a relay waits: the relay ends with a notification; nothing is typed into a reused or wrong pane.

---

### Task 1: Relays as session data

**Files:**
- Create: `internal/session/relay.go`, `internal/session/relay_test.go`
- Modify: `internal/session/session.go` (field, ID counter; closing a pane removes its relays and returns them), `internal/session/snapshot.go` (`Relays []RelaySnapshot json:"relays,omitempty"`, written in `SnapshotWith`, read in `Restore` keeping only relays whose panes exist)

**Interfaces:**
- Produces:
  ```go
  type RelayID uint64
  type RelayStage string // RelayWaiting (request not typed yet), RelaySent (typed; not yet seen working), RelayWorking (seen working), RelayAnswered (answer read; waiting for From free)
  type Relay struct { ID RelayID; From, To PaneID; Text string; Reply bool; Stage RelayStage; Answer string; Created time.Time }
  func (s *Session) AddRelay(r Relay) RelayID
  func (s *Session) Relays() []Relay            // copies, in ID order
  func (s *Session) SetRelay(r Relay) error     // ErrNoSuchRelay
  func (s *Session) RemoveRelay(id RelayID)
  ```
  Closing a pane (the existing close path) removes relays with From or To = that pane; expose `func (s *Session) RelaysOf(p PaneID) []Relay` for the server to notify before closing.

- [ ] **Step 1: tests** `TestARelayIsKeptInTheSnapshot` (add, snapshot, Restore → same relay, same stage/answer); `TestARelayWhosePaneIsGoneIsNotRestored`; `TestClosingAPaneEndsItsRelays`.
- [ ] **Step 2: run** `go test ./internal/session -run Relay` — Expected: FAIL, undefined `Relay`.
- [ ] **Step 3: implement.** IDs from a counter restored as max+1.
- [ ] **Step 4: run** — Expected: PASS.
- [ ] **Step 5: commit** `feat(session): relays, a request between agents as session data`.

### Task 2: The server's relays

**Files:**
- Create: `internal/server/relay.go`, `internal/server/relay_test.go`
- Modify: `internal/proto/message.go` (`MethodRelaySend = "relay.send"`, `FeatureRelays = "relays"`, `RelaySendParams{From, To uint64; Text string; Reply bool}`, `RelaySent{Queued bool}`; both in Known lists), `internal/server/serve.go` (Methods + dispatch), `internal/server/server.go` (start the relay loop with the server; on a start from the state file, drop restored relays with `Notify`), `internal/client/client.go` (`RelaySend(p) (proto.RelaySent, error)`)

**Interfaces:**
- Consumes: Task 1.
- Produces: `func (s *Server) SendToAgent(p proto.RelaySendParams) (proto.RelaySent, error)` — errors `ErrSameAgent` (From == To), `ErrNotAnAgentPane` for a To that is not an agent (reuse the existing error), `session.ErrNoSuchPane`.
- The loop: `s.Subscribe(64)`; on `EventPaneState`/`EventPaneClosed` for a pane in a relay, and on a 1-minute tick (expiry), step each relay:
  - Waiting → To free (`PaneStatus` idle) → `Submit(To, header+Text)` (no server lock held) → Sent (or removed when !Reply).
  - Sent → To working → Working.
  - Working → To idle → read answer → Answered.
  - Answered → From free → `Submit(From, answerHeader+Answer)` → removed.
  - Blocked: no step. Pane gone: remove + `Notify("Request dropped", …)`. Older than 2 h: remove + Notify.
- Answer: `PaneTranscript({Pane: To, Limit: 20})` → last message with Role "assistant", its text blocks joined; empty → last 40 non-blank lines of `ScreenText(To)`; clip 8 KB at a rune boundary with "…".

- [ ] **Step 1: tests** (fake agent states set via the existing report path — `ReportAgent`/hooks as other server tests do — and `sh` panes whose screens are read):
  - `TestARequestIsTypedIntoAFreeAgent`
  - `TestARequestWaitsForABusyAgent` (working, then blocked: nothing typed; idle: typed)
  - `TestTheAnswerComesBackToTheOrigin` (sent → working → idle → origin receives `[answer from …]` with the screen's last lines)
  - `TestTheAnswerWaitsForABusyOrigin`
  - `TestAnAnswerIsFromTheRequestsTurn` (To already working at send: the end of that turn does not fire it)
  - `TestARelayEndsWhenAPaneCloses` (a Notify event, nothing typed)
  - `TestARelayExpires` (clock injected: `relayNow func() time.Time`)
  - `TestRelaysCrossAHandoff` (handoff manifest carries the snapshot: build from `BeginHandoff`'s manifest as `handoff_test.go` does)
  - `TestRelaysFromTheStateFileAreDropped`
  - `TestEveryMethodServedIsKnownToTheClient` stays green.
- [ ] **Step 2: run** `go test ./internal/server -run 'Relay|Request|Answer'` — Expected: FAIL, undefined.
- [ ] **Step 3: implement.**
- [ ] **Step 4: run** with `-race` — Expected: PASS.
- [ ] **Step 5: commit** `feat(server): relay.send, a request typed into another agent and its answer brought back`.

### Task 3: The window's core

**Files:**
- Create: `desktop/internal/core/relay.go`, `desktop/internal/core/relay_test.go`
- Modify: `desktop/internal/core/state.go` (`State.SendTargets []SendTarget` — every agent pane of the session: `{Pane uint64, Agent, Space, State string, Self bool}`, Self = the pane in focus; `State.SendOpen *SendBoxState{To uint64}` when the box was asked open from a menu), `desktop/internal/core/menu.go` (agent menu "Send message…" → `OpenSendBox(pane)`), `desktop/cmd/tend-desktop/main.go` (bridge `relay.send {to, text, reply}` → `SendToAgent`, `sendbox.open {to}`, `sendbox.close`)

**Interfaces:**
- Produces: `func (s *Session) SendToAgent(to uint64, text string, reply bool) (queued bool, err error)` — From is the pane in focus; with reply and a focus that is not an agent, error `errNoAgentToAnswer` ("the answer needs an agent to come back to: focus one first"); against a server without `FeatureRelays`, `errNoRelays` ("this server cannot send between agents: run tend handoff"). `func (s *Session) OpenSendBox(to uint64)`, `CloseSendBox()`.

- [ ] **Step 1: tests** (real server, as core tests do): `TestSendTargetsListEveryAgent` (two spaces, both listed, focus marked Self); `TestSendToAgentTypesIntoTheTarget`; `TestReplyNeedsAnAgentInFocus`; `TestTheAgentMenuOpensTheBoxForIt`.
- [ ] **Step 2–4:** fail, implement, pass (`go test ./internal/core -run 'Send|Relay'`).
- [ ] **Step 5: commit** `feat(desktop): sending to an agent in the window's core`.

### Task 4: The box

**Files:**
- Create: `desktop/cmd/tend-desktop/qml/SendBox.qml`
- Modify: `desktop/cmd/tend-desktop/qml/main.qml` (F2 `Shortcut` with `context: Qt.ApplicationShortcut`, also when a terminal, the browser or a chat has focus; the box over the window), `desktop/cmd/tend-desktop/qml/panels/Palette.qml` ("Send to agent…"), `desktop/cmd/tend-desktop/qml/panels/Keys.qml` (F2 listed)

- The box: title "Send to an agent"; a chip for the picked agent (`@name ▸ space · state`); the text field (multi-line, Shift+Enter a new line); `@` at the start or after a space opens the list from `st.sendTargets` (Self shown "(you)", not pickable), filtered by what follows `@`, ↑/↓/Enter/click to pick; the help text of the Global Constraints under a rule; Enter → `relay.send` reply false; Ctrl+Enter → reply true; with no agent picked, a line "pick an agent with @ first"; an error from the core is a red line in the box and the box stays open; a queued send closes the box and shows the busy line as the window's status.
- [ ] Verify in Xvfb :97 (never the owner's desktop) with two spaces, a fake agent state reported in each (`pane.report_agent`): F2 from a terminal, `@` list, pick, Enter, the text in the other pane; Ctrl+Enter; Esc; the palette and the sidebar menu. Read the screenshots.
- [ ] Commit `feat(desktop): F2 sends a request to another agent`.

### Task 5: Real agents, docs, gates

- [ ] Throwaway session in Xvfb :97 with two real Claude Code agents in two spaces (a scratch folder each): from A, F2 @B "create hello.txt with ok" Enter — B does it, A untouched; Ctrl+Enter "what is 2+2? answer only the number" — A receives `[answer from …] 4`; a request to B while B works waits and arrives after.
- [ ] Docs: `docs/DESKTOP.md` (Send to agent), `docs/PORTING.md` (row: herdr has no such thing), `CHANGELOG.md`.
- [ ] `make check`, `make desktop-check`, read the results; commit `docs: sending to another agent`; `make install INSTALL_DIR=$HOME/.local/bin`, `make desktop-install INSTALL_DIR=$HOME/.local/bin`, check the files' times.
