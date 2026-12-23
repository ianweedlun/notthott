"""EG Link importer tests on a tiny synthetic snapshot.

No real EG Link data is used: ``setUp`` writes a hand-built miniature
27-file snapshot (``Synthetic ...`` rows only) into a temp directory, in
the documented EG file shapes. The real snapshot is imported only
outside the repo by the import card's acceptance run.
"""

from __future__ import annotations

import contextlib
import hashlib
import io
import json
import shutil
import sqlite3
import tempfile
import unittest
from pathlib import Path

from notthott import cli as cli_mod
from notthott import world_eglink

RETRIEVED = "2026-12-22T00:00:00+00:00"
BUILD = "1.60.1.71542"


def _meta(dataset, locale=None, first="2026-12-18", last="2026-12-22", sources=2):
    meta = {
        "dataset": dataset,
        "product": "wowf",
        "clientBuild": BUILD,
        "schemaVersion": 1,
        "sources": sources,
        "collectedOn": {"first": first, "last": last},
        "license": "CC BY 4.0",
        "attribution": world_eglink.ATTRIBUTION,
    }
    if locale:
        meta["locale"] = locale
    return meta


def _docs():
    """dataset -> (document, index record count) for the synthetic snapshot."""
    docs = {}
    docs["quests.enUS"] = (
        {
            "meta": _meta("quests", locale="enUS"),
            "quests": {
                "10": {
                    "title": "Synthetic Quest Ten",
                    "level": 5,
                    "minLevel": 3,
                    "flags": 8,
                    "questType": 2,
                    "raceMask": "ff",
                    "zoneAreaId": 12,
                    "description": "Synthetic description.",
                    "objectivesText": "Do synthetic things.",
                    "objectives": [
                        {"id": 1, "type": "item", "typeId": 1, "objectId": 99,
                         "amount": 2, "storageIndex": 0}
                    ],
                    "rewards": {"xpDifficulty": 2, "xpMultiplier": 1.0, "money": 123,
                                "items": [{"id": 25, "count": 1}]},
                    "sources": 3,
                },
                "20": {
                    "title": "Synthetic Quest Twenty",
                    "level": 9,
                    "minLevel": 7,
                    "flags": 0,
                    "questType": 1,
                    "raceMask": "ff",
                    "rewards": {"xpDifficulty": 0, "xpMultiplier": 1.0},
                    "sources": 1,
                },
            },
        },
        2,
    )
    docs["quest_scan"] = (
        {
            "meta": _meta("quest_scan", first="2026-12-19"),
            "described": {
                "10": {"factions": {"Alliance": 2}, "sources": 2,
                       "title": "Synthetic Quest Ten"},
            },
            "noData": [20, 30],
            "pushable": {"10": {"true": 1}},
            "repeatable": {},
            "frequency": {},
        },
        3,
    )
    docs["creature_details.enUS"] = (
        {
            "meta": _meta("creature_details", locale="enUS"),
            "creatures": {
                "40": {"name": "Synthetic Beast", "type": 1, "classification": 0,
                       "displays": [{"displayId": 7, "probability": 1.0, "scale": 1.0}],
                       "flags": [0, 0, 0], "hpMultiplier": 1.0,
                       "energyMultiplier": 1.0, "unitClass": 1,
                       "creatureDifficultyId": 40, "sources": 2},
            },
        },
        1,
    )
    docs["object_details.enUS"] = (
        {
            "meta": _meta("object_details", locale="enUS"),
            "objects": {
                "50": {"name": "Synthetic Chest", "type": 3, "displayId": 9,
                       "size": 1.0, "data": [1, 2, 3], "questItems": [25],
                       "sources": 2},
            },
        },
        1,
    )
    docs["flights"] = (
        {
            "meta": _meta("flights", first="2026-12-19"),
            "masters": {"60": {"name": "Synthetic Rider", "node": 4, "sources": 1}},
            "routes": {"4>5": {"hops": [5], "costs": {"4": 10}, "sources": 1}},
        },
        2,
    )
    docs["trainers"] = (
        {
            "meta": _meta("trainers", first="2026-12-19"),
            "trainers": {
                "70": {"name": "Synthetic Trainer", "trainerType": 0, "tradeskill": 164,
                       "lastSeen": "2026-12-20",
                       "positions": [{"uiMap": 1429, "mapX": 0.5, "mapY": 0.5}],
                       "services": {"1": {"name": "Synthetic Skill"}}, "sources": 1},
            },
        },
        1,
    )
    docs["vendors"] = (
        {
            "meta": _meta("vendors", first="2026-12-19"),
            "vendors": {
                "80": {"name": "Synthetic Vendor", "repairs": True, "visits": 2,
                       "lastSeen": "2026-12-21", "positions": [],
                       "entries": {"item:25": {"itemId": 25, "name": "Synthetic Item",
                                                "stack": 1, "sources": 1}},
                       "sources": 1},
            },
        },
        1,
    )
    docs["npcs"] = (
        {
            "meta": _meta("npcs", first="2026-12-19"),
            "npcs": {
                "90": {"name": "Synthetic Guard", "lastSeen": "2026-12-19",
                       "levels": [10], "windows": 3,
                       "positions": [{"uiMap": 1429, "mapX": 0.1, "mapY": 0.2}],
                       "interactions": ["Merchant"], "sources": 1},
            },
            "objects": {},
            "approached": {"91": {"name": "Synthetic Rock", "positions": [],
                                   "times": 4, "sources": 1}},
            "hidden": {},
        },
        2,
    )
    docs["loot"] = (
        {
            "meta": _meta("loot", first="2026-12-19"),
            "format": 3,
            "sources": {
                "npc:90": {"items": {"25": {"chance": 0.5, "drops": 1, "quantity": 1}},
                           "windows": 7, "sources": 1},
            },
            "kills": {
                "npc:90|quest": {"deaths": 7, "empty": 2, "unknown": 0,
                                 "levels": {"10": 7}, "quests": {}, "sources": 1},
            },
            "rolls": {
                "npc:90": {"items": {}, "kills": 7, "unconfirmed": 0,
                           "names": {"enUS": "Synthetic Guard"}, "sources": 1},
            },
        },
        3,
    )
    return docs


def _write_snapshot(root: Path) -> dict[str, int]:
    docs = _docs()
    index_entries = {}
    for dataset, filename in world_eglink.DATASET_FILES.items():
        if dataset in docs:
            doc, records = docs[dataset]
        else:
            # Verified-for-manifest only: never imported.
            doc, records = {"meta": _meta(dataset.split(".")[0]), "records": {}}, 0
        (root / filename).write_text(
            json.dumps(doc, ensure_ascii=False, sort_keys=True), encoding="utf-8"
        )
        entry_meta = doc["meta"]
        index_entries[dataset] = {
            "records": records,
            "lastCollectedOn": entry_meta["collectedOn"]["last"],
            "sources": entry_meta["sources"],
        }
    index = {
        "schemaVersion": 1,
        "license": "CC BY 4.0",
        "products": {"wowf": {BUILD: index_entries}},
    }
    (root / "index.json").write_text(json.dumps(index), encoding="utf-8")
    return {dataset: entry["records"] for dataset, entry in index_entries.items()}


def _logical_dump(db_path: Path) -> str:
    conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
    try:
        return "\n".join(conn.iterdump())
    finally:
        conn.close()


class EglinkImportTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="eglink-test-"))
        self.addCleanup(lambda: shutil.rmtree(self.root, ignore_errors=True))
        self.src = self.root / "src"
        self.src.mkdir()
        _write_snapshot(self.src)
        self.manifest = world_eglink.compute_manifest_sha256(self.src)
        self.out = self.root / "world-eglink.sqlite"

    def _import(self, out=None, src=None, manifest=None):
        return world_eglink.import_eglink(
            src or self.src,
            out or self.out,
            manifest_sha256=manifest if manifest is not None else self.manifest,
            retrieved_at=RETRIEVED,
        )

    def test_counts_provenance_and_meta(self):
        report = self._import()
        self.assertEqual(report["source"], "world:eglink")
        self.assertEqual(report["source_version"], "36695d33")
        self.assertEqual(report["source_commit"], world_eglink.SOURCE_COMMIT)
        self.assertEqual(report["target_build"], BUILD)
        self.assertEqual(report["manifest_sha256"], self.manifest)
        self.assertEqual(report["counts"]["quests"], 2)
        self.assertEqual(report["counts"]["quest_scan"], 3)
        self.assertEqual(report["counts"]["creature_details"], 1)
        self.assertEqual(report["counts"]["flight_masters"], 1)
        self.assertEqual(report["counts"]["flights"], 1)
        self.assertEqual(report["counts"]["trainers"], 1)
        self.assertEqual(report["counts"]["vendors"], 1)
        self.assertEqual(report["counts"]["npcs"], 2)
        self.assertEqual(report["counts"]["loot_sources"], 1)
        self.assertEqual(report["counts"]["loot_kills"], 1)
        self.assertEqual(report["counts"]["loot_rolls"], 1)

        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            prov_cols = (
                "source, source_version, source_commit, target_build, locale, "
                "collected_on_first, collected_on_last, retrieved_at"
            )
            row = conn.execute(
                f"SELECT {prov_cols} FROM quests WHERE quest_id=10"
            ).fetchone()
            self.assertEqual(
                row,
                ("world:eglink", "36695d33", world_eglink.SOURCE_COMMIT, BUILD,
                 "enUS", "2026-12-18", "2026-12-22", RETRIEVED),
            )
            # Sparse tables carry the same provenance stamps.
            self.assertEqual(
                conn.execute(
                    "SELECT source, source_version, target_build, retrieved_at "
                    "FROM loot_sources"
                ).fetchone(),
                ("world:eglink", "36695d33", BUILD, RETRIEVED),
            )
            # Per-row sources counts + flattened money/objectives.
            self.assertEqual(
                conn.execute("SELECT sources, money, xp_difficulty FROM quests "
                             "WHERE quest_id=10").fetchone(),
                (3, 123, 2),
            )
            self.assertIn(
                '"objectId": 99',
                conn.execute("SELECT objectives_json FROM quests "
                             "WHERE quest_id=10").fetchone()[0],
            )
            # Absent fields stay missing (NULL), never "".
            self.assertIsNone(
                conn.execute("SELECT objectives_text FROM quests "
                             "WHERE quest_id=20").fetchone()[0]
            )
            # quest_scan: described vs noData, noData has no per-row sources.
            self.assertEqual(
                conn.execute("SELECT status, sources FROM quest_scan "
                             "WHERE quest_id=10").fetchone(),
                ("described", 2),
            )
            self.assertEqual(
                conn.execute("SELECT status, sources FROM quest_scan "
                             "WHERE quest_id=20").fetchone(),
                ("noData", None),
            )
            # Loot windows/kills counts are columns, not buried in JSON.
            self.assertEqual(
                conn.execute("SELECT kind, source_id, context, windows FROM loot_sources "
                             "WHERE source_key='npc:90'").fetchone(),
                ("npc", 90, None, 7),
            )
            self.assertEqual(
                conn.execute("SELECT kind, source_id, context, deaths FROM loot_kills "
                             "WHERE source_key='npc:90|quest'").fetchone(),
                ("npc", 90, "quest", 7),
            )
            meta = dict(conn.execute("SELECT key, value FROM import_meta"))
            self.assertEqual(meta["manifest_sha256"], self.manifest)
            self.assertEqual(meta["source_commit"], world_eglink.SOURCE_COMMIT)
            self.assertEqual(meta["datasets_present"], "27")
            self.assertEqual(meta["index_datasets"], "27")
            self.assertEqual(meta["count:quests.enUS"], "2")
            self.assertEqual(meta["index_records:quests.enUS"], "2")
            self.assertEqual(meta["collected_on_first:quests.enUS"], "2026-12-18")
            self.assertEqual(meta["collected_on_last:loot"], "2026-12-22")
            self.assertIn("CC BY 4.0", meta["attribution"])
        finally:
            conn.close()

    def test_db_opens_read_only(self):
        self._import()
        conn = sqlite3.connect(f"file:{self.out}?mode=ro", uri=True)
        try:
            self.assertEqual(
                conn.execute("SELECT count(*) FROM quests").fetchone()[0], 2
            )
            with self.assertRaises(sqlite3.OperationalError):
                conn.execute("INSERT INTO quests (quest_id) VALUES (999)")
        finally:
            conn.close()

    def test_idempotent_rerun_same_logical_db(self):
        self._import()
        first = _logical_dump(self.out)
        self._import()
        self.assertEqual(_logical_dump(self.out), first)

    def test_missing_dataset_refuses_with_filename(self):
        (self.src / "quests.enUS.json").unlink()
        with self.assertRaises(world_eglink.EglinkImportError) as ctx:
            self._import()
        self.assertIn("quests.enUS.json", str(ctx.exception))
        self.assertFalse(self.out.exists())

    def test_malformed_dataset_refuses_with_filename(self):
        (self.src / "flights.json").write_text("{not json", encoding="utf-8")
        manifest = world_eglink.compute_manifest_sha256(self.src)
        with self.assertRaises(world_eglink.EglinkImportError) as ctx:
            self._import(manifest=manifest)
        self.assertIn("flights.json", str(ctx.exception))
        self.assertFalse(self.out.exists())

    def test_manifest_mismatch_refuses(self):
        with self.assertRaises(world_eglink.EglinkImportError) as ctx:
            self._import(manifest="0" * 64)
        self.assertIn("manifest", str(ctx.exception))
        self.assertFalse(self.out.exists())

    def test_index_count_mismatch_refuses_with_filename(self):
        index_path = self.src / "index.json"
        index = json.loads(index_path.read_text(encoding="utf-8"))
        index["products"]["wowf"][BUILD]["quests.enUS"]["records"] = 99
        index_path.write_text(json.dumps(index), encoding="utf-8")
        with self.assertRaises(world_eglink.EglinkImportError) as ctx:
            self._import()
        self.assertIn("quests.enUS.json", str(ctx.exception))

    def test_refuses_to_write_into_repo(self):
        repo_out = Path(__file__).resolve().parents[2] / "world-eglink.sqlite"
        with self.assertRaises(world_eglink.EglinkImportError):
            self._import(out=repo_out)
        self.assertFalse(repo_out.exists())

    def test_cli_import_eglink(self):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            rc = cli_mod.main(
                [
                    "import-eglink",
                    "--src", str(self.src),
                    "--out", str(self.out),
                    "--manifest-sha256", self.manifest,
                    "--retrieved-at", RETRIEVED,
                ]
            )
        self.assertEqual(rc, 0)
        report = json.loads(buf.getvalue())
        self.assertEqual(report["counts"]["quests"], 2)
        self.assertTrue(self.out.exists())

    def test_cli_bad_source_returns_2(self):
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            rc = cli_mod.main(
                [
                    "import-eglink",
                    "--src", str(self.root / "nope"),
                    "--out", str(self.out),
                    "--manifest-sha256", self.manifest,
                ]
            )
        self.assertEqual(rc, 2)
        self.assertIn("import-eglink failed", err.getvalue())

    def test_split_loot_key_composite_context(self):
        self.assertEqual(
            world_eglink._split_loot_key("npc:1114"), ("npc", 1114, None)
        )
        self.assertEqual(
            world_eglink._split_loot_key("npc:1114|group"), ("npc", 1114, "group")
        )
        self.assertEqual(
            world_eglink._split_loot_key("npc:11560|quest|group"),
            ("npc", 11560, "quest|group"),
        )
        self.assertEqual(
            world_eglink._split_loot_key("encounter:267|threshold:2"),
            ("encounter", 267, "threshold:2"),
        )
        self.assertEqual(
            world_eglink._split_loot_key("npc:bad|group"), ("npc", None, "group")
        )


if __name__ == "__main__":
    unittest.main()
