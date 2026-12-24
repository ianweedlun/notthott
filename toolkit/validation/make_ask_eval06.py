#!/usr/bin/env python3
"""Generate ask-eval-06.csv (route rows R1-R6, chain rows C1-C6) from raw SQL only.

Brief docs/evidence/ASK-GRAPHICS-BRIEF.md section 2.2/2.3 + Appendix B: expectations are
regenerated from the pinned client export, never from notthott.ask and never
by hand. R3 is regenerated here: a fewest-legs directed BFS over raw
TaxiPath rows gives the direct path 23 (2->12), not the two-leg 6/250 pair
the brief table sketched -- the brief says to regenerate R3 from TaxiPath.
Chain rows C1-C6 are regenerated from the pinned world export
(quest_relations + quests) by the brief's declared edge policy
(decision row 4): mirrored pairs are deduplicated by unordered quest pair;
orientation is corroborated by inverse pairs (next_in_chain <->
pre_quest_single, breadcrumb <-> breadcrumb_for), ties broken toward
next_in_chain forward. CRLF, ASCII, no BOM; header is the 27 existing
columns plus the 13 view columns (brief section 2.3).
"""

from __future__ import annotations

import csv
import sqlite3
import sys
from collections import defaultdict, deque
from pathlib import Path

DB = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
WORLD_DB = "/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite"
OUT = Path(__file__).with_name("ask-eval-06.csv")

HEADER = (
    "query,intent,entity_kind,entity_id,field,expected_status,expected_value,"
    "expected_missing,expected_empty_text,expected_event,expected_candidate_ids,"
    "expected_session_entity,setup,reset,chain,expected_reason,search_term,notes,"
    "expected_suggestion_ids,expected_area_zone_id,expected_area_count,"
    "expected_area_quest_ids,expected_area_level_min,expected_area_level_max,"
    "expected_area_suggestion_zone_ids,expected_area_gap_codes,"
    "expected_area_candidate_zone_ids,expected_view_kind,expected_view_mode,"
    "expected_view_zone_id,expected_view_uimap_id,expected_view_focus_kind,"
    "expected_view_focus_id,expected_view_pin_count,expected_view_path_id,"
    "expected_view_path_points,expected_view_node_count,expected_view_edge_count,"
    "expected_view_gap_codes,expected_view_truncated"
).split(",")


def fewest_legs(conn: sqlite3.Connection, src: int, dst: int) -> list[int]:
    """Directed BFS (fewest legs, then path id) over raw TaxiPath rows."""
    nodes = {row[0] for row in conn.execute("SELECT ID FROM TaxiNodes")}
    adj: dict[int, list[tuple[int, int]]] = defaultdict(list)
    for pid, frm, to in conn.execute(
        "SELECT ID, FromTaxiNode, ToTaxiNode FROM TaxiPath ORDER BY ID"
    ):
        if frm in nodes and to in nodes and frm != to:
            adj[frm].append((to, pid))
    queue: deque[tuple[int, list[int]]] = deque([(src, [])])
    seen = {src}
    while queue:
        node, path = queue.popleft()
        if node == dst:
            return path
        if len(path) >= 4:
            continue
        for nxt, pid in adj[node]:
            if nxt not in seen:
                seen.add(nxt)
                queue.append((nxt, path + [pid]))
    return []


def path_points(conn: sqlite3.Connection, path_id: int) -> int:
    return conn.execute(
        "SELECT COUNT(*) FROM TaxiPathNode WHERE PathID = ?", (path_id,)
    ).fetchone()[0]


# Declared chain edge policy (brief section 1.4 + decision row 4), applied
# here independently from raw quest_relations rows so the eval expectations
# never come from notthott.ask: dedupe by unordered pair; a relation and
# its declared inverse corroborate one orientation (next_in_chain <->
# pre_quest_single both orient prereq -> quest; breadcrumb a->b and
# breadcrumb_for b->a both orient a->b); the orientation corroborated by
# more relation types wins, ties break toward next_in_chain forward, then
# pre_quest_single, then the lexicographically smaller (from, to). Within
# the winning orientation the relation priority is the same order.
# solid = next_in_chain/pre_quest_single; dashed = breadcrumb family.
_REL_PRIORITY = {"next_in_chain": 0, "pre_quest_single": 1,
                 "breadcrumb": 2, "breadcrumb_for": 3}
_STYLE = {"next_in_chain": "solid", "pre_quest_single": "solid",
          "breadcrumb": "dashed", "breadcrumb_for": "dashed"}


def _oriented(rel_type: str, frm: int, to: int) -> tuple[int, int] | None:
    if rel_type in ("next_in_chain", "breadcrumb"):
        return (frm, to)
    if rel_type == "pre_quest_single":  # related quest is the prerequisite
        return (to, frm)
    if rel_type == "breadcrumb_for":  # related quest's breadcrumb is `frm`
        return (to, frm)
    return None  # exclusive_to/in_group_with/etc. are notes, never edges


def deduped_edges(relations: list[tuple[int, str, int]]) -> list[tuple[int, int, str, str]]:
    pairs: dict[tuple[int, int], list[tuple[int, int, str]]] = defaultdict(list)
    for frm, rel, to in relations:
        if frm == to:
            continue
        oriented = _oriented(rel, frm, to)
        if oriented is None:
            continue
        pairs[(min(frm, to), max(frm, to))].append((*oriented, rel))
    edges: list[tuple[int, int, str, str]] = []
    for _pair, candidates in pairs.items():
        by_orientation: dict[tuple[int, int], list[str]] = defaultdict(list)
        for frm, to, rel in candidates:
            by_orientation[(frm, to)].append(rel)

        def score(item):
            (frm, to), rels = item
            distinct = set(rels)
            return (-len(distinct),
                    min(_REL_PRIORITY[r] for r in distinct),
                    (frm, to))

        (frm, to), rels = min(by_orientation.items(), key=score)
        relation = min(set(rels), key=lambda r: _REL_PRIORITY[r])
        edges.append((frm, to, relation, _STYLE[relation]))
    return sorted(edges)


def chain_facts(world: sqlite3.Connection) -> dict:
    relations = [(int(a), b, int(c)) for a, b, c in world.execute(
        "SELECT quest_id, relation_type, related_quest_id FROM quest_relations")]
    quest_ids = {int(r[0]) for r in world.execute("SELECT id FROM quests")}
    edges = [e for e in deduped_edges(relations) if e[0] in quest_ids and e[1] in quest_ids]
    outgoing: dict[int, list[tuple[int, int, str, str]]] = defaultdict(list)
    incoming: dict[int, list[tuple[int, int, str, str]]] = defaultdict(list)
    for edge in edges:
        outgoing[edge[0]].append(edge)
        incoming[edge[1]].append(edge)

    def series_from(start: int) -> list[int]:
        walk = [start]
        seen = {start}
        current = start
        while True:
            nxt = [e[1] for e in outgoing[current] if e[3] == "solid"]
            if len(nxt) != 1 or nxt[0] in seen:
                break
            walk.append(nxt[0])
            seen.add(nxt[0])
            current = nxt[0]
        return walk

    def ancestors_of(focus: int) -> tuple[list[int], list]:
        nodes = {focus}
        chosen = []
        frontier = [focus]
        while frontier:
            following = []
            for node in frontier:
                for edge in incoming[node]:
                    if edge[3] != "solid":
                        continue
                    chosen.append(edge)
                    if edge[0] not in nodes:
                        nodes.add(edge[0])
                        following.append(edge[0])
            frontier = following
        return sorted(nodes), sorted(set(chosen))

    stalvan_titles = [int(r[0]) for r in world.execute(
        "SELECT id FROM quests WHERE title = 'The Legend of Stalvan' ORDER BY id")]
    assert stalvan_titles, "no Stalvan-titled quests in the pinned world export"
    c1_nodes = series_from(stalvan_titles[0])
    c1_edges = [e for e in edges if e[0] in c1_nodes and e[1] in c1_nodes
                and e[3] == "solid"]
    # Anchor asserted in the brief appendix: the walk from 66, linear.
    assert c1_nodes == [66, 67, 68, 69, 70, 72, 74, 75, 78, 79, 80, 97, 98], c1_nodes
    assert len(c1_edges) == 12 and all(e[2] == "next_in_chain" for e in c1_edges), c1_edges

    c2_edges = sorted(outgoing[5])
    c2_nodes = sorted({5} | {e[1] for e in c2_edges})
    assert c2_nodes == [5, 93, 163], c2_nodes
    assert (5, 93, "next_in_chain", "solid") in c2_edges, c2_edges
    assert (5, 163, "breadcrumb", "dashed") in c2_edges, c2_edges

    c3_edges = sorted(incoming[66])
    assert c3_edges == [], c3_edges

    c4_nodes, c4_edges = ancestors_of(93)
    assert c4_nodes == [5, 93] and c4_edges == [(5, 93, "next_in_chain", "solid")], (c4_nodes, c4_edges)

    return {"c1": (c1_nodes, c1_edges), "stalvan_first": stalvan_titles[0],
            "c2": (c2_nodes, c2_edges), "c3": c3_edges,
            "c4": (c4_nodes, c4_edges)}


def _norm_area(name: str | None) -> str:
    text = (name or "").strip().lower()
    return text[4:] if text.startswith("the ") else text


def locate_facts(conn: sqlite3.Connection, world: sqlite3.Connection) -> dict:
    """Raw-SQL anchors for locate rows L1-L8 (brief section 2.2).

    Declared rules duplicated independently here (same pattern as the chain
    dedupe policy above): spawn pins are counted per spawn-key zone whose
    ParentAreaID chain resolves through UiMapAssignment to the view UiMap;
    quest objective targets are the flattened first ids of objective
    positions 0..2 (npc/object/item) that resolve to a drawn NPC/object
    spawn, anything else is the brief's `target_npc_missing` gap; flight
    pins use the zone_map attribution rule (TaxiNodes name suffix resolved
    against AreaTable: exact normalised match, else unique shortest
    word-boundary prefix, continent-filtered, ancestor-chain intersect).
    """
    import json as _json

    def spawns_of(nid: int) -> dict:
        row = world.execute("SELECT spawns FROM npcs WHERE id = ?", (nid,)).fetchone()
        if row is None or not row[0]:
            return {}
        try:
            data = _json.loads(row[0])
        except ValueError:
            return {}
        return data if isinstance(data, dict) else {}

    def resolve_uimap(zone_id: int) -> int | None:
        chain = []
        seen = set()
        cursor = int(zone_id)
        while cursor and cursor not in seen:
            chain.append(cursor)
            seen.add(cursor)
            prow = conn.execute(
                "SELECT ParentAreaID FROM AreaTable WHERE ID = ?", (cursor,)).fetchone()
            cursor = int(prow[0] or 0) if prow else 0
        for area_id in chain:
            found = conn.execute(
                "SELECT UiMapID FROM UiMapAssignment WHERE AreaID = ? ORDER BY ID LIMIT 1",
                (area_id,)).fetchone()
            if found is not None:
                return int(found[0])
        return None

    def pins_in_uimap(nid: int, uimap_id: int) -> int:
        total = 0
        for key, pts in spawns_of(nid).items():
            try:
                zkey = int(key)
            except (TypeError, ValueError):
                continue
            if resolve_uimap(zkey) == uimap_id and isinstance(pts, list):
                total += len(pts)
        return total

    def quest_row(qid: int) -> dict:
        row = world.execute(
            "SELECT id, zone, giver_npcs, finisher_npcs, objectives FROM quests WHERE id = ?",
            (qid,)).fetchone()
        assert row is not None, qid
        return {"id": row[0], "zone": row[1],
                "giver": _json.loads(row[2]) if row[2] else [],
                "finisher": _json.loads(row[3]) if row[3] else [],
                "objectives": _json.loads(row[4]) if row[4] else None}

    def objective_targets(q: dict) -> list[int]:
        targets: list[int] = []
        for group in (q["objectives"] or [])[:3]:
            if not isinstance(group, list):
                continue
            for item in group:
                if isinstance(item, list) and item and isinstance(item[0], int):
                    targets.append(item[0])
        return targets

    def npc_exists(nid: int) -> bool:
        return world.execute(
            "SELECT 1 FROM npcs WHERE id = ?", (nid,)).fetchone() is not None

    # L1: Jitters (288) spawn key 10 -> Duskwood 1431, one pin.
    assert spawns_of(288).get("10") == [[18.38, 56.37]], spawns_of(288)
    assert resolve_uimap(10) == 1431
    # L2: quest 6 in zone 9 (parent 12 -> Elwynn 1429); giver 823 spawns key 12.
    q6 = quest_row(6)
    assert q6["zone"] == 9 and resolve_uimap(9) == 1429 and resolve_uimap(12) == 1429
    assert q6["giver"] == [823] and pins_in_uimap(823, 1429) == 1
    # L3: quest 9 kill scope: giver 233 (1) + target 114 (35) in Westfall 1436.
    q9 = quest_row(9)
    assert q9["zone"] == 40 and resolve_uimap(40) == 1436
    assert q9["giver"] == [233] and pins_in_uimap(233, 1436) == 1
    assert objective_targets(q9) == [114] and pins_in_uimap(114, 1436) == 35
    # L4: quest 5 do scope: giver 288 + finisher 272, objectives NULL.
    q5 = quest_row(5)
    assert q5["objectives"] is None and q5["zone"] == 10
    assert q5["giver"] == [288] and q5["finisher"] == [272]
    assert pins_in_uimap(288, 1431) == 1 and pins_in_uimap(272, 1431) == 1
    # L6: quest 6 kill scope: giver/finisher 823 (1 pin); target 182 unresolved.
    assert objective_targets(q6) == [182] and not npc_exists(182)

    # L5: flight master attribution for zone 44 (Redridge Mountains / 1433).
    areas = conn.execute(
        "SELECT ID, AreaName_lang, ContinentID, ParentAreaID FROM AreaTable").fetchall()

    def area_chain(start: int) -> set[int]:
        chain, seen, cur = set(), set(), int(start)
        while cur and cur not in seen:
            chain.add(cur)
            seen.add(cur)
            prow = conn.execute(
                "SELECT ParentAreaID FROM AreaTable WHERE ID = ?", (cur,)).fetchone()
            cur = int(prow[0] or 0) if prow else 0
        return chain

    def suffix_areas(suffix: str, continent_id) -> set[int] | None:
        target = _norm_area(suffix)
        if not target:
            return None
        exact = [r for r in areas if _norm_area(r[1]) == target]
        cands = exact
        if not cands:
            prefix = [r for r in areas if _norm_area(r[1]).startswith(target + " ")]
            if not prefix:
                return None
            shortest = min(len(_norm_area(r[1])) for r in prefix)
            cands = [r for r in prefix if len(_norm_area(r[1])) == shortest]
            if len({_norm_area(r[1]) for r in cands}) > 1:
                return None
        if continent_id is not None:
            same = [r for r in cands if r[2] == continent_id]
            if same:
                cands = same
        return {int(r[0]) for r in cands}

    flight44 = []
    for nid, name, _x, _y, cont in conn.execute(
            "SELECT ID, Name_lang, Pos_0, Pos_1, ContinentID FROM TaxiNodes ORDER BY ID"):
        if ", " not in (name or ""):
            continue
        attributed = suffix_areas(name.rsplit(", ", 1)[1].strip(), cont)
        if not attributed:
            continue
        chains = set()
        for aid in attributed:
            chains.update(area_chain(aid))
        if chains & area_chain(44):
            flight44.append(int(nid))
    assert flight44 == [5], flight44
    assert resolve_uimap(44) == 1433
    arow = conn.execute(
        "SELECT Region_0, Region_1, Region_3, Region_4 FROM UiMapAssignment "
        "WHERE AreaID = 44 ORDER BY ID LIMIT 1").fetchone()
    trow = conn.execute(
        "SELECT Pos_0, Pos_1 FROM TaxiNodes WHERE ID = 5").fetchone()
    min_x, min_y, max_x, max_y = (float(v) for v in arow)
    pct = ((max_y - float(trow[1])) / (max_y - min_y) * 100.0,
           (max_x - float(trow[0])) / (max_x - min_x) * 100.0)
    assert (round(pct[0], 2), round(pct[1], 2)) == (25.34, 58.99), pct

    # L7: ambiguous "Stormwind": declared pool = NPCs named <frag> or
    # starting "<frag> ", taxi nodes whose name head is <frag>, and pool
    # areas (AreaBit > 0, not prototype) named <frag> or starting "<frag> ".
    frag = "Stormwind"
    pool: list[tuple[str, int]] = []
    for nid, name in world.execute("SELECT id, name FROM npcs ORDER BY id"):
        low = (name or "").casefold()
        if low == frag.casefold() or low.startswith(frag.casefold() + " "):
            pool.append(("npc", int(nid)))
    for nid, name in conn.execute("SELECT ID, Name_lang FROM TaxiNodes ORDER BY ID"):
        if (name or "").split(", ", 1)[0].casefold() == frag.casefold():
            pool.append(("taxi_node", int(nid)))
    for aid, name in conn.execute(
            "SELECT ID, AreaName_lang FROM AreaTable WHERE AreaName_lang IS NOT NULL "
            "AND AreaName_lang != '' AND COALESCE(AreaBit, 0) > 0 "
            "AND (COALESCE(Flags_1, 0) & 128) = 0 ORDER BY ID"):
        low = (name or "").casefold()
        if low == frag.casefold() or low.startswith(frag.casefold() + " "):
            pool.append(("zone", int(aid)))
    assert ("npc", 1423) in pool and ("npc", 68) in pool and ("taxi_node", 2) in pool, pool
    assert len(pool) >= 2

    # L8: explicit NPC id absent from the world layer.
    assert not npc_exists(999999)

    return {
        "l1_pins": pins_in_uimap(288, 1431),
        "l2_pins": pins_in_uimap(823, 1429),
        "l3_pins": pins_in_uimap(233, 1436) + pins_in_uimap(114, 1436),
        "l4_pins": pins_in_uimap(288, 1431) + pins_in_uimap(272, 1431),
        "l5_pins": len(flight44),
        "l6_pins": pins_in_uimap(823, 1429),
        "pool": pool,
    }


def main() -> int:
    conn = sqlite3.connect(f"file:{DB}?mode=ro", uri=True)
    try:
        r1 = fewest_legs(conn, 2, 6)
        r2 = fewest_legs(conn, 6, 2)
        r3 = fewest_legs(conn, 2, 12)
        r4 = fewest_legs(conn, 2, 23)
        assert r1 == [13], r1
        assert r2 == [12], r2
        assert r4 == [], r4
        assert all(
            conn.execute("SELECT Name_lang FROM TaxiNodes WHERE ID = ?", (n,)).fetchone()
            for n in (2, 6, 12, 23)
        )
        pts = {pid: path_points(conn, pid) for pid in (13, 12, 23)}
        assert not conn.execute(
            "SELECT 1 FROM TaxiNodes WHERE Name_lang LIKE '%Nowhereville%'"
        ).fetchone()
        # C5/C6 raw anchors (client item side + world quest side below).
        c5_item = conn.execute(
            "SELECT ID, Display_lang FROM ItemSparse WHERE ID = 934"
        ).fetchone()
        assert c5_item is not None and "Stalvan" in (c5_item[1] or ""), c5_item
    finally:
        conn.close()

    world = sqlite3.connect(f"file:{WORLD_DB}?mode=ro", uri=True)
    try:
        facts = chain_facts(world)
        stalvan_quests = [int(r[0]) for r in world.execute(
            "SELECT id FROM quests WHERE title LIKE '%Stalvan%' ORDER BY id")]
        assert stalvan_quests and stalvan_quests[0] == 66, stalvan_quests
        assert not world.execute(
            "SELECT 1 FROM quests WHERE title LIKE '%Nowhere%'").fetchone()
    finally:
        world.close()

    conn = sqlite3.connect(f"file:{DB}?mode=ro", uri=True)
    world = sqlite3.connect(f"file:{WORLD_DB}?mode=ro", uri=True)
    try:
        locate = locate_facts(conn, world)
    finally:
        conn.close()
        world.close()

    def row(**kw: str) -> dict[str, str]:
        base: dict[str, str] = {name: "" for name in HEADER}
        base.update(kw)
        return base

    gaps_ok = "flight_time_unavailable;cost_is_currency"
    rows = [
        row(
            query="how do I get from Stormwind to Ironforge",
            intent="route_flight",
            expected_status="answered",
            notes=f"SQL: TaxiPath 13 = 2->6 cost 50; TaxiPathNode PathID=13 count={pts[13]}; fewest-legs BFS from raw TaxiPath = [13].",
            expected_view_kind="route",
            expected_view_mode="flight",
            expected_view_uimap_id="1415",
            expected_view_path_id=";".join(str(p) for p in r1),
            expected_view_path_points=str(sum(pts[p] for p in r1)),
            expected_view_gap_codes=gaps_ok,
            expected_view_truncated="0",
        ),
        row(
            query="flight path from Ironforge to Stormwind",
            intent="route_flight",
            expected_status="answered",
            notes=f"SQL: TaxiPath 12 = 6->2 cost 50; TaxiPathNode PathID=12 count={pts[12]}; fewest-legs BFS from raw TaxiPath = [12].",
            expected_view_kind="route",
            expected_view_mode="flight",
            expected_view_uimap_id="1415",
            expected_view_path_id=";".join(str(p) for p in r2),
            expected_view_path_points=str(pts[12]),
            expected_view_gap_codes=gaps_ok,
            expected_view_truncated="0",
        ),
        row(
            query="how do I get from Stormwind to Darkshire",
            intent="route_flight",
            expected_status="answered",
            notes=(
                "SQL: regenerated from TaxiPath: direct path 23 = 2->12 cost 330, "
                f"TaxiPathNode PathID=23 count={pts[23]}; fewest-legs BFS = [23]. "
                "Brief sketched two legs 6/250, but direct path 23 exists in the export."
            ),
            expected_view_kind="route",
            expected_view_mode="flight",
            expected_view_uimap_id="1415",
            expected_view_path_id=";".join(str(p) for p in r3),
            expected_view_path_points=str(pts[23]),
            expected_view_gap_codes=gaps_ok,
            expected_view_truncated="0",
        ),
        row(
            query="how do I get from Stormwind to Orgrimmar",
            intent="route_flight",
            expected_status="not_found",
            expected_reason="route_no_path",
            notes="SQL: TaxiNodes 2 (Stormwind, ContinentID 0) and 23 (Orgrimmar, ContinentID 1); directed BFS <=4 legs from raw TaxiPath reaches no path to 23.",
            expected_view_gap_codes="route_no_path",
        ),
        row(
            query="how do I get from Stormwind to Nowhereville",
            intent="route_flight",
            expected_status="not_found",
            expected_reason="route_place_not_found",
            notes="SQL: no TaxiNodes Name_lang matches Nowhereville in the pinned export.",
            expected_view_gap_codes="route_place_not_found",
        ),
        row(
            query="how do I get from Stormwind",
            intent="route_flight",
            expected_status="clarify",
            expected_reason="route_missing_destination",
            notes="Route intent with a from-place and no to-place: clarify for the destination, never a guess.",
            expected_view_gap_codes="route_missing_destination",
        ),
        # Chain rows C1-C6 (brief section 2.2). `static_relation_layer_only`
        # is asserted on every answered chain view: relations are the static
        # Questie layer, never verified "requires" (brief section 1.4).
        row(
            query="what chain leads to The Legend of Stalvan",
            intent="chain",
            entity_kind="quest", entity_id=str(facts["stalvan_first"]),
            expected_status="answered",
            notes=f"SQL: quest_relations next_in_chain walk from {facts['stalvan_first']} = {';'.join(str(n) for n in facts['c1'][0])} (13 nodes, 12 solid edges); 13 quests share this exact title in the pinned world export.",
            expected_view_kind="chain",
            expected_view_focus_kind="quest",
            expected_view_focus_id=str(facts["stalvan_first"]),
            expected_view_node_count=str(len(facts["c1"][0])),
            expected_view_edge_count=str(len(facts["c1"][1])),
            expected_view_gap_codes="static_relation_layer_only",
            expected_view_truncated="0",
        ),
        row(
            query="what's after quest 5",
            intent="chain",
            entity_kind="quest", entity_id="5",
            expected_status="answered",
            notes="SQL: deduped oriented edges out of 5 = 5->93 next_in_chain (solid), 5->163 breadcrumb (dashed); immediate successors only, 93->240 excluded.",
            expected_view_kind="chain",
            expected_view_focus_kind="quest",
            expected_view_focus_id="5",
            expected_view_node_count=str(len(facts["c2"][0])),
            expected_view_edge_count=str(len(facts["c2"][1])),
            expected_view_gap_codes="static_relation_layer_only",
            expected_view_truncated="0",
        ),
        row(
            query="what comes before quest 66",
            intent="chain",
            entity_kind="quest", entity_id="66",
            expected_status="answered",
            notes="SQL: no oriented edge into 66 in quest_relations (67 pre_quest_single->66 is the mirror of 66 next_in_chain->67 and dedupes to 66->67); 1 node, 0 edges.",
            expected_view_kind="chain",
            expected_view_focus_kind="quest",
            expected_view_focus_id="66",
            expected_view_node_count="1",
            expected_view_edge_count="0",
            expected_view_gap_codes="chain_no_prerequisites;static_relation_layer_only",
            expected_view_truncated="0",
        ),
        row(
            query="what chain leads to quest 93",
            intent="chain",
            entity_kind="quest", entity_id="93",
            expected_status="answered",
            notes="SQL: solid ancestor walk from 93 = 5->93 (163->5 next is deduped away: the 5/163 pair corroborates breadcrumb 5->163); 2 nodes, 1 solid edge.",
            expected_view_kind="chain",
            expected_view_focus_kind="quest",
            expected_view_focus_id="93",
            expected_view_node_count=str(len(facts["c4"][0])),
            expected_view_edge_count=str(len(facts["c4"][1])),
            expected_view_gap_codes="static_relation_layer_only",
            expected_view_truncated="0",
        ),
        row(
            query="what chain leads to Stalvan",
            intent="chain",
            expected_status="ambiguous",
            expected_reason="chain_ambiguous",
            expected_candidate_ids="66;934",
            notes="SQL: substring 'Stalvan' hits quests (lowest id 66, 13 titled quests) and client item 934 'Stalvan's Reaper'; cross-kind ambiguity, view null, no graphic.",
        ),
        row(
            query="what chain leads to Nowhere",
            intent="chain",
            expected_status="not_found",
            expected_reason="quest_not_found",
            notes="SQL: no quest title and no item name contains 'Nowhere' in the pinned exports; view null.",
        ),
        # Locate rows L1-L8 (brief section 2.2, Card D): kind map/mode locate.
        # Pin counts from locate_facts (raw world spawns joined through the
        # client UiMapAssignment parent chain); gaps are the brief's codes.
        row(
            query="where is Jitters",
            intent="map_locate",
            entity_kind="npc", entity_id="288",
            expected_status="answered",
            notes="SQL: npcs 288 spawns key 10 = [[18.38,56.37]] (approx, world:questie); UiMapAssignment 10 -> 1431.",
            expected_view_kind="map",
            expected_view_mode="locate",
            expected_view_zone_id="10",
            expected_view_uimap_id="1431",
            expected_view_focus_kind="npc",
            expected_view_focus_id="288",
            expected_view_pin_count=str(locate["l1_pins"]),
            expected_view_truncated="0",
        ),
        row(
            query="where is the giver of quest 6",
            intent="map_locate",
            entity_kind="quest", entity_id="6",
            expected_status="answered",
            notes="SQL: quests 6 zone 9 (parent 12 -> UiMap 1429); giver_npcs [823]; npcs 823 spawns key 12 = [[48.17,42.94]]; giver-only scope, 1 pin.",
            expected_view_kind="map",
            expected_view_mode="locate",
            expected_view_zone_id="9",
            expected_view_uimap_id="1429",
            expected_view_focus_kind="quest",
            expected_view_focus_id="6",
            expected_view_pin_count=str(locate["l2_pins"]),
            expected_view_truncated="0",
        ),
        row(
            query="what do I kill for quest 9",
            intent="map_locate",
            entity_kind="quest", entity_id="9",
            expected_status="answered",
            notes="SQL: quests 9 zone 40 -> UiMap 1436; giver/finisher 233 (1 spawn); objectives [[[114]]], npcs 114 has 35 spawns under key 40; 36 pins.",
            expected_view_kind="map",
            expected_view_mode="locate",
            expected_view_zone_id="40",
            expected_view_uimap_id="1436",
            expected_view_focus_kind="quest",
            expected_view_focus_id="9",
            expected_view_pin_count=str(locate["l3_pins"]),
            expected_view_truncated="0",
        ),
        row(
            query="what do I do for quest 5",
            intent="map_locate",
            entity_kind="quest", entity_id="5",
            expected_status="answered",
            notes="SQL: quests 5 zone 10 -> UiMap 1431, objectives NULL (quest_objectives_missing); giver 288 (1) + finisher 272 (1) = 2 pins.",
            expected_view_kind="map",
            expected_view_mode="locate",
            expected_view_zone_id="10",
            expected_view_uimap_id="1431",
            expected_view_focus_kind="quest",
            expected_view_focus_id="5",
            expected_view_pin_count=str(locate["l4_pins"]),
            expected_view_gap_codes="quest_objectives_missing",
            expected_view_truncated="0",
        ),
        row(
            query="where is the flight master in Redridge",
            intent="map_locate",
            entity_kind="zone", entity_id="44",
            expected_status="answered",
            notes="SQL: TaxiNodes 5 'Lakeshire, Redridge' attributed to area 44 (Redridge Mountains, UiMap 1433) projects to (25.34,58.99) client precision; exactly 1 attributed node.",
            expected_view_kind="map",
            expected_view_mode="locate",
            expected_view_zone_id="44",
            expected_view_uimap_id="1433",
            expected_view_focus_kind="zone",
            expected_view_focus_id="44",
            expected_view_pin_count=str(locate["l5_pins"]),
            expected_view_truncated="0",
        ),
        row(
            query="what do I kill for quest 6",
            intent="map_locate",
            entity_kind="quest", entity_id="6",
            expected_status="answered",
            notes="SQL: quests 6 giver/finisher 823 (1 pin on UiMap 1429); objectives [null,null,[[182]]] target 182 has no npcs row (target_npc_missing), no pin drawn.",
            expected_view_kind="map",
            expected_view_mode="locate",
            expected_view_zone_id="9",
            expected_view_uimap_id="1429",
            expected_view_focus_kind="quest",
            expected_view_focus_id="6",
            expected_view_pin_count=str(locate["l6_pins"]),
            expected_view_gap_codes="target_npc_missing",
            expected_view_truncated="0",
        ),
        row(
            query="where is Stormwind",
            intent="map_locate",
            expected_status="ambiguous",
            expected_reason="locate_ambiguous",
            expected_candidate_ids=";".join(str(cid) for _kind, cid in locate["pool"]),
            notes="SQL: declared candidate pool (NPCs named/starting 'Stormwind', taxi head 'Stormwind', pool areas) has >=2 entries incl. npc 1423, npc 68, taxi 2; ambiguous, view null, no map picked.",
        ),
        row(
            query="where is NPC 999999",
            intent="map_locate",
            expected_status="not_found",
            expected_reason="npc_not_found",
            notes="SQL: no npcs row id=999999 in the pinned world export; not_found, view null, no graphic.",
        ),
    ]

    with OUT.open("w", newline="", encoding="ascii") as fh:
        writer = csv.DictWriter(fh, fieldnames=HEADER, lineterminator="\r\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"wrote {OUT} rows={len(rows)} r1={r1} r2={r2} r3={r3} r4={r4}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
