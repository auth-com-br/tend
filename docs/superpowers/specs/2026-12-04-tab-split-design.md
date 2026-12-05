# A tab docked beside the terminals in tend-desktop

## Intent

The owner wants what Orca does: drag a tab to an edge of the window's
content and have it shown beside the tab there, e.g. tend's browser beside
the agent's terminal, both in view.

## Goals

- Drag a browser tab or a file/editor tab from the tab bar onto the content
  area; a shadow shows the half it would take (top, bottom, left, right);
  dropping docks it there. The main area keeps what it shows (normally the
  terminals), which re-lay out in the space left.
- One split (two areas). The divider is dragged to resize (20%–80%, 50% to
  start).
- Dragging another tab to the side replaces the one there. A × on the side's
  header, dragging its tab back to the tab bar, or closing the tab, undocks.
- The docked tab is marked in the tab bar; clicking it focuses the side.
- Per space: each space has its own split, as browser tabs are per space.

## Non-goals

- A terminal tab docked beside another (pane splits do that); nested or
  several splits; keeping the split across restarts; the TUI.

## Approaches

1. **Split state in the desktop's Go core, drawn and dragged in QML
   (chosen).** What is docked where is what one person is looking at: the
   window's, never the server's (AGENTS.md). Kept in the core it is
   testable and a `-shot` can set it with a Bridge call; QML moves the
   browser page or editor item into the side area and back.
2. All in QML: browser tabs already are, but docs are the core's and
   nothing in QML is tested. Rejected.
3. In the server's pane tree: protocol work for something that is not the
   session's. Rejected.

The owner chose one split (A) over a VS Code-like grid (B).

## Decided

- Core: `Split{Kind "browser"|"doc", ID, Edge, Ratio}` per workspace;
  `State.Split` for the space shown, `State.SideDoc` the docked doc in full.
  Bridge: `split.dock {kind,id,edge}`, `split.undock`, `split.ratio`.
  Closing a docked doc undocks; QML undocks on closing a docked browser.
- The main area never shows the docked tab: a docked browser is not the
  `activeBrowser`, a docked doc not the doc shown there.
- Drop zones: the edge nearest the pointer, when within 35% of the area's
  size from it.
- Divergence noted in `docs/PORTING.md`.
