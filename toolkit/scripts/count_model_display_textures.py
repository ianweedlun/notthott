#!/usr/bin/env python3
"""Reproducibly measure 0/0 model rows and client display-layer texture bindings.

Reads the pinned model sidecar manifest and pinned client SQLite export read-only
and reports:
  - exported rows with materials == 0 and textures == 0 (total, item, creature)
  - zero-material item rows with ItemDisplayInfo.ModelMaterialResourcesID_0..1
    resolving to TextureFileData.FileDataID > 0
  - zero-material creature rows with CreatureDisplayInfo.TextureVariationFileDataID_0 > 0
    (and 0..3 > 0)

No files, manifests, or GLBs are modified.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sqlite3
from pathlib import Path

DEFAULT_MANIFEST = "/home/ian/notthott-artifacts/models-71542/manifest.json"
DEFAULT_DB = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def measure(manifest_path: Path, db_path: Path) -> dict:
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    exported = [r for r in manifest.get("models", {}).values() if r.get("status") == "exported"]
    zero_rows = [r for r in exported if r.get("materials") == 0 and r.get("textures") == 0]
    zero_items = [r for r in zero_rows if r.get("first_set_kind") == "item"]
    zero_creatures = [r for r in zero_rows if r.get("first_set_kind") == "creature"]

    conn = sqlite3.connect(f"file:{db_path.resolve()}?mode=ro", uri=True)
    try:
        item_with_mr = 0
        item_with_tfd = 0
        for row in zero_items:
            dids = sorted({
                int(e["item_display_info_id"])
                for e in row.get("entities", [])
                if e.get("item_display_info_id")
            })
            if not dids:
                continue
            placeholders = ",".join("?" for _ in dids)
            mr_rows = conn.execute(
                f"SELECT ModelMaterialResourcesID_0, ModelMaterialResourcesID_1 "
                f"FROM ItemDisplayInfo WHERE ID IN ({placeholders})",
                dids,
            ).fetchall()
            mrs = sorted({int(x) for mr_row in mr_rows for x in mr_row if x and int(x) > 0})
            if mrs:
                item_with_mr += 1
                mr_placeholders = ",".join("?" for _ in mrs)
                tfd_count = conn.execute(
                    f"SELECT COUNT(*) FROM TextureFileData "
                    f"WHERE MaterialResourcesID IN ({mr_placeholders}) AND FileDataID > 0",
                    mrs,
                ).fetchone()[0]
                if tfd_count > 0:
                    item_with_tfd += 1

        creature_v0 = 0
        creature_v0_to_3 = 0
        for row in zero_creatures:
            dids = sorted({
                int(e["creature_display_info_id"])
                for e in row.get("entities", [])
                if e.get("creature_display_info_id")
            })
            if not dids:
                continue
            placeholders = ",".join("?" for _ in dids)
            v0_count = conn.execute(
                f"SELECT COUNT(*) FROM CreatureDisplayInfo "
                f"WHERE ID IN ({placeholders}) AND TextureVariationFileDataID_0 > 0",
                dids,
            ).fetchone()[0]
            if v0_count > 0:
                creature_v0 += 1
            v03_count = conn.execute(
                f"SELECT COUNT(*) FROM CreatureDisplayInfo "
                f"WHERE ID IN ({placeholders}) AND ("
                f"TextureVariationFileDataID_0 > 0 OR TextureVariationFileDataID_1 > 0 OR "
                f"TextureVariationFileDataID_2 > 0 OR TextureVariationFileDataID_3 > 0)",
                dids,
            ).fetchone()[0]
            if v03_count > 0:
                creature_v0_to_3 += 1
    finally:
        conn.close()

    exported_n = len(exported)
    zero_n = len(zero_rows)
    pct = round((zero_n * 100.0 / exported_n), 1) if exported_n else 0.0
    return {
        "asset_build": manifest.get("build", ""),
        "asset_build_key": manifest.get("build_key", ""),
        "manifest_path": str(manifest_path),
        "manifest_sha256": sha256_file(manifest_path),
        "db_path": str(db_path),
        "exported_total": exported_n,
        "zero_material_total": zero_n,
        "zero_material_pct": pct,
        "zero_material_items": len(zero_items),
        "zero_material_creatures": len(zero_creatures),
        "item_display_material_resources_gt0": item_with_mr,
        "item_display_texture_file_data_gt0": item_with_tfd,
        "creature_display_texture_v0_gt0": creature_v0,
        "creature_display_texture_v0_to_3_gt0": creature_v0_to_3,
    }


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--manifest", type=Path, default=Path(DEFAULT_MANIFEST))
    ap.add_argument("--db", type=Path, default=Path(DEFAULT_DB))
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args()

    res = measure(args.manifest, args.db)
    if args.json:
        print(json.dumps(res, indent=2, sort_keys=True))
    else:
        print(
            f"build={res['asset_build']} key={res['asset_build_key']} "
            f"manifest_sha256={res['manifest_sha256']}"
        )
        print(
            f"zero_material={res['zero_material_total']}/{res['exported_total']} "
            f"({res['zero_material_pct']}%; item={res['zero_material_items']} "
            f"creature={res['zero_material_creatures']})"
        )
        print(
            f"item_display_texture_file_data_gt0={res['item_display_texture_file_data_gt0']}/{res['zero_material_items']} "
            f"(mr_gt0={res['item_display_material_resources_gt0']})"
        )
        print(
            f"creature_display_texture_v0_gt0={res['creature_display_texture_v0_gt0']}/{res['zero_material_creatures']} "
            f"(v0_to_3={res['creature_display_texture_v0_to_3_gt0']})"
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
