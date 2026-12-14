### Fixed

- **The omnibar no longer strands clicks: the suggest index carries only
  the kinds whose pages exist.** Every quest (6,167) and NPC (10,118)
  entry in `search.json` carried `"url": null` — 16,285 dead entries the
  omnibar served and no click could follow, exactly the stranded click
  the site contract forbids. The index now carries only linkable kinds
  (item, spell today): 73,328 entries shrink to 57,043, every one with a
  URL that resolves to a rendered page. The filter is derived from what
  the renderer itself emitted (a kind joins the index when the render
  produced at least one of its pages — never a literal), so quest and
  NPC rows rejoin the day their pages ship; their FTS rows stay in the
  read model untouched. The client's "page not yet built" state and its
  CSS die with the defect — the index has no entry a page does not back.
- **The page gate grows the rule: no suggest entry with a null or
  unresolvable url.** `search-suggest` now fails any entry whose kind
  has no page surface in the render, whose url is null or wrong, or
  whose url does not resolve to a rendered page file; a planted nulled
  url and an injected quest row both die by name in `--self-test`
  (22 plants, page gate; 15, item gate — which grew the same
  link-honesty check).

Evidence: over the blessed post-#516 read model (sha256 `b3ccddbd…`),
two sequential renders are byte-identical (`diff -rq` clean); the served
index before the fix carried 73,328 entries with 16,285 nulls (6,167
quest, 10,118 NPC), the new index carries 57,043 entries with 0 nulls
and 0 unresolvable urls; the item and spell slices are identical to the
pre-fix index (same ids, same names — only the unlinkable kinds left);
`page_gate.py` and `item_page_gate.py` green plain and in self-test;
fixture goldens regenerated and committed, `diff -r site/golden <dist>`
zero.
