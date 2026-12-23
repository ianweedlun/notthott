#!/usr/bin/env python3
"""Generate ask-eval-06.csv (route rows R1-R6) from raw SQL only.

Brief ASK-GRAPHICS-BRIEF.md section 2.2/2.3 + Appendix B: expectations are
regenerated from the pinned client export, never from notthott.ask and never
by hand. R3 is regenerated here: a fewest-legs directed BFS over raw
TaxiPath rows gives the direct path 23 (2->12), not the two-leg 6/250 pair
the brief table sketched -- the brief says to regenerate R3 from TaxiPath.
CRLF, ASCII, no BOM; header is the 27 existing columns plus the 13 view
columns (brief section 2.3).
"""

from __future__ import annotations

import csv
import sqlite3
import sys
from collections import defaultdict, deque
from pathlib import Path

DB = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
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
    finally:
        conn.close()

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
    ]

    with OUT.open("w", newline="", encoding="ascii") as fh:
        writer = csv.DictWriter(fh, fieldnames=HEADER, lineterminator="\r\n")
        writer.writeheader()
        writer.writerows(rows)
    print(f"wrote {OUT} rows={len(rows)} r1={r1} r2={r2} r3={r3} r4={r4}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
