# Search: zones join the query surface

## Fixed

- The search parser treats `zone`/`zones` (and `npc`/`npcs`) as kind
  filters. Before this the index could ship zone rows while the parser
  refused the kind word: `zone stormwind` kept "zone" in the text half and
  matched no name, so a query the index answered returned an empty set.
- The refine panel's counts cover every kind the index ships. `facetsFor`
  counted a three-kind literal (item, spell, quest) and dropped the rest,
  so npc and zone rows could ride the index with no facet to filter or
  count them; the panel now iterates the facet keys, and the count set is
  all five kinds in the index's own order.
- `chipsQuery` pluralizes every kind (`zone` → `zones`) instead of routing
  anything that is not item/spell/quest to `quests`.
- The copy on `/search/`, both zero states, and `/prove-it/search/` names
  the kinds the index actually carries, derived at render time from the
  index itself — the previous literal list (`item, quest, npc and spell`)
  went stale the day zone rows landed (#649).

## Tests

- `page_gate` gains `search-facets`: the shipped parser runs in node over
  the shipped `search.json`, and every kind present must have a facet with
  the index's own count (no kind outside the documented order, no lying
  total). Both this check and the new `zone`/`npc` kind-word probes die by
  name on the pre-fix code — verified by mutation.
