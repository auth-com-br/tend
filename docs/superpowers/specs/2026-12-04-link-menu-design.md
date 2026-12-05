# Links and file paths in tend-desktop's panes: a menu on ctrl+click

## Intent

What agents print is full of web addresses and file paths (`src/main.go:12`,
`/home/x/proj/README.md`). In tend-desktop a click on either does nothing
today: the click selects, or goes to the program when it holds the mouse
(Claude Code does). The owner wants to act on them from the pane: a site in
tend's own browser or the system's, a file in the window's code editor or
shown in its folder by the system's file manager.

## Goals

- Ctrl+click on a link or an existing file path in a pane opens a menu at
  the pointer, also in panes whose program holds the mouse.
- With ctrl held, the link or path under the pointer is underlined.
- A web link's menu: Open in tend's browser · Open in the system browser ·
  Copy link.
- A file's menu: Open in the editor (at the line it names) · Show in folder
  (the system's file manager, the file selected where it can be) · Copy path.
- A folder's menu: Show in folder · Copy path.

## Non-goals

- The TUI. It has no browser or editor of its own; its ctrl+click (herdr's)
  stays as it is.
- Paths that do not exist on this machine: no underline, no menu. That also
  covers a window on a remote session (ssh), whose files are not here.
- A plain click: it keeps selecting, as today.
- Plugin link handlers: the TUI offers a link to them first; the window has
  never done so, and this does not add it.

## Anti-goals

- Underlining any word with a slash in it. A path counts only when the file
  or folder is there.
- Taking a click away from a program when ctrl is not held.

## Approaches

1. **Detection in Go, in `desktop/internal/core`, beside the selection
   (chosen).** The core already has every pane's screen, the OSC 8 links on
   its cells, each pane's folder (`PaneInfo.Dir`), the menu the right click
   uses, `OpenFile(path, line)`, the browser hook and the system opener. The
   web-URL finder is the TUI's `ui.LinkAt`, shared. Testable in Go.
2. Detection in the C++ terminal item. Duplicates the finder outside Go's
   tests, and the C++ side knows none of the rest. Rejected.

The owner chose ctrl+click (over a plain click, which a program holding the
mouse never lets tend see) and, for files, the internal editor and the
system's file manager.

## Decided

- Order of detection on the clicked cell: the OSC 8 link the program wrote
  (http(s) is a web link; `file://` is a file); then a web URL in the row
  (`ui.LinkAt`); then a file path in the row.
- A path token: absolute, `~/…`, `./…`, `../…`, or relative with a `/` or a
  file extension; with an optional `:line` and `:line:col`, and quotes,
  brackets and trailing punctuation trimmed. A relative one is resolved
  against the pane's folder. It counts only if it exists.
- Show in folder: the freedesktop `org.freedesktop.FileManager1.ShowItems`
  call over D-Bus (`gdbus`), which opens the folder with the file selected;
  where that is not available, the folder is opened with the system opener.
- Divergence from herdr recorded in `docs/PORTING.md`.

## Left to the builder

- Menu labels' exact wording, and whether "Copy" items use the existing
  `Copied` hook (they should).
- How the hover underline is drawn (the frame already carries a selection
  highlight; an underline attribute on the span's cells is the natural one).
