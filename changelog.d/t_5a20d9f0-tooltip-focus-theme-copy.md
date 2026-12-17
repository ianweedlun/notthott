# PR #645 follow-up: tooltip coverage, keyboard-focusable field rows, /search/ light theme, zone copy revert

- `/js/tooltip.js` is linked from every page that carries `data-tip`/`data-field`
  rows: landing, quest, spell, NPC/character (item and `/search/` already had
  it). Fact rows that are not natively focusable get `tabindex="0"` at load,
  so keyboard focus opens the tooltip; anchors keep their single tab stop.
- The tooltip now hides on `mouseout` when the pointer leaves the row, and
  follows row-to-row moves, instead of sticking on the last row.
- `/search/` is a light shell page; the quality palette has light
  counterparts (`body:not(.night) .name.q-*`) so colored rows render, while
  the night landing is unchanged.
- Reverted both zone-copy regressions to the pre-change wording (landing
  "quest and spell"; `/search/` zero states "every named item, quest and
  spell") and dropped the dead `zone: 4` rank from the search core.
- The `/js/search-index.json` slice stays the pinned first-64 prefix that
  `testing/page_gate.py` checks; the full `/search.json` is authoritative and
  carries `quality`, and the pages upgrade to it. A slice-only pane says it
  is partial, never a full answer.