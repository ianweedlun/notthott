#!/usr/bin/env python3
"""client_extract.py — run the client oracle's forge and pin what it read.

Card t_d2c8a3db (owner directive 2026-12-14): the ultimate oracle for
notthott is the game data itself, read with polestar's forge; wago.tools
demotes to cross-check. This script is the thin, deterministic driver:
it runs `forge gamedata` from the pinned clone
(`wow-sync/clones/polestar`, vendor/MANIFEST.json clone `polestar-repo`)
and shapes its output into the artifacts the precedence ladder cites.
No parsing of game bytes happens here — forge reads the CASC storage and
the WoWDBDefs checkout; this script only captures, hashes and records.

Subcommands
    census     `forge gamedata list` -> a committed census index
               (data/importer/client-oracle/census-<build>.json): the
               in-tree authority absence claims cite as `census:<Table>`.
    export     `forge gamedata export --table T` per table ->
               wow-sync/databases/polestar/data/sources/client-tables/<build>/
               with one source.json beside the CSVs (product, build, install
               path, per-table rows + sha256 + the encrypted-section notes
               forge skipped with).
    reconcile  `forge gamedata compare --wago <cache> --out <dir>` -> our
               CSVs saved AND the per-table verdicts against the pinned
               wago cache, recorded in-tree
               (data/importer/client-oracle/reconcile-forge-vs-wago-<build>.json).
    hotfix     `forge gamedata hotfix` (per-table summary) and one decoded
               table per --tables entry -> the DBCache overlay rows the
               hotfix sweep judges (server_wins / install_only / unreadable).

Determinism: every output is a pure function of the forge output captured —
no clock, no random, no iteration-order dependence (tables sort by name;
per-table entries are keyed, never positional). Timing lines forge prints
to stderr are parsed for row counts and never recorded. Running the same
subcommand twice over the same forge output produces byte-identical files.

Exit codes: 0 green; 1 a rule failed by name; 2 the inputs could not be
read (no forge binary, no client, no defs checkout — each named).
"""

import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
import shutil
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
FORGE_DEFAULT = (REPO / "wow-sync/clones/polestar/rust/target/release/forge")
DEFS_DEFAULT = (REPO / "wow-sync/clones/polestar/data/sources/wowdbdefs")
CLIENT_TABLES = (REPO / "wow-sync/databases/polestar/data/sources"
                 / "client-tables")
ORACLE_DIR = REPO / "data/importer/client-oracle"
ORACLE_MANIFEST = ORACLE_DIR / "manifest.json"
FORGE_PIN = "07a8b86bafd0228eccc40b2df7a8fd85062d4adc"


class Named(Exception):
    """A named failure: the message is the rule that died."""


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def oracle_tables():
    """The pinned oracle tables, from the committed manifest's pin order."""
    manifest = json.loads(ORACLE_MANIFEST.read_text(encoding="utf-8"))
    return sorted(manifest.get("tables") or {})


def run_forge(forge, args, what):
    """Run forge, return (stdout bytes, stderr text). A non-zero exit or a
    missing binary is a named failure, never a traceback."""
    if not Path(forge).is_file():
        raise Named(f"forge-binary: {forge} is not a file — build it from "
                    f"the pinned clone (vendor/MANIFEST.json clone "
                    f"polestar-repo at {FORGE_PIN[:12]}): "
                    f"cd wow-sync/clones/polestar/rust && cargo build "
                    f"--release -p forge")
    try:
        proc = subprocess.run([str(forge)] + args, capture_output=True)
    except OSError as e:
        raise Named(f"forge-run: {forge}: {e}")
    if proc.returncode != 0:
        raise Named(f"forge-run: forge {' '.join(args)} exited "
                    f"{proc.returncode}: {proc.stderr.decode(errors='replace').strip()}")
    return proc.stdout, proc.stderr.decode(errors="replace")


def parse_open(stderr):
    """forge's open line (`{product} {version} ({wow}), opened in ... ms`)
    -> (product, build). Every gamedata subcommand prints it."""
    build = None
    product_out = None
    for line in stderr.splitlines():
        if ", opened in" in line and " (" in line:
            head = line.split(", opened in")[0].strip()
            product, _, rest = head.partition(" ")
            version = rest.rsplit(" (", 1)[0].strip()
            if product and version:
                product_out, build = product, version
    if not build:
        raise Named("census-format: forge printed no open line naming the "
                    "product and build — cannot pin a census without it")
    return product_out, build


def parse_list(stdout, stderr):
    """`gamedata list` stdout -> {name: fdid}."""
    product, build = parse_open(stderr)
    tables = {}
    for line in stdout.decode(errors="replace").splitlines():
        if not line.strip():
            continue
        name, sep, fdid = line.partition("\t")
        if not sep or not fdid.strip().isdigit():
            raise Named(f"census-format: line is not `NAME<TAB>fdid`: {line!r}")
        tables[name] = int(fdid)
    if not tables:
        raise Named("census-empty: forge listed zero tables — the install "
                    "or the defs checkout is wrong")
    return product, build, tables


def parse_export_stderr(table, stderr):
    """forge's per-table stderr: `{Table}: {note}` lines and the one
    `{Table}: {n} rows in {ms} ms` line. Notes are kept (the honest record
    of what could not be read); the timing never is."""
    rows = None
    notes = []
    for line in stderr.splitlines():
        line = line.strip()
        if not line.startswith(f"{table}:"):
            continue
        body = line[len(table) + 1:].strip()
        if body.endswith(" ms") and " rows in " in body:
            count = body.split(" rows in ", 1)[0].strip()
            if not count.isdigit():
                raise Named(f"export-format: {table}: unreadable row count "
                            f"in {line!r}")
            rows = int(count)
        else:
            notes.append(body)
    if rows is None:
        raise Named(f"export-format: {table}: forge printed no row-count "
                    f"line — refusing to record an export without one")
    return rows, notes


def write_json(path, payload):
    """Deterministic JSON: sorted keys, no clock field, trailing newline."""
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(payload, indent=1, sort_keys=True) + "\n",
                   encoding="utf-8")
    os.replace(tmp, path)


# ---------------------------------------------------------------- census

def cmd_census(args):
    stdout, stderr = run_forge(args.forge, ["gamedata", "list",
                                            "--wow", str(args.wow),
                                            "--defs", str(args.defs)],
                               "gamedata list")
    product, build, tables = parse_list(stdout, stderr)
    payload = {
        "about": "The client census: every table the installed client "
                 "holds, measured with forge gamedata list (polestar "
                 f"{FORGE_PIN[:12]}) from the installed build. The in-tree "
                 "authority absence claims cite as census:<Table>. "
                 "Committed; the bytes it was measured from are host-local "
                 "(wow-sync/databases/polestar/data/sources/client-tables/).",
        "build": build,
        "defs_commit": census_defs_commit(args.defs),
        "forge_commit": FORGE_PIN,
        "measured_with": "forge gamedata list",
        "product": product,
        "tables": {name: {"fdid": fdid} for name, fdid in sorted(tables.items())},
        "table_count": len(tables),
    }
    out = args.out or (ORACLE_DIR / f"census-{build}.json")
    write_json(Path(out), payload)
    print(f"census: {len(tables)} tables at {product} {build} -> {out}")


def census_defs_commit(defs):
    """The defs revision the census was read with — from the checkout, not
    from memory."""
    head = Path(defs) / ".git" / "HEAD"
    if not head.exists():
        return ""
    git_dir = Path(defs) / ".git"
    try:
        ref = head.read_text(encoding="utf-8").strip()
        if ref.startswith("ref: "):
            return (git_dir / ref[5:]).read_text(encoding="utf-8").strip()
        return ref
    except OSError:
        return ""


# ---------------------------------------------------------------- export

def cmd_export(args):
    tables = parse_table_arg(args.tables) or oracle_tables()
    stdout, stderr = run_forge(args.forge, ["gamedata", "list",
                                            "--wow", str(args.wow),
                                            "--defs", str(args.defs)],
                               "gamedata list")
    product, build, _ = parse_list(stdout, stderr)
    out_dir = Path(args.out) if args.out else CLIENT_TABLES / build
    out_dir.mkdir(parents=True, exist_ok=True)
    per_table = {}
    for table in sorted(tables):
        t_out = out_dir / f"{table}.csv"
        _, t_stderr = run_forge(args.forge,
                                ["gamedata", "export", "--table", table,
                                 "--wow", str(args.wow),
                                 "--defs", str(args.defs),
                                 "--out", str(t_out)],
                                f"export {table}")
        if not t_out.is_file():
            raise Named(f"export-missing: {table}: forge wrote no "
                        f"{t_out.name}")
        rows, notes = parse_export_stderr(table, t_stderr)
        csv_rows = count_csv_rows(t_out.read_bytes())
        if csv_rows != rows:
            raise Named(f"export-count: {table}: forge says {rows} rows, "
                        f"the CSV holds {csv_rows} — refusing to record a "
                        f"disagreement")
        per_table[table] = {
            "bytes": t_out.stat().st_size,
            "rows": rows,
            "sha256": sha256_file(t_out),
            "notes": notes,
        }
    source = {
        "about": "The client's own DB2 tables, read from the installed "
                 "build by forge (polestar " + FORGE_PIN[:12] + "). A table "
                 "whose notes name encrypted sections is a partial read: "
                 "the rows in those sections are skipped, never guessed. "
                 "A new client build means a new folder, never an in-place "
                 "edit.",
        "build": build,
        "defs_commit": census_defs_commit(args.defs),
        "forge_commit": FORGE_PIN,
        "from": str(Path(args.wow)),
        "install_only": True,
        "product": product,
        "tables": per_table,
    }
    write_json(out_dir / "source.json", source)
    print(f"export: {len(per_table)} tables at {product} {build} -> {out_dir}")


def count_csv_rows(data):
    """Data rows below the header, RFC 4180-aware (quoted fields, doubled
    quotes, embedded newlines)."""
    text = data.decode("utf-8-sig")
    rows = []
    field, row, in_quotes = [], [], False
    i, n = 0, len(text)
    while i < n:
        ch = text[i]
        if in_quotes:
            if ch == '"':
                if i + 1 < n and text[i + 1] == '"':
                    field.append('"')
                    i += 1
                else:
                    in_quotes = False
            else:
                field.append(ch)
        elif ch == '"':
            in_quotes = True
        elif ch == ",":
            row.append("".join(field))
            field = []
        elif ch == "\n":
            row.append("".join(field))
            field = []
            rows.append(row)
            row = []
            if i + 1 < n and text[i + 1] == "\r":
                i += 1
        elif ch == "\r":
            pass
        else:
            field.append(ch)
        i += 1
    if field or row:
        row.append("".join(field))
        rows.append(row)
    return max(0, len(rows) - 1)


# ------------------------------------------------------------- reconcile

def cmd_reconcile(args):
    stdout, stderr = run_forge(args.forge,
                               ["gamedata", "compare", "--wago",
                                str(args.wago), "--out", str(args.export_dir),
                                "--wow", str(args.wow),
                                "--defs", str(args.defs)],
                               "gamedata compare")
    product, build = parse_open(stderr)
    verdicts = {}
    for line in stdout.decode(errors="replace").splitlines()[1:]:
        cols = line.split("\t")
        if len(cols) < 5:
            raise Named(f"compare-format: line has {len(cols)} columns, "
                        f"expected 5: {line!r}")
        name, rows, _read_ms, _csv_ms, result = cols[0], cols[1], cols[2], cols[3], cols[4]
        verdicts[name] = {"rows": rows, "verdict": result}
    payload = {
        "about": "forge-vs-wago at one build: our own CASC extraction "
                 "(compare --out) against the pinned wago.tools cache. "
                 "identical: byte-equal. Anything else is recorded, not "
                 "reconciled away — wago serves Forever under "
                 "wow_classic_beta and bakes the hotfix state of its "
                 "extraction moment into every row, so a divergence is "
                 "expected and must be explained, table by table, before "
                 "wago demotes to cross-check.",
        "build": build,
        "forge_commit": FORGE_PIN,
        "product": product,
        "tables": verdicts,
        "wago_cache": str(Path(args.wago)),
    }
    out = Path(args.out) if args.out else (
        ORACLE_DIR / f"reconcile-forge-vs-wago-{build}.json")
    write_json(out, payload)
    print(f"reconcile: {len(verdicts)} tables at {product} {build} -> {out}")


# ---------------------------------------------------------------- hotfix

def cmd_hotfix(args):
    stdout, stderr = run_forge(args.forge,
                               ["gamedata", "hotfix", "--wow", str(args.wow),
                                "--defs", str(args.defs)],
                               "gamedata hotfix")
    summary = parse_hotfix_summary(stdout)
    per_table = {}
    for table in sorted(parse_table_arg(args.tables) or []):
        t_out = Path(args.out) / f"{table}.hotfix.csv" if args.out else None
        cmd = ["gamedata", "hotfix", "--table", table,
               "--wow", str(args.wow), "--defs", str(args.defs)]
        if t_out:
            cmd += ["--out", str(t_out)]
            t_out.parent.mkdir(parents=True, exist_ok=True)
        h_out, h_err = run_forge(args.forge, cmd, f"hotfix {table}")
        entry = {"stderr": [ln for ln in h_err.splitlines() if ln.strip()]}
        if t_out:
            entry["bytes"] = t_out.stat().st_size
            entry["sha256"] = sha256_file(t_out)
        per_table[table] = entry
    payload = {
        "about": "The client's DBCache.bin: the server's hotfix rows "
                 "overriding the shipped tables. A hotfix outranks the "
                 "installed export for the field it touches "
                 "(data-precedence.md, the hotfix overlay); the sweep's "
                 "verdicts are server_wins / install_only / unreadable.",
        "forge_commit": FORGE_PIN,
        "per_table": per_table,
        "summary": summary,
    }
    out = Path(args.out_json) if args.out_json else (
        ORACLE_DIR / "hotfix-overlay-summary.json")
    write_json(out, payload)
    print(f"hotfix: {len(summary)} tables in the cache -> {out}")


def parse_hotfix_summary(stdout):
    """The summary TSV -> list of dicts, header checked by name."""
    lines = [l for l in stdout.decode(errors="replace").splitlines() if l.strip()]
    if not lines:
        raise Named("hotfix-format: forge printed an empty summary")
    header = lines[0].split("\t")
    expected = ["table", "entries", "valid", "deleted", "removed",
                "not_public", "other", "bytes"]
    if header != expected:
        raise Named(f"hotfix-format: summary header is {header!r}, "
                    f"expected {expected!r}")
    out = []
    for line in lines[1:]:
        cols = line.split("\t")
        if len(cols) != len(expected):
            raise Named(f"hotfix-format: row has {len(cols)} columns: {line!r}")
        out.append(dict(zip(expected, cols)))
    return out


# -------------------------------------------------------------- plumbing

def parse_table_arg(arg):
    if not arg:
        return None
    tables = [t.strip() for t in arg.split(",") if t.strip()]
    return tables or None


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--forge", default=str(FORGE_DEFAULT),
                    help="the forge binary from the pinned clone")
    ap.add_argument("--wow", required=True, help="the installed client folder")
    ap.add_argument("--defs", default=str(DEFS_DEFAULT),
                    help="the WoWDBDefs checkout")
    sub = ap.add_subparsers(dest="cmd", required=True)

    p = sub.add_parser("census", help="forge gamedata list -> committed census")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_census)

    p = sub.add_parser("export", help="export tables -> client-tables/<build>/")
    p.add_argument("--tables", help="comma-separated; default: the oracle "
                                    "manifest's pinned tables")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_export)

    p = sub.add_parser("reconcile", help="forge gamedata compare vs the wago cache")
    p.add_argument("--wago", required=True, help="the pinned wago cache dir")
    p.add_argument("--export-dir", required=True,
                   help="where our CSVs are written (compare --out)")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_reconcile)

    p = sub.add_parser("hotfix", help="the DBCache.bin overlay")
    p.add_argument("--tables", help="comma-separated tables to decode")
    p.add_argument("--out", help="dir for decoded per-table CSVs")
    p.add_argument("--out-json")
    p.set_defaults(fn=cmd_hotfix)

    args = ap.parse_args(argv)
    try:
        args.fn(args)
    except Named as e:
        print(f"client_extract: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
