# Add a project, and a welcome screen, in tend-desktop

## Intent

As Orca does: a "+" beside "Spaces" opens "Add project" (open a folder,
clone from a URL, make a new one), with tend's own twist — the project goes
into a group chosen in the same menu, or a new group. A window with nothing
open shows a welcome screen with the same three actions and the window's
keys, instead of making a shell space on its own.

## Decided (approved by the owner)

- Menu "add project", lowercase labels as tend's menus:
  `group: none ›` (submenu: no group, each group, new group…),
  `open folder…`, `clone from URL…`, `new project…`.
- open folder: a folder prompt (with the folder chooser), the space made in
  it (named by the server), a terminal there, in the chosen group.
- clone: a URL prompt; cloned into the group's folder when it has one, else
  a folder prompt for where; `git clone` off the main thread, its progress
  and failure in the status line; then the space opens in the clone.
- new project: a name prompt; made in the group's folder, else a folder
  prompt; `mkdir` + `git init`; then the space.
- A group's right-click menu gains `add project here…`.
- Welcome screen when the space shown has no tabs or there is no space:
  logo, one line, buttons Open folder / Clone from URL / New project
  (and New tab inside an empty space), and keys: New space Ctrl+Shift+N
  (new), New tab Ctrl+Shift+T, Command palette Ctrl+Shift+P, Files
  Ctrl+Shift+B.
- The window no longer opens a shell into an empty session (herdr's
  ensureSession, which the TUI keeps): the welcome screen is shown.
- Hidden on a window over ssh: cloning and making folders would happen on
  the window's machine, not the server's.
- Window only, no server change. Divergence noted in PORTING.md.

## Approaches

1. Core actions (`addproject.go`) reusing menus, prompts with a folder
   chooser, `NewWorkspaceIn` and `GroupWorkspace` — chosen: every piece
   exists, the TUI's flows stay untouched.
2. A dedicated QML dialog with its own form: more UI, a second way of
   asking for folders. Rejected.
