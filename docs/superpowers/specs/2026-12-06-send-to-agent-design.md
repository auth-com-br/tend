# Send to agent (F2) — design

Approved by the owner on 2026-12-06.

## Intent

The owner works with several agents, each in its own space and each
responsible for its own system (tend, a billing system, an email API…).
Work in one often needs work in another: "@api, create an endpoint /call
that does xyz". Today that means leaving the space, finding the agent's
pane, typing there, and coming back. The owner wants to ask another agent
from wherever they are, and either forget about it or have the answer
come back to the agent whose task depends on it.

## Goals

- From anywhere in tend-desktop (a terminal, a chat, the browser), **F2**
  opens a small box over the window.
- In the box, **@** lists the agents running in the session — name,
  space, state — filtered as one types, picked with Enter or a click.
- The box has a help text saying how it works.
- **Enter** sends: the text reaches the picked agent as if typed in its
  pane, headed by a line saying which space it came from. The box closes;
  the agent one was in is not involved. The existing "done" state and
  notification say when the other finishes.
- **Ctrl+Enter** sends and brings the answer back: when the picked agent
  has worked and stopped, its last answer is typed into the agent the
  request came from (the pane in focus when F2 was pressed), as a message
  saying whose answer it is. If that agent is working then, the answer
  waits until it stops.
- The same box from the palette ("Send to agent…") and from an agent's
  menu in the sidebar ("Send message…", the agent already picked).

## Non-goals

- A trigger character typed in the terminal (`@`, `#`, `>`, `&`): every
  one belongs to the program in the pane (Claude Code's file mentions, the
  shell's comments and redirections), and tend cannot know where in a line
  one is typed.
- The TUI. This is tend-desktop's (the TUI has its own ways to reach a
  pane; it may follow later).
- Agents conversing back and forth on their own. One request, at most one
  answer back. Agents that want a conversation already have tend's MCP
  `send_message` with `wait`.
- `@` in the chat composer: the next step, reusing the same list; not in
  this plan.

## Anti-goals

- The text must never reach the wrong pane, nor the pane the owner is
  in, when it was meant for another.
- An answer must never be typed into an agent mid-turn.
- Nothing typed must be lost silently: a target that closed, or an answer
  that cannot be read, is said.

## Approaches considered

1. **A trigger character in the terminal** — rejected: conflicts above.
2. **Only in the chat composer** — rejected as the only way: the owner
   mostly works in the terminal.
3. **A shortcut that opens tend's own box, `@` inside it** — chosen. The
   owner asked for a shorter shortcut than Ctrl+Shift+S; F2 is one key that
   neither Claude Code, the shell nor tend-desktop uses.

For "bring the answer back", the follow-up (watching the target, reading
its answer, waiting for the origin to be free, typing it) lives in the
**server**, not the window: it is a fact about the session, must survive
the window being closed or reconnecting, and the server already has the
agents' states, transcripts and screens. The window only asks.

## How it works

- A new client method, `relay.send {from, to, text, reply}`. The server
  types into `to` — a paste then Enter, as the chat's Send does; for a
  chat pane (`tend acp`), a prompt through `pane.chat_send` — the text
  headed by `[from <agent> in <space>]`.
- The request itself is typed only into a target that is free (idle or
  done). A target that is working, or blocked on a question, gets it when
  it next stops: typed into a permission prompt, the text and its Enter
  could answer it — approve a tool call — and typed mid-turn it would
  make "the answer" ambiguous. The box says so ("api is busy: it gets
  this when it stops"). *(Builder's call, recorded for the owner.)*
- With `reply`, the server keeps a relay {from, to, sent-at}. It is armed
  when the request has been typed into `to` (which was free then) and
  `to` is seen working after it, and fires when `to` then stops (idle or
  done) — so it never answers with the end of a turn begun before. A `to` that becomes blocked (waiting for its person)
  keeps the relay waiting. The answer:
  - a pane with a readable conversation (Claude Code's transcript, a chat
    pane's chat): the last assistant message's text;
  - otherwise: the last lines of its screen, trimmed (40 lines);
  - clipped to a bound (8 KB) so one answer cannot flood the origin.
  It is typed into `from` as `[answer from <agent> in <space>] …`, when
  `from` is not working; if it is, when it next stops.
- Requests and relays waiting are kept with the session's state, so they
  survive `tend handoff` — how the owner deploys — and a server restart.
  After a restart the panes are new programs: a relay whose pane came back
  as a new shell is dropped, and that is said in a notification, never
  silently. *(Builder's call, recorded for the owner.)*
- A relay ends when delivered, when either pane closes (said as a
  notification), or after 2 hours (said too).
- Relays are listed in the snapshot (FeatureRelays) only as a count per
  pane, so a pane can show it is waiting on another; not required for
  the first version — left to the builder.

## The box (tend-desktop)

```
┌ Send to an agent ──────────────────────────────────────────┐
│ @api ▸ email · working                                     │
│ create an endpoint /call that does xyz▌                    │
│────────────────────────────────────────────────────────────│
│ Type @ to pick an agent. Enter sends it and you carry on   │
│ here; Ctrl+Enter sends it and brings the answer back to    │
│ the agent you are in. Esc closes.                          │
└────────────────────────────────────────────────────────────┘
```

- UI text in English, as all of tend's interface is (the builder's call;
  the owner may ask for Portuguese).
- The list under `@`: agents of the whole session (not just the current
  company), the agent's name, its space, its state; the pane in focus is
  marked "(you)" and cannot be picked as `to`.
- Ctrl+Enter with no agent in focus to answer to (focus on a plain shell
  or the browser): refused with a line in the box saying so; Enter still
  works.

## Constraints

- AGENTS.md: server lock order, no I/O under the server lock, every
  behaviour change tested, the method in `proto.KnownMethods`, the feature
  in `proto.KnownFeatures`; against an older server the box says "this
  server cannot send between agents: run tend handoff".
- Verified against real Claude Code agents in two spaces, not only
  fixtures.

## Left to the builder

- Exact wording of the header lines, the bounds (40 lines, 8 KB, 2 h)
  within reason, the list's layout.
- Whether the sidebar shows a pane waiting on a relay.
