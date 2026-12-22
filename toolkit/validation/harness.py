"""Expected-vs-actual validation harness for 50-100 known entities.

Expected CSV is long-format, one row per checked field:

    kind,id,field,expected,source,url,retrieved_at

The harness reads the export read-only, compares each expected value with the
canonical record, and reports provenance coverage per check. It never edits the
export and never invents an expected value. Fill the template from official
sources; keep the source/URL/retrieved_at for every row.

Exit codes: 0 all checks matched, or every non-match is explicitly accepted
with `--accept kind:id:field=reason`; 1 unaccepted findings; 2 usage/DB/
acceptance error. An accepted check is still reported with its reason and
appears in the mismatch CSV so the acceptance is auditable.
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

QUALITY_NAMES = {
    0: "Poor",
    1: "Common",
    2: "Uncommon",
    3: "Rare",
    4: "Epic",
    5: "Legendary",
    6: "Artifact",
}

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
    "quality",
)
SPELL_FIELDS = ("name", "subtext", "description", "aura_description")
FIELDS = {"item": ITEM_FIELDS, "spell": SPELL_FIELDS}
REQUIRED_COLUMNS = {"kind", "id", "field", "expected", "source", "url", "retrieved_at"}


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
            source = (raw.get("source") or "").strip()
            url = (raw.get("url") or "").strip()
            retrieved_at = (raw.get("retrieved_at") or "").strip()
            if not source:
                raise ValueError(f"line {line_no}: source is required")
            if source.startswith("client:") or source.lower() in {"export", "local export"}:
                raise ValueError(
                    f"line {line_no}: expected source must be an external reference, not the client export"
                )
            if not url:
                raise ValueError(f"line {line_no}: url is required for provenance")
            if not retrieved_at:
                raise ValueError(f"line {line_no}: retrieved_at is required for provenance")
            rows.append(
                {
                    "kind": kind,
                    "id": ident,
                    "field": field,
                    "expected": raw.get("expected") or "",
                    "source": source,
                    "url": url,
                    "retrieved_at": retrieved_at,
                }
            )
    return rows


def _accept_key(check: dict[str, Any]) -> str:
    return f"{check['kind']}:{check['id']}:{check['field']}"


def _parse_accept(raw: str) -> tuple[str, str]:
    """Parse `kind:id:field=reason`; the reason must be non-empty."""
    key, sep, reason = raw.partition("=")
    if not sep or not reason.strip():
        raise ValueError(f"--accept needs 'kind:id:field=reason', got {raw!r}")
    parts = key.split(":")
    if len(parts) != 3:
        raise ValueError(f"--accept key must be kind:id:field, got {key!r}")
    kind, ident, field = parts
    if kind not in FIELDS:
        raise ValueError(f"--accept unknown kind {kind!r}")
    try:
        int(ident)
    except ValueError as exc:
        raise ValueError(f"--accept id is not an integer: {ident!r}") from exc
    if field not in FIELDS[kind]:
        raise ValueError(f"--accept unknown {kind} field {field!r}")
    return key, reason.strip()


def evaluate(
    db_path: str,
    rows: list[dict[str, str]],
    accepts: dict[str, str] | None = None,
) -> dict[str, Any]:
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
            if row["field"] == "quality":
                # quality is a presentation label for the client's OverallQualityID
                actual = QUALITY_NAMES.get(rec["fields"].get("quality_id"))
                provenance = {
                    "status": "available" if actual is not None else "not_available",
                    "source": "client:ItemSparse.OverallQualityID",
                }
            else:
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

    accepts = accepts or {}
    failing = {_accept_key(c) for c in checks if c["status"] != "match"}
    unknown = sorted(set(accepts) - failing)
    if unknown:
        raise ValueError(f"acceptance does not match a failing check: {unknown[0]}")
    for check in checks:
        key = _accept_key(check)
        if check["status"] != "match" and key in accepts:
            check["status"] = "accepted"
            check["key"] = key
            check["acceptance_reason"] = accepts[key]

    entities = {(c["kind"], c["id"]) for c in checks}
    provenance_counts = Counter(c["provenance_status"] for c in checks)
    status_counts = Counter(c["status"] for c in checks)
    source_counts = Counter(c["source"] for c in checks)
    external_rows = sum(
        1
        for c in checks
        if not c["source"].startswith(("client:", "export", "local export"))
    )
    report = {
        "generated_at": _now(),
        "db": db_path,
        "entities": len(entities),
        "checks": len(checks),
        "status_counts": dict(status_counts),
        "expected_source_coverage": {
            "total": len(checks),
            "by_source": dict(source_counts),
            "distinct_sources": len(source_counts),
            "external_rows": external_rows,
        },
        "provenance_coverage": {
            "available": provenance_counts.get("available", 0),
            "not_available": provenance_counts.get("not_available", 0),
            "total": len(checks),
            "ratio": round(provenance_counts.get("available", 0) / len(checks), 4) if checks else 0.0,
        },
        "mismatches": [c for c in checks if c["status"] != "match"],
        "accepted": [c for c in checks if c["status"] == "accepted"],
        "unaccepted_mismatches": [c for c in checks if c["status"] == "mismatch"],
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
    parser.add_argument(
        "--accept",
        action="append",
        default=[],
        metavar="KIND:ID:FIELD=REASON",
        help="explicitly accept one known failing check (requires a non-empty reason); repeatable",
    )
    args = parser.parse_args(argv)

    accepts: dict[str, str] = {}
    for raw in args.accept:
        try:
            key, reason = _parse_accept(raw)
        except ValueError as exc:
            print(f"validation: bad --accept: {exc}", file=sys.stderr)
            return 2
        accepts[key] = reason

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
        report = evaluate(args.db, rows, accepts)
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
    blocking = report["unaccepted_mismatches"] + [
        c for c in report["checks_detail"] if c["status"] == "match_without_provenance"
    ]
    return 0 if not blocking else 1


if __name__ == "__main__":
    sys.exit(main())
