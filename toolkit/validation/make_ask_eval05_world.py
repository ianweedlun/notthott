#!/usr/bin/env python3
"""Append the quest/NPC/object (`*.fact`) rows to ask-eval-05.csv from raw SQL.

Eval-first (ask scope v3, PAGES.md 6.2 #1 / 7 #8): these rows are written
BEFORE the world intents exist in `notthott.ask`. Expectations come from
direct SQL against the pinned client export + world layer, never through
`notthott.ask`/`notthott.schema`: the oracle stays independent of the code
under test. The file's original 12 `area`/regression rows stay byte-identical;
new rows are only appended (CRLF endings preserved). Re-running refuses to
append a second copy.

Field contract mirrored here (documented in make notes per row):
- quest.fact explicit kind cue (`quest <name|id>`), npc.fact (`npc ...`),
  object.fact (`object ...`); no cue -> no world intent (item/spell default).
- Default quest fields: title, level, zone_name, objective_text, givers,
  finishers. A specific field cue (level/zone/objectives/giver/finisher/
  related) selects only that field. NPC/object defaults analogous.
- A typo'd world name is NOT auto-resolved: `not_found` with up to 3
  deterministic suggestions (bounded edit distance 2 / unique-name substring),
  kind-aware, never committing a session. Multiple literal substring hits are
  `ambiguous` with linked candidates. Two different world kind cues in one
  query clarify (`kind_ambiguous`).

Usage:
    python toolkit/validation/make_ask_eval05_world.py \
        --client-db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
        --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
        --out toolkit/validation/ask-eval-05.csv
"""

from __future__ import annotations

import argparse
import csv
import json
import sqlite3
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


def _connect(path: str) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def _row(**overrides) -> dict[str, str]:
    row = {name: "" for name in FIELDNAMES}
    row.update(overrides)
    return row


def build_rows(client: sqlite3.Connection, world: sqlite3.Connection) -> list[dict[str, str]]:
    def quest(qid: int):
        return world.execute("SELECT * FROM quests WHERE id = ?", (qid,)).fetchone()

    def npc(nid: int):
        return world.execute("SELECT * FROM npcs WHERE id = ?", (nid,)).fetchone()

    def obj(oid: int):
        return world.execute("SELECT * FROM objects WHERE id = ?", (oid,)).fetchone()

    q5, q247 = quest(5), quest(247)
    assert q5 is not None and q247 is not None
    assert world.execute("SELECT 1 FROM quests WHERE id = 1").fetchone() is None
    assert client.execute("SELECT 1 FROM QuestV2 WHERE ID = 1").fetchone() is not None
    assert q247["objective_text"] is None, "quest 247 must be the no-objective fixture"
    n288, n3 = npc(288), npc(3)
    o31, o3265 = obj(31), obj(3265)
    assert o3265["name"] == "", "object 3265 must be the empty-name fixture"

    def zone_name(zone_id):
        if zone_id is None or zone_id == 0:
            return None
        if zone_id > 0:
            r = client.execute(
                "SELECT AreaName_lang FROM AreaTable WHERE ID = ?", (zone_id,)
            ).fetchone()
            return r["AreaName_lang"] if r else None
        r = client.execute(
            "SELECT SortName_lang FROM QuestSort WHERE ID = ?", (abs(zone_id),)
        ).fetchone()
        return r["SortName_lang"] if r else None

    tome_ids = ";".join(
        str(r["id"]) for r in world.execute(
            "SELECT id FROM quests WHERE title LIKE ? ORDER BY id",
            ("%The Tome of Divinity%",),
        )
    )
    assert tome_ids, "ambiguous-quest fixture needs substring hits"

    thunderfury = ";".join(
        f"item:{r['ID']}" for r in client.execute(
            "SELECT i.ID FROM Item i JOIN ItemSparse s ON s.ID = i.ID "
            "WHERE s.Display_lang LIKE ? AND s.Display_lang NOT LIKE '%DEPRECATED%' ORDER BY i.ID",
            ("%Thunderfury%",),
        )
    )

    session_item25 = json.dumps({
        "version": 1,
        "entity": {"kind": "item", "id": 25, "name": "Worn Shortsword"},
        "intent": "item.fact", "fields": ["item_level"], "compare_pair": None,
        "last_entity_id": 25, "last_query": "setup", "turns": 1,
        "clarifications": 0, "history": [],
    })

    rows = [
        _row(query=f"Tell me about quest {q5['title']}.", intent="quest.fact",
             entity_kind="quest", entity_id="5", field="title", expected_status="answered",
             expected_value=q5["title"], reset="1", chain="1",
             notes="SQL: quests id=5 title/level/zone/objective/givers/finishers all present; default fields answered, none missing."),
        _row(query="What about its objectives?", intent="quest.fact",
             entity_kind="quest", entity_id="5", field="objective_text",
             expected_status="answered", expected_value=q5["objective_text"], chain="1",
             expected_session_entity="5",
             notes="Follow-up reuses the committed quest entity; objectives cue selects objective_text only."),
        _row(query="What is the level of quest 5?", intent="quest.fact",
             entity_kind="quest", entity_id="5", field="level", expected_status="answered",
             expected_value=str(q5["level"]),
             notes="SQL: quests.level for id=5, resolved by explicit ID cue."),
        _row(query=f"What zone is object {o31['name']} in?", intent="object.fact",
             entity_kind="object", entity_id="31", field="zone_name", expected_status="answered",
             expected_value=zone_name(o31["zone"]),
             notes="SQL: objects id=31 zone -> client AreaTable name; resolved by name after the object cue."),
        _row(query="Tell me about quest 247.", intent="quest.fact",
             entity_kind="quest", entity_id="247", field="title", expected_status="partial",
             expected_value=q247["title"], expected_missing="objective_text",
             notes="SQL: quests id=247 objective_text IS NULL (648 of 4244 quests lack objective text); honest partial, title still answered."),
        _row(query="What are the objectives of quest 247?", intent="quest.fact",
             entity_kind="quest", entity_id="247", field="objective_text",
             expected_status="partial", expected_missing="objective_text",
             notes="Objectives-only cue on quest 247: explicit gap, never invented text."),
        _row(query="Tell me about quest 1.", intent="quest.fact",
             entity_kind="quest", entity_id="1", field="title", expected_status="partial",
             expected_missing="title;level;zone_name;objective_text;givers;finishers",
             notes="SQL: no world quests row for id=1 but client QuestV2 has it: client-only explicit gap (world_row_missing), every default field missing."),
        _row(query="Tell me about NPC 288.", intent="npc.fact",
             entity_kind="npc", entity_id="288", field="name", expected_status="answered",
             expected_value=n288["name"],
             notes="SQL: npcs id=288 name/level/zone present, gives/finishes derived present."),
        _row(query="What level is NPC Jitters?", intent="npc.fact",
             entity_kind="npc", entity_id="288", field="level", expected_status="answered",
             expected_value=str(n288["level"]),
             notes="SQL: npcs.level is TEXT ('25') for id=288 (name Jitters), resolved by name after the npc cue."),
        _row(query="Tell me about NPC 3.", intent="npc.fact",
             entity_kind="npc", entity_id="3", field="name", expected_status="answered",
             expected_value=n3["name"],
             notes="SQL: npcs id=3 Flesh Eater; gives/finishes quests derive to empty lists (present values, not missing)."),
        _row(query="Tell me about object 31.", intent="object.fact",
             entity_kind="object", entity_id="31", field="name", expected_status="answered",
             expected_value=o31["name"],
             notes="SQL: objects id=31 Old Lion Statue, zone 44, linked quests [94,248,249]."),
        _row(query="Tell me about object 3265.", intent="object.fact",
             entity_kind="object", entity_id="3265", field="zone_id", expected_status="partial",
             expected_value=str(o3265["zone"]), expected_missing="zone_name",
             expected_empty_text="name",
             notes="SQL: objects id=3265 name='' (present-empty, never missing), zone=0 so zone_name unresolved: partial with explicit gap."),
        _row(query="Tell me about quest The Tome of Divinity.", intent="quest.fact",
             entity_kind="quest", field="title", expected_status="ambiguous",
             expected_candidate_ids=tome_ids,
             notes="SQL: quests.title substring hits for 'The Tome of Divinity'; ambiguous, candidates linked, never picked by preference."),
        _row(query="Tell me about quest Jitters' Growling Gutt.", intent="quest.fact",
             entity_kind="quest", expected_status="not_found", expected_reason="quest_not_found",
             expected_suggestion_ids="quest:5",
             notes="Typo near-miss (edit distance 1 from quest 5 title): not_found + deterministic quest suggestion only; a typo never auto-resolves a world entity."),
        _row(query="Tell me about NPC Jitterz.", intent="npc.fact",
             entity_kind="npc", expected_status="not_found", expected_reason="npc_not_found",
             expected_suggestion_ids="npc:288",
             notes="Typo near-miss (edit distance 1 from NPC 288 Jitters): kind-aware npc suggestion only."),
        _row(query="Tell me about quest Zzyth's Renderpod.", intent="quest.fact",
             entity_kind="quest", expected_status="not_found", expected_reason="quest_not_found",
             notes="Unknown quest name: no literal hit and nothing within edit budget 2, so not_found with NO suggestion."),
        _row(query="Tell me about quest Jitters' Growling Gutt.", intent="quest.fact",
             entity_kind="quest", expected_status="not_found", expected_reason="quest_not_found",
             expected_suggestion_ids="quest:5", setup=session_item25, expected_session_entity="25",
             notes="Suggestions never commit a session: the pre-existing item-25 session entity survives a quest miss+suggestion."),
        _row(query="Tell me about quest NPC 288.", intent="unknown",
             expected_status="clarify", expected_reason="kind_ambiguous",
             notes="Two different world kind cues (quest + npc) with no reported kind: clarify, never guess which kind was meant."),
        _row(query="how do I get Thunderfury?", intent="item.fact",
             expected_status="not_found", expected_suggestion_ids=thunderfury,
             notes="Regression anchor: an uncued natural-get miss still returns item suggestions (non-DEPRECATED Thunderfury rows), never a world kind."),
    ]
    return rows


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client-db", required=True)
    parser.add_argument("--world-db", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()

    out_path = Path(args.out)
    existing = out_path.read_bytes() if out_path.exists() else b""
    marker = b"Jitters' Growling Gutt"
    if marker in existing:
        print(f"refusing to append twice: {out_path} already carries the world rows")
        return 2

    client = _connect(args.client_db)
    world = _connect(args.world_db)
    try:
        rows = build_rows(client, world)
    finally:
        client.close(); world.close()

    import io
    buf = io.StringIO(newline="")
    writer = csv.DictWriter(buf, fieldnames=FIELDNAMES, lineterminator="\r\n")
    if not existing:
        writer.writeheader()
    for row in rows:
        writer.writerow(row)
    payload = buf.getvalue().encode("utf-8")
    if existing and not existing.endswith(b"\r\n"):
        payload = b"\r\n" + payload
    with out_path.open("ab") as fh:
        fh.write(payload)
    print(f"appended {len(rows)} rows to {out_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
