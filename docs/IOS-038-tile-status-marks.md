---
name: IOS-038
description: "A window row's program tile carries no agent mark: it keeps the done dot it always had, and an agent-driven row shows a small sparkles mark in its trailing status group, beside the one state mark. Use when you change ProgramTiles or ProgramStatusMark on iOS."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# IOS-038: An agent shows in the row's status group, not on the tile

Status: built.

This doc records where an agent-driven window shows on the iPhone list, after
the corner badge left the program tile. It narrows
[IOS-035](IOS-035-agent-highlight.md), which put a `sparkles` badge on the tile.

## Problem

- The tile is 21×16 DIP, 31.5×24 pt, and its whole surface is identity: the
  program's icon. A 12 pt `sparkles` badge with a rim covered most of it, and
  the done dot had to move out of its way (`x: -9.5`) when both showed.
- The badge also repeated what the row already said in its trailing status
  group and what the pane's blue outline says in the terminal.

## Decision

1. **The window row's tile carries no agent mark.** No badge, no border: the
   program's icon is the tile and the agent never covers it. The done dot it
   always had stays at its top-trailing corner (`x: 2.5, y: -2.5`), with its
   condition, colour and label unchanged; only the `-9.5` shift that made room
   for the badge is gone.
2. **An agent shows in the row's trailing status group**, the place a row
   already draws its state: a 14 pt `sparkles` in `AgentHighlight.color`, 4 pt
   from the state mark, in the order `[sparkles] [state]`, before the chevron.
   It is the same mark IOS-035 drew on the tile, moved where there is room.
3. **The two marks coexist.** An agent is a property of the pane and never
   competes with a state for the same spot: a row shows at most one `sparkles`
   and one state mark.
4. **An agent that leaves, takes over, exits or passes its window takes its
   mark with it.** The mark reads `host.windowAgentState(window)`, so it
   disappears with the same lifetime the tile badge and the pane outline have:
   resident on agent-created panes, cleared by human takeover or session exit,
   and gone after the 60 s CLI idle window on panes a person created that a
   script wrote to.

## The status group

`ProgramStatusMark` shows the window's most urgent state, which `Host.status`
ranks `blocked` over `error` over `done`:

| state     | mark                                  |
| --------- | ------------------------------------- |
| `blocked` | the attention dot                      |
| `error`   | a red dot                              |
| `done`    | the done dot, where a row asks for it  |
| `working` | a progress ring, else animated dots    |

An agent-driven row adds `sparkles` in front of whichever of these it has, or
alone when the program is idle.

## Invariants

- No agent mark covers a program's icon on a window row; the done dot keeps the
  corner it always had.
- Tile geometry stays 21×16 DIP at `ProgramTiles.scale`; the row's minimum
  height, its chevron and its menus are unchanged.
- The group never grows past two small marks: one `sparkles`, one state.
- `StatusInbox` and the terminal header keep `AgentTileBadge`; they show one
  program at a larger size and have the room for a corner mark.
- Motion is as before: `sparkles` is still, so Reduce Motion changes nothing
  about it; the tile's bounce, the working dots and the pane outline keep their
  own rules.

## Accessibility

The row's title already says it in words — "…, operated by an agent" ("…，由
agent 操作") — so `sparkles` is `accessibilityHidden(true)` and the row is not
announced twice. The state mark keeps its own label.

## Implementation

- `ios/GoRex/Views/ProgramTile.swift`: `ProgramTiles` draws the tiles and their
  done dot and no longer takes a host or a window; `ProgramStatusMark` gains its
  `agent` mark, beside `stateMark`.
- `ios/GoRex/Views/HostListView.swift`: `WindowRow` passes `agent:` from
  `host.windowAgentState(window)`, and its title keeps the agent's phrase.
- `ios/GoRex/Views/AgentHighlightView.swift`: `AgentTileBadge` keeps the block
  initialiser its two remaining callers use; the window initialiser is gone.
