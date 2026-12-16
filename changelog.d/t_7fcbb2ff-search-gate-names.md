### Fixed

- **The search gate checks NAMES (D1).** `check_search_index` compared
  ids, kind order and URLs but never `entry["name"]` — the discovery seat's live proof
  swapped the `SuggestKind::Quest`/`Npc` source tables in the renderer
  (row counts and ids unchanged) and the gate stayed green, catchable
  only through the goldens byte diff (which dies the moment someone
  regenerates goldens in the same change). `expected_from_model` now
  captures (id, name) pairs through the model's own rowid join and the
  rule compares them, in both gates. The fixture's quest and NPC ids are
  distinct (both were 1, so per-kind id checks could not see a cross-kind
  swap at all). Planted defect: the cross-kind name swap, refused by name.
- **The floor message states a true reason (D2).** `/search/?q=th` said
  the index is trigram so "th" is too short to match anything — but the
  browser never queries FTS (`nttFind` is a substring scan) and "th"
  matches thousands of names in the shipped index. The refusal now says
  the term is too short to be useful; the gate refuses the false
  mechanism claim by name.
- **A degraded pane no longer claims absence (D3).** With fetch blocked,
  the zero state said "…this name is not in the KB" for a name the full
  index holds hundreds of times. When only the bounded top-64 slice is
  loaded (total > slice), the miss is qualified: "not a full answer".
  The gate asserts the qualified zero state exists.
- **The behavioural claims are gated (D4).** Ranking (length, then kind
  order, then id) is now executed, not assumed: the gate runs the page's
  own shipped search code in node over the shipped index and compares
  the order to the documented rule derived independently — a score sort,
  an alphabetical sort, a dropped length tier or a swapped kind map all
  die by name. The bounded inline behaviour is checked in the bytes: the
  bootstrap must carry the true total and exactly the bounded slice, so
  inline-everything dies even with `data-inline-top="64"` untouched (the
  fixture grew past 64 named rows so the bound is observable at all).
