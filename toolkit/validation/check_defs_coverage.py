#!/usr/bin/env python3
"""Validate an export's schema coverage against wowdev/WoWDBDefs definitions.

Parses pinned WoWDBDefs ``.dbd`` files (stdlib only; parser mirrors
``forever-db/pkg/dbd/dbd.go`` Select semantics: layout hash first, then
build-range fallback) and compares them with the export's ``_tables`` /
``_columns`` catalogues via sqlite3.

Reports (counts in the human summary, full detail in ``--json``):

- tables with a defined layout (matched by layout hash or by build),
- columns matched at the same ordinal after array expansion,
- renamed columns (export ``dbd_name`` differs from the DBD field name),
- FK additions/differences (DBD ``ref_table``/``ref_column`` vs the export),
- missing FK targets (DBD FK target tables absent from the export),
- ``no_definition`` rows from ``_tables`` (exporter snapshot gaps; a row
  whose layout IS defined in the pinned DBDs is flagged as snapshot lag).

Exit code is 1 when any table has no DBD definition (missing file, no
matching layout/build block) or any ``_tables`` row is ``no_definition``;
renames and FK drift against the pin are reported, not fatal.

Usage:
    python3 check_defs_coverage.py --export <sqlite> --defs <wowdbdefs-dir>
                                   [--json <out>]
``--defs`` may point at the WoWDBDefs repo root or its ``definitions/`` dir.
The pin this was validated against is ``8121761`` (see THIRD_PARTY-NOTICES.md);
the checkout stays outside the repo and is never vendored here.
"""

from __future__ import annotations

import argparse
import json
import re
import sqlite3
import sys
from pathlib import Path

COL_RE = re.compile(
    r"^(int|float|string|locstring)(?:<([A-Za-z0-9_]+)::([A-Za-z0-9_]+)>)?\s+([A-Za-z0-9_]+)\??$"
)
FIELD_RE = re.compile(
    r"^(?:\$([^$]*)\$)?([A-Za-z0-9_]+)(?:<(u?)(\d+)>)?(?:\[(\d+)\])?$"
)
MAX_ARRAY = 4096


def strip_comment(line: str) -> str:
    i = line.find("//")
    if i >= 0:
        line = line[:i]
    return line.strip()


def parse_build(text: str) -> tuple[int, int, int, int]:
    parts = text.strip().split(".")
    if len(parts) != 4:
        raise ValueError(f"invalid build {text!r}")
    return tuple(int(p) for p in parts)  # type: ignore[return-value]


def parse_range(text: str) -> tuple[tuple, tuple]:
    lo, sep, hi = text.partition("-")
    a = parse_build(lo)
    return (a, parse_build(hi) if sep else a)


def split_list(text: str) -> list[str]:
    return [p.strip() for p in text.split(",") if p.strip()]


class Block:
    __slots__ = ("layouts", "builds", "fields")

    def __init__(self) -> None:
        self.layouts: list[int] = []
        self.builds: list[tuple] = []
        self.fields: list[dict] = []


class DbdFile:
    __slots__ = ("table", "columns", "blocks")

    def __init__(self, table: str) -> None:
        self.table = table
        self.columns: dict[str, dict] = {}
        self.blocks: list[Block] = []


def parse_dbd(path: Path) -> DbdFile:
    table = path.stem
    f = DbdFile(table)
    groups: list[list[str]] = []
    cur: list[str] | None = None
    for raw in path.read_text(encoding="utf-8", errors="replace").splitlines():
        line = raw.rstrip("\r \t")
        if not line.strip():
            if cur is not None:
                groups.append(cur)
                cur = None
            continue
        if cur is None:
            cur = []
        cur.append(line)
    if cur is not None:
        groups.append(cur)
    if not groups or groups[0][0].strip() != "COLUMNS":
        raise ValueError(f"{table}: missing COLUMNS block")
    for raw in groups[0][1:]:
        line = strip_comment(raw)
        if not line:
            continue
        m = COL_RE.match(line)
        if not m:
            raise ValueError(f"{table}: invalid column line {line!r}")
        f.columns[m.group(4)] = {
            "kind": m.group(1),
            "ref_table": m.group(2) or None,
            "ref_column": m.group(3) or None,
        }
    for group in groups[1:]:
        block = Block()
        for raw in group:
            if raw.startswith("LAYOUT "):
                for h in split_list(raw[len("LAYOUT "):]):
                    block.layouts.append(int(h, 16))
            elif raw.startswith("BUILD "):
                for s in split_list(raw[len("BUILD "):]):
                    block.builds.append(parse_range(s))
            elif raw.startswith("COMMENT"):
                continue
            else:
                line = strip_comment(raw)
                if not line:
                    continue
                m = FIELD_RE.match(line)
                if not m:
                    raise ValueError(f"{table}: invalid field line {line!r}")
                name = m.group(2)
                if name not in f.columns:
                    raise ValueError(f"{table}: field {name!r} not in COLUMNS")
                bits = int(m.group(4)) if m.group(4) else 0
                if bits and bits not in (8, 16, 32, 64):
                    raise ValueError(f"{table}: invalid field size in {line!r}")
                array = int(m.group(5)) if m.group(5) else 1
                if not 1 <= array <= MAX_ARRAY:
                    raise ValueError(f"{table}: invalid array size in {line!r}")
                ann = {a.strip() for a in (m.group(1) or "").split(",") if a.strip()}
                ct = f.columns[name]
                kind = ct["kind"]
                if kind == "int" and m.group(3) == "u":
                    kind = "uint"
                elif kind == "locstring":
                    kind = "string"
                block.fields.append(
                    {
                        "name": name,
                        "kind": kind,
                        "bits": bits,
                        "array": array,
                        "id": "id" in ann,
                        "noninline": "noninline" in ann,
                        "relation": "relation" in ann,
                        "ref_table": ct["ref_table"],
                        "ref_column": ct["ref_column"],
                    }
                )
        f.blocks.append(block)
    return f


def expanded_columns(block: Block) -> list[dict]:
    """Field list with arrays expanded, in export ordinal order."""
    out: list[dict] = []
    for fl in block.fields:
        if fl["array"] > 1:
            for i in range(fl["array"]):
                out.append({**fl, "array_index": i})
        else:
            out.append({**fl, "array_index": None})
    return out


def select_block(f: DbdFile, layout_hex: str | None, build: str | None):
    """Mirror dbd.go Select: layout hash first, then build-range fallback."""
    if layout_hex:
        try:
            layout = int(layout_hex, 16)
        except ValueError:
            layout = None
        if layout is not None:
            for b in f.blocks:
                if layout in b.layouts:
                    return b, "layout"
    if build:
        try:
            v = parse_build(build)
        except ValueError:
            return None, None
        for b in f.blocks:
            for lo, hi in b.builds:
                if lo <= v <= hi:
                    return b, "build"
    return None, None


def check_coverage(export_path: str, defs_dir: str) -> dict:
    defs_root = Path(defs_dir)
    defs_path = defs_root / "definitions"
    if not defs_path.is_dir():
        defs_path = defs_root

    con = sqlite3.connect(f"file:{export_path}?mode=ro", uri=True)
    try:
        meta = dict(con.execute("SELECT key, value FROM _meta").fetchall())
        tables = con.execute(
            "SELECT table_name, layout_hash, status FROM _tables ORDER BY table_name"
        ).fetchall()
        export_cols: dict[str, dict[int, dict]] = {}
        for row in con.execute(
            "SELECT table_name, column_name, ordinal, dbd_name, array_index,"
            " ref_table, ref_column FROM _columns"
        ):
            tname, cname, ordinal, dname, aidx, rtable, rcol = row
            export_cols.setdefault(tname, {})[ordinal] = {
                "column_name": cname,
                "dbd_name": dname or cname,
                "array_index": aidx,
                "ref_table": rtable,
                "ref_column": rcol,
            }
    finally:
        con.close()

    build = meta.get("build_version")
    table_names = {t[0] for t in tables}

    result: dict = {
        "export": str(export_path),
        "defs_dir": str(defs_path),
        "build_version": build,
        "tables_total": len(tables),
        "tables_with_defined_layout": 0,
        "matched_by": {"layout": 0, "build": 0},
        "columns_total": 0,
        "columns_matched": 0,
        "columns_unmatched_export": 0,
        "columns_unmatched_dbd": 0,
        "renamed_columns": [],
        "fk_additions": [],
        "fk_differences": [],
        "missing_fk_targets": [],
        "missing_dbd_files": [],
        "undefined_layouts": [],
        "no_definition": [],
    }
    missing_fk: dict[str, list[str]] = {}

    for table_name, layout_hash, status in tables:
        if status != "ok":
            entry = {
                "table": table_name,
                "status": status,
                "layout_hash": layout_hash,
                "defined_in_dbd_pin": False,
            }
            result["no_definition"].append(entry)
        dbd_file = defs_path / f"{table_name}.dbd"
        if not dbd_file.is_file():
            result["missing_dbd_files"].append(table_name)
            continue
        parsed = parse_dbd(dbd_file)
        block, matched_by = select_block(parsed, layout_hash, build)
        if block is None:
            result["undefined_layouts"].append(
                {"table": table_name, "layout_hash": layout_hash, "build": build}
            )
            continue
        result["tables_with_defined_layout"] += 1
        result["matched_by"][matched_by] += 1
        if status != "ok":
            # Exporter snapshot lag: the pin defines this layout but the
            # export that produced _tables did not have it.
            result["no_definition"][-1]["defined_in_dbd_pin"] = True
            continue  # no _columns rows exist for a skipped table

        dbd_cols = expanded_columns(block)
        exp_cols = export_cols.get(table_name, {})
        result["columns_total"] += len(exp_cols)
        for ordinal, exp in exp_cols.items():
            if ordinal >= len(dbd_cols):
                result["columns_unmatched_export"] += 1
                continue
            dbd = dbd_cols[ordinal]
            result["columns_matched"] += 1
            if exp["dbd_name"] != dbd["name"]:
                result["renamed_columns"].append(
                    {
                        "table": table_name,
                        "ordinal": ordinal,
                        "export_name": exp["dbd_name"],
                        "dbd_name": dbd["name"],
                        "array_index": exp["array_index"],
                    }
                )
            exp_ref = (exp["ref_table"], exp["ref_column"])
            dbd_ref = (dbd["ref_table"], dbd["ref_column"])
            if dbd_ref[0] is not None and exp_ref[0] is None:
                result["fk_additions"].append(
                    {
                        "table": table_name,
                        "column": exp["column_name"],
                        "ordinal": ordinal,
                        "ref_table": dbd_ref[0],
                        "ref_column": dbd_ref[1],
                    }
                )
            elif dbd_ref != exp_ref and exp_ref[0] is not None and dbd_ref[0] is not None:
                result["fk_differences"].append(
                    {
                        "table": table_name,
                        "column": exp["column_name"],
                        "ordinal": ordinal,
                        "export_ref": list(exp_ref),
                        "dbd_ref": list(dbd_ref),
                    }
                )
            if dbd_ref[0] is not None and dbd_ref[0] not in table_names:
                missing_fk.setdefault(dbd_ref[0], []).append(
                    f"{table_name}.{exp['column_name']}"
                )
        result["columns_unmatched_dbd"] += max(0, len(dbd_cols) - len(exp_cols))

    result["missing_fk_targets"] = [
        {"ref_table": t, "columns": sorted(cols)}
        for t, cols in sorted(missing_fk.items())
    ]
    result["missing_fk_target_tables"] = len(result["missing_fk_targets"])
    result["missing_fk_target_columns"] = sum(
        len(m["columns"]) for m in result["missing_fk_targets"]
    )
    return result


def summarise(r: dict) -> str:
    lines = [
        f"export: {r['export']} (build {r['build_version']})",
        f"defs:   {r['defs_dir']}",
        f"tables with a defined layout: {r['tables_with_defined_layout']}/{r['tables_total']}"
        f" (by layout {r['matched_by']['layout']}, by build {r['matched_by']['build']})",
        f"columns matched: {r['columns_matched']}/{r['columns_total']}"
        f" (unmatched export {r['columns_unmatched_export']},"
        f" unmatched dbd {r['columns_unmatched_dbd']})",
        f"renamed columns: {len(r['renamed_columns'])}",
    ]
    for rn in r["renamed_columns"]:
        lines.append(
            f"  rename {rn['table']}.{rn['export_name']} -> {rn['dbd_name']}"
            f" (ordinal {rn['ordinal']})"
        )
    lines.append(
        f"FK additions (in DBD pin, absent in export): {len(r['fk_additions'])}"
    )
    for fk in r["fk_additions"]:
        lines.append(
            f"  fk+ {fk['table']}.{fk['column']} -> {fk['ref_table']}::{fk['ref_column']}"
        )
    lines.append(f"FK differences: {len(r['fk_differences'])}")
    lines.append(
        f"missing FK targets: {r['missing_fk_target_tables']} tables / "
        f"{r['missing_fk_target_columns']} columns not in export"
    )
    for m in r["missing_fk_targets"]:
        lines.append(f"  missing-fk {m['ref_table']} ({len(m['columns'])} columns)")
    lines.append(f"missing DBD files: {len(r['missing_dbd_files'])}")
    lines.append(f"undefined layouts: {len(r['undefined_layouts'])}")
    for u in r["undefined_layouts"]:
        lines.append(
            f"  undefined {u['table']} layout {u['layout_hash']} build {u['build']}"
        )
    lines.append(f"no_definition rows: {len(r['no_definition'])}")
    for nd in r["no_definition"]:
        lag = (
            " — defined in DBD pin (snapshot lag)"
            if nd["defined_in_dbd_pin"]
            else " — NOT defined in DBD pin"
        )
        lines.append(f"  no_definition {nd['table']} layout {nd['layout_hash']}{lag}")
    return "\n".join(lines)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--export", required=True, help="export sqlite path")
    parser.add_argument(
        "--defs",
        default="/home/ian/notthott-external/WoWDBDefs",
        help="WoWDBDefs repo root or definitions/ dir (default: %(default)s)",
    )
    parser.add_argument("--json", help="write full JSON report to this path")
    args = parser.parse_args(argv)

    result = check_coverage(args.export, args.defs)
    print(summarise(result))
    if args.json:
        Path(args.json).write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")

    fatal = (
        result["missing_dbd_files"]
        or result["undefined_layouts"]
        or result["no_definition"]
    )
    return 1 if fatal else 0


if __name__ == "__main__":
    sys.exit(main())
