### Fixed

- **Search ranking now puts exact/prefix name matches above substring
  mentions for any query** (owner order 2026-12-18, Wowhead parity). The
  suggest core (`site/render/src/main.rs`) ranked matched rows by name
  length alone, so a name that merely mentions the query ranked by length
  alongside the names that start with it, and the two `arathi` zones in the
  flat `/search.json` sat at index ~73,003 behind 63 item/quest/spell/npc
  substring hits. `nttFind` now sorts by a query-relative name-match tier
  (exact, then prefix, then a substring mention, then an id-only hit) with
  the documented (length, kind, id) order as the tiebreak — `nttRank`'s
  `q` argument and `nttMatchTier` are shared by the landing and the
  `/search/` shell. No hardcoded term and no corpus reorder: the index is
  unchanged, the class is fixed at query time. For `q=arathi` the first 29
  rendered rows are all prefix name-matches, the zones `Arathi Basin` and
  `Arathi Highlands` sit at indices 3 and 6, and no substring mention ranks
  above a zone. `testing/page_gate.py`'s `expected_rank`/`match_tier` mirror
  the tier independently, and a new `search-ranking` plant shaped like the
  measured 63-hit corpus dies by name when a zone name-match ranks below
  `ZONE_RANK_HANDFUL` substring mentions (self-test 101 -> 102 plants).
  Goldens regenerated for the two pages that embed the core; the shared
  core is kept at 4073 bytes, under the size gate's 4096-byte lease.
