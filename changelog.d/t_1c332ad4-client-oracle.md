### Added

- **The client oracle is re-established: wow-client data is the highest
  source of truth again (t_1c332ad4).** The export path decision is wago
  .tools at the exact build — its DB2 exports are the game client's own
  tables, so no local client install is needed. 35 tables are pinned at
  `1.60.1.71346` (the KB's own build; 26 in a new client-oracle cache, the
  spell-family nine in the recipes cache), each with sha256, byte count,
  row count, HTTP Last-Modified and URL in
  `data/importer/client-oracle/manifest.json` — pins and attribution are
  committed, the bytes stay host-local, and two independent fetches hash
  identical (verified). `data/importer/scripts/client_oracle_fetch.py`
  fetches/verifies with planted-lie self-tests; the gap inventory records
  the one absent table (`QuestPOI` — the blobs and points tables carry the
  data, both pinned).
- **The client tier is wired into the read model.** `Tier::Client` now
  exists at the top of the ladder and `Stamp::ClientTable` carries a
  pinned client DB2 export row's evidence (build, table, sha256, licence,
  upstream); the renderer names it (`data-tier="client"`,
  `client-oracle/<build>/<Table>`). No field answers from it yet — flipping
  a field stays a per-field migration card with its own measured diff.
- **The hotpatch watcher lives again** (the predecessor's `versions-*.txt`
  pattern, re-implemented, nothing imported):
  `testing/fixtures/client-build/versions-wowf-71427.txt` is the verbatim
  recording of the `wowf` product's version-service response;
  `testing/client_build_watch.py` checks the recording against the
  manifest's pin offline, re-fetches the live service and exits 10 by name
  (`build-bump`, `family-gone`) the day the product moves past the
  recording, and `--self-test` proves each lie dies by name. CI runs all
  three. The oracle cannot rot silently.

### Changed

- **docs/data-precedence.md retires the "client tier not wired in the
  reboot" clause.** The ladder's tier-1 anchor now names the re-pinned
  oracle (the dead polestar `client-tables/` path is gone); the claim
  register's row counts carry the 71346 re-measurements (ItemSparse
  19,404, Spell 37,737, SpellEffect 43,596; ItemSet 545, ItemSetSpell
  1,505, the ItemDamage*/ItemArmor* rows unchanged; QuestObjective is
  missing-table at 71346, it held zero rows at 71139); the matrix's
  not-wired reasons now state what is true: the tier is pinned, no builder
  reads it per field yet.
- **`precedence_gate.py` grows the client-stamp-agreement rule** (seven
  rules now): client evidence is client — an element whose source names
  the pinned oracle carries `data-tier="client"` with the oracle's three
  pins, never a `kb`/`server` downgrade; the planted lie (oracle evidence
  rendered as server) dies by name in `--self-test`. The gate's own
  FIELD_OF note retires the not-wired phrasing the same way.
