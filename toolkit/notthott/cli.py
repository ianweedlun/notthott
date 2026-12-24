"""Command-line interface: read-only single-record lookups and a manifest.

There is deliberately no bulk/export command: the public product is display-only
and the spike DBs are private. The write commands, ``world-import`` and
``import-polestar``, ``import-foreverdb``,
build *private* world-layer SQLite files from external checkouts/packages;
they do not export client data.
"""

from __future__ import annotations

import argparse
import json
import sqlite3
import sys
from pathlib import Path
from typing import Any

from . import ask, fts, gaps as gaps_mod
from . import annot_cjber, annot_foreverdb, diff_exports, manifest, oracle, rare_annotation, schema, server, world_blizzardapi, world_eglink, world_polestar


def _dump(obj: Any) -> None:
    print(json.dumps(obj, indent=2, ensure_ascii=False))


def _build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="notthott", description="Notthott read-only toolkit spike")
    sub = p.add_subparsers(dest="command", required=True)

    pm = sub.add_parser("manifest", help="print a canonical manifest for a local export")
    pm.add_argument("--db", required=True, help="path to the SQLite export")
    pm.add_argument("--summary", help="optional JSON with runtime/storage/skipped/key/error counters")

    pi = sub.add_parser("item", help="read one item by ID")
    pi.add_argument("--db", required=True, help="path to the SQLite export")
    pi.add_argument("id", type=int)

    ps = sub.add_parser("spell", help="read one spell by ID")
    ps.add_argument("--db", required=True, help="path to the SQLite export")
    ps.add_argument("id", type=int)

    pk = sub.add_parser("ask", help="ask a deterministic item/spell question")
    pk.add_argument("--db", required=True, help="path to the SQLite export")
    pk.add_argument("query")
    pk.add_argument(
        "--session",
        default=None,
        help="optional JSON session file to load and update (follow-ups/corrections)",
    )
    pk.add_argument(
        "--world-db",
        default=None,
        help="optional world-layer SQLite (read-only; enables the area intent)",
    )

    pg = sub.add_parser("gaps", help="list the gap registry")
    pg.add_argument("--status", help="filter by status (e.g. open, accepted, tool-limitation)")

    ps = sub.add_parser("serve", help="serve the local read-only vertical slice")
    ps.add_argument("--db", required=True, help="path to the SQLite export")
    ps.add_argument("--host", default="127.0.0.1", help="bind host (default: localhost)")
    ps.add_argument("--port", type=int, default=8000, help="bind port (default: 8000)")
    ps.add_argument("--audit", default="corrections.jsonl", help="correction audit log path")
    ps.add_argument("--log", default="", help="structured JSONL access log path (default: stderr)")
    ps.add_argument("--secondary-db", default=None, help="optional second read-only export for stale/conflict checks")
    ps.add_argument("--fts-db", default=None, help="optional FTS5 sidecar index for capped search")
    ps.add_argument("--world-db", default=None, help="optional QuestieDB world-layer SQLite (read-only; enables quest detail)")
    ps.add_argument("--oracle", dest="oracle_db", default=None, help="optional Oracle synthesis SQLite (read-only; quest/NPC/object pages+API read synthesised fields instead of the world layer)")
    ps.add_argument("--icons-dir", default=None, help="optional directory of <fileDataID>.png icons served same-origin at /icons/ (display-only client art; default none)")
    ps.add_argument("--models-dir", default="/home/ian/notthott-artifacts/models-71542", help="model sidecar directory (manifest.json + exported model files) served same-origin at /model-files/ (read-only, manifest-gated, display-only; default: %(default)s)")
    ps.add_argument("--polestar-db", default=None, help="optional world:polestar SQLite (read-only; quest guide structure/rewards; env NOTTHOTT_POLESTAR_DB)")
    ps.add_argument("--eglink-db", default=None, help="optional world:eglink SQLite (read-only; quest guide text/money; env NOTTHOTT_EGLINK_DB)")
    ps.add_argument("--annot-db", default=None, help="optional annot:cjber SQLite (read-only; dungeon entrance pins on zone maps; env NOTTHOTT_ANNOT_DB)")
    ps.add_argument("--annot-foreverdb-db", dest="annot_foreverdb_db", default=None, help="optional annot:foreverdb-addon SQLite (read-only; vendor-depth layer 2; env NOTTHOTT_ANNOT_FOREVERDB_DB)")
    ps.add_argument("--map-art-dir", default=None, help="optional display-only zone map art sidecar (outside repo) served same-origin at /map-art/; default none (schematic fallback)")
    ps.add_argument(
        "--rate-limits",
        default=None,
        help='optional JSON object of route->requests per 60s (load-test/ops override; defaults are the shipped per-IP limits)',
    )
    ps.add_argument(
        "--diff-db",
        default=None,
        help="optional private diff SQLite (read-only; enables /diff + /api/v1/diff*; default: none -> 503 on those routes)",
    )
    ps.add_argument(
        "--diff-policy",
        choices=("live_only", "live_vs_era"),
        default=None,
        help="diff publication policy (owner ruling D1); a diff is served only under an explicit policy (default: none -> /diff 503)",
    )
    ps.add_argument(
        "--release-index",
        default=None,
        help="optional private data-release metadata JSON (vYYYY.M.P releases; default: none -> /data-releases 503; malformed index fails startup)",
    )
    ps.add_argument(
        "--pin-check",
        choices=("flag", "strict"),
        default="flag",
        help="boot pin check policy against the attached release index (default: flag — serve and flag a mismatch; strict — exit 2 before bind on a confirmed pin mismatch)",
    )

    si = sub.add_parser("search-index", help="build an optional FTS5 sidecar for capped search")
    si.add_argument("--db", required=True, help="path to the SQLite export")
    si.add_argument("--out", required=True, help="path to the writable FTS5 sidecar database")

    pw = sub.add_parser(
        "world-import",
        help="import QuestieDB Forever world data into a private SQLite file",
    )
    pw.add_argument(
        "--source-dir",
        default="/home/ian/notthott-external/questiedb",
        help="external QuestieDB checkout (default: %(default)s)",
    )
    pw.add_argument(
        "--out",
        default=None,
        help="output SQLite path (default: /home/ian/notthott-data/world-questie-<short-sha>-v2.sqlite)",
    )
    pw.add_argument(
        "--source-commit",
        default=None,
        help="override the QuestieDB commit recorded as provenance (default: git HEAD of --source-dir)",
    )
    pw.add_argument(
        "--client-db",
        default=None,
        help="optional client export SQLite to cross-check IDs against (coverage report)",
    )
    pw.add_argument(
        "--retrieved-at",
        default=None,
        help="ISO timestamp recorded as retrieved_at (default: now, UTC)",
    )

    pp = sub.add_parser(
        "import-polestar",
        help="import a pinned Polestar forever-db package into a private SQLite file",
    )
    pp.add_argument(
        "--package",
        default=world_polestar.DEFAULT_PACKAGE_DIR,
        help="external forever-db package directory (default: %(default)s)",
    )
    pp.add_argument("--out", required=True, help="output SQLite path (outside the repo)")
    pp.add_argument(
        "--source-commit",
        default=None,
        help="release-tag commit recorded as provenance (default: the pinned data-v2026.12.1 commit)",
    )
    pp.add_argument(
        "--retrieved-at",
        default=None,
        help="ISO timestamp recorded as retrieved_at (default: now, UTC)",
    )

    pe = sub.add_parser(
        "import-eglink",
        help="import a pinned EG Link output snapshot into a private SQLite file",
    )
    pe.add_argument(
        "--src",
        default=world_eglink.DEFAULT_SRC_DIR,
        help="directory holding the 27 snapshot JSON files + index.json (default: %(default)s)",
    )
    pe.add_argument(
        "--out",
        default=world_eglink.DEFAULT_OUT_PATH,
        help="output SQLite path, outside the repo (default: %(default)s)",
    )
    pe.add_argument(
        "--source-commit",
        default=None,
        help="EG Link commit recorded as provenance (default: the pinned 36695d33 commit)",
    )
    pe.add_argument(
        "--manifest-sha256",
        default=None,
        help="expected snapshot manifest sha256 (default: the pinned b839a133 hash)",
    )
    pe.add_argument(
        "--retrieved-at",
        default=None,
        help="ISO timestamp recorded as retrieved_at (default: now, UTC)",
    )

    pf = sub.add_parser(
        "import-foreverdb",
        help="import the named ForeverDB addon delta subset into a private SQLite file",
    )
    pf.add_argument(
        "--src",
        default=annot_foreverdb.DEFAULT_SRC,
        help="external forever.json.gz artifact (default: %(default)s)",
    )
    pf.add_argument(
        "--out",
        default=annot_foreverdb.default_out_path(),
        help="output SQLite path, outside the repo (default: %(default)s)",
    )
    pf.add_argument(
        "--source-commit",
        default=None,
        help="commit recorded as provenance (default: the pinned c739c0ab commit)",
    )
    pf.add_argument(
        "--expected-sha256",
        default=annot_foreverdb.EXPECTED_SHA256,
        help="expected artifact sha256 (default: the pinned 939f51a1 hash)",
    )
    pf.add_argument(
        "--expected-data-hash",
        default=annot_foreverdb.DATA_HASH,
        help="expected meta.hash (default: the pinned 0c26da723291724e)",
    )
    pf.add_argument(
        "--expected-meta-build",
        default=annot_foreverdb.META_BUILD,
        help="expected meta.build (default: the pinned 2026-12-22)",
    )
    pf.add_argument(
        "--retrieved-at",
        default=None,
        help="ISO timestamp recorded as retrieved_at (default: now, UTC)",
    )
    pr = sub.add_parser(
        "rare-annotation",
        help="build the pinned community:foreverdb rarenpc annotation into a private SQLite (headless; --dry-run only prints the denominator table)",
    )
    pr.add_argument(
        "--src",
        default=rare_annotation.DEFAULT_SRC,
        help="external forever.json.gz artifact (default: %(default)s)",
    )
    pr.add_argument(
        "--out",
        default=rare_annotation.default_out_path(),
        help="output SQLite path, outside the repo (default: %(default)s)",
    )
    pr.add_argument(
        "--client-db",
        default=rare_annotation.DEFAULT_CLIENT_DB,
        help="pinned client export SQLite (default: %(default)s)",
    )
    pr.add_argument(
        "--questie-db",
        default=rare_annotation.DEFAULT_QUESTIE_DB,
        help="world:questie SQLite (default: %(default)s)",
    )
    pr.add_argument(
        "--polestar-db",
        default=rare_annotation.DEFAULT_POLESTAR_DB,
        help="world:polestar SQLite (default: %(default)s)",
    )
    pr.add_argument(
        "--oracle-db",
        default=rare_annotation.DEFAULT_ORACLE_DB,
        help="oracle SQLite (default: %(default)s)",
    )
    pr.add_argument(
        "--expected-sha256",
        default=rare_annotation.EXPECTED_SHA256,
        help="expected artifact sha256 (default: the pinned 939f51a1 hash)",
    )
    pr.add_argument(
        "--manifest",
        default=None,
        help="optional JSON manifest path to write (pin metadata + counts + IDs)",
    )
    pr.add_argument(
        "--retrieved-at",
        default=None,
        help="ISO timestamp recorded as retrieved_at (default: now, UTC)",
    )
    pr.add_argument(
        "--dry-run",
        action="store_true",
        help="print the denominator table and validate counts; write nothing",
    )
    pc = sub.add_parser(
        "import-cjber",
        help="import the five cjber annotation layers into a private SQLite file",
    )
    pc.add_argument(
        "--src-dir",
        default=annot_cjber.DEFAULT_SRC_DIR,
        help="directory holding the skillup-forever/tweaks-forever clones (default: %(default)s)",
    )
    pc.add_argument(
        "--client-db",
        default=annot_cjber.DEFAULT_CLIENT_DB,
        help="pinned client export SQLite to validate against (default: %(default)s)",
    )
    pc.add_argument(
        "--out",
        default=str(annot_cjber.default_out_path()),
        help="output SQLite path, outside the repo (default: %(default)s)",
    )
    pc.add_argument(
        "--retrieved-at",
        default=None,
        help="ISO timestamp recorded as retrieved_at (default: now, UTC)",
    )

    pd = sub.add_parser(
        "diff-exports",
        help="deterministic per-record diff of two client exports into a private SQLite + JSON report",
    )
    pd.add_argument("--live", required=True, help="live (Forever) export SQLite (read-only)")
    pd.add_argument("--era", required=True, help="Classic Era export SQLite (read-only)")
    pd.add_argument("--out", required=True, help="private diff SQLite to write")
    pd.add_argument("--report-json", required=True, help="JSON report to write")
    oracle.add_parser(sub)

    pb = sub.add_parser(
        "import-blizzardapi",
        help="private pilot: import Blizzard API static sets into a private SQLite (build-guarded)",
    )
    pb.add_argument("--out", required=True, help="private output SQLite path (outside the repo)")
    pb.add_argument("--cache-dir", required=True, help="private response cache directory (outside the repo)")
    pb.add_argument("--rps", type=float, default=world_blizzardapi.DEFAULT_RPS,
                    help="max requests per second (default: %(default)s)")
    pb.add_argument("--retrieved-at", default=None,
                    help="ISO timestamp anchoring retrieved_at for live fetches (default: now, UTC)")
    return p


def main(argv: list[str] | None = None) -> int:
    args = _build_parser().parse_args(argv)

    if args.command == "serve":
        return server.serve(args)

    if args.command == "search-index":
        try:
            _dump(fts.build_index(args.db, args.out))
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: cannot build search index: {exc}", file=sys.stderr)
            return 2

    if args.command == "world-import":
        from . import world_questie

        try:
            commit = world_questie.resolve_source_commit(
                Path(args.source_dir), args.source_commit
            )
            out = args.out or str(world_questie.default_out_path(commit))
            _dump(
                world_questie.import_world(
                    args.source_dir,
                    out,
                    source_commit=commit,
                    retrieved_at=args.retrieved_at,
                    client_db=args.client_db,
                )
            )
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: world-import failed: {exc}", file=sys.stderr)
            return 2

    if args.command == "import-polestar":
        try:
            _dump(
                world_polestar.import_polestar(
                    args.package,
                    args.out,
                    source_commit=args.source_commit,
                    retrieved_at=args.retrieved_at,
                )
            )
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: import-polestar failed: {exc}", file=sys.stderr)
            return 2

    if args.command == "import-eglink":
        try:
            _dump(
                world_eglink.import_eglink(
                    args.src,
                    args.out,
                    source_commit=args.source_commit,
                    manifest_sha256=args.manifest_sha256,
                    retrieved_at=args.retrieved_at,
                )
            )
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: import-eglink failed: {exc}", file=sys.stderr)
            return 2

    if args.command == "import-foreverdb":
        try:
            _dump(
                annot_foreverdb.import_foreverdb(
                    args.src,
                    args.out,
                    source_commit=args.source_commit,
                    expected_sha256=args.expected_sha256,
                    expected_data_hash=args.expected_data_hash,
                    expected_build=args.expected_meta_build,
                    retrieved_at=args.retrieved_at,
                )
            )
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: import-foreverdb failed: {exc}", file=sys.stderr)
            return 2

    if args.command == "rare-annotation":
        try:
            report = rare_annotation.build_rare_annotation(
                args.src,
                args.out,
                client_db=args.client_db,
                questie_db=args.questie_db,
                polestar_db=args.polestar_db,
                oracle_db=args.oracle_db,
                expected_sha256=args.expected_sha256,
                retrieved_at=args.retrieved_at,
                dry_run=args.dry_run,
                manifest_out=args.manifest,
            )
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: rare-annotation failed: {exc}", file=sys.stderr)
            return 2
        for row in report["denominators"]:
            print(f"{row['label']}: {row['value']}")
        _dump(report)
        return 0

    if args.command == "import-cjber":
        try:
            _dump(
                annot_cjber.import_cjber(
                    args.src_dir,
                    args.out,
                    client_db=args.client_db,
                    retrieved_at=args.retrieved_at,
                )
            )
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: import-cjber failed: {exc}", file=sys.stderr)
            return 2

    if args.command == "import-blizzardapi":
        try:
            _dump(
                world_blizzardapi.import_blizzardapi(
                    args.out,
                    args.cache_dir,
                    rps=args.rps,
                    retrieved_at=args.retrieved_at,
                )
            )
            return 0
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: import-blizzardapi failed: {exc}", file=sys.stderr)
            return 2

    if args.command == "diff-exports":
        try:
            report = diff_exports.run_diff(args.live, args.era, args.out, args.report_json)
        except (OSError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: diff-exports failed: {exc}", file=sys.stderr)
            return 2
        _dump({
            "tables": report["tables"],
            "kinds": {k: v["counts"] for k, v in report["kinds"].items()},
            "runtime_seconds": report["runtime_seconds"],
            "diff_sqlite_bytes": report["diff_sqlite_bytes"],
        })
        return 0

    if args.command == "oracle":
        paths = {
            "client": args.client, "questie": args.questie,
            "polestar": args.polestar, "eglink": args.eglink, "api": args.api,
            "annot": args.annot,
        }
        generated_at = args.generated_at or oracle._default_generated_at(
            {k: (Path(v) if v else None) for k, v in paths.items()})
        try:
            report = oracle.build_oracle(
                client=args.client, questie=args.questie,
                polestar=args.polestar, eglink=args.eglink, api=args.api,
                rare=args.rare, annot=args.annot,
                out=args.out, generated_at=generated_at)
        except (OSError, OverflowError, sqlite3.Error, ValueError) as exc:
            print(f"notthott: oracle build failed: {exc}", file=sys.stderr)
            return 2
        _dump(report)
        return 0

    if args.command == "gaps":
        gs = gaps_mod.load_gaps()
        if args.status:
            gs = [g for g in gs if g["status"] == args.status]
        _dump(gs)
        return 0

    if args.command == "ask":
        try:
            conn = schema.connect(args.db)
        except sqlite3.Error as exc:
            print(f"notthott: cannot open {args.db}: {exc}", file=sys.stderr)
            return 2
        try:
            state = None
            if args.session:
                session_path = Path(args.session)
                if session_path.exists():
                    try:
                        state = json.loads(session_path.read_text(encoding="utf-8"))
                    except (OSError, json.JSONDecodeError) as exc:
                        print(f"notthott: bad session {args.session}: {exc}", file=sys.stderr)
                        return 2
            world_conn = None
            if getattr(args, "world_db", None):
                try:
                    world_conn = sqlite3.connect(f"file:{args.world_db}?mode=ro", uri=True)
                    world_conn.row_factory = sqlite3.Row
                except sqlite3.Error as exc:
                    print(f"notthott: cannot open world db {args.world_db}: {exc}", file=sys.stderr)
                    return 2
            try:
                result = ask.ask(conn, args.query, state=state, world_conn=world_conn)
            finally:
                if world_conn is not None:
                    world_conn.close()
            if args.session:
                session_path.write_text(
                    json.dumps(result.get("session"), indent=2, ensure_ascii=False) + "\n",
                    encoding="utf-8",
                )
            _dump(result)
            return 0
        except sqlite3.Error as exc:
            print(f"notthott: query failed: {exc}", file=sys.stderr)
            return 2
        finally:
            conn.close()

    try:
        conn = schema.connect(args.db)
    except sqlite3.Error as exc:
        print(f"notthott: cannot open {args.db}: {exc}", file=sys.stderr)
        return 2

    try:
        if args.command == "manifest":
            summary = None
            if args.summary:
                try:
                    summary = json.loads(Path(args.summary).read_text(encoding="utf-8"))
                except (OSError, json.JSONDecodeError) as exc:
                    print(f"notthott: bad --summary: {exc}", file=sys.stderr)
                    return 2
            _dump(manifest.build_manifest(conn, summary))
            return 0

        rec = schema.item(conn, args.id) if args.command == "item" else schema.spell(conn, args.id)
        _dump(rec)
        return 3 if rec["availability"] == "not_available" else 0
    except sqlite3.Error as exc:
        print(f"notthott: query failed: {exc}", file=sys.stderr)
        return 2
    finally:
        conn.close()