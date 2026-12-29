#!/usr/bin/env python3
"""Generate head/internal/surfaces/records/npc_icons.json (NPC icon Slice A).

Derivation (brief 2026-12-29 section 3.2, per eglink creature_id == oracle npc id):
  1. parse creature_details.displays_json -> CreatureDisplayInfo.ID ->
     PortraitTextureFileDataID; the first non-zero wins -> tier "portrait".
  2. else creature_details.family -> CreatureFamily.ID -> IconFileID; if > 0
     -> tier "family".
  3. else no held icon (placeholder).

Asserts 34 portrait / 506 family-only / 540 union and the three id-list
sha256 pins from the brief, then writes the committed artifact. The artifact
carries npc_id -> {tier, fdid} only: no names, no art. Regeneration is
byte-identical (fixed GENERATED_AT, sorted entries, fixed input pins).

Read-only: the three SQLite exports are opened with mode=ro + query_only.
Exit non-zero on any drift (counts, hashes, or a served NPC outside the oracle).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sqlite3
import sys
from pathlib import Path

EGLINK_DEFAULT = "/home/ian/notthott-data/world-eglink-36695d33.sqlite"
CLIENT_DEFAULT = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
ORACLE_DEFAULT = "/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite"
ICONS_MAP_DEFAULT = "/home/ian/notthott-icons/icons-map.json"
OUT_DEFAULT = "head/internal/surfaces/records/npc_icons.json"

GENERATED_AT = "2026-12-29T00:00:00Z"

EXPECTED_COUNTS = {"portrait": 34, "family": 506, "union": 540}
EXPECTED_ID_HASHES = {
    "portrait": "a666be3614279566faa8bf513f365d6babaf6b8a43edeec928286d7223f898cd",
    "family_only": "ff258e29b6ec3ac3b1b6088c292a1c266834490381d9f3ef948842eb37b664ef",
    "union": "93474b79af057491e6bdb0b3d7aaa59f6178f153cd07a351331c9f8a279d14d9",
}
EXPECTED_ORACLE_NPCS = 15829


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def sha256_ids(ids: list[int]) -> str:
    return hashlib.sha256(("\n".join(str(i) for i in sorted(ids)) + "\n").encode()).hexdigest()


def ro(path: str) -> sqlite3.Connection:
    con = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    con.execute("PRAGMA query_only=ON")
    return con


def load_display_portraits(client_db: str) -> dict[int, int]:
    con = ro(client_db)
    try:
        rows = con.execute(
            "SELECT ID, PortraitTextureFileDataID FROM CreatureDisplayInfo "
            "WHERE PortraitTextureFileDataID > 0"
        ).fetchall()
    finally:
        con.close()
    return {int(i): int(f) for i, f in rows}


def load_family_icons(client_db: str) -> dict[int, int]:
    con = ro(client_db)
    try:
        rows = con.execute(
            "SELECT ID, IconFileID FROM CreatureFamily WHERE IconFileID > 0"
        ).fetchall()
    finally:
        con.close()
    return {int(i): int(f) for i, f in rows}


def load_world(world_db: str) -> list[tuple[int, int | None, str]]:
    con = ro(world_db)
    try:
        rows = con.execute(
            "SELECT creature_id, family, displays_json FROM creature_details"
        ).fetchall()
    finally:
        con.close()
    return [(int(c), None if f is None else int(f), dj or "") for c, f, dj in rows]


def load_oracle_npcs(oracle_db: str) -> set[int]:
    con = ro(oracle_db)
    try:
        rows = con.execute("SELECT id FROM npcs").fetchall()
    finally:
        con.close()
    return {int(r[0]) for r in rows}


def derive(
    world_rows: list[tuple[int, int | None, str]],
    portraits: dict[int, int],
    families: dict[int, int],
) -> dict[int, tuple[str, int]]:
    out: dict[int, tuple[str, int]] = {}
    for creature_id, family, displays_json in world_rows:
        fdid: int | None = None
        tier = ""
        try:
            displays = json.loads(displays_json) if displays_json else []
        except json.JSONDecodeError:
            displays = []
        for entry in displays:
            display_id = entry.get("displayId") if isinstance(entry, dict) else None
            if display_id is None:
                continue
            portrait = portraits.get(int(display_id))
            if portrait and portrait > 0:
                fdid, tier = portrait, "portrait"
                break
        if fdid is None and family is not None:
            icon = families.get(family)
            if icon and icon > 0:
                fdid, tier = icon, "family"
        if tier:
            out[creature_id] = (tier, fdid)
    return out


def build(eglink: str, client: str, oracle: str, icons_map: str) -> tuple[dict, dict]:
    world_rows = load_world(eglink)
    portraits = load_display_portraits(client)
    families = load_family_icons(client)
    oracle_ids = load_oracle_npcs(oracle)
    derived = derive(world_rows, portraits, families)

    outside = sorted(set(derived) - oracle_ids)
    if outside:
        raise SystemExit(f"drift: {len(outside)} derived ids absent from oracle npcs: {outside[:10]}")

    entries = [
        {"npc_id": nid, "tier": tier, "fdid": fdid}
        for nid, (tier, fdid) in sorted(derived.items())
        if nid in oracle_ids
    ]
    portrait_ids = [e["npc_id"] for e in entries if e["tier"] == "portrait"]
    family_ids = [e["npc_id"] for e in entries if e["tier"] == "family"]
    counts = {"portrait": len(portrait_ids), "family": len(family_ids), "union": len(entries)}

    for tier, want in EXPECTED_COUNTS.items():
        key = "family" if tier == "family" else tier
        if counts[key] != want:
            raise SystemExit(f"drift: {tier} count {counts[key]} != expected {want}")
    if counts["union"] != EXPECTED_COUNTS["union"]:
        raise SystemExit(f"drift: union {counts['union']} != 540")
    if len(oracle_ids) != EXPECTED_ORACLE_NPCS:
        raise SystemExit(f"drift: oracle npcs {len(oracle_ids)} != {EXPECTED_ORACLE_NPCS}")

    id_hashes = {
        "portrait": sha256_ids(portrait_ids),
        "family_only": sha256_ids(family_ids),
        "union": sha256_ids([e["npc_id"] for e in entries]),
    }
    for key, want in EXPECTED_ID_HASHES.items():
        if id_hashes[key] != want:
            raise SystemExit(f"drift: {key} id-list sha256 {id_hashes[key]} != {want}")

    # Sidecar presence: 538 of the 540 NPCs render from the pinned sidecar;
    # the remaining 2 share FDID 237293 (the single documented extraction).
    try:
        manifest = json.loads(Path(icons_map).read_text())
        manifest_ids = {int(e["fileDataID"]) for e in manifest.get("icons", [])}
    except Exception as exc:  # noqa: BLE001 - report, never silently pass
        raise SystemExit(f"drift: cannot read icons map {icons_map}: {exc}") from exc
    missing_from_manifest = sorted({e["fdid"] for e in entries} - manifest_ids)
    if len(missing_from_manifest) != 1 or missing_from_manifest[0] != 237293:
        raise SystemExit(
            "drift: expected exactly FDID 237293 absent from the sidecar manifest, "
            f"found {missing_from_manifest}"
        )

    header = {
        "format": "npc-icons/v1",
        "generated_at": GENERATED_AT,
        "derivation": "eglink creature_details.displays_json -> CreatureDisplayInfo.PortraitTextureFileDataID (portrait), else creature_details.family -> CreatureFamily.IconFileID (family); first non-zero in display order",
        "counts": {
            "portrait": counts["portrait"],
            "family": counts["family"],
            "union": counts["union"],
            "oracle_npcs": EXPECTED_ORACLE_NPCS,
            "served_list_rows": 15817,
            "no_held_icon": EXPECTED_ORACLE_NPCS - counts["union"],
        },
        "id_list_sha256": id_hashes,
        "sources": [
            {"path": eglink, "sha256": sha256_file(eglink), "build": "1.60.1.71542", "role": "world:eglink creature_details"},
            {"path": client, "sha256": sha256_file(client), "build": "1.60.1.71619", "role": "client CreatureDisplayInfo/CreatureFamily"},
            {"path": oracle, "sha256": sha256_file(oracle), "build": "oracle v1.3", "role": "oracle npcs id universe"},
            {"path": icons_map, "sha256": sha256_file(icons_map), "build": "1.60.1.71542", "role": "icon sidecar manifest"},
        ],
        "entries": [
            {
                "npc_id": e["npc_id"],
                "tier": e["tier"],
                "fdid": e["fdid"],
                "sha256": hashlib.sha256(f"{e['npc_id']}|{e['tier']}|{e['fdid']}\n".encode()).hexdigest(),
            }
            for e in entries
        ],
    }
    return header, {
        "portrait_ids": portrait_ids,
        "family_ids": family_ids,
        "union_ids": [e["npc_id"] for e in entries],
    }


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--eglink", default=EGLINK_DEFAULT)
    ap.add_argument("--client", default=CLIENT_DEFAULT)
    ap.add_argument("--oracle", default=ORACLE_DEFAULT)
    ap.add_argument("--icons-map", default=ICONS_MAP_DEFAULT)
    ap.add_argument("--out", default=OUT_DEFAULT)
    args = ap.parse_args()

    header, _ = build(args.eglink, args.client, args.oracle, args.icons_map)
    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(header, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(
        f"wrote {out}: union={header['counts']['union']} "
        f"portrait={header['counts']['portrait']} family={header['counts']['family']} "
        f"entries={len(header['entries'])}"
    )
    print(f"id_list_sha256 union={header['id_list_sha256']['union']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())