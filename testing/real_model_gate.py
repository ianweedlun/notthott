#!/usr/bin/env python3
"""The real-model gate: the full real render against the model of record.

CI cannot run this (wow-sync/ is host-local and the full render is ~569 MB),
which is exactly why the contract job runs the fixture baseline instead.
The real pinning lives here and in the deploy recipe: every real page is
checked against the read model it was rendered from — no committed golden,
because the full corpus is not committable and the old 76-page "real"
baseline was not coherent (23 fixture ids do not exist in the corpus,
spells 500-505 are fixture-only).

Usage:
    python3 testing/real_model_gate.py \
        --model wow-sync/databases/recipes/wow-forever-db/wow_read.db \
        --dist /path/to/real-render

    # or render the model first (--professions-map is required by the
    # renderer; the pinned 1.60.1.71346 export is the default when present):
    python3 testing/real_model_gate.py --model .../wow_read.db --render \
        --out /tmp/real-dist --professions-map .../wago-cache/1.60.1.71346/SkillLine.csv

Refuses by name when handed the fixture model (build 1.60.1.71139 or a
corpus under 1,000 items) — the real gate must not be able to pass on a
fixture build.
"""

import argparse
import os
import subprocess
import sys
from pathlib import Path

from gates_common import REPO_ROOT as REPO
FIXTURE_BUILD = "1.60.1.71139"       # testing/fixtures/item-slice/make_kb.py
MIN_REAL_ITEMS = 1000


def model_meta(model: Path) -> dict:
    import sqlite3
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        meta = dict(conn.execute("select key, value from read_model_meta").fetchall())
        items = conn.execute(
            "select count(*) from r_items where name is not null").fetchone()[0]
    finally:
        conn.close()
    return {"build": meta.get("build"), "built_at": meta.get("built_at"),
            "source_sha256": meta.get("source_sha256"),
            "npc_world_db_sha256": meta.get("npc_world_db_sha256"),
            "items": items}


def guard(model: Path) -> dict:
    meta = model_meta(model)
    if meta["build"] == FIXTURE_BUILD or meta["items"] < MIN_REAL_ITEMS:
        print(f"REAL_MODEL_GATE REFUSED: {model} is the fixture model "
              f"(build {meta['build']}, {meta['items']} named items), not the "
              f"real read model (build != {FIXTURE_BUILD} and >= "
              f"{MIN_REAL_ITEMS} items). The real gate must run against the "
              f"model of record, not the fixture.")
        sys.exit(1)
    return meta


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--model", required=True, type=Path)
    ap.add_argument("--dist", type=Path, help="a render of --model")
    ap.add_argument("--report", type=Path,
                    help="the bake run report the dist was rendered from "
                         "(default: wow-sync/router/data/asset-renders.json "
                         "above the model, when present) — page_gate cross-checks "
                         "every page against its report why")
    ap.add_argument("--render", action="store_true", help="render --model to --out first")
    ap.add_argument("--out", type=Path)
    ap.add_argument("--professions-map", type=Path)
    ap.add_argument("--skip-page-gate", action="store_true",
                    help="the lane already ran page_gate; skip this internal copy")
    args = ap.parse_args()

    meta = guard(args.model)
    print(f"REAL_MODEL_GATE: model {args.model} build {meta['build']} "
          f"built_at {meta['built_at']} ({meta['items']} named items)")

    dist = args.dist
    if args.render:
        if not args.out:
            print("REAL_MODEL_GATE: --render needs --out", file=sys.stderr)
            return 2
        pmap = args.professions_map
        if pmap is None:
            candidate = (REPO / "wow-sync/databases/recipes/wago-cache/1.60.1.71346/SkillLine.csv")
            pmap = candidate if candidate.is_file() else None
        if pmap is None:
            print("REAL_MODEL_GATE: --professions-map is required (the renderer "
                  "refuses to render professions without it)", file=sys.stderr)
            return 2
        proc = subprocess.run(
            ["cargo", "run", "--quiet", "--locked", "--",
             "--read-model", str(args.model), "--out", str(args.out),
             "--professions-map", str(pmap)],
            cwd=REPO / "site/render", capture_output=True, text=True)
        if proc.returncode != 0:
            print("REAL_MODEL_GATE FAIL render:", proc.stderr.strip())
            return 3
        dist = args.out
    if dist is None:
        print("REAL_MODEL_GATE: --dist or --render is required", file=sys.stderr)
        return 2

    report = args.report
    if report is None:
        # The bake's report sits above the model in the real corpus layout
        # (wow-sync/router/data/asset-renders.json); use it when it is there
        # so the full-scale gate runs the report cross-check too. Absent is
        # not an error: a cold tree has no report to cross-check against.
        for parent in args.model.parents:
            candidate = parent / "router/data/asset-renders.json"
            if candidate.is_file():
                report = candidate
                break

    failures = 0
    for gate in ("testing/item_page_gate.py", "testing/page_gate.py"):
        if args.skip_page_gate and gate.endswith("page_gate.py"):
            # The lane runs page_gate explicitly — on the target tree for a
            # pr-head, with the bake report — so this internal copy must not
            # veto a target its own gate has already blessed. Without this
            # skip the lane's explicit gate and this one would disagree.
            continue
        cmd = [sys.executable, str(REPO / gate), "--model", str(args.model),
               "--dist", str(dist)]
        if gate.endswith("page_gate.py") and report is not None:
            cmd += ["--report", str(report)]
        proc = subprocess.run(cmd, capture_output=True, text=True)
        print(proc.stdout.strip())
        if proc.returncode != 0:
            failures += 1
    # The tier rule must run on the shipped tree, not on the fixture baseline:
    # point precedence_gate at the real render and let it read that instead.
    proc = subprocess.run(
        [sys.executable, str(REPO / "testing/precedence_gate.py")],
        capture_output=True, text=True,
        env=dict(os.environ, NOTTHOTT_PRECEDENCE_GOLDEN=str(dist),
                 # The world DB rows carry the DB file sha as their only pin;
                 # the gate verifies it against the model's own value so a
                 # forged sha still fails (precedence_gate.py).
                 NOTTHOTT_WORLD_DB_SHA256=(
                     meta.get("npc_world_db_sha256")
                     or meta.get("source_sha256")
                     or ""
                 )))
    print(proc.stdout.strip())
    if proc.returncode != 0:
        failures += 1
    if failures:
        print(f"REAL_MODEL_GATE FAIL: {failures} supplied-tree gate(s) red on the real build")
        return 1
    print("REAL_MODEL_GATE OK: every real page checked against the model of record "
          "(no committed golden — the full corpus is not committable)")
    return 0


if __name__ == "__main__":
    sys.exit(main())