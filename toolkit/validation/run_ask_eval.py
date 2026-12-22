#!/usr/bin/env python3
"""Run the ask-engine eval template against a private SQLite export."""

from __future__ import annotations

import argparse
import csv
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import ask, schema  # noqa: E402


def _ids(value: str) -> list[int]:
    return [int(part.strip()) for part in value.split(";") if part.strip()]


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
    return {}


def _check_row(row: dict, result: dict) -> list[str]:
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

    expected_missing = [part.strip() for part in row.get("expected_missing", "").split(";") if part.strip()]
    missing = result.get("missing") or []
    if expected_missing:
        if set(expected_missing) != set(missing):
            failures.append(f"missing: expected {expected_missing}, got {missing}")
    elif result["status"] == "answered" and missing:
        failures.append(f"missing: expected none, got {missing}")

    expected_value = row.get("expected_value", "").strip()
    if expected_value:
        fields = _actual_fields(result)
        field = row.get("field", "")
        actual = fields.get(field)
        if str(actual) != expected_value:
            failures.append(f"value for {field}: expected {expected_value!r}, got {actual!r}")

    return failures


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--db", required=True, help="private spike SQLite export")
    parser.add_argument("--template", default=str(Path(__file__).with_name("ask-eval-template.csv")))
    parser.add_argument("--out", default=None, help="optional JSON report path")
    args = parser.parse_args()

    rows = list(csv.DictReader(Path(args.template).open(newline="", encoding="utf-8")))
    try:
        conn = schema.connect(args.db)
    except Exception as exc:  # noqa: BLE001 - CLI should report a clean error
        print(f"ask-eval: cannot open {args.db}: {exc}", file=sys.stderr)
        return 2

    results = []
    try:
        for row in rows:
            result = ask.ask(conn, row["query"])
            failures = _check_row(row, result)
            results.append(
                {
                    "query": row["query"],
                    "intent": row.get("intent"),
                    "expected_status": row["expected_status"],
                    "actual_status": result["status"],
                    "failures": failures,
                    "result": result,
                }
            )
    finally:
        conn.close()

    failed = [item for item in results if item["failures"]]
    report = {
        "db": args.db,
        "template": args.template,
        "rows": len(results),
        "passed": len(results) - len(failed),
        "failed": len(failed),
        "results": results,
    }
    if args.out:
        Path(args.out).write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    for index, item in enumerate(results, 1):
        marker = "FAIL" if item["failures"] else "OK  "
        print(f"{marker} {index:02d} {item['expected_status']:10} -> {item['actual_status']:10} | {item['query']}")
        for failure in item["failures"]:
            print(f"      {failure}")

    print(f"\n{len(results) - len(failed)}/{len(results)} passed; {len(failed)} failed")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())