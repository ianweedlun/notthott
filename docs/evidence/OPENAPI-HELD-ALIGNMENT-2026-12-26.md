# OpenAPI Schema Alignment to Held Zone / Dungeon / ItemSet Data (2026-12-26)

- **Class:** QA-10 (`GOAL.md` Done-when #4: API must not fail its own published OpenAPI schema)
- **Scope:** Spec-only alignment in `head/internal/surfaces/apiv1/openapi.json` (zero `.go` / `*_test.go` changes; served API payloads unchanged)
- **Base commit:** `5543e86d2cce872c5089c0c9a7e32709b061c5354b2b79f78b4a347503b0a3f7`

## Root Causes and Schema Changes

1. **`ZoneLevelRange` (`ZoneRecord.level_range` on zones `17` and `40`)**
   - Held `oracle:zone_levels` rows for zones `17` and `40` serve `method: "anchor_forever"`, `derivation: "reference_fact"`, `label: "forever_reference_anchor"`, which are pinned provenance identifiers.
   - Appended `"anchor_forever"` to `ZoneLevelRange.properties.method.enum`, `"reference_fact"` to `ZoneLevelRange.properties.derivation.enum`, and `"forever_reference_anchor"` to `ZoneLevelRange.properties.label.enum`.

2. **`DungeonEncounter` (`DungeonRecord.fields.encounters` items)**
   - Held encounter entries without a derived boss link omit `boss_npc` and `match` (recording only `id` and `name`).
   - Updated `DungeonEncounter.required` from `["id", "name", "boss_npc", "match"]` to `["id", "name"]`.
   - Updated `DungeonEncounter.properties.boss_npc.description`, `DungeonEncounter.properties.match.description`, and `paths."/api/v1/dungeons/{mapId}".get.description` to document omitted `boss_npc`/`match` alongside `null`, while preserving `DungeonBossNpc` `anyOf` and `match` enum `["derived_name_match", null]`.

3. **`ItemSetRecord` (`fields.members` and `fields.bonuses`)**
   - `normalizeRecordFields` intentionally emits `null` for `members` and `bonuses` when no `ItemID_*` or bonus rows are recorded on a held item set.
   - Widened `members.type` and `bonuses.type` from `"array"` to `["array", "null"]` with explicit descriptions, preserving `items` `$ref` (`ItemSetMember` / `ItemSetBonus`).

## Verification

- **Pre-fix sabotage (`EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_openapi_align.sh`):** exited `1` (`pass_count=5 fail_count=5`), failing on zones `17`/`40`, random/explicit dungeons (`'boss_npc' is a required property`), and random/explicit item sets (`1576`, `1593`: `None is not of type 'array'`).
- **Candidate self-start (`PORT=18605` and `PORT=18650`):** both exited `0` (`SUMMARY pass_count=12 fail_count=0`), confirming `50/50` zones, `140/140` sampled + `6/6` explicit dungeons, `140/140` sampled + `2/2` explicit item sets, `90/90` other record kinds, negative type-preservation checks, and `5/5` JSON payload parity against live `:8123`.
- **Contract & doc-lint gates:** `cd head && go build ./... && go test -count=1 ./internal/surfaces/apiv1/...` exited `0`; `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` exited `0`; `python3 -m json.tool head/internal/surfaces/apiv1/openapi.json >/dev/null` exited `0`.
