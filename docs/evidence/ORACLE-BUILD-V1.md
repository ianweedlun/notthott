# docs/evidence/ORACLE-BUILD-V1.md — Oracle rules v1 first real build (counts only)

Date: 2026-12-22. Card: `t_8c201020`. Rules: `ORACLE_RULES_VERSION = "1"`
(`toolkit/notthott/oracle.py`, spec: `ORACLE.md`). No world values appear in
this file — counts, pins and hashes only. The built SQLite is private and
lives outside the repo.

## Command

```
notthott oracle build \
  --client /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --questie /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
  --polestar /home/ian/notthott-data/world-polestar-2026.12.1.sqlite \
  --eglink /home/ian/notthott-data/world-eglink-36695d33.sqlite \
  --api /home/ian/notthott-data/world-blizzardapi-static-1.60.1_70399-forever-us.sqlite \
  --out /home/ian/notthott-data/oracle-v1-2026-12-22.sqlite
```

Runtime 2.4 s. Output 21,606,400 bytes. Re-run to a second path produced an
identical logical dump (sha256 `0a5e2632…317c` over `iterdump`).

## Input pins (verified fixed v2)

| Layer | Build | sha256 (first 12) | Note |
| --- | --- | --- | --- |
| client | 1.60.1.71542 | `102cabc06980` | tier 0 |
| world:questie v2 | 1.60.1.69893 | `83b2e2972a6b` | fixed build: `quest_relations` 6,451 (matches t_2ce77b18) |
| world:polestar | 1.60.1.71346 | `8543e89a9130` | data-v2026.12.1 |
| world:eglink | 1.60.1.71542 | `86714c797169` | 36695d33 |
| blizzard_api | 1.60.1_70399 | `1ccddb348980` | present; pilot endpoints serve no quests/npcs/objects/items field in rules v1 — pinned + counted, contributes no field values |

Full sha256/size/table counts per input are in `oracle_meta.inputs_json`.
`generated_at` in meta is the latest input `retrieved_at` pin by default
(deterministic; `--generated-at` overrides).

## Output rows

| Table | Rows |
| --- | ---: |
| quests | 6,362 |
| npcs | 15,829 |
| objects | 14,716 |
| items | 32,104 |
| oracle_conflicts | 4,986 |

## Acceptance: measured conflicts vs spike (must reproduce)

Ledger rows grouped by (kind.field, other_layer); spike pair definitions in
`docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` §8 / `docs/evidence/DEEP-SPIKE-EG-LINK.md`.

| Measure | Expected | Built | |
| --- | ---: | ---: | --- |
| Reputation rewards (quest vs Polestar) | 1,850 | 1,850 | ✓ |
| Quest titles (QuestieDB v2 vs Polestar) | 7 | 7 | ✓ |
| Giver NPCs (QuestieDB v2 vs Polestar) | 24 | 24 | ✓ |
| Finisher NPCs (QuestieDB v2 vs Polestar) | 13 | 13 | ✓ |
| Object quest links (QuestieDB v2 vs Polestar) | 23 | 23 | ✓ |
| NPC level ranges (QuestieDB v2 vs Polestar) | 360 | 360 | ✓ |
| Quest objective text (EG vs QuestieDB v2, decoded) | 72 | 72 | ✓ |
| Typed objectives target/count sets (Polestar vs EG) | 492 | 492 | ✓ |
| Spawn fills from Polestar where v2 zero — NPCs | 185 | 185 | ✓ |
| Spawn fills from Polestar where v2 zero — objects | 143 | 143 | ✓ |

Supporting pair counts that also match the spikes: quest level vs Polestar
7 (spike §8.2), quest zone area-ids vs Polestar 1 (§8.2), NPC name vs
Polestar 12 (§8.3), object name vs Polestar 2 (§8.4), item-reward pair sets
on shared quests 0 (§8.2).

Additional ledger pairs (same rules, other layer pairs): quest title vs EG
5 (spike measured 2 on the Questie∩EG subset; +3 where the Polestar title
was chosen and EG differs), quest level vs EG 19 (15 Questie∩EG + 4
Polestar-chosen), quest zone vs EG 96 (area-ids only), quest money vs
Polestar 146, NPC name vs EG 16 / vs client 10, object name vs EG 18,
item name vs QuestieDB 1,661 / vs Polestar 152 (client chosen).

## Rules implemented (v1) and definition notes

- Per-field primary + fill order and `*_src` provenance per `ORACLE.md`
  rules-v1 table; tie-break client > Blizzard API > QuestieDB v2 >
  Polestar > EG Link. Every world-layer assignment cites its first-party
  gap in code comments (`CLIENT-COVERAGE.md` §2 audit: zero full
  promotions; client gap rows-with-value measured there).
- Normalisation is trailing-whitespace trim only. One documented encoding
  decode applies to EG Link text fields ($B/CRLF → newline, the decode
  already used by `quest_guide._norm_text`); without it the objective-text
  conflict count would be 257, with it the measured 72 (§3.1 of the EG
  spike). `""` ≠ NULL everywhere: present-empty wins over fills.
- QuestieDB v2 `reputation_reward` amounts may be floats; they are kept
  as-is (an int-only filter initially dropped them — caught by the 1,850
  acceptance count and covered by a synthetic test).
- Quest `zone`: QuestieDB negative zones are QuestSort buckets (different
  id space), so the zone ledger compares positive area ids only; the
  chosen zone (incl. negative) still resolves its name client-side
  (`AreaTable` / `QuestSort`).
- Quest `description`: EG server description primary; the v2
  `description` column stores trigger text (v2 importer mapping), a
  different field — used only as fill, never ledger-compared.
- Typed-objective ledger conflicts use (target, count) sets (the spike's
  492 definition). Kind-name-only differences under the documented
  EG→Polestar kind mapping: 81 here vs the spike's 96 under its mapping —
  counted in `oracle_meta.meta_counters_json`, not ledgered.
- Spawn fills: Polestar spawns are used only where the QuestieDB v2 row
  exists and has zero spawns (185 NPCs / 143 objects, spike scope).
  Polestar-only entities take Polestar spawns as their chosen source
  (2,688 NPC / 2,748 object rows by source count, not fills). Spawn sets
  are not ledger-compared (zone-% vs yard representations incomparable).
- XP omitted entirely (no column). No fuzzy matching, no derived values,
  no per-ID overrides. Races stored as decimal TEXT (64-bit masks exceed
  SQLite INTEGER).
- Not materialised in v1 tables (rules rows reserved, follow-up): spells,
  flights, zone POIs, item sources, mechanics/steps prose. The Blizzard
  API tier slot is reserved and pinned when `--api` is supplied; absent
  layers degrade per-field with `layers_json`/`blizzard_api_note` in meta
  and ledger rows are never emitted against absent layers.

## Chosen-by-source counts (selected fields; full table in oracle_meta)

| Field | client | blizzard_api | world:questie | world:polestar | world:eglink | missing |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| quests.title | — | — | 4,244 | 1,886 | 232 | 0 |
| quests.level | — | — | 4,244 | 1,878 | 237 | 3 |
| quests.objective_text | — | — | 485 | — | 4,945 | 932 |
| quests.givers | — | — | 4,144 | 1,745 | — | 473 |
| quests.typed_objectives | — | — | — | 3,913 | 1,033 | 1,416 |
| quests.reputation_rewards | — | — | 2,644 | — | — | 3,718 |
| quests.money | — | — | — | 49 | 1,702 | 4,611 |
| npcs.spawns | — | — | 7,943 | 2,688 | — | 5,198 |
| objects.spawns | — | — | 4,929 | 2,748 | — | 7,039 |

## Tests

- `toolkit/tests/test_oracle.py`: 15 synthetic-fixture tests (precedence,
  fills, tie-break, empty-vs-missing, $B decode, float reputation,
  absent-layer degradation, API pin-not-used, ledger shape, meta,
  determinism digest, repo-write refusal, CLI success/failure).
- Full suite in a clean worktree at this commit: 360 tests OK.
