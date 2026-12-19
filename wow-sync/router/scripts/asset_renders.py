#!/usr/bin/env python3
"""asset_renders.py — resolve an entity's model, fetch it, render one PNG.

The reusable generation half of the asset renders (`site/render/src/renders.rs`
is the read half). One entity in, one deterministic PNG out:

    item <id>  ItemModifiedAppearance -> ItemAppearance.ItemDisplayInfoID
               -> ItemDisplayInfo.ModelResourcesID_0 -> ModelFileData.FileDataID  (M2)
               -> ItemDisplayInfo.ModelMaterialResourcesID_0/1
                  -> TextureFileData.FileDataID                                      (BLP)
    npc  <id>  Creature.DisplayID_<slot with the highest nonzero DisplayProbability>
               -> CreatureDisplayInfo.ModelID
               -> CreatureModelData.FileDataID                                     (M2)
               -> CreatureDisplayInfo.TextureVariationFileDataID_0..3              (BLP)

Both chains are the client's own tables; nothing here guesses. A step the
tables cannot answer is a refusal, named, never a flat silhouette: the run
dies with the fault's name, and an entity the client records no model for is
a named absence the page renders as a sentence (the reader's contract).

The render itself is the shipped pipeline, unchanged in its maths: the M2 and
SKIN parse in `m2-geometry`, the BLPs in `blp-decode`, and `render_bust.js`
draws with `camera: whole` (the silhouette frame, not the portrait crop a bust
uses) and one texture per material slot. A batch that samples a slot with no
material bound is refused by name — an object render is never a silhouette.

Host-local, like the avatar bake: the CDN store, the client-tables CSVs and
the forge binary are not in a clean checkout. What a bare tree can verify is
`--self-test` (the resolution chains and every refusal, over fixture tables).

Usage:
  asset_renders.py --kind item --id 25 [--id 26 ...] [--plan] [--force]
  asset_renders.py --kind npc  --id 2671
  asset_renders.py --kind item --id 25 --verify     # re-read the report
  asset_renders.py --self-test

Env (host paths, FORGE-style — never a tree-relative guess):
  FORGE       the polestar `forge` binary        (env FORGE, else `forge` on PATH)
  DEFS        the WoWDBDefs checkout forge needs (env DEFS)
  ASSEMBLER   cdn_assembler.py  (default: this tree's importer script)
  RAW         the client-oracle raw index dir (default: wow-sync/client-oracle/raw-71427)
  TABLES      the client-tables CSV dir       (default: the pinned 1.60.1.71427 dir)
  STORE       the CDN store to fetch into     (default: <cache>/store)
"""
from __future__ import annotations

import argparse
import csv
import hashlib
import json
import os
import struct
import subprocess
import sys
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
RAW = ROOT / "wow-sync" / "client-oracle" / "raw-71427"
TABLES = (ROOT / "wow-sync" / "databases" / "polestar" / "data" / "sources"
          / "client-tables" / "1.60.1.71427")
CACHE = ROOT / "wow-sync" / "databases" / "asset-renders"
SERVE = ROOT / "site" / "dist" / "renders"
REPORT = ROOT / "wow-sync" / "router" / "data" / "asset-renders.json"
ASSEMBLER = ROOT / "data" / "importer" / "scripts" / "cdn_assembler.py"
BATCH = ROOT / "wow-sync" / "router" / "scripts" / "avatars" / "render_batch.js"

# The camera a whole-object shot uses. Fixed, never sampled: a bake twice is the
# same bytes, which is what lets a re-bake be a diff instead of a judgement call.
WHOLE_YAW = -45
WHOLE_PITCH = 15
SIZE = 320
# A draw is a model only if at least this share of the frame is opaque. A
# fully transparent PNG (0/102400 px on item 18876) is a named refusal,
# never a published render; the cache-hit path holds entries to the same bar.
MIN_COVERAGE = 0.01

KINDS = ("item", "npc")


class BakeError(RuntimeError):
    """A refusal: the tables, the store or the renderer could not answer."""


# ---------------------------------------------------------------- tables

class Tables:
    """The client-tables CSVs, read once, indexed by the column that keys them.

    A missing table or column is a refusal at load, by name: a resolver that
    silently walks a short index is how a render turns into a guess. Several
    roots are searched in order, so an operator can add the tables the pinned
    directory does not carry (ItemDisplayInfo, ModelFileData) without copying
    the pinned ones.
    """

    def __init__(self, root: Path | list[Path]):
        self.roots = [Path(root)] if isinstance(root, (str, Path)) else list(root)
        self.root = self.roots[0]
        self._rows: dict[str, list[dict]] = {}

    def rows(self, name: str) -> list[dict]:
        if name not in self._rows:
            path = next((root / f"{name}.csv" for root in self.roots
                         if (root / f"{name}.csv").is_file()), None)
            if path is None:
                roots = ", ".join(str(root) for root in self.roots)
                raise BakeError(
                    f"no {name}.csv under {roots} — export it with "
                    f"`forge gamedata export --table {name} --wow <client> "
                    f"--out <tables>/{name}.csv`")
            with path.open(newline="", encoding="utf-8-sig") as fh:
                self._rows[name] = list(csv.DictReader(fh))
        return self._rows[name]

    def by(self, name: str, column: str) -> dict[str, list[dict]]:
        index: dict[str, list[dict]] = {}
        for row in self.rows(name):
            key = (row.get(column) or "").strip()
            if key and key != "0":
                index.setdefault(key, []).append(row)
        return index

    def cell(self, name: str, row: dict, column: str, what: str) -> int:
        if column not in row:
            raise BakeError(f"{name}.csv carries no {column} column (for {what})")
        text = (row.get(column) or "").strip()
        if not text:
            raise BakeError(f"{name}.csv has an empty {column} (for {what})")
        try:
            return int(text)
        except ValueError:
            raise BakeError(f"{name}.csv has a non-integer {column}={text!r} (for {what})")


def positive(value: str | None) -> int:
    try:
        return int((value or "").strip() or "0")
    except ValueError:
        return 0


# ---------------------------------------------------------------- resolution

def item_plan(tables: Tables, item_id: int) -> dict:
    """The item's display and its M2 + materials, or a named refusal."""
    appearances = tables.by("ItemModifiedAppearance", "ItemID").get(str(item_id))
    if not appearances:
        raise BakeError(f"no ItemModifiedAppearance row names item {item_id}")
    # ItemAppearanceModifierID 0 with OrderIndex 0 is the base look; a table
    # that carries only modifiers still resolves, on the lowest appearance id.
    ranked = sorted(
        appearances,
        key=lambda r: (positive(r.get("ItemAppearanceModifierID")),
                       positive(r.get("OrderIndex")),
                       positive(r.get("ItemAppearanceID"))))
    choices = []
    for row in ranked:
        appearance = tables.by("ItemAppearance", "ID").get(
            (row.get("ItemAppearanceID") or "").strip())
        if appearance:
            display_id = positive(appearance[0].get("ItemDisplayInfoID"))
            if display_id:
                choices.append(display_id)
    if not choices:
        raise BakeError(f"item {item_id} names no ItemAppearance with a display id")
    display_id = choices[0]
    displays = tables.by("ItemDisplayInfo", "ID").get(str(display_id))
    if not displays:
        raise BakeError(f"no ItemDisplayInfo row for display {display_id} (item {item_id})")
    display = displays[0]
    model_resource = positive(display.get("ModelResourcesID_0"))
    if not model_resource:
        raise BakeError(
            f"display {display_id} (item {item_id}) carries no ModelResourcesID_0 "
            "— this item has no world model")
    models = tables.by("ModelFileData", "ModelResourcesID").get(str(model_resource))
    if not models:
        raise BakeError(
            f"no ModelFileData row for ModelResourcesID {model_resource} "
            f"(display {display_id})")
    textures = []
    for slot in (0, 1):
        material = positive(display.get(f"ModelMaterialResourcesID_{slot}"))
        if not material:
            continue
        files = tables.by("TextureFileData", "MaterialResourcesID").get(str(material))
        if not files:
            raise BakeError(
                f"no TextureFileData row for MaterialResourcesID {material} "
                f"(display {display_id} slot {slot})")
        fdid = positive(sorted(files, key=lambda r: positive(r.get("FileDataID")))[0]
                        .get("FileDataID"))
        if not fdid:
            raise BakeError(
                f"TextureFileData for MaterialResourcesID {material} carries no FileDataID")
        textures.append({"slot": slot, "material": material, "fdid": fdid})
    return {
        "entity": f"item/{item_id}",
        "display_id": display_id,
        "m2_fdid": positive(models[0].get("FileDataID")),
        "textures": textures,
        "source": {
            "ItemModifiedAppearance": f"ItemID={item_id} -> "
                                      f"ItemAppearanceID={ranked[0].get('ItemAppearanceID')}",
            "ItemAppearance": f"ID={ranked[0].get('ItemAppearanceID')} -> "
                             f"ItemDisplayInfoID={display_id}",
            "ItemDisplayInfo": f"ID={display_id} -> "
                               f"ModelResourcesID_0={model_resource}",
            "ModelFileData": f"ModelResourcesID={model_resource} -> "
                            f"FileDataID={positive(models[0].get('FileDataID'))}",
        },
    }


def creature_display_slot(creature: dict, npc_id: int) -> tuple[int, int, int]:
    """The Creature display slot the client would use, and its probability.

    A creature can name up to four displays and weight each; DisplayID_0 is
    the first column, not the default. Taking it blind is how a zero-weight
    slot wins — 61544 names display 169 at weight 0 in slot 0 and display
    13069 at weight 1 in slot 1, and the holder the client does not use is
    what the old resolver baked.

    The slot with the highest nonzero DisplayProbability wins, ties to the
    lowest slot index so a bake stays deterministic. Slots with no DisplayID
    are not candidates even when their probability reads 1 (an unset slot is
    0, not a weight). When the export carries no probability columns at all
    there is nothing to weigh and slot order is all there is; when it carries
    them but no slot has a nonzero weight, that is a refusal, not a reason to
    fall back to slot 0 — the data just declared every slot unusable.
    """
    weighted = []
    for slot in range(4):
        display = positive(creature.get(f"DisplayID_{slot}"))
        if not display:
            continue
        if all(f"DisplayProbability_{i}" in creature for i in range(4)):
            weighted.append((positive(creature.get(f"DisplayProbability_{slot}")),
                             slot, display))
    if weighted and any(probability for probability, _, _ in weighted):
        probability, slot, display = max(weighted, key=lambda item: (item[0], -item[1]))
        return display, slot, probability
    if weighted:
        raise BakeError(
            f"Creature {npc_id} names display slots but none carries a nonzero "
            "DisplayProbability — no slot can be chosen")
    for slot in range(4):
        display = positive(creature.get(f"DisplayID_{slot}"))
        if display:
            return display, slot, 0
    raise BakeError(f"Creature {npc_id} carries no DisplayID slot")


def npc_plan(tables: Tables, npc_id: int) -> dict:
    """The NPC's display and its M2 + texture variations, or a named refusal."""
    creatures = tables.by("Creature", "ID").get(str(npc_id))
    if not creatures:
        raise BakeError(f"no Creature row names NPC {npc_id}")
    creature = creatures[0]
    display_id, slot, probability = creature_display_slot(creature, npc_id)
    displays = tables.by("CreatureDisplayInfo", "ID").get(str(display_id))
    if not displays:
        raise BakeError(f"no CreatureDisplayInfo row for display {display_id} (NPC {npc_id})")
    display = displays[0]
    model_id = positive(display.get("ModelID"))
    if not model_id:
        raise BakeError(f"display {display_id} (NPC {npc_id}) carries no ModelID")
    models = tables.by("CreatureModelData", "ID").get(str(model_id))
    if not models:
        raise BakeError(f"no CreatureModelData row for ModelID {model_id} (display {display_id})")
    textures = []
    for texture_slot in range(4):
        fdid = positive(display.get(f"TextureVariationFileDataID_{texture_slot}"))
        if fdid:
            textures.append({"slot": texture_slot, "material": None, "fdid": fdid})
    display_ids = [positive(creature.get(f"DisplayID_{s}")) for s in range(4)]
    display_ids = [d for d in display_ids if d]
    return {
        "entity": f"npc/{npc_id}",
        "display_id": display_id,
        "display_slot": slot,
        "display_ids": display_ids,
        "m2_fdid": positive(models[0].get("FileDataID")),
        "textures": textures,
        "source": {
            "Creature": f"ID={npc_id} -> DisplayID_{slot}={display_id} "
                        f"(DisplayProbability_{slot}={probability})",
            "CreatureDisplayInfo": f"ID={display_id} -> ModelID={model_id}",
            "CreatureModelData": f"ID={model_id} -> "
                                 f"FileDataID={positive(models[0].get('FileDataID'))}",
        },
    }


def plan_for(tables: Tables, kind: str, entity_id: int) -> dict:
    if kind == "item":
        plan = item_plan(tables, entity_id)
    elif kind == "npc":
        plan = npc_plan(tables, entity_id)
    else:
        raise BakeError(f"unknown kind {kind!r} (item, npc)")
    if not plan["m2_fdid"]:
        raise BakeError(f"{plan['entity']} resolves to a model row with no FileDataID")
    return plan


# ---------------------------------------------------------------- fetch + render

def run(argv: list[str], what: str) -> str:
    done = subprocess.run(argv, capture_output=True, text=True)
    if done.returncode != 0:
        detail = " ".join((done.stdout + done.stderr).splitlines()[-3:])[:400]
        raise BakeError(f"{what} failed (exit {done.returncode}): {detail}")
    return done.stdout


def sfid_of(m2: Path) -> int:
    """The M2's own skin fileDataID, from the SFID chunk the client writes.

    The same 12 bytes `avatar_look.py` reads for the character lane; re-read
    here because this lane's M2 comes from the CDN store, not the client
    install, and importing that module would drag its forge-client seam in.
    """
    try:
        data = m2.read_bytes()
    except OSError as exc:
        raise BakeError(f"cannot read {m2}: {exc}")
    at = data.rfind(b"SFID", max(0, len(data) - 4 * 1024 * 1024))
    if at < 0 or at + 12 > len(data):
        raise BakeError(f"{m2.name} carries no SFID chunk")
    return struct.unpack("<I", data[at + 8:at + 12])[0]


def fetch(raw: Path, store: Path, fdids: list[int], plan_only: bool) -> None:
    if not fdids:
        raise BakeError("no fileDataIDs to fetch")
    store.mkdir(parents=True, exist_ok=True)
    plan = store.parent / "fdids.plan.txt"
    plan.parent.mkdir(parents=True, exist_ok=True)
    plan.write_text("".join(f"{fdid}\n" for fdid in sorted(set(fdids))), encoding="utf-8")
    argv = [sys.executable, str(ASSEMBLER), "files", "--raw", str(raw),
            "--store", str(store), "--fdids-from", str(plan)]
    if plan_only:
        argv.append("--plan")
    out = run(argv, "cdn_assembler files")
    print("  " + " ".join(out.split())[:200], file=sys.stderr)


def extract(forge: Path, defs: str, store: Path, fdid: int, suffix: str,
            work: Path) -> Path:
    target = work / f"{fdid}{suffix}"
    if target.is_file() and target.stat().st_size > 16:
        return target
    work.mkdir(parents=True, exist_ok=True)
    part = target.with_suffix(target.suffix + ".part")
    argv = [str(forge), "gamedata", "file", "--wow", str(store),
            "--fdid", str(fdid), "--out", str(part)]
    if defs:
        argv += ["--defs", defs]
    run(argv, f"forge gamedata file {fdid}")
    if not part.is_file() or part.stat().st_size <= 16:
        raise BakeError(f"forge wrote no bytes for fileDataID {fdid}")
    part.replace(target)
    return target


def png_coverage(path: Path) -> tuple[int, int]:
    """(opaque pixels, frame pixels) of the RGBA PNG the rasteriser writes.

    The draw is a filter-none 8-bit RGBA PNG with one IDAT — the shape
    `render_bust.js` writes and the blank-render audit read — so this is a
    fixed inflate and alpha count, not a PNG decoder. A pixel is opaque when
    its alpha byte is above 8 (the audit's threshold); a fully transparent
    frame reports (0, w*h). Anything off that known shape is a named refusal,
    never a published model.
    """
    try:
        data = path.read_bytes()
    except OSError as exc:
        raise BakeError(f"cannot read drawn PNG {path}: {exc}")
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        raise BakeError(f"{path.name} is not a PNG — refusing to publish it")
    at, width, height, depth, color, idat = 8, 0, 0, 0, None, []
    while at + 8 <= len(data):
        length = struct.unpack(">I", data[at:at + 4])[0]
        kind = data[at + 4:at + 8]
        chunk = data[at + 8:at + 8 + length]
        if kind == b"IHDR":
            width, height, depth, color = struct.unpack(">IIBB", chunk[:10])
        elif kind == b"IDAT":
            idat.append(chunk)
        at += 12 + length
    if not width or not height:
        raise BakeError(f"{path.name} has no IHDR — refusing to publish it")
    if depth != 8 or color not in (2, 6):
        raise BakeError(
            f"{path.name} is not 8-bit RGB(A) (depth {depth}, color {color}) "
            "— refusing to publish it")
    try:
        raw = zlib.decompress(b"".join(idat))
    except zlib.error as exc:
        raise BakeError(f"{path.name} has an unreadable IDAT: {exc}")
    channels = 3 if color == 2 else 4
    stride = width * channels
    if len(raw) != height * (stride + 1):
        raise BakeError(f"{path.name} inflated to the wrong size — refusing to publish it")
    total = width * height
    if color == 2:
        return total, total  # RGB carries no alpha: every pixel is opaque
    opaque = 0
    for y in range(height):
        base = y * (stride + 1)
        if raw[base] != 0:
            raise BakeError(f"{path.name} uses a non-none PNG filter — refusing to publish it")
        row = raw[base + 1:base + 1 + stride]
        for x in range(0, stride, channels):
            if row[x + 3] > 8:
                opaque += 1
    return opaque, total


def require_textures(plan: dict, key: str) -> None:
    """A model with no texture variation is a named refusal, never a silhouette.

    The reason names the display and model the plan actually chose, so a
    refusal on the page points at the row that has no texture instead of the
    zero-weight slot the old resolver would have picked first.
    """
    if not plan["textures"]:
        raise BakeError(
            f"{key} (display {plan['display_id']}, model {plan['m2_fdid']}) resolves "
            "to a model with no texture — refusing to draw a silhouette")


def _cache_valid(out: Path, previous: dict | None, plan: dict) -> bool:
    """True when the cached PNG is the render of this exact plan.

    The reader's warm check looks at the cache first, so a hit is only a hit
    when the record names the same display and model and the file still hashes
    to it. After a resolver fix the old plan's PNG must be evicted, not
    served as the new entity's render — 61544's holder would otherwise come
    back as the fixed entity's render.
    """
    cached = previous or {}
    if cached.get("state") != "rendered":
        return False
    if cached.get("display_id") != plan["display_id"]:
        return False
    if (cached.get("model_fdid") or cached.get("m2_fdid")) != plan["m2_fdid"]:
        return False
    if not cached.get("sha256"):
        return False
    try:
        opaque, total = png_coverage(out)
    except BakeError:
        return False
    return (total > 0 and opaque / total >= MIN_COVERAGE
            and sha256_of(out) == cached["sha256"])


def bake_one(kind: str, entity_id: int, plan: dict, *, tables: Tables, forge: Path,
             defs: str, raw: Path, store: Path, cache: Path, serve: Path | None,
             size: int, plan_only: bool, force: bool,
             previous: dict | None = None) -> dict:
    key = f"{kind}/{entity_id}"
    out = cache / kind / f"{entity_id}.png"
    if plan_only:
        if out.is_file() and not force and _cache_valid(out, previous, plan):
            return {"entity": key, "state": "cached", "sha256": sha256_of(out),
                    "display_id": plan["display_id"], "m2_fdid": plan["m2_fdid"]}
        fetch(raw, store, [plan["m2_fdid"]] + [t["fdid"] for t in plan["textures"]], True)
        return {"entity": key, "state": "planned", "m2_fdid": plan["m2_fdid"],
                "display_id": plan["display_id"],
                "textures": [t["fdid"] for t in plan["textures"]]}
    # A warm cache is only warm for the plan that drew it; anything else
    # (including a no-texture plan) is evicted before the refusal below, so a
    # stale holder can never survive as a served render.
    if out.is_file() and not force and _cache_valid(out, previous, plan):
        require_textures(plan, key)
        return {"entity": key, "state": "cached", "sha256": sha256_of(out),
                "display_id": plan["display_id"], "m2_fdid": plan["m2_fdid"]}
    if out.is_file():
        # A cache entry from an older plan never survives a resolver change.
        # It goes before the refusal, not after: a no-texture model must not
        # leave the old holder standing in the cache for the reader's warm
        # check to serve (61544's holder would stay on the page as a render
        # while the report says the entity is refused).
        out.unlink()
        if serve:
            (serve / kind / f"{entity_id}.png").unlink(missing_ok=True)
    # A model with no texture variation never reaches the drawer; the reason
    # names the display and model the plan chose, not the slot that was
    # zero-weighted and never meant to be drawn.
    require_textures(plan, key)
    out.parent.mkdir(parents=True, exist_ok=True)
    work = cache / "extract"
    fetch(raw, store, [plan["m2_fdid"]] + [t["fdid"] for t in plan["textures"]], False)
    m2 = extract(forge, defs, store, plan["m2_fdid"], ".m2", work)
    skin_fdid = sfid_of(m2)
    fetch(raw, store, [skin_fdid], False)
    skin = extract(forge, defs, store, skin_fdid, ".skin", work)
    surfaces = {}
    for texture in plan["textures"]:
        blp = extract(forge, defs, store, texture["fdid"], ".blp", work)
        surfaces[str(texture["slot"])] = {"blp": str(blp)}
    # Draw into the extract dir, never at `out`: the reader's warm check looks
    # at the CACHE first (`renders::has`), so a draw published before the
    # receipt checks pass would serve an entity the bake refused. The file
    # the page can see only appears once every check below has said yes
    # (refuted on item 19019: the untextured refusal left its silhouette at
    # `cache/item/19019.png`, where the page would have shown it).
    draw = work / f"{kind}-{entity_id}.png"
    jobs = [{
        "m2": str(m2), "skin": str(skin), "surfaces": surfaces, "camera": "whole",
        "yaw": WHOLE_YAW, "pitch": WHOLE_PITCH, "size": size, "out": str(draw),
    }]
    manifest = store.parent / f"job-{kind}-{entity_id}.json"
    manifest.parent.mkdir(parents=True, exist_ok=True)
    manifest.write_text(json.dumps(jobs, sort_keys=True) + "\n", encoding="utf-8")
    if not BATCH.is_file():
        raise BakeError(f"no renderer at {BATCH}")
    summary = run(["node", str(BATCH), "--manifest", str(manifest)], "render_batch")
    try:
        receipt = json.loads(summary.strip().splitlines()[-1])
    except (ValueError, IndexError) as exc:
        raise BakeError(f"renderer printed no summary: {exc}")
    if receipt.get("failed"):
        raise BakeError(f"{key} did not render: {receipt['failed']}")
    untextured = (receipt.get("receipts", {}).get(str(draw), {}) or {}).get("untextured") or []
    if untextured:
        draw.unlink(missing_ok=True)
        raise BakeError(
            f"{key} samples texture slot(s) {untextured} with no material bound — "
            "refusing to serve an untextured model")
    if not draw.is_file() or draw.stat().st_size == 0:
        draw.unlink(missing_ok=True)
        raise BakeError(f"{key} rendered no bytes")
    # Size>0 is not enough: the rasteriser can emit a fully transparent frame
    # (a 477-byte 320x320 PNG with 0/102400 opaque px on items 18876, 279246).
    # A draw is published only with >=1% opaque coverage; otherwise it is a
    # named refusal so the page falls to the absence, never an empty box.
    opaque, total = png_coverage(draw)
    if total == 0 or opaque / total < MIN_COVERAGE:
        draw.unlink(missing_ok=True)
        raise BakeError(
            f"{key} rendered {opaque}/{total} opaque pixels "
            f"(< {MIN_COVERAGE:.0%} coverage) — refusing to publish a blank model")
    out.parent.mkdir(parents=True, exist_ok=True)
    draw.replace(out)
    if serve:
        target = serve / kind / f"{entity_id}.png"
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(out.read_bytes())
    return {
        "entity": key, "state": "rendered", "display_id": plan["display_id"],
        "model_fdid": plan["m2_fdid"], "skin_fdid": skin_fdid,
        "textures": [{"slot": t["slot"], "fdid": t["fdid"]} for t in plan["textures"]],
        # Keyed by the job's out path (str(draw)), the same key the untextured
        # check reads above — not str(out), the published path (D5).
        "receipt": receipt.get("receipts", {}).get(str(draw), {}),
        "sha256": sha256_of(out), "source": plan["source"],
    }


def sha256_of(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


# ---------------------------------------------------------------- self-test

FIXTURE = {
    "ItemModifiedAppearance": ("ID,ItemID,ItemAppearanceModifierID,ItemAppearanceID,OrderIndex",
                               ["1,25,0,63223,0", "2,26,0,70000,0", "3,27,0,70001,0"]),
    "ItemAppearance": ("ID,DisplayType,ItemDisplayInfoID",
                       ["63223,9,1542", "70000,9,2000", "70001,9,2001"]),
    "ItemDisplayInfo": ("ID,ModelResourcesID_0,ModelMaterialResourcesID_0,ModelMaterialResourcesID_1",
                        ["1542,16810,22758,0", "2000,0,0,0", "2001,17000,23000,0"]),
    "ModelFileData": ("GeoBox_0,FileDataID,ModelResourcesID",
                      ["0,148132,16810", "0,148999,17000"]),
    "TextureFileData": ("FileDataID,UsageType,MaterialResourcesID",
                        ["148134,0,22758"]),
    "Creature": ("ID,Name_lang,DisplayID_0,DisplayID_1,DisplayID_2,DisplayID_3,"
                 "DisplayProbability_0,DisplayProbability_1,DisplayProbability_2,DisplayProbability_3",
                 ['2671,"Mechanical Squirrel",7937,0,0,0,1,0,0,0',
                  '900,"Nothing",0,0,0,0,0,0,0,0',
                  '61544,"Zero Weight Slot 0",169,13069,0,0,0,1,1,1',
                  '270313,"Zero Weight Slot 0",1126,15435,0,0,0,1,1,1',
                  '121295,"Zero Weight Slot 0",56187,11686,0,0,0,1,1,1',
                  '130357,"Zero Weight Slot 0",56187,11686,0,0,0,1,0,0']),
    "CreatureDisplayInfo": ("ID,ModelID,TextureVariationFileDataID_0,TextureVariationFileDataID_1",
                            ["7937,4401,130000,0",
                             "169,24,124638,0",
                             "13069,1731,0,0",
                             "1126,24,124638,0",
                             "15435,2206,0,0",
                             "56187,114,0,0",
                             "11686,1731,0,0"]),
    "CreatureModelData": ("ID,FileDataID",
                         ["4401,140000", "24,124637", "1731,124640",
                          "2206,124639", "114,125512"]),
}


def write_fixture(root: Path) -> None:
    root.mkdir(parents=True, exist_ok=True)
    for name, (header, rows) in FIXTURE.items():
        (root / f"{name}.csv").write_text(
            "\n".join([header] + rows) + "\n", encoding="utf-8")


def self_test() -> int:
    import shutil
    import tempfile
    failures = []

    def check(ok, what):
        if not ok:
            failures.append(what)

    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        write_fixture(root / "tables")
        tables = Tables(root / "tables")

        # 1. The item chain resolves to the M2 and the material BLP.
        plan = plan_for(tables, "item", 25)
        check(plan["m2_fdid"] == 148132, f"item 25 M2 is {plan['m2_fdid']}, not 148132")
        check(plan["display_id"] == 1542, f"item 25 display is {plan['display_id']}, not 1542")
        check([t["fdid"] for t in plan["textures"]] == [148134],
              f"item 25 textures are {plan['textures']}")

        # 2. The NPC chain resolves through the creature tables.
        npc = plan_for(tables, "npc", 2671)
        check(npc["m2_fdid"] == 140000, f"npc 2671 M2 is {npc['m2_fdid']}, not 140000")
        check([t["fdid"] for t in npc["textures"]] == [130000],
              f"npc 2671 textures are {npc['textures']}")

        # 2b. DisplayProbability beats DisplayID_0. Each of these four names
        # a zero-weight slot 0 and a weighted slot 1; the resolver must follow
        # the weight. The zero-weight models are the ones the old resolver
        # baked: 124637 is the holder PNG at sha256
        # 2b5bcf26123c0c31d273dc1db516d29dc88ac2a62520e9e9636c659c2d59a2ef
        # (61544/270313), 125512 is the wrong model for 121295/130357.
        expected = {
            61544: (13069, 124640, 124637),
            270313: (15435, 124639, 124637),
            121295: (11686, 124640, 125512),
            130357: (11686, 124640, 125512),
        }
        for npc_id, (display_id, m2_fdid, stale_model) in expected.items():
            plan = plan_for(tables, "npc", npc_id)
            check(plan["display_id"] == display_id,
                  f"npc {npc_id} resolved display {plan['display_id']}, not {display_id}")
            check(plan["m2_fdid"] == m2_fdid,
                  f"npc {npc_id} resolved model {plan['m2_fdid']}, not {m2_fdid}")
            check(plan["display_slot"] == 1,
                  f"npc {npc_id} resolved slot {plan['display_slot']}, not the weighted slot 1")
            check(f"DisplayID_1={display_id}" in plan["source"]["Creature"],
                  f"npc {npc_id} provenance does not name slot 1: "
                  f"{plan['source']['Creature']!r}")
            check(plan["m2_fdid"] != stale_model,
                  f"npc {npc_id} still resolved the zero-weight model {stale_model}")

        # 2c. 121295/130357's weighted display has no texture: the refusal
        # must name the display/model the resolver chose, not the zero-weight
        # slot, and must not serve a stale holder out of the cache.
        for npc_id in (121295, 130357):
            plan = plan_for(tables, "npc", npc_id)
            try:
                bake_one("npc", npc_id, plan, tables=tables, forge=Path("/nonexistent"),
                         defs="", raw=Path("/nonexistent"),
                         store=Path("/nonexistent/cache-store"), cache=Path("/nonexistent"),
                         serve=None, size=64, plan_only=False, force=False)
                failures.append(f"npc {npc_id} baked instead of refusing (no texture)")
            except BakeError as exc:
                check("no texture" in str(exc),
                      f"npc {npc_id} refused without the no-texture reason: {exc!r}")
                check("display 11686" in str(exc) and "model 124640" in str(exc),
                      f"npc {npc_id} refusal names the wrong display/model: {exc!r}")
            # A cache holding the old holder must not be reported as a warm
            # hit for the new plan: the plan now has no textures, so the bake
            # must refuse rather than hand back the old PNG as "cached".
            stale_cache = Path(tempfile.mkdtemp()) / "npc"
            stale_cache.mkdir(parents=True, exist_ok=True)
            (stale_cache / f"{npc_id}.png").write_bytes(b"not-a-png")
            try:
                result = bake_one(
                    "npc", npc_id, plan, tables=tables, forge=Path("/nonexistent"),
                    defs="", raw=Path("/nonexistent"),
                    store=Path("/nonexistent/cache-store"), cache=stale_cache.parent,
                    serve=None, size=64, plan_only=False, force=False,
                    previous={"entity": f"npc/{npc_id}", "state": "rendered",
                              "display_id": 56187, "model_fdid": 125512,
                              "sha256": "0" * 64})
                failures.append(f"npc {npc_id} served a stale cache entry: {result}")
            except BakeError as exc:
                check("no texture" in str(exc),
                      f"npc {npc_id} did not evict the stale cache and refuse: {exc!r}")
                check(not (stale_cache / f"{npc_id}.png").exists(),
                      f"npc {npc_id} kept the stale holder PNG in the cache after "
                      "refusing — the reader's warm check would serve it")
            finally:
                shutil.rmtree(stale_cache.parent, ignore_errors=True)

        # 3. Every refusal dies by name.
        for kind, entity, expect in (
            ("item", 999, "no ItemModifiedAppearance row"),
            ("item", 26, "no ModelResourcesID_0"),
            ("item", 27, "no TextureFileData row"),
            ("npc", 900, "no DisplayID slot"),
            ("npc", 9999, "no Creature row"),
        ):
            try:
                plan_for(tables, kind, entity)
                failures.append(f"{kind} {entity} resolved instead of refusing ({expect})")
            except BakeError as exc:
                check(expect in str(exc),
                      f"{kind} {entity} refused with {exc!r}, not {expect!r}")

        # 4. A missing table is named, not walked.
        try:
            Tables(root / "empty").rows("ItemDisplayInfo")
            failures.append("a missing table was not refused")
        except BakeError as exc:
            check("ItemDisplayInfo.csv" in str(exc), f"missing table refused as {exc!r}")

        # 5. The skin fdid comes from the M2's own SFID chunk.
        m2 = root / "carrier.m2"
        m2.write_bytes(b"MD21" + b"\0" * 8 + b"SFID" + b"\0" * 4
                       + struct.pack("<I", 490774) + b"\0" * 8)
        check(sfid_of(m2) == 490774, f"sfid_of read {sfid_of(m2)}")
        try:
            (root / "nope.m2").write_bytes(b"MD21" + b"\0" * 64)
            sfid_of(root / "nope.m2")
            failures.append("an M2 without SFID was not refused")
        except BakeError as exc:
            check("SFID" in str(exc), f"SFID refusal was {exc!r}")
        try:
            sfid_of(root / "absent.m2")
            failures.append("a missing M2 was not refused")
        except BakeError as exc:
            check("cannot read" in str(exc), f"missing-M2 refusal was {exc!r}")

        # 6. A refusal publishes nothing. The reader's warm check looks at the
        # cache first, so a render written before the receipt checks passed
        # would put a refused entity on a page (refuted on item 19019,
        # 2026-12-17: its untextured render stayed at cache/item/19019.png). The stub job is a
        # real render_bust-shaped receipt with one unbound slot; the fetch and
        # extract seams are stubbed because this runs offline, and everything
        # between them — bake_one's ordering — is the code under test.
        stub = root / "stub-render.js"
        stub.write_text(
            "const fs = require('fs');\n"
            "const argv = process.argv;\n"
            "const jobs = JSON.parse(fs.readFileSync(argv[argv.indexOf('--manifest') + 1], 'utf8'));\n"
            "for (const job of jobs) fs.writeFileSync(job.out, Buffer.from('png'));\n"
            "console.log(JSON.stringify({receipts: {[jobs[0].out]: {camera: 'whole', "
            "surfaces: 1, tris: 1, untextured: ['1']}}, failed: 0}));\n",
            encoding="utf-8")

        def stub_extract(forge, defs, store, fdid, suffix, work_dir) -> Path:
            work_dir.mkdir(parents=True, exist_ok=True)
            path = work_dir / f"{fdid}{suffix}"
            if suffix == ".m2":
                path.write_bytes(b"MD21" + b"\0" * 8 + b"SFID" + b"\0" * 4
                                 + struct.pack("<I", 490774) + b"\0" * 8)
            else:
                path.write_bytes(b"fixture-bytes")
            return path

        saved = {name: globals()[name] for name in ("fetch", "extract", "BATCH")}
        try:
            globals()["fetch"] = lambda *args, **kwargs: None
            globals()["extract"] = stub_extract
            globals()["BATCH"] = stub
            publish_cache = root / "publish-cache"
            bake_plan = {"display_id": 1, "m2_fdid": 2, "source": {},
                         "textures": [{"slot": 0, "fdid": 3}]}
            try:
                bake_one("item", 5, bake_plan, tables=tables, forge=root / "forge",
                         defs="", raw=root, store=root / "store",
                         cache=publish_cache, serve=publish_cache / "served",
                         size=64, force=False, plan_only=False)
                failures.append("an untextured record was published, not refused")
            except BakeError as exc:
                check("untextured" in str(exc), f"untextured refusal was {exc!r}")
            check(not (publish_cache / "item" / "5.png").exists(),
                  "a refused bake left a PNG in the cache — the reader's warm "
                  "check would serve it as this entity's render")
            check(not (publish_cache / "served" / "item" / "5.png").exists(),
                  "a refused bake left a PNG in the served root")
        finally:
            for name, value in saved.items():
                globals()[name] = value

        # 7. `--verify` refuses a cache holding bytes for a record the report
        # calls refused: the leftover a pre-fix bake could leave behind.
        report = root / "verify-report.json"
        report.write_text(json.dumps({"entities": {
            "item/5": {"state": "refused", "why": "untextured"},
            "item/6": {"state": "rendered",
                       "sha256": "8f8cbb7dcf46e0bc7d53265749a6c17d116093a6ba95e442764060c76fd4a86c"}}}),
            encoding="utf-8")
        cache6 = root / "verify-cache"
        (cache6 / "item").mkdir(parents=True, exist_ok=True)
        (cache6 / "item/5.png").write_bytes(b"png")
        (cache6 / "item/6.png").write_bytes(b"png")
        check(verify(report, cache6, quiet=True) == 1,
              "verify accepted a refused entity's leftover PNG in the cache")

        # 8. D2/D5, the checks that would have caught items 18876/279246 (a
        # 477-byte blank PNG published as 'rendered') and the lost receipt.
        # A render_bust-shaped RGBA PNG (filter-none, one IDAT) in two states:
        # fully transparent and fully opaque.
        def rgba_png(side: int, alpha: int) -> bytes:
            def chunk(kind: bytes, payload: bytes) -> bytes:
                return (struct.pack(">I", len(payload)) + kind + payload
                        + struct.pack(">I", zlib.crc32(kind + payload) & 0xffffffff))
            ihdr = struct.pack(">IIBBBBB", side, side, 8, 6, 0, 0, 0)
            raw = b"".join(b"\x00" + bytes([0, 0, 0, alpha]) * side
                           for _ in range(side))
            return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr)
                    + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))

        drawn = {"png": rgba_png(20, 255)}  # what the stub renderer writes

        def stub_run(argv, what):
            manifest = Path(argv[argv.index("--manifest") + 1])
            jobs = json.loads(manifest.read_text(encoding="utf-8"))
            out = jobs[0]["out"]
            Path(out).write_bytes(drawn["png"])
            return json.dumps({"failed": 0, "receipts": {
                out: {"camera": "whole", "surfaces": 1, "tris": 1,
                      "untextured": []}}})

        saved8 = {name: globals()[name]
                  for name in ("run", "fetch", "extract", "BATCH")}
        try:
            globals()["run"] = stub_run
            globals()["fetch"] = lambda *a, **k: None
            globals()["extract"] = stub_extract
            globals()["BATCH"] = root / "carrier.m2"  # is_file true; run is stubbed
            plan8 = {"display_id": 1, "m2_fdid": 2, "source": {"probe": "x"},
                     "textures": [{"slot": 0, "fdid": 3}]}

            def bake8(cache8, serve8, force=False, previous=None):
                return bake_one("item", 8, plan8, tables=tables,
                                forge=root / "forge", defs="", raw=root,
                                store=root / "store", cache=cache8, serve=serve8,
                                size=20, force=force, plan_only=False,
                                previous=previous)

            # (a) D5: a good draw is 'rendered' with a non-empty receipt.
            good = root / "d2-good-cache"
            rec = bake8(good, good / "served")
            check(rec.get("state") == "rendered",
                  f"a good draw was not rendered: {rec}")
            check(bool(rec.get("receipt")),
                  f"a rendered entry carries an empty receipt (D5): {rec.get('receipt')!r}")

            # (b) D2 draw: a blank draw is refused by name; nothing published.
            drawn["png"] = rgba_png(20, 0)
            blank = root / "d2-blank-cache"
            try:
                bake8(blank, blank / "served")
                failures.append("a blank draw was published instead of refused (D2)")
            except BakeError as exc:
                check("coverage" in str(exc) or "blank" in str(exc)
                      or "opaque" in str(exc),
                      f"a blank draw was refused without a named reason: {exc!r}")
            check(not (blank / "item" / "8.png").exists(),
                  "a refused blank draw left a PNG in the cache")
            check(not (blank / "served" / "item" / "8.png").exists(),
                  "a refused blank draw left a PNG in the served root")

            # (c) D2 cache-hit: a blank cached PNG is evicted and re-baked,
            # never re-served as 'cached'.
            stale = root / "d2-stale-cache"
            (stale / "item").mkdir(parents=True, exist_ok=True)
            (stale / "item" / "8.png").write_bytes(rgba_png(20, 0))
            drawn["png"] = rgba_png(20, 255)  # the re-bake draws a real model
            rec = bake8(stale, stale / "served")
            check(rec.get("state") != "cached",
                  f"a blank cache entry was re-served as 'cached' (D2): {rec}")
            check(rec.get("state") == "rendered",
                  f"a blank cache entry was not re-baked into a render: {rec}")
            check(png_coverage(stale / "item" / "8.png")[0] > 0,
                  "the re-baked cache still holds a blank PNG")

            # (d) A warm cache for the same plan is still a hit: the plan-aware
            # check must not evict a legitimate render (the 175 shared).
            again = bake8(good, good / "served", previous=rec)
            check(again.get("state") == "cached"
                  and again.get("sha256") == rec.get("sha256"),
                  f"a warm cache for the same plan was not served (D-cache): {again}")

            # (e) A warm cache for a DIFFERENT plan is not a hit: the old
            # render must be evicted and redrawn, never re-served under the
            # new display/model (the 61544 holder).
            stale_other = root / "d2-other-plan"
            stale_other.mkdir(parents=True, exist_ok=True)
            (stale_other / "item").mkdir(parents=True, exist_ok=True)
            old_png = rgba_png(20, 255)
            (stale_other / "item" / "8.png").write_bytes(old_png)
            old_sha = sha256_of(stale_other / "item" / "8.png")
            drawn["png"] = rgba_png(20, 255) + b"redrawn"
            redrawn = bake8(stale_other, stale_other / "served",
                            previous={"entity": "item/8", "state": "rendered",
                                      "display_id": plan8["display_id"] + 1,
                                      "model_fdid": plan8["m2_fdid"] + 1,
                                      "sha256": old_sha})
            check(redrawn.get("state") == "rendered"
                  and redrawn.get("sha256") != old_sha,
                  f"a cache for a different plan was re-served (D-cache): {redrawn}")
            check(sha256_of(stale_other / "item" / "8.png") == redrawn.get("sha256"),
                  "the cache still held the old plan's bytes after a re-bake")
            drawn["png"] = rgba_png(20, 255)
        finally:
            for name, value in saved8.items():
                globals()[name] = value

    for failure in failures:
        print(f"FAIL {failure}")
    if failures:
        return 1
    print("self-test: both chains resolve, every refusal dies by name, display weights "
          "hold, SFID reads, blank-refusal and receipt hold (clean)")
    return 0


# ---------------------------------------------------------------- verify + main

def verify(report: Path, cache: Path, quiet: bool = False) -> int:
    if not report.is_file():
        print(f"no report at {report}", file=sys.stderr)
        return 3
    document = json.loads(report.read_text(encoding="utf-8"))
    problems = []
    for entity, record in sorted(document.get("entities", {}).items()):
        png = cache / f"{entity}.png"
        if record.get("state") != "rendered":
            # A refusal must leave the reader nothing to find: the warm check
            # looks at the cache first, so bytes here would put a refused
            # entity on a page as if it had a model.
            if png.is_file():
                problems.append(f"{entity}: refused ({record.get('why')}), but the "
                                f"cache holds a PNG — the page would serve it")
            continue
        if not png.is_file():
            problems.append(f"{entity}: no PNG in the cache")
        elif sha256_of(png) != record.get("sha256"):
            problems.append(f"{entity}: sha256 moved since the report")
    for problem in problems:
        if not quiet:
            print(f"FAIL {problem}")
    if problems:
        return 1
    print(f"verify: {report} matches the cache for every rendered entity")
    return 0


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--kind", choices=KINDS)
    ap.add_argument("--id", type=int, action="append", default=[],
                    help="entity id; repeat for several")
    ap.add_argument("--tables", type=Path, action="append", default=None,
                    help="client-tables CSV dir; repeat to search several in order "
                         f"(default: {TABLES})")
    ap.add_argument("--raw", type=Path, default=RAW)
    ap.add_argument("--store", type=Path, default=CACHE / "store")
    ap.add_argument("--cache", type=Path, default=CACHE)
    ap.add_argument("--serve-dir", type=Path, default=SERVE,
                    help="where a bake leaves the served copies (site/dist/renders/)")
    ap.add_argument("--report", type=Path, default=REPORT)
    ap.add_argument("--size", type=int, default=SIZE)
    ap.add_argument("--plan", action="store_true", help="resolve and price, draw nothing")
    ap.add_argument("--force", action="store_true", help="re-render even when cached")
    ap.add_argument("--verify", action="store_true", help="re-read the report, draw nothing")
    args = ap.parse_args(argv)

    if args.self_test:
        return self_test()
    if args.verify:
        return verify(args.report, args.cache)
    if not args.kind or not args.id:
        ap.error("--kind and at least one --id are required (or --self-test/--verify)")

    tables = Tables(args.tables or [TABLES])
    forge = Path(os.environ.get("FORGE", "forge"))
    defs = os.environ.get("DEFS", "")
    if not args.plan and not forge.is_file():
        print(f"no forge at {forge} (set FORGE)", file=sys.stderr)
        return 3

    document: dict = (json.loads(args.report.read_text(encoding="utf-8"))
                      if args.report.is_file() else {})
    if not document:
        document = {"kind": args.kind, "size": args.size, "camera": {
            "yaw": WHOLE_YAW, "pitch": WHOLE_PITCH}, "entities": {}}
    entities = document.setdefault("entities", {})
    failures = 0
    for entity_id in sorted(set(args.id)):
        key = f"{args.kind}/{entity_id}"
        try:
            plan = plan_for(tables, args.kind, entity_id)
            record = bake_one(args.kind, entity_id, plan, tables=tables, forge=forge,
                              defs=defs, raw=args.raw, store=args.store,
                              cache=args.cache, serve=args.serve_dir,
                              size=args.size, plan_only=args.plan, force=args.force,
                              previous=entities.get(key))
        except BakeError as exc:
            record = {"entity": key, "state": "refused", "why": str(exc)}
            failures += 1
        entities[key] = record
        print(json.dumps(record, sort_keys=True))
    if not args.plan:
        args.report.parent.mkdir(parents=True, exist_ok=True)
        args.report.write_text(json.dumps(document, indent=1, sort_keys=True) + "\n",
                               encoding="utf-8")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
