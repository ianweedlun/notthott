### Fixed

- The NPC "no Creature row" absence no longer describes a gap in our own data.
  The full client tables are decrypted and exported (`t_92ce5fb6`): `Creature`
  is **189 rows** (sha256 `545d7964…`), `CreatureDisplayInfo` **14,237 rows**
  (sha256 `f3d6be2f…`), both with `notes: []`. The `841,631` / `1,108,759` /
  `1,365,368` "census counts" are the fdids comma-formatted, not row counts.
  So `renders::Reason::NoCreatureRow` now names the client table itself:
  `The client's Creature table has no row for this NPC, so the page shows
  none.` It never says "encrypted" or "zero-filled", and never says the
  client records no model. `testing/page_gate.py` copies the same sentence,
  so the renderer and the gate cannot drift.
- Three no-model cases are distinguished in the wording and the docs: no row
  in the baked asset table (the pinned subset), no row in the client table,
  and a row whose model file could not be bound or drawn in this build. Only
  an explicit no-appearance / creature-display-row verdict earns "the client
  records no model".

### Changed

- All 179-based counts in the page/gate wording and the D3-R1 changelog are
  replaced with the measured per-class classification of the 15,314 `r_npcs`
  ids: **147 `model rendered` / 42 `no texture` / 2 `non-creature` /
  15,123 `no Creature row`**, from `join-diagnostic.json` (attached to
  `t_92ce5fb6`, produced by `npc_join.py` @ `a7536839c0` with the full CSVs
  first in `--tables` order). Exactly 10 ids changed against the 179-row bake
  (8 → `model rendered`, 2 → `no texture`). The 15,123 are a client-data fact,
  not an encrypted residue or a subset artifact.
- `changelog.d/t_c95f21b4-npc-creature-row.md` gains a "Reconciled against
  the full export" section: the "179-row subset vs 841,631-row full census"
  and "gap closed by t_606723c5" claims are retired against what the export
  actually shows.

### Added

- `cargo test` assertions that the `NoCreatureRow` sentence neither says
  "client records no model" nor "encrypted" / "zero-filled", alongside the
  exact-sentence check.
