# ACP chat panes — design

Date: 2026-12-05. Status: approved by the owner in conversation ("perfeito vamos na tua sugestão").

## Intent

The owner wants what Orca calls "chat or terminal": talk to a coding agent in a
chat, not only in its terminal. Phase 1 (`2026-12-05-agent-chat-design.md`)
reads Claude Code's conversation file and draws it over the pane; it cannot show
an answer as it is written, nor answer a permission request, because the file is
written a whole block at a time and the agent's questions live in its TUI.

This phase speaks the Agent Client Protocol (ACP) to the agent: the answer
streams in, tool calls show their status live, permission requests are buttons
in the chat, and the same code serves Claude and Codex.

## Goals

- A **chat pane**: a new kind of pane, opened from the "+" of the tabs as
  "New chat › Claude" or "New chat › Codex", in the space's folder.
- Streamed text and thinking, tool calls with their status (pending,
  in progress, completed, failed), the agent's plan as a checklist,
  permission requests answered with the options the agent offers, Stop.
- The conversation belongs to the session (server), not to a window: closing
  and reopening the window, or a second window, shows the same chat and the
  same pending question.
- It survives `tend handoff` with the agent mid-turn.

## Non-goals (this phase)

- A chat UI in the TUI. ("nada de chat no tui".) The TUI shows the pane's plain
  log (below) and nothing more.
- Offering tend's files or terminals to the agent (`fs/*`, `terminal/*` client
  capabilities): the adapters use their own tools.
- Images or files attached to a prompt; choosing the agent's mode or model;
  `session/load` of an older conversation from a list.
- Replacing phase 1: the Chat | Terminal switch over a terminal running
  `claude` stays as it is.

## Anti-goals

- A second copy of the agent for the chat beside the one in the terminal: two
  conversations that disagree.
- A pane kind without a pty. Every pane path in tend — layout, resize,
  persistence, restore, handoff — assumes a process in a terminal; a pty-less
  pane would touch all of them.

## Approaches considered

1. **stream-json** — run `claude -p --input-format stream-json --output-format
   stream-json`. Claude only; no permission round-trip in the protocol.
2. **ACP** (chosen by the owner) — standard JSON-RPC over stdio; adapters
   already installed on the owner's machine: `@agentclientprotocol/claude-agent-acp`
   0.87.0 and `@agentclientprotocol/codex-acp` 2.2.2 (global npm). Serves other
   agents later with no new code.
3. Turning phase 1's switch into ACP — rejected: the agent would run twice.

Within ACP, where the ACP client runs (my call, explained to the owner):

- **In the server, pane without a pty** — rejected, see anti-goals.
- **In a helper in a pane (chosen)** — the pane runs `tend acp <agent>`, a
  hidden subcommand of the tend binary. It is an ordinary pty pane, so layout,
  persistence and handoff already work; the helper holds the ACP connection
  and reports to the server, which keeps the chat and tells the windows.

Neither herdr nor the local Orca checkout (2026-09-15) has ACP code; the
reference is the ACP specification (agentclientprotocol.com, protocol v1).
Recorded in `docs/PORTING.md` under "Different from herdr on purpose".

## Design

### The helper: `tend acp <agent>`

- Resolves the adapter: `claude` → `claude-agent-acp`, `codex` → `codex-acp`,
  looked up on PATH (a missing adapter is an error shown in the pane and the
  chat, naming the npm package to install). Any other name is run as given, so
  another ACP agent works without code.
- Starts the adapter with stdio pipes, in the pane's directory, and speaks ACP
  v1: `initialize` (protocolVersion 1, no fs/terminal capabilities,
  clientInfo tend), `session/new` (cwd = the pane's directory, mcpServers
  empty), then `session/prompt` per user message, `session/cancel` for Stop,
  and answers `session/request_permission` with the user's choice.
- Dials the session's server as a client (the pane knows its session, as
  `tend api` does) and reports with a new method, `pane.chat_report`:
  the updates it received, already folded into the chat model (below).
- Receives what the windows ask through a new event, `pane-chat-input`
  (pane id, kind: prompt | permission | cancel, text or option id), which
  only the helper of that pane acts on.
- Writes a plain log to its own terminal: "you: …", the agent's text as it
  completes, "tool: Bash — completed". It is what the TUI and the Terminal
  view of the pane show. Typing a line into it and Enter sends it as a
  prompt, so the pane is usable from the TUI without a chat UI.
- Agent stderr goes to the log; the adapter exiting ends the helper, and the
  pane exits as any pane whose program ends.

### The chat model (server)

The server keeps, per chat pane, the messages in the phase 1 model
(`proto.ChatMessage` / `ChatBlock`), so the desktop's chat view draws both:

- `agent_message_chunk` / `agent_thought_chunk` append to the current
  assistant message's last text / thinking block (a new block when the kind
  changes); `user_message_chunk` likewise for the user's.
- `tool_call` adds a `tool-use` block (title, kind, raw input clipped as in
  phase 1) with a status; `tool_call_update` changes its status and attaches
  its content (text clipped to 4000 bytes; a diff becomes the phase 1
  `ChatPatch`, computed from oldText/newText, 40 hunks of 400 lines at most).
- `plan` replaces the pane's plan (entries with content, priority, status).
- A permission request is kept as the pane's pending question (title, tool
  call, options) until answered or cancelled.
- The turn's state (working while a prompt is unanswered, idle after its
  stopReason, blocked while a question is pending) is reported as the pane's
  agent state, so the sidebar, notifications and "needs you" work unchanged.
- At most 500 messages are kept; older ones are dropped.

The chat is read with phase 1's `pane.transcript`: for a chat pane it answers
from memory, with a revision as the cursor; a message already sent whose
content grew (a streaming block) is sent again whole with its id, and the
client replaces it. Changes are announced by a `pane-chat` event, so the
desktop reads at once instead of on the 300 ms output debounce; streaming
updates are coalesced to at most one event per 50 ms per pane.
`pane.transcript`'s answer gains `plan` and `question`.

The chat is not persisted to the state file in this phase: after a server
restart (not a handoff) the helper is a new process with a new ACP session,
as a restored terminal pane is a new shell.

### Methods and events

- `pane.chat_report` (helper → server): the updates.
- `pane.chat_send` (window → server): prompt text, permission answer
  (option id), or cancel; the server emits `pane-chat-input` to the helper.
  Sending while no helper is connected is an error ("the agent is not
  running").
- Event `pane-chat` (server → windows): a chat pane's chat changed.
- Both methods go in `server.Methods` and `proto.KnownMethods`; the event's
  feature `FeatureACPChat` goes in `proto.KnownFeatures`.

### The desktop

- Tabs "+" menu: "New chat › Claude", "New chat › Codex" — a new tab in the
  space running `tend acp claude` (or codex), with a title "Claude chat".
- A chat pane opens as chat; its switch says Chat | Log.
- The chat view (phase 1's `ChatView.qml`) gains: text that grows in place,
  a tool line's status (dot colour and a label), the plan as a checklist above
  the composer, the pending question as a card with one button per option
  (allow once / always, reject), and Stop sending a cancel.
- Sending from the composer calls `pane.chat_send` instead of typing into the
  pane.

## Left to the builder

- Exact names of Go types and files; the JSON-RPC framing code (a small
  hand-written client over newline-delimited JSON — no new dependency).
- Colours and spacing, following the existing chat view.
- How the helper finds its session's socket (the same way `tend api` does
  inside a pane).

## Verification

- Unit tests: ACP update folding into the chat model; diffs into hunks;
  clipping; the coalescing of events; methods known to the client.
- An end-to-end test with a fixture ACP agent (a small Go program in testdata
  that speaks the protocol) — labelled as a fixture.
- The real `claude-agent-acp` in a throwaway session in Xvfb :97: a streamed
  answer, a tool call, a permission request answered from the chat, Stop, and
  a `tend handoff` mid-turn. State what was and was not verified.

## What the real adapter does (spike, 2026-12-05)

`claude-agent-acp` 0.87.0 driven by a throwaway script, on the owner's
account, asked to write a file:

- `initialize` answered protocolVersion 1, `loadSession: true`, prompt
  capabilities image and embedded context; `session/new` answered a session
  id and modes — the default is "Manual: always ask before making changes".
- Updates seen: `tool_call` (status pending, title "Preparing file…", empty
  rawInput), several `tool_call_update` growing the title ("Write oi.txt"),
  rawInput and content (`{"type":"diff","path","oldText":null,"newText"}`),
  `agent_message_chunk` with a `messageId`, `usage_update`,
  `available_commands_update`, `session_info_update`, and `_auth/status_update`
  notifications. Unknown kinds are ignored, never an error.
- `session/request_permission` came **with id 0** — request ids are any JSON
  value and must be echoed as received — carrying the tool call and options
  `allow-once` (allow_once) and `allow-with-updates` (allow_always), …
- Answered with `{"outcome":{"outcome":"selected","optionId":"allow-once"}}`,
  the file was written and the prompt ended with `stopReason: end_turn` and a
  `usage` (tokens) the chat can show.
- The captured exchange is kept as a test fixture
  (`internal/acp/testdata/claude-write.jsonl`).
