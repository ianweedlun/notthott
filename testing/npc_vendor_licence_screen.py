#!/usr/bin/env python3
"""The licence screen for the NPC/vendor data file, as a check.

Re-reads the facts the screen recorded
(docs/decisions/2026-12-16-npc-vendor-data-licence-screen.md) from the files
themselves, not from the document:

  datapackage-licences   the three forever-db tables the roster/spawns/drops come
                         from are GPL-3.0-only in the datapackage's own per-resource licences
  eg-licence             the EG Link vendors snapshot declares CC BY 4.0 and names
                         Efficient Games in its attribution
  manifest-entries       vendor/MANIFEST.json pins the forever-db dataset (GPL-3.0)
                         and the EG clone (CC BY 4.0), and the polestar source clone (GPL-3.0)
  repo-licence           the tree the data lands in is AGPL-3.0 (LICENSE)
  notice-credits         NOTICE.md names every upstream and its licence
  data-file-pins         the data file's declared source shas equal the actual bytes

Every rule can fail; --self-test plants each drift in a scratch copy of the
inputs and asserts the matching rule fires by name. Exit 0 green, non-zero
names the first failing rule.
"""
from __future__ import annotations

import argparse
import json
import shutil
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from gates_common import REPO_ROOT, sha256_file  # noqa: E402

NPC_TABLES = ("npc", "spawn", "item_source")
GPL = "GPL-3.0-only"
CC_BY = "CC BY 4.0"
DATASET_COMMIT = "4e1cd841c94d41348635d7c67a7280c8ad9960c5"


class Refusal(Exception):
    def __init__(self, rule: str, detail: str):
        super().__init__(f"{rule}: {detail}")
        self.rule = rule
        self.detail = detail


def _fail(rule: str, detail: str):
    raise Refusal(rule, detail)


def _load(path: Path):
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        _fail("manifest-entries", f"{path.name} unreadable: {exc}")


def _paths(root: Path) -> dict[str, Path]:
    return {
        "datapackage": root / "wow-sync/databases/polestar/forever-db/datapackage.json",
        "npc_jsonl": root / "wow-sync/databases/polestar/forever-db/data/npc.jsonl",
        "spawn_jsonl": root / "wow-sync/databases/polestar/forever-db/data/spawn.jsonl",
        "item_source_jsonl": root / "wow-sync/databases/polestar/forever-db/data/item_source.jsonl",
        "eg_vendors": (root / "wow-sync/databases/eg-link-output-wowf/data/wowf"
                       "/1.60.1.71346/vendors.json"),
        "manifest": root / "vendor/MANIFEST.json",
        "license": root / "LICENSE",
        "notice": root / "NOTICE.md",
        "data_file": root / "wow-sync/databases/polestar/data/forever/npc-vendors.json",
        "world_db": root / "wow-sync/databases/recipes/wow-forever-db/wow_forever.db",
    }


def rule_datapackage_licences(paths: dict[str, Path]) -> None:
    package = _load(paths["datapackage"])
    by_name = {r.get("name"): r for r in package.get("resources", [])}
    for table in NPC_TABLES:
        entry = by_name.get(table)
        if entry is None:
            _fail("datapackage-licences", f"datapackage has no resource {table!r}")
        licences = [l.get("name") for l in entry.get("licenses", [])]
        if GPL not in licences:
            _fail("datapackage-licences",
                  f"{table}.jsonl declares {licences}, expected {GPL}")


def rule_eg_licence(paths: dict[str, Path]) -> None:
    meta = _load(paths["eg_vendors"]).get("meta") or {}
    licence = str(meta.get("license") or "")
    if CC_BY.lower() not in licence.lower():
        _fail("eg-licence", f"vendors.json meta.license is {licence!r}, expected {CC_BY}")
    attribution = str(meta.get("attribution") or "")
    if "Efficient Games" not in attribution:
        _fail("eg-licence",
              f"vendors.json meta.attribution does not name Efficient Games: {attribution!r}")


def rule_manifest_entries(paths: dict[str, Path]) -> None:
    manifest = _load(paths["manifest"])
    clones = {c.get("name"): c for c in manifest.get("clones", [])}
    expected = {
        "polestar-forever-db": "GPL-3.0",
        "polestar": "GPL-3.0",
        "eg-link-output-wowf": CC_BY,
    }
    for name, licence in expected.items():
        entry = clones.get(name)
        if entry is None:
            _fail("manifest-entries", f"vendor/MANIFEST.json has no clone entry {name!r}")
        if entry.get("licence") != licence:
            _fail("manifest-entries",
                  f"{name} is pinned {entry.get('licence')!r}, expected {licence!r}")
        if not entry.get("path") or not entry.get("upstream"):
            _fail("manifest-entries", f"{name} names no path/upstream")
    dataset = clones.get("polestar-forever-db") or {}
    if str(dataset.get("commit") or "") != DATASET_COMMIT:
        _fail("manifest-entries",
              f"polestar-forever-db is not pinned at the datapackage producerCommit {DATASET_COMMIT}")


def rule_repo_licence(paths: dict[str, Path]) -> None:
    text = paths["license"].read_text(encoding="utf-8", errors="replace")
    if "AFFERO GENERAL PUBLIC LICENSE" not in text or "Version 3" not in text:
        _fail("repo-licence", "LICENSE is not AGPL-3.0; the data's copyleft cannot carry")


def rule_notice_credits(paths: dict[str, Path]) -> None:
    text = paths["notice"].read_text(encoding="utf-8", errors="replace")
    required = {
        "fitzforge/polestar": "the forever-db dataset",
        "Efficient Games": "the EG Link vendor snapshot",
        "GPL-3.0": "the forever-db table licence",
        "CC BY 4.0": "the EG snapshot licence",
        "Blizzard": "the game-words limit",
    }
    for needle, what in required.items():
        if needle not in text:
            _fail("notice-credits", f"NOTICE.md does not credit {what} ({needle!r})")


def rule_data_file_pins(paths: dict[str, Path]) -> None:
    document = json.loads(paths["data_file"].read_text(encoding="utf-8"))
    sources = document.get("sources") or {}
    overlay = sources.get("polestar_overlay") or {}
    resources = overlay.get("resources") or {}
    expected = {
        "npc.jsonl": (paths["npc_jsonl"], resources.get("npc.jsonl", {}).get("sha256")),
        "spawn.jsonl": (paths["spawn_jsonl"], resources.get("spawn.jsonl", {}).get("sha256")),
        "item_source.jsonl": (paths["item_source_jsonl"],
                              resources.get("item_source.jsonl", {}).get("sha256")),
    }
    for name, (path, declared) in expected.items():
        if not path.is_file():
            _fail("data-file-pins", f"{name} is missing at {path}")
        actual = sha256_file(path)
        if actual != declared:
            _fail("data-file-pins", f"{name} sha256 {actual} != the data file's {declared}")
    eg = sources.get("eg_snapshot") or {}
    eg_path = paths["eg_vendors"]
    if not eg_path.is_file():
        _fail("data-file-pins", f"EG snapshot missing at {eg_path}")
    if sha256_file(eg_path) != str(eg.get("sha256") or ""):
        _fail("data-file-pins", "EG vendors.json sha256 != the data file's declaration")
    world = sources.get("world_db") or {}
    world_path = paths["world_db"]
    if world_path.is_file() and sha256_file(world_path) != str(world.get("sha256") or ""):
        _fail("data-file-pins", "wow_forever.db sha256 != the data file's declaration")


RULES = (
    ("datapackage-licences", rule_datapackage_licences),
    ("eg-licence", rule_eg_licence),
    ("manifest-entries", rule_manifest_entries),
    ("repo-licence", rule_repo_licence),
    ("notice-credits", rule_notice_credits),
    ("data-file-pins", rule_data_file_pins),
)


def run(root: Path) -> list[str]:
    paths = _paths(root)
    failures = []
    for rule, fn in RULES:
        try:
            fn(paths)
        except Refusal as exc:
            failures.append(f"{exc.rule}: {exc.detail}")
    return failures


def _plant(rule: str, tmp: Path) -> None:
    """Copy the inputs into a scratch root and plant one drift."""
    src = _paths(REPO_ROOT)
    dst = _paths(tmp)
    for key in ("datapackage", "manifest", "license", "notice", "data_file",
                "eg_vendors", "world_db"):
        dst[key].parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src[key], dst[key])
    # The overlay jsonl are large; link them rather than copy 10 MB.
    for key in ("npc_jsonl", "spawn_jsonl", "item_source_jsonl"):
        dst[key].parent.mkdir(parents=True, exist_ok=True)
        dst[key].symlink_to(src[key])

    if rule == "datapackage-licences":
        package = json.loads(dst["datapackage"].read_text())
        for resource in package["resources"]:
            if resource.get("name") == "npc":
                resource["licenses"] = [{"name": "CC-BY-4.0"}]
        dst["datapackage"].write_text(json.dumps(package))
    elif rule == "eg-licence":
        doc = json.loads(dst["eg_vendors"].read_text())
        doc["meta"]["license"] = "CC BY-SA 4.0"
        dst["eg_vendors"].write_text(json.dumps(doc))
    elif rule == "manifest-entries":
        manifest = json.loads(dst["manifest"].read_text())
        for clone in manifest["clones"]:
            if clone.get("name") == "eg-link-output-wowf":
                clone["licence"] = GPL
        dst["manifest"].write_text(json.dumps(manifest))
    elif rule == "repo-licence":
        dst["license"].write_text("MIT License\n")
    elif rule == "notice-credits":
        dst["notice"].write_text("# NOTICE\n\nnothing credited here\n")
    elif rule == "data-file-pins":
        doc = json.loads(dst["data_file"].read_text())
        doc["sources"]["eg_snapshot"]["sha256"] = "0" * 64
        dst["data_file"].write_text(json.dumps(doc))


def self_test() -> int:
    failures = []
    for rule, _ in RULES:
        with tempfile.TemporaryDirectory() as tmp:
            _plant(rule, Path(tmp))
            got = run(Path(tmp))
        names = {f.split(":", 1)[0] for f in got}
        if rule not in names:
            failures.append(f"{rule}: planted drift not refused by that rule (got {got or 'nothing'})")
    if failures:
        print("self-test FAIL:")
        for f in failures:
            print(" -", f)
        return 1
    print(f"self-test: {len(RULES)} rules green, each planted drift refused by name")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--root", type=Path, default=REPO_ROOT)
    args = parser.parse_args()
    if args.self_test:
        return self_test()
    failures = run(args.root)
    if failures:
        print("NPC DATA LICENCE SCREEN: FAIL")
        for f in failures:
            print(" -", f)
        return 1
    print(f"NPC DATA LICENCE SCREEN: PASS ({len(RULES)} rules)")
    for rule, _ in RULES:
        print(f"  ok  {rule}")
    return 0


if __name__ == "__main__":
    sys.exit(main())