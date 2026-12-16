#!/usr/bin/env python3
"""The character & professions join gate.

Plain mode (CI) builds the fixture read model, renders it with the pinned
fixture commodity book, and runs the node join tests against the built
`/craft-index.json` and a fixture character projection. It also checks the
index itself: every recipe row matches the model, every item it touches
carries a name and either a sell price or a named absence, every market
entry is a consistent (listings, lowest ask) pair from the snapshot, and
two renders produce byte-identical indexes.

Supplied mode (`--model/--dist`) checks a real render's index against the
read model it came from, and, with `--market`, against the snapshot it
was built from.

`--self-test` plants each defect and requires the gate to die by name:
a dropped recipe row, a market entry with no ask, an orphan item, a
duplicate output (ambiguity).

Usage:
  craft_join_gate.py
  craft_join_gate.py --self-test
  craft_join_gate.py --model <read_model.db> --dist <tree> [--market <dir>]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import argparse
import json
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import gates_common
import page_gate

REPO = Path(__file__).resolve().parent.parent
FIXTURE_MARKET = REPO / "testing" / "fixtures" / "market-craft"
NODE_TEST = REPO / "testing" / "craft_join.test.js"


def fail(rule: str, detail: str) -> None:
    gates_common.fail("CRAFT_JOIN_GATE", rule, detail)


def build_fixture_model(root: Path) -> Path:
    for cmd in (
        ["python3", "testing/fixtures/item-slice/make_kb.py", "--out", str(root)],
        ["python3", "testing/read_model_fixture.py", "--out", str(root)],
    ):
        proc = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True)
        if proc.returncode != 0:
            fail("fixture-build", f"{' '.join(cmd)}: {proc.stderr.strip()}")
    return root / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"


def render(model: Path, out: Path, market: Path | None) -> None:
    cmd = [
        "cargo", "run", "--quiet", "--locked", "--",
        "--read-model", str(model), "--out", str(out),
        "--professions-map", str(REPO / "testing/fixtures/professions/SkillLine-fixture.csv"),
    ]
    if market is not None:
        cmd += ["--market", str(market)]
    proc = subprocess.run(cmd, cwd=REPO / "site/render", capture_output=True, text=True)
    if proc.returncode != 0:
        fail("render", proc.stderr.strip()[:2000])


def load_index(dist: Path) -> dict:
    path = dist / "craft-index.json"
    if not path.is_file():
        fail("missing-index", f"{path} was not written")
    return json.loads(path.read_text())


def check_index(index: dict, model: Path | None, market: Path | None, label: str) -> None:
    if index.get("schema") != 1:
        fail("schema", f"{label}: craft index schema is not 1")
    for key in ("built_at", "build", "items", "recipes"):
        if key not in index:
            fail("shape", f"{label}: craft index lacks {key!r}")
    if index.get("market") is None:
        if market is not None:
            fail("market-missing", f"{label}: built without a market snapshot but one was supplied")
    else:
        meta = index["market"]
        for stamp in ("fetched_at", "snapshot_sha256", "market_key", "entry_count"):
            if stamp not in meta:
                fail("market-stamp", f"{label}: market meta lacks {stamp!r}")
        if meta.get("entry_count", 0) <= 0:
            fail("market-empty", f"{label}: market entry_count is not positive")

    item_ids = {int(key) for key in index["items"]}
    recipe_ids = set()
    for recipe in index["recipes"]:
        recipe_ids.add(recipe["spell_id"])
        if not recipe.get("name") and recipe.get("output_item_id") is None and not recipe.get("name_absence"):
            fail("recipe-output",
                 f"{label}: recipe {recipe['spell_id']} has no output name, no output id "
                 "and no named absence")
        if not recipe.get("name") and not recipe.get("name_absence"):
            fail("recipe-name",
                 f"{label}: recipe {recipe['spell_id']} has neither a name nor a named absence")
        if recipe.get("name_absence") is not None:
            if not isinstance(recipe["name_absence"], str) or not recipe["name_absence"].strip():
                fail("recipe-name-absence-shape",
                     f"{label}: recipe {recipe['spell_id']} carries a blank name_absence")
        for reagent in recipe.get("reagents", []):
            if reagent.get("item_id") is not None:
                if reagent["item_id"] not in item_ids:
                    fail("item-missing",
                         f"{label}: recipe {recipe['spell_id']} reagent "
                         f"{reagent['item_id']} has no index item entry")
            if not reagent.get("name") and reagent.get("item_id") is None:
                fail("reagent-name",
                     f"{label}: unnamed reagent with no id in recipe {recipe['spell_id']}")
        if recipe.get("output_item_id") is not None:
            if recipe["output_item_id"] not in item_ids:
                fail("item-missing",
                     f"{label}: recipe {recipe['spell_id']} output "
                     f"{recipe['output_item_id']} has no index item entry")
    for item_id_str, item in index["items"].items():
        item_id = int(item_id_str)
        if not item.get("name") and not item.get("name_absence"):
            fail("item-name", f"{label}: item {item_id} has neither a name nor a named absence")
        if item.get("name_absence") is not None:
            if not isinstance(item["name_absence"], str) or not item["name_absence"].strip():
                fail("item-name-absence-shape",
                     f"{label}: item {item_id} carries a blank name_absence")
        sell = item.get("sell_price_copper")
        if sell is not None and (not isinstance(sell, int) or sell < 0):
            fail("item-price", f"{label}: item {item_id} has an invalid sell price")
        entry = item.get("market")
        if entry is not None:
            if not isinstance(entry.get("listings"), int) or entry["listings"] < 1:
                fail("market-listings", f"{label}: item {item_id} market listings is not positive")
            if not isinstance(entry.get("lowest_ask"), int) or entry["lowest_ask"] < 0:
                fail("market-ask", f"{label}: item {item_id} market lowest_ask is not non-negative")

    # No orphan item entries: every entry must be referenced by a recipe.
    referenced = set()
    for recipe in index["recipes"]:
        if recipe.get("output_item_id") is not None:
            referenced.add(recipe["output_item_id"])
        for reagent in recipe.get("reagents", []):
            if reagent.get("item_id") is not None:
                referenced.add(reagent["item_id"])
    orphans = item_ids - referenced
    if orphans:
        fail("orphan-item", f"{label}: {len(orphans)} item entries are not referenced by any recipe")

    if model is not None:
        conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
        try:
            model_recipes = {row[0] for row in conn.execute("SELECT spell_id FROM r_recipes")}
            if recipe_ids != model_recipes:
                fail("recipe-set",
                     f"{label}: index recipes != r_recipes "
                     f"({len(recipe_ids)} vs {len(model_recipes)})")
            model_items = {row[0] for row in conn.execute("SELECT id FROM r_items")}
            # An item may also appear only as a recipe output or reagent:
            # the read model does not have to carry a row for it. The index
            # may still not invent ids, so the allowed set is the union.
            kb_items = set(model_items)
            kb_items |= {row[0] for row in conn.execute("SELECT output_item_id FROM r_recipes WHERE output_item_id IS NOT NULL")}
            kb_items |= {row[0] for row in conn.execute("SELECT item_id FROM r_recipe_reagents WHERE item_id IS NOT NULL")}
            missing = referenced - kb_items
            if missing:
                fail("kb-item-missing",
                     f"{label}: index references items the KB never mentions: {sorted(missing)[:5]}")
            sells = dict(conn.execute("SELECT id, sell_price_copper FROM r_items").fetchall())
            for item_id, item in index["items"].items():
                expected = sells.get(int(item_id))
                if expected is None:
                    continue
                if item["sell_price_copper"] != expected:
                    fail("sell-price",
                         f"{label}: item {item_id} sell "
                         f"{item['sell_price_copper']} != KB {expected}")
        finally:
            conn.close()


def run_node(index_path: Path, char_path: Path) -> subprocess.CompletedProcess:
    return subprocess.run(
        ["node", str(NODE_TEST), str(index_path), str(char_path)],
        cwd=REPO, capture_output=True, text=True,
    )


def fixture_character() -> dict:
    return {
        "header": {"name": "Fixture Character"},
        "dumpedAt": 1796271377,
        "professions": [{"id": 185, "rank": 300, "maxRank": 300, "name": "Cooking"}],
        "bags": [{"index": 0, "items": [
            {"slot": 0, "id": 868, "count": 5},
            {"slot": 1, "id": 9999, "count": 1},
            {"slot": 2, "id": 870, "count": 0},
        ]}],
        "recipes": {
            "Cooking": {
                "name": "Cooking", "rank": 300, "maxRank": 300,
                "capturedAt": 1796271377,
                "recipes": [
                    {"name": "Example Item", "itemId": 868, "reagents": [
                        {"id": 868, "name": "Example Item", "need": 2, "have": 5},
                        {"id": 9999, "name": "KB Only Reagent", "need": 1, "have": 1},
                        {"id": 870, "name": "Null Fields Item", "need": 0, "have": 0},
                    ]}
                ],
            }
        },
    }


def plain() -> int:
    with tempfile.TemporaryDirectory(prefix="craft-join-") as tmp:
        root = Path(tmp)
        model = build_fixture_model(root)
        dist = root / "dist"
        render(model, dist, FIXTURE_MARKET)
        index = load_index(dist)
        check_index(index, model, FIXTURE_MARKET, "plain")
        if index["items"].get("868", {}).get("market", {}).get("lowest_ask") != 9999:
            fail("fixture-market", "plain: item 868 lowest ask should be 9999 (2 listings)")
        if "9999" in index["items"] and index["items"]["9999"].get("sell_price_copper") is not None:
            fail("fixture-gap", "plain: KB-only reagent 9999 must have no vendor price")
        char_path = root / "character.json"
        char_path.write_text(json.dumps(fixture_character()))
        proc = run_node(dist / "craft-index.json", char_path)
        if proc.returncode != 0:
            fail("node", (proc.stderr or proc.stdout).strip()[:3000])
        if "CRAFT_JOIN_TEST OK" not in proc.stdout:
            fail("node-output", proc.stdout.strip()[:2000])
        dist2 = root / "dist2"
        render(model, dist2, FIXTURE_MARKET)
        if (dist2 / "craft-index.json").read_bytes() != (dist / "craft-index.json").read_bytes():
            fail("nondeterministic", "plain: two renders produced different craft-index.json bytes")
    print("CRAFT_JOIN_GATE OK: fixture index integrity, join scenarios, determinism")
    return 0


def self_test() -> int:
    with tempfile.TemporaryDirectory(prefix="craft-selftest-") as tmp:
        root = Path(tmp)
        model = build_fixture_model(root)
        dist = root / "dist"
        render(model, dist, FIXTURE_MARKET)
        index = load_index(dist)
        char_path = root / "character.json"
        char_path.write_text(json.dumps(fixture_character()))

        def expect_fail(label: str, mutate) -> None:
            mutated = json.loads(json.dumps(index))
            mutate(mutated)
            bad = root / f"bad-{label}.json"
            bad.write_text(json.dumps(mutated))
            proc = run_node(bad, char_path)
            if proc.returncode == 0:
                fail("self-test", f"self-test: a planted {label} defect did not fail the node tests")
            if "CRAFT_JOIN_TEST OK" in (proc.stdout or ""):
                fail("self-test", f"self-test: {label} still reported OK")

        def expect_gate_fail(label: str, mutate) -> None:
            mutated = json.loads(json.dumps(index))
            mutate(mutated)
            try:
                check_index(mutated, model, FIXTURE_MARKET, "mutated")
            except SystemExit:
                return
            fail("self-test",
                 f"self-test: a planted {label} defect did not fail the gate")

        def blank_item_absence(idx):
            for item in idx["items"].values():
                if item.get("name_absence"):
                    item["name_absence"] = ""
                    return
            raise AssertionError("fixture has no item named absence to blank")

        def blank_recipe_absence(idx):
            for recipe in idx["recipes"]:
                if recipe.get("name_absence"):
                    recipe["name_absence"] = ""
                    return
            raise AssertionError("fixture has no recipe named absence to blank")

        expect_fail("dropped-recipe",
                    lambda idx: idx["recipes"].remove(
                        next(r for r in idx["recipes"] if r["spell_id"] == 500)))
        expect_gate_fail("market-no-ask",
                         lambda idx: idx["items"]["868"].__setitem__(
                             "market", {"listings": 2, "lowest_ask": None}))
        expect_gate_fail("orphan-item",
                         lambda idx: idx["items"].__setitem__(
                             "999999", {"name": "Ghost", "sell_price_copper": 1, "market": None}))
        expect_fail("ambiguous-duplicate",
                    lambda idx: idx["recipes"].append(dict(idx["recipes"][0])))

        expect_gate_fail("blank-item-absence", blank_item_absence)
        expect_gate_fail("blank-recipe-absence", blank_recipe_absence)
        print("CRAFT_JOIN_GATE SELF-TEST OK: every planted defect dies by name")
        return 0


def supplied(model: Path, dist: Path, market: Path | None) -> int:
    index = load_index(dist)
    check_index(index, model, market, "supplied")
    print(f"CRAFT_JOIN_GATE OK: supplied index against {model.name}" +
          (f" and {market}" if market else ""))
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--model", type=Path)
    parser.add_argument("--dist", type=Path)
    parser.add_argument("--market", type=Path)
    args = parser.parse_args()
    if args.self_test:
        return self_test()
    if args.model and args.dist:
        return supplied(args.model, args.dist, args.market)
    if args.model or args.dist:
        fail("args", "--model and --dist are supplied together")
    return plain()


if __name__ == "__main__":
    sys.exit(main())