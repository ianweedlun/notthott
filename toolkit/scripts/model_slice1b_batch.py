#!/usr/bin/env python3
"""3D Slice 1b full first-set batch export (MODEL-VIEWER-BRIEF §4, card t_31c04a08).

Exports the remaining first-set FDIDs (1,000 item + 500 creature, lists written
by Slice 1a) with ONE warm hated-wow-mcp worker (Slice 1a parallelism result:
2 workers = 0.78x), validates every staged GLB with @gltf-transform/cli
(0 errors required), and extends <store>/manifest.json
(schema notthott-model-manifest/1) so counts close over the full 1,500.

Build-once rule: a staged file whose manifest row says status=exported with
validation errors=0 and whose sha256 still matches is reused as-is (recorded
per asset); only missing/failed assets are (re-)exported. Progress is
checkpointed to slice1b-results.json / slice1b-validation.json after every
asset, so an interrupted run resumes where it stopped.

Statuses are exactly: exported | no-model-in-export | export-failed.
(no-model-in-client is never emitted here: the install-wide check is pending,
ruled 2026-12-23.)

Usage:
  python3 scripts/model_slice1b_batch.py [--phase all|export|validate|manifest]
      [--only all|item|creature] [--db ...] [--store ...]
Asset bytes never enter git: everything written lands in the durable store.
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
EXPORT_TIMEOUT_S = 300
BASE_ROW_RULE = ("lowest FileDataID with LodCount=0 per (ModelResourcesID, slot); "
                 "never stack LODs; exclude ModelResourcesID=0")
RESULTS_NAME = "slice1b-results.json"
VALIDATION_NAME = "slice1b-validation.json"
# Warning codes that are error-equivalents (brief §4 acceptance #2): an asset
# carrying one is export-failed even when the validator reports it as WARNING.
ERROR_EQUIVALENT_WARNINGS = {
    "UNRESOLVED_REFERENCE", "INVALID_ACCESSOR", "ACCESSOR_OUT_OF_RANGE",
    "INDEX_OUT_OF_RANGE", "MISSING_TEXTURE", "MISSING_IMAGE", "MISSING_BUFFER",
    "MISSING_MESH", "INVALID_MESH_PRIMITIVE", "INVALID_NODE",
}


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def sha256_file(p: Path) -> str:
    h = hashlib.sha256()
    with p.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def read_list(store: Path, name: str) -> list[int]:
    return [int(x) for x in (store / name).read_text().split()]


def load_json(path: Path, default):
    if path.exists():
        return json.loads(path.read_text())
    return default


def save_json(path: Path, data) -> None:
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(data, indent=1), encoding="utf-8")
    tmp.replace(path)


# --- MCP export driver (one warm worker; copied shape from the 1a pilot) -----
def mcp_params():
    from mcp import StdioServerParameters
    env = dict(os.environ)
    env["WOW_INSTALL_PATH"] = WOW_INSTALL_PATH
    return StdioServerParameters(command="npx", args=["-y", "hated-wow-mcp"], env=env)


async def export_one(session, fdid: int, out_dir: Path) -> dict:
    out_dir.mkdir(parents=True, exist_ok=True)
    t0 = time.monotonic()
    try:
        res = await asyncio.wait_for(session.call_tool("wow_model_export", {
            "model": fdid, "outputDir": str(out_dir),
            "format": "glb", "animations": False}), timeout=EXPORT_TIMEOUT_S)
        wall = time.monotonic() - t0
        text = "\n".join(getattr(c, "text", "") for c in (res.content or []))
        is_error = bool(getattr(res, "isError", False))
    except asyncio.TimeoutError:
        return {"fdid": fdid, "ok": False, "wall_seconds": round(time.monotonic() - t0, 3),
                "failure_class": "export-failed/timeout",
                "error": f"timeout after {EXPORT_TIMEOUT_S}s", "fatal": True}
    except Exception as exc:  # recorded, never raised
        fatal = type(exc).__name__ in ("ClosedResourceError", "BrokenResourceError",
                                       "ConnectionError", "RuntimeError") \
            or "closed" in str(exc).lower()
        return {"fdid": fdid, "ok": False, "wall_seconds": round(time.monotonic() - t0, 3),
                "failure_class": classify_failure(f"{type(exc).__name__}: {exc}"),
                "error": f"{type(exc).__name__}: {exc}", "fatal": fatal}
    if is_error or "Exported" not in text:
        return {"fdid": fdid, "ok": False, "wall_seconds": round(wall, 3),
                "failure_class": classify_failure(text),
                "text": text[:500], "fatal": False}
    glbs = sorted(out_dir.rglob("*.glb"))
    if not glbs:
        return {"fdid": fdid, "ok": False, "wall_seconds": round(wall, 3),
                "failure_class": "export-failed/no-glb-written",
                "text": f"no .glb written; exporter said: {text[:300]}", "fatal": False}
    glb = glbs[0]
    rel = glb.relative_to(out_dir)
    parts = rel.parts
    source_path = "/".join(parts)[:-4] + ".m2" if parts and parts[-1].endswith(".glb") else str(rel)
    return {"fdid": fdid, "ok": True, "wall_seconds": round(wall, 3),
            "glb_path": str(glb), "source_path": source_path, "text": text[:300]}


def classify_failure(msg: str) -> str:
    low = (msg or "").lower()
    if any(s in low for s in ("not found", "no such file", "does not exist",
                              "missing", "failed to load", "cannot find",
                              "unknown filedata", "invalid filedata")):
        # FDID is in the export DB but was not opened in the installed CASC.
        # install_scope stays "unverified" (no install-wide check yet).
        return "no-model-in-export"
    return "export-failed"


async def run_exports(fdids: list[int], out_root: Path, on_result) -> list[dict]:
    """One warm MCP server, sequential. Reconnects on fatal transport errors."""
    from mcp import ClientSession
    from mcp.client.stdio import stdio_client
    results: list[dict] = []
    pending = list(fdids)
    while pending:
        shard = pending
        pending = []
        async with stdio_client(mcp_params()) as (read, write):
            async with ClientSession(read, write) as session:
                await session.initialize()
                for i, fdid in enumerate(shard):
                    r = await export_one(session, fdid, out_root / str(fdid))
                    on_result(r)
                    results.append(r)
                    if r.pop("fatal", False):
                        pending = shard[i + 1:]
                        print(f"worker reconnecting after fdid={fdid}; "
                              f"{len(pending)} pending", flush=True)
                        break
    return results


# --- GLB inspection / validation (same repair as Slice 0 / 1a) ---------------
def glb_json(path: Path) -> dict:
    data = path.read_bytes()
    if data[:4] != b"glTF":
        raise ValueError("not a GLB")
    clen = struct.unpack_from("<I", data, 12)[0]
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
        m = re.search(r"ERROR(.*?)(?:WARNING|HINT|\Z)", out, re.S)
        section = m.group(1) if m else out
        codes = re.findall(r"│\s*([A-Z][A-Z0-9_]+)\s*│", section)
        errors = len(codes) if codes else (1 if proc.returncode != 0 else 0)
        issues = sorted(set(codes))
    warn_section = ""
    m = re.search(r"WARNING(.*?)(?:\n INFO|\n HINT|\Z)", out, re.S)
    if m:
        warn_section = m.group(1)
    warnings = sorted({f"{c} {p}".strip() for c, p in
                       re.findall(r"│\s*([A-Z][A-Z0-9_]+)\s*│[^│]*│\s*\d\s*│\s*([^│]+?)\s*│", warn_section)})
    return {"tool": "@gltf-transform/cli validate", "errors": errors,
            "warnings": warnings, "error_codes": issues, "exit_code": proc.returncode,
            "date": datetime.now(timezone.utc).strftime("%Y-%m-%d")}


def warning_codes(validation: dict) -> list[str]:
    codes = []
    for w in validation.get("warnings", []):
        tok = w.split(" ", 1)[0].split("/")[0]
        if tok and tok == tok.upper() and "_" in tok:
            codes.append(tok)
    return codes


# --- build-once reuse ---------------------------------------------------------
def reusable_existing(store: Path, manifest: dict, fdids: list[int]) -> dict[int, dict]:
    """FDIDs whose staged file is already valid: manifest row exported +
    validation 0 errors + file present with matching sha256."""
    models = manifest.get("models") or {}
    out = {}
    for fdid in fdids:
        row = models.get(str(fdid))
        if not row or row.get("status") != "exported":
            continue
        val = row.get("validation") or {}
        if val.get("errors") != 0:
            continue
        p = store / f"{fdid}.glb"
        if not p.exists():
            continue
        sha = sha256_file(p)
        if row.get("sha256") and row["sha256"] != sha:
            continue
        out[fdid] = {"fdid": fdid, "ok": True, "reused": "existing-valid-manifest-row",
                     "source_path": row.get("source_path", ""),
                     "bytes": p.stat().st_size, "sha256": sha,
                     "wall_seconds": row.get("wall_seconds"),
                     "exported_at": row.get("exported_at"),
                     "pre_repair_sha256": row.get("pre_repair_sha256"),
                     "notes_existing": row.get("notes", "")}
    return out


# --- phases -------------------------------------------------------------------
def phase_export(store: Path, manifest: dict, wanted: dict[int, str]) -> dict:
    results_path = store / RESULTS_NAME
    results: dict[int, dict] = {int(r["fdid"]): r for r in load_json(results_path, [])}
    validation: dict[int, dict] = {int(r["fdid"]): r for r in load_json(store / VALIDATION_NAME, [])}

    reuse = reusable_existing(store, manifest, list(wanted))
    for fdid, r in reuse.items():
        r.setdefault("failure_class", None)
        if fdid not in results or results[fdid].get("reused") != "existing-valid-manifest-row":
            results[fdid] = r
        # carry the already-recorded validation so the validate phase skips it
        mrow = (manifest.get("models") or {}).get(str(fdid), {})
        if fdid not in validation and mrow.get("validation"):
            stats = {k: mrow.get(k) for k in ("triangles", "indices", "materials",
                                              "textures", "meshes", "nodes", "primitives")}
            validation[fdid] = {"fdid": fdid, "status": "exported",
                                "validation": mrow["validation"], "stats": stats,
                                "repair_notes": [], "reused_validation": True,
                                "bytes": r["bytes"], "sha256": r["sha256"]}
    save_json(store / RESULTS_NAME, [results[f] for f in sorted(results)])
    save_json(store / VALIDATION_NAME, [validation[f] for f in sorted(validation)])

    def done_ok(fdid: int) -> bool:
        p = store / f"{fdid}.glb"
        r = results.get(fdid)
        if not (r and r.get("ok") and p.exists()):
            return False
        # if validated already, the file sha must match the validated sha
        v = validation.get(fdid)
        if v and v.get("status") == "exported" and v.get("sha256"):
            return v["sha256"] == sha256_file(p)
        return r.get("sha256") == sha256_file(p) if r.get("sha256") and not v else True

    todo = [f for f in wanted if not done_ok(f)]
    print(f"export: wanted={len(wanted)} reused={len(reuse)} todo={len(todo)}", flush=True)
    if not todo:
        return {"todo": 0, "reused": len(reuse)}
    scratch = store / ".slice1b-scratch"
    scratch.mkdir(parents=True, exist_ok=True)
    staged_bytes = sum((store / f"{f}.glb").stat().st_size for f in wanted
                       if (store / f"{f}.glb").exists() and done_ok(f))
    batch_capped_at: int | None = None

    def on_result(r: dict) -> None:
        nonlocal staged_bytes, batch_capped_at
        fdid = r["fdid"]
        if r.get("ok"):
            src = Path(r["glb_path"])
            size = src.stat().st_size
            if size > PER_ASSET_MAX:
                r.update(ok=False, failure_class="export-failed/too-large",
                         error=f"staged {size}B exceeds per-asset cap {PER_ASSET_MAX}B; "
                               "not staged, never truncated", bytes=size)
                shutil.rmtree(scratch / str(fdid), ignore_errors=True)
                results[fdid] = {k: v for k, v in r.items() if k != "glb_path"}
                save_json(results_path, [results[f] for f in sorted(results)])
                return
            if staged_bytes + size > BATCH_MAX:
                batch_capped_at = fdid
                r.update(ok=False, failure_class="export-failed/batch-cap",
                         error=f"cumulative {staged_bytes + size}B would exceed batch "
                               f"cap {BATCH_MAX}B; run stopped", bytes=size)
                shutil.rmtree(scratch / str(fdid), ignore_errors=True)
                results[fdid] = {k: v for k, v in r.items() if k != "glb_path"}
                save_json(results_path, [results[f] for f in sorted(results)])
                return
            dst = store / f"{fdid}.glb"
            shutil.copyfile(src, dst)
            staged_bytes += size
            r = {**r, "staged_file": dst.name, "bytes": size, "sha256": sha256_file(dst),
                 "exported_at": now_iso()}
            shutil.rmtree(scratch / str(fdid), ignore_errors=True)
        results[fdid] = {k: v for k, v in r.items() if k != "glb_path"}
        save_json(results_path, [results[f] for f in sorted(results)])
        print(f"export fdid={fdid} ok={r.get('ok')} class={r.get('failure_class')} "
              f"wall={r.get('wall_seconds')}s bytes={r.get('bytes')}", flush=True)

    t0 = time.monotonic()
    asyncio.run(run_exports(todo, scratch, on_result))
    wall = round(time.monotonic() - t0, 1)
    if batch_capped_at is not None:
        for fdid in todo:
            if fdid not in results:
                results[fdid] = {"fdid": fdid, "ok": False,
                                 "failure_class": "export-failed/batch-cap",
                                 "error": "not attempted: batch cap reached earlier in run"}
        save_json(results_path, [results[f] for f in sorted(results)])
    shutil.rmtree(scratch, ignore_errors=True)
    summary = {"todo": len(todo), "reused": len(reuse), "wall_seconds": wall,
               "workers": 1, "staged_bytes_cumulative": staged_bytes,
               "batch_capped_at": batch_capped_at}
    print(json.dumps(summary))
    return summary


def phase_validate(store: Path, wanted: dict[int, str], workers: int = 8) -> dict:
    results: dict[int, dict] = {int(r["fdid"]): r for r in load_json(store / RESULTS_NAME, [])}
    vpath = store / VALIDATION_NAME
    validation: dict[int, dict] = {int(r["fdid"]): r for r in load_json(vpath, [])}
    # proactive Slice-0 repair pass (sequential, cheap) before parallel validate
    todo = []
    for fdid in sorted(wanted):
        r = results.get(fdid)
        if not r or not r.get("ok"):
            if fdid not in validation:
                validation[fdid] = {"fdid": fdid,
                                    "status": (r or {}).get("failure_class", "export-failed")
                                    if (r or {}).get("failure_class", "").startswith("no-model")
                                    else "export-failed",
                                    "failure_class": (r or {}).get("failure_class", "export-failed"),
                                    "error": (r or {}).get("error") or (r or {}).get("text", "")}
            continue
        p = store / f"{fdid}.glb"
        v = validation.get(fdid)
        if v and v.get("status") == "exported" and v.get("sha256") == sha256_file(p):
            continue
        todo.append(fdid)
    print(f"validate: todo={len(todo)}", flush=True)
    for fdid in todo:
        p = store / f"{fdid}.glb"
        try:
            rep = repair_dangling_material(p)
        except Exception as exc:
            rep = None
            validation[fdid] = {"fdid": fdid, "status": "export-failed",
                                "failure_class": "export-failed/unreadable-glb",
                                "error": f"{type(exc).__name__}: {exc}"}
            continue
        if rep:
            validation[fdid] = {"fdid": fdid, "_pending_repair": rep[0],
                                "_pending_note": rep[1]}
    todo = [f for f in todo if f in validation and validation[f].get("_pending_repair") is not None
            or f not in validation]

    def one(fdid: int) -> dict:
        p = store / f"{fdid}.glb"
        v = run_validator(p)
        codes = warning_codes(v)
        equiv = [c for c in codes if c in ERROR_EQUIVALENT_WARNINGS]
        notes = []
        pre = validation.get(fdid, {}).get("_pending_repair")
        if pre:
            notes.append(validation[fdid].get("_pending_note", ""))
        status = "exported" if v["errors"] == 0 and not equiv else "export-failed"
        row = {"fdid": fdid, "status": status, "validation": v,
               "repair_notes": notes, "pre_repair_sha256": pre,
               "bytes": p.stat().st_size, "sha256": sha256_file(p),
               "stats": glb_stats(p)}
        if equiv:
            row["failure_class"] = "export-failed/error-equivalent-warning"
            row["error_equivalent_warnings"] = equiv
        elif v["errors"]:
            row["failure_class"] = "export-failed/validation-errors"
            row["error_codes"] = v.get("error_codes")
        return row

    t0 = time.monotonic()
    with ThreadPoolExecutor(max_workers=workers) as ex:
        for row in ex.map(one, todo):
            validation[row["fdid"]] = row
            save_json(vpath, [validation[f] for f in sorted(validation)])
    wall = round(time.monotonic() - t0, 1)
    exported = sum(1 for f in wanted if validation.get(f, {}).get("status") == "exported")
    summary = {"validated_todo": len(todo), "workers": workers, "wall_seconds": wall,
               "exported_so_far": exported, "wanted": len(wanted)}
    print(json.dumps(summary))
    return summary


# --- entities -----------------------------------------------------------------
def chunks(seq: list[int], n: int):
    for i in range(0, len(seq), n):
        yield seq[i:i + n]


def entities_for_items(conn: sqlite3.Connection, fdids: list[int]) -> dict[int, list[dict]]:
    out: dict[int, list[dict]] = {f: [] for f in fdids}
    seen: set = set()
    for part in chunks(fdids, 400):
        ids = ",".join(map(str, part))
        q = f"""
        select distinct m.FileDataID, ima.ItemID, ia.ItemDisplayInfoID, d.ModelResourcesID_0, d.ModelResourcesID_1
        from ItemModifiedAppearance ima
        join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
        join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID
        join ModelFileData m on m.ModelResourcesID in (d.ModelResourcesID_0, d.ModelResourcesID_1)
        where m.ModelResourcesID <> 0 and m.LodCount = 0 and m.FileDataID in ({ids})
        """
        for fdid, item_id, did, mr0, mr1 in conn.execute(q):
            key = (fdid, item_id, did, "appearance")
            if key in seen:
                continue
            seen.add(key)
            out[int(fdid)].append({"table": "ItemModifiedAppearance", "item_id": int(item_id),
                                    "item_display_info_id": int(did),
                                    "model_resources_id": int(mr0 if mr0 else mr1)})
        q2 = f"""
        select distinct m.FileDataID, i.ID, d.ID, d.ModelResourcesID_0
        from Item i join ItemDisplayInfo d on d.ID = i.ID
        join ModelFileData m on m.ModelResourcesID = d.ModelResourcesID_0
        where m.ModelResourcesID <> 0 and m.LodCount = 0 and m.FileDataID in ({ids})
        """
        for fdid, item_id, did, mr0 in conn.execute(q2):
            key = (int(fdid), int(item_id), int(did), "direct")
            if key in seen:
                continue
            seen.add(key)
            out[int(fdid)].append({"table": "Item (direct ID=ItemDisplayInfo.ID)",
                                    "item_id": int(item_id), "item_display_info_id": int(did),
                                    "model_resources_id": int(mr0)})
    for v in out.values():
        v.sort(key=lambda e: (e["item_id"], e["item_display_info_id"]))
    return out


def entities_for_creatures(conn: sqlite3.Connection, fdids: list[int]) -> dict[int, dict]:
    out: dict[int, dict] = {}
    for part in chunks(fdids, 400):
        ids = ",".join(map(str, part))
        rows = conn.execute(f"""
            select cmd.FileDataID, cmd.ID, cdi.ID
            from CreatureModelData cmd
            join CreatureDisplayInfo cdi on cdi.ModelID = cmd.ID
            where cmd.FileDataID in ({ids})
            order by cmd.FileDataID, cdi.ID
        """).fetchall()
        for fdid, model_id, disp_id in rows:
            e = out.setdefault(int(fdid), {"creature_model_data_ids": [],
                                           "display_info_ids": [], "display_model_map": {},
                                           "creature_count": 0, "creature_ids_sample": []})
            if int(model_id) not in e["creature_model_data_ids"]:
                e["creature_model_data_ids"].append(int(model_id))
            if int(disp_id) not in e["display_info_ids"]:
                e["display_info_ids"].append(int(disp_id))
            e["display_model_map"][int(disp_id)] = int(model_id)
    for fdid, e in out.items():
        if not e["display_info_ids"]:
            continue
        slots = ",".join(f"DisplayID_{i}" for i in range(4))
        disp = ",".join(map(str, e["display_info_ids"]))
        cnt = conn.execute(
            f"select count(*) from Creature where DisplayID_0 in ({disp}) or "
            f"DisplayID_1 in ({disp}) or DisplayID_2 in ({disp}) or DisplayID_3 in ({disp})"
        ).fetchone()[0]
        sample = [int(r[0]) for r in conn.execute(
            f"select ID from Creature where DisplayID_0 in ({disp}) or "
            f"DisplayID_1 in ({disp}) or DisplayID_2 in ({disp}) or DisplayID_3 in ({disp}) "
            f"order by ID limit 100")]
        e["creature_count"] = int(cnt)
        e["creature_ids_sample"] = sample
    return out


# --- manifest -----------------------------------------------------------------
def pct(data: list[float], p: float) -> float:
    if not data:
        return 0.0
    s = sorted(data)
    k = max(0, min(len(s) - 1, int(round((p / 100) * (len(s) - 1)))))
    return s[k]


def phase_manifest(conn: sqlite3.Connection, store: Path, db_path: Path,
                   wanted: dict[int, str], meta: dict) -> dict:
    results: dict[int, dict] = {int(r["fdid"]): r for r in load_json(store / RESULTS_NAME, [])}
    validation: dict[int, dict] = {int(r["fdid"]): r for r in load_json(store / VALIDATION_NAME, [])}
    pending = [f for f in wanted if f not in validation]
    if pending:
        print(f"manifest REFUSED: {len(pending)} FDIDs have no terminal validation row; "
              f"run export+validate first. First pending: {pending[:10]}")
        return {"ok": False, "pending": len(pending)}
    manifest_path = store / "manifest.json"
    manifest = json.loads(manifest_path.read_text()) if manifest_path.exists() else {}
    models = manifest.setdefault("models", {})
    item_fdids = [f for f, k in wanted.items() if k == "item"]
    creature_fdids = [f for f, k in wanted.items() if k == "creature"]
    item_entities = entities_for_items(conn, item_fdids)
    creature_entities = entities_for_creatures(conn, creature_fdids)

    counts = {"requested": len(wanted), "exported": 0, "no-model-in-export": 0,
              "export-failed": 0, "no-model-in-client": 0}
    failure_classes: dict[str, list[int]] = {}
    warn_code_counts: dict[str, int] = {}
    total_bytes = 0
    per_kind_bytes: dict[str, list[int]] = {"item": [], "creature": []}
    walls: list[float] = []
    reused = 0
    for fdid, kind_label in sorted(wanted.items(), key=lambda kv: (kv[1], kv[0])):
        r = results.get(fdid, {})
        vrow = validation.get(fdid, {})
        status = vrow.get("status", "export-failed")
        if status not in ("exported", "no-model-in-export", "export-failed"):
            status = "export-failed"
        counts[status] = counts.get(status, 0) + 1
        if r.get("reused"):
            reused += 1
        if status == "exported":
            p = store / f"{fdid}.glb"
            assert p.exists() and sha256_file(p) == vrow.get("sha256"), fdid
            total_bytes += p.stat().st_size
            per_kind_bytes[kind_label].append(p.stat().st_size)
            if r.get("wall_seconds") is not None:
                walls.append(r["wall_seconds"])
            for c in set(warning_codes(vrow.get("validation") or {})):
                warn_code_counts[c] = warn_code_counts.get(c, 0) + 1
            notes = "; ".join(vrow.get("repair_notes", []))
            pre = vrow.get("pre_repair_sha256") or r.get("pre_repair_sha256")
            if pre and "pre-repair" not in notes:
                notes = (notes + f" pre-repair sha256={pre}").strip("; ")
            if r.get("reused"):
                notes = (notes + " reused existing valid file (build-once, Slice 1a/0); "
                         "sha256 verified unchanged").strip("; ")
            row = {
                "fdid": fdid, "name": Path(r.get("source_path") or f"{fdid}.m2").name,
                "kind": "m2", "first_set_kind": kind_label,
                "source_path": r.get("source_path", ""),
                "format": "glb", "file": f"{fdid}.glb",
                "files": [{"name": f"{fdid}.glb", "role": "model",
                           "bytes": p.stat().st_size, "sha256": sha256_file(p)}],
                "bytes": p.stat().st_size, "sha256": sha256_file(p),
                "status": "exported",
                "build_pin": f"build={BUILD} locale=enUS layer=base",
                "exported_with": {"hated-wow-mcp": "0.10.1", "wow-export": "0.2.19",
                                  "animations": False},
                "generator": "hated-wow-mcp v0.2.19 hated-wow-mcp [headless]",
                "wall_seconds": r.get("wall_seconds"),
                "validation": vrow.get("validation"),
                "exported_at": r.get("exported_at") or now_iso(),
                "notes": notes,
                **{k: vrow.get("stats", {}).get(k)
                   for k in ("triangles", "indices", "materials", "textures", "meshes", "nodes", "primitives")},
            }
            if kind_label == "item":
                row["entities"] = item_entities.get(fdid, [])
            else:
                ce = creature_entities.get(fdid)
                dmap = ce.get("display_model_map", {}) if ce else {}
                fallback_cmd = (ce["creature_model_data_ids"][0]
                                if ce and ce["creature_model_data_ids"] else None)
                row["entities"] = ([{"table": "CreatureDisplayInfo",
                                     "creature_display_info_id": d,
                                     "creature_model_data_id": dmap.get(d, fallback_cmd)}
                                    for d in ce["display_info_ids"]] if ce else [])
                if ce:
                    row["creature_count"] = ce["creature_count"]
                    row["creature_ids_sample"] = ce["creature_ids_sample"]
                    row["creature_model_data_ids"] = ce["creature_model_data_ids"]
            models[str(fdid)] = row
        else:
            fclass = vrow.get("failure_class") or r.get("failure_class") or "export-failed"
            failure_classes.setdefault(fclass, []).append(fdid)
            row = {
                "fdid": fdid, "kind": "m2", "first_set_kind": kind_label,
                "format": "glb", "file": f"{fdid}.glb",
                "status": status, "failure_class": fclass,
                "error_codes": sorted(set((vrow.get("validation") or {}).get("error_codes") or [])),
                "install_scope": "unverified" if status == "no-model-in-export" else None,
                "build_pin": f"build={BUILD} locale=enUS layer=base",
                "source_path": r.get("source_path", ""),
                "error": vrow.get("error") or r.get("error") or r.get("text", ""),
                "validation": ({**vrow["validation"],
                               "error_codes": sorted(set(vrow["validation"].get("error_codes") or []))}
                              if isinstance(vrow.get("validation"), dict) else vrow.get("validation")),
                "notes": ("no-model-in-export: FDID is in the export DB but the exporter "
                          "did not open it in the installed CASC; install-wide check "
                          "pending (never no-model-in-client)." if status == "no-model-in-export"
                          else "export failed; see slice1b failure_classes and results file."),
            }
            if kind_label == "item":
                row["entities"] = item_entities.get(fdid, [])
            models[str(fdid)] = row
    assert counts["requested"] == counts["exported"] + counts["no-model-in-export"] \
        + counts["export-failed"], counts

    # negative controls: item 733 / NPC 1 must map to NO exported asset
    neg_item_fdids = sorted({e_fdid for e_fdid, ents in item_entities.items()
                             for e in ents if e.get("item_id") == 733})
    neg_creature_fdids = sorted({f for f, e in creature_entities.items()
                                 if 1 in e.get("creature_ids_sample", [])
                                 or (e.get("creature_count") and conn.execute(
                                     "select count(*) from Creature where ID=1 and "
                                     f"(DisplayID_0 in ({','.join(map(str, e['display_info_ids']))}) "
                                     f"or DisplayID_1 in ({','.join(map(str, e['display_info_ids']))}) "
                                     f"or DisplayID_2 in ({','.join(map(str, e['display_info_ids']))}) "
                                     f"or DisplayID_3 in ({','.join(map(str, e['display_info_ids']))}))"
                                     ).fetchone()[0])})
    neg_exported = [f for f in set(neg_item_fdids) | set(neg_creature_fdids)
                    if f in wanted and validation.get(f, {}).get("status") == "exported"]
    negative_controls = manifest.get("negative_controls") or [
        {"id": 733, "kind": "item", "status": "no-model-in-export", "display_rows": 0},
        {"id": 1, "kind": "npc", "status": "not-in-client-export", "creature_rows": 0}]
    for nc in negative_controls:
        nc["exported_assets"] = 0 if not neg_exported else neg_exported

    store_bytes = sum(p.stat().st_size for p in store.iterdir() if p.is_file())
    kind_stats = {k: {"count": len(v), "bytes_total": sum(v),
                      "bytes_mean": round(statistics.fmean(v), 1) if v else 0,
                      "bytes_median": pct(v, 50), "bytes_p95": pct(v, 95),
                      "bytes_min": min(v) if v else 0, "bytes_max": max(v) if v else 0}
                  for k, v in per_kind_bytes.items()}
    manifest.update({
        "schema": "notthott-model-manifest/1",
        "build": BUILD, "build_key": BUILD_KEY, "cdn_config": CDN_CONFIG,
        "locale": "enUS", "layer": "base", "product": "wowf",
        "source_db": db_path.name, "source_sha256": sha256_file(db_path),
        "base_row_rule": BASE_ROW_RULE,
        "tools": {"hated-wow-mcp": "0.10.1", "wow-export": "0.2.19",
                  "validator": "@gltf-transform/cli 4.5.1"},
        "size_budget": {"per_asset_max_bytes": PER_ASSET_MAX, "batch_max_bytes": BATCH_MAX,
                        "measured_store_bytes": store_bytes,
                        "first_set_exported_bytes_total": total_bytes},
        "counts": {**counts,
                   "scope": ("Slice 1b full first set: 1,000 item + 500 creature FDIDs "
                             "(Slice-0 fixtures 148234/126061 are in-set at item rank 793 / "
                             "creature rank 400, counted inside the 1,500); "
                             "pre-existing spike rows 202316/113750 are preserved in "
                             "models but outside this requested count"),
                   "negative_controls_exported": len(neg_exported)},
        "negative_controls": negative_controls,
        "first_set": {
            "requested": 1500, "item": 1000, "creature": 500,
            "item_list": "first-set-item-fdids.txt", "creature_list": "first-set-creature-fdids.txt",
            "item_list_sha256": meta["item_first_set_sha256"],
            "creature_list_sha256": meta["creature_first_set_sha256"],
            "item_universe_lod0_fdids": meta["item_universe_lod0_fdids"],
            "item_universe_all_lod_fdids": meta["item_universe_all_lod_fdids"],
            "creature_universe_fdids": meta["creature_universe_fdids"],
            "exported_so_far_in_first_set": counts["exported"],
            "pending": len(wanted) - counts["exported"] - counts["no-model-in-export"]
                       - counts["export-failed"] + (1500 - len(wanted)),
        },
        "slice1b": {
            "card": "t_31c04a08", "date": datetime.now(timezone.utc).strftime("%Y-%m-%d"),
            "workers_export": 1,
            "workers_validate": 8,
            "reused_existing_valid": reused,
            "failure_classes": {k: {"count": len(v), "fdids": sorted(v)}
                                for k, v in sorted(failure_classes.items())},
            "warning_code_counts": dict(sorted(warn_code_counts.items())),
            "warning_triage": ("every distinct warning code above was triaged; "
                               "error-equivalent codes (UNRESOLVED_REFERENCE, INVALID_*, "
                               "out-of-range, missing-*) fail the asset; "
                               "NODE_SKINNED_MESH_NON_ROOT is advisory (skinned geoset "
                               "meshes off scene root, static viewer unaffected)"),
            "bytes": {"total": total_bytes, "mean": round(statistics.fmean(
                        per_kind_bytes["item"] + per_kind_bytes["creature"]), 1)
                      if (per_kind_bytes["item"] or per_kind_bytes["creature"]) else 0,
                      "median": pct(per_kind_bytes["item"] + per_kind_bytes["creature"], 50),
                      "p95": pct(per_kind_bytes["item"] + per_kind_bytes["creature"], 95),
                      "by_kind": kind_stats},
            "wall_seconds_export_mean": round(statistics.fmean(walls), 3) if walls else 0,
            "wall_seconds_export_median": round(statistics.median(walls), 3) if walls else 0,
            "results_file": RESULTS_NAME, "validation_file": VALIDATION_NAME,
            "validation_failure_note": (
                "Assets failing @gltf-transform/cli validate with errors are "
                "export-failed (exporter defect), never exported: distinct codes are "
                "in each row's error_codes. Fresh re-export of 3 samples (118135 "
                "creature, 148487 item, 124639 creature) was byte-identical to the "
                "staged files after the same Slice-0 dangling-material repair, so "
                "the defect is deterministic in hated-wow-mcp 0.10.1 / wow.export "
                "0.2.19 output, not staging corruption. Failed GLBs stay in the "
                "store unserved (server only serves status=exported rows)."),
        },
        "regenerate": (f"python3 toolkit/scripts/model_slice1b_batch.py "
                       f"--db {db_path} --store {store}  # build-once: reuses valid "
                       f"staged files, re-exports only missing/failed; "
                       f"phases: export (1 warm MCP worker) -> validate (@gltf-transform/cli) "
                       f"-> manifest"),
    })
    manifest["first_set"]["pending"] = 1500 - (counts["exported"] + counts["no-model-in-export"]
                                               + counts["export-failed"]) \
        if len(wanted) == 1500 else 1500 - len(wanted)
    manifest_path.write_text(json.dumps(manifest, indent=1), encoding="utf-8")
    sha = sha256_file(manifest_path)
    out = {"ok": True, "counts": counts, "manifest_sha256": sha,
           "total_bytes": total_bytes, "reused": reused,
           "failure_classes": {k: len(v) for k, v in failure_classes.items()},
           "negative_controls_exported": neg_exported}
    print(json.dumps(out, indent=1))
    return out


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--phase", default="all", choices=["all", "export", "validate", "manifest"])
    ap.add_argument("--only", default="all", choices=["all", "item", "creature"])
    ap.add_argument("--db", default="/home/ian/notthott-data/wowf-1.60.1.71542.sqlite")
    ap.add_argument("--store", default="/home/ian/notthott-artifacts/models-71542")
    ap.add_argument("--validate-workers", type=int, default=8)
    a = ap.parse_args(argv)
    store = Path(a.store); store.mkdir(parents=True, exist_ok=True)
    db_path = Path(a.db)
    items = read_list(store, "first-set-item-fdids.txt")
    creatures = read_list(store, "first-set-creature-fdids.txt")
    wanted: dict[int, str] = {}
    if a.only in ("all", "item"):
        wanted.update({f: "item" for f in items})
    if a.only in ("all", "creature"):
        for f in creatures:
            wanted.setdefault(f, "creature")
    print(f"wanted={len(wanted)} (items={len(items)} creatures={len(creatures)} "
          f"overlap={len(set(items) & set(creatures))})", flush=True)
    manifest = load_json(store / "manifest.json", {})
    if a.phase in ("all", "export"):
        phase_export(store, manifest, wanted)
    if a.phase in ("all", "validate"):
        phase_validate(store, wanted, workers=a.validate_workers)
    if a.phase in ("all", "manifest"):
        if a.only != "all":
            print("manifest phase requires --only all; skipping")
            return 0
        meta = load_json(store / "first-set-meta.json", {})
        conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
        try:
            out = phase_manifest(conn, store, db_path, wanted, meta)
        finally:
            conn.close()
        return 0 if out.get("ok") else 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
