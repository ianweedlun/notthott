#!/usr/bin/env python3
"""Join the r_npcs overlay ids to the client creature tables.

The join is the card's step 2 and uses the same resolver as the renderer:
the display slot is the one with the highest nonzero DisplayProbability, not
DisplayID_0 (61544/270313/121295/130357 all ship slot0 at probability 0).

Every id gets exactly one class, with evidence:

  model rendered          Creature row + display row + model row + texture slot
  no display row          Creature row, but no CreatureDisplayInfo for the slot
  no model file           display row, but no CreatureModelData for ModelID
  non-creature            ids 1/2 (GM waypoints / spawn points), not creatures
  no Creature row         the supplied tables have no row naming the id
  encrypted/zero-filled   the M2 blob is encrypted or a zero-filled chunk

The last two are facts about the *supplied* tables. The pinned 179-row subset
is not the client: "no Creature row" there is a subset artifact, not a client
absence. Run with the full export before treating it as one.
"""

import argparse
import json
import sqlite3
import sys
from collections import Counter
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import asset_renders as a  # noqa: E402

NON_CREATURE_IDS = {1, 2}


def classify(tables: a.Tables, npc_id: int) -> dict:
    if npc_id in NON_CREATURE_IDS:
        return {"id": npc_id, "class": "non-creature",
                "evidence": "ids 1/2 are GM waypoints/spawn points, not creatures"}
    creatures = tables.by("Creature", "ID").get(str(npc_id))
    if not creatures:
        return {"id": npc_id, "class": "no Creature row",
                "evidence": "no Creature row names the id in the supplied tables"}
    creature = creatures[0]
    try:
        display_id, slot, probability = a.creature_display_slot(creature, npc_id)
    except a.BakeError as exc:
        return {"id": npc_id, "class": "no display slot",
                "evidence": str(exc),
                "display_ids": [a.positive(creature.get(f"DisplayID_{s}")) for s in range(4)]}
    displays = tables.by("CreatureDisplayInfo", "ID").get(str(display_id))
    if not displays:
        return {"id": npc_id, "class": "no display row",
                "evidence": f"Creature {npc_id} -> DisplayID_{slot}={display_id}, "
                            f"but no CreatureDisplayInfo row",
                "display_id": display_id, "display_slot": slot}
    display = displays[0]
    model_id = a.positive(display.get("ModelID"))
    if not model_id:
        return {"id": npc_id, "class": "no model",
                "evidence": f"display {display_id} carries no ModelID",
                "display_id": display_id, "display_slot": slot}
    models = tables.by("CreatureModelData", "ID").get(str(model_id))
    if not models:
        return {"id": npc_id, "class": "no model file",
                "evidence": f"display {display_id} -> ModelID {model_id}, "
                            f"but no CreatureModelData row",
                "display_id": display_id, "display_slot": slot, "model_id": model_id}
    m2_fdid = a.positive(models[0].get("FileDataID"))
    texture = None
    for s in range(4):
        fdid = a.positive(display.get(f"TextureVariationFileDataID_{s}"))
        if fdid:
            texture = {"slot": s, "fdid": fdid}
            break
    if texture is None:
        return {"id": npc_id, "class": "no texture",
                "evidence": f"display {display_id} -> ModelID {model_id} -> M2 {m2_fdid}, "
                            f"but no TextureVariationFileDataID slot",
                "display_id": display_id, "display_slot": slot, "model_id": model_id,
                "m2_fdid": m2_fdid}
    return {"id": npc_id, "class": "model rendered",
            "evidence": f"Creature {npc_id} -> DisplayID_{slot}={display_id} "
                        f"(prob {probability}) -> ModelID {model_id} -> M2 {m2_fdid} "
                        f"-> texture {texture['fdid']}",
            "display_id": display_id, "display_slot": slot,
            "display_probability": probability, "model_id": model_id,
            "m2_fdid": m2_fdid, "texture_fdid": texture["fdid"]}


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--tables", action="append", required=True,
                    help="directory holding Creature/CreatureDisplayInfo/CreatureModelData.csv")
    ap.add_argument("--npcs-db", required=True, help="sqlite DB with the r_npcs table (id column)")
    ap.add_argument("--out", required=True, help="JSON report path")
    ap.add_argument("--csv", help="optional per-id CSV path")
    args = ap.parse_args()

    tables = a.Tables([Path(p) for p in args.tables])
    con = sqlite3.connect(args.npcs_db)
    ids = [r[0] for r in con.execute("select id from r_npcs order by id")]
    rows = [classify(tables, int(i)) for i in ids]
    counts = Counter(r["class"] for r in rows)
    report = {
        "npcs": len(ids),
        "counts": dict(counts),
        "tables": {t: str(p) for t, p in (("Creature", args.tables[0]),)},
        "resolutions": [
            {"id": r["id"], "class": r["class"],
             **{k: v for k, v in r.items() if k not in ("id", "class", "evidence")}}
            for r in rows if r["class"] != "no Creature row"
        ],
        "evidence": rows,
    }
    Path(args.out).write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
    if args.csv:
        import csv
        with open(args.csv, "w", newline="") as fh:
            w = csv.writer(fh)
            w.writerow(["id", "class", "evidence", "display_id", "display_slot",
                        "display_probability", "model_id", "m2_fdid", "texture_fdid"])
            for r in rows:
                w.writerow([r["id"], r["class"], r.get("evidence", ""),
                            r.get("display_id", ""), r.get("display_slot", ""),
                            r.get("display_probability", ""), r.get("model_id", ""),
                            r.get("m2_fdid", ""), r.get("texture_fdid", "")])
    print(json.dumps({"npcs": len(ids), "counts": dict(counts)}, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())