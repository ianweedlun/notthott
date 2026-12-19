#!/usr/bin/env python3
"""The r_npcs join must resolve the display slot with the landed resolver.

Run: python3 testing/npc_join_contract.py --self-test

PR #703 was authored against the #702 branch's ``choose_display(creature)``;
#702 was closed and the resolver shipped as #704's
``creature_display_slot(creature, npc_id)``. On origin/main the join called an
attribute that does not exist and died with AttributeError before classifying
one id. This gate plants a Creature row whose zero-probability slot 0 names a
different display from the weighted slot 1 and requires the join to walk the
weighted slot into CreatureDisplayInfo/CreatureModelData. A resolver that
takes DisplayID_0, or calls an API that isn't in the shipped module, fails
here by name instead of yielding silently wrong answers.
"""
from __future__ import annotations

import argparse
import csv
import importlib.util
import pathlib
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCRIPTS = ROOT / "wow-sync" / "router" / "scripts"


def load(name: str, path: pathlib.Path):
    spec = importlib.util.spec_from_file_location(name, path)
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


sys.path.insert(0, str(SCRIPTS))
asset_renders = load("asset_renders", SCRIPTS / "asset_renders.py")
npc_join = load("npc_join", SCRIPTS / "npc_join.py")


def write_csv(path: pathlib.Path, columns: list[str], rows: list[dict]) -> None:
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(fh, fieldnames=columns)
        writer.writeheader()
        writer.writerows(rows)


def tables_for(root: pathlib.Path) -> object:
    """A three-table extract with one deliberately weighted Creature row."""
    write_csv(root / "Creature.csv",
              ["ID", "DisplayID_0", "DisplayID_1", "DisplayID_2",
               "DisplayID_3", "DisplayProbability_0", "DisplayProbability_1",
               "DisplayProbability_2", "DisplayProbability_3"],
              [{"ID": "61544", "DisplayID_0": "169", "DisplayID_1": "13069",
                "DisplayID_2": "0", "DisplayID_3": "0",
                "DisplayProbability_0": "0", "DisplayProbability_1": "100",
                "DisplayProbability_2": "0", "DisplayProbability_3": "0"}])
    write_csv(root / "CreatureDisplayInfo.csv",
              ["ID", "ModelID", "TextureVariationFileDataID_0"],
              [{"ID": "13069", "ModelID": "124640",
                "TextureVariationFileDataID_0": "900001"},
               {"ID": "169", "ModelID": "124640",
                "TextureVariationFileDataID_0": "900001"}])
    write_csv(root / "CreatureModelData.csv", ["ID", "FileDataID"],
              [{"ID": "124640", "FileDataID": "800001"}])
    return asset_renders.Tables([root])


def weighted_slot_wins(tables) -> None:
    row = npc_join.classify(tables, 61544)
    assert row["class"] == "model rendered", f"{row['class']}: {row['evidence']}"
    assert row["display_id"] == 13069, row["display_id"]
    assert row["display_slot"] == 1, row["display_slot"]
    assert row["display_probability"] == 100, row["display_probability"]
    assert row["model_id"] == 124640, row["model_id"]
    assert row["m2_fdid"] == 800001, row["m2_fdid"]
    assert row["texture_fdid"] == 900001, row["texture_fdid"]


def non_creature(tables) -> None:
    assert npc_join.classify(tables, 1)["class"] == "non-creature"
    assert npc_join.classify(tables, 2)["class"] == "non-creature"


def unknown_id_refuses(tables) -> None:
    row = npc_join.classify(tables, 999999)
    assert row["class"] == "no Creature row", row["class"]
    assert "no Creature row names the id" in row["evidence"]


def check(label: str, fn, tables) -> bool:
    try:
        fn(tables)
    except Exception as exc:  # a refusal is a failed check, not a crash
        print(f"  FAIL {label}: {type(exc).__name__}: {exc}")
        return False
    print(f"  ok   {label}")
    return True


def self_test() -> int:
    with tempfile.TemporaryDirectory() as tmp:
        tables = tables_for(pathlib.Path(tmp))
        results = [
            check("weighted slot wins, not DisplayID_0", weighted_slot_wins, tables),
            check("ids 1/2 are non-creature", non_creature, tables),
            check("unknown id refuses by name", unknown_id_refuses, tables),
        ]
    if not all(results):
        print("NPC_JOIN_CONTRACT FAIL")
        return 1
    print("NPC_JOIN_CONTRACT OK")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args()
    if not args.self_test:
        ap.error("only --self-test is supported")
    return self_test()


if __name__ == "__main__":
    sys.exit(main())
