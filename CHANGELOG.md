# Changelog

What changed in each release of tend, newest first. The same text is each
release's notes on GitHub and what "what's new" shows inside tend.

## Unreleased

## v0.23.0 — 2026-12-06

#### New
- **One install.** tend-desktop's .deb carries tend, so one file and one `apt install` cover the window and the terminal; there is no separate tend or tend-whatsapp package to fetch. For any Linux there is an AppImage, which carries Qt, the browser and tend. (Built by CI; the first release to carry it is the one that lists it.)
- **The window updates itself.** At start and every 6 hours it checks for a new version (the palette's "Check for updates" asks at once), and "Update" downloads it, brings tend and the installed plugins to the release's, hands the server over so the programs in the panes keep running, and restarts the window. A .deb asks for the password once.
- **A plugin store.** The window's Plugins screen and `tend plugin store [install|remove <id>]` install tend's plugins from the release's catalog, with no password, and wire them to every agent. WhatsApp is installed from there; its .deb is gone.
- **Ctrl+click a link or a file in the window.** In a tend-desktop pane, ctrl+click on a web link offers tend's browser, the system browser or copying it; on a file an agent mentioned (`src/main.go:12`, a full path), opening it in the editor at that line, showing it in its folder in the file manager, or copying its path. Holding ctrl underlines what the click would act on. It works in agents' panes, which keep the plain click.
- **Chat or terminal.** In tend-desktop, a pane running Claude Code has a Chat | Terminal switch: as chat, its conversation reads as messages — answers, tool calls that open, edits as diffs, a card when it waits for you — and you write to it from a box at the bottom. The agent still runs in the terminal underneath; switch back any time.
- **Ask another agent, from anywhere: F2.** In tend-desktop, F2 opens a box; type `@` to pick an agent of any space, write what you need, and Enter sends it — that agent gets it, headed by where it came from, and you carry on here. Ctrl+Enter also brings its answer back to the agent you are in, once it has worked and stopped. A busy agent gets the request when it stops, never in the middle of a question; requests waiting survive `tend handoff`. The palette ("Send to agent…") and an agent's menu ("send message…") open the same box.
- **Chat with an agent, streamed.** In tend-desktop, the new-tab menu's CHAT section opens a chat with Claude or Codex: the answer appears as it is written, tool calls show whether they are running, done or failed, the agent's plan is a checklist, a permission request is a card with buttons, and Stop stops the turn. It speaks the Agent Client Protocol through the agent's adapter (`npm install -g @agentclientprotocol/claude-agent-acp`, or `codex-acp`); the chat says so if it is missing. The chat survives `tend handoff`, mid-answer included; Chat | Log shows the plain log the terminal keeps.
- **Add a project from the sidebar.** In tend-desktop, the + beside "Spaces" opens a folder, clones a repository from a URL, or makes a new one, as a space with a terminal in it — into a group you choose or name right there, in the folder you choose. "new group…" makes an empty group to put spaces in afterwards, and a group's menu has "add project here…" too.
- **A welcome screen.** A window with nothing open shows where to start — open a folder, clone, a new project, a new space — and the keys for it, instead of opening a shell on its own. Ctrl+Shift+N opens a new space.
- **Put tabs side by side.** In tend-desktop, drag a tab — a terminal, the browser or a file — onto an edge of the content (left, right, top or bottom) and it is shown there, beside what was showing: two agents' terminals side by side, or the browser next to one. Drag the divider to resize; the × on its header, or dragging the tab back to the tab bar, puts it back. Each space keeps its own.
- **The browser's sandbox on Ubuntu 24.04 and newer.** There, a browser tab offers "Allow the browser": one password copies the AppImage to `/opt/tend-desktop` (about 470 MB) under an AppArmor profile that grants only user namespaces to it. The sandbox stays on. After an AppImage update the tab offers to update the copy, with the password again.

#### Changed
- **The window reconnects after losing its server** as the terminal does, and starts one if none answers, so `tend kill -server` with a window open brings the session back.
- **`tend update`, on a tend the window's .deb installed,** names the window's Update as the way.
- A tab's window keeps running the old binary after an update until it is closed and opened again.

#### Upgrading from v0.22.0
- **WhatsApp is removed with the old package, and comes back from the store.** Installing this version's tend-desktop .deb removes the tend-whatsapp package, which it replaces. Install WhatsApp again from the window's Plugins screen, or with `tend plugin store install whatsapp -yes`. Its link and its chats are kept: they are in your state directory (`~/.local/state/tend/whatsapp`), which no package touches, so nothing needs linking again. Until then `tend whatsapp` and the agents' WhatsApp server say how to install it, and the window says once that WhatsApp is set up but not installed.

## v0.22.0 — 2026-12-03

#### Changed
- **A picked element is stacked or sent at once.** The note that opens on an element picked in the browser has Stack (Enter), which keeps it with the others and picks on, and Send to tend (Ctrl+Enter), which sends that one now — without opening the panel.
- **The picker's panel closes.** It has a × and closes with Esc or a click anywhere outside it, instead of staying over the page; the floating button opens it again with all it held.

#### Fixed
- **"Copy all" in the window's browser copies.** The picker's "Copy all" did nothing in tend-desktop's tabs: the page was not let write to the clipboard. It may now, as a page may in a browser when clicked; reading the clipboard stays off.
- **What the window's browser sends to tend is shown.** "Send to tend" and "Send all to tend" open the window's context screen on what arrived, where it is looked over and sent to an agent, as the terminal's panel opens when the extension sends. It went, and only a line in the status bar said so.

## v0.21.0 — 2026-12-02

#### New
- **Companies in the window.** The companies the terminal has (prefix O) are in the window too: the chip beside the sidebar's "Spaces" heading — ◆ and the company shown, or ◇ all — or "Companies" in the palette opens them. Make one, rename it, tick the spaces it holds, show it, delete it (asked first; its spaces stay). With one shown, the sidebar lists its spaces and their agents only, a new space goes into it, and a ! on the chip says an agent waits in a space it hides. The company shown is the terminal's too: both open on the one either left.
- **The window does what the terminal's prefix keys do.** Ctrl+Shift+arrows focus the pane on that side and Ctrl+Shift+Alt+arrows grow it; Ctrl+Shift+L goes back to the pane before; Ctrl+Shift+J goes to the agent that has waited for you longest, Ctrl+Shift+PgDown/PgUp to the next or previous agent; Ctrl+Shift+Y types into every pane of the tab (said in the status line while it lasts); Ctrl+Shift+F finds text in a pane's history — Enter goes further up, Shift+Enter back down, and the pane scrolls to the match and marks it; Ctrl+Shift+H opens the history in your editor. Swapping panes is in the palette. The keys screen lists them all.
- **Images in the window.** What a program draws with the kitty graphics protocol — chafa, timg, `kitten icat`, an agent's chart — is drawn in the window's pane, where the terminal tend passes it to a terminal that can draw it.
- **The window wears `dim_unfocused` and `sidebar_side = "right"`,** as the terminal does.
- **Agents arrange the session.** tend's MCP server makes, names, groups and closes spaces, opens tabs in them, and makes companies and files spaces in them: "make a space for Acme in the Clients group" is now something an agent can do. Spaces and companies are named as you call them; over the socket, the groups and companies are `workspace.group`, `group.*` and `company.*`.
- **An agent finds a WhatsApp chat or group by the name it was given.** `list_chats` searches every chat kept by its words — accents, case, punctuation and order aside, a typo tolerated — and every group you are in is listed when tend connects, so a group whose messages never came in the history is found too.
- **Agents drive the window's browser.** Through tend's MCP server an agent lists and opens the window's browser tabs and works them as a person would — a snapshot of the page's buttons and fields, click, type, choose, press, scroll, wait, read, a screenshot it sees, and JavaScript. The tabs are signed in as you and agents act without asking: while one does, the page says so, and 🤖 on the tab's toolbar stops them. ◎ picks elements into the context buffer, as tend's browser extension does. From a shell: `tend browser do snapshot`.
- **Names hidden for a recording.** prefix+V in the terminal, Ctrl+Shift+X (or the eye atop the sidebar) in the window: spaces, agents, tabs, groups and companies are shown as "space 2", "agent 3"…, program titles go too, and WhatsApp's contacts are blurred.
- **Companies are searched and chosen from the keyboard.** The companies screen opens with a search over it, blind to case and accents; ↓ ↑ (or Tab) move through what it finds and Enter shows that company. While a company's spaces are ticked, the same search and keys tick a space.
- **WhatsApp shows the chats' profile pictures**, where it had initials, and **reimports a chat**: `tend whatsapp reimport <chat>`, or "⇣ reimport" on the chat's header in the window, asks the phone for the chat again, so the photos of a chat kept before tend kept them can be downloaded; `tend whatsapp download <chat> -to <folder>` copies them out by date. A media WhatsApp's servers no longer keep is asked of the phone again.
- **Plugins built outside this repository.** `sdk/` is a public surface for them — the session's socket, an API client, an MCP server for a plugin's tools, the plugin's environment — and the WhatsApp plugin is built on it alone.
- **The issues tab reads at a glance.** Issues or pull requests, and which of them (open, assigned, by me, closed), are two switches in words across the tab, where they were two rows of look-alike icons; reading again and filing a new one are beside the title.

#### Fixed
- **Agents installed through a version manager are found by a server the window started.** A server started by the desktop window, opened from the desktop's menu, had the desktop's PATH, without the folders your shell adds — asdf's shims, ~/.opencode/bin — and every server after it through a handoff kept that: DeepSeek Harness, Codex, Gemini, OpenCode, Copilot and Kimi were missing from the new agent menu. The server now adds your login shell's PATH to its own. Needs the server replaced (`tend handoff`).
- **The new agent menu marks every agent.** An agent with no mark of its own (Antigravity, Grok, Aider…) shows its initial in its colour, as its tab does, where all of them shared one ✦.
- **The sidebar's header no longer draws its buttons over each other.** With the window's buttons on the left, the sidebar is as wide as its header needs, whatever width it was dragged to.
- **A company with no spaces stays chosen in the window.** Choosing one went straight back to every space, as if the choice had not been made; it now stays, as in the terminal, until you go to a space it does not hold.
- **Text after an image is no longer written over it.** After an image placed over cells, the cursor goes to its last row past its last column, as kitty and Ghostty leave it; it stayed where the image began, and chafa's next line and the shell's prompt were hidden under the picture — in the window and in a terminal that draws images. Needs the server replaced (`tend update -handoff`, or `tend handoff`).

## v0.20.0 — 2026-11-30

#### New
- **Servers in the window.** The machines tend works on, in a screen of their own (Ctrl+Shift+M, or the button atop the sidebar): add one by its ssh target, rename it, turn it off, forget it — the same list as `tend machine`. Each is checked as the screen opens, with what is running there (spaces, agents working, agents waiting for you) or why it cannot be reached. Choosing one opens it in a window of its own, named after it. With servers saved, the window asks where to work as it opens; "open this computer next time without asking" (or `[desktop] servers_at_start = "here"`) stops it asking. A window on another machine logs in with an ssh key; the files, issues, errors and tickets of its dock are not there yet.
- **A file editor in the window.** A file opened from the files tab is edited in its tab — Qt's own text editing, coloured as you type with the same highlighter as before — instead of opening an editor in a terminal. Ctrl+S saves, Ctrl+F finds, Ctrl+H replaces; several files open at once, each tab with a dot while it has changes not saved, and closing one (or the window) asks first. A file an agent changes while it is open is taken in at once when you have nothing unsaved, and asked about when you do; a save never overwrites it without asking. Line ends (\r\n), links and the file's mode are kept. Files over 2 MB or not in UTF-8 are still shown read-only.
- **Icons where you look.** Each terminal tab shows the mark of the agent it runs (the one that needs you, when several do) or a prompt for a shell, each browser tab the site's icon (a globe until it loads), each space's card an icon for each of its terminals — the agent's mark, or a prompt for a shell, agents first — up to three and then how many more (+2), and each tab of an open file its kind's icon — the same as in the files tree.
- **The dock opens as you left it.** The tab open on the right (files, tasks, issues…) and the width you dragged it to are there when the window opens again on the session.
- **Folded groups stay folded.** A group folded shut in the sidebar is shut the next time tend or the window opens on that session, as herdr keeps it: in a file of the client's (`client-shell/` in the state directory), shared by the terminal and the window — a fold is what you are looking at, never sent to the server.
- **Choose a group's folder.** "set folder" on a group, and the files tab's "change folder", have a **Choose…** button beside the line: the desktop's own folder chooser, opening in the folder already set. The .deb now depends on `qml6-module-qtquick-dialogs`.
- **WhatsApp says when a group would refuse.** A reply an agent proposes to a group where only the admins send (and your number is not one), or to a group that is gone or you left, is refused as it is proposed, saying why — rather than approved and then refused by WhatsApp with "error 420". Agents can ask about a group (`groups.info`: who may send, how many members). A send WhatsApp still refuses with 420 says what it most often means.

## v0.19.0 — 2026-11-28

#### New
- **tend-desktop: tend in a window.** A Qt Quick window on the same session the terminal tend attaches to — both can be open at once, and closing the window leaves everything running. Native throughout, no browser engine in it and one process (about 60 MB with ten panes): the sidebar of spaces and agents, tabs, splits you drag, the mouse in every pane, selection, menus on a right click, notifications from your desktop (a click goes to the agent), the settings, your theme. On the right, a dock: files (tree, search, changes, diff side by side with review comments to the agent, history, branches), tasks, issues and pull requests, errors, tickets, WhatsApp. Ctrl+Shift+P opens a palette of everything; + opens a terminal, an agent or a web page; a tab dragged out of the window gets one of its own; files dropped on an agent are given to it; Shift+Enter is a new line in Claude Code. `make desktop` builds it, `make deb` packages it; see docs/DESKTOP.md.
- **Tasks: the plan of the work.** `tend task add` (and the window's tasks tab, and an MCP tool for agents) keeps tasks with a due time and, if you like, an agent to start at a time with its first message — the server starts it, with no window open. A task with a time and no agent reminds you at that time.
- **An agenda.** Tasks have a duration, a priority, a project or customer, labels, steps (a task under another) and a repeat rule — `daily`, `weekdays`, `weekly:mon,thu`, `monthly:5`, `every:3d` — and doing a repeating one plans the next. `tend task add -dur 1h -prio high -project Acme -tag infra -repeat weekly:mon …`, `tend task edit <id>` changes only what you name, and `tend task list -project … -tag …` filters; agents get the same fields and an `update_task` tool. In the window, **the agenda** (Ctrl+Shift+A, or the calendar button atop the sidebar) shows them by day, week or month: drag a task to another day and hour, drag its bottom edge to change how long it takes, double-click an empty hour to make one; overdue and undated tasks wait on the left, filters by project, label and priority on top.
- **WhatsApp for the agents.** `tend whatsapp` links your number as a linked device (as WhatsApp Web does — against WhatsApp's terms, which tend says before linking), and gives agents tools to read and search your conversations and to propose replies, which are sent only when you approve them. Its own binary, `tend-whatsapp` (`make whatsapp-install`).
- **WhatsApp in the window.** Link your number with a QR code drawn in the window, read and write to your chats — what you write goes only once you confirm the exact text — name a customer your phone has no contact for, and disconnect, which erases everything kept. The ✆ on the right opens **a screen of its own**, laid out as a messenger: chats with their avatars, last message and when; the search box finds a contact by name or number as you type (Enter searches the messages' words); All · People · Groups · No name filter the list. Hover a message and **+ task** plans work from it; the task opens the chat at that message.
- **Agents see and hear what customers send.** `download_media` downloads a message's photo, PDF, audio or video — a photo is handed to the agent to see — and `transcribe_audio` turns a voice message into words **on your machine** (whisper.cpp's base model, at the lowest priority, one at a time, only when asked: `tend whatsapp transcribe-setup` downloads the model once). `name_chat` names a chat that is only a number, from what the chat says; a name your phone or you gave is never changed.
- **The window is a browser agents drive.** Pages an agent opens through tend open as browser tabs of the window, and an element picked on one goes to the context buffer, as with tend's browser extension.
- `tend shortcut -desktop` puts the window in your application launcher.
- **The window looks like a window.** Its own theme by default — neutral greys and one blue, light or dark as your desktop is — whatever the terminal's is (`[desktop] theme`, or "window theme" in its settings; "as the TUI" brings the terminal's back). The sidebar is cards in two lists that scroll apart, with a divider you drag. The files tab's tree has drawn icons, the tree's right-click menu (new, rename, delete, copy path, history, add to context…) and a tooltip; a folder of many repositories folds them into one line, each branch on its folder. The TUI's files panel is left out of the window, which has its own.
- **The window draws its own title bar**, tabs on it as a browser's, its buttons on the side your desktop puts them (GNOME's button layout, followed as it changes), moved and resized through the desktop so snapping still works. `[desktop] title_bar = "system"` gives the desktop's own back.
- **Agents by their marks, the busy ones first.** Claude Code, Codex, Gemini, Copilot, Cursor, OpenCode, Qwen, DeepSeek and Kimi are drawn by their marks in the agents' list and the + menu. The list's **Active** order puts the agents that need you, then those that finished unseen, then those working, above the idle.
- **Keys of the window's own**: Ctrl+Shift+T a new tab, Ctrl+Shift+W closes the pane, Ctrl+PgDown/PgUp next and previous tab, Ctrl+Shift+E/O split, Ctrl+Shift+B the files tab. The menu's "keybinds" lists them, and "phone view..." turns the phone view on and off from the window.

#### Fixed
- **A pane whose program ends closes, as in herdr,** and its space with it when it was the last; tend used to leave it there, dead, until closed by hand.
- **Ubuntu's Chromium (a snap) is not chosen for tend's browser:** its confinement keeps the extension from reaching tend. With only it, tend says why.
- **A phone view turned off is not started again** by a server starting at the same moment.
- `tend activity` records an agent that exits as exited, now that its pane closes with it.
- **An agent started on an issue, an error or a ticket is gone to.** The screen sometimes stayed on the space's first tab instead of the agent's.
- A server stopping while a connection arrives no longer races its own shutdown.
- The window's right-click menu on a pane stays where it opened instead of following the pointer.

## v0.18.0 — 2026-11-24

#### New
- **See what each agent is spending.** Beside a Claude Code or Codex agent's name, the sidebar says how full its context is — `claude · ctx 42%`, yellow from 80% and red from 95% — the same number the agent's own `/context` or `/status` shows, and you are told when it passes 80% and 95%, or when a Codex agent nears or hits its usage limit (with when it resets). The phone page shows it too, with the tokens, the estimated cost and the limit; in the sidebar those are the `spent`, `cost` and `limit` tokens of `[ui.sidebar.agents]`.
- **An agent stopped by its limit can carry on by itself.** When a Codex agent hits its usage limit, right-click it and choose **continue when the limit resets**: at the reset you are told, and it is told to carry on. (Claude Code already does this on its own.)
- **What agents cost per company, today or this week.** `tend activity -by company -since today` (or `-since week`, from Monday) totals the runs of each company.
- **Review an agent's work where you read it.** In the files panel's changes view, open a diff and press `r`: what you type goes to the agent working in that tab, about that file and line ("Review of src/a.go around line 12: name it after what it returns"), and it gets to work on it. When it is done, in the agent's worktree, `M M` merges its branch into your main checkout's branch — refused if either side has uncommitted work, and a conflict is undone, nothing changed — and `R R` pushes the branch and opens a pull request with `gh`.
- **Your phone is told with the page closed.** With `[web] https = true`, the phone page can send notifications: tap the bell, and the phone buzzes when an agent becomes blocked — with what it asks — or finishes while nobody was looking, and a tap opens that agent. HTTPS is either a certificate of your own or one tend signs with an authority of its own, limited to private networks, which `tend web` tells you how to install on the phone once. The page also installs as an app from the browser's menu.
- **What waits for you, in order.** `ctrl+b u` goes to the next agent waiting for you — a blocked one first, then those that finished while you looked elsewhere, the one waiting longest first — and pressing it again goes to the next. Right-click an agent and **mark unread** to come back to it later: the mark stays while you look around, even on the agent on screen, and goes when you come to its tab. And when an agent stops to ask you something, its notification now says what it asks ("Bash command: npm test — Do you want to proceed?") and where, not only that it needs attention.
- **A company remembers where you were in it.** Going back to a company used to put you on its first space every time. Now it takes you to the space you were last in there — also after tend is closed and opened again. A space since closed, or taken out of the company, is not gone back to.

- **Small things herdr's users asked for most.** What you select also goes to Linux's primary selection, for a middle click to paste. Tabs can show their number (`[ui] tab_numbers`) and, when the sidebar is hidden, their agent's state (◐ × ✓). Right-click an agent and **mute notifications** to keep a busy worker quiet. Clicking a desktop notification takes you to its agent (where notify-send is installed), and desktop notifications now work on a desktop without notify-send at all. Copy mode's keys can be your own (`[keys.copy_mode]`, listed by `tend keys`).

- **Nothing collected, and now written down.** [docs/PRIVACY.md](docs/PRIVACY.md) lists every connection tend makes and when: on its own, only the release check (`[update] version_check = false` turns it off — measured: with it off, a whole session opens no network connection); everything else when you ask. A test fails if a new one appears.

- **tend installed by Homebrew, mise or Nix is updated by them.** `tend update` says which command to run instead of replacing a file the package manager owns, "update ready" says that command, and the preview channel is refused there. Releases now come with a Homebrew formula and a Nix expression for their own binaries (`make packages`).

- **Claude Code's agent teams as tend panes.** `tend claude-teams` starts Claude Code with its agent teams on, and each teammate it starts opens as a tend pane beside it — named, its state shown, closed when the team is done. Only that Claude Code is shown a `tmux` (tend's own); your other panes, and a real tmux, are left alone.
- **Agents that start agents.** `claude mcp add tend -- tend mcp serve` gives an agent tools to list the session's agents, start one in a tab of its own space with a first task, message one and wait for its answer, read its screen and show it to you. Your policies and companies still hold. The automation socket gains `agent.focus`, `pane.scroll` and `pane.current`.
- **Layouts from a file, and typing into every pane.** `tend layout open work` builds a whole setup from `layouts/work.toml` beside your settings — spaces, tabs, splits with their sizes, and what each pane runs (a command typed into its shell, or an agent). `ctrl+b y` types into every pane of the tab at once, with SYNC on the status bar, until pressed again.
- **The sidebar on the right, and faint panes you are not using.** `[ui] sidebar_side = "right"`, and `[ui] dim_unfocused = true`.
- **The guard.** Agents run without asking sometimes delete what they should not. With `[policy] guard = "ask"` (or `"deny"`) and `tend guard install`, a shell command that would destroy work — `rm -rf` outside the project, a force push, `git reset --hard`, `DROP DATABASE`, a Docker volume, a disk — is put to you first, or refused with the reason, and listed in `tend activity -violations`. `guard_deny` and `guard_allow` take your own patterns; `tend guard check '<command>'` says what it would do. Off unless you turn it on; Claude Code only, for now.
- **Jujutsu repositories.** In a jj repository the files panel's changes, diffs, commits and sync go through jj, and a new worktree is a jj workspace.
- **Shift+Enter is a new line in Claude Code inside tend** — in kitty, Ghostty and WezTerm, as outside tend. tend answers a program's question about the kitty keyboard protocol and gives the terminal the focused pane's choice. (In a terminal without it, a new line is still ctrl+J.)
- **An agent run in a container is recognised.** `docker exec -it box claude`, `docker run … codex`, `docker compose exec`, podman and `kubectl exec … -- claude` show their agent, its state and its notices.
- **Your agents' settings files keep their comments, order and layout.** Installing a hook, switching an MCP server or changing a permission now changes only what it has to: Claude Code's `settings.json` takes a hook as a few added lines, and comes back byte for byte when it is taken out.

- **Claude Code and Codex say their own state.** tend now speaks the Program Status Protocol (OSC 7501): Claude Code and Codex tell it when it is working, waiting for you — and for what ("approve Bash: npm test") — or done, and tend believes that over what the screen seems to say.

#### Fixed
- **A long line copies as one line.** A command that ran past the pane's edge was copied broken where the pane ended — both one the terminal wrapped and one an agent wrapped itself (Claude Code's "● cd … && git" and "  push …"). Pasted into a shell it was two commands.
- **Layouts saved with `tend layout save` came back in their shape.** A pane beside two stacked ones was rebuilt as three side by side, and a pane with no command opened wherever the server was.
- **A pane asked to open in a folder that is gone says so,** instead of "fork/exec /bin/bash: no such file or directory".
- **Codex's hook needs your trust once.** Codex 0.167 and later run a new hook only after you trust it ("Hooks need review" at its start, or `/hooks`); `tend integration install codex` now says so.
- **Programs in a pane get answers to what they ask their terminal.** The cursor position, device attributes, and the like were answered by tend's terminal and never delivered, so a program that asked waited out a timeout — and Claude Code, whose question went unanswered, never said its state.
- **Codex 0.167 and later in tend.** Newer Codex runs its sessions in a background server it shares, and its hooks ran there as whichever pane started it first — so a Codex agent's conversation, state and usage went to another pane, or nowhere. tend now starts Codex on its own (`--no-daemon`) wherever tend starts it: `tend new -- codex`, `tend agent start`, a resumed or woken agent, and the issues and errors panels. A `codex` you type yourself in a shell still uses the shared server; start it as `codex --no-daemon` there.

## v0.17.0 — 2026-10-20

#### New
- **Turn the phone view on from the menu.** **menu → phone view...** starts `tend web` for you and shows the addresses to open on your phone (a click copies one); press it again to turn it off. No terminal kept open, no PM2: tend's server keeps it, and once on it comes back by itself when the server restarts — after a reboot or an update — until you turn it off.

#### Fixed
- **Agents on macOS.** On a Mac every pane looked like its shell: an agent typed at a prompt never reached the sidebar, the files panel did not follow the pane beside it, and a restored pane started where it was first opened. tend now reads the program in each pane and its folder the way macOS allows, and sleeping agents work there too. Contributed by @CosmoBonf.

#### Removed
- **`tend gui-bridge` and the desktop app experiment.** The Neutralino window on a session was a proof of concept that is not being taken further; the command that served it is gone with it. Nothing else used it.

## v0.16.0 — 2026-10-12

#### New
- **tend in your application launcher.** `tend shortcut` puts tend among your desktop's applications, with its icon: click it and a terminal opens with your session, as any other program opens. `tend shortcut -s work` makes the shortcut open that session, and `tend shortcut -remove` takes it out. Linux desktops (GNOME, KDE, COSMIC, Xfce and the rest).
- **An icon for tend.** Three panes, each with its state, and the lines between them drawing a T. It is the icon of the launcher shortcut and of the phone page (`tend web`), on the tab and on the home screen.
- **A shorter README.** The keys and the tools are tables now, one line each, and the detail of every tool has its own page, `docs/TOOLS.md`.

## v0.15.0 — 2026-10-11

#### New
- **Agents sleep until you go to them.** After a restart every agent used to start again at once, and with many of them that ran a machine out of memory. Now each comes back **asleep**: its pane is there, with its name and `z` beside it, and the agent starts — in the conversation it was in — the moment you go to the pane. An agent idle with nobody looking at it goes to sleep by itself after 30 minutes. To put one to sleep yourself: right-click its pane or its line in the agents list and choose **sleep (free its memory)**, or **menu → sleep an agent...** to pick one, or every idle one at once; tend says how much memory came back. `[agents] sleep_after` sets the time (`"0"` for never) and `sleep_restored = false` starts them all, as before.
- **What each agent may do without asking, in one place.** `ctrl+b P` — or **menu → agent permissions** — shows the permission rules of Claude Code, Codex, Cursor, Gemini CLI, OpenCode and the DeepSeek Harness, a tab an agent, for your whole machine and for the project of the pane you are in. Change a rule between allow, ask and deny, move it between files, add one, remove one, and set the agent's modes. **Open any of the files in an editor**, chosen as you open it: nano, vim and the like open beside your pane and the panel comes back when you close them; gedit, VS Code and the like open in a window. Files are edited safely (the agent's own lock, a backup a day). `[[permissions.files]]` lists the file of an agent tend does not know, and `tend perm list` prints it all.
- **Your agents on your phone.** `tend web` serves a page for a phone on your home network or your VPN: the agents of every company with what each is doing, one agent's screen live, a box to send it a message, the keys an agent asks for (Enter, Esc, 1–9, arrows, Tab), and wake and sleep. It buzzes when an agent needs you or finishes. Pair the phone by opening the address `tend web` prints, or set a login and password with `tend web -set-password`. It reaches agents only, with a fixed list of actions — never a shell. It is plain HTTP: use it on a network you trust, or through a VPN.
- **The DeepSeek Harness** (`dsh`) is an agent tend knows: in the agent manager and in **new agent here...**, with its state read from its screen, and its MCP servers in the MCP manager beside the others'.
- **Copy and paste on the pane's menu.** Right-click a pane: **copy** when text is selected in it, and **paste**, which takes what is on your system's clipboard.
- **Move a group to another company.** A group's menu moves it, with its spaces, to the company you choose.

#### Fixed
- **The wheel scrolls programs that redraw the whole screen.** A program on the alternate screen that does not ask for the mouse — the DeepSeek Harness, `less`, `man` — could not be scrolled with the wheel at all. The wheel now reaches it as the arrow keys, as terminals do.
- **An agent started through node, bun, python or a shell is recognised** by its script: `node …/bin/dsh` is dsh.
- **Aider starts from "new agent here...".** An agent tend has no screen rules for was refused; it now starts, without a state.
- **Icons in the files panel on a remote session.** The panel runs on the remote machine and read its icon setting from there — usually no settings at all, so no icons. It now uses the icons you chose on your own machine when the remote one sets none. Your remote machine needs this version of tend: the next `tend --remote` offers to copy it there.

## v0.14.0 — 2026-10-01

#### New
- **MCP servers, for every agent, in one place.** `ctrl+b M` — or **menu → MCP servers** under the spaces list — shows the MCP servers of Claude Code, Codex, Gemini CLI, Cursor and OpenCode as one grid: a row per server, a column per agent, ✓ on, ○ off, · not set up. Switch a server on or off in any agent, copy it to another agent, **test it** (tend talks to it and says whether it answers, how fast, and how many tools it has — or why not), add one from a single line, and remove one. Right-click a server for every action in words; `?` explains it all. Each agent's file is edited safely (its own lock, a backup a day) and secrets never leave the machine the agents run on. `tend mcp list` and `tend mcp test` do the same from the command line.
- **All tools from the menu.** **menu → all tools...** lists everything tend has — agents, MCP servers, sessions, issues, errors, tickets and more — each with what it is for and its key.

## v0.13.0 — 2026-10-01

#### New
- **Start an agent from a group.** Right-click a group and choose **new agent here...**: tend lists the agents installed on your machine (Claude Code, Codex, Gemini, Antigravity, Cursor, …), and the one you pick starts in a new space of the group, **in the group's folder**. When the agent exits, the terminal stays as a shell in that folder.

#### Fixed
- **Qoder opened the editor instead of the CLI.** tend looked for the Qoder CLI under `qoder` too, which on Linux is the Qoder editor. It now looks only for `qodercli`.

## v0.12.0 — 2026-09-29

#### New
- **Groups stay until you delete them.** Closing or moving out the last space of a group no longer makes it disappear: an empty group stays in the sidebar and in "move to group...", and goes only with **delete group** on its menu (its spaces stay, out of any group). With a company chosen, an empty group is listed in the companies it has had spaces of.
- **A folder for each group.** Right-click a group and choose **set folder...**: a folder picker opens — click a folder to go in, `..` to go up, **use this folder** to take it; typing filters, and a path typed after `/` or `~` goes straight there. **new space here** then starts the space, and its terminal, in that folder. The menu shows the folder, and **clear folder** removes it.
- **Antigravity CLI** (`agy`) in the agent manager, with Google's installer, and among the agents work can be handed to ("continue in...", and `w`/`f` in the issues, errors and tickets panels).

#### Fixed
- **A refused request no longer closes tend.** Something the server refuses — a folder that does not exist, say — is shown on the status line, and tend carries on. It used to exit.

## v0.11.1 — 2026-09-28

#### New
- **A Matrix theme.** Green on black, as in the film: choose `matrix` on the settings screen, or `name = "matrix"` under `[ui.theme]`. The agents' states keep their own colours, so the one waiting for you still stands out.

#### Fixed
- **Mark done works with the mouse.** In the tickets panel, Mark done asks before it closes a ticket, and only `enter` answered: clicking the button again asked again. A second click now confirms it, and clicking anything else takes the question back.

## v0.11.0 — 2026-09-28

#### New
- **Scrollbars on the sidebar.** When the spaces or the agents don't fit, each list has a scrollbar down its right edge, the thumb showing how much is in view. Click the bar to jump there, or drag the thumb.

#### Fixed
- **A worktree stays in its company.** With a company chosen, opening a worktree — from the space menu, or `w` on an issue, error or ticket — made its space outside every company, and it showed only under "all spaces". It now goes into the companies of the space it was opened from, for every client and for scripts on the socket.
- **`make install` says when it is not what runs.** With a Go version manager that sets `GOBIN` (asdf does), the new build went there while an older `tend` earlier on `PATH` kept running. It now names both.

## v0.10.0 — 2026-09-27

#### New
- **What agents did, and what it cost.** tend keeps a record of every agent: when it started and stopped, the project and branch, what it was working on (an issue, an error, a ticket), the files that changed while it ran, and the tokens its conversation spent with an estimate of their cost (Claude Code and Codex). `tend activity` shows it as a table, CSV or JSON — per run, or totalled per project or per agent — and `-prs` adds the pull request each branch became.
- **Policies for agents.** `[policy]` in the settings: branches agents stay off (`protected_branches`), agents only in a worktree (`require_worktree`), and how many may run at once (`max_agents`). tend refuses to start an agent against them and says why; one started by hand is reported, not stopped.

## v0.9.0 — 2026-09-27

#### New
- **Tickets: Linear, Jira and ClickUp** (`ctrl+b T`, or 🎫 on the toolbar). Connect an account with a token from it — tested before it is kept, in your system keyring when there is one — and see the open tickets, yours and the done, with a search. Open one to read it with its comments; `c` comments, `x` marks it done in the tracker (Jira through its workflow, Linear to the team's completed state, ClickUp to the list's closed status), `f` hands it to your agent, `w` starts your agent on it in a worktree. Keep several accounts, and `ctrl+l` makes the project you are in open on its own.
- **Sponsor tend.** A way to support the project, in the README and in "about tend".

#### Fixed
- **tend's browser in Chromium and Edge** loaded its extension twice, and a page sent to it right away could be lost. It loads once now.

## v0.8.0 — 2026-09-26

#### New
- **Hand a task to another agent.** Right-click an agent's pane (or its row in the sidebar) and choose **continue in…**, or press `ctrl+g` on a conversation in Sessions: tend starts Codex, Claude, Cursor or Gemini where the work was, and puts a note of the task in the context — what was asked, the files changed, where it stopped, the uncommitted work — for you to look over and send. No model writes the note; it is read from the conversation.
- **GitLab.** The issues panel works for projects on gitlab.com or your company's GitLab: issues and merge requests, comments, closing, labels, assignees, merging, and starting work in a worktree. Public projects are read without signing in; `tend gitlab login` keeps a token for the rest.
- **Sentry.** The errors panel connects to Sentry (`https://sentry.io`) as it does to GlitchTip.
- **Memory tools.** The agent manager (`ctrl+b A`) offers ai-memory and Graphify under MEMORY, each with its documented install, and says when ai-memory is running.
- **Your agents' instructions.** The files panel's menu opens the global, project and folder instructions, and "Share instructions with every agent" makes `CLAUDE.md` read `AGENTS.md`, so one file serves them all.
- **Tokens in the system keyring.** A GlitchTip or GitLab token goes to GNOME Keyring or KWallet (through `secret-tool`) or the macOS Keychain when there is one, and the settings file only names it.

#### Also
- `make stats` shows how tend is taken up, from what GitHub shows publicly.
- Windows: a guide to running tend in WSL (docs/WINDOWS.md).

## v0.7.2 — 2026-09-26

#### New
- **Several GlitchTip servers.** The errors panel keeps as many servers as you report to. The gear (or `ctrl+k`) opens the servers box: add one, show one, or remove one — its token goes with it. With more than one, a line of server chips and `ctrl+g` move between them, and the last one shown is remembered.
- **Each project opens on its own errors.** In the errors panel, `ctrl+l` (or "link … here" on the title) ties the project you are in to the server and project shown. From then on, the panel opened anywhere in that project — a worktree of it too — shows those errors first, whatever you looked at last. `ctrl+l` again unties it.

#### Fixed
- **The installer checks what it downloads.** `curl … | sh` now compares the binary with the release's `SHA256SUMS`, as `tend update` always has, and installs nothing when they differ.

## v0.7.1 — 2026-09-25

#### tend has a new home
tend is now made by **Auth Tecnologia Ltda** (Belo Horizonte, Brazil) and lives at **[github.com/auth-com-br/tend](https://github.com/auth-com-br/tend)**, with its site at **tend.auth.com.br**. Nothing changes in how it works, and nothing needs doing: old links and clones are redirected, and this release is found by the tend you already have. From this release on, tend looks for its updates at the new address directly.

- About (first in the sidebar's menu) says who makes tend and where it lives now.
- Contributing asks for signed-off commits (`git commit -s`); see CONTRIBUTING.md. Security problems go to seguranca@auth.com.br, as SECURITY.md says.
- For Go users: the module is now `github.com/auth-com-br/tend`.

## v0.7.0 — 2026-09-25

#### New
- **Companies.** Working for several companies, each with its clients' projects? Click the mark at the right of the **spaces** heading (or prefix+O): make a company for each, tick which spaces it holds, and choose one — the sidebar then lists that company's spaces and their agents only, next/previous space stays inside it, and a space you make goes into it. **all spaces** brings everything back. A `!` beside the mark tells you an agent in a hidden space is waiting, so choosing a company never silences one. It only changes what you see: every space keeps running. The companies are kept with the session, and tend reopens on the one you last chose.

#### Fixed
- **The keys' help on a short terminal.** On a terminal about twenty rows high, the last keys of `ctrl+b ?` — detach among them — ran off the bottom of the box. The help now uses as many columns as it needs.

## v0.6.3 — 2026-09-25

#### New
- **Errors, from GlitchTip** (prefix+E, or 🐞 on the toolbar). Connect your GlitchTip server and an API token from the panel — the token is tested before it is kept, and stored readable by you alone — and see the errors your systems report, by project and status, with a search. Open one to read its stack, your own code's lines marked with the code itself, the request and what happened before. `f` hands it to the agent you are working with, typed in for you to look over; `w` starts an agent on it in a worktree of its own; `r` resolves it, `i` ignores it.
- **Close what is already fixed from the list.** `ctrl+x` resolves an error, or closes a GitHub issue (as completed, or `n` for not planned), without opening it; the lists have buttons for it too.
- **A ✕ on every panel.** Sessions, issues, errors, agents, context, about, release notes, the keys' help and the navigator close with a click on the ✕ at their top right, as esc closes them.

## v0.6.2 — 2026-09-25

#### New
- **A project of several repositories.** Open the issues panel (prefix+I) in a folder that holds several repositories, and it lists them all: every repository's issues and pull requests together, with a repository column. `ctrl+t`, or a click on the line at the top, narrows it to one. Work on an issue (`w`) starts in that issue's own repository, and a new issue (`ctrl+n`) goes to the repository you pick with `ctrl+t` in its box.
- **About tend.** The first item of the sidebar's menu opens a panel with the version, the server's version, the author, the site, the source and the licence. When an update left the server behind, it says so — the item gets a dot — with the `tend handoff` that brings it along. `ctrl+b ?` shows the version at its top too.

#### Fixed
- Against a server not yet moved to the new build, the issues panel only said "no GitHub remote". tend now notices the older server and says to run `tend handoff`.

## v0.6.1 — 2026-09-25

#### New
- **The last five pages, a click away.** The browser prompt (prefix+B, or 🌐 on the toolbar) lists the last five pages you opened: click one to open it again, or pick it with the arrows. They are kept across restarts.

#### Fixed
- **Google Chrome comes up with tend's extension.** Chrome stopped loading extensions given on its command line, so on a machine with only Chrome the page opened in your everyday Chrome without the extension. tend now starts the browser through a small keeper that loads the extension the way Google provides for this, over a private DevTools pipe (no port is opened). Checked with Chromium, Google Chrome 154 and Edge. Brave is still not supported.
- A long address typed in the browser prompt was cut at 64 characters, and one pasted over the prompt's `https://` came out `https://https://…`. The arrow keys no longer close the prompt.

## v0.6.0 — 2026-09-25

#### New
- **GitHub issues** (prefix+I, or Issues on the toolbar). The issues of the project you are in, through `gh` — nothing to log in to in tend. Filters on tab (open, assigned to me, created by me, closed), search as you type in GitHub's own syntax (`label:bug`), enter to read one with its comments. On a fork, upstream's issues first; `ctrl+t` switches to origin.
- **Work on an issue.** `c` comments, `x` closes (as completed or not planned) or reopens, `e`, `l` and `a` change its title, labels and assignees, and `ctrl+n` files a new one. `w` starts work: a worktree on `issue-<n>-<title>`, opened as a space, with your agent in it told to complete the issue — or, when the issue has one already, it goes there.
- **Pull requests.** `→` in the same panel lists them with their branch, checks and review. Open one to see what it changes, whether it merges, the checks that fail, its text and reviews; `m` merges it (squash, merge commit or rebase), `r` makes a draft ready, `w` goes to its worktree. An issue lists its pull requests, and `p` opens the first.
- **CONTRIBUTING.md** for anyone who wants to help.

#### Fixed
- The files panel's `git status` took the index lock, so your own `git add` or `commit` could fail with "index.lock: File exists" while it polled.
- Branch names made from titles keep accented letters: "começar" is `comecar`, not `come-ar`.

## v0.5.0 — 2026-09-24

#### New
- **Agent sessions** (prefix+S, or Sessions on the toolbar). Every Claude Code conversation on the machine, by the name it was given or the title Claude Code made for it, with its project, age and size. Type to search; `enter` resumes one in a new tab, in its directory — or goes to the pane it is already open in. `tab` marks, `ctrl+a` marks what is shown, `ctrl+o` marks what is 30 days old, `ctrl+d` deletes after asking. A conversation open in a pane is never deleted.
- **New tabs open where you are working.** A new tab, or a split, starts in the directory of the program in the pane you are on — the agent's project — instead of wherever tend was first started.
- **The browser sends to tend's context.** Send and Send all in the extension put what you picked, and the message over it, into the context; the context panel opens by itself, and `S` or **Send all** there sends everything to the agent.
- **Sounds you can hear.** With no sound file set, a finished agent plays the desktop's "complete" sound and one waiting for you its "message" sound. `[sound] done = "bell"` keeps the terminal bell.

#### Fixed
- Send all in the browser did nothing: it typed into whichever pane had focus. Against a server older than the extension, the browser now says to run `tend handoff`.
- Conversations held in a directory you cannot enter (as root, in `/root`) failed to resume with "permission denied"; they are marked, and `enter` copies the command that resumes them.
- The terminal bell was silent in GNOME Terminal, so a finished agent made no sound.

## v0.4.0 — 2026-09-24

#### New
- **Update notice and release notes.** A newer release is announced with a notice, "update ready" on the status bar and a dot on the sidebar's menu; the menu opens its notes, and `u` there installs it with `tend update -handoff`, in a tab of its own. `[update] version_check = false` turns the check off.
- **Sidebar toolbar.** Files, Agents, Context and Browser over the spaces, also on prefix+f, prefix+A, prefix+C and prefix+B.
- **Agent manager** (prefix+A). The agent CLIs tend knows — Claude Code, Codex, Gemini CLI, OpenCode, Copilot and more — which are installed, with their version, and the vendor's install command for the rest, run in a tab once you have seen it.
- **Context** (prefix+C). What tools captured for the agents — a page, an element, text, a file — with a note on each; copy one, or send it to the agent this tab works with, typed in for you to read over. `tend context add`, and "Add to context" in the files panel.
- **tend's browser** (prefix+B). Chromium or Edge in a profile of its own, with tend's extension already installed: pick elements on a page, write a note on each, and from the chat button copy them all or send them to the agent, one by one or together with a message.
- **Files panel** opens by itself in every tab (`[files] auto_open`), keeps up with a new build without being reopened, and previews files in a tab of their own.
- **Sidebar** width is dragged by its right edge; **tabs** are blocks with a gap between them.

#### Fixed
- Context sent to a pane not taking a paste (a shell) ran its lines as commands; what is typed now cannot act.
- A tab gone back to returns to the pane you left there.
- The client could crash on start when an event arrived before its connection was kept.

## v0.3.0 — 2026-09-23

(no notes)

## v0.2.0 — 2026-09-22

(no notes)

## v0.1.0 — 2026-09-21

(no notes)
