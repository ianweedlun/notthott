#!/usr/bin/env python3
"""Build ask-eval-05 (the `area` intent rows) from raw SQL, per the repo rule.

Expected values are read with direct SQL against the pinned client export
(`AreaTable`) and the world-layer export (`quests`), never through
`notthott.ask` or `notthott.schema`: the oracle stays independent of the code
under test. The band rule mirrored here is the documented `area` contract:
a single level N means the band [N-2, N+2]; `levels A-B` means [A, B];
quests match when `quests.level BETWEEN lo AND hi` and `quests.zone = zone`.

Usage:
    python toolkit/validation/make_ask_eval05.py \
        --client-db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
        --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
        --out toolkit/validation/ask-eval-05.csv
"""

from __future__ import annotations

import argparse
import csv
import json
import sqlite3
import sys
from pathlib import Path

FIELDNAMES = [
    "query", "intent", "entity_kind", "entity_id", "field", "expected_status",
    "expected_value", "expected_missing", "expected_empty_text", "expected_event",
    "expected_candidate_ids", "expected_session_entity", "setup", "reset", "chain",
    "expected_reason", "search_term", "notes", "expected_suggestion_ids",
    "expected_area_zone_id", "expected_area_count", "expected_area_quest_ids",
    "expected_area_level_min", "expected_area_level_max",
    "expected_area_suggestion_zone_ids", "expected_area_gap_codes",
    "expected_area_candidate_zone_ids",
]

# Zone-candidate pool in AreaTable: real areas, not prototype overlays.
POOL_SQL = (
    "SELECT ID, AreaName_lang, ZoneName, ContinentID, ParentAreaID, AreaBit, Flags_1 "
    "FROM AreaTable WHERE AreaName_lang IS NOT NULL AND AreaName_lang != '' "
    "AND COALESCE(AreaBit, 0) > 0 AND (COALESCE(Flags_1, 0) & 128) = 0"
)


def _connect(path: str) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def _key(text: str) -> str:
    return "".join(ch for ch in text.lower() if ch.isalnum())


def pool(conn):
    return [dict(r) for r in conn.execute(POOL_SQL)]


def zone_by_name(client, name):
    hits = [r for r in pool(client) if _key(r["AreaName_lang"]) == _key(name) or _key(r["ZoneName"]) == _key(name)]
    return hits


def quest_rows(world, zone, lo=None, hi=None):
    sql = "SELECT id, title, level, objective_text, giver_npcs FROM quests WHERE zone = ?"
    params = [zone]
    if lo is not None:
        sql += " AND level BETWEEN ? AND ?"
        params += [lo, hi]
    sql += " ORDER BY level ASC, id ASC"
    return [dict(r) for r in world.execute(sql, params)]


def gap_codes(rows):
    codes = []
    if any(not r["objective_text"] for r in rows):
        codes.append("objective_text_missing")
    if any(r["giver_npcs"] in (None, "", "[]") for r in rows):
        codes.append("giver_not_recorded")
    # v1/v2 quests carry no side/faction column (checked via PRAGMA in main).
    codes.append("side_not_recorded")
    return codes


def neighbours(client, world, zone, lo, hi):
    """Same continent, top-level zones with quests in band: count DESC, zone ASC."""
    mine = client.execute("SELECT ContinentID FROM AreaTable WHERE ID = ?", (zone,)).fetchone()
    assert mine is not None
    continent = mine["ContinentID"]
    counts = {}
    for r in world.execute(
        "SELECT zone, COUNT(*) AS n FROM quests WHERE level BETWEEN ? AND ? GROUP BY zone", (lo, hi)
    ):
        counts[r["zone"]] = r["n"]
    out = []
    for r in pool(client):
        if r["ID"] == zone or r["ParentAreaID"] != 0 or r["ContinentID"] != continent:
            continue
        if counts.get(r["ID"]):
            out.append((r["ID"], counts[r["ID"]]))
    out.sort(key=lambda item: (-item[1], item[0]))
    return [zone_id for zone_id, _n in out[:2]]


def _row(**kw):
    row = {name: "" for name in FIELDNAMES}
    row.update({k: str(v) for k, v in kw.items() if v is not None})
    return row


def build(client, world):
    rows = []
    quest_cols = {r[1] for r in world.execute("PRAGMA table_info(quests)")}
    assert "side" not in quest_cols and "faction" not in quest_cols, "side column appeared; regenerate gap expectations"

    # 1. zone + single level (band 24 +/- 2)
    redridge = zone_by_name(client, "Redridge Mountains")
    assert [r["ID"] for r in redridge] == [44], redridge
    band = quest_rows(world, 44, 22, 26)
    rows.append(_row(
        query="What can I do at level 24 in Redridge Mountains?", intent="area",
        entity_kind="area", expected_status="answered",
        expected_area_zone_id=44, expected_area_count=len(band),
        expected_area_quest_ids=";".join(str(r["id"]) for r in band),
        expected_area_level_min=22, expected_area_level_max=26,
        expected_area_gap_codes=";".join(gap_codes(band)),
        notes="SQL: SELECT ... FROM quests WHERE zone=44 AND level BETWEEN 22 AND 26 ORDER BY level,id (world v2); zone 44 from AreaTable exact-name pool.",
    ))
    # 2. zone only
    all_redridge = quest_rows(world, 44)
    rows.append(_row(
        query="What quests are in Redridge Mountains?", intent="area",
        entity_kind="area", expected_status="answered",
        expected_area_zone_id=44, expected_area_count=len(all_redridge),
        expected_area_quest_ids=";".join(str(r["id"]) for r in all_redridge),
        expected_area_gap_codes=";".join(gap_codes(all_redridge)),
        notes="SQL: SELECT ... FROM quests WHERE zone=44 ORDER BY level,id; no level band (min/max null).",
    ))
    # 3. unknown zone
    assert zone_by_name(client, "Atlantis") == []
    assert not [r for r in pool(client) if _key("Atlantis") in _key(r["AreaName_lang"])]
    rows.append(_row(
        query="What quests are in Atlantis at level 20?", intent="area",
        entity_kind="area", expected_status="not_found", expected_reason="area_zone_not_found",
        expected_area_count=0, expected_area_level_min=18, expected_area_level_max=22,
        notes="SQL: AreaTable candidate pool has no exact/substring match for 'Atlantis'; honest not_found, never a guessed zone.",
    ))
    # 4. level out of range
    rows.append(_row(
        query="What quests are in Redridge Mountains at level 99?", intent="area",
        entity_kind="area", expected_status="clarify", expected_reason="area_level_out_of_range",
        notes="Level 99 is outside the valid 1-60 player band; explicit clarify, no substitution.",
    ))
    # 5. ambiguous zone name (Westfall: two pool rows share the exact name)
    westfall = zone_by_name(client, "Westfall")
    assert sorted(r["ID"] for r in westfall) == [40, 206], westfall
    rows.append(_row(
        query="What quests are in Westfall at level 15?", intent="area",
        entity_kind="area", expected_status="ambiguous", expected_reason="area_zone_ambiguous",
        expected_area_level_min=13, expected_area_level_max=17,
        expected_area_candidate_zone_ids=";".join(str(r["ID"]) for r in sorted(westfall, key=lambda r: r["ID"])),
        notes="SQL: AreaTable pool rows named 'Westfall' are IDs 40 and 206; ambiguous, never picked by preference (use zone 40).",
    ))
    # 6. uncued "what's in Redridge" (substring, unique quest-bearing zone)
    quest_zones = {r[0] for r in world.execute("SELECT DISTINCT zone FROM quests")}
    substring = [r for r in pool(client) if _key("Redridge") in _key(r["AreaName_lang"]) and r["ID"] in quest_zones]
    assert [r["ID"] for r in substring] == [44], substring
    rows.append(_row(
        query="What's in Redridge?", intent="area",
        entity_kind="area", expected_status="answered",
        expected_area_zone_id=44, expected_area_count=len(all_redridge),
        expected_area_quest_ids=";".join(str(r["id"]) for r in all_redridge),
        expected_area_gap_codes=";".join(gap_codes(all_redridge)),
        notes="Uncued substring: pool names containing 'Redridge' with quests in the world layer resolve to zone 44 only (SQL verified).",
    ))
    # 7. zone by ID + explicit range
    ranged = quest_rows(world, 44, 20, 25)
    rows.append(_row(
        query="What quests are in zone 44 at levels 20-25?", intent="area",
        entity_kind="area", expected_status="answered",
        expected_area_zone_id=44, expected_area_count=len(ranged),
        expected_area_quest_ids=";".join(str(r["id"]) for r in ranged),
        expected_area_level_min=20, expected_area_level_max=25,
        expected_area_gap_codes=";".join(gap_codes(ranged)),
        notes="SQL: SELECT ... FROM quests WHERE zone=44 AND level BETWEEN 20 AND 25 ORDER BY level,id.",
    ))
    # 8. honest zero + neighbour suggestions
    assert quest_rows(world, 44, 58, 62) == []
    sugg = neighbours(client, world, 44, 58, 62)
    assert len(sugg) == 2, sugg
    rows.append(_row(
        query="What can I do at level 60 in Redridge Mountains?", intent="area",
        entity_kind="area", expected_status="not_found", expected_reason="area_no_matches",
        expected_area_zone_id=44, expected_area_count=0,
        expected_area_level_min=58, expected_area_level_max=62,
        expected_area_suggestion_zone_ids=";".join(str(s) for s in sugg),
        notes="SQL: zone 44 has no quests at levels 58-62; suggestions are same-continent (ContinentID=0) top-level zones with quests in band, count DESC then zone ASC, limit 2.",
    ))
    # 9. honest gaps: null objective_text and no giver inside the band
    badlands = quest_rows(world, 3, 46, 50)
    assert any(not r["objective_text"] for r in badlands)
    assert any(r["giver_npcs"] in (None, "", "[]") for r in badlands)
    rows.append(_row(
        query="What quests are in Badlands at levels 46-50?", intent="area",
        entity_kind="area", expected_status="answered",
        expected_area_zone_id=3, expected_area_count=len(badlands),
        expected_area_quest_ids=";".join(str(r["id"]) for r in badlands),
        expected_area_level_min=46, expected_area_level_max=50,
        expected_area_gap_codes=";".join(gap_codes(badlands)),
        notes="SQL: SELECT ... FROM quests WHERE zone=3 AND level BETWEEN 46 AND 50; band contains a NULL objective_text and an empty giver_npcs, both reported as gaps.",
    ))
    # 10-12. existing-intent regression pairs (values re-read by raw SQL)
    item = client.execute("SELECT ID, Display_lang, ItemLevel FROM ItemSparse WHERE ID = 2189").fetchone()
    assert item is not None and item["ItemLevel"] == 100
    rows.append(_row(
        query="What is the item level of item 2189?", intent="item.fact", entity_kind="item",
        entity_id=2189, field="item_level", expected_status="answered", expected_value=100,
        notes="Regression: raw SQL ItemSparse.ItemLevel for item 2189.",
    ))
    spell = client.execute(
        "SELECT s.Description_lang FROM Spell s WHERE s.ID = 56"
    ).fetchone()
    assert spell is not None and spell["Description_lang"] == "Stuns target for $d."
    rows.append(_row(
        query="What does spell 56 do?", intent="spell.fact", entity_kind="spell",
        entity_id=56, field="description", expected_status="answered",
        expected_value="Stuns target for $d.",
        notes="Regression: raw SQL Spell.Description_lang for spell 56.",
    ))
    for ident, name in ((39, None), (44, None)):
        assert client.execute("SELECT ID FROM Item WHERE ID = ?", (ident,)).fetchone() is not None
    rows.append(_row(
        query="Compare item 39 and item 44.", intent="compare.items", entity_kind="item",
        entity_id="39;44", expected_status="answered",
        notes="Regression pair: both item IDs exist in the pinned export (raw SQL).",
    ))
    return rows


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client-db", required=True)
    parser.add_argument("--world-db", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()
    client, world = _connect(args.client_db), _connect(args.world_db)
    try:
        rows = build(client, world)
    finally:
        client.close(); world.close()
    assert len(rows) == 12, f"expected 12 rows, got {len(rows)}"
    out = Path(args.out)
    with out.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.DictWriter(handle, fieldnames=FIELDNAMES, lineterminator="\r\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"wrote {len(rows)} rows to {out}")
    for row in rows:
        print(f"  {row['expected_status']:10} {row['intent']:14} {row['query']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
