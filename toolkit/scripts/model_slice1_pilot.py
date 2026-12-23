#!/usr/bin/env python3
"""3D Slice 1a measured pilot (MODEL-VIEWER-BRIEF §4, card t_5bcd2924).

Bounded measurement pass, NOT the full 1,500 batch (that is Slice 1b):

  lists     deterministic first-set FDID lists (1,000 item + 500 creature)
  probe     >=20-FDID CASC sample check against the installed client
            (exporter-as-CASC-reader probe to a scratch dir, discarded)
  pilot     export the first 50 item FDIDs sequentially via hated-wow-mcp
            wow_model_export (glb, animations=false) into the durable store
  parallel  2-worker vs 1-worker wall-clock test on the first 12 pilot FDIDs
            (re-export to scratch only; the staged sequential files are kept)
  validate  @gltf-transform/cli validate every staged pilot GLB (0 errors);
            repairs the known dangling-material exporter defect the same way
            Slice 0 did, recording pre-repair sha256
  manifest  extend <store>/manifest.json (schema notthott-model-manifest/1)
            with the Slice 1a rows, casc_check, stats and caps; the existing
            "models" dict shape the toolkit serves is preserved

Usage:
  python3 scripts/model_slice1_pilot.py lists|probe|pilot|parallel|validate|manifest \
      [--db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite] \
      [--store /home/ian/notthott-artifacts/models-71542]

Requires the `mcp` python SDK for probe/pilot/parallel (system python has it;
the toolkit .venv does not need it). Asset bytes never enter git: everything
written here lands in the durable store outside the repo.
"""
from __future__ import annotations

import argparse
import asyncio
import hashlib
import json
import os
import re
import shutil
import sqlite3
import statistics
import struct
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path

BUILD = "1.60.1.71542"
BUILD_KEY = "8974db196b2e67b4609f41ce1a88f552"
CDN_CONFIG = "923911cd4be5bfb5bda70fb7d1faef6d"
WOW_INSTALL_PATH = "/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft"
PER_ASSET_MAX = 52_428_800   # 50 MB
BATCH_MAX = 4_294_967_296    # 4 GB
BASE_ROW_RULE = ("lowest FileDataID with LodCount=0 per (ModelResourcesID, slot); "
                 "never stack LODs; exclude ModelResourcesID=0")

# --- deterministic first-set selection (brief §4 table) ---------------------
# Item universe = union of both documented paths (reproduces the brief's
# measured 4,877 all-LOD FDIDs exactly; see MODEL-VIEWER-BRIEF §2.3):
#   appearance: ItemModifiedAppearance -> ItemAppearance -> ItemDisplayInfo
#               -> ModelFileData on ModelResourcesID in (_0, _1)
#   direct:     Item.ID = ItemDisplayInfo.ID -> ModelFileData on _0
#               (the path behind the brief's "2,279 items -> 1,958 FDIDs")
# Selection then applies LodCount=0, ModelResourcesID<>0, distinct FileDataID
# ordered by (ModelResourcesID, FileDataID), limit 1,000.
ITEM_PAIRS_SQL = """
select distinct m.ModelResourcesID, m.FileDataID from (
  select ima.ItemID as item_id, d.ModelResourcesID_0 as mr, d.ModelResourcesID_1 as mr1, d.ID as did
    from ItemModifiedAppearance ima
    join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
    join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID
) x join ModelFileData m on m.ModelResourcesID in (x.mr, x.mr1)
where m.ModelResourcesID <> 0 {lod}
union
select distinct m.ModelResourcesID, m.FileDataID
  from Item i join ItemDisplayInfo d on d.ID = i.ID
  join ModelFileData m on m.ModelResourcesID = d.ModelResourcesID_0
where m.ModelResourcesID <> 0 {lod}
"""
CREATURE_SQL = ("select FileDataID from CreatureModelData where FileDataID <> 0 "
                "group by FileDataID order by FileDataID")


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def sha256_file(p: Path) -> str:
    h = hashlib.sha256()
    with p.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def item_pairs(conn: sqlite3.Connection, lod0_only: bool) -> list[tuple[int, int]]:
    lod = "and m.LodCount = 0" if lod0_only else ""
    sql = ITEM_PAIRS_SQL.format(lod=lod) + " order by 1, 2"
    return [(int(r[0]), int(r[1])) for r in conn.execute(sql)]


def write_lists(conn: sqlite3.Connection, store: Path, db_path: Path) -> dict:
    pairs = item_pairs(conn, True)
    item_fdids = [fdid for _, fdid in pairs[:1000]]
    creature_fdids = [int(r[0]) for r in conn.execute(CREATURE_SQL + " limit 500")]
    (store / "first-set-item-fdids.txt").write_text(
        "".join(f"{f}\n" for f in item_fdids), encoding="utf-8")
    (store / "first-set-creature-fdids.txt").write_text(
        "".join(f"{f}\n" for f in creature_fdids), encoding="utf-8")
    meta = {
        "generated_at": now_iso(),
        "card": "t_5bcd2924",
        "build": BUILD, "build_key": BUILD_KEY, "locale": "enUS", "layer": "base",
        "source_db": db_path.name,
        "source_sha256": sha256_file(db_path),
        "item_rule": ("distinct FileDataID from the union of the appearance chain "
                      "(ItemModifiedAppearance->ItemAppearance->ItemDisplayInfo->"
                      "ModelFileData on ModelResourcesID_0/_1) and the direct path "
                      "(Item.ID=ItemDisplayInfo.ID->ModelFileData on _0), LodCount=0, "
                      "ModelResourcesID<>0, ordered by (ModelResourcesID, FileDataID), limit 1000"),
        "creature_rule": ("distinct CreatureModelData.FileDataID <> 0 ordered by "
                          "FileDataID, limit 500"),
        "item_universe_all_lod_fdids": len({fd for _, fd in item_pairs(conn, False)}),
        "item_universe_lod0_fdids": len({fd for _, fd in pairs}),
        "creature_universe_fdids": int(conn.execute(
            "select count(distinct FileDataID) from CreatureModelData where FileDataID<>0").fetchone()[0]),
        "item_first_set_count": len(item_fdids),
        "creature_first_set_count": len(creature_fdids),
        "item_first_set_sha256": sha256_file(store / "first-set-item-fdids.txt"),
        "creature_first_set_sha256": sha256_file(store / "first-set-creature-fdids.txt"),
        "fixture_item_19019_fdid": 148234,
        "fixture_item_148234_rank_in_item_first_set": (item_fdids.index(148234) + 1) if 148234 in item_fdids else None,
        "fixture_creature_2671_fdid": 126061,
        "fixture_creature_126061_rank_in_creature_first_set": (creature_fdids.index(126061) + 1) if 126061 in creature_fdids else None,
    }
    (store / "first-set-meta.json").write_text(json.dumps(meta, indent=1), encoding="utf-8")
    print(json.dumps(meta, indent=1))
    return meta


def read_list(store: Path, name: str) -> list[int]:
    return [int(x) for x in (store / name).read_text().split()]


# --- MCP export driver --------------------------------------------------------
def mcp_params():
    from mcp import StdioServerParameters
    env = dict(os.environ)
    env["WOW_INSTALL_PATH"] = WOW_INSTALL_PATH
    return StdioServerParameters(command="npx", args=["-y", "hated-wow-mcp"], env=env)


async def export_one(session, fdid: int, out_dir: Path) -> dict:
    out_dir.mkdir(parents=True, exist_ok=True)
    t0 = time.monotonic()
    try:
        res = await session.call_tool("wow_model_export", {
            "model": fdid, "outputDir": str(out_dir),
            "format": "glb", "animations": False})
        wall = time.monotonic() - t0
        text = "\n".join(getattr(c, "text", "") for c in (res.content or []))
        is_error = bool(getattr(res, "isError", False))
    except Exception as exc:  # recorded, never raised
        return {"fdid": fdid, "ok": False, "wall_seconds": round(time.monotonic() - t0, 3),
                "error": f"{type(exc).__name__}: {exc}"}
    if is_error or "Exported" not in text:
        return {"fdid": fdid, "ok": False, "wall_seconds": round(wall, 3), "text": text[:500]}
    glbs = sorted(out_dir.rglob("*.glb"))
    if not glbs:
        return {"fdid": fdid, "ok": False, "wall_seconds": round(wall, 3),
                "text": f"no .glb written; exporter said: {text[:300]}"}
    glb = glbs[0]
    rel = glb.relative_to(out_dir)
    # client path = the exporter-mirrored path under out_dir with .glb -> .m2
    parts = rel.parts
    source_path = "/".join(parts)[:-4] + ".m2" if parts and parts[-1].endswith(".glb") else str(rel)
    return {"fdid": fdid, "ok": True, "wall_seconds": round(wall, 3),
            "glb_path": str(glb), "source_path": source_path, "text": text[:300]}


async def run_exports(fdids: list[int], out_root: Path, workers: int) -> list[dict]:
    """workers MCP server processes; each fdid exported exactly once."""
    from mcp import ClientSession
    from mcp.client.stdio import stdio_client
    results: dict[int, dict] = {}
    shards: list[list[int]] = [fdids[i::workers] for i in range(workers)]

    async def worker(shard: list[int]) -> None:
        if not shard:
            return
        async with stdio_client(mcp_params()) as (read, write):
            async with ClientSession(read, write) as session:
                await session.initialize()
                for fdid in shard:
                    r = await export_one(session, fdid, out_root / str(fdid))
                    results[fdid] = r
                    print(f"worker export fdid={fdid} ok={r['ok']} wall={r['wall_seconds']}s", flush=True)

    t0 = time.monotonic()
    await asyncio.gather(*(worker(s) for s in shards))
    total = round(time.monotonic() - t0, 3)
    out = [results[f] for f in fdids if f in results]
    for r in out:
        r["batch_total_seconds"] = total
        r["workers"] = workers
    return out


# --- CASC probe ---------------------------------------------------------------
def cascade_sample(store: Path) -> list[dict]:
    items = read_list(store, "first-set-item-fdids.txt")
    creatures = read_list(store, "first-set-creature-fdids.txt")
    sample: list[dict] = []
    # deterministic strata: evenly spaced ranks across each first set,
    # head/tail ranks, both Slice-0 fixtures, and high-LodCount controls are
    # not in the LOD0 sets, so LOD strata = head-of-set (multi-FDID MR cluster)
    # vs tail; quality/size strata are only observable post-export, so the
    # sample also spans first/middle/last pilot assets.
    for rank in (1, 125, 250, 375, 500, 625, 750, 875, 1000):
        sample.append({"fdid": items[rank - 1], "kind": "item",
                       "stratum": f"item-rank-{rank}"})
    for rank in (1, 63, 125, 188, 250, 313, 375, 438, 500):
        sample.append({"fdid": creatures[rank - 1], "kind": "creature",
                       "stratum": f"creature-rank-{rank}"})
    sample.append({"fdid": 148234, "kind": "item", "stratum": "fixture-item-19019"})
    sample.append({"fdid": 126061, "kind": "creature", "stratum": "fixture-npc-2671"})
    sample.append({"fdid": items[0], "kind": "item", "stratum": "pilot-first"})
    sample.append({"fdid": items[49], "kind": "item", "stratum": "pilot-last"})
    seen: set[int] = set()
    uniq = []
    for s in sample:
        if s["fdid"] not in seen:
            seen.add(s["fdid"])
            uniq.append(s)
    return uniq


def cmd_probe(store: Path) -> dict:
    sample = cascade_sample(store)
    scratch = store / ".probe-scratch"
    print(f"probe sample={len(sample)}", flush=True)
    results = asyncio.run(run_exports([s["fdid"] for s in sample], scratch, workers=1))
    by_fdid = {r["fdid"]: r for r in results}
    rows = []
    for s in sample:
        r = by_fdid.get(s["fdid"], {})
        rows.append({**s, "found": bool(r.get("ok")),
                     "bytes": Path(r["glb_path"]).stat().st_size if r.get("ok") else 0,
                     "source_path": r.get("source_path", ""),
                     "wall_seconds": r.get("wall_seconds")})
    found = sum(1 for r in rows if r["found"])
    check = {
        "sample": len(rows), "found": found, "missing": len(rows) - found,
        "method": ("hated-wow-mcp 0.10.1 wow_model_export (wow.export 0.2.19) opening the "
                   "installed local CASC at WOW_INSTALL_PATH by FileDataID, format glb, "
                   "animations=false, output to a scratch dir; found = exporter opened the "
                   "FDID in CASC and wrote a .glb. The MCP files-index (community listfile, "
                   "interface-only unless synced) was NOT used for existence."),
        "build": BUILD, "build_key": BUILD_KEY, "cdn_config": CDN_CONFIG,
        "checked_at": now_iso(), "rows": rows,
    }
    (store / "casc-check-1a.json").write_text(json.dumps(check, indent=1), encoding="utf-8")
    shutil.rmtree(scratch, ignore_errors=True)
    print(json.dumps({k: check[k] for k in ("sample", "found", "missing")}))
    return check


# --- pilot export -------------------------------------------------------------
def cmd_pilot(store: Path) -> dict:
    fdids = read_list(store, "first-set-item-fdids.txt")[:50]
    pilot_result_path = store / "pilot-results.json"
    done: dict[int, dict] = {}
    if pilot_result_path.exists():
        done = {int(r["fdid"]): r for r in json.loads(pilot_result_path.read_text())}
    todo = [f for f in fdids if not ((store / f"{f}.glb").exists() and f in done and done[f].get("ok"))]
    print(f"pilot assets={len(fdids)} todo={len(todo)}", flush=True)
    if todo:
        new = asyncio.run(run_exports(todo, store / ".pilot-scratch", workers=1))
        for r in new:
            fdid = r["fdid"]
            if r.get("ok"):
                src = Path(r["glb_path"])
                dst = store / f"{fdid}.glb"
                shutil.copyfile(src, dst)
                r = {**r, "staged_file": dst.name, "bytes": dst.stat().st_size,
                     "sha256": sha256_file(dst)}
            done[fdid] = r
            pilot_result_path.write_text(
                json.dumps([done[f] for f in fdids if f in done], indent=1), encoding="utf-8")
        shutil.rmtree(store / ".pilot-scratch", ignore_errors=True)
    rows = [done[f] for f in fdids if f in done]
    s = stats_for(store, rows)
    print(json.dumps(s, indent=1))
    return s


def stats_for(store: Path, pilot_rows: list[dict]) -> dict:
    ok = [r for r in pilot_rows if r.get("ok")]
    walls = [r["wall_seconds"] for r in ok]
    sizes = [r["bytes"] for r in ok]
    def pct(data: list[float], p: float) -> float:
        if not data:
            return 0.0
        s = sorted(data)
        k = max(0, min(len(s) - 1, int(round((p / 100) * (len(s) - 1)))))
        return s[k]
    return {
        "requested": len(pilot_rows),
        "exported": len(ok),
        "export_failed": len(pilot_rows) - len(ok),
        "failed_fdids": [r["fdid"] for r in pilot_rows if not r.get("ok")],
        "wall_seconds_mean": round(statistics.fmean(walls), 3) if walls else 0,
        "wall_seconds_median": round(statistics.median(walls), 3) if walls else 0,
        "wall_seconds_first_call_incl_startup": walls[0] if walls else 0,
        "bytes_mean": round(statistics.fmean(sizes), 1) if sizes else 0,
        "bytes_median": pct(sizes, 50),
        "bytes_p95": pct(sizes, 95),
        "bytes_min": min(sizes) if sizes else 0,
        "bytes_max": max(sizes) if sizes else 0,
        "bytes_total": sum(sizes),
        "per_asset_over_50mb": [r["fdid"] for r in ok if r["bytes"] > PER_ASSET_MAX],
        "batch_over_4gb": sum(sizes) > BATCH_MAX,
    }


# --- parallelism test ---------------------------------------------------------
def cmd_parallel(store: Path) -> dict:
    fdids = read_list(store, "first-set-item-fdids.txt")[:12]
    scratch = store / ".parallel-scratch"
    par = asyncio.run(run_exports(fdids, scratch, workers=2))
    par_total = par[0]["batch_total_seconds"] if par else 0
    pilot_rows = {int(r["fdid"]): r for r in json.loads((store / "pilot-results.json").read_text())}
    seq_walls = [pilot_rows[f]["wall_seconds"] for f in fdids if pilot_rows.get(f, {}).get("ok")]
    seq_total = round(sum(seq_walls), 3)
    par_walls = [r["wall_seconds"] for r in par if r.get("ok")]
    result = {
        "assets": fdids,
        "workers_compared": [1, 2],
        "sequential_total_seconds_sum_of_per_asset_walls": seq_total,
        "sequential_first_asset_wall_incl_server_startup_seconds": seq_walls[0] if seq_walls else 0,
        "parallel2_total_seconds": par_total,
        "parallel2_per_asset_wall_mean": round(statistics.fmean(par_walls), 3) if par_walls else 0,
        "parallel2_exported": sum(1 for r in par if r.get("ok")),
        "speedup_2workers_vs_1_on_same_12": round(seq_total / par_total, 3) if par_total else 0,
        "note": ("sequential total = sum of the staged pilot's per-asset MCP call walls for "
                 "the same 12 FDIDs (one server, includes first-call storage-open in asset 1); "
                 "parallel total = wall clock of 2 MCP server processes on the same 12 FDIDs "
                 "split round-robin. Re-exports went to scratch and were discarded."),
        "measured_at": now_iso(),
    }
    (store / "parallelism-1a.json").write_text(json.dumps(result, indent=1), encoding="utf-8")
    shutil.rmtree(scratch, ignore_errors=True)
    print(json.dumps(result, indent=1))
    return result


# --- GLB inspection / validation ---------------------------------------------
def glb_json(path: Path) -> dict:
    data = path.read_bytes()
    if data[:4] != b"glTF":
        raise ValueError("not a GLB")
    clen, _ctype = struct.unpack_from("<I4s", data, 12)
    return json.loads(data[20:20 + clen])


def glb_stats(path: Path) -> dict:
    g = glb_json(path)
    indices = triangles = 0
    for mesh in g.get("meshes", []):
        for prim in mesh.get("primitives", []):
            acc = g["accessors"][prim["indices"]] if "indices" in prim else None
            if acc and prim.get("mode", 4) == 4:
                indices += acc["count"]
                triangles += acc["count"] // 3
    return {"triangles": triangles, "indices": indices,
            "materials": len(g.get("materials", [])),
            "textures": len(g.get("textures", [])), "images": len(g.get("images", [])),
            "meshes": len(g.get("meshes", [])), "nodes": len(g.get("nodes", [])),
            "primitives": sum(len(m.get("primitives", [])) for m in g.get("meshes", []))}


def repair_dangling_material(path: Path) -> tuple[str, str] | None:
    """Slice-0 precedent: exporter emits primitive material:0 with no materials
    array. Removing the dangling index changes no geometry; returns
    (pre_repair_sha256, note) or None when not applicable."""
    g = glb_json(path)
    if g.get("materials"):
        return None
    prims = [p for m in g.get("meshes", []) for p in m.get("primitives", [])]
    if not any("material" in p for p in prims):
        return None
    pre_sha = sha256_file(path)
    raw = path.read_bytes()
    clen = struct.unpack_from("<I", raw, 12)[0]
    doc = json.loads(raw[20:20 + clen])
    for mesh in doc.get("meshes", []):
        for prim in mesh.get("primitives", []):
            prim.pop("material", None)
    new_json = json.dumps(doc, separators=(",", ":")).encode()
    new_json += b" " * ((4 - len(new_json) % 4) % 4)
    out = bytearray(raw[:20])
    struct.pack_into("<I", out, 12, len(new_json))
    out += new_json
    out += raw[20 + clen:]
    struct.pack_into("<I", out, 8, len(out))
    path.write_bytes(bytes(out))
    return pre_sha, ("exporter emitted primitive material:0 with no materials section; "
                     "removed dangling index (Slice-0 repair), pre-repair sha256 recorded")


def run_validator(path: Path) -> dict:
    proc = subprocess.run(["npx", "-y", "@gltf-transform/cli", "validate", str(path)],
                          capture_output=True, text=True, timeout=300)
    out = proc.stdout + proc.stderr
    errors = 0 if "No errors found." in out else None
    issues: list[str] = []
    if errors is None:
        # count ERROR-section code rows; fall back to exit code semantics
        m = re.search(r"ERROR(.*?)(?:WARNING|HINT|\Z)", out, re.S)
        section = m.group(1) if m else out
        codes = re.findall(r"│\s*([A-Z][A-Z0-9_]+)\s*│", section)
        errors = len(codes) if codes else (1 if proc.returncode != 0 else 0)
        issues = codes
    warn_section = ""
    m = re.search(r"WARNING(.*?)(?:\n INFO|\n HINT|\Z)", out, re.S)
    if m:
        warn_section = m.group(1)
    warnings = sorted({f"{c} {p}".strip() for c, p in
                       re.findall(r"│\s*([A-Z][A-Z0-9_]+)\s*│[^│]*│\s*\d\s*│\s*([^│]+?)\s*│", warn_section)})
    return {"tool": "@gltf-transform/cli validate", "errors": errors,
            "warnings": warnings, "error_codes": issues, "exit_code": proc.returncode,
            "date": datetime.now(timezone.utc).strftime("%Y-%m-%d")}


def cmd_validate(store: Path) -> dict:
    rows = json.loads((store / "pilot-results.json").read_text())
    results = []
    for r in rows:
        fdid = r["fdid"]
        if not r.get("ok"):
            results.append({"fdid": fdid, "status": "export-failed"})
            continue
        path = store / f"{fdid}.glb"
        v = run_validator(path)
        notes = []
        if v["errors"]:
            rep = repair_dangling_material(path)
            if rep:
                pre_sha, note = rep
                notes.append(note)
                r["pre_repair_sha256"] = pre_sha
                r["bytes"] = path.stat().st_size
                r["sha256"] = sha256_file(path)
                v = run_validator(path)
        st = glb_stats(path)
        results.append({"fdid": fdid, "status": "exported" if v["errors"] == 0 else "export-failed",
                        "validation": v, "stats": st, "repair_notes": notes,
                        "pre_repair_sha256": r.get("pre_repair_sha256"),
                        "bytes": path.stat().st_size, "sha256": sha256_file(path)})
        print(f"validate fdid={fdid} errors={v['errors']} warnings={len(v['warnings'])}", flush=True)
    (store / "pilot-validation.json").write_text(json.dumps(results, indent=1), encoding="utf-8")
    # refresh pilot-results with post-repair bytes/sha where repaired
    by_fdid = {r["fdid"]: r for r in results}
    for r in rows:
        if r["fdid"] in by_fdid and by_fdid[r["fdid"]].get("sha256"):
            r["bytes"] = by_fdid[r["fdid"]]["bytes"]
            r["sha256"] = by_fdid[r["fdid"]]["sha256"]
            if by_fdid[r["fdid"]].get("repair_notes"):
                r["pre_repair_sha256"] = by_fdid[r["fdid"]].get("pre_repair_sha256")
    (store / "pilot-results.json").write_text(json.dumps(rows, indent=1), encoding="utf-8")
    summary = {"validated": len(results),
               "zero_errors": sum(1 for r in results if r.get("validation", {}).get("errors") == 0),
               "failed": [r["fdid"] for r in results if r.get("status") != "exported"]}
    print(json.dumps(summary))
    return summary


# --- entities (FDID -> items / creature rows) ---------------------------------
def entities_for_items(conn: sqlite3.Connection, fdids: list[int]) -> dict[int, list[dict]]:
    out: dict[int, list[dict]] = {f: [] for f in fdids}
    q = """
    select distinct m.FileDataID, ima.ItemID, ia.ItemDisplayInfoID, d.ModelResourcesID_0, d.ModelResourcesID_1
    from ItemModifiedAppearance ima
    join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
    join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID
    join ModelFileData m on m.ModelResourcesID in (d.ModelResourcesID_0, d.ModelResourcesID_1)
    where m.ModelResourcesID <> 0 and m.LodCount = 0 and m.FileDataID in (%s)
    """ % ",".join(map(str, fdids))
    seen = set()
    for fdid, item_id, did, mr0, mr1 in conn.execute(q):
        key = (fdid, item_id, did)
        if key in seen:
            continue
        seen.add(key)
        out[int(fdid)].append({"table": "ItemModifiedAppearance", "item_id": int(item_id),
                                "item_display_info_id": int(did),
                                "model_resources_id": int(mr0 if mr0 else mr1)})
    q2 = """
    select distinct m.FileDataID, i.ID, d.ID, d.ModelResourcesID_0
    from Item i join ItemDisplayInfo d on d.ID = i.ID
    join ModelFileData m on m.ModelResourcesID = d.ModelResourcesID_0
    where m.ModelResourcesID <> 0 and m.LodCount = 0 and m.FileDataID in (%s)
    """ % ",".join(map(str, fdids))
    for fdid, item_id, did, mr0 in conn.execute(q2):
        key = (int(fdid), int(item_id), int(did))
        if key in seen:
            continue
        seen.add(key)
        out[int(fdid)].append({"table": "Item (direct ID=ItemDisplayInfo.ID)",
                                "item_id": int(item_id), "item_display_info_id": int(did),
                                "model_resources_id": int(mr0)})
    for v in out.values():
        v.sort(key=lambda e: (e["item_id"], e["item_display_info_id"]))
    return out


# --- manifest -----------------------------------------------------------------
def cmd_manifest(conn: sqlite3.Connection, store: Path, db_path: Path) -> dict:
    manifest_path = store / "manifest.json"
    manifest = json.loads(manifest_path.read_text()) if manifest_path.exists() else {}
    models = manifest.setdefault("models", {})
    pilot_rows = json.loads((store / "pilot-results.json").read_text())
    validation = {r["fdid"]: r for r in json.loads((store / "pilot-validation.json").read_text())}
    pilot_fdids = [r["fdid"] for r in pilot_rows if r.get("ok")]
    entities = entities_for_items(conn, pilot_fdids) if pilot_fdids else {}
    for r in pilot_rows:
        fdid = r["fdid"]
        if not r.get("ok"):
            continue
        path = store / f"{fdid}.glb"
        vrow = validation.get(fdid, {})
        notes = "; ".join(vrow.get("repair_notes", []))
        if r.get("pre_repair_sha256") and "pre-repair" not in notes:
            notes = (notes + f" pre-repair sha256={r['pre_repair_sha256']}").strip("; ")
        models[str(fdid)] = {
            "fdid": fdid, "name": Path(r.get("source_path", f"{fdid}.m2")).name,
            "kind": "m2", "source_path": r.get("source_path", ""),
            "format": "glb", "file": f"{fdid}.glb",
            "files": [{"name": f"{fdid}.glb", "role": "model",
                       "bytes": path.stat().st_size, "sha256": sha256_file(path)}],
            "bytes": path.stat().st_size, "sha256": sha256_file(path),
            "status": "exported" if vrow.get("status") == "exported" else "export-failed",
            "build_pin": f"build={BUILD} locale=enUS layer=base",
            "entities": entities.get(fdid, []),
            "exported_with": {"hated-wow-mcp": "0.10.1", "wow-export": "0.2.19",
                              "animations": False},
            "generator": "hated-wow-mcp v0.2.19 hated-wow-mcp [headless]",
            "wall_seconds": r.get("wall_seconds"),
            "validation": vrow.get("validation"),
            "exported_at": now_iso(),
            "notes": notes,
            **{k: vrow.get("stats", {}).get(k) for k in ("triangles", "indices", "materials", "textures", "meshes", "nodes", "primitives")},
        }
    casc = json.loads((store / "casc-check-1a.json").read_text())
    parallel = json.loads((store / "parallelism-1a.json").read_text())
    meta = json.loads((store / "first-set-meta.json").read_text())
    stats = stats_for(store, pilot_rows)
    exported_pilot = [r for r in pilot_rows if r.get("ok") and validation.get(r["fdid"], {}).get("status") == "exported"]
    store_bytes = sum(p.stat().st_size for p in store.iterdir() if p.is_file())
    manifest.update({
        "schema": "notthott-model-manifest/1",
        "build": BUILD, "build_key": BUILD_KEY, "cdn_config": CDN_CONFIG,
        "locale": "enUS", "layer": "base", "product": "wowf",
        "source_db": db_path.name, "source_sha256": sha256_file(db_path),
        "base_row_rule": BASE_ROW_RULE,
        "tools": {"hated-wow-mcp": "0.10.1", "wow-export": "0.2.19",
                  "validator": "@gltf-transform/cli 4.5.1"},
        "casc_check": {"sample": casc["sample"], "found": casc["found"],
                       "missing": casc["missing"], "method": casc["method"],
                       "build": casc["build"], "checked_at": casc["checked_at"],
                       "rows_file": "casc-check-1a.json"},
        "size_budget": {"per_asset_max_bytes": PER_ASSET_MAX,
                        "batch_max_bytes": BATCH_MAX,
                        "measured_store_bytes": store_bytes,
                        "pilot_bytes_total": stats["bytes_total"]},
        "counts": {"requested": stats["requested"], "exported": len(exported_pilot),
                   "no-model-in-client": 0, "no-model-in-export": 0,
                   "export-failed": stats["requested"] - len(exported_pilot),
                   "scope": "Slice 1a pilot (first 50 item FDIDs of the 1,000-item first set)"},
        "first_set": {
            "requested": 1500, "item": 1000, "creature": 500,
            "item_list": "first-set-item-fdids.txt", "creature_list": "first-set-creature-fdids.txt",
            "item_list_sha256": meta["item_first_set_sha256"],
            "creature_list_sha256": meta["creature_first_set_sha256"],
            "item_universe_lod0_fdids": meta["item_universe_lod0_fdids"],
            "item_universe_all_lod_fdids": meta["item_universe_all_lod_fdids"],
            "creature_universe_fdids": meta["creature_universe_fdids"],
            "exported_so_far_in_first_set": None,  # filled below
        },
        "slice1a": {
            "card": "t_5bcd2924", "date": datetime.now(timezone.utc).strftime("%Y-%m-%d"),
            "requested": stats["requested"], "exported": len(exported_pilot),
            "export_failed_fdids": [r["fdid"] for r in pilot_rows
                                    if not (r.get("ok") and validation.get(r["fdid"], {}).get("status") == "exported")],
            "stats": stats, "parallelism": parallel,
            "per_asset_wall_seconds": {str(r["fdid"]): r.get("wall_seconds") for r in pilot_rows},
        },
        "regenerate": ("python3 toolkit/scripts/model_slice1_pilot.py lists "
                       f"--db {db_path} --store {store}  # then probe/pilot/parallel/validate/manifest; "
                       "Slice 1b extends pilot to the full first-set lists"),
    })
    # first-set exported so far: pilot 50 (if validated) + slice-0 fixtures in-set
    in_set = set(read_list(store, "first-set-item-fdids.txt")) | set(read_list(store, "first-set-creature-fdids.txt"))
    exported_in_set = {r["fdid"] for r in exported_pilot} | ({148234, 126061} & in_set)
    manifest["first_set"]["exported_so_far_in_first_set"] = len(exported_in_set)
    manifest["first_set"]["pending"] = 1500 - len(exported_in_set)
    manifest_path.write_text(json.dumps(manifest, indent=1), encoding="utf-8")
    # keep the file ending convention of the pre-existing manifest (no trailing newline churn irrelevant)
    print(json.dumps({"counts": manifest["counts"],
                      "first_set_exported_so_far": manifest["first_set"]["exported_so_far_in_first_set"],
                      "casc": [casc["found"], casc["missing"]],
                      "speedup": parallel["speedup_2workers_vs_1_on_same_12"]}, indent=1))
    return manifest


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("command", choices=["lists", "probe", "pilot", "parallel", "validate", "manifest"])
    ap.add_argument("--db", default="/home/ian/notthott-data/wowf-1.60.1.71542.sqlite")
    ap.add_argument("--store", default="/home/ian/notthott-artifacts/models-71542")
    a = ap.parse_args(argv)
    store = Path(a.store); store.mkdir(parents=True, exist_ok=True)
    db_path = Path(a.db)
    if a.command == "lists":
        conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
        try:
            write_lists(conn, store, db_path)
        finally:
            conn.close()
    elif a.command == "probe":
        cmd_probe(store)
    elif a.command == "pilot":
        cmd_pilot(store)
    elif a.command == "parallel":
        cmd_parallel(store)
    elif a.command == "validate":
        cmd_validate(store)
    elif a.command == "manifest":
        conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
        try:
            cmd_manifest(conn, store, db_path)
        finally:
            conn.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
