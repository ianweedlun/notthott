# Embeddable tooltips — 2026-12-27

## Read-only source checks

Production loopback GETs to `/api/v1/<record path>` and the corresponding HTML record paths returned HTTP 200 for all nine examples below. The API reported WoW: Forever `1.60.1.71619`, `enUS`. `https://notthott.bot/embed` returned 200. A read-only PostgreSQL query against `statements` corroborated the six names for item, spell, quest (`title`), NPC, object and item set. The unknown dungeon API probe `/api/v1/dungeons/99999999` returned 404.

All responses used `fields` for the field map. Common top-level keys: `availability`, `build`, `exported_at`, `fields`, `gaps`, `hotfix`, `id`, `kind`, `layers`, `missing`, `provenance`. Quest also returned `conflicts`; zone also returned `level_range` (the tooltip uses `fields.level_range`). The item-set envelope returned `kind: item_set`, distinct from the `item-set` attribute token. Deadmines was `partial`, with `zone_id`, `zone_name` and `zone_name_source` in `missing`; the other examples were `available`, with empty `missing` lists.

| Attribute | HTML path | Verified name | Measured keys in `fields` |
| --- | --- | --- | --- |
| `item:19019` | `/items/19019` | Thunderfury, Blessed Blade of the Windseeker | `allowable_class`, `buy_price`, `description`, `icon_id`, `inventory_type`, `item_level`, `name`, `quality_id`, `required_level`, `sell_price`, `sources`, `sources_total` |
| `spell:21992` | `/spells/21992` | Thunderfury | `aura_description`, `cast_time_ms`, `description`, `duration_ms`, `icon_id`, `name`, `range_max_yards`, `range_min_yards`, `subtext`, `taught_by`, `taught_by_total` |
| `quest:5` | `/quests/5` | Jitters' Growling Gut | `chain`, `classes`, `description`, `finishers`, `givers`, `level`, `map_pins`, `min_level`, `objective_text`, `prereq`, `quest_rewards`, `races`, `races_text`, `reputation_rewards`, `side`, `steps`, `title`, `type`, `zone`, `zone_id`, `zone_name`, `zone_name_source` |
| `npc:3` | `/npcs/3` | Flesh Eater | `level`, `level_display`, `locations`, `locations_total`, `name`, `name_conflict`, `npc_quests`, `rare_build`, `rare_commit`, `rare_evidence`, `rare_src`, `rare_status`, `zone`, `zone_id`, `zone_name`, `zone_name_source` |
| `object:31` | `/objects/31` | Old Lion Statue | `locations`, `locations_total`, `name`, `name_conflict`, `quest_ids`, `type`, `zone`, `zone_id`, `zone_name`, `zone_name_source` |
| `item-set:1` | `/item-sets/1` | The Gladiator | `bonuses`, `icon_id`, `members`, `name`, `required_skill`, `required_skill_rank` |
| `dungeon:36` | `/dungeons/36` | Deadmines | `dungeon_zones`, `encounter_count`, `encounters`, `entrance`, `group_finder_activities`, `instance_type`, `instance_type_id`, `loot_sources`, `loot_sources_total`, `max_level_suggestion`, `max_players`, `min_level`, `name`, `zone_id`, `zone_name`, `zone_name_source` |
| `zone:145` | `/zones/145` | Algaz Gate | `area_bit`, `assignment_area_id`, `continent_id`, `faction_group_mask`, `flags_1`, `level_range`, `name`, `parent_area_id`, `parent_uimap_id`, `rare_map_pins`, `region_0`, `region_1`, `region_3`, `region_4`, `state`, `uimap_id`, `uimap_name`, `zone_name` |
| `faction:1` | `/factions/1` | PLAYER, Human | `conflict_quest_count`, `description`, `description_state`, `expansion`, `friendship_rep_id`, `internal_template`, `item_link_rows`, `name`, `paragon_faction_id`, `parent_id`, `renown_faction_id`, `rep_pair_count`, `rep_quest_count`, `reputation_index`, `template_groups`, `template_rows` |

## Candidate browser evidence

`PORT=19212 PORT2=19213 bash scripts/verify_embed_kinds.sh` loads the candidate script from `:19212` on `:19213/external.html`. On the 1440×900 viewport each tooltip was visible, showed the verified name, and linked back to a record on `:19212` that returned HTTP 200. Computed minimum visible tooltip font was 12px for each kind.

| Attribute | Visible facts (spell summarized here; full text in script output) |
| --- | --- |
| `item:19019` | Item Level 80; Requires Level 60 |
| `spell:21992` | Spell description and aura description |
| `quest:5` | Level 20 quest; Speak with Chef Grual.; Zone: Duskwood (ID 10) |
| `npc:3` | Level 24,25; Zone ID 10 (name not resolved) |
| `object:31` | Zone ID 44 (name not resolved) |
| `item-set:1` | Set pieces: 6; Set bonuses: 4 |
| `dungeon:36` | Levels: 17–26; Encounters: 8; missing-fields note |
| `zone:145` | Exploration level: 18; Map: Loch Modan |
| `faction:1` | Internal faction template |

All nine cross-origin hovers also passed at 390×844, with the same names, facts, destinations and 12px minimum. Both cross-origin runs logged zero browser console/page errors for valid records. Escape hid the tooltip, and the unknown dungeon's 404 rendered “Not available in this build.” All nine inline demos worked at both widths. The docs contained the public script URL, no dead example domain, and nine table rows. All 48 unique page links returned 200; independent public GETs to the snippet script and nine record URLs also returned 200.

The page met the 12px font floor at both sizes and had no horizontal document overflow at 390×844. Impeccable `(antipattern, selector)` sets were identical: `[('straggler', 'p.disclaimer.leading-relaxed')]` at 1440×900, and `[]` at 390×844. Full-page `measure_html` returned 375 reading words, 0 map-label words, 67 hidden words, 442 DOM words and 4 closed disclosures. The deployed density file has no `/embed` row, so the script applied the documented universal 800-word reading cap (also pinned by the existing embed test) and zero map-label words, without modifying the budget file.

The verifier exited 0: `SUMMARY pass_count=52 fail_count=0`. Templ generation, `go build ./...`, `go vet ./...`, `go test ./internal/surfaces/embed/...`, `go test ./...` and `test_doc_lint.py` (9 tests) passed. The two new tests failed as expected before implementation (five kinds, placeholder URLs and missing demos), then passed with the candidate.
