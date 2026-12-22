"""Expected-vs-actual validation harness for 50-100 known entities.

Expected CSV is long-format, one row per checked field:

    kind,id,field,expected,source,url,retrieved_at

The harness reads the export read-only, compares each expected value with the
canonical record, and reports provenance coverage per check. It never edits the
export and never invents an expected value. Fill the template from official
sources; keep the source/URL/retrieved_at for every row.

Exit codes: 0 all checks matched with available provenance; 1 mismatches or
unprovenanced matches; 2 usage/DB error.
"""

from __future__ import annotations

import argparse
import csv
import json
import sys
from collections import Counter
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from notthott import schema

ITEM_FIELDS = (
    "class_id",
    "subclass_id",
    "material",
    "icon_id",
    "inventory_type",
    "name",
    "description",
    "item_level",
    "required_level",
    "quality_id",
)
SPELL_FIELDS = ("name", "subtext", "description", "aura_description")
FIELDS = {"item": ITEM_FIELDS, "spell": SPELL_FIELDS}
REQUIRED_COLUMNS = {"kind", "id", "field", "expected", "source"}


def _now() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def _norm(value: Any) -> str:
    if value is None:
        return ""
    return str(value).strip()


def read_expected(path: str) -> list[dict[str, Any]]:
    with Path(path).open(newline="", encoding="utf-8") as fh:
        reader = csv.DictReader(fh)
        missing = REQUIRED_COLUMNS - set(reader.fieldnames or [])
        if missing:
            raise ValueError(f"expected CSV missing columns: {sorted(missing)}")
        rows: list[dict[str, str]] = []
        for line_no, raw in enumerate(reader, start=2):
            kind = (raw.get("kind") or "").strip()
            field = (raw.get("field") or "").strip()
            if kind not in FIELDS:
                raise ValueError(f"line {line_no}: unknown kind {kind!r}")
            if field not in FIELDS[kind]:
                raise ValueError(f"line {line_no}: unknown {kind} field {field!r}")
            try:
                ident = int((raw.get("id") or "").strip())
            except ValueError as exc:
                raise ValueError(f"line {line_no}: id is not an integer") from exc
            rows.append(
                {
                    "kind": kind,
                    "id": ident,
                    "field": field,
                    "expected": raw.get("expected") or "",
                    "source": (raw.get("source") or "").strip(),
                    "url": (raw.get("url") or "").strip(),
                    "retrieved_at": (raw.get("retrieved_at") or "").strip(),
                }
            )
    return rows


def evaluate(db_path: str, rows: list[dict[str, str]]) -> dict[str, Any]:
    conn = schema.connect(db_path)
    cache: dict[tuple[str, int], dict] = {}
    checks: list[dict[str, Any]] = []
    try:
        for row in rows:
            ident = int(row["id"])
            key = (row["kind"], ident)
            if key not in cache:
                cache[key] = schema.item(conn, ident) if row["kind"] == "item" else schema.spell(conn, ident)
            rec = cache[key]
            actual = rec["fields"].get(row["field"])
            provenance = rec["provenance"].get(row["field"], {})
            provenance_status = provenance.get("status", "not_available")
            if _norm(actual) != _norm(row["expected"]):
                status = "mismatch"
            elif provenance_status != "available":
                status = "match_without_provenance"
            else:
                status = "match"
            checks.append(
                {
                    "kind": row["kind"],
                    "id": ident,
                    "field": row["field"],
                    "expected": row["expected"],
                    "actual": actual,
                    "source": row["source"],
                    "url": row["url"],
                    "retrieved_at": row["retrieved_at"],
                    "status": status,
                    "availability": rec["availability"],
                    "provenance_status": provenance_status,
                    "provenance_source": provenance.get("source"),
                }
            )
    finally:
        conn.close()

    entities = {(c["kind"], c["id"]) for c in checks}
    provenance_counts = Counter(c["provenance_status"] for c in checks)
    status_counts = Counter(c["status"] for c in checks)
    report = {
        "generated_at": _now(),
        "db": db_path,
        "entities": len(entities),
        "checks": len(checks),
        "status_counts": dict(status_counts),
        "provenance_coverage": {
            "available": provenance_counts.get("available", 0),
            "not_available": provenance_counts.get("not_available", 0),
            "total": len(checks),
            "ratio": round(provenance_counts.get("available", 0) / len(checks), 4) if checks else 0.0,
        },
        "mismatches": [c for c in checks if c["status"] != "match"],
        "checks_detail": checks,
    }
    return report


def write_outputs(report: dict, out_path: str, mismatches_path: str) -> None:
    Path(out_path).parent.mkdir(parents=True, exist_ok=True)
    Path(out_path).write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    mismatches = [
        {
            "kind": c["kind"],
            "id": c["id"],
            "field": c["field"],
            "expected": c["expected"],
            "actual": c["actual"],
            "source": c["source"],
            "url": c["url"],
            "retrieved_at": c["retrieved_at"],
            "status": c["status"],
            "provenance_status": c["provenance_status"],
        }
        for c in report["mismatches"]
    ]
    with Path(mismatches_path).open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(
            fh,
            fieldnames=[
                "kind",
                "id",
                "field",
                "expected",
                "actual",
                "source",
                "url",
                "retrieved_at",
                "status",
                "provenance_status",
            ],
        )
        writer.writeheader()
        writer.writerows(mismatches)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate 50-100 expected entities against a local export")
    parser.add_argument("--db", required=True, help="path to the read-only SQLite export")
    parser.add_argument("--expected", required=True, help="expected CSV (one row per field)")
    parser.add_argument("--out", default="validation-report.json", help="JSON report path")
    parser.add_argument("--mismatches", default="mismatches.csv", help="mismatch CSV path")
    parser.add_argument("--min-entities", type=int, default=50)
    parser.add_argument("--max-entities", type=int, default=100)
    args = parser.parse_args(argv)

    try:
        rows = read_expected(args.expected)
    except (OSError, ValueError) as exc:
        print(f"validation: bad expected CSV: {exc}", file=sys.stderr)
        return 2

    entities = {(r["kind"], r["id"]) for r in rows}
    if not (args.min_entities <= len(entities) <= args.max_entities):
        print(
            f"validation: expected {args.min_entities}-{args.max_entities} entities, found {len(entities)}",
            file=sys.stderr,
        )
        return 2

    try:
        report = evaluate(args.db, rows)
    except (OSError, ValueError) as exc:
        print(f"validation: cannot read export: {exc}", file=sys.stderr)
        return 2

    write_outputs(report, args.out, args.mismatches)
    print(
        json.dumps(
            {
                "entities": report["entities"],
                "checks": report["checks"],
                "status_counts": report["status_counts"],
                "provenance_coverage": report["provenance_coverage"],
                "report": args.out,
                "mismatches": args.mismatches,
            },
            indent=2,
        )
    )
    return 0 if not report["mismatches"] else 1


if __name__ == "__main__":
    sys.exit(main())
