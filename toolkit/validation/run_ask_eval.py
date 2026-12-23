#!/usr/bin/env python3
"""Run the ask-engine eval against a private SQLite export.

Each row is one deterministic turn. Rows with `chain=1` inherit the previous
row's returned session; `reset=1` starts a fresh session; `setup` injects an
explicit session JSON. A correction or follow-up must update the session, never
the export or an expected CSV.

The runner also runs the capped search endpoint on the same query strings and
records whether search can find the expected entity/entities, so the report can
compare task success, turns, and latency like-for-like.

Exit codes: 0 clean, 1 unaccepted eval/search findings, 2 usage/DB error.
"""

from __future__ import annotations

import argparse
import csv
import json
import re
import sqlite3
import sys
import time
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import ask, schema  # noqa: E402
from notthott.server import _search_rows  # noqa: E402

FIELDNAMES = [
    "query",
    "intent",
    "entity_kind",
    "entity_id",
    "field",
    "expected_status",
    "expected_value",
    "expected_missing",
    "expected_empty_text",
    "expected_event",
    "expected_candidate_ids",
    "expected_session_entity",
    "setup",
    "reset",
    "chain",
    "expected_reason",
    "search_term",
    "notes",
    "expected_suggestion_ids",
    "expected_area_zone_id",
    "expected_area_count",
    "expected_area_quest_ids",
    "expected_area_level_min",
    "expected_area_level_max",
    "expected_area_suggestion_zone_ids",
    "expected_area_gap_codes",
    "expected_area_candidate_zone_ids",
    # Typed-view columns (ask-eval-06+, brief §2.1). FIELDNAMES is a
    # projection: a column not listed here is silently dropped per row.
    "expected_view_kind",
    "expected_view_mode",
    "expected_view_zone_id",
    "expected_view_uimap_id",
    "expected_view_focus_kind",
    "expected_view_focus_id",
    "expected_view_pin_count",
    "expected_view_path_id",
    "expected_view_path_points",
    "expected_view_node_count",
    "expected_view_edge_count",
    "expected_view_gap_codes",
    "expected_view_truncated",
    # npc.rare list assertions (ask-eval-07+, RARE-LAYER-BRIEF §7.2).
    "expected_rare_ids",
    "expected_rare_listed",
    "expected_rare_drawn",
    "expected_rare_no_spawn",
]

PARSE_FAIL_REASONS = {
    "entity_not_parsed",
    "compare_entities_not_parsed",
    "session_entity_missing",
}
DEFERRED_REASONS = {
    "mixed_entity_types_not_supported",
}


def _ids(value: str) -> list[int]:
    return [int(part.strip()) for part in (value or "").split(";") if part.strip()]


def _actual_ids(result: dict) -> list[int]:
    entity = result.get("entity")
    if isinstance(entity, dict) and "id" in entity:
        return [int(entity["id"])]
    entities = result.get("entities")
    if isinstance(entities, list):
        return [int(entity["id"]) for entity in entities if "id" in entity]
    return []


def _actual_fields(result: dict) -> dict:
    fields = result.get("fields")
    if isinstance(fields, dict):
        return fields
    comparison = result.get("comparison")
    if isinstance(comparison, list) and comparison:
        return comparison[0]
    rank_rows = (result.get("rank") or {}).get("rows") or []
    if rank_rows:
        return rank_rows[0]
    return {}


def _actual_candidates(result: dict) -> list[int]:
    return [int(c["id"]) for c in (result.get("candidates") or []) if "id" in c]


def _check_row(row: dict, result: dict, check_suggestions: bool = False, check_area: bool = False, check_view: bool = False, check_rare: bool = False) -> list[str]:
    failures: list[str] = []
    if row["expected_status"] != result["status"]:
        failures.append(f"status: expected {row['expected_status']}, got {result['status']}")

    expected_intent = row.get("intent", "")
    if expected_intent and expected_intent != result.get("intent"):
        failures.append(f"intent: expected {expected_intent}, got {result.get('intent')}")

    expected_ids = _ids(row.get("entity_id", ""))
    if expected_ids and result["status"] != "not_found":
        actual_ids = _actual_ids(result)
        if actual_ids != expected_ids:
            failures.append(f"entity ids: expected {expected_ids}, got {actual_ids}")
    elif row["expected_status"] == "ambiguous":
        expected_candidates = _ids(row.get("expected_candidate_ids", ""))
        actual_candidates = _actual_candidates(result)
        if expected_candidates and sorted(actual_candidates) != sorted(expected_candidates):
            failures.append(
                f"candidate ids: expected {sorted(expected_candidates)}, got {sorted(actual_candidates)}"
            )

    expected_missing = [part.strip() for part in (row.get("expected_missing") or "").split(";") if part.strip()]
    missing = result.get("missing") or []
    if expected_missing:
        if set(expected_missing) != set(missing):
            failures.append(f"missing: expected {expected_missing}, got {missing}")
    elif result["status"] == "answered" and missing:
        failures.append(f"missing: expected none, got {missing}")

    expected_empty = [part.strip() for part in (row.get("expected_empty_text") or "").split(";") if part.strip()]
    if expected_empty:
        actual_empty = result.get("empty_text") or []
        if set(expected_empty) != set(actual_empty):
            failures.append(f"empty_text: expected {sorted(expected_empty)}, got {sorted(actual_empty)}")

    expected_value = (row.get("expected_value") or "").strip()
    if expected_value:
        actual = _actual_fields(result).get(row.get("field", ""))
        if str(actual) != expected_value:
            failures.append(f"value for {row.get('field')}: expected {expected_value!r}, got {actual!r}")

    expected_event = (row.get("expected_event") or "").strip()
    if expected_event and result.get("session_event") != expected_event:
        failures.append(f"session_event: expected {expected_event}, got {result.get('session_event')}")

    expected_reason = (row.get("expected_reason") or "").strip()
    if expected_reason and result.get("reason") != expected_reason:
        failures.append(f"reason: expected {expected_reason!r}, got {result.get('reason')!r}")

    expected_session_entity = (row.get("expected_session_entity") or "").strip()
    if expected_session_entity:
        actual_session_entity = ((result.get("session") or {}).get("entity") or {}).get("id")
        if actual_session_entity is None or int(actual_session_entity) != int(expected_session_entity):
            failures.append(
                f"session entity: expected {expected_session_entity}, got {actual_session_entity}"
            )


    # Typed `area` view (ask-eval-05+): checked only when the template carries
    # the columns, so run-02/03/04 keep their exact original checks. An empty
    # expectation means "none/null" for the list/id fields.
    if check_area and (not isinstance(result.get("view"), dict) or result["view"].get("kind") in (None, "area")):
        view = result.get("view") if isinstance(result.get("view"), dict) else {}
        zone = view.get("zone") if isinstance(view.get("zone"), dict) else None
        def _expect_id_list(column, actual):
            expected = [part.strip() for part in (row.get(column) or "").split(";") if part.strip()]
            if [str(a) for a in actual] != expected:
                failures.append(f"{column}: expected {expected}, got {[str(a) for a in actual]}")
        expected_zone = (row.get("expected_area_zone_id") or "").strip()
        actual_zone = "" if zone is None else str(zone.get("id"))
        if actual_zone != expected_zone:
            failures.append(f"area zone id: expected {expected_zone!r}, got {actual_zone!r}")
        expected_count = (row.get("expected_area_count") or "").strip()
        actual_count = view.get("total_matching")
        if expected_count:
            if actual_count is None or int(actual_count) != int(expected_count):
                failures.append(f"area count: expected {expected_count}, got {actual_count}")
        elif actual_count is not None and result.get("intent") == "area":
            failures.append(f"area count: expected none, got {actual_count}")
        _expect_id_list("expected_area_quest_ids", [r.get("id") for r in (view.get("rows") or []) if isinstance(r, dict)])
        filters = view.get("filters") or {}
        for column, key in (("expected_area_level_min", "level_min"), ("expected_area_level_max", "level_max")):
            expected = (row.get(column) or "").strip()
            actual = filters.get(key)
            if expected:
                if actual is None or int(actual) != int(expected):
                    failures.append(f"{column}: expected {expected}, got {actual}")
            elif actual is not None:
                failures.append(f"{column}: expected none, got {actual}")
        _expect_id_list("expected_area_suggestion_zone_ids",
                        [sg.get("zone_id") for sg in (view.get("suggestions") or []) if isinstance(sg, dict)])
        _expect_id_list("expected_area_gap_codes",
                        [g.get("code") for g in (view.get("gaps") or []) if isinstance(g, dict)])
        _expect_id_list("expected_area_candidate_zone_ids",
                        [cand.get("id") for cand in (view.get("zone_candidates") or []) if isinstance(cand, dict)])
    # Typed view envelope (ask-eval-06+, brief §2.1): checked only when the
    # template carries the columns. An empty expected_view_kind asserts
    # `view is None`. Counts assert only when their column is non-empty;
    # gap codes always assert (ordered; empty means no gaps). No prose.
    if check_view:
        view = result.get("view") if isinstance(result.get("view"), dict) else None
        expected_kind = (row.get("expected_view_kind") or "").strip()
        if not expected_kind:
            if view is not None:
                failures.append(
                    f"view: expected null, got kind={view.get('kind')!r}"
                )
        elif view is None:
            failures.append(f"view kind: expected {expected_kind!r}, got null")
        else:
            def _expect_str(column, actual):
                expected = (row.get(column) or "").strip()
                actual_s = "" if actual is None else str(actual)
                if actual_s != expected:
                    failures.append(f"{column}: expected {expected!r}, got {actual_s!r}")

            def _expect_count(column, actual):
                expected = (row.get(column) or "").strip()
                if expected and (actual is None or int(actual) != int(expected)):
                    failures.append(f"{column}: expected {expected}, got {actual}")

            _expect_str("expected_view_kind", view.get("kind"))
            _expect_str("expected_view_mode", view.get("mode"))
            zone = view.get("zone") if isinstance(view.get("zone"), dict) else {}
            _expect_str("expected_view_zone_id", zone.get("id"))
            uimap = view.get("uimap") if isinstance(view.get("uimap"), dict) else {}
            _expect_str(
                "expected_view_uimap_id",
                view.get("uimap_id", zone.get("uimap_id", uimap.get("id"))),
            )
            focus = view.get("focus") if isinstance(view.get("focus"), dict) else {}
            focus_entity = focus.get("entity") if isinstance(focus.get("entity"), dict) else focus
            if not isinstance(focus_entity, dict):
                focus_entity = {}
            focus_quest = view.get("focus_quest") if isinstance(view.get("focus_quest"), dict) else {}
            if focus_quest.get("id") is not None and not focus_entity.get("id"):
                focus_entity = {"kind": "quest", "id": focus_quest["id"]}
            _expect_str("expected_view_focus_kind", focus_entity.get("kind"))
            _expect_str("expected_view_focus_id", focus_entity.get("id"))
            layers = [lay for lay in (view.get("layers") or []) if isinstance(lay, dict)]
            if layers:
                pin_count = sum(len(lay.get("points") or []) for lay in layers)
            else:
                pin_count = sum(
                    1 for r in (view.get("rows") or [])
                    if isinstance(r, dict) and "x" in r and "y" in r
                )
            _expect_count("expected_view_pin_count", pin_count)
            legs = [leg for leg in (view.get("legs") or []) if isinstance(leg, dict)]
            expected_paths = [
                part.strip()
                for part in (row.get("expected_view_path_id") or "").split(";")
                if part.strip()
            ]
            if expected_paths:
                actual_paths = [str(leg.get("path_id")) for leg in legs]
                if actual_paths != expected_paths:
                    failures.append(
                        f"expected_view_path_id: expected {expected_paths}, got {actual_paths}"
                    )
            _expect_count(
                "expected_view_path_points",
                sum(len(leg.get("points") or []) for leg in legs) if legs else None,
            )
            if isinstance(view.get("nodes"), list):
                node_count = len(view["nodes"])
            elif view.get("kind") == "chain":
                node_count = len(view.get("rows") or [])
            else:
                node_count = None
            _expect_count("expected_view_node_count", node_count)
            _expect_count(
                "expected_view_edge_count",
                len(view["edges"]) if isinstance(view.get("edges"), list) else None,
            )
            expected_gaps = [
                part.strip()
                for part in (row.get("expected_view_gap_codes") or "").split(";")
                if part.strip()
            ]
            actual_gaps = [
                str(g.get("code"))
                for g in (view.get("gaps") or [])
                if isinstance(g, dict)
            ]
            if actual_gaps != expected_gaps:
                failures.append(
                    f"expected_view_gap_codes: expected {expected_gaps}, got {actual_gaps}"
                )
            expected_trunc = (row.get("expected_view_truncated") or "").strip().lower()
            if expected_trunc:
                want = expected_trunc in ("1", "true")
                if bool(view.get("truncated")) != want:
                    failures.append(
                        f"expected_view_truncated: expected {want}, got {view.get('truncated')}"
                    )
    # npc.rare list view (ask-eval-07+): checked only when the template
    # carries the columns. IDs assert ordered equality (empty means no
    # rows); counts assert only when their column is non-empty.
    if check_rare:
        view = result.get("view") if isinstance(result.get("view"), dict) else {}
        expected_ids = [part.strip() for part in (row.get("expected_rare_ids") or "").split(";") if part.strip()]
        actual_ids = [str(r.get("id")) for r in (view.get("rows") or []) if isinstance(r, dict)]
        if actual_ids != expected_ids:
            failures.append(f"expected_rare_ids: expected {expected_ids}, got {actual_ids}")
        for column, key in (("expected_rare_listed", "listed"),
                            ("expected_rare_drawn", "drawn"),
                            ("expected_rare_no_spawn", "no_spawn")):
            expected = (row.get(column) or "").strip()
            actual = view.get(key)
            if expected and (actual is None or int(actual) != int(expected)):
                failures.append(f"{column}: expected {expected}, got {actual}")
    # Suggested links on a miss (ask-eval-03+): checked only when the template
    # carries the column, so the run-02 rows keep their exact original checks.
    # An empty expectation in such a template means "no suggestions".
    if check_suggestions:
        expected_suggestions = [
            part.strip()
            for part in (row.get("expected_suggestion_ids") or "").split(";")
            if part.strip()
        ]
        actual_suggestions = [
            f"{s.get('kind')}:{s.get('id')}"
            for s in (result.get("suggestions") or [])
            if isinstance(s, dict) and "id" in s
        ]
        if actual_suggestions != expected_suggestions:
            failures.append(
                f"suggestions: expected {expected_suggestions}, got {actual_suggestions}"
            )

    return failures


def _search_probe(
    conn: Any, query: str, row: dict
) -> dict[str, Any]:
    """Measure the capped search endpoint on the entity term(s) for this row.

    The search box is a name/ID box, not a question parser. `search_term` is the
    term a user would type (name or ID); compare rows carry two terms separated
    by "|". Stateful rows with no term (follow-ups/corrections) are marked
    stateless: search has no dialogue state, so the user must re-type the entity.
    """
    started = time.perf_counter()
    terms = [part.strip() for part in (row.get("search_term") or "").split("|") if part.strip()]
    if not terms and (row.get("chain") == "1" or row.get("setup")):
        latency_ms = (time.perf_counter() - started) * 1000.0
        return {
            "query": query,
            "stateless": True,
            "results": 0,
            "found": False,
            "turns": 3,
            "latency_ms": round(latency_ms, 4),
        }

    def search(term: str) -> list[int]:
        return [int(ident) for _kind, ident, _name in _search_rows(conn, term, 20)]

    if row.get("intent") in ("compare.items", "compare.spells"):
        if len(terms) == 2:
            left_ids = set(search(terms[0]))
            right_ids = set(search(terms[1]))
            literal_ids = _ids(row.get("entity_id", ""))
            needed = set(literal_ids) | set(_ids(row.get("expected_candidate_ids", "")))
            return {
                "query": query,
                "results": len(left_ids | right_ids),
                "literal_found": bool(literal_ids)
                and all(ident in search(query) for ident in literal_ids),
                "parts_found": bool(left_ids and right_ids)
                and all(ident in (left_ids | right_ids) for ident in needed),
                "turns": 4 if (
                    bool(left_ids and right_ids)
                    and all(ident in (left_ids | right_ids) for ident in needed)
                ) else 1,
                "latency_ms": round((time.perf_counter() - started) * 1000.0, 4),
            }

    if len(terms) == 1:
        ids = search(terms[0])
        expected_candidates = _ids(row.get("expected_candidate_ids", ""))
        if expected_candidates:
            return {
                "query": query,
                "results": len(ids),
                "all_candidates_found": all(ident in ids for ident in expected_candidates),
                "any_candidate_found": any(ident in ids for ident in expected_candidates),
                "turns": 3,
                "latency_ms": round((time.perf_counter() - started) * 1000.0, 4),
            }
        expected_single = _ids(row.get("entity_id", ""))
        if expected_single:
            return {
                "query": query,
                "results": len(ids),
                "found": expected_single[0] in ids,
                "top1": bool(ids and ids[0] == expected_single[0]),
                "turns": 2 if expected_single[0] in ids else 1,
                "latency_ms": round((time.perf_counter() - started) * 1000.0, 4),
            }

    return {
        "query": query,
        "results": 0,
        "found": False,
        "turns": 1,
        "latency_ms": round((time.perf_counter() - started) * 1000.0, 4),
    }


def _percentile(values: list[float], pct: float) -> float | None:
    if not values:
        return None
    ordered = sorted(values)
    if len(ordered) == 1:
        return round(ordered[0], 4)
    index = min(len(ordered) - 1, max(0, round((len(ordered) - 1) * pct)))
    return round(ordered[index], 4)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--db", required=True, help="private spike SQLite export")
    parser.add_argument("--template", default=str(Path(__file__).with_name("ask-eval-template.csv")))
    parser.add_argument("--out", default=None, help="optional JSON report path")
    parser.add_argument("--no-search-baseline", action="store_true", help="skip the same-query search probe")
    parser.add_argument("--world-db", default=None, help="optional world-layer SQLite (read-only; enables the area intent)")
    parser.add_argument("--oracle-db", default=None, help="optional oracle SQLite (read-only; enables the npc.rare intent)")
    args = parser.parse_args()

    path = Path(args.template)
    try:
        rows = list(csv.DictReader(path.open(newline="", encoding="utf-8")))
    except OSError as exc:
        print(f"ask-eval: cannot read {path}: {exc}", file=sys.stderr)
        return 2

    missing_columns = [name for name in FIELDNAMES if name not in (rows[0] if rows else {})]
    if missing_columns and rows:
        # The starter template predates session columns; tolerate absent optional
        # columns but never silently accept a row that lacks a required assertion.
        required = {"query", "expected_status"}
        missing_required = sorted(required - set(rows[0]))
        if missing_required:
            print(f"ask-eval: {path} is missing required columns: {missing_required}", file=sys.stderr)
            return 2

    try:
        conn = schema.connect(args.db)
    except Exception as exc:  # noqa: BLE001 - CLI should report a clean error
        print(f"ask-eval: cannot open {args.db}: {exc}", file=sys.stderr)
        return 2
    world_conn = None
    if args.world_db:
        try:
            world_conn = sqlite3.connect(f"file:{args.world_db}?mode=ro", uri=True)
            world_conn.row_factory = sqlite3.Row
        except Exception as exc:  # noqa: BLE001
            print(f"ask-eval: cannot open world db {args.world_db}: {exc}", file=sys.stderr)
            conn.close()
            return 2
    oracle_conn = None
    if args.oracle_db:
        try:
            oracle_conn = sqlite3.connect(f"file:{args.oracle_db}?mode=ro", uri=True)
            oracle_conn.row_factory = sqlite3.Row
        except Exception as exc:  # noqa: BLE001
            print(f"ask-eval: cannot open oracle db {args.oracle_db}: {exc}", file=sys.stderr)
            conn.close()
            if world_conn is not None:
                world_conn.close()
            return 2
    header_keys = set(rows[0]) if rows else set()

    results: list[dict[str, Any]] = []
    carry: dict[str, Any] | None = None
    try:
        for index, row in enumerate(rows, 1):
            row = {name: (row.get(name) or "") for name in FIELDNAMES}
            reset = row.get("reset") == "1"
            chain = row.get("chain") == "1"
            setup = json.loads(row["setup"]) if row.get("setup") else None

            if reset:
                carry = None
            if chain:
                if carry is None:
                    carry = ask._new_session()
                row_state = setup if setup is not None else carry
            else:
                row_state = setup

            started = time.perf_counter()
            result = ask.ask(conn, row["query"], state=row_state, world_conn=world_conn, oracle_conn=oracle_conn)
            latency_ms = (time.perf_counter() - started) * 1000.0
            if chain:
                carry = result.get("session")

            failures = _check_row(
                row,
                result,
                check_suggestions="expected_suggestion_ids" in header_keys,
                check_area="expected_area_zone_id" in header_keys,
                check_view="expected_view_kind" in header_keys,
                check_rare="expected_rare_ids" in header_keys,
            )
            entry = {
                "index": index,
                "query": row["query"],
                "intent": row.get("intent", ""),
                "expected_status": row["expected_status"],
                "actual_status": result["status"],
                "session_event": result.get("session_event"),
                "session_entity": ((result.get("session") or {}).get("entity") or {}).get("id"),
                "missing": result.get("missing"),
                "empty_text": result.get("empty_text"),
                "reason": result.get("reason"),
                "latency_ms": round(latency_ms, 4),
                "failures": failures,
                "result": result,
            }
            if not args.no_search_baseline:
                entry["search"] = _search_probe(conn, row["query"], row)
            results.append(entry)
    finally:
        conn.close()
        if world_conn is not None:
            world_conn.close()
        if oracle_conn is not None:
            oracle_conn.close()

    failed = [item for item in results if item["failures"]]
    parse_failures: list[dict[str, Any]] = []
    for item, row in zip(results, rows):
        if item["actual_status"] not in ("error", "clarify"):
            continue
        if item["intent"] != (row.get("intent") or ""):
            parse_failures.append(item)
        elif item.get("reason") in PARSE_FAIL_REASONS:
            parse_failures.append(item)

    deferred = [
        item
        for item in results
        if item["actual_status"] == "clarify" and item.get("reason") in DEFERRED_REASONS
    ]
    clarification_useful = [
        item
        for item in results
        if item["failures"]
        == []
        and (
            (item["expected_status"] == "ambiguous" and (item["result"].get("candidates") or []))
            or item.get("session_event") in ("followup", "correction")
        )
    ]
    false_answers = [
        item
        for item in results
        if any("value for" in failure or "missing: expected none" in failure for failure in item["failures"])
    ]
    gap_rows = [
        item
        for item in results
        if (item["actual_status"] == "answered" and item.get("missing"))
        or (item["actual_status"] == "partial" and not item.get("missing") and not item.get("empty_text"))
    ]

    ask_metrics = {
        "rows": len(results),
        "passed": len(results) - len(failed),
        "failed": len(failed),
        "parse_failures": len(parse_failures),
        "deferred_clarifications": len(deferred),
        "clarification_useful": len(clarification_useful),
        "false_answers": len(false_answers),
        "answered_with_unreported_gaps": len(gap_rows),
        "latency_ms": {
            "p50": _percentile([item["latency_ms"] for item in results], 0.50),
            "p95": _percentile([item["latency_ms"] for item in results], 0.95),
            "max": round(max((item["latency_ms"] for item in results), default=0.0), 4),
        },
    }

    search_items = [item["search"] for item in results if "search" in item]
    searched = [item for item in search_items if not item.get("stateless")]
    stateless = [item for item in search_items if item.get("stateless")]
    search_metrics: dict[str, Any] = {"rows": len(search_items), "stateless_rows": len(stateless)}
    if searched:
        direct = [s for s in searched if "found" in s and "all_candidates_found" not in s and "literal_found" not in s]
        ambiguous = [s for s in searched if "all_candidates_found" in s]
        compare = [s for s in searched if "literal_found" in s]
        search_metrics.update(
            {
                "direct_found": sum(1 for s in direct if s.get("found")),
                "direct_top1": sum(1 for s in direct if s.get("top1")),
                "direct_rows": len(direct),
                "ambiguous_all_found": sum(1 for s in ambiguous if s.get("all_candidates_found")),
                "ambiguous_rows": len(ambiguous),
                "compare_literal_found": sum(1 for s in compare if s.get("literal_found")),
                "compare_parts_found": sum(1 for s in compare if s.get("parts_found")),
                "compare_rows": len(compare),
                "turns_total": sum(s.get("turns", 0) for s in search_items),
                "turns_per_row": round(
                    sum(s.get("turns", 0) for s in search_items) / len(search_items), 2
                )
                if search_items
                else 0,
                "ask_turns": len(results),
                "ask_turns_per_row": 1.0,
                "latency_ms": {
                    "p50": _percentile([s["latency_ms"] for s in searched], 0.50),
                    "p95": _percentile([s["latency_ms"] for s in searched], 0.95),
                },
            }
        )

    report = {
        "db": args.db,
        "template": str(path),
        "search_baseline": not args.no_search_baseline,
        "rows": len(results),
        "passed": len(results) - len(failed),
        "failed": len(failed),
        "ask_metrics": ask_metrics,
        "search_metrics": search_metrics,
        "results": results,
    }
    if args.out:
        Path(args.out).write_text(
            json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
        )

    for item in results:
        marker = "FAIL" if item["failures"] else "OK  "
        print(
            f"{marker} {item['index']:02d} {item['expected_status']:10} -> {item['actual_status']:10} "
            f"| {item['query']}"
        )
        for failure in item["failures"]:
            print(f"      {failure}")

    print(
        f"\n{len(results) - len(failed)}/{len(results)} passed; {len(failed)} failed\n"
        f"parse_failures={ask_metrics['parse_failures']} "
        f"deferred_clarifications={ask_metrics['deferred_clarifications']} "
        f"clarification_useful={ask_metrics['clarification_useful']} "
        f"false_answers={ask_metrics['false_answers']} "
        f"answered_with_unreported_gaps={ask_metrics['answered_with_unreported_gaps']}"
    )
    if searched:
        print(
            f"search: direct {search_metrics.get('direct_found', 0)}/{search_metrics.get('direct_rows', 0)} found, "
            f"top1 {search_metrics.get('direct_top1', 0)}/{search_metrics.get('direct_rows', 0)}, "
            f"ambiguous all-found {search_metrics.get('ambiguous_all_found', 0)}/{search_metrics.get('ambiguous_rows', 0)}, "
            f"compare literal {search_metrics.get('compare_literal_found', 0)}/{search_metrics.get('compare_rows', 0)}, "
            f"compare parts {search_metrics.get('compare_parts_found', 0)}/{search_metrics.get('compare_rows', 0)}"
        )
    if stateless:
        print(f"search: {len(stateless)} stateful rows have no search term (search has no dialogue state)")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())