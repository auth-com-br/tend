# Agent chat (chat or terminal) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Claude pane in tend-desktop can be shown as a chat — its conversation read from the transcript Claude Code writes, with a composer that types into the pane — or as the terminal, toggled per pane.

**Architecture:** A pure decoder (`internal/transcript`) turns Claude JSONL lines into `proto.ChatMessage`s, ported from Orca's `transcript-line-decoders-claude.ts`. The server answers `pane.transcript` by reading the file of the conversation it already knows for the pane (`Server.AgentSession`), tail-first and then incrementally by byte cursor. The desktop core keeps which panes are in chat view (client state), fetches on toggle and on pane output (debounced), and puts each chat pane's messages in `State` as pre-marshalled JSON; `ChatView.qml` draws them over the pane, whose terminal stays subscribed underneath.

**Tech Stack:** Go (server, core), Qt Quick/QML (desktop), JSON over tend's protocol.

**Spec:** `docs/superpowers/specs/2026-12-05-agent-chat-design.md`

## Global Constraints

- Window only: nothing in the TUI (owner, 05/12: "nada de chat no tui").
- The pty stays the source of truth: nothing writes to the agent's files.
- A new server method goes in `server.Methods` **and** `proto.KnownMethods` (`TestEveryMethodServedIsKnownToTheClient`).
- Server reads files outside the server lock; lock order server → pane runtime.
- Decoder limits from Orca: 40 patch hunks, 400 lines per hunk.
- Chat sent to the window: at most 150 messages per pane; text of a tool result clipped to 4000 bytes, tool input summary to 400.
- Fetch on pane output no more often than every 300 ms per pane.
- No new dependencies. Comments say why; test names are sentences with a doc comment on what breaks for the user.
- Code, comments, commits in English; replies to the owner in pt-BR.

## Review Focus

1. A conversation of many MB: opening the chat must read only the tail, not the whole file — test with a file larger than the tail window.
2. The conversation changes under the pane (`/clear`, a resumed session, file shorter than the cursor): the chat starts over, not appending garbage — test truncation resets.
3. A half-written last line (Claude mid-append): never decoded, picked up whole next time — test a line without `\n`.
4. A pane whose agent is not Claude, or has no known conversation: `available: false`, the toggle is not offered, no error spam.
5. Text sent from the composer with newlines reaches Claude Code as one message (bracketed paste + Enter) — verified with the real `claude`, not a fixture.

---

### Task 1: The Claude decoder

**Files:**
- Modify: `internal/proto/message.go` (types)
- Create: `internal/transcript/claude.go`, `internal/transcript/claude_test.go`

**Interfaces:**
- Produces:
  - `proto.ChatMessage{ID string; Role string /* user|assistant|reasoning|tool|system */; Time int64 /* unix ms, 0 unknown */; Blocks []ChatBlock}`
  - `proto.ChatBlock{Type string /* text|tool-use|tool-result */; Text string; Tool string; Input string; CallID string; IsError bool; Patch *ChatPatch}` (json tags lower camel, `omitempty`)
  - `proto.ChatPatch{File string; Hunks []ChatHunk}`, `proto.ChatHunk{OldStart, OldLines, NewStart, NewLines int; Lines []string}`
  - `transcript.DecodeClaude(line []byte, fallbackID string) (proto.ChatMessage, bool)`

- [ ] **Step 1: Write the failing tests** — `TestClaudeLinesBecomeChatMessages`: table of real-shaped lines → expected messages:
  - user text string → role `user`, one text block;
  - assistant `[thinking, text, tool_use{id:"t1",name:"Bash",input:{command:"ls"}}]` → role `assistant`, blocks text(thinking), text, tool-use{Tool:"Bash", CallID:"t1", Input:`{"command":"ls"}`};
  - assistant with only a thinking block → role `reasoning`;
  - user `[tool_result{tool_use_id:"t1",content:[{type:text,text:"a"},{type:text,text:"b"}],is_error:true}]` → role `tool`, tool-result Text `"a\nb"`, IsError, CallID `"t1"`;
  - same with `toolUseResult.structuredPatch` (1 hunk) and `toolUseResult.filePath` → Patch on the result;
  - `isMeta: true` user with text only → dropped (false); `isMeta` with a tool_result → kept;
  - user with `interruptedMessageId` → role `system`, text `"Conversation interrupted"`;
  - `type: "summary"`, malformed JSON, empty content → false;
  - no `uuid` → ID is fallbackID; `timestamp` RFC3339 → Time in ms.
  `TestAToolInputIsSummarisedAndResultsClipped`: input over 400 bytes cut with `…`, result over 4000 cut; 41 hunks → 40, 401 lines → 400.
- [ ] **Step 2: Run** `go test ./internal/transcript` — FAIL (package missing).
- [ ] **Step 3: Implement** the types and `DecodeClaude`, following Orca's `decodeClaudeTranscriptLine`/`claudeContentBlocks`; thinking text becomes a text block and an all-thinking assistant message takes role `reasoning`; tool_result content string|array of `{text}`.
- [ ] **Step 4: Run** `go test ./internal/transcript` — PASS.
- [ ] **Step 5: Commit** `feat(transcript): decode Claude Code's conversation lines into chat messages`.

### Task 2: Reading the tail and what was appended

**Files:**
- Create: `internal/transcript/read.go`, `internal/transcript/read_test.go`

**Interfaces:**
- Produces:
  - `transcript.Read(path string, cursor int64, limit int, decode func([]byte, string) (proto.ChatMessage, bool)) (Page, error)`
  - `transcript.Page{Messages []proto.ChatMessage; Cursor int64 /* byte offset after the last whole line */; Reset bool /* cursor was past the end: read from the tail */; More bool /* older messages exist before the first returned */}`

- [ ] **Step 1: Write the failing tests:**
  - `TestTheTailIsReadWithoutTheWholeFile`: file of 5000 lines (> 1 MB), cursor 0, limit 150 → 150 newest messages, More true, Cursor == file size; read reads backwards in 256 KiB chunks until it has `limit` messages.
  - `TestOnlyWholeNewLinesAreRead`: cursor at end, append one full line and half a line → 1 message, Cursor at end of the full line; complete the half line → it comes next.
  - `TestAShorterFileStartsOver`: cursor beyond size → Reset true, tail returned.
  - fallback IDs are `"l<offset>"` of the line's start, stable across reads.
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement** `Read`. Cursor 0 means "the tail"; with a cursor, read forward from it to the last `\n`.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(transcript): read a conversation's tail and what was appended since`.

### Task 3: `pane.transcript` on the server

**Files:**
- Modify: `internal/proto/message.go` (method, params, result, KnownMethods), `internal/server/serve.go` (Methods, dispatch), `internal/server/agents.go` (`PaneTranscript`), `internal/agentsessions/claude.go` (`Path`), `internal/client/client.go`
- Test: `internal/server/transcript_test.go`, `internal/agentsessions/claude_test.go`

**Interfaces:**
- Consumes: `transcript.Read`, `transcript.DecodeClaude`, `Server.AgentSession`, `Server.claude()`.
- Produces:
  - `proto.MethodPaneTranscript = "pane.transcript"`; `proto.PaneTranscriptParams{Pane uint64; Cursor int64; Limit int}`; `proto.PaneTranscript{Agent string; Available bool; Messages []ChatMessage; Cursor int64; Reset bool; More bool}`
  - `(*agentsessions.Claude).Path(id string) (string, error)` (glob `<root>/*/<id>.jsonl`, id checked by `idPattern`)
  - `(*Server).PaneTranscript(p proto.PaneTranscriptParams) (proto.PaneTranscript, error)`; limit defaults to 150, capped at 500
  - `(*client.Client).PaneTranscript(p proto.PaneTranscriptParams) (proto.PaneTranscript, error)`

- [ ] **Step 1: Write the failing tests** — `TestAPanesConversationIsReadAsChat`: real server, pane, `RememberAgentSession(pane, {Agent:"claude", Session:{ID, Path: tmp.jsonl}})`, three lines → 3 messages, Available; append → incremental with Cursor. Pane with no session → Available false, no error. Agent `codex` → Available false. `TestAClaudeConversationIsFoundByID` for `Path`.
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement.** Path: the session's Path when set, else `claude().Path(ID)`. File I/O after `AgentSession` returns (no lock held).
- [ ] **Step 4: Run** `go test ./internal/server ./internal/agentsessions ./internal/proto` — PASS, including `TestEveryMethodServedIsKnownToTheClient`.
- [ ] **Step 5: Commit** `feat(server): pane.transcript reads a pane's agent conversation as chat`.

### Task 4: Chat view in the desktop core

**Files:**
- Create: `desktop/internal/core/chat.go`, `desktop/internal/core/chat_test.go`
- Modify: `desktop/internal/core/state.go` (PaneBox, State), `desktop/internal/core/session.go` (PaneOutput hook, close cleanup), `desktop/cmd/tend-desktop/main.go` (bridge)

**Interfaces:**
- Consumes: `client.PaneTranscript`, `Session.Paste`, `client.SendInput`.
- Produces:
  - `(*Session).SetChat(pane uint64, on bool) error` — on: first fetch (cursor 0); off: forget the messages.
  - `(*Session).ChatSend(pane uint64, text string) error` — `Paste` then `SendInput("\r")`.
  - `(*Session).ChatStop(pane uint64) error` — `SendInput("\x1b")`.
  - `PaneBox.ChatAble bool` (agent is `claude`), `PaneBox.Chat bool`.
  - `State.Chats map[string]json.RawMessage` keyed by pane id as text; each value `{"messages":[…],"more":bool}`, marshalled once per fetch and reused.
  - Bridge: `chat.toggle {pane,on}`, `chat.send {pane,text}`, `chat.stop {pane}`.

- [ ] **Step 1: Write the failing tests** — `TestAPaneShownAsChatHasItsConversation`: real server via `openTest`, remember a Claude session with a temp jsonl on the pane, `SetChat(pane,true)` → `State().Chats` has the messages, `PaneBox.Chat` true; append a line, call `PaneOutput(pane, …)` → after the debounce the new message is there (wait on a condition, never a fixed sleep). `SetChat(false)` → gone. `TestChatSendTypesIntoThePane`: pane running `cat`; `ChatSend("hi")` → pane screen shows `hi`. `TestAChatKeepsTheNewest150`: 200 lines → 150.
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement.** Per chat pane: messages, cursor, a `time.AfterFunc` debounce (300 ms) armed by `PaneOutput` and by agent-state changes; on `Reset` replace instead of append; cap 150; marshal into the cached RawMessage; `stateChanged()`. Fetch outside `s.mu`. A pane closed or gone from the snapshot drops its chat.
- [ ] **Step 4: Run** desktop core tests (env from `docs/DESKTOP.md`) — PASS.
- [ ] **Step 5: Commit** `feat(desktop): a pane can be shown as its agent's chat`.

### Task 5: ChatView.qml and the toggle

**Files:**
- Create: `desktop/cmd/tend-desktop/qml/ChatView.qml`
- Modify: `desktop/cmd/tend-desktop/qml/main.qml` (paneModel roles `chat`, `chatAble`; delegate overlay and pill)

**Interfaces:**
- Consumes: `st.chats["<pane>"]`, bridge calls from Task 4, `DockMarkdown.qml`.

- [ ] **Step 1:** Pill **Chat | Terminal** at the pane's top right when `chatAble`; `ChatView` fills the pane over `Terminal` when `chat` (terminal stays, hidden under it).
- [ ] **Step 2:** `ChatView`: `ListView` (bottom-anchored, follows the end unless scrolled up); user bubble right, assistant markdown (`DockMarkdown`), reasoning dim and folded, tool-use row `Tool · input` folding its result under it (matched by CallID), diff card from `patch` (+/- coloured, monospace), system line centred; card "Claude is waiting for you — Open in terminal" when `pstate` is `blocked`; composer `TextArea` (Enter send, Shift+Enter newline), Stop button while `pstate` is `working`.
- [ ] **Step 3:** Verify with `-shot` under `QT_QPA_PLATFORM=offscreen` and in Xvfb :97 (never the owner's desktop): toggle, scroll, send.
- [ ] **Step 4: Commit** `feat(desktop): the chat view, toggled per pane`.

### Task 6: Real Claude, docs, gates

- [ ] **Step 1:** In a throwaway session in Xvfb, run the real `claude` in a pane, open the chat, send a two-line message from the composer; confirm Claude receives it as one message and the reply, a tool call and an Edit diff appear. Note exactly what was and was not verified.
- [ ] **Step 2:** `docs/DESKTOP.md` (chat view), `docs/PORTING.md` "Different from herdr on purpose" (herdr has no chat view; Orca's native chat, phase 1 Claude only), `CHANGELOG.md`.
- [ ] **Step 3:** `make check` and `make desktop-check`; read results before committing.
- [ ] **Step 4:** Commit docs, `make install` + `make desktop-install`, tell the owner: `tend handoff`, then reopen the window.
