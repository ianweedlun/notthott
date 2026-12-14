### Added

- **Quest pages (`/quest/<id>/`, CAPABILITIES row 3).** Every named
  `r_quests` row gets a page answering what starts the quest (level,
  required level, faction, zone, giver NPC, start/end locations), what it
  wants (objective text, objective rows, required items), and what it pays
  (XP, repeatable, reputation, reward rows). Every value renders with
  source + built_at + tier; the client-record fields render as
  `data-tier="snapshot"` with the reduced quest-facts file's three pins
  (`data-sha256`, `data-licence`, `data-upstream`); every absence is a
  sentence that names its field. The read model carries 6,167 named quest
  rows (4,244 KB rows, 1,923 from `quests.json`); the real corpus renders
  `quest_pages=6167`.

- **The reader's quest types.** `Quest`, `QuestDetail`, `QuestObjective`,
  `QuestReward`, `QuestRef`, `QuestReputation`, and `Tier::Snapshot` /
  `Stamp::Snapshot` in `data/notthott-data`, with shape probes for
  `r_quests` (15 columns), `r_quest_detail` (18), `r_quest_objectives`
  and `r_quest_rewards`. `ReadError::MalformedField` refuses a
  JSON-shaped column that is not the shape its reader requires.

- **The suggest index rejoins quests by derivation, not a literal.** The
  renderer counts its emitted quest pages (`quest_pages > 0`) and pushes
  `SuggestKind::Quest` through the same linkable-kinds rule the item and
  spell pages use; the quest entries themselves come from the model's
  `quests_fts` rowid join. Real render: `suggest=63210`, including 6,167
  quest entries (`/quest/<id>/`), with no quest id or name written into the
  renderer.

- **Provenance of the new quest fields.** `docs/data-precedence.md` grows
  `quest.client_build` and corrects `quest.objective_text`,
  `quest.description`, `quest.completion_text`, `quest.flags` and
  `quest.provided_items` to the measured answering tier (`snapshot` — a
  dated client-cache snapshot, its own tier below the installed client and
  above the merge). `r_quest_detail` grows `objective_text_source` (the
  ranked source that supplied the stored wording: 2,729 snapshot records
  across 11 dated builds, 2,626 merge rows, 862 absent); the producer reads
  the quest-facts manifest's own `licence` and `upstream` into
  `read_model_meta` rather than a literal. `precedence_gate.py` grows the
  `snapshot` stamp rule (source shape + three pins) and the quest-page
  field map.

- **Measurements (real model, rebuilt 2026-12-14):** `r_quests` 6,167
  (`quests.json` 1,923, `wow_forever.db` 4,244); `r_quest_detail` 6,217
  (2,953 with a client record; 3,264 without); `r_quest_objectives` 6,218
  rows over 4,002 quests; `r_quest_rewards` 2,947 rows over 1,792 quests
  (2,193 without an effect); `quests_fts` 6,167 rows. Honest absences on
  the detail records: objective_text 862, xp 1,530, description 3,486,
  completion_text 6,209, flags 3,264, client_build 3,264. Rebuilt read
  model: sha256 `518744a2303669d737bd4bcd10b2e22b758c1c86723852310c2f0d34de0a1039`,
  15:30:03Z, two sequential builds byte-identical.

### Changed

- **The page gate grows the quest-page rules** (`page_gate.py`): page set
  equals the model's named quests, every value cell's tier/source shape
  (kb row, kb-by-construction, snapshot with pins), absence sentences,
  escaping, routes that link only to existing item/quest pages, recorded
  zero, stale-wording quotation, no host paths, no Wowhead citation, no
  clock reads, and the quest section of the suggest index. Fixture traps
  cover quests 2/11–14/700–705; the self-test plants all 55 defects and
  each dies by name. The fixture generator now builds the snapshot and
  merge records those traps exercise; the committed goldens include the
  rendered quest pages and the quest-bearing suggest index.

### Fixed

- **The clock guard reads source prose as data, not as a clock.**
  `page_gate.py`'s relative-age rule now scans the page outside stamped
  `data-value` cells: real quest 388's description legitimately says
  "a mere 14 years old", and the rule must not refuse a source sentence
  as if the renderer had read a clock. A planted `3 days old` outside a
  value cell still dies by name.
