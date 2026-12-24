"""Deterministic per-record diff of two client exports (live vs Classic Era).

Reads two private export SQLite files read-only (``file:...?mode=ro``) and
writes a *private* diff SQLite plus a JSON report. No client values are
copied into either output beyond SHA-256 hashes of field values and counts:
per-record verdicts name the changed *fields* only.

Diff SQLite schema (v1, documented here and in docs/evidence/DIFF-V0.md):

- ``diff_meta(key TEXT PRIMARY KEY, value TEXT)`` — pins: ``live._meta.*``
  and ``era._meta.*`` flattened from each export's ``_meta`` table, plus
  tool/schema markers. No run timestamp, so re-runs are byte-identical.
- ``diff_table(table_name TEXT PRIMARY KEY, status, live_rows, era_rows,
  both, only_live, only_era, changed, id_column_live, id_column_era,
  common_columns, only_live_columns, only_era_columns,
  live_column_names_json, era_column_names_json,
  duplicate_ids_live, duplicate_ids_era)`` — the table census. ``status``
  is ``shared``/``live_only``/``era_only``; shared tables without an
  ``ID``/``id`` column on both sides keep NULL per-id counts and are
  reported as skipped (``skipped_no_id`` in the JSON report).
- ``diff_entity(kind, entity_id, verdict, changed_fields_json, live_hash,
  era_hash, PRIMARY KEY(kind, entity_id))`` — per-record verdicts for the
  displayed kinds. ``changed_fields_json`` maps logical field names to
  ``changed`` / ``only-live`` / ``only-era``.
- ``diff_kind_summary(kind, verdict, count)`` and
  ``diff_field_status(kind, field, status, count)`` — aggregates.

Metadata tables ``_meta``/``_tables``/``_hotfixes``/``_columns`` are
excluded from the census (their pins are recorded in ``diff_meta``).
Layouts are never assumed shared: shared-table comparison uses the
intersection of column names (case-insensitive alignment, live name kept
as canonical).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sqlite3
import sys
import time
from pathlib import Path
from typing import Any

TOOL_VERSION = "diff-v0-1"
SCHEMA_VERSION = "1"
META_TABLES = {"_meta", "_tables", "_hotfixes", "_columns"}

# Logical display fields per kind. Each field is a list of
# (source_index, [candidate columns]) tried in order on each side.
# Sources: (table candidates, join column on that table; "ID" = the
# primary id column). The first source is the primary table.
KIND_SPECS: dict[str, dict[str, Any]] = {
    "item": {
        "sources": [(["ItemSparse"], "ID"), (["Item"], "ID")],
        "fields": [
            ("name", [(0, ["Display_lang", "Name_lang", "Display1_lang"])]),
            ("quality", [(0, ["OverallQualityID", "QualityID", "Quality"])]),
            ("item_level", [(0, ["ItemLevel"])]),
            ("required_level", [(0, ["RequiredLevel"])]),
            ("class", [(0, ["ClassID", "Class_Id", "Class"]), (1, ["ClassID", "Class_Id", "Class"])]),
            ("subclass", [(0, ["SubclassID", "Subclass_Id", "Subclass"]), (1, ["SubclassID", "Subclass_Id", "Subclass"])]),
        ],
    },
    "spell": {
        "sources": [
            (["SpellName"], "ID"),
            (["Spell"], "ID"),
            (["SpellLevels"], "SpellID"),
        ],
        "fields": [
            ("name", [(0, ["Name_lang", "Name"])]),
            ("rank", [(1, ["NameSubtext_lang", "Rank_lang", "Rank"]), (0, ["Rank_lang", "Rank"])]),
            ("base_level", [(2, ["BaseLevel"])]),
            ("spell_level", [(2, ["SpellLevel"])]),
        ],
    },
    "quest": {
        "sources": [(["QuestV2", "Quest"], "ID")],
        "fields": [
            ("title", [(0, ["Title_lang", "Title", "QuestTitle_lang", "Name_lang"])]),
            ("level", [(0, ["Level", "QuestLevel", "MinLevel"])]),
            ("zone", [(0, ["ZoneID", "ZoneId", "AreaID", "AreaId", "QuestSortID"])]),
            ("objectives_text", [(0, ["Objectives_lang", "ObjectivesText_lang", "ObjectiveText_lang", "Description_lang"])]),
            ("unique_bit_flag", [(0, ["UniqueBitFlag"])]),
        ],
    },
    "npc": {
        "sources": [(["Creature"], "ID")],
        "fields": [
            ("name", [(0, ["Name_lang", "Name"])]),
            ("level_min", [(0, ["MinLevel", "LevelMin", "MinLevelID"])]),
            ("level_max", [(0, ["MaxLevel", "LevelMax", "MaxLevelID"])]),
            ("faction", [(0, ["FactionID", "FactionId", "Faction"])]),
            ("zone", [(0, ["ZoneID", "ZoneId", "AreaID", "AreaId"])]),
        ],
    },
    "object": {
        "sources": [(["GameObjects", "GameObject"], "ID")],
        "fields": [
            ("name", [(0, ["Name_lang", "Name"])]),
            ("type", [(0, ["TypeID", "TypeId", "Type"])]),
        ],
    },
}


def quote(identifier: str) -> str:
    return '"' + identifier.replace('"', '""') + '"'


def connect_ro(path: Path) -> sqlite3.Connection:
    conn = sqlite3.connect(f"{path.resolve().as_uri()}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def _canon(value: Any) -> list[Any]:
    if value is None:
        return ["null", None]
    if isinstance(value, bool):
        return ["bool", int(value)]
    if isinstance(value, int):
        return ["int", value]
    if isinstance(value, float):
        return ["float", repr(value)]
    if isinstance(value, bytes):
        return ["bytes", value.hex()]
    return ["str", str(value)]


def _hash_pairs(pairs: dict[str, Any]) -> str:
    payload = json.dumps(
        {k: _canon(v) for k, v in sorted(pairs.items())},
        sort_keys=True, separators=(",", ":"), ensure_ascii=False,
    )
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def _id_key(value: Any) -> str:
    return json.dumps(_canon(value), ensure_ascii=False, separators=(",", ":"))


def _id_sort_key(value: Any) -> tuple[Any, ...]:
    if isinstance(value, bool):
        return (2, 0, str(value))
    if isinstance(value, (int, float)):
        return (0, value, "")
    if value is None:
        return (3, 0, "")
    return (1, 0, str(value))


def read_meta(conn: sqlite3.Connection, label: str, path: Path) -> dict[str, str]:
    tables = {r[0] for r in conn.execute(
        "SELECT name FROM sqlite_master WHERE type='table'")}
    if "_meta" not in tables:
        raise ValueError(f"{label} export {path} has no _meta table")
    cols = {r[1].lower() for r in conn.execute("PRAGMA table_info(_meta)")}
    if not {"key", "value"} <= cols:
        raise ValueError(f"{label} export {path} _meta lacks key/value columns")
    meta = {str(k): ("" if v is None else str(v)) for k, v in
            conn.execute("SELECT key, value FROM _meta")}
    if not meta.get("build_version"):
        raise ValueError(f"{label} export {path} _meta lacks build_version")
    return meta


def table_columns(conn: sqlite3.Connection) -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    names = [r[0] for r in conn.execute(
        "SELECT name FROM sqlite_master WHERE type='table' "
        "AND name NOT LIKE 'sqlite_%' ORDER BY name")]
    for name in names:
        out[name] = [r[1] for r in conn.execute(f"PRAGMA table_info({quote(name)})")]
    return out


def find_id_column(cols: list[str]) -> str | None:
    for wanted in ("ID", "id"):
        if wanted in cols:
            return wanted
    for col in cols:
        if col.lower() == "id":
            return col
    return None


def _align_columns(live_cols: list[str], era_cols: list[str]):
    """Return (common [(live, era)], only_live, only_era) column lists."""
    era_by_lower: dict[str, str] = {}
    for col in era_cols:
        era_by_lower.setdefault(col.lower(), col)
    common, only_live = [], []
    matched_era = set()
    for col in live_cols:
        era_col = era_by_lower.get(col.lower())
        if era_col is not None and era_col not in matched_era:
            common.append((col, era_col))
            matched_era.add(era_col)
        else:
            only_live.append(col)
    only_era = [c for c in era_cols if c not in matched_era]
    return common, only_live, only_era


def _row_hashes(conn, table, id_col, value_cols) -> tuple[dict[str, str], int, int]:
    """{id_key: hash over value_cols}, (rows, duplicate_ids)."""
    cols_sql = ", ".join(quote(c) for c in [id_col, *value_cols])
    hashes: dict[str, str] = {}
    rows = dupes = 0
    for row in conn.execute(f"SELECT {cols_sql} FROM {quote(table)}"):
        rows += 1
        key = _id_key(row[0])
        if key in hashes:
            dupes += 1
        hashes[key] = _hash_pairs(dict(zip(value_cols, row[1:])))
    return hashes, rows, dupes


def _fetch_kind_side(conn, cols_by_table, spec) -> tuple[dict[str, tuple[Any, dict[str, Any]]], dict[str, str | None]]:
    """{id_key: (id_value, {logical_field: value})} for fields resolved on this side."""
    sources = spec["sources"]
    # Resolve each source table on this side.
    resolved_sources: list[tuple[str | None, str]] = []
    for candidates, join_col in sources:
        table = next((c for c in candidates if c in cols_by_table), None)
        resolved_sources.append((table, join_col))
    primary_table = resolved_sources[0][0]
    if primary_table is None:
        return {}, {f: None for f, _ in spec["fields"]}
    primary_id = find_id_column(cols_by_table[primary_table])
    if primary_id is None:
        return {}, {f: None for f, _ in spec["fields"]}

    # Load each source as {join_key: row-dict}; first row wins, ordered by
    # the join column then ID/rowid so multi-row aux joins are deterministic.
    source_rows: list[dict[str, dict[str, Any]]] = []
    for table, join_col in resolved_sources:
        rows_by_key: dict[str, dict[str, Any]] = {}
        if table is not None and join_col in cols_by_table[table]:
            order = join_col
            if "ID" in cols_by_table[table] and join_col != "ID":
                order = f"{quote(join_col)}, {quote('ID')}"
            elif "id" in cols_by_table[table] and join_col != "id":
                order = f"{quote(join_col)}, {quote('id')}"
            cur = conn.execute(
                f"SELECT * FROM {quote(table)} ORDER BY {order}")
            col_names = [d[0] for d in cur.description] if cur.description else cols_by_table[table]
            cur = cur.fetchall()
            actual_join = next((c for c in col_names if c.lower() == join_col.lower()), join_col)
            for row in cur:
                rec = dict(zip(col_names, tuple(row)))
                k = _id_key(rec.get(actual_join))
                rows_by_key.setdefault(k, rec)
        source_rows.append(rows_by_key)

    field_resolution: dict[str, str | None] = {}
    for field, options in spec["fields"]:
        hit = None
        for src_idx, candidates in options:
            table, _ = resolved_sources[src_idx]
            if table is None:
                continue
            for cand in candidates:
                actual = next((c for c in cols_by_table[table] if c.lower() == cand.lower()), None)
                if actual is not None:
                    hit = f"{table}.{actual}"
                    break
            if hit:
                break
        field_resolution[field] = hit

    entities: dict[str, tuple[Any, dict[str, Any]]] = {}
    cur = conn.execute(f"SELECT * FROM {quote(primary_table)}")
    col_names = [d[0] for d in cur.description]
    for row in cur:
        rec = dict(zip(col_names, tuple(row)))
        id_value = rec.get(primary_id)
        key = _id_key(id_value)
        values: dict[str, Any] = {}
        for field, options in spec["fields"]:
            if field_resolution[field] is None:
                continue
            for src_idx, candidates in options:
                table, join_col = resolved_sources[src_idx]
                if table is None:
                    continue
                src_rec = rec if src_idx == 0 else source_rows[src_idx].get(key)
                if src_rec is None:
                    continue
                actual = next((c for c in cols_by_table[table] if c.lower() == candidates[0].lower()), None)
                chosen = None
                for cand in candidates:
                    hit = next((c for c in src_rec if c.lower() == cand.lower()), None)
                    if hit is not None:
                        chosen = hit
                        break
                if chosen is not None:
                    values[field] = src_rec[chosen]
                    break
        entities[key] = (id_value, values)
    return entities, field_resolution


def run_diff(live: str | Path, era: str | Path, out: str | Path,
             report_json: str | Path) -> dict[str, Any]:
    started = time.monotonic()
    live_path, era_path = Path(live), Path(era)
    out_path, report_path = Path(out), Path(report_json)
    for label, p in (("live", live_path), ("era", era_path)):
        if not p.is_file():
            raise ValueError(f"{label} export not found: {p}")
    resolved = {p.resolve() for p in (live_path, era_path)}
    if live_path.resolve() == era_path.resolve() or (
        live_path.stat().st_ino == era_path.stat().st_ino
        and live_path.stat().st_dev == era_path.stat().st_dev
    ):
        raise ValueError("live and era are the same file; refusing to diff a file against itself")
    for label, p in (("out", out_path), ("report-json", report_path)):
        if p.resolve() in resolved:
            raise ValueError(f"{label} path would overwrite an input export: {p}")
    if out_path.resolve() == report_path.resolve():
        raise ValueError("--out and --report-json must be different paths")

    live_conn, era_conn = connect_ro(live_path), connect_ro(era_path)
    try:
        live_meta = read_meta(live_conn, "live", live_path)
        era_meta = read_meta(era_conn, "era", era_path)
        live_tables = {k: v for k, v in table_columns(live_conn).items() if k not in META_TABLES}
        era_tables = {k: v for k, v in table_columns(era_conn).items() if k not in META_TABLES}

        census: list[dict[str, Any]] = []
        for name in sorted(set(live_tables) | set(era_tables)):
            in_live, in_era = name in live_tables, name in era_tables
            entry: dict[str, Any] = {
                "table": name,
                "status": "shared" if in_live and in_era else ("live_only" if in_live else "era_only"),
                "live_rows": None, "era_rows": None,
                "both": None, "only_live": None, "only_era": None, "changed": None,
                "id_column_live": None, "id_column_era": None,
                "skipped_no_id": False,
                "live_columns": live_tables.get(name, []),
                "era_columns": era_tables.get(name, []),
                "only_live_columns": [], "only_era_columns": [],
                "duplicate_ids_live": 0, "duplicate_ids_era": 0,
            }
            if in_live:
                entry["live_rows"] = live_conn.execute(
                    f"SELECT COUNT(*) FROM {quote(name)}").fetchone()[0]
            if in_era:
                entry["era_rows"] = era_conn.execute(
                    f"SELECT COUNT(*) FROM {quote(name)}").fetchone()[0]
            if in_live and in_era:
                live_cols, era_cols = live_tables[name], era_tables[name]
                common, ol, oe = _align_columns(live_cols, era_cols)
                entry["only_live_columns"] = ol
                entry["only_era_columns"] = oe
                live_id = find_id_column(live_cols)
                era_id = find_id_column(era_cols)
                entry["id_column_live"], entry["id_column_era"] = live_id, era_id
                if live_id is None or era_id is None or live_id.lower() != era_id.lower():
                    entry["skipped_no_id"] = True
                else:
                    lh, _, ldup = _row_hashes(live_conn, name, live_id, [c[0] for c in common])
                    eh, _, edup = _row_hashes(era_conn, name, era_id, [c[1] for c in common])
                    both_keys = lh.keys() & eh.keys()
                    entry["both"] = len(both_keys)
                    entry["only_live"] = len(lh) - len(both_keys)
                    entry["only_era"] = len(eh) - len(both_keys)
                    entry["changed"] = sum(1 for k in both_keys if lh[k] != eh[k])
                    entry["duplicate_ids_live"], entry["duplicate_ids_era"] = ldup, edup
            census.append(entry)

        # Per-kind display verdicts.
        kinds_report: dict[str, Any] = {}
        entities: list[tuple[str, Any, str, dict[str, str], str | None, str | None]] = []
        kind_summary: list[tuple[str, str, int]] = []
        field_status: list[tuple[str, str, str, int]] = []
        for kind, spec in KIND_SPECS.items():
            live_ent, live_res = _fetch_kind_side(live_conn, live_tables, spec)
            era_ent, era_res = _fetch_kind_side(era_conn, era_tables, spec)
            counts: dict[str, int] = {"unchanged": 0, "changed": 0, "only_live": 0, "only_era": 0}
            fcounts: dict[tuple[str, str], int] = {}
            keys = sorted(set(live_ent) | set(era_ent),
                          key=lambda k: _id_sort_key((live_ent.get(k) or era_ent.get(k))[0]))
            for key in keys:
                in_live, in_era = key in live_ent, key in era_ent
                id_value = (live_ent.get(key) or era_ent.get(key))[0]
                live_vals = live_ent[key][1] if in_live else {}
                era_vals = era_ent[key][1] if in_era else {}
                statuses: dict[str, str] = {}
                for field, _ in spec["fields"]:
                    lv_resolved = live_res[field] is not None
                    ev_resolved = era_res[field] is not None
                    if in_live and in_era:
                        if lv_resolved and ev_resolved:
                            if field in live_vals and field in era_vals:
                                if _canon(live_vals[field]) != _canon(era_vals[field]):
                                    statuses[field] = "changed"
                            elif field in live_vals or field in era_vals:
                                statuses[field] = "changed"
                        elif lv_resolved:
                            statuses[field] = "only-live"
                        elif ev_resolved:
                            statuses[field] = "only-era"
                    elif in_live and lv_resolved:
                        statuses[field] = "only-live"
                    elif in_era and ev_resolved:
                        statuses[field] = "only-era"
                verdict = ("only_live" if in_live and not in_era else
                           "only_era" if in_era and not in_live else
                           "changed" if statuses else "unchanged")
                counts[verdict] += 1
                for f, s in statuses.items():
                    fcounts[(f, s)] = fcounts.get((f, s), 0) + 1
                entities.append((
                    kind, id_value, verdict, statuses,
                    _hash_pairs(live_vals) if in_live else None,
                    _hash_pairs(era_vals) if in_era else None,
                ))
            for verdict in sorted(counts):
                kind_summary.append((kind, verdict, counts[verdict]))
            for (field, status), n in sorted(fcounts.items()):
                field_status.append((kind, field, status, n))
            kinds_report[kind] = {
                "counts": counts,
                "field_resolution_live": live_res,
                "field_resolution_era": era_res,
                "unresolved_fields_live": [f for f in live_res if live_res[f] is None],
                "unresolved_fields_era": [f for f in era_res if era_res[f] is None],
                "field_status_counts": {
                    f"{f}:{s}": n for (f, s), n in sorted(fcounts.items())},
            }
    finally:
        live_conn.close()
        era_conn.close()

    _write_diff_db(out_path, live_path, era_path, live_meta, era_meta,
                   census, entities, kind_summary, field_status)

    report: dict[str, Any] = {
        "tool": TOOL_VERSION,
        "schema_version": SCHEMA_VERSION,
        "live": {"file": live_path.name, "meta": live_meta},
        "era": {"file": era_path.name, "meta": era_meta},
        "tables": {
            "shared": sum(1 for c in census if c["status"] == "shared"),
            "live_only": sum(1 for c in census if c["status"] == "live_only"),
            "era_only": sum(1 for c in census if c["status"] == "era_only"),
            "skipped_no_id": [c["table"] for c in census if c.get("skipped_no_id")],
        },
        "census": census,
        "kinds": kinds_report,
        "runtime_seconds": round(time.monotonic() - started, 3),
        "diff_sqlite": out_path.name,
        "diff_sqlite_bytes": out_path.stat().st_size if out_path.exists() else None,
    }
    report_path.parent.mkdir(parents=True, exist_ok=True)
    report_path.write_text(json.dumps(report, indent=2, sort_keys=True, ensure_ascii=False) + "\n",
                           encoding="utf-8")
    return report


def _write_diff_db(out_path, live_path, era_path, live_meta, era_meta,
                   census, entities, kind_summary, field_status) -> None:
    out_path.parent.mkdir(parents=True, exist_ok=True)
    for suffix in ("", "-wal", "-shm", "-journal"):
        p = Path(str(out_path) + suffix)
        if p.exists():
            p.unlink()
    conn = sqlite3.connect(str(out_path))
    try:
        conn.execute("PRAGMA journal_mode=DELETE")
        conn.execute("PRAGMA page_size=4096")
        conn.execute("PRAGMA user_version=1")
        conn.execute("PRAGMA application_id=1959")
        conn.executescript(
            """
            CREATE TABLE diff_meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
            CREATE TABLE diff_table(
              table_name TEXT PRIMARY KEY, status TEXT NOT NULL,
              live_rows INTEGER, era_rows INTEGER,
              both INTEGER, only_live INTEGER, only_era INTEGER, changed INTEGER,
              id_column_live TEXT, id_column_era TEXT,
              only_live_columns INTEGER NOT NULL, only_era_columns INTEGER NOT NULL,
              live_column_names_json TEXT NOT NULL, era_column_names_json TEXT NOT NULL,
              duplicate_ids_live INTEGER NOT NULL, duplicate_ids_era INTEGER NOT NULL);
            CREATE TABLE diff_entity(
              kind TEXT NOT NULL, entity_id TEXT NOT NULL, verdict TEXT NOT NULL,
              changed_fields_json TEXT NOT NULL, live_hash TEXT, era_hash TEXT,
              PRIMARY KEY(kind, entity_id));
            CREATE TABLE diff_kind_summary(kind TEXT NOT NULL, verdict TEXT NOT NULL,
              count INTEGER NOT NULL, PRIMARY KEY(kind, verdict));
            CREATE TABLE diff_field_status(kind TEXT NOT NULL, field TEXT NOT NULL,
              status TEXT NOT NULL, count INTEGER NOT NULL,
              PRIMARY KEY(kind, field, status));
            """
        )
        meta_rows = {
            "diff.tool_version": TOOL_VERSION,
            "diff.schema_version": SCHEMA_VERSION,
            "diff.kinds": json.dumps(sorted(KIND_SPECS), separators=(",", ":")),
            "live.file_name": live_path.name,
            "era.file_name": era_path.name,
        }
        for k, v in live_meta.items():
            meta_rows[f"live._meta.{k}"] = v
        for k, v in era_meta.items():
            meta_rows[f"era._meta.{k}"] = v
        conn.executemany("INSERT INTO diff_meta VALUES (?,?)", sorted(meta_rows.items()))
        conn.executemany(
            "INSERT INTO diff_table VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            [(c["table"], c["status"], c["live_rows"], c["era_rows"], c["both"],
              c["only_live"], c["only_era"], c["changed"], c["id_column_live"],
              c["id_column_era"], len(c["only_live_columns"]), len(c["only_era_columns"]),
              json.dumps(c["live_columns"], ensure_ascii=False, separators=(",", ":")),
              json.dumps(c["era_columns"], ensure_ascii=False, separators=(",", ":")),
              c["duplicate_ids_live"], c["duplicate_ids_era"]) for c in census],
        )
        conn.executemany(
            "INSERT INTO diff_entity VALUES (?,?,?,?,?,?)",
            [(kind, str(id_value), verdict,
              json.dumps(statuses, sort_keys=True, separators=(",", ":"), ensure_ascii=False),
              lh, eh) for kind, id_value, verdict, statuses, lh, eh in entities],
        )
        conn.executemany("INSERT INTO diff_kind_summary VALUES (?,?,?)", kind_summary)
        conn.executemany("INSERT INTO diff_field_status VALUES (?,?,?,?)", field_status)
        conn.commit()
    finally:
        conn.close()


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="notthott diff-exports",
                                description="Deterministic per-record diff of two client exports")
    p.add_argument("--live", required=True, help="live (Forever) export SQLite")
    p.add_argument("--era", required=True, help="Classic Era export SQLite")
    p.add_argument("--out", required=True, help="private diff SQLite to write")
    p.add_argument("--report-json", required=True, help="JSON report to write")
    args = p.parse_args(argv)
    try:
        report = run_diff(args.live, args.era, args.out, args.report_json)
    except (OSError, sqlite3.Error, ValueError) as exc:
        print(f"notthott diff-exports: {exc}", file=sys.stderr)
        return 2
    print(json.dumps({
        "tables": report["tables"],
        "kinds": {k: v["counts"] for k, v in report["kinds"].items()},
        "runtime_seconds": report["runtime_seconds"],
        "diff_sqlite_bytes": report["diff_sqlite_bytes"],
    }, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
